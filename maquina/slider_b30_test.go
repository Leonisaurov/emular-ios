package maquina

import (
	"math"
	"testing"

	"nucleo/core"
	"nucleo/loader"
)

// crearSliderB30 monta por dispatch real un UISlider (20,20,200,32)
// con máximo 100 fijado por setMaximumValue:. Con target registra
// addTarget:action:forControlEvents: (valorCambiado: -> IMP 0x7400,
// máscara 4096 en [sp]). El float viaja en r2 (bits) y vuelve en r0,
// patrón de floats del dispatcher (scale/setContentSize:).
func crearSliderB30(t *testing.T, conTarget bool) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UISlider"
	m.HLE.Clases[0x6004] = "DelegadoSlider"
	m.HLE.Metodos["DelegadoSlider"] = map[string]uint32{"valorCambiado:": 0x7400}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:": 0x7100,
		"touchesMoved:withEvent:": 0x7101,
		"touchesBegan:withEvent:": 0x7102,
	}

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	sliderObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(32))
	enviarMensajeHLE(t, m, sliderObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[sliderObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{sliderObj}

	enviarMensajeHLE(t, m, sliderObj, "setMaximumValue:", math.Float32bits(100), 0, 0)
	if conTarget {
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		target := m.Registros.R[0]
		const dirMascara = 0x9200
		m.Memoria.Escribir32(dirMascara, 4096) // UIControlEventValueChanged
		// La acción como cadena C en dirección fija: direccionCadena
		// reutiliza un scratch que el propio msgSend pisa con el
		// selector en R1 antes de leer R3.
		const dirAccion = 0x9300
		for i, c := range []byte("valorCambiado:") {
			m.Memoria.Escribir8(dirAccion+uint32(i), c)
		}
		m.Memoria.Escribir8(dirAccion+uint32(len("valorCambiado:")), 0)
		enviarMensajeHLE(t, m, sliderObj, "addTarget:action:forControlEvents:", target, dirAccion, dirMascara)
	}
	return m, sliderObj
}

func valorSliderB30(t *testing.T, m *Maquina, sliderObj uint32) float32 {
	t.Helper()
	enviarMensajeHLE(t, m, sliderObj, "value", 0, 0, 0)
	return math.Float32frombits(m.Registros.R[0])
}

// TestSliderDispatchB30: round-trip de floats setValue:/value y
// min/max con clamp al fijar el rango y al fijar el valor (orden
// declarado: max<min degenera a [min,min]); setValue: programático
// NO dispara valueChanged ni con IMP registrado.
func TestSliderDispatchB30(t *testing.T) {
	m, sliderObj := crearSliderB30(t, true)
	vista := m.HLE.Vistas[sliderObj]
	if vista.SliderMinimo != 0 || vista.SliderMaximo != 100 {
		t.Fatalf("rango inicial: min=%v max=%v", vista.SliderMinimo, vista.SliderMaximo)
	}
	if got := valorSliderB30(t, m, sliderObj); got != 0 {
		t.Fatalf("valor inicial=%v, esperado 0", got)
	}

	eventosAntes := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, sliderObj, "setValue:", math.Float32bits(25), 0, 0)
	if got := valorSliderB30(t, m, sliderObj); got != 25 {
		t.Fatalf("setValue 25: value=%v", got)
	}
	if m.HLE.EventosBucle != eventosAntes || m.Registros.R[15] == 0x7400 {
		t.Fatalf("setValue programático disparó valueChanged: eventos=%d PC=0x%X", m.HLE.EventosBucle, m.Registros.R[15])
	}
	enviarMensajeHLE(t, m, sliderObj, "setValue:animated:", math.Float32bits(75), 1, 0)
	if got := valorSliderB30(t, m, sliderObj); got != 75 {
		t.Fatalf("setValue:animated: 75: value=%v", got)
	}

	// Clamp por ambos extremos al fijar valor y al fijar el mínimo.
	enviarMensajeHLE(t, m, sliderObj, "setValue:", math.Float32bits(150), 0, 0)
	if got := valorSliderB30(t, m, sliderObj); got != 100 {
		t.Fatalf("setValue 150 con max 100: value=%v, esperado clamp 100", got)
	}
	enviarMensajeHLE(t, m, sliderObj, "setMinimumValue:", math.Float32bits(50), 0, 0)
	enviarMensajeHLE(t, m, sliderObj, "setValue:", math.Float32bits(10), 0, 0)
	if got := valorSliderB30(t, m, sliderObj); got != 50 {
		t.Fatalf("setValue 10 con min 50: value=%v, esperado clamp 50", got)
	}
	enviarMensajeHLE(t, m, sliderObj, "minimumValue", 0, 0, 0)
	if got := math.Float32frombits(m.Registros.R[0]); got != 50 {
		t.Fatalf("minimumValue=%v, esperado 50", got)
	}
	enviarMensajeHLE(t, m, sliderObj, "maximumValue", 0, 0, 0)
	if got := math.Float32frombits(m.Registros.R[0]); got != 100 {
		t.Fatalf("maximumValue=%v, esperado 100", got)
	}

	// max<min: rango efectivo degenera a [min,min]; getters crudos.
	enviarMensajeHLE(t, m, sliderObj, "setMinimumValue:", math.Float32bits(150), 0, 0)
	if got := valorSliderB30(t, m, sliderObj); got != 150 {
		t.Fatalf("min>max: value=%v, esperado 150 clavado en min", got)
	}
	enviarMensajeHLE(t, m, sliderObj, "maximumValue", 0, 0, 0)
	if got := math.Float32frombits(m.Registros.R[0]); got != 100 {
		t.Fatalf("max<min: maximumValue crudo=%v, esperado 100", got)
	}
	t.Logf("slider-dispatch: floats round-trip, clamp y min>max declarados")
}

