package maquina

import (
	"math"
	"testing"
)

// recrearTrasReiniciarB133 monta en la vida nueva (HLE fresco
// tras Reiniciar) la ventana y una copia de la vista del
// control clonada ANTES del reinicio (mismo id/objeto y
// mismos campos de valor/target del fixture original). Es
// manipulación de fixture declarada —clon literal de la
// VistaUI + mapas HLE mínimos, patrón de los fixtures del
// paquete—: el resto del camino (entrega del ended residual y
// del gesto nuevo) es producción sin tocar.
func recrearTrasReiniciarB133(t *testing.T, m *Maquina, clon VistaUI) {
	t.Helper()
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	if m.HLE.Metodos["VistaPrueba"] == nil {
		m.HLE.Metodos["VistaPrueba"] = map[string]uint32{}
	}
	m.HLE.Metodos["VistaPrueba"]["touchesEnded:withEvent:"] = 0x7100
	m.HLE.Metodos["VistaPrueba"]["touchesMoved:withEvent:"] = 0x7101
	m.HLE.Metodos["VistaPrueba"]["touchesBegan:withEvent:"] = 0x7102
	copia := clon
	m.HLE.Vistas[clon.Objeto] = &copia
	m.HLE.Instancias[clon.Objeto] = clon.Clase
}

