package cpu

import (
	"testing"

	"nucleo/core"
)

// TestVFPMov64Bits cubre VMOV entre el núcleo y el banco VFP en 64 bits, en
// ambas direcciones y con los dos registros del núcleo no consecutivos
// (r2 y r1), que es como los codifica la instrucción:
//
//	0xEC412A10 vmov s0, s1, r2, r1
//	0xEC512A10 vmov r2, r1, s0, s1
//	0xEC412B10 vmov d0, r2, r1
//	0xEC512B10 vmov r2, r1, d0
func TestVFPMov64Bits(t *testing.T) {
	ejecutar := func(palabra uint32, regs, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		memoria := core.NuevaMemoriaPlana(0x10, nil)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, nil)
		for r, v := range regs {
			i.Registros.R[r] = v
		}
		for r, v := range vf {
			i.VF[r] = v
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}

	i := ejecutar(0xEC412A10, map[uint8]uint32{2: 0x11111111, 1: 0x22222222}, nil)
	if i.VF[0] != 0x11111111 || i.VF[1] != 0x22222222 {
		t.Fatalf("vmov s0,s1,r2,r1: VF = %08X %08X", i.VF[1], i.VF[0])
	}

	i = ejecutar(0xEC512A10, nil, map[uint8]uint32{0: 0xAAAAAAAA, 1: 0xBBBBBBBB})
	if i.Registros.R[2] != 0xAAAAAAAA || i.Registros.R[1] != 0xBBBBBBBB {
		t.Fatalf("vmov r2,r1,s0,s1: r2=%08X r1=%08X", i.Registros.R[2], i.Registros.R[1])
	}

	i = ejecutar(0xEC412B10, map[uint8]uint32{2: 0x33333333, 1: 0x44444444}, nil)
	if i.VF[0] != 0x33333333 || i.VF[1] != 0x44444444 {
		t.Fatalf("vmov d0,r2,r1: VF = %08X %08X", i.VF[1], i.VF[0])
	}

	i = ejecutar(0xEC512B10, nil, map[uint8]uint32{0: 0x55555555, 1: 0x66666666})
	if i.Registros.R[2] != 0x55555555 || i.Registros.R[1] != 0x66666666 {
		t.Fatalf("vmov r2,r1,d0: r2=%08X r1=%08X", i.Registros.R[2], i.Registros.R[1])
	}
}
