package maquina

import (
	"math"
	"testing"
)

// TestUIScreenEscalaDispatchB9: con perfil retina (640x960 px @2) el
// dispatch devuelve scale=2 y bounds en PUNTOS (320x480), como antes.
func TestUIScreenEscalaDispatchB9(t *testing.T) {
	m := Nueva(0x10000)
	screen := m.HLE.PantallaPrincipal()
	if got := m.HLE.EscalaPantallaEfectiva(); got != 1 {
		t.Fatalf("escala por defecto = %v, esperado 1", got)
	}

	m.HLE.ConfigurarPerfilPantalla(640, 960, 2)
	if got := m.HLE.EscalaPantallaEfectiva(); got != 2 {
		t.Fatalf("escala retina = %v, esperado 2", got)
	}
	if got := m.HLE.BoundsPantalla(); got != [4]float32{0, 0, 320, 480} {
		t.Fatalf("bounds en puntos retina = %v, esperado [0 0 320 480]", got)
	}
	if got := m.HLE.ApplicationFramePantalla(); got != [4]float32{0, 0, 320, 460} {
		t.Fatalf("applicationFrame retina = %v", got)
	}
	if ancho, alto := m.HLE.DimensionesPixelesPantalla(); ancho != 640 || alto != 960 {
		t.Fatalf("píxeles del perfil = %dx%d, esperado 640x960", ancho, alto)
	}

	// Dispatch real vía _objc_msgSend: scale, bounds y applicationFrame.
	enviarMensajeHLE(t, m, screen, "scale", 0, 0, 0)
	if m.Registros.R[0] != math.Float32bits(2) {
		t.Fatalf("scale vía msgSend = bits 0x%X, esperado 2.0", m.Registros.R[0])
	}
	const dest = 0x9000
	medir := func(selector string) [4]float32 {
		t.Helper()
		m.Registros.R[0] = dest
		m.Registros.R[1] = screen
		m.Registros.R[2] = m.direccionCadena(selector)
		if err := m.Llamar("_objc_msgSend"); err != nil {
			t.Fatalf("msgSend sret %s: %v", selector, err)
		}
		var rect [4]float32
		for i := range rect {
			rect[i] = math.Float32frombits(m.Memoria.Leer32(dest + uint32(i*4)))
		}
		return rect
	}
	if rect := medir("bounds"); rect != [4]float32{0, 0, 320, 480} {
		t.Fatalf("bounds vía msgSend retina = %v", rect)
	}
	if rect := medir("applicationFrame"); rect != [4]float32{0, 0, 320, 460} {
		t.Fatalf("applicationFrame vía msgSend retina = %v", rect)
	}

	// Escalas inválidas se ignoran (conservan la vigente).
	for _, invalida := range []float32{0, -1, 1.5, float32(math.NaN())} {
		m.HLE.ConfigurarEscalaPantalla(invalida)
		if got := m.HLE.EscalaPantallaEfectiva(); got != 2 {
			t.Fatalf("escala inválida %v cambió la efectiva a %v", invalida, got)
		}
	}
}

