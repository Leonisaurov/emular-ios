package maquina

import (
	"testing"
)

// gestoEndedEnColaTerminadaB126 reproduce la secuencia natural
// hacia la rama terminada y devuelve la máquina con el ended
// encolado y el flujo en `terminada`:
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
// B127: en terminada, AtenderFlujoEventos drena también la cola
// LEGADA (espejo del bypass B88): el ended se entrega por
// enviarToqueSelector (intercept del pan ended -> aplicarPan),
// donde el hook pull de B115 vive. El bloque
// despacharToquesUIKit sigue sin abrirse (su guard de latch
// intacto, intención B27 preservada): la vía abierta es el
// drenado en terminada, declarado.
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

// drenarTerminadaB127 conduce la máquina en terminada hasta
// vaciar la cola: Ejecutar en terminada pasa por
// AtenderFlujoEventos, que drena un ítem legado por llamada
// (B127) y despierta la máquina para la entrega.
func drenarTerminadaB127(t *testing.T, m *Maquina) {
	t.Helper()
	for i := 0; i < 600 && len(m.colaToques) > 0; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("la cola legada no drenó en terminada: quedan %d ítems", len(m.colaToques))
	}
}

// TestPullIdleTerminadaDisparaB127 (inversión de B126 como
// evidencia del arreglo B127): el mismo gesto que en B126 no
// disparaba (began directo -> ended encolado con bucle ocupado
// -> cierre sin preservar ⇒ terminada con panActivo y latch)
// ahora dispara exactamente una vez si dy>60 (isRefreshing
// true por getter svc #7 tras drenar en terminada, ended
// consumido y pan cerrado) y no dispara si dy<=60 (40 y 60
// exacto). Guarda B113 en esta vía: con el adjunto
// deshabilitado el mismo gesto no inicia; rehabilitar y
// repetir dispara una vez. Delta EventosBucle 0 en todos los
// subcasos (sin dispatch, como en B115-B117).
func TestPullIdleTerminadaDisparaB127(t *testing.T) {
	// dy > 60 habilitado: dispara una vez vía drenado en terminada.
	m1, _, ref1 := crearPullB115(t, true, true, 0)
	gestoEndedEnColaTerminadaB126(t, m1, 100)
	eventos1 := m1.HLE.EventosBucle
	if refrescandoB74(t, m1, ref1) {
		t.Fatal("precondición: ya refrescaba antes del drenado en terminada")
	}
	drenarTerminadaB127(t, m1)
	if !refrescandoB74(t, m1, ref1) {
		t.Fatal("terminada dy=100 habilitado no disparó tras drenar, esperado isRefreshing true (arreglo B127)")
	}
	if m1.panActivo {
		t.Fatal("tras drenar el ended en terminada el pan sigue activo, esperado cerrado")
	}
	if delta := m1.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("terminada dy=100: delta EventosBucle=%d, esperado 0", delta)
	}

	// dy <= 60 habilitado: sin inicio tras drenar.
	for _, dy := range []float32{40, 60} {
		m, _, ref := crearPullB115(t, true, true, 0)
		gestoEndedEnColaTerminadaB126(t, m, dy)
		eventosAntes := m.HLE.EventosBucle
		drenarTerminadaB127(t, m)
		if refrescandoB74(t, m, ref) {
			t.Fatalf("terminada dy=%v inició, esperado false (umbral estricto >60)", dy)
		}
		if m.panActivo {
			t.Fatalf("terminada dy=%v: el pan sigue activo tras drenar el ended, esperado cerrado", dy)
		}
		if delta := m.HLE.EventosBucle - eventosAntes; delta != 0 {
			t.Fatalf("terminada dy=%v: delta EventosBucle=%d, esperado 0", dy, delta)
		}
	}

	// Guarda B113 en terminada: deshabilitado no inicia;
	// rehabilitar y repetir el gesto dispara una vez.
	m2, _, ref2 := crearPullB115(t, true, true, 0)
	enviarMensajeHLE(t, m2, ref2, "setEnabled:", 0, 0, 0)
	gestoEndedEnColaTerminadaB126(t, m2, 100)
	eventos2 := m2.HLE.EventosBucle
	drenarTerminadaB127(t, m2)
	if refrescandoB74(t, m2, ref2) {
		t.Fatal("terminada dy=100 deshabilitado inició, esperado false (guarda B113)")
	}
	if delta := m2.HLE.EventosBucle - eventos2; delta != 0 {
		t.Fatalf("terminada deshabilitado: delta EventosBucle=%d, esperado 0", delta)
	}
	enviarMensajeHLE(t, m2, ref2, "setEnabled:", 1, 0, 0)
	gestoEndedEnColaTerminadaB126(t, m2, 100)
	drenarTerminadaB127(t, m2)
	if !refrescandoB74(t, m2, ref2) {
		t.Fatal("terminada rehabilitado dy=100 no disparó, esperado true una vez")
	}
	t.Logf("pull-terminada: dy100 dispara tras drenar legado en terminada, dy<=60 no, guarda B113 en terminada")
}
