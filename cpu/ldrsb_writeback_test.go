package cpu

import (
	"testing"

	"nucleo/core"
)

// LDRSB r3, [r6, #1]! (0xE1F630D1): media palabra con W=1.
const ldrsbR3R6Mas1Writeback uint32 = 0xE1F630D1

func TestLDRSBPreIndexadoConWriteback(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	memoria.Escribir32(0, ldrsbR3R6Mas1Writeback)
	memoria.Escribir8(0x101, 0x7F)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Registros.R[6] = 0x100

	dec := (&Decodificador{}).Decodificar(ldrsbR3R6Mas1Writeback)
	if !dec.Valida || dec.Operacion != OperacionLDRSB || !dec.EscribirBase {
		t.Fatalf("decodificación inesperada: %+v", dec)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	comprobarRegistro(t, i.Registros, 3, 0x7F)
	comprobarRegistro(t, i.Registros, 6, 0x101)
}
