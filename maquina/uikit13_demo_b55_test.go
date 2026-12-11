package maquina

import (
	"math"
	"testing"
)

// leerCallbackB55 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter (IMP+0x10), devuelve R0/R1 de ese instante y
// drena el resto del IMP (marca _NSLog + retorno).
func leerCallbackB55(t *testing.T, m *Maquina, imp uint32, fase string) (uint32, uint32) {
	t.Helper()
	if m.Registros.R[15] != imp {
		t.Fatalf("%s: PC=0x%X, esperado su IMP 0x%X", fase, m.Registros.R[15], imp)
	}
	for i := 0; i < 40 && m.Registros.R[15] != imp+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != imp+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", fase, m.Registros.R[15])
	}
	r0, r1 := m.Registros.R[0], m.Registros.R[1]
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return r0, r1
}

// drenarB55 ejecuta el IMP ya despachado hasta su retorno.
func drenarB55(t *testing.T, m *Maquina, imp uint32, fase string) {
	t.Helper()
	if m.Registros.R[15] != imp {
		t.Fatalf("%s: PC=0x%X, esperado su IMP 0x%X", fase, m.Registros.R[15], imp)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
}

func mensajesIgualesB55(t *testing.T, m *Maquina, esperado ...string) {
	t.Helper()
	if len(m.Mensajes) != len(esperado) {
		t.Fatalf("marcas=%q, esperado %q", m.Mensajes, esperado)
	}
	for i := range esperado {
		if m.Mensajes[i] != esperado[i] {
			t.Fatalf("marcas=%q, esperado %q", m.Mensajes, esperado)
		}
	}
}

// TestDemoUIKit13B55 ejecuta la decimotercera escena web
// (web/demos/uikit13.json): ventana + CUATRO vistas disjuntas, cada
// una con su recognizer (pan/tap/long-press/swipe Right) creado por
// el código de la demo. Sin fijar UIActiva (la promoción V5 actúa en
// el primer toque). Envía las cuatro secuencias sobre sus vistas y
// asevera que cada gesto despacha SOLO a su recognizer: PC de su IMP,
// valor leído dentro del callback y secuencia exacta de marcas
// _NSLog [PAN PAN PAN TAP LP LP SWIPE] (ningún gesto ajeno despacha
// a otro recognizer de la escena).
func TestDemoUIKit13B55(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit13")); err != nil {
		t.Fatalf("cargar uikit13: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit13: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// Vistas por rect y recognizer adjunto a cada una.
	rects := map[string][4]float32{
		"pan":   {20, 20, 130, 100},
		"tap":   {170, 20, 130, 100},
		"lp":    {20, 140, 130, 100},
		"swipe": {170, 140, 130, 100},
	}
	vistaPorRect := map[[4]float32]uint32{}
	for _, v := range m.HLE.InstantaneaVistas().Vistas {
		if v.Clase == "UIView" {
			vistaPorRect[v.Rect] = v.Objeto
		}
	}
	if len(vistaPorRect) != 4 {
		t.Fatalf("vistas objetivo creadas=%v, esperadas 4 disjuntas", vistaPorRect)
	}
	recogPorVista := map[uint32]*PanRecogUI{}
	for obj, r := range m.HLE.PanRecogs {
		recogPorVista[r.Vista] = r
		_ = obj
	}
	if len(recogPorVista) != 4 {
		t.Fatalf("recognizers adjuntos=%d, esperados 4 (uno por vista)", len(recogPorVista))
	}
	recogDe := func(nombre string) (*PanRecogUI, uint32) {
		vistaObj, ok := vistaPorRect[rects[nombre]]
		if !ok {
			t.Fatalf("no existe la vista %s con rect %v", nombre, rects[nombre])
		}
		recog := recogPorVista[vistaObj]
		if recog == nil {
			t.Fatalf("la vista %s no tiene recognizer adjunto", nombre)
		}
		if recog.Target != ventana {
			t.Fatalf("%s: target=0x%X, esperado la ventana 0x%X creada por la demo", nombre, recog.Target, ventana)
		}
		return recog, vistaObj
	}
	recogPan, _ := recogDe("pan")
	recogTap, _ := recogDe("tap")
	recogLP, _ := recogDe("lp")
	recogSwipe, _ := recogDe("swipe")
	if recogPan.EsTap || recogPan.EsLongPress || recogPan.EsSwipe || recogPan.Accion != "alMover:" {
		t.Fatalf("recognizer vista1 = %+v, esperado pan alMover:", recogPan)
	}
	if !recogTap.EsTap || recogTap.Accion != "alTocar:" {
		t.Fatalf("recognizer vista2 = %+v, esperado tap alTocar:", recogTap)
	}
	if !recogLP.EsLongPress || recogLP.Accion != "alPresionar:" {
		t.Fatalf("recognizer vista3 = %+v, esperado long-press alPresionar:", recogLP)
	}
	if !recogSwipe.EsSwipe || recogSwipe.Accion != "alDeslizar:" || recogSwipe.Direcciones != swipeDirRight {
		t.Fatalf("recognizer vista4 = %+v, esperado swipe Right alDeslizar:", recogSwipe)
	}
	impPan := m.HLE.Metodos["UIWindow"]["alMover:"]
	impTap := m.HLE.Metodos["UIWindow"]["alTocar:"]
	impLP := m.HLE.Metodos["UIWindow"]["alPresionar:"]
	impSwipe := m.HLE.Metodos["UIWindow"]["alDeslizar:"]
	if impPan == 0 || impTap == 0 || impLP == 0 || impSwipe == 0 {
		t.Fatalf("IMPs registrados: pan=0x%X tap=0x%X lp=0x%X swipe=0x%X", impPan, impTap, impLP, impSwipe)
	}
	if impPan == impTap || impPan == impLP || impPan == impSwipe || impTap == impLP || impTap == impSwipe || impLP == impSwipe {
		t.Fatal("los IMPs de los recognizers no son distinguibles")
	}
	t.Logf("uikit13-demo: 4 vistas disjuntas con pan/tap/lp/swipe adjuntos IMPs 0x%X/0x%X/0x%X/0x%X",
		impPan, impTap, impLP, impSwipe)

	// --- Vista 1: pan began/moved/ended con translation en callback.
	enviarPanB27(t, m, "began", 85, 70)
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X", m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	r0, r1 := leerCallbackB55(t, m, impPan, "pan began")
	if dx, dy := math.Float32frombits(r0), math.Float32frombits(r1); dx != 0 || dy != 0 {
		t.Fatalf("pan began: translation en callback=(%v,%v), esperado (0,0)", dx, dy)
	}
	enviarPanB27(t, m, "moved", 115, 90)
	r0, r1 = leerCallbackB55(t, m, impPan, "pan moved")
	if dx, dy := math.Float32frombits(r0), math.Float32frombits(r1); dx != 30 || dy != 20 {
		t.Fatalf("pan moved: translation en callback=(%v,%v), esperado (30,20)", dx, dy)
	}
	enviarPanB27(t, m, "ended", 115, 90)
	drenarB55(t, m, impPan, "pan ended")
	mensajesIgualesB55(t, m, "PAN", "PAN", "PAN")
	for _, otro := range []struct {
		nombre string
		obj    uint32
	}{{"tap", recogTap.Objeto}, {"lp", recogLP.Objeto}, {"swipe", recogSwipe.Objeto}} {
		if got := estadoPanB42(t, m, otro.obj); got != gestoPosible {
			t.Fatalf("tras la secuencia del pan, %s participó: estado=%d, esperado possible(0)", otro.nombre, got)
		}
	}
	t.Logf("uikit13-pan: began(0,0)->moved(30,20)->ended solo despacha al pan")

	// --- Vista 2: tap limpio reconocido una vez.
	enviarPanB27(t, m, "began", 235, 70)
	if m.panRecogObj != recogTap.Objeto || m.Registros.R[15] == impTap {
		t.Fatalf("tap began: track=0x%X PC=0x%X, esperado tracking del tap sin dispatch",
			m.panRecogObj, m.Registros.R[15])
	}
	enviarPanB27(t, m, "ended", 236, 71)
	r0, _ = leerCallbackB55(t, m, impTap, "tap ended")
	if int(r0) != gestoRecognized {
		t.Fatalf("tap: estado leído en callback=%d, esperado recognized(3)", int(r0))
	}
	mensajesIgualesB55(t, m, "PAN", "PAN", "PAN", "TAP")
	if got := estadoPanB42(t, m, recogPan.Objeto); got != gestoPosible {
		t.Fatalf("tras el tap, el pan participó: estado=%d", got)
	}
	if got := estadoPanB42(t, m, recogLP.Objeto); got != gestoPosible {
		t.Fatalf("tras el tap, el long-press participó: estado=%d", got)
	}
	if got := estadoPanB42(t, m, recogSwipe.Objeto); got != gestoPosible {
		t.Fatalf("tras el tap, el swipe participó: estado=%d", got)
	}
	t.Logf("uikit13-tap: limpio reconocido una vez (3 en callback); los demás no participan")

	// --- Vista 3: long-press tras ≥100 pasos (arnés B47).
	enviarPanB27(t, m, "began", 85, 190)
	if m.panRecogObj != recogLP.Objeto || m.Registros.R[15] == impLP {
		t.Fatalf("lp began: track=0x%X PC=0x%X, esperado tracking sin dispatch", m.panRecogObj, m.Registros.R[15])
	}
	avanzarPasosB47(m, 120)
	enviarPanB27(t, m, "moved", 88, 193)
	r0, _ = leerCallbackB55(t, m, impLP, "lp reconocimiento")
	if int(r0) != gestoBegan {
		t.Fatalf("lp: estado en callback=%d, esperado began(1)", int(r0))
	}
	enviarPanB27(t, m, "ended", 88, 193)
	drenarB55(t, m, impLP, "lp ended")
	mensajesIgualesB55(t, m, "PAN", "PAN", "PAN", "TAP", "LP", "LP")
	if got := estadoPanB42(t, m, recogLP.Objeto); got != gestoPosible {
		t.Fatalf("lp: estado tras ended=%d, esperado possible(0)", got)
	}
	// Ajenos tras el LP: pan y swipe en possible; el tap permanece
	// en recognized por la persistencia DECLARADA de B45 (queda
	// recognized hasta su siguiente began, que lo rearma) — no es
	// participación en este gesto: no hubo dispatch suyo (marcas).
	for _, otro := range []struct {
		nombre   string
		obj      uint32
		esperado int
	}{{"pan", recogPan.Objeto, gestoPosible}, {"tap", recogTap.Objeto, gestoRecognized}, {"swipe", recogSwipe.Objeto, gestoPosible}} {
		if got := estadoPanB42(t, m, otro.obj); got != otro.esperado {
			t.Fatalf("tras la secuencia del lp, %s: estado=%d, esperado %d", otro.nombre, got, otro.esperado)
		}
	}
	t.Logf("uikit13-lp: began tras 120>=100 pasos (1 en callback) y ended; solo el lp")

	// --- Vista 4: swipe Right al cruzar el umbral.
	enviarPanB27(t, m, "began", 235, 190)
	if m.panRecogObj != recogSwipe.Objeto || m.Registros.R[15] == impSwipe {
		t.Fatalf("swipe began: track=0x%X PC=0x%X, esperado tracking sin dispatch", m.panRecogObj, m.Registros.R[15])
	}
	enviarPanB27(t, m, "moved", 270, 192)
	r0, _ = leerCallbackB55(t, m, impSwipe, "swipe reconocimiento")
	if int(r0) != gestoRecognized {
		t.Fatalf("swipe: estado en callback=%d, esperado recognized(3)", int(r0))
	}
	enviarPanB27(t, m, "ended", 270, 192)
	mensajesIgualesB55(t, m, "PAN", "PAN", "PAN", "TAP", "LP", "LP", "SWIPE")
	if got := estadoPanB42(t, m, recogSwipe.Objeto); got != gestoPosible {
		t.Fatalf("swipe: estado tras ended=%d, esperado possible(0)", got)
	}
	// Ajenos tras el swipe: pan y lp en possible; el tap sigue en
	// recognized por la misma persistencia B45 (sin began suyo
	// desde su reconocimiento).
	for _, otro := range []struct {
		nombre   string
		obj      uint32
		esperado int
	}{{"pan", recogPan.Objeto, gestoPosible}, {"tap", recogTap.Objeto, gestoRecognized}, {"lp", recogLP.Objeto, gestoPosible}} {
		if got := estadoPanB42(t, m, otro.obj); got != otro.esperado {
			t.Fatalf("tras la secuencia del swipe, %s: estado=%d, esperado %d", otro.nombre, got, otro.esperado)
		}
	}
	if m.panRecogActivo {
		t.Fatal("tras la secuencia del swipe el tracking sigue activo")
	}
	t.Logf("uikit13-swipe: Right +35/+2 reconocido (3 en callback); secuencia exacta sin cruces")
}
