package maquina

// EstadoHLE contiene el estado de los proveedores de framework. Es observable
// en la instantánea y se usa para dar semántica real a las llamadas, no sólo
// para contarlas.
type EstadoHLE struct {
	GLPunteros   map[string]uint32 // nombre del array -> dirección
	GLTamano     map[string]uint32
	Objetos      []uint32          // objetos Objective-C creados por mensajes
	Clases       map[uint32]string             // dirección de clase -> nombre
	Metodos      map[string]map[string]uint32  // clase -> selector -> IMP
	Instancias   map[uint32]string // dirección de instancia -> clase
	SiguienteObj uint32            // siguiente dirección del dominio Objective-C
	Selectores   map[string]int
	UIActiva     bool
	EventosBucle int
	Llamadas     map[string]int
}

func nuevoEstadoHLE() EstadoHLE {
	return EstadoHLE{
		GLPunteros: make(map[string]uint32),
		GLTamano:   make(map[string]uint32),
		Clases:       make(map[uint32]string),
		Metodos:      make(map[string]map[string]uint32),
		Instancias:   make(map[uint32]string),
		SiguienteObj: 0x4000,
		Selectores:   make(map[string]int),
		Llamadas:     make(map[string]int),
	}
}

// RegistrarLlamada contabiliza cada símbolo HLE despachado.
func (e *EstadoHLE) RegistrarLlamada(simbolo string) {
	e.Llamadas[simbolo]++
}
