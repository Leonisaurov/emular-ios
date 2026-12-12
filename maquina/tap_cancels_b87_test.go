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
