package aarch64

// EstadoSnapshot es el estado emulado de la CPU AArch64: registros y el
// indicador de terminación. El manejador HLE y la memoria son del host.
type EstadoSnapshot struct {
	Reg       Registros
	Terminada bool
	Error     string
}

// CapturarEstado devuelve una copia del estado emulado.
func (c *CPU) CapturarEstado() EstadoSnapshot {
	e := EstadoSnapshot{Terminada: c.Terminada, Error: c.Error}
	if c.Reg != nil {
		e.Reg = *c.Reg
	}
	return e
}

// RestaurarEstado reaplica un estado capturado.
func (c *CPU) RestaurarEstado(e EstadoSnapshot) {
	if c.Reg == nil {
		c.Reg = &Registros{}
	}
	*c.Reg = e.Reg
	c.Terminada = e.Terminada
	c.Error = e.Error
}
