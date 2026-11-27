package maquina

import "fmt"

// Planificador ejecuta varias máquinas de forma cooperativa y determinista.
// Cada Paso llamado al planificador ejecuta exactamente una instrucción del
// hilo activo y pasa al siguiente; no hay concurrencia real ni datos
// compartidos, por lo que la instantánea sigue siendo reproducible (D6
// reabierto: se explora multiproceso sin workers ni SharedArrayBuffer).
type Planificador struct {
	Maquinas []*Maquina
	Activo   int
}

// NuevoPlanificador crea n hilos con memoria propia.
func NuevoPlanificador(n int, tamano uint32) *Planificador {
	if n < 1 {
		n = 1
	}
	p := &Planificador{Maquinas: make([]*Maquina, n)}
	for i := range p.Maquinas {
		p.Maquinas[i] = Nueva(tamano)
	}
	return p
}

// Cargar asigna una demo a un hilo.
func (p *Planificador) Cargar(hilo int, datos []byte) error {
	if hilo < 0 || hilo >= len(p.Maquinas) {
		return fmt.Errorf("hilo %d fuera de rango", hilo)
	}
	return p.Maquinas[hilo].Cargar(datos)
}

// Paso ejecuta una instrucción del hilo activo y avanza el turno.
func (p *Planificador) Paso() error {
	if len(p.Maquinas) == 0 {
		return fmt.Errorf("planificador sin hilos")
	}
	m := p.Maquinas[p.Activo]
	err := m.Paso()
	p.Activo = (p.Activo + 1) % len(p.Maquinas)
	return err
}

// Terminados informa de si todos los hilos han acabado.
func (p *Planificador) Terminados() bool {
	for _, m := range p.Maquinas {
		if !m.Instantanea().Terminada {
			return false
		}
	}
	return true
}

// Ejecutar reparte hasta maxPasos turnos entre los hilos.
func (p *Planificador) Ejecutar(maxPasos int) error {
	for i := 0; i < maxPasos; i++ {
		if p.Terminados() {
			return nil
		}
		if err := p.Paso(); err != nil {
			return err
		}
	}
	return nil
}

// Instantaneas devuelve el estado observable de cada hilo en orden fijo.
func (p *Planificador) Instantaneas() []Instantanea {
	resultado := make([]Instantanea, len(p.Maquinas))
	for i, m := range p.Maquinas {
		resultado[i] = m.Instantanea()
	}
	return resultado
}
