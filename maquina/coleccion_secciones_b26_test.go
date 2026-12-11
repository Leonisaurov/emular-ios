package maquina

import (
	"math"
	"testing"

	"nucleo/core"
	"nucleo/loader"
)

// seccionesB26 es el reparto de prueba (4 columnas a 320/80): sec0
// llena su fila, sec1 deja relleno tras sus 2 celdas, sec2 ocupa dos
// filas (la segunda a medias). Filas globales: sec0=0, sec1=1,
// sec2=2..3.
var seccionesB26 = [][]string{
	{"Uno", "Dos", "Tres", "Cuatro"},
	{"Cinco", "Seis"},
	{"Siete", "Ocho", "Nueve", "Diez", "Once"},
}

// crearColeccionSeccionesB26 monta por dispatch real una colección
// (0,0,320,320) con las secciones dadas vía setCellSections:
// (simplificación declarada, sin dataSource) y delegate registrado.
func crearColeccionSeccionesB26(t *testing.T, secciones [][]string) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UICollectionView"
	m.HLE.Clases[0x6002] = "NSArray"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoColeccion"
	m.HLE.Metodos["DelegadoColeccion"] = map[string]uint32{"collectionView:didSelectItemAtIndexPath:": 0x7250}
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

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
	colObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(320))
	enviarMensajeHLE(t, m, colObj, "initWithFrame:", 0, 0, scratch)
	m.HLE.Vistas[colObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{colObj}

	externas := make([]uint32, 0, len(secciones))
	for si, sec := range secciones {
		internas := make([]uint32, 0, len(sec))
		for i, titulo := range sec {
			internas = append(internas, nsDe(titulo, 0x9200+uint32(si*8+i)*0x100))
		}
		externas = append(externas, arrayDe(internas))
	}
	enviarMensajeHLE(t, m, colObj, "setCellSections:", arrayDe(externas), 0, 0)

	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	enviarMensajeHLE(t, m, colObj, "setDelegate:", m.Registros.R[0], 0, 0)
	return m, colObj
}

