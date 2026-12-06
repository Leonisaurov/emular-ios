package cpu

import "testing"

// TestNEONA32LargasAcumulan cubre VMLAL/VABAL, que acumulan sobre un destino Q.
// Palabras verificadas con capstone:
//
//	0xF2804801 vmlal.s8 q2, d0, d1
//	0xF2904501 vabal.s16 q2, d0, d1
//	0xF3804801 vmlal.u8 q2, d0, d1
func TestNEONA32LargasAcumulan(t *testing.T) {
	// d0 = 2 y d1 = 3 por byte; destino = 1 por media palabra -> 1+6 = 7.
	i := ejecutarCarril(t, 0xF2804801, nil, map[uint8]uint32{
		0: 0x02020202, 1: 0x02020202,
		2: 0x03030303, 3: 0x03030303,
		8: 0x00010001, 9: 0x00010001, 10: 0x00010001, 11: 0x00010001,
	})
	for k := uint8(8); k < 12; k++ {
		if i.VF[k] != 0x00070007 {
			t.Fatalf("vmlal q2[%d] = 0x%08X, esperado 0x00070007", k-8, i.VF[k])
		}
	}

	// vabal.s16: |5-2| = 3, más 1 previo = 4; el segundo carril |0-0| = 0 + 1.
	i = ejecutarCarril(t, 0xF2904501, nil, map[uint8]uint32{
		0: 0x00050005, 2: 0x00020002,
		8: 0x00010001,
	})
	if i.VF[8] != 0x00010004 {
		t.Fatalf("vabal q2[0] = 0x%08X, esperado 0x00010004", i.VF[8])
	}

	// Con U, la extensión es natural: 0xFF * 0x02 = 0x1FE (no -1*2).
	i = ejecutarCarril(t, 0xF3804801, nil, map[uint8]uint32{
		0: 0xFFFFFFFF, 1: 0xFFFFFFFF,
		2: 0x02020202, 3: 0x02020202,
		8: 0, 9: 0, 10: 0, 11: 0,
	})
	if i.VF[8] != 0x01FE01FE {
		t.Fatalf("vmlal.u8 q2[0] = 0x%08X, esperado 0x01FE01FE", i.VF[8])
	}
}
