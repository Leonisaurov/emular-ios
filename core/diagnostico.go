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

// RegistroEventos es un Diagnostico acotado. La UI sólo necesita los últimos
// eventos y un buffer circular evita crecer/copiar cientos de miles de entradas
// durante una ejecución larga.
type RegistroEventos struct {
	eventos []Evento
	inicio  int
	llenos  int
}

const maxEventos = 4096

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
	if len(r.eventos) < maxEventos {
		r.eventos = append(r.eventos, Evento{Categoria: categoria, Mensaje: mensaje})
		r.llenos = len(r.eventos)
		return
	}
	r.eventos[r.inicio] = Evento{Categoria: categoria, Mensaje: mensaje}
	r.inicio = (r.inicio + 1) % maxEventos
	r.llenos = maxEventos
}

// Eventos devuelve una copia de los eventos registrados, para que el
// llamador no pueda modificar el registro interno.
func (r *RegistroEventos) Eventos() []Evento {
	if r == nil {
		return nil
	}
	resultado := make([]Evento, r.llenos)
	for i := 0; i < r.llenos; i++ {
		resultado[i] = r.eventos[(r.inicio+i)%len(r.eventos)]
	}
	return resultado
}

// Cantidad devuelve el numero de eventos registrados.
func (r *RegistroEventos) Cantidad() int {
	if r == nil {
		return 0
	}
	return r.llenos
}
