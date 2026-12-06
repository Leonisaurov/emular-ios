package cpu

import "testing"

// TestNEONA32VqaddSaturacion: la forma .u satura en 0xFF y la .s en el máximo
// con signo. Palabras verificadas con capstone:
//
//	0xF3010012 vqadd.u8 d0, d1, d2
//	0xF2010012 vqadd.s8 d0, d1, d2
func TestNEONA32VqaddSaturacion(t *testing.T) {
	vf := map[uint8]uint32{2: 0xF0, 4: 0x20}
	if i := ejecutarCarril(t, 0xF3010012, nil, vf); i.VF[0]&0xFF != 0xFF {
		t.Fatalf("vqadd.u8 = 0x%X, esperado 0xFF (saturación)", i.VF[0]&0xFF)
	}
	if i := ejecutarCarril(t, 0xF2010012, nil, vf); i.VF[0]&0xFF != 0x10 {
		t.Fatalf("vqadd.s8 = 0x%X, esperado 0x10 (-16+32)", i.VF[0]&0xFF)
	}
}

// TestNEONA32Vtst: 0xF2412898 vtst.8 d18, d17, d8; por byte, todo unos si
// (a & b) != 0.
func TestNEONA32Vtst(t *testing.T) {
	i := ejecutarCarril(t, 0xF2412898, nil, map[uint8]uint32{
		34: 0x0F0F0F0F, 35: 0,
		16: 0x00FF00FF, 17: 0xFFFFFFFF,
	})
	if i.VF[36] != 0x00FF00FF {
		t.Fatalf("vtst.8 d18[31:0] = 0x%08X, esperado 0x00FF00FF", i.VF[36])
	}
	if i.VF[37] != 0 {
		t.Fatalf("vtst.8 d18[63:32] = 0x%08X, esperado 0", i.VF[37])
	}
}
