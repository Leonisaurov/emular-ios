package maquina

import (
	"math"
	"testing"

	"nucleo/loader"
)

// crearTextFieldB31 monta por dispatch real un UITextField
// (20,20,200,32) vía alloc + initWithFrame: (handler genérico).
// Sin frame el rect queda a cero (declarado, como en B28).
func crearTextFieldB31(t *testing.T) (*Maquina, uint32) {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Clases[0x6000] = "UITextField"
	m.HLE.Clases[0x6003] = "NSString"
	const winObj = 0x8000
	m.HLE.Vistas[winObj] = &VistaUI{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	m.HLE.Ventana, m.HLE.VentanaVisible = winObj, true

	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	campoObj := m.Registros.R[0]
	const scratch = 0x9100
	m.Memoria.Escribir32(scratch, math.Float32bits(200))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(32))
	enviarMensajeHLE(t, m, campoObj, "initWithFrame:", math.Float32bits(20), math.Float32bits(20), scratch)
	m.HLE.Vistas[campoObj].Padre = winObj
	m.HLE.Vistas[winObj].Subvistas = []uint32{campoObj}
	return m, campoObj
}

// igualesEnRectB31 compara dos superficies píxel a píxel en un rect.
func igualesEnRectB31(a, b *Superficie2D, x0, y0, x1, y1 int) bool {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if a.Pixel(x, y) != b.Pixel(x, y) {
				return false
			}
		}
	}
	return true
}

// TestTextFieldSaltoLineaB31: este campo es de UNA línea — el
// almacenamiento conserva el texto completo verbatim (con \n) pero
// el pintado muestra sólo la PRIMERA línea (segmentos[:1] del helper
// compartido de B11), también enmascarando en secure (los • cuentan
// las runas de la primera línea, no las del texto completo).
func TestTextFieldSaltoLineaB31(t *testing.T) {
	// Sin secure: "Hola\nSegunda" pinta EXACTAMENTE como "Hola".
	mA, campoA := crearTextFieldB31(t)
	nsA := nsTextoB28(t, mA, "Hola\nSegunda", 0x9200)
	enviarMensajeHLE(t, mA, campoA, "setText:", nsA, 0, 0)
	if got := mA.HLE.Vistas[campoA].Texto; got != "Hola\nSegunda" {
		t.Fatalf("almacenamiento: %q, esperado verbatim con \\n", got)
	}
	mB, campoB := crearTextFieldB31(t)
	nsB := nsTextoB28(t, mB, "Hola", 0x9200)
	enviarMensajeHLE(t, mB, campoB, "setText:", nsB, 0, 0)
	if !igualesEnRectB31(mA.HLE.RenderizarVistas(), mB.HLE.RenderizarVistas(), 20, 20, 220, 52) {
		t.Fatal("sin secure: \"Hola\\nSegunda\" no pinta como \"Hola\" (primera línea)")
	}

	// Con secure: "ab\ncdef" pinta EXACTAMENTE como "ab" enmascarado
	// (2 puntos, no 7): la máscara cuenta sólo la primera línea.
	mC, campoC := crearTextFieldB31(t)
	nsC := nsTextoB28(t, mC, "ab\ncdef", 0x9200)
	enviarMensajeHLE(t, mC, campoC, "setText:", nsC, 0, 0)
	enviarMensajeHLE(t, mC, campoC, "setSecureTextEntry:", 1, 0, 0)
	mD, campoD := crearTextFieldB31(t)
	nsD := nsTextoB28(t, mD, "ab", 0x9200)
	enviarMensajeHLE(t, mD, campoD, "setText:", nsD, 0, 0)
	enviarMensajeHLE(t, mD, campoD, "setSecureTextEntry:", 1, 0, 0)
	if !igualesEnRectB31(mC.HLE.RenderizarVistas(), mD.HLE.RenderizarVistas(), 20, 20, 220, 52) {
		t.Fatal("secure con \\n: no enmascara contando sólo la primera línea")
	}
	t.Logf("textfield-salto-linea: primera linea manda, tambien enmascarando")
}

