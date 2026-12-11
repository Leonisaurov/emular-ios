package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

func segNsB33(t *testing.T, m *Maquina, texto string, dir uint32) uint32 {
	t.Helper()
	for i := 0; i < len(texto); i++ {
		m.Memoria.Escribir8(dir+uint32(i), texto[i])
	}
	m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
	enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
	return m.Registros.R[0]
}

func segArrayB33(t *testing.T, m *Maquina, objs []uint32) uint32 {
	t.Helper()
	const dirPila = 0x9700
	var r2, r3 uint32
	if len(objs) > 0 {
		r2 = objs[0]
	}
	if len(objs) > 1 {
		r3 = objs[1]
	}
	for i, o := range objs {
		if i < 2 {
			continue
		}
		m.Memoria.Escribir32(dirPila+uint32((i-2)*4), o)
	}
	m.Memoria.Escribir32(dirPila+uint32(max(0, len(objs)-2)*4), 0)
	enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", r2, r3, dirPila)
	return m.Registros.R[0]
}

// crearSegmentadoB33 monta por dispatch real un UISegmentedControl
// (20,20,200,44) con los títulos dados vía setSegmentTitles:
// (setter propio declarado). Con 3 títulos: segW=66 (entero),
// spans x[20,86) [86,152) [152,218) y franja resto [218,220).
func crearSegmentadoB33(t *testing.T, conTarget bool, titulos []string) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UISegmentedControl"
	m.HLE.Clases[0x6002] = "NSArray"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoSegmentado"
	m.HLE.Metodos["DelegadoSegmentado"] = map[string]uint32{"valorCambiado:": 0x7400}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:": 0x7100,
		"touchesMoved:withEvent:": 0x7101,
		"touchesBegan:withEvent:": 0x7102,
	}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	segObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, segObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[segObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{segObj}

	objs := make([]uint32, 0, len(titulos))
	for i, titulo := range titulos {
		objs = append(objs, segNsB33(t, m, titulo, 0x9200+uint32(i)*0x100))
	}
	enviarMensajeHLE(t, m, segObj, "setSegmentTitles:", segArrayB33(t, m, objs), 0, 0)

	if conTarget {
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		target := m.Registros.R[0]
		const dirMascara = 0x9600
		m.Memoria.Escribir32(dirMascara, 4096)
		const dirAccion = 0x9A00
		for i, c := range []byte("valorCambiado:") {
			m.Memoria.Escribir8(dirAccion+uint32(i), c)
		}
		m.Memoria.Escribir8(dirAccion+uint32(len("valorCambiado:")), 0)
		enviarMensajeHLE(t, m, segObj, "addTarget:action:forControlEvents:", target, dirAccion, dirMascara)
	}
	return m, segObj
}

