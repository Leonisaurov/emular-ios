package maquina

import (
	"math"
	"testing"
)

func habilitadoVistaB109(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

func textoVistaB109(t *testing.T, m *Maquina, obj uint32) string {
	t.Helper()
	return textoGetterB56(t, m, obj)
}

// completarVistaGenericaB109 dota a la máquina del fixture B28
// de la vista genérica VistaPrueba observable (PCs 0x710x).
func completarVistaGenericaB109(m *Maquina) {
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:":     0x7100,
		"touchesMoved:withEvent:":     0x7101,
		"touchesBegan:withEvent:":     0x7102,
		"touchesCancelled:withEvent:": 0x7103,
	}
}

// tapVistaB109 hace began+ended en (100,60) cerrando el evento
// genérico entre fases y devuelve el PC tras ended. Fixture B28:
// rect (0,0,200,120).
func tapVistaB109(t *testing.T, m *Maquina) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", 100, 60)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 100, 60)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestTextViewEnabledRoundTripB109: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista de la vista de texto —
// ese caso solo crea recognizers/botón/stepper; la suya es
// perezosa vía obtenerVista y el getter no la crea tampoco,
// devuelve true), round-trip discriminante con basura ≠0 y flag
// por objeto sin contagio entre dos vistas en la misma máquina.
func TestTextViewEnabledRoundTripB109(t *testing.T) {
	m, vistaA := crearTextViewB28(t)
	// Segunda vista de texto en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	vistaB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(120))
	enviarMensajeHLE(t, m, vistaB, "initWithFrame:", 0, math.Float32bits(150), scratch)
	m.HLE.Vistas[vistaB].Padre = 0x8000
	m.HLE.Vistas[vistaB].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, vistaB)

	if !habilitadoVistaB109(t, m, vistaA) || !habilitadoVistaB109(t, m, vistaB) {
		t.Fatal("defecto: alguna vista de texto nace deshabilitada, esperado true en ambas")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista de texto (debe ser perezosa)")
	}
	if !habilitadoVistaB109(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista de texto (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, vistaA, "setEnabled:", 0, 0, 0)
	if habilitadoVistaB109(t, m, vistaA) || !m.HLE.Vistas[vistaA].TextoViewDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitada por getter/modelo")
	}
	if !habilitadoVistaB109(t, m, vistaB) {
		t.Fatal("contagio: la otra vista de texto se deshabilitó con esta")
	}
	enviarMensajeHLE(t, m, vistaA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoVistaB109(t, m, vistaA) {
		t.Fatal("basura ≠0 no reactivó la vista (esperado true como B70/B89/B91/B93/B95/B97/B99/B101/B103/B105/B107)")
	}
	enviarMensajeHLE(t, m, vistaA, "setEnabled:", 0, 0, 0)
	if habilitadoVistaB109(t, m, vistaA) || !habilitadoVistaB109(t, m, vistaB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("textview-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestTextViewEnabledDeshabilitadoB109: con false, el tap
// completo no gana foco/edición (este modelo no tiene foco por
// tap: ambos estados caen a la genérica —declarado—) y la
// edición por runas (insertText:/deleteBackward:) NO cambia el
// texto (getter antes/después tras cada operación). EVENTOS
// declarados: ninguno hoy —sin campo delegado de UITextView en
// VistaUI, sin rama setDelegate: ni addTarget: para esta clase
// (grep del modelo, declarado)—: delta EventosBucle 0 en ambos
// estados y sin evento abierto, con continuación normal
// observable (0x7102/0x7100). Rehabilitar con setEnabled:1
// restaura la edición con efecto exactamente una vez por
// operación (getter exacto tras insert y tras delete).
func TestTextViewEnabledDeshabilitadoB109(t *testing.T) {
	m, obj := crearTextViewB28(t)
	completarVistaGenericaB109(m)
	enviarMensajeHLE(t, m, obj, "setText:", nsTextoB28(t, m, "Hola", 0x9200), 0, 0)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 100, 60)
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitada: PC=0x%X, esperado continuación normal 0x7102 (sin foco por tap en ningún estado)", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 100, 60)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended deshabilitada: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if got := textoVistaB109(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras tap deshabilitada=%q, esperado «Hola» inalterado", got)
	}
	// Edición por runas deshabilitado: ni inserta ni borra.
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if m.EventoActivo {
		t.Fatal("insertText: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := textoVistaB109(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras insertText: deshabilitado=%q, esperado «Hola» sin edición", got)
	}
	enviarMensajeHLE(t, m, obj, "deleteBackward:", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("deleteBackward: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := textoVistaB109(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras deleteBackward: deshabilitado=%q, esperado «Hola» sin edición", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Rehabilitar: la edición vuelve con efecto exactamente una vez
	// por operación (insert «!» una sola vez; delete una sola runa).
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9300), 0, 0)
	if got := textoVistaB109(t, m, obj); got != "Hola!" {
		t.Fatalf("texto tras insert rehabilitado=%q, esperado «Hola!» exacto (una sola inserción)", got)
	}
	enviarMensajeHLE(t, m, obj, "deleteBackward:", 0, 0, 0)
	if got := textoVistaB109(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras delete rehabilitado=%q, esperado «Hola» exacto (una sola runa)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("rehabilitado: delta EventosBucle=%d, esperado 0 (esta superficie no despacha eventos de edición hoy, declarado)", delta)
	}
	if pc := tapVistaB109(t, m); pc != 0x7100 {
		t.Fatalf("tap rehabilitado: PC=0x%X, esperado 0x7100 genérica (el tap no enfoca en ningún estado)", pc)
	}
	if got := textoVistaB109(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras tap rehabilitado=%q, esperado «Hola» inalterado", got)
	}
	t.Logf("textview-enabled-servicio: deshabilitado sin edición ni dispatch; rehabilitado efecto una vez")
}

