package maquina

import (
	"math"
	"testing"
)

// cargarUIKit16B61 ejecuta la decimosexta escena web
// (web/demos/uikit16.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit16B61(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit16")); err != nil {
		t.Fatalf("cargar uikit16: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit16: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraRotB61 localiza la vista objetivo y el rotation de la
// demo (sin fijar nada a mano) y devuelve su IMP registrado.
func estructuraRotB61(t *testing.T, m *Maquina) (vistaObj, recogObj uint32, impRot uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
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
	var recog *PanRecogUI
	for obj, r := range m.HLE.PanRecogs {
		if r.Vista == vistaObj {
			recogObj, recog = obj, r
		}
	}
	if recog == nil {
		t.Fatal("la demo no adjuntó ningún recognizer a la vista")
	}
	if got := m.HLE.Instancias[recogObj]; got != "UIRotationGestureRecognizer" {
		t.Fatalf("clase del recognizer = %q, esperado UIRotationGestureRecognizer", got)
	}
	if !recog.EsRotation {
		t.Fatal("el recognizer de la demo no quedó marcado como rotation (EsRotation=false)")
	}
	if recog.Target != ventana || recog.Accion != "alGirar:" {
		t.Fatalf("recognizer target=0x%X accion=%q, esperado ventana/alGirar:",
			recog.Target, recog.Accion)
	}
	if !containsUint32(vista.Gestos, recogObj) {
		t.Fatalf("vista.Gestos = %v, esperado contener 0x%X", vista.Gestos, recogObj)
	}
	impRot = m.HLE.Metodos["UIWindow"]["alGirar:"]
	if impRot == 0 {
		t.Fatal("el IMP alGirar: no está registrado en UIWindow (target = ventana)")
	}
	return vistaObj, recogObj, impRot
}

// leerRotacionB61 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter rotation (IMP+0x10), devuelve la rotation
// leída DENTRO del callback y drena el resto del IMP.
func leerRotacionB61(t *testing.T, m *Maquina, impRot uint32, fase string) float32 {
	t.Helper()
	if m.Registros.R[15] != impRot {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impRot)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impRot+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impRot+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter rotation (PC=0x%X)", fase, m.Registros.R[15])
	}
	rot := math.Float32frombits(m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return rot
}

func rotCercaB61(t *testing.T, got, esperado float32, fase string) {
	t.Helper()
	if math.Abs(float64(got-esperado)) > toleranciaRotacionB60 {
		t.Fatalf("%s: rotation=%v, esperado %v ±%v", fase, got, esperado, toleranciaRotacionB60)
	}
}

func enviarRotB61(t *testing.T, m *Maquina, indice int, fase string, x, y float32) {
	t.Helper()
	if err := m.EnviarToquePinch(indice, fase, x, y); err != nil {
		t.Fatalf("rotation dedo %d %s (%v,%v): %v", indice, fase, x, y, err)
	}
}

// TestDemoUIKit16B61 ejecuta la decimosexta escena web: la demo
// crea por svc #7 la ventana, la UIView objetivo y un
// UIRotationGestureRecognizer (semántica B60). Tras cargar (sin
// fijar UIActiva: la promoción V5 actúa en el primer toque) y
// enviar la secuencia de dos dedos con la API interna de B58/B60:
//
//	(a) par de dedos dentro de la vista ⇒ began (rotation=0 leído
//	    dentro del IMP vía getter rotation svc #7), moved ⇒
//	    changed con rotation exacta (+π/2 horario en pantalla,
//	    tolerancia declarada 1e-4), ended de un dedo ⇒ ended una
//	    vez y vuelta a possible con ambos dedos liberados, una
//	    marca «ROTACION» por dispatch;
//	(b) control negativo en carga fresca: un solo dedo sobre la
//	    vista no despacha nada ni deja marca.
func TestDemoUIKit16B61(t *testing.T) {
	m := cargarUIKit16B61(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impRot := estructuraRotB61(t, m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes antes de la rotación = %q, esperado ninguno", m.Mensajes)
	}
	t.Logf("uikit16-demo: ventana=0x%X vista=0x%X rotation=0x%X IMP=0x%X",
		ventana, vistaObj, recogObj, impRot)

	// (a) Secuencia de dos dedos.
	enviarRotB61(t, m, 0, "began", 170, 170)
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatal("began del primer dedo no capturó el rotation de la demo")
	}
	if m.Registros.R[15] == impRot {
		t.Fatal("el rotation despachó con un solo dedo")
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado con un dedo = %d, esperado possible(0)", got)
	}

	enviarRotB61(t, m, 1, "began", 270, 170)
	rotCercaB61(t, leerRotacionB61(t, m, impRot, "rotation began"), 0, "rotation began")
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "ROTACION" {
		t.Fatalf("marcas tras began=%q, esperado [ROTACION] por _NSLog", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoBegan {
		t.Fatalf("estado tras began=%d, esperado began(1)", got)
	}
	t.Logf("uikit16-rotation: began con rotation=0 leído dentro del IMP")

	enviarRotB61(t, m, 1, "moved", 170, 270)
	rotCercaB61(t, leerRotacionB61(t, m, impRot, "rotation moved"), float32(math.Pi/2), "rotation moved +90°")
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas tras changed=%q, esperado 2", m.Mensajes)
	}

	enviarRotB61(t, m, 1, "ended", 170, 270)
	if m.Registros.R[15] != impRot {
		t.Fatalf("rotation ended: PC=0x%X, esperado el IMP 0x%X", m.Registros.R[15], impRot)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatal("el IMP de ended no retornó (evento sigue activo)")
	}
	if len(m.Mensajes) != 3 {
		t.Fatalf("marcas tras ended=%q, esperado 3 (began/changed/ended)", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado tras ended=%d, esperado possible(0)", got)
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el tracking sigue activo (ambos dedos debían liberarse)")
	}
	t.Logf("uikit16-rotation: changed +π/2 leído en callback; ended libera ambos dedos")

	// (b) Control negativo: un solo dedo sobre la vista en carga fresca.
	m2 := cargarUIKit16B61(t)
	_, recogObj2, impRot2 := estructuraRotB61(t, m2)
	enviarRotB61(t, m2, 0, "began", 170, 170)
	enviarRotB61(t, m2, 0, "moved", 220, 170)
	if m2.Registros.R[15] == impRot2 || len(m2.Mensajes) != 0 {
		t.Fatalf("un solo dedo despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	enviarRotB61(t, m2, 0, "ended", 220, 170)
	if m2.Registros.R[15] == impRot2 || len(m2.Mensajes) != 0 {
		t.Fatalf("ended de un solo dedo despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	if got := estadoPanB42(t, m2, recogObj2); got != gestoPosible {
		t.Fatalf("estado tras un solo dedo=%d, esperado possible(0)", got)
	}
	if m2.panRecogActivo {
		t.Fatal("tras soltar el único dedo el tracking sigue activo")
	}
	t.Logf("uikit16-rotation-undedo: un solo dedo sin dispatch ni marca")
}
