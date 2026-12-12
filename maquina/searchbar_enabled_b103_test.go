package maquina

import (
	"math"
	"testing"
)

func habilitadoBuscadorB103(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// completarVistaGenericaB103 dota a la máquina del fixture B56
// de la vista genérica VistaPrueba observable (PCs 0x710x).
func completarVistaGenericaB103(m *Maquina) {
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

// tapBuscadorB103 hace began+ended en (160,38) cerrando el
// evento genérico entre fases y devuelve el PC tras ended.
func tapBuscadorB103(t *testing.T, m *Maquina) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", 160, 38)
	pcBegan := m.Registros.R[15]
	_ = pcBegan
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 38)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestSearchBarEnabledRoundTripB103: defecto TRUE (getter tras
// alloc a secas: alloc no crea la vista de la search bar y el
// getter no la crea tampoco, devuelve true), round-trip
// discriminante con basura ≠0 y flag por objeto sin contagio
// entre dos search bars en la misma máquina.
func TestSearchBarEnabledRoundTripB103(t *testing.T) {
	m, objA, _ := crearBuscadorB56(t, true, true)
	// Segunda search bar en la misma máquina (alloc+init por dispatch).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	objB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(280))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
	enviarMensajeHLE(t, m, objB, "initWithFrame:", math.Float32bits(20), math.Float32bits(100), scratch)
	m.HLE.Vistas[objB].Padre = 0x8000
	m.HLE.Vistas[objB].Visible = true
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, objB)

	if !habilitadoBuscadorB103(t, m, objA) || !habilitadoBuscadorB103(t, m, objB) {
		t.Fatal("defecto: alguna search bar nace deshabilitada, esperado true en ambas")
	}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("precondición: alloc ya creó la vista de la search bar (debe ser perezosa)")
	}
	if !habilitadoBuscadorB103(t, m, soloAlloc) {
		t.Fatal("getter tras alloc a secas=false, esperado true por defecto")
	}
	if _, ok := m.HLE.Vistas[soloAlloc]; ok {
		t.Fatal("el getter creó la vista de la search bar (debe ser solo lectura)")
	}

	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoBuscadorB103(t, m, objA) || !m.HLE.Vistas[objA].BuscadorDeshabilitado {
		t.Fatal("tras setEnabled:0 sigue habilitada por getter/modelo")
	}
	if !habilitadoBuscadorB103(t, m, objB) {
		t.Fatal("contagio: la otra search bar se deshabilitó con esta")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoBuscadorB103(t, m, objA) {
		t.Fatal("basura ≠0 no reactivó la search bar (esperado true como B70/B89/B91/B93/B95/B97/B99/B101)")
	}
	enviarMensajeHLE(t, m, objA, "setEnabled:", 0, 0, 0)
	if habilitadoBuscadorB103(t, m, objA) || !habilitadoBuscadorB103(t, m, objB) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (A false, B true)")
	}
	t.Logf("searchbar-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio")
}

