package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

const (
	impNavIzqB83 = 0x7300
	impNavDerB83 = 0x7310
)

// crearNavItemsB83 monta por dispatch real una UINavigationBar
// (0,0,320,44) y dos UIBarButtonItem (B68: initWithTitle:action:,
// target = el propio item) con IMPs distintos registrados bajo
// su clase; SIN fijarlos a la barra todavía.
func crearNavItemsB83(t *testing.T) (m *Maquina, barObj, itemIzq, itemDer uint32) {
	t.Helper()
	m = Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UINavigationBar"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6005] = "UIBarButtonItem"
	// Selectores cortos como en B68 (izq:/der:): la superficie
	// initWithTitle:action: intenta NSString y cae a C string.
	m.HLE.Metodos["UIBarButtonItem"] = map[string]uint32{
		"izq:": impNavIzqB83,
		"der:": impNavDerB83,
	}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	nsDe := func(texto string, dir uint32) uint32 {
		for i := 0; i < len(texto); i++ {
			m.Memoria.Escribir8(dir+uint32(i), texto[i])
		}
		m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
		enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
		return m.Registros.R[0]
	}
	crearItem := func(titulo, accion string, dirTit, dirAcc uint32) uint32 {
		enviarMensajeHLE(t, m, 0x6005, "alloc", 0, 0, 0)
		item := m.Registros.R[0]
		var accionVA uint32
		if accion != "" {
			escribirCadenaTapB45(m, dirAcc, accion)
			accionVA = dirAcc
		}
		enviarMensajeHLE(t, m, item, "initWithTitle:action:", nsDe(titulo, dirTit), accionVA, 0)
		return item
	}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	barObj = m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, barObj, "initWithFrame:", 0, 0, scratch)
	m.HLE.Vistas[barObj].Padre = winObj
	m.HLE.Vistas[barObj].Visible = true
	m.HLE.Vistas[winObj].Subvistas = []uint32{barObj}

	itemIzq = crearItem("Izq", "izq:", 0x9000, 0x9200)
	itemDer = crearItem("Der", "der:", 0x9080, 0x9280)
	return m, barObj, itemIzq, itemDer
}

func itemLateralB83(t *testing.T, m *Maquina, barObj uint32, izquierdo bool) uint32 {
	t.Helper()
	sel := "rightBarButtonItem"
	if izquierdo {
		sel = "leftBarButtonItem"
	}
	enviarMensajeHLE(t, m, barObj, sel, 0, 0, 0)
	return m.Registros.R[0]
}

func fijarAmbosB83(t *testing.T, m *Maquina, barObj, izq, der uint32) {
	t.Helper()
	enviarMensajeHLE(t, m, barObj, "setLeftBarButtonItem:", izq, 0, 0)
	enviarMensajeHLE(t, m, barObj, "setRightBarButtonItem:", der, 0, 0)
}

// tapNavB83 hace began+ended en (x,22) sobre una máquina fresca de
// la fixture con ambos items fijados y devuelve el PC final.
func tapNavB83(t *testing.T, x float32) uint32 {
	t.Helper()
	m, barObj, izq, der := crearNavItemsB83(t)
	fijarAmbosB83(t, m, barObj, izq, der)
	enviarPanB27(t, m, "began", x, 22)
	enviarPanB27(t, m, "ended", x, 22)
	return m.Registros.R[15]
}

// TestNavItemsRoundTripB83: setLeft/RightBarButtonItem sobre la
// BARRA con identidad discriminante en ambos lados (0 sin fijar
// declarado) y reasignación sin contagio al otro lado.
func TestNavItemsRoundTripB83(t *testing.T) {
	m, barObj, izq, der := crearNavItemsB83(t)
	if got := itemLateralB83(t, m, barObj, true); got != 0 {
		t.Fatalf("leftBarButtonItem sin fijar=0x%X, esperado 0 declarado", got)
	}
	if got := itemLateralB83(t, m, barObj, false); got != 0 {
		t.Fatalf("rightBarButtonItem sin fijar=0x%X, esperado 0 declarado", got)
	}
	fijarAmbosB83(t, m, barObj, izq, der)
	if got := itemLateralB83(t, m, barObj, true); got != izq {
		t.Fatalf("leftBarButtonItem=0x%X, esperado la identidad del item izquierdo 0x%X", got, izq)
	}
	if got := itemLateralB83(t, m, barObj, false); got != der {
		t.Fatalf("rightBarButtonItem=0x%X, esperado 0x%X (sin confusión de lado)", got, der)
	}
	if got := m.HLE.ItemsBarra[izq].Titulo; got != "Izq" {
		t.Fatalf("título del item izquierdo=%q, esperado Izq (modelo B68, pintado no afirmado)", got)
	}
	// Reasignar la izquierda a otro item no toca la derecha.
	enviarMensajeHLE(t, m, 0x6005, "alloc", 0, 0, 0)
	otro := m.Registros.R[0]
	enviarMensajeHLE(t, m, barObj, "setLeftBarButtonItem:", otro, 0, 0)
	if got := itemLateralB83(t, m, barObj, true); got != otro {
		t.Fatalf("left reasignado=0x%X, esperado el nuevo 0x%X", got, otro)
	}
	if got := itemLateralB83(t, m, barObj, false); got != der {
		t.Fatalf("right contaminado=0x%X, esperado 0x%X intacto", got, der)
	}
	t.Logf("navitems-roundtrip: identidad discriminante en ambos lados, 0 sin fijar")
}

