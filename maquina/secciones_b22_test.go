package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearTablaSeccionesB22 monta por dispatch real una tabla (0,0,320,300)
// con 3 secciones (Frutas: Uno/Dos, Verduras: Tres/Cuatro, sin cabecera
// declarada para la tercera: Cinco) y delegate registrado.
func crearTablaSeccionesB22(t *testing.T) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UITableView"
	m.HLE.Clases[0x6002] = "NSArray"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoTabla"
	m.HLE.Metodos["DelegadoTabla"] = map[string]uint32{"tableView:didSelectRowAtIndexPath:": 0x7200}
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1}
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
		const dirPila = 0x9400
		// arrayWithObjects: r2/r3 son los dos primeros; el resto va por
		// pila desde dirPila, terminado en nil.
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
	tablaObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(300))
	enviarMensajeHLE(t, m, tablaObj, "initWithFrame:", 0, 0, scratch)
	m.HLE.Vistas[tablaObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{tablaObj}

	sec0 := arrayDe([]uint32{nsDe("Uno", 0x9200), nsDe("Dos", 0x9300)})
	sec1 := arrayDe([]uint32{nsDe("Tres", 0x9200), nsDe("Cuatro", 0x9300)})
	sec2 := arrayDe([]uint32{nsDe("Cinco", 0x9200)})
	outer := arrayDe([]uint32{sec0, sec1, sec2})
	enviarMensajeHLE(t, m, tablaObj, "setSections:", outer, 0, 0)
	headers := arrayDe([]uint32{nsDe("Frutas", 0x9200), nsDe("Verduras", 0x9300)})
	enviarMensajeHLE(t, m, tablaObj, "setSectionHeaders:", headers, 0, 0)

	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	enviarMensajeHLE(t, m, tablaObj, "setDelegate:", m.Registros.R[0], 0, 0)
	return m, tablaObj
}

