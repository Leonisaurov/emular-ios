package maquina

import (
	"math"
	"testing"
)

func habilitadoFechaB111(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// completarVistaGenericaB111 dota a la máquina del fixture B76
// de la vista genérica VistaPrueba observable (PCs 0x710x).
func completarVistaGenericaB111(m *Maquina) {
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

// tapFechaB111 hace began+ended en (160,70) cerrando el evento
// genérico entre fases y devuelve el PC tras ended. Fixture B76:
// rect (20,20,280,100).
func tapFechaB111(t *testing.T, m *Maquina) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", 160, 70)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 70)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestDatePickerEnabledRoundTripB111: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista del date picker —ese
// caso solo crea recognizers/botón/stepper— y obtenerVista no
// le fija defectos propios, así que vale por valor cero y el
// getter no la crea tampoco), modo/duración por defecto 0/0,
// round-trip con basura ≠0 y flag por objeto sin contagio entre
// dos date pickers en la misma máquina.
func TestDatePickerEnabledRoundTripB111(t *testing.T) {
	m, objA := crearDatePickerB76(t, true)
	// Segundo date picker en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	objB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(280))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(100))
	enviarMensajeHLE(t, m, objB, "initWithFrame:", math.Float32bits(20), math.Float32bits(150), scratch)
	m.HLE.Vistas[objB].Padre = 0x8000
	m.HLE.Vistas[objB].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, objB)

	if !habilitadoFechaB111(t, m, objA) || !habilitadoFechaB111(t, m, objB) {
		t.Fatal("defecto: algún date picker nace deshabilitado, esperado true en ambos")
	}
	if got := modoB76(t, m, objA); got != 0 {
		t.Fatalf("modo por defecto A=%d, esperado 0", got)
	}
	if got := duracionB76(t, m, objB); got != 0 {
		t.Fatalf("duración por defecto B=%d, esperada 0", got)
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del date picker (debe ser perezosa)")
	}
	if !habilitadoFechaB111(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del date picker (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoFechaB111(t, m, objA) || !m.HLE.Vistas[objA].FechaDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoFechaB111(t, m, objB) {
		t.Fatal("contagio: el otro date picker se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoFechaB111(t, m, objA) {
		t.Fatal("basura ≠0 no reactivó el date picker (esperado true como B70/B89/B91/B93/B95/B97/B99/B101/B103/B105/B107/B109)")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoFechaB111(t, m, objA) || !habilitadoFechaB111(t, m, objB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("datepicker-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestDatePickerEnabledDeshabilitadoB111: la superficie B76
// cubre SOLO setters/getters (setDatePickerMode:/datePickerMode,
// setCountDownDuration:/countDownDuration): sin candidato de
// gestos, sin campo delegado y sin rama setDelegate:/addTarget:
// para esta clase (grep del modelo, declarado) — ningún evento
// que despachar hoy. Con false los setters NO mutan (getter
// inalterado tras CADA setter, leído por dispatch real) y el
// tap no cambia nada en ningún estado (genérica 0x7102/0x7100,
// sin foco ni captura), todo con delta EventosBucle 0.
// Rehabilitar con setEnabled:1 restaura cada setter con efecto
// exactamente una vez (getter exacto tras modo y tras duración).
func TestDatePickerEnabledDeshabilitadoB111(t *testing.T) {
	m, obj := crearDatePickerB76(t, true)
	completarVistaGenericaB111(m)
	enviarMensajeHLE(t, m, obj, "setDatePickerMode:", 3, 0, 0)
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 3600, 0, 0)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 160, 70)
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitado: PC=0x%X, esperado continuación normal 0x7102 (sin gesto modelado para esta clase)", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 70)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended deshabilitado: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if got := modoB76(t, m, obj); got != 3 {
		t.Fatalf("modo tras tap deshabilitado=%d, esperado 3 inalterado", got)
	}
	if got := duracionB76(t, m, obj); got != 3600 {
		t.Fatalf("duración tras tap deshabilitado=%d, esperada 3600 inalterada", got)
	}
	// Setters deshabilitado: ni modo ni duración mutan.
	enviarMensajeHLE(t, m, obj, "setDatePickerMode:", 1, 0, 0)
	if m.EventoActivo {
		t.Fatal("setDatePickerMode: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := modoB76(t, m, obj); got != 3 {
		t.Fatalf("modo tras setter deshabilitado=%d, esperado 3 sin mutación", got)
	}
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 60, 0, 0)
	if m.EventoActivo {
		t.Fatal("setCountDownDuration: deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := duracionB76(t, m, obj); got != 3600 {
		t.Fatalf("duración tras setter deshabilitado=%d, esperada 3600 sin mutación", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Rehabilitar: cada setter aplica con efecto exactamente una vez.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "setDatePickerMode:", 1, 0, 0)
	if got := modoB76(t, m, obj); got != 1 {
		t.Fatalf("modo tras setter rehabilitado=%d, esperado 1 exacto (una sola fijación)", got)
	}
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 60, 0, 0)
	if got := duracionB76(t, m, obj); got != 60 {
		t.Fatalf("duración tras setter rehabilitado=%d, esperada 60 exacta (una sola fijación)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("rehabilitado: delta EventosBucle=%d, esperado 0 (esta superficie no despacha eventos hoy, declarado)", delta)
	}
	// El tap rehabilitado tampoco muta (sin gesto modelado).
	if pc := tapFechaB111(t, m); pc != 0x7100 {
		t.Fatalf("tap rehabilitado: PC=0x%X, esperado 0x7100 genérica (el tap no interactúa en ningún estado)", pc)
	}
	if got := modoB76(t, m, obj); got != 1 {
		t.Fatalf("modo tras tap rehabilitado=%d, esperado 1 inalterado", got)
	}
	if got := duracionB76(t, m, obj); got != 60 {
		t.Fatalf("duración tras tap rehabilitado=%d, esperada 60 inalterada", got)
	}
	t.Logf("datepicker-enabled-servicio: deshabilitado sin mutación ni dispatch; rehabilitado efecto una vez por setter")
}

// TestDatePickerEnabledMitadVecinoB111: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended + intento de setter)
// sin mutación ni dispatch, tap posterior tampoco hasta
// rehabilitar (que restaura una vez); y un date picker
// deshabilitado SUPERPUESTO sobre un botón habilitado (mismo
// rect) NO lo bloquea (su IMP despacha con delta total == 1,
// solo el botón) y sus valores quedan intactos.
func TestDatePickerEnabledMitadVecinoB111(t *testing.T) {
	m, obj := crearDatePickerB76(t, true)
	completarVistaGenericaB111(m)
	enviarMensajeHLE(t, m, obj, "setDatePickerMode:", 3, 0, 0)
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 3600, 0, 0)
	enviarPanB27(t, m, "began", 160, 70)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, obj, "setDatePickerMode:", 1, 0, 0)
	if m.EventoActivo {
		t.Fatal("mitad: setter tras disable abrió evento")
	}
	enviarPanB27(t, m, "ended", 160, 70)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if got := modoB76(t, m, obj); got != 3 {
		t.Fatalf("mitad de gesto: modo=%d, esperado 3 sin mutación", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	// Tap posterior deshabilitado: tampoco muta vía setters.
	if pc := tapFechaB111(t, m); pc != 0x7100 {
		t.Fatalf("tap posterior deshabilitado: PC=0x%X, esperado 0x7100 genérica", pc)
	}
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 60, 0, 0)
	if got := duracionB76(t, m, obj); got != 3600 {
		t.Fatalf("tap posterior: duración=%d, esperada 3600 inalterada", got)
	}
	// Rehabilitar tras la mitad: el setter vuelve una vez.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "setDatePickerMode:", 1, 0, 0)
	if got := modoB76(t, m, obj); got != 1 {
		t.Fatalf("rehabilitado tras mitad: modo=%d, esperado 1 (una sola fijación)", got)
	}

	// Superpuesto deshabilitado sobre botón habilitado (mismo
	// rect (20,20,280,100)): el botón despacha igual debajo.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
	btn := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(280))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(100))
	enviarMensajeHLE(t, m, btn, "setFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Clases[0x6007] = "DelegadoBotonLocal"
	m.HLE.Metodos["DelegadoBotonLocal"] = map[string]uint32{"accionBoton:": impBotonAB91}
	enviarMensajeHLE(t, m, 0x6007, "alloc", 0, 0, 0)
	delegBtn := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9400, "accionBoton:")
	enviarMensajeHLE(t, m, btn, "addTarget:action:forControlEvents:", delegBtn, 0x9400, 0)
	eventos1 := m.HLE.EventosBucle
	if pc := tapFechaB111(t, m); pc != impBotonAB91 {
		t.Fatalf("superpuesto deshabilitado bloqueó al botón: PC=0x%X, esperado IMP botón 0x%X", pc, impBotonAB91)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("botón bajo superpuesta: delta EventosBucle=%d, esperado exactamente 1 (solo el botón)", delta)
	}
	if got := modoB76(t, m, obj); got != 1 {
		t.Fatalf("modo del superpuesto deshabilitado=%d, esperado 1 intacto", got)
	}
	t.Logf("datepicker-enabled-mitad-vecino: mitad sin mutación ni dispatch y superpuesto no bloquea al botón")
}
