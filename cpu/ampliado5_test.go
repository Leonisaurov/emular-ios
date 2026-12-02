package cpu

import (
	"testing"

	"nucleo/core"
)

func TestThumb2PruebasYMVNRegistro(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xEA10) // TST.W r0, r1
	mem.Escribir16(0x02, 0x0F01)
	mem.Escribir16(0x04, 0xEBB0) // CMP.W r0, r1
	mem.Escribir16(0x06, 0x0F01)
	mem.Escribir16(0x08, 0xEBEF) // MVN.W r2, r1
	mem.Escribir16(0x0A, 0x0201)
	mem.Escribir16(0x0C, 0xDF00)

	tst := (&Decodificador{Thumb: true}).Decodificar(0x0F01<<16 | 0xEA10)
	if !tst.Valida || tst.Operacion != OperacionTST || tst.Rd != 0xF {
		t.Fatalf("TST.W decodificado como %+v", tst)
	}
	cmp := (&Decodificador{Thumb: true}).Decodificar(0x0F01<<16 | 0xEBB0)
	if !cmp.Valida || cmp.Operacion != OperacionCMP {
		t.Fatalf("CMP.W decodificado como %+v", cmp)
	}
	mvn := (&Decodificador{Thumb: true}).Decodificar(0x0201<<16 | 0xEBEF)
	if !mvn.Valida || mvn.Operacion != OperacionMVN || mvn.Rn != 16 {
		t.Fatalf("MVN.W decodificado como %+v", mvn)
	}

	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	i.Registros.R[0] = 0
	i.Registros.R[1] = 0
	if err := i.Paso(); err != nil {
		t.Fatalf("TST.W: %v", err)
	}
	if i.Registros.CPSR&FlagZ == 0 {
		t.Fatalf("TST.W no fijó Z: cpsr=0x%X", i.Registros.CPSR)
	}
	i.Registros.R[0] = 1
	i.Registros.R[1] = 2
	if err := i.Paso(); err != nil {
		t.Fatalf("CMP.W: %v", err)
	}
	if i.Registros.CPSR&FlagN == 0 || i.Registros.CPSR&FlagC != 0 {
		t.Fatalf("CMP.W banderas incorrectas: 0x%X", i.Registros.CPSR)
	}
	i.Registros.R[1] = 0
	if err := i.Paso(); err != nil {
		t.Fatalf("MVN.W: %v", err)
	}
	if i.Registros.R[2] != 0xFFFFFFFF {
		t.Fatalf("r2 = 0x%X, esperado 0xFFFFFFFF", i.Registros.R[2])
	}
}

func TestThumb2MVNviaORNRegistro(t *testing.T) {
	// El IPA usa `mvn.w r1, sb`, codificado como ORN con Rn=PC.
	const palabra = 0x0109EA6F
	dec := (&Decodificador{Thumb: true}).Decodificar(palabra)
	if !dec.Valida || dec.Operacion != OperacionMVN || dec.Rn != 16 ||
		dec.Rd != 1 || dec.Rm != 9 {
		t.Fatalf("MVN.W r1,r9 = %+v", dec)
	}

	mem := core.NuevaMemoriaPlana(0x100, nil)
	mem.Escribir16(0, 0xEA6F)
	mem.Escribir16(2, 0x0109)
	i := NuevoInterpretador(&core.Registros{}, mem, nil)
	i.Thumb = true
	i.Registros.R[9] = 0x0F0F0F0F
	if err := i.Paso(); err != nil {
		t.Fatalf("MVN.W Thumb-2: %v", err)
	}
	if got := i.Registros.R[1]; got != 0xF0F0F0F0 {
		t.Fatalf("r1 = 0x%08X, esperado 0xF0F0F0F0", got)
	}
}

func TestThumb2MOVRegistroT3(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xEA0F) // MOV.W r0, r1, LSL #2
	mem.Escribir16(0x02, 0x0081)
	mem.Escribir16(0x04, 0xDF00)

	instr := (&Decodificador{Thumb: true}).Decodificar(0x0081<<16 | 0xEA0F)
	if !instr.Valida || instr.Operacion != OperacionMOV || instr.Rn != 16 || instr.Inmediato != 2 {
		t.Fatalf("MOV.W registro decodificado como %+v", instr)
	}
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	i.Registros.R[1] = 3
	if err := ejecutarHasta(t, i, 8); err != nil {
		t.Fatalf("MOV.W registro: %v", err)
	}
	if i.Registros.R[0] != 12 {
		t.Fatalf("r0 = 0x%X, esperado 12", i.Registros.R[0])
	}
}

