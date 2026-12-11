package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMP del long-press en el escenario B47: DelegadoLP.alPresionar:
const impLPB47 = 0x7740

// escenarioLongPressB47: vista objetivo (20,20,200,200) con un
// UILongPressGestureRecognizer adjunto por despacho real y,
// opcionalmente, un UITapGestureRecognizer en la misma vista.
type escenarioLongPressB47 struct {
	ventana uint32
	vista   uint32
	lp      uint32
	tap     uint32 // 0 si no hay tap
}

// crearLongPressB47 monta el escenario. tapOrden: 0 = sin tap;
// 1 = tap creado antes (long-press = objeto mayor); 2 = tap creado
// después (tap = objeto mayor). conImp registra el IMP real de
// alPresionar: en DelegadoLP (si false, el long-press rastrea sin IMP).
func crearLongPressB47(t *testing.T, tapOrden int, conImp bool) (*Maquina, escenarioLongPressB47) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6008] = "UITapGestureRecognizer"
	m.HLE.Clases[0x6009] = "DelegadoTap"
	m.HLE.Clases[0x6012] = "UILongPressGestureRecognizer"
	m.HLE.Clases[0x6013] = "DelegadoLP"
	m.HLE.Metodos["DelegadoTap"] = map[string]uint32{"alTocar:": impTapB45}
	if conImp {
		m.HLE.Metodos["DelegadoLP"] = map[string]uint32{"alPresionar:": impLPB47}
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

	esc := escenarioLongPressB47{ventana: winObj, vista: vistaObj}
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
	crearLP := func() uint32 {
		enviarMensajeHLE(t, m, 0x6012, "alloc", 0, 0, 0)
		obj := m.Registros.R[0]
		enviarMensajeHLE(t, m, 0x6013, "alloc", 0, 0, 0)
		deleg := m.Registros.R[0]
		escribirCadenaTapB45(m, 0x9380, "alPresionar:")
		enviarMensajeHLE(t, m, obj, "initWithTarget:action:", deleg, 0x9380, 0)
		enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", obj, 0, 0)
		return obj
	}
	switch tapOrden {
	case 1:
		esc.tap = crearTap()
		esc.lp = crearLP()
	case 2:
		esc.lp = crearLP()
		esc.tap = crearTap()
	default:
		esc.lp = crearLP()
	}

	// IMP ARM real de alPresionar: (0x7740): guarda el recognizer
	// (r2), llama al getter state (svc #7) y deja marca «LP» vía
	// _NSLog (svc #6) antes de retornar. Tras el svc del getter el
	// PC es imp+0x18 (mov + 2×movw + svc = 6 insn).
	const selDir = 0x9A00
	const strDir = 0x9A40
	escribirCadenaTapB45(m, selDir, "state")
	escribirCadenaTapB45(m, strDir, "LP")
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := []uint32{0xE1A04002} // mov r4, r2
	prog = append(prog, movw(0, esc.lp)...)
	prog = append(prog, movw(1, selDir)...)
	prog = append(prog, 0xEF000007) // svc #7: state -> r0
	prog = append(prog, movw(0, strDir)...)
	prog = append(prog, 0xEF000006, 0xE12FFF1E) // svc #6 _NSLog; bx lr
	for i, palabra := range prog {
		m.Memoria.Escribir32(impLPB47+uint32(i*4), palabra)
	}
	return m, esc
}

// avanzarPasosB47 adelanta el reloj de pasos del modelo sin ejecutar
// código salvaje: escribe un bucle `b .` inocuo en 0x9F00 y ejecuta
// N pasos directos (Paso suma 1 a Maquina.Pasos por instrucción),
// fijando el PC en el bucle y reactivando la máquina en cada
// iteración (un Paso puede restaurar el contexto de una llamada
// HLE previa y la máquina puede quedar terminada tras drenar IMPs;
// esto es solo el reloj del arnés, sin efecto sobre el modelo).
func avanzarPasosB47(m *Maquina, n int) {
	const bucle = 0x9F00
	m.Memoria.Escribir32(bucle, 0xEAFFFFFE) // b .
	for i := 0; i < n; i++ {
		m.terminada = false
		m.Registros.R[15] = bucle
		_ = m.Paso()
	}
}

