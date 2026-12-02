package cpu

import (
	"testing"

	"nucleo/core"
)

func TestThumb16PushPop(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0x0011
	mem.Escribir16(0x02, 0x0011)
	mem.Escribir16(0x04, 0xF240) // MOVW r1, #0x0022
	mem.Escribir16(0x06, 0x0122)
	mem.Escribir16(0x08, 0xB403) // PUSH {r0,r1}
	mem.Escribir16(0x0A, 0xF240) // MOVW r0, #0
	mem.Escribir16(0x0C, 0x0000)
	mem.Escribir16(0x0E, 0xF240) // MOVW r1, #0
	mem.Escribir16(0x10, 0x0100)
	mem.Escribir16(0x12, 0xBC03) // POP {r0,r1}
	mem.Escribir16(0x14, 0xDF00)

	push := (&Decodificador{Thumb: true}).Decodificar(0xB403)
	if !push.Valida || push.Operacion != OperacionPUSH || push.Rn != 13 || !push.Decrementar {
		t.Fatalf("PUSH decodificado como %+v", push)
	}
	pop := (&Decodificador{Thumb: true}).Decodificar(0xBC03)
	if !pop.Valida || pop.Operacion != OperacionPOP || pop.Rn != 13 {
		t.Fatalf("POP decodificado como %+v", pop)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	i.Registros.R[13] = 0x200
	// Siete pasos: dos MOVW, PUSH, dos MOVW, POP y SVC.
	if err := ejecutarHasta(t, i, 7); err != nil {
		t.Fatalf("PUSH/POP: %v", err)
	}
	if i.Registros.R[0] != 0x11 || i.Registros.R[1] != 0x22 || i.Registros.R[13] != 0x200 {
		t.Fatalf("r0=0x%X r1=0x%X sp=0x%X", i.Registros.R[0], i.Registros.R[1], i.Registros.R[13])
	}
}

// cbz r5, +88 (0xB365): `i` vale 1 y es el bit 9. Leerlo del bit 10 anulaba
// el bit alto del desplazamiento; en _inflate_fast el CBZ que vuelve a la
// cabecera del bucle caía 64 bytes antes y decodificaba basura.
func TestThumb16CBZConBitI(t *testing.T) {
	decode := (&Decodificador{Thumb: true}).Decodificar(0xB365)
	if !decode.Valida || decode.Operacion != OperacionCBZ || decode.Rt != 5 ||
		decode.Desplazamiento != 88 {
		t.Fatalf("cbz r5,+88 decodificado como %+v", decode)
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	memoria.Escribir16(0x00, 0xB365) // CBZ r5, +88 → 0x5C
	memoria.Escribir16(0x5C, 0x2007) // MOVS r0, #7
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[5] = 0
	if err := i.Paso(); err != nil {
		t.Fatalf("CBZ: %v", err)
	}
	if i.Registros.R[15] != 0x5C {
		t.Fatalf("PC = 0x%X, esperado 0x5C", i.Registros.R[15])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("MOVS: %v", err)
	}
	if i.Registros.R[0] != 7 {
		t.Fatalf("r0 = %d, esperado 7", i.Registros.R[0])
	}
}

func TestThumb16CBZYAccesoSP(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0
	mem.Escribir16(0x02, 0x0000)
	mem.Escribir16(0x04, 0x9000) // STR r0, [SP]
	mem.Escribir16(0x06, 0xB001) // ADD SP, #4 (0xA001 es ADD r0,SP,#4)
	mem.Escribir16(0x08, 0xF240) // MOVW r1, #0xAB
	mem.Escribir16(0x0A, 0x01AB)
	mem.Escribir16(0x0C, 0x9100) // STR r1, [SP]
	mem.Escribir16(0x0E, 0xB110) // CBZ r0, +4 -> 0x16 (PC base = dirección + 4)
	mem.Escribir16(0x10, 0xDF00) // no ejecutado
	mem.Escribir16(0x16, 0xF240) // MOVW r2, #0x2A
	mem.Escribir16(0x18, 0x022A)
	mem.Escribir16(0x1A, 0xDF00)

	cbz := (&Decodificador{Thumb: true}).Decodificar(0xB110)
	if !cbz.Valida || cbz.Operacion != OperacionCBZ || cbz.Desplazamiento != 4 {
		t.Fatalf("CBZ decodificado como %+v", cbz)
	}
	strSP := (&Decodificador{Thumb: true}).Decodificar(0x9100)
	if !strSP.Valida || strSP.Operacion != OperacionSTR || strSP.Rn != 13 {
		t.Fatalf("STR SP decodificado como %+v", strSP)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	i.Registros.R[13] = 0x200
	if err := i.Paso(); err != nil {
		t.Fatalf("MOVW: %v", err)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("STR SP: %v", err)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("ADD SP: %v", err)
	}
	if i.Registros.R[13] != 0x204 {
		t.Fatalf("SP = 0x%X, esperado 0x204", i.Registros.R[13])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("MOVW r1: %v", err)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("STR SP r1: %v", err)
	}
	if uint32(mem.Leer16(0x204)) != 0xAB {
		t.Fatalf("memoria[0x204] = 0x%X", mem.Leer16(0x204))
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("CBZ: %v", err)
	}
	if i.Registros.R[15] != 0x16 {
		t.Fatalf("PC = 0x%X, esperado 0x16", i.Registros.R[15])
	}
}
