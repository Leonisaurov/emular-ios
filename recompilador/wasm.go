// Package recompilador traduce un subconjunto de instrucciones A32 a un
// módulo WebAssembly ejecutable. Es la vía de D5: el intérprete sigue siendo
// el motor por defecto y esta ruta se activa sólo con evidencia de benchmark.
package recompilador

import (
	"fmt"

	"nucleo/cpu"
)

const (
	opLocalGet  = 0x20
	opLocalSet  = 0x21
	opI32Const  = 0x41
	opI32Add    = 0x6A
	opI32Sub    = 0x6B
	opI32Shl    = 0x74
	opI32ShrU   = 0x76
	opI32ShrS   = 0x75
	opI32Store  = 0x36
	opI32And    = 0x71
	opI32Or     = 0x72
	opI32Xor    = 0x73
	opI32Not    = 0x67
	opEnd       = 0x0B
)

func uleb(valor uint32) []byte {
	var salida []byte
	for {
		b := byte(valor & 0x7F)
		valor >>= 7
		if valor != 0 {
			b |= 0x80
		}
		salida = append(salida, b)
		if valor == 0 {
			return salida
		}
	}
}

func sleb(valor int32) []byte {
	var salida []byte
	for {
		b := byte(valor & 0x7F)
		valor >>= 7
		mas := (valor != 0 && b&0x40 == 0) || (valor == -1 && b&0x40 != 0)
		if mas {
			b |= 0x80
		}
		salida = append(salida, b)
		if !mas {
			return salida
		}
	}
}

func seccion(id byte, payload []byte) []byte {
	salida := []byte{id}
	salida = append(salida, uleb(uint32(len(payload)))...)
	return append(salida, payload...)
}

func nombre(texto string) []byte {
	salida := uleb(uint32(len(texto)))
	return append(salida, texto...)
}

