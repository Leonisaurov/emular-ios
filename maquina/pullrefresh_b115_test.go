package maquina

import (
	"math"
	"testing"
)

// crearPullB115 monta scroll (fixture B27: (0,0,320,240),
// contenido 400×400, offsetY inicial dado) y, si conRefresh, un
// UIRefreshControl creado por despacho real (alloc+initWithFrame:)
// adjunto por addSubview: al scroll (padreScroll=true) o a la
// ventana (standalone). Devuelve (máquina, scroll, refresh|0).
func crearPullB115(t *testing.T, conRefresh, padreScroll bool, offY float32) (*Maquina, uint32, uint32) {
	t.Helper()
	m, esc := crearScrollPanB27(t, 400, 400, true, 0, offY)
	var ref uint32
	if conRefresh {
		m.HLE.Clases[0x6000] = "UIRefreshControl"
		enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
		ref = m.Registros.R[0]
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(200))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
		enviarMensajeHLE(t, m, ref, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
		padre := uint32(0x8000)
		if padreScroll {
			padre = esc.scroll
		}
		enviarMensajeHLE(t, m, padre, "addSubview:", ref, 0, 0)
		if got := m.HLE.Vistas[ref].Padre; got != padre {
			t.Fatalf("adjunto: refresh Padre=0x%X, esperado 0x%X", got, padre)
		}
	}
	return m, esc.scroll, ref
}

// gestoPullB115: began en (160,100), moved hasta (160,100+dy) y
// ended ahí. El pan de scroll (B27) captura en began si el
// punto cae en el scroll desplazable (fixture: rect 320×240).
func gestoPullB115(t *testing.T, m *Maquina, dy float32) {
	t.Helper()
	enviarPanB27(t, m, "began", 160, 100)
	enviarPanB27(t, m, "moved", 160, 100+dy)
	enviarPanB27(t, m, "ended", 160, 100+dy)
}

// TestPullRefreshUmbralB115: umbral EXACTO 60 fijado por ambos
// lados — dy=40 bajo no dispara, dy=60 exacto tampoco (estricto
// >), dy=61 sí dispara una sola vez por gesto aunque el pan
// continúe (latch). Desde el tope (offsetY inicial 0), refresh
// adjunto habilitado por defecto. Sin eventos despachados
// (delta EventosBucle 0, declarado: sin delegate modelado).
func TestPullRefreshUmbralB115(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	if m.refrescoAdjunto(0x4300) != ref {
		t.Fatalf("adjunto: refrescoAdjunto(scroll)=0x%X, esperado el refresh 0x%X", m.refrescoAdjunto(0x4300), ref)
	}
	eventos0 := m.HLE.EventosBucle

	// Bajo umbral: dy=40 no dispara.
	gestoPullB115(t, m, 40)
	if refrescandoB74(t, m, ref) {
		t.Fatal("dy=40 bajo umbral disparó el refresco, esperado false")
	}
	if m.panRefrescoHecho {
		t.Fatal("dy=40 dejó el latch puesto, esperado limpio tras el gesto")
	}
	// En el umbral exacto: dy=60 tampoco (disparo estricto >60).
	gestoPullB115(t, m, 60)
	if refrescandoB74(t, m, ref) {
		t.Fatal("dy=60 exacto disparó (umbral declarado estricto >60), esperado false")
	}
	// Sobre umbral: dy=61 dispara tras el moved, una sola vez.
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo {
		t.Fatal("began sobre el scroll no capturó el pan")
	}
	if m.panRefrescoHecho {
		t.Fatal("latch puesto al empezar el gesto, esperado rearme en began")
	}
	enviarPanB27(t, m, "moved", 160, 161)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("dy=61 sobre umbral no disparó tras moved, esperado true")
	}
	if !m.panRefrescoHecho {
		t.Fatal("dy=61 no dejó el latch puesto tras disparar")
	}
	enviarPanB27(t, m, "moved", 160, 240)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("con el pan continuado el refresco se apagó, esperado true sostenido")
	}
	enviarPanB27(t, m, "ended", 160, 240)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("tras ended el refresco no quedó en curso, esperado true")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("pull: delta EventosBucle=%d, esperado 0 sin dispatch (sin delegate modelado, declarado)", delta)
	}
	t.Logf("pull-umbral: 40 no, 60 exacto no (estricto >60), 61 si una vez por gesto")
}

