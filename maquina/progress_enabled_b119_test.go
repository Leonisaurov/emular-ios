package maquina

import (
	"math"
	"testing"
)

func habilitadoProgresoB119(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// completarVistaGenericaB119 dota a la máquina del fixture B51
// de la vista genérica VistaPrueba observable (PCs 0x710x).
func completarVistaGenericaB119(m *Maquina) {
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:":     0x7100,
		"touchesMoved:withEvent:":     0x7101,
		"touchesBegan:withEvent:":     0x7102,
		"touchesCancelled:withEvent:": 0x7103,
	}
}

// tapProgresoB119 hace began+ended en (120,30) cerrando el
// evento genérico entre fases y devuelve el PC tras ended.
// Fixture B51: rect (20,20,200,20).
func tapProgresoB119(t *testing.T, m *Maquina) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", 120, 30)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 120, 30)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestProgressEnabledRoundTripB119: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista del progress —ese caso
// solo crea recognizers/botón/stepper— y obtenerVista no le
// fija defectos propios, así que vale por valor cero y el
// getter no la crea tampoco), progreso por defecto 0 en ambos,
// round-trip con basura ≠0 y flag por objeto sin contagio
// entre dos progress views en la misma máquina.
func TestProgressEnabledRoundTripB119(t *testing.T) {
	m, objA := crearProgressB51(t, true)
	// Segundo progress en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	objB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(20))
	enviarMensajeHLE(t, m, objB, "initWithFrame:", math.Float32bits(20), math.Float32bits(60), scratch)
	m.HLE.Vistas[objB].Padre = 0x8000
	m.HLE.Vistas[objB].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, objB)

	if !habilitadoProgresoB119(t, m, objA) || !habilitadoProgresoB119(t, m, objB) {
		t.Fatal("defecto: algún progress nace deshabilitado, esperado true en ambos")
	}
	if got := progresoB51(t, m, objA); got != 0 {
		t.Fatalf("progreso por defecto A=%v, esperado 0", got)
	}
	if got := progresoB51(t, m, objB); got != 0 {
		t.Fatalf("progreso por defecto B=%v, esperado 0", got)
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del progress (debe ser perezosa)")
	}
	if !habilitadoProgresoB119(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del progress (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoProgresoB119(t, m, objA) || !m.HLE.Vistas[objA].ProgresoDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoProgresoB119(t, m, objB) {
		t.Fatal("contagio: el otro progress se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoProgresoB119(t, m, objA) {
		t.Fatal("basura ≠0 no reactivó el progress (esperado true como B70/B89/B91/B93/B95/B97/B99/B101/B103/B105/B107/B109/B111/B113)")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoProgresoB119(t, m, objA) || !habilitadoProgresoB119(t, m, objB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("progress-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestProgressEnabledDeshabilitadoB119: la superficie B51 cubre
// SOLO setProgress:animated:/progress (sin candidato de
// gestos, sin campo delegado y sin ramas setDelegate:/addTarget:
// para esta clase —«sin target/action ni eventos» ya en el
// comentario B51—). El setter es el único camino de mutación
// modelado: con false NO muta (getter progress inalterado tras
// cada intento, leído por dispatch real; patrón B111 fijado
// como hecho de ESTE modelo, sin afirmar semántica UIKit
// general para vistas no interactivas) y el tap no la muta en
// ningún estado (genérica 0x7102/0x7100), todo con delta
// EventosBucle 0 y sin evento abierto. Rehabilitar restaura
// el setter con efecto exactamente una vez, clamp incluido
// (2.0 ⇒ 1.0 exacto; 0.5 ⇒ 0.5 exacto).
func TestProgressEnabledDeshabilitadoB119(t *testing.T) {
	m, obj := crearProgressB51(t, true)
	completarVistaGenericaB119(m)
	fijarProgresoB51(t, m, obj, 0.25, 1)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 120, 30)
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitado: PC=0x%X, esperado continuación normal 0x7102 (sin gesto modelado para esta clase)", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 120, 30)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended deshabilitado: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if got := progresoB51(t, m, obj); got != 0.25 {
		t.Fatalf("progreso tras tap deshabilitado=%v, esperado 0,25 inalterado", got)
	}
	// Setter deshabilitado: ni valor normal ni clamp mutan.
	fijarProgresoB51(t, m, obj, 0.75, 0)
	if m.EventoActivo {
		t.Fatal("setProgress deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := progresoB51(t, m, obj); got != 0.25 {
		t.Fatalf("progreso tras setter deshabilitado=%v, esperado 0,25 sin mutación", got)
	}
	fijarProgresoB51(t, m, obj, 2.0, 1)
	if got := progresoB51(t, m, obj); got != 0.25 {
		t.Fatalf("progreso tras setter 2.0 deshabilitado=%v, esperado 0,25 sin mutación (ni clamp)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Rehabilitar: el setter vuelve con efecto una vez, clamp incluido.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	fijarProgresoB51(t, m, obj, 2.0, 1)
	if got := progresoB51(t, m, obj); got != 1.0 {
		t.Fatalf("progreso tras setter 2.0 rehabilitado=%v, esperado 1,0 exacto (clamp, una sola fijación)", got)
	}
	fijarProgresoB51(t, m, obj, 0.5, 0)
	if got := progresoB51(t, m, obj); got != 0.5 {
		t.Fatalf("progreso tras setter 0.5 rehabilitado=%v, esperado 0,5 exacto (una sola fijación)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("rehabilitado: delta EventosBucle=%d, esperado 0 (esta superficie no despacha eventos hoy, declarado)", delta)
	}
	// El tap rehabilitado tampoco muta (sin gesto modelado).
	if pc := tapProgresoB119(t, m); pc != 0x7100 {
		t.Fatalf("tap rehabilitado: PC=0x%X, esperado 0x7100 genérica (el tap no interactúa en ningún estado)", pc)
	}
	if got := progresoB51(t, m, obj); got != 0.5 {
		t.Fatalf("progreso tras tap rehabilitado=%v, esperado 0,5 inalterado", got)
	}
	t.Logf("progress-enabled-servicio: deshabilitado sin mutacion ni dispatch; rehabilitado con clamp una vez")
}

// TestProgressEnabledMitadVecinoB119: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended + intento de setter;
// el began es genérico —sin candidato en esta clase, límite
// honesto declarado abajo—) sin mutación ni dispatch, tap
// posterior tampoco hasta rehabilitar (que restaura una vez,
// clamp incluido); y un progress deshabilitado SUPERPUESTO
// sobre un botón habilitado (mismo rect) NO lo bloquea (su IMP
// despacha con delta total == 1, solo el botón) y su valor
// queda intacto.
func TestProgressEnabledMitadVecinoB119(t *testing.T) {
	m, obj := crearProgressB51(t, true)
	completarVistaGenericaB119(m)
	fijarProgresoB51(t, m, obj, 0.25, 1)
	enviarPanB27(t, m, "began", 120, 30)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	fijarProgresoB51(t, m, obj, 0.75, 0)
	if m.EventoActivo {
		t.Fatal("mitad: setter tras disable abrió evento")
	}
	enviarPanB27(t, m, "ended", 120, 30)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if got := progresoB51(t, m, obj); got != 0.25 {
		t.Fatalf("mitad de gesto: progreso=%v, esperado 0,25 sin mutación", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	// Tap posterior deshabilitado: tampoco muta vía setter.
	if pc := tapProgresoB119(t, m); pc != 0x7100 {
		t.Fatalf("tap posterior deshabilitado: PC=0x%X, esperado 0x7100 genérica", pc)
	}
	fijarProgresoB51(t, m, obj, 0.75, 0)
	if got := progresoB51(t, m, obj); got != 0.25 {
		t.Fatalf("tap posterior: progreso=%v, esperado 0,25 inalterado", got)
	}
	// Rehabilitar tras la mitad: el setter vuelve una vez, con clamp.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	fijarProgresoB51(t, m, obj, 2.0, 1)
	if got := progresoB51(t, m, obj); got != 1.0 {
		t.Fatalf("rehabilitado tras mitad: progreso=%v, esperado 1,0 exacto (clamp, una sola fijación)", got)
	}

	// Superpuesto deshabilitado sobre botón habilitado (mismo
	// rect (20,20,200,20)): el botón despacha igual debajo.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
	btn := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(20))
	enviarMensajeHLE(t, m, btn, "setFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Clases[0x6007] = "DelegadoBotonLocal"
	m.HLE.Metodos["DelegadoBotonLocal"] = map[string]uint32{"accionBoton:": impBotonAB91}
	enviarMensajeHLE(t, m, 0x6007, "alloc", 0, 0, 0)
	delegBtn := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9400, "accionBoton:")
	enviarMensajeHLE(t, m, btn, "addTarget:action:forControlEvents:", delegBtn, 0x9400, 0)
	eventos1 := m.HLE.EventosBucle
	if pc := tapProgresoB119(t, m); pc != impBotonAB91 {
		t.Fatalf("superpuesto deshabilitado bloqueó al botón: PC=0x%X, esperado IMP botón 0x%X", pc, impBotonAB91)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("botón bajo superpuesta: delta EventosBucle=%d, esperado exactamente 1 (solo el botón)", delta)
	}
	if got := progresoB51(t, m, obj); got != 1.0 {
		t.Fatalf("progreso del superpuesto deshabilitado=%v, esperado 1,0 intacto", got)
	}
	t.Logf("progress-enabled-mitad-vecino: mitad sin mutacion ni dispatch y superpuesto no bloquea al boton")
}
