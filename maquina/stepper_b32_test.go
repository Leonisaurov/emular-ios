package maquina

import (
	"math"
	"testing"

	"nucleo/core"
	"nucleo/loader"
)

// crearStepperB32 monta por dispatch real un UIStepper (20,20,200,44):
// mitad izquierda x[20,120), derecha x[120,220) — el borde exacto
// x=120 pertenece a la derecha (declarado). Con target registra
// addTarget:action:forControlEvents: (valorCambiado: -> 0x7400,
// máscara 4096 en [sp]); la acción va como cadena C en dirección
// fija (direccionCadena reutiliza scratch, ver B30).
func crearStepperB32(t *testing.T, conTarget bool) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIStepper"
	m.HLE.Clases[0x6004] = "DelegadoStepper"
	m.HLE.Metodos["DelegadoStepper"] = map[string]uint32{"valorCambiado:": 0x7400}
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
	stepObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, stepObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[stepObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{stepObj}

	if conTarget {
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		target := m.Registros.R[0]
		const dirMascara = 0x9200
		m.Memoria.Escribir32(dirMascara, 4096)
		const dirAccion = 0x9300
		for i, c := range []byte("valorCambiado:") {
			m.Memoria.Escribir8(dirAccion+uint32(i), c)
		}
		m.Memoria.Escribir8(dirAccion+uint32(len("valorCambiado:")), 0)
		enviarMensajeHLE(t, m, stepObj, "addTarget:action:forControlEvents:", target, dirAccion, dirMascara)
	}
	return m, stepObj
}

func floatDeSelectorB32(t *testing.T, m *Maquina, obj uint32, selector string) float32 {
	t.Helper()
	enviarMensajeHLE(t, m, obj, selector, 0, 0, 0)
	return math.Float32frombits(m.Registros.R[0])
}

// TestStepperDispatchB32: defectos UIKit (min 0, max 100, step 1,
// value 0, wraps false), round-trip de floats setValue:/value y
// setStepValue:/stepValue, clamp al fijar rango/valor, y setValue:
// programático que nunca dispara valueChanged.
func TestStepperDispatchB32(t *testing.T) {
	m, stepObj := crearStepperB32(t, true)
	if got := floatDeSelectorB32(t, m, stepObj, "minimumValue"); got != 0 {
		t.Fatalf("minimumValue inicial=%v, esperado 0", got)
	}
	if got := floatDeSelectorB32(t, m, stepObj, "maximumValue"); got != 100 {
		t.Fatalf("maximumValue inicial=%v, esperado 100 (defecto UIKit)", got)
	}
	if got := floatDeSelectorB32(t, m, stepObj, "value"); got != 0 {
		t.Fatalf("value inicial=%v, esperado 0", got)
	}
	if got := floatDeSelectorB32(t, m, stepObj, "stepValue"); got != 1 {
		t.Fatalf("stepValue inicial=%v, esperado 1 (defecto UIKit)", got)
	}
	enviarMensajeHLE(t, m, stepObj, "wraps", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("wraps inicial=%d, esperado 0 (false)", m.Registros.R[0])
	}

	eventosAntes := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, stepObj, "setValue:", math.Float32bits(25), 0, 0)
	if got := floatDeSelectorB32(t, m, stepObj, "value"); got != 25 {
		t.Fatalf("setValue 25: value=%v", got)
	}
	if m.HLE.EventosBucle != eventosAntes || m.Registros.R[15] == 0x7400 {
		t.Fatalf("setValue programático disparó valueChanged")
	}
	enviarMensajeHLE(t, m, stepObj, "setStepValue:", math.Float32bits(2.5), 0, 0)
	if got := floatDeSelectorB32(t, m, stepObj, "stepValue"); got != 2.5 {
		t.Fatalf("setStepValue 2.5: stepValue=%v", got)
	}

	// Clamp al fijar valor y al fijar el rango por encima del valor.
	enviarMensajeHLE(t, m, stepObj, "setValue:", math.Float32bits(150), 0, 0)
	if got := floatDeSelectorB32(t, m, stepObj, "value"); got != 100 {
		t.Fatalf("setValue 150: value=%v, esperado clamp 100", got)
	}
	enviarMensajeHLE(t, m, stepObj, "setMinimumValue:", math.Float32bits(50), 0, 0)
	enviarMensajeHLE(t, m, stepObj, "setValue:", math.Float32bits(10), 0, 0)
	if got := floatDeSelectorB32(t, m, stepObj, "value"); got != 50 {
		t.Fatalf("setValue 10 con min 50: value=%v, esperado clamp 50", got)
	}

	// Sin initWithFrame:: rect cero declarado (como en B28/B31).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	sinFrame := m.Registros.R[0]
	enviarMensajeHLE(t, m, sinFrame, "setValue:", math.Float32bits(5), 0, 0)
	if r := m.HLE.Vistas[sinFrame].Rect; r != [4]float32{} {
		t.Fatalf("sin initWithFrame: rect = %v, esperado cero declarado", r)
	}
	t.Logf("stepper-dispatch: defectos 0/100/1, floats y clamp ok")
}

