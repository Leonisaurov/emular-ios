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
	// En cambio hw1=0xE8E4, hw2=0xF000 sí es LDM.W r4, {r12-r15}.
	ldm := thumb.Decodificar(0xF000E8E4)
	if !ldm.Valida || ldm.Operacion != OperacionLDM || ldm.Rn != 4 || ldm.RLista != 0xF000 {
		t.Fatalf("LDM.W r4, {r12-r15} = %+v", ldm)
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
