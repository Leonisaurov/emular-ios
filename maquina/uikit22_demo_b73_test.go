package maquina

import (
	"testing"
)

// cargarUIKit22B73 ejecuta la vigesimosegunda escena web
// (web/demos/uikit22.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit22B73(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit22")); err != nil {
		t.Fatalf("cargar uikit22: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit22: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraViewB73 localiza la vista objetivo, el pan adjunto a
// ella y el segundo pan SIN adjuntar creados por la demo.
func estructuraViewB73(t *testing.T, m *Maquina) (vistaObj, adjunto, suelto uint32, impPan uint32) {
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
	for obj, r := range m.HLE.PanRecogs {
		if r.Vista == vistaObj {
			adjunto = obj
		}
		if r.Vista == 0 && r.Target == ventana {
			suelto = obj
		}
	}
	if adjunto == 0 {
		t.Fatal("la demo no adjuntó ningún recognizer a la vista")
	}
	if suelto == 0 || suelto == adjunto {
		t.Fatalf("segundo recognizer sin adjuntar=%#x (adjunto=%#x), esperado otro objeto con view 0", suelto, adjunto)
	}
	if got := m.HLE.Instancias[adjunto]; got != "UIPanGestureRecognizer" {
		t.Fatalf("clase del recognizer adjunto = %q, esperado UIPanGestureRecognizer", got)
	}
	impPan = m.HLE.Metodos["UIWindow"]["alMover:"]
	if impPan == 0 {
		t.Fatal("el IMP alMover: no está registrado en UIWindow (target = ventana)")
	}
	return vistaObj, adjunto, suelto, impPan
}

func viewDeB73(t *testing.T, m *Maquina, recogObj uint32) uint32 {
	t.Helper()
	enviarMensajeHLE(t, m, recogObj, "view", 0, 0, 0)
	return m.Registros.R[0]
}

// leerViewB73 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter view (IMP+0x10), devuelve el view leído
// DENTRO del callback y drena el resto del IMP (comparación en
// ARM contra la palabra de la demo y marca si coinciden).
func leerViewB73(t *testing.T, m *Maquina, impPan uint32, fase string) uint32 {
	t.Helper()
	if m.Registros.R[15] != impPan {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impPan)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impPan+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impPan+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter view (PC=0x%X)", fase, m.Registros.R[15])
	}
	view := m.Registros.R[0]
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return view
}