// TestSliderGestoB30: began/moved/ended fijan el valor proporcional
// (absoluto fuera del thumb, relativo sobre el thumb), clamp en los
// extremos, valueChanged solo por gesto con cambio y solo con IMP;
// el tap sobre el thumb no cambia el valor; un ended suelto (sin
// began) también fija por despacharSliderUIKit.
func TestSliderGestoB30(t *testing.T) {
	cerrar := func(m *Maquina) { m.atenderSVC(core.SvcEventoFin) }

	// Absoluto + valueChanged por gesto.
	m, sliderObj := crearSliderB30(t, true)
	enviarMensajeHLE(t, m, sliderObj, "setValue:", math.Float32bits(25), 0, 0)
	enviarPanB27(t, m, "began", 170, 36)
	if got := valorSliderB30(t, m, sliderObj); got != 25 {
		t.Fatalf("tras began: value=%v, esperado 25 sin aplicar aún", got)
	}
	m.DespacharEventoUI() // idle intercalado: el gesto sigue vivo (latch B27)
	if !m.sliderActivo {
		t.Fatal("el idle intercalado cerró el gesto del slider")
	}
	enviarPanB27(t, m, "moved", 120, 36) // x=120 -> fracción 0.5 -> 50
	if m.Registros.R[15] != 0x7400 {
		t.Fatalf("moved con cambio: PC=0x%X, esperado valueChanged 0x7400", m.Registros.R[15])
	}
	if got := valorSliderB30(t, m, sliderObj); got != 50 {
		t.Fatalf("moved a x=120: value=%v, esperado 50", got)
	}
	cerrar(m)
	enviarPanB27(t, m, "moved", 220, 36) // borde derecho -> clamp 100
	if got := valorSliderB30(t, m, sliderObj); got != 100 {
		t.Fatalf("moved al borde: value=%v, esperado clamp 100", got)
	}
	cerrar(m)
	enviarPanB27(t, m, "ended", 220, 36)
	if got := valorSliderB30(t, m, sliderObj); got != 100 || m.sliderActivo {
		t.Fatalf("tras ended: value=%v activo=%v", got, m.sliderActivo)
	}
	t.Logf("slider-gesto: absoluto 25→50→100 con valueChanged")

	// Tap sobre el thumb (25%: span x[62,94]) sin arrastrar: no cambia.
	m2, s2 := crearSliderB30(t, true)
	enviarMensajeHLE(t, m2, s2, "setValue:", math.Float32bits(25), 0, 0)
	eventosAntes := m2.HLE.EventosBucle
	enviarPanB27(t, m2, "began", 80, 36)
	enviarPanB27(t, m2, "ended", 80, 36)
	if got := valorSliderB30(t, m2, s2); got != 25 {
		t.Fatalf("tap sobre el thumb: value=%v, esperado 25 intacto", got)
	}
	if m2.HLE.EventosBucle != eventosAntes {
		t.Fatalf("tap sobre el thumb disparó eventos: %d", m2.HLE.EventosBucle)
	}

	// Arrastre desde el thumb (relativo): Δx=+50 → +25 de valor.
	m3, s3 := crearSliderB30(t, true)
	enviarMensajeHLE(t, m3, s3, "setValue:", math.Float32bits(25), 0, 0)
	enviarPanB27(t, m3, "began", 80, 36)
	enviarPanB27(t, m3, "moved", 130, 36)
	if got := valorSliderB30(t, m3, s3); got != 50 {
		t.Fatalf("arrastre relativo Δ50: value=%v, esperado 50", got)
	}
	cerrar(m3)
	enviarPanB27(t, m3, "ended", 130, 36)
	t.Logf("slider-gesto: tap-thumb intacto, relativo Δ50→50")

	// Ended suelto (sin began): despacharSliderUIKit fija y dispara.
	m4, s4 := crearSliderB30(t, true)
	tocarB15(t, m4, 120, 36)
	if got := valorSliderB30(t, m4, s4); got != 50 {
		t.Fatalf("ended suelto x=120: value=%v, esperado 50", got)
	}
	if m4.Registros.R[15] != 0x7400 {
		t.Fatalf("ended suelto: PC=0x%X, esperado valueChanged 0x7400", m4.Registros.R[15])
	}

	// Sin IMP registrado: el gesto fija el valor sin crash ni despacho.
	m5, s5 := crearSliderB30(t, false)
	enviarPanB27(t, m5, "began", 170, 36)
	enviarPanB27(t, m5, "moved", 120, 36)
	enviarPanB27(t, m5, "ended", 120, 36)
	if got := valorSliderB30(t, m5, s5); got != 50 {
		t.Fatalf("sin IMP: value=%v, esperado 50 fijado por el gesto", got)
	}
	if m5.Registros.R[15] == 0x7400 {
		t.Fatal("sin IMP hubo despacho al supuesto delegate")
	}
	t.Logf("slider-gesto: ended-suelto y sin-IMP ok")
}

