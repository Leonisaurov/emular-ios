package maquina

// Contrato de backend gráfico (C1). Este archivo separa el *frontend*
// invitado de la ejecución/rasterizado:
//
//   - Frontend (sigue en dyld.go + EstadoHLE + los métodos gl* de gl.go):
//     despacho de símbolos GL, estado del invitado (matrices, viewport,
//     blend, cull, textura activa), validación de punteros/buffers/VBOs,
//     lectura de vértices y UV desde la memoria de la app o los VBOs,
//     transformaciones a NDC y decisiones por llamada (¿texturizado?,
//     ¿con profundidad?) más la contabilidad observable del cuadro.
//   - Backend (esta interfaz): recibe primitivas ya transformadas a NDC
//     junto con una instantánea del estado rasterizable y las convierte
//     en píxeles. El primer backend es el rasterizador software histórico
//     (BackendSoftware), que sigue siendo la referencia y el fallback:
//     su salida debe conservarse exacta (hash canónico de la línea base).
//     El contrato es SÍNCRONO en esta etapa: la llamada al backend ocurre
//     en el mismo stack que capturó la instantánea, y el backend software
//     lee EstadoHLE vivo durante la llamada (ver BackendSoftware). No hay
//     entrega diferida ni copia de recursos entre captura y dibujo.
//
// Un backend acelerado (C2, prototipo WebGL 2) debe implementar esta misma
// interfaz sin cambiar la semántica que el invitado observa: el frontend
// le entrega los mismos vértices NDC, la misma instantánea y los mismos
// recursos ya subidos por el invitado. Si C2 difiere el trabajo, deberá
// copiar/subir los recursos en su punto de envío explícito: la
// instantánea por sí sola no garantiza independencia (ver InstantaneaGL).
//
// Acoplamiento que queda fuera de este contrato (ver docs/agents/C.md):
// dyld.go despacha los símbolos GL escribiendo directamente campos de
// EstadoHLE (glGenBuffers/glBindBuffer/glBufferData, glVertexPointer,
// glTexCoordPointer, glTexImage2D/glTexSubImage2D, glEnable/glDisable,
// glBlendFunc, glCullFace/glFrontFace, pilas de matrices vía
// glMatrixMode/glLoadIdentity/glPushMatrix/glPopMatrix/glTranslatef/
// glRotatef/glScalef/glMultMatrixf/glOrthof, glGetIntegerv/glGetFloatv y
// el retorno fijo de glCheckFramebufferStatusOES). EstadoHLE vive en
// frameworks.go y el rasterizador software lee de él el framebuffer, la
// profundidad y los mapas de texturas/VBOs. Mover esa propiedad al backend
// exige tocar frameworks.go/dyld.go, reservados a otro frente: es el paso
// de coordinación con D, no parte de C1. La costura temporal es
// nuevoBackendGL (una variable de paquete), sustituible por un campo
// del estado cuando se coordine.

// VerticeGL es un vértice ya transformado por el frontend a coordenadas
// de recorte. Los campos reproducen exactamente las magnitudes que el
// rasterizador software consume hoy desde los arrays zsCuadro/wsCuadro/
// vertsCuadro/uvsCuadro:
//
//   - X, Y: NDC tras la división de perspectiva (se dividen por W antes
//     de construir el VerticeGL, igual que hace glDrawArrays hoy).
//   - Z: z de recorte ya dividida por W (el `wz` de glDrawArrays).
//   - W: w de recorte sin dividir (el `ww`); el rasterizador interpola
//     1/W y reconstruye la z en perspectiva a partir de Z y W.
//   - U, V: coordenadas de textura del vértice (0 si no hay textura).
type VerticeGL struct {
	X, Y float32
	Z, W float32
	U, V float32
}

