package maquina

import (
	"testing"
)

func habilitadoItemB89(t *testing.T, m *Maquina, itemObj uint32) bool {
	t.Helper()
	enviarMensajeHLE(t, m, itemObj, "isEnabled", 0, 0, 0)
	return m.Registros.R[0] != 0
}

// TestBarItemEnabledRoundTripB89: defecto TRUE tras
// alloc/initWithTitle:action:, round-trip discriminante en
// ambos sentidos con basura ≠0 habilitando (patrón B70) y flag
// por objeto sin contagio entre dos items.
func TestBarItemEnabledRoundTripB89(t *testing.T) {
	m, _, izq, der := crearNavItemsB83(t)
	if !habilitadoItemB89(t, m, izq) || !habilitadoItemB89(t, m, der) {
		t.Fatal("defecto: algún item nace deshabilitado, esperado true en ambos")
	}
	// Tras alloc a secas (sin init) también true por defecto.
	enviarMensajeHLE(t, m, 0x6005, "alloc", 0, 0, 0)
	soloAlloc := m.Registros.R[0]
	if !habilitadoItemB89(t, m, soloAlloc) {
		t.Fatal("item recién allocado deshabilitado, esperado true por defecto")
	}

	enviarMensajeHLE(t, m, izq, "setEnabled:", 0, 0, 0)
	if habilitadoItemB89(t, m, izq) || m.HLE.ItemsBarra[izq].Habilitado {
		t.Fatal("tras setEnabled:0 sigue habilitado por getter/modelo")
	}
	if !habilitadoItemB89(t, m, der) {
		t.Fatal("contagio: el vecino se deshabilitó con el otro item")
	}
	enviarMensajeHLE(t, m, izq, "setEnabled:", 0xDEADBEEF, 0, 0)
	if !habilitadoItemB89(t, m, izq) {
		t.Fatal("basura ≠0 no reactivó el item (esperado true como B70)")
	}
	enviarMensajeHLE(t, m, izq, "setEnabled:", 0, 0, 0)
	if habilitadoItemB89(t, m, izq) || !habilitadoItemB89(t, m, der) {
		t.Fatal("segundo setEnabled:0 no discriminó por objeto (izq false, der true)")
	}
	t.Logf("baritem-enabled-roundtrip: defecto true, round-trip con basura y sin contagio")
}

// tapToolbarB89 hace began+ended en (x,40) sobre la toolbar del
// fixture B68 (20,20,290,40; segmentos de 96 pt desde x=20).
func tapToolbarB89(t *testing.T, m *Maquina, x float32) uint32 {
	t.Helper()
	enviarPanB27(t, m, "began", x, 40)
	cerrarEventoPanB27(m) // cierra el evento genérico si lo hubo
	enviarPanB27(t, m, "ended", x, 40)
	pc := m.Registros.R[15]
	cerrarEventoPanB27(m)
	return pc
}

// TestBarItemEnabledToolbarB89: en la toolbar (B68) un item
// deshabilitado no captura el began de su segmento ni despacha
// (el tap sigue la cadena normal a la vista genérica), el
// vecino habilitado despacha igual, y rehabilitar restaura
// captura+dispatch completos con el IMP capturado.
func TestBarItemEnabledToolbarB89(t *testing.T) {
	m, _, items, _ := crearToolbarB68(t, false, true)
	// items: Uno(seg0 x∈[20,116)), Dos(seg1 [116,212)), Tres(seg2)
	enviarMensajeHLE(t, m, items[1], "setEnabled:", 0, 0, 0)
	if pc := tapToolbarB89(t, m, 164); pc == impDosB68 {
		t.Fatalf("segmento deshabilitado despachó: PC=0x%X, esperado sin dispatch", pc)
	}
	if pc := tapToolbarB89(t, m, 164); pc != 0x7100 {
		t.Fatalf("segmento deshabilitado: PC=0x%X, esperado continuación normal 0x7100", pc)
	}
	// Vecino habilitado no bloqueado.
	if pc := tapToolbarB89(t, m, 68); pc != impUnoB68 {
		t.Fatalf("vecino Uno: PC=0x%X, esperado su IMP 0x%X intacto", pc, impUnoB68)
	}
	// Rehabilitar restaura captura+dispatch del segmento 1.
	enviarMensajeHLE(t, m, items[1], "setEnabled:", 1, 0, 0)
	enviarPanB27(t, m, "began", 164, 40)
	if !m.toolbarActivo {
		t.Fatal("tras rehabilitar, el began del segmento 1 no capturó la toolbar")
	}
	enviarPanB27(t, m, "ended", 164, 40)
	if pc := m.Registros.R[15]; pc != impDosB68 {
		t.Fatalf("rehabilitado segmento 1: PC=0x%X, esperado IMP Dos 0x%X", pc, impDosB68)
	}
	cerrarEventoPanB27(m)
	t.Logf("baritem-enabled-toolbar: deshabilitado sin captura ni dispatch; vecino y rehabilitado intactos")
}

