package maquina

import (
	"testing"
)

// cargarUIKit18B65 ejecuta la decimoctava escena web
// (web/demos/uikit18.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit18B65(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit18")); err != nil {
		t.Fatalf("cargar uikit18: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit18: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraPressB65 localiza la vista objetivo y el press de la
// demo (sin fijar nada a mano) y devuelve su IMP registrado.
func estructuraPressB65(t *testing.T, m *Maquina) (vistaObj, recogObj uint32, impPress uint32) {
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
	if got := m.HLE.Instancias[recogObj]; got != "UIPressGestureRecognizer" {
		t.Fatalf("clase del recognizer = %q, esperado UIPressGestureRecognizer", got)
	}
	if !recog.EsPress {
		t.Fatal("el recognizer de la demo no quedó marcado como press (EsPress=false)")
	}
	if recog.Target != ventana || recog.Accion != "alPresionar:" {
		t.Fatalf("recognizer target=0x%X accion=%q, esperado ventana/alPresionar:",
			recog.Target, recog.Accion)
	}
	if !containsUint32(vista.Gestos, recogObj) {
		t.Fatalf("vista.Gestos = %v, esperado contener 0x%X", vista.Gestos, recogObj)
	}
	impPress = m.HLE.Metodos["UIWindow"]["alPresionar:"]
	if impPress == 0 {
		t.Fatal("el IMP alPresionar: no está registrado en UIWindow (target = ventana)")
	}
	return vistaObj, recogObj, impPress
}

// leerEstadoPressB65 avanza dentro del IMP real hasta justo tras
// el svc #7 del getter state (IMP+0x10), devuelve el estado leído
// DENTRO del callback y drena el resto del IMP.
func leerEstadoPressB65(t *testing.T, m *Maquina, impPress uint32, fase string) int {
	t.Helper()
	if m.Registros.R[15] != impPress {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impPress)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impPress+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impPress+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter state (PC=0x%X)", fase, m.Registros.R[15])
	}
	estado := int(m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return estado
}

// TestDemoUIKit18B65 ejecuta la decimoctava escena web: la demo
// crea por svc #7 la ventana, la UIView objetivo y un
// UIPressGestureRecognizer (semántica B64). Tras cargar (sin fijar
// UIActiva: la promoción V5 actúa en el primer toque) y enviar
// desde el test:
//
//	(a) began dentro de la vista + moved dentro de tolerancia +
//	    ended ⇒ began/changed/ended despachados con los estados
//	    1/2/3 LEÍDOS DENTRO del IMP (getter state vía svc #7
//	    durante el callback; PC = IMP+0x10), una marca «PRESS»
//	    por dispatch, y vuelta a `possible` al siguiente began
//	    (persistencia ended declarada en B64);
//	(b) control negativo en carga fresca: moved que supera la
//	    tolerancia (+20 > 10 pt) ⇒ cancelación sin ended del
//	    press ni marca nueva y estado de vuelta en `possible`.
func TestDemoUIKit18B65(t *testing.T) {
	m := cargarUIKit18B65(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impPress := estructuraPressB65(t, m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes antes de la presión = %q, esperado ninguno", m.Mensajes)
	}
	t.Logf("uikit18-demo: ventana=0x%X vista=0x%X press=0x%X IMP=0x%X",
		ventana, vistaObj, recogObj, impPress)

	// (a) Secuencia completa del press.
	enviarPanB27(t, m, "began", 120, 140)
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatal("began dentro de la vista no capturó el press de la demo")
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if got := leerEstadoPressB65(t, m, impPress, "press began"); got != gestoBegan {
		t.Fatalf("press began: estado leído en callback=%d, esperado began(1)", got)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "PRESS" {
		t.Fatalf("marcas tras began=%q, esperado [PRESS] por _NSLog", m.Mensajes)
	}
	t.Logf("uikit18-press: began con estado 1 leído dentro del IMP")

	enviarPanB27(t, m, "moved", 125, 143)
	if got := leerEstadoPressB65(t, m, impPress, "press moved"); got != gestoChanged {
		t.Fatalf("press moved: estado leído en callback=%d, esperado changed(2)", got)
	}
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas tras changed=%q, esperado 2", m.Mensajes)
	}

	enviarPanB27(t, m, "ended", 125, 143)
	if got := leerEstadoPressB65(t, m, impPress, "press ended"); got != gestoEnded {
		t.Fatalf("press ended: estado leído en callback=%d, esperado ended(3)", got)
	}
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras ended=%q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el tracking sigue activo")
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoEnded {
		t.Fatalf("estado tras ended=%d, esperado ended(3) persistente hasta el siguiente began", got)
	}
	t.Logf("uikit18-press: changed(2) y ended(3) leídos en callback")

	// (b) Control negativo: moved sobre tolerancia cancela sin ended.
	m2 := cargarUIKit18B65(t)
	_, recogObj2, impPress2 := estructuraPressB65(t, m2)
	enviarPanB27(t, m2, "began", 120, 140)
	if got := leerEstadoPressB65(t, m2, impPress2, "press cancel began"); got != gestoBegan {
		t.Fatalf("began del control: estado=%d, esperado began(1)", got)
	}
	enviarPanB27(t, m2, "moved", 140, 140) // dx=20 > 10: cancela y cae a la cadena normal
	if m2.panRecogActivo {
		t.Fatal("tras superar la tolerancia el tracking sigue activo")
	}
	if m2.Registros.R[15] == impPress2 || len(m2.Mensajes) != 1 {
		t.Fatalf("moved cancelado: PC=0x%X mensajes=%q, esperado sin ended del press ni marca nueva",
			m2.Registros.R[15], m2.Mensajes)
	}
	if got := estadoPanB42(t, m2, recogObj2); got != gestoPosible {
		t.Fatalf("estado tras cancelar=%d, esperado possible(0)", got)
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "ended", 140, 140)
	if len(m2.Mensajes) != 1 || m2.Registros.R[15] == impPress2 {
		t.Fatalf("ended posterior despachó al press: mensajes=%q PC=0x%X", m2.Mensajes, m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	t.Logf("uikit18-press-cancelado: moved +20 cancela sin ended ni marca nueva")
}
