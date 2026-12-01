package cpu

import (
	"testing"

	"nucleo/core"
)

func TestMemoriaDesplazamientoRegistroA32(t *testing.T) {
	i, _, mem := escenarioPrograma(t,
		0xE3A00C01, // MOV r0, #0x100
		0xE3A01004, // MOV r1, #4
		0xE3A020AB, // MOV r2, #0xAB
		0xE7802001, // STR r2, [r0, r1]
		0xE7903001, // LDR r3, [r0, r1]
		0xEF000000, // SVC #0
	)
	if err := ejecutarHasta(t, i, 20); err != nil {
		t.Fatalf("offset de registro: %v", err)
	}
	if mem.Leer32(0x104) != 0xAB || i.Registros.R[3] != 0xAB {
		t.Fatalf("mem[0x104]=0x%X r3=0x%X, esperados 0xAB", mem.Leer32(0x104), i.Registros.R[3])
	}
}

func TestCargasConSigno(t *testing.T) {
	i, _, _ := escenarioPrograma(t,
		0xE3A00C01, // MOV r0, #0x100
		0xE3A01080, // MOV r1, #0x80
		0xE1C010B0, // STRH r1, [r0]
		0xE1D020B0, // LDRH r2, [r0]
		0xE1D030D0, // LDRSB r3, [r0] -> 0xFFFFFF80
		0xE1D040F0, // LDRSH r4, [r0] -> 0x00000080
		0xEF000000, // SVC #0
	)
	if err := ejecutarHasta(t, i, 20); err != nil {
		t.Fatalf("cargas con signo: %v", err)
	}
	if i.Registros.R[2] != 0x80 || i.Registros.R[3] != 0xFFFFFF80 || i.Registros.R[4] != 0x80 {
		t.Fatalf("r2=0x%X r3=0x%X r4=0x%X, esperados 0x80, 0xFFFFFF80, 0x80",
			i.Registros.R[2], i.Registros.R[3], i.Registros.R[4])
	}
}

func TestMRSYMSR(t *testing.T) {
	i, _, _ := escenarioPrograma(t,
		0xE3A00002, // MOV r0, #2
		0xE121F000, // MSR CPSR_c, r0
		0xE10F1000, // MRS r1, CPSR
		0xEF000000, // SVC #0
	)
	if err := ejecutarHasta(t, i, 20); err != nil {
		t.Fatalf("MRS/MSR: %v", err)
	}
	if i.Registros.CPSR != 2 || i.Registros.R[1] != 2 {
		t.Fatalf("CPSR=0x%X r1=0x%X, esperados 2 y 2", i.Registros.CPSR, i.Registros.R[1])
	}
}

func TestThumbOffsetRegistroYConSigno(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	for dir, valor := range map[uint32]uint16{
		0x00: 0x4801, // LDR r0, [PC, #4] -> 0x100
		0x02: 0x21AB, // MOVS r1, #0xAB
		0x04: 0xE002, // B +4 -> salta la tabla de literales
		0x08: 0x0100, // dato: 0x00000100
		0x0C: 0x8001, // STRH r1, [r0]
		0x0E: 0x2200, // MOVS r2, #0
		0x10: 0x5883, // LDRH r3, [r0, r2] (op=10, Rm=r2)
		0x12: 0x5684, // LDRSB r4, [r0, r2] (0101 011 Rm Rn Rt)
		0x14: 0xDF00, // SVC #0
	} {
		mem.Escribir16(dir, valor)
	}
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := ejecutarHasta(t, i, 20); err != nil {
		t.Fatalf("Thumb offset/con signo: %v", err)
	}
	if i.Registros.R[3] != 0xAB || i.Registros.R[4] != 0xFFFFFFAB {
		t.Fatalf("r3=0x%X r4=0x%X, esperados 0xAB y 0xFFFFFFAB", i.Registros.R[3], i.Registros.R[4])
	}
}

func TestThumb2BW(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF000) // primera media palabra
	mem.Escribir16(0x02, 0xB804) // B.W +8 (J1=J2=1 -> I1=I2=0)
	mem.Escribir16(0x04, 0xDF00) // SVC que debe saltarse
	mem.Escribir16(0x0C, 0x2007) // MOVS r0, #7
	mem.Escribir16(0x0E, 0xDF00) // SVC #0
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true

	instr := (&Decodificador{Thumb: true}).Decodificar(0xB804<<16 | 0xF000)
	if !instr.Valida || instr.Operacion != OperacionB || instr.Tamano != 4 {
		t.Fatalf("B.W decodificado como %+v", instr)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("B.W: %v", err)
	}
	if i.Registros.R[15] != 0x0C {
		t.Fatalf("destino B.W = 0x%X, esperado 0x0C", i.Registros.R[15])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("MOV tras B.W: %v", err)
	}
	if i.Registros.R[0] != 7 {
		t.Fatalf("r0 = 0x%X, esperado 7", i.Registros.R[0])
	}
}
