package loader

import (
	"errors"
	"os"
	"strings"
	"testing"

	"nucleo/core"
)

// demoValida es una demo completa en una sola línea para derivar variantes
// defectuosas mediante sustitución de fragmentos.
const demoValida = `{"id":"com.nucleo.demo","bundle":"Demo.app","version":"1.0","entry":"0x8000","segments":[{"addr":"0x8000","data":"0102"}],"simbolos":{"s":"0x8000"}}`

// TestDemoJSONClasesB34: el campo opcional «clases» (B34) puebla
// ObjCClases dirección→nombre; sin el campo queda nil (retrocompatible).
func TestDemoJSONClasesB34(t *testing.T) {
	img := cargarTexto(t, `{"id":"com.nucleo.demo","bundle":"Demo.app","version":"1.0","entry":"0x8000","segments":[{"addr":"0x8000","data":"0102"}],"simbolos":{"s":"0x8000"},"clases":{"0x5000":"UIButton","0x5004":"UISlider"},"metodos":{"DelegadoAlerta":{"cancelar:":"0x7600","aceptar:":"0x7610"}}}`)
	if img.ObjCClases[0x5000] != "UIButton" || img.ObjCClases[0x5004] != "UISlider" {
		t.Fatalf("ObjCClases = %+v", img.ObjCClases)
	}
	if img.ObjCMetodos["DelegadoAlerta"]["cancelar:"] != 0x7600 || img.ObjCMetodos["DelegadoAlerta"]["aceptar:"] != 0x7610 {
		t.Fatalf("ObjCMetodos = %+v", img.ObjCMetodos)
	}
	sinClases := cargarTexto(t, demoValida)
	if sinClases.ObjCClases != nil {
		t.Fatalf("sin campo clases: ObjCClases = %+v, esperado nil", sinClases.ObjCClases)
	}
	if sinClases.ObjCMetodos != nil {
		t.Fatalf("sin campo metodos: ObjCMetodos = %+v, esperado nil", sinClases.ObjCMetodos)
	}
	if _, err := (&Cargador{}).Cargar([]byte(`{"id":"com.nucleo.demo","bundle":"Demo.app","version":"1.0","entry":"0x8000","segments":[{"addr":"0x8000","data":"0102"}],"simbolos":{"s":"0x8000"},"clases":{"xyz":"UIButton"}}`)); err == nil {
		t.Fatal("clases con dirección no hex no devolvió error")
	}
	// IMP malformado (no-hex) ⇒ error.
	if _, err := (&Cargador{}).Cargar([]byte(`{"id":"com.nucleo.demo","bundle":"Demo.app","version":"1.0","entry":"0x8000","segments":[{"addr":"0x8000","data":"0102"}],"simbolos":{"s":"0x8000"},"metodos":{"DelegadoAlerta":{"cancelar:":"xyz"}}}`)); err == nil {
		t.Fatal("metodos con IMP no hex no devolvió error")
	}
	// Clase vacía o selector vacío en metodos ⇒ error (espejo de clases).
	for _, doc := range []string{
		`{"id":"com.nucleo.demo","bundle":"Demo.app","version":"1.0","entry":"0x8000","segments":[{"addr":"0x8000","data":"0102"}],"simbolos":{"s":"0x8000"},"metodos":{"":{"cancelar:":"0x7600"}}}`,
		`{"id":"com.nucleo.demo","bundle":"Demo.app","version":"1.0","entry":"0x8000","segments":[{"addr":"0x8000","data":"0102"}],"simbolos":{"s":"0x8000"},"metodos":{"DelegadoAlerta":{"":"0x7600"}}}`,
	} {
		if _, err := (&Cargador{}).Cargar([]byte(doc)); err == nil {
			t.Fatalf("metodos con clase/selector vacío no devolvió error: %s", doc)
		}
	}
}

func cargarTexto(t *testing.T, texto string) *Imagen {
	t.Helper()
	img, err := (&Cargador{}).Cargar([]byte(texto))
	if err != nil {
		t.Fatalf("Cargar(%q) devolvió error: %v", texto, err)
	}
	return img
}

