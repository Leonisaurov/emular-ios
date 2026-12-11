package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMP del pinch en el escenario B58: DelegadoPinch.alPellizcar:
const impPinchB58 = 0x7790

type escenarioPinchB58 struct {
	ventana uint32
	vista   uint32
	pinch   uint32
	pan     uint32 // 0 si no hay pan
}

// escribirImpPinchB58 escribe el IMP real del pinch: lee el getter
// scale de su recognizer (r2) vía svc #7 y deja marca «PINCH» vía
// _NSLog. Tras el svc del getter el PC es imp+0x10.
func escribirImpPinchB58(m *Maquina, pinchObj uint32) {
	const selDir = 0x9A00
	const strDir = 0x9A40
	escribirCadenaTapB45(m, selDir, "scale")
	escribirCadenaTapB45(m, strDir, "PINCH")
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := []uint32{0xE1A00002} // mov r0, r2 (recognizer)
	prog = append(prog, movw(1, selDir)...)
	prog = append(prog, 0xEF000007) // svc #7: scale -> r0
	prog = append(prog, movw(0, strDir)...)
	prog = append(prog, 0xEF000006, 0xE12FFF1E) // svc #6 _NSLog «PINCH»; bx lr
	_ = pinchObj                                // el recognizer llega en r2: sin hardcodear
	for i, palabra := range prog {
		m.Memoria.Escribir32(impPinchB58+uint32(i*4), palabra)
	}
}

// leerEscalaB58 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter scale (IMP+0x10), devuelve el scale leído
// DENTRO del callback y drena el resto del IMP.
func leerEscalaB58(t *testing.T, m *Maquina, fase string) float32 {
	t.Helper()
	if m.Registros.R[15] != impPinchB58 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del pinch 0x%X", fase, m.Registros.R[15], impPinchB58)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impPinchB58+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impPinchB58+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", fase, m.Registros.R[15])
	}
	escala := math.Float32frombits(m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return escala
}

func drenarPinchB58(t *testing.T, m *Maquina, fase string) {
	t.Helper()
	if m.Registros.R[15] != impPinchB58 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del pinch 0x%X", fase, m.Registros.R[15], impPinchB58)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
}

// crearPinchB58 monta vista (20,20,200,200) con un
// UIPinchGestureRecognizer adjunto por despacho real. Si conImp,
// DelegadoPinch registra el IMP real de alPellizcar:.
func crearPinchB58(t *testing.T, conImp bool) (*Maquina, escenarioPinchB58) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6018] = "UIPinchGestureRecognizer"
	m.HLE.Clases[0x6019] = "DelegadoPinch"
	if conImp {
		m.HLE.Metodos["DelegadoPinch"] = map[string]uint32{"alPellizcar:": impPinchB58}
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

	enviarMensajeHLE(t, m, 0x6018, "alloc", 0, 0, 0)
	pinchObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6019, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9300, "alPellizcar:")
	enviarMensajeHLE(t, m, pinchObj, "initWithTarget:action:", deleg, 0x9300, 0)
	enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", pinchObj, 0, 0)
	escribirImpPinchB58(m, pinchObj)
	return m, escenarioPinchB58{ventana: winObj, vista: vistaObj, pinch: pinchObj}
}

func enviarPinchB58(t *testing.T, m *Maquina, indice int, fase string, x, y float32) {
	t.Helper()
	if err := m.EnviarToquePinch(indice, fase, x, y); err != nil {
		t.Fatalf("pinch dedo %d %s (%v,%v): %v", indice, fase, x, y, err)
	}
}

