package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearDatePickerB76 monta por dispatch real un UIDatePicker
// (20,20,280,100) hijo de la ventana; sin frame si conFrame=false
// (rect a cero declarado). Defectos DECLARADOS tras alloc/init:
// modo 0 (Date), duración 0. Fuera de alcance: ruedas y cualquier
// NSDate/fecha real.
func crearDatePickerB76(t *testing.T, conFrame bool) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIDatePicker"
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	obj := m.Registros.R[0]
	if conFrame {
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(280))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(100))
		enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
		m.HLE.Vistas[obj].Padre = winObj
		m.HLE.Vistas[winObj].Subvistas = []uint32{obj}
	}
	return m, obj
}

func modoB76(t *testing.T, m *Maquina, obj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "datePickerMode", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

func duracionB76(t *testing.T, m *Maquina, obj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "countDownDuration", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

// TestDatePickerDefectoRoundTripB76: defectos declarados (modo 0,
// duración 0) y round-trip discriminante de ambas propiedades en
// dos objetos (valores distintos por propiedad y por objeto, sin
// confusión ni contagio).
func TestDatePickerDefectoRoundTripB76(t *testing.T) {
	m, objA := crearDatePickerB76(t, true)
	if got := modoB76(t, m, objA); got != 0 {
		t.Fatalf("datePickerMode por defecto=%d, esperado 0 (Date) declarado", got)
	}
	if got := duracionB76(t, m, objA); got != 0 {
		t.Fatalf("countDownDuration por defecto=%d, esperado 0 declarado", got)
	}

	enviarMensajeHLE(t, m, objA, "setDatePickerMode:", 3, 0, 0) // CountDownTimer
	enviarMensajeHLE(t, m, objA, "setCountDownDuration:", 3600, 0, 0)
	if got := modoB76(t, m, objA); got != 3 {
		t.Fatalf("modo objA=%d, esperado 3", got)
	}
	if got := duracionB76(t, m, objA); got != 3600 {
		t.Fatalf("duración objA=%d, esperado 3600", got)
	}

	// Segundo objeto con valores distintos: sin contagio.
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	objB := m.Registros.R[0]
	enviarMensajeHLE(t, m, objB, "setDatePickerMode:", 1, 0, 0)
	enviarMensajeHLE(t, m, objB, "setCountDownDuration:", 45, 0, 0)
	if got := modoB76(t, m, objB); got != 1 {
		t.Fatalf("modo objB=%d, esperado 1", got)
	}
	if got := duracionB76(t, m, objB); got != 45 {
		t.Fatalf("duración objB=%d, esperado 45", got)
	}
	if got := modoB76(t, m, objA); got != 3 {
		t.Fatalf("modo objA contaminado=%d, esperado 3", got)
	}
	if got := duracionB76(t, m, objA); got != 3600 {
		t.Fatalf("duración objA contaminada=%d, esperado 3600", got)
	}
	vistaA := m.HLE.Vistas[objA]
	if vistaA.DatePickerModo != 3 || vistaA.DatePickerDuracion != 3600 {
		t.Fatalf("modelo objA modo=%d duración=%d, esperado 3/3600", vistaA.DatePickerModo, vistaA.DatePickerDuracion)
	}
	t.Logf("datepicker-defecto-roundtrip: defecto 0/0 y valores discriminantes por propiedad y objeto")
}

// TestDatePickerClampIndependenciaB76: clamp de duración negativa
// a 0 (−5 y pivote exacto 0), modo fuera de rango (99) guardado tal
// cual declarado, e independencia cruzada modo↔duración.
func TestDatePickerClampIndependenciaB76(t *testing.T) {
	m, obj := crearDatePickerB76(t, true)
	enviarMensajeHLE(t, m, obj, "setDatePickerMode:", 3, 0, 0)
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 3600, 0, 0)

	// Clamp: −5 ⇒ 0 leído; el modo no cambia.
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 0xFFFFFFFB, 0, 0) // -5 en r2
	if got := duracionB76(t, m, obj); got != 0 {
		t.Fatalf("duración tras −5=%d, esperado 0 clampeada", got)
	}
	if got := modoB76(t, m, obj); got != 3 {
		t.Fatalf("modo tras clamp de duración=%d, esperado 3 intacto", got)
	}
	// Pivote exacto 0 ⇒ 0.
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 120, 0, 0)
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 0, 0, 0)
	if got := duracionB76(t, m, obj); got != 0 {
		t.Fatalf("duración tras pivote 0=%d, esperado 0", got)
	}

	// Modo fuera de rango: se guarda tal cual (declarado, sin
	// validación de enum); la duración no cambia.
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 90, 0, 0)
	enviarMensajeHLE(t, m, obj, "setDatePickerMode:", 99, 0, 0)
	if got := modoB76(t, m, obj); got != 99 {
		t.Fatalf("modo fuera de rango=%d, esperado 99 guardado tal cual", got)
	}
	if got := duracionB76(t, m, obj); got != 90 {
		t.Fatalf("duración tras fijar modo 99=%d, esperado 90 intacta", got)
	}
	// Y fijar la duración no altera el modo.
	enviarMensajeHLE(t, m, obj, "setCountDownDuration:", 7, 0, 0)
	if got := modoB76(t, m, obj); got != 99 {
		t.Fatalf("modo tras fijar duración=%d, esperado 99 intacto", got)
	}
	t.Logf("datepicker-clamp: -5->0, pivote 0->0, modo 99 tal cual e independencia cruzada")
}

// TestDatePickerPintadoSinFrameB76: pintado por el camino compartido
// de vistas (fondo genérico de la clase en el rect, volcado en
// (25,25)) sin rama especial; sin frame, rect cero declarado y
// propiedades operativas por dispatch.
func TestDatePickerPintadoSinFrameB76(t *testing.T) {
	m, obj := crearDatePickerB76(t, true)
	s := m.HLE.RenderizarVistas()
	want := ColorVista2D("UIDatePicker", obj)
	if got := s.Pixel(25, 25); got != want {
		t.Fatalf("pintado compartido (25,25)=%v, esperado ColorVista2D(UIDatePicker)=%v", got, want)
	}

	m2, obj2 := crearDatePickerB76(t, false)
	enviarMensajeHLE(t, m2, obj2, "setDatePickerMode:", 3, 0, 0)
	enviarMensajeHLE(t, m2, obj2, "setCountDownDuration:", 60, 0, 0)
	if got := modoB76(t, m2, obj2); got != 3 {
		t.Fatalf("sin frame: modo=%d, esperado 3 operativo", got)
	}
	if got := duracionB76(t, m2, obj2); got != 60 {
		t.Fatalf("sin frame: duración=%d, esperado 60 operativa", got)
	}
	if vista := m2.HLE.Vistas[obj2]; vista.Rect != [4]float32{0, 0, 0, 0} {
		t.Fatalf("rect sin frame=%v, esperado cero declarado", vista.Rect)
	}
	_ = m2.HLE.RenderizarVistas() // no debe romper
	t.Logf("datepicker-pintado: fondo compartido en el rect; sin frame rect cero con propiedades operativas")
}