// TestPintarEscala2B9: con perfil @2 la fixture HelloUIKit (bounds en
// puntos del perfil) pinta el doble de píxeles: rects y glifos escalan
// en bloques enteros; las posiciones relativas a B8 se conservan.
func TestPintarEscala2B9(t *testing.T) {
	m := cargarHelloConPerfil(t, func(m *Maquina) {
		m.HLE.ConfigurarPerfilPantalla(640, 960, 2)
	})
	s := m.HLE.RenderizarVistas()
	if s.Ancho != 640 || s.Alto != 960 {
		t.Fatalf("superficie retina = %dx%d, esperado 640x960", s.Ancho, s.Alto)
	}
	j := m.HLE.InstantaneaVistas()
	if j.Pantalla != [4]float32{0, 0, 320, 480} {
		t.Fatalf("pantalla del contrato (puntos) = %v", j.Pantalla)
	}
	vista := buscarPlana(t, j, "HelloView")
	lab := buscarPlana(t, j, "UILabel")
	bot := buscarPlana(t, j, "UIButton")
	colorVista := ColorVista2D(vista.Clase, vista.Objeto)
	colorLab := ColorVista2D(lab.Clase, lab.Objeto)
	colorBot := ColorVista2D(bot.Clase, bot.Objeto)
	t.Logf("escala2: vista(10,10)=%s H(48,66)=%s boton(320,244)=%s esquina(224,204)=%s",
		hex102(s.Pixel(10, 10)), hex102(s.Pixel(48, 66)), hex102(s.Pixel(320, 244)), hex102(s.Pixel(224, 204)))

	// Vista raíz: punto (5,5)pt -> (10,10)px.
	if got := s.Pixel(10, 10); got != colorVista {
		t.Fatalf("vista raíz a escala2 = %v, esperado %v", got, colorVista)
	}
	// Glifo 'H': (24,33)pt -> (48,66)px, bloque 4x4 (escalaTexto2 x escala2).
	for _, p := range [][2]int{{48, 66}, {51, 66}, {48, 69}, {51, 69}} {
		if got := s.Pixel(p[0], p[1]); got != ColorTexto2D {
			t.Fatalf("glifo H bloque en %v = %v, esperado texto %v", p, got, ColorTexto2D)
		}
	}
	// Fondo de etiqueta junto al glifo: (23,33)pt vacio -> px (46,66) fondo.
	if got := s.Pixel(46, 66); got != colorLab {
		t.Fatalf("fondo junto a H = %v, esperado etiqueta %v", got, colorLab)
	}
	// Botón: centro (160,122)pt -> (320,244)px sigue en glifo (la 'l').
	if got := s.Pixel(320, 244); got != ColorTexto2D {
		t.Fatalf("centro de botón a escala2 = %v, esperado glifo %v", got, ColorTexto2D)
	}
	// Esquina del botón sin texto: (112,102)pt -> (224,204)px fondo.
	if got := s.Pixel(224, 204); got != colorBot {
		t.Fatalf("esquina de botón a escala2 = %v, esperado fondo %v", got, colorBot)
	}
	// La etiqueta ocupa el doble: su esquina (21,21)pt -> (42,42)px es fondo.
	if got := s.Pixel(42, 42); got != colorLab {
		t.Fatalf("esquina de etiqueta a escala2 = %v, esperado %v", got, colorLab)
	}
}

// TestPintarJerarquiaEscalaManualB9: PintarJerarquiaEnEscala mapea puntos
// a píxeles; PintarJerarquiaEn (escala 1) queda como B5.
func TestPintarJerarquiaEscalaManualB9(t *testing.T) {
	const winObj, hijoObj = 0x4014, 0x4100
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 100, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 100, 100}, Nivel: 0, Subvistas: []uint32{hijoObj}},
			{Objeto: hijoObj, Clase: "UILabel", Rect: [4]float32{10, 10, 40, 40}, Padre: winObj, Nivel: 1},
		},
	}
	s2 := &Superficie2D{Pixeles: make([]byte, 200*200*4), Ancho: 200, Alto: 200}
	PintarJerarquiaEnEscala(s2.Pixeles, 200, 200, j, 2)
	if got := s2.Pixel(24, 24); got != ColorVista2D("UILabel", hijoObj) {
		t.Fatalf("hijo a escala2 (24,24) = %v", got)
	}
	if got := s2.Pixel(10, 10); got != ColorVista2D("UIWindow", winObj) {
		t.Fatalf("ventana a escala2 (10,10) = %v", got)
	}
	if got := s2.Pixel(120, 120); got != ColorVista2D("UIWindow", winObj) {
		t.Fatalf("fuera del hijo a escala2 (120,120) = %v", got)
	}
	t.Logf("manual escala2: hijo(24,24)=%s ventana(10,10)=%s", hex102(s2.Pixel(24, 24)), hex102(s2.Pixel(10, 10)))
}