// TestStepperGestoB32: tap por mitades (derecha suma, izquierda
// resta), borde exacto a la derecha, clamp sin wraps en los extremos,
// wraps con envoltura, valueChanged solo por gesto con cambio, gesto
// began/moved/ended con idle intercalado, y sin IMP sin crash.
func TestStepperGestoB32(t *testing.T) {
	cerrar := func(m *Maquina) { m.atenderSVC(core.SvcEventoFin) }
	valor := func(t *testing.T, m *Maquina, obj uint32) float32 {
		t.Helper()
		return floatDeSelectorB32(t, m, obj, "value")
	}

	// Tap derecha sin began previo (ended suelto): +step y evento.
	m, stepObj := crearStepperB32(t, true)
	tocarB15(t, m, 170, 42)
	if got := valor(t, m, stepObj); got != 1 {
		t.Fatalf("tap derecha: value=%v, esperado 1", got)
	}
	if m.Registros.R[15] != 0x7400 {
		t.Fatalf("tap derecha: PC=0x%X, esperado valueChanged 0x7400", m.Registros.R[15])
	}

	// Tap izquierda desde 50: −step.
	m2, s2 := crearStepperB32(t, true)
	enviarMensajeHLE(t, m2, s2, "setValue:", math.Float32bits(50), 0, 0)
	tocarB15(t, m2, 60, 42)
	if got := valor(t, m2, s2); got != 49 {
		t.Fatalf("tap izquierda: value=%v, esperado 49", got)
	}

	// Borde exacto x=120 (=20+200/2): pertenece a la DERECHA (+).
	m3, s3 := crearStepperB32(t, true)
	enviarMensajeHLE(t, m3, s3, "setValue:", math.Float32bits(50), 0, 0)
	tocarB15(t, m3, 120, 42)
	if got := valor(t, m3, s3); got != 51 {
		t.Fatalf("borde exacto x=120: value=%v, esperado 51 (mitad derecha)", got)
	}
	m4, s4 := crearStepperB32(t, true)
	enviarMensajeHLE(t, m4, s4, "setValue:", math.Float32bits(50), 0, 0)
	tocarB15(t, m4, 119, 42)
	if got := valor(t, m4, s4); got != 49 {
		t.Fatalf("x=119 (izquierda): value=%v, esperado 49", got)
	}

	// Secuencia began/moved/ended: moved no aplica (sin autorepeat),
	// el idle intercalado no cierra el gesto, ended aplica un paso.
	m5, s5 := crearStepperB32(t, true)
	enviarPanB27(t, m5, "began", 170, 42)
	m5.DespacharEventoUI()
	if !m5.stepperActivo {
		t.Fatal("el idle intercalado cerró el gesto del stepper")
	}
	enviarPanB27(t, m5, "moved", 190, 42)
	if got := valor(t, m5, s5); got != 0 {
		t.Fatalf("moved no debe aplicar (sin autorepeat): value=%v", got)
	}
	enviarPanB27(t, m5, "ended", 170, 42)
	if m5.Registros.R[15] != 0x7400 {
		t.Fatalf("ended del gesto: PC=0x%X, esperado valueChanged 0x7400", m5.Registros.R[15])
	}
	if got := valor(t, m5, s5); got != 1 || m5.stepperActivo {
		t.Fatalf("tras ended: value=%v activo=%v, esperado 1/false", got, m5.stepperActivo)
	}
	cerrar(m5)

	// Extremos sin wraps: en max/min no hay cambio ni evento.
	m6, s6 := crearStepperB32(t, true)
	enviarMensajeHLE(t, m6, s6, "setValue:", math.Float32bits(100), 0, 0)
	eventos := m6.HLE.EventosBucle
	tocarB15(t, m6, 170, 42)
	if got := valor(t, m6, s6); got != 100 || m6.HLE.EventosBucle != eventos {
		t.Fatalf("tap derecha en max: value=%v eventos=%d, esperado 100 sin evento", got, m6.HLE.EventosBucle)
	}
	cerrar(m6)
	m7, s7 := crearStepperB32(t, true)
	tocarB15(t, m7, 60, 42)
	if got := valor(t, m7, s7); got != 0 {
		t.Fatalf("tap izquierda en min: value=%v, esperado 0 sin envoltura", got)
	}

	// Con wraps: en max envuelve a min y en min a max.
	m8, s8 := crearStepperB32(t, true)
	enviarMensajeHLE(t, m8, s8, "setWraps:", 1, 0, 0)
	enviarMensajeHLE(t, m8, s8, "wraps", 0, 0, 0)
	if m8.Registros.R[0] != 1 {
		t.Fatalf("wraps tras setWraps:1 = %d, esperado 1", m8.Registros.R[0])
	}
	enviarMensajeHLE(t, m8, s8, "setValue:", math.Float32bits(100), 0, 0)
	tocarB15(t, m8, 170, 42)
	if got := valor(t, m8, s8); got != 0 {
		t.Fatalf("wraps en max: value=%v, esperado 0 (envuelto)", got)
	}
	cerrar(m8)
	tocarB15(t, m8, 60, 42)
	if got := valor(t, m8, s8); got != 100 {
		t.Fatalf("wraps en min: value=%v, esperado 100 (envuelto)", got)
	}

	// Paso personalizado y gesto sin IMP registrado.
	m9, s9 := crearStepperB32(t, false)
	enviarMensajeHLE(t, m9, s9, "setStepValue:", math.Float32bits(2.5), 0, 0)
	enviarPanB27(t, m9, "began", 170, 42)
	enviarPanB27(t, m9, "ended", 170, 42)
	if got := valor(t, m9, s9); got != 2.5 {
		t.Fatalf("paso 2.5 sin IMP: value=%v, esperado 2.5", got)
	}
	if m9.Registros.R[15] == 0x7400 {
		t.Fatal("sin IMP hubo despacho al supuesto delegate")
	}
	t.Logf("stepper-gesto: mitades, borde-derecha, clamp, wraps y sin-IMP ok")
}

