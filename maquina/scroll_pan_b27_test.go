package maquina

import (
	"testing"

	"nucleo/core"
	"nucleo/loader"
)

// escenarioPanB27: objetos del escenario de pan fabricado.
type escenarioPanB27 struct {
	scroll uint32
	boton  uint32
}

// crearScrollPanB27 monta ventana + UIScrollView (0,0,320,240) con
// contenido dado (por defecto 400×400: máx offset (80,160)), una
// etiqueta y un botón hijos en coords de contenido. La vista de
// pruebas registra las tres fases para los caminos sin pan.
func crearScrollPanB27(t *testing.T, contentAncho, contentAlto float32, habilitado bool, offX, offY float32) (*Maquina, escenarioPanB27) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:": 0x7100,
		"touchesMoved:withEvent:": 0x7101,
		"touchesBegan:withEvent:": 0x7102,
	}
	esc := escenarioPanB27{scroll: 0x4300, boton: 0x5000}
	m.HLE.Instancias[esc.scroll] = "UIScrollView"
	m.HLE.Vistas[esc.scroll] = &VistaUI{Objeto: esc.scroll, Clase: "UIScrollView", Rect: [4]float32{0, 0, 320, 240},
		Padre: winObj, NumeroLineas: 1, ScrollHabilitado: habilitado, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1,
		ContentAncho: contentAncho, ContentAlto: contentAlto, ContentOffsetX: offX, ContentOffsetY: offY}
	m.HLE.Vistas[winObj].Subvistas = []uint32{esc.scroll}

	m.HLE.Instancias[0x6001] = "DelegadoBoton"
	m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accion:": 0x7000}
	m.HLE.Instancias[esc.boton] = "UIButton"
	m.HLE.Botones[esc.boton] = &BotonUI{X: 20, Y: 100, Ancho: 120, Alto: 44, Target: 0x6001, Accion: "accion:", TituloTexto: "Boton"}
	m.HLE.Vistas[esc.boton] = &VistaUI{Objeto: esc.boton, Clase: "UIButton", Rect: [4]float32{20, 100, 120, 44},
		Padre: esc.scroll, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Vistas[esc.scroll].Subvistas = []uint32{esc.boton}
	return m, esc
}

func enviarPanB27(t *testing.T, m *Maquina, fase string, x, y float32) {
	t.Helper()
	var err error
	switch fase {
	case "began":
		err = m.EnviarToqueInicio(x, y)
	case "moved":
		err = m.EnviarToqueMovimiento(x, y)
	case "ended":
		err = m.EnviarToque(x, y)
	}
	if err != nil {
		t.Fatalf("%s (%v,%v): %v", fase, x, y, err)
	}
}

func cerrarEventoPanB27(m *Maquina) { m.atenderSVC(core.SvcEventoFin) }

// TestScrollPanDesplazamientoB27: arrastre en ambos sentidos con
// offset resultante exacto (arriba sube el contenido: offsetY
// aumenta; abajo disminuye; izquierda offsetX aumenta).
func TestScrollPanDesplazamientoB27(t *testing.T) {
	// Arriba: began y=200, moved a y=150 (dy=-50) -> offsetY=50.
	m, esc := crearScrollPanB27(t, 400, 400, true, 0, 0)
	enviarPanB27(t, m, "began", 160, 200)
	enviarPanB27(t, m, "moved", 160, 150)
	vista := m.HLE.Vistas[esc.scroll]
	if vista.ContentOffsetY != 50 || vista.ContentOffsetX != 0 {
		t.Fatalf("arrastre arriba: offset=(%v,%v), esperado (0,50)", vista.ContentOffsetX, vista.ContentOffsetY)
	}
	enviarPanB27(t, m, "ended", 160, 150)
	if vista.ContentOffsetY != 50 {
		t.Fatalf("tras ended: offsetY=%v, esperado 50 conservado", vista.ContentOffsetY)
	}
	t.Logf("pan-arriba: offsetY=50")

	// Abajo desde offset preset 60: dy=+60 -> offsetY=0.
	m2, esc2 := crearScrollPanB27(t, 400, 400, true, 0, 60)
	enviarPanB27(t, m2, "began", 160, 100)
	enviarPanB27(t, m2, "moved", 160, 160)
	vista2 := m2.HLE.Vistas[esc2.scroll]
	if vista2.ContentOffsetY != 0 {
		t.Fatalf("arrastre abajo: offsetY=%v, esperado 0", vista2.ContentOffsetY)
	}
	enviarPanB27(t, m2, "ended", 160, 160)

	// Izquierda: dx=-50 -> offsetX=50 (máx 80).
	m3, esc3 := crearScrollPanB27(t, 400, 400, true, 0, 0)
	enviarPanB27(t, m3, "began", 200, 100)
	enviarPanB27(t, m3, "moved", 150, 100)
	vista3 := m3.HLE.Vistas[esc3.scroll]
	if vista3.ContentOffsetX != 50 || vista3.ContentOffsetY != 0 {
		t.Fatalf("arrastre izquierda: offset=(%v,%v), esperado (50,0)", vista3.ContentOffsetX, vista3.ContentOffsetY)
	}
	enviarPanB27(t, m3, "ended", 150, 100)
	t.Logf("pan-direcciones: arriba=50 abajo=0 izquierda=50")
}