// TestPinchSecuenciaB58: began del segundo dedo despacha began una
// vez (scale=1 leído en callback); cada moved de cualquier dedo
// despacha changed con el scale vigente exacto (100->150 = 1,5;
// separación 160 = 1,6 moviendo el dedo 0); el ended de un dedo
// despacha ended una vez y libera ambos (el dedo que queda no
// re-despacha hasta un nuevo par completo).
func TestPinchSecuenciaB58(t *testing.T) {
	m, esc := crearPinchB58(t, true)
	recog := m.HLE.PanRecogs[esc.pinch]
	if recog == nil || !recog.EsPinch || recog.Vista != esc.vista {
		t.Fatalf("recognizer pinch = %+v, esperado EsPinch adjunto a 0x%X", recog, esc.vista)
	}

	enviarPinchB58(t, m, 0, "began", 100, 100)
	if !m.panRecogActivo || m.panRecogObj != esc.pinch {
		t.Fatal("began del primer dedo no capturó el pinch")
	}
	if m.Registros.R[15] == impPinchB58 {
		t.Fatal("el pinch despachó con un solo dedo")
	}
	if got := estadoPanB42(t, m, esc.pinch); got != gestoPosible {
		t.Fatalf("estado con un dedo = %d, esperado possible(0)", got)
	}

	enviarPinchB58(t, m, 1, "began", 200, 100)
	if got := leerEscalaB58(t, m, "pinch began"); got != 1 {
		t.Fatalf("scale en began = %v, esperado 1", got)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "PINCH" {
		t.Fatalf("marcas tras began=%q, esperado [PINCH]", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.pinch); got != gestoBegan {
		t.Fatalf("estado tras began=%d, esperado began(1)", got)
	}

	enviarPinchB58(t, m, 1, "moved", 250, 100)
	if got := leerEscalaB58(t, m, "pinch moved dedo1"); got != 1.5 {
		t.Fatalf("scale tras moved dedo1 = %v, esperado 1,5 (150/100)", got)
	}
	enviarPinchB58(t, m, 0, "moved", 90, 100)
	if got := leerEscalaB58(t, m, "pinch moved dedo0"); got != 1.6 {
		t.Fatalf("scale tras moved dedo0 = %v, esperado 1,6 (160/100)", got)
	}
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras changed=%q, esperado 3", m.Mensajes)
	}

	enviarPinchB58(t, m, 1, "ended", 250, 100)
	drenarPinchB58(t, m, "pinch ended")
	if len(m.Mensajes) != 4 {
		t.Fatalf("marcas tras ended=%q, esperado 4 (began+2 changed+ended)", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.pinch); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el slot sigue activo")
	}

	// El dedo 0 queda apoyado: no re-despacha hasta un par completo.
	enviarPinchB58(t, m, 0, "moved", 80, 100)
	enviarPinchB58(t, m, 0, "ended", 80, 100)
	if len(m.Mensajes) != 4 || m.Registros.R[15] == impPinchB58 {
		t.Fatalf("el dedo restante re-despachó: mensajes=%q PC=0x%X", m.Mensajes, m.Registros.R[15])
	}
	t.Logf("pinch-secuencia: began scale=1, changed 1,5 y 1,6 en callback, ended libera ambos dedos")
}

// TestPinchUnSoloDedoB58: un solo dedo nunca despacha; el segundo
// dedo fuera de la vista adjunta se ignora; distancia inicial cero
// al apoyar el segundo dedo cancela sin dispatch (declarado).
func TestPinchUnSoloDedoB58(t *testing.T) {
	m, esc := crearPinchB58(t, true)
	enviarPinchB58(t, m, 0, "began", 100, 100)
	enviarPinchB58(t, m, 0, "moved", 150, 100)
	if len(m.Mensajes) != 0 || m.Registros.R[15] == impPinchB58 {
		t.Fatalf("un solo dedo despachó: mensajes=%q PC=0x%X", m.Mensajes, m.Registros.R[15])
	}
	enviarPinchB58(t, m, 0, "ended", 150, 100)
	if got := estadoPanB42(t, m, esc.pinch); got != gestoPosible {
		t.Fatalf("estado tras soltar el único dedo=%d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras soltar el único dedo el slot sigue activo")
	}

	// Segundo dedo fuera de la vista adjunta: ignorado.
	m2, esc2 := crearPinchB58(t, true)
	enviarPinchB58(t, m2, 0, "began", 100, 100)
	enviarPinchB58(t, m2, 1, "began", 300, 300)
	enviarPinchB58(t, m2, 0, "moved", 120, 100)
	if len(m2.Mensajes) != 0 || m2.Registros.R[15] == impPinchB58 {
		t.Fatalf("segundo dedo fuera despachó: mensajes=%q PC=0x%X", m2.Mensajes, m2.Registros.R[15])
	}
	enviarPinchB58(t, m2, 0, "ended", 120, 100)
	if got := estadoPanB42(t, m2, esc2.pinch); got != gestoPosible {
		t.Fatalf("estado tras dedo fuera=%d, esperado possible(0)", got)
	}

	// Distancia inicial cero: cancelación declarada sin dispatch.
	m3, esc3 := crearPinchB58(t, true)
	enviarPinchB58(t, m3, 0, "began", 100, 100)
	enviarPinchB58(t, m3, 1, "began", 100, 100)
	if len(m3.Mensajes) != 0 || m3.Registros.R[15] == impPinchB58 || m3.panRecogActivo {
		t.Fatalf("distancia cero: mensajes=%q PC=0x%X activo=%v, esperado cancelado",
			m3.Mensajes, m3.Registros.R[15], m3.panRecogActivo)
	}
	if got := estadoPanB42(t, m3, esc3.pinch); got != gestoPosible {
		t.Fatalf("distancia cero: estado=%d, esperado possible(0)", got)
	}
	t.Logf("pinch-undedo: un dedo, dedo fuera y distancia cero-cancelada sin dispatch")
}

// TestPinchEndedSueltoYSinImpB58: ended suelto (dedo 1 sin began)
// no despacha; sin IMP el pinch rastrea y fija estados sin crash.
func TestPinchEndedSueltoYSinImpB58(t *testing.T) {
	m, esc := crearPinchB58(t, true)
	enviarPinchB58(t, m, 1, "ended", 200, 100)
	if m.Registros.R[15] == impPinchB58 || len(m.Mensajes) != 0 {
		t.Fatalf("ended suelto despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.pinch); got != gestoPosible {
		t.Fatalf("estado tras ended suelto=%d, esperado possible(0)", got)
	}

	m2, esc2 := crearPinchB58(t, false)
	enviarPinchB58(t, m2, 0, "began", 100, 100)
	enviarPinchB58(t, m2, 1, "began", 200, 100)
	if got := estadoPanB42(t, m2, esc2.pinch); got != gestoBegan {
		t.Fatalf("sin IMP: estado tras segundo dedo=%d, esperado began(1)", got)
	}
	enviarPinchB58(t, m2, 1, "moved", 250, 100)
	if got := estadoPanB42(t, m2, esc2.pinch); got != gestoChanged {
		t.Fatalf("sin IMP: estado tras moved=%d, esperado changed(2)", got)
	}
	enviarPinchB58(t, m2, 1, "ended", 250, 100)
	if got := estadoPanB42(t, m2, esc2.pinch); got != gestoPosible {
		t.Fatalf("sin IMP: estado tras ended=%d, esperado possible(0) (ended dedo1)", got)
	}
	if len(m2.Mensajes) != 0 || m2.panRecogActivo {
		t.Fatalf("sin IMP: mensajes=%q activo=%v, esperado sin marca ni tracking",
			m2.Mensajes, m2.panRecogActivo)
	}
	t.Logf("pinch-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash")
}

// crearPinchVsPanB58 monta pinch + pan en la misma vista por orden
// de creación según panMayor. Los IMP del pan no se ejecutan (solo PC).
func crearPinchVsPanB58(t *testing.T, panMayor bool) (*Maquina, escenarioPinchB58) {
	t.Helper()
	m, esc := crearPinchB58(t, true)
	// El pan se crea DESPUÉS del pinch del builder (objeto mayor).
	m.HLE.Clases[0x6000] = "UIPanGestureRecognizer"
	m.HLE.Clases[0x6016] = "DelegadoPan"
	m.HLE.Metodos["DelegadoPan"] = map[string]uint32{"alMover:": impPanB45}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	panObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6016, "alloc", 0, 0, 0)
	delegPan := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9400, "alMover:")
	enviarMensajeHLE(t, m, panObj, "initWithTarget:action:", delegPan, 0x9400, 0)
	enviarMensajeHLE(t, m, esc.vista, "addGestureRecognizer:", panObj, 0, 0)
	esc.pan = panObj
	if panMayor && !(esc.pan > esc.pinch) {
		t.Fatalf("precondición orden: pan=0x%X pinch=0x%X", esc.pan, esc.pinch)
	}
	return m, esc
}

