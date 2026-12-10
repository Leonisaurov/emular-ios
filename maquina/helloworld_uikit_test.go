package maquina

import (
	"os"
	"path/filepath"
	"testing"
)

// TestHelloUIKitB1 ejecuta el fixture Mach-O propio de cmd/genbin:
// UIApplicationMain -> delegate -> UIWindow/UILabel/UIButton reales del
// HLE, y un toque dentro del botón que despacha `pulsado:` a la app y
// cambia el texto de la etiqueta. Un toque fuera no debe cambiar nada.
func TestHelloUIKitB1(t *testing.T) {
	datos, err := os.ReadFile(filepath.Join("..", "testdata", "bin", "helloworld_uikit.bin"))
	if err != nil {
		t.Fatalf("leer fixture B1: %v", err)
	}
	m := Nueva(0x10000)
	if err := m.Cargar(datos); err != nil {
		t.Fatalf("cargar fixture B1: %v", err)
	}
	if m.Imagen.Entrada != 0x8000 {
		t.Fatalf("entrada = 0x%X, esperada 0x8000", m.Imagen.Entrada)
	}
	if m.Imagen.ObjCClases == nil || len(m.Imagen.ObjCClases) != 2 {
		t.Fatalf("clases ObjC del fixture = %+v", m.Imagen.ObjCClases)
	}
	if err := m.Ejecutar(8000); err != nil {
		t.Fatalf("arranque B1: %v", err)
	}
	if !m.HLE.UIActiva || m.HLE.Delegate != "HelloAppDelegate" {
		t.Fatalf("UIKit B1: activa=%v delegate=%q", m.HLE.UIActiva, m.HLE.Delegate)
	}
	if m.HLE.Vista != "HelloView" || m.HLE.VistaObjeto == 0 {
		t.Fatalf("vista B1: %q objeto=0x%X", m.HLE.Vista, m.HLE.VistaObjeto)
	}
	if !m.HLE.VentanaVisible || m.HLE.Ventana == 0 {
		t.Fatalf("ventana clave B1: visible=%v ventana=0x%X", m.HLE.VentanaVisible, m.HLE.Ventana)
	}
	ventana := m.HLE.Vistas[m.HLE.Ventana]
	if ventana == nil || ventana.Clase != "UIWindow" || !ventana.Visible {
		t.Fatalf("ventana B1 = %+v", ventana)
	}
	if ventana.Rect != [4]float32{0, 0, 320, 480} {
		t.Fatalf("rect ventana = %v", ventana.Rect)
	}

	var etiqueta *VistaUI
	for _, v := range m.HLE.Vistas {
		if v.Clase == "UILabel" {
			etiqueta = v
		}
	}
	if etiqueta == nil || etiqueta.Texto != "Hola UIKit" {
		t.Fatalf("etiqueta B1 = %+v", etiqueta)
	}
	if etiqueta.Rect != [4]float32{20, 20, 280, 40} || etiqueta.Padre != m.HLE.Ventana {
		t.Fatalf("etiqueta rect/padre = %v/0x%X", etiqueta.Rect, etiqueta.Padre)
	}

	if len(m.HLE.Botones) != 1 {
		t.Fatalf("botones B1 = %d (%+v)", len(m.HLE.Botones), m.HLE.Botones)
	}
	var boton *BotonUI
	var botonObj uint32
	for obj, b := range m.HLE.Botones {
		botonObj, boton = obj, b
	}
	if rect := [4]float32{boton.X, boton.Y, boton.Ancho, boton.Alto}; rect != [4]float32{110, 100, 100, 44} {
		t.Fatalf("rect botón = %v", rect)
	}
	if boton.Accion != "pulsado:" || boton.TituloTexto != "Pulsa" || boton.Oculto {
		t.Fatalf("botón acción/título = %q/%q oculto=%v", boton.Accion, boton.TituloTexto, boton.Oculto)
	}
	if m.HLE.Instancias[boton.Target] != "HelloAppDelegate" {
		t.Fatalf("target del botón = %q (0x%X)", m.HLE.Instancias[boton.Target], boton.Target)
	}
	if imp := m.HLE.Metodos["HelloAppDelegate"]["pulsado:"]; imp == 0 {
		t.Fatalf("IMP pulsado: ausente en HelloAppDelegate: %+v", m.HLE.Metodos["HelloAppDelegate"])
	}
	if len(ventana.Subvistas) != 3 {
		t.Fatalf("subvistas de la ventana = %v, esperadas 3", ventana.Subvistas)
	}

	// Control negativo: un toque fuera del botón no cambia el texto.
	// El toque puede encolarse si hay un cuadro en curso: se bombean
	// tandas acotadas hasta drenarlo (el IMP de touchesEnded es `bx lr`).
	if err := m.EnviarToque(10, 10); err != nil {
		t.Fatalf("toque fuera: %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := m.Ejecutar(4000); err != nil {
			t.Fatalf("tras toque fuera: %v", err)
		}
	}
	if etiqueta.Texto != "Hola UIKit" {
		t.Fatalf("el toque fuera cambió el texto a %q", etiqueta.Texto)
	}

	// Toque dentro del botón (110..210 x 100..144): UIControl despacha
	// `pulsado:` al delegate y su IMP hace setText: "Pulsado".
	eventosAntes := m.HLE.EventosBucle
	if err := m.EnviarToque(160, 122); err != nil {
		t.Fatalf("toque en botón: %v", err)
	}
	for i := 0; i < 50 && etiqueta.Texto != "Pulsado"; i++ {
		if err := m.Ejecutar(4000); err != nil {
			t.Fatalf("tras toque en botón: %v", err)
		}
	}
	if etiqueta.Texto != "Pulsado" {
		t.Fatalf("texto tras pulsar = %q, esperado \"Pulsado\" (botón 0x%X)", etiqueta.Texto, botonObj)
	}
	if m.HLE.EventosBucle <= eventosAntes {
		t.Fatalf("EventosBucle no avanzó al pulsar (%d -> %d)", eventosAntes, m.HLE.EventosBucle)
	}
}
