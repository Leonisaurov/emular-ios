package cpu

import (
	"math"
	"testing"

	"nucleo/core"
)

// Palabras NEON A32 reales del binario del IPA iPad, con la decodificación de
// referencia de capstone: registros d y operación.
func TestNEONA32Decodifica(t *testing.T) {
	casos := []struct {
		palabra    uint32
		desc       string
		op         int
		rd, rn, rm uint8
	}{
		{0xF2402D06, "vadd.f32 d18, d0, d6", vfpSumaVector, 36, 0, 12},
		{0xF2406D0A, "vadd.f32 d22, d0, d10", vfpSumaVector, 44, 0, 20},
		{0xF2416E23, "vceq.f32 d22, d1, d19", vfpComparaIgualVector, 44, 2, 38},
		{0xF2407D05, "vadd.f32 d23, d0, d5", vfpSumaVector, 46, 0, 10},
		{0xF2417D17, "vmla.f32 d23, d1, d7", vfpMlaVector, 46, 2, 14},
		{0xF2409D03, "vadd.f32 d25, d0, d3", vfpSumaVector, 50, 0, 6},
		{0xF247EE01, "vceq.f32 d30, d7, d1", vfpComparaIgualVector, 60, 14, 2},
	}
	for _, c := range casos {
		dec := (&Decodificador{}).Decodificar(c.palabra)
		if !dec.Valida || dec.Operacion != OperacionVFP || int(dec.Inmediato) != c.op ||
			dec.Rd != c.rd || dec.Rn != c.rn || dec.Rm != c.rm {
			t.Fatalf("%s (0x%08X): op=%d rd=%d rn=%d rm=%d válida=%v, esperado op=%d %d/%d/%d",
				c.desc, c.palabra, dec.Inmediato, dec.Rd, dec.Rn, dec.Rm, dec.Valida,
				c.op, c.rd, c.rn, c.rm)
		}
	}
}

func TestNEONA32Ejecuta(t *testing.T) {
	ejecutar := func(palabra uint32, vf map[uint8]float32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, v := range vf {
			i.VF[reg] = math.Float32bits(v)
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}

	// vadd.f32 d18, d0, d6: d18 = d0 + d6 en los dos carriles.
	i := ejecutar(0xF2402D06, map[uint8]float32{0: 1, 1: 2, 12: 10, 13: 20})
	if got := math.Float32frombits(i.VF[36]); got != 11 {
		t.Fatalf("d18 carril 0 = %v, esperado 11", got)
	}
	if got := math.Float32frombits(i.VF[37]); got != 22 {
		t.Fatalf("d18 carril 1 = %v, esperado 22", got)
	}

	// vmla.f32 d23, d1, d7: d23 += d1*d7.
	i = ejecutar(0xF2417D17, map[uint8]float32{2: 3, 14: 4, 46: 5})
	if got := math.Float32frombits(i.VF[46]); got != 17 {
		t.Fatalf("d23 = %v, esperado 17 (5+3*4)", got)
	}
}

// vadd/vsub enteros de NEON A32 (carriles i8/i16/i32), verificados con
// capstone: 0xF2460805 vadd.i8 d16,d6,d5; 0xF2560805 i16; 0xF2660805 i32;
// 0xF3460805 vsub.i8; 0xF3560805 vsub.i16; 0xF3660805 vsub.i32.
func TestNEONA32Entero(t *testing.T) {
	casos := []struct {
		palabra uint32
		desc    string
		op      int
		ancho   uint8
	}{
		{0xF2460805, "vadd.i8 d16, d6, d5", vfpSumaEnteraVector, 1},
		{0xF2560805, "vadd.i16 d16, d6, d5", vfpSumaEnteraVector, 2},
		{0xF2660805, "vadd.i32 d16, d6, d5", vfpSumaEnteraVector, 4},
		{0xF3460805, "vsub.i8 d16, d6, d5", vfpRestaEnteraVector, 1},
		{0xF3560805, "vsub.i16 d16, d6, d5", vfpRestaEnteraVector, 2},
		{0xF3660805, "vsub.i32 d16, d6, d5", vfpRestaEnteraVector, 4},
	}
	for _, c := range casos {
		dec := (&Decodificador{}).Decodificar(c.palabra)
		if !dec.Valida || dec.Operacion != OperacionVFP || int(dec.Inmediato) != c.op ||
			dec.Ancho != c.ancho || dec.Rd != 32 || dec.Rn != 12 || dec.Rm != 10 {
			t.Fatalf("%s (0x%08X): op=%d ancho=%d rd=%d rn=%d rm=%d válida=%v",
				c.desc, c.palabra, dec.Inmediato, dec.Ancho, dec.Rd, dec.Rn, dec.Rm, dec.Valida)
		}
	}

	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}

	// i8 con desbordamiento: 0xFF + 0x02 = 0x01 por byte.
	i := ejecutar(0xF2460805, map[uint8]uint32{12: 0xFFFFFFFF, 13: 0xFFFFFFFF, 10: 0x02020202, 11: 0x02020202})
	for reg := uint8(32); reg < 34; reg++ {
		if i.VF[reg] != 0x01010101 {
			t.Fatalf("vadd.i8 s%d = 0x%08X, esperado 0x01010101", reg, i.VF[reg])
		}
	}
	// i32: 0x7FFFFFFF + 1 = 0x80000000 y 0xFFFFFFFF + 2 = 0x00000001.
	i = ejecutar(0xF2660805, map[uint8]uint32{12: 0x7FFFFFFF, 13: 0xFFFFFFFF, 10: 1, 11: 2})
	if i.VF[32] != 0x80000000 || i.VF[33] != 0x00000001 {
		t.Fatalf("vadd.i32 = 0x%08X 0x%08X", i.VF[32], i.VF[33])
	}
	// i16: resta con préstamo entre carriles independientes.
	i = ejecutar(0xF3560805, map[uint8]uint32{12: 0x00010000, 10: 0x00020000})
	if i.VF[32] != 0xFFFF0000 {
		t.Fatalf("vsub.i16 = 0x%08X, esperado 0xFFFF0000", i.VF[32])
	}
}

