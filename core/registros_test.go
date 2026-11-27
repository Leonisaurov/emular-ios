package core

import "testing"

func TestRegistrosIndependientes(t *testing.T) {
	var r Registros
	valores := [3]uint32{0x11111111, 0x22222222, 0x33333333}
	r.R[13] = valores[0] // sp
	r.R[14] = valores[1] // lr
	r.R[15] = valores[2] // pc
	r.CPSR = 0x40000000

	for i, indice := range []int{13, 14, 15} {
		if got := r.R[indice]; got != valores[i] {
			t.Errorf("R[%d] = %#x, quiere %#x", indice, got, valores[i])
		}
	}
	if r.R[13] == r.R[14] || r.R[14] == r.R[15] || r.R[13] == r.R[15] {
		t.Errorf("sp, lr y pc no son independientes: %#x %#x %#x", r.R[13], r.R[14], r.R[15])
	}
	if r.CPSR != 0x40000000 {
		t.Errorf("CPSR = %#x, quiere 0x40000000", r.CPSR)
	}
}

func TestRegistrosCopiaNoComparteArreglo(t *testing.T) {
	var original Registros
	original.R[13] = 1
	copia := original
	copia.R[13] = 2
	if original.R[13] != 1 {
		t.Errorf("original.R[13] = %d tras modificar la copia, quiere 1", original.R[13])
	}
}