// InstantaneaGL captura los escalares del estado rasterizable por valor
// en el instante de emitir una primitiva. OJO — aliasing: DatosTextura
// NO es una copia; comparte el array subyacente con
// EstadoHLE.Texturas[TexturaID] (la captura asigna la cabecera del slice
// en instantaneaGL). Mutar la textura tras capturar cambia
// inst.DatosTextura: la instantánea NO es independiente en texturas (lo
// documenta TestInstantaneaGLDatosTexturaCompartidos). Por eso el
// contrato es síncrono: el backend debe consumir la instantánea durante
// la llamada, antes de que el frontend mute estado o texturas; diferir
// el trabajo sin copiar sería un bug. Copiar los bytes en cada captura
// costaría O(tamaño de textura) por primitiva en la ruta caliente, así
// que no se copia aquí: un backend diferido copiará en su envío.
//
// Además, que los escalares viajen en la instantánea no significa que el
// backend software los use: BackendSoftware ignora casi toda la
// instantánea salvo ConZ y lee EstadoHLE vivo (ver su doc). La
// instantánea es el contrato que C2 consumirá; no una independencia ya
// ejercida por el software.
//
// ConZ es la decisión del frontend para esta llamada de dibujo, no el
// estado crudo: glDrawArrays exige además GL_DEPTH_TEST y que cada
// vértice tenga W, mientras que glDrawElements históricamente no consulta
// DepthTest. Esa diferencia se conserva tal cual (el frontend la decide,
// el backend la obedece). ConProfundidad es len(Profundidad)==Ancho*Alto
// en el momento de la captura, el otro requisito que el software comprueba.
type InstantaneaGL struct {
	Ancho, Alto    int
	ViewportX      int
	ViewportY      int
	ColorActual    [4]uint8
	BlendActivo    bool
	BlendSrc       uint32
	BlendDst       uint32
	DepthTest      bool
	ConZ           bool
	ConProfundidad bool
	CullActivo     bool
	CaraFrontal    uint32
	CullModo       uint32
	// Proyeccion00 es Proyeccion[0]: esCaraTrasera no recorta el pase 2D
	// (proyección ortográfica, |Proyeccion[0]| pequeño) observando ese
	// elemento.
	Proyeccion00 float32
	TexturaID    uint32
	TexturaAncho uint32
	TexturaAlto  uint32
	DatosTextura []byte
	UsaTextura   bool
}

// instantaneaGL captura el estado rasterizable vigente. No muta nada:
// el color de limpieza, el framebuffer y las métricas siguen siendo
// responsabilidad del frontend (presentación), como hasta C1.
func (e *EstadoHLE) instantaneaGL() InstantaneaGL {
	id := e.TexturaActiva
	return InstantaneaGL{
		Ancho:          e.Ancho,
		Alto:           e.Alto,
		ViewportX:      e.ViewportX,
		ViewportY:      e.ViewportY,
		ColorActual:    e.ColorActual,
		BlendActivo:    e.BlendActivo,
		BlendSrc:       e.BlendSrc,
		BlendDst:       e.BlendDst,
		DepthTest:      e.DepthTest,
		ConProfundidad: len(e.Profundidad) == e.Ancho*e.Alto && e.Ancho > 0 && e.Alto > 0,
		CullActivo:     e.CullActivo,
		CaraFrontal:    e.CaraFrontal,
		CullModo:       e.CullModo,
		Proyeccion00:   e.Proyeccion[0],
		TexturaID:      id,
		TexturaAncho:   e.TexturaAncho[id],
		TexturaAlto:    e.TexturaAlto[id],
		DatosTextura:   e.Texturas[id],
		UsaTextura:     e.UsaTextura,
	}
}

// BackendGL es el contrato síncrono entre el frontend invitado y el
// ejecutor de primitivas. Los métodos reciben vértices NDC ya
// transformados y la instantánea del estado; no leen registros, memoria
// del invitado ni punteros GL. La presentación al anfitrión (framebuffer observable,
// hash, icono) queda, en C1, en el frontend para el backend software;
// un backend acelerado deberá entregar sus píxeles a esa misma
// presentación o sustituirla conservando el hash canónico donde la
// salida deba ser exacta.
type BackendGL interface {
	Nombre() string
	// Punto rasteriza un GL_POINTS ya transformado.
	Punto(inst InstantaneaGL, v VerticeGL)
	// TrianguloPlano rasteriza un triángulo plano ya transformado.
	TrianguloPlano(inst InstantaneaGL, a, b, c VerticeGL)
	// TrianguloTexturizado rasteriza un triángulo texturizado.
	TrianguloTexturizado(inst InstantaneaGL, a, b, c VerticeGL)
}

// BackendSoftware es el rasterizador software histórico adaptado al
// contrato. Delega en trianguloZ/trianguloTexturizadoZ/punto sin cambiar
// ni una operación: es la referencia de fidelidad y el fallback de C2.
// No consume la instantánea: la ignora salvo ConZ (la decisión de
// profundidad ya tomada por el frontend, que el software aplicaba como
// parámetro conZ) y lee EstadoHLE vivo —color actual, blend, cull,
// textura activa y sus datos, framebuffer, profundidad, cachés de spans
// y contadores— porque esas estructuras aún viven ahí (ver el
// acoplamiento descrito arriba). Por eso el contrato es síncrono: entre
// la captura de la instantánea y el dibujo no debe mutar nada de lo que
// el software lee, y el frontend actual cumple eso llamando al backend
// dentro de la misma emisión de la primitiva.
type BackendSoftware struct {
	e *EstadoHLE
}

var _ BackendGL = (*BackendSoftware)(nil)

func (b *BackendSoftware) Nombre() string { return "software" }

