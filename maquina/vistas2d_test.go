package maquina

import (
	"fmt"
	"math"
	"testing"
)

func buscarPlana(t *testing.T, j JerarquiaVistas, clase string) VistaPlana {
	t.Helper()
	for _, v := range j.Vistas {
		if v.Clase == clase {
			return v
		}
	}
	t.Fatalf("sin vista %s en el contrato: %+v", clase, j.Vistas)
	return VistaPlana{}
}

func hex102(p [4]uint8) string {
	return fmt.Sprintf("#%02X%02X%02X%02X", p[0], p[1], p[2], p[3])
}

// TestPintarVistasHelloYContador (B5): píxeles clave en etiqueta y botón
// (centro y esquinas según sus rects), con volcado para el handoff. El
// relleno uniforme del rect de la etiqueta certifica que NO se fingen
// glifos: sin atlas en bundle sólo se pinta el fondo.
func TestPintarVistasHelloYContador(t *testing.T) {
	m := cargarHelloConPerfil(t, nil)
	s := m.HLE.RenderizarVistas()
	if s.Ancho != 320 || s.Alto != 480 || len(s.Pixeles) != 320*480*4 {
		t.Fatalf("superficie = %dx%d (%d px)", s.Ancho, s.Alto, len(s.Pixeles))
	}
	j := m.HLE.InstantaneaVistas()
	win := buscarPlana(t, j, "UIWindow")
	lab := buscarPlana(t, j, "UILabel")
	bot := buscarPlana(t, j, "UIButton")
	vistaRaiz := buscarPlana(t, j, "HelloView")

	colorWin := ColorVista2D(win.Clase, win.Objeto)
	colorLab := ColorVista2D(lab.Clase, lab.Objeto)
	colorBot := ColorVista2D(bot.Clase, bot.Objeto)
	colorVista := ColorVista2D(vistaRaiz.Clase, vistaRaiz.Objeto)
	t.Logf("HelloUIKit pixeles: vista(5,5)=%s etiqueta(160,40)=%s esquina(21,21)=%s boton(160,122)=%s ventana=%s",
		hex102(s.Pixel(5, 5)), hex102(s.Pixel(160, 40)), hex102(s.Pixel(21, 21)), hex102(s.Pixel(160, 122)), hex102(colorWin))
	_ = colorWin

	// (5,5) lo cubre la HelloView a pantalla completa (hija de la ventana,
	// añadida antes que etiqueta y botón): pinta sobre la ventana.
	if got := s.Pixel(5, 5); got != colorVista {
		t.Fatalf("pixel de vista raíz (5,5) = %v, esperado %v", got, colorVista)
	}
	// Etiqueta: centro y esquina con el mismo color de fondo (sin glifos).
	if got := s.Pixel(160, 40); got != colorLab {
		t.Fatalf("centro de etiqueta = %v, esperado fondo %v", got, colorLab)
	}
	if got := s.Pixel(21, 21); got != colorLab {
		t.Fatalf("esquina de etiqueta = %v, esperado fondo uniforme %v", got, colorLab)
	}
	// Centro del botón: desde B8 cae sobre la 'l' de "Pulsa" (escala 2,
	// título centrado) => píxel de glifo, no fondo (volcado B5 previo
	// cambió sólo donde ahora hay texto; ver handoff B8).
	if got := s.Pixel(160, 122); got != ColorTexto2D {
		t.Fatalf("centro de botón = %v, esperado glifo %v", got, ColorTexto2D)
	}
	if got := s.Pixel(112, 102); got != colorBot {
		t.Fatalf("esquina de botón (sin texto) = %v, esperado fondo %v", got, colorBot)
	}
	// Bajo etiqueta y botón (y sin cubrirlos) manda la vista raíz.
	if got := s.Pixel(160, 200); got != colorVista {
		t.Fatalf("pixel bajo el botón = %v, esperado vista raíz %v", got, colorVista)
	}

	// Contador: misma comprobación sobre su fixture.
	mc := cargarContador(t, sandboxTemporal(t), "com.nucleo.contador")
	bombearContador(t, mc, func() bool { return textoContador(mc) == "0" })
	sc := mc.HLE.RenderizarVistas()
	jc := mc.HLE.InstantaneaVistas()
	labC := buscarPlana(t, jc, "UILabel")
	botC := buscarPlana(t, jc, "UIButton")
	t.Logf("Contador pixeles: etiqueta(160,40)=%s boton(160,122)=%s vista(5,5)=%s",
		hex102(sc.Pixel(160, 40)), hex102(sc.Pixel(160, 122)), hex102(sc.Pixel(5, 5)))
	if got := sc.Pixel(160, 40); got != ColorVista2D(labC.Clase, labC.Objeto) {
		t.Fatalf("centro etiqueta Contador = %v", got)
	}
	// Centro del botón del Contador (160,122): cae en el hueco entre los
	// vástagos de la 'm' de "Incrementar" (escala 1, fila 4) => fondo B5
	// intacto ahí; el glifo 'I' inicial se aserta en texto_b8_test.go.
	if got := sc.Pixel(160, 122); got != ColorVista2D(botC.Clase, botC.Objeto) {
		t.Fatalf("centro botón Contador = %v, esperado fondo %v", got, ColorVista2D(botC.Clase, botC.Objeto))
	}
	if got := sc.Pixel(112, 102); got != ColorVista2D(botC.Clase, botC.Objeto) {
		t.Fatalf("esquina botón Contador (sin texto) = %v", got)
	}
}

