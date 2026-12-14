package maquina

import (
	"fmt"
	"sort"
)

// Piezas comunes del prototipo C2 (sin syscall/js): escena propia
// reproducible, textura determinista, comparativa software↔GPU y la
// superficie mínima exportada para que el arnés js/wasm (cmd/c2escena)
// seleccione backend sin tocar dyld.go ni EstadoHLE desde fuera. El
// backend software sigue siendo el defecto en las rutas del producto:
// estas funciones solo se usan si el llamador pide otro backend.
//
// Recuerdo del contrato síncrono (C1): el backend WebGL2 recibe
// InstantaneaGL con DatosTextura compartiendo array con EstadoHLE; por
// eso copia/subir la textura en su envío explícito (ver
// gl_backend_webgl.go) en vez de asumir que la instantánea es suya.

// TrianguloC2 es una primitiva de la escena propia de C2: vértices NDC
// (con UV si Texturizado) y color plano para la ruta sin textura.
type TrianguloC2 struct {
	A, B, C     VerticeGL
	Texturizado bool
	Color       [4]uint8
}

var paletaC2 = [][4]uint8{
	{220, 60, 60, 255},
	{60, 200, 120, 255},
	{80, 120, 230, 255},
	{240, 200, 80, 255},
	{200, 120, 230, 255},
	{120, 220, 220, 255},
	{250, 250, 250, 255},
	{90, 90, 90, 255},
}

// EscenaC2 genera una escena determinista de `total` triángulos NDC:
// primero un triángulo plano grande y un cuad texturizado central, y
// el resto triángulos pequeños con posiciones/colores derivados de un
// xorshift fijo (sin aleatoriedad de tiempo ni del proceso). Cada tres
// triángulos del relleno es texturizado con UV (0,0),(1,0),(0.5,1).
// Mismo `total` ⇒ misma escena, byte a byte, en cualquier backend.
func EscenaC2(total int) []TrianguloC2 {
	if total < 3 {
		total = 3
	}
	escena := make([]TrianguloC2, 0, total)
	escena = append(escena, TrianguloC2{
		A:     VerticeGL{X: -1, Y: -1, Z: 0, W: 1},
		B:     VerticeGL{X: 1, Y: -1, Z: 0, W: 1},
		C:     VerticeGL{X: 0, Y: 1, Z: 0, W: 1},
		Color: [4]uint8{32, 96, 160, 255},
	})
	bl := VerticeGL{X: -0.45, Y: -0.45, Z: 0, W: 1, U: 0, V: 0}
	br := VerticeGL{X: 0.45, Y: -0.45, Z: 0, W: 1, U: 1, V: 0}
	tr := VerticeGL{X: 0.45, Y: 0.45, Z: 0, W: 1, U: 1, V: 1}
	tl := VerticeGL{X: -0.45, Y: 0.45, Z: 0, W: 1, U: 0, V: 1}
	escena = append(escena,
		TrianguloC2{A: bl, B: br, C: tr, Texturizado: true},
		TrianguloC2{A: bl, B: tr, C: tl, Texturizado: true})
	semilla := uint32(2166136261)
	siguiente := func() float32 {
		semilla ^= semilla << 13
		semilla ^= semilla >> 17
		semilla ^= semilla << 5
		return float32(semilla%10000) / 10000
	}
	for i := 3; len(escena) < total; i++ {
		cx := -0.95 + 1.9*siguiente()
		cy := -0.95 + 1.9*siguiente()
		s := 0.03 + 0.05*siguiente()
		tri := TrianguloC2{
			A:     VerticeGL{X: cx - s, Y: cy - s, Z: 0, W: 1},
			B:     VerticeGL{X: cx + s, Y: cy - s*0.6, Z: 0, W: 1},
			C:     VerticeGL{X: cx - s*0.3, Y: cy + s, Z: 0, W: 1},
			Color: paletaC2[i%len(paletaC2)],
		}
		if i%3 == 0 {
			tri.Texturizado = true
			tri.A.U, tri.A.V = 0, 0
			tri.B.U, tri.B.V = 1, 0
			tri.C.U, tri.C.V = 0.5, 1
		}
		escena = append(escena, tri)
	}
	return escena
}

