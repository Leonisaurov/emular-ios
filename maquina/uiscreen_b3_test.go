package maquina

import (
	"os"
	"path/filepath"
	"testing"
)

func cargarHelloConPerfil(t *testing.T, configurar func(m *Maquina)) *Maquina {
	t.Helper()
	datos, err := os.ReadFile(filepath.Join("..", "testdata", "bin", "helloworld_uikit.bin"))
	if err != nil {
		t.Fatalf("leer HelloUIKit: %v", err)
	}
	m := Nueva(0x10000)
	if err := m.Cargar(datos); err != nil {
		t.Fatalf("cargar HelloUIKit: %v", err)
	}
	if configurar != nil {
		configurar(m)
	}
	for i := 0; i < 10 && !m.HLE.VentanaVisible; i++ {
		if err := m.Ejecutar(8000); err != nil {
			t.Fatalf("arrancar HelloUIKit: %v", err)
		}
	}
	if !m.HLE.VentanaVisible {
		t.Fatal("HelloUIKit no llegó a mostrar ventana")
	}
	return m
}

// TestUIScreenBoundsPorPerfil: sin perfil rige 320x480; ConfigurarPantalla
// manda; landscape intercambia; orientación inválida se ignora.
func TestUIScreenBoundsPorPerfil(t *testing.T) {
	m := Nueva(0x10000)
	if got := m.HLE.BoundsPantalla(); got != [4]float32{0, 0, 320, 480} {
		t.Fatalf("bounds por defecto = %v", got)
	}
	if got := m.HLE.ApplicationFramePantalla(); got != [4]float32{0, 0, 320, 460} {
		t.Fatalf("applicationFrame por defecto = %v", got)
	}
	m.HLE.ConfigurarPantalla(768, 1024)
	if got := m.HLE.BoundsPantalla(); got != [4]float32{0, 0, 768, 1024} {
		t.Fatalf("bounds iPad = %v", got)
	}
	m.HLE.ConfigurarOrientacionPantalla("landscape")
	if got := m.HLE.BoundsPantalla(); got != [4]float32{0, 0, 1024, 768} {
		t.Fatalf("bounds landscape = %v", got)
	}
	m.HLE.ConfigurarOrientacionPantalla("diagonal")
	if got := m.HLE.BoundsPantalla(); got != [4]float32{0, 0, 1024, 768} {
		t.Fatalf("orientación inválida cambió el bounds: %v", got)
	}
	m.HLE.ConfigurarOrientacionPantalla("portrait")
	if got := m.HLE.BoundsPantalla(); got != [4]float32{0, 0, 768, 1024} {
		t.Fatalf("bounds portrait = %v", got)
	}
	// Singleton estable.
	s1 := m.HLE.PantallaPrincipal()
	if s1 == 0 || m.HLE.PantallaPrincipal() != s1 || m.HLE.Instancias[s1] != "UIScreen" {
		t.Fatalf("singleton UIScreen inestable: 0x%X clase=%q", s1, m.HLE.Instancias[s1])
	}
}

// TestHelloUIKitUsaBoundsDelPerfil: el fixture ya no lleva el 320x480
// literal para ventana/vista raíz: salen de [[UIScreen mainScreen] bounds].
func TestHelloUIKitUsaBoundsDelPerfil(t *testing.T) {
	mDef := cargarHelloConPerfil(t, nil)
	if rect := mDef.HLE.Vistas[mDef.HLE.Ventana].Rect; rect != [4]float32{0, 0, 320, 480} {
		t.Fatalf("ventana con perfil por defecto = %v, esperado 320x480", rect)
	}
	if mDef.HLE.PantallaUIScreen == 0 {
		t.Fatal("el fixture no creó el singleton UIScreen")
	}

	mIPad := cargarHelloConPerfil(t, func(m *Maquina) {
		m.HLE.ConfigurarPantalla(768, 1024)
	})
	if rect := mIPad.HLE.Vistas[mIPad.HLE.Ventana].Rect; rect != [4]float32{0, 0, 768, 1024} {
		t.Fatalf("ventana iPad = %v, esperado 768x1024 de UIScreen", rect)
	}
	if rect := mIPad.HLE.Vistas[mIPad.HLE.VistaObjeto].Rect; rect != [4]float32{0, 0, 768, 1024} {
		t.Fatalf("vista raíz iPad = %v", rect)
	}

	mLand := cargarHelloConPerfil(t, func(m *Maquina) {
		m.HLE.ConfigurarPantalla(768, 1024)
		m.HLE.ConfigurarOrientacionPantalla("landscape")
	})
	if rect := mLand.HLE.Vistas[mLand.HLE.Ventana].Rect; rect != [4]float32{0, 0, 1024, 768} {
		t.Fatalf("ventana landscape = %v, esperado 1024x768", rect)
	}
}

// TestContratoVistasB3: la instantánea plana expone jerarquía, textos,
// títulos, rects y ocultos para que C lo consuma en C2/B4.
func TestContratoVistasB3(t *testing.T) {
	m := cargarHelloConPerfil(t, nil)
	c := m.HLE.InstantaneaVistas()
	if c.Pantalla != [4]float32{0, 0, 320, 480} || c.Ventana != m.HLE.Ventana || !c.VentanaVisible {
		t.Fatalf("cabecera del contrato = %+v", c)
	}
	porClase := map[string]VistaPlana{}
	for _, v := range c.Vistas {
		porClase[v.Clase] = v
	}
	win, ok := porClase["UIWindow"]
	if !ok || win.Nivel != 0 || win.Rect != [4]float32{0, 0, 320, 480} || win.Oculto {
		t.Fatalf("UIWindow en contrato = %+v", win)
	}
	lab, ok := porClase["UILabel"]
	if !ok || lab.Texto != "Hola UIKit" || lab.Padre != c.Ventana || lab.Nivel != 1 ||
		lab.Rect != [4]float32{20, 20, 280, 40} {
		t.Fatalf("UILabel en contrato = %+v", lab)
	}
	bot, ok := porClase["UIButton"]
	if !ok || !bot.EsBoton || bot.Titulo != "Pulsa" || bot.Accion != "pulsado:" || bot.Nivel != 1 {
		t.Fatalf("UIButton en contrato = %+v", bot)
	}
	for i := 1; i < len(c.Vistas); i++ {
		if c.Vistas[i].Nivel < c.Vistas[i-1].Nivel {
			t.Fatalf("contrato desordenado por nivel: %+v", c.Vistas)
		}
	}

	// El Contador también cumple el contrato (título Incrementar, texto "0").
	mc := cargarContador(t, sandboxTemporal(t), "com.nucleo.contador")
	bombearContador(t, mc, func() bool { return textoContador(mc) == "0" })
	cc := mc.HLE.InstantaneaVistas()
	var titulo string
	for _, v := range cc.Vistas {
		if v.EsBoton {
			titulo = v.Titulo
		}
	}
	if titulo != "Incrementar" {
		t.Fatalf("título del Contador en contrato = %q", titulo)
	}
}
