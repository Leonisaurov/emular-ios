package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearTextViewB28 monta una máquina mínima con un UITextView creado
// por despacho real (alloc + initWithFrame: 200×120 en (0,0)) colgado
// de la ventana. Sin initWithFrame el modelo no inventa rect por
// defecto: queda a cero (declarado).
func crearTextViewB28(t *testing.T) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UITextView"
	m.HLE.Clases[0x6003] = "NSString"
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	tvObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(120))
	enviarMensajeHLE(t, m, tvObj, "initWithFrame:", 0, 0, scratch)
	m.HLE.Vistas[tvObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{tvObj}
	return m, tvObj
}

func nsTextoB28(t *testing.T, m *Maquina, texto string, dir uint32) uint32 {
	t.Helper()
	for i := 0; i < len(texto); i++ {
		m.Memoria.Escribir8(dir+uint32(i), texto[i])
	}
	m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
	enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
	return m.Registros.R[0]
}

// TestTextViewDispatchB28: setText:/text con round-trip ida/vuelta
// (texto completo con \n y espacios repetidos guardado verbatim; el
// colapso al pintar es la semántica multilínea de B11) y rect cero
// declarado sin initWithFrame:.
func TestTextViewDispatchB28(t *testing.T) {
	m, tvObj := crearTextViewB28(t)
	vista := m.HLE.Vistas[tvObj]
	if vista.Rect != [4]float32{0, 0, 200, 120} {
		t.Fatalf("initWithFrame: rect = %v, esperado (0,0,200,120)", vista.Rect)
	}
	if vista.NumeroLineas != -1 {
		t.Fatalf("UITextView nace multilínea: NumeroLineas=%d, esperado -1", vista.NumeroLineas)
	}

	const completo = "Hola  mundo\nSegunda linea"
	ns := nsTextoB28(t, m, completo, 0x9200)
	enviarMensajeHLE(t, m, tvObj, "setText:", ns, 0, 0)
	if vista.Texto != completo {
		t.Fatalf("setText: texto guardado = %q, esperado verbatim %q (\n y dobles espacios incluidos)", vista.Texto, completo)
	}
	enviarMensajeHLE(t, m, tvObj, "text", 0, 0, 0)
	if m.Registros.R[0] != ns {
		t.Fatalf("text: devolvió 0x%X, esperado el NSString de setText: 0x%X", m.Registros.R[0], ns)
	}
	if got := m.claveDeObjeto(m.Registros.R[0]); got != completo {
		t.Fatalf("round-trip text: clave = %q, esperado %q", got, completo)
	}
	t.Logf("textview-dispatch: round-trip %q ok", completo)

	// Segunda escritura pisa a la primera (ida/vuelta completa).
	ns2 := nsTextoB28(t, m, "Otra\nvez", 0x9300)
	enviarMensajeHLE(t, m, tvObj, "setText:", ns2, 0, 0)
	enviarMensajeHLE(t, m, tvObj, "text", 0, 0, 0)
	if m.Registros.R[0] != ns2 || vista.Texto != "Otra\nvez" {
		t.Fatalf("segundo setText: puntero=0x%X texto=%q", m.Registros.R[0], vista.Texto)
	}

	// Sin initWithFrame:: rect a cero declarado (nada inventado).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	sinFrame := m.Registros.R[0]
	ns3 := nsTextoB28(t, m, "X", 0x9400)
	enviarMensajeHLE(t, m, sinFrame, "setText:", ns3, 0, 0)
	if r := m.HLE.Vistas[sinFrame].Rect; r != [4]float32{} {
		t.Fatalf("sin initWithFrame: rect = %v, esperado cero declarado", r)
	}
}

// TestPintarTextViewB28: dos líneas con wrap por palabras por el MISMO
// camino que la UILabel multilínea (la clase manda ilimitado aunque
// el snapshot traiga NumeroLineas 0), recorte al rect/viewport y
// texto vacío sin crash ni invenciones.
func TestPintarTextViewB28(t *testing.T) {
	const winObj, tvObj = 0x4014, 0x4500
	mk := func(texto string) JerarquiaVistas {
		return JerarquiaVistas{
			Pantalla:       [4]float32{0, 0, 240, 320},
			Ventana:        winObj,
			VentanaVisible: true,
			Vistas: []VistaPlana{
				{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 240, 320}, Nivel: 0, Subvistas: []uint32{tvObj}},
				// NumeroLineas 0 a propósito: la clase UITextView lo
				// trata como multilínea ilimitado (defecto de B11 sería 1).
				{Objeto: tvObj, Clase: "UITextView", Rect: [4]float32{20, 10, 160, 80}, Padre: winObj, Nivel: 1, Texto: texto},
			},
		}
	}
	j := mk("Hola mundo cruel\nSegunda linea mas larga que corta")
	s := &Superficie2D{Pixeles: make([]byte, 240*320*4), Ancho: 240, Alto: 320}
	PintarJerarquiaEn(s.Pixeles, 240, 320, j)
	tintaEn := func(x0, y0, x1, y1 int) int {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if s.Pixel(x, y) == ColorTexto2D {
					n++
				}
			}
		}
		return n
	}
	tintaArriba := tintaEn(20, 10, 180, 50)
	tintaAbajo := tintaEn(20, 50, 180, 90)
	t.Logf("textview-pintado: tintaArriba=%d tintaAbajo=%d", tintaArriba, tintaAbajo)
	if tintaArriba == 0 {
		t.Fatal("primera línea sin texto pintado")
	}
	if tintaAbajo == 0 {
		t.Fatal("segunda línea (tras \\n y wrap) sin texto pintado")
	}
	// Recorte: fuera del rect (derecha y debajo) no hay tinta suya.
	if n := tintaEn(180, 10, 240, 90); n != 0 {
		t.Fatalf("texto fuera del rect por la derecha: %d píxeles", n)
	}
	if n := tintaEn(20, 90, 180, 200); n != 0 {
		t.Fatalf("texto fuera del rect por abajo: %d píxeles", n)
	}

	// Vacía: sin crash ni texto inventado.
	s2 := &Superficie2D{Pixeles: make([]byte, 240*320*4), Ancho: 240, Alto: 320}
	PintarJerarquiaEn(s2.Pixeles, 240, 320, mk(""))
	for y := 10; y < 90; y++ {
		for x := 20; x < 180; x++ {
			if s2.Pixel(x, y) == ColorTexto2D {
				t.Fatalf("texto inventado con UITextView vacío en (%d,%d)", x, y)
			}
		}
	}
	t.Logf("textview-vacio: sin tinta inventada")
}
