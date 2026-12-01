package cpu

import (
	"testing"

	"nucleo/core"
)

// El prólogo de btSoftRigidDynamicsWorld del IPA encadena estos cuatro
// ajustes de SP. Si alguno no se aplica, el marco queda corto y [sp+0xB0]
// lee fuera del argumento de pila (configuración de colisión basura).
func TestAjustesDePilaDelPrologo(t *testing.T) {
	casos := []struct {
		nombre   string
		palabras []uint16
		esperado int32
	}{
		{"push {r4-r7,lr}", []uint16{0xB5F0}, -20},
		{"push.w {r8,sl,fp}", []uint16{0xE92D, 0x0D00}, -12},
		{"vpush {d8-d15}", []uint16{0xED2D, 0x8B10}, -64},
		{"sub sp,#0x50", []uint16{0xB094}, -80},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			memoria := core.NuevaMemoriaPlana(0x8000, nil)
			for i, p := range caso.palabras {
				memoria.Escribir16(uint32(i*2), p)
			}
			i := NuevoInterpretador(&core.Registros{}, memoria, nil)
			i.Thumb = true
			i.Registros.R[15] = 0
			i.Registros.R[13] = 0x4000
			if err := i.Paso(); err != nil {
				t.Fatalf("paso: %v", err)
			}
			if obtenido := int32(i.Registros.R[13]) - 0x4000; obtenido != caso.esperado {
				t.Fatalf("SP %+d, esperado %+d", obtenido, caso.esperado)
			}
		})
	}
}
