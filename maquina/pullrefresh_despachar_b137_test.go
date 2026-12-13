package maquina

import (
	"testing"
)

// TestPullDespacharToquesBloqueB137 (caracterización del bloque
// idle de despacharToquesUIKit, límite asentado desde B117):
// enumeración en esta rama (grep de código no-test):
//   - ToquesUIKit=false SOLO en reiniciarEstado
//     (maquina.go:661), en el drenado FIFO de Paso
//     (maquina.go:1154, justo antes de entregar el ítem) y en
//     el drenado legado en terminada (maquina.go:1256, mismo
//     patrón). Matiz B137-condición: toda entrega CON UI
//     ACTIVA repone el latch a true (captura del pan
//     dyld.go:5369 y demás sitios); los dos returns sin latch
//     de enviarToqueSelector (dyld.go:4726 re-encolo sin
//     ventana, :4736 encolado con evento activo) exigen UI
//     inactiva con pan vivo — inalcanzable en producción (la
//     captura exige UIActiva y nadie la pone a false salvo
//     tests/reinicio, que mata el pan).
//   - panActivo=true SOLO en dyld.go:5364 (captura del began),
//     seguido inmediatamente del latch a true (:5369).
//   - Callers de DespacharEventoUI: temporizador de Paso
//     (maquina.go:1015, máquina corriendo), AtenderFlujoEventos
//     (maquina.go:1265, rama terminada), svcRunLoop
//     (maquina.go:1649 es la LLAMADA; la guarda del case está
//     en :1647) y el host cmd/engine/main.go:257.
//
// Conclusión medida abajo: no existe ventana latch=false con
// panActivo=true fuera del instante interno del drenado (la
// propia entrega con UI activa repone el latch; los returns
// sin latch exigen UI inactiva con pan vivo, inalcanzable en
// producción) — el bloque pan de
// despacharToquesUIKit (dyld.go:7489-7495) es inalcanzable por
// camino real sin falsear el latch a mano. La sonda directa
// DespacharEventoUI() (la que usó el crítico como sonda en
// B126) sobre el estado natural (pan vivo + ended encolado +
// terminada) sale por el guard del latch sin tocar el bloque
// pan: sin disparo, pan sigue activo, ended sigue en cola.
// El MISMO gesto sí dispara después por el drenado legado en
// terminada de B127 (Ejecutar), que es la vía abierta
// declarada — contraste fijado en este test. Sin cambios de
// producción: la siguiente vía (liberar el latch condicionado
// a toque encolado al terminar evento + sacar el ended de la
// cola al consumirlo en idle) queda declarada en B.md sin
// aplicarla aquí.
func TestPullDespacharToquesBloqueB137(t *testing.T) {
	medir := func(deshab bool) {
		m, _, ref := crearPullB115(t, true, true, 0)
		if deshab {
			enviarMensajeHLE(t, m, ref, "setEnabled:", 0, 0, 0)
		}
		gestoEndedEnColaTerminadaB126(t, m, 100)
		// Estado natural hacia el bloque idle, asertado:
		// terminada, pan vivo, latch puesto, ended encolado.
		if !m.terminada || !m.panActivo || !m.ToquesUIKit {
			t.Fatalf("precondición: terminada=%v panActivo=%v latch=%v, esperado true/true/true",
				m.terminada, m.panActivo, m.ToquesUIKit)
		}
		if len(m.colaToques) != 1 || !m.tocoPendiente || m.colaToques[0].bypass {
			t.Fatalf("precondición: cola=%+v tocoPendiente=%v, esperado solo el legado ended", m.colaToques, m.tocoPendiente)
		}
		if refrescandoB74(t, m, ref) {
			t.Fatal("precondición: ya refrescaba antes de la sonda idle")
		}
		eventos0 := m.HLE.EventosBucle
		// Sonda idle directa (como la del crítico en B126):
		// sale por el guard del latch sin consumir el pan.
		m.DespacharEventoUI()
		if !m.ToquesUIKit {
			t.Fatal("latch ToquesUIKit=false tras la sonda idle, esperado true (sigue puesto tras salir por el guard)")
		}
		if refrescandoB74(t, m, ref) {
			t.Fatal("la sonda idle disparó el pull por el bloque despacharToquesUIKit (alcanzable contra lo enumerado)")
		}
		if !m.panActivo {
			t.Fatal("la sonda idle cerró el pan en curso (el guard B27 debe impedirlo)")
		}
		if len(m.colaToques) != 1 {
			t.Fatal("la sonda idle consumió el ended encolado (cola vacía), esperado sigue encolado")
		}
		if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
			t.Fatalf("sonda idle: delta EventosBucle=%d, esperado 0", delta)
		}
		// Contraste B127: el drenado legado en terminada sí
		// entrega el mismo ended y dispara (habilitado) o no
		// inicia (deshabilitado, guarda B113 en esa vía).
		drenarTerminadaB127(t, m)
		if deshab {
			if refrescandoB74(t, m, ref) {
				t.Fatal("drenado legado deshabilitado inició, esperado false (guarda B113)")
			}
		} else if !refrescandoB74(t, m, ref) {
			t.Fatal("drenado legado habilitado no disparó tras la sonda idle, esperado true (vía B127)")
		}
		if len(m.colaToques) != 0 {
			t.Fatalf("tras drenado legado: cola=%d, esperado 0", len(m.colaToques))
		}
	}
	medir(false)
	medir(true)
	t.Logf("pull-despachar-bloque: idle inalcanzable medido (guard latch); el legado dispara por drenado en terminada")
}