// ejecutarLPB47 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter state (IMP+0x18), devuelve el estado leído
// DENTRO del callback y drena el resto del IMP (marca «LP» +
// retorno al fin de evento).
func ejecutarLPB47(t *testing.T, m *Maquina, fase string) int {
	t.Helper()
	if m.Registros.R[15] != impLPB47 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del long-press 0x%X", fase, m.Registros.R[15], impLPB47)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impLPB47+0x18; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impLPB47+0x18 {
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

// drenarLPB47 ejecuta el IMP del long-press hasta su retorno sin
// leer estado (para el dispatch ended, cuyo estado ya volvió a
// possible antes de ejecutar el IMP, como en B42).
func drenarLPB47(t *testing.T, m *Maquina, fase string) {
	t.Helper()
	if m.Registros.R[15] != impLPB47 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del long-press 0x%X", fase, m.Registros.R[15], impLPB47)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
}

// TestLongPressSecuenciaB47: con la duración mínima cumplida
// (100 pasos declarados; el arnés avanza 120), el reconocimiento
// despacha began UNA vez con estado=began leído dentro del
// callback, los moved posteriores despachan changed y el ended
// despacha ended y vuelve a possible. Caso colapsado (declarado):
// si el primer evento tras cumplirse la duración es el ended, se
// despacha began una vez y el estado queda began (legible en el
// callback) hasta el siguiente began.
func TestLongPressSecuenciaB47(t *testing.T) {
	m, esc := crearLongPressB47(t, 0, true)
	recog := m.HLE.PanRecogs[esc.lp]
	if recog == nil || !recog.EsLongPress || recog.Vista != esc.vista {
		t.Fatalf("recognizer long-press = %+v, esperado EsLongPress adjunto a 0x%X", recog, esc.vista)
	}

	enviarPanB27(t, m, "began", 100, 100)
	if !m.panRecogActivo || m.panRecogObj != esc.lp {
		t.Fatal("began no capturó el long-press")
	}
	if m.Registros.R[15] == impLPB47 {
		t.Fatal("el long-press despachó ya en began (debe esperar a la duración)")
	}
	if got := estadoPanB42(t, m, esc.lp); got != gestoPosible {
		t.Fatalf("estado durante el tracking = %d, esperado possible(0)", got)
	}

	avanzarPasosB47(m, 120)
	enviarPanB27(t, m, "moved", 103, 104)
	if dentro := ejecutarLPB47(t, m, "reconocimiento"); dentro != gestoBegan {
		t.Fatalf("estado leído dentro del callback de reconocimiento = %d, esperado began(1)", dentro)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "LP" {
		t.Fatalf("marcas tras reconocer = %q, esperado [LP]", m.Mensajes)
	}
	if !m.panRecogActivo {
		t.Fatal("tras reconocer el tracking no sigue activo")
	}

	enviarPanB27(t, m, "moved", 180, 180) // ya reconocido: changed aunque se aleje
	if dentro := ejecutarLPB47(t, m, "changed"); dentro != gestoChanged {
		t.Fatalf("estado en el callback de changed = %d, esperado changed(2)", dentro)
	}
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas tras changed = %q, esperado 2", m.Mensajes)
	}

	enviarPanB27(t, m, "ended", 180, 180)
	drenarLPB47(t, m, "ended")
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras ended = %q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.lp); got != gestoPosible {
		t.Fatalf("estado tras ended = %d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el tracking sigue activo")
	}
	t.Logf("longpress-secuencia: began(1)->changed(2)->ended->possible con duración 120>=100")

	// Colapsado: began → avanzar → ended sin moved intermedio.
	enviarPanB27(t, m, "began", 100, 100)
	if got := estadoPanB42(t, m, esc.lp); got != gestoPosible {
		t.Fatalf("el segundo began no rearmó: estado=%d, esperado possible(0)", got)
	}
	avanzarPasosB47(m, 120)
	enviarPanB27(t, m, "ended", 101, 101)
	if dentro := ejecutarLPB47(t, m, "colapsado"); dentro != gestoBegan {
		t.Fatalf("colapsado: estado en callback=%d, esperado began(1)", dentro)
	}
	if len(m.Mensajes) != 4 {
		t.Fatalf("marcas tras colapsar = %q, esperado 4", m.Mensajes)
	}
	if m.panRecogActivo {
		t.Fatal("tras el colapsado el tracking sigue activo")
	}
	if got := estadoPanB42(t, m, esc.lp); got != gestoBegan {
		t.Fatalf("tras colapsar estado=%d, esperado began(1) hasta el siguiente began", got)
	}
	t.Logf("longpress-colapsado: ended tras duración despacha began una vez y termina")
}

