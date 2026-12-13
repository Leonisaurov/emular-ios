package maquina

import (
	"testing"
)

// sinVentanaB136 declara la manipulación de fixture de esta
// tarea: tras montar por vía real, falsea los TRES campos que
// enviarToqueSelector consulta para promover/re-encolar
// (dyld.go:4711-4727): UIActiva=false, VistaObjeto=0 y
// VentanaVisible=false. Matiz B136-condición: producción
// nunca asigna literalmente `=false`/`=0` a esos campos
// (solo `=true` en IniciarUIKit/promoción/timer y
// makeKeyAndVisible pone la ventana visible a true), pero el
// cero TAMBIÉN llega por reset a cero del struct
// (reiniciarEstado pone m.HLE=nuevoEstadoHLE() en
// maquina.go:614, sin esos campos => false/0; y B131
// maquina.go:673 colaToques=nil cierra ya la vía
// Reiniciar+_exit de B130 —cola vacía y terminada=false tras
// reiniciar—). El estado de este test sigue siendo
// falseable a mano en el fixture, declarado, sin afirmar ese
// camino como producción. Con ventana NO visible, la entrega
// en terminada entra por la rama else de V5 y RE-ENCOLA el
// ítem (encolarToque, dyld.go:4724) sin entregarlo. La
// recuperación de visibilidad usa la vía real
// makeKeyAndVisible por dispatch (dyld.go:2851-2854), no una
// asignación directa (corrección B136-condición).
func sinVentanaB136(t *testing.T, m *Maquina) {
	t.Helper()
	m.HLE.UIActiva = false
	m.HLE.VistaObjeto = 0
	m.HLE.VentanaVisible = false
}