func leerDemoMinima(t *testing.T) []byte {
	t.Helper()
	datos, err := os.ReadFile("../testdata/demo_minima.json")
	if err != nil {
		t.Fatalf("no se pudo leer testdata/demo_minima.json: %v", err)
	}
	return datos
}

func TestCargarDemoMinima(t *testing.T) {
	img, err := (&Cargador{}).Cargar(leerDemoMinima(t))
	if err != nil {
		t.Fatalf("Cargar(demo mínima) devolvió error: %v", err)
	}
	if img.Entrada != 0x8000 {
		t.Errorf("Entrada = 0x%X, quiere 0x8000", img.Entrada)
	}
	if len(img.Segmentos) != 2 {
		t.Fatalf("len(Segmentos) = %d, quiere 2", len(img.Segmentos))
	}
	codigo, ok := img.Segmentos[0x8000]
	if !ok {
		t.Fatal("falta el segmento en 0x8000")
	}
	if string(codigo) != string([]byte{0x01, 0x02, 0x03, 0x04}) {
		t.Errorf("segmento 0x8000 = % X, quiere 01 02 03 04", codigo)
	}
	datosSegmento, ok := img.Segmentos[0x9000]
	if !ok {
		t.Fatal("falta el segmento en 0x9000")
	}
	if string(datosSegmento) != string([]byte{0xaa, 0xbb, 0xcc}) {
		t.Errorf("segmento 0x9000 = % X, quiere AA BB CC", datosSegmento)
	}
	if len(img.Simbolos) != 2 || img.Simbolos["inicio"] != 0x8000 || img.Simbolos["fin"] != 0x9003 {
		t.Errorf("Simbolos = %v, quiere inicio=0x8000 fin=0x9003", img.Simbolos)
	}
}

func TestCargarJSONInvalido(t *testing.T) {
	casos := []string{
		`{"id":`,
		`no es json`,
		`[]`,
	}
	for _, caso := range casos {
		_, err := (&Cargador{}).Cargar([]byte(caso))
		if !errors.Is(err, ErrJSONInvalido) {
			t.Errorf("Cargar(%q) = %v, quiere ErrJSONInvalido", caso, err)
		}
	}
}

func TestCargarCampoFaltante(t *testing.T) {
	casos := []struct {
		nombre    string
		documento string
	}{
		{"id", strings.Replace(demoValida, `"id":"com.nucleo.demo",`, "", 1)},
		{"bundle", strings.Replace(demoValida, `"bundle":"Demo.app",`, "", 1)},
		{"version", strings.Replace(demoValida, `"version":"1.0",`, "", 1)},
		{"entry", strings.Replace(demoValida, `"entry":"0x8000",`, "", 1)},
		{"segments", strings.Replace(demoValida, `"segments":[{"addr":"0x8000","data":"0102"}],`, "", 1)},
		{"simbolos", strings.Replace(demoValida, `,"simbolos":{"s":"0x8000"}`, "", 1)},
		{"segments[0].addr", strings.Replace(demoValida, `"addr":"0x8000",`, "", 1)},
		{"segments[0].data", strings.Replace(demoValida, `,"data":"0102"`, "", 1)},
	}
	for _, caso := range casos {
		_, err := (&Cargador{}).Cargar([]byte(caso.documento))
		if !errors.Is(err, ErrCampoFaltante) {
			t.Errorf("campo %s: err = %v, quiere ErrCampoFaltante", caso.nombre, err)
			continue
		}
		if !strings.Contains(err.Error(), caso.nombre) {
			t.Errorf("campo %s: mensaje %q no nombra el campo", caso.nombre, err.Error())
		}
	}
}

