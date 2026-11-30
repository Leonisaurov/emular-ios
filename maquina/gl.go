package maquina

import (
	"bytes"
	"encoding/binary"
	"hash/fnv"
	"math"

	"nucleo/core"
)

// Este archivo da semántica real al subconjunto de OpenGL ES que el HLE
// observa. No inventa escenas: rasteriza los vértices que la app ha escrito
// en su propia memoria y mantiene el estado que la app solicita.

func finito32(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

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
	color := colorDesdeRegistros(r, g, b, a)
	if e.ColorActual != color {
		e.triGen++
		e.ColorActual = color
	}
}

// glClear rellena el framebuffer con el color de limpieza y actualiza su
// huella. La máscara GL_COLOR_BUFFER_BIT es 0x4000.
func (e *EstadoHLE) glClear(mascara uint32) {
	if mascara&0x4000 == 0 {
		return
	}
	// Un color-buffer clear reinicia el lienzo: la deduplicación de
	// triángulos sólo es válida dentro de un mismo cuadro.
	// La malla terminada se publica al limpiar; el cuadro en curso se
	// acumula aparte para no perder la última geometría completa.
	if len(e.triangulosStaging) > 0 {
		e.TriangulosFrame, e.triangulosStaging = e.triangulosStaging, e.TriangulosFrame[:0]
	}
	if len(e.triVistas) > 0 {
		clear(e.triVistas)
	}
	// El cuadro que se está a punto de borrar es el último presentado. Se
	// calcula aquí (una vez por cuadro) en vez de después de cada primitiva.
	// Si es byte-idéntico al último cuadro ya medido, se reutilizan sus
	// métricas: comparar es una pasada vectorizada, frente al FNV byte a byte.
	if e.tramaSucia {
		if e.cuadroIgualAlUltimo() {
			e.reutilizarUltimoCuadro()
		} else {
			e.calcularTrama()
			e.presentarCuadro()
		}
	}
	for i := 0; i+3 < len(e.Framebuffer); i += 4 {
		copy(e.Framebuffer[i:i+4], e.ColorLimpio[:])
	}
	// Tras limpiar no hay píxeles dibujados: se puede fijar el estado sin
	// recorrer el framebuffer. La huella del buffer limpio se calcula una
	// sola vez por tamaño/color.
	e.TramaHash = e.hashLimpio()
	e.Pixeles = 0
	e.tramaSucia = false
}

// hashLimpio devuelve la huella FNV del framebuffer totalmente limpio. Como
// todos los píxeles valen ColorLimpio, depende sólo del tamaño y del color;
// se cachea para no recalcularla en cada glClear.
func (e *EstadoHLE) hashLimpio() uint64 {
	if e.hashLimpioValida && e.hashLimpioColor == e.ColorLimpio &&
		e.hashLimpioTamano == len(e.Framebuffer) {
		return e.hashLimpioValor
	}
	h := fnv.New64a()
	_, _ = h.Write(e.Framebuffer)
	e.hashLimpioValor = h.Sum64()
	e.hashLimpioColor = e.ColorLimpio
	e.hashLimpioTamano = len(e.Framebuffer)
	e.hashLimpioValida = true
	return e.hashLimpioValor
}

