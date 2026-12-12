package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearStackB81 monta por dispatch real un UIStackView hijo de la
// ventana; sin frame si conFrame=false (rect a cero declarado).
// Defectos DECLARADOS tras alloc/init: axis 0 (vertical),
// spacing 0. Semántica de layout DECLARADA: reparto por franjas
// recalculado al añadir arranged subviews y en setters
// axis/spacing/frame del stack; resto entero al último; sin
// espacio, tamaños a 0. Fuera de alcance: distribution modes,
// alignment fino, constraints y auto-layout real.
func crearStackB81(t *testing.T, conFrame bool, rect [4]float32) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIStackView"
	m.HLE.Clases[0x6001] = "UIView"
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	obj := m.Registros.R[0]
	if conFrame {
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(rect[2]))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(rect[3]))
		enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(rect[0]), math.Float32bits(rect[1]), scratch)
		m.HLE.Vistas[obj].Padre = winObj
		m.HLE.Vistas[winObj].Subvistas = []uint32{obj}
	}
	return m, obj
}

func crearSubB81(t *testing.T, m *Maquina) uint32 {
	t.Helper()
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	sub := m.Registros.R[0]
	const scratch = 0x9180
	m.Memoria.Escribir32(scratch, math.Float32bits(10))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(10))
	enviarMensajeHLE(t, m, sub, "initWithFrame:", math.Float32bits(1), math.Float32bits(1), scratch)
	return sub
}

func ejeB81(t *testing.T, m *Maquina, obj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "axis", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

func spacingB81(t *testing.T, m *Maquina, obj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "spacing", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

// frameDeB81 lee el frame por el getter `frame` (sret CGRect) vía
// dispatch real _objc_msgSend sobre el objeto dado.
func frameDeB81(t *testing.T, m *Maquina, obj uint32) [4]float32 {
	t.Helper()
	const dest = 0x9200
	m.Registros.R[0] = dest
	m.Registros.R[1] = obj
	m.Registros.R[2] = m.direccionCadena("frame")
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatalf("getter frame sret 0x%X: %v", obj, err)
	}
	var rect [4]float32
	for i := range rect {
		rect[i] = math.Float32frombits(m.Memoria.Leer32(dest + uint32(i*4)))
	}
	return rect
}

func fijarFrameB81(t *testing.T, m *Maquina, obj uint32, rect [4]float32) {
	t.Helper()
	const scratch = 0x91C0
	m.Memoria.Escribir32(scratch, math.Float32bits(rect[2]))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(rect[3]))
	enviarMensajeHLE(t, m, obj, "setFrame:", math.Float32bits(rect[0]), math.Float32bits(rect[1]), scratch)
}

// TestStackDefectoRoundTripB81: defectos declarados (axis 0
// vertical, spacing 0) y round-trip discriminante de ambas
// propiedades en dos objetos, sin contagio.
func TestStackDefectoRoundTripB81(t *testing.T) {
	m, objA := crearStackB81(t, true, [4]float32{0, 0, 300, 320})
	if got := ejeB81(t, m, objA); got != 0 {
		t.Fatalf("axis por defecto=%d, esperado 0 (vertical) declarado", got)
	}
	if got := spacingB81(t, m, objA); got != 0 {
		t.Fatalf("spacing por defecto=%d, esperado 0 declarado", got)
	}
	enviarMensajeHLE(t, m, objA, "setAxis:", 1, 0, 0)
	enviarMensajeHLE(t, m, objA, "setSpacing:", 12, 0, 0)
	if got := ejeB81(t, m, objA); got != 1 {
		t.Fatalf("axis objA=%d, esperado 1", got)
	}
	if got := spacingB81(t, m, objA); got != 12 {
		t.Fatalf("spacing objA=%d, esperado 12", got)
	}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	objB := m.Registros.R[0]
	enviarMensajeHLE(t, m, objB, "setAxis:", 0, 0, 0)
	enviarMensajeHLE(t, m, objB, "setSpacing:", 7, 0, 0)
	if got := ejeB81(t, m, objB); got != 0 {
		t.Fatalf("axis objB=%d, esperado 0", got)
	}
	if got := spacingB81(t, m, objB); got != 7 {
		t.Fatalf("spacing objB=%d, esperado 7", got)
	}
	if got := ejeB81(t, m, objA); got != 1 {
		t.Fatalf("axis objA contaminado=%d, esperado 1", got)
	}
	if got := spacingB81(t, m, objA); got != 12 {
		t.Fatalf("spacing objA contaminado=%d, esperado 12", got)
	}
	t.Logf("stack-defecto-roundtrip: defecto axis 0/spacing 0 y round-trip por objeto sin contagio")
}

