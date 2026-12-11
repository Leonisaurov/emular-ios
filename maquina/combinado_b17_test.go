package maquina

import "testing"

// fabricaCombinadoB17 monta ventana + scroll (offset 30,10) con un switch
// (contenido 60,70,60,31) y un botón solapado sobre su mitad izquierda
// (contenido 60,70,30,31). Efectivos con offset: switch (30,60,60,31),
// botón (30,60,30,31).
func fabricaCombinadoB17(t *testing.T) (*Maquina, uint32) {
	t.Helper()
	m, sw := fabricaSwitchB15(t, func(m *Maquina, sw uint32) {
		const scrObj = 0x4300
		m.HLE.Instancias[scrObj] = "UIScrollView"
		m.HLE.Vistas[scrObj] = &VistaUI{Objeto: scrObj, Clase: "UIScrollView", Rect: [4]float32{0, 0, 200, 200},
			Padre: 0x8000, NumeroLineas: 1, ScrollHabilitado: true,
			ContentAncho: 400, ContentAlto: 400, ContentOffsetX: 30, ContentOffsetY: 10}
		vistaSw := m.HLE.Vistas[sw]
		vistaSw.Padre = scrObj
		vistaSw.Rect = [4]float32{60, 70, 60, 31}
		m.HLE.Vistas[0x8000].Subvistas = []uint32{scrObj}

		const botonObj = 0x5000
		m.HLE.Instancias[0x6002] = "DelegadoBoton"
		m.HLE.Metodos["DelegadoBoton"] = map[string]uint32{"accion:": 0x7000}
		m.HLE.Instancias[botonObj] = "UIButton"
		m.HLE.Botones[botonObj] = &BotonUI{X: 60, Y: 70, Ancho: 30, Alto: 31, Target: 0x6002, Accion: "accion:"}
		m.HLE.Vistas[botonObj] = &VistaUI{Objeto: botonObj, Clase: "UIButton", Rect: [4]float32{60, 70, 30, 31},
			Padre: scrObj, NumeroLineas: 1, ScrollHabilitado: true}
		m.HLE.Vistas[scrObj].Subvistas = []uint32{sw, botonObj}
	})
	return m, sw
}

// TestCombinadoBotonSobreSwitchScrollB17: precedencia botón>switch BAJO
// scroll, ejecutada (en B15 sólo se probó sin scroll): el toque en la
// zona de solape efectiva despacha el botón y no alterna el switch; el
// toque en la zona del switch fuera del botón sí lo alterna.
func TestCombinadoBotonSobreSwitchScrollB17(t *testing.T) {
	m, sw := fabricaCombinadoB17(t)
	tocarB15(t, m, 40, 70) // solape efectivo (30..60 en x)
	if m.Registros.R[15] != 0x7000 {
		t.Fatalf("solape bajo scroll: PC=0x%X, esperado acción del botón 0x7000", m.Registros.R[15])
	}
	if m.HLE.Vistas[sw].SwitchOn {
		t.Fatal("el botón solapado alternó además el switch")
	}
	t.Logf("combinado: solape PC=0x%X switchOn=%v", m.Registros.R[15], m.HLE.Vistas[sw].SwitchOn)

	m2, sw2 := fabricaCombinadoB17(t)
	tocarB15(t, m2, 80, 70) // sólo switch (x=80 fuera del botón efectivo x<60)
	if !m2.HLE.Vistas[sw2].SwitchOn {
		t.Fatal("toque en la zona del switch fuera del botón (con scroll) no alternó")
	}
	t.Logf("combinado: zona-switch alterna=%v", m2.HLE.Vistas[sw2].SwitchOn)
}

// TestTransformadaScrollSinVistaUIB17: el helper devuelve (0,0,nil) sin
// VistaUI asociada y el despacho previo del botón se conserva.
func TestTransformadaScrollSinVistaUIB17(t *testing.T) {
	m := fabricaBotonB4(t, nil)
	dx, dy, vps := m.transformadaScrollHit(0x5000)
	if dx != 0 || dy != 0 || len(vps) != 0 {
		t.Fatalf("sin VistaUI: transformada = (%v,%v,%v), esperado (0,0,nil)", dx, dy, vps)
	}
	if !m.despacharBotonUIKit(50, 50, "test-b17") || m.Registros.R[15] != 0x7000 {
		t.Fatalf("botón sin VistaUI no despachó como antes: PC=0x%X", m.Registros.R[15])
	}
	if dx, dy, vps := m.transformadaScrollHit(0x9999); dx != 0 || dy != 0 || len(vps) != 0 {
		t.Fatalf("objeto desconocido: transformada = (%v,%v,%v), esperado (0,0,nil)", dx, dy, vps)
	}

	m2, sw := fabricaSwitchB15(t, nil)
	if dx, dy, vps := m2.transformadaScrollHit(sw); dx != 0 || dy != 0 || len(vps) != 0 {
		t.Fatalf("switch sin scroll ancestro: transformada = (%v,%v,%v), esperado (0,0,nil)", dx, dy, vps)
	}
}
