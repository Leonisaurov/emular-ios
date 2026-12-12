package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMPs de acción por item en los escenarios B68 (sin código: PC).
const (
	impUnoB68  = 0x7400
	impDosB68  = 0x7410
	impTresB68 = 0x7420
)

// crearToolbarB68 monta por dispatch real una UIToolbar
// (20,20,290,40) con 3 UIBarButtonItem («Uno»/«Dos»/«Tres» con
// acciones uno:/dos:/tres:) fijados vía NSArray creado por la app
// (arrayWithObjects:) + setItems:. Superficie DECLARADA del item:
// initWithTitle:action: con target = el propio item (su IMP vive en
// metodos bajo UIBarButtonItem); setTarget:/target no se modelan.
func crearToolbarB68(t *testing.T, conBotonVecino bool, conFrame bool) (*Maquina, uint32, []uint32, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIToolbar"
	m.HLE.Clases[0x6001] = "UIBarButtonItem"
	m.HLE.Clases[0x6002] = "NSArray"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoBoton"
	m.HLE.Metodos["UIBarButtonItem"] = map[string]uint32{"uno:": impUnoB68, "dos:": impDosB68, "tres:": impTresB68}
	m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accion:": impBotonB45}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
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

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	barObj := m.Registros.R[0]
	if conFrame {
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(290))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(40))
		enviarMensajeHLE(t, m, barObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
		m.HLE.Vistas[barObj].Padre = winObj
		m.HLE.Vistas[winObj].Subvistas = []uint32{barObj}
	}

	var items []uint32
	for i, par := range []struct{ titulo, accion string }{
		{"Uno", "uno:"}, {"Dos", "dos:"}, {"Tres", "tres:"},
	} {
		enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
		it := m.Registros.R[0]
		nsTitulo := nsTextoB28(t, m, par.titulo, 0x9200)
		escribirCadenaTapB45(m, 0x9300, par.accion)
		enviarMensajeHLE(t, m, it, "initWithTitle:action:", nsTitulo, 0x9300, 0)
		if got := m.HLE.ItemsBarra[it]; got == nil || got.Titulo != par.titulo || got.Accion != par.accion {
			t.Fatalf("initWithTitle: item %d = %+v, esperado %q/%q", i, got, par.titulo, par.accion)
		}
		items = append(items, it)
	}
	const dirPila = 0x9400
	m.Memoria.Escribir32(dirPila, items[2])
	m.Memoria.Escribir32(dirPila+4, 0)
	enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", items[0], items[1], dirPila)
	arrObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, barObj, "setItems:", arrObj, 0, 0)

	if conBotonVecino {
		// Botón hijo dentro del segmento 2 (230,25,60,30): el tap en
		// el segmento debe despachar al item, no al botón vecino.
		m.HLE.Instancias[0x6004] = "DelegadoBoton"
		const btnObj = 0x5000
		m.HLE.Instancias[btnObj] = "UIButton"
		m.HLE.Botones[btnObj] = &BotonUI{X: 230, Y: 25, Ancho: 60, Alto: 30, Target: 0x6004, Accion: "accion:", TituloTexto: "Vecino"}
		m.HLE.Vistas[btnObj] = &VistaUI{Objeto: btnObj, Clase: "UIButton", Rect: [4]float32{230, 25, 60, 30},
			Padre: barObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
		m.HLE.Vistas[barObj].Subvistas = []uint32{btnObj}
	}
	return m, barObj, items, arrObj
}

