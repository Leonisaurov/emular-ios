package maquina

import (
	"math"
	"testing"
)

// cargarUIKit17B63 ejecuta la decimoséptima escena web
// (web/demos/uikit17.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit17B63(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit17")); err != nil {
		t.Fatalf("cargar uikit17: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit17: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraEdgeB63 localiza la vista pegada al borde izquierdo y
// su edge-pan Left creados por la demo (sin fijar nada a mano).
func estructuraEdgeB63(t *testing.T, m *Maquina) (vistaObj, recogObj uint32, impEdge uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIView" {
			vistaObj = obj
		}
	}
	if vistaObj == 0 {
		t.Fatal("la demo no creó la UIView objetivo")
	}
	vista := m.HLE.Vistas[vistaObj]
	if vista.Rect != [4]float32{0, 20, 280, 280} || vista.Padre != ventana {
		t.Fatalf("vista objetivo rect=%v padre=0x%X, esperado (0,20,280,280) pegada a la izquierda de 0x%X",
			vista.Rect, vista.Padre, ventana)
	}
	var recog *PanRecogUI
	for obj, r := range m.HLE.PanRecogs {
		if r.Vista == vistaObj {
			recogObj, recog = obj, r
		}
	}
	if recog == nil {
		t.Fatal("la demo no adjuntó ningún recognizer a la vista")
	}
	if got := m.HLE.Instancias[recogObj]; got != "UIScreenEdgePanGestureRecognizer" {
		t.Fatalf("clase del recognizer = %q, esperado UIScreenEdgePanGestureRecognizer", got)
	}
	if !recog.EsEdgePan {
		t.Fatal("el recognizer de la demo no quedó marcado como edge-pan (EsEdgePan=false)")
	}
	if recog.Target != ventana || recog.Accion != "alBorde:" {
		t.Fatalf("recognizer target=0x%X accion=%q, esperado ventana/alBorde:",
			recog.Target, recog.Accion)
	}
	if recog.Bordes != bordeIzq {
		t.Fatalf("bordes configurados por la demo = %d, esperado Left (%d) vía setEdges:", recog.Bordes, bordeIzq)
	}
	if !containsUint32(vista.Gestos, recogObj) {
		t.Fatalf("vista.Gestos = %v, esperado contener 0x%X", vista.Gestos, recogObj)
	}
	impEdge = m.HLE.Metodos["UIWindow"]["alBorde:"]
	if impEdge == 0 {
		t.Fatal("el IMP alBorde: no está registrado en UIWindow (target = ventana)")
	}
	return vistaObj, recogObj, impEdge
}

// leerTransEdgeB63 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter translationInView: (IMP+0x10), devuelve la
// translation leída DENTRO del callback y drena el resto del IMP.
func leerTransEdgeB63(t *testing.T, m *Maquina, impEdge uint32, fase string) (float32, float32) {
	t.Helper()
	if m.Registros.R[15] != impEdge {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impEdge)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impEdge+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impEdge+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", fase, m.Registros.R[15])
	}
	dx := math.Float32frombits(m.Registros.R[0])
	dy := math.Float32frombits(m.Registros.R[1])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return dx, dy
}

// TestDemoUIKit17B63 ejecuta la decimoséptima escena web: la demo
// crea por svc #7 la ventana, la UIView pegada al borde izquierdo
// y un UIScreenEdgePanGestureRecognizer con edges=Left (semántica
// B62: banda inclusiva de 20 pt sobre el rect efectivo de la vista
// adjunta). Tras cargar (sin fijar UIActiva: la promoción V5 actúa
// en el primer toque) y enviar desde el test:
//
//	(a) began DENTRO de la banda (x=10) + moved ⇒ began/changed
//	    despachados con la translation acumulada leída DENTRO del
//	    IMP (getter translationInView: vía svc #7 durante el
//	    callback; PC = IMP+0x10), ended ⇒ ended y vuelta a
//	    possible, una marca «EDGE» por dispatch;
//	(b) control negativo en carga fresca: began FUERA de la banda
//	    (x=60, interior de la vista a >20 pt del borde) ⇒ sin
//	    captura ni dispatch.
func TestDemoUIKit17B63(t *testing.T) {
	m := cargarUIKit17B63(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impEdge := estructuraEdgeB63(t, m)
	enviarMensajeHLE(t, m, recogObj, "edges", 0, 0, 0)
	if m.Registros.R[0] != bordeIzq {
		t.Fatalf("getter edges = %d, esperado Left (%d) configurado por la demo",
			m.Registros.R[0], bordeIzq)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes antes del gesto = %q, esperado ninguno", m.Mensajes)
	}
	t.Logf("uikit17-demo: ventana=0x%X vista=0x%X edge=0x%X IMP=0x%X edges=Left",
		ventana, vistaObj, recogObj, impEdge)

	// (a) Began dentro de la banda Left (x∈[0,20] sobre la vista).
	enviarPanB27(t, m, "began", 10, 150)
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatal("began en banda no capturó el edge-pan de la demo")
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if dx, dy := leerTransEdgeB63(t, m, impEdge, "edge began"); dx != 0 || dy != 0 {
		t.Fatalf("edge began: translation en callback=(%v,%v), esperado (0,0)", dx, dy)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "EDGE" {
		t.Fatalf("marcas tras began=%q, esperado [EDGE] por _NSLog", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoBegan {
		t.Fatalf("estado tras began=%d, esperado began(1)", got)
	}
	t.Logf("uikit17-edge: began en banda con translation (0,0) leída dentro del IMP")

	enviarPanB27(t, m, "moved", 50, 170)
	if dx, dy := leerTransEdgeB63(t, m, impEdge, "edge moved"); dx != 40 || dy != 20 {
		t.Fatalf("edge moved: translation en callback=(%v,%v), esperado (40,20)", dx, dy)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoChanged {
		t.Fatalf("estado tras moved=%d, esperado changed(2)", got)
	}
	enviarPanB27(t, m, "ended", 50, 170)
	if m.Registros.R[15] != impEdge {
		t.Fatalf("edge ended: PC=0x%X, esperado el IMP 0x%X", m.Registros.R[15], impEdge)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatal("el IMP de ended no retornó (evento sigue activo)")
	}
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras ended=%q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el tracking sigue activo")
	}
	t.Logf("uikit17-edge: changed translation (40,20) en callback; ended a possible")

	// (b) Control negativo: began fuera de la banda en carga fresca.
	m2 := cargarUIKit17B63(t)
	_, recogObj2, impEdge2 := estructuraEdgeB63(t, m2)
	enviarPanB27(t, m2, "began", 60, 150)
	if m2.panRecogActivo && m2.panRecogObj == recogObj2 {
		t.Fatal("began fuera de banda capturó el edge-pan")
	}
	if m2.Registros.R[15] == impEdge2 {
		t.Fatal("began fuera de banda despachó al edge-pan")
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "moved", 90, 170)
	enviarPanB27(t, m2, "ended", 90, 170)
	if len(m2.Mensajes) != 0 {
		t.Fatalf("fuera de banda dejó marca: %q", m2.Mensajes)
	}
	if got := estadoPanB42(t, m2, recogObj2); got != gestoPosible {
		t.Fatalf("estado del edge tras gesto fuera de banda=%d, esperado possible(0)", got)
	}
	cerrarEventoPanB27(m2)
	t.Logf("uikit17-edge-fuerabanda: x=60 sin captura ni dispatch")
}