// TestTextFieldDispatchB31: alloc/initWithFrame: por el handler
// genérico (sin frame: rect cero declarado), setText:/text con el
// mismo round-trip verbatim de B28, y secureTextEntry set/get
// (getter de la API real junto al isSecureTextEntry de B12).
func TestTextFieldDispatchB31(t *testing.T) {
	m, campoObj := crearTextFieldB31(t)
	vista := m.HLE.Vistas[campoObj]
	if vista.Rect != [4]float32{20, 20, 200, 32} {
		t.Fatalf("initWithFrame: rect = %v, esperado (20,20,200,32)", vista.Rect)
	}

	const completo = "Hola  mundo\nSegunda"
	ns := nsTextoB28(t, m, completo, 0x9200)
	enviarMensajeHLE(t, m, campoObj, "setText:", ns, 0, 0)
	if vista.Texto != completo {
		t.Fatalf("setText: modelo = %q, esperado verbatim %q", vista.Texto, completo)
	}
	enviarMensajeHLE(t, m, campoObj, "text", 0, 0, 0)
	if m.Registros.R[0] != ns || m.claveDeObjeto(m.Registros.R[0]) != completo {
		t.Fatalf("text: puntero=0x%X clave=%q", m.Registros.R[0], m.claveDeObjeto(m.Registros.R[0]))
	}

	// secureTextEntry: 0 inicial; activar con setSecureTextEntry: 1
	// se lee por ambos getters; apagar vuelve a 0 por ambos.
	enviarMensajeHLE(t, m, campoObj, "secureTextEntry", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("secureTextEntry inicial = %d, esperado 0", m.Registros.R[0])
	}
	enviarMensajeHLE(t, m, campoObj, "setSecureTextEntry:", 1, 0, 0)
	for _, sel := range []string{"secureTextEntry", "isSecureTextEntry"} {
		enviarMensajeHLE(t, m, campoObj, sel, 0, 0, 0)
		if m.Registros.R[0] != 1 {
			t.Fatalf("%s tras activar = %d, esperado 1", sel, m.Registros.R[0])
		}
	}
	enviarMensajeHLE(t, m, campoObj, "setSecureTextEntry:", 0, 0, 0)
	enviarMensajeHLE(t, m, campoObj, "secureTextEntry", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("secureTextEntry tras apagar = %d, esperado 0", m.Registros.R[0])
	}

	// Sin initWithFrame:: rect a cero declarado (nada inventado).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	sinFrame := m.Registros.R[0]
	ns2 := nsTextoB28(t, m, "X", 0x9300)
	enviarMensajeHLE(t, m, sinFrame, "setText:", ns2, 0, 0)
	if r := m.HLE.Vistas[sinFrame].Rect; r != [4]float32{} {
		t.Fatalf("sin initWithFrame: rect = %v, esperado cero declarado", r)
	}
	t.Logf("textfield-dispatch: round-trip verbatim y secure set/get ok")
}

// TestTextFieldSecurePintadoB31: con secure el pintado enmascara con
// • por carácter (ningún glifo del texto real: el render coincide con
// el de los propios •) SIN mutar el modelo — `text` sigue devolviendo
// el texto íntegro tras enmascarar, y al apagar secure el pintado
// vuelve al texto real píxel a píxel.
func TestTextFieldSecurePintadoB31(t *testing.T) {
	m, campoObj := crearTextFieldB31(t)
	ns := nsTextoB28(t, m, "Secreto", 0x9200)
	enviarMensajeHLE(t, m, campoObj, "setText:", ns, 0, 0)
	sPlain := m.HLE.RenderizarVistas()

	enviarMensajeHLE(t, m, campoObj, "setSecureTextEntry:", 1, 0, 0)
	// El modelo y `text` conservan el texto real tras activar secure.
	enviarMensajeHLE(t, m, campoObj, "text", 0, 0, 0)
	if m.Registros.R[0] != ns || m.claveDeObjeto(m.Registros.R[0]) != "Secreto" {
		t.Fatalf("secure mutó el modelo: clave=%q", m.claveDeObjeto(m.Registros.R[0]))
	}
	sSecure := m.HLE.RenderizarVistas()
	if igualesEnRectB31(sSecure, sPlain, 20, 20, 220, 52) {
		t.Fatal("secure pinta igual que el texto real (sin enmascarar)")
	}

	// El render enmascarado coincide con pintar los propios •×7.
	m2, campo2 := crearTextFieldB31(t)
	ns2 := nsTextoB28(t, m2, "•••••••", 0x9200)
	enviarMensajeHLE(t, m2, campo2, "setText:", ns2, 0, 0)
	if !igualesEnRectB31(sSecure, m2.HLE.RenderizarVistas(), 20, 20, 220, 52) {
		t.Fatal("secure no pinta • por carácter del texto real")
	}
	t.Logf("textfield-secure: •×7 sin mutar el modelo (text sigue «Secreto»)")

	// Al apagar secure, el pintado vuelve al texto real idéntico.
	enviarMensajeHLE(t, m, campoObj, "setSecureTextEntry:", 0, 0, 0)
	if !igualesEnRectB31(m.HLE.RenderizarVistas(), sPlain, 20, 20, 220, 52) {
		t.Fatal("al apagar secure el pintado no restauró el texto real")
	}
}

// TestTextFieldEdicionB31: insertText:/deleteBackward: al final sobre
// el texto del campo (guarda generalizada de B29 a UITextField),
// con `text` reflejando ambos por _objc_msgSend. Sin cursor ni
// selección modelados (declarado): inserción siempre al final.
func TestTextFieldEdicionB31(t *testing.T) {
	m, campoObj := crearTextFieldB31(t)
	vista := m.HLE.Vistas[campoObj]
	ns := nsTextoB28(t, m, "Hola", 0x9200)
	enviarMensajeHLE(t, m, campoObj, "setText:", ns, 0, 0)

	ins := nsTextoB28(t, m, "!", 0x9300)
	enviarMensajeHLE(t, m, campoObj, "insertText:", ins, 0, 0)
	if vista.Texto != "Hola!" {
		t.Fatalf("insertText en campo: modelo=%q, esperado «Hola!»", vista.Texto)
	}
	if _, got := textoViaTextB29(t, m, campoObj); got != "Hola!" {
		t.Fatalf("insertText en campo: text=%q, esperado «Hola!»", got)
	}

	enviarMensajeHLE(t, m, campoObj, "deleteBackward:", 0, 0, 0)
	if vista.Texto != "Hola" {
		t.Fatalf("deleteBackward en campo: modelo=%q, esperado «Hola»", vista.Texto)
	}
	if _, got := textoViaTextB29(t, m, campoObj); got != "Hola" {
		t.Fatalf("deleteBackward en campo: text=%q, esperado «Hola»", got)
	}
	t.Logf("textfield-edicion: insertar/borrar al final con text coherente")
}
