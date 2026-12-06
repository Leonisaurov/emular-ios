package cpu

import (
	"math"
	"testing"
)

// TestVFPFma cubre VFMA/VFMS/VFNMA/VFNMS en simple, doble y media precisión.
// Palabras verificadas con capstone:
//
//	0xEEA10A02 vfma.f32 s0,s2,s4
//	0xEEA10A42 vfms.f32
//	0xEE910A02 vfnms.f32
//	0xEE910A42 vfnma.f32
//	0xEEA10B02 vfma.f64 d0,d1,d2
//	0xEEA10902 vfma.f16 s0,s2,s4
func TestVFPFma(t *testing.T) {
	f := func(v float32) uint32 { return math.Float32bits(v) }
	casos := []struct {
		palabra uint32
		espera  float64
	}{
		{0xEEA10A02, 7},  // 1 + 2*3
		{0xEEA10A42, -5}, // 1 - 2*3
		{0xEE910A02, 5},  // 2*3 - 1
		{0xEE910A42, -7}, // -(1 + 2*3)
	}
	for _, c := range casos {
		i := ejecutarCarril(t, c.palabra, nil, map[uint8]uint32{0: f(1), 2: f(2), 4: f(3)})
		if got := float64(math.Float32frombits(i.VF[0])); got != c.espera {
			t.Fatalf("0x%08X = %v, esperado %v", c.palabra, got, c.espera)
		}
	}

	d := func(v float64) (uint32, uint32) {
		b := math.Float64bits(v)
		return uint32(b), uint32(b >> 32)
	}
	lo0, hi0 := d(1)
	lo1, hi1 := d(2)
	lo2, hi2 := d(3)
	i := ejecutarCarril(t, 0xEEA10B02, nil, map[uint8]uint32{
		0: lo0, 1: hi0, 2: lo1, 3: hi1, 4: lo2, 5: hi2,
	})
	if got := math.Float64frombits(uint64(i.VF[0]) | uint64(i.VF[1])<<32); got != 7 {
		t.Fatalf("vfma.f64 = %v, esperado 7", got)
	}

	i = ejecutarCarril(t, 0xEEA10902, nil, map[uint8]uint32{
		0: 0xFFFF0000, 2: 0x3C00, 4: 0x4000, // 0 + 1*2
	})
	if i.VF[0] != 0xFFFF4000 {
		t.Fatalf("vfma.f16 = 0x%08X, esperado 0xFFFF4000 (2.0)", i.VF[0])
	}
}
