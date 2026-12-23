package cpu

// Banco de exclusión y colisión de máscaras (W1: la regresión de 99702d16
// capturaba `sub sp, sp, #imm` como VADD). No basta con que las instrucciones
// VFP/NEON válidas decodifiquen: las instrucciones ARM ordinarias no pueden
// ser capturadas por ramas ajenas.
//
// Propiedad general comprobada: si el decodificador reclama una palabra como
// VFP, o está en el espacio de coprocesador VFP (bits[11:8] = 0x9 media
// precisión, 0xA simple, 0xB doble; es como ARM codifica VFP en el espacio
// condicional) o está en el espacio incondicional (cond = 1111, donde vive
// NEON y no hay campo de coprocesador).

import (
	"math/rand"
	"testing"
)

func TestVFPNoCapturaARMOrdinario(t *testing.T) {
	dec := &Decodificador{}
	// Palabras ARM reales de operaciones corrientes (SP/PC/condicionales/
	// cargas/almacenamientos/transferencias), con el caso W1 incluido.
	casos := []struct {
		palabra uint32
		que     string
	}{
		{0xE24DDD0B, "sub sp, sp, #imm (W1)"},
		{0xE28DD00C, "add sp, sp, #12"},
		{0xE1A00000, "mov r0, r0 (nop)"},
		{0xE1A0D00D, "mov sp, sp"},
		{0xE92D4800, "push {r11, lr}"},
		{0xE8BD8800, "pop {r11, pc}"},
		{0xE12FFF1E, "bx lr"},
		{0xE12FFF11, "bx r1"},
		{0xEB000010, "bl +0x10"},
		{0xEA000010, "b +0x10"},
		{0xE5900000, "ldr r0, [r0]"},
		{0xE5801000, "str r1, [r0]"},
		{0xE59F0010, "ldr r0, [pc, #16]"},
		{0xE08D0001, "add r0, sp, r1"},
		{0xE3A00000, "mov r0, #0"},
		{0xE3E01000, "mvn r1, #0"},
		{0xE10F0000, "mrs r0, CPSR"},
		{0xE129F000, "msr CPSR_fc, r0"},
		{0xE0000190, "mul r0, r0, r1"},
		{0xE0200192, "mla r0, r2, r1, r0"},
		{0xE3500000, "cmp r0, #0"},
		{0x0A000001, "beq +1 (condicional)"},
		{0xE7F000F0, "udf #0 (espacio indefinido)"},
		{0xE1C400B0, "strh r0, [r4]"},
		{0xE19040B0, "ldrh r4, [r0]"},
	}
	for _, c := range casos {
		instr := dec.Decodificar(c.palabra)
		if instr.Operacion == OperacionVFP {
			t.Errorf("%s: palabra %08X capturada por el decodificador VFP: %+v", c.que, c.palabra, instr)
		}
	}
}

func TestVFPReconoceLoValido(t *testing.T) {
	dec := &Decodificador{}
	casos := []struct {
		palabra uint32
		que     string
	}{
		{0xF2000D00, "vadd.f32 d0, d0, d0 (NEON incondicional)"},
		{0xF2400D00, "vadd.f32 d16, d0, d0 (NEON, D=1)"},
		{0xEE000A10, "vmov s0, r0 (VFP)"},
		{0xEE100A10, "vmov r0, s0 (VFP)"},
	}
	for _, c := range casos {
		instr := dec.Decodificar(c.palabra)
		if instr.Operacion != OperacionVFP {
			t.Errorf("%s: palabra %08X NO decodificada como VFP: %+v", c.que, c.palabra, instr)
		}
	}
}

// TestVFPSoloEspacioCoprocesador: barrido de palabras aleatorias; toda
// decodificación VFP fuera del espacio incondicional debe caer en el campo de
// coprocesador VFP (0xA/0xB). Una máscara que ignore bits de registro puede
// casar con ARM ordinario, que es exactamente la regresión W1.
func TestVFPSoloEspacioCoprocesador(t *testing.T) {
	dec := &Decodificador{}
	rng := rand.New(rand.NewSource(1))
	for n := 0; n < 2000000; n++ {
		w := rng.Uint32()
		instr := dec.Decodificar(w)
		if instr.Operacion != OperacionVFP {
			continue
		}
		coproc := (w >> 8) & 0xF
		cond := w >> 28
		if coproc != 0x9 && coproc != 0xA && coproc != 0xB && cond != 0xF {
			t.Fatalf("palabra %08X reclamada como VFP fuera del espacio de coprocesador (coproc=%X cond=%X): %+v",
				w, coproc, cond, instr)
		}
	}
}