// TestTablaSeccionesDispatchB22: registro multi-sección y selección en
// sección 2 con IndexPath correcto (getter y delegate); cabecera no
// selecciona; tabla vacía no rompe nada.
func TestTablaSeccionesDispatchB22(t *testing.T) {
	m, tablaObj := crearTablaSeccionesB22(t)
	vista := m.HLE.Vistas[tablaObj]
	if !vista.TablaMulti || len(vista.TablaSecciones) != 3 {
		t.Fatalf("secciones = %+v multi=%v", vista.TablaSecciones, vista.TablaMulti)
	}
	if vista.TablaSecciones[0].Titulo != "Frutas" || vista.TablaSecciones[1].Titulo != "Verduras" || vista.TablaSecciones[2].Titulo != "" {
		t.Fatalf("cabeceras = %q/%q/%q", vista.TablaSecciones[0].Titulo, vista.TablaSecciones[1].Titulo, vista.TablaSecciones[2].Titulo)
	}
	if len(vista.TablaFilas) != 2 || vista.TablaFilas[0] != "Uno" {
		t.Fatalf("compat TablaFilas = %v", vista.TablaFilas)
	}

	// Layout: sec0 hdr 0..28, Uno 28..72, Dos 72..116; sec1 hdr 116..144,
	// Tres 144..188, Cuatro 188..232; sec2 hdr 232..260, Cinco 260..304.
	tocarB15(t, m, 50, 270)
	if vista.TablaSelSec != 2 || vista.TablaSelFila != 0 {
		t.Fatalf("selección sec2/fila0 = %d/%d", vista.TablaSelSec, vista.TablaSelFila)
	}
	if m.Registros.R[15] != 0x7200 {
		t.Fatalf("delegate no despachado: PC=0x%X, esperado 0x7200", m.Registros.R[15])
	}
	// El IndexPath REAL que recibió el IMP del delegate va en R3 (antes
	// de llamar a ningún getter): sección/fila desde ese mismo objeto.
	ipR3 := m.Registros.R[3]
	if ipR3 == 0 {
		t.Fatal("R3 del delegate es nil tras el toque")
	}
	enviarMensajeHLE(t, m, ipR3, "section", 0, 0, 0)
	if m.Registros.R[0] != 2 {
		t.Fatalf("section del R3 del delegate = %d, esperado 2", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, ipR3, "row", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("row del R3 del delegate = %d, esperado 0", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, tablaObj, "indexPathForSelectedRow", 0, 0, 0)
	ip := m.Registros.R[0]
	if ip == 0 {
		t.Fatal("indexPathForSelectedRow devolvió nil tras seleccionar")
	}
	enviarMensajeHLE(t, m, ip, "section", 0, 0, 0)
	if m.Registros.R[0] != 2 {
		t.Fatalf("section del IndexPath = %d, esperado 2", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, ip, "row", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("row del IndexPath = %d, esperado 0", m.Registros.R[0])
	}
	t.Logf("secciones: sel=(2,0) delegate PC=0x%X", m.Registros.R[15])

	// Toque en cabecera de sección 1 (y=120): no selecciona ni consume.
	m2, tablaObj2 := crearTablaSeccionesB22(t)
	tocarB15(t, m2, 50, 120)
	if m2.HLE.Vistas[tablaObj2].TablaSelFila != -1 {
		t.Fatalf("la cabecera seleccionó la fila %d", m2.HLE.Vistas[tablaObj2].TablaSelFila)
	}
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("toque en cabecera no llegó a la vista: PC=0x%X", m2.Registros.R[15])
	}

	// Vacía: setSections: con array vacío no rompe ni selecciona.
	m3, tablaObj3 := crearTablaSeccionesB22(t)
	const dirPila = 0x9400
	m3.Memoria.Escribir32(dirPila, 0)
	enviarMensajeHLE(t, m3, 0x6002, "arrayWithObjects:", 0, 0, dirPila)
	vacio := m3.Registros.R[0]
	enviarMensajeHLE(t, m3, tablaObj3, "setSections:", vacio, 0, 0)
	if len(m3.HLE.Vistas[tablaObj3].TablaSecciones) != 0 {
		t.Fatalf("vacía: secciones = %+v", m3.HLE.Vistas[tablaObj3].TablaSecciones)
	}
	tocarB15(t, m3, 50, 20)
	if m3.HLE.Vistas[tablaObj3].TablaSelFila != -1 {
		t.Fatal("tabla vacía seleccionó algo")
	}
}

// TestPintarTablaSeccionesB22: cabecera con fondo derivado y texto, fila
// de sección 2 seleccionada distinguible y separadores.
func TestPintarTablaSeccionesB22(t *testing.T) {
	const winObj, tablaObj = 0x4014, 0x4200
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 240, 320},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 240, 320}, Nivel: 0, Subvistas: []uint32{tablaObj}},
			{Objeto: tablaObj, Clase: "UITableView", Rect: [4]float32{20, 10, 200, 300}, Padre: winObj, Nivel: 1, Filas: []FilaPlana{
				{Rect: [4]float32{20, 10, 200, 28}, Titulo: "Frutas", EsCabecera: true, Seccion: 0},
				{Rect: [4]float32{20, 38, 200, 44}, Titulo: "Uno", Seccion: 0},
				{Rect: [4]float32{20, 82, 200, 44}, Titulo: "Dos", Seccion: 0, Seleccionada: true},
				{Rect: [4]float32{20, 126, 200, 28}, Titulo: "Verduras", EsCabecera: true, Seccion: 1},
				{Rect: [4]float32{20, 154, 200, 44}, Titulo: "Tres", Seccion: 1},
			}},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 240*320*4), Ancho: 240, Alto: 320}
	PintarJerarquiaEn(s.Pixeles, 240, 320, j)
	t.Logf("secciones-pintado: hdrF(24,17)=%s hdrbg(100,12)=%s sel(100,120)=%s sep-hdr(100,37)=%s",
		hex102(s.Pixel(24, 17)), hex102(s.Pixel(100, 12)), hex102(s.Pixel(100, 120)), hex102(s.Pixel(100, 37)))
	// 'F' de la cabecera (escala 2, inicio (24,17)).
	if got := s.Pixel(24, 17); got != ColorTexto2D {
		t.Fatalf("F de cabecera (24,17) = %v, esperado texto", got)
	}
	// Fondo derivado de cabecera lejos del texto.
	if got := s.Pixel(100, 12); got != ColorVista2D("UITableView#hdr", tablaObj) {
		t.Fatalf("fondo de cabecera (100,12) = %v, esperado %v", got, ColorVista2D("UITableView#hdr", tablaObj))
	}
	// Fondo de la fila seleccionada (Dos) lejos de su texto.
	if got := s.Pixel(100, 120); got != ColorVista2D("UITableView#sel", tablaObj) {
		t.Fatalf("fondo de seleccionada (100,120) = %v, esperado %v", got, ColorVista2D("UITableView#sel", tablaObj))
	}
	// Separador bajo la cabecera 0 (y=37).
	if got := s.Pixel(100, 37); got != ColorTexto2D {
		t.Fatalf("separador de cabecera (100,37) = %v, esperado blanco", got)
	}
}

