// Package recompilador traduce un subconjunto de instrucciones A32 a un
// módulo WebAssembly ejecutable. Es la vía de D5: el intérprete sigue siendo
// el motor por defecto y esta ruta se activa sólo con evidencia de benchmark.
package recompilador

import (
	"fmt"

	"nucleo/cpu"
)

const (
	opLoop     = 0x03
	opIf       = 0x04
	opLocalGet = 0x20
	opLocalSet = 0x21
	opI32Load  = 0x28
	opI32Store = 0x36
	opI32Const = 0x41
	opI32Eqz   = 0x45
	opI32Add   = 0x6A
	opI32Sub   = 0x6B
	opI32Shl   = 0x74
	opI32ShrU  = 0x76
	opI32ShrS  = 0x75
	opI32And   = 0x71
	opI32Or    = 0x72
	opI32Xor   = 0x73
	opI32Not   = 0x67
	opBrIf     = 0x0D
	opBr       = 0x0C
	opEnd      = 0x0B
)

// localBanderaZ es el local i32 que guarda la bandera Z (las ramas
// condicionales soportadas son BEQ/BNE). r0..r7 ocupan los locales 0..7.
const localBanderaZ = 8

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
		// Se continúa salvo que el último byte ya represente el valor con su
		// signo: cero con bit 6 a 0 o -1 con bit 6 a 1.
		mas := !((valor == 0 && b&0x40 == 0) || (valor == -1 && b&0x40 != 0))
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

// recompilableRegistro acota los registros con local i32 propio (r0..r7).
func recompilableRegistro(r uint8) error {
	if r > 7 {
		return fmt.Errorf("registro R%d fuera del subconjunto (r0..r7)", r)
	}
	return nil
}

