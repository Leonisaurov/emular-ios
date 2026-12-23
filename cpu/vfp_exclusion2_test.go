package cpu

// Ampliación del banco de exclusión (Fase 3): instrucciones ARM ordinarias,
// Thumb-2, variaciones de los bits D/N/M y auditoría de máscaras.
//
// W1 (99702d16) enseñó la clase de fallo: una máscara VFP/NEON que ignora
// bits de registro acabó casando con `sub sp, sp, #imm` (0xE24DDD0B) y la
// ejecutaba como VADD. Este archivo fija la propiedad general: el espacio
// incondicional NEON (cond=1111) no puede capturar ARM condicional; los
// registros d/s altos (D/N/M) deben direccionar d16-d31; y las instrucciones
// Thumb ordinarias no pueden caer en las ramas VFP.

import (
	"testing"
)

// ARM data-processing, load/store, LDM/STM y condicionales: ninguna puede
// ser reclamada como VFP.
func TestARMOrdinarioNoEsVFP(t *testing.T) {
	dec := &Decodificador{}
	casos := []struct {
		que     string
		palabra uint32
	}{
		// Operaciones sobre SP (el caso exacto de W1 y sus vecinas).
		{"sub sp, sp, #8 (W1)", 0xE24DDD08},
		{"sub sp, sp, #0xb0 (W1)", 0xE24DDD0B},
		{"add sp, sp, #12", 0xE28DD00C},
		{"sub sp, sp, r1", 0xE04DD001},
		{"add r0, sp, r1", 0xE08D0001},
		{"mov sp, sp", 0xE1A0D00D},
		{"ldr r0, [sp, #4]", 0xE59D0004},
		{"str r1, [sp, #4]", 0xE58D1004},
		// Sobre PC.
		{"ldr pc, [sp], #4", 0xE49DF004},
		{"mov pc, lr", 0xE1A0F00E},
		{"mov lr, pc", 0xE1A0E00F},
		{"add pc, pc, r0", 0xE08FC000},
		{"ldr r0, [pc, #16]", 0xE59F0010},
		// Transferencias y llamadas.
		{"push {r4, lr}", 0xE92D4010},
		{"pop {r4, pc}", 0xE8BD8010},
		{"ldmia r0!, {r1, r2}", 0xE8B00006},
		{"stmdb sp!, {r4, r5}", 0xE92D0030},
		{"bx lr", 0xE12FFF1E},
		{"bx r1", 0xE12FFF11},
		{"bl +0x10", 0xEB000010},
		{"b +0x10", 0xEA000010},
		// Datos/miscelánea.
		{"mov r0, r0 (nop)", 0xE1A00000},
		{"mov r0, #0", 0xE3A00000},
		{"mvn r1, #0", 0xE3E01000},
		{"cmp r0, #0", 0xE3500000},
		{"mrs r0, cpsr", 0xE10F0000},
		{"msr cpsr_fc, r0", 0xE129F000},
		{"movw r0, #1", 0xE3000001},
		{"movt r0, #0", 0xE3400000},
		{"mul r0, r1, r2", 0xE0010290},
		{"mla r0, r1, r2, r3", 0xE0203291},
		{"udiv r0, r1, r2", 0xE730F211},
		{"bfi r0, r1, #8, #8", 0xE7C80811},
		{"clz r0, r1", 0xE16F0F11},
		{"rev r0, r1", 0xE6BF0F31},
		// Cargas/almacenamientos de bytes y medias palabras.
		{"ldr r0, [r1]", 0xE5910000},
		{"str r1, [r0]", 0xE5801000},
		{"ldrb r0, [r1, #1]", 0xE5D10001},
		{"strb r0, [r1, #1]", 0xE5C10001},
		{"ldrh r0, [r1, #2]", 0xE1D100B2},
		{"strh r1, [r0]", 0xE1C010B0},
		{"ldrsb r0, [r1]", 0xE1D100D0},
		{"ldrh r4, [r0]", 0xE19040B0},
		{"strh r0, [r4]", 0xE1C400B0},
		{"ldrd r0, r1, [r2]", 0xE1C200D0},
		// Condicionales (varia el código de condición).
		{"beq 0", 0x0A000000},
		{"addne r0, r0, #1", 0x12800001},
		{"subeq sp, sp, #8", 0x024DDD08},
		{"bxne lr", 0x112FFF1E},
		// Espacio indefinido.
		{"udf #0", 0xE7F000F0},
	}
	for _, c := range casos {
		instr := dec.Decodificar(c.palabra)
		if instr.Operacion == OperacionVFP || instr.Operacion == OperacionVFPPila {
			t.Errorf("%s (0x%08X) capturada por VFP: %+v", c.que, c.palabra, instr)
		}
	}
}

