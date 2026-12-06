package cpu

import (
	"testing"

	"nucleo/core"
)

// ejecutarMultiple ejecuta una instrucción VLDM/VSTM en ARM con la base en r0
// apuntando a la dirección indicada y el banco VFP dado (índice s -> bits).
func ejecutarMultiple(t *testing.T, palabra, base uint32, vf map[uint8]uint32, memoria *core.MemoriaPlana) (*Interpretador, *core.MemoriaPlana) {
	t.Helper()
	if memoria == nil {
		memoria = core.NuevaMemoriaPlana(0x800, nil)
	}
	memoria.Escribir32(0, palabra)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Registros.R[0] = base
	for reg, bits := range vf {
		i.VF[reg] = bits
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("0x%08X: %v", palabra, err)
	}
	return i, memoria
}

// TestVFPMultiple cubre VLDM/VSTM de varios registros en sus dos bancos, con
// y sin writeback, en modo IA y DB. Palabras verificadas con capstone.
func TestVFPMultiple(t *testing.T) {
	// vldmia r0!, {s2-s5}: cuatro palabras y r0 += 16.
	memoria := core.NuevaMemoriaPlana(0x800, nil)
	for k, v := range []uint32{11, 22, 33, 44} {
		memoria.Escribir32(0x100+uint32(k)*4, v)
	}
	i, _ := ejecutarMultiple(t, 0xECB01A04, 0x100, nil, memoria)
	for k, e := range []uint32{11, 22, 33, 44} {
		if i.VF[2+uint8(k)] != e {
			t.Fatalf("vldmia s%d = %d, esperado %d", 2+k, i.VF[2+uint8(k)], e)
		}
	}
	if i.Registros.R[0] != 0x110 {
		t.Fatalf("writeback = 0x%X, esperado 0x110", i.Registros.R[0])
	}

	// vldmia r0, {s0-s3}: sin writeback la base no cambia.
	i, _ = ejecutarMultiple(t, 0xEC900A04, 0x100, nil, memoria)
	if i.Registros.R[0] != 0x100 || i.VF[0] != 11 {
		t.Fatalf("sin writeback: r0=0x%X s0=%d", i.Registros.R[0], i.VF[0])
	}

	// vldmia r0!, {d16}: un doble son dos palabras y r0 += 8.
	memoria = core.NuevaMemoriaPlana(0x800, nil)
	memoria.Escribir32(0x100, 0x11111111)
	memoria.Escribir32(0x104, 0x22222222)
	i, _ = ejecutarMultiple(t, 0xECF00B02, 0x100, nil, memoria)
	if i.VF[32] != 0x11111111 || i.VF[33] != 0x22222222 || i.Registros.R[0] != 0x108 {
		t.Fatalf("vldmia d16: VF=%08X %08X r0=0x%X", i.VF[33], i.VF[32], i.Registros.R[0])
	}

	// vldmdb r0!, {s2-s5}: lee desde r0-16 y deja r0 decrementado.
	memoria = core.NuevaMemoriaPlana(0x800, nil)
	for k, v := range []uint32{55, 66, 77, 88} {
		memoria.Escribir32(0x1F0+uint32(k)*4, v)
	}
	i, _ = ejecutarMultiple(t, 0xED301A04, 0x200, nil, memoria)
	if i.VF[2] != 55 || i.VF[5] != 88 || i.Registros.R[0] != 0x1F0 {
		t.Fatalf("vldmdb: s2=%d s5=%d r0=0x%X", i.VF[2], i.VF[5], i.Registros.R[0])
	}

	// vstmia r0!, {s0-s3}.
	memoria = core.NuevaMemoriaPlana(0x800, nil)
	i, _ = ejecutarMultiple(t, 0xECA00A04, 0x300, map[uint8]uint32{0: 1, 1: 2, 2: 3, 3: 4}, memoria)
	if memoria.Leer32(0x30C) != 4 || i.Registros.R[0] != 0x310 {
		t.Fatalf("vstmia: [0x30C]=%d r0=0x%X", memoria.Leer32(0x30C), i.Registros.R[0])
	}

	// vstmdb r0!, {s0-s3}: escribe desde r0-16 y deja r0 decrementado.
	memoria = core.NuevaMemoriaPlana(0x800, nil)
	i, _ = ejecutarMultiple(t, 0xED200A04, 0x400, map[uint8]uint32{0: 9, 1: 8, 2: 7, 3: 6}, memoria)
	if memoria.Leer32(0x3F0) != 9 || memoria.Leer32(0x3FC) != 6 || i.Registros.R[0] != 0x3F0 {
		t.Fatalf("vstmdb: [0x3F0]=%d [0x3FC]=%d r0=0x%X",
			memoria.Leer32(0x3F0), memoria.Leer32(0x3FC), i.Registros.R[0])
	}

	// vstmia r0, {d0, d1}: dos dobles, sin writeback.
	memoria = core.NuevaMemoriaPlana(0x800, nil)
	i, _ = ejecutarMultiple(t, 0xEC800B04, 0x500, map[uint8]uint32{0: 0xAA, 1: 0xBB, 2: 0xCC, 3: 0xDD}, memoria)
	if memoria.Leer32(0x500) != 0xAA || memoria.Leer32(0x50C) != 0xDD || i.Registros.R[0] != 0x500 {
		t.Fatalf("vstmia d0,d1: %d..%d r0=0x%X",
			memoria.Leer32(0x500), memoria.Leer32(0x50C), i.Registros.R[0])
	}
}