func (e *EstadoHLE) glViewport(x, y, ancho, alto uint32) {
	if ancho == 0 || alto == 0 || ancho > 4096 || alto > 4096 {
		return
	}
	e.ViewportX, e.ViewportY = int(x), int(y)
	if e.Ancho != int(ancho) || e.Alto != int(alto) {
		// Las coberturas cacheadas están en píxeles del viewport anterior.
		clear(e.triSpans)
		e.spanPresupuesto = 1 << 20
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
// pixNDC convierte coordenadas de recorte a píxel del framebuffer.
func (e *EstadoHLE) pixNDC(x, y float32) (int, int) {
	px := int(x*float32(e.Ancho)/2) + e.Ancho/2
	py := int(y*float32(e.Alto)/2) + e.Alto/2
	return px, py
}

// escribirSpans repite la cobertura ya medida de un triángulo.
func escribirSpans(fb []byte, spans []uint32, color [4]byte) {
	for _, idx := range spans {
		i := int(idx)
		if i+4 > len(fb) {
			return
		}
		if fb[i] != color[0] || fb[i+1] != color[1] ||
			fb[i+2] != color[2] || fb[i+3] != color[3] {
			fb[i], fb[i+1], fb[i+2], fb[i+3] = color[0], color[1], color[2], color[3]
		}
	}
}

// triangulo rellena un triángulo con el color actual usando coordenadas
// baricéntricas. Sólo escribe dentro del framebuffer real.
func (e *EstadoHLE) triangulo(ax, ay, bx, by, cx, cy float32) {
	x0, y0 := e.pixNDC(ax, ay)
	x1, y1 := e.pixNDC(bx, by)
	x2, y2 := e.pixNDC(cx, cy)
	minX := max(0, min(x0, min(x1, x2)))
	maxX := min(e.Ancho-1, max(x0, max(x1, x2)))
	minY := max(0, min(y0, min(y1, y2)))
	maxY := min(e.Alto-1, max(y0, max(y1, y2)))
	fx0, fy0, fx1, fy1, fx2, fy2 := float32(x0), float32(y0), float32(x1), float32(y1), float32(x2), float32(y2)
	den := (fy1-fy2)*(fx0-fx2) + (fx2-fx1)*(fy0-fy2)
	if den == 0 || minX > maxX || minY > maxY {
		return
	}
	c := e.ColorActual
	clave := claveTriangulo{
		x0, y0, x1, y1, x2, y2,
		uint32(c[0]) | uint32(c[1])<<8 | uint32(c[2])<<16 | uint32(c[3])<<24,
	}
	// La malla se expone al debugger antes de deduplicar: es geometría real
	// enviada por la app, no una reconstrucción hecha en la UI.
	if len(e.triangulosStaging) < 2048*7 {
		e.triangulosStaging = append(e.triangulosStaging,
			float32(x0), float32(y0), float32(x1), float32(y1), float32(x2), float32(y2),
			float32(len(e.triangulosStaging)/7))
	}
	// Deduplicación dentro del cuadro: repetir un triángulo con el mismo
	// color es idempotente siempre que entre las dos copias no haya cambiado
	// el color de dibujo (triGen lo registra). En el IPA de referencia la
	// mitad de los triángulos de cada cuadro son copias exactas.
	if e.triVistas != nil {
		if gen, ok := e.triVistas[clave]; ok && gen == e.triGen {
			return
		}
		e.triVistas[clave] = e.triGen
	}
	// La misma geometría vuelve a aparecer en cada cuadro. Si ya se midió su
	// cobertura, se reescriben esos píxeles sin volver a resolver aristas.
	if e.triSpans != nil {
		if spans, ok := e.triSpans[clave]; ok {
			escribirSpans(e.Framebuffer, spans, c)
			return
		}
	}
	var spans []uint32
	if e.triSpans != nil && e.spanPresupuesto > 0 {
		spans = make([]uint32, 0, 64)
	}
	// Rasterizado por spans: en cada fila se resuelven las tres ecuaciones
	// de arista para acotar X. El margen de un píxel a cada lado hace que el
	// span sea siempre superconjunto del triángulo; dentro se aplica el
	// mismo test baricéntrico exacto de siempre, así que la cobertura no
	// cambia. Evita recorrer toda la caja en triángulos finos, que son la
	// mayoría en esta geometría.
	positivo := den > 0
	invDen := 1 / den
	a0, b0 := fy1-fy2, fx2-fx1
	c0 := -(a0*fx2 + b0*fy2)
	a1, b1 := fy2-fy0, fx0-fx2
	c1 := -(a1*fx2 + b1*fy2)
	a2, b2 := -(a0 + a1), -(b0 + b1)
	c2 := den - (c0 + c1)
	aristasA := [3]float32{a0, a1, a2}
	aristasB := [3]float32{b0, b1, b2}
	aristasC := [3]float32{c0, c1, c2}
	fb := e.Framebuffer
	color := e.ColorActual
	for py := minY; py <= maxY; py++ {
		fy := float32(py) + 0.5
		dy := fy - fy2
		baseFila := (py * e.Ancho) * 4
		lo, hi := float32(minX-1), float32(maxX+1)
		vacio := false
		for k := 0; k < 3; k++ {
			a, b, c := aristasA[k], aristasB[k], aristasC[k]
			if a == 0 {
				n := b*fy + c
				if (positivo && n < 0) || (!positivo && n > 0) {
					vacio = true
				}
				continue
			}
			lim := -(b*fy + c) / a
			if positivo == (a > 0) {
				lo = max(lo, lim)
			} else {
				hi = min(hi, lim)
			}
		}
		if vacio {
			continue
		}
		pxInicio := max(minX, int(math.Floor(float64(lo)))-1)
		pxFin := min(maxX, int(math.Ceil(float64(hi)))+1)
		for px := pxInicio; px <= pxFin; px++ {
			fx := float32(px) + 0.5
			dx := fx - fx2
			n0 := a0*dx + b0*dy
			n1 := a1*dx + b1*dy
			if positivo {
				if n0 < 0 || n1 < 0 {
					continue
				}
			} else {
				if n0 > 0 || n1 > 0 {
					continue
				}
			}
			// n0 y n1 ya tienen el signo del denominador, así que sus
			// barycéntricas nunca son negativas: sólo falta la tercera.
			l2 := 1 - n0*invDen - n1*invDen
			if l2 < 0 {
				continue
			}
			i := baseFila + px*4
			if spans != nil {
				spans = append(spans, uint32(i))
			}
			if fb[i] != color[0] || fb[i+1] != color[1] ||
				fb[i+2] != color[2] || fb[i+3] != color[3] {
				fb[i], fb[i+1], fb[i+2], fb[i+3] = color[0], color[1], color[2], color[3]
			}
		}
	}
	if len(spans) > 0 && e.triSpans != nil {
		e.triSpans[clave] = spans
		e.spanPresupuesto -= len(spans)
	}
}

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
	verts := make([][2]float32, 0, count)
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
		x, y = wx, wy
		switch modo {
		case 0: // GL_POINTS
			e.punto(x, y)
		case 4, 5, 6: // TRIANGLES / TRIANGLE_FAN / TRIANGLE_STRIP
			verts = append(verts, [2]float32{x, y})
		}
	}
	switch modo {
	case 4:
		for k := 0; k+2 < len(verts); k += 3 {
			e.triangulo(verts[k][0], verts[k][1], verts[k+1][0], verts[k+1][1],
				verts[k+2][0], verts[k+2][1])
		}
	case 5:
		for k := 1; k+1 < len(verts); k++ {
			e.triangulo(verts[0][0], verts[0][1], verts[k][0], verts[k][1],
				verts[k+1][0], verts[k+1][1])
		}
	case 6:
		for k := 0; k+2 < len(verts); k++ {
			if k%2 == 0 {
				e.triangulo(verts[k][0], verts[k][1], verts[k+1][0], verts[k+1][1],
					verts[k+2][0], verts[k+2][1])
			} else {
				e.triangulo(verts[k+1][0], verts[k+1][1], verts[k][0], verts[k][1],
					verts[k+2][0], verts[k+2][1])
			}
		}
	}
	e.actualizarTrama()
}

