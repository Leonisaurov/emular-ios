package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// escenarioPanB42: vista objetivo (20,20,200,200) con botón hijo en
// (20,20,80,44) y un UIPanGestureRecognizer adjunto creado por
// despacho real (alloc + initWithTarget:action:).
func crearPanB42(t *testing.T, conTarget bool) (*Maquina, uint32, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIPanGestureRecognizer"
	m.HLE.Clases[0x6001] = "UIView"
	m.HLE.Clases[0x6004] = "DelegadoPan"
	m.HLE.Metodos["DelegadoPan"] = map[string]uint32{"alMover:": 0x7700}
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{
		"touchesEnded:withEvent:":     0x7100,
		"touchesMoved:withEvent:":     0x7101,
		"touchesBegan:withEvent:":     0x7102,
		"touchesCancelled:withEvent:": 0x7103,
	}

	// Botón hijo (coordenadas de contenido = pantalla sin scroll).
	m.HLE.Instancias[0x6005] = "DelegadoBoton"
	m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accion:": 0x7000}
	const btnObj = 0x5000
	m.HLE.Instancias[btnObj] = "UIButton"
	m.HLE.Botones[btnObj] = &BotonUI{X: 20, Y: 20, Ancho: 80, Alto: 44, Target: 0x6005, Accion: "accion:", TituloTexto: "Boton"}
	m.HLE.Vistas[btnObj] = &VistaUI{Objeto: btnObj, Clase: "UIButton", Rect: [4]float32{20, 20, 80, 44},
		Padre: 0x4800, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1}

	// Vista objetivo por despacho real.
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	vistaObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(200))
	enviarMensajeHLE(t, m, vistaObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[vistaObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{vistaObj}
	m.HLE.Vistas[btnObj].Padre = vistaObj
	m.HLE.Vistas[vistaObj].Subvistas = []uint32{btnObj}

	// Recognizer por despacho real.
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	recogObj := m.Registros.R[0]
	if conTarget {
		enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
		deleg := m.Registros.R[0]
		const dirAccion = 0x9300
		for i, c := range []byte("alMover:") {
			m.Memoria.Escribir8(dirAccion+uint32(i), c)
		}
		m.Memoria.Escribir8(dirAccion+uint32(len("alMover:")), 0)
		enviarMensajeHLE(t, m, recogObj, "initWithTarget:action:", deleg, dirAccion, 0)
	} else {
		enviarMensajeHLE(t, m, recogObj, "init", 0, 0, 0)
	}
	enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", recogObj, 0, 0)
	return m, vistaObj, recogObj
}

func estadoPanB42(t *testing.T, m *Maquina, recogObj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, recogObj, "state", 0, 0, 0)
	return int(m.Registros.R[0])
}

func translationPanB42(t *testing.T, m *Maquina, recogObj, vistaObj uint32) (float32, float32) {
	t.Helper()
	enviarMensajeHLE(t, m, recogObj, "translationInView:", vistaObj, 0, 0)
	return math.Float32frombits(m.Registros.R[0]), math.Float32frombits(m.Registros.R[1])
}