// TestBarItemEnabledNavB89: en la nav bar (B83) un item
// deshabilitado no captura began en su zona ni despacha (tap a
// la cadena normal), el otro lado despacha igual, y rehabilitar
// restaura captura+dispatch con el IMP capturado.
func TestBarItemEnabledNavB89(t *testing.T) {
	m, barObj, izq, der := crearNavItemsB83(t)
	fijarAmbosB83(t, m, barObj, izq, der)
	enviarMensajeHLE(t, m, izq, "setEnabled:", 0, 0, 0)

	enviarPanB27(t, m, "began", 30, 22)
	if m.navItemActivo {
		t.Fatal("began en zona del item deshabilitado capturó la nav bar")
	}
	enviarPanB27(t, m, "ended", 30, 22)
	if m.Registros.R[15] == impNavIzqB83 {
		t.Fatal("item deshabilitado despachó su acción en nav bar")
	}
	// Vecino derecho habilitado despacha igual.
	enviarPanB27(t, m, "began", 290, 22)
	enviarPanB27(t, m, "ended", 290, 22)
	if pc := m.Registros.R[15]; pc != impNavDerB83 {
		t.Fatalf("vecino derecho: PC=0x%X, esperado IMP derecho 0x%X intacto", pc, impNavDerB83)
	}
	cerrarEventoPanB27(m)
	_ = der

	// Rehabilitar restaura captura+dispatch del izquierdo.
	enviarMensajeHLE(t, m, izq, "setEnabled:", 1, 0, 0)
	enviarPanB27(t, m, "began", 30, 22)
	if !m.navItemActivo {
		t.Fatal("tras rehabilitar, el began izquierdo no capturó")
	}
	enviarPanB27(t, m, "ended", 30, 22)
	if pc := m.Registros.R[15]; pc != impNavIzqB83 {
		t.Fatalf("rehabilitado izquierdo: PC=0x%X, esperado IMP izquierdo 0x%X", pc, impNavIzqB83)
	}
	cerrarEventoPanB27(m)
	t.Logf("baritem-enabled-nav: deshabilitado sin captura ni dispatch; vecino y rehabilitado intactos")
}

// TestBarItemEnabledNavDerechaCentroB89 (condición del crítico
// B89-1): item DERECHO deshabilitado — su zona no captura ni
// despacha, el izquierdo habilitado despacha igual como vecino,
// y el centro (título) sigue sin captura ni dispatch con un
// lateral a 0 (fijado con la derecha a 0; el centro con la
// izquierda a 0 quedó en B83).
func TestBarItemEnabledNavDerechaCentroB89(t *testing.T) {
	m, barObj, izq, der := crearNavItemsB83(t)
	fijarAmbosB83(t, m, barObj, izq, der)
	enviarMensajeHLE(t, m, der, "setEnabled:", 0, 0, 0)

	enviarPanB27(t, m, "began", 290, 22)
	if m.navItemActivo {
		t.Fatal("began en zona derecha deshabilitada capturó la nav bar")
	}
	enviarPanB27(t, m, "ended", 290, 22)
	if m.Registros.R[15] == impNavDerB83 || m.Registros.R[15] == impNavIzqB83 {
		t.Fatalf("zona derecha deshabilitada despachó: PC=0x%X, esperado ningún item", m.Registros.R[15])
	}
	// Vecino izquierdo habilitado despacha igual.
	enviarPanB27(t, m, "began", 30, 22)
	if !m.navItemActivo || !m.navItemEsIzq {
		t.Fatalf("vecino izquierdo: activo=%v izq=%v, esperado captura izquierda", m.navItemActivo, m.navItemEsIzq)
	}
	enviarPanB27(t, m, "ended", 30, 22)
	if pc := m.Registros.R[15]; pc != impNavIzqB83 {
		t.Fatalf("vecino izquierdo: PC=0x%X, esperado IMP izquierdo 0x%X intacto", pc, impNavIzqB83)
	}
	cerrarEventoPanB27(m)

	// Centro con la derecha a 0: sin captura ni dispatch.
	enviarPanB27(t, m, "began", 160, 22)
	if m.navItemActivo {
		t.Fatal("centro con derecha deshabilitada capturó un item")
	}
	enviarPanB27(t, m, "ended", 160, 22)
	if m.Registros.R[15] == impNavIzqB83 || m.Registros.R[15] == impNavDerB83 {
		t.Fatalf("centro con derecha deshabilitada despachó: PC=0x%X", m.Registros.R[15])
	}
	t.Logf("baritem-enabled-nav-der-centro: derecha a 0 sin dispatch, izquierdo intacto y centro limpio")
}

