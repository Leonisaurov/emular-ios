package maquina

import (
	"testing"
)

// montarMixtaInversaB129 monta la cola inversa en terminada:
// (1º) ítem BYPASS encolado con la función real de producción
// `encolarToqueVista` (misma llamada que en B128, declarada
// allí como manipulación de fixture post-montaje-real: la
// función pone el flag, no se falsea ningún campo) a la
// VistaPrueba con IMP touchesEnded real que marca «BYPASS»;
// (2º, detrás) ítem LEGADO por la vía real B127
// (gestoEndedEnColaTerminadaB126: began directo del pan,
// ended encolado con bucle ocupado, cierre sin preservar ⇒
// terminada con panActivo/latch). Devuelve (máquina, refresh).
// Si deshab=true, el adjunto queda deshabilitado ANTES del
// gesto (guarda B113 en esta vía).
func montarMixtaInversaB129(t *testing.T, deshab bool) (*Maquina, uint32) {
	t.Helper()
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	if deshab {
		enviarMensajeHLE(t, m, ref, "setEnabled:", 0, 0, 0)
	}
	// (1º) Bypass primero, por la función real de producción.
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200)
	// (2º) Legado detrás, por los mismos pasos reales de B127
	// (inline: el helper B127 aserta cola de 1 ítem y aquí ya
	// hay 1 bypass previo): began directo del pan, evento
	// ocupado, ended encolado tras el bypass, cierre ⇒ terminada.
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: began directo panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 200)
	if len(m.colaToques) != 2 || !m.tocoPendiente {
		t.Fatalf("precondición: ended legado no quedó tras el bypass (cola=%d tocoPendiente=%v)", len(m.colaToques), m.tocoPendiente)
	}
	if !m.colaToques[0].bypass || m.colaToques[1].bypass {
		t.Fatalf("cola inversa=%+v, esperado [bypass, legado]", m.colaToques)
	}
	if m.colaToques[0].vista != 0x9000 || m.colaToques[1].sel != "touchesEnded:withEvent:" {
		t.Fatalf("cola inversa=%+v, esperado bypass a 0x9000 y legado ended", m.colaToques)
	}
	// Coords pre-drenado de AMBOS ítems (entradas literales del
	// montaje: bypass a (160,200), ended del pan a (160,200) con
	// dy=100 desde began (160,100)), leídas de la propia cola.
	if bypass := m.colaToques[0]; bypass.x != 160 || bypass.y != 200 {
		t.Fatalf("coords bypass pre-drenado=(%v,%v), esperado (160,200)", bypass.x, bypass.y)
	}
	if legado := m.colaToques[1]; legado.x != 160 || legado.y != 200 {
		t.Fatalf("coords legado pre-drenado=(%v,%v), esperado (160,200)", legado.x, legado.y)
	}
	// Al cerrar el ocupado, FinalizarEvento drena el bypass de
	// cabeza en el acto (drenarToqueBypass al quedar sin evento
	// activo): el bypass se entrega AQUÍ (su evento queda en
	// curso), el legado queda solo en cola y la máquina despierta.
	cerrarEventoPanB27(m)
	if len(m.colaToques) != 1 || m.colaToques[0].bypass {
		t.Fatalf("tras cerrar: cola=%+v, esperado solo el legado", m.colaToques)
	}
	if !m.panActivo {
		t.Fatal("precondición: el pan dejó de estar activo tras el cierre")
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: el pull ya disparó antes de drenar el legado")
	}
	return m, ref
}

// drenarContandoB129 drena con Ejecutar(1) paso a paso hasta
// vaciar la cola y cerrar el evento del bypass, contando las
// llamadas; devuelve (nº de Ejecutar(1), estado intermedio
// tras vaciarse la cola: marcas e isRefreshing en ese momento).
// El conteo incluye los pasos que ejecutan el IMP del bypass
// tras su entrega (evento activo), no solo los drenados.
func drenarContandoB129(t *testing.T, m *Maquina, ref uint32) (int, []string, bool) {
	t.Helper()
	calls := 0
	for len(m.colaToques) > 0 && calls < 600 {
		_ = m.Ejecutar(1)
		calls++
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("la cola inversa no drenó: quedan %d ítems tras %d llamadas", len(m.colaToques), calls)
	}
	marcasAlVaciar := append([]string(nil), m.Mensajes...)
	refrescandoAlVaciar := m.HLE.Vistas[ref].Refrescando
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
		calls++
	}
	if m.EventoActivo {
		t.Fatal("el evento del bypass no retornó tras drenar")
	}
	return calls, marcasAlVaciar, refrescandoAlVaciar
}

