package maquina

import (
	"testing"

	"nucleo/loader"
)

// escenarioNavB24: objetos del escenario de navegación fabricado.
type escenarioNavB24 struct {
	nav  uint32
	vc1  uint32
	vc2  uint32
	btn1 uint32
	btn2 uint32
}

// crearNavB24 monta ventana visible, un UINavigationController sin
// pila y dos VCs a pantalla completa (raíz de vista en VistaUI, como
// en B23); cada uno cuelga su UINavigationBar de B19 con su item y
// título propios, una etiqueta y un botón con IMP distinto. La clase
// del nav no registra IMP para los selectores nav: manda el modelo.
func crearNavB24(t *testing.T) (*Maquina, escenarioNavB24) {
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

	esc := escenarioNavB24{nav: 0xC000, vc1: 0xC100, vc2: 0xC200, btn1: 0xC120, btn2: 0xC220}
	m.HLE.Instancias[esc.nav] = "UINavigationController"
	m.HLE.Instancias[0x6001] = "DelegadoNav1"
	m.HLE.Metodos["DelegadoNav1"] = map[string]uint32{"accion:": 0x7000}
	m.HLE.Instancias[0x6002] = "DelegadoNav2"
	m.HLE.Metodos["DelegadoNav2"] = map[string]uint32{"accion:": 0x7010}

	vc := func(vcObj, barraObj, itemObj, etiquetaObj, btnObj uint32, tituloItem, textoEtiqueta string, target uint32) {
		m.HLE.Instancias[vcObj] = "UIView"
		m.HLE.Vistas[vcObj] = &VistaUI{Objeto: vcObj, Clase: "UIView", Rect: [4]float32{0, 0, 320, 480},
			NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1}
		m.HLE.Instancias[barraObj] = "UINavigationBar"
		m.HLE.Vistas[barraObj] = &VistaUI{Objeto: barraObj, Clase: "UINavigationBar", Rect: [4]float32{0, 0, 320, 44},
			Padre: vcObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, NavItemObj: itemObj}
		m.HLE.obtenerItemNav(itemObj).Titulo = tituloItem
		m.HLE.Instancias[etiquetaObj] = "UILabel"
		m.HLE.Vistas[etiquetaObj] = &VistaUI{Objeto: etiquetaObj, Clase: "UILabel", Rect: [4]float32{20, 100, 200, 30},
			Padre: vcObj, Texto: textoEtiqueta, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1}
		m.HLE.Instancias[btnObj] = "UIButton"
		m.HLE.Botones[btnObj] = &BotonUI{X: 20, Y: 300, Ancho: 120, Alto: 44, Target: target, Accion: "accion:", TituloTexto: "Boton"}
		m.HLE.Vistas[btnObj] = &VistaUI{Objeto: btnObj, Clase: "UIButton", Rect: [4]float32{20, 300, 120, 44},
			Padre: vcObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1}
		m.HLE.Vistas[vcObj].Subvistas = []uint32{barraObj, etiquetaObj, btnObj}
	}
	vc(esc.vc1, 0xC110, 0xC301, 0xC111, esc.btn1, "Uno", "Primero", 0x6001)
	vc(esc.vc2, 0xC210, 0xC302, 0xC211, esc.btn2, "SegundoTitulo", "Segundo", 0x6002)
	return m, esc
}

func iniciarNavB24(t *testing.T, m *Maquina, nav, raiz uint32) {
	t.Helper()
	enviarMensajeHLE(t, m, nav, "initWithRootViewController:", raiz, 0, 0)
}

func empujarNavB24(t *testing.T, m *Maquina, nav, vc uint32) {
	t.Helper()
	enviarMensajeHLE(t, m, nav, "pushViewController:animated:", vc, 1, 0)
}

func sacarNavB24(t *testing.T, m *Maquina, nav uint32) uint32 {
	t.Helper()
	enviarMensajeHLE(t, m, nav, "popViewControllerAnimated", 1, 0, 0)
	return m.Registros.R[0]
}

