package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMP del rotation en el escenario B60: DelegadoRotacion.alGirar:
const impRotacionB60 = 0x77A0

// Tolerancia declarada de comparación float para la rotation leída
// (atan2 en float64, snapshot float32): 1e-4 radianes.
const toleranciaRotacionB60 = 1e-4

type escenarioRotacionB60 struct {
	ventana uint32
	vista   uint32
	rot     uint32
	pinch   uint32 // 0 si no hay pinch
}

// escribirImpRotacionB60 escribe el IMP real del rotation: lee el
// getter rotation de su recognizer (r2) vía svc #7 y deja marca
// «ROTACION» vía _NSLog. Tras el svc del getter el PC es imp+0x10.
func escribirImpRotacionB60(m *Maquina) {
	const selDir = 0x9A00
	const strDir = 0x9A40
	escribirCadenaTapB45(m, selDir, "rotation")
	escribirCadenaTapB45(m, strDir, "ROTACION")
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := []uint32{0xE1A00002} // mov r0, r2 (recognizer)
	prog = append(prog, movw(1, selDir)...)
	prog = append(prog, 0xEF000007) // svc #7: rotation -> r0
	prog = append(prog, movw(0, strDir)...)
	prog = append(prog, 0xEF000006, 0xE12FFF1E) // svc #6 _NSLog «ROTACION»; bx lr
	for i, palabra := range prog {
		m.Memoria.Escribir32(impRotacionB60+uint32(i*4), palabra)
	}
}

// leerRotacionB60 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter rotation (IMP+0x10), devuelve la rotation
// leída DENTRO del callback y drena el resto del IMP.
func leerRotacionB60(t *testing.T, m *Maquina, fase string) float32 {
	t.Helper()
	if m.Registros.R[15] != impRotacionB60 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del rotation 0x%X", fase, m.Registros.R[15], impRotacionB60)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impRotacionB60+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impRotacionB60+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", fase, m.Registros.R[15])
	}
	rot := math.Float32frombits(m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return rot
}

func rotCercaB60(t *testing.T, got, esperado float32, fase string) {
	t.Helper()
	if math.Abs(float64(got-esperado)) > toleranciaRotacionB60 {
		t.Fatalf("%s: rotation=%v, esperado %v ±%v", fase, got, esperado, toleranciaRotacionB60)
	}
}

func drenarRotacionB60(t *testing.T, m *Maquina, fase string) {
	t.Helper()
	if m.Registros.R[15] != impRotacionB60 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del rotation 0x%X", fase, m.Registros.R[15], impRotacionB60)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
}

// crearRotacionB60 monta vista (20,20,280,280) con un
// UIRotationGestureRecognizer adjunto por despacho real.
func crearRotacionB60(t *testing.T, conImp bool) (*Maquina, escenarioRotacionB60) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6018] = "UIPinchGestureRecognizer"
	m.HLE.Clases[0x6019] = "DelegadoPinch"
	m.HLE.Clases[0x6020] = "UIRotationGestureRecognizer"
	m.HLE.Clases[0x6021] = "DelegadoRotacion"
	m.HLE.Metodos["DelegadoPinch"] = map[string]uint32{"alPellizcar:": impPinchB58}
	if conImp {
		m.HLE.Metodos["DelegadoRotacion"] = map[string]uint32{"alGirar:": impRotacionB60}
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
	m.Memoria.Escribir32(scratch, math.Float32bits(280))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(280))
	enviarMensajeHLE(t, m, vistaObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[vistaObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{vistaObj}
	escribirImpRotacionB60(m)
	return m, escenarioRotacionB60{ventana: winObj, vista: vistaObj}
}

func adjuntarRotacionB60(t *testing.T, m *Maquina, esc *escenarioRotacionB60) {
	t.Helper()
	enviarMensajeHLE(t, m, 0x6020, "alloc", 0, 0, 0)
	esc.rot = m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6021, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9300, "alGirar:")
	enviarMensajeHLE(t, m, esc.rot, "initWithTarget:action:", deleg, 0x9300, 0)
	enviarMensajeHLE(t, m, esc.vista, "addGestureRecognizer:", esc.rot, 0, 0)
}

