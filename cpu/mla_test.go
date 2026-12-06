package cpu

import (
	"strings"
	"testing"

	"nucleo/core"
)

// TestMLAAcumuladorCero: 0xE0200C9E es `mla r0, lr, ip, r0` (capstone). La
// distinción MLA/MUL es el bit 21, no Ra != 0: con Ra = r0 se ejecutaba como
// MUL y se perdía la acumulación.
func TestMLAAcumuladorCero(t *testing.T) {
	memoria := core.NuevaMemoriaPlana(0x10, nil)
	memoria.Escribir32(0, 0xE0200C9E)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Registros.R[0] = 5  // acumulador
	i.Registros.R[14] = 3 // lr
	i.Registros.R[12] = 4 // ip
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	if i.Registros.R[0] != 17 {
		t.Fatalf("r0 = %d, esperado 17 (3*4+5)", i.Registros.R[0])
	}
	if texto := Desensamblar(0xE0200C9E, false); !strings.HasPrefix(texto, "mla") {
		t.Fatalf("desensamblado = %q, esperado mla", texto)
	}
}