func selSegmentoB33(t *testing.T, m *Maquina, segObj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, segObj, "selectedSegmentIndex", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

// TestSegmentadoDispatchB33: registro por setSegmentTitles: y
// selectedSegmentIndex set/get con −1 inicial, fuera-de-rango ignorado
// conservando la selección (declarado), y programático sin evento.
func TestSegmentadoDispatchB33(t *testing.T) {
	m, segObj := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})
	vista := m.HLE.Vistas[segObj]
	if len(vista.SegmentoTitulos) != 3 || vista.SegmentoTitulos[1] != "Dos" {
		t.Fatalf("setSegmentTitles: títulos=%v", vista.SegmentoTitulos)
	}
	if got := selSegmentoB33(t, m, segObj); got != -1 {
		t.Fatalf("sin selección inicial: selectedSegmentIndex=%d, esperado -1", got)
	}

	eventosAntes := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, segObj, "setSelectedSegmentIndex:", 1, 0, 0)
	if got := selSegmentoB33(t, m, segObj); got != 1 {
		t.Fatalf("setSelected 1: getter=%d", got)
	}
	if m.HLE.EventosBucle != eventosAntes || m.Registros.R[15] == 0x7400 {
		t.Fatalf("setSelectedSegmentIndex programático disparó valueChanged")
	}

	// Fuera de rango: ignorado, selección conservada (declarado).
	enviarMensajeHLE(t, m, segObj, "setSelectedSegmentIndex:", 5, 0, 0)
	if got := selSegmentoB33(t, m, segObj); got != 1 {
		t.Fatalf("setSelected 5 fuera de rango: getter=%d, esperado 1 conservado", got)
	}
	menosDos := -2
	enviarMensajeHLE(t, m, segObj, "setSelectedSegmentIndex:", uint32(menosDos), 0, 0)
	if got := selSegmentoB33(t, m, segObj); got != 1 {
		t.Fatalf("setSelected -2: getter=%d, esperado 1 conservado", got)
	}

	// −1 deselecciona.
	menosUno := -1
	enviarMensajeHLE(t, m, segObj, "setSelectedSegmentIndex:", uint32(menosUno), 0, 0)
	if got := selSegmentoB33(t, m, segObj); got != -1 {
		t.Fatalf("setSelected -1: getter=%d, esperado -1", got)
	}

	// Reducir títulos por debajo de la selección la pierde (−1).
	enviarMensajeHLE(t, m, segObj, "setSelectedSegmentIndex:", 2, 0, 0)
	uno := segArrayB33(t, m, []uint32{segNsB33(t, m, "Solo", 0x9200)})
	enviarMensajeHLE(t, m, segObj, "setSegmentTitles:", uno, 0, 0)
	if got := selSegmentoB33(t, m, segObj); got != -1 {
		t.Fatalf("tras reducir a 1 título: getter=%d, esperado -1", got)
	}

	// Sin frame: rect cero declarado (como en B28/B31).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	sinFrame := m.Registros.R[0]
	enviarMensajeHLE(t, m, sinFrame, "setSegmentTitles:", segArrayB33(t, m, []uint32{segNsB33(t, m, "X", 0x9200)}), 0, 0)
	if r := m.HLE.Vistas[sinFrame].Rect; r != [4]float32{} {
		t.Fatalf("sin initWithFrame: rect=%v, esperado cero declarado", r)
	}
	t.Logf("segmentado-dispatch: −1 inicial, fuera-de-rango ignora, −1 deselecciona")
}

