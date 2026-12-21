package maquina

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"nucleo/loader"
)

// CRITERIO PREDECLARADO E4 (escrito antes de mirar ninguna medición).
//
// Se reutiliza sin cambios el criterio de E3 (maquina/memoria_larga_test.go:27-49):
// doble runtime.GC() y ReadMemStats entre ventanas, incrementos con resta
// firmada (int64), margenKiB = 128 y al menos 4 ventanas. Hay FUGA sólo si en
// las tres últimas ventanas el incremento supera el margen y no baja respecto
// al anterior; si no, CRECIMIENTO ESTABLE. TotalAlloc se informa como acumulado
// y no decide. La decisión la toma la función pura criterioFugaMemoria, la misma
// que fijan las series sintéticas de TestCriterioFugaMemoria.
//
// Caso A (IPA real): se aplica el criterio a HeapAlloc tras GC. La primera
// ventana incluye la carga de recursos y el arranque de UIKit (~100 MiB): es
// warm-up y queda fuera de los tres incrementos que deciden, por diseño del
// criterio. IOS_TIMER_EVENTS se lee en maquina.go:141 al inicializar el
// paquete, así que debe activarse con `env ...` ANTES de go test (t.Setenv no
// lo cambiaría). La IPA de referencia está en .gitignore: si no está presente,
// el test se omite con un mensaje explícito.
//
// Caso B (canario): se aplica EL MISMO criterio a la memoria retenida por el
// registro de diagnóstico heapBloques, estimada como
// len(heapBloques)*unsafe.Sizeof(BloqueHeap{}) en BYTES exactos (BloqueHeap son
// tres uint32, maquina.go:410-414). El margen se convierte a la misma unidad,
// 128 KiB = 131072 bytes; el criterio en sí no cambia (resta int64, tres
// últimas ventanas, incremento > margen y no decreciente). Se usan bytes y no
// KiB truncados porque 20.000 bloques son 240.000 bytes = 234,375 KiB: al
// truncar a 234/235 KiB el guard "no decreciente" daba un falso negativo.
// Se contabilizan también HeapAlloc de Go (en totalKiB) y el heap simulado
// (heapMapa/m.heap) para distinguir "acumulación del registro" de "fuga del
// heap emulado". Desde E6 el registro contiene solo bloques vivos: _free retira
// la entrada (olvidarBloqueCanario, heap.go) incluso con asignador bump. Un
// incremento sostenido sería acumulación del registro, no fuga del heap simulado.
// IOS_HEAP_CANARIO también se lee al inicializar (dyld.go:126), antes de go test.
//
// Ambos tests se omiten con -short y aceptan IOS_MEM_VENTANAS / IOS_MEM_PASOS
// para acortarlos sin cambiar el criterio.
const (
	bloqueHeapBytes   = int(unsafe.Sizeof(BloqueHeap{}))
	margenIPA         = uint64(0x4000000) // cmd/ipaejecutar/main.go:826
	canarioBloquesDef = 20000
)

func medirE4(m *Maquina, ventana int) medicionMemoria {
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return medicionMemoria{
		ventana:     ventana,
		pasos:       m.Pasos,
		heapKiB:     ms.HeapAlloc >> 10,
		heapObjs:    ms.HeapObjects,
		totalKiB:    ms.TotalAlloc >> 10,
		gcs:         ms.NumGC,
		diag:        m.Diag.Cantidad(),
		svcs:        len(m.SVCs),
		mensajes:    len(m.Mensajes),
		heapMapa:    len(m.heapMapa),
		heapBloques: len(m.heapBloques),
		colaToques:  len(m.colaToques),
		pilaMarcos:  len(m.pilaMarcos),
	}
}

func logTablaE4(t *testing.T, mediciones []medicionMemoria, metrica, unidad string) {
	t.Helper()
	t.Log("ventana | pasos     | " + metrica + " | HeapObjs | TotalAlloc | NumGC | diag | SVCs | msgs | heapMapa | bloques | cola | marcos")
	for _, med := range mediciones {
		t.Logf("%7d | %9d | %9d %s | %8d | %10d KiB | %5d | %4d | %4d | %4d | %8d | %7d | %4d | %6d",
			med.ventana, med.pasos, med.heapKiB, unidad, med.heapObjs, med.totalKiB,
			med.gcs, med.diag, med.svcs, med.mensajes, med.heapMapa, med.heapBloques,
			med.colaToques, med.pilaMarcos)
	}
}

