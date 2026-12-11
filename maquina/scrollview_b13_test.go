package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// TestScrollViewDispatchB13: despacho real vía _objc_msgSend sobre una
// instancia del modelo: alloc/initWithFrame:, contentSize y su getter,
// setContentOffset: con clamp por eje en ambos bordes, y
// setScrollEnabled:/isScrollEnabled (el offset programático SÍ aplica
// con scroll deshabilitado, como en UIKit: el flag sólo bloquea el
// scroll de usuario).
func TestScrollViewDispatchB13(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.Clases[0x6000] = "UIScrollView"

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	scroll := m.Registros.R[0]
	if scroll == 0 || m.HLE.Instancias[scroll] != "UIScrollView" {
		t.Fatalf("alloc UIScrollView = 0x%X clase=%q", scroll, m.HLE.Instancias[scroll])
	}
	// initWithFrame:{0,0,100,40} (tamaño en la pila, como CGRect).
	const scratch = 0x9000
	m.Memoria.Escribir32(scratch, math.Float32bits(100))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(40))
	enviarMensajeHLE(t, m, scroll, "initWithFrame:", 0, 0, scratch)
	vista := m.HLE.Vistas[scroll]
	if vista == nil || vista.Rect != [4]float32{0, 0, 100, 40} {
		t.Fatalf("initWithFrame: rect = %+v", vista)
	}
	// Defecto UIKit: scrollEnabled = YES.
	enviarMensajeHLE(t, m, scroll, "isScrollEnabled", 0, 0, 0)
	if m.Registros.R[0] != 1 {
		t.Fatalf("isScrollEnabled inicial = %d, esperado 1", m.Registros.R[0])
	}

	enviarMensajeHLE(t, m, scroll, "setContentSize:", math.Float32bits(300), math.Float32bits(200), 0)
	if vista.ContentAncho != 300 || vista.ContentAlto != 200 {
		t.Fatalf("setContentSize: guardó %v x %v", vista.ContentAncho, vista.ContentAlto)
	}
	leerPar := func(selector string) (float32, float32) {
		t.Helper()
		const dest = 0x9100
		m.Registros.R[0] = dest
		m.Registros.R[1] = scroll
		m.Registros.R[2] = m.direccionCadena(selector)
		if err := m.Llamar("_objc_msgSend"); err != nil {
			t.Fatalf("msgSend sret %s: %v", selector, err)
		}
		return math.Float32frombits(m.Memoria.Leer32(dest)),
			math.Float32frombits(m.Memoria.Leer32(dest + 4))
	}
	if w, h := leerPar("contentSize"); w != 300 || h != 200 {
		t.Fatalf("contentSize getter = %v x %v", w, h)
	}

	// Clamp superior: (50, 9999) -> (50, max(0,200-40)=160).
	enviarMensajeHLE(t, m, scroll, "setContentOffset:", math.Float32bits(50), math.Float32bits(9999), 0)
	if x, y := leerPar("contentOffset"); x != 50 || y != 160 {
		t.Fatalf("offset clamp alto = %v,%v, esperado 50,160", x, y)
	}
	// Clamp inferior: (-5,-5) -> (0,0).
	enviarMensajeHLE(t, m, scroll, "setContentOffset:", math.Float32bits(-5), math.Float32bits(-5), 0)
	if x, y := leerPar("contentOffset"); x != 0 || y != 0 {
		t.Fatalf("offset clamp bajo = %v,%v, esperado 0,0", x, y)
	}

	// Con scrollEnabled=false el offset programático SÍ se aplica.
	enviarMensajeHLE(t, m, scroll, "setScrollEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, scroll, "isScrollEnabled", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("isScrollEnabled tras desactivar = %d, esperado 0", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, scroll, "setContentOffset:", math.Float32bits(10), math.Float32bits(20), 0)
	if x, y := leerPar("contentOffset"); x != 10 || y != 20 {
		t.Fatalf("offset programático con scroll deshabilitado = %v,%v, esperado 10,20", x, y)
	}

	plana := buscarPlana(t, m.HLE.InstantaneaVistas(), "UIScrollView")
	if plana.ContentAncho != 300 || plana.ContentAlto != 200 || plana.ContentOffsetY != 20 || plana.ScrollHabilitado {
		t.Fatalf("contrato scroll = %+v", plana)
	}
}

// TestPintarScrollDesplazaYRecortaB13: los hijos del scroll se pintan
// desplazados por -contentOffset y recortados al viewport por píxel.
func TestPintarScrollDesplazaYRecortaB13(t *testing.T) {
	const winObj, scrollObj, labObj, lab2Obj = 0x4014, 0x4300, 0x4100, 0x4200
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 200, 200},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 200, 200}, Nivel: 0, Subvistas: []uint32{scrollObj}},
			{Objeto: scrollObj, Clase: "UIScrollView", Rect: [4]float32{20, 20, 100, 100}, Padre: winObj, Nivel: 1,
				ContentAncho: 300, ContentAlto: 200, ContentOffsetX: 30, ContentOffsetY: 10, ScrollHabilitado: true,
				Subvistas: []uint32{labObj, lab2Obj}},
			{Objeto: labObj, Clase: "UILabel", Rect: [4]float32{50, 50, 80, 20}, Padre: scrollObj, Nivel: 2, Texto: "Hola"},
			{Objeto: lab2Obj, Clase: "UILabel", Rect: [4]float32{50, 115, 80, 20}, Padre: scrollObj, Nivel: 2, Texto: "Hola"},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 200*200*4), Ancho: 200, Alto: 200}
	PintarJerarquiaEn(s.Pixeles, 200, 200, j)

	colorLabel := ColorVista2D("UILabel", labObj)
	colorScroll := ColorVista2D("UIScrollView", scrollObj)
	// Etiqueta 1 efectiva: (20,40)-(100,60); su 'H' en (24,43) con offset.
	if got := s.Pixel(24, 43); got != ColorTexto2D {
		t.Fatalf("H desplazada (24,43) = %v, esperado texto", got)
	}
	// Sin offset la H estaría en (54,53); ahí ahora hay fondo de etiqueta
	// ('l' fila 0 tiene hueco en esa columna) — desplazamiento exacto.
	if got := s.Pixel(54, 43); got != colorLabel {
		t.Fatalf("(54,43) = %v, esperado fondo de etiqueta %v (H desplazada)", got, colorLabel)
	}
	// Fondo del scroll donde el hijo ya no está (arriba a la izquierda).
	if got := s.Pixel(110, 30); got != colorScroll {
		t.Fatalf("fondo scroll (110,30) = %v, esperado %v", got, colorScroll)
	}
	// Etiqueta 2 efectiva: (20,105)-(100,125), recortada al viewport
	// (20..120): su 'H' sí asoma en (24,108).
	if got := s.Pixel(24, 108); got != ColorTexto2D {
		t.Fatalf("H de la 2a etiqueta (24,108) = %v, esperado texto", got)
	}
	// Ningún píxel de tinta fuera del viewport del scroll.
	for y := 0; y < 200; y++ {
		for x := 0; x < 200; x++ {
			if s.Pixel(x, y) == ColorTexto2D &&
				(x < 20 || x >= 120 || y < 20 || y >= 120) {
				t.Fatalf("tinta fuera del viewport en (%d,%d)", x, y)
			}
		}
	}
	t.Logf("scroll: H(24,43)=%s fondo(54,43)=%s H2(24,108)=%s scroll(110,30)=%s",
		hex102(s.Pixel(24, 43)), hex102(s.Pixel(54, 43)), hex102(s.Pixel(24, 108)), hex102(s.Pixel(110, 30)))
}
