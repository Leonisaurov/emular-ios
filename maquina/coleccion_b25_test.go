package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearColeccionB25 monta por dispatch real una colección (0,0,320,240)
// con los títulos dados vía setCellTitles: (simplificación declarada,
// sin dataSource). 320/80 = 4 columnas.
func crearColeccionB25(t *testing.T, conDelegate bool, titulos []string) (*Maquina, uint32) {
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
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1}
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
		const dirPila = 0x9600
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
	m.Memoria.Escribir32(scratch+4, math.Float32bits(240))
	enviarMensajeHLE(t, m, colObj, "initWithFrame:", 0, 0, scratch)
	m.HLE.Vistas[colObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{colObj}

	objs := make([]uint32, 0, len(titulos))
	for i, titulo := range titulos {
		objs = append(objs, nsDe(titulo, 0x9200+uint32(i)*0x100))
	}
	enviarMensajeHLE(t, m, colObj, "setCellTitles:", arrayDe(objs), 0, 0)

	if conDelegate {
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		enviarMensajeHLE(t, m, colObj, "setDelegate:", m.Registros.R[0], 0, 0)
	}
	return m, colObj
}

var titulosSeisB25 = []string{"Uno", "Dos", "Tres", "Cuatro", "Cinco", "Seis"}

// TestColeccionDispatchB25: registro, selección en item concreto con
// IndexPath (0,item) capturado en R3 del delegate y vía getter, toque
// fuera de celdas sin cambio y sin delegate sin despacho.
func TestColeccionDispatchB25(t *testing.T) {
	m, colObj := crearColeccionB25(t, true, titulosSeisB25)
	vista := m.HLE.Vistas[colObj]
	if len(vista.ColeccionTitulos) != 6 || vista.ColeccionTitulos[1] != "Dos" {
		t.Fatalf("setCellTitles: títulos = %v", vista.ColeccionTitulos)
	}
	enviarMensajeHLE(t, m, colObj, "indexPathForSelectedItem", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("sin selección inicial, indexPathForSelectedItem = 0x%X, esperado 0", m.Registros.R[0])
	}

	// Item 5 = fila 1, columna 1: rect x[80,160) y[80,160).
	tocarB15(t, m, 120, 120)
	if vista.ColeccionSelItem != 5 {
		t.Fatalf("toque al item 5: selección = %d", vista.ColeccionSelItem)
	}
	if m.Registros.R[15] != 0x7250 {
		t.Fatalf("delegate no despachado: PC=0x%X, esperado 0x7250", m.Registros.R[15])
	}
	// El IndexPath REAL que recibió el IMP del delegate va en R3
	// (antes de llamar a ningún getter): sección/fila desde ese objeto.
	ipR3 := m.Registros.R[3]
	if ipR3 == 0 {
		t.Fatal("R3 del delegate es nil tras el toque")
	}
	enviarMensajeHLE(t, m, ipR3, "section", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("section del R3 del delegate = %d, esperado 0", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, ipR3, "row", 0, 0, 0)
	if m.Registros.R[0] != 5 {
		t.Fatalf("row del R3 del delegate = %d, esperado 5", m.Registros.R[0])
	}
	// Y el getter devuelve el mismo (0,5).
	enviarMensajeHLE(t, m, colObj, "indexPathForSelectedItem", 0, 0, 0)
	ip := m.Registros.R[0]
	if ip == 0 || m.HLE.IndexPaths[ip].Seccion != 0 || m.HLE.IndexPaths[ip].Fila != 5 {
		t.Fatalf("getter indexPathForSelectedItem = 0x%X (%+v)", ip, m.HLE.IndexPaths[ip])
	}
	t.Logf("coleccion: sel=5 delegate PC=0x%X R3=(0,5)", m.Registros.R[15])

	// Fuera de celdas (y=200: fila 2 no existe con 6 títulos): sin cambio.
	m2, colObj2 := crearColeccionB25(t, true, titulosSeisB25)
	tocarB15(t, m2, 120, 200)
	if m2.HLE.Vistas[colObj2].ColeccionSelItem != -1 {
		t.Fatalf("toque fuera de celdas cambió la selección a %d", m2.HLE.Vistas[colObj2].ColeccionSelItem)
	}
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("toque fuera de celdas no llegó a la vista: PC=0x%X", m2.Registros.R[15])
	}

	// Sin delegate: selecciona igual, sin despacho ni crash.
	m3, colObj3 := crearColeccionB25(t, false, titulosSeisB25)
	eventosAntes := m3.HLE.EventosBucle
	tocarB15(t, m3, 40, 40)
	if m3.HLE.Vistas[colObj3].ColeccionSelItem != 0 {
		t.Fatalf("sin delegate: selección = %d, esperado 0", m3.HLE.Vistas[colObj3].ColeccionSelItem)
	}
	if m3.Registros.R[15] == 0x7250 || m3.HLE.EventosBucle != eventosAntes {
		t.Fatalf("sin delegate hubo despacho: PC=0x%X eventos=%d", m3.Registros.R[15], m3.HLE.EventosBucle)
	}

	// Colección vacía: sin crash y sin selección.
	m4, colObj4 := crearColeccionB25(t, true, nil)
	tocarB15(t, m4, 120, 120)
	if m4.HLE.Vistas[colObj4].ColeccionSelItem != -1 {
		t.Fatalf("colección vacía seleccionó el item %d", m4.HLE.Vistas[colObj4].ColeccionSelItem)
	}
	if m4.Registros.R[15] != 0x7100 {
		t.Fatalf("colección vacía: el toque no llegó a la vista: PC=0x%X", m4.Registros.R[15])
	}
}

