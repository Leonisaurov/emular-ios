package maquina

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// textoViaTextB29 resuelve el getter `text` por _objc_msgSend y
// devuelve (puntero, clave resuelta) para el round-trip de edición.
func textoViaTextB29(t *testing.T, m *Maquina, tvObj uint32) (uint32, string) {
	t.Helper()
	enviarMensajeHLE(t, m, tvObj, "text", 0, 0, 0)
	ptr := m.Registros.R[0]
	return ptr, m.claveDeObjeto(ptr)
}

// TestTextViewEdicionB29: insertText: inserta al final y deleteBackward:
// borra la última runa; `text` refleja ambos por _objc_msgSend (el
// puntero se resincroniza: la clave devuelta es el texto vigente).
// Sin selección/cursor modelados (declarado): inserción siempre al final.
func TestTextViewEdicionB29(t *testing.T) {
	m, tvObj := crearTextViewB28(t)
	vista := m.HLE.Vistas[tvObj]

	ns := nsTextoB28(t, m, "Hola", 0x9200)
	enviarMensajeHLE(t, m, tvObj, "setText:", ns, 0, 0)
	if _, got := textoViaTextB29(t, m, tvObj); got != "Hola" {
		t.Fatalf("setText inicial: text=%q, esperado «Hola»", got)
	}

	// Insertar al final (incluido un salto de línea).
	ins := nsTextoB28(t, m, " mundo\nSegunda", 0x9300)
	enviarMensajeHLE(t, m, tvObj, "insertText:", ins, 0, 0)
	const trasInsertar = "Hola mundo\nSegunda"
	if vista.Texto != trasInsertar {
		t.Fatalf("insertText: modelo=%q, esperado %q", vista.Texto, trasInsertar)
	}
	if _, got := textoViaTextB29(t, m, tvObj); got != trasInsertar {
		t.Fatalf("insertText: text=%q, esperado %q", got, trasInsertar)
	}
	t.Logf("textview-edit: insertar → %q", trasInsertar)

	// Borrar atrás: quita 'a', 'd', 'n' (una runa por llamada).
	for i := 0; i < 3; i++ {
		enviarMensajeHLE(t, m, tvObj, "deleteBackward:", 0, 0, 0)
	}
	const trasBorrar = "Hola mundo\nSegu"
	if vista.Texto != trasBorrar {
		t.Fatalf("deleteBackward ×3: modelo=%q, esperado %q", vista.Texto, trasBorrar)
	}
	if _, got := textoViaTextB29(t, m, tvObj); got != trasBorrar {
		t.Fatalf("deleteBackward ×3: text=%q, esperado %q", got, trasBorrar)
	}
	t.Logf("textview-edit: borrar×3 → %q", trasBorrar)

	// Vaciar borrando de más: sin crash, texto vacío y clave vacía.
	for i := 0; i < 25; i++ {
		enviarMensajeHLE(t, m, tvObj, "deleteBackward:", 0, 0, 0)
	}
	if vista.Texto != "" {
		t.Fatalf("vaciar: modelo=%q, esperado vacío", vista.Texto)
	}
	if _, got := textoViaTextB29(t, m, tvObj); got != "" {
		t.Fatalf("vaciar: text=%q, esperado vacío", got)
	}

	// Fuera de UITextView: insertText: se ignora (Diag) y no muta.
	m.HLE.Clases[0x6001] = "UILabel"
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	etiqueta := m.Registros.R[0]
	nsL := nsTextoB28(t, m, "Etiqueta", 0x9400)
	enviarMensajeHLE(t, m, etiqueta, "setText:", nsL, 0, 0)
	insL := nsTextoB28(t, m, "!", 0x9500)
	enviarMensajeHLE(t, m, etiqueta, "insertText:", insL, 0, 0)
	if got := m.HLE.Vistas[etiqueta].Texto; got != "Etiqueta" {
		t.Fatalf("insertText en UILabel mutó el texto: %q", got)
	}
	// deleteBackward: en UILabel tampoco muta (condición 2a).
	enviarMensajeHLE(t, m, etiqueta, "deleteBackward:", 0, 0, 0)
	if got := m.HLE.Vistas[etiqueta].Texto; got != "Etiqueta" {
		t.Fatalf("deleteBackward en UILabel mutó el texto: %q", got)
	}
}