// TestDemoUIKit22B73 ejecuta la vigesimosegunda escena web: la
// demo crea por svc #7 la ventana, una UIView objetivo (cuya
// identidad guarda en una palabra de datos propia), un
// UIPanGestureRecognizer adjunto a ella y un SEGUNDO pan sin
// adjuntar (semántica B72). El IMP lee `[recognizer view]` vía
// svc #7 durante el callback y solo marca «VISTA» si coincide con
// la palabra guardada por la demo. Tras cargar (sin fijar
// UIActiva: la promoción V5 actúa en el primer toque):
//
//	(a) gesto de pan sobre la vista ⇒ began/moved/ended despachan
//	    al IMP con view==vista de la demo leído DENTRO del callback
//	    y marca «VISTA» por dispatch; el getter view desde el test
//	    devuelve esa misma identidad exacta;
//	(b) control negativo en carga fresca: el segundo recognizer
//	    sin adjuntar devuelve view==0 por getter y ningún gesto lo
//	    despacha (estado possible tras la secuencia completa).
func TestDemoUIKit22B73(t *testing.T) {
	m := cargarUIKit22B73(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	vistaObj, recogObj, _, impPan := estructuraViewB73(t, m)
	if got := viewDeB73(t, m, recogObj); got != vistaObj {
		t.Fatalf("getter view del adjunto=%#x, esperado la vista %#x exacta", got, vistaObj)
	}
	if got := viewDeB73(t, m, 0); got != 0 {
		t.Fatalf("getter view de objeto ajeno=%#x, esperado 0", got)
	}
	t.Logf("uikit22-demo: ventana=0x%X vista=0x%X pan=0x%X IMP=0x%X view=vista exacta",
		ventana, vistaObj, recogObj, impPan)

	// (a) Secuencia de pan sobre la vista.
	enviarPanB27(t, m, "began", 120, 140)
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if got := leerViewB73(t, m, impPan, "pan began"); got != vistaObj {
		t.Fatalf("pan began: view en callback=%#x, esperado la vista de la demo %#x", got, vistaObj)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "VISTA" {
		t.Fatalf("marcas tras began=%q, esperado [VISTA] (el IMP solo marca si view coincide)", m.Mensajes)
	}
	enviarPanB27(t, m, "moved", 160, 160)
	if got := leerViewB73(t, m, impPan, "pan moved"); got != vistaObj {
		t.Fatalf("pan moved: view en callback=%#x, esperado %#x", got, vistaObj)
	}
	enviarPanB27(t, m, "ended", 160, 160)
	if m.Registros.R[15] != impPan {
		t.Fatalf("pan ended: PC=0x%X, esperado el IMP", m.Registros.R[15])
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
	if got := viewDeB73(t, m, recogObj); got != vistaObj {
		t.Fatalf("getter view tras el gesto=%#x, esperado %#x estable", got, vistaObj)
	}
	t.Logf("uikit22-view: began/moved leen view==vista dentro del IMP y marcan VISTA")

	// (b) Control negativo en carga fresca: el segundo recognizer
	// sin adjuntar devuelve view==0 y ningún gesto lo despacha.
	m2 := cargarUIKit22B73(t)
	_, adjunto2, suelto2, _ := estructuraViewB73(t, m2)
	if got := viewDeB73(t, m2, suelto2); got != 0 {
		t.Fatalf("view del recognizer sin adjuntar=%#x, esperado 0", got)
	}
	enviarPanB27(t, m2, "began", 120, 140)
	enviarPanB27(t, m2, "moved", 160, 160)
	enviarPanB27(t, m2, "ended", 160, 160)
	if got := estadoPanB42(t, m2, suelto2); got != gestoPosible {
		t.Fatalf("el recognizer sin adjuntar participó: estado=%d, esperado possible(0)", got)
	}
	if got := viewDeB73(t, m2, suelto2); got != 0 {
		t.Fatalf("view del sin adjuntar tras el gesto=%#x, esperado 0", got)
	}
	if got := viewDeB73(t, m2, adjunto2); got != m2.HLE.PanRecogs[adjunto2].Vista {
		t.Fatalf("getter view del adjunto en fresca=%#x incoherente con el registro", got)
	}
	t.Logf("uikit22-sinadjuntar: view=0 por getter y ningún gesto lo despacha")
}

// TestDemoUIKit22MismatchB73 (condición del crítico B73, vía 1
// preferida): el control negativo de arriba nunca entra en el IMP,
// así que no falsifica un IMP que marcara siempre. Aquí se invoca
// la acción alMover: ENTRANDO DE VERDAD en el IMP real por la vía
// habitual del dispatcher (iniciarEvento4, la misma que usa
// despacharPanRecog) pasando como sender (r2) un recognizer cuyo
// view NO coincide con la palabra guardada por la demo:
//   - el segundo recognizer SIN adjuntar (view=0): el IMP lee
//     view=0 tras el getter, compara contra la vista guardada
//     (≠0), el beq no salta y NO deja marca «VISTA»;
//   - simétrico: un recognizer adjunto a OTRA vista creada por
//     dispatch desde el test (view=vistaB ≠ guardada): tampoco marca.
//
// Si el beq se volviera incondicional, ambos casos dejarían marca
// y el test caería (la aserción es ausencia de marca tras entrar
// de verdad en el IMP, con el PC del IMP alcanzado aseverado).
func TestDemoUIKit22MismatchB73(t *testing.T) {
	m := cargarUIKit22B73(t)
	ventana := m.HLE.Ventana
	_, _, suelto, impPan := estructuraViewB73(t, m)
	if suelto == 0 {
		t.Fatal("precondición: no se encontró el segundo recognizer sin adjuntar de la demo")
	}
	invocarMismatch := func(sender uint32, viewEsperado uint32, fase string) {
		t.Helper()
		if !m.iniciarEvento4(impPan, ventana, m.direccionCadena("alMover:"), sender, 0, false) {
			t.Fatalf("%s: iniciarEvento4 no despachó el IMP", fase)
		}
		if m.Registros.R[15] != impPan {
			t.Fatalf("%s: PC=0x%X, esperado el IMP alcanzado 0x%X", fase, m.Registros.R[15], impPan)
		}
		for i := 0; i < 40 && m.Registros.R[15] != impPan+0x10; i++ {
			_ = m.Ejecutar(1)
		}
		if m.Registros.R[15] != impPan+0x10 {
			t.Fatalf("%s: el IMP no alcanzó el retorno del getter view (PC=0x%X)", fase, m.Registros.R[15])
		}
		if got := m.Registros.R[0]; got != viewEsperado {
			t.Fatalf("%s: view leído en callback=%#x, esperado %#x", fase, got, viewEsperado)
		}
		for i := 0; i < 60 && m.EventoActivo; i++ {
			_ = m.Ejecutar(1)
		}
		if m.EventoActivo {
			t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
		}
		if len(m.Mensajes) != 0 {
			t.Fatalf("%s: el IMP marcó %q pese a view≠vista guardada (beq incondicional)", fase, m.Mensajes)
		}
	}

	// Caso principal: sender = recognizer sin adjuntar (view=0).
	invocarMismatch(suelto, 0, "mismatch sin adjuntar")
	t.Logf("uikit22-mismatch: entrando en el IMP con view=0 no hay marca VISTA (beq no salta)")

	// Simétrico: recognizer adjunto a otra vista creada por dispatch
	// (alloc/initWithFrame:/initWithTarget:/addGestureRecognizer:
	// reales vía _objc_msgSend, sin montar estado a mano).
	buscarClase := func(nombre string) uint32 {
		t.Helper()
		for addr, cl := range m.HLE.Clases {
			if cl == nombre {
				return addr
			}
		}
		t.Fatalf("clase %q no registrada en la demo", nombre)
		return 0
	}
	enviarMensajeHLE(t, m, buscarClase("UIView"), "alloc", 0, 0, 0)
	vistaB := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, 0x42F00000) // 120.0f
	m.Memoria.Escribir32(scratch+4, 0x42F00000)
	enviarMensajeHLE(t, m, vistaB, "initWithFrame:", 0x43700000, 0x41A00000, scratch) // (240,20,120,120) en bits
	m.HLE.Vistas[vistaB].Padre = ventana
	m.HLE.Vistas[ventana].Subvistas = append(m.HLE.Vistas[ventana].Subvistas, vistaB)
	enviarMensajeHLE(t, m, buscarClase("UIPanGestureRecognizer"), "alloc", 0, 0, 0)
	panB := m.Registros.R[0]
	enviarMensajeHLE(t, m, buscarClase("UIWindow"), "alloc", 0, 0, 0)
	delegB := m.Registros.R[0]
	escribirCadenaTapB45(m, 0x9300, "alMover:")
	enviarMensajeHLE(t, m, panB, "initWithTarget:action:", delegB, 0x9300, 0)
	enviarMensajeHLE(t, m, vistaB, "addGestureRecognizer:", panB, 0, 0)
	if got := viewDeB73(t, m, panB); got != vistaB {
		t.Fatalf("precondición: view del recognizer de la otra vista=%#x, esperado %#x", got, vistaB)
	}
	invocarMismatch(panB, vistaB, "mismatch otra vista")
	t.Logf("uikit22-mismatch: entrando en el IMP con view=otra vista tampoco hay marca VISTA")
}
