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
// Texto: NO se pinta ningún glifo. `Texto`/`Titulo` viajan en el contrato
// pero los fixtures no traen atlas en bundle (`default16x16.tga` sólo
// existe en el bundle del juego) y el rasterizador de glifos vive en el
// camino GL de C. Hasta que C exponga un blitter de glifos (o se acuerden
// las métricas 16x16 leyendo el atlas ya subido), etiqueta y botón se
// representan únicamente por el fondo de su rect. Nada de texto falso.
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
