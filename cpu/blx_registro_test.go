package cpu

import (
	"testing"

	"nucleo/core"
)

// BLX <Rm> debe enlazar la dirección siguiente en LR: los callees que
// retornan con `bx lr` dependen de ello. Antes se comportaba como BX y el
// retorno aterrizaba en la dirección que hubiera en LR.
func TestBLXRegistroEnlaza(t *testing.T) {
	casos := []struct {
		nombre   string
		thumb    bool
		palabra  uint32
		esperado uint32 // LR tras ejecutar
	}{
		{"thumb blx r3", true, 0x4798, 3},    // base 0, siguiente=2, |1
		{"arm blx r0", false, 0xE12FFF30, 4}, // base 0, siguiente=4
	}
	for _, c := range casos {
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x100, eventos)
		memoria.Escribir32(0, c.palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		i.Thumb = c.thumb
		objetivo := uint32(0x40)
		if c.thumb {
			objetivo |= 1
		}
		i.Registros.R[3] = objetivo
		i.Registros.R[0] = objetivo
		if err := i.Paso(); err != nil {
			t.Fatalf("%s: %v", c.nombre, err)
		}
		if i.Registros.R[14] != c.esperado {
			t.Fatalf("%s: LR=0x%X, esperado 0x%X", c.nombre, i.Registros.R[14], c.esperado)
		}
		if i.Registros.R[15] != 0x40 {
			t.Fatalf("%s: PC=0x%X, esperado 0x40", c.nombre, i.Registros.R[15])
		}
	}
}
