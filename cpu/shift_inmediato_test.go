package cpu

import "testing"

// TestNEONA32VrshrVrsra cubre VRSHR/VRSRA con esize deducido de L:imm6 según
// ARM ARM. Palabras verificadas con capstone:
//
//	0xF28F0211 vrshr.s8 d0,d1,#1
//	0xF38F0211 vrshr.u8 d0,d1,#1
//	0xF28F0311 vrsra.s8 d0,d1,#1
//	0xF2EA2295 vrshr.s64 d18,d5,#0x16
func TestNEONA32VrshrVrsra(t *testing.T) {
	// Con signo, -3 redondea a -1; sin signo el mismo byte (253) a 127.
	i := ejecutarCarril(t, 0xF28F0211, nil, map[uint8]uint32{2: 0xFDFDFDFD})
	if i.VF[0] != 0xFFFFFFFF {
		t.Fatalf("vrshr.s8 = 0x%08X, esperado 0xFFFFFFFF (-1)", i.VF[0])
	}
	i = ejecutarCarril(t, 0xF38F0211, nil, map[uint8]uint32{2: 0xFDFDFDFD})
	if i.VF[0] != 0x7F7F7F7F {
		t.Fatalf("vrshr.u8 = 0x%08X, esperado 0x7F7F7F7F", i.VF[0])
	}
	// VRSRA acumula: (3+1)>>1 = 2, más 1 previo = 3.
	i = ejecutarCarril(t, 0xF28F0311, nil, map[uint8]uint32{0: 0x01010101, 2: 0x03030303})
	if i.VF[0] != 0x03030303 {
		t.Fatalf("vrsra.s8 = 0x%08X, esperado 0x03030303", i.VF[0])
	}
	// 64 bits: 2^22 redondea a 1; -2^23 a -2.
	i = ejecutarCarril(t, 0xF2EA2295, nil, map[uint8]uint32{10: 0x00400000, 11: 0})
	if i.VF[36] != 1 || i.VF[37] != 0 {
		t.Fatalf("vrshr.s64(2^22) = %08X %08X, esperado 1", i.VF[37], i.VF[36])
	}
	i = ejecutarCarril(t, 0xF2EA2295, nil, map[uint8]uint32{10: 0xFF800000, 11: 0xFFFFFFFF})
	if i.VF[36] != 0xFFFFFFFE || i.VF[37] != 0xFFFFFFFF {
		t.Fatalf("vrshr.s64(-2^23) = %08X %08X, esperado -2", i.VF[37], i.VF[36])
	}
}