// TestPintarOrdenYOcultosB5: padre→hijo en solapes, subárbol oculto no
// pinta, y una raíz ajena a la ventana clave queda fuera.
func TestPintarOrdenYOcultosB5(t *testing.T) {
	const winObj, hijoObj, ocultoObj, nietoObj, huerfanoObj = 0x4014, 0x4018, 0x401C, 0x4020, 0x4999
	colorWin := ColorVista2D("UIWindow", winObj)
	colorHijo := ColorVista2D("UILabel", hijoObj)
	if colorWin == colorHijo {
		t.Fatalf("colisión de hash en ids de prueba win=%v hijo=%v", colorWin, colorHijo)
	}
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 100, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 100, 100}, Nivel: 0, Subvistas: []uint32{hijoObj, ocultoObj}},
			{Objeto: hijoObj, Clase: "UILabel", Rect: [4]float32{10, 10, 50, 50}, Padre: winObj, Nivel: 1},
			{Objeto: ocultoObj, Clase: "UIView", Rect: [4]float32{60, 60, 30, 30}, Padre: winObj, Oculto: true, Nivel: 1},
			{Objeto: nietoObj, Clase: "UIButton", Rect: [4]float32{65, 65, 10, 10}, Padre: ocultoObj, Nivel: 2},
			{Objeto: huerfanoObj, Clase: "UILabel", Rect: [4]float32{0, 0, 10, 10}, Nivel: 0},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 100*100*4), Ancho: 100, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 100, 100, j)
	t.Logf("orden/ocultos: padre(5,5)=%s solape(20,20)=%s oculto(75,75)=%s nieto(70,70)=%s",
		hex102(s.Pixel(5, 5)), hex102(s.Pixel(20, 20)), hex102(s.Pixel(75, 75)), hex102(s.Pixel(70, 70)))

	if got := s.Pixel(5, 5); got != colorWin {
		t.Fatalf("(5,5) = %v, esperado ventana %v (huérfano fuera de la clave)", got, colorWin)
	}
	if got := s.Pixel(20, 20); got != colorHijo {
		t.Fatalf("solape (20,20) = %v, esperado hijo %v (padre→hijo)", got, colorHijo)
	}
	if got := s.Pixel(75, 75); got != colorWin {
		t.Fatalf("zona oculta (75,75) = %v, esperado ventana %v (oculto no pinta)", got, colorWin)
	}
	if got := s.Pixel(70, 70); got != colorWin {
		t.Fatalf("nieto de oculto (70,70) = %v, esperado ventana %v", got, colorWin)
	}
}