// TestTextViewEnabledMitadVecinoB109: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended + intento de edición)
// sin edición ni dispatch, tap posterior tampoco hasta
// rehabilitar (que restaura una vez); y una vista deshabilitada
// SUPERPUESTA sobre un botón habilitado (mismo rect) NO lo
// bloquea (su IMP despacha con delta total == 1, solo el botón).
func TestTextViewEnabledMitadVecinoB109(t *testing.T) {
	m, obj := crearTextViewB28(t)
	completarVistaGenericaB109(m)
	enviarMensajeHLE(t, m, obj, "setText:", nsTextoB28(t, m, "Hola", 0x9200), 0, 0)
	enviarPanB27(t, m, "began", 100, 60)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if m.EventoActivo {
		t.Fatal("mitad: insertText: tras disable abrió evento")
	}
	enviarPanB27(t, m, "ended", 100, 60)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if got := textoVistaB109(t, m, obj); got != "Hola" {
		t.Fatalf("mitad de gesto: texto=%q, esperado «Hola» sin edición", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	// Tap posterior deshabilitado: tampoco edita.
	if pc := tapVistaB109(t, m); pc != 0x7100 {
		t.Fatalf("tap posterior deshabilitado: PC=0x%X, esperado 0x7100 genérica", pc)
	}
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "?", 0x9300), 0, 0)
	if got := textoVistaB109(t, m, obj); got != "Hola" {
		t.Fatalf("tap posterior: texto=%q, esperado «Hola» inalterado", got)
	}
	// Rehabilitar tras la mitad: la edición vuelve una vez.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9380), 0, 0)
	if got := textoVistaB109(t, m, obj); got != "Hola!" {
		t.Fatalf("rehabilitado tras mitad: texto=%q, esperado «Hola!» (una sola inserción)", got)
	}

	// Superpuesto deshabilitado sobre botón habilitado (mismo
	// rect (0,0,200,120)): el botón despacha igual debajo.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
	btn := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(120))
	enviarMensajeHLE(t, m, btn, "setFrame:", 0, 0, scratch)
	m.HLE.Clases[0x6007] = "DelegadoBotonLocal"
	m.HLE.Metodos["DelegadoBotonLocal"] = map[string]uint32{"accionBoton:": impBotonAB91}
	enviarMensajeHLE(t, m, 0x6007, "alloc", 0, 0, 0)
	delegBtn := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9400, "accionBoton:")
	enviarMensajeHLE(t, m, btn, "addTarget:action:forControlEvents:", delegBtn, 0x9400, 0)
	eventos1 := m.HLE.EventosBucle
	if pc := tapVistaB109(t, m); pc != impBotonAB91 {
		t.Fatalf("superpuesta deshabilitada bloqueó al botón: PC=0x%X, esperado IMP botón 0x%X", pc, impBotonAB91)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("botón bajo superpuesta: delta EventosBucle=%d, esperado exactamente 1 (solo el botón)", delta)
	}
	if got := textoVistaB109(t, m, obj); got != "Hola!" {
		t.Fatalf("texto de la superpuesta deshabilitada=%q, esperado «Hola!» inalterado", got)
	}
	t.Logf("textview-enabled-mitad-vecino: mitad sin edición ni dispatch y superpuesta no bloquea al botón")
}
