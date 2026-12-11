package maquina

import (
	"math"
	"testing"
)

// cargarUIKit15B59 ejecuta la decimoquinta escena web
// (web/demos/uikit15.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit15B59(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit15")); err != nil {
		t.Fatalf("cargar uikit15: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit15: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraPinchB59 localiza la vista objetivo y el pinch de la
// demo (sin fijar nada a mano) y devuelve su IMP registrado.
func estructuraPinchB59(t *testing.T, m *Maquina) (vistaObj, recogObj uint32, impPinch uint32) {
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
	if got := m.HLE.Instancias[recogObj]; got != "UIPinchGestureRecognizer" {
		t.Fatalf("clase del recognizer = %q, esperado UIPinchGestureRecognizer", got)
	}
	if !recog.EsPinch {
		t.Fatal("el recognizer de la demo no quedó marcado como pinch (EsPinch=false)")
	}
	if recog.Target != ventana || recog.Accion != "alPellizcar:" {
		t.Fatalf("recognizer target=0x%X accion=%q, esperado ventana/alPellizcar:",
			recog.Target, recog.Accion)
	}
	if !containsUint32(vista.Gestos, recogObj) {
		t.Fatalf("vista.Gestos = %v, esperado contener 0x%X", vista.Gestos, recogObj)
	}
	impPinch = m.HLE.Metodos["UIWindow"]["alPellizcar:"]
	if impPinch == 0 {
		t.Fatal("el IMP alPellizcar: no está registrado en UIWindow (target = ventana)")
	}
	return vistaObj, recogObj, impPinch
}

// leerEscalaB59 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter scale (IMP+0x10), devuelve el scale leído
// DENTRO del callback y drena el resto del IMP.
func leerEscalaB59(t *testing.T, m *Maquina, impPinch uint32, fase string) float32 {
	t.Helper()
	if m.Registros.R[15] != impPinch {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impPinch)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impPinch+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impPinch+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter scale (PC=0x%X)", fase, m.Registros.R[15])
	}
	escala := math.Float32frombits(m.Registros.R[0])
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return escala
}

func enviarPinchB59(t *testing.T, m *Maquina, indice int, fase string, x, y float32) {
	t.Helper()
	if err := m.EnviarToquePinch(indice, fase, x, y); err != nil {
		t.Fatalf("pinch dedo %d %s (%v,%v): %v", indice, fase, x, y, err)
	}
}

// TestDemoUIKit15B59 ejecuta la decimoquinta escena web: la demo
// crea por svc #7 la ventana, la UIView objetivo y un
// UIPinchGestureRecognizer (semántica B58). Tras cargar (sin fijar
// UIActiva: la promoción V5 actúa en el primer toque) y enviar la
// secuencia de dos dedos con la API interna de pinch de B58:
//
//	(a) par de dedos dentro de la vista ⇒ began (scale=1 leído
//	    dentro del IMP vía getter scale svc #7), moved de un dedo
//	    ⇒ changed con scale exacto (100→150 = 1,5), ended de un
//	    dedo ⇒ ended una vez y vuelta a possible con ambos dedos
//	    liberados, una marca «PINCH» por dispatch;
//	(b) control negativo en carga fresca: un solo dedo sobre la
//	    vista no despacha nada (ni began ni marca).
func TestDemoUIKit15B59(t *testing.T) {
	m := cargarUIKit15B59(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, impPinch := estructuraPinchB59(t, m)
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes antes del pinch = %q, esperado ninguno", m.Mensajes)
	}
	t.Logf("uikit15-demo: ventana=0x%X vista=0x%X pinch=0x%X IMP=0x%X",
		ventana, vistaObj, recogObj, impPinch)

	// (a) Secuencia de dos dedos.
	enviarPinchB59(t, m, 0, "began", 120, 140)
	if !m.panRecogActivo || m.panRecogObj != recogObj {
		t.Fatal("began del primer dedo no capturó el pinch de la demo")
	}
	if m.Registros.R[15] == impPinch {
		t.Fatal("el pinch despachó con un solo dedo")
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado con un dedo = %d, esperado possible(0)", got)
	}

	enviarPinchB59(t, m, 1, "began", 220, 140)
	if got := leerEscalaB59(t, m, impPinch, "pinch began"); got != 1 {
		t.Fatalf("scale en began = %v, esperado 1 (distancia 100 inicial)", got)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "PINCH" {
		t.Fatalf("marcas tras began=%q, esperado [PINCH] por _NSLog", m.Mensajes)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoBegan {
		t.Fatalf("estado tras began=%d, esperado began(1)", got)
	}
	t.Logf("uikit15-pinch: began con scale=1 leído dentro del IMP")

	enviarPinchB59(t, m, 1, "moved", 270, 140)
	if got := leerEscalaB59(t, m, impPinch, "pinch moved"); got != 1.5 {
		t.Fatalf("scale tras moved = %v, esperado 1,5 (150/100)", got)
	}
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas tras changed=%q, esperado 2", m.Mensajes)
	}

	enviarPinchB59(t, m, 1, "ended", 270, 140)
	if m.Registros.R[15] != impPinch {
		t.Fatalf("pinch ended: PC=0x%X, esperado el IMP 0x%X", m.Registros.R[15], impPinch)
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
	t.Logf("uikit15-pinch: changed scale=1,5 leído en callback; ended libera ambos dedos")

	// (b) Control negativo: un solo dedo sobre la vista en carga fresca.
	m2 := cargarUIKit15B59(t)
	_, recogObj2, impPinch2 := estructuraPinchB59(t, m2)
	enviarPinchB59(t, m2, 0, "began", 120, 140)
	enviarPinchB59(t, m2, 0, "moved", 170, 140)
	if m2.Registros.R[15] == impPinch2 || len(m2.Mensajes) != 0 {
		t.Fatalf("un solo dedo despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	enviarPinchB59(t, m2, 0, "ended", 170, 140)
	if m2.Registros.R[15] == impPinch2 || len(m2.Mensajes) != 0 {
		t.Fatalf("ended de un solo dedo despachó: PC=0x%X mensajes=%q", m2.Registros.R[15], m2.Mensajes)
	}
	if got := estadoPanB42(t, m2, recogObj2); got != gestoPosible {
		t.Fatalf("estado tras un solo dedo=%d, esperado possible(0)", got)
	}
	if m2.panRecogActivo {
		t.Fatal("tras soltar el único dedo el tracking sigue activo")
	}
	t.Logf("uikit15-pinch-undedo: un solo dedo sin dispatch ni marca")
}
