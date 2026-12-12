package maquina

import (
	"testing"
)

// cargarUIKit41B112 ejecuta la cuadragésima primera escena web
// (web/demos/uikit41.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit41B112(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit41")); err != nil {
		t.Fatalf("cargar uikit41: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit41: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraDateB112 localiza los dos date pickers reales de la
// demo por su rect disjunto. Rects (20,20,280,120) y
// (20,170,280,120); taps en el centro (160,80) y (160,230).
func estructuraDateB112(t *testing.T, m *Maquina) (dateUno, dateDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UIDatePicker" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 120}:
			dateUno = obj
		case [4]float32{20, 170, 280, 120}:
			dateDos = obj
		default:
			t.Fatalf("date picker 0x%X rect=%v inesperado (esperados (20,20,280,120) y (20,170,280,120))", obj, v.Rect)
		}
	}
	if dateUno == 0 || dateDos == 0 || dateUno == dateDos {
		t.Fatalf("date pickers uno=0x%X dos=0x%X, esperados dos objetos disjuntos", dateUno, dateDos)
	}
	return dateUno, dateDos
}

// tapFechaDemoB112 hace began+ended en (x,y) cerrando el evento
// entre fases (sin candidato de gestos en esta superficie: el
// tap es genérico en ambos estados).
func tapFechaDemoB112(t *testing.T, m *Maquina, x, y float32) {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, y)
	cerrarEventoPanB27(m)
}

// TestDemoUIKit41B112 ejecuta la cuadragésima primera escena
// web: la demo crea por svc #7 la ventana y dos UIDatePicker
// disjuntos ((20,20,280,120) y (20,170,280,120)) fijando en
// ambos modo 3 y duración 3600 SOLO con
// setDatePickerMode:/setCountDownDuration: (superficie
// B76/B111) y DESHABILITA el primero con setEnabled:0 DESPUÉS
// de fijar sus valores (orden obligado: deshabilitar antes
// bloquearía sus propios setters por la guarda B111). Sin
// metodos: sin candidato de gestos ni delegate en esta
// superficie, la escena prueba los setters por getters. Tras
// cargar (sin fijar UIActiva: la promoción V5 actúa en el
// primer toque): isEnabled/modo/duración por getters de ambos
// objetos reales = false/3/3600 y true/3/3600; (a) tap (160,80)
// + setters a modo 1/duración 60 sobre el DESHABILITADO ⇒ sin
// mutación tras CADA setter (getters inalterados), cadena
// normal observable (delta EventosBucle 0; tap genérico); (b)
// tap (160,230) + setters equivalentes sobre el HABILITADO ⇒
// modo y duración cambian exactamente a 1 y 60 tras cada
// setter (efecto exactamente-una-vez por getter, como en B111).
func TestDemoUIKit41B112(t *testing.T) {
	m := cargarUIKit41B112(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	dateUno, dateDos := estructuraDateB112(t, m)
	if habilitadoFechaB111(t, m, dateUno) {
		t.Fatal("isEnabled del primer date picker=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoFechaB111(t, m, dateDos) {
		t.Fatal("isEnabled del segundo date picker=false, esperado true por defecto (valor cero)")
	}
	for _, par := range []struct {
		obj  uint32
		nome string
	}{{dateUno, "uno"}, {dateDos, "dos"}} {
		if got := modoB76(t, m, par.obj); got != 3 {
			t.Fatalf("modo inicial %s=%d, esperado 3 fijado por la demo", par.nome, got)
		}
		if got := duracionB76(t, m, par.obj); got != 3600 {
			t.Fatalf("duración inicial %s=%d, esperada 3600 fijada por la demo", par.nome, got)
		}
	}
	t.Logf("uikit41-demo: ventana=0x%X uno=0x%X off dos=0x%X on ambos=3/3600",
		ventana, dateUno, dateDos)

	// (a) Tap + setters sobre el deshabilitado: sin mutación
	// tras CADA setter, cadena normal (delta 0).
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	tapFechaDemoB112(t, m, 160, 80)
	if got := modoB76(t, m, dateUno); got != 3 {
		t.Fatalf("modo tras tap deshabilitado=%d, esperado 3 inalterado", got)
	}
	enviarMensajeHLE(t, m, dateUno, "setDatePickerMode:", 1, 0, 0)
	if m.EventoActivo {
		t.Fatal("setDatePickerMode: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := modoB76(t, m, dateUno); got != 3 {
		t.Fatalf("modo tras setter deshabilitado=%d, esperado 3 sin mutación", got)
	}
	enviarMensajeHLE(t, m, dateUno, "setCountDownDuration:", 60, 0, 0)
	if m.EventoActivo {
		t.Fatal("setCountDownDuration: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := duracionB76(t, m, dateUno); got != 3600 {
		t.Fatalf("duración tras setter deshabilitado=%d, esperada 3600 sin mutación", got)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("operaciones deshabilitadas dejaron marcas=%q, esperado ninguna", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if got := m.ToquesEntregados; got <= entregados0 {
		t.Fatalf("cadena normal: ToquesEntregados=%d, esperado > %d (el tap siguió su camino)", got, entregados0)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// (b) Tap + setters sobre el habilitado: efecto exactamente
	// una vez por setter, fijado por getters exactos.
	eventos1 := m.HLE.EventosBucle
	tapFechaDemoB112(t, m, 160, 230)
	enviarMensajeHLE(t, m, dateDos, "setDatePickerMode:", 1, 0, 0)
	if got := modoB76(t, m, dateDos); got != 1 {
		t.Fatalf("modo tras setter habilitado=%d, esperado 1 exacto (una sola fijación)", got)
	}
	enviarMensajeHLE(t, m, dateDos, "setCountDownDuration:", 60, 0, 0)
	if got := duracionB76(t, m, dateDos); got != 60 {
		t.Fatalf("duración tras setter habilitado=%d, esperada 60 exacta (una sola fijación)", got)
	}
	if got := modoB76(t, m, dateUno); got != 3 {
		t.Fatalf("modo del deshabilitado contaminado=%d, esperado 3 intacto", got)
	}
	if got := duracionB76(t, m, dateUno); got != 3600 {
		t.Fatalf("duración del deshabilitado contaminada=%d, esperada 3600 intacta", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("habilitado: delta EventosBucle=%d, esperado 0 (sin dispatch modelado en esta superficie, declarado B111)", delta)
	}
	t.Logf("uikit41-taps: deshabilitado sin mutación tras tap/setters; habilitado 1/60 exactos una vez")
}
