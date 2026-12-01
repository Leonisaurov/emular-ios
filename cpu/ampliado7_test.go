package cpu

import (
	"testing"

	"nucleo/core"
)

func TestBLXYLDRpc(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir32(0x00, 0xE3A00011) // MOV r0, #0x11 (Thumb 0x10)
	mem.Escribir32(0x04, 0xE12FFF30) // BLX r0 -> LR=0x08, PC=0x10
	mem.Escribir32(0x08, 0xE59FF004) // LDR pc, [pc, #4] -> tabla en 0x14
	mem.Escribir16(0x10, 0x2107)     // MOVS r1, #7
	mem.Escribir16(0x12, 0x4770)     // BX lr -> PC=0x08
	mem.Escribir32(0x14, 0x00000024) // destino de la tabla
	mem.Escribir32(0x24, 0xE3A0202A) // MOV r2, #42
	mem.Escribir32(0x28, 0xEF000000) // SVC #0

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	if err := i.Paso(); err != nil {
		t.Fatalf("MOV: %v", err)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("BLX: %v", err)
	}
	if !i.Thumb || i.Registros.R[15] != 0x10 || i.Registros.R[14] != 0x08 {
		t.Fatalf("BLX: Thumb=%v PC=0x%X LR=0x%X", i.Thumb, i.Registros.R[15], i.Registros.R[14])
	}
	if !i.PorBLX || i.LRPrevio != 0 {
		t.Fatalf("BLX no capturó el LR previo: %+v", i)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("MOV Thumb: %v", err)
	}
	if i.Registros.R[1] != 7 {
		t.Fatalf("r1 = %d", i.Registros.R[1])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("BX lr: %v", err)
	}
	if i.Thumb || i.Registros.R[15] != 0x08 {
		t.Fatalf("tras BX: Thumb=%v PC=0x%X", i.Thumb, i.Registros.R[15])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("LDR pc: %v", err)
	}
	if i.Registros.R[15] != 0x24 {
		t.Fatalf("PC tras LDR pc = 0x%X, esperado 0x24", i.Registros.R[15])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("MOV final: %v", err)
	}
	if i.Registros.R[2] != 42 {
		t.Fatalf("r2 = %d", i.Registros.R[2])
	}
}

func TestLDMSTMConBloques(t *testing.T) {
	mem := core.NuevaMemoriaPlana(0x1000, nil)
	mem.Escribir32(0x00, 0xE3A0DC01) // MOV sp, #0x100
	mem.Escribir32(0x04, 0xE3A00011) // MOV r0, #0x11
	mem.Escribir32(0x08, 0xE92D4003) // STMDB sp!, {r0, r1, lr}
	mem.Escribir32(0x0C, 0xE3A00000) // MOV r0, #0
	mem.Escribir32(0x10, 0xE8BD8003) // LDMIA sp!, {r0, r1, pc}
	mem.Escribir32(0x20, 0xEF000000) // SVC #0

	i := NuevoInterpretador(&core.Registros{}, mem, nil)
	i.Registros.R[1] = 0x22
	i.Registros.R[14] = 0x20
	if err := i.Paso(); err != nil {
		t.Fatalf("MOV sp: %v", err)
	}

	if err := i.Paso(); err != nil {
		t.Fatalf("MOV r0: %v", err)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("STMDB: %v", err)
	}
	if i.Registros.R[13] != 0x100-12 {
		t.Fatalf("SP = 0x%X, esperado 0xF4", i.Registros.R[13])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("MOV r0 cero: %v", err)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("LDMIA pc: %v", err)
	}
	if i.Registros.R[15] != 0x20 || i.Registros.R[0] != 0x11 || i.Registros.R[1] != 0x22 {
		t.Fatalf("PC=0x%X r0=0x%X r1=0x%X", i.Registros.R[15], i.Registros.R[0], i.Registros.R[1])
	}
}