func topNavB24(t *testing.T, m *Maquina, nav uint32) uint32 {
	t.Helper()
	enviarMensajeHLE(t, m, nav, "topViewController", 0, 0, 0)
	return m.Registros.R[0]
}

// tituloEnBarraB24: (minX, cantidad) de tinta blanca en la franja de
// la barra (0..320, 0..44): dónde empieza el título pintado.
func tituloEnBarraB24(s *Superficie2D) (int, int) {
	minX, cuenta := 320, 0
	for y := 0; y < 44; y++ {
		for x := 0; x < 320; x++ {
			if s.Pixel(x, y) == ColorTexto2D {
				cuenta++
				if x < minX {
					minX = x
				}
			}
		}
	}
	return minX, cuenta
}

// TestNavDispatchB24: init/push/pop/top por _objc_msgSend; pop en raíz
// no cambia nada y devuelve nil; push duplicado y nil ignorados.
func TestNavDispatchB24(t *testing.T) {
	m, esc := crearNavB24(t)
	iniciarNavB24(t, m, esc.nav, esc.vc1)
	if got := topNavB24(t, m, esc.nav); got != esc.vc1 {
		t.Fatalf("tras init: top=0x%X, esperado raíz 0x%X", got, esc.vc1)
	}
	if len(m.HLE.NavPilas[esc.nav]) != 1 {
		t.Fatalf("tras init: pila=%v", m.HLE.NavPilas[esc.nav])
	}

	empujarNavB24(t, m, esc.nav, esc.vc2)
	if got := topNavB24(t, m, esc.nav); got != esc.vc2 {
		t.Fatalf("tras push: top=0x%X, esperado segundo 0x%X", got, esc.vc2)
	}
	if len(m.HLE.NavPilas[esc.nav]) != 2 {
		t.Fatalf("tras push: pila=%v, esperado 2", m.HLE.NavPilas[esc.nav])
	}

	// Push del mismo VC otra vez y push nil: ignorados, sin duplicar.
	empujarNavB24(t, m, esc.nav, esc.vc2)
	empujarNavB24(t, m, esc.nav, 0)
	if len(m.HLE.NavPilas[esc.nav]) != 2 {
		t.Fatalf("push duplicado/nil cambió la pila: %v", m.HLE.NavPilas[esc.nav])
	}
	if got := topNavB24(t, m, esc.nav); got != esc.vc2 {
		t.Fatalf("tras push duplicado: top=0x%X, esperado 0x%X", got, esc.vc2)
	}

	// Pop: devuelve el VC quitado y el top vuelve a la raíz.
	if sacado := sacarNavB24(t, m, esc.nav); sacado != esc.vc2 {
		t.Fatalf("pop devolvió 0x%X, esperado el segundo 0x%X", sacado, esc.vc2)
	}
	if got := topNavB24(t, m, esc.nav); got != esc.vc1 {
		t.Fatalf("tras pop: top=0x%X, esperado el primero 0x%X", got, esc.vc1)
	}

	// Pop en raíz: no crash, devuelve nil y el top no cambia.
	if sacado := sacarNavB24(t, m, esc.nav); sacado != 0 {
		t.Fatalf("pop en raíz devolvió 0x%X, esperado nil", sacado)
	}
	if got := topNavB24(t, m, esc.nav); got != esc.vc1 {
		t.Fatalf("tras pop en raíz: top=0x%X, esperado la raíz 0x%X", got, esc.vc1)
	}
	if len(m.HLE.NavPilas[esc.nav]) != 1 {
		t.Fatalf("pop en raíz cambió la pila: %v", m.HLE.NavPilas[esc.nav])
	}
	t.Logf("nav-dispatch: push/pop/top ok, pop-en-raiz=nil top=0x%X", topNavB24(t, m, esc.nav))

	// Init con raíz nil y push sin init previo.
	m2, esc2 := crearNavB24(t)
	iniciarNavB24(t, m2, esc2.nav, 0)
	if got := topNavB24(t, m2, esc2.nav); got != 0 {
		t.Fatalf("init nil: top=0x%X, esperado 0", got)
	}
	empujarNavB24(t, m2, esc2.nav, esc2.vc1)
	if got := topNavB24(t, m2, esc2.nav); got != esc2.vc1 {
		t.Fatalf("push sin init: top=0x%X, esperado 0x%X (actúa de raíz)", got, esc2.vc1)
	}
}

