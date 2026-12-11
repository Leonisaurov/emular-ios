package maquina

import (
	"math"
	"testing"

	"nucleo/core"
	"nucleo/loader"
)

// crearPickerB35 monta por dispatch real un UIPickerView
// (20,20,320,216) con los componentes dados vía setComponentTitles:
// (setter propio declarado). Con 2 componentes: anchoComp=160.
func crearPickerB35(t *testing.T, conDelegate bool, componentes [][]string) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIPickerView"
	m.HLE.Clases[0x6002] = "NSArray"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoPicker"
	m.HLE.Metodos["DelegadoPicker"] = map[string]uint32{"pickerView:didSelectRow:inComponent:": 0x7500}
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

	nsDe := func(texto string, dir uint32) uint32 {
		for i := 0; i < len(texto); i++ {
			m.Memoria.Escribir8(dir+uint32(i), texto[i])
		}
		m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
		enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
		return m.Registros.R[0]
	}
	arrayDe := func(objs []uint32) uint32 {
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

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	pickerObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(216))
	enviarMensajeHLE(t, m, pickerObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[pickerObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{pickerObj}

	externas := make([]uint32, 0, len(componentes))
	for ci, comp := range componentes {
		internas := make([]uint32, 0, len(comp))
		for ri, titulo := range comp {
			internas = append(internas, nsDe(titulo, 0x9200+uint32(ci*8+ri)*0x100))
		}
		externas = append(externas, arrayDe(internas))
	}
	enviarMensajeHLE(t, m, pickerObj, "setComponentTitles:", arrayDe(externas), 0, 0)

	if conDelegate {
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		enviarMensajeHLE(t, m, pickerObj, "setDelegate:", m.Registros.R[0], 0, 0)
	}
	return m, pickerObj
}

func filaSeleccionadaB35(t *testing.T, m *Maquina, pickerObj uint32, componente int) int {
	t.Helper()
	enviarMensajeHLE(t, m, pickerObj, "selectedRow:inComponent:", uint32(componente), 0, 0)
	return int(int32(m.Registros.R[0]))
}

var componentesB35 = [][]string{
	{"Uno", "Dos", "Tres"},
	{"Rojo", "Verde", "Azul"},
}

// TestPickerDispatchB35: selectRow:inComponent:animated: fija por
// registros (fila en r2, componente en r3 — round-trip discriminante
// 2-en-1 que un cruce de registros desempataría al revés),
// selectedRow:inComponent: devuelve −1 sin selección, fuera de rango
// ignorado conservando, y lo programático nunca dispara el delegate.
func TestPickerDispatchB35(t *testing.T) {
	m, pickerObj := crearPickerB35(t, true, componentesB35)
	vista := m.HLE.Vistas[pickerObj]
	if len(vista.PickerComponentes) != 2 || vista.PickerComponentes[1][2] != "Azul" {
		t.Fatalf("setComponentTitles = %v", vista.PickerComponentes)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != -1 {
		t.Fatalf("sin selección: selectedRow comp0=%d, esperado -1", got)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 9); got != -1 {
		t.Fatalf("componente fuera de rango: selectedRow=%d, esperado -1", got)
	}

	// Discriminante: fila=2, componente=1. Si el dispatcher cruzara
	// los registros, comp0 quedaría con 2 y comp1 en -1 (o ignorado).
	eventosAntes := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 2, 1, 0)
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != 2 {
		t.Fatalf("selectRow:2 inComponent:1: comp1=%d, esperado 2", got)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != -1 {
		t.Fatalf("selectRow:2 inComponent:1 contaminó comp0: %d, esperado -1", got)
	}
	if m.HLE.EventosBucle != eventosAntes || m.Registros.R[15] == 0x7500 {
		t.Fatalf("selectRow programático disparó el delegate")
	}

	// Fuera de rango (fila y componente): ignorado, conserva.
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 1, 0, 0)
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 9, 0, 0)
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != 1 {
		t.Fatalf("fila fuera de rango: comp0=%d, esperado 1 conservado", got)
	}
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 0, 9, 0)
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != 1 {
		t.Fatalf("componente fuera de rango: comp0=%d, esperado 1 conservado", got)
	}
	t.Logf("picker-dispatch: r2=fila r3=componente discriminados, fuera-de-rango ignora")

	// Sin componentes: sin crash, getter −1 y select ignorado.
	m2, p2 := crearPickerB35(t, true, nil)
	if got := filaSeleccionadaB35(t, m2, p2, 0); got != -1 {
		t.Fatalf("sin componentes: selectedRow=%d, esperado -1", got)
	}
	enviarMensajeHLE(t, m2, p2, "selectRow:inComponent:animated:", 0, 0, 0)
	if got := filaSeleccionadaB35(t, m2, p2, 0); got != -1 {
		t.Fatalf("sin componentes selectRow aplicó: %d", got)
	}
}

