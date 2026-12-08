package cpu

import (
	"fmt"
	"strings"
)

var nombresOperacion = map[Operacion]string{	OperacionNoImplementada: "?",
	OperacionMOV:            "mov",
	OperacionADD:            "add",
	OperacionSUB:            "sub",
	OperacionCMP:            "cmp",
	OperacionB:              "b",
	OperacionBL:             "bl",
	OperacionLDR:            "ldr",
	OperacionSTR:            "str",
	OperacionAND:            "and",
	OperacionORR:            "orr",
	OperacionEOR:            "eor",
	OperacionBIC:            "bic",
	OperacionMVN:            "mvn",
	OperacionADC:            "adc",
	OperacionSBC:            "sbc",
	OperacionRSB:            "rsb",
	OperacionRSC:            "rsc",
	OperacionCMN:            "cmn",
	OperacionTST:            "tst",
	OperacionTEQ:            "teq",
	OperacionMUL:            "mul",
	OperacionMLA:            "mla",
	OperacionMULL:           "smull",
	OperacionSVC:            "svc",
	OperacionCoproc:         "mcr/mrc",
	OperacionBX:             "bx",
	OperacionLDRB:           "ldrb",
	OperacionSTRB:           "strb",
	OperacionLDRH:           "ldrh",
	OperacionSTRH:           "strh",
	OperacionLDM:            "ldm",
	OperacionSTM:            "stm",
	OperacionLDRSB:          "ldrsb",
	OperacionLDRSH:          "ldrsh",
	OperacionMRS:            "mrs",
	OperacionMSR:            "msr",
	OperacionMOVW:           "movw",
	OperacionMOVT:           "movt",
	OperacionPUSH:           "push.w",
	OperacionPOP:            "pop.w",
	OperacionLDRD:           "ldrd",
	OperacionSTRD:           "strd",
	OperacionTBB:            "tbb",
	OperacionCBZ:            "cbz",
	OperacionCBNZ:           "cbnz",
	OperacionBLX:            "blx",
}

func nombreRegistro(reg uint8) string {
	switch reg {
	case 13:
		return "sp"
	case 14:
		return "lr"
	case 15:
		return "pc"
	case 16:
		return "#0"
	default:
		return fmt.Sprintf("r%d", reg)
	}
}

func nombreTurno(turno uint8) string {
	switch turno {
	case DesplazamientoLSL:
		return "lsl"
	case DesplazamientoLSR:
		return "lsr"
	case DesplazamientoASR:
		return "asr"
	default:
		return "ror"
	}
}

