package maquina

import "testing"

// pintarEtiquetaLineasB11 pinta una sola etiqueta con NumeroLineas dado
// en un buffer propio de anchoBuf x altoBuf.
func pintarEtiquetaLineasB11(anchoBuf, altoBuf int, rect [4]float32, texto string, numeroLineas int) *Superficie2D {
	const winObj, labObj = 0x4014, 0x4100
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, float32(anchoBuf), float32(altoBuf)},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, float32(anchoBuf), float32(altoBuf)}, Nivel: 0, Subvistas: []uint32{labObj}},
			{Objeto: labObj, Clase: "UILabel", Rect: rect, Padre: winObj, Nivel: 1, Texto: texto, NumeroLineas: numeroLineas},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, anchoBuf*altoBuf*4), Ancho: anchoBuf, Alto: altoBuf}
	PintarJerarquiaEn(s.Pixeles, anchoBuf, altoBuf, j)
	return s
}

const labObjB11 = 0x4100

func fondoEtiquetaB11() [4]uint8 { return ColorVista2D("UILabel", labObjB11) }

// TestPintarWrapB11: "Hola Mundo" en un rect de 100x40 con 2 líneas:
// la segunda palabra baja a la segunda línea (geometría fijada por la
// escala 2, el padding y el interlineado declarados).
func TestPintarWrapB11(t *testing.T) {
	// escala 2 (la palabra mas ancha cabe con padding), inicio (14,15),
	// alto de linea 16 pt (7*2 + interlineado 1*2), segunda linea en y=31.
	s := pintarEtiquetaLineasB11(200, 100, [4]float32{10, 10, 100, 40}, "Hola Mundo", 2)
	if got := s.Pixel(14, 15); got != ColorTexto2D {
		t.Fatalf("H linea1 (14,15) = %v, esperado texto", got)
	}
	if got := s.Pixel(14, 31); got != ColorTexto2D {
		t.Fatalf("M linea2 (14,31) = %v, esperado texto (wrap)", got)
	}
	if got := s.Pixel(26, 35); got != ColorTexto2D {
		t.Fatalf("u de Mundo en linea2 (26,35) = %v, esperado texto", got)
	}
	if got := s.Pixel(64, 35); got != ColorTexto2D {
		t.Fatalf("o de Mundo en linea2 (64,35) = %v, esperado texto", got)
	}
	// El hueco de interlineado entre lineas (y=29..30) es fondo.
	if got := s.Pixel(14, 29); got != fondoEtiquetaB11() {
		t.Fatalf("interlineado (14,29) = %v, esperado fondo %v", got, fondoEtiquetaB11())
	}
	// Y en la linea 1, tras "Hola" (que acaba en x=60) no hay tinta.
	if got := s.Pixel(65, 15); got == ColorTexto2D {
		t.Fatalf("Mundo quedo en la linea 1 (65,15)")
	}
	t.Logf("wrap: H(14,15)=%s M(14,31)=%s u(26,35)=%s o(64,35)=%s hueco(14,29)=%s",
		hex102(s.Pixel(14, 15)), hex102(s.Pixel(14, 31)), hex102(s.Pixel(26, 35)), hex102(s.Pixel(64, 35)), hex102(s.Pixel(14, 29)))
}

// TestPintarSaltoExplicitoB11: los '\n' parten líneas siempre, también
// con línea vacía intermedia (ilimitado).
func TestPintarSaltoExplicitoB11(t *testing.T) {
	s := pintarEtiquetaLineasB11(200, 100, [4]float32{10, 10, 100, 40}, "Hola\nMundo", -1)
	if got := s.Pixel(14, 31); got != ColorTexto2D {
		t.Fatalf("M tras \\n (14,31) = %v, esperado texto", got)
	}
	s2 := pintarEtiquetaLineasB11(200, 100, [4]float32{10, 10, 100, 60}, "Hola\n\nMundo", -1)
	// Bloque de 3 lineas: inicioY=17, tercera linea en y=49.
	if got := s2.Pixel(14, 49); got != ColorTexto2D {
		t.Fatalf("M tras doble \\n (14,49) = %v, esperado texto", got)
	}
	if got := s2.Pixel(14, 33); got == ColorTexto2D {
		t.Fatalf("la linea vacia intermedia pinto tinta en (14,33)")
	}
	t.Logf("salto-explicito: M(14,31)=%s M3(14,49)=%s", hex102(s.Pixel(14, 31)), hex102(s2.Pixel(14, 49)))
}

// TestPintarPalabraLargaRecorteB11: palabra más ancha que la línea va
// sola y se recorta por la derecha sin desbordar el rect.
func TestPintarPalabraLargaRecorteB11(t *testing.T) {
	rect := [4]float32{10, 10, 30, 20}
	s := pintarEtiquetaLineasB11(100, 100, rect, "Supercalifragilistico", 2)
	// Escala 1 (la palabra no cabe a escala 2): 'S' en (12,16), fila 0 col 1.
	if got := s.Pixel(13, 16); got != ColorTexto2D {
		t.Fatalf("S de palabra larga = %v, esperado texto", got)
	}
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if s.Pixel(x, y) == ColorTexto2D &&
				(float32(x) < rect[0] || float32(x) >= rect[0]+rect[2] || float32(y) < rect[1] || float32(y) >= rect[1]+rect[3]) {
				t.Fatalf("tinta fuera del rect en (%d,%d)", x, y)
			}
		}
	}
	t.Logf("palabra-larga: S(13,16)=%s", hex102(s.Pixel(13, 16)))
}