// TestPullTerminadaSinVentanaB136 (caracterización tests-only
// del límite asentado en B130): en terminada con ventana NO
// visible declarada (ver sinVentanaB136), el drenado por
// AtenderFlujoEventos/Ejecutar NO entrega ningún ítem: cada
// intento lo re-encola al final de la cola (sigue en cola, ni
// entregado ni perdido). Despierta y sin UI el guard FIFO de
// Paso deja el ítem varado hasta un toque directo que
// promueve (V5). Al volver visible + promover, el LEGADO se
// entrega una vez y dispara el pull; el BYPASS, re-encolado
// como ítem plain (encolarToque no conserva vista/bypass),
// se entrega como ended genérico a la misma VistaPrueba
// destino y marca «BYPASS» exactamente una vez vía su IMP
// (destino == vista genérica de este fixture, medido).
// Ambos con delta EventosBucle 0 y cola vacía al final.
func TestPullTerminadaSinVentanaB136(t *testing.T) {
	// --- Legado solo (escenario B127), sin ventana visible ---
	m, _, ref := crearPullB115(t, true, true, 0)
	gestoEndedEnColaTerminadaB126(t, m, 100)
	sinVentanaB136(t, m)
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 || m.HLE.VentanaVisible {
		t.Fatalf("precondición sin-ventana: UIActiva=%v VistaObjeto=0x%X VentanaVisible=%v, esperado false/0/false",
			m.HLE.UIActiva, m.HLE.VistaObjeto, m.HLE.VentanaVisible)
	}
	if !m.terminada || len(m.colaToques) != 1 || m.colaToques[0].bypass {
		t.Fatalf("precondición: terminada=%v cola=%+v, esperado terminada con solo el legado", m.terminada, m.colaToques)
	}
	if legado := m.colaToques[0]; legado.sel != "touchesEnded:withEvent:" || legado.x != 160 || legado.y != 200 {
		t.Fatalf("precondición legado: sel=%q coords=(%v,%v), esperado ended (160,200)", legado.sel, legado.x, legado.y)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes del drenado sin ventana")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición legado: mensajes=%q, esperado ninguno antes del drenado", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	// Drenado sin ventana: re-encola sin entregar (acotado).
	for i := 0; i < 20; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("legado sin ventana: cola=%d tras drenar, esperado 1 (re-encolado, ni entregado ni perdido)", len(m.colaToques))
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("legado sin ventana disparó en el drenado, esperado false (re-encolado sin entregar)")
	}
	if m.HLE.UIActiva {
		t.Fatal("UIActiva promocionada sin ventana visible, esperado false (V5 exige VentanaVisible)")
	}
	// Al volver visible pero con UI aún inactiva (máquina ya
	// despierta por los pops de la fase anterior), el guard
	// FIFO de Paso (UIActiva∧VistaObjeto, maquina.go:1147)
	// deja el ítem varado en cola: ni entregado ni perdido
	// (medido). Un toque directo nuevo promueve la UI (V5 en
	// la entrega) y el drenado FIFO entrega entonces el ended
	// encolado. La visibilidad se recupera por la vía REAL
	// makeKeyAndVisible (dispatch, dyld.go:2851-2854), no por
	// asignación directa (corrección B136-condición).
	enviarMensajeHLE(t, m, m.HLE.Ventana, "makeKeyAndVisible", 0, 0, 0)
	if !m.HLE.VentanaVisible {
		t.Fatal("makeKeyAndVisible por dispatch no puso VentanaVisible=true")
	}
	for i := 0; i < 20; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 1 || refrescandoB74(t, m, ref) {
		t.Fatalf("legado visible-sín-UI: cola=%d refrescando=%v, esperado 1 varado sin disparo (guard FIFO Paso)", len(m.colaToques), m.HLE.Vistas[ref].Refrescando)
	}
	enviarPanB27(t, m, "began", 160, 100)
	if !m.HLE.UIActiva {
		t.Fatal("el toque directo nuevo no promocionó la UI (V5)")
	}
	drenarTerminadaB127(t, m)
	if len(m.colaToques) != 0 {
		t.Fatalf("legado tras re-drenar visible: cola=%d, esperado 0 entregado una vez", len(m.colaToques))
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("legado re-drenado con ventana visible no disparó el pull, esperado true una vez")
	}
	if !m.HLE.UIActiva {
		t.Fatal("UIActiva no promocionada al volver visible (V5 en la entrega)")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("legado sin ventana: delta EventosBucle=%d, esperado 0 medido", delta)
	}

	// --- Bypass solo (montaje B128), sin ventana visible ---
	m2, _, ref2 := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m2)
	// Ocupado -> terminada, y bypass encolado ya en terminada
	// (la función real encolarToqueVista solo añade a la cola).
	if !m2.iniciarEvento(0x7102, 0x9000, m2.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	cerrarEventoPanB27(m2)
	if !m2.terminada {
		t.Fatal("precondición: cerrar sin preservar no dejó terminada=true")
	}
	m2.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200)
	sinVentanaB136(t, m2)
	if m2.HLE.UIActiva || m2.HLE.VistaObjeto != 0 || m2.HLE.VentanaVisible {
		t.Fatalf("precondición bypass sin-ventana: UIActiva=%v VistaObjeto=0x%X VentanaVisible=%v, esperado false/0/false",
			m2.HLE.UIActiva, m2.HLE.VistaObjeto, m2.HLE.VentanaVisible)
	}
	if len(m2.colaToques) != 1 || !m2.colaToques[0].bypass {
		t.Fatalf("precondición bypass: cola=%+v, esperado solo el bypass", m2.colaToques)
	}
	if b := m2.colaToques[0]; b.sel != "touchesEnded:withEvent:" || b.x != 160 || b.y != 200 || b.vista != 0x9000 {
		t.Fatalf("precondición bypass: sel=%q coords=(%v,%v) vista=0x%X, esperado ended (160,200) a 0x9000", b.sel, b.x, b.y, b.vista)
	}
	if refrescandoB74(t, m2, ref2) {
		t.Fatal("precondición bypass: ya refrescaba antes del drenado sin ventana")
	}
	if len(m2.Mensajes) != 0 {
		t.Fatal("precondición bypass: ya había marcas antes del drenado")
	}
	eventos2 := m2.HLE.EventosBucle
	for i := 0; i < 20; i++ {
		_ = m2.Ejecutar(1)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("bypass sin ventana marcó al drenar (%q), esperado ninguna (re-encolado sin entregar)", m2.Mensajes)
	}
	if len(m2.colaToques) != 1 {
		t.Fatalf("bypass sin ventana: cola=%d tras drenar, esperado 1 re-encolado (ni entregado ni perdido)", len(m2.colaToques))
	}
	// Al volver visible: el ítem re-encolado ya es PLAIN (el
	// re-encolo de V5 usa encolarToque sin vista/bypass): se
	// entrega como ended genérico a la misma VistaPrueba
	// destino y marca una vez vía su IMP (medido en B136).
	// Hace falta primero un toque directo que promocione la
	// UI (el guard FIFO de Paso, maquina.go:1147, deja el
	// ítem varado sin ella, medido en el subcaso legado).
	// La visibilidad vuelve por la vía REAL makeKeyAndVisible
	// por dispatch (dyld.go:2851-2854), no por asignación.
	enviarMensajeHLE(t, m2, m2.HLE.Ventana, "makeKeyAndVisible", 0, 0, 0)
	if !m2.HLE.VentanaVisible {
		t.Fatal("makeKeyAndVisible por dispatch no puso VentanaVisible=true (bypass)")
	}
	enviarPanB27(t, m2, "began", 160, 300)
	cerrarEventoPanB27(m2)
	drenarTerminadaB127(t, m2)
	for i := 0; i < 200 && m2.EventoActivo; i++ {
		_ = m2.Ejecutar(1)
	}
	if len(m2.colaToques) != 0 {
		t.Fatalf("bypass tras re-drenar visible: cola=%d, esperado 0 entregado", len(m2.colaToques))
	}
	// Medido: marca exactamente una vez también como plain —
	// el destino bypass (VistaPrueba 0x9000) coincide con la
	// vista genérica del fixture, así que la entrega genérica
	// alcanza el mismo IMP (0x7600) una sola vez.
	if len(m2.Mensajes) != 1 || m2.Mensajes[0] != "BYPASS" {
		t.Fatalf("bypass re-encolado: marcas=%q, esperado [BYPASS] exactamente una vez vía entrega genérica", m2.Mensajes)
	}
	if !m2.HLE.UIActiva {
		t.Fatal("bypass sin UI: UIActiva no promocionada al volver visible")
	}
	if delta := m2.HLE.EventosBucle - eventos2; delta != 0 {
		t.Fatalf("bypass sin ventana: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-sin-ventana: legado y bypass se re-encolan sin entregar; al volver visible+promover el legado dispara y el bypass plain marca una vez")
}
