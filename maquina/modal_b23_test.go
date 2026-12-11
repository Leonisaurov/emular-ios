package maquina

import (
	"strings"
	"testing"

	"nucleo/loader"
)

// demostrarB23: objetos del escenario modal fabricado.
type escenarioModalB23 struct {
	presentador uint32
	modal1      uint32
	modal2      uint32
	btnBase     uint32
	btnBase2    uint32
	btnModal    uint32
}

// crearModalB23 monta ventana visible con dos botones base (uno bajo
// el rect de la modal), una primera modal parcial (60,60,200,180) con
// etiqueta, etiqueta que desborda su rect y botón propio, y una
// segunda modal para apilado. La clase del presentador NO registra
// IMP para present/dismiss: manda el modelo HLE (como el resto).
func crearModalB23(t *testing.T) (*Maquina, escenarioModalB23) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}

	esc := escenarioModalB23{presentador: 0xA000, modal1: 0xB100, modal2: 0xB200, btnBase: 0x5000, btnBase2: 0x5001, btnModal: 0xB120}
	m.HLE.Instancias[esc.presentador] = "VCBase"
	m.HLE.Instancias[0x6001] = "DelegadoBase"
	m.HLE.Metodos["DelegadoBase"] = map[string]uint32{"accion:": 0x7000}
	m.HLE.Instancias[0x6002] = "DelegadoModal"
	m.HLE.Metodos["DelegadoModal"] = map[string]uint32{"accionCierre:": 0x7010}

	boton := func(obj uint32, x, y, w, h float32, padre uint32, target uint32, accion, titulo string) {
		m.HLE.Instancias[obj] = "UIButton"
		m.HLE.Botones[obj] = &BotonUI{X: x, Y: y, Ancho: w, Alto: h, Target: target, Accion: accion, TituloTexto: titulo}
		m.HLE.Vistas[obj] = &VistaUI{Objeto: obj, Clase: "UIButton", Rect: [4]float32{x, y, w, h},
			Padre: padre, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1}
	}
	boton(esc.btnBase, 20, 20, 100, 44, winObj, 0x6001, "accion:", "Base")
	boton(esc.btnBase2, 100, 100, 100, 44, winObj, 0x6001, "accion:", "Base2")
	m.HLE.Vistas[winObj].Subvistas = []uint32{esc.btnBase, esc.btnBase2}

	vista := func(obj uint32, clase string, rect [4]float32, padre uint32, texto string) {
		m.HLE.Instancias[obj] = clase
		m.HLE.Vistas[obj] = &VistaUI{Objeto: obj, Clase: clase, Rect: rect, Padre: padre, Texto: texto,
			NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1}
	}
	vista(esc.modal1, "UIView", [4]float32{60, 60, 200, 180}, 0, "")
	vista(0xB110, "UILabel", [4]float32{80, 80, 180, 30}, esc.modal1, "Modal")
	vista(0xB111, "UILabel", [4]float32{240, 120, 100, 30}, esc.modal1, "Fuera")
	boton(esc.btnModal, 80, 180, 100, 44, esc.modal1, 0x6002, "accionCierre:", "Cerrar")
	m.HLE.Vistas[esc.modal1].Subvistas = []uint32{0xB110, 0xB111, esc.btnModal}

	vista(esc.modal2, "UIView", [4]float32{100, 100, 150, 150}, 0, "")
	vista(0xB210, "UILabel", [4]float32{110, 110, 120, 30}, esc.modal2, "Segunda")
	m.HLE.Vistas[esc.modal2].Subvistas = []uint32{0xB210}
	return m, esc
}

// bloqueCompletionB23 forja un bloque ObjC ARM32 (invoke en +12) en
// una dirección libre ya elegida por el test.
func bloqueCompletionB23(t *testing.T, m *Maquina, dir, imp uint32) uint32 {
	t.Helper()
	m.Memoria.Escribir32(dir, 0x11111111) // isa (no leído por el modelo)
	m.Memoria.Escribir32(dir+4, 0)        // flags
	m.Memoria.Escribir32(dir+8, 0)        // reserved
	m.Memoria.Escribir32(dir+12, imp)     // invoke
	return dir
}

