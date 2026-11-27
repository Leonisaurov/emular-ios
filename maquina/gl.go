package maquina

import (
	"hash/fnv"
	"math"

	"nucleo/core"
)

// Este archivo da semántica real al subconjunto de OpenGL ES que el HLE
// observa. No inventa escenas: rasteriza los vértices que la app ha escrito
// en su propia memoria y mantiene el estado que la app solicita.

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
	if !ok || dir == 0 || count > 1<<20 {
		return
	}
	for i := uint32(0); i < count; i++ {
		off := dir + (primero+i)*8
		if uint64(off)+8 > uint64(memoria.Tamano()) {
			break
		}
		x := math.Float32frombits(memoria.Leer32(off))
		y := math.Float32frombits(memoria.Leer32(off + 4))
		if math.IsNaN(float64(x)) || math.IsNaN(float64(y)) {
			continue
		}
		switch modo {
		case 0: // GL_POINTS
			e.punto(x, y)
		case 4: // GL_TRIANGLES: tres vértices consecutivos
			if i+2 < count {
				e.punto(x, y)
			}
		}
	}
	e.actualizarTrama()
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
}

// Icono devuelve una miniatura RGBA de 32x48 para el debugger. Se deriva del
// framebuffer real, no de una imagen precargada.
func (e *EstadoHLE) Icono() []byte {
	const ancho, alto = 32, 48
	salida := make([]byte, ancho*alto*4)
	for y := 0; y < alto; y++ {
		for x := 0; x < ancho; x++ {
			fx := x * e.Ancho / ancho
			fy := y * e.Alto / alto
			src := (fy*e.Ancho + fx) * 4
			dst := (y*ancho + x) * 4
			if src+4 <= len(e.Framebuffer) {
				copy(salida[dst:dst+4], e.Framebuffer[src:src+4])
			} else {
				copy(salida[dst:dst+4], e.ColorLimpio[:])
			}
		}
	}
	return salida
}
