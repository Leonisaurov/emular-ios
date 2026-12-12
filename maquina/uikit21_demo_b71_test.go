package maquina

import (
	"math"
	"testing"
)

// cargarUIKit21B71 ejecuta la vigesimoprimera escena web
// (web/demos/uikit21.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit21B71(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit21")); err != nil {
		t.Fatalf("cargar uikit21: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit21: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraEnabledB71 localiza la vista objetivo y el pan
// deshabilitado de la demo (sin fijar nada a mano).
func estructuraEnabledB71(t *testing.T, m *Maquina) (vistaObj, recogObj uint32, impPan uint32) {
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
	if vista.Rect != [4]float32{20, 20, 280, 280} || vista.Padre != ventana {
		t.Fatalf("vista objetivo rect=%v padre=0x%X, esperado (20,20,280,280) de 0x%X",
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
	if got := m.HLE.Instancias[recogObj]; got != "UIPanGestureRecognizer" {
		t.Fatalf("clase del recognizer = %q, esperado UIPanGestureRecognizer", got)
	}
	if recog.EsTap || recog.EsLongPress || recog.EsSwipe || recog.EsPinch || recog.EsRotation || recog.EsEdgePan || recog.EsPress {
		t.Fatalf("recognizer marcado con otro tipo: %+v, esperado pan puro", recog)
	}
	if recog.Target != ventana || recog.Accion != "alMover:" {
		t.Fatalf("recognizer target=0x%X accion=%q, esperado ventana/alMover:",
			recog.Target, recog.Accion)
	}
	if recog.Habilitado {
		t.Fatal("el recognizer sigue habilitado: la demo no aplicó setEnabled:0")
	}
	if !containsUint32(vista.Gestos, recogObj) {
		t.Fatalf("vista.Gestos = %v, esperado contener 0x%X", vista.Gestos, recogObj)
	}
	impPan = m.HLE.Metodos["UIWindow"]["alMover:"]
	if impPan == 0 {
		t.Fatal("el IMP alMover: no está registrado en UIWindow (target = ventana)")
	}
	return vistaObj, recogObj, impPan
}

// leerTransB71 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter translationInView: (IMP+0x10), devuelve la
// translation leída DENTRO del callback y drena el resto del IMP.
func leerTransB71(t *testing.T, m *Maquina, impPan uint32, fase string) (float32, float32) {
	t.Helper()
	if m.Registros.R[15] != impPan {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impPan)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impPan+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impPan+0x10 {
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

func habilitadoB71(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// TestDemoUIKit21B71 ejecuta la vigesimoprimera escena web: la
// demo crea por svc #7 la ventana, la UIView objetivo y un
// UIPanGestureRecognizer adjunto, y lo DESHABILITA con
// setEnabled:0 desde su propio código (semántica B70). Tras cargar
// (sin fijar UIActiva: la promoción V5 actúa en el primer toque):
//
//	(a) began dentro de la vista + moved ⇒ SIN captura ni dispatch
//	    del pan ni marca, con los toques cayendo al fallback sin
//	    handler (ToquesEntregados observable); isEnabled=false leído
//	    por getter svc #7 del objeto real de la demo;
//	(b) rehabilitar con setEnabled:1 enviado por el test vía
//	    _objc_msgSend sobre ese recognizer y repetir began+moved
//	    ⇒ began/changed despachados con la translation leída
//	    DENTRO del IMP y marca «PAN», ended a `possible`;
//	    isEnabled=true por getter tras rehabilitar.
func TestDemoUIKit21B71(t *testing.T) {
	m := cargarUIKit21B71(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impPan := estructuraEnabledB71(t, m)
	if habilitadoB71(t, m, recogObj) {
		t.Fatal("getter isEnabled=true tras cargar, esperado false fijado por la demo")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes tras cargar=%q, esperado ninguno", m.Mensajes)
	}
	t.Logf("uikit21-demo: ventana=0x%X vista=0x%X pan=0x%X IMP=0x%X deshabilitado por la demo",
		ventana, vistaObj, recogObj, impPan)

	// (a) Deshabilitado: sin captura ni dispatch; los toques caen al
	// fallback sin handler (ToquesEntregados observable del arnés).
	entregados0 := m.ToquesEntregados
	enviarPanB27(t, m, "began", 120, 140)
	if m.panRecogActivo && m.panRecogObj == recogObj {
		t.Fatal("began capturó el pan deshabilitado de la demo")
	}
	if m.Registros.R[15] == impPan {
		t.Fatal("began deshabilitado despachó al pan")
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	enviarPanB27(t, m, "moved", 160, 160)
	if m.Registros.R[15] == impPan || len(m.Mensajes) != 0 {
		t.Fatalf("moved deshabilitado despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := m.ToquesEntregados; got != entregados0+2 {
		t.Fatalf("toques entregados sin captura=%d, esperado %d (+began+moved al fallback)", got, entregados0+2)
	}
	enviarPanB27(t, m, "ended", 160, 160)
	if len(m.Mensajes) != 0 {
		t.Fatalf("ended deshabilitado dejó marca: %q", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado del pan deshabilitado=%d, esperado possible(0) sin tracking", got)
	}
	t.Logf("uikit21-deshabilitado: sin captura ni dispatch; began+moved caen al fallback observable")

	// (b) Rehabilitar por dispatch real sobre el objeto de la demo.
	enviarMensajeHLE(t, m, recogObj, "setEnabled:", 1, 0, 0)
	if !habilitadoB71(t, m, recogObj) {
		t.Fatal("tras setEnabled: 1 sigue deshabilitado por getter")
	}
	enviarPanB27(t, m, "began", 120, 140)
	if dx, dy := leerTransB71(t, m, impPan, "pan rehabilitado began"); dx != 0 || dy != 0 {
		t.Fatalf("rehabilitado began: translation en callback=(%v,%v), esperado (0,0)", dx, dy)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "PAN" {
		t.Fatalf("marcas tras began rehabilitado=%q, esperado [PAN]", m.Mensajes)
	}
	enviarPanB27(t, m, "moved", 160, 160)
	if dx, dy := leerTransB71(t, m, impPan, "pan rehabilitado moved"); dx != 40 || dy != 20 {
		t.Fatalf("rehabilitado moved: translation en callback=(%v,%v), esperado (40,20)", dx, dy)
	}
	enviarPanB27(t, m, "ended", 160, 160)
	if m.Registros.R[15] != impPan {
		t.Fatalf("rehabilitado ended: PC=0x%X, esperado el IMP", m.Registros.R[15])
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatal("el IMP de ended no retornó (evento sigue activo)")
	}
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras ended rehabilitado=%q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado tras ended rehabilitado=%d, esperado possible(0)", got)
	}
	t.Logf("uikit21-rehabilitado: began/moved despachan con translation en callback; ended a possible")
}
