// Package recompilador traduce un subconjunto de instrucciones A32 a un
// módulo WebAssembly ejecutable. Es la vía de D5: el intérprete sigue siendo
// el motor por defecto y esta ruta se activa sólo con evidencia de benchmark.
package recompilador

import (
	"fmt"

	"nucleo/cpu"
)

const (
	opLoop      = 0x03
	opIf        = 0x04
	opEnd       = 0x0B
	opBr        = 0x0C
	opBrIf      = 0x0D
	opReturn    = 0x0F
	opCall      = 0x10
	opGlobalGet = 0x23
	opGlobalSet = 0x24
	opI32Load   = 0x28
	opI32Store  = 0x36
	opI32Const  = 0x41
	opI32Eqz    = 0x45
	opI32Add    = 0x6A
	opI32Sub    = 0x6B
	opI32And    = 0x71
	opI32Or     = 0x72
	opI32Xor    = 0x73
	opI32Shl    = 0x74
	opI32ShrS   = 0x75
	opI32ShrU   = 0x76
	opI32Not    = 0x67
)

// Los registros r0..r7 y la bandera Z son globales de wasm (índices 0..8): los
// locales de wasm son por función y una llamada BL comparte registros entre
// funciones.
const (
	globalBanderaZ = 8
	maxRegistro    = 7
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

// recompilableRegistro acota los registros con global propio (r0..r7).
func recompilableRegistro(r uint8) error {
	if r > maxRegistro {
		return fmt.Errorf("registro R%d fuera del subconjunto (r0..r7)", r)
	}
	return nil
}

// CompilarA32 genera un módulo WASM con una función `run` sin argumentos y
// una memoria exportada. Los registros A32 r0..r7 y la bandera Z son globales
// i32 compartidos; cada rutina (la principal y las alcanzadas por BL) es una
// función wasm. Soporta bucles hacia atrás, una rama condicional hacia
// adelante por rutina y llamadas BL directas, además de
// MOV/MVN/ADD/SUB/lógicas/CMP/LDR/STR.
func CompilarA32(palabras []uint32) ([]byte, error) {
	dec := &cpu.Decodificador{}
	instrs := make([]cpu.Instruccion, len(palabras))
	for k, palabra := range palabras {
		instr := dec.Decodificar(palabra)
		if !instr.Valida {
			return nil, fmt.Errorf("instrucción 0x%08X: %s", palabra, instr.Motivo)
		}
		instrs[k] = instr
	}

	// Descubrimiento de rutinas: la principal en 0 y cada destino de BL.
	type rutina struct {
		inicio, fin int
	}
	rutinas := []rutina{{inicio: 0}}
	indiceDe := map[int]uint32{0: 0}
	for k := range instrs {
		if instrs[k].Operacion != cpu.OperacionBL {
			continue
		}
		destino := k + 2 + int(instrs[k].Desplazamiento)/4
		if destino < 0 || destino >= len(instrs) {
			return nil, fmt.Errorf("BL a 0x%X fuera del programa", destino)
		}
		if _, ok := indiceDe[destino]; !ok {
			indiceDe[destino] = uint32(len(rutinas))
			rutinas = append(rutinas, rutina{inicio: destino})
		}
	}
	for fi := range rutinas {
		r := &rutinas[fi]
		fin := len(instrs)
		for k := r.inicio; k < len(instrs); k++ {
			if k > r.inicio {
				if _, esInicio := indiceDe[k]; esInicio {
					fin = k
					break
				}
			}
			if instrs[k].Operacion == cpu.OperacionBX && instrs[k].Rm == 14 {
				fin = k + 1
				break
			}
		}
		r.fin = fin
	}
	for a := 0; a < len(rutinas); a++ {
		for b := a + 1; b < len(rutinas); b++ {
			if rutinas[a].inicio < rutinas[b].fin && rutinas[b].inicio < rutinas[a].fin {
				return nil, fmt.Errorf("rutinas solapadas (0x%X..0x%X y 0x%X..0x%X)",
					rutinas[a].inicio, rutinas[a].fin, rutinas[b].inicio, rutinas[b].fin)
			}
		}
	}
	rutinaDe := func(k int) int {
		for fi := range rutinas {
			if k >= rutinas[fi].inicio && k < rutinas[fi].fin {
				return fi
			}
		}
		return -1
	}

	// Estructura de control por rutina: un bucle hacia atrás y una rama
	// condicional hacia adelante como máximo, ambos dentro de la misma rutina.
	bucleIni, bucleFin := -1, -1
	ramaIni, ramaFin := -1, -1
	for k := range instrs {
		instr := &instrs[k]
		if instr.Operacion != cpu.OperacionB {
			continue
		}
		destino := k + 2 + int(instr.Desplazamiento)/4
		if destino > k {
			if instr.Condicion == 0xE {
				return nil, fmt.Errorf("B hacia adelante no soportada")
			}
			if ramaIni != -1 {
				return nil, fmt.Errorf("más de una rama hacia adelante no soportada")
			}
			ramaIni, ramaFin = k, destino
		} else {
			if bucleIni != -1 {
				return nil, fmt.Errorf("más de un bucle no soportado")
			}
			bucleIni, bucleFin = destino, k
		}
	}
	if bucleIni != -1 && rutinaDe(bucleIni) != rutinaDe(bucleFin) {
		return nil, fmt.Errorf("el bucle cruza rutinas")
	}
	if ramaIni != -1 && rutinaDe(ramaIni) != rutinaDe(ramaFin) {
		return nil, fmt.Errorf("la rama cruza rutinas")
	}

	// Cuerpos: uno por rutina.
	cuerpos := make([][]byte, len(rutinas))
	for fi := range rutinas {
		r := rutinas[fi]
		var codigo []byte
		codigo = append(codigo, 0x00) // sin locales: registros en globals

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
				codigo = append(codigo, opGlobalGet, instr.Rm)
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
				codigo = append(codigo, opGlobalSet, instr.Rd)
			case cpu.OperacionADD, cpu.OperacionSUB:
				if err := recompilableRegistro(instr.Rd); err != nil {
					return err
				}
				if err := recompilableRegistro(instr.Rn); err != nil {
					return err
				}
				codigo = append(codigo, opGlobalGet, instr.Rn)
				if err := fuente(); err != nil {
					return err
				}
				if instr.Operacion == cpu.OperacionADD {
					codigo = append(codigo, opI32Add)
				} else {
					codigo = append(codigo, opI32Sub)
				}
				codigo = append(codigo, opGlobalSet, instr.Rd)
				if instr.ActualizarFlags {
					// Sólo se modela Z: basta para BEQ/BNE.
					codigo = append(codigo, opGlobalGet, instr.Rd, opI32Eqz, opGlobalSet, globalBanderaZ)
				}
			case cpu.OperacionCMP:
				if err := recompilableRegistro(instr.Rn); err != nil {
					return err
				}
				codigo = append(codigo, opGlobalGet, instr.Rn)
				if err := fuente(); err != nil {
					return err
				}
				codigo = append(codigo, opI32Sub, opI32Eqz, opGlobalSet, globalBanderaZ)
			case cpu.OperacionAND, cpu.OperacionORR, cpu.OperacionEOR, cpu.OperacionBIC:
				if err := recompilableRegistro(instr.Rd); err != nil {
					return err
				}
				if err := recompilableRegistro(instr.Rn); err != nil {
					return err
				}
				codigo = append(codigo, opGlobalGet, instr.Rn)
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
				codigo = append(codigo, opGlobalSet, instr.Rd)
			case cpu.OperacionMVN:
				if err := recompilableRegistro(instr.Rm); err != nil {
					return err
				}
				if err := recompilableRegistro(instr.Rd); err != nil {
					return err
				}
				codigo = append(codigo, opGlobalGet, instr.Rm, opI32Not, opGlobalSet, instr.Rd)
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
				codigo = append(codigo, opGlobalGet, instr.Rn, opI32Load, 0x02)
				codigo = append(codigo, uleb(uint32(instr.Desplazamiento))...)
				codigo = append(codigo, opGlobalSet, instr.Rd)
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
				codigo = append(codigo, opGlobalGet, instr.Rn, opGlobalGet, instr.Rd, opI32Store, 0x02)
				codigo = append(codigo, uleb(uint32(instr.Desplazamiento))...)
			case cpu.OperacionBL:
				destino := indice + 2 + int(instr.Desplazamiento)/4
				ind, ok := indiceDe[destino]
				if !ok {
					return fmt.Errorf("BL a 0x%X sin rutina", destino)
				}
				codigo = append(codigo, opCall)
				codigo = append(codigo, uleb(ind)...)
			case cpu.OperacionBX:
				if instr.Rm != 14 {
					return fmt.Errorf("BX distinto de LR no soportado")
				}
				codigo = append(codigo, opReturn)
			case cpu.OperacionB:
				if indice != bucleFin {
					return fmt.Errorf("rama no soportada")
				}
				switch instr.Condicion {
				case 0xE: // B
					codigo = append(codigo, opBr, 0x00)
				case 0x0: // BEQ
					codigo = append(codigo, opGlobalGet, globalBanderaZ, opBrIf, 0x00)
				case 0x1: // BNE
					codigo = append(codigo, opGlobalGet, globalBanderaZ, opI32Eqz, opBrIf, 0x00)
				default:
					return fmt.Errorf("condición 0x%X no soportada", instr.Condicion)
				}
			default:
				return fmt.Errorf("operación %d no recompilable", instr.Operacion)
			}
			return nil
		}

		var emitirRango func(desde, hasta int) error
		emitirRango = func(desde, hasta int) error {
			for k := desde; k < hasta; k++ {
				if k == ramaIni {
					// if (!cond) { cuerpo } end: la rama original salta el
					// cuerpo cuando su condición se cumple.
					switch instrs[k].Condicion {
					case 0x0: // BEQ: cuerpo si Z == 0
						codigo = append(codigo, opGlobalGet, globalBanderaZ, opI32Eqz)
					case 0x1: // BNE: cuerpo si Z != 0
						codigo = append(codigo, opGlobalGet, globalBanderaZ)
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

		if bucleIni == -1 || rutinaDe(bucleIni) != fi {
			if err := emitirRango(r.inicio, r.fin); err != nil {
				return nil, err
			}
		} else {
			if err := emitirRango(r.inicio, bucleIni); err != nil {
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
			if err := emitirRango(bucleFin+1, r.fin); err != nil {
				return nil, err
			}
		}
		codigo = append(codigo, opEnd)
		cuerpos[fi] = codigo
	}

	modulo := []byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}
	modulo = append(modulo, seccion(1, []byte{0x01, 0x60, 0x00, 0x00})...)
	tipos := uleb(uint32(len(rutinas)))
	for range rutinas {
		tipos = append(tipos, 0x00)
	}
	modulo = append(modulo, seccion(3, tipos)...)
	modulo = append(modulo, seccion(5, []byte{0x01, 0x00, 0x01})...)
	// Nueve globales i32 mutables (r0..r7 y Z), inicializadas a cero.
	globales := []byte{0x09}
	for k := 0; k < 9; k++ {
		globales = append(globales, 0x7F, 0x01, 0x41, 0x00, 0x0B)
	}
	modulo = append(modulo, seccion(6, globales)...)

	var exportaciones []byte
	exportaciones = append(exportaciones, uleb(2)...)
	exportaciones = append(exportaciones, nombre("run")...)
	exportaciones = append(exportaciones, 0x00, 0x00) // función 0 (principal)
	exportaciones = append(exportaciones, nombre("memory")...)
	exportaciones = append(exportaciones, 0x02, 0x00) // memoria 0
	modulo = append(modulo, seccion(7, exportaciones)...)

	var codigosSeccion []byte
	codigosSeccion = append(codigosSeccion, uleb(uint32(len(cuerpos)))...)
	for _, cuerpo := range cuerpos {
		codigosSeccion = append(codigosSeccion, uleb(uint32(len(cuerpo)))...)
		codigosSeccion = append(codigosSeccion, cuerpo...)
	}
	modulo = append(modulo, seccion(10, codigosSeccion)...)
	return modulo, nil
}
