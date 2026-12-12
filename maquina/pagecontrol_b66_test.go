package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMP de valueChanged en los escenarios B66 (sin código: solo PC).
const impValorPaginasB66 = 0x7300

// crearPaginaB66 monta por dispatch real un UIPageControl
// (20,20,200,36) hijo de la ventana. Con target registra
// addTarget:action:forControlEvents: (paginaCambiada: -> IMP
// 0x7300, máscara 4096 en [sp], patrón B30/B33).
func crearPaginaB66(t *testing.T, conTarget bool) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIPageControl"
	m.HLE.Clases[0x6004] = "DelegadoPagina"
	m.HLE.Metodos["DelegadoPagina"] = map[string]uint32{"paginaCambiada:": impValorPaginasB66}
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

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	obj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
	enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[obj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{obj}

	if conTarget {
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		target := m.Registros.R[0]
		const dirMascara = 0x9200
		m.Memoria.Escribir32(dirMascara, 4096) // UIControlEventValueChanged
		const dirAccion = 0x9300
		for i, c := range []byte("paginaCambiada:") {
			m.Memoria.Escribir8(dirAccion+uint32(i), c)
		}
		m.Memoria.Escribir8(dirAccion+uint32(len("paginaCambiada:")), 0)
		enviarMensajeHLE(t, m, obj, "addTarget:action:forControlEvents:", target, dirAccion, dirMascara)
	}
	return m, obj
}

func paginasB66(t *testing.T, m *Maquina, obj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "numberOfPages", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

func actualB66(t *testing.T, m *Maquina, obj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "currentPage", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

func fijarPaginasB66(t *testing.T, m *Maquina, obj uint32, n int) {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "setNumberOfPages:", uint32(int32(n)), 0, 0)
}

func fijarActualB66(t *testing.T, m *Maquina, obj uint32, n int) {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "setCurrentPage:", uint32(int32(n)), 0, 0)
}

// tapPaginaB66 envía began+ended en el mismo punto y devuelve el PC
// capturado justo tras el ended (dispatch de valueChanged si hubo).
func tapPaginaB66(t *testing.T, m *Maquina, x, y float32) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	enviarPanB27(t, m, "ended", x, y)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestPaginaRoundTripB66: numberOfPages/currentPage por dispatch
// real (enteros r2/r0, patrón B33) con clamp declarado a
// [0,páginas-1] al fijar la actual Y al reducir páginas (clampea a
// la última); negativas tratadas como 0; con 0 páginas currentPage
// devuelve 0.
func TestPaginaRoundTripB66(t *testing.T) {
	m, obj := crearPaginaB66(t, false)
	if paginasB66(t, m, obj) != 0 || actualB66(t, m, obj) != 0 {
		t.Fatalf("inicial: páginas=%d actual=%d, esperado 0/0", paginasB66(t, m, obj), actualB66(t, m, obj))
	}
	fijarPaginasB66(t, m, obj, 5)
	if paginasB66(t, m, obj) != 5 {
		t.Fatalf("tras set 5: páginas=%d, esperado 5", paginasB66(t, m, obj))
	}
	fijarActualB66(t, m, obj, 3)
	if got := actualB66(t, m, obj); got != 3 {
		t.Fatalf("currentPage=%v, esperado 3", got)
	}
	fijarActualB66(t, m, obj, 99)
	if got := actualB66(t, m, obj); got != 4 {
		t.Fatalf("clamp alto 99: currentPage=%v, esperado 4 (última)", got)
	}
	fijarActualB66(t, m, obj, -2)
	if got := actualB66(t, m, obj); got != 0 {
		t.Fatalf("clamp bajo -2: currentPage=%v, esperado 0", got)
	}
	fijarActualB66(t, m, obj, 2)
	fijarPaginasB66(t, m, obj, 2)
	if got := actualB66(t, m, obj); got != 1 {
		t.Fatalf("al reducir a 2 páginas: currentPage=%v, esperado 1 (última)", got)
	}
	fijarPaginasB66(t, m, obj, -3)
	if paginasB66(t, m, obj) != 0 || actualB66(t, m, obj) != 0 {
		t.Fatalf("negativas como 0: páginas=%d actual=%d, esperado 0/0",
			paginasB66(t, m, obj), actualB66(t, m, obj))
	}
	fijarActualB66(t, m, obj, 2)
	if got := actualB66(t, m, obj); got != 0 {
		t.Fatalf("con 0 páginas setCurrentPage 2: currentPage=%v, esperado 0", got)
	}
	t.Logf("pagina-roundtrip: clamp en ambos extremos, al reducir (a la última) y con 0 páginas")
}

