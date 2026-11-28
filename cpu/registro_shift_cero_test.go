package cpu

import "testing"

// MOV r0, r1, LSR r2 con Rs=0: en ARM el desplazamiento por registro es
// literal, a diferencia del inmediato (LSR #0 codifica LSR #32).
const movR0DesdeR1LSRR2 uint32 = 0xE1A00231

func TestDesplazamientoPorRegistroCero(t *testing.T) {
	i, _, _ := nuevoEscenario(t, movR0DesdeR1LSRR2)
	i.Registros.R[1] = 0xF0000000
	i.Registros.R[2] = 0

	dec := (&Decodificador{}).Decodificar(movR0DesdeR1LSRR2)
	if !dec.Valida || !dec.PorRegistro || dec.Turno != DesplazamientoLSR {
		t.Fatalf("decodificación inesperada: %+v", dec)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	comprobarRegistro(t, i.Registros, 0, 0xF0000000)
}