// TestColeccionSeccionesDispatchB26: registro multi-sección y
// selección en sección 2 con IndexPath correcto capturado en R3
// (section/row/item coherentes) antes del getter; hueco tras la
// última celda de una sección y fuera de toda sección sin selección.
func TestColeccionSeccionesDispatchB26(t *testing.T) {
	m, colObj := crearColeccionSeccionesB26(t, seccionesB26)
	vista := m.HLE.Vistas[colObj]
	if !vista.ColeccionMulti || len(vista.ColeccionSecciones) != 3 {
		t.Fatalf("secciones = %v multi=%v", vista.ColeccionSecciones, vista.ColeccionMulti)
	}
	if len(vista.ColeccionTitulos) != 4 || vista.ColeccionTitulos[0] != "Uno" {
		t.Fatalf("compat ColeccionTitulos = %v, esperado la sección 0", vista.ColeccionTitulos)
	}

	// «Once»: sección 2, item 4 -> fila global 3, columna 0.
	tocarB15(t, m, 40, 280)
	if vista.ColeccionSelSec != 2 || vista.ColeccionSelItem != 4 {
		t.Fatalf("selección sec2/item4 = %d/%d", vista.ColeccionSelSec, vista.ColeccionSelItem)
	}
	if m.Registros.R[15] != 0x7250 {
		t.Fatalf("delegate no despachado: PC=0x%X, esperado 0x7250", m.Registros.R[15])
	}
	// IndexPath REAL en R3 del delegate, antes de llamar al getter.
	ipR3 := m.Registros.R[3]
	if ipR3 == 0 {
		t.Fatal("R3 del delegate es nil tras el toque")
	}
	enviarMensajeHLE(t, m, ipR3, "section", 0, 0, 0)
	if m.Registros.R[0] != 2 {
		t.Fatalf("section del R3 = %d, esperado 2", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, ipR3, "row", 0, 0, 0)
	if m.Registros.R[0] != 4 {
		t.Fatalf("row del R3 = %d, esperado 4", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, ipR3, "item", 0, 0, 0)
	if m.Registros.R[0] != 4 {
		t.Fatalf("item del R3 = %d, esperado 4 (section/row/item = 2/4/4)", m.Registros.R[0])
	}
	t.Logf("coleccion-secciones: sel=(2,4) delegate PC=0x%X R3=(2,4,4)", m.Registros.R[15])

	// Y el getter devuelve el mismo (2,4).
	enviarMensajeHLE(t, m, colObj, "indexPathForSelectedItem", 0, 0, 0)
	ip := m.Registros.R[0]
	if ip == 0 || m.HLE.IndexPaths[ip].Seccion != 2 || m.HLE.IndexPaths[ip].Fila != 4 {
		t.Fatalf("getter = 0x%X (%+v), esperado IndexPath (2,4)", ip, m.HLE.IndexPaths[ip])
	}

	// Hueco tras la última celda de la sección 1 (fila 1, col 3):
	// sin selección y el toque llega a la vista.
	m2, colObj2 := crearColeccionSeccionesB26(t, seccionesB26)
	tocarB15(t, m2, 280, 120)
	if m2.HLE.Vistas[colObj2].ColeccionSelItem != -1 {
		t.Fatalf("hueco entre secciones seleccionó el item %d", m2.HLE.Vistas[colObj2].ColeccionSelItem)
	}
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("toque en hueco no llegó a la vista: PC=0x%X", m2.Registros.R[15])
	}

	// Sin secciones (array exterior vacío): sin crash ni selección.
	m3, colObj3 := crearColeccionSeccionesB26(t, nil)
	if len(m3.HLE.Vistas[colObj3].ColeccionSecciones) != 0 {
		t.Fatalf("vacía: secciones = %v", m3.HLE.Vistas[colObj3].ColeccionSecciones)
	}
	tocarB15(t, m3, 120, 120)
	if m3.HLE.Vistas[colObj3].ColeccionSelItem != -1 {
		t.Fatalf("sin secciones seleccionó el item %d", m3.HLE.Vistas[colObj3].ColeccionSelItem)
	}
}

// TestColeccionSeccionesScrollB26: la selección multi-sección descuenta
// también el offset del scroll ancestro (B13/B25).
func TestColeccionSeccionesScrollB26(t *testing.T) {
	m, colObj := fabricaColeccionScrollB25(t)
	vista := m.HLE.Vistas[colObj]
	vista.ColeccionMulti = true
	vista.ColeccionSecciones = [][]string{
		{"Uno", "Dos", "Tres", "Cuatro"},
		{"Cinco", "Seis", "Siete", "Ocho"},
	}
	vista.ColeccionTitulos = vista.ColeccionSecciones[0]
	// Efectivo de la colección: (0,20,...); fila global 1 = sección 1.
	tocarB15(t, m, 120, 140)
	if vista.ColeccionSelSec != 1 || vista.ColeccionSelItem != 1 {
		t.Fatalf("scroll multi: selección=(%d,%d), esperado (1,1)", vista.ColeccionSelSec, vista.ColeccionSelItem)
	}
	t.Logf("coleccion-secciones-scroll: sel=(1,1)")
}

// TestPintarColeccionSeccionesB26: celdas de cada sección en la rejilla
// derivada; la seleccionada (sección 1) distinguible; recorte al rect
// con la última sección parcialmente fuera; vacía sin texto.
func TestPintarColeccionSeccionesB26(t *testing.T) {
	const winObj, colObj = 0x4014, 0x4400
	mk := func(filas []FilaPlana) JerarquiaVistas {
		return JerarquiaVistas{
			Pantalla:       [4]float32{0, 0, 260, 340},
			Ventana:        winObj,
			VentanaVisible: true,
			Vistas: []VistaPlana{
				{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 260, 340}, Nivel: 0, Subvistas: []uint32{colObj}},
				{Objeto: colObj, Clase: "UICollectionView", Rect: [4]float32{20, 10, 240, 300}, Padre: winObj, Nivel: 1, Filas: filas},
			},
		}
	}
	// 3 columnas: sec0 Uno/Dos (fila 0); sec1 Tres..Seis (filas 1-2,
	// Seis seleccionada en fila 2 col 0); sec2 Siete (fila 3, se sale
	// del rect por abajo: borde en y=310).
	j := mk([]FilaPlana{
		{Rect: [4]float32{20, 10, 80, 80}, Titulo: "Uno", Seccion: 0},
		{Rect: [4]float32{100, 10, 80, 80}, Titulo: "Dos", Seccion: 0},
		{Rect: [4]float32{20, 90, 80, 80}, Titulo: "Tres", Seccion: 1},
		{Rect: [4]float32{100, 90, 80, 80}, Titulo: "Cuatro", Seccion: 1},
		{Rect: [4]float32{180, 90, 80, 80}, Titulo: "Cinco", Seccion: 1},
		{Rect: [4]float32{20, 170, 80, 80}, Titulo: "Seis", Seccion: 1, Seleccionada: true},
		{Rect: [4]float32{20, 250, 80, 80}, Titulo: "Siete", Seccion: 2},
	})
	s := &Superficie2D{Pixeles: make([]byte, 260*340*4), Ancho: 260, Alto: 340}
	PintarJerarquiaEn(s.Pixeles, 260, 340, j)
	colorSel := ColorVista2D("UICollectionView#sel", colObj)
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
	tintaUno := tintaEn(20, 10, 100, 90)
	tintaCinco := tintaEn(180, 90, 260, 170)
	tintaSiete := tintaEn(20, 250, 100, 310)
	t.Logf("coleccion-secciones-pintado: tintaUno=%d tintaCinco=%d tintaSiete=%d sel(22,172)=%s",
		tintaUno, tintaCinco, tintaSiete, hex102(s.Pixel(22, 172)))
	if tintaUno == 0 {
		t.Fatal("sección 0: «Uno» sin texto pintado")
	}
	if tintaCinco == 0 {
		t.Fatal("sección 1: «Cinco» sin texto pintado")
	}
	if tintaSiete == 0 {
		t.Fatal("sección 2: «Siete» sin texto en la parte visible de su celda")
	}
	if got := s.Pixel(22, 172); got != colorSel {
		t.Fatalf("seleccionada de sección 1 (22,172) = %v, esperado %v", got, colorSel)
	}
	// Recorte al rect (C1): a y>=310 ningún texto ni fondo de celda.
	for y := 310; y < 340; y++ {
		for x := 20; x < 260; x++ {
			if p := s.Pixel(x, y); p == ColorTexto2D || p == colorSel {
				t.Fatalf("píxel de celda fuera del rect en (%d,%d)=%s", x, y, hex102(p))
			}
		}
	}

	// Sin secciones: sólo el fondo, sin texto inventado.
	s2 := &Superficie2D{Pixeles: make([]byte, 260*340*4), Ancho: 260, Alto: 340}
	PintarJerarquiaEn(s2.Pixeles, 260, 340, mk(nil))
	for y := 10; y < 310; y++ {
		for x := 20; x < 260; x++ {
			if s2.Pixel(x, y) == ColorTexto2D {
				t.Fatalf("texto inventado sin secciones en (%d,%d)", x, y)
			}
		}
	}
}

