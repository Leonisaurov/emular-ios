package maquina

import (
	"testing"
)

// gestoPullEndedOnlyB116: began en (160,100) y ended directo en
// (160,100+dy) SIN ningún moved intermedio — vía ended aislada
// (el ended con desplazamiento llama aplicarPan antes de soltar,
// dyld.go intercept del pan de scroll). Sin refresh adjunto en
// el gesto no hay moved que dispare: si el refresco inicia, solo
// pudo ser la vía ended.
func gestoPullEndedOnlyB116(t *testing.T, m *Maquina, dy float32) {
	t.Helper()
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo {
		t.Fatal("began sobre el scroll no capturó el pan (precondición del gesto ended-only)")
	}
	enviarPanB27(t, m, "ended", 160, 100+dy)
}

// TestPullRefreshEndedOnlyB116 (deuda menor B115): el disparo
// pull-to-refresh por la vía ENDED, sin moved intermedio —
// began→ended con dy>60 dispara exactamente una vez (getter
// isRefreshing true tras el ended, latch puesto); con dy≤60
// (40 y 60 exacto) no inicia. Con el refresh adjunto
// deshabilitado (guarda B113) el mismo ended dy>60 no inicia,
// y rehabilitar + repetir el gesto dispara una vez. Sin
// eventos despachados (delta EventosBucle 0, como en B115).
func TestPullRefreshEndedOnlyB116(t *testing.T) {
	// dy <= 60 sin moved: sin inicio (bajo umbral y exacto).
	m0, _, ref0 := crearPullB115(t, true, true, 0)
	eventos0 := m0.HLE.EventosBucle
	gestoPullEndedOnlyB116(t, m0, 40)
	if refrescandoB74(t, m0, ref0) {
		t.Fatal("ended-only dy=40 bajo umbral inició, esperado false")
	}
	gestoPullEndedOnlyB116(t, m0, 60)
	if refrescandoB74(t, m0, ref0) {
		t.Fatal("ended-only dy=60 exacto inició (umbral estricto >60), esperado false")
	}
	if m0.panRefrescoHecho {
		t.Fatal("ended-only dy<=60 dejó el latch puesto, esperado limpio")
	}
	if delta := m0.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("ended-only bajo umbral: delta EventosBucle=%d, esperado 0", delta)
	}

	// dy > 60 sin moved: dispara una vez por la vía ended.
	m1, _, ref1 := crearPullB115(t, true, true, 0)
	eventos1 := m1.HLE.EventosBucle
	gestoPullEndedOnlyB116(t, m1, 100)
	if !refrescandoB74(t, m1, ref1) {
		t.Fatal("ended-only dy=100 no disparó por la vía ended, esperado isRefreshing true")
	}
	if !m1.panRefrescoHecho {
		t.Fatal("ended-only dy=100 no dejó el latch puesto tras disparar")
	}
	if delta := m1.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("ended-only sobre umbral: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Guarda B113 en ended-only: deshabilitado no inicia;
	// rehabilitar y repetir el mismo gesto dispara una vez.
	m2, _, ref2 := crearPullB115(t, true, true, 0)
	enviarMensajeHLE(t, m2, ref2, "setEnabled:", 0, 0, 0)
	gestoPullEndedOnlyB116(t, m2, 100)
	if refrescandoB74(t, m2, ref2) {
		t.Fatal("ended-only dy=100 deshabilitado inició, esperado false (guarda B113)")
	}
	if m2.panRefrescoHecho {
		t.Fatal("ended-only deshabilitado dejó el latch puesto, esperado limpio")
	}
	enviarMensajeHLE(t, m2, ref2, "setEnabled:", 1, 0, 0)
	gestoPullEndedOnlyB116(t, m2, 100)
	if !refrescandoB74(t, m2, ref2) {
		t.Fatal("ended-only rehabilitado no disparó, esperado true una vez")
	}
	t.Logf("pull-ended-only: dy 40/60 sin inicio, dy100 dispara por ended sin moved y guarda B113 en ended")
}