// TestNavItemsTapZonasBordesB83: tap en zona izquierda despacha el
// item izquierdo (su IMP), en la derecha el derecho; bordes
// exactos del slot fijo de 60pt (rel<60 izquierda,
// rel>=ancho-60 derecha) fijados con el píxel de frontera.
func TestNavItemsTapZonasBordesB83(t *testing.T) {
	if pc := tapNavB83(t, 30); pc != impNavIzqB83 {
		t.Fatalf("tap izquierdo (30): PC=0x%X, esperado IMP izquierdo 0x%X", pc, impNavIzqB83)
	}
	if pc := tapNavB83(t, 290); pc != impNavDerB83 {
		t.Fatalf("tap derecho (290): PC=0x%X, esperado IMP derecho 0x%X (distinto)", pc, impNavDerB83)
	}
	casos := []struct {
		x        float32
		esperado uint32
		nota     string
	}{
		{59, impNavIzqB83, "último píxel izquierdo rel=59"},
		{60, 0, "frontera rel=60: centro, sin dispatch"},
		{259, 0, "antes de la derecha rel=259: centro, sin dispatch"},
		{260, impNavDerB83, "primer píxel derecho rel=260 (320-60)"},
	}
	for _, c := range casos {
		pc := tapNavB83(t, c.x)
		if c.esperado == 0 {
			if pc == impNavIzqB83 || pc == impNavDerB83 {
				t.Fatalf("%s (x=%.0f): PC=0x%X despachó un item, esperado ninguno", c.nota, c.x, pc)
			}
			continue
		}
		if pc != c.esperado {
			t.Fatalf("%s (x=%.0f): PC=0x%X, esperado 0x%X", c.nota, c.x, pc, c.esperado)
		}
	}
	t.Logf("navitems-zonas: izquierdo/derecho por slot de 60pt con bordes exactos fijados")
}

// TestNavItemsCentroSinCapturaB83: el centro (zona del título) no
// captura en began ni despacha en ended, y un ended fuera de la
// zona capturada no despacha (misma zona exigida, declarado).
func TestNavItemsCentroSinCapturaB83(t *testing.T) {
	m, barObj, izq, der := crearNavItemsB83(t)
	fijarAmbosB83(t, m, barObj, izq, der)
	enviarPanB27(t, m, "began", 160, 22)
	if m.navItemActivo {
		t.Fatal("began en el centro capturó un item lateral")
	}
	enviarPanB27(t, m, "ended", 160, 22)
	if m.Registros.R[15] == impNavIzqB83 || m.Registros.R[15] == impNavDerB83 {
		t.Fatalf("ended en el centro despachó: PC=0x%X", m.Registros.R[15])
	}

	// Began izquierda + ended en el centro: misma zona exigida.
	m2, barObj2, izq2, der2 := crearNavItemsB83(t)
	fijarAmbosB83(t, m2, barObj2, izq2, der2)
	enviarPanB27(t, m2, "began", 30, 22)
	if !m2.navItemActivo {
		t.Fatal("began izquierdo no capturó el item")
	}
	enviarPanB27(t, m2, "ended", 160, 22)
	if m2.Registros.R[15] == impNavIzqB83 || m2.Registros.R[15] == impNavDerB83 {
		t.Fatalf("ended fuera de zona despachó: PC=0x%X, esperado sin dispatch", m2.Registros.R[15])
	}
	if m2.navItemActivo {
		t.Fatal("la captura no se limpió tras el ended fuera de zona")
	}
	t.Logf("navitems-centro: sin captura en el título y misma zona exigida began/ended")
}