// TestColeccionSeccionesPreservaTrasHuecoB26 (C1): tras seleccionar una
// celda válida, tocar el relleno tras la última celda de una sección
// (y el relleno bajo la última celda de la última) NO cambia la
// selección previa: el getter sigue devolviendo (2,2).
func TestColeccionSeccionesPreservaTrasHuecoB26(t *testing.T) {
	m, colObj := crearColeccionSeccionesB26(t, seccionesB26)
	vista := m.HLE.Vistas[colObj]
	cerrarEvento := func() { m.atenderSVC(core.SvcEventoFin) }

	// Celda válida: «Nueve» = sección 2, item 2 (fila global 2, col 2).
	tocarB15(t, m, 200, 200)
	if vista.ColeccionSelSec != 2 || vista.ColeccionSelItem != 2 {
		t.Fatalf("selección inicial = (%d,%d), esperado (2,2)", vista.ColeccionSelSec, vista.ColeccionSelItem)
	}
	cerrarEvento()

	// Relleno tras «Seis» (sección 1, fila 1 col 3): sin cambio.
	tocarB15(t, m, 280, 120)
	if vista.ColeccionSelSec != 2 || vista.ColeccionSelItem != 2 {
		t.Fatalf("tras el hueco: selección = (%d,%d), esperado (2,2) intacta", vista.ColeccionSelSec, vista.ColeccionSelItem)
	}
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("toque en hueco no llegó a la vista: PC=0x%X", m.Registros.R[15])
	}
	cerrarEvento()

	// Relleno bajo «Once» (fila global 3, col 1: item 5 no existe en
	// la sección 2): sin cambio tampoco.
	tocarB15(t, m, 120, 300)
	if vista.ColeccionSelSec != 2 || vista.ColeccionSelItem != 2 {
		t.Fatalf("tras el relleno final: selección = (%d,%d), esperado (2,2) intacta", vista.ColeccionSelSec, vista.ColeccionSelItem)
	}
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("toque bajo la última celda no llegó a la vista: PC=0x%X", m.Registros.R[15])
	}

	// El getter confirma (2,2) al final de la secuencia.
	enviarMensajeHLE(t, m, colObj, "indexPathForSelectedItem", 0, 0, 0)
	ip := m.Registros.R[0]
	if ip == 0 || m.HLE.IndexPaths[ip].Seccion != 2 || m.HLE.IndexPaths[ip].Fila != 2 {
		t.Fatalf("getter tras huecos = 0x%X (%+v), esperado (2,2)", ip, m.HLE.IndexPaths[ip])
	}
	t.Logf("coleccion-secciones-preserva: (2,2) intacta tras hueco y relleno final")
}

