package maquina

import (
	"testing"
)

// demoUikitEjecutadaV5 carga la demo web UIKit por la misma vía que la
// web (loader JSON -> Ejecutar) y la deja terminada, igual que
// TestDemoUIKitB34.
func demoUikitEjecutadaV5(t *testing.T) *Maquina {
	t.Helper()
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
	return m
}

// TestToqueDemoVisiblePromueveYEntregaV5 fija la regresión de la
// condición del crítico V5 sobre enviarToqueSelector en la ruta demo:
//
//   - (a) Promoción: la demo crea la ventana clave visible por svc #7
//     pero nunca fija UIActiva/VistaObjeto (eso lo hace
//     _UIApplicationMain en la ruta IPA; los tests B2x/B3x lo fijan a
//     mano). El primer toque debe promoverlos a la ventana.
//   - (b) Fallback imp==0: sin IMP de vista registrado, el toque
//     recorre la cadena de controles y termina entregado sin handler
//     (ToquesEntregados + Diag), NO en error.
//
// El botón «Pulsa» de la demo no tiene target/action (sin
// addTarget:action:), así que no dispara UIControl: el toque llega a la
// ventana por el fallback genérico. Mismos puntos de framebuffer que la
// sonda CDP de V5 (botón: bbox x20-179/y80-123, centro 100,101).
func TestToqueDemoVisiblePromueveYEntregaV5(t *testing.T) {
	m := demoUikitEjecutadaV5(t)

	// Precondiciones de la ruta demo (sin fijar nada a mano).
	if m.HLE.UIActiva {
		t.Fatal("precondición: UIActiva ya fijado en la ruta demo")
	}
	if m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición: VistaObjeto=0x%X en la ruta demo", m.HLE.VistaObjeto)
	}
	if !m.HLE.VentanaVisible || m.HLE.Ventana == 0 {
		t.Fatalf("precondición: ventana clave visible=%v ventana=0x%X",
			m.HLE.VentanaVisible, m.HLE.Ventana)
	}
	if imp := m.HLE.Metodos[m.HLE.Vista]["touchesEnded:withEvent:"]; imp != 0 {
		t.Fatalf("precondición: la demo no debería traer IMP de vista (Vista=%q imp=0x%X)",
			m.HLE.Vista, imp)
	}
	if m.ToquesEntregados != 0 {
		t.Fatalf("precondición: ToquesEntregados=%d", m.ToquesEntregados)
	}
	ventana := m.HLE.Ventana

	// (a)+(b): toque en el centro del botón, sin IMP de vista.
	if err := m.EnviarToque(100, 101); err != nil {
		t.Fatalf("toque en el botón (fallback imp==0 no debe ser error): %v", err)
	}
	if !m.HLE.UIActiva {
		t.Fatal("la promoción no fijó UIActiva")
	}
	if m.HLE.VistaObjeto != ventana {
		t.Fatalf("VistaObjeto=0x%X, esperado la ventana 0x%X", m.HLE.VistaObjeto, ventana)
	}
	if m.ToquesEntregados != 1 {
		t.Fatalf("ToquesEntregados=%d, esperado 1 (entregado sin handler)", m.ToquesEntregados)
	}
	t.Logf("toque-demo-v5: botón (100,101) promovido y entregado: UIActiva=true VistaObjeto=0x%X toques=%d",
		m.HLE.VistaObjeto, m.ToquesEntregados)

	// Fuera del botón (fondo de ventana): también se entrega.
	if err := m.EnviarToque(160, 430); err != nil {
		t.Fatalf("toque fuera del botón: %v", err)
	}
	if m.ToquesEntregados != 2 {
		t.Fatalf("ToquesEntregados=%d, esperado 2", m.ToquesEntregados)
	}
}

// TestToqueSinVentanaVisibleDescartaV5 fija el reverso: sin ventana
// clave visible el toque se descarta como antes (nil, sin entrega y sin
// promoción), tanto si la demo aún no creó la ventana como si ésta se
// oculta después.
func TestToqueSinVentanaVisibleDescartaV5(t *testing.T) {
	// Todavía no ejecutada: sin ventana creada.
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit")); err != nil {
		t.Fatalf("cargar uikit: %v", err)
	}
	if m.HLE.VentanaVisible {
		t.Fatal("precondición: ventana visible sin ejecutar la demo")
	}
	if err := m.EnviarToque(100, 101); err != nil {
		t.Fatalf("el descarte sin ventana debe seguir siendo nil: %v", err)
	}
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("promoción indebida sin ventana visible: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	if m.ToquesEntregados != 0 {
		t.Fatalf("ToquesEntregados=%d, esperado 0 (descartado)", m.ToquesEntregados)
	}

	// Ejecutada pero con la ventana oculta: misma guarda.
	m2 := demoUikitEjecutadaV5(t)
	m2.HLE.VentanaVisible = false
	if err := m2.EnviarToque(100, 101); err != nil {
		t.Fatalf("el descarte con ventana oculta debe ser nil: %v", err)
	}
	if m2.HLE.UIActiva || m2.HLE.VistaObjeto != 0 {
		t.Fatalf("promoción indebida con ventana oculta: UIActiva=%v VistaObjeto=0x%X",
			m2.HLE.UIActiva, m2.HLE.VistaObjeto)
	}
	if m2.ToquesEntregados != 0 {
		t.Fatalf("ToquesEntregados=%d, esperado 0 (descartado)", m2.ToquesEntregados)
	}
	t.Logf("toque-demo-v5: sin ventana visible el toque se descarta sin promoción ni entrega")
}
