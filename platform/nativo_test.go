//go:build !js && !wasip1

package platform

import (
	"errors"
	"testing"
)

func TestNativoLeerDemoDevuelveErrorExplicito(t *testing.T) {
	datos, err := Nuevo().LeerDemo()
	if datos != nil {
		t.Errorf("LeerDemo() devolvió %d bytes, quiere nil", len(datos))
	}
	if !errors.Is(err, ErrEntornoNoDisponible) {
		t.Errorf("LeerDemo() error = %v, quiere ErrEntornoNoDisponible", err)
	}
}

func TestNativoPublicarYAhora(t *testing.T) {
	e := Nuevo()
	e.Publicar(CategoriaSistema, "sin superficie de salida")
	if ahora := e.Ahora(); ahora == 0 {
		t.Error("Ahora() = 0, quiere milisegundos del reloj del sistema")
	}
}
