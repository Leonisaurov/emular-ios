package maquina

import (
	"testing"
)

// desactivarUIB130 declara la manipulación de fixture de esta
// tarea: pone la UI inactiva DIRECTAMENTE sobre los campos
// (UIActiva=false, VistaObjeto=0) tras montar el escenario por
// la vía real. CORRECCIÓN B130-condición (la afirmación previa
// de inalcanzabilidad era falsa): el estado SÍ es alcanzable
// por camino real — Reiniciar()/reiniciarEstado
// (maquina.go:890/:582) pone el HLE a cero
// (m.HLE=nuevoEstadoHLE() en :614 ⇒ UIActiva=false,
// VistaObjeto=0) y terminada=false (:660) SIN tocar
// colaToques (ningún `=nil` en producción, grep), de modo que
// una cola viva sobrevive al reinicio; combinada con _exit
// (dyld.go:3346, terminada=true sin activar UI; el timer que
// activa UI exige Metodos>2 cada 100 pasos, maquina.go:960)
// ese estado se alcanza en el host real
// (cmd/ipaejecutar/main.go:888 usa Reiniciar). Este escenario
// reproduce ese estado falseando los campos tras el montaje
// real —manipulación de fixture declarada— y los resultados
// medidos no cambian (B130 confirmado por el crítico); no se
// limpia colaToques en reiniciarEstado en esta tarea
// (siguiente vía posible, sin abrirla).
func desactivarUIB130(t *testing.T, m *Maquina) {
	t.Helper()
	m.HLE.UIActiva = false
	m.HLE.VistaObjeto = 0
}

// TestPullTerminadaUIInactivaB130 (caracterización tests-only):
// el drenado en terminada —bloque legado B127 y bypass B88 en
// AtenderFlujoEventos— omite los checks UIActiva/VistaObjeto!=0
// que sí exige el drenado FIFO de Paso (maquina.go:1107). Con
// la UI inactiva falseada en el fixture (declarado en
// desactivarUIB130) tras montar por vía real, se fija por
// ejecución el resultado REAL de cada ítem por separado, con
// el estado pre-drenado asertado (cola, UIActiva=false,
// VistaObjeto=0, sin inicio ni marcas):
//   - LEGADO (ended del pan dy=100, escenario B127): se drena/
//     no se drena, dispara el pull o queda en cola.
//   - BYPASS solo (encolado por encolarToqueVista a la
//     VistaPrueba con IMP real que marca, montaje B128):
//     marca exactamente una vez o no se entrega.
//
// La entrega (si ocurre) pasa por enviarToqueSelector, cuya
// promoción V5 (dyld.go:4711-4727) reactiva la UI si hay
// ventana visible: ese es el contraste medido frente al guard
// del FIFO de Paso, declarado como divergencia entre vías sin
// «arreglarla» en esta tarea.
func TestPullTerminadaUIInactivaB130(t *testing.T) {
	// --- Ítem legado solo, UI inactiva en terminada ---
	m, _, ref := crearPullB115(t, true, true, 0)
	gestoEndedEnColaTerminadaB126(t, m, 100)
	desactivarUIB130(t, m)
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición: UIActiva=%v VistaObjeto=0x%X, esperado false/0", m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if !m.terminada || len(m.colaToques) != 1 || m.colaToques[0].bypass {
		t.Fatalf("precondición: terminada=%v cola=%+v, esperado terminada con solo el legado", m.terminada, m.colaToques)
	}
	if legado := m.colaToques[0]; legado.x != 160 || legado.y != 200 || legado.sel != "touchesEnded:withEvent:" {
		t.Fatalf("precondición: legado=(%v,%v sel=%q), esperado ended (160,200)", legado.x, legado.y, legado.sel)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes del drenado sin UI")
	}
	eventos0 := m.HLE.EventosBucle
	drenarTerminadaB127(t, m)
	// Resultado medido: se fija lo que mida la ejecución. Si el
	// legado no se entregaba, quedaría en cola (len==1) y sin
	// refresco; aquí se aserta la entrega con promoción V5.
	if len(m.colaToques) != 0 {
		t.Fatalf("legado con UI inactiva: cola=%d ítems tras drenar, esperado 0 entregado (o 1 si queda encolado: hecho medido contrario)", len(m.colaToques))
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("legado con UI inactiva no disparó el pull tras drenar (hecho medido contrario al esperado por promoción V5)")
	}
	if !m.HLE.UIActiva {
		t.Fatal("UIActiva sigue false tras la entrega (esperado promocionada V5 a true por enviarToqueSelector)")
	}
	if m.HLE.VistaObjeto != m.HLE.Ventana {
		t.Fatalf("VistaObjeto=0x%X tras promoción, esperado la ventana 0x%X", m.HLE.VistaObjeto, m.HLE.Ventana)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("legado sin UI: delta EventosBucle=%d, esperado 0 medido", delta)
	}

	// --- Ítem bypass solo, UI inactiva al cerrar el ocupado ---
	m2, _, _ := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m2)
	if !m2.iniciarEvento(0x7102, 0x9000, m2.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	m2.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200)
	desactivarUIB130(t, m2)
	if m2.HLE.UIActiva || m2.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición bypass: UIActiva=%v VistaObjeto=0x%X, esperado false/0", m2.HLE.UIActiva, m2.HLE.VistaObjeto)
	}
	if len(m2.colaToques) != 1 || !m2.colaToques[0].bypass {
		t.Fatalf("precondición bypass: cola=%+v, esperado solo el bypass", m2.colaToques)
	}
	if bypass := m2.colaToques[0]; bypass.x != 160 || bypass.y != 200 || bypass.vista != 0x9000 {
		t.Fatalf("precondición bypass: coords/vista=(%v,%v vista=0x%X), esperado (160,200,0x9000)", bypass.x, bypass.y, bypass.vista)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatal("precondición bypass: ya había marcas antes del drenado")
	}
	eventos2 := m2.HLE.EventosBucle
	cerrarEventoPanB27(m2) // FinalizarEvento drena el bypass de cabeza en el acto
	for i := 0; i < 600 && (len(m2.colaToques) > 0 || m2.EventoActivo); i++ {
		_ = m2.Ejecutar(1)
	}
	if len(m2.Mensajes) != 1 || m2.Mensajes[0] != "BYPASS" {
		t.Fatalf("bypass con UI inactiva: marcas=%q, esperado [BYPASS] exactamente una vez (o ninguna si no se entrega: hecho medido contrario)", m2.Mensajes)
	}
	if len(m2.colaToques) != 0 {
		t.Fatalf("bypass con UI inactiva: cola=%d, esperado vacía (entregado, no perdido en silencio)", len(m2.colaToques))
	}
	if !m2.HLE.UIActiva {
		t.Fatal("bypass sin UI: UIActiva sigue false tras la entrega (esperado promocionada V5)")
	}
	if m2.HLE.VistaObjeto != m2.HLE.Ventana {
		t.Fatalf("bypass sin UI: VistaObjeto=0x%X tras promoción, esperado la ventana 0x%X (espejo del legado)", m2.HLE.VistaObjeto, m2.HLE.Ventana)
	}
	if delta := m2.HLE.EventosBucle - eventos2; delta != 0 {
		t.Fatalf("bypass sin UI: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-terminada-sinUI: legado y bypass se entregan pese a UI inactiva (promoción V5 en la entrega), divergencia declarada frente al guard FIFO de Paso")
}