// TestPintarSolapeEntreHermanosB6: en la zona común de dos hermanos
// manda el añadido en último lugar (orden de Subvistas), en ambos sentidos.
func TestPintarSolapeEntreHermanosB6(t *testing.T) {
	const winObj, tempranoObj, tardioObj = 0x4014, 0x4100, 0x4200
	colorWin := ColorVista2D("UIWindow", winObj)
	colorTemprano := ColorVista2D("UILabel", tempranoObj)
	colorTardio := ColorVista2D("UIButton", tardioObj)
	if colorTemprano == colorTardio || colorWin == colorTemprano {
		t.Fatalf("colisión de hash en ids de prueba: win=%v temprano=%v tardio=%v", colorWin, colorTemprano, colorTardio)
	}
	snapshot := func(subvistas []uint32) JerarquiaVistas {
		return JerarquiaVistas{
			Pantalla:       [4]float32{0, 0, 100, 100},
			Ventana:        winObj,
			VentanaVisible: true,
			Vistas: []VistaPlana{
				{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 100, 100}, Nivel: 0, Subvistas: append([]uint32(nil), subvistas...)},
				{Objeto: tempranoObj, Clase: "UILabel", Rect: [4]float32{10, 10, 40, 40}, Padre: winObj, Nivel: 1},
				{Objeto: tardioObj, Clase: "UIButton", Rect: [4]float32{30, 30, 40, 40}, Padre: winObj, Nivel: 1},
			},
		}
	}
	// Temprano añadido primero: el tardío tapa la zona común [30,50)x[30,50).
	s := &Superficie2D{Pixeles: make([]byte, 100*100*4), Ancho: 100, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 100, 100, snapshot([]uint32{tempranoObj, tardioObj}))
	t.Logf("hermanos (temprano,tardio): comun(40,40)=%s solo-temprano(15,15)=%s solo-tardio(65,65)=%s",
		hex102(s.Pixel(40, 40)), hex102(s.Pixel(15, 15)), hex102(s.Pixel(65, 65)))
	if got := s.Pixel(40, 40); got != colorTardio {
		t.Fatalf("zona común = %v, esperado hermano tardío %v", got, colorTardio)
	}
	if got := s.Pixel(15, 15); got != colorTemprano {
		t.Fatalf("sólo temprano = %v, esperado %v", got, colorTemprano)
	}
	if got := s.Pixel(65, 65); got != colorTardio {
		t.Fatalf("sólo tardío = %v, esperado %v", got, colorTardio)
	}
	// Orden inverso de alta: ahora el temprano (añadido último) tapa.
	PintarJerarquiaEn(s.Pixeles, 100, 100, snapshot([]uint32{tardioObj, tempranoObj}))
	if got := s.Pixel(40, 40); got != colorTemprano {
		t.Fatalf("zona común (orden inverso) = %v, esperado %v", got, colorTemprano)
	}
}

// TestPintarOcultoDesordenadoB6: el oculto efectivo se calcula por la
// cadena de padres, no por el orden de la lista: nieto primero y padre
// oculto al final tampoco pinta.
func TestPintarOcultoDesordenadoB6(t *testing.T) {
	const winObj, padreObj, nietoObj = 0x4014, 0x4100, 0x4200
	colorWin := ColorVista2D("UIWindow", winObj)
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 100, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: nietoObj, Clase: "UIButton", Rect: [4]float32{30, 30, 20, 20}, Padre: padreObj, Nivel: 2},
			{Objeto: padreObj, Clase: "UIView", Rect: [4]float32{20, 20, 60, 60}, Padre: winObj, Oculto: true, Nivel: 1},
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 100, 100}, Nivel: 0, Subvistas: []uint32{padreObj}},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 100*100*4), Ancho: 100, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 100, 100, j)
	t.Logf("desordenado: nieto(40,40)=%s padre(25,25)=%s ventana(5,5)=%s",
		hex102(s.Pixel(40, 40)), hex102(s.Pixel(25, 25)), hex102(s.Pixel(5, 5)))
	if got := s.Pixel(40, 40); got != colorWin {
		t.Fatalf("nieto de oculto (lista desordenada) = %v, esperado ventana %v", got, colorWin)
	}
	if got := s.Pixel(25, 25); got != colorWin {
		t.Fatalf("padre oculto = %v, esperado ventana %v", got, colorWin)
	}
}

