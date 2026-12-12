package maquina

import (
	"testing"
)

// cargarUIKit33B96 ejecuta la trigésima tercera escena web
// (web/demos/uikit33.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit33B96(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit33")); err != nil {
		t.Fatalf("cargar uikit33: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit33: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraSlidersB96 localiza los dos sliders reales de la
// demo por su rect disjunto y comprueba target/acción.
func estructuraSlidersB96(t *testing.T, m *Maquina) (sliderUno, sliderDos, impUno, impDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UISlider" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 44}:
			sliderUno = obj
		case [4]float32{20, 90, 280, 44}:
			sliderDos = obj
		default:
			t.Fatalf("slider 0x%X rect=%v inesperado (esperados (20,20,280,44) y (20,90,280,44))", obj, v.Rect)
		}
	}
	if sliderUno == 0 || sliderDos == 0 || sliderUno == sliderDos {
		t.Fatalf("sliders uno=0x%X dos=0x%X, esperados dos objetos disjuntos", sliderUno, sliderDos)
	}
	for _, par := range []struct {
		obj    uint32
		accion string
	}{{sliderUno, "uno:"}, {sliderDos, "dos:"}} {
		v := m.HLE.Vistas[par.obj]
		if v.SliderTarget != ventana || v.SliderAccion != par.accion || v.SliderMaximo != 100 {
			t.Fatalf("slider 0x%X target=0x%X acción=%q max=%v, esperado ventana %q max 100",
				par.obj, v.SliderTarget, v.SliderAccion, v.SliderMaximo, par.accion)
		}
	}
	impUno = m.HLE.Metodos["UIWindow"]["uno:"]
	impDos = m.HLE.Metodos["UIWindow"]["dos:"]
	if impUno == 0 || impDos == 0 || impUno == impDos {
		t.Fatalf("IMPs uno=0x%X dos=0x%X, esperados registrados y distintos", impUno, impDos)
	}
	return sliderUno, sliderDos, impUno, impDos
}

// TestDemoUIKit33B96 ejecuta la trigésima tercera escena web:
// la demo crea por svc #7 la ventana y dos UISlider disjuntos
// (20,20,280,44) y (20,90,280,44) con setMaximumValue:100,
// setValue:25 y addTarget: valueChanged a la ventana (IMPs
// «UNO»/«DOS»), y DESHABILITA el primero con setEnabled:0
// desde su propio código (B95). Tras cargar (sin fijar
// UIActiva: la promoción V5 actúa en el primer toque):
// isEnabled/valor por getters de ambos objetos reales =
// false/25 y true/25; (a) arrastre completo sobre el
// deshabilitado (began 50,42 → moved/ended 230,42) ⇒ sin
// cambio de valor, sin captura ni marca, con la cadena normal
// observable; (b) arrastre sobre el habilitado (50,112 →
// 230,112) ⇒ valor 75 por getter y su marca exactamente una
// vez (delta EventosBucle == 1 asertado).
func TestDemoUIKit33B96(t *testing.T) {
	m := cargarUIKit33B96(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	sliderUno, sliderDos, impUno, impDos := estructuraSlidersB96(t, m)
	if habilitadoSliderB95(t, m, sliderUno) {
		t.Fatal("isEnabled del primer slider=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoSliderB95(t, m, sliderDos) {
		t.Fatal("isEnabled del segundo slider=false, esperado true por defecto (valor cero)")
	}
	if got := valorSliderB30(t, m, sliderUno); got != 25 {
		t.Fatalf("valor inicial slider uno=%v, esperado 25 fijado por la demo", got)
	}
	if got := valorSliderB30(t, m, sliderDos); got != 25 {
		t.Fatalf("valor inicial slider dos=%v, esperado 25 fijado por la demo", got)
	}
	t.Logf("uikit33-demo: ventana=0x%X uno=0x%X@0x%X off dos=0x%X@0x%X on ambos=25",
		ventana, sliderUno, impUno, sliderDos, impDos)

	// (a) Arrastre sobre el deshabilitado: sin captura, sin
	// cambio de valor, sin marca; cadena normal observable.
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 50, 42)
	if m.sliderActivo {
		t.Fatal("began en slider deshabilitado capturó el arrastre")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 230, 42)
	if m.sliderActivo {
		t.Fatal("moved en slider deshabilitado capturó el arrastre")
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 230, 42)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("arrastre deshabilitado despachó: PC=0x%X, esperado ningún IMP de slider", pc)
	}
	drenarEventoRealB80(t, m)
	if got := valorSliderB30(t, m, sliderUno); got != 25 {
		t.Fatalf("valor tras arrastre deshabilitado=%v, esperado 25 inalterado", got)
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("arrastre deshabilitado dejó marcas=%q, esperado ninguna", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("arrastre deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if got := m.ToquesEntregados; got <= entregados0 {
		t.Fatalf("cadena normal: ToquesEntregados=%d, esperado > %d (el arrastre siguió su camino)", got, entregados0)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// (b) Arrastre sobre el habilitado: valor absoluto 75 en el
	// moved (frac (230-20)/280 × 100), marca DOS una vez y el
	// ended en la misma x no re-despacha (delta total 1).
	eventos1 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 50, 112)
	if !m.sliderActivo || m.sliderObj != sliderDos {
		t.Fatalf("began habilitado: activo=%v obj=0x%X, esperado el slider dos capturado", m.sliderActivo, m.sliderObj)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 230, 112)
	if pc := m.Registros.R[15]; pc != impDos {
		t.Fatalf("moved habilitado: PC=0x%X, esperado IMP Dos 0x%X primero", pc, impDos)
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "DOS") {
		t.Fatalf("moved habilitado: marcas=%q, esperado [DOS] exactamente una vez", m.Mensajes)
	}
	enviarPanB27(t, m, "ended", 230, 112)
	drenarEventoRealB80(t, m)
	if got := valorSliderB30(t, m, sliderDos); got != 75 {
		t.Fatalf("valor tras arrastre habilitado=%v, esperado 75 (absoluto x=230)", got)
	}
	if got := valorSliderB30(t, m, sliderUno); got != 25 {
		t.Fatalf("valor del deshabilitado contaminado=%v, esperado 25 intacto", got)
	}
	if !marcasIgualesB80(m, "DOS") {
		t.Fatalf("tras ended: marcas=%q, esperado [DOS] sin duplicar en ended", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("arrastre habilitado: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	if m.sliderActivo {
		t.Fatal("la captura del slider no se limpió tras el ended")
	}
	t.Logf("uikit33-arrastres: deshabilitado sin cambio ni marca; habilitado 75 con DOS una vez")
}
