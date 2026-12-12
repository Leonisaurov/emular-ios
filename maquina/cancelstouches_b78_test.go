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

// TestCancelsTouchesFalseBloqueoB78 (BLOQUEO documentado, B.md
// B78): con false el flag se guarda/leé y el pan SIGUE capturando
// y despachando began/changed/ended con normalidad (el flag no
// deshabilita ni altera el tracking; enabled B70 sigue mandando),
// pero la entrega SIMULTÁNEA de touchesMoved/touchesEnded a la
// vista adjunta NO está implementada ni se afirma: la maquinaria
// de eventos admite un solo evento activo (dyld.go
// iniciarEvento4; las fases del recognizer retornan tras
// despachar al IMP, dyld.go touchesMoved/Ended) y la cola de
// toques existente (colaToques en dyld.go/maquina.go) lleva solo
// x,y,sel sin vista ni bypass, con panRecogActivo aún true al
// drenar: inútil para la doble entrega de false (B.md B78,
// condición editorial: siguiente vía = extender toqueEnCola).
// Este test fija solo flag+tracking intactos, sin entrega a la
// vista que falsar porque no se afirma.
func TestCancelsTouchesFalseBloqueoB78(t *testing.T) {
	m, vistaObj, panObj := crearViewB72(t, "pan")
	adjuntarB72(t, m, vistaObj, panObj)
	enviarMensajeHLE(t, m, panObj, "setCancelsTouchesInView:", 0, 0, 0)
	if cancelaB78(t, m, panObj) {
		t.Fatal("precondición: flag no quedó false")
	}
	for _, fase := range []struct {
		nombre string
		x, y   float32
	}{
		{"began", 100, 100}, {"moved", 130, 120}, {"ended", 130, 120},
	} {
		enviarPanB27(t, m, fase.nombre, fase.x, fase.y)
		if m.Registros.R[15] != impPanB45 {
			t.Fatalf("%s con false: PC=0x%X, esperado el IMP del recognizer (tracking intacto)", fase.nombre, m.Registros.R[15])
		}
		cerrarEventoPanB27(m)
	}
	if got := estadoPanB42(t, m, panObj); got != gestoPosible {
		t.Fatalf("estado tras ended con false=%d, esperado possible(0)", got)
	}
	if cancelaB78(t, m, panObj) {
		t.Fatal("el flag cambió durante el gesto, esperado false estable")
	}
	// Independencia de enabled (B70): sigue mandando aparte del flag.
	enviarMensajeHLE(t, m, panObj, "isEnabled", 0, 0, 0)
	if m.Registros.R[0] == 0 {
		t.Fatal("isEnabled=false inesperado: cancels=false no debe deshabilitar")
	}
	t.Logf("cancels-false-bloqueo: flag y tracking intactos; ENTREGA A LA VISTA BLOQUEADA documentada (sin cola de eventos)")
}
