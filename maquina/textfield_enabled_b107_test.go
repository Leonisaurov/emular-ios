package maquina

import (
	"math"
	"testing"
)

func habilitadoCampoB107(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

func textoCampoB107(t *testing.T, m *Maquina, obj uint32) string {
	t.Helper()
	return textoGetterB56(t, m, obj)
}

// completarVistaGenericaB107 dota a la máquina del fixture B31
// de la vista genérica VistaPrueba observable (PCs 0x710x).
func completarVistaGenericaB107(m *Maquina) {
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

// tapCampoB107 hace began+ended en (120,36) cerrando el evento
// genérico entre fases y devuelve el PC tras ended. Fixture B31:
// rect (20,20,200,32).
func tapCampoB107(t *testing.T, m *Maquina) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", 120, 36)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 120, 36)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestTextFieldEnabledRoundTripB107: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista del campo —ese caso solo
// crea recognizers/botón/stepper— y el getter no la crea
// tampoco, devuelve true), round-trip discriminante con basura
// ≠0 y flag por objeto sin contagio entre dos campos en la misma
// máquina.
func TestTextFieldEnabledRoundTripB107(t *testing.T) {
	m, campoA := crearTextFieldB31(t)
	// Segundo campo en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	campoB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(32))
	enviarMensajeHLE(t, m, campoB, "initWithFrame:", math.Float32bits(20), math.Float32bits(60), scratch)
	m.HLE.Vistas[campoB].Padre = 0x8000
	m.HLE.Vistas[campoB].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, campoB)

	if !habilitadoCampoB107(t, m, campoA) || !habilitadoCampoB107(t, m, campoB) {
		t.Fatal("defecto: algún campo nace deshabilitado, esperado true en ambos")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del campo (debe ser perezosa)")
	}
	if !habilitadoCampoB107(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del campo (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, campoA, "setEnabled:", 0, 0, 0)
	if habilitadoCampoB107(t, m, campoA) || !m.HLE.Vistas[campoA].CampoDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoCampoB107(t, m, campoB) {
		t.Fatal("contagio: el otro campo se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, campoA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoCampoB107(t, m, campoA) {
		t.Fatal("basura ≠0 no reactivó el campo (esperado true como B70/B89/B91/B93/B95/B97/B99/B101/B103/B105)")
	}
	enviarMensajeHLE(t, m, campoA, "setEnabled:", 0, 0, 0)
	if habilitadoCampoB107(t, m, campoA) || !habilitadoCampoB107(t, m, campoB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("textfield-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestTextFieldEnabledDeshabilitadoB107: con false, el tap
// completo no gana foco/edición (este modelo no tiene foco por
// tap: ambos estados caen a la genérica —declarado—) y la
// edición por runas (insertText:/deleteBackward:) NO cambia el
// texto (getter antes/después) ni dispara ningún evento —esta
// superficie NO modela delegate de edición del campo (sin
// textField:didChange ni control events hoy, declarado): delta
// EventosBucle 0 en ambos estados—, con continuación normal
// observable (0x7102/0x7100). Rehabilitar con setEnabled:1
// restaura la edición con su efecto exactamente una vez por
// operación (getter exacto tras insert y tras delete).
func TestTextFieldEnabledDeshabilitadoB107(t *testing.T) {
	m, obj := crearTextFieldB31(t)
	completarVistaGenericaB107(m)
	enviarMensajeHLE(t, m, obj, "setText:", nsTextoB28(t, m, "Hola", 0x9200), 0, 0)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 120, 36)
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitado: PC=0x%X, esperado continuación normal 0x7102 (sin foco por tap en ningún estado)", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 120, 36)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended deshabilitado: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if got := textoCampoB107(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras tap deshabilitado=%q, esperado «Hola» inalterado", got)
	}
	// Edición por runas deshabilitado: ni inserta ni borra.
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if m.EventoActivo {
		t.Fatal("insertText: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := textoCampoB107(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras insertText: deshabilitado=%q, esperado «Hola» sin edición", got)
	}
	enviarMensajeHLE(t, m, obj, "deleteBackward:", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("deleteBackward: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := textoCampoB107(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras deleteBackward: deshabilitado=%q, esperado «Hola» sin edición", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Rehabilitar: la edición vuelve con efecto exactamente una vez
	// por operación (insert «!» una sola vez; delete una sola runa).
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9300), 0, 0)
	if got := textoCampoB107(t, m, obj); got != "Hola!" {
		t.Fatalf("texto tras insert rehabilitado=%q, esperado «Hola!» exacto (una sola inserción)", got)
	}
	enviarMensajeHLE(t, m, obj, "deleteBackward:", 0, 0, 0)
	if got := textoCampoB107(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras delete rehabilitado=%q, esperado «Hola» exacto (una sola runa)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("rehabilitado: delta EventosBucle=%d, esperado 0 (esta superficie no despacha eventos de edición hoy, declarado)", delta)
	}
	// El tap rehabilitado tampoco enfoca (sin foco por tap): genérica.
	if pc := tapCampoB107(t, m); pc != 0x7100 {
		t.Fatalf("tap rehabilitado: PC=0x%X, esperado 0x7100 genérica (el tap no enfoca en ningún estado)", pc)
	}
	if got := textoCampoB107(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras tap rehabilitado=%q, esperado «Hola» inalterado", got)
	}
	t.Logf("textfield-enabled-servicio: deshabilitado sin edición ni dispatch; rehabilitado efecto una vez")
}

// TestTextFieldEnabledMitadVecinoB107: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended + intento de edición)
// sin edición ni dispatch, tap posterior tampoco hasta
// rehabilitar (que restaura una vez); y un campo deshabilitado
// SUPERPUESTO sobre un botón habilitado (mismo rect) NO lo
// bloquea (su IMP despacha con delta total == 1, solo el botón).
func TestTextFieldEnabledMitadVecinoB107(t *testing.T) {
	m, obj := crearTextFieldB31(t)
	completarVistaGenericaB107(m)
	enviarMensajeHLE(t, m, obj, "setText:", nsTextoB28(t, m, "Hola", 0x9200), 0, 0)
	enviarPanB27(t, m, "began", 120, 36)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if m.EventoActivo {
		t.Fatal("mitad: insertText: tras disable abrió evento")
	}
	enviarPanB27(t, m, "ended", 120, 36)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if got := textoCampoB107(t, m, obj); got != "Hola" {
		t.Fatalf("mitad de gesto: texto=%q, esperado «Hola» sin edición", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	// Tap posterior deshabilitado: tampoco edita.
	if pc := tapCampoB107(t, m); pc != 0x7100 {
		t.Fatalf("tap posterior deshabilitado: PC=0x%X, esperado 0x7100 genérica", pc)
	}
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "?", 0x9300), 0, 0)
	if got := textoCampoB107(t, m, obj); got != "Hola" {
		t.Fatalf("tap posterior: texto=%q, esperado «Hola» inalterado", got)
	}
	// Rehabilitar tras la mitad: la edición vuelve una vez.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9380), 0, 0)
	if got := textoCampoB107(t, m, obj); got != "Hola!" {
		t.Fatalf("rehabilitado tras mitad: texto=%q, esperado «Hola!» (una sola inserción)", got)
	}

	// Superpuesto deshabilitado sobre botón habilitado (mismo
	// rect (20,20,200,32)): el botón despacha igual debajo.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
	btn := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(32))
	enviarMensajeHLE(t, m, btn, "setFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Clases[0x6007] = "DelegadoBotonLocal"
	m.HLE.Metodos["DelegadoBotonLocal"] = map[string]uint32{"accionBoton:": impBotonAB91}
	enviarMensajeHLE(t, m, 0x6007, "alloc", 0, 0, 0)
	delegBtn := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9400, "accionBoton:")
	enviarMensajeHLE(t, m, btn, "addTarget:action:forControlEvents:", delegBtn, 0x9400, 0)
	eventos1 := m.HLE.EventosBucle
	if pc := tapCampoB107(t, m); pc != impBotonAB91 {
		t.Fatalf("superpuesto deshabilitado bloqueó al botón: PC=0x%X, esperado IMP botón 0x%X", pc, impBotonAB91)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("botón bajo superpuesta: delta EventosBucle=%d, esperado exactamente 1 (solo el botón)", delta)
	}
	if got := textoCampoB107(t, m, obj); got != "Hola!" {
		t.Fatalf("texto del superpuesto deshabilitado=%q, esperado «Hola!» inalterado", got)
	}
	t.Logf("textfield-enabled-mitad-vecino: mitad sin edición ni dispatch y superpuesto no bloquea al botón")
}
