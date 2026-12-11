package maquina

import "testing"

// TestFuente2DCoberturaB8: formato de la tabla propia y cobertura de las
// cadenas de los fixtures (dígitos y signos incluidos).
func TestFuente2DCoberturaB8(t *testing.T) {
	for r, glifo := range glifos5x7 {
		if len(glifo) != 7 {
			t.Fatalf("glifo %q: %d filas, esperado 7", r, len(glifo))
		}
		for _, fila := range glifo {
			if len(fila) != 5 {
				t.Fatalf("glifo %q fila %q: ancho %d, esperado 5", r, fila, len(fila))
			}
			for _, c := range fila {
				if c != '#' && c != '.' {
					t.Fatalf("glifo %q con carácter inválido %q", r, c)
				}
			}
		}
	}
	for _, texto := range []string{
		"Hola Uikit", "Pulsado", "Pulsa", "Incrementar",
		"0123456789", "-+", " ",
	} {
		for _, r := range texto {
			if _, ok := Glifo2D(r); !ok {
				t.Fatalf("sin glifo para %q (de %q)", r, texto)
			}
		}
	}
	// Sin tabla: no existe (el pintor lo trata como espacio en blanco).
	if _, ok := Glifo2D('Ω'); ok {
		t.Fatal("Ω no debería existir en la tabla propia")
	}
}

// TestPintarTextoHelloB8: la zona de texto NO es uniforme: hay píxeles de
// glifo (blanco) sobre el fondo, en las posiciones de la alineación
// documentada (etiqueta a la izquierda escala 2, botón centrado escala 2).
func TestPintarTextoHelloB8(t *testing.T) {
	m := cargarHelloConPerfil(t, nil)
	s := m.HLE.RenderizarVistas()
	j := m.HLE.InstantaneaVistas()
	lab := buscarPlana(t, j, "UILabel")
	bot := buscarPlana(t, j, "UIButton")

	// 'H' inicial de "Hola Uikit": inicio (24,33), celda 2x2 de tinta.
	for _, p := range [][2]int{{24, 33}, {25, 33}, {24, 34}, {25, 34}} {
		if got := s.Pixel(p[0], p[1]); got != ColorTexto2D {
			t.Fatalf("glifo H en %v = %v, esperado texto %v", p, got, ColorTexto2D)
		}
	}
	// 'P' de "Pulsa" centrado: inicio (131,115).
	if got := s.Pixel(131, 115); got != ColorTexto2D {
		t.Fatalf("glifo P = %v, esperado texto %v", got, ColorTexto2D)
	}
	// No uniforme dentro de ambos rects: tinta y fondo conviven.
	contar := func(rect [4]float32) (tinta, fondo int) {
		for y := int(rect[1]); y < int(rect[1]+rect[3]); y++ {
			for x := int(rect[0]); x < int(rect[0]+rect[2]); x++ {
				if s.Pixel(x, y) == ColorTexto2D {
					tinta++
				} else {
					fondo++
				}
			}
		}
		return
	}
	tintaLab, fondoLab := contar(lab.Rect)
	if tintaLab == 0 || fondoLab == 0 {
		t.Fatalf("etiqueta no uniforme: tinta=%d fondo=%d", tintaLab, fondoLab)
	}
	tintaBot, fondoBot := contar(bot.Rect)
	if tintaBot == 0 || fondoBot == 0 {
		t.Fatalf("botón no uniforme: tinta=%d fondo=%d", tintaBot, fondoBot)
	}
	t.Logf("texto Hello: etiqueta tinta=%d fondo=%d, boton tinta=%d fondo=%d", tintaLab, fondoLab, tintaBot, fondoBot)
}

// TestPintarTextoContadorB8: dígito de la etiqueta (escala 2) y título a
// escala 1 porque "Incrementar" no cabe a escala 2 en 100 px.
func TestPintarTextoContadorB8(t *testing.T) {
	m := cargarContador(t, sandboxTemporal(t), "com.nucleo.contador")
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })
	s := m.HLE.RenderizarVistas()

	// '0' en (24,33) con su píxel superior (26,33) a escala 2.
	if got := s.Pixel(26, 33); got != ColorTexto2D {
		t.Fatalf("glifo 0 = %v, esperado texto %v", got, ColorTexto2D)
	}
	// 'I' de "Incrementar" a escala 1: inicio centrado (127,118), px (128,118).
	if got := s.Pixel(128, 118); got != ColorTexto2D {
		t.Fatalf("glifo I = %v, esperado texto %v", got, ColorTexto2D)
	}
	t.Logf("texto Contador: cero(26,33)=%s i(128,118)=%s", hex102(s.Pixel(26, 33)), hex102(s.Pixel(128, 118)))
}

