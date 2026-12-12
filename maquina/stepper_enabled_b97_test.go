package maquina

import (
	"math"
	"testing"
)

func habilitadoStepperB97(t *testing.T, m *Maquina, stepObj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, stepObj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

func valorStepperB97(t *testing.T, m *Maquina, stepObj uint32) float32 {
	t.Helper()
	return floatDeSelectorB32(t, m, stepObj, "value")
}

// tapMitadB97 hace began+ended en (x,42) cerrando el evento
// genérico del began entre fases y devuelve el PC tras ended.
// Rect del fixture B32: (20,20,200,44); izq x<120, der x>=120.
func tapMitadB97(t *testing.T, m *Maquina, x float32) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", x, 42)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, 42)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestStepperEnabledRoundTripB97: defecto TRUE (tras alloc a
// secas por getter —la vista del stepper SÍ nace en alloc vía
// obtenerVista, a diferencia del slider— y tras init),
// round-trip discriminante con basura ≠0 y flag por objeto sin
// contagio entre dos steppers.
func TestStepperEnabledRoundTripB97(t *testing.T) {
	m, stepA := crearStepperB32(t, true)
	// Segundo stepper en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	stepB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, stepB, "initWithFrame:", math.Float32bits(20), math.Float32bits(100), scratch)
	m.HLE.Vistas[stepB].Padre = 0x8000
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, stepB)

	if !habilitadoStepperB97(t, m, stepA) || !habilitadoStepperB97(t, m, stepB) {
		t.Fatal("defecto: algún stepper nace deshabilitado, esperado true en ambos")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; !ok {
		t.Fatal("precondición: alloc no creó la vista del stepper (debe nacer ahí, B32)")
	}
	if !habilitadoStepperB97(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto (valor cero)")
	}
	// B97-condición: pin sin-vista — la dirección de clase
	// registrada (0x6000, clase UIStepper, sin entrada en Vistas)
	// como receptor real por _objc_msgSend: isEnabled devuelve 1
	// por defecto y NO crea entrada nueva en Vistas (solo lookup).
	if _, ok := m.HLE.Vistas[0x6000]; ok {
		t.Fatal("precondición: la dirección de clase ya tenía entrada en Vistas")
	}
	enviarMensajeHLE(t, m, 0x6000, "isEnabled", 0, 0, 0)
	if m.Registros.R[0] != 1 {
		t.Fatalf("getter sin-vista: R0=%d, esperado 1 por defecto", m.Registros.R[0])
	}
	if _, ok := m.HLE.Vistas[0x6000]; ok {
		t.Fatal("el getter creó una entrada nueva en Vistas (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, stepA, "setEnabled:", 0, 0, 0)
	if habilitadoStepperB97(t, m, stepA) || !m.HLE.Vistas[stepA].StepperDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoStepperB97(t, m, stepB) {
		t.Fatal("contagio: el otro stepper se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, stepA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoStepperB97(t, m, stepA) {
		t.Fatal("basura ≠0 no reactivó el stepper (esperado true como B70/B89/B91/B93/B95)")
	}
	enviarMensajeHLE(t, m, stepA, "setEnabled:", 0, 0, 0)
	if habilitadoStepperB97(t, m, stepA) || !habilitadoStepperB97(t, m, stepB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("stepper-enabled-roundtrip: defecto true en alloc, round-trip con basura y sin contagio")
}

// TestStepperEnabledDeshabilitadoMitadesB97: con false, el tap
// completo en AMBAS mitades no captura, no cambia el valor
// (getter antes/después) ni despacha valueChanged (delta 0),
// con continuación normal observable (vista genérica 0x7100).
func TestStepperEnabledDeshabilitadoMitadesB97(t *testing.T) {
	m, stepObj := crearStepperB32(t, true)
	enviarMensajeHLE(t, m, stepObj, "setValue:", math.Float32bits(50), 0, 0)
	enviarMensajeHLE(t, m, stepObj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 70, 42)
	if m.stepperActivo {
		t.Fatal("began en mitad izq deshabilitada capturó el stepper")
	}
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitada: PC=0x%X, esperado continuación normal 0x7102", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 70, 42)
	if pc := m.Registros.R[15]; pc != 0x7101 {
		t.Fatalf("moved deshabilitada: PC=0x%X, esperado continuación normal 0x7101", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 70, 42)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended izq deshabilitada: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	cerrarEventoPanB27(m)
	if pc := tapMitadB97(t, m, 170); pc != 0x7100 {
		t.Fatalf("tap der deshabilitada: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	if got := valorStepperB97(t, m, stepObj); got != 50 {
		t.Fatalf("valor tras taps deshabilitados=%v, esperado 50 inalterado en ambas mitades", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("taps deshabilitados: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	t.Logf("stepper-enabled-deshabilitado: ambas mitades sin valor ni dispatch, continuación normal")
}

// TestStepperEnabledRehabilitadoMitadesB97: rehabilitar con
// setEnabled:1 restaura ± con dispatch exactamente una vez por
// tap en CADA mitad (delta EventosBucle == 1 asertado por tap).
func TestStepperEnabledRehabilitadoMitadesB97(t *testing.T) {
	m, stepObj := crearStepperB32(t, true)
	enviarMensajeHLE(t, m, stepObj, "setValue:", math.Float32bits(50), 0, 0)
	enviarMensajeHLE(t, m, stepObj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, stepObj, "setEnabled:", 1, 0, 0)

	eventos0 := m.HLE.EventosBucle
	if pc := tapMitadB97(t, m, 170); pc != 0x7400 {
		t.Fatalf("rehabilitado der: PC=0x%X, esperado IMP valueChanged 0x7400 capturado una vez", pc)
	}
	if got := valorStepperB97(t, m, stepObj); got != 51 {
		t.Fatalf("rehabilitado der: valor=%v, esperado 51 (+1)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("rehabilitado der: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	eventos1 := m.HLE.EventosBucle
	if pc := tapMitadB97(t, m, 70); pc != 0x7400 {
		t.Fatalf("rehabilitado izq: PC=0x%X, esperado IMP valueChanged 0x7400 capturado una vez", pc)
	}
	if got := valorStepperB97(t, m, stepObj); got != 50 {
		t.Fatalf("rehabilitado izq: valor=%v, esperado 50 (-1)", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("rehabilitado izq: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	t.Logf("stepper-enabled-rehabilitado: ± restauran con dispatch exactamente una vez por tap")
}

// TestStepperEnabledMitadVecinoB97: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended) sin cambio de valor
// ni dispatch, tap posterior tampoco hasta rehabilitar; y un
// stepper deshabilitado SUPERPUESTO encima (objeto mayor) no
// bloquea al habilitado debajo (captura y aplica el de debajo).
func TestStepperEnabledMitadVecinoB97(t *testing.T) {
	m, stepObj := crearStepperB32(t, true)
	enviarMensajeHLE(t, m, stepObj, "setValue:", math.Float32bits(50), 0, 0)
	enviarPanB27(t, m, "began", 170, 42)
	if !m.stepperActivo || m.stepperObj != stepObj {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el stepper capturado", m.stepperActivo, m.stepperObj)
	}
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, stepObj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 170, 42)
	// El ended capturado lo consume el bloque del stepper (que
	// limpia la captura) sin despachar: PC queda en la
	// continuación (0), ni su IMP ni la genérica.
	if pc := m.Registros.R[15]; pc != 0 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado 0 (consumido sin dispatch ni genérica)", pc)
	}
	cerrarEventoPanB27(m)
	if got := valorStepperB97(t, m, stepObj); got != 50 {
		t.Fatalf("mitad de gesto: valor=%v, esperado 50 sin cambio tras disable", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.stepperActivo {
		t.Fatal("mitad de gesto: la captura no se limpió tras el ended")
	}
	if pc := tapMitadB97(t, m, 170); pc != 0x7100 {
		t.Fatalf("tap posterior deshabilitado: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	enviarMensajeHLE(t, m, stepObj, "setEnabled:", 1, 0, 0)
	if pc := tapMitadB97(t, m, 170); pc != 0x7400 {
		t.Fatalf("rehabilitado tras mitad: PC=0x%X, esperado IMP 0x7400", pc)
	}

	// Superpuesto deshabilitado encima (mismo rect, objeto mayor):
	// el tap va al habilitado debajo (candidato lo salta).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	encima := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, encima, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[encima].Padre = 0x8000
	m.HLE.Vistas[encima].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, encima)
	enviarMensajeHLE(t, m, encima, "setEnabled:", 0, 0, 0)
	antes := valorStepperB97(t, m, stepObj)
	enviarPanB27(t, m, "began", 170, 42)
	if m.stepperObj != stepObj {
		t.Fatalf("superpuesto deshabilitado capturó: obj=0x%X, esperado el stepper habilitado 0x%X debajo", m.stepperObj, stepObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 170, 42)
	cerrarEventoPanB27(m)
	if got := valorStepperB97(t, m, stepObj); got != antes+1 {
		t.Fatalf("tap con superpuesto deshabilitado: valor debajo=%v, esperado %v (+1)", got, antes+1)
	}
	if got := valorStepperB97(t, m, encima); got != 0 {
		t.Fatalf("valor del superpuesto deshabilitado=%v, esperado 0 inalterado", got)
	}
	t.Logf("stepper-enabled-mitad-vecino: mitad sin cambio ni dispatch y superpuesto no bloquea")
}
