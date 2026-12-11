package maquina

import (
	"testing"

	"nucleo/loader"
)

// fabricaBotonScrollB16 monta ventana + UIScrollView (200x200 u otro rect
// dado) con un botón dentro en coords de contenido (60,70,60,31) y
// offset de scroll (30,10) salvo ajuste del caso. El botón se registra
// tanto en Botones (rect de contenido) como en Vistas (hijo del scroll),
// que es como el modelo real lo encuentra por ambas vías.
func fabricaBotonScrollB16(t *testing.T, rectScroll [4]float32) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	const winObj, scrObj, botonObj = 0x8000, 0x4300, 0x5000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, Subvistas: []uint32{scrObj}}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}

	m.HLE.Instancias[scrObj] = "UIScrollView"
	m.HLE.Vistas[scrObj] = &VistaUI{Objeto: scrObj, Clase: "UIScrollView", Rect: rectScroll, Padre: winObj,
		NumeroLineas: 1, ScrollHabilitado: true, ContentAncho: 400, ContentAlto: 400,
		ContentOffsetX: 30, ContentOffsetY: 10, Subvistas: []uint32{botonObj}}

	m.HLE.Instancias[0x6002] = "DelegadoBoton"
	m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accion:": 0x7000}
	m.HLE.Instancias[botonObj] = "UIButton"
	m.HLE.Botones[botonObj] = &BotonUI{X: 60, Y: 70, Ancho: 60, Alto: 31, Target: 0x6002, Accion: "accion:"}
	m.HLE.Vistas[botonObj] = &VistaUI{Objeto: botonObj, Clase: "UIButton", Rect: [4]float32{60, 70, 60, 31},
		Padre: scrObj, NumeroLineas: 1, ScrollHabilitado: true}
	return m, botonObj
}

// TestBotonEnScrollDespachaEnPosicionEfectivaB16: con offset (30,10) el
// botón se pinta (y se toca) en (30,60)-(90,91): el toque ahí despacha
// su acción; el mismo punto en coords sin desplazar no despacha.
func TestBotonEnScrollDespachaEnPosicionEfectivaB16(t *testing.T) {
	m, _ := fabricaBotonScrollB16(t, [4]float32{0, 0, 200, 200})
	tocarB15(t, m, 40, 70)
	if m.Registros.R[15] != 0x7000 {
		t.Fatalf("toque en posición efectiva pintada: PC=0x%X, esperado IMP del botón 0x7000", m.Registros.R[15])
	}
	// El pintor confirma la misma geometría: fondo del botón en (31,61).
	s := m.HLE.RenderizarVistas()
	if got := s.Pixel(31, 61); got != ColorVista2D("UIButton", 0x5000) {
		t.Fatalf("pintado del botón desplazado (31,61) = %v", got)
	}
	t.Logf("boton-scroll: efectivo-despacha PC=0x%X pintado(31,61)=%s", m.Registros.R[15], hex102(s.Pixel(31, 61)))

	m2, _ := fabricaBotonScrollB16(t, [4]float32{0, 0, 200, 200})
	// (100,75): dentro del rect SIN desplazar (60..120,70..101) pero
	// fuera del efectivo (30..90,60..91): no despacha al botón.
	tocarB15(t, m2, 100, 75)
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("toque sin desplazar: PC=0x%X, esperado vista 0x7100 (sin botón)", m2.Registros.R[15])
	}
}

// TestBotonFueraDeViewportScrollNoDespachaB16: punto dentro del rect
// efectivo pero fuera del viewport del scroll (rect de 50 de ancho):
// no despacha; dentro del viewport sí (control positivo).
func TestBotonFueraDeViewportScrollNoDespachaB16(t *testing.T) {
	rectScroll := [4]float32{0, 0, 50, 200} // viewport: x<50
	m, _ := fabricaBotonScrollB16(t, rectScroll)
	tocarB15(t, m, 40, 70) // efectivo (30,60)-(90,91), x=40 < 50: despacha
	if m.Registros.R[15] != 0x7000 {
		t.Fatalf("dentro del viewport: PC=0x%X, esperado botón 0x7000", m.Registros.R[15])
	}
	m2, _ := fabricaBotonScrollB16(t, rectScroll)
	tocarB15(t, m2, 70, 70) // efectivo sí, viewport no (x>=50)
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("fuera del viewport: PC=0x%X, esperado vista 0x7100 (sin botón)", m2.Registros.R[15])
	}
	t.Logf("boton-viewport: dentro PC=0x7000 fuera PC=0x%X", m2.Registros.R[15])
}
