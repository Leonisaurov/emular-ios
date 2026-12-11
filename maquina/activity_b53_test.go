package maquina

import (
	"bytes"
	"math"
	"testing"

	"nucleo/loader"
)

// crearIndicadorB53 monta por dispatch real un
// UIActivityIndicatorView (20,20,80,80) hijo de la ventana; sin
// frame si conFrame=false (rect a cero declarado).
func crearIndicadorB53(t *testing.T, conFrame bool) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UIActivityIndicatorView"
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	obj := m.Registros.R[0]
	if conFrame {
		const scratch = 0x9100
		m.Memoria.Escribir32(scratch, math.Float32bits(80))
		m.Memoria.Escribir32(scratch+4, math.Float32bits(80))
		enviarMensajeHLE(t, m, obj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
		m.HLE.Vistas[obj].Padre = winObj
		m.HLE.Vistas[winObj].Subvistas = []uint32{obj}
	}
	return m, obj
}

func animandoB53(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "isAnimating", 0, 0, 0)
	return m.Registros.R[0] != 0
}

func ocultaAlPararB53(t *testing.T, m *Maquina, obj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "hidesWhenStopped", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// brilloEsperadoB53 calcula el tono del radio `radio` en la fase
// dada según la derivación declarada (255 - edad*pasoBrillo).
func brilloEsperadoB53(fase, radio int) [4]uint8 {
	edad := (fase - radio) % fasesIndicador
	if edad < 0 {
		edad += fasesIndicador
	}
	v := uint8(255 - edad*pasoBrilloIndicador)
	return [4]uint8{v, v, v, 0xFF}
}

// TestIndicadorRoundTripB53: start/stop/setAnimating/isAnimating por
// dispatch real (bool 0/1 en r0) y hidesWhenStopped con su defecto
// UIKit true al nacer.
func TestIndicadorRoundTripB53(t *testing.T) {
	m, obj := crearIndicadorB53(t, true)
	if animandoB53(t, m, obj) {
		t.Fatal("isAnimating inicial = true, esperado false al nacer")
	}
	if !ocultaAlPararB53(t, m, obj) {
		t.Fatal("hidesWhenStopped inicial = false, esperado true (defecto UIKit)")
	}
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)
	if !animandoB53(t, m, obj) || !m.HLE.Vistas[obj].Animando {
		t.Fatal("tras startAnimating isAnimating no es true")
	}
	enviarMensajeHLE(t, m, obj, "stopAnimating", 0, 0, 0)
	if animandoB53(t, m, obj) || m.HLE.Vistas[obj].Animando {
		t.Fatal("tras stopAnimating isAnimating no es false")
	}
	enviarMensajeHLE(t, m, obj, "setAnimating:", 1, 0, 0)
	if !animandoB53(t, m, obj) {
		t.Fatal("setAnimating: 1 no fijó animando")
	}
	enviarMensajeHLE(t, m, obj, "setAnimating:", 0, 0, 0)
	if animandoB53(t, m, obj) {
		t.Fatal("setAnimating: 0 no fijó parado")
	}
	enviarMensajeHLE(t, m, obj, "setHidesWhenStopped:", 0, 0, 0)
	if ocultaAlPararB53(t, m, obj) || m.HLE.Vistas[obj].OcultaAlParar {
		t.Fatal("setHidesWhenStopped: 0 no fijó false")
	}
	enviarMensajeHLE(t, m, obj, "setHidesWhenStopped:", 1, 0, 0)
	if !ocultaAlPararB53(t, m, obj) || !m.HLE.Vistas[obj].OcultaAlParar {
		t.Fatal("setHidesWhenStopped: 1 no fijó true")
	}
	t.Logf("indicador-roundtrip: start/stop/setAnimating/isAnimating y hidesWhenStopped por dispatch real")
}