// TestNavPintadoB24: se pinta el top (fondo y título de SU barra); el
// resto queda tapado; pop restaura la vista anterior con su título.
func TestNavPintadoB24(t *testing.T) {
	m, esc := crearNavB24(t)
	colorVC1 := ColorVista2D("UIView", esc.vc1)
	colorVC2 := ColorVista2D("UIView", esc.vc2)
	colorBtn1 := ColorVista2D("UIButton", esc.btn1)
	colorBtn2 := ColorVista2D("UIButton", esc.btn2)

	iniciarNavB24(t, m, esc.nav, esc.vc1)
	s1 := m.HLE.RenderizarVistas()
	minX1, cuenta1 := tituloEnBarraB24(s1)
	t.Logf("nav-pintado-raiz: fondo(10,470)=%s titulo(minX=%d tinta=%d)", hex102(s1.Pixel(10, 470)), minX1, cuenta1)
	if got := s1.Pixel(10, 470); got != colorVC1 {
		t.Fatalf("raíz: fondo (10,470) = %v, esperado fondo VC1", got)
	}
	if cuenta1 == 0 {
		t.Fatal("raíz: la barra no muestra título")
	}
	if got := s1.Pixel(22, 302); got != colorBtn1 {
		t.Fatalf("raíz: botón (22,302) = %v, esperado botón VC1", got)
	}

	empujarNavB24(t, m, esc.nav, esc.vc2)
	s2 := m.HLE.RenderizarVistas()
	minX2, cuenta2 := tituloEnBarraB24(s2)
	t.Logf("nav-pintado-top2: fondo(10,470)=%s titulo(minX=%d tinta=%d)", hex102(s2.Pixel(10, 470)), minX2, cuenta2)
	if got := s2.Pixel(10, 470); got != colorVC2 {
		t.Fatalf("top2: fondo (10,470) = %v, esperado fondo VC2 (VC1 tapado)", got)
	}
	if cuenta2 == 0 {
		t.Fatal("top2: la barra no muestra el título de VC2")
	}
	if minX2 == minX1 {
		t.Fatalf("top2: el título empieza en el mismo x=%d que el de la raíz (¿misma barra?)", minX2)
	}
	if got := s2.Pixel(22, 302); got != colorBtn2 {
		t.Fatalf("top2: botón (22,302) = %v, esperado botón VC2", got)
	}

	// Pop: vuelve la vista anterior con SU fondo y SU título.
	sacarNavB24(t, m, esc.nav)
	s3 := m.HLE.RenderizarVistas()
	minX3, cuenta3 := tituloEnBarraB24(s3)
	t.Logf("nav-pintado-pop: fondo(10,470)=%s titulo(minX=%d tinta=%d)", hex102(s3.Pixel(10, 470)), minX3, cuenta3)
	if got := s3.Pixel(10, 470); got != colorVC1 {
		t.Fatalf("pop: fondo (10,470) = %v, esperado fondo VC1 restaurado", got)
	}
	if cuenta3 == 0 || minX3 != minX1 {
		t.Fatalf("pop: título (minX=%d tinta=%d) no restauró el de la raíz (minX=%d)", minX3, cuenta3, minX1)
	}
}

