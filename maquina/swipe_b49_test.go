package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMP del swipe en el escenario B49: DelegadoSwipe.alDeslizar:
const impSwipeB49 = 0x7760

// escenarioSwipeB49: vista objetivo (20,20,200,200) con un
// UISwipeGestureRecognizer adjunto por despacho real y,
// opcionalmente, un UITapGestureRecognizer en la misma vista.
type escenarioSwipeB49 struct {
	ventana uint32
	vista   uint32
	swipe   uint32
	tap     uint32 // 0 si no hay tap
}

// crearSwipeB49 monta el escenario. tapOrden: 0 = sin tap;
// 1 = tap creado antes (swipe = objeto mayor); 2 = tap creado
// después (tap = objeto mayor). conImp registra el IMP real de
// alDeslizar: en DelegadoSwipe. Si configurar es true, fija la
// máscara con setDirection: antes de adjuntar.
func crearSwipeB49(t *testing.T, tapOrden int, conImp bool, mascara uint32, configurar bool) (*Maquina, escenarioSwipeB49) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6008] = "UITapGestureRecognizer"
	m.HLE.Clases[0x6009] = "DelegadoTap"
	m.HLE.Clases[0x6014] = "UISwipeGestureRecognizer"
	m.HLE.Clases[0x6015] = "DelegadoSwipe"
	m.HLE.Metodos["DelegadoTap"] = map[string]uint32{"alTocar:": impTapB45}
	if conImp {
		m.HLE.Metodos["DelegadoSwipe"] = map[string]uint32{"alDeslizar:": impSwipeB49}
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

	esc := escenarioSwipeB49{ventana: winObj, vista: vistaObj}
	crearTap := func() uint32 {
		enviarMensajeHLE(t, m, 0x6008, "alloc", 0, 0, 0)
		obj := m.Registros.R[0]
		enviarMensajeHLE(t, m, 0x6009, "alloc", 0, 0, 0)
		deleg := m.Registros.R[0]
		escribirCadenaTapB45(m, 0x9300, "alTocar:")
		enviarMensajeHLE(t, m, obj, "initWithTarget:action:", deleg, 0x9300, 0)
		enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", obj, 0, 0)
		return obj
	}
	crearSwipe := func() uint32 {
		enviarMensajeHLE(t, m, 0x6014, "alloc", 0, 0, 0)
		obj := m.Registros.R[0]
		enviarMensajeHLE(t, m, 0x6015, "alloc", 0, 0, 0)
		deleg := m.Registros.R[0]
		escribirCadenaTapB45(m, 0x9380, "alDeslizar:")
		enviarMensajeHLE(t, m, obj, "initWithTarget:action:", deleg, 0x9380, 0)
		if configurar {
			enviarMensajeHLE(t, m, obj, "setDirection:", mascara, 0, 0)
		}
		enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", obj, 0, 0)
		return obj
	}
	switch tapOrden {
	case 1:
		esc.tap = crearTap()
		esc.swipe = crearSwipe()
	case 2:
		esc.swipe = crearSwipe()
		esc.tap = crearTap()
	default:
		esc.swipe = crearSwipe()
	}

	// IMP ARM real de alDeslizar: (0x7760): guarda el recognizer
	// (r2), llama al getter state (svc #7) y deja marca «SWIPE» vía
	// _NSLog (svc #6) antes de retornar. Tras el svc del getter el
	// PC es imp+0x18 (mov + 2×movw + svc = 6 insn).
	const selDir = 0x9A00
	const strDir = 0x9A40
	escribirCadenaTapB45(m, selDir, "state")
	escribirCadenaTapB45(m, strDir, "SWIPE")
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := []uint32{0xE1A04002} // mov r4, r2
	prog = append(prog, movw(0, esc.swipe)...)
	prog = append(prog, movw(1, selDir)...)
	prog = append(prog, 0xEF000007) // svc #7: state -> r0
	prog = append(prog, movw(0, strDir)...)
	prog = append(prog, 0xEF000006, 0xE12FFF1E) // svc #6 _NSLog; bx lr
	for i, palabra := range prog {
		m.Memoria.Escribir32(impSwipeB49+uint32(i*4), palabra)
	}
	return m, esc
}

