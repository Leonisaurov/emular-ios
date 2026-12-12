package maquina

import (
	"testing"
)

// cargarUIKit24B77 ejecuta la vigesimocuarta escena web
// (web/demos/uikit24.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit24B77(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit24")); err != nil {
		t.Fatalf("cargar uikit24: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit24: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraDateB77 localiza los dos UIDatePicker creados por la
// demo por su rect (primero fijado 20,20 y segundo sin fijar
// 20,140; ambos hijos de la ventana).
func estructuraDateB77(t *testing.T, m *Maquina) (primero, segundo uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UIDatePicker" {
			continue
		}
		if v.Padre != ventana {
			t.Fatalf("datepicker 0x%X padre=0x%X, esperado la ventana 0x%X", obj, v.Padre, ventana)
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 100}:
			primero = obj
		case [4]float32{20, 140, 280, 100}:
			segundo = obj
		default:
			t.Fatalf("datepicker 0x%X rect=%v inesperado", obj, v.Rect)
		}
	}
	if primero == 0 || segundo == 0 || primero == segundo {
		t.Fatalf("pickers primero=0x%X segundo=0x%X, esperados dos objetos distintos", primero, segundo)
	}
	return primero, segundo
}

// TestDemoUIKit24B77 ejecuta la vigesimocuarta escena web: la
// demo crea por svc #7 la ventana y DOS UIDatePicker con frame:
// el primero fijado desde la propia demo con
// setDatePickerMode:3 y setCountDownDuration:3600; el segundo SIN
// fijar, en los defectos B76 (modo 0, duración 0) — semántica
// exacta de B76. Sin IMPs ni marcas: la evidencia es el estado
// leído por getters de ambos objetos reales. Tras cargar (sin
// fijar UIActiva): primero == 3/3600 y segundo == 0/0 por
// getters; control negativo: setCountDownDuration:-5 por
// dispatch sobre el primero ⇒ se lee 0 (clamp B76) con el modo
// intacto en 3 y el segundo sin tocar.
func TestDemoUIKit24B77(t *testing.T) {
	m := cargarUIKit24B77(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	primero, segundo := estructuraDateB77(t, m)

	if got := modoB76(t, m, primero); got != 3 {
		t.Fatalf("datePickerMode del primero=%d, esperado 3 fijado por la demo", got)
	}
	if got := duracionB76(t, m, primero); got != 3600 {
		t.Fatalf("countDownDuration del primero=%d, esperado 3600 fijado por la demo", got)
	}
	if got := modoB76(t, m, segundo); got != 0 {
		t.Fatalf("datePickerMode del segundo=%d, esperado 0 (defecto B76 sin fijar)", got)
	}
	if got := duracionB76(t, m, segundo); got != 0 {
		t.Fatalf("countDownDuration del segundo=%d, esperado 0 (defecto B76 sin fijar)", got)
	}
	t.Logf("uikit24-demo: ventana=0x%X primero=0x%X 3/3600 segundo=0x%X 0/0 por la demo",
		ventana, primero, segundo)

	// Control negativo: clamp −5 ⇒ 0 con el modo intacto en 3.
	enviarMensajeHLE(t, m, primero, "setCountDownDuration:", 0xFFFFFFFB, 0, 0) // -5 en r2
	if got := duracionB76(t, m, primero); got != 0 {
		t.Fatalf("duración del primero tras −5=%d, esperado 0 por el clamp B76", got)
	}
	if got := modoB76(t, m, primero); got != 3 {
		t.Fatalf("modo del primero tras el clamp=%d, esperado 3 intacto", got)
	}
	if got := modoB76(t, m, segundo); got != 0 {
		t.Fatalf("modo del segundo tras el clamp ajeno=%d, esperado 0 sin tocar", got)
	}
	if got := duracionB76(t, m, segundo); got != 0 {
		t.Fatalf("duración del segundo tras el clamp ajeno=%d, esperado 0 sin tocar", got)
	}
	t.Logf("uikit24-clamp: -5 leido como 0 en el primero con modo 3 intacto y segundo sin tocar")
}
