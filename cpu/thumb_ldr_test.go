package cpu

import (
	"testing"

	"nucleo/core"
)

// El lector de sonido del IPA hace `ldr r3,[r3]` seguido de `ldr r0,[r3]`
// (0x681B, 0x6818). La primera carga debe reemplazar la base con el valor
// apuntado; si el intérprete conserva la dirección, la segunda lee la celda
// equivocada y sio2SoundBufferGenId recibe un puntero basura.
func TestThumbLdrRegistroSobreSiMismo(t *testing.T) {
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	memoria.Escribir16(0, 0x681B) // ldr r3, [r3]
	memoria.Escribir16(2, 0x6818) // ldr r0, [r0]
	memoria.Escribir32(0x100, 0x200)
	memoria.Escribir32(0x200, 0xDEADBEEF)

	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[3] = 0x100
	i.Registros.R[0] = 0x200

	if err := i.Paso(); err != nil {
		t.Fatalf("ldr r3,[r3]: %v", err)
	}
	if i.Registros.R[3] != 0x200 {
		t.Fatalf("r3 = 0x%X, esperado 0x200", i.Registros.R[3])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("ldr r0,[r0]: %v", err)
	}
	if i.Registros.R[0] != 0xDEADBEEF {
		t.Fatalf("r0 = 0x%X, esperado 0xDEADBEEF", i.Registros.R[0])
	}
}