// fabricaColeccionScrollB25 monta ventana + scroll (0,0,320,240) con
// offset (0,30) + colección hija en contenido (0,50,320,240) con 12
// títulos (3 filas de 4).
func fabricaColeccionScrollB25(t *testing.T) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	const winObj, scrObj, colObj = 0x8000, 0x4300, 0x4400
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}
	m.HLE.Instancias[scrObj] = "UIScrollView"
	m.HLE.Vistas[scrObj] = &VistaUI{Objeto: scrObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 320, 240},
		Padre: winObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1,
		ContentAncho: 400, ContentAlto: 400, ContentOffsetX: 0, ContentOffsetY: 30}
	m.HLE.Vistas[winObj].Subvistas = []uint32{scrObj}
	m.HLE.Instancias[colObj] = "UICollectionView"
	titulos := make([]string, 12)
	for i := range titulos {
		titulos[i] = "Celda"
	}
	m.HLE.Vistas[colObj] = &VistaUI{Objeto: colObj, Clase: "UICollectionView", Rect: [4]float32{0, 50, 320, 240},
		Padre: scrObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1,
		ColeccionTitulos: titulos}
	m.HLE.Vistas[scrObj].Subvistas = []uint32{colObj}
	return m, colObj
}

// TestColeccionEnScrollAncestroB25: con scroll ancestro descontado, la
// celda desplazada es seleccionable sólo en su posición efectiva
// dentro del viewport (como B13/B16 en la tabla).
func TestColeccionEnScrollAncestroB25(t *testing.T) {
	// Efectivo de la colección: (0,20,320,240); filas efectivas
	// y=20..100, 100..180, 180..260. Viewport del scroll: y<240.
	m, colObj := fabricaColeccionScrollB25(t)
	tocarB15(t, m, 120, 140) // fila 1 efectiva, columna 1 -> item 5
	if m.HLE.Vistas[colObj].ColeccionSelItem != 5 {
		t.Fatalf("toque efectivo dentro del viewport: selección=%d, esperado 5", m.HLE.Vistas[colObj].ColeccionSelItem)
	}
	m2, colObj2 := fabricaColeccionScrollB25(t)
	tocarB15(t, m2, 120, 250) // fila 2 efectiva (item 9) pero fuera del viewport
	if m2.HLE.Vistas[colObj2].ColeccionSelItem != -1 {
		t.Fatalf("toque fuera del viewport seleccionó el item %d", m2.HLE.Vistas[colObj2].ColeccionSelItem)
	}
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("toque fuera del viewport no llegó a la vista: PC=0x%X", m2.Registros.R[15])
	}
	t.Logf("coleccion-scroll: dentro=5 fuera=viewport-bloqueado")
}

