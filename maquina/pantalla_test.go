package maquina

import "testing"

// TestConfigurarPantalla: el perfil fija lienzo y viewport, y manda sobre el
// tamaño que la app pida después.
func TestConfigurarPantalla(t *testing.T) {
	m := Nueva(0x10000)
	m.HLE.ConfigurarPantalla(768, 1024)
	if m.HLE.Ancho != 768 || m.HLE.Alto != 1024 || len(m.HLE.Framebuffer) != 768*1024*4 ||
		len(m.HLE.Profundidad) != 768*1024 {
		t.Fatalf("perfil iPad: %dx%d fb=%d prof=%d", m.HLE.Ancho, m.HLE.Alto,
			len(m.HLE.Framebuffer), len(m.HLE.Profundidad))
	}
	m.HLE.glViewport(0, 0, 10, 10)
	if m.HLE.Ancho != 768 || m.HLE.Alto != 1024 {
		t.Fatalf("glViewport pisó el perfil: %dx%d", m.HLE.Ancho, m.HLE.Alto)
	}
	m.HLE.ConfigurarPantalla(0, 100) // inválido: se ignora
	if m.HLE.Ancho != 768 || m.HLE.Alto != 1024 {
		t.Fatalf("perfil inválido aceptado: %dx%d", m.HLE.Ancho, m.HLE.Alto)
	}
}