// ejecutarSwipeB49 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter state (IMP+0x18), devuelve el estado leído
// DENTRO del callback y drena el resto del IMP.
func ejecutarSwipeB49(t *testing.T, m *Maquina, fase string) int {
	t.Helper()
	if m.Registros.R[15] != impSwipeB49 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del swipe 0x%X", fase, m.Registros.R[15], impSwipeB49)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impSwipeB49+0x18; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impSwipeB49+0x18 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", fase, m.Registros.R[15])
	}
	estadoDentro := int(m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return estadoDentro
}

// TestSwipeDireccionConfiguradaB49: desplazamiento sobre el umbral
// (30 pt declarados, eje dominante) en dirección configurada
// (Right, máscara fijada vía setDirection:) despacha UNA vez con
// recognized leído dentro del callback; el ended posterior vuelve
// a possible sin segundo dispatch.
func TestSwipeDireccionConfiguradaB49(t *testing.T) {
	m, esc := crearSwipeB49(t, 0, true, swipeDirRight|swipeDirUp, true)
	recog := m.HLE.PanRecogs[esc.swipe]
	if recog == nil || !recog.EsSwipe || recog.Vista != esc.vista {
		t.Fatalf("recognizer swipe = %+v, esperado EsSwipe adjunto a 0x%X", recog, esc.vista)
	}
	enviarMensajeHLE(t, m, esc.swipe, "direction", 0, 0, 0)
	if m.Registros.R[0] != swipeDirRight|swipeDirUp {
		t.Fatalf("direction = %d, esperado la máscara fijada %d", m.Registros.R[0], swipeDirRight|swipeDirUp)
	}

	enviarPanB27(t, m, "began", 100, 100)
	if !m.panRecogActivo || m.panRecogObj != esc.swipe {
		t.Fatal("began no capturó el swipe")
	}
	if m.Registros.R[15] == impSwipeB49 {
		t.Fatal("el swipe despachó ya en began")
	}
	if got := estadoPanB42(t, m, esc.swipe); got != gestoPosible {
		t.Fatalf("estado durante el tracking = %d, esperado possible(0)", got)
	}

	enviarPanB27(t, m, "moved", 135, 102)
	if dentro := ejecutarSwipeB49(t, m, "reconocimiento"); dentro != gestoRecognized {
		t.Fatalf("estado leído dentro del callback = %d, esperado recognized(3)", dentro)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "SWIPE" {
		t.Fatalf("marcas tras reconocer = %q, esperado [SWIPE]", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.swipe); got != gestoRecognized {
		t.Fatalf("estado tras reconocer = %d, esperado recognized(3) hasta el ended", got)
	}

	// Moved posterior: sin segundo dispatch.
	enviarPanB27(t, m, "moved", 160, 103)
	if len(m.Mensajes) != 1 || m.Registros.R[15] == impSwipeB49 {
		t.Fatalf("moved posterior re-despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if !m.panRecogActivo {
		t.Fatal("tras reconocer el tracking no sigue hasta el ended")
	}

	enviarPanB27(t, m, "ended", 160, 103)
	if len(m.Mensajes) != 1 {
		t.Fatalf("el ended re-despachó: %q", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.swipe); got != gestoPosible {
		t.Fatalf("estado tras ended = %d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el tracking sigue activo")
	}
	t.Logf("swipe-configurada: Right +35/+2 reconoce una vez (estado 3 en callback); ended a possible")
}

// TestSwipeDireccionNoConfiguradaB49: dirección no configurada (o
// ninguna, defecto 0 sin setDirection:) al cruzar el umbral
// cancela sin dispatch y termina el tracking.
func TestSwipeDireccionNoConfiguradaB49(t *testing.T) {
	m, esc := crearSwipeB49(t, 0, true, swipeDirLeft, true)
	enviarPanB27(t, m, "began", 100, 100)
	enviarPanB27(t, m, "moved", 135, 100) // Right, no configurada (solo Left)
	if m.Registros.R[15] == impSwipeB49 || len(m.Mensajes) != 0 {
		t.Fatalf("dirección no configurada despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if m.panRecogActivo {
		t.Fatal("el tracking sigue activo tras cancelar por dirección")
	}
	if got := estadoPanB42(t, m, esc.swipe); got != gestoPosible {
		t.Fatalf("estado tras cancelar = %d, esperado possible(0)", got)
	}
	enviarPanB27(t, m, "ended", 135, 100)
	if len(m.Mensajes) != 0 {
		t.Fatalf("ended tras cancelar despachó: %q", m.Mensajes)
	}
	cerrarEventoPanB27(m)

	// Defecto declarado: sin setDirection:, máscara 0 = ninguna.
	m2, esc2 := crearSwipeB49(t, 0, true, 0, false)
	enviarMensajeHLE(t, m2, esc2.swipe, "direction", 0, 0, 0)
	if m2.Registros.R[0] != 0 {
		t.Fatalf("direction por defecto = %d, esperado 0 (ninguna)", m2.Registros.R[0])
	}
	enviarPanB27(t, m2, "began", 100, 100)
	enviarPanB27(t, m2, "moved", 135, 100)
	if m2.Registros.R[15] == impSwipeB49 || len(m2.Mensajes) != 0 || m2.panRecogActivo {
		t.Fatalf("sin configurar despachó o siguió: PC=0x%X mensajes=%q activo=%v",
			m2.Registros.R[15], m2.Mensajes, m2.panRecogActivo)
	}
	t.Logf("swipe-no-configurada: Right con máscara Left y sin configurar (0) cancelan sin dispatch")
}

// TestSwipeBajoUmbralYTransversalB49: soltar bajo el umbral (30 pt)
// no despacha; transversal sobre la tolerancia (15 pt) cancela
// aunque la dirección longitudinal esté configurada.
func TestSwipeBajoUmbralYTransversalB49(t *testing.T) {
	m, esc := crearSwipeB49(t, 0, true, swipeDirRight, true)
	enviarPanB27(t, m, "began", 100, 100)
	enviarPanB27(t, m, "moved", 115, 100) // dx=15 < 30
	if m.panRecogActivo != true || len(m.Mensajes) != 0 {
		t.Fatalf("bajo umbral: activo=%v mensajes=%q, esperado tracking sin dispatch",
			m.panRecogActivo, m.Mensajes)
	}
	enviarPanB27(t, m, "ended", 118, 100) // dx=18 < 30 al soltar
	if m.Registros.R[15] == impSwipeB49 || len(m.Mensajes) != 0 {
		t.Fatalf("soltado bajo umbral despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.swipe); got != gestoPosible {
		t.Fatalf("estado tras soltar bajo umbral = %d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras soltar bajo umbral el tracking sigue activo")
	}

	// Transversal excesivo con longitudinal suficiente y dirección
	// configurada: cancela por tolerancia transversal (15).
	m2, esc2 := crearSwipeB49(t, 0, true, swipeDirRight|swipeDirDown, true)
	enviarPanB27(t, m2, "began", 100, 100)
	enviarPanB27(t, m2, "moved", 135, 125) // dx=35 (dir Right), dy=25 > 15 transversal
	if m2.Registros.R[15] == impSwipeB49 || len(m2.Mensajes) != 0 {
		t.Fatalf("transversal excesivo despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	if m2.panRecogActivo {
		t.Fatal("el tracking sigue activo tras cancelar por transversal")
	}
	if got := estadoPanB42(t, m2, esc2.swipe); got != gestoPosible {
		t.Fatalf("estado tras cancelar por transversal = %d, esperado possible(0)", got)
	}
	t.Logf("swipe-bajoumbral-transversal: +18 al soltar y transversal 25>15 no despachan")
}

// TestSwipeEndedSueltoYSinImpB49: ended sin began no despacha; sin
// IMP el swipe reconoce (estado) sin crash.
func TestSwipeEndedSueltoYSinImpB49(t *testing.T) {
	m, esc := crearSwipeB49(t, 0, true, swipeDirRight, true)
	enviarPanB27(t, m, "ended", 135, 100)
	if m.Registros.R[15] == impSwipeB49 || len(m.Mensajes) != 0 {
		t.Fatalf("ended suelto despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.swipe); got != gestoPosible {
		t.Fatalf("estado tras ended suelto = %d, esperado possible(0)", got)
	}
	cerrarEventoPanB27(m)

	m2, esc2 := crearSwipeB49(t, 0, false, swipeDirRight, true)
	enviarPanB27(t, m2, "began", 100, 100)
	enviarPanB27(t, m2, "moved", 135, 100)
	if got := estadoPanB42(t, m2, esc2.swipe); got != gestoRecognized {
		t.Fatalf("sin IMP: estado tras reconocer = %d, esperado recognized(3)", got)
	}
	enviarPanB27(t, m2, "ended", 135, 100)
	if got := estadoPanB42(t, m2, esc2.swipe); got != gestoPosible {
		t.Fatalf("sin IMP: estado tras ended = %d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 || m2.panRecogActivo {
		t.Fatalf("sin IMP: mensajes=%q activo=%v, esperado sin marca ni tracking",
			m2.Mensajes, m2.panRecogActivo)
	}
	t.Logf("swipe-suelto-sinimp: ended suelto no despacha; sin IMP reconoce sin crash")
}

// TestSwipeVsTapB49: swipe y tap en la misma vista se excluyen por
// objeto mayor (slot único): con swipe mayor despacha el swipe y
// el tap no participa; con tap mayor el tap limpio es del tap y el
// swipe nunca participa.
func TestSwipeVsTapB49(t *testing.T) {
	// --- Swipe mayor (creado el segundo).
	m, esc := crearSwipeB49(t, 1, true, swipeDirRight, true)
	if !(esc.swipe > esc.tap) {
		t.Fatalf("precondición orden: swipe=0x%X tap=0x%X", esc.swipe, esc.tap)
	}
	enviarPanB27(t, m, "began", 100, 100)
	if !m.panRecogActivo || m.panRecogObj != esc.swipe {
		t.Fatalf("began: track=0x%X, esperado el swipe mayor", m.panRecogObj)
	}
	enviarPanB27(t, m, "moved", 135, 100)
	if dentro := ejecutarSwipeB49(t, m, "swipe con tap presente"); dentro != gestoRecognized {
		t.Fatalf("estado en callback = %d, esperado recognized(3)", dentro)
	}
	enviarPanB27(t, m, "ended", 135, 100)
	if got := estadoPanB42(t, m, esc.tap); got != gestoPosible {
		t.Fatalf("el tap participó con swipe mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m.Mensajes) != 1 {
		t.Fatalf("marcas del swipe = %q, esperado 1", m.Mensajes)
	}
	t.Logf("swipe-vs-tap: swipe mayor reconoce el arrastre; el tap no participa")

	// --- Tap mayor (creado el segundo): el tap limpio es del tap.
	m2, esc2 := crearSwipeB49(t, 2, true, swipeDirRight, true)
	if !(esc2.tap > esc2.swipe) {
		t.Fatalf("precondición orden: tap=0x%X swipe=0x%X", esc2.tap, esc2.swipe)
	}
	enviarPanB27(t, m2, "began", 100, 100)
	if !m2.panRecogActivo || m2.panRecogObj != esc2.tap {
		t.Fatalf("began: track=0x%X, esperado el tap mayor", m2.panRecogObj)
	}
	enviarPanB27(t, m2, "ended", 101, 101)
	if m2.Registros.R[15] != impTapB45 {
		t.Fatalf("tap limpio con tap mayor: PC=0x%X, esperado el IMP del tap 0x%X",
			m2.Registros.R[15], impTapB45)
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, esc2.swipe); got != gestoPosible {
		t.Fatalf("el swipe participó con tap mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("el swipe despachó con tap mayor: %q", m2.Mensajes)
	}
	t.Logf("swipe-vs-tap: tap mayor se queda el tap limpio; el swipe no participa")
}