// criterioFugaConMargen es el mismo criterio que criterioFugaMemoria, con el
// margen expresado en la unidad de la serie (bytes en el caso canario). Se
// mantiene la resta firmada y la exigencia de tres incrementos finales.
func criterioFugaConMargen(mediciones []medicionMemoria, margen int64, unidad string) (bool, string) {
	const ventanasMinimas = 4
	if len(mediciones) < ventanasMinimas+1 {
		return false, fmt.Sprintf("se necesitan al menos %d ventanas (%d mediciones contando la línea base), hay %d",
			ventanasMinimas, ventanasMinimas+1, len(mediciones)-1)
	}
	incrementos := incrementosMemoria(mediciones)
	for i := len(incrementos) - 3; i < len(incrementos); i++ {
		actual, anterior := incrementos[i], incrementos[i-1]
		if actual <= margen || actual < anterior {
			return false, fmt.Sprintf("ventana %d: incremento %d %s (margen %d %s, anterior %d %s)",
				mediciones[i+1].ventana, actual, unidad, margen, unidad, anterior, unidad)
		}
	}
	return true, fmt.Sprintf("crecimiento monotónico y sostenido por encima de %d %s en las tres últimas ventanas", margen, unidad)
}

func ventanasE4(t *testing.T) int {
	t.Helper()
	ventanas := enteroEntorno(t, "IOS_MEM_VENTANAS", 5)
	if ventanas < 4 {
		t.Skipf("IOS_MEM_VENTANAS=%d: el criterio necesita 4 ventanas (5 mediciones); se omiten las mediciones", ventanas)
	}
	return ventanas
}

// TestMemoriaIPARealTimerEventos mide la IPA de referencia mm3freeipad cargada
// de forma nativa (loader.LeerIPA + CargarMachO + Maquina.Cargar + recursos),
// con IOS_TIMER_EVENTS activo. No usa wasm, GPU ni red: el render es HLE
// software (los mismos caminos que cmd/ipaejecutar/main.go:801-910).
func TestMemoriaIPARealTimerEventos(t *testing.T) {
	if testing.Short() {
		t.Skip("memoria IPA real con timer: omitida con -short")
	}
	if !timerEventos {
		t.Skip("IOS_TIMER_EVENTS no activo al iniciar el proceso (maquina.go:141): usar env IOS_TIMER_EVENTS=1 antes de go test")
	}
	ruta := filepath.Join("..", "web", "ipa-ref", "mm3freeipad.ipa")
	datos, err := os.ReadFile(ruta)
	if err != nil {
		t.Skipf("IPA de referencia no disponible en %s (web/ipa-ref/ está en .gitignore): %v", ruta, err)
	}
	info, err := loader.LeerIPA(datos)
	if err != nil {
		t.Fatalf("LeerIPA(%s): %v", ruta, err)
	}
	img, err := loader.CargarMachO(info.Binario)
	if err != nil {
		t.Fatalf("CargarMachO: %v", err)
	}
	var fin uint64
	for dir, segmento := range img.Segmentos {
		if uint64(dir)+uint64(len(segmento)) > fin {
			fin = uint64(dir) + uint64(len(segmento))
		}
	}
	tamano := uint32(fin + margenIPA)
	m := Nueva(tamano)
	if err := m.Cargar(datos); err != nil {
		t.Fatalf("cargar IPA en la máquina: %v", err)
	}
	m.CargarRecursos(info.Contenidos)
	m.HLE.ConfigurarPantalla(768, 1024) // familia 2 (iPad), igual que cmd/ipaejecutar/main.go:899-905
	if !strings.Contains(info.Info["UIDeviceFamily"], "2") {
		t.Fatalf("UIDeviceFamily=%q, se esperaba familia 2 (iPad)", info.Info["UIDeviceFamily"])
	}

	ventanas := ventanasE4(t)
	pasosPorVentana := enteroEntorno(t, "IOS_MEM_PASOS", 200000)
	inicio := time.Now()
	mediciones := []medicionMemoria{medirE4(m, 0)}
	for v := 1; v <= ventanas; v++ {
		if err := m.Ejecutar(pasosPorVentana); err != nil {
			t.Fatalf("ventana %d: ejecutar IPA con timer de eventos: %v", v, err)
		}
		if m.terminada {
			t.Fatalf("la IPA terminó en la ventana %d; no hay ventana larga que medir", v)
		}
		mediciones = append(mediciones, medirE4(m, v))
	}
	if !m.HLE.UIActiva || m.HLE.Vista == "" {
		t.Fatalf("el timer de eventos no despachó UIKit: UIActiva=%v Vista=%q", m.HLE.UIActiva, m.HLE.Vista)
	}

	t.Logf("ipa=%s bundle=%s entrada=0x%X memoria=%d símbolos=%d timerEventos=%v vista=%q ventanas=%d pasos/ventana=%d total=%d duración=%v",
		filepath.Base(ruta), info.Bundle, img.Entrada, tamano, len(img.Simbolos), timerEventos,
		m.HLE.Vista, ventanas, pasosPorVentana, m.Pasos, time.Since(inicio))
	logTablaE4(t, mediciones, "HeapAlloc", "KiB")
	fuga, razon := criterioFugaMemoria(mediciones)
	if fuga {
		t.Fatalf("FUGA en IPA real con IOS_TIMER_EVENTS=1: %s; tabla anterior", razon)
	}
	t.Logf("VEREDICTO: crecimiento estable (no se demuestra fuga) en IPA real con IOS_TIMER_EVENTS=1. "+
		"Margen=%d KiB/ventana, resta int64, %d ventanas; %s", margenKiB, ventanas, razon)
}

