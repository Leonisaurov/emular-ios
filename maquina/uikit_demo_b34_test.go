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

	// B43: el botón «Pulsa» dispara su acción. Arnés de toque mínimo
	// (patrón B15: UIActiva + vista con IMP de touchesEnded) sobre el
	// estado creado por la demo; el dispatch y la marca son de la demo.
	m.HLE.UIActiva = true
	m.HLE.Vista = "VistaPrueba"
	m.HLE.VistaObjeto = 0x9000
	m.HLE.Instancias[0x9000] = "VistaPrueba"
	m.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}
	impPulsa := m.HLE.Metodos["UIWindow"]["pulsa:"]
	if impPulsa == 0 {
		t.Fatal("el IMP pulsa: no está registrado en UIWindow")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("mensajes antes del toque = %q, esperado ninguno", m.Mensajes)
	}
	tocarB15(t, m, 100, 102) // centro del botón (20,80,160,44)
	if m.Registros.R[15] != impPulsa {
		t.Fatalf("toque en «Pulsa»: PC=0x%X, esperado el IMP 0x%X", m.Registros.R[15], impPulsa)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "PULSADO" {
		t.Fatalf("marca del IMP tras el toque = %q, esperado [«PULSADO» por _NSLog]", m.Mensajes)
	}
	t.Logf("uikit-boton-accion: toque dispara IMP 0x%X y marca PULSADO", impPulsa)

	// Control negativo: en una carga fresca, un toque fuera del
	// botón no dispara la acción ni deja marca.
	m2 := Nueva(0x10000)
	if err := m2.Cargar(cargarDemo(t, "uikit")); err != nil {
		t.Fatalf("recargar uikit: %v", err)
	}
	if err := m2.Ejecutar(4096); err != nil {
		t.Fatalf("re-ejecutar uikit: %v", err)
	}
	m2.HLE.UIActiva = true
	m2.HLE.Vista = "VistaPrueba"
	m2.HLE.VistaObjeto = 0x9000
	m2.HLE.Instancias[0x9000] = "VistaPrueba"
	m2.HLE.Metodos["VistaPrueba"] = map[string]uint32{"touchesEnded:withEvent:": 0x7100}
	tocarB15(t, m2, 300, 400)
	if m2.Registros.R[15] == impPulsa {
		t.Fatal("toque fuera del botón disparó la acción de «Pulsa»")
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("toque fuera dejó marca: %q", m2.Mensajes)
	}
	t.Logf("uikit-demo: ventana+etiqueta+boton+slider creados por la demo")
}
