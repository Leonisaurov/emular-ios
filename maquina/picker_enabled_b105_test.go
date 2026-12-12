package maquina

import (
	"math"
	"testing"
)

// impPickerB105 es el IMP pickerView:didSelectRow:inComponent: del
// fixture B35.
const impPickerB105 = 0x7500

// impBotonVecinoB105 es el IMP del botón vecino del test de
// superposición (distinto del 0x7500 del delegate del picker).
const impBotonVecinoB105 = 0x7600

func habilitadoPickerB105(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// tapPickerB105 hace began+ended en (x,y) cerrando el evento entre
// fases y devuelve (PC tras began, PC tras ended, R3, [sp] tras
// ended — fila/componente del delegate si hubo dispatch, capturados
// antes de cerrar el evento como en B35). Fixture B35: rect
// (20,20,320,216), anchoComp=160, altoFilaPicker=36.
func tapPickerB105(t *testing.T, m *Maquina, x, y float32) (uint32, uint32, uint32, uint32) {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	pcBegan := m.Registros.R[15]
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, y)
	pcEnded := m.Registros.R[15]
	filaArg := m.Registros.R[3]
	compArg := m.Memoria.Leer32(m.Registros.R[13])
	cerrarEventoPanB27(m)
	return pcBegan, pcEnded, filaArg, compArg
}

