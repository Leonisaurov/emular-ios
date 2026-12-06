package cpu

import (
	"math"
	"testing"
)

func bits64(v float64) (uint32, uint32) {
	b := math.Float64bits(v)
	return uint32(b), uint32(b >> 32)
}

// TestVCMPRegistros cubre VCMP.F32/F64 cuando los registros no son consecutivos
// (bits D/M/N puestos), que antes no casaban con la máscara:
//
//	0xEEB44A64 vcmp.f32 s8, s9
//	0xEEF40B40 vcmp.f64 d16, d0
func TestVCMPRegistros(t *testing.T) {
	i := ejecutarCarril(t, 0xEEB44A64, nil, map[uint8]uint32{
		8: math.Float32bits(1), 9: math.Float32bits(2),
	})
	if i.VFPS&FlagN == 0 {
		t.Fatalf("1 < 2: VFPS=0x%X, esperado N", i.VFPS)
	}
	i = ejecutarCarril(t, 0xEEB44A64, nil, map[uint8]uint32{
		8: math.Float32bits(2), 9: math.Float32bits(1),
	})
	if i.VFPS&FlagN != 0 || i.VFPS&FlagC == 0 {
		t.Fatalf("2 > 1: VFPS=0x%X, esperado C sin N", i.VFPS)
	}

	lo1, hi1 := bits64(1)
	lo2, hi2 := bits64(2)
	i = ejecutarCarril(t, 0xEEF40B40, nil, map[uint8]uint32{
		32: lo1, 33: hi1, 0: lo2, 1: hi2,
	})
	if i.VFPS&FlagN == 0 {
		t.Fatalf("d16 < d0: VFPS=0x%X, esperado N", i.VFPS)
	}
}

// TestVNEG64: 0xEEB10B40 vneg.f64 d0, d0.
func TestVNEG64(t *testing.T) {
	lo, hi := bits64(2.5)
	i := ejecutarCarril(t, 0xEEB10B40, nil, map[uint8]uint32{0: lo, 1: hi})
	got := math.Float64frombits(uint64(i.VF[0]) | uint64(i.VF[1])<<32)
	if got != -2.5 {
		t.Fatalf("vneg.f64 = %v, esperado -2.5", got)
	}
}
