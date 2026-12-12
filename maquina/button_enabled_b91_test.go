package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

const (
	impBotonAB91 = 0x7500
	impBotonBB91 = 0x7510
)

// crearBotonesB91 monta por dispatch real ventana + VistaPrueba
// genérica y dos UIButton (buttonWithType: + setFrame: +
// addTarget:action:forControlEvents: touchUpInside) lado a lado:
// A en (20,20,80,44) y B en (120,20,80,44). Superficie de evento
// cubierta hoy: SOLO el ended (touchUpInside); el began cae a la
// vista genérica (sin captura began propia en el modelo).
func crearBotonesB91(t *testing.T) (*Maquina, uint32, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6001] = "UIButton"
	m.HLE.Clases[0x6004] = "DelegadoBoton"
	m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accionA:": impBotonAB91, "accionB:": impBotonBB91}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:":     0x7100,
		"touchesMoved:withEvent:":     0x7101,
		"touchesBegan:withEvent:":     0x7102,
		"touchesCancelled:withEvent:": 0x7103,
	}

	crear := func(x float32, accion string, dirAcc uint32) uint32 {
		enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
		btn := m.Registros.R[0]
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(80))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
		enviarMensajeHLE(t, m, btn, "setFrame:", math.Float32bits(x), math.Float32bits(20), scratch)
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		deleg := m.Registros.R[0]
		escribirCadenaTapB45(m, dirAcc, accion)
		enviarMensajeHLE(t, m, btn, "addTarget:action:forControlEvents:", deleg, dirAcc, 0)
		return btn
	}
	btnA := crear(20, "accionA:", 0x9200)
	btnB := crear(120, "accionB:", 0x9280)
	return m, btnA, btnB
}

