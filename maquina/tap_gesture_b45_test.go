package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMPs del escenario B45 (fabricado como el de B42).
const (
	impTapB45   = 0x7720 // DelegadoTap.alTocar: — IMP ARM real escrito por el builder
	impPanB45   = 0x7700 // DelegadoPan.alMover: (sin código: solo se captura el PC)
	impBotonB45 = 0x7000 // DelegadoBoton.accion:
)

// escenarioTapB45: vista objetivo (20,20,200,200) con botón hijo en
// (20,20,80,44) y recognizers adjuntos por despacho real.
type escenarioTapB45 struct {
	ventana  uint32
	vista    uint32
	tap      uint32
	pan      uint32 // 0 si no hay pan
	delegTap uint32
}

func escribirCadenaTapB45(m *Maquina, dir uint32, s string) {
	for i, c := range []byte(s) {
		m.Memoria.Escribir8(dir+uint32(i), c)
	}
	m.Memoria.Escribir8(dir+uint32(len(s)), 0)
}

// crearTapB45 monta el escenario. panOrden: 0 = sin pan; 1 = pan
// creado ANTES que el tap (tap = objeto mayor); 2 = pan creado
// DESPUÉS que el tap (pan = objeto mayor). conImp registra el IMP
// real de alTocar: en DelegadoTap (si false, el tap rastrea sin IMP).
func crearTapB45(t *testing.T, panOrden int, conImp bool) (*Maquina, escenarioTapB45) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIPanGestureRecognizer"
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6004] = "DelegadoBoton"
	m.HLE.Clases[0x6008] = "UITapGestureRecognizer"
	m.HLE.Clases[0x6009] = "DelegadoTap"
	m.HLE.Clases[0x6010] = "DelegadoPan"
	m.HLE.Metodos["DelegadoPan"] = map[string]uint32{"alMover:": impPanB45}
	if conImp {
		m.HLE.Metodos["DelegadoTap"] = map[string]uint32{"alTocar:": impTapB45}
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

	// Vista objetivo por despacho real.
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	vistaObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(200))
	enviarMensajeHLE(t, m, vistaObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[vistaObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{vistaObj}

	// Botón hijo (20,20,80,44) dentro de la vista objetivo.
	m.HLE.Instancias[0x6004] = "DelegadoBoton"
	m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accion:": impBotonB45}
	const btnObj = 0x5000
	m.HLE.Instancias[btnObj] = "UIButton"
	m.HLE.Botones[btnObj] = &BotonUI{X: 20, Y: 20, Ancho: 80, Alto: 44, Target: 0x6004, Accion: "accion:", TituloTexto: "Boton"}
	m.HLE.Vistas[btnObj] = &VistaUI{Objeto: btnObj, Clase: "UIButton", Rect: [4]float32{20, 20, 80, 44},
		Padre: vistaObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
	m.HLE.Vistas[vistaObj].Subvistas = []uint32{btnObj}

	esc := escenarioTapB45{ventana: winObj, vista: vistaObj}
	crearRecog := func(claseAddr, delegClaseAddr uint32, accion string, dirAccion uint32) uint32 {
		enviarMensajeHLE(t, m, claseAddr, "alloc", 0, 0, 0)
		obj := m.Registros.R[0]
		enviarMensajeHLE(t, m, delegClaseAddr, "alloc", 0, 0, 0)
		deleg := m.Registros.R[0]
		escribirCadenaTapB45(m, dirAccion, accion)
		enviarMensajeHLE(t, m, obj, "initWithTarget:action:", deleg, dirAccion, 0)
		enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", obj, 0, 0)
		return obj
	}
	crearTap := func() uint32 {
		enviarMensajeHLE(t, m, 0x6008, "alloc", 0, 0, 0)
		obj := m.Registros.R[0]
		enviarMensajeHLE(t, m, 0x6009, "alloc", 0, 0, 0)
		esc.delegTap = m.Registros.R[0]
		escribirCadenaTapB45(m, 0x9300, "alTocar:")
		enviarMensajeHLE(t, m, obj, "initWithTarget:action:", esc.delegTap, 0x9300, 0)
		enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", obj, 0, 0)
		return obj
	}
	switch panOrden {
	case 1: // pan primero (objeto menor), tap después (mayor)
		esc.pan = crearRecog(0x6000, 0x6010, "alMover:", 0x9380)
		esc.tap = crearTap()
	case 2: // tap primero (menor), pan después (mayor)
		esc.tap = crearTap()
		esc.pan = crearRecog(0x6000, 0x6010, "alMover:", 0x9380)
	default:
		esc.tap = crearTap()
	}

	// IMP ARM real de alTocar: (0x7720): guarda el recognizer (r2),
	// llama al getter state (svc #7) y vuelca r0 en 0x9E00; luego
	// marca «TAP» vía _NSLog (svc #6) y retorna. Tras el svc del
	// getter el PC es imp+0x18 (mov + 2×movw + svc = 6 insn).
	const selDir = 0x9A00
	const strDir = 0x9A40
	const capDir = 0x9E00
	escribirCadenaTapB45(m, selDir, "state")
	escribirCadenaTapB45(m, strDir, "TAP")
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := []uint32{0xE1A04002} // mov r4, r2
	prog = append(prog, movw(0, esc.tap)...)
	prog = append(prog, movw(1, selDir)...)
	prog = append(prog, 0xEF000007) // svc #7: state -> r0
	prog = append(prog, movw(5, capDir)...)
	prog = append(prog, 0xE5805000, 0xE5805004) // str r0, [r5]; str r1, [r5, #4]
	prog = append(prog, movw(0, strDir)...)
	prog = append(prog, 0xEF000006, 0xE12FFF1E) // svc #6 _NSLog; bx lr
	for i, palabra := range prog {
		m.Memoria.Escribir32(impTapB45+uint32(i*4), palabra)
	}
	_ = capDir
	return m, esc
}

// ejecutarTapYaB45 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter (IMP+0x18), devuelve el estado leído DENTRO del
// callback y drena el resto del IMP (marca «TAP» + retorno).
func ejecutarTapYaB45(t *testing.T, m *Maquina, fase string) int {
	t.Helper()
	if m.Registros.R[15] != impTapB45 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del tap 0x%X", fase, m.Registros.R[15], impTapB45)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impTapB45+0x18; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impTapB45+0x18 {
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

// TestTapLimpioGanaBotonB45: tap limpio (began+ended dentro del
// umbral) sobre un punto que también cae en el botón hijo: el tap
// recognizer captura en began y consume el ended — despacha UNA
// vez al IMP con estado recognized leído dentro del callback; el
// botón NO se dispara (precedencia declarada). Segunda adjunción
// del mismo recognizer ignorada (como B42).
func TestTapLimpioGanaBotonB45(t *testing.T) {
	m, esc := crearTapB45(t, 0, true)
	recog := m.HLE.PanRecogs[esc.tap]
	if recog == nil || !recog.EsTap || recog.Vista != esc.vista {
		t.Fatalf("recognizer tap = %+v, esperado EsTap adjunto a 0x%X", recog, esc.vista)
	}
	// Segunda adjunción del mismo recognizer: ignorada (B42).
	enviarMensajeHLE(t, m, esc.ventana, "addGestureRecognizer:", esc.tap, 0, 0)
	if recog.Vista != esc.vista {
		t.Fatalf("segunda adjunción movió el recognizer a 0x%X", recog.Vista)
	}

	// (60,40) está en la vista objetivo y en el botón hijo.
	enviarPanB27(t, m, "began", 60, 40)
	if !m.panRecogActivo || m.panRecogObj != esc.tap {
		t.Fatal("began no capturó el tap recognizer")
	}
	if m.Registros.R[15] == impTapB45 {
		t.Fatal("el tap despachó ya en began (debe esperar al ended)")
	}
	if got := estadoPanB42(t, m, esc.tap); got != gestoPosible {
		t.Fatalf("estado durante el tracking = %d, esperado possible(0)", got)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("dispatches antes del ended: %q", m.Mensajes)
	}

	enviarPanB27(t, m, "ended", 62, 42)
	if m.Registros.R[15] == impBotonB45 {
		t.Fatal("el botón hijo se disparó: el tap debía ganar el ended")
	}
	if dentro := ejecutarTapYaB45(t, m, "ended limpio"); dentro != gestoRecognized {
		t.Fatalf("estado leído dentro del callback = %d, esperado recognized(3)", dentro)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "TAP" {
		t.Fatalf("marcas tras reconocer = %q, esperado exactamente [TAP]", m.Mensajes)
	}
	if m.panRecogActivo {
		t.Fatal("tras reconocer el tracking sigue activo")
	}
	if got := estadoPanB42(t, m, esc.tap); got != gestoRecognized {
		t.Fatalf("estado tras reconocer = %d, esperado recognized(3) hasta el siguiente began", got)
	}

	// Segundo ended suelto: no re-despacha (el botón sí puede
	// responder ahora: PC = su IMP, no el del tap).
	enviarPanB27(t, m, "ended", 62, 42)
	if m.Registros.R[15] == impTapB45 {
		t.Fatal("el segundo ended re-despachó el tap")
	}
	if len(m.Mensajes) != 1 {
		t.Fatalf("marcas tras el ended suelto = %q", m.Mensajes)
	}
	cerrarEventoPanB27(m)
	t.Logf("tap-limpio: recognized una vez en (62,42) con estado 3 en callback; gana al botón")
}

// TestTapBajoUmbralB45: moved dentro del umbral (10 pt euclídeos)
// no despacha nada; el ended dentro del umbral reconoce una vez.
func TestTapBajoUmbralB45(t *testing.T) {
	m, esc := crearTapB45(t, 0, true)
	enviarPanB27(t, m, "began", 100, 100)
	enviarPanB27(t, m, "moved", 105, 103) // dist² = 34 <= 100
	if m.Registros.R[15] == impTapB45 {
		t.Fatal("el tap despachó en moved bajo umbral")
	}
	if !m.panRecogActivo || len(m.Mensajes) != 0 {
		t.Fatalf("bajo umbral: activo=%v mensajes=%q, esperado tracking sin dispatch",
			m.panRecogActivo, m.Mensajes)
	}
	enviarPanB27(t, m, "ended", 107, 104) // dist² = 65 <= 100
	if dentro := ejecutarTapYaB45(t, m, "ended bajo umbral"); dentro != gestoRecognized {
		t.Fatalf("estado en callback = %d, esperado recognized(3)", dentro)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "TAP" {
		t.Fatalf("marcas = %q, esperado [TAP]", m.Mensajes)
	}
	_ = esc
	t.Logf("tap-bajo-umbral: moved (105,103) sin dispatch; ended (107,104) reconoce")
}

// TestTapArrastreCancelaB45: desplazamiento sobre el umbral antes
// del ended cancela sin dispatch (ni en el moved que cruza ni en
// el ended posterior); un ended directo ya sobre el umbral
// tampoco despacha.
func TestTapArrastreCancelaB45(t *testing.T) {
	m, esc := crearTapB45(t, 0, true)
	enviarPanB27(t, m, "began", 100, 100)
	enviarPanB27(t, m, "moved", 130, 100) // dx=30 > 10: cancela
	if m.Registros.R[15] == impTapB45 || len(m.Mensajes) != 0 {
		t.Fatalf("arrastre despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if m.panRecogActivo {
		t.Fatal("el tracking sigue activo tras cancelar por umbral")
	}
	if got := estadoPanB42(t, m, esc.tap); got != gestoPosible {
		t.Fatalf("estado tras cancelar = %d, esperado possible(0)", got)
	}
	enviarPanB27(t, m, "ended", 130, 100)
	if m.Registros.R[15] == impTapB45 || len(m.Mensajes) != 0 {
		t.Fatalf("ended tras cancelar despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	cerrarEventoPanB27(m)

	// Variante: began→ended directo ya sobre el umbral (sin moved).
	m2, esc2 := crearTapB45(t, 0, true)
	enviarPanB27(t, m2, "began", 100, 100)
	enviarPanB27(t, m2, "ended", 100, 135) // dy=35 > 10
	if m2.Registros.R[15] == impTapB45 || len(m2.Mensajes) != 0 {
		t.Fatalf("ended sobre umbral despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	if got := estadoPanB42(t, m2, esc2.tap); got != gestoPosible {
		t.Fatalf("estado tras ended sobre umbral = %d, esperado possible(0)", got)
	}
	t.Logf("tap-arrastre: moved a +30 y ended directo a +35 cancelan sin dispatch")
}

// TestTapEndedSueltoYSinImpB45: ended sin began no despacha; el tap
// sin IMP rastrea y reconoce (estado) sin crash ni marca.
func TestTapEndedSueltoYSinImpB45(t *testing.T) {
	m, esc := crearTapB45(t, 0, true)
	enviarPanB27(t, m, "ended", 100, 100)
	if m.Registros.R[15] == impTapB45 || len(m.Mensajes) != 0 {
		t.Fatalf("ended suelto despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.tap); got != gestoPosible {
		t.Fatalf("estado tras ended suelto = %d, esperado possible(0)", got)
	}
	cerrarEventoPanB27(m)

	m2, esc2 := crearTapB45(t, 0, false) // DelegadoTap sin IMP de alTocar:
	if m2.HLE.PanRecogs[esc2.tap] == nil || !m2.HLE.PanRecogs[esc2.tap].EsTap {
		t.Fatalf("tap sin IMP mal creado: %+v", m2.HLE.PanRecogs[esc2.tap])
	}
	enviarPanB27(t, m2, "began", 100, 100)
	enviarPanB27(t, m2, "ended", 101, 101)
	if len(m2.Mensajes) != 0 {
		t.Fatalf("tap sin IMP dejó marca: %q", m2.Mensajes)
	}
	if m2.Registros.R[15] == impTapB45 {
		t.Fatal("tap sin IMP saltó a un IMP inexistente")
	}
	if got := estadoPanB42(t, m2, esc2.tap); got != gestoRecognized {
		t.Fatalf("estado del tap sin IMP tras reconocer = %d, esperado recognized(3)", got)
	}
	if m2.panRecogActivo {
		t.Fatal("tap sin IMP: tracking sigue activo tras ended")
	}
	t.Logf("tap-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash")
}

// TestTapAddTargetReasignaB45: addTarget:action: reasigna
// target/acción como en B42; el tap limpio despacha al IMP final.
func TestTapAddTargetReasignaB45(t *testing.T) {
	m, esc := crearTapB45(t, 0, true)
	recog := m.HLE.PanRecogs[esc.tap]
	escribirCadenaTapB45(m, 0x9480, "accion:")
	enviarMensajeHLE(t, m, esc.tap, "addTarget:action:", 0x6004, 0x9480, 0)
	if recog.Target != 0x6004 || recog.Accion != "accion:" || !recog.EsTap {
		t.Fatalf("tras addTarget a A: target=0x%X accion=%q EsTap=%v",
			recog.Target, recog.Accion, recog.EsTap)
	}
	escribirCadenaTapB45(m, 0x9500, "alTocar:")
	enviarMensajeHLE(t, m, esc.tap, "addTarget:action:", esc.delegTap, 0x9500, 0)
	if recog.Target != esc.delegTap || recog.Accion != "alTocar:" {
		t.Fatalf("tras addTarget a B: target=0x%X accion=%q", recog.Target, recog.Accion)
	}
	enviarPanB27(t, m, "began", 100, 100)
	enviarPanB27(t, m, "ended", 100, 100)
	if dentro := ejecutarTapYaB45(t, m, "tap tras reasignar"); dentro != gestoRecognized {
		t.Fatalf("estado en callback = %d, esperado recognized(3)", dentro)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "TAP" {
		t.Fatalf("marcas = %q, esperado [TAP] del target reasignado", m.Mensajes)
	}
	t.Logf("tap-addtarget: reasigna A->B y despacha B")
}

// TestTapVsPanMismaVistaB45: tap y pan adjuntos a la misma vista
// comparten el slot único de tracking — el began elige el
// recognizer de objeto mayor y solo ese rastrea el gesto.
// Con tap mayor: tap limpio reconoce sin pan; el arrastre cancela
// el tap sin que el pan participe. Con pan mayor: el gesto es de
// pan (began/ended B42) y el tap nunca participa.
func TestTapVsPanMismaVistaB45(t *testing.T) {
	// --- Tap mayor (creado el segundo).
	m, esc := crearTapB45(t, 1, true)
	if !(esc.tap > esc.pan) {
		t.Fatalf("precondición orden: tap=0x%X pan=0x%X", esc.tap, esc.pan)
	}
	enviarPanB27(t, m, "began", 150, 150)
	if m.Registros.R[15] == impPanB45 || m.panRecogObj != esc.tap {
		t.Fatalf("began: PC=0x%X track=0x%X, esperado tracking del tap sin dispatch del pan",
			m.Registros.R[15], m.panRecogObj)
	}
	enviarPanB27(t, m, "ended", 150, 150)
	if dentro := ejecutarTapYaB45(t, m, "tap limpio con pan presente"); dentro != gestoRecognized {
		t.Fatalf("estado en callback = %d, esperado recognized(3)", dentro)
	}
	if got := estadoPanB42(t, m, esc.pan); got != gestoPosible {
		t.Fatalf("el pan participó: estado=%d, esperado possible(0)", got)
	}
	// Arrastre posterior: cancela el tap; el pan tampoco participa.
	enviarPanB27(t, m, "began", 150, 150)
	enviarPanB27(t, m, "moved", 190, 150)
	if m.Registros.R[15] == impPanB45 || len(m.Mensajes) != 1 {
		t.Fatalf("arrastre con tap mayor: PC=0x%X mensajes=%q (el pan no debe participar)",
			m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.pan); got != gestoPosible {
		t.Fatalf("el pan participó en el arrastre: estado=%d", got)
	}
	enviarPanB27(t, m, "ended", 190, 150)
	if m.Registros.R[15] == impTapB45 || len(m.Mensajes) != 1 {
		t.Fatalf("ended del arrastre despachó el tap: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	cerrarEventoPanB27(m)
	t.Logf("tap-vs-pan: tap mayor reconoce el tap y cancela el arrastre; el pan no participa")

	// --- Pan mayor (creado el segundo): el gesto es del pan.
	m2, esc2 := crearTapB45(t, 2, true)
	if !(esc2.pan > esc2.tap) {
		t.Fatalf("precondición orden: pan=0x%X tap=0x%X", esc2.pan, esc2.tap)
	}
	enviarPanB27(t, m2, "began", 150, 150)
	if m2.Registros.R[15] != impPanB45 {
		t.Fatalf("began con pan mayor: PC=0x%X, esperado el IMP del pan 0x%X",
			m2.Registros.R[15], impPanB45)
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "ended", 150, 150)
	if m2.Registros.R[15] != impPanB45 {
		t.Fatalf("ended con pan mayor: PC=0x%X, esperado el IMP del pan", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, esc2.tap); got != gestoPosible {
		t.Fatalf("el tap participó con pan mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("el tap despachó con pan mayor: %q", m2.Mensajes)
	}
	t.Logf("tap-vs-pan: pan mayor se queda el gesto; el tap no participa")
}

// TestTapRearmeYBotonVivoB45 (condición 1 del crítico): un segundo
// tap limpio tras el primero despacha UNA segunda vez (el began
// rearma desde recognized vía gestoPosible) y el botón hijo sigue
// vivo: un tap posterior sobre el botón (ended sin began del
// recognizer) despacha SU IMP (PC capturado), no el del tap.
func TestTapRearmeYBotonVivoB45(t *testing.T) {
	m, esc := crearTapB45(t, 0, true)

	// Primer tap limpio.
	enviarPanB27(t, m, "began", 100, 100)
	enviarPanB27(t, m, "ended", 101, 101)
	if dentro := ejecutarTapYaB45(t, m, "primer tap"); dentro != gestoRecognized {
		t.Fatalf("primer tap: estado en callback=%d, esperado recognized(3)", dentro)
	}
	if len(m.Mensajes) != 1 {
		t.Fatalf("tras el primer tap: marcas=%q, esperado 1", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.tap); got != gestoRecognized {
		t.Fatalf("precondición rearme: estado=%d, esperado recognized(3)", got)
	}

	// Segundo tap limpio: el began rearma a possible y el ended
	// reconoce otra vez.
	enviarPanB27(t, m, "began", 100, 100)
	if !m.panRecogActivo || m.panRecogObj != esc.tap {
		t.Fatal("el segundo began no capturó el tap")
	}
	if m.Registros.R[15] == impTapB45 {
		t.Fatal("el segundo began despachó (debe esperar al ended)")
	}
	if got := estadoPanB42(t, m, esc.tap); got != gestoPosible {
		t.Fatalf("el began no rearmó: estado=%d, esperado possible(0)", got)
	}
	enviarPanB27(t, m, "ended", 102, 103)
	if dentro := ejecutarTapYaB45(t, m, "segundo tap"); dentro != gestoRecognized {
		t.Fatalf("segundo tap: estado en callback=%d, esperado recognized(3)", dentro)
	}
	if len(m.Mensajes) != 2 || m.Mensajes[0] != "TAP" || m.Mensajes[1] != "TAP" {
		t.Fatalf("tras el segundo tap: marcas=%q, esperado [TAP TAP]", m.Mensajes)
	}

	// El botón hijo sigue vivo: un ended posterior sobre el botón
	// (60,40 dentro de su rect), sin began del recognizer,
	// despacha SU IMP.
	enviarPanB27(t, m, "ended", 60, 40)
	if m.Registros.R[15] != impBotonB45 {
		t.Fatalf("tap posterior sobre el botón: PC=0x%X, esperado el IMP del botón 0x%X",
			m.Registros.R[15], impBotonB45)
	}
	cerrarEventoPanB27(m)
	t.Logf("tap-rearme: segundo tap reconoce otra vez y el botón despacha su IMP 0x%X", impBotonB45)
}

// TestDobleBeganRobaSlotB45 (condición 3 del crítico): began A →
// began B sin ended previo (dos vistas solapadas, dos panes): al
// robar el slot, A vuelve a possible (sin estado zombie) y no
// despacha ended tardío; B rastrea normal hasta su ended.
func TestDobleBeganRobaSlotB45(t *testing.T) {
	const impA, impB = 0x7700, 0x7710
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIPanGestureRecognizer"
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6010] = "DelegadoPanA"
	m.HLE.Clases[0x6011] = "DelegadoPanB"
	m.HLE.Metodos["DelegadoPanA"] = map[string]uint32{"alMover:": impA}
	m.HLE.Metodos["DelegadoPanB"] = map[string]uint32{"alMover:": impB}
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
	crearVista := func(x, y, ancho, alto float32) uint32 {
		enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
		obj := m.Registros.R[0]
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(ancho))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(alto))
		enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(x), math.Float32bits(y), scratch)
		m.HLE.Vistas[obj].Padre = winObj
		return obj
	}
	crearPan := func(vistaObj, delegClaseAddr, dirAccion uint32) uint32 {
		enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
		obj := m.Registros.R[0]
		enviarMensajeHLE(t, m, delegClaseAddr, "alloc", 0, 0, 0)
		deleg := m.Registros.R[0]
		escribirCadenaTapB45(m, dirAccion, "alMover:")
		enviarMensajeHLE(t, m, obj, "initWithTarget:action:", deleg, dirAccion, 0)
		enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", obj, 0, 0)
		return obj
	}
	vistaA := crearVista(20, 20, 200, 200)
	vistaB := crearVista(120, 120, 120, 120)
	m.HLE.Vistas[winObj].Subvistas = []uint32{vistaA, vistaB}
	panA := crearPan(vistaA, 0x6010, 0x9300)
	panB := crearPan(vistaB, 0x6011, 0x9380)
	if !(panB > panA) {
		t.Fatalf("precondición orden: panB=0x%X panA=0x%X", panB, panA)
	}

	// Began solo en A (60,60): A rastrea y despacha began.
	enviarPanB27(t, m, "began", 60, 60)
	if m.Registros.R[15] != impA || m.panRecogObj != panA {
		t.Fatalf("began en A: PC=0x%X track=0x%X, esperado IMP A rastreando A",
			m.Registros.R[15], m.panRecogObj)
	}
	if got := estadoPanB42(t, m, panA); got != gestoBegan {
		t.Fatalf("estado de A tras su began = %d, esperado began(1)", got)
	}
	cerrarEventoPanB27(m)

	// Began en B sin ended previo: B roba el slot; A vuelve a
	// possible (sin zombie) y B rastrea normal.
	enviarPanB27(t, m, "began", 150, 150)
	if m.Registros.R[15] != impB || m.panRecogObj != panB {
		t.Fatalf("began en B: PC=0x%X track=0x%X, esperado IMP B rastreando B",
			m.Registros.R[15], m.panRecogObj)
	}
	if got := estadoPanB42(t, m, panA); got != gestoPosible {
		t.Fatalf("al robar el slot A quedó en estado %d (zombie), esperado possible(0)", got)
	}
	if got := estadoPanB42(t, m, panB); got != gestoBegan {
		t.Fatalf("estado de B tras su began = %d, esperado began(1)", got)
	}
	cerrarEventoPanB27(m)

	enviarPanB27(t, m, "moved", 160, 155)
	if m.Registros.R[15] != impB {
		t.Fatalf("moved de B: PC=0x%X, esperado el IMP de B", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 155)
	if m.Registros.R[15] != impB {
		t.Fatalf("ended de B: PC=0x%X, esperado el IMP de B", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, panB); got != gestoPosible {
		t.Fatalf("estado de B tras ended = %d, esperado possible(0)", got)
	}

	// Ended tardío sobre A: ni A ni B despachan (slot libre).
	enviarPanB27(t, m, "ended", 60, 60)
	if m.Registros.R[15] == impA || m.Registros.R[15] == impB {
		t.Fatalf("ended tardío despachó un recognizer: PC=0x%X", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, panA); got != gestoPosible {
		t.Fatalf("estado final de A = %d, esperado possible(0)", got)
	}
	t.Logf("doble-began: B roba el slot, A vuelve a possible sin zombie y B termina normal")
}
