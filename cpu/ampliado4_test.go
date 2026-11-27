package cpu

import (
	"testing"

	"nucleo/core"
)

func TestThumb2AdicionSustraccionInmediato(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF101) // ADD.W r0, r1, #5
	mem.Escribir16(0x02, 0x0005)
	mem.Escribir16(0x04, 0xF1A3) // SUB.W r2, r3, #2
	mem.Escribir16(0x06, 0x0202)
	mem.Escribir16(0x08, 0xDF00) // SVC #0

	add := (&Decodificador{Thumb: true}).Decodificar(0x0005<<16 | 0xF101)
	if !add.Valida || add.Operacion != OperacionADD || add.Inmediato != 5 || add.Tamano != 4 {
		t.Fatalf("ADD.W decodificado como %+v", add)
	}
	sub := (&Decodificador{Thumb: true}).Decodificar(0x0202<<16 | 0xF1A3)
	if !sub.Valida || sub.Operacion != OperacionSUB || sub.Inmediato != 2 {
		t.Fatalf("SUB.W decodificado como %+v", sub)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	i.Registros.R[1] = 3
	i.Registros.R[3] = 10
	if err := ejecutarHasta(t, i, 10); err != nil {
		t.Fatalf("ADD.W/SUB.W: %v", err)
	}
	if i.Registros.R[0] != 8 || i.Registros.R[2] != 8 {
		t.Fatalf("r0=0x%X r2=0x%X, esperados 8 y 8", i.Registros.R[0], i.Registros.R[2])
	}
}

func TestThumb2RegistroDesplazado(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xEB05) // ADD.W r4, r5, r6, LSL #2
	mem.Escribir16(0x02, 0x0486)
	mem.Escribir16(0x04, 0xEBA8) // SUB.W r7, r8, r9, LSR #1
	mem.Escribir16(0x06, 0x0759)
	mem.Escribir16(0x08, 0xEB10) // ADDS.W r1, r0, r2
	mem.Escribir16(0x0A, 0x0102)
	mem.Escribir16(0x0C, 0xDF00) // SVC #0

	add := (&Decodificador{Thumb: true}).Decodificar(0x0486<<16 | 0xEB05)
	if !add.Valida || add.Operacion != OperacionADD || add.Turno != DesplazamientoLSL ||
		add.Inmediato != 2 || add.Rm != 6 || add.Rn != 5 {
		t.Fatalf("ADD.W registro decodificado como %+v", add)
	}
	sub := (&Decodificador{Thumb: true}).Decodificar(0x0759<<16 | 0xEBA8)
	if !sub.Valida || sub.Operacion != OperacionSUB || sub.Turno != DesplazamientoLSR ||
		sub.Inmediato != 1 || sub.Rm != 9 {
		t.Fatalf("SUB.W registro decodificado como %+v", sub)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	i.Registros.R[5] = 1
	i.Registros.R[6] = 3
	i.Registros.R[8] = 10
	i.Registros.R[9] = 6
	i.Registros.R[0] = 0x7FFFFFFF
	i.Registros.R[2] = 1
	// Se detiene en el SVC para que las banderas no sean sobrescritas por
	// las palabras cero que siguen al programa.
	if err := ejecutarHasta(t, i, 4); err != nil {
		t.Fatalf("registro desplazado: %v", err)
	}
	if i.Registros.R[4] != 13 || i.Registros.R[7] != 7 {
		t.Fatalf("r4=0x%X r7=0x%X, esperados 13 y 7", i.Registros.R[4], i.Registros.R[7])
	}
	if i.Registros.R[1] != 0x80000000 || i.Registros.CPSR&(FlagN|FlagV) != FlagN|FlagV ||
		i.Registros.CPSR&FlagC != 0 {
		t.Fatalf("ADDS.W: r1=0x%X cpsr=0x%X", i.Registros.R[1], i.Registros.CPSR)
	}
}

