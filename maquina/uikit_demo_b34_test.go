package maquina

import (
	"testing"
)

// TestDemoUIKitB34 ejecuta la demo web UIKit (web/demos/uikit.json,
// generada por cmd/genbin) por la MISMA vía de carga que la web
// (loader JSON -> Ejecutar) y asevera con volcado literal que su
// código ARM creó por _objc_msgSend la ventana clave, la etiqueta,
// el botón con título y el slider al 25%.
func TestDemoUIKitB34(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit")); err != nil {
		t.Fatalf("cargar uikit: %v", err)
	}
	if err := m.Ejecutar(4096); err != nil {
		t.Fatalf("ejecutar uikit: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}

	j := m.HLE.InstantaneaVistas()
	if j.Ventana == 0 || !j.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", j.Ventana, j.VentanaVisible)
	}
	porClase := map[string]VistaPlana{}
	for _, v := range j.Vistas {
		t.Logf("uikit-vista: clase=%q texto=%q titulo=%q slider=%v/%v", v.Clase, v.Texto, v.Titulo, v.SliderMinimo, v.SliderValor)
		porClase[v.Clase] = v
	}
	ventana, okWin := porClase["UIWindow"]
	if !okWin || ventana.Objeto != j.Ventana {
		t.Fatalf("UIWindow = %+v, esperada la clave 0x%X", ventana, j.Ventana)
	}
	etiqueta, okLab := porClase["UILabel"]
	if !okLab || etiqueta.Texto != "Hola UIKit" {
		t.Fatalf("UILabel = %+v, esperado texto «Hola UIKit»", etiqueta)
	}
	boton, okBtn := porClase["UIButton"]
	if !okBtn || !boton.EsBoton || boton.Titulo != "Pulsa" {
		t.Fatalf("UIButton = %+v, esperado título «Pulsa»", boton)
	}
	slider, okSlider := porClase["UISlider"]
	if !okSlider || slider.SliderValor != 25 || slider.SliderMaximo != 100 || slider.SliderMinimo != 0 {
		t.Fatalf("UISlider = %+v, esperado valor 25 en rango [0,100]", slider)
	}

	// El thumb del slider se pinta en su fracción (25% de 20..300
	// con lado 32: x[82,114), y[140,172)).
	s := m.HLE.RenderizarVistas()
	t.Logf("uikit-thumb: (90,156)=%s pista(25,156)=%s", hex102(s.Pixel(90, 156)), hex102(s.Pixel(25, 156)))
	if got := s.Pixel(90, 156); got != ColorTexto2D {
		t.Fatalf("thumb del slider (90,156) = %v, esperado blanco", got)
	}
	if got := s.Pixel(25, 156); got == ColorTexto2D {
		t.Fatal("la pista en (25,156) debería ser fondo, no thumb")
	}
	t.Logf("uikit-demo: ventana+etiqueta+boton+slider creados por la demo")
}
