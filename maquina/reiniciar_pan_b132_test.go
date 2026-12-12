package maquina

import (
	"math"
	"testing"
)

// TestReiniciarPanActivoB132 (caracterización con corrección
// condicionada): monta un pan en curso por maquinaria real
// (began directo con captura sobre el scroll del fixture B27/
// B115: panActivo=true, latch puesto), llama a Reiniciar() y
// fija el estado de pan observable tras el reinicio. Después,
// en la vida nueva, monta un scroll+refresh nuevos en los
// MISMOS ids del fixture (literal de VistaUI, patrón de los
// fixtures del paquete) y entrega un ended residual SIN began
// nuevo en la vida nueva: si el panActivo superviviente lo
// consume desplazado (intercept del pan -> aplicarPan -> hook
// pull), el refresco de la vida nueva dispararía sin gesto —
// consumo espurio observable que justificaría el reset mínimo
// en reiniciarEstado (B132). Si no dispara (inerte porque el
// único camino es un began nuevo que sobrescribe), no se toca
// producción. Al final, un gesto nuevo completo (began+moved
// dy>umbral) debe disparar una vez en ambos casos.
func TestReiniciarPanActivoB132(t *testing.T) {
	m, scroll, _ := crearPullB115(t, true, true, 0)
	enviarPanB27(t, m, "began", 160, 100)
	if !m.panActivo || m.panScroll != scroll || !m.ToquesUIKit {
		t.Fatalf("precondición: panActivo=%v panScroll=0x%X latch=%v, esperado true/0x%X/true",
			m.panActivo, m.panScroll, m.ToquesUIKit, scroll)
	}
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("Reiniciar con pan vivo: %v", err)
	}
	// Estado de pan tras el reinicio (lectura del fixture; lo
	// que reiniciarEstado resetea hoy es lo que se aserta al
	// final del test —aquí solo se registra—).
	t.Logf("tras Reiniciar: panActivo=%v panScroll=0x%X panX0=%v panY0=%v panOff=(%v,%v) latch=%v hecho=%v cola=%d",
		m.panActivo, m.panScroll, m.panX0, m.panY0, m.panOffX0, m.panOffY0, m.ToquesUIKit, m.panRefrescoHecho, len(m.colaToques))

	// Vida nueva: ventana clave visible + scroll (mismo id del
	// fixture) + refresh adjunto, montados como en los
	// fixtures B27/B115 (literales + despacho real del refresh).
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:": 0x7100,
		"touchesMoved:withEvent:": 0x7101,
		"touchesBegan:withEvent:": 0x7102,
	}
	m.HLE.Instancias[scroll] = "UIScrollView"
	m.HLE.Vistas[scroll] = &VistaUI{Objeto: scroll, Clase: "UIScrollView", Rect: [4]float32{0, 0, 320, 240},
		Padre: winObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1,
		ContentAncho: 400, ContentAlto: 400}
	m.HLE.Vistas[winObj].Subvistas = []uint32{scroll}
	m.HLE.Clases[0x6000] = "UIRefreshControl"
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	refNuevo := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(36))
	enviarMensajeHLE(t, m, refNuevo, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	enviarMensajeHLE(t, m, scroll, "addSubview:", refNuevo, 0, 0)

	// Ended residual SIN began nuevo en la vida nueva (dy=100
	// desde el panX0/panY0 supervivientes si los hubiera): no
	// debe disparar el pull del refresh nuevo ni aplicar
	// offset como si fuera un pan vivo de esta vida.
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "ended", 160, 200)
	if refrescandoB74(t, m, refNuevo) {
		t.Fatal("ended residual tras Reiniciar disparó el pull de la vida nueva (consumo espurio del panActivo superviviente)")
	}
	if got := m.HLE.Vistas[scroll].ContentOffsetY; got != 0 {
		t.Fatalf("offsetY del scroll nuevo=%v tras ended residual, esperado 0 (sin aplicarPan espurio)", got)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("ended residual: delta EventosBucle=%d, esperado 0", delta)
	}
	// Estado de pan limpio tras el reinicio (invariante B132):
	// ningún campo de la vida anterior queda armado.
	if m.panActivo {
		t.Fatal("panActivo=true tras ended residual post-Reiniciar, esperado false (reseteado)")
	}
	if m.panScroll != 0 || m.panX0 != 0 || m.panY0 != 0 || m.panOffX0 != 0 || m.panOffY0 != 0 || m.panRefrescoHecho {
		t.Fatalf("campos de pan supervivientes: panScroll=0x%X panX0=%v panY0=%v panOff=(%v,%v) hecho=%v, esperado todo a cero",
			m.panScroll, m.panX0, m.panY0, m.panOffX0, m.panOffY0, m.panRefrescoHecho)
	}

	// El ended residual cayó a la cadena genérica (sin pan):
	// cierra su evento antes del gesto nuevo (si no, el began
	// se encolaría con el bucle ocupado, vía B117).
	cerrarEventoPanB27(m)

	// Gesto nuevo completo en la vida nueva: began sobrescribe
	// y el pull dispara una vez (camino sano intacto).
	gestoPullB115(t, m, 100)
	if !refrescandoB74(t, m, refNuevo) {
		t.Fatal("gesto nuevo tras Reiniciar no disparó el pull, esperado true una vez")
	}
	t.Logf("reiniciar-pan: sin consumo espurio del ended residual y gesto nuevo dispara")
}
