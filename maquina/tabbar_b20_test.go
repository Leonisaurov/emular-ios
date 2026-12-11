package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearTabB20 monta por dispatch real una barra (0,0,320,49) con tres
// items (Uno/Dos/Tres, badge "3" en el segundo), delegate registrado y
// seleccionando el primero al hacer setItems:.
func crearTabB20(t *testing.T) (*Maquina, uint32, []uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UITabBar"
	m.HLE.Clases[0x6001] = "UITabBarItem"
	m.HLE.Clases[0x6002] = "NSArray"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoTab"
	m.HLE.Metodos["DelegadoTab"] = map[string]uint32{"tabBar:didSelectItem:": 0x7200}
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}

	nsDe := func(texto string, dir uint32) uint32 {
		for i := 0; i < len(texto); i++ {
			m.Memoria.Escribir8(dir+uint32(i), texto[i])
		}
		m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
		enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
		return m.Registros.R[0]
	}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	barObj := m.Registros.R[0]
	const scratch = 0x9000
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(49))
	enviarMensajeHLE(t, m, barObj, "initWithFrame:", 0, 0, scratch)

	var items []uint32
	for i, titulo := range []string{"Uno", "Dos", "Tres"} {
		enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
		it := m.Registros.R[0]
		const tagDir = 0x9100
		m.Memoria.Escribir32(tagDir, uint32(i))
		enviarMensajeHLE(t, m, it, "initWithTitle:image:tag:", nsDe(titulo, 0x9200), 0, tagDir)
		if got := m.HLE.ItemsTab[it]; got == nil || got.Titulo != titulo || got.Tag != int32(i) {
			t.Fatalf("initWithTitle: item %d = %+v", i, got)
		}
		items = append(items, it)
	}
	enviarMensajeHLE(t, m, items[1], "setBadgeValue:", nsDe("3", 0x9300), 0, 0)

	// NSArray por varargs: r2=item0, r3=item1, pila: item2, nil.
	const dirPila = 0x9400
	m.Memoria.Escribir32(dirPila, items[2])
	m.Memoria.Escribir32(dirPila+4, 0)
	enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", items[0], items[1], dirPila)
	arrObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, barObj, "setItems:", arrObj, 0, 0)

	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	enviarMensajeHLE(t, m, barObj, "setDelegate:", m.Registros.R[0], 0, 0)
	return m, barObj, items
}

func seleccionadoEn(t *testing.T, m *Maquina, item uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, item, "isSelected", 0, 0, 0)
	return m.Registros.R[0] == 1
}

