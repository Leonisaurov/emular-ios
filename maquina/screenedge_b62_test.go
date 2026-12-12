package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMP del edge-pan en el escenario B62: DelegadoEdge.alBorde:
const impEdgeB62 = 0x77C0

type escenarioEdgeB62 struct {
	ventana uint32
	vista   uint32
	edge    uint32
	pan     uint32 // 0 si no hay pan
}

// escribirImpEdgeB62 escribe el IMP real del edge-pan: lee
// translationInView: de su recognizer (r2) vía svc #7 y deja marca
// «EDGE» vía _NSLog. Tras el svc del getter el PC es imp+0x10.
func escribirImpEdgeB62(m *Maquina) {
	const selDir = 0x9A00
	const strDir = 0x9A40
	escribirCadenaTapB45(m, selDir, "translationInView:")
	escribirCadenaTapB45(m, strDir, "EDGE")
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := []uint32{0xE1A00002} // mov r0, r2 (recognizer)
	prog = append(prog, movw(1, selDir)...)
	prog = append(prog, 0xEF000007) // svc #7: translationInView: -> r0/r1
	prog = append(prog, movw(0, strDir)...)
	prog = append(prog, 0xEF000006, 0xE12FFF1E) // svc #6 _NSLog «EDGE»; bx lr
	for i, palabra := range prog {
		m.Memoria.Escribir32(impEdgeB62+uint32(i*4), palabra)
	}
}

// crearEdgeB62 monta vista (20,20,280,280) con botón hijo en
// (20,100,80,44) y un UIScreenEdgePanGestureRecognizer adjunto por
// despacho real. La banda declarada (20 pt) se mide sobre el rect
// efectivo de esa vista adjunta.
func crearEdgeB62(t *testing.T, conImp bool) (*Maquina, escenarioEdgeB62) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIPanGestureRecognizer"
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6004] = "DelegadoBoton"
	m.HLE.Clases[0x6016] = "DelegadoPan"
	m.HLE.Clases[0x6024] = "UIScreenEdgePanGestureRecognizer"
	m.HLE.Clases[0x6025] = "DelegadoEdge"
	m.HLE.Metodos["DelegadoPan"] = map[string]uint32{"alMover:": impPanB45}
	m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accion:": impBotonB45}
	if conImp {
		m.HLE.Metodos["DelegadoEdge"] = map[string]uint32{"alBorde:": impEdgeB62}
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

	// Botón hijo dentro de la banda izquierda: (20,100,80,44).
	m.HLE.Instancias[0x6004] = "DelegadoBoton"
	const btnObj = 0x5000
	m.HLE.Instancias[btnObj] = "UIButton"
	m.HLE.Botones[btnObj] = &BotonUI{X: 20, Y: 100, Ancho: 80, Alto: 44, Target: 0x6004, Accion: "accion:", TituloTexto: "Boton"}
	m.HLE.Vistas[btnObj] = &VistaUI{Objeto: btnObj, Clase: "UIButton", Rect: [4]float32{20, 100, 80, 44},
		Padre: vistaObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
	m.HLE.Vistas[vistaObj].Subvistas = []uint32{btnObj}

	escribirImpEdgeB62(m)
	return m, escenarioEdgeB62{ventana: winObj, vista: vistaObj}
}

func adjuntarEdgeB62(t *testing.T, m *Maquina, esc *escenarioEdgeB62, mascara uint32, configurar bool) {
	t.Helper()
	enviarMensajeHLE(t, m, 0x6024, "alloc", 0, 0, 0)
	esc.edge = m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6025, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9300, "alBorde:")
	enviarMensajeHLE(t, m, esc.edge, "initWithTarget:action:", deleg, 0x9300, 0)
	if configurar {
		enviarMensajeHLE(t, m, esc.edge, "setEdges:", mascara, 0, 0)
	}
	enviarMensajeHLE(t, m, esc.vista, "addGestureRecognizer:", esc.edge, 0, 0)
}