// Desensamblar convierte una palabra en texto legible usando el mismo
// decodificador que ejecuta el intérprete, de modo que el debugger muestra
// exactamente la instrucción que se va a ejecutar.
func Desensamblar(palabra uint32, thumb bool) string {
	instr := (&Decodificador{Thumb: thumb}).Decodificar(palabra)
	if !instr.Valida {
		return "no-implementado: " + instr.Motivo
	}
	if instr.Operacion == OperacionVFP || instr.Operacion == OperacionVFPPila {
		if texto, ok := desensamblarVFP(palabra, thumb); ok {
			return texto
		}
	}

	nombre := nombresOperacion[instr.Operacion]
	var operandos []string
	sufijo := ""
	if instr.ActualizarFlags && instr.Operacion != OperacionCMP &&
		instr.Operacion != OperacionCMN && instr.Operacion != OperacionTST &&
		instr.Operacion != OperacionTEQ {
		sufijo = "s"
	}

	switch instr.Operacion {
	case OperacionB, OperacionBL:
		if instr.SegundoHalfword && instr.Operacion == OperacionB {
			nombre = "b.w"
		}
		if instr.Condicion != 0xE && thumb {
			nombre += strings.ToLower(nombreCondicion(instr.Condicion))
		}
		signo := "+"
		valor := instr.Desplazamiento
		if valor < 0 {
			signo = "-"
			valor = -valor
		}
		operandos = append(operandos, fmt.Sprintf("%s0x%X", signo, uint32(valor)))
	case OperacionBLX:
		if instr.Tipo == OperandoInmediato {
			signo := "+"
			valor := instr.Desplazamiento
			if valor < 0 {
				signo, valor = "-", -valor
			}
			operandos = append(operandos, fmt.Sprintf("%s0x%X", signo, uint32(valor)))
		} else {
			operandos = append(operandos, nombreRegistro(instr.Rm))
		}
	case OperacionBX:
		operandos = append(operandos, nombreRegistro(instr.Rm))
	case OperacionSVC:
		operandos = append(operandos, fmt.Sprintf("#%d", instr.Inmediato))
	case OperacionCoproc:
		operandos = append(operandos, fmt.Sprintf("p%d", instr.Inmediato))
	case OperacionMRS:
		operandos = append(operandos, nombreRegistro(instr.Rd), "cpsr")
	case OperacionMSR:
		operandos = append(operandos, fmt.Sprintf("cpsr_f%x", instr.CampoCPSR), nombreRegistro(instr.Rm))
	case OperacionLDR, OperacionSTR, OperacionLDRB, OperacionSTRB, OperacionLDRH, OperacionSTRH, OperacionLDRSB, OperacionLDRSH:
		operandos = append(operandos, nombreRegistro(instr.Rd))
		base := nombreRegistro(instr.Rn)
		if instr.Desplazamiento == 0 && !instr.EscribirBase {
			operandos = append(operandos, fmt.Sprintf("[%s]", base))
		} else {
			signo := "+"
			valor := instr.Desplazamiento
			if valor < 0 {
				signo = "-"
				valor = -valor
			}
			operandos = append(operandos, fmt.Sprintf("[%s, %s0x%X]", base, signo, uint32(valor)))
		}
		if instr.EscribirBase && instr.PostIndexado {
			operandos = append(operandos, "!")
		}
	case OperacionCBZ, OperacionCBNZ:
		operandos = append(operandos, nombreRegistro(instr.Rt),
			fmt.Sprintf("+0x%X", uint32(instr.Desplazamiento)))
	case OperacionTBB:
		operandos = append(operandos, fmt.Sprintf("[%s, %s]", nombreRegistro(instr.Rn), nombreRegistro(instr.Rm)))
	case OperacionLDRD, OperacionSTRD:
		operandos = append(operandos, nombreRegistro(instr.Rd), nombreRegistro(instr.Ra))
		signo := "+"
		valor := instr.Desplazamiento
		if valor < 0 {
			signo = "-"
			valor = -valor
		}
		operandos = append(operandos, fmt.Sprintf("[%s, %s0x%X]", nombreRegistro(instr.Rn), signo, uint32(valor)))
	case OperacionPUSH, OperacionPOP:
		var regs []string
		for reg := 0; reg < 16; reg++ {
			if instr.RLista&(1<<uint(reg)) != 0 {
				regs = append(regs, nombreRegistro(uint8(reg)))
			}
		}
		operandos = append(operandos, "{"+strings.Join(regs, ",")+"}")
	case OperacionLDM, OperacionSTM:
		operandos = append(operandos, nombreRegistro(instr.Rn))
		if instr.EscribirBase {
			operandos = append(operandos, "!")
		}
		var regs []string
		for reg := 0; reg < 16; reg++ {
			if instr.RLista&(1<<uint(reg)) != 0 {
				regs = append(regs, nombreRegistro(uint8(reg)))
			}
		}
		operandos = append(operandos, "{"+strings.Join(regs, ",")+"}")
	case OperacionMUL:
		operandos = append(operandos, nombreRegistro(instr.Rd), nombreRegistro(instr.Rm), nombreRegistro(instr.Rs))
	case OperacionMLA:
		operandos = append(operandos, nombreRegistro(instr.Rd), nombreRegistro(instr.Rm), nombreRegistro(instr.Rs), nombreRegistro(instr.Ra))
	case OperacionMOV, OperacionMVN:
		operandos = append(operandos, nombreRegistro(instr.Rd))
		operandos = append(operandos, desensamblarOperando2(instr))
	case OperacionMOVW, OperacionMOVT:
		operandos = append(operandos, nombreRegistro(instr.Rd),
			fmt.Sprintf("#0x%X", instr.Inmediato))
	default:
		if instr.Operacion != OperacionTST && instr.Operacion != OperacionTEQ {
			operandos = append(operandos, nombreRegistro(instr.Rd))
		}
		operandos = append(operandos, nombreRegistro(instr.Rn))
		if instr.Tipo != OperandoInmediato || instr.Operacion == OperacionCMP || instr.Operacion == OperacionCMN {
			operandos = append(operandos, desensamblarOperando2(instr))
		}
	}
	return nombre + sufijo + " " + strings.Join(operandos, ", ")
}

func desensamblarOperando2(instr Instruccion) string {
	if instr.Tipo == OperandoInmediato || instr.Tipo == SinOperando {
		if instr.Operacion == OperacionCMP || instr.Operacion == OperacionCMN ||
			instr.Operacion == OperacionSVC {
			return fmt.Sprintf("#0x%X", instr.Inmediato)
		}
		if instr.Tipo == SinOperando {
			return ""
		}
		return fmt.Sprintf("#0x%X", instr.Inmediato)
	}
	if instr.Tipo == OperandoRegistro {
		return nombreRegistro(instr.Rm)
	}
	if instr.PorRegistro {
		return fmt.Sprintf("%s, %s %s", nombreRegistro(instr.Rm), nombreTurno(instr.Turno), nombreRegistro(instr.Rs))
	}
	return fmt.Sprintf("%s, %s #%d", nombreRegistro(instr.Rm), nombreTurno(instr.Turno), instr.Inmediato)
}

func nombreCondicion(cond uint8) string {
	return [...]string{"EQ", "NE", "CS", "CC", "MI", "PL", "VS", "VC", "HI", "LS", "GE", "LT", "GT", "LE", "AL", "NV"}[cond&0xF]
}

// NombreOperacion devuelve el nombre legible de una operación (o su número si
// no tiene nombre). Lo usa el volcado de pares de operaciones.
func NombreOperacion(o Operacion) string {
	if n, ok := nombresOperacion[o]; ok {
		return n
	}
	return fmt.Sprintf("op%d", uint32(o))
}
