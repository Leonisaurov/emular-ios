package maquina

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"strconv"
	"strings"
)

// formatoValorStepper (B32): el valor del stepper como texto corto
// (25 → «25», 2.5 → «2.5»); lo que no quepa en la fuente 5×7 avanza
// en blanco como cualquier carácter sin tabla.
func formatoValorStepper(valor float32) string {
	return strconv.FormatFloat(float64(valor), 'f', -1, 32)
}

// Pintura software de la jerarquía de vistas (B5, sin glifos todavía).
//
// PintarVistas2D consume InstantaneaVistas() (vistas.go) y rellena los
// rects/fondos de cada vista en un buffer RGBA propio. NO toca el camino
// GL del juego (maquina/gl*.go es de C): nadie llama aún desde
// producción; el gancho en presentarCuadro lo pondrá C en C3 llamando a
// `e.PintarVistas2D(e.Framebuffer, e.Ancho, e.Alto)` (o a
// PintarJerarquiaEn con una instantánea ya tomada) antes del hash.
//
// Colores: NO son colores de UIKit (no se inventa ninguno). Cada vista
// recibe un color opaco determinista derivado SOLO de su clase y su
// identidad de objeto por FNV-1a (ver ColorVista2D): misma vista =>
// mismo color entre ejecuciones; distinta identidad => color distinto
// salvo colisión de hash. Es una superficie de depuración del modelo,
// no una apariencia iOS.
//
// Texto (B8): los glifos salen de la tabla propia 5x7 de fuente2d.go
// (dibujados en código, sin atlas de bundle). Se pinta `Texto` de cada
// vista y `Titulo` de cada botón DENTRO de su rect, con recorte al rect
// y al buffer: UILabel alineada a la izquierda (con 2*escala de
// padding) y UIButton centrada, ambas centradas en vertical; escala 2
// si el texto cabe a esa escala, si no 1. Carácter sin tabla: avanza en
// blanco (nunca se inventa un glifo). Color de texto fijo blanco opaco
// (ColorTexto2D), elección de esta superficie, no de UIKit. El gancho
// de producción ya existe en main vía C4 (presentarDatos); esta rama
// no toca gl.go.
//
// UITextView (B28): entra por el MISMO camino que la UILabel
// multilínea (sin rama propia): su clase lo hace multilínea por
// definición (ilimitado), con el mismo wrap por palabras/interlineado
// —y el mismo colapso de espacios repetidos de B11 en multilínea— y
// el mismo recorte. Editable/selección: fuera de alcance declarado.
//
// UITextField (B12): siempre una línea. Con `Texto` vacío se pinta el
// `Placeholder` tal cual (y sin cursor); con texto real se pinta el
// texto —o tantos '•' como caracteres si `Secure`— y un cursor básico
// tras el último carácter visible, recortado al rect del campo. Sin
// parpadeo ni selección en este modelo.
//
// Reglas de pintado (las mismas que el contrato anuncia para C):
//   - Orden: el de InstantaneaVistas (padres antes que hijos): un hijo
//     pinta sobre su padre en los solapes.
//   - Oculto efectivo: una vista con ancestro oculto no pinta (ni ella
//     ni su subárbol), como en el hit-test. Se calcula siguiendo la
//     cadena de padres de cada vista (B6): no depende del orden de la
//     lista ni de los niveles declarados.
//   - Ventana no visible: si hay ventana clave conocida y no es visible
//     (`VentanaVisible=false`), no se pinta nada. Sin clave conocida se
//     pinta lo visible (fail-open de ventana desconocida, como el
//     hit-test).
//   - Con ventana clave conocida, sólo pinta el subárbol de esa ventana
//     (raíz de la cadena de padres); sin clave conocida, todo lo visible.
//   - Modal (B23): los subárboles de `Modales` no se pintan en la
//     pasada base; se pintan después, en orden de apilado, cada uno
//     recortado a su Rect (una modal a pantalla completa tapa la
//     base; una parcial deja ver la base fuera de su rect).
//   - Nav (B24): los subárboles de `NavRoots` tampoco van en la base;
//     sólo se pinta el top de cada pila (`NavTops`), encima de la
//     base y debajo de las modales, recortado a su Rect.
//   - Rects recortados al buffer; coords fijadas con truncamiento.
//     Los rects del contrato están en PUNTOS: con escala de perfil
//     (B9) se multiplican por la escala entero (bloques enteros, sin
//     suavizado) y el buffer destino debe ser en píxeles. A escala 1
//     el resultado es el de B5/B8.

// ColorVista2D es la correspondencia color declarado: FNV-1a(clase, 0x00,
// objeto en little-endian) y RGBA = (bits 31..24, 23..16, 15..8, 255).
func ColorVista2D(clase string, objeto uint32) [4]uint8 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(clase))
	_, _ = h.Write([]byte{0})
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], objeto)
	_, _ = h.Write(buf[:])
	v := h.Sum32()
	return [4]uint8{byte(v >> 24), byte(v >> 16), byte(v >> 8), 0xFF}
}

// Superficie2D es un buffer RGBA propio con sus dimensiones, para
// consumidores que no tengan un framebuffer a mano (tests, C3 si quiere
// una superficie separada antes de componer).
type Superficie2D struct {
	Pixeles []byte // RGBA, filas desde arriba, Ancho*Alto*4
	Ancho   int
	Alto    int
}

// Pixel devuelve el RGBA de (x, y); fuera de la superficie, (0,0,0,0).
func (s *Superficie2D) Pixel(x, y int) [4]uint8 {
	if s == nil || x < 0 || y < 0 || x >= s.Ancho || y >= s.Alto {
		return [4]uint8{}
	}
	i := (y*s.Ancho + x) * 4
	return [4]uint8{s.Pixeles[i], s.Pixeles[i+1], s.Pixeles[i+2], s.Pixeles[i+3]}
}

// RenderizarVistas crea una superficie nueva con el tamaño en PÍXELES
// del perfil (puntos × escala, B9) y pinta en ella la jerarquía vigente.
func (e *EstadoHLE) RenderizarVistas() *Superficie2D {
	ancho, alto := e.DimensionesPixelesPantalla()
	s := &Superficie2D{Pixeles: make([]byte, ancho*alto*4), Ancho: ancho, Alto: alto}
	e.PintarVistas2D(s.Pixeles, ancho, alto)
	return s
}