// TestPintarColeccionB25: texto centrado de dos celdas, seleccionada
// distinguible, recorte al rect (C1) y colección vacía sin texto.
func TestPintarColeccionB25(t *testing.T) {
	const winObj, colObj = 0x4014, 0x4400
	mk := func(filas []FilaPlana) JerarquiaVistas {
		return JerarquiaVistas{
			Pantalla:       [4]float32{0, 0, 240, 320},
			Ventana:        winObj,
			VentanaVisible: true,
			Vistas: []VistaPlana{
				{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 240, 320}, Nivel: 0, Subvistas: []uint32{colObj}},
				{Objeto: colObj, Clase: "UICollectionView", Rect: [4]float32{20, 10, 240, 100}, Padre: winObj, Nivel: 1, Filas: filas},
			},
		}
	}
	// 3 columnas de 80: Uno(20,10), Dos(100,10,sel), Tres(180,10),
	// Cuatro(20,90) y Cinco(100,90) desbordan el alto del rect (110).
	j := mk([]FilaPlana{
		{Rect: [4]float32{20, 10, 80, 80}, Titulo: "Uno"},
		{Rect: [4]float32{100, 10, 80, 80}, Titulo: "Dos", Seleccionada: true},
		{Rect: [4]float32{180, 10, 80, 80}, Titulo: "Tres"},
		{Rect: [4]float32{20, 90, 80, 80}, Titulo: "Cuatro"},
		{Rect: [4]float32{100, 90, 80, 80}, Titulo: "Cinco"},
	})
	s := &Superficie2D{Pixeles: make([]byte, 240*320*4), Ancho: 240, Alto: 320}
	PintarJerarquiaEn(s.Pixeles, 240, 320, j)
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
	tintaUno, tintaTres := tintaEn(20, 10, 100, 90), tintaEn(180, 10, 260, 90)
	t.Logf("coleccion-pintado: tintaUno=%d tintaTres=%d sel(102,12)=%s", tintaUno, tintaTres, hex102(s.Pixel(102, 12)))
	if tintaUno == 0 {
		t.Fatal("celda «Uno» sin texto pintado")
	}
	if tintaTres == 0 {
		t.Fatal("celda «Tres» sin texto pintado")
	}
	if got := s.Pixel(102, 12); got != colorSel {
		t.Fatalf("celda seleccionada (102,12) = %v, esperado %v", got, colorSel)
	}
	// Recorte al rect (C1): a y>=110 ningún texto ni fondo de celda.
	for y := 110; y < 200; y++ {
		for x := 20; x < 260; x++ {
			if p := s.Pixel(x, y); p == ColorTexto2D || p == colorSel {
				t.Fatalf("píxel de celda fuera del rect en (%d,%d)=%s", x, y, hex102(p))
			}
		}
	}

	// Vacía: sólo el fondo de la colección, sin texto inventado.
	s2 := &Superficie2D{Pixeles: make([]byte, 240*320*4), Ancho: 240, Alto: 320}
	PintarJerarquiaEn(s2.Pixeles, 240, 320, mk(nil))
	for y := 10; y < 110; y++ {
		for x := 20; x < 260; x++ {
			if s2.Pixel(x, y) == ColorTexto2D {
				t.Fatalf("texto inventado en colección vacía en (%d,%d)", x, y)
			}
		}
	}
}
