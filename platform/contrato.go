// Package platform define el puente entre el núcleo del emulador y el exterior.
//
// El contrato es deliberadamente pequeño y no depende de syscall/js ni de
// ninguna API de sistema: el núcleo solo publica trazas, pide los bytes de la
// demo y consulta la hora. Cada target aporta su propio adaptador.
package platform

import "errors"

// Categorías canónicas de traza. Las ocho primeras reproducen el vocabulario
// del boot-log de la maqueta ([SB], [CPU], ...); el resto designa los paneles
// instrumentados que el adaptador js actualiza en el DOM.
const (
	CategoriaArranque   = "SB"
	CategoriaCPU        = "CPU"
	CategoriaMMU        = "MMU"
	CategoriaDyld       = "DYLD"
	CategoriaWASI       = "WASI"
	CategoriaDemo       = "DEMO"
	CategoriaGPU        = "GPU"
	CategoriaSistema    = "SYS"
	CategoriaEstado     = "ESTADO"
	CategoriaTick       = "TICK"
	CategoriaCiclos     = "CICLOS"
	CategoriaApp        = "APP"
	CategoriaBundle     = "BUNDLE"
	CategoriaAppLectura = "READOUT"
)

// categorias contiene el vocabulario completo, en el orden en que se
// presentan en la maqueta.
var categorias = [...]string{
	CategoriaArranque,
	CategoriaCPU,
	CategoriaMMU,
	CategoriaDyld,
	CategoriaWASI,
	CategoriaDemo,
	CategoriaGPU,
	CategoriaSistema,
	CategoriaEstado,
	CategoriaTick,
	CategoriaCiclos,
	CategoriaApp,
	CategoriaBundle,
	CategoriaAppLectura,
}

// CategoriaConocida informa de si c pertenece al vocabulario compartido.
func CategoriaConocida(c string) bool {
	for _, conocida := range categorias {
		if c == conocida {
			return true
		}
	}
	return false
}

// Entorno es el contrato común a todos los targets. Publicar no devuelve
// error para que el núcleo pueda trazar sin ramificar; los fallos de E/S se
// concentran en LeerDemo.
type Entorno interface {
	// Publicar envía un mensaje a la categoría indicada. Las categorías del
	// boot-log se presentan como trazas; las categorías instrumentadas
	// actualizan el elemento correspondiente cuando el target lo tiene.
	Publicar(categoria, mensaje string)

	// LeerDemo devuelve los bytes de la demo de entrada. En js/wasm se toman
	// de la página; en wasip1/wasm de un archivo o de stdin.
	LeerDemo() ([]byte, error)

	// Ahora devuelve milisegundos desde el epoch Unix.
	Ahora() uint64
}

// ErrEntornoNoDisponible se devuelve en arquitecturas nativas, donde no hay
// página ni runtime WASI al que enlazar.
var ErrEntornoNoDisponible = errors.New("platform: entorno no disponible fuera de js/wasm o wasip1/wasm")

// ErrDemoNoDisponible indica que el adaptador no encontró datos de demo.
var ErrDemoNoDisponible = errors.New("platform: demo no disponible")