// TestNavHitTestB24: bajo la pila, el botón del VC tapado no despacha
// y el del top sí; tras pop, el primero vuelve a despachar.
func TestNavHitTestB24(t *testing.T) {
	toque := func(t *testing.T, empujado, sacado bool) uint32 {
		t.Helper()
		m, esc := crearNavB24(t)
		iniciarNavB24(t, m, esc.nav, esc.vc1)
		if empujado {
			empujarNavB24(t, m, esc.nav, esc.vc2)
		}
		if sacado {
			sacarNavB24(t, m, esc.nav)
		}
		tocarB15(t, m, 30, 310)
		return m.Registros.R[15]
	}

	if pc := toque(t, false, false); pc != 0x7000 {
		t.Fatalf("solo raíz: PC=0x%X, esperado botón VC1 0x7000", pc)
	}
	if pc := toque(t, true, false); pc != 0x7010 {
		t.Fatalf("con VC2 encima: PC=0x%X, esperado botón VC2 0x7010 (VC1 tapado)", pc)
	}
	t.Logf("nav-hit: raiz=0x7000 top2=0x7010")
	if pc := toque(t, true, true); pc != 0x7000 {
		t.Fatalf("tras pop: PC=0x%X, esperado botón VC1 0x7000", pc)
	}
}

// TestModalSobreNavTopB24 (C3-1): con VC2 de top y una modal parcial
// encima, la zona de solape pinta la MODAL, fuera de su rect se ve el
// top, y tras dismiss vuelve el top — por píxeles en las tres fases.
func TestModalSobreNavTopB24(t *testing.T) {
	m, esc := crearNavB24(t)
	const modalObj, etiquetaModal = 0xB100, 0xB110
	m.HLE.Instancias[modalObj] = "UIView"
	m.HLE.Vistas[modalObj] = &VistaUI{Objeto: modalObj, Clase: "UIView", Rect: [4]float32{60, 60, 200, 180},
		NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1}
	m.HLE.Instancias[etiquetaModal] = "UILabel"
	m.HLE.Vistas[etiquetaModal] = &VistaUI{Objeto: etiquetaModal, Clase: "UILabel", Rect: [4]float32{80, 80, 180, 30},
		Padre: modalObj, Texto: "Modal", NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1}
	m.HLE.Vistas[modalObj].Subvistas = []uint32{etiquetaModal}

	colorVC2 := ColorVista2D("UIView", esc.vc2)
	colorModal := ColorVista2D("UIView", modalObj)
	colorEtiqueta := ColorVista2D("UILabel", etiquetaModal)

	iniciarNavB24(t, m, esc.nav, esc.vc1)
	empujarNavB24(t, m, esc.nav, esc.vc2)

	// Fase 0 (solo top): solape futuro y etiqueta son del top.
	s0 := m.HLE.RenderizarVistas()
	if got := s0.Pixel(250, 230); got != colorVC2 {
		t.Fatalf("sin modal: solape (250,230) = %v, esperado fondo del top VC2", got)
	}
	if got := s0.Pixel(81, 81); got != colorVC2 {
		t.Fatalf("sin modal: zona etiqueta (81,81) = %v, esperado fondo del top VC2", got)
	}

	// El top presenta la modal (parcial 60,60,200,180), sin completion.
	presentarB23(t, m, esc.vc2, modalObj, 0)
	s1 := m.HLE.RenderizarVistas()
	t.Logf("modal-sobre-top: solape(250,230)=%s etiqueta(81,81)=%s fuera(300,470)=%s",
		hex102(s1.Pixel(250, 230)), hex102(s1.Pixel(81, 81)), hex102(s1.Pixel(300, 470)))
	// Solape: manda la modal (fondo y fondo de su etiqueta).
	if got := s1.Pixel(250, 230); got != colorModal {
		t.Fatalf("con modal: solape (250,230) = %v, esperado fondo modal", got)
	}
	if got := s1.Pixel(81, 81); got != colorEtiqueta {
		t.Fatalf("con modal: etiqueta (81,81) = %v, esperado fondo de la etiqueta modal", got)
	}
	// Fuera del rect de la modal: se sigue viendo el top.
	if got := s1.Pixel(300, 470); got != colorVC2 {
		t.Fatalf("con modal: fuera de ella (300,470) = %v, esperado fondo del top VC2", got)
	}
	// Y el texto de la modal dejó glifos en su etiqueta.
	tinta := 0
	for y := 80; y < 110; y++ {
		for x := 80; x < 260; x++ {
			if s1.Pixel(x, y) == ColorTexto2D {
				tinta++
			}
		}
	}
	if tinta == 0 {
		t.Fatal("con modal: su etiqueta no dejó ningún glifo sobre el top")
	}

	// Tras dismiss sobre el presentador (el top): vuelve el top.
	cerrarB23(t, m, esc.vc2, 0)
	s2 := m.HLE.RenderizarVistas()
	t.Logf("modal-sobre-top-restaurado: solape(250,230)=%s etiqueta(81,81)=%s",
		hex102(s2.Pixel(250, 230)), hex102(s2.Pixel(81, 81)))
	if got := s2.Pixel(250, 230); got != colorVC2 {
		t.Fatalf("tras dismiss: solape (250,230) = %v, esperado el top VC2 restaurado", got)
	}
	if got := s2.Pixel(81, 81); got != colorVC2 {
		t.Fatalf("tras dismiss: etiqueta (81,81) = %v, esperado el top VC2 restaurado", got)
	}
}

