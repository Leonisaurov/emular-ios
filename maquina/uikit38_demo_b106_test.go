package maquina

import (
	"reflect"
	"testing"
)

// cargarUIKit38B106 ejecuta la trigésima octava escena web
// (web/demos/uikit38.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit38B106(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit38")); err != nil {
		t.Fatalf("cargar uikit38: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit38: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// tapPickerDemoB106 hace began+ended en (x,y) cerrando el evento
// entre fases; devuelve (capturado tras began, PC tras ended,
// fila R3, componente [sp] capturados antes de cerrar el evento).
func tapPickerDemoB106(t *testing.T, m *Maquina, x, y float32) (bool, uint32, uint32, uint32) {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	capturado := m.pickerActivo
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, y)
	pcEnded := m.Registros.R[15]
	filaArg := m.Registros.R[3]
	compArg := m.Memoria.Leer32(m.Registros.R[13])
	cerrarEventoPanB27(m)
	return capturado, pcEnded, filaArg, compArg
}

// estructuraPickersB106 localiza los dos pickers reales de la
// demo por su rect disjunto y comprueba delegate/títulos.
// Rects (20,20,280,120) y (20,170,280,120); anchoComp=140:
// comp0 x∈[20,160), comp1 x∈[160,300]; altoFila=36.
func estructuraPickersB106(t *testing.T, m *Maquina) (pickUno, pickDos, impUno, impDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UIPickerView" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 120}:
			pickUno = obj
		case [4]float32{20, 170, 280, 120}:
			pickDos = obj
		default:
			t.Fatalf("picker 0x%X rect=%v inesperado (esperados (20,20,280,120) y (20,170,280,120))", obj, v.Rect)
		}
	}
	if pickUno == 0 || pickDos == 0 || pickUno == pickDos {
		t.Fatalf("pickers uno=0x%X dos=0x%X, esperados dos objetos disjuntos", pickUno, pickDos)
	}
	esperados := [][]string{{"Uno", "Dos", "Tres"}, {"Rojo", "Verde", "Azul"}}
	for _, par := range []struct {
		obj        uint32
		claseDeleg string
	}{{pickUno, "DelegadoUno"}, {pickDos, "DelegadoDos"}} {
		v := m.HLE.Vistas[par.obj]
		if v.PickerDelegado == 0 || m.HLE.Instancias[v.PickerDelegado] != par.claseDeleg {
			t.Fatalf("picker 0x%X delegate=0x%X clase=%q, esperado %q creado por la demo",
				par.obj, v.PickerDelegado, m.HLE.Instancias[v.PickerDelegado], par.claseDeleg)
		}
		if !reflect.DeepEqual(v.PickerComponentes, esperados) {
			t.Fatalf("picker 0x%X componentes=%v, esperado %v", par.obj, v.PickerComponentes, esperados)
		}
	}
	impUno = m.HLE.Metodos["DelegadoUno"]["pickerView:didSelectRow:inComponent:"]
	impDos = m.HLE.Metodos["DelegadoDos"]["pickerView:didSelectRow:inComponent:"]
	if impUno == 0 || impDos == 0 || impUno == impDos {
		t.Fatalf("IMPs delegate uno=0x%X dos=0x%X, esperados registrados y distintos", impUno, impDos)
	}
	return pickUno, pickDos, impUno, impDos
}