// TestNavItemsSinAccionSinItemsB83: item sin acción en su zona no
// despacha nada (captura tracking sin dispatch, declarado); sin
// items fijados las zonas laterales no capturan ni despachan y el
// tap sigue su camino normal.
func TestNavItemsSinAccionSinItemsB83(t *testing.T) {
	// Sin acción a la izquierda (con derecha válida).
	m, barObj, _, der := crearNavItemsB83(t)
	enviarMensajeHLE(t, m, 0x6005, "alloc", 0, 0, 0)
	sinAccion := m.Registros.R[0]
	enviarMensajeHLE(t, m, sinAccion, "initWithTitle:action:", 0, 0, 0)
	enviarMensajeHLE(t, m, barObj, "setLeftBarButtonItem:", sinAccion, 0, 0)
	enviarMensajeHLE(t, m, barObj, "setRightBarButtonItem:", der, 0, 0)
	enviarPanB27(t, m, "began", 30, 22)
	if !m.navItemActivo {
		t.Fatal("began en zona del item sin acción no capturó tracking")
	}
	enviarPanB27(t, m, "ended", 30, 22)
	if m.Registros.R[15] == impNavIzqB83 || m.Registros.R[15] == impNavDerB83 {
		t.Fatalf("item sin acción despachó: PC=0x%X, esperado nada", m.Registros.R[15])
	}
	if m.navItemActivo {
		t.Fatal("la captura del item sin acción no se limpió")
	}

	// Sin items fijados: ni captura ni dispatch lateral.
	m2, barObj2, _, _ := crearNavItemsB83(t)
	_ = barObj2
	enviarPanB27(t, m2, "began", 30, 22)
	if m2.navItemActivo {
		t.Fatal("sin items fijados, began lateral capturó")
	}
	enviarPanB27(t, m2, "ended", 30, 22)
	if m2.Registros.R[15] == impNavIzqB83 || m2.Registros.R[15] == impNavDerB83 {
		t.Fatalf("sin items despachó: PC=0x%X", m2.Registros.R[15])
	}
	t.Logf("navitems-sinaccion-sinitems: zonas sin dispatch declarado y camino normal intacto")
}

// TestNavItemsCruceOpuestaB83 (condición del crítico B83-1):
// began en una zona y ended en la OPUESTA no despacha ningún item
// (ni el de began ni el de ended), la captura queda limpia y un
// tercer toque se comporta como la línea base (centro sin
// captura; un tap completo posterior en zona sí despacha).
func TestNavItemsCruceOpuestaB83(t *testing.T) {
	// Izquierda -> derecha.
	m, barObj, izq, der := crearNavItemsB83(t)
	fijarAmbosB83(t, m, barObj, izq, der)
	enviarPanB27(t, m, "began", 30, 22)
	if !m.navItemActivo || !m.navItemEsIzq {
		t.Fatalf("began izquierdo: activo=%v izq=%v, esperado captura izquierda", m.navItemActivo, m.navItemEsIzq)
	}
	enviarPanB27(t, m, "ended", 290, 22)
	if m.Registros.R[15] == impNavIzqB83 || m.Registros.R[15] == impNavDerB83 {
		t.Fatalf("cruce izq->der despachó: PC=0x%X, esperado ningún item", m.Registros.R[15])
	}
	if m.navItemActivo || m.navItemBar != 0 || m.navItemObj != 0 {
		t.Fatalf("captura residual tras cruce: activo=%v bar=0x%X item=0x%X, esperado limpia", m.navItemActivo, m.navItemBar, m.navItemObj)
	}
	// Tercer toque en el centro: línea base (sin captura ni dispatch).
	enviarPanB27(t, m, "began", 160, 22)
	if m.navItemActivo {
		t.Fatal("tercer toque en centro capturó tras el cruce (tracking residual)")
	}
	enviarPanB27(t, m, "ended", 160, 22)
	if m.Registros.R[15] == impNavIzqB83 || m.Registros.R[15] == impNavDerB83 {
		t.Fatalf("tercer toque en centro despachó: PC=0x%X", m.Registros.R[15])
	}
	// Y un tap completo en zona vuelve a despachar (sin zombie).
	enviarPanB27(t, m, "began", 30, 22)
	enviarPanB27(t, m, "ended", 30, 22)
	if m.Registros.R[15] != impNavIzqB83 {
		t.Fatalf("tap izquierdo tras el cruce: PC=0x%X, esperado IMP izquierdo (recuperación limpia)", m.Registros.R[15])
	}

	// Derecha -> izquierda (sentido simétrico).
	m2, barObj2, izq2, der2 := crearNavItemsB83(t)
	fijarAmbosB83(t, m2, barObj2, izq2, der2)
	enviarPanB27(t, m2, "began", 290, 22)
	if !m2.navItemActivo || m2.navItemEsIzq {
		t.Fatalf("began derecho: activo=%v izq=%v, esperado captura derecha", m2.navItemActivo, m2.navItemEsIzq)
	}
	enviarPanB27(t, m2, "ended", 30, 22)
	if m2.Registros.R[15] == impNavIzqB83 || m2.Registros.R[15] == impNavDerB83 {
		t.Fatalf("cruce der->izq despachó: PC=0x%X, esperado ningún item", m2.Registros.R[15])
	}
	if m2.navItemActivo || m2.navItemBar != 0 || m2.navItemObj != 0 {
		t.Fatalf("captura residual tras cruce der->izq: activo=%v bar=0x%X item=0x%X", m2.navItemActivo, m2.navItemBar, m2.navItemObj)
	}
	enviarPanB27(t, m2, "began", 290, 22)
	enviarPanB27(t, m2, "ended", 290, 22)
	if m2.Registros.R[15] != impNavDerB83 {
		t.Fatalf("tap derecho tras el cruce: PC=0x%X, esperado IMP derecho (recuperación limpia)", m2.Registros.R[15])
	}
	t.Logf("navitems-cruce-opuesta: izq->der y der->izq sin dispatch, captura limpia y recuperación")
}

