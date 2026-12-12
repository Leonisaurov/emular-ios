package maquina

import (
	"testing"
)

// cargarUIKit27B84 ejecuta la vigesimoséptima escena web
// (web/demos/uikit27.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit27B84(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit27")); err != nil {
		t.Fatalf("cargar uikit27: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit27: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraNavItemsB84 localiza la barra de la demo y sus dos
// items fijados (identidad por getter sobre la barra).
// Rect efectivo: barra (20,20,320,44) hija de la ventana sin
// scroll ancestro => zonas B83: izquierda x∈[20,80), derecha
// x∈[280,340], centro x∈[80,280).
func estructuraNavItemsB84(t *testing.T, m *Maquina) (barObj, itemIzq, itemDer, impIzq, impDer uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj := range m.HLE.Vistas {
		if m.HLE.Instancias[obj] == "UINavigationBar" {
			barObj = obj
		}
	}
	if barObj == 0 {
		t.Fatal("la demo no creó la UINavigationBar")
	}
	barra := m.HLE.Vistas[barObj]
	if barra.Rect != [4]float32{20, 20, 320, 44} || barra.Padre != ventana {
		t.Fatalf("barra rect=%v padre=0x%X, esperado (20,20,320,44) de 0x%X",
			barra.Rect, barra.Padre, ventana)
	}
	enviarMensajeHLE(t, m, barObj, "leftBarButtonItem", 0, 0, 0)
	itemIzq = m.Registros.R[0]
	enviarMensajeHLE(t, m, barObj, "rightBarButtonItem", 0, 0, 0)
	itemDer = m.Registros.R[0]
	if itemIzq == 0 || itemDer == 0 || itemIzq == itemDer {
		t.Fatalf("items izq=0x%X der=0x%X, esperados dos objetos distintos fijados por la demo", itemIzq, itemDer)
	}
	if got := m.HLE.ItemsBarra[itemIzq]; got == nil || got.Titulo != "Izq" || got.Accion != "izq:" {
		t.Fatalf("item izquierdo=%+v, esperado Izq/izq:", got)
	}
	if got := m.HLE.ItemsBarra[itemDer]; got == nil || got.Titulo != "Der" || got.Accion != "der:" {
		t.Fatalf("item derecho=%+v, esperado Der/der:", got)
	}
	impIzq = m.HLE.Metodos["UIBarButtonItem"]["izq:"]
	impDer = m.HLE.Metodos["UIBarButtonItem"]["der:"]
	if impIzq == 0 || impDer == 0 || impIzq == impDer {
		t.Fatalf("IMPs izq=0x%X der=0x%X, esperados registrados y distintos", impIzq, impDer)
	}
	return barObj, itemIzq, itemDer, impIzq, impDer
}

// tapZonaB84 hace began+ended en (x,42) y drena el evento real.
func tapZonaB84(t *testing.T, m *Maquina, x float32) {
	t.Helper()
	enviarPanB27(t, m, "began", x, 42)
	enviarPanB27(t, m, "ended", x, 42)
	drenarEventoRealB80(t, m)
}

// TestDemoUIKit27B84 ejecuta la vigesimoséptima escena web: la
// demo crea por svc #7 la ventana, una UINavigationBar
// (20,20,320,44) y dos UIBarButtonItem con IMPs que marcan
// «IZQ»/«DER», fijados desde su propio código con
// setLeft/RightBarButtonItem: (B83). Tras cargar (sin fijar
// UIActiva: la promoción V5 actúa en el primer toque):
//
//	(a) tap completo (began+ended) en la zona izquierda
//	    (x=30, rel efectiva 10) ⇒ solo «IZQ»; tap en la derecha
//	    (x=310, rel 290) ⇒ solo «DER»;
//	(b) controles: tap en el centro (x=180, zona del título) ⇒
//	    ninguna marca de item; ended cruzado (began izquierda,
//	    ended derecha) ⇒ sin dispatch (condición B83).
func TestDemoUIKit27B84(t *testing.T) {
	m := cargarUIKit27B84(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	barObj, itemIzq, itemDer, impIzq, impDer := estructuraNavItemsB84(t, m)
	t.Logf("uikit27-demo: ventana=0x%X barra=0x%X izq=0x%X@0x%X der=0x%X@0x%X",
		ventana, barObj, itemIzq, impIzq, itemDer, impDer)

	// (a) Izquierda: solo su marca.
	tapZonaB84(t, m, 30)
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if !marcasIgualesB80(m, "IZQ") {
		t.Fatalf("tap izquierdo: marcas=%q, esperado [IZQ] solo", m.Mensajes)
	}
	// (a) Derecha: solo su marca (acumulada tras la izquierda).
	tapZonaB84(t, m, 310)
	if !marcasIgualesB80(m, "IZQ", "DER") {
		t.Fatalf("tap derecho: marcas=%q, esperado [IZQ DER] en orden", m.Mensajes)
	}
	// (b) Centro: ninguna marca nueva.
	tapZonaB84(t, m, 180)
	if !marcasIgualesB80(m, "IZQ", "DER") {
		t.Fatalf("tap en centro: marcas=%q, esperado sin cambios", m.Mensajes)
	}
	if m.navItemActivo {
		t.Fatal("el tap en centro dejó captura residual")
	}
	// (b) Cruzado izquierda->derecha: sin dispatch y captura limpia.
	enviarPanB27(t, m, "began", 30, 42)
	if !m.navItemActivo || !m.navItemEsIzq {
		t.Fatalf("began cruzado: activo=%v izq=%v, esperado captura izquierda", m.navItemActivo, m.navItemEsIzq)
	}
	enviarPanB27(t, m, "ended", 310, 42)
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "IZQ", "DER") {
		t.Fatalf("ended cruzado: marcas=%q, esperado sin dispatch nuevo", m.Mensajes)
	}
	if m.navItemActivo || m.navItemBar != 0 || m.navItemObj != 0 {
		t.Fatalf("captura residual tras el cruce: activo=%v bar=0x%X item=0x%X",
			m.navItemActivo, m.navItemBar, m.navItemObj)
	}
	t.Logf("uikit27-taps: IZQ/DER solo en sus zonas; centro y cruce sin dispatch")
}
