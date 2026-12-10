package maquina

import (
	"bytes"
	"math"
	"testing"

	"nucleo/loader"
)

// estadoParaBackend crea un EstadoHLE limpio de 32x32, listo para dibujar.
func estadoParaBackend() *EstadoHLE {
	e := nuevoEstadoHLE()
	e.glViewport(0, 0, 32, 32)
	e.ColorLimpio = [4]uint8{0, 0, 0, 0}
	e.glClear(0x4000)
	e.ColorActual = [4]uint8{255, 0, 0, 255}
	return &e
}

func mismosBuffers(t *testing.T, a, b *EstadoHLE) {
	t.Helper()
	if !bytes.Equal(a.Framebuffer, b.Framebuffer) {
		t.Fatalf("el framebuffer del backend difiere del directo")
	}
	if len(a.Profundidad) != len(b.Profundidad) {
		t.Fatalf("profundidad: %d frente a %d", len(a.Profundidad), len(b.Profundidad))
	}
	for k := range a.Profundidad {
		if a.Profundidad[k] != b.Profundidad[k] {
			t.Fatalf("profundidad[%d] = %v frente a %v", k, a.Profundidad[k], b.Profundidad[k])
		}
	}
}

// TestBackendSoftwareEquivaleAlDirecto: el adaptador software (C1) debe
// producir exactamente los mismos bytes y la misma profundidad que la
// llamada directa histórica a trianguloZ.
func TestBackendSoftwareEquivaleAlDirecto(t *testing.T) {
	directo := estadoParaBackend()
	directo.trianguloZ(-0.9, -0.9, 0, 1, 0.9, -0.9, 0, 1, -0.9, 0.9, 0, 1, true)

	adaptado := estadoParaBackend()
	backend := adaptado.backendGL()
	if backend.Nombre() != "software" {
		t.Fatalf("backend por defecto = %q, esperado software", backend.Nombre())
	}
	inst := adaptado.instantaneaGL()
	inst.ConZ = true
	backend.TrianguloPlano(inst,
		VerticeGL{X: -0.9, Y: -0.9, Z: 0, W: 1},
		VerticeGL{X: 0.9, Y: -0.9, Z: 0, W: 1},
		VerticeGL{X: -0.9, Y: 0.9, Z: 0, W: 1})
	mismosBuffers(t, directo, adaptado)
}

// TestBackendSoftwareTexturizadoEquivaleAlDirecto: la misma equivalencia
// para la ruta texturizada (UVs incluidos en el VerticeGL).
func TestBackendSoftwareTexturizadoEquivaleAlDirecto(t *testing.T) {
	tex := []byte{
		255, 0, 0, 255, 0, 255, 0, 255,
		0, 0, 255, 255, 255, 255, 0, 255,
	}
	preparar := func() *EstadoHLE {
		e := estadoParaBackend()
		e.Texturas[7] = tex
		e.TexturaAncho[7], e.TexturaAlto[7] = 2, 2
		e.TexturaActiva = 7
		return e
	}
	directo := preparar()
	directo.trianguloTexturizadoZ(-0.9, -0.9, 0, 1, 0.9, -0.9, 0, 1, -0.9, 0.9, 0, 1,
		0, 0, 1, 0, 0, 1, true)

	adaptado := preparar()
	inst := adaptado.instantaneaGL()
	inst.ConZ = true
	if inst.TexturaID != 7 || inst.TexturaAncho != 2 || inst.TexturaAlto != 2 || len(inst.DatosTextura) != len(tex) {
		t.Fatalf("instantánea de textura errónea: %+v", inst)
	}
	adaptado.backendGL().TrianguloTexturizado(inst,
		VerticeGL{X: -0.9, Y: -0.9, Z: 0, W: 1, U: 0, V: 0},
		VerticeGL{X: 0.9, Y: -0.9, Z: 0, W: 1, U: 1, V: 0},
		VerticeGL{X: -0.9, Y: 0.9, Z: 0, W: 1, U: 0, V: 1})
	mismosBuffers(t, directo, adaptado)
}

