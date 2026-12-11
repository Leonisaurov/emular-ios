package maquina

import (
	"math"
	"testing"
)

// cargarUIKit7B44 ejecuta la séptima escena web (web/demos/uikit7.json,
// generada por cmd/genbin) por la MISMA vía de carga que la web
// (loader JSON -> Ejecutar), sin montar HLE a mano.
func cargarUIKit7B44(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit7")); err != nil {
		t.Fatalf("cargar uikit7: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit7: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// TestDemoUIKit7B44 (B44): la demo crea por svc #7 la ventana, la
// UIView objetivo y un UIPanGestureRecognizer con
// initWithTarget:action: (target = la ventana, acción alMover:) y
// addGestureRecognizer: sobre la vista. Tras cargar+ejecutar, el
// test envía began→moved→moved→ended con las primitivas B27/B42 y
// asevera began/changed/changed/ended con las translations exactas
// leídas DESDE el callback: el IMP real de la demo llama a
// translationInView: vía svc #7 durante su ejecución y el test lee
// r0/r1 en el instante en que el getter retorna, dentro del IMP
// (PC = IMP+0x10: mov r0,r2 + movw/movt r1 + svc #7; método de la
// condición 2 de B42). El resto del IMP deja la marca «PAN» vía
// _NSLog (como B43) y retorna. Ended suelto sin began en carga
// fresca: sin dispatch (control negativo).
func TestDemoUIKit7B44(t *testing.T) {
	m := cargarUIKit7B44(t)

	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	// La demo no fija UIActiva/VistaObjeto: los promueve el primer
	// toque (ruta V5), igual que en la escena 1.
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// Vista objetivo creada por la demo.
	var vistaObj uint32
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIView" {
			vistaObj = obj
		}
	}
	if vistaObj == 0 {
		t.Fatal("la demo no creó la UIView objetivo")
	}
	vista := m.HLE.Vistas[vistaObj]
	if vista.Rect != [4]float32{20, 20, 280, 280} || vista.Padre != ventana {
		t.Fatalf("vista objetivo rect=%v padre=0x%X, esperado (20,20,280,280) de 0x%X",
			vista.Rect, vista.Padre, ventana)
	}

	// Recognizer creado y adjunto por la demo (initWithTarget:action:
	// + addGestureRecognizer: vía svc #7).
	var recogObj uint32
	var recog *PanRecogUI
	for obj, r := range m.HLE.PanRecogs {
		if r.Vista == vistaObj {
			recogObj, recog = obj, r
		}
	}
	if recog == nil {
		t.Fatal("la demo no adjuntó ningún UIPanGestureRecognizer a la vista")
	}
	if got := m.HLE.Instancias[recogObj]; got != "UIPanGestureRecognizer" {
		t.Fatalf("clase del recognizer = %q", got)
	}
	if recog.Target != ventana || recog.Accion != "alMover:" || recog.Estado != gestoPosible {
		t.Fatalf("recognizer target=0x%X accion=%q estado=%d, esperado ventana/alMover:/possible",
			recog.Target, recog.Accion, recog.Estado)
	}
	if !containsUint32(vista.Gestos, recogObj) {
		t.Fatalf("vista.Gestos = %v, esperado contener 0x%X", vista.Gestos, recogObj)
	}
	impPan := m.HLE.Metodos["UIWindow"]["alMover:"]
	if impPan == 0 {
		t.Fatal("el IMP alMover: no está registrado en UIWindow (target = ventana)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes antes de la secuencia = %q, esperado ninguno", m.Mensajes)
	}
	t.Logf("uikit7-demo: ventana=0x%X vista=0x%X recognizer=0x%X IMP=0x%X",
		ventana, vistaObj, recogObj, impPan)

	// fase envía una fase del gesto y asevera el dispatch al IMP
	// real con la translation leída DENTRO del callback.
	marcas := 0
	fase := func(nombre string, x, y, expX, expY float32, estadoEsperado int) {
		t.Helper()
		enviarPanB27(t, m, nombre, x, y)
		if m.Registros.R[15] != impPan {
			t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", nombre, m.Registros.R[15], impPan)
		}
		// Dentro del IMP: avanzar hasta justo tras el svc #7 del
		// getter (IMP+0x10); ahí r0/r1 son dx/dy que el callback
		// acaba de leer.
		for i := 0; i < 40 && m.Registros.R[15] != impPan+0x10; i++ {
			_ = m.Ejecutar(1)
		}
		if m.Registros.R[15] != impPan+0x10 {
			t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", nombre, m.Registros.R[15])
		}
		gotX := math.Float32frombits(m.Registros.R[0])
		gotY := math.Float32frombits(m.Registros.R[1])
		// Drenar el resto del IMP (_NSLog «PAN» + bx lr al fin de evento).
		for i := 0; i < 60 && m.EventoActivo; i++ {
			_ = m.Ejecutar(1)
		}
		if m.EventoActivo {
			t.Fatalf("%s: el IMP no retornó (evento sigue activo)", nombre)
		}
		if gotX != expX || gotY != expY {
			t.Fatalf("%s: translation leída en el callback=(%v,%v), esperado (%v,%v)",
				nombre, gotX, gotY, expX, expY)
		}
		marcas++
		if len(m.Mensajes) != marcas {
			t.Fatalf("%s: marcas=%q, esperado %d «PAN»", nombre, m.Mensajes, marcas)
		}
		for _, msg := range m.Mensajes {
			if msg != "PAN" {
				t.Fatalf("%s: marca inesperada %q", nombre, msg)
			}
		}
		if got := estadoPanB42(t, m, recogObj); got != estadoEsperado {
			t.Fatalf("%s: estado tras la fase = %d, esperado %d", nombre, got, estadoEsperado)
		}
		t.Logf("uikit7-pan: %s en (%v,%v) leído en callback (%v,%v) estado=%d",
			nombre, x, y, gotX, gotY, estadoEsperado)
	}

	fase("began", 120, 140, 0, 0, gestoBegan)
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	fase("moved", 150, 160, 30, 20, gestoChanged)
	fase("moved", 140, 180, 20, 40, gestoChanged)
	fase("ended", 110, 100, -10, -40, gestoPosible)
	if m.panRecogActivo {
		t.Fatal("tras ended el gesto sigue activo")
	}

	// Control negativo: en una carga fresca, un ended suelto sin
	// began no despacha (ni PC del IMP ni marca).
	m2 := cargarUIKit7B44(t)
	impPan2 := m2.HLE.Metodos["UIWindow"]["alMover:"]
	enviarPanB27(t, m2, "ended", 150, 160)
	if m2.Registros.R[15] == impPan2 {
		t.Fatal("ended suelto sin began disparó el callback del pan")
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("ended suelto dejó marca: %q", m2.Mensajes)
	}
	if m2.panRecogActivo {
		t.Fatal("ended suelto activó el gesto")
	}
	for _, r := range m2.HLE.PanRecogs {
		if r.Estado != gestoPosible {
			t.Fatalf("ended suelto cambió el estado a %d", r.Estado)
		}
	}
	t.Logf("uikit7-pan-negativo: ended suelto sin began no despacha")
}
