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
