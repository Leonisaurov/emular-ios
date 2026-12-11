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
	opI32Eq     = 0x46
	opI32Ne     = 0x47
	opI32LtU    = 0x49
	opI32GeU    = 0x4F
	opI32Add    = 0x6A
	opI32Sub    = 0x6B
	opI32And    = 0x71
	opI32Or     = 0x72
	opI32Xor    = 0x73
	opI32Shl    = 0x74
	opI32ShrS   = 0x75
	opI32ShrU   = 0x76
	// Sin opI32Not: WASM no tiene i32.not (0x67 es i32.clz, el bug vivo
	// corregido en A24-condición; usar negarWasm con xor contra -1).
)

// negarWasm emite ~x como x ^ -1 (constante sleb de un byte 0x7F),
// estilo constEmisor del emisor nuevo sin cambiar la estructura pública.
func negarWasm(codigo []byte) []byte {
	return append(codigo, opI32Const, 0x7F, opI32Xor)
}

// Los registros r0..r7 y las banderas N/Z/C/V más un temporal son globales de
// wasm (índices 0..12): los locales de wasm son por función y una llamada BL
// comparte registros entre funciones.
const (
	globalZ     = 8
	globalN     = 9
	globalC     = 10
	globalV     = 11
	globalTemp  = 12
	globalTemp2 = 13
	maxRegistro = 7
)