func adjuntarPanB62(t *testing.T, m *Maquina, esc *escenarioEdgeB62) {
	t.Helper()
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	esc.pan = m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6016, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9380, "alMover:")
	enviarMensajeHLE(t, m, esc.pan, "initWithTarget:action:", deleg, 0x9380, 0)
	enviarMensajeHLE(t, m, esc.vista, "addGestureRecognizer:", esc.pan, 0, 0)
}

// leerTransEdgeB62 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter (IMP+0x10), devuelve la translation leída
// DENTRO del callback y drena el resto del IMP.
func leerTransEdgeB62(t *testing.T, m *Maquina, fase string) (float32, float32) {
	t.Helper()
	if m.Registros.R[15] != impEdgeB62 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del edge-pan 0x%X", fase, m.Registros.R[15], impEdgeB62)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impEdgeB62+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impEdgeB62+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", fase, m.Registros.R[15])
	}
	dx := math.Float32frombits(m.Registros.R[0])
	dy := math.Float32frombits(m.Registros.R[1])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return dx, dy
}

func drenarEdgeB62(t *testing.T, m *Maquina, fase string) {
	t.Helper()
	if m.Registros.R[15] != impEdgeB62 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del edge-pan 0x%X", fase, m.Registros.R[15], impEdgeB62)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
}

// TestEdgeSecuenciaB62: began dentro de la banda de un borde
// configurado (Left, banda x∈[20,40] de la vista adjunta) captura y
// despacha began una vez; moved despacha changed con translation
// acumulada leída dentro del IMP; ended despacha ended una vez y
// vuelve a possible.
func TestEdgeSecuenciaB62(t *testing.T) {
	m, esc := crearEdgeB62(t, true)
	adjuntarEdgeB62(t, m, &esc, bordeIzq, true)
	recog := m.HLE.PanRecogs[esc.edge]
	if recog == nil || !recog.EsEdgePan || recog.Vista != esc.vista || recog.Bordes != bordeIzq {
		t.Fatalf("recognizer edge = %+v, esperado EsEdgePan en bordeIzq adjunto", recog)
	}
	enviarMensajeHLE(t, m, esc.edge, "edges", 0, 0, 0)
	if m.Registros.R[0] != bordeIzq {
		t.Fatalf("getter edges=%d, esperado Left (%d)", m.Registros.R[0], bordeIzq)
	}

	enviarPanB27(t, m, "began", 25, 150)
	if !m.panRecogActivo || m.panRecogObj != esc.edge {
		t.Fatal("began en banda no capturó el edge-pan")
	}
	if dx, dy := leerTransEdgeB62(t, m, "edge began"); dx != 0 || dy != 0 {
		t.Fatalf("edge began: translation en callback=(%v,%v), esperado (0,0)", dx, dy)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "EDGE" {
		t.Fatalf("marcas tras began=%q, esperado [EDGE]", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.edge); got != gestoBegan {
		t.Fatalf("estado tras began=%d, esperado began(1)", got)
	}

	enviarPanB27(t, m, "moved", 65, 170)
	if dx, dy := leerTransEdgeB62(t, m, "edge moved"); dx != 40 || dy != 20 {
		t.Fatalf("edge moved: translation en callback=(%v,%v), esperado (40,20)", dx, dy)
	}
	if got := estadoPanB42(t, m, esc.edge); got != gestoChanged {
		t.Fatalf("estado tras moved=%d, esperado changed(2)", got)
	}

	enviarPanB27(t, m, "ended", 65, 170)
	drenarEdgeB62(t, m, "edge ended")
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras ended=%q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.edge); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el tracking sigue activo")
	}
	t.Logf("edge-secuencia: began/moved(+40,+20)/ended solo dentro de la banda Left")
}