func adjuntarPinchB60(t *testing.T, m *Maquina, esc *escenarioRotacionB60) {
	t.Helper()
	enviarMensajeHLE(t, m, 0x6018, "alloc", 0, 0, 0)
	esc.pinch = m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6019, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9380, "alPellizcar:")
	enviarMensajeHLE(t, m, esc.pinch, "initWithTarget:action:", deleg, 0x9380, 0)
	enviarMensajeHLE(t, m, esc.vista, "addGestureRecognizer:", esc.pinch, 0, 0)
}

func enviarRotB60(t *testing.T, m *Maquina, indice int, fase string, x, y float32) {
	t.Helper()
	if err := m.EnviarToquePinch(indice, fase, x, y); err != nil {
		t.Fatalf("rotation dedo %d %s (%v,%v): %v", indice, fase, x, y, err)
	}
}

// TestRotacionSecuenciaB60: segundo dedo despacha began una vez
// (rotation=0 en callback); cada moved despacha changed con la
// rotation vigente exacta por comparación float (tolerancia
// declarada 1e-4): par horizontal→vertical = +π/2 (horario en
// pantalla, y hacia abajo) y un giro menor conocido atan2(50,100);
// el ended de un dedo despacha ended una vez y libera ambos (el
// dedo que queda no re-despacha).
func TestRotacionSecuenciaB60(t *testing.T) {
	m, esc := crearRotacionB60(t, true)
	adjuntarRotacionB60(t, m, &esc)
	recog := m.HLE.PanRecogs[esc.rot]
	if recog == nil || !recog.EsRotation || recog.Vista != esc.vista {
		t.Fatalf("recognizer rotation = %+v, esperado EsRotation adjunto a 0x%X", recog, esc.vista)
	}

	enviarRotB60(t, m, 0, "began", 170, 170)
	if !m.panRecogActivo || m.panRecogObj != esc.rot {
		t.Fatal("began del primer dedo no capturó el rotation")
	}
	if m.Registros.R[15] == impRotacionB60 {
		t.Fatal("el rotation despachó con un solo dedo")
	}
	if got := estadoPanB42(t, m, esc.rot); got != gestoPosible {
		t.Fatalf("estado con un dedo = %d, esperado possible(0)", got)
	}

	enviarRotB60(t, m, 1, "began", 270, 170)
	rotCercaB60(t, leerRotacionB60(t, m, "rotation began"), 0, "rotation began")
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "ROTACION" {
		t.Fatalf("marcas tras began=%q, esperado [ROTACION]", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.rot); got != gestoBegan {
		t.Fatalf("estado tras began=%d, esperado began(1)", got)
	}
	t.Logf("rotacion-secuencia: began con rotation=0 leído en callback")

	enviarRotB60(t, m, 1, "moved", 170, 270)
	rotCercaB60(t, leerRotacionB60(t, m, "rotation moved 90"), float32(math.Pi/2), "rotation moved 90°")
	enviarRotB60(t, m, 1, "moved", 270, 220)
	rotCercaB60(t, leerRotacionB60(t, m, "rotation moved menor"), float32(math.Atan2(50, 100)), "rotation moved menor")
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras changed=%q, esperado 3", m.Mensajes)
	}
	t.Logf("rotacion-secuencia: changed +π/2 y atan2(50,100) leídos en callback (±1e-4)")

	enviarRotB60(t, m, 1, "ended", 270, 220)
	drenarRotacionB60(t, m, "rotation ended")
	if len(m.Mensajes) != 4 {
		t.Fatalf("marcas tras ended=%q, esperado 4 (began+2 changed+ended)", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.rot); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el slot sigue activo (ambos dedos debían liberarse)")
	}
	enviarRotB60(t, m, 0, "moved", 160, 170)
	enviarRotB60(t, m, 0, "ended", 160, 170)
	if len(m.Mensajes) != 4 || m.Registros.R[15] == impRotacionB60 {
		t.Fatalf("el dedo restante re-despachó: mensajes=%q PC=0x%X", m.Mensajes, m.Registros.R[15])
	}
}

