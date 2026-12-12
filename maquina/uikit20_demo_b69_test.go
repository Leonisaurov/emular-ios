package maquina

import (
	"testing"
)

// cargarUIKit20B69 ejecuta la vigésima escena web
// (web/demos/uikit20.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit20B69(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit20")); err != nil {
		t.Fatalf("cargar uikit20: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit20: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraToolbarB69 localiza la toolbar y sus 4 items creados
// por la demo (sin fijar nada a mano).
func estructuraToolbarB69(t *testing.T, m *Maquina) (barObj uint32, items []uint32, imps map[string]uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	var vista VistaPlana
	encontrada := false
	for _, v := range m.HLE.InstantaneaVistas().Vistas {
		t.Logf("uikit20-vista: clase=%q rect=%v titulos=%q", v.Clase, v.Rect, v.ToolbarTitulos)
		if v.Clase == "UIToolbar" {
			vista, encontrada = v, true
		}
	}
	if !encontrada {
		t.Fatal("la demo no creó la UIToolbar")
	}
	barObj = vista.Objeto
	if vista.Rect != [4]float32{20, 20, 290, 40} || vista.Padre != ventana {
		t.Fatalf("toolbar rect=%v padre=0x%X, esperado (20,20,290,40) de 0x%X",
			vista.Rect, vista.Padre, ventana)
	}
	modelo := m.HLE.Vistas[barObj]
	items = modelo.ToolbarItems
	if len(items) != 4 {
		t.Fatalf("items fijados por la demo=%v, esperados 4", items)
	}
	esperados := []struct{ titulo, accion string }{
		{"Uno", "uno:"}, {"Dos", "dos:"}, {"Tres", "tres:"}, {"Cuatro", ""},
	}
	for i, it := range items {
		item := m.HLE.ItemsBarra[it]
		if item == nil || item.Titulo != esperados[i].titulo || item.Accion != esperados[i].accion {
			t.Fatalf("item %d = %+v, esperado %q/%q", i, item, esperados[i].titulo, esperados[i].accion)
		}
	}
	if modelo.ToolbarArrayObj == 0 || m.HLE.Arrays[modelo.ToolbarArrayObj] == nil {
		t.Fatalf("array de items=0x%X no registrado", modelo.ToolbarArrayObj)
	}
	imps = map[string]uint32{
		"uno:":  m.HLE.Metodos["UIBarButtonItem"]["uno:"],
		"dos:":  m.HLE.Metodos["UIBarButtonItem"]["dos:"],
		"tres:": m.HLE.Metodos["UIBarButtonItem"]["tres:"],
	}
	if imps["uno:"] == 0 || imps["dos:"] == 0 || imps["tres:"] == 0 {
		t.Fatalf("IMPs registrados=%v, esperados los tres de la demo", imps)
	}
	if imps["uno:"] == imps["dos:"] || imps["dos:"] == imps["tres:"] || imps["uno:"] == imps["tres:"] {
		t.Fatal("los IMPs de los items no son distinguibles")
	}
	return barObj, items, imps
}

// leerTituloB69 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter title (IMP+0x10), devuelve el título leído
// DENTRO del callback y drena el resto del IMP.
func leerTituloB69(t *testing.T, m *Maquina, imp uint32, fase string) string {
	t.Helper()
	if m.Registros.R[15] != imp {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], imp)
	}
	for i := 0; i < 40 && m.Registros.R[15] != imp+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != imp+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter title (PC=0x%X)", fase, m.Registros.R[15])
	}
	titulo := resolverNSStringB57(m, m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return titulo
}

