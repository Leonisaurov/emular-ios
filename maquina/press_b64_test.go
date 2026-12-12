package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMP del press en el escenario B64: DelegadoPress.alPresionar:
const impPressB64 = 0x77C0

type escenarioPressB64 struct {
	ventana uint32
	vista   uint32
	press   uint32
	otro    uint32 // pan o tap según builder; 0 si no hay
}

// escribirImpPressB64 escribe el IMP real del press: lee el getter
// state de su recognizer (r2) vía svc #7 y deja marca «PRESS» vía
// _NSLog. Tras el svc del getter el PC es imp+0x10.
func escribirImpPressB64(m *Maquina) {
	const selDir = 0x9A00
	const strDir = 0x9A40
	escribirCadenaTapB45(m, selDir, "state")
	escribirCadenaTapB45(m, strDir, "PRESS")
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := []uint32{0xE1A00002} // mov r0, r2 (recognizer)
	prog = append(prog, movw(1, selDir)...)
	prog = append(prog, 0xEF000007) // svc #7: state -> r0
	prog = append(prog, movw(0, strDir)...)
	prog = append(prog, 0xEF000006, 0xE12FFF1E) // svc #6 _NSLog «PRESS»; bx lr
	for i, palabra := range prog {
		m.Memoria.Escribir32(impPressB64+uint32(i*4), palabra)
	}
}

// leerEstadoPressB64 avanza dentro del IMP real hasta justo tras
// el svc #7 del getter state (IMP+0x10), devuelve el estado leído
// DENTRO del callback y drena el resto del IMP.
func leerEstadoPressB64(t *testing.T, m *Maquina, fase string) int {
	t.Helper()
	if m.Registros.R[15] != impPressB64 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del press 0x%X", fase, m.Registros.R[15], impPressB64)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impPressB64+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impPressB64+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", fase, m.Registros.R[15])
	}
	estado := int(m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return estado
}

// crearPressB64 monta vista (20,20,200,200) sin recognizers; el
// llamante adjunta press (y opcionalmente otro) vía los helpers.
func crearPressB64(t *testing.T, conImp bool) (*Maquina, escenarioPressB64) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIPanGestureRecognizer"
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6008] = "UITapGestureRecognizer"
	m.HLE.Clases[0x6009] = "DelegadoTap"
	m.HLE.Clases[0x6016] = "DelegadoPan"
	m.HLE.Clases[0x6028] = "UIPressGestureRecognizer"
	m.HLE.Clases[0x6029] = "DelegadoPress"
	m.HLE.Metodos["DelegadoPan"] = map[string]uint32{"alMover:": impPanB45}
	m.HLE.Metodos["DelegadoTap"] = map[string]uint32{"alTocar:": impTapB45}
	if conImp {
		m.HLE.Metodos["DelegadoPress"] = map[string]uint32{"alPresionar:": impPressB64}
	}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:":     0x7100,
		"touchesMoved:withEvent:":     0x7101,
		"touchesBegan:withEvent:":     0x7102,
		"touchesCancelled:withEvent:": 0x7103,
	}
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	vistaObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(200))
	enviarMensajeHLE(t, m, vistaObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[vistaObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{vistaObj}
	escribirImpPressB64(m)
	return m, escenarioPressB64{ventana: winObj, vista: vistaObj}
}

func adjuntarPressB64(t *testing.T, m *Maquina, esc *escenarioPressB64) {
	t.Helper()
	enviarMensajeHLE(t, m, 0x6028, "alloc", 0, 0, 0)
	esc.press = m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6029, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9300, "alPresionar:")
	enviarMensajeHLE(t, m, esc.press, "initWithTarget:action:", deleg, 0x9300, 0)
	enviarMensajeHLE(t, m, esc.vista, "addGestureRecognizer:", esc.press, 0, 0)
}

func adjuntarOtroB64(t *testing.T, m *Maquina, esc *escenarioPressB64, otro string) {
	t.Helper()
	var claseAddr, delegAddr uint32
	var accion string
	var dir uint32
	if otro == "pan" {
		claseAddr, delegAddr, accion, dir = 0x6000, 0x6016, "alMover:", 0x9380
	} else {
		claseAddr, delegAddr, accion, dir = 0x6008, 0x6009, "alTocar:", 0x9380
	}
	enviarMensajeHLE(t, m, claseAddr, "alloc", 0, 0, 0)
	esc.otro = m.Registros.R[0]
	enviarMensajeHLE(t, m, delegAddr, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, dir, accion)
	enviarMensajeHLE(t, m, esc.otro, "initWithTarget:action:", deleg, dir, 0)
	enviarMensajeHLE(t, m, esc.vista, "addGestureRecognizer:", esc.otro, 0, 0)
}

