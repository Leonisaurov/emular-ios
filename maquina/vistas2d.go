package maquina

import (
	"encoding/binary"
	"hash/fnv"
)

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
//   - Rects recortados al buffer; coords fijadas con truncamiento
//     (puntos == píxeles, escala 1).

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

// RenderizarVistas crea una superficie nueva con el tamaño de los bounds
// del perfil y pinta en ella la jerarquía vigente.
func (e *EstadoHLE) RenderizarVistas() *Superficie2D {
	b := e.BoundsPantalla()
	ancho, alto := int(b[2]), int(b[3])
	s := &Superficie2D{Pixeles: make([]byte, ancho*alto*4), Ancho: ancho, Alto: alto}
	e.PintarVistas2D(s.Pixeles, ancho, alto)
	return s
}

// PintarVistas2D pinta la jerarquía vigente del HLE sobre destino
// (RGBA, ancho*alto*4). Es el punto de consumo previsto para C3:
// `e.PintarVistas2D(e.Framebuffer, e.Ancho, e.Alto)` desde
// presentarCuadro, antes de presentar/hashear el cuadro.
func (e *EstadoHLE) PintarVistas2D(destino []byte, ancho, alto int) {
	PintarJerarquiaEn(destino, ancho, alto, e.InstantaneaVistas())
}

// PintarJerarquiaEn pinta una instantánea ya tomada sobre un buffer dado.
// Si el buffer es menor que ancho*alto*4 no hace nada.
func PintarJerarquiaEn(destino []byte, ancho, alto int, j JerarquiaVistas) {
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
	for _, v := range orden {
		if oculto[v.Objeto] {
			continue
		}
		if j.Ventana != 0 && raizDe(v) != j.Ventana {
			continue
		}
		rellenarRect2D(destino, ancho, alto, v.Rect, ColorVista2D(v.Clase, v.Objeto))
		texto := v.Texto
		if v.EsBoton && v.Titulo != "" {
			texto = v.Titulo
		}
		if texto != "" {
			pintarTexto2D(destino, ancho, alto, v.Rect, texto, v.EsBoton)
		}
	}
}

// ColorTexto2D es el color fijo de los glifos en esta superficie (B8):
// blanco opaco, elección declarada de B (no un color de UIKit).
var ColorTexto2D = [4]uint8{0xFF, 0xFF, 0xFF, 0xFF}

// pintarTexto2D dibuja texto con la fuente 5x7 dentro de rect.
// centrada=false: pegado a la izquierda con padding 2*escala.
// centrada=true: centrado horizontal. Vertical siempre centrada.
// Escala: 2 si todo el texto cabe a escala 2 en el rect CONTANDO el
// padding a la izquierda (sólo cuando no es centrada), si no 1 (y a
// escala 1 aún puede recortarse por el borde derecho). Ningún píxel de
// glifo sale del rect ni del buffer.
func pintarTexto2D(destino []byte, ancho, alto int, rect [4]float32, texto string, centrada bool) {
	runas := []rune(texto)
	if len(runas) == 0 {
		return
	}
	rx0, ry0 := int(rect[0]), int(rect[1])
	rx1, ry1 := int(rect[0]+rect[2]), int(rect[1]+rect[3])
	anchoRect, altoRect := rx1-rx0, ry1-ry0
	if anchoRect <= 0 || altoRect <= 0 {
		return
	}
	escala := 1
	anchoEscala2 := len(runas)*6*escala*2 - escala*2
	// El padding cuenta en el «cabe» (B8-condiciones): a la izquierda el
	// texto empieza en rx0+2*escala, así que a escala 2 necesita además
	// 4 px de padding; si no cabe con padding se baja a escala 1 y se lee
	// entero antes que amputar la cola. Centrada no lleva padding.
	cabeEscala2 := altoRect >= 14 && anchoRect >= anchoEscala2
	if !centrada {
		cabeEscala2 = cabeEscala2 && anchoRect >= anchoEscala2+4
	}
	if cabeEscala2 {
		escala = 2
	}
	anchoTexto := len(runas)*6*escala - escala
	inicioX := rx0 + 2*escala
	if centrada {
		inicioX = rx0 + (anchoRect-anchoTexto)/2
		if inicioX < rx0 {
			inicioX = rx0
		}
	}
	inicioY := ry0 + (altoRect-7*escala)/2
	if inicioY < ry0 {
		inicioY = ry0
	}
	for i, r := range runas {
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
				for dy := 0; dy < escala; dy++ {
					for dx := 0; dx < escala; dx++ {
						px := baseX + gx*escala + dx
						py := inicioY + gy*escala + dy
						if px < rx0 || px >= rx1 || py < ry0 || py >= ry1 ||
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

// rellenarRect2D rellena [x,x+w) x [y,y+h) recortado al buffer.
func rellenarRect2D(destino []byte, ancho, alto int, rect [4]float32, color [4]uint8) {
	x0 := maxInt(0, int(rect[0]))
	y0 := maxInt(0, int(rect[1]))
	x1 := minInt(ancho, int(rect[0]+rect[2]))
	y1 := minInt(alto, int(rect[1]+rect[3]))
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
