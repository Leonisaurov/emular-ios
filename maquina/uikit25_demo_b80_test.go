package maquina

import (
	"math"
	"testing"
)

// cargarUIKit25B80 ejecuta la vigesimoquinta escena web
// (web/demos/uikit25.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit25B80(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit25")); err != nil {
		t.Fatalf("cargar uikit25: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit25: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraCancelsB80 localiza la ventana, la vista propia de la
// demo (VistaDemo) y su pan con cancels=false fijado por la demo.
func estructuraCancelsB80(t *testing.T, m *Maquina) (vistaObj, recogObj, impPan, impMov, impEnd uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj := range m.HLE.Vistas {
		if m.HLE.Instancias[obj] == "VistaDemo" {
			vistaObj = obj
		}
	}
	if vistaObj == 0 {
		t.Fatal("la demo no creó la vista propia VistaDemo")
	}
	vista := m.HLE.Vistas[vistaObj]
	if vista.Rect != [4]float32{20, 20, 280, 280} || vista.Padre != ventana {
		t.Fatalf("vista rect=%v padre=0x%X, esperado (20,20,280,280) de 0x%X",
			vista.Rect, vista.Padre, ventana)
	}
	for obj, r := range m.HLE.PanRecogs {
		if r.Vista == vistaObj {
			recogObj = obj
		}
	}
	if recogObj == 0 {
		t.Fatal("la demo no adjuntó ningún recognizer a la vista")
	}
	recog := m.HLE.PanRecogs[recogObj]
	if recog.Target != ventana || recog.Accion != "alMover:" {
		t.Fatalf("recognizer target=0x%X accion=%q, esperado ventana/alMover:", recog.Target, recog.Accion)
	}
	if recog.CancelaTouches {
		t.Fatal("el recognizer sigue en true: la demo no aplicó setCancelsTouchesInView:0")
	}
	impPan = m.HLE.Metodos["UIWindow"]["alMover:"]
	impMov = m.HLE.Metodos["VistaDemo"]["touchesMoved:withEvent:"]
	impEnd = m.HLE.Metodos["VistaDemo"]["touchesEnded:withEvent:"]
	if impPan == 0 || impMov == 0 || impEnd == 0 || impMov == impEnd {
		t.Fatalf("IMPs pan=0x%X moved=0x%X ended=0x%X, esperados registrados y distintos", impPan, impMov, impEnd)
	}
	return vistaObj, recogObj, impPan, impMov, impEnd
}

// leerTransCancelsB80 avanza dentro del IMP real del pan hasta
// justo tras el svc #7 del getter translationInView: (IMP+0x10)
// y devuelve la translation leída DENTRO del callback, sin
// drenar el resto del IMP.
func leerTransCancelsB80(t *testing.T, m *Maquina, impPan uint32, fase string) (float32, float32) {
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
	return math.Float32frombits(m.Registros.R[0]), math.Float32frombits(m.Registros.R[1])
}

// drenarEventoRealB80 ejecuta hasta que no quede evento activo
// (drena el IMP en curso, real o de la vista tras el drenado).
func drenarEventoRealB80(t *testing.T, m *Maquina) {
	t.Helper()
	for i := 0; i < 400 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatal("el evento no retornó (sigue activo tras drenar)")
	}
}

func marcasIgualesB80(m *Maquina, esperadas ...string) bool {
	if len(m.Mensajes) != len(esperadas) {
		return false
	}
	for i, s := range esperadas {
		if m.Mensajes[i] != s {
			return false
		}
	}
	return true
}