// TestPintarVentanaNoVisibleB6: con clave conocida y VentanaVisible=false
// no se pinta nada; sin clave conocida se pinta lo visible (fail-open).
func TestPintarVentanaNoVisibleB6(t *testing.T) {
	const winObj = 0x4014
	mk := func(ventana uint32, visible bool) JerarquiaVistas {
		return JerarquiaVistas{
			Pantalla:       [4]float32{0, 0, 100, 100},
			Ventana:        ventana,
			VentanaVisible: visible,
			Vistas: []VistaPlana{
				{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 100, 100}, Nivel: 0},
			},
		}
	}
	s := &Superficie2D{Pixeles: make([]byte, 100*100*4), Ancho: 100, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 100, 100, mk(winObj, false))
	if got := s.Pixel(50, 50); got != [4]uint8{} {
		t.Fatalf("ventana clave no visible pintó %v, esperado transparente", got)
	}
	PintarJerarquiaEn(s.Pixeles, 100, 100, mk(0, false))
	if got := s.Pixel(50, 50); got != ColorVista2D("UIWindow", winObj) {
		t.Fatalf("sin clave conocida no pintó lo visible: %v", got)
	}
	t.Logf("ventana-no-visible: con clave=false (arriba) vs sin clave pinta=%s", hex102(s.Pixel(50, 50)))
}

// TestPintarCicloPadresB7: un ciclo Padre A->B->A termina sin colgar y
// pinta ambos (fail-open del pintor ante lo desconocido; el hit-test es
// fail-closed ante ciclos a propósito — ver comentario en vistas2d.go).
func TestPintarCicloPadresB7(t *testing.T) {
	const aObj, bObj = 0x4100, 0x4200
	colorA := ColorVista2D("UIView", aObj)
	colorB := ColorVista2D("UILabel", bObj)
	if colorA == colorB {
		t.Fatalf("colisión de hash en ids de prueba: %v", colorA)
	}
	j := JerarquiaVistas{
		Pantalla: [4]float32{0, 0, 100, 100},
		// Sin ventana clave: el filtro de raíz no enmascara el ciclo.
		Vistas: []VistaPlana{
			{Objeto: aObj, Clase: "UIView", Rect: [4]float32{10, 10, 20, 20}, Padre: bObj, Nivel: 0, Subvistas: []uint32{bObj}},
			{Objeto: bObj, Clase: "UILabel", Rect: [4]float32{40, 40, 20, 20}, Padre: aObj, Nivel: 1, Subvistas: []uint32{aObj}},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 100*100*4), Ancho: 100, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 100, 100, j) // si colgara, el test no terminaría
	t.Logf("ciclo: A(20,20)=%s B(50,50)=%s", hex102(s.Pixel(20, 20)), hex102(s.Pixel(50, 50)))
	if got := s.Pixel(20, 20); got != colorA {
		t.Fatalf("A en ciclo = %v, esperado %v", got, colorA)
	}
	if got := s.Pixel(50, 50); got != colorB {
		t.Fatalf("B en ciclo = %v, esperado %v", got, colorB)
	}
}

