package maquina

import (
	"testing"
)

// cargarUIKit37B104 ejecuta la trigésima séptima escena web
// (web/demos/uikit37.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit37B104(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit37")); err != nil {
		t.Fatalf("cargar uikit37: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit37: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraSearchB104 localiza las dos search bars reales de
// la demo por su rect disjunto y comprueba delegate/acciones.
func estructuraSearchB104(t *testing.T, m *Maquina) (barUno, barDos, impUno, impDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UISearchBar" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 44}:
			barUno = obj
		case [4]float32{20, 90, 280, 44}:
			barDos = obj
		default:
			t.Fatalf("search bar 0x%X rect=%v inesperado (esperados (20,20,280,44) y (20,90,280,44))", obj, v.Rect)
		}
	}
	if barUno == 0 || barDos == 0 || barUno == barDos {
		t.Fatalf("search bars uno=0x%X dos=0x%X, esperadas dos objetos disjuntos", barUno, barDos)
	}
	for _, par := range []struct {
		obj        uint32
		claseDeleg string
	}{{barUno, "DelegadoUno"}, {barDos, "DelegadoDos"}} {
		v := m.HLE.Vistas[par.obj]
		if v.BuscadorDelegado == 0 || m.HLE.Instancias[v.BuscadorDelegado] != par.claseDeleg {
			t.Fatalf("search bar 0x%X delegate=0x%X clase=%q, esperado %q creado por la demo",
				par.obj, v.BuscadorDelegado, m.HLE.Instancias[v.BuscadorDelegado], par.claseDeleg)
		}
	}
	impUno = m.HLE.Metodos["DelegadoUno"]["searchBar:textDidChange:"]
	impDos = m.HLE.Metodos["DelegadoDos"]["searchBar:textDidChange:"]
	if impUno == 0 || impDos == 0 || impUno == impDos {
		t.Fatalf("IMPs delegate uno=0x%X dos=0x%X, esperados registrados y distintos", impUno, impDos)
	}
	return barUno, barDos, impUno, impDos
}

// TestDemoUIKit37B104 ejecuta la trigésima séptima escena web:
// la demo crea por svc #7 la ventana y dos UISearchBar
// disjuntas ((20,20,280,44) y (20,90,280,44)) con texto inicial
// «Hola» (setText: con NSString de stringWithUTF8String:) y
// delegate real propio (IMPs «UNO»/«DOS»), y DESHABILITA la
// primera con setEnabled:0 desde su propio código (B103). Tras
// cargar (sin fijar UIActiva: la promoción V5 actúa en el
// primer toque): isEnabled/texto por getters de ambos objetos
// reales = false/«Hola» y true/«Hola»; (a) tap completo
// (began+ended en 160,42) + insertText: «!» por el arnés sobre
// la DESHABILITADA ⇒ sin cambio de texto (getter inalterado),
// sin marca de su delegate y con la cadena normal observable
// (delta EventosBucle 0); (b) tap (160,112) + insertText:
// equivalente sobre la HABILITADA ⇒ el texto cambia exactamente
// a «Hola!» por getter y su marca «DOS» exactamente una vez
// (delta total tap+insert == 1 asertado). En este modelo el tap
// no enfoca en ningún estado (declarado en B103): la edición
// llega por insertText:.
func TestDemoUIKit37B104(t *testing.T) {
	m := cargarUIKit37B104(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	barUno, barDos, impUno, impDos := estructuraSearchB104(t, m)
	if habilitadoBuscadorB103(t, m, barUno) {
		t.Fatal("isEnabled de la primera search bar=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoBuscadorB103(t, m, barDos) {
		t.Fatal("isEnabled de la segunda search bar=false, esperado true por defecto (valor cero)")
	}
	if got := textoGetterB56(t, m, barUno); got != "Hola" {
		t.Fatalf("texto inicial uno=%q, esperado «Hola» fijado por la demo", got)
	}
	if got := textoGetterB56(t, m, barDos); got != "Hola" {
		t.Fatalf("texto inicial dos=%q, esperado «Hola» fijado por la demo", got)
	}
	t.Logf("uikit37-demo: ventana=0x%X uno=0x%X@0x%X off dos=0x%X@0x%X on ambos=Hola",
		ventana, barUno, impUno, barDos, impDos)

	// (a) Tap + insertText: sobre la deshabilitada: sin cambio,
	// sin marca, cadena normal (delta 0).
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 160, 42)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 42)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("tap deshabilitada despachó: PC=0x%X, esperado ningún IMP de delegate", pc)
	}
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, barUno, "insertText:", nsTextoB28(t, m, "!", 0x9200), 0, 0)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos || m.EventoActivo {
		t.Fatalf("insertText: deshabilitada disparó: PC=0x%X evento=%v", pc, m.EventoActivo)
	}
	if got := textoGetterB56(t, m, barUno); got != "Hola" {
		t.Fatalf("texto tras tap+insert deshabilitada=%q, esperado «Hola» inalterado", got)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("tap+insert deshabilitados dejaron marcas=%q, esperado ninguna", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitada: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if got := m.ToquesEntregados; got <= entregados0 {
		t.Fatalf("cadena normal: ToquesEntregados=%d, esperado > %d (el tap siguió su camino)", got, entregados0)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// (b) Tap + insertText: sobre la habilitada: texto exacto y
	// su marca exactamente una vez (delta total del gesto == 1).
	eventos1 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 160, 112)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 160, 112)
	cerrarEventoPanB27(m)
	enviarMensajeHLE(t, m, barDos, "insertText:", nsTextoB28(t, m, "!", 0x9280), 0, 0)
	if pc := m.Registros.R[15]; pc != impDos {
		t.Fatalf("insertText: habilitada: PC=0x%X, esperado IMP delegate Dos 0x%X primero", pc, impDos)
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "DOS") {
		t.Fatalf("tap+insert habilitado: marcas=%q, esperado [DOS] exactamente una vez", m.Mensajes)
	}
	if got := textoGetterB56(t, m, barDos); got != "Hola!" {
		t.Fatalf("texto tras insert habilitado=%q, esperado «Hola!» exacto", got)
	}
	if got := textoGetterB56(t, m, barUno); got != "Hola" {
		t.Fatalf("texto de la deshabilitada contaminado=%q, esperado «Hola» intacto", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tap+insert habilitado: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	t.Logf("uikit37-taps: deshabilitada sin cambio ni marca; habilitada Hola! con DOS una vez")
}
