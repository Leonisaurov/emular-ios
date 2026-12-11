package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearTablaB21 monta por dispatch real una tabla (0,0,320,200) con filas
// Uno/Dos/Tres vía setRowTitles: (simplificación declarada, sin
// dataSource). Ventana y vista de toques de fábrica para despachar.
func crearTablaB21(t *testing.T, conDelegate bool) (*Maquina, uint32) {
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
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	nsDe := func(texto string, dir uint32) uint32 {
		for i := 0; i < len(texto); i++ {
			m.Memoria.Escribir8(dir+uint32(i), texto[i])
		}
		m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
		enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
		return m.Registros.R[0]
	}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	tablaObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(200))
	enviarMensajeHLE(t, m, tablaObj, "initWithFrame:", 0, 0, scratch)
	m.HLE.Vistas[tablaObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{tablaObj}

	ns1 := nsDe("Uno", 0x9200)
	ns2 := nsDe("Dos", 0x9300)
	ns3 := nsDe("Tres", 0x9400)
	const dirPila = 0x9500
	m.Memoria.Escribir32(dirPila, ns3)
	m.Memoria.Escribir32(dirPila+4, 0)
	enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", ns1, ns2, dirPila)
	arrObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, tablaObj, "setRowTitles:", arrObj, 0, 0)

	if conDelegate {
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		enviarMensajeHLE(t, m, tablaObj, "setDelegate:", m.Registros.R[0], 0, 0)
	}
	return m, tablaObj
}

// TestTablaDispatchB21: registro de filas, selección exclusiva por toque
// dentro (con delegate despachado e IndexPath legible) y fuera de filas.
func TestTablaDispatchB21(t *testing.T) {
	m, tablaObj := crearTablaB21(t, true)
	vista := m.HLE.Vistas[tablaObj]
	if len(vista.TablaFilas) != 3 || vista.TablaFilas[1] != "Dos" {
		t.Fatalf("setRowTitles: filas = %v", vista.TablaFilas)
	}
	enviarMensajeHLE(t, m, tablaObj, "indexPathForSelectedRow", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("sin selección inicial, indexPathForSelectedRow = 0x%X, esperado 0", m.Registros.R[0])
	}

	// Toque a la fila 1 (y en [44,88)): selecciona y despacha delegate.
	tocarB15(t, m, 160, 60)
	if vista.TablaSelFila != 1 {
		t.Fatalf("toque a la fila 1: selección = %d", vista.TablaSelFila)
	}
	if m.Registros.R[15] != 0x7200 {
		t.Fatalf("delegate no despachado: PC=0x%X, esperado 0x7200", m.Registros.R[15])
	}
	enviarMensajeHLE(t, m, tablaObj, "indexPathForSelectedRow", 0, 0, 0)
	ip := m.Registros.R[0]
	if ip == 0 {
		t.Fatal("indexPathForSelectedRow devolvió nil tras seleccionar")
	}
	enviarMensajeHLE(t, m, ip, "row", 0, 0, 0)
	if m.Registros.R[0] != 1 {
		t.Fatalf("row del IndexPath = %d, esperado 1", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, ip, "section", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("section del IndexPath = %d, esperado 0 (una sección)", m.Registros.R[0])
	}

	// Fuera de filas (y=190, más allá de 3*44): sin cambio.
	m2, tablaObj2 := crearTablaB21(t, true)
	tocarB15(t, m2, 160, 190)
	if m2.HLE.Vistas[tablaObj2].TablaSelFila != -1 {
		t.Fatalf("toque fuera de filas cambió la selección a %d", m2.HLE.Vistas[tablaObj2].TablaSelFila)
	}
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("toque fuera de filas no llegó a la vista: PC=0x%X", m2.Registros.R[15])
	}

	// Sin delegate: selecciona igual, sin despacho ni crash.
	m3, tablaObj3 := crearTablaB21(t, false)
	eventosAntes := m3.HLE.EventosBucle
	tocarB15(t, m3, 160, 100)
	if m3.HLE.Vistas[tablaObj3].TablaSelFila != 2 {
		t.Fatalf("sin delegate: selección = %d, esperado 2", m3.HLE.Vistas[tablaObj3].TablaSelFila)
	}
	if m3.Registros.R[15] == 0x7200 || m3.HLE.EventosBucle != eventosAntes {
		t.Fatalf("sin delegate hubo despacho: PC=0x%X eventos=%d", m3.Registros.R[15], m3.HLE.EventosBucle)
	}
}

