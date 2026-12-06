package cpu

import "testing"

// TestNEONA32VshlRegistro: 0xF2010402 vshl.s8 d0, d2, d1 (dato en d2 y
// cantidad, con signo, en el byte bajo de d1).
func TestNEONA32VshlRegistro(t *testing.T) {
	i := ejecutarCarril(t, 0xF2010402, nil, map[uint8]uint32{
		4: 0x04030201, // d2: bytes 01 02 03 04
		2: 0x01010101, // d1: +1
	})
	if i.VF[0] != 0x08060402 {
		t.Fatalf("vshl +1 = 0x%08X, esperado 0x08060402", i.VF[0])
	}
	i = ejecutarCarril(t, 0xF2010402, nil, map[uint8]uint32{
		4: 0x04030201,
		2: 0xFFFFFFFF, // -1: derecha lógica
	})
	if i.VF[0] != 0x02010100 {
		t.Fatalf("vshl -1 = 0x%08X, esperado 0x02010100", i.VF[0])
	}
	i = ejecutarCarril(t, 0xF2010402, nil, map[uint8]uint32{
		4: 0x04030201,
		2: 0x08080808, // 8: desplaza fuera todos los bits
	})
	if i.VF[0] != 0 {
		t.Fatalf("vshl 8 = 0x%08X, esperado 0", i.VF[0])
	}
}
