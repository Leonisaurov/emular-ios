package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// escenarioAlertaB36: objetos del escenario de alerta fabricado.
type escenarioAlertaB36 struct {
	presentador uint32
	alerta      uint32
	botonBase   uint32
}

// crearAlertaB36 monta ventana con un botón subyacente solapado con el
// futuro botón 1 de la alerta, y una UIAlertController (260×180 vía
// initWithFrame:) con título/mensaje/botones por los setters propios
// declarados. Presentada, su caja centrada es (30,150,260,180) y la
// banda de botones y[286,322) con segW=130: btn0 x[30,160), btn1
// x[160,290) — el botón subyacente ocupa justo el rect de btn1.
func crearAlertaB36(t *testing.T, conDelegate, conTextos bool) (*Maquina, escenarioAlertaB36) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIAlertController"
	m.HLE.Clases[0x6002] = "NSArray"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoAlerta"
	m.HLE.Metodos["DelegadoAlerta"] = map[string]uint32{
		"cancelar:": 0x7600,
		"aceptar:":  0x7610,
	}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:": 0x7100,
		"touchesMoved:withEvent:": 0x7101,
		"touchesBegan:withEvent:": 0x7102,
	}

	esc := escenarioAlertaB36{presentador: 0xA000, botonBase: 0x5000}
	m.HLE.Instancias[esc.presentador] = "VCBase"
	m.HLE.Instancias[0x6001] = "DelegadoBoton"
	m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accion:": 0x7000}
	m.HLE.Instancias[esc.botonBase] = "UIButton"
	m.HLE.Botones[esc.botonBase] = &BotonUI{X: 160, Y: 286, Ancho: 130, Alto: 36, Target: 0x6001, Accion: "accion:", TituloTexto: "Base"}
	m.HLE.Vistas[esc.botonBase] = &VistaUI{Objeto: esc.botonBase, Clase: "UIButton", Rect: [4]float32{160, 286, 130, 36},
		Padre: winObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
	m.HLE.Vistas[winObj].Subvistas = []uint32{esc.botonBase}

	arrayDe := func(objs []uint32) uint32 {
		const dirPila = 0x9700
		var r2, r3 uint32
		if len(objs) > 0 {
			r2 = objs[0]
		}
		if len(objs) > 1 {
			r3 = objs[1]
		}
		for i, o := range objs {
			if i < 2 {
				continue
			}
			m.Memoria.Escribir32(dirPila+uint32((i-2)*4), o)
		}
		m.Memoria.Escribir32(dirPila+uint32(max(0, len(objs)-2)*4), 0)
		enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", r2, r3, dirPila)
		return m.Registros.R[0]
	}
	titulosDe := func(textos []string) uint32 {
		objs := make([]uint32, 0, len(textos))
		for i, texto := range textos {
			objs = append(objs, nsTextoB28(t, m, texto, 0x9200+uint32(i)*0x100))
		}
		return arrayDe(objs)
	}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	esc.alerta = m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(260))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(180))
	enviarMensajeHLE(t, m, esc.alerta, "initWithFrame:", 0, 0, scratch)

	if conTextos {
		enviarMensajeHLE(t, m, esc.alerta, "setAlertTitle:", nsTextoB28(t, m, "Aviso", 0x9200), 0, 0)
		enviarMensajeHLE(t, m, esc.alerta, "setAlertMessage:", nsTextoB28(t, m, "Mensaje de prueba", 0x9300), 0, 0)
		enviarMensajeHLE(t, m, esc.alerta, "setAlertButtonTitles:", titulosDe([]string{"Cancelar", "Aceptar"}), 0, 0)
		enviarMensajeHLE(t, m, esc.alerta, "setAlertButtonActions:", titulosDe([]string{"cancelar:", "aceptar:"}), 0, 0)
	}

	if conDelegate {
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		enviarMensajeHLE(t, m, esc.alerta, "setDelegate:", m.Registros.R[0], 0, 0)
	}
	return m, esc
}

func tintaEnAlertaB36(s *Superficie2D, x0, y0, x1, y1 int) int {
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if s.Pixel(x, y) == ColorTexto2D {
				n++
			}
		}
	}
	return n
}

