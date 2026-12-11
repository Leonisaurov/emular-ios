package maquina

import (
	"math"
	"testing"
)

// TestDemoUIKit11B52 ejecuta la undécima escena web
// (web/demos/uikit11.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano, y asevera con volcado literal:
//
//   - el UIProgressView creado por la demo con frame (20,20,280,20)
//     y el progreso exacto 0,37 fijado por su propio código ARM vía
//     setProgress:animated: (leído por el contrato plano y por el
//     getter progress tras ejecutar; float en r2, animated=1
//     ignorado declarado en B51);
//   - los píxeles del relleno: int(0,37×280)=103 px desde el origen
//     (truncación entera B51) ⇒ último píxel de relleno en x=122,
//     primero de pista en x=123, borde derecho del rect en x=299.
func TestDemoUIKit11B52(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit11")); err != nil {
		t.Fatalf("cargar uikit11: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit11: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}

	j := m.HLE.InstantaneaVistas()
	if j.Ventana == 0 || !j.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", j.Ventana, j.VentanaVisible)
	}
	var vista VistaPlana
	encontrada := false
	for _, v := range j.Vistas {
		t.Logf("uikit11-vista: clase=%q rect=%v progreso=%v", v.Clase, v.Rect, v.Progreso)
		if v.Clase == "UIProgressView" {
			vista, encontrada = v, true
		}
	}
	if !encontrada {
		t.Fatal("la demo no creó el UIProgressView")
	}
	if vista.Rect != [4]float32{20, 20, 280, 20} || vista.Padre != j.Ventana {
		t.Fatalf("progress rect=%v padre=0x%X, esperado (20,20,280,20) de 0x%X",
			vista.Rect, vista.Padre, j.Ventana)
	}
	esperado := float32(0.37)
	if vista.Progreso != esperado {
		t.Fatalf("contrato Progreso=%v (bits 0x%X), esperado 0,37 exacto (bits 0x%X)",
			vista.Progreso, math.Float32bits(vista.Progreso), math.Float32bits(esperado))
	}
	// Getter progress por despacho real tras ejecutar la demo.
	enviarMensajeHLE(t, m, vista.Objeto, "progress", 0, 0, 0)
	if m.Registros.R[0] != math.Float32bits(esperado) {
		t.Fatalf("getter progress bits=0x%X, esperado 0,37 exacto (0x%X)",
			m.Registros.R[0], math.Float32bits(esperado))
	}
	t.Logf("uikit11-progreso: 0,37 fijado por la demo y leído por getter (bits 0x%X)",
		m.Registros.R[0])

	// Píxeles: relleno blanco hasta x=122, pista_derivada desde x=123.
	s := m.HLE.RenderizarVistas()
	pista := ColorVista2D("UIProgressView", vista.Objeto)
	if pista == ColorTexto2D {
		t.Fatal("precondición: pista y relleno comparten color (volcado indistinguible)")
	}
	if got := s.Pixel(20, 30); got != ColorTexto2D {
		t.Fatalf("(20,30)=%v, esperado relleno al inicio del rect", got)
	}
	if got := s.Pixel(122, 30); got != ColorTexto2D {
		t.Fatalf("(122,30)=%v, esperado último píxel de relleno (20+103-1)", got)
	}
	if got := s.Pixel(123, 30); got != pista {
		t.Fatalf("(123,30)=%v, esperado pista (borde exacto del 37%%)", got)
	}
	if got := s.Pixel(299, 30); got != pista {
		t.Fatalf("(299,30)=%v, esperado pista en el último píxel del rect", got)
	}
	t.Logf("uikit11-relleno: borde exacto en x=123 (relleno hasta 122, pista desde 123)")
}
