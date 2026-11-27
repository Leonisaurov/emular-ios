package core

import "reflect"

// Diagnostico recibe eventos del emulador para su inspeccion.
type Diagnostico interface {
	Evento(categoria, mensaje string)
}

// Evento es un evento registrado por RegistroEventos.
type Evento struct {
	Categoria string
	Mensaje   string
}

// RegistroEventos es un Diagnostico que guarda los eventos en memoria,
// principalmente para poder comprobarlos desde los tests.
type RegistroEventos struct {
	eventos []Evento
}

// diagnosticoNulo detecta tanto un Diagnostico nil como uno que contiene un
// valor con tipo pero sin valor subyacente (typed-nil). Este ultimo no se
// compara igual a nil y provoca un panico al llamar a Evento.
func diagnosticoNulo(diag Diagnostico) bool {
	if diag == nil {
		return true
	}
	v := reflect.ValueOf(diag)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

// Evento anade un evento al registro. Con un receptor nil se omite de forma
// segura en lugar de provocar un panico.
func (r *RegistroEventos) Evento(categoria, mensaje string) {
	if r == nil {
		return
	}
	r.eventos = append(r.eventos, Evento{Categoria: categoria, Mensaje: mensaje})
}

// Eventos devuelve una copia de los eventos registrados, para que el
// llamador no pueda modificar el registro interno.
func (r *RegistroEventos) Eventos() []Evento {
	if r == nil {
		return nil
	}
	resultado := make([]Evento, len(r.eventos))
	copy(resultado, r.eventos)
	return resultado
}

// Cantidad devuelve el numero de eventos registrados.
func (r *RegistroEventos) Cantidad() int {
	if r == nil {
		return 0
	}
	return len(r.eventos)
}
