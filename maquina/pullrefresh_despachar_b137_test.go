package maquina

import (
	"strings"
	"testing"
)

// TestPullDespacharToquesBloqueB138 (inversión de B137 como
// evidencia del arreglo B138): el mismo gesto natural
// (began directo con captura del pan sobre scroll+refresh
// adjunto, ended encolado con bucle ocupado, cierre sin
// preservar ⇒ terminada con panActivo y latch puesto) ahora
// SÍ consume el ended en el bloque idle de
// despacharToquesUIKit tras la sonda DespacharEventoUI()
// directa: el latch se libera al quedar sin evento activo
// SOLO con toque encolado (FinalizarEvento, B138) y el bloque
// pan extrae el ended de la cola al consumirlo (entrega
// única: el drenado posterior no lo re-entrega). dy>60
// dispara exactamente una vez (isRefreshing true por getter,
// pan cerrado, ended fuera de la cola asertado); dy<=60
// (60 exacto aquí; 40 en B137) consume sin inicio. Guarda
// B113 en esta vía: deshabilitado sin inicio (ended igualmente
// consumido/extraído); rehabilitar + gesto nuevo completo
// dispara una vez. Delta EventosBucle 0 en todo. El escenario
// B27 (idle intercalado sin toque encolado: el latch NO se
// libera y el guard sigue sin cerrar el pan) queda intacto
// fuera de este test.
func TestPullDespacharToquesBloqueB138(t *testing.T) {
	medir := func(t *testing.T, deshab bool, dy float32) {
		t.Helper()
		m, _, ref := crearPullB115(t, true, true, 0)
		if deshab {
			enviarMensajeHLE(t, m, ref, "setEnabled:", 0, 0, 0)
		}
		enviarPanB27(t, m, "began", 160, 100)
		if !m.panActivo || !m.ToquesUIKit {
			t.Fatalf("precondición dy=%v: panActivo=%v latch=%v, esperado true/true", dy, m.panActivo, m.ToquesUIKit)
		}
		if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
			t.Fatal("precondición: no se pudo abrir el evento ocupado")
		}
		enviarPanB27(t, m, "ended", 160, 100+dy)
		if len(m.colaToques) != 1 || !m.tocoPendiente || m.colaToques[0].bypass {
			t.Fatalf("precondición dy=%v: cola=%+v tocoPendiente=%v, esperado solo el legado ended", dy, m.colaToques, m.tocoPendiente)
		}
		cerrarEventoPanB27(m)
		if !m.terminada || !m.panActivo {
			t.Fatalf("precondición dy=%v: terminada=%v panActivo=%v, esperado true/true", dy, m.terminada, m.panActivo)
		}
		if m.ToquesUIKit {
			t.Fatal("latch no liberado al quedar sin evento con toque encolado (liberación condicionada B138)")
		}
		if refrescandoB74(t, m, ref) {
			t.Fatal("precondición: ya refrescaba antes de la sonda idle")
		}
		eventos0 := m.HLE.EventosBucle
		// Sonda idle directa: debe consumir el ended en el bloque pan.
		m.DespacharEventoUI()
		if len(m.colaToques) != 0 {
			t.Fatalf("dy=%v: cola=%d tras sonda idle, esperado 0 (ended extraído al consumir)", dy, len(m.colaToques))
		}
		if m.panActivo {
			t.Fatalf("dy=%v: pan sigue activo tras la sonda idle, esperado cerrado", dy)
		}
		if deshab || dy <= 60 {
			if refrescandoB74(t, m, ref) {
				t.Fatalf("dy=%v deshab=%v: la sonda idle inició el pull, esperado false", dy, deshab)
			}
		} else if !refrescandoB74(t, m, ref) {
			t.Fatal("dy>60 habilitado: la sonda idle no disparó el pull, esperado true (bloque pan alcanzado)")
		}
		if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
			t.Fatalf("sonda idle dy=%v: delta EventosBucle=%d, esperado 0", dy, delta)
		}
		// El drenado posterior NO re-entrega el ended ya
		// consumido (sin segundo disparo ni re-encolado).
		for i := 0; i < 50; i++ {
			_ = m.Ejecutar(1)
		}
		if len(m.colaToques) != 0 {
			t.Fatalf("dy=%v: cola=%d tras drenado posterior, esperado 0 sin re-entrega", dy, len(m.colaToques))
		}
		if deshab {
			if refrescandoB74(t, m, ref) {
				t.Fatal("deshabilitado inició al drenar posterior, esperado false")
			}
			// Rehabilitar + gesto nuevo completo dispara una vez (vía directa).
			cerrarEventoPanB27(m)
			enviarMensajeHLE(t, m, ref, "setEnabled:", 1, 0, 0)
			enviarPanB27(t, m, "began", 160, 100)
			enviarPanB27(t, m, "moved", 160, 200)
			enviarPanB27(t, m, "ended", 160, 200)
			if !refrescandoB74(t, m, ref) {
				t.Fatal("rehabilitado en vía idle: gesto nuevo no disparó, esperado true una vez")
			}
		} else if dy > 60 && !refrescandoB74(t, m, ref) {
			t.Fatal("el refresco se apagó al drenar posterior, esperado true sostenido")
		}
	}
	medir(t, false, 100)
	medir(t, false, 60)
	medir(t, true, 100)
	t.Logf("pull-despachar-bloque: idle consume y extrae el ended (dy100 una vez, dy60/deshab sin inicio)")
}

// TestPullDespacharExtraccionLimiteB138 (caso límite de la
// extracción B138, tests-only): cola [ended@C, moved@C] con
// C=(160,200) — el último encolado es un moved, no el ended
// consumido por coords (colaToqueX/Y = último encolado). La
// extracción busca el ÚLTIMO touchesEnded con las coords
// consumidas: extrae el ended (índice 0) y deja el moved. Se
// fija por ejecución qué queda en cola tras la sonda idle y
// qué se re-entrega al drenar después (sin doble disparo del
// pull: el moved restante cae a la cadena genérica con el pan
// ya cerrado), sin «arreglar» este hecho en esta corrección.
func TestPullDespacharExtraccionLimiteB138(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 200)
	enviarPanB27(t, m, "moved", 160, 200)
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [ended, moved]", m.colaToques)
	}
	cerrarEventoPanB27(m)
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138)", m.terminada, m.ToquesUIKit)
	}
	eventos0 := m.HLE.EventosBucle
	m.DespacharEventoUI()
	// Tras la sonda: pull disparado una vez, ended extraído,
	// queda solo el moved (último ítem, tocoPendiente recalculado).
	if !refrescandoB74(t, m, ref) {
		t.Fatal("sonda idle con [ended,moved] no disparó el pull, esperado true una vez")
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque idle")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("cola tras sonda=%d, esperado 1 (queda el moved)", len(m.colaToques))
	}
	if resto := m.colaToques[0]; resto.sel != "touchesMoved:withEvent:" || resto.bypass || resto.x != 160 || resto.y != 200 {
		t.Fatalf("resto en cola=%+v, esperado moved@C sin bypass", resto)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("tocoPendiente recalculado=%v sel=%q coords=(%v,%v), esperado moved (160,200) del nuevo último ítem",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	// Drenado posterior: el moved restante se entrega a la
	// cadena genérica (pan ya cerrado) sin redisparar el pull.
	for i := 0; i < 600 && (len(m.colaToques) > 0 || m.EventoActivo); i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 tras drenar el moved restante", len(m.colaToques))
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco se apagó al drenar el moved restante, esperado true sostenido (sin segundo disparo)")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("extracción límite: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-extraccion-limite: extrae el ended, queda el moved y se entrega sin redisparar")
}

// TestPullDespacharDosEndedB139 (caso límite declarado sin
// medir en B138, tests-only): cola [ended@C, ended@C] en
// terminada (mismo montaje B138: began directo con captura,
// dos ended (160,200) encolados con bucle ocupado, cierre sin
// preservar ⇒ latch liberado por la condición B138). La sonda
// idle consume UN ended (el último con las coords, extraído
// de la cola) y dispara el pull una vez; queda un ended@C en
// cola (len==1, sel/coords del resto, tocoPendiente
// recalculado a ese resto). INDISTINGUIBILIDAD declarada:
// los dos ended@C son ítems idénticos sin seq/id
// (toqueEnCola sin campo de secuencia; encolarToque deja
// ambos {sel,x,y,vista:0,bypass:false}), luego «extrae el
// último / queda el primero» vale por LECTURA del bucle
// inverso desde len-1 en la extracción (dyld.go:7578), NO
// por observación: el test pasaría igual extrayendo el
// índice 0. Al drenar después por las vías de
// producción (drenado legado en terminada B127 / FIFO de Paso
// según el estado), el resto se entrega una vez a la cadena
// genérica SIN redisparar el pull (pan ya cerrado por el
// bloque idle: ningún segundo disparo), ni se pierde: cola
// vacía al final y delta EventosBucle 0 por tramo. Sin began
// nuevo intermedio: el resto NO se consume como gesto nuevo
// legítimo (eso exigiría un began nuevo que lo sobrescriba,
// fuera de este escenario declarado).
func TestPullDespacharDosEndedB139(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 200)
	enviarPanB27(t, m, "ended", 160, 200)
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [ended@C, ended@C]", m.colaToques)
	}
	cerrarEventoPanB27(m)
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138)", m.terminada, m.ToquesUIKit)
	}
	// Pre-sonda completo (condición B139): pan vivo tras el
	// cierre, ambos ítems leídos de la propia cola y espejo del
	// último encolado en tocoPendiente/colaToque*.
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre sin preservar, esperado true (sigue vivo)")
	}
	for i, it := range m.colaToques {
		if it.sel != "touchesEnded:withEvent:" || it.bypass || it.x != 160 || it.y != 200 {
			t.Fatalf("precondición ítem %d=%+v, esperado ended@C (160,200) sin bypass", i, it)
		}
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200) del último encolado",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	eventos0 := m.HLE.EventosBucle
	// Sonda idle: consume UN ended (el último @C, extraído) y
	// dispara el pull una vez; queda un ended@C en cola.
	m.DespacharEventoUI()
	if !refrescandoB74(t, m, ref) {
		t.Fatal("sonda idle con dos ended no disparó el pull, esperado true una vez")
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda idle, esperado cerrado por el bloque idle")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("cola tras sonda=%d, esperado 1 (queda un ended@C; por lectura del bucle inverso dyld.go:7578 es el primero, indistinguible por construcción)", len(m.colaToques))
	}
	if resto := m.colaToques[0]; resto.sel != "touchesEnded:withEvent:" || resto.bypass || resto.x != 160 || resto.y != 200 {
		t.Fatalf("resto en cola=%+v, esperado ended@C sin bypass", resto)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("tocoPendiente recalculado: pend=%v sel=%q coords=(%v,%v), esperado ended (160,200) del resto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	// Drenado posterior (vías de producción): el resto se
	// entrega una vez a la cadena genérica (pan ya cerrado)
	// sin redisparar el pull ni perderse.
	eventos1 := m.HLE.EventosBucle
	entregadosAntes := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 200 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (resto entregado, no perdido en silencio)", len(m.colaToques))
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco se apagó al drenar el resto, esperado true sostenido (sin segundo disparo)")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado resto: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	// Entrega del resto ASERTADA (no inferida de cola vacía:
	// el pop precede a la entrega y su error se descarta en
	// el drenado): delta de entregas ==1 en el drenado
	// posterior y UN solo Diag de arranque del hook en todo
	// el escenario (dyld.go:4680, un arranque por disparo).
	if delta := m.ToquesEntregados - entregadosAntes; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado del resto=%d, esperado exactamente 1 entrega", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques=%d, esperado exactamente 1 en todo el escenario", arranquesDiag)
	}
	t.Logf("pull-dos-ended: sonda extrae un ended y dispara una vez; el resto se entrega una vez sin redisparar")
}

// TestPullDespacharDosEndedDistintosB140 (identidad OBSERVABLE
// de la extracción, tests-only): cola [ended@C1, ended@C2] con
// C1=(160,180) y C2=(160,200) DISTINTAS, ambas encoladas por la
// vía de producción real (EnviarToque con bucle ocupado: sin
// manipulación de fixture — dos ended seguidos se encolan por
// la misma guarda de evento activo de B139—). La sonda idle
// consume por las coords del último encolado (tocoPendiente
// =C2): a diferencia de B139 (ítems idénticos), aquí el
// extraído y el resto SÍ son distinguibles por coords leídas
// de la cola tras la sonda — se fija por ejecución que el
// extraído es C2 (resto = C1, tocoPendiente recalculado a C1)
// y que al drenar después el resto@C1 se entrega una vez a la
// cadena genérica SIN redisparar el pull (pan ya cerrado;
// delta ToquesEntregados==1 en el drenado y UN solo Diag de
// arranque del hook en todo el escenario). Si el resultado
// medido difiriera (consume C1, re-consume como gesto, doble
// entrega o pérdida), el test falla y el hecho se declara en
// B.md tal cual, sin arreglo nuevo en esta tarea.
func TestPullDespacharDosEndedDistintosB140(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 180) // C1
	enviarPanB27(t, m, "ended", 160, 200) // C2 detrás
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [ended@C1, ended@C2]", m.colaToques)
	}
	cerrarEventoPanB27(m)
	// Pre-sonda completo: terminada, latch liberado (condición
	// B138), pan vivo tras el cierre, ambos ítems con
	// sel/coords leídos de la cola, espejo tocoPendiente a C2,
	// sin inicio ni marcas.
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	for i, esperado := range []struct{ x, y float32 }{{160, 180}, {160, 200}} {
		it := m.colaToques[i]
		if it.sel != "touchesEnded:withEvent:" || it.bypass || it.x != esperado.x || it.y != esperado.y {
			t.Fatalf("precondición ítem %d=%+v, esperado ended (%v,%v) sin bypass", i, it, esperado.x, esperado.y)
		}
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200) de C2 (último encolado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	// Sonda idle directa: consume por C2 (dy=100>60 dispara
	// una vez) y extrae el ended@C2; queda el resto@C1.
	m.DespacharEventoUI()
	if !refrescandoB74(t, m, ref) {
		t.Fatal("sonda idle con C2 sobre umbral no disparó el pull, esperado true una vez")
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda idle, esperado cerrado por el bloque idle")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("cola tras sonda=%d, esperado 1 (queda un ended)", len(m.colaToques))
	}
	if resto := m.colaToques[0]; resto.sel != "touchesEnded:withEvent:" || resto.bypass || resto.x != 160 || resto.y != 180 {
		t.Fatalf("resto=%+v, esperado ended@C1 (160,180) sin bypass: el extraído OBSERVABLE es C2", resto)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 180 {
		t.Fatalf("tocoPendiente recalculado: pend=%v sel=%q coords=(%v,%v), esperado ended (160,180) del resto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	// Drenado posterior: el resto@C1 se entrega una vez a la
	// cadena genérica (pan ya cerrado) SIN redisparar el pull
	// ni perderse: delta de entregas ==1 y UN solo Diag de
	// arranque del hook en todo el escenario (como B139).
	eventos1 := m.HLE.EventosBucle
	entregadosAntes := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 200 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (resto entregado, no perdido en silencio)", len(m.colaToques))
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco se apagó al drenar el resto, esperado true sostenido (sin segundo disparo)")
	}
	if delta := m.ToquesEntregados - entregadosAntes; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado del resto=%d, esperado exactamente 1 entrega", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques=%d, esperado exactamente 1 en todo el escenario", arranquesDiag)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado resto: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-dos-ended-distintos: extrae C2 observable (queda C1), resto se entrega una vez sin redisparar")
}

// TestPullDespacharBypassDetrasB141 (caso no medido en
// B128/B140, tests-only salvo arreglo acotado si hay pérdida):
// cola [ended@C legado, bypass-ended@C] en terminada. La sonda
// idle consume por las coords del último encolado —el bypass
// (tocoPendiente=C=(160,200), mismo sel+coords que el legado)—
// y la extracción busca el último touchesEnded con esas
// coords: el bypass-ended tiene el mismo sel+coords, luego
// sería el candidato a extraer en vez del legado. Se fija por
// ejecución qué ítem extrae la búsqueda, qué queda en cola y
// el destino del resto al drenar (marca del IMP bypass si
// quedó el bypass; cadena genérica sin redisparar si quedó
// el legado), con entrega única, conteo de arranques Diag y
// delta ToquesEntregados asertados por tramo. Pre-sonda
// completo: terminada, latch liberado (condición B138),
// panActivo tras cierre, ambos ítems (sel/coords/bypass),
// espejo tocoPendiente, sin inicio ni marcas. Montaje del
// bypass: llamada directa a la función REAL de producción
// encolarToqueVista tras el montaje real del legado
// (manipulación de fixture declarada, como en B128: el flag
// lo pone la función).
func TestPullDespacharBypassDetrasB141(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 200)                            // legado@C (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C detrás (función real)
	cerrarEventoPanB27(m)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [legado@C, bypass@C]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.bypass || it.x != 160 || it.y != 200 {
		t.Fatalf("precondición legado=%+v, esperado ended (160,200) sin bypass", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || !it.bypass || it.vista != 0x9000 || it.x != 160 || it.y != 200 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200) del último encolado (bypass)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	// Sonda idle directa: consume por C=(160,200) (dy=100>60).
	m.DespacharEventoUI()
	if !refrescandoB74(t, m, ref) {
		t.Fatal("sonda idle con bypass detrás no disparó el pull, esperado true una vez")
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda idle, esperado cerrado por el bloque idle")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("cola tras sonda=%d, esperado 1 resto", len(m.colaToques))
	}
	resto := m.colaToques[0]
	t.Logf("pull-bypass-detras: resto tras sonda = sel=%q bypass=%v vista=0x%X coords=(%v,%v)", resto.sel, resto.bypass, resto.vista, resto.x, resto.y)
	if !resto.bypass {
		t.Fatalf("la extracción se quedó el bypass@C y dejó el legado: resto=%+v (esperado el bypass como resto, es decir, extracción del legado sin bypass)", resto)
	}
	if resto.sel != "touchesEnded:withEvent:" || resto.x != 160 || resto.y != 200 {
		t.Fatalf("resto=%+v, esperado bypass-ended@C (vista destino, bypass=true)", resto)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("tocoPendiente recalculado: pend=%v sel=%q coords=(%v,%v), esperado ended (160,200) del resto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	// Drenado posterior del resto (vía de producción): delta
	// de entregas ==1, UN solo Diag de arranque en el escenario
	// y la marca del bypass exactamente una vez.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (resto entregado, no perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez (el bypass no se perdió en la extracción)", m.Mensajes)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco se apagó al drenar el resto, esperado true sostenido (sin segundo disparo)")
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado del resto=%d, esperado exactamente 1 entrega", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques=%d, esperado exactamente 1 en todo el escenario", arranquesDiag)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado resto: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-bypass-detras: extrae el legado (no el bypass), el bypass marca una vez y el pull no redispara")
}

// TestPullDespacharSoloBypassB142 (incierto menor de B141,
// tests-only salvo arreglo acotado si hay doble lectura): cola
// [bypass-ended@C] como ÚNICO ítem (sin ended legado), con el
// pan capturado vivo (began directo) y el flujo en terminada
// tras el cierre sin preservar. Matiz de montaje medido: el
// bypass se encola DESPUÉS del cierre (encolarlo antes haría
// que FinalizarEvento lo drenara de cabeza en el acto, B88),
// así que al cerrar no había toque encolado y la liberación
// condicionada B138 NO se libera (latch sigue puesto): la
// sonda sale por el guard del latch sin entrar al bloque pan:
// no consume las coords del bypass como ended del pan (sin
// disparo: pan sigue vivo, bypass intacto en cola), y al
// drenar se entrega una vez por su camino bypass sin disparo
// del pull (medido B142; la extracción B141 además excluye
// bypass de su búsqueda, así que tampoco habría nada que sacar).
func TestPullDespacharSoloBypassB142(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	// Orden medido: cerrar SIN nada encolado (terminada, latch
	// sigue puesto: la liberación B138 exige toque encolado AL
	// cerrar) y encolar el bypass DESPUÉS, ya en terminada
	// (función real encolarToqueVista: solo añade a la cola).
	// Encolar antes del cierre no sirve: FinalizarEvento
	// drenaría el bypass de cabeza en el acto (B88) antes de
	// la sonda.
	cerrarEventoPanB27(m)
	if !m.terminada || !m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/true (sin liberación sin toque al cerrar)", m.terminada, m.ToquesUIKit)
	}
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200)
	// Pre-sonda completo:
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass {
		t.Fatalf("precondición: cola=%+v, esperado solo el bypass", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	// Sonda idle directa (bloque pan de despacharToquesUIKit):
	m.DespacharEventoUI()
	t.Logf("tras sonda solo-bypass: refrescando=%v panActivo=%v cola=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques))
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle consumió las coords del bypass como ended del pan y disparó el pull (doble lectura del ítem bypass)")
	}
	if !m.panActivo {
		t.Fatal("la sonda idle cerró el pan consumiendo coords de bypass, esperado sigue vivo (sin consumo como pan)")
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass {
		t.Fatalf("cola tras sonda=%+v, esperado el bypass intacto (la extracción no sacó nada)", m.colaToques)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	// Drenado posterior por producción: el bypass se entrega
	// exactamente una vez por su camino (marca única), sin
	// disparo del pull ni pérdida.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (bypass entregado, no perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez por su camino bypass", m.Mensajes)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el pull disparó al drenar el bypass solo, esperado false en todo el escenario")
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 entrega", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 0 {
		t.Fatalf("Diag de arranques=%d, esperado 0 en todo el escenario", arranquesDiag)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	_ = entregados0
	t.Logf("pull-solo-bypass: sonda no consume coords de bypass como pan; el bypass marca una vez por su camino")
}

// TestPullDespacharSoloBypassLiberadoB143 (caso hipotético de
// B142, tests-only salvo arreglo acotado si hay doble lectura):
// mismo montaje real que B142 (began directo del pan, bucle
// ocupado, cierre sin preservar ⇒ terminada con latch puesto;
// bypass-ended@C encolado DESPUÉS del cierre por la función
// real encolarToqueVista a la VistaPrueba con IMP real) y UNA
// sola manipulación declarada tras el montaje:
// ToquesUIKit=false a mano en el fixture — estado que
// producción solo alcanza en el instante interno del drenado
// FIFO de Paso (maquina.go:1179), NO un camino real completo.
// Con el latch liberado a mano, la sonda DespacharEventoUI()
// superaría el guard y entraría al bloque pan con las coords
// del bypass (tocoPendiente=C): se fija por ejecución si
// consume esas coords como ended del pan (aplicarPan +
// disparo del pull) además de entregarse después el bypass
// por su camino (doble lectura del mismo ítem), o si la
// extracción/exclusión lo deja intacto sin disparo. Si hay
// doble lectura medida, el arreglo mínimo condicionado es no
// entrar al bloque pan cuando el ítem de tocoPendiente es
// bypass (este test queda como su evidencia rojo/verde).
// Sin began intermedio afirmado (fuera de este escenario).
func TestPullDespacharSoloBypassLiberadoB143(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	cerrarEventoPanB27(m)
	if !m.terminada || !m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/true (sin toque al cerrar, sin liberación B138)", m.terminada, m.ToquesUIKit)
	}
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200)
	// MANIPULACIÓN DECLARADA (única): latch=false a mano.
	m.ToquesUIKit = false
	// Pre-sonda completo:
	if !m.terminada || !m.panActivo || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v panActivo=%v latch=%v, esperado true/true/false (latch por manipulación)",
			m.terminada, m.panActivo, m.ToquesUIKit)
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass {
		t.Fatalf("precondición: cola=%+v, esperado solo el bypass", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	// Sonda idle directa con el latch falseado a mano:
	m.DespacharEventoUI()
	t.Logf("tras sonda solo-bypass-liberado: refrescando=%v panActivo=%v cola=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques))
	// Esperado tras el arreglo: la sonda NO consume las coords
	// del bypass como pan (sin disparo, pan sigue vivo) y la
	// extracción excluye el bypass (sigue intacto en cola).
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle consumió las coords del bypass como ended del pan y disparó el pull (doble lectura del ítem bypass)")
	}
	if !m.panActivo {
		t.Fatal("la sonda idle cerró el pan consumiendo coords de bypass, esperado sigue vivo (sin consumo como pan)")
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass {
		t.Fatalf("cola tras sonda=%+v, esperado el bypass intacto (la extracción excluye bypass)", m.colaToques)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	_ = entregados0
	// Drenado posterior por producción: el bypass se entrega
	// exactamente una vez por su camino (marca única), sin
	// disparo del pull ni pérdida.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (bypass entregado, no perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez por su camino bypass", m.Mensajes)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el pull disparó al drenar el bypass solo, esperado false en todo el escenario")
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 entrega", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 0 {
		t.Fatalf("Diag de arranques=%d, esperado 0 en todo el escenario", arranquesDiag)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-solo-bypass-liberado: sonda no consume coords de bypass como pan; el bypass marca una vez por su camino")
}

// TestPullDespacharSinPanBypassB144 (camino panActivo=false con
// bypass pendiente, tests-only salvo arreglo si hay dispatch
// espurio demostrado): secuencia real — began directo del pan
// (captura), ended directo dy=100 que CIERRA el pan por la vía
// directa de B115 (dispara una vez, panActivo=false medido) +
// endRefreshing (apaga) + evento ocupado cerrado sin preservar
// (terminada con latch puesto: sin toque encolado al cerrar no
// hay liberación B138) + bypass-ended@C encolado DESPUÉS por
// encolarToqueVista real (como B142) + UNA manipulación
// declarada: ToquesUIKit=false a mano (única manipulación:
// con el latch puesto la sonda ni entra a evaluar el bloque
// pan; el estado panActivo=false+latch liberado+bypass solo
// no es alcanzable por camino real sin ella — en producción
// el latch se libera solo con toque encolado AL cerrar, y ese
// toque sería el propio bypass drenado en el acto en
// FinalizarEvento—). Pre-sonda asertado completo. Sonda
// DespacharEventoUI() directa: sale en el guard B143
// (pendiente bypass sin ended legado en cola,
// dyld.go:7568-7587, return false :7584-7585) ANTES del
// bloque pan (dyld.go:7588) y de la cadena idle (dyld.go:7598
// en adelante); con panActivo=false el bloque pan tampoco
// habría aplicado — ambas capas quedan fijadas, la ejercida
// aquí es el guard (no panActivo=false como causa única).
// Se fija también ΔToquesEntregados==0 asertado en la sonda
// (base pre-sonda → lectura post-sonda, sin pasos ocultos
// entre ambas salvo la propia sonda) y, tras el drenado por
// producción, la marca del IMP única sin segundo disparo.
// Drenado posterior por producción: el bypass se entrega
// exactamente una vez por su camino (marca del IMP única,
// delta ToquesEntregados==1 en ese tramo, Diag de arranques
// sin delta en sonda+drenado —el único arranque Diag del
// escenario es el disparo legítimo del paso 2, contado como
// base—), refresco nunca re-iniciado, cola vacía.
func TestPullDespacharSinPanBypassB144(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	// Paso 1: pan vivo y ended directo que lo cierra (dispara).
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	enviarPanB27(t, m, "ended", 160, 200)
	if m.panActivo {
		t.Fatal("precondición: el ended directo no cerró el pan (panActivo sigue true)")
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("precondición: el ended directo dy=100 no disparó el pull en la vida del gesto")
	}
	enviarMensajeHLE(t, m, ref, "endRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: endRefreshing no apagó tras el disparo legítimo")
	}
	arranquesBase := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
	}
	if arranquesBase != 1 {
		t.Fatalf("precondición: Diag de arranques=%d, esperado 1 (solo el disparo legítimo del paso 1)", arranquesBase)
	}
	// Paso 2: terminada con latch puesto (sin toque al cerrar)
	// y bypass encolado después, ya en terminada.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	cerrarEventoPanB27(m)
	if !m.terminada || !m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/true (sin liberación sin toque al cerrar)", m.terminada, m.ToquesUIKit)
	}
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200)
	// MANIPULACIÓN DECLARADA (única): latch=false a mano.
	m.ToquesUIKit = false
	// Pre-sonda completo:
	if m.panActivo {
		t.Fatal("precondición: panActivo=true, esperado false (cerrado por camino real en el paso 1)")
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass {
		t.Fatalf("precondición: cola=%+v, esperado solo el bypass", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200) del bypass",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	// Sonda idle directa: sale en el guard B143 (pendiente
	// bypass sin legado) antes del bloque pan; con
	// panActivo=false el bloque pan tampoco habría aplicado.
	m.DespacharEventoUI()
	t.Logf("tras sonda sin-pan-bypass: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (sin entrega en la sonda)", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle disparó el pull sin pan vivo (dispatch espurio por coords de bypass)")
	}
	if m.panActivo {
		t.Fatal("la sonda idle activó el pan sin began (esperado sigue cerrado)")
	}
	if len(m.colaToques) != 1 || !m.colaToques[0].bypass {
		t.Fatalf("cola tras sonda=%+v, esperado el bypass intacto (sin consumo como pan ni extracción)", m.colaToques)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("la sonda marcó %q, esperado ninguna (sin entrega del bypass en la sonda)", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	cerrarEventoPanB27(m)
	// Drenado posterior por producción (AtenderFlujoEventos
	// drena el bypass de cabeza en terminada, B88): marca
	// exactamente una vez, sin segundo disparo del pull.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (bypass entregado, no perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez por su camino bypass", m.Mensajes)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el pull disparó al drenar el bypass solo sin pan, esperado false en todo")
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 entrega", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != arranquesBase {
		t.Fatalf("Diag de arranques total=%d (base=%d), esperado sin delta en sonda+drenado (sin redisparo)", arranquesDiag, arranquesBase)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-sinpan-bypass: sonda sale en el guard B143 sin consumo (Δentregados==0); el bypass marca una vez por su camino sin redisparar")
}

// TestPullDespacharBypassCoordDistintaB145 (caso no medido:
// B141 fue mismo C para ambos; tests-only salvo arreglo si
// hay doble entrega/pérdida/dæsparo espurio atribuible):
// cola [ended-legado@C1, bypass-ended@C2] con C1=(160,180) y
// C2=(160,200) DISTINTAS en terminada con latch liberado por
// camino real (el legado@C1 YA está encolado al cerrar ⇒ la
// liberación condicionada B138 procede sin manipulación).
// La sonda idle consume por tocoPendiente=C2 (último encolado,
// el bypass): el guard B143 busca un ended legado@C2 y no lo
// hay (el legado está a C1≠C2), luego debería salir sin
// consumir — se fija por ejecución, no por lectura. Tras la
// sonda se drena por producción (Ejecutar en terminada →
// AtenderFlujoEventos: drena el legado FIFO primero y el
// bypass después por su camino) y se fija el destino de cada
// ítem con conteos estrictos por tramo (ΔToquesEntregados,
// Diag de arranques, marca del IMP), incluida la posibilidad
// de que el legado@C1 dispare el pull al drenar con el pan
// aún vivo (dy=80>60) — declarado con su conteo exacto si
// ocurre, sin venderlo como «sin disparo» a secas.
func TestPullDespacharBypassCoordDistintaB145(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 180)                            // legado@C1 (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C2 detrás (función real)
	cerrarEventoPanB27(m)
	// Pre-sonda completo (latch liberado por camino real: el
	// legado@C1 estaba encolado al cerrar):
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [legado@C1, bypass@C2]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.bypass || it.x != 160 || it.y != 180 {
		t.Fatalf("precondición legado=%+v, esperado ended (160,180) sin bypass (C1)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || !it.bypass || it.vista != 0x9000 || it.x != 160 || it.y != 200 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000 (C2)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200) del último encolado (bypass@C2)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	// Sonda idle directa: pendiente bypass@C2 sin legado@C2 —
	// el guard B143 debería salir sin consumir nada.
	m.DespacharEventoUI()
	t.Logf("tras sonda bypass-distinto: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle disparó el pull consumiendo coords del bypass (o del legado@C1 por otra ruta), esperado sin disparo en la sonda")
	}
	if !m.panActivo {
		t.Fatal("la sonda idle cerró el pan, esperado sigue vivo (guard B143 sin consumo: no hay legado@C2)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 2 ítems intactos en orden", len(m.colaToques), m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.bypass || it.x != 160 || it.y != 180 {
		t.Fatalf("resto[0]=%+v, esperado el legado@C1 intacto", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || !it.bypass || it.vista != 0x9000 || it.x != 160 || it.y != 200 {
		t.Fatalf("resto[1]=%+v, esperado el bypass@C2 intacto", it)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("la sonda marcó %q, esperado ninguna (sin entrega en la sonda)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (sin entrega en la sonda)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
	}
	if arranquesSonda != 0 {
		t.Fatalf("Diag de arranques tras sonda=%d, esperado 0 (sin disparo en la sonda)", arranquesSonda)
	}
	// Drenado posterior por producción (Ejecutar en terminada
	// → AtenderFlujoEventos: legado FIFO primero, bypass
	// después por su camino): cada ítem exactamente una vez.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (ambos entregados, ninguno perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez (el bypass por su camino, sin doble marca)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 medido: el legado@C1 se entrega por el bloque pan (dyld.go:5380-5391, retorna antes de incrementar), el bypass@C2 incrementa al entregar a su vista (dyld.go:5435); la entrega del legado se observa por Diag/refrescando/pan cerrado, no por el contador", delta)
	}
	// Conteo Diag total fijado tal cual: el disparo, si lo
	// hay, viene del legado@C1 al drenar con el pan vivo
	// (dy=80>60) — NO de la sonda (0) ni del bypass (pan ya
	// cerrado tras el legado). Se aserta el total medido.
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques total=%d, esperado 1 (sonda 0 + legado@C1 al drenar 1 + bypass 0)", arranquesDiag)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras drenar el legado@C1 con pan vivo (dy=80), esperado true")
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el drenado, esperado cerrado por el legado@C1 al drenar")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-bypass-distinto: guard sale sin consumir en sonda; al drenar legado@C1 dispara una vez y bypass@C2 marca una vez")
}

// TestPullDespacharBypassDelanteDistintoB146 (orden inverso de
// B145: bypass primero + sonda idle + coords distintas, no
// medido; tests-only): cola [bypass-ended@C2, ended-legado@C1]
// con C2=(160,200) y C1=(160,180) DISTINTAS en terminada con
// latch liberado por camino real (ambos encolados antes del
// cierre sin preservar ⇒ procede la liberación B138). El
// pendiente (último encolado) es el legado@C1, luego el guard
// B143 (pendiente bypass) no debería salir: se fija por
// ejecución si el bloque pan consume por C1 (dy=80>60) y
// dispara una vez en la sonda, si la extracción saca el
// legado@C1 (el bypass@C2 no coincide en coords y queda
// intacto, tocoPendiente recalculado a él) y si al drenar
// después el bypass se entrega exactamente una vez por su
// camino sin segundo disparo. Montaje MEDIDO: encolar el
// bypass PRIMERO y cerrar sin preservar NO sostiene el orden
// — FinalizarEvento drena el bypass de cabeza en el acto
// (B88): tras el cierre la cola quedó solo con el
// legado@C1 (terminada=false, latch puesto, mensajes=[];
// el evento bypass quedó iniciado sin ejecutar). Por eso la
// vía real no produce [bypass, legado] en terminada y se usa
// la manipulación mínima declarada (punto 3): ambos ítems se
// montan por camino real como en B145 ([legado@C1,
// bypass@C2] en terminada con latch liberado) y luego se
// REORDENA la cola (swap) y se ajusta el espejo
// tocoPendiente al nuevo último (legado@C1) — única
// manipulación, declarada con líneas; la sonda y el drenado
// posteriores son producción sin tocar.
func TestPullDespacharBypassDelanteDistintoB146(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 180)                            // legado@C1 (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C2 detrás (función real)
	cerrarEventoPanB27(m)
	// MANIPULACIÓN DECLARADA (única): reordenar la cola a
	// [bypass@C2, legado@C1] y ajustar el espejo tocoPendiente
	// al nuevo último (legado@C1). El orden inverso por camino
	// real no es montable (ver cabecera: el bypass de cabeza se
	// drena al cerrar, B88). Sin esta reordenación el estado
	// montado es exactamente el de B145.
	m.colaToques[0], m.colaToques[1] = m.colaToques[1], m.colaToques[0]
	m.colaToqueSel, m.colaToqueX, m.colaToqueY = "touchesEnded:withEvent:", 160, 180
	t.Logf("tras cierre+reordenacion declarada: terminada=%v latch=%v panActivo=%v cola=%+v mensajes=%q",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, m.Mensajes)
	// Pre-sonda completo (latch liberado por camino real: el
	// legado@C1 estaba encolado al cerrar):
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [bypass@C2, legado@C1]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || !it.bypass || it.vista != 0x9000 || it.x != 160 || it.y != 200 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000 (C2, primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || it.bypass || it.x != 160 || it.y != 180 {
		t.Fatalf("precondición legado=%+v, esperado ended (160,180) sin bypass (C1, detrás)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 180 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,180) del último encolado (legado@C1)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	// Sonda idle directa: pendiente legado@C1 ⇒ el guard B143
	// no sale; el bloque pan consume por C1 (dy=80>60).
	m.DespacharEventoUI()
	t.Logf("tras sonda bypass-delante: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle no disparó el pull por C1, esperado true una vez (pendiente legado, guard B143 no sale)")
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda idle, esperado cerrado por el bloque pan")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 1 resto (el bypass@C2)", len(m.colaToques), m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || !it.bypass || it.vista != 0x9000 || it.x != 160 || it.y != 200 {
		t.Fatalf("resto=%+v, esperado el bypass@C2 intacto (la extracción sacó el legado@C1)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("tocoPendiente recalculado: pend=%v sel=%q coords=(%v,%v), esperado ended (160,200) del resto bypass",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan idle no incrementa el contador)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
	}
	if arranquesSonda != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d, esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda)
	}
	// Drenado posterior del resto por producción (Ejecutar en
	// terminada → AtenderFlujoEventos drena el bypass por su
	// camino): marca exactamente una vez, sin segundo disparo.
	// Δentregados del tramo == 1 atribuido al bypass (su
	// entrega a la vista destino incrementa, dyld.go:5435; el
	// consumo pan de la sonda retornó antes de incrementar,
	// como en B145).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (bypass entregado, no perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez por su camino bypass", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (solo el bypass; atribuido en B145)", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques total=%d, esperado 1 (sin segundo disparo al drenar el bypass)", arranquesDiag)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco se apagó al drenar el bypass, esperado true sostenido (sin segundo disparo)")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-bypass-delante: sonda consume C1 y dispara una vez; bypass@C2 queda intacto y marca una vez al drenar")
}

// TestPullDespacharBypassDelanteIgualB147 (orden inverso de
// B146 con coords IGUALES, tests-only salvo arreglo si hay
// doble entrega/pérdida demostrada): cola [bypass@C,
// ended-legado@C] con C=(160,200) para AMBOS. Con coords
// iguales la búsqueda por sel+coords ya no distingue por
// coords: en esta orientación separan el escaneo inverso
// (halla primero el legado, último en cola) junto con la
// exclusión !bypass de B141; su necesidad aislada quedó
// fijada en la orientación [legado,bypass] (B141). Montaje
// espejo de B146: ambos ítems por camino real
// como en B141 ([legado@C, bypass@C] en terminada con latch
// liberado B138 sin manipulación) + reordenación declarada
// (swap) a [bypass@C, legado@C] con espejo tocoPendiente a C
// (último encolado = legado; mismas coords/sel que el bypass,
// distinguible solo por flag bypass/vista). El orden inverso
// por camino real no es montable (medido en B146: FinalizarEvento
// drena el bypass de cabeza al cerrar, B88). Se fija por
// ejecución el resultado conjunto: pendiente legado@C ⇒ el
// guard B143 no sale; el bloque pan consume por C (dy=100>60)
// y dispara una vez en la sonda; la extracción por escaneo
// inverso excluyendo bypass saca el legado dejando el
// bypass@C intacto; al
// drenar después, el bypass se entrega exactamente una vez
// por su camino sin segundo disparo.
func TestPullDespacharBypassDelanteIgualB147(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 200)                            // legado@C (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C detrás (función real)
	cerrarEventoPanB27(m)
	// MANIPULACIÓN DECLARADA (única, como B146): reordenar la
	// cola a [bypass@C, legado@C] y ajustar el espejo
	// tocoPendiente a C del nuevo último (legado). Sin la
	// reordenación el estado montado es exactamente el de B141.
	m.colaToques[0], m.colaToques[1] = m.colaToques[1], m.colaToques[0]
	m.colaToqueSel, m.colaToqueX, m.colaToqueY = "touchesEnded:withEvent:", 160, 200
	t.Logf("tras cierre+reordenacion declarada: terminada=%v latch=%v panActivo=%v cola=%+v mensajes=%q",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, m.Mensajes)
	// Pre-sonda completo tras la reordenación:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [bypass@C, legado@C]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000 (primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || it.bypass {
		t.Fatalf("precondición legado=%+v, esperado ended (160,200) sin bypass (detrás)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200) del último encolado (legado@C)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
	}
	if arranquesBase != 0 {
		t.Fatalf("precondición: Diag de arranques=%d, esperado 0 antes de la sonda (base)", arranquesBase)
	}
	// Sonda idle directa: pendiente legado@C ⇒ el guard B143
	// no sale; el bloque pan consume por C (dy=100>60) y la
	// extracción excluyendo bypass saca el legado.
	m.DespacharEventoUI()
	t.Logf("tras sonda bypass-delante-igual: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle no disparó el pull por C, esperado true una vez (pendiente legado, guard B143 no sale)")
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda idle, esperado cerrado por el bloque pan")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 1 resto (el bypass@C)", len(m.colaToques), m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("resto=%+v, esperado el bypass@C intacto (escaneo inverso + exclusión !bypass sacaron el legado pese a coords iguales)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("tocoPendiente recalculado: pend=%v sel=%q coords=(%v,%v), esperado ended (160,200) del resto bypass",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (el bloque pan idle no incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C", arranquesSonda, arranquesBase)
	}
	// Drenado posterior del resto por producción (Ejecutar en
	// terminada → AtenderFlujoEventos drena el bypass por su
	// camino): marca exactamente una vez, sin segundo disparo.
	// Δentregados del tramo == 1 atribuido al bypass (incrementa
	// al entregar a su vista, dyld.go:5435; el consumo pan de la
	// sonda retornó antes de incrementar, como en B145/B146).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (bypass entregado, no perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez por su camino bypass", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (solo el bypass; atribuido en B145)", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques total=%d, esperado 1 (sin segundo disparo al drenar el bypass)", arranquesDiag)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco se apagó al drenar el bypass, esperado true sostenido (sin segundo disparo)")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-bypass-delante-igual: sonda consume C y dispara una vez; escaneo inverso+exclusion saca el legado y el bypass@C marca una vez")
}

// TestPullDespacharBypassMovedB148 (bypass delante de un moved
// sin ended legado, tests-only salvo arreglo si hay doble
// entrega/pérdida/consumo espurio demostrado): cola
// [bypass-ended@C, moved@C] con C=(160,200). El pendiente
// (último encolado) es el moved ⇒ el guard B143 (exige
// pendiente bypass) no debería salir, y el bloque pan del idle
// se enfrenta a las coords del moved: se fija por ejecución si
// consume/aplica pan con esas coords (disparo del pull si
// dy>60), si la extracción por sel touchesEnded encuentra
// candidato (no debería: el bypass-ended queda excluido y el
// moved no es touchesEnded) y qué se entrega de cada ítem al
// drenar después. Montaje: camino real produce [moved@C,
// bypass@C] (moved encolado por EnviarToque con bucle ocupado,
// bypass detrás por encolarToqueVista real; el orden directo
// [bypass, moved] no es montable — el bypass de cabeza se
// drena al cerrar, medido en B146—) y se aplica la reordenación
// declarada de B146 (swap + espejo al moved) como única
// manipulación; sonda y drenado posteriores son producción.
func TestPullDespacharBypassMovedB148(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 200)                            // moved@C (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C detrás (función real)
	cerrarEventoPanB27(m)
	// MANIPULACIÓN DECLARADA (única, como B146/B147): reordenar
	// la cola a [bypass@C, moved@C] y ajustar el espejo
	// tocoPendiente al nuevo último (moved@C). Sin la
	// reordenación el estado montado es [moved@C, bypass@C] en
	// terminada con latch liberado B138 por camino real (el
	// moved ya estaba encolado al cerrar).
	m.colaToques[0], m.colaToques[1] = m.colaToques[1], m.colaToques[0]
	m.colaToqueSel, m.colaToqueX, m.colaToqueY = "touchesMoved:withEvent:", 160, 200
	t.Logf("tras cierre+reordenacion declarada: terminada=%v latch=%v panActivo=%v cola=%+v mensajes=%q",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, m.Mensajes)
	// Pre-sonda completo tras la reordenación:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [bypass@C, moved@C]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000 (primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 200 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,200) sin bypass (detrás)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado moved (160,200) del último encolado",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
	}
	if arranquesBase != 0 {
		t.Fatalf("precondición: Diag de arranques=%d, esperado 0 antes de la sonda (base)", arranquesBase)
	}
	// Sonda idle directa: pendiente moved ⇒ el guard B143 no
	// sale; el bloque pan consume las coords del moved por
	// aplicarPan (dy=100>60) y la extracción no encuentra
	// ningún touchesEnded no-bypass con esas coords.
	m.DespacharEventoUI()
	t.Logf("tras sonda bypass-moved: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle no disparó el pull consumiendo las coords del moved, esperado true una vez (guard B143 no sale con pendiente moved)")
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda idle, esperado cerrado por el bloque pan")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 2 ítems intactos (sin candidato ended que extraer)", len(m.colaToques), m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("resto[0]=%+v, esperado el bypass@C intacto (excluido de la extracción)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 200 || it.bypass {
		t.Fatalf("resto[1]=%+v, esperado el moved@C intacto (su sel no es touchesEnded: nada que extraer)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("tocoPendiente tras sonda: pend=%v sel=%q coords=(%v,%v), esperado moved (160,200) del último resto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (el bloque pan idle no incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por las coords del moved", arranquesSonda, arranquesBase)
	}
	// Drenado posterior por producción (Ejecutar en terminada
	// → AtenderFlujoEventos: bypass primero por su camino,
	// moved después por la cadena genérica con el pan ya
	// cerrado): cada ítem exactamente una vez, sin segundo
	// disparo. Δentregados del tramo == 2 atribuido: bypass
	// incrementa al entregar a su vista (dyld.go:5514) y el
	// moved genérico incrementa en su endpoint de entrega sin
	// handler/con handler (dyld.go:5568/5501; con pan cerrado
	// ya no aplica pan); el consumo pan de la sonda retornó
	// antes de incrementar (como en B145).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (ambos entregados, ninguno perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez (solo el bypass; el moved no marca IMP bypass)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 2 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 2 (bypass + moved, una entrega cada uno; atribución en el comentario del tramo)", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques total=%d, esperado 1 (sin segundo disparo al drenar; el único es el de la sonda)", arranquesDiag)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco se apagó al drenar, esperado true sostenido (sin segundo disparo)")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-bypass-moved: sonda consume coords del moved y dispara una vez sin extraer nada; bypass y moved se entregan una vez c/u al drenar")
}

// TestPullDespacharMovedDelanteBypassB149 (orden inverso de
// B148 sin reordenar, tests-only salvo arreglo si hay doble
// entrega/pérdida/dæsparo espurio demostrado): cola
// [moved@C, bypass-ended@C] con C=(160,200) para ambos. El
// pendiente (último encolado) es el bypass ⇒ el guard B143
// debería salir sin consumir (sin ended legado@C en cola: el
// moved no es touchesEnded). Montaje por camino real SIN
// reordenación (el orden que la vía real produce de forma
// natural): moved encolado PRIMERO por EnviarToque moved con
// bucle ocupado, bypass-ended@C detrás por encolarToqueVista
// real a la VistaPrueba con IMP real, cierre sin preservar
// ⇒ terminada con latch liberado por la condición B138
// (el moved ya estaba encolado al cerrar). Se fija por
// ejecución el resultado de la sonda y el destino de cada
// ítem al drenar después (moved primero por la vía de
// producción con el pan aún vivo —su entrega por el bloque
// pan de enviarToqueSelector puede disparar el pull al
// drenar, conteo Diag declarado si ocurre— y bypass después
// por su camino).
func TestPullDespacharMovedDelanteBypassB149(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 200)                            // moved@C PRIMERO (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C detrás (función real)
	cerrarEventoPanB27(m)
	// Pre-sonda completo (sin reordenación: este es el orden
	// que el camino real produce; latch liberado B138 por el
	// moved ya encolado al cerrar):
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [moved@C, bypass@C]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 200 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,200) sin bypass (primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000 (detrás)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200) del último encolado (bypass@C)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
	}
	if arranquesBase != 0 {
		t.Fatalf("precondición: Diag de arranques=%d, esperado 0 antes de la sonda (base)", arranquesBase)
	}
	// Sonda idle directa: pendiente bypass@C sin ended
	// legado@C ⇒ el guard B143 sale sin consumir nada.
	m.DespacharEventoUI()
	t.Logf("tras sonda moved-delante: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle disparó el pull, esperado sin disparo (guard B143: pendiente bypass sin legado@C)")
	}
	if !m.panActivo {
		t.Fatal("la sonda idle cerró el pan, esperado sigue vivo (guard B143 sin consumo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 2 ítems intactos en orden", len(m.colaToques), m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 200 || it.bypass {
		t.Fatalf("resto[0]=%+v, esperado el moved@C intacto (primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("resto[1]=%+v, esperado el bypass@C intacto (detrás)", it)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (sin entrega en la sonda)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
	}
	if arranquesSonda != 0 {
		t.Fatalf("Diag de arranques tras sonda=%d, esperado 0 (sin disparo en la sonda)", arranquesSonda)
	}
	// Drenado posterior por producción (Ejecutar en terminada
	// → AtenderFlujoEventos: moved primero —con el pan aún
	// vivo su entrega va por el bloque pan de
	// enviarToqueSelector (moved+panActivo se aplica como
	// pan y retorna antes de incrementar, dyld.go:5454-5458),
	// lo que puede disparar el pull al drenar— y bypass
	// después por su camino (incrementa al entregar a su
	// vista, dyld.go:5514)): cada ítem exactamente una vez.
	// Δentregados del tramo == 1 atribuido solo al bypass;
	// la entrega del moved se observa por Diag/refrescando
	// (el bloque moved aplica y retorna sin cerrar el pan:
	// medido pan sigue activo tras el drenado, sin ended que
	// lo cierre en este escenario). El disparo total medido
	// se declara tal cual (aquí: 1, atribuido al drenado del
	// moved, no a la sonda).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (ambos entregados, ninguno perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez (solo el bypass; el moved no marca IMP bypass)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 medido: moved por bloque pan retorna antes de incrementar (dyld.go:5454-5458), bypass incrementa (dyld.go:5514); la entrega del moved se observa por Diag/refrescando (el bloque moved no cierra el pan)", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques total=%d, esperado 1 medido (sonda 0 + moved al drenar 1 + bypass 0)", arranquesDiag)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras drenar el moved con pan vivo (dy=100), esperado true")
	}
	if !m.panActivo {
		t.Fatal("pan cerrado tras el drenado, esperado sigue vivo medido: la entrega del moved por el bloque pan aplica y retorna sin cerrar el pan (un ended legado con bypassVista==0 lo cierra; el bypass ni entra en el bloque pan)")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-moved-delante: guard sale sin consumir en sonda; al drenar moved dispara una vez y bypass marca una vez")
}

// TestPullDespacharBypassMovedDistintoB150 (B148 con coords
// DISTINTAS, tests-only salvo arreglo si hay doble
// entrega/pérdida/dæsparo espurio demostrado): cola
// [bypass-ended@C2, moved@C1] con C1=(160,180) (dy=80 desde
// began (160,100)) y C2=(160,200), el moved como último
// encolado (pendiente moved@C1). El guard B143 (exige
// pendiente bypass) no debería salir; el bloque pan
// consumiría por las coords del moved (C1); la extracción por
// sel touchesEnded+coords C1 excluyendo bypass no encuentra
// candidato (el bypass-ended@C2 sí es touchesEnded pero a
// otras coords y además excluido por bypass; el moved no es
// touchesEnded). Montaje: el camino real produce [moved@C1,
// bypass@C2] (moved primero por EnviarToque con bucle ocupado,
// bypass detrás por encolarToqueVista real; el orden directo
// [bypass, moved] no es montable — el bypass de cabeza se
// drena al cerrar, medido en B146—) ⇒ reordenación declarada
// de B146 (swap + espejo al moved@C1) como única
// manipulación; latch liberado B138 por camino real (el moved
// ya estaba encolado al cerrar sin preservar). Sonda y
// drenado posteriores son producción sin tocar.
func TestPullDespacharBypassMovedDistintoB150(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 180)                            // moved@C1 (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C2 detrás (función real)
	cerrarEventoPanB27(m)
	// MANIPULACIÓN DECLARADA (única, como B146): reordenar la
	// cola a [bypass@C2, moved@C1] y ajustar el espejo
	// tocoPendiente al nuevo último (moved@C1). Sin la
	// reordenación el estado montado es [moved@C1, bypass@C2]
	// en terminada con latch liberado B138 por camino real.
	m.colaToques[0], m.colaToques[1] = m.colaToques[1], m.colaToques[0]
	m.colaToqueSel, m.colaToqueX, m.colaToqueY = "touchesMoved:withEvent:", 160, 180
	t.Logf("tras cierre+reordenacion declarada: terminada=%v latch=%v panActivo=%v cola=%+v mensajes=%q",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, m.Mensajes)
	// Pre-sonda completo tras la reordenación:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [bypass@C2, moved@C1]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000 (C2, primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 180 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,180) sin bypass (C1, detrás)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 180 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado moved (160,180) del último encolado (C1)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
	}
	if arranquesBase != 0 {
		t.Fatalf("precondición: Diag de arranques=%d, esperado 0 antes de la sonda (base)", arranquesBase)
	}
	// Sonda idle directa: pendiente moved@C1 ⇒ el guard B143
	// no sale; el bloque pan consume por C1 (dy=80>60) y la
	// extracción no encuentra touchesEnded legado@C1.
	m.DespacharEventoUI()
	t.Logf("tras sonda bypass-moved-distinto: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle no disparó el pull consumiendo las coords del moved@C1, esperado true una vez (guard B143 no sale con pendiente moved)")
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda idle, esperado cerrado por el bloque pan idle")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 2 ítems intactos (sin candidato ended@C1 que extraer)", len(m.colaToques), m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("resto[0]=%+v, esperado el bypass@C2 intacto (no coincide en coords y excluido por bypass)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 180 || it.bypass {
		t.Fatalf("resto[1]=%+v, esperado el moved@C1 intacto (su sel no es touchesEnded)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 180 {
		t.Fatalf("tocoPendiente tras sonda: pend=%v sel=%q coords=(%v,%v), esperado moved (160,180) del último resto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (el bloque pan idle no incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	// Drenado posterior por producción (Ejecutar en terminada
	// → AtenderFlujoEventos: bypass primero por su camino,
	// moved después por la cadena genérica con el pan ya
	// cerrado por la sonda): cada ítem exactamente una vez,
	// sin segundo disparo. Δentregados del tramo == 2
	// atribuido: bypass incrementa al entregar a su vista
	// (dyld.go:5514) y moved genérico incrementa en su
	// endpoint de entrega con handler
	// (dyld.go:5580); el consumo pan de la sonda retornó
	// antes de incrementar, como en B145.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (ambos entregados, ninguno perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez (solo el bypass; el moved no marca IMP bypass)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 2 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 2 (bypass + moved, una entrega cada uno; atribución en el comentario del tramo)", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques total=%d, esperado 1 (sin segundo disparo al drenar; el único es el de la sonda)", arranquesDiag)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco se apagó al drenar, esperado true sostenido (sin segundo disparo)")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado (sin began intermedio en este escenario)")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-bypass-moved-distinto: sonda consume C1 y dispara una vez sin extraer nada; bypass@C2 y moved@C1 se entregan una vez c/u")
}

// TestPullDespacharMovedDelanteDistintoB151 (espejo de B149
// con coords DISTINTAS, tests-only salvo arreglo si hay
// doble entrega/pérdida/dæsparo espurio demostrado): cola
// [moved@C1, bypass-ended@C2] con C1=(160,180) (dy=80 desde
// began (160,100)) y C2=(160,200). El pendiente (último
// encolado) es el bypass@C2 ⇒ el guard B143 debería salir sin
// consumir (sin ended legado@C2 en cola: el moved@C1 no es
// touchesEnded y está a otras coords). Montaje SIN
// reordenación — el orden que el camino real produce de forma
// natural: began directo del pan (captura real), bucle
// ocupado, moved@C1 encolado PRIMERO por EnviarToque moved,
// bypass-ended@C2 detrás por encolarToqueVista real a la
// VistaPrueba con IMP real, cierre sin preservar ⇒ terminada
// con latch liberado B138 por camino real (el moved@C1 ya
// estaba encolado al cerrar). Se fija por ejecución el
// resultado de la sonda y el destino de cada ítem al drenar
// después (moved primero con el pan aún vivo —su entrega por
// el bloque pan de enviarToqueSelector puede disparar el
// pull al drenar, conteo Diag atribuido al tramo moved si
// ocurre, como en B149— y bypass después por su camino).
func TestPullDespacharMovedDelanteDistintoB151(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 180)                            // moved@C1 PRIMERO (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C2 detrás (función real)
	cerrarEventoPanB27(m)
	// Pre-sonda completo (sin reordenación: orden natural del
	// camino real; latch liberado B138 por el moved ya
	// encolado al cerrar):
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo {
		t.Fatal("precondición: panActivo=false tras el cierre, esperado true (sigue vivo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [moved@C1, bypass@C2]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 180 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,180) sin bypass (C1, primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000 (C2, detrás)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200) del último encolado (bypass@C2)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
	}
	if arranquesBase != 0 {
		t.Fatalf("precondición: Diag de arranques=%d, esperado 0 antes de la sonda (base)", arranquesBase)
	}
	// Sonda idle directa: pendiente bypass@C2 sin ended
	// legado@C2 ⇒ el guard B143 sale sin consumir nada.
	m.DespacharEventoUI()
	t.Logf("tras sonda moved-delante-distinto: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle disparó el pull, esperado sin disparo (guard B143: pendiente bypass sin legado@C2)")
	}
	if !m.panActivo {
		t.Fatal("la sonda idle cerró el pan, esperado sigue vivo (guard B143 sin consumo)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 2 ítems intactos en orden moved-primero/bypass-detrás", len(m.colaToques), m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 180 || it.bypass {
		t.Fatalf("resto[0]=%+v, esperado el moved@C1 intacto (primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("resto[1]=%+v, esperado el bypass@C2 intacto (detrás)", it)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (sin entrega en la sonda)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
	}
	if arranquesSonda != 0 {
		t.Fatalf("Diag de arranques tras sonda=%d, esperado 0 (sin disparo en la sonda)", arranquesSonda)
	}
	// Drenado posterior por producción (Ejecutar en terminada
	// → AtenderFlujoEventos: moved primero —con el pan aún
	// vivo su entrega va por el bloque pan de
	// enviarToqueSelector (moved+panActivo se aplica como
	// pan y retorna antes de incrementar, dyld.go:5454-5458
	// en esta rama)— y bypass después por su camino con
	// handler a la vista destino (incrementa,
	// dyld.go:5514)): cada ítem exactamente una vez.
	// Δentregados del tramo == 1 atribuido solo al bypass
	// (endpoint con handler a su vista); la entrega del moved
	// se observa por Diag/refrescando (el bloque moved aplica
	// y retorna sin cerrar el pan, medido en B149). El
	// disparo total medido se declara tal cual (aquí: 1,
	// atribuido al drenado del moved por C1, no a la sonda).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	drenarTerminadaB127(t, m)
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (ambos entregados, ninguno perdido en silencio)", len(m.colaToques))
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez (solo el bypass; el moved no marca IMP bypass)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 medido: moved por bloque pan retorna antes de incrementar (dyld.go:5454-5458), bypass incrementa en su endpoint con handler (dyld.go:5514); la entrega del moved se observa por Diag/refrescando", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != 1 {
		t.Fatalf("Diag de arranques total=%d, esperado 1 medido (sonda 0 + moved al drenar por C1 1 + bypass 0)", arranquesDiag)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras drenar el moved con pan vivo (dy=80), esperado true")
	}
	if !m.panActivo {
		t.Fatal("pan cerrado tras el drenado, esperado sigue vivo medido: la entrega del moved por el bloque pan aplica y retorna sin cerrar el pan (solo un ended legado con bypassVista==0 lo cierra, dyld.go:5460-5473)")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-moved-delante-distinto: guard sale sin consumir en sonda; al drenar moved@C1 dispara una vez y bypass@C2 marca una vez")
}

// TestPullDespacharSinPanMovedBypassB152 (B144 con moved
// delante del bypass y coords DISTINTAS, tests-only salvo
// arreglo si hay doble entrega/pérdida/dæsparo espurio
// demostrado): cola [moved@C1, bypass-ended@C2] con
// C1=(160,180) y C2=(160,200), pan YA CERRADO por camino real
// antes de la sonda. Secuencia real SIN manipulación en este
// orden exacto (patrón B144 + montaje B151):
//  1. began directo del pan (captura real);
//  2. ended directo (sin evento ocupado abierto) que dispara
//     el pull una vez y cierra el pan (panActivo=false
//     medido); endRefreshing lo apaga (base Diag == 1);
//  3. evento ocupado abierto, moved@C1 encolado PRIMERO por
//     EnviarToque moved, bypass-ended@C2 detrás por
//     encolarToqueVista real (IMP real que marca);
//  4. cierre del ocupado sin preservar ⇒ terminada con latch
//     liberado por la condición B138 por camino real (el
//     moved ya estaba encolado al cerrar; sin tocar el latch
//     a mano, a diferencia de B144).
//
// Fixture declarado además: stub terminante Thumb
// (bx lr = 0x4770 en 0x7100, entrada 0x7101) para el IMP
// touchesMoved (sin él el evento genérico del moved no
// termina nunca en el fixture B27 — memoria a cero— y el
// bypass FIFO detrás no saldría jamás; medido con 200000
// pasos: cola=1 retenida, mensajes=[]). Sin ese stub el
// drenado se declara bloqueado por el fixture, no por
// producción.
//
// El pendiente es el bypass@C2: el guard B143 debería salir
// sin consumir (sin ended legado@C2 en cola). Se fija por
// ejecución el resultado de la sonda y el destino de cada
// ítem al drenar después (moved primero a la cadena genérica
// con el pan ya cerrado, sin redisparar; bypass después por
// su camino con marca única).
func TestPullDespacharSinPanMovedBypassB152(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	// FIXTURE DECLARADO: stub terminante Thumb para el IMP
	// touchesMoved de VistaPrueba (0x7101 = Thumb sobre
	// 0x7100: bx lr = 0x4770). El stub del fixture B27 apunta
	// a memoria a cero sin retorno — medido: sin este stub el
	// evento genérico del moved no termina (200000 pasos,
	// eventoActivo=true, el bypass retenido en cola sin
	// entregar) y el drenado FIFO no puede continuar. Con el
	// stub, la entrega genérica del moved es producción real
	// hasta su retorno.
	m.Memoria.Escribir16(0x7100, 0x4770) // bx lr (Thumb)
	// Paso 1-2: pan vivo, ended directo que dispara y cierra.
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	enviarPanB27(t, m, "ended", 160, 200)
	if m.panActivo {
		t.Fatal("precondición: el ended directo no cerró el pan (panActivo sigue true)")
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("precondición: el ended directo dy=100 no disparó el pull en la vida del gesto")
	}
	enviarMensajeHLE(t, m, ref, "endRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: endRefreshing no apagó tras el disparo legítimo")
	}
	arranquesBase := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
	}
	if arranquesBase != 1 {
		t.Fatalf("precondición: Diag de arranques=%d, esperado 1 (solo el disparo legítimo del cierre del pan)", arranquesBase)
	}
	// Paso 3-4: ocupado, moved@C1 primero y bypass@C2 detrás
	// encolados, cierre sin preservar (liberación B138 real).
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 180)                            // moved@C1 PRIMERO (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C2 detrás (función real)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje sin-pan: terminada=%v latch=%v panActivo=%v cola=%+v mensajes=%q",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, m.Mensajes)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real, sin tocar el latch)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true, esperado false (cerrado por camino real en el paso 2)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [moved@C1, bypass@C2]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 180 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,180) sin bypass (C1, primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000 (C2, detrás)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado ended (160,200) del último encolado (bypass@C2)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle (tras endRefreshing)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	// Sonda idle directa: pendiente bypass@C2 sin legado@C2
	// ⇒ sale en el guard B143 antes del bloque pan (y con
	// panActivo=false el bloque pan tampoco aplicaría).
	m.DespacharEventoUI()
	t.Logf("tras sonda sin-pan-moved-bypass: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle disparó el pull sin pan vivo (dispatch espurio por coords), esperado false")
	}
	if m.panActivo {
		t.Fatal("la sonda idle activó el pan sin began (esperado sigue cerrado)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 2 ítems intactos en orden moved-primero/bypass-detrás", len(m.colaToques), m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 180 || it.bypass {
		t.Fatalf("resto[0]=%+v, esperado el moved@C1 intacto (primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("resto[1]=%+v, esperado el bypass@C2 intacto (detrás)", it)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("la sonda marcó %q, esperado ninguna (sin entrega en la sonda)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (sin entrega en la sonda)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta en la sonda", arranquesSonda, arranquesBase)
	}
	// Drenado posterior por producción (Ejecutar en terminada
	// → AtenderFlujoEventos: moved primero por la cadena
	// genérica con el pan ya cerrado —endpoint con handler
	// (IMP de touchesMoved ≠ 0 en este fixture), dyld.go:5580
	// en esta rama— y bypass después por su camino con
	// handler a la vista destino, dyld.go:5514): cada ítem
	// exactamente una vez, sin redisparo del pull.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	// Drenado manual paso a paso (misma vía de producción que
	// drenarTerminadaB127, con presupuesto amplio: el evento
	// del moved genérico consume pasos antes de que el bypass
	// pueda salir de la cola; el helper de 600 se quedó corto
	// medido — quedaba 1 ítem—).
	pasosDrenado := 0
	for pasosDrenado < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasosDrenado++
	}
	t.Logf("drenado sin-pan-moved-bypass: pasos=%d cola=%d eventoActivo=%v mensajes=%q",
		pasosDrenado, len(m.colaToques), m.EventoActivo, m.Mensajes)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("el drenado no vació la cola ni cerró el evento: quedan %d ítems, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasosDrenado)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez (solo el bypass; el moved no marca IMP bypass)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 2 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 2 (moved genérico con handler dyld.go:5580 + bypass dyld.go:5514, una entrega cada uno)", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != arranquesBase {
		t.Fatalf("Diag de arranques total=%d (base=%d), esperado sin delta en sonda+drenado (sin redisparo con el pan cerrado)", arranquesDiag, arranquesBase)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el pull redisparó al drenar sin pan vivo, esperado false sostenido en todo tras endRefreshing")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado (sin began intermedio en este escenario)")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-sinpan-moved-bypass: sonda en guard sin consumo; moved genérico y bypass se entregan una vez c/u sin redisparar")
}

// TestPullDespacharSinPanBypassMovedB153 (espejo de B150 sin
// pan, tests-only salvo arreglo si hay doble
// entrega/pérdida/dæsparo espurio demostrado): cola
// [bypass-ended@C2, moved@C1] con C2=(160,200) y C1=(160,180),
// pan YA CERRADO por camino real y pendiente moved@C1 (último
// encolado tras la reordenación). El guard B143 exige
// pendiente bypass ⇒ no sale por ahí; el bloque pan exige
// panActivo ⇒ tampoco consume: se fija por ejecución qué
// hace la sonda (¿cae a la cadena idle de abajo sin despachar
// nada en C1 en este fixture, o consume otra cosa?) y qué se
// entrega de cada ítem al drenar después. MEDIDO pre-arreglo:
// la sonda SÍ caía al fallback idle y sintetizaba un
// touchesEnded genérico con las coords C1 del moved (IMP
// genérico de VistaPrueba = el que marca BYPASS en este
// fixture), dando doble marca al drenar después el bypass
// real — doble lectura del bloque idle. ARREGLO mínimo
// condicionado: el fallback de tap no sintetiza el evento
// genérico cuando el pendiente no es touchesEnded. Tras el
// arreglo la sonda sale sin consumo (ni guard ni pan ni
// fallback) y cada ítem se entrega una vez al drenar. Secuencia de montaje
// EXACTA (B152 + swap de B150, sin tocar el latch):
//  1. began directo del pan (captura real);
//  2. ended directo sin evento ocupado abierto que dispara
//     una vez y cierra el pan (panActivo=false medido) +
//     endRefreshing (base Diag total == 1 asertada);
//  3. evento ocupado abierto, moved@C1 encolado PRIMERO por
//     EnviarToque moved, bypass-ended@C2 detrás por
//     encolarToqueVista real (IMP real que marca);
//  4. cierre sin preservar ⇒ terminada con latch liberado
//     B138 por camino real (el moved ya estaba encolado);
//  5. REORDENACIÓN DECLARADA (swap + espejo a C1 del moved,
//     única manipulación: el orden directo [bypass, moved]
//     no es montable, medido en B146).
//
// Fixture declarado (como B152): stub Thumb bx lr para el IMP
// touchesMoved 0x7101 — sin él el evento genérico del moved
// no termina en el fixture B27 (medido en B152: 200000 pasos,
// bypass retenido) y el drenado no completaría.
func TestPullDespacharSinPanBypassMovedB153(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)
	// FIXTURE DECLARADO (como B152): stub Thumb terminante
	// para el IMP touchesMoved (0x7101 = Thumb sobre 0x7100).
	m.Memoria.Escribir16(0x7100, 0x4770) // bx lr (Thumb)
	// Paso 1-2: pan vivo, ended directo que dispara y cierra.
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v latch=%v, esperado true/true", m.panActivo, m.ToquesUIKit)
	}
	enviarPanB27(t, m, "ended", 160, 200)
	if m.panActivo {
		t.Fatal("precondición: el ended directo no cerró el pan (panActivo sigue true)")
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("precondición: el ended directo dy=100 no disparó el pull en la vida del gesto")
	}
	enviarMensajeHLE(t, m, ref, "endRefreshing", 0, 0, 0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: endRefreshing no apagó tras el disparo legítimo")
	}
	arranquesBase := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
	}
	if arranquesBase != 1 {
		t.Fatalf("precondición: Diag de arranques=%d, esperado 1 (solo el disparo legítimo del cierre del pan)", arranquesBase)
	}
	// Paso 3-4: ocupado, moved@C1 primero y bypass@C2 detrás
	// encolados, cierre sin preservar (liberación B138 real,
	// sin tocar el latch a mano).
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 180)                            // moved@C1 PRIMERO (vía real, encolado)
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200) // bypass@C2 detrás (función real)
	cerrarEventoPanB27(m)
	// MANIPULACIÓN DECLARADA (única, como B150): reordenar la
	// cola a [bypass@C2, moved@C1] y ajustar el espejo
	// tocoPendiente al nuevo último (moved@C1). El cierre del
	// pan (pasos 1-2) ocurre ANTES de esta reordenación.
	m.colaToques[0], m.colaToques[1] = m.colaToques[1], m.colaToques[0]
	m.colaToqueSel, m.colaToqueX, m.colaToqueY = "touchesMoved:withEvent:", 160, 180
	t.Logf("tras montaje+reordenacion declarada: terminada=%v latch=%v panActivo=%v cola=%+v mensajes=%q",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, m.Mensajes)
	// Pre-sonda completo tras la reordenación:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real, sin tocar el latch)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true, esperado false (cerrado por camino real en el paso 2)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("precondición: cola=%+v, esperado [bypass@C2, moved@C1]", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("precondición bypass=%+v, esperado ended (160,200) bypass a 0x9000 (C2, primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 180 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,180) sin bypass (C1, detrás)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 180 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado moved (160,180) del último encolado (C1)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda idle (tras endRefreshing)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	// Sonda idle directa: pendiente moved (guard B143 no sale)
	// y panActivo=false (bloque pan no consume): se fija si la
	// cadena idle de abajo despacha algo en C1 o sale sin
	// consumo (en este fixture solo hay scroll+refresh+botón
	// hijo B27, declarado).
	m.DespacharEventoUI()
	t.Logf("tras sonda sin-pan-bypass-moved: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle disparó el pull sin pan vivo (dispatch espurio por coords), esperado false")
	}
	if m.panActivo {
		t.Fatal("la sonda idle activó el pan sin began (esperado sigue cerrado)")
	}
	if len(m.colaToques) != 2 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 2 ítems intactos en orden [bypass@C2, moved@C1]", len(m.colaToques), m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 200 || !it.bypass || it.vista != 0x9000 {
		t.Fatalf("resto[0]=%+v, esperado el bypass@C2 intacto (primero)", it)
	}
	if it := m.colaToques[1]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 180 || it.bypass {
		t.Fatalf("resto[1]=%+v, esperado el moved@C1 intacto (detrás)", it)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("la sonda marcó %q, esperado ninguna (sin entrega en la sonda; la cadena idle no despachó en C1)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (sin entrega en la sonda)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base 1 en la sonda", arranquesSonda, arranquesBase)
	}
	// Drenado posterior por producción (Ejecutar en terminada
	// → AtenderFlujoEventos: bypass primero por su camino con
	// handler a la vista destino, dyld.go:5514 en esta rama;
	// moved después por la cadena genérica con el pan ya
	// cerrado —endpoint con handler (IMP≠0), dyld.go:5580—):
	// cada ítem exactamente una vez, sin redisparo del pull.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasosDrenado := 0
	for pasosDrenado < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasosDrenado++
	}
	t.Logf("drenado sin-pan-bypass-moved: pasos=%d cola=%d eventoActivo=%v mensajes=%q",
		pasosDrenado, len(m.colaToques), m.EventoActivo, m.Mensajes)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("el drenado no vació la cola ni cerró el evento: quedan %d ítems, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasosDrenado)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez (solo el bypass; el moved no marca IMP bypass)", m.Mensajes)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 2 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 2 (bypass dyld.go:5514 + moved genérico con handler dyld.go:5580, una entrega cada uno)", delta)
	}
	arranquesDiag := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesDiag++
		}
	}
	if arranquesDiag != arranquesBase {
		t.Fatalf("Diag de arranques total=%d (base=%d), esperado sin delta en sonda+drenado (sin redisparo con el pan cerrado)", arranquesDiag, arranquesBase)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el pull redisparó al drenar sin pan vivo, esperado false sostenido en todo tras endRefreshing")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado (sin began intermedio en este escenario)")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-sinpan-bypass-moved: sonda sin consumo (ni guard ni pan); bypass y moved se entregan una vez c/u sin redisparar")
}

// TestIdleControlesPendienteMovedB154 (residuo 2c de B153,
// tests-only salvo movimiento de la guarda si hay síntesis
// espuria demostrada): la cadena de controles idle (botón
// primero, dyld.go:7621 en esta rama) se ejecuta antes de la
// guarda B153 previa al fallback de tap y tampoco mira el sel
// del pendiente: despacharBotonUIKit solo hace hit-test por
// coords. Escenario: moved pendiente con coords C1=(80,120)
// DENTRO del frame efectivo del botón del fixture B27
// (20,100 120x44, sin offset de scroll), sin pan
// (panActivo=false: nunca hubo began en este test), en
// terminada con latch liberado B138 por camino real (bucle
// ocupado + moved encolado + cierre sin preservar, sin tocar
// el latch). CONTROL POSITIVO en el mismo test: el MISMO
// moved@C1 entregado por producción (drenado FIFO) va a la
// cadena genérica SIN despachar el botón (la entrega de
// touchesMoved no pasa por despacharBotonUIKit, que en
// enviarToqueSelector solo corre para touchesEnded) — ese
// control separa "coords fuera del botón" de "la sonda guardó
// el sel". Observable del botón: conteo Diag "UIControl
// accion:" (despacharBotonUIKit incrementa EventosBucle y
// registra ese Diag al iniciar el evento de la acción,
// dyld.go:6083-6087 en esta rama) + EventoActivo iniciado.
// Fixture declarado (como B152): stubs terminantes bx lr para
// el IMP touchesMoved (Thumb 0x4770@0x7100) y para la acción
// del botón (ARM bx lr@0x7000), sin los cuales los eventos
// iniciados marcharían memoria a cero sin terminar.
func TestIdleControlesPendienteMovedB154(t *testing.T) {
	m, _, boton := crearPullB115(t, true, true, 0)
	_ = boton
	// FIXTURE DECLARADO: stubs terminantes (ver cabecera).
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb)
	m.Memoria.Escribir32(0x7000, 0xE12FFF1E) // accion: del botón: bx lr (ARM)
	if m.panActivo {
		t.Fatal("precondición: pan activo sin began en este escenario, esperado false")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 80, 120) // moved@C1 dentro del botón (vía real, encolado)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 80 || it.y != 120 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (80,120) sin bypass dentro del botón (20,100 120x44)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado moved (80,120)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0 := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUI0++
		}
	}
	if controlUI0 != 0 {
		t.Fatalf("precondición: Diag UIControl=%d, esperado 0 antes de la sonda (botón intacto)", controlUI0)
	}
	// Sonda idle directa: la cadena de controles corre ANTES
	// de la guarda B153 previa al fallback; con el arreglo
	// (guarda movida antes de la cadena) debe salir sin
	// consumir: sin evento del botón iniciado.
	m.DespacharEventoUI()
	t.Logf("tras sonda moved-sobre-boton: eventoActivo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	controlUISonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUISonda++
		}
	}
	if controlUISonda != controlUI0 {
		t.Fatalf("la sonda idle despachó el botón con coords de un moved pendiente (tap espurio): Diag UIControl %d->%d, esperado sin delta", controlUI0, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda idle inició un evento (botón), esperado ninguno activo tras la sonda")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (despacharBotonUIKit incrementa EventosBucle al entregar)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if m.panActivo {
		t.Fatal("la sonda idle activó el pan sin began (esperado sigue cerrado)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto", m.colaToques)
	}
	// Drenado posterior por producción (CONTROL POSITIVO): el
	// moved@C1 se entrega una vez a la cadena genérica
	// (endpoint con handler, dyld.go:5580 en esta rama, con el
	// stub Thumb declarado) SIN despachar el botón: Diag
	// UIControl sigue en 0 en todo el escenario.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasosDrenado := 0
	for pasosDrenado < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasosDrenado++
	}
	t.Logf("drenado moved-sobre-boton: pasos=%d cola=%d eventoActivo=%v mensajes=%q",
		pasosDrenado, len(m.colaToques), m.EventoActivo, m.Mensajes)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("el drenado no vació la cola ni cerró el evento: quedan %d ítems, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasosDrenado)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (moved genérico con handler, dyld.go:5580)", delta)
	}
	controlUITotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUITotal++
		}
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl total=%d, esperado 0 en todo el escenario (ni la sonda ni el drenado del moved despachan el botón)", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el moved genérico no marca; el botón nunca se entregó)", m.Mensajes)
	}
	t.Logf("idle-controles-moved: la sonda no sintetiza tap sobre el botón con pendiente moved; el moved se entrega genérico una vez")
}

// TestIdlePendienteBeganB155 (tercer sel del pendiente:
// touchesBegan sobre botón con hit positivo y sin pan,
// tests-only salvo arreglo si la sonda consume el began o la
// guarda impide algo legítimo medido): la guarda B153/B154
// (pendiente sel != touchesEnded ⇒ return false antes de la
// cadena de controles) cubre también el began, pero solo
// estaba medida con moved (B153/B154) y con ended (fallback
// preservado). Escenario espejo de B154 cambiando el sel a
// began: began@C1=(80,120) DENTRO del frame del botón del
// fixture B27 verificado POR OBSERVABLE leído del modelo
// (HLE.Botones[0x5000]: X/Y/Ancho/Alto, Target/Accion;
// offset de scroll 0 ⇒ frame efectivo = frame), como único
// encolado/pendiente en terminada sin pan (panActivo=false:
// el began está encolado, aún no entregado, luego no ha
// podido armar el pan), latch liberado B138 por camino real
// (bucle ocupado + began encolado por EnviarToqueInicio sin
// entregar + cierre sin preservar, sin tocar el latch).
// CONTROL POSITIVO en el mismo test: ese mismo began@C1
// entregado por producción (drenado FIFO) ARMA el pan sobre
// el scroll (captura began de enviarToqueSelector,
// scrollPanCandidato; retorna sin evento ni contador) y NO
// dispara la acción del botón (en este modelo la acción solo
// corre para touchesEnded); el ended@C1 posterior por
// producción (mismas coords: tap sin desplazamiento, cae del
// bloque pan al botón) SÍ dispara la acción exactamente una
// vez. Fixture declarado (como B152/B154): stubs terminantes
// bx lr para touchesMoved Thumb 0x4770@0x7100 (compartida por
// began 0x7102: misma base efectiva) y para la acción del
// botón ARM @0x7000.
func TestIdlePendienteBeganB155(t *testing.T) {
	m, _, _ := crearPullB115(t, true, true, 0)
	// FIXTURE DECLARADO: stubs terminantes (ver cabecera).
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved/began: bx lr (Thumb)
	m.Memoria.Escribir32(0x7000, 0xE12FFF1E) // accion: del botón: bx lr (ARM)
	// Frame del botón leído POR OBSERVABLE del modelo:
	boton := m.HLE.Botones[0x5000]
	if boton == nil {
		t.Fatal("precondición: HLE.Botones[0x5000] no existe en el fixture B27")
	}
	if boton.X != 20 || boton.Y != 100 || boton.Ancho != 120 || boton.Alto != 44 || boton.Target == 0 || boton.Accion == "" {
		t.Fatalf("precondición frame botón=%+v, esperado (20,100,120,44) con target/accion", boton)
	}
	// C1=(80,120) dentro del frame efectivo (offset de scroll 0
	// en este fixture; la sonda y el drenado usan esas coords).
	if !(80 >= boton.X && 80 <= boton.X+boton.Ancho && 120 >= boton.Y && 120 <= boton.Y+boton.Alto) {
		t.Fatalf("precondición: C1=(80,120) fuera del frame del botón leído (%v,%v %vx%v)", boton.X, boton.Y, boton.Ancho, boton.Alto)
	}
	if m.panActivo {
		t.Fatal("precondición: pan activo sin began entregado, esperado false")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 80, 120) // began@C1 encolado sin entregar (vía real)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true con el began aún encolado sin entregar, esperado false (sin armar)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 80 || it.y != 120 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (80,120) sin bypass dentro del botón", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado began (80,120)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0 := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUI0++
		}
	}
	if controlUI0 != 0 {
		t.Fatalf("precondición: Diag UIControl=%d, esperado 0 antes de la sonda (botón intacto)", controlUI0)
	}
	// Sonda idle directa sobre el began pendiente: guard B143
	// no sale (pendiente no bypass), el bloque pan idle no
	// entra (panActivo=false), la guarda B153/B154
	// (pendiente != touchesEnded) retorna antes de la cadena.
	m.DespacharEventoUI()
	t.Logf("tras sonda began-sobre-boton: eventoActivo=%v panActivo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.EventoActivo, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	controlUISonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUISonda++
		}
	}
	if controlUISonda != controlUI0 {
		t.Fatalf("la sonda idle despachó el botón con un began pendiente (síntesis espuria): Diag UIControl %d->%d, esperado sin delta", controlUI0, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda idle inició un evento, esperado ninguno activo tras la sonda")
	}
	if m.panActivo {
		t.Fatal("la sonda idle armó el pan desde el began encolado, esperado sigue desarmado (sin entrega del began)")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (sin consumo del began)", delta)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto", m.colaToques)
	}
	// CONTROL POSITIVO (tramo began): el mismo began@C1
	// entregado por producción ARMA el pan sobre el scroll
	// (captura began en enviarToqueSelector, retorna antes de
	// incrementar y sin evento) y NO dispara la acción.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d ítems, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo {
		t.Fatal("el began drenado no armó el pan sobre el scroll (esperado captura began con panActivo=true)")
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (la captura de pan retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0 (sin acción de botón)", delta)
	}
	controlUIBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUIBegan++
		}
	}
	if controlUIBegan != 0 {
		t.Fatalf("Diag UIControl tras drenar el began=%d, esperado 0 (el began no dispara la acción)", controlUIBegan)
	}
	// CONTROL POSITIVO (tramo ended): el ended@C1 posterior
	// por producción (mismas coords: tap sin desplazamiento)
	// cae del bloque pan al botón y dispara la acción
	// exactamente una vez.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 80, 120)
	pasos2 := 0
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		t.Fatalf("el evento de la acción del botón no terminó (pasos=%d)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended sin desplazamiento, esperado cerrado (tap)")
	}
	controlUITotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUITotal++
		}
	}
	if controlUITotal != 1 {
		t.Fatalf("Diag UIControl total=%d, esperado exactamente 1 (solo el ended posterior, nunca la sonda ni el began)", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo ended: delta EventosBucle=%d, esperado exactamente 1 (el botón incrementa al iniciar la acción)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo ended: delta ToquesEntregados=%d, esperado 0 (la entrega al botón retorna antes de incrementar)", delta)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (began entregado una vez; el ended fue directo)", len(m.colaToques))
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (la acción stub no marca; sin síntesis espuria)", m.Mensajes)
	}
	t.Logf("idle-pendiente-began: sonda sin consumo; el began arma el pan al drenar y el ended dispara la acción una sola vez")
}

// TestIdleBeganPanActivoB156 (contrafactual de B155: pan YA
// armado + segundo began pendiente, tests-only salvo arreglo
// si hay doble entrega/pérdida/consumo espurio demostrado
// atribuible al bloque pan/guarda): secuencia real sin
// manipular latch ni panActivo —
//
//	(a) began@C0=(160,100) entregado directo que ARMA el pan
//	    (captura scrollPanCandidato; panActivo=true con origen
//	    C0 leído de los campos del modelo);
//	(b) evento ocupado abierto y segundo began@C2=(160,200)
//	    encolado SIN entregar por EnviarToqueInicio con bucle
//	    ocupado (dy=100>60 desde C0);
//	(c) cierre sin preservar ⇒ terminada con latch liberado
//	    B138 por camino real (el began@C2 ya estaba encolado
//	    al cerrar).
//
// Traza corregida tras el RECHAZO del crítico modo B a la
// primera entrega de este caso (que endurecía el consumo
// como esperado): un began pendiente es un gesto NUEVO — su
// entrega real jamás aplica el pan anterior (captura began
// de enviarToqueSelector: panActivo=false, rearme con origen
// nuevo, panRefrescoHecho=false, sin aplicarPan), a
// diferencia del moved pendiente, que sí es desplazamiento
// del gesto armado (B148). MEDIDO pre-arreglo: la sonda
// disparaba el pullrefresh del gesto anterior con las coords
// del began ajeno (dy=100>60 vía aplicarPan) y lo mutaba —
// defecto. ARREGLO mínimo: guarda de sel SOLO para began
// junto al guard B143, antes del bloque pan: con pendiente
// touchesBegan la sonda retorna false sin consumir (pan
// sigue armado con origen C0 intacto); moved/ended y el
// resto de la ruta quedan intactos. Rojo pre-arreglo literal
// en B.md §B156. Tras el arreglo: sonda sin consumo, el
// began@C2 se entrega una vez al drenar y rearme con origen
// C2 sin aplicar el pan anterior, y el ended de cierre a
// (160,240) cierra sin redisparar (Diag total == 0).
func TestIdleBeganPanActivoB156(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	// (a) Began directo que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo {
		t.Fatal("precondición: el began directo no armó el pan (panActivo=false)")
	}
	if m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("precondición origen pan=(%v,%v), esperado C0=(160,100)", m.panX0, m.panY0)
	}
	// (b)+(c): ocupado, segundo began encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 200) // began@C2 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,100) del primer began",
			m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C2", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 160 || it.y != 200 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (160,200) sin bypass (C2)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado began (160,200) del último encolado (C2)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUI0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d, esperado 0/0 antes de la sonda", arranquesBase, controlUI0)
	}
	// Sonda idle directa: guard B143 no sale (pendiente began
	// no bypass); la guarda solo-began (junto al guard B143,
	// antes del bloque pan) retorna sin consumir: el pan
	// sigue armado con origen C0 intacto.
	m.DespacharEventoUI()
	t.Logf("tras sonda began-pan-activo: refrescando=%v panActivo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle disparó el pullrefresh del gesto anterior con coords del began pendiente (consumo espurio del bloque pan), esperado false sin disparo")
	}
	if !m.panActivo {
		t.Fatal("la sonda idle desarmó el pan, esperado sigue armado (guarda began sin consumo)")
	}
	if m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("origen del pan tras sonda=(%v,%v), esperado C0=(160,100) intacto", m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 200 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C2 intacto (la extracción busca touchesEnded: sin candidato)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 200 {
		t.Fatalf("tocoPendiente tras sonda: pend=%v sel=%q coords=(%v,%v), esperado began (160,200) recalculado al resto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan idle retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesSonda, controlUISonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUISonda++
		}
	}
	if arranquesSonda != 0 {
		t.Fatalf("Diag de arranques tras sonda=%d, esperado 0 sin delta sobre la base (ningún disparo espurio del gesto anterior)", arranquesSonda)
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0 (sin acción de control en la sonda)", controlUISonda)
	}
	// Drenado del began@C2 por producción: se entrega una vez
	// y REARMA el pan con origen C2 (captura began), sin
	// contador ni segundo disparo.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d ítems, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 200 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado true (160,200) rearmado por su entrega",
			m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura de pan retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a (160,240) —dy=40 desde el origen rearmado
	// (160,200), bajo umbral— cierra el pan sin segundo disparo.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 240)
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado")
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo ended de cierre: delta ToquesEntregados=%d, esperado 0 (bloque pan de ended retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 0 {
		t.Fatalf("tramo ended de cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques total=%d, esperado exactamente 0 en todo el escenario (sin disparo espurio en sonda ni drenado)", arranquesTotal)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún disparo del gesto anterior)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (began entregado exactamente una vez)", len(m.colaToques))
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (sin síntesis de controles en todo el escenario)", m.Mensajes)
	}
	t.Logf("idle-began-pan-activo: guarda began sin consumo en sonda; el began rearma al drenar y el ended cierra sin disparo")
}

// TestIdleBeganOrigenPanActivoB157 (caso límite C2==C0 de la
// guarda solo-began de B156-corrección, tests-only salvo
// arreglo si algún observable difiere de lo declarado):
// pan armado por began real@C0=(160,100) + segundo began
// pendiente con coords IGUALES al origen (C2==C0 exacto), en
// terminada con latch liberado B138 por camino real (sin
// manipular latch/panActivo; sin stubs, como B156). Camino
// trazado por lectura de ESTA rama (dyld.go): guard B143 no
// sale (pendiente no bypass) → guarda solo-began
// (dyld.go:7595-7597) retorna ANTES del bloque pan — es la
// salida real medida aquí. CONTRAFACTUAL LEÍDO (no ejecutado
// como hecho): sin la guarda de B156, el bloque pan con
// coords==origen tampoco entra en la rama de consumo
// (`x != panX0 || y != panY0` falso en dyld.go:7599), pero
// su sub-rama de tap pone `panActivo=false` antes de caer a
// la guarda no-ended B153/B154 (que también retorna false
// para began): el observable distinto sería el pan DESARMADO
// sin disparo. Con la guarda, el pan queda armado intacto —
// ésa es la condición que este test fija por ejecución.
// Después: el began@C0 se entrega una vez al drenar y
// REARMA con origen C0 (mismo origen; Δ0/0, sin disparo) y
// el ended de cierre declarado a (160,140) —dy=40 desde C0,
// bajo umbral— cierra sin redisparar. Diag total == 0.
func TestIdleBeganOrigenPanActivoB157(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	// (a) Began directo que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo {
		t.Fatal("precondición: el began directo no armó el pan (panActivo=false)")
	}
	if m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("precondición origen pan=(%v,%v), esperado C0=(160,100)", m.panX0, m.panY0)
	}
	// (b)+(c): ocupado, segundo began@C2==C0 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 100) // began@C2==C0 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,100) del primer began",
			m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C2==C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 100 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado began (160,100)==C0 del último encolado",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUI0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d, esperado 0/0 antes de la sonda", arranquesBase, controlUI0)
	}
	// Sonda idle directa: sale en la guarda solo-began (antes
	// del bloque pan); el pan queda armado intacto.
	m.DespacharEventoUI()
	t.Logf("tras sonda began-origen: refrescando=%v panActivo=%v origen=(%v,%v) cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle disparó el pullrefresh, esperado false sin disparo en el caso límite C2==C0")
	}
	if !m.panActivo {
		t.Fatal("la sonda idle desarmó el pan, esperado sigue armado intacto (guarda solo-began retorna antes del bloque pan)")
	}
	if m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("origen del pan tras sonda=(%v,%v), esperado C0=(160,100) intacto leído del modelo", m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 100 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C0 intacto con x/y==origen reasertadas", m.colaToques)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	arranquesSonda, controlUISonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUISonda++
		}
	}
	if arranquesSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: arranques=%d UIControl=%d, esperado 0/0 sin delta", arranquesSonda, controlUISonda)
	}
	// Drenado del began@C0 por producción: se entrega una vez
	// y REARMA el pan con el mismo origen C0, sin contador ni
	// disparo ni aplicación del pan anterior.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d ítems, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado true (160,100)==C0 rearmado por su entrega",
			m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura de pan retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a (160,140) —dy=40 desde C0, bajo umbral—
	// cierra el pan sin disparo.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 140)
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado")
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo ended de cierre: delta ToquesEntregados=%d, esperado 0 (bloque pan de ended retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 0 {
		t.Fatalf("tramo ended de cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques total=%d, esperado exactamente 0 en todo el escenario", arranquesTotal)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (began entregado exactamente una vez)", len(m.colaToques))
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (sin síntesis de controles en todo el escenario)", m.Mensajes)
	}
	t.Logf("idle-began-origen: guarda solo-began detiene la sonda con el pan armado intacto; el began rearma C0 al drenar y el ended cierra sin disparo")
}

// TestIdleMovedOrigenPanActivoB158 (espejo de B157 con sel
// moved en el origen, tests-only salvo arreglo si el desarme
// por sub-rama de tap se confirma espurio): pan armado por
// began real@C0=(160,100) + moved@C0 pendiente con coords
// IGUALES al origen, en terminada con latch liberado B138
// por camino real (sin manipular latch/panActivo). Aquí la
// guarda solo-began de B156 NO aplica (sel=touchesMoved): los
// frenos posibles son el propio bloque pan (coords==origen
// salta la rama de consumo) y la guarda no-ended B153/B154.
// MEDIDO pre-arreglo: la sub-rama de tap del bloque pan
// (coords==origen ⇒ panActivo=false incondicional) desarmaba
// el pan desde un moved — sintetizar semántica de ended
// desde un moved en el origen, equiparable al defecto de
// B156 (la entrega real de un moved con pan armado lo aplica
// con desplazamiento 0 y NO desarma: bloque moved de
// enviarToqueSelector). ARREGLO mínimo condicionado: la
// sub-rama de tap solo desarma sin pendiente o con pendiente
// touchesEnded. Tras el arreglo la sonda deja el pan armado
// intacto y el moved se entrega una vez por su bloque moved
// legítimo. Fixture declarado (como B152): stub Thumb bx lr
// 0x4770@0x7100 para el IMP moved de VistaPrueba (su drenado
// genérico/bloque moved no lo necesita si el pan sigue
// armado — retorna antes del IMP—, pero se instala declarado
// por si la ruta cayera a genérico).
func TestIdleMovedOrigenPanActivoB158(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	// FIXTURE DECLARADO: stub terminante Thumb (como B152).
	m.Memoria.Escribir16(0x7100, 0x4770) // bx lr (Thumb)
	// (a) Began directo que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo {
		t.Fatal("precondición: el began directo no armó el pan (panActivo=false)")
	}
	if m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("precondición origen pan=(%v,%v), esperado C0=(160,100)", m.panX0, m.panY0)
	}
	// (b)+(c): ocupado, moved@C0 encolado sin entregar, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 100) // moved@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,100) del primer began",
			m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 100 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado moved (160,100)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno antes de la sonda", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUI0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d, esperado 0/0 antes de la sonda", arranquesBase, controlUI0)
	}
	// Sonda idle directa: guard B143 no sale, guarda
	// solo-began no aplica (moved); el bloque pan con
	// coords==origen no consume y NO debe desarmar desde un
	// moved; la guarda no-ended detiene la cadena.
	m.DespacharEventoUI()
	t.Logf("tras sonda moved-origen: refrescando=%v panActivo=%v origen=(%v,%v) cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda idle disparó el pullrefresh, esperado false sin disparo en el origen")
	}
	if !m.panActivo {
		t.Fatal("la sonda idle desarmó el pan desde un moved pendiente en el origen (tap espurio de la sub-rama del bloque pan), esperado sigue armado intacto")
	}
	if m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("origen del pan tras sonda=(%v,%v), esperado C0=(160,100) intacto leído del modelo", m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 100 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C0 intacto con x/y==origen reasertadas", m.colaToques)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	arranquesSonda, controlUISonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUISonda++
		}
	}
	if arranquesSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: arranques=%d UIControl=%d, esperado 0/0 sin delta", arranquesSonda, controlUISonda)
	}
	// Drenado del moved@C0 por producción: con el pan aún
	// armado va por el bloque moved de enviarToqueSelector
	// (aplica pan con desplazamiento 0 —sin disparo ni
	// incremento— y NO desarma, retorna nil): exactamente
	// una entrega, pan sigue armado.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del moved incompleto: quedan %d ítems, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("tras drenar el moved: panActivo=%v origen=(%v,%v), esperado true (160,100) sigue armado (el bloque moved no desarma)",
			m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado moved: delta ToquesEntregados=%d, esperado 0 (bloque moved retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado moved: delta EventosBucle=%d, esperado 0", delta)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a (160,140) —dy=40 desde C0, bajo umbral—
	// cierra el pan sin disparo.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 140)
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado")
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo ended de cierre: delta ToquesEntregados=%d, esperado 0 (bloque pan de ended retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 0 {
		t.Fatalf("tramo ended de cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	arranquesTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques total=%d, esperado exactamente 0 en todo el escenario", arranquesTotal)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d, esperado 0 (moved entregado exactamente una vez)", len(m.colaToques))
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (sin síntesis de controles en todo el escenario)", m.Mensajes)
	}
	t.Logf("idle-moved-origen: la sub-rama de tap no desarma desde un moved; el moved aplica despl0 al drenar y el ended cierra sin disparo")
}

// TestIdleEndedOrigenDesarmaB159 (pin (a) de B158, fila de
// comportamiento PRESERVADO): la sub-rama de tap solo desarma
// sin pendiente o con pendiente touchesEnded; ningún test
// fijaba la sonda idle con ended pendiente en el origen.
// Montaje real sin manipular latch/panActivo: began@C0
// directo que arma el pan + ended@C0 encolado sin entregar
// (EnviarToque ended con bucle ocupado) + cierre sin
// preservar ⇒ terminada con latch liberado B138 (el ended ya
// estaba encolado al cerrar; espejo sel==touchesEnded).
// Sonda: el bloque pan con coords==origen no entra en la
// rama de consumo (la extracción vive dentro de esa rama:
// aquí no corre y el ended queda en cola), la sub-rama de
// tap desarma SIN disparo y retorna SIN sintetizar (arreglo
// B159-corrección: sin él, el fallback iniciaba un genérico
// sin extraer y el drenado entregaba el mismo ended otra
// vez — doble inicio medido). Entrega exactamente una vez
// EN TOTAL (sonda sin evento iniciado + drenado contado).
// botón: C0 x=160 > 140 del frame 20,100 120x44). Fixture
// declarado: stub Thumb bx lr 0x4770@0x7100 para el IMP
// touchesEnded de VistaPrueba (termina los eventos iniciados).
func TestIdleEndedOrigenDesarmaB159(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770) // bx lr (Thumb), IMP touchesEnded
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,100)", m.panActivo, m.panX0, m.panY0)
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 100) // ended@C0 encolado sin entregar
	cerrarEventoPanB27(m)
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,100)", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 100 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended en el origen sin bypass", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 100 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (160,100)==C0",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	// Sonda idle directa: sub-rama de tap DESARMA (pendiente
	// touchesEnded, condición B158) sin disparo ni extracción
	// y retorna SIN sintetizar: ningún evento iniciado por la
	// sonda (entrega exactamente una vez en total, al drenar).
	m.DespacharEventoUI()
	t.Logf("tras sonda pin-a: refrescando=%v panActivo=%v activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh en el pin (a), esperado false")
	}
	if m.panActivo {
		t.Fatal("la sonda no desarmó el pan con ended pendiente en el origen (fila preservada de B158), esperado false")
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento genérico touchesEnded sin extraer el ítem (doble inicio del mismo IMP: sonda + drenado), esperado EventoActivo=false (entrega única total al drenar)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 100 {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C0 intacto (sin extracción en la sub-rama de tap)", m.colaToques)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (la sub-rama no incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción: el ended se entrega exactamente
	// una vez por la vía genérica (fuera del botón por x=160),
	// único inicio contado del escenario.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (ended genérico una vez, endpoint con handler)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	arranques := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranques++
		}
	}
	if arranques != 0 {
		t.Fatalf("Diag de arranques total=%d, esperado 0 en todo el escenario", arranques)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL del escenario=%d, esperado 0 (vía genérica al drenar no lo incrementa; ningún inicio en la sonda)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL del escenario=%d, esperado exactamente 1 (solo el drenado; entrega única total sonda+drenado)", delta)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-pin-a-ended-origen: la sub-rama de tap desarma sin extraer ni sintetizar; el ended se entrega genérico exactamente una vez en total")
}

// TestIdleLatchEntradaSinPendienteB159 (pin (b) CORREGIDO:
// fija la GUARDA DE ENTRADA POR LATCH, no la rama
// !tocoPendiente de la condición B158): pan armado sin nada
// encolado (tocoPendiente=false) con las coords de la sonda
// en el origen (TocX/TocY del began que armó). Estado
// construido por camino real: began encolado con bucle
// ocupado + cierre sin preservar (latch liberado) y drenado
// FIFO del began (captura-begin rearme; deja
// tocoPendiente=false, cola vacía y el latch
// ToquesUIKit=true puesto por la captura — verificado por
// lectura del modelo en pre-sonda). Sonda: sale en la guarda
// de entrada por latch (dyld.go:7551) ANTES de la sub-rama de
// tap, la cadena y el fallback: el pan queda armado intacto,
// sin síntesis. Argumento de inalcanzabilidad acotada del
// estado tocoPendiente=false + latch=false con pan armado
// (crítico B159): toda liberación del latch exige ítem
// drenado o encolado (B138 solo libera con cola no vacía) y
// la captura began repone el latch al drenar lo que armó el
// pan; luego la rama !tocoPendiente de la condición B158
// queda preservada por lectura y SIN ejecutor posible por
// camino real — el hueco 2b queda ACOTADO, no cerrado, y
// este pin NO es cobertura de esa rama. Fixture declarado:
// stub Thumb bx lr 0x4770@0x7100 (como el pin (a)).
func TestIdleLatchEntradaSinPendienteB159(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770) // bx lr (Thumb)
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 100) // began@C0 encolado sin entregar
	cerrarEventoPanB27(m)
	// Drenar el began: rearme con origen C0, sin pendiente.
	pasos0 := 0
	for pasos0 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos0++
	}
	t.Logf("tras drenar began armado: panActivo=%v origen=(%v,%v) latch=%v tocoPendiente=%v cola=%d Toc=(%v,%v)",
		m.panActivo, m.panX0, m.panY0, m.ToquesUIKit, m.tocoPendiente, len(m.colaToques), m.TocX, m.TocY)
	// Pre-sonda del pin (b): pan armado, SIN pendiente.
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,100) tras drenar el began", m.panActivo, m.panX0, m.panY0)
	}
	if m.tocoPendiente {
		t.Fatalf("precondición: tocoPendiente=true (sel=%q), esperado false sin pendiente en el pin (b)", m.colaToqueSel)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("precondición: cola=%+v, esperado vacía sin pendiente", m.colaToques)
	}
	if m.TocX != 160 || m.TocY != 100 {
		t.Fatalf("precondición Toc=(%v,%v), esperado C0=(160,100) del began armado (coords que vería la sonda sin pendiente)", m.TocX, m.TocY)
	}
	if !m.ToquesUIKit {
		t.Fatal("precondición: latch ToquesUIKit=false tras drenar el began, esperado true (la captura began lo pone; es el freno real de la sonda en este pin)")
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda")
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	// Sonda idle directa sin pendiente: se fija el camino real.
	m.DespacharEventoUI()
	t.Logf("tras sonda pin-b: refrescando=%v panActivo=%v activo=%v entregadosDelta=%d eventosDelta=%d latch=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.EventoActivo, m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, m.ToquesUIKit)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda sin pendiente disparó el pullrefresh, esperado false")
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 100 {
		t.Fatalf("la sonda sin pendiente tocó el pan: panActivo=%v origen=(%v,%v), esperado sigue armado intacto (sale en la guarda de entrada por latch, sin alcanzar la sub-rama de tap)", m.panActivo, m.panX0, m.panY0)
	}
	if m.EventoActivo {
		t.Fatal("la sonda sin pendiente inició un evento (cadena/fallback), esperado ninguno (frena el latch de entrada)")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado (sin síntesis que incremente en la sonda)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%+v, esperado vacía (sin pendiente no hay ítem que entregar)", m.colaToques)
	}
	// Terminar el evento que la sonda haya iniciado, si lo hubo
	// (fallback de tap con el stub: sin incrementar contadores).
	pasos1 := 0
	for pasos1 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos1++
	}
	if m.EventoActivo {
		t.Fatalf("el evento iniciado por la sonda no terminó (pasos=%d)", pasos1)
	}
	// Gesto de cierre declarado: ended por producción a
	// (160,140) —dy=40 desde C0— entrega exactamente una vez
	// sin doble disparo atribuible a la sonda.
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 140)
	pasos2 := 0
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		t.Fatalf("el ended de cierre no terminó (pasos=%d)", pasos2)
	}
	t.Logf("pin-b cierre: panActivo=%v entregadosDeltaEnded=%d mensajes=%q",
		m.panActivo, m.ToquesEntregados-entregados2, m.Mensajes)
	arranques := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranques++
		}
	}
	if arranques != 0 {
		t.Fatalf("Diag de arranques total=%d, esperado 0 en todo el escenario", arranques)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-pin-b-sin-pendiente: resultado de la sonda fijado por ejecución (ver traza en B.md)")
}

// TestIdleEndedSinPanSobreBotonB160 (residual incierto de la
// re-crítica B159; tests-only salvo arreglo si hay doble
// inicio confirmado): con panActivo=false un touchesEnded
// pendiente no tiene bloque pan que lo consuma ni lo
// extraiga (la extracción vive solo en la rama de consumo) y
// la guarda no-ended lo deja pasar: la cadena idle de
// controles (botón primero) hace hit-test por coords y puede
// consumir el gesto SIN extraer el ítem, dejando que el
// drenado lo entregue otra vez (doble inicio teórico vía
// reentrada). Escenario sin pan (nunca hubo began de scroll;
// panActivo=false leído del modelo) + touchesEnded@C1
// pendiente con C1=(80,120) DENTRO del frame del botón
// verificado POR OBSERVABLE (HLE.Botones[0x5000] leído), en
// terminada con latch liberado B138 por camino real (bucle
// ocupado + EnviarToque ended encolado sin entregar + cierre
// sin preservar, sin manipular latch ni panActivo).
// MEDIDO pre-arreglo: la sonda despacha la acción del botón
// (Diag UIControl + EventosBucle en la sonda) SIN extraer el
// ended de la cola y el drenado lo repite (acción ×2 en
// total). ARREGLO mínimo: extraer el ended pendiente justo
// antes de la cadena idle (como la extracción B138 de la
// rama de consumo), de forma que la cadena/fallback entreguen
// el gesto exactamente una vez en total; el tap idle sin
// pendiente (fallback histórico B27) y el ended ya extraído
// por la rama de consumo quedan intactos. Fixture declarado:
// stub ARM bx lr para la acción del botón @0x7000 (termina el
// evento iniciado en la sonda y el del drenado).
func TestIdleEndedSinPanSobreBotonB160(t *testing.T) {
	m, _, _ := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7000, 0xE12FFF1E) // accion: del botón: bx lr (ARM)
	boton := m.HLE.Botones[0x5000]
	if boton == nil {
		t.Fatal("precondición: HLE.Botones[0x5000] no existe en el fixture B27")
	}
	if boton.X != 20 || boton.Y != 100 || boton.Ancho != 120 || boton.Alto != 44 || boton.Target == 0 || boton.Accion == "" {
		t.Fatalf("precondición frame botón=%+v, esperado (20,100,120,44) con target/accion", boton)
	}
	if !(80 >= boton.X && 80 <= boton.X+boton.Ancho && 120 >= boton.Y && 120 <= boton.Y+boton.Alto) {
		t.Fatalf("precondición: C1=(80,120) fuera del frame del botón leído")
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 80, 120) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 80 || it.y != 120 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (80,120) sin bypass dentro del botón", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (80,120)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0 := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUI0++
		}
	}
	if controlUI0 != 0 {
		t.Fatalf("precondición: Diag UIControl=%d, esperado 0 (botón intacto)", controlUI0)
	}
	// Sonda idle directa: la cadena consume el gesto una vez
	// (acción iniciada) y EXTRAE el ended consumido, sin que
	// el drenado lo repita.
	m.DespacharEventoUI()
	controlUISonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUISonda++
		}
	}
	t.Logf("tras sonda ended-sin-pan: UIControl=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		controlUISonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if controlUISonda != 1 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado exactamente 1 (la cadena idle consume el ended sobre el botón una vez)", controlUISonda)
	}
	if !m.EventoActivo {
		t.Fatal("la sonda no inició el evento de la acción del botón, esperado activo (iniciarEvento en la cadena)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: el ended consumido por la cadena debe salir de la cola (entrega única total), no repetirse al drenar", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado exactamente 1 (el botón incrementa al iniciar la acción)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (la cadena retorna antes de incrementar)", delta)
	}
	// Drenado por producción: termina el evento de la acción
	// (stub) y NO repite el gesto: sin segunda acción.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	controlUITotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUITotal++
		}
	}
	if controlUITotal != 1 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 1 en total (sonda+drenado: entrega única del gesto)", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el inicio de la sonda)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 (la vía de botón no incrementa en ningún tramo)", delta)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-sin-pan: la cadena consume y extrae el ended una sola vez en total; el drenado no repite la acción")
}

// TestIdleEndedSinPanFalloB160 (pin del caso FALLO de la
// corrección B160: ended pendiente SIN consumo de la cadena):
// con la extracción previa de 6650e34 este caso extraía el
// ítem antes de saber si algún control lo consumía y el
// fallback sintetizaba sin contar (ΔToquesEntregados
// TOTAL==0, entrega única NO contada — hallazgo 2a de la
// re-crítica). Con la condición corregida (extraer solo si
// la cadena consume; abstención sin consumo) la sonda sale
// sin evento ni extracción y el drenado entrega el ended
// contada exactamente una vez, como fijó B159. Escenario:
// sin pan + touchesEnded@(300,300) fuera del botón (frame
// leído POR OBSERVABLE) y de todo control del fixture
// (scroll+refresh+botón B27), encolado por camino real como
// el pin de botón (bucle ocupado + ended sin entregar +
// cierre sin preservar ⇒ latch liberado B138). Fixture
// declarado: stub Thumb bx lr 0x4770@0x7100 para el IMP
// genérico touchesEnded (termina el evento del drenado).
func TestIdleEndedSinPanFalloB160(t *testing.T) {
	m, _, _ := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770) // bx lr (Thumb), IMP touchesEnded genérico
	boton := m.HLE.Botones[0x5000]
	if boton == nil {
		t.Fatal("precondición: HLE.Botones[0x5000] no existe en el fixture B27")
	}
	if boton.X != 20 || boton.Y != 100 || boton.Ancho != 120 || boton.Alto != 44 {
		t.Fatalf("precondición frame botón=%+v, esperado (20,100,120,44)", boton)
	}
	if 300 >= boton.X && 300 <= boton.X+boton.Ancho && 300 >= boton.Y && 300 <= boton.Y+boton.Alto {
		t.Fatal("precondición: (300,300) dentro del frame del botón leído, el pin exige fuera de todo control")
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 300, 300) // ended@(300,300) encolado sin entregar
	cerrarEventoPanB27(m)
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@(300,300)", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 300 || it.y != 300 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (300,300) sin bypass fuera del botón", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 300 || m.colaToqueY != 300 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (300,300)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0 := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUI0++
		}
	}
	if controlUI0 != 0 {
		t.Fatalf("precondición: Diag UIControl=%d, esperado 0", controlUI0)
	}
	// Sonda idle directa: ningún control consume en (300,300);
	// la abstención sale sin evento y SIN extraer.
	m.DespacharEventoUI()
	controlUISonda := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUISonda++
		}
	}
	t.Logf("tras sonda ended-fallo: UIControl=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		controlUISonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (fallback sintetizado) sin consumo de la cadena, esperado EventoActivo=false (abstención sin sintetizar)")
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0 (ningún control consume en (300,300))", controlUISonda)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != 300 || m.colaToques[0].y != 300 {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@(300,300) intacto (sin extracción sin consumo: el drenado lo entregará contado)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q, esperado sigue pendiente touchesEnded", m.tocoPendiente, m.colaToqueSel)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción: el ended se entrega exactamente
	// una vez contada por la vía genérica con handler.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (ended genérico contado una vez, endpoint con handler)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (invariante B159: sonda sin síntesis + drenado contado)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido (la vía genérica no lo incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	controlUITotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUITotal++
		}
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl total=%d, esperado 0", controlUITotal)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-fallo: sin consumo la sonda se abstiene sin extraer ni sintetizar; el drenado entrega contado una vez")
}

// TestIdleEndedTabBarSinPanB161 (segundo eslabón de la cadena
// idle || de B160-corrección, tests-only salvo arreglo si
// algún eslabón difiere): la extracción tras consumo (una
// sola, compartida) solo estaba fijada para el botón (primer
// eslabón, cortocircuito). Aquí el consumidor es
// despacharTabBarUIKit: ended sin pan pendiente con coords
// sobre el hueco del segundo item de la tab bar del fixture
// B20/B66, fuera del botón (este fixture no registra botones:
// el primer eslabón retorna false por len==0, trazado). La
// sonda debe consumir en tab (selección exclusiva + Diag +
// evento del delegate), extraer el ended justo antes del
// return true colectivo y no repetir nada al drenar (entrega
// exactamente una vez EN TOTAL). Montaje real como B160:
// bucle ocupado + EnviarToque ended encolado sin entregar +
// cierre sin preservar ⇒ terminada con latch liberado B138,
// sin manipular latch/panActivo/selección previa y sin began
// de scroll. Fixture declarado: stub ARM bx lr para el IMP
// del delegate tabBar:didSelectItem: @0x7200 (termina el
// evento iniciado en la sonda).
func TestIdleEndedTabBarSinPanB161(t *testing.T) {
	m, barObj, items := crearTabB20(t)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tabBar:didSelectItem:: bx lr (ARM)
	// Geometría e items leídos POR OBSERVABLE del modelo:
	barra := m.HLE.Vistas[barObj]
	if barra == nil || barra.Clase != "UITabBar" || len(barra.TabItems) != 3 {
		t.Fatalf("precondición barra=%+v, esperada UITabBar con 3 items", barra)
	}
	if barra.Rect != [4]float32{0, 0, 320, 49} {
		t.Fatalf("precondición frame barra=%v, esperado (0,0,320,49)", barra.Rect)
	}
	for i, it := range barra.TabItems {
		if it != items[i] {
			t.Fatalf("precondición TabItems[%d]=0x%X, esperado 0x%X del fixture", i, it, items[i])
		}
	}
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (el primer eslabón || retorna false por len==0; el consumidor debe ser tab)", len(m.HLE.Botones))
	}
	// C1=(160,24): hueco del segundo item (320/3≈106.7 → índice 1).
	anchoHueco := barra.Rect[2] / float32(len(barra.TabItems))
	indiceC1 := int((160 - barra.Rect[0]) / anchoHueco)
	if indiceC1 != 1 || !(24 >= barra.Rect[1] && 24 <= barra.Rect[1]+barra.Rect[3]) {
		t.Fatalf("precondición: C1=(160,24) índice leído=%d, esperado 1 dentro de la barra en Y", indiceC1)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	// Selección previa capturada del modelo (sin manipularla).
	if barra.TabSeleccionado != items[0] {
		t.Fatalf("precondición: TabSeleccionado=0x%X, esperado primero 0x%X (fijado por setItems:)", barra.TabSeleccionado, items[0])
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 24) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v selPrevia=0x%X",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, barra.TabSeleccionado)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 24 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (160,24) sin bypass en el hueco del segundo item", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 24 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (160,24)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if barra.TabSeleccionado != items[0] {
		t.Fatalf("precondición: TabSeleccionado=0x%X antes de la sonda, esperado primero 0x%X intacto", barra.TabSeleccionado, items[0])
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, tabDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiag0++
		}
	}
	if controlUI0 != 0 || tabDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d tabDiag=%d, esperado 0/0 antes de la sonda", controlUI0, tabDiag0)
	}
	// Sonda idle directa: botón false (sin modelos) → tab
	// consume y extrae antes del return true colectivo.
	m.DespacharEventoUI()
	controlUISonda, tabDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl accion:") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagSonda++
		}
	}
	t.Logf("tras sonda tab-sin-pan: sel=0x%X UIControl=%d tabDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		barra.TabSeleccionado, controlUISonda, tabDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0 (el botón no consume: sin modelos en este fixture)", controlUISonda)
	}
	if tabDiagSonda != 1 {
		t.Fatalf("Diag de tab tras sonda=%d, esperado exactamente 1 (la cadena consumió en el segundo eslabón)", tabDiagSonda)
	}
	if barra.TabSeleccionado != items[1] {
		t.Fatalf("TabSeleccionado tras sonda=0x%X, esperado destino 0x%X (selección exclusiva del segundo item)", barra.TabSeleccionado, items[1])
	}
	if !m.HLE.ItemsTab[items[1]].Seleccionado || m.HLE.ItemsTab[items[0]].Seleccionado {
		t.Fatalf("flags de selección: item1=%v item0=%v, esperado exclusiva en el destino", m.HLE.ItemsTab[items[1]].Seleccionado, m.HLE.ItemsTab[items[0]].Seleccionado)
	}
	if !m.EventoActivo {
		t.Fatal("la sonda no inició el evento del delegate de tab, esperado activo (iniciarEvento4 + stub lo termina al drenar)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: el ended consumido por tab se extrae antes del return (entrega única total)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (la vía de tab no incrementa entregados)", delta)
	}
	// Drenado por producción: termina el evento del delegate
	// (stub) y NO repite la selección.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if barra.TabSeleccionado != items[1] {
		t.Fatalf("TabSeleccionado tras drenado=0x%X, esperado destino 0x%X sostenido (sin repetición)", barra.TabSeleccionado, items[1])
	}
	tabDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagTotal++
		}
	}
	if tabDiagTotal != 1 {
		t.Fatalf("Diag de tab TOTAL=%d, esperado exactamente 1 en todo el escenario (sonda+drenado: selección única)", tabDiagTotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo la sonda)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-tabbar: boton false, tab consume y extrae una sola vez en total; el drenado no repite la selección")
}

// TestIdleEndedSwitchSinPanB162 (tercer/último eslabón de la
// cadena idle || de B160-corrección, tests-only salvo arreglo
// si algún eslabón difiere): con ended pendiente sin pan y
// coords sobre un UISwitch, la sonda debe togglear el switch
// exactamente una vez vía cadena (los eslabones anteriores
// retornan false), extraer el ended justo antes del return
// true colectivo y no repetir nada al drenar. Escenario sin
// pan (nunca began de scroll) + touchesEnded@C1=(60,40)
// DENTRO del frame efectivo del switch A del fixture B93
// verificado POR OBSERVABLE (Rect leído de HLE.Vistas:
// (20,20,80,44); estado On previo capturado del modelo sin
// manipularlo: false) y FUERA de todo eslabón anterior de la
// cadena || en este fixture (sin modelos: Botones vacío y
// ninguna vista UITabBar/UITableView/UICollectionView/
// UISlider/UIStepper/UISegmentedControl/UIPickerView/
// UIPageControl/UIToolbar registradas — verificado leyendo
// HLE.Vistas/HLE.Botones en pre-sonda; el único modelo de
// control presente es el switch). Montaje real como B160:
// bucle ocupado + EnviarToque ended encolado sin entregar +
// cierre sin preservar ⇒ terminada con latch liberado B138.
// Fixture declarado: stub ARM bx lr para la acción del switch
// A (impSwitchAB93 @0x7600; el stub no termina el evento en
// este fixture: lo cierra el arnés B93 vía SvcEventoFin, ver
// el tramo de cierre abajo —no es drenado por Ejecutar—).
// CONTEO Diag: la subcadena genérica real del formato
// en esta rama es "UISwitch 0x%X -> on=%v accionDespachada=%v"
// (NO "UIControl accion:" heredada de B160).
func TestIdleEndedSwitchSinPanB162(t *testing.T) {
	m, swA, _ := crearSwitchesB93(t)
	m.Memoria.Escribir32(impSwitchAB93, 0xE12FFF1E) // accionA:: bx lr (ARM)
	// Frame y estado leídos POR OBSERVABLE del modelo:
	vsA := m.HLE.Vistas[swA]
	if vsA == nil || vsA.Clase != "UISwitch" {
		t.Fatalf("precondición vista switch=%+v, esperada UISwitch", vsA)
	}
	if vsA.Rect != [4]float32{20, 20, 80, 44} {
		t.Fatalf("precondición frame switch=%v, esperado (20,20,80,44)", vsA.Rect)
	}
	if !(60 >= vsA.Rect[0] && 60 <= vsA.Rect[0]+vsA.Rect[2] && 40 >= vsA.Rect[1] && 40 <= vsA.Rect[1]+vsA.Rect[3]) {
		t.Fatal("precondición: C1=(60,40) fuera del frame del switch leído")
	}
	if vsA.SwitchDeshabilitado {
		t.Fatal("precondición: switch deshabilitado en el modelo, esperado habilitado")
	}
	onPrevio := vsA.SwitchOn
	if onPrevio {
		t.Fatalf("precondición: SwitchOn previo=%v, esperado false capturado sin manipular", onPrevio)
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		switch v.Clase {
		case "UITabBar", "UITableView", "UICollectionView", "UISlider", "UIStepper", "UISegmentedControl", "UIPickerView", "UIPageControl", "UIToolbar":
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 60, 40) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v onPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, onPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 60 || it.y != 40 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (60,40) sin bypass dentro del switch", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 60 || m.colaToqueY != 40 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (60,40)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsA.SwitchOn != onPrevio {
		t.Fatalf("precondición: SwitchOn pre-sonda=%v, esperado previo %v intacto", vsA.SwitchOn, onPrevio)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, switchDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiag0++
		}
	}
	if controlUI0 != 0 || switchDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d UISwitch=%d, esperado 0/0 antes de la sonda", controlUI0, switchDiag0)
	}
	// Sonda idle directa: cadena || en orden; switch consume
	// (último eslabón) y la extracción compartida sale antes
	// del return true colectivo.
	m.DespacharEventoUI()
	controlUISonda, switchDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagSonda++
		}
	}
	t.Logf("tras sonda switch-sin-pan: on=%v UIControl=%d UISwitchDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		vsA.SwitchOn, controlUISonda, switchDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl genérico tras sonda=%d, esperado 0 (ningún eslabón anterior consumió; el switch no emite ese formato)", controlUISonda)
	}
	if switchDiagSonda != 1 {
		t.Fatalf("Diag UISwitch tras sonda=%d, esperado exactamente 1 (el último eslabón consumió)", switchDiagSonda)
	}
	if vsA.SwitchOn == onPrevio {
		t.Fatalf("SwitchOn tras sonda=%v, esperado invertido exactamente una vez respecto al previo %v", vsA.SwitchOn, onPrevio)
	}
	if !m.EventoActivo {
		t.Fatal("la sonda no inició el evento de la acción del switch, esperado activo (iniciarEvento de la acción; lo cierra el arnés vía SvcEventoFin, no Ejecutar en este fixture)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: el ended consumido por el switch se extrae antes del return (entrega única total)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado exactamente 1 (iniciarEvento de la acción del switch)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (la vía de switch retorna antes de incrementar)", delta)
	}
	// Cierre del evento por el arnés B93, no por Ejecutar: el
	// evento de la acción iniciado en la sonda se cierra por la vía del arnés B93
	// (SvcEventoFin directa, como tapSwitchB93: el stub de
	// retorno oscila FFE0/FFE4 en este fixture y Ejecutar no
	// lo termina — medido con 200000 pasos—) y la cola quedó
	// vacía por la extracción en la sonda: sin repetición.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	cerrarEventoPanB27(m)
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vsA.SwitchOn == onPrevio {
		t.Fatal("el switch volvió a su estado previo al drenar (doble toggle), esperado invertido sostenido (toggle total exactamente una vez)")
	}
	switchDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagTotal++
		}
	}
	if switchDiagTotal != 1 {
		t.Fatalf("Diag UISwitch TOTAL=%d, esperado exactamente 1 en todo el escenario (sonda+drenado)", switchDiagTotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo la sonda)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-switch: eslabones anteriores en falso, el switch togglea y extrae una sola vez en total; el drenado no repite")
}

// TestIdleEndedTablaSinPanB163 (eslabón despacharTablaUIKit
// de la cadena || de B160-corrección, tests-only salvo arreglo
// si algún eslabón difiere): con ended pendiente sin pan y
// coords sobre una fila, la sonda recorre la cadena en orden
// (botón/tab en falso declarados por su corte real en este
// fixture), consume en tabla (selección de la fila destino) y
// extrae el ended justo antes del return true colectivo, sin
// repetir nada en el cierre posterior (selección exactamente
// una vez EN TOTAL). Escenario sin pan (nunca began de scroll) +
// touchesEnded@C1=(160,60) pendiente DENTRO de la fila 1 de la
// UITableView del fixture B21 verificado POR OBSERVABLE
// (frame leído de HLE.Vistas, nº de filas/fila previa
// capturados del modelo sin manipularlos: sin selección
// inicial -1/-1; y fuera de botón/tab u otros eslabones
// anteriores —este fixture no registra botones ni tab bar:
// len(HLE.Botones)==0 y ninguna vista UITabBar leída en
// pre-sonda, los dos eslabones previos retornan false por
// ausencia de modelo, trazado—), en terminada con latch
// liberado B138 por camino real (bucle ocupado + ended
// encolado sin entregar + cierre sin preservar). Fixture
// declarado: stub ARM bx lr para el IMP del delegate
// tableView:didSelectRowAtIndexPath: @0x7200 (el stub no
// termina el evento en este fixture: lo cierra el arnés vía
// SvcEventoFin —no Ejecutar—, ver el tramo de cierre abajo).
func TestIdleEndedTablaSinPanB163(t *testing.T) {
	m, tablaObj := crearTablaB21(t, true)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tableView:didSelect...: bx lr (ARM)
	// Geometría, filas y selección previa leídas POR OBSERVABLE:
	vista := m.HLE.Vistas[tablaObj]
	if vista == nil || vista.Clase != "UITableView" {
		t.Fatalf("precondición vista tabla=%+v, esperada UITableView", vista)
	}
	if vista.Rect != [4]float32{0, 0, 320, 200} {
		t.Fatalf("precondición frame tabla=%v, esperado (0,0,320,200)", vista.Rect)
	}
	if len(vista.TablaFilas) != 3 || vista.TablaFilas[1] != "Dos" {
		t.Fatalf("precondición filas=%v, esperado [Uno Dos Tres]", vista.TablaFilas)
	}
	if vista.TablaSelFila != -1 || vista.TablaSelSec != -1 {
		t.Fatalf("precondición selección previa=(sec %d, fila %d), esperado (-1,-1) sin manipular", vista.TablaSelSec, vista.TablaSelFila)
	}
	selFilaPrevia, selSecPrevia := vista.TablaSelFila, vista.TablaSelSec
	// C1 dentro de la fila 1 re-derivado de los campos leídos
	// (altoFilaTabla=44, sección simple sin cabecera): [44,88).
	if !(60 >= float32(altoFilaTabla) && 60 < 2*float32(altoFilaTabla)) {
		t.Fatalf("precondición: C1 y=60 fuera de la fila 1 [44,88) re-derivada de altoFilaTabla=%d", altoFilaTabla)
	}
	if !(160 >= vista.Rect[0] && 160 <= vista.Rect[0]+vista.Rect[2]) {
		t.Fatal("precondición: C1 x=160 fuera del ancho de la tabla leído")
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" {
			t.Fatalf("precondición: vista 0x%X UITabBar presente (segundo eslabón con modelo), esperado ninguna", obj)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 60) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, selSecPrevia, selFilaPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 60 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (160,60) sin bypass en la fila 1", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 60 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (160,60)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vista.TablaSelFila != selFilaPrevia || vista.TablaSelSec != selSecPrevia {
		t.Fatalf("precondición: selección=(%d,%d) antes de la sonda, esperado previa (%d,%d) intacta", vista.TablaSelSec, vista.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, tablaDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiag0++
		}
	}
	if controlUI0 != 0 || tablaDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d UITableView=%d, esperado 0/0 antes de la sonda", controlUI0, tablaDiag0)
	}
	// Sonda idle directa: cadena || en orden; tabla consume
	// (tercer eslabón) y la extracción compartida sale antes
	// del return true colectivo.
	m.DespacharEventoUI()
	controlUISonda, tablaDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagSonda++
		}
	}
	t.Logf("tras sonda tabla-sin-pan: sel=(sec %d, fila %d) UIControl=%d tablaDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		vista.TablaSelSec, vista.TablaSelFila, controlUISonda, tablaDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl genérico tras sonda=%d, esperado 0 (ningún eslabón anterior consumió)", controlUISonda)
	}
	if tablaDiagSonda != 1 {
		t.Fatalf("Diag UITableView tras sonda=%d, esperado exactamente 1 (la tabla consumió en su eslabón)", tablaDiagSonda)
	}
	if vista.TablaSelSec != 0 || vista.TablaSelFila != 1 {
		t.Fatalf("selección tras sonda=(sec %d, fila %d), esperado destino (0,1) leído del modelo", vista.TablaSelSec, vista.TablaSelFila)
	}
	if !m.EventoActivo {
		t.Fatal("la sonda no inició el evento del delegate de tabla, esperado activo (iniciarEvento4 de la acción; lo cierra el arnés vía SvcEventoFin, no Ejecutar en este fixture)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: el ended consumido por tabla se extrae antes del return (entrega única total)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (la vía de tabla retorna antes de incrementar)", delta)
	}
	// Cierre del evento del delegate SIN repetir la selección.
	// Vía real rotulada: SvcEventoFin de arnés (como tapSwitchB93
	// en B162) — Ejecutar-en-terminada NO termina este evento en
	// este fixture (medido: 200000 pasos sin cerrar, PC oscilando
	// en el stub de retorno con Diag de svc sin trampolina que
	// desaloja el Diag de tabla); la cola ya quedó vacía por la
	// extracción en la sonda.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	cerrarEventoPanB27(m)
	viaCierre := "SvcEventoFin-de-arnes"
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre tabla: via=%s pasos=%d activo=%v sel=(%d,%d)", viaCierre, pasos, m.EventoActivo, vista.TablaSelSec, vista.TablaSelFila)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre del delegate incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if vista.TablaSelSec != 0 || vista.TablaSelFila != 1 {
		t.Fatalf("selección tras cierre=(sec %d, fila %d), esperado destino (0,1) sostenido (sin repetición)", vista.TablaSelSec, vista.TablaSelFila)
	}
	tablaDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagTotal++
		}
	}
	if tablaDiagTotal != 1 {
		t.Fatalf("Diag UITableView TOTAL=%d, esperado exactamente 1 en todo el escenario (sonda+cierre: selección única)", tablaDiagTotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo la sonda)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-tabla: boton/tab en falso, tabla consume y extrae una sola vez en total; el cierre no repite la selección (via=%s)", viaCierre)
}

// TestIdleEndedColeccionSinPanB164 (eslabón
// despacharColeccionUIKit de la cadena idle ||, tests-only
// salvo arreglo si algún eslabón difiere): con ended
// pendiente sin pan y coords sobre una celda, la sonda
// recorre la cadena en orden (botón/tab/tabla en falso
// declarados por su corte real en este fixture), consume en
// colección (selección de la celda destino) y extrae el
// ended justo antes del return true colectivo, sin repetir
// nada al cerrar (selección exactamente una vez EN TOTAL).
// Escenario sin pan (nunca began de scroll) +
// touchesEnded@C1=(120,120) pendiente DENTRO de la celda
// destino (sección 0, item 5) de la UICollectionView del
// fixture B25 verificado POR OBSERVABLE (frame leído de
// HLE.Vistas, títulos/celdas leídos, selección previa
// capturada del modelo sin manipularla; C1 dentro de la
// celda destino re-derivado desde esos campos con
// columnasColeccion/anchoCeldaColeccion del modelo) y fuera
// de botón/tab/tabla anteriores —sin modelos registrados
// asertado por lectura: len(HLE.Botones)==0 y ninguna vista
// UITabBar/UITableView en HLE.Vistas—), en terminada con
// latch liberado B138 por camino real (bucle ocupado + ended
// encolado sin entregar + cierre sin preservar). Fixture
// declarado: stub ARM bx lr para el IMP del delegate
// collectionView:didSelectItemAtIndexPath: @0x7250; la vía
// de cierre del evento iniciado se rotula exacta en el
// cuerpo/log (Ejecutar-en-terminada con presupuesto acotado
// y, solo si no termina, SvcEventoFin de arnés — sin afirmar
// «drenado por producción» para un cierre por arnés).
func TestIdleEndedColeccionSinPanB164(t *testing.T) {
	m, colObj := crearColeccionB25(t, true, titulosSeisB25)
	m.Memoria.Escribir32(0x7250, 0xE12FFF1E) // collectionView:didSelect...: bx lr (ARM)
	// Geometría, celdas y selección previa leídas POR OBSERVABLE:
	vista := m.HLE.Vistas[colObj]
	if vista == nil || vista.Clase != "UICollectionView" {
		t.Fatalf("precondición vista colección=%+v, esperada UICollectionView", vista)
	}
	if vista.Rect != [4]float32{0, 0, 320, 240} {
		t.Fatalf("precondición frame colección=%v, esperado (0,0,320,240)", vista.Rect)
	}
	if len(vista.ColeccionTitulos) != 6 {
		t.Fatalf("precondición títulos=%v, esperado 6 celdas del fixture B25", vista.ColeccionTitulos)
	}
	cols := columnasColeccion(vista.Rect[2])
	if cols != 4 {
		t.Fatalf("precondición columnasColeccion(320)=%d, esperado 4", cols)
	}
	// C1 dentro de la celda destino (sec 0, item 5) re-derivado:
	colC1 := int(float32(120-vista.Rect[0]) / anchoCeldaColeccion)
	filaC1 := int(float32(120-vista.Rect[1]) / altoCeldaColeccion)
	itemC1 := filaC1*cols + colC1
	if colC1 != 1 || filaC1 != 1 || itemC1 != 5 {
		t.Fatalf("precondición celda re-derivada: col=%d fila=%d item=%d, esperado (1,1,5)", colC1, filaC1, itemC1)
	}
	selItemPrevio, selSecPrevio := vista.ColeccionSelItem, vista.ColeccionSelSec
	if selItemPrevio != -1 || selSecPrevio != -1 {
		t.Fatalf("precondición selección previa=(sec %d, item %d), esperado (-1,-1) sin manipular", selSecPrevio, selItemPrevio)
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" || v.Clase == "UITableView" {
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 120, 120) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, selSecPrevio, selItemPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 120 || it.y != 120 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (120,120) sin bypass en la celda destino", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 120 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (120,120)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vista.ColeccionSelItem != selItemPrevio || vista.ColeccionSelSec != selSecPrevio {
		t.Fatalf("precondición: selección=(%d,%d) antes de la sonda, esperado previa (%d,%d) intacta", vista.ColeccionSelSec, vista.ColeccionSelItem, selSecPrevio, selItemPrevio)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, colDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiag0++
		}
	}
	if controlUI0 != 0 || colDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d UICollectionView=%d, esperado 0/0 antes de la sonda", controlUI0, colDiag0)
	}
	// Sonda idle directa: cadena || en orden; colección
	// consume (cuarto eslabón) y la extracción compartida
	// sale antes del return true colectivo.
	m.DespacharEventoUI()
	controlUISonda, colDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagSonda++
		}
	}
	t.Logf("tras sonda coleccion-sin-pan: sel=(sec %d, item %d) UIControl=%d colDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		vista.ColeccionSelSec, vista.ColeccionSelItem, controlUISonda, colDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl genérico tras sonda=%d, esperado 0 (ningún eslabón anterior consumió)", controlUISonda)
	}
	if colDiagSonda != 1 {
		t.Fatalf("Diag UICollectionView tras sonda=%d, esperado exactamente 1 (la colección consumió en su eslabón)", colDiagSonda)
	}
	if vista.ColeccionSelSec != 0 || vista.ColeccionSelItem != itemC1 {
		t.Fatalf("selección tras sonda=(sec %d, item %d), esperado destino (0,%d) leído del modelo", vista.ColeccionSelSec, vista.ColeccionSelItem, itemC1)
	}
	if !m.EventoActivo {
		t.Fatal("la sonda no inició el evento del delegate de colección, esperado activo (iniciarEvento4 lo inicia)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: el ended consumido por colección se extrae antes del return (entrega única total)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (la vía de colección retorna antes de incrementar)", delta)
	}
	// Cierre del evento del delegate SIN repetir la selección.
	// Vía real rotulada en el log: intentar Ejecutar en
	// terminada con presupuesto acotado (100 pasos); si el
	// evento no termina (stub de retorno oscilando en este
	// fixture, como B162/B163), cerrar por SvcEventoFin de
	// arnés y rotular esa vía — sin afirmar un drenado por
	// producción que no ocurrió.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre coleccion: via=%s pasos=%d activo=%v sel=(%d,%d)", viaCierre, pasos, m.EventoActivo, vista.ColeccionSelSec, vista.ColeccionSelItem)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre del delegate incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if vista.ColeccionSelSec != 0 || vista.ColeccionSelItem != itemC1 {
		t.Fatalf("selección tras cierre=(sec %d, item %d), esperado destino (0,%d) sostenido (sin repetición)", vista.ColeccionSelSec, vista.ColeccionSelItem, itemC1)
	}
	colDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagTotal++
		}
	}
	if colDiagTotal != 1 {
		t.Fatalf("Diag UICollectionView TOTAL=%d, esperado exactamente 1 en todo el escenario (sonda+cierre: selección única)", colDiagTotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo la sonda)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-coleccion: boton/tab/tabla en falso, coleccion consume y extrae una sola vez en total; el cierre no repite la selección (via=%s)", viaCierre)
}

// TestIdleEndedSliderSinPanB165 (eslabón despacharSliderUIKit
// de la cadena idle ||, tests-only salvo arreglo si algún
// eslabón difiere): con ended pendiente sin pan y coords
// sobre el track, la sonda recorre la cadena en orden
// (botón/tab/tabla/colección en falso declarados por su corte
// real en este fixture), consume en slider fijando su valor
// según la fórmula de esta rama y extrae el ended justo antes
// del return true colectivo, sin repetir nada al cerrar
// (fijación exactamente una vez EN TOTAL). Escenario sin pan
// (nunca began de scroll; la captura legítima de slider por
// began de B30/B95 queda FUERA: sin began entregado el
// despachador idle consume por hit-test de frame sin exigir
// arrastre capturado, medido abajo) + touchesEnded@C1=(120,36)
// pendiente DENTRO del track del UISlider del fixture B30
// verificado POR OBSERVABLE (frame leído de HLE.Vistas:
// (20,20,200,32); min/max leídos (0/100); VALOR previo
// capturado del modelo sin manipularlo: 0; C1 dentro del
// track y valor esperado re-derivados de esos campos con la
// fórmula absoluta de aplicarSliderDesdeX: frac=(120-20)/200
// =0.5 ⇒ valor 50 ≠ previo, cambio observable) y fuera de
// botón/tab/tabla/colección anteriores —declarado por
// eslabón: sin modelos registrados asertado por lectura
// (len(HLE.Botones)==0 y ninguna vista UITabBar/ITableView/
// UICollectionView en HLE.Vistas)—), en terminada con latch
// liberado B138 por camino real (bucle ocupado + ended
// encolado sin entregar + cierre sin preservar). Fixture
// declarado: stub ARM bx lr para la acción valorCambiado:
// @0x7400; la vía de cierre del evento iniciado se rotula
// exacta en el cuerpo/log (Ejecutar-en-terminada con
// presupuesto acotado y, solo si no termina, SvcEventoFin de
// arnés — sin afirmar «drenado por producción» para un cierre
// que no ocurrió por esa vía).
func TestIdleEndedSliderSinPanB165(t *testing.T) {
	m, sliderObj := crearSliderB30(t, true)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM)
	// Geometría, rango y valor previo leídos POR OBSERVABLE:
	vista := m.HLE.Vistas[sliderObj]
	if vista == nil || vista.Clase != "UISlider" {
		t.Fatalf("precondición vista slider=%+v, esperada UISlider", vista)
	}
	if vista.Rect != [4]float32{20, 20, 200, 32} {
		t.Fatalf("precondición frame slider=%v, esperado (20,20,200,32)", vista.Rect)
	}
	if vista.SliderMinimo != 0 || vista.SliderMaximo != 100 {
		t.Fatalf("precondición rango=(%v,%v), esperado (0,100)", vista.SliderMinimo, vista.SliderMaximo)
	}
	if vista.SliderDeshabilitado {
		t.Fatal("precondición: slider deshabilitado en el modelo, esperado habilitado")
	}
	valorPrevio := vista.SliderValor
	if valorPrevio != 0 {
		t.Fatalf("precondición: valor previo=%v, esperado 0 capturado sin manipular", valorPrevio)
	}
	// C1 dentro del track y valor esperado re-derivados de los
	// campos leídos (fórmula absoluta de aplicarSliderDesdeX):
	frac := (float32(120) - vista.Rect[0]) / vista.Rect[2]
	valorEsperado := vista.SliderMinimo + frac*(vista.SliderMaximo-vista.SliderMinimo)
	if frac != 0.5 || valorEsperado != 50 || valorEsperado == valorPrevio {
		t.Fatalf("precondición valor esperado: frac=%v valor=%v previo=%v, esperado 0.5/50/0 (cambio observable)", frac, valorEsperado, valorPrevio)
	}
	if !(120 >= vista.Rect[0] && 120 <= vista.Rect[0]+vista.Rect[2] && 36 >= vista.Rect[1] && 36 <= vista.Rect[1]+vista.Rect[3]) {
		t.Fatal("precondición: C1=(120,36) fuera del frame del slider leído")
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" || v.Clase == "UITableView" || v.Clase == "UICollectionView" {
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 120, 36) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, valorPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 120 || it.y != 36 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (120,36) sin bypass en el track", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 120 || m.colaToqueY != 36 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (120,36)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vista.SliderValor != valorPrevio {
		t.Fatalf("precondición: valor pre-sonda=%v, esperado previo %v intacto", vista.SliderValor, valorPrevio)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, sliderDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiag0++
		}
	}
	if controlUI0 != 0 || sliderDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d valueChanged=%d, esperado 0/0 antes de la sonda", controlUI0, sliderDiag0)
	}
	// Sonda idle directa: cadena || en orden; slider consume
	// (quinto eslabón) y la extracción compartida sale antes
	// del return true colectivo.
	m.DespacharEventoUI()
	controlUISonda, sliderDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagSonda++
		}
	}
	t.Logf("tras sonda slider-sin-pan: valor=%v UIControl=%d valueChangedDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		vista.SliderValor, controlUISonda, sliderDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl genérico tras sonda=%d, esperado 0 (ningún eslabón anterior consumió)", controlUISonda)
	}
	if sliderDiagSonda != 1 {
		t.Fatalf("Diag valueChanged tras sonda=%d, esperado exactamente 1 (el slider consumió en su eslabón)", sliderDiagSonda)
	}
	if vista.SliderValor != valorEsperado {
		t.Fatalf("valor tras sonda=%v, esperado %v por la posición de C1 leído del modelo (no solo Diag)", vista.SliderValor, valorEsperado)
	}
	if !m.EventoActivo {
		t.Fatal("la sonda no inició el evento valueChanged del slider, esperado activo (iniciarEvento lo inicia)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: el ended consumido por el slider se extrae antes del return (entrega única total)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado exactamente 1 (valueChanged incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (la vía de slider retorna antes de incrementar)", delta)
	}
	// Cierre del evento valueChanged SIN repetir la fijación.
	// Vía real rotulada en el log: Ejecutar en terminada con
	// presupuesto acotado (100 pasos); si no termina, cierre
	// por SvcEventoFin de arnés rotulado como tal.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre slider: via=%s pasos=%d activo=%v valor=%v", viaCierre, pasos, m.EventoActivo, vista.SliderValor)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre del valueChanged incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if vista.SliderValor != valorEsperado {
		t.Fatalf("valor tras cierre=%v, esperado %v sostenido (fijación exactamente una vez)", vista.SliderValor, valorEsperado)
	}
	sliderDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagTotal++
		}
	}
	if sliderDiagTotal != 1 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 1 en todo el escenario (sonda+cierre)", sliderDiagTotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo la sonda)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-slider: anteriores en falso, el slider fija el valor y extrae una sola vez en total; el cierre no repite (via=%s)", viaCierre)
}

// TestIdleEndedStepperSinPanB166 (eslabón
// despacharStepperUIKit de la cadena idle ||, tests-only
// salvo arreglo si algún eslabón difiere): con ended
// pendiente sin pan y coords sobre la zona + del stepper, la
// sonda recorre la cadena en orden (botón/tab/tabla/
// colección/slider en falso declarados por su corte real en
// este fixture), consume en stepper (un paso según la mitad)
// y extrae el ended justo antes del return true colectivo,
// sin repetir nada al cerrar (fijación exactamente una vez
// EN TOTAL). Escenario sin pan (nunca began de scroll; la
// captura de arrastre de B95 queda fuera, declarado) +
// touchesEnded@C1=(170,42) pendiente DENTRO de la zona derecha
// (+) del UIStepper del fixture B32 verificado POR OBSERVABLE
// (frame leído de HLE.Vistas: (20,20,200,44); min/max/step y
// VALOR previo capturados del modelo sin manipularlos:
// min 0, max 100, step 1, valor 0; C1 dentro de la zona +
// re-derivado de esos campos con la regla de esta rama:
// x >= effX+ancho/2 (120) ⇒ +step ⇒ valor esperado 1 ≠ previo,
// cambio observable) y fuera de botón/tab/tabla/colección/
// slider anteriores en la cadena || —declarado por eslabón:
// sin modelos registrados asertado por lectura
// (len(HLE.Botones)==0 y ninguna vista UITabBar/UITableView/
// UICollectionView/UISlider en HLE.Vistas)—), en terminada
// con latch liberado B138 por camino real (bucle ocupado +
// ended encolado sin entregar + cierre sin preservar).
// Fixture declarado: stub ARM bx lr para la acción
// valorCambiado: @0x7400; la vía de cierre del evento
// iniciado se rotula exacta en el cuerpo/log (Ejecutar en
// terminada con presupuesto acotado de 100 pasos y, solo si
// no termina ahí —fijado por bifurcación+log medido
// (pasos=100 con activo=true, vía SvcEventoFin-de-arnes)—,
// SvcEventoFin de arnés rotulado como tal).
func TestIdleEndedStepperSinPanB166(t *testing.T) {
	m, stepObj := crearStepperB32(t, true)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM)
	// Geometría, rango/step y valor previo leídos POR OBSERVABLE:
	vista := m.HLE.Vistas[stepObj]
	if vista == nil || vista.Clase != "UIStepper" {
		t.Fatalf("precondición vista stepper=%+v, esperada UIStepper", vista)
	}
	if vista.Rect != [4]float32{20, 20, 200, 44} {
		t.Fatalf("precondición frame stepper=%v, esperado (20,20,200,44)", vista.Rect)
	}
	if vista.SliderMinimo != 0 || vista.SliderMaximo != 100 || vista.StepperPaso != 1 {
		t.Fatalf("precondición rango/step=(%v,%v,%v), esperado (0,100,1)", vista.SliderMinimo, vista.SliderMaximo, vista.StepperPaso)
	}
	if vista.StepperDeshabilitado {
		t.Fatal("precondición: stepper deshabilitado en el modelo, esperado habilitado")
	}
	valorPrevio := vista.SliderValor
	if valorPrevio != 0 {
		t.Fatalf("precondición: valor previo=%v, esperado 0 capturado sin manipular", valorPrevio)
	}
	// Zona + y valor esperado re-derivados de los campos leídos
	// (mitad derecha: x >= effX+ancho/2 suma un paso; clamp).
	mitad := vista.Rect[0] + vista.Rect[2]/2
	if !(170 >= mitad && 170 <= vista.Rect[0]+vista.Rect[2] && 42 >= vista.Rect[1] && 42 <= vista.Rect[1]+vista.Rect[3]) {
		t.Fatalf("precondición: C1=(170,42) fuera de la zona + (mitad=%v) o del frame leído", mitad)
	}
	valorEsperado := valorPrevio + vista.StepperPaso
	if valorEsperado == valorPrevio {
		t.Fatal("precondición: valor esperado == previo, el paso debe ser observable")
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" || v.Clase == "UITableView" || v.Clase == "UICollectionView" || v.Clase == "UISlider" {
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 170, 42) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, valorPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 170 || it.y != 42 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (170,42) sin bypass en la zona +", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 42 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (170,42)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vista.SliderValor != valorPrevio {
		t.Fatalf("precondición: valor pre-sonda=%v, esperado previo %v intacto", vista.SliderValor, valorPrevio)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, stepperDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiag0++
		}
	}
	if controlUI0 != 0 || stepperDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d valueChanged=%d, esperado 0/0 antes de la sonda", controlUI0, stepperDiag0)
	}
	// Sonda idle directa: cadena || en orden; stepper consume
	// (sexto eslabón) y la extracción compartida sale antes
	// del return true colectivo.
	m.DespacharEventoUI()
	controlUISonda, stepperDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagSonda++
		}
	}
	t.Logf("tras sonda stepper-sin-pan: valor=%v UIControl=%d valueChangedDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		vista.SliderValor, controlUISonda, stepperDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl genérico tras sonda=%d, esperado 0 (ningún eslabón anterior consumió)", controlUISonda)
	}
	if stepperDiagSonda != 1 {
		t.Fatalf("Diag valueChanged tras sonda=%d, esperado exactamente 1 (el stepper consumió en su eslabón)", stepperDiagSonda)
	}
	if vista.SliderValor != valorEsperado {
		t.Fatalf("valor tras sonda=%v, esperado %v por la zona + de C1 leído del modelo (no solo Diag)", vista.SliderValor, valorEsperado)
	}
	if !m.EventoActivo {
		t.Fatal("la sonda no inició el evento valueChanged del stepper, esperado activo (iniciarEvento lo inicia)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: el ended consumido por el stepper se extrae antes del return (entrega única total)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado exactamente 1 (valueChanged incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (la vía de stepper retorna antes de incrementar)", delta)
	}
	// Cierre del evento valueChanged SIN repetir la fijación.
	// Vía real rotulada: Ejecutar en terminada con presupuesto
	// acotado (100 pasos) y, si no termina ahí, aserción
	// explícita del no-cierre por Ejecutar + SvcEventoFin de
	// arnés rotulado como tal (nunca «drenado por producción»
	// para el cierre por arnés).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó el valueChanged en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre stepper: via=%s pasos=%d activo=%v valor=%v", viaCierre, pasos, m.EventoActivo, vista.SliderValor)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre del valueChanged incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && m.EventoActivo {
		t.Fatal("vía Ejecutar declarada pero el evento sigue activo")
	}
	if vista.SliderValor != valorEsperado {
		t.Fatalf("valor tras cierre=%v, esperado %v sostenido (fijación exactamente una vez)", vista.SliderValor, valorEsperado)
	}
	stepperDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagTotal++
		}
	}
	if stepperDiagTotal != 1 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 1 en todo el escenario (sonda+cierre)", stepperDiagTotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo la sonda)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-stepper: anteriores en falso, el stepper fija el valor y extrae una sola vez en total; el cierre no repite (via=%s)", viaCierre)
}

// TestIdleEndedSegmentadoSinPanB167 (eslabón
// despacharSegmentadoUIKit de la cadena idle ||, CARACTERIZACIÓN
// del no-consumo sin captura, tests-only salvo arreglo si la
// traza prueba otra cosa): a diferencia de slider/stepper
// (B165/B166, consumen sin began capturado), el despachador
// idle del segmentado EXIGE captura (segmentadoActivo, guarda
// de tracking B33-2 en dyld.go:6671-6674 en esta rama: «el
// ended suelto del segmentado NO muta por diseño»). Sin began
// entregado no hay captura: la sonda recorre la cadena en
// orden (botón/tab/tabla/colección/slider/stepper en falso
// declarados por su corte real en este fixture), el
// segmentado retorna false en su guarda de tracking y la
// abstención de B160 (pendiente touchesEnded sin consumo)
// sale sin evento ni extracción; el drenado entrega el ended
// una vez contada por la vía genérica SIN cambiar la
// selección. Escenario sin pan (nunca began de scroll) +
// touchesEnded@C1 pendiente DENTRO del segmento destino del
// UISegmentedControl del fixture B33 verificado POR OBSERVABLE
// (frame leído de HLE.Vistas: (20,20,200,44); títulos leídos;
// segmento PREVIO capturado del modelo sin manipularlo y
// destino != previo elegido desde ese campo; C1 dentro del
// segmento destino re-derivado con anchoSegmento del modelo)
// y fuera de botón/tab/tabla/colección/slider/stepper
// anteriores —declarado por eslabón: sin modelos registrados
// asertado por lectura (len(HLE.Botones)==0 y ninguna vista
// UITabBar/UITableView/UICollectionView/UISlider/UIStepper en
// HLE.Vistas)—, en terminada con latch liberado B138 por
// camino real (bucle ocupado + ended encolado sin entregar +
// cierre sin preservar). Fixture declarado: stub Thumb bx lr
// 0x4770@0x7100 para el genérico touchesEnded del drenado y
// stub ARM bx lr @0x7400 para la acción (no ejercido: sin
// captura no hay disparo que terminar). Sin began entregado
// disfrazado de sin-pan: la condición que falta se fija como
// hecho medido, no se fuerza el consumo.
func TestIdleEndedSegmentadoSinPanB167(t *testing.T) {
	m, segObj := crearSegmentadoB33(t, true, []string{"Uno", "Dos", "Tres"})
	m.Memoria.Escribir16(0x7100, 0x4770)     // genérico touchesEnded: bx lr (Thumb)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, no ejercido sin captura)
	// Geometría, segmentos y selección previa leídas POR OBSERVABLE:
	vista := m.HLE.Vistas[segObj]
	if vista == nil || vista.Clase != "UISegmentedControl" {
		t.Fatalf("precondición vista segmentado=%+v, esperada UISegmentedControl", vista)
	}
	if vista.Rect != [4]float32{20, 20, 200, 44} {
		t.Fatalf("precondición frame segmentado=%v, esperado (20,20,200,44)", vista.Rect)
	}
	if len(vista.SegmentoTitulos) != 3 {
		t.Fatalf("precondición títulos=%v, esperado 3 segmentos", vista.SegmentoTitulos)
	}
	if vista.SegmentoDeshabilitado {
		t.Fatal("precondición: segmentado deshabilitado en el modelo, esperado habilitado")
	}
	segPrevio := vista.SegmentoSeleccionado
	segW := anchoSegmento(vista)
	if segW <= 0 {
		t.Fatalf("precondición anchoSegmento=%v, esperado >0", segW)
	}
	// Destino != previo elegido desde el campo leído; C1 en su centro.
	destino := 1
	if segPrevio == 1 {
		destino = 2
	}
	c1x := vista.Rect[0] + segW*float32(destino) + segW/2
	c1y := vista.Rect[1] + vista.Rect[3]/2
	if !(c1x >= vista.Rect[0] && c1x < vista.Rect[0]+segW*3 && c1y >= vista.Rect[1] && c1y <= vista.Rect[1]+vista.Rect[3]) {
		t.Fatalf("precondición: C1=(%v,%v) fuera de los segmentos leídos (segW=%v)", c1x, c1y, segW)
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" || v.Clase == "UITableView" || v.Clase == "UICollectionView" || v.Clase == "UISlider" || v.Clase == "UIStepper" {
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if m.segmentadoActivo {
		t.Fatal("precondición: segmentadoActivo=true sin began capturado, esperado false (sin captura)")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", c1x, c1y) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v segPrevio=%d destino=%d C1=(%v,%v)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, segPrevio, destino, c1x, c1y)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != c1x || it.y != c1y || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (%v,%v) sin bypass en el segmento destino", it, c1x, c1y)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != c1x || m.colaToqueY != c1y {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (%v,%v)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY, c1x, c1y)
	}
	if vista.SegmentoSeleccionado != segPrevio {
		t.Fatalf("precondición: SegmentoSeleccionado pre-sonda=%d, esperado previo %d intacto", vista.SegmentoSeleccionado, segPrevio)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, segDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiag0++
		}
	}
	if controlUI0 != 0 || segDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d valueChanged=%d, esperado 0/0 antes de la sonda", controlUI0, segDiag0)
	}
	// Sonda idle directa: cadena || en orden; el segmentado
	// retorna false en su guarda de tracking (sin captura) y
	// la abstención sale sin evento ni extracción.
	m.DespacharEventoUI()
	controlUISonda, segDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagSonda++
		}
	}
	t.Logf("tras sonda segmentado-sin-pan: sel=%d activo=%v cola=%d UIControl=%d valueChangedDiag=%d entregadosDelta=%d eventosDelta=%d",
		vista.SegmentoSeleccionado, m.EventoActivo, len(m.colaToques), controlUISonda, segDiagSonda, m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if vista.SegmentoSeleccionado != segPrevio {
		t.Fatalf("la sonda cambió la selección del segmentado sin captura (sel=%d, previa=%d): el despachador idle exige segmentadoActivo, esperado intacta", vista.SegmentoSeleccionado, segPrevio)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento sin consumo de la cadena, esperado EventoActivo=false (abstención sin sintetizar)")
	}
	if controlUISonda != 0 || segDiagSonda != 0 {
		t.Fatalf("Diag tras sonda: UIControl=%d valueChanged=%d, esperado 0/0 (sin consumo en ningún eslabón)", controlUISonda, segDiagSonda)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != c1x || m.colaToques[0].y != c1y {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C1 intacto (sin extracción sin consumo: lo entregará el drenado)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q, esperado sigue pendiente touchesEnded", m.tocoPendiente, m.colaToqueSel)
	}
	if m.segmentadoActivo {
		t.Fatal("segmentadoActivo=true tras la sonda sin began capturado, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el
	// ended se entrega exactamente una vez por la vía genérica
	// (hasta el IMP touchesEnded de VistaPrueba con el stub
	// declarado) SIN cambiar la selección (sin captura tampoco
	// al drenar). Si Ejecutar no termina ese evento en 100
	// pasos (stub de retorno oscilante medido en B162-B166),
	// se cierra por SvcEventoFin de arnés rotulado como tal.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó el genérico del drenado en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado segmentado: via=%s pasos=%d activo=%v cola=%d sel=%d", viaCierre, pasos, m.EventoActivo, len(m.colaToques), vista.SegmentoSeleccionado)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vista.SegmentoSeleccionado != segPrevio {
		t.Fatalf("el drenado cambió la selección del segmentado sin captura (sel=%d, previa=%d), esperado intacta", vista.SegmentoSeleccionado, segPrevio)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (ended genérico contado una vez, endpoint con handler)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado; invariante B159 restaurado)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido (la vía genérica no lo incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	segDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagTotal++
		}
	}
	if segDiagTotal != 0 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado 0 (sin captura no hay disparo en sonda ni drenado)", segDiagTotal)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-segmentado: sin captura el despachador idle no consume (guarda B33-2); la abstencion deja el ended para el drenado contado, seleccion intacta")
}

// TestIdleEndedPickerSinPanB168 (eslabón
// despacharPickerUIKit de la cadena idle ||, CARACTERIZACIÓN
// del no-consumo sin captura, tests-only salvo arreglo si la
// traza prueba otra cosa): el despachador idle del picker
// EXIGE tracking (pickerActivo, guarda B35 en
// dyld.go:7076-7079 en esta rama: «un toque terminado SOLO
// aplica si un began capturó ESTE picker»), como el
// segmentado de B167 y a diferencia de slider/stepper.
// Sin began entregado no hay captura: la sonda recorre la
// cadena en orden (botón/tab/tabla/colección/slider/stepper/
// segmentado en falso declarados por su corte real en este
// fixture), el picker retorna false en su guarda de tracking
// y la abstención de B160-corrección sale sin evento ni
// extracción; el drenado entrega el ended una vez contada
// por la vía genérica SIN cambiar la selección. Escenario
// sin pan (nunca began de scroll; panActivo=false y
// pickerActivo=false leídos del modelo —sin began entregado
// disfrazado de sin-pan—) + touchesEnded@C1=(260,110)
// pendiente DENTRO de la fila destino (componente 1, fila 2)
// del UIPickerView del fixture B35 verificado POR OBSERVABLE
// (frame leído de HLE.Vistas: (20,20,320,216); componentes/
// filas leídos; selección previa capturada del modelo sin
// manipularla: PickerSeleccion[1] previo; destino != previo
// elegido desde ese campo y C1 dentro de su celda
// re-derivado con anchoComponentePicker/altoFilaPicker del
// modelo: centro del componente destino, fila destino) y
// fuera de botón/tab/tabla/colección/slider/stepper/
// segmentado anteriores en la cadena —declarado por eslabón:
// sin modelos registrados asertado por lectura
// (len(HLE.Botones)==0 y ninguna vista UITabBar/UITableView/
// UICollectionView/UISlider/UIStepper/UISegmentedControl en
// HLE.Vistas)—, en terminada con latch liberado B138 por
// camino real (bucle ocupado + ended encolado sin entregar +
// cierre sin preservar). Fixture declarado: stub Thumb bx lr
// 0x4770@0x7100 para el genérico touchesEnded del drenado y
// stub ARM bx lr @0x7500 para la acción del picker (no
// ejercido: sin captura no hay disparo que terminar); la vía
// de cierre del genérico del drenado se rotula exacta en el
// cuerpo/log (Ejecutar-en-terminada con presupuesto acotado
// y, solo si no termina, SvcEventoFin de arnés —sin afirmar
// «drenado por producción» ni «el stub lo termina» para un
// cierre que no ocurrió por esa vía—). Sin began entregado
// disfrazado de sin-pan: la condición que falta se fija como
// hecho medido, no se fuerza el consumo.
func TestIdleEndedPickerSinPanB168(t *testing.T) {
	m, pickerObj := crearPickerB35(t, true, componentesB35)
	m.Memoria.Escribir16(0x7100, 0x4770)     // genérico touchesEnded: bx lr (Thumb)
	m.Memoria.Escribir32(0x7500, 0xE12FFF1E) // pickerView:didSelect...: bx lr (ARM, no ejercido sin captura)
	// Geometría, componentes y selección previa leídas POR OBSERVABLE:
	vista := m.HLE.Vistas[pickerObj]
	if vista == nil || vista.Clase != "UIPickerView" {
		t.Fatalf("precondición vista picker=%+v, esperada UIPickerView", vista)
	}
	if vista.Rect != [4]float32{20, 20, 320, 216} {
		t.Fatalf("precondición frame picker=%v, esperado (20,20,320,216)", vista.Rect)
	}
	if len(vista.PickerComponentes) != 2 || len(vista.PickerComponentes[1]) != 3 {
		t.Fatalf("precondición componentes=%v, esperado 2 componentes × 3 filas", vista.PickerComponentes)
	}
	if vista.PickerDeshabilitado {
		t.Fatal("precondición: picker deshabilitado en el modelo, esperado habilitado")
	}
	if len(vista.PickerSeleccion) != 2 {
		t.Fatalf("precondición PickerSeleccion=%v, esperado 2 entradas", vista.PickerSeleccion)
	}
	selPrevia := append([]int(nil), vista.PickerSeleccion...)
	anchoComp := anchoComponentePicker(vista.Rect[2], len(vista.PickerComponentes))
	if anchoComp <= 0 {
		t.Fatalf("precondición anchoComponentePicker=%v, esperado >0", anchoComp)
	}
	// Destino != previo en el componente 1, elegido desde el campo leído.
	destinoFila := 2
	if selPrevia[1] == destinoFila {
		destinoFila = 0
	}
	c1x := vista.Rect[0] + anchoComp*1 + anchoComp/2
	c1y := vista.Rect[1] + float32(altoFilaPicker)*float32(destinoFila) + float32(altoFilaPicker)/2
	if !(c1x >= vista.Rect[0]+anchoComp && c1x < vista.Rect[0]+anchoComp*2 && c1y >= vista.Rect[1]+float32(altoFilaPicker)*float32(destinoFila) && c1y < vista.Rect[1]+float32(altoFilaPicker)*float32(destinoFila+1)) {
		t.Fatalf("precondición: C1=(%v,%v) fuera de la celda destino (comp 1, fila %d) re-derivada", c1x, c1y, destinoFila)
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" || v.Clase == "UITableView" || v.Clase == "UICollectionView" || v.Clase == "UISlider" || v.Clase == "UIStepper" || v.Clase == "UISegmentedControl" {
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if m.pickerActivo {
		t.Fatal("precondición: pickerActivo=true sin began capturado, esperado false (sin captura)")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", c1x, c1y) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v selPrevia=%v destinoFila=%d C1=(%v,%v)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, selPrevia, destinoFila, c1x, c1y)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != c1x || it.y != c1y || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (%v,%v) sin bypass en la celda destino", it, c1x, c1y)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != c1x || m.colaToqueY != c1y {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (%v,%v)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY, c1x, c1y)
	}
	if vista.PickerSeleccion[0] != selPrevia[0] || vista.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("precondición: PickerSeleccion pre-sonda=%v, esperado previo %v intacto", vista.PickerSeleccion, selPrevia)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, pickerDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") {
			pickerDiag0++
		}
	}
	if controlUI0 != 0 || pickerDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d UIPickerView=%d, esperado 0/0 antes de la sonda", controlUI0, pickerDiag0)
	}
	// Sonda idle directa: cadena || en orden; el picker
	// retorna false en su guarda de tracking (sin captura) y
	// la abstención sale sin evento ni extracción.
	m.DespacharEventoUI()
	controlUISonda, pickerDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") {
			pickerDiagSonda++
		}
	}
	t.Logf("tras sonda picker-sin-pan: sel=%v activo=%v cola=%d UIControl=%d pickerDiag=%d entregadosDelta=%d eventosDelta=%d",
		vista.PickerSeleccion, m.EventoActivo, len(m.colaToques), controlUISonda, pickerDiagSonda, m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if vista.PickerSeleccion[0] != selPrevia[0] || vista.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("la sonda cambió la selección del picker sin captura (sel=%v, previa=%v): el despachador idle exige pickerActivo, esperado intacta", vista.PickerSeleccion, selPrevia)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento sin consumo de la cadena, esperado EventoActivo=false (abstención sin sintetizar)")
	}
	if controlUISonda != 0 || pickerDiagSonda != 0 {
		t.Fatalf("Diag tras sonda: UIControl=%d UIPickerView=%d, esperado 0/0 (sin consumo en ningún eslabón)", controlUISonda, pickerDiagSonda)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != c1x || m.colaToques[0].y != c1y {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C1 intacto (sin extracción sin consumo: lo entregará el drenado)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q, esperado sigue pendiente touchesEnded", m.tocoPendiente, m.colaToqueSel)
	}
	if m.pickerActivo {
		t.Fatal("pickerActivo=true tras la sonda sin began capturado, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el
	// ended se entrega exactamente una vez contada por la vía
	// genérica (hasta el IMP touchesEnded de VistaPrueba, stub
	// declarado) SIN cambiar la selección (sin captura tampoco
	// al drenar). Si Ejecutar no termina ese evento en 100
	// pasos (stub de retorno oscilante medido en B162-B167),
	// se cierra por SvcEventoFin de arnés rotulado como tal.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó el genérico del drenado en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado picker: via=%s pasos=%d activo=%v cola=%d sel=%v", viaCierre, pasos, m.EventoActivo, len(m.colaToques), vista.PickerSeleccion)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if vista.PickerSeleccion[0] != selPrevia[0] || vista.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("el drenado cambió la selección del picker sin captura (sel=%v, previa=%v), esperado intacta", vista.PickerSeleccion, selPrevia)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (ended genérico contado una vez, endpoint con handler)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado; invariante B159 restaurado)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido (la vía genérica no lo incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	pickerDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIPickerView 0x") {
			pickerDiagTotal++
		}
	}
	if pickerDiagTotal != 0 {
		t.Fatalf("Diag UIPickerView TOTAL=%d, esperado 0 (sin captura no hay disparo en sonda ni drenado)", pickerDiagTotal)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-picker: sin captura el despachador idle no consume (guarda B35); la abstencion deja el ended para el drenado contado, seleccion intacta (via=%s)", viaCierre)
}

// TestIdleEndedPaginaSinPanB169 (eslabón
// despacharPaginaUIKit de la cadena idle ||, CARACTERIZACIÓN
// del no-consumo sin captura, tests-only salvo arreglo si la
// traza prueba otra cosa): el despachador idle de página
// EXIGE tracking (paginaActivo, guarda B66 en
// dyld.go:6773-6775 en esta rama: «un toque terminado SOLO
// aplica si un began capturó ESTE page control»), como
// segmentado/picker en B167/B168 y a diferencia de
// slider/stepper. Sin began entregado no hay captura: la
// sonda recorre la cadena en orden (botón/tab/tabla/
// colección/slider/stepper/segmentado/picker en falso
// declarados por su corte real en este fixture), la página
// retorna false en su guarda de tracking y la abstención de
// B160-corrección sale sin evento ni extracción; el drenado
// entrega el ended una vez contada por la vía genérica SIN
// cambiar la página. Escenario sin pan (nunca began de
// scroll; panActivo=false y paginaActivo=false leídos del
// modelo —sin began entregado disfrazado de sin-pan—) +
// touchesEnded@C1=(170,38) pendiente DENTRO de la mitad
// derecha del UIPageControl del fixture B66 verificado POR
// OBSERVABLE (frame leído de HLE.Vistas: (20,20,200,36);
// páginas leídas (5 fijadas por el arnés); página PREVIA
// capturada del modelo sin manipularla; destino != previo
// re-derivado del campo leído y de la regla de esta rama
// (mitad derecha ⇒ +1 con clamp [0,páginas-1]) y C1 dentro
// de esa mitad desde los campos leídos) y fuera de
// botón/tab/tabla/colección/slider/stepper/segmentado/picker
// anteriores en la cadena —declarado por eslabón: sin modelos
// registrados asertado por lectura (len(HLE.Botones)==0 y
// ninguna vista UITabBar/UITableView/UICollectionView/
// UISlider/UIStepper/UISegmentedControl/UIPickerView en
// HLE.Vistas)—, en terminada con latch liberado B138 por
// camino real (bucle ocupado + ended encolado sin entregar +
// cierre sin preservar). Fixture declarado: stub Thumb bx lr
// 0x4770@0x7100 para el genérico touchesEnded del drenado y
// stub ARM bx lr @0x7300 para la acción paginaCambiada: (no
// ejercido: sin captura no hay disparo que terminar); la vía
// de cierre del genérico del drenado se rotula exacta en el
// cuerpo/log (Ejecutar-en-terminada con presupuesto acotado
// y, solo si no termina, SvcEventoFin de arnés —sin afirmar
// «drenado por producción» ni «el stub lo termina» para un
// cierre que no ocurrió por esa vía—). Sin began entregado
// disfrazado de sin-pan: la condición que falta se fija como
// hecho medido, no se fuerza el consumo.
func TestIdleEndedPaginaSinPanB169(t *testing.T) {
	m, pagObj := crearPaginaB66(t, true)
	m.Memoria.Escribir16(0x7100, 0x4770)     // genérico touchesEnded: bx lr (Thumb)
	m.Memoria.Escribir32(0x7300, 0xE12FFF1E) // paginaCambiada:: bx lr (ARM, no ejercido sin captura)
	fijarPaginasB66(t, m, pagObj, 5)
	// Geometría, páginas y página previa leídas POR OBSERVABLE:
	vista := m.HLE.Vistas[pagObj]
	if vista == nil || vista.Clase != "UIPageControl" {
		t.Fatalf("precondición vista página=%+v, esperada UIPageControl", vista)
	}
	if vista.Rect != [4]float32{20, 20, 200, 36} {
		t.Fatalf("precondición frame página=%v, esperado (20,20,200,36)", vista.Rect)
	}
	if vista.Paginas != 5 {
		t.Fatalf("precondición Paginas=%d, esperado 5 fijado por el arnés", vista.Paginas)
	}
	if vista.PaginaDeshabilitado {
		t.Fatal("precondición: page control deshabilitado en el modelo, esperado habilitado")
	}
	paginaPrevia := vista.PaginaActual
	// Destino re-derivado de la regla de esta rama (mitad derecha
	// suma 1 con clamp [0,páginas-1]) desde el campo leído.
	destino := paginaPrevia + 1
	if destino > vista.Paginas-1 {
		destino = vista.Paginas - 2
	}
	if destino == paginaPrevia {
		t.Fatalf("precondición: destino=%d == previo=%d, el cambio debe ser observable si hubiera consumo", destino, paginaPrevia)
	}
	mitad := vista.Rect[0] + vista.Rect[2]/2
	c1x := mitad + vista.Rect[2]/4 // centro de la mitad derecha
	c1y := vista.Rect[1] + vista.Rect[3]/2
	if !(c1x >= mitad && c1x <= vista.Rect[0]+vista.Rect[2] && c1y >= vista.Rect[1] && c1y <= vista.Rect[1]+vista.Rect[3]) {
		t.Fatalf("precondición: C1=(%v,%v) fuera de la mitad derecha leída (mitad=%v)", c1x, c1y, mitad)
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" || v.Clase == "UITableView" || v.Clase == "UICollectionView" || v.Clase == "UISlider" || v.Clase == "UIStepper" || v.Clase == "UISegmentedControl" || v.Clase == "UIPickerView" {
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if m.paginaActivo {
		t.Fatal("precondición: paginaActivo=true sin began capturado, esperado false (sin captura)")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", c1x, c1y) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v paginaPrevia=%d destino=%d C1=(%v,%v)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, paginaPrevia, destino, c1x, c1y)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != c1x || it.y != c1y || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (%v,%v) sin bypass en la mitad derecha", it, c1x, c1y)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != c1x || m.colaToqueY != c1y {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (%v,%v)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY, c1x, c1y)
	}
	if vista.PaginaActual != paginaPrevia {
		t.Fatalf("precondición: PaginaActual pre-sonda=%d, esperado previo %d intacto", vista.PaginaActual, paginaPrevia)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, paginaDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			paginaDiag0++
		}
	}
	if controlUI0 != 0 || paginaDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d valueChanged=%d, esperado 0/0 antes de la sonda", controlUI0, paginaDiag0)
	}
	// Sonda idle directa: cadena || en orden; la página
	// retorna false en su guarda de tracking (sin captura) y
	// la abstención sale sin evento ni extracción.
	m.DespacharEventoUI()
	controlUISonda, paginaDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			paginaDiagSonda++
		}
	}
	t.Logf("tras sonda pagina-sin-pan: pagina=%d activo=%v cola=%d UIControl=%d valueChangedDiag=%d entregadosDelta=%d eventosDelta=%d",
		vista.PaginaActual, m.EventoActivo, len(m.colaToques), controlUISonda, paginaDiagSonda, m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if vista.PaginaActual != paginaPrevia {
		t.Fatalf("la sonda cambió la página sin captura (pagina=%d, previa=%d): el despachador idle exige paginaActivo, esperado intacta", vista.PaginaActual, paginaPrevia)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento sin consumo de la cadena, esperado EventoActivo=false (abstención sin sintetizar)")
	}
	if controlUISonda != 0 || paginaDiagSonda != 0 {
		t.Fatalf("Diag tras sonda: UIControl=%d valueChanged=%d, esperado 0/0 (sin consumo en ningún eslabón)", controlUISonda, paginaDiagSonda)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != c1x || m.colaToques[0].y != c1y {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C1 intacto (sin extracción sin consumo: lo entregará el drenado)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q, esperado sigue pendiente touchesEnded", m.tocoPendiente, m.colaToqueSel)
	}
	if m.paginaActivo {
		t.Fatal("paginaActivo=true tras la sonda sin began capturado, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el
	// ended se entrega exactamente una vez contada por la vía
	// genérica (hasta el IMP touchesEnded de VistaPrueba, stub
	// declarado) SIN cambiar la página (sin captura tampoco al
	// drenar). Si Ejecutar no termina ese evento en 100 pasos
	// (stub de retorno oscilante medido en B162-B168), se
	// cierra por SvcEventoFin de arnés rotulado como tal.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó el genérico del drenado en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado pagina: via=%s pasos=%d activo=%v cola=%d pagina=%d", viaCierre, pasos, m.EventoActivo, len(m.colaToques), vista.PaginaActual)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if vista.PaginaActual != paginaPrevia {
		t.Fatalf("el drenado cambió la página sin captura (pagina=%d, previa=%d), esperado intacta", vista.PaginaActual, paginaPrevia)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (ended genérico contado una vez, endpoint con handler)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado; invariante B159 restaurado)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido (la vía genérica no lo incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	paginaDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			paginaDiagTotal++
		}
	}
	if paginaDiagTotal != 0 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado 0 (sin captura no hay disparo en sonda ni drenado)", paginaDiagTotal)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-pagina: sin captura el despachador idle no consume (guarda B66); la abstencion deja el ended para el drenado contado, pagina intacta (via=%s)", viaCierre)
}

// TestIdleEndedToolbarSinPanB170 (eslabón
// despacharToolbarUIKit de la cadena idle ||, CARACTERIZACIÓN
// del no-consumo sin captura, tests-only salvo arreglo si la
// traza prueba otra cosa): el despachador idle de toolbar
// EXIGE tracking (toolbarActivo, guarda B68 en
// dyld.go:6997-6999 en esta rama: «un toque terminado SOLO
// aplica si un began capturó ESTA toolbar»), como
// segmentado/picker/página en B167-B169 y a diferencia de
// botón/tab/tabla/colección/slider/stepper/switch. Sin began
// entregado no hay captura: la sonda recorre la cadena en
// orden (botón/tab/tabla/colección/slider/stepper/segmentado/
// picker/página en falso declarados por su corte real en este
// fixture), la toolbar retorna false en su guarda de tracking
// y la abstención de B160-corrección sale sin evento ni
// extracción; el drenado entrega el ended una vez contada
// por la vía genérica SIN despachar el item. Escenario sin
// pan (nunca began de scroll; panActivo=false y
// toolbarActivo=false leídos del modelo —sin began entregado
// disfrazado de sin-pan—) + touchesEnded@C1=(164,40) pendiente
// DENTRO del item destino (índice 1, «Dos») de la UIToolbar
// del fixture B68 verificado POR OBSERVABLE (frame leído de
// HLE.Vistas: (20,20,290,40); items leídos de ToolbarItems e
// ItemsBarra (título/acción/habilitado del destino); C1 dentro
// del segmento destino re-derivado de esos campos con la
// regla de esta rama: segW=int(ancho)/n=96, spans
// [20,116) [116,212) [212,308); centro del destino) y fuera de
// botón/tab/tabla/colección/slider/stepper/segmentado/picker/
// página anteriores en la cadena —declarado por eslabón: sin
// modelos registrados asertado por lectura
// (len(HLE.Botones)==0 y ninguna vista UITabBar/UITableView/
// UICollectionView/UISlider/UIStepper/UISegmentedControl/
// UIPickerView/UIPageControl en HLE.Vistas)—), en terminada
// con latch liberado B138 por camino real (bucle ocupado +
// ended encolado sin entregar + cierre sin preservar).
// Fixture declarado: stub Thumb bx lr 0x4770@0x7100 para el
// genérico touchesEnded del drenado y stub ARM bx lr @0x7410
// para la acción dos: del item destino (no ejercido: sin
// captura no hay disparo que terminar); la vía de cierre del
// genérico del drenado se rotula exacta en el cuerpo/log
// (Ejecutar-en-terminada con presupuesto acotado y, solo si
// no termina, SvcEventoFin de arnés —sin afirmar «drenado por
// producción» ni «el stub lo termina» para un cierre que no
// ocurrió por esa vía—). Sin began entregado disfrazado de
// sin-pan: la condición que falta se fija como hecho medido,
// no se fuerza el consumo.
func TestIdleEndedToolbarSinPanB170(t *testing.T) {
	m, barObj, items, _ := crearToolbarB68(t, false, true)
	m.Memoria.Escribir16(0x7100, 0x4770)        // genérico touchesEnded: bx lr (Thumb)
	m.Memoria.Escribir32(impDosB68, 0xE12FFF1E) // dos:: bx lr (ARM, no ejercido sin captura)
	// Geometría e items leídos POR OBSERVABLE del modelo:
	vista := m.HLE.Vistas[barObj]
	if vista == nil || vista.Clase != "UIToolbar" {
		t.Fatalf("precondición vista toolbar=%+v, esperada UIToolbar", vista)
	}
	if vista.Rect != [4]float32{20, 20, 290, 40} {
		t.Fatalf("precondición frame toolbar=%v, esperado (20,20,290,40)", vista.Rect)
	}
	if len(vista.ToolbarItems) != 3 {
		t.Fatalf("precondición ToolbarItems=%v, esperado 3 items del fixture B68", vista.ToolbarItems)
	}
	for i, it := range vista.ToolbarItems {
		if it != items[i] {
			t.Fatalf("precondición ToolbarItems[%d]=0x%X, esperado 0x%X del fixture", i, it, items[i])
		}
	}
	itemDestino := m.HLE.ItemsBarra[items[1]]
	if itemDestino == nil || itemDestino.Titulo != "Dos" || itemDestino.Accion != "dos:" || !itemDestino.Habilitado {
		t.Fatalf("precondición item destino=%+v, esperado Dos/dos: habilitado", itemDestino)
	}
	segW := float32(int(vista.Rect[2]) / len(vista.ToolbarItems))
	c1x := vista.Rect[0] + segW*1 + segW/2
	c1y := vista.Rect[1] + vista.Rect[3]/2
	if segW != 96 || !(c1x >= vista.Rect[0]+segW && c1x < vista.Rect[0]+segW*2 && c1y >= vista.Rect[1] && c1y <= vista.Rect[1]+vista.Rect[3]) {
		t.Fatalf("precondición: C1=(%v,%v) segW=%v fuera del segmento destino [116,212) re-derivado", c1x, c1y, segW)
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" || v.Clase == "UITableView" || v.Clase == "UICollectionView" || v.Clase == "UISlider" || v.Clase == "UIStepper" || v.Clase == "UISegmentedControl" || v.Clase == "UIPickerView" || v.Clase == "UIPageControl" {
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if m.toolbarActivo {
		t.Fatal("precondición: toolbarActivo=true sin began capturado, esperado false (sin captura)")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", c1x, c1y) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v C1=(%v,%v)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, c1x, c1y)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != c1x || it.y != c1y || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (%v,%v) sin bypass en el segmento destino", it, c1x, c1y)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != c1x || m.colaToqueY != c1y {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (%v,%v)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY, c1x, c1y)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, toolbarDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UIToolbar 0x") {
			toolbarDiag0++
		}
	}
	if controlUI0 != 0 || toolbarDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d UIToolbar=%d, esperado 0/0 antes de la sonda", controlUI0, toolbarDiag0)
	}
	// Sonda idle directa: cadena || en orden; la toolbar
	// retorna false en su guarda de tracking (sin captura) y
	// la abstención sale sin evento ni extracción.
	m.DespacharEventoUI()
	controlUISonda, toolbarDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UIToolbar 0x") {
			toolbarDiagSonda++
		}
	}
	t.Logf("tras sonda toolbar-sin-pan: activo=%v cola=%d UIControl=%d toolbarDiag=%d entregadosDelta=%d eventosDelta=%d",
		m.EventoActivo, len(m.colaToques), controlUISonda, toolbarDiagSonda, m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento sin consumo de la cadena, esperado EventoActivo=false (abstención sin sintetizar)")
	}
	if controlUISonda != 0 || toolbarDiagSonda != 0 {
		t.Fatalf("Diag tras sonda: UIControl=%d UIToolbar=%d, esperado 0/0 (sin consumo en ningún eslabón)", controlUISonda, toolbarDiagSonda)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != c1x || m.colaToques[0].y != c1y {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C1 intacto (sin extracción sin consumo: lo entregará el drenado)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q, esperado sigue pendiente touchesEnded", m.tocoPendiente, m.colaToqueSel)
	}
	if m.toolbarActivo {
		t.Fatal("toolbarActivo=true tras la sonda sin began capturado, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el
	// ended se entrega exactamente una vez contada por la vía
	// genérica (hasta el IMP touchesEnded de VistaPrueba, stub
	// declarado) SIN despachar el item (sin captura tampoco al
	// drenar: el despachador exige tracking en ambos caminos).
	// Si Ejecutar no termina ese evento en 100 pasos (stub de
	// retorno oscilante medido en B162-B169), se cierra por
	// SvcEventoFin de arnés rotulado como tal.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó el genérico del drenado en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado toolbar: via=%s pasos=%d activo=%v cola=%d", viaCierre, pasos, m.EventoActivo, len(m.colaToques))
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (ended genérico contado una vez, endpoint con handler)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado; invariante B159 restaurado)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido (la vía genérica no lo incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	toolbarDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIToolbar 0x") {
			toolbarDiagTotal++
		}
	}
	if toolbarDiagTotal != 0 {
		t.Fatalf("Diag UIToolbar TOTAL=%d, esperado 0 (sin captura no hay despacho en sonda ni drenado)", toolbarDiagTotal)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-toolbar: sin captura el despachador idle no consume (guarda B68); la abstencion deja el ended para el drenado contado, sin despacho (via=%s)", viaCierre)
}

// TestIdleEndedNavItemSinPanB171 (eslabón
// despacharNavItemUIKit de la cadena idle ||, CARACTERIZACIÓN
// del no-consumo sin captura, tests-only salvo arreglo si la
// traza prueba otra cosa): el despachador idle de nav item
// EXIGE tracking (navItemActivo, guarda B83 en
// dyld.go:6886-6888 en esta rama: «solo aplica con la captura
// de began viva (tracking-gated)»), como segmentado/picker/
// página/toolbar en B167-B170 y a diferencia de
// botón/tab/tabla/colección/slider/stepper/switch. Sin began
// entregado no hay captura: la sonda recorre la cadena en
// orden (botón/tab/tabla/colección/slider/stepper/segmentado/
// picker/página/toolbar en falso declarados por su corte real
// en este fixture), el nav item retorna false en su guarda de
// tracking y la abstención de B160-corrección sale sin evento
// ni extracción; el drenado entrega el ended una vez contada
// por la vía genérica SIN despachar el item. Escenario sin
// pan (nunca began de scroll; panActivo=false y
// navItemActivo=false leídos del modelo —sin began entregado
// disfrazado de sin-pan—) + touchesEnded@C1=(290,22) pendiente
// DENTRO del item derecho de la UINavigationBar del fixture
// B83 verificado POR OBSERVABLE (frame leído de HLE.Vistas:
// (0,0,320,44); items derecho leído vía getter
// rightBarButtonItem tras fijarlos por dispatch como en B83
// (acción der: habilitado leída de ItemsBarra); C1 dentro de
// la zona derecha re-derivado de esos campos con la regla de
// esta rama: rel >= ancho-anchoSlotNav (260)) y fuera de
// botón/tab/tabla/colección/slider/stepper/segmentado/picker/
// página/toolbar anteriores en la cadena —declarado por
// eslabón: sin modelos registrados asertado por lectura
// (len(HLE.Botones)==0 y ninguna vista UITabBar/UITableView/
// UICollectionView/UISlider/UIStepper/UISegmentedControl/
// UIPickerView/UIPageControl/UIToolbar en HLE.Vistas)—), en
// terminada con latch liberado B138 por camino real (bucle
// ocupado + ended encolado sin entregar + cierre sin
// preservar). Fixture declarado: VistaPrueba registrada como
// en B27 (el fixture B83 no la fija: IMP touchesEnded
// 0x7100 con stub Thumb bx lr que NO termina el genérico del
// drenado en 100 pasos medidos —oscilación FFE0/FFE4 como en
// B162-B170; lo cierra el arnés vía SvcEventoFin, ver abajo—)
// y stub ARM bx lr @0x7310
// para la acción der: del item derecho (no ejercido: sin
// captura no hay disparo que terminar); la vía de cierre del
// genérico del drenado se rotula exacta en el cuerpo/log
// (Ejecutar-en-terminada con presupuesto acotado y, solo si
// no termina, SvcEventoFin de arnés —sin afirmar «drenado por
// producción» ni «el stub lo termina» para un cierre que no
// ocurrió por esa vía—). Sin began entregado disfrazado de
// sin-pan: la condición que falta se fija como hecho medido,
// no se fuerza el consumo.
func TestIdleEndedNavItemSinPanB171(t *testing.T) {
	m, barObj, itemIzq, itemDer := crearNavItemsB83(t)
	fijarAmbosB83(t, m, barObj, itemIzq, itemDer)
	// FIXTURE DECLARADO: VistaPrueba + stubs (ver cabecera).
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}
	m.Memoria.Escribir16(0x7100, 0x4770)           // genérico touchesEnded: bx lr (Thumb)
	m.Memoria.Escribir32(impNavDerB83, 0xE12FFF1E) // der:: bx lr (ARM, no ejercido sin captura)
	// Geometría e items leídos POR OBSERVABLE del modelo:
	vista := m.HLE.Vistas[barObj]
	if vista == nil || vista.Clase != "UINavigationBar" {
		t.Fatalf("precondición vista nav=%+v, esperada UINavigationBar", vista)
	}
	if vista.Rect != [4]float32{0, 0, 320, 44} {
		t.Fatalf("precondición frame nav=%v, esperado (0,0,320,44)", vista.Rect)
	}
	if got := itemLateralB83(t, m, barObj, false); got != itemDer {
		t.Fatalf("precondición rightBarButtonItem leído=0x%X, esperado destino 0x%X", got, itemDer)
	}
	if got := itemLateralB83(t, m, barObj, true); got != itemIzq {
		t.Fatalf("precondición leftBarButtonItem leído=0x%X, esperado 0x%X", got, itemIzq)
	}
	itemDestino := m.HLE.ItemsBarra[itemDer]
	if itemDestino == nil || itemDestino.Accion != "der:" || !itemDestino.Habilitado {
		t.Fatalf("precondición item destino=%+v, esperado der: habilitado", itemDestino)
	}
	// C1 dentro de la zona derecha re-derivado de los campos leídos:
	// rel >= ancho-anchoSlotNav (slot fijo de esta rama).
	zonaDerDesde := vista.Rect[2] - anchoSlotNav
	c1x := vista.Rect[0] + zonaDerDesde + anchoSlotNav/2
	c1y := vista.Rect[1] + vista.Rect[3]/2
	if !(c1x >= vista.Rect[0]+zonaDerDesde && c1x <= vista.Rect[0]+vista.Rect[2] && c1y >= vista.Rect[1] && c1y <= vista.Rect[1]+vista.Rect[3]) {
		t.Fatalf("precondición: C1=(%v,%v) fuera de la zona derecha leída (desde rel=%v)", c1x, c1y, zonaDerDesde)
	}
	// Eslabones anteriores sin modelos en este fixture (leído):
	if len(m.HLE.Botones) != 0 {
		t.Fatalf("precondición: Botones=%d, esperado 0 (primer eslabón || retorna false)", len(m.HLE.Botones))
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" || v.Clase == "UITableView" || v.Clase == "UICollectionView" || v.Clase == "UISlider" || v.Clase == "UIStepper" || v.Clase == "UISegmentedControl" || v.Clase == "UIPickerView" || v.Clase == "UIPageControl" || v.Clase == "UIToolbar" {
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if m.navItemActivo {
		t.Fatal("precondición: navItemActivo=true sin began capturado, esperado false (sin captura)")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", c1x, c1y) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v C1=(%v,%v)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, c1x, c1y)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != c1x || it.y != c1y || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (%v,%v) sin bypass en la zona derecha", it, c1x, c1y)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != c1x || m.colaToqueY != c1y {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (%v,%v)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY, c1x, c1y)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, navDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UINavigationBar 0x") {
			navDiag0++
		}
	}
	if controlUI0 != 0 || navDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d UINavigationBar=%d, esperado 0/0 antes de la sonda", controlUI0, navDiag0)
	}
	// Sonda idle directa: cadena || en orden; el nav item
	// retorna false en su guarda de tracking (sin captura) y
	// la abstención sale sin evento ni extracción.
	m.DespacharEventoUI()
	controlUISonda, navDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UINavigationBar 0x") {
			navDiagSonda++
		}
	}
	t.Logf("tras sonda navitem-sin-pan: activo=%v cola=%d UIControl=%d navDiag=%d entregadosDelta=%d eventosDelta=%d",
		m.EventoActivo, len(m.colaToques), controlUISonda, navDiagSonda, m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento sin consumo de la cadena, esperado EventoActivo=false (abstención sin sintetizar)")
	}
	if controlUISonda != 0 || navDiagSonda != 0 {
		t.Fatalf("Diag tras sonda: UIControl=%d UINavigationBar=%d, esperado 0/0 (sin consumo en ningún eslabón)", controlUISonda, navDiagSonda)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != c1x || m.colaToques[0].y != c1y {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C1 intacto (sin extracción sin consumo: lo entregará el drenado)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q, esperado sigue pendiente touchesEnded", m.tocoPendiente, m.colaToqueSel)
	}
	if m.navItemActivo {
		t.Fatal("navItemActivo=true tras la sonda sin began capturado, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el
	// ended se entrega exactamente una vez contada por la vía
	// genérica (hasta el IMP touchesEnded de VistaPrueba, stub
	// declarado) SIN despachar el item (sin captura tampoco al
	// drenar). Si Ejecutar no termina ese evento en 100 pasos
	// (stub de retorno oscilante medido en B162-B170), se
	// cierra por SvcEventoFin de arnés rotulado como tal.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó el genérico del drenado en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado navitem: via=%s pasos=%d activo=%v cola=%d", viaCierre, pasos, m.EventoActivo, len(m.colaToques))
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (ended genérico contado una vez, endpoint con handler)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado; invariante B159 restaurado)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido (la vía genérica no lo incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	navDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UINavigationBar 0x") {
			navDiagTotal++
		}
	}
	if navDiagTotal != 0 {
		t.Fatalf("Diag UINavigationBar TOTAL=%d, esperado 0 (sin captura no hay despacho en sonda ni drenado)", navDiagTotal)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-navitem: sin captura el despachador idle no consume (guarda B83); la abstencion deja el ended para el drenado contado, sin despacho (via=%s)", viaCierre)
}

// TestIdleEndedAlertaSinPanB172 (eslabón
// despacharAlertaUIKit de la cadena idle ||, CARACTERIZACIÓN
// del no-consumo sin captura, tests-only salvo arreglo si la
// traza prueba otra cosa): el despachador idle de alerta
// EXIGE tracking (alertaActivo, guarda B36 en
// dyld.go:7273-7275 en esta rama: «un toque terminado SOLO
// aplica si un began capturó la alerta»), como
// segmentado/picker/página/toolbar/nav en B167-B171 y a
// diferencia de botón/tab/tabla/colección/slider/stepper/
// switch. Sin began entregado no hay captura: la sonda
// recorre la cadena en orden (botón/tab/tabla/colección/
// slider/stepper/segmentado/picker/página/toolbar/nav en
// falso declarados por su corte real en este fixture), la
// alerta retorna false en su guarda de tracking y la
// abstención de B160-corrección sale sin evento ni
// extracción; el drenado entrega el ended una vez contada
// por la vía genérica SIN despachar el botón ni descartar la
// alerta. Escenario sin pan (nunca began de scroll;
// panActivo=false y alertaActivo=false leídos del modelo
// —sin began entregado disfrazado de sin-pan—) +
// touchesEnded@C1 pendiente DENTRO del botón destino
// (índice 0, «Cancelar») de la alerta del fixture B36
// verificado POR OBSERVABLE (caja derivada con cajaAlerta
// leída del modelo: frame del controlador y BoundsPantalla;
// botones leídos de AlertaCtrl (título/acción del destino);
// C1 dentro del botón destino re-derivado de esos campos con
// la regla de esta rama: banda inferior botY0 y segW por
// botón, centro del botón 0) y fuera de botón/tab/tabla/
// colección/slider/stepper/segmentado/picker/página/toolbar/
// nav anteriores en la cadena —declarado por eslabón: el
// botón subyacente del fixture ocupa justo el rect del botón
// 1 (leído de HLE.Botones) y C1 cae en el botón 0, fuera de su
// frame (hit negativo trazado por observable); sin modelos
// UITabBar/UITableView/UICollectionView/UISlider/UIStepper/
// UISegmentedControl/UIPickerView/UIPageControl/UIToolbar/
// UINavigationBar registrados asertado por lectura—), en
// terminada con latch liberado B138 por camino real (bucle
// ocupado + ended encolado sin entregar + cierre sin
// preservar). Fixture declarado: stub Thumb bx lr
// 0x4770@0x7100 para el genérico touchesEnded del drenado y
// stub ARM bx lr @0x7600 para cancelar: del botón destino (no
// ejercido: sin captura no hay disparo que terminar); la vía
// de cierre del genérico del drenado se rotula exacta en el
// cuerpo/log (Ejecutar-en-terminada con presupuesto acotado
// y, solo si no termina, SvcEventoFin de arnés —sin afirmar
// «drenado por producción» ni «el stub lo termina» para un
// cierre que no ocurrió por esa vía—). Sin began entregado
// disfrazado de sin-pan: la condición que falta se fija como
// hecho medido, no se fuerza el consumo.
func TestIdleEndedAlertaSinPanB172(t *testing.T) {
	m, esc := crearAlertaB36(t, true, true)
	presentarB23(t, m, esc.presentador, esc.alerta, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // genérico touchesEnded: bx lr (Thumb)
	m.Memoria.Escribir32(0x7600, 0xE12FFF1E) // cancelar:: bx lr (ARM, no ejercido sin captura)
	// Geometría, botones y estado previo leídos POR OBSERVABLE:
	ctrl := m.HLE.AlertaCtrl
	if ctrl == nil || ctrl.Objeto != esc.alerta {
		t.Fatalf("precondición AlertaCtrl=%+v, esperado objeto 0x%X", ctrl, esc.alerta)
	}
	if len(ctrl.Botones) != 2 || ctrl.Botones[0].Titulo != "Cancelar" || ctrl.Botones[0].Accion != "cancelar:" {
		t.Fatalf("precondición botones=%+v, esperado [Cancelar/cancelar: Aceptar/aceptar:]", ctrl.Botones)
	}
	if len(m.HLE.ModalPila) != 1 || m.HLE.ModalPila[0].Presentado != esc.alerta {
		t.Fatalf("precondición ModalPila=%+v, esperado la alerta presentada", m.HLE.ModalPila)
	}
	vistaAlerta := m.HLE.Vistas[esc.alerta]
	if vistaAlerta == nil {
		t.Fatal("precondición: vista de la alerta no existe en el modelo")
	}
	caja := cajaAlerta(vistaAlerta, m.HLE.BoundsPantalla())
	if caja[2] <= 0 || caja[3] <= 0 {
		t.Fatalf("precondición cajaAlerta=%v, esperado caja válida derivada del frame leído", caja)
	}
	botY0 := caja[1] + caja[3] - alertaBotonesMargI - alertaBotonesAlto
	segW := float32(int(caja[2]) / len(ctrl.Botones))
	c1x := caja[0] + segW/2
	c1y := botY0 + alertaBotonesAlto/2
	if segW != 130 || !(c1x >= caja[0] && c1x < caja[0]+segW && c1y >= botY0 && c1y <= botY0+alertaBotonesAlto) {
		t.Fatalf("precondición: C1=(%v,%v) segW=%v fuera del botón 0 [x %v,%v) re-derivado de la caja leída %v", c1x, c1y, segW, caja[0], caja[0]+segW, caja)
	}
	// Eslabón botón anterior: el subyacente ocupa el botón 1; C1 en el 0 queda fuera (leído):
	botonBase := m.HLE.Botones[esc.botonBase]
	if botonBase == nil {
		t.Fatal("precondición: botón subyacente del fixture no existe en el modelo")
	}
	if c1x >= botonBase.X && c1x <= botonBase.X+botonBase.Ancho && c1y >= botonBase.Y && c1y <= botonBase.Y+botonBase.Alto {
		t.Fatalf("precondición: C1=(%v,%v) dentro del frame del botón subyacente leído (%v,%v %vx%v), el primer eslabón consumiría antes", c1x, c1y, botonBase.X, botonBase.Y, botonBase.Ancho, botonBase.Alto)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" || v.Clase == "UITableView" || v.Clase == "UICollectionView" || v.Clase == "UISlider" || v.Clase == "UIStepper" || v.Clase == "UISegmentedControl" || v.Clase == "UIPickerView" || v.Clase == "UIPageControl" || v.Clase == "UIToolbar" || v.Clase == "UINavigationBar" {
			t.Fatalf("precondición: vista 0x%X clase %s presente (eslabón anterior con modelo), esperado ninguna", obj, v.Clase)
		}
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began de scroll, esperado false")
	}
	if m.alertaActivo {
		t.Fatal("precondición: alertaActivo=true sin began capturado, esperado false (sin captura)")
	}
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", c1x, c1y) // ended@C1 encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v cola=%+v pilaModal=%d C1=(%v,%v)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.colaToques, len(m.HLE.ModalPila), c1x, c1y)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true sin began, esperado false (sin pan)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != c1x || it.y != c1y || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (%v,%v) sin bypass en el botón destino", it, c1x, c1y)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != c1x || m.colaToqueY != c1y {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (%v,%v)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY, c1x, c1y)
	}
	if len(m.HLE.ModalPila) != 1 || m.HLE.ModalPila[0].Presentado != esc.alerta {
		t.Fatalf("precondición: la alerta ya no está presentada (%+v), esperado intacta", m.HLE.ModalPila)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	controlUI0, alertaDiag0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UIAlertController 0x") {
			alertaDiag0++
		}
	}
	if controlUI0 != 0 || alertaDiag0 != 0 {
		t.Fatalf("precondición bases: UIControl=%d UIAlertController=%d, esperado 0/0 antes de la sonda", controlUI0, alertaDiag0)
	}
	// Sonda idle directa: cadena || en orden; la alerta
	// retorna false en su guarda de tracking (sin captura) y
	// la abstención sale sin evento ni extracción.
	m.DespacharEventoUI()
	controlUISonda, alertaDiagSonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UIAlertController 0x") {
			alertaDiagSonda++
		}
	}
	t.Logf("tras sonda alerta-sin-pan: activo=%v cola=%d UIControl=%d alertaDiag=%d entregadosDelta=%d eventosDelta=%d pila=%d",
		m.EventoActivo, len(m.colaToques), controlUISonda, alertaDiagSonda, m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, len(m.HLE.ModalPila))
	if m.panActivo {
		t.Fatal("la sonda armó el pan sin began, esperado sigue false")
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento sin consumo de la cadena, esperado EventoActivo=false (abstención sin sintetizar)")
	}
	if controlUISonda != 0 || alertaDiagSonda != 0 {
		t.Fatalf("Diag tras sonda: UIControl=%d UIAlertController=%d, esperado 0/0 (sin consumo en ningún eslabón)", controlUISonda, alertaDiagSonda)
	}
	if len(m.HLE.ModalPila) != 1 || m.HLE.ModalPila[0].Presentado != esc.alerta {
		t.Fatalf("la sonda descartó la alerta sin captura (pila=%+v), esperado sigue presentada intacta", m.HLE.ModalPila)
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != c1x || m.colaToques[0].y != c1y {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C1 intacto (sin extracción sin consumo: lo entregará el drenado)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q, esperado sigue pendiente touchesEnded", m.tocoPendiente, m.colaToqueSel)
	}
	if m.alertaActivo {
		t.Fatal("alertaActivo=true tras la sonda sin began capturado, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el
	// ended se entrega exactamente una vez contada por la vía
	// genérica (hasta el IMP touchesEnded de VistaPrueba, stub
	// declarado que no termina el evento en este fixture —
	// ver cierre rotulado abajo—) SIN despachar el botón ni
	// descartar la alerta (sin captura tampoco al drenar).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó el genérico del drenado en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado alerta: via=%s pasos=%d activo=%v cola=%d pila=%d", viaCierre, pasos, m.EventoActivo, len(m.colaToques), len(m.HLE.ModalPila))
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if len(m.HLE.ModalPila) != 1 || m.HLE.ModalPila[0].Presentado != esc.alerta {
		t.Fatalf("el drenado descartó la alerta sin captura (pila=%+v), esperado sigue presentada intacta", m.HLE.ModalPila)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (ended genérico contado una vez, endpoint con handler)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado; invariante B159 restaurado)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido (la vía genérica no lo incrementa)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	alertaDiagTotal := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIAlertController 0x") {
			alertaDiagTotal++
		}
	}
	if alertaDiagTotal != 0 {
		t.Fatalf("Diag UIAlertController TOTAL=%d, esperado 0 (sin captura no hay despacho en sonda ni drenado)", alertaDiagTotal)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-alerta: sin captura el despachador idle no consume (guarda B36); la abstencion deja el ended para el drenado contado, alerta intacta (via=%s)", viaCierre)
}

// TestIdleEndedBotonPanActivoB173 (precedencia del bloque pan
// sobre la cadena idle con ended sobre botón, tests-only salvo
// arreglo si la precedencia medida difiere): el mismo
// ended-sobre-botón de B160 pero con panActivo=true y
// coords != origen. Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(80,40) entregado directo que
// ARMA el pan sobre el scroll del fixture B27 (panActivo=true,
// origen leído de panX0/panY0); (b) evento ocupado abierto y
// touchesEnded@C1=(80,120) encolado SIN entregar
// (dy=80>60 desde C0; dentro del frame efectivo del botón
// leído de HLE.Botones[0x5000] (20,100,120,44) con offset de
// scroll 0 en el armado); (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. Adjunto
// UIRefreshControl del escenario B115: el disparo del pull en
// la sonda es la evidencia fuerte del consumo por bloque pan
// junto al offset (en el tope, dy descendente clampea el
// offset a 0). MEDIDO esperado: la rama de consumo del bloque
// pan (anterior a guarda/cadena/fallback) aplica pan con C1
// (dispara pull una vez), cierra el pan como ended consumido,
// EXTRAE el ended por sel+coords (B138) y retorna true sin
// alcanzar la cadena: el botón NO se acciona ni en la sonda ni
// al drenar (conteo estricto UIControl==0 en todo el
// escenario). Contraste con B160 en una frase: allí el mismo
// ended-sobre-botón SIN pan lo consumía la cadena (botón
// accionado una vez, extraído tras consumo); aquí el único
// cambio de estado es panActivo=true con coords!=origen y el
// consumidor pasa a ser el bloque pan, anterior a la cadena.
// Fixture declarado: stub ARM bx lr @0x7000 para la acción
// del botón (no ejercido si la precedencia se cumple: el
// evento del botón nunca se inicia).
func TestIdleEndedBotonPanActivoB173(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7000, 0xE12FFF1E) // accion: del botón: bx lr (ARM, no ejercido si precede el bloque pan)
	// Botón leído POR OBSERVABLE del modelo:
	boton := m.HLE.Botones[0x5000]
	if boton == nil {
		t.Fatal("precondición: HLE.Botones[0x5000] no existe en el fixture B27")
	}
	if boton.X != 20 || boton.Y != 100 || boton.Ancho != 120 || boton.Alto != 44 || boton.Target == 0 || boton.Accion == "" {
		t.Fatalf("precondición botón=%+v, esperado (20,100,120,44) con target/accion", boton)
	}
	// C1=(80,120) dentro del frame efectivo (offset de scroll 0).
	if !(80 >= boton.X && 80 <= boton.X+boton.Ancho && 120 >= boton.Y && 120 <= boton.Y+boton.Alto) {
		t.Fatal("precondición: C1=(80,120) fuera del frame del botón leído")
	}
	// (a) Began directo que arma el pan (origen C0=(80,40)).
	enviarPanB27(t, m, "began", 80, 40)
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (80,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, ended@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 80, 120) // ended@C1 encolado sin entregar (dy=80>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (80,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 80 || it.y != 120 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (80,120) sin bypass dentro del botón, != origen (80,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (80,120)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d, esperado 0/0 antes de la sonda", arranquesBase, controlUI0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el botón ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
	}
	t.Logf("tras sonda boton-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=80>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como ended")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY > offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v > previo %v: aplicar pan descendente desde el tope no sube el offset (clamp en 0 declarado)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0: el botón NO se accionó (la cadena ni se alcanzó por precedencia del bloque pan)", controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del botón), esperado ninguno activo (el bloque pan no inicia evento al consumir)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: la rama de consumo extrae el ended por sel+coords (B138)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado/cierre por producción: no queda nada en cola y
	// el botón nunca se acciona en todo el escenario.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre boton-pan-activo: pasos=%d activo=%v cola=%d", pasos, m.EventoActivo, len(m.colaToques))
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	controlUITotal, arranquesTotal := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario (el botón nunca se accionó: ni sonda ni drenado)", controlUITotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el botón nunca se accionó)", m.Mensajes)
	}
	t.Logf("idle-ended-boton-pan-activo: el bloque pan precede a la cadena, consume+extrae y dispara una vez; el botón nunca se acciona")
}

// TestIdleBeganBotonPanActivoB176 (guarda solo-began con pan
// armado y began pendiente SOBRE un botón, tests-only salvo
// arreglo si la precedencia medida difiere): complemento con
// botón de B156 (began con pan sin botón de por medio) y
// simétrico de B175 (ended en origen sobre botón). Secuencia
// real sin manipular latch/panActivo: (a) began@C0=(80,40)
// entregado directo que ARMA el pan (origen leído de
// panX0/panY0); (b) evento ocupado abierto y segundo
// touchesBegan@C1=(80,120) encolado SIN entregar por
// EnviarToqueInicio con bucle ocupado, DENTRO del frame
// efectivo del botón leído POR OBSERVABLE
// (HLE.Botones[0x5000]: (20,100,120,44), offset de scroll 0 en
// el armado) y con coords != origen (dy=80>60 desde C0,
// declarado: con adjunto B115 el no-disparo en la sonda es
// observable); (c) cierre sin preservar ⇒ terminada con latch
// liberado B138 por camino real. MEDIDO esperado: la guarda
// solo-began (tras guard B143 y ANTES del bloque pan) retorna
// sin consumir: el pan sigue armado con origen C0 intacto, sin
// disparo pese a dy>umbral y sin accionar el botón. Al drenar,
// el began retenido se entrega exactamente una vez y REARMA el
// pan con origen C1 (captura began: resetea el pan anterior
// sin aplicar pan ni disparar, retorna antes de incrementar)
// SIN accionar el botón nunca en ese tramo (los began no
// corren el botón: solo corre para touchesEnded). El ended
// de cierre declarado a las mismas coords C1 (tap sin
// desplazamiento desde el origen rearmado) se entrega por
// producción y SÍ acciona el botón exactamente una vez,
// atribuida solo a ese tramo de cierre (declarado con
// exactitud: no es del retenido ni de la sonda). Fixture
// declarado: stub ARM bx lr @0x7000 para la acción del botón
// (termina su evento si Ejecutar lo alcanza en este fixture,
// como en B160/B175; el drenado del began pasa por la captura
// began que no inicia evento). Contraste en una frase: B156
// fijó esta guarda sin botón de por medio (sonda sin consumo,
// rearme al drenar); B175 fijó el ended en el origen sobre
// botón (desarme sin accionar en sonda, acción única al
// drenar); aquí el began sobre botón con pan ni siquiera
// alcanza el bloque pan en la sonda y el botón nunca se
// acciona en ningún tramo del retenido.
func TestIdleBeganBotonPanActivoB176(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7000, 0xE12FFF1E) // accion: del botón: bx lr (ARM)
	// Botón y geometría leídos POR OBSERVABLE del modelo:
	boton := m.HLE.Botones[0x5000]
	if boton == nil {
		t.Fatal("precondición: HLE.Botones[0x5000] no existe en el fixture B27")
	}
	if boton.X != 20 || boton.Y != 100 || boton.Ancho != 120 || boton.Alto != 44 || boton.Target == 0 || boton.Accion == "" {
		t.Fatalf("precondición botón=%+v, esperado (20,100,120,44) con target/accion", boton)
	}
	if !(80 >= boton.X && 80 <= boton.X+boton.Ancho && 120 >= boton.Y && 120 <= boton.Y+boton.Alto) {
		t.Fatal("precondición: C1=(80,120) fuera del frame del botón leído")
	}
	// (a) Began directo que arma el pan (origen C0=(80,40)).
	enviarPanB27(t, m, "began", 80, 40)
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (80,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C1 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 80, 120) // began@C1 encolado sin entregar (dy=80>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (80,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 80 || it.y != 120 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (80,120) sin bypass dentro del botón, != origen (80,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (80,120)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d, esperado 0/0 antes de la sonda (botón intacto)", arranquesBase, controlUI0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna ANTES
	// del bloque pan: el pan sigue armado intacto y el botón
	// no se acciona pese a dy>umbral con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
	}
	t.Logf("tras sonda began-boton-pan-activo: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began (dy=80>60 con adjunto), esperado false sin disparo")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta (la guarda retorna antes del bloque pan)", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 40 {
		t.Fatalf("la sonda tocó el pan: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0 (guarda solo-began anterior al bloque pan)", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0: el botón NO se accionó en la sonda", controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (guarda sin consumo)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 80 || m.colaToques[0].y != 120 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (80,120) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C1 por producción: se entrega exactamente
	// una vez y REARMA el pan con origen C1 (captura began:
	// resetea el pan anterior sin aplicar pan ni disparar,
	// retorna antes de incrementar e iniciar evento) SIN
	// accionar el botón (los began no corren el botón).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 || m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v) panScroll=0x%X, esperado true (80,120) scroll rearmado por su entrega",
			m.panActivo, m.panX0, m.panY0, m.panScroll)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura de pan retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	controlUIBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUIBegan++
		}
	}
	if controlUIBegan != 0 {
		t.Fatalf("Diag UIControl tras drenar el began=%d, esperado 0 (el began no acciona el botón)", controlUIBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C1 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real el botón
	// SÍ corre para touchesEnded: se acciona exactamente una
	// vez, atribuida solo a este tramo de cierre.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 80, 120)
	pasos2 := 0
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	t.Logf("cierre ended-boton-pan-activo: pasos=%d activo=%v panActivo=%v", pasos2, m.EventoActivo, m.panActivo)
	if m.EventoActivo {
		t.Fatalf("el evento de la acción del botón no terminó (pasos=%d)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C1)")
	}
	controlUITotal, arranquesTotal := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
	}
	if controlUITotal != 1 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began accionaron el botón)", controlUITotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (ningún tramo disparó el pull)", arranquesTotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el botón incrementa al iniciar la acción)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de botón retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (la acción stub no marca; la única acción es la del botón al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-boton-pan-activo: la guarda detiene la sonda con el pan intacto; el began rearma al drenar sin accionar y el ended de cierre acciona el botón una sola vez")
}

// TestIdleMovedBotonPanActivoB174 (precedencia del bloque pan
// con MOVED pendiente sobre botón y pan armado, tests-only
// salvo arreglo si la precedencia medida difiere): simétrico
// de B173 (ended) y complemento con botón de B148 (moved con
// pan sin botón). Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(80,40) entregado directo que ARMA
// el pan (origen leído de panX0/panY0); (b) evento ocupado
// abierto y touchesMoved@C1=(80,120) encolado SIN entregar
// (dy=80>60 desde C0; dentro del frame efectivo del botón
// leído de HLE.Botones[0x5000]); (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. MEDIDO
// esperado: la rama de consumo del bloque pan aplica pan con
// C1 (dispara el pullrefresh una vez con adjunto B115, cierra
// el pan como gesto consumido) SIN accionar el botón; su
// extracción por sel touchesEnded+coords NO encuentra
// candidato (el pendiente es moved: el ítem queda en cola,
// como en B148) y retorna true sin alcanzar la cadena. Al
// drenar, el moved se entrega exactamente una vez por la
// cadena genérica (el pan ya quedó cerrado por la sonda)
// SIN accionar el botón nunca (los moved no corren el botón:
// solo corre para touchesEnded). Fixture declarado: stub
// Thumb bx lr 0x4770@0x7100 para el IMP moved de VistaPrueba
// (termina el genérico del drenado si Ejecutar lo alcanza) y
// stub ARM bx lr @0x7000 para la acción del botón (no ejercido
// si la precedencia se cumple). Contraste en una frase: B148
// fijó este consumo del moved sin botón de por medio y B173
// fijó el ended-sobre-botón con pan; aquí el botón además
// está bajo las coords del moved y aun así nunca se acciona.
func TestIdleMovedBotonPanActivoB174(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb)
	m.Memoria.Escribir32(0x7000, 0xE12FFF1E) // accion: del botón: bx lr (ARM, no ejercido si precede el bloque pan)
	// Botón y geometría leídos POR OBSERVABLE del modelo:
	boton := m.HLE.Botones[0x5000]
	if boton == nil {
		t.Fatal("precondición: HLE.Botones[0x5000] no existe en el fixture B27")
	}
	if boton.X != 20 || boton.Y != 100 || boton.Ancho != 120 || boton.Alto != 44 || boton.Target == 0 || boton.Accion == "" {
		t.Fatalf("precondición botón=%+v, esperado (20,100,120,44) con target/accion", boton)
	}
	if !(80 >= boton.X && 80 <= boton.X+boton.Ancho && 120 >= boton.Y && 120 <= boton.Y+boton.Alto) {
		t.Fatal("precondición: C1=(80,120) fuera del frame del botón leído")
	}
	// (a) Began directo que arma el pan (origen C0=(80,40)).
	enviarPanB27(t, m, "began", 80, 40)
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (80,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, moved@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 80, 120) // moved@C1 encolado sin entregar (dy=80>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (80,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 80 || it.y != 120 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (80,120) sin bypass dentro del botón, != origen (80,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (80,120)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d, esperado 0/0 antes de la sonda", arranquesBase, controlUI0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; sin candidato touchesEnded no extrae y el
	// botón ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
	}
	t.Logf("tras sonda moved-boton-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan con el moved (dy=80>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir con desplazamiento (como en B148)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY > offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v > previo %v: aplicar pan descendente desde el tope no sube el offset (clamp en 0 declarado)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0: el botón NO se accionó (la cadena ni se alcanzó por precedencia del bloque pan)", controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del botón), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 80 || m.colaToques[0].y != 120 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto (la extracción por touchesEnded no encuentra candidato en un moved)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("tocoPendiente tras sonda: pend=%v sel=%q coords=(%v,%v), esperado moved (80,120) recalculado al resto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: con el
	// pan ya cerrado por la sonda, el moved se entrega una
	// vez por la cadena genérica (endpoint con handler, stub
	// declarado que termina su evento si Ejecutar lo alcanza)
	// SIN accionar el botón (los moved no corren el botón).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado moved-boton-pan-activo: pasos=%d activo=%v cola=%d", pasos, m.EventoActivo, len(m.colaToques))
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (moved genérico contado una vez, endpoint con handler)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado del moved)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	controlUITotal, arranquesTotal := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario (el botón nunca se accionó: ni sonda ni drenado)", controlUITotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el botón nunca se accionó)", m.Mensajes)
	}
	t.Logf("idle-moved-boton-pan-activo: el bloque pan precede a la cadena, consume sin extraer el moved y dispara una vez; el botón nunca se acciona")
}

// TestIdleEndedBotonOrigenPanActivoB175 (ended pendiente EN
// EL ORIGEN del pan armado cayendo además sobre un botón,
// tests-only salvo arreglo si algún observable difiere):
// combinación de B159 pin (a) (sub-rama de tap desarma sin
// disparo y retorno sin sintetizar, sin botón de por medio)
// con B173 (ended sobre botón con pan y coords!=origen:
// extraído sin accionar nunca). Aquí coords==origen ⇒ la
// rama de consumo NO corre, la sub-rama de tap desarma sin
// disparo y el retorno de B159 (pendiente ended) sale true
// SIN sintetizar el fallback ni caer a la cadena: el botón
// NO se acciona en la sonda. Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(80,120) entregado directo
// sobre el scroll que ARMA el pan (la captura began de scroll
// precede en enviarToqueSelector; origen leído de
// panX0/panY0) y cae ADEMÁS dentro del frame efectivo del
// botón leído POR OBSERVABLE (HLE.Botones[0x5000]:
// (20,100,120,44), offset de scroll 0 en el armado);
// adjunto de refresh del escenario B115 (con coords==origen
// el tap no debe disparar el pull en ningún caso:
// refrescando false sostenido es observable); (b) evento
// ocupado abierto y touchesEnded@C0 encolado SIN entregar
// (coords IGUALES al origen exacto); (c) cierre sin preservar
// ⇒ terminada con latch liberado B138 por camino real.
// Drenado: el ended retenido se entrega exactamente una vez
// por la vía de envío real (despachador de botón para
// touchesEnded en enviarToqueSelector) y el botón se acciona
// exactamente una vez EN TOTAL, atribuida solo al drenado.
// Fixture declarado: stub ARM bx lr @0x7000 para la acción
// del botón (termina su evento si Ejecutar lo alcanza en este
// fixture, como en B160; si no, la vía de cierre se rotula
// exacta en el cuerpo/log). Contraste en una frase: B159a
// fijó este desarme sin botón de por medio (drenado genérico
// sin acción); B173 fijó el ended sobre botón con
// coords!=origen extraído sin accionar nunca; aquí el mismo
// ended retenido SÍ acciona el botón una vez al drenar por la
// vía de envío.
func TestIdleEndedBotonOrigenPanActivoB175(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7000, 0xE12FFF1E) // accion: del botón: bx lr (ARM)
	// Botón leído POR OBSERVABLE del modelo:
	boton := m.HLE.Botones[0x5000]
	if boton == nil {
		t.Fatal("precondición: HLE.Botones[0x5000] no existe en el fixture B27")
	}
	if boton.X != 20 || boton.Y != 100 || boton.Ancho != 120 || boton.Alto != 44 || boton.Target == 0 || boton.Accion == "" {
		t.Fatalf("precondición botón=%+v, esperado (20,100,120,44) con target/accion", boton)
	}
	// C0=(80,120) dentro del frame efectivo (offset de scroll 0).
	if !(80 >= boton.X && 80 <= boton.X+boton.Ancho && 120 >= boton.Y && 120 <= boton.Y+boton.Alto) {
		t.Fatal("precondición: C0=(80,120) fuera del frame del botón leído")
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 80, 120)
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 {
		t.Fatalf("precondición: el began en C0 sobre el botón no armó el pan como en B173 (panActivo=%v origen=(%v,%v)), esperado true (80,120)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, ended@C0 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 80, 120) // ended@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (80,120) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (80,120)==C0",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d, esperado 0/0 antes de la sonda (botón intacto)", arranquesBase, controlUI0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: sub-rama de tap desarma sin disparo y
	// el retorno de B159 sale sin sintetizar: el botón NO se
	// acciona en la sonda y el ended queda intacto en cola.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
	}
	t.Logf("tras sonda ended-origen-boton: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh con coords==origen, esperado false sostenido (tap sin desplazamiento no dispara)")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta en la sonda", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado desarmado por la sub-rama de tap (ended pendiente en el origen)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin desplazamiento no aplica pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0: el botón NO se accionó en la sonda (retorno B159 sin sintetizar ni caer a la cadena)", controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del botón o fallback), esperado ninguno activo tras la sonda")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != 80 || m.colaToques[0].y != 120 {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C0 intacto (la sub-rama de tap no extrae: la extracción vive solo en la rama de consumo)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (80,120) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el
	// ended retenido se entrega exactamente una vez por la vía
	// de envío real (despachador de botón para touchesEnded:
	// acción una vez) y el botón se acciona exactamente una vez
	// EN TOTAL, atribuida solo al drenado.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado ended-origen-boton: pasos=%d activo=%v cola=%d", pasos, m.EventoActivo, len(m.colaToques))
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	controlUITotal, arranquesTotal := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
	}
	if controlUITotal != 1 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 1 en todo el escenario (solo el drenado acciona el botón; la sonda no accionó nada)", controlUITotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 (el tap en el origen nunca dispara el pull)", arranquesTotal)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 1 (el botón incrementa al iniciar la acción)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el drenado)", delta)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado 0 (la vía de botón retorna antes de incrementar)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (el tap en el origen nunca dispara el pull)")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (la acción stub no marca; la única acción es la del botón al drenar)", m.Mensajes)
	}
	t.Logf("idle-ended-origen-boton: la sub-rama desarma sin accionar ni sintetizar; el drenado acciona el botón exactamente una vez en total")
}

// TestIdleMovedBotonOrigenPanActivoB177 (moved pendiente EN
// EL ORIGEN sobre un botón con pan armado, tests-only salvo
// arreglo si el camino medido difiere): complemento con
// botón de B158 (moved en origen sin botón: la sub-rama de tap
// NO desarma con moved pendiente por la condición de B158 y
// frena la guarda no-ended, con el pan armado intacto) y
// simétrico en origen de B174 (moved sobre botón con
// coords!=origen: la rama de consumo lo consumía). Secuencia
// real sin manipular latch/panActivo: (a) began@C0=(80,120)
// entregado directo sobre el scroll que ARMA el pan con origen
// C0 y cae ADEMÁS dentro del frame efectivo del botón leído
// POR OBSERVABLE (HLE.Botones[0x5000]: (20,100,120,44); C0
// dentro re-derivado de esos campos; panScroll/origen leídos
// del modelo tras el armado); adjunto de refresh del escenario
// B115 (con coords==origen el moved no debe disparar el pull
// en ningún tramo: arranques==0 con adjunto es observable);
// (b) evento ocupado abierto y touchesMoved@C0 encolado SIN
// entregar por EnviarToque moved con bucle ocupado, con coords
// IGUALES al origen exacto (x/y del ítem == panX0/panY0
// asertadas en pre-sonda; espejo sel==touchesMoved verificado);
// (c) cierre sin preservar ⇒ terminada con latch liberado B138
// por camino real. MEDIDO esperado: la rama de consumo NO
// corre (coords==origen), la sub-rama de tap NO desarma con
// moved pendiente (su condición en esta rama: solo desarma sin
// pendiente o con pendiente touchesEnded) y la guarda no-ended
// retorna false antes de la cadena (el botón ni se alcanza):
// el pan SIGUE ARMADO intacto. Al drenar, el moved se entrega
// exactamente una vez por el bloque moved legítimo con el pan
// aún armado (aplica desplazamiento 0, no desarma, retorna
// antes de incrementar e iniciar evento: Δ0/0) SIN accionar el
// botón nunca en ese tramo (los moved no corren el botón en la
// entrega real). El ended de cierre declarado a las mismas
// coords C0 (tap sin desplazamiento desde el origen aún
// armado) se entrega por producción y SÍ acciona el botón
// exactamente una vez, atribuida solo a ese tramo de cierre
// (declarado con exactitud). Fixture declarado: stub Thumb bx
// lr 0x4770@0x7100 para el IMP moved de VistaPrueba (no
// ejercido: el drenado va por el bloque moved, que retorna
// antes del IMP, como en B158/B174) y stub ARM bx lr @0x7000
// para la acción del botón (ejercido solo en el cierre).
// Contraste en una frase: B158 fijó este no-desarme sin botón
// de por medio; B174 fijó el moved sobre botón con
// coords!=origen consumido por la rama de consumo; aquí el
// moved en el origen ni consume ni desarma en la sonda, y el
// botón bajo las coords nunca se acciona en ningún tramo del
// retenido.
func TestIdleMovedBotonOrigenPanActivoB177(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb, no ejercido: drena por bloque moved)
	m.Memoria.Escribir32(0x7000, 0xE12FFF1E) // accion: del botón: bx lr (ARM, solo en el cierre)
	// Botón leído POR OBSERVABLE del modelo:
	boton := m.HLE.Botones[0x5000]
	if boton == nil {
		t.Fatal("precondición: HLE.Botones[0x5000] no existe en el fixture B27")
	}
	if boton.X != 20 || boton.Y != 100 || boton.Ancho != 120 || boton.Alto != 44 || boton.Target == 0 || boton.Accion == "" {
		t.Fatalf("precondición botón=%+v, esperado (20,100,120,44) con target/accion", boton)
	}
	if !(80 >= boton.X && 80 <= boton.X+boton.Ancho && 120 >= boton.Y && 120 <= boton.Y+boton.Alto) {
		t.Fatal("precondición: C0=(80,120) fuera del frame del botón leído")
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 80, 120)
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 {
		t.Fatalf("precondición: el began en C0 sobre el botón no armó el pan como en B175 (panActivo=%v origen=(%v,%v)), esperado true (80,120)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, moved@C0 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 80, 120) // moved@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (80,120) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (80,120)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d, esperado 0/0 antes de la sonda (botón intacto)", arranquesBase, controlUI0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: coords==origen salta la rama de
	// consumo; la sub-rama de tap NO desarma con moved
	// pendiente; la guarda no-ended retorna antes de la cadena.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
	}
	t.Logf("tras sonda moved-origen-boton: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh con moved en el origen, esperado false (sin desplazamiento no hay disparo)")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 {
		t.Fatalf("la sonda desarmó o movió el pan: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0 (la sub-rama de tap no desarma con moved pendiente)", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin desplazamiento no aplica pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0: el botón NO se accionó en la sonda (la guarda no-ended detiene antes de la cadena)", controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (sin consumo en ningún bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 80 || m.colaToques[0].y != 120 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (80,120) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del moved@C0 por producción vía Ejecutar en
	// terminada: con el pan aún armado va por el bloque moved
	// legítimo (aplica desplazamiento 0, no desarma, retorna
	// antes de incrementar e iniciar evento: Δ0/0) SIN
	// accionar el botón.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado moved-origen-boton: pasos=%d activo=%v cola=%d panActivo=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del moved incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 {
		t.Fatalf("tras drenar el moved: panActivo=%v origen=(%v,%v), esperado sigue armado intacto (el bloque moved aplica despl0 y no desarma)", m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado moved: delta ToquesEntregados=%d, esperado 0 (bloque moved retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado moved: delta EventosBucle=%d, esperado 0", delta)
	}
	controlUIMoved := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUIMoved++
		}
	}
	if controlUIMoved != 0 {
		t.Fatalf("Diag UIControl tras drenar el moved=%d, esperado 0 (el moved no acciona el botón)", controlUIMoved)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0 (tap sin desplazamiento
	// desde el origen aún armado). En la entrega real el botón
	// SÍ corre para touchesEnded: se acciona exactamente una
	// vez, atribuida solo a este tramo de cierre.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 80, 120)
	pasos2 := 0
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	t.Logf("cierre ended-moved-origen-boton: pasos=%d activo=%v panActivo=%v", pasos2, m.EventoActivo, m.panActivo)
	if m.EventoActivo {
		t.Fatalf("el evento de la acción del botón no terminó (pasos=%d)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C0)")
	}
	controlUITotal, arranquesTotal := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
	}
	if controlUITotal != 1 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del moved accionaron el botón)", controlUITotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado moved 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el botón incrementa al iniciar la acción)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de botón retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (la acción stub no marca; la única acción es la del botón al cierre)", m.Mensajes)
	}
	t.Logf("idle-moved-origen-boton: ni consume ni desarma en la sonda; el moved aplica despl0 al drenar sin accionar y el ended de cierre acciona el botón una sola vez")
}

// TestIdleBeganBotonOrigenPanActivoB178 (guarda solo-began
// con began pendiente EN EL ORIGEN sobre un botón y pan
// armado, tests-only salvo arreglo si la guarda medida
// difiere): complemento en origen de B176 (began sobre botón
// con coords!=origen: la guarda frenaba antes del bloque pan
// y el drenado rearme con origen en C1) y simétrico con botón
// de B157 (began en origen sin botón: la guarda frenaba y el
// drenado rearme con el mismo origen). Secuencia real sin
// manipular latch/panActivo: (a) began@C0=(80,120) entregado
// directo sobre el scroll que ARMA el pan con origen C0 y cae
// ADEMÁS dentro del frame efectivo del botón leído POR
// OBSERVABLE (HLE.Botones[0x5000]: (20,100,120,44); C0 dentro
// re-derivado de esos campos; panScroll/origen leídos del
// modelo tras el armado); adjunto de refresh del escenario
// B115/B156 (con coords==origen la guarda no debe disparar el
// pull en ningún tramo: arranques==0 con adjunto es
// observable); (b) evento ocupado abierto y segundo
// touchesBegan@C0 encolado SIN entregar por
// EnviarToqueInicio con bucle ocupado, con coords IGUALES al
// origen exacto (x/y del ítem == panX0/panY0 asertadas en
// pre-sonda; espejo sel==touchesBegan verificado); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por
// camino real. MEDIDO esperado: la guarda solo-began retorna
// ANTES del bloque pan sin consumir (el pan sigue armado con
// origen C0 intacto, botón no accionado); al drenar, el began
// retenido se entrega exactamente una vez REARMANDO el pan con
// el MISMO origen C0 (captura began: resetea el pan anterior
// sin aplicar pan ni disparar, retorna antes de incrementar e
// iniciar evento) SIN accionar el botón nunca en ese tramo
// (los began no corren el botón en la entrega real). El ended
// de cierre declarado a las mismas coords C0 (tap sin
// desplazamiento desde el origen rearmado) se entrega por
// producción y SÍ acciona el botón exactamente una vez,
// atribuida solo a ese tramo de cierre (declarado con
// exactitud: no es del retenido ni de la sonda). Fixture
// declarado: stub ARM bx lr @0x7000 para la acción del botón
// (termina su evento si Ejecutar lo alcanza en este fixture,
// como en B160/B175/B176; el drenado del began pasa por la
// captura began que no inicia evento). Contraste en una
// frase: B157 fijó esta guarda sin botón de por medio (sonda
// sin consumo, rearme con el mismo origen al drenar); B176
// fijó el began sobre botón con coords!=origen (guarda
// anterior al bloque pan, rearme en C1 al drenar); aquí el
// began en el origen sobre botón ni siquiera alcanza el
// bloque pan en la sonda y el botón nunca se acciona en
// ningún tramo del retenido.
func TestIdleBeganBotonOrigenPanActivoB178(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7000, 0xE12FFF1E) // accion: del botón: bx lr (ARM, solo en el cierre)
	// Botón leído POR OBSERVABLE del modelo:
	boton := m.HLE.Botones[0x5000]
	if boton == nil {
		t.Fatal("precondición: HLE.Botones[0x5000] no existe en el fixture B27")
	}
	if boton.X != 20 || boton.Y != 100 || boton.Ancho != 120 || boton.Alto != 44 || boton.Target == 0 || boton.Accion == "" {
		t.Fatalf("precondición botón=%+v, esperado (20,100,120,44) con target/accion", boton)
	}
	if !(80 >= boton.X && 80 <= boton.X+boton.Ancho && 120 >= boton.Y && 120 <= boton.Y+boton.Alto) {
		t.Fatal("precondición: C0=(80,120) fuera del frame del botón leído")
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 80, 120)
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 {
		t.Fatalf("precondición: el began en C0 sobre el botón no armó el pan como en B175 (panActivo=%v origen=(%v,%v)), esperado true (80,120)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C0 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 80, 120) // began@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (80,120) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (80,120)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0 := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d, esperado 0/0 antes de la sonda (botón intacto)", arranquesBase, controlUI0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began (tras B143 y
	// antes del bloque pan) retorna sin consumir: el pan
	// sigue armado intacto y el botón no se acciona pese a dy=0
	// con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
	}
	t.Logf("tras sonda began-origen-boton: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began, esperado false (coords==origen: ningún tramo dispara)")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 {
		t.Fatalf("la sonda tocó el pan: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0 (guarda solo-began anterior al bloque pan)", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0: el botón NO se accionó en la sonda", controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (guarda sin consumo)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 80 || m.colaToques[0].y != 120 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 80 || m.colaToqueY != 120 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (80,120) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C0 por producción vía Ejecutar en
	// terminada: se entrega exactamente una vez y REARMA el pan
	// con el MISMO origen C0 (captura began: resetea el pan
	// anterior sin aplicar pan ni disparar, retorna antes de
	// incrementar e iniciar evento: Δ0/0) SIN accionar el botón.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-origen-boton: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v)", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 80 || m.panY0 != 120 || m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v) panScroll=0x%X, esperado true (80,120)==C0 scroll rearmado por su entrega",
			m.panActivo, m.panX0, m.panY0, m.panScroll)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura de pan retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	controlUIBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUIBegan++
		}
	}
	if controlUIBegan != 0 {
		t.Fatalf("Diag UIControl tras drenar el began=%d, esperado 0 (el began no acciona el botón)", controlUIBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real el botón
	// SÍ corre para touchesEnded: se acciona exactamente una
	// vez, atribuida solo a este tramo de cierre.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 80, 120)
	pasos2 := 0
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	t.Logf("cierre ended-began-origen-boton: pasos=%d activo=%v panActivo=%v", pasos2, m.EventoActivo, m.panActivo)
	if m.EventoActivo {
		t.Fatalf("el evento de la acción del botón no terminó (pasos=%d)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C0)")
	}
	controlUITotal, arranquesTotal := 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
	}
	if controlUITotal != 1 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began accionaron el botón)", controlUITotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el botón incrementa al iniciar la acción)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de botón retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (la acción stub no marca; la única acción es la del botón al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-origen-boton: la guarda detiene la sonda con el pan intacto; el began rearma C0 al drenar sin accionar y el ended de cierre acciona el botón una sola vez")
}

// TestIdleEndedTabPanActivoB179 (precedencia del bloque pan
// sobre la cadena idle con ended sobre TAB BAR y pan armado,
// tests-only salvo arreglo si la precedencia medida difiere):
// segundo control consumidor de B173 (botón). Secuencia real
// sin manipular latch/panActivo: (a) began@C0=(160,40)
// entregado directo que ARMA el pan (origen leído de
// panX0/panY0, panScroll leído); adjunto de refresh del
// escenario B115 (el disparo del pull en la sonda es la
// evidencia fuerte del consumo por bloque pan); (b) evento
// ocupado abierto y touchesEnded@C1=(160,172) encolado SIN
// entregar (dy=132>60 desde C0; dentro del hueco efectivo del
// segundo item de la tab bar añadida al fixture, verificado
// POR OBSERVABLE: frame/items leídos del modelo y C1 dentro
// re-derivado con anchoHueco/índice de esta rama); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la rama de consumo del bloque pan
// (anterior a guarda/cadena/fallback) aplica pan con C1
// (dispara el pull una vez), cierra el pan como ended
// consumido, EXTRAE el ended por sel+coords (B138) y retorna
// true sin iniciar evento — la cadena idle (tab/…) ni se
// alcanza y el tab NUNCA se selecciona en todo el escenario.
// Fixture declarado: tab bar añadida al fixture B115 por
// escritura directa del modelo (vista UITabBar (0,150,320,44)
// con 3 items; delegate tabBar:didSelectItem: IMP 0x7200 con
// stub ARM bx lr no ejercido si la precedencia se cumple). El
// botón del fixture B27 queda en el escenario (fuera de C1 por
// x=160>140) y tampoco se acciona. Contraste en una frase:
// B161 fijó este mismo ended-sobre-tab SIN pan consumido por
// la cadena (selección una vez vía despacharTabBarUIKit +
// extracción tras consumo); B173 fijó la precedencia para el
// botón; aquí el único cambio de estado es panActivo=true con
// coords!=origen y el consumidor pasa a ser el bloque pan,
// anterior en la ruta a guarda solo-began/cadena/fallback, sin
// seleccionar nunca el tab.
func TestIdleEndedTabPanActivoB179(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tabBar:didSelectItem:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Tab bar añadida al fixture (escritura directa del modelo,
	// declarada): barra (0,150,320,44) con 3 items, delegado con IMP.
	const tabObj = 0x4200
	itemsTab := []uint32{0x6100, 0x6110, 0x6120}
	titulosTab := []string{"Uno", "Dos", "Tres"}
	m.HLE.Instancias[tabObj] = "UITabBar"
	m.HLE.Vistas[tabObj] = &VistaUI{Objeto: tabObj, Clase: "UITabBar", Rect: [4]float32{0, 150, 320, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TabItems: itemsTab, TabSeleccionado: itemsTab[0], TabDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tabObj)
	m.HLE.Instancias[0x6004] = "DelegadoTab"
	m.HLE.Metodos["DelegadoTab"] = map[string]uint32{"tabBar:didSelectItem:": 0x7200}
	for i, it := range itemsTab {
		m.HLE.Instancias[it] = "UITabBarItem"
		m.HLE.ItemsTab[it] = &ItemTab{Titulo: titulosTab[i], Tag: int32(i), Seleccionado: i == 0}
	}
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vistaTab := m.HLE.Vistas[tabObj]
	if vistaTab == nil || vistaTab.Clase != "UITabBar" || len(vistaTab.TabItems) != 3 {
		t.Fatalf("precondición barra tab=%+v, esperada UITabBar con 3 items", vistaTab)
	}
	if vistaTab.Rect != [4]float32{0, 150, 320, 44} {
		t.Fatalf("precondición frame tab=%v, esperado (0,150,320,44)", vistaTab.Rect)
	}
	anchoHueco := vistaTab.Rect[2] / float32(len(vistaTab.TabItems))
	indiceC1 := int((160 - vistaTab.Rect[0]) / anchoHueco)
	if indiceC1 != 1 || !(172 >= vistaTab.Rect[1] && 172 <= vistaTab.Rect[1]+vistaTab.Rect[3]) {
		t.Fatalf("precondición: C1=(160,172) índice leído=%d, esperado 1 dentro de la barra en Y", indiceC1)
	}
	if vistaTab.TabSeleccionado != itemsTab[0] {
		t.Fatalf("precondición: TabSeleccionado=0x%X, esperado primero 0x%X capturado sin manipular", vistaTab.TabSeleccionado, itemsTab[0])
	}
	selPreviaTab := vistaTab.TabSeleccionado
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, ended@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 172) // ended@C1 encolado sin entregar (dy=132>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=0x%X",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPreviaTab)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 172 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (160,172) sin bypass en el hueco del item destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (160,172)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("precondición: TabSeleccionado=0x%X antes de la sonda, esperado previo 0x%X intacto", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tabDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tabDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d tabDiag=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tabDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el tab ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tabDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagSonda++
		}
	}
	t.Logf("tras sonda tab-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d tabDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=0x%X",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tabDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vistaTab.TabSeleccionado)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=132>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como ended")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY > offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v > previo %v: aplicar pan descendente desde el tope no sube el offset (clamp en 0 declarado)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("la sonda seleccionó el tab pese a la precedencia del bloque pan (sel=0x%X, previa=0x%X): la cadena ni se alcanza", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if tabDiagSonda != 0 {
		t.Fatalf("Diag UITabBar tras sonda=%d, esperado 0 (sin selección en la sonda)", tabDiagSonda)
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0 (sin acción de botón en la sonda)", controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: la rama de consumo extrae el ended por sel+coords (B138)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Cierre por producción vía Ejecutar en terminada: no queda
	// nada en cola ni evento iniciado por la sonda, así que el
	// bucle sale en 0 pasos sin afirmar drenado alguno sobre un
	// evento inexistente; el tab nunca se selecciona.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre tab-pan-activo: pasos=%d activo=%v cola=%d sel=0x%X", pasos, m.EventoActivo, len(m.colaToques), vistaTab.TabSeleccionado)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("TabSeleccionado tras cierre=0x%X, esperado previo 0x%X sostenido (sin selección en todo el escenario)", vistaTab.TabSeleccionado, selPreviaTab)
	}
	tabDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tabDiagTotal != 0 {
		t.Fatalf("Diag UITabBar TOTAL=%d, esperado exactamente 0 en todo el escenario (el tab nunca se seleccionó)", tabDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-tab-pan-activo: el bloque pan precede a la cadena, consume+extrae y dispara una vez; el tab nunca se selecciona")
}

// TestIdleMovedTabPanActivoB180 (precedencia del bloque pan
// con MOVED pendiente sobre TAB BAR y pan armado, tests-only
// salvo arreglo si la precedencia medida difiere): simétrico
// con tab de B174 (moved sobre botón con pan: el bloque pan
// consumía las coords sin accionar el botón y la extracción
// por touchesEnded no encontraba candidato porque el
// pendiente es moved) y complemento de B179 (ended sobre tab
// con pan: consumido+extraído por el bloque pan sin
// seleccionar nunca). Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(160,40) entregado directo que ARMA
// el pan (origen leído de panX0/panY0, panScroll leído);
// adjunto de refresh del escenario B115/B179 (el disparo del
// pull en la sonda es la evidencia fuerte del consumo por
// bloque pan); (b) evento ocupado abierto y
// touchesMoved@C1=(160,172) encolado SIN entregar por
// EnviarToque moved con bucle ocupado, DENTRO del hueco
// efectivo del segundo item de la tab bar añadida al fixture
// verificado POR OBSERVABLE (frame/items leídos del modelo e
// índice de C1 re-derivado con anchoHueco de esta rama == 1;
// selección previa capturada sin manipularla) y con coords !=
// origen (dy=132>60 desde C0, declarado); (c) cierre sin
// preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la rama de consumo del bloque pan
// (anterior a guarda/cadena/fallback) aplica pan con C1
// (dispara el pullrefresh una vez), cierra el pan como gesto
// consumido también para moved y su extracción por
// touchesEnded+C1 no encuentra candidato porque el pendiente
// es moved: el ítem queda intacto en cola. Al drenar, el moved
// se entrega exactamente una vez por la cadena genérica (el pan
// ya quedó cerrado por la sonda) SIN seleccionar el tab nunca
// (los moved no seleccionan tabs en la entrega real: el
// despachador de tab solo corre para touchesEnded).
// Fixture declarado: tab bar añadida al fixture B115 por
// escritura directa del modelo (vista UITabBar (0,150,320,44)
// con 3 items; delegate tabBar:didSelectItem: registrado con
// stub ARM bx lr @0x7200 no ejercido si la precedencia se
// cumple) + stub Thumb bx lr 0x4770@0x7100 para el IMP moved
// de VistaPrueba (termina el genérico del drenado si Ejecutar
// lo alcanza en este fixture, como en B174). Contraste en una
// frase: B179 fijó este mismo ended-sobre-tab con pan
// consumido+extraído por el bloque pan sin seleccionar nunca;
// B174 fijó el moved sobre botón con pan (consumo sin
// extracción, drenado genérico sin accionar); aquí el moved
// sobre tab ni se selecciona en la sonda ni al drenar, y el tab
// nunca cambia en ningún tramo del retenido.
func TestIdleMovedTabPanActivoB180(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tabBar:didSelectItem:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Tab bar añadida al fixture (escritura directa del modelo,
	// declarada): barra (0,150,320,44) con 3 items, delegado con IMP.
	const tabObj = 0x4200
	itemsTab := []uint32{0x6100, 0x6110, 0x6120}
	titulosTab := []string{"Uno", "Dos", "Tres"}
	m.HLE.Instancias[tabObj] = "UITabBar"
	m.HLE.Vistas[tabObj] = &VistaUI{Objeto: tabObj, Clase: "UITabBar", Rect: [4]float32{0, 150, 320, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TabItems: itemsTab, TabSeleccionado: itemsTab[0], TabDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tabObj)
	m.HLE.Instancias[0x6004] = "DelegadoTab"
	m.HLE.Metodos["DelegadoTab"] = map[string]uint32{"tabBar:didSelectItem:": 0x7200}
	for i, it := range itemsTab {
		m.HLE.Instancias[it] = "UITabBarItem"
		m.HLE.ItemsTab[it] = &ItemTab{Titulo: titulosTab[i], Tag: int32(i), Seleccionado: i == 0}
	}
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vistaTab := m.HLE.Vistas[tabObj]
	if vistaTab == nil || vistaTab.Clase != "UITabBar" || len(vistaTab.TabItems) != 3 {
		t.Fatalf("precondición barra tab=%+v, esperada UITabBar con 3 items", vistaTab)
	}
	if vistaTab.Rect != [4]float32{0, 150, 320, 44} {
		t.Fatalf("precondición frame tab=%v, esperado (0,150,320,44)", vistaTab.Rect)
	}
	anchoHueco := vistaTab.Rect[2] / float32(len(vistaTab.TabItems))
	indiceC1 := int((160 - vistaTab.Rect[0]) / anchoHueco)
	if indiceC1 != 1 || !(172 >= vistaTab.Rect[1] && 172 <= vistaTab.Rect[1]+vistaTab.Rect[3]) {
		t.Fatalf("precondición: C1=(160,172) índice leído=%d, esperado 1 dentro de la barra en Y", indiceC1)
	}
	if vistaTab.TabSeleccionado != itemsTab[0] {
		t.Fatalf("precondición: TabSeleccionado=0x%X, esperado primero 0x%X capturado sin manipular", vistaTab.TabSeleccionado, itemsTab[0])
	}
	selPreviaTab := vistaTab.TabSeleccionado
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, moved@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 172) // moved@C1 encolado sin entregar (dy=132>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=0x%X",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPreviaTab)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 172 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,172) sin bypass en el hueco del item destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,172)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("precondición: TabSeleccionado=0x%X antes de la sonda, esperado previo 0x%X intacto", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tabDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tabDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d tabDiag=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tabDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; sin candidato touchesEnded no extrae y el
	// tab ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tabDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagSonda++
		}
	}
	t.Logf("tras sonda moved-tab-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d tabDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=0x%X",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tabDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vistaTab.TabSeleccionado)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan con el moved (dy=132>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir también para moved (como en B148)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY > offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v > previo %v: aplicar pan descendente desde el tope no sube el offset (clamp en 0 declarado)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("la sonda seleccionó el tab pese a la precedencia del bloque pan (sel=0x%X, previa=0x%X): la cadena ni se alcanza", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if tabDiagSonda != 0 {
		t.Fatalf("Diag UITabBar tras sonda=%d, esperado 0 (sin selección en la sonda)", tabDiagSonda)
	}
	if controlUISonda != 0 {
		t.Fatalf("Diag UIControl tras sonda=%d, esperado 0 (sin acción de botón en la sonda)", controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto (la extracción por touchesEnded no encuentra candidato en un moved)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,172) recalculado al resto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: con el
	// pan ya cerrado por la sonda, el moved se entrega una vez
	// por la cadena genérica (endpoint con handler, stub
	// declarado que termina su evento si Ejecutar lo alcanza)
	// SIN seleccionar el tab nunca.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado moved-tab-pan-activo: pasos=%d activo=%v cola=%d sel=0x%X", pasos, m.EventoActivo, len(m.colaToques), vistaTab.TabSeleccionado)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("TabSeleccionado tras drenado=0x%X, esperado previo 0x%X sostenido (sin selección en todo el escenario)", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("delta ToquesEntregados en drenado=%d, esperado exactamente 1 (moved genérico contado una vez, endpoint con handler)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado del moved)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	tabDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tabDiagTotal != 0 {
		t.Fatalf("Diag UITabBar TOTAL=%d, esperado exactamente 0 en todo el escenario (el tab nunca se seleccionó)", tabDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-moved-tab-pan-activo: el bloque pan precede a la cadena, consume sin extraer el moved y dispara una vez; el tab nunca se selecciona")
}

// TestIdleBeganTabPanActivoB181 (guarda solo-began con began
// pendiente SOBRE TAB BAR y pan armado, tests-only salvo
// arreglo si la guarda medida difiere): complemento con tab
// de B176 (began sobre botón con pan: la guarda frenaba antes
// del bloque pan y el drenado rearme en C1 sin accionar nunca
// el retenido) y simétrico con began de B179/B180
// (ended/moved sobre tab con pan: el bloque pan consumía sin
// seleccionar nunca). Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(160,40) entregado directo sobre el
// scroll que ARMA el pan (origen leído de panX0/panY0,
// panScroll leído); adjunto de refresh del escenario
// B115/B176 (la sonda NO debe disparar el pull pese a
// dy>umbral y eso es observable); (b) evento ocupado abierto
// y segundo touchesBegan@C1=(160,172) encolado SIN entregar
// por EnviarToqueInicio con bucle ocupado, DENTRO del hueco
// efectivo del segundo item de la tab bar añadida al fixture
// verificado POR OBSERVABLE (geometría/items leídos del
// modelo: frame (0,150,320,44), índice de C1 re-derivado con
// anchoHueco/índice por x de esta rama == 1; selección previa
// capturada sin manipularla) y con coords != origen
// (dy=132>60 desde C0, declarado); (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. MEDIDO
// esperado: la guarda solo-began (verificada por lectura tras
// B143 y ANTES del bloque pan en esta rama) retorna sin
// consumir: el pan sigue armado con origen C0 intacto, sin
// disparo pese a dy>umbral con adjunto y sin seleccionar el
// tab. Al drenar, el began retenido se entrega exactamente una
// vez REARMANDO el pan con origen C1 (captura began: resetea el
// pan anterior sin aplicar pan ni disparar, retorna antes de
// incrementar e iniciar evento) SIN seleccionar el tab nunca
// en ese tramo (los began no seleccionan tabs en la entrega
// real: el despachador de tab solo corre para touchesEnded).
// El ended de cierre declarado a las mismas coords C1 (tap sin
// desplazamiento desde el origen rearmado) se entrega por
// producción y SÍ selecciona el tab exactamente una vez,
// atribuida solo a ese tramo de cierre (declarado con
// exactitud: no es del retenido ni de la sonda). Fixture
// declarado: tab bar añadida al fixture B115 por escritura
// directa del modelo (vista UITabBar (0,150,320,44) con 3 items;
// delegate tabBar:didSelectItem: registrado con stub ARM bx lr
// @0x7200 no ejercido en sonda ni en el drenado del began: la
// captura began no inicia evento en ese tramo). Contraste en
// una frase: B176 fijó esta guarda con botón (coords!=origen:
// frena antes del bloque pan, rearme en C1 al drenar sin
// accionar nunca el retenido); B180 fijó el moved sobre tab con
// pan (bloque pan consume sin extraer, tab nunca seleccionada);
// aquí el began sobre tab ni siquiera alcanza el bloque pan en
// la sonda y el tab nunca se selecciona en ningún tramo del
// retenido, solo en el ended de cierre declarado.
func TestIdleBeganTabPanActivoB181(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tabBar:didSelectItem:: bx lr (ARM, solo en el cierre)
	// Tab bar añadida al fixture (escritura directa del modelo,
	// declarada): barra (0,150,320,44) con 3 items, delegado con IMP.
	const tabObj = 0x4200
	itemsTab := []uint32{0x6100, 0x6110, 0x6120}
	titulosTab := []string{"Uno", "Dos", "Tres"}
	m.HLE.Instancias[tabObj] = "UITabBar"
	m.HLE.Vistas[tabObj] = &VistaUI{Objeto: tabObj, Clase: "UITabBar", Rect: [4]float32{0, 150, 320, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TabItems: itemsTab, TabSeleccionado: itemsTab[0], TabDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tabObj)
	m.HLE.Instancias[0x6004] = "DelegadoTab"
	m.HLE.Metodos["DelegadoTab"] = map[string]uint32{"tabBar:didSelectItem:": 0x7200}
	for i, it := range itemsTab {
		m.HLE.Instancias[it] = "UITabBarItem"
		m.HLE.ItemsTab[it] = &ItemTab{Titulo: titulosTab[i], Tag: int32(i), Seleccionado: i == 0}
	}
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vistaTab := m.HLE.Vistas[tabObj]
	if vistaTab == nil || vistaTab.Clase != "UITabBar" || len(vistaTab.TabItems) != 3 {
		t.Fatalf("precondición barra tab=%+v, esperada UITabBar con 3 items", vistaTab)
	}
	if vistaTab.Rect != [4]float32{0, 150, 320, 44} {
		t.Fatalf("precondición frame tab=%v, esperado (0,150,320,44)", vistaTab.Rect)
	}
	anchoHueco := vistaTab.Rect[2] / float32(len(vistaTab.TabItems))
	indiceC1 := int((160 - vistaTab.Rect[0]) / anchoHueco)
	if indiceC1 != 1 || !(172 >= vistaTab.Rect[1] && 172 <= vistaTab.Rect[1]+vistaTab.Rect[3]) {
		t.Fatalf("precondición: C1=(160,172) índice leído=%d, esperado 1 dentro de la barra en Y", indiceC1)
	}
	if vistaTab.TabSeleccionado != itemsTab[0] {
		t.Fatalf("precondición: TabSeleccionado=0x%X, esperado primero 0x%X capturado sin manipular", vistaTab.TabSeleccionado, itemsTab[0])
	}
	selPreviaTab := vistaTab.TabSeleccionado
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C1 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 172) // began@C1 encolado sin entregar (dy=132>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=0x%X",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPreviaTab)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 160 || it.y != 172 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (160,172) sin bypass en el hueco del item destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,172)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("precondición: TabSeleccionado=0x%X antes de la sonda, esperado previo 0x%X intacto", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tabDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tabDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d tabDiag=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tabDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began (tras B143 y
	// antes del bloque pan) retorna sin consumir: el pan
	// sigue armado intacto y el tab no se selecciona pese a
	// dy>umbral con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tabDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagSonda++
		}
	}
	t.Logf("tras sonda began-tab-pan-activo: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d tabDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=0x%X",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tabDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vistaTab.TabSeleccionado)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began (dy=132>60 con adjunto), esperado false sin disparo")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("la sonda tocó el pan: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0 (guarda solo-began anterior al bloque pan)", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("la sonda seleccionó el tab pese a la guarda solo-began (sel=0x%X, previa=0x%X): ni siquiera alcanza el bloque pan", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if tabDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UITabBar=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", tabDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (guarda sin consumo)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,172) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C1 por producción vía Ejecutar en
	// terminada: se entrega exactamente una vez y REARMA el pan
	// con origen C1 (captura began: resetea el pan anterior sin
	// aplicar pan ni disparar, retorna antes de incrementar e
	// iniciar evento: Δ0/0) SIN seleccionar el tab nunca.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-tab-pan-activo: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) sel=0x%X", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vistaTab.TabSeleccionado)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 || m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v) panScroll=0x%X, esperado true (160,172) scroll rearmado en C1 por su entrega",
			m.panActivo, m.panX0, m.panY0, m.panScroll)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("el drenado del began seleccionó el tab (sel=0x%X, previa=0x%X), esperado intacta (los began no seleccionan tabs)", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura de pan retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	tabDiagBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagBegan++
		}
	}
	if tabDiagBegan != 0 {
		t.Fatalf("Diag UITabBar tras drenar el began=%d, esperado 0 (el began no selecciona el tab)", tabDiagBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C1 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real el tab SÍ
	// corre para touchesEnded: se selecciona exactamente una
	// vez, atribuida solo a este tramo de cierre.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 172)
	pasos2 := 0
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	t.Logf("cierre ended-began-tab-pan-activo: pasos=%d activo=%v panActivo=%v sel=0x%X", pasos2, m.EventoActivo, m.panActivo, vistaTab.TabSeleccionado)
	if m.EventoActivo {
		t.Fatalf("el evento del delegate del tab no terminó (pasos=%d)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C1)")
	}
	if vistaTab.TabSeleccionado != itemsTab[indiceC1] {
		t.Fatalf("TabSeleccionado tras cierre=0x%X, esperado destino 0x%X (selección única solo por el cierre)", vistaTab.TabSeleccionado, itemsTab[indiceC1])
	}
	tabDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tabDiagTotal != 1 {
		t.Fatalf("Diag UITabBar TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began seleccionaron el tab)", tabDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de tab retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; la única selección es la del tab al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-tab-pan-activo: la guarda detiene la sonda con el pan intacto; el began rearma C1 al drenar sin seleccionar y el ended de cierre selecciona el tab una sola vez")
}

// TestIdleBeganTabOrigenPanActivoB182 (guarda solo-began con
// began pendiente EN EL ORIGEN sobre un item de tab bar y pan
// armado, tests-only salvo arreglo si la guarda medida
// difiere): complemento en origen de B181 (began sobre tab con
// coords!=origen: la guarda frenaba antes del bloque pan y el
// drenado rearme en C1 sin seleccionar nunca el retenido) y
// simétrico con tab de B178 (began en el origen sobre botón:
// guarda anterior al bloque pan, rearme con el mismo origen al
// drenar sin accionar nunca el retenido). Secuencia real sin
// manipular latch/panActivo: (a) began@C0=(160,172) entregado
// directo sobre el scroll que ARMA el pan con origen C0 y cae
// ADEMÁS dentro del hueco efectivo del segundo item de la tab
// bar añadida al fixture verificado POR OBSERVABLE (frame
// leído de HLE.Vistas: (0,150,320,44); índice de C0
// re-derivado con anchoHueco/índice por x de esta rama == 1;
// selección previa capturada sin manipularla; el scroll del
// fixture B115 ocupa (0,0,320,240) y solapa la tab bar en
// [150,194): C0 satisface a la vez scroll y tab por camino
// real, sin bloqueo de geometría —la captura began de scroll
// precede en enviarToqueSelector y arma el pan aquí como en
// B181, medido—; adjunto de refresh del escenario B115/B181:
// con coords==origen la guarda no debe disparar el pull en
// ningún tramo); (b) evento ocupado abierto y segundo
// touchesBegan@C0 encolado SIN entregar por
// EnviarToqueInicio con bucle ocupado, con coords IGUALES al
// origen exacto (x/y del ítem == panX0/panY0 asertadas en
// pre-sonda; espejo sel==touchesBegan verificado); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la guarda solo-began retorna ANTES del
// bloque pan sin consumir (el pan sigue armado con origen C0
// intacto, tab no seleccionada); al drenar, el began retenido
// se entrega exactamente una vez REARMANDO el pan con el MISMO
// origen C0 (captura began: resetea el pan anterior sin aplicar
// pan ni disparar, retorna antes de incrementar e iniciar
// evento) SIN seleccionar el tab nunca en ese tramo (los began
// no seleccionan tabs en la entrega real: el despachador de tab
// solo corre para touchesEnded). El ended de cierre declarado
// a las mismas coords C0 (tap sin desplazamiento desde el
// origen rearmado) se entrega por producción y SÍ selecciona el
// tab exactamente una vez, atribuida solo a ese tramo de cierre
// (declarado con exactitud: no es del retenido ni de la sonda).
// Fixture declarado: tab bar añadida al fixture B115 por
// escritura directa del modelo (vista UITabBar (0,150,320,44)
// con 3 items; delegate tabBar:didSelectItem: registrado con
// stub ARM bx lr @0x7200 no ejercido en sonda ni en el drenado
// del began: la captura began no inicia evento en ese tramo).
// Contraste en una frase: B178 fijó esta guarda en el origen con
// botón (sonda sin consumo, rearme con el mismo origen al
// drenar sin accionar nunca el retenido); B181 fijó el began
// sobre tab con coords!=origen (guarda anterior al bloque pan,
// rearme en C1 al drenar sin seleccionar nunca el retenido);
// aquí el began en el origen sobre tab ni siquiera alcanza el
// bloque pan en la sonda y el tab nunca se selecciona en
// ningún tramo del retenido, solo en el ended de cierre
// declarado.
func TestIdleBeganTabOrigenPanActivoB182(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tabBar:didSelectItem:: bx lr (ARM, solo en el cierre)
	// Tab bar añadida al fixture (escritura directa del modelo,
	// declarada): barra (0,150,320,44) con 3 items, delegado con IMP.
	const tabObj = 0x4200
	itemsTab := []uint32{0x6100, 0x6110, 0x6120}
	titulosTab := []string{"Uno", "Dos", "Tres"}
	m.HLE.Instancias[tabObj] = "UITabBar"
	m.HLE.Vistas[tabObj] = &VistaUI{Objeto: tabObj, Clase: "UITabBar", Rect: [4]float32{0, 150, 320, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TabItems: itemsTab, TabSeleccionado: itemsTab[0], TabDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tabObj)
	m.HLE.Instancias[0x6004] = "DelegadoTab"
	m.HLE.Metodos["DelegadoTab"] = map[string]uint32{"tabBar:didSelectItem:": 0x7200}
	for i, it := range itemsTab {
		m.HLE.Instancias[it] = "UITabBarItem"
		m.HLE.ItemsTab[it] = &ItemTab{Titulo: titulosTab[i], Tag: int32(i), Seleccionado: i == 0}
	}
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vistaTab := m.HLE.Vistas[tabObj]
	if vistaTab == nil || vistaTab.Clase != "UITabBar" || len(vistaTab.TabItems) != 3 {
		t.Fatalf("precondición barra tab=%+v, esperada UITabBar con 3 items", vistaTab)
	}
	if vistaTab.Rect != [4]float32{0, 150, 320, 44} {
		t.Fatalf("precondición frame tab=%v, esperado (0,150,320,44)", vistaTab.Rect)
	}
	anchoHueco := vistaTab.Rect[2] / float32(len(vistaTab.TabItems))
	indiceC0 := int((160 - vistaTab.Rect[0]) / anchoHueco)
	if indiceC0 != 1 || !(172 >= vistaTab.Rect[1] && 172 <= vistaTab.Rect[1]+vistaTab.Rect[3]) {
		t.Fatalf("precondición: C0=(160,172) índice leído=%d, esperado 1 dentro de la barra en Y", indiceC0)
	}
	if vistaTab.TabSeleccionado != itemsTab[0] {
		t.Fatalf("precondición: TabSeleccionado=0x%X, esperado primero 0x%X capturado sin manipular", vistaTab.TabSeleccionado, itemsTab[0])
	}
	selPreviaTab := vistaTab.TabSeleccionado
	// El scroll del fixture solapa la tab bar: C0 está en ambos
	// (scroll (0,0,320,240) leído del modelo, tab (0,150,320,44)).
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(160 >= scrollVista.Rect[0] && 160 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 172 >= scrollVista.Rect[1] && 172 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(160,172) fuera del frame del scroll leído %v (sin solape scroll/tab no hay origen común)", scrollVista.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 172)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 {
		t.Fatalf("precondición: el began en C0 en el solape scroll/tab no armó el pan como en B181 (panActivo=%v origen=(%v,%v)), esperado true (160,172)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C0 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 172) // began@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=0x%X",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPreviaTab)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,172) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,172)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("precondición: TabSeleccionado=0x%X antes de la sonda, esperado previo 0x%X intacto", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tabDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tabDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d tabDiag=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tabDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began (tras B143 y
	// antes del bloque pan) retorna sin consumir: el pan sigue
	// armado intacto y el tab no se selecciona.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tabDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagSonda++
		}
	}
	t.Logf("tras sonda began-tab-origen: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d tabDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=0x%X",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tabDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vistaTab.TabSeleccionado)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began, esperado false sin disparo")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 {
		t.Fatalf("la sonda tocó el pan: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0 (guarda solo-began anterior al bloque pan)", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("la sonda seleccionó el tab pese a la guarda solo-began (sel=0x%X, previa=0x%X): ni siquiera alcanza el bloque pan", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if tabDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UITabBar=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", tabDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (guarda sin consumo)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,172) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C0 por producción vía Ejecutar en
	// terminada: se entrega exactamente una vez y REARMA el pan
	// con el MISMO origen C0 (captura began: resetea el pan
	// anterior sin aplicar pan ni disparar, retorna antes de
	// incrementar e iniciar evento: Δ0/0) SIN seleccionar el tab.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-tab-origen: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) sel=0x%X", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vistaTab.TabSeleccionado)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 || m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v) panScroll=0x%X, esperado true (160,172)==C0 scroll rearmado en el mismo origen por su entrega",
			m.panActivo, m.panX0, m.panY0, m.panScroll)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("el drenado del began seleccionó el tab (sel=0x%X, previa=0x%X), esperado intacta (los began no seleccionan tabs)", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura de pan retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	tabDiagBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagBegan++
		}
	}
	if tabDiagBegan != 0 {
		t.Fatalf("Diag UITabBar tras drenar el began=%d, esperado 0 (el began no selecciona el tab)", tabDiagBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real el tab SÍ
	// corre para touchesEnded: se selecciona exactamente una
	// vez, atribuida solo a este tramo de cierre.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 172)
	pasos2 := 0
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	t.Logf("cierre ended-began-tab-origen: pasos=%d activo=%v panActivo=%v sel=0x%X", pasos2, m.EventoActivo, m.panActivo, vistaTab.TabSeleccionado)
	if m.EventoActivo {
		t.Fatalf("el evento del delegate del tab no terminó (pasos=%d)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C0)")
	}
	if vistaTab.TabSeleccionado != itemsTab[indiceC0] {
		t.Fatalf("TabSeleccionado tras cierre=0x%X, esperado destino 0x%X (selección única solo por el cierre)", vistaTab.TabSeleccionado, itemsTab[indiceC0])
	}
	tabDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tabDiagTotal != 1 {
		t.Fatalf("Diag UITabBar TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began seleccionaron el tab)", tabDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de tab retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; la única selección es la del tab al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-tab-origen: la guarda detiene la sonda con el pan intacto; el began rearma C0 al drenar sin seleccionar y el ended de cierre selecciona el tab una sola vez")
}

// TestIdleEndedTabOrigenPanActivoB183 (ended pendiente EN EL
// ORIGEN sobre un item de tab bar con pan armado, tests-only
// salvo arreglo si la precedencia medida difiere): complemento
// con tab de B175 (ended en el origen sobre botón: la sub-rama
// de tap desarmaba sin disparar y el retorno de B159 salía sin
// sintetizar, sin accionar el botón en la sonda; al drenar el
// botón se accionaba una vez por la vía de envío) y simétrico
// en origen de B179 (ended sobre tab con coords!=origen: el
// bloque pan consumía+extraía sin seleccionar nunca).
// Secuencia real sin manipular latch/panActivo:
// (a) began@C0=(160,172) entregado directo sobre el scroll que
// ARMA el pan con origen C0 y cae ADEMÁS dentro del hueco
// efectivo del segundo item de la tab bar añadida al fixture
// verificado POR OBSERVABLE (frame leído de HLE.Vistas:
// (0,150,320,44); índice de C0 re-derivado con
// anchoHueco/índice por x de esta rama == 1; selección previa
// capturada sin manipularla; el scroll del fixture B115 ocupa
// (0,0,320,240) y solapa la tab bar en [150,194): C0 satisface
// a la vez scroll y tab por camino real, sin bloqueo de
// geometría —la captura began de scroll precede en
// enviarToqueSelector y arma el pan aquí como en B182,
// medido—; panScroll/origen leídos del modelo tras el armado;
// adjunto de refresh del escenario B115/B179: con coords==origen
// el tap no debe disparar el pull en ningún tramo);
// (b) evento ocupado abierto y touchesEnded@C0 encolado SIN
// entregar por EnviarToque ended con bucle ocupado, con coords
// IGUALES al origen exacto (x/y del ítem == panX0/panY0
// asertadas en pre-sonda; espejo sel==touchesEnded verificado);
// (c) cierre sin preservar ⇒ terminada con latch liberado B138
// por camino real. MEDIDO esperado: la rama de consumo NO corre
// (coords==origen), la sub-rama de tap desarma sin disparo y el
// retorno de B159 sale true SIN sintetizar el fallback ni caer
// a la cadena (el tab NO se selecciona en la sonda); al drenar,
// el ended retenido se entrega exactamente una vez y el tab SÍ
// se selecciona exactamente una vez EN TOTAL por la vía de
// envío real (despachador de tab para touchesEnded), atribuida
// solo al drenado. Fixture declarado: tab bar añadida al
// fixture B115 por escritura directa del modelo (vista UITabBar
// (0,150,320,44) con 3 items; delegate tabBar:didSelectItem:
// registrado con stub ARM bx lr @0x7200 que termina su evento
// si Ejecutar lo alcanza en este fixture, como en B161/B182;
// el cierre exacto se rotula en el cuerpo/log). Contraste en
// una frase: B159a fijó el desarme sin botón de por medio
// (drenado genérico sin acción); B175 lo combinó con botón
// accionado solo al drenar por envío; B179 fijó el ended
// sobre tab con coords!=origen consumido+extraído por el
// bloque pan sin seleccionar nunca; aquí el mismo ended retenido en el origen
// SÍ selecciona el tab una vez al drenar por la vía de envío, y
// en la sonda ni desarma-consumo ni selecciona.
func TestIdleEndedTabOrigenPanActivoB183(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tabBar:didSelectItem:: bx lr (ARM)
	// Tab bar añadida al fixture (escritura directa del modelo,
	// declarada): barra (0,150,320,44) con 3 items, delegado con IMP.
	const tabObj = 0x4200
	itemsTab := []uint32{0x6100, 0x6110, 0x6120}
	titulosTab := []string{"Uno", "Dos", "Tres"}
	m.HLE.Instancias[tabObj] = "UITabBar"
	m.HLE.Vistas[tabObj] = &VistaUI{Objeto: tabObj, Clase: "UITabBar", Rect: [4]float32{0, 150, 320, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TabItems: itemsTab, TabSeleccionado: itemsTab[0], TabDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tabObj)
	m.HLE.Instancias[0x6004] = "DelegadoTab"
	m.HLE.Metodos["DelegadoTab"] = map[string]uint32{"tabBar:didSelectItem:": 0x7200}
	for i, it := range itemsTab {
		m.HLE.Instancias[it] = "UITabBarItem"
		m.HLE.ItemsTab[it] = &ItemTab{Titulo: titulosTab[i], Tag: int32(i), Seleccionado: i == 0}
	}
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vistaTab := m.HLE.Vistas[tabObj]
	if vistaTab == nil || vistaTab.Clase != "UITabBar" || len(vistaTab.TabItems) != 3 {
		t.Fatalf("precondición barra tab=%+v, esperada UITabBar con 3 items", vistaTab)
	}
	if vistaTab.Rect != [4]float32{0, 150, 320, 44} {
		t.Fatalf("precondición frame tab=%v, esperado (0,150,320,44)", vistaTab.Rect)
	}
	anchoHueco := vistaTab.Rect[2] / float32(len(vistaTab.TabItems))
	indiceC0 := int((160 - vistaTab.Rect[0]) / anchoHueco)
	if indiceC0 != 1 || !(172 >= vistaTab.Rect[1] && 172 <= vistaTab.Rect[1]+vistaTab.Rect[3]) {
		t.Fatalf("precondición: C0=(160,172) índice leído=%d, esperado 1 dentro de la barra en Y", indiceC0)
	}
	if vistaTab.TabSeleccionado != itemsTab[0] {
		t.Fatalf("precondición: TabSeleccionado=0x%X, esperado primero 0x%X capturado sin manipular", vistaTab.TabSeleccionado, itemsTab[0])
	}
	selPreviaTab := vistaTab.TabSeleccionado
	// El scroll del fixture solapa la tab bar: C0 está en ambos
	// (scroll (0,0,320,240) leído del modelo, tab (0,150,320,44)).
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(160 >= scrollVista.Rect[0] && 160 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 172 >= scrollVista.Rect[1] && 172 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(160,172) fuera del frame del scroll leído %v (sin solape scroll/tab no hay origen común)", scrollVista.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 172)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 {
		t.Fatalf("precondición: el began en C0 en el solape scroll/tab no armó el pan como en B182 (panActivo=%v origen=(%v,%v)), esperado true (160,172)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, ended@C0 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 172) // ended@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=0x%X",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPreviaTab)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,172) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (160,172)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("precondición: TabSeleccionado=0x%X antes de la sonda, esperado previo 0x%X intacto", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tabDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tabDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d tabDiag=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tabDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: sub-rama de tap desarma sin disparo y
	// el retorno de B159 sale sin sintetizar: el tab NO se
	// selecciona en la sonda.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tabDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagSonda++
		}
	}
	t.Logf("tras sonda ended-tab-origen: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d tabDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=0x%X",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tabDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vistaTab.TabSeleccionado)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh con coords==origen, esperado false sin disparo (tap sin desplazamiento no dispara)")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado desarmado por la sub-rama de tap (ended pendiente en el origen)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin desplazamiento no aplica pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("la sonda seleccionó el tab pese al retorno de B159 sin sintetizar (sel=0x%X, previa=0x%X): ni siquiera alcanza la cadena", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if tabDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UITabBar=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", tabDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (fallback sintetizado), esperado ninguno activo (retorno B159 sin sintetizar)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C0 intacto (la sub-rama de tap no extrae: la extracción vive solo en la rama de consumo)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (160,172) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el
	// ended retenido se entrega exactamente una vez y el tab SÍ
	// se selecciona exactamente una vez EN TOTAL por la vía de
	// envío real (despachador de tab para touchesEnded en
	// enviarToqueSelector: selección una vez, atribuida solo a
	// este tramo). El evento del delegate iniciado al drenar
	// se rotula por su vía real de cierre medida (pasos>0).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó el delegate del tab en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado ended-tab-origen: via=%s pasos=%d activo=%v cola=%d sel=0x%X", viaCierre, pasos, m.EventoActivo, len(m.colaToques), vistaTab.TabSeleccionado)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if vistaTab.TabSeleccionado != itemsTab[indiceC0] {
		t.Fatalf("TabSeleccionado tras drenado=0x%X, esperado destino 0x%X (selección única solo por el drenado)", vistaTab.TabSeleccionado, itemsTab[indiceC0])
	}
	tabDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tabDiagTotal != 1 {
		t.Fatalf("Diag UITabBar TOTAL=%d, esperado exactamente 1 atribuido solo al drenado (ni sonda ni sub-rama seleccionaron el tab)", tabDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el drenado)", delta)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado 0 (la vía de tab retorna antes de incrementar)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado por la sub-rama de tap (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; la única selección es la del tab al drenar)", m.Mensajes)
	}
	t.Logf("idle-ended-tab-origen: la sub-rama desarma sin seleccionar ni sintetizar; el drenado selecciona el tab exactamente una vez en total (via=%s)", viaCierre)
}

// TestIdleMovedTabOrigenPanActivoB184 (moved pendiente EN EL
// ORIGEN sobre un item de tab bar con pan armado, tests-only
// salvo arreglo si el camino medido difiere): complemento con
// tab de B177 (moved en el origen sobre botón: ni consume ni
// desarma en la sonda —la sub-rama de tap no desarma con moved
// por la condición de B158— y frena la guarda no-ended, con
// drenado por bloque moved sin accionar nunca el retenido) y
// simétrico en origen de B180 (moved sobre tab con
// coords!=origen: el bloque pan consumía sin extraer, tab nunca
// seleccionada). Secuencia real sin manipular latch/panActivo:
// (a) began@C0=(160,172) entregado directo sobre el scroll que
// ARMA el pan con origen C0 y cae ADEMÁS dentro del hueco
// efectivo del segundo item de la tab bar añadida al fixture
// verificado POR OBSERVABLE (geometría/items leídos del modelo:
// scroll (0,0,320,240) y tab bar (0,150,320,44) se solapan en
// [150,194): C0 satisface a la vez scroll y tab por camino real,
// sin bloqueo de geometría —la captura began de scroll precede
// en enviarToqueSelector y arma el pan aquí como en B182/B183,
// medido—; índice re-derivado con anchoHueco/índice por x == 1;
// selección previa capturada sin manipularla; adjunto de refresh
// del escenario B115: con coords==origen el moved no debe
// disparar el pull en ningún tramo); (b) evento ocupado abierto
// y touchesMoved@C0 encolado SIN entregar por EnviarToque moved
// con bucle ocupado, con coords IGUALES al origen exacto
// (x/y del ítem == panX0/panY0 asertadas en pre-sonda; espejo
// sel==touchesMoved verificado); (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. MEDIDO
// esperado: la rama de consumo NO corre (coords==origen), la
// sub-rama de tap NO desarma con moved pendiente (su condición
// en esta rama: solo desarma sin pendiente o con pendiente
// touchesEnded) y la guarda no-ended retorna false antes de la
// cadena (el tab ni se alcanza): el pan SIGUE ARMADO intacto.
// Al drenar, el moved se entrega exactamente una vez por el
// bloque moved legítimo con el pan aún armado (aplica
// desplazamiento 0, no desarma, retorna antes de incrementar e
// iniciar evento: Δ0/0) SIN seleccionar el tab nunca en ese
// tramo (los moved no seleccionan tabs en la entrega real). El
// ended de cierre declarado a las mismas coords C0 (tap sin
// desplazamiento desde el origen aún armado) se entrega por
// producción y SÍ selecciona el tab exactamente una vez,
// atribuida solo a ese tramo de cierre (declarado con
// exactitud: no es del retenido ni de la sonda). Fixture
// declarado: tab bar añadida al fixture B115 por escritura
// directa del modelo (vista UITabBar (0,150,320,44) con 3 items;
// delegate tabBar:didSelectItem: registrado con stub ARM bx lr
// @0x7200 no ejercido en sonda ni en el drenado del moved: el
// bloque moved retorna antes del IMP genérico, como en
// B158/B177) + stub Thumb bx lr 0x4770@0x7100 para el IMP moved
// de VistaPrueba (no ejercido: el drenado va por el bloque
// moved, que retorna antes del IMP). Contraste en una frase:
// B177 fijó este no-desarme con botón (moved en el origen sobre
// botón: ni consume ni desarma en la sonda, drenado por bloque
// moved sin accionar nunca el retenido); B180 fijó el moved
// sobre tab con coords!=origen (bloque pan consume sin extraer,
// tab nunca seleccionada); aquí el moved en el origen sobre tab
// ni consume ni desarma en la sonda, y el tab nunca se
// selecciona en ningún tramo del retenido, solo en el ended de
// cierre declarado.
func TestIdleMovedTabOrigenPanActivoB184(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb, no ejercido: drena por bloque moved)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tabBar:didSelectItem:: bx lr (ARM, solo en el cierre)
	// Tab bar añadida al fixture (escritura directa del modelo,
	// declarada): barra (0,150,320,44) con 3 items, delegado con IMP.
	const tabObj = 0x4200
	itemsTab := []uint32{0x6100, 0x6110, 0x6120}
	titulosTab := []string{"Uno", "Dos", "Tres"}
	m.HLE.Instancias[tabObj] = "UITabBar"
	m.HLE.Vistas[tabObj] = &VistaUI{Objeto: tabObj, Clase: "UITabBar", Rect: [4]float32{0, 150, 320, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TabItems: itemsTab, TabSeleccionado: itemsTab[0], TabDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tabObj)
	m.HLE.Instancias[0x6004] = "DelegadoTab"
	m.HLE.Metodos["DelegadoTab"] = map[string]uint32{"tabBar:didSelectItem:": 0x7200}
	for i, it := range itemsTab {
		m.HLE.Instancias[it] = "UITabBarItem"
		m.HLE.ItemsTab[it] = &ItemTab{Titulo: titulosTab[i], Tag: int32(i), Seleccionado: i == 0}
	}
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vistaTab := m.HLE.Vistas[tabObj]
	if vistaTab == nil || vistaTab.Clase != "UITabBar" || len(vistaTab.TabItems) != 3 {
		t.Fatalf("precondición barra tab=%+v, esperada UITabBar con 3 items", vistaTab)
	}
	if vistaTab.Rect != [4]float32{0, 150, 320, 44} {
		t.Fatalf("precondición frame tab=%v, esperado (0,150,320,44)", vistaTab.Rect)
	}
	anchoHueco := vistaTab.Rect[2] / float32(len(vistaTab.TabItems))
	indiceC0 := int((160 - vistaTab.Rect[0]) / anchoHueco)
	if indiceC0 != 1 || !(172 >= vistaTab.Rect[1] && 172 <= vistaTab.Rect[1]+vistaTab.Rect[3]) {
		t.Fatalf("precondición: C0=(160,172) índice leído=%d, esperado 1 dentro de la barra en Y", indiceC0)
	}
	if vistaTab.TabSeleccionado != itemsTab[0] {
		t.Fatalf("precondición: TabSeleccionado=0x%X, esperado primero 0x%X capturado sin manipular", vistaTab.TabSeleccionado, itemsTab[0])
	}
	selPreviaTab := vistaTab.TabSeleccionado
	// El scroll del fixture solapa la tab bar: C0 está en ambos
	// (scroll (0,0,320,240) leído del modelo, tab (0,150,320,44)).
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(160 >= scrollVista.Rect[0] && 160 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 172 >= scrollVista.Rect[1] && 172 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(160,172) fuera del frame del scroll leído %v (sin solape scroll/tab no hay origen común)", scrollVista.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 172)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 {
		t.Fatalf("precondición: el began en C0 en el solape scroll/tab no armó el pan como en B182/B183 (panActivo=%v origen=(%v,%v)), esperado true (160,172)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, moved@C0 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 172) // moved@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=0x%X",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPreviaTab)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,172) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,172)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("precondición: TabSeleccionado=0x%X antes de la sonda, esperado previo 0x%X intacto", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tabDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tabDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d tabDiag=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tabDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: coords==origen salta la rama de
	// consumo; la sub-rama de tap NO desarma con moved
	// pendiente; la guarda no-ended retorna antes de la cadena.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tabDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagSonda++
		}
	}
	t.Logf("tras sonda moved-tab-origen: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d tabDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=0x%X",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tabDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vistaTab.TabSeleccionado)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh con moved en el origen, esperado false (sin desplazamiento no hay disparo)")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 {
		t.Fatalf("la sonda desarmó o movió el pan: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0 (la sub-rama de tap no desarma con moved pendiente)", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin desplazamiento no aplica pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("la sonda seleccionó el tab pese a la guarda no-ended (sel=0x%X, previa=0x%X): ni siquiera alcanza la cadena", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if tabDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UITabBar=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", tabDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (sin consumo en ningún bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,172) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del moved@C0 por producción vía Ejecutar en
	// terminada: con el pan aún armado va por el bloque moved
	// legítimo (aplica desplazamiento 0, no desarma, retorna
	// antes de incrementar e iniciar: Δ0/0) SIN seleccionar el tab.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado moved-tab-origen: pasos=%d activo=%v cola=%d panActivo=%v sel=0x%X", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, vistaTab.TabSeleccionado)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del moved incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 172 {
		t.Fatalf("tras drenar el moved: panActivo=%v origen=(%v,%v), esperado sigue armado intacto (el bloque moved aplica despl0 y no desarma)", m.panActivo, m.panX0, m.panY0)
	}
	if vistaTab.TabSeleccionado != selPreviaTab {
		t.Fatalf("el drenado del moved seleccionó el tab (sel=0x%X, previa=0x%X), esperado intacta (los moved no seleccionan tabs)", vistaTab.TabSeleccionado, selPreviaTab)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado moved: delta ToquesEntregados=%d, esperado 0 (bloque moved retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado moved: delta EventosBucle=%d, esperado 0", delta)
	}
	tabDiagMoved := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagMoved++
		}
	}
	if tabDiagMoved != 0 {
		t.Fatalf("Diag UITabBar tras drenar el moved=%d, esperado 0 (el moved no selecciona el tab)", tabDiagMoved)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0 (tap sin desplazamiento
	// desde el origen aún armado). En la entrega real el tab SÍ
	// corre para touchesEnded: se selecciona exactamente una
	// vez, atribuida solo a este tramo de cierre.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 172)
	pasos2 := 0
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	t.Logf("cierre ended-moved-tab-origen: pasos=%d activo=%v panActivo=%v sel=0x%X", pasos2, m.EventoActivo, m.panActivo, vistaTab.TabSeleccionado)
	if m.EventoActivo {
		t.Fatalf("el evento del delegate del tab no terminó (pasos=%d)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C0)")
	}
	if vistaTab.TabSeleccionado != itemsTab[indiceC0] {
		t.Fatalf("TabSeleccionado tras cierre=0x%X, esperado destino 0x%X (selección única solo por el cierre)", vistaTab.TabSeleccionado, itemsTab[indiceC0])
	}
	tabDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITabBar 0x") {
			tabDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tabDiagTotal != 1 {
		t.Fatalf("Diag UITabBar TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del moved seleccionaron el tab)", tabDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado moved 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de tab retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; la única selección es la del tab al cierre)", m.Mensajes)
	}
	t.Logf("idle-moved-tab-origen: ni consume ni desarma en la sonda; el moved aplica despl0 al drenar sin seleccionar y el ended de cierre selecciona el tab una sola vez")
}

// TestIdleEndedSwitchPanActivoB185 (precedencia del bloque
// pan sobre el ÚLTIMO eslabón consumidor de la cadena || —
// despacharSwitchUIKit, tras alerta— con ended pendiente sobre
// un UISwitch y pan armado, tests-only salvo arreglo si la
// precedencia medida difiere): complemento con switch de B173
// (botón) y B179 (tab). Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(160,40) entregado directo sobre el
// scroll que ARMA el pan (origen leído de panX0/panY0);
// adjunto de refresh del escenario B115/B173/B179 (el disparo
// del pull en la sonda es la evidencia fuerte junto al offset);
// (b) evento ocupado abierto y touchesEnded@C1=(70,165)
// encolado SIN entregar por EnviarToque ended con bucle
// ocupado, DENTRO del frame efectivo del switch añadido al
// fixture verificado POR OBSERVABLE (geometría leída del
// modelo: switch (20,150,102,30) sobre el scroll; C1 dentro
// re-derivado de esos campos; estado On PREVIO capturado sin
// manipularlo) y con coords != origen (dy=125>60 desde C0,
// declarado: ejerce la rama de consumo con disparo de
// pullrefresh por el adjunto como evidencia fuerte); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la rama de consumo del bloque pan
// (anterior a guarda/cadena/fallback) aplica pan con C1
// (dispara el pull una vez), cierra el pan como ended
// consumido, EXTRAE el ended por sel+coords (B138) y retorna
// true sin iniciar evento — la cadena idle (switch/…) ni se
// alcanza y el switch NUNCA se togglea en todo el escenario.
// Fixture declarado: switch añadido al fixture B115 por
// escritura directa del modelo (vista UISwitch
// (20,150,102,30) con target/acción registrados y stub ARM bx
// lr @0x7600 no ejercido si la precedencia se cumple: el switch
// ni se alcanza en la sonda ni al drenar —el ítem ya extraído—).
// Contraste en una frase: B173 fijó esta precedencia para el
// botón y B179 para la tab (bloque pan consume+extrae sin
// accionar/seleccionar nunca); B162 fijó el switch SIN pan
// consumido por la cadena (toggle una vez + extracción tras
// consumo); aquí el único cambio de estado es panActivo=true
// con coords!=origen y el consumidor pasa a ser el bloque pan,
// anterior en la ruta a guarda solo-began/cadena/fallback, sin
// togglear nunca el switch.
func TestIdleEndedSwitchPanActivoB185(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(impSwitchAB93, 0xE12FFF1E) // accionA:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Switch añadido al fixture (escritura directa del modelo,
	// declarada): UISwitch (20,150,102,30) hijo de la ventana.
	const swObj = 0x4100
	m.HLE.Instancias[swObj] = "UISwitch"
	m.HLE.Instancias[0x6004] = "DelegadoSwitch"
	m.HLE.Metodos["DelegadoSwitch"] = map[string]uint32{"accionA:": impSwitchAB93}
	m.HLE.Vistas[swObj] = &VistaUI{Objeto: swObj, Clase: "UISwitch", Rect: [4]float32{20, 150, 102, 30}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SwitchTarget: 0x6004, SwitchAccion: "accionA:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, swObj)
	// Geometría/estado leídos POR OBSERVABLE del modelo:
	vsSw := m.HLE.Vistas[swObj]
	if vsSw == nil || vsSw.Clase != "UISwitch" {
		t.Fatalf("precondición vista switch=%+v, esperada UISwitch", vsSw)
	}
	if vsSw.Rect != [4]float32{20, 150, 102, 30} {
		t.Fatalf("precondición frame switch=%v, esperado (20,150,102,30)", vsSw.Rect)
	}
	if vsSw.SwitchDeshabilitado {
		t.Fatal("precondición: switch deshabilitado en el modelo, esperado habilitado")
	}
	onPrevio := vsSw.SwitchOn
	// C1=(70,165) dentro del frame leído (centro del switch).
	if !(70 >= vsSw.Rect[0] && 70 <= vsSw.Rect[0]+vsSw.Rect[2] && 165 >= vsSw.Rect[1] && 165 <= vsSw.Rect[1]+vsSw.Rect[3]) {
		t.Fatalf("precondición: C1=(70,165) fuera del frame del switch leído %v", vsSw.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, ended@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 70, 165) // ended@C1 encolado sin entregar (dy=125>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v onPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, onPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 70 || it.y != 165 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (70,165) sin bypass dentro del switch, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (70,165)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("precondición: SwitchOn pre-sonda=%v, esperado previo %v intacto", vsSw.SwitchOn, onPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, switchDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || switchDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UISwitch=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, switchDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el switch ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, switchDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagSonda++
		}
	}
	t.Logf("tras sonda switch-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d switchDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d on=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, switchDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSw.SwitchOn)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=125>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como ended")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY > offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v > previo %v: aplicar pan descendente desde el tope no sube el offset (clamp en 0 declarado)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("la sonda toggleteó el switch pese a la precedencia del bloque pan (on=%v, previo=%v): la cadena ni se alcanza", vsSw.SwitchOn, onPrevio)
	}
	if switchDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UISwitch=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", switchDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del switch), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: la rama de consumo extrae el ended por sel+coords (B138)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Cierre por producción vía Ejecutar en terminada: no queda
	// nada en cola ni evento iniciado por la sonda, así que el
	// bucle sale en 0 pasos sin afirmar drenado alguno sobre un
	// evento inexistente; el switch nunca cambia.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if pasos != 0 {
		t.Fatalf("cierre: pasos=%d, esperado exactamente 0 medido (sin drenado alguno sobre un evento inexistente)", pasos)
	}
	t.Logf("cierre switch-pan-activo: pasos=%d activo=%v cola=%d on=%v", pasos, m.EventoActivo, len(m.colaToques), vsSw.SwitchOn)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("el switch cambió al cerrar (on=%v, previo=%v), esperado intacto en todo el escenario", vsSw.SwitchOn, onPrevio)
	}
	switchDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if switchDiagTotal != 0 {
		t.Fatalf("Diag UISwitch TOTAL=%d, esperado exactamente 0 en todo el escenario (el switch nunca se toggleteó)", switchDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-switch-pan-activo: el bloque pan precede a la cadena, consume+extrae y dispara una vez; el switch nunca se togglea")
}

// TestIdleEndedSwitchOrigenPanActivoB186 (ended pendiente EN
// EL ORIGEN sobre un UISwitch con pan armado, tests-only salvo
// arreglo si la precedencia medida difiere): complemento en
// origen de B185 (ended sobre switch con coords!=origen: el
// bloque pan consumía+extraía sin togglear nunca) y simétrico
// con switch de B175 (ended en el origen sobre botón: la
// sub-rama de tap desarmaba sin accionar en la sonda y el botón
// se accionaba exactamente una vez solo al drenar por la vía de
// envío). Secuencia real sin manipular latch/panActivo:
// (a) began@C0=(70,165) entregado directo sobre el scroll que
// ARMA el pan con origen C0 y cae ADEMÁS dentro del frame
// efectivo del switch añadido al fixture verificado POR
// OBSERVABLE (geometría leída del modelo: switch
// (20,150,102,30) hijo de la ventana, dentro del scroll
// (0,0,320,240) del fixture B115 —solape [150,180) en Y—: C0
// satisface a la vez scroll y switch por camino real, sin
// bloqueo de geometría —la captura began de scroll precede en
// enviarToqueSelector y arma el pan aquí como en B182/B183/B185,
// medido—; estado On PREVIO capturado del modelo sin
// manipularlo: false; panScroll/origen leídos del modelo tras el
// armado; adjunto de refresh del escenario B115/B185: con
// coords==origen el tap no debe disparar el pull en ningún
// tramo); (b) evento ocupado abierto y touchesEnded@C0
// encolado SIN entregar por EnviarToque ended con bucle ocupado,
// con coords IGUALES al origen exacto (x/y del ítem ==
// panX0/panY0 asertadas en pre-sonda; espejo sel==touchesEnded
// verificado); (c) cierre sin preservar ⇒ terminada con latch
// liberado B138 por camino real. MEDIDO esperado: la rama de
// consumo NO corre (coords==origen), la sub-rama de tap desarma
// sin disparo y el retorno de B159 sale true SIN sintetizar
// (el switch NO se togglea en la sonda); al drenar, el ended
// retenido se entrega exactamente una vez y el switch SÍ se
// togglea exactamente una vez EN TOTAL por la vía de envío
// real (despachador de switch para touchesEnded), atribuida
// solo al drenado. Fixture declarado: switch añadido al fixture
// B115 por escritura directa del modelo (vista UISwitch
// (20,150,102,30) con target/acción registrados y stub ARM
// bx lr @0x7600 que termina su evento si Ejecutar lo alcanza
// en este fixture, como en B162; el cierre exacto se rotula en
// el cuerpo/log con la aserción de pasos correspondiente).
// Contraste en una frase: B175 fijó este desarme en el origen
// con botón (sonda sin accionar, acción única solo al drenar
// por envío); B185 fijó el ended sobre switch con
// coords!=origen consumido+extraído por el bloque pan sin
// togglear nunca; aquí el mismo ended retenido en el origen SÍ
// togglea el switch una vez al drenar por la vía de envío, y en
// la sonda ni desarma-consumo ni togglea.
func TestIdleEndedSwitchOrigenPanActivoB186(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(impSwitchAB93, 0xE12FFF1E) // accionA:: bx lr (ARM)
	// Switch añadido al fixture (escritura directa del modelo,
	// declarada): UISwitch (20,150,102,30) hijo de la ventana.
	const swObj = 0x4100
	m.HLE.Instancias[swObj] = "UISwitch"
	m.HLE.Instancias[0x6004] = "DelegadoSwitch"
	m.HLE.Metodos["DelegadoSwitch"] = map[string]uint32{"accionA:": impSwitchAB93}
	m.HLE.Vistas[swObj] = &VistaUI{Objeto: swObj, Clase: "UISwitch", Rect: [4]float32{20, 150, 102, 30}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SwitchTarget: 0x6004, SwitchAccion: "accionA:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, swObj)
	// Geometría/estado leídos POR OBSERVABLE del modelo:
	vsSw := m.HLE.Vistas[swObj]
	if vsSw == nil || vsSw.Clase != "UISwitch" {
		t.Fatalf("precondición vista switch=%+v, esperada UISwitch", vsSw)
	}
	if vsSw.Rect != [4]float32{20, 150, 102, 30} {
		t.Fatalf("precondición frame switch=%v, esperado (20,150,102,30)", vsSw.Rect)
	}
	if vsSw.SwitchDeshabilitado {
		t.Fatal("precondición: switch deshabilitado en el modelo, esperado habilitado")
	}
	onPrevio := vsSw.SwitchOn
	// C0=(70,165) dentro del frame del switch y del scroll leídos.
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(70 >= vsSw.Rect[0] && 70 <= vsSw.Rect[0]+vsSw.Rect[2] && 165 >= vsSw.Rect[1] && 165 <= vsSw.Rect[1]+vsSw.Rect[3]) {
		t.Fatalf("precondición: C0=(70,165) fuera del frame del switch leído %v", vsSw.Rect)
	}
	if !(70 >= scrollVista.Rect[0] && 70 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 165 >= scrollVista.Rect[1] && 165 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(70,165) fuera del frame del scroll leído %v (sin solape scroll/switch no hay origen común)", scrollVista.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 70, 165)
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("precondición: el began en C0 en el solape scroll/switch no armó el pan como en B182/B183 (panActivo=%v origen=(%v,%v)), esperado true (70,165)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, ended@C0 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 70, 165) // ended@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v onPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, onPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (70,165) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (70,165)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("precondición: SwitchOn pre-sonda=%v, esperado previo %v intacto", vsSw.SwitchOn, onPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, switchDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || switchDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UISwitch=%d, esperado 0/0/0 antes de la sonda (switch intacto)", arranquesBase, controlUI0, switchDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: sub-rama de tap desarma sin disparo y
	// el retorno de B159 sale sin sintetizar: el switch NO se
	// togglea en la sonda.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, switchDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagSonda++
		}
	}
	t.Logf("tras sonda ended-switch-origen: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d switchDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d on=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, switchDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSw.SwitchOn)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh con coords==origen, esperado false sin disparo (tap sin desplazamiento no dispara)")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado desarmado por la sub-rama de tap (ended pendiente en el origen)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin desplazamiento no aplica pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("la sonda toggleteó el switch pese al retorno de B159 sin sintetizar (on=%v, previo=%v): ni desarma-consumo ni togglea", vsSw.SwitchOn, onPrevio)
	}
	if switchDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UISwitch=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", switchDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (fallback sintetizado), esperado ninguno activo (retorno B159 sin sintetizar)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesEnded:withEvent:" || m.colaToques[0].x != 70 || m.colaToques[0].y != 165 {
		t.Fatalf("cola tras sonda=%+v, esperado el ended@C0 intacto por sel/coords reasertadas (la sub-rama de tap no extrae)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (70,165) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el
	// ended retenido se entrega exactamente una vez y el switch
	// SÍ se togglea exactamente una vez EN TOTAL por la vía de
	// envío real (despachador de switch para touchesEnded),
	// atribuida solo a este tramo. El evento de la acción
	// iniciado al drenar se cierra por Ejecutar con presupuesto
	// acotado (100 pasos) y, solo si no termina, por SvcEventoFin
	// de arnés rotulado como tal (nunca aserciones inalcanzables
	// sobre el bucle: la vía queda fijada por bifurcación+log).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó la acción del switch en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado ended-switch-origen: via=%s pasos=%d activo=%v cola=%d on=%v", viaCierre, pasos, m.EventoActivo, len(m.colaToques), vsSw.SwitchOn)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos != 3 {
		t.Fatalf("pasos del drenado=%d, esperado exactamente 3 medidos (conteo asertado, no solo logueado)", pasos)
	}
	if vsSw.SwitchOn == onPrevio {
		t.Fatal("el switch no se toggleteó al drenar (on sigue previo): la vía de envío real no lo accionó exactamente una vez")
	}
	switchDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if switchDiagTotal != 1 {
		t.Fatalf("Diag UISwitch TOTAL=%d, esperado exactamente 1 atribuido solo al drenado (ni sonda ni sub-rama togglearon el switch)", switchDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 1 (el switch incrementa al iniciar la acción)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el drenado)", delta)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado 0 (la vía de switch retorna antes de incrementar)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado por el desarme de la sub-rama (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único toggle es el del switch al drenar)", m.Mensajes)
	}
	t.Logf("idle-ended-switch-origen: la sub-rama desarma sin togglear ni sintetizar; el drenado togglea el switch exactamente una vez en total (via=%s)", viaCierre)
}

// TestIdleMovedSwitchPanActivoB187 (precedencia del bloque pan
// con moved pendiente sobre un UISwitch y pan armado,
// coords != origen, tests-only salvo arreglo si la precedencia
// medida difiere): complemento con switch de B174 (moved sobre
// botón con pan: el bloque pan consumía las coords sin accionar
// el botón y la extracción por touchesEnded no encontraba
// candidato porque el pendiente es moved) y simétrico con moved
// de B185 (ended sobre switch con pan: el bloque pan
// consumía+extraía sin togglear nunca). Secuencia real sin
// manipular latch/panActivo: (a) began@C0=(160,40) entregado
// directo sobre el scroll que ARMA el pan (origen leído de
// panX0/panY0, panScroll leído; adjunto de refresh del escenario
// B115/B174/B185: el disparo del pull en la sonda es la evidencia
// fuerte junto al offset); (b) evento ocupado abierto y
// touchesMoved@C1=(70,165) encolado SIN entregar por EnviarToque
// moved con bucle ocupado, DENTRO del frame efectivo del switch
// añadido al fixture verificado POR OBSERVABLE (geometría leída
// del modelo: switch (20,150,102,30); C1 dentro re-derivado de
// esos campos; estado On PREVIO capturado sin manipularlo) y con
// coords != origen (dy=125>60 desde C0, declarado: ejerce la rama
// de consumo con disparo de pullrefresh por el adjunto); (c)
// cierre sin preservar ⇒ terminada con latch liberado B138 por
// camino real. MEDIDO esperado: la rama de consumo del bloque pan
// (anterior a guarda/cadena/fallback) aplica pan con C1 (dispara
// el pull una vez), cierra el pan como gesto consumido también
// para moved (panActivo=false incondicional en la rama), y la
// extracción por sel touchesEnded+coords excluyendo bypass NO
// encuentra candidato (el pendiente es moved: el ítem queda
// intacto en cola, espejo recalculado a él); retorna true sin
// iniciar evento — la cadena idle (switch/…) ni se alcanza y el
// switch NUNCA se togglea. Al drenar, el moved se entrega
// exactamente una vez por la cadena genérica con el pan ya
// cerrado por la sonda (IMP moved de VistaPrueba, endpoint con
// handler que incrementa e inicia: Δ entregados/eventos del tramo
// fijados por ejecución) SIN togglear el switch nunca (los moved
// no togglean switches: el despachador de switch solo corre para
// touchesEnded). Fixture declarado: switch añadido al fixture
// B115 por escritura directa del modelo (vista UISwitch
// (20,150,102,30) con target/acción registrados y stub ARM
// bx lr @0x7600 no ejercido: el switch ni se alcanza en la sonda
// ni al drenar) + stub Thumb bx lr 0x4770@0x7100 para el IMP
// moved de VistaPrueba (ejercido al drenar si va por la cadena
// genérica con handler, como en B174/B180: medido con pasos y
// asertado). Contraste en una frase: B174 fijó el moved sobre
// BOTÓN con pan —consumo sin extracción, drenado genérico sin
// accionar—; B185 fijó el ended sobre switch con pan
// consumido+extraído sin togglear nunca; aquí el moved sobre
// switch ni se togglea en la sonda ni al drenar, y el switch
// nunca cambia en ningún tramo del retenido.
func TestIdleMovedSwitchPanActivoB187(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)            // touchesMoved: bx lr (Thumb, ejercido solo al drenar por la cadena generica)
	m.Memoria.Escribir32(impSwitchAB93, 0xE12FFF1E) // accionA:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Switch añadido al fixture (escritura directa del modelo,
	// declarada): UISwitch (20,150,102,30) hijo de la ventana.
	const swObj = 0x4100
	m.HLE.Instancias[swObj] = "UISwitch"
	m.HLE.Instancias[0x6004] = "DelegadoSwitch"
	m.HLE.Metodos["DelegadoSwitch"] = map[string]uint32{"accionA:": impSwitchAB93}
	m.HLE.Vistas[swObj] = &VistaUI{Objeto: swObj, Clase: "UISwitch", Rect: [4]float32{20, 150, 102, 30}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SwitchTarget: 0x6004, SwitchAccion: "accionA:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, swObj)
	// Geometría/estado leídos POR OBSERVABLE del modelo:
	vsSw := m.HLE.Vistas[swObj]
	if vsSw == nil || vsSw.Clase != "UISwitch" {
		t.Fatalf("precondición vista switch=%+v, esperada UISwitch", vsSw)
	}
	if vsSw.Rect != [4]float32{20, 150, 102, 30} {
		t.Fatalf("precondición frame switch=%v, esperado (20,150,102,30)", vsSw.Rect)
	}
	if vsSw.SwitchDeshabilitado {
		t.Fatal("precondición: switch deshabilitado en el modelo, esperado habilitado")
	}
	onPrevio := vsSw.SwitchOn
	// C1=(70,165) dentro del frame leído (centro del switch).
	if !(70 >= vsSw.Rect[0] && 70 <= vsSw.Rect[0]+vsSw.Rect[2] && 165 >= vsSw.Rect[1] && 165 <= vsSw.Rect[1]+vsSw.Rect[3]) {
		t.Fatalf("precondición: C1=(70,165) fuera del frame del switch leído %v", vsSw.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, moved@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 70, 165) // moved@C1 encolado sin entregar (dy=125>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v onPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, onPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 70 || it.y != 165 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (70,165) sin bypass dentro del switch, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (70,165)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("precondición: SwitchOn pre-sonda=%v, esperado previo %v intacto", vsSw.SwitchOn, onPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, switchDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || switchDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UISwitch=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, switchDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el switch ni se alcanza. La extracción
	// touchesEnded+coords no halla candidato (pendiente moved).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, switchDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagSonda++
		}
	}
	t.Logf("tras sonda moved-switch-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d switchDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d on=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, switchDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSw.SwitchOn)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=125>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como gesto (tambien para moved)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY > offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v > previo %v: aplicar pan descendente desde el tope no sube el offset (clamp en 0 declarado)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("la sonda toggleteó el switch pese a la precedencia del bloque pan (on=%v, previo=%v): la cadena ni se alcanza", vsSw.SwitchOn, onPrevio)
	}
	if switchDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UISwitch=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", switchDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del switch), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 70 || m.colaToques[0].y != 165 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto (la extracción touchesEnded no halla candidato: el pendiente es moved)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (70,165) recalculado al moved intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el moved
	// retenido ya no tiene pan (cerrado por la sonda), así que se
	// entrega exactamente una vez por la cadena genérica con
	// handler (endpoint de enviarToqueSelector que inicia el
	// evento del IMP e incrementa ToquesEntregados sin sumar
	// EventosBucle en este tramo: dyld.go:5577-5580, medido)
	// SIN togglear el switch nunca (solo touchesEnded
	// corre el despachador de switch). El evento genérico iniciado
	// al drenar se cierra por Ejecutar con presupuesto acotado
	// (100 pasos) y, solo si no termina, por SvcEventoFin de arnés
	// rotulado como tal; si termina por Ejecutar, los pasos quedan
	// asertados a su valor medido (3).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	viaCierre := "Ejecutar-en-terminada"
	pasos := 0
	for pasos < 100 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	if m.EventoActivo {
		if pasos != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos)
		}
		t.Logf("Ejecutar no terminó el genérico moved en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado moved-switch-pan-activo: via=%s pasos=%d activo=%v cola=%d on=%v", viaCierre, pasos, m.EventoActivo, len(m.colaToques), vsSw.SwitchOn)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d, via=%s)", len(m.colaToques), m.EventoActivo, pasos, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos != 3 {
		t.Fatalf("pasos del drenado=%d, esperado exactamente 3 medidos (conteo asertado, no solo logueado)", pasos)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatal("el switch cambió al drenar el moved (on ya no es el previo): los moved no togglean switches en la entrega real")
	}
	switchDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if switchDiagTotal != 0 {
		t.Fatalf("Diag UISwitch TOTAL=%d, esperado exactamente 0 en todo el escenario (el switch nunca se toggleteó)", switchDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado exactamente 1 (endpoint genérico con handler incrementa al entregar el moved)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 0 (el endpoint genérico de enviarToqueSelector inicia sin sumar EventosBucle, dyld.go:5577-5580, medido)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado genérico)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado 0 en este contador)", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado por el consumo de la sonda (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-moved-switch-pan-activo: el bloque pan precede a la cadena, consume sin extraer el moved y dispara una vez; el drenado generico entrega una vez sin togglear nunca (via=%s)", viaCierre)
}

// TestIdleMovedSwitchOrigenPanActivoB188 (moved pendiente EN EL
// ORIGEN sobre un UISwitch con pan armado, tests-only salvo
// arreglo si el camino medido difiere): complemento en origen de
// B187 (moved sobre switch con coords!=origen: el bloque pan
// consumía sin extraer el moved, switch nunca toggled) y
// simétrico con switch de B177 (moved en el origen sobre botón:
// ni consume ni desarma en la sonda —la sub-rama de tap no desarma
// con moved por la condición de B158— y frena la guarda no-ended,
// con drenado por bloque moved sin accionar nunca el retenido).
// Secuencia real sin manipular latch/panActivo: (a)
// began@C0=(70,165) entregado directo sobre el scroll que ARMA el
// pan con origen C0 y cae ADEMÁS dentro del frame efectivo del
// switch añadido al fixture verificado POR OBSERVABLE (geometría
// leída del modelo: switch (20,150,102,30) hijo de la ventana,
// dentro del scroll (0,0,320,240) del fixture B115 —solape
// [150,180) en Y—: C0 satisface a la vez scroll y switch por
// camino real, sin bloqueo de geometría —la captura began de
// scroll precede en enviarToqueSelector y arma el pan aquí como
// en B182/B183/B186, medido—; estado On PREVIO capturado del
// modelo sin manipularlo: false; panScroll/origen leídos del
// modelo tras el armado; adjunto de refresh del escenario
// B115/B187: con coords==origen el moved no debe disparar el pull
// en ningún tramo, arranques==0 observable); (b) evento ocupado
// abierto y touchesMoved@C0 encolado SIN entregar por EnviarToque
// moved con bucle ocupado, con coords IGUALES al origen exacto
// (x/y del ítem == panX0/panY0 asertadas en pre-sonda; espejo
// sel==touchesMoved verificado); (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. MEDIDO
// esperado: la rama de consumo NO corre (coords==origen), la
// sub-rama de tap NO desarma con moved pendiente (su condición en
// esta rama: solo desarma sin pendiente o con pendiente
// touchesEnded) y la guarda no-ended retorna false antes de la
// cadena (el switch ni se alcanza): el pan SIGUE ARMADO intacto.
// Al drenar, el moved se entrega exactamente una vez por el
// bloque moved legítimo con el pan aún armado (aplica
// desplazamiento 0, no desarma, retorna antes de incrementar e
// iniciar evento: Δ0/0) SIN togglear el switch nunca en ese tramo
// (los moved no togglean switches en la entrega real). El ended
// de cierre declarado a las mismas coords C0 (tap sin
// desplazamiento desde el origen aún armado) se entrega por
// producción y SÍ togglea el switch exactamente una vez,
// atribuida solo a ese tramo de cierre (declarado con exactitud:
// no es del retenido ni de la sonda). Fixture declarado: switch
// añadido al fixture B115 por escritura directa del modelo
// (vista UISwitch (20,150,102,30) con target/acción registrados y
// stub ARM bx lr @0x7600 ejercido solo en el cierre) + stub Thumb
// bx lr 0x4770@0x7100 para el IMP moved de VistaPrueba (no
// ejercido: el drenado va por el bloque moved, que retorna antes
// del IMP, como en B158/B177). Contraste en una frase: B177 fijó
// este no-desarme con botón (moved en el origen sobre botón: ni
// consume ni desarma en la sonda, drenado por bloque moved sin
// accionar nunca el retenido); B187 fijó el moved sobre switch
// con coords!=origen (bloque pan consume sin extraer, switch nunca
// toggled); aquí el moved en el origen sobre switch ni consume ni
// desarma en la sonda, y el switch nunca se togglea en ningún
// tramo del retenido, solo en el ended de cierre declarado.
func TestIdleMovedSwitchOrigenPanActivoB188(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)            // touchesMoved: bx lr (Thumb, no ejercido: drena por bloque moved)
	m.Memoria.Escribir32(impSwitchAB93, 0xE12FFF1E) // accionA:: bx lr (ARM, solo en el cierre)
	// Switch añadido al fixture (escritura directa del modelo,
	// declarada): UISwitch (20,150,102,30) hijo de la ventana.
	const swObj = 0x4100
	m.HLE.Instancias[swObj] = "UISwitch"
	m.HLE.Instancias[0x6004] = "DelegadoSwitch"
	m.HLE.Metodos["DelegadoSwitch"] = map[string]uint32{"accionA:": impSwitchAB93}
	m.HLE.Vistas[swObj] = &VistaUI{Objeto: swObj, Clase: "UISwitch", Rect: [4]float32{20, 150, 102, 30}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SwitchTarget: 0x6004, SwitchAccion: "accionA:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, swObj)
	// Geometría/estado leídos POR OBSERVABLE del modelo:
	vsSw := m.HLE.Vistas[swObj]
	if vsSw == nil || vsSw.Clase != "UISwitch" {
		t.Fatalf("precondición vista switch=%+v, esperada UISwitch", vsSw)
	}
	if vsSw.Rect != [4]float32{20, 150, 102, 30} {
		t.Fatalf("precondición frame switch=%v, esperado (20,150,102,30)", vsSw.Rect)
	}
	if vsSw.SwitchDeshabilitado {
		t.Fatal("precondición: switch deshabilitado en el modelo, esperado habilitado")
	}
	onPrevio := vsSw.SwitchOn
	// C0=(70,165) dentro del frame del switch y del scroll leídos.
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(70 >= vsSw.Rect[0] && 70 <= vsSw.Rect[0]+vsSw.Rect[2] && 165 >= vsSw.Rect[1] && 165 <= vsSw.Rect[1]+vsSw.Rect[3]) {
		t.Fatalf("precondición: C0=(70,165) fuera del frame del switch leído %v", vsSw.Rect)
	}
	if !(70 >= scrollVista.Rect[0] && 70 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 165 >= scrollVista.Rect[1] && 165 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(70,165) fuera del frame del scroll leído %v (sin solape scroll/switch no hay origen común)", scrollVista.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 70, 165)
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("precondición: el began en C0 en el solape scroll/switch no armó el pan como en B182/B183 (panActivo=%v origen=(%v,%v)), esperado true (70,165)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, moved@C0 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 70, 165) // moved@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v onPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, onPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (70,165) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (70,165)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("precondición: SwitchOn pre-sonda=%v, esperado previo %v intacto", vsSw.SwitchOn, onPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, switchDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || switchDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UISwitch=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, switchDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: coords==origen salta la rama de
	// consumo; la sub-rama de tap NO desarma con moved
	// pendiente; la guarda no-ended retorna antes de la cadena.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, switchDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagSonda++
		}
	}
	t.Logf("tras sonda moved-switch-origen: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d switchDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d on=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, switchDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSw.SwitchOn)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh con moved en el origen, esperado false (sin desplazamiento no hay disparo)")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("la sonda desarmó o movió el pan: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0 (la sub-rama de tap no desarma con moved pendiente)", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin desplazamiento no aplica pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("la sonda toggleteó el switch pese a la guarda no-ended (on=%v, previo=%v): ni siquiera alcanza la cadena", vsSw.SwitchOn, onPrevio)
	}
	if switchDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UISwitch=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", switchDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (sin consumo en ningún bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 70 || m.colaToques[0].y != 165 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (70,165) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del moved@C0 por producción vía Ejecutar en
	// terminada: con el pan aún armado va por el bloque moved
	// legítimo (aplica desplazamiento 0, no desarma, retorna
	// antes de incrementar e iniciar: Δ0/0) SIN togglear el switch.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado moved-switch-origen: pasos=%d activo=%v cola=%d panActivo=%v on=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, vsSw.SwitchOn)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del moved incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("tras drenar el moved: panActivo=%v origen=(%v,%v), esperado sigue armado intacto (el bloque moved aplica despl0 y no desarma)", m.panActivo, m.panX0, m.panY0)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("el drenado del moved toggleteó el switch (on=%v, previo=%v), esperado intacto (los moved no togglean switches)", vsSw.SwitchOn, onPrevio)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado moved: delta ToquesEntregados=%d, esperado 0 (bloque moved retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado moved: delta EventosBucle=%d, esperado 0", delta)
	}
	switchDiagMoved := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagMoved++
		}
	}
	if switchDiagMoved != 0 {
		t.Fatalf("Diag UISwitch tras drenar el moved=%d, esperado 0 (el moved no togglea el switch)", switchDiagMoved)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0 (tap sin desplazamiento
	// desde el origen aún armado). En la entrega real el switch SÍ
	// corre para touchesEnded: se togglea exactamente una vez,
	// atribuida solo a este tramo de cierre. El evento de la
	// acción se cierra por Ejecutar con presupuesto acotado
	// (100 pasos) y, solo si no termina, por SvcEventoFin de arnés
	// rotulado como tal; si termina por Ejecutar, los pasos quedan
	// asertados a su valor medido (2).
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 70, 165)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó la acción del switch en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	t.Logf("cierre ended-moved-switch-origen: via=%s pasos=%d activo=%v panActivo=%v on=%v", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsSw.SwitchOn)
	if m.EventoActivo {
		t.Fatalf("el evento de la acción del switch no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos (conteo asertado, no solo logueado)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C0)")
	}
	if vsSw.SwitchOn == onPrevio {
		t.Fatal("el switch no se toggleteó al cierre (on sigue previo): la vía de envío real no lo accionó exactamente una vez")
	}
	switchDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if switchDiagTotal != 1 {
		t.Fatalf("Diag UISwitch TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del moved togglearon el switch)", switchDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado moved 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el switch incrementa al iniciar la acción)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de switch retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único toggle es el del switch al cierre)", m.Mensajes)
	}
	t.Logf("idle-moved-switch-origen: ni consume ni desarma en la sonda; el moved aplica despl0 al drenar sin togglear y el ended de cierre togglea el switch una sola vez (via=%s)", viaCierre)
}

// TestIdleBeganSwitchPanActivoB189 (guarda solo-began con began
// pendiente sobre un UISwitch y pan armado, coords != origen,
// tests-only salvo arreglo si la guarda medida difiere):
// complemento con switch de B176 (began sobre botón con pan: la
// guarda frenaba antes del bloque pan y el drenado rearme en C1
// sin accionar nunca el retenido) y simétrico con began de
// B185/B187 (ended/moved sobre switch con pan: el bloque pan
// consumía sin togglear nunca). Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(160,40) entregado directo sobre
// el scroll que ARMA el pan (origen leído de panX0/panY0,
// panScroll leído; adjunto de refresh del escenario B115: con
// dy>umbral la sonda NO debe disparar el pull —arranques==0 con
// adjunto es observable y reforza que la guarda frena antes del
// bloque pan—); (b) evento ocupado abierto y segundo
// touchesBegan@C1=(70,165) encolado SIN entregar por EnviarToque
// began con bucle ocupado, DENTRO del frame efectivo del switch
// añadido al fixture verificado POR OBSERVABLE (geometría leída
// del modelo: switch (20,150,102,30); C1 dentro re-derivado de
// esos campos; estado On PREVIO capturado sin manipularlo) y con
// coords != origen (dy=125>60 desde C0, declarado); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la GUARDA SOLO-BEGAN retorna false antes
// del bloque pan (verificada por lectura en esta rama tras el
// guard B143 y antes del bloque pan: dyld.go:7516-7518): el pan
// SIGUE ARMADO con origen C0 intacto pese a dy>umbral con
// adjunto, y el switch nunca se togglea. Al drenar, el began
// retenido se entrega exactamente una vez y REARMA el pan con
// origen C1 (la captura began resetea el pan anterior sin aplicar
// pan ni disparar, retorna antes de incrementar e iniciar:
// Δ0/0) SIN togglear el switch nunca en ese tramo. El ended de
// cierre declarado a las mismas coords C1 (tap sin desplazamiento
// desde el origen rearmado) se entrega por producción y SÍ
// togglea el switch exactamente una vez, atribuida solo a ese
// tramo de cierre. Fixture declarado: switch añadido al fixture
// B115 por escritura directa del modelo (vista UISwitch
// (20,150,102,30) con target/acción registrados y stub ARM
// bx lr @0x7600 no ejercido en sonda ni en el drenado del began:
// la captura began retorna antes del IMP del switch, como en
// B176; ejercido solo en el cierre). Contraste en una frase: B176
// fijó esta guarda con botón (coords!=origen: frena antes del
// bloque pan, rearme en C1 al drenar sin accionar nunca el
// retenido); B187 fijó el moved sobre switch con pan (bloque pan
// consume sin extraer, switch nunca toggled); aquí el began sobre
// switch ni siquiera alcanza el bloque pan en la sonda y el
// switch nunca se togglea en ningún tramo del retenido, solo en
// el ended de cierre declarado.
func TestIdleBeganSwitchPanActivoB189(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(impSwitchAB93, 0xE12FFF1E) // accionA:: bx lr (ARM, solo en el cierre)
	// Switch añadido al fixture (escritura directa del modelo,
	// declarada): UISwitch (20,150,102,30) hijo de la ventana.
	const swObj = 0x4100
	m.HLE.Instancias[swObj] = "UISwitch"
	m.HLE.Instancias[0x6004] = "DelegadoSwitch"
	m.HLE.Metodos["DelegadoSwitch"] = map[string]uint32{"accionA:": impSwitchAB93}
	m.HLE.Vistas[swObj] = &VistaUI{Objeto: swObj, Clase: "UISwitch", Rect: [4]float32{20, 150, 102, 30}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SwitchTarget: 0x6004, SwitchAccion: "accionA:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, swObj)
	// Geometría/estado leídos POR OBSERVABLE del modelo:
	vsSw := m.HLE.Vistas[swObj]
	if vsSw == nil || vsSw.Clase != "UISwitch" {
		t.Fatalf("precondición vista switch=%+v, esperada UISwitch", vsSw)
	}
	if vsSw.Rect != [4]float32{20, 150, 102, 30} {
		t.Fatalf("precondición frame switch=%v, esperado (20,150,102,30)", vsSw.Rect)
	}
	if vsSw.SwitchDeshabilitado {
		t.Fatal("precondición: switch deshabilitado en el modelo, esperado habilitado")
	}
	onPrevio := vsSw.SwitchOn
	// C1=(70,165) dentro del frame leído (centro del switch).
	if !(70 >= vsSw.Rect[0] && 70 <= vsSw.Rect[0]+vsSw.Rect[2] && 165 >= vsSw.Rect[1] && 165 <= vsSw.Rect[1]+vsSw.Rect[3]) {
		t.Fatalf("precondición: C1=(70,165) fuera del frame del switch leído %v", vsSw.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C1 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 70, 165) // segundo began@C1 encolado sin entregar (dy=125>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v onPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, onPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 70 || it.y != 165 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (70,165) sin bypass dentro del switch, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (70,165)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("precondición: SwitchOn pre-sonda=%v, esperado previo %v intacto", vsSw.SwitchOn, onPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, switchDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || switchDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UISwitch=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, switchDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan pese a dy>umbral con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, switchDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagSonda++
		}
	}
	t.Logf("tras sonda began-switch: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d switchDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d on=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, switchDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSw.SwitchOn)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began (dy=125>60 con adjunto), esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("la sonda toggleteó el switch pese a la guarda solo-began (on=%v, previo=%v): ni siquiera alcanza el bloque pan ni la cadena", vsSw.SwitchOn, onPrevio)
	}
	if switchDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UISwitch=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", switchDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 70 || m.colaToques[0].y != 165 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (70,165) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C1 por producción vía Ejecutar en
	// terminada: la captura began REARMA el pan con origen C1
	// (resetea el anterior sin aplicar pan ni disparar, retorna
	// antes de incrementar e iniciar: Δ0/0) SIN togglear el switch.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-switch: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) on=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsSw.SwitchOn)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado rearmado en C1 (70,165) por la captura began", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panScroll=0x%X, esperado scroll del fixture 0x%X (rearme sobre el mismo scroll)", m.panScroll, scroll)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("el drenado del began toggleteó el switch (on=%v, previo=%v), esperado intacto (los began no togglean switches)", vsSw.SwitchOn, onPrevio)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	switchDiagBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagBegan++
		}
	}
	if switchDiagBegan != 0 {
		t.Fatalf("Diag UISwitch tras drenar el began=%d, esperado 0 (el began no togglea el switch)", switchDiagBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C1 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real el switch SÍ
	// corre para touchesEnded: se togglea exactamente una vez,
	// atribuida solo a este tramo de cierre. El evento de la
	// acción se cierra por Ejecutar con presupuesto acotado
	// (100 pasos), SIN fallback de arnés en este pin: si no
	// termina por Ejecutar, el test falla (vía y pasos asertados
	// a su valor medido: 2).
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 70, 165)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	t.Logf("cierre ended-began-switch: via=%s pasos=%d activo=%v panActivo=%v on=%v", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsSw.SwitchOn)
	if m.EventoActivo {
		t.Fatalf("el evento de la acción del switch no terminó por Ejecutar en %d pasos (sin fallback de arnés en este pin)", pasos2)
	}
	if pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos (conteo asertado, no solo logueado)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C1 rearmado)")
	}
	if vsSw.SwitchOn == onPrevio {
		t.Fatal("el switch no se toggleteó al cierre (on sigue previo): la vía de envío real no lo accionó exactamente una vez")
	}
	switchDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if switchDiagTotal != 1 {
		t.Fatalf("Diag UISwitch TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began togglearon el switch)", switchDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el switch incrementa al iniciar la acción)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de switch retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único toggle es el del switch al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-switch: la guarda solo-began frena la sonda antes del bloque pan; el drenado rearme en C1 sin togglear y el ended de cierre togglea el switch una sola vez (via=%s)", viaCierre)
}

// TestIdleBeganSwitchOrigenPanActivoB190 (guarda solo-began con
// began pendiente EN EL ORIGEN sobre un UISwitch y pan armado,
// tests-only salvo arreglo si la guarda medida difiere):
// complemento en origen de B189 (began sobre switch con
// coords!=origen: la guarda frenaba antes del bloque pan y el
// drenado rearme en C1 sin togglear nunca el retenido) y
// simétrico con switch de B178 (began en el origen sobre botón:
// guarda anterior al bloque pan, rearme con el mismo origen al
// drenar sin accionar nunca el retenido). Secuencia real sin
// manipular latch/panActivo: (a) began@C0=(70,165) entregado
// directo sobre el scroll que ARMA el pan con origen C0 y cae
// ADEMÁS dentro del frame efectivo del switch añadido al fixture
// verificado POR OBSERVABLE (geometría leída del modelo: switch
// (20,150,102,30) hijo de la ventana dentro del scroll
// (0,0,320,240) del fixture B115 —solape [150,180) en Y—: C0
// satisface a la vez scroll y switch por camino real, sin
// bloqueo de geometría —la captura began de scroll precede en
// enviarToqueSelector y arma el pan aquí como en B182/B183/B186/
// B189, medido—; estado On PREVIO capturado del modelo sin
// manipularlo: false; panScroll/origen leídos del modelo tras el
// armado; adjunto de refresh del escenario B115: con
// coords==origen la guarda no debe disparar el pull en ningún
// tramo); (b) evento ocupado abierto y segundo
// touchesBegan@C0 encolado SIN entregar por EnviarToque began
// con bucle ocupado, con coords IGUALES al origen exacto (x/y
// del ítem == panX0/panY0 asertadas en pre-sonda; espejo
// sel==touchesBegan verificado); (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. MEDIDO
// esperado: la GUARDA SOLO-BEGAN retorna false antes del bloque
// pan (verificada por lectura en esta rama tras el guard B143 y
// antes del bloque pan: dyld.go:7516-7518): el pan SIGUE ARMADO
// con origen C0 intacto, y el switch nunca se togglea. Al drenar,
// el began retenido se entrega exactamente una vez y REARMA el
// pan con el MISMO origen C0 (la captura began resetea el pan
// anterior sin aplicar pan ni disparar, retorna antes de
// incrementar e iniciar: Δ0/0) SIN togglear el switch nunca en
// ese tramo. El ended de cierre declarado a las mismas coords
// C0 (tap sin desplazamiento desde el origen rearmado) se
// entrega por producción y SÍ togglea el switch exactamente una
// vez, atribuida solo a ese tramo de cierre. Fixture declarado:
// switch añadido al fixture B115 por escritura directa del
// modelo (vista UISwitch (20,150,102,30) con target/acción
// registrados y stub ARM bx lr @0x7600 no ejercido en sonda ni
// en el drenado del began —la captura began retorna antes del
// IMP del switch, como en B176/B178/B189—; ejercido solo en el
// cierre). Cierre de la acción: por Ejecutar en terminada SIN
// rama fallback de arnés en el código (condición aplicada en
// destino a B189): la aserción de pasos es incondicional
// (pasos==2 medido, Fatal si difiere). Contraste en una frase:
// B178 fijó esta guarda en el origen con botón (sonda sin
// consumo, rearme con el mismo origen al drenar sin accionar
// nunca el retenido); B189 fijó el began sobre switch con
// coords!=origen (guarda anterior al bloque pan, rearme en C1 al
// drenar sin togglear nunca el retenido); aquí el began en el
// origen sobre switch ni siquiera alcanza el bloque pan en la
// sonda y el switch nunca se togglea en ningún tramo del
// retenido, solo en el ended de cierre declarado. Nota de
// no-discriminación (crítico B190): con coords==origen, aun
// sin la guarda solo-began la sub-rama de tap (B158) + guarda
// no-ended darían los mismos observables; la atribución a la
// guarda vale por lectura del orden (7516 precede a 7519), y
// la discriminación diferencial la fijó B189 con coords!=origen.
func TestIdleBeganSwitchOrigenPanActivoB190(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(impSwitchAB93, 0xE12FFF1E) // accionA:: bx lr (ARM, solo en el cierre)
	// Switch añadido al fixture (escritura directa del modelo,
	// declarada): UISwitch (20,150,102,30) hijo de la ventana.
	const swObj = 0x4100
	m.HLE.Instancias[swObj] = "UISwitch"
	m.HLE.Instancias[0x6004] = "DelegadoSwitch"
	m.HLE.Metodos["DelegadoSwitch"] = map[string]uint32{"accionA:": impSwitchAB93}
	m.HLE.Vistas[swObj] = &VistaUI{Objeto: swObj, Clase: "UISwitch", Rect: [4]float32{20, 150, 102, 30}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SwitchTarget: 0x6004, SwitchAccion: "accionA:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, swObj)
	// Geometría/estado leídos POR OBSERVABLE del modelo:
	vsSw := m.HLE.Vistas[swObj]
	if vsSw == nil || vsSw.Clase != "UISwitch" {
		t.Fatalf("precondición vista switch=%+v, esperada UISwitch", vsSw)
	}
	if vsSw.Rect != [4]float32{20, 150, 102, 30} {
		t.Fatalf("precondición frame switch=%v, esperado (20,150,102,30)", vsSw.Rect)
	}
	if vsSw.SwitchDeshabilitado {
		t.Fatal("precondición: switch deshabilitado en el modelo, esperado habilitado")
	}
	onPrevio := vsSw.SwitchOn
	// C0=(70,165) dentro del frame del switch y del scroll leídos.
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(70 >= vsSw.Rect[0] && 70 <= vsSw.Rect[0]+vsSw.Rect[2] && 165 >= vsSw.Rect[1] && 165 <= vsSw.Rect[1]+vsSw.Rect[3]) {
		t.Fatalf("precondición: C0=(70,165) fuera del frame del switch leído %v", vsSw.Rect)
	}
	if !(70 >= scrollVista.Rect[0] && 70 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 165 >= scrollVista.Rect[1] && 165 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(70,165) fuera del frame del scroll leído %v (sin solape scroll/switch no hay origen común)", scrollVista.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 70, 165)
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("precondición: el began en C0 en el solape scroll/switch no armó el pan como en B182/B183 (panActivo=%v origen=(%v,%v)), esperado true (70,165)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C0 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 70, 165) // segundo began@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v onPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, onPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (70,165) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (70,165)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("precondición: SwitchOn pre-sonda=%v, esperado previo %v intacto", vsSw.SwitchOn, onPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, switchDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || switchDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UISwitch=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, switchDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan (coords==origen es irrelevante aquí: la
	// guarda precede a toda rama del bloque pan).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, switchDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagSonda++
		}
	}
	t.Logf("tras sonda began-switch-origen: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d switchDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d on=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, switchDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSw.SwitchOn)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began, esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("la sonda toggleteó el switch pese a la guarda solo-began (on=%v, previo=%v): ni siquiera alcanza el bloque pan ni la cadena", vsSw.SwitchOn, onPrevio)
	}
	if switchDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UISwitch=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", switchDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 70 || m.colaToques[0].y != 165 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 70 || m.colaToqueY != 165 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (70,165) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C0 por producción vía Ejecutar en
	// terminada: la captura began REARMA el pan con el MISMO
	// origen C0 (resetea el anterior sin aplicar pan ni
	// disparar, retorna antes de incrementar e iniciar: Δ0/0)
	// SIN togglear el switch nunca en ese tramo.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-switch-origen: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) on=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsSw.SwitchOn)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 70 || m.panY0 != 165 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado rearmado con el MISMO origen C0 (70,165) por la captura began", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panScroll=0x%X, esperado scroll del fixture 0x%X (rearme sobre el mismo scroll)", m.panScroll, scroll)
	}
	if vsSw.SwitchOn != onPrevio {
		t.Fatalf("el drenado del began toggleteó el switch (on=%v, previo=%v), esperado intacto (los began no togglean switches)", vsSw.SwitchOn, onPrevio)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	switchDiagBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagBegan++
		}
	}
	if switchDiagBegan != 0 {
		t.Fatalf("Diag UISwitch tras drenar el began=%d, esperado 0 (el began no togglea el switch)", switchDiagBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real el switch SÍ
	// corre para touchesEnded: se togglea exactamente una vez,
	// atribuida solo a este tramo de cierre. Cierre del evento de
	// la acción: SOLO Ejecutar en terminada, sin rama fallback de
	// arnés en el código (condición de destino en B189): los
	// pasos quedan asertados de forma incondicional a su valor
	// medido (2).
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 70, 165)
	pasos2 := 0
	for pasos2 < 200000 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	t.Logf("cierre ended-began-switch-origen: via=Ejecutar-en-terminada pasos=%d activo=%v panActivo=%v on=%v", pasos2, m.EventoActivo, m.panActivo, vsSw.SwitchOn)
	if m.EventoActivo {
		t.Fatalf("el evento de la acción del switch no terminó por Ejecutar (pasos=%d)", pasos2)
	}
	if pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos (conteo asertado incondicional, sin fallback de arnés)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C0 rearmado)")
	}
	if vsSw.SwitchOn == onPrevio {
		t.Fatal("el switch no se toggleteó al cierre (on sigue previo): la vía de envío real no lo accionó exactamente una vez")
	}
	switchDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISwitch 0x") {
			switchDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if switchDiagTotal != 1 {
		t.Fatalf("Diag UISwitch TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began togglearon el switch)", switchDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el switch incrementa al iniciar la acción)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de switch retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único toggle es el del switch al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-switch-origen: la guarda solo-began frena la sonda antes del bloque pan; el drenado rearme con el mismo C0 sin togglear y el ended de cierre togglea el switch una sola vez (via=Ejecutar-en-terminada, pasos=2)")
}

// TestIdleEndedTablaPanActivoB191 (precedencia del bloque pan
// con ended pendiente sobre una fila de UITableView y pan
// armado, coords != origen, tests-only salvo arreglo si la
// precedencia medida difiere): complemento con tabla de B173
// (botón) y B179 (tab). Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(160,40) entregado directo sobre el
// scroll que ARMA el pan (origen leído de panX0/panY0);
// adjunto de refresh del escenario B115/B173/B179 (el disparo
// del pull en la sonda es la evidencia fuerte junto al offset);
// (b) evento ocupado abierto y touchesEnded@C1=(160,216)
// encolado SIN entregar por EnviarToque ended con bucle
// ocupado, DENTRO de la fila destino de la UITableView añadida
// al fixture verificado POR OBSERVABLE (geometría leída del
// modelo: tabla (0,150,320,200) con 3 filas de altoFilaTabla=44
// en sección simple sin cabecera; fila destino re-derivada por
// la regla de esta rama (y-effY)/altoFila == 1; selección previa
// capturada sin manipularla: sec=-1, fila=-1) y con coords !=
// origen (dy=176>60 desde C0, declarado: ejerce la rama de
// consumo con disparo de pullrefresh por el adjunto como
// evidencia fuerte); (c) cierre sin preservar ⇒ terminada con
// latch liberado B138 por camino real. MEDIDO esperado: la rama
// de consumo del bloque pan (anterior a guarda/cadena/fallback)
// aplica pan con C1 (dispara el pull una vez), cierra el pan
// como ended consumido, EXTRAE el ended por sel+coords (B138)
// y retorna true sin iniciar evento — la cadena idle (tabla/…)
// ni se alcanza y la fila NUNCA se selecciona en todo el
// escenario. Fixture declarado: tabla añadida al fixture B115
// por escritura directa del modelo (vista UITableView
// (0,150,320,200) con 3 filas y delegate registrado con stub
// ARM bx lr @0x7200 no ejercido: el delegate ni se inicia en la
// sonda ni al drenar —el ítem ya extraído—). Contraste en una
// frase: B163 fijó este mismo ended-sobre-tabla SIN pan
// consumido por la cadena (selección una vez vía
// despacharTablaUIKit + extracción tras consumo); B173/B179
// fijaron la precedencia para botón/tab (bloque pan
// consume+extrae sin accionar/seleccionar nunca); aquí el único
// cambio de estado es panActivo=true con coords!=origen y el
// consumidor pasa a ser el bloque pan, anterior en la ruta a
// guarda solo-began/cadena/fallback, sin seleccionar nunca la
// fila.
func TestIdleEndedTablaPanActivoB191(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tableView:didSelectRowAtIndexPath:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Tabla añadida al fixture (escritura directa del modelo,
	// declarada): UITableView (0,150,320,200) con 3 filas.
	const tablaObj = 0x4500
	m.HLE.Instancias[tablaObj] = "UITableView"
	m.HLE.Instancias[0x6004] = "DelegadoTabla"
	m.HLE.Metodos["DelegadoTabla"] = map[string]uint32{"tableView:didSelectRowAtIndexPath:": 0x7200}
	m.HLE.Vistas[tablaObj] = &VistaUI{Objeto: tablaObj, Clase: "UITableView", Rect: [4]float32{0, 150, 320, 200}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TablaFilas: []string{"Uno", "Dos", "Tres"}, TablaSelFila: -1, TablaSelSec: -1, TablaDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tablaObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsTabla := m.HLE.Vistas[tablaObj]
	if vsTabla == nil || vsTabla.Clase != "UITableView" || len(vsTabla.TablaFilas) != 3 {
		t.Fatalf("precondición vista tabla=%+v, esperada UITableView con 3 filas", vsTabla)
	}
	if vsTabla.Rect != [4]float32{0, 150, 320, 200} {
		t.Fatalf("precondición frame tabla=%v, esperado (0,150,320,200)", vsTabla.Rect)
	}
	if vsTabla.TablaSelSec != -1 || vsTabla.TablaSelFila != -1 {
		t.Fatalf("precondición selección tabla=(%d,%d), esperado (-1,-1) capturada sin manipular", vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	}
	selSecPrevia, selFilaPrevia := vsTabla.TablaSelSec, vsTabla.TablaSelFila
	// C1=(160,216): dentro del frame leído y en la fila destino
	// re-derivada por la regla de esta rama (sección simple sin
	// cabecera: fila=(y-effY)/altoFilaTabla).
	effY := vsTabla.Rect[1]
	filaDestino := int((216 - effY) / float32(altoFilaTabla))
	if !(160 >= vsTabla.Rect[0] && 160 <= vsTabla.Rect[0]+vsTabla.Rect[2] && 216 >= vsTabla.Rect[1] && 216 <= vsTabla.Rect[1]+vsTabla.Rect[3]) {
		t.Fatalf("precondición: C1=(160,216) fuera del frame de la tabla leído %v", vsTabla.Rect)
	}
	if filaDestino != 1 {
		t.Fatalf("precondición: fila destino re-derivada=%d, esperado 1 con altoFilaTabla=%d", filaDestino, altoFilaTabla)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, ended@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 216) // ended@C1 encolado sin entregar (dy=176>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selSecPrevia, selFilaPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 216 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (160,216) sin bypass dentro de la fila destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (160,216)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("precondición: selección pre-sonda=(%d,%d), esperado previo (%d,%d) intacto", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tablaDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tablaDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UITableView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tablaDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; la tabla ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tablaDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagSonda++
		}
	}
	t.Logf("tras sonda tabla-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d tablaDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=(%d,%d)",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tablaDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=176>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como ended")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY > offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v > previo %v: aplicar pan descendente desde el tope no sube el offset (clamp en 0 declarado)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("la sonda seleccionó la fila pese a la precedencia del bloque pan (sel=(%d,%d), previa=(%d,%d)): la cadena ni se alcanza", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if tablaDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UITableView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", tablaDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (delegate de la tabla), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: la rama de consumo extrae el ended por sel+coords (B138)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Cierre por producción vía Ejecutar en terminada: no queda
	// nada en cola ni evento iniciado por la sonda, así que el
	// bucle sale en 0 pasos ASERTADOS sin afirmar drenado alguno
	// sobre un evento inexistente; la tabla nunca selecciona.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre tabla-pan-activo: pasos=%d activo=%v cola=%d sel=(%d,%d)", pasos, m.EventoActivo, len(m.colaToques), vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if pasos != 0 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 0 medidos (conteo asertado, no solo logueado: nada en cola ni evento iniciado)", pasos)
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("la selección de la tabla cambió al cerrar (sel=(%d,%d), previa=(%d,%d)), esperado intacto en todo el escenario", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	tablaDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tablaDiagTotal != 0 {
		t.Fatalf("Diag UITableView TOTAL=%d, esperado exactamente 0 en todo el escenario (la fila nunca se seleccionó)", tablaDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-tabla-pan-activo: el bloque pan precede a la cadena, consume+extrae y dispara una vez; la tabla nunca selecciona la fila")
}

// TestIdleMovedTablaPanActivoB192 (precedencia del bloque pan
// con moved pendiente sobre una fila de UITableView y pan
// armado, coords != origen, tests-only salvo arreglo si la
// precedencia medida difiere): complemento con tabla de B174
// (moved sobre botón con pan: el bloque pan consumía sin
// extraer el moved, drenado genérico sin accionar) y B180
// (moved sobre tab con pan: consume sin extraer, tab nunca
// seleccionada). Secuencia real sin manipular latch/panActivo:
// (a) began@C0=(160,40) entregado directo sobre el scroll que
// ARMA el pan (origen leído de panX0/panY0, panScroll leído;
// adjunto de refresh del escenario B115/B174/B180/B191: el
// disparo del pull en la sonda es la evidencia fuerte junto al
// offset); (b) evento ocupado abierto y touchesMoved@C1=
// (160,216) encolado SIN entregar por EnviarToque moved con
// bucle ocupado, DENTRO de la fila destino de la UITableView
// añadida al fixture verificado POR OBSERVABLE (geometría leída
// del modelo: tabla (0,150,320,200) con 3 filas de
// altoFilaTabla=44 en sección simple sin cabecera; fila destino
// re-derivada por la regla de esta rama (y-effY)/altoFila == 1;
// selección previa capturada sin manipularla: sec=-1, fila=-1)
// y con coords != origen (dy=176>60 desde C0, declarado: ejerce
// la rama de consumo con disparo de pullrefresh por el adjunto);
// (c) cierre sin preservar ⇒ terminada con latch liberado B138
// por camino real. MEDIDO esperado: la rama de consumo del
// bloque pan (anterior a guarda/cadena/fallback) aplica pan con
// C1 (dispara el pull una vez), cierra el pan como gesto
// consumido también para moved (panActivo=false incondicional
// en la rama), y la extracción por sel touchesEnded+coords
// excluyendo bypass NO encuentra candidato (el pendiente es
// moved: el ítem queda intacto en cola, espejo recalculado a
// él); retorna true sin iniciar evento — la cadena idle
// (tabla/…) ni se alcanza y la fila NUNCA se selecciona. Al
// drenar, el moved se entrega exactamente una vez por la
// cadena genérica con el pan ya cerrado por la sonda (IMP
// moved de VistaPrueba, endpoint con handler que incrementa
// ToquesEntregados sin sumar EventosBucle en este tramo,
// dyld.go:5498-5501) SIN seleccionar la fila nunca (los moved
// no seleccionan filas: el despachador de tabla solo corre para
// touchesEnded). Sin ended de cierre afirmado en este escenario
// (como en B174/B180/B187): la secuencia termina con el drenado
// del moved —cola vacía, selección intacta—; ningún tramo
// selecciona la fila de principio a fin. Fixture declarado:
// tabla añadida al fixture B115 por escritura directa del
// modelo con objeto libre 0x4500 (distinto del 0x4300 del
// scroll del fixture B27, como en B191) + stubs: Thumb bx lr
// 0x4770@0x7100 para el IMP moved de VistaPrueba (ejercido al
// drenar por la cadena genérica con handler, como en
// B174/B180/B187) y ARM bx lr @0x7200 para el delegate de la
// tabla (no ejercido: ni la sonda ni el drenado lo inician).
// Cierre del evento genérico: SOLO Ejecutar en terminada, sin
// rama fallback de arnés en el código (condición de destino en
// B189): aserción de pasos incondicional (pasos==3 medido,
// Fatal si difiere). Contraste en una frase: B174 fijó el moved
// sobre BOTÓN con pan (consumo sin extracción, drenado genérico
// sin accionar); B191 fijó el ended sobre TABLA con pan
// consumido+extraído sin seleccionar nunca; aquí el moved sobre
// tabla ni se selecciona en la sonda ni al drenar, y la tabla
// nunca cambia en ningún tramo del retenido.
func TestIdleMovedTablaPanActivoB192(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb, ejercido solo al drenar por la cadena generica)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tableView:didSelectRowAtIndexPath:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Tabla añadida al fixture (escritura directa del modelo,
	// declarada): UITableView (0,150,320,200) con 3 filas.
	const tablaObj = 0x4500
	m.HLE.Instancias[tablaObj] = "UITableView"
	m.HLE.Instancias[0x6004] = "DelegadoTabla"
	m.HLE.Metodos["DelegadoTabla"] = map[string]uint32{"tableView:didSelectRowAtIndexPath:": 0x7200}
	m.HLE.Vistas[tablaObj] = &VistaUI{Objeto: tablaObj, Clase: "UITableView", Rect: [4]float32{0, 150, 320, 200}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TablaFilas: []string{"Uno", "Dos", "Tres"}, TablaSelFila: -1, TablaSelSec: -1, TablaDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tablaObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsTabla := m.HLE.Vistas[tablaObj]
	if vsTabla == nil || vsTabla.Clase != "UITableView" || len(vsTabla.TablaFilas) != 3 {
		t.Fatalf("precondición vista tabla=%+v, esperada UITableView con 3 filas", vsTabla)
	}
	if vsTabla.Rect != [4]float32{0, 150, 320, 200} {
		t.Fatalf("precondición frame tabla=%v, esperado (0,150,320,200)", vsTabla.Rect)
	}
	if vsTabla.TablaSelSec != -1 || vsTabla.TablaSelFila != -1 {
		t.Fatalf("precondición selección tabla=(%d,%d), esperado (-1,-1) capturada sin manipular", vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	}
	selSecPrevia, selFilaPrevia := vsTabla.TablaSelSec, vsTabla.TablaSelFila
	// C1=(160,216): dentro del frame leído y en la fila destino
	// re-derivada por la regla de esta rama (sección simple sin
	// cabecera: fila=(y-effY)/altoFilaTabla).
	effY := vsTabla.Rect[1]
	filaDestino := int((216 - effY) / float32(altoFilaTabla))
	if !(160 >= vsTabla.Rect[0] && 160 <= vsTabla.Rect[0]+vsTabla.Rect[2] && 216 >= vsTabla.Rect[1] && 216 <= vsTabla.Rect[1]+vsTabla.Rect[3]) {
		t.Fatalf("precondición: C1=(160,216) fuera del frame de la tabla leído %v", vsTabla.Rect)
	}
	if filaDestino != 1 {
		t.Fatalf("precondición: fila destino re-derivada=%d, esperado 1 con altoFilaTabla=%d", filaDestino, altoFilaTabla)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, moved@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 216) // moved@C1 encolado sin entregar (dy=176>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selSecPrevia, selFilaPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 216 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,216) sin bypass dentro de la fila destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,216)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("precondición: selección pre-sonda=(%d,%d), esperado previo (%d,%d) intacto", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tablaDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tablaDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UITableView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tablaDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; la tabla ni se alcanza. La extracción
	// touchesEnded+coords no halla candidato (pendiente moved).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tablaDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagSonda++
		}
	}
	t.Logf("tras sonda moved-tabla-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d tablaDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=(%d,%d)",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tablaDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=176>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como gesto (tambien para moved)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY > offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v > previo %v: aplicar pan descendente desde el tope no sube el offset (clamp en 0 declarado)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("la sonda seleccionó la fila pese a la precedencia del bloque pan (sel=(%d,%d), previa=(%d,%d)): la cadena ni se alcanza", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if tablaDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UITableView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", tablaDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (delegate de la tabla), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 216 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto (la extracción touchesEnded no halla candidato: el pendiente es moved)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,216) recalculado al moved intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el moved
	// retenido ya no tiene pan (cerrado por la sonda), así que se
	// entrega exactamente una vez por la cadena genérica con
	// handler (endpoint de enviarToqueSelector que inicia el
	// evento del IMP e incrementa ToquesEntregados sin sumar
	// EventosBucle en este tramo: dyld.go:5498-5501, medido en
	// B187) SIN seleccionar la fila nunca (solo touchesEnded
	// corre el despachador de tabla). Sin rama fallback de arnés
	// en el código: el evento genérico se cierra SOLO por
	// Ejecutar y los pasos quedan asertados de forma
	// incondicional a su valor medido (3).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado moved-tabla-pan-activo: via=Ejecutar-en-terminada pasos=%d activo=%v cola=%d sel=(%d,%d)", pasos, m.EventoActivo, len(m.colaToques), vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if pasos != 3 {
		t.Fatalf("pasos del drenado=%d, esperado exactamente 3 medidos (conteo asertado incondicional, sin fallback de arnés)", pasos)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("el drenado del moved seleccionó la fila (sel=(%d,%d), previa=(%d,%d)), esperado intacto (los moved no seleccionan filas)", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	tablaDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tablaDiagTotal != 0 {
		t.Fatalf("Diag UITableView TOTAL=%d, esperado exactamente 0 en todo el escenario (la fila nunca se seleccionó)", tablaDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado exactamente 1 (endpoint genérico con handler incrementa al entregar el moved)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 0 (el endpoint genérico de enviarToqueSelector inicia sin sumar EventosBucle, dyld.go:5498-5501, medido)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado genérico)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado 0 en este contador)", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado por el consumo de la sonda (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-moved-tabla-pan-activo: el bloque pan precede a la cadena, consume sin extraer el moved y dispara una vez; el drenado generico entrega una vez sin seleccionar nunca (via=Ejecutar-en-terminada, pasos=3)")
}

// TestIdleBeganTablaPanActivoB193 (guarda solo-began con began
// pendiente sobre una fila de UITableView y pan armado,
// coords != origen, tests-only salvo arreglo si la guarda o la
// vía medidas difieren): complemento con tabla de B176 (began
// sobre botón con pan: guarda anterior al bloque pan, rearme en
// C1 al drenar sin accionar nunca el retenido) y B181 (began
// sobre tab con pan). Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(160,40) entregado directo sobre el
// scroll que ARMA el pan (origen leído de panX0/panY0,
// panScroll leído; adjunto de refresh del escenario B115: con
// dy>umbral la sonda NO debe disparar el pull —arranques==0 con
// adjunto es observable y refuerza que la guarda frena antes del
// bloque pan—); (b) evento ocupado abierto y segundo
// touchesBegan@C1=(160,216) encolado SIN entregar por
// EnviarToque began con bucle ocupado, DENTRO de la fila destino
// de la UITableView añadida al fixture verificado POR OBSERVABLE
// (geometría leída del modelo: tabla (0,150,320,200) con 3 filas
// de altoFilaTabla=44 en sección simple sin cabecera; fila
// destino re-derivada por la regla de esta rama (y-effY)/altoFila
// == 1; selección previa capturada sin manipularla: sec=-1,
// fila=-1) y con coords != origen (dy=176>60 desde C0,
// declarado); (c) cierre sin preservar ⇒ terminada con latch
// liberado B138 por camino real. MEDIDO esperado: la GUARDA
// SOLO-BEGAN retorna false antes del bloque pan (verificada por
// lectura en esta rama tras el guard B143 y antes del bloque
// pan: dyld.go:7516-7518): el pan SIGUE ARMADO con origen C0
// intacto pese a dy>umbral con adjunto, y la fila nunca se
// selecciona. Al drenar, el began retenido se entrega
// exactamente una vez y REARMA el pan con origen C1 (la captura
// began resetea el pan anterior sin aplicar pan ni disparar,
// retorna antes de incrementar e iniciar: Δ0/0) SIN seleccionar
// la fila nunca en ese tramo. El ended de cierre declarado a
// las mismas coords C1 (tap sin desplazamiento desde el origen
// rearmado) se entrega por producción y SÍ selecciona la fila
// destino exactamente una vez, atribuida solo a ese tramo de
// cierre. Fixture declarado: tabla añadida al fixture B115 por
// escritura directa del modelo con objeto libre 0x4500
// (distinto del 0x4300 del scroll del fixture B27, como en
// B191/B192) + stub ARM bx lr @0x7200 para el delegate de la
// tabla (no ejercido en sonda ni en el drenado del began: la
// captura began retorna antes de todo despachador, como en
// B176/B181/B189; ejercido solo en el cierre si Ejecutar
// alcanza su evento). Cierre del evento del delegate al cierre:
// bifurcación declarada desde esta cabecera —Ejecutar en
// terminada con presupuesto acotado (100 pasos) y, solo si no
// termina ahí (medido con log), SvcEventoFin de arnés rotulado
// como tal, como en B163—; la prosa de este test es condicional
// a la vía medida (nunca se afirma «drenado por producción» ni
// «el stub lo termina» para un cierre que no ocurrió por esa
// vía). Contraste en una frase: B176 fijó esta guarda con botón
// (coords!=origen: frena antes del bloque pan, rearme en C1 al
// drenar sin accionar nunca el retenido); B192 fijó el moved
// sobre tabla con pan (bloque pan consume sin extraer, fila
// nunca seleccionada); aquí el began sobre tabla ni siquiera
// alcanza el bloque pan en la sonda y la fila nunca se
// selecciona en ningún tramo del retenido, solo en el ended de
// cierre declarado.
func TestIdleBeganTablaPanActivoB193(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tableView:didSelectRowAtIndexPath:: bx lr (ARM, solo en el cierre si Ejecutar lo alcanza)
	// Tabla añadida al fixture (escritura directa del modelo,
	// declarada): UITableView (0,150,320,200) con 3 filas.
	const tablaObj = 0x4500
	m.HLE.Instancias[tablaObj] = "UITableView"
	m.HLE.Instancias[0x6004] = "DelegadoTabla"
	m.HLE.Metodos["DelegadoTabla"] = map[string]uint32{"tableView:didSelectRowAtIndexPath:": 0x7200}
	m.HLE.Vistas[tablaObj] = &VistaUI{Objeto: tablaObj, Clase: "UITableView", Rect: [4]float32{0, 150, 320, 200}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TablaFilas: []string{"Uno", "Dos", "Tres"}, TablaSelFila: -1, TablaSelSec: -1, TablaDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tablaObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsTabla := m.HLE.Vistas[tablaObj]
	if vsTabla == nil || vsTabla.Clase != "UITableView" || len(vsTabla.TablaFilas) != 3 {
		t.Fatalf("precondición vista tabla=%+v, esperada UITableView con 3 filas", vsTabla)
	}
	if vsTabla.Rect != [4]float32{0, 150, 320, 200} {
		t.Fatalf("precondición frame tabla=%v, esperado (0,150,320,200)", vsTabla.Rect)
	}
	if vsTabla.TablaSelSec != -1 || vsTabla.TablaSelFila != -1 {
		t.Fatalf("precondición selección tabla=(%d,%d), esperado (-1,-1) capturada sin manipular", vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	}
	selSecPrevia, selFilaPrevia := vsTabla.TablaSelSec, vsTabla.TablaSelFila
	// C1=(160,216): dentro del frame leído y en la fila destino
	// re-derivada por la regla de esta rama (sección simple sin
	// cabecera: fila=(y-effY)/altoFilaTabla).
	effY := vsTabla.Rect[1]
	filaDestino := int((216 - effY) / float32(altoFilaTabla))
	if !(160 >= vsTabla.Rect[0] && 160 <= vsTabla.Rect[0]+vsTabla.Rect[2] && 216 >= vsTabla.Rect[1] && 216 <= vsTabla.Rect[1]+vsTabla.Rect[3]) {
		t.Fatalf("precondición: C1=(160,216) fuera del frame de la tabla leído %v", vsTabla.Rect)
	}
	if filaDestino != 1 {
		t.Fatalf("precondición: fila destino re-derivada=%d, esperado 1 con altoFilaTabla=%d", filaDestino, altoFilaTabla)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C1 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 216) // segundo began@C1 encolado sin entregar (dy=176>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selSecPrevia, selFilaPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 160 || it.y != 216 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (160,216) sin bypass dentro de la fila destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,216)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("precondición: selección pre-sonda=(%d,%d), esperado previo (%d,%d) intacto", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tablaDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tablaDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UITableView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tablaDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan pese a dy>umbral con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tablaDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagSonda++
		}
	}
	t.Logf("tras sonda began-tabla: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d tablaDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=(%d,%d)",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tablaDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began (dy=176>60 con adjunto), esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("la sonda seleccionó la fila pese a la guarda solo-began (sel=(%d,%d), previa=(%d,%d)): ni siquiera alcanza el bloque pan ni la cadena", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if tablaDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UITableView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", tablaDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 216 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,216) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C1 por producción vía Ejecutar en
	// terminada: la captura began REARMA el pan con origen C1
	// (resetea el anterior sin aplicar pan ni disparar, retorna
	// antes de incrementar e iniciar: Δ0/0) SIN seleccionar la
	// fila nunca en ese tramo.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-tabla: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) sel=(%d,%d)", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado rearmado en C1 (160,216) por la captura began", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panScroll=0x%X, esperado scroll del fixture 0x%X (rearme sobre el mismo scroll)", m.panScroll, scroll)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("el drenado del began seleccionó la fila (sel=(%d,%d), previa=(%d,%d)), esperado intacto (los began no seleccionan filas)", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	tablaDiagBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagBegan++
		}
	}
	if tablaDiagBegan != 0 {
		t.Fatalf("Diag UITableView tras drenar el began=%d, esperado 0 (el began no selecciona la fila)", tablaDiagBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C1 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real la tabla SÍ
	// corre para touchesEnded: selecciona la fila destino
	// exactamente una vez, atribuida solo a este tramo de cierre.
	// Cierre del evento del delegate (bifurcación declarada desde
	// la cabecera): Ejecutar con presupuesto acotado (100 pasos)
	// y, solo si no termina ahí (medido con log), SvcEventoFin de
	// arnés rotulado como tal, como en B163.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 216)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó el delegate de la tabla en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-tabla: via=%s pasos=%d activo=%v panActivo=%v sel=(%d,%d)", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if m.EventoActivo {
		t.Fatalf("el evento del delegate de la tabla no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C1 rearmado)")
	}
	if vsTabla.TablaSelSec != 0 || vsTabla.TablaSelFila != filaDestino {
		t.Fatalf("selección tras cierre=(%d,%d), esperado destino (0,%d) (selección única solo por el cierre)", vsTabla.TablaSelSec, vsTabla.TablaSelFila, filaDestino)
	}
	tablaDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tablaDiagTotal != 1 {
		t.Fatalf("Diag UITableView TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began seleccionaron la fila)", tablaDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de tabla retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; la única selección es la de la tabla al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-tabla: la guarda solo-began frena la sonda antes del bloque pan; el drenado rearme en C1 sin seleccionar y el ended de cierre selecciona la fila una sola vez (via=%s)", viaCierre)
}

// TestIdleBeganTablaOrigenPanActivoB194 (guarda solo-began con
// began pendiente EN EL ORIGEN sobre una fila de UITableView y
// pan armado, tests-only salvo arreglo si la guarda o la vía
// medidas difieren): complemento en origen de B193 (began sobre
// tabla con coords!=origen: la guarda frenaba antes del bloque
// pan y el drenado rearme en C1 sin seleccionar nunca el
// retenido) y simétrico con tabla de B182 (began en el origen
// sobre tab) y B190 (began en el origen sobre switch). Secuencia
// real sin manipular latch/panActivo: (a) began@C0=(160,216)
// entregado directo sobre el scroll que ARMA el pan con origen
// C0 y cae ADEMÁS dentro de una fila de la tabla añadida al
// fixture verificado POR OBSERVABLE (geometría leída del modelo:
// tabla (0,150,320,200) con 3 filas de altoFilaTabla=44 en
// sección simple sin cabecera, dentro del scroll (0,0,320,240)
// del fixture B115 —solape [150,240) en Y—: fila destino
// re-derivada por la regla de esta rama (y-effY)/altoFila == 1;
// selección previa capturada sin manipularla: sec=-1, fila=-1;
// panScroll/origen leídos del modelo tras el armado; adjunto de
// refresh del escenario B115: con coords==origen la guarda no
// debe disparar el pull en ningún tramo); (b) evento ocupado
// abierto y segundo touchesBegan@C0 encolado SIN entregar por
// EnviarToque began con bucle ocupado, con coords IGUALES al
// origen exacto (x/y del ítem == panX0/panY0 asertadas en
// pre-sonda; espejo sel==touchesBegan verificado); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la GUARDA SOLO-BEGAN retorna false
// antes del bloque pan (verificada por lectura en esta rama
// tras el guard B143 y antes del bloque pan: dyld.go:7516-7518;
// con coords==origen es irrelevante aquí: la guarda precede a
// toda rama del bloque pan): el pan SIGUE ARMADO con origen C0
// intacto, y la fila nunca se selecciona. Al drenar, el began
// retenido se entrega exactamente una vez y REARMA el pan con
// el MISMO origen C0 (la captura began resetea el pan anterior
// sin aplicar pan ni disparar, retorna antes de incrementar e
// iniciar: Δ0/0) SIN seleccionar la fila nunca en ese tramo. El
// ended de cierre declarado a las mismas coords C0 (tap sin
// desplazamiento desde el origen rearmado) se entrega por
// producción y SÍ selecciona la fila destino exactamente una
// vez, atribuida solo a ese tramo de cierre. Fixture declarado:
// tabla añadida al fixture B115 por escritura directa del
// modelo con objeto libre 0x4500 (distinto del 0x4300 del
// scroll del fixture B27, como en B191-B193) + stub ARM bx lr
// @0x7200 para el delegate de la tabla (no ejercido en sonda ni
// en el drenado del began —la captura began retorna antes de
// todo despachador, como en B182/B190/B193—; ejercido solo en
// el cierre si Ejecutar alcanza su evento). Cierre del evento
// del delegate al cierre: bifurcación declarada desde esta
// cabecera —Ejecutar en terminada con presupuesto acotado (100
// pasos) y, solo si no termina ahí (medido con log en B193 para
// este mismo delegate), SvcEventoFin de arnés rotulado como
// tal—; la prosa de este test es condicional a la vía medida
// (nunca se afirma «drenado por producción» ni «el stub lo
// termina» para un cierre que no ocurrió por esa vía). Contraste
// en una frase: B182 fijó esta guarda en el origen con tab
// (sonda sin consumo, rearme con el mismo origen al drenar sin
// accionar nunca el retenido); B193 fijó el began sobre tabla
// con coords!=origen (guarda anterior al bloque pan, rearme en
// C1 al drenar sin seleccionar nunca el retenido); aquí el began
// en el origen sobre tabla ni siquiera alcanza el bloque pan en
// la sonda y la fila nunca se selecciona en ningún tramo del
// retenido, solo en el ended de cierre declarado. Nota de
// no-discriminación (crítico B194): con coords==origen, aun
// sin la guarda solo-began el pin daría los mismos observables
// (la sub-rama de tap B158 no desarma con pendiente began y
// la guarda no-ended retorna antes de la cadena); la
// atribución a la guarda vale por lectura del orden (7595
// precede a 7598), y la discriminación diferencial la fijó
// B193 con coords!=origen.
func TestIdleBeganTablaOrigenPanActivoB194(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7200, 0xE12FFF1E) // tableView:didSelectRowAtIndexPath:: bx lr (ARM, solo en el cierre si Ejecutar lo alcanza)
	// Tabla añadida al fixture (escritura directa del modelo,
	// declarada): UITableView (0,150,320,200) con 3 filas.
	const tablaObj = 0x4500
	m.HLE.Instancias[tablaObj] = "UITableView"
	m.HLE.Instancias[0x6004] = "DelegadoTabla"
	m.HLE.Metodos["DelegadoTabla"] = map[string]uint32{"tableView:didSelectRowAtIndexPath:": 0x7200}
	m.HLE.Vistas[tablaObj] = &VistaUI{Objeto: tablaObj, Clase: "UITableView", Rect: [4]float32{0, 150, 320, 200}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TablaFilas: []string{"Uno", "Dos", "Tres"}, TablaSelFila: -1, TablaSelSec: -1, TablaDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, tablaObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsTabla := m.HLE.Vistas[tablaObj]
	if vsTabla == nil || vsTabla.Clase != "UITableView" || len(vsTabla.TablaFilas) != 3 {
		t.Fatalf("precondición vista tabla=%+v, esperada UITableView con 3 filas", vsTabla)
	}
	if vsTabla.Rect != [4]float32{0, 150, 320, 200} {
		t.Fatalf("precondición frame tabla=%v, esperado (0,150,320,200)", vsTabla.Rect)
	}
	if vsTabla.TablaSelSec != -1 || vsTabla.TablaSelFila != -1 {
		t.Fatalf("precondición selección tabla=(%d,%d), esperado (-1,-1) capturada sin manipular", vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	}
	selSecPrevia, selFilaPrevia := vsTabla.TablaSelSec, vsTabla.TablaSelFila
	// C0=(160,216): dentro del frame de la tabla y en la fila
	// destino re-derivada por la regla de esta rama (sección
	// simple sin cabecera: fila=(y-effY)/altoFilaTabla), y dentro
	// del scroll leído (origen común por camino real).
	effY := vsTabla.Rect[1]
	filaDestino := int((216 - effY) / float32(altoFilaTabla))
	if !(160 >= vsTabla.Rect[0] && 160 <= vsTabla.Rect[0]+vsTabla.Rect[2] && 216 >= vsTabla.Rect[1] && 216 <= vsTabla.Rect[1]+vsTabla.Rect[3]) {
		t.Fatalf("precondición: C0=(160,216) fuera del frame de la tabla leído %v", vsTabla.Rect)
	}
	if filaDestino != 1 {
		t.Fatalf("precondición: fila destino re-derivada=%d, esperado 1 con altoFilaTabla=%d", filaDestino, altoFilaTabla)
	}
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(160 >= scrollVista.Rect[0] && 160 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 216 >= scrollVista.Rect[1] && 216 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(160,216) fuera del frame del scroll leído %v (sin solape scroll/tabla no hay origen común)", scrollVista.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 216)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("precondición: el began en C0 en el solape scroll/tabla no armó el pan como en B182/B183 (panActivo=%v origen=(%v,%v)), esperado true (160,216)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C0 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 216) // segundo began@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selSecPrevia, selFilaPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,216) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,216)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("precondición: selección pre-sonda=(%d,%d), esperado previo (%d,%d) intacto", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, tablaDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || tablaDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UITableView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, tablaDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan (coords==origen es irrelevante aquí: la
	// guarda precede a toda rama del bloque pan).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, tablaDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagSonda++
		}
	}
	t.Logf("tras sonda began-tabla-origen: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d tablaDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=(%d,%d)",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, tablaDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began, esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("la sonda seleccionó la fila pese a la guarda solo-began (sel=(%d,%d), previa=(%d,%d)): ni siquiera alcanza el bloque pan ni la cadena", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if tablaDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UITableView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", tablaDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 216 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,216) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C0 por producción vía Ejecutar en
	// terminada: la captura began REARMA el pan con el MISMO
	// origen C0 (resetea el anterior sin aplicar pan ni
	// disparar, retorna antes de incrementar e iniciar: Δ0/0)
	// SIN seleccionar la fila nunca en ese tramo.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-tabla-origen: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) sel=(%d,%d)", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado rearmado con el MISMO origen C0 (160,216) por la captura began", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panScroll=0x%X, esperado scroll del fixture 0x%X (rearme sobre el mismo scroll)", m.panScroll, scroll)
	}
	if vsTabla.TablaSelSec != selSecPrevia || vsTabla.TablaSelFila != selFilaPrevia {
		t.Fatalf("el drenado del began seleccionó la fila (sel=(%d,%d), previa=(%d,%d)), esperado intacto (los began no seleccionan filas)", vsTabla.TablaSelSec, vsTabla.TablaSelFila, selSecPrevia, selFilaPrevia)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	tablaDiagBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagBegan++
		}
	}
	if tablaDiagBegan != 0 {
		t.Fatalf("Diag UITableView tras drenar el began=%d, esperado 0 (el began no selecciona la fila)", tablaDiagBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real la tabla SÍ
	// corre para touchesEnded: selecciona la fila destino
	// exactamente una vez, atribuida solo a este tramo de cierre.
	// Cierre del evento del delegate (bifurcación declarada desde
	// la cabecera): Ejecutar con presupuesto acotado (100 pasos)
	// y, solo si no termina ahí (medido con log en B193 para este
	// mismo delegate), SvcEventoFin de arnés rotulado como tal.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 216)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó el delegate de la tabla en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-tabla-origen: via=%s pasos=%d activo=%v panActivo=%v sel=(%d,%d)", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsTabla.TablaSelSec, vsTabla.TablaSelFila)
	if m.EventoActivo {
		t.Fatalf("el evento del delegate de la tabla no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C0 rearmado)")
	}
	if vsTabla.TablaSelSec != 0 || vsTabla.TablaSelFila != filaDestino {
		t.Fatalf("selección tras cierre=(%d,%d), esperado destino (0,%d) (selección única solo por el cierre)", vsTabla.TablaSelSec, vsTabla.TablaSelFila, filaDestino)
	}
	tablaDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UITableView 0x") {
			tablaDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if tablaDiagTotal != 1 {
		t.Fatalf("Diag UITableView TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began seleccionaron la fila)", tablaDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de tabla retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; la única selección es la de la tabla al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-tabla-origen: la guarda solo-began frena la sonda antes del bloque pan; el drenado rearme con el mismo C0 sin seleccionar y el ended de cierre selecciona la fila una sola vez (via=%s)", viaCierre)
}

// TestIdleEndedColeccionPanActivoB195 (precedencia del bloque
// pan con ended pendiente sobre un ítem de UICollectionView y
// pan armado, coords != origen, tests-only salvo arreglo si la
// precedencia medida difiere): complemento con colección de
// B191 (ended sobre tabla con pan: el bloque pan
// consume+extrae sin seleccionar nunca) y B173/B179
// (precedencia para botón/tab). Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(160,40) entregado directo
// sobre el scroll que ARMA el pan (origen leído de panX0/panY0);
// adjunto de refresh del escenario B115/B173/B179/B191 (el
// disparo del pull en la sonda es la evidencia fuerte junto al
// offset); (b) evento ocupado abierto y touchesEnded@C1=
// (160,216) encolado SIN entregar por EnviarToque ended con
// bucle ocupado, DENTRO del ítem destino de la UICollectionView
// añadida al fixture verificado POR OBSERVABLE (geometría leída
// del modelo: colección (0,150,320,200) con rejilla de celdas
// 80x80 (anchoCeldaColeccion/altoCeldaColeccion de esta rama);
// ítem destino re-derivado por la regla de esta rama
// (col=(x-effX)/80, filaGlobal=(y-effY)/80, ítem=filaGlobal*
// columnas+col == 2 en sección simple); selección previa
// capturada sin manipularla: sec=-1, ítem=-1) y con coords !=
// origen (dy=176>60 desde C0, declarado: ejerce la rama de
// consumo con disparo de pullrefresh por el adjunto como
// evidencia fuerte); (c) cierre sin preservar ⇒ terminada con
// latch liberado B138 por camino real. MEDIDO esperado: la
// rama de consumo del bloque pan (anterior a
// guarda/cadena/fallback) aplica pan con C1 (dispara el pull
// una vez), cierra el pan como ended consumido, EXTRAE el ended
// por sel+coords (B138) y retorna true sin iniciar evento — la
// cadena idle (colección/…) ni se alcanza y el ítem NUNCA se
// selecciona en todo el escenario. Fixture declarado:
// colección añadida al fixture B115 por escritura directa del
// modelo con objeto libre 0x4600 (distinto del 0x4300 del
// scroll del fixture B27, como en B191-B194; vista
// UICollectionView (0,150,320,200) con 6 títulos y delegate
// registrado con stub ARM bx lr @0x7250 no ejercido: el delegate
// ni se inicia en la sonda ni al drenar —el ítem ya extraído—).
// Contraste en una frase: B164 fijó este mismo
// ended-sobre-colección SIN pan consumido por la cadena
// (selección una vez vía despacharColeccionUIKit + extracción
// tras consumo); B191 fijó la precedencia para tabla (bloque pan
// consume+extrae sin seleccionar nunca); aquí el único cambio de
// estado es panActivo=true con coords!=origen y el consumidor
// pasa a ser el bloque pan, anterior en la ruta a guarda
// solo-began/cadena/fallback, sin seleccionar nunca el ítem.
func TestIdleEndedColeccionPanActivoB195(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7250, 0xE12FFF1E) // collectionView:didSelectItemAtIndexPath:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Colección añadida al fixture (escritura directa del
	// modelo, declarada): UICollectionView (0,150,320,200) con
	// 6 títulos en rejilla simple.
	const colObj = 0x4600
	m.HLE.Instancias[colObj] = "UICollectionView"
	m.HLE.Instancias[0x6004] = "DelegadoColeccion"
	m.HLE.Metodos["DelegadoColeccion"] = map[string]uint32{"collectionView:didSelectItemAtIndexPath:": 0x7250}
	m.HLE.Vistas[colObj] = &VistaUI{Objeto: colObj, Clase: "UICollectionView", Rect: [4]float32{0, 150, 320, 200}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, ColeccionTitulos: []string{"Uno", "Dos", "Tres", "Cuatro", "Cinco", "Seis"}, ColeccionSelItem: -1, ColeccionSelSec: -1, ColeccionDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, colObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsCol := m.HLE.Vistas[colObj]
	if vsCol == nil || vsCol.Clase != "UICollectionView" || len(vsCol.ColeccionTitulos) != 6 {
		t.Fatalf("precondición vista colección=%+v, esperada UICollectionView con 6 títulos", vsCol)
	}
	if vsCol.Rect != [4]float32{0, 150, 320, 200} {
		t.Fatalf("precondición frame colección=%v, esperado (0,150,320,200)", vsCol.Rect)
	}
	if vsCol.ColeccionSelSec != -1 || vsCol.ColeccionSelItem != -1 {
		t.Fatalf("precondición selección colección=(%d,%d), esperado (-1,-1) capturada sin manipular", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	}
	selSecPrevia, selItemPrevio := vsCol.ColeccionSelSec, vsCol.ColeccionSelItem
	// C1=(160,216): dentro del frame leído y en el ítem destino
	// re-derivado por la regla de esta rama (sección simple:
	// col=(x-effX)/anchoCelda, filaGlobal=(y-effY)/altoCelda,
	// ítem=filaGlobal*columnas+col).
	effX, effY := vsCol.Rect[0], vsCol.Rect[1]
	cols := columnasColeccion(vsCol.Rect[2])
	colDestino := int((160 - effX) / float32(anchoCeldaColeccion))
	filaDestino := int((216 - effY) / float32(altoCeldaColeccion))
	itemDestino := filaDestino*cols + colDestino
	if !(160 >= vsCol.Rect[0] && 160 <= vsCol.Rect[0]+vsCol.Rect[2] && 216 >= vsCol.Rect[1] && 216 <= vsCol.Rect[1]+vsCol.Rect[3]) {
		t.Fatalf("precondición: C1=(160,216) fuera del frame de la colección leído %v", vsCol.Rect)
	}
	if cols != 4 || colDestino != 2 || filaDestino != 0 || itemDestino != 2 || itemDestino >= len(vsCol.ColeccionTitulos) {
		t.Fatalf("precondición: ítem destino re-derivado=(cols=%d col=%d fila=%d ítem=%d), esperado (4,2,0,2) válido", cols, colDestino, filaDestino, itemDestino)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, ended@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 216) // ended@C1 encolado sin entregar (dy=176>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selSecPrevia, selItemPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 216 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (160,216) sin bypass dentro del ítem destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (160,216)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("precondición: selección pre-sonda=(%d,%d), esperado previo (%d,%d) intacto", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, colDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || colDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UICollectionView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, colDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; la colección ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, colDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagSonda++
		}
	}
	t.Logf("tras sonda coleccion-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d colDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=(%d,%d)",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, colDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=176>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como ended")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY > offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v > previo %v: aplicar pan descendente desde el tope no sube el offset (clamp en 0 declarado)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente 0 (clamp en el tope con dy descendente desde previo 0, condición del crítico B195)", m.HLE.Vistas[scroll].ContentOffsetY)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("la sonda seleccionó el ítem pese a la precedencia del bloque pan (sel=(%d,%d), previa=(%d,%d)): la cadena ni se alcanza", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if colDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UICollectionView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", colDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (delegate de la colección), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: la rama de consumo extrae el ended por sel+coords (B138)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Cierre por producción vía Ejecutar en terminada: no queda
	// nada en cola ni evento iniciado por la sonda, así que el
	// bucle sale en 0 pasos ASERTADOS sin afirmar drenado alguno
	// sobre un evento inexistente; la colección nunca selecciona.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre coleccion-pan-activo: pasos=%d activo=%v cola=%d sel=(%d,%d)", pasos, m.EventoActivo, len(m.colaToques), vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if pasos != 0 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 0 medidos (conteo asertado, no solo logueado: nada en cola ni evento iniciado)", pasos)
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("la selección de la colección cambió al cerrar (sel=(%d,%d), previa=(%d,%d)), esperado intacto en todo el escenario", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	colDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if colDiagTotal != 0 {
		t.Fatalf("Diag UICollectionView TOTAL=%d, esperado exactamente 0 en todo el escenario (el ítem nunca se seleccionó)", colDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-coleccion-pan-activo: el bloque pan precede a la cadena, consume+extrae y dispara una vez; la coleccion nunca selecciona el ítem")
}

// TestIdleMovedColeccionPanActivoB196 (precedencia del bloque
// pan con moved pendiente sobre un ítem de UICollectionView y
// pan armado, coords != origen, tests-only salvo arreglo si la
// precedencia medida difiere): complemento con colección de
// B192 (moved sobre tabla con pan: consume sin extraer, drenado
// genérico sin seleccionar) y B180 (moved sobre tab con pan).
// Secuencia real sin manipular latch/panActivo: (a)
// began@C0=(160,40) entregado directo sobre el scroll que ARMA
// el pan (origen leído de panX0/panY0, panScroll leído; adjunto
// de refresh del escenario B115/B192/B195: el disparo del pull
// en la sonda es la evidencia fuerte junto al offset); (b)
// evento ocupado abierto y touchesMoved@C1=(160,216) encolado
// SIN entregar por EnviarToque moved con bucle ocupado, DENTRO
// del ítem destino de la UICollectionView añadida al fixture
// verificado POR OBSERVABLE (geometría leída del modelo:
// colección (0,150,320,200) con rejilla de celdas 80x80
// (anchoCeldaColeccion/altoCeldaColeccion de esta rama); ítem
// destino re-derivado por la regla de esta rama
// (col=(x-effX)/80, filaGlobal=(y-effY)/80, ítem=filaGlobal*
// columnas+col == 2 en sección simple); selección previa
// capturada sin manipularla: sec=-1, ítem=-1) y con coords !=
// origen (dy=176>60 desde C0, declarado: ejerce la rama de
// consumo con disparo de pullrefresh por el adjunto); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la rama de consumo del bloque pan
// (anterior a guarda/cadena/fallback) aplica pan con C1
// (dispara el pull una vez), cierra el pan como gesto
// consumido también para moved (panActivo=false incondicional
// en la rama), y la extracción por sel touchesEnded+coords
// excluyendo bypass NO encuentra candidato (el pendiente es
// moved: el ítem queda intacto en cola, espejo recalculado a
// él); retorna true sin iniciar evento — la cadena idle
// (colección/…) ni se alcanza y el ítem NUNCA se selecciona. Al
// drenar, el moved se entrega exactamente una vez por la
// cadena genérica con el pan ya cerrado por la sonda (IMP
// moved de VistaPrueba, endpoint con handler que incrementa
// ToquesEntregados sin sumar EventosBucle en este tramo,
// dyld.go:5498-5501) SIN seleccionar el ítem nunca (los moved
// no seleccionan ítems: el despachador de colección solo corre
// para touchesEnded). Sin ended de cierre afirmado en este
// escenario (como en B192): la secuencia termina con el drenado
// del moved —cola vacía, selección intacta—; ningún tramo
// selecciona el ítem de principio a fin. Fixture declarado:
// colección añadida al fixture B115 por escritura directa del
// modelo con objeto libre 0x4600 (distinto del 0x4300 del
// scroll del fixture B27, como en B195) + stubs: Thumb bx lr
// 0x4770@0x7100 para el IMP moved de VistaPrueba (ejercido al
// drenar por la cadena genérica con handler, como en
// B174/B180/B192) y ARM bx lr @0x7250 para el delegate de la
// colección (no ejercido: ni la sonda ni el drenado lo
// inician). Cierre del evento genérico: SOLO Ejecutar en
// terminada, sin rama fallback de arnés en el código
// (condición de destino en B189): aserción de pasos
// incondicional (pasos==3 medido, Fatal si difiere). Contraste
// en una frase: B192 fijó el moved sobre TABLA con pan (consumo
// sin extracción, drenado genérico sin seleccionar); B195 fijó
// el ended sobre COLECCIÓN con pan consumido+extraído sin
// seleccionar nunca; aquí el moved sobre colección ni se
// selecciona en la sonda ni al drenar, y la colección nunca
// cambia en ningún tramo del retenido.
func TestIdleMovedColeccionPanActivoB196(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb, ejercido solo al drenar por la cadena generica)
	m.Memoria.Escribir32(0x7250, 0xE12FFF1E) // collectionView:didSelectItemAtIndexPath:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Colección añadida al fixture (escritura directa del
	// modelo, declarada): UICollectionView (0,150,320,200) con
	// 6 títulos en rejilla simple.
	const colObj = 0x4600
	m.HLE.Instancias[colObj] = "UICollectionView"
	m.HLE.Instancias[0x6004] = "DelegadoColeccion"
	m.HLE.Metodos["DelegadoColeccion"] = map[string]uint32{"collectionView:didSelectItemAtIndexPath:": 0x7250}
	m.HLE.Vistas[colObj] = &VistaUI{Objeto: colObj, Clase: "UICollectionView", Rect: [4]float32{0, 150, 320, 200}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, ColeccionTitulos: []string{"Uno", "Dos", "Tres", "Cuatro", "Cinco", "Seis"}, ColeccionSelItem: -1, ColeccionSelSec: -1, ColeccionDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, colObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsCol := m.HLE.Vistas[colObj]
	if vsCol == nil || vsCol.Clase != "UICollectionView" || len(vsCol.ColeccionTitulos) != 6 {
		t.Fatalf("precondición vista colección=%+v, esperada UICollectionView con 6 títulos", vsCol)
	}
	if vsCol.Rect != [4]float32{0, 150, 320, 200} {
		t.Fatalf("precondición frame colección=%v, esperado (0,150,320,200)", vsCol.Rect)
	}
	if vsCol.ColeccionSelSec != -1 || vsCol.ColeccionSelItem != -1 {
		t.Fatalf("precondición selección colección=(%d,%d), esperado (-1,-1) capturada sin manipular", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	}
	selSecPrevia, selItemPrevio := vsCol.ColeccionSelSec, vsCol.ColeccionSelItem
	// C1=(160,216): dentro del frame leído y en el ítem destino
	// re-derivado por la regla de esta rama (sección simple:
	// col=(x-effX)/anchoCelda, filaGlobal=(y-effY)/altoCelda,
	// ítem=filaGlobal*columnas+col).
	effX, effY := vsCol.Rect[0], vsCol.Rect[1]
	cols := columnasColeccion(vsCol.Rect[2])
	colDestino := int((160 - effX) / float32(anchoCeldaColeccion))
	filaDestino := int((216 - effY) / float32(altoCeldaColeccion))
	itemDestino := filaDestino*cols + colDestino
	if !(160 >= vsCol.Rect[0] && 160 <= vsCol.Rect[0]+vsCol.Rect[2] && 216 >= vsCol.Rect[1] && 216 <= vsCol.Rect[1]+vsCol.Rect[3]) {
		t.Fatalf("precondición: C1=(160,216) fuera del frame de la colección leído %v", vsCol.Rect)
	}
	if cols != 4 || colDestino != 2 || filaDestino != 0 || itemDestino != 2 || itemDestino >= len(vsCol.ColeccionTitulos) {
		t.Fatalf("precondición: ítem destino re-derivado=(cols=%d col=%d fila=%d ítem=%d), esperado (4,2,0,2) válido", cols, colDestino, filaDestino, itemDestino)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, moved@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 216) // moved@C1 encolado sin entregar (dy=176>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selSecPrevia, selItemPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 216 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,216) sin bypass dentro del ítem destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,216)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("precondición: selección pre-sonda=(%d,%d), esperado previo (%d,%d) intacto", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, colDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || colDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UICollectionView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, colDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; la colección ni se alcanza. La extracción
	// touchesEnded+coords no halla candidato (pendiente moved).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, colDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagSonda++
		}
	}
	t.Logf("tras sonda moved-coleccion-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d colDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=(%d,%d)",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, colDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=176>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como gesto (tambien para moved)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 || m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente 0 (previo %v: aplicar pan descendente desde el tope clampea a 0)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("la sonda seleccionó el ítem pese a la precedencia del bloque pan (sel=(%d,%d), previa=(%d,%d)): la cadena ni se alcanza", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if colDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UICollectionView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", colDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (delegate de la colección), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 216 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto (la extracción touchesEnded no halla candidato: el pendiente es moved)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,216) recalculado al moved intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el moved
	// retenido ya no tiene pan (cerrado por la sonda), así que se
	// entrega exactamente una vez por la cadena genérica con
	// handler (endpoint de enviarToqueSelector que inicia el
	// evento del IMP e incrementa ToquesEntregados sin sumar
	// EventosBucle en este tramo: dyld.go:5498-5501, medido en
	// B187/B192) SIN seleccionar el ítem nunca (solo touchesEnded
	// corre el despachador de colección). Sin rama fallback de
	// arnés en el código: el evento genérico se cierra SOLO por
	// Ejecutar y los pasos quedan asertados de forma
	// incondicional a su valor medido (3).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado moved-coleccion-pan-activo: via=Ejecutar-en-terminada pasos=%d activo=%v cola=%d sel=(%d,%d)", pasos, m.EventoActivo, len(m.colaToques), vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if pasos != 3 {
		t.Fatalf("pasos del drenado=%d, esperado exactamente 3 medidos (conteo asertado incondicional, sin fallback de arnés)", pasos)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("el drenado del moved seleccionó el ítem (sel=(%d,%d), previa=(%d,%d)), esperado intacto (los moved no seleccionan ítems)", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	colDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if colDiagTotal != 0 {
		t.Fatalf("Diag UICollectionView TOTAL=%d, esperado exactamente 0 en todo el escenario (el ítem nunca se seleccionó)", colDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado exactamente 1 (endpoint genérico con handler incrementa al entregar el moved)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 0 (el endpoint genérico de enviarToqueSelector inicia sin sumar EventosBucle, dyld.go:5498-5501, medido)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado genérico)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado 0 en este contador)", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado por el consumo de la sonda (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-moved-coleccion-pan-activo: el bloque pan precede a la cadena, consume sin extraer el moved y dispara una vez; el drenado generico entrega una vez sin seleccionar nunca (via=Ejecutar-en-terminada, pasos=3)")
}

// TestIdleBeganColeccionPanActivoB197 (guarda solo-began con
// began pendiente sobre un ítem de UICollectionView y pan
// armado, coords != origen, tests-only salvo arreglo si la
// guarda o la vía medidas difieren): complemento con colección
// de B193 (began sobre tabla con pan: guarda anterior al bloque
// pan, rearme en C1 al drenar sin seleccionar nunca el retenido)
// y B181 (began sobre tab con pan). Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(160,40) entregado directo
// sobre el scroll que ARMA el pan (origen leído de panX0/panY0,
// panScroll leído; adjunto de refresh del escenario B115: con
// dy>umbral la sonda NO debe disparar el pull —arranques==0 con
// adjunto es observable y refuerza que la guarda frena antes del
// bloque pan—); (b) evento ocupado abierto y segundo
// touchesBegan@C1=(160,216) encolado SIN entregar por EnviarToque
// began con bucle ocupado, DENTRO del ítem destino de la
// UICollectionView añadida al fixture verificado POR OBSERVABLE
// (geometría leída del modelo: colección (0,150,320,200) con
// rejilla de celdas 80x80; ítem destino re-derivado por la regla
// de esta rama (col=(x-effX)/80, filaGlobal=(y-effY)/80,
// ítem=filaGlobal*columnas+col == 2 en sección simple; selección
// previa capturada sin manipularla: sec=-1, ítem=-1) y con
// coords != origen (dy=176>60 desde C0, declarado); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la GUARDA SOLO-BEGAN retorna false
// antes del bloque pan (verificada por lectura en esta rama tras
// el guard B143 y antes del bloque pan: dyld.go:7516-7518): el
// pan SIGUE ARMADO con origen C0 intacto pese a dy>umbral con
// adjunto, y el ítem nunca se selecciona. Al drenar, el began
// retenido se entrega exactamente una vez y REARMA el pan con
// origen C1 (la captura began resetea el pan anterior sin
// aplicar pan ni disparar, retorna antes de incrementar e
// iniciar: Δ0/0) SIN seleccionar el ítem nunca en ese tramo. El
// ended de cierre declarado a las mismas coords C1 (tap sin
// desplazamiento desde el origen rearmado) se entrega por
// producción y SÍ selecciona el ítem destino exactamente una
// vez, atribuida solo a ese tramo de cierre. Fixture declarado:
// colección añadida al fixture B115 por escritura directa del
// modelo con objeto libre 0x4600 (distinto del 0x4300 del
// scroll del fixture B27, como en B195/B196) + stub ARM bx lr
// @0x7250 para el delegate de la colección (no ejercido en
// sonda ni en el drenado del began —la captura began retorna
// antes de todo despachador, como en B181/B189/B193—; ejercido
// solo en el cierre si Ejecutar alcanza su evento). Cierre del
// evento del delegate al cierre: bifurcación declarada desde
// esta cabecera —Ejecutar en terminada con presupuesto acotado
// (100 pasos) y, solo si no termina ahí (medido con log en B164
// para este mismo delegate), SvcEventoFin de arnés rotulado
// como tal—; la prosa de este test es condicional a la vía
// medida (nunca se afirma «drenado por producción» ni «el stub
// lo termina» para un cierre que no ocurrió por esa vía).
// Contraste en una frase: B193 fijó esta guarda con tabla
// (coords!=origen: frena antes del bloque pan, rearme en C1 al
// drenar sin seleccionar nunca el retenido); B196 fijó el moved
// sobre colección con pan (bloque pan consume sin extraer, ítem
// nunca seleccionado); aquí el began sobre colección ni siquiera
// alcanza el bloque pan en la sonda y el ítem nunca se
// selecciona en ningún tramo del retenido, solo en el ended de
// cierre declarado.
func TestIdleBeganColeccionPanActivoB197(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7250, 0xE12FFF1E) // collectionView:didSelectItemAtIndexPath:: bx lr (ARM, solo en el cierre si Ejecutar lo alcanza)
	// Colección añadida al fixture (escritura directa del
	// modelo, declarada): UICollectionView (0,150,320,200) con
	// 6 títulos en rejilla simple.
	const colObj = 0x4600
	m.HLE.Instancias[colObj] = "UICollectionView"
	m.HLE.Instancias[0x6004] = "DelegadoColeccion"
	m.HLE.Metodos["DelegadoColeccion"] = map[string]uint32{"collectionView:didSelectItemAtIndexPath:": 0x7250}
	m.HLE.Vistas[colObj] = &VistaUI{Objeto: colObj, Clase: "UICollectionView", Rect: [4]float32{0, 150, 320, 200}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, ColeccionTitulos: []string{"Uno", "Dos", "Tres", "Cuatro", "Cinco", "Seis"}, ColeccionSelItem: -1, ColeccionSelSec: -1, ColeccionDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, colObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsCol := m.HLE.Vistas[colObj]
	if vsCol == nil || vsCol.Clase != "UICollectionView" || len(vsCol.ColeccionTitulos) != 6 {
		t.Fatalf("precondición vista colección=%+v, esperada UICollectionView con 6 títulos", vsCol)
	}
	if vsCol.Rect != [4]float32{0, 150, 320, 200} {
		t.Fatalf("precondición frame colección=%v, esperado (0,150,320,200)", vsCol.Rect)
	}
	if vsCol.ColeccionSelSec != -1 || vsCol.ColeccionSelItem != -1 {
		t.Fatalf("precondición selección colección=(%d,%d), esperado (-1,-1) capturada sin manipular", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	}
	selSecPrevia, selItemPrevio := vsCol.ColeccionSelSec, vsCol.ColeccionSelItem
	// C1=(160,216): dentro del frame leído y en el ítem destino
	// re-derivado por la regla de esta rama (sección simple:
	// col=(x-effX)/anchoCelda, filaGlobal=(y-effY)/altoCelda,
	// ítem=filaGlobal*columnas+col).
	effX, effY := vsCol.Rect[0], vsCol.Rect[1]
	cols := columnasColeccion(vsCol.Rect[2])
	colDestino := int((160 - effX) / float32(anchoCeldaColeccion))
	filaDestino := int((216 - effY) / float32(altoCeldaColeccion))
	itemDestino := filaDestino*cols + colDestino
	if !(160 >= vsCol.Rect[0] && 160 <= vsCol.Rect[0]+vsCol.Rect[2] && 216 >= vsCol.Rect[1] && 216 <= vsCol.Rect[1]+vsCol.Rect[3]) {
		t.Fatalf("precondición: C1=(160,216) fuera del frame de la colección leído %v", vsCol.Rect)
	}
	if cols != 4 || colDestino != 2 || filaDestino != 0 || itemDestino != 2 || itemDestino >= len(vsCol.ColeccionTitulos) {
		t.Fatalf("precondición: ítem destino re-derivado=(cols=%d col=%d fila=%d ítem=%d), esperado (4,2,0,2) válido", cols, colDestino, filaDestino, itemDestino)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C1 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 216) // segundo began@C1 encolado sin entregar (dy=176>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selSecPrevia, selItemPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 160 || it.y != 216 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (160,216) sin bypass dentro del ítem destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,216)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("precondición: selección pre-sonda=(%d,%d), esperado previo (%d,%d) intacto", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, colDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || colDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UICollectionView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, colDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan pese a dy>umbral con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, colDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagSonda++
		}
	}
	t.Logf("tras sonda began-coleccion: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d colDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=(%d,%d)",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, colDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began (dy=176>60 con adjunto), esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("la sonda seleccionó el ítem pese a la guarda solo-began (sel=(%d,%d), previa=(%d,%d)): ni siquiera alcanza el bloque pan ni la cadena", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if colDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UICollectionView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", colDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 216 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,216) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C1 por producción vía Ejecutar en
	// terminada: la captura began REARMA el pan con origen C1
	// (resetea el anterior sin aplicar pan ni disparar, retorna
	// antes de incrementar e iniciar: Δ0/0) SIN seleccionar el
	// ítem nunca en ese tramo.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-coleccion: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) sel=(%d,%d)", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado rearmado en C1 (160,216) por la captura began", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panScroll=0x%X, esperado scroll del fixture 0x%X (rearme sobre el mismo scroll)", m.panScroll, scroll)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("el drenado del began seleccionó el ítem (sel=(%d,%d), previa=(%d,%d)), esperado intacto (los began no seleccionan ítems)", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	colDiagBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagBegan++
		}
	}
	if colDiagBegan != 0 {
		t.Fatalf("Diag UICollectionView tras drenar el began=%d, esperado 0 (el began no selecciona el ítem)", colDiagBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C1 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real la colección
	// SÍ corre para touchesEnded: selecciona el ítem destino
	// exactamente una vez, atribuida solo a este tramo de cierre.
	// Cierre del evento del delegate (bifurcación declarada desde
	// la cabecera): Ejecutar con presupuesto acotado (100 pasos)
	// y, solo si no termina ahí (medido con log en B164 para este
	// mismo delegate), SvcEventoFin de arnés rotulado como tal.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 216)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó el delegate de la colección en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-coleccion: via=%s pasos=%d activo=%v panActivo=%v sel=(%d,%d)", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if m.EventoActivo {
		t.Fatalf("el evento del delegate de la colección no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C1 rearmado)")
	}
	if vsCol.ColeccionSelSec != 0 || vsCol.ColeccionSelItem != itemDestino {
		t.Fatalf("selección tras cierre=(%d,%d), esperado destino (0,%d) (selección única solo por el cierre)", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, itemDestino)
	}
	colDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if colDiagTotal != 1 {
		t.Fatalf("Diag UICollectionView TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began seleccionaron el ítem)", colDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de colección retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; la única selección es la de la colección al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-coleccion: la guarda solo-began frena la sonda antes del bloque pan; el drenado rearme en C1 sin seleccionar y el ended de cierre selecciona el ítem una sola vez (via=%s)", viaCierre)
}

// TestIdleBeganColeccionOrigenPanActivoB198 (guarda solo-began
// con began pendiente EN EL ORIGEN sobre un ítem de
// UICollectionView y pan armado, tests-only salvo arreglo si la
// guarda o la vía medidas difieren): complemento en origen de
// B197 (began sobre colección con coords!=origen: la guarda
// frenaba antes del bloque pan y el drenado rearme en C1 sin
// seleccionar nunca el retenido) y simétrico con colección de
// B194 (began en el origen sobre tabla) y B190 (began en el
// origen sobre switch). NOTA DE NO-DISCRIMINACIÓN (condición de
// destino, incorporada desde el diseño): con coords==origen
// este pin NO discrimina observacionalmente la guarda
// solo-began frente a la combinación B158+guarda-no-ended —sin
// la guarda, la sub-rama de tap tampoco desarmaría con un began
// pendiente (su condición dyld.go:7558 exige sin pendiente o
// pendiente touchesEnded) y la guarda no-ended retornaría false
// antes de la cadena, dejando el mismo observable (pan armado
// intacto, Δ0/0)—; la atribución a la guarda solo-began vale por
// lectura del orden en esta rama (guard B143 dyld.go:7497-7508,
// guarda solo-began dyld.go:7516-7518, bloque pan :7519), no por
// discriminación del pin. Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(160,216) entregado directo sobre el
// scroll que ARMA el pan con origen C0 y cae ADEMÁS dentro de
// un ítem de la colección añadida al fixture verificado POR
// OBSERVABLE (geometría leída del modelo: colección
// (0,150,320,200) con rejilla de celdas 80x80, dentro del scroll
// (0,0,320,240) del fixture B115 —solape [150,240) en Y—; ítem
// destino re-derivado por la regla de esta rama
// (col=(x-effX)/80, filaGlobal=(y-effY)/80,
// ítem=filaGlobal*columnas+col == 2 en sección simple; selección
// previa capturada sin manipularla: sec=-1, ítem=-1;
// panScroll/origen leídos del modelo tras el armado; adjunto de
// refresh del escenario B115: con coords==origen la guarda no
// debe disparar el pull en ningún tramo); (b) evento ocupado
// abierto y segundo touchesBegan@C0 encolado SIN entregar por
// EnviarToque began con bucle ocupado, con coords IGUALES al
// origen exacto (x/y del ítem == panX0/panY0 asertadas en
// pre-sonda; espejo sel==touchesBegan verificado); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la GUARDA SOLO-BEGAN retorna false
// antes del bloque pan (atribución por lectura del orden, con la
// nota de no-discriminación de arriba): el pan SIGUE ARMADO con
// origen C0 intacto, y el ítem nunca se selecciona. Al drenar,
// el began retenido se entrega exactamente una vez y REARMA el
// pan con el MISMO origen C0 (la captura began resetea el pan
// anterior sin aplicar pan ni disparar, retorna antes de
// incrementar e iniciar: Δ0/0) SIN seleccionar el ítem nunca en
// ese tramo. El ended de cierre declarado a las mismas coords
// C0 (tap sin desplazamiento desde el origen rearmado) se
// entrega por producción y SÍ selecciona el ítem destino
// exactamente una vez, atribuida solo a ese tramo de cierre.
// Fixture declarado: colección añadida al fixture B115 por
// escritura directa del modelo con objeto libre 0x4600
// (distinto del 0x4300 del scroll del fixture B27, como en
// B195-B197) + stub ARM bx lr @0x7250 para el delegate de la
// colección (no ejercido en sonda ni en el drenado del began
// —la captura began retorna antes de todo despachador, como en
// B190/B194/B197—; ejercido solo en el cierre si Ejecutar
// alcanza su evento). Cierre del evento del delegate al cierre:
// bifurcación declarada desde esta cabecera —Ejecutar en
// terminada con presupuesto acotado (100 pasos) y, solo si no
// termina ahí (medido con log en B164/B197 para este mismo
// delegate), SvcEventoFin de arnés rotulado como tal—; la prosa
// de este test es condicional a la vía medida (nunca se afirma
// «drenado por producción» ni «el stub lo termina» para un
// cierre que no ocurrió por esa vía). Contraste en una frase:
// B194 fijó esta guarda en el origen con tabla (sonda sin
// consumo, rearme con el mismo origen al drenar sin seleccionar
// nunca el retenido); B197 fijó el began sobre colección con
// coords!=origen (guarda anterior al bloque pan, rearme en C1 al
// drenar sin seleccionar nunca el retenido); aquí el began en el
// origen sobre colección ni siquiera alcanza el bloque pan en
// la sonda y el ítem nunca se selecciona en ningún tramo del
// retenido, solo en el ended de cierre declarado.
func TestIdleBeganColeccionOrigenPanActivoB198(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7250, 0xE12FFF1E) // collectionView:didSelectItemAtIndexPath:: bx lr (ARM, solo en el cierre si Ejecutar lo alcanza)
	// Colección añadida al fixture (escritura directa del
	// modelo, declarada): UICollectionView (0,150,320,200) con
	// 6 títulos en rejilla simple.
	const colObj = 0x4600
	m.HLE.Instancias[colObj] = "UICollectionView"
	m.HLE.Instancias[0x6004] = "DelegadoColeccion"
	m.HLE.Metodos["DelegadoColeccion"] = map[string]uint32{"collectionView:didSelectItemAtIndexPath:": 0x7250}
	m.HLE.Vistas[colObj] = &VistaUI{Objeto: colObj, Clase: "UICollectionView", Rect: [4]float32{0, 150, 320, 200}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, ColeccionTitulos: []string{"Uno", "Dos", "Tres", "Cuatro", "Cinco", "Seis"}, ColeccionSelItem: -1, ColeccionSelSec: -1, ColeccionDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, colObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsCol := m.HLE.Vistas[colObj]
	if vsCol == nil || vsCol.Clase != "UICollectionView" || len(vsCol.ColeccionTitulos) != 6 {
		t.Fatalf("precondición vista colección=%+v, esperada UICollectionView con 6 títulos", vsCol)
	}
	if vsCol.Rect != [4]float32{0, 150, 320, 200} {
		t.Fatalf("precondición frame colección=%v, esperado (0,150,320,200)", vsCol.Rect)
	}
	if vsCol.ColeccionSelSec != -1 || vsCol.ColeccionSelItem != -1 {
		t.Fatalf("precondición selección colección=(%d,%d), esperado (-1,-1) capturada sin manipular", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	}
	selSecPrevia, selItemPrevio := vsCol.ColeccionSelSec, vsCol.ColeccionSelItem
	// C0=(160,216): dentro del frame de la colección y en el
	// ítem destino re-derivado por la regla de esta rama
	// (sección simple: col=(x-effX)/anchoCelda,
	// filaGlobal=(y-effY)/altoCelda, ítem=filaGlobal*columnas+col),
	// y dentro del scroll leído (origen común por camino real).
	effX, effY := vsCol.Rect[0], vsCol.Rect[1]
	cols := columnasColeccion(vsCol.Rect[2])
	colDestino := int((160 - effX) / float32(anchoCeldaColeccion))
	filaDestino := int((216 - effY) / float32(altoCeldaColeccion))
	itemDestino := filaDestino*cols + colDestino
	if !(160 >= vsCol.Rect[0] && 160 <= vsCol.Rect[0]+vsCol.Rect[2] && 216 >= vsCol.Rect[1] && 216 <= vsCol.Rect[1]+vsCol.Rect[3]) {
		t.Fatalf("precondición: C0=(160,216) fuera del frame de la colección leído %v", vsCol.Rect)
	}
	if cols != 4 || colDestino != 2 || filaDestino != 0 || itemDestino != 2 || itemDestino >= len(vsCol.ColeccionTitulos) {
		t.Fatalf("precondición: ítem destino re-derivado=(cols=%d col=%d fila=%d ítem=%d), esperado (4,2,0,2) válido", cols, colDestino, filaDestino, itemDestino)
	}
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(160 >= scrollVista.Rect[0] && 160 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 216 >= scrollVista.Rect[1] && 216 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(160,216) fuera del frame del scroll leído %v (sin solape scroll/colección no hay origen común)", scrollVista.Rect)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 216)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("precondición: el began en C0 en el solape scroll/colección no armó el pan como en B182/B183 (panActivo=%v origen=(%v,%v)), esperado true (160,216)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C0 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 216) // segundo began@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=(%d,%d)",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selSecPrevia, selItemPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,216) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C0", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != m.panX0 || it.y != m.panY0 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began en el origen (%v,%v) sin bypass, x/y del ítem iguales al origen leído", it, m.panX0, m.panY0)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,216)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("precondición: selección pre-sonda=(%d,%d), esperado previo (%d,%d) intacto", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, colDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || colDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UICollectionView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, colDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan (coords==origen es irrelevante aquí: la
	// guarda precede a toda rama del bloque pan; nota de
	// no-discriminación en la cabecera: el observable no
	// discrimina la guarda frente a B158+guarda-no-ended, la
	// atribución vale por lectura del orden).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, colDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagSonda++
		}
	}
	t.Logf("tras sonda began-coleccion-origen: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d colDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=(%d,%d)",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, colDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began, esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("la sonda seleccionó el ítem pese a la guarda solo-began (sel=(%d,%d), previa=(%d,%d)): ni siquiera alcanza el bloque pan ni la cadena", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if colDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UICollectionView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", colDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 216 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 216 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,216) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C0 por producción vía Ejecutar en
	// terminada: la captura began REARMA el pan con el MISMO
	// origen C0 (resetea el anterior sin aplicar pan ni
	// disparar, retorna antes de incrementar e iniciar: Δ0/0)
	// SIN seleccionar el ítem nunca en ese tramo.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-coleccion-origen: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) sel=(%d,%d)", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 216 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado rearmado con el MISMO origen C0 (160,216) por la captura began", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("tras drenar el began: panScroll=0x%X, esperado scroll del fixture 0x%X (rearme sobre el mismo scroll)", m.panScroll, scroll)
	}
	if vsCol.ColeccionSelSec != selSecPrevia || vsCol.ColeccionSelItem != selItemPrevio {
		t.Fatalf("el drenado del began seleccionó el ítem (sel=(%d,%d), previa=(%d,%d)), esperado intacto (los began no seleccionan ítems)", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, selSecPrevia, selItemPrevio)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	colDiagBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagBegan++
		}
	}
	if colDiagBegan != 0 {
		t.Fatalf("Diag UICollectionView tras drenar el began=%d, esperado 0 (el began no selecciona el ítem)", colDiagBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0 (tap sin desplazamiento
	// desde el origen rearmado). En la entrega real la colección
	// SÍ corre para touchesEnded: selecciona el ítem destino
	// exactamente una vez, atribuida solo a este tramo de cierre.
	// Cierre del evento del delegate (bifurcación declarada desde
	// la cabecera): Ejecutar con presupuesto acotado (100 pasos)
	// y, solo si no termina ahí (medido con log en B164/B197 para
	// este mismo delegate), SvcEventoFin de arnés rotulado como
	// tal.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 216)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó el delegate de la colección en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-coleccion-origen: via=%s pasos=%d activo=%v panActivo=%v sel=(%d,%d)", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsCol.ColeccionSelSec, vsCol.ColeccionSelItem)
	if m.EventoActivo {
		t.Fatalf("el evento del delegate de la colección no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras el ended de cierre, esperado cerrado (tap sin desplazamiento desde C0 rearmado)")
	}
	if vsCol.ColeccionSelSec != 0 || vsCol.ColeccionSelItem != itemDestino {
		t.Fatalf("selección tras cierre=(%d,%d), esperado destino (0,%d) (selección única solo por el cierre)", vsCol.ColeccionSelSec, vsCol.ColeccionSelItem, itemDestino)
	}
	colDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UICollectionView 0x") {
			colDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if colDiagTotal != 1 {
		t.Fatalf("Diag UICollectionView TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began seleccionaron el ítem)", colDiagTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de colección retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; la única selección es la de la colección al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-coleccion-origen: la guarda solo-began frena la sonda antes del bloque pan (atribucion por lectura del orden; nota de no-discriminacion en la cabecera); el drenado rearme con el mismo C0 sin seleccionar y el ended de cierre selecciona el ítem una sola vez (via=%s)", viaCierre)
}

// TestIdleEndedSliderPanActivoB199 (precedencia del bloque pan
// con ended pendiente sobre un UISlider y pan armado,
// coords != origen, tests-only salvo arreglo si la precedencia
// medida difiere): complemento con slider de B195 (ended sobre
// colección: el bloque pan consume+extrae sin seleccionar
// nunca) y B173/B179/B191 (precedencia para botón/tab/tabla).
// Secuencia real sin manipular latch/panActivo: (a)
// began@C0=(160,40) entregado directo sobre el scroll que ARMA
// el pan (origen leído de panX0/panY0, panScroll leído; adjunto
// de refresh del escenario B115/B195: el disparo del pull en la
// sonda es la evidencia fuerte junto al offset); (b) evento
// ocupado abierto y touchesEnded@C1=(160,166) encolado SIN
// entregar por EnviarToque ended con bucle ocupado, DENTRO del
// frame efectivo del UISlider añadido al fixture verificado POR
// OBSERVABLE (geometría leída del modelo: slider (20,150,200,32)
// con rango 0..100; C1 dentro re-derivado de esos campos: sin
// pan, el despachador fijaría el valor proporcional frac=0.7
// (70), distinto del previo; valor PREVIO capturado sin
// manipularlo: 25) y con coords != origen (dy=126>60 desde C0,
// declarado: ejerce la rama de consumo con disparo de
// pullrefresh por el adjunto como evidencia fuerte); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la rama de consumo del bloque pan
// (anterior a guarda/cadena/fallback) aplica pan con C1
// (dispara el pull una vez), cierra el pan como ended
// consumido, EXTRAE el ended por sel+coords (B138) y retorna
// true sin iniciar evento — la cadena idle (slider/…) ni se
// alcanza y el slider NUNCA se captura en todo el escenario
// (valor intacto). Fixture declarado: slider añadido al fixture
// B115 por escritura directa del modelo con objeto libre 0x4700
// (distinto del 0x4300 del scroll del fixture B27, como en
// B195-B198; vista UISlider (20,150,200,32) rango 0..100 valor
// 25, target/acción registrados con stub ARM bx lr @0x7400 no
// ejercido: la acción ni se inicia en la sonda ni al drenar
// —el ítem ya extraído—). Contraste en una frase: B165 fijó
// este mismo escenario de ended-sobre-slider SIN pan consumido
// por la cadena sin captura (valor fijado vía
// despacharSliderUIKit + extracción tras consumo); B195 fijó la
// precedencia para colección (bloque pan consume+extrae sin
// seleccionar nunca); aquí el único cambio de estado es
// panActivo=true con coords!=origen y el consumidor pasa a ser
// el bloque pan, anterior en la ruta a guarda
// solo-began/cadena/fallback, sin capturar nunca el slider.
func TestIdleEndedSliderPanActivoB199(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Slider añadido al fixture (escritura directa del modelo,
	// declarada): UISlider (20,150,200,32) rango 0..100 valor 25.
	const slObj = 0x4700
	m.HLE.Instancias[slObj] = "UISlider"
	m.HLE.Instancias[0x6004] = "DelegadoSlider"
	m.HLE.Metodos["DelegadoSlider"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[slObj] = &VistaUI{Objeto: slObj, Clase: "UISlider", Rect: [4]float32{20, 150, 200, 32}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SliderMinimo: 0, SliderMaximo: 100, SliderValor: 25, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, slObj)
	// Geometría/valor leídos POR OBSERVABLE del modelo:
	vsSlider := m.HLE.Vistas[slObj]
	if vsSlider == nil || vsSlider.Clase != "UISlider" {
		t.Fatalf("precondición vista slider=%+v, esperada UISlider", vsSlider)
	}
	if vsSlider.Rect != [4]float32{20, 150, 200, 32} {
		t.Fatalf("precondición frame slider=%v, esperado (20,150,200,32)", vsSlider.Rect)
	}
	if vsSlider.SliderDeshabilitado {
		t.Fatal("precondición: slider deshabilitado en el modelo, esperado habilitado")
	}
	valorPrevio := vsSlider.SliderValor
	// C1=(160,166) dentro del frame leído; sin pan fijaría 70
	// (frac=(160-20)/200=0.7 sobre rango 0..100), != previo 25.
	if !(160 >= vsSlider.Rect[0] && 160 <= vsSlider.Rect[0]+vsSlider.Rect[2] && 166 >= vsSlider.Rect[1] && 166 <= vsSlider.Rect[1]+vsSlider.Rect[3]) {
		t.Fatalf("precondición: C1=(160,166) fuera del frame del slider leído %v", vsSlider.Rect)
	}
	fracC1 := (160 - vsSlider.Rect[0]) / vsSlider.Rect[2]
	valorSiDespachara := vsSlider.SliderMinimo + fracC1*(vsSlider.SliderMaximo-vsSlider.SliderMinimo)
	if valorSiDespachara == valorPrevio {
		t.Fatalf("precondición: C1 fijaría el mismo valor previo %v (sin discriminación posible)", valorPrevio)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, ended@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 160, 166) // ended@C1 encolado sin entregar (dy=126>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, valorPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 160 || it.y != 166 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (160,166) sin bypass dentro del slider, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 166 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (160,166)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("precondición: SliderValor pre-sonda=%v, esperado previo %v intacto", vsSlider.SliderValor, valorPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, sliderDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || sliderDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, sliderDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el slider ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, sliderDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagSonda++
		}
	}
	t.Logf("tras sonda slider-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d sliderDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d valor=%v sliderActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, sliderDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSlider.SliderValor, m.sliderActivo)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=126>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como ended")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 || m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente previo %v (en el tope, dy descendente clampea a 0)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("la sonda capturó/fijó el slider pese a la precedencia del bloque pan (valor=%v, previo=%v, C1 fijaría %v): la cadena ni se alcanza", vsSlider.SliderValor, valorPrevio, valorSiDespachara)
	}
	if m.sliderActivo {
		t.Fatal("sliderActivo=true tras la sonda, esperado false (el slider nunca se capturó)")
	}
	if sliderDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", sliderDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del slider), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: la rama de consumo extrae el ended por sel+coords (B138)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Cierre por producción vía Ejecutar en terminada: no queda
	// nada en cola ni evento iniciado por la sonda, así que el
	// bucle sale en 0 pasos ASERTADOS sin afirmar drenado alguno
	// sobre un evento inexistente; el slider nunca cambia.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre slider-pan-activo: pasos=%d activo=%v cola=%d valor=%v", pasos, m.EventoActivo, len(m.colaToques), vsSlider.SliderValor)
	if pasos != 0 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 0 medidos (conteo asertado, no solo logueado: nada en cola ni evento iniciado)", pasos)
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("el valor del slider cambió al cerrar (valor=%v, previo=%v), esperado intacto en todo el escenario", vsSlider.SliderValor, valorPrevio)
	}
	sliderDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if sliderDiagTotal != 0 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 0 en todo el escenario (el slider nunca se capturó)", sliderDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-slider-pan-activo: el bloque pan precede a la cadena, consume+extrae y dispara una vez; el slider nunca se captura")
}

// TestIdleMovedSliderPanActivoB200 (precedencia del bloque pan
// con moved pendiente sobre un UISlider y pan armado,
// coords != origen, tests-only salvo arreglo si la precedencia
// medida difiere): complemento con slider de B196 (moved sobre
// colección con pan: consume sin extraer, drenado genérico sin
// seleccionar) y B192 (moved sobre tabla con pan). Secuencia
// real sin manipular latch/panActivo: (a) began@C0=(160,40)
// entregado directo sobre el scroll que ARMA el pan (origen
// leído de panX0/panY0, panScroll leído; adjunto de refresh del
// escenario B115/B196/B199: el disparo del pull en la sonda es
// la evidencia fuerte junto al offset); (b) evento ocupado
// abierto y touchesMoved@C1=(160,166) encolado SIN entregar por
// EnviarToque moved con bucle ocupado, DENTRO del frame
// efectivo del UISlider añadido al fixture verificado POR
// OBSERVABLE (geometría leída del modelo: slider (20,150,200,32)
// con rango 0..100; C1 dentro re-derivado de esos campos: sin
// pan, un ended fijaría el valor proporcional frac=0.7 (70),
// distinto del previo; valor PREVIO capturado sin manipularlo:
// 25) y con coords != origen (dy=126>60 desde C0, declarado:
// ejerce la rama de consumo con disparo de pullrefresh por el
// adjunto); (c) cierre sin preservar ⇒ terminada con latch
// liberado B138 por camino real. MEDIDO esperado: la rama de
// consumo del bloque pan (anterior a guarda/cadena/fallback)
// aplica pan con C1 (dispara el pull una vez), cierra el pan
// como gesto consumido también para moved (panActivo=false
// incondicional en la rama), y la extracción por sel
// touchesEnded+coords excluyendo bypass NO encuentra candidato
// (el pendiente es moved: el ítem queda intacto en cola,
// espejo recalculado a él); retorna true sin iniciar evento —
// la cadena idle (slider/…) ni se alcanza y el slider NUNCA se
// captura. Al drenar, el moved se entrega exactamente una vez
// por la cadena genérica con el pan ya cerrado por la sonda
// (IMP moved de VistaPrueba, endpoint con handler que
// incrementa ToquesEntregados sin sumar EventosBucle en este
// tramo, dyld.go:5577-5580) SIN capturar el slider nunca (sin
// sliderActivo, moved no fija valor —dyld.go:5265 exige captura
// armada y aquí nunca se arma—; la cadena de envío solo-ended
// tampoco lo alcanza). Sin ended de cierre afirmado en
// este escenario (como en B196): la secuencia termina con el
// drenado del moved —cola vacía, valor intacto—; ningún tramo
// captura el slider de principio a fin. Fixture declarado:
// slider añadido al fixture B115 por escritura directa del
// modelo con objeto libre 0x4700 (distinto del 0x4300 del
// scroll del fixture B27, como en B199; vista UISlider
// (20,150,200,32) rango 0..100 valor 25, target/acción
// registrados) + stubs: Thumb bx lr 0x4770@0x7100 para el IMP
// moved de VistaPrueba (ejercido al drenar por la cadena
// genérica con handler, como en B192/B196) y ARM bx lr @0x7400
// para la acción del slider (no ejercido: ni la sonda ni el
// drenado la inician). Cierre del evento genérico: SOLO
// Ejecutar en terminada, sin rama fallback de arnés en el
// código (condición de destino en B189): aserción de pasos
// incondicional (pasos==3 medido, Fatal si difiere). Contraste
// en una frase: B196 fijó el moved sobre COLECCIÓN con pan
// (consumo sin extracción, drenado genérico sin seleccionar);
// B199 fijó el ended sobre SLIDER con pan consumido+extraído
// sin capturar nunca; aquí el moved sobre slider ni se captura
// en la sonda ni al drenar, y el slider nunca cambia en ningún
// tramo del retenido.
func TestIdleMovedSliderPanActivoB200(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb, ejercido solo al drenar por la cadena generica)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Slider añadido al fixture (escritura directa del modelo,
	// declarada): UISlider (20,150,200,32) rango 0..100 valor 25.
	const slObj = 0x4700
	m.HLE.Instancias[slObj] = "UISlider"
	m.HLE.Instancias[0x6004] = "DelegadoSlider"
	m.HLE.Metodos["DelegadoSlider"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[slObj] = &VistaUI{Objeto: slObj, Clase: "UISlider", Rect: [4]float32{20, 150, 200, 32}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SliderMinimo: 0, SliderMaximo: 100, SliderValor: 25, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, slObj)
	// Geometría/valor leídos POR OBSERVABLE del modelo:
	vsSlider := m.HLE.Vistas[slObj]
	if vsSlider == nil || vsSlider.Clase != "UISlider" {
		t.Fatalf("precondición vista slider=%+v, esperada UISlider", vsSlider)
	}
	if vsSlider.Rect != [4]float32{20, 150, 200, 32} {
		t.Fatalf("precondición frame slider=%v, esperado (20,150,200,32)", vsSlider.Rect)
	}
	if vsSlider.SliderDeshabilitado {
		t.Fatal("precondición: slider deshabilitado en el modelo, esperado habilitado")
	}
	valorPrevio := vsSlider.SliderValor
	// C1=(160,166) dentro del frame leído; sin pan, un ended
	// fijaría 70 (frac=(160-20)/200=0.7 sobre rango 0..100),
	// != previo 25.
	if !(160 >= vsSlider.Rect[0] && 160 <= vsSlider.Rect[0]+vsSlider.Rect[2] && 166 >= vsSlider.Rect[1] && 166 <= vsSlider.Rect[1]+vsSlider.Rect[3]) {
		t.Fatalf("precondición: C1=(160,166) fuera del frame del slider leído %v", vsSlider.Rect)
	}
	fracC1 := (160 - vsSlider.Rect[0]) / vsSlider.Rect[2]
	valorSiDespachara := vsSlider.SliderMinimo + fracC1*(vsSlider.SliderMaximo-vsSlider.SliderMinimo)
	if valorSiDespachara == valorPrevio {
		t.Fatalf("precondición: C1 fijaría el mismo valor previo %v (sin discriminación posible)", valorPrevio)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, moved@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 160, 166) // moved@C1 encolado sin entregar (dy=126>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, valorPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 160 || it.y != 166 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (160,166) sin bypass dentro del slider, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 166 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,166)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("precondición: SliderValor pre-sonda=%v, esperado previo %v intacto", vsSlider.SliderValor, valorPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, sliderDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || sliderDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, sliderDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el slider ni se alcanza. La extracción
	// touchesEnded+coords no halla candidato (pendiente moved).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, sliderDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagSonda++
		}
	}
	t.Logf("tras sonda moved-slider-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d sliderDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d valor=%v sliderActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, sliderDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSlider.SliderValor, m.sliderActivo)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=126>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como gesto (tambien para moved)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 || m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente previo %v (en el tope, dy descendente clampea a 0)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("la sonda capturó/fijó el slider pese a la precedencia del bloque pan (valor=%v, previo=%v, C1 fijaría %v): la cadena ni se alcanza", vsSlider.SliderValor, valorPrevio, valorSiDespachara)
	}
	if m.sliderActivo {
		t.Fatal("sliderActivo=true tras la sonda, esperado false (el slider nunca se capturó)")
	}
	if sliderDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", sliderDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del slider), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 166 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto (la extracción touchesEnded no halla candidato: el pendiente es moved)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 166 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (160,166) recalculado al moved intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el moved
	// retenido ya no tiene pan (cerrado por la sonda), así que se
	// entrega exactamente una vez por la cadena genérica con
	// handler (endpoint de enviarToqueSelector que inicia el
	// evento del IMP e incrementa ToquesEntregados sin sumar
	// EventosBucle en este tramo: dyld.go:5498-5501, medido en
	// B187/B192/B196) SIN capturar el slider nunca (solo
	// touchesEnded corre el despachador de slider). Sin rama
	// fallback de arnés en el código: el evento genérico se
	// cierra SOLO por Ejecutar y los pasos quedan asertados de
	// forma incondicional a su valor medido (3).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado moved-slider-pan-activo: via=Ejecutar-en-terminada pasos=%d activo=%v cola=%d valor=%v", pasos, m.EventoActivo, len(m.colaToques), vsSlider.SliderValor)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if pasos != 3 {
		t.Fatalf("pasos del drenado=%d, esperado exactamente 3 medidos (conteo asertado incondicional, sin fallback de arnés)", pasos)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("el drenado del moved cambió el valor del slider (valor=%v, previo=%v), esperado intacto (los moved no capturan sliders)", vsSlider.SliderValor, valorPrevio)
	}
	if m.sliderActivo {
		t.Fatal("sliderActivo=true tras el drenado, esperado false (el slider nunca se capturó)")
	}
	sliderDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if sliderDiagTotal != 0 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 0 en todo el escenario (el slider nunca se capturó)", sliderDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado exactamente 1 (endpoint genérico con handler incrementa al entregar el moved)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 0 (el endpoint genérico de enviarToqueSelector inicia sin sumar EventosBucle, dyld.go:5498-5501, medido)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado genérico)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado 0 en este contador)", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado por el consumo de la sonda (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-moved-slider-pan-activo: el bloque pan precede a la cadena, consume sin extraer el moved y dispara una vez; el drenado generico entrega una vez sin capturar nunca (via=Ejecutar-en-terminada, pasos=3)")
}

// TestIdleBeganSliderPanActivoB201 (guarda solo-began con began
// pendiente sobre un UISlider y pan armado, coords != origen,
// tests-only salvo arreglo si la guarda o la vía medidas
// difieren): complemento con slider de B197 (began sobre
// colección con pan: guarda anterior al bloque pan, rearme en
// C1 al drenar sin seleccionar nunca el retenido) y B181 (began
// sobre tab con pan). DESVIACIÓN DECLARADA frente a la premisa
// de rearme del texto encargado (fijada por lectura antes de
// montar, según el refuerzo): al drenar el began@C1 el pan NO
// se rearma — la captura began de slider
// (enviarToqueSelector, dyld.go:5165-5183: «began sobre un
// UISlider lo captura ANTES que el pan de scroll»,
// dyld.go:5158-5164) precede a la captura de pan
// (dyld.go:5360) y retorna antes de ella: el drenado CAPTURA el
// slider (sliderActivo=true, Diag de gesto iniciado, valor aún
// intacto porque «began solo no aplica valor»,
// dyld.go:5162-5164) y el pan queda armado SIN rearmar (origen
// C0 intacto, sin aplicar pan: la captura de slider retorna
// antes del bloque de pan). La sonda sí cumple la premisa
// encargada (guarda solo-began anterior al bloque pan, slider
// no capturado en la sonda). Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(160,40) entregado directo
// sobre el scroll que ARMA el pan (origen leído de panX0/panY0,
// panScroll leído; adjunto de refresh del escenario B115: con
// dy>umbral la sonda NO debe disparar el pull —arranques==0 con
// adjunto es observable y refuerza que la guarda frena antes del
// bloque pan—); (b) evento ocupado abierto y segundo
// touchesBegan@C1=(160,166) encolado SIN entregar por
// EnviarToque began con bucle ocupado, DENTRO del frame
// efectivo del UISlider añadido al fixture verificado POR
// OBSERVABLE (geometría leída del modelo: slider (20,150,200,32)
// con rango 0..100; C1 dentro re-derivado de esos campos: un
// ended fijaría el valor proporcional frac=0.7 (70), distinto
// del previo; valor PREVIO capturado sin manipularlo: 25) y con
// coords != origen (dy=126>60 desde C0, declarado); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO en sonda: la GUARDA SOLO-BEGAN retorna false
// antes del bloque pan (verificada por lectura en esta rama tras
// el guard B143 y antes del bloque pan: dyld.go:7516-7518): el
// pan SIGUE ARMADO con origen C0 intacto pese a dy>umbral con
// adjunto, y el slider NO se captura en la sonda
// (sliderActivo==false). MEDIDO al drenar (desviación declarada
// arriba): la captura began de slider toma el gesto
// (sliderActivo=true leído, Diag UISlider gesto iniciado,
// valor intacto, Δ0/0) y el pan NO se rearme (origen C0 intacto
// leído: la captura retorna antes del bloque de pan). El ended
// de cierre declarado a las mismas coords C1 se entrega por
// producción con sliderActivo armado: fija el valor una vez por
// la vía de sliderActivo (aplicarSliderDesdeX absoluto,
// dyld.go:5191-5195: 25->70 exactamente una vez, atribuida solo
// a ese tramo), sin disparo espurio del pull. Fixture declarado:
// slider añadido al fixture B115 por escritura directa del
// modelo con objeto libre 0x4700 (distinto del 0x4300 del
// scroll del fixture B27, como en B199/B200; vista UISlider
// (20,150,200,32) rango 0..100 valor 25, target/acción
// registrados) + stub ARM bx lr @0x7400 para la acción
// valueChanged (no ejercido en sonda; ejercido en el cierre si
// Ejecutar alcanza su evento). Cierre del evento valueChanged
// al cierre: bifurcación declarada desde esta cabecera
// —Ejecutar en terminada con presupuesto acotado (100 pasos) y,
// solo si no termina ahí (medido con log en B165 para esta
// misma acción), SvcEventoFin de arnés rotulado como tal—; la
// prosa de este test es condicional a la vía medida (nunca se
// afirma «drenado por producción» ni «el stub lo termina» para
// un cierre que no ocurrió por esa vía). Contraste en una
// frase: B197 fijó esta guarda con colección (coords!=origen:
// frena antes del bloque pan, rearme en C1 al drenar sin
// seleccionar nunca el retenido); B200 fijó el moved sobre
// slider con pan (bloque pan consume sin extraer, slider nunca
// capturado); aquí el began sobre slider ni siquiera alcanza
// el bloque pan en la sonda, y al drenar la captura began de
// slider (anterior a la de pan) toma el gesto sin fijar valor
// todavía: el valor solo cambia una vez, en el ended de cierre
// declarado.
func TestIdleBeganSliderPanActivoB201(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, solo en el cierre si Ejecutar lo alcanza)
	// Slider añadido al fixture (escritura directa del modelo,
	// declarada): UISlider (20,150,200,32) rango 0..100 valor 25.
	const slObj = 0x4700
	m.HLE.Instancias[slObj] = "UISlider"
	m.HLE.Instancias[0x6004] = "DelegadoSlider"
	m.HLE.Metodos["DelegadoSlider"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[slObj] = &VistaUI{Objeto: slObj, Clase: "UISlider", Rect: [4]float32{20, 150, 200, 32}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SliderMinimo: 0, SliderMaximo: 100, SliderValor: 25, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, slObj)
	// Geometría/valor leídos POR OBSERVABLE del modelo:
	vsSlider := m.HLE.Vistas[slObj]
	if vsSlider == nil || vsSlider.Clase != "UISlider" {
		t.Fatalf("precondición vista slider=%+v, esperada UISlider", vsSlider)
	}
	if vsSlider.Rect != [4]float32{20, 150, 200, 32} {
		t.Fatalf("precondición frame slider=%v, esperado (20,150,200,32)", vsSlider.Rect)
	}
	if vsSlider.SliderDeshabilitado {
		t.Fatal("precondición: slider deshabilitado en el modelo, esperado habilitado")
	}
	valorPrevio := vsSlider.SliderValor
	// C1=(160,166) dentro del frame leído; un ended fijaría 70
	// (frac=(160-20)/200=0.7 sobre rango 0..100), != previo 25.
	if !(160 >= vsSlider.Rect[0] && 160 <= vsSlider.Rect[0]+vsSlider.Rect[2] && 166 >= vsSlider.Rect[1] && 166 <= vsSlider.Rect[1]+vsSlider.Rect[3]) {
		t.Fatalf("precondición: C1=(160,166) fuera del frame del slider leído %v", vsSlider.Rect)
	}
	fracC1 := (160 - vsSlider.Rect[0]) / vsSlider.Rect[2]
	valorSiDespachara := vsSlider.SliderMinimo + fracC1*(vsSlider.SliderMaximo-vsSlider.SliderMinimo)
	if valorSiDespachara == valorPrevio {
		t.Fatalf("precondición: C1 fijaría el mismo valor previo %v (sin discriminación posible)", valorPrevio)
	}
	// (a) Began directo en C0 que arma el pan sobre el scroll.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	// (b)+(c): ocupado, segundo began@C1 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 166) // segundo began@C1 encolado sin entregar (dy=126>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, valorPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 160 || it.y != 166 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (160,166) sin bypass dentro del slider, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 166 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,166)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("precondición: SliderValor pre-sonda=%v, esperado previo %v intacto", vsSlider.SliderValor, valorPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, sliderDiag0, gesto0 := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiag0++
		}
		if strings.Contains(e.Mensaje, "UISlider 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gesto0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || sliderDiag0 != 0 || gesto0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d gesto=%d, esperado 0/0/0/0 antes de la sonda", arranquesBase, controlUI0, sliderDiag0, gesto0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan pese a dy>umbral con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, sliderDiagSonda, gestoSonda := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagSonda++
		}
		if strings.Contains(e.Mensaje, "UISlider 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoSonda++
		}
	}
	t.Logf("tras sonda began-slider: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d sliderDiag=%d gesto=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d valor=%v sliderActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, sliderDiagSonda, gestoSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSlider.SliderValor, m.sliderActivo)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began (dy=126>60 con adjunto), esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("la sonda fijó el slider pese a la guarda solo-began (valor=%v, previo=%v): ni siquiera alcanza el bloque pan ni la cadena", vsSlider.SliderValor, valorPrevio)
	}
	if m.sliderActivo {
		t.Fatal("sliderActivo=true tras la sonda, esperado false (el slider no se capturó en la sonda)")
	}
	if sliderDiagSonda != 0 || gestoSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d gesto=%d UIControl=%d, esperado 0/0/0 (sin despacho en ningún eslabón)", sliderDiagSonda, gestoSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 166 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 166 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,166) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C1 por producción vía Ejecutar en
	// terminada (DESVIACIÓN DECLARADA en la cabecera): la
	// captura began de slider (dyld.go:5165-5183) precede a la de
	// pan (dyld.go:5360) y toma el gesto sin fijar valor
	// (dyld.go:5162-5164): sliderActivo=true, Diag de gesto
	// iniciado, valor intacto, Δ0/0, y el pan NO se rearme
	// (origen C0 intacto: la captura retorna antes del bloque
	// de pan).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-slider: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) valor=%v sliderActivo=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsSlider.SliderValor, m.sliderActivo)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.sliderActivo {
		t.Fatal("tras drenar el began: sliderActivo=false, esperado true (la captura began de slider precede a la de pan, dyld.go:5165-5183; desviación declarada)")
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("el drenado del began fijó el valor del slider (valor=%v, previo=%v), esperado intacto (began solo no aplica valor, dyld.go:5162-5164)", vsSlider.SliderValor, valorPrevio)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado sigue armado SIN rearmar con origen C0 intacto (la captura de slider retorna antes del bloque de pan; desviación declarada)", m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	gestoBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISlider 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBegan++
		}
	}
	if gestoBegan != 1 {
		t.Fatalf("Diag UISlider gesto iniciado tras drenar el began=%d, esperado exactamente 1 atribuido al drenado (captura began de slider, dyld.go:5181)", gestoBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C1. Con sliderActivo
	// armado, la vía de sliderActivo fija el valor una vez
	// (aplicarSliderDesdeX, dyld.go:5191-5195: absoluto
	// frac=0.7 => 70, distinto del previo 25), atribuida solo a
	// este tramo. Cierre del evento valueChanged (bifurcación
	// declarada desde la cabecera): Ejecutar con presupuesto
	// acotado (100 pasos) y, solo si no termina ahí (medido con
	// log en B165 para esta misma acción), SvcEventoFin de arnés
	// rotulado como tal.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 166)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó la acción del slider en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-slider: via=%s pasos=%d activo=%v panActivo=%v valor=%v sliderActivo=%v", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsSlider.SliderValor, m.sliderActivo)
	if m.EventoActivo {
		t.Fatalf("el evento valueChanged del slider no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.sliderActivo {
		t.Fatal("sliderActivo sigue true tras el ended de cierre, esperado false (la vía de sliderActivo lo libera, dyld.go:5193)")
	}
	if vsSlider.SliderValor != valorSiDespachara {
		t.Fatalf("SliderValor tras cierre=%v, esperado exactamente %v fijado una vez solo por el cierre (frac de C1)", vsSlider.SliderValor, valorSiDespachara)
	}
	// Condición menor del crítico B201 (opcional adoptada): el pan
	// queda armado con el origen C0 intacto tras el cierre (nunca
	// rearmado a C1 ni cerrado en este escenario: la captura de
	// slider retornó antes del bloque de pan en drenado y cierre).
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("pan tras cierre: panActivo=%v origen=(%v,%v), esperado armado con origen C0=(160,40) intacto (nunca rearmado)", m.panActivo, m.panX0, m.panY0)
	}
	sliderDiagTotal, arranquesTotal, controlUITotal, gestoTotal := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "UISlider 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoTotal++
		}
	}
	if sliderDiagTotal != 1 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began fijaron valor)", sliderDiagTotal)
	}
	if gestoTotal != 1 {
		t.Fatalf("Diag UISlider gesto TOTAL=%d, esperado exactamente 1 atribuido solo al drenado del began (captura de slider)", gestoTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (valueChanged incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de sliderActivo retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único cambio de valor es el del slider al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-slider: la guarda solo-began frena la sonda antes del bloque pan; el drenado captura el slider sin fijar valor (desviacion declarada: captura de slider anterior a la de pan) y el ended de cierre fija el valor una sola vez (via=%s)", viaCierre)
}

// TestIdleBeganSliderOrigenPanActivoB202 (guarda solo-began con
// began pendiente EN EL ORIGEN sobre un UISlider, vía
// alternativa honesta declarada, tests-only salvo arreglo si la
// traza medida difiere): complemento en origen de B201 (began
// sobre slider con coords!=origen: guarda anterior al bloque pan
// en la sonda; al drenar la captura began de slider —anterior a
// la de pan— tomó el gesto sin fijar valor y el pan conservó
// C0) y simétrico con slider de B198 (began en el origen sobre
// colección) y B194 (began en el origen sobre tabla).
// DESVIACIÓN DE PREMISA DECLARADA en el primer informe
// (confirmada por lectura antes de montar): con C0 dentro del
// slider, el PRIMER began lo captura el slider
// (enviarToqueSelector, dyld.go:5165-5183: la captura began de
// slider precede a la de pan dyld.go:5360, medido en B201), así
// que el pan NUNCA arma con origen C0 dentro del slider por la
// vía real —el escenario «pan armado con origen dentro del
// slider» es inalcanzable sin forzar el modelo—. Vía alternativa
// honesta ejecutada: fijar ese hecho medido (primer began
// captura slider sin fijar valor y sin armar pan), la guarda
// solo-began en la sonda (anterior al bloque pan, verificada por
// lectura tras el guard B143: dyld.go:7516-7518), el drenado por
// recaptura de slider sin fijar valor, y el ended de cierre que
// fija el valor exactamente una vez. NOTA DE
// NO-DISCRIMINACIÓN (condición de destino, incorporada desde el
// diseño): con coords==origen (y aquí además sin pan armado)
// este pin NO discrimina observacionalmente la guarda
// solo-began frente a B158+guarda-no-ended —sin la guarda, el
// bloque pan se saltaría por panActivo==false (o la sub-rama de
// tap no desarmaría con began pendiente, dyld.go:7558) y la
// guarda no-ended retornaría con el mismo observable Δ0/0—; la
// atribución vale por lectura del orden (B143
// dyld.go:7497-7508, solo-began dyld.go:7516-7518, bloque pan
// dyld.go:7519). Sobre el no-rearme al drenar: con C0 dentro del
// slider el observable que lo discrimina es panActivo==false
// sostenido con panX0/panY0/panScroll a cero leídos (el pan
// nunca armó, así que no hay rearme que observar: declarado
// indeterminado por construcción más allá de ese hecho).
// Secuencia real sin manipular latch/panActivo: (a)
// began@C0=(160,166) entregado directo: la captura began de
// slider gana (sliderActivo=true, Diag gesto iniciado, valor
// intacto porque «began solo no aplica valor»,
// dyld.go:5162-5164) y el pan NO arma (panActivo=false leído:
// hecho medido central de este pin). Slider verificado POR
// OBSERVABLE (frame (20,150,200,32) leído del modelo, dentro del
// scroll (0,0,320,240) del fixture B115; C0 dentro re-derivado
// de esos campos: un ended fijaría frac=0.7 (70), distinto del
// previo 25 capturado sin manipular); adjunto de refresh del
// escenario B115 (ningún tramo debe disparar el pull:
// arranques==0 observable). (b) evento ocupado abierto y
// segundo touchesBegan@C0 encolado SIN entregar por
// EnviarToque began con bucle ocupado, con coords IGUALES al
// origen exacto (x/y del ítem == C0 secundario: el punto de la
// captura previa, 160,166, asertadas en pre-sonda; espejo
// sel==touchesBegan verificado). (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. MEDIDO en
// sonda: la GUARDA SOLO-BEGAN retorna false antes del bloque
// pan (atribución por lectura del orden, con la nota de
// no-discriminación de arriba): sin consumo (Δ0/0), sin captura
// nueva del slider (Diag gesto sin delta en la sonda —el gesto
// ya venía capturado del primer began—, valor intacto), began
// intacto en cola. MEDIDO al drenar: la captura began de slider
// recaptura el gesto sin fijar valor (Diag gesto ==2 en total:
// primer began + drenado; valor intacto; Δ0/0) y panActivo
// sigue false (nunca armó). El ended de cierre declarado a las
// mismas coords C0 se entrega por producción con sliderActivo
// armado y SÍ fija el valor exactamente una vez por esa vía
// (aplicarSliderDesdeX absoluto, dyld.go:5191-5195: 25->70,
// atribuida solo a ese tramo). Fixture declarado: slider
// añadido al fixture B115 por escritura directa del modelo con
// objeto libre 0x4700 (distinto del 0x4300 del scroll del
// fixture B27, como en B199-B201) + stub ARM bx lr @0x7400 para
// la acción valueChanged (ejercido solo en el cierre vía
// Ejecutar). Cierre del evento valueChanged al cierre:
// bifurcación declarada desde esta cabecera —Ejecutar en
// terminada con presupuesto acotado (100 pasos) y, solo si no
// termina ahí (medido con log), SvcEventoFin de arnés rotulado
// como tal (en B201 este mismo cierre terminó por Ejecutar en
// 2 pasos)—; la prosa es condicional a la vía medida. Contraste
// en una frase: B198 fijó esta guarda en el origen con
// colección (sonda sin consumo, rearme con el mismo origen al
// drenar sin seleccionar nunca el retenido); B201 fijó el began
// sobre slider con coords!=origen (guarda anterior al bloque
// pan; al drenar la captura de slider tomó el gesto sin fijar
// valor y el pan conservó C0); aquí el began en el origen sobre
// slider ni siquiera alcanza el bloque pan en la sonda —porque
// con C0 dentro del slider el pan nunca puede armar por la vía
// real— y el slider nunca fija valor en ningún tramo del
// retenido, solo en el ended de cierre declarado.
func TestIdleBeganSliderOrigenPanActivoB202(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, solo en el cierre via Ejecutar)
	// Slider añadido al fixture (escritura directa del modelo,
	// declarada): UISlider (20,150,200,32) rango 0..100 valor 25.
	const slObj = 0x4700
	m.HLE.Instancias[slObj] = "UISlider"
	m.HLE.Instancias[0x6004] = "DelegadoSlider"
	m.HLE.Metodos["DelegadoSlider"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[slObj] = &VistaUI{Objeto: slObj, Clase: "UISlider", Rect: [4]float32{20, 150, 200, 32}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SliderMinimo: 0, SliderMaximo: 100, SliderValor: 25, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, slObj)
	// Geometría/valor leídos POR OBSERVABLE del modelo:
	vsSlider := m.HLE.Vistas[slObj]
	if vsSlider == nil || vsSlider.Clase != "UISlider" {
		t.Fatalf("precondición vista slider=%+v, esperada UISlider", vsSlider)
	}
	if vsSlider.Rect != [4]float32{20, 150, 200, 32} {
		t.Fatalf("precondición frame slider=%v, esperado (20,150,200,32)", vsSlider.Rect)
	}
	if vsSlider.SliderDeshabilitado {
		t.Fatal("precondición: slider deshabilitado en el modelo, esperado habilitado (con deshabilitado no habría captura y este pin cambiaría de escenario)")
	}
	valorPrevio := vsSlider.SliderValor
	// C0=(160,166) dentro del frame del slider y del scroll
	// leídos; un ended fijaría 70 (frac=(160-20)/200=0.7 sobre
	// rango 0..100), != previo 25.
	if !(160 >= vsSlider.Rect[0] && 160 <= vsSlider.Rect[0]+vsSlider.Rect[2] && 166 >= vsSlider.Rect[1] && 166 <= vsSlider.Rect[1]+vsSlider.Rect[3]) {
		t.Fatalf("precondición: C0=(160,166) fuera del frame del slider leído %v", vsSlider.Rect)
	}
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(160 >= scrollVista.Rect[0] && 160 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 166 >= scrollVista.Rect[1] && 166 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(160,166) fuera del frame del scroll leído %v (sin solape scroll/slider no hay punto común)", scrollVista.Rect)
	}
	fracC0 := (160 - vsSlider.Rect[0]) / vsSlider.Rect[2]
	valorSiDespachara := vsSlider.SliderMinimo + fracC0*(vsSlider.SliderMaximo-vsSlider.SliderMinimo)
	if valorSiDespachara == valorPrevio {
		t.Fatalf("precondición: C0 fijaría el mismo valor previo %v (sin discriminación posible)", valorPrevio)
	}
	// (a) Primer began@C0 DENTRO del slider: la captura began
	// de slider (dyld.go:5165-5183) precede a la de pan
	// (dyld.go:5360): el pan NO arma (hecho medido central,
	// declarado en la cabecera). Se aserta tal cual.
	enviarPanB27(t, m, "began", 160, 166)
	t.Logf("tras primer began@C0 en slider: panActivo=%v origen=(%v,%v) sliderActivo=%v valor=%v activo=%v", m.panActivo, m.panX0, m.panY0, m.sliderActivo, vsSlider.SliderValor, m.EventoActivo)
	if m.panActivo {
		t.Fatal("el primer began dentro del slider armó el pan: contradice la traza leída (captura de slider dyld.go:5165 precede a la de pan dyld.go:5360); fijar como hecho medido distinto antes de seguir")
	}
	if !m.sliderActivo {
		t.Fatal("el primer began dentro del slider no capturó el slider (sliderActivo=false): contradice la captura began de slider dyld.go:5165-5183")
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("el primer began fijó valor=%v, esperado previo %v intacto (began solo no aplica valor, dyld.go:5162-5164)", vsSlider.SliderValor, valorPrevio)
	}
	// La captura began de slider no inicia evento: la cola debe
	// estar vacía y sin evento activo tras el primer began.
	if m.EventoActivo || len(m.colaToques) != 0 {
		t.Fatalf("tras el primer began: activo=%v cola=%+v, esperado false/vacía (captura sin iniciar evento ni encolar)", m.EventoActivo, m.colaToques)
	}
	// (b)+(c): ocupado, segundo began@C0 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 160, 166) // segundo began@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v sliderActivo=%v cola=%+v offsetY=%v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.sliderActivo, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, valorPrevio)
	// Pre-sonda completo (base exacta: gesto==1 del primer began):
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true, esperado false (el pan nunca armó: la captura de slider ganó el primer began, declarado)")
	}
	if !m.sliderActivo {
		t.Fatal("precondición: sliderActivo=false, esperado true del primer began (captura de slider vigente)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C0 retenido", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 160 || it.y != 166 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (160,166) sin bypass en el punto C0 de la captura previa", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 166 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,166)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("precondición: SliderValor pre-sonda=%v, esperado previo %v intacto", vsSlider.SliderValor, valorPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (ningún began armó pan aquí)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, sliderDiag0, gestoBase := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiag0++
		}
		if strings.Contains(e.Mensaje, "UISlider 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBase++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || sliderDiag0 != 0 || gestoBase != 1 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d gesto=%d, esperado exactamente 0/0/0/1 (el gesto es el primer began, declarado)", arranquesBase, controlUI0, sliderDiag0, gestoBase)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan (atribución por lectura del orden; nota de
	// no-discriminación en la cabecera).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, sliderDiagSonda, gestoSonda := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagSonda++
		}
		if strings.Contains(e.Mensaje, "UISlider 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoSonda++
		}
	}
	t.Logf("tras sonda began-slider-origen: refrescando=%v panActivo=%v sliderActivo=%v offsetY=%v arranques=%d UIControl=%d sliderDiag=%d gesto=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d valor=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.sliderActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, sliderDiagSonda, gestoSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSlider.SliderValor)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began, esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("panActivo=true tras la sonda, esperado sigue false (nunca armó: la captura de slider ganó el primer began, declarado)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("la sonda fijó el slider pese a la guarda solo-began (valor=%v, previo=%v)", vsSlider.SliderValor, valorPrevio)
	}
	if sliderDiagSonda != sliderDiag0 || gestoSonda != gestoBase || controlUISonda != controlUI0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d gesto=%d UIControl=%d, esperado sin delta sobre bases %d/%d/%d (sin captura ni despacho nuevos en la sonda)", sliderDiagSonda, gestoSonda, controlUISonda, sliderDiag0, gestoBase, controlUI0)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 160 || m.colaToques[0].y != 166 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 160 || m.colaToqueY != 166 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (160,166) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C0 retenido por producción vía Ejecutar
	// en terminada: la captura began de slider recaptura el
	// gesto sin fijar valor (Diag gesto ==2 en total: primer
	// began + este drenado; valor intacto; Δ0/0) y el pan sigue
	// sin armar (panActivo==false, panX0/panY0 a cero leídos:
	// el observable del no-rearme aquí es que nunca armó).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-slider-origen: pasos=%d activo=%v cola=%d panActivo=%v sliderActivo=%v valor=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.sliderActivo, vsSlider.SliderValor)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.sliderActivo {
		t.Fatal("tras drenar el began: sliderActivo=false, esperado true (la captura began de slider recapturó el gesto, dyld.go:5165-5183)")
	}
	if vsSlider.SliderValor != valorPrevio {
		t.Fatalf("el drenado del began fijó el valor del slider (valor=%v, previo=%v), esperado intacto (began solo no aplica valor, dyld.go:5162-5164)", vsSlider.SliderValor, valorPrevio)
	}
	if m.panActivo || m.panX0 != 0 || m.panY0 != 0 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado false/(0,0) (el pan nunca armó con C0 dentro del slider; no hay rearme que observar)", m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	gestoBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISlider 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBegan++
		}
	}
	if gestoBegan != 2 {
		t.Fatalf("Diag UISlider gesto iniciado tras drenar el began=%d, esperado exactamente 2 en total (primer began + este drenado, ambos por captura de slider)", gestoBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0. Con sliderActivo
	// armado, la vía de sliderActivo fija el valor una vez
	// (aplicarSliderDesdeX, dyld.go:5191-5195: absoluto
	// frac=0.7 => 70), atribuida solo a este tramo. Cierre del
	// evento valueChanged (bifurcación declarada desde la
	// cabecera): Ejecutar con presupuesto acotado (100 pasos)
	// y, solo si no termina ahí (medido con log), SvcEventoFin
	// de arnés rotulado como tal (en B201 este mismo cierre
	// terminó por Ejecutar en 2 pasos).
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 160, 166)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó la acción del slider en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-slider-origen: via=%s pasos=%d activo=%v panActivo=%v valor=%v sliderActivo=%v", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsSlider.SliderValor, m.sliderActivo)
	if m.EventoActivo {
		t.Fatalf("el evento valueChanged del slider no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.sliderActivo {
		t.Fatal("sliderActivo sigue true tras el ended de cierre, esperado false (la vía de sliderActivo lo libera, dyld.go:5193)")
	}
	if m.panActivo {
		t.Fatal("panActivo=true tras el cierre, esperado false sostenido (el pan nunca armó en este escenario, declarado)")
	}
	if vsSlider.SliderValor != valorSiDespachara {
		t.Fatalf("SliderValor tras cierre=%v, esperado exactamente %v fijado una vez solo por el cierre (frac de C0)", vsSlider.SliderValor, valorSiDespachara)
	}
	sliderDiagTotal, arranquesTotal, controlUITotal, gestoTotal := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			sliderDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "UISlider 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoTotal++
		}
	}
	if sliderDiagTotal != 1 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni primer began ni drenado fijaron valor)", sliderDiagTotal)
	}
	if gestoTotal != 2 {
		t.Fatalf("Diag UISlider gesto TOTAL=%d, esperado exactamente 2 (primer began + drenado del retenido, ambos captura de slider; la sonda no sumó ninguno)", gestoTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (ningún tramo armó pan ni disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (valueChanged incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de sliderActivo retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único cambio de valor es el del slider al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-slider-origen: el primer began dentro del slider lo captura sin armar pan (via alternativa declarada); la guarda solo-began frena la sonda sin consumo; el drenado recaptura sin fijar valor y el ended de cierre fija el valor una sola vez (via=%s)", viaCierre)
}

// TestIdleEndedStepperPanActivoB203 (precedencia del bloque
// pan con ended pendiente sobre un UIStepper y pan armado,
// coords != origen, tests-only salvo arreglo si la precedencia
// medida difiere): complemento con stepper de B199 (ended
// sobre slider: el bloque pan consume+extrae sin capturar
// nunca) y B191 (precedencia para tabla). El armado se hace con
// un began FUERA del stepper (C0=(160,40)): la captura began de
// stepper precede a la de pan en esta rama (dyld.go:5201-5209,
// como la de slider medida en B201/B202), así que un began
// dentro del frame capturaría el control y el pan no armaría;
// verificado por lectura y por observable en pre-sonda
// (stepperActivo==false tras el armado). Secuencia real sin
// manipular latch/panActivo: (a) began@C0=(160,40) entregado
// directo sobre el scroll FUERA del stepper que ARMA el pan
// (origen leído de panX0/panY0, panScroll leído, stepperActivo
// false leído; adjunto de refresh del escenario B115/B199: el
// disparo del pull en la sonda es la evidencia fuerte junto al
// offset); (b) evento ocupado abierto y touchesEnded@C1=
// (170,172) encolado SIN entregar por EnviarToque ended con
// bucle ocupado, DENTRO del frame efectivo del UIStepper
// añadido al fixture verificado POR OBSERVABLE (geometría leída
// del modelo: stepper (20,150,200,44) con rango 0..100 paso 1;
// C1 en su mitad derecha (zona +) re-derivado de esos campos:
// sin pan, el despachador aplicaría +paso (25->26), distinto del
// previo; valor PREVIO capturado sin manipularlo: 25) y con
// coords != origen (dy=132>60 desde C0, declarado: ejerce la
// rama de consumo con disparo de pullrefresh por el adjunto
// como evidencia fuerte); (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. MEDIDO
// esperado: la rama de consumo del bloque pan (anterior a
// guarda/cadena/fallback) aplica pan con C1 (dispara el pull
// una vez), cierra el pan como ended consumido, EXTRAE el ended
// por sel+coords (B138) y retorna true sin iniciar evento — la
// cadena idle (stepper/…) ni se alcanza y el stepper NUNCA se
// incrementa en todo el escenario. Fixture declarado: stepper
// añadido al fixture B115 por escritura directa del modelo con
// objeto libre 0x4800 (distinto del 0x4300 del scroll del
// fixture B27, como en B195-B202; vista UIStepper
// (20,150,200,44) rango 0..100 paso 1 valor 25, target/acción
// registrados con stub ARM bx lr @0x7400 no ejercido: la acción
// ni se inicia en la sonda ni al drenar —el ítem ya extraído—).
// Contraste en una frase: B166 fijó este mismo escenario de
// ended-sobre-stepper SIN pan consumido por la cadena sin
// captura (incremento una vez vía despacharStepperUIKit +
// extracción tras consumo); B199 fijó la precedencia para
// slider (bloque pan consume+extrae sin capturar nunca); aquí
// el único cambio de estado es panActivo=true con
// coords!=origen y el consumidor pasa a ser el bloque pan,
// anterior en la ruta a guarda solo-began/cadena/fallback, sin
// incrementar nunca el stepper.
func TestIdleEndedStepperPanActivoB203(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Stepper añadido al fixture (escritura directa del modelo,
	// declarada): UIStepper (20,150,200,44) rango 0..100 paso 1.
	const stObj = 0x4800
	m.HLE.Instancias[stObj] = "UIStepper"
	m.HLE.Instancias[0x6004] = "DelegadoStepper"
	m.HLE.Metodos["DelegadoStepper"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[stObj] = &VistaUI{Objeto: stObj, Clase: "UIStepper", Rect: [4]float32{20, 150, 200, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SliderMinimo: 0, SliderMaximo: 100, SliderValor: 25, StepperPaso: 1, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, stObj)
	// Geometría/valor leídos POR OBSERVABLE del modelo:
	vsStepper := m.HLE.Vistas[stObj]
	if vsStepper == nil || vsStepper.Clase != "UIStepper" {
		t.Fatalf("precondición vista stepper=%+v, esperada UIStepper", vsStepper)
	}
	if vsStepper.Rect != [4]float32{20, 150, 200, 44} {
		t.Fatalf("precondición frame stepper=%v, esperado (20,150,200,44)", vsStepper.Rect)
	}
	if vsStepper.StepperDeshabilitado {
		t.Fatal("precondición: stepper deshabilitado en el modelo, esperado habilitado")
	}
	valorPrevio := vsStepper.SliderValor
	// C1=(170,172) dentro del frame leído y en su mitad derecha
	// (zona +: sin pan aplicaría +paso, 25->26, != previo).
	if !(170 >= vsStepper.Rect[0] && 170 <= vsStepper.Rect[0]+vsStepper.Rect[2] && 172 >= vsStepper.Rect[1] && 172 <= vsStepper.Rect[1]+vsStepper.Rect[3]) {
		t.Fatalf("precondición: C1=(170,172) fuera del frame del stepper leído %v", vsStepper.Rect)
	}
	mitadX := vsStepper.Rect[0] + vsStepper.Rect[2]/2
	if !(170 >= mitadX) {
		t.Fatalf("precondición: C1 x=170 fuera de la mitad derecha (mitad en %v): sin pan no sumaría paso", mitadX)
	}
	// C0=(160,40) FUERA del stepper (el armado no lo debe
	// capturar: su captura precedería a la de pan).
	if 40 >= vsStepper.Rect[1] && 40 <= vsStepper.Rect[1]+vsStepper.Rect[3] {
		t.Fatalf("precondición: C0=(160,40) dentro del frame del stepper %v: el armado lo capturaría el stepper", vsStepper.Rect)
	}
	// (a) Began directo en C0 fuera del stepper que arma el pan.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo fuera del stepper", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	if m.stepperActivo {
		t.Fatal("precondición: stepperActivo=true tras el began armado fuera del stepper, esperado false (la captura de stepper precedería a la de pan y el pan no habría armado)")
	}
	// (b)+(c): ocupado, ended@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 170, 172) // ended@C1 encolado sin entregar (dy=132>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, valorPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 170 || it.y != 172 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (170,172) sin bypass dentro del stepper, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (170,172)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("precondición: SliderValor pre-sonda=%v, esperado previo %v intacto", vsStepper.SliderValor, valorPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, stepperDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || stepperDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, stepperDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el stepper ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, stepperDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagSonda++
		}
	}
	t.Logf("tras sonda stepper-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d stepperDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d valor=%v stepperActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, stepperDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsStepper.SliderValor, m.stepperActivo)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=132>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como ended")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 || m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente previo %v (en el tope, dy descendente clampea a 0)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("la sonda incrementó el stepper pese a la precedencia del bloque pan (valor=%v, previo=%v): la cadena ni se alcanza", vsStepper.SliderValor, valorPrevio)
	}
	if m.stepperActivo {
		t.Fatal("stepperActivo=true tras la sonda, esperado false (el stepper nunca se capturó)")
	}
	if stepperDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", stepperDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del stepper), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: la rama de consumo extrae el ended por sel+coords (B138)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Cierre por producción vía Ejecutar en terminada: no queda
	// nada en cola ni evento iniciado por la sonda, así que el
	// bucle sale en 0 pasos ASERTADOS sin afirmar drenado alguno
	// sobre un evento inexistente; el stepper nunca incrementa.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre stepper-pan-activo: pasos=%d activo=%v cola=%d valor=%v", pasos, m.EventoActivo, len(m.colaToques), vsStepper.SliderValor)
	if pasos != 0 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 0 medidos (conteo asertado, no solo logueado: nada en cola ni evento iniciado)", pasos)
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("el valor del stepper cambió al cerrar (valor=%v, previo=%v), esperado intacto en todo el escenario", vsStepper.SliderValor, valorPrevio)
	}
	stepperDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if stepperDiagTotal != 0 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 0 en todo el escenario (el stepper nunca se incrementó)", stepperDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-stepper-pan-activo: el bloque pan precede a la cadena, consume+extrae y dispara una vez; el stepper nunca se incrementa")
}

// TestIdleMovedStepperPanActivoB204 (precedencia del bloque
// pan con moved pendiente sobre un UIStepper y pan armado,
// coords != origen, tests-only salvo arreglo si la precedencia
// medida difiere): complemento con stepper de B200 (moved
// sobre slider con pan: consume sin extraer, drenado genérico
// sin capturar) y B196 (moved sobre colección con pan). El
// armado se hace con un began FUERA del stepper (su captura
// began precedería a la de pan en esta rama, como en B201/B203:
// dyld.go:5201-5209). Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(160,40) entregado directo sobre el
// scroll FUERA del stepper que ARMA el pan (origen leído de
// panX0/panY0, panScroll leído, stepperActivo false leído tras
// el armado; adjunto de refresh del escenario B115/B200/B203:
// el disparo del pull en la sonda es la evidencia fuerte junto
// al offset); (b) evento ocupado abierto y touchesMoved@C1=
// (170,172) encolado SIN entregar por EnviarToque moved con
// bucle ocupado, DENTRO del frame efectivo del UIStepper
// añadido al fixture verificado POR OBSERVABLE (geometría leída
// del modelo: stepper (20,150,200,44) con rango 0..100 paso 1;
// C1 en su mitad derecha (zona +) re-derivado de esos campos:
// sin pan, un ended aplicaría +paso (25->26), distinto del
// previo; valor PREVIO capturado sin manipularlo: 25) y con
// coords != origen (dy=132>60 desde C0, declarado: ejerce la
// rama de consumo con disparo de pullrefresh por el adjunto);
// (c) cierre sin preservar ⇒ terminada con latch liberado B138
// por camino real. MEDIDO esperado: la rama de consumo del
// bloque pan (anterior a guarda/cadena/fallback) aplica pan con
// C1 (dispara el pull una vez), cierra el pan como gesto
// consumido también para moved (panActivo=false incondicional
// en la rama), y la extracción por sel touchesEnded+coords
// excluyendo bypass NO encuentra candidato (el pendiente es
// moved: el ítem queda intacto en cola, espejo recalculado a
// él); retorna true sin iniciar evento — la cadena idle
// (stepper/…) ni se alcanza y el stepper NUNCA se incrementa.
// Al drenar, el moved se entrega exactamente una vez por la
// cadena genérica con el pan ya cerrado por la sonda (IMP
// moved de VistaPrueba, endpoint con handler que incrementa
// ToquesEntregados sin sumar EventosBucle en este tramo,
// dyld.go:5498-5501) SIN incrementar el stepper nunca: sin
// captura armada el moved no lo alcanza, y aun con
// stepperActivo el moved no aplica paso en esta rama (sin
// autorepeat modelado: el bloque moved de stepper retorna sin
// aplicar, dyld.go:5210-5214, verificado por lectura en B203).
// Sin ended de cierre afirmado en este escenario (como en
// B200): la secuencia termina con el drenado del moved —cola
// vacía, valor intacto—; ningún tramo incrementa el stepper de
// principio a fin. Fixture declarado: stepper añadido al
// fixture B115 por escritura directa del modelo con objeto
// libre 0x4800 (distinto del 0x4300 del scroll del fixture B27,
// como en B203; vista UIStepper (20,150,200,44) rango 0..100
// paso 1 valor 25, target/acción registrados) + stubs: Thumb
// bx lr 0x4770@0x7100 para el IMP moved de VistaPrueba
// (ejercido al drenar por la cadena genérica con handler, como
// en B200) y ARM bx lr @0x7400 para la acción del stepper (no
// ejercido: ni la sonda ni el drenado la inician). Cierre del
// evento genérico: SOLO Ejecutar en terminada, sin rama
// fallback de arnés en el código (condición de destino en
// B189): aserción de pasos incondicional (pasos==3 medido,
// Fatal si difiere). Contraste en una frase: B200 fijó el moved
// sobre SLIDER con pan (consumo sin extracción, drenado
// genérico sin capturar); B203 fijó el ended sobre STEPPER con
// pan consumido+extraído sin incrementar nunca; aquí el moved
// sobre stepper ni se incrementa en la sonda ni al drenar, y el
// stepper nunca cambia en ningún tramo del retenido.
func TestIdleMovedStepperPanActivoB204(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb, ejercido solo al drenar por la cadena generica)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Stepper añadido al fixture (escritura directa del modelo,
	// declarada): UIStepper (20,150,200,44) rango 0..100 paso 1.
	const stObj = 0x4800
	m.HLE.Instancias[stObj] = "UIStepper"
	m.HLE.Instancias[0x6004] = "DelegadoStepper"
	m.HLE.Metodos["DelegadoStepper"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[stObj] = &VistaUI{Objeto: stObj, Clase: "UIStepper", Rect: [4]float32{20, 150, 200, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SliderMinimo: 0, SliderMaximo: 100, SliderValor: 25, StepperPaso: 1, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, stObj)
	// Geometría/valor leídos POR OBSERVABLE del modelo:
	vsStepper := m.HLE.Vistas[stObj]
	if vsStepper == nil || vsStepper.Clase != "UIStepper" {
		t.Fatalf("precondición vista stepper=%+v, esperada UIStepper", vsStepper)
	}
	if vsStepper.Rect != [4]float32{20, 150, 200, 44} {
		t.Fatalf("precondición frame stepper=%v, esperado (20,150,200,44)", vsStepper.Rect)
	}
	if vsStepper.StepperDeshabilitado {
		t.Fatal("precondición: stepper deshabilitado en el modelo, esperado habilitado")
	}
	valorPrevio := vsStepper.SliderValor
	// C1=(170,172) dentro del frame leído y en su mitad derecha
	// (zona +: sin pan aplicaría +paso, 25->26, != previo).
	if !(170 >= vsStepper.Rect[0] && 170 <= vsStepper.Rect[0]+vsStepper.Rect[2] && 172 >= vsStepper.Rect[1] && 172 <= vsStepper.Rect[1]+vsStepper.Rect[3]) {
		t.Fatalf("precondición: C1=(170,172) fuera del frame del stepper leído %v", vsStepper.Rect)
	}
	mitadX := vsStepper.Rect[0] + vsStepper.Rect[2]/2
	if !(170 >= mitadX) {
		t.Fatalf("precondición: C1 x=170 fuera de la mitad derecha (mitad en %v): sin pan no sumaría paso", mitadX)
	}
	// C0=(160,40) FUERA del stepper (el armado no lo debe
	// capturar: su captura precedería a la de pan).
	if 40 >= vsStepper.Rect[1] && 40 <= vsStepper.Rect[1]+vsStepper.Rect[3] {
		t.Fatalf("precondición: C0=(160,40) dentro del frame del stepper %v: el armado lo capturaría el stepper", vsStepper.Rect)
	}
	// (a) Began directo en C0 fuera del stepper que arma el pan.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo fuera del stepper", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	if m.stepperActivo {
		t.Fatal("precondición: stepperActivo=true tras el began armado fuera del stepper, esperado false (la captura de stepper precedería a la de pan y el pan no habría armado)")
	}
	// (b)+(c): ocupado, moved@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 170, 172) // moved@C1 encolado sin entregar (dy=132>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, valorPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 170 || it.y != 172 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (170,172) sin bypass dentro del stepper, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (170,172)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("precondición: SliderValor pre-sonda=%v, esperado previo %v intacto", vsStepper.SliderValor, valorPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, stepperDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || stepperDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, stepperDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el stepper ni se alcanza. La extracción
	// touchesEnded+coords no halla candidato (pendiente moved).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, stepperDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagSonda++
		}
	}
	t.Logf("tras sonda moved-stepper-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d stepperDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d valor=%v stepperActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, stepperDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsStepper.SliderValor, m.stepperActivo)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=132>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como gesto (tambien para moved)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 || m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente previo %v (en el tope, dy descendente clampea a 0)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("la sonda incrementó el stepper pese a la precedencia del bloque pan (valor=%v, previo=%v): la cadena ni se alcanza", vsStepper.SliderValor, valorPrevio)
	}
	if m.stepperActivo {
		t.Fatal("stepperActivo=true tras la sonda, esperado false (el stepper nunca se capturó)")
	}
	if stepperDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", stepperDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del stepper), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 170 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto (la extracción touchesEnded no halla candidato: el pendiente es moved)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (170,172) recalculado al moved intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el moved
	// retenido ya no tiene pan (cerrado por la sonda), así que se
	// entrega exactamente una vez por la cadena genérica con
	// handler (endpoint de enviarToqueSelector que inicia el
	// evento del IMP e incrementa ToquesEntregados sin sumar
	// EventosBucle en este tramo: dyld.go:5498-5501, medido en
	// B187/B192/B196/B200) SIN incrementar el stepper nunca:
	// sin captura armada el moved no lo alcanza, y aun con
	// stepperActivo el moved no aplica paso en esta rama
	// (dyld.go:5210-5214: retorna sin aplicar, sin autorepeat
	// modelado, verificado por lectura en B203). Sin rama
	// fallback de arnés en el código: el evento genérico se
	// cierra SOLO por Ejecutar y los pasos quedan asertados de
	// forma incondicional a su valor medido (3).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado moved-stepper-pan-activo: via=Ejecutar-en-terminada pasos=%d activo=%v cola=%d valor=%v", pasos, m.EventoActivo, len(m.colaToques), vsStepper.SliderValor)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if pasos != 3 {
		t.Fatalf("pasos del drenado=%d, esperado exactamente 3 medidos (conteo asertado incondicional, sin fallback de arnés)", pasos)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("el drenado del moved cambió el valor del stepper (valor=%v, previo=%v), esperado intacto (los moved no incrementan steppers)", vsStepper.SliderValor, valorPrevio)
	}
	if m.stepperActivo {
		t.Fatal("stepperActivo=true tras el drenado, esperado false (el stepper nunca se capturó)")
	}
	stepperDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if stepperDiagTotal != 0 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 0 en todo el escenario (el stepper nunca se incrementó)", stepperDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado exactamente 1 (endpoint genérico con handler incrementa al entregar el moved)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 0 (el endpoint genérico de enviarToqueSelector inicia sin sumar EventosBucle, dyld.go:5498-5501, medido)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado genérico)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado 0 en este contador)", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado por el consumo de la sonda (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-moved-stepper-pan-activo: el bloque pan precede a la cadena, consume sin extraer el moved y dispara una vez; el drenado generico entrega una vez sin incrementar nunca (via=Ejecutar-en-terminada, pasos=3)")
}

// TestIdleBeganStepperPanActivoB205 (guarda solo-began con
// began pendiente sobre un UIStepper y pan armado desde fuera,
// coords != origen, tests-only salvo arreglo si la guarda o la
// vía medidas difieren): complemento con stepper de B201
// (began sobre slider con pan armado desde fuera: guarda
// anterior al bloque pan en la sonda; al drenar la captura
// began de slider —anterior a la de pan— tomó el gesto sin
// fijar valor y el pan conservó C0; ended de cierre fijó el
// valor una vez) y B193 (began sobre tabla). Secuencia real sin
// manipular latch/panActivo: (a) began@C0=(160,40) entregado
// directo FUERA del stepper sobre el scroll que ARMA el pan
// (origen leído de panX0/panY0, panScroll leído,
// stepperActivo false leído tras armar —su captura began
// precedería a la de pan en esta rama, dyld.go:5201-5209, como
// en B203/B204—; adjunto de refresh del escenario B115: con
// dy>umbral la sonda NO debe disparar el pull —arranques==0 con
// adjunto es observable y refuerza que la guarda frena antes del
// bloque pan—); (b) evento ocupado abierto y segundo
// touchesBegan@C1=(170,172) encolado SIN entregar por
// EnviarToque began con bucle ocupado, DENTRO del frame
// efectivo del UIStepper añadido al fixture verificado POR
// OBSERVABLE (geometría leída del modelo: stepper
// (20,150,200,44) con rango 0..100 paso 1; C1 en su mitad
// derecha (zona +) re-derivado de esos campos: un ended
// aplicaría +paso (25->26), distinto del previo; valor PREVIO
// capturado sin manipularlo: 25) y con coords != origen
// (dy=132>60 desde C0, declarado); (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. MEDIDO
// esperado en sonda: la GUARDA SOLO-BEGAN retorna false antes
// del bloque pan (verificada por lectura en esta rama tras el
// guard B143 y antes del bloque pan: dyld.go:7516-7518): el pan
// SIGUE ARMADO con origen C0 intacto pese a dy>umbral con
// adjunto, y el stepper NO se captura en la sonda
// (stepperActivo==false). MEDIDO al drenar (como en B201, por
// analogía verificada por lectura): la captura began de stepper
// (dyld.go:5201-5209, anterior a la de pan dyld.go:5360) toma
// el gesto SIN incrementar (stepperActivo=true leído, Diag
// gesto iniciado, valor intacto, Δ0/0) y el pan NO se rearme
// (conserva origen C0 intacto leído: la captura retorna antes
// del bloque de pan). El ended de cierre declarado a las mismas
// coords C1 se entrega por producción con stepperActivo armado
// y SÍ incrementa exactamente una vez por esa vía
// (aplicarStepperDesdeX zona +, dyld.go:5215-5219: 25->26,
// atribuida solo a ese tramo). Fixture declarado: stepper
// añadido al fixture B115 por escritura directa del modelo con
// objeto libre 0x4800 (distinto del 0x4300 del scroll del
// fixture B27, como en B203/B204; vista UIStepper
// (20,150,200,44) rango 0..100 paso 1 valor 25, target/acción
// registrados) + stub ARM bx lr @0x7400 para la acción
// valueChanged (no ejercido en sonda ni en el drenado del
// began; ejercido solo en el cierre si Ejecutar alcanza su
// evento). Cierre del evento valueChanged al cierre:
// bifurcación declarada desde esta cabecera —Ejecutar en
// terminada con presupuesto acotado (100 pasos) y, solo si no
// termina ahí (medido con log en B166 para esta misma acción),
// SvcEventoFin de arnés rotulado como tal—; la prosa de este
// test es condicional a la vía medida (nunca se afirma
// «drenado por producción» ni «el stub lo termina» para un
// cierre que no ocurrió por esa vía). Contraste en una frase:
// B201 fijó esta guarda con SLIDER (coords!=origen: frena antes
// del bloque pan; al drenar la captura de slider tomó el gesto
// sin fijar valor y el pan conservó C0); B204 fijó el moved
// sobre STEPPER con pan (bloque pan consume sin extraer, nunca
// incrementado); aquí el began sobre stepper ni siquiera
// alcanza el bloque pan en la sonda, y al drenar la captura
// began de stepper (anterior a la de pan) toma el gesto sin
// incrementar todavía: el valor solo cambia una vez, en el
// ended de cierre declarado.
func TestIdleBeganStepperPanActivoB205(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, solo en el cierre si Ejecutar lo alcanza)
	// Stepper añadido al fixture (escritura directa del modelo,
	// declarada): UIStepper (20,150,200,44) rango 0..100 paso 1.
	const stObj = 0x4800
	m.HLE.Instancias[stObj] = "UIStepper"
	m.HLE.Instancias[0x6004] = "DelegadoStepper"
	m.HLE.Metodos["DelegadoStepper"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[stObj] = &VistaUI{Objeto: stObj, Clase: "UIStepper", Rect: [4]float32{20, 150, 200, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SliderMinimo: 0, SliderMaximo: 100, SliderValor: 25, StepperPaso: 1, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, stObj)
	// Geometría/valor leídos POR OBSERVABLE del modelo:
	vsStepper := m.HLE.Vistas[stObj]
	if vsStepper == nil || vsStepper.Clase != "UIStepper" {
		t.Fatalf("precondición vista stepper=%+v, esperada UIStepper", vsStepper)
	}
	if vsStepper.Rect != [4]float32{20, 150, 200, 44} {
		t.Fatalf("precondición frame stepper=%v, esperado (20,150,200,44)", vsStepper.Rect)
	}
	if vsStepper.StepperDeshabilitado {
		t.Fatal("precondición: stepper deshabilitado en el modelo, esperado habilitado")
	}
	valorPrevio := vsStepper.SliderValor
	// C1=(170,172) dentro del frame leído y en su mitad derecha
	// (zona +: sin pan aplicaría +paso, 25->26, != previo).
	if !(170 >= vsStepper.Rect[0] && 170 <= vsStepper.Rect[0]+vsStepper.Rect[2] && 172 >= vsStepper.Rect[1] && 172 <= vsStepper.Rect[1]+vsStepper.Rect[3]) {
		t.Fatalf("precondición: C1=(170,172) fuera del frame del stepper leído %v", vsStepper.Rect)
	}
	mitadX := vsStepper.Rect[0] + vsStepper.Rect[2]/2
	if !(170 >= mitadX) {
		t.Fatalf("precondición: C1 x=170 fuera de la mitad derecha (mitad en %v): sin pan no sumaría paso", mitadX)
	}
	// C0=(160,40) FUERA del stepper (el armado no lo debe
	// capturar: su captura precedería a la de pan).
	if 40 >= vsStepper.Rect[1] && 40 <= vsStepper.Rect[1]+vsStepper.Rect[3] {
		t.Fatalf("precondición: C0=(160,40) dentro del frame del stepper %v: el armado lo capturaría el stepper", vsStepper.Rect)
	}
	// (a) Began directo en C0 fuera del stepper que arma el pan.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo fuera del stepper", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	if m.stepperActivo {
		t.Fatal("precondición: stepperActivo=true tras el began armado fuera del stepper, esperado false (la captura de stepper precedería a la de pan y el pan no habría armado)")
	}
	// (b)+(c): ocupado, segundo began@C1 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 170, 172) // segundo began@C1 encolado sin entregar (dy=132>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, valorPrevio)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 170 || it.y != 172 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (170,172) sin bypass dentro del stepper, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,172)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("precondición: SliderValor pre-sonda=%v, esperado previo %v intacto", vsStepper.SliderValor, valorPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, stepperDiag0, gesto0 := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiag0++
		}
		if strings.Contains(e.Mensaje, "UIStepper 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gesto0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || stepperDiag0 != 0 || gesto0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d gesto=%d, esperado 0/0/0/0 antes de la sonda", arranquesBase, controlUI0, stepperDiag0, gesto0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan pese a dy>umbral con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, stepperDiagSonda, gestoSonda := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagSonda++
		}
		if strings.Contains(e.Mensaje, "UIStepper 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoSonda++
		}
	}
	t.Logf("tras sonda began-stepper: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d stepperDiag=%d gesto=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d valor=%v stepperActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, stepperDiagSonda, gestoSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsStepper.SliderValor, m.stepperActivo)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began (dy=132>60 con adjunto), esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("la sonda incrementó el stepper pese a la guarda solo-began (valor=%v, previo=%v): ni siquiera alcanza el bloque pan ni la cadena", vsStepper.SliderValor, valorPrevio)
	}
	if m.stepperActivo {
		t.Fatal("stepperActivo=true tras la sonda, esperado false (el stepper no se capturó en la sonda)")
	}
	if stepperDiagSonda != 0 || gestoSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d gesto=%d UIControl=%d, esperado 0/0/0 (sin despacho en ningún eslabón)", stepperDiagSonda, gestoSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 170 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,172) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C1 por producción vía Ejecutar en
	// terminada: la captura began de stepper (dyld.go:5201-5209,
	// anterior a la de pan dyld.go:5360) toma el gesto SIN
	// incrementar (stepperActivo=true leído, Diag gesto
	// iniciado, valor intacto, Δ0/0) y el pan NO se rearme
	// (conserva origen C0 intacto leído: la captura retorna
	// antes del bloque de pan, como en B201 con slider).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-stepper: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) valor=%v stepperActivo=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsStepper.SliderValor, m.stepperActivo)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.stepperActivo {
		t.Fatal("tras drenar el began: stepperActivo=false, esperado true (la captura began de stepper precedió a la de pan, dyld.go:5201-5209)")
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("el drenado del began incrementó el stepper (valor=%v, previo=%v), esperado intacto (el paso se aplica al terminar, no en el began)", vsStepper.SliderValor, valorPrevio)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado sigue armado SIN rearmar con origen C0 intacto (la captura de stepper retorna antes del bloque de pan)", m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	gestoBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIStepper 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBegan++
		}
	}
	if gestoBegan != 1 {
		t.Fatalf("Diag UIStepper gesto iniciado tras drenar el began=%d, esperado exactamente 1 atribuido al drenado (captura began de stepper, dyld.go:5206)", gestoBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C1. Con stepperActivo
	// armado, la vía de stepperActivo aplica el paso una vez
	// según la mitad (zona +: +paso, dyld.go:5215-5219:
	// 25->26), atribuida solo a este tramo. Cierre del evento
	// valueChanged (bifurcación declarada desde la cabecera,
	// como en B201): Ejecutar con presupuesto acotado (100
	// pasos) y, solo si no termina ahí (medido con log en B166
	// para esta misma acción), SvcEventoFin de arnés rotulado
	// como tal.
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 170, 172)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó la acción del stepper en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-stepper: via=%s pasos=%d activo=%v panActivo=%v valor=%v stepperActivo=%v", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsStepper.SliderValor, m.stepperActivo)
	if m.EventoActivo {
		t.Fatalf("el evento valueChanged del stepper no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.stepperActivo {
		t.Fatal("stepperActivo sigue true tras el ended de cierre, esperado false (la vía de stepperActivo lo libera, dyld.go:5217)")
	}
	if vsStepper.SliderValor != valorPrevio+vsStepper.StepperPaso {
		t.Fatalf("SliderValor tras cierre=%v, esperado exactamente previo+paso %v incrementado una vez solo por el cierre (zona +)", vsStepper.SliderValor, valorPrevio+vsStepper.StepperPaso)
	}
	stepperDiagTotal, arranquesTotal, controlUITotal, gestoTotal := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "UIStepper 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoTotal++
		}
	}
	if stepperDiagTotal != 1 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began incrementaron)", stepperDiagTotal)
	}
	if gestoTotal != 1 {
		t.Fatalf("Diag UIStepper gesto TOTAL=%d, esperado exactamente 1 atribuido solo al drenado del began (captura de stepper)", gestoTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (valueChanged incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de stepperActivo retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único incremento es el del stepper al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-stepper: la guarda solo-began frena la sonda antes del bloque pan; el drenado captura el stepper sin incrementar (captura de stepper anterior a la de pan) y el ended de cierre incrementa una sola vez (via=%s)", viaCierre)
}

// TestIdleBeganStepperOrigenPanActivoB206 (guarda solo-began
// con began pendiente EN EL ORIGEN sobre un UIStepper, vía
// alternativa (B) declarada, tests-only salvo arreglo si la
// traza medida difiere): complemento en origen de B205 (began
// sobre stepper con coords!=origen y pan armado desde fuera:
// guarda anterior al bloque pan en la sonda; al drenar la
// captura began de stepper tomó el gesto sin incrementar y el
// pan conservó C0) y simétrico con stepper de B202 (began en el
// origen sobre slider por la vía alternativa: el pan nunca armó
// con origen dentro del slider). REALIZACIÓN DECLARADA (fijada
// por lectura antes de montar, según el refuerzo): la
// realización (A) enunciada es geométricamente inconsistente
// —C0 no puede estar a la vez fuera del stepper (para armar el
// pan) y dentro (para que el segundo began caiga sobre el
// stepper con coords==origen)— y, con C0 dentro del stepper, el
// PRIMER began lo captura el stepper (enviarToqueSelector,
// dyld.go:5201-5209: la captura began de stepper precede a la
// de pan dyld.go:5360, medido en B201/B205), así que el pan
// NUNCA arma con origen C0 dentro del stepper por la vía real.
// Se ejecuta la vía (B): primer began captura stepper sin
// incrementar ni armar pan, sonda por la guarda solo-began sin
// consumir, drenado por recaptura de stepper sin incrementar,
// ended de cierre que incrementa exactamente una vez —sin
// deshabilitar el stepper ni manipular el modelo para forzar
// el armado, como en B202—. NOTA DE NO-DISCRIMINACIÓN
// (condición de destino, incorporada desde el diseño): con
// coords==origen (y aquí además sin pan armado) este pin NO
// discrimina observacionalmente la guarda solo-began frente a
// B158+guarda-no-ended —sin la guarda, el bloque pan se
// saltaría por panActivo==false (o la sub-rama de tap no
// desarmaría con began pendiente, dyld.go:7558) y la guarda
// no-ended retornaría con el mismo observable Δ0/0—; la
// atribución vale por lectura del orden (B143
// dyld.go:7497-7508, solo-began dyld.go:7516-7518, bloque pan
// dyld.go:7519). Sobre el no-rearme al drenar: con C0 dentro
// del stepper el observable que lo discrimina es
// panActivo==false sostenido con panX0/panY0/panScroll a cero
// leídos (el pan nunca armó, así que no hay rearme que
// observar: declarado indeterminado por construcción más allá
// de ese hecho). Secuencia real sin manipular latch/panActivo:
// (a) began@C0=(170,172) entregado directo: la captura began de
// stepper gana (stepperActivo=true, Diag gesto iniciado,
// valor intacto) y el pan NO arma (panActivo=false leído:
// hecho medido central de este pin). Stepper verificado POR
// OBSERVABLE (frame (20,150,200,44) leído del modelo, dentro
// del scroll (0,0,320,240) del fixture B115; C0 en su mitad
// derecha (zona +) re-derivado de esos campos: un ended
// aplicaría +paso (25->26), distinto del previo 25 capturado
// sin manipular); adjunto de refresh del escenario B115
// (ningún tramo debe disparar el pull: arranques==0
// observable). (b) evento ocupado abierto y segundo
// touchesBegan@C0 encolado SIN entregar por EnviarToque began
// con bucle ocupado, con coords IGUALES al origen exacto (x/y
// del ítem == C0 secundario: el punto de la captura previa,
// 170,172, asertadas en pre-sonda; espejo sel==touchesBegan
// verificado). (c) cierre sin preservar ⇒ terminada con latch
// liberado B138 por camino real. MEDIDO en sonda: la GUARDA
// SOLO-BEGAN retorna false antes del bloque pan (atribución por
// lectura del orden, con la nota de no-discriminación de
// arriba): sin consumo (Δ0/0), sin captura nueva del stepper
// (Diag gesto sin delta en la sonda —el gesto ya venía
// capturado del primer began—, valor intacto), began intacto
// en cola. MEDIDO al drenar: la captura began de stepper
// recaptura el gesto sin incrementar (Diag gesto ==2 en total:
// primer began + drenado; valor intacto; Δ0/0) y el pan sigue
// sin armar (panActivo==false, panX0/panY0 a cero leídos). El
// ended de cierre declarado a las mismas coords C0 se entrega
// por producción con stepperActivo armado y SÍ incrementa
// exactamente una vez por esa vía (aplicarStepperDesdeX zona
// +, dyld.go:5215-5219: 25->26, atribuida solo a ese tramo).
// Fixture declarado: stepper añadido al fixture B115 por
// escritura directa del modelo con objeto libre 0x4800
// (distinto del 0x4300 del scroll del fixture B27, como en
// B203-B205) + stub ARM bx lr @0x7400 para la acción
// valueChanged (ejercido solo en el cierre vía Ejecutar).
// Cierre del evento valueChanged al cierre: bifurcación
// declarada desde esta cabecera —Ejecutar en terminada con
// presupuesto acotado (100 pasos) y, solo si no termina ahí
// (medido con log), SvcEventoFin de arnés rotulado como tal
// (en B205 este mismo cierre terminó por Ejecutar en 2 pasos)—;
// la prosa es condicional a la vía medida. Contraste en una
// frase: B202 fijó esta guarda en el origen con SLIDER por la
// vía alternativa (el pan nunca armó con origen dentro del
// slider; drenado por captura de slider sin fijar valor);
// B205 fijó el began sobre STEPPER con coords!=origen y pan
// armado desde fuera (guarda anterior al bloque pan; al drenar
// la captura de stepper tomó el gesto sin incrementar y el pan
// conservó C0); aquí el began en el origen sobre stepper ni
// siquiera alcanza el bloque pan en la sonda —porque con C0
// dentro del stepper el pan nunca puede armar por la vía
// real— y el stepper nunca incrementa en ningún tramo del
// retenido, solo en el ended de cierre declarado.
func TestIdleBeganStepperOrigenPanActivoB206(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, solo en el cierre via Ejecutar)
	// Stepper añadido al fixture (escritura directa del modelo,
	// declarada): UIStepper (20,150,200,44) rango 0..100 paso 1.
	const stObj = 0x4800
	m.HLE.Instancias[stObj] = "UIStepper"
	m.HLE.Instancias[0x6004] = "DelegadoStepper"
	m.HLE.Metodos["DelegadoStepper"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[stObj] = &VistaUI{Objeto: stObj, Clase: "UIStepper", Rect: [4]float32{20, 150, 200, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SliderMinimo: 0, SliderMaximo: 100, SliderValor: 25, StepperPaso: 1, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, stObj)
	// Geometría/valor leídos POR OBSERVABLE del modelo:
	vsStepper := m.HLE.Vistas[stObj]
	if vsStepper == nil || vsStepper.Clase != "UIStepper" {
		t.Fatalf("precondición vista stepper=%+v, esperada UIStepper", vsStepper)
	}
	if vsStepper.Rect != [4]float32{20, 150, 200, 44} {
		t.Fatalf("precondición frame stepper=%v, esperado (20,150,200,44)", vsStepper.Rect)
	}
	if vsStepper.StepperDeshabilitado {
		t.Fatal("precondición: stepper deshabilitado en el modelo, esperado habilitado (con deshabilitado no habría captura y este pin cambiaría de escenario)")
	}
	valorPrevio := vsStepper.SliderValor
	// C0=(170,172) dentro del frame del stepper y en su mitad
	// derecha (zona +), y dentro del scroll leído (punto común
	// por camino real): un ended aplicaría +paso (25->26).
	if !(170 >= vsStepper.Rect[0] && 170 <= vsStepper.Rect[0]+vsStepper.Rect[2] && 172 >= vsStepper.Rect[1] && 172 <= vsStepper.Rect[1]+vsStepper.Rect[3]) {
		t.Fatalf("precondición: C0=(170,172) fuera del frame del stepper leído %v", vsStepper.Rect)
	}
	mitadX := vsStepper.Rect[0] + vsStepper.Rect[2]/2
	if !(170 >= mitadX) {
		t.Fatalf("precondición: C0 x=170 fuera de la mitad derecha (mitad en %v): un ended no sumaría paso", mitadX)
	}
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(170 >= scrollVista.Rect[0] && 170 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 172 >= scrollVista.Rect[1] && 172 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(170,172) fuera del frame del scroll leído %v (sin solape scroll/stepper no hay punto común)", scrollVista.Rect)
	}
	// (a) Primer began@C0 DENTRO del stepper: la captura began
	// de stepper (dyld.go:5201-5209) precede a la de pan
	// (dyld.go:5360): el pan NO arma (hecho medido central,
	// declarado en la cabecera). Se aserta tal cual.
	enviarPanB27(t, m, "began", 170, 172)
	t.Logf("tras primer began@C0 en stepper: panActivo=%v origen=(%v,%v) stepperActivo=%v valor=%v activo=%v", m.panActivo, m.panX0, m.panY0, m.stepperActivo, vsStepper.SliderValor, m.EventoActivo)
	if m.panActivo {
		t.Fatal("el primer began dentro del stepper armó el pan: contradice la traza leída (captura de stepper dyld.go:5201 precede a la de pan dyld.go:5360); fijar como hecho medido distinto antes de seguir")
	}
	if !m.stepperActivo {
		t.Fatal("el primer began dentro del stepper no capturó el stepper (stepperActivo=false): contradice la captura began de stepper dyld.go:5201-5209")
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("el primer began incrementó el valor=%v, esperado previo %v intacto (el paso se aplica al terminar, no en el began)", vsStepper.SliderValor, valorPrevio)
	}
	// La captura began de stepper no inicia evento: la cola debe
	// estar vacía y sin evento activo tras el primer began.
	if m.EventoActivo || len(m.colaToques) != 0 {
		t.Fatalf("tras el primer began: activo=%v cola=%+v, esperado false/vacía (captura sin iniciar evento ni encolar)", m.EventoActivo, m.colaToques)
	}
	// (b)+(c): ocupado, segundo began@C0 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 170, 172) // segundo began@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v stepperActivo=%v cola=%+v offsetY=%v valorPrevio=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.stepperActivo, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, valorPrevio)
	// Pre-sonda completo (base exacta: gesto==1 del primer began):
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true, esperado false (el pan nunca armó: la captura de stepper ganó el primer began, declarado)")
	}
	if !m.stepperActivo {
		t.Fatal("precondición: stepperActivo=false, esperado true del primer began (captura de stepper vigente)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C0 retenido", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 170 || it.y != 172 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (170,172) sin bypass en el punto C0 de la captura previa", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,172)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("precondición: SliderValor pre-sonda=%v, esperado previo %v intacto", vsStepper.SliderValor, valorPrevio)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (ningún began armó pan aquí)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, stepperDiag0, gestoBase := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiag0++
		}
		if strings.Contains(e.Mensaje, "UIStepper 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBase++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || stepperDiag0 != 0 || gestoBase != 1 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d gesto=%d, esperado exactamente 0/0/0/1 (el gesto es el primer began, declarado)", arranquesBase, controlUI0, stepperDiag0, gestoBase)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan (atribución por lectura del orden; nota de
	// no-discriminación en la cabecera).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, stepperDiagSonda, gestoSonda := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagSonda++
		}
		if strings.Contains(e.Mensaje, "UIStepper 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoSonda++
		}
	}
	t.Logf("tras sonda began-stepper-origen: refrescando=%v panActivo=%v stepperActivo=%v offsetY=%v arranques=%d UIControl=%d stepperDiag=%d gesto=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d valor=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.stepperActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, stepperDiagSonda, gestoSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsStepper.SliderValor)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began, esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("panActivo=true tras la sonda, esperado sigue false (nunca armó: la captura de stepper ganó el primer began, declarado)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("la sonda incrementó el stepper pese a la guarda solo-began (valor=%v, previo=%v)", vsStepper.SliderValor, valorPrevio)
	}
	if stepperDiagSonda != stepperDiag0 || gestoSonda != gestoBase || controlUISonda != controlUI0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d gesto=%d UIControl=%d, esperado sin delta sobre bases %d/%d/%d (sin captura ni despacho nuevos en la sonda)", stepperDiagSonda, gestoSonda, controlUISonda, stepperDiag0, gestoBase, controlUI0)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 170 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,172) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C0 retenido por producción vía Ejecutar
	// en terminada: la captura began de stepper recaptura el
	// gesto sin incrementar (Diag gesto ==2 en total: primer
	// began + este drenado; valor intacto; Δ0/0) y el pan sigue
	// sin armar (panActivo==false, panX0/panY0 a cero leídos:
	// el observable del no-rearme aquí es que nunca armó).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-stepper-origen: pasos=%d activo=%v cola=%d panActivo=%v stepperActivo=%v valor=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.stepperActivo, vsStepper.SliderValor)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.stepperActivo {
		t.Fatal("tras drenar el began: stepperActivo=false, esperado true (la captura began de stepper recapturó el gesto, dyld.go:5201-5209)")
	}
	if vsStepper.SliderValor != valorPrevio {
		t.Fatalf("el drenado del began incrementó el stepper (valor=%v, previo=%v), esperado intacto (el paso se aplica al terminar, no en el began)", vsStepper.SliderValor, valorPrevio)
	}
	if m.panActivo || m.panX0 != 0 || m.panY0 != 0 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado false/(0,0) (el pan nunca armó con C0 dentro del stepper; no hay rearme que observar)", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != 0 {
		t.Fatalf("tras drenar el began: panScroll=0x%X, esperado 0 leído (nunca armó; condición menor del crítico B206: la prosa afirmaba panScroll a cero sin asertarlo)", m.panScroll)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	gestoBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIStepper 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBegan++
		}
	}
	if gestoBegan != 2 {
		t.Fatalf("Diag UIStepper gesto iniciado tras drenar el began=%d, esperado exactamente 2 en total (primer began + este drenado, ambos por captura de stepper)", gestoBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0. Con stepperActivo
	// armado, la vía de stepperActivo aplica el paso una vez
	// según la mitad (zona +: +paso, dyld.go:5215-5219:
	// 25->26), atribuida solo a este tramo. Cierre del evento
	// valueChanged (bifurcación declarada desde la cabecera,
	// como en B205): Ejecutar con presupuesto acotado (100
	// pasos) y, solo si no termina ahí (medido con log),
	// SvcEventoFin de arnés rotulado como tal (en B205 este
	// mismo cierre terminó por Ejecutar en 2 pasos).
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 170, 172)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó la acción del stepper en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-stepper-origen: via=%s pasos=%d activo=%v panActivo=%v valor=%v stepperActivo=%v", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsStepper.SliderValor, m.stepperActivo)
	if m.EventoActivo {
		t.Fatalf("el evento valueChanged del stepper no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.stepperActivo {
		t.Fatal("stepperActivo sigue true tras el ended de cierre, esperado false (la vía de stepperActivo lo libera, dyld.go:5217)")
	}
	if m.panActivo {
		t.Fatal("panActivo=true tras el cierre, esperado false sostenido (el pan nunca armó en este escenario, declarado)")
	}
	if vsStepper.SliderValor != valorPrevio+vsStepper.StepperPaso {
		t.Fatalf("SliderValor tras cierre=%v, esperado exactamente previo+paso %v incrementado una vez solo por el cierre (zona +)", vsStepper.SliderValor, valorPrevio+vsStepper.StepperPaso)
	}
	stepperDiagTotal, arranquesTotal, controlUITotal, gestoTotal := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			stepperDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "UIStepper 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoTotal++
		}
	}
	if stepperDiagTotal != 1 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni primer began ni drenado incrementaron)", stepperDiagTotal)
	}
	if gestoTotal != 2 {
		t.Fatalf("Diag UIStepper gesto TOTAL=%d, esperado exactamente 2 (primer began + drenado del retenido, ambos captura de stepper; la sonda no sumó ninguno)", gestoTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (ningún tramo armó pan ni disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (valueChanged incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de stepperActivo retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único incremento es el del stepper al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-stepper-origen: el primer began dentro del stepper lo captura sin armar pan (via B declarada); la guarda solo-began frena la sonda sin consumo; el drenado recaptura sin incrementar y el ended de cierre incrementa una sola vez (via=%s)", viaCierre)
}

// TestIdleEndedSegmentadoPanActivoB207 (precedencia del bloque
// pan con ended pendiente sobre un UISegmentedControl y pan
// armado desde fuera, coords != origen, tests-only salvo
// arreglo si la precedencia medida difiere): complemento con
// segmentado de B203 (ended sobre stepper: el bloque pan
// consume+extrae sin incrementar nunca) y B199 (precedencia
// para slider). El armado se hace con un began FUERA del
// segmentado (su captura began precedería a la de pan en esta
// rama, como en B201/B203/B205). Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(160,40) entregado directo
// FUERA del segmentado sobre el scroll que ARMA el pan (origen
// leído de panX0/panY0, panScroll leído, segmentadoActivo false
// leído tras armar; adjunto de refresh del escenario
// B115/B203: el disparo del pull en la sonda es la evidencia
// fuerte junto al offset); (b) evento ocupado abierto y
// touchesEnded@C1=(170,172) encolado SIN entregar por
// EnviarToque ended con bucle ocupado, DENTRO del segmento
// destino del UISegmentedControl añadido al fixture verificado
// POR OBSERVABLE (geometría leída del modelo: segmentado
// (20,150,200,44) con 3 títulos y ancho por segmento entero
// anchoSegmento de esta rama; índice destino re-derivado por
// la regla de esta rama (x-effX)/anchoSegmento == 2; selección
// PREVIA capturada sin manipularla: 0, estado inicial declarado
// del fixture) y con coords != origen (dy=132>60 desde C0,
// declarado: ejerce la rama de consumo con disparo de
// pullrefresh por el adjunto como evidencia fuerte); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado: la rama de consumo del bloque pan
// (anterior a guarda/cadena/fallback) aplica pan con C1
// (dispara el pull una vez), cierra el pan como ended
// consumido, EXTRAE el ended por sel+coords (B138) y retorna
// true sin iniciar evento — la cadena idle (segmentado/…) ni se
// alcanza, ni la guarda de tracking del segmentado se ejercita,
// y la selección NUNCA cambia en todo el escenario. Fixture
// declarado: segmentado añadido al fixture B115 por escritura
// directa del modelo con objeto libre 0x4900 (distinto del
// 0x4300 del scroll del fixture B27, como en B203-B206; vista
// UISegmentedControl (20,150,200,44) con 3 títulos y selección
// inicial 0, target/acción registrados con stub ARM bx lr
// @0x7400 no ejercido: la acción ni se inicia en la sonda ni al
// drenar —el ítem ya extraído—). Contraste en una frase: B167
// caracterizó el ended-sobre-segmentado SIN pan como
// no-consumido por guarda de tracking (sin captura ni
// selección en la sonda idle, drenado genérico contado sin
// mutar selección); B203 fijó la precedencia para stepper
// (bloque pan consume+extrae sin incrementar nunca); aquí el
// único cambio de estado es panActivo=true con coords!=origen
// y el consumidor pasa a ser el bloque pan, anterior en la ruta
// a guarda solo-began/cadena/fallback, sin cambiar nunca la
// selección del segmentado.
func TestIdleEndedSegmentadoPanActivoB207(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Segmentado añadido al fixture (escritura directa del
	// modelo, declarada): UISegmentedControl (20,150,200,44)
	// con 3 títulos y selección inicial 0.
	const segObj = 0x4900
	m.HLE.Instancias[segObj] = "UISegmentedControl"
	m.HLE.Instancias[0x6004] = "DelegadoSegmentado"
	m.HLE.Metodos["DelegadoSegmentado"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[segObj] = &VistaUI{Objeto: segObj, Clase: "UISegmentedControl", Rect: [4]float32{20, 150, 200, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SegmentoTitulos: []string{"Uno", "Dos", "Tres"}, SegmentoSeleccionado: 0, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, segObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsSeg := m.HLE.Vistas[segObj]
	if vsSeg == nil || vsSeg.Clase != "UISegmentedControl" || len(vsSeg.SegmentoTitulos) != 3 {
		t.Fatalf("precondición vista segmentado=%+v, esperada UISegmentedControl con 3 títulos", vsSeg)
	}
	if vsSeg.Rect != [4]float32{20, 150, 200, 44} {
		t.Fatalf("precondición frame segmentado=%v, esperado (20,150,200,44)", vsSeg.Rect)
	}
	if vsSeg.SegmentoDeshabilitado {
		t.Fatal("precondición: segmentado deshabilitado en el modelo, esperado habilitado")
	}
	selPrevia := vsSeg.SegmentoSeleccionado
	// C1=(170,172) dentro del frame leído y en el segmento
	// destino re-derivado por la regla de esta rama
	// (índice=(x-effX)/anchoSegmento).
	segW := anchoSegmento(vsSeg)
	indiceDestino := int((170 - vsSeg.Rect[0]) / segW)
	if !(170 >= vsSeg.Rect[0] && 170 <= vsSeg.Rect[0]+vsSeg.Rect[2] && 172 >= vsSeg.Rect[1] && 172 <= vsSeg.Rect[1]+vsSeg.Rect[3]) {
		t.Fatalf("precondición: C1=(170,172) fuera del frame del segmentado leído %v", vsSeg.Rect)
	}
	if indiceDestino != 2 || indiceDestino >= len(vsSeg.SegmentoTitulos) || indiceDestino == selPrevia {
		t.Fatalf("precondición: índice destino re-derivado=%d (anchoSegmento=%v), esperado 2 válido y != previo %d", indiceDestino, segW, selPrevia)
	}
	// C0=(160,40) FUERA del segmentado (el armado no lo debe
	// capturar: su captura precedería a la de pan).
	if 40 >= vsSeg.Rect[1] && 40 <= vsSeg.Rect[1]+vsSeg.Rect[3] {
		t.Fatalf("precondición: C0=(160,40) dentro del frame del segmentado %v: el armado lo capturaría el segmentado", vsSeg.Rect)
	}
	// (a) Began directo en C0 fuera del segmentado que arma el pan.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo fuera del segmentado", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	if m.segmentadoActivo {
		t.Fatal("precondición: segmentadoActivo=true tras el began armado fuera del segmentado, esperado false (su captura precedería a la de pan y el pan no habría armado)")
	}
	// (b)+(c): ocupado, ended@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 170, 172) // ended@C1 encolado sin entregar (dy=132>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=%d",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 170 || it.y != 172 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (170,172) sin bypass dentro del segmento destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (170,172)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("precondición: selección pre-sonda=%d, esperado previo %d intacto", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, segDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || segDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, segDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el segmentado ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, segDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagSonda++
		}
	}
	t.Logf("tras sonda segmentado-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d segDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=%d segmentadoActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, segDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSeg.SegmentoSeleccionado, m.segmentadoActivo)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=132>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como ended")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 || m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente previo %v (en el tope, dy descendente clampea a 0)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("la sonda cambió la selección del segmentado pese a la precedencia del bloque pan (sel=%d, previa=%d, destino=%d): la cadena ni se alcanza", vsSeg.SegmentoSeleccionado, selPrevia, indiceDestino)
	}
	if m.segmentadoActivo {
		t.Fatal("segmentadoActivo=true tras la sonda, esperado false (el segmentado nunca se capturó)")
	}
	if segDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", segDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del segmentado), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: la rama de consumo extrae el ended por sel+coords (B138)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Cierre por producción vía Ejecutar en terminada: no queda
	// nada en cola ni evento iniciado por la sonda, así que el
	// bucle sale en 0 pasos ASERTADOS sin afirmar drenado alguno
	// sobre un evento inexistente; el segmentado nunca selecciona.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre segmentado-pan-activo: pasos=%d activo=%v cola=%d sel=%d", pasos, m.EventoActivo, len(m.colaToques), vsSeg.SegmentoSeleccionado)
	if pasos != 0 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 0 medidos (conteo asertado, no solo logueado: nada en cola ni evento iniciado)", pasos)
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("la selección del segmentado cambió al cerrar (sel=%d, previa=%d), esperado intacto en todo el escenario", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	segDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if segDiagTotal != 0 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 0 en todo el escenario (el segmentado nunca seleccionó)", segDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-segmentado-pan-activo: el bloque pan precede a la cadena, consume+extrae y dispara una vez; el segmentado nunca cambia la selección")
}

// TestIdleMovedSegmentadoPanActivoB208 (precedencia del bloque
// pan con moved pendiente sobre un UISegmentedControl y pan
// armado desde fuera, coords != origen, tests-only salvo
// arreglo si la precedencia medida difiere): complemento con
// segmentado de B204 (moved sobre stepper con pan: consume sin
// extraer, drenado genérico sin incrementar) y B200 (moved
// sobre slider con pan). El armado se hace con un began FUERA
// del segmentado (su captura began precedería a la de pan en
// esta rama, como en B201/B207). Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(160,40) entregado directo
// FUERA del segmentado sobre el scroll que ARMA el pan (origen
// leído de panX0/panY0, panScroll leído, segmentadoActivo false
// leído tras armar; adjunto de refresh del escenario
// B115/B204/B207: el disparo del pull en la sonda es la
// evidencia fuerte junto al offset); (b) evento ocupado abierto
// y touchesMoved@C1=(170,172) encolado SIN entregar por
// EnviarToque moved con bucle ocupado, DENTRO del segmento
// destino del UISegmentedControl añadido al fixture verificado
// POR OBSERVABLE (geometría leída del modelo: segmentado
// (20,150,200,44) con 3 títulos y ancho por segmento entero
// anchoSegmento de esta rama; índice destino re-derivado por
// la regla de esta rama (x-effX)/anchoSegmento == 2; selección
// PREVIA capturada sin manipularla: 0, estado inicial declarado
// del fixture) y con coords != origen (dy=132>60 desde C0,
// declarado: ejerce la rama de consumo con disparo de
// pullrefresh por el adjunto); (c) cierre sin preservar ⇒
// terminada con latch liberado B138 por camino real. MEDIDO
// esperado: la rama de consumo del bloque pan (anterior a
// guarda/cadena/fallback) aplica pan con C1 (dispara el pull
// una vez), cierra el pan como gesto consumido también para
// moved (panActivo=false incondicional en la rama), y la
// extracción por sel touchesEnded+coords excluyendo bypass NO
// encuentra candidato (el pendiente es moved: el ítem queda
// intacto en cola, espejo recalculado a él); retorna true sin
// iniciar evento — la cadena idle (segmentado/…) ni se alcanza
// y la selección NUNCA cambia. Al drenar, el moved se entrega
// exactamente una vez por la cadena genérica con el pan ya
// cerrado por la sonda (IMP moved de VistaPrueba, endpoint con
// handler que incrementa ToquesEntregados sin sumar
// EventosBucle en este tramo, dyld.go:5498-5501) SIN cambiar
// la selección nunca: condicionado a la captura armada, sin
// segmentadoActivo el moved no alcanza el despachador, y aun
// con captura armada la selección solo se fija para
// touchesEnded en esta rama (despachador de segmentado invocado
// solo bajo touchesEnded en enviarToqueSelector, dyld.go:5466).
// Sin ended de cierre afirmado en este escenario (como en
// B204): la secuencia termina con el drenado del moved —cola
// vacía, selección intacta—; ningún tramo selecciona de
// principio a fin. Fixture declarado: segmentado añadido al
// fixture B115 por escritura directa del modelo con objeto
// libre 0x4900 (distinto del 0x4300 del scroll del fixture B27,
// como en B207; vista UISegmentedControl (20,150,200,44) con 3
// títulos y selección inicial 0, target/acción registrados) +
// stubs: Thumb bx lr 0x4770@0x7100 para el IMP moved de
// VistaPrueba (ejercido al drenar por la cadena genérica con
// handler, como en B204) y ARM bx lr @0x7400 para la acción del
// segmentado (no ejercido: ni la sonda ni el drenado la
// inician). Cierre del evento genérico: SOLO Ejecutar en
// terminada, sin rama fallback de arnés en el código
// (condición de destino en B189): aserción de pasos
// incondicional (pasos==3 medido, Fatal si difiere). Contraste
// en una frase: B204 fijó el moved sobre STEPPER con pan
// (consumo sin extracción, drenado genérico sin incrementar);
// B207 fijó el ended sobre SEGMENTADO con pan
// consumido+extraído sin cambiar nunca la selección; aquí el
// moved sobre segmentado ni se selecciona en la sonda ni al
// drenar, y el segmentado nunca cambia en ningún tramo del
// retenido.
func TestIdleMovedSegmentadoPanActivoB208(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb, ejercido solo al drenar por la cadena generica)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Segmentado añadido al fixture (escritura directa del
	// modelo, declarada): UISegmentedControl (20,150,200,44)
	// con 3 títulos y selección inicial 0.
	const segObj = 0x4900
	m.HLE.Instancias[segObj] = "UISegmentedControl"
	m.HLE.Instancias[0x6004] = "DelegadoSegmentado"
	m.HLE.Metodos["DelegadoSegmentado"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[segObj] = &VistaUI{Objeto: segObj, Clase: "UISegmentedControl", Rect: [4]float32{20, 150, 200, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SegmentoTitulos: []string{"Uno", "Dos", "Tres"}, SegmentoSeleccionado: 0, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, segObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsSeg := m.HLE.Vistas[segObj]
	if vsSeg == nil || vsSeg.Clase != "UISegmentedControl" || len(vsSeg.SegmentoTitulos) != 3 {
		t.Fatalf("precondición vista segmentado=%+v, esperada UISegmentedControl con 3 títulos", vsSeg)
	}
	if vsSeg.Rect != [4]float32{20, 150, 200, 44} {
		t.Fatalf("precondición frame segmentado=%v, esperado (20,150,200,44)", vsSeg.Rect)
	}
	if vsSeg.SegmentoDeshabilitado {
		t.Fatal("precondición: segmentado deshabilitado en el modelo, esperado habilitado")
	}
	selPrevia := vsSeg.SegmentoSeleccionado
	// C1=(170,172) dentro del frame leído y en el segmento
	// destino re-derivado por la regla de esta rama
	// (índice=(x-effX)/anchoSegmento).
	segW := anchoSegmento(vsSeg)
	indiceDestino := int((170 - vsSeg.Rect[0]) / segW)
	if !(170 >= vsSeg.Rect[0] && 170 <= vsSeg.Rect[0]+vsSeg.Rect[2] && 172 >= vsSeg.Rect[1] && 172 <= vsSeg.Rect[1]+vsSeg.Rect[3]) {
		t.Fatalf("precondición: C1=(170,172) fuera del frame del segmentado leído %v", vsSeg.Rect)
	}
	if indiceDestino != 2 || indiceDestino >= len(vsSeg.SegmentoTitulos) || indiceDestino == selPrevia {
		t.Fatalf("precondición: índice destino re-derivado=%d (anchoSegmento=%v), esperado 2 válido y != previo %d", indiceDestino, segW, selPrevia)
	}
	// C0=(160,40) FUERA del segmentado (el armado no lo debe
	// capturar: su captura precedería a la de pan).
	if 40 >= vsSeg.Rect[1] && 40 <= vsSeg.Rect[1]+vsSeg.Rect[3] {
		t.Fatalf("precondición: C0=(160,40) dentro del frame del segmentado %v: el armado lo capturaría el segmentado", vsSeg.Rect)
	}
	// (a) Began directo en C0 fuera del segmentado que arma el pan.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo fuera del segmentado", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	if m.segmentadoActivo {
		t.Fatal("precondición: segmentadoActivo=true tras el began armado fuera del segmentado, esperado false (su captura precedería a la de pan y el pan no habría armado)")
	}
	// (b)+(c): ocupado, moved@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 170, 172) // moved@C1 encolado sin entregar (dy=132>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=%d",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 170 || it.y != 172 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (170,172) sin bypass dentro del segmento destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (170,172)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("precondición: selección pre-sonda=%d, esperado previo %d intacto", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, segDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || segDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, segDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el segmentado ni se alcanza. La extracción
	// touchesEnded+coords no halla candidato (pendiente moved).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, segDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagSonda++
		}
	}
	t.Logf("tras sonda moved-segmentado-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d segDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=%d segmentadoActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, segDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSeg.SegmentoSeleccionado, m.segmentadoActivo)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=132>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como gesto (tambien para moved)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 || m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente previo %v (en el tope, dy descendente clampea a 0)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("la sonda cambió la selección del segmentado pese a la precedencia del bloque pan (sel=%d, previa=%d, destino=%d): la cadena ni se alcanza", vsSeg.SegmentoSeleccionado, selPrevia, indiceDestino)
	}
	if m.segmentadoActivo {
		t.Fatal("segmentadoActivo=true tras la sonda, esperado false (el segmentado nunca se capturó)")
	}
	if segDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", segDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (acción del segmentado), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 170 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto (la extracción touchesEnded no halla candidato: el pendiente es moved)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (170,172) recalculado al moved intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el moved
	// retenido ya no tiene pan (cerrado por la sonda), así que se
	// entrega exactamente una vez por la cadena genérica con
	// handler (endpoint de enviarToqueSelector que inicia el
	// evento del IMP e incrementa ToquesEntregados sin sumar
	// EventosBucle en este tramo: dyld.go:5498-5501, medido en
	// B187/B192/B196/B204) SIN cambiar la selección nunca:
	// condicionado a la captura armada, sin segmentadoActivo el
	// moved no alcanza el despachador, y aun con captura armada
	// la selección solo se fija para touchesEnded en esta rama
	// (despachador de segmentado invocado solo bajo touchesEnded
	// en enviarToqueSelector, dyld.go:5466). Sin rama fallback
	// de arnés en el código: el evento genérico se cierra SOLO
	// por Ejecutar y los pasos quedan asertados de forma
	// incondicional a su valor medido (3).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado moved-segmentado-pan-activo: via=Ejecutar-en-terminada pasos=%d activo=%v cola=%d sel=%d", pasos, m.EventoActivo, len(m.colaToques), vsSeg.SegmentoSeleccionado)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if pasos != 3 {
		t.Fatalf("pasos del drenado=%d, esperado exactamente 3 medidos (conteo asertado incondicional, sin fallback de arnés)", pasos)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("el drenado del moved cambió la selección del segmentado (sel=%d, previa=%d), esperado intacto (los moved no seleccionan segmentos)", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	if m.segmentadoActivo {
		t.Fatal("segmentadoActivo=true tras el drenado, esperado false (el segmentado nunca se capturó)")
	}
	segDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if segDiagTotal != 0 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 0 en todo el escenario (el segmentado nunca seleccionó)", segDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado exactamente 1 (endpoint genérico con handler incrementa al entregar el moved)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 0 (el endpoint genérico de enviarToqueSelector inicia sin sumar EventosBucle, dyld.go:5498-5501, medido)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado genérico)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado 0 en este contador)", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado por el consumo de la sonda (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-moved-segmentado-pan-activo: el bloque pan precede a la cadena, consume sin extraer el moved y dispara una vez; el drenado generico entrega una vez sin cambiar nunca la selección (via=Ejecutar-en-terminada, pasos=3)")
}

// TestIdleBeganSegmentadoPanActivoB209 (guarda solo-began con
// began pendiente sobre un UISegmentedControl y pan armado
// desde fuera, coords != origen, tests-only salvo arreglo si
// la guarda o la vía medidas difieren): complemento con
// segmentado de B205 (began sobre stepper con pan armado desde
// fuera: guarda anterior al bloque pan en la sonda; al drenar
// la captura began de stepper tomó el gesto sin incrementar y
// el pan conservó C0; ended de cierre incrementó una vez) y
// B201 (began sobre slider). Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(160,40) entregado directo
// FUERA del segmentado sobre el scroll que ARMA el pan (origen
// leído de panX0/panY0, panScroll leído, segmentadoActivo false
// leído tras armar —su captura began precedería a la de pan en
// esta rama, dyld.go:5224-5231, como en B201/B205—; adjunto de
// refresh del escenario B115: con dy>umbral la sonda NO debe
// disparar el pull —arranques==0 con adjunto es observable y
// refuerza que la guarda frena antes del bloque pan—); (b)
// evento ocupado abierto y segundo touchesBegan@C1=(170,172)
// encolado SIN entregar por EnviarToque began con bucle ocupado,
// DENTRO del segmento destino del UISegmentedControl añadido al
// fixture verificado POR OBSERVABLE (geometría leída del modelo:
// segmentado (20,150,200,44) con 3 títulos y ancho por segmento
// entero anchoSegmento de esta rama; índice destino
// re-derivado por la regla de esta rama
// (x-effX)/anchoSegmento == 2; selección PREVIA capturada sin
// manipularla: 0, estado inicial declarado del fixture) y con
// coords != origen (dy=132>60 desde C0, declarado); (c) cierre
// sin preservar ⇒ terminada con latch liberado B138 por camino
// real. MEDIDO esperado en sonda: la GUARDA SOLO-BEGAN retorna
// false antes del bloque pan (verificada por lectura en esta
// rama tras el guard B143 y antes del bloque pan:
// dyld.go:7516-7518): el pan SIGUE ARMADO con origen C0 intacto
// pese a dy>umbral con adjunto, y el segmentado NO se captura
// en la sonda (segmentadoActivo==false). MEDIDO al drenar (como
// en B201/B205, por analogía verificada por lectura): la
// captura began de segmentado (dyld.go:5224-5231, anterior a
// la de pan dyld.go:5360) toma el gesto SIN cambiar la
// selección (segmentadoActivo=true leído, Diag gesto iniciado,
// selección intacta, Δ0/0) y el pan NO se rearme (conserva
// origen C0 intacto leído: la captura retorna antes del bloque
// de pan). El ended de cierre declarado a las mismas coords C1
// se entrega por producción con segmentadoActivo armado y SÍ
// cambia la selección exactamente una vez por esa vía
// (aplicarSegmentadoDesdeX, dyld.go:5238-5243: 0->2, atribuida
// solo a ese tramo). Fixture declarado: segmentado añadido al
// fixture B115 por escritura directa del modelo con objeto
// libre 0x4900 (distinto del 0x4300 del scroll del fixture B27,
// como en B207/B208; vista UISegmentedControl (20,150,200,44)
// con 3 títulos y selección inicial 0, target/acción
// registrados) + stub ARM bx lr @0x7400 para la acción
// valueChanged (no ejercido en sonda ni en el drenado del
// began; ejercido solo en el cierre si Ejecutar alcanza su
// evento). Cierre del evento valueChanged al cierre:
// bifurcación declarada desde esta cabecera —Ejecutar en
// terminada con presupuesto acotado (100 pasos) y, solo si no
// termina ahí (medido con log), SvcEventoFin de arnés rotulado
// como tal (en B205 este mismo cierre terminó por Ejecutar en
// 2 pasos)—; la prosa de este test es condicional a la vía
// medida (nunca se afirma «drenado por producción» ni «el stub
// lo termina» para un cierre que no ocurrió por esa vía).
// Contraste en una frase: B205 fijó esta guarda con STEPPER
// (coords!=origen: frena antes del bloque pan; al drenar la
// captura de stepper tomó el gesto sin incrementar y el pan
// conservó C0); B208 fijó el moved sobre SEGMENTADO con pan
// (bloque pan consume sin extraer, nunca seleccionado); aquí el
// began sobre segmentado ni siquiera alcanza el bloque pan en
// la sonda, y al drenar la captura began de segmentado
// (anterior a la de pan) toma el gesto sin cambiar la selección
// todavía: la selección solo cambia una vez, en el ended de
// cierre declarado.
func TestIdleBeganSegmentadoPanActivoB209(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, solo en el cierre si Ejecutar lo alcanza)
	// Segmentado añadido al fixture (escritura directa del
	// modelo, declarada): UISegmentedControl (20,150,200,44)
	// con 3 títulos y selección inicial 0.
	const segObj = 0x4900
	m.HLE.Instancias[segObj] = "UISegmentedControl"
	m.HLE.Instancias[0x6004] = "DelegadoSegmentado"
	m.HLE.Metodos["DelegadoSegmentado"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[segObj] = &VistaUI{Objeto: segObj, Clase: "UISegmentedControl", Rect: [4]float32{20, 150, 200, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SegmentoTitulos: []string{"Uno", "Dos", "Tres"}, SegmentoSeleccionado: 0, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, segObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsSeg := m.HLE.Vistas[segObj]
	if vsSeg == nil || vsSeg.Clase != "UISegmentedControl" || len(vsSeg.SegmentoTitulos) != 3 {
		t.Fatalf("precondición vista segmentado=%+v, esperada UISegmentedControl con 3 títulos", vsSeg)
	}
	if vsSeg.Rect != [4]float32{20, 150, 200, 44} {
		t.Fatalf("precondición frame segmentado=%v, esperado (20,150,200,44)", vsSeg.Rect)
	}
	if vsSeg.SegmentoDeshabilitado {
		t.Fatal("precondición: segmentado deshabilitado en el modelo, esperado habilitado")
	}
	selPrevia := vsSeg.SegmentoSeleccionado
	// C1=(170,172) dentro del frame leído y en el segmento
	// destino re-derivado por la regla de esta rama
	// (índice=(x-effX)/anchoSegmento).
	segW := anchoSegmento(vsSeg)
	indiceDestino := int((170 - vsSeg.Rect[0]) / segW)
	if !(170 >= vsSeg.Rect[0] && 170 <= vsSeg.Rect[0]+vsSeg.Rect[2] && 172 >= vsSeg.Rect[1] && 172 <= vsSeg.Rect[1]+vsSeg.Rect[3]) {
		t.Fatalf("precondición: C1=(170,172) fuera del frame del segmentado leído %v", vsSeg.Rect)
	}
	if indiceDestino != 2 || indiceDestino >= len(vsSeg.SegmentoTitulos) || indiceDestino == selPrevia {
		t.Fatalf("precondición: índice destino re-derivado=%d (anchoSegmento=%v), esperado 2 válido y != previo %d", indiceDestino, segW, selPrevia)
	}
	// C0=(160,40) FUERA del segmentado (el armado no lo debe
	// capturar: su captura precedería a la de pan).
	if 40 >= vsSeg.Rect[1] && 40 <= vsSeg.Rect[1]+vsSeg.Rect[3] {
		t.Fatalf("precondición: C0=(160,40) dentro del frame del segmentado %v: el armado lo capturaría el segmentado", vsSeg.Rect)
	}
	// (a) Began directo en C0 fuera del segmentado que arma el pan.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo fuera del segmentado", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	if m.segmentadoActivo {
		t.Fatal("precondición: segmentadoActivo=true tras el began armado fuera del segmentado, esperado false (su captura precedería a la de pan y el pan no habría armado)")
	}
	// (b)+(c): ocupado, segundo began@C1 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 170, 172) // segundo began@C1 encolado sin entregar (dy=132>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=%d",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 170 || it.y != 172 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (170,172) sin bypass dentro del segmento destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,172)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("precondición: selección pre-sonda=%d, esperado previo %d intacto", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, segDiag0, gesto0 := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiag0++
		}
		if strings.Contains(e.Mensaje, "UISegmentedControl 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gesto0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || segDiag0 != 0 || gesto0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d gesto=%d, esperado 0/0/0/0 antes de la sonda", arranquesBase, controlUI0, segDiag0, gesto0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan pese a dy>umbral con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, segDiagSonda, gestoSonda := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagSonda++
		}
		if strings.Contains(e.Mensaje, "UISegmentedControl 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoSonda++
		}
	}
	t.Logf("tras sonda began-segmentado: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d segDiag=%d gesto=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=%d segmentadoActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, segDiagSonda, gestoSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSeg.SegmentoSeleccionado, m.segmentadoActivo)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began (dy=132>60 con adjunto), esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("la sonda cambió la selección pese a la guarda solo-began (sel=%d, previa=%d): ni siquiera alcanza el bloque pan ni la cadena", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	if m.segmentadoActivo {
		t.Fatal("segmentadoActivo=true tras la sonda, esperado false (el segmentado no se capturó en la sonda)")
	}
	if segDiagSonda != 0 || gestoSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d gesto=%d UIControl=%d, esperado 0/0/0 (sin despacho en ningún eslabón)", segDiagSonda, gestoSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 170 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,172) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C1 por producción vía Ejecutar en
	// terminada: la captura began de segmentado
	// (dyld.go:5224-5231, anterior a la de pan dyld.go:5360)
	// toma el gesto SIN cambiar la selección
	// (segmentadoActivo=true leído, Diag gesto iniciado,
	// selección intacta, Δ0/0) y el pan NO se rearme (conserva
	// origen C0 intacto leído: la captura retorna antes del
	// bloque de pan, como en B201/B205).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-segmentado: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) sel=%d segmentadoActivo=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsSeg.SegmentoSeleccionado, m.segmentadoActivo)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.segmentadoActivo {
		t.Fatal("tras drenar el began: segmentadoActivo=false, esperado true (la captura began de segmentado precedió a la de pan, dyld.go:5224-5231)")
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("el drenado del began cambió la selección (sel=%d, previa=%d), esperado intacto (la selección se fija al terminar, no en el began)", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado sigue armado SIN rearmar con origen C0 intacto (la captura de segmentado retorna antes del bloque de pan)", m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	gestoBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISegmentedControl 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBegan++
		}
	}
	if gestoBegan != 1 {
		t.Fatalf("Diag UISegmentedControl gesto iniciado tras drenar el began=%d, esperado exactamente 1 atribuido al drenado (captura began de segmentado, dyld.go:5229)", gestoBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C1. Con segmentadoActivo
	// armado, la vía de segmentadoActivo aplica la selección
	// una vez según SU x (dyld.go:5238-5243: 0->2), atribuida
	// solo a este tramo. Cierre del evento valueChanged
	// (bifurcación declarada desde la cabecera, como en B205):
	// Ejecutar con presupuesto acotado (100 pasos) y, solo si
	// no termina ahí (medido con log), SvcEventoFin de arnés
	// rotulado como tal (en B205 este mismo cierre terminó por
	// Ejecutar en 2 pasos).
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 170, 172)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó la acción del segmentado en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-segmentado: via=%s pasos=%d activo=%v panActivo=%v sel=%d segmentadoActivo=%v", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsSeg.SegmentoSeleccionado, m.segmentadoActivo)
	if m.EventoActivo {
		t.Fatalf("el evento valueChanged del segmentado no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.segmentadoActivo {
		t.Fatal("segmentadoActivo sigue true tras el ended de cierre, esperado false (la vía de segmentadoActivo lo libera, dyld.go:5240)")
	}
	if vsSeg.SegmentoSeleccionado != indiceDestino {
		t.Fatalf("selección tras cierre=%d, esperado exactamente índice destino %d cambiado una vez solo por el cierre", vsSeg.SegmentoSeleccionado, indiceDestino)
	}
	segDiagTotal, arranquesTotal, controlUITotal, gestoTotal := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "UISegmentedControl 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoTotal++
		}
	}
	if segDiagTotal != 1 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began cambiaron la selección)", segDiagTotal)
	}
	if gestoTotal != 1 {
		t.Fatalf("Diag UISegmentedControl gesto TOTAL=%d, esperado exactamente 1 atribuido solo al drenado del began (captura de segmentado)", gestoTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (valueChanged incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de segmentadoActivo retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único cambio de selección es el del segmentado al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-segmentado: la guarda solo-began frena la sonda antes del bloque pan; el drenado captura el segmentado sin cambiar la selección (captura de segmentado anterior a la de pan) y el ended de cierre cambia la selección una sola vez (via=%s)", viaCierre)
}

// TestIdleBeganSegmentadoOrigenPanActivoB210 (guarda solo-began
// con began pendiente EN EL ORIGEN sobre un UISegmentedControl,
// vía alternativa (B) declarada, tests-only salvo arreglo si la
// traza medida difiere): complemento en origen de B209 (began
// sobre segmentado con coords!=origen y pan armado desde fuera:
// guarda anterior al bloque pan en la sonda; al drenar la
// captura began de segmentado tomó el gesto sin cambiar la
// selección y el pan conservó C0) y simétrico con segmentado de
// B206 (began en el origen sobre stepper por la vía B) y B202
// (began en el origen sobre slider por la vía alternativa).
// REALIZACIÓN DECLARADA (fijada por lectura antes de montar,
// según el refuerzo): la realización (A) enunciada es
// geométricamente inconsistente —C0 no puede estar a la vez
// fuera del segmentado (para armar el pan) y dentro (para que
// el segundo began caiga sobre el segmentado con
// coords==origen)— y, con C0 dentro del segmentado, el PRIMER
// began lo captura el segmentado (enviarToqueSelector,
// dyld.go:5224-5231: la captura began de segmentado precede a
// la de pan dyld.go:5360, medido en B209), así que el pan
// NUNCA arma con origen C0 dentro del segmentado por la vía
// real. Se ejecuta la vía (B): primer began captura segmentado
// sin seleccionar ni armar pan, sonda por la guarda solo-began
// sin consumir, drenado por recaptura de segmentado sin
// seleccionar, ended de cierre que selecciona exactamente una
// vez —sin deshabilitar el control ni manipular el modelo para
// forzar el armado, como en B202/B206—. NOTA DE
// NO-DISCRIMINACIÓN (condición de destino, incorporada desde el
// diseño): con coords==origen (y aquí además sin pan armado)
// este pin NO discrimina observacionalmente la guarda
// solo-began frente a B158+guarda-no-ended —sin la guarda, el
// bloque pan se saltaría por panActivo==false (o la sub-rama de
// tap no desarmaría con began pendiente, dyld.go:7558) y la
// guarda no-ended retornaría con el mismo observable Δ0/0—; la
// atribución vale por lectura del orden (B143
// dyld.go:7497-7508, solo-began dyld.go:7516-7518, bloque pan
// dyld.go:7519). Sobre el no-rearme al drenar: con C0 dentro
// del segmentado el observable que lo discrimina es
// panActivo==false sostenido con panX0/panY0/panScroll a cero
// leídos (el pan nunca armó, así que no hay rearme que
// observar: declarado indeterminado por construcción más allá
// de ese hecho). Secuencia real sin manipular latch/panActivo:
// (a) began@C0=(170,172) entregado directo: la captura began de
// segmentado gana (segmentadoActivo=true, Diag gesto iniciado,
// selección intacta) y el pan NO arma (panActivo=false leído:
// hecho medido central de este pin). Segmentado verificado POR
// OBSERVABLE (frame (20,150,200,44) leído del modelo, dentro
// del scroll (0,0,320,240) del fixture B115; C0 en el segmento
// destino re-derivado por la regla de esta rama
// (x-effX)/anchoSegmento == 2; selección PREVIA capturada sin
// manipularla: 0, estado inicial declarado del fixture);
// adjunto de refresh del escenario B115 (ningún tramo debe
// disparar el pull: arranques==0 observable). (b) evento
// ocupado abierto y segundo touchesBegan@C0 encolado SIN
// entregar por EnviarToque began con bucle ocupado, con coords
// IGUALES al origen exacto (x/y del ítem == C0 secundario: el
// punto de la captura previa, 170,172, asertadas en pre-sonda;
// espejo sel==touchesBegan verificado). (c) cierre sin preservar
// ⇒ terminada con latch liberado B138 por camino real. MEDIDO
// en sonda: la GUARDA SOLO-BEGAN retorna false antes del bloque
// pan (atribución por lectura del orden, con la nota de
// no-discriminación de arriba): sin consumo (Δ0/0), sin captura
// nueva del segmentado (Diag gesto sin delta en la sonda —el
// gesto ya venía capturado del primer began—, selección
// intacta), began intacto en cola. MEDIDO al drenar: la captura
// began de segmentado recaptura el gesto sin cambiar la
// selección (Diag gesto ==2 en total: primer began + drenado;
// selección intacta; Δ0/0) y el pan sigue sin armar
// (panActivo==false, panX0/panY0 a cero leídos). El ended de
// cierre declarado a las mismas coords C0 se entrega por
// producción con segmentadoActivo armado y SÍ cambia la
// selección exactamente una vez por esa vía
// (aplicarSegmentadoDesdeX, dyld.go:5238-5243: 0->2, atribuida
// solo a ese tramo). Fixture declarado: segmentado añadido al
// fixture B115 por escritura directa del modelo con objeto
// libre 0x4900 (distinto del 0x4300 del scroll del fixture B27,
// como en B207-B209) + stub ARM bx lr @0x7400 para la acción
// valueChanged (ejercido solo en el cierre vía Ejecutar).
// Cierre del evento valueChanged al cierre: bifurcación
// declarada desde esta cabecera —Ejecutar en terminada con
// presupuesto acotado (100 pasos) y, solo si no termina ahí
// (medido con log), SvcEventoFin de arnés rotulado como tal
// (en B209 este mismo cierre terminó por Ejecutar en 2 pasos)—;
// la prosa es condicional a la vía medida. Contraste en una
// frase: B206 fijó esta guarda en el origen con STEPPER por la
// vía (B) (el pan nunca armó con origen dentro del stepper;
// drenado por captura de stepper sin incrementar); B209 fijó el
// began sobre SEGMENTADO con coords!=origen y pan armado desde
// fuera (guarda anterior al bloque pan; al drenar la captura
// de segmentado tomó el gesto sin cambiar la selección y el pan
// conservó C0); aquí el began en el origen sobre segmentado ni
// siquiera alcanza el bloque pan en la sonda —porque con C0
// dentro del segmentado el pan nunca puede armar por la vía
// real— y el segmentado nunca cambia la selección en ningún
// tramo del retenido, solo en el ended de cierre declarado.
func TestIdleBeganSegmentadoOrigenPanActivoB210(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7400, 0xE12FFF1E) // valorCambiado:: bx lr (ARM, solo en el cierre via Ejecutar)
	// Segmentado añadido al fixture (escritura directa del
	// modelo, declarada): UISegmentedControl (20,150,200,44)
	// con 3 títulos y selección inicial 0.
	const segObj = 0x4900
	m.HLE.Instancias[segObj] = "UISegmentedControl"
	m.HLE.Instancias[0x6004] = "DelegadoSegmentado"
	m.HLE.Metodos["DelegadoSegmentado"] = map[string]uint32{"valorCambiado:": 0x7400}
	m.HLE.Vistas[segObj] = &VistaUI{Objeto: segObj, Clase: "UISegmentedControl", Rect: [4]float32{20, 150, 200, 44}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, SegmentoTitulos: []string{"Uno", "Dos", "Tres"}, SegmentoSeleccionado: 0, SliderTarget: 0x6004, SliderAccion: "valorCambiado:"}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, segObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsSeg := m.HLE.Vistas[segObj]
	if vsSeg == nil || vsSeg.Clase != "UISegmentedControl" || len(vsSeg.SegmentoTitulos) != 3 {
		t.Fatalf("precondición vista segmentado=%+v, esperada UISegmentedControl con 3 títulos", vsSeg)
	}
	if vsSeg.Rect != [4]float32{20, 150, 200, 44} {
		t.Fatalf("precondición frame segmentado=%v, esperado (20,150,200,44)", vsSeg.Rect)
	}
	if vsSeg.SegmentoDeshabilitado {
		t.Fatal("precondición: segmentado deshabilitado en el modelo, esperado habilitado (con deshabilitado no habría captura y este pin cambiaría de escenario)")
	}
	selPrevia := vsSeg.SegmentoSeleccionado
	// C0=(170,172) dentro del frame del segmentado y en el
	// segmento destino re-derivado por la regla de esta rama
	// (índice=(x-effX)/anchoSegmento), y dentro del scroll leído
	// (punto común por camino real).
	segW := anchoSegmento(vsSeg)
	indiceDestino := int((170 - vsSeg.Rect[0]) / segW)
	if !(170 >= vsSeg.Rect[0] && 170 <= vsSeg.Rect[0]+vsSeg.Rect[2] && 172 >= vsSeg.Rect[1] && 172 <= vsSeg.Rect[1]+vsSeg.Rect[3]) {
		t.Fatalf("precondición: C0=(170,172) fuera del frame del segmentado leído %v", vsSeg.Rect)
	}
	if indiceDestino != 2 || indiceDestino >= len(vsSeg.SegmentoTitulos) || indiceDestino == selPrevia {
		t.Fatalf("precondición: índice destino re-derivado=%d (anchoSegmento=%v), esperado 2 válido y != previo %d", indiceDestino, segW, selPrevia)
	}
	scrollVista := m.HLE.Vistas[scroll]
	if scrollVista == nil || !(170 >= scrollVista.Rect[0] && 170 <= scrollVista.Rect[0]+scrollVista.Rect[2] && 172 >= scrollVista.Rect[1] && 172 <= scrollVista.Rect[1]+scrollVista.Rect[3]) {
		t.Fatalf("precondición: C0=(170,172) fuera del frame del scroll leído %v (sin solape scroll/segmentado no hay punto común)", scrollVista.Rect)
	}
	// (a) Primer began@C0 DENTRO del segmentado: la captura
	// began de segmentado (dyld.go:5224-5231) precede a la de
	// pan (dyld.go:5360): el pan NO arma (hecho medido central,
	// declarado en la cabecera). Se aserta tal cual.
	enviarPanB27(t, m, "began", 170, 172)
	t.Logf("tras primer began@C0 en segmentado: panActivo=%v origen=(%v,%v) segmentadoActivo=%v sel=%d activo=%v", m.panActivo, m.panX0, m.panY0, m.segmentadoActivo, vsSeg.SegmentoSeleccionado, m.EventoActivo)
	if m.panActivo {
		t.Fatal("el primer began dentro del segmentado armó el pan: contradice la traza leída (captura de segmentado dyld.go:5224 precede a la de pan dyld.go:5360); fijar como hecho medido distinto antes de seguir")
	}
	if !m.segmentadoActivo {
		t.Fatal("el primer began dentro del segmentado no capturó el segmentado (segmentadoActivo=false): contradice la captura began de segmentado dyld.go:5224-5231")
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("el primer began cambió la selección=%d, esperado previo %d intacto (la selección se fija al terminar, no en el began)", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	// La captura began de segmentado no inicia evento: la cola
	// debe estar vacía y sin evento activo tras el primer began.
	if m.EventoActivo || len(m.colaToques) != 0 {
		t.Fatalf("tras el primer began: activo=%v cola=%+v, esperado false/vacía (captura sin iniciar evento ni encolar)", m.EventoActivo, m.colaToques)
	}
	// (b)+(c): ocupado, segundo began@C0 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 170, 172) // segundo began@C0==origen encolado sin entregar
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v segmentadoActivo=%v cola=%+v offsetY=%v selPrevia=%d",
		m.terminada, m.ToquesUIKit, m.panActivo, m.segmentadoActivo, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPrevia)
	// Pre-sonda completo (base exacta: gesto==1 del primer began):
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if m.panActivo {
		t.Fatal("precondición: panActivo=true, esperado false (el pan nunca armó: la captura de segmentado ganó el primer began, declarado)")
	}
	if !m.segmentadoActivo {
		t.Fatal("precondición: segmentadoActivo=false, esperado true del primer began (captura de segmentado vigente)")
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C0 retenido", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 170 || it.y != 172 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (170,172) sin bypass en el punto C0 de la captura previa", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,172)==C0 (sel del espejo verificado)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("precondición: selección pre-sonda=%d, esperado previo %d intacto", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (ningún began armó pan aquí)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, segDiag0, gestoBase := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiag0++
		}
		if strings.Contains(e.Mensaje, "UISegmentedControl 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBase++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || segDiag0 != 0 || gestoBase != 1 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d valueChanged=%d gesto=%d, esperado exactamente 0/0/0/1 (el gesto es el primer began, declarado)", arranquesBase, controlUI0, segDiag0, gestoBase)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan (atribución por lectura del orden; nota de
	// no-discriminación en la cabecera).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, segDiagSonda, gestoSonda := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagSonda++
		}
		if strings.Contains(e.Mensaje, "UISegmentedControl 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoSonda++
		}
	}
	t.Logf("tras sonda began-segmentado-origen: refrescando=%v panActivo=%v segmentadoActivo=%v offsetY=%v arranques=%d UIControl=%d segDiag=%d gesto=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=%d",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.segmentadoActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, segDiagSonda, gestoSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsSeg.SegmentoSeleccionado)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began, esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("panActivo=true tras la sonda, esperado sigue false (nunca armó: la captura de segmentado ganó el primer began, declarado)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("la sonda cambió la selección pese a la guarda solo-began (sel=%d, previa=%d): ni siquiera alcanza el bloque pan ni la cadena", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	if segDiagSonda != segDiag0 || gestoSonda != gestoBase || controlUISonda != controlUI0 {
		t.Fatalf("Diag tras sonda: valueChanged=%d gesto=%d UIControl=%d, esperado sin delta sobre bases %d/%d/%d (sin captura ni despacho nuevos en la sonda)", segDiagSonda, gestoSonda, controlUISonda, segDiag0, gestoBase, controlUI0)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 170 || m.colaToques[0].y != 172 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C0 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 172 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,172) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C0 retenido por producción vía Ejecutar
	// en terminada: la captura began de segmentado recaptura el
	// gesto sin cambiar la selección (Diag gesto ==2 en total:
	// primer began + este drenado; selección intacta; Δ0/0) y
	// el pan sigue sin armar (panActivo==false, panX0/panY0 a
	// cero leídos: el observable del no-rearme aquí es que
	// nunca armó).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-segmentado-origen: pasos=%d activo=%v cola=%d panActivo=%v segmentadoActivo=%v sel=%d", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.segmentadoActivo, vsSeg.SegmentoSeleccionado)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.segmentadoActivo {
		t.Fatal("tras drenar el began: segmentadoActivo=false, esperado true (la captura began de segmentado recapturó el gesto, dyld.go:5224-5231)")
	}
	if vsSeg.SegmentoSeleccionado != selPrevia {
		t.Fatalf("el drenado del began cambió la selección (sel=%d, previa=%d), esperado intacto (la selección se fija al terminar, no en el began)", vsSeg.SegmentoSeleccionado, selPrevia)
	}
	if m.panActivo || m.panX0 != 0 || m.panY0 != 0 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado false/(0,0) (el pan nunca armó con C0 dentro del segmentado; no hay rearme que observar)", m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	gestoBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UISegmentedControl 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBegan++
		}
	}
	if gestoBegan != 2 {
		t.Fatalf("Diag UISegmentedControl gesto iniciado tras drenar el began=%d, esperado exactamente 2 en total (primer began + este drenado, ambos por captura de segmentado)", gestoBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C0. Con segmentadoActivo
	// armado, la vía de segmentadoActivo aplica la selección
	// una vez según SU x (dyld.go:5238-5243: 0->2), atribuida
	// solo a este tramo. Cierre del evento valueChanged
	// (bifurcación declarada desde la cabecera, como en B209):
	// Ejecutar con presupuesto acotado (100 pasos) y, solo si
	// no termina ahí (medido con log), SvcEventoFin de arnés
	// rotulado como tal (en B209 este mismo cierre terminó por
	// Ejecutar en 2 pasos).
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 170, 172)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó la acción del segmentado en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-segmentado-origen: via=%s pasos=%d activo=%v panActivo=%v sel=%d segmentadoActivo=%v", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsSeg.SegmentoSeleccionado, m.segmentadoActivo)
	if m.EventoActivo {
		t.Fatalf("el evento valueChanged del segmentado no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.segmentadoActivo {
		t.Fatal("segmentadoActivo sigue true tras el ended de cierre, esperado false (la vía de segmentadoActivo lo libera, dyld.go:5240)")
	}
	if m.panActivo {
		t.Fatal("panActivo=true tras el cierre, esperado false sostenido (el pan nunca armó en este escenario, declarado)")
	}
	if vsSeg.SegmentoSeleccionado != indiceDestino {
		t.Fatalf("selección tras cierre=%d, esperado exactamente índice destino %d cambiado una vez solo por el cierre", vsSeg.SegmentoSeleccionado, indiceDestino)
	}
	segDiagTotal, arranquesTotal, controlUITotal, gestoTotal := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "valueChanged -> IMP") {
			segDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "UISegmentedControl 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoTotal++
		}
	}
	if segDiagTotal != 1 {
		t.Fatalf("Diag valueChanged TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni primer began ni drenado cambiaron la selección)", segDiagTotal)
	}
	if gestoTotal != 2 {
		t.Fatalf("Diag UISegmentedControl gesto TOTAL=%d, esperado exactamente 2 (primer began + drenado del retenido, ambos captura de segmentado; la sonda no sumó ninguno)", gestoTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (ningún tramo armó pan ni disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (valueChanged incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de segmentadoActivo retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único cambio de selección es el del segmentado al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-segmentado-origen: el primer began dentro del segmentado lo captura sin armar pan (via B declarada); la guarda solo-began frena la sonda sin consumo; el drenado recaptura sin cambiar la selección y el ended de cierre cambia la selección una sola vez (via=%s)", viaCierre)
}

// TestIdleEndedPickerPanActivoB211 (precedencia del bloque pan
// con ended pendiente sobre un UIPickerView y pan armado desde
// fuera, coords != origen, tests-only salvo arreglo si la
// precedencia medida difiere): complemento con picker de B207
// (ended sobre segmentado: el bloque pan consume+extrae sin
// cambiar la selección) y B203 (precedencia para stepper). El
// armado se hace con un began FUERA del picker (su captura
// began precedería a la de pan en esta rama, como en
// B201/B203/B209). Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(160,40) entregado directo FUERA del
// picker sobre el scroll que ARMA el pan (origen leído de
// panX0/panY0, panScroll leído, pickerActivo false leído tras
// armar; adjunto de refresh del escenario B115/B207: el disparo
// del pull en la sonda es la evidencia fuerte junto al
// offset); (b) evento ocupado abierto y touchesEnded@C1=
// (170,222) encolado SIN entregar por EnviarToque ended con
// bucle ocupado, DENTRO de la fila destino del UIPickerView
// añadido al fixture verificado POR OBSERVABLE (geometría leída
// del modelo: picker (20,150,200,144) con 2 componentes x 3
// filas de altoFilaPicker=36; componente/fila destino
// re-derivados por la regla de esta rama
// (comp=(x-effX)/anchoComponentePicker==1,
// fila=(y-effY)/altoFilaPicker==2); selección PREVIA capturada
// sin manipularla: [0,0], estado inicial declarado del fixture)
// y con coords != origen (dy=182>60 desde C0, declarado: ejerce
// la rama de consumo con disparo de pullrefresh por el adjunto
// como evidencia fuerte); (c) cierre sin preservar ⇒ terminada
// con latch liberado B138 por camino real. MEDIDO esperado: la
// rama de consumo del bloque pan (anterior a
// guarda/cadena/fallback) aplica pan con C1 (dispara el pull
// una vez), cierra el pan como ended consumido, EXTRAE el ended
// por sel+coords (B138) y retorna true sin iniciar evento — la
// cadena idle (picker/…) ni se alcanza, ni la guarda de
// tracking del picker se ejercita, y la selección NUNCA cambia
// en todo el escenario. Fixture declarado: picker añadido al
// fixture B115 por escritura directa del modelo con objeto
// libre 0x4a00 (distinto del 0x4300 del scroll del fixture B27,
// como en B207-B210; vista UIPickerView (20,150,200,144) con 2
// componentes x 3 filas y selección inicial [0,0], delegate
// registrado con stub ARM bx lr @0x7500 no ejercido: el delegate
// ni se inicia en la sonda ni al drenar —el ítem ya extraído—).
// Contraste en una frase: B168 caracterizó el
// ended-sobre-picker SIN pan como no-consumido por guarda de
// tracking (sin captura ni selección en la sonda idle, drenado
// genérico contado sin mutar selección); B207 fijó la
// precedencia para segmentado (bloque pan consume+extrae sin
// cambiar nunca la selección); aquí el único cambio de estado
// es panActivo=true con coords!=origen y el consumidor pasa a
// ser el bloque pan, anterior en la ruta a guarda
// solo-began/cadena/fallback, sin cambiar nunca la selección
// del picker.
func TestIdleEndedPickerPanActivoB211(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7500, 0xE12FFF1E) // pickerView:didSelectRow:inComponent:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Picker añadido al fixture (escritura directa del modelo,
	// declarada): UIPickerView (20,150,200,144) 2x3.
	const pkObj = 0x4a00
	m.HLE.Instancias[pkObj] = "UIPickerView"
	m.HLE.Instancias[0x6004] = "DelegadoPicker"
	m.HLE.Metodos["DelegadoPicker"] = map[string]uint32{"pickerView:didSelectRow:inComponent:": 0x7500}
	m.HLE.Vistas[pkObj] = &VistaUI{Objeto: pkObj, Clase: "UIPickerView", Rect: [4]float32{20, 150, 200, 144}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, PickerComponentes: [][]string{{"Uno", "Dos", "Tres"}, {"A", "B", "C"}}, PickerSeleccion: []int{0, 0}, PickerDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, pkObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsPicker := m.HLE.Vistas[pkObj]
	if vsPicker == nil || vsPicker.Clase != "UIPickerView" || len(vsPicker.PickerComponentes) != 2 || len(vsPicker.PickerSeleccion) != 2 {
		t.Fatalf("precondición vista picker=%+v, esperada UIPickerView 2 componentes con selección", vsPicker)
	}
	if vsPicker.Rect != [4]float32{20, 150, 200, 144} {
		t.Fatalf("precondición frame picker=%v, esperado (20,150,200,144)", vsPicker.Rect)
	}
	if vsPicker.PickerDeshabilitado {
		t.Fatal("precondición: picker deshabilitado en el modelo, esperado habilitado")
	}
	selPrevia := append([]int(nil), vsPicker.PickerSeleccion...)
	// C1=(170,222) dentro del frame leído y en la fila destino
	// re-derivada por la regla de esta rama
	// (comp=(x-effX)/anchoComponentePicker,
	// fila=(y-effY)/altoFilaPicker).
	anchoComp := anchoComponentePicker(vsPicker.Rect[2], len(vsPicker.PickerComponentes))
	compDestino := int((170 - vsPicker.Rect[0]) / anchoComp)
	filaDestino := int((222 - vsPicker.Rect[1]) / float32(altoFilaPicker))
	if !(170 >= vsPicker.Rect[0] && 170 <= vsPicker.Rect[0]+vsPicker.Rect[2] && 222 >= vsPicker.Rect[1] && 222 <= vsPicker.Rect[1]+vsPicker.Rect[3]) {
		t.Fatalf("precondición: C1=(170,222) fuera del frame del picker leído %v", vsPicker.Rect)
	}
	if compDestino != 1 || filaDestino != 2 || filaDestino >= len(vsPicker.PickerComponentes[compDestino]) || vsPicker.PickerSeleccion[compDestino] == filaDestino {
		t.Fatalf("precondición: destino re-derivado=(comp=%d fila=%d anchoComp=%v), esperado (1,2) válido y != selección previa %v", compDestino, filaDestino, anchoComp, selPrevia)
	}
	// C0=(160,40) FUERA del picker (el armado no lo debe
	// capturar: su captura precedería a la de pan).
	if 40 >= vsPicker.Rect[1] && 40 <= vsPicker.Rect[1]+vsPicker.Rect[3] {
		t.Fatalf("precondición: C0=(160,40) dentro del frame del picker %v: el armado lo capturaría el picker", vsPicker.Rect)
	}
	// (a) Began directo en C0 fuera del picker que arma el pan.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo fuera del picker", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	if m.pickerActivo {
		t.Fatal("precondición: pickerActivo=true tras el began armado fuera del picker, esperado false (su captura precedería a la de pan y el pan no habría armado)")
	}
	// (b)+(c): ocupado, ended@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "ended", 170, 222) // ended@C1 encolado sin entregar (dy=182>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el ended@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesEnded:withEvent:" || it.x != 170 || it.y != 222 || it.bypass {
		t.Fatalf("precondición ended=%+v, esperado ended (170,222) sin bypass dentro de la fila destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesEnded:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 222 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesEnded (170,222)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if len(vsPicker.PickerSeleccion) != len(selPrevia) || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("precondición: selección pre-sonda=%v, esperado previo %v intacto", vsPicker.PickerSeleccion, selPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, pickerDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") {
			pickerDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || pickerDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UIPickerView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, pickerDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el picker ni se alcanza.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, pickerDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") {
			pickerDiagSonda++
		}
	}
	t.Logf("tras sonda picker-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d pickerDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=%v pickerActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, pickerDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsPicker.PickerSeleccion, m.pickerActivo)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=182>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como ended")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 || m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente previo %v (en el tope, dy descendente clampea a 0)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if len(vsPicker.PickerSeleccion) != len(selPrevia) || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("la sonda cambió la selección del picker pese a la precedencia del bloque pan (sel=%v, previa=%v): la cadena ni se alcanza", vsPicker.PickerSeleccion, selPrevia)
	}
	if m.pickerActivo {
		t.Fatal("pickerActivo=true tras la sonda, esperado false (el picker nunca se capturó)")
	}
	if pickerDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UIPickerView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", pickerDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (delegate del picker), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola tras sonda=%d (%+v), esperado 0: la rama de consumo extrae el ended por sel+coords (B138)", len(m.colaToques), m.colaToques)
	}
	if m.tocoPendiente {
		t.Fatal("tocoPendiente sigue true tras extraer el único ended en la sonda, esperado false")
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Cierre por producción vía Ejecutar en terminada: no queda
	// nada en cola ni evento iniciado por la sonda, así que el
	// bucle sale en 0 pasos ASERTADOS sin afirmar drenado alguno
	// sobre un evento inexistente; el picker nunca selecciona.
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("cierre picker-pan-activo: pasos=%d activo=%v cola=%d sel=%v", pasos, m.EventoActivo, len(m.colaToques), vsPicker.PickerSeleccion)
	if pasos != 0 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 0 medidos (conteo asertado, no solo logueado: nada en cola ni evento iniciado)", pasos)
	}
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("cierre incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if len(vsPicker.PickerSeleccion) != len(selPrevia) || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("la selección del picker cambió al cerrar (sel=%v, previa=%v), esperado intacto en todo el escenario", vsPicker.PickerSeleccion, selPrevia)
	}
	pickerDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIPickerView 0x") {
			pickerDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if pickerDiagTotal != 0 {
		t.Fatalf("Diag UIPickerView TOTAL=%d, esperado exactamente 0 en todo el escenario (el picker nunca seleccionó)", pickerDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (sin segunda entrega del ended)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado 0", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-ended-picker-pan-activo: el bloque pan precede a la cadena, consume+extrae y dispara una vez; el picker nunca cambia la selección")
}

// TestIdleMovedPickerPanActivoB212 (precedencia del bloque pan
// con moved pendiente sobre un UIPickerView y pan armado desde
// fuera, coords != origen, tests-only salvo arreglo si la
// precedencia medida difiere): complemento con picker de B208
// (moved sobre segmentado con pan: consume sin extraer, drenado
// genérico sin cambiar la selección) y B204 (moved sobre
// stepper con pan). El armado se hace con un began FUERA del
// picker (su captura began precedería a la de pan en esta
// rama, como en B211). Secuencia real sin manipular latch/
// panActivo: (a) began@C0=(160,40) entregado directo FUERA del
// picker sobre el scroll que ARMA el pan (origen leído de
// panX0/panY0, panScroll leído, pickerActivo false leído tras
// armar; adjunto de refresh del escenario B115/B211: el disparo
// del pull en la sonda es la evidencia fuerte junto al
// offset); (b) evento ocupado abierto y touchesMoved@C1=
// (170,222) encolado SIN entregar por EnviarToque moved con
// bucle ocupado, DENTRO de la fila destino del UIPickerView
// añadido al fixture verificado POR OBSERVABLE (geometría leída
// del modelo: picker (20,150,200,144) con 2 componentes x 3
// filas de altoFilaPicker=36; componente/fila destino
// re-derivados por la regla de esta rama
// (comp=(x-effX)/anchoComponentePicker==1,
// fila=(y-effY)/altoFilaPicker==2); selección PREVIA capturada
// sin manipularla: [0,0], estado inicial declarado del fixture)
// y con coords != origen (dy=182>60 desde C0, declarado: ejerce
// la rama de consumo con disparo de pullrefresh por el adjunto);
// (c) cierre sin preservar ⇒ terminada con latch liberado B138
// por camino real. MEDIDO esperado: la rama de consumo del
// bloque pan (anterior a guarda/cadena/fallback) aplica pan con
// C1 (dispara el pull una vez), cierra el pan como gesto
// consumido también para moved (panActivo=false incondicional
// en la rama), y la extracción por sel touchesEnded+coords
// excluyendo bypass NO encuentra candidato (el pendiente es
// moved: el ítem queda intacto en cola, espejo recalculado a
// él); retorna true sin iniciar evento — la cadena idle
// (picker/…) ni se alcanza y la selección NUNCA cambia. Al
// drenar, el moved se entrega exactamente una vez por la
// cadena genérica con el pan ya cerrado por la sonda (IMP
// moved de VistaPrueba, endpoint con handler que incrementa
// ToquesEntregados sin sumar EventosBucle en este tramo,
// dyld.go:5498-5501) SIN cambiar la selección nunca:
// condicionado a la captura armada, sin pickerActivo el moved
// no alcanza el despachador, y aun con captura armada la
// selección solo se fija para touchesEnded en esta rama
// (despachador de picker invocado solo bajo touchesEnded en
// enviarToqueSelector). Sin ended de cierre afirmado en este
// escenario (como en B208): la secuencia termina con el drenado
// del moved —cola vacía, selección intacta—; ningún tramo
// selecciona de principio a fin. Fixture declarado: picker
// añadido al fixture B115 por escritura directa del modelo con
// objeto libre 0x4a00 (distinto del 0x4300 del scroll del
// fixture B27, como en B211; vista UIPickerView
// (20,150,200,144) con 2 componentes x 3 filas y selección
// inicial [0,0], delegate registrado) + stubs: Thumb bx lr
// 0x4770@0x7100 para el IMP moved de VistaPrueba (ejercido al
// drenar por la cadena genérica con handler, como en B208) y
// ARM bx lr @0x7500 para el delegate del picker (no ejercido:
// ni la sonda ni el drenado lo inician). Cierre del evento
// genérico: SOLO Ejecutar en terminada, sin rama fallback de
// arnés en el código (condición de destino en B189): aserción
// de pasos incondicional (pasos==3 medido, Fatal si difiere).
// Contraste en una frase: B208 fijó el moved sobre SEGMENTADO
// con pan (consumo sin extracción, drenado genérico sin cambiar
// la selección); B211 fijó el ended sobre PICKER con pan
// consumido+extraído sin cambiar nunca la selección; aquí el
// moved sobre picker ni se selecciona en la sonda ni al drenar,
// y el picker nunca cambia en ningún tramo del retenido.
func TestIdleMovedPickerPanActivoB212(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir16(0x7100, 0x4770)     // touchesMoved: bx lr (Thumb, ejercido solo al drenar por la cadena generica)
	m.Memoria.Escribir32(0x7500, 0xE12FFF1E) // pickerView:didSelectRow:inComponent:: bx lr (ARM, no ejercido si precede el bloque pan)
	// Picker añadido al fixture (escritura directa del modelo,
	// declarada): UIPickerView (20,150,200,144) 2x3.
	const pkObj = 0x4a00
	m.HLE.Instancias[pkObj] = "UIPickerView"
	m.HLE.Instancias[0x6004] = "DelegadoPicker"
	m.HLE.Metodos["DelegadoPicker"] = map[string]uint32{"pickerView:didSelectRow:inComponent:": 0x7500}
	m.HLE.Vistas[pkObj] = &VistaUI{Objeto: pkObj, Clase: "UIPickerView", Rect: [4]float32{20, 150, 200, 144}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, PickerComponentes: [][]string{{"Uno", "Dos", "Tres"}, {"A", "B", "C"}}, PickerSeleccion: []int{0, 0}, PickerDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, pkObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsPicker := m.HLE.Vistas[pkObj]
	if vsPicker == nil || vsPicker.Clase != "UIPickerView" || len(vsPicker.PickerComponentes) != 2 || len(vsPicker.PickerSeleccion) != 2 {
		t.Fatalf("precondición vista picker=%+v, esperada UIPickerView 2 componentes con selección", vsPicker)
	}
	if vsPicker.Rect != [4]float32{20, 150, 200, 144} {
		t.Fatalf("precondición frame picker=%v, esperado (20,150,200,144)", vsPicker.Rect)
	}
	if vsPicker.PickerDeshabilitado {
		t.Fatal("precondición: picker deshabilitado en el modelo, esperado habilitado")
	}
	selPrevia := append([]int(nil), vsPicker.PickerSeleccion...)
	// C1=(170,222) dentro del frame leído y en la fila destino
	// re-derivada por la regla de esta rama
	// (comp=(x-effX)/anchoComponentePicker,
	// fila=(y-effY)/altoFilaPicker).
	anchoComp := anchoComponentePicker(vsPicker.Rect[2], len(vsPicker.PickerComponentes))
	compDestino := int((170 - vsPicker.Rect[0]) / anchoComp)
	filaDestino := int((222 - vsPicker.Rect[1]) / float32(altoFilaPicker))
	if !(170 >= vsPicker.Rect[0] && 170 <= vsPicker.Rect[0]+vsPicker.Rect[2] && 222 >= vsPicker.Rect[1] && 222 <= vsPicker.Rect[1]+vsPicker.Rect[3]) {
		t.Fatalf("precondición: C1=(170,222) fuera del frame del picker leído %v", vsPicker.Rect)
	}
	if compDestino != 1 || filaDestino != 2 || filaDestino >= len(vsPicker.PickerComponentes[compDestino]) || vsPicker.PickerSeleccion[compDestino] == filaDestino {
		t.Fatalf("precondición: destino re-derivado=(comp=%d fila=%d anchoComp=%v), esperado (1,2) válido y != selección previa %v", compDestino, filaDestino, anchoComp, selPrevia)
	}
	// C0=(160,40) FUERA del picker (el armado no lo debe
	// capturar: su captura precedería a la de pan).
	if 40 >= vsPicker.Rect[1] && 40 <= vsPicker.Rect[1]+vsPicker.Rect[3] {
		t.Fatalf("precondición: C0=(160,40) dentro del frame del picker %v: el armado lo capturaría el picker", vsPicker.Rect)
	}
	// (a) Began directo en C0 fuera del picker que arma el pan.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo fuera del picker", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	if m.pickerActivo {
		t.Fatal("precondición: pickerActivo=true tras el began armado fuera del picker, esperado false (su captura precedería a la de pan y el pan no habría armado)")
	}
	// (b)+(c): ocupado, moved@C1 encolado, cierre sin preservar.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "moved", 170, 222) // moved@C1 encolado sin entregar (dy=182>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el moved@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesMoved:withEvent:" || it.x != 170 || it.y != 222 || it.bypass {
		t.Fatalf("precondición moved=%+v, esperado moved (170,222) sin bypass dentro de la fila destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 222 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (170,222)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if len(vsPicker.PickerSeleccion) != len(selPrevia) || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("precondición: selección pre-sonda=%v, esperado previo %v intacto", vsPicker.PickerSeleccion, selPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, pickerDiag0 := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") {
			pickerDiag0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || pickerDiag0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d UIPickerView=%d, esperado 0/0/0 antes de la sonda", arranquesBase, controlUI0, pickerDiag0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: el bloque pan consume por C1 ANTES
	// de la cadena; el picker ni se alcanza. La extracción
	// touchesEnded+coords no halla candidato (pendiente moved).
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, pickerDiagSonda := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") {
			pickerDiagSonda++
		}
	}
	t.Logf("tras sonda moved-picker-pan-activo: refrescando=%v panActivo=%v offsetY=%v arranques=%d UIControl=%d pickerDiag=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=%v pickerActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, pickerDiagSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsPicker.PickerSeleccion, m.pickerActivo)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("la sonda no disparó el pullrefresh por el bloque pan (dy=182>60 con adjunto), esperado true exactamente una vez")
	}
	if arranquesSonda-arranquesBase != 1 {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado exactamente 1 atribuido a la sonda por C1", arranquesSonda, arranquesBase)
	}
	if m.panActivo {
		t.Fatal("pan sigue activo tras la sonda, esperado cerrado por el bloque pan al consumir como gesto (tambien para moved)")
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != 0 || m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado exactamente previo %v (en el tope, dy descendente clampea a 0)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if len(vsPicker.PickerSeleccion) != len(selPrevia) || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("la sonda cambió la selección del picker pese a la precedencia del bloque pan (sel=%v, previa=%v): la cadena ni se alcanza", vsPicker.PickerSeleccion, selPrevia)
	}
	if m.pickerActivo {
		t.Fatal("pickerActivo=true tras la sonda, esperado false (el picker nunca se capturó)")
	}
	if pickerDiagSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: UIPickerView=%d UIControl=%d, esperado 0/0 (sin despacho en ningún eslabón)", pickerDiagSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento (delegate del picker), esperado ninguno activo (la rama de consumo no inicia evento)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesMoved:withEvent:" || m.colaToques[0].x != 170 || m.colaToques[0].y != 222 {
		t.Fatalf("cola tras sonda=%+v, esperado el moved@C1 intacto (la extracción touchesEnded no halla candidato: el pendiente es moved)", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesMoved:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 222 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesMoved (170,222) recalculado al moved intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 (el bloque pan retorna sin incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 (sin iniciarEvento en la rama de consumo)", delta)
	}
	// Drenado por producción vía Ejecutar en terminada: el moved
	// retenido ya no tiene pan (cerrado por la sonda), así que se
	// entrega exactamente una vez por la cadena genérica con
	// handler (endpoint de enviarToqueSelector que inicia el
	// evento del IMP e incrementa ToquesEntregados sin sumar
	// EventosBucle en este tramo: dyld.go:5498-5501, medido en
	// B187/B208) SIN cambiar la selección nunca: condicionado a
	// la captura armada, sin pickerActivo el moved no alcanza el
	// despachador, y aun con captura armada la selección solo se
	// fija para touchesEnded en esta rama (despachador de picker
	// invocado solo bajo touchesEnded en enviarToqueSelector).
	// Sin rama fallback de arnés en el código: el evento genérico
	// se cierra SOLO por Ejecutar y los pasos quedan asertados
	// de forma incondicional a su valor medido (3).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos := 0
	for pasos < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos++
	}
	t.Logf("drenado moved-picker-pan-activo: via=Ejecutar-en-terminada pasos=%d activo=%v cola=%d sel=%v", pasos, m.EventoActivo, len(m.colaToques), vsPicker.PickerSeleccion)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos)
	}
	if pasos != 3 {
		t.Fatalf("pasos del drenado=%d, esperado exactamente 3 medidos (conteo asertado incondicional, sin fallback de arnés)", pasos)
	}
	if len(vsPicker.PickerSeleccion) != len(selPrevia) || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("el drenado del moved cambió la selección del picker (sel=%v, previa=%v), esperado intacto (los moved no seleccionan filas)", vsPicker.PickerSeleccion, selPrevia)
	}
	if m.pickerActivo {
		t.Fatal("pickerActivo=true tras el drenado, esperado false (el picker nunca se capturó)")
	}
	pickerDiagTotal, arranquesTotal, controlUITotal := 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIPickerView 0x") {
			pickerDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
	}
	if pickerDiagTotal != 0 {
		t.Fatalf("Diag UIPickerView TOTAL=%d, esperado exactamente 0 en todo el escenario (el picker nunca seleccionó)", pickerDiagTotal)
	}
	if arranquesTotal != 1 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 1 (solo la sonda por bloque pan)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 1 {
		t.Fatalf("tramo drenado: delta ToquesEntregados=%d, esperado exactamente 1 (endpoint genérico con handler incrementa al entregar el moved)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado: delta EventosBucle=%d, esperado exactamente 0 (el endpoint genérico de enviarToqueSelector inicia sin sumar EventosBucle, dyld.go:5498-5501, medido)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 1 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado exactamente 1 (solo el drenado genérico)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado 0 en este contador)", delta)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco no quedó iniciado tras la sonda, esperado true sostenido")
	}
	if m.panActivo {
		t.Fatal("pan volvió a activo tras el drenado, esperado cerrado por el consumo de la sonda (sin began intermedio en este escenario)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna", m.Mensajes)
	}
	t.Logf("idle-moved-picker-pan-activo: el bloque pan precede a la cadena, consume sin extraer el moved y dispara una vez; el drenado generico entrega una vez sin cambiar nunca la selección (via=Ejecutar-en-terminada, pasos=3)")
}

// TestIdleBeganPickerPanActivoB213 (guarda solo-began con began
// pendiente sobre un UIPickerView y pan armado desde fuera,
// coords != origen, tests-only salvo arreglo si la guarda o la
// vía medidas difieren): complemento con picker de B209 (began
// sobre segmentado con pan armado desde fuera: guarda anterior
// al bloque pan en la sonda; al drenar la captura began de
// segmentado tomó el gesto sin cambiar la selección y el pan
// conservó C0; ended de cierre cambió la selección una vez) y
// B205 (began sobre stepper). Secuencia real sin manipular
// latch/panActivo: (a) began@C0=(160,40) entregado directo
// FUERA del picker sobre el scroll que ARMA el pan (origen
// leído de panX0/panY0, panScroll leído, pickerActivo false
// leído tras armar —su captura began precedería a la de pan en
// esta rama, dyld.go:5248-5255, como en B201/B205/B209—;
// adjunto de refresh del escenario B115: con dy>umbral la sonda
// NO debe disparar el pull —arranques==0 con adjunto es
// observable y refuerza que la guarda frena antes del bloque
// pan—); (b) evento ocupado abierto y segundo
// touchesBegan@C1=(170,222) encolado SIN entregar por
// EnviarToque began con bucle ocupado, DENTRO de la fila destino
// del UIPickerView añadido al fixture verificado POR OBSERVABLE
// (geometría leída del modelo: picker (20,150,200,144) con 2
// componentes x 3 filas de altoFilaPicker=36; componente/fila
// destino re-derivados por la regla de esta rama
// (comp=(x-effX)/anchoComponentePicker==1,
// fila=(y-effY)/altoFilaPicker==2); selección PREVIA capturada
// sin manipularla: [0,0], estado inicial declarado del fixture)
// y con coords != origen (dy=182>60 desde C0, declarado); (c)
// cierre sin preservar ⇒ terminada con latch liberado B138 por
// camino real. MEDIDO esperado en sonda: la GUARDA SOLO-BEGAN
// retorna false antes del bloque pan (verificada por lectura en
// esta rama tras el guard B143 y antes del bloque pan:
// dyld.go:7516-7518): el pan SIGUE ARMADO con origen C0 intacto
// pese a dy>umbral con adjunto, y el picker NO se captura en la
// sonda (pickerActivo==false). MEDIDO al drenar (como en
// B201/B205/B209, por analogía verificada por lectura): la
// captura began de picker (dyld.go:5248-5255, anterior a la de
// pan dyld.go:5360) toma el gesto SIN cambiar la selección
// (pickerActivo=true leído, Diag gesto iniciado, selección
// intacta, Δ0/0) y el pan NO se rearme (conserva origen C0
// intacto leído: la captura retorna antes del bloque de pan).
// El ended de cierre declarado a las mismas coords C1 se
// entrega por producción con pickerActivo armado y SÍ cambia
// la selección exactamente una vez por esa vía
// (aplicarPickerDesdeXY según SU punto, dyld.go:5262-5266:
// [0,0]->[0,2], atribuida solo a ese tramo). Fixture declarado:
// picker añadido al fixture B115 por escritura directa del
// modelo con objeto libre 0x4a00 (distinto del 0x4300 del
// scroll del fixture B27, como en B211/B212; vista UIPickerView
// (20,150,200,144) con 2 componentes x 3 filas y selección
// inicial [0,0], delegate registrado) + stub ARM bx lr @0x7500
// para el delegate del picker (no ejercido en sonda ni en el
// drenado del began; ejercido solo en el cierre si Ejecutar
// alcanza su evento). Cierre del evento del delegate al
// cierre: bifurcación declarada desde esta cabecera —Ejecutar
// en terminada con presupuesto acotado (100 pasos) y, solo si
// no termina ahí (medido con log), SvcEventoFin de arnés
// rotulado como tal (en B209 este mismo tipo de cierre terminó
// por Ejecutar en 2 pasos)—; la prosa de este test es
// condicional a la vía medida (nunca se afirma «drenado por
// producción» ni «el stub lo termina» para un cierre que no
// ocurrió por esa vía). Contraste en una frase: B209 fijó esta
// guarda con SEGMENTADO (coords!=origen: frena antes del bloque
// pan; al drenar la captura de segmentado tomó el gesto sin
// cambiar la selección y el pan conservó C0); B212 fijó el
// moved sobre PICKER con pan (bloque pan consume sin extraer,
// nunca seleccionado); aquí el began sobre picker ni siquiera
// alcanza el bloque pan en la sonda, y al drenar la captura
// began de picker (anterior a la de pan) toma el gesto sin
// cambiar la selección todavía: la selección solo cambia una
// vez, en el ended de cierre declarado.
func TestIdleBeganPickerPanActivoB213(t *testing.T) {
	m, scroll, ref := crearPullB115(t, true, true, 0)
	m.Memoria.Escribir32(0x7500, 0xE12FFF1E) // pickerView:didSelectRow:inComponent:: bx lr (ARM, solo en el cierre si Ejecutar lo alcanza)
	// Picker añadido al fixture (escritura directa del modelo,
	// declarada): UIPickerView (20,150,200,144) 2x3.
	const pkObj = 0x4a00
	m.HLE.Instancias[pkObj] = "UIPickerView"
	m.HLE.Instancias[0x6004] = "DelegadoPicker"
	m.HLE.Metodos["DelegadoPicker"] = map[string]uint32{"pickerView:didSelectRow:inComponent:": 0x7500}
	m.HLE.Vistas[pkObj] = &VistaUI{Objeto: pkObj, Clase: "UIPickerView", Rect: [4]float32{20, 150, 200, 144}, Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, PickerComponentes: [][]string{{"Uno", "Dos", "Tres"}, {"A", "B", "C"}}, PickerSeleccion: []int{0, 0}, PickerDelegado: 0x6004}
	m.HLE.Vistas[0x8000].Subvistas = append(m.HLE.Vistas[0x8000].Subvistas, pkObj)
	// Geometría/selección leídas POR OBSERVABLE del modelo:
	vsPicker := m.HLE.Vistas[pkObj]
	if vsPicker == nil || vsPicker.Clase != "UIPickerView" || len(vsPicker.PickerComponentes) != 2 || len(vsPicker.PickerSeleccion) != 2 {
		t.Fatalf("precondición vista picker=%+v, esperada UIPickerView 2 componentes con selección", vsPicker)
	}
	if vsPicker.Rect != [4]float32{20, 150, 200, 144} {
		t.Fatalf("precondición frame picker=%v, esperado (20,150,200,144)", vsPicker.Rect)
	}
	if vsPicker.PickerDeshabilitado {
		t.Fatal("precondición: picker deshabilitado en el modelo, esperado habilitado")
	}
	selPrevia := append([]int(nil), vsPicker.PickerSeleccion...)
	// C1=(170,222) dentro del frame leído y en la fila destino
	// re-derivada por la regla de esta rama
	// (comp=(x-effX)/anchoComponentePicker,
	// fila=(y-effY)/altoFilaPicker).
	anchoComp := anchoComponentePicker(vsPicker.Rect[2], len(vsPicker.PickerComponentes))
	compDestino := int((170 - vsPicker.Rect[0]) / anchoComp)
	filaDestino := int((222 - vsPicker.Rect[1]) / float32(altoFilaPicker))
	if !(170 >= vsPicker.Rect[0] && 170 <= vsPicker.Rect[0]+vsPicker.Rect[2] && 222 >= vsPicker.Rect[1] && 222 <= vsPicker.Rect[1]+vsPicker.Rect[3]) {
		t.Fatalf("precondición: C1=(170,222) fuera del frame del picker leído %v", vsPicker.Rect)
	}
	if compDestino != 1 || filaDestino != 2 || filaDestino >= len(vsPicker.PickerComponentes[compDestino]) || vsPicker.PickerSeleccion[compDestino] == filaDestino {
		t.Fatalf("precondición: destino re-derivado=(comp=%d fila=%d anchoComp=%v), esperado (1,2) válido y != selección previa %v", compDestino, filaDestino, anchoComp, selPrevia)
	}
	// C0=(160,40) FUERA del picker (el armado no lo debe
	// capturar: su captura precedería a la de pan).
	if 40 >= vsPicker.Rect[1] && 40 <= vsPicker.Rect[1]+vsPicker.Rect[3] {
		t.Fatalf("precondición: C0=(160,40) dentro del frame del picker %v: el armado lo capturaría el picker", vsPicker.Rect)
	}
	// (a) Began directo en C0 fuera del picker que arma el pan.
	enviarPanB27(t, m, "began", 160, 40)
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del began directo fuera del picker", m.panActivo, m.panX0, m.panY0)
	}
	if m.panScroll != scroll {
		t.Fatalf("precondición: panScroll=0x%X, esperado scroll del fixture 0x%X", m.panScroll, scroll)
	}
	if m.pickerActivo {
		t.Fatal("precondición: pickerActivo=true tras el began armado fuera del picker, esperado false (su captura precedería a la de pan y el pan no habría armado)")
	}
	// (b)+(c): ocupado, segundo began@C1 encolado, cierre.
	if !m.iniciarEvento(0x7102, 0x9000, m.direccionCadena("touchesBegan:withEvent:"), 0, false) {
		t.Fatal("precondición: no se pudo abrir el evento ocupado")
	}
	enviarPanB27(t, m, "began", 170, 222) // segundo began@C1 encolado sin entregar (dy=182>60)
	cerrarEventoPanB27(m)
	t.Logf("tras montaje: terminada=%v latch=%v panActivo=%v origen=(%v,%v) cola=%+v offsetY=%v selPrevia=%v",
		m.terminada, m.ToquesUIKit, m.panActivo, m.panX0, m.panY0, m.colaToques, m.HLE.Vistas[scroll].ContentOffsetY, selPrevia)
	// Pre-sonda completo:
	if !m.terminada || m.ToquesUIKit {
		t.Fatalf("precondición: terminada=%v latch=%v, esperado true/false (liberado B138 por camino real)", m.terminada, m.ToquesUIKit)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("precondición: panActivo=%v origen=(%v,%v), esperado true (160,40) del primer began", m.panActivo, m.panX0, m.panY0)
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("precondición: cola=%+v, esperado solo el began@C1", m.colaToques)
	}
	if it := m.colaToques[0]; it.sel != "touchesBegan:withEvent:" || it.x != 170 || it.y != 222 || it.bypass {
		t.Fatalf("precondición began=%+v, esperado began (170,222) sin bypass dentro de la fila destino, != origen (160,40)", it)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 222 {
		t.Fatalf("precondición espejo: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,222)",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if len(vsPicker.PickerSeleccion) != len(selPrevia) || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("precondición: selección pre-sonda=%v, esperado previo %v intacto", vsPicker.PickerSeleccion, selPrevia)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("precondición: ya refrescaba antes de la sonda (el pan recién armado no disparó)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("precondición: mensajes=%q, esperado ninguno", m.Mensajes)
	}
	eventos0 := m.HLE.EventosBucle
	entregados0 := m.ToquesEntregados
	arranquesBase, controlUI0, pickerDiag0, gesto0 := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesBase++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUI0++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") && strings.Contains(e.Mensaje, "didSelectRow") {
			pickerDiag0++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gesto0++
		}
	}
	if arranquesBase != 0 || controlUI0 != 0 || pickerDiag0 != 0 || gesto0 != 0 {
		t.Fatalf("precondición bases: arranques=%d UIControl=%d didSelect=%d gesto=%d, esperado 0/0/0/0 antes de la sonda", arranquesBase, controlUI0, pickerDiag0, gesto0)
	}
	offsetPrevio := m.HLE.Vistas[scroll].ContentOffsetY
	// Sonda idle directa: la guarda solo-began retorna antes
	// del bloque pan pese a dy>umbral con adjunto.
	m.DespacharEventoUI()
	arranquesSonda, controlUISonda, pickerDiagSonda, gestoSonda := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesSonda++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUISonda++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") && strings.Contains(e.Mensaje, "didSelectRow") {
			pickerDiagSonda++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoSonda++
		}
	}
	t.Logf("tras sonda began-picker: refrescando=%v panActivo=%v origen=(%v,%v) offsetY=%v arranques=%d UIControl=%d pickerDiag=%d gesto=%d activo=%v cola=%d entregadosDelta=%d eventosDelta=%d sel=%v pickerActivo=%v",
		m.HLE.Vistas[ref].Refrescando, m.panActivo, m.panX0, m.panY0, m.HLE.Vistas[scroll].ContentOffsetY, arranquesSonda, controlUISonda, pickerDiagSonda, gestoSonda, m.EventoActivo, len(m.colaToques), m.ToquesEntregados-entregados0, m.HLE.EventosBucle-eventos0, vsPicker.PickerSeleccion, m.pickerActivo)
	if refrescandoB74(t, m, ref) {
		t.Fatal("la sonda disparó el pullrefresh pese a la guarda solo-began (dy=182>60 con adjunto), esperado false sostenido")
	}
	if arranquesSonda != arranquesBase {
		t.Fatalf("Diag de arranques tras sonda=%d (base %d), esperado sin delta sobre la base", arranquesSonda, arranquesBase)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("la sonda consumió/movió el pan pese a la guarda solo-began: panActivo=%v origen=(%v,%v), esperado sigue armado intacto con C0", m.panActivo, m.panX0, m.panY0)
	}
	if m.HLE.Vistas[scroll].ContentOffsetY != offsetPrevio {
		t.Fatalf("offsetY tras sonda=%v, esperado previo %v intacto (sin aplicar pan)", m.HLE.Vistas[scroll].ContentOffsetY, offsetPrevio)
	}
	if len(vsPicker.PickerSeleccion) != len(selPrevia) || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("la sonda cambió la selección pese a la guarda solo-began (sel=%v, previa=%v): ni siquiera alcanza el bloque pan ni la cadena", vsPicker.PickerSeleccion, selPrevia)
	}
	if m.pickerActivo {
		t.Fatal("pickerActivo=true tras la sonda, esperado false (el picker no se capturó en la sonda)")
	}
	if pickerDiagSonda != 0 || gestoSonda != 0 || controlUISonda != 0 {
		t.Fatalf("Diag tras sonda: didSelect=%d gesto=%d UIControl=%d, esperado 0/0/0 (sin despacho en ningún eslabón)", pickerDiagSonda, gestoSonda, controlUISonda)
	}
	if m.EventoActivo {
		t.Fatal("la sonda inició un evento, esperado ninguno activo (la guarda retorna antes de todo bloque)")
	}
	if len(m.colaToques) != 1 || m.colaToques[0].sel != "touchesBegan:withEvent:" || m.colaToques[0].x != 170 || m.colaToques[0].y != 222 {
		t.Fatalf("cola tras sonda=%+v, esperado el began@C1 intacto por sel/coords reasertadas", m.colaToques)
	}
	if !m.tocoPendiente || m.colaToqueSel != "touchesBegan:withEvent:" || m.colaToqueX != 170 || m.colaToqueY != 222 {
		t.Fatalf("espejo tras sonda: tocoPendiente=%v sel=%q coords=(%v,%v), esperado touchesBegan (170,222) intacto",
			m.tocoPendiente, m.colaToqueSel, m.colaToqueX, m.colaToqueY)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("tramo sonda: delta ToquesEntregados=%d, esperado 0 asertado", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tramo sonda: delta EventosBucle=%d, esperado 0 asertado", delta)
	}
	// Drenado del began@C1 por producción vía Ejecutar en
	// terminada: la captura began de picker
	// (dyld.go:5248-5255, anterior a la de pan dyld.go:5360)
	// toma el gesto SIN cambiar la selección
	// (pickerActivo=true leído, Diag gesto iniciado, selección
	// intacta, Δ0/0) y el pan NO se rearme (conserva origen C0
	// intacto leído: la captura retorna antes del bloque de
	// pan, como en B201/B205/B209).
	eventos1 := m.HLE.EventosBucle
	entregados1 := m.ToquesEntregados
	pasos1 := 0
	for pasos1 < 200000 && (len(m.colaToques) > 0 || m.EventoActivo) {
		_ = m.Ejecutar(1)
		pasos1++
	}
	t.Logf("drenado began-picker: pasos=%d activo=%v cola=%d panActivo=%v origen=(%v,%v) sel=%v pickerActivo=%v", pasos1, m.EventoActivo, len(m.colaToques), m.panActivo, m.panX0, m.panY0, vsPicker.PickerSeleccion, m.pickerActivo)
	if len(m.colaToques) != 0 || m.EventoActivo {
		t.Fatalf("drenado del began incompleto: quedan %d, activo=%v (pasos=%d)", len(m.colaToques), m.EventoActivo, pasos1)
	}
	if !m.pickerActivo {
		t.Fatal("tras drenar el began: pickerActivo=false, esperado true (la captura began de picker precedió a la de pan, dyld.go:5248-5255)")
	}
	if len(vsPicker.PickerSeleccion) != len(selPrevia) || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[1] != selPrevia[1] {
		t.Fatalf("el drenado del began cambió la selección (sel=%v, previa=%v), esperado intacto (la selección se fija al terminar, no en el began)", vsPicker.PickerSeleccion, selPrevia)
	}
	if !m.panActivo || m.panX0 != 160 || m.panY0 != 40 {
		t.Fatalf("tras drenar el began: panActivo=%v origen=(%v,%v), esperado sigue armado SIN rearmar con origen C0 intacto (la captura de picker retorna antes del bloque de pan)", m.panActivo, m.panX0, m.panY0)
	}
	if delta := m.ToquesEntregados - entregados1; delta != 0 {
		t.Fatalf("tramo drenado began: delta ToquesEntregados=%d, esperado 0 (captura began retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("tramo drenado began: delta EventosBucle=%d, esperado 0", delta)
	}
	gestoBegan := 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIPickerView 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoBegan++
		}
	}
	if gestoBegan != 1 {
		t.Fatalf("Diag UIPickerView gesto iniciado tras drenar el began=%d, esperado exactamente 1 atribuido al drenado (captura began de picker, dyld.go:5253)", gestoBegan)
	}
	// CONTROL de cierre declarado: ended posterior por
	// producción a las mismas coords C1. Con pickerActivo
	// armado, la vía de pickerActivo aplica la selección una
	// vez según SU punto (dyld.go:5262-5266: [0,0]->[0,2]),
	// atribuida solo a este tramo. Cierre del evento del
	// delegate (bifurcación declarada desde la cabecera, como
	// en B209): Ejecutar con presupuesto acotado (100 pasos) y,
	// solo si no termina ahí (medido con log), SvcEventoFin de
	// arnés rotulado como tal (en B209 este mismo tipo de cierre
	// terminó por Ejecutar en 2 pasos).
	eventos2 := m.HLE.EventosBucle
	entregados2 := m.ToquesEntregados
	enviarPanB27(t, m, "ended", 170, 222)
	viaCierre := "Ejecutar-en-terminada"
	pasos2 := 0
	for pasos2 < 100 && m.EventoActivo {
		_ = m.Ejecutar(1)
		pasos2++
	}
	if m.EventoActivo {
		if pasos2 != 100 {
			t.Fatalf("vía de cierre inesperada: activo tras %d pasos Ejecutar (presupuesto 100), esperado no-cierre fijado o cierre dentro del presupuesto", pasos2)
		}
		t.Logf("Ejecutar no terminó el delegate del picker en 100 pasos (medido); se cierra por SvcEventoFin de arnés")
		viaCierre = "SvcEventoFin-de-arnes"
		cerrarEventoPanB27(m)
	}
	t.Logf("cierre ended-began-picker: via=%s pasos=%d activo=%v panActivo=%v sel=%v pickerActivo=%v", viaCierre, pasos2, m.EventoActivo, m.panActivo, vsPicker.PickerSeleccion, m.pickerActivo)
	if m.EventoActivo {
		t.Fatalf("el evento del delegate del picker no terminó (pasos=%d, via=%s)", pasos2, viaCierre)
	}
	if viaCierre == "Ejecutar-en-terminada" && pasos2 != 2 {
		t.Fatalf("pasos del cierre=%d, esperado exactamente 2 medidos en la vía Ejecutar (conteo asertado, no solo logueado)", pasos2)
	}
	if viaCierre == "SvcEventoFin-de-arnes" && pasos2 != 100 {
		t.Fatalf("pasos Ejecutar=%d antes del arnés, esperado exactamente 100 del presupuesto agotado (vía fijada por bifurcación+log)", pasos2)
	}
	if m.pickerActivo {
		t.Fatal("pickerActivo sigue true tras el ended de cierre, esperado false (la vía de pickerActivo lo libera, dyld.go:5264)")
	}
	if len(vsPicker.PickerSeleccion) != 2 || vsPicker.PickerSeleccion[0] != selPrevia[0] || vsPicker.PickerSeleccion[compDestino] != filaDestino {
		t.Fatalf("selección tras cierre=%v, esperado exactamente [0,%d] cambiado una vez solo por el cierre (comp destino, fila destino)", vsPicker.PickerSeleccion, filaDestino)
	}
	pickerDiagTotal, arranquesTotal, controlUITotal, gestoTotal := 0, 0, 0, 0
	for _, e := range m.Diag.Eventos() {
		if strings.Contains(e.Mensaje, "UIPickerView 0x") && strings.Contains(e.Mensaje, "didSelectRow") {
			pickerDiagTotal++
		}
		if strings.Contains(e.Mensaje, "pull-to-refresh disparado") {
			arranquesTotal++
		}
		if strings.Contains(e.Mensaje, "UIControl ") {
			controlUITotal++
		}
		if strings.Contains(e.Mensaje, "UIPickerView 0x") && strings.Contains(e.Mensaje, "gesto iniciado") {
			gestoTotal++
		}
	}
	if pickerDiagTotal != 1 {
		t.Fatalf("Diag UIPickerView didSelectRow TOTAL=%d, esperado exactamente 1 atribuido solo al ended de cierre (ni sonda ni drenado del began cambiaron la selección)", pickerDiagTotal)
	}
	if gestoTotal != 1 {
		t.Fatalf("Diag UIPickerView gesto TOTAL=%d, esperado exactamente 1 atribuido solo al drenado del began (captura de picker)", gestoTotal)
	}
	if arranquesTotal != 0 {
		t.Fatalf("Diag de arranques TOTAL=%d, esperado exactamente 0 en todo el escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó el pull)", arranquesTotal)
	}
	if controlUITotal != 0 {
		t.Fatalf("Diag UIControl TOTAL=%d, esperado exactamente 0 en todo el escenario", controlUITotal)
	}
	if delta := m.HLE.EventosBucle - eventos2; delta != 1 {
		t.Fatalf("tramo cierre: delta EventosBucle=%d, esperado exactamente 1 (el delegate incrementa al iniciar su evento)", delta)
	}
	if delta := m.ToquesEntregados - entregados2; delta != 0 {
		t.Fatalf("tramo cierre: delta ToquesEntregados=%d, esperado 0 (la vía de pickerActivo retorna antes de incrementar)", delta)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 1 {
		t.Fatalf("delta EventosBucle TOTAL=%d, esperado exactamente 1 (solo el cierre)", delta)
	}
	if delta := m.ToquesEntregados - entregados0; delta != 0 {
		t.Fatalf("delta ToquesEntregados TOTAL=%d, esperado 0 en todo el escenario", delta)
	}
	if refrescandoB74(t, m, ref) {
		t.Fatal("el refresco quedó iniciado, esperado false sostenido (ningún tramo disparó el pull)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas=%q, esperado ninguna (el delegate stub no marca; el único cambio de selección es el del picker al cierre)", m.Mensajes)
	}
	t.Logf("idle-began-picker: la guarda solo-began frena la sonda antes del bloque pan; el drenado captura el picker sin cambiar la selección (captura de picker anterior a la de pan) y el ended de cierre cambia la selección una sola vez (via=%s)", viaCierre)
}