// vmax/vmin/vhadd/vhsub enteros con signo (NEON A32), verificados con
// capstone: 0xF246060C vmax.s8 d16,d6,d12; 0xF2414613 vmin.s8 d20,d1,d3;
// 0xF2412002 vhadd.s8 d18,d1,d2; 0xF240020C vhsub.s8 d16,d0,d12.
func TestNEONA32MaxMinMedia(t *testing.T) {
	casos := []struct {
		palabra uint32
		desc    string
		op      int
	}{
		{0xF246060C, "vmax.s8 d16, d6, d12", vfpMaxEnteroVector},
		{0xF2414613, "vmin.s8 d20, d1, d3", vfpMinEnteroVector},
		{0xF2412002, "vhadd.s8 d18, d1, d2", vfpMediaSumaVector},
		{0xF240020C, "vhsub.s8 d16, d0, d12", vfpMediaRestaVector},
	}
	for _, c := range casos {
		dec := (&Decodificador{}).Decodificar(c.palabra)
		if !dec.Valida || dec.Operacion != OperacionVFP || int(dec.Inmediato) != c.op || dec.Ancho != 1 {
			t.Fatalf("%s (0x%08X): op=%d ancho=%d válida=%v", c.desc, c.palabra, dec.Inmediato, dec.Ancho, dec.Valida)
		}
	}

	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}

	// vmax.s8 con signo: -5 (0xFB) frente a 3 → 3; y -1 (0xFF) frente a -8 → -1.
	i := ejecutar(0xF246060C, map[uint8]uint32{12: 0x03FB03FB, 13: 0x03FB03FB, 24: 0xFFF8FFF8, 25: 0xFFF8FFF8})
	// max(-5,-8) = -5 (0xFB) y max(3,-1) = 3 en cada byte.
	if i.VF[32] != 0x03FB03FB || i.VF[33] != 0x03FB03FB {
		t.Fatalf("vmax.s8 = 0x%08X 0x%08X", i.VF[32], i.VF[33])
	}

	// vmin.s8: -5 frente a 3 → -5 (0xFB).
	i = ejecutar(0xF2414613, map[uint8]uint32{2: 0xFB, 6: 0x03})
	if i.VF[40] != 0xFB {
		t.Fatalf("vmin.s8 = 0x%08X, esperado 0xFB", i.VF[40])
	}

	// vhadd.s8 con negativos: (-5 + 3)>>1 = -1 (0xFF); (100 + 100)>>1 = 100.
	i = ejecutar(0xF2412002, map[uint8]uint32{2: 0xFB, 3: 0x64, 4: 0x03, 5: 0x64})
	if i.VF[36] != 0xFF || i.VF[37] != 0x64 {
		t.Fatalf("vhadd.s8 = 0x%08X 0x%08X, esperado 0xFF 0x64", i.VF[36], i.VF[37])
	}

	// vhsub.s8 d16, d0, d12: d12 empieza en s24 (dN = s2N). (3 - (-5))>>1 = 4.
	i = ejecutar(0xF240020C, map[uint8]uint32{0: 0x03, 24: 0xFB})
	if i.VF[32] != 0x04 {
		t.Fatalf("vhsub.s8 = 0x%08X, esperado 0x04", i.VF[32])
	}
}