func TestThumb2LDRDSTRD(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0x0100
	mem.Escribir16(0x02, 0x1000)
	mem.Escribir16(0x04, 0xF240) // MOVW r1, #0x0011
	mem.Escribir16(0x06, 0x0111)
	mem.Escribir16(0x08, 0xF240) // MOVW r2, #0x0022
	mem.Escribir16(0x0A, 0x0222)
	mem.Escribir16(0x0C, 0xE940) // STRD r1, r2, [r0, #8]
	mem.Escribir16(0x0E, 0x1202)
	mem.Escribir16(0x10, 0xF240) // MOVW r1, #0
	mem.Escribir16(0x12, 0x0100)
	mem.Escribir16(0x14, 0xF240) // MOVW r2, #0
	mem.Escribir16(0x16, 0x0200)
	mem.Escribir16(0x18, 0xE9C0) // LDRD r3, r4, [r0, #8]
	mem.Escribir16(0x1A, 0x3402)
	mem.Escribir16(0x1C, 0xDF00) // SVC #0

	strd := (&Decodificador{Thumb: true}).Decodificar(0x1202<<16 | 0xE940)
	if !strd.Valida || strd.Operacion != OperacionSTRD || strd.Desplazamiento != 8 || strd.Ra != 2 {
		t.Fatalf("STRD decodificado como %+v", strd)
	}
	ldrd := (&Decodificador{Thumb: true}).Decodificar(0x3402<<16 | 0xE9C0)
	if !ldrd.Valida || ldrd.Operacion != OperacionLDRD || ldrd.Ra != 4 {
		t.Fatalf("LDRD decodificado como %+v", ldrd)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := ejecutarHasta(t, i, 20); err != nil {
		t.Fatalf("LDRD/STRD: %v", err)
	}
	if mem.Leer32(0x108) != 0x11 || mem.Leer32(0x10C) != 0x22 ||
		i.Registros.R[3] != 0x11 || i.Registros.R[4] != 0x22 {
		t.Fatalf("mem=0x%X/0x%X r3=0x%X r4=0x%X", mem.Leer32(0x108), mem.Leer32(0x10C), i.Registros.R[3], i.Registros.R[4])
	}
}

func TestThumb2PushPop(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0x0011
	mem.Escribir16(0x02, 0x0011)
	mem.Escribir16(0x04, 0xF240) // MOVW r1, #0x0022
	mem.Escribir16(0x06, 0x0122)
	mem.Escribir16(0x08, 0xE92D) // PUSH.W {r0,r1}
	mem.Escribir16(0x0A, 0x0003)
	mem.Escribir16(0x0C, 0xF240) // MOVW r0, #0
	mem.Escribir16(0x0E, 0x0000)
	mem.Escribir16(0x10, 0xF240) // MOVW r1, #0
	mem.Escribir16(0x12, 0x0100)
	mem.Escribir16(0x14, 0xE8BD) // POP.W {r0,r1}
	mem.Escribir16(0x16, 0x0003)
	mem.Escribir16(0x18, 0xDF00) // SVC #0

	push := (&Decodificador{Thumb: true}).Decodificar(0x0003<<16 | 0xE92D)
	if !push.Valida || push.Operacion != OperacionPUSH || !push.Decrementar || push.Rn != 13 {
		t.Fatalf("PUSH.W decodificado como %+v", push)
	}
	pop := (&Decodificador{Thumb: true}).Decodificar(0x0003<<16 | 0xE8BD)
	if !pop.Valida || pop.Operacion != OperacionPOP || pop.Rn != 13 {
		t.Fatalf("POP.W decodificado como %+v", pop)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	i.Registros.R[13] = 0x200
	// Siete pasos: cuatro MOVW, PUSH.W, POP.W y SVC.
	if err := ejecutarHasta(t, i, 7); err != nil {
		t.Fatalf("PUSH.W/POP.W: %v", err)
	}
	if i.Registros.R[0] != 0x11 || i.Registros.R[1] != 0x22 || i.Registros.R[13] != 0x200 {
		t.Fatalf("r0=0x%X r1=0x%X sp=0x%X, esperados 0x11, 0x22 y 0x200",
			i.Registros.R[0], i.Registros.R[1], i.Registros.R[13])
	}
}

func TestThumb2OperacionesLogicasRegistro(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xEA01) // AND.W r0, r1, r2
	mem.Escribir16(0x02, 0x0002)
	mem.Escribir16(0x04, 0xEA81) // EOR.W r3, r1, r2
	mem.Escribir16(0x06, 0x0302)
	mem.Escribir16(0x08, 0xDF00)

	and := (&Decodificador{Thumb: true}).Decodificar(0x0002<<16 | 0xEA01)
	if !and.Valida || and.Operacion != OperacionAND {
		t.Fatalf("AND.W decodificado como %+v", and)
	}
	eor := (&Decodificador{Thumb: true}).Decodificar(0x0302<<16 | 0xEA81)
	if !eor.Valida || eor.Operacion != OperacionEOR {
		t.Fatalf("EOR.W decodificado como %+v", eor)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	i.Registros.R[1] = 0xFF
	i.Registros.R[2] = 0x0F
	if err := ejecutarHasta(t, i, 10); err != nil {
		t.Fatalf("lógicas Thumb-2: %v", err)
	}
	if i.Registros.R[0] != 0x0F || i.Registros.R[3] != 0xF0 {
		t.Fatalf("r0=0x%X r3=0x%X, esperados 0x0F y 0xF0", i.Registros.R[0], i.Registros.R[3])
	}
}