const (
	impCompletionPresentB23 = 0x7300
	impCompletionDismissB23 = 0x7310
)

// presentarB23 despacha presentViewController:animated:completion: real
// (completion en [sp], como AAPCS con 3 argumentos).
func presentarB23(t *testing.T, m *Maquina, presentador, presentado, bloque uint32) {
	t.Helper()
	const dirPila = 0x9800
	m.Memoria.Escribir32(dirPila, bloque)
	enviarMensajeHLE(t, m, presentador, "presentViewController:animated:completion:", presentado, 1, dirPila)
}

// cerrarB23 despacha dismissViewControllerAnimated:completion: real
// (animated=r2 ignorado, completion=r3).
func cerrarB23(t *testing.T, m *Maquina, receptor, bloque uint32) {
	t.Helper()
	enviarMensajeHLE(t, m, receptor, "dismissViewControllerAnimated:completion:", 1, bloque, 0)
}

// bombearCompletionB23 pone el PC en el stub de espera y entrega el
// siguiente completion pendiente vía DespacharEventoUI (run loop).
func bombearCompletionB23(t *testing.T, m *Maquina, esperado uint32) {
	t.Helper()
	m.Registros.R[15] = m.Memoria.Tamano() - 0x20
	if !m.DespacharEventoUI() {
		t.Fatalf("DespacharEventoUI no entregó el completion (PC=0x%X)", m.Registros.R[15])
	}
	if m.Registros.R[15] != esperado {
		t.Fatalf("completion entregado: PC=0x%X, esperado IMP 0x%X", m.Registros.R[15], esperado)
	}
}