// TestPullRefreshDeshabilitadoB115: con el refresh adjunto
// deshabilitado (setEnabled:0, guarda B113) el mismo gesto
// sobre-umbral NO inicia y rehabilitar restaura el disparo.
// endRefreshing apaga y un nuevo gesto vuelve a disparar.
func TestPullRefreshDeshabilitadoB115(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	enviarMensajeHLE(t, m, ref, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle

	gestoPullB115(t, m, 100)
	if refrescandoB74(t, m, ref) {
		t.Fatal("gesto sobre-umbral con refresh deshabilitado inició, esperado false (guarda B113)")
	}
	if m.panRefrescoHecho {
		t.Fatal("deshabilitado dejó el latch puesto, esperado limpio (sin disparo)")
	}
	// Rehabilitar: el mismo gesto ahora dispara.
	enviarMensajeHLE(t, m, ref, "setEnabled:", 1, 0, 0)
	gestoPullB115(t, m, 100)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("gesto rehabilitado no disparó, esperado true")
	}
	// endRefreshing apaga y un nuevo gesto puede volver a disparar.
	enviarMensajeHLE(t, m, ref, "endRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("endRefreshing no apagó tras el disparo, esperado false")
	}
	gestoPullB115(t, m, 100)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("segundo gesto tras end no volvió a disparar, esperado true")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("pull deshabilitado/rehabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	t.Logf("pull-deshabilitado: sin inicio deshabilitado, rehabilita dispara y end+regesto redispara")
}

// TestPullRefreshSinAdjuntoB115: sin regresión — pan/scroll sin
// refresh adjunto se comporta como hoy (sin refresco espurio);
// un refresh standalone (Padre=ventana, sin scroll padre) no se
// dispara por gestos sobre el scroll; y desde fuera del tope
// (offsetY inicial ≠0) el pull tampoco dispara aunque el
// desplazamiento supere el umbral.
func TestPullRefreshSinAdjuntoB115(t *testing.T) {
	// Sin refresh en absoluto: el pan sigue desplazando (offset
	// clamp en el tope al tirar hacia abajo) y nada refresca.
	m0, scroll0, _ := crearPullB115(t, false, false, 0)
	gestoPullB115(t, m0, 100)
	for obj, v := range m0.HLE.Vistas {
		if v.Refrescando {
			t.Fatalf("sin adjunto: vista 0x%X refrescando espurio tras el pan", obj)
		}
	}
	if got := m0.HLE.Vistas[scroll0].ContentOffsetY; got != 0 {
		t.Fatalf("sin adjunto: offsetY=%v tras pull desde el tope, esperado 0 (clamp B27 intacto)", got)
	}

	// Standalone (Padre=ventana): el gesto sobre el scroll no lo dispara.
	m1, _, ref1 := crearPullB115(t, true, false, 0)
	if m1.refrescoAdjunto(0x4300) != 0 {
		t.Fatal("standalone no debió contar como adjunto del scroll")
	}
	gestoPullB115(t, m1, 100)
	if refrescandoB74(t, m1, ref1) {
		t.Fatal("refresh standalone disparó por gesto sobre el scroll, esperado false")
	}
	// Y beginRefreshing programático del standalone sigue (B74 intacto).
	enviarMensajeHLE(t, m1, ref1, "beginRefreshing", 0, 0, 0)
	if !refrescandoB74(t, m1, ref1) {
		t.Fatal("beginRefreshing programático del standalone no inició (B74 roto)")
	}

	// Desde fuera del tope (offsetY inicial 40): tirar 100 baja
	// el offset a 0 pero NO dispara (solo desde el tope).
	m2, scroll2, ref2 := crearPullB115(t, true, true, 40)
	gestoPullB115(t, m2, 100)
	if refrescandoB74(t, m2, ref2) {
		t.Fatal("pull desde fuera del tope disparó, esperado false (solo desde offsetY0==0)")
	}
	if got := m2.HLE.Vistas[scroll2].ContentOffsetY; got != 0 {
		t.Fatalf("offsetY tras pull desde 40=%v, esperado 0 (el pan sigue como B27)", got)
	}
	t.Logf("pull-sin-adjunto: sin refresco espurio, standalone intacto por gesto y no-tope sin disparo")
}