// TestSearchBarEnabledDeshabilitadoB103: con false, el tap
// completo no gana foco/edición (este modelo no tiene foco por
// tap: ambos estados caen a la genérica —declarado—) y la
// edición por insertText:/deleteBackward: no cambia el texto
// (getter antes/después) ni dispara el delegate (delta 0), con
// continuación normal observable (0x7102/0x7100). Rehabilitar
// restaura la edición con dispatch exactamente una vez.
func TestSearchBarEnabledDeshabilitadoB103(t *testing.T) {
	m, obj, _ := crearBuscadorB56(t, true, true)
	completarVistaGenericaB103(m)
	enviarMensajeHLE(t, m, obj, "setText:", nsTextoB28(t, m, "Hola", 0x9200), 0, 0)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)

	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 160, 38)
	if pc := m.Registros.R[15]; pc != 0x7102 {
		t.Fatalf("began deshabilitada: PC=0x%X, esperado continuación normal 0x7102 sin captura", pc)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 38)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended deshabilitada: PC=0x%X, esperado continuación normal 0x7100 sin su IMP", pc)
	}
	cerrarEventoPanB27(m)
	if got := textoGetterB56(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras tap deshabilitada=%q, esperado «Hola» inalterado", got)
	}
	// Edición por runas deshabilitado: ni inserta ni borra ni avisa.
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if m.Registros.R[15] == impBuscadorB56 || m.EventoActivo {
		t.Fatalf("insertText: deshabilitado disparó el delegate: PC=0x%X evento=%v", m.Registros.R[15], m.EventoActivo)
	}
	if got := textoGetterB56(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras insertText: deshabilitado=%q, esperado «Hola» sin edición", got)
	}
	enviarMensajeHLE(t, m, obj, "deleteBackward:", 0, 0, 0)
	if m.Registros.R[15] == impBuscadorB56 || m.EventoActivo {
		t.Fatalf("deleteBackward: deshabilitado disparó el delegate: PC=0x%X evento=%v", m.Registros.R[15], m.EventoActivo)
	}
	if got := textoGetterB56(t, m, obj); got != "Hola" {
		t.Fatalf("texto tras deleteBackward: deshabilitado=%q, esperado «Hola» sin edición", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitada: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}

	// Rehabilitar: la edición vuelve con dispatch exactamente una vez.
	enviarMensajeHLE(t, m, obj, "setEnabled:", 1, 0, 0)
	eventos1 := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9300), 0, 0)
	if got := leerDelegadoB56(t, m, "insertText: rehabilitada"); got != "Hola!" {
		t.Fatalf("delegate tras rehabilitar: texto en callback=%q, esperado «Hola!»", got)
	}
	if got := textoGetterB56(t, m, obj); got != "Hola!" {
		t.Fatalf("texto tras rehabilitar=%q, esperado «Hola!»", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("rehabilitada: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	t.Logf("searchbar-enabled-servicio: deshabilitado sin edición ni dispatch; rehabilitado una vez")
}

// TestSearchBarEnabledMitadVecinoB103: disable a mitad de gesto
// (began habilitado → setEnabled:0 → ended + intento de edición)
// sin edición ni dispatch, tap posterior tampoco hasta
// rehabilitar; y una search bar deshabilitada SUPERPUESTA sobre
// un botón habilitado no lo bloquea (su IMP despacha con delta 1).
func TestSearchBarEnabledMitadVecinoB103(t *testing.T) {
	m, obj, _ := crearBuscadorB56(t, true, true)
	completarVistaGenericaB103(m)
	enviarMensajeHLE(t, m, obj, "setText:", nsTextoB28(t, m, "Hola", 0x9200), 0, 0)
	enviarPanB27(t, m, "began", 160, 38)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, obj, "setEnabled:", 0, 0, 0)
	eventos0 := m.HLE.EventosBucle
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if m.Registros.R[15] == impBuscadorB56 || m.EventoActivo {
		t.Fatalf("mitad: insertText: tras disable disparó: PC=0x%X evento=%v", m.Registros.R[15], m.EventoActivo)
	}
	enviarPanB27(t, m, "ended", 160, 38)
	if pc := m.Registros.R[15]; pc != 0x7100 {
		t.Fatalf("ended tras disable a mitad: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	cerrarEventoPanB27(m)
	if got := textoGetterB56(t, m, obj); got != "Hola" {
		t.Fatalf("mitad de gesto: texto=%q, esperado «Hola» sin edición", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mitad de gesto: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	// Tap posterior deshabilitado: tampoco edita ni despacha.
	if pc := tapBuscadorB103(t, m); pc != 0x7100 {
		t.Fatalf("tap posterior deshabilitado: PC=0x%X, esperado 0x7100 sin su IMP", pc)
	}
	enviarMensajeHLE(t, m, obj, "insertText:", nsTextoB28(t, m, "?", 0x9300), 0, 0)
	if got := textoGetterB56(t, m, obj); got != "Hola" {
		t.Fatalf("tap posterior: texto=%q, esperado «Hola» inalterado", got)
	}

	// Superpuesta deshabilitada sobre botón habilitado (mismo
	// rect (20,20,280,36)): el botón despacha igual debajo.
	enviarMensajeHLE(t, m, 0x6001, "buttonWithType:", 0, 0, 0)
	btn := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(280))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
	enviarMensajeHLE(t, m, btn, "setFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Clases[0x6007] = "DelegadoBotonLocal"
	m.HLE.Metodos["DelegadoBotonLocal"] = map[string]uint32{"accionBoton:": impBotonAB91}
	enviarMensajeHLE(t, m, 0x6007, "alloc", 0, 0, 0)
	delegBtn := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9380, "accionBoton:")
	enviarMensajeHLE(t, m, btn, "addTarget:action:forControlEvents:", delegBtn, 0x9380, 0)
	eventos1 := m.HLE.EventosBucle
	if pc := tapBuscadorB103(t, m); pc != impBotonAB91 {
		t.Fatalf("superpuesta deshabilitada bloqueó al botón: PC=0x%X, esperado IMP botón 0x%X", pc, impBotonAB91)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("botón bajo superpuesta: delta EventosBucle=%d, esperado exactamente 1 (solo el botón)", delta)
	}
	if got := textoGetterB56(t, m, obj); got != "Hola" {
		t.Fatalf("texto de la superpuesta deshabilitada=%q, esperado «Hola» inalterado", got)
	}
	t.Logf("searchbar-enabled-mitad-vecino: mitad sin edición ni dispatch y superpuesta no bloquea al botón")
}
