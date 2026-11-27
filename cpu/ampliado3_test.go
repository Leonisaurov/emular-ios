package cpu

import (
	"testing"

	"nucleo/core"
)

func TestThumb2MOVWMOVT(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF241) // MOVW r0, #0x1234
	mem.Escribir16(0x02, 0x2034)
	mem.Escribir16(0x04, 0xF2C5) // MOVT r0, #0x5678
	mem.Escribir16(0x06, 0x6078)
	mem.Escribir16(0x08, 0xDF00) // SVC #0

	instr := (&Decodificador{Thumb: true}).Decodificar(0x2034<<16 | 0xF241)
	if !instr.Valida || instr.Operacion != OperacionMOVW || instr.Inmediato != 0x1234 || instr.Tamano != 4 {
		t.Fatalf("MOVW decodificado como %+v", instr)
	}
	instr = (&Decodificador{Thumb: true}).Decodificar(0x6078<<16 | 0xF2C5)
	if !instr.Valida || instr.Operacion != OperacionMOVT || instr.Inmediato != 0x5678 {
		t.Fatalf("MOVT decodificado como %+v", instr)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := ejecutarHasta(t, i, 10); err != nil {
		t.Fatalf("MOVW/MOVT: %v", err)
	}
	if i.Registros.R[0] != 0x56781234 {
		t.Fatalf("r0 = 0x%08X, esperado 0x56781234", i.Registros.R[0])
	}
}

func TestThumb2LDRSTRWNegativo(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0x0100
	mem.Escribir16(0x02, 0x1000)
	mem.Escribir16(0x04, 0xF240) // MOVW r1, #0x00AB
	mem.Escribir16(0x06, 0x01AB)
	mem.Escribir16(0x08, 0xF8C0) // STR.W r1, [r0, #0x10]
	mem.Escribir16(0x0A, 0x1010)
	mem.Escribir16(0x0C, 0xF240) // MOVW r4, #0x0120
	mem.Escribir16(0x0E, 0x1420)
	mem.Escribir16(0x10, 0xF854) // LDR.W r5, [r4, #-0x10]
	mem.Escribir16(0x12, 0x5010)
	mem.Escribir16(0x14, 0xDF00)

	instr := (&Decodificador{Thumb: true}).Decodificar(0x5010<<16 | 0xF854)
	if !instr.Valida || instr.Operacion != OperacionLDR || instr.Desplazamiento != -0x10 {
		t.Fatalf("LDR.W negativo decodificado como %+v", instr)
	}
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := ejecutarHasta(t, i, 10); err != nil {
		t.Fatalf("LDR.W negativo: %v", err)
	}
	if i.Registros.R[5] != 0xAB {
		t.Fatalf("r5 = 0x%X, esperado 0xAB", i.Registros.R[5])
	}
}

func TestThumb2LDRSTRW(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0x0100
	mem.Escribir16(0x02, 0x1000)
	mem.Escribir16(0x04, 0xF240) // MOVW r1, #0x00AB
	mem.Escribir16(0x06, 0x01AB)
	mem.Escribir16(0x08, 0xF8C0) // STR.W r1, [r0, #0x10]
	mem.Escribir16(0x0A, 0x1010)
	mem.Escribir16(0x0C, 0xF8D0) // LDR.W r2, [r0, #0x10]
	mem.Escribir16(0x0E, 0x2010)
	mem.Escribir16(0x10, 0xDF00) // SVC #0

	str := (&Decodificador{Thumb: true}).Decodificar(0x1010<<16 | 0xF8C0)
	if !str.Valida || str.Operacion != OperacionSTR || str.Tamano != 4 || str.Desplazamiento != 0x10 {
		t.Fatalf("STR.W decodificado como %+v", str)
	}
	ldr := (&Decodificador{Thumb: true}).Decodificar(0x2010<<16 | 0xF8D0)
	if !ldr.Valida || ldr.Operacion != OperacionLDR || ldr.Tamano != 4 || ldr.Rd != 2 {
		t.Fatalf("LDR.W decodificado como %+v", ldr)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := ejecutarHasta(t, i, 10); err != nil {
		t.Fatalf("LDR.W/STR.W: %v", err)
	}
	if mem.Leer32(0x110) != 0xAB || i.Registros.R[2] != 0xAB {
		t.Fatalf("mem[0x110]=0x%X r2=0x%X, esperados 0xAB", mem.Leer32(0x110), i.Registros.R[2])
	}
}
