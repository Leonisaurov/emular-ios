package maquina

import (
	"testing"
)

// TestCancelsTouchesLineaBaseB78 CARACTERIZA (antes de B78) la
// entrega actual de toques a la vista adjunta durante un pan
// capturado: en began/moved/ended el PC observable es SIEMPRE el
// IMP del recognizer (despacho changed/began/ended una vez por
// fase) y NUNCA los PCs de la vista genérica (0x7102/0x7101/
// 0x7100): la vista adjunta no recibe touchesBegan/Moved/Ended
// mientras el pan captura. Esta es la línea base del defecto
// cancelsTouchesInView=true (B78): con true la entrega NO cambia
// respecto a esto.
func TestCancelsTouchesLineaBaseB78(t *testing.T) {
	m, vistaObj, panObj := crearViewB72(t, "pan")
	adjuntarB72(t, m, vistaObj, panObj)

	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("began: PC=0x%X, esperado el IMP del recognizer 0x%X (vista 0x7102 no despachada)", m.Registros.R[15], impPanB45)
	}
	cerrarEventoPanB27(m)

	enviarPanB27(t, m, "moved", 130, 120)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("moved: PC=0x%X, esperado el IMP del recognizer 0x%X (vista 0x7101 no despachada)", m.Registros.R[15], impPanB45)
	}
	cerrarEventoPanB27(m)

	enviarPanB27(t, m, "ended", 130, 120)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("ended: PC=0x%X, esperado el IMP del recognizer 0x%X (vista 0x7100 no despachada)", m.Registros.R[15], impPanB45)
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, panObj); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got)
	}
	t.Logf("cancels-base: began/moved/ended despachan solo al recognizer; la vista no recibe touches")
}

func cancelaB78(t *testing.T, m *Maquina, recogObj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, recogObj, "cancelsTouchesInView", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// TestCancelsTouchesDefectoRoundTripB78: defecto TRUE tras
// initWithTarget: para pan y tap (registro común, construcción
// compartida declarada para el resto de tipos); round-trip en
// ambos sentidos con basura ≠0 ⇒ true (como enabled B70) y flag
// por objeto sin contagio.
func TestCancelsTouchesDefectoRoundTripB78(t *testing.T) {
	m, _, panObj := crearViewB72(t, "pan")
	if !cancelaB78(t, m, panObj) {
		t.Fatal("cancelsTouchesInView por defecto=false, esperado true tras initWithTarget:")
	}
	enviarMensajeHLE(t, m, panObj, "setCancelsTouchesInView:", 0, 0, 0)
	if cancelaB78(t, m, panObj) || m.HLE.PanRecogs[panObj].CancelaTouches {
		t.Fatal("tras setCancelsTouchesInView:0 sigue true por getter/modelo")
	}
	// Basura ≠0 ⇒ true discriminante (patrón B70).
	enviarMensajeHLE(t, m, panObj, "setCancelsTouchesInView:", 0xDEADBEEF, 0, 0)
	if !cancelaB78(t, m, panObj) {
		t.Fatal("basura ≠0 no reactivó el flag (esperado true)")
	}
	enviarMensajeHLE(t, m, panObj, "setCancelsTouchesInView:", 1, 0, 0)
	if !cancelaB78(t, m, panObj) {
		t.Fatal("set 1 no fijó true")
	}

	// Sin contagio: un segundo recognizer en la misma máquina nace
	// true aunque el primero esté en false.
	enviarMensajeHLE(t, m, panObj, "setCancelsTouchesInView:", 0, 0, 0)
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	otro := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6016, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9380, "alMover:")
	enviarMensajeHLE(t, m, otro, "initWithTarget:action:", deleg, 0x9380, 0)
	if !cancelaB78(t, m, otro) {
		t.Fatal("segundo recognizer nace false, esperado true por defecto independiente")
	}
	if cancelaB78(t, m, panObj) {
		t.Fatal("el primer recognizer cambió al crear el segundo (contagio)")
	}

	// Tap (tipo distinto): mismo defecto por construcción compartida.
	mTap, _, tapObj := crearViewB72(t, "tap")
	if !cancelaB78(t, mTap, tapObj) {
		t.Fatal("tap: cancelsTouchesInView por defecto=false, esperado true")
	}
	t.Logf("cancels-defecto-roundtrip: defecto true en pan/tap, round-trip con basura y sin contagio")
}

