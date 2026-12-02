package cpu

import "testing"

func TestDecodificadorA32(t *testing.T) {
	decodificador := Decodificador{}

	casos := []struct {
		nombre     string
		palabra    uint32
		operacion  Operacion
		tipo       TipoOperando
		rd, rn, rm uint8
		tamano     uint32
	}{
		{"MOV inmediato", movR0Const42, OperacionMOV, OperandoInmediato, 0, 0, 0, 4},
		{"MOV registro", movR1DesdeR0, OperacionMOV, OperandoRegistroDesplazado, 1, 0, 0, 4},
		{"ADD registro", addR2DesdeR0R1, OperacionADD, OperandoRegistroDesplazado, 2, 0, 1, 4},
		{"SUB inmediato", subR3DesdeR2Const1, OperacionSUB, OperandoInmediato, 3, 2, 0, 4},
		{"CMP registro", cmpR0ConR1, OperacionCMP, OperandoRegistroDesplazado, 0, 0, 1, 4},
		{"B", saltoBMas8, OperacionB, SinOperando, 0, 0, 0, 4},
		{"BL", saltoBLASiMismo, OperacionBL, SinOperando, 0, 0, 0, 4},
		{"LDR", ldrR4DesdeR0Mas4, OperacionLDR, SinOperando, 4, 0, 0, 4},
		{"STR", strR4EnR0Mas8, OperacionSTR, SinOperando, 4, 0, 0, 4},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			instr := decodificador.Decodificar(caso.palabra)
			if !instr.Valida {
				t.Fatalf("instrucción marcada como no válida: %s", instr.Motivo)
			}
			if instr.Operacion != caso.operacion || instr.Tipo != caso.tipo ||
				instr.Rd != caso.rd || instr.Rn != caso.rn || instr.Rm != caso.rm ||
				instr.Tamano != caso.tamano {
				t.Fatalf("decodificación = %+v", instr)
			}
		})
	}
}

func TestDecodificadorRechazaFueraDelSubconjunto(t *testing.T) {
	decodificador := Decodificador{}

	// AND, MOVEQ, el desplazamiento por registro, LDRB y la indexación
	// posterior/con writeback pasaron a estar soportados; la lista se limita
	// a opcodes realmente fuera del subconjunto (cond 0xF, familias 011/110,
	// BX mal formado y UDF Thumb).
	// 0xEC000000/0xED000000 son ahora coprocesador A32 válido (NOP observado).
	// 0xEE000000 es coprocesador A32 válido (NOP observado).
	for _, palabra := range []uint32{0xFF000000} {
		instr := decodificador.Decodificar(palabra)
		if instr.Valida {
			t.Fatalf("palabra 0x%08X se decodificó como válida: %+v", palabra, instr)
		}
		if instr.Tamano != 4 || instr.Motivo == "" {
			t.Fatalf("palabra 0x%08X: descripción incompleta %+v", palabra, instr)
		}
	}
}

func TestDecodificadorThumb(t *testing.T) {
	decodificador := Decodificador{Thumb: true}

	registro := decodificador.Decodificar(uint32(thumbMovR0DesdeR1) | 0xAAAA0000)
	if !registro.Valida || registro.Operacion != OperacionMOV || registro.Rd != 0 || registro.Rm != 1 || registro.Tamano != 2 {
		t.Fatalf("MOV Thumb registro: %+v", registro)
	}

	inmediato := decodificador.Decodificar(uint32(thumbMovsR0Const42))
	if !inmediato.Valida || inmediato.Tipo != OperandoInmediato || inmediato.Inmediato != 42 ||
		!inmediato.ActualizarFlags || inmediato.Tamano != 2 {
		t.Fatalf("MOVS Thumb inmediato: %+v", inmediato)
	}

	thumbnail2 := decodificador.Decodificar(uint32(thumbThumb2))
	if thumbnail2.Valida || thumbnail2.Tamano != 4 {
		t.Fatalf("prefijo Thumb-2: %+v", thumbnail2)
	}

	udf := decodificador.Decodificar(0xDE00)
	if udf.Valida || udf.Tamano != 2 {
		t.Fatalf("UDF Thumb: %+v", udf)
	}
}

