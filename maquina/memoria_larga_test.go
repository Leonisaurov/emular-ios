package maquina

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// demoSesionLarga es una demo A32 propia con el mismo formato JSON que las de
// web/demos: un run loop de cuatro instrucciones que lee, incrementa y escribe
// una palabra en memoria. Deriva del patrón de web/demos/jit-bucle.json, pero
// aquélla converge en unos cientos de pasos y ésta no termina, así que
// Ejecutar(cientosDeMiles) ejecuta realmente cada paso. Sin SVC, sin GPU, sin
// wasm y sin red.
//
// 0x8000  mov r1, #0x100   (e3a01c01)
// 0x8004  ldr r2, [r1]     (e5912000)
// 0x8008  add r2, r2, #1   (e2822001)
// 0x800C  str r2, [r1]     (e5812000)
// 0x8010  b 0x8004        (eafffffb)
const demoSesionLarga = `{"id":"demo.nucleo.sesion-larga","bundle":"DemoSesionLarga.app","version":"1.0","entry":"0x8000","segments":[{"addr":"0x8000","data":"011ca0e3002091e5012082e2002081e5fbffffea"}],"simbolos":{"entrada":"0x8000","contador":"0x0100"}}`

// CRITERIO PREDECLARADO (escrito antes de mirar ninguna medición).
//
// Se mide HeapAlloc y HeapObjects tras dos runtime.GC() entre ventanas. TotalAlloc
// se informa sólo como acumulado: crece aunque no haya retención y no decide.
// Hay FUGA demostrada sólo si, en las tres últimas ventanas consecutivas, el
// heap tras GC crece más que margenKiB (128 KiB, por encima del ruido del GC y
// de las reasignaciones de slice) **y** el incremento no baja respecto al de la
// ventana anterior (crecimiento monotónico y sostenido, sin estabilización).
// Si algún incremento está dentro del margen o los incrementos tienden a bajar,
// el veredicto es CRECIMIENTO ESTABLE: caché acotada o warm-up, nunca fuga.
// Los incrementos se calculan con resta firmada (int64): un descenso del heap
// es un descenso, nunca un incremento gigante por desbordamiento de uint64.
// El criterio necesita al menos 4 ventanas (5 mediciones contando la línea
// base) para evaluar tres incrementos y sus tres predecesores.
// Este test es una prueba de tendencia, no un benchmark de memoria absoluto:
// no cubre malloc/free con heapCanario ni eventos UIKit; cubre el bucle del
// intérprete y el registro de diagnóstico (buffer circular de 4096 eventos).
const (
	margenKiB         = 128
	eventosPorVentana = 10000 // inyección controlada para llenar la caché de diag
	maxEventosDiag    = 4096  // core/diagnostico.go:25
	maxColaHistorial  = 1024  // maquina/maquina.go:1595 y :1604
)

type medicionMemoria struct {
	ventana     int
	pasos       uint64
	heapKiB     uint64
	heapObjs    uint64
	totalKiB    uint64
	gcs         uint32
	diag        int
	svcs        int
	mensajes    int
	heapMapa    int
	heapBloques int
	colaToques  int
	pilaMarcos  int
}

// incrementosMemoria devuelve las diferencias entre mediciones consecutivas.
// La conversión a int64 es deliberada: con uint64 un descenso del heap daría la
// vuelta y se leería como un crecimiento gigante (falso positivo de fuga).
func incrementosMemoria(mediciones []medicionMemoria) []int64 {
	incrementos := make([]int64, 0, len(mediciones))
	for i := 1; i < len(mediciones); i++ {
		incrementos = append(incrementos,
			int64(mediciones[i].heapKiB)-int64(mediciones[i-1].heapKiB))
	}
	return incrementos
}