// TestSegmentadoGestoB33: tap en segmento selecciona en exclusiva y
// dispara valueChanged solo con cambio; tap en el ya seleccionado no
// redispara; began/moved/ended con idle intercalado; gesto cruzado
// según el ended; fuera del rect y franja resto sin cambio; sin IMP.
func TestSegmentadoGestoB33(t *testing.T) {
	titulos := []string{"Uno", "Dos", "Tres"}

	// Tap (began+ended) en el segmento 1 (x[86,152)).
	m, segObj := crearSegmentadoB33(t, true, titulos)
	enviarPanB27(t, m, "began", 100, 42)
	enviarPanB27(t, m, "ended", 100, 42)
	if got := selSegmentoB33(t, m, segObj); got != 1 {
		t.Fatalf("tap segmento 1: selección=%d", got)
	}
	if m.Registros.R[15] != 0x7400 {
		t.Fatalf("tap segmento 1: PC=0x%X, esperado valueChanged 0x7400", m.Registros.R[15])
	}
	// Tap en el ya seleccionado: sin redisparo.
	cerrarEventoPanB27(m)
	eventos := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 100, 42)
	enviarPanB27(t, m, "ended", 100, 42)
	if got := selSegmentoB33(t, m, segObj); got != 1 || m.HLE.EventosBucle != eventos {
		t.Fatalf("tap repetido: sel=%d eventos=%d, esperado 1 sin evento", got, m.HLE.EventosBucle)
	}

	// began/moved/ended con idle intercalado: moved no aplica, ended sí.
	m2, s2 := crearSegmentadoB33(t, true, titulos)
	enviarPanB27(t, m2, "began", 170, 42)
	m2.DespacharEventoUI()
	if !m2.segmentadoActivo {
		t.Fatal("el idle intercalado cerró el gesto del segmentado")
	}
	enviarPanB27(t, m2, "moved", 180, 42)
	if got := selSegmentoB33(t, m2, s2); got != -1 {
		t.Fatalf("tras moved: selección=%d, esperado -1 aún", got)
	}
	enviarPanB27(t, m2, "ended", 170, 42)
	if m2.Registros.R[15] != 0x7400 {
		t.Fatalf("ended del gesto: PC=0x%X, esperado valueChanged 0x7400", m2.Registros.R[15])
	}
	if got := selSegmentoB33(t, m2, s2); got != 2 {
		t.Fatalf("ended segmento 2: selección=%d", got)
	}

	// Cruzado: began en 2, ended en 0 → aplica el ended (0).
	m3, s3 := crearSegmentadoB33(t, true, titulos)
	enviarPanB27(t, m3, "began", 170, 42)
	enviarPanB27(t, m3, "ended", 60, 42)
	if got := selSegmentoB33(t, m3, s3); got != 0 {
		t.Fatalf("gesto cruzado: selección=%d, esperado 0 (mitad del ended)", got)
	}

	// Fuera del rect: sin cambio y el toque llega a la vista.
	m4, s4 := crearSegmentadoB33(t, true, titulos)
	enviarPanB27(t, m4, "began", 300, 42)
	cerrarEventoPanB27(m4)
	enviarPanB27(t, m4, "ended", 300, 42)
	if got := selSegmentoB33(t, m4, s4); got != -1 {
		t.Fatalf("fuera del rect: selección=%d, esperado -1", got)
	}
	if m4.Registros.R[15] != 0x7100 {
		t.Fatalf("fuera del rect: PC=0x%X, esperado la vista 0x7100", m4.Registros.R[15])
	}

	// Franja resto [218,220): sin cambio (ningún segmento la cubre).
	m5, s5 := crearSegmentadoB33(t, true, titulos)
	enviarPanB27(t, m5, "began", 219, 42)
	enviarPanB27(t, m5, "ended", 219, 42)
	if got := selSegmentoB33(t, m5, s5); got != -1 {
		t.Fatalf("franja resto: selección=%d, esperado -1", got)
	}

	// Sin IMP: el gesto selecciona sin crash ni despacho.
	m6, s6 := crearSegmentadoB33(t, false, titulos)
	enviarPanB27(t, m6, "began", 60, 42)
	enviarPanB27(t, m6, "ended", 60, 42)
	if got := selSegmentoB33(t, m6, s6); got != 0 {
		t.Fatalf("sin IMP: selección=%d, esperado 0", got)
	}
	if m6.Registros.R[15] == 0x7400 {
		t.Fatal("sin IMP hubo despacho al supuesto delegate")
	}
	t.Logf("segmentado-gesto: exclusiva, sin redisparo, cruzado por ended, resto sin cambio")
}

// TestPintarSegmentadoB33: segmentos iguales con su título, el
// seleccionado distinguible por fondo derivado, y vacío sin títulos.
func TestPintarSegmentadoB33(t *testing.T) {
	m, segObj := crearSegmentadoB33(t, false, []string{"Uno", "Dos", "Tres"})
	enviarMensajeHLE(t, m, segObj, "setSelectedSegmentIndex:", 1, 0, 0)
	colorPista := ColorVista2D("UISegmentedControl", segObj)
	colorSel := ColorVista2D("UISegmentedControl#sel", segObj)
	s := m.HLE.RenderizarVistas()
	tintaEn := func(x0, y0, x1, y1 int) int {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if s.Pixel(x, y) == ColorTexto2D {
					n++
				}
			}
		}
		return n
	}
	t0, t1, t2 := tintaEn(20, 20, 86, 64), tintaEn(86, 20, 152, 64), tintaEn(152, 20, 218, 64)
	t.Logf("segmentado-pintado: tinta=%d/%d/%d sel(88,22)=%s pista(22,22)=%s resto(219,30)=%s",
		t0, t1, t2, hex102(s.Pixel(88, 22)), hex102(s.Pixel(22, 22)), hex102(s.Pixel(219, 30)))
	if t0 == 0 || t1 == 0 || t2 == 0 {
		t.Fatalf("algún segmento sin título pintado: %d/%d/%d", t0, t1, t2)
	}
	if got := s.Pixel(88, 22); got != colorSel {
		t.Fatalf("seleccionado (88,22) = %v, esperado fondo derivado de selección", got)
	}
	if got := s.Pixel(22, 22); got != colorPista {
		t.Fatalf("segmento 0 (22,22) = %v, esperado fondo de pista", got)
	}
	if got := s.Pixel(219, 30); got != colorPista {
		t.Fatalf("franja resto (219,30) = %v, esperado fondo de pista sin segmento", got)
	}

	// Sin títulos: sin crash ni texto inventado.
	m2, segObj2 := crearSegmentadoB33(t, false, nil)
	s2 := m2.HLE.RenderizarVistas()
	for y := 20; y < 64; y++ {
		for x := 20; x < 220; x++ {
			if s2.Pixel(x, y) == ColorTexto2D {
				t.Fatalf("texto inventado sin segmentos en (%d,%d)", x, y)
			}
		}
	}
	_ = segObj2
	t.Logf("segmentado-vacio: sin tinta inventada")
}

