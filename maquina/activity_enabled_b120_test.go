package maquina

import (
	"math"
	"testing"
)

func habilitadoIndicadorB120(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// completarVistaGenericaB120 dota a la máquina del fixture B53
// de la vista genérica VistaPrueba observable (PCs 0x710x).
func completarVistaGenericaB120(m *Maquina) {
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

// tapIndicadorB120 hace began+ended en (60,60) cerrando el
// evento genérico entre fases y devuelve el PC tras ended.
// Fixture B53: rect (20,20,80,80).
func tapIndicadorB120(t *testing.T, m *Maquina) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", 60, 60)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 60, 60)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestIndicatorEnabledRoundTripB120: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista del indicador —ese caso
// solo crea recognizers/botón/stepper— y el getter no la crea
// tampoco, devuelve true), isAnimating false y
// hidesWhenStopped true por defecto en ambos (defecto propio
// de obtenerVista en esta clase, B53), round-trip con basura
// ≠0 y flag por objeto sin contagio entre dos indicadores.
func TestIndicatorEnabledRoundTripB120(t *testing.T) {
	m, objA := crearIndicadorB53(t, true)
	// Segundo indicador en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	objB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(80))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(80))
	enviarMensajeHLE(t, m, objB, "initWithFrame:", math.Float32bits(20), math.Float32bits(120), scratch)
	m.HLE.Vistas[objB].Padre = 0x8000
	m.HLE.Vistas[objB].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, objB)

	if !habilitadoIndicadorB120(t, m, objA) || !habilitadoIndicadorB120(t, m, objB) {
		t.Fatal("defecto: algún indicador nace deshabilitado, esperado true en ambos")
	}
	if animandoB53(t, m, objA) || animandoB53(t, m, objB) {
		t.Fatal("isAnimating por defecto=true en algún indicador, esperado false en ambos")
	}
	if !ocultaAlPararB53(t, m, objA) || !ocultaAlPararB53(t, m, objB) {
		t.Fatal("hidesWhenStopped por defecto=false en algún indicador, esperado true en ambos (defecto propio B53)")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del indicador (debe ser perezosa)")
	}
	if !habilitadoIndicadorB120(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del indicador (debe ser solo lectura)")
	}
	if !ocultaAlPararB53(t, m, soloAlloc) {
		t.Fatal("hidesWhenStopped sin vista=false, esperado true por defecto B53")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("hidesWhenStopped creó la vista del indicador")
	}

	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoIndicadorB120(t, m, objA) || !m.HLE.Vistas[objA].IndicadorDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoIndicadorB120(t, m, objB) {
		t.Fatal("contagio: el otro indicador se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoIndicadorB120(t, m, objA) {
		t.Fatal("basura ≠0 no reactivó el indicador (esperado true como B70/B89/B91/B93/B95/B97/B99/B101/B103/B105/B107/B109/B111/B113/B119)")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoIndicadorB120(t, m, objA) || !habilitadoIndicadorB120(t, m, objB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("indicator-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestIndicatorEnabledDeshabilitadoB120: la superficie B53 cubre
// startAnimating/stopAnimating/setAnimating:/isAnimating y
// setHidesWhenStopped:/hidesWhenStopped (sin candidato de
// gestos, sin campo delegado ni ramas setDelegate:/addTarget:
// para esta clase —«sin target/action ni eventos» ya en B53—).
// Con false el inicio NO anima (isAnimating por getter
// inalterado tras startAnimating y tras setAnimating:1, leído
// por dispatch real; patrón B111/B119 como hecho de ESTE
// modelo, sin afirmar semántica UIKit general) y el tap no la
// muta en ningún estado (genérica 0x7102/0x7100), todo con
// delta EventosBucle 0 y sin evento abierto. La configuración
// programática sigue deshabilitado (declarado y fijado):
// setHidesWhenStopped:0 fija el getter, stopAnimating y
// setAnimating:0 paran siempre. Rehabilitar restaura el
// inicio con efecto exactamente una vez observable.
func TestIndicatorEnabledDeshabilitadoB120(t *testing.T) {
	m, obj := crearIndicadorB53(t, true)
	completarVistaGenericaB120(m)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 60, 60)
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitado: PC=0x%X, esperado continuación normal 0x7102 (sin gesto modelado para esta clase)", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 60, 60)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended deshabilitado: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if animandoB53(t, m, obj) {
		t.Fatal("isAnimating tras tap deshabilitado=true, esperado false inalterado")
	}
	// Inicios deshabilitado: ni startAnimating ni setAnimating:1 animan.
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("startAnimating deshabilitado abrió evento (sin delegate modelado)")
	}
	if animandoB53(t, m, obj) || m.HLE.Vistas[obj].Animando {
		t.Fatal("startAnimating deshabilitado inició la animación (getter/modelo)")
	}
	enviarMensajeHLE(t, m, obj, "setAnimating:", 1, 0, 0)
	if animandoB53(t, m, obj) {
		t.Fatal("setAnimating:1 deshabilitado inició la animación (getter true)")
	}
	// La configuración programática sigue deshabilitado (declarado):
	// setHidesWhenStopped:0 fija el getter correspondiente.
	enviarMensajeHLE(t, m, obj, "setHidesWhenStopped:", 0, 0, 0)
	if ocultaAlPararB53(t, m, obj) {
		t.Fatal("setHidesWhenStopped:0 deshabilitado no fijó el getter, esperado false (config programática no bloqueada)")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Rehabilitar: el inicio vuelve con efecto exactamente una vez.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)
	if !animandoB53(t, m, obj) || !m.HLE.Vistas[obj].Animando {
		t.Fatal("startAnimating rehabilitado no inició (getter/modelo false)")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("rehabilitado: delta EventosBucle=%d, esperado 0 (esta superficie no despacha eventos hoy, declarado)", delta)
	}
	// Parar siempre funciona, también deshabilitado (declarado):
	// con la animación en curso se deshabilita y se para igual.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, obj, "stopAnimating", 0, 0, 0)
	if animandoB53(t, m, obj) {
		t.Fatal("stopAnimating deshabilitado no paró la animación en curso (getter true)")
	}
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)
	if animandoB53(t, m, obj) {
		t.Fatal("startAnimating tras stop deshabilitado reinició (getter true, esperado false)")
	}
	// Y setAnimating:0 deshabilitado también para (declarado):
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "setAnimating:", 1, 0, 0)
	if !animandoB53(t, m, obj) {
		t.Fatal("setAnimating:1 rehabilitado no inició (getter false)")
	}
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, obj, "setAnimating:", 0, 0, 0)
	if animandoB53(t, m, obj) {
		t.Fatal("setAnimating:0 deshabilitado no paró (getter true, esperado false)")
	}
	// El tap rehabilitado tampoco muta (sin gesto modelado).
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	if pc := tapIndicadorB120(t, m); pc != 0x7100 {
		t.Fatalf("tap rehabilitado: PC=0x%X, esperado 0x7100 genérica (el tap no interactúa en ningún estado)", pc)
	}
	if animandoB53(t, m, obj) {
		t.Fatal("isAnimating tras tap rehabilitado=true, esperado false (tap sin efecto)")
	}
	t.Logf("indicator-enabled-servicio: deshabilitado sin animar ni dispatch; rehabilitado inicia una vez y parar sigue")
}

