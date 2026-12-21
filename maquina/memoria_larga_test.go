package maquina

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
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

	// Aplicación del criterio: incrementos de las tres últimas ventanas.
	if len(mediciones) < 4 {
		t.Fatalf("se necesitan al menos 3 ventanas, hay %d", len(mediciones)-1)
	}
	fuga := true
	for i := len(mediciones) - 3; i < len(mediciones); i++ {
		actual := mediciones[i].heapKiB - mediciones[i-1].heapKiB
		anterior := mediciones[i-1].heapKiB - mediciones[i-2].heapKiB
		if actual <= margenKiB || actual < anterior {
			fuga = false
			break
		}
	}
	if fuga {
		t.Fatalf("FUGA: heap tras GC crece de forma monotónica y sostenida más de %d KiB por ventana en las últimas ventanas; tabla anterior", margenKiB)
	}
	t.Logf("VEREDICTO: crecimiento estable (no se demuestra fuga). Margen=%d KiB/ventana; "+
		"caché acotada conocida: core/diagnostico.go:25 (maxEventos=%d) y maquina/maquina.go:1595,1604 (recorte a %d)",
		margenKiB, maxEventosDiag, maxColaHistorial)
}