// vrhadd.s8 y vmax/vmin.f32 (NEON A32), verificados con capstone:
// 0xF2420101 vrhadd.s8 d16,d2,d1; 0xF2000F06 vmax.f32 d0,d0,d6;
// 0xF2200F06 vmin.f32 d0,d0,d6.
func TestNEONA32RedondeoYMaxFloat(t *testing.T) {
	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}

	// vrhadd.s8 d16, d2, d1 = (a+b+1)>>1 con d2 = s4:s5 (a) y d1 = s2:s3 (b):
	// carril 0 (-5+3+1)>>1 = -1 (0xFF); carril 1 (3+5+1)>>1 = 4.
	i := ejecutar(0xF2420101, map[uint8]uint32{4: 0xFB, 5: 0x03, 2: 0x03, 3: 0x05})
	if i.VF[32] != 0xFF || i.VF[33] != 0x04 {
		t.Fatalf("vrhadd.s8 = 0x%08X 0x%08X, esperado 0xFF 0x04", i.VF[32], i.VF[33])
	}

	// vmax.f32 d0, d0, d6: max(1.5, -2.5) = 1.5.
	i = ejecutar(0xF2000F06, map[uint8]uint32{0: math.Float32bits(1.5), 1: math.Float32bits(7), 12: math.Float32bits(-2.5), 13: math.Float32bits(9)})
	if got := math.Float32frombits(i.VF[0]); got != 1.5 {
		t.Fatalf("vmax.f32 carril0 = %v, esperado 1.5", got)
	}
	if got := math.Float32frombits(i.VF[1]); got != 9 {
		t.Fatalf("vmax.f32 carril1 = %v, esperado 9", got)
	}

	// vmin.f32 d0, d0, d6: min(1.5, -2.5) = -2.5.
	i = ejecutar(0xF2200F06, map[uint8]uint32{0: math.Float32bits(1.5), 12: math.Float32bits(-2.5)})
	if got := math.Float32frombits(i.VF[0]); got != -2.5 {
		t.Fatalf("vmin.f32 = %v, esperado -2.5", got)
	}
}

// vsub.f32, vqadd.s8 y vabd.s8 (NEON A32), verificados con capstone:
// 0xF2200D06 vsub.f32 d0,d0,d6; 0xF2463030 vqadd.s8 d19,d6,d16;
// 0xF2483707 vabd.s8 d19,d8,d7.
func TestNEONA32SubSatDif(t *testing.T) {
	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}

	// vsub.f32 d0, d0, d6.
	i := ejecutar(0xF2200D06, map[uint8]uint32{0: math.Float32bits(1.5), 12: math.Float32bits(2)})
	if got := math.Float32frombits(i.VF[0]); got != -0.5 {
		t.Fatalf("vsub.f32 = %v, esperado -0.5", got)
	}

	// vqadd.s8 d19, d6, d16: 120+120 satura a 127; -100-100 satura a -128.
	i = ejecutar(0xF2463030, map[uint8]uint32{12: 0x78, 13: 0x9C, 32: 0x78, 33: 0x9C})
	if i.VF[38] != 0x7F || i.VF[39] != 0x80 {
		t.Fatalf("vqadd.s8 = 0x%08X 0x%08X, esperado 0x7F 0x80", i.VF[38], i.VF[39])
	}

	// vabd.s8 d19, d8, d7: |(-5) - 3| = 8 y |7 - (-2)| = 9.
	i = ejecutar(0xF2483707, map[uint8]uint32{16: 0xFB, 17: 0x07, 14: 0x03, 15: 0xFE})
	if i.VF[38] != 0x08 || i.VF[39] != 0x09 {
		t.Fatalf("vabd.s8 = 0x%08X 0x%08X, esperado 0x08 0x09", i.VF[38], i.VF[39])
	}
}

