package cpu

import (
	"testing"

	"nucleo/core"
)

// ejecutarCarril ejecuta una palabra ARM con registros y banco VFP iniciales.
func ejecutarCarril(t *testing.T, palabra uint32, regs, vf map[uint8]uint32) *Interpretador {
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

// TestVFPMovCarril cubre VMOV entre un registro del núcleo y un carril
// escalar de un registro d, en .32/.16/.8, con y sin signo y en ambas
// direcciones. Palabras verificadas con capstone:
//
//	0xEE380B10 vmov.32 r0, d8[1]
//	0xEE202B30 vmov.16 d0[2], r2
//	0xEE601B30 vmov.8 d0[5], r1
//	0xEE500B70 vmov.s8 r0, d0[3]
//	0xEED00B70 vmov.u8 r0, d0[3]
func TestVFPMovCarril(t *testing.T) {
	i := ejecutarCarril(t, 0xEE380B10, nil, map[uint8]uint32{16: 0xAAAA, 17: 0xBBBB})
	if i.Registros.R[0] != 0xBBBB {
		t.Fatalf("vmov.32 r0,d8[1] = 0x%X, esperado 0xBBBB", i.Registros.R[0])
	}

	i = ejecutarCarril(t, 0xEE202B30, map[uint8]uint32{2: 0xABCD},
		map[uint8]uint32{0: 0x11112222, 1: 0x33334444})
	if i.VF[0] != 0x11112222 || i.VF[1] != 0x3333ABCD {
		t.Fatalf("vmov.16 d0[2],r2: d0 = %08X %08X", i.VF[1], i.VF[0])
	}

	i = ejecutarCarril(t, 0xEE601B30, map[uint8]uint32{1: 0xAB},
		map[uint8]uint32{0: 0x11223344, 1: 0x55667788})
	if i.VF[0] != 0x11223344 || i.VF[1] != 0x5566AB88 {
		t.Fatalf("vmov.8 d0[5],r1: d0 = %08X %08X", i.VF[1], i.VF[0])
	}

	i = ejecutarCarril(t, 0xEE500B70, nil, map[uint8]uint32{0: 0x80000000})
	if i.Registros.R[0] != 0xFFFFFF80 {
		t.Fatalf("vmov.s8 r0,d0[3] = 0x%X, esperado 0xFFFFFF80", i.Registros.R[0])
	}
	i = ejecutarCarril(t, 0xEED00B70, nil, map[uint8]uint32{0: 0x80000000})
	if i.Registros.R[0] != 0x80 {
		t.Fatalf("vmov.u8 r0,d0[3] = 0x%X, esperado 0x80", i.Registros.R[0])
	}
}