// TestIndicatorEnabledMitadVecinoB120: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended + intento de inicio;
// el began es genérico —sin candidato en esta clase, límite
// honesto declarado abajo—) sin animación ni dispatch, tap
// posterior tampoco hasta rehabilitar (que restaura una vez);
// y un indicador deshabilitado SUPERPUESTO sobre un botón
// habilitado (mismo rect) NO lo bloquea (su IMP despacha con
// delta total == 1, solo el botón) y su estado queda intacto.
func TestIndicatorEnabledMitadVecinoB120(t *testing.T) {
	m, obj := crearIndicadorB53(t, true)
	completarVistaGenericaB120(m)
	enviarPanB27(t, m, "began", 60, 60)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("mitad: startAnimating tras disable abrió evento")
	}
	enviarPanB27(t, m, "ended", 60, 60)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if animandoB53(t, m, obj) {
		t.Fatal("mitad de gesto: isAnimating=true, esperado false sin inicio tras disable")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	// Tap posterior deshabilitado: tampoco inicia.
	if pc := tapIndicadorB120(t, m); pc != 0x7100 {
		t.Fatalf("tap posterior deshabilitado: PC=0x%X, esperado 0x7100 genérica", pc)
	}
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)
	if animandoB53(t, m, obj) {
		t.Fatal("tap posterior: isAnimating=true, esperado false sin inicio")
	}
	// Rehabilitar tras la mitad: el inicio vuelve una vez.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)
	if !animandoB53(t, m, obj) {
		t.Fatal("rehabilitado tras mitad: isAnimating=false, esperado true (un solo inicio)")
	}
	enviarMensajeHLE(t, m, obj, "stopAnimating", 0, 0, 0)

	// Superpuesto deshabilitado sobre botón habilitado (mismo
	// rect (20,20,80,80)): el botón despacha igual debajo.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
	btn := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(80))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(80))
	enviarMensajeHLE(t, m, btn, "setFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Clases[0x6007] = "DelegadoBotonLocal"
	m.HLE.Metodos["DelegadoBotonLocal"] = map[string]uint32{"accionBoton:": impBotonAB91}
	enviarMensajeHLE(t, m, 0x6007, "alloc", 0, 0, 0)
	delegBtn := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9400, "accionBoton:")
	enviarMensajeHLE(t, m, btn, "addTarget:action:forControlEvents:", delegBtn, 0x9400, 0)
	eventos1 := m.HLE.EventosBucle
	if pc := tapIndicadorB120(t, m); pc != impBotonAB91 {
		t.Fatalf("superpuesto deshabilitado bloqueó al botón: PC=0x%X, esperado IMP botón 0x%X", pc, impBotonAB91)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("botón bajo superpuesta: delta EventosBucle=%d, esperado exactamente 1 (solo el botón)", delta)
	}
	if animandoB53(t, m, obj) {
		t.Fatal("estado del superpuesto deshabilitado=true, esperado false intacto")
	}
	t.Logf("indicator-enabled-mitad-vecino: mitad sin animacion ni dispatch y superpuesto no bloquea al boton")
}
