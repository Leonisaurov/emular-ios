package maquina

import "math"

// UIScreen modelado por perfil de dispositivo (B3; escala en B9).
//
// Separación puntos/píxeles (B9): ConfigurarPantalla(ancho, alto) (gl.go)
// fija las dimensiones en PÍXELES del dispositivo (así las usa el
// viewport/framebuffer GL). La escala del perfil (EscalaPantallaEfectiva:
// 1 por defecto, 2/3 en perfiles retina vía ConfigurarPerfilPantalla o
// ConfigurarEscalaPantalla) NO cambia los puntos: bounds y
// applicationFrame se devuelven en PUNTOS (píxeles/escala), y `scale`
// devuelve la escala. Sin perfil configurado rigen los puntos por
// defecto 320x480 (sus píxeles son puntos*escala). La orientación la
// expone ConfigurarOrientacionPantalla ("portrait" por defecto,
// "landscape" intercambia ancho/alto en puntos y en píxeles).
//
// Contrato Ω para apps y para C/B4:
//   - `[UIScreen mainScreen]` devuelve siempre la misma instancia.
//   - `bounds` = BoundsPantalla(): {0, 0, ancho, alto} en PUNTOS.
//   - `applicationFrame` = bounds menos la barra de estado (20 pt).
//   - `scale` = EscalaPantallaEfectiva() (1 salvo perfil retina).
const (
	pantallaDefectoAncho = 320
	pantallaDefectoAlto  = 480
	barraEstadoPuntos    = 20
)

// EscalaPantallaEfectiva es la escala del perfil en píxeles por punto:
// la declarada (1, 2 o 3) o 1 si no se declaró ninguna válida.
func (e *EstadoHLE) EscalaPantallaEfectiva() float32 {
	if escalaValida(e.EscalaPantalla) {
		return e.EscalaPantalla
	}
	return 1
}

func escalaValida(escala float32) bool {
	return escala == 1 || escala == 2 || escala == 3
}

// ConfigurarEscalaPantalla fija la escala del perfil (1, 2 o 3 píxeles
// por punto). Cualquier otro valor (0, negativo, fraccionario, NaN) se
// ignora y se conserva la escala vigente.
func (e *EstadoHLE) ConfigurarEscalaPantalla(escala float32) {
	if escalaValida(escala) {
		e.EscalaPantalla = escala
	}
}

// ConfigurarPerfilPantalla fija el perfil completo: dimensiones en
// PÍXELES (las aplica ConfigurarPantalla de gl.go) más escala en
// píxeles por punto. Una escala inválida no se aplica (queda la
// vigente); las dimensiones siguen la validación de ConfigurarPantalla.
func (e *EstadoHLE) ConfigurarPerfilPantalla(anchoPixeles, altoPixeles uint32, escala float32) {
	e.ConfigurarPantalla(anchoPixeles, altoPixeles)
	e.ConfigurarEscalaPantalla(escala)
}

// DimensionesPixelesPantalla devuelve el tamaño del lienzo en PÍXELES
// según el perfil (dispositivo configurado o puntos por defecto ×
// escala), ya intercambiado si la orientación es landscape.
func (e *EstadoHLE) DimensionesPixelesPantalla() (ancho, alto int) {
	if e.AnchoDispositivo > 0 && e.AltoDispositivo > 0 {
		ancho, alto = int(e.AnchoDispositivo), int(e.AltoDispositivo)
	} else {
		escala := e.EscalaPantallaEfectiva()
		ancho = int(float32(pantallaDefectoAncho) * escala)
		alto = int(float32(pantallaDefectoAlto) * escala)
	}
	if e.OrientacionPantalla == "landscape" {
		ancho, alto = alto, ancho
	}
	return ancho, alto
}

// BoundsPantalla devuelve el CGRect de la pantalla en PUNTOS según el
// perfil vigente (píxeles/escala; por defecto 320x480 puntos).
func (e *EstadoHLE) BoundsPantalla() [4]float32 {
	anchoPx, altoPx := e.DimensionesPixelesPantalla()
	escala := e.EscalaPantallaEfectiva()
	return [4]float32{0, 0, float32(anchoPx) / escala, float32(altoPx) / escala}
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

func minF32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// escribirPar2DSret escribe un par de floats (CGSize/CGPoint, 8 bytes)
// en el destino sret si cabe en la memoria emulada.
func (m *Maquina) escribirPar2DSret(destino uint32, a, b float32) bool {
	if uint64(destino)+8 > uint64(m.Memoria.Tamano()) {
		return false
	}
	m.Memoria.Escribir32(destino, math.Float32bits(a))
	m.Memoria.Escribir32(destino+4, math.Float32bits(b))
	return true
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
