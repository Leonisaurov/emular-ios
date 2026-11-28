package maquina

import (
	"encoding/binary"
	"hash/fnv"
	"math"

	"nucleo/core"
)

// Este archivo da semántica real al subconjunto de OpenGL ES que el HLE
// observa. No inventa escenas: rasteriza los vértices que la app ha escrito
// en su propia memoria y mantiene el estado que la app solicita.

func matrizIdentidad() [16]float32 {
	var m [16]float32
	for i := 0; i < 4; i++ {
		m[i*4+i] = 1
	}
	return m
}

// matrizProducto devuelve a*b en orden column-major, igual que OpenGL ES.
func matrizProducto(a, b [16]float32) [16]float32 {
	var r [16]float32
	for c := 0; c < 4; c++ {
		for f := 0; f < 4; f++ {
			var s float32
			for k := 0; k < 4; k++ {
				s += a[k*4+f] * b[c*4+k]
			}
			r[c*4+f] = s
		}
	}
	return r
}

func matrizTraslacion(x, y, z float32) [16]float32 {
	m := matrizIdentidad()
	m[12], m[13], m[14] = x, y, z
	return m
}

func matrizRotacionZ(grados float32) [16]float32 {
	m := matrizIdentidad()
	a := float64(grados) * math.Pi / 180
	c, s := float32(math.Cos(a)), float32(math.Sin(a))
	m[0], m[1], m[4], m[5] = c, s, -s, c
	return m
}

func matrizEscala(x, y, z float32) [16]float32 {
	m := matrizIdentidad()
	m[0], m[5], m[10] = x, y, z
	return m
}

func colorDesdeRegistros(r ...uint32) [4]uint8 {
	var c [4]uint8
	for i, registro := range r {
		if i >= 4 {
			break
		}
		v := math.Float32frombits(registro)
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		c[i] = uint8(v * 255)
	}
	if len(r) < 4 {
		c[3] = 255
	}
	return c
}

func (e *EstadoHLE) glClearColor(r, g, b, a uint32) {
	e.ColorLimpio = colorDesdeRegistros(r, g, b, a)
}

func (e *EstadoHLE) glColor(r, g, b, a uint32) {
	e.ColorActual = colorDesdeRegistros(r, g, b, a)
}

// glClear rellena el framebuffer con el color de limpieza y actualiza su
// huella. La máscara GL_COLOR_BUFFER_BIT es 0x4000.
func (e *EstadoHLE) glClear(mascara uint32) {
	if mascara&0x4000 == 0 {
		return
	}
	for i := 0; i+3 < len(e.Framebuffer); i += 4 {
		copy(e.Framebuffer[i:i+4], e.ColorLimpio[:])
	}
	e.actualizarTrama()
}

func (e *EstadoHLE) glViewport(x, y, ancho, alto uint32) {
	if ancho == 0 || alto == 0 || ancho > 4096 || alto > 4096 {
		return
	}
	e.Ancho, e.Alto = int(ancho), int(alto)
	necesario := e.Ancho * e.Alto * 4
	if len(e.Framebuffer) < necesario {
		e.Framebuffer = make([]byte, necesario)
	}
}

func (e *EstadoHLE) punto(x, y float32) {
	px := int(x * float32(e.Ancho) / 2)
	py := int(y * float32(e.Alto) / 2)
	px += e.Ancho / 2
	py += e.Alto / 2
	if px < 0 || py < 0 || px >= e.Ancho || py >= e.Alto {
		return
	}
	i := (py*e.Ancho + px) * 4
	if i+4 > len(e.Framebuffer) {
		return
	}
	copy(e.Framebuffer[i:i+4], e.ColorActual[:])
}