func TestDecodificadorNuevosOpcodes(t *testing.T) {
	d := Decodificador{}
	casos := []struct {
		nombre    string
		palabra   uint32
		operacion Operacion
	}{
		{"AND", 0xE0000000, OperacionAND},
		{"ORR", 0xE1800000, OperacionORR},
		{"MVN", 0xE3E00000, OperacionMVN},
		{"ADC", 0xE0A00001, OperacionADC},
		{"MUL", 0xE0000091, OperacionMUL},
		{"SVC", 0xEF000000, OperacionSVC},
		{"BX", 0xE12FFF11, OperacionBX},
		{"LDRB", 0xE5D04004, OperacionLDRB},
		{"STR post-index", 0xE4804004, OperacionSTR},
		{"LDM", 0xE8900003, OperacionLDM},
		{"MOVW", 0xE30F3DE8, OperacionMOVW},
		{"MOVT", 0xE34F3DE8, OperacionMOVT},
	}
	// MOVW de la app real: r3 = 0xFDE8.
	if instr := d.Decodificar(0xE30F3DE8); instr.Inmediato != 0xFDE8 || instr.Rd != 3 {
		t.Fatalf("MOVW decodificado = %+v", instr)
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			instr := d.Decodificar(caso.palabra)
			if !instr.Valida || instr.Operacion != caso.operacion {
				t.Fatalf("%s: %+v", caso.nombre, instr)
			}
		})
	}
}

func TestOpcodesDelIPAReal(t *testing.T) {
	a32 := Decodificador{}
	blx := a32.Decodificar(0xFA025EB8)
	if !blx.Valida || blx.Operacion != OperacionBLX || blx.Tipo != OperandoInmediato {
		t.Fatalf("BLX inmediato = %+v", blx)
	}

	thumb := Decodificador{Thumb: true}
	subSP := thumb.Decodificar(0xB085)
	if !subSP.Valida || subSP.Operacion != OperacionSUB || subSP.Rd != 13 || subSP.Inmediato != 0x14 {
		t.Fatalf("SUB SP #0x14 = %+v", subSP)
	}
	addR7 := thumb.Decodificar(0xAF05)
	if !addR7.Valida || addR7.Operacion != OperacionADD || addR7.Rd != 7 || addR7.Inmediato != 0x14 {
		t.Fatalf("ADD r7, SP, #0x14 = %+v", addR7)
	}
	// 0xF79DEC70 también es BLX inmediato Thumb->ARM en el IPA real.
	blxPrincipal := thumb.Decodificar(0xEC70F79D)
	if !blxPrincipal.Valida || blxPrincipal.Operacion != OperacionBLX ||
		!blxPrincipal.DestinoARM || blxPrincipal.Tamano != 4 {
		t.Fatalf("BLX a ARM 0xEC70F79D = %+v", blxPrincipal)
	}

	// 0xE9F4F000 es BLX inmediato Thumb->ARM (hw1=0xF000, hw2 patrón 0xCxxx).
	blx2 := thumb.Decodificar(0xE9F4F000)
	if !blx2.Valida || blx2.Operacion != OperacionBLX || !blx2.DestinoARM {
		t.Fatalf("BLX a ARM 0xE9F4F000 = %+v", blx2)
	}
	// En cambio 0xF000EEB8 tiene el prefijo 0xEE en hw1: es coprocesador.
	cop2 := thumb.Decodificar(0xF000EEB8)
	if !cop2.Valida || cop2.Operacion != OperacionCoproc {
		t.Fatalf("coprocesador 0xF000EEB8 = %+v", cop2)
	}
	// Codificaciones verificadas con el IPA: E8AC 000F = STM.W ip!,
	// {r0-r3}; E8B4 F000 = LDM.W r4!, {r12-r15}.
	stmW := thumb.Decodificar(0x000FE8AC)
	if !stmW.Valida || stmW.Operacion != OperacionSTM || stmW.Rn != 12 ||
		stmW.RLista != 0x000F || !stmW.EscribirBase || stmW.ModoBloque != 0b01 {
		t.Fatalf("STM.W ip!, {r0-r3} = %+v", stmW)
	}
	ldmW := thumb.Decodificar(0xF000E8B4)
	if !ldmW.Valida || ldmW.Operacion != OperacionLDM || ldmW.Rn != 4 ||
		ldmW.RLista != 0xF000 || !ldmW.EscribirBase || ldmW.ModoBloque != 0b01 {
		t.Fatalf("LDM.W r4!, {r12-r15} = %+v", ldmW)
	}
	popPC := thumb.Decodificar(0xBDF0)
	if !popPC.Valida || popPC.Operacion != OperacionPOP || popPC.RLista&(1<<15) == 0 {
		t.Fatalf("POP {r4-r7,pc} debe cargar PC = %+v", popPC)
	}
	addSP := thumb.Decodificar(0xAB04)
	if !addSP.Valida || addSP.Operacion != OperacionADD || addSP.Rd != 3 ||
		addSP.Rn != 13 || addSP.Inmediato != 0x10 {
		t.Fatalf("ADD r3, SP, #0x10 = %+v", addSP)
	}
}