// TestInstantaneaGLCapturaYCopia: los escalares de la instantánea
// reflejan el estado en el momento de la captura y no cambian cuando el
// frontend muta el estado después (copia por valor). La textura es la
// excepción documentada: ver TestInstantaneaGLDatosTexturaCompartidos.
func TestInstantaneaGLCapturaYCopia(t *testing.T) {
	e := estadoParaBackend()
	e.BlendActivo, e.BlendSrc, e.BlendDst = true, 0x302, 0x303
	e.DepthTest = false
	e.Texturas[7] = []byte{1, 2, 3, 4}
	e.TexturaAncho[7], e.TexturaAlto[7] = 1, 1
	e.TexturaActiva = 7

	inst := e.instantaneaGL()
	e.ColorActual = [4]uint8{9, 9, 9, 9}
	e.BlendSrc = 0x1
	e.TexturaActiva = 9

	if inst.ColorActual != [4]uint8{255, 0, 0, 255} || inst.BlendSrc != 0x302 ||
		inst.TexturaID != 7 || !inst.ConProfundidad || inst.DepthTest {
		t.Fatalf("la instantánea no capturó el estado: %+v", inst)
	}
	if inst.Ancho != 32 || inst.Alto != 32 || inst.Proyeccion00 != 1 {
		t.Fatalf("instantánea: ancho/alto/proy=%d/%d/%v", inst.Ancho, inst.Alto, inst.Proyeccion00)
	}
	e.Profundidad = nil
	if inst2 := e.instantaneaGL(); inst2.ConProfundidad {
		t.Fatalf("sin buffer de profundidad la instantánea debe decir ConProfundidad=false")
	}
}

// TestInstantaneaGLDatosTexturaCompartidos documenta el aliasing conocido
// del contrato síncrono (corrección C1, crítica modo B): DatosTextura
// comparte el array subyacente con EstadoHLE.Texturas[id], así que mutar
// la textura tras capturar cambia la instantánea ya construida. La copia
// de bytes en cada captura se descartó porque costaría O(tamaño de
// textura) por primitiva en la ruta caliente; el frontend actual consume
// la instantánea en el mismo stack, antes de mutar nada. Si en el futuro
// se copia al capturar, este test debe invertirse deliberadamente.
func TestInstantaneaGLDatosTexturaCompartidos(t *testing.T) {
	e := estadoParaBackend()
	e.Texturas[7] = []byte{10, 20, 30, 255}
	e.TexturaAncho[7], e.TexturaAlto[7] = 1, 1
	e.TexturaActiva = 7

	inst := e.instantaneaGL()
	e.Texturas[7][0] = 99
	if inst.DatosTextura[0] != 99 {
		t.Fatalf("aliasing esperado y documentado: inst.DatosTextura[0]=%d, "+
			"esperado 99 (comparte array con EstadoHLE); si se copia al capturar, invertir este test", inst.DatosTextura[0])
	}
}

// TestBackendSoftwarePuntoEquivaleAlDirecto: GL_POINTS del software vía
// contrato produce los mismos bytes que punto() directo.
func TestBackendSoftwarePuntoEquivaleAlDirecto(t *testing.T) {
	directo := estadoParaBackend()
	directo.punto(0.5, 0)
	directo.punto(-0.5, 0.25)

	adaptado := estadoParaBackend()
	backend := adaptado.backendGL()
	backend.Punto(adaptado.instantaneaGL(), VerticeGL{X: 0.5, Y: 0})
	backend.Punto(adaptado.instantaneaGL(), VerticeGL{X: -0.5, Y: 0.25})
	mismosBuffers(t, directo, adaptado)
	pintados := 0
	for k := 3; k < len(adaptado.Framebuffer); k += 4 {
		if adaptado.Framebuffer[k] != 0 {
			pintados++
		}
	}
	if pintados != 2 {
		t.Fatalf("puntos pintados = %d, esperados 2", pintados)
	}
}

// TestBackendSoftwareConZFalseEquivaleAlDirecto: con ConZ=false el
// adaptador produce los mismos bytes que trianguloZ histórico, pinta el
// triángulo y no toca la profundidad.
func TestBackendSoftwareConZFalseEquivaleAlDirecto(t *testing.T) {
	directo := estadoParaBackend()
	directo.trianguloZ(-0.9, -0.9, 0.5, 1, 0.9, -0.9, 0.5, 1, -0.9, 0.9, 0.5, 1, false)

	adaptado := estadoParaBackend()
	inst := adaptado.instantaneaGL()
	inst.ConZ = false
	adaptado.backendGL().TrianguloPlano(inst,
		VerticeGL{X: -0.9, Y: -0.9, Z: 0.5, W: 1},
		VerticeGL{X: 0.9, Y: -0.9, Z: 0.5, W: 1},
		VerticeGL{X: -0.9, Y: 0.9, Z: 0.5, W: 1})
	mismosBuffers(t, directo, adaptado)
	for k, z := range adaptado.Profundidad {
		if z != 1 {
			t.Fatalf("con ConZ=false la profundidad no debe tocarse: [%d]=%v", k, z)
		}
	}
	pintados := 0
	for k := 3; k < len(adaptado.Framebuffer); k += 4 {
		if adaptado.Framebuffer[k] != 0 {
			pintados++
		}
	}
	if pintados == 0 {
		t.Fatalf("con ConZ=false el triángulo debe pintar igual que sin profundidad")
	}
}

