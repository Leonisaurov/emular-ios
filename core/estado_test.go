package core

import "testing"

func TestOrdenConstantesEstado(t *testing.T) {
	esperados := []Estado{Apagado, Listo, Cargando, Ejecutando, Pausado, Error}
	for i, estado := range esperados {
		if int(estado) != i {
			t.Errorf("estado %d = %d, quiere %d", i, estado, i)
		}
	}
	if Apagado != 0 || Error != 5 {
		t.Errorf("Apagado = %d y Error = %d, quieren 0 y 5", Apagado, Error)
	}
}
