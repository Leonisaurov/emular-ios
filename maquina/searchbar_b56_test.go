package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// IMP del delegate de búsqueda en el escenario B56.
const impBuscadorB56 = 0x7780

// crearBuscadorB56 monta por dispatch real una UISearchBar
// (20,20,280,36) con delegate registrado vía setDelegate:. Sin
// frame el rect queda a cero (declarado, como B28/B31). El IMP real
// del delegate lee el texto vigente vía el getter text (svc #7)
// durante el callback: mov r0,r2 (searchbar) + selector text + svc.
func crearBuscadorB56(t *testing.T, conFrame bool, conImp bool) (*Maquina, uint32, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UISearchBar"
	m.HLE.Clases[0x6003] = "NSString"
	m.HLE.Clases[0x6004] = "DelegadoBusqueda"
	if conImp {
		m.HLE.Metodos["DelegadoBusqueda"] = map[string]uint32{"searchBar:textDidChange:": impBuscadorB56}
	}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	obj := m.Registros.R[0]
	if conFrame {
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(280))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
		enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
		m.HLE.Vistas[obj].Padre = winObj
		m.HLE.Vistas[winObj].Subvistas = []uint32{obj}
	}
	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	enviarMensajeHLE(t, m, obj, "setDelegate:", deleg, 0, 0)

	// IMP real del delegate (0x7780): lee text de la searchbar en r2
	// vía svc #7 y retorna. Tras el svc del getter el PC es imp+0x10.
	const selTextDir = 0x9A00
	escribirCadenaTapB45(m, selTextDir, "text\x00")
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := []uint32{0xE1A00002} // mov r0, r2
	prog = append(prog, movw(1, selTextDir)...)
	prog = append(prog, 0xEF000007, 0xE12FFF1E) // svc #7 text; bx lr
	for i, palabra := range prog {
		m.Memoria.Escribir32(impBuscadorB56+uint32(i*4), palabra)
	}
	return m, obj, deleg
}

// textoGetterB56 lee el texto vigente por el getter text real.
func textoGetterB56(t *testing.T, m *Maquina, obj uint32) string {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "text", 0, 0, 0)
	return m.claveDeObjeto(m.Registros.R[0])
}

