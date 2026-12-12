package maquina

import (
	"testing"
)

// cargarUIKit30B90 ejecuta la trigésima escena web
// (web/demos/uikit30.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit30B90(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit30")); err != nil {
		t.Fatalf("cargar uikit30: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit30: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraEnabledB90 localiza la toolbar de la demo
// (20,20,290,40; segmentos de 145 pt desde x=20: seg0
// deshabilitado x∈[20,165), seg1 habilitado x∈[165,310]) y sus
// dos items en orden.
func estructuraEnabledB90(t *testing.T, m *Maquina) (toolbarObj uint32, items []uint32, impUno, impDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIToolbar" {
			toolbarObj = obj
		}
	}
	if toolbarObj == 0 {
		t.Fatal("la demo no creó la UIToolbar")
	}
	barra := m.HLE.Vistas[toolbarObj]
	if barra.Rect != [4]float32{20, 20, 290, 40} || barra.Padre != ventana {
		t.Fatalf("toolbar rect=%v padre=0x%X, esperado (20,20,290,40) de 0x%X",
			barra.Rect, barra.Padre, ventana)
	}
	items = append(items, barra.ToolbarItems...)
	if len(items) != 2 || items[0] == items[1] {
		t.Fatalf("items=%v, esperados 2 objetos distintos en orden", items)
	}
	for i, it := range items {
		inst := m.HLE.Instancias[it]
		bar := m.HLE.ItemsBarra[it]
		expTit, expAcc := []string{"Uno", "Dos"}[i], []string{"uno:", "dos:"}[i]
		if inst != "UIBarButtonItem" || bar == nil || bar.Titulo != expTit || bar.Accion != expAcc {
			t.Fatalf("item[%d] clase=%q modelo=%+v, esperado UIBarButtonItem %q/%q", i, inst, bar, expTit, expAcc)
		}
	}
	impUno = m.HLE.Metodos["UIBarButtonItem"]["uno:"]
	impDos = m.HLE.Metodos["UIBarButtonItem"]["dos:"]
	if impUno == 0 || impDos == 0 || impUno == impDos {
		t.Fatalf("IMPs uno=0x%X dos=0x%X, esperados registrados y distintos", impUno, impDos)
	}
	return toolbarObj, items, impUno, impDos
}

// TestDemoUIKit30B90 ejecuta la trigésima escena web: la demo
// crea por svc #7 la ventana, una UIToolbar (20,20,290,40) con
// dos UIBarButtonItem (IMPs que leen title y marcan UNO/DOS)
// fijados vía setItems: y DESHABILITA el primero con
// setEnabled:0 desde su propio código (B89; superficie elegida:
// toolbar —la nav bar B83 queda cubierta por sus tests B89—).
// Tras cargar (sin fijar UIActiva: la promoción V5 actúa en el
// primer toque): isEnabled por getter = false/true en los dos
// objetos reales; (a) tap completo en el segmento deshabilitado
// (centro x=92) ⇒ sin captura ni marca de su IMP, con la cadena
// normal observable (ToquesEntregados crece); (b) tap en el
// segmento habilitado (x=237) ⇒ su marca, exactamente una vez.
func TestDemoUIKit30B90(t *testing.T) {
	m := cargarUIKit30B90(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	toolbarObj, items, impUno, impDos := estructuraEnabledB90(t, m)
	if habilitadoItemB89(t, m, items[0]) {
		t.Fatal("isEnabled del primer item=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoItemB89(t, m, items[1]) {
		t.Fatal("isEnabled del segundo item=false, esperado true por defecto")
	}
	t.Logf("uikit30-demo: ventana=0x%X toolbar=0x%X items=%v uno@0x%X off dos@0x%X on",
		ventana, toolbarObj, items, impUno, impDos)

	// (a) Segmento deshabilitado: sin captura ni marca; la cadena
	// normal observable (ToquesEntregados crece sin IMP de item).
	entregados0 := m.ToquesEntregados
	enviarPanB27(t, m, "began", 92, 40)
	if m.toolbarActivo {
		t.Fatal("began en segmento deshabilitado capturó la toolbar")
	}
	enviarPanB27(t, m, "ended", 92, 40)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("segmento deshabilitado despachó: PC=0x%X, esperado ningún IMP de item", pc)
	}
	drenarEventoRealB80(t, m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("segmento deshabilitado dejó marcas=%q, esperado ninguna", m.Mensajes)
	}
	if got := m.ToquesEntregados; got <= entregados0 {
		t.Fatalf("cadena normal: ToquesEntregados=%d, esperado > %d (el tap siguió su camino)", got, entregados0)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// (b) Segmento habilitado: captura y su marca, exactamente una vez.
	enviarPanB27(t, m, "began", 237, 40)
	if !m.toolbarActivo || m.toolbarObj != toolbarObj {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado la toolbar capturada", m.toolbarActivo, m.toolbarObj)
	}
	enviarPanB27(t, m, "ended", 237, 40)
	if pc := m.Registros.R[15]; pc != impDos {
		t.Fatalf("segmento habilitado: PC=0x%X, esperado IMP Dos 0x%X primero", pc, impDos)
	}
	// B90-condición (patrón B69): parada en IMP+0x10, justo tras
	// el svc #7 del getter title; R0 ahí es el NSString «Dos»
	// real del item de la demo. Solo entonces se drena a la marca.
	for i := 0; i < 40 && m.Registros.R[15] != impDos+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impDos+0x10 {
		t.Fatalf("el IMP no alcanzó el retorno del getter title (PC=0x%X)", m.Registros.R[15])
	}
	tituloPtr := m.Registros.R[0]
	tituloItem := m.HLE.ItemsBarra[items[1]]
	if tituloPtr != tituloItem.TituloPtr {
		t.Fatalf("title en callback=0x%X, esperado la identidad del título de la demo 0x%X", tituloPtr, tituloItem.TituloPtr)
	}
	if texto, ok := m.hleTextoNSString(tituloPtr); !ok || texto != "Dos" {
		t.Fatalf("contenido del title leído en callback=%q (ok=%v), esperado «Dos»", texto, ok)
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "DOS") {
		t.Fatalf("segmento habilitado: marcas=%q, esperado [DOS] exactamente una vez", m.Mensajes)
	}
	if m.toolbarActivo {
		t.Fatal("la captura de la toolbar no se limpió tras el ended")
	}
	t.Logf("uikit30-taps: deshabilitado sin captura ni marca; habilitado DOS una vez")
}