// PintarVistas2D pinta la jerarquía vigente del HLE sobre destino
// (RGBA en PÍXELES, ancho*alto*4) con la escala del perfil. Es el punto
// de consumo de C3/C4: `e.PintarVistas2D(e.Framebuffer, e.Ancho,
// e.Alto)` desde presentarCuadro, antes de presentar/hashear el cuadro.
func (e *EstadoHLE) PintarVistas2D(destino []byte, ancho, alto int) {
	PintarJerarquiaEnEscala(destino, ancho, alto, e.InstantaneaVistas(), e.EscalaPantallaEfectiva())
}

// PintarJerarquiaEn pinta una instantánea ya tomada sobre un buffer dado
// a escala 1 (puntos == píxeles; compatible con los volcados B5/B8).
// Si el buffer es menor que ancho*alto*4 no hace nada.
func PintarJerarquiaEn(destino []byte, ancho, alto int, j JerarquiaVistas) {
	PintarJerarquiaEnEscala(destino, ancho, alto, j, 1)
}

// Puntos del page control (B66, DECLARADO): paso entre centros
// 16 pt y diámetro 8 pt; la página actual se pinta en blanco
// (ColorTexto2D) y las demás con el derivado
// ColorVista2D("UIPageControl#off") (no son colores de UIKit).
const (
	pasoPuntoPaginaPuntos     = 16
	diametroPuntoPaginaPuntos = 8
)

// pintarIndicador2D (B53) dibuja el indicador como fasesIndicador
// radios de 1 px desde el 35% del radio al borde, con el radio 0
// apuntando hacia arriba; el brillo de cada radio decrece con su
// edad tras la cabeza de la fase: 255-edad*pasoBrilloIndicador
// (declarado). Muestreo por píxel entero a lo largo de cada radio,
// recortado por clipPx como el resto.
func pintarIndicador2D(destino []byte, ancho, alto int, rectPx [4]float32, clipPx [4]float32, fase int) {
	radio := rectPx[2]
	if rectPx[3] < radio {
		radio = rectPx[3]
	}
	radio /= 2
	if radio <= 0 {
		return
	}
	cx := rectPx[0] + rectPx[2]/2
	cy := rectPx[1] + rectPx[3]/2
	for i := 0; i < fasesIndicador; i++ {
		edad := (fase - i) % fasesIndicador
		if edad < 0 {
			edad += fasesIndicador
		}
		brillo := uint8(255 - edad*pasoBrilloIndicador)
		ang := -math.Pi/2 + float64(i)*2*math.Pi/float64(fasesIndicador)
		cosA, sinA := math.Cos(ang), math.Sin(ang)
		for t := radio * 0.35; t <= radio; t++ {
			x := cx + float32(cosA)*t
			y := cy + float32(sinA)*t
			rellenarRect2D(destino, ancho, alto, [4]float32{float32(int(x)), float32(int(y)), 1, 1},
				[4]uint8{brillo, brillo, brillo, 0xFF}, clipPx)
		}
	}
}