// criterioFugaMemoria aplica el criterio predeclarado a una serie sintética o
// real. Es una función pura para poder comprobar por separado que un descenso
// se evalúa como descenso y que un crecimiento sostenido sí se marca como fuga.
func criterioFugaMemoria(mediciones []medicionMemoria) (bool, string) {
	const ventanasMinimas = 4 // tres incrementos evaluados + línea base
	if len(mediciones) < ventanasMinimas+1 {
		return false, fmt.Sprintf("se necesitan al menos %d ventanas (%d mediciones contando la línea base), hay %d",
			ventanasMinimas, ventanasMinimas+1, len(mediciones)-1)
	}
	incrementos := incrementosMemoria(mediciones)
	for i := len(incrementos) - 3; i < len(incrementos); i++ {
		actual, anterior := incrementos[i], incrementos[i-1]
		if actual <= margenKiB || actual < anterior {
			return false, fmt.Sprintf("ventana %d: incremento %d KiB (margen %d KiB, anterior %d KiB)",
				mediciones[i+1].ventana, actual, margenKiB, anterior)
		}
	}
	return true, "crecimiento monotónico y sostenido por encima del margen en las tres últimas ventanas"
}

func enteroEntorno(t *testing.T, clave string, defecto int) int {
	t.Helper()
	valor := os.Getenv(clave)
	if valor == "" {
		return defecto
	}
	n, err := strconv.Atoi(valor)
	if err != nil || n <= 0 {
		t.Fatalf("%s=%q debe ser un entero positivo: %v", clave, valor, err)
	}
	return n
}