// TestAlertaDispatchB36: setters propios de título/mensaje/botones con
// round-trip por _objc_msgSend (getters alertTitle/alertMessage
// devuelven los NSString fijados) y modelo sin textos sin invenciones.
func TestAlertaDispatchB36(t *testing.T) {
	m, esc := crearAlertaB36(t, true, true)
	ctrl := m.HLE.AlertaCtrl
	if ctrl == nil || ctrl.Objeto != esc.alerta {
		t.Fatalf("modelo de alerta = %+v", ctrl)
	}
	if ctrl.Titulo != "Aviso" || ctrl.Mensaje != "Mensaje de prueba" {
		t.Fatalf("título/mensaje = %q/%q", ctrl.Titulo, ctrl.Mensaje)
	}
	if len(ctrl.Botones) != 2 || ctrl.Botones[0].Titulo != "Cancelar" || ctrl.Botones[0].Accion != "cancelar:" ||
		ctrl.Botones[1].Titulo != "Aceptar" || ctrl.Botones[1].Accion != "aceptar:" {
		t.Fatalf("botones = %+v", ctrl.Botones)
	}
	enviarMensajeHLE(t, m, esc.alerta, "alertTitle", 0, 0, 0)
	if got := m.claveDeObjeto(m.Registros.R[0]); got != "Aviso" {
		t.Fatalf("alertTitle = %q, esperado «Aviso»", got)
	}
	enviarMensajeHLE(t, m, esc.alerta, "alertMessage", 0, 0, 0)
	if got := m.claveDeObjeto(m.Registros.R[0]); got != "Mensaje de prueba" {
		t.Fatalf("alertMessage = %q", got)
	}
	if ctrl.Delegado == 0 {
		t.Fatal("setDelegate: no registró el delegate de la alerta")
	}
	t.Logf("alerta-dispatch: titulo/mensaje/botones por setters propios ok")

	// Sin textos declarados: getters a nil, sin crash.
	m2, esc2 := crearAlertaB36(t, false, false)
	enviarMensajeHLE(t, m2, esc2.alerta, "alertTitle", 0, 0, 0)
	if m2.Registros.R[0] != 0 {
		t.Fatalf("alertTitle sin fijar = 0x%X, esperado 0", m2.Registros.R[0])
	}
}

// TestAlertaPresentacionB36: se apila como modal (B23) y pinta centrada
// (título, mensaje y botones con tinta); segunda presentación sin
// descartar se ignora (declarado, espejo B23); dismiss restaura la
// vista subyacente; dismiss sin alerta es no-op sin crash.
func TestAlertaPresentacionB36(t *testing.T) {
	m, esc := crearAlertaB36(t, true, true)

	// Antes de presentar: la banda del título está vacía (ventana).
	s0 := m.HLE.RenderizarVistas()
	if n := tintaEnAlertaB36(s0, 30, 158, 290, 190); n != 0 {
		t.Fatalf("antes de presentar hay tinta en la banda del título: %d", n)
	}

	presentarB23(t, m, esc.presentador, esc.alerta, 0)
	if len(m.HLE.ModalPila) != 1 || m.HLE.ModalPila[0].Presentado != esc.alerta {
		t.Fatalf("pila tras presentar = %+v", m.HLE.ModalPila)
	}
	// Segunda presentación sin descartar: ignorada (no apila otra vez).
	presentarB23(t, m, esc.presentador, esc.alerta, 0)
	if len(m.HLE.ModalPila) != 1 {
		t.Fatalf("doble presentación apiló: %+v, esperado 1 (segunda ignorada)", m.HLE.ModalPila)
	}

	s1 := m.HLE.RenderizarVistas()
	tTitulo := tintaEnAlertaB36(s1, 30, 158, 290, 190)
	tMensaje := tintaEnAlertaB36(s1, 30, 194, 290, 250)
	tBtn0 := tintaEnAlertaB36(s1, 30, 286, 160, 322)
	tBtn1 := tintaEnAlertaB36(s1, 160, 286, 290, 322)
	t.Logf("alerta-pintado: titulo=%d mensaje=%d btn0=%d btn1=%d", tTitulo, tMensaje, tBtn0, tBtn1)
	if tTitulo == 0 || tMensaje == 0 || tBtn0 == 0 || tBtn1 == 0 {
		t.Fatalf("caja sin tinta en alguna zona: %d/%d/%d/%d", tTitulo, tMensaje, tBtn0, tBtn1)
	}

	// Dismiss sobre el presentador: vuelve la subyacente (sin título).
	cerrarB23(t, m, esc.presentador, 0)
	if len(m.HLE.ModalPila) != 0 {
		t.Fatalf("tras dismiss: pila=%+v", m.HLE.ModalPila)
	}
	s2 := m.HLE.RenderizarVistas()
	if n := tintaEnAlertaB36(s2, 30, 158, 290, 190); n != 0 {
		t.Fatalf("tras dismiss sigue el título pintado: %d", n)
	}

	// Dismiss sin alerta presentada: no-op sin crash.
	m2, esc2 := crearAlertaB36(t, true, true)
	cerrarB23(t, m2, esc2.presentador, 0)
	if len(m2.HLE.ModalPila) != 0 {
		t.Fatalf("dismiss en vacío cambió la pila: %+v", m2.HLE.ModalPila)
	}
}

