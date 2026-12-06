package cpu

import (
	"math"
	"testing"

	"nucleo/core"
)

// VADD.F32 s0, s1, s2: Vd=0, D=0, Vn=0, N=1 (s1), Vm=1, M=0 (s2).
const vfpVaddS0S1S2 uint32 = 0xEE300A81

// VADD.F32 s1, s2, s3: Vd=0, D=1 (s1), Vn=1, N=0 (s2), Vm=1, M=1 (s3).
const vfpVaddS1S2S3 uint32 = 0xEE710A21

// Los bits N/M/D son el bit bajo del índice de registro s (Sn=(Vn<<1)|N).
// Antes se colocaban en el bit 5, así que cualquier registro impar se leía
// como fuera del banco (0) y el destino impar escribía en su vecino par.
func TestVFPEscalarDecodificaRegistrosImpar(t *testing.T) {
	casos := []struct {
		palabra    uint32
		rd, rn, rm uint8
	}{
		{vfpVaddS0S1S2, 0, 1, 2},
		{vfpVaddS1S2S3, 1, 2, 3},
	}
	for _, c := range casos {
		dec := (&Decodificador{}).Decodificar(c.palabra)
		if !dec.Valida || dec.Inmediato != uint32(vfpSumaEscalar) ||
			dec.Rd != c.rd || dec.Rn != c.rn || dec.Rm != c.rm {
			t.Fatalf("0x%08X decodificada r=%d,%d,%d op=%d válida=%v, esperado r=%d,%d,%d vadd",
				c.palabra, dec.Rd, dec.Rn, dec.Rm, dec.Inmediato, dec.Valida, c.rd, c.rn, c.rm)
		}
	}
}

func TestVFPEscalarSumaConRegistrosImpar(t *testing.T) {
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
			t.Fatalf("Paso: %v", err)
		}
		return i
	}

	i := ejecutar(vfpVaddS0S1S2, map[uint8]float32{1: 1.5, 2: 2.5})
	if v := math.Float32frombits(i.VF[0]); v != 4 {
		t.Fatalf("s0 = %v, esperado 4 (s1+s2)", v)
	}

	i = ejecutar(vfpVaddS1S2S3, map[uint8]float32{2: 2, 3: 3})
	if v := math.Float32frombits(i.VF[1]); v != 5 {
		t.Fatalf("s1 = %v, esperado 5 (s2+s3)", v)
	}
}

// VDIV.F64 usa los mismos campos que VDIV.F32: Vd en bits[15:12] y Vn en
// bits[19:16]. 0xEE871B06 es VDIV.F64 d1, d7, d6.
func TestVFPDivision64Campos(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, 0xEE871B06)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	ponerDoble := func(reg uint8, v float64) {
		bits := math.Float64bits(v)
		i.VF[reg], i.VF[reg+1] = uint32(bits), uint32(bits>>32)
	}
	ponerDoble(14, 26) // d7
	ponerDoble(12, 13) // d6
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	d1 := math.Float64frombits(uint64(i.VF[2]) | uint64(i.VF[3])<<32)
	if d1 != 2 {
		t.Fatalf("d1 = %v, esperado 2 (d7/d6 = 26/13)", d1)
	}
}

// Mapeo de campos de las conversiones VFP, verificado con capstone:
//
//	operando en Vm: s = (Vm<<1)|M (M=bit5); doble Dm = M:Vm -> s base (M<<5)|(Vm<<1)
//	destino en Vd:  s = (Vd<<1)|D (D=bit22); doble Dd = D:Vd -> s base (D<<5)|(Vd<<1)
func TestVFPConversionCampos(t *testing.T) {
	casos := []struct {
		palabra    uint32
		desc       string
		rd, rn, rm uint8
	}{
		{0xEEB77AC7, "vcvt.f64.f32 d7, s14", 14, 0, 14},
		{0xEEF77AC7, "vcvt.f64.f32 d23, s14 (D)", 46, 0, 14},
		{0xEEB77AE7, "vcvt.f64.f32 d7, s15 (M)", 14, 0, 15},
		{0xEEB77BC6, "vcvt.f32.f64 s14, d6", 14, 0, 12},
		{0xEEF77BC6, "vcvt.f32.f64 s15, d6 (D)", 15, 0, 12},
		{0xEEB77BE6, "vcvt.f32.f64 s14, d22 (M)", 14, 0, 44},
		{0xEEBD0BC0, "vcvt.s32.f64 s0, d0", 0, 0, 0},
		{0xEEBD0BC1, "vcvt.s32.f64 s0, d1", 0, 0, 2},
		{0xEEBC0BC0, "vcvt.u32.f64 s0, d0", 0, 0, 0},
		{0xEEBC0BE0, "vcvt.u32.f64 s0, d16 (M)", 0, 0, 32},
		{0xEEB80B40, "vcvt.f64.u32 d0, s0", 0, 0, 0},
		{0xEEB80B60, "vcvt.f64.u32 d0, s1 (M)", 0, 0, 1},
	}
	for _, c := range casos {
		dec := (&Decodificador{}).Decodificar(c.palabra)
		if !dec.Valida || dec.Rd != c.rd || dec.Rn != c.rn || dec.Rm != c.rm {
			t.Fatalf("%s (0x%08X): rd=%d rn=%d rm=%d válida=%v, esperado %d/%d/%d",
				c.desc, c.palabra, dec.Rd, dec.Rn, dec.Rm, dec.Valida, c.rd, c.rn, c.rm)
		}
	}
}