// TestMemoriaHeapBloquesCanario mide el registro heapBloques con
// IOS_HEAP_CANARIO=1, aplicando el mismo criterio predeclarado a su tamaño en
// KiB. Cada ventana ejecuta el run loop de E3 y hace ciclos malloc/free por la
// ruta real m.Llamar (dyld.go:3123-3182).
func TestMemoriaHeapBloquesCanario(t *testing.T) {
	if testing.Short() {
		t.Skip("heapBloques con canario: omitida con -short")
	}
	if !heapCanario {
		t.Skip("IOS_HEAP_CANARIO no es 1 al iniciar el proceso (dyld.go:126): usar env IOS_HEAP_CANARIO=1 antes de go test")
	}
	ventanas := ventanasE4(t)
	pasosPorVentana := enteroEntorno(t, "IOS_MEM_PASOS", 200000)
	porVentana := enteroEntorno(t, "IOS_CANARIO_BLOQUES", canarioBloquesDef)

	// 4 MiB: 20.000 bloques/ventana * 5 ventanas * 32 bytes = 3,2 MiB de heap
	// simulado (el asignador de la demo es bump, heap.go:26-34).
	m := Nueva(0x400000)
	if err := m.Cargar([]byte(demoSesionLarga)); err != nil {
		t.Fatalf("cargar demo de sesión larga: %v", err)
	}
	// Comprobación de cordura: la ruta canario está realmente activa.
	m.Registros.R[0] = 0x8
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc con canario: %v", err)
	}
	if len(m.heapBloques) != 1 {
		t.Fatalf("heapBloques=%d, esperado 1 (¿canario inactivo?)", len(m.heapBloques))
	}
	dir := m.Registros.R[0]
	m.Registros.R[0] = dir
	if err := m.Llamar("_free"); err != nil {
		t.Fatalf("free con canario: %v", err)
	}
	if len(m.heapBloques) != 0 || len(m.heapIndice) != 0 {
		t.Fatalf("_free no retiró el bloque: heapBloques=%d índice=%d (E6)",
			len(m.heapBloques), len(m.heapIndice))
	}

	var ultimoHeapGo uint64
	var heapGoSeries []uint64
	// picos es información adicional, no entra en el criterio: al medir siempre
	// tras liberar, la tabla quedaría a cero y no mostraría que el registro
	// está acotado por el número de bloques VIVOS (E6).
	var picos []int
	medirCanario := func(ventana int) medicionMemoria {
		med := medirE4(m, ventana)
		ultimoHeapGo = med.heapKiB
		heapGoSeries = append(heapGoSeries, ultimoHeapGo)
		med.heapKiB = uint64(len(m.heapBloques) * bloqueHeapBytes) // bytes exactos
		return med
	}
	inicio := time.Now()
	mediciones := []medicionMemoria{medirCanario(0)}
	for v := 1; v <= ventanas; v++ {
		if err := m.Ejecutar(pasosPorVentana); err != nil {
			t.Fatalf("ventana %d: ejecutar demo: %v", v, err)
		}
		pico := 0
		for k := 0; k < porVentana; k++ {
			m.Registros.R[0] = 0x8
			if err := m.Llamar("_malloc"); err != nil {
				t.Fatalf("ventana %d: malloc %d: %v", v, k, err)
			}
			dir := m.Registros.R[0]
			if dir == 0 {
				t.Fatalf("ventana %d: malloc %d devolvió 0 (heap simulado agotado)", v, k)
			}
			if n := len(m.heapBloques); n > pico {
				pico = n
			}
			m.Registros.R[0] = dir
			if err := m.Llamar("_free"); err != nil {
				t.Fatalf("ventana %d: free %d: %v", v, k, err)
			}
		}
		picos = append(picos, pico)
		mediciones = append(mediciones, medirCanario(v))
	}
	if n := len(m.CanariosRotos()); n > 0 {
		t.Fatalf("%d canarios rotos en la medición; el test mide tendencia, no corrupción", n)
	}

	t.Logf("canario=IOS_HEAP_CANARIO=1 sizeof(BloqueHeap)=%d bytes bloques/ventana=%d ventanas=%d pasos/ventana=%d duración=%v",
		bloqueHeapBytes, porVentana, ventanas, pasosPorVentana, time.Since(inicio))
	logTablaE4(t, mediciones, fmt.Sprintf("bloques*%d", bloqueHeapBytes), "bytes")
	t.Logf("HeapAlloc de Go por ventana (KiB): %v", heapGoSeries)
	maxPico := 0
	for _, p := range picos {
		if p > maxPico {
			maxPico = p
		}
	}
	t.Logf("Pico de bloques vivos por ventana: %v (máximo %d = %d bytes): el registro está acotado a los vivos",
		picos, maxPico, maxPico*bloqueHeapBytes)
	fuga, razon := criterioFugaConMargen(mediciones, int64(margenKiB)<<10, "bytes")
	if fuga {
		t.Logf("VEREDICTO DEL CRITERIO: FUGA/ACUMULACIÓN SOSTENIDA en el registro heapBloques (%s). "+
			"Con E6 el registro solo contiene bloques vivos: revisar registrarBloqueCanario "+
			"y olvidarBloqueCanario (heap.go). No es fuga del heap simulado: "+
			"heapMapa=%d, heapGo=%d KiB.",
			razon, len(m.heapMapa), ultimoHeapGo)
		return
	}
	t.Logf("VEREDICTO DEL CRITERIO: crecimiento estable en heapBloques (no se demuestra acumulación sostenida): %s", razon)
}