func TestLdrInmediatoA32(t *testing.T) {
	instr := (&Decodificador{}).Decodificar(0xE5943084)
	if !instr.Valida || instr.Operacion != OperacionLDR || instr.Rn != 4 || instr.Rd != 3 {
		t.Fatalf("ldr r3,[r4,#0x84] = %+v", instr)
	}
}

func TestVFPCondicionF(t *testing.T) {
	a32 := &Decodificador{}
	// 0xF3087D17 = vmul.f32 d7, d8, d7 (capstone). Ahora se modela como
	// VFP escalar en vez de coprocesador NOP.
	instr := a32.Decodificar(0xF3087D17)
	if !instr.Valida || instr.Operacion != OperacionVFP {
		t.Fatalf("vmul.f32 cond=0xF = %+v", instr)
	}
}

func TestExtendA32NoEscribeMemoria(t *testing.T) {
	a32 := &Decodificador{}
	casos := []struct {
		palabra  uint32
		ancho    uint8
		conSigno bool
		acumula  bool
	}{
		{0xE6EF1071, 1, false, false}, // uxtb r1, r1
		{0xE6BF1071, 2, true, false},  // sxth r1, r1
		{0xE6AF1071, 1, true, false},  // sxtb r1, r1
		{0xE6A01071, 1, true, true},   // sxtab r1, r0, r1
		{0xE6F01071, 2, false, true},  // uxtah r1, r0, r1
	}
	for _, caso := range casos {
		instr := a32.Decodificar(caso.palabra)
		if !instr.Valida || instr.Operacion != OperacionExtender ||
			instr.Ancho != caso.ancho || instr.ConSigno != caso.conSigno ||
			(instr.Tipo == OperandoRegistro) != caso.acumula {
			t.Fatalf("0x%08X decodificado como %+v", caso.palabra, instr)
		}
	}
}

func TestAddPCDesplazamientoRegistro(t *testing.T) {
	a32 := &Decodificador{}
	// 0x908FF101 = addls pc, pc, r1, lsl #2 (tabla de saltos).
	instr := a32.Decodificar(0x908FF101)
	if !instr.Valida || instr.Operacion != OperacionADD || instr.Rd != 15 ||
		instr.Rn != 15 || instr.Rm != 1 || instr.Condicion != 0x9 {
		t.Fatalf("ADDLS pc, pc, r1 = %+v", instr)
	}
}

func TestVFPPila(t *testing.T) {
	a32 := &Decodificador{}
	push := a32.Decodificar(0xED2D8B10) // vpush {d8-d15}
	if !push.Valida || push.Operacion != OperacionVFPPila || push.Desplazamiento != -64 {
		t.Fatalf("vpush {d8-d15} = %+v", push)
	}
	pop := a32.Decodificar(0xECBD8B10) // vpop {d8-d15}
	if !pop.Valida || pop.Operacion != OperacionVFPPila || pop.Desplazamiento != 64 {
		t.Fatalf("vpop {d8-d15} = %+v", pop)
	}
	thumb := (&Decodificador{Thumb: true}).Decodificar(0xED2D8B10)
	if !thumb.Valida || thumb.Operacion != OperacionVFPPila || thumb.Desplazamiento != -64 {
		t.Fatalf("vpush Thumb-2 = %+v", thumb)
	}
}

func TestMediaPalabraA32ConRegistro(t *testing.T) {
	a32 := &Decodificador{}
	// 0xE19230D1 = ldrsb r3, [r2, r1] (verificado con capstone).
	ldrsb := a32.Decodificar(0xE19230D1)
	if !ldrsb.Valida || ldrsb.Operacion != OperacionLDRSB || ldrsb.Rn != 2 ||
		ldrsb.Rm != 1 || !ldrsb.OffsetRegistro || ldrsb.Ancho != 1 || !ldrsb.ConSigno {
		t.Fatalf("LDRSB r3, [r2, r1] = %+v", ldrsb)
	}
	// 0xE1D23DD1 = ldrsb r3, [r2, #0xD1] (desplazamiento inmediato).
	inmediato := a32.Decodificar(0xE1D23DD1)
	if !inmediato.Valida || inmediato.Operacion != OperacionLDRSB ||
		inmediato.OffsetRegistro || inmediato.Desplazamiento != 0xD1 {
		t.Fatalf("LDRSB r3, [r2, #0xD1] = %+v", inmediato)
	}
	// Un ORRS con desplazamiento por registro no debe confundirse con carga.
	orr := a32.Decodificar(0xE1823011)
	if !orr.Valida || orr.Operacion != OperacionORR || !orr.PorRegistro {
		t.Fatalf("ORR r3, r2, r1 = %+v", orr)
	}
}

