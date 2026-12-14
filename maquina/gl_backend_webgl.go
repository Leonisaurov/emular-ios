//go:build js && wasm

package maquina

import (
	"fmt"
	"syscall/js"
)

// BackendWebGL2 es el prototipo acelerado de C2/C3: implementa
// BackendGL contra un contexto WebGL 2 del navegador, para la escena
// propia de EscenaC2 (plana y texturizada). No sustituye al software
// en el producto: se instancia explícitamente (NuevoBackendWebGL2) y
// el defecto sigue siendo BackendSoftware (ver
// gl_backend_webgl_comun.go).
//
// Contrato síncrono y aliasing (el punto clave de C1): la llamada llega
// con la InstantaneaGL del momento, cuyo DatosTextura comparte array
// con EstadoHLE. Este backend lo asume y actúa en consecuencia en su
// envío explícito: `subirTextura` copia los bytes a un Uint8Array nuevo
// del lado JS y los sube con texImage2D en el flush del lote. A partir
// de la subida, mutar el slice Go ya no afecta a lo dibujado (sin
// aliasing accidental). La caché es CacheTexturaC2: detecta identidad
// nueva (otro slice/TexSubImage) y la mutación in-place solo vía
// InvalidarTextura() explícito. Orientación: sin FLIP_Y la primera
// fila de bytes queda en v≈0, igual que en el muestreo del software
// (ty=v*alto−0,5 sobre el mismo array); con FLIP_Y la comparativa caía
// al 46 % de píxeles discrepantes (textura invertida).
//
// LOTE por cuadro (C3): las primitivas no se suben al momento; se
// acumulan en tres segmentos Go (planos, texturizados, puntos) con el
// vértice entrelazado [x,y,z,u,v,r,g,b,a] y se descargan con UNA sola
// bufferData por flush (PresentarLote: al presentarse el cuadro, al
// sincronizar/leer, al cambiar de textura a mitad de lote o al superar
// vertsPorLoteMax). Del buffer único se emiten como máximo tres
// drawArrays (uno por segmento). El orden de pintor entre segmentos
// (el envío entrelaza planos y texturizados) se preserva con
// profundidad: cada primitiva recibe z = 1−(orden+1)·10⁻⁶ decreciente
// en orden de envío y el lote se dibuja plano→textura→puntos con
// DEPTH_TEST LESS; el orden lo resuelve el test, no la secuencia de
// draw. Límite del prototipo: zDeOrdenC2 satura en 0 desde la
// primitiva 1.000.000 del cuadro (sin recorte; el orden entre
// saturadas degenera a profundidades iguales) y una textura por
// flush (cambiar de identidad fuerza flush previo).
type BackendWebGL2 struct {
	gl      js.Value
	canvas  js.Value
	plano   programaGL
	tex     programaGL
	bufLote js.Value
	ancho   int
	alto    int

	planoLote  []float32
	texLote    []float32
	puntosLote []float32
	orden      uint32
	texPend    InstantaneaGL
	texPendOK  bool

	texturaGL js.Value
	cacheTex  CacheTexturaC2
	renderer  string

	// ablacion la fija el arnés (cmd/c2escena) desde ?blend/?cull/?z.
	// Cero = base C12: el backend no introduce ninguna llamada GL nueva.
	ablacion AblacionC14

	// Mezcla del lote pendiente (fase 1). Solo se toca cuando
	// ablacion.Blend está activa; con la bandera apagada todo queda en
	// su valor cero y PresentarLote no añade ninguna llamada GL.
	mezclaPend   estadoMezclaC14
	mezclaPendOK bool
	mezclaGL     estadoMezclaC14 // último estado aplicado al contexto

	// Recorte del lote pendiente (fase 2). Igual que la mezcla: solo
	// se toca con ablacion.Cull activa; con la bandera apagada no se
	// lee la instantánea, no hay flushes nuevos y no se emite ninguna
	// llamada a CULL_FACE/frontFace/cullFace.
	cullPend   estadoCullC14
	cullPendOK bool
	cullGL     estadoCullC14 // último estado aplicado al contexto

	// Contadores separados (crítica C3): subidasLote cuenta SOLO los
	// bufferData del lote; las texImage2D van aparte en
	// subidasTextura y no inflan la métrica de lote por cuadro.
	subidasLote    int
	subidasTextura int
	dibujos        int
}