// TestPintarSliderB30: el thumb (cuadrado blanco, lado=alto del rect)
// se pinta en la fracción proporcional de un value conocido.
func TestPintarSliderB30(t *testing.T) {
	m, sliderObj := crearSliderB30(t, false)
	colorPista := ColorVista2D("UISlider", sliderObj)

	enviarMensajeHLE(t, m, sliderObj, "setValue:", math.Float32bits(25), 0, 0)
	s0 := m.HLE.RenderizarVistas()
	// Thumb al 25%: x = 20 + 0.25*(200-32) = 62 (span 62..94).
	t.Logf("slider-pintado-25pct: thumb(63,36)=%s pista(30,36)=%s", hex102(s0.Pixel(63, 36)), hex102(s0.Pixel(30, 36)))
	if got := s0.Pixel(63, 36); got != ColorTexto2D {
		t.Fatalf("thumb al 25pct (63,36) = %v, esperado blanco", got)
	}
	if got := s0.Pixel(30, 36); got != colorPista {
		t.Fatalf("pista lejos del thumb (30,36) = %v, esperado el fondo de pista", got)
	}

	enviarMensajeHLE(t, m, sliderObj, "setValue:", math.Float32bits(75), 0, 0)
	s1 := m.HLE.RenderizarVistas()
	// Thumb al 75%: x = 20 + 0.75*168 = 146 (span 146..178).
	t.Logf("slider-pintado-75pct: thumb(160,36)=%s viejo(63,36)=%s", hex102(s1.Pixel(160, 36)), hex102(s1.Pixel(63, 36)))
	if got := s1.Pixel(160, 36); got != ColorTexto2D {
		t.Fatalf("thumb al 75pct (160,36) = %v, esperado blanco", got)
	}
	if got := s1.Pixel(63, 36); got == ColorTexto2D {
		t.Fatal("el thumb sigue en la posición del 25% tras fijar 75")
	}
}
