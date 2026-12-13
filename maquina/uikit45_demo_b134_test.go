package maquina

import (
	"math"
	"testing"
)

// cargarUIKit45B134 ejecuta la cuadragésima quinta escena web
// (web/demos/uikit45.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit45B134(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit45")); err != nil {
		t.Fatalf("cargar uikit45: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit45: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// gestoPullDemoB134: began (160,100) -> moved (160,100+dy) ->
// ended ahí, vía directa (arnés B115). El rect del scroll de
// la escena es (0,0,320,240): todos los puntos caen dentro.
func gestoPullDemoB134(t *testing.T, m *Maquina, dy float32) {
	t.Helper()
	enviarPanB27(t, m, "began", 160, 100)
	enviarPanB27(t, m, "moved", 160, 100+dy)
	enviarPanB27(t, m, "ended", 160, 100+dy)
}

// TestDemoUIKit45B134 ejecuta la cuadragésima quinta escena
// web: la demo crea por svc #7 la ventana, un UIScrollView
// (0,0,320,240) contenido 320×600 vía setContentSize:
// (superficie B13, misma que fija la escena 3) hijo de la
// ventana, y un UIRefreshControl (20,20,200,36) ADJUNTO al
// scroll por jerarquía real (addSubview: con Padre==scroll,
// adjunto B115 — NO standalone de ventana como en la escena
// 42/B114—) con título «Actualizando» vía
// setAttributedTitle: (NSString de stringWithUTF8String:,
// superficie B74). Sin metodos: la evidencia es el getter
// isRefreshing. Tras cargar (sin fijar UIActiva: la promoción
// V5 actúa en el primer toque): refresh localizado por
// Padre==scroll leído del fixture (no por posición sola),
// isRefreshing=false, título por getter «Actualizando» y
// offset (0,0) por el getter contentOffset sret en el tope.
// Gestos directos desde el tope: dy=40 y dy=60 exacto ⇒ sin
// inicio; dy=100 ⇒ isRefreshing true una vez (tras el moved
// sobre-umbral, sostenido al continuar el pan y tras ended);
// endRefreshing apaga; con offset programático (0,66) el
// mismo dy=100 NO dispara (solo desde el tope). Umbral
// exacto 60 estricto (dy>60, B115). Delta EventosBucle 0 en
// todo el escenario (sin dispatch modelado).
func TestDemoUIKit45B134(t *testing.T) {
	m := cargarUIKit45B134(t)
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	var scrollObj, refObj uint32
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIScrollView" && v.Padre == ventana {
			scrollObj = obj
		}
	}
	if scrollObj == 0 {
		t.Fatal("la demo no creó ningún UIScrollView hijo de la ventana")
	}
	sv := m.HLE.Vistas[scrollObj]
	if sv.Rect != [4]float32{0, 0, 320, 240} || sv.ContentAncho != 320 || sv.ContentAlto != 600 {
		t.Fatalf("scroll rect=%v content=%v×%v, esperado (0,0,320,240) 320×600", sv.Rect, sv.ContentAncho, sv.ContentAlto)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIRefreshControl" && v.Padre == scrollObj {
			refObj = obj
		}
	}
	if refObj == 0 {
		t.Fatal("sin refresh con Padre==scroll (adjunto B115 no montado por la demo)")
	}
	if got := m.refrescoAdjunto(scrollObj); got != refObj {
		t.Fatalf("refrescoAdjunto(scroll)=0x%X, esperado el adjunto real 0x%X", got, refObj)
	}
	if refrescandoB74(t, m, refObj) {
		t.Fatal("isRefreshing inicial=true, esperado false (la demo no hace beginRefreshing)")
	}
	if titulo := m.claveDeObjeto(tituloPtrB74(t, m, refObj)); titulo != "Actualizando" {
		t.Fatalf("título=%q, esperado «Actualizando» fijado por la demo", titulo)
	}
	if offX, offY := offsetPorGetterB124(t, m, scrollObj); offX != 0 || offY != 0 {
		t.Fatalf("offset inicial=(%v,%v), esperado (0,0) en el tope", offX, offY)
	}
	t.Logf("uikit45-demo: ventana=0x%X scroll=0x%X refresh=0x%X adjunto titulo=Actualizando",
		ventana, scrollObj, refObj)

	eventos0 := m.HLE.EventosBucle
	// Conteo de arranques por transiciones observadas (B135):
	// tras CADA moved/ended se lee isRefreshing por getter y
	// se cuentan los bordes false→true, sin pasos ocultos
	// entre lecturas (mismo arnés B115 de lectura entre fases).
	arranques := 0
	previo := false
	contarPaso := func() {
		cur := refrescandoB74(t, m, refObj)
		if cur && !previo {
			arranques++
		}
		previo = cur
	}
	// Bajo umbral y umbral exacto: 0 transiciones en ambos.
	for _, dy := range []float32{40, 60} {
		enviarPanB27(t, m, "began", 160, 100)
		enviarPanB27(t, m, "moved", 160, 100+dy)
		contarPaso()
		enviarPanB27(t, m, "ended", 160, 100+dy)
		contarPaso()
		if refrescandoB74(t, m, refObj) {
			t.Fatalf("dy=%v inició, esperado false", dy)
		}
	}
	if arranques != 0 {
		t.Fatalf("arranques dy40/60=%d, esperado 0 transiciones observadas", arranques)
	}
	// Sobre umbral: exactamente 1 transición en todo el gesto.
	enviarPanB27(t, m, "began", 160, 100)
	enviarPanB27(t, m, "moved", 160, 200)
	contarPaso()
	if arranques != 1 {
		t.Fatalf("arranques tras primer moved sobre-umbral=%d, esperado 1", arranques)
	}
	enviarPanB27(t, m, "moved", 160, 230)
	contarPaso()
	enviarPanB27(t, m, "ended", 160, 230)
	contarPaso()
	if arranques != 1 {
		t.Fatalf("arranques tras gesto continuado=%d, esperado exactamente 1 (una vez por gesto)", arranques)
	}
	if !refrescandoB74(t, m, refObj) {
		t.Fatal("tras ended el refresco no quedó en curso, esperado true")
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	// endRefreshing apaga; desde no-tope el mismo gesto no dispara.
	enviarMensajeHLE(t, m, refObj, "endRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, refObj) {
		t.Fatal("endRefreshing no apagó tras el disparo, esperado false")
	}
	enviarMensajeHLE(t, m, scrollObj, "setContentOffset:", math.Float32bits(0), math.Float32bits(66), 0)
	if _, offY := offsetPorGetterB124(t, m, scrollObj); offY != 66 {
		t.Fatalf("offsetY tras setContentOffset 66=%v, esperado 66", offY)
	}
	// No-tope con conteo propio: 0 transiciones nuevas.
	arranquesNoTope := 0
	previoNoTope := refrescandoB74(t, m, refObj)
	contarNoTope := func() {
		cur := refrescandoB74(t, m, refObj)
		if cur && !previoNoTope {
			arranquesNoTope++
		}
		previoNoTope = cur
	}
	enviarPanB27(t, m, "began", 160, 100)
	enviarPanB27(t, m, "moved", 160, 200)
	contarNoTope()
	enviarPanB27(t, m, "ended", 160, 200)
	contarNoTope()
	if refrescandoB74(t, m, refObj) {
		t.Fatal("dy=100 desde no-tope (offset 66) disparó, esperado false (solo desde el tope)")
	}
	if arranquesNoTope != 0 {
		t.Fatalf("arranques no-tope=%d, esperado 0 transiciones observadas", arranquesNoTope)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("pull demo: delta EventosBucle=%d, esperado 0 sin dispatch modelado", delta)
	}
	t.Logf("uikit45-pull: dy40/60 sin inicio, dy100 en tope dispara una vez, no-tope sin disparo")
}
