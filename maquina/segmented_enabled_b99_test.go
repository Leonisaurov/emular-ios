package maquina

import (
	"math"
	"testing"
)

// impSegmentadoB99 es el IMP valorCambiado: del fixture B33.
const impSegmentadoB99 = 0x7400

func habilitadoSegB99(t *testing.T, m *Maquina, segObj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, segObj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

func selSegB99(t *testing.T, m *Maquina, segObj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, segObj, "selectedSegmentIndex", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

// tapSegB99 hace began+ended en (x,42) cerrando el evento
// genérico del began entre fases y devuelve el PC tras ended.
// Fixture B33: rect (20,20,200,44), segW=66 entero.
func tapSegB99(t *testing.T, m *Maquina, x float32) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", x, 42)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, 42)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestSegmentedEnabledRoundTripB99: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista del segmentado y el
// getter no la crea tampoco, devuelve true), round-trip
// discriminante con basura ≠0 y flag por objeto sin contagio
// entre dos segmentados en la misma máquina.
func TestSegmentedEnabledRoundTripB99(t *testing.T) {
	m, segA := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})
	// Segundo segmentado en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	segB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, segB, "initWithFrame:", math.Float32bits(20), math.Float32bits(100), scratch)
	m.HLE.Vistas[segB].Padre = 0x8000
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, segB)
	objsB := []uint32{
		segNsB33(t, m, "A", 0x9C00),
		segNsB33(t, m, "B", 0x9C80),
	}
	enviarMensajeHLE(t, m, segB, "setSegmentTitles:", segArrayB33(t, m, objsB), 0, 0)

	if !habilitadoSegB99(t, m, segA) || !habilitadoSegB99(t, m, segB) {
		t.Fatal("defecto: algún segmentado nace deshabilitado, esperado true en ambos")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del segmentado (debe ser perezosa)")
	}
	if !habilitadoSegB99(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del segmentado (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, segA, "setEnabled:", 0, 0, 0)
	if habilitadoSegB99(t, m, segA) || !m.HLE.Vistas[segA].SegmentoDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoSegB99(t, m, segB) {
		t.Fatal("contagio: el otro segmentado se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, segA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoSegB99(t, m, segA) {
		t.Fatal("basura ≠0 no reactivó el segmentado (esperado true como B70/B89/B91/B93/B95/B97)")
	}
	enviarMensajeHLE(t, m, segA, "setEnabled:", 0, 0, 0)
	if habilitadoSegB99(t, m, segA) || !habilitadoSegB99(t, m, segB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("segmented-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestSegmentedEnabledDeshabilitadoB99: con false, taps
// completos en DOS segmentos distintos no capturan, no cambian
// selectedSegmentIndex (getter antes/después) ni despachan
// valueChanged (delta 0), con continuación normal observable
// (vista genérica 0x7100 en ended).
func TestSegmentedEnabledDeshabilitadoB99(t *testing.T) {
	m, segObj := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})
	enviarMensajeHLE(t, m, segObj, "setSelectedSegmentIndex:", 0, 0, 0)
	if got := selSegB99(t, m, segObj); got != 0 {
		t.Fatalf("precondición: selectedSegmentIndex=%d, esperado 0 preseleccionado", got)
	}
	enviarMensajeHLE(t, m, segObj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	// Segmento 1 (centro x=119): began sin captura, ended a la genérica.
	enviarPanB27(t, m, "began", 119, 42)
	if m.segmentadoActivo {
		t.Fatal("began en segmento 1 deshabilitado capturó el segmentado")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 119, 42)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended seg1 deshabilitado: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	cerrarEventoPanB27(m)
	if got := selSegB99(t, m, segObj); got != 0 {
		t.Fatalf("tras tap seg1 deshabilitado: selectedSegmentIndex=%d, esperado 0 inalterado", got)
	}
	// Segmento 2 (centro x=185): igual de sin-cambio.
	if pc := tapSegB99(t, m, 185); pc != 0x7100 {
		t.Fatalf("tap seg2 deshabilitado: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	if got := selSegB99(t, m, segObj); got != 0 {
		t.Fatalf("tras tap seg2 deshabilitado: selectedSegmentIndex=%d, esperado 0 inalterado", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("taps deshabilitados: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	t.Logf("segmented-enabled-deshabilitado: dos segmentos sin cambio ni dispatch, continuación normal")
}

// TestSegmentedEnabledRehabilitadoB99: rehabilitar con
// setEnabled:1 restaura selección+dispatch exactamente una vez
// por tap (delta EventosBucle == 1 asertado); re-tap en el ya
// seleccionado no redispara (solo dispara si cambia, B33).
func TestSegmentedEnabledRehabilitadoB99(t *testing.T) {
	m, segObj := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})
	enviarMensajeHLE(t, m, segObj, "setSelectedSegmentIndex:", 0, 0, 0)
	enviarMensajeHLE(t, m, segObj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, segObj, "setEnabled:", 1, 0, 0)

	eventos0 := m.HLE.EventosBucle
	if pc := tapSegB99(t, m, 185); pc != impSegmentadoB99 {
		t.Fatalf("rehabilitado seg2: PC=0x%X, esperado IMP valueChanged 0x%X capturado una vez", pc, impSegmentadoB99)
	}
	if got := selSegB99(t, m, segObj); got != 2 {
		t.Fatalf("rehabilitado seg2: selectedSegmentIndex=%d, esperado 2", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("rehabilitado seg2: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	eventos1 := m.HLE.EventosBucle
	_ = tapSegB99(t, m, 185) // re-tap en el ya seleccionado: sin redisparo (B33)
	if got := selSegB99(t, m, segObj); got != 2 {
		t.Fatalf("re-tap seg2: selectedSegmentIndex=%d, esperado 2 sin cambio", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("re-tap seg2: delta EventosBucle=%d, esperado 0 (solo dispara si cambia)", delta)
	}
	t.Logf("segmented-enabled-rehabilitado: restaura selección con dispatch exactamente una vez por cambio")
}

// TestSegmentedEnabledMitadVecinoB99: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended) sin cambio de
// selección ni dispatch, tap posterior tampoco hasta
// rehabilitar; y un segmentado deshabilitado SUPERPUESTO
// encima (objeto mayor) no bloquea al habilitado debajo.
func TestSegmentedEnabledMitadVecinoB99(t *testing.T) {
	m, segObj := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})
	enviarMensajeHLE(t, m, segObj, "setSelectedSegmentIndex:", 0, 0, 0)
	enviarPanB27(t, m, "began", 119, 42)
	if !m.segmentadoActivo || m.segmentadoObj != segObj {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el segmentado capturado", m.segmentadoActivo, m.segmentadoObj)
	}
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, segObj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 119, 42)
	if pc := m.Registros.R[15]; pc == impSegmentadoB99 {
		t.Fatalf("ended tras disable a mitad despachó: PC=0x%X, esperado sin dispatch", pc)
	}
	cerrarEventoPanB27(m)
	if got := selSegB99(t, m, segObj); got != 0 {
		t.Fatalf("mitad de gesto: selectedSegmentIndex=%d, esperado 0 sin cambio tras disable", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.segmentadoActivo {
		t.Fatal("mitad de gesto: la captura no se limpió tras el ended")
	}
	if pc := tapSegB99(t, m, 185); pc == impSegmentadoB99 {
		t.Fatalf("tap posterior deshabilitado despachó: PC=0x%X", pc)
	}
	enviarMensajeHLE(t, m, segObj, "setEnabled:", 1, 0, 0)
	if pc := tapSegB99(t, m, 185); pc != impSegmentadoB99 {
		t.Fatalf("rehabilitado tras mitad: PC=0x%X, esperado IMP 0x%X", pc, impSegmentadoB99)
	}

	// Superpuesto deshabilitado encima (mismo rect, objeto
	// mayor): el tap va al habilitado debajo (candidato lo salta).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	encima := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(44))
	enviarMensajeHLE(t, m, encima, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[encima].Padre = 0x8000
	m.HLE.Vistas[encima].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, encima)
	objsEncima := []uint32{
		segNsB33(t, m, "X", 0x9D00),
		segNsB33(t, m, "Y", 0x9D80),
		segNsB33(t, m, "Z", 0x9E00),
	}
	enviarMensajeHLE(t, m, encima, "setSegmentTitles:", segArrayB33(t, m, objsEncima), 0, 0)
	enviarMensajeHLE(t, m, encima, "setEnabled:", 0, 0, 0)
	enviarPanB27(t, m, "began", 185, 42)
	if m.segmentadoObj != segObj {
		t.Fatalf("superpuesto deshabilitado capturó: obj=0x%X, esperado el segmentado habilitado 0x%X debajo", m.segmentadoObj, segObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 185, 42)
	cerrarEventoPanB27(m)
	if got := selSegB99(t, m, encima); got != -1 {
		t.Fatalf("selección del superpuesto deshabilitado=%d, esperado -1 inalterada", got)
	}
	// El de debajo ya estaba en 2: tap seg0 lo mueve a 0 despachando.
	if pc := tapSegB99(t, m, 53); pc != impSegmentadoB99 {
		t.Fatalf("tap con superpuesto deshabilitado: PC=0x%X, esperado IMP del habilitado debajo 0x%X", pc, impSegmentadoB99)
	}
	if got := selSegB99(t, m, segObj); got != 0 {
		t.Fatalf("selección debajo tras tap seg0=%d, esperado 0 (el superpuesto no bloqueó)", got)
	}
	t.Logf("segmented-enabled-mitad-vecino: mitad sin cambio ni dispatch y superpuesto no bloquea")
}