// vertsPorLoteMax acota el lote en memoria: al alcanzarlo se hace
// flush a mitad de cuadro (el orden por profundidad se conserva:
// `orden` no se reinicia, solo se reinicia en Limpiar).
const vertsPorLoteMax = 65536

type programaGL struct {
	prog   js.Value
	aPos   int
	aUv    int
	aColor int
	uTex   js.Value
}

// estadoMezclaC14 es el estado de glBlendFunc vigente para un lote. Los
// src/dst ya están mapeados a GLenum con factorGLC14.
type estadoMezclaC14 struct {
	activo bool
	src    uint32
	dst    uint32
}

var _ BackendGL = (*BackendWebGL2)(nil)

const vertC2 = `
attribute vec3 aPos;
attribute vec2 aUv;
attribute vec4 aColor;
varying vec2 vUv;
varying vec4 vColor;
void main() {
	vUv = aUv;
	vColor = aColor;
	gl_Position = vec4(aPos, 1.0);
	gl_PointSize = 1.0;
}`

const fragPlanoC2 = `
precision mediump float;
varying vec4 vColor;
void main() { gl_FragColor = vColor; }`

const fragTexC2 = `
precision mediump float;
uniform sampler2D uTex;
varying vec2 vUv;
void main() { gl_FragColor = texture2D(uTex, vUv); }`

// NuevoBackendWebGL2 crea el backend sobre el canvas dado y compila los
// programas. Devuelve error si el navegador no ofrece WebGL 2: el
// llamador debe mantener el software como fallback (eso hace el arnés).
func NuevoBackendWebGL2(canvas js.Value) (*BackendWebGL2, error) {
	gl := canvas.Call("getContext", "webgl2")
	if !gl.Truthy() {
		return nil, fmt.Errorf("sin contexto WebGL2 en el canvas")
	}
	b := &BackendWebGL2{gl: gl, canvas: canvas}
	var err error
	if b.plano, err = b.compilarPrograma(fragPlanoC2); err != nil {
		return nil, fmt.Errorf("programa plano: %w", err)
	}
	if b.tex, err = b.compilarPrograma(fragTexC2); err != nil {
		return nil, fmt.Errorf("programa texturizado: %w", err)
	}
	b.bufLote = gl.Call("createBuffer")
	b.renderer = b.informacionRenderizador()
	// Sin blend; profundidad activa solo para preservar el orden de
	// pintor entre segmentos del lote (z decreciente por envío).
	gl.Call("enable", gl.Get("DEPTH_TEST"))
	gl.Call("depthFunc", gl.Get("LESS"))
	gl.Call("disable", gl.Get("BLEND"))
	return b, nil
}

func (b *BackendWebGL2) Nombre() string { return "webgl2" }

// SetAblacionC14 fija qué estados del motor aplica este backend. No
// llamarla, o llamarla con AblacionC14{} (todo false), reproduce la base
// C12 sin cambiar ni una llamada GL: ni enable/disable de BLEND ni de
// CULL_FACE, ni blendFunc/frontFace/cullFace, ni flushes por cambio de
// estado. Cull se decide por lote con la misma guarda que el motor
// (InstantaneaGL.CullActivo y Proyeccion00, gl.go:1060-1076).
func (b *BackendWebGL2) SetAblacionC14(a AblacionC14) { b.ablacion = a }

