package cpu

import (
	"testing"

	"nucleo/core"
)

// En la build iPad, btAlignedObjectArray copia un par de bandeja ancha con
// `LDMIA r0!,{r0,r1,r2,r3}`. ARM declara UNPREDICTABLE el writeback cuando
// la base está en la lista; esta implementación hace que prevalezca la
// carga, de modo que el par recibe el btDbvtProxy y no la dirección del
// elemento siguiente. Con el writeback al final, needsCollision recibía un
// proxy y saltaba a una vtable como código (FAULT en 0x80A40).
func TestLDMIAConBaseEnListaPrevaleceLaCarga(t *testing.T) {
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	memoria.Escribir16(0, 0xC80F) // LDMIA r0!, {r0,r1,r2,r3}
	memoria.Escribir32(0x100, 0xAAAAAAAA)
	memoria.Escribir32(0x104, 0xBBBBBBBB)
	memoria.Escribir32(0x108, 0xCCCCCCCC)
	memoria.Escribir32(0x10C, 0xDDDDDDDD)

	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[15] = 0
	i.Registros.R[0] = 0x100
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	esperados := []uint32{0xAAAAAAAA, 0xBBBBBBBB, 0xCCCCCCCC, 0xDDDDDDDD}
	for reg, esperado := range esperados {
		if obtenido := i.Registros.R[reg]; obtenido != esperado {
			t.Errorf("r%d = 0x%08X, esperado 0x%08X", reg, obtenido, esperado)
		}
	}
}

// Con la base fuera de la lista, el writeback se aplica igual que siempre:
// el correcto funcionamiento de los MOV múltiples no depende del cambio.
func TestLDMIAWritebackSinBaseEnLista(t *testing.T) {
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	memoria.Escribir16(0, 0xC90D) // LDMIA r1!, {r0,r2,r3}
	memoria.Escribir32(0x100, 0xAAAAAAAA)
	memoria.Escribir32(0x104, 0xBBBBBBBB)
	memoria.Escribir32(0x108, 0xCCCCCCCC)

	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[15] = 0
	i.Registros.R[1] = 0x100
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if i.Registros.R[0] != 0xAAAAAAAA || i.Registros.R[2] != 0xBBBBBBBB ||
		i.Registros.R[3] != 0xCCCCCCCC {
		t.Fatalf("carga = %X, %X, %X", i.Registros.R[0], i.Registros.R[2], i.Registros.R[3])
	}
	if i.Registros.R[1] != 0x10C {
		t.Fatalf("writeback = 0x%X, esperado 0x10C", i.Registros.R[1])
	}
}
