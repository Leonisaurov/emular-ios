package maquina

import (
	"math"
	"testing"
)

// Centinelas sret (B125): valores crudos distintos de 0 con
// los que se envenena el destino ANTES de llamar al getter. Si
// el case `contentOffset` desapareciera o dejara de escribir
// el sret, alguna celda conservaría su centinela y el test
// fallaría en vez de leer ceros en silencio (memoria a cero).
const (
	centinelaXB125 = 0xDEADBEEF
	centinelaYB125 = 0xCAFEBABE
)

// offsetPorGetterB124 lee el contentOffset del scroll por el
// getter REAL `contentOffset` (dyld.go:1869, retorno sret:
// r0=destino, r1=self, r2=_cmd) vía _objc_msgSend_stret y
// devuelve (x, y) leídos de la memoria destino. B125: antes
// de la llamada envenena AMBAS celdas destino con centinelas
// (escritura directa en la memoria de la máquina desde el
// fixture, misma dirección que pasa como r0) y exige tras la
// llamada que ninguna conserve el suyo.
func offsetPorGetterB124(t *testing.T, m *Maquina, scroll uint32) (float32, float32) {
	t.Helper()
	const destino = 0x9500
	m.Memoria.Escribir32(destino, centinelaXB125)
	m.Memoria.Escribir32(destino+4, centinelaYB125)
	m.Registros.R[0] = destino
	m.Registros.R[1] = scroll
	m.Registros.R[2] = m.direccionCadena("contentOffset")
	if err := m.Llamar("_objc_msgSend_stret"); err != nil {
		t.Fatalf("contentOffset (sret): %v", err)
	}
	celdaX := m.Memoria.Leer32(destino)
	celdaY := m.Memoria.Leer32(destino + 4)
	if celdaX == centinelaXB125 || celdaY == centinelaYB125 {
		t.Fatalf("centinela sret conservado (X=0x%X Y=0x%X): el getter contentOffset no escribió el destino", celdaX, celdaY)
	}
	return math.Float32frombits(celdaX), math.Float32frombits(celdaY)
}

// TestPullSoloXOffsetYB124 (laguna menor del crítico B118):
// en el escenario solo-X (ContentAncho>Rect[2],
// ContentAlto<=Rect[3], refresh adjunto habilitado), tras el
// pan vertical dy=100 que dispara, el offset Y queda == 0
// leído DIRECTAMENTE por el getter contentOffset (sret) y
// cruzado con el campo VistaUI.ContentOffsetY que aserta el
// arnés de scroll de B27: «offset Y inerte» fijado directo, no
// inferido del disparo. Tests-only: sin cambios de producción.
func TestPullSoloXOffsetYB124(t *testing.T) {
	m, esc := crearScrollPanB27(t, 400, 200, true, 0, 0)
	scroll := esc.scroll
	vista := m.HLE.Vistas[scroll]
	if !(vista.ContentAncho > vista.Rect[2] && vista.ContentAlto <= vista.Rect[3]) {
		t.Fatalf("precondición solo-X rota: content=%v×%v rect=%v×%v", vista.ContentAncho, vista.ContentAlto, vista.Rect[2], vista.Rect[3])
	}
	m.HLE.Clases[0x6000] = "UIRefreshControl"
	ref := adjuntarRefreshB118(t, m, scroll, 20)

	gestoPullB115(t, m, 100)
	if !refrescandoB74(t, m, ref) {
		t.Fatal("solo-X dy=100 no disparó (resultado medido en B118: dispara; este test lo re-fija)")
	}
	// Offset Y directo por getter sret + cruce con el campo B27.
	offX, offY := offsetPorGetterB124(t, m, scroll)
	if offY != 0 {
		t.Fatalf("contentOffset.Y por getter=%v tras pan vertical en solo-X, esperado 0 exacto (inerte)", offY)
	}
	if offX != 0 {
		t.Fatalf("contentOffset.X por getter=%v tras pan vertical, esperado 0 (dx=0 en el gesto)", offX)
	}
	if got := m.HLE.Vistas[scroll].ContentOffsetY; got != 0 {
		t.Fatalf("campo ContentOffsetY=%v, esperado 0 (cruce con lectura B27)", got)
	}
	t.Logf("pull-soloX-offsetY: getter contentOffset.Y=0 exacto y campo cruzado 0 tras disparo")
}

// TestPullIdleDeltasB124 (laguna menor del crítico B117):
// delta EventosBucle == 0 medido en TODOS los subcasos idle —
// dy=40 y dy=60 exacto (sin inicio) y el subcaso deshabilitado
// (B113) — no solo en dy=100 como fijaba B117. Si algún subcaso
// midiera delta ≠0, este test fallaría y el hecho medido se
// declararía en B.md (tests-only, sin arreglar producción).
func TestPullIdleDeltasB124(t *testing.T) {
	// dy=40 y dy=60 exacto por cola: sin inicio y delta 0.
	m0, _, ref0 := crearPullB115(t, true, true, 0)
	for _, dy := range []float32{40, 60} {
		eventosAntes := m0.HLE.EventosBucle
		encolarGestoPullB117(t, m0, dy)
		drenarColaPullB117(t, m0)
		if refrescandoB74(t, m0, ref0) {
			t.Fatalf("idle dy=%v inició, esperado false", dy)
		}
		if delta := m0.HLE.EventosBucle - eventosAntes; delta != 0 {
			t.Fatalf("idle dy=%v: delta EventosBucle=%d, esperado 0 medido", dy, delta)
		}
	}

	// Deshabilitado dy=100 por cola: sin inicio y delta 0;
	// rehabilitar + repetir por cola: dispara una vez y delta 0.
	m1, _, ref1 := crearPullB115(t, true, true, 0)
	enviarMensajeHLE(t, m1, ref1, "setEnabled:", 0, 0, 0)
	eventosAntes := m1.HLE.EventosBucle
	encolarGestoPullB117(t, m1, 100)
	drenarColaPullB117(t, m1)
	if refrescandoB74(t, m1, ref1) {
		t.Fatal("idle dy=100 deshabilitado inició, esperado false (guarda B113)")
	}
	if delta := m1.HLE.EventosBucle - eventosAntes; delta != 0 {
		t.Fatalf("idle deshabilitado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	enviarMensajeHLE(t, m1, ref1, "setEnabled:", 1, 0, 0)
	eventosAntes = m1.HLE.EventosBucle
	encolarGestoPullB117(t, m1, 100)
	drenarColaPullB117(t, m1)
	if !refrescandoB74(t, m1, ref1) {
		t.Fatal("idle rehabilitado dy=100 no disparó, esperado true una vez")
	}
	if delta := m1.HLE.EventosBucle - eventosAntes; delta != 0 {
		t.Fatalf("idle rehabilitado: delta EventosBucle=%d, esperado 0 medido", delta)
	}
	t.Logf("pull-idle-deltas: 0 medido en dy40, dy60 exacto, deshabilitado y rehabilitado")
}
