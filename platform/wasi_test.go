//go:build wasip1 && wasm

package platform

import (
	"os"
	"strings"
	"testing"
)

func TestWASIPublicarNormalizaCategoria(t *testing.T) {
	e := Nuevo()
	// Las trazas van a stdout; aquí sólo comprobamos que la ruta no panica
	// y que el reloj del runtime está enlazado.
	e.Publicar(CategoriaWASI, "traza\nmultilínea")
	e.Publicar("", "categoría desconocida")
	if ahora := e.Ahora(); ahora == 0 {
		t.Error("Ahora() = 0, quiere milisegundos del reloj WASI")
	}
}

func TestWASILEerDemoConRutaInexistente(t *testing.T) {
	anteriores := os.Args
	os.Args = []string{anteriores[0], "no-existe-demo.bin"}
	defer func() { os.Args = anteriores }()

	_, err := Nuevo().LeerDemo()
	if err == nil || !strings.Contains(err.Error(), "leer demo desde") {
		t.Errorf("LeerDemo() error = %v, quiere error de lectura con la ruta", err)
	}
}
