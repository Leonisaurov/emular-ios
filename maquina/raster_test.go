package maquina

import "testing"

// El rasterizador debe cubrir el área real de un triángulo grande, no sólo su
// caja: es la comprobación de referencia para la baja cobertura observada en
// la v1.3 (bbox grande, pocos píxeles pintados).
func TestRasterizadorCubreAreaTriangulo(t *testing.T) {
	e := nuevoEstadoHLE()
	e.glViewport(0, 0, 64, 64)
	e.ColorLimpio = [4]uint8{0, 0, 0, 0}
	e.glClear(0x4000)
	e.ColorActual = [4]uint8{255, 255, 255, 255}
	// w=1, z=0 (entre 0 y 1): triángulo rectángulo de catetos 60 en NDC.
	e.trianguloZ(-0.9, -0.9, 0, 1, 0.9, -0.9, 0, 1, -0.9, 0.9, 0, 1, true)
	pintados := 0
	for k := 3; k < len(e.Framebuffer); k += 4 {
		if e.Framebuffer[k] != 0 {
			pintados++
		}
	}
	// Área teórica: los catetos son 60 px (de 2 a 62) → 1800 px.
	if pintados < 1500 || pintados > 2100 {
		t.Fatalf("pintados=%d, esperado ≈1800 (área del triángulo)", pintados)
	}
}

// El test de profundidad no debe descartar un triángulo con z dentro de [0,1)
// aunque se dibuje dos veces.
func TestRasterizadorProfundidad(t *testing.T) {
	e := nuevoEstadoHLE()
	e.glViewport(0, 0, 32, 32)
	e.ColorLimpio = [4]uint8{0, 0, 0, 0}
	e.glClear(0x4000)
	e.ColorActual = [4]uint8{255, 0, 0, 255}
	e.trianguloZ(-1, -1, 0.5, 1, 1, -1, 0.5, 1, 0, 1, 0.5, 1, true)
	pintados := 0
	for k := 3; k < len(e.Framebuffer); k += 4 {
		if e.Framebuffer[k] != 0 {
			pintados++
		}
	}
	if pintados == 0 {
		t.Fatal("el triángulo con z=0.5 no pintó nada: el test de profundidad lo descarta")
	}
}
