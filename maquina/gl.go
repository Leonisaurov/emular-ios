package maquina

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"os"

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

// matrizRotacion es glRotatef para un eje arbitrario (Rodrigues), en el mismo
// orden column-major que matrizRotacionZ.
func matrizRotacion(grados, x, y, z float32) [16]float32 {
	longitud := math.Sqrt(float64(x)*float64(x) + float64(y)*float64(y) + float64(z)*float64(z))
	if longitud == 0 {
		return matrizIdentidad()
	}
	x, y, z = x/float32(longitud), y/float32(longitud), z/float32(longitud)
	a := float64(grados) * math.Pi / 180
	c := float32(math.Cos(a))
	s := float32(math.Sin(a))
	t := 1 - c
	m := matrizIdentidad()
	m[0] = t*x*x + c
	m[1] = t*x*y + s*z
	m[2] = t*x*z - s*y
	m[4] = t*x*y - s*z
	m[5] = t*y*y + c
	m[6] = t*y*z + s*x
	m[8] = t*x*z + s*y
	m[9] = t*y*z - s*x
	m[10] = t*z*z + c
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
	// Si no, sólo se copia: la huella FNV y el conteo de píxeles se derivan
	// bajo demanda (SincronizarTrama), porque muchos cuadros no se consultan.
	if e.tramaSucia {
		if e.cuadroIgualAlUltimo() {
			e.reutilizarUltimoCuadro()
		} else {
			if len(e.FramebufferPendiente) != len(e.Framebuffer) {
				e.FramebufferPendiente = make([]byte, len(e.Framebuffer))
			}
			copy(e.FramebufferPendiente, e.Framebuffer)
			e.colorPendiente = e.ColorLimpio
			e.tramaPendiente = true
		}
	}
	rellenarPatron(e.Framebuffer, e.ColorLimpio[:])
	// Un clear de color abre cuadro nuevo: la profundidad vuelve a 1 (lejos).
	// Se garantiza el buffer aquí: si la app nunca llama glViewport con un
	// tamaño válido (el iPad lo llama con alto 0), sin esto el test de
	// profundidad quedaba desactivado en silencio.
	if len(e.Profundidad) != e.Ancho*e.Alto {
		e.Profundidad = make([]float32, e.Ancho*e.Alto)
	}
	rellenar32(e.Profundidad, 1)
	// Tras limpiar no hay píxeles dibujados: se puede fijar el estado sin
	// recorrer el framebuffer. La huella del buffer limpio se calcula una
	// sola vez por tamaño/color.
	e.TramaHash = e.hashLimpio()
	e.Pixeles = 0
	e.tramaSucia = false
	e.CuadroLlamadas, e.CuadroTriangulos = 0, 0
	// La app deja la proyección en identidad al terminar el cuadro, así que
	// se guarda la que estaba vigente al abrirlo: es la que sirve para situar
	// la bola sobre la malla que se acaba de pintar.
	e.cuadroDibujado = false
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

// ConfigurarPantalla fija el perfil de dispositivo: tamaño del lienzo y
// viewport forzado (el que la app pida se sustituye por este).
func (e *EstadoHLE) ConfigurarPantalla(ancho, alto uint32) {
	if ancho == 0 || alto == 0 || ancho > 4096 || alto > 4096 {
		return
	}
	e.AnchoDispositivo, e.AltoDispositivo = ancho, alto
	e.glViewport(0, 0, ancho, alto)
}

func (e *EstadoHLE) glViewport(x, y, ancho, alto uint32) {
	if ancho == 0 || alto == 0 || ancho > 4096 || alto > 4096 {
		return
	}
	// Perfil de dispositivo: el emulador usa la pantalla completa del
	// iPhone modelado (320x568), no el pequeño rectángulo que la app fija.
	if e.AnchoDispositivo > 0 && e.AltoDispositivo > 0 {
		x, y, ancho, alto = 0, 0, e.AnchoDispositivo, e.AltoDispositivo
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
	if len(e.Profundidad) != e.Ancho*e.Alto {
		e.Profundidad = make([]float32, e.Ancho*e.Alto)
		for i := range e.Profundidad {
			e.Profundidad[i] = 1
		}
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
	e.trianguloZ(ax, ay, 1, 1, bx, by, 1, 1, cx, cy, 1, 1, false)
}

// trianguloZ rasteriza con profundidad. (az, aw) son la z en coordenadas de
// recorte y 1/w de cada vértice; con ellas se interpola la z correcta en
// perspectiva (z·(1/w) dividido por el 1/w interpolado). Con conZ=false se
// conserva el comportamiento anterior: sólo color, sin tocar la profundidad.
// depurarZW imprime las primeras primitivas con su z/w de recorte para
// comparar builds cuando la cobertura no cuadra con la geometría enviada.
var depurarZW = os.Getenv("IOS_DUMP_ZW") != ""

var zwVistos int

func (e *EstadoHLE) trazaZW(ax, ay, az, aw, bx, by, bz, bw, cx, cy, cz, cw float32, conZ bool) {
	if !depurarZW || zwVistos >= 8 {
		return
	}
	zwVistos++
	fmt.Fprintf(os.Stderr, "ZW A=(%v,%v,z=%v,w=%v) B=(%v,%v,z=%v,w=%v) C=(%v,%v,z=%v,w=%v) conZ=%v depthTest=%v prof=%d pantalla=%dx%d\n",
		ax, ay, az, aw, bx, by, bz, bw, cx, cy, cz, cw, conZ, e.DepthTest, len(e.Profundidad), e.Ancho, e.Alto)
}

func (e *EstadoHLE) trianguloZ(ax, ay, az, aw, bx, by, bz, bw, cx, cy, cz, cw float32, conZ bool) {
	e.trazaZW(ax, ay, az, aw, bx, by, bz, bw, cx, cy, cz, cw, conZ)
	if conZ && (len(e.Profundidad) != e.Ancho*e.Alto || aw == 0 || bw == 0 || cw == 0) {
		conZ = false
	}
	iw0, iw1, iw2 := 1/aw, 1/bw, 1/cw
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
	// Con profundidad no se reutilizan coberturas cacheadas: la z de cada
	// píxel depende de la cámara del cuadro y las spans no la guardan.
	if conZ {
		e.triSpans = nil
	}
	// Deduplicación dentro del cuadro: repetir un triángulo con el mismo
	// color es idempotente siempre que entre las dos copias no haya cambiado
	// el color de dibujo (triGen lo registra). En el IPA de referencia la
	// mitad de los triángulos de cada cuadro son copias exactas.
	// Con mezcla activa dibujar dos veces el mismo triángulo no es idempotente,
	// así que no se deduplica ni se reutilizan coberturas.
	if e.triVistas != nil && !e.BlendActivo {
		if gen, ok := e.triVistas[clave]; ok && gen == e.triGen {
			return
		}
		e.triVistas[clave] = e.triGen
	}
	// La misma geometría vuelve a aparecer en cada cuadro. Si ya se midió su
	// cobertura, se reescriben esos píxeles sin volver a resolver aristas.
	if e.triSpans != nil && !e.BlendActivo {
		if spans, ok := e.triSpans[clave]; ok {
			escribirSpans(e.Framebuffer, spans, c)
			return
		}
	}
	var spans []uint32
	if e.triSpans != nil && !e.BlendActivo && e.spanPresupuesto > 0 {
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
			if conZ {
				l0 := n0 * invDen
				l1 := n1 * invDen
				iwp := l0*iw0 + l1*iw1 + l2*iw2
				if iwp == 0 {
					continue
				}
				z := (l0*az*iw0 + l1*bz*iw1 + l2*cz*iw2) / iwp
				di := py*e.Ancho + px
				if z >= e.Profundidad[di] {
					e.FragmentosZRechazados++
					continue
				}
				e.Profundidad[di] = z
			}
			if spans != nil {
				spans = append(spans, uint32(i))
			}
			e.mezclarPixel(fb[i:i+4], color)
		}
	}
	if len(spans) > 0 && e.triSpans != nil {
		e.triSpans[clave] = spans
		e.spanPresupuesto -= len(spans)
	}
}

func (e *EstadoHLE) glDrawArrays(memoria *core.MemoriaPlana, modo, primero, count uint32) {
	e.CuadroLlamadas++
	if math.Abs(float64(e.Proyeccion[0])) < 0.05 && e.Proyeccion[0] != 0 {
		e.Dibujos2D++
		if e.Texturas2D == nil {
			e.Texturas2D = make(map[uint32]int)
		}
		e.Texturas2D[e.TexturaActiva]++
		if depurarGL && e.Dibujos2D <= 4 {
			vbo := e.VBODatos[e.VBOActual]
			var vs []float32
			for k := 0; k < 8 && k*4+8 <= len(vbo); k++ {
				vs = append(vs, math.Float32frombits(binary.LittleEndian.Uint32(vbo[k*4:k*4+4])),
					math.Float32frombits(binary.LittleEndian.Uint32(vbo[k*4+4:k*4+8])))
			}
			tex := e.Texturas[e.TexturaActiva]
			suma := 0
			for i := 3; i < len(tex); i += 4 {
				suma += int(tex[i])
			}
			media := 0
			if len(tex) > 0 {
				media = suma / (len(tex) / 4)
			}
			fmt.Fprintf(os.Stderr, "D2TEX id=0x%X %dx%d bytes=%d alphaMedia=%d usa=%v color=%v\n",
				e.TexturaActiva, e.TexturaAncho[e.TexturaActiva], e.TexturaAlto[e.TexturaActiva],
				len(tex), media, e.UsaTextura, e.ColorActual)
			// UV reales de los primeros vértices y texel que devuelve el
			// muestreo con la textura activa: localiza si el color tenue
			// viene de la celda del atlas o del muestreo.
			uvBuf := e.VBODatos[e.TexCoordBuffer]
			strideUV := e.TexCoordStride
			if strideUV == 0 {
				strideUV = e.TexCoordSize * 4
			}
			var uvs []float32
			var pares [4][2]float32
			for k := uint32(0); k < 4; k++ {
				u, v := leerUV(uvBuf, e.TexCoordPtr, primero+k, strideUV, e.TexCoordTipo, memoria)
				pares[k] = [2]float32{u, v}
				uvs = append(uvs, u, v)
				if texel, okTexel := e.texturaDe(u, v); okTexel {
					uvs = append(uvs, float32(texel[0]), float32(texel[1]),
						float32(texel[2]), float32(texel[3]))
				}
			}
			// Centro del quad: las esquinas de la celda son fondo; el centro
			// sí cae sobre el trazo del glifo.
			uc := (pares[0][0] + pares[1][0] + pares[2][0] + pares[3][0]) / 4
			vc := (pares[0][1] + pares[1][1] + pares[2][1] + pares[3][1]) / 4
			if texel, okTexel := e.texturaDe(uc, vc); okTexel {
				uvs = append(uvs, uc, vc, float32(texel[0]), float32(texel[1]),
					float32(texel[2]), float32(texel[3]))
			}
			fmt.Fprintf(os.Stderr, "D2 modo=%d primero=%d count=%d vbo=%d len=%d vptr=0x%X vsize=%d vstride=%d traslacion=%v mv=%v proy=%v verts=%v uvs=%v\n",
				modo, primero, count, e.VBOActual, len(vbo),
				e.GLPunteros["glVertexPointer"], e.VertexSize, e.VertexStride,
				[4]float32{e.Matriz[12], e.Matriz[13], e.Matriz[14], e.Matriz[15]},
				[6]float32{e.Matriz[0], e.Matriz[1], e.Matriz[4], e.Matriz[5], e.Matriz[8], e.Matriz[9]},
				[4]float32{e.Proyeccion[0], e.Proyeccion[5], e.Proyeccion[12], e.Proyeccion[13]}, vs, uvs)
		}
	}
	if !e.cuadroDibujado {
		// La app fija la proyección después del clear: la cámara del cuadro
		// se toma en la primera llamada de dibujo, no al limpiar.
		e.ProyeccionCuadro, e.MatrizCuadro = e.Proyeccion, e.Matriz
		e.CuadroValido, e.cuadroDibujado = true, true
	}
	if count > e.MaximoVertices {
		e.MaximoVertices = count
	}
	// El motor copia el estado de textura directamente en su contexto GL
	// (sio2ImageBind), sin pasar por glBindTexture: HLE no ve ese cambio y
	// deja la textura 0 enlazada al dibujar el HUD. Para los quads de la
	// fuente usamos la textura realmente subida desde el atlas TGA.
	texGuardada := e.TexturaActiva
	if e.FuenteVBO != 0 && e.FuenteTextura != 0 && e.TexCoordBuffer == e.FuenteVBO &&
		len(e.Texturas[e.FuenteTextura]) > 0 {
		e.TexturaActiva = e.FuenteTextura
		defer func() { e.TexturaActiva = texGuardada }()
	}
	backend := e.backendGL()
	dir, ok := e.GLPunteros["glVertexPointer"]
	// Con un VBO enlazado los vértices viven en el buffer (el puntero, si lo
	// hay, es un desplazamiento); sin él, en la memoria de la app.
	vbo := e.VBODatos[e.VBOActual]
	if d := e.VBODatos[e.VertexBuffer]; len(d) > 0 {
		vbo = d
	}
	uvVBO := e.VBODatos[e.TexCoordBuffer]
	if len(vbo) > 0 {
		// Con VBO enlazado los vértices están en el buffer aunque
		// glVertexPointer recibiera puntero 0: el mapa GLPunteros no guarda
		// entradas nulas y `ok` quedaba falso, saltándose todos los dibujos
		// del IPA iPad (una textura 2D y después la escena).
		ok = true
	} else {
		ok = dir != 0
	}
	if !ok || count > 1<<20 {
		e.CuadroSaltados++
		return
	}
	verts := e.vertsCuadro[:0]
	uvs := e.uvsCuadro[:0]
	zs := e.zsCuadro[:0]
	ws := e.wsCuadro[:0]
	conTextura := e.UsaTextura && e.TexCoordPtr != 0 && e.TexCoordSize >= 2 &&
		len(e.Texturas[e.TexturaActiva]) > 0
	strideUV := e.TexCoordStride
	if strideUV == 0 {
		strideUV = e.TexCoordSize * 4
	}
	// El número de componentes lo fija glVertexPointer (la app usa 3): con
	// stride 0 el hueco entre vértices es size×4, no 8 fijo.
	strideV := e.VertexStride
	if strideV == 0 {
		strideV = e.VertexSize * 4
		if strideV < 8 {
			strideV = 8
		}
	}
	base := dir
	if vbo != nil {
		base = vptrOffset(e.GLPunteros["glVertexPointer"])
	}
	m := matrizProducto(e.Proyeccion, e.Matriz)
	for i := uint32(0); i < count; i++ {
		x, y, z, okVertice := leerTerna(vbo, base, primero+i, strideV, memoria)
		if !okVertice {
			break
		}
		if math.IsNaN(float64(x)) || math.IsNaN(float64(y)) {
			continue
		}
		if e.TexCoordBuffer == e.FuenteVBO && e.FuenteVBO != 0 {
			// La ortho ya deja los dos bloques del HUD en sus posiciones de
			// pantalla: "Accel:" con base 5 y la versión con base 141. Las
			// correcciones ±135/140 de antes movían "Accel:" a x≈−148
			// (fuera de pantalla) y la versión al borde derecho; por eso el
			// check contaba accion=0. Medido en la UI con la sonda hud.
			if e.TextoActual != "" && (e.HUDTextos == nil || len(e.HUDTextos) < 32) {
				if e.HUDTextos == nil {
					e.HUDTextos = map[string][]float32{}
				}
				{
					// Última aparición: se sobrescribe la anterior para que
					// la sonda refleje la posición vigente, no la del primer
					// fotograma (antes de fijar la ortho del HUD).
					// Se guarda también la UV del primer vértice y el texel
					// que devuelve el muestreo: distingue «el atlas es tenue»
					// de «la UV cae en el borde de la celda del glifo».
					var uu, vv float32
					if conTextura {
						uu, vv = leerUV(uvVBO, e.TexCoordPtr, primero+i, strideUV, e.TexCoordTipo, memoria)
					}
					registro := []float32{e.TextoBaseX, x, uu, vv}
					if texel, okTexel := e.texturaDe(uu, vv); okTexel {
						registro = append(registro, float32(texel[0]), float32(texel[1]),
							float32(texel[2]), float32(texel[3]))
					}
					// Mismo muestreo con la textura que la app enlazó de
					// verdad (antes del forzado a FuenteTextura).
					e.TexturaActiva = texGuardada
					if texel, okTexel := e.texturaDe(uu, vv); okTexel {
						registro = append(registro, float32(texel[0]), float32(texel[1]),
							float32(texel[2]), float32(texel[3]))
					}
					e.TexturaActiva = e.FuenteTextura
					registro = append(registro, float32(e.TexCoordBuffer), float32(e.FuenteVBO))
					// Matrices que producen la x: se registran para poder
					// reconstruir el mapeo base 5 -> x de pantalla.
					registro = append(registro, e.Proyeccion[0], e.Proyeccion[5],
						e.Proyeccion[12], e.Proyeccion[13], e.Matriz[12], e.Matriz[13])
					if conTextura {
						registro = append(registro, 1)
					} else {
						registro = append(registro, 0)
					}
					registro = append(registro, float32(e.ColorActual[0]), float32(e.ColorActual[1]), float32(e.ColorActual[2]), float32(e.ColorActual[3]))
					if e.BlendActivo {
						registro = append(registro, 1)
					} else {
						registro = append(registro, 0)
					}
					registro = append(registro, float32(e.BlendSrc), float32(e.BlendDst))
					e.HUDTextos[e.TextoActual] = registro
				}
			}
			if os.Getenv("IOS_DUMP_HUD") != "" && i == 0 {
				if e.hudVistos == nil {
					e.hudVistos = map[string]bool{}
				}
				if !e.hudVistos[e.TextoActual] {
					e.hudVistos[e.TextoActual] = true
					fmt.Fprintf(os.Stderr, "HUDFONT texto=%q base=%v xVertice=%v\n", e.TextoActual, e.TextoBaseX, x)
				}
			}
		}
		if e.TexCoordBuffer == e.FuenteVBO && e.FuenteVBO != 0 {
			// El atlas se sube con V creciente hacia abajo; sin invertir Y el
			// texto del HUD sale boca abajo.
			y = -y
		}
		wz := m[2]*x + m[6]*y + m[10]*z + m[14]
		ww := m[3]*x + m[7]*y + m[11]*z + m[15]
		wx := m[0]*x + m[4]*y + m[8]*z + m[12]
		wy := m[1]*x + m[5]*y + m[9]*z + m[13]
		if ww != 0 {
			wx /= ww
			wy /= ww
			wz /= ww
		}
		if math.IsNaN(float64(wx)) || math.IsNaN(float64(wy)) {
			continue
		}
		x, y = wx, wy
		switch modo {
		case 0: // GL_POINTS
			backend.Punto(e.instantaneaGL(), VerticeGL{X: x, Y: y})
		case 4, 5, 6: // TRIANGLES / TRIANGLE_FAN / TRIANGLE_STRIP
			var u, v float32
			if conTextura {
				u, v = leerUV(uvVBO, e.TexCoordPtr, primero+i, strideUV, e.TexCoordTipo, memoria)
			}
			verts = append(verts, [2]float32{x, y})
			uvs = append(uvs, [2]float32{u, v})
			zs = append(zs, wz)
			ws = append(ws, ww)
		}
	}
	// Rectángulo en píxeles del texto dibujado: se pasa cada vértice por el
	// mismo mapeo NDC->píxel del rasterizador y se anexa a la entrada de la
	// sonda hud como [minX, minY, maxX, maxY] para situar cada cadena.
	if e.TextoActual != "" && e.TexCoordBuffer == e.FuenteVBO && e.FuenteVBO != 0 && len(verts) > 0 {
		if reg, visto := e.HUDTextos[e.TextoActual]; visto && len(reg) < 32 {
			px0, py0 := e.pixNDC(verts[0][0], verts[0][1])
			minPX, maxPX, minPY, maxPY := px0, px0, py0, py0
			for _, v := range verts[1:] {
				px, py := e.pixNDC(v[0], v[1])
				if px < minPX {
					minPX = px
				}
				if px > maxPX {
					maxPX = px
				}
				if py < minPY {
					minPY = py
				}
				if py > maxPY {
					maxPY = py
				}
			}
			e.HUDTextos[e.TextoActual] = append(reg, float32(minPX), float32(minPY), float32(maxPX), float32(maxPY))
		}
	}
	e.vertsCuadro, e.uvsCuadro, e.zsCuadro, e.wsCuadro = verts, uvs, zs, ws
	// Un triángulo se dibuja texturizado sólo si la app habilitó
	// GL_TEXTURE_2D y publicó coordenadas para él; si no, conserva el color
	// plano de su glColor4f.
	// La app desactiva GL_DEPTH_TEST para el pase 2D del HUD: sin esto el
	// texto se ocultaba detrás de la geometría 3D y sólo asomaban fragmentos.
	conZ := e.DepthTest && len(e.Profundidad) == e.Ancho*e.Alto && len(ws) == len(verts)
	// El frontend ya transformó los vértices a NDC: el backend solo
	// rasteriza. La instantánea se captura por triángulo, como el
	// rasterizador software leía el estado hasta C1.
	tri := func(a, b, c int) {
		inst := e.instantaneaGL()
		inst.ConZ = conZ
		vert := func(k int) VerticeGL {
			return VerticeGL{X: verts[k][0], Y: verts[k][1], Z: zs[k], W: ws[k], U: uvs[k][0], V: uvs[k][1]}
		}
		if conTextura {
			e.Texturizados++
			backend.TrianguloTexturizado(inst, vert(a), vert(b), vert(c))
			return
		}
		e.PlanosDibujados++
		backend.TrianguloPlano(inst, vert(a), vert(b), vert(c))
	}
	e.CuadroTriangulos += len(verts) / 3
	if e.ObjetoActual != 0 {
		if e.TriangulosObjeto == nil {
			e.TriangulosObjeto = map[uint32]int{}
		}
		e.TriangulosObjeto[e.ObjetoActual] += len(verts) / 3
	}
	switch modo {
	case 4:
		for k := 0; k+2 < len(verts); k += 3 {
			tri(k, k+1, k+2)
		}
	case 5:
		for k := 1; k+1 < len(verts); k++ {
			tri(0, k, k+1)
		}
	case 6:
		for k := 0; k+2 < len(verts); k++ {
			if k%2 == 0 {
				tri(k, k+1, k+2)
			} else {
				tri(k+1, k, k+2)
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
	e.CuadroLlamadas++
	if math.Abs(float64(e.Proyeccion[0])) < 0.05 && e.Proyeccion[0] != 0 {
		e.Dibujos2D++
	}
	if !e.cuadroDibujado {
		e.ProyeccionCuadro, e.MatrizCuadro = e.Proyeccion, e.Matriz
		e.CuadroValido, e.cuadroDibujado = true, true
	}
	if count > e.MaximoElementos {
		e.MaximoElementos = count
	}
	vertices := e.VBODatos[e.VBOActual]
	if d := e.VBODatos[e.VertexBuffer]; len(d) > 0 {
		vertices = d
	}
	uvDatos := e.VBODatos[e.TexCoordBuffer]
	indices := e.VBODatos[e.VBOIndice]
	if len(vertices) == 0 || len(indices) == 0 {
		e.CuadroSaltados++
		if depurarGL {
			fmt.Fprintf(os.Stderr, "ELEMSALTA vboV=%d(%d) vboI=%d(%d) count=%d\n",
				e.VBOActual, len(vertices), e.VBOIndice, len(indices), count)
		}
		return
	}
	// Con un VBO enlazado los punteros son desplazamientos dentro del buffer;
	// sin él apuntan a la memoria de la app. Ambos casos son legales en
	// OpenGL ES 1.1 y la app usa los dos.
	vptr := e.GLPunteros["glVertexPointer"]
	strideV := e.VertexStride
	if strideV == 0 {
		strideV = e.VertexSize * 4
		if strideV < 8 {
			strideV = 8
		}
	}
	leerVertice := func(indice uint32) (float32, float32, bool) {
		return leerPar(vertices, vptr, indice, strideV, memoria)
	}
	leerVertice3 := func(indice uint32) (float32, float32, float32, bool) {
		if e.VertexSize < 3 {
			x, y, ok := leerVertice(indice)
			return x, y, 0, ok
		}
		return leerTerna(vertices, vptr, indice, strideV, memoria)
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
		x, y, z, okVertice := leerVertice3(indice)
		if !okVertice {
			break
		}
		if realUtilizable {
			wx := transform[0]*x + transform[4]*y + transform[8]*z + transform[12]
			wy := transform[1]*x + transform[5]*y + transform[9]*z + transform[13]
			ww := transform[3]*x + transform[7]*y + transform[11]*z + transform[15]
			if ww != 0 {
				wx /= ww
				wy /= ww
			}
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
	// La proyección de la app es de perspectiva (w = -z de la vista) y se
	// aplica vértice a vértice. El encuadre por caja queda sólo para el caso
	// degenerado de una proyección identidad: exigir que la mitad de los
	// vértices caiga en pantalla era un criterio falso (el nivel es más
	// grande que la vista) y forzaba el respaldo en casi todo el mundo.
	usarReal := proyeccionReal && realUtilizable && total > 0
	// Sin proyección real no se dibuja: encuadrar por caja cada llamada
	// pintaba quads gigantes que tapaban la escena (era el respaldo de cuando
	// las matrices no se conservaban).
	if !usarReal {
		return
	}
	verts := e.vertsCuadro[:0]
	uvs := e.uvsCuadro[:0]
	zs := e.zsCuadro[:0]
	ws := e.wsCuadro[:0]
	// Coordenadas de textura por vértice: la app las entrega con
	// glTexCoordPointer y aquí se leen en el mismo orden que los vértices.
	conTextura := e.UsaTextura && e.TexCoordPtr != 0 && e.TexCoordSize >= 2 &&
		len(e.Texturas[e.TexturaActiva]) > 0
	componentesUV := uint32(4)
	switch e.TexCoordTipo {
	case 0x1406: // GL_FLOAT
		componentesUV = 4
	case 0x1402, 0x1403: // GL_SHORT / GL_UNSIGNED_SHORT
		componentesUV = 2
	}
	strideUV := e.TexCoordStride
	if strideUV == 0 {
		strideUV = e.TexCoordSize * componentesUV
	}
	backend := e.backendGL()
	for k := uint32(0); k < count; k++ {
		indice, ok := indiceEn(vertices, indices, indir, k, tam)
		if !ok {
			continue
		}
		x, y, z, okVertice := leerVertice3(indice)
		if !okVertice {
			break
		}
		wx := transform[0]*x + transform[4]*y + transform[8]*z + transform[12]
		wy := transform[1]*x + transform[5]*y + transform[9]*z + transform[13]
		wz := transform[2]*x + transform[6]*y + transform[10]*z + transform[14]
		ww := transform[3]*x + transform[7]*y + transform[11]*z + transform[15]
		if ww != 0 {
			wx /= ww
			wy /= ww
			wz /= ww
		}
		if math.IsNaN(float64(wx)) || math.IsNaN(float64(wy)) {
			continue
		}
		if modo == 0 {
			backend.Punto(e.instantaneaGL(), VerticeGL{X: wx, Y: wy})
			continue
		}
		var u, v float32
		if conTextura {
			u, v = leerUV(uvDatos, e.TexCoordPtr, indice, strideUV, e.TexCoordTipo, memoria)
		}
		verts = append(verts, [2]float32{wx, wy})
		uvs = append(uvs, [2]float32{u, v})
		zs = append(zs, wz)
		ws = append(ws, ww)
	}
	e.vertsCuadro, e.uvsCuadro, e.zsCuadro, e.wsCuadro = verts, uvs, zs, ws
	conZ := usarReal && len(e.Profundidad) == e.Ancho*e.Alto
	e.CuadroTriangulos += len(verts) / 3
	if e.ObjetoActual != 0 {
		if e.TriangulosObjeto == nil {
			e.TriangulosObjeto = map[uint32]int{}
		}
		e.TriangulosObjeto[e.ObjetoActual] += len(verts) / 3
	}
	for k := 0; k+2 < len(verts); k += 3 {
		inst := e.instantaneaGL()
		inst.ConZ = conZ
		vert := func(n int) VerticeGL {
			return VerticeGL{X: verts[n][0], Y: verts[n][1], Z: zs[n], W: ws[n], U: uvs[n][0], V: uvs[n][1]}
		}
		if conTextura {
			backend.TrianguloTexturizado(inst, vert(k), vert(k+1), vert(k+2))
			continue
		}
		backend.TrianguloPlano(inst, vert(k), vert(k+1), vert(k+2))
	}
	e.actualizarTrama()
}

func (e *EstadoHLE) presentarCuadro() {
	e.presentarDatos(e.Framebuffer)
}

// presentarDatos guarda las métricas y los bytes del cuadro medido. Con el
// hash perezoso el cuadro terminado vive en FramebufferPendiente, no en
// Framebuffer (que ya es el cuadro nuevo en curso).
func (e *EstadoHLE) presentarDatos(datos []byte) {
	if e.Pixeles > 0 {
		e.UltimosPixeles = e.Pixeles
		e.UltimoTramaHash = e.TramaHash
		if len(e.UltimoFramebuffer) != len(datos) {
			e.UltimoFramebuffer = make([]byte, len(datos))
		}
		copy(e.UltimoFramebuffer, datos)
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
	e.medirTrama(e.Framebuffer, e.ColorLimpio)
	e.tramaSucia = false
}

// medirTrama calcula huella y píxeles de unos bytes RGBA contra el color de
// limpieza dado, sin tocar la marca de sucio: un cuadro pendiente se mide con
// el color que tenía al copiarse mientras el cuadro nuevo sigue dibujándose.
func (e *EstadoHLE) medirTrama(datos []byte, color [4]uint8) {
	h := fnv.New64a()
	_, _ = h.Write(datos)
	e.TramaHash = h.Sum64()
	e.Pixeles = 0
	for i := 0; i+3 < len(datos); i += 4 {
		if datos[i] != color[0] ||
			datos[i+1] != color[1] ||
			datos[i+2] != color[2] {
			e.Pixeles++
		}
	}
	e.pixelesColor = color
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
	if e.tramaPendiente {
		e.tramaPendiente = false
		e.medirTrama(e.FramebufferPendiente, e.colorPendiente)
		e.presentarDatos(e.FramebufferPendiente)
	}
	if !e.tramaSucia {
		return
	}
	if e.cuadroIgualAlUltimo() {
		e.reutilizarUltimoCuadro()
		return
	}
	e.calcularTrama()
}

// rellenarPatron repite patron en dst por duplicación: cada copia duplica lo
// ya escrito, así que se mueven O(n) bytes con memmove vectorizado en vez de
// un store de 4 bytes por píxel.
func rellenarPatron(dst, patron []byte) {
	n := copy(dst, patron)
	for n < len(dst) {
		n += copy(dst[n:], dst[:n])
	}
}

// rellenar32 repite valor en dst por duplicación.
func rellenar32[T ~uint32 | ~float32](dst []T, valor T) {
	if len(dst) == 0 {
		return
	}
	dst[0] = valor
	n := 1
	for n < len(dst) {
		n += copy(dst[n:], dst[:n])
	}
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

// guardarTextura copia una textura subida por la app y la deja en RGBA. La app
// la sube con glTexSubImage2D desde el búfer que llenó su decodificador, con
// formato GL_RGB (3 componentes), GL_BGR, GL_RGBA o GL_BGRA; se normaliza aquí
// en lugar de en cada muestreo.
func (e *EstadoHLE) guardarTextura(ancho, alto, formato, pixeles uint32, memoria *core.MemoriaPlana) {
	if ancho == 0 || alto == 0 || ancho > 4096 || alto > 4096 || pixeles == 0 {
		return
	}
	componentes := uint32(4)
	switch formato {
	case 0x1907, 0x1909: // GL_RGB / GL_BGR
		componentes = 3
	case 0x1908, 0x190A: // GL_RGBA / GL_BGRA
		componentes = 4
	case 0x1903, 0x1906: // GL_RED / GL_ALPHA
		componentes = 1
	}
	total := ancho * alto * componentes
	if uint64(pixeles)+uint64(total) > uint64(memoria.Tamano()) || total > 16<<20 {
		return
	}
	origen := memoria.Rango(pixeles, total)
	if origen == nil {
		return
	}
	rgba := make([]byte, ancho*alto*4)
	for i := uint32(0); i < ancho*alto; i++ {
		d := i * 4
		switch {
		case formato == 0x1909: // BGR
			rgba[d], rgba[d+1], rgba[d+2], rgba[d+3] = origen[i*3+2], origen[i*3+1], origen[i*3], 255
		case componentes == 3:
			rgba[d], rgba[d+1], rgba[d+2], rgba[d+3] = origen[i*3], origen[i*3+1], origen[i*3+2], 255
		case formato == 0x190A: // BGRA
			rgba[d], rgba[d+1], rgba[d+2], rgba[d+3] = origen[i*4+2], origen[i*4+1], origen[i*4], origen[i*4+3]
		case componentes == 4:
			copy(rgba[d:d+4], origen[i*4:i*4+4])
		default: // un componente: gris
			v := origen[i]
			rgba[d], rgba[d+1], rgba[d+2], rgba[d+3] = v, v, v, 255
		}
	}
	if depurarGL {
		fmt.Fprintf(os.Stderr, "TEXTURA id=0x%X %dx%d formato=0x%X\n", e.TexturaActiva, ancho, alto, formato)
	}
	if e.TexturaActiva == 1 {
		var muestra []byte
		for i := 0; i < 16 && i < len(origen); i++ {
			muestra = append(muestra, origen[i])
		}
		nz := 0
		for _, b := range origen {
			if b != 0 {
				nz++
			}
		}
		fmt.Fprintf(os.Stderr, "TEX1 fmt=0x%X comp=%d %dx%d origen=%v rgba0=%v noCeros=%d/%d\n",
			formato, componentes, ancho, alto, muestra, rgba[:4], nz, len(origen))
	}
	e.Texturas[e.TexturaActiva] = rgba
	e.TexturaAncho[e.TexturaActiva] = ancho
	e.TexturaAlto[e.TexturaActiva] = alto
	// Volcado opcional del atlas a disco para analizarlo fuera del emulador.
	if dir := os.Getenv("IOS_DUMP_TEX_FILE"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			ruta := fmt.Sprintf("%s/tex-%d-%dx%d.rgba", dir, e.TexturaActiva, ancho, alto)
			if err := os.WriteFile(ruta, rgba, 0o644); err == nil {
				fmt.Fprintf(os.Stderr, "TEXDUMP id=0x%X %dx%d -> %s\n", e.TexturaActiva, ancho, alto, ruta)
			}
		}
	}
}

// factorMezcla evalúa un factor de glBlendFunc para un canal.
func factorMezcla(enum uint32, src, dst [4]uint8, canal int) float32 {
	s := float32(src[canal]) / 255
	d := float32(dst[canal]) / 255
	sa := float32(src[3]) / 255
	da := float32(dst[3]) / 255
	switch enum {
	case 0x0: // GL_ZERO
		return 0
	case 0x1: // GL_ONE
		return 1
	case 0x300: // GL_SRC_COLOR
		return s
	case 0x301: // GL_ONE_MINUS_SRC_COLOR
		return 1 - s
	case 0x302: // GL_SRC_ALPHA
		return sa
	case 0x303: // GL_ONE_MINUS_SRC_ALPHA
		return 1 - sa
	case 0x304: // GL_DST_ALPHA
		return da
	case 0x305: // GL_ONE_MINUS_DST_ALPHA
		return 1 - da
	case 0x306: // GL_DST_COLOR
		return d
	case 0x307: // GL_ONE_MINUS_DST_COLOR
		return 1 - d
	case 0x308: // GL_SRC_ALPHA_SATURATE
		if canal == 3 {
			return 1
		}
		if sa < 1-da {
			return sa
		}
		return 1 - da
	}
	return 0
}

// mezclarPixel escribe src en dst aplicando la mezcla GL vigente.
func (e *EstadoHLE) mezclarPixel(dst []byte, src [4]uint8) {
	if !e.BlendActivo {
		dst[0], dst[1], dst[2], dst[3] = src[0], src[1], src[2], src[3]
		return
	}
	// Caminos rápidos para las combinaciones que usa la app, equivalentes al
	// bucle genérico pero sin un switch por canal: (SRC_ALPHA, ONE) y
	// (SRC_ALPHA, ONE_MINUS_SRC_ALPHA).
	if e.BlendSrc == 0x302 {
		sa := float32(src[3]) / 255
		switch e.BlendDst {
		case 0x1: // GL_ONE
			for k := 0; k < 4; k++ {
				v := float32(src[k])*sa + float32(dst[k])
				if v > 255 {
					v = 255
				}
				dst[k] = uint8(v + 0.5)
			}
			return
		case 0x303: // GL_ONE_MINUS_SRC_ALPHA
			inv := 1 - sa
			for k := 0; k < 4; k++ {
				v := float32(src[k])*sa + float32(dst[k])*inv
				if v > 255 {
					v = 255
				}
				dst[k] = uint8(v + 0.5)
			}
			return
		}
	}
	var d [4]uint8
	copy(d[:], dst[:4])
	for k := 0; k < 4; k++ {
		fs := factorMezcla(e.BlendSrc, src, d, k)
		fd := factorMezcla(e.BlendDst, src, d, k)
		v := float32(src[k])*fs + float32(d[k])*fd
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		dst[k] = uint8(v + 0.5)
	}
}

// texturaDe muestrea la textura activa con repetición y filtro bilineal, el
// estado que deja la app con glTexParameteri.
func (e *EstadoHLE) texturaDe(u, v float32) ([4]uint8, bool) {
	datos := e.Texturas[e.TexturaActiva]
	ancho, alto := e.TexturaAncho[e.TexturaActiva], e.TexturaAlto[e.TexturaActiva]
	if len(datos) == 0 || ancho == 0 || alto == 0 {
		return [4]uint8{}, false
	}
	tx := u*float32(ancho) - 0.5
	ty := v*float32(alto) - 0.5
	x0 := int(math.Floor(float64(tx)))
	y0 := int(math.Floor(float64(ty)))
	fx := tx - float32(x0)
	fy := ty - float32(y0)
	envolver := func(x, y int) int {
		x %= int(ancho)
		if x < 0 {
			x += int(ancho)
		}
		y %= int(alto)
		if y < 0 {
			y += int(alto)
		}
		return (y*int(ancho) + x) * 4
	}
	i00 := envolver(x0, y0)
	i10 := envolver(x0+1, y0)
	i01 := envolver(x0, y0+1)
	i11 := envolver(x0+1, y0+1)
	var c [4]uint8
	for k := 0; k < 4; k++ {
		a := float32(datos[i00+k])*(1-fx) + float32(datos[i10+k])*fx
		b := float32(datos[i01+k])*(1-fx) + float32(datos[i11+k])*fx
		c[k] = uint8(a*(1-fy) + b*fy)
	}
	return c, true
}

// trianguloTexturizado rellena un triángulo muestreando la textura activa con
// coordenadas UV interpoladas por baricéntricas.
func (e *EstadoHLE) trianguloTexturizado(ax, ay, bx, by, cx, cy, ua, va, ub, vb, uc, vc float32) {
	e.trianguloTexturizadoZ(ax, ay, 1, 1, bx, by, 1, 1, cx, cy, 1, 1, ua, va, ub, vb, uc, vc, false)
}

// trianguloTexturizadoZ es la variante con prueba de profundidad.
// esCaraTrasera aplica GL_CULL_FACE con la convención que publica la app.
// Sólo se usa en el pase 3D: el HUD 2D no se recorta.
func (e *EstadoHLE) esCaraTrasera(x0, y0, x1, y1, x2, y2 float32) bool {
	if !e.CullActivo || e.Proyeccion[0] <= 0.05 {
		return false
	}
	cross := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
	front := cross > 0
	if e.CaraFrontal == 0x900 {
		front = cross < 0
	}
	if e.CullModo == 0x408 {
		return true
	}
	if e.CullModo == 0x404 {
		return front
	}
	return !front
}

func (e *EstadoHLE) trianguloTexturizadoZ(ax, ay, az, aw, bx, by, bz, bw, cx, cy, cz, cw float32,
	ua, va, ub, vb, uc, vc float32, conZ bool) {
	if conZ && (len(e.Profundidad) != e.Ancho*e.Alto || aw == 0 || bw == 0 || cw == 0) {
		conZ = false
	}
	iw0, iw1, iw2 := 1/aw, 1/bw, 1/cw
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
	if e.esCaraTrasera(fx0, fy0, fx1, fy1, fx2, fy2) {
		return
	}
	if len(e.triangulosStaging) < 2048*7 {
		e.triangulosStaging = append(e.triangulosStaging,
			float32(x0), float32(y0), float32(x1), float32(y1), float32(x2), float32(y2),
			float32(len(e.triangulosStaging)/7))
	}
	invDen := 1 / den
	a0, b0 := fy1-fy2, fx2-fx1
	a1, b1 := fy2-fy0, fx0-fx2
	// La textura activa se resuelve una vez por triángulo y no por píxel: los
	// tres mapas del estado y la llamada por píxel dominaban el perfil.
	datos := e.Texturas[e.TexturaActiva]
	ancho, alto := int(e.TexturaAncho[e.TexturaActiva]), int(e.TexturaAlto[e.TexturaActiva])
	anchoF, altoF := float32(ancho), float32(alto)
	fb := e.Framebuffer
	conMezcla := e.BlendActivo
	// En cada fila los tres tests baricéntricos son afines en px: se despeja el
	// intervalo que puede estar cubierto y se recorre sólo ese tramo. El margen
	// de un píxel absorbe el truncado y los tests por píxel siguen decidiendo.
	ka0, ka1 := a0*invDen, a1*invDen
	for py := minY; py <= maxY; py++ {
		fy := float32(py) + 0.5
		dy := fy - fy2
		baseFila := (py * e.Ancho) * 4
		kb0 := (a0*(0.5-fx2) + b0*dy) * invDen
		kb1 := (a1*(0.5-fx2) + b1*dy) * invDen
		lo, hi := minX, maxX
		if ka0 > 0 {
			if v := int(-kb0 / ka0); v > lo {
				lo = v
			}
		} else if ka0 < 0 {
			if v := int(-kb0 / ka0); v < hi {
				hi = v
			}
		} else if kb0 < 0 {
			continue
		}
		if ka1 > 0 {
			if v := int(-kb1 / ka1); v > lo {
				lo = v
			}
		} else if ka1 < 0 {
			if v := int(-kb1 / ka1); v < hi {
				hi = v
			}
		} else if kb1 < 0 {
			continue
		}
		if kas, kbs := ka0+ka1, kb0+kb1; kas > 0 {
			if v := int((1 - kbs) / kas); v < hi {
				hi = v
			}
		} else if kas < 0 {
			if v := int((1 - kbs) / kas); v > lo {
				lo = v
			}
		} else if kbs > 1 {
			continue
		}
		lo--
		hi++
		if lo < minX {
			lo = minX
		}
		if hi > maxX {
			hi = maxX
		}
		for px := lo; px <= hi; px++ {
			fx := float32(px) + 0.5
			dx := fx - fx2
			l0 := (a0*dx + b0*dy) * invDen
			if l0 < 0 {
				continue
			}
			l1 := (a1*dx + b1*dy) * invDen
			if l1 < 0 || l0+l1 > 1 {
				continue
			}
			l2 := 1 - l0 - l1
			if conZ {
				iwp := l0*iw0 + l1*iw1 + l2*iw2
				if iwp == 0 {
					continue
				}
				z := (l0*az*iw0 + l1*bz*iw1 + l2*cz*iw2) / iwp
				di := py*e.Ancho + px
				if z >= e.Profundidad[di] {
					e.FragmentosZRechazados++
					continue
				}
				e.Profundidad[di] = z
			}
			// Sin textura válida el muestreo falla en el primer píxel cubierto
			// y se abandona el triángulo (igual que antes, tras escribir Z).
			if len(datos) == 0 || ancho == 0 || alto == 0 {
				return
			}
			tx := (l0*ua+l1*ub+l2*uc)*anchoF - 0.5
			ty := (l0*va+l1*vb+l2*vc)*altoF - 0.5
			// Floor sin math.Floor: en wasm la llamada a la libm es cara y el
			// truncado hacia cero sólo difiere para negativos no enteros.
			ix := int(tx)
			if tx < 0 && tx != float32(ix) {
				ix--
			}
			iy := int(ty)
			if ty < 0 && ty != float32(iy) {
				iy--
			}
			ffx := tx - float32(ix)
			ffy := ty - float32(iy)
			ufx, ufy := 1-ffx, 1-ffy
			// La envoltura con % es una división entera por píxel (dos por
			// texel): en el caso común el índice ya cae dentro y basta la
			// rama. El resto conserva el resultado exacto para UV fuera.
			x0 := ix
			if x0 < 0 || x0 >= ancho {
				x0 %= ancho
				if x0 < 0 {
					x0 += ancho
				}
			}
			x1 := x0 + 1
			if x1 == ancho {
				x1 = 0
			}
			y0 := iy
			if y0 < 0 || y0 >= alto {
				y0 %= alto
				if y0 < 0 {
					y0 += alto
				}
			}
			y1 := y0 + 1
			if y1 == alto {
				y1 = 0
			}
			f00 := (y0*ancho + x0) * 4
			f10 := (y0*ancho + x1) * 4
			f01 := (y1*ancho + x0) * 4
			f11 := (y1*ancho + x1) * 4
			var c [4]uint8
			// Con pesos nulos el bilineal es exactamente el texel: t*1+t'*0
			// da t en coma flotante, así que se puede saltar la aritmética
			// sin cambiar ni un bit.
			if ffx == 0 && ffy == 0 {
				for k := 0; k < 4; k++ {
					c[k] = datos[f00+k]
				}
			} else if ffx == 0 {
				for k := 0; k < 4; k++ {
					a := float32(datos[f00+k])
					b := float32(datos[f01+k])
					c[k] = uint8(a*ufy + b*ffy)
				}
			} else if ffy == 0 {
				for k := 0; k < 4; k++ {
					a := float32(datos[f00+k])*ufx + float32(datos[f10+k])*ffx
					c[k] = uint8(a)
				}
			} else {
				for k := 0; k < 4; k++ {
					a := float32(datos[f00+k])*ufx + float32(datos[f10+k])*ffx
					b := float32(datos[f01+k])*ufx + float32(datos[f11+k])*ffx
					c[k] = uint8(a*ufy + b*ffy)
				}
			}
			i := baseFila + px*4
			if conMezcla {
				e.mezclarPixel(fb[i:i+4], c)
			} else {
				fb[i], fb[i+1], fb[i+2], fb[i+3] = c[0], c[1], c[2], c[3]
			}
		}
	}
}

// leerPar lee dos float32 de la fuente de un atributo: un VBO (desplazamiento
// desde su inicio) o la memoria de la app (dirección absoluta).
func leerPar(datos []byte, base, indice, stride uint32, memoria *core.MemoriaPlana) (float32, float32, bool) {
	off := uint64(base) + uint64(indice)*uint64(stride)
	if len(datos) > 0 {
		if off+8 > uint64(len(datos)) {
			return 0, 0, false
		}
		return math.Float32frombits(binary.LittleEndian.Uint32(datos[off : off+4])),
			math.Float32frombits(binary.LittleEndian.Uint32(datos[off+4 : off+8])), true
	}
	if off+8 > uint64(memoria.Tamano()) {
		return 0, 0, false
	}
	return math.Float32frombits(memoria.Leer32(uint32(off))),
		math.Float32frombits(memoria.Leer32(uint32(off) + 4)), true
}

// leerUV lee las coordenadas de textura de un vértice con el tipo declarado
// en glTexCoordPointer.
func leerUV(datos []byte, base, indice, stride, tipo uint32, memoria *core.MemoriaPlana) (float32, float32) {
	off := uint64(base) + uint64(indice)*uint64(stride)
	if len(datos) > 0 {
		if off+8 > uint64(len(datos)) {
			return 0, 0
		}
		switch tipo {
		case 0x1406:
			return math.Float32frombits(binary.LittleEndian.Uint32(datos[off : off+4])),
				math.Float32frombits(binary.LittleEndian.Uint32(datos[off+4 : off+8]))
		case 0x1402:
			return float32(int16(binary.LittleEndian.Uint16(datos[off : off+2]))),
				float32(int16(binary.LittleEndian.Uint16(datos[off+2 : off+4])))
		case 0x1403:
			return float32(binary.LittleEndian.Uint16(datos[off : off+2])),
				float32(binary.LittleEndian.Uint16(datos[off+2 : off+4]))
		}
		return 0, 0
	}
	if off+8 > uint64(memoria.Tamano()) {
		return 0, 0
	}
	switch tipo {
	case 0x1402:
		return float32(int16(memoria.Leer16(uint32(off)))), float32(int16(memoria.Leer16(uint32(off) + 2)))
	case 0x1403:
		return float32(memoria.Leer16(uint32(off))), float32(memoria.Leer16(uint32(off) + 2))
	}
	return math.Float32frombits(memoria.Leer32(uint32(off))),
		math.Float32frombits(memoria.Leer32(uint32(off) + 4))
}

// leerTerna lee tres float32 de la fuente de un atributo (VBO o memoria).
func leerTerna(datos []byte, base, indice, stride uint32, memoria *core.MemoriaPlana) (float32, float32, float32, bool) {
	off := uint64(base) + uint64(indice)*uint64(stride)
	if len(datos) > 0 {
		if off+12 > uint64(len(datos)) {
			return 0, 0, 0, false
		}
		return math.Float32frombits(binary.LittleEndian.Uint32(datos[off : off+4])),
			math.Float32frombits(binary.LittleEndian.Uint32(datos[off+4 : off+8])),
			math.Float32frombits(binary.LittleEndian.Uint32(datos[off+8 : off+12])), true
	}
	if off+12 > uint64(memoria.Tamano()) {
		return 0, 0, 0, false
	}
	return math.Float32frombits(memoria.Leer32(uint32(off))),
		math.Float32frombits(memoria.Leer32(uint32(off) + 4)),
		math.Float32frombits(memoria.Leer32(uint32(off) + 8)), true
}

// vptrOffset devuelve el desplazamiento dentro del VBO que la app pasó a
// glVertexPointer (0 si no publicó puntero).
func vptrOffset(dir uint32) uint32 { return dir }

// ProyectarPunto lleva un punto del mundo a coordenadas de recorte con las
// matrices reales de la app (proyección × model-view) y aplica la división de
// perspectiva. Devuelve también 1/w y si el punto está delante de la cámara.
// Lo usan el debugger y la web para situar el marcador de la bola sin inventar
// coordenadas de pantalla.
func (e *EstadoHLE) ProyectarPunto(x, y, z float32) (float32, float32, float32, bool) {
	proy, mv := e.Proyeccion, e.Matriz
	if e.CuadroValido {
		proy, mv = e.ProyeccionCuadro, e.MatrizCuadro
	}
	t := matrizProducto(proy, mv)
	cx := t[0]*x + t[4]*y + t[8]*z + t[12]
	cy := t[1]*x + t[5]*y + t[9]*z + t[13]
	cw := t[3]*x + t[7]*y + t[11]*z + t[15]
	if cw == 0 || math.IsNaN(float64(cx)) || math.IsNaN(float64(cy)) {
		return 0, 0, 0, false
	}
	return cx / cw, cy / cw, cw, true
}