// TestPintarAncestroDesconocidoSobreOcultoB7: cadena nieto -> padre
// oculto -> ancestro desconocido (0x9999): el efectivo ya es true al
// llegar al break, así que el nieto tampoco pinta.
func TestPintarAncestroDesconocidoSobreOcultoB7(t *testing.T) {
	const raizObj, padreObj, nietoObj = 0x4000, 0x4100, 0x4200
	colorRaiz := ColorVista2D("UIView", raizObj)
	j := JerarquiaVistas{
		Pantalla: [4]float32{0, 0, 100, 100},
		Vistas: []VistaPlana{
			{Objeto: raizObj, Clase: "UIView", Rect: [4]float32{0, 0, 100, 100}, Nivel: 0, Subvistas: []uint32{padreObj}},
			{Objeto: padreObj, Clase: "UIView", Rect: [4]float32{20, 20, 60, 60}, Padre: 0x9999, Oculto: true, Nivel: 1, Subvistas: []uint32{nietoObj}},
			{Objeto: nietoObj, Clase: "UIButton", Rect: [4]float32{30, 30, 20, 20}, Padre: padreObj, Nivel: 2},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 100*100*4), Ancho: 100, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 100, 100, j)
	t.Logf("desconocido-sobre-oculto: nieto(40,40)=%s padre(25,25)=%s raiz(5,5)=%s",
		hex102(s.Pixel(40, 40)), hex102(s.Pixel(25, 25)), hex102(s.Pixel(5, 5)))
	if got := s.Pixel(40, 40); got != colorRaiz {
		t.Fatalf("nieto bajo oculto+desconocido = %v, esperado raíz %v (no pintó)", got, colorRaiz)
	}
	if got := s.Pixel(25, 25); got != colorRaiz {
		t.Fatalf("padre oculto = %v, esperado raíz %v", got, colorRaiz)
	}
	if got := s.Pixel(5, 5); got != colorRaiz {
		t.Fatalf("raíz visible = %v, esperado %v", got, colorRaiz)
	}
}

// TestRemoveSubviewYReparentadoB7: removeSubview: quita del medio
// conservando el orden; reparentar mueve al hijo entre padres sin
// dejar entrada obsoleta y su oculto efectivo sigue a la nueva cadena.
func TestRemoveSubviewYReparentadoB7(t *testing.T) {
	m := cargarContador(t, sandboxTemporal(t), "com.nucleo.contador")
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })

	ventana := m.HLE.Vistas[m.HLE.Ventana]
	etiqueta := etiquetaContador(m)
	var botonObj uint32
	for obj := range m.HLE.Botones {
		botonObj = obj
	}
	ordenInicial := append([]uint32(nil), ventana.Subvistas...)
	if len(ordenInicial) != 3 || ordenInicial[0] != m.HLE.VistaObjeto || ordenInicial[1] != etiqueta.Objeto || ordenInicial[2] != botonObj {
		t.Fatalf("orden inicial de Subvistas = %v (vista=0x%X etiqueta=0x%X boton=0x%X)",
			ordenInicial, m.HLE.VistaObjeto, etiqueta.Objeto, botonObj)
	}

	// Quitar del medio: [vista, etiqueta, botón] -> [vista, botón].
	enviarMensajeHLE(t, m, m.HLE.Ventana, "removeSubview:", etiqueta.Objeto, 0, 0)
	if got := ventana.Subvistas; len(got) != 2 || got[0] != m.HLE.VistaObjeto || got[1] != botonObj {
		t.Fatalf("tras quitar del medio: Subvistas=%v", got)
	}
	if etiqueta.Padre != 0 {
		t.Fatalf("la etiqueta quitada conserva Padre=0x%X", etiqueta.Padre)
	}

	// Reparentar el botón a la vista raíz: sale de la ventana sin obsoleta.
	enviarMensajeHLE(t, m, m.HLE.VistaObjeto, "addSubview:", botonObj, 0, 0)
	if got := ventana.Subvistas; len(got) != 1 || got[0] != m.HLE.VistaObjeto {
		t.Fatalf("tras reparentar, ventana Subvistas=%v", got)
	}
	if got := m.HLE.Vistas[m.HLE.VistaObjeto].Subvistas; len(got) != 1 || got[0] != botonObj {
		t.Fatalf("vista raíz Subvistas tras reparentar=%v", got)
	}
	if m.HLE.Vistas[botonObj].Padre != m.HLE.VistaObjeto {
		t.Fatalf("Padre del botón = 0x%X", m.HLE.Vistas[botonObj].Padre)
	}

	// Oculto efectivo tras reparentar: ocultar la vista raíz bloquea el
	// toque al botón (control negativo) y desocultar lo restaura.
	enviarMensajeHLE(t, m, m.HLE.VistaObjeto, "setHidden:", 1, 0, 0)
	pulsarContador(t, m)
	for i := 0; i < 8; i++ {
		if err := m.Ejecutar(4000); err != nil {
			t.Fatalf("bombeo con raíz oculta: %v", err)
		}
	}
	if got := textoContador(m); got != "0" {
		t.Fatalf("botón reparentado bajo raíz oculta incrementó a %q", got)
	}
	enviarMensajeHLE(t, m, m.HLE.VistaObjeto, "setHidden:", 0, 0, 0)
	pulsarContador(t, m)
	bombearContador(t, m, func() bool { return textoContador(m) == "1" })

	// Quitar el botón de la vista raíz: Padre a 0, sin tocar la ventana.
	enviarMensajeHLE(t, m, m.HLE.VistaObjeto, "removeSubview:", botonObj, 0, 0)
	if m.HLE.Vistas[botonObj].Padre != 0 {
		t.Fatalf("botón quitado conserva Padre=0x%X", m.HLE.Vistas[botonObj].Padre)
	}
	if got := m.HLE.Vistas[m.HLE.VistaObjeto].Subvistas; len(got) != 0 {
		t.Fatalf("vista raíz tras quitar el botón: Subvistas=%v", got)
	}
	t.Logf("arbol B7: ventana=%v", ventana.Subvistas)
}