// TestPickerGestoB35: ended suelto NO selecciona (tracking de began,
// como el segmentado); began/moved/ended selecciona según el ended y
// dispara pickerView:didSelectRow:inComponent: con fila en R3 y
// componente en [sp] capturados en el callback; tap en la fila ya
// seleccionada no redispara; ended fuera en Y no selecciona.
func TestPickerGestoB35(t *testing.T) {
	// Ended suelto sin began: sin tracking no hay selección.
	m0, p0 := crearPickerB35(t, true, componentesB35)
	tocarB15(t, m0, 200, 30)
	if got := filaSeleccionadaB35(t, m0, p0, 1); got != -1 {
		t.Fatalf("ended suelto sin began seleccionó: comp1=%d, esperado -1", got)
	}

	// Secuencia completa: began en comp1 fila1, idle intercalado,
	// moved sin aplicar, ended aplica y dispara con args capturados.
	m, pickerObj := crearPickerB35(t, true, componentesB35)
	enviarPanB27(t, m, "began", 200, 70)
	m.DespacharEventoUI()
	if !m.pickerActivo {
		t.Fatal("el idle intercalado cerró el gesto del picker")
	}
	enviarPanB27(t, m, "moved", 210, 70)
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != -1 {
		t.Fatalf("tras moved: comp1=%d, esperado -1 aún", got)
	}
	enviarPanB27(t, m, "ended", 200, 70)
	if m.Registros.R[15] != 0x7500 {
		t.Fatalf("ended del gesto: PC=0x%X, esperado delegate 0x7500", m.Registros.R[15])
	}
	// Args del callback capturados ANTES de cualquier getter:
	// r3 = fila (1), [sp] = componente (1).
	if got := m.Registros.R[3]; got != 1 {
		t.Fatalf("R3 del delegate (fila) = %d, esperado 1", got)
	}
	if got := m.Memoria.Leer32(m.Registros.R[13]); got != 1 {
		t.Fatalf("[sp] del delegate (componente) = %d, esperado 1", got)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != 1 {
		t.Fatalf("tras ended: comp1=%d, esperado 1", got)
	}
	t.Logf("picker-gesto: delegate R3=fila1 [sp]=comp1 capturados")

	// Tap en la misma fila ya seleccionada: sin redisparo.
	m.atenderSVC(core.SvcEventoFin)
	eventos := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 200, 70)
	enviarPanB27(t, m, "ended", 200, 70)
	if m.HLE.EventosBucle != eventos {
		t.Fatalf("tap en fila ya seleccionada redisparó: eventos=%d", m.HLE.EventosBucle)
	}

	// Ended fuera del rect en Y: no selecciona (guarda B33).
	m2, p2 := crearPickerB35(t, true, componentesB35)
	enviarPanB27(t, m2, "began", 60, 30)
	enviarPanB27(t, m2, "ended", 60, 500)
	if got := filaSeleccionadaB35(t, m2, p2, 0); got != -1 {
		t.Fatalf("ended fuera en Y: comp0=%d, esperado -1", got)
	}

	// Sin delegate: el gesto selecciona igual, sin crash.
	m3, p3 := crearPickerB35(t, false, componentesB35)
	enviarPanB27(t, m3, "began", 60, 110)
	enviarPanB27(t, m3, "ended", 60, 110)
	if got := filaSeleccionadaB35(t, m3, p3, 0); got != 2 {
		t.Fatalf("sin delegate: comp0=%d, esperado 2", got)
	}
	if m3.Registros.R[15] == 0x7500 {
		t.Fatal("sin delegate hubo despacho al supuesto IMP")
	}
}