// TestTextViewClaseTardiaB29: la esquina de obtenerVista queda cerrada
// en general — al fijar Clase="UITextView" tras crear la vista con la
// clase vacía, NumeroLineas pasa a -1 (el pintado ya era multilínea
// por el override de clase; ahora el modelo también lo dice) — y la
// vía normal alloc-sin-init nace ya en -1.
func TestTextViewClaseTardiaB29(t *testing.T) {
	m, _ := crearTextViewB28(t)

	// Vía normal: alloc sin initWithFrame: (setText crea la VistaUI).
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	normal := m.Registros.R[0]
	ns := nsTextoB28(t, m, "Normal", 0x9200)
	enviarMensajeHLE(t, m, normal, "setText:", ns, 0, 0)
	vNormal := m.HLE.Vistas[normal]
	if vNormal.Clase != "UITextView" || vNormal.NumeroLineas != -1 {
		t.Fatalf("vía normal: clase=%q lineas=%d, esperado UITextView/-1", vNormal.Clase, vNormal.NumeroLineas)
	}

	// Vía clase tardía: VistaUI preexistente con Clase vacía (como
	// crearía un mensaje sobre un receptor aún sin clase registrada)
	// que se rellena al despachar con la instancia ya etiquetada.
	const tardia = 0x4600
	m.HLE.Instancias[tardia] = "UITextView"
	m.HLE.Vistas[tardia] = &VistaUI{Objeto: tardia, Clase: "", NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
	ns2 := nsTextoB28(t, m, "Tarde", 0x9300)
	enviarMensajeHLE(t, m, tardia, "setText:", ns2, 0, 0)
	vTardia := m.HLE.Vistas[tardia]
	if vTardia.Clase != "UITextView" {
		t.Fatalf("clase tardía: clase=%q, esperado UITextView", vTardia.Clase)
	}
	if vTardia.NumeroLineas != -1 {
		t.Fatalf("clase tardía: NumeroLineas=%d, esperado -1 al fijar la clase", vTardia.NumeroLineas)
	}
	if vTardia.Texto != "Tarde" {
		t.Fatalf("clase tardía: texto=%q", vTardia.Texto)
	}
	t.Logf("textview-clase-tardia: normal=-1 tardia=-1")
}

// TestPintarTextViewEditadoB29: tras editar por despacho, el pintado
// multilínea (mismo camino de B28) refleja la inserción (segunda
// línea con tinta) y el borrado (menos tinta), vía RenderizarVistas.
func TestPintarTextViewEditadoB29(t *testing.T) {
	m, tvObj := crearTextViewB28(t)
	tintaTotal := func(s *Superficie2D, x0, y0, x1, y1 int) int {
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

	ns := nsTextoB28(t, m, "Hola", 0x9200)
	enviarMensajeHLE(t, m, tvObj, "setText:", ns, 0, 0)
	s0 := m.HLE.RenderizarVistas()
	c0 := tintaTotal(s0, 0, 0, 200, 120)
	if c0 == 0 {
		t.Fatal("tras setText «Hola»: sin tinta pintada")
	}

	ins := nsTextoB28(t, m, " mundo\nSegunda linea mas", 0x9300)
	enviarMensajeHLE(t, m, tvObj, "insertText:", ins, 0, 0)
	s1 := m.HLE.RenderizarVistas()
	c1 := tintaTotal(s1, 0, 0, 200, 120)
	c1Abajo := tintaTotal(s1, 0, 60, 200, 120)
	t.Logf("textview-edit-pintado: tras insertar total=%d abajo=%d (antes=%d)", c1, c1Abajo, c0)
	if c1 <= c0 {
		t.Fatalf("tras insertar: tinta=%d, esperado más que los %d de «Hola»", c1, c0)
	}
	if c1Abajo == 0 {
		t.Fatal("tras insertar: la segunda línea no pinta en la mitad baja")
	}

	for i := 0; i < 3; i++ {
		enviarMensajeHLE(t, m, tvObj, "deleteBackward:", 0, 0, 0)
	}
	s2 := m.HLE.RenderizarVistas()
	c2 := tintaTotal(s2, 0, 0, 200, 120)
	t.Logf("textview-edit-pintado: tras borrar×3 total=%d (antes=%d)", c2, c1)
	if c2 >= c1 {
		t.Fatalf("tras borrar: tinta=%d, esperado menos que los %d previos", c2, c1)
	}
}

// TestTextViewRunasMultibyteB29 (condición 2b): borrar quita la runa
// multibyte ENTERA (emoji de 4 B, luego «é» de 2 B), sin bytes
// inválidos ni en el modelo ni en lo que devuelve `text`.
func TestTextViewRunasMultibyteB29(t *testing.T) {
	m, tvObj := crearTextViewB28(t)
	vista := m.HLE.Vistas[tvObj]
	ns := nsTextoB28(t, m, "Café😀", 0x9200)
	enviarMensajeHLE(t, m, tvObj, "setText:", ns, 0, 0)
	if vista.Texto != "Café😀" {
		t.Fatalf("setText multibyte: modelo=%q", vista.Texto)
	}

	enviarMensajeHLE(t, m, tvObj, "deleteBackward:", 0, 0, 0)
	if vista.Texto != "Café" {
		t.Fatalf("borrar emoji: modelo=%q, esperado «Café» entero", vista.Texto)
	}
	if !utf8.ValidString(vista.Texto) {
		t.Fatalf("borrar emoji: modelo con UTF-8 inválido %q", vista.Texto)
	}
	if _, got := textoViaTextB29(t, m, tvObj); got != "Café" || !utf8.ValidString(got) {
		t.Fatalf("borrar emoji: text=%q, esperado «Café» válido", got)
	}

	enviarMensajeHLE(t, m, tvObj, "deleteBackward:", 0, 0, 0)
	if vista.Texto != "Caf" {
		t.Fatalf("borrar «é»: modelo=%q, esperado «Caf»", vista.Texto)
	}
	if _, got := textoViaTextB29(t, m, tvObj); got != "Caf" || !utf8.ValidString(got) {
		t.Fatalf("borrar «é»: text=%q, esperado «Caf» válido", got)
	}
	t.Logf("textview-runas: emoji y «é» borrados enteros, UTF-8 válido")
}

// TestTextViewLargoB29 (condición 1, vía b): texto de >240 B tras
// editar — el round-trip `text` coincide con el modelo sin tope de
// buffer ni corte de runa (el argumento llega como cadena C porque
// stringWithUTF8String: copia ≤64 B por su propio contrato previo).
func TestTextViewLargoB29(t *testing.T) {
	m, tvObj := crearTextViewB28(t)
	vista := m.HLE.Vistas[tvObj]
	ns := nsTextoB28(t, m, "Hola", 0x9200)
	enviarMensajeHLE(t, m, tvObj, "setText:", ns, 0, 0)

	inserto := strings.Repeat("a", 300) + "á"
	const dirC = 0x9800
	for i := 0; i < len(inserto); i++ {
		m.Memoria.Escribir8(dirC+uint32(i), inserto[i])
	}
	m.Memoria.Escribir8(dirC+uint32(len(inserto)), 0)
	enviarMensajeHLE(t, m, tvObj, "insertText:", dirC, 0, 0)

	esperado := "Hola" + strings.Repeat("a", 300) + "á"
	if vista.Texto != esperado {
		t.Fatalf("insertar >240 B: modelo len=%d, esperado %d", len(vista.Texto), len(esperado))
	}
	ptr, got := textoViaTextB29(t, m, tvObj)
	if got != esperado {
		t.Fatalf("insertar >240 B: text diverge del modelo (len clave=%d, modelo=%d)", len(got), len(esperado))
	}
	if got2 := m.TextoHLE(ptr); got2 != esperado {
		t.Fatalf("insertar >240 B: lector NSKE len=%d, esperado %d", len(got2), len(esperado))
	}
	t.Logf("textview-largo: %d B round-trip completo", len(esperado))

	// Borrar la «á» final (2 B): queda el texto largo íntegro y válido.
	enviarMensajeHLE(t, m, tvObj, "deleteBackward:", 0, 0, 0)
	esperado2 := "Hola" + strings.Repeat("a", 300)
	if vista.Texto != esperado2 || !utf8.ValidString(vista.Texto) {
		t.Fatalf("borrar «á» final: modelo len=%d válido=%v", len(vista.Texto), utf8.ValidString(vista.Texto))
	}
	if _, got := textoViaTextB29(t, m, tvObj); got != esperado2 {
		t.Fatalf("borrar «á» final: text len=%d, esperado %d", len(got), len(esperado2))
	}
	t.Logf("textview-largo: borrar «á» final deja %d B válidos", len(esperado2))
}