// TestPintarVentanaOcultaNoPintaNada (B5): con la ventana oculta vía
// setHidden: real, la superficie queda transparente en toda la jerarquía.
func TestPintarVentanaOcultaNoPintaNada(t *testing.T) {
	m := cargarContador(t, sandboxTemporal(t), "com.nucleo.contador")
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })
	enviarMensajeHLE(t, m, m.HLE.Ventana, "setHidden:", 1, 0, 0)
	s := m.HLE.RenderizarVistas()
	if got := s.Pixel(160, 122); got != [4]uint8{} {
		t.Fatalf("botón con ventana oculta pintó %v, esperado transparente", got)
	}
	if got := s.Pixel(5, 5); got != [4]uint8{} {
		t.Fatalf("ventana oculta pintó %v, esperado transparente", got)
	}
	t.Logf("ventana oculta: boton(160,122)=%s ventana(5,5)=%s", hex102(s.Pixel(160, 122)), hex102(s.Pixel(5, 5)))
}

// TestPintarVistasEnBufferDelHost (B5): el punto de consumo de C3,
// PintarVistas2D sobre un buffer ajeno (como e.Framebuffer), recorta y
// respeta el tamaño dado sin tocar fuera.
func TestPintarVistasEnBufferDelHost(t *testing.T) {
	m := cargarHelloConPerfil(t, nil)
	buf := make([]byte, 320*480*4)
	m.HLE.PintarVistas2D(buf, 320, 480)
	s := &Superficie2D{Pixeles: buf, Ancho: 320, Alto: 480}
	// Centro del botón: glifo de la 'l' de "Pulsa" desde B8 (ver B5 test).
	if got := s.Pixel(160, 122); got != ColorTexto2D {
		t.Fatalf("buffer del host: botón = %v, esperado glifo %v", got, ColorTexto2D)
	}
	// Buffer corto o medidas inválidas: no-op sin panic.
	m.HLE.PintarVistas2D(make([]byte, 16), 320, 480)
	m.HLE.PintarVistas2D(buf, 0, 0)
}

// objetoDeClaseB7 devuelve el objeto de la primera vista de esa clase.
func objetoDeClaseB7(t *testing.T, m *Maquina, clase string) uint32 {
	t.Helper()
	for obj, v := range m.HLE.Vistas {
		if v.Clase == clase {
			return obj
		}
	}
	t.Fatalf("sin vista %s en el modelo", clase)
	return 0
}

func contarEnLista(lista []uint32, valor uint32) int {
	n := 0
	for _, v := range lista {
		if v == valor {
			n++
		}
	}
	return n
}

