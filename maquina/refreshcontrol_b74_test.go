package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearRefreshB74 monta por dispatch real un UIRefreshControl
// (20,20,200,36) hijo de la ventana; sin frame si conFrame=false
// (rect a cero declarado). Superficie mínima DECLARADA: el título
// atribuido llega como NSString en el mismo slot (no hay clase
// NSAttributedString en el catálogo; sin inventar una).
func crearRefreshB74(t *testing.T, conFrame bool) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIRefreshControl"
	m.HLE.Clases[0x6003] = "NSString"
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	obj := m.Registros.R[0]
	if conFrame {
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(200))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
		enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
		m.HLE.Vistas[obj].Padre = winObj
		m.HLE.Vistas[winObj].Subvistas = []uint32{obj}
	}
	return m, obj
}

func refrescandoB74(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isRefreshing", 0, 0, 0)
	return m.Registros.R[0] != 0
}

func tituloPtrB74(t *testing.T, m *Maquina, obj uint32) uint32 {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "attributedTitle", 0, 0, 0)
	return m.Registros.R[0]
}

// TestRefreshTituloRoundTripB74: setAttributedTitle:/attributedTitle
// con identidad discriminante (dos objetos, dos títulos: ni la
// identidad ni el contenido se confunden) y 0 sin fijar declarado.
func TestRefreshTituloRoundTripB74(t *testing.T) {
	m, obj := crearRefreshB74(t, true)
	if got := tituloPtrB74(t, m, obj); got != 0 {
		t.Fatalf("attributedTitle sin fijar=0x%X, esperado 0", got)
	}
	nsA := nsTextoB28(t, m, "Actualizando", 0x9200)
	enviarMensajeHLE(t, m, obj, "setAttributedTitle:", nsA, 0, 0)
	if got := tituloPtrB74(t, m, obj); got != nsA {
		t.Fatalf("getter attributedTitle=0x%X, esperado la identidad fijada 0x%X", got, nsA)
	}
	if got := m.claveDeObjeto(nsA); got != "Actualizando" {
		t.Fatalf("contenido del NSString=%q, esperado «Actualizando»", got)
	}
	if got := m.HLE.Vistas[obj].TituloAtr; got != "Actualizando" {
		t.Fatalf("modelo TituloAtr=%q, esperado «Actualizando»", got)
	}

	// Segundo objeto con título distinto: ni identidad ni contenido se cruzan.
	_, obj2 := crearRefreshB74(t, true)
	_ = obj2
	// (m2 independiente: se crea sobre la misma máquina vía alloc directo.)
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	objB := m.Registros.R[0]
	nsB := nsTextoB28(t, m, "Cargando", 0x9280)
	enviarMensajeHLE(t, m, objB, "setAttributedTitle:", nsB, 0, 0)
	if got := tituloPtrB74(t, m, objB); got != nsB {
		t.Fatalf("segundo objeto: getter=0x%X, esperado su propio 0x%X", got, nsB)
	}
	if got := tituloPtrB74(t, m, obj); got != nsA {
		t.Fatalf("primer objeto contaminado: getter=0x%X, esperado 0x%X", got, nsA)
	}
	t.Logf("refresh-titulo: identidad y contenido discriminantes entre dos objetos; 0 sin fijar")
}

// TestRefreshCicloB74: isRefreshing false por defecto; begin/end en
// cualquier orden sin crash (doble begin, end sin begin, begin sin
// título) y flag por objeto sin contagio.
func TestRefreshCicloB74(t *testing.T) {
	m, obj := crearRefreshB74(t, true)
	if refrescandoB74(t, m, obj) {
		t.Fatal("isRefreshing inicial=true, esperado false por defecto")
	}
	enviarMensajeHLE(t, m, obj, "endRefreshing", 0, 0, 0) // end sin begin
	if refrescandoB74(t, m, obj) {
		t.Fatal("end sin begin dejó refreshing=true")
	}
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0) // sin título fijado
	if !refrescandoB74(t, m, obj) || !m.HLE.Vistas[obj].Refrescando {
		t.Fatal("beginRefreshing sin título no fijó el estado")
	}
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0) // doble begin
	if !refrescandoB74(t, m, obj) {
		t.Fatal("doble begin alteró el estado")
	}
	enviarMensajeHLE(t, m, obj, "endRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, obj) {
		t.Fatal("endRefreshing no volvió a false")
	}
	enviarMensajeHLE(t, m, obj, "endRefreshing", 0, 0, 0) // doble end suelto
	if refrescandoB74(t, m, obj) {
		t.Fatal("doble end alteró el estado")
	}

	// Independencia por objeto.
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	obj2 := m.Registros.R[0]
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0)
	if !refrescandoB74(t, m, obj) || refrescandoB74(t, m, obj2) {
		t.Fatalf("contagio entre objetos: obj=%v obj2=%v, esperado true/false",
			refrescandoB74(t, m, obj), refrescandoB74(t, m, obj2))
	}
	t.Logf("refresh-ciclo: defecto false, begin/end repetibles sin crash y flag por objeto")
}

