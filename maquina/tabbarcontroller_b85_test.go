package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearTabCtrlB85 monta por dispatch real un UITabBarController y
// (sin fijar todavía) n VCs y el NSArray[VCs] creado por la app
// con arrayWithObjects:. Devuelve controller, VCs en orden y el
// NSArray. Asociación DECLARADA B85: el controller crea su tab
// bar propia perezosa en el primer setViewControllers: (rect
// (0,436,320,44), un UITabBarItem sintético por VC). Precedencia
// del gesto: hereda el slot B21 (ended tras Boton, antes que
// Switch), sin captura began propia nueva.
func crearTabCtrlB85(t *testing.T, n int) (*Maquina, uint32, []uint32, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UITabBarController"
	m.HLE.Clases[0x6001] = "UIViewController"
	m.HLE.Clases[0x6002] = "NSArray"
	// La vista de toques genérica del arnés (tail de la cadena).
	m.HLE.Vistas[0x8000] = &VistaUI{Objeto: 0x8000, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = 0x8000, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	ctrl := m.Registros.R[0]
	vcs := make([]uint32, n)
	for i := range vcs {
		enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
		vcs[i] = m.Registros.R[0]
	}
	const dirPila = 0x9400
	for i := 2; i < n; i++ {
		m.Memoria.Escribir32(dirPila+uint32((i-2)*4), vcs[i])
	}
	m.Memoria.Escribir32(dirPila+uint32(max(0, n-2)*4), 0)
	var arrObj uint32
	if n >= 2 {
		enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", vcs[0], vcs[1], dirPila)
		arrObj = m.Registros.R[0]
	} else if n == 1 {
		enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", vcs[0], 0, dirPila)
		arrObj = m.Registros.R[0]
	}
	return m, ctrl, vcs, arrObj
}

func indiceSelB85(t *testing.T, m *Maquina, ctrl uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, ctrl, "selectedIndex", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

func vcsArrB85(t *testing.T, m *Maquina, ctrl uint32) uint32 {
	t.Helper()
	enviarMensajeHLE(t, m, ctrl, "viewControllers", 0, 0, 0)
	return m.Registros.R[0]
}

// TestTabCtrlRoundTripB85: setViewControllers:/viewControllers
// con identidad del NSArray y contenido discriminante (dos
// listas distintas en dos controllers no se confunden); sin
// fijar, el getter devuelve 0 declarado.
func TestTabCtrlRoundTripB85(t *testing.T) {
	m, ctrlA, vcsA, arrA := crearTabCtrlB85(t, 3)
	if got := vcsArrB85(t, m, ctrlA); got != 0 {
		t.Fatalf("viewControllers sin fijar=0x%X, esperado 0 declarado", got)
	}
	enviarMensajeHLE(t, m, ctrlA, "setViewControllers:", arrA, 0, 0)
	if got := vcsArrB85(t, m, ctrlA); got != arrA {
		t.Fatalf("viewControllers=0x%X, esperado la identidad del NSArray 0x%X", got, arrA)
	}
	ctrlState := m.HLE.TabCtrls[ctrlA]
	if len(ctrlState.VCs) != 3 {
		t.Fatalf("contenido VCs=%v, esperados 3 en orden", ctrlState.VCs)
	}
	for i, vc := range vcsA {
		if ctrlState.VCs[i] != vc {
			t.Fatalf("VC[%d]=0x%X, esperado 0x%X (contenido en orden)", i, ctrlState.VCs[i], vc)
		}
	}

	// Segundo controller con otra lista (2 VCs): sin confusión.
	_, _, vcsB, _ := crearTabCtrlB85(t, 2)
	_ = vcsB
	// (misma máquina no: se usa la misma enviando sobre m vía su alloc)
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	ctrlB2 := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	vcTmp := m.Registros.R[0]
	const dirPila = 0x9480
	m.Memoria.Escribir32(dirPila+4, 0)
	enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", vcTmp, vcsB[0], dirPila)
	arrB2 := m.Registros.R[0]
	enviarMensajeHLE(t, m, ctrlB2, "setViewControllers:", arrB2, 0, 0)
	if got := vcsArrB85(t, m, ctrlB2); got != arrB2 {
		t.Fatalf("viewControllers B=0x%X, esperado su NSArray 0x%X", got, arrB2)
	}
	if got := vcsArrB85(t, m, ctrlA); got != arrA {
		t.Fatalf("viewControllers A contaminado=0x%X, esperado 0x%X intacto", got, arrA)
	}
	if len(m.HLE.TabCtrls[ctrlB2].VCs) != 2 {
		t.Fatalf("contenido B=%v, esperados 2", m.HLE.TabCtrls[ctrlB2].VCs)
	}
	t.Logf("tabctrl-roundtrip: identidad y contenido discriminantes en dos controllers; 0 sin fijar")
}

// TestTabCtrlClampB85: defecto selectedIndex 0 y clamp a [0,n-1]
// (arriba/abajo se lee el extremo; con 0 VCs se lee 0 sin crash);
// al reducir la lista, el índice se clampea al nuevo último.
func TestTabCtrlClampB85(t *testing.T) {
	m, ctrl, _, arr := crearTabCtrlB85(t, 3)
	if got := indiceSelB85(t, m, ctrl); got != 0 {
		t.Fatalf("selectedIndex sin VCs=%d, esperado 0 declarado (0 VCs)", got)
	}
	enviarMensajeHLE(t, m, ctrl, "setSelectedIndex:", 5, 0, 0)
	if got := indiceSelB85(t, m, ctrl); got != 0 {
		t.Fatalf("setSelectedIndex 5 con 0 VCs=%d, esperado 0 declarado sin crash", got)
	}
	enviarMensajeHLE(t, m, ctrl, "setViewControllers:", arr, 0, 0)
	if got := indiceSelB85(t, m, ctrl); got != 0 {
		t.Fatalf("selectedIndex por defecto con 3 VCs=%d, esperado 0", got)
	}
	enviarMensajeHLE(t, m, ctrl, "setSelectedIndex:", 99, 0, 0)
	if got := indiceSelB85(t, m, ctrl); got != 2 {
		t.Fatalf("clamp arriba: 99 con 3 VCs=%d, esperado 2 (extremo)", got)
	}
	enviarMensajeHLE(t, m, ctrl, "setSelectedIndex:", 0xFFFFFFFB, 0, 0) // -5 en r2
	if got := indiceSelB85(t, m, ctrl); got != 0 {
		t.Fatalf("clamp abajo: -5 con 3 VCs=%d, esperado 0 (extremo)", got)
	}
	enviarMensajeHLE(t, m, ctrl, "setSelectedIndex:", 1, 0, 0)
	if got := indiceSelB85(t, m, ctrl); got != 1 {
		t.Fatalf("setSelectedIndex 1=%d, esperado 1", got)
	}
	// Reducir la lista a 2 VCs clampea al nuevo último (1 sigue válido;
	// primero subir a 2 y luego reducir).
	enviarMensajeHLE(t, m, ctrl, "setSelectedIndex:", 2, 0, 0)
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	vcTmp := m.Registros.R[0]
	const dirPila = 0x9480
	m.Memoria.Escribir32(dirPila+4, 0)
	enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", vcTmp, vcTmp, dirPila)
	arr2 := m.Registros.R[0]
	enviarMensajeHLE(t, m, ctrl, "setViewControllers:", arr2, 0, 0)
	if got := indiceSelB85(t, m, ctrl); got != 1 {
		t.Fatalf("tras reducir a 2 VCs con índice 2=%d, esperado 1 clampeado", got)
	}
	t.Logf("tabctrl-clamp: extremos arriba/abajo, 0 VCs lee 0 y reducción clampea")
}

// tapSegB85 hace began+ended en el centro del segmento i de la
// tab bar propia (rect (0,436,320,44)).
func tapSegB85(t *testing.T, m *Maquina, i int, n int) {
	t.Helper()
	anchoSeg := float32(320) / float32(n)
	x := anchoSeg*float32(i) + anchoSeg/2
	enviarPanB27(t, m, "began", x, 458)
	enviarPanB27(t, m, "ended", x, 458)
}

// TestTabCtrlTapSegmentosB85: el tap por segmento de la tab bar
// ASOCIADA fija selectedIndex=i solo si cambia (re-tap en el ya
// seleccionado: sin cambio observable); un segundo controller
// con su propia barra no se contamina.
func TestTabCtrlTapSegmentosB85(t *testing.T) {
	m, ctrl, _, arr := crearTabCtrlB85(t, 3)
	enviarMensajeHLE(t, m, ctrl, "setViewControllers:", arr, 0, 0)
	barraObj := m.HLE.TabCtrls[ctrl].TabBarObj
	if barraObj == 0 {
		t.Fatal("el controller no creó su tab bar propia al fijar VCs")
	}
	if got := m.HLE.Vistas[barraObj].Rect; got != [4]float32{0, 436, 320, 44} {
		t.Fatalf("rect tab bar propia=%v, esperado (0,436,320,44) declarado", got)
	}

	tapSegB85(t, m, 2, 3)
	if got := indiceSelB85(t, m, ctrl); got != 2 {
		t.Fatalf("tap segmento 2: selectedIndex=%d, esperado 2", got)
	}
	tapSegB85(t, m, 2, 3) // re-tap: sin cambio observable
	if got := indiceSelB85(t, m, ctrl); got != 2 {
		t.Fatalf("re-tap segmento 2: selectedIndex=%d, esperado 2 sin cambio", got)
	}
	tapSegB85(t, m, 0, 3)
	if got := indiceSelB85(t, m, ctrl); got != 0 {
		t.Fatalf("tap segmento 0: selectedIndex=%d, esperado 0", got)
	}

	tapSegB85(t, m, 1, 3)
	if got := indiceSelB85(t, m, ctrl); got != 1 {
		t.Fatalf("tap seg1 en A: índice A=%d, esperado 1", got)
	}
	// Segundo controller independiente (otra barra propia con el
	// mismo rect: solapan exactas y gana la de mayor objeto, orden
	// descendente de candidatos como el resto de controles). Un
	// tap en el segmento 0 muta solo a B; A queda intacto.
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	ctrlB := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	vcB := m.Registros.R[0]
	const dirPila = 0x9480
	m.Memoria.Escribir32(dirPila+4, 0)
	enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", vcB, vcB, dirPila)
	arrB := m.Registros.R[0]
	enviarMensajeHLE(t, m, ctrlB, "setViewControllers:", arrB, 0, 0)
	enviarMensajeHLE(t, m, ctrlB, "setSelectedIndex:", 1, 0, 0)
	tapSegB85(t, m, 0, 3)
	if got := indiceSelB85(t, m, ctrlB); got != 0 {
		t.Fatalf("tap seg0 en barra de B: índice B=%d, esperado 0", got)
	}
	if got := indiceSelB85(t, m, ctrl); got != 1 {
		t.Fatalf("índice A contaminado=%d, esperado 1 intacto (barras propias distintas)", got)
	}
	if m.HLE.TabCtrls[ctrl].TabBarObj == m.HLE.TabCtrls[ctrlB].TabBarObj {
		t.Fatal("ambos controllers comparten tab bar (contagio de asociación)")
	}
	t.Logf("tabctrl-tap: segmento fija índice, re-tap sin cambio y barras independientes")
}

// TestTabCtrlSinVCsSinMutacionYPintadoB85: sin viewControllers
// fijados el tap por segmento no muta ningún selectedIndex
// (declarado); el segmento seleccionado se distingue por píxeles
// en el pintado compartido de la tab bar.
func TestTabCtrlSinVCsSinMutacionYPintadoB85(t *testing.T) {
	// Sin VCs: ni tab bar propia ni mutación al tocar donde iría.
	m, ctrl, _, _ := crearTabCtrlB85(t, 3)
	if m.HLE.TabCtrls[ctrl] != nil && m.HLE.TabCtrls[ctrl].TabBarObj != 0 {
		t.Fatal("sin setViewControllers ya existe tab bar propia (debe ser perezosa)")
	}
	enviarPanB27(t, m, "began", 160, 458)
	enviarPanB27(t, m, "ended", 160, 458)
	if got := indiceSelB85(t, m, ctrl); got != 0 {
		t.Fatalf("sin VCs, tap en segmento: selectedIndex=%d, esperado 0 sin mutación", got)
	}

	// Pintado: con 3 VCs e índice 1, el centro del segmento 1 es el
	// color derivado del item seleccionado y el 0 el fondo de barra.
	m2, ctrl2, _, arr2 := crearTabCtrlB85(t, 3)
	enviarMensajeHLE(t, m2, ctrl2, "setViewControllers:", arr2, 0, 0)
	enviarMensajeHLE(t, m2, ctrl2, "setSelectedIndex:", 1, 0, 0)
	barraObj := m2.HLE.TabCtrls[ctrl2].TabBarObj
	items := m2.HLE.Vistas[barraObj].TabItems
	if len(items) != 3 {
		t.Fatalf("tab bar propia items=%v, esperados 3 sintéticos", items)
	}
	s := m2.HLE.RenderizarVistas()
	if got, want := s.Pixel(160, 458), ColorVista2D("UITabBarItem", items[1]); got != want {
		t.Fatalf("pintado segmento seleccionado (160,458)=%v, esperado color item=%v", got, want)
	}
	if got, want := s.Pixel(50, 458), ColorVista2D("UITabBar", barraObj); got != want {
		t.Fatalf("pintado segmento no seleccionado (50,458)=%v, esperado fondo barra=%v", got, want)
	}
	t.Logf("tabctrl-sinvc-pintado: sin VCs sin mutación y selección distinguible por píxeles")
}

// crearSinVentanaB85 monta un controller SIN ventana visible
// pre-fijada por el arnés (ninguna vista en el mapa): la ventana
// la crea el propio test por dispatch real cuando toca.
func crearSinVentanaB85(t *testing.T) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UITabBarController"
	m.HLE.Clases[0x6001] = "UIViewController"
	m.HLE.Clases[0x6002] = "NSArray"
	m.HLE.Clases[0x6003] = "UIWindow"
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	return m, m.Registros.R[0]
}

func crearVentanaB85(t *testing.T, m *Maquina) uint32 {
	t.Helper()
	enviarMensajeHLE(t, m, 0x6003, "alloc", 0, 0, 0)
	win := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(480))
	enviarMensajeHLE(t, m, win, "initWithFrame:", 0, 0, scratch)
	enviarMensajeHLE(t, m, win, "makeKeyAndVisible", 0, 0, 0)
	if m.HLE.Ventana != win || !m.HLE.VentanaVisible {
		t.Fatalf("makeKeyAndVisible: Ventana=0x%X visible=%v, esperado la ventana creada 0x%X",
			m.HLE.Ventana, m.HLE.VentanaVisible, win)
	}
	return win
}