// TestNavLegacySinVistaB24 (C3-2): un botón solo BotonUI (sin VistaUI)
// bajo el top que cubre el punto NO despacha; tras pop del top (el
// revelado, parcial, ya no cubre el punto) SÍ despacha. Simétrico al
// legacy modal de B23-condiciones.
func TestNavLegacySinVistaB24(t *testing.T) {
	const legacyObj = 0x5009
	escenario := func(t *testing.T, empujado, sacado bool) *Maquina {
		t.Helper()
		m, esc := crearNavB24(t)
		// VC1 (raíz) parcial: su rect NO cubre el punto del legacy.
		m.HLE.Vistas[esc.vc1].Rect = [4]float32{0, 0, 320, 200}
		m.HLE.Instancias[0x6003] = "DelegadoLegacy"
		m.HLE.Metodos["DelegadoLegacy"] = map[string]uint32{"accionLegacy:": 0x7020}
		// SOLO BotonUI, sin VistaUI, fuera de los rects de btn1/btn2.
		m.HLE.Botones[legacyObj] = &BotonUI{X: 200, Y: 300, Ancho: 80, Alto: 44,
			Target: 0x6003, Accion: "accionLegacy:", TituloTexto: "Legacy"}
		if _, tiene := m.HLE.Vistas[legacyObj]; tiene {
			t.Fatal("el botón legacy no debe tener VistaUI en este test")
		}
		iniciarNavB24(t, m, esc.nav, esc.vc1)
		if empujado {
			empujarNavB24(t, m, esc.nav, esc.vc2) // top a pantalla completa
		}
		if sacado {
			sacarNavB24(t, m, esc.nav)
		}
		return m
	}
	toqueLegacy := func(t *testing.T, empujado, sacado bool) uint32 {
		t.Helper()
		m := escenario(t, empujado, sacado)
		tocarB15(t, m, 220, 320)
		return m.Registros.R[15]
	}

	// Sin push: el top parcial no cubre el punto y el legacy despacha
	// (fail-open de B4 fuera de cobertura, como en B23-condiciones).
	if pc := toqueLegacy(t, false, false); pc != 0x7020 {
		t.Fatalf("legacy sin push: PC=0x%X, esperado 0x7020", pc)
	}
	// Con VC2 de top cubriendo el punto: bloqueado, llega a la vista.
	if pc := toqueLegacy(t, true, false); pc != 0x7100 {
		t.Fatalf("legacy bajo el top: PC=0x%X, esperado la vista 0x7100 (bloqueado)", pc)
	}
	// Tras pop del top: el revelado parcial no cubre y despacha.
	if pc := toqueLegacy(t, true, true); pc != 0x7020 {
		t.Fatalf("legacy tras pop: PC=0x%X, esperado 0x7020", pc)
	}
	t.Logf("nav-legacy: bloqueado=0x7100 restaurado=0x7020")
}
