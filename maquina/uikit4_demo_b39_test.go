package maquina

import (
	"testing"
)

// TestDemoUIKit4B39 ejecuta la cuarta escena web (web/demos/uikit4.json)
// por la misma vía de carga que la web y asevera con volcado literal:
// la colección multi-sección creada por la demo con su selección
// fijada por mensaje, el stepper a 42 y el segmentado en 2, más los
// píxeles de los tres en RenderizarVistas.
func TestDemoUIKit4B39(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit4")); err != nil {
		t.Fatalf("cargar uikit4: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit4: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}

	var collVista, stepperVista, segVista *VistaUI
	for _, v := range m.HLE.Vistas {
		switch v.Clase {
		case "UICollectionView":
			collVista = v
		case "UIStepper":
			stepperVista = v
		case "UISegmentedControl":
			segVista = v
		}
	}
	if collVista == nil || !collVista.ColeccionMulti || len(collVista.ColeccionSecciones) != 2 ||
		len(collVista.ColeccionSecciones[0]) != 4 || len(collVista.ColeccionSecciones[1]) != 2 {
		t.Fatalf("colección = %+v", collVista)
	}
	if collVista.ColeccionSelSec != 1 || collVista.ColeccionSelItem != 1 {
		t.Fatalf("selección de la colección = (%d,%d), esperado (1,1) fijada por la demo",
			collVista.ColeccionSelSec, collVista.ColeccionSelItem)
	}
	if stepperVista == nil || stepperVista.SliderValor != 42 || stepperVista.SliderMaximo != 100 || stepperVista.StepperPaso != 1 {
		t.Fatalf("stepper = %+v, esperado valor 42 (defectos max 100 paso 1)", stepperVista)
	}
	if segVista == nil || segVista.SegmentoSeleccionado != 2 || len(segVista.SegmentoTitulos) != 3 {
		t.Fatalf("segmentado = %+v, esperado selección 2 de 3", segVista)
	}
	t.Logf("uikit4-modelo: coleccion=(%d,%d) stepper=%v segmentado=%v",
		collVista.ColeccionSelSec, collVista.ColeccionSelItem, stepperVista.SliderValor, segVista.SegmentoSeleccionado)

	// Píxeles: celda seleccionada (sec1 item1: (100,180,80,80) con
	// 3 columnas de 80 en un rect de 280), valor/signos del stepper y
	// segmento 2 seleccionado (x[206,299) con segW=93).
	s := m.HLE.RenderizarVistas()
	colorSelColl := ColorVista2D("UICollectionView#sel", collVista.Objeto)
	colorSelSeg := ColorVista2D("UISegmentedControl#sel", segVista.Objeto)
	t.Logf("uikit4-pixeles: coll-sel(102,182)=%s seg-sel(208,302)=%s stepperCentro=%d",
		hex102(s.Pixel(102, 182)), hex102(s.Pixel(208, 302)), tintaEnAlertaB36(s, 20, 220, 140, 264))
	if got := s.Pixel(102, 182); got != colorSelColl {
		t.Fatalf("celda seleccionada (102,182) = %v, esperado fondo derivado", got)
	}
	if got := s.Pixel(208, 302); got != colorSelSeg {
		t.Fatalf("segmento seleccionado (208,302) = %v, esperado fondo derivado", got)
	}
	if n := tintaEnAlertaB36(s, 20, 220, 140, 264); n == 0 {
		t.Fatal("el stepper no pinta signos ni valor en su rect")
	}
}

// TestColeccionSelectItemPorMensajeB39: el selector nuevo
// selectItemAtIndexPath:animated:scrollPosition: fija la selección
// desde un IndexPath creado por indexPathForRow:inSection: (2,0
// discriminante) y fuera de rango la conserva.
func TestColeccionSelectItemPorMensajeB39(t *testing.T) {
	m, colObj := crearColeccionSeccionesB26(t, seccionesB26)

	enviarMensajeHLE(t, m, 0x6000, "indexPathForRow:inSection:", 0, 2, 0)
	ip := m.Registros.R[0]
	if ip == 0 || m.HLE.IndexPaths[ip].Seccion != 2 || m.HLE.IndexPaths[ip].Fila != 0 {
		t.Fatalf("indexPathForRow creado = 0x%X (%+v)", ip, m.HLE.IndexPaths[ip])
	}
	enviarMensajeHLE(t, m, colObj, "selectItemAtIndexPath:animated:scrollPosition:", ip, 0, 0)
	vista := m.HLE.Vistas[colObj]
	if vista.ColeccionSelSec != 2 || vista.ColeccionSelItem != 0 {
		t.Fatalf("selectItem por mensaje: selección=(%d,%d), esperado (2,0)", vista.ColeccionSelSec, vista.ColeccionSelItem)
	}
	enviarMensajeHLE(t, m, colObj, "indexPathForSelectedItem", 0, 0, 0)
	if got := m.HLE.IndexPaths[m.Registros.R[0]]; got.Seccion != 2 || got.Fila != 0 {
		t.Fatalf("indexPathForSelectedItem = %+v, esperado (2,0)", got)
	}

	// Fuera de rango (fila 9 de la sección 0): conserva (2,0).
	enviarMensajeHLE(t, m, 0x6000, "indexPathForRow:inSection:", 9, 0, 0)
	enviarMensajeHLE(t, m, colObj, "selectItemAtIndexPath:animated:scrollPosition:", m.Registros.R[0], 0, 0)
	if vista.ColeccionSelSec != 2 || vista.ColeccionSelItem != 0 {
		t.Fatalf("selectItem fuera de rango mutó la selección: (%d,%d)", vista.ColeccionSelSec, vista.ColeccionSelItem)
	}
	t.Logf("coleccion-selectitem-mensaje: (2,0) fijada por mensaje, fuera-de-rango conserva")
}
