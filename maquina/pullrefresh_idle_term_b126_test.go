package maquina

import (
	"testing"
)

// gestoEndedEnColaTerminadaB126 reproduce la secuencia natural
// hacia el bloque idle de despacharToquesUIKit y devuelve la
// máquina con el ended encolado y el flujo en `terminada`:
//
//  1. began+direto del pan sobre el scroll (captura panActivo y
//     pone el latch ToquesUIKit, dyld.go:5364-5369 — el propio
//     comentario B27 declara que ese latch existe para que el
//     guard del idle no cierre un pan en curso).
//  2. Un evento ocupado abierto con la maquinaria real
//     (iniciarEvento, preserva=false): el ended dy llega con el
//     bucle ocupado y se ENCOLA (tocoPendiente=true, coords del
//     ended guardadas, dyld.go:4493/4635).
//  3. Al cerrar el ocupado (EventoFin), FinalizarEvento deja
//     la máquina en terminada=true (marco sin preservar).
//
// Hecho medido (traza de exploración B126): en ese estado el
// bloque idle de despacharToquesUIKit NO consume el ended — su
// guard inicial exige !ToquesUIKit y el latch sigue a true
// desde la captura del pan (nadie lo libera en terminada: el
// único reset es el drenado FIFO de Paso, maquina.go:1114, y
// Paso no corre en terminada, maquina.go:954) — y el drenado
// FIFO tampoco entrega el ítem legado en terminada (solo
// bypass, maquina.go:1191+). El ended queda encolado sin
// consumir y el pan sin cerrar: rama inalcanzable sin falsear
// estado (limpiar el latch a mano) o sin arreglo de producción
// (tarea posterior, ver B.md B126). Este test fija ese hecho
// medido tal cual, sin afirmar disparo por esa rama.
func gestoEndedEnColaTerminadaB126(t *testing.T, m *Maquina, dy float32) {
	t.Helper()
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: began directo panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 100+dy)
	if len(m.colaToques) != 1 || !m.tocoPendiente {
		t.Fatalf("precondición: ended no quedó encolado (cola=%d tocoPendiente=%v)", len(m.colaToques), m.tocoPendiente)
	}
	cerrarEventoPanB27(m)
	if !m.terminada {
		t.Fatal("precondición: cerrar el ocupado sin preservar no dejó terminada=true")
	}
	if !m.panActivo {
		t.Fatal("precondición: el pan dejó de estar activo al terminar (esperado sigue vivo)")
	}
}

// TestPullIdleTerminadaAlcanzabilidadB126 (bloqueo asentado con
// evidencia, tests-only): el bloque idle de despacharToquesUIKit
// (ended por tocoPendiente consumido en idle) NO es alcanzable
// por la secuencia natural: tras el drenado/consumo idle
// (Ejecutar + DespacharEventoUI directos) el ended sigue
// encolado, el pan sigue activo y NADA dispara — ni dy>60
// habilitado, ni dy<=60, ni el subcaso deshabilitado (los tres
// comparten el mismo guard de latch: la rama nunca se abre).
// Se fija el hecho medido; el arreglo (liberar el latch al
// terminar un evento o entregar la cola legada en terminada)
// sería tarea posterior con su evidencia, sin tocar producción
// aquí por precaución.
func TestPullIdleTerminadaAlcanzabilidadB126(t *testing.T) {
	subcasos := []struct {
		nombre string
		dy     float32
		deshab bool
	}{
		{"dy100 habilitado", 100, false},
		{"dy60 exacto habilitado", 60, false},
		{"dy40 habilitado", 40, false},
		{"dy100 deshabilitado", 100, true},
	}
	for _, sc := range subcasos {
		m, _, ref := crearPullB115(t, true, true, 0)
		if sc.deshab {
			enviarMensajeHLE(t, m, ref, "setEnabled:", 0, 0, 0)
		}
		gestoEndedEnColaTerminadaB126(t, m, sc.dy)
		eventos0 := m.HLE.EventosBucle
		// Intentos de consumo idle: pasos de máquina (rama
		// terminada de Ejecutar -> AtenderFlujoEventos) y la
		// llamada idle directa que usan los tests B27.
		for i := 0; i < 10; i++ {
			_ = m.Ejecutar(1)
		}
		m.DespacharEventoUI()
		_ = m.Ejecutar(10)
		if refrescandoB74(t, m, ref) {
			t.Fatalf("%s: disparó por la rama idle en terminada (contra lo medido en exploración)", sc.nombre)
		}
		if !m.panActivo {
			t.Fatalf("%s: el pan se cerró en idle (esperado sigue activo, ended sin consumir)", sc.nombre)
		}
		if len(m.colaToques) != 1 {
			t.Fatalf("%s: cola=%d ítems tras el consumo idle, esperado 1 (ended nunca entregado)", sc.nombre, len(m.colaToques))
		}
		if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
			t.Fatalf("%s: delta EventosBucle=%d, esperado 0 medido", sc.nombre, delta)
		}
	}
	t.Logf("pull-idle-terminada: bloque idle inalcanzable medido (latch true + terminada sin drenado legado) en los 4 subcasos")
}