// registrarMezclaC14 detecta cambios del estado de mezcla entre
// primitivas. Si el estado cambia a mitad de lote, descarga lo acumulado
// con el estado anterior —la misma ventana que el cambio de identidad de
// textura en :274-276— y abre un lote nuevo. Con la bandera apagada es
// un no-op: no lee la instantánea, no cambia contadores y no añade ni un
// flush, de modo que la secuencia de llamadas GL es la de la base C12.
func (b *BackendWebGL2) registrarMezclaC14(inst InstantaneaGL) {
	if !b.ablacion.Blend {
		return
	}
	estado := estadoMezclaC14{activo: inst.BlendActivo,
		src: factorGLC14(inst.BlendSrc), dst: factorGLC14(inst.BlendDst)}
	if !estado.activo {
		// Con BLEND desactivado src/dst no afectan al resultado: los
		// normaliza para no provocar flushes por cambios irrelevantes.
		estado.src, estado.dst = 0, 0
	}
	if b.mezclaPendOK && estado != b.mezclaPend {
		b.PresentarLote()
	}
	b.mezclaPend, b.mezclaPendOK = estado, true
}

// aplicarMezclaC14 fija en GL el estado del lote que se va a dibujar.
// Solo se llama con la bandera activa. Compara contra mezclaGL (estado
// real del contexto, empezando por el disable(BLEND) del constructor)
// para no emitir llamadas redundantes; blendFunc persiste entre
// enable/disable, así que solo se reenvía si el factor cambió.
func (b *BackendWebGL2) aplicarMezclaC14(m estadoMezclaC14) {
	if m.activo != b.mezclaGL.activo {
		if m.activo {
			b.gl.Call("enable", b.gl.Get("BLEND"))
		} else {
			b.gl.Call("disable", b.gl.Get("BLEND"))
		}
		b.mezclaGL.activo = m.activo
	}
	if m.activo && (m.src != b.mezclaGL.src || m.dst != b.mezclaGL.dst) {
		b.gl.Call("blendFunc", m.src, m.dst)
		b.mezclaGL.src, b.mezclaGL.dst = m.src, m.dst
	}
}

// registrarCullC14 detecta cambios del estado de recorte entre
// primitivas. Como en registrarMezclaC14, un cambio a mitad de lote
// descarga lo acumulado con el estado anterior y abre un lote nuevo.
// filasInvertidas=false: el backend dibuja NDC con la fila 0 abajo,
// igual que pixNDC y readPixels (gl.go:186-189, gl_backend_webgl.go
// LeerPixeles). Con la bandera apagada es un no-op estricto.
func (b *BackendWebGL2) registrarCullC14(inst InstantaneaGL) {
	if !b.ablacion.Cull {
		return
	}
	estado := mapaCullC14(inst, false)
	if b.cullPendOK && estado != b.cullPend {
		b.PresentarLote()
	}
	b.cullPend, b.cullPendOK = estado, true
}

// aplicarCullC14 fija en GL el estado del lote que se va a dibujar.
// Solo se llama con la bandera activa. Compara contra cullGL (estado
// real del contexto: CULL_FACE arranca desactivado en el constructor)
// para no repetir llamadas; frontFace y cullFace persisten entre
// enable/disable, así que solo se reenvían si cambiaron. Con
// CULL_FACE desactivado no se tocan esos dos estados, como en la base.
func (b *BackendWebGL2) aplicarCullC14(c estadoCullC14) {
	if c.activo != b.cullGL.activo {
		if c.activo {
			b.gl.Call("enable", b.gl.Get("CULL_FACE"))
		} else {
			b.gl.Call("disable", b.gl.Get("CULL_FACE"))
		}
		b.cullGL.activo = c.activo
	}
	if !c.activo {
		return
	}
	if c.front != b.cullGL.front {
		b.gl.Call("frontFace", c.front)
		b.cullGL.front = c.front
	}
	if c.modo != b.cullGL.modo {
		b.gl.Call("cullFace", c.modo)
		b.cullGL.modo = c.modo
	}
}

// InformacionRenderizador describe el renderer WebGL efectivo
// (p. ej. SwiftShader en el Chrome headless de CDP o la GPU real), para
// que la medición no atribuya a «GPU» lo que quizá sea software GL.
func (b *BackendWebGL2) InformacionRenderizador() string { return b.renderer }