// TestPanSecuenciaB42: began despacha una vez, cada moved despacha
// changed, ended despacha ended y vuelve a possible; la translation
// leída vía getter tras cada dispatch es la del momento del dispatch
// (snapshot fijado antes de saltar al callback). Idle intercalado no
// cierra el gesto (latch, como en B27-condición).
func TestPanSecuenciaB42(t *testing.T) {
	m, vistaObj, recogObj := crearPanB42(t, true)

	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != 0x7700 {
		t.Fatalf("began: PC=0x%X, esperado callback 0x7700", m.Registros.R[15])
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoBegan {
		t.Fatalf("estado tras began = %d, esperado began(1)", got)
	}
	if dx, dy := translationPanB42(t, m, recogObj, vistaObj); dx != 0 || dy != 0 {
		t.Fatalf("translation tras began = (%v,%v), esperado (0,0)", dx, dy)
	}
	cerrarEventoPanB27(m)

	m.DespacharEventoUI() // idle intercalado: no cierra el gesto
	if !m.panRecogActivo {
		t.Fatal("el idle intercalado cerró el gesto del recognizer")
	}

	enviarPanB27(t, m, "moved", 130, 120)
	if m.Registros.R[15] != 0x7700 {
		t.Fatalf("moved: PC=0x%X, esperado callback 0x7700", m.Registros.R[15])
	}
	if dx, dy := translationPanB42(t, m, recogObj, vistaObj); dx != 30 || dy != 20 {
		t.Fatalf("translation tras moved = (%v,%v), esperado (30,20)", dx, dy)
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoChanged {
		t.Fatalf("estado tras moved = %d, esperado changed(2)", got)
	}
	cerrarEventoPanB27(m)

	enviarPanB27(t, m, "moved", 90, 60)
	if dx, dy := translationPanB42(t, m, recogObj, vistaObj); dx != -10 || dy != -40 {
		t.Fatalf("translation 2º moved = (%v,%v), esperado (-10,-40)", dx, dy)
	}
	cerrarEventoPanB27(m)

	enviarPanB27(t, m, "ended", 90, 60)
	if m.Registros.R[15] != 0x7700 {
		t.Fatalf("ended: PC=0x%X, esperado callback 0x7700", m.Registros.R[15])
	}
	if m.panRecogActivo {
		t.Fatal("tras ended el gesto sigue activo")
	}
	if got := estadoPanB42(t, m, recogObj); got != gestoPosible {
		t.Fatalf("estado tras ended = %d, esperado possible(0)", got)
	}
	if dx, dy := translationPanB42(t, m, recogObj, vistaObj); dx != -10 || dy != -40 {
		t.Fatalf("translation retenida tras ended = (%v,%v), esperado (-10,-40)", dx, dy)
	}
	t.Logf("pan-secuencia: began→changed→ended con translations exactas")
}

// TestPanBordesB42: ended suelto sin began no despacha; began fuera no
// captura; cancelled vuelve a possible sin ended; segundo began
// reinicia el origen; setTranslation: a cero a mitad reinicia el
// origen; sin IMP rastrea sin crash.
func TestPanBordesB42(t *testing.T) {
	// Ended suelto (sin began): cae a la vista, sin callback del pan.
	m, vistaObj, _ := crearPanB42(t, true)
	enviarPanB27(t, m, "ended", 150, 150)
	if m.Registros.R[15] == 0x7700 {
		t.Fatal("ended suelto despachó al recognizer")
	}
	cerrarEventoPanB27(m)
	_ = vistaObj

	// Began fuera de la vista adjunta: no captura; el ended dentro no
	// despacha al recognizer.
	m2, v2, r2 := crearPanB42(t, true)
	enviarPanB27(t, m2, "began", 300, 300)
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "ended", 150, 150)
	if m2.Registros.R[15] == 0x7700 {
		t.Fatal("began fuera capturó el gesto")
	}
	if got := estadoPanB42(t, m2, r2); got != gestoPosible {
		t.Fatalf("began fuera: estado=%d, esperado possible", got)
	}
	_ = v2

	// Cancelled: vuelve a possible sin dispatch de ended.
	m3, _, r3 := crearPanB42(t, true)
	enviarPanB27(t, m3, "began", 100, 100)
	cerrarEventoPanB27(m3)
	if err := m3.enviarToqueSelector("touchesCancelled:withEvent:", 110, 110); err != nil {
		t.Fatalf("cancelled: %v", err)
	}
	if m3.panRecogActivo || estadoPanB42(t, m3, r3) != gestoPosible {
		t.Fatal("cancelled no volvió a possible limpio")
	}
	enviarPanB27(t, m3, "ended", 110, 110)
	if m3.Registros.R[15] == 0x7700 {
		t.Fatal("tras cancelled el ended despachó ended del recognizer")
	}

	// Segundo began sin ended previo reinicia el origen.
	m4, v4, r4 := crearPanB42(t, true)
	enviarPanB27(t, m4, "began", 100, 100)
	cerrarEventoPanB27(m4)
	enviarPanB27(t, m4, "began", 200, 200)
	if dx, dy := translationPanB42(t, m4, r4, v4); dx != 0 || dy != 0 {
		t.Fatalf("segundo began: translation=(%v,%v), esperado (0,0) reiniciada", dx, dy)
	}
	cerrarEventoPanB27(m4)
	enviarPanB27(t, m4, "moved", 210, 190)
	if dx, dy := translationPanB42(t, m4, r4, v4); dx != 10 || dy != -10 {
		t.Fatalf("tras reinicio moved: (%v,%v), esperado (10,-10)", dx, dy)
	}
	cerrarEventoPanB27(m4)
	enviarPanB27(t, m4, "ended", 210, 190)

	// setTranslation: a cero a mitad de gesto reinicia el origen.
	m5, v5, r5 := crearPanB42(t, true)
	enviarPanB27(t, m5, "began", 100, 100)
	cerrarEventoPanB27(m5)
	enviarPanB27(t, m5, "moved", 130, 120)
	cerrarEventoPanB27(m5)
	enviarMensajeHLE(t, m5, r5, "setTranslation:inView:", math.Float32bits(0), math.Float32bits(0), 0)
	if dx, dy := translationPanB42(t, m5, r5, v5); dx != 0 || dy != 0 {
		t.Fatalf("tras setTranslation 0: (%v,%v), esperado (0,0)", dx, dy)
	}
	enviarPanB27(t, m5, "moved", 140, 130)
	if dx, dy := translationPanB42(t, m5, r5, v5); dx != 10 || dy != 10 {
		t.Fatalf("moved tras reset: (%v,%v), esperado (10,10) desde el nuevo origen", dx, dy)
	}
	cerrarEventoPanB27(m5)
	enviarPanB27(t, m5, "ended", 140, 130)

	// Sin IMP: rastrea estados/translation sin crash.
	m6, v6, r6 := crearPanB42(t, false)
	enviarPanB27(t, m6, "began", 100, 100)
	enviarPanB27(t, m6, "moved", 120, 90)
	if dx, dy := translationPanB42(t, m6, r6, v6); dx != 20 || dy != -10 {
		t.Fatalf("sin IMP: translation=(%v,%v), esperado (20,-10)", dx, dy)
	}
	enviarPanB27(t, m6, "ended", 120, 90)
	if got := estadoPanB42(t, m6, r6); got != gestoPosible {
		t.Fatalf("sin IMP tras ended: estado=%d, esperado possible", got)
	}
	t.Logf("pan-bordes: suelto/fuera/cancelled/reinicio/setTranslation/sin-IMP ok")
}

// TestPanPrecedenciaYAdjuncionB42: el recognizer adjunto gana al tap
// del botón hijo en el mismo punto (declarado: captura antes que los
// controles hijos); la segunda adjunción se ignora; dentro de un
// UIScrollView el recognizer captura y el pan interno no se mueve.
func TestPanPrecedenciaYAdjuncionB42(t *testing.T) {
	// Solape: (30,30) está en el botón hijo (20,20,80,44) y en la vista.
	m, vistaObj, recogObj := crearPanB42(t, true)
	enviarPanB27(t, m, "began", 30, 30)
	if m.Registros.R[15] != 0x7700 {
		t.Fatalf("began en solape: PC=0x%X, esperado el recognizer 0x7700 (no la vista)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 30, 30)
	if m.Registros.R[15] != 0x7700 {
		t.Fatalf("ended en solape: PC=0x%X, esperado el recognizer 0x7700 (no el botón 0x7000)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)

	// Segunda adjunción ignorada (misma y otra vista).
	enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", recogObj, 0, 0)
	enviarMensajeHLE(t, m, 0x8000, "addGestureRecognizer:", recogObj, 0, 0)
	if got := m.HLE.PanRecogs[recogObj].Vista; got != vistaObj {
		t.Fatalf("segunda adjunción movió la vista: 0x%X, esperado 0x%X", got, vistaObj)
	}
	if n := len(m.HLE.Vistas[vistaObj].Gestos); n != 1 {
		t.Fatalf("gestos adjuntos duplicados: %d, esperado 1", n)
	}
	if n := len(m.HLE.Vistas[0x8000].Gestos); n != 0 {
		t.Fatalf("la ventana registró el recognizer ajeno: %d", n)
	}
	t.Logf("pan-precedencia: recognizer gana al hijo, segunda adjunción ignorada")

	// Dentro de un UIScrollView: el recognizer captura y el offset del
	// scroll no se mueve (el pan interno de B27 no se rompe: cede ante
	// el recognizer adjunto a la vista interior, declarado).
	m2, v2, r2 := crearPanB42(t, true)
	const scrObj = 0x4300
	m2.HLE.Instancias[scrObj] = "UIScrollView"
	m2.HLE.Vistas[scrObj] = &VistaUI{Objeto: scrObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 320, 240},
		Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1,
		ContentAncho: 400, ContentAlto: 400}
	// Reparentar la vista del recognizer dentro del scroll (contenido
	// en las mismas coords; offset 0 ⇒ efectivo == contenido).
	m2.HLE.Vistas[v2].Padre = scrObj
	m2.HLE.Vistas[0x8000].Subvistas = []uint32{scrObj}
	m2.HLE.Vistas[scrObj].Subvistas = []uint32{v2}
	enviarPanB27(t, m2, "began", 100, 100)
	if m2.Registros.R[15] != 0x7700 {
		t.Fatalf("en scroll: PC=0x%X, esperado el recognizer 0x7700", m2.Registros.R[15])
	}
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "moved", 100, 160)
	cerrarEventoPanB27(m2)
	enviarPanB27(t, m2, "ended", 100, 160)
	if off := m2.HLE.Vistas[scrObj].ContentOffsetY; off != 0 {
		t.Fatalf("el pan interno movió el scroll pese al recognizer: offsetY=%v", off)
	}
	_ = r2
	t.Logf("pan-en-scroll: recognizer captura, offset intacto")
}

// TestPanAddTargetReasignaB42 (condición 1): addTarget:action:
// reasigna target/acción — el gesto despacha el IMP NUEVO (B), no el
// de initWithTarget:action: inicial (A).
func TestPanAddTargetReasignaB42(t *testing.T) {
	m, vistaObj, recogObj := crearPanB42(t, true) // A: alMover: -> 0x7700
	// Nuevo target con otro IMP/acción vía addTarget:action:.
	m.HLE.Instancias[0x6006] = "DelegadoPanB"
	m.HLE.Metodos["DelegadoPanB"] = map[string]uint32{"otro:": 0x7710}
	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	delegB := m.Registros.R[0]
	// Ojo: el alloc anterior usó la clase 0x6004 (DelegadoPan); el
	// objeto nuevo debe ser de DelegadoPanB: se corrige su clase.
	m.HLE.Instancias[delegB] = "DelegadoPanB"
	const dirAccion = 0x9A00
	for i, c := range []byte("otro:") {
		m.Memoria.Escribir8(dirAccion+uint32(i), c)
	}
	m.Memoria.Escribir8(dirAccion+uint32(len("otro:")), 0)
	enviarMensajeHLE(t, m, recogObj, "addTarget:action:", delegB, dirAccion, 0)
	if got := m.HLE.PanRecogs[recogObj]; got.Target != delegB || got.Accion != "otro:" {
		t.Fatalf("reasignación no aplicada: %+v", got)
	}

	enviarPanB27(t, m, "began", 100, 100)
	if m.Registros.R[15] != 0x7710 {
		t.Fatalf("began tras reasignar: PC=0x%X, esperado el IMP nuevo B 0x7710 (no A 0x7700)", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 100, 100)
	_ = vistaObj
	t.Logf("pan-addtarget: reasigna A->B y despacha B")
}

// TestPanTranslationDesdeCallbackB42 (condición 2): un IMP ARM real
// registrado como acción del recognizer lee translationInView:
// DURANTE el callback (svc #7 al getter) y captura el valor en ese
// instante; se aseveran los exactos por evento desde esa captura.
func TestPanTranslationDesdeCallbackB42(t *testing.T) {
	m, vistaObj, recogObj := crearPanB42(t, false)
	// IMP real en 0x7700: guarda r2 (recognizer), llama al getter
	// translationInView: (svc #7) y vuelca r0/r1 en 0x9B00.
	const impAddr = 0x7700
	const selDir = 0x9A00
	const capDir = 0x9B00
	for i, c := range []byte("translationInView:") {
		m.Memoria.Escribir8(selDir+uint32(i), c)
	}
	m.Memoria.Escribir8(selDir+uint32(len("translationInView:")), 0)
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := []uint32{0xE1A04002} // mov r4, r2
	prog = append(prog, movw(0, recogObj)...)
	prog = append(prog, movw(1, selDir)...)
	prog = append(prog, 0xEF000007) // svc #7: translationInView: -> r0=dx, r1=dy
	prog = append(prog, movw(5, capDir)...)
	prog = append(prog,
		0xE5805000, // str r0, [r5]
		0xE5805004, // str r1, [r5, #4]
		0xE12FFF1E, // bx lr
	)
	for i, palabra := range prog {
		m.Memoria.Escribir32(impAddr+uint32(i*4), palabra)
	}
	// Target/acción apuntando al IMP real recién escrito.
	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	deleg := m.Registros.R[0]
	m.HLE.Metodos["DelegadoPan"] = map[string]uint32{"alMover:": impAddr}
	const dirAccion = 0x9A80
	for i, c := range []byte("alMover:") {
		m.Memoria.Escribir8(dirAccion+uint32(i), c)
	}
	m.Memoria.Escribir8(dirAccion+uint32(len("alMover:")), 0)
	enviarMensajeHLE(t, m, recogObj, "initWithTarget:action:", deleg, dirAccion, 0)

	capturado := func(esperadoX, esperadoY float32, fase string) {
		t.Helper()
		if m.Registros.R[15] != impAddr {
			t.Fatalf("%s: PC=0x%X, esperado el IMP real 0x%X", fase, m.Registros.R[15], impAddr)
		}
		// El IMP corre hasta justo tras su svc #7 al getter
		// (impAddr+0x18): en ese instante r0/r1 son los valores que
		// el callback acaba de leer — la lectura es DURANTE el IMP,
		// no tras el hecho. Después se drena hasta el retorno.
		for i := 0; i < 40 && m.Registros.R[15] != impAddr+0x18; i++ {
			_ = m.Ejecutar(1)
		}
		if m.Registros.R[15] != impAddr+0x18 {
			t.Fatalf("%s: el IMP no alcanzó el retorno del getter (PC=0x%X)", fase, m.Registros.R[15])
		}
		gotX := math.Float32frombits(m.Registros.R[0])
		gotY := math.Float32frombits(m.Registros.R[1])
		for i := 0; i < 60 && m.EventoActivo; i++ {
			_ = m.Ejecutar(1)
		}
		if m.EventoActivo {
			t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
		}
		if gotX != esperadoX || gotY != esperadoY {
			t.Fatalf("%s: translation leída en el callback=(%v,%v), esperado (%v,%v)", fase, gotX, gotY, esperadoX, esperadoY)
		}
	}

	enviarPanB27(t, m, "began", 100, 100)
	capturado(0, 0, "began")
	enviarPanB27(t, m, "moved", 130, 120)
	capturado(30, 20, "moved")
	enviarPanB27(t, m, "ended", 90, 60)
	capturado(-10, -40, "ended")
	_ = vistaObj
	t.Logf("pan-translation-callback: valores exactos leídos durante el IMP")
}

// TestPanDosRecognizersMismaVistaB42 (condición 3): dos recognizers
// adjuntos a la MISMA vista están permitidos; gana el de objeto
// mayor (candidato descendente, criterio declarado en dyld.go).
func TestPanDosRecognizersMismaVistaB42(t *testing.T) {
	m, vistaObj, recogA := crearPanB42(t, true)
	// Segundo recognizer (objeto mayor: alloc posterior) con IMP B.
	m.HLE.Instancias[0x6006] = "DelegadoPanB"
	m.HLE.Metodos["DelegadoPanB"] = map[string]uint32{"otro:": 0x7710}
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	recogB := m.Registros.R[0]
	if recogB <= recogA {
		t.Fatalf("el segundo recognizer (0x%X) no es mayor que el primero (0x%X)", recogB, recogA)
	}
	enviarMensajeHLE(t, m, 0x6004, "alloc", 0, 0, 0)
	delegB := m.Registros.R[0]
	m.HLE.Instancias[delegB] = "DelegadoPanB"
	const dirAccion = 0x9A00
	for i, c := range []byte("otro:") {
		m.Memoria.Escribir8(dirAccion+uint32(i), c)
	}
	m.Memoria.Escribir8(dirAccion+uint32(len("otro:")), 0)
	enviarMensajeHLE(t, m, recogB, "initWithTarget:action:", delegB, dirAccion, 0)
	enviarMensajeHLE(t, m, vistaObj, "addGestureRecognizer:", recogB, 0, 0)
	if n := len(m.HLE.Vistas[vistaObj].Gestos); n != 2 {
		t.Fatalf("gestos adjuntos a la misma vista = %d, esperado 2 permitidos", n)
	}

	enviarPanB27(t, m, "began", 150, 150)
	if m.Registros.R[15] != 0x7710 {
		t.Fatalf("began con dos recognizers: PC=0x%X, esperado el de objeto mayor (B 0x7710)", m.Registros.R[15])
	}
	if got := estadoPanB42(t, m, recogA); got != gestoPosible {
		t.Fatalf("el recognizer menor quedó en estado %d, esperado possible sin capturar", got)
	}
	if got := estadoPanB42(t, m, recogB); got != gestoBegan {
		t.Fatalf("el recognizer mayor quedó en estado %d, esperado began", got)
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 150, 150)
	t.Logf("pan-dos-recognizers: gana el de objeto mayor (0x%X > 0x%X)", recogB, recogA)
}

// TestPanSolapeSliderB42 (condición 4): gesto que empieza sobre un
// UISlider dentro de la vista con recognizer adjunto ⇒ el recognizer
// captura (began/changed/ended) y el slider NO recibe el gesto
// (valor intacto tras el arrastre); tras ended, un tap posterior
// sobre el slider (ended suelto, sin began del recognizer) vuelve a
// responderle (su ended-suelto de B30 intacto).
func TestPanSolapeSliderB42(t *testing.T) {
	m, vistaObj, recogObj := crearPanB42(t, true)
	// Slider hijo de la vista del recognizer, valor 25.
	const sliderObj = 0x4900
	m.HLE.Instancias[sliderObj] = "UISlider"
	m.HLE.Vistas[sliderObj] = &VistaUI{Objeto: sliderObj, Clase: "UISlider", Rect: [4]float32{20, 100, 200, 32},
		Padre: vistaObj, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SegmentoSeleccionado: -1,
		SliderMaximo: 100, SliderValor: 25}
	m.HLE.Vistas[vistaObj].Subvistas = append(m.HLE.Vistas[vistaObj].Subvistas, sliderObj)

	// Arrastre empezando sobre el slider (150,116): recognizer gana.
	enviarPanB27(t, m, "began", 150, 116)
	if m.Registros.R[15] != 0x7700 {
		t.Fatalf("began sobre slider: PC=0x%X, esperado el recognizer 0x7700", m.Registros.R[15])
	}
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "moved", 120, 116)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", 120, 116)
	cerrarEventoPanB27(m)
	if got := m.HLE.Vistas[sliderObj].SliderValor; got != 25 {
		t.Fatalf("el arrastre del recognizer movió el slider: valor=%v, esperado 25 intacto", got)
	}
	_ = recogObj

	// Tap posterior sobre el slider (ended suelto vía tocarB15, sin
	// began capturado por el recognizer): el slider responde (B30).
	tocarB15(t, m, 120, 116) // x=120 -> fracción (120-20)/200=0.5 -> 50
	if got := m.HLE.Vistas[sliderObj].SliderValor; got != 50 {
		t.Fatalf("tap posterior sobre el slider: valor=%v, esperado 50", got)
	}
	t.Logf("pan-solape-slider: recognizer gana el arrastre, ended-suelto devuelve el slider")
}
