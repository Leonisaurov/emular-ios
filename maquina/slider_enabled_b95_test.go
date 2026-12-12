package maquina

import (
	"math"
	"testing"
)

func habilitadoSliderB95(t *testing.T, m *Maquina, sliderObj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, sliderObj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// arrastrarSliderB95 hace began+moved+ended en (x1,36)->(x2,36)
// cerrando el evento genérico entre fases y devuelve el PC tras
// el ended. El slider del fixture mide (20,20,200,32) con max 100.
func arrastrarSliderB95(t *testing.T, m *Maquina, x1, x2 float32) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", x1, 36)
	cerro := m.EventoActivo
	_ = cerro
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", x2, 36)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x2, 36)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestSliderEnabledRoundTripB95: defecto TRUE (getter tras alloc
// a secas: alloc no crea la vista del slider y el getter no la
// crea tampoco, devuelve true), round-trip discriminante con
// basura ≠0 y flag por objeto sin contagio entre dos sliders.
func TestSliderEnabledRoundTripB95(t *testing.T) {
	m, sliderA := crearSliderB30(t, true)
	// Segundo slider en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	sliderB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(32))
	enviarMensajeHLE(t, m, sliderB, "initWithFrame:", math.Float32bits(20), math.Float32bits(80), scratch)
	m.HLE.Vistas[sliderB].Padre = 0x8000
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, sliderB)
	enviarMensajeHLE(t, m, sliderB, "setMaximumValue:", math.Float32bits(100), 0, 0)

	if !habilitadoSliderB95(t, m, sliderA) || !habilitadoSliderB95(t, m, sliderB) {
		t.Fatal("defecto: algún slider nace deshabilitado, esperado true en ambos")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del slider (debe ser perezosa)")
	}
	if !habilitadoSliderB95(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del slider (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, sliderA, "setEnabled:", 0, 0, 0)
	if habilitadoSliderB95(t, m, sliderA) || !m.HLE.Vistas[sliderA].SliderDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoSliderB95(t, m, sliderB) {
		t.Fatal("contagio: el otro slider se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, sliderA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoSliderB95(t, m, sliderA) {
		t.Fatal("basura ≠0 no reactivó el slider (esperado true como B70/B89/B91)")
	}
	enviarMensajeHLE(t, m, sliderA, "setEnabled:", 0, 0, 0)
	if habilitadoSliderB95(t, m, sliderA) || !habilitadoSliderB95(t, m, sliderB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("slider-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestSliderEnabledDeshabilitadoB95: con false el arrastre
// completo no cambia el valor (getter antes/después) ni
// despacha valueChanged (delta EventosBucle 0) y el toque sigue
// su cadena normal (vista genérica); rehabilitar restaura
// arrastre+dispatch con delta exactamente 1 por gesto.
func TestSliderEnabledDeshabilitadoB95(t *testing.T) {
	m, sliderObj := crearSliderB30(t, true)
	enviarMensajeHLE(t, m, sliderObj, "setValue:", math.Float32bits(25), 0, 0)
	enviarMensajeHLE(t, m, sliderObj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 60, 36)
	if m.sliderActivo {
		t.Fatal("began en slider deshabilitado capturó el arrastre")
	}
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitado: PC=0x%X, esperado continuación normal 0x7102", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 160, 36)
	if pc := m.Registros.R[15]; pc != 0x7101 {
		t.Fatalf("moved deshabilitado: PC=0x%X, esperado continuación normal 0x7101", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 36)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended deshabilitado: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	cerrarEventoPanB27(m)
	if got := valorSliderB30(t, m, sliderObj); got != 25 {
		t.Fatalf("valor tras arrastre deshabilitado=%v, esperado 25 inalterado", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("arrastre deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Rehabilitar: el mismo arrastre absoluto fija 70 y dispara
	// valueChanged exactamente una vez en todo el gesto.
	enviarMensajeHLE(t, m, sliderObj, "setEnabled:", 1, 0, 0)
	eventos1 := m.HLE.EventosBucle
	_ = arrastrarSliderB95(t, m, 60, 160)
	if got := valorSliderB30(t, m, sliderObj); got != 70 {
		t.Fatalf("rehabilitado: valor=%v, esperado 70 (absoluto x=160 en (20,220))", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("rehabilitado: delta EventosBucle=%d, esperado exactamente 1 por gesto", delta)
	}
	t.Logf("slider-enabled-servicio: deshabilitado sin cambio ni dispatch; rehabilitado una vez")
}

// TestSliderEnabledMitadVecinoB95: disable a mitad de gesto
// (began habilitado → setEnabled:0 → moved/ended) sin cambio de
// valor ni dispatch, tap posterior tampoco hasta rehabilitar; y
// un slider deshabilitado superpuesto encima (objeto mayor) no
// bloquea al habilitado debajo.
func TestSliderEnabledMitadVecinoB95(t *testing.T) {
	m, sliderObj := crearSliderB30(t, true)
	enviarMensajeHLE(t, m, sliderObj, "setValue:", math.Float32bits(25), 0, 0)
	enviarPanB27(t, m, "began", 60, 36)
	if !m.sliderActivo || m.sliderObj != sliderObj {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el slider capturado", m.sliderActivo, m.sliderObj)
	}
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, sliderObj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "moved", 160, 36)
	enviarPanB27(t, m, "ended", 160, 36)
	cerrarEventoPanB27(m)
	if got := valorSliderB30(t, m, sliderObj); got != 25 {
		t.Fatalf("mitad de gesto: valor=%v, esperado 25 sin cambio tras disable", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.sliderActivo {
		t.Fatal("mitad de gesto: la captura no se limpió tras el ended")
	}
	// Tap posterior completo: sigue deshabilitado, sin captura.
	enviarPanB27(t, m, "began", 60, 36)
	if m.sliderActivo {
		t.Fatal("tap posterior deshabilitado capturó el arrastre")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 36)
	cerrarEventoPanB27(m)
	if got := valorSliderB30(t, m, sliderObj); got != 25 {
		t.Fatalf("tap posterior deshabilitado: valor=%v, esperado 25 inalterado", got)
	}

	// Superpuesto deshabilitado encima (mismo rect, objeto mayor):
	// el arrastre va al habilitado debajo (candidato lo salta).
	enviarMensajeHLE(t, m, sliderObj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	encima := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(32))
	enviarMensajeHLE(t, m, encima, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[encima].Padre = 0x8000
	m.HLE.Vistas[encima].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, encima)
	enviarMensajeHLE(t, m, encima, "setMaximumValue:", math.Float32bits(100), 0, 0)
	enviarMensajeHLE(t, m, encima, "setEnabled:", 0, 0, 0)
	enviarPanB27(t, m, "began", 60, 36)
	if m.sliderObj != sliderObj {
		t.Fatalf("superpuesto deshabilitado capturó: obj=0x%X, esperado el slider habilitado 0x%X debajo", m.sliderObj, sliderObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 160, 36)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 36)
	cerrarEventoPanB27(m)
	if got := valorSliderB30(t, m, sliderObj); got != 70 {
		t.Fatalf("arrastre con superpuesto deshabilitado: valor debajo=%v, esperado 70", got)
	}
	if got := valorSliderB30(t, m, encima); got != 0 {
		t.Fatalf("valor del superpuesto deshabilitado=%v, esperado 0 inalterado", got)
	}
	t.Logf("slider-enabled-mitad-vecino: mitad sin cambio ni dispatch y superpuesto no bloquea")
}
