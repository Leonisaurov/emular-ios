package maquina

import (
	"math"
	"testing"
)

// TestReiniciarGestoAlertaClonB133: alerta con clon — began
// capturado en btn1 (220,300) -> Reiniciar -> ctrl+pila
// clonados en la vida nueva (mismo criterio que toolbar en
// B133: recreación declarada de fixture) -> ended residual
// sin began nuevo NO debe despachar aceptar (0x7610).
func TestReiniciarGestoAlertaClonB133(t *testing.T) {
	m, esc := crearAlertaB36(t, true, true)
	presentarB23(t, m, esc.presentador, esc.alerta, 0)
	ctrlClon := *m.HLE.AlertaCtrl
	pilaPre := m.HLE.ModalPila
	clonAlertaVista := *m.HLE.Vistas[esc.alerta]
	enviarPanB27(t, m, "began", 220, 300)
	if !m.alertaActivo {
		t.Fatal("precondición: began en btn1 no capturó la alerta")
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("alerta tras Reiniciar: activo=%v obj=0x%X", m.alertaActivo, m.alertaObj)
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	copia := ctrlClon
	m.HLE.AlertaCtrl = &copia
	m.HLE.ModalPila = pilaPre
	recrearTrasReiniciarB133(t, m, clonAlertaVista)
	m.HLE.Instancias[copia.Delegado] = "DelegadoAlerta"
	m.HLE.Metodos["DelegadoAlerta"] = map[string]uint32{"cancelar:": 0x7600, "aceptar:": 0x7610}
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 220, 300)
	if pc := m.Registros.R[15]; pc == 0x7610 || pc == 0x7600 {
		t.Fatalf("ended residual despachó la alerta clonada: PC=0x%X (consumo espurio)", pc)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.alertaActivo {
		t.Fatal("alertaActivo sigue true tras el ended residual, esperado false (reseteado)")
	}
	cerrarEventoPanB27(m)
	// Gesto nuevo completo sobre btn1 despacha aceptar una vez.
	enviarPanB27(t, m, "began", 220, 300)
	enviarPanB27(t, m, "ended", 220, 300)
	if pc := m.Registros.R[15]; pc != 0x7610 {
		t.Fatalf("gesto nuevo tras Reiniciar: PC=0x%X, esperado aceptar 0x7610", pc)
	}
	t.Logf("reiniciar-alerta-clon: residual sin consumo y gesto nuevo acepta")
}

// TestReiniciarGestoPanRecogClonB133: pan recognizer con clon —
// began capturado en el botón -> Reiniciar -> recognizer y
// su jerarquía clonados -> moved+ended residuales sin began
// nuevo NO deben despachar alMover:.
func TestReiniciarGestoPanRecogClonB133(t *testing.T) {
	m, btnObj, recogObj := crearPanB42(t, true)
	clonBtn := *m.HLE.Vistas[btnObj]
	vistaPadre := m.HLE.Vistas[btnObj].Padre
	var clonVistaPadre *VistaUI
	if vistaPadre != 0 {
		if v, ok := m.HLE.Vistas[vistaPadre]; ok {
			c := *v
			clonVistaPadre = &c
		}
	}
	recogPre := m.HLE.PanRecogs[recogObj]
	var clonRecog *PanRecogUI
	if recogPre != nil {
		c := *recogPre
		clonRecog = &c
	}
	enviarPanB27(t, m, "began", 40, 40)
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatalf("precondición: panRecogActivo=%v obj=0x%X, esperado capturado 0x%X", m.panRecogActivo, m.panRecogObj, recogObj)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("panRecog tras Reiniciar: activo=%v obj=0x%X", m.panRecogActivo, m.panRecogObj)
	recrearTrasReiniciarB133(t, m, clonBtn)
	if clonVistaPadre != nil {
		copiaPadre := *clonVistaPadre
		m.HLE.Vistas[copiaPadre.Objeto] = &copiaPadre
		m.HLE.Instancias[copiaPadre.Objeto] = copiaPadre.Clase
	}
	if clonRecog != nil {
		if m.HLE.PanRecogs == nil {
			m.HLE.PanRecogs = map[uint32]*PanRecogUI{}
		}
		m.HLE.PanRecogs[recogObj] = clonRecog
		m.HLE.Instancias[recogObj] = "UIPanGestureRecognizer"
		m.HLE.Instancias[clonRecog.Target] = "DelegadoPan"
		m.HLE.Metodos["DelegadoPan"] = map[string]uint32{"alMover:": 0x7700}
	}
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "moved", 90, 40)
	enviarPanB27(t, m, "ended", 90, 40)
	if pc := m.Registros.R[15]; pc == 0x7700 {
		t.Fatal("residual despachó alMover: del recognizer clonado (consumo espurio)")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.panRecogActivo {
		t.Fatal("panRecogActivo sigue true tras el residual, esperado false (reseteado)")
	}
	cerrarEventoPanB27(m)
	// Gesto nuevo completo despacha una vez.
	enviarPanB27(t, m, "began", 40, 40)
	enviarPanB27(t, m, "moved", 90, 40)
	enviarPanB27(t, m, "ended", 90, 40)
	if pc := m.Registros.R[15]; pc != 0x7700 {
		t.Fatalf("gesto nuevo tras Reiniciar: PC=0x%X, esperado alMover: 0x7700", pc)
	}
	t.Logf("reiniciar-panRecog-clon: residual sin consumo y gesto nuevo despacha")
}

// TestReiniciarGestoNavItemClonB133: navItem con clon — began
// capturado en zona izq -> Reiniciar -> barra+items clonados
// -> ended residual sin began nuevo NO debe despachar izq:.
func TestReiniciarGestoNavItemClonB133(t *testing.T) {
	m, barObj, itemIzq, itemDer := crearNavItemsB83(t)
	fijarAmbosB83(t, m, barObj, itemIzq, itemDer)
	clonBar := *m.HLE.Vistas[barObj]
	pilasPre := m.HLE.NavPilas
	// Clon CORRECTO (corrección B133-ronda2): producción lee
	// ItemsBarra (dyld.go:6787), no ItemsNav — espejo del clon
	// de toolbar (gesto2). El clon previo desde ItemsNav era
	// vacío ⇒ inercia artificial, corregida aquí.
	clonItems := map[uint32]*ItemBarra{}
	for _, it := range []uint32{itemIzq, itemDer} {
		if v, ok := m.HLE.ItemsBarra[it]; ok && v != nil {
			c := *v
			clonItems[it] = &c
		}
	}
	enviarPanB27(t, m, "began", 30, 22)
	if !m.navItemActivo || m.navItemObj != itemIzq {
		t.Fatalf("precondición: navItemActivo=%v obj=0x%X, esperado capturado izq 0x%X", m.navItemActivo, m.navItemObj, itemIzq)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("navItem tras Reiniciar: activo=%v obj=0x%X bar=0x%X", m.navItemActivo, m.navItemObj, m.navItemBar)
	recrearTrasReiniciarB133(t, m, clonBar)
	m.HLE.NavPilas = pilasPre
	for it, copia := range clonItems {
		m.HLE.ItemsBarra[it] = copia
		m.HLE.Instancias[it] = "UIBarButtonItem"
	}
	m.HLE.Metodos["UIBarButtonItem"] = map[string]uint32{"izq:": impNavIzqB83, "der:": impNavDerB83}
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 30, 22)
	if pc := m.Registros.R[15]; pc == impNavIzqB83 || pc == impNavDerB83 {
		t.Fatalf("ended residual despachó el item nav clonado: PC=0x%X (consumo espurio)", pc)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.navItemActivo {
		t.Fatal("navItemActivo sigue true tras el ended residual, esperado false (reseteado)")
	}
	cerrarEventoPanB27(m)
	// Gesto nuevo completo en zona izq despacha una vez.
	enviarPanB27(t, m, "began", 30, 22)
	enviarPanB27(t, m, "ended", 30, 22)
	if pc := m.Registros.R[15]; pc != impNavIzqB83 {
		t.Fatalf("gesto nuevo tras Reiniciar: PC=0x%X, esperado izq: 0x%X", pc, impNavIzqB83)
	}
	t.Logf("reiniciar-navItem-clon: residual sin consumo (reset) y gesto nuevo despacha")
}

// TestReiniciarPinchDedo1B133: dedo-1 residual tras Reiniciar —
// dedo0 apoyado real (pinchDedos[0].abajo) -> Reiniciar ->
// recognizer+vista clonados -> began del dedo-1 SIN dedo-0
// nuevo en la vida nueva NO debe reconocer pinch (sin
// despachar, distIni a cero); pinch nuevo completo (ambos
// dedos) sí reconoce una vez.
func TestReiniciarPinchDedo1B133(t *testing.T) {
	m, esc := crearPinchB58(t, true)
	clonVista := *m.HLE.Vistas[esc.vista]
	var clonRecog *PanRecogUI
	if r, ok := m.HLE.PanRecogs[esc.pinch]; ok && r != nil {
		c := *r
		clonRecog = &c
	}
	enviarPinchB58(t, m, 0, "began", 100, 100)
	if !m.pinchDedos[0].abajo {
		t.Fatal("precondición: dedo0 no quedó abajo")
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("pinch tras Reiniciar: dedo0.abajo=%v distIni=%v panRecogActivo=%v", m.pinchDedos[0].abajo, m.pinchDistIni, m.panRecogActivo)
	recrearTrasReiniciarB133(t, m, clonVista)
	if clonRecog != nil {
		if m.HLE.PanRecogs == nil {
			m.HLE.PanRecogs = map[uint32]*PanRecogUI{}
		}
		m.HLE.PanRecogs[esc.pinch] = clonRecog
		m.HLE.Instancias[esc.pinch] = "UIPinchGestureRecognizer"
		m.HLE.Instancias[clonRecog.Target] = "DelegadoPinch"
		m.HLE.Metodos["DelegadoPinch"] = map[string]uint32{"alPellizcar:": impPinchB58}
		escribirImpPinchB58(m, esc.pinch)
	}
	eventos0 := m.HLE.EventosBucle
	enviarPinchB58(t, m, 1, "began", 200, 100)
	if m.pinchDedos[1].abajo {
		t.Fatal("dedo-1 residual quedó abajo sin dedo-0 nuevo (consumo espurio del dedo superviviente)")
	}
	if m.pinchDistIni != 0 {
		t.Fatalf("pinchDistIni=%v tras dedo-1 residual, esperado 0 (sin par completo)", m.pinchDistIni)
	}
	if rec := m.HLE.PanRecogs[esc.pinch]; rec != nil && rec.Reconocido {
		t.Fatal("pinch reconocido con solo dedo-1 residual (consumo espurio)")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	// Pinch nuevo completo (ambos dedos) reconoce una vez.
	enviarPinchB58(t, m, 0, "began", 100, 100)
	enviarPinchB58(t, m, 1, "began", 200, 100)
	for i := 0; i < 200 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if rec := m.HLE.PanRecogs[esc.pinch]; rec == nil || !rec.Reconocido {
		t.Fatal("pinch nuevo completo no reconoció tras Reiniciar, esperado Reconocido")
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "PINCH" {
		t.Fatalf("marcas=%q, esperado [PINCH] exactamente una vez", m.Mensajes)
	}
	t.Logf("reiniciar-pinch: dedo-1 residual sin par y pinch nuevo completo reconoce una vez")
}

// TestReiniciarSliderRelativoB133: captura RELATIVA sobre el
// thumb (began en el borde del thumb, x=62 con valor 25 rect
// (20,20,200,32) lado 32 => thumbX=62) -> Reiniciar -> ended
// residual en x=180: con superviviente relativo+valor0 el
// valor sería 25+(180-62)/200*100=84; con reset (suelto
// absoluto) es (180-20)/200*100=80. El test fija 80 (sin
// superviviente) — si el residual diera 84, el rojo demuestra
// que el superviviente relativo cambia la magnitud.
func TestReiniciarSliderRelativoB133(t *testing.T) {
	m, obj := crearSliderB30(t, true)
	enviarMensajeHLE(t, m, obj, "setValue:animated:", math.Float32bits(25), 0, 0)
	clon := *m.HLE.Vistas[obj]
	enviarPanB27(t, m, "began", 62, 36)
	if !m.sliderActivo || !m.sliderRelativo {
		t.Fatalf("precondición: sliderActivo=%v relativo=%v, esperado true/true en el thumb", m.sliderActivo, m.sliderRelativo)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("slider-rel tras Reiniciar: activo=%v relativo=%v valor0=%v x0=%v", m.sliderActivo, m.sliderRelativo, m.sliderValor0, m.sliderX0)
	recrearTrasReiniciarB133(t, m, clon)
	m.HLE.Clases[0x6004] = "DelegadoSlider"
	m.HLE.Metodos["DelegadoSlider"] = map[string]uint32{"valorCambiado:": 0x7400}
	enviarPanB27(t, m, "ended", 180, 36)
	if got := m.HLE.Vistas[obj].SliderValor; got != 80 {
		t.Fatalf("slider valor=%v tras ended residual relativo, esperado 80 absoluto (sin superviviente; 84 sería relativo espurio)", got)
	}
	if m.sliderActivo || m.sliderRelativo || m.sliderValor0 != 0 || m.sliderX0 != 0 {
		t.Fatalf("campos slider supervivientes: activo=%v relativo=%v valor0=%v x0=%v, esperado todo reseteado",
			m.sliderActivo, m.sliderRelativo, m.sliderValor0, m.sliderX0)
	}
	t.Logf("reiniciar-slider-relativo: residual absoluto 80 sin viva relativa superviviente")
}

// TestReiniciarToqueActivoB133: toqueActivo superviviente —
// un toque inyectado vivo (toqueActivo=true por entrega
// genérica) -> Reiniciar -> el getter `count` sobre el
// conjunto allTouches (Tamano-0x800) NO debe devolver 1 en la
// vida nueva sin toque nuevo (dyld.go:692/708 leen el flag).
func TestReiniciarToqueActivoB133(t *testing.T) {
	m, _, _ := crearPullB115(t, false, false, 0)
	enviarPanB27(t, m, "began", 160, 300)
	if !m.toqueActivo {
		t.Fatal("precondición: el toque genérico no puso toqueActivo")
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("toqueActivo tras Reiniciar: %v (superviviente medido)", m.toqueActivo)
	receptor := m.Memoria.Tamano() - 0x800
	enviarMensajeHLE(t, m, receptor, "count", 0, 0, 0)
	if got := m.Registros.R[0]; got != 0 {
		t.Fatalf("count allTouches=%d tras Reiniciar sin toque nuevo, esperado 0 (toqueActivo superviviente espurio)", got)
	}
	if m.toqueActivo {
		t.Fatal("toqueActivo sigue true tras Reiniciar, esperado false (reseteado)")
	}
	t.Logf("reiniciar-toqueActivo: count vuelve a 0 sin toque nuevo")
}