// Marco de intercambio con el intérprete Go en la frontera SVC: registros,
// banderas, PC, motivo y número de servicio en memoria lineal compartida.
const (
	marcoBase   = 0x1000
	marcoPC     = 0x30
	marcoMotivo = 0x34
	marcoSVC    = 0x38
	marcoCPSR   = 0x3C
	marcoThumb  = 0x40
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
// una memoria exportada para un programa A32.
func CompilarA32(palabras []uint32) ([]byte, error) {
	dec := &cpu.Decodificador{}
	instrs := make([]cpu.Instruccion, len(palabras))
	dirs := make([]uint32, len(palabras))
	for k, palabra := range palabras {
		instr := dec.Decodificar(palabra)
		if !instr.Valida {
			return nil, fmt.Errorf("instrucción 0x%08X: %s", palabra, instr.Motivo)
		}
		instrs[k] = instr
		dirs[k] = uint32(k) * 4
	}
	return compilar(instrs, dirs, false)
}

// CompilarThumb genera un módulo WASM para una secuencia de medias palabras
// Thumb (16 o 32 bits). Las instrucciones bajo un bloque IT se compilan como
// `if` con su condición estática (el patrón del IT se conoce al compilar) y
// sólo la última del bloque actualiza banderas, como hace el intérprete.
func CompilarThumb(medias []uint16) ([]byte, error) {
	dec := &cpu.Decodificador{Thumb: true}
	var instrs []cpu.Instruccion
	var dirs []uint32
	dir := uint32(0)
	var itEstado uint8
	for k := 0; k < len(medias); {
		primera := medias[k]
		palabra := uint32(primera)
		tam := uint32(2)
		if cpu.EsThumb32(primera) {
			if k+1 >= len(medias) {
				return nil, fmt.Errorf("instrucción Thumb-2 truncada en 0x%X", dir)
			}
			palabra |= uint32(medias[k+1]) << 16
			tam = 4
		}
		if primera&0xFF00 == 0xBF00 && primera&0xF != 0 {
			if itEstado != 0 {
				return nil, fmt.Errorf("IT anidado no soportado (0x%X)", dir)
			}
			// IT: el patrón fija la condición de las siguientes instrucciones.
			itEstado = uint8(primera&0xF) | uint8((primera>>4)&0xF)<<4
			dir += tam
			k += int(tam / 2)
			continue
		}
		instr := dec.Decodificar(palabra)
		if !instr.Valida {
			return nil, fmt.Errorf("instrucción 0x%08X en 0x%X: %s", palabra, dir, instr.Motivo)
		}
		if itEstado != 0 {
			if instr.Operacion == cpu.OperacionB || instr.Operacion == cpu.OperacionBL || instr.Operacion == cpu.OperacionBX {
				return nil, fmt.Errorf("rama bajo IT no soportada (0x%X)", dir)
			}
			instr.Condicion = itEstado >> 4
			// Igual que el intérprete: en instrucciones intermedias del bloque
			// no se actualizan banderas salvo en comparaciones y pruebas.
			if itEstado&0x7 != 0 && instr.ActualizarFlags {
				switch instr.Operacion {
				case cpu.OperacionCMP, cpu.OperacionCMN, cpu.OperacionTST, cpu.OperacionTEQ:
				default:
					instr.ActualizarFlags = false
				}
			}
			itEstado = avanzarIT(itEstado)
		}
		instrs = append(instrs, instr)
		dirs = append(dirs, dir)
		dir += tam
		k += int(tam / 2)
	}
	return compilar(instrs, dirs, true)
}

// avanzarIT pasa al siguiente estado de un bloque IT (0 cuando se agota).
func avanzarIT(estado uint8) uint8 {
	if estado&0x7 == 0 {
		return 0
	}
	return (estado & 0xE0) | (estado << 1 & 0x1F)
}

// compilar traduce la secuencia ya decodificada. thumb decide el tamaño del PC
// implícito (4 en Thumb, 8 en A32) para resolver destinos de rama.
func compilar(instrs []cpu.Instruccion, dirs []uint32, thumb bool) ([]byte, error) {
	pcExtra := uint32(8)
	if thumb {
		pcExtra = 4
	}
	dirAIndice := make(map[uint32]int, len(dirs))
	for k, d := range dirs {
		dirAIndice[d] = k
	}
	indiceDeDir := func(d uint32) (int, bool) {
		k, ok := dirAIndice[d]
		return k, ok
	}

	// Descubrimiento de rutinas: la principal en 0, cada destino de BL y la
	// instrucción siguiente a un SVC (frontera HLE: el bloque devuelve el
	// control a Go y luego se reanuda en otra función).
	type rutina struct {
		inicio, fin int
	}
	rutinas := []rutina{{inicio: 0}}
	rutinaEn := map[int]uint32{0: 0}
	anadirRutina := func(destino int) {
		if _, ok := rutinaEn[destino]; !ok {
			rutinaEn[destino] = uint32(len(rutinas))
			rutinas = append(rutinas, rutina{inicio: destino})
		}
	}
	for k := range instrs {
		if instrs[k].Operacion == cpu.OperacionBL {
			dirDestino := dirs[k] + pcExtra + uint32(instrs[k].Desplazamiento)
			destino, ok := indiceDeDir(dirDestino)
			if !ok {
				return nil, fmt.Errorf("BL a 0x%X sin instrucción", dirDestino)
			}
			anadirRutina(destino)
		}
		if instrs[k].Operacion == cpu.OperacionSVC && k+1 < len(instrs) {
			anadirRutina(k + 1)
		}
	}
	for fi := range rutinas {
		r := &rutinas[fi]
		fin := len(instrs)
		for k := r.inicio; k < len(instrs); k++ {
			if k > r.inicio {
				if _, esInicio := rutinaEn[k]; esInicio {
					fin = k
					break
				}
			}
			if instrs[k].Operacion == cpu.OperacionBX && instrs[k].Rm == 14 {
				fin = k + 1
				break
			}
			if instrs[k].Operacion == cpu.OperacionSVC {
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
		destino, ok := indiceDeDir(dirs[k] + pcExtra + uint32(instr.Desplazamiento))
		if !ok {
			return nil, fmt.Errorf("rama a 0x%X sin instrucción", dirs[k]+pcExtra+uint32(instr.Desplazamiento))
		}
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
		codigo = append(codigo, 0x00) // sin locales: registros y banderas en globals

		fuente := func(instr *cpu.Instruccion) error {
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
		// guardarNZ deja Z y N del valor del global dado.
		guardarNZ := func(reg uint8) {
			codigo = append(codigo, opGlobalGet, reg, opI32Eqz, opGlobalSet, globalZ)
			codigo = append(codigo, opGlobalGet, reg, opI32Const, 0x1F, opI32ShrU, opGlobalSet, globalN)
		}
		// emitirCondicion deja en la pila 1 si se cumple el código ARM.
		emitirCondicion := func(cond uint8) error {
			switch cond {
			case 0x0: // EQ
				codigo = append(codigo, opGlobalGet, globalZ)
			case 0x1: // NE
				codigo = append(codigo, opGlobalGet, globalZ, opI32Eqz)
			case 0x2: // CS/HS
				codigo = append(codigo, opGlobalGet, globalC)
			case 0x3: // CC/LO
				codigo = append(codigo, opGlobalGet, globalC, opI32Eqz)
			case 0x4: // MI
				codigo = append(codigo, opGlobalGet, globalN)
			case 0x5: // PL
				codigo = append(codigo, opGlobalGet, globalN, opI32Eqz)
			case 0x6: // VS
				codigo = append(codigo, opGlobalGet, globalV)
			case 0x7: // VC
				codigo = append(codigo, opGlobalGet, globalV, opI32Eqz)
			case 0x8: // HI
				codigo = append(codigo, opGlobalGet, globalC, opGlobalGet, globalZ, opI32Eqz, opI32And)
			case 0x9: // LS
				codigo = append(codigo, opGlobalGet, globalC, opI32Eqz, opGlobalGet, globalZ, opI32Or)
			case 0xA: // GE
				codigo = append(codigo, opGlobalGet, globalN, opGlobalGet, globalV, opI32Eq)
			case 0xB: // LT
				codigo = append(codigo, opGlobalGet, globalN, opGlobalGet, globalV, opI32Ne)
			case 0xC: // GT
				codigo = append(codigo, opGlobalGet, globalZ, opI32Eqz,
					opGlobalGet, globalN, opGlobalGet, globalV, opI32Eq, opI32And)
			case 0xD: // LE
				codigo = append(codigo, opGlobalGet, globalZ,
					opGlobalGet, globalN, opGlobalGet, globalV, opI32Ne, opI32Or)
			case 0xE: // AL
				codigo = append(codigo, opI32Const, 0x01)
			default:
				return fmt.Errorf("condición 0x%X no soportada", cond)
			}
			return nil
		}

		emitir := func(instr *cpu.Instruccion, indice int) error {
			condicional := instr.Condicion != 0xE && instr.Operacion != cpu.OperacionB
			if condicional {
				// Instrucción bajo IT: se ejecuta sólo si su condición se cumple.
				if err := emitirCondicion(instr.Condicion); err != nil {
					return err
				}
				codigo = append(codigo, opIf, 0x40)
			}
			switch instr.Operacion {
			case cpu.OperacionMOV:
				if err := recompilableRegistro(instr.Rd); err != nil {
					return err
				}
				if err := fuente(instr); err != nil {
					return err
				}
				codigo = append(codigo, opGlobalSet, instr.Rd)
				if instr.ActualizarFlags {
					guardarNZ(instr.Rd)
				}
			case cpu.OperacionADD, cpu.OperacionSUB:
				if err := recompilableRegistro(instr.Rd); err != nil {
					return err
				}
				if err := recompilableRegistro(instr.Rn); err != nil {
					return err
				}
				// Se guarda el primer operando: con Rd == Rn la escritura del
				// resultado lo pisaría y C/V se calcularían con el valor nuevo.
				codigo = append(codigo, opGlobalGet, instr.Rn, opGlobalSet, globalTemp, opGlobalGet, globalTemp)
				if err := fuente(instr); err != nil {
					return err
				}
				if instr.Operacion == cpu.OperacionADD {
					codigo = append(codigo, opI32Add)
				} else {
					codigo = append(codigo, opI32Sub)
				}
				codigo = append(codigo, opGlobalSet, instr.Rd)
				if instr.ActualizarFlags {
					guardarNZ(instr.Rd)
					if instr.Operacion == cpu.OperacionADD {
						// C = resultado < a (acarreo sin signo).
						codigo = append(codigo, opGlobalGet, instr.Rd, opGlobalGet, globalTemp,
							opI32LtU, opGlobalSet, globalC)
						// V = ((a ^ res) & (b ^ res)) >> 31.
						codigo = append(codigo, opGlobalGet, globalTemp, opGlobalGet, instr.Rd, opI32Xor)
						if err := fuente(instr); err != nil {
							return err
						}
						codigo = append(codigo, opGlobalGet, instr.Rd, opI32Xor, opI32And,
							opI32Const, 0x1F, opI32ShrU, opGlobalSet, globalV)
					} else {
						// C = a >= b (sin préstamo).
						codigo = append(codigo, opGlobalGet, globalTemp)
						if err := fuente(instr); err != nil {
							return err
						}
						codigo = append(codigo, opI32GeU, opGlobalSet, globalC)
						// V = ((a ^ b) & (a ^ res)) >> 31.
						codigo = append(codigo, opGlobalGet, globalTemp)
						if err := fuente(instr); err != nil {
							return err
						}
						codigo = append(codigo, opI32Xor, opGlobalGet, globalTemp,
							opGlobalGet, instr.Rd, opI32Xor, opI32And,
							opI32Const, 0x1F, opI32ShrU, opGlobalSet, globalV)
					}
				}
			case cpu.OperacionCMP:
				if err := recompilableRegistro(instr.Rn); err != nil {
					return err
				}
				codigo = append(codigo, opGlobalGet, instr.Rn, opGlobalSet, globalTemp, opGlobalGet, globalTemp)
				if err := fuente(instr); err != nil {
					return err
				}
				codigo = append(codigo, opI32Sub, opGlobalSet, globalTemp2)
				guardarNZ(globalTemp2)
				// C = a >= b.
				codigo = append(codigo, opGlobalGet, globalTemp)
				if err := fuente(instr); err != nil {
					return err
				}
				codigo = append(codigo, opI32GeU, opGlobalSet, globalC)
				// V = ((a ^ b) & (a ^ res)) >> 31.
				codigo = append(codigo, opGlobalGet, globalTemp)
				if err := fuente(instr); err != nil {
					return err
				}
				codigo = append(codigo, opI32Xor, opGlobalGet, globalTemp,
					opGlobalGet, globalTemp2, opI32Xor, opI32And,
					opI32Const, 0x1F, opI32ShrU, opGlobalSet, globalV)
			case cpu.OperacionAND, cpu.OperacionORR, cpu.OperacionEOR, cpu.OperacionBIC:
				if err := recompilableRegistro(instr.Rd); err != nil {
					return err
				}
				if err := recompilableRegistro(instr.Rn); err != nil {
					return err
				}
				codigo = append(codigo, opGlobalGet, instr.Rn)
				if err := fuente(instr); err != nil {
					return err
				}
				if instr.Operacion == cpu.OperacionBIC {
					codigo = negarWasm(codigo)
					codigo = append(codigo, opI32And)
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
				if instr.ActualizarFlags {
					return fmt.Errorf("banderas de operaciones lógicas no soportadas")
				}
			case cpu.OperacionMVN:
				if err := recompilableRegistro(instr.Rm); err != nil {
					return err
				}
				if err := recompilableRegistro(instr.Rd); err != nil {
					return err
				}
				codigo = append(codigo, opGlobalGet, instr.Rm)
				codigo = negarWasm(codigo)
				codigo = append(codigo, opGlobalSet, instr.Rd)
				if instr.ActualizarFlags {
					guardarNZ(instr.Rd)
				}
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
				ind, ok := indiceDeDir(dirs[indice] + pcExtra + uint32(instr.Desplazamiento))
				if !ok {
					return fmt.Errorf("BL sin rutina destino")
				}
				codigo = append(codigo, opCall)
				codigo = append(codigo, uleb(rutinaEn[ind])...)
			case cpu.OperacionBX:
				if instr.Rm != 14 {
					return fmt.Errorf("BX distinto de LR no soportado")
				}
				codigo = append(codigo, opReturn)
			case cpu.OperacionB:
				if indice != bucleFin {
					return fmt.Errorf("rama no soportada")
				}
				if err := emitirCondicion(instr.Condicion); err != nil {
					return err
				}
				codigo = append(codigo, opBrIf, 0x00)
			case cpu.OperacionSVC:
				// Frontera HLE: se publica el estado en el marco de memoria
				// compartido y se vuelve a Go, que atiende el SVC y reanuda en
				// otra función (bloque siguiente).
				publicar := func(desp uint32, valor uint32) {
					codigo = append(codigo, opI32Const)
					codigo = append(codigo, sleb(int32(marcoBase+desp))...)
					codigo = append(codigo, opI32Const)
					codigo = append(codigo, sleb(int32(valor))...)
					codigo = append(codigo, opI32Store, 0x02, 0x00)
				}
				publicar(marcoPC, dirs[indice])
				publicar(marcoMotivo, 1)
				publicar(marcoSVC, instr.Inmediato)
				codigo = append(codigo, opCall)
				codigo = append(codigo, uleb(uint32(len(rutinas)+1))...) // salir
				codigo = append(codigo, opReturn)
			default:
				return fmt.Errorf("operación %d no recompilable", instr.Operacion)
			}
			if condicional {
				codigo = append(codigo, opEnd)
			}
			return nil
		}

		var emitirRango func(desde, hasta int) error
		emitirRango = func(desde, hasta int) error {
			for k := desde; k < hasta; k++ {
				if k == ramaIni {
					// if (condición invertida) { cuerpo } end: la rama original
					// salta el cuerpo cuando su condición se cumple.
					if err := emitirCondicion(instrs[k].Condicion ^ 1); err != nil {
						return err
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

	// entrar/salir sincronizan los globales con el marco en memoria lineal, que
	// es el punto de intercambio con el intérprete Go en cada frontera SVC.
	entrar := []byte{0x00}
	salir := []byte{0x00}
	for k := uint32(0); k < 8; k++ {
		dir := marcoBase + 4*k
		entrar = append(entrar, opI32Const)
		entrar = append(entrar, sleb(int32(dir))...)
		entrar = append(entrar, opI32Load, 0x02, 0x00, opGlobalSet, uint8(k))
		salir = append(salir, opI32Const)
		salir = append(salir, sleb(int32(dir))...)
		salir = append(salir, opGlobalGet, uint8(k), opI32Store, 0x02, 0x00)
	}
	// CPSR → banderas al entrar; banderas → CPSR al salir conservando los bits
	// que no son N/Z/C/V (p. ej. ITSTATE), para que el intérprete Go reanude
	// con el estado exacto.
	banderaDesdeCPSR := func(g uint32, desplazamiento uint32, conMascara bool) {
		entrar = append(entrar, opI32Const)
		entrar = append(entrar, sleb(int32(marcoBase+marcoCPSR))...)
		entrar = append(entrar, opI32Load, 0x02, 0x00, opI32Const, byte(desplazamiento), opI32ShrU)
		if conMascara {
			entrar = append(entrar, opI32Const, 0x01, opI32And)
		}
		entrar = append(entrar, opGlobalSet, uint8(g))
	}
	banderaDesdeCPSR(globalN, 31, false)
	banderaDesdeCPSR(globalZ, 30, true)
	banderaDesdeCPSR(globalC, 29, true)
	banderaDesdeCPSR(globalV, 28, true)
	salir = append(salir, opI32Const)
	salir = append(salir, sleb(int32(marcoBase+marcoCPSR))...)
	salir = append(salir, opI32Const)
	salir = append(salir, sleb(int32(marcoBase+marcoCPSR))...)
	salir = append(salir, opI32Load, 0x02, 0x00, opI32Const)
	salir = append(salir, sleb(0x0FFFFFFF)...)
	salir = append(salir, opI32And)
	for j, g := range []uint32{globalN, globalZ, globalC, globalV} {
		salir = append(salir, opGlobalGet, uint8(g), opI32Const, byte(31-j), opI32Shl, opI32Or)
	}
	salir = append(salir, opI32Store, 0x02, 0x00)
	entrar = append(entrar, opEnd)
	salir = append(salir, opEnd)
	cuerpos = append(cuerpos, entrar, salir)

	modulo := []byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}
	modulo = append(modulo, seccion(1, []byte{0x01, 0x60, 0x00, 0x00})...)
	tipos := uleb(uint32(len(cuerpos)))
	for range cuerpos {
		tipos = append(tipos, 0x00)
	}
	modulo = append(modulo, seccion(3, tipos)...)
	modulo = append(modulo, seccion(5, []byte{0x01, 0x00, 0x01})...)
	// Catorce globales i32 mutables (r0..r7, N/Z/C/V y dos temporales) a cero.
	globales := []byte{0x0E}
	for k := 0; k < 14; k++ {
		globales = append(globales, 0x7F, 0x01, 0x41, 0x00, 0x0B)
	}
	modulo = append(modulo, seccion(6, globales)...)

	var exportaciones []byte
	exportaciones = append(exportaciones, uleb(uint32(4+len(rutinas)-1))...)
	exportarFunc := func(nom string, ind uint32) {
		exportaciones = append(exportaciones, nombre(nom)...)
		exportaciones = append(exportaciones, 0x00)
		exportaciones = append(exportaciones, uleb(ind)...)
	}
	exportarFunc("run", 0) // función 0 (bloque principal)
	exportarFunc("entrar", uint32(len(rutinas)))
	exportarFunc("salir", uint32(len(rutinas)+1))
	for k := 1; k < len(rutinas); k++ {
		exportarFunc(fmt.Sprintf("bloque%d", k), uint32(k))
	}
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
