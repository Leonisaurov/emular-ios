// Archivo creado para A1-RECOMP-DISENO: descubrimiento de bloques básicos
// por flujo de control real, traducción a una IR pequeña compartida y un
// ejecutor Go de referencia de esa IR. Es un prototipo: NO es la ruta por
// defecto; el intérprete de cpu sigue siendo la referencia (D5). El diseño y
// las alternativas están en DISENO-A1.md de este paquete.

package recompilador

import (
	"fmt"

	"nucleo/core"
	"nucleo/cpu"
)

// ClaveBloque identifica un bloque básico: dirección alineada (bit 0 a cero)
// más el modo de instrucción. Los mismos bytes en ARM y en Thumb son claves
// distintas (interworking).
type ClaveBloque struct {
	Dir   uint32
	Thumb bool
}

func (c ClaveBloque) String() string {
	modo := "arm"
	if c.Thumb {
		modo = "thumb"
	}
	return fmt.Sprintf("%s:0x%X", modo, c.Dir)
}

// OpIR es la operación de la IR del prototipo: un solo camino de semántica
// para A32 y Thumb (alternativa B de DISENO-A1.md §2).
type OpIR uint8

const (
	IROpNoSoportada OpIR = iota
	IROpMov
	IROpAdd
	IROpSub
	IROpCmp
	IROpB
	IROpBL
	IROpBLX
	IROpBXLR
	IROpSVC
	IROpLDR
	IROpSTR
	IROpAnd
	IROpOrr
	IROpEor
	IROpBic
	IROpMvn
	IROpLdm
	IROpStm
	IROpCbz
	IROpCbnz
	IROpMovw
	IROpMovt
	IROpRsb
	IROpAdc
	IROpTst
	IROpExtender
	IROpBlxReg
	IROpMul
	IROpMla
	IROpTabla
	IROpCoproc
)

func (o OpIR) String() string {
	switch o {
	case IROpMov:
		return "mov"
	case IROpAdd:
		return "add"
	case IROpSub:
		return "sub"
	case IROpCmp:
		return "cmp"
	case IROpB:
		return "b"
	case IROpBL:
		return "bl"
	case IROpBLX:
		return "blx"
	case IROpBXLR:
		return "bx-lr"
	case IROpSVC:
		return "svc"
	case IROpLDR:
		return "ldr"
	case IROpSTR:
		return "str"
	case IROpAnd:
		return "and"
	case IROpOrr:
		return "orr"
	case IROpEor:
		return "eor"
	case IROpBic:
		return "bic"
	case IROpMvn:
		return "mvn"
	case IROpLdm:
		return "ldm"
	case IROpStm:
		return "stm"
	case IROpCbz:
		return "cbz"
	case IROpCbnz:
		return "cbnz"
	case IROpMovw:
		return "movw"
	case IROpMovt:
		return "movt"
	case IROpRsb:
		return "rsb"
	case IROpAdc:
		return "adc"
	case IROpTst:
		return "tst"
	case IROpExtender:
		return "extender"
	case IROpBlxReg:
		return "blx-reg"
	case IROpMul:
		return "mul"
	case IROpMla:
		return "mla"
	case IROpTabla:
		return "tabla"
	case IROpCoproc:
		return "coproc"
	default:
		return "no-soportada"
	}
}

// InstrIR es una instrucción ya decodificada y traducida a la IR. Los campos
// de desplazamiento/rotación se conservan porque determinan el carry que sale
// del desplazador (igual que en cpu.Instruccion).
type InstrIR struct {
	PC              uint32
	Thumb           bool
	Op              OpIR
	Cond            uint8
	Rn, Rd, Rm, Rs  uint8
	Rt              uint8 // registro probado en CBZ/CBNZ
	Ra              uint8 // acumulador en MLA
	Tipo            cpu.TipoOperando
	Inmediato       uint32
	Desplazamiento  int32
	Tamano          uint32
	Turno           uint8
	Rotacion        uint8
	ActualizarFlags bool
	PorRegistro     bool
	SegundoHalfword bool
	DestinoARM      bool
	// Memoria (A4): ancho de acceso (1/2/4; 0 = 4), extensión con signo en
	// cargas, writeback de la base, indexación posterior y desplazamiento
	// por registro. OpCPU conserva la operación decodificada original para
	// estadísticas del perfil.
	Ancho          uint8
	ConSigno       bool
	EscribirBase   bool
	PostIndexado   bool
	OffsetRegistro bool
	OpCPU          cpu.Operacion
	// Pila (A5): lista de registros LDM/STM/PUSH/POP, modo de bloque
	// (01=IA, 11=IB, 00=DA, 10=DB) y decremento previo (PUSH).
	RLista      uint16
	ModoBloque  uint8
	Decrementar bool
	Motivo      string // solo en IROpNoSoportada
}

// TerminoBloque describe por qué acaba un bloque básico.
type TerminoBloque uint8

const (
	TerminoCaida       TerminoBloque = iota // cae en el siguiente líder (Sucesores[0])
	TerminoRamaDirecta                      // Sucesores: [destino, caída?] en ese orden
	TerminoSVC                              // Sucesores: [caída]
	TerminoIndirecto                        // destino dinámico, sin sucesores estáticos
	TerminoInvalida                         // instrucción inválida o no soportada terminal
)

func (t TerminoBloque) String() string {
	switch t {
	case TerminoRamaDirecta:
		return "rama-directa"
	case TerminoSVC:
		return "svc"
	case TerminoIndirecto:
		return "indirecto"
	case TerminoInvalida:
		return "invalida"
	default:
		return "caida"
	}
}

// Bloque es un bloque básico descubierto con sus sucesores estáticos.
type Bloque struct {
	Clave     ClaveBloque
	Instrs    []InstrIR
	Termino   TerminoBloque
	Sucesores []ClaveBloque
	Servicio  uint32 // número de SVC si Termino == TerminoSVC
}

// ResumenBloques cuenta instrucciones por clase de soporte: es la métrica
// reproducible_minima sobre la región descubierta (el perfil ponderado del
// IPA real es A2).
type ResumenBloques struct {
	Bloques       int
	Instrucciones int
	Soportadas    int // IR con semántica en el ejecutor (el SVC cuenta: es frontera)
	NoSoportadas  int
	Servicios     int
}

// Resumen agrega las estadísticas de un conjunto de bloques.
func Resumen(bloques map[ClaveBloque]*Bloque) ResumenBloques {
	r := ResumenBloques{Bloques: len(bloques)}
	for _, b := range bloques {
		for _, ins := range b.Instrs {
			r.Instrucciones++
			if ins.Op == IROpNoSoportada {
				r.NoSoportadas++
			} else {
				r.Soportadas++
			}
			if ins.Op == IROpSVC {
				r.Servicios++
			}
		}
	}
	return r
}

// capturar lee la instrucción en pc según el modo. Devuelve la palabra (en
// Thumb de 32 bits, mitad baja primero) y su tamaño en bytes.
func capturar(memoria core.Memoria32, pc uint32, thumb bool) (uint32, uint32, error) {
	tam := memoria.Tamano()
	if !thumb {
		if pc > tam || tam-pc < 4 {
			return 0, 0, fmt.Errorf("instrucción A32 en 0x%X fuera de memoria (tamaño 0x%X)", pc, tam)
		}
		return memoria.Leer32(pc), 4, nil
	}
	if pc > tam || tam-pc < 2 {
		return 0, 0, fmt.Errorf("instrucción Thumb en 0x%X fuera de memoria (tamaño 0x%X)", pc, tam)
	}
	primera := memoria.Leer16(pc)
	if cpu.EsThumb32(primera) {
		if tam-pc < 4 {
			return 0, 0, fmt.Errorf("instrucción Thumb-2 truncada en 0x%X", pc)
		}
		return uint32(primera) | uint32(memoria.Leer16(pc+2))<<16, 4, nil
	}
	return uint32(primera), 2, nil
}

