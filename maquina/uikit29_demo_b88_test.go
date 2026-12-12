package maquina

import (
	"testing"
)

// cargarUIKit29B88 ejecuta la vigesimonovena escena web
// (web/demos/uikit29.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit29B88(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit29")); err != nil {
		t.Fatalf("cargar uikit29: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit29: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraTapCancelsB88 localiza la ventana, la vista propia
// VistaDemo y su tap con cancels=false fijado por la demo.
func estructuraTapCancelsB88(t *testing.T, m *Maquina) (vistaObj, recogObj, impTap, impMov, impEnd uint32) {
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
	if !recog.EsTap || recog.Target != ventana || recog.Accion != "alTocar:" {
		t.Fatalf("recognizer=%+v, esperado tap puro target ventana acción alTocar:", recog)
	}
	if recog.CancelaTouches {
		t.Fatal("el tap sigue en true: la demo no aplicó setCancelsTouchesInView:0")
	}
	impTap = m.HLE.Metodos["UIWindow"]["alTocar:"]
	impMov = m.HLE.Metodos["VistaDemo"]["touchesMoved:withEvent:"]
	impEnd = m.HLE.Metodos["VistaDemo"]["touchesEnded:withEvent:"]
	if impTap == 0 || impMov == 0 || impEnd == 0 || impMov == impEnd {
		t.Fatalf("IMPs tap=0x%X moved=0x%X ended=0x%X, esperados registrados y distintos", impTap, impMov, impEnd)
	}
	return vistaObj, recogObj, impTap, impMov, impEnd
}

// TestDemoUIKit29B88 ejecuta la vigesimonovena escena web: la
// demo crea por svc #7 la ventana, su vista propia VistaDemo
// (con IMPs touchesMoved/Ended que marcan VISTA-*), un
// UITapGestureRecognizer adjunto a ella (IMP «alTocar:» que
// marca «TAP») y fija setCancelsTouchesInView:0 desde su
// propio código (B87). Secuencia exacta asertada en (a):
// began dentro de la vista (sin entrega) + moved dentro de
// tolerancia + ended ⇒ «VISTA-MOVED» (tras el moved, por el
// drenado de Paso), «TAP» una vez (recognized) y «VISTA-ENDED»
// tras su IMP. (b) Control en carga fresca con el flag a true
// por dispatch del test ⇒ solo «TAP», la vista no recibe nada.
func TestDemoUIKit29B88(t *testing.T) {
	m := cargarUIKit29B88(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impTap, impMov, impEnd := estructuraTapCancelsB88(t, m)
	if cancelaB78(t, m, recogObj) {
		t.Fatal("getter cancelsTouchesInView=true tras cargar, esperado false fijado por la demo")
	}
	t.Logf("uikit29-demo: ventana=0x%X vista=0x%X tap=0x%X impTap=0x%X impMov=0x%X impEnd=0x%X cancels=false",
		ventana, vistaObj, recogObj, impTap, impMov, impEnd)

	// Began dentro de la vista: captura sin entrega (alcance B87).
	enviarPanB27(t, m, "began", 120, 140)
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatal("began no capturó el tap de la demo")
	}
	if len(m.colaToques) != 0 || len(m.Mensajes) != 0 {
		t.Fatalf("began: cola=%d marcas=%q, esperado sin entrega a la vista", len(m.colaToques), m.Mensajes)
	}

	// Moved dentro de tolerancia (dx=3, dy=2): encola bypass a la
	// vista destino; el drenado de Paso entrega touchesMoved y
	// su marca llega antes que ninguna del tap.
	enviarPanB27(t, m, "moved", 123, 142)
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass || m.colaToques[0].vista != vistaObj ||
		m.colaToques[0].sel != "touchesMoved:withEvent:" {
		t.Fatalf("cola tras moved=%+v, esperado 1 bypass a la vista de la demo", m.colaToques)
	}
	for i := 0; i < 50 && m.Registros.R[15] != impMov; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impMov {
		t.Fatalf("tras moved: PC=0x%X, esperado el IMP touchesMoved de la vista 0x%X", m.Registros.R[15], impMov)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("al llegar a la vista: marcas=%q, esperado ninguna aún (su IMP no ejecutó)", m.Mensajes)
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "VISTA-MOVED") {
		t.Fatalf("marcas tras moved=%q, esperado [VISTA-MOVED]", m.Mensajes)
	}
	if !m.panRecogActivo {
		t.Fatal("el tap dejó de trackear tras entregar moved a la vista")
	}

	// Ended limpio: recognized una vez primero (marca TAP); al
	// cerrar su evento, la vista recibe touchesEnded.
	enviarPanB27(t, m, "ended", 123, 142)
	if m.Registros.R[15] != impTap {
		t.Fatalf("ended: PC=0x%X, esperado el IMP del tap 0x%X primero", m.Registros.R[15], impTap)
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass || m.colaToques[0].vista != vistaObj ||
		m.colaToques[0].sel != "touchesEnded:withEvent:" {
		t.Fatalf("cola tras ended=%+v, esperado 1 bypass touchesEnded con destino la vista", m.colaToques)
	}
	for i := 0; i < 200 && m.Registros.R[15] != impEnd; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impEnd {
		t.Fatalf("tras cerrar recognized: PC=0x%X, esperado el IMP touchesEnded de la vista 0x%X", m.Registros.R[15], impEnd)
	}
	if !marcasIgualesB80(m, "VISTA-MOVED", "TAP") {
		t.Fatalf("marcas al llegar a ended de la vista=%q, esperado [VISTA-MOVED TAP]", m.Mensajes)
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "VISTA-MOVED", "TAP", "VISTA-ENDED") {
		t.Fatalf("marcas finales=%q, esperado [VISTA-MOVED TAP VISTA-ENDED] en orden", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoRecognized {
		t.Fatalf("estado tras ended=%d, esperado recognized (una vez, sin duplicar)", got)
	}
	t.Logf("uikit29-doble: VISTA-MOVED/TAP/VISTA-ENDED en orden secuencial")

	// (b) Control negativo en carga fresca: flag a true por
	// dispatch del test ⇒ solo TAP, la vista no recibe nada.
	m2 := cargarUIKit29B88(t)
	_, recogObj2, impTap2, _, _ := estructuraTapCancelsB88(t, m2)
	enviarMensajeHLE(t, m2, recogObj2, "setCancelsTouchesInView:", 1, 0, 0)
	if !cancelaB78(t, m2, recogObj2) {
		t.Fatal("control: el setter a 1 no fijó true por getter")
	}
	enviarPanB27(t, m2, "began", 120, 140)
	enviarPanB27(t, m2, "moved", 123, 142)
	if len(m2.colaToques) != 0 {
		t.Fatalf("control moved encoló %d, esperado 0 con flag true", len(m2.colaToques))
	}
	enviarPanB27(t, m2, "ended", 123, 142)
	if m2.Registros.R[15] != impTap2 {
		t.Fatalf("control ended: PC=0x%X, esperado el IMP del tap", m2.Registros.R[15])
	}
	drenarEventoRealB80(t, m2)
	if !marcasIgualesB80(m2, "TAP") {
		t.Fatalf("control: marcas=%q, esperado [TAP] solo, sin ninguna de vista", m2.Mensajes)
	}
	if got := estadoPanB42(t, m2, recogObj2); got != gestoRecognized {
		t.Fatalf("control: estado=%d, esperado recognized", got)
	}
	t.Logf("uikit29-control-true: solo TAP con flag true, la vista no recibe nada")
}