// TexturaC2 devuelve la textura determinista 8x8 RGBA de la escena
// (patrón por fórmula, alfa 255). Es la textura que el backend WebGL2
// copia/subirá en su envío y que el software muestrea desde el mapa.
func TexturaC2() (datos []byte, ancho, alto uint32) {
	ancho, alto = 8, 8
	datos = make([]byte, int(ancho*alto*4))
	for y := uint32(0); y < alto; y++ {
		for x := uint32(0); x < ancho; x++ {
			i := int((y*ancho + x) * 4)
			datos[i+0] = uint8((x*32 + y*16) % 256)
			datos[i+1] = uint8((x*16 + y*32 + 80) % 256)
			datos[i+2] = uint8((x*48 + y*48 + 160) % 256)
			datos[i+3] = 255
		}
	}
	return datos, ancho, alto
}

// ComparativaC2 resume el parecido entre dos tramas RGBA del mismo
// tamaño. La tolerancia se aplica a la diferencia máxima por canal de
// cada píxel: justificada porque el raster de GPU (SwiftShader o GPU
// real) y el baricéntrico entero del software pueden discrepar en
// píxeles de borde y en el último bit del filtrado bilineal, mientras
// que el interior debe coincidir dentro de pocos niveles. En C3 la
// tolerancia deja de ser umbral de paso: manda el histograma por
// cubos de la diferencia máxima (0, 1–4, 5–16, 17–32, 33–64,
// 65–128, 129–255) y los percentiles P50/P90/P99 exactos; el cubo
// 5–16 es solo la referencia descriptiva que antes era «±16».
type ComparativaC2 struct {
	Pixeles          int
	Exactos          int // dif. máxima = 0 en los 4 canales
	DentroTolerancia int // dif. máxima <= tolerancia (incluye exactos)
	Discrepantes     int // dif. máxima > tolerancia
	DiferenciaMedia  float64
	DiferenciaMaxima int
	Histograma       [7]int
	P50, P90, P99    int
}

// cuboDiferencia devuelve el cubo del histograma para una diferencia
// máxima por canal.
func cuboDiferencia(d int) int {
	switch {
	case d == 0:
		return 0
	case d <= 4:
		return 1
	case d <= 16:
		return 2
	case d <= 32:
		return 3
	case d <= 64:
		return 4
	case d <= 128:
		return 5
	default:
		return 6
	}
}

// CompararTramasC2 compara `software` y `otra` píxel a píxel (RGBA,
// mismo tamaño esperado; si difieren, se comparan hasta el menor).
func CompararTramasC2(software, otra []byte, tolerancia int) ComparativaC2 {
	n := len(software)
	if len(otra) < n {
		n = len(otra)
	}
	npix := n / 4
	r := ComparativaC2{Pixeles: npix}
	diferencias := make([]int, npix)
	suma := 0
	for p := 0; p < npix; p++ {
		maximo := 0
		for c := 0; c < 4; c++ {
			a := int(software[p*4+c])
			b := int(otra[p*4+c])
			d := a - b
			if d < 0 {
				d = -d
			}
			suma += d
			if d > maximo {
				maximo = d
			}
		}
		if maximo == 0 {
			r.Exactos++
		}
		if maximo <= tolerancia {
			r.DentroTolerancia++
		} else {
			r.Discrepantes++
		}
		if maximo > r.DiferenciaMaxima {
			r.DiferenciaMaxima = maximo
		}
		r.Histograma[cuboDiferencia(maximo)]++
		diferencias[p] = maximo
	}
	if npix > 0 {
		r.DiferenciaMedia = float64(suma) / float64(npix*4)
		sort.Ints(diferencias)
		// Percentiles por rango más cercano (nearest-rank).
		percentil := func(p int) int {
			i := (p*npix+99)/100 - 1
			if i < 0 {
				i = 0
			}
			if i >= npix {
				i = npix - 1
			}
			return diferencias[i]
		}
		r.P50 = percentil(50)
		r.P90 = percentil(90)
		r.P99 = percentil(99)
	}
	return r
}

