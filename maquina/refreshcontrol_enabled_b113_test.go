package maquina

import (
	"math"
	"testing"
)

func habilitadoRefrescoB113(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// completarVistaGenericaB113 dota a la máquina del fixture B74
// de la vista genérica VistaPrueba observable (PCs 0x710x).
func completarVistaGenericaB113(m *Maquina) {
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

// tapRefrescoB113 hace began+ended en (120,38) cerrando el
// evento genérico entre fases y devuelve el PC tras ended.
// Fixture B74: rect (20,20,200,36).
func tapRefrescoB113(t *testing.T, m *Maquina) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", 120, 38)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 120, 38)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestRefreshEnabledRoundTripB113: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista del refresh —ese caso
// solo crea recognizers/botón/stepper— y obtenerVista no le
// fija defectos propios, así que vale por valor cero y el
// getter no la crea tampoco), isRefreshing false por defecto
// en ambos, round-trip con basura ≠0 y flag por objeto sin
// contagio entre dos refresh controls en la misma máquina.
func TestRefreshEnabledRoundTripB113(t *testing.T) {
	m, objA := crearRefreshB74(t, true)
	// Segundo refresh en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	objB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
	enviarMensajeHLE(t, m, objB, "initWithFrame:", math.Float32bits(20), math.Float32bits(80), scratch)
	m.HLE.Vistas[objB].Padre = 0x8000
	m.HLE.Vistas[objB].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, objB)

	if !habilitadoRefrescoB113(t, m, objA) || !habilitadoRefrescoB113(t, m, objB) {
		t.Fatal("defecto: algún refresh nace deshabilitado, esperado true en ambos")
	}
	if refrescandoB74(t, m, objA) || refrescandoB74(t, m, objB) {
		t.Fatal("isRefreshing por defecto=true en algún refresh, esperado false en ambos")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista del refresh (debe ser perezosa)")
	}
	if !habilitadoRefrescoB113(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista del refresh (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoRefrescoB113(t, m, objA) || !m.HLE.Vistas[objA].RefrescoDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoRefrescoB113(t, m, objB) {
		t.Fatal("contagio: el otro refresh se deshabilitó con este")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoRefrescoB113(t, m, objA) {
		t.Fatal("basura ≠0 no reactivó el refresh (esperado true como B70/B89/B91/B93/B95/B97/B99/B101/B103/B105/B107/B109/B111)")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoRefrescoB113(t, m, objA) || !habilitadoRefrescoB113(t, m, objB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("refresh-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestRefreshEnabledDeshabilitadoB113: la superficie B74 cubre
// beginRefreshing/endRefreshing/isRefreshing programáticos y
// el título como NSString (sin gesto de scroll —fuera de
// alcance declarado en B74—, sin campo delegado ni ramas
// setDelegate:/addTarget: para esta clase: ningún evento que
// despachar hoy). Con false beginRefreshing NO inicia
// (isRefreshing por getter inalterado tras el intento) y el
// tap no interactúa en ningún estado (genérica 0x7102/0x7100),
// todo con delta EventosBucle 0. Lo programático de
// configuración sigue: setAttributedTitle: fija el título
// deshabilitado (getter attributedTitle, declarado) y
// endRefreshing para siempre deshabilitado (declarado).
// Rehabilitar con setEnabled:1 restaura el inicio con efecto
// exactamente una vez observable (isRefreshing true por getter).
func TestRefreshEnabledDeshabilitadoB113(t *testing.T) {
	m, obj := crearRefreshB74(t, true)
	completarVistaGenericaB113(m)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 120, 38)
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitado: PC=0x%X, esperado continuación normal 0x7102 (sin gesto modelado para esta clase)", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 120, 38)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended deshabilitado: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if refrescandoB74(t, m, obj) {
		t.Fatal("isRefreshing tras tap deshabilitado=true, esperado false inalterado")
	}
	// beginRefreshing deshabilitado: no inicia.
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("beginRefreshing deshabilitado abrió evento (sin delegate modelado)")
	}
	if refrescandoB74(t, m, obj) || m.HLE.Vistas[obj].Refrescando {
		t.Fatal("beginRefreshing deshabilitado inició el refresco (getter/modelo)")
	}
	// El título programático sigue deshabilitado (declarado).
	nsTitulo := nsTextoB28(t, m, "Aires", 0x9200)
	enviarMensajeHLE(t, m, obj, "setAttributedTitle:", nsTitulo, 0, 0)
	if got := tituloPtrB74(t, m, obj); got != nsTitulo {
		t.Fatalf("attributedTitle tras set deshabilitado=0x%X, esperado 0x%X fijado (programático no bloqueado)", got, nsTitulo)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Rehabilitar: el inicio vuelve con efecto exactamente una vez.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0)
	if !refrescandoB74(t, m, obj) || !m.HLE.Vistas[obj].Refrescando {
		t.Fatal("beginRefreshing rehabilitado no inició (getter/modelo false)")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("rehabilitado: delta EventosBucle=%d, esperado 0 (esta superficie no despacha eventos hoy, declarado)", delta)
	}
	// endRefreshing para siempre, también deshabilitado (declarado):
	// se deshabilita con el refresco en curso y se para igualmente.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, obj, "endRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, obj) {
		t.Fatal("endRefreshing deshabilitado no paró el refresco en curso (getter true)")
	}
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, obj) {
		t.Fatal("beginRefreshing tras end deshabilitado reinició (getter true, esperado false)")
	}
	// El tap rehabilitado tampoco interactúa (sin gesto modelado).
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	if pc := tapRefrescoB113(t, m); pc != 0x7100 {
		t.Fatalf("tap rehabilitado: PC=0x%X, esperado 0x7100 genérica (el tap no interactúa en ningún estado)", pc)
	}
	if refrescandoB74(t, m, obj) {
		t.Fatal("isRefreshing tras tap rehabilitado=true, esperado false (tap sin efecto)")
	}
	t.Logf("refresh-enabled-servicio: deshabilitado sin inicio ni dispatch; rehabilitado inicia una vez y end para siempre")
}

// TestRefreshEnabledMitadVecinoB113: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended + intento de begin)
// sin inicio ni dispatch, tap posterior tampoco hasta
// rehabilitar (que restaura una vez); y un refresh deshabilitado
// SUPERPUESTO sobre un botón habilitado (mismo rect) NO lo
// bloquea (su IMP despacha con delta total == 1, solo el botón)
// y su estado queda intacto.
func TestRefreshEnabledMitadVecinoB113(t *testing.T) {
	m, obj := crearRefreshB74(t, true)
	completarVistaGenericaB113(m)
	enviarPanB27(t, m, "began", 120, 38)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("mitad: beginRefreshing tras disable abrió evento")
	}
	enviarPanB27(t, m, "ended", 120, 38)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if refrescandoB74(t, m, obj) {
		t.Fatal("mitad de gesto: isRefreshing=true, esperado false sin inicio tras disable")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	// Tap posterior deshabilitado: tampoco inicia.
	if pc := tapRefrescoB113(t, m); pc != 0x7100 {
		t.Fatalf("tap posterior deshabilitado: PC=0x%X, esperado 0x7100 genérica", pc)
	}
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, obj) {
		t.Fatal("tap posterior: isRefreshing=true, esperado false sin inicio")
	}
	// Rehabilitar tras la mitad: el inicio vuelve una vez.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	enviarMensajeHLE(t, m, obj, "beginRefreshing", 0, 0, 0)
	if !refrescandoB74(t, m, obj) {
		t.Fatal("rehabilitado tras mitad: isRefreshing=false, esperado true (un solo inicio)")
	}
	enviarMensajeHLE(t, m, obj, "endRefreshing", 0, 0, 0)

	// Superpuesto deshabilitado sobre botón habilitado (mismo
	// rect (20,20,200,36)): el botón despacha igual debajo.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
	btn := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
	enviarMensajeHLE(t, m, btn, "setFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Clases[0x6007] = "DelegadoBotonLocal"
	m.HLE.Metodos["DelegadoBotonLocal"] = map[string]uint32{"accionBoton:": impBotonAB91}
	enviarMensajeHLE(t, m, 0x6007, "alloc", 0, 0, 0)
	delegBtn := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9400, "accionBoton:")
	enviarMensajeHLE(t, m, btn, "addTarget:action:forControlEvents:", delegBtn, 0x9400, 0)
	eventos1 := m.HLE.EventosBucle
	if pc := tapRefrescoB113(t, m); pc != impBotonAB91 {
		t.Fatalf("superpuesto deshabilitado bloqueó al botón: PC=0x%X, esperado IMP botón 0x%X", pc, impBotonAB91)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("botón bajo superpuesta: delta EventosBucle=%d, esperado exactamente 1 (solo el botón)", delta)
	}
	if refrescandoB74(t, m, obj) {
		t.Fatal("estado del superpuesto deshabilitado=true, esperado false intacto")
	}
	t.Logf("refresh-enabled-mitad-vecino: mitad sin inicio ni dispatch y superpuesto no bloquea al botón")
}