// prepararMaquinaElements deja una Maquina con un triángulo indexado
// listo para _glDrawElements: viewport 100x100, vértices triples en el
// VBO 1, índices ushort en el 2, proyección escala(0.5) sobre identidad
// y color blanco. Los vértices NDC resultantes son (0.4,0), (-0.4,0) y
// (0,0.4) con z=0, w=1.
func prepararMaquinaElements(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 0, 0, 100, 100
	if err := m.Llamar("_glViewport"); err != nil {
		t.Fatalf("glViewport: %v", err)
	}
	const vertices, indices = 0x2000, 0x3000
	for k, v := range []float32{0.8, 0, 0, -0.8, 0, 0, 0, 0.8, 0} {
		m.Memoria.Escribir32(vertices+uint32(k)*4, math.Float32bits(v))
	}
	for k, idx := range []uint16{0, 1, 2} {
		m.Memoria.Escribir16(indices+uint32(k)*2, idx)
	}
	m.Registros.R[0], m.Registros.R[1] = 0x8892, 1
	if err := m.Llamar("_glBindBuffer"); err != nil {
		t.Fatalf("glBindBuffer ARRAY: %v", err)
	}
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2] = 0x8892, 36, vertices
	if err := m.Llamar("_glBufferData"); err != nil {
		t.Fatalf("glBufferData ARRAY: %v", err)
	}
	m.Registros.R[0], m.Registros.R[1] = 0x8893, 2
	if err := m.Llamar("_glBindBuffer"); err != nil {
		t.Fatalf("glBindBuffer ELEMENT: %v", err)
	}
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2] = 0x8893, 6, indices
	if err := m.Llamar("_glBufferData"); err != nil {
		t.Fatalf("glBufferData ELEMENT: %v", err)
	}
	m.HLE.VertexSize = 3
	m.HLE.Proyeccion = matrizEscala(0.5, 0.5, 1)
	m.HLE.Matriz = matrizIdentidad()
	m.HLE.ColorActual = [4]uint8{255, 255, 255, 255}
	return m
}

// compararElements compara el framebuffer 100x100 de una Maquina (cuyo
// buffer conserva el tamaño del perfil 320x480) con el de un EstadoHLE
// directo de 100x100, y la profundidad completa.
func compararElements(t *testing.T, m *Maquina, directo *EstadoHLE) {
	t.Helper()
	n := 100 * 100 * 4
	if len(directo.Framebuffer) != n {
		t.Fatalf("directo: framebuffer de %d bytes, esperado %d", len(directo.Framebuffer), n)
	}
	if !bytes.Equal(m.HLE.Framebuffer[:n], directo.Framebuffer) {
		t.Fatalf("Elements: el framebuffer 100x100 difiere del directo")
	}
	if len(m.HLE.Profundidad) != len(directo.Profundidad) {
		t.Fatalf("Elements: profundidad %d frente a %d", len(m.HLE.Profundidad), len(directo.Profundidad))
	}
	for k := range directo.Profundidad {
		if m.HLE.Profundidad[k] != directo.Profundidad[k] {
			t.Fatalf("Elements: profundidad[%d] = %v frente a %v", k, m.HLE.Profundidad[k], directo.Profundidad[k])
		}
	}
}

func estadoDirecto100() *EstadoHLE {
	e := nuevoEstadoHLE()
	e.glViewport(0, 0, 100, 100)
	// glViewport no encoge el buffer del perfil 320x480: se recorta para
	// que la comparación byte a byte sea sobre exactamente 100x100.
	e.Framebuffer = make([]byte, 100*100*4)
	e.ColorLimpio = [4]uint8{0, 0, 0, 0}
	e.glClear(0x4000)
	e.ColorActual = [4]uint8{255, 255, 255, 255}
	return &e
}

// TestGlDrawElementsEquivaleAlDirecto: la ruta _glDrawElements ->
// backend software produce los mismos bytes que trianguloZ directo con
// los vértices ya transformados (incluida conZ=true, decisión histórica
// de Elements que no consulta DepthTest).
func TestGlDrawElementsEquivaleAlDirecto(t *testing.T) {
	m := prepararMaquinaElements(t)
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 4, 3, 0x1403, 0
	if err := m.Llamar("_glDrawElements"); err != nil {
		t.Fatalf("glDrawElements: %v", err)
	}
	directo := estadoDirecto100()
	directo.trianguloZ(0.4, 0, 0, 1, -0.4, 0, 0, 1, 0, 0.4, 0, 1, true)
	compararElements(t, m, directo)
}