// TestScrollPanClampB27: el arrastre más allá de los bordes se detiene
// en el máximo/mínimo de B13 en cada paso.
func TestScrollPanClampB27(t *testing.T) {
	m, esc := crearScrollPanB27(t, 400, 400, true, 0, 0)
	vista := m.HLE.Vistas[esc.scroll]
	enviarPanB27(t, m, "began", 160, 200)
	enviarPanB27(t, m, "moved", 160, 0) // dy=-200 -> clamp a máx 400-240=160
	if vista.ContentOffsetY != 160 {
		t.Fatalf("clamp superior: offsetY=%v, esperado el máximo 160", vista.ContentOffsetY)
	}
	enviarPanB27(t, m, "moved", 160, 400) // dy=+200 desde el ancla -> clamp a 0
	if vista.ContentOffsetY != 0 {
		t.Fatalf("clamp inferior: offsetY=%v, esperado 0", vista.ContentOffsetY)
	}
	enviarPanB27(t, m, "began", 200, 100)
	_ = vista
	// (un segundo began reinicia el ancla; el offset sigue en 0)
	enviarPanB27(t, m, "moved", 0, 100) // dx=-200 -> clamp a máx 400-320=80
	if vista.ContentOffsetX != 80 {
		t.Fatalf("clamp derecho: offsetX=%v, esperado el máximo 80", vista.ContentOffsetX)
	}
	enviarPanB27(t, m, "ended", 0, 100)
	t.Logf("pan-clamp: maxY=160 minY=0 maxX=80")
}

// TestScrollPanTapB27: tap sin desplazamiento (began+ended en el mismo
// punto) no altera el offset y conserva la precedencia de tap
// (botón sobre el scroll despacha; zona vacía llega a la vista).
func TestScrollPanTapB27(t *testing.T) {
	m, esc := crearScrollPanB27(t, 400, 400, true, 0, 0)
	vista := m.HLE.Vistas[esc.scroll]
	enviarPanB27(t, m, "began", 30, 110) // dentro del botón hijo
	enviarPanB27(t, m, "ended", 30, 110)
	if m.Registros.R[15] != 0x7000 {
		t.Fatalf("tap sobre botón: PC=0x%X, esperado acción 0x7000", m.Registros.R[15])
	}
	if vista.ContentOffsetX != 0 || vista.ContentOffsetY != 0 {
		t.Fatalf("tap alteró el offset: (%v,%v)", vista.ContentOffsetX, vista.ContentOffsetY)
	}
	cerrarEventoPanB27(m)

	// Tap en zona vacía del scroll: llega a la vista, sin offset.
	m2, esc2 := crearScrollPanB27(t, 400, 400, true, 0, 0)
	enviarPanB27(t, m2, "began", 200, 200)
	enviarPanB27(t, m2, "ended", 200, 200)
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("tap en vacío: PC=0x%X, esperado la vista 0x7100", m2.Registros.R[15])
	}
	vista2 := m2.HLE.Vistas[esc2.scroll]
	if vista2.ContentOffsetX != 0 || vista2.ContentOffsetY != 0 {
		t.Fatalf("tap en vacío alteró el offset: (%v,%v)", vista2.ContentOffsetX, vista2.ContentOffsetY)
	}
	t.Logf("pan-tap: botón=0x7000 vacío=0x7100 offset intacto")
}

// TestScrollPanInerteB27: scrollEnabled=false y contenido que cabe en
// los bounds no cambian el offset con el arrastre (declarado).
func TestScrollPanInerteB27(t *testing.T) {
	// Deshabilitado: las fases caen a la vista (IMP registrados) y el
	// offset no se mueve.
	m, esc := crearScrollPanB27(t, 400, 400, false, 0, 0)
	vista := m.HLE.Vistas[esc.scroll]
	enviarPanB27(t, m, "began", 160, 200)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 160, 100)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 100)
	if vista.ContentOffsetX != 0 || vista.ContentOffsetY != 0 {
		t.Fatalf("scroll deshabilitado: offset=(%v,%v), esperado (0,0)", vista.ContentOffsetX, vista.ContentOffsetY)
	}
	cerrarEventoPanB27(m)

	// Sin contenido desplazable (400x400 no: aquí 320x240 = bounds).
	m2, esc2 := crearScrollPanB27(t, 320, 240, true, 0, 0)
	vista2 := m2.HLE.Vistas[esc2.scroll]
	enviarPanB27(t, m2, "began", 160, 200)
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "moved", 160, 100)
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "ended", 160, 100)
	if vista2.ContentOffsetX != 0 || vista2.ContentOffsetY != 0 {
		t.Fatalf("sin contenido: offset=(%v,%v), esperado (0,0)", vista2.ContentOffsetX, vista2.ContentOffsetY)
	}
	t.Logf("pan-inerte: deshabilitado y sin-contenido sin cambio de offset")
}