// TestRotacionUnDedoYDist0B60: un solo dedo nunca despacha;
// distancia inicial cero al apoyar el segundo dedo cancela sin
// dispatch (declarado, espejo del pinch).
func TestRotacionUnDedoYDist0B60(t *testing.T) {
	m, esc := crearRotacionB60(t, true)
	adjuntarRotacionB60(t, m, &esc)
	enviarRotB60(t, m, 0, "began", 170, 170)
	enviarRotB60(t, m, 0, "moved", 220, 170)
	if len(m.Mensajes) != 0 || m.Registros.R[15] == impRotacionB60 {
		t.Fatalf("un solo dedo despachó: mensajes=%q PC=0x%X", m.Mensajes, m.Registros.R[15])
	}
	enviarRotB60(t, m, 0, "ended", 220, 170)
	if got := estadoPanB42(t, m, esc.rot); got != gestoPosible {
		t.Fatalf("estado tras soltar el único dedo=%d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras soltar el único dedo el slot sigue activo")
	}

	m2, esc2 := crearRotacionB60(t, true)
	adjuntarRotacionB60(t, m2, &esc2)
	enviarRotB60(t, m2, 0, "began", 170, 170)
	enviarRotB60(t, m2, 1, "began", 170, 170) // distancia cero
	if len(m2.Mensajes) != 0 || m2.Registros.R[15] == impRotacionB60 || m2.panRecogActivo {
		t.Fatalf("distancia cero: mensajes=%q PC=0x%X activo=%v, esperado cancelado",
			m2.Mensajes, m2.Registros.R[15], m2.panRecogActivo)
	}
	if got := estadoPanB42(t, m2, esc2.rot); got != gestoPosible {
		t.Fatalf("distancia cero: estado=%d, esperado possible(0)", got)
	}
	t.Logf("rotacion-undedo-dist0: un dedo y distancia cero-cancelada sin dispatch")
}

