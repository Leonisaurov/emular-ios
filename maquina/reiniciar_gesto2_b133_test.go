package maquina

import (
	"testing"
)

// TestReiniciarGestoToolbarB133: toolbar superviviente —
// began capturado en seg0 -> Reiniciar -> ended residual en
// seg2 (260,40) sin began nuevo en la vida nueva (toolbar
// recreada por clon de vista+items, declarado en el helper
// recrearTrasReiniciarB133 + copias de ItemsBarra) NO debe
// despachar el item de seg2.
func TestReiniciarGestoToolbarB133(t *testing.T) {
	m, barObj, items, _ := crearToolbarB68(t, false, true)
	clon := *m.HLE.Vistas[barObj]
	clonItems := make(map[uint32]*ItemBarra, len(items))
	for _, it := range items {
		copia := *m.HLE.ItemsBarra[it]
		clonItems[it] = &copia
	}
	enviarPanB27(t, m, "began", 68, 40)
	if !m.toolbarActivo || m.toolbarObj != barObj {
		t.Fatalf("precondición: toolbarActivo=%v obj=0x%X, esperado capturado 0x%X", m.toolbarActivo, m.toolbarObj, barObj)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("toolbar tras Reiniciar: activo=%v obj=0x%X", m.toolbarActivo, m.toolbarObj)
	recrearTrasReiniciarB133(t, m, clon)
	for it, copia := range clonItems {
		m.HLE.ItemsBarra[it] = copia
		m.HLE.Instancias[it] = "UIBarButtonItem"
	}
	m.HLE.Metodos["UIBarButtonItem"] = map[string]uint32{"uno:": impUnoB68, "dos:": impDosB68, "tres:": impTresB68}
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 260, 40)
	if pc := m.Registros.R[15]; pc == impTresB68 {
		t.Fatal("ended residual despachó el item seg2 del toolbar nuevo (consumo espurio)")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.toolbarActivo {
		t.Fatal("toolbarActivo sigue true tras el ended residual, esperado false (reseteado)")
	}
	cerrarEventoPanB27(m)
	// Gesto nuevo completo despacha seg2 una vez.
	enviarPanB27(t, m, "began", 260, 40)
	enviarPanB27(t, m, "ended", 260, 40)
	if pc := m.Registros.R[15]; pc != impTresB68 {
		t.Fatalf("gesto nuevo tras Reiniciar: PC=0x%X, esperado IMP tres 0x%X", pc, impTresB68)
	}
	t.Logf("reiniciar-toolbar: residual sin consumo y gesto nuevo despacha")
}

// TestReiniciarGestoAlertaB133 (caracterización INERTE sin
// clon): alertaActivo sobrevive a Reiniciar (medido), pero el
// ended residual no despacha nada — en la vida nueva no hay
// ctrl de alerta clonado (producción-faithful: el HLE nuevo
// no conoce la alerta presentada; alertaCtrlDe crearía uno
// vacío sin bandas) y el ended se consume sin IMP de botón.
// Sin reset en reiniciarEstado por esta familia (declarado en
// B.md): el único efecto observable del superviviente es
// tragar el ended (no cae a la vista genérica), sin dispatch
// ni cambio de estado de alerta.
func TestReiniciarGestoAlertaB133(t *testing.T) {
	m, esc := crearAlertaB36(t, true, true)
	presentarB23(t, m, esc.presentador, esc.alerta, 0)
	enviarPanB27(t, m, "began", 220, 300)
	if !m.alertaActivo {
		t.Fatal("precondición: began en btn1 de la alerta no capturó (alertaActivo=false)")
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("alerta tras Reiniciar: activo=%v obj=0x%X (reseteado B133-seguimiento por clon)", m.alertaActivo, m.alertaObj)
	if m.alertaActivo {
		t.Fatal("alertaActivo sigue true tras Reiniciar, esperado false reseteado (B133-seguimiento: con clon despachaba espurio)")
	}
	// Vida nueva mínima del fixture (ventana visible para la
	// promoción V5 de la entrega; SIN clonar ctrl/modal).
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 220, 300)
	if pc := m.Registros.R[15]; pc == 0x7600 || pc == 0x7610 {
		t.Fatalf("ended residual despachó acción de alerta en la vida nueva: PC=0x%X (consumo espurio)", pc)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.alertaActivo {
		t.Fatal("alertaActivo sigue true tras el ended residual (esperado consumido y apagado por el bloque alerta)")
	}
	t.Logf("reiniciar-alerta: residual sin dispatch (ctrl vacío en vida nueva), superviviente inerte")
}

// TestReiniciarGestoPanRecogB133 (caracterización INERTE sin
// clon, espejo de alerta): panRecogActivo sobrevive a
// Reiniciar (medido), pero el ended residual no despacha —
// en la vida nueva el registro del recognizer está vacío
// (panRecogDe crearía uno sin target/vista al vuelo) y no hay
// IMP que disparar. Sin reset por esta familia (declarado).
func TestReiniciarGestoPanRecogB133(t *testing.T) {
	m, btnObj, recogObj := crearPanB42(t, true)
	enviarPanB27(t, m, "began", 40, 40)
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatalf("precondición: panRecogActivo=%v obj=0x%X, esperado capturado 0x%X", m.panRecogActivo, m.panRecogObj, recogObj)
	}
	_ = btnObj
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("panRecog tras Reiniciar: activo=%v obj=0x%X (reseteado B133-seguimiento por clon)", m.panRecogActivo, m.panRecogObj)
	if m.panRecogActivo || m.panRecogObj != 0 {
		t.Fatalf("panRecog superviviente=%v/0x%X, esperado reseteado (B133-seguimiento: con clon despachaba espurio)", m.panRecogActivo, m.panRecogObj)
	}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "moved", 90, 40)
	enviarPanB27(t, m, "ended", 90, 40)
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch del recognizer vacío", delta)
	}
	if pc := m.Registros.R[15]; pc == 0x7700 {
		t.Fatal("ended residual despachó la acción del recognizer viejo (consumo espurio)")
	}
	t.Logf("reiniciar-panRecog: residual inerte (registro vacío en vida nueva)")
}