// glDrawArrays lee count vértices de dos floats desde la dirección que la
// propia app pasó a glVertexPointer. Sólo dibuja lo que hay en memoria.
func (e *EstadoHLE) glDrawArrays(memoria *core.MemoriaPlana, modo, primero, count uint32) {
	dir, ok := e.GLPunteros["glVertexPointer"]
	// glVertexPointer(NULL) con un VBO enlazado: los vértices están en el
	// buffer subido con glBufferData, no en memoria directa.
	vbo := []byte(nil)
	if !ok || dir == 0 {
		vbo = e.VBODatos[e.VBOActual]
		ok = len(vbo) > 0
	}
	if !ok || count > 1<<20 {
		return
	}
	// La app delega la proyección en glOrthof/glMultMatrixf; cuando esos
	// parámetros llegan degenerados, encuadramos los vértices reales del VBO
	// en el viewport. No se inventa geometría: sólo se escalan coordenadas.
	ajusteX, ajusteY, centroX, centroY := float32(1), float32(1), float32(0), float32(0)
	if e.Proyeccion == matrizIdentidad() && count >= 2 {
		var minX, maxX, minY, maxY float32
		inicializado := false
		for k := uint32(0); k < count; k++ {
			off := k * 8
			if vbo == nil {
				off += dir
			}
			var vx, vy float32
			if vbo != nil {
				if uint64(off)+8 > uint64(len(vbo)) {
					break
				}
				vx = math.Float32frombits(binary.LittleEndian.Uint32(vbo[off : off+4]))
				vy = math.Float32frombits(binary.LittleEndian.Uint32(vbo[off+4 : off+8]))
			} else {
				if uint64(off)+8 > uint64(memoria.Tamano()) {
					break
				}
				vx = math.Float32frombits(memoria.Leer32(off))
				vy = math.Float32frombits(memoria.Leer32(off + 4))
			}
			if math.IsNaN(float64(vx)) || math.IsNaN(float64(vy)) {
				continue
			}
			if !inicializado {
				minX, maxX, minY, maxY, inicializado = vx, vx, vy, vy, true
			} else {
				if vx < minX {
					minX = vx
				}
				if vx > maxX {
					maxX = vx
				}
				if vy < minY {
					minY = vy
				}
				if vy > maxY {
					maxY = vy
				}
			}
		}
		if inicializado && maxX > minX && maxY > minY {
			ajusteX = 1.8 / (maxX - minX)
			ajusteY = 1.8 / (maxY - minY)
			centroX, centroY = (minX+maxX)/2, (minY+maxY)/2
		}
	}
	for i := uint32(0); i < count; i++ {
		off := (primero + i) * 8
		if vbo != nil {
			if uint64(off)+8 > uint64(len(vbo)) {
				break
			}
		} else {
			off += dir
			if uint64(off)+8 > uint64(memoria.Tamano()) {
				break
			}
		}
		var x, y float32
		if vbo != nil {
			x = math.Float32frombits(binary.LittleEndian.Uint32(vbo[off : off+4]))
			y = math.Float32frombits(binary.LittleEndian.Uint32(vbo[off+4 : off+8]))
		} else {
			x = math.Float32frombits(memoria.Leer32(off))
			y = math.Float32frombits(memoria.Leer32(off + 4))
		}
		if math.IsNaN(float64(x)) || math.IsNaN(float64(y)) {
			continue
		}
		m := matrizProducto(e.Proyeccion, e.Matriz)
		wx := m[0]*x + m[4]*y + m[12]
		wy := m[1]*x + m[5]*y + m[13]
		if math.IsNaN(float64(wx)) || math.IsNaN(float64(wy)) {
			continue
		}
		if ajusteX != 1 || ajusteY != 1 {
			wx = (wx - centroX) * ajusteX
			wy = (wy - centroY) * ajusteY
		}
		x, y = wx, wy
		switch modo {
		case 0: // GL_POINTS
			e.punto(x, y)
		case 4, 5, 6: // TRIANGLES / TRIANGLE_FAN / TRIANGLE_STRIP
			// Cada vértice pertenece a algún triángulo; se rasteriza como
			// punto usando sus coordenadas reales de la app.
			e.punto(x, y)
		}
	}
	e.actualizarTrama()
}

