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
	// Píxel del hueco tras reasignar: manda el fondo del botón nuevo
	// (Der); ahí el viejo ("Izq") tenía tinta de su 'z'.
	if s := m.HLE.RenderizarVistas(); s.Pixel(30, 22) != ColorVista2D("UIButton", botDer) {
		t.Fatalf("hueco reasignado (30,22) = %v, esperado fondo del botón nuevo %v",
			s.Pixel(30, 22), ColorVista2D("UIButton", botDer))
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

// TestNavBarSetNavigationItemNilYReemplazoB19 (condición 1): asignar nil
// o un item distinto retira los laterales del item saliente de la barra:
// ni pintan ni despachan; los del item nuevo sí si los tiene.
func TestNavBarSetNavigationItemNilYReemplazoB19(t *testing.T) {
	// Variante nil.
	m, barObj, itemObj, botIzq, botDer := crearNavB19(t)
	enviarMensajeHLE(t, m, barObj, "setNavigationItem:", 0, 0, 0)
	barra := m.HLE.Vistas[barObj]
	if barra.NavItemObj != 0 {
		t.Fatalf("setNavigationItem:nil no limpió NavItemObj: 0x%X", barra.NavItemObj)
	}
	for _, obj := range []uint32{botIzq, botDer} {
		if !m.HLE.Botones[obj].Oculto || !m.HLE.Vistas[obj].Oculto || m.HLE.Vistas[obj].Padre != 0 {
			t.Fatalf("lateral 0x%X del item saliente sigue vivo: boton=%+v vista=%+v", obj, m.HLE.Botones[obj], m.HLE.Vistas[obj])
		}
		if contarEnLista(barra.Subvistas, obj) != 0 {
			t.Fatalf("el lateral 0x%X sigue en Subvistas de la barra: %v", obj, barra.Subvistas)
		}
	}
	if m.despacharBotonUIKit(30, 22, "test-b19") {
		t.Fatal("el lateral del item saliente despachó tras nil")
	}
	if s := m.HLE.RenderizarVistas(); s.Pixel(30, 22) != ColorVista2D("UINavigationBar", barObj) {
		t.Fatalf("hueco tras nil (30,22) = %v, esperado fondo de barra", s.Pixel(30, 22))
	}
	t.Logf("item-nil: hueco-vacio(30,22)=%s", hex102(m.HLE.RenderizarVistas().Pixel(30, 22)))
	_ = itemObj

	// Variante reemplazo por otro item sin laterales: los viejos retiran.
	m2, barObj2, itemObj2, botIzq2, botDer2 := crearNavB19(t)
	enviarMensajeHLE(t, m2, 0x6001, "alloc", 0, 0, 0)
	itemNuevo := m2.Registros.R[0]
	enviarMensajeHLE(t, m2, barObj2, "setNavigationItem:", itemNuevo, 0, 0)
	if m2.HLE.Vistas[barObj2].NavItemObj != itemNuevo {
		t.Fatalf("reemplazo no quedó registrado: 0x%X", m2.HLE.Vistas[barObj2].NavItemObj)
	}
	for _, obj := range []uint32{botIzq2, botDer2} {
		if m2.HLE.Botones[obj].Oculto == false || m2.HLE.Vistas[obj].Padre != 0 {
			t.Fatalf("lateral 0x%X del item reemplazado sigue vivo", obj)
		}
	}
	if m2.despacharBotonUIKit(30, 22, "test-b19") {
		t.Fatal("el lateral del item reemplazado despachó")
	}
	_ = itemObj2
}

// TestNavLateralPreasignadoNilB19 (condición 2): un lateral
// pre-configurado en un item nunca asignado a barra alguna, al pasarle
// nil ANTES de asignar el item, no pinta ni despacha (la retirada no
// depende de que haya barra asociada).
func TestNavLateralPreasignadoNilB19(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UINavigationBar"
	m.HLE.Clases[0x6001] = "UINavigationItem"
	m.HLE.Clases[0x6002] = "UIButton"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoNav"
	m.HLE.Metodos["DelegadoNav"] = map[string]uint32{"accionIzq:": 0x7000}

	// Ventana raíz y botón ya colgado de ella (Padre real distinto de
	// cualquier barra), visible antes de la retirada.
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	enviarMensajeHLE(t, m, 0x6002, "buttonWithType:", 0, 0, 0)
	boton := m.Registros.R[0]
	bb := m.HLE.obtenerVista(boton, "UIButton")
	bb.Rect = [4]float32{20, 20, 60, 44}
	bb.Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{boton}
	m.HLE.Botones[boton].X, m.HLE.Botones[boton].Y = 20, 20
	m.HLE.Botones[boton].Ancho, m.HLE.Botones[boton].Alto = 60, 44
	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	delegado := m.Registros.R[0]
	const dirAccion = 0x9200
	for i := 0; i < len("accionIzq:"); i++ {
		m.Memoria.Escribir8(dirAccion+uint32(i), "accionIzq:"[i])
	}
	m.Memoria.Escribir8(dirAccion+10, 0)
	enviarMensajeHLE(t, m, boton, "addTarget:action:forControlEvents:", delegado, dirAccion, 0)

	// Item nunca asignado a barra: pre-asignar y luego nil.
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	itemObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, itemObj, "setLeftBarButtonItem:", boton, 0, 0)
	enviarMensajeHLE(t, m, itemObj, "setLeftBarButtonItem:", 0, 0, 0)

	if m.HLE.Botones[boton].Oculto == false || !bb.Oculto || bb.Padre != 0 {
		t.Fatalf("retirada sin barra no ocultó/descolgó: boton=%+v vista=%+v", m.HLE.Botones[boton], bb)
	}
	if contarEnLista(m.HLE.Vistas[winObj].Subvistas, boton) != 0 {
		t.Fatalf("el botón sigue en Subvistas de su padre real: %v", m.HLE.Vistas[winObj].Subvistas)
	}
	if m.despacharBotonUIKit(30, 30, "test-b19") {
		t.Fatal("el lateral pre-asignado y anulado despachó")
	}
	s := m.HLE.RenderizarVistas()
	if got := s.Pixel(30, 30); got != ColorVista2D("UIWindow", winObj) {
		t.Fatalf("zona del lateral retirado (30,30) = %v, esperado ventana %v", got, ColorVista2D("UIWindow", winObj))
	}
	t.Logf("preasignado-nil: zona(30,30)=%s", hex102(s.Pixel(30, 30)))
}