func habilitadoBotonB91(t *testing.T, m *Maquina, btn uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, btn, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// tapBotonB91 hace began+ended en (x,42) cerrando el evento
// genérico del began entre fases (patrón del arnés) y devuelve
// el PC tras el ended.
func tapBotonB91(t *testing.T, m *Maquina, x float32) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", x, 42)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, 42)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestButtonEnabledRoundTripB91: defecto TRUE (tras alloc a
// secas por getter y tras init/frame), round-trip discriminante
// en ambos sentidos con basura ≠0 habilitando (patrón B70/B89)
// y flag por objeto sin contagio entre botones. Mecánica
// exacta: Deshabilitado=false por valor cero (ningún sitio de
// creación lo fija a true porque no hace falta).
func TestButtonEnabledRoundTripB91(t *testing.T) {
	m, btnA, btnB := crearBotonesB91(t)
	if !habilitadoBotonB91(t, m, btnA) || !habilitadoBotonB91(t, m, btnB) {
		t.Fatal("defecto: algún botón nace deshabilitado, esperado true en ambos")
	}
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if !habilitadoBotonB91(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	// B91-condición: el getter NO crea entrada nueva en Botones
	// para un id sin entrada (solo lee el campo ya creado por
	// alloc); sobre la dirección de clase (sin entrada) devuelve
	// true por defecto y sigue sin entrada observable.
	if _, ok := m.HLE.Botones[0x6001]; ok {
		t.Fatal("precondición: la dirección de clase ya tenía entrada en Botones")
	}
	enviarMensajeHLE(t, m, 0x6001, "isEnabled", 0, 0, 0)
	if m.Registros.R[0] != 1 {
		t.Fatalf("getter sin entrada: R0=%d, esperado 1 por defecto", m.Registros.R[0])
	}
	if _, ok := m.HLE.Botones[0x6001]; ok {
		t.Fatal("el getter creó una entrada nueva en Botones (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, btnA, "setEnabled:", 0, 0, 0)
	if habilitadoBotonB91(t, m, btnA) || !m.HLE.Botones[btnA].Deshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoBotonB91(t, m, btnB) {
		t.Fatal("contagio: el otro botón se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, btnA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoBotonB91(t, m, btnA) || m.HLE.Botones[btnA].Deshabilitado {
		t.Fatal("basura ≠0 no reactivó el botón (esperado true como B70/B89)")
	}
	enviarMensajeHLE(t, m, btnA, "setEnabled:", 0, 0, 0)
	if habilitadoBotonB91(t, m, btnA) || !habilitadoBotonB91(t, m, btnB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("button-enabled-roundtrip: defecto true, round-trip con basura y sin contagio")
}

// TestButtonEnabledDeshabilitadoB91: con false el tap completo
// sobre el botón no despacha ninguna acción (cadena normal a la
// vista genérica 0x7100) y rehabilitar restaura el dispatch con
// el IMP capturado exactamente una vez por tap.
func TestButtonEnabledDeshabilitadoB91(t *testing.T) {
	m, btnA, _ := crearBotonesB91(t)
	enviarMensajeHLE(t, m, btnA, "setEnabled:", 0, 0, 0)
	if pc := tapBotonB91(t, m, 60); pc != 0x7100 {
		t.Fatalf("tap deshabilitado: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	// Vecino habilitado despacha igual.
	if pc := tapBotonB91(t, m, 160); pc != impBotonBB91 {
		t.Fatalf("vecino habilitado: PC=0x%X, esperado IMP B 0x%X intacto", pc, impBotonBB91)
	}
	// Rehabilitar restaura exactamente una vez por tap completo:
	// delta de EventosBucle == 1 (un doble dispatch al mismo IMP
	// incrementaría dos veces y caería aquí).
	enviarMensajeHLE(t, m, btnA, "setEnabled:", 1, 0, 0)
	eventosAntes := m.HLE.EventosBucle
	if pc := tapBotonB91(t, m, 60); pc != impBotonAB91 {
		t.Fatalf("rehabilitado: PC=0x%X, esperado IMP A 0x%X capturado una vez", pc, impBotonAB91)
	}
	if delta := m.HLE.EventosBucle - eventosAntes; delta != 1 {
		t.Fatalf("rehabilitado: delta EventosBucle=%d, esperado exactamente 1 (sin doble dispatch)", delta)
	}
	t.Logf("button-enabled-servicio: deshabilitado sin dispatch, vecino intacto y rehabilitado restaura")
}

// TestButtonEnabledMitadVecinoB91: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended) sin dispatch en el
// único camino de ended existente, el tap posterior tampoco
// despacha hasta rehabilitar; y un botón deshabilitado
// SUPERPUESTO encima no bloquea al habilitado debajo.
func TestButtonEnabledMitadVecinoB91(t *testing.T) {
	m, btnA, _ := crearBotonesB91(t)
	enviarPanB27(t, m, "began", 60, 42)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, btnA, "setEnabled:", 0, 0, 0)
	enviarPanB27(t, m, "ended", 60, 42)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado continuación normal 0x7100 sin su IMP 0x%X", pc, impBotonAB91)
	}
	cerrarEventoPanB27(m)
	if pc := tapBotonB91(t, m, 60); pc != 0x7100 {
		t.Fatalf("tap posterior deshabilitado: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	enviarMensajeHLE(t, m, btnA, "setEnabled:", 1, 0, 0)
	if pc := tapBotonB91(t, m, 60); pc != impBotonAB91 {
		t.Fatalf("rehabilitado tras mitad: PC=0x%X, esperado IMP A 0x%X", pc, impBotonAB91)
	}

	// Superpuesto deshabilitado encima (objeto mayor) no bloquea
	// al habilitado debajo: el bucle descendente lo salta.
	enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
	encima := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(80))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, encima, "setFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9300, "accionB:")
	enviarMensajeHLE(t, m, encima, "addTarget:action:forControlEvents:", deleg, 0x9300, 0)
	enviarMensajeHLE(t, m, encima, "setEnabled:", 0, 0, 0)
	if pc := tapBotonB91(t, m, 60); pc != impBotonAB91 {
		t.Fatalf("superpuesto deshabilitado bloqueó al de debajo: PC=0x%X, esperado IMP A 0x%X", pc, impBotonAB91)
	}
	t.Logf("button-enabled-mitad-vecino: mitad sin dispatch y superpuesto deshabilitado no bloquea")
}
