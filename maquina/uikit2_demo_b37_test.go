package maquina

import (
	"testing"
)

// TestDemoUIKit2B37 ejecuta la segunda escena web (web/demos/uikit2.json,
// generada por cmd/genbin) por la misma vía de carga que la web y
// asevera: picker creado con selección discriminante (fila 2 del
// componente 1), alerta presentada con título/mensaje/botones e IMPs
// registrados, y píxeles de ambos en RenderizarVistas.
func TestDemoUIKit2B37(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit2")); err != nil {
		t.Fatalf("cargar uikit2: %v", err)
	}
	if err := m.Ejecutar(4096); err != nil {
		t.Fatalf("ejecutar uikit2: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}

	j := m.HLE.InstantaneaVistas()
	var pickerVista VistaPlana
	var alertaVista VistaPlana
	for _, v := range j.Vistas {
		t.Logf("uikit2-vista: clase=%q rect=%v", v.Clase, v.Rect)
		switch v.Clase {
		case "UIPickerView":
			pickerVista = v
		case "UIAlertController":
			alertaVista = v
		}
	}
	if pickerVista.Objeto == 0 {
		t.Fatal("la demo no creó ningún UIPickerView")
	}
	picker := m.HLE.Vistas[pickerVista.Objeto]
	if len(picker.PickerComponentes) != 2 || len(picker.PickerComponentes[0]) != 3 || len(picker.PickerComponentes[1]) != 3 {
		t.Fatalf("componentes del picker = %v", picker.PickerComponentes)
	}
	if len(picker.PickerSeleccion) != 2 || picker.PickerSeleccion[0] != -1 || picker.PickerSeleccion[1] != 2 {
		t.Fatalf("selección del picker = %v, esperado [-1 2] (fila 2 de componente 1)", picker.PickerSeleccion)
	}
	t.Logf("uikit2-picker: seleccion=%v", picker.PickerSeleccion)

	ctrl := m.HLE.AlertaCtrl
	if ctrl == nil || ctrl.Objeto != alertaVista.Objeto {
		t.Fatalf("modelo de alerta = %+v (vista 0x%X)", ctrl, alertaVista.Objeto)
	}
	if ctrl.Titulo != "Aviso" || ctrl.Mensaje != "Elige una opcion" {
		t.Fatalf("alerta título/mensaje = %q/%q", ctrl.Titulo, ctrl.Mensaje)
	}
	if len(ctrl.Botones) != 2 || ctrl.Botones[0].Titulo != "Cancelar" || ctrl.Botones[1].Titulo != "Aceptar" ||
		ctrl.Botones[0].Accion != "cancelar:" || ctrl.Botones[1].Accion != "aceptar:" {
		t.Fatalf("botones de la alerta = %+v", ctrl.Botones)
	}
	if ctrl.Delegado == 0 {
		t.Fatal("la alerta no tiene delegate registrado")
	}
	// IMPs reales registrados por el campo «metodos» del JSON.
	if got := m.HLE.Metodos["DelegadoAlerta"]["cancelar:"]; got != 0x7600 {
		t.Fatalf("IMP cancelar: = 0x%X, esperado 0x7600", got)
	}
	if got := m.HLE.Metodos["DelegadoAlerta"]["aceptar:"]; got != 0x7610 {
		t.Fatalf("IMP aceptar: = 0x%X, esperado 0x7610", got)
	}
	// Presentada sobre la ventana (pila modal de B23).
	presentada := false
	for _, mp := range m.HLE.ModalPila {
		if mp.Presentado == alertaVista.Objeto {
			presentada = true
		}
	}
	if !presentada {
		t.Fatalf("la alerta no está presentada: pila=%+v", m.HLE.ModalPila)
	}
	t.Logf("uikit2-alerta: titulo=%q botones=%v IMPs 0x7600/0x7610 presentada", ctrl.Titulo, ctrl.Botones)

	// Píxeles: seleccionada del picker (comp1 fila2: (160,92)) y caja
	// de alerta centrada (30,150,260,180) con título y botones.
	s := m.HLE.RenderizarVistas()
	colorSelPicker := ColorVista2D("UIPickerView#sel", pickerVista.Objeto)
	t.Logf("uikit2-pixeles: picker-sel(162,94)=%s titulo=%d btn1=%d",
		hex102(s.Pixel(162, 94)),
		tintaEnAlertaB36(s, 30, 158, 290, 190),
		tintaEnAlertaB36(s, 160, 286, 290, 322))
	if got := s.Pixel(162, 94); got != colorSelPicker {
		t.Fatalf("seleccionada del picker (162,94) = %v, esperado fondo derivado", got)
	}
	if n := tintaEnAlertaB36(s, 30, 158, 290, 190); n == 0 {
		t.Fatal("la caja de la alerta no pinta su título")
	}
	if n := tintaEnAlertaB36(s, 160, 286, 290, 322); n == 0 {
		t.Fatal("la caja de la alerta no pinta su botón Aceptar")
	}
}
