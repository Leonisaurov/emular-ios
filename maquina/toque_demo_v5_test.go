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
// El botón «Pulsa» de la demo SÍ tiene target/action desde B43
// (addTarget:action: con IMP ARM en la ventana), así que el toque en
// el botón lo consume UIControl (PC = IMP + marca «PULSADO») en vez
// del fallback; el fallback sin handler se asevera en la zona de
// ventana fuera de controles. Mismos puntos de framebuffer que la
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

	// (a) Promoción + botón CON handler (B43): el toque en el centro
	// del botón lo consume UIControl — PC del IMP `pulsa:` y, al
	// ejecutarlo, la marca «PULSADO» por _NSLog. El contador de
	// fallback (ToquesEntregados) NO incrementa: solo cuenta el
	// camino sin handler de la vista (semántica previa de la cadena).
	impPulsa := m.HLE.Metodos["UIWindow"]["pulsa:"]
	if impPulsa == 0 {
		t.Fatal("precondición: la demo no registró el IMP de «Pulsa»")
	}
	if err := m.EnviarToque(100, 101); err != nil {
		t.Fatalf("toque en el botón: %v", err)
	}
	if !m.HLE.UIActiva {
		t.Fatal("la promoción no fijó UIActiva")
	}
	if m.HLE.VistaObjeto != ventana {
		t.Fatalf("VistaObjeto=0x%X, esperado la ventana 0x%X", m.HLE.VistaObjeto, ventana)
	}
	if m.Registros.R[15] != impPulsa {
		t.Fatalf("toque en el botón: PC=0x%X, esperado el IMP de «Pulsa» 0x%X", m.Registros.R[15], impPulsa)
	}
	if m.ToquesEntregados != 0 {
		t.Fatalf("ToquesEntregados=%d, esperado 0 (consumido por el control, no fallback)", m.ToquesEntregados)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "PULSADO" {
		t.Fatalf("marca del IMP tras el toque = %q, esperado [«PULSADO»]", m.Mensajes)
	}
	t.Logf("toque-demo-v5: botón (100,101) promovido y despachado al IMP 0x%X (marca PULSADO)", impPulsa)

	// (b) Fallback sin handler: zona con jerarquía visible pero sin
	// control ni handler de vista (fondo de ventana): el toque se
	// entrega sin handler (ToquesEntregados +1) y sin dispatch a IMP.
	if err := m.EnviarToque(160, 430); err != nil {
		t.Fatalf("toque fuera del botón: %v", err)
	}
	if m.ToquesEntregados != 1 {
		t.Fatalf("ToquesEntregados=%d, esperado 1 (fallback sin handler)", m.ToquesEntregados)
	}
	if m.Registros.R[15] == impPulsa {
		t.Fatal("el toque fuera del botón disparó la acción de «Pulsa»")
	}
	t.Logf("toque-demo-v5: fallback sin handler en (160,430) entregado: toques=%d", m.ToquesEntregados)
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