// adjuntarScrollNavB83 inserta un UIScrollView (0,0,320,480) con
// ContentOffsetX=40 entre la ventana y la barra, y desplaza el
// rect de la barra en coords de contenido a (60,0,320,44): el
// rect EFECTIVO queda (20,0,320,44) (transformadaScrollHit).
func adjuntarScrollNavB83(t *testing.T, m *Maquina, barObj uint32) {
	t.Helper()
	const scrObj = 0x4300
	ventana := m.HLE.Ventana
	m.HLE.Instancias[scrObj] = "UIScrollView"
	m.HLE.Vistas[scrObj] = &VistaUI{Objeto: scrObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 320, 480}, Padre: ventana, Visible: true,
		NumeroLineas: 1, ScrollHabilitado: true, ContentAncho: 400, ContentAlto: 480, ContentOffsetX: 40, ContentOffsetY: 0, Subvistas: []uint32{barObj}}
	m.HLE.Vistas[ventana].Subvistas = []uint32{scrObj}
	barra := m.HLE.Vistas[barObj]
	barra.Padre = scrObj
	barra.Rect = [4]float32{60, 0, 320, 44}
}

// TestNavItemsScrollDesplazadoB83 (condición del crítico B83-2):
// con la barra bajo un scroll desplazado (offset x=40, rect
// efectivo x=20), el slot deriva del rect EFECTIVO: el tap en la
// zona izquierda efectiva (x=50) despacha el item izquierdo, y
// el tap en la coordenada absoluta que sin scroll sería
// izquierda pero efectiva es centro (x=90) no despacha nada.
func TestNavItemsScrollDesplazadoB83(t *testing.T) {
	tapScroll := func(x float32) (*Maquina, uint32) {
		t.Helper()
		m, barObj, izq, der := crearNavItemsB83(t)
		fijarAmbosB83(t, m, barObj, izq, der)
		adjuntarScrollNavB83(t, m, barObj)
		enviarPanB27(t, m, "began", x, 22)
		activo := m.navItemActivo
		enviarPanB27(t, m, "ended", x, 22)
		_ = activo
		return m, m.Registros.R[15]
	}

	// x=50: efectiva rel=30 (<60, izquierda); absoluta rel=-10 (fuera).
	m, pc := tapScroll(50)
	if pc != impNavIzqB83 {
		t.Fatalf("tap en izquierda efectiva (x=50): PC=0x%X, esperado IMP izquierdo 0x%X", pc, impNavIzqB83)
	}
	if m.navItemActivo {
		t.Fatal("la captura no se limpió tras el tap efectivo")
	}

	// x=90: absoluta rel=30 (sería izquierda sin scroll) pero
	// efectiva rel=70 (centro): sin captura ni dispatch.
	m2, barObj2, izq2, der2 := crearNavItemsB83(t)
	fijarAmbosB83(t, m2, barObj2, izq2, der2)
	adjuntarScrollNavB83(t, m2, barObj2)
	enviarPanB27(t, m2, "began", 90, 22)
	capturo := m2.navItemActivo
	enviarPanB27(t, m2, "ended", 90, 22)
	if capturo {
		t.Fatal("x=90 (centro efectivo) capturó como si la zona fuera absoluta")
	}
	if m2.Registros.R[15] == impNavIzqB83 || m2.Registros.R[15] == impNavDerB83 {
		t.Fatalf("x=90 despachó un item: PC=0x%X, esperado ninguno (centro efectivo)", m2.Registros.R[15])
	}
	t.Logf("navitems-scroll: el slot deriva del rect efectivo (offset x=40), no del absoluto")
}