// TestAlertaGestoB36: cada botón despacha SU acción (IMPs distintos
// discriminados por PC) y descarta; fuera de los botones no descarta
// ni muta; el botón de la alerta gana al subyacente solapado
// (precedencia) y al descartar el subyacente vuelve a despachar.
func TestAlertaGestoB36(t *testing.T) {
	tap := func(t *testing.T, m *Maquina, x, y float32) {
		t.Helper()
		enviarPanB27(t, m, "began", x, y)
		enviarPanB27(t, m, "ended", x, y)
	}

	// Botón 1 (Aceptar): IMP de aceptar y dismiss.
	m, esc := crearAlertaB36(t, true, true)
	presentarB23(t, m, esc.presentador, esc.alerta, 0)
	tap(t, m, 220, 300)
	if m.Registros.R[15] != 0x7610 {
		t.Fatalf("botón Aceptar: PC=0x%X, esperado su IMP 0x7610", m.Registros.R[15])
	}
	if len(m.HLE.ModalPila) != 0 {
		t.Fatalf("tras tocar Aceptar la alerta sigue presentada: %+v", m.HLE.ModalPila)
	}

	// Botón 0 (Cancelar): IMP de cancelar (discriminado del otro).
	m2, esc2 := crearAlertaB36(t, true, true)
	presentarB23(t, m2, esc2.presentador, esc2.alerta, 0)
	tap(t, m2, 100, 300)
	if m2.Registros.R[15] != 0x7600 {
		t.Fatalf("botón Cancelar: PC=0x%X, esperado su IMP 0x7600", m2.Registros.R[15])
	}
	if len(m2.HLE.ModalPila) != 0 {
		t.Fatalf("tras tocar Cancelar la alerta sigue: %+v", m2.HLE.ModalPila)
	}

	// Toque en el mensaje (dentro de la caja, fuera de botones): no
	// descarta ni dispara acciones.
	m3, esc3 := crearAlertaB36(t, true, true)
	presentarB23(t, m3, esc3.presentador, esc3.alerta, 0)
	eventos := m3.HLE.EventosBucle
	enviarPanB27(t, m3, "began", 160, 220)
	cerrarEventoPanB27(m3)
	enviarPanB27(t, m3, "ended", 160, 220)
	if len(m3.HLE.ModalPila) != 1 {
		t.Fatalf("toque en el mensaje descartó la alerta: %+v", m3.HLE.ModalPila)
	}
	if m3.HLE.EventosBucle != eventos {
		t.Fatalf("toque en el mensaje disparó eventos: %d → %d", eventos, m3.HLE.EventosBucle)
	}
	cerrarEventoPanB27(m3)

	// Toque fuera de la caja: tampoco descarta (began/ended caen a la
	// vista, con su evento cerrado entre fases como en el run loop).
	enviarPanB27(t, m3, "began", 10, 10)
	cerrarEventoPanB27(m3)
	enviarPanB27(t, m3, "ended", 10, 10)
	if len(m3.HLE.ModalPila) != 1 {
		t.Fatalf("toque fuera descartó la alerta: %+v", m3.HLE.ModalPila)
	}
	cerrarEventoPanB27(m3)

	// Precedencia: el botón de la alerta (en (220,300)) gana al
	// subyacente solapado (su IMP 0x7000 no se alcanza); descartada
	// la alerta, el mismo punto vuelve al subyacente.
	m4, esc4 := crearAlertaB36(t, true, true)
	presentarB23(t, m4, esc4.presentador, esc4.alerta, 0)
	tap(t, m4, 220, 300)
	if m4.Registros.R[15] != 0x7610 {
		t.Fatalf("solape alerta/subyacente: PC=0x%X, esperado la alerta 0x7610 (no 0x7000)", m4.Registros.R[15])
	}
	cerrarEventoPanB27(m4)
	// Sin alerta, el began cae a la vista: se cierra su evento antes
	// del ended para que el tap llegue entero al botón subyacente.
	enviarPanB27(t, m4, "began", 220, 300)
	cerrarEventoPanB27(m4)
	enviarPanB27(t, m4, "ended", 220, 300)
	if m4.Registros.R[15] != 0x7000 {
		t.Fatalf("tras descartar: PC=0x%X, esperado el botón subyacente 0x7000", m4.Registros.R[15])
	}

	// Sin delegate/IMP: el toque descarta igualmente, sin crash.
	m5, esc5 := crearAlertaB36(t, false, true)
	presentarB23(t, m5, esc5.presentador, esc5.alerta, 0)
	tap(t, m5, 100, 300)
	if len(m5.HLE.ModalPila) != 0 {
		t.Fatalf("sin IMP no descartó: %+v", m5.HLE.ModalPila)
	}
	if m5.Registros.R[15] == 0x7600 || m5.Registros.R[15] == 0x7610 {
		t.Fatal("sin delegate se despachó una acción inexistente")
	}
	t.Logf("alerta-gesto: acciones discriminadas, fuera no descarta, precedencia alerta")
}
