package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// TestSwitchDispatchB14: despacho real vía _objc_msgSend sobre una
// instancia del modelo: alloc/initWithFrame: (51x31, el tamaño por
// defecto de UIKit), isOn/on y setOn:animated:/setOn: coherentes (la
// animación se ignora declarada: cambia al instante).
func TestSwitchDispatchB14(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.Clases[0x6000] = "UISwitch"

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	sw := m.Registros.R[0]
	if sw == 0 || m.HLE.Instancias[sw] != "UISwitch" {
		t.Fatalf("alloc UISwitch = 0x%X clase=%q", sw, m.HLE.Instancias[sw])
	}
	const scratch = 0x9000
	m.Memoria.Escribir32(scratch, math.Float32bits(51))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(31))
	enviarMensajeHLE(t, m, sw, "initWithFrame:", 0, 0, scratch)
	if vista := m.HLE.Vistas[sw]; vista == nil || vista.Rect != [4]float32{0, 0, 51, 31} {
		t.Fatalf("initWithFrame: rect = %+v", vista)
	}

	isOn := func() uint32 {
		enviarMensajeHLE(t, m, sw, "isOn", 0, 0, 0)
		return m.Registros.R[0]
	}
	if isOn() != 0 {
		t.Fatalf("isOn inicial = %d, esperado 0 (defecto NO)", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, sw, "setOn:animated:", 1, 1, 0)
	if isOn() != 1 || !m.HLE.Vistas[sw].SwitchOn {
		t.Fatalf("tras setOn:animated:1 isOn=%d SwitchOn=%v", m.Registros.R[0], m.HLE.Vistas[sw].SwitchOn)
	}
	enviarMensajeHLE(t, m, sw, "on", 0, 0, 0)
	if m.Registros.R[0] != 1 {
		t.Fatalf("getter on = %d, esperado 1", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, sw, "setOn:", 0, 0, 0)
	if isOn() != 0 || m.HLE.Vistas[sw].SwitchOn {
		t.Fatalf("tras setOn:0 isOn=%d SwitchOn=%v", m.Registros.R[0], m.HLE.Vistas[sw].SwitchOn)
	}
	plana := buscarPlana(t, m.HLE.InstantaneaVistas(), "UISwitch")
	if plana.SwitchOn {
		t.Fatalf("contrato SwitchOn = %v, esperado false", plana.SwitchOn)
	}
}

// pintarSwitchB14 pinta ventana (20,20..) con un switch en rect dado.
func pintarSwitchB14(rect [4]float32, on, oculto, ventanaVisible bool) *Superficie2D {
	const winObj, swObj = 0x4014, 0x4100
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 200, 100},
		Ventana:        winObj,
		VentanaVisible: ventanaVisible,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 200, 100}, Nivel: 0, Subvistas: []uint32{swObj}},
			{Objeto: swObj, Clase: "UISwitch", Rect: rect, Padre: winObj, Nivel: 1, Oculto: oculto, SwitchOn: on},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 200*100*4), Ancho: 200, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 200, 100, j)
	return s
}

const swObjB14 = 0x4100

func colorTrackB14() [4]uint8 { return ColorVista2D("UISwitch", swObjB14) }
func colorVentanaB14() [4]uint8 {
	return ColorVista2D("UIWindow", 0x4014)
}

// TestPintarSwitchB14: track con thumb a izquierda (off) o derecha (on)
// en píxeles exactos; oculto y ventana no visible lo respetan.
func TestPintarSwitchB14(t *testing.T) {
	rect := [4]float32{20, 20, 102, 62} // thumb cuadrado de lado 62
	off := pintarSwitchB14(rect, false, false, true)
	on := pintarSwitchB14(rect, true, false, true)
	t.Logf("switch: off(25,50)=%s track(115,50)=%s | on(115,50)=%s track(25,50)=%s",
		hex102(off.Pixel(25, 50)), hex102(off.Pixel(115, 50)), hex102(on.Pixel(115, 50)), hex102(on.Pixel(25, 50)))

	if got := off.Pixel(25, 50); got != ColorTexto2D {
		t.Fatalf("thumb off a la izquierda (25,50) = %v, esperado blanco %v", got, ColorTexto2D)
	}
	if got := off.Pixel(115, 50); got != colorTrackB14() {
		t.Fatalf("track off a la derecha (115,50) = %v, esperado %v", got, colorTrackB14())
	}
	if got := on.Pixel(115, 50); got != ColorTexto2D {
		t.Fatalf("thumb on a la derecha (115,50) = %v, esperado blanco %v", got, ColorTexto2D)
	}
	if got := on.Pixel(25, 50); got != colorTrackB14() {
		t.Fatalf("track on a la izquierda (25,50) = %v, esperado %v", got, colorTrackB14())
	}

	// Rect por defecto de UIKit (51x31): thumb de lado 31 a cada extremo.
	defOff := pintarSwitchB14([4]float32{20, 20, 51, 31}, false, false, true)
	if got := defOff.Pixel(25, 40); got != ColorTexto2D {
		t.Fatalf("thumb off 51x31 (25,40) = %v, esperado blanco", got)
	}
	if got := defOff.Pixel(65, 40); got != colorTrackB14() {
		t.Fatalf("track 51x31 (65,40) = %v, esperado %v", got, colorTrackB14())
	}

	// Oculto: ni track ni thumb; manda la ventana debajo.
	oculto := pintarSwitchB14(rect, true, true, true)
	if got := oculto.Pixel(115, 50); got != colorVentanaB14() {
		t.Fatalf("switch oculto (115,50) = %v, esperado ventana %v", got, colorVentanaB14())
	}
	// Ventana clave no visible: nada.
	noVisible := pintarSwitchB14(rect, true, false, false)
	if got := noVisible.Pixel(115, 50); got != [4]uint8{} {
		t.Fatalf("ventana no visible (115,50) = %v, esperado transparente", got)
	}
}
