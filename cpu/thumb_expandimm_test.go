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

// ejecutarThumb2 coloca una instrucción de 32 bits en 0x200 y la ejecuta.
func ejecutarThumb2(t *testing.T, primera, segunda uint16, preparar func(*Interpretador, *core.MemoriaPlana)) (*Interpretador, *core.MemoriaPlana) {
	t.Helper()
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	memoria.Escribir16(0x200, primera)
	memoria.Escribir16(0x202, segunda)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[15] = 0x200
	if preparar != nil {
		preparar(i, memoria)
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	return i, memoria
}

// strb r1,[r0,#1]! (0xF800 0x1F01): T3 pre-indexada con escritura de base.
// _inflate_fast la usa como `*out++ = literal`; leerla como desplazamiento
// negativo sin writeback dejaba el puntero de salida congelado y la imagen
// vacía.
func TestThumb2STRBPreIndexadoConWriteback(t *testing.T) {
	decode := (&Decodificador{Thumb: true}).Decodificar(0x1F01F800)
	if !decode.Valida || decode.Operacion != OperacionSTRB || decode.Rd != 1 ||
		decode.Rn != 0 || decode.Desplazamiento != 1 || !decode.EscribirBase ||
		decode.PostIndexado || decode.Ancho != 1 {
		t.Fatalf("strb r1,[r0,#1]! = %+v", decode)
	}
	i, memoria := ejecutarThumb2(t, 0xF800, 0x1F01, func(i *Interpretador, _ *core.MemoriaPlana) {
		i.Registros.R[0] = 0x300
		i.Registros.R[1] = 0xAB
		memoria := i.Memoria
		memoria.Escribir8(0x2FF, 0x11)
	})
	if memoria.Leer8(0x301) != 0xAB {
		t.Fatalf("no escribió el literal en 0x301: 0x%02X", memoria.Leer8(0x301))
	}
	if memoria.Leer8(0x2FF) != 0x11 {
		t.Fatalf("escribió detrás de la base: 0x2FF=0x%02X", memoria.Leer8(0x2FF))
	}
	if i.Registros.R[0] != 0x301 {
		t.Fatalf("la base no avanzó: r0=0x%X, esperado 0x301", i.Registros.R[0])
	}
}

// strb r8,[r2,#1] (0xF882 0x8001): T2 con imm12, sin writeback.
func TestThumb2STRBInmediato12SinWriteback(t *testing.T) {
	decode := (&Decodificador{Thumb: true}).Decodificar(0x8001F882)
	if !decode.Valida || decode.Operacion != OperacionSTRB || decode.Rd != 8 ||
		decode.Rn != 2 || decode.Desplazamiento != 1 || decode.EscribirBase {
		t.Fatalf("strb r8,[r2,#1] = %+v", decode)
	}
	i, memoria := ejecutarThumb2(t, 0xF882, 0x8001, func(i *Interpretador, _ *core.MemoriaPlana) {
		i.Registros.R[2] = 0x300
		i.Registros.R[8] = 0x5A
	})
	if memoria.Leer8(0x301) != 0x5A {
		t.Fatalf("no escribió en 0x301: 0x%02X", memoria.Leer8(0x301))
	}
	if i.Registros.R[2] != 0x300 {
		t.Fatalf("T2 no debe escribir la base: r2=0x%X", i.Registros.R[2])
	}
}

// strb r1,[r0],#1 (0xF800 0x1B01): T3 post-indexada.
func TestThumb2STRBPostIndexado(t *testing.T) {
	decode := (&Decodificador{Thumb: true}).Decodificar(0x1B01F800)
	if !decode.Valida || decode.Operacion != OperacionSTRB || !decode.PostIndexado ||
		!decode.EscribirBase || decode.Desplazamiento != 1 {
		t.Fatalf("strb r1,[r0],#1 = %+v", decode)
	}
	i, memoria := ejecutarThumb2(t, 0xF800, 0x1B01, func(i *Interpretador, _ *core.MemoriaPlana) {
		i.Registros.R[0] = 0x300
		i.Registros.R[1] = 0x7E
	})
	if memoria.Leer8(0x300) != 0x7E {
		t.Fatalf("no escribió en la base 0x300: 0x%02X", memoria.Leer8(0x300))
	}
	if i.Registros.R[0] != 0x301 {
		t.Fatalf("post-indexado no actualizó la base: r0=0x%X", i.Registros.R[0])
	}
}

// ldrb r3,[fp,#1]! (0xF81B 0x3F01): PULLBYTE de _inflate_fast.
func TestThumb2LDRBPreIndexadoConWriteback(t *testing.T) {
	i, memoria := ejecutarThumb2(t, 0xF81B, 0x3F01, func(i *Interpretador, _ *core.MemoriaPlana) {
		i.Registros.R[11] = 0x300
		memoria := i.Memoria
		memoria.Escribir8(0x301, 0x96)
	})
	if i.Registros.R[3] != 0x96 {
		t.Fatalf("r3=0x%X, esperado 0x96", i.Registros.R[3])
	}
	if i.Registros.R[11] != 0x301 {
		t.Fatalf("fp no avanzó: 0x%X", i.Registros.R[11])
	}
	if memoria.Leer8(0x301) != 0x96 {
		t.Fatalf("memoria alterada en 0x301")
	}
}

// ldrb r3,[r0,#-4] (0xF810 0x3C04): T3 pre-indexada con U=0 y sin writeback.
func TestThumb2LDRBNegativoSinWriteback(t *testing.T) {
	decode := (&Decodificador{Thumb: true}).Decodificar(0x3C04F810)
	if !decode.Valida || decode.Operacion != OperacionLDRB || decode.Rd != 3 ||
		decode.Desplazamiento != -4 || decode.EscribirBase {
		t.Fatalf("ldrb r3,[r0,#-4] = %+v", decode)
	}
	i, _ := ejecutarThumb2(t, 0xF810, 0x3C04, func(i *Interpretador, memoria *core.MemoriaPlana) {
		i.Registros.R[0] = 0x300
		memoria.Escribir8(0x2FC, 0x42)
	})
	if i.Registros.R[3] != 0x42 {
		t.Fatalf("r3=0x%X, esperado 0x42", i.Registros.R[3])
	}
	if i.Registros.R[0] != 0x300 {
		t.Fatalf("U=0,W=0 no debe escribir la base: r0=0x%X", i.Registros.R[0])
	}
}

// b.w #0x18 (0xF000 0xB80C): J1 y J2 valen 1 y S vale 0, así que el
// desplazamiento debe ser 0x18. sio2PhysicAddRigidBody lo usa como tabla de
// saltos; un destino mal calculado manda la ejecución a memoria vacía.
func TestThumb2BWConJ1J2(t *testing.T) {
	dec := (&Decodificador{Thumb: true}).Decodificar(0xB80CF000)
	if !dec.Valida || dec.Operacion != OperacionB || dec.Desplazamiento != 0x18 {
		t.Fatalf("b.w +0x18 decodificado como %+v", dec)
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	memoria.Escribir16(0x00, 0xF000)
	memoria.Escribir16(0x02, 0xB80C)
	memoria.Escribir16(0x1C, 0x2009) // MOVS r0, #9
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	if err := i.Paso(); err != nil {
		t.Fatalf("b.w: %v", err)
	}
	if i.Registros.R[15] != 0x1C {
		t.Fatalf("PC = 0x%X, esperado 0x1C", i.Registros.R[15])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("movs: %v", err)
	}
	if i.Registros.R[0] != 9 {
		t.Fatalf("r0 = %d, esperado 9", i.Registros.R[0])
	}
}

// La misma B.W precedida por `mov pc,r2`, como en sio2PhysicAddRigidBody:
// el salto indirecto y el B.W tienen que encadenarse sin perder el destino.
func TestThumb2BWTrasMovPC(t *testing.T) {
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	memoria.Escribir16(0x00, 0x4697) // MOV pc, r2
	memoria.Escribir16(0x04, 0xF000)
	memoria.Escribir16(0x06, 0xB80C) // B.W +0x18 → 0x20
	memoria.Escribir16(0x20, 0x2009) // MOVS r0, #9
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[2] = 0x04
	if err := i.Paso(); err != nil {
		t.Fatalf("mov pc,r2: %v", err)
	}
	if i.Registros.R[15] != 0x04 {
		t.Fatalf("PC tras mov = 0x%X, esperado 0x04", i.Registros.R[15])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("b.w: %v", err)
	}
	if i.Registros.R[15] != 0x20 {
		t.Fatalf("PC tras b.w = 0x%X, esperado 0x20", i.Registros.R[15])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("movs: %v", err)
	}
	if i.Registros.R[0] != 9 {
		t.Fatalf("r0 = %d, esperado 9", i.Registros.R[0])
	}
}

// adr r2, #4 (0xA201): `1010 0 Rd imm8` es ADR con base PC alineada, no una
// suma al puntero de pila. `add Rd, sp, #imm` (0xA8xx) sí es relativa a SP.
func TestThumbADRYAddSP(t *testing.T) {
	dec := (&Decodificador{Thumb: true}).Decodificar(0xA201)
	if !dec.Valida || dec.Operacion != OperacionADD || dec.Rn != 15 ||
		dec.Rd != 2 || dec.Inmediato != 4 {
		t.Fatalf("adr r2,#4 = %+v", dec)
	}
	addSP := (&Decodificador{Thumb: true}).Decodificar(0xA801)
	if !addSP.Valida || addSP.Operacion != OperacionADD || addSP.Rn != 13 ||
		addSP.Rd != 0 || addSP.Inmediato != 4 {
		t.Fatalf("add r0,sp,#4 = %+v", addSP)
	}

	i, _ := nuevoThumbIT(t, 0xA201, 0xA801, 0xB003, 0xB083)
	i.Registros.R[13] = 0x200
	if err := i.Paso(); err != nil {
		t.Fatalf("adr: %v", err)
	}
	// PC de la instrucción = 0, base = Align(0+4,4) = 4, más imm8*4 = 4.
	if i.Registros.R[2] != 8 {
		t.Fatalf("adr produjo r2=0x%X, esperado 0x8", i.Registros.R[2])
	}
	if i.Registros.R[13] != 0x200 {
		t.Fatalf("adr modificó SP: 0x%X", i.Registros.R[13])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("add rd,sp: %v", err)
	}
	if i.Registros.R[0] != 0x204 {
		t.Fatalf("add r0,sp,#4 = 0x%X, esperado 0x204", i.Registros.R[0])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("add sp: %v", err)
	}
	if i.Registros.R[13] != 0x20C {
		t.Fatalf("add sp,#12 dejó SP=0x%X, esperado 0x20C", i.Registros.R[13])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("sub sp: %v", err)
	}
	if i.Registros.R[13] != 0x200 {
		t.Fatalf("sub sp,#12 dejó SP=0x%X, esperado 0x200", i.Registros.R[13])
	}
}

// ands r2,r2,#0xf (0xF012 0x020F): la lógica inmediata con S y Rd real
// escribe el registro; sólo con Rd=1111 es TST. Tratarla siempre como prueba
// dejaba el contador de bits extra de _inflate_fast sin enmascarar.
func TestThumb2ANDSInmediatoNoEsTST(t *testing.T) {
	inst := (&Decodificador{Thumb: true}).Decodificar(0x020FF012)
	if !inst.Valida || inst.Operacion != OperacionAND || inst.Rd != 2 ||
		inst.Inmediato != 0xF || !inst.ActualizarFlags {
		t.Fatalf("ands r2,r2,#0xf = %+v", inst)
	}
	tst := (&Decodificador{Thumb: true}).Decodificar(0x0F10F012)
	if !tst.Valida || tst.Operacion != OperacionTST || tst.Rd != 15 {
		t.Fatalf("tst.w r2,#0x10 = %+v", tst)
	}
	i, _ := ejecutarThumb2(t, 0xF012, 0x020F, func(i *Interpretador, _ *core.MemoriaPlana) {
		i.Registros.R[2] = 0x71
	})
	if i.Registros.R[2] != 0x1 {
		t.Fatalf("ands dejó r2=0x%X, esperado 0x1", i.Registros.R[2])
	}
	if i.Registros.CPSR&FlagZ != 0 {
		t.Fatalf("ands no actualizó Z: CPSR=0x%08X", i.Registros.CPSR)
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

func TestThumb2DesplazamientoPorRegistro(t *testing.T) {
	for _, caso := range []struct {
		nombre string
		first  uint16
		turno  uint8
	}{
		{"LSL", 0xFA02, DesplazamientoLSL},
		{"LSR", 0xFA22, DesplazamientoLSR},
		{"ASR", 0xFA42, DesplazamientoASR},
		{"ROR", 0xFA62, DesplazamientoROR},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			instruccion := (&Decodificador{Thumb: true}).Decodificar(
				uint32(0xF20A)<<16 | uint32(caso.first))
			if !instruccion.Valida || instruccion.Operacion != OperacionMOV ||
				instruccion.Tipo != OperandoRegistroDesplazado || !instruccion.PorRegistro ||
				instruccion.Rd != 2 || instruccion.Rm != 2 || instruccion.Rs != 10 ||
				instruccion.Turno != caso.turno || instruccion.ActualizarFlags {
				t.Fatalf("%s.w r2,r2,r10 = %+v", caso.nombre, instruccion)
			}
		})
	}

	// Codificación exacta que detuvo _inflate_table en mm3freeipad.
	i, memoria := nuevoThumbIT(t, 0xFA02, 0xF20A)
	i.Registros.R[2], i.Registros.R[10] = 3, 4
	if err := i.Paso(); err != nil {
		t.Fatalf("lsl.w: %v", err)
	}
	if i.Registros.R[2] != 0x30 {
		t.Fatalf("lsl.w produjo r2=0x%X, esperado 0x30", i.Registros.R[2])
	}
	if memoria.Leer16(0) != 0xFA02 {
		t.Fatal("la prueba debe ejecutar la primera media palabra del IPA")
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