// TestRefreshPintadoB74: fondo distinguible SOLO refrescando
// (derivado «#on» declarado) y título centrado siempre que esté
// fijado (píxeles blancos de texto contados en la zona centrada).
func TestRefreshPintadoB74(t *testing.T) {
	m, obj := crearRefreshB74(t, true)
	enviarMensajeHLE(t, m, obj, "setAttributedTitle:", nsTextoB28(t, m, "Actualizando", 0x9200), 0, 0)
	pista := ColorVista2D("UIRefreshControl", obj)
	encendido := ColorVista2D("UIRefreshControl#on", obj)
	if pista == encendido {
		t.Fatal("precondición: pista y encendido comparten color (volcado indistinguible)")
	}
	contarTexto := func(s *Superficie2D) int {
		n := 0
		for y := 28; y < 48; y++ {
			for x := 70; x < 170; x++ {
				if s.Pixel(x, y) == ColorTexto2D {
					n++
				}
			}
		}
		return n
	}

	s := m.HLE.RenderizarVistas()
	if got := s.Pixel(25, 25); got != pista {
		t.Fatalf("sin refrescar (25,25)=%v, esperado la pista", got)
	}
	if n := contarTexto(s); n == 0 {
		t.Fatal("sin refrescar no se pintó el título centrado (0 píxeles de texto)")
	}

	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0)
	s2 := m.HLE.RenderizarVistas()
	if got := s2.Pixel(25, 25); got != encendido {
		t.Fatalf("refrescando (25,25)=%v, esperado el derivado «#on» distinguible", got)
	}
	if n := contarTexto(s2); n == 0 {
		t.Fatal("refrescando no se pintó el título centrado (0 píxeles de texto)")
	}

	enviarMensajeHLE(t, m, obj, "endRefreshing", 0, 0, 0)
	s3 := m.HLE.RenderizarVistas()
	if got := s3.Pixel(25, 25); got != pista {
		t.Fatalf("tras endRefreshing (25,25)=%v, esperado la pista de nuevo", got)
	}
	t.Logf("refresh-pintado: fondo #on solo refrescando y título centrado siempre que fijado")
}

// TestRefreshSinFrameB74: sin initWithFrame: rect a cero declarado;
// título y ciclo operativos por dispatch y pintado sin crash.
func TestRefreshSinFrameB74(t *testing.T) {
	m, obj := crearRefreshB74(t, false)
	ns := nsTextoB28(t, m, "Hola", 0x9200)
	enviarMensajeHLE(t, m, obj, "setAttributedTitle:", ns, 0, 0)
	if got := tituloPtrB74(t, m, obj); got != ns {
		t.Fatalf("sin frame: getter attributedTitle=0x%X, esperado la identidad 0x%X", got, ns)
	}
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0)
	if !refrescandoB74(t, m, obj) {
		t.Fatal("sin frame: beginRefreshing no fijó el estado")
	}
	vista := m.HLE.Vistas[obj]
	if vista.Rect != [4]float32{0, 0, 0, 0} {
		t.Fatalf("rect sin frame=%v, esperado cero declarado", vista.Rect)
	}
	_ = m.HLE.RenderizarVistas() // no debe romper
	t.Logf("refresh-sinframe: rect cero declarado con título y ciclo operativos")
}