// TestModalDispatchB23: present/dismiss por _objc_msgSend con
// completion ejecutado (con IMP), sin completion y sin IMP; getters de
// la pila; presentado nil y dismiss en vacío sin crash.
func TestModalDispatchB23(t *testing.T) {
	// Con completion con IMP: apila, encola y el run loop lo ejecuta.
	m, esc := crearModalB23(t)
	bloque := bloqueCompletionB23(t, m, 0x9500, impCompletionPresentB23)
	presentarB23(t, m, esc.presentador, esc.modal1, bloque)
	if len(m.HLE.ModalPila) != 1 || m.HLE.ModalPila[0].Presentador != esc.presentador || m.HLE.ModalPila[0].Presentado != esc.modal1 {
		t.Fatalf("pila tras present = %+v", m.HLE.ModalPila)
	}
	if len(m.completionsPend) != 1 {
		t.Fatalf("completions encolados = %d, esperado 1", len(m.completionsPend))
	}
	enviarMensajeHLE(t, m, esc.presentador, "presentedViewController", 0, 0, 0)
	if m.Registros.R[0] != esc.modal1 {
		t.Fatalf("presentedViewController = 0x%X, esperado 0x%X", m.Registros.R[0], esc.modal1)
	}
	enviarMensajeHLE(t, m, esc.modal1, "presentingViewController", 0, 0, 0)
	if m.Registros.R[0] != esc.presentador {
		t.Fatalf("presentingViewController = 0x%X, esperado 0x%X", m.Registros.R[0], esc.presentador)
	}
	bombearCompletionB23(t, m, impCompletionPresentB23)
	t.Logf("modal-dispatch: present encolado y ejecutado PC=0x%X pila=%+v", m.Registros.R[15], m.HLE.ModalPila)

	// Sin completion (nil) y con bloque sin IMP: apila igual, sin
	// encolar ni crashar.
	m2, esc2 := crearModalB23(t)
	presentarB23(t, m2, esc2.presentador, esc2.modal1, 0)
	if len(m2.HLE.ModalPila) != 1 || len(m2.completionsPend) != 0 {
		t.Fatalf("present sin completion: pila=%+v pendientes=%d", m2.HLE.ModalPila, len(m2.completionsPend))
	}
	// completion=nil deja Diag visible (B23-condiciones, condición 2).
	diagNil := false
	for _, e := range m2.Diag.Eventos() {
		if e.Categoria == "hle" && strings.Contains(e.Mensaje, "completion ausente") {
			diagNil = true
		}
	}
	if !diagNil {
		t.Fatal("present con completion nil sin evento Diag «completion ausente»")
	}
	t.Logf("modal-diag-nil: evento completion ausente presente")
	m3, esc3 := crearModalB23(t)
	bloqueVacio := bloqueCompletionB23(t, m3, 0x9600, 0)
	presentarB23(t, m3, esc3.presentador, esc3.modal1, bloqueVacio)
	if len(m3.HLE.ModalPila) != 1 || len(m3.completionsPend) != 0 {
		t.Fatalf("present con bloque sin IMP: pila=%+v pendientes=%d", m3.HLE.ModalPila, len(m3.completionsPend))
	}

	// Dismiss sobre la PRESENTADA con completion: cierra y ejecuta.
	m4, esc4 := crearModalB23(t)
	presentarB23(t, m4, esc4.presentador, esc4.modal1, 0)
	bloqueD := bloqueCompletionB23(t, m4, 0x9500, impCompletionDismissB23)
	cerrarB23(t, m4, esc4.modal1, bloqueD)
	if len(m4.HLE.ModalPila) != 0 {
		t.Fatalf("dismiss sobre la presentada no cerró: %+v", m4.HLE.ModalPila)
	}
	bombearCompletionB23(t, m4, impCompletionDismissB23)

	// Dismiss sobre el PRESENTADOR: cierra lo presentado.
	m5, esc5 := crearModalB23(t)
	presentarB23(t, m5, esc5.presentador, esc5.modal1, 0)
	cerrarB23(t, m5, esc5.presentador, 0)
	if len(m5.HLE.ModalPila) != 0 {
		t.Fatalf("dismiss sobre el presentador no cerró: %+v", m5.HLE.ModalPila)
	}

	// Dismiss en vacío: sin crash, completion igualmente ejecutado.
	m6, esc6 := crearModalB23(t)
	bloqueD6 := bloqueCompletionB23(t, m6, 0x9500, impCompletionDismissB23)
	cerrarB23(t, m6, esc6.presentador, bloqueD6)
	if len(m6.HLE.ModalPila) != 0 {
		t.Fatalf("dismiss en vacío cambió la pila: %+v", m6.HLE.ModalPila)
	}
	bombearCompletionB23(t, m6, impCompletionDismissB23)

	// Presentado nil: no apila ni encola (declarado), sin crash.
	m7, esc7 := crearModalB23(t)
	bloque7 := bloqueCompletionB23(t, m7, 0x9500, impCompletionPresentB23)
	presentarB23(t, m7, esc7.presentador, 0, bloque7)
	if len(m7.HLE.ModalPila) != 0 || len(m7.completionsPend) != 0 {
		t.Fatalf("present nil: pila=%+v pendientes=%d", m7.HLE.ModalPila, len(m7.completionsPend))
	}
}

