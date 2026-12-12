package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearViewB72 monta vista (20,20,200,200) y UN recognizer del tipo
// dado (pan/tap) creado por despacho real pero SIN adjuntar todavía
// (para asertar view==0 antes del addGestureRecognizer:).
func crearViewB72(t *testing.T, tipo string) (*Maquina, uint32, uint32) {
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
	return m, vistaObj, recogObj
}

func vistaDeB72(t *testing.T, m *Maquina, recogObj uint32) uint32 {
	t.Helper()
	enviarMensajeHLE(t, m, recogObj, "view", 0, 0, 0)
	return m.Registros.R[0]
}

func adjuntarB72(t *testing.T, m *Maquina, vistaObj, recogObj uint32) {
	t.Helper()
	enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", recogObj, 0, 0)
}

// TestViewPanB72: view==0 antes de adjuntar; tras adjuntar devuelve
// la identidad EXACTA de la vista; no cambia durante el gesto ni
// tras deshabilitar/rehabilitar (pan).
func TestViewPanB72(t *testing.T) {
	m, vistaObj, panObj := crearViewB72(t, "pan")
	if got := vistaDeB72(t, m, panObj); got != 0 {
		t.Fatalf("view antes de adjuntar=%#x, esperado 0", got)
	}
	adjuntarB72(t, m, vistaObj, panObj)
	if got := vistaDeB72(t, m, panObj); got != vistaObj {
		t.Fatalf("view tras adjuntar=%#x, esperado la vista %#x exacta", got, vistaObj)
	}
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 {
		t.Fatalf("pan began: PC=0x%X, esperado su IMP", m.Registros.R[15])
	}
	if got := vistaDeB72(t, m, panObj); got != vistaObj {
		t.Fatalf("view durante el gesto (began)=%#x, esperado %#x", got, vistaObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 130, 120)
	if got := vistaDeB72(t, m, panObj); got != vistaObj {
		t.Fatalf("view durante moved=%#x, esperado %#x", got, vistaObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 130, 120)
	if got := vistaDeB72(t, m, panObj); got != vistaObj {
		t.Fatalf("view tras ended=%#x, esperado %#x", got, vistaObj)
	}
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, panObj, "setEnabled:", 0, 0, 0)
	if got := vistaDeB72(t, m, panObj); got != vistaObj {
		t.Fatalf("view tras deshabilitar=%#x, esperado %#x", got, vistaObj)
	}
	enviarMensajeHLE(t, m, panObj, "setEnabled:", 1, 0, 0)
	if got := vistaDeB72(t, m, panObj); got != vistaObj {
		t.Fatalf("view tras rehabilitar=%#x, esperado %#x", got, vistaObj)
	}
	t.Logf("view-pan: 0 sin adjuntar, identidad exacta tras adjuntar y estable en gesto/enabled")
}

// TestViewTapB72: mismo ciclo 0→adjunta→gesto→enabled para tap
// (tipo distinto: el getter lee el registro común sin duplicar).
func TestViewTapB72(t *testing.T) {
	m, vistaObj, tapObj := crearViewB72(t, "tap")
	if got := vistaDeB72(t, m, tapObj); got != 0 {
		t.Fatalf("view antes de adjuntar=%#x, esperado 0", got)
	}
	adjuntarB72(t, m, vistaObj, tapObj)
	if got := vistaDeB72(t, m, tapObj); got != vistaObj {
		t.Fatalf("view tras adjuntar=%#x, esperado %#x", got, vistaObj)
	}
	enviarPanB27(t, m, "began", 100, 100)
	if got := vistaDeB72(t, m, tapObj); got != vistaObj {
		t.Fatalf("view durante el tap (began)=%#x, esperado %#x", got, vistaObj)
	}
	enviarPanB27(t, m, "ended", 101, 101)
	if m.Registros.R[15] != impTapB45 {
		t.Fatalf("tap ended: PC=0x%X, esperado el IMP del tap", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := vistaDeB72(t, m, tapObj); got != vistaObj {
		t.Fatalf("view tras recognized=%#x, esperado %#x", got, vistaObj)
	}
	enviarMensajeHLE(t, m, tapObj, "setEnabled:", 0, 0, 0)
	if got := vistaDeB72(t, m, tapObj); got != vistaObj {
		t.Fatalf("view tras deshabilitar=%#x, esperado %#x", got, vistaObj)
	}
	enviarMensajeHLE(t, m, tapObj, "setEnabled:", 1, 0, 0)
	if got := vistaDeB72(t, m, tapObj); got != vistaObj {
		t.Fatalf("view tras rehabilitar=%#x, esperado %#x", got, vistaObj)
	}
	t.Logf("view-tap: 0 sin adjuntar, identidad exacta tras adjuntar y estable en gesto/enabled")
}

// TestViewOtraVistaSegundaAdjuncionB72: un recognizer de OTRA vista
// devuelve la suya (sin contagio entre objetos) y la segunda
// adjunción no cambia el view (ignorada como en B42).
func TestViewOtraVistaSegundaAdjuncionB72(t *testing.T) {
	m, vistaA, panA := crearViewB72(t, "pan")
	adjuntarB72(t, m, vistaA, panA)
	// Segunda vista + segundo pan adjunto a ella.
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	vistaB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(60))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(60))
	enviarMensajeHLE(t, m, vistaB, "initWithFrame:", math.Float32bits(240), math.Float32bits(20), scratch)
	m.HLE.Vistas[vistaB].Padre = 0x8000
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, vistaB)
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	panB := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6016, "alloc", 0, 0, 0)
	delegB := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9380, "alMover:")
	enviarMensajeHLE(t, m, panB, "initWithTarget:action:", delegB, 0x9380, 0)
	adjuntarB72(t, m, vistaB, panB)

	if got := vistaDeB72(t, m, panA); got != vistaA {
		t.Fatalf("view panA=%#x, esperado su vista %#x", got, vistaA)
	}
	if got := vistaDeB72(t, m, panB); got != vistaB {
		t.Fatalf("view panB=%#x, esperado su vista %#x (sin contagio)", got, vistaB)
	}
	// Segunda adjunción del mismo recognizer a otra vista: ignorada.
	adjuntarB72(t, m, vistaB, panA)
	if got := vistaDeB72(t, m, panA); got != vistaA {
		t.Fatalf("view tras segunda adjunción=%#x, esperado %#x intacta", got, vistaA)
	}
	// Y el gesto en vistaA sigue siendo de panA.
	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != impPanB45 || m.panRecogObj != panA {
		t.Fatalf("gesto en vistaA: PC=0x%X track=0x%X, esperado el panA", m.Registros.R[15], m.panRecogObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 100, 100)
	cerrarEventoPanB27(m)
	t.Logf("view-otravista: cada recognizer devuelve la suya; la segunda adjunción no cambia el view")
}
