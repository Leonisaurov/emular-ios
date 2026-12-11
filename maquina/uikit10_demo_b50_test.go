package maquina

import (
	"testing"
)

// cargarUIKit10B50 ejecuta la décima escena web (web/demos/uikit10.json,
// generada por cmd/genbin) por la MISMA vía de carga que la web
// (loader JSON -> Ejecutar), sin montar HLE a mano.
func cargarUIKit10B50(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit10")); err != nil {
		t.Fatalf("cargar uikit10: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit10: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraSwipeB50 localiza lo creado por la demo (ventana, vista
// objetivo y swipe adjunto con dirección Right), sin fijar nada a mano.
func estructuraSwipeB50(t *testing.T, m *Maquina) (vistaObj, recogObj uint32, impSwipe uint32) {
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
	if got := m.HLE.Instancias[recogObj]; got != "UISwipeGestureRecognizer" {
		t.Fatalf("clase del recognizer = %q, esperado UISwipeGestureRecognizer", got)
	}
	if !recog.EsSwipe {
		t.Fatal("el recognizer de la demo no quedó marcado como swipe (EsSwipe=false)")
	}
	if recog.Target != ventana || recog.Accion != "alDeslizar:" || recog.Estado != gestoPosible {
		t.Fatalf("recognizer target=0x%X accion=%q estado=%d, esperado ventana/alDeslizar:/possible",
			recog.Target, recog.Accion, recog.Estado)
	}
	if recog.Direcciones != swipeDirRight {
		t.Fatalf("direcciones configuradas por la demo = %d, esperado Right (%d) vía setDirection:",
			recog.Direcciones, swipeDirRight)
	}
	if !containsUint32(vista.Gestos, recogObj) {
		t.Fatalf("vista.Gestos = %v, esperado contener 0x%X", vista.Gestos, recogObj)
	}
	impSwipe = m.HLE.Metodos["UIWindow"]["alDeslizar:"]
	if impSwipe == 0 {
		t.Fatal("el IMP alDeslizar: no está registrado en UIWindow (target = ventana)")
	}
	return vistaObj, recogObj, impSwipe
}

// estadoEnCallbackB50 avanza dentro del IMP real hasta justo tras
// el svc #7 del getter state (IMP+0x10), devuelve el estado leído
// DENTRO del callback y drena el resto del IMP (marca «SWIPE»).
func estadoEnCallbackB50(t *testing.T, m *Maquina, impSwipe uint32, fase string) int {
	t.Helper()
	if m.Registros.R[15] != impSwipe {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impSwipe)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impSwipe+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impSwipe+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter state (PC=0x%X)", fase, m.Registros.R[15])
	}
	estadoDentro := int(m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return estadoDentro
}

// TestDemoUIKit10B50 (B50): la demo crea por svc #7 la ventana, la
// UIView objetivo y un UISwipeGestureRecognizer con
// initWithTarget:action:, setDirection: Right y
// addGestureRecognizer: (semántica B49: umbral longitudinal ≥30 pt,
// transversal ≤15 pt declarados). Tras cargar (sin fijar UIActiva:
// la promoción V5 actúa en el primer toque, como en B44/B46/B48):
//
//	(a) swipe en la dirección configurada (moved a +35/+2) ⇒
//	    dispatch UNA vez con recognized (3) leído DENTRO del IMP
//	    (getter state vía svc #7 durante el callback; PC =
//	    IMP+0x10, método B42-condiciones/B44), marca «SWIPE» por
//	    _NSLog; el ended posterior vuelve a possible sin segundo
//	    dispatch;
//	(b) control negativo en carga fresca: desplazamiento bajo
//	    umbral (+18) ⇒ sin dispatch ni marca.
func TestDemoUIKit10B50(t *testing.T) {
	m := cargarUIKit10B50(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impSwipe := estructuraSwipeB50(t, m)
	enviarMensajeHLE(t, m, recogObj, "direction", 0, 0, 0)
	if m.Registros.R[0] != swipeDirRight {
		t.Fatalf("getter direction = %d, esperado Right (%d) configurado por la demo",
			m.Registros.R[0], swipeDirRight)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes antes del swipe = %q, esperado ninguno", m.Mensajes)
	}
	t.Logf("uikit10-demo: ventana=0x%X vista=0x%X swipe=0x%X IMP=0x%X dir=Right",
		ventana, vistaObj, recogObj, impSwipe)

	// (a) Swipe en la dirección configurada.
	enviarPanB27(t, m, "began", 120, 140)
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatal("began no capturó el swipe de la demo")
	}
	if m.Registros.R[15] == impSwipe {
		t.Fatal("el swipe despachó ya en began")
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado durante el tracking = %d, esperado possible(0)", got)
	}
	enviarPanB27(t, m, "moved", 155, 142)
	if dentro := estadoEnCallbackB50(t, m, impSwipe, "reconocimiento"); dentro != gestoRecognized {
		t.Fatalf("estado leído dentro del IMP = %d, esperado recognized(3)", dentro)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "SWIPE" {
		t.Fatalf("marcas tras reconocer = %q, esperado [SWIPE] por _NSLog", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoRecognized {
		t.Fatalf("estado tras reconocer = %d, esperado recognized(3) hasta el ended", got)
	}
	enviarPanB27(t, m, "ended", 155, 142)
	if len(m.Mensajes) != 1 {
		t.Fatalf("el ended re-despachó: %q", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado tras ended = %d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el tracking sigue activo")
	}
	t.Logf("uikit10-swipe: Right +35/+2 reconocido con estado 3 en callback; ended a possible")

	// (b) Control negativo: desplazamiento bajo umbral en carga fresca.
	m2 := cargarUIKit10B50(t)
	_, recogObj2, impSwipe2 := estructuraSwipeB50(t, m2)
	enviarPanB27(t, m2, "began", 120, 140)
	enviarPanB27(t, m2, "moved", 138, 140) // dx=18 < 30
	if m2.Registros.R[15] == impSwipe2 || len(m2.Mensajes) != 0 || !m2.panRecogActivo {
		t.Fatalf("bajo umbral: PC=0x%X mensajes=%q activo=%v, esperado tracking sin dispatch",
			m2.Registros.R[15], m2.Mensajes, m2.panRecogActivo)
	}
	enviarPanB27(t, m2, "ended", 138, 140)
	if m2.Registros.R[15] == impSwipe2 || len(m2.Mensajes) != 0 {
		t.Fatalf("soltado bajo umbral despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	if m2.panRecogActivo {
		t.Fatal("tras soltar bajo umbral el tracking sigue activo")
	}
	if got := estadoPanB42(t, m2, recogObj2); got != gestoPosible {
		t.Fatalf("estado tras soltar bajo umbral = %d, esperado possible(0)", got)
	}
	t.Logf("uikit10-swipe-bajoumbral: +18 suelta sin dispatch ni marca")
}
