package maquina

import (
	"testing"
)

// cargarUIKit36B102 ejecuta la trigésima sexta escena web
// (web/demos/uikit36.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit36B102(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit36")); err != nil {
		t.Fatalf("cargar uikit36: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit36: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraPagesB102 localiza los dos page controls reales de
// la demo por su rect disjunto y comprueba target/acción/
// páginas. Mitades (borde exacto x=rectX+140 a la derecha, B66):
// pg1 (20,20,280,44): izq x∈[20,160), der x∈[160,300];
// pg2 (20,90,280,44): idem en x, y∈[90,134].
func estructuraPagesB102(t *testing.T, m *Maquina) (pagUno, pagDos, impUno, impDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UIPageControl" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 44}:
			pagUno = obj
		case [4]float32{20, 90, 280, 44}:
			pagDos = obj
		default:
			t.Fatalf("page control 0x%X rect=%v inesperado (esperados (20,20,280,44) y (20,90,280,44))", obj, v.Rect)
		}
	}
	if pagUno == 0 || pagDos == 0 || pagUno == pagDos {
		t.Fatalf("page controls uno=0x%X dos=0x%X, esperados dos objetos disjuntos", pagUno, pagDos)
	}
	for _, par := range []struct {
		obj    uint32
		accion string
	}{{pagUno, "uno:"}, {pagDos, "dos:"}} {
		v := m.HLE.Vistas[par.obj]
		if v.SliderTarget != ventana || v.SliderAccion != par.accion || v.Paginas != 5 {
			t.Fatalf("page 0x%X target=0x%X acción=%q páginas=%d, esperado ventana %q 5 páginas",
				par.obj, v.SliderTarget, v.SliderAccion, v.Paginas, par.accion)
		}
	}
	impUno = m.HLE.Metodos["UIWindow"]["uno:"]
	impDos = m.HLE.Metodos["UIWindow"]["dos:"]
	if impUno == 0 || impDos == 0 || impUno == impDos {
		t.Fatalf("IMPs uno=0x%X dos=0x%X, esperados registrados y distintos", impUno, impDos)
	}
	return pagUno, pagDos, impUno, impDos
}

// TestDemoUIKit36B102 ejecuta la trigésima sexta escena web:
// la demo crea por svc #7 la ventana y dos UIPageControl
// disjuntos ((20,20,280,44) y (20,90,280,44)) con
// setNumberOfPages:5, setCurrentPage:2 inicial y
// addTarget: valueChanged a la ventana (IMPs «UNO»/«DOS»), y
// DESHABILITA el primero con setEnabled:0 desde su propio
// código (B101). Tras cargar (sin fijar UIActiva: la promoción
// V5 actúa en el primer toque): isEnabled/currentPage por
// getters de ambos objetos reales = false/2 y true/2; (a) taps
// completos en AMBAS mitades del deshabilitado (der centro
// 230,42 e izq centro 90,42) ⇒ sin captura, sin cambio de
// página (getter inalterado también intermedio entre mitades),
// sin marca, con la cadena normal observable (delta
// EventosBucle 0); (b) tap en la mitad derecha del habilitado
// (230,112) ⇒ currentPage cambia exactamente en +1 (a 3 por
// getter) y su marca «DOS» exactamente una vez (delta total
// del tap == 1 asertado).
func TestDemoUIKit36B102(t *testing.T) {
	m := cargarUIKit36B102(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	pagUno, pagDos, impUno, impDos := estructuraPagesB102(t, m)
	if habilitadoPaginaB101(t, m, pagUno) {
		t.Fatal("isEnabled del primer page control=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoPaginaB101(t, m, pagDos) {
		t.Fatal("isEnabled del segundo page control=false, esperado true por defecto (valor cero)")
	}
	if got := actualB66(t, m, pagUno); got != 2 {
		t.Fatalf("currentPage inicial uno=%d, esperado 2 fijado por la demo", got)
	}
	if got := actualB66(t, m, pagDos); got != 2 {
		t.Fatalf("currentPage inicial dos=%d, esperado 2 fijado por la demo", got)
	}
	t.Logf("uikit36-demo: ventana=0x%X uno=0x%X@0x%X off dos=0x%X@0x%X on ambos=pag2",
		ventana, pagUno, impUno, pagDos, impDos)

	// (a) Mitad derecha del deshabilitado: sin captura ni cambio.
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 230, 42)
	if m.paginaActivo {
		t.Fatal("began en mitad + deshabilitada capturó el page control")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 230, 42)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("tap mitad + deshabilitada despachó: PC=0x%X, esperado ningún IMP de page control", pc)
	}
	drenarEventoRealB80(t, m)
	if got := actualB66(t, m, pagUno); got != 2 {
		t.Fatalf("intermedio tras mitad + deshabilitada: currentPage=%d, esperado 2 inalterado", got)
	}
	// (a) Mitad izquierda del deshabilitado: igual de sin-cambio.
	enviarPanB27(t, m, "began", 90, 42)
	if m.paginaActivo {
		t.Fatal("began en mitad − deshabilitada capturó el page control")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 90, 42)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("tap mitad − deshabilitada despachó: PC=0x%X, esperado ningún IMP de page control", pc)
	}
	drenarEventoRealB80(t, m)
	if got := actualB66(t, m, pagUno); got != 2 {
		t.Fatalf("tras mitad − deshabilitada: currentPage=%d, esperado 2 inalterado", got)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("taps deshabilitados dejaron marcas=%q, esperado ninguna", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("taps deshabilitados: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if got := m.ToquesEntregados; got <= entregados0 {
		t.Fatalf("cadena normal: ToquesEntregados=%d, esperado > %d (los taps siguieron su camino)", got, entregados0)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// (b) Mitad derecha del habilitado: +1 exacto y marca una vez.
	eventos1 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 230, 112)
	if !m.paginaActivo || m.paginaObj != pagDos {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el page dos capturado", m.paginaActivo, m.paginaObj)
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
	if got := actualB66(t, m, pagDos); got != 3 {
		t.Fatalf("currentPage tras tap habilitado=%d, esperado 3 (+1 exacto)", got)
	}
	if got := actualB66(t, m, pagUno); got != 2 {
		t.Fatalf("página del deshabilitado contaminada=%d, esperado 2 intacta", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tap habilitado: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	if m.paginaActivo {
		t.Fatal("la captura del page control no se limpió tras el ended")
	}
	t.Logf("uikit36-taps: deshabilitado sin cambio ni marca en ambas mitades; habilitado 3 con DOS una vez")
}
