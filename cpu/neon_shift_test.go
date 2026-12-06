package cpu

import (
	"math"
	"testing"
)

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

// TestNEONA32VrshlRegistro: 0xF2010502 vrshl.s8 d0, d2, d1; al desplazar a la
// derecha redondea (suma media unidad antes de desplazar).
func TestNEONA32VrshlRegistro(t *testing.T) {
	i := ejecutarCarril(t, 0xF2010502, nil, map[uint8]uint32{
		4: 0x07050301, // d2: bytes 01 03 05 07
		2: 0xFFFFFFFF, // d1: -1
	})
	// (1+1)>>1=1, (3+1)>>1=2, (5+1)>>1=3, (7+1)>>1=4.
	if i.VF[0] != 0x04030201 {
		t.Fatalf("vrshl -1 = 0x%08X, esperado 0x04030201", i.VF[0])
	}
}

// TestNEONA32VqrshlRegistro: 0xF2010512 vqrshl.s8 d0,d2,d1 y 0xF3010512 .u8;
// desplaza con redondeo y satura al rango del carril.
func TestNEONA32VqrshlRegistro(t *testing.T) {
	// 0x7F << 1 desborda un i8: satura en 0x7F; como u8 cabe en 0xFE.
	i := ejecutarCarril(t, 0xF2010512, nil, map[uint8]uint32{4: 0x7F, 2: 0x01})
	if i.VF[0]&0xFF != 0x7F {
		t.Fatalf("vqrshl.s8 = 0x%X, esperado 0x7F (saturado)", i.VF[0]&0xFF)
	}
	i = ejecutarCarril(t, 0xF3010512, nil, map[uint8]uint32{4: 0x7F, 2: 0x01})
	if i.VF[0]&0xFF != 0xFE {
		t.Fatalf("vqrshl.u8 = 0x%X, esperado 0xFE", i.VF[0]&0xFF)
	}
	// A la derecha redondea igual que vrshl: (7+1)>>1 = 4.
	i = ejecutarCarril(t, 0xF2010512, nil, map[uint8]uint32{4: 0x07, 2: 0xFF})
	if i.VF[0]&0xFF != 0x04 {
		t.Fatalf("vqrshl.s8 -1 = 0x%X, esperado 0x04", i.VF[0]&0xFF)
	}
}

// TestNEONA32Vrecps: 0xF2000F10 vrecps.f32 d0, d0, d0; por carril 2 - a*b.
func TestNEONA32Vrecps(t *testing.T) {
	i := ejecutarCarril(t, 0xF2000F10, nil, map[uint8]uint32{
		0: math.Float32bits(2), 1: math.Float32bits(4),
	})
	if got := math.Float32frombits(i.VF[0]); got != -2 {
		t.Fatalf("carril 0 = %v, esperado -2", got)
	}
	if got := math.Float32frombits(i.VF[1]); got != -14 {
		t.Fatalf("carril 1 = %v, esperado -14", got)
	}
}

// TestNEONA32Vsubhn: 0xF2820604 vsubhn.i16 d0, q1, q2; por elemento de 32
// bits, la mitad alta de la diferencia.
func TestNEONA32Vsubhn(t *testing.T) {
	i := ejecutarCarril(t, 0xF2820604, nil, map[uint8]uint32{
		4: 0x00030001, 5: 0x00070005, 6: 0x000B0009, 7: 0x000F000D, // q1
		8: 0x00010001, 9: 0x00010001, 10: 0x00010001, 11: 0x00010001, // q2
	})
	if i.VF[0] != 0x00060002 || i.VF[1] != 0x000E000A {
		t.Fatalf("vsubhn d0 = %08X %08X", i.VF[1], i.VF[0])
	}
}