func TestThumb2BCondW(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF040) // BNE.W +0x1C
	mem.Escribir16(0x02, 0x800E)
	mem.Escribir16(0x04, 0xDF00) // SVC que no debe ejecutarse
	mem.Escribir16(0x20, 0x2007) // MOVS r0, #7
	mem.Escribir16(0x22, 0xDF00)

	instr := (&Decodificador{Thumb: true}).Decodificar(0x800E<<16 | 0xF040)
	if !instr.Valida || instr.Operacion != OperacionB || instr.Condicion != 0x1 ||
		instr.Desplazamiento != 0x1C {
		t.Fatalf("BNE.W decodificado como %+v", instr)
	}
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := i.Paso(); err != nil {
		t.Fatalf("BNE.W: %v", err)
	}
	if i.Registros.R[15] != 0x20 {
		t.Fatalf("destino = 0x%X, esperado 0x20", i.Registros.R[15])
	}

	// Con Z=1 la condición NE no se cumple y avanza a la siguiente palabra.
	j := NuevoInterpretador(&core.Registros{}, mem, &core.RegistroEventos{})
	j.Thumb = true
	j.Registros.CPSR = FlagZ
	if err := j.Paso(); err != nil {
		t.Fatalf("BNE.W no tomado: %v", err)
	}
	if j.Registros.R[15] != 0x04 {
		t.Fatalf("PC tras BNE.W no tomado = 0x%X", j.Registros.R[15])
	}
}

func TestThumb2TBB(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0x100 (tabla)
	mem.Escribir16(0x02, 0x1000)
	mem.Escribir16(0x04, 0x2101) // MOVS r1, #1 (índice)
	mem.Escribir16(0x06, 0xE8D0) // TBB [r0, r1]
	mem.Escribir16(0x08, 0xF001)
	mem.Escribir16(0x1C, 0x2207) // MOVS r2, #7 (destino)
	mem.Escribir16(0x1E, 0xDF00)
	mem.Escribir8(0x101, 9) // 2*9 = 18 bytes desde 0x0A -> 0x1C

	instr := (&Decodificador{Thumb: true}).Decodificar(0xF001<<16 | 0xE8D0)
	if !instr.Valida || instr.Operacion != OperacionTBB || instr.Rn != 0 || instr.Rm != 1 {
		t.Fatalf("TBB decodificado como %+v", instr)
	}
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := i.Paso(); err != nil {
		t.Fatalf("MOVW: %v", err)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("MOVS: %v", err)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("TBB: %v", err)
	}
	if i.Registros.R[15] != 0x1C {
		t.Fatalf("destino TBB = 0x%X, esperado 0x1C", i.Registros.R[15])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("MOV tras TBB: %v", err)
	}
	if i.Registros.R[2] != 7 {
		t.Fatalf("r2 = 0x%X, esperado 7", i.Registros.R[2])
	}
}

func TestThumb2LDRSBRegistro(t *testing.T) {
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x1000, eventos)
	mem.Escribir8(0x100, 0x80)
	mem.Escribir16(0x00, 0xF240) // MOVW r0, #0x100
	mem.Escribir16(0x02, 0x1000)
	mem.Escribir16(0x04, 0xF240) // MOVW r2, #0
	mem.Escribir16(0x06, 0x0200)
	mem.Escribir16(0x08, 0xF910) // LDRSB.W r1, [r0, r2]
	mem.Escribir16(0x0A, 0x1002)
	mem.Escribir16(0x0C, 0xDF00)

	instr := (&Decodificador{Thumb: true}).Decodificar(0x1002<<16 | 0xF910)
	if !instr.Valida || instr.Operacion != OperacionLDRSB || !instr.OffsetRegistro || instr.Rm != 2 {
		t.Fatalf("LDRSB.W registro decodificado como %+v", instr)
	}
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Thumb = true
	if err := ejecutarHasta(t, i, 8); err != nil {
		t.Fatalf("LDRSB.W registro: %v", err)
	}
	if i.Registros.R[1] != 0xFFFFFF80 {
		t.Fatalf("r1 = 0x%X, esperado 0xFFFFFF80", i.Registros.R[1])
	}
}
