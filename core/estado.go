package core

// Estado representa el estado de la maquina emulada.
type Estado int

const (
	Apagado Estado = iota
	Listo
	Cargando
	Ejecutando
	Pausado
	Error
)
