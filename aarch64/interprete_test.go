package aarch64

import (
	"testing"

	"nucleo/core"
)

func TestDecodificadorAArch64(t *testing.T) {
	casos := []struct {
		palabra uint32
		op      Operacion
	}{
		{0xD2824680, OperacionMOVZ},
		{0xE2AACF00, OperacionMOVK},
		{0x91002001, OperacionADD},
		{0xD1002001, OperacionSUB},
		{0x14000002, OperacionB},
		{0xD65F03C0, OperacionRET},
		{0xF9000041, OperacionSTR},
		{0xF9400043, OperacionLDR},
	}
	for _, caso := range casos {
		instr := Decodificar(caso.palabra)
		if !instr.Valida || instr.Operacion != caso.op {
			t.Fatalf("0x%08X decodificado como %+v, esperado %d", caso.palabra, instr, caso.op)
		}
	}
	if instr := Decodificar(0x00000000); instr.Valida {
		t.Fatalf("palabra inválida aceptada: %+v", instr)
	}
}

func TestProgramaAArch64(t *testing.T) {
	mem := core.NuevaMemoriaPlana(0x1000, nil)
	programa := []uint32{
		0xD2824680, // MOVZ x0, #0x1234
		0xE2AACF00, // MOVK x0, #0x5678, LSL #16
		0xD2802002, // MOVZ x2, #0x100
		0x91002001, // ADD x1, x0, #8
		0xF9000041, // STR x1, [x2]
		0xF9400043, // LDR x3, [x2]
		0x14000002, // B +8 -> 0x20
		0x00000000, // no ejecutada
		0xD2800024, // MOVZ x4, #1
		0xD65F03C0, // RET x30
	}
	for i, palabra := range programa {
		mem.Escribir32(uint32(i)*4, palabra)
	}

	cpu := Nueva(mem)
	cpu.Reg.R[30] = 0x40
	for paso := 0; paso < 7; paso++ {
		if err := cpu.Paso(); err != nil {
			t.Fatalf("paso %d: %v", paso, err)
		}
	}
	if cpu.Reg.R[0] != 0x56781234 {
		t.Fatalf("x0 = 0x%X, esperado 0x56781234", cpu.Reg.R[0])
	}
	if cpu.Reg.R[1] != 0x5678123C || cpu.Reg.R[3] != cpu.Reg.R[1] {
		t.Fatalf("x1=0x%X x3=0x%X", cpu.Reg.R[1], cpu.Reg.R[3])
	}
	valor, err := cpu.leer64(0x100)
	if err != nil || valor != cpu.Reg.R[1] {
		t.Fatalf("memoria[0x100] = 0x%X (%v)", valor, err)
	}
	if cpu.Reg.PC != 0x20 {
		t.Fatalf("PC tras B = 0x%X, esperado 0x20", cpu.Reg.PC)
	}
	if err := cpu.Paso(); err != nil { // MOVZ x4, #1
		t.Fatalf("MOVZ tras B: %v", err)
	}
	if cpu.Reg.R[4] != 1 {
		t.Fatalf("x4 = %d, esperado 1", cpu.Reg.R[4])
	}
	if err := cpu.Paso(); err != nil { // RET
		t.Fatalf("RET: %v", err)
	}
	if cpu.Reg.PC != 0x40 {
		t.Fatalf("PC tras RET = 0x%X, esperado 0x40", cpu.Reg.PC)
	}
}

func TestAArch64BytesMediaYBLR(t *testing.T) {
	mem := core.NuevaMemoriaPlana(0x1000, nil)
	programa := []uint32{
		0xD2800680, // MOVZ x0, #0x34
		0xD2804002, // MOVZ x2, #0x200
		0x39000040, // STRB w0, [x2]
		0x39400041, // LDRB w1, [x2]
		0x79000840, // STRH w0, [x2, #2]
		0x79400843, // LDRH w3, [x2, #2]
		0xD2800484, // MOVZ x4, #0x24
		0xD63F0080, // BLR x4 -> PC=0x24, x30=0x20
		0x00000000, // no ejecutado
		0xD4000001, // SVC #0
	}
	for i, palabra := range programa {
		mem.Escribir32(uint32(i)*4, palabra)
	}
	cpu := Nueva(mem)
	for paso := 0; paso < 8; paso++ {
		if err := cpu.Paso(); err != nil {
			t.Fatalf("paso %d: %v", paso, err)
		}
	}
	if cpu.Reg.R[1] != 0x34 || cpu.Reg.R[3] != 0x34 {
		t.Fatalf("x1=0x%X x3=0x%X", cpu.Reg.R[1], cpu.Reg.R[3])
	}
	if cpu.Reg.R[30] != 0x20 || cpu.Reg.PC != 0x24 {
		t.Fatalf("x30=0x%X PC=0x%X", cpu.Reg.R[30], cpu.Reg.PC)
	}
	if err := cpu.Paso(); err != nil {
		t.Fatalf("SVC: %v", err)
	}
	if !cpu.Terminada {
		t.Fatal("SVC #0 no terminó la CPU")
	}
}

