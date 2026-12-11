package maquina

import (
	"testing"
)

// TestDemoUIKit6B41 ejecuta la sexta escena web (web/demos/uikit6.json)
// por la misma vía de carga que la web y asevera con volcado literal:
// la tab bar creada por la demo con tres items (títulos y badge del
// central), la selección fijada por setSelectedItem: en el tercero, y
// los píxeles (seleccionado distinguible, badge y títulos).
func TestDemoUIKit6B41(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit6")); err != nil {
		t.Fatalf("cargar uikit6: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit6: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}

	var barra *VistaUI
	for _, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" {
			barra = v
		}
	}
	if barra == nil || len(barra.TabItems) != 3 {
		t.Fatalf("tab bar = %+v, esperados 3 items", barra)
	}
	titulos := []string{"Inicio", "Medio", "Fin"}
	for i, itemObj := range barra.TabItems {
		it := m.HLE.ItemsTab[itemObj]
		if it == nil || it.Titulo != titulos[i] {
			t.Fatalf("item %d = %+v, esperado título %q", i, it, titulos[i])
		}
	}
	if got := m.HLE.ItemsTab[barra.TabItems[1]].Badge; got != "5" {
		t.Fatalf("badge del central = %q, esperado «5»", got)
	}
	if got := m.HLE.ItemsTab[barra.TabItems[0]].Badge; got != "" {
		t.Fatalf("badge del primero = %q, esperado vacío", got)
	}
	// Selección fijada por la demo: el tercero, exclusiva.
	enviarMensajeHLE(t, m, barra.Objeto, "selectedItem", 0, 0, 0)
	if m.Registros.R[0] != barra.TabItems[2] {
		t.Fatalf("selectedItem = 0x%X, esperado el tercero 0x%X", m.Registros.R[0], barra.TabItems[2])
	}
	for i, itemObj := range barra.TabItems {
		enviarMensajeHLE(t, m, itemObj, "isSelected", 0, 0, 0)
		esperado := uint32(0)
		if i == 2 {
			esperado = 1
		}
		if m.Registros.R[0] != esperado {
			t.Fatalf("isSelected item %d = %d, esperado %d", i, m.Registros.R[0], esperado)
		}
	}
	t.Logf("uikit6-modelo: items=%v badgeMedio=%q seleccionado=Fin", titulos, m.HLE.ItemsTab[barra.TabItems[1]].Badge)

	// Píxeles: hueco del tercero con fondo de seleccionado, badge
	// visible sobre el central y títulos en primero/último hueco.
	s := m.HLE.RenderizarVistas()
	colorSel := ColorVista2D("UITabBarItem", barra.TabItems[2])
	titulo0 := tintaEnAlertaB36(s, 0, 436, 106, 480)
	badge := tintaEnAlertaB36(s, 185, 436, 215, 455)
	titulo2 := tintaEnAlertaB36(s, 213, 436, 320, 480)
	t.Logf("uikit6-pixeles: sel(214,438)=%s titulo0=%d badge=%d titulo2=%d",
		hex102(s.Pixel(214, 438)), titulo0, badge, titulo2)
	if got := s.Pixel(214, 438); got != colorSel {
		t.Fatalf("hueco seleccionado (214,438) = %v, esperado fondo derivado de item", got)
	}
	if titulo0 == 0 || titulo2 == 0 {
		t.Fatalf("algún título de hueco sin pintar: %d/%d", titulo0, titulo2)
	}
	if badge == 0 {
		t.Fatal("badge del item central no visible en su zona")
	}
}
