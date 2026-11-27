//go:build wasip1 && wasm

package platform

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type entornoWASI struct{}

var _ Entorno = (*entornoWASI)(nil)

// Nuevo devuelve el entorno WASI: la demo entra por archivo o por stdin y las
// trazas salen por stdout con el mismo vocabulario de categorías que js/wasm.
func Nuevo() Entorno {
	return &entornoWASI{}
}

// Publicar escribe una traza por línea en stdout. Las categorías desconocidas
// se agrupan bajo SYS para no ensuciar el vocabulario compartido.
func (*entornoWASI) Publicar(categoria, mensaje string) {
	if categoria == "" || !CategoriaConocida(categoria) {
		categoria = CategoriaSistema
	}
	linea := strings.ReplaceAll(mensaje, "\n", "\\n")
	fmt.Fprintf(os.Stdout, "[%s] %s\n", categoria, linea)
}

// LeerDemo toma los bytes del primer argumento (ruta de archivo) o, si no
// hay argumentos, de stdin. Un flujo vacío se considera demo no disponible.
func (*entornoWASI) LeerDemo() ([]byte, error) {
	var datos []byte
	var err error
	if len(os.Args) > 1 {
		ruta := os.Args[1]
		datos, err = os.ReadFile(ruta)
		if err != nil {
			return nil, fmt.Errorf("platform/wasi: leer demo desde %q: %w", ruta, err)
		}
	} else {
		datos, err = io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("platform/wasi: leer demo desde stdin: %w", err)
		}
	}
	if len(datos) == 0 {
		return nil, ErrDemoNoDisponible
	}
	return datos, nil
}

// Ahora devuelve milisegundos desde el epoch Unix usando el reloj del runtime.
func (*entornoWASI) Ahora() uint64 {
	return uint64(time.Now().UnixMilli())
}
