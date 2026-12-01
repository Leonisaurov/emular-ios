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

// mvn r0, #0x82 (0xF06F 0x0082): la forma ORN con Rn=1111 es MVN, no ORR.
// ov_read la usa para devolver -131; sin esto el bucle de audio recibía el PC.
func TestThumb2MVNInmediato(t *testing.T) {
	instruccion := (&Decodificador{Thumb: true}).Decodificar(0x0082F06F)
	if !instruccion.Valida || instruccion.Operacion != OperacionMVN || instruccion.Inmediato != 0x82 {
		t.Fatalf("mvn r0,#0x82 = %+v", instruccion)
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	memoria.Escribir16(0, 0xF06F)
	memoria.Escribir16(2, 0x0082)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if i.Registros.R[0] != 0xFFFFFF7D {
		t.Fatalf("r0 = 0x%X, esperado 0xFFFFFF7D", i.Registros.R[0])
	}
}

// ldrb r3, [r0, #-4] (0xF810 0x3C04): imm8=4 con U=0. Tomar 12 bits daba
// -3076 y unzOpen no encontraba el EOCD del ZIP del nivel.
func TestThumb2LDRBNegativo(t *testing.T) {
	instruccion := (&Decodificador{Thumb: true}).Decodificar(0x3C04F810)
	if !instruccion.Valida || instruccion.Operacion != OperacionLDRB ||
		instruccion.Desplazamiento != -4 || instruccion.Ancho != 1 {
		t.Fatalf("ldrb r3,[r0,#-4] = %+v", instruccion)
	}
}

// strb.w r0, [r6, sl] (0xF806 0x000A): forma de registro, no STRB inmediato.
func TestThumb2STRBRegistro(t *testing.T) {
	instruccion := (&Decodificador{Thumb: true}).Decodificar(0x000AF806)
	if !instruccion.Valida || instruccion.Operacion != OperacionSTRB ||
		!instruccion.OffsetRegistro || instruccion.Rm != 10 || instruccion.Rn != 6 {
		t.Fatalf("strb.w r0,[r6,sl] = %+v", instruccion)
	}
}

// uxth.w sl, r0 (0xFA1F 0xFA80): extensión Thumb-2 que usa sio2FontBuild.
func TestThumb2UXTH(t *testing.T) {
	instruccion := (&Decodificador{Thumb: true}).Decodificar(0xFA80FA1F)
	if !instruccion.Valida || instruccion.Operacion != OperacionExtender ||
		instruccion.Rd != 10 || instruccion.Rm != 0 || instruccion.Ancho != 2 || instruccion.ConSigno {
		t.Fatalf("uxth.w sl,r0 = %+v", instruccion)
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	memoria.Escribir16(0, 0xFA1F)
	memoria.Escribir16(2, 0xFA80)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[0] = 0x12345678
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if i.Registros.R[10] != 0x5678 {
		t.Fatalf("sl = 0x%X, esperado 0x5678", i.Registros.R[10])
	}
}

// rsblt r4, r4, #0 (0x4264): RSBS Rdn,Rm,#0 calcula 0-Rm. Con Rm=-15
// debe dar 15 (windowBits raw de zlib); invertirlo dejaba -15 y
// inflateInit2_ devolvía Z_STREAM_ERROR.
func TestThumbRSBInmediatoCero(t *testing.T) {
	instruccion := (&Decodificador{Thumb: true}).Decodificar(0x4264)
	if !instruccion.Valida || instruccion.Operacion != OperacionRSB ||
		instruccion.Rn != 4 || instruccion.Tipo != OperandoInmediato {
		t.Fatalf("rsbs r4,r4,#0 = %+v", instruccion)
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	memoria.Escribir16(0, 0x4264)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[4] = 0xFFFFFFF1
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if i.Registros.R[4] != 15 {
		t.Fatalf("r4 = %d, esperado 15", int32(i.Registros.R[4]))
	}
}

// bne.w (0xF47F 0xAF65) desde 0x601A0 debe ir a 0x6006E. Con J1/J2 XOR S
// el desplazamiento salía -786742 y el PC caía en 0xFFFA006C.
func TestThumb2BCondWOffset(t *testing.T) {
	instruccion := (&Decodificador{Thumb: true}).Decodificar(0xAF65F47F)
	if !instruccion.Valida || instruccion.Operacion != OperacionB ||
		instruccion.Condicion != 1 || instruccion.Desplazamiento != -310 {
		t.Fatalf("bne.w = %+v, esperado B/NE/-310", instruccion)
	}
}
