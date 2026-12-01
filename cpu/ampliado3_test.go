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

func TestThumb2MOVWModificado(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF04F) // MOV.W r0, #0x7F
	mem.Escribir16(0x02, 0x007F)
	// MOV.W r1, #0x134: keystone emite F44F 719A (i=1, imm3=7, imm8=0x9A),
	// porque 0x134 solo es representable por la rama rotada de
	// ThumbExpandImm. F04F 1134 codifica 0x340034.
	mem.Escribir16(0x04, 0xF44F)
	mem.Escribir16(0x06, 0x719A)
	mem.Escribir16(0x08, 0xDF00)

	instr := (&Decodificador{Thumb: true}).Decodificar(0x007F<<16 | 0xF04F)
	if !instr.Valida || instr.Operacion != OperacionMOV || instr.Inmediato != 0x7F || instr.Tamano != 4 {
		t.Fatalf("MOV.W decodificado como %+v", instr)
	}
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := ejecutarHasta(t, i, 10); err != nil {
		t.Fatalf("MOV.W: %v", err)
	}
	if i.Registros.R[0] != 0x7F || i.Registros.R[1] != 0x134 {
		t.Fatalf("r0=0x%X r1=0x%X, esperados 0x7F y 0x134", i.Registros.R[0], i.Registros.R[1])
	}
}

func TestThumb2CargaRegistroConSigno(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0x100
	mem.Escribir16(0x02, 0x1000)
	mem.Escribir16(0x04, 0xF240) // MOVW r1, #0x80
	mem.Escribir16(0x06, 0x0180)
	mem.Escribir16(0x08, 0xF880) // STRB.W r1, [r0]
	mem.Escribir16(0x0A, 0x1C00)
	mem.Escribir16(0x0C, 0xF990) // LDRSB.W r2, [r0]
	mem.Escribir16(0x0E, 0x2C00)
	mem.Escribir16(0x10, 0xF240) // MOVW r3, #0
	mem.Escribir16(0x12, 0x3000)
	mem.Escribir16(0x14, 0xF854) // LDR.W r4, [r4, r3] (offset de registro cero)
	mem.Escribir16(0x16, 0x4003)
	mem.Escribir16(0x18, 0xDF00)

	instr := (&Decodificador{Thumb: true}).Decodificar(0x2000<<16 | 0xF990)
	if !instr.Valida || instr.Operacion != OperacionLDRSB || !instr.ConSigno {
		t.Fatalf("LDRSB.W decodificado como %+v", instr)
	}
	instr = (&Decodificador{Thumb: true}).Decodificar(0x4003<<16 | 0xF854)
	if !instr.Valida || !instr.OffsetRegistro || instr.Rm != 3 {
		t.Fatalf("LDR.W registro decodificado como %+v", instr)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	// Se coloca la base del LDR.W de registro en r4 antes del bucle de tests.
	i.Registros.R[4] = 0x100
	if err := ejecutarHasta(t, i, 14); err != nil {
		t.Fatalf("LDRSB.W / LDR.W registro: %v", err)
	}
	if i.Registros.R[2] != 0xFFFFFF80 || i.Registros.R[4] != 0x80 {
		t.Fatalf("r2=0x%X r4=0x%X, esperados 0xFFFFFF80 y 0x80", i.Registros.R[2], i.Registros.R[4])
	}
}

func TestThumb2BytesYMediaPalabra(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0x0100
	mem.Escribir16(0x02, 0x1000)
	mem.Escribir16(0x04, 0xF240) // MOVW r1, #0x00AB
	mem.Escribir16(0x06, 0x01AB)
	mem.Escribir16(0x08, 0xF880) // STRB.W r1, [r0, #8]
	mem.Escribir16(0x0A, 0x1C08)
	mem.Escribir16(0x0C, 0xF8A0) // STRH.W r1, [r0, #0xC]
	mem.Escribir16(0x0E, 0x1C0C)
	mem.Escribir16(0x10, 0xF890) // LDRB.W r2, [r0, #8]
	mem.Escribir16(0x12, 0x2C08)
	mem.Escribir16(0x14, 0xF8B0) // LDRH.W r3, [r0, #0xC]
	mem.Escribir16(0x16, 0x3C0C)
	mem.Escribir16(0x18, 0xDF00) // SVC #0

	estrb := (&Decodificador{Thumb: true}).Decodificar(0x1C08<<16 | 0xF880)
	if !estrb.Valida || estrb.Operacion != OperacionSTRB || estrb.Ancho != 1 {
		t.Fatalf("STRB.W decodificado como %+v", estrb)
	}
	ldrh := (&Decodificador{Thumb: true}).Decodificar(0x3C0C<<16 | 0xF8B0)
	if !ldrh.Valida || ldrh.Operacion != OperacionLDRH || ldrh.Ancho != 2 {
		t.Fatalf("LDRH.W decodificado como %+v", ldrh)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := ejecutarHasta(t, i, 12); err != nil {
		t.Fatalf("Thumb-2 bytes/media: %v", err)
	}
	if mem.Leer8(0x108) != 0xAB || mem.Leer16(0x10C) != 0xAB ||
		i.Registros.R[2] != 0xAB || i.Registros.R[3] != 0xAB {
		t.Fatalf("mem8=0x%X mem16=0x%X r2=0x%X r3=0x%X",
			mem.Leer8(0x108), mem.Leer16(0x10C), i.Registros.R[2], i.Registros.R[3])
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
	mem.Escribir16(0x12, 0x5C10)
	mem.Escribir16(0x14, 0xDF00)

	instr := (&Decodificador{Thumb: true}).Decodificar(0x5C10<<16 | 0xF854)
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
