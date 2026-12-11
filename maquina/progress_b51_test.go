package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearProgressB51 monta por dispatch real un UIProgressView
// (20,20,200,20) hijo de la ventana. Sin frame si conFrame=false
// (rect a cero declarado). El float viaja en r2 (bits) y vuelve en
// r0, patrón de floats B30 (scale/setContentSize:).
func crearProgressB51(t *testing.T, conFrame bool) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIProgressView"
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	obj := m.Registros.R[0]
	if conFrame {
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(200))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(20))
		enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
		m.HLE.Vistas[obj].Padre = winObj
		m.HLE.Vistas[winObj].Subvistas = []uint32{obj}
	}
	return m, obj
}

func progresoB51(t *testing.T, m *Maquina, obj uint32) float32 {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "progress", 0, 0, 0)
	return math.Float32frombits(m.Registros.R[0])
}

func fijarProgresoB51(t *testing.T, m *Maquina, obj uint32, valor float32, animated uint32) {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "setProgress:animated:", math.Float32bits(valor), animated, 0)
}

// TestProgressDispatchB51: round-trip setProgress:animated:/progress
// por _objc_msgSend real; animated se ignora declarado (el valor se
// fija ya con animated=1 y con animated=0; el flag ni siquiera
// compite con vecinos: r3 con basura 0xDEADBEEF no altera el valor,
// que sigue a r2). Clamp declarado a [0,1]: -0,5 -> 0, 1,5 -> 1,
// NaN -> 0. Sin target/action ni eventos inventados.
func TestProgressDispatchB51(t *testing.T) {
	m, obj := crearProgressB51(t, true)
	if got := progresoB51(t, m, obj); got != 0 {
		t.Fatalf("progress inicial = %v, esperado 0", got)
	}
	fijarProgresoB51(t, m, obj, 0.25, 1)
	if got := progresoB51(t, m, obj); got != 0.25 {
		t.Fatalf("tras set 0.25 animated=1: progress=%v, esperado 0.25 exacto", got)
	}
	// Discriminante de vecinos: animated en r3 con basura no debe
	// arrastrar el valor (el float bueno viaja solo en r2).
	fijarProgresoB51(t, m, obj, 0.75, 0xDEADBEEF)
	if got := progresoB51(t, m, obj); got != 0.75 {
		t.Fatalf("con r3=0xDEADBEEF: progress=%v, esperado 0.75 (sigue a r2)", got)
	}
	fijarProgresoB51(t, m, obj, 0.5, 0)
	if got := progresoB51(t, m, obj); got != 0.5 {
		t.Fatalf("animated=0: progress=%v, esperado 0.5 inmediato", got)
	}
	fijarProgresoB51(t, m, obj, -0.5, 1)
	if got := progresoB51(t, m, obj); got != 0 {
		t.Fatalf("clamp -0.5: progress=%v, esperado 0", got)
	}
	fijarProgresoB51(t, m, obj, 1.5, 1)
	if got := progresoB51(t, m, obj); got != 1 {
		t.Fatalf("clamp 1.5: progress=%v, esperado 1", got)
	}
	fijarProgresoB51(t, m, obj, math.Float32frombits(0x7FC00000), 1) // NaN
	if got := progresoB51(t, m, obj); got != 0 {
		t.Fatalf("NaN: progress=%v, esperado 0 declarado", got)
	}
	if vista := m.HLE.Vistas[obj]; vista.Progreso != 0 {
		t.Fatalf("vista.Progreso tras NaN = %v, esperado 0", vista.Progreso)
	}
	t.Logf("progress-dispatch: round-trip exacto, animated ignorado (r3 basura no manda), clamp [0,1] y NaN->0")
}

// TestProgressSinFrameB51: alloc sin initWithFrame: el rect queda a
// cero declarado (B28/B31); el progreso se fija/lee igual y pintar
// no rompe (sin hueco, sin relleno visible).
func TestProgressSinFrameB51(t *testing.T) {
	m, obj := crearProgressB51(t, false)
	fijarProgresoB51(t, m, obj, 0.5, 1)
	if got := progresoB51(t, m, obj); got != 0.5 {
		t.Fatalf("sin frame: progress=%v, esperado 0.5", got)
	}
	vista := m.HLE.Vistas[obj]
	if vista == nil {
		t.Fatal("sin frame la vista no existe tras fijar el progreso")
	}
	if vista.Rect != [4]float32{0, 0, 0, 0} {
		t.Fatalf("rect sin frame = %v, esperado cero declarado", vista.Rect)
	}
	_ = m.HLE.RenderizarVistas() // no debe romper
	t.Logf("progress-sinframe: rect cero declarado y progreso 0.5 operativo")
}

