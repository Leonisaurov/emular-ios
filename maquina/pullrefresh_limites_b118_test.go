package maquina

import (
	"math"
	"testing"
)

// adjuntarRefreshB118 crea un UIRefreshControl por despacho
// real (alloc+initWithFrame:+addSubview:) hijo del scroll y
// lo devuelve. La clase 0x6000 ya quedó registrada como
// UIRefreshControl por crearPullB115/crearScrollPanB27+attach.
func adjuntarRefreshB118(t *testing.T, m *Maquina, scroll uint32, y float32) uint32 {
	t.Helper()
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	ref := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
	enviarMensajeHLE(t, m, ref, "initWithFrame:", math.Float32bits(20), math.Float32bits(y), scratch)
	enviarMensajeHLE(t, m, scroll, "addSubview:", ref, 0, 0)
	if got := m.HLE.Vistas[ref].Padre; got != scroll {
		t.Fatalf("adjunto: refresh Padre=0x%X, esperado el scroll 0x%X", got, scroll)
	}
	return ref
}

// TestPullDosAdjuntosB118 (caracterización del límite asentado
// en B115, tests-only): refrescoAdjunto elige por dirección de
// objeto descendente (dyld.go:4637 sort objetos[a]>objetos[b]),
// es decir gana el MAYOR ID (el segundo alloc, SiguienteObj
// creciente). (a) Ganador habilitado: el gesto sobre umbral
// dispara ESE (isRefreshing true por getter) y el perdedor
// queda intacto (false). (b) Ganador deshabilitado
// (setEnabled:0 por svc #7) con el perdedor habilitado: el
// gesto sobre umbral NO inicia ninguno (ambos false por
// getter): el hook solo mira al ganador, sin caer al siguiente.
func TestPullDosAdjuntosB118(t *testing.T) {
	// (a) Ganador habilitado dispara solo él.
	m, scroll, refPerdedor := crearPullB115(t, true, true, 0)
	refGanador := adjuntarRefreshB118(t, m, scroll, 60)
	if refGanador <= refPerdedor {
		t.Fatalf("precondición: segundo alloc 0x%X no es mayor que el primero 0x%X (criterio por ID roto)", refGanador, refPerdedor)
	}
	if got := m.refrescoAdjunto(scroll); got != refGanador {
		t.Fatalf("refrescoAdjunto=0x%X, esperado el mayor ID 0x%X", got, refGanador)
	}
	gestoPullB115(t, m, 100)
	if !refrescandoB74(t, m, refGanador) {
		t.Fatal("(a) ganador habilitado no disparó con gesto sobre umbral, esperado true")
	}
	if refrescandoB74(t, m, refPerdedor) {
		t.Fatal("(a) perdedor disparó junto al ganador, esperado false intacto")
	}

	// (b) Ganador deshabilitado: ninguno inicia (sin fallback).
	m2, scroll2, refPerdedor2 := crearPullB115(t, true, true, 0)
	refGanador2 := adjuntarRefreshB118(t, m2, scroll2, 60)
	if got := m2.refrescoAdjunto(scroll2); got != refGanador2 {
		t.Fatalf("(b) refrescoAdjunto=0x%X, esperado el mayor ID 0x%X", got, refGanador2)
	}
	enviarMensajeHLE(t, m2, refGanador2, "setEnabled:", 0, 0, 0)
	gestoPullB115(t, m2, 100)
	if refrescandoB74(t, m2, refGanador2) {
		t.Fatal("(b) ganador deshabilitado inició, esperado false (guarda B113)")
	}
	if refrescandoB74(t, m2, refPerdedor2) {
		t.Fatal("(b) perdedor habilitado inició por fallback al ganador deshabilitado, esperado false (sin fallback, hecho medido)")
	}
	if m2.panRefrescoHecho {
		t.Fatal("(b) latch puesto sin disparo, esperado limpio")
	}
	t.Logf("pull-2adjuntos: gana mayor ID desc; ganador off => ninguno inicia (sin fallback)")
}

// TestPullSoloXB118 (caracterización del límite asentado en
// B115, tests-only): scroll desplazable SOLO en X en este
// modelo = ContentAncho > Rect[2] con ContentAlto <= Rect[3]
// (el candidato de pan exige desplazable en algún eje,
// dyld.go scrollPanCandidato). Con refresh adjunto habilitado,
// pan vertical dy>60 desde el tope: se fija por getter el
// resultado REAL que mida hoy el modelo (dispara o no dispara,
// según el hook de aplicarPan —que no exige eje Y—), sin
// «arreglarlo» en esta tarea.
func TestPullSoloXB118(t *testing.T) {
	m, esc := crearScrollPanB27(t, 400, 200, true, 0, 0)
	scroll := esc.scroll
	vista := m.HLE.Vistas[scroll]
	if !(vista.ContentAncho > vista.Rect[2] && vista.ContentAlto <= vista.Rect[3]) {
		t.Fatalf("precondición solo-X rota: content=%v×%v rect=%v×%v", vista.ContentAncho, vista.ContentAlto, vista.Rect[2], vista.Rect[3])
	}
	m.HLE.Clases[0x6000] = "UIRefreshControl"
	ref := adjuntarRefreshB118(t, m, scroll, 20)

	gestoPullB115(t, m, 100)
	disparó := refrescandoB74(t, m, ref)
	if !disparó {
		t.Fatal("solo-X dy=100 no disparó (hecho medido contrario al declarado en B118: hook sin exigencia de eje Y)")
	}
	if !m.panRefrescoHecho {
		t.Fatal("solo-X disparó sin dejar el latch puesto")
	}
	t.Logf("pull-soloX: resultado medido = dispara (hook sin exigencia de eje Y; candidato solo exige algun eje desplazable)")
}
