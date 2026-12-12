package maquina

import (
	"testing"
)

// cargarUIKit26B82 ejecuta la vigesimosexta escena web
// (web/demos/uikit26.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit26B82(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit26")); err != nil {
		t.Fatalf("cargar uikit26: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit26: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraStackB82 localiza el stack de la demo, sus tres
// arranged en orden y la vista de control no añadida como
// arranged (hija de la ventana con su frame intacto).
func estructuraStackB82(t *testing.T, m *Maquina) (stackObj uint32, arranged []uint32, control uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj := range m.HLE.Vistas {
		if m.HLE.Instancias[obj] == "UIStackView" {
			stackObj = obj
		}
	}
	if stackObj == 0 {
		t.Fatal("la demo no creó el UIStackView")
	}
	stack := m.HLE.Vistas[stackObj]
	if stack.Rect != [4]float32{20, 20, 300, 320} || stack.Padre != ventana {
		t.Fatalf("stack rect=%v padre=0x%X, esperado (20,20,300,320) de 0x%X",
			stack.Rect, stack.Padre, ventana)
	}
	arranged = append(arranged, stack.StackArranged...)
	if len(arranged) != 3 {
		t.Fatalf("arranged=%v, esperadas 3 subvistas en orden", arranged)
	}
	esArranged := func(o uint32) bool {
		for _, a := range arranged {
			if a == o {
				return true
			}
		}
		return false
	}
	for obj, v := range m.HLE.Vistas {
		if obj == stackObj || esArranged(obj) || v.Padre != ventana {
			continue
		}
		if m.HLE.Instancias[obj] == "UIView" {
			control = obj
		}
	}
	if control == 0 {
		t.Fatal("sin vista de control no añadida como arranged hija de la ventana")
	}
	return stackObj, arranged, control
}

// TestDemoUIKit26B82 ejecuta la vigesimosexta escena web: la
// demo crea por svc #7 la ventana, un UIStackView (20,20,300,320)
// que fija setAxis:0 y setSpacing:10 desde su propio código, y
// tres subvistas añadidas en orden con addArrangedSubview:
// (B81). Tras cargar (sin fijar UIActiva), el getter frame sret
// de cada subvista real de la demo da los tres subrects exactos
// en orden — (20,20,300,100), (20,130,300,100),
// (20,240,300,100) — y la cuarta vista NO añadida como arranged
// conserva intacto el frame (10,420,100,40) que la demo le fijó.
func TestDemoUIKit26B82(t *testing.T) {
	m := cargarUIKit26B82(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	stackObj, arranged, control := estructuraStackB82(t, m)
	if got := ejeB81(t, m, stackObj); got != 0 {
		t.Fatalf("axis del stack de la demo=%d, esperado 0 fijado por la demo", got)
	}
	if got := spacingB81(t, m, stackObj); got != 10 {
		t.Fatalf("spacing del stack de la demo=%d, esperado 10 fijado por la demo", got)
	}
	t.Logf("uikit26-demo: ventana=0x%X stack=0x%X arranged=%v control=0x%X", ventana, stackObj, arranged, control)

	esperados := [][4]float32{
		{20, 20, 300, 100}, {20, 130, 300, 100}, {20, 240, 300, 100},
	}
	for i, sub := range arranged {
		if got := frameDeB81(t, m, sub); got != esperados[i] {
			t.Fatalf("frame subvista %d (orden de adjunción)=%v, esperado %v exacto", i+1, got, esperados[i])
		}
	}
	if got := frameDeB81(t, m, stackObj); got != [4]float32{20, 20, 300, 320} {
		t.Fatalf("frame del stack=%v, esperado (20,20,300,320) intacto", got)
	}
	if got := frameDeB81(t, m, control); got != [4]float32{10, 420, 100, 40} {
		t.Fatalf("frame del control no-arranged=%v, esperado (10,420,100,40) intacto sin layout", got)
	}
	t.Logf("uikit26-frames: tres subrects exactos en orden por getter frame; control intacto")
}