// PintarJerarquiaEnEscala pinta como PintarJerarquiaEn pero convirtiendo
// los rects (puntos) a píxeles del buffer con escalaPantalla píxeles por
// punto (2 en retina): rects y glifos se escalan en bloques enteros sin
// suavizado. Una escala <1, NaN o no finita se trata como 1; una
// fraccionaria se trunca a su entero (>=1).
func PintarJerarquiaEnEscala(destino []byte, ancho, alto int, j JerarquiaVistas, escalaPantalla float32) {
	esc := 1
	if escalaPantalla >= 1 {
		esc = int(escalaPantalla)
	}
	if ancho <= 0 || alto <= 0 || len(destino) < ancho*alto*4 {
		return
	}
	// Ventana clave conocida pero NO visible: no se pinta nada (B6).
	// En producción Ventana/VentanaVisible van juntas (makeKeyAndVisible
	// fija ambas, dyld.go); sin clave conocida se pinta lo visible.
	if j.Ventana != 0 && !j.VentanaVisible {
		return
	}
	porObjeto := make(map[uint32]VistaPlana, len(j.Vistas))
	for _, v := range j.Vistas {
		porObjeto[v.Objeto] = v
	}
	// Oculto efectivo siguiendo la cadena de padres de cada vista (B6):
	// independiente del orden de la lista y de Nivel. Un ciclo o un
	// ancestro no modelado corta la cadena sin ocultar por lo desconocido
	// (fail-open del pintor, B7): pintar los rects de un árbol corrupto es
	// inocuo (superficie de depuración). ASIMETRÍA deliberada con el
	// hit-test (botonAlcanzable en dyld.go), que ante un ciclo NO despacha:
	// entregar una acción de app sobre una jerarquía corrupta sí tiene
	// efecto observable, así que allí se cierra (fail-closed).
	oculto := make(map[uint32]bool, len(j.Vistas))
	for _, v := range j.Vistas {
		visitados := map[uint32]bool{}
		actual := v
		efectivo := false
		for {
			efectivo = efectivo || actual.Oculto
			visitados[actual.Objeto] = true
			padre, ok := porObjeto[actual.Padre]
			if actual.Padre == 0 || !ok || visitados[actual.Padre] {
				break
			}
			actual = padre
		}
		oculto[v.Objeto] = efectivo
	}
	raizDe := func(v VistaPlana) uint32 {
		visitados := map[uint32]bool{v.Objeto: true}
		actual := v
		for actual.Padre != 0 {
			padre, ok := porObjeto[actual.Padre]
			if !ok || visitados[actual.Padre] {
				break
			}
			visitados[actual.Padre] = true
			actual = padre
		}
		return actual.Objeto
	}
	// Orden de pintado: pre-order del árbol (padre, luego hijos en el
	// orden de Subvistas = orden de addSubview:), no el de la lista del
	// contrato (Nivel, Objeto). Lo no alcanzado (ciclos/huérfanos de
	// Subvistas) se pinta al final en orden del contrato.
	orden := make([]VistaPlana, 0, len(j.Vistas))
	visitados := make(map[uint32]bool, len(j.Vistas))
	var visitar func(v VistaPlana)
	visitar = func(v VistaPlana) {
		if visitados[v.Objeto] {
			return
		}
		visitados[v.Objeto] = true
		orden = append(orden, v)
		for _, hijoObj := range v.Subvistas {
			if hijo, ok := porObjeto[hijoObj]; ok && hijo.Padre == v.Objeto {
				visitar(hijo)
			}
		}
	}
	for _, v := range j.Vistas {
		if _, tienePadre := porObjeto[v.Padre]; v.Padre == 0 || !tienePadre {
			visitar(v)
		}
	}
	for _, v := range j.Vistas {
		visitar(v) // restos (ciclos): en orden del contrato
	}
	// Transformada de cada vista (B13): desplazamiento acumulado de los
	// UIScrollView ancestros (-contentOffset de cada uno) y clip en
	// píxeles = intersección de los viewports de esos scroll (el buffer
	// si no hay ninguno). Un ciclo corta la cadena (fail-open).
	clipBuffer := [4]float32{0, 0, float32(ancho), float32(alto)}
	var transformadaDe func(v VistaPlana, camino map[uint32]bool) (float32, float32, [4]float32)
	transformadaDe = func(v VistaPlana, camino map[uint32]bool) (float32, float32, [4]float32) {
		padre, ok := porObjeto[v.Padre]
		if v.Padre == 0 || !ok || camino[v.Objeto] {
			return 0, 0, clipBuffer
		}
		camino[v.Objeto] = true
		dx, dy, clip := transformadaDe(padre, camino)
		if padre.Clase == "UIScrollView" {
			// Viewport del padre en coords raíz: su rect desplazado por
			// el acumulado de SUS ancestros (dx,dy aún sin el suyo).
			vp := [4]float32{(padre.Rect[0] + dx) * float32(esc),
				(padre.Rect[1] + dy) * float32(esc),
				padre.Rect[2] * float32(esc), padre.Rect[3] * float32(esc)}
			dx -= padre.ContentOffsetX
			dy -= padre.ContentOffsetY
			clip = interseccionRectPx(clip, vp)
		}
		return dx, dy, clip
	}
	// Modal (B23): subárboles presentados (pre-order desde cada raíz
	// de Modales, con el mismo criterio Padre==padre de `visitar`).
	// La pasada base los excluye SIEMPRE (aunque cuelguen de la
	// ventana en Padre/Subvistas) y la pasada modal los pinta
	// encima, en orden de apilado, recortados al rect de SU raíz:
	// una modal a pantalla completa tapa la base en toda la
	// pantalla; una parcial deja ver la base fuera de su rect.
	subarbolDe := func(raizObj uint32) []VistaPlana {
		raiz, ok := porObjeto[raizObj]
		if !ok {
			return nil
		}
		salida := []VistaPlana{}
		vistos := map[uint32]bool{}
		var recorrer func(w VistaPlana)
		recorrer = func(w VistaPlana) {
			if vistos[w.Objeto] {
				return
			}
			vistos[w.Objeto] = true
			salida = append(salida, w)
			for _, hijoObj := range w.Subvistas {
				if hijo, ok := porObjeto[hijoObj]; ok && hijo.Padre == w.Objeto {
					recorrer(hijo)
				}
			}
		}
		recorrer(raiz)
		return salida
	}
	enModal := make(map[uint32]bool)
	for _, raizObj := range j.Modales {
		for _, w := range subarbolDe(raizObj) {
			enModal[w.Objeto] = true
		}
	}
	// Nav (B24): todos los subárboles de pila quedan fuera de la base;
	// sólo se pinta el top de cada pila (pasada propia más abajo).
	enNav := make(map[uint32]bool)
	for _, raizObj := range j.NavRoots {
		for _, w := range subarbolDe(raizObj) {
			enNav[w.Objeto] = true
		}
	}
	// pintarUna pinta UNA vista (su fondo y su contenido especial), con
	// el clip de scroll de siempre intersectado con clipLimite (para
	// la base, el buffer; para una modal, el rect de su raíz).
	pintarUna := func(v VistaPlana, clipLimite [4]float32) {
		dxPt, dyPt, clipPx := transformadaDe(v, map[uint32]bool{})
		clipPx = interseccionRectPx(clipPx, clipLimite)
		rectEffPt := [4]float32{v.Rect[0] + dxPt, v.Rect[1] + dyPt, v.Rect[2], v.Rect[3]}
		rectPx := [4]float32{rectEffPt[0] * float32(esc), rectEffPt[1] * float32(esc), rectEffPt[2] * float32(esc), rectEffPt[3] * float32(esc)}
		if v.Clase == "UIAlertController" {
			// Alerta (B36): caja CENTRADA en pantalla derivada del
			// tamaño del Rect (el origen del Rect no manda; al
			// presentar ya se centró igual en el modelo). Sin frame
			// (tamaño 0) no se pinta nada. Scroll ancestro no aplica
			// (es modal: sin dx/dy). Contenido: título y mensaje
			// multilínea con el camino compartido, botones en fila
			// inferior a ancho entero (franja resto sin botón).
			anchoCaja, altoCaja := rectEffPt[2], rectEffPt[3]
			if anchoCaja <= 0 || altoCaja <= 0 {
				return
			}
			cajaPt := [4]float32{
				j.Pantalla[0] + (j.Pantalla[2]-anchoCaja)/2,
				j.Pantalla[1] + (j.Pantalla[3]-altoCaja)/2,
				anchoCaja, altoCaja,
			}
			cajaPx := [4]float32{cajaPt[0] * float32(esc), cajaPt[1] * float32(esc), cajaPt[2] * float32(esc), cajaPt[3] * float32(esc)}
			clipCaja := interseccionRectPx(clipPx, cajaPx)
			rellenarRect2D(destino, ancho, alto, cajaPx, ColorVista2D(v.Clase, v.Objeto), clipCaja)
			banda := func(yOff, alto float32) [4]float32 {
				return [4]float32{cajaPt[0] + alertaMargen, cajaPt[1] + yOff, cajaPt[2] - 2*alertaMargen, alto}
			}
			if v.AlertaTitulo != "" {
				pintarTexto2D(destino, ancho, alto, banda(alertaTituloY, alertaTituloAlto), v.AlertaTitulo, true, esc, clipCaja, -1)
			}
			if v.AlertaMensaje != "" {
				pintarTexto2D(destino, ancho, alto, banda(alertaMensajeY, alertaMensajeAlto), v.AlertaMensaje, false, esc, clipCaja, -1)
			}
			n := len(v.AlertaBotones)
			if n > 0 {
				segW := float32(int(cajaPt[2]) / n)
				botY := cajaPt[1] + cajaPt[3] - alertaBotonesMargI - alertaBotonesAlto
				for i, titulo := range v.AlertaBotones {
					botPt := [4]float32{cajaPt[0] + float32(i)*segW, botY, segW, alertaBotonesAlto}
					botPx := [4]float32{botPt[0] * float32(esc), botPt[1] * float32(esc), botPt[2] * float32(esc), botPt[3] * float32(esc)}
					rellenarRect2D(destino, ancho, alto, botPx, ColorVista2D("UIAlertController#btn", v.Objeto), clipCaja)
					if titulo != "" {
						pintarTexto2D(destino, ancho, alto, botPt, titulo, true, esc, clipCaja, 1)
					}
				}
			}
			return
		}
		rellenarRect2D(destino, ancho, alto, rectPx, ColorVista2D(v.Clase, v.Objeto), clipPx)
		if v.Clase == "UISwitch" {
			// Switch (B14): el fondo ya pintado es el track (color
			// derivado B5, no de UIKit); el thumb es un cuadrado del
			// alto del rect en blanco (ColorTexto2D) a la izquierda
			// (off) o pegado a la derecha (on), recortado como el resto.
			lado := rectPx[2]
			if rectPx[3] < lado {
				lado = rectPx[3]
			}
			thumbX := rectPx[0]
			if v.SwitchOn {
				thumbX = rectPx[0] + rectPx[2] - lado
			}
			rellenarRect2D(destino, ancho, alto,
				[4]float32{thumbX, rectPx[1], lado, rectPx[3]}, ColorTexto2D, clipPx)
			return
		}
		if v.Clase == "UIImageView" && v.Imagen != nil {
			// Imagen escalada al rect (B18): muestreo por bloques
			// enteros (punto más cercano, sin suavizado), recorte al rect
			// efectivo y al clip del viewport/scroll como el resto.
			pintarImagen2D(destino, ancho, alto, rectPx, clipPx, v.Imagen)
			return
		}
		if v.Clase == "UINavigationBar" {
			// Título del item centrado (B19); los botones laterales ya
			// pintan como botones en sus huecos. Sin título: sólo fondo.
			if v.TituloItem != "" {
				pintarTexto2D(destino, ancho, alto, rectEffPt, v.TituloItem, true, esc, clipPx, 1)
			}
			return
		}
		if v.Clase == "UITabBar" {
			// Items (B20): el seleccionado lleva su color derivado
			// UITabBarItem (declarado, no de UIKit) como fondo del
			// hueco; título centrado por hueco y badge arriba a la
			// derecha si lo hay. Sin items: sólo el fondo de la barra.
			for _, it := range v.TabItems {
				if it.Seleccionado {
					rellenarRect2D(destino, ancho, alto,
						[4]float32{(it.Rect[0] + dxPt) * float32(esc), (it.Rect[1] + dyPt) * float32(esc),
							it.Rect[2] * float32(esc), it.Rect[3] * float32(esc)},
						ColorVista2D("UITabBarItem", it.Objeto), clipPx)
				}
				rectHueco := [4]float32{it.Rect[0] + dxPt, it.Rect[1] + dyPt, it.Rect[2], it.Rect[3]}
				if it.Titulo != "" {
					pintarTexto2D(destino, ancho, alto, rectHueco, it.Titulo, true, esc, clipPx, 1)
				}
				if it.Badge != "" {
					badge := [4]float32{rectHueco[0] + rectHueco[2] - 24, rectHueco[1] + 1, 22, 12}
					pintarTexto2D(destino, ancho, alto, badge, it.Badge, true, esc, clipPx, 1)
				}
			}
			return
		}
		if v.Clase == "UITableView" {
			// Filas (B21): rect aplicado con el desplazamiento del
			// scroll ancestro y recorte al rect/viewport como el resto.
			// Seleccionada: fondo derivado ColorVista2D("UITableView#sel")
			// (declarado, no de UIKit); separador de 1px*escala en blanco
			// (ColorTexto2D) en el borde inferior de cada fila.
			// C1: cada fila se intersecta con rectPx de la tabla antes de
			// pintar (fondo, texto y separador): las filas más allá del
			// alto de la tabla no desbordan su rect aunque quepan en el
			// clip del ancestro/buffer.
			clipFilas := interseccionRectPx(clipPx, rectPx)
			for _, f := range v.Filas {
				rectFilaPt := [4]float32{f.Rect[0] + dxPt, f.Rect[1] + dyPt, f.Rect[2], f.Rect[3]}
				rectFilaPx := [4]float32{rectFilaPt[0] * float32(esc), rectFilaPt[1] * float32(esc),
					rectFilaPt[2] * float32(esc), rectFilaPt[3] * float32(esc)}
				if f.EsCabecera {
					// Cabecera de sección (B22): fondo derivado propio
					// (declarado, no de UIKit ni de fila).
					rellenarRect2D(destino, ancho, alto, rectFilaPx,
						ColorVista2D("UITableView#hdr", v.Objeto), clipFilas)
				}
				if f.Seleccionada {
					rellenarRect2D(destino, ancho, alto, rectFilaPx,
						ColorVista2D("UITableView#sel", v.Objeto), clipFilas)
				}
				if f.Titulo != "" {
					pintarTexto2D(destino, ancho, alto, rectFilaPt, f.Titulo, false, esc, clipFilas, 1)
				}
				sep := [4]float32{rectFilaPx[0], rectFilaPx[1] + rectFilaPx[3] - float32(esc), rectFilaPx[2], float32(esc)}
				rellenarRect2D(destino, ancho, alto, sep, ColorTexto2D, clipFilas)
			}
			return
		}
		if v.Clase == "UICollectionView" {
			// Celdas (B25): rect aplicado con el desplazamiento del
			// scroll ancestro y recorte al rect de la colección como
			// en la tabla (C1 de B21: intersección con rectPx antes de
			// pintar). Texto centrado en la celda; la seleccionada
			// lleva fondo derivado ColorVista2D("UICollectionView#sel")
			// (declarado, no de UIKit) bajo su texto.
			clipCeldas := interseccionRectPx(clipPx, rectPx)
			for _, f := range v.Filas {
				rectCeldaPt := [4]float32{f.Rect[0] + dxPt, f.Rect[1] + dyPt, f.Rect[2], f.Rect[3]}
				rectCeldaPx := [4]float32{rectCeldaPt[0] * float32(esc), rectCeldaPt[1] * float32(esc),
					rectCeldaPt[2] * float32(esc), rectCeldaPt[3] * float32(esc)}
				if f.Seleccionada {
					rellenarRect2D(destino, ancho, alto, rectCeldaPx,
						ColorVista2D("UICollectionView#sel", v.Objeto), clipCeldas)
				}
				if f.Titulo != "" {
					pintarTexto2D(destino, ancho, alto, rectCeldaPt, f.Titulo, true, esc, clipCeldas, 1)
				}
			}
			return
		}
		if v.Clase == "UISlider" {
			// Slider (B30): el fondo ya pintado es la pista (color
			// derivado B5); el thumb es un cuadrado en blanco
			// (ColorTexto2D, como el del switch) de lado
			// min(ancho,alto) del rect, en la fracción proporcional
			// del valor en el rango efectivo, recortado como el resto.
			maxEff := v.SliderMaximo
			if maxEff < v.SliderMinimo {
				maxEff = v.SliderMinimo
			}
			frac := float32(0)
			if maxEff > v.SliderMinimo {
				frac = (v.SliderValor - v.SliderMinimo) / (maxEff - v.SliderMinimo)
				if frac < 0 {
					frac = 0
				} else if frac > 1 {
					frac = 1
				}
			}
			lado := rectPx[2]
			if rectPx[3] < lado {
				lado = rectPx[3]
			}
			if lado > 0 {
				thumbX := rectPx[0] + frac*(rectPx[2]-lado)
				rellenarRect2D(destino, ancho, alto,
					[4]float32{thumbX, rectPx[1], lado, rectPx[3]}, ColorTexto2D, clipPx)
			}
			return
		}
		if v.Clase == "UIProgressView" {
			// ProgressView (B51): el fondo ya pintado es la pista
			// (color derivado B5, visible en todo el rect); el
			// relleno es blanco (ColorTexto2D, como el thumb del
			// slider) desde la izquierda con ancho ENTERO
			// int(progreso × anchoPx) truncado (el resto queda
			// pista; al 100% el relleno cubre todo el ancho).
			// rectPx/clipPx ya traen scroll ancestro y escala
			// (camino compartido, sin scroll propio modelado).
			prog := v.Progreso
			if prog != prog || prog < 0 {
				prog = 0
			} else if prog > 1 {
				prog = 1
			}
			anchoRelleno := float32(int(prog * rectPx[2]))
			if anchoRelleno > 0 {
				rellenarRect2D(destino, ancho, alto,
					[4]float32{rectPx[0], rectPx[1], anchoRelleno, rectPx[3]}, ColorTexto2D, clipPx)
			}
			return
		}
		if v.Clase == "UIActivityIndicatorView" {
			// Indicador (B53): el fondo ya pintado es la pista
			// vacía; parado SIN hidesWhenStopped se pinta estático
			// en fase 0 (declarado), parado CON hides no se dibuja
			// ningún radio. rectPx/clipPx ya traen el scroll
			// ancestro y la escala (camino compartido).
			if v.IndicadorAnimando {
				pintarIndicador2D(destino, ancho, alto, rectPx, clipPx, v.IndicadorFase)
			} else if !v.IndicadorOculta {
				pintarIndicador2D(destino, ancho, alto, rectPx, clipPx, 0)
			}
			return
		}
		if v.Clase == "UIPageControl" {
			// Page control (B66): el fondo ya pintado es la pista;
			// los puntos van centrados horizontalmente en el rect
			// (paso/diámetro declarados arriba), la actual en blanco
			// y las demás en derivado «#off». rectPx/clipPx ya
			// traen scroll ancestro y escala (camino compartido).
			if v.Paginas > 0 && rectPx[2] > 0 && rectPx[3] > 0 {
				cx := rectPx[0] + rectPx[2]/2
				cy := rectPx[1] + rectPx[3]/2
				pasoPx := float32(pasoPuntoPaginaPuntos) * float32(esc)
				radioPx := int(float32(diametroPuntoPaginaPuntos) / 2 * float32(esc))
				for i := 0; i < v.Paginas; i++ {
					cxI := int(cx + (float32(i)-float32(v.Paginas-1)/2)*pasoPx)
					color := ColorVista2D("UIPageControl#off", v.Objeto)
					if i == v.PaginaActual {
						color = ColorTexto2D
					}
					for dy := -radioPx; dy <= radioPx; dy++ {
						for dx := -radioPx; dx <= radioPx; dx++ {
							if dx*dx+dy*dy <= radioPx*radioPx {
								rellenarRect2D(destino, ancho, alto,
									[4]float32{float32(cxI + dx), float32(int(cy) + dy), 1, 1}, color, clipPx)
							}
						}
					}
				}
			}
			return
		}
		if v.Clase == "UIToolbar" {
			// Toolbar (B68): el fondo ya pintado es la pista; cada
			// item ocupa ancho/n ENTERO en puntos desde la izquierda
			// y el último absorbe el resto (declarado, espejo del
			// hit-test de aplicarToolbarDesdeXY). Cada segmento
			// lleva fondo derivado distinguible
			// ColorVista2D("UIToolbar#<i>") (no es de UIKit) y su
			// título centrado como en el segmentado. Sin items: sólo
			// la pista. rectEffPt/clipPx ya traen scroll ancestro.
			n := len(v.ToolbarTitulos)
			if n > 0 && rectEffPt[2] > 0 {
				segW := float32(int(rectEffPt[2]) / n)
				for i, titulo := range v.ToolbarTitulos {
					anchoSeg := segW
					if i == n-1 {
						anchoSeg = rectEffPt[2] - segW*float32(n-1)
					}
					segPt := [4]float32{rectEffPt[0] + float32(i)*segW, rectEffPt[1], anchoSeg, rectEffPt[3]}
					segPx := [4]float32{segPt[0] * float32(esc), segPt[1] * float32(esc),
						segPt[2] * float32(esc), segPt[3] * float32(esc)}
					rellenarRect2D(destino, ancho, alto, segPx,
						ColorVista2D(fmt.Sprintf("UIToolbar#%d", i), v.Objeto), clipPx)
					if i > 0 {
						// Separador blanco de 1px*escala en el borde
						// izquierdo del segmento (declarado B68).
						rellenarRect2D(destino, ancho, alto,
							[4]float32{segPx[0], segPx[1], float32(esc), segPx[3]}, ColorTexto2D, clipPx)
					}
					if titulo != "" {
						pintarTexto2D(destino, ancho, alto, segPt, titulo, true, esc, clipPx, 1)
					}
				}
			}
			return
		}
		if v.Clase == "UIRefreshControl" {
			// RefreshControl (B74): el fondo ya pintado es la pista;
			// refrescando lleva además el derivado distinguible
			// «#on» sobre todo el rect (declarado, no de UIKit) para
			// que el estado se lea en píxeles. El título atribuido
			// (NSString resuelto en el contrato) se pinta centrado
			// siempre que esté fijado, independiente del estado
			// (declarado). rectPx/clipPx ya traen scroll ancestro.
			if v.Refrescando {
				rellenarRect2D(destino, ancho, alto, rectPx,
					ColorVista2D("UIRefreshControl#on", v.Objeto), clipPx)
			}
			if v.TituloAtr != "" {
				pintarTexto2D(destino, ancho, alto, rectEffPt, v.TituloAtr, true, esc, clipPx, 1)
			}
			return
		}
		if v.Clase == "UIStepper" {
			// Stepper (B32): el fondo ya pintado es la pista; «−»
			// centrado en la mitad izquierda y «+» en la derecha
			// (fuente 5×7 propia), y el valor actual centrado en el
			// rect (criterio declarado). Todo recortado por clipPx
			// como el resto; el borde exacto pertenece a la derecha,
			// igual que en el hit-test.
			mitad := rectEffPt[2] / 2
			izq := [4]float32{rectEffPt[0], rectEffPt[1], mitad, rectEffPt[3]}
			der := [4]float32{rectEffPt[0] + mitad, rectEffPt[1], rectEffPt[2] - mitad, rectEffPt[3]}
			pintarTexto2D(destino, ancho, alto, izq, "-", true, esc, clipPx, 1)
			pintarTexto2D(destino, ancho, alto, der, "+", true, esc, clipPx, 1)
			pintarTexto2D(destino, ancho, alto, rectEffPt, formatoValorStepper(v.SliderValor), true, esc, clipPx, 1)
			return
		}
		if v.Clase == "UISegmentedControl" {
			// Segmentado (B33): el fondo ya pintado es la pista
			// (color derivado); cada segmento ocupa ancho/n ENTERO
			// en puntos desde la izquierda y la franja derecha
			// restante no es de ningún segmento (declarado, espejo
			// del hit-test). Título centrado por segmento; el
			// seleccionado lleva fondo derivado
			// ColorVista2D("UISegmentedControl#sel") distinguible
			// bajo su título. Sin títulos: sólo la pista.
			n := len(v.SegTitulos)
			if n > 0 && rectEffPt[2] > 0 {
				segW := float32(int(rectEffPt[2]) / n)
				for i, titulo := range v.SegTitulos {
					segPt := [4]float32{rectEffPt[0] + float32(i)*segW, rectEffPt[1], segW, rectEffPt[3]}
					if i == v.SegSeleccionado {
						segPx := [4]float32{segPt[0] * float32(esc), segPt[1] * float32(esc),
							segPt[2] * float32(esc), segPt[3] * float32(esc)}
						rellenarRect2D(destino, ancho, alto, segPx,
							ColorVista2D("UISegmentedControl#sel", v.Objeto), clipPx)
					}
					if titulo != "" {
						pintarTexto2D(destino, ancho, alto, segPt, titulo, true, esc, clipPx, 1)
					}
				}
			}
			return
		}
		if v.Clase == "UIPickerView" {
			// Picker (B35): filas ya calculadas en el contrato
			// (ancho entero por componente, altoFilaPicker), texto
			// centrado en la celda y seleccionada distinguible por
			// componente con fondo derivado
			// ColorVista2D("UIPickerView#sel"), recortado al rect
			// de la vista (C1) como tabla/colección.
			clipFilas := interseccionRectPx(clipPx, rectPx)
			for _, f := range v.Filas {
				rectFilaPt := [4]float32{f.Rect[0] + dxPt, f.Rect[1] + dyPt, f.Rect[2], f.Rect[3]}
				rectFilaPx := [4]float32{rectFilaPt[0] * float32(esc), rectFilaPt[1] * float32(esc),
					rectFilaPt[2] * float32(esc), rectFilaPt[3] * float32(esc)}
				if f.Seleccionada {
					rellenarRect2D(destino, ancho, alto, rectFilaPx,
						ColorVista2D("UIPickerView#sel", v.Objeto), clipFilas)
				}
				if f.Titulo != "" {
					pintarTexto2D(destino, ancho, alto, rectFilaPt, f.Titulo, true, esc, clipFilas, 1)
				}
			}
			return
		}
		if v.Clase == "UITextField" || v.Clase == "UISearchBar" {
			// Campo de texto (B12/B31) y UISearchBar (B56, mismo
			// camino de una línea sin rama paralela): una línea
			// siempre — el almacenamiento conserva el texto
			// completo, pero el pintado muestra sólo la primera
			// línea (lo que haya tras el primer \n se recorta,
			// declarado). Con texto real seguro se pintan puntos
			// por runa de esa primera línea; vacío se pinta el
			// placeholder tal cual (también en seguro). Cursor
			// visual B12 sólo en UITextField tras texto real
			// (nunca con placeholder) — la search bar no modela
			// cursor de edición (declarado B56): ver pintarCursor2D.
			visible := v.Texto
			conCursor := visible != "" && v.Clase == "UITextField"
			if v.Secure && visible != "" {
				// Una línea (B31): la máscara cuenta sólo las runas
				// de la PRIMERA línea (el texto tras el primer \n no
				// se pinta ni se enmascara; el modelo lo conserva).
				primera := visible
				if i := strings.Index(visible, "\n"); i >= 0 {
					primera = visible[:i]
				}
				visible = strings.Repeat("•", len([]rune(primera)))
				conCursor = primera != "" && v.Clase == "UITextField"
			} else if visible == "" {
				visible = v.Placeholder
				conCursor = false
			}
			if visible != "" {
				finX, y0, escTexto := pintarTexto2D(destino, ancho, alto, rectEffPt, visible, false, esc, clipPx, 1)
				if conCursor {
					pintarCursor2D(destino, ancho, alto, rectPx, clipPx, finX, y0, escTexto, esc)
				}
			}
			return
		}
		texto := v.Texto
		if v.EsBoton && v.Titulo != "" {
			texto = v.Titulo
		}
		if texto != "" {
			// UITextView (B28) entra por ESTE MISMO camino que la
			// UILabel (sin rama propia): es multilínea por definición,
			// así que su clase manda ilimitado aunque el snapshot
			// traiga NumeroLineas 0. El ajuste por palabras colapsa
			// los espacios repetidos como en B11 multilínea.
			lineas := v.NumeroLineas
			if v.Clase == "UITextView" {
				lineas = -1
			}
			pintarTexto2D(destino, ancho, alto, rectEffPt, texto, v.EsBoton, esc, clipPx, lineas)
		}
	}
	// Pasada base: como hasta B22, sin los subárboles presentados ni
	// los de las pilas de navegación.
	for _, v := range orden {
		if oculto[v.Objeto] || enModal[v.Objeto] || enNav[v.Objeto] {
			continue
		}
		if j.Ventana != 0 && raizDe(v) != j.Ventana {
			continue
		}
		pintarUna(v, clipBuffer)
	}
	// pintarSubarbolRecortado pinta el subárbol de una raíz con su
	// rect efectivo como límite (modal B23 y top nav B24 comparten
	// la regla). El oculto efectivo se reutiliza (la cadena de Padre
	// manda, incluido ocultar la raíz).
	pintarSubarbolRecortado := func(raizObj uint32) {
		raiz, ok := porObjeto[raizObj]
		if !ok {
			return
		}
		dxR, dyR, _ := transformadaDe(raiz, map[uint32]bool{})
		rectRaizPx := [4]float32{(raiz.Rect[0] + dxR) * float32(esc), (raiz.Rect[1] + dyR) * float32(esc),
			raiz.Rect[2] * float32(esc), raiz.Rect[3] * float32(esc)}
		for _, w := range subarbolDe(raizObj) {
			if oculto[w.Objeto] {
				continue
			}
			pintarUna(w, rectRaizPx)
		}
	}
	// Pasada nav (B24): sólo el top de cada pila, encima de la base.
	// El resto de la pila queda tapado (excluido arriba, declarado).
	for _, raizObj := range j.NavTops {
		pintarSubarbolRecortado(raizObj)
	}
	// Pasada modal (B23): cada presentada encima de la anterior (y de
	// la navegación: una modal presentada tapa la pila entera).
	for _, raizObj := range j.Modales {
		pintarSubarbolRecortado(raizObj)
	}
}