func TestVFPConversionEjecuta(t *testing.T) {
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
	ponerDoble := func(vf map[uint8]uint32, reg uint8, v float64) {
		bits := math.Float64bits(v)
		vf[reg], vf[reg+1] = uint32(bits), uint32(bits>>32)
	}

	// VCVT.F32.F64 s14, d6 = 2.5 desde s12:s13.
	vf := map[uint8]uint32{}
	ponerDoble(vf, 12, 2.5)
	i := ejecutar(0xEEB77BC6, vf)
	if v := math.Float32frombits(i.VF[14]); v != 2.5 {
		t.Fatalf("vcvt.f32.f64: s14=%v, esperado 2.5", v)
	}

	// VCVT.S32.F64 s0, d0 = -7.
	vf = map[uint8]uint32{}
	ponerDoble(vf, 0, -7.9)
	i = ejecutar(0xEEBD0BC0, vf)
	menosSiete := int32(-7)
	if i.VF[0] != uint32(menosSiete) {
		t.Fatalf("vcvt.s32.f64: s0=0x%X (%d), esperado -7", i.VF[0], int32(i.VF[0]))
	}

	// VCVT.U32.F64 s0, d0 = 7.
	vf = map[uint8]uint32{}
	ponerDoble(vf, 0, 7.9)
	i = ejecutar(0xEEBC0BC0, vf)
	if i.VF[0] != 7 {
		t.Fatalf("vcvt.u32.f64: s0=%d, esperado 7", i.VF[0])
	}

	// VCVT.F64.U32 d0, s0 = 7.0.
	i = ejecutar(0xEEB80B40, map[uint8]uint32{0: 7})
	d := math.Float64frombits(uint64(i.VF[0]) | uint64(i.VF[1])<<32)
	if d != 7 {
		t.Fatalf("vcvt.f64.u32: d0=%v, esperado 7", d)
	}

	// VCVT.F64.F32 d7, s14 = 1.5.
	i = ejecutar(0xEEB77AC7, map[uint8]uint32{14: math.Float32bits(1.5)})
	d = math.Float64frombits(uint64(i.VF[14]) | uint64(i.VF[15])<<32)
	if d != 1.5 {
		t.Fatalf("vcvt.f64.f32: d7=%v, esperado 1.5", d)
	}
}

// VMOV/VABS/VNEG/VSQRT.F32 también llevan D (bit 22) en el destino y M
// (bit 5) en la fuente: Sd = (Vd<<1)|D y Sm = (Vm<<1)|M.
func TestVFPUnRegistroCampos(t *testing.T) {
	casos := []struct {
		palabra    uint32
		desc       string
		rd, rn, rm uint8
	}{
		{0xEEB02A47, "vmov.f32 s4, s14", 4, 0, 14},
		{0xEEB02A67, "vmov.f32 s4, s15 (M)", 4, 0, 15},
		{0xEEF02A47, "vmov.f32 s5, s14 (D)", 5, 0, 14},
		{0xEEB02AC7, "vabs.f32 s4, s14", 4, 0, 14},
		{0xEEF02AC7, "vabs.f32 s5, s14 (D)", 5, 0, 14},
		{0xEEB02AE7, "vabs.f32 s4, s15 (M)", 4, 0, 15},
		{0xEEB12A67, "vneg.f32 s4, s15 (M)", 4, 0, 15},
		{0xEEB12AC7, "vsqrt.f32 s4, s14", 4, 0, 14},
	}
	for _, c := range casos {
		dec := (&Decodificador{}).Decodificar(c.palabra)
		if !dec.Valida || dec.Rd != c.rd || dec.Rn != c.rn || dec.Rm != c.rm {
			t.Fatalf("%s (0x%08X): rd=%d rn=%d rm=%d válida=%v, esperado %d/%d/%d",
				c.desc, c.palabra, dec.Rd, dec.Rn, dec.Rm, dec.Valida, c.rd, c.rn, c.rm)
		}
	}
}

