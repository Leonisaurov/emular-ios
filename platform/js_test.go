//go:build js && wasm

package platform

import (
	"errors"
	"syscall/js"
	"testing"
)

// Sin DOM ni NucleoUI, el adaptador debe degradar con gracia.
func TestJSSinMockup(t *testing.T) {
	e := &entornoJS{nodos: make(map[string]js.Value), ui: js.Undefined()}
	e.Publicar(CategoriaEstado, "js/wasm listo")
	e.Publicar(CategoriaCPU, "A32 inicial")
	if ahora := e.Ahora(); ahora == 0 {
		t.Error("Ahora() = 0, quiere milisegundos")
	}
	datos, err := e.LeerDemo()
	if datos != nil || !errors.Is(err, ErrDemoNoDisponible) {
		t.Errorf("LeerDemo() = (%v, %v), quiere (nil, ErrDemoNoDisponible)", datos, err)
	}
}

func TestJSDestinosDelMockup(t *testing.T) {
	esperados := map[string]string{
		CategoriaEstado:     idEstado,
		CategoriaTick:       idTickValue,
		CategoriaCiclos:     idCounterCycles,
		CategoriaApp:        idSelectedApp,
		CategoriaBundle:     idSelectedBundle,
		CategoriaAppLectura: idAppReadout,
	}
	for categoria, id := range esperados {
		if destinosJS[categoria] != id {
			t.Errorf("destinosJS[%q] = %q, quiere %q", categoria, destinosJS[categoria], id)
		}
	}
	if len(destinosJS) != len(esperados) {
		t.Errorf("destinosJS tiene %d entradas, quiere %d", len(destinosJS), len(esperados))
	}
}
