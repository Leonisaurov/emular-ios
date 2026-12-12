package maquina

import (
	"testing"
)

// cargarUIKit28B86 ejecuta la vigesimoctava escena web
// (web/demos/uikit28.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit28B86(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit28")); err != nil {
		t.Fatalf("cargar uikit28: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit28: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraTabCtrlB86 localiza el controller de la demo y, por
// su estado, sus dos VCs en orden y su tab bar propia. Rect
// efectivo de la tab bar propia (B85): (0,436,320,44) —hija de la
// ventana de la demo sin scroll ancestro—; segmentos de 160 pt:
// segmento 0 x∈[0,160) (centro 80), segmento 1 x∈[160,320)
// (centro 240), y=458.
func estructuraTabCtrlB86(t *testing.T, m *Maquina) (ctrlObj uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj := range m.HLE.TabCtrls {
		if m.HLE.Instancias[obj] == "UITabBarController" {
			ctrlObj = obj
		}
	}
	if ctrlObj == 0 {
		t.Fatal("la demo no fijó ningún UITabBarController (sin estado de controller)")
	}
	state := m.HLE.TabCtrls[ctrlObj]
	if state.TabBarObj == 0 {
		t.Fatal("el controller no creó su tab bar propia al fijar VCs")
	}
	barra := m.HLE.Vistas[state.TabBarObj]
	if barra == nil || barra.Clase != "UITabBar" || barra.Rect != [4]float32{0, 436, 320, 44} {
		t.Fatalf("tab bar propia=%+v, esperada UITabBar (0,436,320,44)", barra)
	}
	if barra.Padre != ventana {
		t.Fatalf("Padre de la tab bar=0x%X, esperado la ventana de la demo 0x%X (orden ventana->VCs)", barra.Padre, ventana)
	}
	return ctrlObj
}

// TestDemoUIKit28B86 ejecuta la vigesimoctava escena web: la
// demo crea por svc #7 la ventana, un UITabBarController y dos
// UIViewController fijados con setViewControllers: (NSArray vía
// arrayWithObjects:) y setSelectedIndex:1 desde su propio código
// (B85). Tras cargar (sin fijar UIActiva), viewControllers y
// selectedIndex por getters svc #7 dan el NSArray de la demo
// (2 VCs en orden) e índice 1; un tap completo en el segmento
// del OTRO índice (0: x=80,y=458) cambia selectedIndex solo a
// 0, y el re-tap en el ya seleccionado lo deja igual (sin cambio
// observable declarado en B85).
func TestDemoUIKit28B86(t *testing.T) {
	m := cargarUIKit28B86(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	ctrlObj := estructuraTabCtrlB86(t, m)
	state := m.HLE.TabCtrls[ctrlObj]
	arrObj := vcsArrB85(t, m, ctrlObj)
	if arrObj == 0 || arrObj != state.ArrayObj {
		t.Fatalf("viewControllers=0x%X, esperado la identidad del NSArray de la demo 0x%X", arrObj, state.ArrayObj)
	}
	contenido := m.HLE.Arrays[arrObj]
	if len(contenido) != 2 || len(state.VCs) != 2 || contenido[0] != state.VCs[0] || contenido[1] != state.VCs[1] {
		t.Fatalf("contenido=%v estado=%v, esperados los 2 VCs en orden", contenido, state.VCs)
	}
	if state.VCs[0] == state.VCs[1] {
		t.Fatal("los dos VCs son el mismo objeto (la demo no creó dos)")
	}
	for i, vc := range state.VCs {
		if got := m.HLE.Instancias[vc]; got != "UIViewController" {
			t.Fatalf("VC[%d] clase=%q, esperado UIViewController fijado por la demo", i, got)
		}
	}
	if got := indiceSelB85(t, m, ctrlObj); got != 1 {
		t.Fatalf("selectedIndex tras cargar=%d, esperado 1 fijado por la demo", got)
	}
	t.Logf("uikit28-demo: ventana=0x%X ctrl=0x%X array=0x%X vcs=%v indice=1", ventana, ctrlObj, arrObj, state.VCs)

	// Tap completo en el segmento del otro índice (0).
	enviarPanB27(t, m, "began", 80, 458)
	enviarPanB27(t, m, "ended", 80, 458)
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if got := indiceSelB85(t, m, ctrlObj); got != 0 {
		t.Fatalf("tras tap segmento 0: selectedIndex=%d, esperado 0 (solo cambia a ese índice)", got)
	}
	// Re-tap en el ya seleccionado: sin cambio observable.
	enviarPanB27(t, m, "began", 80, 458)
	enviarPanB27(t, m, "ended", 80, 458)
	if got := indiceSelB85(t, m, ctrlObj); got != 0 {
		t.Fatalf("re-tap segmento 0: selectedIndex=%d, esperado 0 sin cambio", got)
	}
	t.Logf("uikit28-taps: segmento 0 fija índice 0 y el re-tap no cambia nada")
}