// TestPintarStepperB32: «−» y «+» distinguibles en sus mitades y el
// valor centrado (25 y luego 0), volcado de píxeles por zonas.
func TestPintarStepperB32(t *testing.T) {
	m, stepObj := crearStepperB32(t, false)
	colorPista := ColorVista2D("UIStepper", stepObj)
	tintaEn := func(s *Superficie2D, x0, y0, x1, y1 int) int {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if s.Pixel(x, y) == ColorTexto2D {
					n++
				}
			}
		}
		return n
	}

	enviarMensajeHLE(t, m, stepObj, "setValue:", math.Float32bits(25), 0, 0)
	s0 := m.HLE.RenderizarVistas()
	neg, pos, centro := tintaEn(s0, 40, 20, 100, 64), tintaEn(s0, 150, 20, 200, 64), tintaEn(s0, 105, 20, 135, 64)
	t.Logf("stepper-pintado(25): menos=%d mas=%d centro=%d pista(22,22)=%s", neg, pos, centro, hex102(s0.Pixel(22, 22)))
	if neg == 0 {
		t.Fatal("mitad izquierda sin glifo «−»")
	}
	if pos == 0 {
		t.Fatal("mitad derecha sin glifo «+»")
	}
	if centro == 0 {
		t.Fatal("sin valor centrado pintado")
	}
	if got := s0.Pixel(22, 22); got != colorPista {
		t.Fatalf("fondo de pista (22,22) = %v, esperado %v", got, colorPista)
	}

	enviarMensajeHLE(t, m, stepObj, "setValue:", math.Float32bits(0), 0, 0)
	s1 := m.HLE.RenderizarVistas()
	centro0 := tintaEn(s1, 105, 20, 135, 64)
	t.Logf("stepper-pintado(0): centro=%d", centro0)
	if centro0 == 0 {
		t.Fatal("con valor 0 el centro quedó sin pintar")
	}
	if tintaEn(s1, 40, 20, 100, 64) == 0 || tintaEn(s1, 150, 20, 200, 64) == 0 {
		t.Fatal("los signos −/+ desaparecieron al poner el valor a 0")
	}
}