// TestModalPintadoB23: antes/durante/después por píxeles — zona de la
// modal con su contenido, zona base fuera del rect, desborde recortado
// al rect y restauración tras dismiss.
func TestModalPintadoB23(t *testing.T) {
	m, esc := crearModalB23(t)
	const winObj = 0x8000
	colorVentana := ColorVista2D("UIWindow", winObj)
	colorBtnBase := ColorVista2D("UIButton", esc.btnBase)
	colorModal := ColorVista2D("UIView", esc.modal1)
	colorBtnModal := ColorVista2D("UIButton", esc.btnModal)
	colorDesborde := ColorVista2D("UILabel", 0xB111)

	// Antes: base visible, zona de la futura modal es ventana.
	s0 := m.HLE.RenderizarVistas()
	if got := s0.Pixel(22, 22); got != colorBtnBase {
		t.Fatalf("antes: base (22,22) = %v, esperado botón base", got)
	}
	if got := s0.Pixel(250, 230); got != colorVentana {
		t.Fatalf("antes: zona modal (250,230) = %v, esperado ventana", got)
	}

	presentarB23(t, m, esc.presentador, esc.modal1, 0)

	// Durante: la modal pinta encima en su rect; fuera, manda la base.
	s1 := m.HLE.RenderizarVistas()
	t.Logf("modal-pintado: modal(250,230)=%s base(22,22)=%s btnModal(82,182)=%s fuera(269,125)=%s",
		hex102(s1.Pixel(250, 230)), hex102(s1.Pixel(22, 22)), hex102(s1.Pixel(82, 182)), hex102(s1.Pixel(269, 125)))
	if got := s1.Pixel(250, 230); got != colorModal {
		t.Fatalf("durante: interior modal (250,230) = %v, esperado fondo modal", got)
	}
	if got := s1.Pixel(22, 22); got != colorBtnBase {
		t.Fatalf("durante: base fuera de la modal (22,22) = %v, esperado botón base", got)
	}
	if got := s1.Pixel(82, 182); got != colorBtnModal {
		t.Fatalf("durante: botón de la modal (82,182) = %v, esperado botón modal", got)
	}
	// La etiqueta de la modal pinta glifos dentro de su rect.
	tinta := 0
	for y := 80; y < 110; y++ {
		for x := 80; x < 260; x++ {
			if s1.Pixel(x, y) == ColorTexto2D {
				tinta++
			}
		}
	}
	if tinta == 0 {
		t.Fatal("durante: la etiqueta de la modal no dejó ningún glifo")
	}
	// Desborde: la etiqueta que sale del rect de la modal no pinta ni
	// su fondo ni texto a x>=260 (recorte al rect del presentado).
	for y := 100; y < 160; y++ {
		for x := 260; x < 320; x++ {
			if p := s1.Pixel(x, y); p == colorDesborde || p == colorModal || p == ColorTexto2D {
				t.Fatalf("durante: píxel de modal fuera de su rect en (%d,%d)=%s", x, y, hex102(p))
			}
		}
	}

	// Después del dismiss sobre el presentador: la base se restaura.
	cerrarB23(t, m, esc.presentador, 0)
	s2 := m.HLE.RenderizarVistas()
	t.Logf("modal-restaurado: zona(250,230)=%s base(22,22)=%s", hex102(s2.Pixel(250, 230)), hex102(s2.Pixel(22, 22)))
	if got := s2.Pixel(250, 230); got == colorModal {
		t.Fatalf("después: la modal sigue pintada en (250,230)")
	}
	if got := s2.Pixel(250, 230); got != colorVentana {
		t.Fatalf("después: (250,230) = %v, esperado ventana", got)
	}
	if got := s2.Pixel(22, 22); got != colorBtnBase {
		t.Fatalf("después: base (22,22) = %v, esperado botón base", got)
	}
}

// TestModalPantallaCompletaB23: con la modal a pantalla completa, la
// base queda tapada en toda la superficie.
func TestModalPantallaCompletaB23(t *testing.T) {
	m, esc := crearModalB23(t)
	m.HLE.Vistas[esc.modal1].Rect = [4]float32{0, 0, 320, 480}
	presentarB23(t, m, esc.presentador, esc.modal1, 0)
	s := m.HLE.RenderizarVistas()
	colorModal := ColorVista2D("UIView", esc.modal1)
	t.Logf("modal-full: base(22,22)=%s centro(250,230)=%s", hex102(s.Pixel(22, 22)), hex102(s.Pixel(250, 230)))
	if got := s.Pixel(22, 22); got != colorModal {
		t.Fatalf("pantalla completa: (22,22) = %v, esperado fondo modal tapando la base", got)
	}
	if got := s.Pixel(250, 230); got != colorModal {
		t.Fatalf("pantalla completa: (250,230) = %v, esperado fondo modal", got)
	}
	// Barrido completo (B23-condiciones, condición 3): ningún píxel de
	// la superficie lleva color de la base (ventana o sus botones).
	coloresBase := []struct {
		nombre string
		color  [4]uint8
	}{
		{"ventana", ColorVista2D("UIWindow", 0x8000)},
		{"btnBase", ColorVista2D("UIButton", esc.btnBase)},
		{"btnBase2", ColorVista2D("UIButton", esc.btnBase2)},
	}
	for y := 0; y < 480; y++ {
		for x := 0; x < 320; x++ {
			p := s.Pixel(x, y)
			for _, cb := range coloresBase {
				if p == cb.color {
					t.Fatalf("pantalla completa: píxel de la base (%s=%s) visible en (%d,%d)", cb.nombre, hex102(p), x, y)
				}
			}
		}
	}
	t.Logf("modal-full-barrido: sin píxeles de la base en 320x480")
}