// TestRemoveSubviewPadreFalsoB7 (condición B7): removeSubview: lanzado
// desde un padre que NO es el real no altera ni el Padre del hijo ni la
// Subvistas del padre real, el hijo sigue pintando y la lista del falso
// padre no gana nada.
func TestRemoveSubviewPadreFalsoB7(t *testing.T) {
	m := cargarContador(t, sandboxTemporal(t), "com.nucleo.contador")
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })

	botonObj := objetoDeClaseB7(t, m, "UIButton")
	ventana := m.HLE.Vistas[m.HLE.Ventana]
	subsAntes := append([]uint32(nil), ventana.Subvistas...)
	if m.HLE.Vistas[botonObj].Padre != m.HLE.Ventana {
		t.Fatalf("precondición: Padre del botón = 0x%X, esperado ventana 0x%X", m.HLE.Vistas[botonObj].Padre, m.HLE.Ventana)
	}

	// removeSubview: desde la vista raíz (padre falso para el botón).
	enviarMensajeHLE(t, m, m.HLE.VistaObjeto, "removeSubview:", botonObj, 0, 0)

	if got := m.HLE.Vistas[botonObj].Padre; got != m.HLE.Ventana {
		t.Fatalf("remove desde falso padre cambió Padre a 0x%X", got)
	}
	if got := ventana.Subvistas; len(got) != len(subsAntes) || contarEnLista(got, botonObj) != 1 {
		t.Fatalf("Subvistas del padre real tras remove falso = %v (antes %v)", got, subsAntes)
	}
	if got := m.HLE.Vistas[m.HLE.VistaObjeto].Subvistas; len(got) != 0 {
		t.Fatalf("la lista del falso padre ganó algo: %v", got)
	}
	// Y el hijo sigue pintando en su sitio.
	s := m.HLE.RenderizarVistas()
	bot := buscarPlana(t, m.HLE.InstantaneaVistas(), "UIButton")
	if got := s.Pixel(160, 122); got != ColorVista2D(bot.Clase, bot.Objeto) {
		t.Fatalf("el botón dejó de pintar tras remove falso: %v", got)
	}
	t.Logf("falso-padre: boton(160,122)=%s ventana-subs=%v", hex102(s.Pixel(160, 122)), ventana.Subvistas)
}

// TestReAddSubviewMismoPadreB7 (condición B7): re-añadir la etiqueta a su
// MISMO padre la mueve al final (frente) sin duplicarla; el solape con el
// botón pasa de taparlo a tapar al botón.
func TestReAddSubviewMismoPadreB7(t *testing.T) {
	m := cargarContador(t, sandboxTemporal(t), "com.nucleo.contador")
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })

	etiqueta := etiquetaContador(m)
	botonObj := objetoDeClaseB7(t, m, "UIButton")
	ventana := m.HLE.Vistas[m.HLE.Ventana]
	colorEtiqueta := ColorVista2D("UILabel", etiqueta.Objeto)
	colorBoton := ColorVista2D("UIButton", botonObj)

	// Solapar el botón sobre la etiqueta (setFrame: real, mismo rect).
	const scratch = 0x9500
	m.Memoria.Escribir32(scratch, math.Float32bits(280))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(40))
	enviarMensajeHLE(t, m, botonObj, "setFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	s := m.HLE.RenderizarVistas()
	if got := s.Pixel(40, 30); got != colorBoton {
		t.Fatalf("antes del re-add, la zona común = %v, esperado botón %v (tardío inicial)", got, colorBoton)
	}

	// Re-add de la etiqueta a la ventana: al frente, un solo ejemplar.
	enviarMensajeHLE(t, m, m.HLE.Ventana, "addSubview:", etiqueta.Objeto, 0, 0)
	if len(ventana.Subvistas) != 3 || contarEnLista(ventana.Subvistas, etiqueta.Objeto) != 1 {
		t.Fatalf("tras re-add: Subvistas=%v, esperado 3 con la etiqueta una sola vez", ventana.Subvistas)
	}
	if ultimo := ventana.Subvistas[len(ventana.Subvistas)-1]; ultimo != etiqueta.Objeto {
		t.Fatalf("la etiqueta re-añadida no quedó la última: %v", ventana.Subvistas)
	}
	s = m.HLE.RenderizarVistas()
	t.Logf("re-add: comun(40,30)=%s subs=%v", hex102(s.Pixel(40, 30)), ventana.Subvistas)
	if got := s.Pixel(40, 30); got != colorEtiqueta {
		t.Fatalf("tras re-add, la zona común = %v, esperado etiqueta %v (ahora tardía)", got, colorEtiqueta)
	}
}