// TestReiniciarGestoSliderB133 (caracterización, familia
// INERTE por atribución): sliderActivo sobrevive a Reiniciar
// (medido), pero el ended residual muta igual con o sin
// superviviente porque el ended suelto del slider aplica por
// DISEÑO B30 (sin tracking: a diferencia del segmentado, su
// ended suelto sí muta) — el consumo no es atribuible al flag
// superviviente, así que B133 NO resetea slider en
// reiniciarEstado (declarado en B.md). Se fija el hecho:
// residual ended (180,36) -> valor 80 (posición del ended) y
// el gesto nuevo completo aplica su valor (25 en x=70).
func TestReiniciarGestoSliderB133(t *testing.T) {
	m, obj := crearSliderB30(t, true)
	enviarMensajeHLE(t, m, obj, "setValue:animated:", math.Float32bits(25), 0, 0)
	clon := *m.HLE.Vistas[obj]
	enviarPanB27(t, m, "began", 120, 36)
	if !m.sliderActivo || m.sliderObj != obj {
		t.Fatalf("precondición: sliderActivo=%v obj=0x%X, esperado capturado 0x%X", m.sliderActivo, m.sliderObj, obj)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("slider tras Reiniciar: activo=%v obj=0x%X (reseteado B133-seguimiento por relativo)", m.sliderActivo, m.sliderObj)
	if m.sliderActivo || m.sliderObj != 0 || m.sliderRelativo {
		t.Fatalf("slider superviviente=%v/0x%X relativo=%v, esperado reseteado (B133-seguimiento: relativo demostrado)", m.sliderActivo, m.sliderObj, m.sliderRelativo)
	}
	recrearTrasReiniciarB133(t, m, clon)
	m.HLE.Clases[0x6004] = "DelegadoSlider"
	m.HLE.Metodos["DelegadoSlider"] = map[string]uint32{"valorCambiado:": 0x7400}
	enviarPanB27(t, m, "ended", 180, 36)
	if got := m.HLE.Vistas[obj].SliderValor; got != 80 {
		t.Fatalf("slider valor=%v tras ended residual, esperado 80 medido (ended suelto por diseño B30, no espurio del superviviente)", got)
	}
	cerrarEventoPanB27(m)
	// Gesto nuevo completo aplica su valor una vez.
	enviarPanB27(t, m, "began", 120, 36)
	enviarPanB27(t, m, "ended", 70, 36)
	if got := m.HLE.Vistas[obj].SliderValor; got != 25 {
		t.Fatalf("gesto nuevo tras Reiniciar: slider=%v, esperado 25 (posición del nuevo ended)", got)
	}
	t.Logf("reiniciar-slider: superviviente inerte (ended suelto B30); gesto nuevo aplica")
}

// TestReiniciarGestoStepperB133 (caracterización, familia
// INERTE por atribución, espejo del slider): stepperActivo
// sobrevive a Reiniciar (medido), pero el ended residual
// suma igual con o sin superviviente porque el ended suelto
// del stepper aplica por DISEÑO B32 — el consumo no es
// atribuible al flag, así que B133 NO resetea stepper.
// Hecho fijado: residual (mitad derecha) -> 51; gesto nuevo
// completo -> 52.
func TestReiniciarGestoStepperB133(t *testing.T) {
	m, obj := crearStepperB32(t, true)
	enviarMensajeHLE(t, m, obj, "setValue:animated:", math.Float32bits(50), 0, 0)
	clon := *m.HLE.Vistas[obj]
	enviarPanB27(t, m, "began", 180, 42)
	if !m.stepperActivo || m.stepperObj != obj {
		t.Fatalf("precondición: stepperActivo=%v obj=0x%X, esperado capturado 0x%X", m.stepperActivo, m.stepperObj, obj)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("stepper tras Reiniciar: activo=%v obj=0x%X (superviviente declarado)", m.stepperActivo, m.stepperObj)
	if !m.stepperActivo || m.stepperObj != obj {
		t.Fatalf("stepperActivo superviviente=%v obj=0x%X, esperado true/0x%X medido (sin reset B133: inerte por atribución)", m.stepperActivo, m.stepperObj, obj)
	}
	recrearTrasReiniciarB133(t, m, clon)
	m.HLE.Clases[0x6004] = "DelegadoStepper"
	m.HLE.Metodos["DelegadoStepper"] = map[string]uint32{"valorCambiado:": 0x7400}
	enviarPanB27(t, m, "ended", 180, 42)
	if got := m.HLE.Vistas[obj].SliderValor; got != 51 {
		t.Fatalf("stepper valor=%v tras ended residual, esperado 51 medido (ended suelto por diseño B32)", got)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "began", 180, 42)
	enviarPanB27(t, m, "ended", 180, 42)
	if got := m.HLE.Vistas[obj].SliderValor; got != 52 {
		t.Fatalf("gesto nuevo tras Reiniciar: stepper=%v, esperado 52 (una vez más)", got)
	}
	t.Logf("reiniciar-stepper: superviviente inerte (ended suelto B32); gesto nuevo suma")
}

// TestReiniciarGestoSegmentadoB133: segmentado superviviente.
func TestReiniciarGestoSegmentadoB133(t *testing.T) {
	m, obj := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})
	enviarMensajeHLE(t, m, obj, "setSelectedSegmentIndex:", 0, 0, 0)
	clon := *m.HLE.Vistas[obj]
	enviarPanB27(t, m, "began", 53, 42)
	if !m.segmentadoActivo || m.segmentadoObj != obj {
		t.Fatalf("precondición: segmentadoActivo=%v obj=0x%X, esperado capturado 0x%X", m.segmentadoActivo, m.segmentadoObj, obj)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("segmentado tras Reiniciar: activo=%v obj=0x%X", m.segmentadoActivo, m.segmentadoObj)
	recrearTrasReiniciarB133(t, m, clon)
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 185, 42)
	if got := m.HLE.Vistas[obj].SegmentoSeleccionado; got != 0 {
		t.Fatalf("segmentado sel=%d tras ended residual, esperado 0 intacto (sin consumo espurio)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.segmentadoActivo {
		t.Fatal("segmentadoActivo sigue true tras el ended residual, esperado false (reseteado)")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "began", 53, 42)
	enviarPanB27(t, m, "ended", 185, 42)
	if got := m.HLE.Vistas[obj].SegmentoSeleccionado; got != 2 {
		t.Fatalf("gesto nuevo tras Reiniciar: segmento=%d, esperado 2", got)
	}
	t.Logf("reiniciar-segmentado: residual sin consumo y gesto nuevo selecciona")
}

// TestReiniciarGestoPickerB133: picker superviviente.
func TestReiniciarGestoPickerB133(t *testing.T) {
	m, obj := crearPickerB35(t, true, componentesB35)
	clon := *m.HLE.Vistas[obj]
	enviarPanB27(t, m, "began", 200, 70)
	if !m.pickerActivo || m.pickerObj != obj {
		t.Fatalf("precondición: pickerActivo=%v obj=0x%X, esperado capturado 0x%X", m.pickerActivo, m.pickerObj, obj)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("picker tras Reiniciar: activo=%v obj=0x%X", m.pickerActivo, m.pickerObj)
	recrearTrasReiniciarB133(t, m, clon)
	m.HLE.Instancias[clon.PickerDelegado] = "DelegadoPicker"
	m.HLE.Metodos["DelegadoPicker"] = map[string]uint32{"pickerView:didSelectRow:inComponent:": 0x7500}
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 200, 110)
	if got := filaSeleccionadaB35(t, m, obj, 1); got != -1 {
		t.Fatalf("picker comp1=%d tras ended residual, esperado -1 intacto (sin consumo espurio)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.pickerActivo {
		t.Fatal("pickerActivo sigue true tras el ended residual, esperado false (reseteado)")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "began", 200, 70)
	enviarPanB27(t, m, "ended", 200, 110)
	if got := filaSeleccionadaB35(t, m, obj, 1); got != 2 {
		t.Fatalf("gesto nuevo tras Reiniciar: picker comp1=%d, esperado 2", got)
	}
	t.Logf("reiniciar-picker: residual sin consumo y gesto nuevo selecciona")
}

// TestReiniciarGestoPaginaB133: page control superviviente.
func TestReiniciarGestoPaginaB133(t *testing.T) {
	m, obj := crearPaginaB66(t, true)
	fijarPaginasB66(t, m, obj, 5)
	fijarActualB66(t, m, obj, 2)
	clon := *m.HLE.Vistas[obj]
	enviarPanB27(t, m, "began", 60, 38)
	if !m.paginaActivo || m.paginaObj != obj {
		t.Fatalf("precondición: paginaActivo=%v obj=0x%X, esperado capturado 0x%X", m.paginaActivo, m.paginaObj, obj)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar: %v", err)
	}
	t.Logf("pagina tras Reiniciar: activo=%v obj=0x%X", m.paginaActivo, m.paginaObj)
	recrearTrasReiniciarB133(t, m, clon)
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 180, 38)
	if got := actualB66(t, m, obj); got != 2 {
		t.Fatalf("pagina=%d tras ended residual, esperado 2 intacto (sin consumo espurio)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.paginaActivo {
		t.Fatal("paginaActivo sigue true tras el ended residual, esperado false (reseteado)")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "began", 60, 38)
	enviarPanB27(t, m, "ended", 180, 38)
	if got := actualB66(t, m, obj); got != 3 {
		t.Fatalf("gesto nuevo tras Reiniciar: pagina=%d, esperado 3", got)
	}
	t.Logf("reiniciar-pagina: residual sin consumo y gesto nuevo avanza una vez")
}