// TestEdgeFueraDeBandaBotonB62: began fuera de la banda (aunque
// dentro de la vista y sobre el botón) NO captura el edge-pan y el
// botón bajo ese punto responde como sin recognizer.
func TestEdgeFueraDeBandaBotonB62(t *testing.T) {
	m, esc := crearEdgeB62(t, true)
	adjuntarEdgeB62(t, m, &esc, bordeIzq, true)
	// (60,120) está en el botón (20,100,80,44) pero x=60 > 40: fuera
	// de la banda Left de 20 pt medida sobre la vista (20..300).
	enviarPanB27(t, m, "began", 60, 120)
	if m.panRecogActivo && m.panRecogObj == esc.edge {
		t.Fatal("began fuera de banda capturó el edge-pan")
	}
	if m.Registros.R[15] == impEdgeB62 {
		t.Fatal("began fuera de banda despachó al edge-pan")
	}
	cerrarEventoPanB27(m)

	// El botón responde como sin recognizer (tap ended-only, camino B15).
	tocarB15(t, m, 60, 120)
	if m.Registros.R[15] != impBotonB45 {
		t.Fatalf("tap sobre el botón fuera de banda: PC=0x%X, esperado el IMP del botón 0x%X",
			m.Registros.R[15], impBotonB45)
	}
	cerrarEventoPanB27(m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("el edge-pan despachó fuera de banda: %q", m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.edge); got != gestoPosible {
		t.Fatalf("estado del edge tras el tap ajeno=%d, esperado possible(0)", got)
	}
	t.Logf("edge-fuera-banda: sin captura en x=60 y el botón responde su IMP")
}

// TestEdgeNoConfiguradoB62: borde no configurado (solo Right) no
// captura en la banda Left; sin configurar (máscara 0 por defecto
// declarado) ningún borde captura.
func TestEdgeNoConfiguradoB62(t *testing.T) {
	m, esc := crearEdgeB62(t, true)
	adjuntarEdgeB62(t, m, &esc, bordeDer, true)
	enviarPanB27(t, m, "began", 25, 150) // banda Left, configurado solo Right
	if m.panRecogActivo && m.panRecogObj == esc.edge {
		t.Fatal("began en borde no configurado capturó el edge-pan")
	}
	if m.Registros.R[15] == impEdgeB62 || len(m.Mensajes) != 0 {
		t.Fatalf("borde no configurado despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 25, 150)
	if len(m.Mensajes) != 0 {
		t.Fatalf("ended en borde no configurado despachó: %q", m.Mensajes)
	}
	cerrarEventoPanB27(m)

	// Defecto declarado: sin setEdges:, máscara 0 = ningún borde.
	m2, esc2 := crearEdgeB62(t, true)
	adjuntarEdgeB62(t, m2, &esc2, 0, false)
	enviarMensajeHLE(t, m2, esc2.edge, "edges", 0, 0, 0)
	if m2.Registros.R[0] != 0 {
		t.Fatalf("edges por defecto=%d, esperado 0 (ningún borde)", m2.Registros.R[0])
	}
	enviarPanB27(t, m2, "began", 25, 150)
	if m2.panRecogActivo && m2.panRecogObj == esc2.edge {
		t.Fatal("sin configurar capturó en la banda Left")
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("sin configurar despachó: %q", m2.Mensajes)
	}
	cerrarEventoPanB27(m2)
	t.Logf("edge-no-configurado: Right solo no captura en Left; defecto 0 tampoco")
}

// TestEdgeEndedSueltoYSinImpB62: ended suelto en banda sin began no
// despacha; sin IMP el edge rastrea y fija estados sin crash.
func TestEdgeEndedSueltoYSinImpB62(t *testing.T) {
	m, esc := crearEdgeB62(t, true)
	adjuntarEdgeB62(t, m, &esc, bordeIzq, true)
	enviarPanB27(t, m, "ended", 25, 150)
	if m.Registros.R[15] == impEdgeB62 || len(m.Mensajes) != 0 {
		t.Fatalf("ended suelto despachó: PC=0x%X mensajes=%q", m.Registros.R[15], m.Mensajes)
	}
	if got := estadoPanB42(t, m, esc.edge); got != gestoPosible {
		t.Fatalf("estado tras ended suelto=%d, esperado possible(0)", got)
	}
	cerrarEventoPanB27(m)

	m2, esc2 := crearEdgeB62(t, false)
	adjuntarEdgeB62(t, m2, &esc2, bordeIzq, true)
	enviarPanB27(t, m2, "began", 25, 150)
	if got := estadoPanB42(t, m2, esc2.edge); got != gestoBegan {
		t.Fatalf("sin IMP: estado tras began=%d, esperado began(1)", got)
	}
	enviarPanB27(t, m2, "moved", 65, 170)
	if got := estadoPanB42(t, m2, esc2.edge); got != gestoChanged {
		t.Fatalf("sin IMP: estado tras moved=%d, esperado changed(2)", got)
	}
	enviarPanB27(t, m2, "ended", 65, 170)
	if got := estadoPanB42(t, m2, esc2.edge); got != gestoPosible {
		t.Fatalf("sin IMP: estado tras ended=%d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 || m2.panRecogActivo {
		t.Fatalf("sin IMP: mensajes=%q activo=%v, esperado sin marca ni tracking",
			m2.Mensajes, m2.panRecogActivo)
	}
	t.Logf("edge-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash")
}

// TestEdgeVsPanB62: edge-pan y pan en la misma vista se excluyen por
// objeto mayor (slot único): con edge_pan mayor la banda es suya y
// el pan no participa; con pan mayor el gesto en banda es del pan
// (setEdges: sobre el pan se ignora por la guarda EsEdgePan).
func TestEdgeVsPanB62(t *testing.T) {
	// Edge mayor (creado el segundo).
	m, esc := crearEdgeB62(t, true)
	adjuntarPanB62(t, m, &esc)
	adjuntarEdgeB62(t, m, &esc, bordeIzq, true)
	if !(esc.edge > esc.pan) {
		t.Fatalf("precondición orden: edge=0x%X pan=0x%X", esc.edge, esc.pan)
	}
	enviarPanB27(t, m, "began", 25, 150)
	if m.panRecogObj != esc.edge {
		t.Fatalf("began en banda: track=0x%X, esperado el edge mayor", m.panRecogObj)
	}
	if dx, dy := leerTransEdgeB62(t, m, "edge mayor began"); dx != 0 || dy != 0 {
		t.Fatalf("edge mayor began: translation=(%v,%v), esperado (0,0)", dx, dy)
	}
	enviarPanB27(t, m, "moved", 65, 170)
	if dx, dy := leerTransEdgeB62(t, m, "edge mayor moved"); dx != 40 || dy != 20 {
		t.Fatalf("edge mayor moved: translation=(%v,%v), esperado (40,20)", dx, dy)
	}
	enviarPanB27(t, m, "ended", 65, 170)
	drenarEdgeB62(t, m, "edge mayor ended")
	if got := estadoPanB42(t, m, esc.pan); got != gestoPosible {
		t.Fatalf("el pan participó con edge mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas del edge mayor=%q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	t.Logf("edge-vs-pan: edge mayor captura la banda y despacha; el pan no participa")

	// Pan mayor (creado el segundo): el gesto en banda es del pan.
	m2, esc2 := crearEdgeB62(t, true)
	adjuntarEdgeB62(t, m2, &esc2, bordeIzq, true)
	adjuntarPanB62(t, m2, &esc2)
	if !(esc2.pan > esc2.edge) {
		t.Fatalf("precondición orden: pan=0x%X edge=0x%X", esc2.pan, esc2.edge)
	}
	// Guarda EsEdgePan: setEdges: sobre el pan se ignora.
	enviarMensajeHLE(t, m2, esc2.pan, "setEdges:", bordeIzq, 0, 0)
	if got := m2.HLE.PanRecogs[esc2.pan].Bordes; got != 0 {
		t.Fatalf("un pan almacenó la máscara: Bordes=%d, esperado 0 (guarda EsEdgePan)", got)
	}
	enviarPanB27(t, m2, "began", 25, 150)
	if m2.Registros.R[15] != impPanB45 {
		t.Fatalf("began con pan mayor: PC=0x%X, esperado el IMP del pan", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "moved", 65, 170)
	if m2.Registros.R[15] != impPanB45 {
		t.Fatalf("moved con pan mayor: PC=0x%X, esperado el IMP del pan", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "ended", 65, 170)
	if m2.Registros.R[15] != impPanB45 {
		t.Fatalf("ended con pan mayor: PC=0x%X, esperado el IMP del pan", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, esc2.edge); got != gestoPosible {
		t.Fatalf("el edge participó con pan mayor: estado=%d, esperado possible(0)", got)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("el edge despachó con pan mayor: %q", m2.Mensajes)
	}
	t.Logf("edge-vs-pan: pan mayor se queda el gesto en banda; el edge no participa")
}

// TestEdgeInclusividadB62 (condición 1 del crítico): la banda es
// inclusiva en su borde interior (x <= effX+20): began exactamente
// en x=40 (effX=20 + 20) CAPTURA; began en x=41 NO captura y el
// botón subyacente (20,100,80,44) responde su IMP.
func TestEdgeInclusividadB62(t *testing.T) {
	m, esc := crearEdgeB62(t, true)
	adjuntarEdgeB62(t, m, &esc, bordeIzq, true)
	enviarPanB27(t, m, "began", 40, 150) // exactamente effX+20
	if !m.panRecogActivo || m.panRecogObj != esc.edge {
		t.Fatalf("x=40 (borde inclusivo): track=0x%X, esperado captura del edge", m.panRecogObj)
	}
	if dx, dy := leerTransEdgeB62(t, m, "edge inclusivo began"); dx != 0 || dy != 0 {
		t.Fatalf("x=40: translation en callback=(%v,%v), esperado (0,0)", dx, dy)
	}
	enviarPanB27(t, m, "ended", 40, 150)
	drenarEdgeB62(t, m, "edge inclusivo ended")

	m2, esc2 := crearEdgeB62(t, true)
	adjuntarEdgeB62(t, m2, &esc2, bordeIzq, true)
	enviarPanB27(t, m2, "began", 41, 120) // effX+21: fuera; punto sobre el botón
	if m2.panRecogActivo && m2.panRecogObj == esc2.edge {
		t.Fatal("x=41 capturó el edge (la banda debe ser inclusiva solo hasta effX+20)")
	}
	if m2.Registros.R[15] == impEdgeB62 {
		t.Fatal("x=41 despachó al edge-pan")
	}
	cerrarEventoPanB27(m2)
	tocarB15(t, m2, 41, 120)
	if m2.Registros.R[15] != impBotonB45 {
		t.Fatalf("x=41: PC=0x%X, esperado el IMP del botón subyacente", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if len(m2.Mensajes) != 0 {
		t.Fatalf("x=41 dejó marca del edge: %q", m2.Mensajes)
	}
	t.Logf("edge-inclusividad: x=40 captura (borde inclusivo), x=41 no y responde el botón")
}

// TestEdgeScrollAncestroB62 (condición 2 del crítico): con la vista
// adjunta bajo un UIScrollView con offsetX=30, la banda se mide
// sobre el rect EFECTIVO descontado (effX=-10; banda Left
// [-10,10]): began en la posición efectiva pintada dentro de banda
// (x=5) captura; began en la posición sin descontar (x=25, dentro
// de la banda si no hubiera offset) NO captura.
func TestEdgeScrollAncestroB62(t *testing.T) {
	m, esc := crearEdgeB62(t, true)
	const winObj = 0x8000
	scrollObj := uint32(0x7000)
	m.HLE.Instancias[scrollObj] = "UIScrollView"
	m.HLE.Vistas[scrollObj] = &VistaUI{Objeto: scrollObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 320, 480},
		Padre: winObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1,
		ContentAncho: 400, ContentAlto: 480}
	m.HLE.Vistas[winObj].Subvistas = []uint32{scrollObj}
	m.HLE.Vistas[esc.vista].Padre = scrollObj
	m.HLE.Vistas[scrollObj].Subvistas = []uint32{esc.vista}
	enviarMensajeHLE(t, m, scrollObj, "setContentOffset:", math.Float32bits(30), math.Float32bits(0), 0)
	if got := m.HLE.Vistas[scrollObj].ContentOffsetX; got != 30 {
		t.Fatalf("precondición offsetX=%v, esperado 30", got)
	}
	adjuntarEdgeB62(t, m, &esc, bordeIzq, true)

	// Posición efectiva pintada dentro de banda: effX=-10, x=5 ∈ [-10,10].
	enviarPanB27(t, m, "began", 5, 150)
	if !m.panRecogActivo || m.panRecogObj != esc.edge {
		t.Fatalf("began en banda efectiva (x=5): track=0x%X, esperado captura del edge", m.panRecogObj)
	}
	if dx, dy := leerTransEdgeB62(t, m, "edge scroll began"); dx != 0 || dy != 0 {
		t.Fatalf("scroll began: translation=(%v,%v), esperado (0,0)", dx, dy)
	}
	enviarPanB27(t, m, "ended", 5, 150)
	drenarEdgeB62(t, m, "edge scroll ended")

	// Posición sin descontar: x=25 estaría en banda sin offset
	// ([20,40]) pero la efectiva ya es [-10,10]: NO captura.
	enviarPanB27(t, m, "began", 25, 150)
	if m.panRecogActivo && m.panRecogObj == esc.edge {
		t.Fatal("began en la posición sin descontar (x=25) capturó: la banda no es la efectiva")
	}
	if m.Registros.R[15] == impEdgeB62 {
		t.Fatal("began sin descontar despachó al edge-pan")
	}
	cerrarEventoPanB27(m)
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas=%q, esperado solo las del gesto efectivo (began+ended)", m.Mensajes)
	}
	t.Logf("edge-scroll: banda sobre el rect efectivo con offsetX=30 (x=5 captura, x=25 no)")
}

// TestEdgeBordesRightTopBottomB62 (condición 3 del crítico):
// positivos Right/Top/Bottom con su borde configurado capturan y
// despachan con la translation exacta leída en callback.
func TestEdgeBordesRightTopBottomB62(t *testing.T) {
	casos := []struct {
		nombre  string
		mascara uint32
		beganX  float32
		beganY  float32
		movedX  float32
		movedY  float32
		expDX   float32
		expDY   float32
	}{
		{"Right", bordeDer, 295, 150, 255, 170, -40, 20},
		{"Top", bordeArr, 150, 25, 170, 65, 20, 40},
		{"Bottom", bordeAbj, 150, 295, 170, 255, 20, -40},
	}
	for _, c := range casos {
		m, esc := crearEdgeB62(t, true)
		adjuntarEdgeB62(t, m, &esc, c.mascara, true)
		enviarPanB27(t, m, "began", c.beganX, c.beganY)
		if !m.panRecogActivo || m.panRecogObj != esc.edge {
			t.Fatalf("%s: began en banda no capturó (track=0x%X)", c.nombre, m.panRecogObj)
		}
		if dx, dy := leerTransEdgeB62(t, m, "edge "+c.nombre+" began"); dx != 0 || dy != 0 {
			t.Fatalf("%s began: translation=(%v,%v), esperado (0,0)", c.nombre, dx, dy)
		}
		enviarPanB27(t, m, "moved", c.movedX, c.movedY)
		if dx, dy := leerTransEdgeB62(t, m, "edge "+c.nombre+" moved"); dx != c.expDX || dy != c.expDY {
			t.Fatalf("%s moved: translation=(%v,%v), esperado (%v,%v)", c.nombre, dx, dy, c.expDX, c.expDY)
		}
		enviarPanB27(t, m, "ended", c.movedX, c.movedY)
		drenarEdgeB62(t, m, "edge "+c.nombre+" ended")
		if got := estadoPanB42(t, m, esc.edge); got != gestoPosible {
			t.Fatalf("%s: estado tras ended=%d, esperado possible(0)", c.nombre, got)
		}
		t.Logf("edge-borde-%s: captura en banda y translation exacta en callback", c.nombre)
	}
}