// Thumb-2 y Thumb-16 ordinarios: la mitad alta en primera, como los lee el
// intérprete (palabra = hw1 | hw2<<16).
func TestThumbOrdinarioNoEsVFP(t *testing.T) {
	dec := &Decodificador{Thumb: true}
	casos := []struct {
		que  string
		hw1  uint16
		hw2  uint16
		dos16 bool
	}{
		{"sub.w sp, sp, #8", 0xF1AD, 0x0D08, true},
		{"add.w sp, sp, #8", 0xF10D, 0x0D08, true},
		{"sub sp, #8", 0xB082, 0, false},
		{"add sp, #8", 0xB002, 0, false},
		{"push {r4, lr}", 0xB510, 0, false},
		{"pop {r4, pc}", 0xBD10, 0, false},
		{"ldr r0, [sp, #4]", 0x9801, 0, false},
		{"str r0, [sp, #4]", 0x9001, 0, false},
		{"ldr.w r0, [sp, #4]", 0xF8DD, 0x0004, true},
		{"str.w r0, [sp, #4]", 0xF8CD, 0x0004, true},
		{"mov.w r0, #0", 0xF04F, 0x0000, true},
		{"movs r0, #0", 0x2000, 0, false},
		{"mrs r0, cpsr", 0xF3EF, 0x8000, true},
		{"msr cpsr_f, r0", 0xF380, 0x8800, true},
		{"mul r0, r1, r2", 0xFB01, 0xF002, true},
		{"mla r0, r1, r2, r3", 0xFB01, 0x3002, true},
		{"bx lr", 0x4770, 0, false},
		{"bl #8", 0xF000, 0xF804, true},
		{"ldmia r0!, {r1, r2}", 0xC806, 0, false},
		{"stmdb sp!, {r4, r5}", 0xE92D, 0x0030, true},
		{"cmp.w r0, #0", 0xF1B0, 0x0F00, true},
		{"it eq / addeq r0, #1", 0xBF08, 0x1C40, true},
		{"ldrh r4, [r0]", 0x8804, 0, false},
		{"strh r0, [r4]", 0x8020, 0, false},
		{"add.w r0, sp, r1", 0xEB0D, 0x0001, true},
		{"ldr.w r0, [pc, #16]", 0xF8DF, 0x0010, true},
	}
	for _, c := range casos {
		palabra := uint32(c.hw1)
		if c.dos16 {
			palabra |= uint32(c.hw2) << 16
		}
		instr := dec.Decodificar(palabra)
		if instr.Operacion == OperacionVFP || instr.Operacion == OperacionVFPPila {
			t.Errorf("Thumb %s (0x%08X) capturada por VFP: %+v", c.que, palabra, instr)
		}
	}
	// Ninguna palabra Thumb-2 con primera fuera del espacio de coprocesador
	// (EC/ED/EE/EF) puede ser VFP.
	for _, hw1 := range []uint16{0xF1AD, 0xF10D, 0xF8DD, 0xF3EF, 0xF380, 0xFB01, 0xF000, 0xE92D, 0xBF08} {
		for _, hw2 := range []uint16{0x0000, 0x0D08, 0xF804, 0x0030, 0xFFFF, 0x0A00} {
			palabra := uint32(hw1) | uint32(hw2)<<16
			instr := dec.Decodificar(palabra)
			if instr.Operacion == OperacionVFP || instr.Operacion == OperacionVFPPila {
				t.Errorf("Thumb hw1=0x%04X hw2=0x%04X reclamada como VFP: %+v", hw1, hw2, instr)
			}
		}
	}
}