// TestReiniciarGestoNavItemB133 (caracterización INERTE sin
// clon, espejo de alerta): navItemActivo sobrevive a
// Reiniciar (medido), pero el ended residual no despacha —
// en la vida nueva no hay barra nav ni items clonados
// (producción-faithful: la pila nav del fixture B83 no existe
// tras el reinicio; aplicarNavItem lee la barra/items del HLE
// nuevo, vacíos) y ningún IMP de item se alcanza. Sin reset
// por esta familia (declarado en B.md); el único efecto del
// superviviente es consumir el ended sin dispatch.
func TestReiniciarGestoNavItemB133(t *testing.T) {
	m, barObj, itemIzq, itemDer := crearNavItemsB83(t)
	fijarAmbosB83(t, m, barObj, itemIzq, itemDer)
	enviarPanB27(t, m, "began", 30, 22)
	if !m.navItemActivo || m.navItemObj != itemIzq {
		t.Fatalf("precondición: navItemActivo=%v obj=0x%X, esperado capturado izq 0x%X", m.navItemActivo, m.navItemObj, itemIzq)
	}
	_ = itemDer
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("navItem tras Reiniciar: activo=%v obj=0x%X bar=0x%X (reseteado B133-ronda2)", m.navItemActivo, m.navItemObj, m.navItemBar)
	if m.navItemActivo || m.navItemObj != 0 || m.navItemBar != 0 || m.navItemEsIzq {
		t.Fatalf("navItem superviviente=%v/0x%X bar=0x%X izq=%v, esperado reseteado (ronda2: con clon desde ItemsBarra despachaba espurio)", m.navItemActivo, m.navItemObj, m.navItemBar, m.navItemEsIzq)
	}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 30, 22)
	if pc := m.Registros.R[15]; pc == impNavIzqB83 || pc == impNavDerB83 {
		t.Fatalf("ended residual despachó el item nav en la vida nueva: PC=0x%X (consumo espurio)", pc)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.navItemActivo {
		t.Fatal("navItemActivo sigue true tras el ended residual (esperado consumido y apagado por el bloque navItem)")
	}
	t.Logf("reiniciar-navItem: residual inerte (sin barra/items en vida nueva)")
}
