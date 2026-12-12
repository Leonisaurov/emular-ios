package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearHabilitadoB70 monta vista (20,20,200,200) con UN recognizer
// del tipo dado (pan/tap) adjunto por despacho real. Los IMPs no
// llevan código: se capturan por PC (patrón de controles).
func crearHabilitadoB70(t *testing.T, tipo string) (*Maquina, uint32, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIPanGestureRecognizer"
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6008] = "UITapGestureRecognizer"
	m.HLE.Clases[0x6009] = "DelegadoTap"
	m.HLE.Clases[0x6016] = "DelegadoPan"
	m.HLE.Metodos["DelegadoPan"] = map[string]uint32{"alMover:": impPanB45}
	m.HLE.Metodos["DelegadoTap"] = map[string]uint32{"alTocar:": impTapB45}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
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
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	vistaObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(200))
	enviarMensajeHLE(t, m, vistaObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[vistaObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{vistaObj}

	var claseAddr, delegAddr uint32
	var accion string
	var dir uint32
	if tipo == "pan" {
		claseAddr, delegAddr, accion, dir = 0x6000, 0x6016, "alMover:", 0x9300
	} else {
		claseAddr, delegAddr, accion, dir = 0x6008, 0x6009, "alTocar:", 0x9300
	}
	enviarMensajeHLE(t, m, claseAddr, "alloc", 0, 0, 0)
	recogObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, delegAddr, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	escribirCadenaTapB45(m, dir, accion)
	enviarMensajeHLE(t, m, recogObj, "initWithTarget:action:", deleg, dir, 0)
	enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", recogObj, 0, 0)
	return m, vistaObj, recogObj
}

func habilitadoB70(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

func fijarHabilitadoB70(t *testing.T, m *Maquina, obj uint32, valor uint32) {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "setEnabled:", valor, 0, 0)
}

// TestHabilitadoRoundTripB70: defecto true tras alloc/init para
// pan y tap; round-trip setEnabled:/isEnabled en ambos sentidos
// con valor discriminante (basura ≠0 habilita, 0 deshabilita); el
// flag es por objeto (un segundo recognizer no se contagia).
func TestHabilitadoRoundTripB70(t *testing.T) {
	for _, tipo := range []string{"pan", "tap"} {
		m, _, recogObj := crearHabilitadoB70(t, tipo)
		if !habilitadoB70(t, m, recogObj) {
			t.Fatalf("%s: isEnabled por defecto=false, esperado true declarado", tipo)
		}
		fijarHabilitadoB70(t, m, recogObj, 0)
		if habilitadoB70(t, m, recogObj) {
			t.Fatalf("%s: tras setEnabled: 0 sigue habilitado", tipo)
		}
		fijarHabilitadoB70(t, m, recogObj, 0xDEADBEEF)
		if !habilitadoB70(t, m, recogObj) {
			t.Fatalf("%s: con r2 basura ≠0 no habilitó (el flag debe seguir a r2)", tipo)
		}
		fijarHabilitadoB70(t, m, recogObj, 1)
		if !habilitadoB70(t, m, recogObj) {
			t.Fatalf("%s: tras setEnabled: 1 no habilitó", tipo)
		}
	}
	// Independencia por objeto: dos pan en la misma vista.
	m, vistaObj, panA := crearHabilitadoB70(t, "pan")
	enviarMensajeHLE(t, m, 0x6008, "alloc", 0, 0, 0)
	tapObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6009, "alloc", 0, 0, 0)
	delegTap := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9380, "alTocar:")
	enviarMensajeHLE(t, m, tapObj, "initWithTarget:action:", delegTap, 0x9380, 0)
	enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", tapObj, 0, 0)
	fijarHabilitadoB70(t, m, panA, 0)
	if habilitadoB70(t, m, panA) {
		t.Fatal("panA sigue habilitado tras deshabilitarlo")
	}
	if !habilitadoB70(t, m, tapObj) {
		t.Fatal("el tap se contagió al deshabilitar el pan (el flag es por objeto)")
	}
	t.Logf("habilitado-roundtrip: defecto true en pan/tap, ambos sentidos y flag por objeto")
}

