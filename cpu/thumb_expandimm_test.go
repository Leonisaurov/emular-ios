package cpu

import (
	"testing"

	"nucleo/core"
)

// Codificaciones reales del IPA para MOV.W con inmediato modificado. La rama
// imm12[11:10] != 0 rota `imm8|0x80`; implementarla mal convierte 0x2A8 en
// 0x2A2A2A2A y hace fallar btPoolAllocator al arrancar sio2.
func TestThumbExpandImmDelIPA(t *testing.T) {
	casos := []struct {
		palabra uint32
		espera  uint32
	}{
		{0x712AF44F, 0x000002A8}, // mov.w r1, #0x2a8
		{0x312AF04F, 0x2A2A2A2A}, // mov.w r1, #0x2a2a2a2a
		{0x01FFF04F, 0x000000FF}, // mov.w r1, #0xff
		{0x31FFF04F, 0xFFFFFFFF}, // mov.w r1, #0xffffffff
		{0x21FFF04F, 0xFF00FF00}, // mov.w r1, #0xff00ff00
	}
	for _, caso := range casos {
		instruccion := (&Decodificador{Thumb: true}).Decodificar(caso.palabra)
		if !instruccion.Valida || instruccion.Inmediato != caso.espera {
			t.Fatalf("%08X: inmediato 0x%X, esperado 0x%X (%+v)",
				caso.palabra, instruccion.Inmediato, caso.espera, instruccion)
		}
	}
}

// adds.w r2, r2, #-1 (0xF112 0x32FF): inm12 zext y S=1. Decodificarla como
// ADD a PC dejaba sin fin el bucle de btPoolAllocator.
func TestThumb2AddInmediatoT4(t *testing.T) {
	instruccion := (&Decodificador{Thumb: true}).Decodificar(0x32FFF112)
	if !instruccion.Valida || instruccion.Operacion != OperacionADD ||
		instruccion.Rd != 2 || instruccion.Inmediato != 0xFFFFFFFF || !instruccion.ActualizarFlags {
		t.Fatalf("adds.w r2,r2,#-1 = %+v", instruccion)
	}

	memoria := core.NuevaMemoriaPlana(0x100, nil)
	memoria.Escribir16(0, 0xF112)
	memoria.Escribir16(2, 0x32FF)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[2] = 1
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if i.Registros.R[2] != 0 || i.Registros.CPSR&FlagZ == 0 {
		t.Fatalf("r2=%d cpsr=0x%X, esperado 0 y Z=1", i.Registros.R[2], i.Registros.CPSR)
	}
}

// cmp.w r1, #0x8000 (0xF5B1 0x4F00): la misma forma que SUBS con Rd=1111
// es una comparación. Tratarla como SUB escribía en PC y saltaba al stub
// equivocado (png) desde sio2StateEnable.
func TestThumb2CmpWInmediato(t *testing.T) {
	instruccion := (&Decodificador{Thumb: true}).Decodificar(0x4F00F5B1)
	if !instruccion.Valida || instruccion.Operacion != OperacionCMP ||
		instruccion.Rn != 1 || instruccion.Inmediato != 0x8000 {
		t.Fatalf("cmp.w r1,#0x8000 = %+v", instruccion)
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	memoria.Escribir16(0, 0xF5B1)
	memoria.Escribir16(2, 0x4F00)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[1] = 0x8000
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if i.Registros.CPSR&FlagZ == 0 {
		t.Fatalf("Z=0 en una comparación igual: cpsr=0x%X", i.Registros.CPSR)
	}
}

// blt.w (0xF2C0 0x8091): comparte la primera media con MOVT. Debe decodificarse
// como salto condicional, no como MOVW/MOVT inválido.
func TestThumb2BCondWNoEsMOVT(t *testing.T) {
	instruccion := (&Decodificador{Thumb: true}).Decodificar(0x8091F2C0)
	if !instruccion.Valida || instruccion.Operacion != OperacionB || instruccion.Condicion != 0xB {
		t.Fatalf("blt.w decodificado como %+v", instruccion)
	}
}