// pintarEtiquetaB8 pinta una ventana con una sola etiqueta de texto dado.
func pintarEtiquetaB8(rectLab [4]float32, texto string) *Superficie2D {
	const winObj, labObj = 0x4014, 0x4100
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 100, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 100, 100}, Nivel: 0, Subvistas: []uint32{labObj}},
			{Objeto: labObj, Clase: "UILabel", Rect: rectLab, Padre: winObj, Nivel: 1, Texto: texto},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 100*100*4), Ancho: 100, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 100, 100, j)
	return s
}

// TestFuente2DCobertura95B10: los 95 imprimibles ASCII (32..126) tienen
// entrada, asertado por rango (sin lista a mano de 95 casos) y recuento.
func TestFuente2DCobertura95B10(t *testing.T) {
	// 95 imprimibles + '•' deliberada para secure (B12) = 96 entradas.
	if len(glifos5x7) != 96 {
		t.Fatalf("la tabla tiene %d entradas, esperado 96 (95 imprimibles + •)", len(glifos5x7))
	}
	for r := rune(32); r <= 126; r++ {
		if _, ok := Glifo2D(r); !ok {
			t.Fatalf("sin glifo para el imprimible %q (%d)", r, r)
		}
	}
	// Fuera del rango imprimible no hay entradas (avanzan en blanco).
	for _, r := range []rune{'\t', '\n', 'Ω', 'ñ'} {
		if _, ok := Glifo2D(r); ok {
			t.Fatalf("%q no debería tener glifo (fuera de 32..126)", r)
		}
	}
}

// TestPintarTextoMixtoB10: cadena mixta representativa con tinta en
// posiciones de glifo de varios caracteres distintos y avance correcto.
func TestPintarTextoMixtoB10(t *testing.T) {
	const winObj, labObj = 0x4014, 0x4100
	colorFondo := ColorVista2D("UILabel", labObj)
	rect := [4]float32{10, 10, 300, 20} // escala 2: inicio (14,13), avance 12
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 320, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 100}, Nivel: 0, Subvistas: []uint32{labObj}},
			{Objeto: labObj, Clase: "UILabel", Rect: rect, Padre: winObj, Nivel: 1, Texto: "Hola, Mundo! 123"},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 320*100*4), Ancho: 320, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 320, 100, j)

	casos := []struct {
		nombre string
		x, y   int
	}{
		{"H", 14, 13},
		{"o", 28, 17},
		{",", 66, 21},
		{"M", 86, 13},
		{"!", 150, 13},
		{"1", 174, 13},
		{"3", 196, 13},
	}
	for _, tc := range casos {
		if got := s.Pixel(tc.x, tc.y); got != ColorTexto2D {
			t.Fatalf("glifo %s en (%d,%d) = %v, esperado texto %v", tc.nombre, tc.x, tc.y, got, ColorTexto2D)
		}
	}
	if got := s.Pixel(24, 13); got != colorFondo {
		t.Fatalf("hueco de avance en (24,13) = %v, esperado fondo %v", got, colorFondo)
	}
	t.Logf("mixto: H(14,13)=%s coma(66,21)=%s M(86,13)=%s !(150,13)=%s 1(174,13)=%s 3(196,13)=%s",
		hex102(s.Pixel(14, 13)), hex102(s.Pixel(66, 21)), hex102(s.Pixel(86, 13)),
		hex102(s.Pixel(150, 13)), hex102(s.Pixel(174, 13)), hex102(s.Pixel(196, 13)))
}

// TestPintarCaracterSinTablaB8 (condición 1): "ΩH" — Ω (fuera de la tabla
// 5x7) no pinta ningún píxel y la 'H' aparece desplazada una celda de
// avance respecto a pintar "H" a secas.
func TestPintarCaracterSinTablaB8(t *testing.T) {
	const labObj = 0x4100
	colorFondo := ColorVista2D("UILabel", labObj)
	rect := [4]float32{10, 10, 100, 20} // escala 2: inicio (14,13), avance 12

	sConOmega := pintarEtiquetaB8(rect, "ΩH")
	// La celda de Ω (x 14..25) queda en fondo: ni un píxel de tinta.
	for y := 13; y < 27; y++ {
		for x := 14; x < 26; x++ {
			if got := sConOmega.Pixel(x, y); got == ColorTexto2D {
				t.Fatalf("Ω pintó tinta en (%d,%d)", x, y)
			}
		}
	}
	// La 'H' aparece una celda más a la derecha que a secas.
	if got := sConOmega.Pixel(14, 13); got != colorFondo {
		t.Fatalf("donde iría la H sin Ω hay %v, esperado fondo %v", got, colorFondo)
	}
	for _, p := range [][2]int{{26, 13}, {27, 13}, {26, 14}} {
		if got := sConOmega.Pixel(p[0], p[1]); got != ColorTexto2D {
			t.Fatalf("H desplazada en %v = %v, esperado texto %v", p, got, ColorTexto2D)
		}
	}
	sSoloH := pintarEtiquetaB8(rect, "H")
	if got := sSoloH.Pixel(14, 13); got != ColorTexto2D {
		t.Fatalf("H a secas en (14,13) = %v, esperado texto %v", got, ColorTexto2D)
	}
}

