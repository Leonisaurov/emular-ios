package cpu

import (
	"math"
	"testing"

	"nucleo/core"
)

// TestVFPSecuenciaAceleracion reproduce el filtro que la app aplica al
// UIAcceleration en -accelerometer:didAccelerate: (0x5C64..0x5C80).
func TestVFPSecuenciaAceleracion(t *testing.T) {
	programa := []uint32{
		0xEEB77AC7, // vcvt.f64.f32 d7, s14
		0xEE067B08, // vmla.f64 d7, d6, d8
		0xEEB77BC7, // vcvt.f32.f64 s14, d7
		0xED837A00, // vstr s14, [r3]
	}
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Registros.R[3] = 0x100
	uno, seis := math.Float64bits(1.0), math.Float64bits(0.6)
	i.VF[12], i.VF[13] = uint32(uno), uint32(uno>>32)   // d6
	i.VF[16], i.VF[17] = uint32(seis), uint32(seis>>32) // d8
	i.VF[14] = 0                                        // s14
	for paso := range programa {
		if err := i.Paso(); err != nil {
			t.Fatalf("paso %d: %v", paso, err)
		}
	}
	if obtenido := math.Float32frombits(memoria.Leer32(0x100)); math.Abs(float64(obtenido-0.6)) > 1e-6 {
		t.Fatalf("aceleración filtrada guardada = %v, esperado 0.6", obtenido)
	}
}

// TestVLDRDobleBitD fija que VLDR/VSTR doble usa D:Vd: con el bit D puesto,
// 0xEDDF4B7A (vldr d20, [pc, #0x1E8]) carga en s40 (d20), no en s8 (d4).
func TestVLDRDobleBitD(t *testing.T) {
	visto := vfpDoble
	vfpDoble = true
	defer func() { vfpDoble = visto }()
	in := (&Decodificador{}).Decodificar(0xEDDF4B7A)
	if !in.Valida || in.Inmediato != vfpCargarDoble || in.Rd != 40 {
		t.Fatalf("decodificación = %+v", in)
	}
}

// TestVLDRDobleLiteral fija que la carga de un double literal del filtro
// (0xED9F8B31 = vldr d8, [pc, #0xC4]) se decodifica y llena el par VF.
func TestVLDRDobleLiteral(t *testing.T) {
	visto := vfpDoble
	vfpDoble = true
	defer func() { vfpDoble = visto }()
	palabra := uint32(0xED9F8B31)
	in := (&Decodificador{}).Decodificar(palabra)
	if !in.Valida || in.Inmediato != vfpCargarDoble || in.Rd != 16 {
		t.Fatalf("decodificación = %+v", in)
	}
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x400, eventos)
	memoria.Escribir32(0, palabra)
	seis := math.Float64bits(0.4)
	memoria.Escribir32(204, uint32(seis))
	memoria.Escribir32(208, uint32(seis>>32))
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	if err := i.Paso(); err != nil {
		t.Fatal(err)
	}
	bits := uint64(i.VF[16]) | uint64(i.VF[17])<<32
	if v := math.Float64frombits(bits); math.Abs(v-0.4) > 1e-12 {
		t.Fatalf("d8 = %v, esperado 0.4", v)
	}
}
