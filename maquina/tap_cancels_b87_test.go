package maquina

import (
	"testing"
)

// TestTapCancelsLineaBaseB87 CARACTERIZA (antes de B87) la
// entrega actual al adjunto durante un tap capturado con el
// defecto cancelsTouchesInView=true: began captura sin dispatch
// (la vista no recibe touchesBegan), moved dentro de tolerancia
// tampoco llega a la vista ni despacha, y solo el ended limpio
// despacha recognized UNA vez al IMP del tap (la vista no recibe
// touchesEnded). Esta es la línea base que con true no cambia
// y con false se extiende en moved/ended (alcance declarado).
func TestTapCancelsLineaBaseB87(t *testing.T) {
	m, vistaObj, tapObj := crearViewB72(t, "tap")
	adjuntarB72(t, m, vistaObj, tapObj)
	if !cancelaB78(t, m, tapObj) {
		t.Fatal("precondición: defecto cancelsTouchesInView no es true")
	}

	enviarPanB27(t, m, "began", 100, 100)
	if !m.panRecogActivo || m.panRecogObj != tapObj {
		t.Fatalf("began: activo=%v obj=0x%X, esperado el tap capturado", m.panRecogActivo, m.panRecogObj)
	}
	if m.Registros.R[15] == impTapB45 || m.Registros.R[15] == 0x7102 {
		t.Fatalf("began base: PC=0x%X, esperado ni IMP del tap ni touchesBegan de la vista", m.Registros.R[15])
	}
	enviarPanB27(t, m, "moved", 103, 102)
	if m.Registros.R[15] == impTapB45 || m.Registros.R[15] == 0x7101 {
		t.Fatalf("moved base: PC=0x%X, esperado ni IMP del tap ni touchesMoved de la vista", m.Registros.R[15])
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("moved base encoló %d ítems, esperado 0 con defecto true", len(m.colaToques))
	}
	enviarPanB27(t, m, "ended", 103, 102)
	if m.Registros.R[15] != impTapB45 {
		t.Fatalf("ended base: PC=0x%X, esperado el IMP del tap (recognized una vez)", m.Registros.R[15])
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("ended base encoló %d ítems, esperado 0 (la vista no recibe touchesEnded)", len(m.colaToques))
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, tapObj); got != gestoRecognized {
		t.Fatalf("estado tras ended=%d, esperado recognized persistente (3)", got)
	}
	t.Logf("tap-cancels-base: la vista no recibe touches; solo recognized al ended limpio")
}