// TestGlDrawElementsPuntoEquivaleAlDirecto: la rama GL_POINTS de
// _glDrawElements (backend.Punto) produce los mismos bytes que punto()
// directo sobre los vértices transformados.
func TestGlDrawElementsPuntoEquivaleAlDirecto(t *testing.T) {
	m := prepararMaquinaElements(t)
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 0, 3, 0x1403, 0
	if err := m.Llamar("_glDrawElements"); err != nil {
		t.Fatalf("glDrawElements POINTS: %v", err)
	}
	directo := estadoDirecto100()
	directo.punto(0.4, 0)
	directo.punto(-0.4, 0)
	directo.punto(0, 0.4)
	compararElements(t, m, directo)
}

// backendRegistrador implements BackendGL anotando cada llamada: prueba
// que el frontend entrega vértices NDC e instantáneas al backend activo.
type backendRegistrador struct {
	puntos       []VerticeGL
	planos       []llamadaTriangulo
	texturizados []llamadaTriangulo
}

type llamadaTriangulo struct {
	inst    InstantaneaGL
	a, b, c VerticeGL
}

func (b *backendRegistrador) Nombre() string { return "registrador" }
func (b *backendRegistrador) Punto(inst InstantaneaGL, v VerticeGL) {
	b.puntos = append(b.puntos, v)
}
func (b *backendRegistrador) TrianguloPlano(inst InstantaneaGL, a, bb, c VerticeGL) {
	b.planos = append(b.planos, llamadaTriangulo{inst: inst, a: a, b: bb, c: c})
}
func (b *backendRegistrador) TrianguloTexturizado(inst InstantaneaGL, a, bb, c VerticeGL) {
	b.texturizados = append(b.texturizados, llamadaTriangulo{inst: inst, a: a, b: bb, c: c})
}

// TestGlDrawArraysEntregaPrimitivasAlBackend: con un backend registrador
// instalado vía nuevoBackendGL, glDrawArrays (GL_POINTS y GL_TRIANGLES)
// debe emitir las primitivas ya transformadas, con la decisión de
// profundidad del frontend en la instantánea (sin buffer de profundidad
// creado por glClear, ConZ=false aunque DepthTest sea true por defecto).
func TestGlDrawArraysEntregaPrimitivasAlBackend(t *testing.T) {
	fake := &backendRegistrador{}
	original := nuevoBackendGL
	nuevoBackendGL = func(e *EstadoHLE) BackendGL { return fake }
	defer func() { nuevoBackendGL = original }()

	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	const dir = 0x8000
	for k, v := range []float32{0.5, 0, 0, -0.5, 0, 0, 0, 0.5, 0} {
		m.Memoria.Escribir32(dir+uint32(k)*4, math.Float32bits(v))
	}
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 3, 2, 0, dir
	if err := m.Llamar("_glVertexPointer"); err != nil {
		t.Fatalf("glVertexPointer: %v", err)
	}
	for _, reg := range []uint32{0, 3} {
		m.Registros.R[reg] = math.Float32bits(1)
	}
	m.Registros.R[1], m.Registros.R[2] = 0, 0
	if err := m.Llamar("_glColor4f"); err != nil {
		t.Fatalf("glColor4f: %v", err)
	}
	// GL_POINTS con los dos primeros vértices.
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 0, 0, 2, dir
	if err := m.Llamar("_glDrawArrays"); err != nil {
		t.Fatalf("glDrawArrays POINTS: %v", err)
	}
	if len(fake.puntos) != 2 || fake.puntos[0].X != 0.5 || fake.puntos[1].X != -0.5 {
		t.Fatalf("puntos entregados = %+v, esperados x=0.5 y x=-0.5", fake.puntos)
	}
	// GL_TRIANGLES con los tres vértices.
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 4, 0, 3, dir
	if err := m.Llamar("_glDrawArrays"); err != nil {
		t.Fatalf("glDrawArrays TRIANGLES: %v", err)
	}
	if len(fake.planos) != 1 || len(fake.texturizados) != 0 {
		t.Fatalf("triangulos planos=%d texturizados=%d, esperado 1/0", len(fake.planos), len(fake.texturizados))
	}
	ll := fake.planos[0]
	if ll.a.X != 0.5 || ll.b.X != -0.5 || ll.c.Y != 0.5 || ll.a.W != 1 || ll.a.Z != 0 {
		t.Fatalf("vértices entregados = %+v / %+v / %+v", ll.a, ll.b, ll.c)
	}
	if ll.inst.ConZ {
		t.Fatalf("sin buffer de profundidad el frontend debe entregar ConZ=false (DepthTest=%v)", ll.inst.DepthTest)
	}
	if ll.inst.ColorActual != [4]uint8{255, 0, 0, 255} {
		t.Fatalf("color en la instantánea = %v", ll.inst.ColorActual)
	}
}

