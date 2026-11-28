package cpu

import (
	"testing"

	"nucleo/core"
)

// LDRSB r3, [r12], #1 (0xE0DC30D1): forma post-indexada con writeback.
const ldrsbR3R12Post1 uint32 = 0xE0DC30D1

func TestLDRSBPostIndexado(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	memoria.Escribir32(0, ldrsbR3R12Post1)
	memoria.Escribir8(0x100, 0x41)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Registros.R[12] = 0x100

	dec := (&Decodificador{}).Decodificar(ldrsbR3R12Post1)
	if !dec.Valida || dec.Operacion != OperacionLDRSB || !dec.PostIndexado || !dec.EscribirBase {
		t.Fatalf("decodificación inesperada: %+v", dec)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	comprobarRegistro(t, i.Registros, 3, 0x41)
	comprobarRegistro(t, i.Registros, 12, 0x101)
}
