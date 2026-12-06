package cpu

import (
	"math"
	"testing"

	"nucleo/core"
)

func ejecutarRedondeo(t *testing.T, palabra uint32, vf map[uint8]uint32) *Interpretador {
	t.Helper()
	memoria := core.NuevaMemoriaPlana(0x10, nil)
	memoria.Escribir32(0, palabra)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	for r, v := range vf {
		i.VF[r] = v
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("0x%08X: %v", palabra, err)
	}
	return i
}

// TestVFPRedondeoExtra cubre VRINTR (modo actual, al par por defecto) y
// VRINTZ (hacia cero): 0xEEB60A40/AC0 en f32 y 0xEEB60B40/BC0 en f64.
func TestVFPRedondeoExtra(t *testing.T) {
	dobles := func(v float64) map[uint8]uint32 {
		b := math.Float64bits(v)
		return map[uint8]uint32{0: uint32(b), 1: uint32(b >> 32)}
	}
	casos := []struct {
		palabra uint32
		vf      map[uint8]uint32
		espera  float64
		esDoble bool
	}{
		{0xEEB60A40, map[uint8]uint32{0: math.Float32bits(2.7)}, 3, false}, // vrintr.f32
		{0xEEB60A40, map[uint8]uint32{0: math.Float32bits(2.5)}, 2, false}, // empate al par
		{0xEEB60AC0, map[uint8]uint32{0: math.Float32bits(2.7)}, 2, false}, // vrintz.f32
		{0xEEB60AC0, map[uint8]uint32{0: math.Float32bits(-2.7)}, -2, false},
		{0xEEB60B40, dobles(-2.5), -2, true}, // vrintr.f64
		{0xEEB60BC0, dobles(-2.7), -2, true}, // vrintz.f64
	}
	for _, c := range casos {
		i := ejecutarRedondeo(t, c.palabra, c.vf)
		var got float64
		if c.esDoble {
			got = math.Float64frombits(uint64(i.VF[0]) | uint64(i.VF[1])<<32)
		} else {
			got = float64(math.Float32frombits(i.VF[0]))
		}
		if got != c.espera {
			t.Fatalf("0x%08X: %v, esperado %v", c.palabra, got, c.espera)
		}
	}
}

// TestNEONA32Vrsqrts: 0xF2200F10 vrsqrts.f32 d0, d0, d0; por carril
// (3 - a*b)/2.
func TestNEONA32Vrsqrts(t *testing.T) {
	i := ejecutarRedondeo(t, 0xF2200F10, map[uint8]uint32{
		0: math.Float32bits(2), 1: math.Float32bits(4),
	})
	if got := math.Float32frombits(i.VF[0]); got != -0.5 {
		t.Fatalf("carril 0 = %v, esperado -0.5", got)
	}
	if got := math.Float32frombits(i.VF[1]); got != -6.5 {
		t.Fatalf("carril 1 = %v, esperado -6.5", got)
	}
}