// TestPaginaGestoMitadesB66: tap en la mitad izquierda decrementa,
// en la derecha incrementa (borde exacto = derecha, declarado),
// cruzado aplica por la mitad del ENDED; solo tracking (began
// capturado): el ended suelto no muta. valueChanged solo por gesto
// con cambio (PC del IMP capturado).
func TestPaginaGestoMitadesB66(t *testing.T) {
	m, obj := crearPaginaB66(t, true)
	fijarPaginasB66(t, m, obj, 5)
	fijarActualB66(t, m, obj, 2)

	if pc := tapPaginaB66(t, m, 60, 30); pc != impValorPaginasB66 {
		t.Fatalf("tap izquierda: PC=0x%X, esperado el IMP de valueChanged", pc)
	}
	if got := actualB66(t, m, obj); got != 1 {
		t.Fatalf("tras tap izquierda currentPage=%v, esperado 1", got)
	}
	if pc := tapPaginaB66(t, m, 180, 30); pc != impValorPaginasB66 {
		t.Fatalf("tap derecha: PC=0x%X, esperado el IMP de valueChanged", pc)
	}
	if got := actualB66(t, m, obj); got != 2 {
		t.Fatalf("tras tap derecha currentPage=%v, esperado 2", got)
	}
	// Borde exacto x=120 (mitad del rect 20..220): pertenece a la derecha.
	if pc := tapPaginaB66(t, m, 120, 30); pc != impValorPaginasB66 {
		t.Fatalf("tap en el borde: PC=0x%X, esperado el IMP de valueChanged", pc)
	}
	if got := actualB66(t, m, obj); got != 3 {
		t.Fatalf("tras tap en el borde currentPage=%v, esperado 3 (derecha)", got)
	}
	// Cruzado: began en izquierda, ended en derecha aplica por el ended.
	enviarPanB27(t, m, "began", 60, 30)
	enviarPanB27(t, m, "ended", 180, 30)
	if m.Registros.R[15] != impValorPaginasB66 {
		t.Fatalf("cruzado: PC=0x%X, esperado el IMP de valueChanged", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	if got := actualB66(t, m, obj); got != 4 {
		t.Fatalf("tras cruzado currentPage=%v, esperado 4 (mitad del ended)", got)
	}
	// Ended suelto sin began capturado: no muta (tracking-gated).
	enviarPanB27(t, m, "ended", 60, 30)
	if m.Registros.R[15] == impValorPaginasB66 {
		t.Fatal("ended suelto disparó valueChanged")
	}
	cerrarEventoPanB27(m)
	if got := actualB66(t, m, obj); got != 4 {
		t.Fatalf("tras ended suelto currentPage=%v, esperado 4 intacto", got)
	}
	t.Logf("pagina-mitades: izquierda/derecha/borde/cruzado mueven y disparan; suelto no")
}

// TestPaginaExtremosYProgramaticoB66: en los extremos el toque no
// cambia ni despacha (sin envolver); setCurrentPage: programático
// nunca dispara con IMP vivo; sin IMP el gesto fija sin crash.
func TestPaginaExtremosYProgramaticoB66(t *testing.T) {
	m, obj := crearPaginaB66(t, true)
	fijarPaginasB66(t, m, obj, 5)
	fijarActualB66(t, m, obj, 0)
	if pc := tapPaginaB66(t, m, 60, 30); pc == impValorPaginasB66 {
		t.Fatal("tap en el extremo izquierdo disparó valueChanged")
	}
	if got := actualB66(t, m, obj); got != 0 {
		t.Fatalf("extremo izquierdo: currentPage=%v, esperado 0 sin envolver", got)
	}
	fijarActualB66(t, m, obj, 4)
	if pc := tapPaginaB66(t, m, 180, 30); pc == impValorPaginasB66 {
		t.Fatal("tap en el extremo derecho disparó valueChanged")
	}
	if got := actualB66(t, m, obj); got != 4 {
		t.Fatalf("extremo derecho: currentPage=%v, esperado 4 sin envolver", got)
	}
	// Programático con IMP vivo: nunca dispara.
	fijarActualB66(t, m, obj, 1)
	if m.Registros.R[15] == impValorPaginasB66 || m.EventoActivo {
		t.Fatalf("setCurrentPage: disparó: PC=0x%X evento=%v", m.Registros.R[15], m.EventoActivo)
	}
	if got := actualB66(t, m, obj); got != 1 {
		t.Fatalf("tras setCurrentPage programático=%v, esperado 1", got)
	}

	// Sin IMP (sin target): el gesto fija igual sin crash.
	m2, obj2 := crearPaginaB66(t, false)
	fijarPaginasB66(t, m2, obj2, 3)
	fijarActualB66(t, m2, obj2, 0)
	_ = tapPaginaB66(t, m2, 180, 30)
	if got := actualB66(t, m2, obj2); got != 1 {
		t.Fatalf("sin IMP: currentPage=%v, esperado 1 tras tap derecha", got)
	}
	t.Logf("pagina-extremos: sin envolver ni dispatch en topes; programático nunca dispara")
}

// TestPaginaPintadoB66: puntos centrados horizontalmente (paso 16 pt,
// diámetro 8 pt declarados), actual distinguible en blanco, con
// n=5 y currentPage=2; con 0 páginas no se pinta punto alguno.
func TestPaginaPintadoB66(t *testing.T) {
	m, obj := crearPaginaB66(t, false)
	fijarPaginasB66(t, m, obj, 5)
	fijarActualB66(t, m, obj, 2)
	s := m.HLE.RenderizarVistas()
	off := ColorVista2D("UIPageControl#off", obj)
	fondo := ColorVista2D("UIPageControl", obj)
	// Centros: cx=120, paso 16: 88,104,120,136,152; cy=38; radio 4.
	if got := s.Pixel(120, 38); got != ColorTexto2D {
		t.Fatalf("página actual (120,38)=%v, esperado blanco distinguible", got)
	}
	if got := s.Pixel(124, 38); got != ColorTexto2D {
		t.Fatalf("borde del punto actual (124,38)=%v, esperado blanco (dx=4 inclusivo)", got)
	}
	if got := s.Pixel(125, 38); got != fondo {
		t.Fatalf("(125,38)=%v, esperado el fondo fuera del punto (dx=5)", got)
	}
	if got := s.Pixel(88, 38); got != off {
		t.Fatalf("punto inactivo (88,38)=%v, esperado el derivado «#off»", got)
	}
	if got := s.Pixel(152, 38); got != off {
		t.Fatalf("último punto (152,38)=%v, esperado «#off»", got)
	}
	if got := s.Pixel(112, 38); got != fondo {
		t.Fatalf("entre puntos (112,38)=%v, esperado el fondo", got)
	}

	fijarPaginasB66(t, m, obj, 0)
	s2 := m.HLE.RenderizarVistas()
	if got := s2.Pixel(120, 38); got != fondo {
		t.Fatalf("con 0 páginas (120,38)=%v, esperado el fondo sin puntos", got)
	}
	t.Logf("pagina-pintado: n=5 current=2 centrados (paso 16, diámetro 8); 0 páginas sin puntos")
}

// TestPaginaEndedFueraRectXB66 (condición bloqueante del crítico):
// un ended FUERA del rect en X no muta ni despacha (guarda X espejo
// del segmentado): began dentro y ended en X=10000 (muy a la
// derecha) o en X=-50 (izquierda del rect) conservan la página y
// nunca alcanzan el IMP de valueChanged.
func TestPaginaEndedFueraRectXB66(t *testing.T) {
	m, obj := crearPaginaB66(t, true)
	fijarPaginasB66(t, m, obj, 5)
	fijarActualB66(t, m, obj, 2)

	// Began en mitad izquierda, ended muy fuera a la derecha.
	enviarPanB27(t, m, "began", 60, 30)
	enviarPanB27(t, m, "ended", 10000, 30)
	if m.Registros.R[15] == impValorPaginasB66 {
		t.Fatal("ended en X=10000 despachó valueChanged (falta la guarda X)")
	}
	cerrarEventoPanB27(m)
	if got := actualB66(t, m, obj); got != 2 {
		t.Fatalf("ended en X=10000 mutó: currentPage=%v, esperado 2 intacto", got)
	}

	// Borde simétrico: began en derecha, ended a la izquierda del rect.
	enviarPanB27(t, m, "began", 180, 30)
	enviarPanB27(t, m, "ended", -50, 30)
	if m.Registros.R[15] == impValorPaginasB66 {
		t.Fatal("ended en X=-50 despachó valueChanged (falta la guarda X)")
	}
	cerrarEventoPanB27(m)
	if got := actualB66(t, m, obj); got != 2 {
		t.Fatalf("ended en X=-50 mutó: currentPage=%v, esperado 2 intacto", got)
	}
	t.Logf("pagina-fuerax: ended en X=10000 y X=-50 no mutan ni despachan")
}
