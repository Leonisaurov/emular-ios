package maquina

import (
	"testing"
)

// reordenarPerdedorUltimoB123 pone al refresh perdedor (menor
// ID / primer alloc) ÚLTIMO en Subvistas del scroll y al
// ganador (mayor ID) primero entre los refresh, manipulando
// DIRECTAMENTE el slice Subvistas de la VistaUI del scroll en
// el fixture DESPUÉS de montar ambos por despacho real
// (alloc+initWithFrame:+addSubview:, arnés B115/B118). Es
// manipulación de fixture tests-only del mismo paquete: no
// toca producción (ningún handler cambia) y declara el orden
// inverso al de B118 a propósito, para discriminar el criterio
// de refrescoAdjunto (mayor ID por dirección descendente,
// dyld.go:4771-4781) frente a «último en Subvistas».
func reordenarPerdedorUltimoB123(t *testing.T, m *Maquina, scroll, perdedor, ganador uint32) {
	t.Helper()
	vistaScroll := m.HLE.Vistas[scroll]
	var resto []uint32
	for _, obj := range vistaScroll.Subvistas {
		if obj != perdedor {
			resto = append(resto, obj)
		}
	}
	vistaScroll.Subvistas = append(resto, perdedor)
	// Aserciones de lectura del fixture: orden inverso a B118
	// (el perdedor es el último hijo) y el helper sigue
	// devolviendo al mayor ID pese a ello.
	subs := vistaScroll.Subvistas
	if subs[len(subs)-1] != perdedor {
		t.Fatalf("reorden: Subvistas=%v, esperado el perdedor 0x%X último", subs, perdedor)
	}
	// El ganador debe quedar antes que el perdedor en la lista.
	posGanador, posPerdedor := -1, -1
	for i, obj := range subs {
		if obj == ganador {
			posGanador = i
		}
		if obj == perdedor {
			posPerdedor = i
		}
	}
	if posGanador < 0 || posPerdedor < 0 || posGanador > posPerdedor {
		t.Fatalf("reorden: Subvistas=%v no deja al ganador (0x%X) antes que al perdedor (0x%X)", subs, ganador, perdedor)
	}
	if got := m.refrescoAdjunto(scroll); got != ganador {
		t.Fatalf("refrescoAdjunto con Subvistas invertidas=0x%X, esperado el mayor ID 0x%X", got, ganador)
	}
}

// TestPullDosAdjuntosDiscriminacionB123: discriminación
// experimental del criterio de selección con 2 adjuntos
// (incierto menor de B118: allí mayor-ID y último-en-Subvistas
// coincidían; aquí se separan reordenando Subvistas). Con el
// perdedor (menor ID) ÚLTIMO en Subvistas y ambos habilitados,
// el gesto sobre umbral dispara el MAYOR ID (isRefreshing true
// por getter svc #7) y el perdedor queda intacto (false) — el
// criterio es la dirección descendente, no la posición en
// Subvistas. Con el mayor ID deshabilitado y el menor
// habilitado, sin inicio en ninguno pese al orden invertido
// (como en B118b). Tests-only: sin cambios de producción.
func TestPullDosAdjuntosDiscriminacionB123(t *testing.T) {
	// (a) Ambos habilitados, Subvistas invertidas: dispara el mayor ID.
	m, scroll, refPerdedor := crearPullB115(t, true, true, 0)
	refGanador := adjuntarRefreshB118(t, m, scroll, 60)
	if refGanador <= refPerdedor {
		t.Fatalf("precondición: segundo alloc 0x%X no es mayor que el primero 0x%X", refGanador, refPerdedor)
	}
	reordenarPerdedorUltimoB123(t, m, scroll, refPerdedor, refGanador)
	gestoPullB115(t, m, 100)
	if !refrescandoB74(t, m, refGanador) {
		t.Fatal("(a) mayor ID habilitado no disparó pese a quedar primero en Subvistas, esperado true (criterio por ID, no por posición)")
	}
	if refrescandoB74(t, m, refPerdedor) {
		t.Fatal("(a) perdedor (último en Subvistas) disparó, esperado false intacto: el criterio NO es último-en-Subvistas")
	}

	// (b) Mayor ID deshabilitado, orden invertido: ninguno inicia.
	m2, scroll2, refPerdedor2 := crearPullB115(t, true, true, 0)
	refGanador2 := adjuntarRefreshB118(t, m2, scroll2, 60)
	reordenarPerdedorUltimoB123(t, m2, scroll2, refPerdedor2, refGanador2)
	enviarMensajeHLE(t, m2, refGanador2, "setEnabled:", 0, 0, 0)
	gestoPullB115(t, m2, 100)
	if refrescandoB74(t, m2, refGanador2) {
		t.Fatal("(b) mayor ID deshabilitado inició, esperado false (guarda B113)")
	}
	if refrescandoB74(t, m2, refPerdedor2) {
		t.Fatal("(b) perdedor habilitado (último en Subvistas) inició, esperado false (sin fallback, orden irrelevante)")
	}
	if m2.panRefrescoHecho {
		t.Fatal("(b) latch puesto sin disparo, esperado limpio")
	}
	t.Logf("pull-2adj-discriminacion: con Subvistas invertidas sigue ganando el mayor ID; ganador off => ninguno")
}