// ColorTexto2D es el color fijo de los glifos en esta superficie (B8):
// blanco opaco, elección declarada de B (no un color de UIKit).
var ColorTexto2D = [4]uint8{0xFF, 0xFF, 0xFF, 0xFF}

// interlineado2D es el hueco entre líneas en unidades de glifo (×escala
// de texto): alto de línea = (7 + interlineado2D) * escala. Constante
// declarada (B11), sin inventar métricas de UIKit.
const interlineado2D = 1

// pintarTexto2D dibuja texto con la fuente 5x7 dentro de rect (en
// PUNTOS; escalaPantalla convierte a píxeles del buffer, B9).
// centrada=false: pegado a la izquierda con padding 2*escala.
// centrada=true: centrado horizontal por línea. Vertical: bloque
// multilínea centrado en el rect.
// Escala de texto: 2 si cabe a escala 2 en el rect CONTANDO el padding
// a la izquierda (sólo cuando no es centrada) —con una línea, el texto
// entero; en multilínea, la palabra más ancha—, si no 1 (y a escala 1
// aún puede recortarse por el borde derecho). Cada píxel de glifo ocupa
// escala*escalaPantalla píxeles del buffer (bloques enteros, sin
// suavizado). Ningún píxel de glifo sale del rect ni del buffer.
// maxLineas: 0→1 (defecto), <0 ilimitado, >0 máximo. Los '\n' explícitos
// siempre parten líneas. En modo multilínea el ajuste es por palabras
// al ancho interior (padding incluido): una palabra más larga que la
// línea va sola en la suya y se recorta por el borde (como B8).
// Devuelve (finX, y0, escalaTexto) de la PRIMERA línea en puntos: finX
// es el borde derecho del texto pintado (para el cursor de UITextField,
// B12); en los retornas vacíos vale (0,0,1).
func pintarTexto2D(destino []byte, ancho, alto int, rect [4]float32, texto string, centrada bool, escalaPantalla int, clipPx [4]float32, maxLineas int) (int, int, int) {
	if texto == "" {
		return 0, 0, 1
	}
	if maxLineas == 0 {
		maxLineas = 1
	}
	rx0, ry0 := int(rect[0]), int(rect[1])
	rx1, ry1 := int(rect[0]+rect[2]), int(rect[1]+rect[3])
	anchoRect, altoRect := rx1-rx0, ry1-ry0
	if anchoRect <= 0 || altoRect <= 0 {
		return 0, 0, 1
	}
	segmentos := strings.Split(texto, "\n")
	// Escala de texto (B8-condiciones extendida a multilínea: manda la
	// pieza más ancha que debe caber en una línea).
	escala := 1
	if maxLineas == 1 {
		anchoEscala2 := len([]rune(segmentos[0]))*12 - 2
		cabeEscala2 := altoRect >= 14 && anchoRect >= anchoEscala2
		if !centrada {
			cabeEscala2 = cabeEscala2 && anchoRect >= anchoEscala2+4
		}
		if cabeEscala2 {
			escala = 2
		}
	} else {
		palabraMasAncha := 0
		for _, seg := range segmentos {
			for _, pal := range strings.Fields(seg) {
				if n := len([]rune(pal)); n > palabraMasAncha {
					palabraMasAncha = n
				}
			}
		}
		anchoPalabra2 := palabraMasAncha*12 - 2
		cabeEscala2 := altoRect >= 14 && anchoRect >= anchoPalabra2
		if !centrada {
			cabeEscala2 = cabeEscala2 && anchoRect >= anchoPalabra2+4
		}
		if cabeEscala2 {
			escala = 2
		}
	}
	// Líneas finales: 1 línea = primer segmento tal cual (B8/B10);
	// multilínea = wrap por palabras de cada segmento explícito.
	var lineas []string
	if maxLineas == 1 {
		lineas = segmentos[:1]
	} else {
		anchoInterior := anchoRect
		if !centrada {
			anchoInterior -= 2 * escala
		}
		maxCeldas := anchoInterior / escala // en puntos a escala 1 por línea
		for _, seg := range segmentos {
			palabras := strings.Fields(seg)
			if len(palabras) == 0 {
				lineas = append(lineas, "")
				continue
			}
			actual := ""
			for _, pal := range palabras {
				if actual == "" {
					actual = pal
					continue
				}
				anchoActual := len([]rune(actual))*6 - 1
				anchoPal := len([]rune(pal))*6 - 1
				if anchoActual+6+anchoPal <= maxCeldas {
					actual += " " + pal
				} else {
					lineas = append(lineas, actual)
					actual = pal
				}
			}
			lineas = append(lineas, actual)
		}
		if maxLineas > 0 && len(lineas) > maxLineas {
			lineas = lineas[:maxLineas]
		}
	}
	altoBloque := 0
	if len(lineas) > 0 {
		altoBloque = len(lineas)*7*escala + (len(lineas)-1)*interlineado2D*escala
	}
	inicioY := ry0 + (altoRect-altoBloque)/2
	if inicioY < ry0 {
		inicioY = ry0
	}
	bloque := escala * escalaPantalla
	rx0px, ry0px := rx0*escalaPantalla, ry0*escalaPantalla
	rx1px, ry1px := rx1*escalaPantalla, ry1*escalaPantalla
	clipX0, clipY0 := int(clipPx[0]), int(clipPx[1])
	clipX1, clipY1 := int(clipPx[0]+clipPx[2]), int(clipPx[1]+clipPx[3])
	finX, y0 := rx0, inicioY
	if len(lineas) > 0 {
		finX = rx0 + 2*escala
		if centrada {
			finX = rx0
		}
	}
	for li, linea := range lineas {
		runasLinea := []rune(linea)
		if len(runasLinea) == 0 {
			continue
		}
		anchoLinea := len(runasLinea)*6*escala - escala
		inicioX := rx0 + 2*escala
		if centrada {
			inicioX = rx0 + (anchoRect-anchoLinea)/2
			if inicioX < rx0 {
				inicioX = rx0
			}
		}
		yLinea := inicioY + li*(7+interlineado2D)*escala
		if li == 0 {
			finX = inicioX + anchoLinea
			y0 = yLinea
		}
		for i, r := range runasLinea {
			glifo, ok := glifos5x7[r]
			if !ok {
				continue // sin tabla: avanza en blanco, no se inventa
			}
			baseX := inicioX + i*6*escala
			for gy := 0; gy < 7; gy++ {
				for gx := 0; gx < 5; gx++ {
					if glifo[gy][gx] != '#' {
						continue
					}
					for dy := 0; dy < bloque; dy++ {
						for dx := 0; dx < bloque; dx++ {
							px := (baseX+gx*escala)*escalaPantalla + dx
							py := (yLinea+gy*escala)*escalaPantalla + dy
							if px < rx0px || px >= rx1px || py < ry0px || py >= ry1px ||
								px < clipX0 || px >= clipX1 || py < clipY0 || py >= clipY1 ||
								px < 0 || py < 0 || px >= ancho || py >= alto {
								continue
							}
							j := (py*ancho + px) * 4
							destino[j], destino[j+1], destino[j+2], destino[j+3] =
								ColorTexto2D[0], ColorTexto2D[1], ColorTexto2D[2], ColorTexto2D[3]
						}
					}
				}
			}
		}
	}
	return finX, y0, escala
}