// TestCriterioFugaConMargen fija que el criterio con margen en bytes no pierde
// el caso que la conversión a KiB truncada enmascaraba (240.000 bytes = 234,375
// KiB por ventana) y que un descenso sigue evaluándose como descenso.
func TestCriterioFugaConMargen(t *testing.T) {
	casos := []struct {
		nombre string
		bytes  []uint64
		fuga   bool
	}{
		{nombre: "acumulacion_constante", bytes: []uint64{12, 240012, 480012, 720012, 960012}, fuga: true},
		{nombre: "descenso", bytes: []uint64{12, 240012, 480012, 240012, 300012}, fuga: false},
		{nombre: "insuficientes", bytes: []uint64{12, 240012, 480012}, fuga: false},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			mediciones := make([]medicionMemoria, len(caso.bytes))
			for i, n := range caso.bytes {
				mediciones[i] = medicionMemoria{ventana: i, heapKiB: n}
			}
			fuga, razon := criterioFugaConMargen(mediciones, int64(margenKiB)<<10, "bytes")
			if fuga != caso.fuga {
				t.Fatalf("fuga=%v (%s), esperado %v", fuga, razon, caso.fuga)
			}
			t.Logf("bytes=%v fuga=%v razón=%s", caso.bytes, fuga, razon)
		})
	}
}
