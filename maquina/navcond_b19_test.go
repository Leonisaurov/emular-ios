package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// TestNavItemPreconfiguradoB19 (defecto 1): un UINavigationItem creado y
// configurado (título + laterales) ANTES de asignarlo a la barra conserva
// todo al pasar por setNavigationItem:: título pintable y botones en sus
// huecos despachables.
func TestNavItemPreconfiguradoB19(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UINavigationBar"
	m.HLE.Clases[0x6001] = "UINavigationItem"
	m.HLE.Clases[0x6002] = "UIButton"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoNav"
	m.HLE.Metodos["DelegadoNav"] = map[string]uint32{"accionIzq:": 0x7000}

	nsDe := func(texto string) uint32 {
		const dir = 0x9000
		for i := 0; i < len(texto); i++ {
			m.Memoria.Escribir8(dir+uint32(i), texto[i])
		}
		m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
		enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
		return m.Registros.R[0]
	}

	// Item externo pre-configurado (sin barra todavía).
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	itemObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, itemObj, "setTitle:", nsDe("X"), 0, 0)
	if got := m.HLE.ItemsNav[itemObj]; got == nil || got.Titulo != "X" {
		t.Fatalf("setTitle: pre-asignación no registró el item: %+v", got)
	}
	enviarMensajeHLE(t, m, 0x6002, "buttonWithType:", 0, 0, 0)
	boton := m.Registros.R[0]
	enviarMensajeHLE(t, m, boton, "setTitle:forState:", nsDe("Izq"), 0, 0)
	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	delegado := m.Registros.R[0]
	const dirAccion = 0x9200
	for i := 0; i < len("accionIzq:"); i++ {
		m.Memoria.Escribir8(dirAccion+uint32(i), "accionIzq:"[i])
	}
	m.Memoria.Escribir8(dirAccion+10, 0)
	enviarMensajeHLE(t, m, boton, "addTarget:action:forControlEvents:", delegado, dirAccion, 0)
	enviarMensajeHLE(t, m, itemObj, "setLeftBarButtonItem:", boton, 0, 0)

	// Barra y asignación tardía del item ya configurado.
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	barObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, barObj, "initWithFrame:", 0, 0, scratch)
	enviarMensajeHLE(t, m, barObj, "setNavigationItem:", itemObj, 0, 0)

	if m.HLE.Vistas[barObj].NavItemObj != itemObj {
		t.Fatalf("la barra no conserva el item pre-configurado")
	}
	if got := m.HLE.Vistas[boton]; got == nil || got.Padre != barObj {
		t.Fatalf("el lateral pre-configurado no quedó colgado de la barra: %+v", got)
	}
	if b := m.HLE.Botones[boton]; b.X != 0 || b.Y != 0 || b.Ancho != anchoSlotNav || b.Alto != 44 {
		t.Fatalf("hueco del lateral pre-configurado = %v,%v %vx%v", b.X, b.Y, b.Ancho, b.Alto)
	}
	if !m.despacharBotonUIKit(30, 22, "test-b19") || m.Registros.R[15] != 0x7000 {
		t.Fatalf("el lateral pre-configurado no despachó: PC=0x%X", m.Registros.R[15])
	}
	s := m.HLE.RenderizarVistas()
	if got := s.Pixel(155, 15); got != ColorTexto2D {
		t.Fatalf("título X pre-configurado en (155,15) = %v, esperado texto", got)
	}
	t.Logf("preconfigurado: X(155,15)=%s", hex102(s.Pixel(155, 15)))
}