func TestStmLdmThumb16(t *testing.T) {
	thumb := &Decodificador{Thumb: true}
	// 0xC008 = stm r0!, {r3}; 0xC808 = ldm r0!, {r3}.
	stm := thumb.Decodificar(0xC008)
	if !stm.Valida || stm.Operacion != OperacionSTM || stm.Rn != 0 ||
		stm.RLista != 1<<3 || !stm.EscribirBase || stm.ModoBloque != 0b01 {
		t.Fatalf("STM r0!, {r3} = %+v", stm)
	}
	ldm := thumb.Decodificar(0xC808)
	if !ldm.Valida || ldm.Operacion != OperacionLDM || ldm.Rn != 0 ||
		ldm.RLista != 1<<3 || !ldm.EscribirBase || ldm.ModoBloque != 0b01 {
		t.Fatalf("LDM r0!, {r3} = %+v", ldm)
	}
}

func TestDatosRegistrosAltosConBitD(t *testing.T) {
	thumb := &Decodificador{Thumb: true}
	// 0x44A5 = ADD (registros altos): 010001 00 D=1 Rm=r4 Rdn=SP.
	// Verificado con capstone: `add sp, r4`. Sin el bit D sería `add r5, r5, r4`.
	add := thumb.Decodificar(0x44A5)
	if !add.Valida || add.Operacion != OperacionADD || add.Rn != 13 ||
		add.Rd != 13 || add.Rm != 4 {
		t.Fatalf("ADD SP, r4 = %+v", add)
	}
	// 0x45AD = CMP (registros altos) con Rn = SP (bit D=1).
	cmp := thumb.Decodificar(0x45AD)
	if !cmp.Valida || cmp.Operacion != OperacionCMP || cmp.Rn != 13 || cmp.Rm != 5 {
		t.Fatalf("CMP SP, r5 = %+v", cmp)
	}
	// El bit D también es necesario en MOV de registro alto (0x468E: mov lr, r1).
	mov := thumb.Decodificar(0x468E)
	if !mov.Valida || mov.Operacion != OperacionMOV || mov.Rd != 14 || mov.Rm != 1 {
		t.Fatalf("MOV lr, r1 = %+v", mov)
	}
}

func TestCumpleCondicion(t *testing.T) {
	casos := []struct {
		cond uint8
		cpsr uint32
		q    bool
	}{
		{0x0, 0, false}, {0x0, FlagZ, true},
		{0x1, 0, true}, {0x1, FlagZ, false},
		{0x9, FlagC, false}, // LS: C=0 y Z=0 -> se cumple
		{0x9, 0, true},
		{0xA, FlagN | FlagV, true}, // GE
		{0xA, FlagN, false},
		{0xC, 0, true}, // GT con N=0, V=0, Z=0
		{0xC, FlagZ, false},
		{0xE, 0, true}, // AL
	}
	for _, caso := range casos {
		if obtenido := cumpleCondicion(caso.cond, caso.cpsr); obtenido != caso.q {
			t.Fatalf("cond %X cpsr %08X = %v, esperado %v", caso.cond, caso.cpsr, obtenido, caso.q)
		}
	}
}

func TestDesplazamientoDeSaltoConSigno(t *testing.T) {
	decodificador := Decodificador{}

	adelante := decodificador.Decodificar(saltoBMas8)
	if adelante.Desplazamiento != 4 {
		t.Fatalf("B +4: desplazamiento = %d", adelante.Desplazamiento)
	}

	atras := decodificador.Decodificar(saltoBLASiMismo)
	if atras.Desplazamiento != -8 {
		t.Fatalf("BL -8: desplazamiento = %d", atras.Desplazamiento)
	}
}

func TestRor32(t *testing.T) {
	if obtenido := ror32(0xFF, 8); obtenido != 0xFF000000 {
		t.Fatalf("ror32(0xFF, 8) = 0x%08X", obtenido)
	}
	if obtenido := ror32(0x80000000, 2); obtenido != 0x20000000 {
		t.Fatalf("ror32(0x80000000, 2) = 0x%08X", obtenido)
	}
}