func arrayVCsB85(t *testing.T, m *Maquina, n int) uint32 {
	t.Helper()
	vcs := make([]uint32, n)
	for i := range vcs {
		enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
		vcs[i] = m.Registros.R[0]
	}
	const dirPila = 0x9500
	for i := 2; i < n; i++ {
		m.Memoria.Escribir32(dirPila+uint32((i-2)*4), vcs[i])
	}
	m.Memoria.Escribir32(dirPila+uint32(max(0, n-2)*4), 0)
	segundo := uint32(0)
	if n >= 2 {
		segundo = vcs[1]
	}
	enviarMensajeHLE(t, m, 0x6002, "arrayWithObjects:", vcs[0], segundo, dirPila)
	return m.Registros.R[0]
}

// TestTabCtrlPadreTrasReconstruirB85 (condición del crítico
// B85): sin ventana pre-fijada por el arnés, en ambos órdenes
// (VCs antes de ventana / ventana antes de VCs) la tab bar
// propia cuelga de la ventana visible ACTUAL tras la
// reconstrucción (Padre por estado; la snapshot por sí sola no
// distingue huérfana de colgada porque el pintor pinta
// huérfanas al final), y el segmento seleccionado se distingue
// por píxeles en su rect (0,436,320,44).
func TestTabCtrlPadreTrasReconstruirB85(t *testing.T) {
	// Orden A: VCs antes de que exista ventana visible.
	m, ctrl := crearSinVentanaB85(t)
	arr3 := arrayVCsB85(t, m, 3)
	enviarMensajeHLE(t, m, ctrl, "setViewControllers:", arr3, 0, 0)
	ctrlState := m.HLE.TabCtrls[ctrl]
	barraObj := ctrlState.TabBarObj
	if barraObj == 0 {
		t.Fatal("sin ventana aún: no se creó la tab bar propia")
	}
	if got := m.HLE.Vistas[barraObj].Padre; got != 0 {
		t.Fatalf("Padre sin ventana=%#x, esperado 0 (sin padre declarado, sin crash)", got)
	}
	win := crearVentanaB85(t, m)
	// Reconstrucción por cambio de lista (2 VCs) ya con ventana.
	arr2 := arrayVCsB85(t, m, 2)
	enviarMensajeHLE(t, m, ctrl, "setViewControllers:", arr2, 0, 0)
	if got := m.HLE.Vistas[barraObj].Padre; got != win {
		t.Fatalf("Padre tras reconstruir con ventana=0x%X, esperado la ventana actual 0x%X", got, win)
	}
	enviarMensajeHLE(t, m, ctrl, "setSelectedIndex:", 1, 0, 0)
	items := m.HLE.Vistas[barraObj].TabItems
	if len(items) != 2 {
		t.Fatalf("items tras reconstruir=%d, esperados 2", len(items))
	}
	s := m.HLE.RenderizarVistas()
	if got, want := s.Pixel(240, 458), ColorVista2D("UITabBarItem", items[1]); got != want {
		t.Fatalf("orden A segmento seleccionado (240,458)=%v, esperado color item=%v", got, want)
	}
	if got, want := s.Pixel(80, 458), ColorVista2D("UITabBar", barraObj); got != want {
		t.Fatalf("orden A segmento no seleccionado (80,458)=%v, esperado fondo barra=%v", got, want)
	}

	// Orden B: ventana visible primero, VCs después.
	m2, ctrl2 := crearSinVentanaB85(t)
	win2 := crearVentanaB85(t, m2)
	arrB := arrayVCsB85(t, m2, 3)
	enviarMensajeHLE(t, m2, ctrl2, "setViewControllers:", arrB, 0, 0)
	barraObj2 := m2.HLE.TabCtrls[ctrl2].TabBarObj
	if barraObj2 == 0 {
		t.Fatal("orden B: no se creó la tab bar propia")
	}
	if got := m2.HLE.Vistas[barraObj2].Padre; got != win2 {
		t.Fatalf("orden B Padre=0x%X, esperado la ventana 0x%X creada antes", got, win2)
	}
	enviarMensajeHLE(t, m2, ctrl2, "setSelectedIndex:", 2, 0, 0)
	items2 := m2.HLE.Vistas[barraObj2].TabItems
	s2 := m2.HLE.RenderizarVistas()
	if got, want := s2.Pixel(266, 458), ColorVista2D("UITabBarItem", items2[2]); got != want {
		t.Fatalf("orden B segmento seleccionado (266,458)=%v, esperado color item=%v", got, want)
	}
	t.Logf("tabctrl-padre: cuelga de la ventana actual en ambos órdenes; selección por píxeles")
}
