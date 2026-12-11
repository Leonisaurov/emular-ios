package maquina

import (
	"testing"

	"nucleo/loader"
)

// fabricaSwitchB15 monta una máquina mínima con ventana visible, vista
// de toques y un UISwitch en (20,20,102,62) hijo de la ventana.
func fabricaSwitchB15(t *testing.T, configurar func(m *Maquina, sw uint32)) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}

	const swObj = 0x4100
	m.HLE.Instancias[swObj] = "UISwitch"
	m.HLE.Vistas[swObj] = &VistaUI{Objeto: swObj, Clase: "UISwitch", Rect: [4]float32{20, 20, 102, 62}, Padre: winObj, NumeroLineas: 1, ScrollHabilitado: true}
	m.HLE.Vistas[winObj].Subvistas = []uint32{swObj}
	if configurar != nil {
		configurar(m, swObj)
	}
	return m, swObj
}

func tocarB15(t *testing.T, m *Maquina, x, y float32) {
	t.Helper()
	if err := m.enviarToqueSelector("touchesEnded:withEvent:", x, y); err != nil {
		t.Fatalf("enviar toque (%v,%v): %v", x, y, err)
	}
}

// TestToqueSwitchAlternaB15: dentro alterna (y el pintado refleja el
// thumb en el extremo opuesto), fuera no cambia y el toque llega a la vista.
func TestToqueSwitchAlternaB15(t *testing.T) {
	m, sw := fabricaSwitchB15(t, nil)
	colorTrack := ColorVista2D("UISwitch", sw)

	// Antes: off, thumb a la izquierda.
	s0 := m.HLE.RenderizarVistas()
	if got := s0.Pixel(25, 50); got != ColorTexto2D {
		t.Fatalf("thumb off antes del toque (25,50) = %v, esperado blanco", got)
	}
	tocarB15(t, m, 60, 40)
	if !m.HLE.Vistas[sw].SwitchOn {
		t.Fatal("el toque dentro no alternó el switch a on")
	}
	s1 := m.HLE.RenderizarVistas()
	t.Logf("toque-switch: on(115,50)=%s off-track(25,50)=%s", hex102(s1.Pixel(115, 50)), hex102(s1.Pixel(25, 50)))
	if got := s1.Pixel(115, 50); got != ColorTexto2D {
		t.Fatalf("thumb on tras el toque (115,50) = %v, esperado blanco", got)
	}
	if got := s1.Pixel(25, 50); got != colorTrack {
		t.Fatalf("track tras alternar (25,50) = %v, esperado %v", got, colorTrack)
	}

	// Fuera del rect: sin cambio y el toque llega a la vista (PC=IMP vista).
	m2, sw2 := fabricaSwitchB15(t, nil)
	tocarB15(t, m2, 5, 5)
	if m2.HLE.Vistas[sw2].SwitchOn {
		t.Fatal("el toque fuera alternó el switch")
	}
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("toque fuera no llegó a la vista: PC=0x%X", m2.Registros.R[15])
	}
}

// TestToqueSwitchOcultoOVentanaB15: oculto (propio o por ancestro) y
// ventana no visible dejan el estado intacto.
func TestToqueSwitchOcultoOVentanaB15(t *testing.T) {
	mOculto, swOculto := fabricaSwitchB15(t, func(m *Maquina, sw uint32) {
		m.HLE.Vistas[sw].Oculto = true
	})
	tocarB15(t, mOculto, 60, 40)
	if mOculto.HLE.Vistas[swOculto].SwitchOn {
		t.Fatal("switch oculto alternó con el toque")
	}

	mNoVisible, swNoVisible := fabricaSwitchB15(t, func(m *Maquina, sw uint32) {
		m.HLE.VentanaVisible = false
	})
	tocarB15(t, mNoVisible, 60, 40)
	if mNoVisible.HLE.Vistas[swNoVisible].SwitchOn {
		t.Fatal("switch con ventana no visible alternó con el toque")
	}
}