// TestStackFramesVerticalesB81: frames exactos en vertical en un
// stack (0,0,300,320) con spacing 10 y 3 subviews, leídos por el
// getter frame; el cambio de spacing y de frame del stack
// recalcula (semántica declarada), con resto entero al último.
func TestStackFramesVerticalesB81(t *testing.T) {
	m, stack := crearStackB81(t, true, [4]float32{0, 0, 300, 320})
	enviarMensajeHLE(t, m, stack, "setSpacing:", 10, 0, 0)
	sub1 := crearSubB81(t, m)
	sub2 := crearSubB81(t, m)
	sub3 := crearSubB81(t, m)
	for _, sub := range []uint32{sub1, sub2, sub3} {
		enviarMensajeHLE(t, m, stack, "addArrangedSubview:", sub, 0, 0)
	}
	esperados := [][4]float32{
		{0, 0, 300, 100}, {0, 110, 300, 100}, {0, 220, 300, 100},
	}
	for i, sub := range []uint32{sub1, sub2, sub3} {
		if got := frameDeB81(t, m, sub); got != esperados[i] {
			t.Fatalf("frame vertical sub%d=%v, esperado %v exacto", i+1, got, esperados[i])
		}
	}
	if got := frameDeB81(t, m, stack); got != [4]float32{0, 0, 300, 320} {
		t.Fatalf("frame del stack=%v, esperado (0,0,300,320) intacto", got)
	}

	// Recalcula al fijar spacing: sin spacing, 320/3 = 106 resto 108.
	enviarMensajeHLE(t, m, stack, "setSpacing:", 0, 0, 0)
	esperados2 := [][4]float32{
		{0, 0, 300, 106}, {0, 106, 300, 106}, {0, 212, 300, 108},
	}
	for i, sub := range []uint32{sub1, sub2, sub3} {
		if got := frameDeB81(t, m, sub); got != esperados2[i] {
			t.Fatalf("tras spacing=0 sub%d=%v, esperado %v (resto al último)", i+1, got, esperados2[i])
		}
	}

	// Recalcula al fijar el frame del stack: alto 100 -> 33/33/34.
	fijarFrameB81(t, m, stack, [4]float32{0, 0, 300, 100})
	esperados3 := [][4]float32{
		{0, 0, 300, 33}, {0, 33, 300, 33}, {0, 66, 300, 34},
	}
	for i, sub := range []uint32{sub1, sub2, sub3} {
		if got := frameDeB81(t, m, sub); got != esperados3[i] {
			t.Fatalf("tras setFrame sub%d=%v, esperado %v", i+1, got, esperados3[i])
		}
	}
	t.Logf("stack-vertical: tres subrects exactos y recálculo en spacing y frame")
}

// TestStackHorizontalOrdenB81: en horizontal el reparto es por
// anchura en orden (resto al último), y volver el eje a vertical
// por setter recalcula en vertical.
func TestStackHorizontalOrdenB81(t *testing.T) {
	m, stack := crearStackB81(t, true, [4]float32{0, 0, 300, 320})
	enviarMensajeHLE(t, m, stack, "setAxis:", 1, 0, 0)
	enviarMensajeHLE(t, m, stack, "setSpacing:", 10, 0, 0)
	sub1 := crearSubB81(t, m)
	sub2 := crearSubB81(t, m)
	sub3 := crearSubB81(t, m)
	for _, sub := range []uint32{sub1, sub2, sub3} {
		enviarMensajeHLE(t, m, stack, "addArrangedSubview:", sub, 0, 0)
	}
	esperados := [][4]float32{
		{0, 0, 93, 320}, {103, 0, 93, 320}, {206, 0, 94, 320},
	}
	for i, sub := range []uint32{sub1, sub2, sub3} {
		if got := frameDeB81(t, m, sub); got != esperados[i] {
			t.Fatalf("frame horizontal sub%d=%v, esperado %v en orden", i+1, got, esperados[i])
		}
	}

	enviarMensajeHLE(t, m, stack, "setAxis:", 0, 0, 0)
	if got := frameDeB81(t, m, sub1); got != [4]float32{0, 0, 300, 100} {
		t.Fatalf("tras axis=0 sub1=%v, esperado vertical (0,0,300,100) recalculado", got)
	}
	t.Logf("stack-horizontal: reparto por anchura en orden y retorno a vertical por setter")
}