// TestPressSecuenciaB64: began despacha UNA vez al capturar (sin
// esperar duración ni soltar, a diferencia de tap/long-press);
// moved dentro de tolerancia (10 pt) despacha changed; ended
// despacha ended una vez. Los estados 1/2/3 se leen DENTRO del IMP
// real vía el getter state; tras el ended el estado queda ended
// hasta el siguiente began, que rearma (persistencia declarada).
func TestPressSecuenciaB64(t *testing.T) {
	m, esc := crearPressB64(t, true)
	adjuntarPressB64(t, m, &esc)
	recog := m.HLE.PanRecogs[esc.press]
	if recog == nil || !recog.EsPress || recog.Vista != esc.vista {
		t.Fatalf("recognizer press = %+v, esperado EsPress adjunto a 0x%X", recog, esc.vista)
	}

	enviarPanB27(t, m, "began", 100, 100)
	if got := leerEstadoPressB64(t, m, "press began"); got != gestoBegan {
		t.Fatalf("press began: estado en callback=%d, esperado began(1)", got)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "PRESS" {
		t.Fatalf("marcas tras began=%q, esperado [PRESS]", m.Mensajes)
	}
	if !m.panRecogActivo {
		t.Fatal("tras began el tracking no sigue activo")
	}

	enviarPanB27(t, m, "moved", 105, 103)
	if got := leerEstadoPressB64(t, m, "press moved"); got != gestoChanged {
		t.Fatalf("press moved: estado en callback=%d, esperado changed(2)", got)
	}
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas tras moved=%q, esperado 2", m.Mensajes)
	}

	enviarPanB27(t, m, "ended", 105, 103)
	if got := leerEstadoPressB64(t, m, "press ended"); got != gestoEnded {
		t.Fatalf("press ended: estado en callback=%d, esperado ended(3)", got)
	}
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras ended=%q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el tracking sigue activo")
	}
	if got := estadoPanB42(t, m, esc.press); got != gestoEnded {
		t.Fatalf("estado tras ended=%d, esperado ended(3) persistente hasta el siguiente began", got)
	}

	// Rearme: el siguiente began vuelve a despachar began(1).
	enviarPanB27(t, m, "began", 100, 100)
	if got := leerEstadoPressB64(t, m, "press rearme began"); got != gestoBegan {
		t.Fatalf("rearme: estado en callback=%d, esperado began(1)", got)
	}
	enviarPanB27(t, m, "ended", 100, 100)
	if got := leerEstadoPressB64(t, m, "press rearme ended"); got != gestoEnded {
		t.Fatalf("rearme ended: estado en callback=%d, esperado ended(3)", got)
	}
	t.Logf("press-secuencia: began(1)->changed(2)->ended(3) en callback y rearme en el siguiente began")
}