func TestCargarHexMalFormado(t *testing.T) {
	casos := []struct {
		nombre    string
		documento string
		campo     string
	}{
		{"entry", strings.Replace(demoValida, `"entry":"0x8000"`, `"entry":"0xzz"`, 1), "entry"},
		{"addr", strings.Replace(demoValida, `"addr":"0x8000"`, `"addr":"zz"`, 1), "segments[0].addr"},
		{"data", strings.Replace(demoValida, `"data":"0102"`, `"data":"0g"`, 1), "segments[0].data"},
		{" dato impar", strings.Replace(demoValida, `"data":"0102"`, `"data":"010"`, 1), "segments[0].data"},
		{"símbolo", strings.Replace(demoValida, `"s":"0x8000"`, `"s":"xyz"`, 1), `simbolos["s"]`},
	}
	for _, caso := range casos {
		_, err := (&Cargador{}).Cargar([]byte(caso.documento))
		if !errors.Is(err, ErrHexMalFormado) {
			t.Errorf("hex en %s: err = %v, quiere ErrHexMalFormado", caso.nombre, err)
			continue
		}
		if !strings.Contains(err.Error(), caso.campo) {
			t.Errorf("hex en %s: mensaje %q no nombra %q", caso.nombre, err.Error(), caso.campo)
		}
	}
}

func TestCargarSimboloDuplicado(t *testing.T) {
	documento := strings.Replace(demoValida, `"simbolos":{"s":"0x8000"}`, `"simbolos":{"s":"0x8000","s":"0x8001"}`, 1)
	_, err := (&Cargador{}).Cargar([]byte(documento))
	if !errors.Is(err, ErrSimboloDuplicado) {
		t.Fatalf("err = %v, quiere ErrSimboloDuplicado", err)
	}
	if !strings.Contains(err.Error(), `"s"`) {
		t.Errorf("mensaje %q no nombra el símbolo duplicado", err.Error())
	}
}

func TestCargarDosSegmentosEnLaMismaDireccion(t *testing.T) {
	documento := strings.Replace(demoValida, `"segments":[{"addr":"0x8000","data":"0102"}]`,
		`"segments":[{"addr":"0x8000","data":"0102"},{"addr":"0x8000","data":"0304"}]`, 1)
	_, err := (&Cargador{}).Cargar([]byte(documento))
	if !errors.Is(err, ErrSolapamientoSegmentos) {
		t.Fatalf("err = %v, quiere ErrSolapamientoSegmentos", err)
	}
}

func TestSegmentoVacioDentroDeOtro(t *testing.T) {
	documento := strings.Replace(demoValida,
		`"segments":[{"addr":"0x8000","data":"0102"}]`,
		`"segments":[{"addr":"0x8000","data":"01020304"},{"addr":"0x8002","data":"0x"}]`, 1)
	cargador := &Cargador{}
	img, err := cargador.Cargar([]byte(documento))
	if err != nil {
		t.Fatalf("Cargar con segmento vacío dentro de otro devolvió error: %v", err)
	}
	vacio, ok := img.Segmentos[0x8002]
	if !ok {
		t.Fatal("el segmento vacío no aparece en img.Segmentos")
	}
	if len(vacio) != 0 {
		t.Errorf("segmento vacío tiene %d bytes, quiere 0", len(vacio))
	}

	mem := core.NuevaMemoriaPlana(0x10000, nil)
	if err := cargador.Aplicar(img, mem, nil); err != nil {
		t.Fatalf("Aplicar con segmento vacío dentro de otro devolvió error: %v", err)
	}
	for i, esperado := range []byte{0x01, 0x02, 0x03, 0x04} {
		dir := 0x8000 + uint32(i)
		if obtenido := mem.Leer8(dir); obtenido != esperado {
			t.Errorf("mem[0x%X] = 0x%02X, quiere 0x%02X", dir, obtenido, esperado)
		}
	}
}

func TestSegmentoVacioEnMismaDireccion(t *testing.T) {
	casos := []struct {
		nombre    string
		segmentos string
		esperado  []byte
	}{
		{
			"vacio despues",
			`[{"addr":"0x8000","data":"0102"},{"addr":"0x8000","data":"0x"}]`,
			[]byte{0x01, 0x02},
		},
		{
			"vacio antes",
			`[{"addr":"0x8000","data":"0x"},{"addr":"0x8000","data":"0304"}]`,
			[]byte{0x03, 0x04},
		},
	}
	for _, caso := range casos {
		documento := strings.Replace(demoValida,
			`"segments":[{"addr":"0x8000","data":"0102"}]`,
			`"segments":`+caso.segmentos, 1)
		img, err := (&Cargador{}).Cargar([]byte(documento))
		if err != nil {
			t.Errorf("%s: Cargar devolvió error: %v", caso.nombre, err)
			continue
		}
		if obtenido := img.Segmentos[0x8000]; string(obtenido) != string(caso.esperado) {
			t.Errorf("%s: segmento en 0x8000 = % X, quiere % X", caso.nombre, obtenido, caso.esperado)
		}
	}
}