// vmax.u8 y vqsub.u8 (NEON A32), verificados con capstone:
// 0xF3404600 vmax.u8 d20,d0,d0; 0xF340429A vqsub.u8 d20,d16,d10.
func TestNEONA32MaxNaturalYQsub(t *testing.T) {
	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}

	// vmax.u8: 0xFF frente a 0x01 → 0xFF (sin signo; con signo sería 0x01).
	i := ejecutar(0xF3404600, map[uint8]uint32{0: 0xFF, 1: 0x80})
	if i.VF[40] != 0xFF {
		t.Fatalf("vmax.u8 = 0x%08X, esperado 0xFF", i.VF[40])
	}

	// vqsub.u8 d20, d16, d10: 3-5 satura a 0; 200-100 = 100.
	i = ejecutar(0xF340429A, map[uint8]uint32{32: 0x03, 33: 0xC8, 20: 0x05, 21: 0x64})
	if i.VF[40] != 0x00 || i.VF[41] != 0x64 {
		t.Fatalf("vqsub.u8 = 0x%08X 0x%08X, esperado 0x00 0x64", i.VF[40], i.VF[41])
	}
}

// vaba.s8, vqsub.s8 y vmin.u8 (NEON A32), verificados con capstone:
// 0xF240E738 vaba.s8 d30,d0,d24; 0xF240429A vqsub.s8 d20,d16,d10;
// 0xF3404610 vmin.u8 d20,d0,d0.
func TestNEONA32VabaQsubSMinU(t *testing.T) {
	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}

	// vaba.s8 d30, d0, d24: d30 += |d0 - d24|; |3-5|=2 y |-5-3|=8.
	i := ejecutar(0xF240E738, map[uint8]uint32{0: 0x03, 1: 0xFB, 48: 0x05, 49: 0x03, 60: 0x10, 61: 0x10})
	if i.VF[60] != 0x12 || i.VF[61] != 0x18 {
		t.Fatalf("vaba.s8 = 0x%08X 0x%08X, esperado 0x12 0x18", i.VF[60], i.VF[61])
	}

	// vqsub.s8 d20, d16, d10: 100-(-100) satura a 127; -100-100 satura a -128.
	i = ejecutar(0xF240429A, map[uint8]uint32{32: 0x64, 33: 0x9C, 20: 0x9C, 21: 0x64})
	if i.VF[40] != 0x7F || i.VF[41] != 0x80 {
		t.Fatalf("vqsub.s8 = 0x%08X 0x%08X, esperado 0x7F 0x80", i.VF[40], i.VF[41])
	}

	// vmin.u8 d20, d0, d1: mín sin signo(0xFF,0x01)=0x01 y mín(0x80,0xFF)=0x80
	// (con signo el primer carril daría 0xFF).
	// Un registro d son 8 bytes: los carriles 0..3 viven en la palabra sN y
	// los 4..7 en sN+1.
	i = ejecutar(0xF3404611, map[uint8]uint32{0: 0x80FF, 2: 0xFF01})
	if i.VF[40] != 0x8001 {
		t.Fatalf("vmin.u8 = 0x%08X, esperado 0x8001", i.VF[40])
	}
}

// vpmax/vpmin.f32 (NEON A32), verificados con capstone:
// 0xF3400F01 vpmax.f32 d16,d0,d1; 0xF3600F01 vpmin.f32 d16,d0,d1.
func TestNEONA32ParMaxMin(t *testing.T) {
	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}
	d0 := map[uint8]uint32{0: math.Float32bits(1), 1: math.Float32bits(5),
		2: math.Float32bits(-2), 3: math.Float32bits(9)}
	i := ejecutar(0xF3400F01, d0)
	if a, b := math.Float32frombits(i.VF[32]), math.Float32frombits(i.VF[33]); a != 5 || b != 9 {
		t.Fatalf("vpmax.f32 = %v,%v, esperado 5,9", a, b)
	}
	i = ejecutar(0xF3600F01, d0)
	if a, b := math.Float32frombits(i.VF[32]), math.Float32frombits(i.VF[33]); a != 1 || b != -2 {
		t.Fatalf("vpmin.f32 = %v,%v, esperado 1,-2", a, b)
	}
}