// pintarCursor2D dibuja el cursor básico de UITextField (B12): barra
// vertical de alto del glifo tras el último carácter visible (un
// unidad de escala de hueco), recortada al rect del campo en píxeles.
// Sin parpadeo ni selección: modelo mínimo declarado.
func pintarCursor2D(destino []byte, ancho, alto int, rectPx, clipPx [4]float32, finXpt, y0pt, escalaTexto, escalaPantalla int) {
	cx0 := (finXpt + escalaTexto) * escalaPantalla
	cy0 := y0pt * escalaPantalla
	cx1 := cx0 + escalaTexto*escalaPantalla
	cy1 := cy0 + 7*escalaTexto*escalaPantalla
	x0 := maxInt(maxInt(cx0, int(rectPx[0])), int(clipPx[0]))
	y0 := maxInt(maxInt(cy0, int(rectPx[1])), int(clipPx[1]))
	x1 := minInt(minInt(cx1, int(rectPx[0]+rectPx[2])), int(clipPx[0]+clipPx[2]))
	y1 := minInt(minInt(cy1, int(rectPx[1]+rectPx[3])), int(clipPx[1]+clipPx[3]))
	if x1 <= x0 || y1 <= y0 {
		return
	}
	rellenarRect2D(destino, ancho, alto,
		[4]float32{float32(x0), float32(y0), float32(x1 - x0), float32(y1 - y0)}, ColorTexto2D, clipPx)
}

