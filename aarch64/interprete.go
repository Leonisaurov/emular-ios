package aarch64

import (
	"fmt"

	"nucleo/core"
)

// Registros contiene los 31 registros generales de 64 bits y el PC. X30 es LR.
type Registros struct {
	R  [31]uint64
	PC uint64
}

// CPU ejecuta instrucciones AArch64 sobre una memoria plana de 32 bits
// direccionable con valores de 64 bits recortados al tamaño de la memoria.
type CPU struct {
	Reg       *Registros
	Memoria   core.Memoria32
	AlSVC     func(numero uint16) // manejador HLE opcional
	Terminada bool
	Error     string
}

// Nueva crea una CPU con registros propios sobre la memoria indicada.
func Nueva(mem core.Memoria32) *CPU {
	return &CPU{Reg: &Registros{}, Memoria: mem}
}

func (c *CPU) leer64(dir uint64) (uint64, error) {
	tamano := uint64(c.Memoria.Tamano())
	if dir+8 > tamano {
		return 0, fmt.Errorf("lectura64 fuera de rango en 0x%X", dir)
	}
	lo := uint64(c.Memoria.Leer32(uint32(dir)))
	hi := uint64(c.Memoria.Leer32(uint32(dir + 4)))
	return lo | (hi << 32), nil
}

func (c *CPU) escribir64(dir, valor uint64) error {
	tamano := uint64(c.Memoria.Tamano())
	if dir+8 > tamano {
		return fmt.Errorf("escritura64 fuera de rango en 0x%X", dir)
	}
	c.Memoria.Escribir32(uint32(dir), uint32(valor))
	c.Memoria.Escribir32(uint32(dir+4), uint32(valor>>32))
	return nil
}

// Paso ejecuta una instrucción. El PC avanza 4 bytes salvo en B y RET.
func (c *CPU) Paso() error {
	if c.Reg == nil || c.Memoria == nil {
		err := fmt.Errorf("CPU AArch64 sin registros o memoria")
		c.Error = err.Error()
		return err
	}
	pc := c.Reg.PC
	if pc+4 > uint64(c.Memoria.Tamano()) {
		err := fmt.Errorf("captura AArch64 fuera de rango en 0x%X", pc)
		c.Error = err.Error()
		return err
	}
	palabra := c.Memoria.Leer32(uint32(pc))
	instr := Decodificar(palabra)
	if !instr.Valida {
		err := fmt.Errorf("%s (0x%08X en 0x%X)", instr.Motivo, palabra, pc)
		c.Error = err.Error()
		return err
	}

	siguiente := pc + 4
	switch instr.Operacion {
	case OperacionMOVZ:
		c.Reg.R[instr.Rd] = instr.Inmediato
	case OperacionMOVK:
		// MOVK sustituye sólo el halfword indicado y conserva los demás.
		mascara := uint64(0xFFFF) << instr.Shift
		c.Reg.R[instr.Rd] = (c.Reg.R[instr.Rd] &^ mascara) | (uint64(instr.Halfword) << instr.Shift)
	case OperacionADD:
		c.Reg.R[instr.Rd] = c.Reg.R[instr.Rn] + instr.Inmediato
	case OperacionSUB:
		c.Reg.R[instr.Rd] = c.Reg.R[instr.Rn] - instr.Inmediato
	case OperacionB:
		siguiente = uint64(int64(pc) + int64(instr.Direccion))
	case OperacionRET:
		siguiente = c.Reg.R[30]
	case OperacionSVC:
		numero := uint16(instr.Inmediato)
		if c.AlSVC != nil {
			c.AlSVC(numero)
		} else if numero == 0 {
			c.Terminada = true
		}
	case OperacionLDR, OperacionSTR:
		dir := c.base(instr.Rn) + instr.Inmediato
		if instr.Operacion == OperacionLDR {
			valor, err := c.leer64(dir)
			if err != nil {
				c.Error = err.Error()
				return err
			}
			c.Reg.R[instr.Rt] = valor
		} else {
			if err := c.escribir64(dir, c.Reg.R[instr.Rt]); err != nil {
				c.Error = err.Error()
				return err
			}
		}
	}
	c.Reg.PC = siguiente
	return nil
}

// base devuelve Rn, con 31 codificando el puntero de pila cero en esta base.
func (c *CPU) base(reg uint8) uint64 {
	if reg == 31 {
		return 0
	}
	return c.Reg.R[reg]
}