// TestProgressPintadoB51: pista (fondo derivado) visible en todo el
// rect y relleno blanco (ColorTexto2D) proporcional entero
// int(progreso×200): al 0% nada, al 25% el borde cae en x=70
// (20+50), al 100% cubre todo el ancho.
func TestProgressPintadoB51(t *testing.T) {
	m, obj := crearProgressB51(t, true)
	pista := ColorVista2D("UIProgressView", obj)
	relleno := ColorTexto2D
	if pista == relleno {
		t.Fatal("precondición: pista y relleno comparten color (volcado indistinguible)")
	}
	pixel := func(x, y int) [4]uint8 {
		return m.HLE.RenderizarVistas().Pixel(x, y)
	}

	fijarProgresoB51(t, m, obj, 0, 0)
	if got := pixel(21, 30); got != pista {
		t.Fatalf("0%%: (21,30)=%v, esperado la pista", got)
	}
	if got := pixel(219, 30); got != pista {
		t.Fatalf("0%%: (219,30)=%v, esperado la pista", got)
	}

	fijarProgresoB51(t, m, obj, 0.25, 1)
	if got := pixel(69, 30); got != relleno {
		t.Fatalf("25%%: (69,30)=%v, esperado relleno (último píxel del 25%% de 200)", got)
	}
	if got := pixel(70, 30); got != pista {
		t.Fatalf("25%%: (70,30)=%v, esperado la pista (borde exacto)", got)
	}
	if got := pixel(219, 30); got != pista {
		t.Fatalf("25%%: (219,30)=%v, esperado la pista", got)
	}

	fijarProgresoB51(t, m, obj, 1, 1)
	if got := pixel(219, 30); got != relleno {
		t.Fatalf("100%%: (219,30)=%v, esperado relleno hasta el final", got)
	}
	if got := pixel(20, 30); got != relleno {
		t.Fatalf("100%%: (20,30)=%v, esperado relleno", got)
	}
	t.Logf("progress-pintado: 0%% pista, 25%% borde en x=70, 100%% relleno completo")
}

// TestProgressScrollAncestroB51: heredado del camino compartido
// (rect efectivo del pintor con desplazamiento del scroll
// ancestro, como en el slider): con offsetY=50 el relleno se pinta
// desplazado, no en la posición original; y con el rect efectivo
// cruzando el borde inferior del viewport (230..250 sobre un
// viewport de 240), el relleno llega hasta la última fila dentro
// (y=239) y no pinta más allá (y=240: fondo de la ventana).
func TestProgressScrollAncestroB51(t *testing.T) {
	m, obj := crearProgressB51(t, false)
	const winObj = 0x8000
	scrollObj := uint32(0x7000)
	m.HLE.Instancias[scrollObj] = "UIScrollView"
	m.HLE.Vistas[scrollObj] = &VistaUI{Objeto: scrollObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 320, 240},
		Padre: winObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1,
		ContentAncho: 320, ContentAlto: 400}
	m.HLE.Vistas[winObj].Subvistas = []uint32{scrollObj}

	// Frame ya en coordenadas de contenido del scroll, por despacho.
	const scratch = 0x9200
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(20))
	enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(20), math.Float32bits(80), scratch)
	m.HLE.Vistas[obj].Padre = scrollObj
	m.HLE.Vistas[scrollObj].Subvistas = []uint32{obj}
	enviarMensajeHLE(t, m, scrollObj, "setContentOffset:", math.Float32bits(0), math.Float32bits(50), 0)
	if got := m.HLE.Vistas[scrollObj].ContentOffsetY; got != 50 {
		t.Fatalf("precondición offsetY=%v, esperado 50", got)
	}
	fijarProgresoB51(t, m, obj, 0.25, 1)

	s := m.HLE.RenderizarVistas()
	// Efectivo: (20,80-50)=(20,30); relleno 25% hasta x=70.
	if got := s.Pixel(69, 35); got != ColorTexto2D {
		t.Fatalf("scroll: (69,35)=%v, esperado relleno en la posición efectiva", got)
	}
	if got := s.Pixel(70, 35); got != ColorVista2D("UIProgressView", obj) {
		t.Fatalf("scroll: (70,35)=%v, esperado la pista en el borde efectivo", got)
	}
	if got := s.Pixel(69, 85); got == ColorTexto2D {
		t.Fatal("scroll: el relleno quedó en la posición original sin desplazar")
	}

	// Cruce del borde del viewport (condición del crítico B51):
	// frame (20,230,200,20) con offset 0 ⇒ efectivo 230..250 cruza
	// el borde inferior del viewport del scroll (0..240).
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(20))
	enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(20), math.Float32bits(230), scratch)
	enviarMensajeHLE(t, m, scrollObj, "setContentOffset:", math.Float32bits(0), math.Float32bits(0), 0)
	s2 := m.HLE.RenderizarVistas()
	if got := s2.Pixel(69, 239); got != ColorTexto2D {
		t.Fatalf("scroll borde: (69,239)=%v, esperado relleno en la última fila del viewport", got)
	}
	if got := s2.Pixel(70, 239); got != ColorVista2D("UIProgressView", obj) {
		t.Fatalf("scroll borde: (70,239)=%v, esperado la pista en la última fila", got)
	}
	if got := s2.Pixel(69, 240); got == ColorTexto2D {
		t.Fatal("scroll borde: el relleno pintó más allá del viewport (y=240)")
	}
	if got := s2.Pixel(69, 240); got != ColorVista2D("UIWindow", winObj) {
		t.Fatalf("scroll borde: (69,240)=%v, esperado el fondo de la ventana fuera del viewport", got)
	}
	t.Logf("progress-scroll: desplazado por offsetY=50 y recortado al cruzar el borde del viewport (239 sí, 240 no)")
}