// TestPickerScrollB35: con scroll ancestro (offset≠0), el ended en la
// posición efectiva pero FUERA del viewport no selecciona; dentro de
// rect efectivo ∩ viewport sí (espejo del segmentado B33-C2).
func TestPickerScrollB35(t *testing.T) {
	fabrica := func(t *testing.T) (*Maquina, uint32) {
		t.Helper()
		m := Nueva(0x10000)
		m.Imagen = &loader.Imagen{Entrada: 0x1000}
		m.HLE.UIActiva = true
		const winObj, scrObj, pickerObj = 0x8000, 0x4300, 0x4700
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
		m.HLE.Instancias[pickerObj] = "UIPickerView"
		m.HLE.Vistas[pickerObj] = &VistaUI{Objeto: pickerObj, Clase: "UIPickerView", Rect: [4]float32{0, 50, 320, 216},
			Padre: scrObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1,
			PickerComponentes: componentesB35, PickerSeleccion: []int{-1, -1}}
		m.HLE.Vistas[scrObj].Subvistas = []uint32{pickerObj}
		return m, pickerObj
	}
	// Efectivo del picker: y[20,236); viewport del scroll: y<40.
	// Fila 0 efectiva y[20,56): ended en y=50 está en el rect pero
	// FUERA del viewport (y>=40) => no selecciona.
	m, pickerObj := fabrica(t)
	enviarPanB27(t, m, "began", 60, 30)
	enviarPanB27(t, m, "ended", 60, 50)
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != -1 {
		t.Fatalf("ended fuera del viewport: comp0=%d, esperado -1", got)
	}
	// Dentro de rect efectivo ∩ viewport (y=30): selecciona fila 0.
	m2, pickerObj2 := fabrica(t)
	enviarPanB27(t, m2, "began", 60, 30)
	enviarPanB27(t, m2, "ended", 60, 30)
	if got := filaSeleccionadaB35(t, m2, pickerObj2, 0); got != 0 {
		t.Fatalf("ended dentro de rect∩viewport: comp0=%d, esperado 0", got)
	}
	t.Logf("picker-scroll: fuera-del-viewport no, dentro si")
}

// TestPintarPickerB35: filas de ambos componentes con la seleccionada
// distinguible por componente, recorte al rect (C1) y vacío sin inventos.
func TestPintarPickerB35(t *testing.T) {
	const winObj, pickerObj = 0x4014, 0x4700
	mk := func(filas []FilaPlana) JerarquiaVistas {
		return JerarquiaVistas{
			Pantalla:       [4]float32{0, 0, 260, 200},
			Ventana:        winObj,
			VentanaVisible: true,
			Vistas: []VistaPlana{
				{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 260, 200}, Nivel: 0, Subvistas: []uint32{pickerObj}},
				{Objeto: pickerObj, Clase: "UIPickerView", Rect: [4]float32{20, 10, 240, 144}, Padre: winObj, Nivel: 1, Filas: filas},
			},
		}
	}
	// anchoComp=120, altoFila=36: comp0 Dos seleccionada, comp1 Rojo
	// seleccionada; fila 4 de comp0 (y=154) fuera del rect (borde 154).
	j := mk([]FilaPlana{
		{Rect: [4]float32{20, 10, 120, 36}, Titulo: "Uno", Seccion: 0},
		{Rect: [4]float32{20, 46, 120, 36}, Titulo: "Dos", Seccion: 0, Seleccionada: true},
		{Rect: [4]float32{20, 82, 120, 36}, Titulo: "Tres", Seccion: 0},
		{Rect: [4]float32{20, 118, 120, 36}, Titulo: "Cuatro", Seccion: 0},
		{Rect: [4]float32{20, 154, 120, 36}, Titulo: "Extra", Seccion: 0},
		{Rect: [4]float32{140, 10, 120, 36}, Titulo: "Rojo", Seccion: 1, Seleccionada: true},
		{Rect: [4]float32{140, 46, 120, 36}, Titulo: "Verde", Seccion: 1},
	})
	s := &Superficie2D{Pixeles: make([]byte, 260*200*4), Ancho: 260, Alto: 200}
	PintarJerarquiaEn(s.Pixeles, 260, 200, j)
	colorSel := ColorVista2D("UIPickerView#sel", pickerObj)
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
	t.Logf("picker-pintado: sel0(22,48)=%s sel1(142,12)=%s tintaVerde=%d",
		hex102(s.Pixel(22, 48)), hex102(s.Pixel(142, 12)), tintaEn(140, 46, 260, 82))
	if got := s.Pixel(22, 48); got != colorSel {
		t.Fatalf("seleccionada comp0 (22,48) = %v, esperado fondo derivado", got)
	}
	if got := s.Pixel(142, 12); got != colorSel {
		t.Fatalf("seleccionada comp1 (142,12) = %v, esperado fondo derivado", got)
	}
	if tintaEn(140, 46, 260, 82) == 0 {
		t.Fatal("fila «Verde» sin texto pintado")
	}
	// Recorte al rect (C1): a y>=154 ningún texto ni fondo de fila.
	for y := 154; y < 200; y++ {
		for x := 20; x < 260; x++ {
			if p := s.Pixel(x, y); p == ColorTexto2D || p == colorSel {
				t.Fatalf("píxel de fila fuera del rect en (%d,%d)=%s", x, y, hex102(p))
			}
		}
	}

	// Sin componentes: sin crash ni texto inventado.
	s2 := &Superficie2D{Pixeles: make([]byte, 260*200*4), Ancho: 260, Alto: 200}
	PintarJerarquiaEn(s2.Pixeles, 260, 200, mk(nil))
	for y := 10; y < 154; y++ {
		for x := 20; x < 260; x++ {
			if s2.Pixel(x, y) == ColorTexto2D {
				t.Fatalf("texto inventado sin componentes en (%d,%d)", x, y)
			}
		}
	}
	t.Logf("picker-vacio: sin tinta inventada")
}