// TestPickerEnabledRoundTripB105: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista del picker y el getter no
// la crea tampoco, devuelve true), round-trip discriminante con
// basura ≠0 y flag por objeto sin contagio entre dos pickers en la
// misma máquina.
func TestPickerEnabledRoundTripB105(t *testing.T) {
	m, pickerA := crearPickerB35(t, true, componentesB35)
	// Segundo picker en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	pickerB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(216))
	enviarMensajeHLE(t, m, pickerB, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[pickerB].Padre = 0x8000
	m.HLE.Vistas[pickerB].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, pickerB)

	if !habilitadoPickerB105(t, m, pickerA) || !habilitadoPickerB105(t, m, pickerB) {
		t.Fatal("defecto: algún picker nace deshabilitado, esperado true en ambos")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del picker (debe ser perezosa)")
	}
	if !habilitadoPickerB105(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del picker (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, pickerA, "setEnabled:", 0, 0, 0)
	if habilitadoPickerB105(t, m, pickerA) || !m.HLE.Vistas[pickerA].PickerDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoPickerB105(t, m, pickerB) {
		t.Fatal("contagio: el otro picker se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, pickerA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoPickerB105(t, m, pickerA) {
		t.Fatal("basura ≠0 no reactivó el picker (esperado true como B70/B89/B91/B93/B95/B97/B99/B101/B103)")
	}
	enviarMensajeHLE(t, m, pickerA, "setEnabled:", 0, 0, 0)
	if habilitadoPickerB105(t, m, pickerA) || !habilitadoPickerB105(t, m, pickerB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("picker-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestPickerEnabledDeshabilitadoB105: con false, taps completos en
// AMBAS componentes (comp0 fila2 en (60,110) y comp1 fila1 en
// (200,70)) no capturan, no cambian la selección (getter
// before/after y también intermedio entre componentes) ni
// despachan didSelectRow: (delta 0), con continuación normal
// observable (0x7102/0x7100). Lo programático (selectRow:) sigue
// funcionando deshabilitado, declarado UIKit. Rehabilitar con
// setEnabled:1 restaura la selección por gesto con dispatch
// exactamente una vez por tap en cada componente (delta == 1,
// fila en R3 y componente en [sp] capturados como en B35).
func TestPickerEnabledDeshabilitadoB105(t *testing.T) {
	m, pickerObj := crearPickerB35(t, true, componentesB35)
	// Selección inicial conocida por vía programática (sin dispatch).
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 0, 0, 0)
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 0, 1, 0)
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != 0 {
		t.Fatalf("selección inicial comp0=%d, esperado 0 programático", got)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != 0 {
		t.Fatalf("selección inicial comp1=%d, esperado 0 programático", got)
	}
	enviarMensajeHLE(t, m, pickerObj, "setEnabled:", 0, 0, 0)

	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	// Componente 0, fila 2.
	pcBegan, pcEnded, _, _ := tapPickerB105(t, m, 60, 110)
	if pcBegan != 0x7102 {
		t.Fatalf("began comp0 deshabilitado: PC=0x%X, esperado continuación normal 0x7102 sin captura", pcBegan)
	}
	if m.pickerActivo {
		t.Fatal("began en comp0 deshabilitada capturó el picker")
	}
	if pcEnded != 0x7100 {
		t.Fatalf("ended comp0 deshabilitada: PC=0x%X, esperado continuación normal 0x7100 sin su IMP 0x%X", pcEnded, impPickerB105)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != 0 {
		t.Fatalf("intermedio tras comp0 deshabilitada: comp0=%d, esperado 0 inalterado", got)
	}
	// Componente 1, fila 1.
	pcBegan, pcEnded, _, _ = tapPickerB105(t, m, 200, 70)
	if pcBegan != 0x7102 {
		t.Fatalf("began comp1 deshabilitado: PC=0x%X, esperado continuación normal 0x7102 sin captura", pcBegan)
	}
	if pcEnded != 0x7100 {
		t.Fatalf("ended comp1 deshabilitada: PC=0x%X, esperado continuación normal 0x7100 sin su IMP 0x%X", pcEnded, impPickerB105)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != 0 {
		t.Fatalf("tras comp1 deshabilitada: comp1=%d, esperado 0 inalterado", got)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != 0 {
		t.Fatalf("comp0 contaminada=%d, esperado 0 intacto", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if got := m.ToquesEntregados; got <= entregados0 {
		t.Fatalf("cadena normal: ToquesEntregados=%d, esperado > %d (los taps siguieron su camino)", got, entregados0)
	}
	// Lo programático sigue deshabilitado (declarado): selectRow
	// fija sin disparar el delegate, como en UIKit.
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 1, 0, 0)
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != 1 {
		t.Fatalf("selectRow programático deshabilitado: comp0=%d, esperado 1 (programático no bloqueado)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("selectRow programático disparó: delta=%d, esperado 0", delta)
	}
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 0, 0, 0)

	// Rehabilitar: cada componente selecciona con dispatch una vez.
	enviarMensajeHLE(t, m, pickerObj, "setEnabled:", 1, 0, 0)
	eventos1 := m.HLE.EventosBucle
	_, pcEnded, filaArg, compArg := tapPickerB105(t, m, 60, 110)
	if pcEnded != impPickerB105 {
		t.Fatalf("tap rehabilitado comp0: PC=0x%X, esperado IMP delegate 0x%X", pcEnded, impPickerB105)
	}
	if filaArg != 2 || compArg != 0 {
		t.Fatalf("args rehabilitado comp0: fila=%d componente=%d, esperado 2/0", filaArg, compArg)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != 2 {
		t.Fatalf("tras tap rehabilitado comp0=%d, esperado 2", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tap rehabilitado comp0: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	eventos2 := m.HLE.EventosBucle
	_, pcEnded, filaArg, compArg = tapPickerB105(t, m, 200, 110)
	if pcEnded != impPickerB105 {
		t.Fatalf("tap rehabilitado comp1: PC=0x%X, esperado IMP delegate 0x%X", pcEnded, impPickerB105)
	}
	if filaArg != 2 || compArg != 1 {
		t.Fatalf("args rehabilitado comp1: fila=%d componente=%d, esperado 2/1", filaArg, compArg)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != 2 {
		t.Fatalf("tras tap rehabilitado comp1=%d, esperado 2", got)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tap rehabilitado comp1: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	if m.pickerActivo {
		t.Fatal("la captura del picker no se limpió tras el ended rehabilitado")
	}
	t.Logf("picker-enabled-servicio: deshabilitado sin selección ni dispatch en ambas componentes; rehabilitado una vez por tap")
}

// TestPickerEnabledMitadVecinoB105: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended en comp1 fila1) sin
// selección ni dispatch y captura limpia, tap posterior tampoco
// hasta rehabilitar (que restaura con dispatch una vez); y un
// picker deshabilitado SUPERPUESTO sobre un botón habilitado (mismo
// rect) NO lo bloquea: el botón despacha igual debajo (delta total
// del tap == 1, solo el botón) y la selección del picker queda
// intacta.
func TestPickerEnabledMitadVecinoB105(t *testing.T) {
	m, pickerObj := crearPickerB35(t, true, componentesB35)
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 0, 0, 0)
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 0, 1, 0)
	enviarPanB27(t, m, "began", 200, 70)
	if !m.pickerActivo || m.pickerObj != pickerObj {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el picker capturado", m.pickerActivo, m.pickerObj)
	}
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, pickerObj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 200, 70)
	if pc := m.Registros.R[15]; pc == impPickerB105 {
		t.Fatalf("ended tras disable a mitad despachó: PC=0x%X, esperado sin dispatch", pc)
	}
	cerrarEventoPanB27(m)
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != 0 {
		t.Fatalf("mitad de gesto: comp1=%d, esperado 0 sin cambio tras disable", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.pickerActivo {
		t.Fatal("mitad de gesto: la captura no se limpió tras el ended")
	}
	// Tap posterior deshabilitado: tampoco selecciona ni despacha.
	_, pcEnded, _, _ := tapPickerB105(t, m, 200, 70)
	if pcEnded == impPickerB105 {
		t.Fatalf("tap posterior deshabilitado despachó: PC=0x%X", pcEnded)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != 0 {
		t.Fatalf("tap posterior: comp1=%d, esperado 0 inalterado", got)
	}
	// Rehabilitar tras la mitad: el mismo tap selecciona una vez.
	enviarMensajeHLE(t, m, pickerObj, "setEnabled:", 1, 0, 0)
	eventos1 := m.HLE.EventosBucle
	_, pcEnded, filaArg, compArg := tapPickerB105(t, m, 200, 70)
	if pcEnded != impPickerB105 || filaArg != 1 || compArg != 1 {
		t.Fatalf("rehabilitado tras mitad: PC=0x%X fila=%d comp=%d, esperado IMP 0x%X fila1 comp1", pcEnded, filaArg, compArg, impPickerB105)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 1); got != 1 {
		t.Fatalf("rehabilitado tras mitad: comp1=%d, esperado 1", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("rehabilitado tras mitad: delta=%d, esperado exactamente 1", delta)
	}

	// Superpuesto deshabilitado sobre botón habilitado (mismo rect
	// (20,20,320,216)): el botón despacha igual debajo. Se deja
	// comp0 en fila2 por vía programática (declarado) para que el
	// tap en fila0 discrimine también por selección.
	enviarMensajeHLE(t, m, pickerObj, "selectRow:inComponent:animated:", 2, 0, 0)
	enviarMensajeHLE(t, m, pickerObj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
	btn := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(216))
	enviarMensajeHLE(t, m, btn, "setFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Clases[0x6007] = "DelegadoBotonVecino"
	m.HLE.Metodos["DelegadoBotonVecino"] = map[string]uint32{"accionBoton:": impBotonVecinoB105}
	enviarMensajeHLE(t, m, 0x6007, "alloc", 0, 0, 0)
	delegBtn := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9380, "accionBoton:")
	enviarMensajeHLE(t, m, btn, "addTarget:action:forControlEvents:", delegBtn, 0x9380, 0)
	eventos2 := m.HLE.EventosBucle
	_, pcEnded, _, _ = tapPickerB105(t, m, 60, 30)
	if pcEnded != impBotonVecinoB105 {
		t.Fatalf("superpuesto deshabilitado bloqueó al botón: PC=0x%X, esperado IMP botón 0x%X", pcEnded, impBotonVecinoB105)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("botón bajo superpuesta: delta EventosBucle=%d, esperado exactamente 1 (solo el botón)", delta)
	}
	if got := filaSeleccionadaB35(t, m, pickerObj, 0); got != 2 {
		t.Fatalf("selección del picker superpuesto deshabilitado=%d, esperado 2 intacta (tap fila0 no aplicó)", got)
	}
	t.Logf("picker-enabled-mitad-vecino: mitad sin selección ni dispatch y superpuesto no bloquea al botón")
}