func tapToolbarB68(t *testing.T, m *Maquina, x, y float32) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	enviarPanB27(t, m, "ended", x, y)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestToolbarRoundTripB68: setItems:/items conservan la identidad
// del NSArray creado por la app (conteo e identidad por test) y el
// title de cada item se lee por getter (superficie declarada:
// initWithTitle:action:, target = el propio item).
func TestToolbarRoundTripB68(t *testing.T) {
	m, barObj, items, arrObj := crearToolbarB68(t, false, true)
	vista := m.HLE.Vistas[barObj]
	if vista.ToolbarArrayObj != arrObj {
		t.Fatalf("ToolbarArrayObj=0x%X, esperado el array creado 0x%X", vista.ToolbarArrayObj, arrObj)
	}
	if len(vista.ToolbarItems) != 3 {
		t.Fatalf("items fijados=%v, esperados 3", vista.ToolbarItems)
	}
	for i, it := range items {
		if vista.ToolbarItems[i] != it {
			t.Fatalf("item %d identidad=%v, esperado %v", i, vista.ToolbarItems[i], it)
		}
	}
	enviarMensajeHLE(t, m, barObj, "items", 0, 0, 0)
	if m.Registros.R[0] != arrObj {
		t.Fatalf("getter items=0x%X, esperado el mismo array 0x%X (identidad)", m.Registros.R[0], arrObj)
	}
	for i, it := range items {
		enviarMensajeHLE(t, m, it, "title", 0, 0, 0)
		if got := m.claveDeObjeto(m.Registros.R[0]); got != []string{"Uno", "Dos", "Tres"}[i] {
			t.Fatalf("title item %d=%q, esperado su título", i, got)
		}
	}
	t.Logf("toolbar-roundtrip: items devuelve el mismo NSArray (identidad) y títulos por getter")
}

// TestToolbarGestoSegmentosB68: tap en dos segmentos distintos
// despacha la acción de ESE item una vez (PCs distintos); el
// último segmento absorbe el resto hasta el borde derecho exacto.
func TestToolbarGestoSegmentosB68(t *testing.T) {
	m, barObj, _, _ := crearToolbarB68(t, false, true)
	_ = barObj
	// Rect (20,20,290,40): segW=int(290/3)=96; seg0 x∈[20,116),
	// seg1 [116,212), seg2 [212,310] (último absorbe el resto).
	if pc := tapToolbarB68(t, m, 68, 40); pc != impUnoB68 {
		t.Fatalf("tap segmento 0: PC=0x%X, esperado el IMP de uno:", pc)
	}
	if pc := tapToolbarB68(t, m, 260, 40); pc != impTresB68 {
		t.Fatalf("tap segmento 2: PC=0x%X, esperado el IMP de tres:", pc)
	}
	// Borde derecho exacto del rect (x=310): el último absorbe.
	if pc := tapToolbarB68(t, m, 310, 40); pc != impTresB68 {
		t.Fatalf("tap en x=310 (borde): PC=0x%X, esperado el IMP de tres:", pc)
	}
	t.Logf("toolbar-gesto: segmentos 0 y 2 (con absorbed resto) despachan sus IMPs")
}