// TestPickerDelegateDiscriminanteB35 (C1): gesto que selecciona
// fila≠componente (fila 2, componente 1) asertando desde lo capturado
// en el callback ANTES de todo getter: R3=fila=2 y [sp]=componente=1.
// Un intercambio R3↔[sp] en producción daría R3=1/[sp]=2 y fallaría.
func TestPickerDelegateDiscriminanteB35(t *testing.T) {
	m, pickerObj := crearPickerB35(t, true, componentesB35)
	// comp1 (x[180,340)) fila2 (y[92,128)): began+ended en (200,110).
	enviarPanB27(t, m, "began", 200, 110)
	enviarPanB27(t, m, "ended", 200, 110)
	if m.Registros.R[15] != 0x7500 {
		t.Fatalf("PC=0x%X, esperado delegate 0x7500", m.Registros.R[15])
	}
	if got := m.Registros.R[3]; got != 2 {
		t.Fatalf("R3 capturado (fila) = %d, esperado 2 (swap daría 1)", got)
	}
	if got := m.Memoria.Leer32(m.Registros.R[13]); got != 1 {
		t.Fatalf("[sp] capturado (componente) = %d, esperado 1 (swap daría 2)", got)
	}
	// Recién ahora el getter confirma el estado.
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != 2 {
		t.Fatalf("getter comp1=%d, esperado 2", got)
	}
	t.Logf("picker-delegate-discriminante: R3=2 [sp]=1 sin swap")
}

// fabricaPickerRestoB35 monta un picker manual de 200pt con 3
// componentes (anchoComp=66 entero; franja resto x[218,220)).
func fabricaPickerRestoB35(t *testing.T) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	const winObj, pickerObj = 0x8000, 0x4700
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
	m.HLE.Instancias[pickerObj] = "UIPickerView"
	m.HLE.Vistas[pickerObj] = &VistaUI{Objeto: pickerObj, Clase: "UIPickerView", Rect: [4]float32{20, 20, 200, 180},
		Padre: winObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1,
		PickerComponentes: [][]string{
			{"Uno", "Dos", "Tres"},
			{"Rojo", "Verde", "Azul"},
			{"Sol", "Luna", "Estrella"},
		}, PickerSeleccion: []int{-1, -1, -1}}
	m.HLE.Vistas[winObj].Subvistas = []uint32{pickerObj}
	return m, pickerObj
}

