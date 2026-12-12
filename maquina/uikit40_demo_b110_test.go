package maquina

import (
	"testing"
)

// cargarUIKit40B110 ejecuta la cuadragésima escena web
// (web/demos/uikit40.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit40B110(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit40")); err != nil {
		t.Fatalf("cargar uikit40: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit40: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraVistasB110 localiza las dos vistas reales de la
// demo por su rect disjunto y comprueba la multilínea declarada
// (NumeroLineas=-1 desde obtenerVista, B28). Rects
// (20,20,280,120) y (20,170,280,120); taps en el centro
// (160,80) y (160,230).
func estructuraVistasB110(t *testing.T, m *Maquina) (vistaUno, vistaDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UITextView" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 120}:
			vistaUno = obj
		case [4]float32{20, 170, 280, 120}:
			vistaDos = obj
		default:
			t.Fatalf("vista 0x%X rect=%v inesperado (esperados (20,20,280,120) y (20,170,280,120))", obj, v.Rect)
		}
		if v.NumeroLineas != -1 {
			t.Fatalf("vista 0x%X NumeroLineas=%d, esperado -1 (multilínea por definición, B28)", obj, v.NumeroLineas)
		}
	}
	if vistaUno == 0 || vistaDos == 0 || vistaUno == vistaDos {
		t.Fatalf("vistas uno=0x%X dos=0x%X, esperadas dos objetos disjuntos", vistaUno, vistaDos)
	}
	return vistaUno, vistaDos
}

// tapVistaDemoB110 hace began+ended en (x,y) cerrando el evento
// entre fases (sin foco por tap en ningún estado, B109).
func tapVistaDemoB110(t *testing.T, m *Maquina, x, y float32) {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, y)
	cerrarEventoPanB27(m)
}

// TestDemoUIKit40B110 ejecuta la cuadragésima escena web: la
// demo crea por svc #7 la ventana y dos UITextView disjuntos
// ((20,20,280,120) y (20,170,280,120), multilínea) con texto
// inicial «Hola» vía setText: (NSString de
// stringWithUTF8String:) y DESHABILITA la primera con
// setEnabled:0 desde su propio código (B109). Sin delegate
// (declarado en B109: la evidencia es el getter). Tras cargar
// (sin fijar UIActiva: la promoción V5 actúa en el primer
// toque): isEnabled/texto por getters de ambos objetos reales
// = false/«Hola» y true/«Hola»; (a) tap (160,80) + insertText:
// «!» + deleteBackward: sobre la DESHABILITADA ⇒ sin cambio de
// texto tras CADA operación (getter inalterado), con la cadena
// normal observable (delta EventosBucle 0); (b) tap (160,230)
// + insertText: equivalente sobre la HABILITADA ⇒ el texto
// cambia exactamente a «Hola!» tras un insert y la operación
// siguiente (delete) lo deja exactamente en «Hola» (efecto
// exactamente-una-vez por getter, como en B109).
func TestDemoUIKit40B110(t *testing.T) {
	m := cargarUIKit40B110(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaUno, vistaDos := estructuraVistasB110(t, m)
	if habilitadoVistaB109(t, m, vistaUno) {
		t.Fatal("isEnabled de la primera vista=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoVistaB109(t, m, vistaDos) {
		t.Fatal("isEnabled de la segunda vista=false, esperado true por defecto (valor cero)")
	}
	if got := textoVistaB109(t, m, vistaUno); got != "Hola" {
		t.Fatalf("texto inicial uno=%q, esperado «Hola» fijado por la demo", got)
	}
	if got := textoVistaB109(t, m, vistaDos); got != "Hola" {
		t.Fatalf("texto inicial dos=%q, esperado «Hola» fijado por la demo", got)
	}
	t.Logf("uikit40-demo: ventana=0x%X uno=0x%X off dos=0x%X on ambos=Hola",
		ventana, vistaUno, vistaDos)

	// (a) Tap + insert + delete sobre la deshabilitada: sin
	// cambio tras CADA operación, cadena normal (delta 0).
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	tapVistaDemoB110(t, m, 160, 80)
	if got := textoVistaB109(t, m, vistaUno); got != "Hola" {
		t.Fatalf("texto tras tap deshabilitada=%q, esperado «Hola» inalterado", got)
	}
	enviarMensajeHLE(t, m, vistaUno, "insertText:", nsTextoB28(t, m, "!", 0x9200), 0, 0)
	if m.EventoActivo {
		t.Fatal("insertText: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := textoVistaB109(t, m, vistaUno); got != "Hola" {
		t.Fatalf("texto tras insert deshabilitado=%q, esperado «Hola» sin edición", got)
	}
	enviarMensajeHLE(t, m, vistaUno, "deleteBackward:", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("deleteBackward: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := textoVistaB109(t, m, vistaUno); got != "Hola" {
		t.Fatalf("texto tras delete deshabilitado=%q, esperado «Hola» sin edición", got)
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

	// (b) Tap + insert + delete sobre la habilitada: efecto
	// exactamente una vez por operación, fijado por getter.
	eventos1 := m.HLE.EventosBucle
	tapVistaDemoB110(t, m, 160, 230)
	enviarMensajeHLE(t, m, vistaDos, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if got := textoVistaB109(t, m, vistaDos); got != "Hola!" {
		t.Fatalf("texto tras insert habilitado=%q, esperado «Hola!» exacto (una sola inserción)", got)
	}
	enviarMensajeHLE(t, m, vistaDos, "deleteBackward:", 0, 0, 0)
	if got := textoVistaB109(t, m, vistaDos); got != "Hola" {
		t.Fatalf("texto tras delete habilitado=%q, esperado «Hola» exacto (una sola runa)", got)
	}
	if got := textoVistaB109(t, m, vistaUno); got != "Hola" {
		t.Fatalf("texto de la deshabilitada contaminado=%q, esperado «Hola» intacto", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("habilitado: delta EventosBucle=%d, esperado 0 (sin dispatch modelado en esta superficie, declarado B109)", delta)
	}
	t.Logf("uikit40-taps: deshabilitada sin cambio tras tap/insert/delete; habilitada Hola! y vuelta a Hola una vez")
}
