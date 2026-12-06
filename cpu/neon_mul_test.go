package cpu

import "testing"

// TestNEONA32MulEntera cubre vmul/vmla/vmls enteros por carril con aritmética
// modular. Palabras verificadas con capstone:
//
//	0xF2010912 vmul.i8 d0, d1, d2
//	0xF2010902 vmla.i8 d0, d1, d2
//	0xF3010902 vmls.i8 d0, d1, d2
//	0xF2110912 vmul.i16 d0, d1, d2
func TestNEONA32MulEntera(t *testing.T) {
	// 0x10*0x10 = 0x100 se trunca a 8 bits: 0.
	if i := ejecutarCarril(t, 0xF2010912, nil, map[uint8]uint32{
		2: 0x10101010, 4: 0x10101010,
	}); i.VF[0] != 0 {
		t.Fatalf("vmul.i8 = 0x%08X, esperado 0", i.VF[0])
	}
	if i := ejecutarCarril(t, 0xF2010902, nil, map[uint8]uint32{
		0: 0x01010101, 2: 0x02020202, 4: 0x03030303,
	}); i.VF[0] != 0x07070707 {
		t.Fatalf("vmla.i8 = 0x%08X, esperado 0x07070707", i.VF[0])
	}
	if i := ejecutarCarril(t, 0xF3010902, nil, map[uint8]uint32{
		0: 0x01010101, 2: 0x02020202, 4: 0x03030303,
	}); i.VF[0] != 0xFBFBFBFB {
		t.Fatalf("vmls.i8 = 0x%08X, esperado 0xFBFBFBFB", i.VF[0])
	}
	if i := ejecutarCarril(t, 0xF2110912, nil, map[uint8]uint32{
		2: 0x00001000, 4: 0x00000010,
	}); i.VF[0] != 0 {
		t.Fatalf("vmul.i16 = 0x%08X, esperado 0 (0x10000 truncado)", i.VF[0])
	}
}
