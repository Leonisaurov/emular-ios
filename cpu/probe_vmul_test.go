package cpu

import (
	"math"
	"testing"

	"nucleo/core"
)

// TestVFPVectorMul fija vmul.f32 dD,dN,dM sobre dos carriles: el código de
// btVector3::operator* lo usa para acumular gravedad en Bullet.
func TestVFPVectorMul(t *testing.T) {
	programa := []uint32{0xF3064D17} // vmul.f32 d4,d6,d7
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x200, eventos)
	mem.Escribir32(0, programa[0])
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	uno, dos, tres := math.Float32bits(2), math.Float32bits(4), math.Float32bits(3)
	i.VF[12], i.VF[13] = uno, dos  // d6 = (2,4)
	i.VF[14], i.VF[15] = tres, dos // d7 = (3,4)
	if err := i.Paso(); err != nil {
		t.Fatal(err)
	}
	in := (&Decodificador{}).Decodificar(programa[0])
	if in.Inmediato != vfpProductoVector || in.Rd != 8 || in.Rn != 12 || in.Rm != 14 {
		t.Fatalf("decodificación = %+v", in)
	}
	if got := math.Float32frombits(i.VF[8]); math.Abs(float64(got-6)) > 1e-6 {
		t.Fatalf("carril bajo = %v, esperado 6", got)
	}
	if got := math.Float32frombits(i.VF[9]); math.Abs(float64(got-16)) > 1e-6 {
		t.Fatalf("carril alto = %v, esperado 16", got)
	}
}