// TestToolbarSinAccionFueraSueltoB68: item sin acción no despacha
// nada con IMP vivo en otros items; tap fuera del rect del toolbar
// y ended suelto no despachan (tracking-gated declarado).
func TestToolbarSinAccionFueraSueltoB68(t *testing.T) {
	m, barObj, items, _ := crearToolbarB68(t, false, true)
	// El item central queda sin acción (init con acción vacía).
	enviarMensajeHLE(t, m, items[1], "initWithTitle:action:", nsTextoB28(t, m, "Dos", 0x9200), 0, 0)
	if pc := tapToolbarB68(t, m, 164, 40); pc == impDosB68 {
		t.Fatal("tap en item sin acción despachó su IMP")
	}
	// Fuera del rect del toolbar a la derecha.
	enviarPanB27(t, m, "began", 400, 40)
	if m.panRecogActivo && m.panRecogObj == barObj {
		t.Fatal("began fuera del rect capturó la toolbar")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 400, 40)
	if m.Registros.R[15] == impUnoB68 || m.Registros.R[15] == impDosB68 || m.Registros.R[15] == impTresB68 {
		t.Fatalf("ended fuera del rect despachó a un item: PC=0x%X", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	// Ended suelto sin began capturado: no muta ni despacha.
	enviarPanB27(t, m, "ended", 68, 40)
	if m.Registros.R[15] == impUnoB68 {
		t.Fatal("ended suelto despachó al item uno:")
	}
	cerrarEventoPanB27(m)
	t.Logf("toolbar-sinaccion-fuera: sin acción no despacha; fuera/suelto tampoco")
}

// TestToolbarVecinoBotonB68: precedencia fijada contra un vecino —
// tap en el segmento 2 con un botón hijo bajo el punto despacha al
// item de la toolbar (captura en began), no al botón.
func TestToolbarVecinoBotonB68(t *testing.T) {
	m, _, _, _ := crearToolbarB68(t, true, true)
	if pc := tapToolbarB68(t, m, 260, 40); pc != impTresB68 {
		t.Fatalf("tap sobre segmento 2 con botón vecino: PC=0x%X, esperado el IMP de tres: (no el del botón)", pc)
	}
	t.Logf("toolbar-vecino: el segmento captura en began y gana al botón hijo vecino")
}

// TestToolbarPintadoB68: fondo del rect y un segmento distinguible
// por item (derivado «UIToolbar#i» declarado) con separador blanco
// de 1 px entre segmentos; 0 items sin segmentos (solo pista).
func TestToolbarPintadoB68(t *testing.T) {
	m, barObj, _, _ := crearToolbarB68(t, false, true)
	s := m.HLE.RenderizarVistas()
	seg0 := ColorVista2D("UIToolbar#0", barObj)
	seg1 := ColorVista2D("UIToolbar#1", barObj)
	seg2 := ColorVista2D("UIToolbar#2", barObj)
	// Rect (20,20,290,40): segW=96 en puntos; centros en x=68/164/260, y=40.
	if got := s.Pixel(68, 40); got != seg0 {
		t.Fatalf("segmento 0 centro=%v, esperado su derivado distinguible", got)
	}
	if got := s.Pixel(164, 40); got != seg1 {
		t.Fatalf("segmento 1 centro=%v, esperado su derivado distinguible", got)
	}
	if got := s.Pixel(260, 40); got != seg2 {
		t.Fatalf("segmento 2 centro=%v, esperado su derivado distinguible", got)
	}
	if seg0 == seg1 || seg1 == seg2 || seg0 == seg2 {
		t.Fatal("los derivados por segmento no son distinguibles entre sí")
	}
	// Separador blanco de 1 px en el borde entre segmentos (x=116).
	if got := s.Pixel(116, 40); got != ColorTexto2D {
		t.Fatalf("separador en x=116=%v, esperado blanco de 1px", got)
	}
	// Segundo separador en su x exacta (212 = 20+2*96) y el último
	// segmento llega hasta su borde derecho (x=309) sin separador
	// tras él: x=310 ya es el fondo de la ventana (condición B68-2).
	if got := s.Pixel(212, 40); got != ColorTexto2D {
		t.Fatalf("separador en x=212=%v, esperado blanco de 1px", got)
	}
	if got := s.Pixel(309, 40); got != seg2 {
		t.Fatalf("último segmento en x=309=%v, esperado su derivado hasta el borde", got)
	}
	if got := s.Pixel(310, 40); got != ColorVista2D("UIWindow", 0x8000) {
		t.Fatalf("fuera del rect (310,40)=%v, esperado el fondo de la ventana", got)
	}
	// Título pintado del segmento 0: píxeles blancos de texto en la
	// zona centrada del título (condición B68-1).
	blancos := 0
	for y := 30; y < 52; y++ {
		for x := 30; x < 110; x++ {
			if s.Pixel(x, y) == ColorTexto2D {
				blancos++
			}
		}
	}
	if blancos == 0 {
		t.Fatal("sin píxeles de texto del título en la zona centrada del segmento 0")
	}
	t.Logf("toolbar-titulo: %d píxeles blancos del título «Uno» en el segmento 0", blancos)

	// Sin items: solo la pista (fondo derivado de la clase).
	enviarMensajeHLE(t, m, barObj, "setItems:", 0, 0, 0)
	s2 := m.HLE.RenderizarVistas()
	if got := s2.Pixel(68, 40); got != ColorVista2D("UIToolbar", barObj) {
		t.Fatalf("con 0 items (68,40)=%v, esperado solo la pista", got)
	}
	t.Logf("toolbar-pintado: segmentos distinguibles con separador; 0 items solo pista")
}

// TestToolbarSinFrameB68 (condición 3 del crítico): toolbar sin
// initWithFrame: (rect a cero declarado) — setItems:/items y los
// títulos siguen operativos por dispatch y pintar no rompe.
func TestToolbarSinFrameB68(t *testing.T) {
	m, barObj, items, arrObj := crearToolbarB68(t, false, false)
	vista := m.HLE.Vistas[barObj]
	if vista.Rect != [4]float32{0, 0, 0, 0} {
		t.Fatalf("rect sin frame=%v, esperado cero declarado", vista.Rect)
	}
	enviarMensajeHLE(t, m, barObj, "items", 0, 0, 0)
	if m.Registros.R[0] != arrObj {
		t.Fatalf("getter items sin frame=0x%X, esperado el array 0x%X", m.Registros.R[0], arrObj)
	}
	if len(vista.ToolbarItems) != 3 || vista.ToolbarItems[0] != items[0] {
		t.Fatalf("items sin frame=%v, esperado los 3 creados", vista.ToolbarItems)
	}
	enviarMensajeHLE(t, m, items[0], "title", 0, 0, 0)
	if got := m.claveDeObjeto(m.Registros.R[0]); got != "Uno" {
		t.Fatalf("title sin frame=%q, esperado «Uno»", got)
	}
	_ = m.HLE.RenderizarVistas() // no debe romper con rect cero
	t.Logf("toolbar-sinframe: rect cero declarado, items/título operativos y pintado sin crash")
}

// TestToolbarFueraRectContinuacionB68 (condición 4 del crítico):
// tap (began+ended) fuera del rect del toolbar pero DENTRO de la
// ventana sobre la vista genérica: la vista bajo el punto recibe
// sus fases (PCs 0x7102/0x7100 observables) y el toolbar no
// despacha nada.
func TestToolbarFueraRectContinuacionB68(t *testing.T) {
	m, barObj, _, _ := crearToolbarB68(t, false, true)
	enviarPanB27(t, m, "began", 160, 200)
	if m.panRecogActivo && m.panRecogObj == barObj {
		t.Fatal("began fuera del rect capturó la toolbar")
	}
	if m.Registros.R[15] != 0x7102 {
		t.Fatalf("began fuera: PC=0x%X, esperado 0x7102 (touchesBegan de la vista)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 200)
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("ended fuera: PC=0x%X, esperado 0x7100 (touchesEnded de la vista)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("tap fuera del rect dejó marca: %q", m.Mensajes)
	}
	t.Logf("toolbar-fuera-continuacion: la vista recibe began/ended (0x7102/0x7100) y el toolbar no despacha")
}

// TestToolbarScrollAncestroB68 (condición 5 del crítico): toolbar
// bajo un UIScrollView con offsetX=30 — el pintado se desplaza con
// el rect efectivo (separador del segmento 1 en su x efectiva 86,
// no en la sin descontar 116).
func TestToolbarScrollAncestroB68(t *testing.T) {
	m, barObj, _, _ := crearToolbarB68(t, false, true)
	const winObj = 0x8000
	scrollObj := uint32(0x7000)
	m.HLE.Instancias[scrollObj] = "UIScrollView"
	m.HLE.Vistas[scrollObj] = &VistaUI{Objeto: scrollObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 320, 480},
		Padre: winObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1,
		ContentAncho: 400, ContentAlto: 480}
	m.HLE.Vistas[winObj].Subvistas = []uint32{scrollObj}
	m.HLE.Vistas[barObj].Padre = scrollObj
	m.HLE.Vistas[scrollObj].Subvistas = []uint32{barObj}
	enviarMensajeHLE(t, m, scrollObj, "setContentOffset:", math.Float32bits(30), math.Float32bits(0), 0)
	if got := m.HLE.Vistas[scrollObj].ContentOffsetX; got != 30 {
		t.Fatalf("precondición offsetX=%v, esperado 30", got)
	}
	s := m.HLE.RenderizarVistas()
	// Efectivo: toolbar en x=20-30=-10; segW=96 ⇒ separador seg1 en x=86.
	if got := s.Pixel(86, 40); got != ColorTexto2D {
		t.Fatalf("scroll: separador en x=86=%v, esperado blanco en la posición efectiva", got)
	}
	if got := s.Pixel(116, 40); got != ColorVista2D("UIToolbar#1", barObj) {
		t.Fatalf("scroll: (116,40)=%v, esperado el segmento 1 allí (sin descontar sería separador)", got)
	}
	// (80,55): dentro del segmento 0 efectivo, lejos del glifo del título.
	if got := s.Pixel(80, 55); got != ColorVista2D("UIToolbar#0", barObj) {
		t.Fatalf("scroll: (80,55)=%v, esperado el segmento 0 visible recortado", got)
	}
	t.Logf("toolbar-scroll: pintado desplazado por offsetX=30 (separador efectivo en x=86)")
}
