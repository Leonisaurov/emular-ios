package maquina

import (
	"testing"
)

// encolarGestoPullB117 encola el gesto completo del pan
// (began/moved/ended en (160,100)->(160,100+dy)) por la vía de
// producción de la cola: abre primero un evento ocupado con la
// maquinaria real de eventos (iniciarEvento con preserva=true,
// como los recognizers: al cerrarlo la máquina no termina y
// Paso puede drenar), de modo que los EnviarToque* siguientes
// NO se entregan directos sino que entran en la cola FIFO
// (enviarToqueSelector con evento activo -> encolarToque,
// dyld.go:4493). Cierra el evento ocupado y devuelve con las
// 3 fases pendientes en colaToques, sin que nada se haya
// entregado todavía (aislamiento de la vía idle:
// panActivo=false y refresco intacto antes del drenado).
func encolarGestoPullB117(t *testing.T, m *Maquina, dy float32) {
	t.Helper()
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, true) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado (la cola no se forzaría)")
	}
	if !m.EventoActivo {
		t.Fatal("precondición: el evento ocupado no quedó activo (la cola no se forzaría)")
	}
	enviarPanB27(t, m, "began", 160, 100)
	enviarPanB27(t, m, "moved", 160, 100+dy)
	enviarPanB27(t, m, "ended", 160, 100+dy)
	if len(m.colaToques) != 3 {
		t.Fatalf("cola tras encolar=%d ítems, esperado 3 fases (began/moved/ended)", len(m.colaToques))
	}
	if m.colaToques[0].sel != "touchesBegan:withEvent:" ||
		m.colaToques[1].sel != "touchesMoved:withEvent:" ||
		m.colaToques[2].sel != "touchesEnded:withEvent:" {
		t.Fatalf("orden de cola inesperado: %+v", m.colaToques)
	}
	if m.panActivo {
		t.Fatal("el pan se capturó antes del drenado (la vía directa se coló)")
	}
	cerrarEventoPanB27(m)
	if m.EventoActivo {
		t.Fatal("el evento ocupado no se cerró (Paso no drenaría la cola)")
	}
	if m.terminada {
		t.Fatal("la máquina quedó terminada al cerrar el evento ocupado (Paso no drenaría la cola)")
	}
}

// drenarColaPullB117 ejecuta pasos hasta vaciar la cola (Paso
// drena un toque encolado por paso sin evento activo,
// maquina.go:1107, entregándolo por enviarToqueSelector: la
// misma cadena de intercept del pan que la vía directa).
func drenarColaPullB117(t *testing.T, m *Maquina) {
	t.Helper()
	for i := 0; i < 600 && len(m.colaToques) > 0; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("la cola no drenó en idle: quedan %d ítems", len(m.colaToques))
	}
}

// TestPullRefreshIdleB117 (límite asentado de B115, sin test
// separado): el disparo pull-to-refresh por la vía IDLE/cola.
// El gesto entra SOLO por la cola FIFO (encolado con el bucle
// ocupado, ver encolarGestoPullB117) y el disparo ocurre al
// drenar en Paso, no por la entrega directa de B115/B116 —
// aislamiento demostrable: antes del drenado hay 3 fases en
// colaToques, panActivo=false y ningún refresco iniciado.
// Sobre umbral (dy=100) dispara exactamente una vez tras
// drenar (isRefreshing true por getter svc #7); dy<=60 (40 y
// 60 exacto) no inicia. Guarda B113 en idle: con el adjunto
// deshabilitado el mismo gesto encolado no inicia, y
// rehabilitar + repetir por cola dispara una vez. Sin eventos
// despachados (delta EventosBucle 0, como en B115/B116).
func TestPullRefreshIdleB117(t *testing.T) {
	// dy <= 60 por cola: sin inicio tras drenar.
	m0, _, ref0 := crearPullB115(t, true, true, 0)
	encolarGestoPullB117(t, m0, 40)
	if m0.HLE.Vistas[ref0].Refrescando {
		t.Fatal("dy=40 encolado inició antes del drenado (la vía directa se coló)")
	}
	if refrescandoB74(t, m0, ref0) {
		t.Fatal("isRefreshing pre-drenado (dy=40)=true, esperado false")
	}
	drenarColaPullB117(t, m0)
	if refrescandoB74(t, m0, ref0) {
		t.Fatal("idle dy=40 bajo umbral inició tras drenar, esperado false")
	}
	encolarGestoPullB117(t, m0, 60)
	drenarColaPullB117(t, m0)
	if refrescandoB74(t, m0, ref0) {
		t.Fatal("idle dy=60 exacto inició (umbral estricto >60), esperado false")
	}
	if m0.panRefrescoHecho {
		t.Fatal("idle dy<=60 dejó el latch puesto, esperado limpio")
	}

	// dy > 60 por cola: dispara tras drenar, una sola vez.
	m1, _, ref1 := crearPullB115(t, true, true, 0)
	eventos1 := m1.HLE.EventosBucle
	encolarGestoPullB117(t, m1, 100)
	if m1.HLE.Vistas[ref1].Refrescando {
		t.Fatal("dy=100 encolado inició antes del drenado (aislamiento roto)")
	}
	drenarColaPullB117(t, m1)
	if !refrescandoB74(t, m1, ref1) {
		t.Fatal("idle dy=100 no disparó tras drenar, esperado isRefreshing true")
	}
	if !m1.panRefrescoHecho {
		t.Fatal("idle dy=100 no dejó el latch puesto tras disparar")
	}
	if delta := m1.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("idle sobre umbral: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Guarda B113 en idle: deshabilitado no inicia por cola;
	// rehabilitar y repetir por cola dispara una vez.
	m2, _, ref2 := crearPullB115(t, true, true, 0)
	enviarMensajeHLE(t, m2, ref2, "setEnabled:", 0, 0, 0)
	encolarGestoPullB117(t, m2, 100)
	drenarColaPullB117(t, m2)
	if refrescandoB74(t, m2, ref2) {
		t.Fatal("idle dy=100 deshabilitado inició, esperado false (guarda B113)")
	}
	if m2.panRefrescoHecho {
		t.Fatal("idle deshabilitado dejó el latch puesto, esperado limpio")
	}
	enviarMensajeHLE(t, m2, ref2, "setEnabled:", 1, 0, 0)
	encolarGestoPullB117(t, m2, 100)
	drenarColaPullB117(t, m2)
	if !refrescandoB74(t, m2, ref2) {
		t.Fatal("idle rehabilitado no disparó, esperado true una vez")
	}
	t.Logf("pull-idle: dy 40/60 encolados sin inicio, dy100 dispara tras drenar en idle y guarda B113 en idle")
}