// TestModalDoblePresentacionB23: segunda modal apilada SIN dismiss
// (declarado: se apila y pinta encima); dismisses por capas.
func TestModalDoblePresentacionB23(t *testing.T) {
	m, esc := crearModalB23(t)
	colorModal1 := ColorVista2D("UIView", esc.modal1)
	colorModal2 := ColorVista2D("UIView", esc.modal2)
	const winObj = 0x8000
	colorVentana := ColorVista2D("UIWindow", winObj)

	presentarB23(t, m, esc.presentador, esc.modal1, 0)
	presentarB23(t, m, esc.modal1, esc.modal2, 0)
	if len(m.HLE.ModalPila) != 2 {
		t.Fatalf("doble present: pila = %+v, esperado 2 entradas apiladas", m.HLE.ModalPila)
	}
	s1 := m.HLE.RenderizarVistas()
	t.Logf("modal-doble: zona(240,230)=%s", hex102(s1.Pixel(240, 230)))
	if got := s1.Pixel(240, 230); got != colorModal2 {
		t.Fatalf("doble: (240,230) = %v, esperado la segunda modal encima", got)
	}
	// Cerrar la segunda (sobre ella misma): queda la primera.
	cerrarB23(t, m, esc.modal2, 0)
	if len(m.HLE.ModalPila) != 1 {
		t.Fatalf("tras cerrar la 2ª: pila = %+v", m.HLE.ModalPila)
	}
	s2 := m.HLE.RenderizarVistas()
	if got := s2.Pixel(240, 230); got != colorModal1 {
		t.Fatalf("tras cerrar la 2ª: (240,230) = %v, esperado la primera modal", got)
	}
	// Cerrar la primera desde el presentador base: pila vacía.
	cerrarB23(t, m, esc.presentador, 0)
	if len(m.HLE.ModalPila) != 0 {
		t.Fatalf("tras cerrar la 1ª: pila = %+v", m.HLE.ModalPila)
	}
	s3 := m.HLE.RenderizarVistas()
	if got := s3.Pixel(240, 230); got != colorVentana {
		t.Fatalf("tras cerrar ambas: (240,230) = %v, esperado ventana", got)
	}
}

// TestModalHitTestB23: con modal viva, el botón base bajo su rect no
// despacha, el de fuera sí, y el de la modal despacha; tras dismiss,
// la base vuelve a despachar en el mismo punto. (Máquina fresca por
// toque: un evento cooperativo abierto no admite otro toque, patrón
// de los tests de B15-B22.)
func TestModalHitTestB23(t *testing.T) {
	toqueConModal := func(t *testing.T, conModal, cerrar bool, x, y float32) uint32 {
		t.Helper()
		m, esc := crearModalB23(t)
		if conModal {
			presentarB23(t, m, esc.presentador, esc.modal1, 0)
		}
		if cerrar {
			cerrarB23(t, m, esc.presentador, 0)
		}
		tocarB15(t, m, x, y)
		return m.Registros.R[15]
	}

	// Sin modal: el botón base bajo la futura modal despacha.
	if pc := toqueConModal(t, false, false, 110, 110); pc != 0x7000 {
		t.Fatalf("sin modal: PC=0x%X, esperado acción base 0x7000", pc)
	}
	// Bajo el rect de la modal (parcial): el botón base NO despacha y
	// el toque llega a la vista (PC de touchesEnded).
	if pc := toqueConModal(t, true, false, 110, 110); pc != 0x7100 {
		t.Fatalf("con modal encima: PC=0x%X, esperado la vista 0x7100 (base bloqueada)", pc)
	}
	// Fuera del rect de la modal: el botón base despacha.
	if pc := toqueConModal(t, true, false, 30, 30); pc != 0x7000 {
		t.Fatalf("base fuera de la modal: PC=0x%X, esperado acción base 0x7000", pc)
	}
	// El botón propio de la modal despacha su IMP.
	if pc := toqueConModal(t, true, false, 100, 200); pc != 0x7010 {
		t.Fatalf("botón de la modal: PC=0x%X, esperado 0x7010", pc)
	}
	t.Logf("modal-hit: bloqueado=0x7100 base=0x7000 modal=0x7010")
	// Tras dismiss, el mismo punto vuelve a la base.
	if pc := toqueConModal(t, true, true, 110, 110); pc != 0x7000 {
		t.Fatalf("tras dismiss: PC=0x%X, esperado acción base 0x7000", pc)
	}
}

