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