// TestDemoUIKit25B80 ejecuta la vigesimoquinta escena web: la
// demo crea por svc #7 la ventana, su vista propia VistaDemo
// (con IMPs touchesMoved/Ended reales que marcan VISTA-*), un
// UIPanGestureRecognizer adjunto a ella y fija
// setCancelsTouchesInView:0 desde su propio código (B79). Tras
// cargar (sin fijar UIActiva: la promoción V5 actúa en el primer
// toque):
//
//	(a) began+moved dentro de la vista + ended ⇒ el recognizer
//	    despacha began/changed/ended (translation leída dentro
//	    de su IMP) y la vista recibe moved/ended DESPUÉS del IMP
//	    del recognizer, en orden asertado por marcas; began NO
//	    llega a la vista (alcance B79 moved/ended);
//	(b) control en carga fresca con el flag a true por dispatch
//	    del test ⇒ la vista no recibe moved/ended y el pan
//	    despacha igual (línea base B78).
func TestDemoUIKit25B80(t *testing.T) {
	m := cargarUIKit25B80(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impPan, impMov, impEnd := estructuraCancelsB80(t, m)
	if cancelaB78(t, m, recogObj) {
		t.Fatal("getter cancelsTouchesInView=true tras cargar, esperado false fijado por la demo")
	}
	t.Logf("uikit25-demo: ventana=0x%X vista=0x%X pan=0x%X impPan=0x%X impMov=0x%X impEnd=0x%X cancels=false",
		ventana, vistaObj, recogObj, impPan, impMov, impEnd)

	// Began: solo recognizer; la vista no recibe nada (alcance).
	enviarPanB27(t, m, "began", 120, 140)
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if dx, dy := leerTransCancelsB80(t, m, impPan, "pan began"); dx != 0 || dy != 0 {
		t.Fatalf("began: translation en callback=(%v,%v), esperado (0,0)", dx, dy)
	}
	drenarEventoRealB80(t, m)
	if len(m.colaToques) != 0 {
		t.Fatalf("began encoló %d ítems, esperado 0 (sin bypass en began)", len(m.colaToques))
	}
	if !marcasIgualesB80(m, "PAN") {
		t.Fatalf("marcas tras began=%q, esperado [PAN] sin vista", m.Mensajes)
	}

	// Moved: recognizer primero (translation en callback); al
	// cerrar su evento, el drenado entrega touchesMoved a la
	// vista destino y su marca llega después, en orden.
	enviarPanB27(t, m, "moved", 160, 160)
	if dx, dy := leerTransCancelsB80(t, m, impPan, "pan moved"); dx != 40 || dy != 20 {
		t.Fatalf("moved: translation en callback=(%v,%v), esperado (40,20)", dx, dy)
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass || m.colaToques[0].vista != vistaObj ||
		m.colaToques[0].sel != "touchesMoved:withEvent:" {
		t.Fatalf("cola tras moved=%+v, esperado 1 bypass a la vista de la demo", m.colaToques)
	}
	// Al drenar, el IMP del recognizer marca PAN y solo al cerrar
	// su evento el hook entrega a la vista (su marca va detrás).
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "PAN", "PAN", "VISTA-MOVED") {
		t.Fatalf("marcas tras moved completo=%q, esperado [PAN PAN VISTA-MOVED] en orden", m.Mensajes)
	}

	// Ended: recognizer ended y a possible; la vista recibe
	// touchesEnded tras su IMP, sin duplicar.
	enviarPanB27(t, m, "ended", 160, 160)
	if m.Registros.R[15] != impPan {
		t.Fatalf("ended: PC=0x%X, esperado el IMP del recognizer", m.Registros.R[15])
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "PAN", "PAN", "VISTA-MOVED", "PAN", "VISTA-ENDED") {
		t.Fatalf("marcas finales=%q, esperado [PAN PAN VISTA-MOVED PAN VISTA-ENDED]", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0", len(m.colaToques))
	}
	t.Logf("uikit25-doble: PAN began/changed/ended y VISTA-MOVED/ENDED tras cada IMP, en orden")

	// (b) Control negativo en carga fresca: flag a true por
	// dispatch del test sobre el recognizer de la demo ⇒ la vista
	// no recibe moved/ended y el pan despacha igual (base B78).
	m2 := cargarUIKit25B80(t)
	_, recogObj2, impPan2, _, _ := estructuraCancelsB80(t, m2)
	enviarMensajeHLE(t, m2, recogObj2, "setCancelsTouchesInView:", 1, 0, 0)
	if !cancelaB78(t, m2, recogObj2) {
		t.Fatal("control: el setter a 1 no fijó true por getter")
	}
	enviarPanB27(t, m2, "began", 120, 140)
	if dx, dy := leerTransCancelsB80(t, m2, impPan2, "control began"); dx != 0 || dy != 0 {
		t.Fatalf("control began: translation=(%v,%v), esperado (0,0)", dx, dy)
	}
	drenarEventoRealB80(t, m2)
	enviarPanB27(t, m2, "moved", 160, 160)
	if dx, dy := leerTransCancelsB80(t, m2, impPan2, "control moved"); dx != 40 || dy != 20 {
		t.Fatalf("control moved: translation=(%v,%v), esperado (40,20)", dx, dy)
	}
	if len(m2.colaToques) != 0 {
		t.Fatalf("control moved encoló %d, esperado 0 con flag true", len(m2.colaToques))
	}
	drenarEventoRealB80(t, m2)
	enviarPanB27(t, m2, "ended", 160, 160)
	if m2.Registros.R[15] != impPan2 {
		t.Fatalf("control ended: PC=0x%X, esperado el IMP del recognizer", m2.Registros.R[15])
	}
	drenarEventoRealB80(t, m2)
	if !marcasIgualesB80(m2, "PAN", "PAN", "PAN") {
		t.Fatalf("control: marcas=%q, esperado [PAN PAN PAN] sin ninguna de vista", m2.Mensajes)
	}
	if got := estadoPanB42(t, m2, recogObj2); got != gestoPosible {
		t.Fatalf("control: estado=%d, esperado possible(0)", got)
	}
	t.Logf("uikit25-control-true: sin entregas a la vista con flag true, pan intacto")
}