// zDeOrdenC2 asigna la profundidad de pintor del lote WebGL2 según el
// orden de envío dentro del cuadro: z decreciente desde ~1 (con
// DEPTH_TEST LESS y clear a 1, lo último enviado queda más cerca).
// COTA (C7): saturación en 0. Valores: o=0 → 0,999999; se alcanza 0
// exactamente en o=999999 (la primitiva 1.000.000 del cuadro) y de ahí
// en adelante todas comparten z=0 (profundidad 0,5): nada sale de
// clip ([-1,1] en z) y ninguna primitiva se pierde por recorte, pero
// el orden entre saturadas ya no lo distingue el depth test (LESS con
// profundidades iguales descarta lo posterior en los solapes). El
// número exacto de degeneración es, pues, 1.000.000 primitivas por
// cuadro (con marcador de orden por primitiva: puntos cuentan 1).
// Sin saturar, o≥2.000.000 daría z≤−1 y recorte total de la primitiva.
// La saturación se comprueba ANTES de cualquier aritmética: con
// o=MaxUint32, o+1 envolvería a 0 y z saldría 1,0 rompiendo cota y
// monotonía (defecto reproducido por el crítico C7).
func zDeOrdenC2(o uint32) float32 {
	if o >= 999999 {
		return 0
	}
	return 1 - float32(o+1)*1e-6
}

// --- Z real por segmento (fase 3) ---
//
// La decisión de usar profundidad la toma el FRONTEND, no el backend:
// glDrawArrays calcula conZ = DepthTest && len(Profundidad)==Ancho*Alto
// && len(ws)==len(verts) (gl.go:646) y glDrawElements usa la guarda
// equivalente sobre `usarReal` (gl.go:876); ambas fijan inst.ConZ en la
// instantánea (gl.go:652,886). ConProfundidad se captura aparte en
// instantaneaGL (gl_backend.go:126). Los Z/W declarados por el motor
// salen de wz/ww transformados y divididos en gl.go:588-612 y se entregan
// al backend en VerticeGL.Z/.W (gl.go:654,888; contrato en
// gl_backend.go:51-53). El software los interpola con 1/W y aplica LESS
// (gl.go:360-370 y :1179-1189), con Profundidad inicializada a 1
// (gl.go:163).
//
// trianguloZ desactiva conZ si cualquier W es 0 (gl.go:233): el backend
// WebGL2 reproduce esa misma guarda antes de usar Z/W declarados. Fuera
// de ese caso conserva zDeOrdenC2, porque un software que ignora z no
// debe verse alterado por la bandera.

// profundidadDeclaradaC14 comprueba, para una primitiva, que el motor
// declaró profundidad utilizable. Es la guarda de gl.go:233 trasladada a
// la instantánea: !ConZ o !ConProfundidad (gl_backend.go:80-85) caen al
// orden de pintor, y lo hace también cualquier W==0.
func profundidadDeclaradaC14(inst InstantaneaGL, verts ...VerticeGL) bool {
	if !inst.ConZ || !inst.ConProfundidad {
		return false
	}
	for _, v := range verts {
		if v.W == 0 {
			return false
		}
	}
	return true
}

// verticeClipC14 convierte el vértice que entrega el motor a coordenadas
// de recorte para gl_Position. OJO: X, Y y Z ya son NDC —el frontend
// dividió por ww en gl.go:593-595 (Arrays) y :854-858 (Elements)— y W es
// ese ww sin dividir (gl.go:654,888; contrato en gl_backend.go:44-59).
// Por eso NO se puede meter (X,Y,Z,W) en aPos: GL volvería a dividir por
// W y distorsionaría la geometría.
//
// Convención elegida: (X, Y, z, 1) con w_clip=1. Es la más fiel al
// rasterizador software: mantiene el NDC (X,Y) exacto, interpola la UV
// de forma afín en pantalla como trianguloTexturizadoZ (gl.go:1196-1197)
// y deja z_clip/w_clip = z NDC, que es lo que gl.go:366 compara con
// LESS. La alternativa (X·W, Y·W, Z·W, W) da el mismo NDC y la misma
// profundidad por vértice, pero haría la UV perspectiva-correcta en GL,
// distinta de la interpolación afín del software. W se consume en la
// guarda profundidadDeclaradaC14 (W==0 ⇒ fallback, gl.go:233), no como
// divisor: dividir dos veces sería el defecto corregido aquí.
//
// Con real=false se conserva la profundidad de pintor de la base C12
// (z=zDeOrdenC2(orden), w=1); con real=true se envía la z NDC declarada
// por el motor. En ambos casos w_clip=1.
func verticeClipC14(real bool, v VerticeGL, orden uint32) (x, y, z, w float32) {
	if !real {
		return v.X, v.Y, zDeOrdenC2(orden), 1
	}
	return v.X, v.Y, v.Z, 1
}