// InvalidarTextura fuerza la resubida de la textura en el siguiente
// envío aunque su identidad (puntero/longitud) no cambie: es la vía
// para mutaciones in-place del slice (ver CacheTexturaC2).
func (b *BackendWebGL2) InvalidarTextura() { b.cacheTex.Invalidar() }

// EstadisticasLote devuelve, desde la última
// ReiniciarEstadisticasLote: subidas de lote (bufferData, la métrica
// de lote por cuadro), subidas de textura (texImage2D, separadas a
// propósito: no son subidas de lote) y dibujos (drawArrays).
// Renombre C3: antes un solo contador `subidas` sumaba ambas cosas
// pese a documentarse como bufferData; la comparativa histórica
// (subidas=30 en 30 cuadros, con la textura ya cacheada) sigue siendo
// reproducible como subidasLote=30 porque en la ventana medida no hay
// texImage2D (subidasTextura=0).
func (b *BackendWebGL2) EstadisticasLote() (subidasLote, subidasTextura, dibujos int) {
	return b.subidasLote, b.subidasTextura, b.dibujos
}

// ReiniciarEstadisticasLote pone a cero los contadores del lote.
func (b *BackendWebGL2) ReiniciarEstadisticasLote() {
	b.subidasLote, b.subidasTextura, b.dibujos = 0, 0, 0
}

func (b *BackendWebGL2) informacionRenderizador() string {
	ext := b.gl.Call("getExtension", "WEBGL_debug_renderer_info")
	if !ext.Truthy() {
		return "desconocido (sin WEBGL_debug_renderer_info)"
	}
	v := b.gl.Call("getParameter", ext.Get("UNMASKED_RENDERER_WEBGL"))
	if v.Type() == js.TypeString {
		return v.String()
	}
	return "desconocido"
}

func (b *BackendWebGL2) compilar(tipo js.Value, fuente string) (js.Value, error) {
	sh := b.gl.Call("createShader", tipo)
	b.gl.Call("shaderSource", sh, fuente)
	b.gl.Call("compileShader", sh)
	if !b.gl.Call("getShaderParameter", sh, b.gl.Get("COMPILE_STATUS")).Bool() {
		log := b.gl.Call("getShaderInfoLog", sh).String()
		return js.Undefined(), fmt.Errorf("shader: %s", log)
	}
	return sh, nil
}

func (b *BackendWebGL2) compilarPrograma(frag string) (programaGL, error) {
	var p programaGL
	vs, err := b.compilar(b.gl.Get("VERTEX_SHADER"), vertC2)
	if err != nil {
		return p, err
	}
	fs, err := b.compilar(b.gl.Get("FRAGMENT_SHADER"), frag)
	if err != nil {
		return p, err
	}
	p.prog = b.gl.Call("createProgram")
	b.gl.Call("attachShader", p.prog, vs)
	b.gl.Call("attachShader", p.prog, fs)
	b.gl.Call("linkProgram", p.prog)
	if !b.gl.Call("getProgramParameter", p.prog, b.gl.Get("LINK_STATUS")).Bool() {
		return p, fmt.Errorf("enlace: %s", b.gl.Call("getProgramInfoLog", p.prog).String())
	}
	p.aPos = b.gl.Call("getAttribLocation", p.prog, "aPos").Int()
	p.aUv = b.gl.Call("getAttribLocation", p.prog, "aUv").Int()
	p.aColor = b.gl.Call("getAttribLocation", p.prog, "aColor").Int()
	p.uTex = b.gl.Call("getUniformLocation", p.prog, "uTex")
	return p, nil
}

// arregloF32 materializa un Float32Array JS nuevo con los valores.
func arregloF32(valores []float32) js.Value {
	arr := js.Global().Get("Float32Array").New(len(valores))
	for i, v := range valores {
		arr.SetIndex(i, float64(v))
	}
	return arr
}

// zDeOrden vive en el núcleo común (zDeOrdenC2, con saturación en 0
// documentada y test nativo); aquí solo se consume.

const floatsPorVertice = 9