// TestToqueSwitchAccionYPrecedenciaB15: con target/action registrados
// vía addTarget: el toque alterna y despacha la acción; y un botón
// solapado gana el toque (botones antes que switches, como hoy).
func TestToqueSwitchAccionYPrecedenciaB15(t *testing.T) {
	m, sw := fabricaSwitchB15(t, func(m *Maquina, sw uint32) {
		m.HLE.Instancias[0x6001] = "DelegadoSw"
		m.HLE.Metodos["DelegadoSw"] = map[string]uint32{"cambio:": 0x7200}
	})
	// Registro vía mensaje real (cadena de acción en scratch propio).
	const dirAccion = 0x9100
	for i := 0; i < len("cambio:"); i++ {
		m.Memoria.Escribir8(dirAccion+uint32(i), "cambio:"[i])
	}
	m.Memoria.Escribir8(dirAccion+7, 0)
	enviarMensajeHLE(t, m, sw, "addTarget:action:forControlEvents:", 0x6001, dirAccion, 0)
	if got := m.HLE.Vistas[sw]; got.SwitchTarget != 0x6001 || got.SwitchAccion != "cambio:" {
		t.Fatalf("addTarget del switch no quedó registrado: %+v", got)
	}
	tocarB15(t, m, 60, 40)
	if !m.HLE.Vistas[sw].SwitchOn {
		t.Fatal("el toque con acción no alternó el switch")
	}
	if m.Registros.R[15] != 0x7200 {
		t.Fatalf("la acción del switch no se despachó: PC=0x%X, esperado 0x7200", m.Registros.R[15])
	}

	// Precedencia: botón solapado sobre el switch — gana el botón.
	m2, sw2 := fabricaSwitchB15(t, func(m *Maquina, sw uint32) {
		m.HLE.Instancias[0x6002] = "DelegadoBoton"
		m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accion:": 0x7000}
		m.HLE.Botones[0x5000] = &BotonUI{X: 20, Y: 20, Ancho: 102, Alto: 62, Target: 0x6002, Accion: "accion:"}
	})
	tocarB15(t, m2, 60, 40)
	if m2.Registros.R[15] != 0x7000 {
		t.Fatalf("con solape mandó PC=0x%X, esperado el botón (0x7000)", m2.Registros.R[15])
	}
	if m2.HLE.Vistas[sw2].SwitchOn {
		t.Fatal("el botón solapado alternó además el switch")
	}
}

// TestToqueSwitchEnScrollB15: dentro de un UIScrollView el rect efectivo
// es el desplazado por -contentOffset (como el pintado de B13).
func TestToqueSwitchEnScrollB15(t *testing.T) {
	configurar := func(m *Maquina, sw uint32) {
		const scrObj = 0x4300
		m.HLE.Instancias[scrObj] = "UIScrollView"
		m.HLE.Vistas[scrObj] = &VistaUI{Objeto: scrObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 200, 200},
			Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true,
			ContentAncho: 400, ContentAlto: 400, ContentOffsetX: 30, ContentOffsetY: 10}
		m.HLE.Vistas[0x8000].Subvistas = []uint32{scrObj}
		// El switch cuelga del scroll con rect en coords de contenido.
		m.HLE.Vistas[sw].Padre = scrObj
		m.HLE.Vistas[sw].Rect = [4]float32{60, 70, 60, 31}
		m.HLE.Vistas[scrObj].Subvistas = []uint32{sw}
	}
	// Efectivo: (30,60,60,31). Toque dentro del efectivo alterna.
	m, sw := fabricaSwitchB15(t, configurar)
	tocarB15(t, m, 40, 70)
	if !m.HLE.Vistas[sw].SwitchOn {
		t.Fatal("toque en el rect efectivo (desplazado) no alternó")
	}
	// Toque en el rect SIN desplazar (120,75) pero fuera del efectivo: nada.
	m2, sw2 := fabricaSwitchB15(t, configurar)
	tocarB15(t, m2, 120, 75)
	if m2.HLE.Vistas[sw2].SwitchOn {
		t.Fatal("toque sólo-válido sin desplazar alternó el switch")
	}
}

// TestToqueSwitchFueraDeViewportB15 (condición B13/B15): un switch cuyo
// rect efectivo cae fuera del viewport del scroll NO alterna al tocar
// esa zona invisible (el pintor sí lo recorta); dentro del viewport sí.
func TestToqueSwitchFueraDeViewportB15(t *testing.T) {
	configurar := func(m *Maquina, sw uint32) {
		const scrObj = 0x4300
		m.HLE.Instancias[scrObj] = "UIScrollView"
		m.HLE.Vistas[scrObj] = &VistaUI{Objeto: scrObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 100, 100},
			Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true,
			ContentAncho: 400, ContentAlto: 400, ContentOffsetX: 80, ContentOffsetY: 0}
		m.HLE.Vistas[0x8000].Subvistas = []uint32{scrObj}
		m.HLE.Vistas[sw].Padre = scrObj
		m.HLE.Vistas[sw].Rect = [4]float32{150, 10, 60, 31}
		m.HLE.Vistas[scrObj].Subvistas = []uint32{sw}
	}
	// Efectivo: (70,10,60,31); viewport del scroll: x<100. (75,20) dentro: alterna.
	m, sw := fabricaSwitchB15(t, configurar)
	tocarB15(t, m, 75, 20)
	if !m.HLE.Vistas[sw].SwitchOn {
		t.Fatal("toque dentro del viewport no alternó el switch")
	}
	// (115,20): dentro del rect efectivo pero fuera del viewport (x>=100).
	m2, sw2 := fabricaSwitchB15(t, configurar)
	tocarB15(t, m2, 115, 20)
	if m2.HLE.Vistas[sw2].SwitchOn {
		t.Fatal("toque en la zona invisible (fuera del viewport) alternó el switch")
	}
	if m2.Registros.R[15] != 0x7100 {
		t.Fatalf("el toque fuera del viewport no llegó a la vista: PC=0x%X", m2.Registros.R[15])
	}
	t.Logf("viewport: dentro-alterna=true fuera-del-viewport=%v", m.HLE.Vistas[sw].SwitchOn)
}
