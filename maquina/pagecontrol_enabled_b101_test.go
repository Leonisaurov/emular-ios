package maquina

import (
	"math"
	"testing"
)

func habilitadoPaginaB101(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// tapPaginaB101 hace began+ended en (x,38) cerrando el evento
// genérico del began entre fases y devuelve el PC tras ended.
// Fixture B66: rect (20,20,200,36); izq x<120, der x>=120.
func tapPaginaB101(t *testing.T, m *Maquina, x float32) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", x, 38)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, 38)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestPageControlEnabledRoundTripB101: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista del page control y el
// getter no la crea tampoco, devuelve true), round-trip
// discriminante con basura ≠0 y flag por objeto sin contagio
// entre dos page controls en la misma máquina.
func TestPageControlEnabledRoundTripB101(t *testing.T) {
	m, pagA := crearPaginaB66(t, true)
	// Segundo page control en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	pagB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
	enviarMensajeHLE(t, m, pagB, "initWithFrame:", math.Float32bits(20), math.Float32bits(100), scratch)
	m.HLE.Vistas[pagB].Padre = 0x8000
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, pagB)

	if !habilitadoPaginaB101(t, m, pagA) || !habilitadoPaginaB101(t, m, pagB) {
		t.Fatal("defecto: algún page control nace deshabilitado, esperado true en ambos")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del page control (debe ser perezosa)")
	}
	if !habilitadoPaginaB101(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del page control (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, pagA, "setEnabled:", 0, 0, 0)
	if habilitadoPaginaB101(t, m, pagA) || !m.HLE.Vistas[pagA].PaginaDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoPaginaB101(t, m, pagB) {
		t.Fatal("contagio: el otro page control se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, pagA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoPaginaB101(t, m, pagA) {
		t.Fatal("basura ≠0 no reactivó el page control (esperado true como B70/B89/B91/B93/B95/B97/B99)")
	}
	enviarMensajeHLE(t, m, pagA, "setEnabled:", 0, 0, 0)
	if habilitadoPaginaB101(t, m, pagA) || !habilitadoPaginaB101(t, m, pagB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("page-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestPageControlEnabledDeshabilitadoMitadesB101: con false, taps
// completos en AMBAS mitades no capturan, no cambian currentPage
// (getter antes/después y también intermedio tras la mitad +)
// ni despachan valueChanged (delta 0), con continuación normal
// observable (vista genérica 0x7102/0x7101/0x7100 por fases).
func TestPageControlEnabledDeshabilitadoMitadesB101(t *testing.T) {
	m, pagObj := crearPaginaB66(t, true)
	fijarPaginasB66(t, m, pagObj, 5)
	fijarActualB66(t, m, pagObj, 2)
	enviarMensajeHLE(t, m, pagObj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	// Mitad derecha (x=170): began sin captura a la genérica.
	enviarPanB27(t, m, "began", 170, 38)
	if m.paginaActivo {
		t.Fatal("began en mitad + deshabilitada capturó el page control")
	}
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitada: PC=0x%X, esperado continuación normal 0x7102", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 170, 38)
	if pc := m.Registros.R[15]; pc != 0x7101 {
		t.Fatalf("moved deshabilitada: PC=0x%X, esperado continuación normal 0x7101", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 170, 38)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended der deshabilitada: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	cerrarEventoPanB27(m)
	if got := actualB66(t, m, pagObj); got != 2 {
		t.Fatalf("tras mitad + deshabilitada: currentPage=%d, esperado 2 inalterado (intermedio)", got)
	}
	// Mitad izquierda (x=70): igual de sin-cambio.
	if pc := tapPaginaB101(t, m, 70); pc != 0x7100 {
		t.Fatalf("tap izq deshabilitada: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	if got := actualB66(t, m, pagObj); got != 2 {
		t.Fatalf("tras mitad − deshabilitada: currentPage=%d, esperado 2 inalterado", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("taps deshabilitados: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	t.Logf("page-enabled-deshabilitado: ambas mitades sin cambio ni dispatch, continuación normal")
}

// TestPageControlEnabledRehabilitadoMitadesB101: rehabilitar con
// setEnabled:1 restaura el cambio ± con dispatch exactamente
// una vez por tap en CADA mitad (delta EventosBucle == 1 por tap).
func TestPageControlEnabledRehabilitadoMitadesB101(t *testing.T) {
	m, pagObj := crearPaginaB66(t, true)
	fijarPaginasB66(t, m, pagObj, 5)
	fijarActualB66(t, m, pagObj, 2)
	enviarMensajeHLE(t, m, pagObj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, pagObj, "setEnabled:", 1, 0, 0)

	eventos0 := m.HLE.EventosBucle
	if pc := tapPaginaB101(t, m, 170); pc != impValorPaginasB66 {
		t.Fatalf("rehabilitado der: PC=0x%X, esperado IMP valueChanged 0x%X capturado una vez", pc, impValorPaginasB66)
	}
	if got := actualB66(t, m, pagObj); got != 3 {
		t.Fatalf("rehabilitado der: currentPage=%d, esperado 3 (+1)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("rehabilitado der: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	eventos1 := m.HLE.EventosBucle
	if pc := tapPaginaB101(t, m, 70); pc != impValorPaginasB66 {
		t.Fatalf("rehabilitado izq: PC=0x%X, esperado IMP valueChanged 0x%X capturado una vez", pc, impValorPaginasB66)
	}
	if got := actualB66(t, m, pagObj); got != 2 {
		t.Fatalf("rehabilitado izq: currentPage=%d, esperado 2 (-1)", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("rehabilitado izq: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	t.Logf("page-enabled-rehabilitado: ± restauran con dispatch exactamente una vez por tap")
}

// TestPageControlEnabledMitadVecinoB101: disable a mitad de
// gesto (began habilitado → setEnabled:0 → ended) sin cambio de
// página ni dispatch, tap posterior tampoco hasta rehabilitar;
// y un page control deshabilitado SUPERPUESTO encima (objeto
// mayor) no bloquea al habilitado debajo.
func TestPageControlEnabledMitadVecinoB101(t *testing.T) {
	m, pagObj := crearPaginaB66(t, true)
	fijarPaginasB66(t, m, pagObj, 5)
	fijarActualB66(t, m, pagObj, 2)
	enviarPanB27(t, m, "began", 170, 38)
	if !m.paginaActivo || m.paginaObj != pagObj {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el page control capturado", m.paginaActivo, m.paginaObj)
	}
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, pagObj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 170, 38)
	if pc := m.Registros.R[15]; pc == impValorPaginasB66 {
		t.Fatalf("ended tras disable a mitad despachó: PC=0x%X, esperado sin dispatch", pc)
	}
	cerrarEventoPanB27(m)
	if got := actualB66(t, m, pagObj); got != 2 {
		t.Fatalf("mitad de gesto: currentPage=%d, esperado 2 sin cambio tras disable", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if m.paginaActivo {
		t.Fatal("mitad de gesto: la captura no se limpió tras el ended")
	}
	if pc := tapPaginaB101(t, m, 170); pc == impValorPaginasB66 {
		t.Fatalf("tap posterior deshabilitado despachó: PC=0x%X", pc)
	}
	enviarMensajeHLE(t, m, pagObj, "setEnabled:", 1, 0, 0)
	if pc := tapPaginaB101(t, m, 170); pc != impValorPaginasB66 {
		t.Fatalf("rehabilitado tras mitad: PC=0x%X, esperado IMP 0x%X", pc, impValorPaginasB66)
	}

	// Superpuesto deshabilitado encima (mismo rect, objeto
	// mayor): el tap va al habilitado debajo (candidato lo salta).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	encima := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
	enviarMensajeHLE(t, m, encima, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[encima].Padre = 0x8000
	m.HLE.Vistas[encima].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, encima)
	fijarPaginasB66(t, m, encima, 5)
	fijarActualB66(t, m, encima, 1)
	enviarMensajeHLE(t, m, encima, "setEnabled:", 0, 0, 0)
	antes := actualB66(t, m, pagObj)
	enviarPanB27(t, m, "began", 170, 38)
	if m.paginaObj != pagObj {
		t.Fatalf("superpuesto deshabilitado capturó: obj=0x%X, esperado el page control habilitado 0x%X debajo", m.paginaObj, pagObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 170, 38)
	cerrarEventoPanB27(m)
	if got := actualB66(t, m, pagObj); got != antes+1 {
		t.Fatalf("tap con superpuesto deshabilitado: página debajo=%d, esperado %d (+1)", got, antes+1)
	}
	if got := actualB66(t, m, encima); got != 1 {
		t.Fatalf("página del superpuesto deshabilitado=%d, esperado 1 inalterada", got)
	}
	t.Logf("page-enabled-mitad-vecino: mitad sin cambio ni dispatch y superpuesto no bloquea")
}
