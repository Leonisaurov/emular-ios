package maquina

import (
	"testing"
)

// cargarUIKit39B108 ejecuta la trigésima novena escena web
// (web/demos/uikit39.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit39B108(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit39")); err != nil {
		t.Fatalf("cargar uikit39: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit39: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraCamposB108 localiza los dos campos reales de la
// demo por su rect disjunto. Rects (20,20,280,44) y
// (20,90,280,44); taps en el centro (160,42) y (160,112).
func estructuraCamposB108(t *testing.T, m *Maquina) (campoUno, campoDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UITextField" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 44}:
			campoUno = obj
		case [4]float32{20, 90, 280, 44}:
			campoDos = obj
		default:
			t.Fatalf("campo 0x%X rect=%v inesperado (esperados (20,20,280,44) y (20,90,280,44))", obj, v.Rect)
		}
	}
	if campoUno == 0 || campoDos == 0 || campoUno == campoDos {
		t.Fatalf("campos uno=0x%X dos=0x%X, esperados dos objetos disjuntos", campoUno, campoDos)
	}
	return campoUno, campoDos
}

// tapCampoDemoB108 hace began+ended en (x,y) cerrando el evento
// entre fases (sin foco por tap en ningún estado, B107).
func tapCampoDemoB108(t *testing.T, m *Maquina, x, y float32) {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, y)
	cerrarEventoPanB27(m)
}

// TestDemoUIKit39B108 ejecuta la trigésima novena escena web:
// la demo crea por svc #7 la ventana y dos UITextField
// disjuntos ((20,20,280,44) y (20,90,280,44)) con texto inicial
// «Hola» vía setText: (NSString de stringWithUTF8String:) y
// DESHABILITA el primero con setEnabled:0 desde su propio
// código (B107). Sin delegate (esta superficie no modela
// delegate de edición del campo: la evidencia es el getter).
// Tras cargar (sin fijar UIActiva: la promoción V5 actúa en el
// primer toque): isEnabled/texto por getters de ambos objetos
// reales = false/«Hola» y true/«Hola»; (a) tap (160,42) +
// insertText: «!» + deleteBackward: sobre el DESHABILITADO ⇒
// sin cambio de texto tras CADA operación (getter inalterado),
// con la cadena normal observable (delta EventosBucle 0); (b)
// tap (160,112) + insertText: equivalente sobre el HABILITADO
// ⇒ el texto cambia exactamente a «Hola!» tras un insert y la
// operación siguiente (delete) lo deja exactamente en «Hola»
// (efecto exactamente-una-vez por getter, como en B107).
func TestDemoUIKit39B108(t *testing.T) {
	m := cargarUIKit39B108(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	campoUno, campoDos := estructuraCamposB108(t, m)
	if habilitadoCampoB107(t, m, campoUno) {
		t.Fatal("isEnabled del primer campo=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoCampoB107(t, m, campoDos) {
		t.Fatal("isEnabled del segundo campo=false, esperado true por defecto (valor cero)")
	}
	if got := textoCampoB107(t, m, campoUno); got != "Hola" {
		t.Fatalf("texto inicial uno=%q, esperado «Hola» fijado por la demo", got)
	}
	if got := textoCampoB107(t, m, campoDos); got != "Hola" {
		t.Fatalf("texto inicial dos=%q, esperado «Hola» fijado por la demo", got)
	}
	t.Logf("uikit39-demo: ventana=0x%X uno=0x%X off dos=0x%X on ambos=Hola",
		ventana, campoUno, campoDos)

	// (a) Tap + insert + delete sobre el deshabilitado: sin
	// cambio tras CADA operación, cadena normal (delta 0).
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	tapCampoDemoB108(t, m, 160, 42)
	if got := textoCampoB107(t, m, campoUno); got != "Hola" {
		t.Fatalf("texto tras tap deshabilitado=%q, esperado «Hola» inalterado", got)
	}
	enviarMensajeHLE(t, m, campoUno, "insertText:", nsTextoB28(t, m, "!", 0x9200), 0, 0)
	if m.EventoActivo {
		t.Fatal("insertText: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := textoCampoB107(t, m, campoUno); got != "Hola" {
		t.Fatalf("texto tras insert deshabilitado=%q, esperado «Hola» sin edición", got)
	}
	enviarMensajeHLE(t, m, campoUno, "deleteBackward:", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("deleteBackward: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := textoCampoB107(t, m, campoUno); got != "Hola" {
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

	// (b) Tap + insert + delete sobre el habilitado: efecto
	// exactamente una vez por operación, fijado por getter.
	eventos1 := m.HLE.EventosBucle
	tapCampoDemoB108(t, m, 160, 112)
	enviarMensajeHLE(t, m, campoDos, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if got := textoCampoB107(t, m, campoDos); got != "Hola!" {
		t.Fatalf("texto tras insert habilitado=%q, esperado «Hola!» exacto (una sola inserción)", got)
	}
	enviarMensajeHLE(t, m, campoDos, "deleteBackward:", 0, 0, 0)
	if got := textoCampoB107(t, m, campoDos); got != "Hola" {
		t.Fatalf("texto tras delete habilitado=%q, esperado «Hola» exacto (una sola runa)", got)
	}
	if got := textoCampoB107(t, m, campoUno); got != "Hola" {
		t.Fatalf("texto del deshabilitado contaminado=%q, esperado «Hola» intacto", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("habilitado: delta EventosBucle=%d, esperado 0 (sin dispatch modelado en esta superficie, declarado B107)", delta)
	}
	t.Logf("uikit39-taps: deshabilitado sin cambio tras tap/insert/delete; habilitado Hola! y vuelta a Hola una vez")
}