// TestStepperDefectosSinFrameB32 (crítica B32): tras alloc+init SIN
// initWithFrame previo, los getters devuelven los defectos UIKit
// (max 100, step 1, min/value 0, wraps false) con el rect a cero
// declarado; un setter antes del frame se conserva al llegar
// initWithFrame: después (misma vista, sin reset).
func TestStepperDefectosSinFrameB32(t *testing.T) {
	m, _ := crearStepperB32(t, false)

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	sinFrame := m.Registros.R[0]
	enviarMensajeHLE(t, m, sinFrame, "init", 0, 0, 0)
	if got := floatDeSelectorB32(t, m, sinFrame, "maximumValue"); got != 100 {
		t.Fatalf("sin frame: maximumValue=%v, esperado defecto 100", got)
	}
	if got := floatDeSelectorB32(t, m, sinFrame, "stepValue"); got != 1 {
		t.Fatalf("sin frame: stepValue=%v, esperado defecto 1", got)
	}
	if got := floatDeSelectorB32(t, m, sinFrame, "minimumValue"); got != 0 {
		t.Fatalf("sin frame: minimumValue=%v, esperado 0", got)
	}
	if got := floatDeSelectorB32(t, m, sinFrame, "value"); got != 0 {
		t.Fatalf("sin frame: value=%v, esperado 0", got)
	}
	enviarMensajeHLE(t, m, sinFrame, "wraps", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("sin frame: wraps=%d, esperado 0 (false)", m.Registros.R[0])
	}
	if v := m.HLE.Vistas[sinFrame]; v == nil || v.Rect != [4]float32{} {
		t.Fatalf("sin frame: vista=%+v, esperado rect cero declarado", v)
	}

	// Setter antes del frame, frame después: el valor se conserva.
	enviarMensajeHLE(t, m, sinFrame, "setValue:", math.Float32bits(42), 0, 0)
	enviarMensajeHLE(t, m, sinFrame, "setStepValue:", math.Float32bits(3), 0, 0)
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, sinFrame, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	if got := floatDeSelectorB32(t, m, sinFrame, "value"); got != 42 {
		t.Fatalf("setter pre-frame: value=%v tras initWithFrame, esperado 42 conservado", got)
	}
	if got := floatDeSelectorB32(t, m, sinFrame, "stepValue"); got != 3 {
		t.Fatalf("setter pre-frame: stepValue=%v, esperado 3 conservado", got)
	}
	if r := m.HLE.Vistas[sinFrame].Rect; r != [4]float32{20, 20, 200, 44} {
		t.Fatalf("initWithFrame: rect=%v, esperado (20,20,200,44)", r)
	}
	t.Logf("stepper-sin-frame: defectos al nacer y valor pre-frame conservado")
}