// TestDemoUIKit20B69 ejecuta la vigésima escena web: la demo crea
// por svc #7 la ventana y una UIToolbar (20,20,290,40) con CUATRO
// UIBarButtonItem (initWithTitle:action:, target = el propio item
// según la superficie declarada de B68; el cuarto sin acción),
// reunidos en un NSArray creado por la demo y fijados con
// setItems: semántica exacta B68 (reparto entero segW=72, el último
// absorbe el resto). Tras cargar (sin fijar UIActiva: la promoción
// V5 actúa en el primer toque):
//
//	(a) tap en el segmento 0 y en el 2 ⇒ cada IMP despachado con
//	    su marca («UNO»/«TRES») y el título del item leído DENTRO
//	    del IMP (getter title vía svc #7 durante el callback;
//	    PC = IMP+0x10);
//	(b) controles negativos: tap en el segmento 3 sin acción ⇒
//	    sin dispatch ni marca nueva; began fuera del rect del
//	    toolbar (dentro de la ventana) ⇒ sin captura ni dispatch.
func TestDemoUIKit20B69(t *testing.T) {
	m := cargarUIKit20B69(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	barObj, items, imps := estructuraToolbarB69(t, m)
	enviarMensajeHLE(t, m, barObj, "items", 0, 0, 0)
	if m.Registros.R[0] != m.HLE.Vistas[barObj].ToolbarArrayObj {
		t.Fatalf("getter items=0x%X, esperado el array de la demo 0x%X (identidad)",
			m.Registros.R[0], m.HLE.Vistas[barObj].ToolbarArrayObj)
	}
	t.Logf("uikit20-demo: toolbar 0x%X con 4 items y array de la demo 0x%X",
		barObj, m.HLE.Vistas[barObj].ToolbarArrayObj)

	// (a) Tap en el segmento 0 (centro x=55): IMP de uno: y título en callback.
	enviarPanB27(t, m, "began", 55, 40)
	enviarPanB27(t, m, "ended", 55, 40)
	if got := leerTituloB69(t, m, imps["uno:"], "tap segmento 0"); got != "Uno" {
		t.Fatalf("segmento 0: título en callback=%q, esperado «Uno»", got)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "UNO" {
		t.Fatalf("marcas tras segmento 0=%q, esperado [UNO]", m.Mensajes)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	t.Logf("uikit20-toolbar: segmento 0 despacha uno: con título «Uno» leído en callback")

	// Tap en el segmento 2 (centro x=200): IMP de tres:.
	enviarPanB27(t, m, "began", 200, 40)
	enviarPanB27(t, m, "ended", 200, 40)
	if got := leerTituloB69(t, m, imps["tres:"], "tap segmento 2"); got != "Tres" {
		t.Fatalf("segmento 2: título en callback=%q, esperado «Tres»", got)
	}
	if len(m.Mensajes) != 2 || m.Mensajes[1] != "TRES" {
		t.Fatalf("marcas tras segmento 2=%q, esperado [UNO TRES]", m.Mensajes)
	}
	t.Logf("uikit20-toolbar: segmento 2 despacha tres: con título «Tres» leído en callback")

	// (b) Negativo 1: tap en el segmento 3 sin acción (creado por la demo).
	enviarPanB27(t, m, "began", 270, 40)
	enviarPanB27(t, m, "ended", 270, 40)
	if m.Registros.R[15] == imps["uno:"] || m.Registros.R[15] == imps["dos:"] ||
		m.Registros.R[15] == imps["tres:"] {
		t.Fatalf("segmento sin acción despachó: PC=0x%X", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if len(m.Mensajes) != 2 {
		t.Fatalf("segmento sin acción dejó marca: %q", m.Mensajes)
	}

	// Negativo 2: began fuera del rect del toolbar (dentro de la ventana).
	enviarPanB27(t, m, "began", 160, 200)
	if m.panRecogActivo && m.panRecogObj == barObj {
		t.Fatal("began fuera del rect capturó la toolbar")
	}
	if m.Registros.R[15] == imps["uno:"] || m.Registros.R[15] == imps["dos:"] || m.Registros.R[15] == imps["tres:"] {
		t.Fatalf("began fuera despachó a un item: PC=0x%X", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 200)
	if len(m.Mensajes) != 2 {
		t.Fatalf("gesto fuera del rect dejó marca: %q", m.Mensajes)
	}
	cerrarEventoPanB27(m)
	_ = items
	t.Logf("uikit20-negativos: segmento sin acción y fuera del rect sin dispatch ni marca nueva")
}