// TestPullColaMixtaInversaB129 (caracterización del orden
// INVERSO asentado en B128, tests-only): cola
// [bypass, legado] con el flujo yendo a terminada al cerrar
// el evento ocupado. Hecho medido al montar: al cerrar, el
// bypass de cabeza se drena en el acto (FinalizarEvento ->
// drenarToqueBypass: marca una vez, su evento queda en curso
// y la máquina despierta) y el legado queda solo en cola;
// el drenado posterior (Ejecutar/Paso FIFO) lo entrega una
// sola vez y dispara el pull. Se cuenta el nº de Ejecutar(1)
// hasta vaciar cola+cerrar eventos y se fija el estado al
// vaciar (marcas/isRefreshing en ese instante) además del
// resultado final. Entrega única en ambos ítems: bypass
// marca exactamente una vez, legado dispara exactamente una
// vez (isRefreshing true por getter svc #7, sin segundo
// disparo al seguir drenando), cola vacía al final y delta
// EventosBucle 0 en todo el escenario. Guarda B113 en esta
// vía: con el adjunto deshabilitado el bypass marca igual
// una vez y el legado NO inicia. Si la ejecución midiera
// doble entrega o pérdida, el test fallaría y el hecho se
// fijaría como medido en B.md (sin arreglar producción).
func TestPullColaMixtaInversaB129(t *testing.T) {
	// Habilitado: bypass marca una vez y legado dispara una vez.
	m, ref := montarMixtaInversaB129(t, false)
	eventos0 := m.HLE.EventosBucle
	calls, marcasAlVaciar, refrescandoAlVaciar := drenarContandoB129(t, m, ref)
	t.Logf("pull-mixta-inversa: %d llamadas Ejecutar(1) hasta drenar; al vaciar cola marcas=%q refrescando=%v",
		calls, marcasAlVaciar, refrescandoAlVaciar)
	if calls != 5 {
		t.Fatalf("conteo de drenado=%d llamadas Ejecutar(1), esperado exactamente 5 asertado (B129)", calls)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas finales=%q, esperado [BYPASS] exactamente una vez (entrega única del bypass)", m.Mensajes)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el legado (ended del pan) no disparó el pull en orden inverso, esperado true una vez")
	}
	if m.panActivo {
		t.Fatal("el pan sigue activo tras drenar el legado, esperado cerrado")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado vacía", len(m.colaToques))
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("inversa habilitada: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	// Sin segundo disparo al seguir drenando unos pasos más.
	for i := 0; i < 50; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.Mensajes) != 1 {
		t.Fatalf("marcas tras seguir drenando=%q, esperado exactamente [BYPASS] (sin re-entregas)", m.Mensajes)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco se apagó al seguir drenando, esperado true sostenido")
	}

	// Deshabilitado (guarda B113 en inversa): el bypass marca
	// igual una vez y el legado no inicia.
	m2, ref2 := montarMixtaInversaB129(t, true)
	eventos2 := m2.HLE.EventosBucle
	calls2, marcasAlVaciar2, refrescandoAlVaciar2 := drenarContandoB129(t, m2, ref2)
	t.Logf("pull-mixta-inversa-off: %d llamadas; al vaciar cola marcas=%q refrescando=%v",
		calls2, marcasAlVaciar2, refrescandoAlVaciar2)
	if calls2 != 5 {
		t.Fatalf("conteo deshabilitado=%d llamadas Ejecutar(1), esperado exactamente 5 asertado (B129)", calls2)
	}
	if len(m2.Mensajes) != 1 || m2.Mensajes[0] != "BYPASS" {
		t.Fatalf("deshabilitada: marcas=%q, esperado [BYPASS] exactamente una vez", m2.Mensajes)
	}
	if refrescandoB74(t, m2, ref2) {
		t.Fatal("deshabilitada: el legado inició el pull en orden inverso, esperado false (guarda B113)")
	}
	if len(m2.colaToques) != 0 {
		t.Fatalf("deshabilitada: cola final=%d, esperado vacía", len(m2.colaToques))
	}
	if delta := m2.HLE.EventosBucle - eventos2; delta != 0 {
		t.Fatalf("inversa deshabilitada: delta EventosBucle=%d, esperado 0 medido", delta)
	}
}
