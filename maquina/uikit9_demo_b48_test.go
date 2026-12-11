package maquina

import (
	"testing"
)

// cargarUIKit9B48 ejecuta la novena escena web (web/demos/uikit9.json,
// generada por cmd/genbin) por la MISMA vía de carga que la web
// (loader JSON -> Ejecutar), sin montar HLE a mano.
func cargarUIKit9B48(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit9")); err != nil {
		t.Fatalf("cargar uikit9: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit9: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraLPB48 localiza lo creado por la demo (ventana, vista
// objetivo y long-press adjunto), sin fijar nada a mano.
func estructuraLPB48(t *testing.T, m *Maquina) (vistaObj, recogObj uint32, impLP uint32) {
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
	if got := m.HLE.Instancias[recogObj]; got != "UILongPressGestureRecognizer" {
		t.Fatalf("clase del recognizer = %q, esperado UILongPressGestureRecognizer", got)
	}
	if !recog.EsLongPress {
		t.Fatal("el recognizer de la demo no quedó marcado como long-press (EsLongPress=false)")
	}
	if recog.Target != ventana || recog.Accion != "alPresionar:" || recog.Estado != gestoPosible {
		t.Fatalf("recognizer target=0x%X accion=%q estado=%d, esperado ventana/alPresionar:/possible",
			recog.Target, recog.Accion, recog.Estado)
	}
	if !containsUint32(vista.Gestos, recogObj) {
		t.Fatalf("vista.Gestos = %v, esperado contener 0x%X", vista.Gestos, recogObj)
	}
	impLP = m.HLE.Metodos["UIWindow"]["alPresionar:"]
	if impLP == 0 {
		t.Fatal("el IMP alPresionar: no está registrado en UIWindow (target = ventana)")
	}
	return vistaObj, recogObj, impLP
}

// estadoEnCallbackB48 avanza dentro del IMP real hasta justo tras
// el svc #7 del getter state (IMP+0x10), devuelve el estado leído
// DENTRO del callback y drena el resto del IMP (marca «LP» + bx lr).
func estadoEnCallbackB48(t *testing.T, m *Maquina, impLP uint32, fase string) int {
	t.Helper()
	if m.Registros.R[15] != impLP {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impLP)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impLP+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impLP+0x10 {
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

// drenarImpuestoB48 ejecuta el IMP hasta su retorno sin leer estado
// (para el dispatch ended, cuyo estado ya volvió a possible antes
// de ejecutar el IMP, como en B42/B47).
func drenarImpuestoB48(t *testing.T, m *Maquina, impLP uint32, fase string) {
	t.Helper()
	if m.Registros.R[15] != impLP {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impLP)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
}

// TestDemoUIKit9B48 (B48): la demo crea por svc #7 la ventana, la
// UIView objetivo y un UILongPressGestureRecognizer con
// initWithTarget:action: + addGestureRecognizer: (semántica B47:
// duración mínima de 100 pasos declarada, tolerancia 10 pt). Tras
// cargar (sin fijar UIActiva: la promoción V5 actúa en el primer
// toque, como en B44/B46) y avanzar pasos entre eventos con el
// arnés de B47:
//
//	(a) began + espera ≥100 pasos dentro de tolerancia + moved ⇒
//	    began despachado una vez con estado=began leído DENTRO del
//	    IMP (getter state vía svc #7 durante el callback; PC =
//	    IMP+0x10, método B42-condiciones/B44/B46), moved ⇒ changed
//	    (estado 2 también leído dentro), ended ⇒ ended y vuelta a
//	    possible; una marca «LP» por dispatch vía _NSLog;
//	(b) control negativo en carga fresca: soltar antes de la
//	    duración mínima (40 < 100 pasos) ⇒ sin dispatch ni marca.
func TestDemoUIKit9B48(t *testing.T) {
	m := cargarUIKit9B48(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impLP := estructuraLPB48(t, m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes antes de la pulsación = %q, esperado ninguno", m.Mensajes)
	}
	t.Logf("uikit9-demo: ventana=0x%X vista=0x%X longpress=0x%X IMP=0x%X",
		ventana, vistaObj, recogObj, impLP)

	// (a) Secuencia completa con la duración cumplida.
	enviarPanB27(t, m, "began", 120, 140)
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatal("began no capturó el long-press de la demo")
	}
	if m.Registros.R[15] == impLP {
		t.Fatal("el long-press despachó ya en began (debe esperar a la duración)")
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado durante el tracking = %d, esperado possible(0)", got)
	}

	avanzarPasosB47(m, 120)
	enviarPanB27(t, m, "moved", 123, 144)
	if dentro := estadoEnCallbackB48(t, m, impLP, "reconocimiento"); dentro != gestoBegan {
		t.Fatalf("estado leído dentro del IMP al reconocer = %d, esperado began(1)", dentro)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "LP" {
		t.Fatalf("marcas tras reconocer = %q, esperado [LP] por _NSLog", m.Mensajes)
	}
	if !m.panRecogActivo {
		t.Fatal("tras reconocer el tracking no sigue activo")
	}
	t.Logf("uikit9-longpress: began leído en callback con estado 1 tras 120>=100 pasos")

	enviarPanB27(t, m, "moved", 180, 180)
	if dentro := estadoEnCallbackB48(t, m, impLP, "changed"); dentro != gestoChanged {
		t.Fatalf("estado leído dentro del IMP en changed = %d, esperado changed(2)", dentro)
	}
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas tras changed = %q, esperado 2", m.Mensajes)
	}

	enviarPanB27(t, m, "ended", 180, 180)
	drenarImpuestoB48(t, m, impLP, "ended")
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras ended = %q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado tras ended = %d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el tracking sigue activo")
	}
	t.Logf("uikit9-longpress: changed(2) y ended despachados; vuelta a possible")

	// (b) Control negativo: soltar antes de la duración mínima en
	// carga fresca ⇒ sin dispatch ni marca.
	m2 := cargarUIKit9B48(t)
	_, recogObj2, impLP2 := estructuraLPB48(t, m2)
	enviarPanB27(t, m2, "began", 120, 140)
	if !m2.panRecogActivo || m2.panRecogObj != recogObj2 {
		t.Fatal("began del control negativo no capturó el long-press")
	}
	avanzarPasosB47(m2, 40)
	enviarPanB27(t, m2, "ended", 120, 140)
	if m2.Registros.R[15] == impLP2 || len(m2.Mensajes) != 0 {
		t.Fatalf("soltado pronto despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	if m2.panRecogActivo {
		t.Fatal("tras soltar pronto el tracking sigue activo")
	}
	if got := estadoPanB42(t, m2, recogObj2); got != gestoPosible {
		t.Fatalf("estado tras soltar pronto = %d, esperado possible(0)", got)
	}
	t.Logf("uikit9-longpress-pronto: 40<100 pasos suelta sin dispatch ni marca")
}