// pintarImagen2D muestrea img sobre rectPx (píxeles) con bloques
// enteros sin suavizado: src = (dst-rect0)*tamImg/tamRect (división
// entera), recortado a rectPx ∩ clipPx ∩ buffer. Copia RGBA tal cual
// (sin mezcla alfa: simplificación declarada de esta superficie).
func pintarImagen2D(destino []byte, ancho, alto int, rectPx, clipPx [4]float32, img *Imagen2D) {
	if img == nil || img.Ancho <= 0 || img.Alto <= 0 || len(img.Pixeles) < img.Ancho*img.Alto*4 {
		return
	}
	x0, y0 := int(rectPx[0]), int(rectPx[1])
	w, h := int(rectPx[2]), int(rectPx[3])
	if w <= 0 || h <= 0 {
		return
	}
	dx0 := maxInt(x0, int(clipPx[0]))
	dy0 := maxInt(y0, int(clipPx[1]))
	dx1 := minInt(x0+w, int(clipPx[0]+clipPx[2]))
	dy1 := minInt(y0+h, int(clipPx[1]+clipPx[3]))
	dx0 = maxInt(dx0, 0)
	dy0 = maxInt(dy0, 0)
	dx1 = minInt(dx1, ancho)
	dy1 = minInt(dy1, alto)
	for py := dy0; py < dy1; py++ {
		sy := (py - y0) * img.Alto / h
		for px := dx0; px < dx1; px++ {
			sx := (px - x0) * img.Ancho / w
			si := (sy*img.Ancho + sx) * 4
			di := (py*ancho + px) * 4
			destino[di], destino[di+1], destino[di+2], destino[di+3] =
				img.Pixeles[si], img.Pixeles[si+1], img.Pixeles[si+2], img.Pixeles[si+3]
		}
	}
}

