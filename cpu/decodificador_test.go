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

	for _, palabra := range []uint32{andR0R0R0, moveqR0Const42, 0xE0810011, 0xE5D04004, 0xE4904004, 0xE5B04004} {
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