// TestPintarCabeceraFueraDeRectB22 (condición 2): con scroll ancestro
// desplazando la tabla, la cabecera parcialmente fuera del rect de la
// tabla/viewport no pinta ni un píxel fuera de rect∩clip∩buffer.
func TestPintarCabeceraFueraDeRectB22(t *testing.T) {
	const winObj, scrObj, tablaObj = 0x4014, 0x4300, 0x4200
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 200, 200},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 200, 200}, Nivel: 0, Subvistas: []uint32{scrObj}},
			{Objeto: scrObj, Clase: "UIScrollView", Rect: [4]float32{20, 20, 100, 100}, Padre: winObj, Nivel: 1,
				ContentAncho: 400, ContentAlto: 400, ContentOffsetX: 0, ContentOffsetY: 30, ScrollHabilitado: true,
				Subvistas: []uint32{tablaObj}},
			{Objeto: tablaObj, Clase: "UITableView", Rect: [4]float32{20, 20, 200, 180}, Padre: scrObj, Nivel: 2, Filas: []FilaPlana{
				{Rect: [4]float32{20, 20, 200, 28}, Titulo: "Frutas", EsCabecera: true, Seccion: 0},
				{Rect: [4]float32{20, 48, 200, 44}, Titulo: "Uno", Seccion: 0},
				{Rect: [4]float32{20, 92, 200, 44}, Titulo: "Dos", Seccion: 0, Seleccionada: true},
			}},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 200*200*4), Ancho: 200, Alto: 200}
	PintarJerarquiaEn(s.Pixeles, 200, 200, j)
	// La cabecera efectiva queda en y=-10..18: sobre el viewport (y>=20)
	// sólo asoman fila/separador ya recortados; barrido sin tinta de
	// cabecera fuera del viewport ni del rect de la tabla efectivo.
	colorHdr := ColorVista2D("UITableView#hdr", tablaObj)
	colorSel := ColorVista2D("UITableView#sel", tablaObj)
	for y := 0; y < 200; y++ {
		for x := 0; x < 200; x++ {
			p := s.Pixel(x, y)
			if x < 20 || x >= 220 || y < 20 || y >= 120 {
				if p == colorHdr || p == colorSel || p == ColorTexto2D {
					t.Fatalf("píxel de tabla fuera de rect∩viewport en (%d,%d)=%s", x, y, hex102(p))
				}
			}
		}
	}
	// Y la fila 0 sí se ve dentro: su 'U' en (24,33) con tinta.
	if got := s.Pixel(24, 33); got != ColorTexto2D {
		t.Fatalf("U de Uno recortada dentro del viewport (24,33) = %v, esperado texto", got)
	}
	t.Logf("cabecera-fuera: U(24,33)=%s hdrbg-fuera=%s", hex102(s.Pixel(24, 33)), hex102(s.Pixel(30, 25)))
}

// TestTablaCabecerasAntesDeSeccionesB22 (condición 3, vía a):
// setSectionHeaders: antes que setSections: se guarda pendiente y se
// aplica al llegar las secciones (sin silencio).
func TestTablaCabecerasAntesDeSeccionesB22(t *testing.T) {
	m, tablaObj := crearTablaSeccionesB22(t)
	// Reordenar: cabeceras nuevas primero, secciones después.
	const dirPila = 0x9400
	nsDe := func(texto string, dir uint32) uint32 {
		for i := 0; i < len(texto); i++ {
			m.Memoria.Escribir8(dir+uint32(i), texto[i])
		}
		m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
		enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
		return m.Registros.R[0]
	}
	arrayDe := func(objs []uint32) uint32 {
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
	// Limpiar secciones actuales para probar el orden inverso puro.
	vista := m.HLE.Vistas[tablaObj]
	vista.TablaSecciones = nil
	vista.TablaMulti = false
	headers := arrayDe([]uint32{nsDe("Alpha", 0x9200), nsDe("Beta", 0x9300)})
	enviarMensajeHLE(t, m, tablaObj, "setSectionHeaders:", headers, 0, 0)
	if len(vista.TablaCabecerasPend) != 2 {
		t.Fatalf("cabeceras pendientes = %v, esperado [Alpha Beta]", vista.TablaCabecerasPend)
	}
	sec0 := arrayDe([]uint32{nsDe("Uno", 0x9200)})
	sec1 := arrayDe([]uint32{nsDe("Dos", 0x9300)})
	outer := arrayDe([]uint32{sec0, sec1})
	enviarMensajeHLE(t, m, tablaObj, "setSections:", outer, 0, 0)
	if len(vista.TablaSecciones) != 2 || vista.TablaSecciones[0].Titulo != "Alpha" || vista.TablaSecciones[1].Titulo != "Beta" {
		t.Fatalf("cabeceras pendientes no aplicadas al llegar setSections:: %+v", vista.TablaSecciones)
	}
	if len(vista.TablaCabecerasPend) != 0 {
		t.Fatalf("pendientes no consumidas: %v", vista.TablaCabecerasPend)
	}
}