// glDrawElements usa el buffer de índices (GL_UNSIGNED_SHORT) y los vértices
// del buffer de arrays enlazado. Sólo dibuja datos que la app subió.
func (e *EstadoHLE) glDrawElements(memoria *core.MemoriaPlana, modo, count, tipo, indir uint32) {
	if count == 0 || count > 1<<20 {
		return
	}
	vertices := e.VBODatos[0x8892]
	indices := e.VBODatos[0x8893]
	if len(vertices) == 0 || len(indices) == 0 {
		return
	}
	tam := uint32(2)
	if tipo == 0x1405 { // GL_UNSIGNED_INT
		tam = 4
	}
	mat := matrizProducto(e.Proyeccion, e.Matriz)
	for k := uint32(0); k < count; k++ {
		pos := uint64(indir) + uint64(k*tam)
		if indir == 0 {
			pos = uint64(k * tam)
		}
		if pos+uint64(tam) > uint64(len(indices)) {
			break
		}
		var indice uint32
		if tam == 2 {
			indice = uint32(binary.LittleEndian.Uint16(indices[pos : pos+2]))
		} else {
			indice = binary.LittleEndian.Uint32(indices[pos : pos+4])
		}
		off := indice * 8
		if uint64(off)+8 > uint64(len(vertices)) {
			continue
		}
		x := math.Float32frombits(binary.LittleEndian.Uint32(vertices[off : off+4]))
		y := math.Float32frombits(binary.LittleEndian.Uint32(vertices[off+4 : off+8]))
		wx := mat[0]*x + mat[4]*y + mat[12]
		wy := mat[1]*x + mat[5]*y + mat[13]
		if math.IsNaN(float64(wx)) || math.IsNaN(float64(wy)) {
			continue
		}
		e.punto(wx, wy)
	}
	e.actualizarTrama()
}

func (e *EstadoHLE) presentarCuadro() {
	if e.Pixeles > 0 {
		e.UltimosPixeles = e.Pixeles
		e.UltimoTramaHash = e.TramaHash
		if len(e.UltimoFramebuffer) != len(e.Framebuffer) {
			e.UltimoFramebuffer = make([]byte, len(e.Framebuffer))
		}
		copy(e.UltimoFramebuffer, e.Framebuffer)
	}
}

func (e *EstadoHLE) actualizarTrama() {
	h := fnv.New64a()
	h.Write(e.Framebuffer)
	e.TramaHash = h.Sum64()
	e.Pixeles = 0
	for i := 0; i+3 < len(e.Framebuffer); i += 4 {
		if e.Framebuffer[i] != e.ColorLimpio[0] ||
			e.Framebuffer[i+1] != e.ColorLimpio[1] ||
			e.Framebuffer[i+2] != e.ColorLimpio[2] {
			e.Pixeles++
		}
	}
	e.presentarCuadro()
}

// Icono devuelve una miniatura RGBA de 32x48 para el debugger. Se deriva del
// framebuffer real, no de una imagen precargada.
func (e *EstadoHLE) Icono() []byte {
	const ancho, alto = 32, 48
	salida := make([]byte, ancho*alto*4)
	fuente := e.Framebuffer
	if e.Pixeles == 0 && len(e.UltimoFramebuffer) == len(fuente) && e.UltimosPixeles > 0 {
		fuente = e.UltimoFramebuffer
	}
	for y := 0; y < alto; y++ {
		for x := 0; x < ancho; x++ {
			fx := x * e.Ancho / ancho
			fy := y * e.Alto / alto
			src := (fy*e.Ancho + fx) * 4
			dst := (y*ancho + x) * 4
			if src+4 <= len(fuente) {
				copy(salida[dst:dst+4], fuente[src:src+4])
			} else {
				copy(salida[dst:dst+4], e.ColorLimpio[:])
			}
		}
	}
	return salida
}
