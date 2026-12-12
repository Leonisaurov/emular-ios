package maquina

import (
	"testing"
)

// cargarUIKit31B92 ejecuta la trigésima primera escena web
// (web/demos/uikit31.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit31B92(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit31")); err != nil {
		t.Fatalf("cargar uikit31: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit31: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraBotonesB92 localiza los dos botones reales de la
// demo por su rect (disjuntos) y comprueba target/acción.
func estructuraBotonesB92(t *testing.T, m *Maquina) (btnUno, btnDos, impUno, impDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UIButton" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 140, 44}:
			btnUno = obj
		case [4]float32{180, 20, 140, 44}:
			btnDos = obj
		default:
			t.Fatalf("botón 0x%X rect=%v inesperado (esperados (20,20,140,44) y (180,20,140,44))", obj, v.Rect)
		}
	}
	if btnUno == 0 || btnDos == 0 || btnUno == btnDos {
		t.Fatalf("botones uno=0x%X dos=0x%X, esperados dos objetos disjuntos", btnUno, btnDos)
	}
	for _, par := range []struct {
		obj    uint32
		accion string
	}{{btnUno, "uno:"}, {btnDos, "dos:"}} {
		b := m.HLE.Botones[par.obj]
		if b == nil || b.Target != ventana || b.Accion != par.accion {
			t.Fatalf("botón 0x%X modelo=%+v, esperado target ventana acción %q", par.obj, b, par.accion)
		}
	}
	impUno = m.HLE.Metodos["UIWindow"]["uno:"]
	impDos = m.HLE.Metodos["UIWindow"]["dos:"]
	if impUno == 0 || impDos == 0 || impUno == impDos {
		t.Fatalf("IMPs uno=0x%X dos=0x%X, esperados registrados y distintos", impUno, impDos)
	}
	return btnUno, btnDos, impUno, impDos
}

// TestDemoUIKit31B92 ejecuta la trigésima primera escena web:
// la demo crea por svc #7 la ventana y dos UIButton disjuntos
// (20,20,140,44) y (180,20,140,44) con addTarget:action: a la
// ventana (IMPs «UNO»/«DOS»), y DESHABILITA el primero con
// setEnabled:0 desde su propio código (B91). Tras cargar (sin
// fijar UIActiva: la promoción V5 actúa en el primer toque):
// isEnabled por getter = false/true en los objetos reales;
// (a) tap completo en el deshabilitado (centro 90,42) ⇒ sin
// marca de su IMP, con la cadena normal observable
// (`ToquesEntregados` crece); (b) tap en el habilitado (250,42)
// ⇒ su marca exactamente una vez (delta EventosBucle == 1).
func TestDemoUIKit31B92(t *testing.T) {
	m := cargarUIKit31B92(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	btnUno, btnDos, impUno, impDos := estructuraBotonesB92(t, m)
	if habilitadoBotonB91(t, m, btnUno) {
		t.Fatal("isEnabled del primer botón=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoBotonB91(t, m, btnDos) {
		t.Fatal("isEnabled del segundo botón=false, esperado true por defecto (valor cero)")
	}
	t.Logf("uikit31-demo: ventana=0x%X uno=0x%X@0x%X off dos=0x%X@0x%X on",
		ventana, btnUno, impUno, btnDos, impDos)

	// (a) Botón deshabilitado: sin marca, cadena normal observable.
	entregados0 := m.ToquesEntregados
	enviarPanB27(t, m, "began", 90, 42)
	enviarPanB27(t, m, "ended", 90, 42)
	if pc := m.Registros.R[15]; pc == impUno || pc == impDos {
		t.Fatalf("tap deshabilitado despachó: PC=0x%X, esperado ningún IMP de botón", pc)
	}
	drenarEventoRealB80(t, m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("tap deshabilitado dejó marcas=%q, esperado ninguna", m.Mensajes)
	}
	if got := m.ToquesEntregados; got <= entregados0 {
		t.Fatalf("cadena normal: ToquesEntregados=%d, esperado > %d (el tap siguió su camino)", got, entregados0)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// (b) Botón habilitado: su marca exactamente una vez.
	eventosAntes := m.HLE.EventosBucle
	enviarPanB27(t, m, "began", 250, 42)
	enviarPanB27(t, m, "ended", 250, 42)
	if pc := m.Registros.R[15]; pc != impDos {
		t.Fatalf("tap habilitado: PC=0x%X, esperado IMP Dos 0x%X primero", pc, impDos)
	}
	drenarEventoRealB80(t, m)
	if !marcasIgualesB80(m, "DOS") {
		t.Fatalf("tap habilitado: marcas=%q, esperado [DOS] exactamente una vez", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventosAntes; delta != 1 {
		t.Fatalf("tap habilitado: delta EventosBucle=%d, esperado exactamente 1", delta)
	}
	t.Logf("uikit31-taps: deshabilitado sin marca; habilitado DOS una vez con delta 1")
}
