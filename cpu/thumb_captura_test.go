package cpu

import (
	"errors"
	"testing"

	"nucleo/core"
)

// TestThumbCapturaBordeMemoria cubre el camino rápido de captura Thumb (una
// lectura de 32 bits cuando caben cuatro bytes) y el camino exacto al borde:
// una instrucción de 16 bits en los dos últimos bytes debe ejecutarse, y una
// de 32 bits allí debe fallar por rango sin leer fuera.
func TestThumbCapturaBordeMemoria(t *testing.T) {
	ejecutar := func(memoria *core.MemoriaPlana, pc uint32) (*Interpretador, error) {
		i := NuevoInterpretador(&core.Registros{}, memoria, nil)
		i.Thumb = true
		i.Registros.R[15] = pc
		return i, i.Paso()
	}

	// Camino rápido: Thumb-2 `mov.w r0, #1` (0xF04F 0x0001) al inicio.
	memoria := core.NuevaMemoriaPlana(0x20, nil)
	memoria.Escribir16(0, 0xF04F)
	memoria.Escribir16(2, 0x0001)
	i, err := ejecutar(memoria, 0)
	if err != nil {
		t.Fatalf("mov.w en camino rápido: %v", err)
	}
	if i.Registros.R[0] != 1 {
		t.Fatalf("r0 = %d, esperado 1", i.Registros.R[0])
	}

	// Borde: `movs r0, #1` (0x2001) en los dos últimos bytes.
	memoria = core.NuevaMemoriaPlana(0x10, nil)
	memoria.Escribir16(0xE, 0x2001)
	i, err = ejecutar(memoria, 0xE)
	if err != nil {
		t.Fatalf("movs en el borde: %v", err)
	}
	if i.Registros.R[0] != 1 {
		t.Fatalf("r0 = %d, esperado 1", i.Registros.R[0])
	}

	// Borde: una instrucción de 32 bits no cabe y debe dar error de rango.
	memoria = core.NuevaMemoriaPlana(0x10, nil)
	memoria.Escribir16(0xE, 0xF04F)
	_, err = ejecutar(memoria, 0xE)
	if !errors.Is(err, ErrFueraDeRango) {
		t.Fatalf("error = %v, esperado ErrFueraDeRango", err)
	}
}