// TestHabilitadoNoCapturaB70: un recognizer deshabilitado no captura
// el began ni despacha en moved/ended (pan y tap); el toque sigue
// su camino normal y la vista genérica recibe sus fases (PCs
// observables del arnés).
func TestHabilitadoNoCapturaB70(t *testing.T) {
	// Pan deshabilitado.
	m, _, panObj := crearHabilitadoB70(t, "pan")
	fijarHabilitadoB70(t, m, panObj, 0)
	enviarPanB27(t, m, "began", 100, 100)
	if m.panRecogActivo && m.panRecogObj == panObj {
		t.Fatal("pan deshabilitado capturó el began")
	}
	if m.Registros.R[15] != 0x7102 {
		t.Fatalf("began deshabilitado: PC=0x%X, esperado 0x7102 (la vista recibe began)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 130, 120)
	if m.Registros.R[15] != 0x7101 {
		t.Fatalf("moved deshabilitado: PC=0x%X, esperado 0x7101 (la vista recibe moved)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 130, 120)
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("ended deshabilitado: PC=0x%X, esperado 0x7100 (la vista recibe ended)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, panObj); got != gestoPosible {
		t.Fatalf("pan deshabilitado: estado=%d, esperado possible(0) sin tracking", got)
	}
	t.Logf("habilitado-nocaptura: pan deshabilitado deja pasar began/moved/ended a la vista")

	// Tap deshabilitado: el tap limpio no reconoce ni despacha.
	m2, _, tapObj := crearHabilitadoB70(t, "tap")
	fijarHabilitadoB70(t, m2, tapObj, 0)
	enviarPanB27(t, m2, "began", 100, 100)
	if m2.panRecogActivo && m2.panRecogObj == tapObj {
		t.Fatal("tap deshabilitado capturó el began")
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "ended", 100, 100)
	if m2.Registros.R[15] == impTapB45 {
		t.Fatal("tap deshabilitado despachó al recognized")
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, tapObj); got != gestoPosible {
		t.Fatalf("tap deshabilitado: estado=%d, esperado possible(0)", got)
	}
	t.Logf("habilitado-nocaptura: tap deshabilitado no reconoce ni despacha")
}

// TestHabilitadoRehabilitaB70: rehabilitar restaura la captura
// completa en pan (began despacha) y en tap (reconoce al soltar).
func TestHabilitadoRehabilitaB70(t *testing.T) {
	m, _, panObj := crearHabilitadoB70(t, "pan")
	fijarHabilitadoB70(t, m, panObj, 0)
	fijarHabilitadoB70(t, m, panObj, 1)
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("pan rehabilitado: PC=0x%X, esperado su IMP en began", m.Registros.R[15])
	}
	if got := estadoPanB42(t, m, panObj); got != gestoBegan {
		t.Fatalf("pan rehabilitado: estado=%d, esperado began(1)", got)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("pan rehabilitado ended: PC=0x%X, esperado su IMP", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)

	m2, _, tapObj := crearHabilitadoB70(t, "tap")
	fijarHabilitadoB70(t, m2, tapObj, 0)
	fijarHabilitadoB70(t, m2, tapObj, 1)
	enviarPanB27(t, m2, "began", 100, 100)
	enviarPanB27(t, m2, "ended", 101, 101)
	if m2.Registros.R[15] != impTapB45 {
		t.Fatalf("tap rehabilitado: PC=0x%X, esperado su IMP al reconocer", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, tapObj); got != gestoRecognized {
		t.Fatalf("tap rehabilitado: estado=%d, esperado recognized(3)", got)
	}
	t.Logf("habilitado-rehabilita: pan y tap vuelven a capturar/despachar tras rehabilitar")
}

// TestHabilitadoMitadDeGestoB70: semántica DECLARADA — deshabilitar
// a mitad de un gesto ya capturado cancela el tracking en silencio
// (estado a possible, sin dispatch posterior; el resto del gesto
// sigue su camino normal a la vista).
func TestHabilitadoMitadDeGestoB70(t *testing.T) {
	// Pan a mitad de gesto.
	m, _, panObj := crearHabilitadoB70(t, "pan")
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("precondición: pan capturó con PC=0x%X", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, panObj); got != gestoBegan {
		t.Fatalf("precondición: estado=%d, esperado began(1) capturado", got)
	}
	fijarHabilitadoB70(t, m, panObj, 0)
	if m.panRecogActivo {
		t.Fatal("deshabilitar a mitad no canceló el tracking del pan")
	}
	if got := estadoPanB42(t, m, panObj); got != gestoPosible {
		t.Fatalf("tras deshabilitar a mitad: estado=%d, esperado possible(0)", got)
	}
	enviarPanB27(t, m, "moved", 130, 120)
	if m.Registros.R[15] == impPanB45 || m.Registros.R[15] != 0x7101 {
		t.Fatalf("moved posterior: PC=0x%X, esperado 0x7101 de la vista sin dispatch del pan", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 130, 120)
	if m.Registros.R[15] == impPanB45 {
		t.Fatal("ended posterior despachó al pan deshabilitado a mitad")
	}
	cerrarEventoPanB27(m)

	// Tap a mitad de gesto (capturado, aún sin reconocer).
	m2, _, tapObj := crearHabilitadoB70(t, "tap")
	enviarPanB27(t, m2, "began", 100, 100)
	if !m2.panRecogActivo || m2.panRecogObj != tapObj {
		t.Fatal("precondición: el tap no capturó el began")
	}
	fijarHabilitadoB70(t, m2, tapObj, 0)
	if m2.panRecogActivo {
		t.Fatal("deshabilitar a mitad no canceló el tracking del tap")
	}
	enviarPanB27(t, m2, "ended", 100, 100)
	if m2.Registros.R[15] == impTapB45 {
		t.Fatal("ended tras deshabilitar a mitad reconoció al tap")
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, tapObj); got != gestoPosible {
		t.Fatalf("tap a mitad: estado=%d, esperado possible(0)", got)
	}
	t.Logf("habilitado-mitad: deshabilitar cancela el tracking en silencio (pan y tap)")
}

// TestHabilitadoMayorDeshabilitadoB70: un recognizer deshabilitado
// MAYOR no bloquea a uno menor habilitado de la misma vista: el
// menor captura y despacha (exclusión por objeto mayor
// independiente del flag).
func TestHabilitadoMayorDeshabilitadoB70(t *testing.T) {
	m, vistaObj, panObj := crearHabilitadoB70(t, "pan")
	// Tap creado después (objeto mayor), deshabilitado.
	enviarMensajeHLE(t, m, 0x6008, "alloc", 0, 0, 0)
	tapObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6009, "alloc", 0, 0, 0)
	delegTap := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9380, "alTocar:")
	enviarMensajeHLE(t, m, tapObj, "initWithTarget:action:", delegTap, 0x9380, 0)
	enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", tapObj, 0, 0)
	if !(tapObj > panObj) {
		t.Fatalf("precondición orden: tap=0x%X pan=0x%X", tapObj, panObj)
	}
	fijarHabilitadoB70(t, m, tapObj, 0)

	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("menor habilitado tras mayor deshabilitado: PC=0x%X, esperado el IMP del pan", m.Registros.R[15])
	}
	if got := estadoPanB42(t, m, panObj); got != gestoBegan {
		t.Fatalf("pan menor: estado=%d, esperado began(1) capturado", got)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("ended del menor: PC=0x%X, esperado el IMP del pan", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, tapObj); got != gestoPosible {
		t.Fatalf("tap mayor deshabilitado: estado=%d, esperado possible(0) sin participar", got)
	}
	t.Logf("habilitado-menor: el mayor deshabilitado no bloquea; el pan menor captura y despacha")
}

// TestHabilitadoIndependenciaMismoTipoB70 (condición 1 del crítico):
// DOS recognizers del MISMO tipo (dos pan sobre la misma vista):
// deshabilitar uno NO altera el flag del otro y el habilitado sigue
// capturando/despachando mientras el deshabilitado no captura nada.
func TestHabilitadoIndependenciaMismoTipoB70(t *testing.T) {
	m, vistaObj, panA := crearHabilitadoB70(t, "pan")
	// Segundo pan (objeto mayor) en la misma vista.
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	panB := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6016, "alloc", 0, 0, 0)
	delegB := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9380, "alMover:")
	enviarMensajeHLE(t, m, panB, "initWithTarget:action:", delegB, 0x9380, 0)
	enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", panB, 0, 0)
	if !(panB > panA) {
		t.Fatalf("precondición orden: panB=0x%X panA=0x%X", panB, panA)
	}
	if !habilitadoB70(t, m, panA) || !habilitadoB70(t, m, panB) {
		t.Fatal("precondición: ambos pan deberían nacer habilitados")
	}
	fijarHabilitadoB70(t, m, panB, 0)
	if habilitadoB70(t, m, panB) {
		t.Fatal("panB deshabilitado sigue reportando isEnabled=true")
	}
	if !habilitadoB70(t, m, panA) {
		t.Fatal("deshabilitar panB contagió el flag de panA (mismo tipo)")
	}

	// El habilitado (panA) captura y despacha; el deshabilitado, nada.
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 || m.panRecogObj != panA {
		t.Fatalf("began: PC=0x%X track=0x%X, esperado captura del panA habilitado", m.Registros.R[15], m.panRecogObj)
	}
	if got := estadoPanB42(t, m, panA); got != gestoBegan {
		t.Fatalf("panA habilitado: estado=%d, esperado began(1)", got)
	}
	if got := estadoPanB42(t, m, panB); got != gestoPosible {
		t.Fatalf("panB deshabilitado: estado=%d, esperado possible(0) sin capturar", got)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("ended del habilitado: PC=0x%X, esperado su IMP", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)

	// Sentido inverso: rehabilitar B y deshabilitar A conmutan los flags.
	fijarHabilitadoB70(t, m, panA, 0)
	fijarHabilitadoB70(t, m, panB, 1)
	if habilitadoB70(t, m, panA) || !habilitadoB70(t, m, panB) {
		t.Fatalf("flags cruzados: panA=%v panB=%v, esperado false/true",
			habilitadoB70(t, m, panA), habilitadoB70(t, m, panB))
	}
	t.Logf("habilitado-mismo-tipo: deshabilitar un pan no contagia al otro; el habilitado despacha")
}

// TestHabilitadoTapContinuacionB70 (condición 2 del crítico): tap
// deshabilitado deja pasar began/moved/ended a la vista genérica
// con PCs observables (0x7102/0x7101/0x7100 del arnés), y el tap
// deshabilitado a mitad entrega igual el resto del gesto a la vista.
func TestHabilitadoTapContinuacionB70(t *testing.T) {
	m, _, tapObj := crearHabilitadoB70(t, "tap")
	fijarHabilitadoB70(t, m, tapObj, 0)
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != 0x7102 {
		t.Fatalf("tap deshabilitado began: PC=0x%X, esperado 0x7102 (la vista recibe began)", m.Registros.R[15])
	}
	if m.panRecogActivo && m.panRecogObj == tapObj {
		t.Fatal("tap deshabilitado capturó el began")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 110, 100)
	if m.Registros.R[15] != 0x7101 {
		t.Fatalf("tap deshabilitado moved: PC=0x%X, esperado 0x7101 (la vista recibe moved)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 110, 100)
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("tap deshabilitado ended: PC=0x%X, esperado 0x7100 (la vista recibe ended)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := estadoPanB42(t, m, tapObj); got != gestoPosible {
		t.Fatalf("tap deshabilitado: estado=%d, esperado possible(0)", got)
	}
	t.Logf("habilitado-tap-continuacion: la vista recibe began/moved/ended (0x7102/0x7101/0x7100)")

	// Tap deshabilitado a mitad: el resto del gesto sigue a la vista.
	m2, _, tapObj2 := crearHabilitadoB70(t, "tap")
	enviarPanB27(t, m2, "began", 100, 100)
	if !m2.panRecogActivo || m2.panRecogObj != tapObj2 {
		t.Fatal("precondición: el tap habilitado no capturó el began")
	}
	fijarHabilitadoB70(t, m2, tapObj2, 0)
	enviarPanB27(t, m2, "moved", 110, 100)
	if m2.Registros.R[15] != 0x7101 {
		t.Fatalf("tap a mitad moved: PC=0x%X, esperado 0x7101 de la vista", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "ended", 110, 100)
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("tap a mitad ended: PC=0x%X, esperado 0x7100 de la vista (sin recognized)", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	if got := estadoPanB42(t, m2, tapObj2); got != gestoPosible {
		t.Fatalf("tap a mitad: estado=%d, esperado possible(0) tras cancelar", got)
	}
	t.Logf("habilitado-tap-mitad: el resto del gesto sigue a la vista (0x7101/0x7100)")
}