// TestStepperBordesB32 (crítica B32): clamp exacto con paso fraccionario
// (99 + 2.5 → 100), setMinimumValue: por encima del valor clampea,
// round-trip setValue:animated:/setMaximumValue:, gesto cruzado según
// la mitad del ENDED, y wraps=false en el mínimo sin evento.
func TestStepperBordesB32(t *testing.T) {
	// 99 con step 2.5 y tap en +: 100 exacto (clamp, no 101.5).
	m, stepObj := crearStepperB32(t, true)
	enviarMensajeHLE(t, m, stepObj, "setStepValue:", math.Float32bits(2.5), 0, 0)
	enviarMensajeHLE(t, m, stepObj, "setValue:", math.Float32bits(99), 0, 0)
	tocarB15(t, m, 170, 42)
	if got := floatDeSelectorB32(t, m, stepObj, "value"); got != 100 {
		t.Fatalf("99+2.5 tap+: value=%v, esperado clamp exacto 100", got)
	}

	// setMinimumValue: por encima del value actual lo mueve (clamp).
	m2, s2 := crearStepperB32(t, false)
	enviarMensajeHLE(t, m2, s2, "setValue:", math.Float32bits(25), 0, 0)
	enviarMensajeHLE(t, m2, s2, "setMinimumValue:", math.Float32bits(50), 0, 0)
	if got := floatDeSelectorB32(t, m2, s2, "value"); got != 50 {
		t.Fatalf("min 50 sobre value 25: value=%v, esperado 50", got)
	}
	if got := floatDeSelectorB32(t, m2, s2, "minimumValue"); got != 50 {
		t.Fatalf("minimumValue=%v, esperado 50", got)
	}

	// setValue:animated: y setMaximumValue: con round-trip.
	m3, s3 := crearStepperB32(t, false)
	enviarMensajeHLE(t, m3, s3, "setMaximumValue:", math.Float32bits(200), 0, 0)
	if got := floatDeSelectorB32(t, m3, s3, "maximumValue"); got != 200 {
		t.Fatalf("setMaximumValue 200: maximumValue=%v", got)
	}
	enviarMensajeHLE(t, m3, s3, "setValue:animated:", math.Float32bits(42), 1, 0)
	if got := floatDeSelectorB32(t, m3, s3, "value"); got != 42 {
		t.Fatalf("setValue:animated: 42: value=%v", got)
	}

	// Gesto cruzado: began en + (170) y ended en − (60) aplica según
	// la mitad del ENDED: decrementa.
	m4, s4 := crearStepperB32(t, true)
	enviarMensajeHLE(t, m4, s4, "setValue:", math.Float32bits(50), 0, 0)
	enviarPanB27(t, m4, "began", 170, 42)
	enviarPanB27(t, m4, "ended", 60, 42)
	if got := floatDeSelectorB32(t, m4, s4, "value"); got != 49 {
		t.Fatalf("gesto cruzado +→−: value=%v, esperado 49 (mitad del ended)", got)
	}

	// wraps=false en el mínimo con IMP vivo: ni cambio ni evento.
	m5, s5 := crearStepperB32(t, true)
	eventos := m5.HLE.EventosBucle
	tocarB15(t, m5, 60, 42)
	if got := floatDeSelectorB32(t, m5, s5, "value"); got != 0 {
		t.Fatalf("tap − en min: value=%v, esperado 0 sin envolver", got)
	}
	if m5.HLE.EventosBucle != eventos || m5.Registros.R[15] == 0x7400 {
		t.Fatalf("tap − en min disparó valueChanged: eventos=%d PC=0x%X", m5.HLE.EventosBucle, m5.Registros.R[15])
	}
	t.Logf("stepper-bordes: clamp 99+2.5=100, min clampea, cruzado por ended, wraps-min sin evento")
}
