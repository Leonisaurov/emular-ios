package cpu

import (
	"math"
	"testing"

	"nucleo/core"
)

// TestMediaConversionExhaustiva: los 65536 valores half se convierten a
// float32 (exacto) y vuelven a half sin pérdida; los NaN quedan como NaN
// silencioso.
func TestMediaConversionExhaustiva(t *testing.T) {
	for h := 0; h <= 0xFFFF; h++ {
		hv := uint16(h)
		f := mediaAFloat32(hv)
		nan := int(hv>>10)&0x1F == 0x1F && hv&0x3FF != 0
		got := mediaDeFloat64(float64(f))
		if nan {
			if got&0x7C00 != 0x7C00 || got&0x3FF == 0 {
				t.Fatalf("NaN half 0x%04X -> 0x%04X", hv, got)
			}
			continue
		}
		if got != hv {
			t.Fatalf("half 0x%04X -> %v -> 0x%04X", hv, f, got)
		}
	}
}

// TestMediaValoresConocidos cubre la conversión exacta y el redondeo al par,
// incluidos subnormales, desbordamiento y ceros con signo.
func TestMediaValoresConocidos(t *testing.T) {
	if v := mediaAFloat32(0x3C00); v != 1 {
		t.Fatalf("0x3C00 = %v, esperado 1", v)
	}
	if v := mediaAFloat32(0x0001); v != float32(math.Ldexp(1, -24)) {
		t.Fatalf("0x0001 = %v, esperado 2^-24", v)
	}
	if v := mediaAFloat32(0x7C00); !math.IsInf(float64(v), 1) {
		t.Fatalf("0x7C00 = %v, esperado +Inf", v)
	}
	casos := []struct {
		valor float64
		half  uint16
	}{
		{1, 0x3C00},
		{1 + math.Ldexp(1, -11), 0x3C00},   // empate: al par
		{1 + 3*math.Ldexp(1, -11), 0x3C02}, // empate: al par
		{65504, 0x7BFF},                    // máximo finito
		{65520, 0x7C00},                    // desborda a Inf
		{math.Ldexp(1, -25), 0x0000},       // medio subnormal: al par
		{3 * math.Ldexp(1, -25), 0x0002},   // 1.5 subnormales: al par
		{math.Ldexp(1, -24), 0x0001},       // subnormal mínimo
		{math.Copysign(0, -1), 0x8000},     // cero negativo
	}
	for _, c := range casos {
		if got := mediaDeFloat64(c.valor); got != c.half {
			t.Fatalf("%v -> 0x%04X, esperado 0x%04X", c.valor, got, c.half)
		}
	}
}