// TestTabBarDispatchB20: setItems/selección exclusiva por setter y por
// toque en dos huecos distintos (delegate tabBar:didSelectItem:).
func TestTabBarDispatchB20(t *testing.T) {
	m, barObj, items := crearTabB20(t)
	// Al fijar los items queda seleccionado el primero (sincronizar).
	enviarMensajeHLE(t, m, barObj, "selectedItem", 0, 0, 0)
	if m.Registros.R[0] != items[0] {
		t.Fatalf("selectedItem inicial = 0x%X, esperado primero 0x%X", m.Registros.R[0], items[0])
	}
	if !seleccionadoEn(t, m, items[0]) || seleccionadoEn(t, m, items[1]) {
		t.Fatal("la selección inicial no es exclusiva en el primero")
	}
	// Setter: exclusiva al tercero.
	enviarMensajeHLE(t, m, barObj, "setSelectedItem:", items[2], 0, 0)
	if seleccionadoEn(t, m, items[0]) || !seleccionadoEn(t, m, items[2]) {
		t.Fatal("setSelectedItem: no dejó selección exclusiva en el tercero")
	}
	if got := m.HLE.ItemsTab[items[1]]; got.Badge != "3" {
		t.Fatalf("badgeValue del segundo = %q, esperado 3", got.Badge)
	}

	// Toque al hueco del primero (centro x=53): selecciona y despacha.
	tocarB15(t, m, 53, 24)
	if m.Registros.R[15] != 0x7200 {
		t.Fatalf("toque al item 1: PC=0x%X, esperado delegate 0x7200", m.Registros.R[15])
	}
	if !seleccionadoEn(t, m, items[0]) || seleccionadoEn(t, m, items[2]) {
		t.Fatal("el toque no dejó selección exclusiva en el primero")
	}
	// Volcado: título del primero y marca de seleccionado en su hueco.
	s := m.HLE.RenderizarVistas()
	t.Logf("tabbar: Uno-U(36,17)=%s sel-hueco(5,5)=%s badge3(198,3)=%s",
		hex102(s.Pixel(36, 17)), hex102(s.Pixel(5, 5)), hex102(s.Pixel(198, 3)))
	if got := s.Pixel(36, 17); got != ColorTexto2D {
		t.Fatalf("título Uno (36,17) = %v, esperado texto", got)
	}
	if got := s.Pixel(5, 5); got != ColorVista2D("UITabBarItem", items[0]) {
		t.Fatalf("hueco seleccionado (5,5) = %v, esperado color derivado del item", got)
	}
	if got := s.Pixel(198, 3); got != ColorTexto2D {
		t.Fatalf("badge 3 del segundo item (198,3) = %v, esperado texto", got)
	}

	// Toque al hueco del tercero en máquina fresca: selecciona ése.
	m2, barObj2, items2 := crearTabB20(t)
	tocarB15(t, m2, 266, 24)
	if m2.Registros.R[15] != 0x7200 || !seleccionadoEn(t, m2, items2[2]) {
		t.Fatalf("toque al item 3: PC=0x%X seleccionado3=%v", m2.Registros.R[15], seleccionadoEn(t, m2, items2[2]))
	}
	s2 := m2.HLE.RenderizarVistas()
	if got := s2.Pixel(270, 6); got != ColorVista2D("UITabBarItem", items2[2]) {
		t.Fatalf("hueco del tercero seleccionado (270,6) = %v", got)
	}
	_ = barObj2
}

// TestTabBarSinItemsB20: barra sin items: fondo de barra, sin texto ni crash.
func TestTabBarSinItemsB20(t *testing.T) {
	const winObj, barObj = 0x4014, 0x4200
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 200, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 200, 100}, Nivel: 0, Subvistas: []uint32{barObj}},
			{Objeto: barObj, Clase: "UITabBar", Rect: [4]float32{20, 10, 200, 49}, Padre: winObj, Nivel: 1},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 200*100*4), Ancho: 200, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 200, 100, j)
	if got := s.Pixel(100, 30); got != ColorVista2D("UITabBar", barObj) {
		t.Fatalf("barra sin items (100,30) = %v, esperado fondo %v", got, ColorVista2D("UITabBar", barObj))
	}
	for y := 10; y < 59; y++ {
		for x := 20; x < 220; x++ {
			if s.Pixel(x, y) == ColorTexto2D {
				t.Fatalf("texto inventado en barra sin items en (%d,%d)", x, y)
			}
		}
	}
}

// barraConNItemsB20 construye por dispatch una barra de 320x49 con un
// NSArray de n items (0, 1 o 2) y se lo asigna con setItems:.
func barraConNItemsB20(t *testing.T, n int) (*Maquina, uint32, uint32, []uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UITabBar"
	m.HLE.Clases[0x6001] = "UITabBarItem"
	m.HLE.Clases[0x6002] = "NSArray"
	m.HLE.Clases[0x6004] = "DelegadoTab"
	m.HLE.Metodos["DelegadoTab"] = map[string]uint32{"tabBar:didSelectItem:": 0x7200}
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	barObj := m.Registros.R[0]
	const scratch = 0x9000
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(49))
	enviarMensajeHLE(t, m, barObj, "initWithFrame:", 0, 0, scratch)

	var items []uint32
	for i := 0; i < n; i++ {
		enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
		items = append(items, m.Registros.R[0])
	}
	const dirPila = 0x9200
	m.Memoria.Escribir32(dirPila, 0) // terminador en pila
	var r2, r3 uint32
	if n > 0 {
		r2 = items[0]
	}
	if n > 1 {
		r3 = items[1]
	}
	enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", r2, r3, dirPila)
	arrObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, barObj, "setItems:", arrObj, 0, 0)
	return m, barObj, arrObj, items
}

