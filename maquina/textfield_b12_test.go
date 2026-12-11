package maquina

import (
	"testing"

	"nucleo/loader"
)

// TestTextFieldDispatchB12: despacho real vía _objc_msgSend sobre una
// instancia del modelo: alloc, setText:/text, setPlaceholder:/
// placeholder, setSecureTextEntry:/isSecureTextEntry. Secure no cambia
// el valor guardado, sólo la pintura.
func TestTextFieldDispatchB12(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.Clases[0x6000] = "UITextField"
	m.HLE.Clases[0x6001] = "NSString"

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	campo := m.Registros.R[0]
	if campo == 0 || m.HLE.Instancias[campo] != "UITextField" {
		t.Fatalf("alloc UITextField = 0x%X clase=%q", campo, m.HLE.Instancias[campo])
	}
	enviarMensajeHLE(t, m, campo, "initWithFrame:", 0, 0, 0)

	nsDe := func(texto string) uint32 {
		// Cadena C en scratch propio (direccionCadena reutiliza la misma
		// dirección para el selector y lo pisaría).
		const dir = 0x9000
		for i := 0; i < len(texto); i++ {
			m.Memoria.Escribir8(dir+uint32(i), texto[i])
		}
		m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
		enviarMensajeHLE(t, m, 0x6001, "stringWithUTF8String:", dir, 0, 0)
		return m.Registros.R[0]
	}

	nsTexto := nsDe("secreto")
	enviarMensajeHLE(t, m, campo, "setText:", nsTexto, 0, 0)
	vista := m.HLE.Vistas[campo]
	if vista == nil || vista.Texto != "secreto" {
		t.Fatalf("setText: guardó %q (vista=%+v)", vista.Texto, vista)
	}
	enviarMensajeHLE(t, m, campo, "text", 0, 0, 0)
	if m.Registros.R[0] != nsTexto {
		t.Fatalf("getter text = 0x%X, esperado 0x%X", m.Registros.R[0], nsTexto)
	}

	nsPlaceholder := nsDe("Clave")
	enviarMensajeHLE(t, m, campo, "setPlaceholder:", nsPlaceholder, 0, 0)
	if vista.Placeholder != "Clave" {
		t.Fatalf("setPlaceholder: guardó %q", vista.Placeholder)
	}
	enviarMensajeHLE(t, m, campo, "placeholder", 0, 0, 0)
	if m.Registros.R[0] != nsPlaceholder {
		t.Fatalf("getter placeholder = 0x%X, esperado 0x%X", m.Registros.R[0], nsPlaceholder)
	}

	enviarMensajeHLE(t, m, campo, "isSecureTextEntry", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("isSecureTextEntry inicial = %d, esperado 0", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, campo, "setSecureTextEntry:", 1, 0, 0)
	if !vista.Secure || vista.Texto != "secreto" {
		t.Fatalf("secure cambió el valor: Secure=%v Texto=%q", vista.Secure, vista.Texto)
	}
	enviarMensajeHLE(t, m, campo, "isSecureTextEntry", 0, 0, 0)
	if m.Registros.R[0] != 1 {
		t.Fatalf("isSecureTextEntry tras activar = %d, esperado 1", m.Registros.R[0])
	}
	plana := buscarPlana(t, m.HLE.InstantaneaVistas(), "UITextField")
	if plana.Placeholder != "Clave" || !plana.Secure || plana.Texto != "secreto" {
		t.Fatalf("contrato del campo = %+v", plana)
	}
}

// pintarCampoB12 pinta un UITextField manual en un buffer de 200x100.
func pintarCampoB12(rect [4]float32, texto, placeholder string, secure bool) *Superficie2D {
	const winObj, campoObj = 0x4014, 0x4100
	j := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 200, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 200, 100}, Nivel: 0, Subvistas: []uint32{campoObj}},
			{Objeto: campoObj, Clase: "UITextField", Rect: rect, Padre: winObj, Nivel: 1, Texto: texto, Placeholder: placeholder, Secure: secure},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 200*100*4), Ancho: 200, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 200, 100, j)
	return s
}

const campoObjB12 = 0x4100

func fondoCampoB12() [4]uint8 { return ColorVista2D("UITextField", campoObjB12) }

// TestPintarTextFieldSecureB12: con texto y secure activo se pintan
// puntos (•), no las letras; el cursor va tras los puntos.
func TestPintarTextFieldSecureB12(t *testing.T) {
	s := pintarCampoB12([4]float32{10, 10, 200, 40}, "secreto", "Clave", true)
	// Inicio (14,23), escala 2: punto central del primer '•' en (18,29).
	if got := s.Pixel(18, 29); got != ColorTexto2D {
		t.Fatalf("punto secure (18,29) = %v, esperado texto %v", got, ColorTexto2D)
	}
	if got := s.Pixel(30, 29); got != ColorTexto2D {
		t.Fatalf("segundo punto (30,29) = %v, esperado texto", got)
	}
	// Conteo completo: "secreto" son 7 caracteres — el 7.º punto está
	// en (90,29) y el 8.º (donde iría) es fondo del campo.
	if got := s.Pixel(90, 29); got != ColorTexto2D {
		t.Fatalf("séptimo punto (90,29) = %v, esperado texto", got)
	}
	if got := s.Pixel(102, 29); got != fondoCampoB12() {
		t.Fatalf("octavo punto ausente (102,29) = %v, esperado fondo %v", got, fondoCampoB12())
	}
	// Donde iría la tinta de la 's' real (fila 2, col 1) hay fondo: no hay letras.
	if got := s.Pixel(16, 27); got != fondoCampoB12() {
		t.Fatalf("(16,27) seguro debería ser fondo, es %v", got)
	}
	// Cursor tras los 7 puntos: finX=14+82=96, cursor en x=98..99, y desde 23.
	if got := s.Pixel(98, 25); got != ColorTexto2D {
		t.Fatalf("cursor tras puntos (98,25) = %v, esperado texto", got)
	}
	t.Logf("secure: punto(18,29)=%s fondo-letra(16,27)=%s cursor(98,25)=%s",
		hex102(s.Pixel(18, 29)), hex102(s.Pixel(16, 27)), hex102(s.Pixel(98, 25)))
}

