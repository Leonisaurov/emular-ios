//go:build js && wasm

package maquina

import (
	"fmt"
	"syscall/js"
)

// BackendWebGL2 es el prototipo acelerado de C2: implementa BackendGL
// contra un contexto WebGL 2 del navegador, para la escena propia de
// EscenaC2 (plana y texturizada). No sustituye al software en el
// producto: se instancia explícitamente (NuevoBackendWebGL2) y el
// defecto sigue siendo BackendSoftware (ver gl_backend_webgl_comun.go).
//
// Contrato síncrono y aliasing (el punto clave de C1): la llamada llega
// con la InstantaneaGL del momento, cuyo DatosTextura comparte array
// con EstadoHLE. Este backend lo asume y actúa en consecuencia en su
// envío explícito: `subirTextura` copia los bytes a un Uint8Array nuevo
// del lado JS y los sube con texImage2D en ese momento. A partir de la
// subida, mutar el slice Go ya no afecta a lo dibujado (sin aliasing
// accidental). La subida se cachea por (id, tamaño, puntero al primer
// byte, longitud): limitación del prototipo —mutar la textura in-place
// con la misma identidad no la resube—; la escena C2 usa una textura
// inmutable tras crearla. Orientación: sin FLIP_Y la primera fila de
// bytes queda en v≈0, igual que en el muestreo del software
// (ty=v*alto−0,5 sobre el mismo array); con FLIP_Y la comparativa caía
// al 46 % de píxeles discrepantes (textura invertida).
type BackendWebGL2 struct {
	gl     js.Value
	canvas js.Value
	plano  programaGL
	tex    programaGL
	bufPos js.Value
	bufUv  js.Value
	ancho  int
	alto   int

	texturaGL js.Value
	claveTex  string
	renderer  string
}

type programaGL struct {
	prog   js.Value
	aPos   int
	aUv    int
	uColor js.Value
	uTex   js.Value
}

var _ BackendGL = (*BackendWebGL2)(nil)

const vertC2 = `
attribute vec2 aPos;
attribute vec2 aUv;
varying vec2 vUv;
void main() {
	vUv = aUv;
	gl_Position = vec4(aPos, 0.0, 1.0);
	gl_PointSize = 1.0;
}`

const fragPlanoC2 = `
precision mediump float;
uniform vec4 uColor;
void main() { gl_FragColor = uColor; }`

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
	b.bufPos = gl.Call("createBuffer")
	b.bufUv = gl.Call("createBuffer")
	b.renderer = b.informacionRenderizador()
	// Escena 2D por orden de pintor, como la ruta comparada del software
	// (inst.ConZ=false): sin blend ni depthtest entre ambos lados.
	gl.Call("disable", gl.Get("DEPTH_TEST"))
	gl.Call("disable", gl.Get("BLEND"))
	return b, nil
}

func (b *BackendWebGL2) Nombre() string { return "webgl2" }

// InformacionRenderizador describe el renderer WebGL efectivo
// (p. ej. SwiftShader en el Chrome headless de CDP o la GPU real), para
// que la medición no atribuya a «GPU» lo que quizá sea software GL.
func (b *BackendWebGL2) InformacionRenderizador() string { return b.renderer }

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
	p.uColor = b.gl.Call("getUniformLocation", p.prog, "uColor")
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

// prepararViewport fija el viewport si el lienzo lógico cambió.
func (b *BackendWebGL2) prepararViewport(inst InstantaneaGL) {
	if inst.Ancho != b.ancho || inst.Alto != b.alto {
		b.gl.Call("viewport", 0, 0, inst.Ancho, inst.Alto)
		b.ancho, b.alto = inst.Ancho, inst.Alto
	}
}

func (b *BackendWebGL2) enlazarPosiciones(p programaGL, verts []VerticeGL) {
	xyz := make([]float32, 0, len(verts)*2)
	for _, v := range verts {
		xyz = append(xyz, v.X, v.Y)
	}
	b.gl.Call("bindBuffer", b.gl.Get("ARRAY_BUFFER"), b.bufPos)
	b.gl.Call("bufferData", b.gl.Get("ARRAY_BUFFER"), arregloF32(xyz), b.gl.Get("DYNAMIC_DRAW"))
	b.gl.Call("enableVertexAttribArray", p.aPos)
	b.gl.Call("vertexAttribPointer", p.aPos, 2, b.gl.Get("FLOAT"), false, 0, 0)
}