func TestAArch64ParesADRYSaltosDeBit(t *testing.T) {
	mem := core.NuevaMemoriaPlana(0x1000, nil)
	programa := []uint32{
		0xD2800220, // MOVZ x0, #0x11
		0xD2800461, // MOVZ x1, #0x23
		0xD2804002, // MOVZ x2, #0x200
		0xA9000440, // STP x0, x1, [x2]
		0xA9401043, // LDP x3, x4, [x2]
		0x10000085, // ADR x5, +0x10
		0x34000040, // TBZ x0, #0, +8 (no tomado)
		0x37000041, // TBNZ x1, #0, +8 (tomado: bit0 de 0x23 es 1)
		0x00000000, // no ejecutado
		0xD4000001, // SVC #0
	}
	for i, palabra := range programa {
		mem.Escribir32(uint32(i)*4, palabra)
	}
	cpu := Nueva(mem)
	for paso := 0; paso < 8; paso++ {
		if err := cpu.Paso(); err != nil {
			t.Fatalf("paso %d: %v", paso, err)
		}
	}
	if cpu.Reg.R[3] != 0x11 || cpu.Reg.R[4] != 0x23 {
		t.Fatalf("x3=0x%X x4=0x%X", cpu.Reg.R[3], cpu.Reg.R[4])
	}
	if cpu.Reg.R[5] != 0x24 {
		t.Fatalf("x5=0x%X, esperado 0x24", cpu.Reg.R[5])
	}
	if cpu.Reg.PC != 0x24 {
		t.Fatalf("PC=0x%X, esperado 0x24", cpu.Reg.PC)
	}
	if err := cpu.Paso(); err != nil { // SVC #0 en 0x24
		t.Fatalf("SVC: %v", err)
	}
	if !cpu.Terminada {
		t.Fatal("SVC #0 no terminó la CPU")
	}
}

func TestAArch64NuevasCodificaciones(t *testing.T) {
	mem := core.NuevaMemoriaPlana(0x1000, nil)
	programa := []uint32{
		0xD28000A0, // MOVZ x0, #5
		0x31001401, // ADDS x1, x0, #5
		0x7100141F, // SUBS xzr, x1, #5 -> Z=1, C=1
		0xD3800C02, // LSL x2, x0, #3
		0xD3C00803, // ASR x3, x0, #2
		0xAA0103E4, // MOV x4, x1
		0x34000041, // CBZ x0, +8 (no tomado: x0=5)
		0x94000002, // BL +8 -> 0x24, x30=0x20
		0x00000000, // no ejecutado
		0xD4000001, // SVC #0
	}
	for i, palabra := range programa {
		mem.Escribir32(uint32(i)*4, palabra)
	}
	cpu := Nueva(mem)
	for paso := 0; paso < 8; paso++ {
		if err := cpu.Paso(); err != nil {
			t.Fatalf("paso %d: %v", paso, err)
		}
	}
	if cpu.Reg.R[1] != 10 || cpu.Reg.R[2] != 40 || cpu.Reg.R[3] != 1 || cpu.Reg.R[4] != 10 {
		t.Fatalf("x1=%d x2=%d x3=%d x4=%d", cpu.Reg.R[1], cpu.Reg.R[2], cpu.Reg.R[3], cpu.Reg.R[4])
	}
	if cpu.Reg.NZCV&(1<<30) == 0 || cpu.Reg.NZCV&(1<<29) == 0 {
		t.Fatalf("banderas NZCV = 0x%X, esperadas Z y C", cpu.Reg.NZCV)
	}
	if cpu.Reg.PC != 0x24 || cpu.Reg.R[30] != 0x20 {
		t.Fatalf("tras BL: PC=0x%X LR=0x%X", cpu.Reg.PC, cpu.Reg.R[30])
	}
	if err := cpu.Paso(); err != nil { // SVC #0 en 0x24
		t.Fatalf("SVC: %v", err)
	}
	if !cpu.Terminada {
		t.Fatal("SVC #0 no terminó la CPU")
	}
}

func TestAArch64SinEstado(t *testing.T) {
	cpu := &CPU{}
	if err := cpu.Paso(); err == nil {
		t.Fatal("se esperaba error sin registros o memoria")
	}
}