// profundidadGLC14 aplica depthRange(0,1) de WebGL2 sobre la z de
// recorte: depth=(z_clip/w_clip+1)/2. Con la convención de
// verticeClipC14, z_clip/w_clip = z/1 = z NDC (NO z/W: ver el
// contraejemplo del crítico, z=0.5,w=4 frente a z=0.3,w=1). Por tanto
// depth es una transformación afín monótona de la misma z NDC que el
// software compara contra Profundidad=1 en gl.go:366, y LESS conserva
// el orden por vértice incluso con W distintos. El clear a 1 es el
// plano lejano en ambos lados (gl.go:163).
//
// Límite documentado (no una ventaja): en el interior del triángulo GL
// interpola depth afín en pantalla mientras el software interpola z con
// pesos 1/W (gl.go:360-364,1179-1183). Con W constante —caso de la
// escena C2 y del pase 2D— coinciden exactamente; con W variable puede
// haber diferencia y la medición del orquestador debe cuantificarla.
func profundidadGLC14(zClip, wClip float32) float32 {
	return 0.5*(zClip/wClip) + 0.5
}

// CacheTexturaC2 es la máquina de caché de subida de textura del
// backend WebGL2 (C3). La clave es la identidad del buffer
// (id, tamaño, puntero al primer byte, longitud): detecta una textura
// nueva o un TexSubImage que publique otro slice, pero NO una mutación
// in-place del mismo array —para eso está Invalidar(), explícito—.
// Hash de contenido por primitiva se descartó: releería la textura
// entera en cada envío (en el producto hay texturas de MB repetidas
// por miles de triángulos); la resubida tras mutar es responsabilidad
// del emisor, que ya conoce cuándo muta (igual que un TexSubImage real
// pasa por el frontend). El arnés js lo demuestra mutando in-place:
// sin invalidar se ve la textura vieja; tras Invalidar(), la nueva.
type CacheTexturaC2 struct {
	clave    string
	invalida bool
}

// ClaveTexturaC2 identifica el buffer de una instantánea; "" si no hay
// datos (nada que subir).
func ClaveTexturaC2(inst InstantaneaGL) string {
	if len(inst.DatosTextura) == 0 {
		return ""
	}
	return fmt.Sprintf("%d:%dx%d:%p:%d", inst.TexturaID, inst.TexturaAncho, inst.TexturaAlto,
		&inst.DatosTextura[0], len(inst.DatosTextura))
}

// DebeSubir indica si hay que (re)subir la textura de inst.
func (c *CacheTexturaC2) DebeSubir(inst InstantaneaGL) bool {
	k := ClaveTexturaC2(inst)
	return k != "" && (c.invalida || k != c.clave)
}

// Registrar marca la textura de inst como ya subida.
func (c *CacheTexturaC2) Registrar(inst InstantaneaGL) {
	c.clave = ClaveTexturaC2(inst)
	c.invalida = false
}

// Invalidar fuerza la resubida en el siguiente envío aunque la
// identidad del buffer no cambie (mutación in-place).
func (c *CacheTexturaC2) Invalidar() { c.invalida = true }

// Porcentaje devuelve n como % de Pixeles (0 si no hay píxeles).
func (r ComparativaC2) Porcentaje(n int) float64 {
	if r.Pixeles == 0 {
		return 0
	}
	return 100 * float64(n) / float64(r.Pixeles)
}