func (b *BackendSoftware) Punto(inst InstantaneaGL, v VerticeGL) {
	b.e.punto(v.X, v.Y)
}

func (b *BackendSoftware) TrianguloPlano(inst InstantaneaGL, a, bb, c VerticeGL) {
	b.e.trianguloZ(a.X, a.Y, a.Z, a.W, bb.X, bb.Y, bb.Z, bb.W, c.X, c.Y, c.Z, c.W, inst.ConZ)
}

func (b *BackendSoftware) TrianguloTexturizado(inst InstantaneaGL, a, bb, c VerticeGL) {
	b.e.trianguloTexturizadoZ(a.X, a.Y, a.Z, a.W, bb.X, bb.Y, bb.Z, bb.W,
		c.X, c.Y, c.Z, c.W, a.U, a.V, bb.U, bb.V, c.U, c.V, inst.ConZ)
}

// nuevoBackendGL construye el backend por defecto. Es una variable para
// permitir backends alternativos en pruebas y en C2 sin añadir un campo a
// EstadoHLE (frameworks.go, fuera de la reserva de C); cuando C2 fije la
// selección, pasará a un campo coordinado con D. El software es el
// defecto y el fallback.
var nuevoBackendGL = func(e *EstadoHLE) BackendGL {
	return &BackendSoftware{e: e}
}

// backendGL devuelve el backend vigente para este estado. Se obtiene una
// vez por llamada de dibujo (glDrawArrays/glDrawElements), nunca por
// píxel ni por triángulo. Es el único choke point de selección:
// precedencia sesión (UsarBackendEnSesion) > fábrica global
// (nuevoBackendGL) > software por defecto.
func (e *EstadoHLE) backendGL() BackendGL {
	if e.backendSesion != nil {
		return e.backendSesion
	}
	return nuevoBackendGL(e)
}

// UsarBackendEnSesion fija (o con nil quita) el backend de esta sesión
// de estado: solo afecta a este EstadoHLE, no a otros ni al defecto.
// Sin selección ni fábrica puesta, backendGL() sigue devolviendo el
// software. La selección de producto por sesión llega con este método
// (diseño C7); la fábrica global queda para el arnés/tests.
func (e *EstadoHLE) UsarBackendEnSesion(b BackendGL) {
	e.backendSesion = b
}

// BackendConLimpieza es el gancho opcional de borde de cuadro: quien lo
// implementa (BackendWebGL2) limpia su propio lienzo/profundidad y
// reinicia su orden de pintor cuando el frontend hace glClear
// (gl.go). El software no lo implementa: para él el hook es un
// type-assert fallido y cero coste semántico.
type BackendConLimpieza interface {
	Limpiar(color [4]uint8)
}

// BackendConPresentacion es el gancho opcional de presentación: quien
// lo implementa descarga su lote pendiente cuando el frontend presenta
// el cuadro (presentarDatos). El software no lo implementa.
type BackendConPresentacion interface {
	PresentarLote()
}

// BackendConReadback es el gancho opcional de volcado de cuadro: quien
// lo implementa entrega los píxeles de su propia superficie al
// presentador del frontend. Es la opción A fijada por el orquestador el
// 2026-12-14 (C14-PLAN §8.2): readback → UltimoFramebuffer →
// putImageData, conservando HUD, debugger y vistas 2D sobre el canvas 2D.
// BackendWebGL2 la satisface con LeerPixeles(ancho, alto), que ya
// descarga el lote y sincroniza. El rasterizador software NO la
// implementa: la ruta por defecto queda intacta.
type BackendConReadback interface {
	LeerPixeles(ancho, alto int) []byte
}

// UsaReadback informa si esta sesión tiene un backend con superficie
// propia que debe volcarse al presentar. Es la única señal que necesita
// el puente js/wasm para entregar UltimoFramebuffer (ya en orientación
// UI) en vez del framebuffer software. Sin selección devuelve false.
func (e *EstadoHLE) UsaReadback() bool {
	_, ok := e.backendGL().(BackendConReadback)
	return ok
}

// EstablecerFabricaBackend selecciona la fábrica de backend de sesión
// (opt-in explícito del llamador, p. ej. el arnés C6). NO cambia el
// defecto: sin llamarla —o con nil— nuevoBackendGL sigue devolviendo
// el rasterizador software. La selección de producto (flag por sesión
// en EstadoHLE, decidida con el orquestador) queda como vía futura
// documentada en el handoff C6; esta función existe para que un arnés
// pueda sustituir el backend sin tocar dyld.go ni el defecto.
func EstablecerFabricaBackend(f func(*EstadoHLE) BackendGL) {
	if f == nil {
		nuevoBackendGL = func(e *EstadoHLE) BackendGL {
			return &BackendSoftware{e: e}
		}
		return
	}
	nuevoBackendGL = f
}