// TestPintarBordePaddingEscalaB8 (condición 2): UILabel cuyo rect mide
// EXACTAMENTE el ancho del texto a escala 2: el padding cuenta en el
// «cabe», así que se baja a escala 1 y el texto se lee entero (sin
// amputar la cola).
func TestPintarBordePaddingEscalaB8(t *testing.T) {
	const labObj = 0x4100
	colorFondo := ColorVista2D("UILabel", labObj)
	// "Hola" a escala 2 ocupa 4*12-2 = 46 px; rect de ancho 46 exactos.
	rect := [4]float32{10, 10, 46, 20}
	s := pintarEtiquetaB8(rect, "Hola")

	// Escala 1: inicio (12,16) — la 'H' (columna 0, fila 0) tinta en x=12.
	if got := s.Pixel(12, 16); got != ColorTexto2D {
		t.Fatalf("H a escala 1 en (12,16) = %v, esperado texto %v (¿escala 2 recortando la cola?)", got, ColorTexto2D)
	}
	if got := s.Pixel(13, 16); got != colorFondo {
		t.Fatalf("hueco de la H a escala 1 en (13,16) = %v, esperado fondo %v", got, colorFondo)
	}
	// La última letra ('a', base en x=30) se lee entera dentro del rect:
	// fila 2 de 'a' (".###.") en y=18, columnas 1 y 3 con tinta.
	for _, x := range []int{31, 33} {
		if got := s.Pixel(x, 18); got != ColorTexto2D {
			t.Fatalf("cola de 'a' en (%d,18) = %v, esperado texto %v (texto amputado)", x, got, ColorTexto2D)
		}
	}
	// Y nada de tinta fuera del rect.
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if s.Pixel(x, y) == ColorTexto2D &&
				(float32(x) < rect[0] || float32(x) >= rect[0]+rect[2] || float32(y) < rect[1] || float32(y) >= rect[1]+rect[3]) {
				t.Fatalf("tinta fuera del rect en (%d,%d)", x, y)
			}
		}
	}
	t.Logf("borde-padding: H(12,16)=%s a(31,18)=%s", hex102(s.Pixel(12, 16)), hex102(s.Pixel(31, 18)))
}

// TestPintarTextoRecorteB8: con texto más ancho que el rect, ningún
// píxel de glifo sale del rect (recorte por el borde derecho).
func TestPintarTextoRecorteB8(t *testing.T) {
	const winObj, labObj = 0x4014, 0x4100
	rectLab := [4]float32{10, 10, 20, 14}
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 100, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 100, 100}, Nivel: 0, Subvistas: []uint32{labObj}},
			{Objeto: labObj, Clase: "UILabel", Rect: rectLab, Padre: winObj, Nivel: 1, Texto: "HolaHolaHola"},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 100*100*4), Ancho: 100, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 100, 100, j)

	dentro := 0
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if s.Pixel(x, y) != ColorTexto2D {
				continue
			}
			if float32(x) < rectLab[0] || float32(x) >= rectLab[0]+rectLab[2] ||
				float32(y) < rectLab[1] || float32(y) >= rectLab[1]+rectLab[3] {
				t.Fatalf("glifo fuera del rect en (%d,%d)", x, y)
			}
			dentro++
		}
	}
	if dentro == 0 {
		t.Fatal("sin glifos dentro del rect (recorte total indebido)")
	}
	// Primer glifo presente: 'H' a escala 1 en (12,13).
	if got := s.Pixel(12, 13); got != ColorTexto2D {
		t.Fatalf("H recortada = %v, esperado texto %v", got, ColorTexto2D)
	}
	t.Logf("recorte: %d px de glifo, todos dentro de %v", dentro, rectLab)
}