// TestSoftwareSinGanchosYSetterRestauraDefecto (C6): el backend por
// defecto no implementa los ganchos opcionales de limpieza ni de
// presentación (los hooks de glClear/presentarDatos son no-op con él),
// y EstablecerFabricaBackend(nil) restaura el defecto software.
func TestSoftwareSinGanchosYSetterRestauraDefecto(t *testing.T) {
	e := estadoParaBackend()
	if _, ok := e.backendGL().(BackendConLimpieza); ok {
		t.Fatalf("el software no debe implementar BackendConLimpieza (hook no-op por defecto)")
	}
	if _, ok := e.backendGL().(BackendConPresentacion); ok {
		t.Fatalf("el software no debe implementar BackendConPresentacion (hook no-op por defecto)")
	}
	fake := &backendRegistrador{}
	EstablecerFabricaBackend(func(e2 *EstadoHLE) BackendGL { return fake })
	defer EstablecerFabricaBackend(nil)
	if got := e.backendGL(); got != BackendGL(fake) {
		t.Fatalf("con la fábrica puesta, backendGL = %T, esperado el registrador", got)
	}
	EstablecerFabricaBackend(nil)
	if _, ok := e.backendGL().(*BackendSoftware); !ok {
		t.Fatalf("con nil la fábrica debe restaurar el software por defecto")
	}
}

// TestSeleccionSesionAislaEntreEstados (C9): la selección por sesión
// de un EstadoHLE no contamina a otro simultáneo; nil en sesión
// restaura la precedencia previa (fábrica global o defecto software).
func TestSeleccionSesionAislaEntreEstados(t *testing.T) {
	EstablecerFabricaBackend(nil)
	defer EstablecerFabricaBackend(nil)
	a := estadoParaBackend()
	b := estadoParaBackend()
	fakeA := &backendRegistrador{}
	vert := func() (VerticeGL, VerticeGL, VerticeGL) {
		return VerticeGL{X: -0.9, Y: -0.9, Z: 0, W: 1},
			VerticeGL{X: 0.9, Y: -0.9, Z: 0, W: 1},
			VerticeGL{X: -0.9, Y: 0.9, Z: 0, W: 1}
	}
	// Sin selección ni fábrica: ambos en software.
	if _, ok := a.backendGL().(*BackendSoftware); !ok {
		t.Fatalf("a sin selección debe ser software")
	}
	if _, ok := b.backendGL().(*BackendSoftware); !ok {
		t.Fatalf("b sin selección debe ser software")
	}
	// Sesión solo en a: b sigue en software y dibuja ahí (su fake
	// registrador no recibe nada de b).
	a.UsarBackendEnSesion(fakeA)
	v1, v2, v3 := vert()
	b.backendGL().TrianguloPlano(b.instantaneaGL(), v1, v2, v3)
	if len(fakeA.planos) != 0 {
		t.Fatalf("el dibujo de b contaminó la sesión de a: %d planos", len(fakeA.planos))
	}
	a.backendGL().TrianguloPlano(a.instantaneaGL(), v1, v2, v3)
	if len(fakeA.planos) != 1 {
		t.Fatalf("el dibujo de a no llegó a su backend de sesión: %d", len(fakeA.planos))
	}
	// Sesión manda sobre la fábrica global...
	EstablecerFabricaBackend(func(e *EstadoHLE) BackendGL { return &backendRegistrador{} })
	if got := a.backendGL(); got != BackendGL(fakeA) {
		t.Fatalf("la sesión debe mandar sobre la fábrica global")
	}
	// ...y nil en sesión restaura el comportamiento previo (aquí, la
	// fábrica global; sin fábrica, el defecto software).
	a.UsarBackendEnSesion(nil)
	if _, ok := a.backendGL().(*backendRegistrador); !ok {
		t.Fatalf("tras nil en sesión debe valer la fábrica global")
	}
	EstablecerFabricaBackend(nil)
	if _, ok := a.backendGL().(*BackendSoftware); !ok {
		t.Fatalf("tras nil en sesión y sin fábrica debe valer el software")
	}
}
