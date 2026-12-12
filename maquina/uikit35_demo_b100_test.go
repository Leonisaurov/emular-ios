package maquina

import (
	"testing"
)

// cargarUIKit35B100 ejecuta la trigésima quinta escena web
// (web/demos/uikit35.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit35B100(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit35")); err != nil {
		t.Fatalf("cargar uikit35: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit35: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraSegsB100 localiza los dos segmentados reales de la
// demo por su rect disjunto y comprueba target/acción/títulos.
// Rects efectivos (sin scroll ancestro): seg1 (20,20,280,44),
// seg2 (20,90,280,44); segmentos de 140 pt desde x=20.
func estructuraSegsB100(t *testing.T, m *Maquina) (segUno, segDos, impUno, impDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UISegmentedControl" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 44}:
			segUno = obj
		case [4]float32{20, 90, 280, 44}:
			segDos = obj
		default:
			t.Fatalf("segmentado 0x%X rect=%v inesperado (esperados (20,20,280,44) y (20,90,280,44))", obj, v.Rect)
		}
	}
	if segUno == 0 || segDos == 0 || segUno == segDos {
		t.Fatalf("segmentados uno=0x%X dos=0x%X, esperados dos objetos disjuntos", segUno, segDos)
	}
	for _, par := range []struct {
		obj    uint32
		accion string
	}{{segUno, "uno:"}, {segDos, "dos:"}} {
		v := m.HLE.Vistas[par.obj]
		if v.SliderTarget != ventana || v.SliderAccion != par.accion || len(v.SegmentoTitulos) != 2 ||
			v.SegmentoTitulos[0] != "Uno" || v.SegmentoTitulos[1] != "Dos" {
			t.Fatalf("segmentado 0x%X target=0x%X acción=%q títulos=%v, esperado ventana %q [Uno Dos]",
				par.obj, v.SliderTarget, v.SliderAccion, v.SegmentoTitulos, par.accion)
		}
	}
	impUno = m.HLE.Metodos["UIWindow"]["uno:"]
	impDos = m.HLE.Metodos["UIWindow"]["dos:"]
	if impUno == 0 || impDos == 0 || impUno == impDos {
		t.Fatalf("IMPs uno=0x%X dos=0x%X, esperados registrados y distintos", impUno, impDos)
	}
	return segUno, segDos, impUno, impDos
}

// TestDemoUIKit35B100 ejecuta la trigésima quinta escena web:
// la demo crea por svc #7 la ventana y dos UISegmentedControl
// disjuntos ((20,20,280,44) y (20,90,280,44)) con
// setSegmentTitles: (setter B33; initWithItems:/
// insertSegmentWithTitle: no existen en este modelo),
// setSelectedSegmentIndex:0 inicial y addTarget: valueChanged
// a la ventana (IMPs «UNO»/«DOS»), y DESHABILITA el primero
// con setEnabled:0 desde su propio código (B99). Tras cargar
// (sin fijar UIActiva: la promoción V5 actúa en el primer
// toque): isEnabled/selectedSegmentIndex por getters de ambos
// objetos reales = false/0 y true/0; (a) tap completo en el
// segmento 1 del deshabilitado (centro 230,42) ⇒ sin captura,
// sin cambio de índice, sin marca, con la cadena normal
// observable (`ToquesEntregados` crece, delta 0); (b) tap en
// el segmento 1 del habilitado (230,112) ⇒ selectedIndex
// cambia exactamente a 1 por getter y su marca «DOS»
// exactamente una vez (delta EventosBucle == 1 asertado).
func TestDemoUIKit35B100(t *testing.T) {
	m := cargarUIKit35B100(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	segUno, segDos, impUno, impDos := estructuraSegsB100(t, m)
	if habilitadoSegB99(t, m, segUno) {
		t.Fatal("isEnabled del primer segmentado=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoSegB99(t, m, segDos) {
		t.Fatal("isEnabled del segundo segmentado=false, esperado true por defecto (valor cero)")
	}
	if got := selSegB99(t, m, segUno); got != 0 {
		t.Fatalf("selectedSegmentIndex inicial uno=%d, esperado 0 fijado por la demo", got)
	}
	if got := selSegB99(t, m, segDos); got != 0 {
		t.Fatalf("selectedSegmentIndex inicial dos=%d, esperado 0 fijado por la demo", got)
	}
	t.Logf("uikit35-demo: ventana=0x%X uno=0x%X@0x%X off dos=0x%X@0x%X on ambos=idx0",
		ventana, segUno, impUno, segDos, impDos)

	// (a) Segmento 1 del deshabilitado: sin captura, sin cambio,
	// sin marca; cadena normal observable.
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 230, 42)
	if m.segmentadoActivo {
		t.Fatal("began en segmento deshabilitado capturó el segmentado")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 230, 42)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("tap deshabilitado despachó: PC=0x%X, esperado ningún IMP de segmentado", pc)
	}
	drenarEventoRealB80(t, m)
	if got := selSegB99(t, m, segUno); got != 0 {
		t.Fatalf("selectedSegmentIndex tras tap deshabilitado=%d, esperado 0 inalterado", got)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("tap deshabilitado dejó marcas=%q, esperado ninguna", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("tap deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if got := m.ToquesEntregados; got <= entregados0 {
		t.Fatalf("cadena normal: ToquesEntregados=%d, esperado > %d (el tap siguió su camino)", got, entregados0)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// (b) Segmento 1 del habilitado: índice 1 exacto y marca una vez.
	eventos1 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 230, 112)
	if !m.segmentadoActivo || m.segmentadoObj != segDos {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el segmentado dos capturado", m.segmentadoActivo, m.segmentadoObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 230, 112)
	if pc := m.Registros.R[15]; pc != impDos {
		t.Fatalf("tap habilitado: PC=0x%X, esperado IMP Dos 0x%X primero", pc, impDos)
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "DOS") {
		t.Fatalf("tap habilitado: marcas=%q, esperado [DOS] exactamente una vez", m.Mensajes)
	}
	if got := selSegB99(t, m, segDos); got != 1 {
		t.Fatalf("selectedSegmentIndex tras tap habilitado=%d, esperado 1 (segmento 1)", got)
	}
	if got := selSegB99(t, m, segUno); got != 0 {
		t.Fatalf("índice del deshabilitado contaminado=%d, esperado 0 intacto", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tap habilitado: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	if m.segmentadoActivo {
		t.Fatal("la captura del segmentado no se limpió tras el ended")
	}
	t.Logf("uikit35-taps: deshabilitado sin cambio ni marca; habilitado índice 1 con DOS una vez")
}