// TestColeccionSeccionesScrollEjecutadoB26 (C2): con scroll ancestro
// (offset 30), (a) el toque en posición efectiva fuera del viewport
// no selecciona y conserva la previa; (b) el pintado multi vía
// InstantaneaVistas REAL (RenderizarVistas) coloca la celda en su
// posición efectiva desplazada y nada se pinta fuera del viewport.
func TestColeccionSeccionesScrollEjecutadoB26(t *testing.T) {
	m, colObj := fabricaColeccionScrollB25(t)
	vista := m.HLE.Vistas[colObj]
	vista.ColeccionMulti = true
	vista.ColeccionSecciones = seccionesB26
	vista.ColeccionTitulos = seccionesB26[0]
	cerrarEvento := func() { m.atenderSVC(core.SvcEventoFin) }

	// (a) Primero una celda válida dentro del viewport: «Seis» =
	// sección 1, item 1 (efectivo: fila global 1 desde y=20).
	tocarB15(t, m, 120, 140)
	if vista.ColeccionSelSec != 1 || vista.ColeccionSelItem != 1 {
		t.Fatalf("dentro del viewport: selección=(%d,%d), esperado (1,1)", vista.ColeccionSelSec, vista.ColeccionSelItem)
	}
	cerrarEvento()

	// Fuera del viewport: «Ocho» (sección 2, item 1) tiene su
	// posición efectiva en y[180,260); el punto (120,250) cae en esa
	// celda pero fuera del viewport del scroll (y<240): no selecciona
	// y la previa (1,1) se conserva.
	tocarB15(t, m, 120, 250)
	if vista.ColeccionSelSec != 1 || vista.ColeccionSelItem != 1 {
		t.Fatalf("fuera del viewport: selección=(%d,%d), esperado (1,1) conservada", vista.ColeccionSelSec, vista.ColeccionSelItem)
	}
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("fuera del viewport: el toque no llegó a la vista: PC=0x%X", m.Registros.R[15])
	}

	// (b) Pintado real: la seleccionada (1,1) se pinta en su posición
	// efectiva (80,100,80,80); barrido sin nada bajo y>=240.
	s := m.HLE.RenderizarVistas()
	colorSel := ColorVista2D("UICollectionView#sel", colObj)
	t.Logf("coleccion-secciones-scroll-pintado: sel(82,102)=%s sobre(82,10)=%s",
		hex102(s.Pixel(82, 102)), hex102(s.Pixel(82, 10)))
	if got := s.Pixel(82, 102); got != colorSel {
		t.Fatalf("pintado real: celda (1,1) en su posición efectiva (82,102) = %v, esperado fondo de seleccionada", got)
	}
	// Sobre la colección efectiva (y<20) no hay celda alguna: manda el
	// fondo del scroll.
	if got := s.Pixel(82, 10); got == colorSel {
		t.Fatal("pintado real: fondo de celda sobre la posición efectiva de la colección")
	}
	// Texto de la sección 0 en su fila efectiva (y 20..100).
	tintaSec0 := 0
	for y := 20; y < 100; y++ {
		for x := 0; x < 320; x++ {
			if s.Pixel(x, y) == ColorTexto2D {
				tintaSec0++
			}
		}
	}
	if tintaSec0 == 0 {
		t.Fatal("pintado real: la fila efectiva de la sección 0 no tiene texto")
	}
	// Barrido fuera del viewport: ni texto ni fondo de seleccionada.
	for y := 240; y < 480; y++ {
		for x := 0; x < 320; x++ {
			if p := s.Pixel(x, y); p == ColorTexto2D || p == colorSel {
				t.Fatalf("pintado fuera del viewport en (%d,%d)=%s", x, y, hex102(p))
			}
		}
	}
	t.Logf("coleccion-secciones-scroll-ejecutado: conserva (1,1), pinta desplazado sin salir del viewport")
}
