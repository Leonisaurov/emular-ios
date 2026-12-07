package cpu

import (
	"math"
	"testing"
)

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

// TestNEONA32VorrInmediato: 0xF2830115 vorr.i32 d0,#0x35 y 0xF2830915
// vorr.i16 d0,#0x35; el inmediato se replica y se OR con el valor previo.
func TestNEONA32VorrInmediato(t *testing.T) {
	const h = uint32(0x35)
	i := ejecutarCarril(t, 0xF2830115, nil, map[uint8]uint32{0: 0x10000, 1: 0})
	if i.VF[0] != 0x10000|h || i.VF[1] != h {
		t.Fatalf("vorr.i32: d0 = %08X %08X", i.VF[1], i.VF[0])
	}
	rep16 := h | h<<16
	i = ejecutarCarril(t, 0xF2830915, nil, map[uint8]uint32{0: 0x80000, 1: 0})
	if i.VF[0] != 0x80000|rep16 || i.VF[1] != rep16 {
		t.Fatalf("vorr.i16: d0 = %08X %08X, esperado %08X %08X",
			i.VF[1], i.VF[0], rep16, 0x80000|rep16)
	}
}

// TestNEONA32Vqsub64: 0xF2310212 vqsub.s64 d0,d1,d2 y 0xF3310212 vqsub.u64.
func TestNEONA32Vqsub64(t *testing.T) {
	// 100 - 30 = 70.
	i := ejecutarCarril(t, 0xF2310212, nil, map[uint8]uint32{2: 100, 4: 30})
	if i.VF[0] != 70 || i.VF[1] != 0 {
		t.Fatalf("vqsub.s64 = %08X %08X, esperado 70", i.VF[1], i.VF[0])
	}
	// MinInt64 - 1 satura en MinInt64.
	i = ejecutarCarril(t, 0xF2310212, nil, map[uint8]uint32{2: 0, 3: 0x80000000, 4: 1})
	if i.VF[0] != 0 || i.VF[1] != 0x80000000 {
		t.Fatalf("vqsub.s64 min = %08X %08X", i.VF[1], i.VF[0])
	}
	// MaxInt64 - (-1) satura en MaxInt64.
	i = ejecutarCarril(t, 0xF2310212, nil, map[uint8]uint32{
		2: 0xFFFFFFFF, 3: 0x7FFFFFFF, 4: 0xFFFFFFFF, 5: 0xFFFFFFFF,
	})
	if i.VF[0] != 0xFFFFFFFF || i.VF[1] != 0x7FFFFFFF {
		t.Fatalf("vqsub.s64 max = %08X %08X", i.VF[1], i.VF[0])
	}
	// 0u - 1u satura en 0.
	i = ejecutarCarril(t, 0xF3310212, nil, map[uint8]uint32{2: 0, 4: 1})
	if i.VF[0] != 0 || i.VF[1] != 0 {
		t.Fatalf("vqsub.u64 = %08X %08X, esperado 0", i.VF[1], i.VF[0])
	}
	// 2^32 - 1 = 0xFFFFFFFF con préstamo entre palabras.
	i = ejecutarCarril(t, 0xF3310212, nil, map[uint8]uint32{2: 0, 3: 1, 4: 1})
	if i.VF[0] != 0xFFFFFFFF || i.VF[1] != 0 {
		t.Fatalf("vqsub.u64 prestamo = %08X %08X", i.VF[1], i.VF[0])
	}
}

// TestNEONA32VcgtVcgeSinSigno: la máscara antigua incluía U y sólo casaba con
// signo. Palabras verificadas con capstone:
//
//	0xF3010302 vcgt.u8 d0,d1,d2
//	0xF3010312 vcge.u8 d0,d1,d2
func TestNEONA32VcgtVcgeSinSigno(t *testing.T) {
	// 0x80 frente a 0x7F: sin signo es mayor; con signo no.
	i := ejecutarCarril(t, 0xF3010302, nil, map[uint8]uint32{2: 0x80808080, 4: 0x7F7F7F7F})
	if i.VF[0] != 0xFFFFFFFF {
		t.Fatalf("vcgt.u8 = 0x%08X, esperado 0xFFFFFFFF", i.VF[0])
	}
	i = ejecutarCarril(t, 0xF2010302, nil, map[uint8]uint32{2: 0x80808080, 4: 0x7F7F7F7F})
	if i.VF[0] != 0 {
		t.Fatalf("vcgt.s8 = 0x%08X, esperado 0", i.VF[0])
	}
	// Igualdad: vcge.u8 es cierto, vcgt.u8 no.
	i = ejecutarCarril(t, 0xF3010312, nil, map[uint8]uint32{2: 0x10101010, 4: 0x10101010})
	if i.VF[0] != 0xFFFFFFFF {
		t.Fatalf("vcge.u8 = 0x%08X, esperado 0xFFFFFFFF", i.VF[0])
	}
	i = ejecutarCarril(t, 0xF3010302, nil, map[uint8]uint32{2: 0x10101010, 4: 0x10101010})
	if i.VF[0] != 0 {
		t.Fatalf("vcgt.u8 (iguales) = 0x%08X, esperado 0", i.VF[0])
	}
}

// TestNEONA32VmovF32Inmediato: cmode 1111 con op=0 es VMOV.F32 (ARM ARM),
// 0xF2820F13 (capstone: vmov.f32 d0, #9.5) tiene imm8=0x23: la misma
// expansión que el banco VFP (0xEEB20A03 = 9.5) replicada.
func TestNEONA32VmovF32Inmediato(t *testing.T) {
	i := ejecutarCarril(t, 0xF2820F13, nil, nil)
	if got := math.Float32frombits(i.VF[0]); got != 9.5 {
		t.Fatalf("VMOV.F32 inmediato = %v, esperado 9.5", got)
	}
	if i.VF[1] != i.VF[0] {
		t.Fatalf("VMOV.F32 no replicó: %08X %08X", i.VF[1], i.VF[0])
	}
}