func agregarVertice(dst []float32, v VerticeGL, z float32, c [4]uint8) []float32 {
	return append(dst, v.X, v.Y, z, v.U, v.V,
		float32(c[0])/255, float32(c[1])/255, float32(c[2])/255, float32(c[3])/255)
}

func (b *BackendWebGL2) totalLote() int {
	return (len(b.planoLote) + len(b.texLote) + len(b.puntosLote)) / floatsPorVertice
}

func (b *BackendWebGL2) trasAgregar() {
	if b.totalLote() >= vertsPorLoteMax {
		b.PresentarLote()
	}
}

// prepararViewport fija el viewport si el lienzo lógico cambió.
func (b *BackendWebGL2) prepararViewport(inst InstantaneaGL) {
	if inst.Ancho != b.ancho || inst.Alto != b.alto {
		b.gl.Call("viewport", 0, 0, inst.Ancho, inst.Alto)
		b.ancho, b.alto = inst.Ancho, inst.Alto
	}
}

func (b *BackendWebGL2) Punto(inst InstantaneaGL, v VerticeGL) {
	b.prepararViewport(inst)
	b.registrarMezclaC14(inst)
	b.registrarCullC14(inst)
	z := zDeOrdenC2(b.orden)
	b.orden++
	b.puntosLote = agregarVertice(b.puntosLote, v, z, inst.ColorActual)
	b.trasAgregar()
}

func (b *BackendWebGL2) TrianguloPlano(inst InstantaneaGL, a, bb, c VerticeGL) {
	b.prepararViewport(inst)
	b.registrarMezclaC14(inst)
	b.registrarCullC14(inst)
	z := zDeOrdenC2(b.orden)
	b.orden++
	for _, v := range []VerticeGL{a, bb, c} {
		b.planoLote = agregarVertice(b.planoLote, v, z, inst.ColorActual)
	}
	b.trasAgregar()
}

func (b *BackendWebGL2) TrianguloTexturizado(inst InstantaneaGL, a, bb, c VerticeGL) {
	b.prepararViewport(inst)
	b.registrarMezclaC14(inst)
	b.registrarCullC14(inst)
	// Una textura por flush: cambiar de identidad descarga el lote
	// pendiente (con la instantánea anterior) antes de acumular.
	if b.texPendOK && len(b.texLote) > 0 && ClaveTexturaC2(inst) != ClaveTexturaC2(b.texPend) {
		b.PresentarLote()
	}
	b.texPend, b.texPendOK = inst, true
	z := zDeOrdenC2(b.orden)
	b.orden++
	blanco := [4]uint8{255, 255, 255, 255}
	for _, v := range []VerticeGL{a, bb, c} {
		b.texLote = agregarVertice(b.texLote, v, z, blanco)
	}
	b.trasAgregar()
}