// interseccionRectPx devuelve la intersección (en píxeles) de dos rects
// [x,y,w,h]; si no se solapan, ancho/alto quedan a 0.
func interseccionRectPx(a, b [4]float32) [4]float32 {
	x0 := maxInt(int(a[0]), int(b[0]))
	y0 := maxInt(int(a[1]), int(b[1]))
	x1 := minInt(int(a[0]+a[2]), int(b[0]+b[2]))
	y1 := minInt(int(a[1]+a[3]), int(b[1]+b[3]))
	if x1 < x0 {
		x1 = x0
	}
	if y1 < y0 {
		y1 = y0
	}
	return [4]float32{float32(x0), float32(y0), float32(x1 - x0), float32(y1 - y0)}
}

// rellenarRect2D rellena [x,x+w) x [y,y+h) recortado al buffer y a clipPx
// (viewport del scroll contenedor, B13; el buffer entero si no hay).
func rellenarRect2D(destino []byte, ancho, alto int, rect [4]float32, color [4]uint8, clipPx [4]float32) {
	x0 := maxInt(0, maxInt(int(rect[0]), int(clipPx[0])))
	y0 := maxInt(0, maxInt(int(rect[1]), int(clipPx[1])))
	x1 := minInt(ancho, minInt(int(rect[0]+rect[2]), int(clipPx[0]+clipPx[2])))
	y1 := minInt(alto, minInt(int(rect[1]+rect[3]), int(clipPx[1]+clipPx[3])))
	if x1 <= x0 || y1 <= y0 {
		return
	}
	for y := y0; y < y1; y++ {
		fila := y * ancho * 4
		for x := x0; x < x1; x++ {
			i := fila + x*4
			destino[i], destino[i+1], destino[i+2], destino[i+3] = color[0], color[1], color[2], color[3]
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
