package cpu

import (
	"errors"
	"testing"

	"nucleo/core"
)

func escenarioPrograma(t *testing.T, palabras ...uint32) (*Interpretador, *core.RegistroEventos, *core.MemoriaPlana) {
	t.Helper()
	return nuevoEscenarioTamano(t, 0x1000, palabras...)
}

func ejecutarHasta(t *testing.T, i *Interpretador, max int) error {
	t.Helper()
	for n := 0; n < max; n++ {
		if err := i.Paso(); err != nil {
			return err
		}
	}
	return nil
}

func TestLazoCondicionalA32(t *testing.T) {
	i, _, _ := escenarioPrograma(t,
		0xE3A00005, // MOV r0, #5
		0xE3A01000, // MOV r1, #0
		0xE0811000, // ADD r1, r1, r0
		0xE2500001, // SUBS r0, r0, #1
		0x1AFFFFFC, // BNE 0x08
		0xEF000000, // SVC #0
	)
	// 2 instrucciones iniciales + 5 iteraciones de 3 + SVC final = 18 pasos.
	if err := ejecutarHasta(t, i, 18); err != nil {
		t.Fatalf("lazo: %v", err)
	}
	if i.Registros.R[0] != 0 || i.Registros.R[1] != 15 {
		t.Fatalf("lazo: r0=0x%X r1=0x%X, esperados 0 y 15", i.Registros.R[0], i.Registros.R[1])
	}
	if i.Registros.R[15] != 0x18 {
		t.Fatalf("PC final = 0x%X, esperado 0x18", i.Registros.R[15])
	}
}

func TestLDMYSTM(t *testing.T) {
	i, _, mem := escenarioPrograma(t,
		0xE3A00C01, // MOV r0, #0x100
		0xE3A01011, // MOV r1, #0x11
		0xE3A02022, // MOV r2, #0x22
		0xE3A03033, // MOV r3, #0x33
		0xE8A0000E, // STM r0!, {r1,r2,r3}
		0xE3A01000, // MOV r1, #0
		0xE3A02000, // MOV r2, #0
		0xE3A03000, // MOV r3, #0
		0xE3A00C01, // MOV r0, #0x100 (reapuntar tras el writeback del STM)
		0xE8B0000E, // LDM r0!, {r1,r2,r3}
		0xEF000000, // SVC #0
	)
	if err := ejecutarHasta(t, i, 20); err != nil {
		t.Fatalf("LDM/STM: %v", err)
	}
	if mem.Leer32(0x100) != 0x11 || mem.Leer32(0x104) != 0x22 || mem.Leer32(0x108) != 0x33 {
		t.Fatalf("STM escribió %08X %08X %08X", mem.Leer32(0x100), mem.Leer32(0x104), mem.Leer32(0x108))
	}
	if i.Registros.R[1] != 0x11 || i.Registros.R[2] != 0x22 || i.Registros.R[3] != 0x33 {
		t.Fatalf("LDM restauró r1=%X r2=%X r3=%X", i.Registros.R[1], i.Registros.R[2], i.Registros.R[3])
	}
	if i.Registros.R[0] != 0x10C {
		t.Fatalf("base con writeback = 0x%X, esperado 0x10C", i.Registros.R[0])
	}
}

func TestSVCConManejador(t *testing.T) {
	i, eventos, _ := escenarioPrograma(t, 0xEF000007)
	var numero uint32
	i.AlSVC = func(n uint32) { numero = n }
	if err := i.Paso(); err != nil {
		t.Fatalf("SVC: %v", err)
	}
	if numero != 7 {
		t.Fatalf("manejador recibió %d, esperado 7", numero)
	}
	lista := eventos.Eventos()
	if len(lista) != 1 || lista[0].Categoria != "hle" || lista[0].Mensaje != "svc #7" {
		t.Fatalf("eventos = %+v", lista)
	}
}

func TestThumbBLYBX(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF000) // primer halfword de BL
	mem.Escribir16(0x02, 0xF80E) // J1=J2=1 -> I1=I2=0; destino 0x20
	mem.Escribir16(0x04, 0xDF00) // SVC #0 al volver
	mem.Escribir16(0x20, 0x2007) // MOVS r0, #7
	mem.Escribir16(0x22, 0x4770) // BX lr
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true

	if err := i.Paso(); err != nil { // BL
		t.Fatalf("BL Thumb: %v", err)
	}
	if i.Registros.R[15] != 0x20 || i.Registros.R[14] != 0x05 {
		t.Fatalf("BL: PC=0x%X LR=0x%X, esperados 0x20 y 0x05", i.Registros.R[15], i.Registros.R[14])
	}
	if err := i.Paso(); err != nil { // MOVS r0, #7
		t.Fatalf("MOV Thumb en subrutina: %v", err)
	}
	if i.Registros.R[0] != 7 {
		t.Fatalf("r0 = 0x%X, esperado 7", i.Registros.R[0])
	}
	if err := i.Paso(); err != nil { // BX lr
		t.Fatalf("BX: %v", err)
	}
	if i.Registros.R[15] != 0x04 || !i.Thumb {
		t.Fatalf("BX: PC=0x%X Thumb=%v, esperados 0x04 y true", i.Registros.R[15], i.Thumb)
	}
	if err := i.Paso(); err != nil { // SVC al volver
		t.Fatalf("SVC Thumb: %v", err)
	}
	if !i.Thumb {
		t.Fatal("BX cambió incorrectamente el estado a A32")
	}
}

func TestBytesYWriteback(t *testing.T) {
	i, _, mem := escenarioPrograma(t,
		0xE3A00C01, // MOV r0, #0x100
		0xE3A010AB, // MOV r1, #0xAB
		0xE4C01004, // STRB r1, [r0], #4  (post-index)
		0xE3A01000, // MOV r1, #0
		0xE5501004, // LDRB r1, [r0, #-4]
		0xEF000000, // SVC #0
	)
	if err := ejecutarHasta(t, i, 20); err != nil {
		t.Fatalf("bytes: %v", err)
	}
	if mem.Leer8(0x100) != 0xAB {
		t.Fatalf("mem[0x100] = 0x%X, esperado 0xAB", mem.Leer8(0x100))
	}
	if i.Registros.R[0] != 0x104 || i.Registros.R[1] != 0xAB {
		t.Fatalf("r0=0x%X r1=0x%X, esperados 0x104 y 0xAB", i.Registros.R[0], i.Registros.R[1])
	}
}

func TestAdicionConCarry(t *testing.T) {
	i, _, _ := escenarioPrograma(t,
		0xE3E00000, // MVN r0, #0  -> 0xFFFFFFFF
		0xE3A01001, // MOV r1, #1
		0xE0902001, // ADDS r2, r0, r1 -> 0, C=1, Z=1
		0xE0A03001, // ADC  r3, r0, r1 -> 1
		0xEF000000, // SVC #0
	)
	if err := ejecutarHasta(t, i, 20); err != nil {
		t.Fatalf("ADC: %v", err)
	}
	if i.Registros.R[2] != 0 || i.Registros.R[3] != 1 {
		t.Fatalf("r2=0x%X r3=0x%X, esperados 0 y 1", i.Registros.R[2], i.Registros.R[3])
	}
}

func TestErrorSinEstado(t *testing.T) {
	i := &Interpretador{}
	if err := i.Paso(); !errors.Is(err, ErrSinEstado) {
		t.Fatalf("Paso devolvió %v, esperado ErrSinEstado", err)
	}
}
