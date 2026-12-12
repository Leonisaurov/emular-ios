package maquina

import (
	"testing"
)

// TestReiniciarLimpiaColaB131 (evidencia del arreglo B131):
// con la cola MIXTA viva del escenario B127/B128 ya montada
// por vía real (legado ended dy=100 encolado en terminada +
// bypass detrás por encolarToqueVista), Reiniciar() deja
// colaToques vacía al instante y ningún drenado posterior
// (Ejecutar/AtenderFlujoEventos/DespacharEventoUI por las
// vías de producción) entrega ítems de la vida anterior: sin
// marcas, sin eventos de ciclo nuevos por ese drenado y sin
// refresco espurio (el HLE nuevo no conoce la vista vieja).
// Antes del arreglo, la cola sobrevivía a reiniciarEstado
// (ningún `=nil` en producción) y esos ítems podían entregarse
// tras el reinicio contra un HLE a cero.
func TestReiniciarLimpiaColaB131(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	gestoEndedEnColaTerminadaB126(t, m, 100)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200)
	if len(m.colaToques) != 2 || m.colaToques[0].bypass || !m.colaToques[1].bypass {
		t.Fatalf("precondición: cola=%+v, esperado [legado, bypass] viva antes de Reiniciar", m.colaToques)
	}
	if !m.terminada || !m.panActivo {
		t.Fatalf("precondición: terminada=%v panActivo=%v, esperado true/true", m.terminada, m.panActivo)
	}

	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar con cola viva: %v", err)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("tras Reiniciar: colaToques=%d ítems, esperado 0 (limpieza B131)", len(m.colaToques))
	}
	if m.tocoPendiente {
		t.Fatal("tras Reiniciar: tocoPendiente=true, esperado false (reset existente)")
	}
	if m.terminada {
		t.Fatal("tras Reiniciar: terminada=true, esperado false (reset existente)")
	}

	// Drenado posterior por las vías de producción: nada de la
	// vida anterior puede entregarse (cola vacía de entrada).
	eventos0 := m.HLE.EventosBucle
	for i := 0; i < 200; i++ {
		_ = m.Ejecutar(1)
	}
	m.DespacharEventoUI()
	for i := 0; i < 50; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("tras drenar: cola=%d, esperado 0 (sin re-encolado espurio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q tras Reiniciar+drenado, esperado ninguna (sin entregas de la vida anterior)", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle=%d tras Reiniciar, esperado 0 sin eventos nuevos por drenado", delta)
	}
	if _, ok := m.HLE.Vistas[ref]; ok {
		t.Fatalf("la vista del refresh de la vida anterior (0x%X) sigue en el HLE nuevo", ref)
	}
	t.Logf("reiniciar-cola: cola mixta viva limpiada al reiniciar y sin entregas espurias al drenar")
}
