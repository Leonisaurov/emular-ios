package maquina

import (
	"testing"
)

// cargarUIKit23B75 ejecuta la vigesimotercera escena web
// (web/demos/uikit23.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit23B75(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit23")); err != nil {
		t.Fatalf("cargar uikit23: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit23: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraRefreshB75 localiza el UIRefreshControl creado por la
// demo (sin fijar nada a mano).
func estructuraRefreshB75(t *testing.T, m *Maquina) (refreshObj uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIRefreshControl" {
			refreshObj = obj
		}
	}
	if refreshObj == 0 {
		t.Fatal("la demo no creó el UIRefreshControl")
	}
	vista := m.HLE.Vistas[refreshObj]
	if vista.Rect != [4]float32{20, 20, 280, 36} || vista.Padre != ventana {
		t.Fatalf("refresh rect=%v padre=0x%X, esperado (20,20,280,36) de 0x%X",
			vista.Rect, vista.Padre, ventana)
	}
	return refreshObj
}

// TestDemoUIKit23B75 ejecuta la vigesimotercera escena
// web: la demo crea por svc #7 la ventana y un UIRefreshControl
// con frame, le fija su título con setAttributedTitle: (NSString
// creado por la propia demo con stringWithUTF8String:) y lo pone
// a refrescar con beginRefreshing — semántica exacta de B74. Sin
// IMPs ni marcas: la evidencia es el estado leído por getters
// svc #7 del objeto real de la demo (declarado en B75). Tras
// cargar (sin fijar UIActiva):
//
//	(a) attributedTitle == el fijado por la demo (identidad del
//	    puntero del modelo y contenido «Actualizando») e
//	    isRefreshing == true, ambos leídos por getter;
//	(b) control: endRefreshing por dispatch ⇒ isRefreshing false
//	    por getter, y un segundo beginRefreshing ⇒ true.
func TestDemoUIKit23B75(t *testing.T) {
	m := cargarUIKit23B75(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	refreshObj := estructuraRefreshB75(t, m)
	vista := m.HLE.Vistas[refreshObj]

	// (a) Título e isRefreshing leídos por getter del objeto real.
	tituloPtr := tituloPtrB74(t, m, refreshObj)
	if tituloPtr == 0 {
		t.Fatal("attributedTitle=0 tras cargar, esperado el título fijado por la demo")
	}
	if tituloPtr != vista.TituloAtrPtr {
		t.Fatalf("attributedTitle=0x%X, esperado la identidad del modelo 0x%X", tituloPtr, vista.TituloAtrPtr)
	}
	if got := m.HLE.Instancias[tituloPtr]; got != "NSString" {
		t.Fatalf("clase del título=%q, esperado NSString creado por la demo", got)
	}
	if got := m.claveDeObjeto(tituloPtr); got != "Actualizando" {
		t.Fatalf("contenido del título=%q, esperado «Actualizando»", got)
	}
	if vista.TituloAtr != "Actualizando" {
		t.Fatalf("modelo TituloAtr=%q, esperado «Actualizando»", vista.TituloAtr)
	}
	if !refrescandoB74(t, m, refreshObj) || !vista.Refrescando {
		t.Fatalf("isRefreshing tras cargar=false (getter/modelo), esperado true fijado por la demo")
	}
	t.Logf("uikit23-demo: ventana=0x%X refresh=0x%X titulo=0x%X refrescando por la demo",
		ventana, refreshObj, tituloPtr)

	// (b) Control: endRefreshing por dispatch y segundo begin.
	enviarMensajeHLE(t, m, refreshObj, "endRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, refreshObj) || vista.Refrescando {
		t.Fatal("tras endRefreshing por dispatch sigue refrescando")
	}
	enviarMensajeHLE(t, m, refreshObj, "beginRefreshing", 0, 0, 0)
	if !refrescandoB74(t, m, refreshObj) || !vista.Refrescando {
		t.Fatal("el segundo beginRefreshing no volvió a true")
	}
	// El título no cambia con el ciclo begin/end.
	if got := tituloPtrB74(t, m, refreshObj); got != tituloPtr {
		t.Fatalf("attributedTitle tras el ciclo=0x%X, esperado el mismo 0x%X", got, tituloPtr)
	}
	t.Logf("uikit23-refresh: titulo e isRefreshing leidos por getter; end->false y begin->true por dispatch")
}