func TestAplicarSegmentoFueraDeMemoria(t *testing.T) {
	img := cargarTexto(t, string(leerDemoMinima(t)))
	mem := core.NuevaMemoriaPlana(0x9002, nil)
	err := (&Cargador{}).Aplicar(img, mem, nil)
	if !errors.Is(err, ErrSegmentoFueraMemoria) {
		t.Fatalf("err = %v, quiere ErrSegmentoFueraMemoria", err)
	}
	if !strings.Contains(err.Error(), "0x9000") {
		t.Errorf("mensaje %q no nombra la dirección 0x9000", err.Error())
	}
}

func TestAplicarSolapamientoDeSegmentos(t *testing.T) {
	img := &Imagen{
		Entrada: 0x8000,
		Segmentos: map[uint32][]byte{
			0x8000: {0x01, 0x02, 0x03, 0x04},
			0x8002: {0x05, 0x06},
		},
		Simbolos: map[string]uint32{},
	}
	mem := core.NuevaMemoriaPlana(0x10000, nil)
	err := (&Cargador{}).Aplicar(img, mem, nil)
	if !errors.Is(err, ErrSolapamientoSegmentos) {
		t.Fatalf("err = %v, quiere ErrSolapamientoSegmentos", err)
	}
}

func TestAplicarBytesEnDireccionesCorrectas(t *testing.T) {
	img := cargarTexto(t, string(leerDemoMinima(t)))
	mem := core.NuevaMemoriaPlana(0x10000, nil)
	if err := (&Cargador{}).Aplicar(img, mem, nil); err != nil {
		t.Fatalf("Aplicar(demo mínima) devolvió error: %v", err)
	}

	casos := []struct {
		dir       uint32
		esperados []byte
	}{
		{0x8000, []byte{0x01, 0x02, 0x03, 0x04}},
		{0x9000, []byte{0xaa, 0xbb, 0xcc}},
	}
	for _, caso := range casos {
		for i, esperado := range caso.esperados {
			dir := caso.dir + uint32(i)
			if obtenido := mem.Leer8(dir); obtenido != esperado {
				t.Errorf("mem[0x%X] = 0x%02X, quiere 0x%02X", dir, obtenido, esperado)
			}
		}
	}
	if obtenido := mem.Leer8(0x8004); obtenido != 0 {
		t.Errorf("mem[0x8004] = 0x%02X, quiere 0 (no se escribió fuera del segmento)", obtenido)
	}
}

type eventoPrueba struct {
	modulo  string
	mensaje string
}

type diagPrueba struct {
	eventos []eventoPrueba
}

func (d *diagPrueba) Evento(modulo string, mensaje string) {
	d.eventos = append(d.eventos, eventoPrueba{modulo: modulo, mensaje: mensaje})
}

func TestAplicarRegistraEventosPorSimbolo(t *testing.T) {
	img := cargarTexto(t, string(leerDemoMinima(t)))
	mem := core.NuevaMemoriaPlana(0x10000, nil)
	diag := &diagPrueba{}
	if err := (&Cargador{}).Aplicar(img, mem, diag); err != nil {
		t.Fatalf("Aplicar(demo mínima) devolvió error: %v", err)
	}
	esperados := []string{
		"símbolo fin resuelto en 0x9003",
		"símbolo inicio resuelto en 0x8000",
	}
	if len(diag.eventos) != len(esperados) {
		t.Fatalf("eventos = %v, quiere %d", diag.eventos, len(esperados))
	}
	for i, esperado := range esperados {
		if diag.eventos[i].mensaje != esperado {
			t.Errorf("evento[%d] = %q, quiere %q", i, diag.eventos[i].mensaje, esperado)
		}
		if diag.eventos[i].modulo == "" {
			t.Errorf("evento[%d] sin módulo", i)
		}
	}
}