// VoltearVerticalC2 invierte el orden de filas de una trama RGBA. No
// la usa la comparativa C2 (el readback fila 0 = NDC −1 ya coincide con
// el indexado del software, ver LeerPixeles en gl_backend_webgl.go);
// queda como utilidad para presentar una trama en orientación UI
// (fila 0 arriba), como hace Icono con el framebuffer software.
func VoltearVerticalC2(src []byte, ancho, alto int) []byte {
	dst := make([]byte, len(src))
	fila := ancho * 4
	for y := 0; y < alto; y++ {
		copy(dst[y*fila:(y+1)*fila], src[(alto-1-y)*fila:(alto-y)*fila])
	}
	return dst
}

// --- Superficie de selección para el arnés C2 ---
//
// Estas tres funciones son el punto de selección del prototipo: el
// producto sigue usando el backend software por defecto
// (nuevoBackendGL) y dyld.go no cambia. Un backend acelerado se crea
// con NuevoBackendWebGL2 (solo js/wasm) y se le entregan primitivas por
// la interfaz BackendGL, igual que aquí se crea el software.

// NuevoBackendSoftware devuelve el rasterizador software ligado a e.
func NuevoBackendSoftware(e *EstadoHLE) BackendGL {
	return &BackendSoftware{e: e}
}

// NuevoEstadoBackend crea un EstadoHLE para renderizar con un backend
// en un lienzo ancho×alto: perfil de dispositivo a ese tamaño,
// framebuffer recortado a exactamente ancho*alto*4 y color de limpieza
// fijo, ya limpio.
func NuevoEstadoBackend(ancho, alto int) *EstadoHLE {
	e := nuevoEstadoHLE()
	e.ConfigurarPantalla(uint32(ancho), uint32(alto))
	if len(e.Framebuffer) > ancho*alto*4 {
		e.Framebuffer = e.Framebuffer[:ancho*alto*4]
	}
	e.ColorLimpio = [4]uint8{12, 16, 24, 255}
	e.glClear(0x4000)
	return &e
}

// LimpiarBackend limpia el framebuffer del estado con su ColorLimpio
// (equivalente por cuadro a la llamada de limpieza del backend WebGL
// en las mediciones de C2).
func (e *EstadoHLE) LimpiarBackend() {
	e.glClear(0x4000)
}

// InstantaneaBackend captura la instantánea contractual vigente
// (escalares por valor; DatosTextura aliasing —ver InstantaneaGL—).
func (e *EstadoHLE) InstantaneaBackend() InstantaneaGL {
	return e.instantaneaGL()
}

// AblacionC14 etiqueta qué estados del motor se aplican en el prototipo
// WebGL2 (fase 1: blend, fase 2: cull, fase 3: z real). El valor cero —
// todo false— es la base C12: el backend no añade ninguna llamada GL ni
// ningún flush por cambio de estado. Solo el arnés js/wasm (cmd/c2escena)
// fija estos campos; el backend software y la fábrica por defecto siguen
// intactos.
type AblacionC14 struct {
	Blend bool
	Cull  bool
	Z     bool
}

// Factores de glBlendFunc que el motor declara en gl_mezcla.go:13-43.
// Son los GLenum numéricos estándar, así que WebGL2 los acepta
// directamente en blendFunc; se nombran aquí para que el mapeo sea
// explícito y testeable sin syscall/js.
const (
	factorC14Cero                 uint32 = 0x0   // GL_ZERO
	factorC14Uno                  uint32 = 0x1   // GL_ONE
	factorC14ColorFuente          uint32 = 0x300 // GL_SRC_COLOR
	factorC14UnoMenosColorFuente  uint32 = 0x301 // GL_ONE_MINUS_SRC_COLOR
	factorC14AlfaFuente           uint32 = 0x302 // GL_SRC_ALPHA
	factorC14UnoMenosAlfaFuente   uint32 = 0x303 // GL_ONE_MINUS_SRC_ALPHA
	factorC14AlfaDestino          uint32 = 0x304 // GL_DST_ALPHA
	factorC14UnoMenosAlfaDestino  uint32 = 0x305 // GL_ONE_MINUS_DST_ALPHA
	factorC14ColorDestino         uint32 = 0x306 // GL_DST_COLOR
	factorC14UnoMenosColorDestino uint32 = 0x307 // GL_ONE_MINUS_DST_COLOR
	factorC14AlfaFuenteSaturada   uint32 = 0x308 // GL_SRC_ALPHA_SATURATE
)

