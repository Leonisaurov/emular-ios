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

// TestInstantaneaGLCapturaYCopia: la instantánea refleja el estado
// rasterizable en el momento de la captura y no cambia cuando el
// frontend muta el estado después (es una copia por valor).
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