// TestDemoUIKit38B106 ejecuta la trigésima octava escena web:
// la demo crea por svc #7 la ventana y dos UIPickerView
// disjuntos ((20,20,280,120) y (20,170,280,120)) con
// componentes 2×3 vía setComponentTitles:, selección inicial
// fila 0 de ambas componentes vía selectRow: programático y
// delegate real propio (IMPs «UNO»/«DOS»), y DESHABILITA el
// primero con setEnabled:0 desde su propio código (B105). Tras
// cargar (sin fijar UIActiva: la promoción V5 actúa en el
// primer toque): isEnabled/selección por getters de ambos
// objetos reales = false/0-0 y true/0-0; (a) taps completos en
// AMBAS componentes del DESHABILITADO (comp0 fila2 en (60,110)
// e comp1 fila1 en (200,74)) ⇒ sin captura, sin cambio de
// selección (getter inalterado también intermedio entre
// componentes), sin marca y con la cadena normal observable
// (delta EventosBucle 0); (b) tap en la OTRA componente del
// HABILITADO (comp1 fila1 en (200,224)) ⇒ la selección cambia
// exactamente a fila1/comp1 por getter y su marca «DOS»
// exactamente una vez (delta total del tap == 1 asertado, con
// fila en R3 y componente en [sp]).
func TestDemoUIKit38B106(t *testing.T) {
	m := cargarUIKit38B106(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	pickUno, pickDos, impUno, impDos := estructuraPickersB106(t, m)
	if habilitadoPickerB105(t, m, pickUno) {
		t.Fatal("isEnabled del primer picker=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoPickerB105(t, m, pickDos) {
		t.Fatal("isEnabled del segundo picker=false, esperado true por defecto (valor cero)")
	}
	for _, par := range []struct {
		obj  uint32
		nome string
	}{{pickUno, "uno"}, {pickDos, "dos"}} {
		if got := filaSeleccionadaB35(t, m, par.obj, 0); got != 0 {
			t.Fatalf("selección inicial %s comp0=%d, esperado 0 fijado por la demo", par.nome, got)
		}
		if got := filaSeleccionadaB35(t, m, par.obj, 1); got != 0 {
			t.Fatalf("selección inicial %s comp1=%d, esperado 0 fijado por la demo", par.nome, got)
		}
	}
	t.Logf("uikit38-demo: ventana=0x%X uno=0x%X@0x%X off dos=0x%X@0x%X on ambos=sel0/0",
		ventana, pickUno, impUno, pickDos, impDos)

	// (a) Componente 0 del deshabilitado: sin captura ni cambio.
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	capturado, pcEnded, _, _ := tapPickerDemoB106(t, m, 60, 110)
	if capturado {
		t.Fatal("began en comp0 deshabilitada capturó el picker")
	}
	if pcEnded == impUno || pcEnded == impDos {
		t.Fatalf("tap comp0 deshabilitada despachó: PC=0x%X, esperado ningún IMP de delegate", pcEnded)
	}
	if got := filaSeleccionadaB35(t, m, pickUno, 0); got != 0 {
		t.Fatalf("intermedio tras comp0 deshabilitada: comp0=%d, esperado 0 inalterado", got)
	}
	// (a) Componente 1 del deshabilitado: igual de sin-cambio.
	capturado, pcEnded, _, _ = tapPickerDemoB106(t, m, 200, 74)
	if capturado {
		t.Fatal("began en comp1 deshabilitada capturó el picker")
	}
	if pcEnded == impUno || pcEnded == impDos {
		t.Fatalf("tap comp1 deshabilitada despachó: PC=0x%X, esperado ningún IMP de delegate", pcEnded)
	}
	if got := filaSeleccionadaB35(t, m, pickUno, 1); got != 0 {
		t.Fatalf("tras comp1 deshabilitada: comp1=%d, esperado 0 inalterado", got)
	}
	if got := filaSeleccionadaB35(t, m, pickUno, 0); got != 0 {
		t.Fatalf("comp0 del deshabilitado contaminada=%d, esperado 0 intacto", got)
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

	// (b) Otra componente del habilitado: fila exacta y marca una vez.
	// A diferencia de los taps deshabilitados, aquí NO se cierra el
	// evento tras ended antes de leer PC/args: el IMP del delegate
	// queda en curso (PC=impDos) y drenarlo ejecuta su svc6 _NSLog.
	eventos1 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 200, 224)
	if !m.pickerActivo || m.pickerObj != pickDos {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el picker dos capturado", m.pickerActivo, m.pickerObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 200, 224)
	pcEnded = m.Registros.R[15]
	filaArg := m.Registros.R[3]
	compArg := m.Memoria.Leer32(m.Registros.R[13])
	if pcEnded != impDos {
		t.Fatalf("tap habilitado: PC=0x%X, esperado IMP Dos 0x%X primero", pcEnded, impDos)
	}
	if filaArg != 1 || compArg != 1 {
		t.Fatalf("args del delegate: fila=%d componente=%d, esperado 1/1", filaArg, compArg)
	}
	// El IMP queda en curso tras ended (vía directa del picker,
	// como en B35): se ejecuta hasta su svc6 _NSLog y el evento
	// se cierra con EventoFin directo (patrón B35/B99), no vía
	// Paso al stub —el retorno anidado por Paso no restaura PC
	// válido en este camino (evidencia: PC se pierde tras el stub).
	for i := 0; i < 50 && len(m.Mensajes) == 0; i++ {
		_ = m.Ejecutar(1)
	}
	for i := 0; i < 4 && m.EventoActivo; i++ {
		cerrarEventoPanB27(m)
	}
	if m.EventoActivo {
		t.Fatal("el evento del delegate no se cerró tras ejecutar el IMP")
	}
	if !marcasIgualesB80(m, "DOS") {
		t.Fatalf("tap habilitado: marcas=%q, esperado [DOS] exactamente una vez", m.Mensajes)
	}
	if got := filaSeleccionadaB35(t, m, pickDos, 1); got != 1 {
		t.Fatalf("tras tap habilitado: comp1 dos=%d, esperado 1 exacto", got)
	}
	if got := filaSeleccionadaB35(t, m, pickDos, 0); got != 0 {
		t.Fatalf("comp0 del habilitado contaminada=%d, esperado 0 intacta", got)
	}
	if got := filaSeleccionadaB35(t, m, pickUno, 0); got != 0 {
		t.Fatalf("comp0 del deshabilitado contaminada=%d, esperado 0 intacta", got)
	}
	if got := filaSeleccionadaB35(t, m, pickUno, 1); got != 0 {
		t.Fatalf("comp1 del deshabilitado contaminada=%d, esperado 0 intacta", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tap habilitado: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	if m.pickerActivo {
		t.Fatal("la captura del picker no se limpió tras el ended")
	}
	t.Logf("uikit38-taps: deshabilitado sin cambio ni marca en ambas componentes; habilitado fila1/comp1 con DOS una vez")
}