// TestPressCancelacionB64: superar la tolerancia (10 pt) antes del
// ended cancela sin ended y termina el tracking (ese moved sigue la
// cadena normal); un ended directo ya sobre tolerancia tampoco
// despacha ended.
func TestPressCancelacionB64(t *testing.T) {
	m, esc := crearPressB64(t, true)
	adjuntarPressB64(t, m, &esc)
	enviarPanB27(t, m, "began", 100, 100)
	if got := leerEstadoPressB64(t, m, "press cancel began"); got != gestoBegan {
		t.Fatalf("began inicial: estado=%d, esperado began(1)", got)
	}
	enviarPanB27(t, m, "moved", 120, 100) // dx=20 > 10: cancela y cae a la cadena normal
	if m.panRecogActivo {
		t.Fatal("tras superar la tolerancia el tracking sigue activo")
	}
	// El moved cancelado llega a la vista genérica (touchesMoved de
	// VistaPrueba, PC 0x7101): no se pierde ni re-despacha al press
	// (condición 3 del crítico B64).
	if m.Registros.R[15] != 0x7101 {
		t.Fatalf("moved cancelado: PC=0x%X, esperado 0x7101 (touchesMoved genérico de la vista)", m.Registros.R[15])
	}
	if len(m.Mensajes) != 1 {
		t.Fatalf("marcas tras cancelar=%q, esperado solo la de began (sin ended)", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.press); got != gestoPosible {
		t.Fatalf("estado tras cancelar=%d, esperado possible(0)", got)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 120, 100)
	if len(m.Mensajes) != 1 || m.Registros.R[15] == impPressB64 {
		t.Fatalf("ended posterior despachó: mensajes=%q PC=0x%X", m.Mensajes, m.Registros.R[15])
	}
	cerrarEventoPanB27(m)

	// Ended directo ya sobre tolerancia (sin moved previo).
	m2, esc2 := crearPressB64(t, true)
	adjuntarPressB64(t, m2, &esc2)
	enviarPanB27(t, m2, "began", 100, 100)
	if got := leerEstadoPressB64(t, m2, "press ended-far began"); got != gestoBegan {
		t.Fatalf("began: estado=%d, esperado began(1)", got)
	}
	enviarPanB27(t, m2, "ended", 135, 100) // dx=35 > 10 en el propio ended
	if len(m2.Mensajes) != 1 || m2.Registros.R[15] == impPressB64 {
		t.Fatalf("ended sobre tolerancia despachó: mensajes=%q PC=0x%X", m2.Mensajes, m2.Registros.R[15])
	}
	if got := estadoPanB42(t, m2, esc2.press); got != gestoPosible {
		t.Fatalf("estado tras ended sobre tolerancia=%d, esperado possible(0)", got)
	}
	t.Logf("press-cancelacion: moved +20 y ended directo +35 cancelan sin ended")
}

// TestPressEndedSueltoYSinImpB64: ended suelto sin began no
// despacha; sin IMP el press rastrea y fija estados sin crash.
func TestPressEndedSueltoYSinImpB64(t *testing.T) {
	m, esc := crearPressB64(t, true)
	adjuntarPressB64(t, m, &esc)
	enviarPanB27(t, m, "ended", 100, 100)
	if m.Registros.R[15] == impPressB64 || len(m.Mensajes) != 0 {
		t.Fatalf("ended suelto despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.press); got != gestoPosible {
		t.Fatalf("estado tras ended suelto=%d, esperado possible(0)", got)
	}
	cerrarEventoPanB27(m)

	m2, esc2 := crearPressB64(t, false)
	adjuntarPressB64(t, m2, &esc2)
	enviarPanB27(t, m2, "began", 100, 100)
	if got := estadoPanB42(t, m2, esc2.press); got != gestoBegan {
		t.Fatalf("sin IMP: estado tras began=%d, esperado began(1)", got)
	}
	enviarPanB27(t, m2, "moved", 105, 103)
	if got := estadoPanB42(t, m2, esc2.press); got != gestoChanged {
		t.Fatalf("sin IMP: estado tras moved=%d, esperado changed(2)", got)
	}
	enviarPanB27(t, m2, "ended", 105, 103)
	if got := estadoPanB42(t, m2, esc2.press); got != gestoEnded {
		t.Fatalf("sin IMP: estado tras ended=%d, esperado ended(3) persistente", got)
	}
	if len(m2.Mensajes) != 0 || m2.panRecogActivo {
		t.Fatalf("sin IMP: mensajes=%q activo=%v, esperado sin marca ni tracking",
			m2.Mensajes, m2.panRecogActivo)
	}
	t.Logf("press-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash")
}

// TestPressVsPanB64: press y pan en la misma vista se excluyen por
// objeto mayor: con press mayor despacha began/changed/ended de
// press (estados 1/2/3 en callback) y el pan no participa; con pan
// mayor el gesto continuo es del pan y el press no participa.
func TestPressVsPanB64(t *testing.T) {
	// Press mayor (creado el segundo).
	m, esc := crearPressB64(t, true)
	adjuntarOtroB64(t, m, &esc, "pan")
	adjuntarPressB64(t, m, &esc)
	if !(esc.press > esc.otro) {
		t.Fatalf("precondición orden: press=0x%X pan=0x%X", esc.press, esc.otro)
	}
	enviarPanB27(t, m, "began", 100, 100)
	if got := leerEstadoPressB64(t, m, "press mayor began"); got != gestoBegan {
		t.Fatalf("press mayor began: estado=%d, esperado began(1)", got)
	}
	enviarPanB27(t, m, "moved", 105, 103)
	if got := leerEstadoPressB64(t, m, "press mayor moved"); got != gestoChanged {
		t.Fatalf("press mayor moved: estado=%d, esperado changed(2)", got)
	}
	enviarPanB27(t, m, "ended", 105, 103)
	if got := leerEstadoPressB64(t, m, "press mayor ended"); got != gestoEnded {
		t.Fatalf("press mayor ended: estado=%d, esperado ended(3)", got)
	}
	if got := estadoPanB42(t, m, esc.otro); got != gestoPosible {
		t.Fatalf("el pan participó con press mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas del press mayor=%q, esperado 3", m.Mensajes)
	}
	t.Logf("press-vs-pan: press mayor despacha 1/2/3; el pan no participa")

	// Pan mayor (creado el segundo).
	m2, esc2 := crearPressB64(t, true)
	adjuntarPressB64(t, m2, &esc2)
	adjuntarOtroB64(t, m2, &esc2, "pan")
	if !(esc2.otro > esc2.press) {
		t.Fatalf("precondición orden: pan=0x%X press=0x%X", esc2.otro, esc2.press)
	}
	enviarPanB27(t, m2, "began", 100, 100)
	if m2.Registros.R[15] != impPanB45 {
		t.Fatalf("began con pan mayor: PC=0x%X, esperado el IMP del pan", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "moved", 130, 120)
	if m2.Registros.R[15] != impPanB45 {
		t.Fatalf("moved con pan mayor: PC=0x%X, esperado el IMP del pan", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "ended", 130, 120)
	if m2.Registros.R[15] != impPanB45 {
		t.Fatalf("ended con pan mayor: PC=0x%X, esperado el IMP del pan", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, esc2.press); got != gestoPosible {
		t.Fatalf("el press participó con pan mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("el press despachó con pan mayor: %q", m2.Mensajes)
	}
	t.Logf("press-vs-pan: pan mayor se queda el gesto continuo; el press no participa")
}

// TestPressVsTapB64: press y tap en la misma vista se excluyen por
// objeto mayor: con press mayor despacha began inmediato (sin
// esperar a soltar, a diferencia del tap) y el tap no participa;
// con tap mayor el tap limpio es del tap y el press no participa.
func TestPressVsTapB64(t *testing.T) {
	// Press mayor (creado el segundo).
	m, esc := crearPressB64(t, true)
	adjuntarOtroB64(t, m, &esc, "tap")
	adjuntarPressB64(t, m, &esc)
	if !(esc.press > esc.otro) {
		t.Fatalf("precondición orden: press=0x%X tap=0x%X", esc.press, esc.otro)
	}
	enviarPanB27(t, m, "began", 100, 100)
	if got := leerEstadoPressB64(t, m, "press mayor began"); got != gestoBegan {
		t.Fatalf("press mayor began: estado=%d, esperado began(1) inmediato", got)
	}
	enviarPanB27(t, m, "ended", 100, 100)
	if got := leerEstadoPressB64(t, m, "press mayor ended"); got != gestoEnded {
		t.Fatalf("press mayor ended: estado=%d, esperado ended(3)", got)
	}
	if got := estadoPanB42(t, m, esc.otro); got != gestoPosible {
		t.Fatalf("el tap participó con press mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas del press mayor=%q, esperado 2 (began+ended)", m.Mensajes)
	}
	t.Logf("press-vs-tap: press mayor despacha al instante; el tap no participa")

	// Tap mayor (creado el segundo): el tap limpio es del tap.
	m2, esc2 := crearPressB64(t, true)
	adjuntarPressB64(t, m2, &esc2)
	adjuntarOtroB64(t, m2, &esc2, "tap")
	if !(esc2.otro > esc2.press) {
		t.Fatalf("precondición orden: tap=0x%X press=0x%X", esc2.otro, esc2.press)
	}
	enviarPanB27(t, m2, "began", 100, 100)
	if !m2.panRecogActivo || m2.panRecogObj != esc2.otro {
		t.Fatalf("began: track=0x%X, esperado el tap mayor sin dispatch aún", m2.panRecogObj)
	}
	if m2.Registros.R[15] == impTapB45 {
		t.Fatal("el tap despachó ya en began")
	}
	enviarPanB27(t, m2, "ended", 101, 101)
	if m2.Registros.R[15] != impTapB45 {
		t.Fatalf("ended con tap mayor: PC=0x%X, esperado el IMP del tap", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, esc2.press); got != gestoPosible {
		t.Fatalf("el press participó con tap mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("el press despachó con tap mayor: %q", m2.Mensajes)
	}
	t.Logf("press-vs-tap: tap mayor se queda el tap limpio; el press no participa")
}

// TestPressPivoteToleranciaB64 (condición 1 del crítico): a
// distancia euclídea EXACTAMENTE 10 pt la regla `>` no cancela:
// (a) moved a (x+10,y) y a (x+6,y+8) despachan changed; (b) ended
// a exactamente 10 despacha ended (no cancela).
func TestPressPivoteToleranciaB64(t *testing.T) {
	// (a1) moved axial exactamente 10.
	m, esc := crearPressB64(t, true)
	adjuntarPressB64(t, m, &esc)
	enviarPanB27(t, m, "began", 100, 100)
	if got := leerEstadoPressB64(t, m, "pivote began"); got != gestoBegan {
		t.Fatalf("began: estado=%d, esperado began(1)", got)
	}
	enviarPanB27(t, m, "moved", 110, 100) // dist == 10 exacta
	if got := leerEstadoPressB64(t, m, "pivote moved axial"); got != gestoChanged {
		t.Fatalf("moved a dist==10: estado en callback=%d, esperado changed(2) (no cancela)", got)
	}
	enviarPanB27(t, m, "ended", 110, 100)
	if got := leerEstadoPressB64(t, m, "pivote ended axial"); got != gestoEnded {
		t.Fatalf("ended a dist==10: estado en callback=%d, esperado ended(3)", got)
	}

	// (a2) moved diagonal (6,8): euclídea exactamente 10.
	m2, esc2 := crearPressB64(t, true)
	adjuntarPressB64(t, m2, &esc2)
	enviarPanB27(t, m2, "began", 100, 100)
	if got := leerEstadoPressB64(t, m2, "pivote began diag"); got != gestoBegan {
		t.Fatalf("began diag: estado=%d, esperado began(1)", got)
	}
	enviarPanB27(t, m2, "moved", 106, 108) // (6,8): dist == 10 exacta
	if got := leerEstadoPressB64(t, m2, "pivote moved diag"); got != gestoChanged {
		t.Fatalf("moved (6,8): estado en callback=%d, esperado changed(2) (no cancela)", got)
	}
	enviarPanB27(t, m2, "ended", 106, 108)
	if got := leerEstadoPressB64(t, m2, "pivote ended diag"); got != gestoEnded {
		t.Fatalf("ended (6,8): estado en callback=%d, esperado ended(3)", got)
	}
	_ = esc
	_ = esc2
	t.Logf("press-pivote: dist==10 despacha changed y ended (axial y diagonal 6,8)")
}

// TestPressBeganFueraVistaB64 (condición 2 del crítico): began
// FUERA de la vista adjunta no captura el press ni despacha; el
// toque sigue su camino normal y la vista genérica recibe sus
// fases (PCs observables 0x7102 began / 0x7100 ended de VistaPrueba).
func TestPressBeganFueraVistaB64(t *testing.T) {
	m, esc := crearPressB64(t, true)
	adjuntarPressB64(t, m, &esc)
	// (260,100) está fuera de la vista (20,20,200,200): x>220.
	enviarPanB27(t, m, "began", 260, 100)
	if m.panRecogActivo && m.panRecogObj == esc.press {
		t.Fatal("began fuera de la vista capturó el press")
	}
	if m.Registros.R[15] != 0x7102 {
		t.Fatalf("began fuera: PC=0x%X, esperado 0x7102 (touchesBegan genérico de la vista)", m.Registros.R[15])
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("began fuera despachó al press: %q", m.Mensajes)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 260, 100)
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("ended fuera: PC=0x%X, esperado 0x7100 (touchesEnded genérico de la vista)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, esc.press); got != gestoPosible {
		t.Fatalf("estado del press tras gesto fuera=%d, esperado possible(0)", got)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("gesto fuera dejó marca del press: %q", m.Mensajes)
	}
	t.Logf("press-fuera-vista: sin captura; la vista genérica recibe began/ended (0x7102/0x7100)")
}