// PresentarLote descarga el lote acumulado con UNA bufferData y como
// máximo tres drawArrays (planos, texturizados, puntos), en ese orden
// de programa pero con el orden de pintor resuelto por profundidad.
// Sin lote pendiente es un no-op (y no cuenta subida).
func (b *BackendWebGL2) PresentarLote() {
	nPlano := len(b.planoLote) / floatsPorVertice
	nTex := len(b.texLote) / floatsPorVertice
	nPuntos := len(b.puntosLote) / floatsPorVertice
	if nPlano+nTex+nPuntos == 0 {
		return
	}
	// Estados del lote antes de cualquier draw. Con las banderas
	// apagadas estos bloques no existen en la secuencia de llamadas GL.
	if b.ablacion.Blend {
		b.aplicarMezclaC14(b.mezclaPend)
	}
	if b.ablacion.Cull {
		b.aplicarCullC14(b.cullPend)
	}
	if nTex > 0 {
		b.subirTextura(b.texPend)
	}
	combined := make([]float32, 0, len(b.planoLote)+len(b.texLote)+len(b.puntosLote))
	combined = append(combined, b.planoLote...)
	combined = append(combined, b.texLote...)
	combined = append(combined, b.puntosLote...)
	b.gl.Call("bindBuffer", b.gl.Get("ARRAY_BUFFER"), b.bufLote)
	b.gl.Call("bufferData", b.gl.Get("ARRAY_BUFFER"), arregloF32(combined), b.gl.Get("DYNAMIC_DRAW"))
	b.subidasLote++
	stride := floatsPorVertice * 4
	// Plano (y puntos, mismo programa): aPos@0 (3), aColor@20 (4).
	if nPlano > 0 || nPuntos > 0 {
		b.gl.Call("useProgram", b.plano.prog)
		b.ponerAtributo(b.plano.aPos, 3, 0, stride)
		b.ponerAtributo(b.plano.aColor, 4, 5*4, stride)
	}
	if nPlano > 0 {
		b.gl.Call("drawArrays", b.gl.Get("TRIANGLES"), 0, nPlano)
		b.dibujos++
	}
	if nTex > 0 {
		b.gl.Call("useProgram", b.tex.prog)
		b.ponerAtributo(b.tex.aPos, 3, 0, stride)
		b.ponerAtributo(b.tex.aUv, 2, 3*4, stride)
		b.gl.Call("activeTexture", b.gl.Get("TEXTURE0"))
		b.gl.Call("bindTexture", b.gl.Get("TEXTURE_2D"), b.texturaGL)
		b.gl.Call("uniform1i", b.tex.uTex, 0)
		b.gl.Call("drawArrays", b.gl.Get("TRIANGLES"), nPlano, nTex)
		b.dibujos++
	}
	if nPuntos > 0 {
		b.gl.Call("useProgram", b.plano.prog)
		b.ponerAtributo(b.plano.aPos, 3, 0, stride)
		b.ponerAtributo(b.plano.aColor, 4, 5*4, stride)
		b.gl.Call("drawArrays", b.gl.Get("POINTS"), nPlano+nTex, nPuntos)
		b.dibujos++
	}
	b.planoLote, b.texLote, b.puntosLote = b.planoLote[:0], b.texLote[:0], b.puntosLote[:0]
	b.texPendOK = false
	b.mezclaPendOK = false
	b.cullPendOK = false
}

// ponerAtributo enlaza un atributo al buffer del lote ya enlazado.
func (b *BackendWebGL2) ponerAtributo(loc, tamanho, desplazamiento, stride int) {
	if loc < 0 {
		return
	}
	b.gl.Call("enableVertexAttribArray", loc)
	b.gl.Call("vertexAttribPointer", loc, tamanho, b.gl.Get("FLOAT"), false, stride, desplazamiento)
}

// subirTextura es el envío explícito del contrato: copia los bytes de
// inst.DatosTextura a un Uint8Array JS nuevo (copia real, sin aliasing
// con el slice Go) y los sube con texImage2D, sin FLIP_Y (la fila 0 de
// los datos va en v≈0 en ambos lados; ver la nota del tipo). El wrap es
// REPEAT y el filtro lineal, los dos del muestreo histórico
// (texturaDe). CacheTexturaC2 decide si toca resubir.
func (b *BackendWebGL2) subirTextura(inst InstantaneaGL) {
	if !b.cacheTex.DebeSubir(inst) {
		return
	}
	copia := append([]byte(nil), inst.DatosTextura...)
	arr := js.Global().Get("Uint8Array").New(len(copia))
	for i, v := range copia {
		arr.SetIndex(i, float64(v))
	}
	if !b.texturaGL.Truthy() {
		b.texturaGL = b.gl.Call("createTexture")
	}
	b.gl.Call("activeTexture", b.gl.Get("TEXTURE0"))
	b.gl.Call("bindTexture", b.gl.Get("TEXTURE_2D"), b.texturaGL)
	b.gl.Call("pixelStorei", b.gl.Get("UNPACK_FLIP_Y_WEBGL"), false)
	b.gl.Call("texParameteri", b.gl.Get("TEXTURE_2D"), b.gl.Get("TEXTURE_WRAP_S"), b.gl.Get("REPEAT"))
	b.gl.Call("texParameteri", b.gl.Get("TEXTURE_2D"), b.gl.Get("TEXTURE_WRAP_T"), b.gl.Get("REPEAT"))
	b.gl.Call("texParameteri", b.gl.Get("TEXTURE_2D"), b.gl.Get("TEXTURE_MIN_FILTER"), b.gl.Get("LINEAR"))
	b.gl.Call("texParameteri", b.gl.Get("TEXTURE_2D"), b.gl.Get("TEXTURE_MAG_FILTER"), b.gl.Get("LINEAR"))
	b.gl.Call("texImage2D", b.gl.Get("TEXTURE_2D"), 0, b.gl.Get("RGBA"),
		int(inst.TexturaAncho), int(inst.TexturaAlto), 0,
		b.gl.Get("RGBA"), b.gl.Get("UNSIGNED_BYTE"), arr)
	b.cacheTex.Registrar(inst)
	b.subidasTextura++
}