// TestSegmentadoEndedFueraRectB33 (condición 1): began dentro y ended
// fuera del rect en Y (500 y −50) NO selecciona ni dispara: la Y del
// ended debe caer en el rect efectivo (como ya exigía la X).
func TestSegmentadoEndedFueraRectB33(t *testing.T) {
	for _, ey := range []float32{500, -50} {
		m, segObj := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})
		eventos := m.HLE.EventosBucle
		enviarPanB27(t, m, "began", 60, 42)
		enviarPanB27(t, m, "ended", 60, ey)
		if got := selSegmentoB33(t, m, segObj); got != -1 {
			t.Fatalf("ended(60,%v) fuera en Y: selección=%d, esperado -1", ey, got)
		}
		if m.HLE.EventosBucle != eventos || m.Registros.R[15] == 0x7400 {
			t.Fatalf("ended(60,%v) fuera en Y disparó valueChanged", ey)
		}
	}
	t.Logf("segmentado-ended-fuera-y: sin selección ni evento")
}

// TestSegmentadoBeganFueraB33 (condición 2): began FUERA del control y
// ended dentro NO selecciona (el ended suelto del segmentado no muta
// por diseño: solo aplica lo capturado por un began sobre ESTE
// control, a diferencia del slider/stepper).
func TestSegmentadoBeganFueraB33(t *testing.T) {
	m, segObj := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})
	eventos := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 300, 42) // fuera del rect: cae a la vista
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 60, 42) // dentro, pero sin began capturado
	if got := selSegmentoB33(t, m, segObj); got != -1 {
		t.Fatalf("began fuera → ended dentro: selección=%d, esperado -1", got)
	}
	if m.HLE.EventosBucle != eventos || m.Registros.R[15] == 0x7400 {
		t.Fatalf("began fuera disparó valueChanged: eventos=%d PC=0x%X", m.HLE.EventosBucle, m.Registros.R[15])
	}
	t.Logf("segmentado-began-fuera: ended dentro sin tracking no selecciona")
}