// destinoDe calcula la clave destino de una rama directa igual que el
// intérprete (cpu/interprete.go ejecutarSalto y caso BLX inmediato):
// A32 suma 8 al PC, Thumb 4; BLX inmediato Thumb→ARM alinea a palabra y
// cambia a A32; BLX inmediato A32→Thumb produce clave Thumb.
func destinoDe(ins InstrIR) ClaveBloque {
	if ins.Op == IROpBLX {
		if ins.Thumb && ins.DestinoARM {
			return ClaveBloque{Dir: uint32(int32((ins.PC+4)&^uint32(3)) + ins.Desplazamiento), Thumb: false}
		}
		if !ins.Thumb {
			return ClaveBloque{Dir: uint32(int32(ins.PC+8)+ins.Desplazamiento) &^ 1, Thumb: true}
		}
	}
	pcOp := ins.PC + 8
	if ins.Thumb {
		pcOp = ins.PC + 4
	}
	dir := uint32(int32(pcOp) + ins.Desplazamiento)
	if ins.Thumb {
		dir &^= 1
	}
	return ClaveBloque{Dir: dir, Thumb: ins.Thumb}
}

// esEscrituraPC marca las instrucciones de datos cuyo destino es PC: son
// saltos dinámicos aunque su operación esté soportada.
func esEscrituraPC(instr cpu.Instruccion) bool {
	switch instr.Operacion {
	case cpu.OperacionMOV, cpu.OperacionADD, cpu.OperacionSUB, cpu.OperacionAND,
		cpu.OperacionORR, cpu.OperacionEOR, cpu.OperacionBIC, cpu.OperacionMVN,
		cpu.OperacionADC, cpu.OperacionSBC, cpu.OperacionRSB, cpu.OperacionRSC,
		cpu.OperacionLDR, cpu.OperacionLDRB, cpu.OperacionLDRH,
		cpu.OperacionLDRSB, cpu.OperacionLDRSH:
		return instr.Rd == 15
	case cpu.OperacionPOP, cpu.OperacionLDM:
		return instr.RLista&(1<<15) != 0
	}
	return false
}

