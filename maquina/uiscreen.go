package maquina

import "math"

// UIScreen modelado por perfil de dispositivo (B3).
//
// La fuente de verdad es el perfil que fija el host con
// ConfigurarPantalla(ancho, alto) (gl.go): si no se configuró, rige el
// perfil por defecto heredado del HLE (320x480, el lienzo inicial). La
// orientación la expone ConfigurarOrientacionPantalla ("portrait" por
// defecto, "landscape" intercambia ancho/alto en los bounds). Escala
// fija 1 (puntos == píxeles del lienzo modelado).
//
// Contrato Ω para apps y para C/B4:
//   - `[UIScreen mainScreen]` devuelve siempre la misma instancia.
//   - `bounds` = BoundsPantalla(): {0, 0, ancho, alto} del perfil.
//   - `applicationFrame` = bounds menos la barra de estado (20 pt).
//   - `scale` = 1.
const (
	pantallaDefectoAncho = 320
	pantallaDefectoAlto  = 480
	barraEstadoPuntos    = 20
)

// BoundsPantalla devuelve el CGRect de la pantalla según el perfil vigente.
func (e *EstadoHLE) BoundsPantalla() [4]float32 {
	ancho := float32(pantallaDefectoAncho)
	alto := float32(pantallaDefectoAlto)
	if e.AnchoDispositivo > 0 && e.AltoDispositivo > 0 {
		ancho = float32(e.AnchoDispositivo)
		alto = float32(e.AltoDispositivo)
	}
	if e.OrientacionPantalla == "landscape" {
		ancho, alto = alto, ancho
	}
	return [4]float32{0, 0, ancho, alto}
}

// ApplicationFramePantalla es bounds menos la barra de estado superior.
func (e *EstadoHLE) ApplicationFramePantalla() [4]float32 {
	r := e.BoundsPantalla()
	r[3] -= barraEstadoPuntos
	if r[3] < 0 {
		r[3] = 0
	}
	return r
}

// ConfigurarOrientacionPantalla fija la orientación del perfil:
// "portrait" o "landscape"; cualquier otro valor se ignora.
func (e *EstadoHLE) ConfigurarOrientacionPantalla(orientacion string) {
	if orientacion == "portrait" || orientacion == "landscape" {
		e.OrientacionPantalla = orientacion
	}
}

// PantallaPrincipal devuelve (creándolo una vez) el singleton UIScreen.
func (e *EstadoHLE) PantallaPrincipal() uint32 {
	if e.PantallaUIScreen == 0 {
		objeto := e.SiguienteObj
		e.SiguienteObj += 0x10
		e.Instancias[objeto] = "UIScreen"
		e.PantallaUIScreen = objeto
	}
	return e.PantallaUIScreen
}

// esPantallaUIScreen indica si el objeto es el singleton de pantalla.
func (e *EstadoHLE) esPantallaUIScreen(objeto uint32) bool {
	return objeto != 0 && objeto == e.PantallaUIScreen
}

// escribirCGRectSret escribe un CGRect (x, y, ancho, alto) en el destino
// sret si cabe en la memoria emulada.
func (m *Maquina) escribirCGRectSret(destino uint32, rect [4]float32) bool {
	if uint64(destino)+16 > uint64(m.Memoria.Tamano()) {
		return false
	}
	for i, v := range rect {
		m.Memoria.Escribir32(destino+uint32(i*4), math.Float32bits(v))
	}
	return true
}