// TestModalLegacySinVistaB23 (B23-condiciones, condición 1): un botón
// SOLO BotonUI (sin VistaUI, patrón legacy del menú previo a VistaUI)
// bajo una modal que cubre el punto NO despacha; tras dismiss, sí.
// Sin modal despacha (fail-open de B4 conservado fuera de modal).
func TestModalLegacySinVistaB23(t *testing.T) {
	const legacyObj = 0x5009
	escenario := func(t *testing.T, completa, conModal, cerrar bool) (*Maquina, escenarioModalB23) {
		t.Helper()
		m, esc := crearModalB23(t)
		m.HLE.Instancias[0x6003] = "DelegadoLegacy"
		m.HLE.Metodos["DelegadoLegacy"] = map[string]uint32{"accionLegacy:": 0x7020}
		// SOLO BotonUI: deliberadamente SIN entrada en HLE.Vistas.
		m.HLE.Botones[legacyObj] = &BotonUI{X: 110, Y: 110, Ancho: 80, Alto: 44,
			Target: 0x6003, Accion: "accionLegacy:", TituloTexto: "Legacy"}
		if _, tiene := m.HLE.Vistas[legacyObj]; tiene {
			t.Fatal("el botón legacy no debe tener VistaUI en este test")
		}
		if completa {
			m.HLE.Vistas[esc.modal1].Rect = [4]float32{0, 0, 320, 480}
		}
		if conModal {
			presentarB23(t, m, esc.presentador, esc.modal1, 0)
		}
		if cerrar {
			cerrarB23(t, m, esc.presentador, 0)
		}
		return m, esc
	}
	toqueLegacy := func(t *testing.T, completa, conModal, cerrar bool) uint32 {
		t.Helper()
		m, _ := escenario(t, completa, conModal, cerrar)
		tocarB15(t, m, 120, 120)
		return m.Registros.R[15]
	}

	// Sin modal: el legacy despacha su IMP propio (0x7020).
	if pc := toqueLegacy(t, false, false, false); pc != 0x7020 {
		t.Fatalf("legacy sin modal: PC=0x%X, esperado 0x7020", pc)
	}
	// Bajo modal a pantalla completa que cubre el punto: bloqueado, el
	// toque llega a la vista. Antes del arreglo despachaba (true en el
	// retorno anticipado sin VistaUI).
	if pc := toqueLegacy(t, true, true, false); pc != 0x7100 {
		t.Fatalf("legacy bajo modal completa: PC=0x%X, esperado la vista 0x7100 (bloqueado)", pc)
	}
	// Bajo modal parcial que también cubre el punto: bloqueado igual.
	if pc := toqueLegacy(t, false, true, false); pc != 0x7100 {
		t.Fatalf("legacy bajo modal parcial: PC=0x%X, esperado la vista 0x7100 (bloqueado)", pc)
	}
	// Tras dismiss de la completa: vuelve a despachar.
	if pc := toqueLegacy(t, true, true, true); pc != 0x7020 {
		t.Fatalf("legacy tras dismiss: PC=0x%X, esperado 0x7020", pc)
	}
	t.Logf("modal-legacy: bloqueado=0x7100 restaurado=0x7020")
}