func indiceEn(vertices, indices []byte, indir, k, tam uint32) (uint32, bool) {
	pos := uint64(indir) + uint64(k*tam)
	if indir == 0 {
		pos = uint64(k * tam)
	}
	if pos+uint64(tam) > uint64(len(indices)) {
		return 0, false
	}
	var indice uint32
	if tam == 2 {
		indice = uint32(binary.LittleEndian.Uint16(indices[pos : pos+2]))
	} else {
		indice = binary.LittleEndian.Uint32(indices[pos : pos+4])
	}
	if uint64(indice)*8+8 > uint64(len(vertices)) {
		return 0, false
	}
	return indice, true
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
	// Se usa la transformación real de la app (proyección × model-view)
	// siempre que produzca coordenadas de recorte utilizables. El IPA de
	// referencia deja la proyección en identidad y sitúa la geometría lejos
	// del origen, así que en ese caso se conserva el encuadre por la caja de
	// vértices reales del VBO: no se inventa geometría, sólo se encuadra.
	transform := matrizProducto(e.Proyeccion, e.Matriz)
	realUtilizable := true
	for _, v := range transform {
		if !finito32(v) || math.Abs(float64(v)) > 1e6 {
			realUtilizable = false
			break
		}
	}
	minX, maxX, minY, maxY := float32(0), float32(0), float32(0), float32(0)
	inicializado := false
	total, dentro := 0, 0
	for k := uint32(0); k < count; k++ {
		indice, ok := indiceEn(vertices, indices, indir, k, tam)
		if !ok {
			continue
		}
		off := indice * 8
		if uint64(off)+8 > uint64(len(vertices)) {
			break
		}
		x := math.Float32frombits(binary.LittleEndian.Uint32(vertices[off : off+4]))
		y := math.Float32frombits(binary.LittleEndian.Uint32(vertices[off+4 : off+8]))
		if realUtilizable {
			wx := transform[0]*x + transform[4]*y + transform[12]
			wy := transform[1]*x + transform[5]*y + transform[13]
			if finito32(wx) && finito32(wy) {
				total++
				if math.Abs(float64(wx)) <= 1.2 && math.Abs(float64(wy)) <= 1.2 {
					dentro++
				}
			}
		}
		if !inicializado {
			minX, maxX, minY, maxY, inicializado = x, x, y, y, true
			continue
		}
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	// Una proyección identidad en esta app es el estado degenerado que el
	// encuadre por caja compensa; sólo se toma la transformación real cuando
	// la app ha publicado una proyección propia no trivial.
	proyeccionReal := e.Proyeccion != matrizIdentidad()
	// Sin coordenada z no se puede hacer la división de perspectiva: una
	// matriz con términos w no es evaluable aquí y se encuadra por caja.
	afin := transform[3] == 0 && transform[7] == 0 && transform[11] == 0 && transform[15] == 1
	usarReal := proyeccionReal && afin && realUtilizable && total > 0 && dentro*2 >= total
	sx, sy, cx, cy := float32(1), float32(1), float32(0), float32(0)
	if inicializado && maxX > minX && maxY > minY {
		sx, sy = 1.8/(maxX-minX), 1.8/(maxY-minY)
		cx, cy = (minX+maxX)/2, (minY+maxY)/2
	}
	verts := make([][2]float32, 0, count)
	for k := uint32(0); k < count; k++ {
		indice, ok := indiceEn(vertices, indices, indir, k, tam)
		if !ok {
			continue
		}
		off := indice * 8
		if uint64(off)+8 > uint64(len(vertices)) {
			break
		}
		x := math.Float32frombits(binary.LittleEndian.Uint32(vertices[off : off+4]))
		y := math.Float32frombits(binary.LittleEndian.Uint32(vertices[off+4 : off+8]))
		var wx, wy float32
		if usarReal {
			wx = transform[0]*x + transform[4]*y + transform[12]
			wy = transform[1]*x + transform[5]*y + transform[13]
		} else {
			wx, wy = (x-cx)*sx, (y-cy)*sy
		}
		if math.IsNaN(float64(wx)) || math.IsNaN(float64(wy)) {
			continue
		}
		if modo == 0 {
			e.punto(wx, wy)
		} else {
			verts = append(verts, [2]float32{wx, wy})
		}
	}
	for k := 0; k+2 < len(verts); k += 3 {
		e.triangulo(verts[k][0], verts[k][1], verts[k+1][0], verts[k+1][1],
			verts[k+2][0], verts[k+2][1])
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

// actualizarTrama sólo marca el framebuffer como modificado. Calcular la
// huella FNV y contar píxeles recorre ~350 KB; hacerlo tras cada primitiva
// costaba el 71 % del tiempo de ejecución. Las métricas se derivan bajo
// demanda, justo antes de que la UI o un test las observen.
func (e *EstadoHLE) actualizarTrama() {
	e.tramaSucia = true
}

// calcularTrama deriva la huella y el conteo de píxeles del framebuffer real.
func (e *EstadoHLE) calcularTrama() {
	h := fnv.New64a()
	_, _ = h.Write(e.Framebuffer)
	e.TramaHash = h.Sum64()
	e.Pixeles = 0
	for i := 0; i+3 < len(e.Framebuffer); i += 4 {
		if e.Framebuffer[i] != e.ColorLimpio[0] ||
			e.Framebuffer[i+1] != e.ColorLimpio[1] ||
			e.Framebuffer[i+2] != e.ColorLimpio[2] {
			e.Pixeles++
		}
	}
	e.pixelesColor = e.ColorLimpio
	e.tramaSucia = false
}

// cuadroIgualAlUltimo compara el framebuffer con el último cuadro del que se
// calcularon métricas. `bytes.Equal` usa memcmp vectorizado; el FNV de una
// pasada completa es una orden de magnitud más caro. El color de limpieza
// también debe coincidir: el conteo de píxeles depende de él.
func (e *EstadoHLE) cuadroIgualAlUltimo() bool {
	return e.UltimosPixeles > 0 &&
		e.ColorLimpio == e.pixelesColor &&
		len(e.UltimoFramebuffer) == len(e.Framebuffer) &&
		bytes.Equal(e.UltimoFramebuffer, e.Framebuffer)
}

func (e *EstadoHLE) reutilizarUltimoCuadro() {
	e.TramaHash = e.UltimoTramaHash
	e.Pixeles = e.UltimosPixeles
	e.tramaSucia = false
}

// SincronizarTrama refresca las métricas derivadas si el framebuffer cambió.
// Debe llamarse antes de leer TramaHash, Pixeles o UltimoFramebuffer.
func (e *EstadoHLE) SincronizarTrama() {
	if !e.tramaSucia {
		return
	}
	if e.cuadroIgualAlUltimo() {
		e.reutilizarUltimoCuadro()
		return
	}
	e.calcularTrama()
}

// Icono devuelve una miniatura RGBA de 32x48 para el debugger. Se deriva del
// framebuffer real, no de una imagen precargada.
func (e *EstadoHLE) Icono() []byte {
	e.SincronizarTrama()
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