// TestCancelsTouchesTrueEsLineaBaseB78: con el flag en true
// (explícito), la entrega durante un pan capturado es EXACTAMENTE
// la línea base caracterizada: solo el recognizer despacha en
// began/moved/ended y la vista no recibe ningún toque.
func TestCancelsTouchesTrueEsLineaBaseB78(t *testing.T) {
	m, vistaObj, panObj := crearViewB72(t, "pan")
	adjuntarB72(t, m, vistaObj, panObj)
	enviarMensajeHLE(t, m, panObj, "setCancelsTouchesInView:", 1, 0, 0)
	if !cancelaB78(t, m, panObj) {
		t.Fatal("precondición: flag no quedó true")
	}
	for _, fase := range []struct {
		nombre string
		x, y   float32
	}{
		{"began", 100, 100}, {"moved", 130, 120}, {"ended", 130, 120},
	} {
		enviarPanB27(t, m, fase.nombre, fase.x, fase.y)
		if m.Registros.R[15] != impPanB45 {
			t.Fatalf("%s con true: PC=0x%X, esperado el IMP del recognizer (línea base)", fase.nombre, m.Registros.R[15])
		}
		cerrarEventoPanB27(m)
	}
	if got := estadoPanB42(t, m, panObj); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got)
	}
	t.Logf("cancels-true: entrega identica a la linea base caracterizada")
}

// TestCancelsTouchesFalseDobleEntregaB79 (vía B78 ejecutada en
// B79): con false, el pan puro despacha began/changed/ended a su
// IMP y la vista adjunta recibe además touchesMoved (0x7101) al
// terminar el evento del moved y touchesEnded (0x7100) al soltar,
// en ese orden y sin segundo evento concurrente (cola existente
// extendida con vista+bypass, drenada en FinalizarEvento). El
// began NO entrega a la vista (alcance acotado B79: moved/ended).
func TestCancelsTouchesFalseDobleEntregaB79(t *testing.T) {
	m, vistaObj, panObj := crearViewB72(t, "pan")
	adjuntarB72(t, m, vistaObj, panObj)
	// IMPs touches* propios de la vista adjunta A (clase UIView) en
	// este arnés: el bypass debe entregar a A (condición B79), no
	// al VistaObjeto genérico.
	m.HLE.Metodos["UIView"] = map[string]uint32{
		"touchesMoved:withEvent:": 0x7101,
		"touchesEnded:withEvent:": 0x7100,
	}
	enviarMensajeHLE(t, m, panObj, "setCancelsTouchesInView:", 0, 0, 0)
	if cancelaB78(t, m, panObj) {
		t.Fatal("precondición: flag no quedó false")
	}

	// Began: solo recognizer (sin bypass en esta fase, acotado).
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("began con false: PC=0x%X, esperado el IMP del recognizer", m.Registros.R[15])
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("began encoló %d ítems, esperado 0 (alcance moved/ended)", len(m.colaToques))
	}
	cerrarEventoPanB27(m)
	if m.EventoActivo || m.Registros.R[15] == 0x7102 {
		t.Fatalf("tras began: activo=%v PC=0x%X, esperado sin evento ni vista", m.EventoActivo, m.Registros.R[15])
	}

	// Moved: recognizer primero; al cerrar su evento, la vista
	// recibe touchesMoved (0x7101) como evento secuencial.
	enviarPanB27(t, m, "moved", 130, 120)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("moved con false: PC=0x%X, esperado el IMP del recognizer primero", m.Registros.R[15])
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass || m.colaToques[0].vista != vistaObj ||
		m.colaToques[0].sel != "touchesMoved:withEvent:" {
		t.Fatalf("cola tras moved=%+v, esperado 1 bypass a la vista adjunta touchesMoved", m.colaToques)
	}
	cerrarEventoPanB27(m) // termina el IMP del recognizer -> drena bypass
	if m.Registros.R[15] != 0x7101 {
		t.Fatalf("tras cerrar moved del recognizer: PC=0x%X, esperado touchesMoved de la vista 0x7101", m.Registros.R[15])
	}
	if !m.EventoActivo || len(m.colaToques) != 0 {
		t.Fatalf("vista moved: activo=%v cola=%d, esperado evento de vista sin cola", m.EventoActivo, len(m.colaToques))
	}
	cerrarEventoPanB27(m) // termina el IMP de la vista
	if m.EventoActivo {
		t.Fatal("el IMP de la vista (moved) no cerró")
	}

	// Ended: recognizer ended una vez y a possible; la vista
	// recibe touchesEnded (0x7100) al cerrar aquel, sin duplicar.
	enviarPanB27(t, m, "ended", 130, 120)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("ended con false: PC=0x%X, esperado el IMP del recognizer primero", m.Registros.R[15])
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass || m.colaToques[0].sel != "touchesEnded:withEvent:" {
		t.Fatalf("cola tras ended=%+v, esperado 1 bypass touchesEnded", m.colaToques)
	}
	cerrarEventoPanB27(m)
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("tras cerrar ended del recognizer: PC=0x%X, esperado touchesEnded de la vista 0x7100", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if m.EventoActivo || len(m.colaToques) != 0 {
		t.Fatalf("tras ended de la vista: activo=%v cola=%d, esperado limpio", m.EventoActivo, len(m.colaToques))
	}
	if got := estadoPanB42(t, m, panObj); got != gestoPosible {
		t.Fatalf("estado tras ended con false=%d, esperado possible(0) sin ended perdido/duplicado", got)
	}
	if cancelaB78(t, m, panObj) {
		t.Fatal("el flag cambió durante el gesto, esperado false estable")
	}
	// Independencia de enabled (B70): sigue mandando aparte del flag.
	enviarMensajeHLE(t, m, panObj, "isEnabled", 0, 0, 0)
	if m.Registros.R[0] == 0 {
		t.Fatal("isEnabled=false inesperado: cancels=false no debe deshabilitar")
	}
	t.Logf("cancels-false-doble: recognizer y vista reciben moved/ended en orden secuencial")
}