// factorGLC14 traduce el factor de mezcla del motor (BlendSrc/BlendDst)
// al GLenum que espera WebGL2. Los once factores declarados por el
// motor son ya ese GLenum y pasan intactos; cualquier modo no
// soportado cae a GL_ZERO (0x0), que SÍ está declarado en
// gl_mezcla.go:14-16 — nunca a un cero silencioso sin significado.
func factorGLC14(enum uint32) uint32 {
	switch enum {
	case factorC14Cero, factorC14Uno, factorC14ColorFuente,
		factorC14UnoMenosColorFuente, factorC14AlfaFuente,
		factorC14UnoMenosAlfaFuente, factorC14AlfaDestino,
		factorC14UnoMenosAlfaDestino, factorC14ColorDestino,
		factorC14UnoMenosColorDestino, factorC14AlfaFuenteSaturada:
		return enum
	default:
		return factorC14Cero
	}
}

// --- Cull por segmento (fase 2) ---
//
// Los enum del motor y de WebGL2 coinciden numéricamente para cullFace:
// 0x404=GL_FRONT, 0x405=GL_BACK, 0x408=GL_FRONT_AND_BACK (frameworks.go:31).
// Para frontFace NO coinciden semánticamente: el motor etiqueta 0x900
// como CCW (frameworks.go:30) pero esCaraTrasera declara frontal la
// orientación cross<0 cuando CaraFrontal==0x900 (gl.go:1066-1068), que
// en WebGL es GL_CW (0x0900, y creciente hacia arriba en window coords).
// Por eso el mapa pasa 0x900→GL_CW y 0x901→GL_CCW; el test
// determinista de orientación comprueba esta inversión.
const (
	c14CaraMotorCCW uint32 = 0x900 // etiqueta del motor; equivale a GL_CW
	c14CaraMotorCW  uint32 = 0x901 // etiqueta del motor; equivale a GL_CCW
	c14GLFront      uint32 = 0x404
	c14GLBack       uint32 = 0x405
	c14GLFrontBack  uint32 = 0x408
	c14GLCW         uint32 = 0x900 // GL_CW en WebGL
	c14GLCCW        uint32 = 0x901 // GL_CCW en WebGL
)

// estadoCullC14 es el estado de CULL_FACE vigente para un lote.
// activo=false reproduce la base C12: el backend no llama a enable/
// disable(CULL_FACE), frontFace ni cullFace. front y modo son ya los
// GLenum que acepta WebGL2.
type estadoCullC14 struct {
	activo bool
	front  uint32
	modo   uint32
}

// mapaCullC14 traduce la instantánea del motor a estado GL, con la
// misma guarda que esCaraTrasera: sin CullActivo o con Proyeccion00
// <= 0.05 no se recorta (gl.go:1061; el pase 2D es ortográfico).
//
// filasInvertidas indica que quien entrega los vértices numera la
// fila 0 arriba, invirtiendo el signo del área. pixNDC (gl.go:186-189)
// numera la fila 0 en NDC -1 —igual que readPixels—, así que el
// backend WebGL2 llama siempre con false. El caso true existe para
// probar que el mapeo se ajusta si esa convención cambiara.
func mapaCullC14(inst InstantaneaGL, filasInvertidas bool) estadoCullC14 {
	if !inst.CullActivo || inst.Proyeccion00 <= 0.05 {
		return estadoCullC14{}
	}
	front := uint32(c14GLCCW) // no declarado: esCaraTrasera usa cross>0
	switch inst.CaraFrontal {
	case c14CaraMotorCCW:
		front = c14GLCW
	case c14CaraMotorCW:
		front = c14GLCCW
	}
	if filasInvertidas {
		if front == c14GLCW {
			front = c14GLCCW
		} else {
			front = c14GLCW
		}
	}
	modo := uint32(c14GLBack)
	switch inst.CullModo {
	case 0x404: // GL_FRONT
		modo = c14GLFront
	case 0x408: // GL_FRONT_AND_BACK
		modo = c14GLFrontBack
	}
	return estadoCullC14{activo: true, front: front, modo: modo}
}
