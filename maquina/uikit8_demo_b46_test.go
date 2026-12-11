package maquina

import (
	"testing"
)

// cargarUIKit8B46 ejecuta la octava escena web (web/demos/uikit8.json,
// generada por cmd/genbin) por la MISMA vía de carga que la web
// (loader JSON -> Ejecutar), sin montar HLE a mano.
func cargarUIKit8B46(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit8")); err != nil {
		t.Fatalf("cargar uikit8: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit8: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraTapB46 localiza lo creado por la demo (ventana, vista
// objetivo y tap recognizer adjunto), sin fijar nada a mano.
func estructuraTapB46(t *testing.T, m *Maquina) (vistaObj, recogObj uint32, impTap uint32) {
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
	if got := m.HLE.Instancias[recogObj]; got != "UITapGestureRecognizer" {
		t.Fatalf("clase del recognizer = %q, esperado UITapGestureRecognizer", got)
	}
	if !recog.EsTap {
		t.Fatal("el recognizer de la demo no quedó marcado como tap (EsTap=false)")
	}
	if recog.Target != ventana || recog.Accion != "alTocar:" || recog.Estado != gestoPosible {
		t.Fatalf("recognizer target=0x%X accion=%q estado=%d, esperado ventana/alTocar:/possible",
			recog.Target, recog.Accion, recog.Estado)
	}
	if !containsUint32(vista.Gestos, recogObj) {
		t.Fatalf("vista.Gestos = %v, esperado contener 0x%X", vista.Gestos, recogObj)
	}
	impTap = m.HLE.Metodos["UIWindow"]["alTocar:"]
	if impTap == 0 {
		t.Fatal("el IMP alTocar: no está registrado en UIWindow (target = ventana)")
	}
	return vistaObj, recogObj, impTap
}

// TestDemoUIKit8B46 (B46): la demo crea por svc #7 la ventana, la
// UIView objetivo y un UITapGestureRecognizer con
// initWithTarget:action: + addGestureRecognizer: (semántica B45,
// umbral declarado de 10 pt euclídeos en el modelo). Tras cargar
// (sin fijar UIActiva: la promoción V5 actúa en el primer toque,
// como en B44):
//
//	(a) tap limpio ⇒ dispatch UNA vez con recognized (3) leído
//	    DENTRO del callback: el IMP real de la demo llama al getter
//	    state vía svc #7 durante su ejecución y el test lee r0 en
//	    el instante en que el getter retorna (PC = IMP+0x10: mov
//	    r0,r2 + movw/movt r1 + svc #7; método B42-condiciones/B44),
//	    con marca «TAP» por _NSLog al retornar;
//	(b) arrastre que supera el umbral ⇒ sin dispatch (control
//	    negativo en carga fresca).
func TestDemoUIKit8B46(t *testing.T) {
	m := cargarUIKit8B46(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impTap := estructuraTapB46(t, m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes antes del tap = %q, esperado ninguno", m.Mensajes)
	}
	t.Logf("uikit8-demo: ventana=0x%X vista=0x%X tap=0x%X IMP=0x%X",
		ventana, vistaObj, recogObj, impTap)

	// (a) Tap limpio: began sin dispatch (tracking en possible),
	// ended dentro del umbral reconoce con estado 3 en callback.
	enviarPanB27(t, m, "began", 120, 140)
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatal("began no capturó el tap recognizer de la demo")
	}
	if m.Registros.R[15] == impTap {
		t.Fatal("el tap despachó ya en began (debe esperar al ended)")
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado durante el tracking = %d, esperado possible(0)", got)
	}
	enviarPanB27(t, m, "ended", 121, 141)
	if m.Registros.R[15] != impTap {
		t.Fatalf("ended limpio: PC=0x%X, esperado el IMP de la demo 0x%X", m.Registros.R[15], impTap)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impTap+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impTap+0x10 {
		t.Fatalf("el IMP no alcanzó el retorno del getter state (PC=0x%X)", m.Registros.R[15])
	}
	if dentro := int(m.Registros.R[0]); dentro != gestoRecognized {
		t.Fatalf("estado leído dentro del callback = %d, esperado recognized(3)", dentro)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatal("el IMP no retornó (evento sigue activo)")
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "TAP" {
		t.Fatalf("marcas tras reconocer = %q, esperado [TAP] por _NSLog", m.Mensajes)
	}
	if m.panRecogActivo {
		t.Fatal("tras reconocer el tracking sigue activo")
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoRecognized {
		t.Fatalf("estado tras reconocer = %d, esperado recognized(3) hasta el siguiente began", got)
	}
	t.Logf("uikit8-tap: limpio en (121,141) reconocido con estado 3 leído en callback")

	// (b) Control negativo: en carga fresca, un arrastre que supera
	// el umbral de 10 pt (moved a +35) cancela sin dispatch.
	m2 := cargarUIKit8B46(t)
	_, recogObj2, impTap2 := estructuraTapB46(t, m2)
	enviarPanB27(t, m2, "began", 120, 140)
	if !m2.panRecogActivo || m2.panRecogObj != recogObj2 {
		t.Fatal("began del arrastre no capturó el tap")
	}
	enviarPanB27(t, m2, "moved", 155, 140) // dx=35 > 10: cancela
	if m2.Registros.R[15] == impTap2 || len(m2.Mensajes) != 0 {
		t.Fatalf("arrastre despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	if m2.panRecogActivo {
		t.Fatal("el tracking sigue activo tras cancelar por umbral")
	}
	enviarPanB27(t, m2, "ended", 155, 140)
	if m2.Registros.R[15] == impTap2 || len(m2.Mensajes) != 0 {
		t.Fatalf("ended tras cancelar despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	if got := estadoPanB42(t, m2, recogObj2); got != gestoPosible {
		t.Fatalf("estado tras cancelar = %d, esperado possible(0)", got)
	}
	t.Logf("uikit8-tap-arrastre: moved a +35 cancela sin dispatch ni marca")
}