// Variaciones de los bits D/N/M: los registros d16-d31 (y s16-s31) deben
// direccionarse por el quinto bit. Verifica los operandos decodificados.
func TestVFPRegistrosAltosDNM(t *testing.T) {
	dec := &Decodificador{}
	casos := []struct {
		que  string
		palabra uint32
		op   int
		rd, rn, rm uint8
	}{
		// NEON VADD/VSUB/VMUL.F32 (espacio incondicional): campos s-index.
		{"vadd.f32 d0,d1,d2", 0xF2010D02, vfpSumaVector, 0, 2, 4},
		{"vadd.f32 d16,d17,d18", 0xF2410DA2, vfpSumaVector, 32, 34, 36},
		{"vsub.f32 d31,d30,d29", 0xF26EFDAD, vfpRestaVector, 62, 60, 58},
		{"vmul.f32 d8,d9,d10", 0xF3098D1A, vfpProductoVector, 16, 18, 20},
		// VADD/VSUB/VMUL.F64: registros dobles (d-index = base s / 2).
		{"vadd.f64 d16,d17,d18", 0xEE710BA2, vfpSuma64, 32, 34, 36},
		{"vsub.f64 d8,d9,d10", 0xEE398B4A, vfpResta64, 16, 18, 20},
		{"vmul.f64 d31,d30,d29", 0xEE6EFBAD, vfpProducto64, 62, 60, 58},
	}
	for _, c := range casos {
		instr := dec.Decodificar(c.palabra)
		if instr.Operacion != OperacionVFP || instr.Inmediato != uint32(c.op) {
			t.Errorf("%s (0x%08X): op=%d inm=0x%X, esperado op=%d", c.que, c.palabra, instr.Operacion, instr.Inmediato, c.op)
			continue
		}
		if instr.Rd != c.rd || instr.Rn != c.rn || instr.Rm != c.rm {
			t.Errorf("%s (0x%08X): Rd=%d Rn=%d Rm=%d, esperado %d %d %d",
				c.que, c.palabra, instr.Rd, instr.Rn, instr.Rm, c.rd, c.rn, c.rm)
		}
	}
}

// Auditoría estructural: barrido determinista de palabras ARM con bits[27:26]
// = 00 (data-processing) y 01 (load/store) e instrucciones con cond=0xE; y
// barrido aleatorio mayor que el habitual. Ninguna puede ser VFP.
func TestVFPAuditaMascarasARM(t *testing.T) {
	dec := &Decodificador{}
	rdRn := []uint32{0, 1, 13, 14, 15}
	for _, opcode := range []uint32{0, 1, 2, 4, 5, 8, 9, 10, 11, 12, 13, 14, 15} {
		for _, s := range []uint32{0, 1} {
			for _, bit25 := range []uint32{0, 1} {
				for _, rn := range rdRn {
					for _, rd := range rdRn {
						for _, bajo := range []uint32{0x00, 0x0B, 0x0D, 0x0F, 0x10, 0xB0, 0xF0} {
							w := uint32(0xE0000000) | (bit25 << 25) | (opcode << 21) | (s << 20) |
								(rn << 16) | (rd << 12) | (bajo & 0xFF)
							if instr := dec.Decodificar(w); instr.Operacion == OperacionVFP || instr.Operacion == OperacionVFPPila {
								t.Fatalf("DP ARM 0x%08X (op=%d rn=%d rd=%d) capturada como VFP: %+v", w, opcode, rn, rd, instr)
							}
						}
					}
				}
			}
		}
	}
	for _, l := range []uint32{0, 1} {
		for _, b := range []uint32{0, 1} {
			for _, rn := range []uint32{0, 13, 14, 15} {
				for _, rd := range []uint32{0, 13, 14, 15} {
					for _, inm := range []uint32{0, 1, 4, 0xB, 0xF, 0x3FC} {
						w := uint32(0xE4000000) | (l << 20) | (b << 22) | (rn << 16) | (rd << 12) | (inm & 0xFFF)
						if instr := dec.Decodificar(w); instr.Operacion == OperacionVFP || instr.Operacion == OperacionVFPPila {
							t.Fatalf("load/store ARM 0x%08X capturada como VFP: %+v", w, instr)
						}
					}
				}
			}
		}
	}
	// Condiciones distintas de AL: el espacio condicional VFP es coprocesador.
	for _, cond := range []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14} {
		for _, base := range []uint32{0xEE300A00, 0xEE300B00, 0xED900A00, 0xED900B00, 0xEEB40A40} {
			coproc := (base >> 8) & 0xF
			if coproc != 0xA && coproc != 0xB {
				continue
			}
			instr := dec.Decodificar((cond << 28) | (base & 0x0FFFFFFF))
			if instr.Operacion != OperacionVFP {
				t.Errorf("cond=%d base=0x%08X: no decodificada como VFP", cond, base)
			}
		}
	}
}