// TestPintarTablaB21: filas con texto, separador y selección distinguible;
// tabla vacía sin texto inventado.
func TestPintarTablaB21(t *testing.T) {
	const winObj, tablaObj = 0x4014, 0x4200
	mk := func(filas []FilaPlana) JerarquiaVistas {
		return JerarquiaVistas{
			Pantalla:       [4]float32{0, 0, 240, 200},
			Ventana:        winObj,
			VentanaVisible: true,
			Vistas: []VistaPlana{
				{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 240, 200}, Nivel: 0, Subvistas: []uint32{tablaObj}},
				{Objeto: tablaObj, Clase: "UITableView", Rect: [4]float32{20, 10, 200, 180}, Padre: winObj, Nivel: 1, Filas: filas},
			},
		}
	}
	filas := []FilaPlana{
		{Rect: [4]float32{20, 10, 200, 44}, Titulo: "Uno"},
		{Rect: [4]float32{20, 54, 200, 44}, Titulo: "Dos", Seleccionada: true},
		{Rect: [4]float32{20, 98, 200, 44}, Titulo: "Tres"},
	}
	s := &Superficie2D{Pixeles: make([]byte, 240*200*4), Ancho: 240, Alto: 200}
	PintarJerarquiaEn(s.Pixeles, 240, 200, mk(filas))
	t.Logf("tabla: U(24,25)=%s sel(100,90)=%s sep(100,53)=%s fondo(100,40)=%s",
		hex102(s.Pixel(24, 25)), hex102(s.Pixel(100, 90)), hex102(s.Pixel(100, 53)), hex102(s.Pixel(100, 40)))
	// 'U' de Uno (escala 2, inicio con padding (24,25)).
	if got := s.Pixel(24, 25); got != ColorTexto2D {
		t.Fatalf("U de Uno (24,25) = %v, esperado texto", got)
	}
	// Fila seleccionada: fondo derivado declarado, lejos del texto.
	if got := s.Pixel(100, 90); got != ColorVista2D("UITableView#sel", tablaObj) {
		t.Fatalf("fondo de fila seleccionada (100,90) = %v, esperado %v", got, ColorVista2D("UITableView#sel", tablaObj))
	}
	// Separador blanco de 1px en el borde inferior de la fila 0 (y=53).
	if got := s.Pixel(100, 53); got != ColorTexto2D {
		t.Fatalf("separador (100,53) = %v, esperado blanco", got)
	}
	// Fondo de tabla en zona sin texto de la fila 0.
	if got := s.Pixel(100, 40); got != ColorVista2D("UITableView", tablaObj) {
		t.Fatalf("fondo tabla (100,40) = %v, esperado %v", got, ColorVista2D("UITableView", tablaObj))
	}

	// Vacía: fondo de tabla en el centro y cero píxeles de texto en el rect.
	s2 := &Superficie2D{Pixeles: make([]byte, 240*200*4), Ancho: 240, Alto: 200}
	PintarJerarquiaEn(s2.Pixeles, 240, 200, mk(nil))
	if got := s2.Pixel(100, 90); got != ColorVista2D("UITableView", tablaObj) {
		t.Fatalf("tabla vacía (100,90) = %v, esperado fondo", got)
	}
	for y := 10; y < 190; y++ {
		for x := 20; x < 220; x++ {
			if s2.Pixel(x, y) == ColorTexto2D {
				t.Fatalf("texto inventado en tabla vacía en (%d,%d)", x, y)
			}
		}
	}
}