// TestScrollPanPintadoEHitTestB27: tras arrastrar, el hijo aparece en
// su posición desplazada en los píxeles y el hit-test sigue a esa
// posición (el tap en el sitio viejo ya no despacha el botón).
func TestScrollPanPintadoEHitTestB27(t *testing.T) {
	colorBoton := ColorVista2D("UIButton", 0x5000)

	// Pintado: botón en contenido (20,100); tras pan arriba 50 su
	// esquina visible está en (22,52) y ya no en (22,102).
	m, esc := crearScrollPanB27(t, 400, 400, true, 0, 0)
	s0 := m.HLE.RenderizarVistas()
	if got := s0.Pixel(22, 102); got != colorBoton {
		t.Fatalf("antes del pan: botón (22,102) = %v, esperado su fondo", got)
	}
	enviarPanB27(t, m, "began", 160, 200)
	enviarPanB27(t, m, "moved", 160, 150)
	enviarPanB27(t, m, "ended", 160, 150)
	s1 := m.HLE.RenderizarVistas()
	t.Logf("pan-pintado: nuevo(22,52)=%s viejo(22,102)=%s", hex102(s1.Pixel(22, 52)), hex102(s1.Pixel(22, 102)))
	if got := s1.Pixel(22, 52); got != colorBoton {
		t.Fatalf("tras el pan: botón desplazado (22,52) = %v, esperado su fondo", got)
	}
	if got := s1.Pixel(22, 102); got == colorBoton {
		t.Fatal("tras el pan: el botón sigue pintado en su sitio viejo (22,102)")
	}
	_ = esc

	// Hit-test en la posición pintada (misma máquina, ended consumido
	// no abrió evento): tap en (30,60) despacha; en (30,110) ya no.
	enviarPanB27(t, m, "began", 30, 60)
	enviarPanB27(t, m, "ended", 30, 60)
	if m.Registros.R[15] != 0x7000 {
		t.Fatalf("tap en la posición desplazada: PC=0x%X, esperado el botón 0x7000", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "began", 30, 110)
	enviarPanB27(t, m, "ended", 30, 110)
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("tap en la posición vieja: PC=0x%X, esperado la vista 0x7100", m.Registros.R[15])
	}
	t.Logf("pan-hit: desplazado=0x7000 viejo=0x7100")
}

// TestScrollPanIdleIntercaladoB27 (condición CONFIRMADA B27):
// began→moved con desplazamiento→DespacharEventoUI() (idle) intercalado
// →ended real: el idle NO debe cerrar el pan en curso; el ended se
// consume como el final del arrastre sin despachar ningún tap (ni PC
// de botón ni de vista) y el offset final es el del arrastre.
func TestScrollPanIdleIntercaladoB27(t *testing.T) {
	m, esc := crearScrollPanB27(t, 400, 400, true, 0, 0)
	vista := m.HLE.Vistas[esc.scroll]

	enviarPanB27(t, m, "began", 160, 200)
	enviarPanB27(t, m, "moved", 160, 150) // dy=-50 -> offsetY=50
	if vista.ContentOffsetY != 50 {
		t.Fatalf("tras moved: offsetY=%v, esperado 50", vista.ContentOffsetY)
	}
	if !m.panActivo {
		t.Fatal("tras moved: el pan no está activo")
	}

	// Idle intercalado: NO es un ended; el pan en curso sigue vivo.
	m.DespacharEventoUI()
	if !m.panActivo {
		t.Fatal("el idle intercalado cerró el pan en curso (defecto B27)")
	}

	// Ended real en el punto desplazado: lo consume el gesto, cero
	// despachos de tap (ni botón 0x7000 ni vista 0x7100 alcanzados).
	enviarPanB27(t, m, "ended", 160, 150)
	if pc := m.Registros.R[15]; pc == 0x7000 || pc == 0x7100 {
		t.Fatalf("el ended del arrastre despachó un tap: PC=0x%X", pc)
	}
	if vista.ContentOffsetY != 50 || vista.ContentOffsetX != 0 {
		t.Fatalf("offset final=(%v,%v), esperado (0,50)", vista.ContentOffsetX, vista.ContentOffsetY)
	}
	if m.panActivo {
		t.Fatal("tras el ended real el pan sigue activo")
	}
	t.Logf("pan-idle-intercalado: sin tap, offsetY=50, PC=0x%X", m.Registros.R[15])
}