// TestPintarTextFieldPlaceholderB12: sin texto se pinta el placeholder
// (también en seguro) y no hay cursor; con texto plano se pinta el
// texto y el cursor va tras él.
func TestPintarTextFieldPlaceholderB12(t *testing.T) {
	sVacio := pintarCampoB12([4]float32{10, 10, 200, 40}, "", "Clave", true)
	// 'C' del placeholder: fila 0 col 1 en (16,23).
	if got := sVacio.Pixel(16, 23); got != ColorTexto2D {
		t.Fatalf("placeholder C (16,23) = %v, esperado texto", got)
	}
	// Sin cursor con placeholder: donde iría tras "Clave" (x=74) hay fondo.
	if got := sVacio.Pixel(74, 25); got != fondoCampoB12() {
		t.Fatalf("cursor con placeholder en (74,25) = %v, esperado fondo (sin cursor declarado)", got)
	}

	sTexto := pintarCampoB12([4]float32{10, 10, 200, 40}, "secreto", "Clave", false)
	// 's' real: fila 2 col 1 en (16,27) con tinta (en seguro era fondo).
	if got := sTexto.Pixel(16, 27); got != ColorTexto2D {
		t.Fatalf("s sin seguro (16,27) = %v, esperado texto", got)
	}
	// El placeholder desaparece con texto: la 'C' de "Clave" (16,23)
	// pasa a fondo (la 's' real tiene la fila 0 vacía ahí).
	if got := sTexto.Pixel(16, 23); got != fondoCampoB12() {
		t.Fatalf("placeholder con texto en (16,23) = %v, esperado fondo %v", got, fondoCampoB12())
	}
	// Cursor tras "secreto" (finX=96): (98,25) con tinta.
	if got := sTexto.Pixel(98, 25); got != ColorTexto2D {
		t.Fatalf("cursor tras texto (98,25) = %v, esperado texto", got)
	}
	t.Logf("placeholder/plano: C(16,23)=%s cursor-ausente(74,25)=%s s(16,27)=%s cursor(98,25)=%s",
		hex102(sVacio.Pixel(16, 23)), hex102(sVacio.Pixel(74, 25)), hex102(sTexto.Pixel(16, 27)), hex102(sTexto.Pixel(98, 25)))
}

// TestPintarCursorRecorteB12 (condición 3): con el campo estrecho el
// cursor se recorta al rect —fuera del rect no pinta nada, y si su
// posición cae entera fuera no se pinta— sin píxeles de texto fuera.
func TestPintarCursorRecorteB12(t *testing.T) {
	// "secreto" a escala 2 acaba en finX=96 (rect desde x=10):
	// - ancho 88 (borde en x=98): el cursor (x=98..99) cae ENTERO fuera.
	colorVentana := ColorVista2D("UIWindow", 0x4014)
	sFuera := pintarCampoB12([4]float32{10, 10, 88, 40}, "secreto", "", false)
	// x=98 ya es fuera del campo (borde exclusivo): manda la ventana.
	if got := sFuera.Pixel(98, 25); got != colorVentana {
		t.Fatalf("cursor fuera del rect en (98,25) = %v, esperado ventana %v (sin cursor)", got, colorVentana)
	}
	// - ancho 89 (borde en x=99): sólo cabe la primera columna (98).
	sParcial := pintarCampoB12([4]float32{10, 10, 89, 40}, "secreto", "", false)
	if got := sParcial.Pixel(98, 25); got != ColorTexto2D {
		t.Fatalf("cursor parcial (98,25) = %v, esperado texto", got)
	}
	if got := sParcial.Pixel(99, 25); got != colorVentana {
		t.Fatalf("cursor recortado en el borde (99,25) = %v, esperado ventana %v", got, colorVentana)
	}
	// En ambos: ningún píxel de tinta fuera del rect del campo.
	for nombre, s := range map[string]*Superficie2D{"fuera": sFuera, "parcial": sParcial} {
		anchoRect := float32(88)
		if nombre == "parcial" {
			anchoRect = 89
		}
		for y := 0; y < s.Alto; y++ {
			for x := 0; x < s.Ancho; x++ {
				if s.Pixel(x, y) == ColorTexto2D &&
					(float32(x) < 10 || float32(x) >= 10+anchoRect || float32(y) < 10 || float32(y) >= 50) {
					t.Fatalf("%s: tinta fuera del rect en (%d,%d)", nombre, x, y)
				}
			}
		}
	}
	t.Logf("cursor-recorte: fuera(98,25)=%s parcial(98,25)=%s borde(99,25)=%s",
		hex102(sFuera.Pixel(98, 25)), hex102(sParcial.Pixel(98, 25)), hex102(sParcial.Pixel(99, 25)))
}
