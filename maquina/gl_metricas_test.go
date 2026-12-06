package maquina

import (
	"bytes"
	"hash/fnv"
	"testing"
)

// TestMetricasPerezosasConservanValores comprueba que diferir el FNV del
// cuadro terminado no cambia los valores observados: la huella y el conteo
// son los del cuadro dibujado, y el cuadro nuevo sigue marcado como sucio.
func TestMetricasPerezosasConservanValores(t *testing.T) {
	e := nuevoEstadoHLE()
	e.Ancho, e.Alto = 4, 2
	e.Framebuffer = make([]byte, 4*2*4)
	e.Profundidad = make([]float32, 4*2)
	e.ColorLimpio = [4]uint8{10, 20, 30, 255}
	rellenarPatron(e.Framebuffer, e.ColorLimpio[:])

	// Dos píxeles distintos del fondo.
	copy(e.Framebuffer[0:4], []byte{1, 2, 3, 255})
	copy(e.Framebuffer[8:12], []byte{4, 5, 6, 255})
	e.actualizarTrama()
	dibujado := append([]byte(nil), e.Framebuffer...)
	h := fnv.New64a()
	_, _ = h.Write(dibujado)
	esperadoHash := h.Sum64()

	e.glClear(0x4000)
	if !e.tramaPendiente {
		t.Fatalf("el clear no dejó el cuadro pendiente de medir")
	}
	if e.UltimoTramaHash != 0 {
		t.Fatalf("el cuadro se presentó antes de consultarlo: 0x%X", e.UltimoTramaHash)
	}
	for k := 0; k+3 < len(e.Framebuffer); k += 4 {
		if !bytes.Equal(e.Framebuffer[k:k+4], e.ColorLimpio[:]) {
			t.Fatalf("el clear no rellenó el píxel %d: %v", k/4, e.Framebuffer[k:k+4])
		}
	}
	for k := range e.Profundidad {
		if e.Profundidad[k] != 1 {
			t.Fatalf("profundidad[%d] = %v, esperado 1", k, e.Profundidad[k])
		}
	}

	e.SincronizarTrama()
	if e.UltimoTramaHash != esperadoHash || e.UltimosPixeles != 2 {
		t.Fatalf("métricas = 0x%X/%d, esperadas 0x%X/2",
			e.UltimoTramaHash, e.UltimosPixeles, esperadoHash)
	}

	// Un cuadro nuevo en curso no se pierde al vaciar el pendiente.
	e.Framebuffer[0] = 99
	e.actualizarTrama()
	e.SincronizarTrama()
	if e.Pixeles != 1 {
		t.Fatalf("píxeles del cuadro en curso = %d, esperado 1", e.Pixeles)
	}
	if e.UltimosPixeles != 2 {
		t.Fatalf("el último cuadro presentado cambió a %d", e.UltimosPixeles)
	}
}

func TestRellenosPorDuplicacion(t *testing.T) {
	patron := []byte{1, 2, 3, 4}
	b := make([]byte, 13)
	rellenarPatron(b, patron)
	for k := range b {
		if b[k] != patron[k%len(patron)] {
			t.Fatalf("byte %d = %d, esperado %d", k, b[k], patron[k%len(patron)])
		}
	}
	f := make([]float32, 11)
	rellenar32(f, 1)
	for k := range f {
		if f[k] != 1 {
			t.Fatalf("float %d = %v, esperado 1", k, f[k])
		}
	}
}