func (b *BackendWebGL2) enlazarUV(p programaGL, verts []VerticeGL) {
	uv := make([]float32, 0, len(verts)*2)
	for _, v := range verts {
		uv = append(uv, v.U, v.V)
	}
	b.gl.Call("bindBuffer", b.gl.Get("ARRAY_BUFFER"), b.bufUv)
	b.gl.Call("bufferData", b.gl.Get("ARRAY_BUFFER"), arregloF32(uv), b.gl.Get("DYNAMIC_DRAW"))
	b.gl.Call("enableVertexAttribArray", p.aUv)
	b.gl.Call("vertexAttribPointer", p.aUv, 2, b.gl.Get("FLOAT"), false, 0, 0)
}

func (b *BackendWebGL2) Punto(inst InstantaneaGL, v VerticeGL) {
	b.prepararViewport(inst)
	b.gl.Call("useProgram", b.plano.prog)
	b.enlazarPosiciones(b.plano, []VerticeGL{v})
	c := inst.ColorActual
	b.gl.Call("uniform4f", b.plano.uColor,
		float64(c[0])/255, float64(c[1])/255, float64(c[2])/255, float64(c[3])/255)
	b.gl.Call("drawArrays", b.gl.Get("POINTS"), 0, 1)
}

func (b *BackendWebGL2) TrianguloPlano(inst InstantaneaGL, a, bb, c VerticeGL) {
	// La profundidad se decide en el frontend (inst.ConZ); la escena C2
	// compara con el software en ConZ=false y aquí el depth test está
	// desactivado desde el constructor: orden de pintor en ambos lados.
	b.prepararViewport(inst)
	b.gl.Call("useProgram", b.plano.prog)
	b.enlazarPosiciones(b.plano, []VerticeGL{a, bb, c})
	col := inst.ColorActual
	b.gl.Call("uniform4f", b.plano.uColor,
		float64(col[0])/255, float64(col[1])/255, float64(col[2])/255, float64(col[3])/255)
	b.gl.Call("drawArrays", b.gl.Get("TRIANGLES"), 0, 3)
}

func (b *BackendWebGL2) TrianguloTexturizado(inst InstantaneaGL, a, bb, c VerticeGL) {
	b.prepararViewport(inst)
	b.subirTextura(inst)
	b.gl.Call("useProgram", b.tex.prog)
	b.enlazarPosiciones(b.tex, []VerticeGL{a, bb, c})
	b.enlazarUV(b.tex, []VerticeGL{a, bb, c})
	b.gl.Call("uniform1i", b.tex.uTex, 0)
	b.gl.Call("drawArrays", b.gl.Get("TRIANGLES"), 0, 3)
}

// subirTextura es el envío explícito del contrato: copia los bytes de
// inst.DatosTextura a un Uint8Array JS nuevo (copia real, sin aliasing
// con el slice Go) y los sube con texImage2D, sin FLIP_Y (la fila 0 de
// los datos va en v≈0 en ambos lados; ver la nota del tipo). El wrap es
// REPEAT y el filtro lineal, los dos del muestreo histórico
// (texturaDe). Cache: si la identidad no cambia, no se resube.
func (b *BackendWebGL2) subirTextura(inst InstantaneaGL) {
	if len(inst.DatosTextura) == 0 || inst.TexturaAncho == 0 || inst.TexturaAlto == 0 {
		return
	}
	clave := fmt.Sprintf("%d:%dx%d:%p:%d", inst.TexturaID, inst.TexturaAncho, inst.TexturaAlto,
		&inst.DatosTextura[0], len(inst.DatosTextura))
	if clave == b.claveTex && b.texturaGL.Truthy() {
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
	b.claveTex = clave
}

// Limpiar rellena el lienzo WebGL con color (equivalente por cuadro al
// glClear del software en las mediciones). No forma parte de BackendGL:
// la limpieza sigue siendo del frontend; aquí es apoyo del arnés.
func (b *BackendWebGL2) Limpiar(color [4]uint8) {
	ancho, alto := b.canvas.Get("width").Int(), b.canvas.Get("height").Int()
	if ancho != b.ancho || alto != b.alto {
		b.gl.Call("viewport", 0, 0, ancho, alto)
		b.ancho, b.alto = ancho, alto
	}
	b.gl.Call("clearColor",
		float64(color[0])/255, float64(color[1])/255, float64(color[2])/255, float64(color[3])/255)
	b.gl.Call("clear", b.gl.Get("COLOR_BUFFER_BIT"))
}

// Sincronizar espera a que la GPU termine el trabajo encolado
// (finish, si el contexto lo expone): sin esto, medir solo el enqueue
// Js compararía mal contra el software síncrono.
func (b *BackendWebGL2) Sincronizar() {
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
	for i := range crudo {
		crudo[i] = byte(arr.Index(i).Int())
	}
	return crudo
}
