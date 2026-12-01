package cpu

import (
	"testing"

	"nucleo/core"
)

func TestSecuenciaPrologo(t *testing.T) {
	memoria := core.NuevaMemoriaPlana(0x200000, nil)
	memoria.Escribir16(0, 0xB5F0)
	memoria.Escribir16(2, 0xAF03)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[13] = 0x4000
	i.Registros.CPSR = 0x20000000
	if err := i.Paso(); err != nil {
		t.Fatalf("push: %v", err)
	}
	t.Logf("tras push: sp=0x%X r7=0x%X", i.Registros.R[13], i.Registros.R[7])
	if err := i.Paso(); err != nil {
		t.Fatalf("add r7,sp,#0xc: %v", err)
	}
	t.Logf("tras add: sp=0x%X r7=0x%X", i.Registros.R[13], i.Registros.R[7])
	if i.Registros.R[13] != 0x4000-20 {
		t.Fatalf("sp=0x%X, esperado 0x%X", i.Registros.R[13], 0x4000-20)
	}
}