// VCVT.F64.S32: 0xEEB88BC4 vcvt.f64.s32 d8, s8 (verificado con capstone).
func TestVFPCvt64DeS32(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, 0xEEB88BC4)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	menosSiete := int32(-7)
	i.VF[8] = uint32(menosSiete)
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	d := math.Float64frombits(uint64(i.VF[16]) | uint64(i.VF[17])<<32)
	if d != -7 {
		t.Fatalf("d8 = %v, esperado -7", d)
	}
}

// VNMLS/VNMLA.F64 (capstone: 0xEE114B00 vnmls.f64 d4,d1,d0;
// 0xEE114B40 vnmla.f64 d4,d1,d0).
func TestVFPNml64(t *testing.T) {
	ejecutar := func(palabra uint32, d4, d1, d0 float64) float64 {
		t.Helper()
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		poner := func(reg uint8, v float64) {
			b := math.Float64bits(v)
			i.VF[reg], i.VF[reg+1] = uint32(b), uint32(b>>32)
		}
		poner(8, d4)
		poner(2, d1)
		poner(0, d0)
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", palabra, err)
		}
		return math.Float64frombits(uint64(i.VF[8]) | uint64(i.VF[9])<<32)
	}
	// VNMLS: d4 = d1*d0 - d4 = 2*3 - 5 = 1.
	if got := ejecutar(0xEE114B00, 5, 2, 3); got != 1 {
		t.Fatalf("vnmls.f64 = %v, esperado 1", got)
	}
	// VNMLA: d4 = -(d4 + d1*d0) = -(5 + 6) = -11.
	if got := ejecutar(0xEE114B40, 5, 2, 3); got != -11 {
		t.Fatalf("vnmla.f64 = %v, esperado -11", got)
	}
}

// VRINTX.F32/F64 (capstone: 0xEEB70A40 vrintx.f32 s0,s0; 0xEEB70B40
// vrintx.f64 d0,d0): redondeo al entero más cercano, empates al par.
func TestVFPRintx(t *testing.T) {
	casos := []struct {
		palabra uint32
		valor   float64
		espera  float64
	}{
		{0xEEB70A40, 2.5, 2},
		{0xEEB70A40, 3.5, 4},
		{0xEEB70A40, -2.5, -2},
		{0xEEB70B40, 2.4, 2},
		{0xEEB70B40, -3.6, -4},
	}
	for _, c := range casos {
		eventos := &core.RegistroEventos{}
		memoria := core.NuevaMemoriaPlana(0x10, eventos)
		memoria.Escribir32(0, c.palabra)
		i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
		if c.palabra == 0xEEB70A40 {
			i.VF[0] = math.Float32bits(float32(c.valor))
		} else {
			b := math.Float64bits(c.valor)
			i.VF[0], i.VF[1] = uint32(b), uint32(b>>32)
		}
		if err := i.Paso(); err != nil {
			t.Fatalf("0x%08X: %v", c.palabra, err)
		}
		var got float64
		if c.palabra == 0xEEB70A40 {
			got = float64(math.Float32frombits(i.VF[0]))
		} else {
			got = math.Float64frombits(uint64(i.VF[0]) | uint64(i.VF[1])<<32)
		}
		if got != c.espera {
			t.Fatalf("0x%08X(%v) = %v, esperado %v", c.palabra, c.valor, got, c.espera)
		}
	}
}

// VLDR.16/VSTR.16 (media precisión): 0xED9E0904 vldr.16 s0,[lr,#8] y
// 0xED860901 vstr.16 s0,[r6,#2] (U = bit 23 = 1 → suma, como en ARM ARM).
func TestVFPCargarMedia(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	memoria.Escribir32(0, 0xED9E0904)
	memoria.Escribir16(0x108, 0x3C00)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Registros.R[14] = 0x100
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	if i.VF[0] != 0x3C00 {
		t.Fatalf("vldr.16 = 0x%X, esperado 0x3C00", i.VF[0])
	}

	memoria.Escribir32(0, 0xED860901)
	i = NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Registros.R[6] = 0x100
	i.VF[0] = 0x12345678
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	if got := memoria.Leer16(0x102); got != 0x5678 {
		t.Fatalf("vstr.16 en 0x102 = 0x%X, esperado 0x5678", got)
	}
}