// NEON A32 con Q=1: 0xF2402D46 vadd.f32 q9,q0,q3 (4 carriles en d18..d21).
func TestNEONA32Q(t *testing.T) {
	dec := (&Decodificador{}).Decodificar(0xF2402D46)
	if !dec.Valida || !dec.Cuatro || dec.Rd != 36 || dec.Rn != 0 || dec.Rm != 12 {
		t.Fatalf("0xF2402D46: válida=%v cuatro=%v rd=%d rn=%d rm=%d", dec.Valida, dec.Cuatro, dec.Rd, dec.Rn, dec.Rm)
	}
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, 0xF2402D46)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	for k := uint8(0); k < 4; k++ {
		i.VF[k] = math.Float32bits(float32(k + 1))     // q0 = (1,2,3,4)
		i.VF[12+k] = math.Float32bits(float32(10 * k)) // q3 = (0,10,20,30)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	for k := uint8(0); k < 4; k++ {
		if got, esp := math.Float32frombits(i.VF[36+k]), float32(k+1)+float32(10*k); got != esp {
			t.Fatalf("q9 carril %d = %v, esperado %v", k, got, esp)
		}
	}
}

// Q=1 entero: 0xF2460846 vadd.i8 q8, q3, q3 (128 bits, 16 carriles i8).
func TestNEONA32QEntero(t *testing.T) {
	dec := (&Decodificador{}).Decodificar(0xF2460846)
	if !dec.Valida || !dec.Cuatro || dec.Rd != 32 || dec.Rn != 12 || dec.Rm != 12 || dec.Ancho != 1 {
		t.Fatalf("0xF2460846: válida=%v cuatro=%v rd=%d rn=%d rm=%d ancho=%d",
			dec.Valida, dec.Cuatro, dec.Rd, dec.Rn, dec.Rm, dec.Ancho)
	}
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, 0xF2460846)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	for k := uint8(0); k < 4; k++ {
		i.VF[12+k] = 0x04030201 + uint32(k)*0x04040404 // bytes 1..16
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	t.Logf("q8 = %08X %08X %08X %08X", i.VF[32], i.VF[33], i.VF[34], i.VF[35])
	esperado := []uint32{0x08060402, 0x100E0C0A, 0x18161412, 0x201E1C1A}
	for k := uint8(0); k < 4; k++ {
		if i.VF[32+k] != esperado[k] {
			t.Fatalf("q8 palabra %d = 0x%08X, esperado 0x%08X", k, i.VF[32+k], esperado[k])
		}
	}
}

// Lógicas NEON A32: 0xF2402110 vand d18,d0,d0 y sus variantes de opcode
// (bit 20 vbic, bit 21 vorr, bit 24 veor), verificadas con capstone.
func TestNEONA32Logicas(t *testing.T) {
	casos := []struct {
		palabra uint32
		desc    string
		op      int
	}{
		{0xF2402110, "vand d18, d0, d0", vfpAndVector},
		{0xF2502110, "vbic d18, d0, d0", vfpBicVector},
		{0xF2602110, "vorr d18, d0, d0", vfpOrrVector},
		{0xF3402110, "veor d18, d0, d0", vfpEorVector},
	}
	for _, c := range casos {
		dec := (&Decodificador{}).Decodificar(c.palabra)
		if !dec.Valida || int(dec.Inmediato) != c.op {
			t.Fatalf("%s (0x%08X): op=%d válida=%v", c.desc, c.palabra, dec.Inmediato, dec.Valida)
		}
	}
	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}
	// vbic d18, d0, d2: d0 &^ d2 (d2 = s4:s5).
	i := ejecutar(0xF2502112, map[uint8]uint32{0: 0xFF00FF00, 1: 0x12345678, 4: 0x0F0F0F0F, 5: 0xFFFFFFFF})
	if i.VF[36] != 0xF000F000 || i.VF[37] != 0x00000000 {
		t.Fatalf("vbic = 0x%08X 0x%08X", i.VF[36], i.VF[37])
	}
}

