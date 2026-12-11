package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearNavB19 monta por dispatch real una barra (0,0,320,44) con item
// titulado "Ajustes" y botones laterales Izq/Der con target/action.
func crearNavB19(t *testing.T) (m *Maquina, barObj, itemObj, botIzq, botDer uint32) {
	t.Helper()
	m = Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UINavigationBar"
	m.HLE.Clases[0x6001] = "UINavigationItem"
	m.HLE.Clases[0x6002] = "UIButton"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoNav"
	m.HLE.Metodos["DelegadoNav"] = map[string]uint32{"accionIzq:": 0x7000, "accionDer:": 0x7100}

	nsDe := func(texto string) uint32 {
		const dir = 0x9000
		for i := 0; i < len(texto); i++ {
			m.Memoria.Escribir8(dir+uint32(i), texto[i])
		}
		m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
		enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
		return m.Registros.R[0]
	}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	barObj = m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, barObj, "initWithFrame:", 0, 0, scratch)

	enviarMensajeHLE(t, m, barObj, "navigationItem", 0, 0, 0)
	itemObj = m.Registros.R[0]
	if itemObj == 0 || m.HLE.Instancias[itemObj] != "UINavigationItem" {
		t.Fatalf("navigationItem = 0x%X clase=%q", itemObj, m.HLE.Instancias[itemObj])
	}
	enviarMensajeHLE(t, m, itemObj, "setTitle:", nsDe("Ajustes"), 0, 0)

	crearBoton := func(titulo, accion string) uint32 {
		enviarMensajeHLE(t, m, 0x6002, "buttonWithType:", 0, 0, 0)
		boton := m.Registros.R[0]
		enviarMensajeHLE(t, m, boton, "setTitle:forState:", nsDe(titulo), 0, 0)
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		delegado := m.Registros.R[0]
		const dirAccion = 0x9200
		for i := 0; i < len(accion); i++ {
			m.Memoria.Escribir8(dirAccion+uint32(i), accion[i])
		}
		m.Memoria.Escribir8(dirAccion+uint32(len(accion)), 0)
		enviarMensajeHLE(t, m, boton, "addTarget:action:forControlEvents:", delegado, dirAccion, 0)
		return boton
	}
	botIzq = crearBoton("Izq", "accionIzq:")
	botDer = crearBoton("Der", "accionDer:")
	enviarMensajeHLE(t, m, itemObj, "setLeftBarButtonItem:", botIzq, 0, 0)
	enviarMensajeHLE(t, m, itemObj, "setRightBarButtonItem:", botDer, 0, 0)
	return m, barObj, itemObj, botIzq, botDer
}

// TestNavBarDispatchB19: título ida/vuelta, huecos laterales asignados
// por la barra y toque a cada lateral despachando su acción (UIControl).
func TestNavBarDispatchB19(t *testing.T) {
	m, barObj, itemObj, botIzq, botDer := crearNavB19(t)

	enviarMensajeHLE(t, m, itemObj, "title", 0, 0, 0)
	if m.HLE.ItemsNav[itemObj].TituloPtr != m.Registros.R[0] {
		t.Fatalf("getter title = 0x%X, esperado el NSString fijado 0x%X", m.Registros.R[0], m.HLE.ItemsNav[itemObj].TituloPtr)
	}
	if m.HLE.ItemsNav[itemObj].Titulo != "Ajustes" {
		t.Fatalf("título del item = %q", m.HLE.ItemsNav[itemObj].Titulo)
	}
	enviarMensajeHLE(t, m, itemObj, "leftBarButtonItem", 0, 0, 0)
	if m.Registros.R[0] != botIzq {
		t.Fatalf("leftBarButtonItem = 0x%X, esperado 0x%X", m.Registros.R[0], botIzq)
	}
	enviarMensajeHLE(t, m, itemObj, "rightBarButtonItem", 0, 0, 0)
	if m.Registros.R[0] != botDer {
		t.Fatalf("rightBarButtonItem = 0x%X, esperado 0x%X", m.Registros.R[0], botDer)
	}
	// Huecos dentro del rect de la barra (0,0,320,44).
	bi, bd := m.HLE.Botones[botIzq], m.HLE.Botones[botDer]
	if bi.X != 0 || bi.Y != 0 || bi.Ancho != anchoSlotNav || bi.Alto != 44 {
		t.Fatalf("hueco izquierdo = %v,%v %vx%v", bi.X, bi.Y, bi.Ancho, bi.Alto)
	}
	if bd.X != 320-anchoSlotNav || bd.Y != 0 || bd.Ancho != anchoSlotNav || bd.Alto != 44 {
		t.Fatalf("hueco derecho = %v,%v %vx%v", bd.X, bd.Y, bd.Ancho, bd.Alto)
	}
	if m.HLE.Vistas[botIzq].Padre != barObj {
		t.Fatalf("el botón izquierdo no cuelga de la barra: Padre=0x%X", m.HLE.Vistas[botIzq].Padre)
	}

	// Toque al centro del hueco izquierdo: despacha su acción.
	if !m.despacharBotonUIKit(30, 22, "test-b19") || m.Registros.R[15] != 0x7000 {
		t.Fatalf("toque izquierdo: PC=0x%X, esperado acción 0x7000", m.Registros.R[15])
	}
	// Máquina fresca para el derecho (el evento anterior sigue activo).
	m2, _, _, _, _ := crearNavB19(t)
	if !m2.despacharBotonUIKit(290, 22, "test-b19") || m2.Registros.R[15] != 0x7100 {
		t.Fatalf("toque derecho: PC=0x%X, esperado acción 0x7100", m2.Registros.R[15])
	}

	// Volcado: título centrado y títulos laterales con la fuente 5x7.
	// (Sobre la máquina ya despachada el estado no cambia al pintar.)
	s := m.HLE.RenderizarVistas()
	t.Logf("nav: titulo-A(121,15)=%s izq-I(15,15)=%s", hex102(s.Pixel(121, 15)), hex102(s.Pixel(15, 15)))
	if got := s.Pixel(121, 15); got != ColorTexto2D {
		t.Fatalf("A del título centrado en (121,15) = %v, esperado texto", got)
	}
	if got := s.Pixel(15, 15); got != ColorTexto2D {
		t.Fatalf("I del lateral izquierdo en (15,15) = %v, esperado texto", got)
	}
	s2 := m2.HLE.RenderizarVistas()
	if got := s2.Pixel(273, 15); got != ColorTexto2D {
		t.Fatalf("D del lateral derecho en (273,15) = %v, esperado texto", got)
	}
	t.Logf("nav: der-D(273,15)=%s", hex102(s2.Pixel(273, 15)))
}

// TestNavBarSinItemB19: barra sin navigationItem pinta su fondo sin
// texto inventado y sin crash.
func TestNavBarSinItemB19(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.Clases[0x6000] = "UINavigationBar"
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	barObj := m.Registros.R[0]
	const scratch = 0x9000
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, barObj, "initWithFrame:", 0, 0, scratch)

	plana := buscarPlana(t, m.HLE.InstantaneaVistas(), "UINavigationBar")
	if plana.TituloItem != "" {
		t.Fatalf("sin item hay título inventado: %q", plana.TituloItem)
	}
	s := m.HLE.RenderizarVistas()
	if got := s.Pixel(160, 22); got != ColorVista2D("UINavigationBar", barObj) {
		t.Fatalf("centro de barra sin item = %v, esperado fondo %v", got, ColorVista2D("UINavigationBar", barObj))
	}
}