// TestSegmentadoScrollEndedB33 (condición 1, espejo con scroll
// ancestro): con offset≠0, el ended en posición efectiva pero FUERA
// del viewport del scroll tampoco selecciona; dentro de ambos sí.
func TestSegmentadoScrollEndedB33(t *testing.T) {
	fabrica := func(t *testing.T) (*Maquina, uint32) {
		t.Helper()
		m := Nueva(0x10000)
		m.Imagen = &loader.Imagen{Entrada: 0x1000}
		m.HLE.UIActiva = true
		const winObj, scrObj, segObj = 0x8000, 0x4300, 0x4600
		m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
		m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
		m.HLE.Vista = "VistaPrueba"
		m.HLE.VistaObjeto = 0x9000
		m.HLE.Instancias[0x9000] = "VistaPrueba"
		m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
			"touchesEnded:withEvent:": 0x7100,
			"touchesMoved:withEvent:": 0x7101,
			"touchesBegan:withEvent:": 0x7102,
		}
		m.HLE.Instancias[scrObj] = "UIScrollView"
		m.HLE.Vistas[scrObj] = &VistaUI{Objeto: scrObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 320, 40},
			Padre: winObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1,
			ContentAncho: 400, ContentAlto: 400, ContentOffsetX: 0, ContentOffsetY: 30}
		m.HLE.Vistas[winObj].Subvistas = []uint32{scrObj}
		m.HLE.Instancias[segObj] = "UISegmentedControl"
		m.HLE.Vistas[segObj] = &VistaUI{Objeto: segObj, Clase: "UISegmentedControl", Rect: [4]float32{0, 50, 200, 44},
			Padre: scrObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1,
			SegmentoTitulos: []string{"Uno", "Dos", "Tres"}, SegmentoSeleccionado: -1}
		m.HLE.Vistas[scrObj].Subvistas = []uint32{segObj}
		return m, segObj
	}
	// Efectivo del segmentado: y[20,64); viewport del scroll: y<40.
	m, segObj := fabrica(t)
	enviarPanB27(t, m, "began", 60, 30)
	enviarPanB27(t, m, "ended", 60, 50) // en el rect efectivo, fuera del viewport
	if got := selSegmentoB33(t, m, segObj); got != -1 {
		t.Fatalf("ended en rect pero fuera del viewport: selección=%d, esperado -1", got)
	}
	m2, segObj2 := fabrica(t)
	enviarPanB27(t, m2, "began", 60, 30)
	enviarPanB27(t, m2, "ended", 60, 30) // dentro de rect efectivo y viewport
	if got := selSegmentoB33(t, m2, segObj2); got != 0 {
		t.Fatalf("ended dentro de rect∩viewport: selección=%d, esperado 0", got)
	}
	t.Logf("segmentado-scroll-ended: fuera-del-viewport no, dentro si")
}

// TestSegmentadoIdleConsumeLimpiaActivoB33 (incierto nº5 de la
// re-crítica B33): si el camino idle consume el gesto del segmentado,
// el estado de captura queda limpio — un segundo ended suelto
// posterior NO puede aplicar como si hubiera tracking. La captura en
// began pone además el latch ToquesUIKit (gate del idle real, como
// en B27-condición); el consumo se ejerce llamando directamente al
// despachador que la cadena idle invoca.
func TestSegmentadoIdleConsumeLimpiaActivoB33(t *testing.T) {
	m, segObj := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})

	enviarPanB27(t, m, "began", 170, 42)
	if !m.segmentadoActivo || !m.ToquesUIKit {
		t.Fatalf("tras began: activo=%v latch=%v, esperado true/true", m.segmentadoActivo, m.ToquesUIKit)
	}

	// El idle consume el gesto (misma función que llama la cadena
	// idle): aplica el segmento 2 y dispara valueChanged...
	if !m.despacharSegmentadoUIKit(170, 42, "idle") {
		t.Fatal("despacharSegmentadoUIKit(idle) no consumió el gesto capturado")
	}
	if got := selSegmentoB33(t, m, segObj); got != 2 {
		t.Fatalf("consumo idle: selección=%d, esperado 2", got)
	}
	if m.Registros.R[15] != 0x7400 {
		t.Fatalf("consumo idle: PC=0x%X, esperado valueChanged 0x7400", m.Registros.R[15])
	}
	// ...y la captura queda limpia (sin tracking rancio).
	if m.segmentadoActivo || m.segmentadoObj != 0 {
		t.Fatalf("tras consumo idle: activo=%v obj=%d, esperado limpio", m.segmentadoActivo, m.segmentadoObj)
	}
	cerrarEventoPanB27(m)

	// Segundo ended suelto dentro del rect (segmento 0): SIN selección
	// nueva ni evento — si aplicara, el activo quedó rancio.
	eventos := m.HLE.EventosBucle
	tocarB15(t, m, 60, 42)
	if got := selSegmentoB33(t, m, segObj); got != 2 {
		t.Fatalf("segundo ended suelto aplicó con tracking rancio: selección=%d, esperado 2 intacta", got)
	}
	if m.HLE.EventosBucle != eventos {
		t.Fatalf("segundo ended suelto disparó eventos: %d → %d", eventos, m.HLE.EventosBucle)
	}
	t.Logf("segmentado-idle-limpia: consumo idle sin activo rancio")
}