// vcge.s/vcgt.s (NEON A32), verificados con capstone:
// 0xF2402310 vcge.s8 d18,d0,d0; 0xF2402300 vcgt.s8 d18,d0,d0.
func TestNEONA32Comparaciones(t *testing.T) {
	casos := []struct {
		palabra uint32
		desc    string
		op      int
	}{
		{0xF2402310, "vcge.s8 d18, d0, d0", vfpComparaMayorIgualVector},
		{0xF2402300, "vcgt.s8 d18, d0, d0", vfpComparaMayorVector},
	}
	for _, c := range casos {
		dec := (&Decodificador{}).Decodificar(c.palabra)
		if !dec.Valida || int(dec.Inmediato) != c.op {
			t.Fatalf("%s (0x%08X): op=%d válida=%v", c.desc, c.palabra, dec.Inmediato, dec.Valida)
		}
	}
	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}
	// Casos sin ambigüedad: con ambos operandos iguales, vcgt no marca nada
	// y vcge marca todos los carriles.
	i := ejecutar(0xF2402312, map[uint8]uint32{0: 0x12345678, 1: 0x9ABCDEF0, 4: 0x12345678, 5: 0x9ABCDEF0})
	if i.VF[36] != 0xFFFFFFFF || i.VF[37] != 0xFFFFFFFF {
		t.Fatalf("vcge.s8 con iguales = 0x%08X 0x%08X, esperado 0xFFFFFFFF 0xFFFFFFFF", i.VF[36], i.VF[37])
	}
	i = ejecutar(0xF2402302, map[uint8]uint32{0: 0x12345678, 1: 0x9ABCDEF0, 4: 0x12345678, 5: 0x9ABCDEF0})
	if i.VF[36] != 0 || i.VF[37] != 0 {
		t.Fatalf("vcgt.s8 con iguales = 0x%08X 0x%08X, esperado 0", i.VF[36], i.VF[37])
	}
}

// VMOV entre registro del núcleo y carril escalar de NEON:
// 0xEE194B10 vmov.32 r4, d9[0] y 0xEE394B10 vmov.32 r4, d9[1] (bit 21).
func TestNEONA32MovDesdeCarril(t *testing.T) {
	ejecutar := func(palabra uint32, vf map[uint8]uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		for reg, b := range vf {
			i.VF[reg] = b
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}
	i := ejecutar(0xEE194B10, map[uint8]uint32{18: 0x11111111, 19: 0x22222222})
	if i.Registros.R[4] != 0x11111111 {
		t.Fatalf("r4 = 0x%X, esperado 0x11111111", i.Registros.R[4])
	}
	i = ejecutar(0xEE394B10, map[uint8]uint32{18: 0x11111111, 19: 0x22222222})
	if i.Registros.R[4] != 0x22222222 {
		t.Fatalf("r4 = 0x%X, esperado 0x22222222", i.Registros.R[4])
	}
}

// VMOV con inmediato modificado de NEON. Palabras verificadas con capstone:
// 0xF280FA10 vmov.i16 d15, #0; 0xF2800011 vmov.i32 d0, #1;
// 0xF2800811 vmov.i16 d0, #1; 0xF2800E11 vmov.i8 d0, #1.
func TestNEONA32MovInmediato(t *testing.T) {
	ejecutar := func(palabra uint32) *Interpretador {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return i
	}
	i := ejecutar(0xF280FA10) // vmov.i16 d15, #0
	if i.VF[30] != 0 || i.VF[31] != 0 {
		t.Fatalf("vmov.i16 d15,#0 = 0x%08X 0x%08X", i.VF[30], i.VF[31])
	}
	i = ejecutar(0xF2800011) // vmov.i32 d0, #1
	if i.VF[0] != 1 || i.VF[1] != 1 {
		t.Fatalf("vmov.i32 d0,#1 = 0x%08X 0x%08X", i.VF[0], i.VF[1])
	}
	i = ejecutar(0xF2800811) // vmov.i16 d0, #1
	if i.VF[0] != 0x00010001 || i.VF[1] != 0x00010001 {
		t.Fatalf("vmov.i16 d0,#1 = 0x%08X 0x%08X", i.VF[0], i.VF[1])
	}
	i = ejecutar(0xF2800E11) // vmov.i8 d0, #1
	if i.VF[0] != 0x01010101 || i.VF[1] != 0x01010101 {
		t.Fatalf("vmov.i8 d0,#1 = 0x%08X 0x%08X", i.VF[0], i.VF[1])
	}
}

// VPMAX entero por pares: 0xF2402A07 vpmax.s8 d18, d0, d7.
func TestNEONA32ParEntero(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, 0xF2402A07)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	// d0 = bytes 1..8, d7 = bytes 13..20.
	i.VF[0], i.VF[1] = 0x04030201, 0x08070605
	i.VF[14], i.VF[15] = 0x100F0E0D, 0x14131211
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	// Pares de d0: max(1,2)=2, max(3,4)=4, max(5,6)=6, max(7,8)=8.
	// Pares de d7: max(13,14)=14, max(15,16)=16, max(17,18)=18, max(19,20)=20.
	if i.VF[36] != 0x08060402 || i.VF[37] != 0x1412100E {
		t.Fatalf("vpmax.s8 = 0x%08X 0x%08X, esperado 0x08060402 0x1412100E", i.VF[36], i.VF[37])
	}
}