// TestBarItemEnabledMitadDeGestoB89 (condición del crítico
// B89-2): began con el item HABILITADO (captura real) →
// setEnabled:0 por dispatch → ended ⇒ sin dispatch de la
// acción en AMBAS superficies (toolbar y nav), captura limpia
// tras el ended, tap posterior completo en la misma zona
// tampoco despacha (sigue deshabilitado) hasta rehabilitar.
func TestBarItemEnabledMitadDeGestoB89(t *testing.T) {
	// Toolbar: segmento 1 (Dos) habilitado al began.
	m, _, items, _ := crearToolbarB68(t, false, true)
	enviarPanB27(t, m, "began", 164, 40)
	if !m.toolbarActivo {
		t.Fatal("toolbar: began habilitado no capturó el segmento")
	}
	enviarMensajeHLE(t, m, items[1], "setEnabled:", 0, 0, 0)
	enviarPanB27(t, m, "ended", 164, 40)
	if pc := m.Registros.R[15]; pc == impDosB68 {
		t.Fatalf("toolbar: ended tras disable a mitad despachó: PC=0x%X, esperado sin dispatch", pc)
	}
	if m.toolbarActivo || m.toolbarObj != 0 {
		t.Fatalf("toolbar: tracking residual activo=%v obj=0x%X, esperado limpio", m.toolbarActivo, m.toolbarObj)
	}
	cerrarEventoPanB27(m)
	// Tap posterior completo en el mismo segmento: tampoco despacha.
	if pc := tapToolbarB89(t, m, 164); pc == impDosB68 {
		t.Fatalf("toolbar: tap posterior deshabilitado despachó: PC=0x%X", pc)
	}
	if m.toolbarActivo {
		t.Fatal("toolbar: tap posterior deshabilitado capturó began")
	}
	// Rehabilitar restaura.
	enviarMensajeHLE(t, m, items[1], "setEnabled:", 1, 0, 0)
	if pc := tapToolbarB89(t, m, 164); pc != impDosB68 {
		t.Fatalf("toolbar rehabilitado: PC=0x%X, esperado IMP Dos 0x%X", pc, impDosB68)
	}

	// Nav bar: zona izquierda habilitada al began.
	m2, barObj2, izq2, der2 := crearNavItemsB83(t)
	fijarAmbosB83(t, m2, barObj2, izq2, der2)
	enviarPanB27(t, m2, "began", 30, 22)
	if !m2.navItemActivo || !m2.navItemEsIzq {
		t.Fatalf("nav: began habilitado activo=%v izq=%v, esperado captura izquierda", m2.navItemActivo, m2.navItemEsIzq)
	}
	enviarMensajeHLE(t, m2, izq2, "setEnabled:", 0, 0, 0)
	enviarPanB27(t, m2, "ended", 30, 22)
	if pc := m2.Registros.R[15]; pc == impNavIzqB83 || pc == impNavDerB83 {
		t.Fatalf("nav: ended tras disable a mitad despachó: PC=0x%X, esperado sin dispatch", pc)
	}
	if m2.navItemActivo || m2.navItemBar != 0 || m2.navItemObj != 0 {
		t.Fatalf("nav: tracking residual activo=%v bar=0x%X item=0x%X, esperado limpio", m2.navItemActivo, m2.navItemBar, m2.navItemObj)
	}
	// Tap posterior completo: sigue deshabilitado, sin captura.
	enviarPanB27(t, m2, "began", 30, 22)
	if m2.navItemActivo {
		t.Fatal("nav: tap posterior deshabilitado capturó began")
	}
	enviarPanB27(t, m2, "ended", 30, 22)
	if pc := m2.Registros.R[15]; pc == impNavIzqB83 {
		t.Fatalf("nav: tap posterior deshabilitado despachó: PC=0x%X", pc)
	}
	// Rehabilitar restaura captura+dispatch.
	enviarMensajeHLE(t, m2, izq2, "setEnabled:", 1, 0, 0)
	enviarPanB27(t, m2, "began", 30, 22)
	if !m2.navItemActivo {
		t.Fatal("nav rehabilitado: el began no capturó")
	}
	enviarPanB27(t, m2, "ended", 30, 22)
	if pc := m2.Registros.R[15]; pc != impNavIzqB83 {
		t.Fatalf("nav rehabilitado: PC=0x%X, esperado IMP izquierdo 0x%X", pc, impNavIzqB83)
	}
	cerrarEventoPanB27(m2)
	_ = der2
	t.Logf("baritem-enabled-mitad: disable a mitad sin dispatch en ambas superficies; rehabilitar restaura")
}