// CompilarA32 genera un módulo WASM con una función `run` sin argumentos y
// una memoria exportada. Los registros A32 se mapean a locales i32 r0..r7.
func CompilarA32(palabras []uint32) ([]byte, error) {
	var codigo []byte
	// Cuatro locales i32 (r0..r3) tras los cuales se inicializan a cero.
	codigo = append(codigo, 0x01, 0x04, 0x7F)

	dec := &cpu.Decodificador{}
	for _, palabra := range palabras {
		instr := dec.Decodificar(palabra)
		if !instr.Valida {
			return nil, fmt.Errorf("instrucción 0x%08X: %s", palabra, instr.Motivo)
		}
		switch instr.Operacion {
		case cpu.OperacionMOV:
			if instr.Tipo == cpu.OperandoInmediato {
				codigo = append(codigo, opI32Const)
				codigo = append(codigo, sleb(int32(instr.Inmediato))...)
			} else {
				if instr.Rm > 3 {
					return nil, fmt.Errorf("registro R%d fuera del subconjunto", instr.Rm)
				}
				codigo = append(codigo, opLocalGet, instr.Rm)
				if instr.Tipo == cpu.OperandoRegistroDesplazado && instr.Inmediato != 0 {
					codigo = append(codigo, opI32Const)
					codigo = append(codigo, sleb(int32(instr.Inmediato))...)
					switch instr.Turno {
					case cpu.DesplazamientoLSL:
						codigo = append(codigo, opI32Shl)
					case cpu.DesplazamientoLSR:
						codigo = append(codigo, opI32ShrU)
					case cpu.DesplazamientoASR:
						codigo = append(codigo, opI32ShrS)
					default:
						return nil, fmt.Errorf("rotación ROR no soportada en la recompilación")
					}
				}
			}
			codigo = append(codigo, opLocalSet, instr.Rd)
		case cpu.OperacionADD, cpu.OperacionSUB:
			if instr.Rn > 3 || instr.Rd > 3 {
				return nil, fmt.Errorf("sólo r0..r3 son recompilables")
			}
			codigo = append(codigo, opLocalGet, instr.Rn)
			if instr.Tipo == cpu.OperandoInmediato {
				codigo = append(codigo, opI32Const)
				codigo = append(codigo, sleb(int32(instr.Inmediato))...)
			} else {
				if instr.Rm > 3 {
					return nil, fmt.Errorf("registro R%d fuera del subconjunto", instr.Rm)
				}
				codigo = append(codigo, opLocalGet, instr.Rm)
			}
			if instr.Operacion == cpu.OperacionADD {
				codigo = append(codigo, opI32Add)
			} else {
				codigo = append(codigo, opI32Sub)
			}
			codigo = append(codigo, opLocalSet, instr.Rd)
		case cpu.OperacionAND, cpu.OperacionORR, cpu.OperacionEOR, cpu.OperacionBIC:
			if instr.Rn > 3 || instr.Rd > 3 {
				return nil, fmt.Errorf("sólo r0..r3 son recompilables")
			}
			codigo = append(codigo, opLocalGet, instr.Rn)
			if instr.Tipo == cpu.OperandoInmediato {
				codigo = append(codigo, opI32Const)
				codigo = append(codigo, sleb(int32(instr.Inmediato))...)
			} else {
				if instr.Rm > 3 {
					return nil, fmt.Errorf("registro R%d fuera del subconjunto", instr.Rm)
				}
				codigo = append(codigo, opLocalGet, instr.Rm)
			}
			if instr.Operacion == cpu.OperacionBIC {
				codigo = append(codigo, opI32Not, opI32And)
			} else {
				switch instr.Operacion {
				case cpu.OperacionAND:
					codigo = append(codigo, opI32And)
				case cpu.OperacionORR:
					codigo = append(codigo, opI32Or)
				case cpu.OperacionEOR:
					codigo = append(codigo, opI32Xor)
				}
			}
			codigo = append(codigo, opLocalSet, instr.Rd)
		case cpu.OperacionMVN:
			if instr.Rm > 3 || instr.Rd > 3 {
				return nil, fmt.Errorf("sólo r0..r3 son recompilables")
			}
			codigo = append(codigo, opLocalGet, instr.Rm, opI32Not, opLocalSet, instr.Rd)
		case cpu.OperacionSTR:
			if instr.Rn > 3 || instr.Rd > 3 {
				return nil, fmt.Errorf("sólo r0..r3 son recompilables")
			}
			codigo = append(codigo, opLocalGet, instr.Rn, opI32Const)
			codigo = append(codigo, sleb(instr.Desplazamiento)...)
			codigo = append(codigo, opI32Add, opLocalGet, instr.Rd, opI32Store, 0x02, 0x00)
		default:
			return nil, fmt.Errorf("operación %d no recompilable", instr.Operacion)
		}
	}
	codigo = append(codigo, opEnd)

	cuerpo := uleb(uint32(len(codigo)))
	cuerpo = append(cuerpo, codigo...)

	modulo := []byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}
	modulo = append(modulo, seccion(1, []byte{0x01, 0x60, 0x00, 0x00})...)
	modulo = append(modulo, seccion(3, []byte{0x01, 0x00})...)
	modulo = append(modulo, seccion(5, []byte{0x01, 0x00, 0x01})...)

	var exportaciones []byte
	exportaciones = append(exportaciones, uleb(2)...)
	exportaciones = append(exportaciones, nombre("run")...)
	exportaciones = append(exportaciones, 0x00, 0x00) // función 0
	exportaciones = append(exportaciones, nombre("memory")...)
	exportaciones = append(exportaciones, 0x02, 0x00) // memoria 0
	modulo = append(modulo, seccion(7, exportaciones)...)

	var codigosSeccion []byte
	codigosSeccion = append(codigosSeccion, 0x01) // un cuerpo
	codigosSeccion = append(codigosSeccion, cuerpo...)
	modulo = append(modulo, seccion(10, codigosSeccion)...)
	return modulo, nil
}
