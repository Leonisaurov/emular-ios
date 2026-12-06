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
