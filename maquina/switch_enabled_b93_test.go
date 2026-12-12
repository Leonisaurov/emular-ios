package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

const (
	impSwitchAB93 = 0x7600
	impSwitchBB93 = 0x7610
)

// crearSwitchesB93 monta por dispatch real ventana + vista
// genérica y dos UISwitch (alloc + initWithFrame: +
// addTarget:action:forControlEvents:): A en (20,20,80,44) y B
// en (120,20,80,44). Superficie de eventos cubierta hoy: el
// toggle en ended con dispatch único de su target/action
// (valueChanged) si hay IMP registrado.
func crearSwitchesB93(t *testing.T) (*Maquina, uint32, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6001] = "UISwitch"
	m.HLE.Clases[0x6004] = "DelegadoSwitch"
	m.HLE.Metodos["DelegadoSwitch"] = map[string]uint32{"accionA:": impSwitchAB93, "accionB:": impSwitchBB93}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:": 0x7100,
		"touchesBegan:withEvent:": 0x7102,
	}

	crear := func(x float32, accion string, dirAcc uint32) uint32 {
		enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
		sw := m.Registros.R[0]
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(80))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
		enviarMensajeHLE(t, m, sw, "initWithFrame:", math.Float32bits(x), math.Float32bits(20), scratch)
		enviarMensajeHLE(t, m, winObj, "addSubview:", sw, 0, 0)
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		deleg := m.Registros.R[0]
		escribirCadenaTapB45(m, dirAcc, accion)
		enviarMensajeHLE(t, m, sw, "addTarget:action:forControlEvents:", deleg, dirAcc, 0)
		return sw
	}
	swA := crear(20, "accionA:", 0x9200)
	swB := crear(120, "accionB:", 0x9280)
	return m, swA, swB
}

