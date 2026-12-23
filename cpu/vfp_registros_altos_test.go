package cpu

import (
	"math"
	"testing"

	"nucleo/core"
)

// nuevoConMemoria prepara un intérprete ARM con memoria plana de 0x100 bytes
// y la instrucción indicada en la dirección 0.
func nuevoConMemoria(t *testing.T, palabra uint32) (*Interpretador, *core.MemoriaPlana) {
	t.Helper()
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x100, eventos)
	memoria.Escribir32(0, palabra)
	return NuevoInterpretador(&core.Registros{}, memoria, eventos), memoria
}

// TestVFPTransferenciaSimpleImpar: en VLDR/VSTR de simple precisión el registro
// es Sd = Vd:D (D es el bit 22). Antes se ignoraba D y `vldr s9` cargaba en s8.
// Palabras verificadas con clang:
//
//	0xEDD14A00 vldr s9, [r1]
//	0xEDC14A00 vstr s9, [r1]
func TestVFPTransferenciaSimpleImpar(t *testing.T) {
	i, memoria := nuevoConMemoria(t, 0xEDD14A00)
	memoria.Escribir32(0x40, math.Float32bits(7.5))
	i.Registros.R[1] = 0x40
	if err := i.Paso(); err != nil {
		t.Fatalf("vldr: %v", err)
	}
	if got := math.Float32frombits(i.VF[9]); got != 7.5 {
		t.Fatalf("vldr s9 = %v, esperado 7.5 (¿cargó en s8?)", got)
	}
	if i.VF[8] != 0 {
		t.Fatalf("vldr s9 tocó s8 = 0x%08X", i.VF[8])
	}

	i, memoria = nuevoConMemoria(t, 0xEDC14A00)
	i.VF[9] = math.Float32bits(-2.25)
	i.Registros.R[1] = 0x40
	if err := i.Paso(); err != nil {
		t.Fatalf("vstr: %v", err)
	}
	if got := math.Float32frombits(memoria.Leer32(0x40)); got != -2.25 {
		t.Fatalf("vstr s9 guardó %v, esperado -2.25", got)
	}
}

// TestVFPAEnteroIndefinido fija la semántica ARMv7 de VCVT.S32.F32 (ARM ARM
// A8.6.298, FPToFixed): NaN y fuera de rango dan el entero indefinido
// 0x80000000; el resto, truncamiento hacia cero. qemu satura en su lugar
// (0x7FFFFFFF/0x80000000/0 para NaN), por eso este caso no está en la suite
// dorada contra qemu.
func TestVFPAEnteroIndefinido(t *testing.T) {
	// 0xEEFD4AE0 vcvt.s32.f32 s9, s1 (clang).
	casos := []struct {
		entrada float32
		espera  uint32
	}{
		{float32(math.NaN()), 0x80000000},
		{float32(math.Inf(1)), 0x80000000},
		{3.4e38, 0x80000000},
		{-3.4e38, 0x80000000},
		{2.5, 2},
		{-2.5, 0xFFFFFFFE},
	}
	for _, c := range casos {
		i, _ := nuevoConMemoria(t, 0xEEFD4AE0)
		i.VF[1] = math.Float32bits(c.entrada)
		if err := i.Paso(); err != nil {
			t.Fatalf("vcvt(%v): %v", c.entrada, err)
		}
		if i.VF[9] != c.espera {
			t.Fatalf("vcvt(%v) = 0x%08X, esperado 0x%08X", c.entrada, i.VF[9], c.espera)
		}
	}
}