// TestIndicadorFaseB53: sin avanzar pasos el frame es estable
// (renders idénticos); tras avanzar pasos suficientes (10 = un
// bucket de fase declarado) la fase avanza un paso y el píxel del
// radio superior cambia a su nuevo brillo derivado.
func TestIndicadorFaseB53(t *testing.T) {
	m, obj := crearIndicadorB53(t, true)
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)

	s1 := m.HLE.RenderizarVistas()
	s2 := m.HLE.RenderizarVistas()
	if !bytes.Equal(s1.Pixeles, s2.Pixeles) {
		t.Fatal("sin avanzar pasos dos renders difieren (la fase debe ser estable)")
	}
	// Radio 0 hacia arriba: centro (60,60), punto a t=35 ⇒ (60,25).
	antes := s1.Pixel(60, 25)
	if esperado := brilloEsperadoB53(faseIndicador(m.Pasos), 0); antes != esperado {
		t.Fatalf("fase inicial: (60,25)=%v, esperado el brillo derivado %v", antes, esperado)
	}

	avanzarPasosB47(m, int(pasosPorFaseIndicador))
	if m.HLE.Pasos != m.Pasos {
		t.Fatalf("espejo de pasos roto: HLE.Pasos=%d Maquina.Pasos=%d", m.HLE.Pasos, m.Pasos)
	}
	s3 := m.HLE.RenderizarVistas()
	despues := s3.Pixel(60, 25)
	if esperado := brilloEsperadoB53(faseIndicador(m.Pasos), 0); despues != esperado {
		t.Fatalf("tras avanzar: (60,25)=%v, esperado el brillo derivado %v", despues, esperado)
	}
	if despues == antes {
		t.Fatalf("la fase no cambió tras avanzar %d pasos: (60,25)=%v en ambos", pasosPorFaseIndicador, antes)
	}
	if bytes.Equal(s1.Pixeles, s3.Pixeles) {
		t.Fatal("los frames en fases distintas son idénticos")
	}
	t.Logf("indicador-fase: estable sin pasos; tras +%d pasos el radio superior pasa de %v a %v",
		pasosPorFaseIndicador, antes, despues)
}

// TestIndicadorParadoB53: parado con hidesWhenStopped=true (defecto)
// no se pintan radios (queda la pista); con false se pinta estático
// en fase 0 declarado (cabeza blanca arriba aunque la fase vigente
// derivada de Pasos ya haya avanzado).
func TestIndicadorParadoB53(t *testing.T) {
	m, obj := crearIndicadorB53(t, true)
	pista := ColorVista2D("UIActivityIndicatorView", obj)
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)
	enviarMensajeHLE(t, m, obj, "stopAnimating", 0, 0, 0)
	s := m.HLE.RenderizarVistas()
	if got := s.Pixel(60, 25); got != pista {
		t.Fatalf("parado con hides=true: (60,25)=%v, esperado la pista sin radios", got)
	}

	avanzarPasosB47(m, 10) // fase vigente distinta de 0, pero parado manda la fase 0 declarada
	enviarMensajeHLE(t, m, obj, "setHidesWhenStopped:", 0, 0, 0)
	s2 := m.HLE.RenderizarVistas()
	if got := s2.Pixel(60, 25); got != ColorTexto2D {
		t.Fatalf("parado con hides=false: (60,25)=%v, esperado cabeza de fase 0 (blanco)", got)
	}
	t.Logf("indicador-parado: hides=true oculta los radios; hides=false pinta fase 0 estática")
}

// TestIndicadorSinFrameB53: alloc sin initWithFrame: rect a cero
// declarado; los selectores operan igual y pintar no rompe.
func TestIndicadorSinFrameB53(t *testing.T) {
	m, obj := crearIndicadorB53(t, false)
	if animandoB53(t, m, obj) {
		t.Fatal("isAnimating sin frame = true, esperado false")
	}
	if !ocultaAlPararB53(t, m, obj) {
		t.Fatal("hidesWhenStopped sin frame/vista = false, esperado el defecto true")
	}
	enviarMensajeHLE(t, m, obj, "startAnimating", 0, 0, 0)
	if !animandoB53(t, m, obj) {
		t.Fatal("startAnimating sin frame no fijó el estado")
	}
	vista := m.HLE.Vistas[obj]
	if vista == nil {
		t.Fatal("sin frame la vista no existe tras startAnimating")
	}
	if vista.Rect != [4]float32{0, 0, 0, 0} {
		t.Fatalf("rect sin frame = %v, esperado cero declarado", vista.Rect)
	}
	_ = m.HLE.RenderizarVistas() // no debe romper
	t.Logf("indicador-sinframe: rect cero declarado y estado operativo")
}
