package maquina

import (
	"testing"
)

// cargarUIKit34B98 ejecuta la trigésima cuarta escena web
// (web/demos/uikit34.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit34B98(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit34")); err != nil {
		t.Fatalf("cargar uikit34: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit34: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraSteppersB98 localiza los dos steppers reales de la
// demo por su rect disjunto y comprueba target/acción.
// Mitades (borde exacto x=rectX+70 a la derecha, B32):
// stepper 1 (20,20,140,44): izq x∈[20,90), der x∈[90,160];
// stepper 2 (180,20,140,44): izq x∈[180,250), der x∈[250,320].
func estructuraSteppersB98(t *testing.T, m *Maquina) (stepUno, stepDos, impUno, impDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UIStepper" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 140, 44}:
			stepUno = obj
		case [4]float32{180, 20, 140, 44}:
			stepDos = obj
		default:
			t.Fatalf("stepper 0x%X rect=%v inesperado (esperados (20,20,140,44) y (180,20,140,44))", obj, v.Rect)
		}
	}
	if stepUno == 0 || stepDos == 0 || stepUno == stepDos {
		t.Fatalf("steppers uno=0x%X dos=0x%X, esperados dos objetos disjuntos", stepUno, stepDos)
	}
	for _, par := range []struct {
		obj    uint32
		accion string
	}{{stepUno, "uno:"}, {stepDos, "dos:"}} {
		v := m.HLE.Vistas[par.obj]
		if v.SliderTarget != ventana || v.SliderAccion != par.accion {
			t.Fatalf("stepper 0x%X target=0x%X acción=%q, esperado ventana %q", par.obj, v.SliderTarget, v.SliderAccion, par.accion)
		}
	}
	impUno = m.HLE.Metodos["UIWindow"]["uno:"]
	impDos = m.HLE.Metodos["UIWindow"]["dos:"]
	if impUno == 0 || impDos == 0 || impUno == impDos {
		t.Fatalf("IMPs uno=0x%X dos=0x%X, esperados registrados y distintos", impUno, impDos)
	}
	return stepUno, stepDos, impUno, impDos
}

// TestDemoUIKit34B98 ejecuta la trigésima cuarta escena web:
// la demo crea por svc #7 la ventana y dos UIStepper disjuntos
// (20,20,140,44) y (180,20,140,44) con setValue:50 inicial y
// addTarget: valueChanged a la ventana (IMPs «UNO»/«DOS»), y
// DESHABILITA el primero con setEnabled:0 desde su propio
// código (B97). Tras cargar (sin fijar UIActiva: la promoción
// V5 actúa en el primer toque): isEnabled/valor por getters de
// ambos objetos reales = false/50 y true/50; (a) taps completos
// en AMBAS mitades del deshabilitado (der x=125, izq x=55) ⇒
// sin cambio de valor, sin captura ni marca, con la cadena
// normal observable (`ToquesEntregados` crece, delta
// EventosBucle 0); (b) tap en la mitad + del habilitado
// (x=285) ⇒ valor 51 por getter y su marca «DOS» exactamente
// una vez (delta EventosBucle == 1 asertado).
func TestDemoUIKit34B98(t *testing.T) {
	m := cargarUIKit34B98(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	stepUno, stepDos, impUno, impDos := estructuraSteppersB98(t, m)
	if habilitadoStepperB97(t, m, stepUno) {
		t.Fatal("isEnabled del primer stepper=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoStepperB97(t, m, stepDos) {
		t.Fatal("isEnabled del segundo stepper=false, esperado true por defecto (valor cero)")
	}
	if got := valorStepperB97(t, m, stepUno); got != 50 {
		t.Fatalf("valor inicial stepper uno=%v, esperado 50 fijado por la demo", got)
	}
	if got := valorStepperB97(t, m, stepDos); got != 50 {
		t.Fatalf("valor inicial stepper dos=%v, esperado 50 fijado por la demo", got)
	}
	t.Logf("uikit34-demo: ventana=0x%X uno=0x%X@0x%X off dos=0x%X@0x%X on ambos=50",
		ventana, stepUno, impUno, stepDos, impDos)

	// (a) Mitad + y mitad − del deshabilitado: sin cambio ni marca.
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 125, 42)
	if m.stepperActivo {
		t.Fatal("began en mitad + deshabilitada capturó el stepper")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 125, 42)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("tap mitad + deshabilitada despachó: PC=0x%X, esperado ningún IMP de stepper", pc)
	}
	cerrarEventoPanB27(m)
	// B98-condición: valor intermedio tras la mitad + (antes de
	// la −), para que un +1/−1 compensado entre mitades caiga.
	if got := valorStepperB97(t, m, stepUno); got != 50 {
		t.Fatalf("valor intermedio tras mitad + deshabilitada=%v, esperado 50 inalterado", got)
	}
	enviarPanB27(t, m, "began", 55, 42)
	if m.stepperActivo {
		t.Fatal("began en mitad − deshabilitada capturó el stepper")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 55, 42)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("tap mitad − deshabilitada despachó: PC=0x%X, esperado ningún IMP de stepper", pc)
	}
	cerrarEventoPanB27(m)
	if got := valorStepperB97(t, m, stepUno); got != 50 {
		t.Fatalf("valor tras taps deshabilitados=%v, esperado 50 inalterado en ambas mitades", got)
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

	// (b) Mitad + del habilitado: +1 step y su marca una vez.
	eventos1 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 285, 42)
	if !m.stepperActivo || m.stepperObj != stepDos {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el stepper dos capturado", m.stepperActivo, m.stepperObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 285, 42)
	if pc := m.Registros.R[15]; pc != impDos {
		t.Fatalf("tap mitad + habilitada: PC=0x%X, esperado IMP Dos 0x%X primero", pc, impDos)
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "DOS") {
		t.Fatalf("tap habilitado: marcas=%q, esperado [DOS] exactamente una vez", m.Mensajes)
	}
	if got := valorStepperB97(t, m, stepDos); got != 51 {
		t.Fatalf("valor tras tap habilitado=%v, esperado 51 (+1 step)", got)
	}
	if got := valorStepperB97(t, m, stepUno); got != 50 {
		t.Fatalf("valor del deshabilitado contaminado=%v, esperado 50 intacto", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tap habilitado: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	if m.stepperActivo {
		t.Fatal("la captura del stepper no se limpió tras el ended")
	}
	t.Logf("uikit34-taps: deshabilitado sin cambio ni marca en ambas mitades; habilitado 51 con DOS una vez")
}