// TestLongPressSoltadoProntoB47: soltar antes de la duración mínima
// (40 < 100 pasos) no despacha nada — ni al mover dentro de la
// tolerancia ni al soltar.
func TestLongPressSoltadoProntoB47(t *testing.T) {
	m, esc := crearLongPressB47(t, 0, true)
	enviarPanB27(t, m, "began", 100, 100)
	avanzarPasosB47(m, 40)
	enviarPanB27(t, m, "moved", 102, 101)
	if m.Registros.R[15] == impLPB47 || !m.panRecogActivo || len(m.Mensajes) != 0 {
		t.Fatalf("moved pronto despachó o cortó el tracking: PC=0x%X activo=%v mensajes=%q",
			m.Registros.R[15], m.panRecogActivo, m.Mensajes)
	}
	enviarPanB27(t, m, "ended", 102, 101)
	if m.Registros.R[15] == impLPB47 || len(m.Mensajes) != 0 {
		t.Fatalf("soltado pronto despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.lp); got != gestoPosible {
		t.Fatalf("estado tras soltar pronto = %d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras soltar pronto el tracking sigue activo")
	}

	m2, _ := crearLongPressB47(t, 0, true)
	enviarPanB27(t, m2, "began", 100, 100)
	avanzarPasosB47(m2, 40)
	enviarPanB27(t, m2, "ended", 100, 100)
	if m2.Registros.R[15] == impLPB47 || len(m2.Mensajes) != 0 {
		t.Fatalf("ended pronto directo despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	t.Logf("longpress-pronto: 40<100 pasos suelta sin dispatch (con y sin moved)")
}

// TestLongPressToleranciaB47: moverse más allá de la tolerancia
// (10 pt declarados) antes de reconocer cancela sin dispatch y
// termina el tracking — también con la duración ya cumplida y en
// un ended directo sobre la tolerancia.
func TestLongPressToleranciaB47(t *testing.T) {
	m, esc := crearLongPressB47(t, 0, true)
	enviarPanB27(t, m, "began", 100, 100)
	avanzarPasosB47(m, 120)
	enviarPanB27(t, m, "moved", 125, 100) // dx=25 > 10
	if m.Registros.R[15] == impLPB47 || len(m.Mensajes) != 0 {
		t.Fatalf("moved sobre tolerancia despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if m.panRecogActivo {
		t.Fatal("el tracking sigue activo tras cancelar por tolerancia")
	}
	if got := estadoPanB42(t, m, esc.lp); got != gestoPosible {
		t.Fatalf("estado tras cancelar = %d, esperado possible(0)", got)
	}
	enviarPanB27(t, m, "ended", 125, 100)
	if m.Registros.R[15] == impLPB47 || len(m.Mensajes) != 0 {
		t.Fatalf("ended tras cancelar despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	cerrarEventoPanB27(m)

	// Ended directo sobre la tolerancia (duración cumplida).
	m2, esc2 := crearLongPressB47(t, 0, true)
	enviarPanB27(t, m2, "began", 100, 100)
	avanzarPasosB47(m2, 120)
	enviarPanB27(t, m2, "ended", 100, 140) // dy=40 > 10
	if m2.Registros.R[15] == impLPB47 || len(m2.Mensajes) != 0 {
		t.Fatalf("ended sobre tolerancia despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	if got := estadoPanB42(t, m2, esc2.lp); got != gestoPosible {
		t.Fatalf("estado tras ended sobre tolerancia = %d, esperado possible(0)", got)
	}

	// Movimiento sobre tolerancia antes de la duración también cancela.
	m3, _ := crearLongPressB47(t, 0, true)
	enviarPanB27(t, m3, "began", 100, 100)
	enviarPanB27(t, m3, "moved", 112, 100) // dx=12 > 10, sin avanzar pasos
	if m3.Registros.R[15] == impLPB47 || m3.panRecogActivo || len(m3.Mensajes) != 0 {
		t.Fatalf("moved sobre tolerancia temprano: PC=0x%X activo=%v mensajes=%q",
			m3.Registros.R[15], m3.panRecogActivo, m3.Mensajes)
	}
	t.Logf("longpress-tolerancia: +25/+40/+12 sobre 10 pt cancelan sin dispatch")
}

// TestLongPressEndedSueltoYSinImpB47: ended sin began no despacha;
// sin IMP el long-press rastrea y fija estados sin crash.
func TestLongPressEndedSueltoYSinImpB47(t *testing.T) {
	m, esc := crearLongPressB47(t, 0, true)
	enviarPanB27(t, m, "ended", 100, 100)
	if m.Registros.R[15] == impLPB47 || len(m.Mensajes) != 0 {
		t.Fatalf("ended suelto despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.lp); got != gestoPosible {
		t.Fatalf("estado tras ended suelto = %d, esperado possible(0)", got)
	}
	cerrarEventoPanB27(m)

	m2, esc2 := crearLongPressB47(t, 0, false)
	if m2.HLE.PanRecogs[esc2.lp] == nil || !m2.HLE.PanRecogs[esc2.lp].EsLongPress {
		t.Fatalf("long-press sin IMP mal creado: %+v", m2.HLE.PanRecogs[esc2.lp])
	}
	enviarPanB27(t, m2, "began", 100, 100)
	avanzarPasosB47(m2, 120)
	enviarPanB27(t, m2, "moved", 101, 101)
	if got := estadoPanB42(t, m2, esc2.lp); got != gestoBegan {
		t.Fatalf("sin IMP: estado tras reconocer = %d, esperado began(1)", got)
	}
	enviarPanB27(t, m2, "moved", 102, 102)
	if got := estadoPanB42(t, m2, esc2.lp); got != gestoChanged {
		t.Fatalf("sin IMP: estado tras moved = %d, esperado changed(2)", got)
	}
	enviarPanB27(t, m2, "ended", 102, 102)
	if got := estadoPanB42(t, m2, esc2.lp); got != gestoPosible {
		t.Fatalf("sin IMP: estado tras ended = %d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 || m2.panRecogActivo {
		t.Fatalf("sin IMP: mensajes=%q activo=%v, esperado sin marca ni tracking",
			m2.Mensajes, m2.panRecogActivo)
	}
	t.Logf("longpress-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash")
}

// TestLongPressVsTapB47: long-press y tap en la misma vista se
// excluyen por objeto mayor (slot único B42/B45): con long-press
// mayor, el tap limpio es del long-press (reconoce por duración,
// sin tap); con tap mayor, el tap limpio es del tap y el
// long-press nunca participa.
func TestLongPressVsTapB47(t *testing.T) {
	// --- Long-press mayor (creado el segundo).
	m, esc := crearLongPressB47(t, 1, true)
	if !(esc.lp > esc.tap) {
		t.Fatalf("precondición orden: lp=0x%X tap=0x%X", esc.lp, esc.tap)
	}
	enviarPanB27(t, m, "began", 100, 100)
	if !m.panRecogActivo || m.panRecogObj != esc.lp {
		t.Fatalf("began: track=0x%X, esperado el long-press mayor", m.panRecogObj)
	}
	avanzarPasosB47(m, 120)
	enviarPanB27(t, m, "moved", 101, 101)
	if dentro := ejecutarLPB47(t, m, "reconocimiento con tap presente"); dentro != gestoBegan {
		t.Fatalf("estado en callback = %d, esperado began(1)", dentro)
	}
	enviarPanB27(t, m, "ended", 101, 101)
	drenarLPB47(t, m, "ended con tap presente")
	if got := estadoPanB42(t, m, esc.tap); got != gestoPosible {
		t.Fatalf("el tap participó con long-press mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas del long-press = %q, esperado 2 (began+ended)", m.Mensajes)
	}
	t.Logf("lp-vs-tap: long-press mayor reconoce por duración; el tap no participa")

	// --- Tap mayor (creado el segundo): el tap limpio es del tap.
	m2, esc2 := crearLongPressB47(t, 2, true)
	if !(esc2.tap > esc2.lp) {
		t.Fatalf("precondición orden: tap=0x%X lp=0x%X", esc2.tap, esc2.lp)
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
	if got := estadoPanB42(t, m2, esc2.lp); got != gestoPosible {
		t.Fatalf("el long-press participó con tap mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("el long-press despachó con tap mayor: %q", m2.Mensajes)
	}
	t.Logf("lp-vs-tap: tap mayor se queda el tap limpio; el long-press no participa")
}