// VHADD con Q=1: 0xF248E062 vhadd.s8 q15, q4, q9 (dos mitades de 64 bits).
func TestNEONA32QMedia(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, 0xF248E062)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	// q4 = d8:d9, q9 = d18:d19, q15 = d30:d31.
	i.VF[16], i.VF[17], i.VF[18], i.VF[19] = 0x02, 0x06, 0x0A, 0x0C
	i.VF[36], i.VF[37], i.VF[38], i.VF[39] = 0x04, 0x02, 0x02, 0x04
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	// Cada sN es una palabra: con carriles i8, sN cubre los carriles 4N..4N+3.
	if i.VF[60] != 0x00000003 || i.VF[61] != 0x00000004 ||
		i.VF[62] != 0x00000006 || i.VF[63] != 0x00000008 {
		t.Fatalf("vhadd.s8 q15 = %08X %08X %08X %08X, esperado 3 4 6 8",
			i.VF[60], i.VF[61], i.VF[62], i.VF[63])
	}
}

// VPADD entero por pares: 0xF2002B12 vpadd.i8 d2, d0, d2.
func TestNEONA32ParSuma(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, 0xF2002B12)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.VF[0], i.VF[1] = 0x04030201, 0x08070605
	i.VF[4], i.VF[5] = 0x100F0E0D, 0x14131211
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	if i.VF[4] != 0x0F0B0703 || i.VF[5] != 0x27231F1B {
		t.Fatalf("vpadd.i8 = 0x%08X 0x%08X, esperado 0x0F0B0703 0x27231F1B", i.VF[4], i.VF[5])
	}
}

// VPADD.f32: 0xF3000D06 vpadd.f32 d0, d0, d6 (verificado con capstone).
func TestNEONA32ParSumaFloat(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, 0xF3000D06)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.VF[0], i.VF[1] = math.Float32bits(1.5), math.Float32bits(2.5)
	i.VF[12], i.VF[13] = math.Float32bits(-1), math.Float32bits(4)
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	if got := math.Float32frombits(i.VF[0]); got != 4 {
		t.Fatalf("d0 carril 0 = %v, esperado 4", got)
	}
	if got := math.Float32frombits(i.VF[1]); got != 3 {
		t.Fatalf("d0 carril 1 = %v, esperado 3", got)
	}
}

// VHADD sin signo: 0xF3412002 vhadd.u8 d18, d1, d2 (bit 24 = U).
func TestNEONA32MediaSinSigno(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, 0xF3412002)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.VF[2], i.VF[4] = 0xFB, 0x03
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	if i.VF[36] != 0x7F {
		t.Fatalf("vhadd.u8 = 0x%X, esperado 0x7F (127)", i.VF[36])
	}
}

// TestNEONThumbReconstruccion usa palabras realmente ejecutadas (orden de
// memoria correcto) para validar la reconstrucción NEON de Thumb:
//   0x5D07EF06 vadd.f32 d5, d6, d7
//   0x7D07EF05 vadd.f32 d7, d5, d7
func TestNEONThumbReconstruccion(t *testing.T) {
	casos := []struct {
		palabra    uint32
		rd, rn, rm uint8 // índices s = d*2
	}{
		{0x5D07EF06, 10, 12, 14},
		{0x7D07EF05, 14, 10, 14},
	}
	for _, c := range casos {
		d := (&Decodificador{Thumb: true}).Decodificar(c.palabra)
		if int(d.Inmediato) != vfpSumaVector || d.Rd != c.rd || d.Rn != c.rn || d.Rm != c.rm {
			t.Fatalf("0x%08X: op=%d rd=%d rn=%d rm=%d, esperado vadd %d/%d/%d",
				c.palabra, d.Inmediato, d.Rd, d.Rn, d.Rm, c.rd, c.rn, c.rm)
		}
	}
}