// TestPinchVsPanPinchMayorB58: pinch de objeto mayor que el pan
// (slot único: el pinch rastrea el par de dedos, el pan no participa).
func TestPinchVsPanPinchMayorB58(t *testing.T) {
	m, esc := crearPinchB58(t, true)
	// Pan creado ANTES que el pinch no es posible con este builder
	// (el pinch ya existe); se crea el pan ahora y su objeto será
	// menor solo si el pinch se re-crea después: se sustituye el
	// pinch por uno nuevo de objeto mayor.
	m.HLE.Clases[0x6000] = "UIPanGestureRecognizer"
	m.HLE.Clases[0x6016] = "DelegadoPan"
	m.HLE.Metodos["DelegadoPan"] = map[string]uint32{"alMover:": impPanB45}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	panObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6016, "alloc", 0, 0, 0)
	delegPan := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9400, "alMover:")
	enviarMensajeHLE(t, m, panObj, "initWithTarget:action:", delegPan, 0x9400, 0)
	enviarMensajeHLE(t, m, esc.vista, "addGestureRecognizer:", panObj, 0, 0)
	enviarMensajeHLE(t, m, 0x6018, "alloc", 0, 0, 0)
	pinchMayor := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6019, "alloc", 0, 0, 0)
	delegPinch := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9480, "alPellizcar:")
	enviarMensajeHLE(t, m, pinchMayor, "initWithTarget:action:", delegPinch, 0x9480, 0)
	enviarMensajeHLE(t, m, esc.vista, "addGestureRecognizer:", pinchMayor, 0, 0)
	escribirImpPinchB58(m, pinchMayor)
	if !(pinchMayor > panObj) {
		t.Fatalf("precondición orden: pinch=0x%X pan=0x%X", pinchMayor, panObj)
	}

	enviarPinchB58(t, m, 0, "began", 100, 100)
	if m.panRecogObj != pinchMayor {
		t.Fatalf("began: track=0x%X, esperado el pinch mayor", m.panRecogObj)
	}
	enviarPinchB58(t, m, 1, "began", 200, 100)
	if got := leerEscalaB58(t, m, "pinch mayor began"); got != 1 {
		t.Fatalf("pinch mayor: scale=%v, esperado 1", got)
	}
	enviarPinchB58(t, m, 1, "ended", 200, 100)
	drenarPinchB58(t, m, "pinch mayor ended")
	if got := estadoPanB42(t, m, panObj); got != gestoPosible {
		t.Fatalf("el pan participó con pinch mayor: estado=%d", got)
	}
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas del pinch mayor=%q, esperado 2 (began+ended)", m.Mensajes)
	}
	t.Logf("pinch-vs-pan: pinch mayor reconoce el par de dedos; el pan no participa")
}

// TestPinchVsPanPanMayorB58: pan de objeto mayor; la ruta normal de
// un toque es del pan y el pinch nunca participa.
func TestPinchVsPanPanMayorB58(t *testing.T) {
	m, esc := crearPinchVsPanB58(t, true)
	if !(esc.pan > esc.pinch) {
		t.Fatalf("precondición orden: pan=0x%X pinch=0x%X", esc.pan, esc.pinch)
	}
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("began con pan mayor: PC=0x%X, esperado el IMP del pan", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 130, 120)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("moved con pan mayor: PC=0x%X, esperado el IMP del pan", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 130, 120)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("ended con pan mayor: PC=0x%X, esperado el IMP del pan", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, esc.pinch); got != gestoPosible {
		t.Fatalf("el pinch participó con pan mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("el pinch despachó con pan mayor: %q", m.Mensajes)
	}
	t.Logf("pinch-vs-pan: pan mayor se queda el gesto de un dedo; el pinch no participa")
}