// CompilarA32 genera un módulo WASM con una función `run` sin argumentos y
// una memoria exportada. Los registros A32 r0..r7 se mapean a locales i32 y la
// bandera Z a otro local. Soporta un único bucle hacia atrás (B/BEQ/BNE) y una
// única rama condicional hacia adelante (if sin else), además de
// MOV/MVN/ADD/SUB/lógicas/CMP/LDR/STR.
func CompilarA32(palabras []uint32) ([]byte, error) {
	dec := &cpu.Decodificador{}
	instrs := make([]cpu.Instruccion, len(palabras))
	bucleIni, bucleFin := -1, -1
	ramaIni, ramaFin := -1, -1
	for k, palabra := range palabras {
		instr := dec.Decodificar(palabra)
		if !instr.Valida {
			return nil, fmt.Errorf("instrucción 0x%08X: %s", palabra, instr.Motivo)
		}
		instrs[k] = instr
		if instr.Operacion == cpu.OperacionB {
			// En A32 el destino es PC+8+Desplazamiento: índice k+2+d/4.
			destino := k + 2 + int(instr.Desplazamiento)/4
			if destino > k {
				if instr.Condicion == 0xE {
					return nil, fmt.Errorf("B hacia adelante no soportada")
				}
				if ramaIni != -1 {
					return nil, fmt.Errorf("más de una rama hacia adelante no soportada")
				}
				ramaIni, ramaFin = k, destino
				continue
			}
			if bucleIni != -1 {
				return nil, fmt.Errorf("más de un bucle no soportado")
			}
			bucleIni, bucleFin = destino, k
		}
	}
	// El if se emite dentro de un único tramo (antes del bucle, en el cuerpo o
	// después); cruzar un límite exigiría estructurar bloques anidados.
	if ramaIni != -1 && bucleIni != -1 {
		enPre := ramaFin <= bucleIni
		enCuerpo := ramaIni >= bucleIni && ramaFin <= bucleFin
		enPost := ramaIni > bucleFin
		if !enPre && !enCuerpo && !enPost {
			return nil, fmt.Errorf("la rama cruza el límite del bucle")
		}
	}

	var codigo []byte
	// Nueve locales i32 (r0..r7 y la bandera Z) tras los cuales se inicializan
	// a cero.
	codigo = append(codigo, 0x01, 0x09, 0x7F)

	emitir := func(instr *cpu.Instruccion, indice int) error {
		if instr.Condicion != 0xE && instr.Operacion != cpu.OperacionB {
			return fmt.Errorf("ejecución condicional (cond 0x%X) no soportada", instr.Condicion)
		}
		fuente := func() error {
			if instr.Tipo == cpu.OperandoInmediato {
				codigo = append(codigo, opI32Const)
				codigo = append(codigo, sleb(int32(instr.Inmediato))...)
				return nil
			}
			if err := recompilableRegistro(instr.Rm); err != nil {
				return err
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
					return fmt.Errorf("rotación ROR no soportada en la recompilación")
				}
			}
			return nil
		}
		switch instr.Operacion {
		case cpu.OperacionMOV:
			if err := recompilableRegistro(instr.Rd); err != nil {
				return err
			}
			if err := fuente(); err != nil {
				return err
			}
			codigo = append(codigo, opLocalSet, instr.Rd)
		case cpu.OperacionADD, cpu.OperacionSUB:
			if err := recompilableRegistro(instr.Rd); err != nil {
				return err
			}
			if err := recompilableRegistro(instr.Rn); err != nil {
				return err
			}
			codigo = append(codigo, opLocalGet, instr.Rn)
			if err := fuente(); err != nil {
				return err
			}
			if instr.Operacion == cpu.OperacionADD {
				codigo = append(codigo, opI32Add)
			} else {
				codigo = append(codigo, opI32Sub)
			}
			codigo = append(codigo, opLocalSet, instr.Rd)
			if instr.ActualizarFlags {
				// Sólo se modela Z: basta para BEQ/BNE.
				codigo = append(codigo, opLocalGet, instr.Rd, opI32Eqz, opLocalSet, localBanderaZ)
			}
		case cpu.OperacionCMP:
			if err := recompilableRegistro(instr.Rn); err != nil {
				return err
			}
			codigo = append(codigo, opLocalGet, instr.Rn)
			if err := fuente(); err != nil {
				return err
			}
			codigo = append(codigo, opI32Sub, opI32Eqz, opLocalSet, localBanderaZ)
		case cpu.OperacionAND, cpu.OperacionORR, cpu.OperacionEOR, cpu.OperacionBIC:
			if err := recompilableRegistro(instr.Rd); err != nil {
				return err
			}
			if err := recompilableRegistro(instr.Rn); err != nil {
				return err
			}
			codigo = append(codigo, opLocalGet, instr.Rn)
			if err := fuente(); err != nil {
				return err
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
			if err := recompilableRegistro(instr.Rm); err != nil {
				return err
			}
			if err := recompilableRegistro(instr.Rd); err != nil {
				return err
			}
			codigo = append(codigo, opLocalGet, instr.Rm, opI32Not, opLocalSet, instr.Rd)
		case cpu.OperacionLDR:
			if instr.EscribirBase || instr.PostIndexado || instr.PorRegistro || instr.OffsetRegistro {
				return fmt.Errorf("forma de LDR no soportada")
			}
			if err := recompilableRegistro(instr.Rd); err != nil {
				return err
			}
			if err := recompilableRegistro(instr.Rn); err != nil {
				return err
			}
			codigo = append(codigo, opLocalGet, instr.Rn, opI32Load, 0x02)
			codigo = append(codigo, uleb(uint32(instr.Desplazamiento))...)
			codigo = append(codigo, opLocalSet, instr.Rd)
		case cpu.OperacionSTR:
			if instr.EscribirBase || instr.PostIndexado || instr.PorRegistro || instr.OffsetRegistro {
				return fmt.Errorf("forma de STR no soportada")
			}
			if err := recompilableRegistro(instr.Rd); err != nil {
				return err
			}
			if err := recompilableRegistro(instr.Rn); err != nil {
				return err
			}
			codigo = append(codigo, opLocalGet, instr.Rn, opLocalGet, instr.Rd, opI32Store, 0x02)
			codigo = append(codigo, uleb(uint32(instr.Desplazamiento))...)
		case cpu.OperacionB:
			if indice != bucleFin {
				return fmt.Errorf("rama no soportada")
			}
			switch instr.Condicion {
			case 0xE: // B
				codigo = append(codigo, opBr, 0x00)
			case 0x0: // BEQ
				codigo = append(codigo, opLocalGet, localBanderaZ, opBrIf, 0x00)
			case 0x1: // BNE
				codigo = append(codigo, opLocalGet, localBanderaZ, opI32Eqz, opBrIf, 0x00)
			default:
				return fmt.Errorf("condición 0x%X no soportada", instr.Condicion)
			}
		default:
			return fmt.Errorf("operación %d no recompilable", instr.Operacion)
		}
		return nil
	}

	fin := len(instrs)
	var emitirRango func(desde, hasta int) error
	emitirRango = func(desde, hasta int) error {
		for k := desde; k < hasta; k++ {
			if k == ramaIni {
				// if (!cond) { cuerpo } end: la rama original salta el cuerpo
				// cuando su condición se cumple.
				switch instrs[k].Condicion {
				case 0x0: // BEQ: cuerpo si Z == 0
					codigo = append(codigo, opLocalGet, localBanderaZ, opI32Eqz)
				case 0x1: // BNE: cuerpo si Z != 0
					codigo = append(codigo, opLocalGet, localBanderaZ)
				default:
					return fmt.Errorf("condición 0x%X no soportada", instrs[k].Condicion)
				}
				codigo = append(codigo, opIf, 0x40)
				if err := emitirRango(k+1, ramaFin); err != nil {
					return err
				}
				codigo = append(codigo, opEnd)
				k = ramaFin - 1
				continue
			}
			if err := emitir(&instrs[k], k); err != nil {
				return err
			}
		}
		return nil
	}

	if bucleIni == -1 {
		if err := emitirRango(0, fin); err != nil {
			return nil, err
		}
	} else {
		if err := emitirRango(0, bucleIni); err != nil {
			return nil, err
		}
		codigo = append(codigo, opLoop, 0x40) // loop vacío (sin resultados)
		if err := emitirRango(bucleIni, bucleFin); err != nil {
			return nil, err
		}
		if err := emitir(&instrs[bucleFin], bucleFin); err != nil {
			return nil, err
		}
		codigo = append(codigo, opEnd)
		if err := emitirRango(bucleFin+1, fin); err != nil {
			return nil, err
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