// ejecutarMedia ejecuta una palabra ARM con el banco VFP dado.
func ejecutarMedia(t *testing.T, palabra uint32, vf map[uint8]uint32) *Interpretador {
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

// TestVFPMovMedia: 0xEEB00900 vmov.f16 s0,#2.0, 0xEEB70900 #1.0 y 0xEEBC0900
// #-0.125; sólo se escribe la mitad baja.
func TestVFPMovMedia(t *testing.T) {
	casos := []struct {
		palabra uint32
		half    uint32
	}{
		{0xEEB00900, 0x4000},
		{0xEEB70900, 0x3C00},
		{0xEEBC0900, 0xB000},
	}
	for _, c := range casos {
		i := ejecutarMedia(t, c.palabra, map[uint8]uint32{0: 0xDEAD0000})
		if i.VF[0] != 0xDEAD0000&0xFFFF0000|c.half {
			t.Fatalf("0x%08X: s0 = 0x%08X, esperado 0x%08X", c.palabra, i.VF[0], 0xDEAD0000&0xFFFF0000|c.half)
		}
	}
}

// TestVFPInmediatoSigno: el bit 3 del campo es signo y no exponente;
// 0xEEBC0A00 es vmov.f32 s0,#-0.125 (antes daba -32).
func TestVFPInmediatoSigno(t *testing.T) {
	if got := vFPInmediato(0xEEBC0A00); got != math.Float32bits(-0.125) {
		t.Fatalf("vmov.f32 #-0.125 = %v (0x%08X)", math.Float32frombits(got), got)
	}
}

// TestVFPAritmeticaMedia: 0xEE310902 vadd.f16 s0,s2,s4 y 0xEE310942
// vsub.f16; opera sobre los 16 bits bajos y conserva los altos.
func TestVFPAritmeticaMedia(t *testing.T) {
	i := ejecutarMedia(t, 0xEE310902, map[uint8]uint32{
		0: 0xFFFF0000, 2: 0x3C00, 4: 0x4000, // 1.0 + 2.0
	})
	if i.VF[0] != 0xFFFF4200 {
		t.Fatalf("vadd.f16 = 0x%08X, esperado 0xFFFF4200 (3.0)", i.VF[0])
	}
	i = ejecutarMedia(t, 0xEE310942, map[uint8]uint32{
		0: 0xFFFF0000, 2: 0x3C00, 4: 0x4000, // 1.0 - 2.0
	})
	if i.VF[0] != 0xFFFFBC00 {
		t.Fatalf("vsub.f16 = 0x%08X, esperado 0xFFFFBC00 (-1.0)", i.VF[0])
	}
}

// TestVCVTMediaCarril cubre VCVTB/VCVTT entre media y simple/doble.
// Palabras verificadas con capstone:
//
//	0xEEF37A64 vcvtb.f16.f32 s15, s9
//	0xEEF27A64 vcvtb.f32.f16 s15, s9
//	0xEEB37BE4 vcvtt.f16.f64 s14, d20
//	0xEEB27BE4 vcvtt.f64.f16 d7, s9
func TestVCVTMediaCarril(t *testing.T) {
	// vcvtb.f16.f32: escribe la mitad BAJA de s15 y conserva la alta.
	i := ejecutarCarril(t, 0xEEF37A64, nil, map[uint8]uint32{9: math.Float32bits(1.5), 15: 0xAAAA0000})
	if i.VF[15] != 0xAAAA3E00 {
		t.Fatalf("vcvtb.f16.f32 = 0x%08X, esperado 0xAAAA3E00", i.VF[15])
	}
	// vcvtb.f32.f16: lee la mitad BAJA de s9 (1.0) y escribe s15 entero.
	i = ejecutarCarril(t, 0xEEF27A64, nil, map[uint8]uint32{9: 0xFFFF3C00})
	if i.VF[15] != math.Float32bits(1) {
		t.Fatalf("vcvtb.f32.f16 = %v, esperado 1", math.Float32frombits(i.VF[15]))
	}
	// vcvtt.f16.f64: 2.5 en d20 va a la mitad ALTA de s14.
	lo, hi := bits64(2.5)
	i = ejecutarCarril(t, 0xEEB37BE4, nil, map[uint8]uint32{40: lo, 41: hi, 14: 0x00001234})
	if i.VF[14] != 0x41001234 {
		t.Fatalf("vcvtt.f16.f64 = 0x%08X, esperado 0x41001234", i.VF[14])
	}
	// vcvtt.f64.f16: lee la mitad ALTA de s9 (2.0) y escribe d7.
	i = ejecutarCarril(t, 0xEEB27BE4, nil, map[uint8]uint32{9: 0x40000000})
	if got := math.Float64frombits(uint64(i.VF[14]) | uint64(i.VF[15])<<32); got != 2 {
		t.Fatalf("vcvtt.f64.f16 = %v, esperado 2", got)
	}
}

// TestVFPDivisionMedia: 0xEE810902 vdiv.f16 s0, s2, s4; escribe sólo los 16
// bits bajos.
func TestVFPDivisionMedia(t *testing.T) {
	i := ejecutarCarril(t, 0xEE810902, nil, map[uint8]uint32{
		0: 0xDEAD0000, 2: 0x3C00, 4: 0x4000, // 1.0 / 2.0
	})
	if i.VF[0] != 0xDEAD3800 {
		t.Fatalf("vdiv.f16 = 0x%08X, esperado 0xDEAD3800 (0.5)", i.VF[0])
	}
	// División por cero: infinito con el signo del divisor (-0.0 -> -Inf).
	i = ejecutarCarril(t, 0xEE810902, nil, map[uint8]uint32{0: 0xDEAD0000, 2: 0x3C00, 4: 0x8000})
	if i.VF[0] != 0xDEADFC00 {
		t.Fatalf("vdiv.f16 por cero = 0x%08X, esperado 0xDEADFC00 (-Inf)", i.VF[0])
	}
}

// TestVFPMovInmediatoRegistroImpar: 0xEEF10A01 vmov.f32 s1, #4.25. La máscara
// antigua incluía el bit D y sólo casaba con registros s pares.
func TestVFPMovInmediatoRegistroImpar(t *testing.T) {
	i := ejecutarCarril(t, 0xEEF10A01, nil, nil)
	if got := math.Float32frombits(i.VF[1]); got != 4.25 {
		t.Fatalf("vmov.f32 s1,#4.25 = %v", got)
	}
}