// TestCancelsTouchesFalseSinCapturaB79: con false pero SIN captura
// (deshabilitado B70 o punto fuera de la vista), la entrega normal
// a la vista queda intacta (PCs genéricos) y el recognizer no
// participa ni encola bypass.
func TestCancelsTouchesFalseSinCapturaB79(t *testing.T) {
	// (a) Deshabilitado: began/moved caen a la vista (0x7102/0x7101).
	m, vistaObj, panObj := crearViewB72(t, "pan")
	adjuntarB72(t, m, vistaObj, panObj)
	enviarMensajeHLE(t, m, panObj, "setCancelsTouchesInView:", 0, 0, 0)
	enviarMensajeHLE(t, m, panObj, "setEnabled:", 0, 0, 0)
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != 0x7102 {
		t.Fatalf("deshabilitado began: PC=0x%X, esperado entrega normal a la vista 0x7102", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 130, 120)
	if m.Registros.R[15] != 0x7101 {
		t.Fatalf("deshabilitado moved: PC=0x%X, esperado 0x7101 normal", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if len(m.colaToques) != 0 || m.panRecogActivo {
		t.Fatalf("deshabilitado: cola=%d activo=%v, esperado sin bypass ni captura", len(m.colaToques), m.panRecogActivo)
	}
	if got := estadoPanB42(t, m, panObj); got != gestoPosible {
		t.Fatalf("estado del deshabilitado=%d, esperado possible(0)", got)
	}

	// (b) Fuera de la vista adjunta (rect 20,20,200,200): normal.
	m2, vistaObj2, panObj2 := crearViewB72(t, "pan")
	adjuntarB72(t, m2, vistaObj2, panObj2)
	enviarMensajeHLE(t, m2, panObj2, "setCancelsTouchesInView:", 0, 0, 0)
	enviarPanB27(t, m2, "began", 10, 10)
	if m2.panRecogActivo || m2.Registros.R[15] != 0x7102 {
		t.Fatalf("fuera: activo=%v PC=0x%X, esperado sin captura y entrega normal 0x7102", m2.panRecogActivo, m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if len(m2.colaToques) != 0 {
		t.Fatalf("fuera: cola=%d, esperado 0 sin bypass", len(m2.colaToques))
	}
	t.Logf("cancels-false-sincaptura: entrega normal intacta deshabilitado y fuera de la vista")
}

// TestCancelsTouchesFalsePinchNoInteractuaB79: el pinch con
// cancels=false NO encola bypass (panPuroParaBypass lo excluye por
// construcción): su secuencia de dos dedos despacha con normalidad
// y la cola queda vacía al cerrar cada evento (sin entrega doble).
func TestCancelsTouchesFalsePinchNoInteractuaB79(t *testing.T) {
	m, esc := crearPinchB58(t, true)
	enviarMensajeHLE(t, m, esc.pinch, "setCancelsTouchesInView:", 0, 0, 0)
	if cancelaB78(t, m, esc.pinch) {
		t.Fatal("precondición: pinch no quedó en false")
	}
	enviarPinchB58(t, m, 0, "began", 100, 100)
	enviarPinchB58(t, m, 1, "began", 200, 100)
	if m.Registros.R[15] != impPinchB58 {
		t.Fatalf("pinch began: PC=0x%X, esperado su IMP con false", m.Registros.R[15])
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("pinch encoló %d ítems, esperado 0 (sin bypass para pinch)", len(m.colaToques))
	}
	cerrarEventoPanB27(m)
	if m.Registros.R[15] == 0x7101 || m.EventoActivo {
		t.Fatalf("tras began pinch: PC=0x%X activo=%v, esperado sin evento de vista", m.Registros.R[15], m.EventoActivo)
	}
	enviarPinchB58(t, m, 0, "ended", 100, 100)
	if m.Registros.R[15] != impPinchB58 {
		t.Fatalf("pinch ended: PC=0x%X, esperado su IMP", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if len(m.colaToques) != 0 {
		t.Fatalf("pinch ended dejó cola=%d, esperado 0", len(m.colaToques))
	}
	t.Logf("cancels-false-pinch: pinch con false despacha normal y no encola bypass")
}

// TestCancelsTouchesFalseDestinoAdjuntoB79 (condición del crítico
// B79, vía a): el bypass impone la vista DESTINO guardada en el
// ítem como receptora (su IMP touches*), ni el VistaObjeto
// genérico ni un control solapado. Fixture: pan adjunto a la
// vista A (clase UIView, IMPs propios 0x7201/0x7200) con
// cancels=false; VistaObjeto sigue siendo otra vista B
// (VistaPrueba, IMPs 0x7101/0x7100); un UISwitch solapado sobre
// el punto de ended (la cadena normal lo togglearía). Observable
// discriminante: PCs de A (0x7201/0x7200) tras cerrar cada IMP
// del recognizer, nunca los de B, y el switch sin togglear; el
// pan despacha began/changed/ended y cierra a possible.
func TestCancelsTouchesFalseDestinoAdjuntoB79(t *testing.T) {
	m, vistaA, panObj := crearViewB72(t, "pan")
	adjuntarB72(t, m, vistaA, panObj)
	// A tiene IMPs touches* propios y distinguibles de B (VistaObjeto).
	m.HLE.Metodos["UIView"] = map[string]uint32{
		"touchesMoved:withEvent:": 0x7201,
		"touchesEnded:withEvent:": 0x7200,
	}
	if m.HLE.VistaObjeto == vistaA {
		t.Fatal("precondición: VistaObjeto es A; el discriminante exige B distinto")
	}
	// Switch solapado sobre el punto de ended (130,120): rect
	// (90,110,60,30) hijo de la ventana, visible y alcanzable.
	ventana := m.HLE.Ventana
	swObj := uint32(0x9500)
	m.HLE.Vistas[swObj] = &VistaUI{Objeto: swObj, Clase: "UISwitch", Rect: [4]float32{90, 110, 60, 30}, Padre: ventana, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Instancias[swObj] = "UISwitch"

	enviarMensajeHLE(t, m, panObj, "setCancelsTouchesInView:", 0, 0, 0)
	if cancelaB78(t, m, panObj) {
		t.Fatal("precondición: flag no quedó false")
	}

	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("began: PC=0x%X, esperado el IMP del recognizer", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)

	enviarPanB27(t, m, "moved", 130, 120)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("moved: PC=0x%X, esperado el IMP del recognizer primero", m.Registros.R[15])
	}
	cerrarEventoPanB27(m) // drena bypass -> destino A
	if m.Registros.R[15] != 0x7201 {
		t.Fatalf("moved bypass: PC=0x%X, esperado touchesMoved de A 0x7201 (no B 0x7101)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)

	enviarPanB27(t, m, "ended", 130, 120)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("ended: PC=0x%X, esperado el IMP del recognizer primero", m.Registros.R[15])
	}
	cerrarEventoPanB27(m) // drena bypass -> destino A, sin switch
	if m.Registros.R[15] != 0x7200 {
		t.Fatalf("ended bypass: PC=0x%X, esperado touchesEnded de A 0x7200 (no B 0x7100 ni switch)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if m.HLE.Vistas[swObj].SwitchOn {
		t.Fatal("el switch solapado toggled con el bypass: la cadena normal no debía consultarlo")
	}
	if got := estadoPanB42(t, m, panObj); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0) sin duplicar", got)
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre: cola=%d activo=%v, esperado limpio", len(m.colaToques), m.EventoActivo)
	}
	t.Logf("cancels-false-destino: moved/ended van a la vista adjunta A (0x7201/0x7200), no a VistaObjeto ni al switch")
}
