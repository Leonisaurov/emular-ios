package maquina

import (
	"testing"
)

// cargarUIKit32B94 ejecuta la trigésima segunda escena web
// (web/demos/uikit32.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit32B94(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit32")); err != nil {
		t.Fatalf("cargar uikit32: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit32: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraSwitchesB94 localiza los dos switches reales de la
// demo por su rect disjunto y comprueba target/acción.
func estructuraSwitchesB94(t *testing.T, m *Maquina) (swUno, swDos, impUno, impDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UISwitch" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 80, 44}:
			swUno = obj
		case [4]float32{180, 20, 80, 44}:
			swDos = obj
		default:
			t.Fatalf("switch 0x%X rect=%v inesperado (esperados (20,20,80,44) y (180,20,80,44))", obj, v.Rect)
		}
	}
	if swUno == 0 || swDos == 0 || swUno == swDos {
		t.Fatalf("switches uno=0x%X dos=0x%X, esperados dos objetos disjuntos", swUno, swDos)
	}
	for _, par := range []struct {
		obj    uint32
		accion string
	}{{swUno, "uno:"}, {swDos, "dos:"}} {
		v := m.HLE.Vistas[par.obj]
		if v.SwitchTarget != ventana || v.SwitchAccion != par.accion {
			t.Fatalf("switch 0x%X target=0x%X acción=%q, esperado ventana %q", par.obj, v.SwitchTarget, v.SwitchAccion, par.accion)
		}
	}
	impUno = m.HLE.Metodos["UIWindow"]["uno:"]
	impDos = m.HLE.Metodos["UIWindow"]["dos:"]
	if impUno == 0 || impDos == 0 || impUno == impDos {
		t.Fatalf("IMPs uno=0x%X dos=0x%X, esperados registrados y distintos", impUno, impDos)
	}
	return swUno, swDos, impUno, impDos
}

// TestDemoUIKit32B94 ejecuta la trigésima segunda escena web:
// la demo crea por svc #7 la ventana y dos UISwitch disjuntos
// (20,20,80,44) y (180,20,80,44) con addTarget:action: a la
// ventana (IMPs «UNO»/«DOS») y DESHABILITA el primero con
// setEnabled:0 desde su propio código (B93). Tras cargar (sin
// fijar UIActiva: la promoción V5 actúa en el primer toque):
// isEnabled/isOn por getters de ambos objetos reales =
// false/off y true/off (defecto on=false); (a) tap completo en
// el deshabilitado (centro 60,42) ⇒ sin toggle (isOn igual),
// sin marca de su IMP y con la cadena normal observable
// (`ToquesEntregados` crece, delta EventosBucle 0); (b) tap en
// el habilitado (220,42) ⇒ togglea exactamente una vez (isOn
// invertido por getter) y su marca exactamente una vez (delta
// EventosBucle == 1 asertado).
func TestDemoUIKit32B94(t *testing.T) {
	m := cargarUIKit32B94(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	swUno, swDos, impUno, impDos := estructuraSwitchesB94(t, m)
	if habilitadoSwitchB93(t, m, swUno) {
		t.Fatal("isEnabled del primer switch=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoSwitchB93(t, m, swDos) {
		t.Fatal("isEnabled del segundo switch=false, esperado true por defecto (valor cero)")
	}
	if onSwitchB93(t, m, swUno) || onSwitchB93(t, m, swDos) {
		t.Fatal("isOn inicial=true en algún switch, esperado el defecto off de B93")
	}
	t.Logf("uikit32-demo: ventana=0x%X uno=0x%X@0x%X off dos=0x%X@0x%X on",
		ventana, swUno, impUno, swDos, impDos)

	// (a) Switch deshabilitado: sin toggle ni marca; cadena normal.
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 60, 42)
	enviarPanB27(t, m, "ended", 60, 42)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("tap deshabilitado despachó: PC=0x%X, esperado ningún IMP de switch", pc)
	}
	drenarEventoRealB80(t, m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("tap deshabilitado dejó marcas=%q, esperado ninguna", m.Mensajes)
	}
	if onSwitchB93(t, m, swUno) {
		t.Fatal("tap deshabilitado toggleó el switch a on")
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

	// (b) Switch habilitado: togglea una vez y su marca una vez.
	eventos1 := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 220, 42)
	enviarPanB27(t, m, "ended", 220, 42)
	if pc := m.Registros.R[15]; pc != impDos {
		t.Fatalf("tap habilitado: PC=0x%X, esperado IMP Dos 0x%X primero", pc, impDos)
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "DOS") {
		t.Fatalf("tap habilitado: marcas=%q, esperado [DOS] exactamente una vez", m.Mensajes)
	}
	if !onSwitchB93(t, m, swDos) {
		t.Fatal("tap habilitado no toggleó el switch a on")
	}
	if onSwitchB93(t, m, swUno) {
		t.Fatal("el switch deshabilitado toggleó con el tap del vecino")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 1 {
		t.Fatalf("tap habilitado: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	t.Logf("uikit32-taps: deshabilitado sin toggle ni marca; habilitado DOS una vez con delta 1")
}