// TestPintarAlturaInsuficienteB11: con el bloque más alto que el rect,
// la segunda línea se recorta por abajo (sin píxeles fuera del rect).
func TestPintarAlturaInsuficienteB11(t *testing.T) {
	rect := [4]float32{10, 10, 40, 10}
	s := pintarEtiquetaLineasB11(100, 100, rect, "Hola Mundo", 3)
	// Escala 1, inicioY clampado a 10; linea2 en y=18: la 'M' asoma.
	if got := s.Pixel(12, 18); got != ColorTexto2D {
		t.Fatalf("M linea2 parcial (12,18) = %v, esperado texto", got)
	}
	if got := s.Pixel(12, 10); got != ColorTexto2D {
		t.Fatalf("H linea1 (12,10) = %v, esperado texto", got)
	}
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if s.Pixel(x, y) == ColorTexto2D && float32(y) >= rect[1]+rect[3] {
				t.Fatalf("tinta bajo el rect en (%d,%d)", x, y)
			}
		}
	}
	t.Logf("altura-insuficiente: H(12,10)=%s M(12,18)=%s", hex102(s.Pixel(12, 10)), hex102(s.Pixel(12, 18)))
}

// TestNumberOfLinesDispatchB11: modelo HLE vía mensajes reales sobre la
// etiqueta del Contador (setter/getter, 0 ilimitado) y reflejo en contrato.
func TestNumberOfLinesDispatchB11(t *testing.T) {
	m := cargarContador(t, sandboxTemporal(t), "com.nucleo.contador")
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })
	etiqueta := etiquetaContador(m)

	// Defecto: 1.
	enviarMensajeHLE(t, m, etiqueta.Objeto, "numberOfLines", 0, 0, 0)
	if m.Registros.R[0] != 1 {
		t.Fatalf("numberOfLines por defecto = %d, esperado 1", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, etiqueta.Objeto, "setNumberOfLines:", 3, 0, 0)
	if etiqueta.NumeroLineas != 3 {
		t.Fatalf("tras setNumberOfLines:3, campo = %d", etiqueta.NumeroLineas)
	}
	enviarMensajeHLE(t, m, etiqueta.Objeto, "numberOfLines", 0, 0, 0)
	if m.Registros.R[0] != 3 {
		t.Fatalf("getter tras fijar 3 = %d", m.Registros.R[0])
	}
	// 0 en UIKit = ilimitado: interno -1, getter 0.
	enviarMensajeHLE(t, m, etiqueta.Objeto, "setNumberOfLines:", 0, 0, 0)
	if etiqueta.NumeroLineas != -1 {
		t.Fatalf("setNumberOfLines:0 guardó %d, esperado -1 (ilimitado)", etiqueta.NumeroLineas)
	}
	enviarMensajeHLE(t, m, etiqueta.Objeto, "numberOfLines", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("getter ilimitado = %d, esperado 0", m.Registros.R[0])
	}
	lab := buscarPlana(t, m.HLE.InstantaneaVistas(), "UILabel")
	if lab.NumeroLineas != -1 {
		t.Fatalf("contrato NumeroLineas = %d, esperado -1", lab.NumeroLineas)
	}
}

// TestPintarDobleEspacioB11 (condición del crítico B11): "Hola  Mundo"
// con doble espacio se pinta distinto según el modo. En 1 línea el
// segmento va tal cual: el segundo espacio ocupa su celda y la 'M' de
// Mundo empieza una celda más tarde (x=86). En multilínea ilimitado el
// wrap por palabras (strings.Fields) colapsa el doble espacio a uno:
// la 'M' empieza en x=74. Píxeles que lo distinguen: (74,13) y (86,13).
func TestPintarDobleEspacioB11(t *testing.T) {
	const labObj = 0x4100
	colorFondo := ColorVista2D("UILabel", labObj)
	rect := [4]float32{10, 10, 300, 20} // escala 2 en ambos modos: inicio (14,13), avance 12

	sUna := pintarEtiquetaLineasB11(200, 100, rect, "Hola  Mundo", 1)
	// 1 línea: segundo espacio en x=74..85 (fondo), 'M' en x=86 (tinta).
	if got := sUna.Pixel(74, 13); got != colorFondo {
		t.Fatalf("1 linea: celda del 2o espacio (74,13) = %v, esperado fondo %v", got, colorFondo)
	}
	if got := sUna.Pixel(86, 13); got != ColorTexto2D {
		t.Fatalf("1 linea: M en (86,13) = %v, esperado texto %v", got, ColorTexto2D)
	}

	sMulti := pintarEtiquetaLineasB11(200, 100, rect, "Hola  Mundo", -1)
	// Multilínea: colapsado a un espacio, la 'M' va en x=74 (tinta) y
	// donde estaba en 1 línea (86,13) cae la fila 0 de la 'u' (vacía).
	if got := sMulti.Pixel(74, 13); got != ColorTexto2D {
		t.Fatalf("multilinea: M en (74,13) = %v, esperado texto %v", got, ColorTexto2D)
	}
	if got := sMulti.Pixel(86, 13); got != colorFondo {
		t.Fatalf("multilinea: (86,13) = %v, esperado fondo %v (fila 0 de u)", got, colorFondo)
	}
	t.Logf("doble-espacio: 1linea M(86,13)=%s fondo(74,13)=%s | multi M(74,13)=%s fondo(86,13)=%s",
		hex102(sUna.Pixel(86, 13)), hex102(sUna.Pixel(74, 13)), hex102(sMulti.Pixel(74, 13)), hex102(sMulti.Pixel(86, 13)))
}