// TestMemoriaSesionLarga ejecuta una demo de bucle en ventanas largas y aplica
// el criterio predeclarado de arriba. Con testing.Short() se omite: en una
// sesión larga se ejecuta con el gate normal; IOS_MEM_VENTANAS e IOS_MEM_PASOS
// permiten acortarla sin cambiar el criterio.
func TestMemoriaSesionLarga(t *testing.T) {
	if testing.Short() {
		t.Skip("memoria larga: omitida con -short")
	}

	ventanas := enteroEntorno(t, "IOS_MEM_VENTANAS", 5)
	// El criterio evalúa tres incrementos consecutivos y sus predecesores:
	// con menos de cuatro ventanas no se puede aplicar sin índice negativo.
	if ventanas < 4 {
		t.Skipf("IOS_MEM_VENTANAS=%d: el criterio necesita al menos 4 ventanas (5 mediciones contando la línea base); se omiten las mediciones", ventanas)
	}
	pasosPorVentana := enteroEntorno(t, "IOS_MEM_PASOS", 200000)
	inicio := time.Now()

	m := Nueva(0x10000)
	if err := m.Cargar([]byte(demoSesionLarga)); err != nil {
		t.Fatalf("cargar demo de sesión larga: %v", err)
	}
	if m.Registros.R[15] != 0x8000 {
		t.Fatalf("PC inicial = 0x%X, esperado 0x8000", m.Registros.R[15])
	}

	medir := func(ventana int) medicionMemoria {
		t.Helper()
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

	mediciones := []medicionMemoria{medir(0)}
	for v := 1; v <= ventanas; v++ {
		if err := m.Ejecutar(pasosPorVentana); err != nil {
			t.Fatalf("ejecutar ventana %d: %v", v, err)
		}
		if m.terminada {
			t.Fatalf("la demo terminó en la ventana %d; no es un run loop", v)
		}
		if queda := uint64(v * pasosPorVentana); m.Pasos != queda {
			t.Fatalf("ventana %d: pasos = %d, esperado %d", v, m.Pasos, queda)
		}
		// El run loop incrementa una palabra en 0x100 cada cuatro pasos.
		if got := uint64(m.Memoria.Leer32(0x100)); got != uint64(v*pasosPorVentana)/4 {
			t.Fatalf("ventana %d: contador = %d, esperado %d", v, got, uint64(v*pasosPorVentana)/4)
		}
		// Se ejercita la ruta real de diagnóstico del motor. La caché se llena
		// en la primera ventana y luego se recicla: es crecimiento acotado.
		for k := 0; k < eventosPorVentana; k++ {
			m.Diag.Evento("memoria", fmt.Sprintf("evento %d", k))
		}
		mediciones = append(mediciones, medir(v))
	}

	t.Logf("demo=demo.nucleo.sesion-larga ventanas=%d pasos/ventana=%d total=%d duración=%v",
		ventanas, pasosPorVentana, m.Pasos, time.Since(inicio))
	t.Log("ventana | pasos     | HeapAlloc | HeapObjs | TotalAlloc | NumGC | diag | SVCs | msgs | heapMapa | bloques | cola | marcos")
	for _, med := range mediciones {
		t.Logf("%7d | %9d | %9d KiB | %8d | %10d KiB | %5d | %4d | %4d | %4d | %8d | %7d | %4d | %6d",
			med.ventana, med.pasos, med.heapKiB, med.heapObjs, med.totalKiB,
			med.gcs, med.diag, med.svcs, med.mensajes, med.heapMapa, med.heapBloques,
			med.colaToques, med.pilaMarcos)
	}

	for _, med := range mediciones {
		if med.diag > maxEventosDiag {
			t.Errorf("ventana %d: diag = %d supera el buffer circular de %d", med.ventana, med.diag, maxEventosDiag)
		}
		if med.svcs > maxColaHistorial || med.mensajes > maxColaHistorial {
			t.Errorf("ventana %d: historial SVCs=%d mensajes=%d supera %d",
				med.ventana, med.svcs, med.mensajes, maxColaHistorial)
		}
		if med.colaToques != 0 || med.pilaMarcos != 0 {
			t.Errorf("ventana %d: colaToques=%d pilaMarcos=%d deberían estar vacías",
				med.ventana, med.colaToques, med.pilaMarcos)
		}
	}

	// Aplicación del criterio a través de la función pura, con resta firmada.
	fuga, razon := criterioFugaMemoria(mediciones)
	if fuga {
		t.Fatalf("FUGA: %s; tabla anterior", razon)
	}
	t.Logf("VEREDICTO: crecimiento estable (no se demuestra fuga). Margen=%d KiB/ventana; "+
		"caché acotada conocida: core/diagnostico.go:25 (maxEventos=%d) y maquina/maquina.go:1595,1604 (recorte a %d); %s",
		margenKiB, maxEventosDiag, maxColaHistorial, razon)
}

// TestCriterioFugaMemoria fija el comportamiento del criterio con series
// sintéticas. El caso "descenso" es el que fallaba con resta uint64: la caída
// de 1400 a 1300 KiB debe dar -100, no un salto gigante que disparara fuga.
func TestCriterioFugaMemoria(t *testing.T) {
	casos := []struct {
		nombre      string
		heaps       []uint64
		fuga        bool
		incrementos []int64
	}{
		{nombre: "descenso", heaps: []uint64{1000, 1200, 1400, 1300, 1250}, fuga: false, incrementos: []int64{200, 200, -100, -50}},
		{nombre: "descenso_brusco", heaps: []uint64{100, 300, 500, 100, 300}, fuga: false, incrementos: []int64{200, 200, -400, 200}},
		{nombre: "fuga_sostenida", heaps: []uint64{100, 200, 400, 600, 800}, fuga: true, incrementos: []int64{100, 200, 200, 200}},
		{nombre: "estable", heaps: []uint64{100, 300, 301, 302, 302}, fuga: false, incrementos: []int64{200, 1, 1, 0}},
		{nombre: "insuficientes", heaps: []uint64{100, 300, 500}, fuga: false, incrementos: []int64{200, 200}},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			mediciones := make([]medicionMemoria, len(caso.heaps))
			for i, heap := range caso.heaps {
				mediciones[i] = medicionMemoria{ventana: i, heapKiB: heap}
			}
			incrementos := incrementosMemoria(mediciones)
			if len(incrementos) != len(caso.incrementos) {
				t.Fatalf("incrementos = %v, esperado %v", incrementos, caso.incrementos)
			}
			for i, incremento := range incrementos {
				if incremento != caso.incrementos[i] {
					t.Fatalf("incremento %d = %d, esperado %d (serie %v)", i, incremento, caso.incrementos[i], caso.heaps)
				}
			}
			fuga, razon := criterioFugaMemoria(mediciones)
			if caso.nombre == "fuga_sostenida" && !fuga {
				t.Fatalf("crecimiento sostenido no marcado como fuga: %s", razon)
			}
			if caso.nombre == "descenso" && incrementos[2] != -100 {
				t.Fatalf("el descenso no se evaluó como descenso: %d", incrementos[2])
			}
			if fuga != caso.fuga {
				t.Fatalf("fuga = %v (%s), esperado %v", fuga, razon, caso.fuga)
			}
			if caso.nombre == "insuficientes" && !strings.Contains(razon, "4 ventanas") {
				t.Fatalf("razón para serie corta = %q, debe indicar el mínimo real", razon)
			}
			t.Logf("heaps=%v incrementos=%v fuga=%v razón=%s", caso.heaps, incrementos, fuga, razon)
		})
	}
}
