package maquina

import (
	"testing"
)

// TestDemoUIKit3B38 ejecuta la tercera escena web (web/demos/uikit3.json)
// por la misma vía de carga que la web y asevera con volcado literal:
// la pila de navegación creada por la demo (profundidad, top y título
// en barra de cada VC), la tabla multi-sección dentro del scroll con
// su selección fijada por mensaje desde el código demo, el offset del
// scroll en el modelo y los píxeles de ambos en RenderizarVistas.
func TestDemoUIKit3B38(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit3")); err != nil {
		t.Fatalf("cargar uikit3: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit3: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}

	// --- Navegación: pila [raíz, empujado], top por _objc_msgSend ---
	if len(m.HLE.NavPilas) != 1 {
		t.Fatalf("NavPilas = %+v, esperado un controlador", m.HLE.NavPilas)
	}
	var navObj uint32
	var pila []uint32
	for obj, p := range m.HLE.NavPilas {
		navObj, pila = obj, p
	}
	if len(pila) != 2 {
		t.Fatalf("profundidad de la pila = %d (%v), esperado 2", len(pila), pila)
	}
	enviarMensajeHLE(t, m, navObj, "topViewController", 0, 0, 0)
	if m.Registros.R[0] != pila[1] {
		t.Fatalf("topViewController = 0x%X, esperado el empujado 0x%X", m.Registros.R[0], pila[1])
	}
	tituloDeVC := func(vcObj uint32) string {
		for _, v := range m.HLE.Vistas {
			if v.Clase == "UINavigationBar" && v.Padre == vcObj && v.NavItemObj != 0 {
				return m.HLE.ItemsNav[v.NavItemObj].Titulo
			}
		}
		return ""
	}
	if got := tituloDeVC(pila[0]); got != "Primero" {
		t.Fatalf("título de la raíz = %q, esperado «Primero»", got)
	}
	if got := tituloDeVC(pila[1]); got != "Segundo" {
		t.Fatalf("título del top = %q, esperado «Segundo»", got)
	}
	t.Logf("uikit3-nav: pila=%v top=0x%X titulo-top=%q", pila, pila[1], tituloDeVC(pila[1]))

	// --- Tabla multi-sección en scroll con offset aplicado ---
	var tablaVista *VistaUI
	var scrollVista *VistaUI
	for _, v := range m.HLE.Vistas {
		switch v.Clase {
		case "UITableView":
			tablaVista = v
		case "UIScrollView":
			scrollVista = v
		}
	}
	if tablaVista == nil || !tablaVista.TablaMulti || len(tablaVista.TablaSecciones) != 2 ||
		len(tablaVista.TablaSecciones[0].Filas) != 3 || len(tablaVista.TablaSecciones[1].Filas) != 3 {
		t.Fatalf("tabla = %+v", tablaVista)
	}
	if tablaVista.TablaSelSec != 1 || tablaVista.TablaSelFila != 1 {
		t.Fatalf("selección de la tabla = (%d,%d), esperado (1,1) fijada por la demo", tablaVista.TablaSelSec, tablaVista.TablaSelFila)
	}
	if tablaVista.Padre != scrollVista.Objeto {
		t.Fatalf("la tabla no cuelga del scroll: padre=0x%X scroll=0x%X", tablaVista.Padre, scrollVista.Objeto)
	}
	if scrollVista.ContentOffsetY != 66 || scrollVista.ContentOffsetX != 0 {
		t.Fatalf("offset del scroll = (%v,%v), esperado (0,66) por setContentOffset:", scrollVista.ContentOffsetX, scrollVista.ContentOffsetY)
	}
	t.Logf("uikit3-tabla: secciones=2 seleccion=(1,1) offsetY=%v", scrollVista.ContentOffsetY)

	// --- Píxeles: título del top en la barra y filas desplazadas ---
	s := m.HLE.RenderizarVistas()
	colorSel := ColorVista2D("UITableView#sel", tablaVista.Objeto)
	tituloTop := tintaEnAlertaB36(s, 0, 0, 320, 44)
	// Fila seleccionada (sec1 fila1): contenido y[352,396) → efectivo
	// [286,330) tras offset 66, dentro del viewport del scroll.
	t.Logf("uikit3-pixeles: tituloTop=%d selTabla(24,300)=%s filasDesc=%d",
		tituloTop, hex102(s.Pixel(24, 300)), tintaEnAlertaB36(s, 20, 120, 320, 200))
	if tituloTop == 0 {
		t.Fatal("la barra del top no pinta su título")
	}
	if got := s.Pixel(24, 300); got != colorSel {
		t.Fatalf("seleccionada desplazada (24,300) = %v, esperado fondo derivado", got)
	}
	if n := tintaEnAlertaB36(s, 20, 120, 320, 200); n == 0 {
		t.Fatal("las filas desplazadas por el offset no pintan en el viewport")
	}
}

// TestTablaSelectRowPorMensajeB38: los selectores nuevos de tabla
// (indexPathForRow:inSection: y selectRow:atIndexPath:…) despachados
// por _objc_msgSend fijan la selección (0,1) discriminante y un
// índice fuera de rango la conserva.
func TestTablaSelectRowPorMensajeB38(t *testing.T) {
	m, tablaObj := crearTablaSeccionesB22(t)

	// indexPathForRow:0 inSection:2 → IndexPath (sección 2, fila 0):
	// discriminante (un swap daría sección 0, fila 2 — fuera de rango
	// en la sección 0 de 2 filas y la selección no se movería).
	enviarMensajeHLE(t, m, 0x6000, "indexPathForRow:inSection:", 0, 2, 0)
	ip := m.Registros.R[0]
	if ip == 0 || m.HLE.IndexPaths[ip].Seccion != 2 || m.HLE.IndexPaths[ip].Fila != 0 {
		t.Fatalf("indexPathForRow creado = 0x%X (%+v)", ip, m.HLE.IndexPaths[ip])
	}
	// selectRow:atIndexPath:animated:scrollPosition: lo aplica.
	enviarMensajeHLE(t, m, tablaObj, "selectRow:atIndexPath:animated:scrollPosition:", ip, 0, 0)
	vista := m.HLE.Vistas[tablaObj]
	if vista.TablaSelSec != 2 || vista.TablaSelFila != 0 {
		t.Fatalf("selectRow por mensaje: selección=(%d,%d), esperado (2,0)", vista.TablaSelSec, vista.TablaSelFila)
	}
	enviarMensajeHLE(t, m, tablaObj, "indexPathForSelectedRow", 0, 0, 0)
	if got := m.HLE.IndexPaths[m.Registros.R[0]]; got.Seccion != 2 || got.Fila != 0 {
		t.Fatalf("indexPathForSelectedRow = %+v, esperado (2,0)", got)
	}

	// Fuera de rango (fila 9 de la sección 0): ignorado, conserva.
	enviarMensajeHLE(t, m, 0x6000, "indexPathForRow:inSection:", 9, 0, 0)
	ipMalo := m.Registros.R[0]
	enviarMensajeHLE(t, m, tablaObj, "selectRow:atIndexPath:animated:scrollPosition:", ipMalo, 0, 0)
	if vista.TablaSelSec != 2 || vista.TablaSelFila != 0 {
		t.Fatalf("selectRow fuera de rango mutó la selección: (%d,%d)", vista.TablaSelSec, vista.TablaSelFila)
	}
	t.Logf("tabla-selectrow-mensaje: (2,0) fijada por mensaje, fuera-de-rango conserva")
}