// TestTapCancelsFalseDobleEntregaB87: con false, el tap puro
// dentro de tolerancia despacha recognized UNA vez y la vista
// adjunta recibe además touchesMoved/touchesEnded (alcance
// declarado moved/ended, como el pan B79: began no entrega),
// por la misma cola B79 sin segundo evento concurrente.
func TestTapCancelsFalseDobleEntregaB87(t *testing.T) {
	m, vistaObj, tapObj := crearViewB72(t, "tap")
	adjuntarB72(t, m, vistaObj, tapObj)
	// IMPs touches* propios de la vista adjunta (clase UIView).
	m.HLE.Metodos["UIView"] = map[string]uint32{
		"touchesMoved:withEvent:": 0x7101,
		"touchesEnded:withEvent:": 0x7100,
	}
	enviarMensajeHLE(t, m, tapObj, "setCancelsTouchesInView:", 0, 0, 0)
	if cancelaB78(t, m, tapObj) {
		t.Fatal("precondición: flag no quedó false")
	}

	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] == 0x7102 || len(m.colaToques) != 0 {
		t.Fatalf("began con false: PC=0x%X cola=%d, esperado sin entrega en began (alcance moved/ended)", m.Registros.R[15], len(m.colaToques))
	}

	// Moved dentro de tolerancia: encola bypass sin despachar el
	// tap; al correr pasos (sin evento del recognizer en curso) el
	// drenado de Paso entrega touchesMoved a la vista destino.
	enviarPanB27(t, m, "moved", 103, 102)
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass || m.colaToques[0].vista != vistaObj ||
		m.colaToques[0].sel != "touchesMoved:withEvent:" {
		t.Fatalf("cola tras moved tap=%+v, esperado 1 bypass a la vista adjunta", m.colaToques)
	}
	if m.Registros.R[15] == impTapB45 {
		t.Fatal("moved encoló pero ya despachó al tap (debe despachar solo al reconocer)")
	}
	for i := 0; i < 50 && m.Registros.R[15] != 0x7101; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != 0x7101 {
		t.Fatalf("tras moved: PC=0x%X, esperado touchesMoved de la vista 0x7101 drenado", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if !m.panRecogActivo {
		t.Fatal("el tap dejó de trackear tras entregar moved a la vista")
	}

	// Ended limpio: recognized una vez primero; al cerrar su
	// evento, la vista recibe touchesEnded.
	enviarPanB27(t, m, "ended", 103, 102)
	if m.Registros.R[15] != impTapB45 {
		t.Fatalf("ended con false: PC=0x%X, esperado el IMP del tap primero", m.Registros.R[15])
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass || m.colaToques[0].vista != vistaObj ||
		m.colaToques[0].sel != "touchesEnded:withEvent:" {
		t.Fatalf("cola tras ended=%+v, esperado 1 bypass touchesEnded con destino la vista adjunta 0x%X", m.colaToques, vistaObj)
	}
	cerrarEventoPanB27(m)
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("tras cerrar recognized: PC=0x%X, esperado touchesEnded de la vista 0x7100", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, tapObj); got != gestoRecognized {
		t.Fatalf("estado tras ended=%d, esperado recognized (una vez, sin duplicar)", got)
	}
	if cancelaB78(t, m, tapObj) {
		t.Fatal("el flag cambió durante el gesto, esperado false estable")
	}
	t.Logf("tap-cancels-false: vista recibe moved/ended tras el recognizer; recognized una vez")
}

// TestTapCancelsTrueEsBaseB87: con true fijado por setter la
// entrega es idéntica a la línea base caracterizada (sin
// bypass, recognized una vez al ended limpio).
func TestTapCancelsTrueEsBaseB87(t *testing.T) {
	m, vistaObj, tapObj := crearViewB72(t, "tap")
	adjuntarB72(t, m, vistaObj, tapObj)
	enviarMensajeHLE(t, m, tapObj, "setCancelsTouchesInView:", 1, 0, 0)
	if !cancelaB78(t, m, tapObj) {
		t.Fatal("precondición: flag no quedó true")
	}
	enviarPanB27(t, m, "began", 100, 100)
	enviarPanB27(t, m, "moved", 103, 102)
	if m.Registros.R[15] == 0x7101 || len(m.colaToques) != 0 {
		t.Fatalf("moved con true: PC=0x%X cola=%d, esperado línea base sin entrega", m.Registros.R[15], len(m.colaToques))
	}
	enviarPanB27(t, m, "ended", 103, 102)
	if m.Registros.R[15] != impTapB45 || len(m.colaToques) != 0 {
		t.Fatalf("ended con true: PC=0x%X cola=%d, esperado solo recognized sin bypass", m.Registros.R[15], len(m.colaToques))
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, tapObj); got != gestoRecognized {
		t.Fatalf("estado=%d, esperado recognized como en la base", got)
	}
	t.Logf("tap-cancels-true: entrega idéntica a la línea base caracterizada")
}

// TestTapCancelsFalseSinCapturaB87: con false pero SIN captura
// (deshabilitado B70 o fuera de la vista), la entrega normal a
// la vista sigue intacta y no se encola bypass fantasma.
func TestTapCancelsFalseSinCapturaB87(t *testing.T) {
	// Deshabilitado.
	m, vistaObj, tapObj := crearViewB72(t, "tap")
	adjuntarB72(t, m, vistaObj, tapObj)
	enviarMensajeHLE(t, m, tapObj, "setCancelsTouchesInView:", 0, 0, 0)
	enviarMensajeHLE(t, m, tapObj, "setEnabled:", 0, 0, 0)
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != 0x7102 {
		t.Fatalf("deshabilitado began: PC=0x%X, esperado entrega normal 0x7102", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 103, 102)
	if m.Registros.R[15] != 0x7101 {
		t.Fatalf("deshabilitado moved: PC=0x%X, esperado entrega normal 0x7101 sin bypass", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if len(m.colaToques) != 0 || m.panRecogActivo {
		t.Fatalf("deshabilitado: cola=%d activo=%v, esperado sin captura ni bypass", len(m.colaToques), m.panRecogActivo)
	}

	// Fuera de la vista (rect 20,20,200,200 en el fixture).
	m2, vistaObj2, tapObj2 := crearViewB72(t, "tap")
	adjuntarB72(t, m2, vistaObj2, tapObj2)
	enviarMensajeHLE(t, m2, tapObj2, "setCancelsTouchesInView:", 0, 0, 0)
	enviarPanB27(t, m2, "began", 10, 10)
	if m2.panRecogActivo || m2.Registros.R[15] != 0x7102 {
		t.Fatalf("fuera: activo=%v PC=0x%X, esperado sin captura y entrega normal", m2.panRecogActivo, m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if len(m2.colaToques) != 0 {
		t.Fatalf("fuera: cola=%d, esperado 0 sin bypass fantasma", len(m2.colaToques))
	}
	t.Logf("tap-cancels-sincaptura: entrega normal intacta deshabilitado y fuera de la vista")
}

// TestTapCancelsFalseFueraToleranciaB87 (condición del crítico
// B87): con flag=false, un moved más allá de la tolerancia de tap
// (10 pt en el fixture) cancela el gesto: sin recognized y sin
// bypass encolado ni en ese moved ni en el ended siguiente (que
// ya cae por la cadena normal sin bypass); y un ended directo
// fuera de tolerancia tampoco reconoce ni encola. Estado de
// vuelta a possible en ambos caminos.
func TestTapCancelsFalseFueraToleranciaB87(t *testing.T) {
	preparar := func() (*Maquina, uint32) {
		m, vistaObj, tapObj := crearViewB72(t, "tap")
		adjuntarB72(t, m, vistaObj, tapObj)
		m.HLE.Metodos["UIView"] = map[string]uint32{
			"touchesMoved:withEvent:": 0x7101,
			"touchesEnded:withEvent:": 0x7100,
		}
		enviarMensajeHLE(t, m, tapObj, "setCancelsTouchesInView:", 0, 0, 0)
		if cancelaB78(t, m, tapObj) {
			t.Fatal("precondición: flag no quedó false")
		}
		enviarPanB27(t, m, "began", 100, 100)
		if !m.panRecogActivo {
			t.Fatal("precondición: el tap no capturó el began")
		}
		return m, tapObj
	}

	// Camino 1: moved fuera de tolerancia cancela; el ended
	// siguiente ya no está capturado y cae a la cadena normal.
	m, tapObj := preparar()
	enviarPanB27(t, m, "moved", 130, 100) // dx=30 > 10
	if m.panRecogActivo {
		t.Fatal("moved fuera de tolerancia no canceló el tracking del tap")
	}
	if m.Registros.R[15] == impTapB45 || m.Registros.R[15] == 0x7101 {
		t.Fatalf("moved fuera: PC=0x%X, esperado ni IMP del tap ni bypass a la vista", m.Registros.R[15])
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("moved fuera encoló %d, esperado 0 sin bypass", len(m.colaToques))
	}
	enviarPanB27(t, m, "ended", 130, 100)
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("ended tras cancelar: PC=0x%X, esperado la cadena normal 0x7100 sin bypass", m.Registros.R[15])
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("ended tras cancelar encoló %d, esperado 0", len(m.colaToques))
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, tapObj); got != gestoPosible {
		t.Fatalf("estado tras cancelación por moved=%d, esperado possible(0) sin recognized", got)
	}

	// Camino 2: ended directo fuera de tolerancia (sin moved).
	m2, tapObj2 := preparar()
	enviarPanB27(t, m2, "ended", 130, 100)
	if m2.Registros.R[15] == impTapB45 {
		t.Fatalf("ended fuera de tolerancia despachó recognized: PC=0x%X", m2.Registros.R[15])
	}
	if len(m2.colaToques) != 0 {
		t.Fatalf("ended fuera de tolerancia encoló %d, esperado 0 sin bypass", len(m2.colaToques))
	}
	if got := estadoPanB42(t, m2, tapObj2); got != gestoPosible {
		t.Fatalf("estado tras ended fuera=%d, esperado possible(0)", got)
	}
	t.Logf("tap-cancels-fuera-tolerancia: cancelación sin recognized ni bypass en ambos caminos")
}