func habilitadoSwitchB93(t *testing.T, m *Maquina, sw uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, sw, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

func onSwitchB93(t *testing.T, m *Maquina, sw uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, sw, "isOn", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// tapSwitchB93 hace began+ended en (x,42) cerrando el evento
// genérico del began entre fases y devuelve el PC tras ended.
func tapSwitchB93(t *testing.T, m *Maquina, x float32) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", x, 42)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, 42)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestSwitchEnabledRoundTripB93: defecto TRUE (tras alloc a
// secas por getter —alloc no crea la vista del switch: el
// getter devuelve true sin crearla— y tras init), round-trip
// discriminante con basura ≠0 y flag por objeto sin contagio.
func TestSwitchEnabledRoundTripB93(t *testing.T) {
	m, swA, swB := crearSwitchesB93(t)
	if !habilitadoSwitchB93(t, m, swA) || !habilitadoSwitchB93(t, m, swB) {
		t.Fatal("defecto: algún switch nace deshabilitado, esperado true en ambos")
	}
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del switch (debe ser perezosa)")
	}
	if !habilitadoSwitchB93(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del switch (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, swA, "setEnabled:", 0, 0, 0)
	if habilitadoSwitchB93(t, m, swA) || !m.HLE.Vistas[swA].SwitchDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoSwitchB93(t, m, swB) {
		t.Fatal("contagio: el otro switch se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, swA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoSwitchB93(t, m, swA) {
		t.Fatal("basura ≠0 no reactivó el switch (esperado true como B70/B89/B91)")
	}
	enviarMensajeHLE(t, m, swA, "setEnabled:", 0, 0, 0)
	if habilitadoSwitchB93(t, m, swA) || !habilitadoSwitchB93(t, m, swB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("switch-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestSwitchEnabledDeshabilitadoB93: con false el tap completo
// no togglea on (getter inalterado) ni despacha su acción
// (cadena normal 0x7100, delta EventosBucle 0); rehabilitar con
// setEnabled:1 restaura toggle+dispatch exactamente una vez
// (delta EventosBucle == 1, pin B91-condición).
func TestSwitchEnabledDeshabilitadoB93(t *testing.T) {
	m, swA, _ := crearSwitchesB93(t)
	enviarMensajeHLE(t, m, swA, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	if pc := tapSwitchB93(t, m, 60); pc != 0x7100 {
		t.Fatalf("tap deshabilitado: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	if onSwitchB93(t, m, swA) {
		t.Fatal("tap deshabilitado toggleó el switch a on")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tap deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	enviarMensajeHLE(t, m, swA, "setEnabled:", 1, 0, 0)
	eventos1 := m.HLE.EventosBucle
	if pc := tapSwitchB93(t, m, 60); pc != impSwitchAB93 {
		t.Fatalf("rehabilitado: PC=0x%X, esperado IMP A 0x%X capturado una vez", pc, impSwitchAB93)
	}
	if !onSwitchB93(t, m, swA) {
		t.Fatal("rehabilitado: el tap no toggleó el switch a on")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("rehabilitado: delta EventosBucle=%d, esperado exactamente 1 (sin doble dispatch)", delta)
	}
	t.Logf("switch-enabled-servicio: deshabilitado sin toggle ni dispatch; rehabilitado una vez")
}

// TestSwitchEnabledMitadVecinoB93: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended) sin toggle ni
// dispatch, tap posterior tampoco hasta rehabilitar; y un
// switch deshabilitado SUPERPUESTO encima no bloquea al
// habilitado debajo (toggle+dispatch del de debajo).
func TestSwitchEnabledMitadVecinoB93(t *testing.T) {
	m, swA, _ := crearSwitchesB93(t)
	enviarPanB27(t, m, "began", 60, 42)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, swA, "setEnabled:", 0, 0, 0)
	enviarPanB27(t, m, "ended", 60, 42)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	cerrarEventoPanB27(m)
	if onSwitchB93(t, m, swA) {
		t.Fatal("disable a mitad de gesto toggleó el switch")
	}
	if pc := tapSwitchB93(t, m, 60); pc == impSwitchAB93 {
		t.Fatalf("tap posterior deshabilitado despachó: PC=0x%X", pc)
	}
	if onSwitchB93(t, m, swA) {
		t.Fatal("tap posterior deshabilitado toggleó el switch")
	}
	enviarMensajeHLE(t, m, swA, "setEnabled:", 1, 0, 0)
	if pc := tapSwitchB93(t, m, 60); pc != impSwitchAB93 {
		t.Fatalf("rehabilitado tras mitad: PC=0x%X, esperado IMP A 0x%X", pc, impSwitchAB93)
	}

	// Superpuesto deshabilitado encima (objeto mayor, mismo rect
	// que A): no bloquea al habilitado debajo (toggle+dispatch).
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	encima := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(80))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, encima, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	enviarMensajeHLE(t, m, 0x8000, "addSubview:", encima, 0, 0)
	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9300, "accionB:")
	enviarMensajeHLE(t, m, encima, "addTarget:action:forControlEvents:", deleg, 0x9300, 0)
	enviarMensajeHLE(t, m, encima, "setEnabled:", 0, 0, 0)
	antesA := onSwitchB93(t, m, swA)
	if pc := tapSwitchB93(t, m, 60); pc != impSwitchAB93 {
		t.Fatalf("superpuesto deshabilitado bloqueó al de debajo: PC=0x%X, esperado IMP A 0x%X", pc, impSwitchAB93)
	}
	if onSwitchB93(t, m, encima) {
		t.Fatal("el switch superpuesto deshabilitado toggleó")
	}
	if ahora := onSwitchB93(t, m, swA); ahora == antesA {
		t.Fatalf("el switch habilitado debajo no toggleó (antes=%v ahora=%v)", antesA, ahora)
	}
	t.Logf("switch-enabled-mitad-vecino: mitad sin toggle ni dispatch y superpuesto no bloquea")
}
