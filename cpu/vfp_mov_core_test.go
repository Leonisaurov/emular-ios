package cpu

import (
	"testing"

	"nucleo/core"
)

// TestVMOVCoreSingle valida las transferencias entre registro ARM y registro s
// (la cadena temporal del juego usa vmov s12,r1 y vmov r1,s14) contra la
// referencia independiente de qemu-arm: ambos sentidos preservan los bits
// (qemu: 40490FDB en los dos).
func TestVMOVCoreSingle(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	regs := &core.Registros{}
	i := NuevoInterpretador(regs, memoria, eventos)

	memoria.Escribir32(0, 0xEE161A10) // vmov r1, s12
	i.VF[12] = 0x40490FDB
	if err := i.Paso(); err != nil {
		t.Fatalf("vmov r1, s12: %v", err)
	}
	if i.Registros.R[1] != 0x40490FDB {
		t.Fatalf("vmov r1, s12: r1=%08X esperado 40490FDB", i.Registros.R[1])
	}

	memoria.Escribir32(0, 0xEE061A10) // vmov s12, r1
	i.Registros.R[15] = 0
	i.Registros.R[1] = 0xC0490FDB
	if err := i.Paso(); err != nil {
		t.Fatalf("vmov s12, r1: %v", err)
	}
	if i.VF[12] != 0xC0490FDB {
		t.Fatalf("vmov s12, r1: s12=%08X esperado C0490FDB", i.VF[12])
	}
}
