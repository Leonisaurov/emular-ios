package cpu

import (
	"math"
	"math/rand"
	"testing"

	"nucleo/core"
)

// ejecutarVFPBits ejecuta una instrucción VFP ya decodificada sobre un banco
// inicial y devuelve el banco resultante. Prueba la semántica de ejecución,
// separada de la decodificación.
func ejecutarVFPBits(instr Instruccion, vf [64]uint32) [64]uint32 {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.VF = vf
	i.ejecutarVFP(&instr, 0)
	return i.VF
}

func bitsAleatorios(r *rand.Rand) uint32 {
	// Mezcla valores normales, pequeños, subnormales y especiales.
	switch r.Intn(8) {
	case 0:
		return math.Float32bits(float32(r.NormFloat64()))
	case 1:
		return math.Float32bits(float32(r.NormFloat64() * 1e-30))
	case 2:
		return r.Uint32() // cualquier patrón, incluidos NaN/Inf
	default:
		return math.Float32bits(float32(r.NormFloat64()) * float32(math.Pow(10, float64(r.Intn(60)-30))))
	}
}

func igualFloat32(a, b float32) bool {
	if math.IsNaN(float64(a)) || math.IsNaN(float64(b)) {
		return math.IsNaN(float64(a)) && math.IsNaN(float64(b))
	}
	return math.Float32bits(a) == math.Float32bits(b)
}

// Fuzzing diferencial del banco VFP: la operación ejecutada por el
// intérprete debe coincidir con la aritmética de referencia de Go en los dos
// carriles, con registros impares incluidos.
func TestVFPAritmeticaDiferencial(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	ops := []struct {
		nombre string
		op     int
		ref    func(a, b, d float32) float32
		usaD   bool
	}{
		{"vadd", vfpSumaEscalar, func(a, b, _ float32) float32 { return a + b }, false},
		{"vsub", vfpRestaEscalar, func(a, b, _ float32) float32 { return a - b }, false},
		{"vmul", vfpProductoEscalar, func(a, b, _ float32) float32 { return a * b }, false},
		{"vnmul", vfpProductoNegado, func(a, b, _ float32) float32 { return -(a * b) }, false},
		{"vmla", vfpMlaEscalar, func(a, b, d float32) float32 { return d + a*b }, true},
		{"vmls", vfpMlsEscalar, func(a, b, d float32) float32 { return d - a*b }, true},
		{"vnmla", vfpNmlaEscalar, func(a, b, d float32) float32 { return -(d + a*b) }, true},
		{"vnmls", vfpNmlsEscalar, func(a, b, d float32) float32 { return a*b - d }, true},
	}
	for _, o := range ops {
		for iter := 0; iter < 300; iter++ {
			var vf [64]uint32
			for k := 0; k < 32; k++ {
				vf[k] = bitsAleatorios(r)
			}
			rd := uint8(r.Intn(32))
			rn := uint8(r.Intn(32))
			rm := uint8(r.Intn(32))
			instr := Instruccion{Operacion: OperacionVFP, Inmediato: uint32(o.op), Rd: rd, Rn: rn, Rm: rm}
			got := ejecutarVFPBits(instr, vf)
			esperado := o.ref(
				math.Float32frombits(vf[rn]),
				math.Float32frombits(vf[rm]),
				math.Float32frombits(vf[rd]))
			if !igualFloat32(math.Float32frombits(got[rd]), esperado) {
				t.Fatalf("%s: a=%v b=%v d=%v → %v, esperado %v (rd=%d rn=%d rm=%d)",
					o.nombre,
					math.Float32frombits(vf[rn]), math.Float32frombits(vf[rm]), math.Float32frombits(vf[rd]),
					math.Float32frombits(got[rd]), esperado, rd, rn, rm)
			}
		}
	}

	// Formas vectoriales de dos carriles sobre registros d.
	vectoriales := []struct {
		nombre string
		op     int
		ref    func(a, b float32) float32
	}{
		{"vadd.d", vfpSumaVector, func(a, b float32) float32 { return a + b }},
		{"vsub.d", vfpRestaVector, func(a, b float32) float32 { return a - b }},
		{"vmul.d", vfpProductoVector, func(a, b float32) float32 { return a * b }},
	}
	for _, o := range vectoriales {
		for iter := 0; iter < 300; iter++ {
			var vf [64]uint32
			for k := 0; k < 32; k++ {
				vf[k] = bitsAleatorios(r)
			}
			rd := uint8(r.Intn(16) * 2)
			rn := uint8(r.Intn(16) * 2)
			rm := uint8(r.Intn(16) * 2)
			got := ejecutarVFPBits(Instruccion{Operacion: OperacionVFP, Inmediato: uint32(o.op), Rd: rd, Rn: rn, Rm: rm}, vf)
			for lane := uint8(0); lane < 2; lane++ {
				esperado := o.ref(math.Float32frombits(vf[rn+lane]), math.Float32frombits(vf[rm+lane]))
				if !igualFloat32(math.Float32frombits(got[rd+lane]), esperado) {
					t.Fatalf("%s carril %d: %v, esperado %v",
						o.nombre, lane, math.Float32frombits(got[rd+lane]), esperado)
				}
			}
		}
	}

	// Conversiones float32 <-> float64 ida y vuelta.
	for iter := 0; iter < 300; iter++ {
		var vf [64]uint32
		rm := uint8(r.Intn(31))
		vf[rm] = bitsAleatorios(r)
		vf[rm+1] = bitsAleatorios(r)
		got := ejecutarVFPBits(Instruccion{Operacion: OperacionVFP, Inmediato: uint32(vfpCvtAF64), Rd: 2, Rm: rm}, vf)
		d := math.Float64frombits(uint64(got[2]) | uint64(got[3])<<32)
		esperado := float64(math.Float32frombits(vf[rm]))
		if !(math.IsNaN(d) && math.IsNaN(esperado)) && d != esperado {
			t.Fatalf("vcvt.f64.f32(%v) = %v, esperado %v", math.Float32frombits(vf[rm]), d, esperado)
		}
	}
}