// TestStackDuplicadaYSinEspacioB81: segunda adjunción de la misma
// vista al mismo stack IGNORADA (declarada); spacing que no cabe
// clampea los tamaños a 0 (declarado); spacing negativo clampea
// a 0 al fijar.
func TestStackDuplicadaYSinEspacioB81(t *testing.T) {
	m, stack := crearStackB81(t, true, [4]float32{0, 0, 300, 320})
	enviarMensajeHLE(t, m, stack, "setSpacing:", 10, 0, 0)
	sub := crearSubB81(t, m)
	enviarMensajeHLE(t, m, stack, "addArrangedSubview:", sub, 0, 0)
	enviarMensajeHLE(t, m, stack, "addArrangedSubview:", sub, 0, 0) // duplicada: ignorada
	if n := len(m.HLE.Vistas[stack].StackArranged); n != 1 {
		t.Fatalf("arranged tras duplicar=%d, esperado 1 (segunda ignorada)", n)
	}
	if got := frameDeB81(t, m, sub); got != [4]float32{0, 0, 300, 320} {
		t.Fatalf("sub única=%v, esperado el rect completo del stack", got)
	}

	// Spacing sin espacio: (0,0,300,100), spacing 60, n=3
	// (60*2=120 >= 100) -> altos a 0, posiciones avanzan spacing.
	m2, stack2 := crearStackB81(t, true, [4]float32{0, 0, 300, 100})
	enviarMensajeHLE(t, m2, stack2, "setSpacing:", 60, 0, 0)
	subs := []uint32{crearSubB81(t, m2), crearSubB81(t, m2), crearSubB81(t, m2)}
	for _, s := range subs {
		enviarMensajeHLE(t, m2, stack2, "addArrangedSubview:", s, 0, 0)
	}
	for i, s := range subs {
		got := frameDeB81(t, m2, s)
		if got[3] != 0 {
			t.Fatalf("sin espacio sub%d alto=%v, esperado 0 clampeado (frame=%v)", i+1, got[3], got)
		}
	}
	if got := frameDeB81(t, m2, subs[0]); got != [4]float32{0, 0, 300, 0} {
		t.Fatalf("sin espacio sub1=%v, esperado (0,0,300,0)", got)
	}

	// Spacing negativo clampea a 0 al fijar (declarado).
	enviarMensajeHLE(t, m2, stack2, "setSpacing:", 0xFFFFFFFB, 0, 0) // -5 en r2
	if got := spacingB81(t, m2, stack2); got != 0 {
		t.Fatalf("spacing tras −5=%d, esperado 0 clampeado", got)
	}
	t.Logf("stack-duplicada-clamp: duplicada ignorada, sin espacio tamaños a 0 y spacing negativo a 0")
}

// TestStackPintadoSinFrameB81: las subviews se pintan por el
// camino compartido con sus frames nuevos (píxel en la franja
// central = color de esa subview); sin frame del stack, rect
// cero declarado y layout sin crash.
func TestStackPintadoSinFrameB81(t *testing.T) {
	m, stack := crearStackB81(t, true, [4]float32{0, 0, 300, 320})
	enviarMensajeHLE(t, m, stack, "setSpacing:", 10, 0, 0)
	sub1 := crearSubB81(t, m)
	sub2 := crearSubB81(t, m)
	sub3 := crearSubB81(t, m)
	for _, s := range []uint32{sub1, sub2, sub3} {
		enviarMensajeHLE(t, m, stack, "addArrangedSubview:", s, 0, 0)
	}
	s := m.HLE.RenderizarVistas()
	if got, want := s.Pixel(10, 150), ColorVista2D("UIView", sub2); got != want {
		t.Fatalf("pintado franja central (10,150)=%v, esperado color de sub2=%v", got, want)
	}
	if got, want := s.Pixel(10, 50), ColorVista2D("UIView", sub1); got != want {
		t.Fatalf("pintado franja superior (10,50)=%v, esperado color de sub1=%v", got, want)
	}

	// Sin frame: rect cero, propiedades operativas y sin crash.
	m2, stack2 := crearStackB81(t, false, [4]float32{})
	s2 := crearSubB81(t, m2)
	enviarMensajeHLE(t, m2, stack2, "setSpacing:", 5, 0, 0)
	enviarMensajeHLE(t, m2, stack2, "addArrangedSubview:", s2, 0, 0)
	if got := ejeB81(t, m2, stack2); got != 0 {
		t.Fatalf("sin frame axis=%d, esperado 0 operativo", got)
	}
	if got := spacingB81(t, m2, stack2); got != 5 {
		t.Fatalf("sin frame spacing=%d, esperado 5 operativo", got)
	}
	if vista := m2.HLE.Vistas[stack2]; vista.Rect != [4]float32{0, 0, 0, 0} {
		t.Fatalf("rect sin frame=%v, esperado cero declarado", vista.Rect)
	}
	_ = m2.HLE.RenderizarVistas() // no debe romper
	t.Logf("stack-pintado: franjas pintadas con frames nuevos; sin frame rect cero sin crash")
}