// TestArrayWithObjectsLongitudesB20 (condición 1): arrays de 0, 1 y 2
// objetos sin item fantasma 0; la barra de 1 item selecciona en toda
// su anchura, incluido el borde derecho x==320.
func TestArrayWithObjectsLongitudesB20(t *testing.T) {
	for _, n := range []int{0, 1, 2} {
		m, barObj, arrObj, items := barraConNItemsB20(t, n)
		if got := len(m.HLE.Vistas[barObj].TabItems); got != n {
			t.Fatalf("n=%d: TabItems len=%d, esperado %d", n, got, n)
		}
		if _, fantasma := m.HLE.ItemsTab[0]; fantasma {
			t.Fatalf("n=%d: existe ItemsTab[0] fantasma", n)
		}
		enviarMensajeHLE(t, m, barObj, "items", 0, 0, 0)
		if m.Registros.R[0] != arrObj {
			t.Fatalf("n=%d: getter items = 0x%X, esperado array 0x%X", n, m.Registros.R[0], arrObj)
		}
		if n == 1 {
			// Borde derecho exacto (x=320): selecciona el único item.
			enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
			delegado := m.Registros.R[0]
			enviarMensajeHLE(t, m, barObj, "setDelegate:", delegado, 0, 0)
			tocarB15(t, m, 320, 24)
			if m.Registros.R[15] != 0x7200 {
				t.Fatalf("borde derecho 1-item: PC=0x%X, esperado delegate 0x7200", m.Registros.R[15])
			}
			enviarMensajeHLE(t, m, barObj, "selectedItem", 0, 0, 0)
			if m.Registros.R[0] != items[0] {
				t.Fatalf("borde derecho: selectedItem = 0x%X, esperado 0x%X", m.Registros.R[0], items[0])
			}
		}
	}
}

// TestTabBarGettersYSinDelegateB20 (condición 2): badgeValue/items por
// dispatch real, y toque sin delegate registrado (selecciona sin crash
// y sin despacho didSelectItem).
func TestTabBarGettersYSinDelegateB20(t *testing.T) {
	m, barObj, items := crearTabB20(t)
	enviarMensajeHLE(t, m, items[1], "badgeValue", 0, 0, 0)
	if m.Registros.R[0] == 0 || m.Registros.R[0] != m.HLE.ItemsTab[items[1]].BadgePtr {
		t.Fatalf("badgeValue getter = 0x%X, esperado el NSString fijado 0x%X", m.Registros.R[0], m.HLE.ItemsTab[items[1]].BadgePtr)
	}
	enviarMensajeHLE(t, m, barObj, "items", 0, 0, 0)
	if m.Registros.R[0] != m.HLE.Vistas[barObj].TabArrayObj || m.Registros.R[0] == 0 {
		t.Fatalf("items getter = 0x%X, esperado el array 0x%X", m.Registros.R[0], m.HLE.Vistas[barObj].TabArrayObj)
	}

	m.HLE.Vistas[barObj].TabDelegado = 0
	eventosAntes := m.HLE.EventosBucle
	tocarB15(t, m, 240, 24)
	if !m.HLE.ItemsTab[items[2]].Seleccionado {
		t.Fatal("sin delegate el toque no seleccionó el tercer item")
	}
	if m.Registros.R[15] == 0x7200 || m.HLE.EventosBucle != eventosAntes {
		t.Fatalf("sin delegate hubo despacho didSelectItem: PC=0x%X eventos=%d", m.Registros.R[15], m.HLE.EventosBucle)
	}
}