// traducir pasa una instrucción decodificada a la IR mínima. Lo no soportado
// queda como IROpNoSoportada con motivo (fallback preciso, nunca ejecución
// parcial). Devuelve también si la instrucción cierra el bloque como rama
// directa con destino calculable.
func traducir(instr cpu.Instruccion, pc uint32, thumb bool) InstrIR {
	base := InstrIR{
		PC: pc, Thumb: thumb, Cond: instr.Condicion,
		Rn: instr.Rn, Rd: instr.Rd, Rm: instr.Rm, Rs: instr.Rs, Rt: instr.Rt, Ra: instr.Ra,
		Tipo: instr.Tipo, Inmediato: instr.Inmediato,
		Desplazamiento: instr.Desplazamiento, Tamano: instr.Tamano,
		Turno: instr.Turno, Rotacion: instr.Rotacion,
		ActualizarFlags: instr.ActualizarFlags, PorRegistro: instr.PorRegistro,
		SegundoHalfword: instr.SegundoHalfword, DestinoARM: instr.DestinoARM,
		Ancho: instr.Ancho, ConSigno: instr.ConSigno,
		EscribirBase: instr.EscribirBase, PostIndexado: instr.PostIndexado,
		OffsetRegistro: instr.OffsetRegistro, OpCPU: instr.Operacion,
		RLista: instr.RLista, ModoBloque: instr.ModoBloque, Decrementar: instr.Decrementar,
	}
	escribirPC := esEscrituraPC(instr)
	soporte := func(op OpIR, motivo string) InstrIR {
		base.Op = op
		if motivo != "" {
			base.Motivo = motivo
		}
		return base
	}
	switch instr.Operacion {
	case cpu.OperacionMOV:
		if escribirPC {
			return soporte(IROpNoSoportada, "MOV a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpMov, "")
	case cpu.OperacionADD:
		if escribirPC {
			return soporte(IROpNoSoportada, "ADD a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpAdd, "")
	case cpu.OperacionSUB:
		if escribirPC {
			return soporte(IROpNoSoportada, "SUB a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpSub, "")
	case cpu.OperacionCMP:
		return soporte(IROpCmp, "")
	case cpu.OperacionB:
		return soporte(IROpB, "")
	case cpu.OperacionBL:
		return soporte(IROpBL, "")
	case cpu.OperacionBLX:
		if instr.Tipo == cpu.OperandoInmediato {
			return soporte(IROpBLX, "")
		}
		if instr.Rm >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en BLX por registro")
		}
		return soporte(IROpBlxReg, "")
	case cpu.OperacionMUL:
		if instr.Rd >= 16 || instr.Rm >= 16 || instr.Rs >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en MUL")
		}
		return soporte(IROpMul, "")
	case cpu.OperacionMLA:
		if instr.Rd >= 16 || instr.Rm >= 16 || instr.Rs >= 16 || instr.Ra >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en MLA")
		}
		return soporte(IROpMla, "")
	case cpu.OperacionBX:
		if instr.Rm == 14 {
			return soporte(IROpBXLR, "")
		}
		return soporte(IROpNoSoportada, "BX por registro distinto de LR: destino dinámico")
	case cpu.OperacionAND:
		if escribirPC {
			return soporte(IROpNoSoportada, "AND a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpAnd, "")
	case cpu.OperacionORR:
		if escribirPC {
			return soporte(IROpNoSoportada, "ORR a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpOrr, "")
	case cpu.OperacionEOR:
		if escribirPC {
			return soporte(IROpNoSoportada, "EOR a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpEor, "")
	case cpu.OperacionBIC:
		if escribirPC {
			return soporte(IROpNoSoportada, "BIC a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpBic, "")
	case cpu.OperacionMVN:
		if escribirPC {
			return soporte(IROpNoSoportada, "MVN a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpMvn, "")
	case cpu.OperacionSTM, cpu.OperacionPUSH:
		return soporte(IROpStm, "")
	case cpu.OperacionLDM, cpu.OperacionPOP:
		// Con PC en la lista es terminador indirecto en el descubrimiento,
		// pero la carga sí se ejecuta (salto interworking por el bit 0).
		return soporte(IROpLdm, "")
	case cpu.OperacionMOVW:
		if instr.Rd >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en MOVW")
		}
		return soporte(IROpMovw, "")
	case cpu.OperacionMOVT:
		if instr.Rd >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en MOVT")
		}
		return soporte(IROpMovt, "")
	case cpu.OperacionCBZ:
		if instr.Rt >= 16 {
			return soporte(IROpNoSoportada, "registro probado fuera del banco en CBZ")
		}
		return soporte(IROpCbz, "")
	case cpu.OperacionCBNZ:
		if instr.Rt >= 16 {
			return soporte(IROpNoSoportada, "registro probado fuera del banco en CBNZ")
		}
		return soporte(IROpCbnz, "")
	case cpu.OperacionRSB:
		if escribirPC {
			return soporte(IROpNoSoportada, "RSB a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpRsb, "")
	case cpu.OperacionADC:
		if escribirPC {
			return soporte(IROpNoSoportada, "ADC a PC: salto dinámico fuera del subconjunto IR")
		}
		return soporte(IROpAdc, "")
	case cpu.OperacionTST:
		return soporte(IROpTst, "")
	case cpu.OperacionTBB, cpu.OperacionTBH:
		if instr.Rn >= 16 || instr.Rm >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en TBB/TBH")
		}
		return soporte(IROpTabla, "")
	case cpu.OperacionLDRD:
		if instr.Rd >= 16 || instr.Ra >= 16 || instr.Rn >= 16 || instr.Rm >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en LDRD")
		}
		return soporte(IROpLDR, "")
	case cpu.OperacionSTRD:
		if instr.Rd >= 16 || instr.Ra >= 16 || instr.Rn >= 16 || instr.Rm >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en STRD")
		}
		return soporte(IROpSTR, "")
	case cpu.OperacionCoproc:
		// El intérprete solo emite un evento de diagnóstico y continúa:
		// sin efecto arquitectónico. La IR lo ejecuta como no-op (la
		// divergencia observable es solo el evento, ver DISENO §6).
		return soporte(IROpCoproc, "")
	case cpu.OperacionSVC:
		return soporte(IROpSVC, "")
	case cpu.OperacionLDR:
		// Rd=PC incluido: interworking por el bit 0 como el intérprete
		// (el descubrimiento ya lo marca terminador indirecto).
		if instr.Rd >= 16 || instr.Rn >= 16 || instr.Rm >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en LDR")
		}
		return soporte(IROpLDR, "")
	case cpu.OperacionLDRB, cpu.OperacionLDRH,
		cpu.OperacionLDRSB, cpu.OperacionLDRSH:
		if escribirPC {
			return soporte(IROpNoSoportada, "carga a PC no-palabra fuera del subconjunto IR (solo LDR palabra tiene interworking)")
		}
		if instr.Rd >= 16 || instr.Rn >= 16 || instr.Rm >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en LDR")
		}
		return soporte(IROpLDR, "")
	case cpu.OperacionExtender:
		return soporte(IROpExtender, "")
	case cpu.OperacionSTR, cpu.OperacionSTRB, cpu.OperacionSTRH:
		if instr.Rd >= 16 || instr.Rn >= 16 || instr.Rm >= 16 {
			return soporte(IROpNoSoportada, "registro fuera del banco en STR")
		}
		return soporte(IROpSTR, "")
	default:
		return soporte(IROpNoSoportada, fmt.Sprintf("operación %d fuera del subconjunto IR", instr.Operacion))
	}
}

// cruda es el resultado intermedio de recorrer un líder: instrucciones
// decodificadas (sin traducir) o directamente traducidas, su término y los
// sucesores estáticos candidatos.
type recorrido struct {
	instrs    []InstrIR
	termino   TerminoBloque
	sucesores []ClaveBloque
	servicio  uint32
}

// MaxInstrsPorBloqueDefecto acota las instrucciones recorridas al descubrir
// un bloque cuando el llamador no fija un límite propio: sin él, un sled de
// NOPs/padding se recorrería entero (coste bloques×longitud).
const MaxInstrsPorBloqueDefecto = 4096

// recorrer decodifica desde inicio hasta el terminador, el siguiente líder
// conocido o el fin de una secuencia IT. La instrucción IT no genera IR: se
// fusiona con las siguientes (misma regla que CompilarThumb) y no se acepta
// ningún líder en mitad de la secuencia. Una rama o un SVC que no sea la
// última instrucción de la secuencia IT es error duro de descubrimiento: la
// frontera de bloque perdería el ITSTATE y la instrucción siguiente se
// ejecutaría sin condición; se degrada la región entera al intérprete.
// maxInstrsPorBloque (>0) acota el recorrido: al excederse devuelve error.
func recorrer(memoria core.Memoria32, inicio ClaveBloque, lideres map[ClaveBloque]bool, maxInstrsPorBloque int) (recorrido, error) {
	dec := cpu.Decodificador{Thumb: inicio.Thumb}
	res := recorrido{termino: TerminoCaida}
	pc := inicio.Dir
	var itEstado uint8
	numInstrs := 0
	for {
		if pc != inicio.Dir {
			clave := ClaveBloque{Dir: pc &^ 1, Thumb: inicio.Thumb}
			if lideres[clave] {
				if itEstado != 0 {
					return res, fmt.Errorf("destino 0x%X dentro de un bloque IT: no recompilable", pc)
				}
				res.sucesores = []ClaveBloque{clave}
				return res, nil
			}
		}
		numInstrs++
		if maxInstrsPorBloque > 0 && numInstrs > maxInstrsPorBloque {
			return res, fmt.Errorf("bloque en %s supera maxInstrsPorBloque=%d (en 0x%X)", inicio, maxInstrsPorBloque, pc)
		}
		palabra, tamFetch, err := capturar(memoria, pc, inicio.Thumb)
		if err != nil {
			return res, err
		}
		primera := uint16(palabra)
		if inicio.Thumb {
			if primera&0xFF00 == 0xBF00 && primera&0xF != 0 {
				if itEstado != 0 {
					res.instrs = append(res.instrs, InstrIR{PC: pc, Thumb: true, Tamano: 2, Op: IROpNoSoportada, Motivo: "IT anidado no soportado"})
					res.termino = TerminoInvalida
					return res, nil
				}
				itEstado = uint8(primera&0xF) | uint8((primera>>4)&0xF)<<4
				pc += 2
				continue
			}
		}
		instr := dec.Decodificar(palabra)
		if instr.Tamano == 0 {
			instr.Tamano = tamFetch
		}
		if !instr.Valida {
			res.instrs = append(res.instrs, InstrIR{
				PC: pc, Thumb: inicio.Thumb, Tamano: instr.Tamano,
				Op: IROpNoSoportada, Motivo: instr.Motivo,
			})
			res.termino = TerminoInvalida
			return res, nil
		}
		ultimaIT := itEstado != 0 && itEstado&0x7 == 0
		if itEstado != 0 {
			instr.Condicion = itEstado >> 4
			if !ultimaIT && instr.ActualizarFlags {
				switch instr.Operacion {
				case cpu.OperacionCMP, cpu.OperacionCMN, cpu.OperacionTST, cpu.OperacionTEQ:
				default:
					instr.ActualizarFlags = false
				}
			}
			esRama := instr.Operacion == cpu.OperacionB || instr.Operacion == cpu.OperacionBL ||
				instr.Operacion == cpu.OperacionBX || instr.Operacion == cpu.OperacionBLX ||
				instr.Operacion == cpu.OperacionCBZ || instr.Operacion == cpu.OperacionCBNZ ||
				instr.Operacion == cpu.OperacionTBB || instr.Operacion == cpu.OperacionTBH
			ir := traducir(instr, pc, inicio.Thumb)
			if esRama && !ultimaIT {
				return res, fmt.Errorf("rama en mitad de bloque IT en 0x%X: no recompilable", pc)
			}
			if instr.Operacion == cpu.OperacionSVC && !ultimaIT {
				return res, fmt.Errorf("SVC en mitad de bloque IT en 0x%X: no recompilable (la frontera de bloque perdería el ITSTATE; fallback íntegro al intérprete)", pc)
			}
			itEstado = avanzarIT(itEstado)
			if terminadorDirectoIR(ir, instr) {
				res.instrs = append(res.instrs, ir)
				res.sucesores = sucesoresDe(ir, instr)
				res.termino = ir.terminoDe(instr)
				res.servicio = servicioDe(ir, instr)
				return res, nil
			}
			if esTerminadorIndirecto(instr) {
				res.instrs = append(res.instrs, ir)
				res.termino = TerminoIndirecto
				if instr.Condicion != 0xE {
					res.sucesores = []ClaveBloque{{Dir: (pc + instr.Tamano) &^ 1, Thumb: inicio.Thumb}}
				}
				return res, nil
			}
			res.instrs = append(res.instrs, ir)
			pc += instr.Tamano
			continue
		}
		ir := traducir(instr, pc, inicio.Thumb)
		res.instrs = append(res.instrs, ir)
		if terminadorDirectoIR(ir, instr) {
			res.sucesores = sucesoresDe(ir, instr)
			res.termino = ir.terminoDe(instr)
			res.servicio = servicioDe(ir, instr)
			return res, nil
		}
		if esTerminadorIndirecto(instr) {
			res.termino = TerminoIndirecto
			if instr.Condicion != 0xE {
				res.sucesores = []ClaveBloque{{Dir: (pc + instr.Tamano) &^ 1, Thumb: inicio.Thumb}}
			}
			return res, nil
		}
		pc += instr.Tamano
	}
}

// terminadorDirectoIR indica si la (IR, decodificada) cierra el bloque con
// sucesores estáticos calculables. CBZ/CBNZ no tienen IR ejecutable, pero su
// destino sí es estático y debe ser líder.
func terminadorDirectoIR(ir InstrIR, instr cpu.Instruccion) bool {
	if instr.Operacion == cpu.OperacionCBZ || instr.Operacion == cpu.OperacionCBNZ {
		return true
	}
	return ir.EsTerminadorDirecto()
}

// EsTerminadorDirecto indica si la instrucción IR cierra el bloque con
// sucesores estáticos calculables (rama directa, BL/BLX inmediato o SVC).
func (ir InstrIR) EsTerminadorDirecto() bool {
	switch ir.Op {
	case IROpB, IROpBL, IROpBLX, IROpSVC, IROpCbz, IROpCbnz:
		return true
	}
	return false
}

// terminoDe clasifica el cierre para un terminador directo.
func (ir InstrIR) terminoDe(instr cpu.Instruccion) TerminoBloque {
	if ir.Op == IROpSVC {
		return TerminoSVC
	}
	return TerminoRamaDirecta
}

func servicioDe(ir InstrIR, instr cpu.Instruccion) uint32 {
	if ir.Op == IROpSVC {
		return instr.Inmediato
	}
	return 0
}

// sucesoresDe devuelve [destino, caída] para ramas; [caída] para SVC.
func sucesoresDe(ir InstrIR, instr cpu.Instruccion) []ClaveBloque {
	caida := ClaveBloque{Dir: (ir.PC + instr.Tamano) &^ 1, Thumb: ir.Thumb}
	if ir.Op == IROpSVC {
		return []ClaveBloque{caida}
	}
	out := []ClaveBloque{destinoDe(ir)}
	// BL/BLX siempre vuelven (su caída es líder). B condicional también cae.
	// B incondicional no tiene caída.
	if ir.Op != IROpB || instr.Condicion != 0xE {
		out = append(out, caida)
	}
	return out
}

// esTerminadorIndirecto agrupa saltos/escrituras a PC sin destino estático.
func esTerminadorIndirecto(instr cpu.Instruccion) bool {
	switch instr.Operacion {
	case cpu.OperacionBX, cpu.OperacionCBZ, cpu.OperacionCBNZ,
		cpu.OperacionTBB, cpu.OperacionTBH:
		return true
	}
	if instr.Operacion == cpu.OperacionBLX && instr.Tipo != cpu.OperandoInmediato {
		return true
	}
	return esEscrituraPC(instr)
}

// DescubrirBloques descubre todos los bloques básicos alcanzables desde
// entrada siguiendo el flujo de control real (ver DISENO-A1.md §3). Dos
// fases: primero se reúne el conjunto completo de líderes por demanda, luego
// se emite cada bloque cortando en el siguiente líder. maxBloques acota el
// conjunto (<=0 significa sin límite práctico hasta agotar la memoria) y
// MaxInstrsPorBloqueDefecto acota las instrucciones de cada bloque.
//
// La entrada debe ser un inicio de bloque: no se soporta entrar en mitad de
// una secuencia IT (error si una rama cae ahí).
//
// Decisión de API (ejecutada en A5, en DISENO-A1.md §3): toda la API
// pública de descubrimiento exige cotas positivas (maxBloques>0 y, vía
// DescubrirBloquesConLimites, maxInstrsPorBloque>0); ≤0 es error, nunca
// «sin límite» — el análisis (perfil/tests) pasa cotas grandes explícitas.
// DescubrirParaEjecucion/EjecutarParaEjecucion quedan como punto de
// conexión nominal con validación propia. Nada está enchufado por defecto.
func DescubrirBloques(memoria core.Memoria32, entrada ClaveBloque, maxBloques int) (map[ClaveBloque]*Bloque, error) {
	return DescubrirBloquesConLimites(memoria, entrada, maxBloques, MaxInstrsPorBloqueDefecto)
}

// ventanaBlxSVCContiene busca BLX por registro y SVC en el conjunto de
// bloques dado (ventana de ejecución completa del punto de conexión).
func ventanaBlxSVCContiene(bloques map[ClaveBloque]*Bloque) (hayBlxReg, haySVC bool) {
	for _, blk := range bloques {
		if blk == nil {
			continue
		}
		for _, ins := range blk.Instrs {
			switch ins.Op {
			case IROpBlxReg:
				hayBlxReg = true
			case IROpSVC:
				haySVC = true
			}
		}
	}
	return hayBlxReg, haySVC
}

// ComprobarVentanaBlxSVC es la mitad de guarda del punto de conexión,
// exportada para cronometrar el escaneo aparte del tramo caliente
// (condición del crítico A21): mismo error que aplican
// DescubrirParaEjecucion/EjecutarParaEjecucion.
func ComprobarVentanaBlxSVC(bloques map[ClaveBloque]*Bloque) error {
	if hayBlx, haySVC := ventanaBlxSVCContiene(bloques); hayBlx && haySVC {
		return errorVentanaBlxSVC()
	}
	return nil
}

// errorVentanaBlxSVC es el rechazo de la vía (b) de A17: con BLX-reg y SVC
// en la misma ventana, la IR nunca se ejecuta (fallback íntegro al
// intérprete, cuya contabilidad PorBLX/PilaLR sí gobierna el SVC).
func errorVentanaBlxSVC() error {
	return fmt.Errorf("punto de conexión: ventana con BLX por registro y SVC: fallback al intérprete (contabilidad BLX no replicada en la IR)")
}

// DescubrirParaEjecucion es el punto de conexión futuro con un ejecutor
// (condición no bloqueante (2) de la re-crítica A1, exigible antes de
// enchufar el prototipo): exige cotas positivas y falla sin ellas, para que
// ningún llamador descubra sin acotar el coste en caliente. maxBloques<=0 o
// maxInstrsPorBloque<=0 son error, no «sin límite». Además (A17, vía b):
// si el conjunto descubierto contiene BLX por registro y SVC, falla antes
// de entregar bloques ejecutables.
func DescubrirParaEjecucion(memoria core.Memoria32, entrada ClaveBloque, maxBloques int, maxInstrsPorBloque int) (map[ClaveBloque]*Bloque, error) {
	if maxBloques <= 0 {
		return nil, fmt.Errorf("punto de conexión: maxBloques debe ser >0 (recibido %d)", maxBloques)
	}
	if maxInstrsPorBloque <= 0 {
		return nil, fmt.Errorf("punto de conexión: maxInstrsPorBloque debe ser >0 (recibido %d)", maxInstrsPorBloque)
	}
	bloques, err := DescubrirBloquesConLimites(memoria, entrada, maxBloques, maxInstrsPorBloque)
	if err != nil {
		return nil, err
	}
	if hayBlx, haySVC := ventanaBlxSVCContiene(bloques); hayBlx && haySVC {
		return nil, errorVentanaBlxSVC()
	}
	return bloques, nil
}

// DescubrirBloquesConLimites es DescubrirBloques con límites explícitos:
// maxBloques para el número de bloques y maxInstrsPorBloque para las
// instrucciones recorridas por bloque. Ambos deben ser >0 (decisión A5).
func DescubrirBloquesConLimites(memoria core.Memoria32, entrada ClaveBloque, maxBloques int, maxInstrsPorBloque int) (map[ClaveBloque]*Bloque, error) {
	if memoria == nil {
		return nil, fmt.Errorf("memoria nil")
	}
	if maxBloques <= 0 {
		return nil, fmt.Errorf("maxBloques debe ser >0 (recibido %d)", maxBloques)
	}
	if maxInstrsPorBloque <= 0 {
		return nil, fmt.Errorf("maxInstrsPorBloque debe ser >0 (recibido %d)", maxInstrsPorBloque)
	}
	entrada.Dir &^= 1
	lideres := map[ClaveBloque]bool{entrada: true}
	cola := []ClaveBloque{entrada}
	// Fase 1: conjunto de líderes por demanda.
	for len(cola) > 0 {
		if maxBloques > 0 && len(lideres) > maxBloques {
			return nil, fmt.Errorf("descubrimiento supera maxBloques=%d", maxBloques)
		}
		clave := cola[0]
		cola = cola[1:]
		rec, err := recorrer(memoria, clave, lideres, maxInstrsPorBloque)
		if err != nil {
			return nil, err
		}
		for _, s := range rec.sucesores {
			if !lideres[s] {
				lideres[s] = true
				cola = append(cola, s)
			}
		}
	}
	// Fase 2: emisión con el conjunto completo de líderes.
	bloques := make(map[ClaveBloque]*Bloque, len(lideres))
	for clave := range lideres {
		rec, err := recorrer(memoria, clave, lideres, maxInstrsPorBloque)
		if err != nil {
			return nil, err
		}
		bloques[clave] = &Bloque{
			Clave:     clave,
			Instrs:    rec.instrs,
			Termino:   rec.termino,
			Sucesores: rec.sucesores,
			Servicio:  rec.servicio,
		}
	}
	return bloques, nil
}

// MotivoFrontera clasifica por qué se paró la ejecución IR. En todos los
// casos el estado queda parado antes de la instrucción frontera, con el PC
// en ella (salvo SinBloque/Indirecta, donde el PC ya es el destino).
type MotivoFrontera uint8

const (
	FronteraNinguna MotivoFrontera = iota
	FronteraSVC
	FronteraNoSoportada
	FronteraSinBloque
	FronteraLimite
)

func (m MotivoFrontera) String() string {
	switch m {
	case FronteraSVC:
		return "svc"
	case FronteraNoSoportada:
		return "no-soportada"
	case FronteraSinBloque:
		return "sin-bloque"
	case FronteraLimite:
		return "limite"
	default:
		return "ninguna"
	}
}

// Frontera describe la parada precisa de EjecutarIR.
type Frontera struct {
	Motivo        MotivoFrontera
	PC            uint32
	Thumb         bool
	Servicio      uint32
	Mensaje       string
	Bloques       int
	Instrucciones int
}

// cumpleCondIR evalúa el código de condición ARM sobre el CPSR.
func cumpleCondIR(cond uint8, cpsr uint32) bool {
	n := cpsr&cpu.FlagN != 0
	z := cpsr&cpu.FlagZ != 0
	c := cpsr&cpu.FlagC != 0
	v := cpsr&cpu.FlagV != 0
	switch cond >> 1 {
	case 0:
		return z == (cond&1 == 0)
	case 1:
		return c == (cond&1 == 0)
	case 2:
		return n == (cond&1 == 0)
	case 3:
		return v == (cond&1 == 0)
	case 4:
		return (c && !z) == (cond&1 == 0)
	case 5:
		return n == v == (cond&1 == 0)
	case 6:
		return (!z && n == v) == (cond&1 == 0)
	default:
		return true
	}
}

func carryIR(regs *core.Registros) uint32 {
	if regs.CPSR&cpu.FlagC != 0 {
		return 1
	}
	return 0
}

// desplazarIR aplica un desplazamiento del segundo operando y devuelve el
// carry que sale del desplazador (misma tabla que el intérprete).
func desplazarIR(valor uint32, turno uint8, cantidad uint32, carryEntrada uint32) (uint32, uint32) {
	switch turno {
	case cpu.DesplazamientoLSL:
		if cantidad == 0 {
			return valor, carryEntrada
		}
		if cantidad > 31 {
			return 0, 0
		}
		return valor << cantidad, (valor >> (32 - cantidad)) & 1
	case cpu.DesplazamientoLSR:
		if cantidad == 0 {
			cantidad = 32
		}
		if cantidad >= 32 {
			return 0, valor >> 31
		}
		return valor >> cantidad, (valor >> (cantidad - 1)) & 1
	case cpu.DesplazamientoASR:
		if cantidad == 0 {
			cantidad = 32
		}
		if cantidad >= 32 {
			if valor&cpu.FlagN != 0 {
				return 0xFFFFFFFF, 1
			}
			return 0, 0
		}
		return uint32(int32(valor) >> cantidad), (valor >> (cantidad - 1)) & 1
	default: // ROR / RRX
		if cantidad == 0 {
			return (carryEntrada << 31) | (valor >> 1), valor & 1
		}
		cantidad %= 32
		if cantidad == 0 {
			return valor, valor >> 31
		}
		return (valor >> cantidad) | (valor << (32 - cantidad)), (valor >> (cantidad - 1)) & 1
	}
}

// EjecutarParaEjecucion es el punto de conexión futuro para ejecutar: exige
// memoria y presupuesto positivos (sin cota no hay punto de conexión) y
// delega en EjecutarIR. Es la pareja de DescubrirParaEjecucion. Incluye la
// misma garantía BLX+SVC (vía b): con ambas ops en el mapa recibido, falla
// sin ejecutar nada en IR.
func EjecutarParaEjecucion(regs *core.Registros, memoria core.Memoria32, bloques map[ClaveBloque]*Bloque, entrada ClaveBloque, maxInstrs int) (Frontera, error) {
	if regs == nil {
		return Frontera{}, fmt.Errorf("punto de conexión: registros nil")
	}
	if memoria == nil {
		return Frontera{}, fmt.Errorf("punto de conexión: memoria nil")
	}
	if bloques == nil {
		return Frontera{}, fmt.Errorf("punto de conexión: bloques nil")
	}
	if maxInstrs <= 0 {
		return Frontera{}, fmt.Errorf("punto de conexión: maxInstrs debe ser >0 (recibido %d)", maxInstrs)
	}
	if hayBlx, haySVC := ventanaBlxSVCContiene(bloques); hayBlx && haySVC {
		return Frontera{}, errorVentanaBlxSVC()
	}
	return EjecutarIR(regs, memoria, bloques, entrada, maxInstrs), nil
}

// EjecutarIR ejecuta bloques IR sobre regs (y memoria, para LDR/STR) hasta
// una frontera precisa o hasta agotar maxInstrs instrucciones. Exige
// maxInstrs>0 (decisión A5): con ≤0 devuelve frontera límite inmediata sin
// ejecutar nada. Es la referencia ejecutable del prototipo, no la ruta por
// defecto del motor. Con memoria nil, todo acceso de memoria es frontera
// no-soportada sin tocar el estado de esa instrucción. El punto de
// conexión nominal es EjecutarParaEjecucion (misma exigencia).
func EjecutarIR(regs *core.Registros, memoria core.Memoria32, bloques map[ClaveBloque]*Bloque, entrada ClaveBloque, maxInstrs int) Frontera {
	entrada.Dir &^= 1
	if maxInstrs <= 0 {
		regs.R[15] = entrada.Dir
		return Frontera{Motivo: FronteraLimite, PC: entrada.Dir, Thumb: entrada.Thumb,
			Mensaje: fmt.Sprintf("maxInstrs debe ser >0 (recibido %d)", maxInstrs)}
	}
	clave := entrada
	fr := Frontera{}
	parar := func(m MotivoFrontera, pc uint32, thumb bool, mensaje string) Frontera {
		fr.Motivo = m
		fr.PC = pc
		fr.Thumb = thumb
		fr.Mensaje = mensaje
		regs.R[15] = pc
		return fr
	}
	for {
		blk, ok := bloques[clave]
		if !ok || blk == nil {
			return parar(FronteraSinBloque, clave.Dir, clave.Thumb, fmt.Sprintf("sin bloque descubierto para %s", clave))
		}
		fr.Bloques++
		var siguiente *ClaveBloque
		terminoNormal := true
		for _, ins := range blk.Instrs {
			regs.R[15] = ins.PC
			if maxInstrs > 0 && fr.Instrucciones >= maxInstrs {
				return parar(FronteraLimite, ins.PC, ins.Thumb, "presupuesto de instrucciones agotado")
			}
			fr.Instrucciones++
			if ins.Op == IROpNoSoportada {
				return parar(FronteraNoSoportada, ins.PC, ins.Thumb, ins.Motivo)
			}
			condCumple := cumpleCondIR(ins.Cond, regs.CPSR)
			if ins.Op == IROpSVC {
				if condCumple {
					fr.Servicio = ins.Inmediato
					return parar(FronteraSVC, ins.PC, ins.Thumb, fmt.Sprintf("svc #%d", ins.Inmediato))
				}
				continue
			}
			if !condCumple {
				if ins.Op == IROpB || ins.Op == IROpBL || ins.Op == IROpBLX || ins.Op == IROpCbz || ins.Op == IROpCbnz || ins.Op == IROpBlxReg || ins.Op == IROpTabla {
					// Rama no tomada (en B<cond> o CBZ/CBNZ bajo IT): cae a la siguiente.
					// BL/BLX son incondicionales en el decodificador.
					dest := ClaveBloque{Dir: (ins.PC + ins.Tamano) &^ 1, Thumb: ins.Thumb}
					siguiente = &dest
					terminoNormal = false
				}
				continue
			}
			switch ins.Op {
			case IROpCoproc:
				// Sin efecto arquitectónico (ver traducir).
			case IROpTabla:
				if ins.Rn >= 16 || ins.Rm >= 16 {
					return parar(FronteraNoSoportada, ins.PC, ins.Thumb, "registro fuera del banco en TBB/TBH")
				}
				if memoria == nil {
					return parar(FronteraNoSoportada, ins.PC, ins.Thumb, "TBB/TBH sin memoria en el ejecutor IR")
				}
				// Como el Paso del intérprete: índice Rm directo, tabla en
				// Rn (PC+4 si Rn=15 en Thumb), destino pcOperando+2*entrada.
				// Fuera de rango se para antes (el intérprete leería 0).
				pcOp := ins.PC + 4
				if !ins.Thumb {
					pcOp = ins.PC + 8
				}
				tabla := regs.R[ins.Rn]
				if ins.Thumb && ins.Rn == 15 {
					tabla = pcOp
				}
				indice := regs.R[ins.Rm]
				var valor uint32
				if ins.OpCPU == cpu.OperacionTBB {
					dir := tabla + indice
					if dir >= memoria.Tamano() {
						return parar(FronteraNoSoportada, ins.PC, ins.Thumb, "tabla TBB fuera de rango")
					}
					valor = uint32(memoria.Leer8(dir))
				} else {
					dir := tabla + 2*indice
					if dir+1 >= memoria.Tamano() || dir+2 > memoria.Tamano() {
						return parar(FronteraNoSoportada, ins.PC, ins.Thumb, "tabla TBH fuera de rango")
					}
					valor = uint32(memoria.Leer16(dir))
				}
				destino := (pcOp + 2*valor) &^ 1
				dest := ClaveBloque{Dir: destino, Thumb: ins.Thumb}
				siguiente = &dest
				terminoNormal = false
			case IROpBlxReg:
				if ins.Rm >= 16 {
					return parar(FronteraNoSoportada, ins.PC, ins.Thumb, "registro fuera del banco en BLX por registro")
				}
				// Como el Paso del intérprete (observable): LR enlaza la
				// siguiente instrucción (con bit 0 en Thumb) y el destino
				// manda en el modo. La contabilidad interna del intérprete
				// (PorBLX/PilaLR/LRPrevio) no forma parte del estado IR.
				dir := leerRegistroIR(regs, ins, ins.Rm)
				lr := ins.PC + ins.Tamano
				if ins.Thumb {
					lr |= 1
				}
				regs.R[14] = lr
				dest := ClaveBloque{Dir: dir &^ 1, Thumb: dir&1 != 0}
				siguiente = &dest
				terminoNormal = false
			case IROpMul, IROpMla:
				if ins.Rd >= 16 || ins.Rm >= 16 || ins.Rs >= 16 || (ins.Op == IROpMla && ins.Ra >= 16) {
					return parar(FronteraNoSoportada, ins.PC, ins.Thumb, "registro fuera del banco en MUL/MLA")
				}
				valor := regs.R[ins.Rm] * regs.R[ins.Rs]
				if ins.Op == IROpMla {
					valor += regs.R[ins.Ra]
				}
				regs.R[ins.Rd] = valor
				if ins.ActualizarFlags {
					fijarNZ(regs, valor)
				}
			case IROpMovw, IROpMovt:
				if ins.Rd >= 16 {
					return parar(FronteraNoSoportada, ins.PC, ins.Thumb, "registro destino fuera del banco en MOVW/MOVT")
				}
				// Sin banderas: el intérprete no las toca en MOVW/MOVT
				// (cpu/interprete.go casos MOVW/MOVT).
				if ins.Op == IROpMovw {
					regs.R[ins.Rd] = ins.Inmediato
				} else {
					regs.R[ins.Rd] = (regs.R[ins.Rd] & 0xFFFF) | (ins.Inmediato << 16)
				}
			case IROpCbz, IROpCbnz:
				if ins.Rt >= 16 {
					return parar(FronteraNoSoportada, ins.PC, ins.Thumb, "registro probado fuera del banco en CBZ/CBNZ")
				}
				esCero := regs.R[ins.Rt] == 0
				if (ins.Op == IROpCbz && esCero) || (ins.Op == IROpCbnz && !esCero) {
					dest := destinoDe(ins)
					siguiente = &dest
				} else {
					dest := ClaveBloque{Dir: (ins.PC + ins.Tamano) &^ 1, Thumb: ins.Thumb}
					siguiente = &dest
				}
				terminoNormal = false
			case IROpLdm, IROpStm:
				mensaje, pararBloque, thumbPC := ejecutarBloqueIR(regs, memoria, ins)
				if pararBloque {
					return parar(FronteraNoSoportada, ins.PC, ins.Thumb, mensaje)
				}
				if ins.Op == IROpLdm && ins.RLista&(1<<15) != 0 {
					dest := ClaveBloque{Dir: regs.R[15] &^ 1, Thumb: thumbPC}
					siguiente = &dest
					terminoNormal = false
				}
			case IROpMov, IROpAdd, IROpSub, IROpCmp, IROpAnd, IROpOrr, IROpEor, IROpBic, IROpMvn, IROpRsb, IROpAdc, IROpTst:
				ejecutarDatosIR(regs, ins)
			case IROpExtender:
				if ins.Rd >= 16 || ins.Rm >= 16 {
					return parar(FronteraNoSoportada, ins.PC, ins.Thumb, "registro fuera del banco en extender")
				}
				ejecutarExtenderIR(regs, ins)
			case IROpLDR, IROpSTR:
				mensaje, pararMem, thumbPC := ejecutarMemoriaIR(regs, memoria, ins)
				if pararMem {
					return parar(FronteraNoSoportada, ins.PC, ins.Thumb, mensaje)
				}
				if ins.Op == IROpLDR && ins.OpCPU == cpu.OperacionLDR && ins.Rd == 15 {
					dest := ClaveBloque{Dir: regs.R[15] &^ 1, Thumb: thumbPC}
					siguiente = &dest
					terminoNormal = false
				}
			case IROpB:
				dest := destinoDe(ins)
				siguiente = &dest
				terminoNormal = false
			case IROpBL:
				lr := ins.PC + ins.Tamano
				if ins.Thumb && ins.SegundoHalfword {
					lr |= 1
				}
				regs.R[14] = lr
				dest := destinoDe(ins)
				siguiente = &dest
				terminoNormal = false
			case IROpBLX:
				lr := ins.PC + ins.Tamano
				if ins.DestinoARM {
					lr |= 1
				}
				regs.R[14] = lr
				dest := destinoDe(ins)
				siguiente = &dest
				terminoNormal = false
			case IROpBXLR:
				valor := regs.R[14]
				dest := ClaveBloque{Dir: valor &^ 1, Thumb: valor&1 != 0}
				siguiente = &dest
				terminoNormal = false
			}
			if siguiente != nil {
				break
			}
		}
		if siguiente == nil && terminoNormal {
			if len(blk.Sucesores) == 0 {
				regs.R[15] = clave.Dir
				return parar(FronteraSinBloque, proximoPC(blk, clave), clave.Thumb, "bloque sin sucesor estático")
			}
			s := blk.Sucesores[0]
			siguiente = &s
		}
		if siguiente == nil {
			return parar(FronteraSinBloque, clave.Dir, clave.Thumb, "sin siguiente bloque")
		}
		clave = *siguiente
		regs.R[15] = clave.Dir
	}
}

func proximoPC(blk *Bloque, clave ClaveBloque) uint32 {
	if len(blk.Instrs) > 0 {
		ult := blk.Instrs[len(blk.Instrs)-1]
		return (ult.PC + ult.Tamano) &^ 1
	}
	return clave.Dir
}

// ejecutarBloqueIR aplica un LDM/STM/PUSH/POP con la semántica del
// intérprete (cpu/interprete.go ejecutarBloque): direcciones según el modo
// (Decrementar fuerza DB), chequeo de rango de todo el bloque antes de
// tocar memoria ni registros, writeback anticipado si la base está en la
// lista (la carga lo prevalece en LDM; en STM se almacena la base ya
// actualizada), y PC cargado con interworking por el bit 0. Devuelve
// (mensaje, pararAntes, thumbDelPC): pararAntes = frontera precisa sin
// tocar nada de esta instrucción.
func ejecutarBloqueIR(regs *core.Registros, memoria core.Memoria32, ins InstrIR) (string, bool, bool) {
	if memoria == nil {
		return "LDM/STM sin memoria en el ejecutor IR", true, false
	}
	if ins.Rn >= 16 {
		return "registro base fuera del banco en LDM/STM", true, false
	}
	base := regs.R[ins.Rn]
	contar := 0
	for reg := 0; reg < 16; reg++ {
		if ins.RLista&(1<<uint(reg)) != 0 {
			contar++
		}
	}
	modo := ins.ModoBloque
	if ins.Decrementar {
		modo = 0b10 // DB
	}
	inicio := base
	destinoBase := base + uint32(contar)*4
	switch modo {
	case 0b01: // IA
		destinoBase = base + uint32(contar)*4
	case 0b11: // IB
		inicio = base + 4
		destinoBase = base + uint32(contar)*4
	case 0b00: // DA
		inicio = base - uint32(contar-1)*4
		destinoBase = base - uint32(contar)*4
	case 0b10: // DB
		inicio = base - uint32(contar)*4
		destinoBase = inicio
	}
	tam := memoria.Tamano()
	if inicio > tam || uint32(contar)*4 > tam-inicio {
		return fmt.Sprintf("LDM/STM fuera de rango en 0x%X (%d registros)", inicio, contar), true, false
	}
	if ins.EscribirBase && ins.RLista&(1<<uint(ins.Rn)) != 0 {
		regs.R[ins.Rn] = destinoBase
	}
	thumbPC := false
	direccion := inicio
	for reg := 0; reg < 16; reg++ {
		if ins.RLista&(1<<uint(reg)) == 0 {
			continue
		}
		if ins.Op == IROpLdm {
			valor := memoria.Leer32(direccion)
			if reg == 15 {
				thumbPC = valor&1 != 0
				valor &^= 1
			}
			regs.R[reg] = valor
		} else {
			memoria.Escribir32(direccion, regs.R[reg])
		}
		direccion += 4
	}
	if ins.EscribirBase && ins.RLista&(1<<uint(ins.Rn)) == 0 {
		regs.R[ins.Rn] = destinoBase
	}
	return "", false, thumbPC
}

// ejecutarExtenderIR aplica UXTB/SXTB/UXTH/SXTH y variantes acumulativas
// como el intérprete (caso OperacionExtender): rota Rm por la cantidad del
// decodificador, recorta a 1/2 bytes, extiende signo si aplica, suma Rn en
// la forma acumulativa y escribe Rd. Sin banderas.
func ejecutarExtenderIR(regs *core.Registros, ins InstrIR) {
	valor := regs.R[ins.Rm]
	if rot := uint(ins.Inmediato); rot != 0 {
		valor = (valor >> rot) | (valor << (32 - rot))
	}
	if ins.Ancho == 1 {
		valor &= 0xFF
		if ins.ConSigno && valor&0x80 != 0 {
			valor |= 0xFFFFFF00
		}
	} else {
		valor &= 0xFFFF
		if ins.ConSigno && valor&0x8000 != 0 {
			valor |= 0xFFFF0000
		}
	}
	if ins.Tipo == cpu.OperandoRegistro {
		valor += regs.R[ins.Rn]
	}
	regs.R[ins.Rd] = valor
}

// ejecutarMemoriaIR aplica un LDR/STR de un registro con la semántica de
// direccionamiento del intérprete (cpu/interprete.go ejecutarMemoria):
// base con PC de operando (literal Thumb alineado a palabra si Rn=15 sin
// offset por registro), offset inmediato con signo o por registro
// (desplazado solo si la instrucción ocupa 4 bytes; el signo va en
// Desplazamiento como multiplicador ±1), acceso en la dirección efectiva
// (la base original si es post-indexado) y writeback posterior salvo Rn=15.
// Devuelve (mensaje, pararAntes, thumbPC) para parar ANTES de la
// instrucción sin tocarla (memoria nil o acceso fuera de rango): divergencia
// deliberada frente al intérprete, que en error avanza el PC; aquí la
// frontera es precisa. thumbPC solo es válido para LDR palabra a PC.
func ejecutarMemoriaIR(regs *core.Registros, memoria core.Memoria32, ins InstrIR) (string, bool, bool) {
	if memoria == nil {
		return "LDR/STR sin memoria en el ejecutor IR", true, false
	}
	ancho := ins.Ancho
	if ins.OpCPU == cpu.OperacionLDRD || ins.OpCPU == cpu.OperacionSTRD {
		ancho = 8
	} else if ancho == 0 {
		ancho = 4
	}
	base := leerRegistroIR(regs, ins, ins.Rn)
	if ins.Thumb && ins.Rn == 15 && !ins.OffsetRegistro {
		base &^= 3
	}
	desplazamiento := ins.Desplazamiento
	if ins.OffsetRegistro {
		valor := regs.R[ins.Rm&(15)]
		if ins.Tamano == 4 {
			valor, _ = desplazarIR(valor, ins.Turno, ins.Inmediato, 0)
		}
		desplazamiento = int32(valor) * ins.Desplazamiento
	}
	direccion := uint32(int32(base) + desplazamiento)
	if ins.PostIndexado {
		direccion = base
	}
	tam := memoria.Tamano()
	if direccion > tam || uint32(ancho) > tam-direccion {
		return fmt.Sprintf("acceso de memoria fuera de rango en 0x%X (ancho %d)", direccion, ancho), true, false
	}
	thumbPC := false
	switch ins.Op {
	case IROpLDR:
		if ins.OpCPU == cpu.OperacionLDRD {
			// Como el intérprete: Rd la primera palabra, Ra la segunda.
			regs.R[ins.Rd] = memoria.Leer32(direccion)
			regs.R[ins.Ra] = memoria.Leer32(direccion + 4)
			break
		}
		var valor uint32
		switch ancho {
		case 1:
			valor = uint32(memoria.Leer8(direccion))
		case 2:
			valor = uint32(memoria.Leer16(direccion))
		default:
			valor = memoria.Leer32(direccion)
		}
		if ins.ConSigno {
			if ancho == 1 {
				valor = uint32(int32(int8(uint8(valor))))
			} else if ancho == 2 {
				valor = uint32(int32(int16(uint16(valor))))
			}
		}
		if ins.OpCPU == cpu.OperacionLDR && ins.Rd == 15 {
			// Interworking como el Paso del intérprete: bit 0 = destino.
			thumbPC = valor&1 != 0
			valor &^= 1
		}
		regs.R[ins.Rd] = valor
	case IROpSTR:
		if ins.OpCPU == cpu.OperacionSTRD {
			memoria.Escribir32(direccion, regs.R[ins.Rd])
			memoria.Escribir32(direccion+4, regs.R[ins.Ra])
			break
		}
		switch ancho {
		case 1:
			memoria.Escribir8(direccion, uint8(regs.R[ins.Rd]))
		case 2:
			memoria.Escribir16(direccion, uint16(regs.R[ins.Rd]))
		default:
			memoria.Escribir32(direccion, regs.R[ins.Rd])
		}
	}
	if ins.EscribirBase && ins.Rn != 15 {
		regs.R[ins.Rn] = uint32(int32(base) + desplazamiento)
	}
	return "", false, thumbPC
}

// leerRegistroIR lee un registro con la semántica de PC+8 (A32) / PC+4 (Thumb).
func leerRegistroIR(regs *core.Registros, ins InstrIR, r uint8) uint32 {
	if r == 16 {
		return 0
	}
	if r == 15 {
		pcOp := ins.PC + 8
		if ins.Thumb {
			pcOp = (ins.PC + 4) &^ 1
		}
		return pcOp
	}
	return regs.R[r]
}

func operando2IR(regs *core.Registros, ins InstrIR) (uint32, uint32) {
	if ins.Tipo == cpu.OperandoInmediato {
		carry := carryIR(regs)
		if ins.Rotacion != 0 {
			carry = ins.Inmediato >> 31
		}
		return ins.Inmediato, carry
	}
	valor := leerRegistroIR(regs, ins, ins.Rm)
	if ins.Tipo == cpu.OperandoRegistro {
		return valor, carryIR(regs)
	}
	cantidad := ins.Inmediato
	if ins.PorRegistro {
		cantidad = leerRegistroIR(regs, ins, ins.Rs) & 0xFF
		if cantidad == 0 {
			return valor, carryIR(regs)
		}
	}
	return desplazarIR(valor, ins.Turno, cantidad, carryIR(regs))
}

func fijarNZ(regs *core.Registros, resultado uint32) {
	regs.CPSR &^= cpu.FlagN | cpu.FlagZ
	if resultado&cpu.FlagN != 0 {
		regs.CPSR |= cpu.FlagN
	}
	if resultado == 0 {
		regs.CPSR |= cpu.FlagZ
	}
}

func fijarC(regs *core.Registros, carry uint32) {
	if carry != 0 {
		regs.CPSR |= cpu.FlagC
	} else {
		regs.CPSR &^= cpu.FlagC
	}
}

func actualizarLogicaIR(regs *core.Registros, resultado, carry uint32) {
	fijarNZ(regs, resultado)
	fijarC(regs, carry)
}

func actualizarAdicionIR(regs *core.Registros, a, b, resultado uint32) {
	actualizarAdicionCarryIR(regs, a, b, 0, resultado)
}

func actualizarAdicionCarryIR(regs *core.Registros, a, b, carryEntrada, resultado uint32) {
	fijarNZ(regs, resultado)
	if uint64(a)+uint64(b)+uint64(carryEntrada) > 0xFFFFFFFF {
		regs.CPSR |= cpu.FlagC
	} else {
		regs.CPSR &^= cpu.FlagC
	}
	if (a^resultado)&(b^resultado)&cpu.FlagN != 0 {
		regs.CPSR |= cpu.FlagV
	} else {
		regs.CPSR &^= cpu.FlagV
	}
}

func actualizarRestaIR(regs *core.Registros, a, b, resultado uint32) {
	fijarNZ(regs, resultado)
	if a >= b {
		regs.CPSR |= cpu.FlagC
	} else {
		regs.CPSR &^= cpu.FlagC
	}
	if (a^b)&(a^resultado)&cpu.FlagN != 0 {
		regs.CPSR |= cpu.FlagV
	} else {
		regs.CPSR &^= cpu.FlagV
	}
}

// ejecutarDatosIR aplica MOV/ADD/SUB/CMP, las lógicas AND/ORR/EOR/BIC/MVN
// y RSB/ADC/TST con la semántica del intérprete (lógicas: N/Z/C del
// desplazador, V intacta; ADC suma el carry de entrada; TST solo banderas).
func ejecutarDatosIR(regs *core.Registros, ins InstrIR) {
	if ins.Op == IROpCmp {
		a := leerRegistroIR(regs, ins, ins.Rn)
		b, _ := operando2IR(regs, ins)
		actualizarRestaIR(regs, a, b, a-b)
		return
	}
	if ins.Op == IROpTst {
		// Solo banderas (igual que el intérprete): nunca escribe Rd.
		a := leerRegistroIR(regs, ins, ins.Rn)
		b, carry := operando2IR(regs, ins)
		if ins.ActualizarFlags {
			actualizarLogicaIR(regs, a&b, carry)
		}
		return
	}
	b, carry := operando2IR(regs, ins)
	var resultado uint32
	switch ins.Op {
	case IROpMov:
		resultado = b
	case IROpMvn:
		resultado = ^b
	case IROpAnd:
		resultado = leerRegistroIR(regs, ins, ins.Rn) & b
	case IROpOrr:
		resultado = leerRegistroIR(regs, ins, ins.Rn) | b
	case IROpEor:
		resultado = leerRegistroIR(regs, ins, ins.Rn) ^ b
	case IROpBic:
		resultado = leerRegistroIR(regs, ins, ins.Rn) &^ b
	case IROpAdd:
		a := leerRegistroIR(regs, ins, ins.Rn)
		if ins.Rn == 15 && ins.Tipo == cpu.OperandoInmediato {
			a &^= 3
		}
		resultado = a + b
		regs.R[ins.Rd] = resultado
		if ins.ActualizarFlags {
			actualizarAdicionIR(regs, a, b, resultado)
		}
		return
	case IROpSub:
		a := leerRegistroIR(regs, ins, ins.Rn)
		resultado = a - b
		regs.R[ins.Rd] = resultado
		if ins.ActualizarFlags {
			actualizarRestaIR(regs, a, b, resultado)
		}
		return
	case IROpRsb:
		a := leerRegistroIR(regs, ins, ins.Rn)
		resultado = b - a
		regs.R[ins.Rd] = resultado
		if ins.ActualizarFlags {
			actualizarRestaIR(regs, b, a, resultado)
		}
		return
	case IROpAdc:
		a := leerRegistroIR(regs, ins, ins.Rn)
		carryEntrada := carryIR(regs)
		resultado = a + b + carryEntrada
		regs.R[ins.Rd] = resultado
		if ins.ActualizarFlags {
			actualizarAdicionCarryIR(regs, a, b, carryEntrada, resultado)
		}
		return
	}
	regs.R[ins.Rd] = resultado
	if ins.ActualizarFlags {
		actualizarLogicaIR(regs, resultado, carry)
	}
}