// TestPickerRestoCruzadoB35 (C2a+C2b): (a) la franja resto sin
// componente completo no selecciona al tocar en ella; (b) el gesto
// cruzado began-en-comp0 → ended-en-comp1(fila2) selecciona en el
// componente del ENDED con su fila (capturada R3=2/[sp]=1).
func TestPickerRestoCruzadoB35(t *testing.T) {
	// (a) Franja resto x[218,220) en el fixture de 200pt/3 comp.
	m, pickerObj := fabricaPickerRestoB35(t)
	enviarPanB27(t, m, "began", 219, 50)
	enviarPanB27(t, m, "ended", 219, 50)
	for c := 0; c < 3; c++ {
		if got := filaSeleccionadaB35(t, m, pickerObj, c); got != -1 {
			t.Fatalf("franja resto: comp%d=%d, esperado -1 (sin componente)", c, got)
		}
	}
	// Control positivo en la misma máquina: comp2 fila0 sí selecciona.
	enviarPanB27(t, m, "began", 160, 30)
	enviarPanB27(t, m, "ended", 160, 30)
	if got := filaSeleccionadaB35(t, m, pickerObj, 2); got != 0 {
		t.Fatalf("control positivo comp2: %d, esperado 0", got)
	}

	// (b) Cruzado con delegate: began comp0 (60,30) → ended comp1
	// fila2 (200,110): aplica el ended (comp1=2), con args capturados.
	m2, p2 := crearPickerB35(t, true, componentesB35)
	enviarPanB27(t, m2, "began", 60, 30)
	enviarPanB27(t, m2, "ended", 200, 110)
	if m2.Registros.R[15] != 0x7500 {
		t.Fatalf("cruzado: PC=0x%X, esperado delegate 0x7500", m2.Registros.R[15])
	}
	if got := m2.Registros.R[3]; got != 2 {
		t.Fatalf("cruzado: R3 (fila del ended) = %d, esperado 2", got)
	}
	if got := m2.Memoria.Leer32(m2.Registros.R[13]); got != 1 {
		t.Fatalf("cruzado: [sp] (componente del ended) = %d, esperado 1", got)
	}
	if got := filaSeleccionadaB35(t, m2, p2, 1); got != 2 {
		t.Fatalf("cruzado: comp1=%d, esperado 2", got)
	}
	if got := filaSeleccionadaB35(t, m2, p2, 0); got != -1 {
		t.Fatalf("cruzado contaminó comp0: %d, esperado -1", got)
	}
	t.Logf("picker-resto-cruzado: franja sin componente, cruzado por ended")
}

// TestPintarPickerRealB35 (C2c): pintado vía el contrato REAL
// (InstantaneaVistas desde el modelo, RenderizarVistas): la
// seleccionada de cada componente aparece en su píxel efectivo y la
// franja resto no pinta título de celda alguna.
func TestPintarPickerRealB35(t *testing.T) {
	m, pickerObj := fabricaPickerRestoB35(t)
	vista := m.HLE.Vistas[pickerObj]
	vista.PickerSeleccion = []int{1, -1, 0}
	s := m.HLE.RenderizarVistas()
	colorSel := ColorVista2D("UIPickerView#sel", pickerObj)
	colorPista := ColorVista2D("UIPickerView", pickerObj)
	t.Logf("picker-real: sel0(22,58)=%s sel2(154,22)=%s resto(219,30)=%s",
		hex102(s.Pixel(22, 58)), hex102(s.Pixel(154, 22)), hex102(s.Pixel(219, 30)))
	// comp0 fila1 seleccionada: celda (20,56,66,36).
	if got := s.Pixel(22, 58); got != colorSel {
		t.Fatalf("seleccionada comp0 (22,58) = %v, esperado fondo derivado", got)
	}
	// comp2 fila0 seleccionada: celda (152,20,66,36).
	if got := s.Pixel(154, 22); got != colorSel {
		t.Fatalf("seleccionada comp2 (154,22) = %v, esperado fondo derivado", got)
	}
	// Franja resto x[218,220): jamás título ni fondo de celda seleccionada.
	for y := 20; y < 200; y++ {
		for x := 218; x < 220; x++ {
			if p := s.Pixel(x, y); p == ColorTexto2D || p == colorSel {
				t.Fatalf("franja resto con tinta de celda en (%d,%d)=%s", x, y, hex102(p))
			}
		}
	}
	if got := s.Pixel(219, 30); got != colorPista {
		t.Fatalf("franja resto (219,30) = %v, esperado fondo de pista", got)
	}
}