// TestRotacionEndedSueltoYSinImpB60: ended suelto (dedo 1 sin began)
// no despacha; sin IMP el rotation rastrea y fija estados sin crash.
func TestRotacionEndedSueltoYSinImpB60(t *testing.T) {
	m, esc := crearRotacionB60(t, true)
	adjuntarRotacionB60(t, m, &esc)
	enviarRotB60(t, m, 1, "ended", 270, 170)
	if m.Registros.R[15] == impRotacionB60 || len(m.Mensajes) != 0 {
		t.Fatalf("ended suelto despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.rot); got != gestoPosible {
		t.Fatalf("estado tras ended suelto=%d, esperado possible(0)", got)
	}

	m2, esc2 := crearRotacionB60(t, false)
	adjuntarRotacionB60(t, m2, &esc2)
	enviarRotB60(t, m2, 0, "began", 170, 170)
	enviarRotB60(t, m2, 1, "began", 270, 170)
	if got := estadoPanB42(t, m2, esc2.rot); got != gestoBegan {
		t.Fatalf("sin IMP: estado tras segundo dedo=%d, esperado began(1)", got)
	}
	enviarRotB60(t, m2, 1, "moved", 170, 270)
	if got := estadoPanB42(t, m2, esc2.rot); got != gestoChanged {
		t.Fatalf("sin IMP: estado tras moved=%d, esperado changed(2)", got)
	}
	enviarRotB60(t, m2, 1, "ended", 170, 270)
	if got := estadoPanB42(t, m2, esc2.rot); got != gestoPosible {
		t.Fatalf("sin IMP: estado tras ended=%d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 || m2.panRecogActivo {
		t.Fatalf("sin IMP: mensajes=%q activo=%v, esperado sin marca ni tracking",
			m2.Mensajes, m2.panRecogActivo)
	}
	t.Logf("rotacion-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash")
}

// TestRotacionVsPinchB60: rotation y pinch en la misma vista se
// excluyen por objeto mayor (slot único): con rotation mayor el
// par de dedos es del rotation y el pinch no participa; con pinch
// mayor el par es del pinch (PC de su IMP, sin ejecutar su código
// en este fixture) y el rotation nunca participa.
func TestRotacionVsPinchB60(t *testing.T) {
	// Rotation mayor (creado el segundo).
	m, esc := crearRotacionB60(t, true)
	adjuntarPinchB60(t, m, &esc)
	adjuntarRotacionB60(t, m, &esc)
	if !(esc.rot > esc.pinch) {
		t.Fatalf("precondición orden: rot=0x%X pinch=0x%X", esc.rot, esc.pinch)
	}
	enviarRotB60(t, m, 0, "began", 170, 170)
	if m.panRecogObj != esc.rot {
		t.Fatalf("began: track=0x%X, esperado el rotation mayor", m.panRecogObj)
	}
	enviarRotB60(t, m, 1, "began", 270, 170)
	rotCercaB60(t, leerRotacionB60(t, m, "rotation mayor began"), 0, "rotation mayor began")
	enviarRotB60(t, m, 1, "moved", 170, 270)
	rotCercaB60(t, leerRotacionB60(t, m, "rotation mayor moved"), float32(math.Pi/2), "rotation mayor moved")
	enviarRotB60(t, m, 1, "ended", 170, 270)
	drenarRotacionB60(t, m, "rotation mayor ended")
	if got := estadoPanB42(t, m, esc.pinch); got != gestoPosible {
		t.Fatalf("el pinch participó con rotation mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas del rotation mayor=%q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	t.Logf("rotacion-vs-pinch: rotation mayor reconoce el giro; el pinch no participa")

	// Pinch mayor (creado el segundo): el par es del pinch.
	m2, esc2 := crearRotacionB60(t, true)
	adjuntarRotacionB60(t, m2, &esc2)
	adjuntarPinchB60(t, m2, &esc2)
	if !(esc2.pinch > esc2.rot) {
		t.Fatalf("precondición orden: pinch=0x%X rot=0x%X", esc2.pinch, esc2.rot)
	}
	enviarRotB60(t, m2, 0, "began", 170, 170)
	if m2.panRecogObj != esc2.pinch {
		t.Fatalf("began: track=0x%X, esperado el pinch mayor", m2.panRecogObj)
	}
	enviarRotB60(t, m2, 1, "began", 270, 170)
	if m2.Registros.R[15] != impPinchB58 {
		t.Fatalf("began con pinch mayor: PC=0x%X, esperado el IMP del pinch", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	enviarRotB60(t, m2, 1, "moved", 170, 270)
	if m2.Registros.R[15] != impPinchB58 {
		t.Fatalf("moved con pinch mayor: PC=0x%X, esperado el IMP del pinch", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	enviarRotB60(t, m2, 1, "ended", 170, 270)
	if m2.Registros.R[15] != impPinchB58 {
		t.Fatalf("ended con pinch mayor: PC=0x%X, esperado el IMP del pinch", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, esc2.rot); got != gestoPosible {
		t.Fatalf("el rotation participó con pinch mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("el rotation despachó con pinch mayor: %q", m2.Mensajes)
	}
	t.Logf("rotacion-vs-pinch: pinch mayor se queda el par de dedos; el rotation no participa")
}

// TestRotacionDedo0B60 (condición 1 del crítico): con el par apoyado,
// el moved del DEDO 0 despacha changed con la rotation correcta
// leída dentro del IMP, y el ended del dedo 0 despacha ended una
// vez liberando ambos dedos (el dedo 1 que queda no re-despacha).
func TestRotacionDedo0B60(t *testing.T) {
	m, esc := crearRotacionB60(t, true)
	adjuntarRotacionB60(t, m, &esc)
	enviarRotB60(t, m, 0, "began", 170, 170)
	enviarRotB60(t, m, 1, "began", 270, 170)
	rotCercaB60(t, leerRotacionB60(t, m, "dedo0: began par"), 0, "dedo0 began")

	// Moved del dedo 0 de (170,170) a (170,270): vector dedo0→dedo1
	// pasa de (100,0) a (100,-100): rotation = atan2(-100,100) = -π/4.
	enviarRotB60(t, m, 0, "moved", 170, 270)
	rotCercaB60(t, leerRotacionB60(t, m, "dedo0 moved"), float32(-math.Pi/4), "dedo0 moved")
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas tras moved dedo0=%q, esperado 2", m.Mensajes)
	}

	// Ended del dedo 0: ended una vez y libera ambos dedos.
	enviarRotB60(t, m, 0, "ended", 170, 270)
	drenarRotacionB60(t, m, "dedo0 ended")
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras ended dedo0=%q, esperado 3", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.rot); got != gestoPosible {
		t.Fatalf("estado tras ended dedo0=%d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended del dedo 0 el slot sigue activo")
	}
	// El dedo 1 que queda apoyado no re-despacha.
	enviarRotB60(t, m, 1, "moved", 280, 170)
	enviarRotB60(t, m, 1, "ended", 280, 170)
	if len(m.Mensajes) != 3 || m.Registros.R[15] == impRotacionB60 {
		t.Fatalf("el dedo restante re-despachó: mensajes=%q PC=0x%X", m.Mensajes, m.Registros.R[15])
	}
	t.Logf("rotacion-dedo0: moved dedo0 changed -π/4 leído en callback; ended dedo0 libera ambos")
}

// TestRotacionSignoNegativoB60 (condición 2 del crítico): giro
// antihorario en la convención declarada (y hacia abajo ⇒ positivo
// horario) da rotation negativa con el valor exacto del ángulo.
func TestRotacionSignoNegativoB60(t *testing.T) {
	m, esc := crearRotacionB60(t, true)
	adjuntarRotacionB60(t, m, &esc)
	enviarRotB60(t, m, 0, "began", 170, 170)
	enviarRotB60(t, m, 1, "began", 270, 170)
	rotCercaB60(t, leerRotacionB60(t, m, "signo began"), 0, "signo began")

	// Dedo 1 arriba del dedo 0: vector (0,-100), ángulo -π/2.
	enviarRotB60(t, m, 1, "moved", 170, 70)
	rotCercaB60(t, leerRotacionB60(t, m, "signo -90"), float32(-math.Pi/2), "signo -90°")
	// Dedo 1 a (-70,-70) del dedo 0: ángulo -3π/4.
	enviarRotB60(t, m, 1, "moved", 100, 100)
	rotCercaB60(t, leerRotacionB60(t, m, "signo -135"), float32(math.Atan2(-70, -70)), "signo -135°")
	enviarRotB60(t, m, 1, "ended", 100, 100)
	drenarRotacionB60(t, m, "signo ended")
	if got := estadoPanB42(t, m, esc.rot); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got)
	}
	t.Logf("rotacion-signo: antihorario -π/2 y -3π/4 leídos negativos en callback (±1e-4)")
}

// TestRotacionWrapB60 (condición 3 del crítico): par inicial a
// ≈170° y giro horario cruzando el eje ⇒ rotation ≈ +20°
// normalizada a (−π,π], NO ≈ −340° sin normalizar.
func TestRotacionWrapB60(t *testing.T) {
	m, esc := crearRotacionB60(t, true)
	adjuntarRotacionB60(t, m, &esc)
	// Dedo 1 inicial en (72,187): vector (-98,+17) desde (170,170).
	enviarRotB60(t, m, 0, "began", 170, 170)
	enviarRotB60(t, m, 1, "began", 72, 187)
	rotCercaB60(t, leerRotacionB60(t, m, "wrap began"), 0, "wrap began")
	// Dedo 1 a (72,153): vector (-98,-17): el delta horario cruza
	// el eje en ≈+20° (no ≈-340°).
	enviarRotB60(t, m, 1, "moved", 72, 153)
	got := leerRotacionB60(t, m, "wrap moved")
	esperado := float32(math.Atan2(-17, -98) - math.Atan2(17, -98) + 2*math.Pi)
	rotCercaB60(t, got, esperado, "wrap +20°")
	if !(got > 0.3 && got < 0.4) {
		t.Fatalf("wrap: rotation=%v, esperado ≈+0,34 rad (+20°) y no ≈-5,94 (-340°)", got)
	}
	enviarRotB60(t, m, 1, "ended", 72, 153)
	drenarRotacionB60(t, m, "wrap ended")
	if got2 := estadoPanB42(t, m, esc.rot); got2 != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got2)
	}
	t.Logf("rotacion-wrap: cruzando el eje lee %.4f rad (+20°) y no -340°", got)
}
