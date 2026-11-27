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
