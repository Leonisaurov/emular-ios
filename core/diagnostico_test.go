package core

import "testing"

var _ Diagnostico = (*RegistroEventos)(nil)

func TestRegistroEventosGuardaCategoriaYMensaje(t *testing.T) {
	reg := &RegistroEventos{}
	reg.Evento("cpu", "instruccion desconocida")
	reg.Evento("memoria", "direccion invalida")

	eventos := reg.Eventos()
	if len(eventos) != 2 {
		t.Fatalf("len(Eventos()) = %d, quiere 2", len(eventos))
	}
	if eventos[0].Categoria != "cpu" || eventos[0].Mensaje != "instruccion desconocida" {
		t.Errorf("evento 0 = %+v, quiere categoria cpu y mensaje 'instruccion desconocida'", eventos[0])
	}
	if eventos[1].Categoria != "memoria" || eventos[1].Mensaje != "direccion invalida" {
		t.Errorf("evento 1 = %+v, quiere categoria memoria y mensaje 'direccion invalida'", eventos[1])
	}
	if reg.Cantidad() != 2 {
		t.Errorf("Cantidad() = %d, quiere 2", reg.Cantidad())
	}
}

func TestEventosDevuelveCopia(t *testing.T) {
	reg := &RegistroEventos{}
	reg.Evento("cpu", "original")

	copia := reg.Eventos()
	copia[0].Mensaje = "modificado"

	if got := reg.Eventos()[0].Mensaje; got != "original" {
		t.Errorf("mensaje tras modificar la copia = %q, quiere %q", got, "original")
	}
}

func TestRegistroEventosVacio(t *testing.T) {
	reg := &RegistroEventos{}
	if reg.Cantidad() != 0 {
		t.Errorf("Cantidad() = %d, quiere 0", reg.Cantidad())
	}
	if eventos := reg.Eventos(); len(eventos) != 0 {
		t.Errorf("len(Eventos()) = %d, quiere 0", len(eventos))
	}
}