// TestNavBarReasignaYLimpiaLateralesB19 (defecto 2): reasignar el lateral
// izquierdo retira el anterior (ni pinta ni despacha; el nuevo sí) y
// asignar nil deja el hueco vacío sin crash.
func TestNavBarReasignaYLimpiaLateralesB19(t *testing.T) {
	m, barObj, itemObj, botIzq, botDer := crearNavB19(t)
	barra := m.HLE.Vistas[barObj]

	// Mover el botón derecho al hueco izquierdo (reasignación).
	enviarMensajeHLE(t, m, itemObj, "setLeftBarButtonItem:", botDer, 0, 0)
	if m.HLE.ItemsNav[itemObj].Izquierda != botDer || m.HLE.ItemsNav[itemObj].Derecha != 0 {
		t.Fatalf("tras mover: item = %+v", m.HLE.ItemsNav[itemObj])
	}
	if !m.HLE.Botones[botIzq].Oculto || !m.HLE.Vistas[botIzq].Oculto || m.HLE.Vistas[botIzq].Padre != 0 {
		t.Fatalf("el anterior no quedó retirado: boton=%+v vista=%+v", m.HLE.Botones[botIzq], m.HLE.Vistas[botIzq])
	}
	if contarEnLista(barra.Subvistas, botIzq) != 0 || contarEnLista(barra.Subvistas, botDer) != 1 {
		t.Fatalf("Subvistas de la barra tras reasignar = %v", barra.Subvistas)
	}
	if !m.despacharBotonUIKit(30, 22, "test-b19") || m.Registros.R[15] != 0x7100 {
		t.Fatalf("el hueco izquierdo no despachó la acción nueva (Der): PC=0x%X", m.Registros.R[15])
	}

	// nil: hueco vacío, anterior retirado, sin crash y sin despacho.
	m2, barObj2, itemObj2, _, botDer2 := crearNavB19(t)
	enviarMensajeHLE(t, m2, itemObj2, "setLeftBarButtonItem:", 0, 0, 0)
	if m2.HLE.ItemsNav[itemObj2].Izquierda != 0 {
		t.Fatalf("nil no limpió el hueco izquierdo: %+v", m2.HLE.ItemsNav[itemObj2])
	}
	izqViejo := uint32(0)
	for obj := range m2.HLE.Botones {
		if obj != botDer2 {
			izqViejo = obj
		}
	}
	if !m2.HLE.Botones[izqViejo].Oculto || m2.HLE.Vistas[izqViejo].Padre != 0 {
		t.Fatalf("el lateral retirado con nil sigue vivo: boton=%+v vista=%+v", m2.HLE.Botones[izqViejo], m2.HLE.Vistas[izqViejo])
	}
	if m2.despacharBotonUIKit(30, 22, "test-b19") {
		t.Fatal("el hueco vacío despachó algo")
	}
	s := m2.HLE.RenderizarVistas()
	if got := s.Pixel(30, 22); got != ColorVista2D("UINavigationBar", barObj2) {
		t.Fatalf("hueco nil en (30,22) = %v, esperado fondo de barra %v", got, ColorVista2D("UINavigationBar", barObj2))
	}
	t.Logf("reasigna/nil: hueco-vacio(30,22)=%s", hex102(s.Pixel(30, 22)))
}

// TestNavBarItemUnicoYSinTituloLateralB19 (condición C3): doble llamada
// a navigationItem devuelve el MISMO objeto; un lateral sin título pinta
// sólo su fondo, sin texto inventado.
func TestNavBarItemUnicoYSinTituloLateralB19(t *testing.T) {
	m2, barObj, _, _, _ := crearNavB19(t)
	enviarMensajeHLE(t, m2, barObj, "navigationItem", 0, 0, 0)
	primero := m2.Registros.R[0]
	enviarMensajeHLE(t, m2, barObj, "navigationItem", 0, 0, 0)
	if m2.Registros.R[0] != primero || primero == 0 {
		t.Fatalf("navigationItem no es único/perezoso: %x vs %x", primero, m2.Registros.R[0])
	}

	const winObj, barPlanaObj, botObj = 0x4014, 0x4200, 0x4100
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 200, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 200, 100}, Nivel: 0, Subvistas: []uint32{barPlanaObj}},
			{Objeto: barPlanaObj, Clase: "UINavigationBar", Rect: [4]float32{20, 10, 200, 44}, Padre: winObj, Nivel: 1, TituloItem: "Ajustes", Subvistas: []uint32{botObj}},
			{Objeto: botObj, Clase: "UIButton", Rect: [4]float32{20, 10, 60, 44}, Padre: barPlanaObj, Nivel: 2, EsBoton: true},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 200*100*4), Ancho: 200, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 200, 100, j)
	// Hueco lateral sin título: centro del botón = su fondo, sin glifos.
	if got := s.Pixel(50, 32); got != ColorVista2D("UIButton", botObj) {
		t.Fatalf("lateral sin título (50,32) = %v, esperado fondo %v", got, ColorVista2D("UIButton", botObj))
	}
	if got := s.Pixel(81, 25); got != ColorTexto2D {
		t.Fatalf("título de la barra (81,25) = %v, esperado texto", got)
	}
	t.Logf("sin-titulo: lateral(50,32)=%s titulo(81,25)=%s", hex102(s.Pixel(50, 32)), hex102(s.Pixel(81, 25)))
}