// leerDelegadoB56 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter text (IMP+0x10), resuelve el NSString devuelto
// (el texto vigente leído durante el callback) y drena el retorno.
func leerDelegadoB56(t *testing.T, m *Maquina, fase string) string {
	t.Helper()
	if m.Registros.R[15] != impBuscadorB56 {
		t.Fatalf("%s: PC=0x%X, esperado el IMP del delegate 0x%X", fase, m.Registros.R[15], impBuscadorB56)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impBuscadorB56+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impBuscadorB56+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", fase, m.Registros.R[15])
	}
	texto := m.claveDeObjeto(m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return texto
}

// TestBuscadorRoundTripB56: text/setText: con el round-trip verbatim
// de UITextField (B31: el almacenamiento conserva \n y espacios) y
// placeholder por el selector real setPlaceholder: reutilizado del
// modelo B12 (mismo caso genérico, sin rama nueva); sin placeholder
// fijado no hay texto inventado.
func TestBuscadorRoundTripB56(t *testing.T) {
	m, obj, _ := crearBuscadorB56(t, true, true)
	ns := nsTextoB28(t, m, "Hola\nSegunda  con  espacios", 0x9200)
	enviarMensajeHLE(t, m, obj, "setText:", ns, 0, 0)
	if got := m.HLE.Vistas[obj].Texto; got != "Hola\nSegunda  con  espacios" {
		t.Fatalf("almacenamiento=%q, esperado verbatim con \\n y dobles espacios", got)
	}
	if got := textoGetterB56(t, m, obj); got != "Hola\nSegunda  con  espacios" {
		t.Fatalf("getter text=%q, esperado el mismo verbatim", got)
	}
	nsPh := nsTextoB28(t, m, "Buscar", 0x9280)
	enviarMensajeHLE(t, m, obj, "setPlaceholder:", nsPh, 0, 0)
	if got := m.HLE.Vistas[obj].Placeholder; got != "Buscar" {
		t.Fatalf("placeholder=%q, esperado «Buscar»", got)
	}
	enviarMensajeHLE(t, m, obj, "placeholder", 0, 0, 0)
	if got := m.claveDeObjeto(m.Registros.R[0]); got != "Buscar" {
		t.Fatalf("getter placeholder=%q, esperado «Buscar»", got)
	}

	// Sin placeholder fijado: sin texto inventado.
	m2, obj2, _ := crearBuscadorB56(t, true, true)
	if got := m2.HLE.Vistas[obj2].Placeholder; got != "" {
		t.Fatalf("placeholder por defecto=%q, esperado vacío", got)
	}
	enviarMensajeHLE(t, m2, obj2, "placeholder", 0, 0, 0)
	if m2.Registros.R[0] != 0 {
		t.Fatalf("getter placeholder sin fijar = 0x%X, esperado 0", m2.Registros.R[0])
	}
	t.Logf("buscador-roundtrip: verbatim con \\n, placeholder Buscar por setPlaceholder: y vacío por defecto")
}

// TestBuscadorUnaLineaPlaceholderB56: pintado de una línea por el
// camino compartido de UITextField (primera línea si hay \n); con
// texto vacío se pinta el placeholder si está fijado, y con texto
// el placeholder nunca se pinta (positivo y negativo por píxeles).
func TestBuscadorUnaLineaPlaceholderB56(t *testing.T) {
	mA, objA, _ := crearBuscadorB56(t, true, false)
	enviarMensajeHLE(t, mA, objA, "setText:", nsTextoB28(t, mA, "Hola\nSegunda", 0x9200), 0, 0)
	mB, objB, _ := crearBuscadorB56(t, true, false)
	enviarMensajeHLE(t, mB, objB, "setText:", nsTextoB28(t, mB, "Hola", 0x9200), 0, 0)
	if !igualesEnRectB31(mA.HLE.RenderizarVistas(), mB.HLE.RenderizarVistas(), 20, 20, 300, 56) {
		t.Fatal("«Hola\\nSegunda» no pinta como «Hola» (una línea declarada)")
	}

	// Placeholder con texto vacío: pinta (difiere del sin placeholder).
	mC, objC, _ := crearBuscadorB56(t, true, false)
	enviarMensajeHLE(t, mC, objC, "setPlaceholder:", nsTextoB28(t, mC, "Buscar", 0x9200), 0, 0)
	mD, _, _ := crearBuscadorB56(t, true, false)
	if igualesEnRectB31(mC.HLE.RenderizarVistas(), mD.HLE.RenderizarVistas(), 20, 20, 300, 56) {
		t.Fatal("con placeholder fijado y texto vacío el pintado no difiere (no se pintó)")
	}

	// Con texto, el placeholder nunca se pinta (igual que sin fijarlo).
	enviarMensajeHLE(t, mC, objC, "setText:", nsTextoB28(t, mC, "Hola", 0x9280), 0, 0)
	if !igualesEnRectB31(mC.HLE.RenderizarVistas(), mB.HLE.RenderizarVistas(), 20, 20, 300, 56) {
		t.Fatal("con texto presente el placeholder se pintó (debe ignorarse)")
	}
	t.Logf("buscador-una-linea: primera línea; placeholder solo con texto vacío y nunca con texto")
}

// TestBuscadorDelegateSoloEdicionB56: searchBar:textDidChange: se
// despacha SOLO por edición (insertText:/deleteBackward:) con IMP
// vivo, y el texto se lee de lo capturado en el callback (getter
// text durante el IMP); setText: programático nunca dispara.
func TestBuscadorDelegateSoloEdicionB56(t *testing.T) {
	m, obj, deleg := crearBuscadorB56(t, true, true)
	if m.HLE.Vistas[obj].BuscadorDelegado != deleg {
		t.Fatalf("delegate registrado=%d, esperado %d", m.HLE.Vistas[obj].BuscadorDelegado, deleg)
	}
	enviarMensajeHLE(t, m, obj, "setText:", nsTextoB28(t, m, "Hola", 0x9200), 0, 0)
	if m.Registros.R[15] == impBuscadorB56 || m.EventoActivo {
		t.Fatalf("setText: programático disparó el delegate: PC=0x%X evento=%v",
			m.Registros.R[15], m.EventoActivo)
	}

	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if got := leerDelegadoB56(t, m, "insertText:"); got != "Hola!" {
		t.Fatalf("delegate tras insertar: texto en callback=%q, esperado «Hola!»", got)
	}
	if got := m.HLE.Vistas[obj].Texto; got != "Hola!" {
		t.Fatalf("modelo tras insertar=%q, esperado «Hola!»", got)
	}

	enviarMensajeHLE(t, m, obj, "deleteBackward:", 0, 0, 0)
	if got := leerDelegadoB56(t, m, "deleteBackward:"); got != "Hola" {
		t.Fatalf("delegate tras borrar: texto en callback=%q, esperado «Hola»", got)
	}
	if got := textoGetterB56(t, m, obj); got != "Hola" {
		t.Fatalf("modelo tras borrar=%q, esperado «Hola»", got)
	}

	enviarMensajeHLE(t, m, obj, "setText:", nsTextoB28(t, m, "Adios", 0x9300), 0, 0)
	if m.Registros.R[15] == impBuscadorB56 || m.EventoActivo {
		t.Fatalf("segundo setText: disparó el delegate: PC=0x%X evento=%v",
			m.Registros.R[15], m.EventoActivo)
	}
	t.Logf("buscador-delegate: solo-edición dispara (Hola!/Hola leídos en callback); setText: nunca")
}

// TestBuscadorSinImpYSinFrameB56: sin IMP/delegate la edición vale
// igual sin crash; sin frame rect a cero declarado y la edición con
// delegate funciona igual.
func TestBuscadorSinImpYSinFrameB56(t *testing.T) {
	m, obj, _ := crearBuscadorB56(t, true, false)
	enviarMensajeHLE(t, m, obj, "setText:", nsTextoB28(t, m, "Hola", 0x9200), 0, 0)
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if got := m.HLE.Vistas[obj].Texto; got != "Hola!" {
		t.Fatalf("sin IMP: modelo=%q, esperado «Hola!»", got)
	}
	if m.Registros.R[15] == impBuscadorB56 || m.EventoActivo {
		t.Fatalf("sin IMP se despachó a un IMP inexistente: PC=0x%X evento=%v",
			m.Registros.R[15], m.EventoActivo)
	}

	m2, obj2, _ := crearBuscadorB56(t, false, true)
	enviarMensajeHLE(t, m2, obj2, "setText:", nsTextoB28(t, m2, "Hola", 0x9200), 0, 0)
	if vista := m2.HLE.Vistas[obj2]; vista.Rect != [4]float32{0, 0, 0, 0} {
		t.Fatalf("sin frame rect=%v, esperado cero declarado", vista.Rect)
	}
	enviarMensajeHLE(t, m2, obj2, "insertText:", nsTextoB28(t, m2, "!", 0x9280), 0, 0)
	if got := leerDelegadoB56(t, m2, "insert sin frame"); got != "Hola!" {
		t.Fatalf("sin frame: texto en callback=%q, esperado «Hola!»", got)
	}
	t.Logf("buscador-sinimp-sinframe: edición sin crash sin delegate; rect cero sin frame")
}