// Limpiar descarga lo pendiente, limpia color+profundidad y reinicia
// el orden de pintor del cuadro. No forma parte de BackendGL: la
// limpieza sigue siendo del frontend; aquí es apoyo del arnés.
func (b *BackendWebGL2) Limpiar(color [4]uint8) {
	b.PresentarLote()
	ancho, alto := b.canvas.Get("width").Int(), b.canvas.Get("height").Int()
	if ancho != b.ancho || alto != b.alto {
		b.gl.Call("viewport", 0, 0, ancho, alto)
		b.ancho, b.alto = ancho, alto
	}
	b.gl.Call("clearColor",
		float64(color[0])/255, float64(color[1])/255, float64(color[2])/255, float64(color[3])/255)
	b.gl.Call("clear", b.gl.Get("COLOR_BUFFER_BIT").Int()|b.gl.Get("DEPTH_BUFFER_BIT").Int())
	b.orden = 0
}

// Sincronizar descarga el lote y espera a que la GPU termine el
// trabajo encolado (finish, si el contexto lo expone): sin esto,
// medir solo el enqueue compararía mal contra el software síncrono.
func (b *BackendWebGL2) Sincronizar() {
	b.PresentarLote()
	if b.gl.Get("finish").Type() == js.TypeFunction {
		b.gl.Call("finish")
	} else {
		b.gl.Call("flush")
	}
}

// LeerPixeles lee el lienzo completo tal cual lo devuelve readPixels
// (fila 0 = abajo). Esa es exactamente la orientación del framebuffer
// software: pixNDC escribe la fila 0 en NDC y=-1 y la última en y=+1, y
// el readback WebGL hace lo mismo (fila 0 = borde inferior del clip).
// Por tanto ambas tramas se comparan byte a byte sin voltear; la
// primera medición de C2 volteaba y discrepaba en el 92,9 % de píxeles
// (escena invertida), y al retirar el volteo la comparativa pasó a la
// salida literal del handoff. (La presentación en UI sí voltea —fila 0
// arriba— pero eso es cosa del frontend, como en Icono; para eso queda
// VoltearVerticalC2.)
func (b *BackendWebGL2) LeerPixeles(ancho, alto int) []byte {
	b.Sincronizar()
	arr := js.Global().Get("Uint8Array").New(ancho * alto * 4)
	b.gl.Call("readPixels", 0, 0, ancho, alto, b.gl.Get("RGBA"), b.gl.Get("UNSIGNED_BYTE"), arr)
	crudo := make([]byte, ancho*alto*4)
	// C10: copia en bloque (CopyBytesToGo) en vez de un Index por byte.
	// Las magnitudes medidas en el arnés (564→133 ms/frame) proceden de
	// corridas interferidas y NO son un A/B causal a favor de CopyBytesToGo
	// (referencia limpia del crítico C10: 104,05 ms/frame con la copia en
	// bloque); la dirección bloque>byte es verificable por código.
	if n := js.CopyBytesToGo(crudo, arr); n != len(crudo) {
		for i := range crudo {
			crudo[i] = byte(arr.Index(i).Int())
		}
	}
	return crudo
}
