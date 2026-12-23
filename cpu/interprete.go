package cpu

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"

	"nucleo/core"
)

var (
	depurarGL     = os.Getenv("IOS_DEBUG_GL") != ""
	depurarLDR    = os.Getenv("IOS_DEBUG_LDR") != ""
	depurarBadMem = os.Getenv("IOS_DEBUG_BADMEM") != ""
	tolerarBadPtr = os.Getenv("IOS_BADPTR_ZERO") == "1"
	fixBLX        = os.Getenv("IOS_FIXBLX") != ""
	// contarPares cuenta pares de operaciones consecutivas para medir qué
	// superinstrucciones valdría la pena implementar.
	contarPares = os.Getenv("IOS_PARES_OPS") != ""
	paresOps    = map[uint64]uint64{}
)

// Bits de bandera del CPSR, en las posiciones definidas por ARM.
const (
	FlagN uint32 = 1 << 31
	FlagZ uint32 = 1 << 30
	FlagC uint32 = 1 << 29
	FlagV uint32 = 1 << 28
)

// Errores devueltos por Paso. Cada error se acompaña de un evento en
// Diagnostico con la categoría "no-implementado", "memoria" o "cpu".
var (
	ErrNoImplementado = errors.New("instrucción no implementada")
	ErrFueraDeRango   = errors.New("acceso a memoria fuera de rango")
	ErrDesalineado    = errors.New("acceso a memoria desalineado")
	ErrSinEstado      = errors.New("interpretador sin registros o memoria")
)

// Interpretador ejecuta instrucciones ya decodificadas sobre el banco de
// registros y la memoria del núcleo. El PC es R[15]; LR es R[14].
//
// En A32 el valor del PC leído como operando es la dirección de la
// instrucción más 8, y en Thumb más 4 (alineado a 4 en LDR literal). Paso
// avanza el PC una instrucción, salvo en los saltos y BX, que fijan el PC al
// destino. Ante un error también avanza el PC para no quedarse atrapado.
type instruccionCache struct {
	clave       uint32
	instruccion Instruccion
}

type Interpretador struct {
	Registros   *core.Registros
	Memoria     core.Memoria32
	Diagnostico core.Diagnostico
	Thumb       bool
	AlSVC       func(numero uint32) // interceptación HLE; puede ser nil
	LRPrevio    uint32              // LR antes de un BLX (para prólogos HLE)
	LRBase      uint32              // LR antes del primer BLX (marco de la cola)
	PorBLX      bool                // el siguiente SVC proviene de una entrada BLX
	PorTail     bool                // la entrada fue BX indirecto (llamada de cola)
	SaltoSVC    uint32              // IMP al que transferir control tras un SVC HLE
	PilaLR      []uint32            // pila de sombra de LR en BL/BLX anidados
	VF          [64]uint32          // banco escalar VFP (s0..s63 = d0..d31) como bits float32
	// tamanoMemoria cachea Memoria.Tamano(): es una llamada de interfaz por
	// instrucción en la comprobación de rango de la captura. La memoria no
	// cambia de tamaño mientras vive el intérprete (se crea uno nuevo cuando
	// la máquina reinicia su memoria).
	tamanoMemoria uint32
	VFPS          uint32             // banderas N/Z del FPSCR (para VMRS APSR_nzcv)
	cache         []instruccionCache // decodificación directa para imágenes grandes
	// pcTrasPaso es el PC que habría tras la instrucción anterior si el flujo
	// fuera secuencial. Si al empezar el paso actual el PC no coincide, hubo un
	// salto (BL/BX/B, POP/LDR a PC, SVC...) y el bloque IT en curso termina:
	// ARMv7 exige limpiar ITSTATE cuando la ejecución abandona el bloque.
	pcTrasPaso  uint32
	hayTrasPaso bool
	// itEstado es la copia autoritativa del ITSTATE de Thumb; el CPSR se
	// sincroniza al entrar y salir del bloque IT, no en cada instrucción.
	itEstado uint8
	// ultimaOp es la operación ejecutada antes, para el conteo de pares
	// (IOS_PARES_OPS) que decide qué superinstrucciones valen la pena.
	ultimaOp Operacion
	// Trazador, si no es nil, recibe el PC antes de ejecutar cada instrucción.
	// Es diagnóstico (llamadas anidadas incluidas) y en producción es nil.
	Trazador func(pc uint32)
}

// textoSVC compone el mensaje "svc #N" del evento de diagnóstico sin fmt:
// es la ruta más caliente del intérprete (un SVC por llamada HLE).
func textoSVC(numero uint32) string {
	var b [16]byte
	copy(b[:], "svc #")
	t := strconv.AppendUint(b[:5], uint64(numero), 10)
	return string(t)
}

// esThumb32 indica si la primera media palabra abre una instrucción Thumb de
// 32 bits: BL/B.W/MOVW/MOVT (11110), memoria 0xF8xx (11111) y el
// procesamiento de datos 0xEAxx/0xEBxx necesitan dos media palabras.
func esThumb32(primera uint16) bool {
	return primera>>11 >= 0b11110 || primera&0xF800 == 0xE800 || primera&0xF800 == 0xF000
}

// EsThumb32 expone esThumb32 para quien compila o desensambla código Thumb.
func EsThumb32(primera uint16) bool {
	return esThumb32(primera)
}

// NuevoInterpretador crea un intérprete sobre el estado compartido con el
// núcleo. El diagnóstico puede ser nil: en ese caso solo se devuelve el error.
func NuevoInterpretador(registros *core.Registros, memoria core.Memoria32, diagnostico core.Diagnostico) *Interpretador {
	i := &Interpretador{
		tamanoMemoria: memoria.Tamano(),
		Registros:     registros,
		Memoria:       memoria,
		Diagnostico:   diagnostico,
	}
	if memoria != nil && memoria.Tamano() > 0x110000 {
		i.cache = make([]instruccionCache, 1<<14)
	}
	return i
}

// maxPilaLR acota la pila de sombra de LR. Su consumo es siempre por el tope
// (un SVC resuelve la entrada más reciente), así que las entradas antiguas no
// se usan; sin cota, una app que llama cientos de millones de veces la hacía
// crecer sin límite (medido en el IPA: ~27,5M entradas, 110 MB vivos, y otro
// tanto en cada snapshot). Al llenarse se descarta la mitad más antigua.
const maxPilaLR = 1 << 20

// apilarLR añade una entrada a la pila de sombra con la cota aplicada.
func (i *Interpretador) apilarLR(v uint32) {
	if len(i.PilaLR) >= maxPilaLR {
		n := copy(i.PilaLR, i.PilaLR[len(i.PilaLR)-maxPilaLR/2:])
		i.PilaLR = i.PilaLR[:n]
	}
	i.PilaLR = append(i.PilaLR, v)
}

// Paso ejecuta una instrucción. Devuelve nil si se ejecutó (incluido el caso de
// una condición no cumplida, que se comporta como NOP), o uno de los errores
// anteriores cuando la instrucción no está soportada o el acceso a memoria es
// inválido; en ambos casos emite el evento de diagnóstico correspondiente.
func (i *Interpretador) Paso() error {
	if i.Registros == nil || i.Memoria == nil {
		i.emitir("cpu", "interpretador sin registros o memoria")
		return ErrSinEstado
	}

	base := i.Registros.R[15]
	if i.Thumb {
		base &^= 1 // el bit 0 del PC Thumb indica estado, no dirección
	}
	if i.Trazador != nil {
		i.Trazador(base)
	}

	var palabra uint32
	if i.Thumb {
		// Camino rápido: si los 4 bytes caben en memoria, una sola lectura de
		// 32 bits sirve para Thumb de 16 y de 32; en el caso de 16 se descarta
		// la mitad alta. Al borde de la memoria se usa el camino exacto.
		if base <= i.tamanoMemoria && i.tamanoMemoria-base >= 4 {
			palabra = i.Memoria.Leer32(base)
			if !esThumb32(uint16(palabra)) {
				palabra &= 0xFFFF
			}
		} else {
			if err := i.comprobarRango(base, 2, "captura16"); err != nil {
				i.avanzarDesde(base, 2)
				return err
			}
			primera := i.Memoria.Leer16(base)
			palabra = uint32(primera)
			if esThumb32(primera) {
				if err := i.comprobarRango(base, 4, "captura32-thumb"); err != nil {
					i.avanzarDesde(base, 2)
					return err
				}
				palabra |= uint32(i.Memoria.Leer16(base+2)) << 16
			}
		}
	} else {
		if err := i.comprobarRango(base, 4, "captura32"); err != nil {
			i.avanzarDesde(base, 4)
			return err
		}
		palabra = i.Memoria.Leer32(base)
	}

	clave := base
	if i.Thumb {
		clave |= 0x80000000
	}
	// Se ejecuta directamente la instrucción de la caché (sin copiarla al
	// marco): sólo el caso raro de IT con banderas implícitas necesita una
	// copia, que se hace más abajo.
	var local Instruccion
	instr := &local
	if len(i.cache) > 0 {
		slot := (base >> 1) & uint32(len(i.cache)-1)
		if i.cache[slot].clave == clave {
			instr = &i.cache[slot].instruccion
		} else {
			dec := Decodificador{Thumb: i.Thumb}
			local = dec.Decodificar(palabra)
			if local.Valida {
				i.cache[slot] = instruccionCache{clave: clave, instruccion: local}
			}
		}
	} else {
		dec := Decodificador{Thumb: i.Thumb}
		local = dec.Decodificar(palabra)
	}
	if !instr.Valida {
		i.emitir("no-implementado", instr.Motivo)
		if i.Thumb {
			i.pcTrasPaso = base + instr.Tamano
			i.hayTrasPaso = true
		}
		i.avanzarDesde(base, instr.Tamano)
		return ErrNoImplementado
	}
	if contarPares {
		// Pares consecutivos (op1, op2) para elegir superinstrucciones.
		paresOps[uint64(i.ultimaOp)<<32|uint64(instr.Operacion)]++
		i.ultimaOp = instr.Operacion
	}

	if i.Thumb {
		mediaPalabra := uint16(palabra)
		if i.hayTrasPaso && base != i.pcTrasPaso && i.itEstado != 0 {
			// Un salto salió del bloque IT anterior: el estado no puede
			// sobrevivir al cambio de flujo (lo contrario dejaba EQ residual
			// y saltaba instrucciones reales dentro de sio2SoundBufferGenId).
			i.itEstado = 0
			i.Registros.CPSR = escribirEstadoIT(i.Registros.CPSR, 0)
		}
		i.pcTrasPaso = base + instr.Tamano
		i.hayTrasPaso = true
		if mediaPalabra&0xFF00 == 0xBF00 && mediaPalabra&0xF != 0 && i.itEstado == 0 {
			condicion := uint8(mediaPalabra>>4) & 0xF
			if condicion < 0xE {
				i.itEstado = condicion<<4 | uint8(mediaPalabra&0xF)
				i.Registros.CPSR = escribirEstadoIT(i.Registros.CPSR, i.itEstado)
				i.avanzarDesde(base, instr.Tamano)
				return nil
			}
		}
		// El ITSTATE vive en i.itEstado: fuera de un bloque IT no hace falta
		// leer ni escribir los bits del CPSR en cada instrucción (el CPSR se
		// mantiene sincronizado al entrar y salir del bloque).
		if i.itEstado != 0 {
			estadoIT := i.itEstado
			ultimaIT := estadoIT&0x7 == 0
			i.itEstado = avanzarEstadoIT(estadoIT)
			i.Registros.CPSR = escribirEstadoIT(i.Registros.CPSR, i.itEstado)
			if !cumpleCondicion(estadoIT>>4, i.Registros.CPSR) {
				i.avanzarDesde(base, instr.Tamano)
				return nil
			}
			// Las formas Thumb que actualizan banderas implícitamente fuera de IT
			// (como RSBS T1) no deben hacerlo en instrucciones intermedias del
			// bloque. En el IPA, `ITT LT; rsblt r4,r4,#0; strlt ...; blt ...`
			// usa las banderas originales para mantener el modo raw de inflate.
			if !ultimaIT && instr.ActualizarFlags {
				switch instr.Operacion {
				case OperacionCMP, OperacionCMN, OperacionTST, OperacionTEQ:
					// Comparaciones y pruebas conservan su semántica de banderas.
				default:
					// La instrucción puede venir de la caché: se copia antes de
					// cambiar el flag para no corromper la entrada cacheada.
					copia := *instr
					copia.ActualizarFlags = false
					instr = &copia
				}
			}
		}
	}

	// En A32 la condición se evalúa antes de ejecutar. En Thumb solo B<cond>
	// es condicional; el resto de instrucciones llevan condición AL.
	if !i.Thumb && !cumpleCondicion(instr.Condicion, i.Registros.CPSR) {
		i.avanzarDesde(base, instr.Tamano)
		return nil
	}
	pcOperando := base + 8
	if i.Thumb {
		pcOperando = base + 4
	}

	switch instr.Operacion {
	case OperacionNOP:
		// Sin efecto: el avance secuencial al final del paso basta.
	case OperacionMOV, OperacionADD, OperacionSUB, OperacionAND, OperacionORR,
		OperacionEOR, OperacionBIC, OperacionMVN, OperacionADC, OperacionSBC,
		OperacionRSB, OperacionRSC, OperacionCMN, OperacionTST, OperacionTEQ:
		i.ejecutarDatos(instr, pcOperando)
		// TST/TEQ/CMN usan Rd=15 como marcador de "sólo banderas"; en ese
		// caso no hay salto y el avance secuencial sí debe aplicarse.
		if instr.Rd == 15 && instr.Operacion != OperacionTST &&
			instr.Operacion != OperacionTEQ && instr.Operacion != OperacionCMN {
			// ADD/MOV a PC son tablas de saltos: el propio ejecutor fijó
			// el PC y el avance secuencial lo sobrescribiría.
			return nil
		}
	case OperacionCMP:
		i.ejecutarComparacion(instr, pcOperando)
	case OperacionMUL, OperacionMLA:
		i.ejecutarMultiplicacion(instr, pcOperando)
	case OperacionMULL:
		i.ejecutarMultiplicacionLarga(instr)
	case OperacionB, OperacionBL:
		if i.Thumb && instr.Condicion != 0xE && !cumpleCondicion(instr.Condicion, i.Registros.CPSR) {
			break // B<cond> no tomado: cae al avance normal del PC
		}
		if instr.Operacion == OperacionBL {
			i.apilarLR(i.Registros.R[14])
			// Un BL propio sobrescribe LR: ya no hay una entrada BLX pendiente.
			i.PorBLX = false
		}
		i.ejecutarSalto(instr, base, pcOperando)
		return nil
	case OperacionBX:
		// BX con registro distinto de LR puede ser una llamada de cola a una
		// trampolina dyld. `bx lr` es un retorno ordinario y NO debe marcar
		// entrada BLX: si lo hiciera, el próximo SVC sobrescribiría LR con
		// la dirección de salida en vez de retornar al llamador real.
		if instr.Rm != 14 {
			i.LRPrevio = i.Registros.R[14]
			i.PorBLX = true
			i.PorTail = true
		}
		i.ejecutarBX(instr, pcOperando)
		return nil
	case OperacionBLX:
		if instr.Tipo == OperandoInmediato {
			// BLX inmediato: T2 cambia a Thumb, la forma ARM (0xF000C000)
			// cambia a A32 con destino alineado a palabra.
			destino := uint32(int32(pcOperando) + instr.Desplazamiento)
			thumb := true
			if instr.DestinoARM {
				// ARM ARM: la base es PC = dirección+4, alineada a palabra.
				destino = uint32(int32((base+4)&^uint32(3)) + instr.Desplazamiento)
				thumb = false
			}
			if depurarGL {
				fmt.Fprintf(os.Stderr, "BLX inmediato desde 0x%X a 0x%X thumb=%v\n",
					base, destino, thumb)
			}
			if fixBLX {
				antes := i.Registros.R[14]
				if !i.PorTail {
					i.LRBase = antes
				}
				i.apilarLR(antes)
				i.PorBLX = true
				i.PorTail = false
			}
			i.apilarLR(i.Registros.R[14])
			retorno := base + instr.Tamano
			if instr.DestinoARM {
				retorno |= 1 // el llamador está en Thumb: BX LR debe volver a Thumb
			}
			i.Registros.R[14] = retorno
			i.Thumb = thumb
			i.Registros.R[15] = destino
			return nil
		}
		dir := i.leerRegistro(instr.Rm, pcOperando)
		if !i.PorTail {
			i.LRBase = i.Registros.R[14]
		}
		i.LRPrevio = i.Registros.R[14]
		i.apilarLR(i.Registros.R[14])
		i.PorBLX = true
		i.PorTail = false
		retorno := base + instr.Tamano
		if i.Thumb {
			// BLX con registro desde Thumb: LR debe conservar el bit 0 para
			// que `bx lr` del callee vuelva a Thumb. Sin él el retorno de
			// callbacks indirectos caía en modo A32 sobre datos.
			retorno |= 1
		}
		i.Registros.R[14] = retorno
		i.Thumb = dir&1 != 0
		i.Registros.R[15] = dir &^ 1
		return nil
	case OperacionCBZ, OperacionCBNZ:
		esCero := i.Registros.R[instr.Rt] == 0
		if (instr.Operacion == OperacionCBZ && esCero) ||
			(instr.Operacion == OperacionCBNZ && !esCero) {
			// ARM ARM CBZ/CBNZ: PC base = dirección + 4.
			i.Registros.R[15] = uint32(int32(base+4) + instr.Desplazamiento)
			return nil
		}
	case OperacionTBB, OperacionTBH:
		indice := i.Registros.R[instr.Rm]
		// Con Rn=PC la tabla NO empieza en la dirección de la instrucción
		// sino en PC+4 (pcOperando). Usar R[15] leía la segunda media
		// palabra de la propia TBH como si fuera una entrada.
		tabla := i.Registros.R[instr.Rn]
		if i.Thumb && instr.Rn == 15 {
			tabla = pcOperando
		}
		var valor uint32
		if instr.Operacion == OperacionTBB {
			valor = uint32(i.Memoria.Leer8(tabla + indice))
		} else {
			valor = uint32(i.Memoria.Leer16(tabla + 2*indice))
		}
		i.Registros.R[15] = pcOperando + 2*valor
		return nil
	case OperacionLDR, OperacionSTR, OperacionLDRB, OperacionSTRB, OperacionLDRH, OperacionSTRH, OperacionLDRSB, OperacionLDRSH, OperacionLDRD, OperacionSTRD:
		if err := i.ejecutarMemoria(instr, pcOperando); err != nil {
			i.avanzarDesde(base, instr.Tamano)
			return err
		}
		if instr.Operacion == OperacionLDR && instr.Rd == 15 {
			// LDR PC con bit 0 puesto cambia a Thumb (como BX).
			if i.Registros.R[15]&1 != 0 {
				i.Thumb = true
				i.Registros.R[15] &^= 1
			} else {
				i.Thumb = false
			}
			if depurarGL && i.Registros.R[15] > 0xAD000 {
				fmt.Fprintf(os.Stderr, "LDR-PC a 0x%X desde 0x%X\n",
					i.Registros.R[15], base)
			}
			return nil // la propia carga fijó el PC
		}
	case OperacionMOVW:
		i.Registros.R[instr.Rd] = instr.Inmediato
	case OperacionMOVT:
		i.Registros.R[instr.Rd] = (i.Registros.R[instr.Rd] & 0xFFFF) | (instr.Inmediato << 16)
	case OperacionMRS:
		i.Registros.R[instr.Rd] = i.Registros.CPSR
	case OperacionMSR:
		i.escribirCPSR(instr.CampoCPSR, i.Registros.R[instr.Rm])
		// MSR puede tocar los bits de ITSTATE del CPSR: la copia en sombra se
		// resincroniza sólo aquí (MSR es raro), no en cada instrucción.
		i.itEstado = leerEstadoIT(i.Registros.CPSR)
	case OperacionLDM, OperacionSTM, OperacionPUSH, OperacionPOP:
		if err := i.ejecutarBloque(instr, pcOperando); err != nil {
			i.avanzarDesde(base, instr.Tamano)
			return err
		}
		if (instr.Operacion == OperacionPOP || instr.Operacion == OperacionLDM) &&
			instr.RLista&(1<<15) != 0 {
			return nil // la propia pila fijó el PC
		}
	case OperacionExtender:
		valor := ror32(i.Registros.R[instr.Rm], uint(instr.Inmediato))
		if instr.Ancho == 1 {
			valor &= 0xFF
			if instr.ConSigno && valor&0x80 != 0 {
				valor |= 0xFFFFFF00
			}
		} else {
			valor &= 0xFFFF
			if instr.ConSigno && valor&0x8000 != 0 {
				valor |= 0xFFFF0000
			}
		}
		if instr.Tipo == OperandoRegistro {
			valor += i.Registros.R[instr.Rn]
		}
		i.Registros.R[instr.Rd] = valor
	case OperacionVFPPila:
		// VPUSH/VPOP guarda y restaura de verdad el banco VFP: d8-d15
		// (s16-s31) son callee-saved en AAPCS. Mover sólo SP dejaba que
		// stepSimulation sobrescribiera s16, donde sio2PhysicRender guarda
		// el dt, y los subpasos 2 y 3 recibían 0.
		sp := i.Registros.R[13]
		n := uint32(instr.Rm)
		dir := sp
		if instr.ConSigno {
			dir = sp - n*8
		}
		if uint64(dir)+uint64(n)*8 <= uint64(i.Memoria.Tamano()) {
			for k := uint32(0); k < n; k++ {
				d := uint32(instr.Rn) + k
				if instr.ConSigno {
					i.Memoria.Escribir32(dir+k*8, i.VF[d*2])
					i.Memoria.Escribir32(dir+k*8+4, i.VF[d*2+1])
				} else {
					i.VF[d*2] = i.Memoria.Leer32(dir + k*8)
					i.VF[d*2+1] = i.Memoria.Leer32(dir + k*8 + 4)
				}
			}
		}
		i.Registros.R[13] = uint32(int32(sp) + int32(instr.Desplazamiento))
		i.emitir("cpu", fmt.Sprintf("vfp pila %+d bytes", instr.Desplazamiento))
	case OperacionVFP:
		i.ejecutarVFP(instr, pcOperando)
	case OperacionCoproc:
		// MCR/MRC/CDP: mantenimiento de caché/MMU. El emulador no modela
		// cachés físicas; se registra como evento observable y se continúa.
		if depurarCoproc && len(coprocsVistos) < 120 {
			// R[15] es la dirección de la instrucción actual; pcOperando es
			// PC+4/PC+8, así que leer ahí devolvería la instrucción siguiente.
			dir := i.Registros.R[15]
			palabra := i.Memoria.Leer32(dir)
			if i.Thumb {
				palabra = (palabra >> 16) | (palabra << 16)
			}
			if !coprocsVistos[palabra] {
				coprocsVistos[palabra] = true
				fmt.Fprintf(os.Stderr, "COPROC pc=0x%X p%d thumb=%v palabra=0x%08X\n",
					dir, instr.Inmediato, i.Thumb, palabra)
			}
		}
		i.emitir("cpu", fmt.Sprintf("coprocesador p%d", instr.Inmediato))
	case OperacionSVC:
		i.emitir("hle", textoSVC(instr.Inmediato))
		if i.AlSVC != nil {
			i.AlSVC(instr.Inmediato)
		}
		if i.SaltoSVC != 0 {
			// Un proveedor HLE puede ceder el control a una implementación
			// real del binario (objc_msgSend -> IMP). El PC debe fijarse aquí
			// para que el avance normal no lo sobrescriba.
			i.Registros.R[15] = i.SaltoSVC
			i.SaltoSVC = 0
			return nil
		}
	}

	i.avanzarDesde(base, instr.Tamano)
	if depurarGL && i.Registros.R[15] > 0xAC000 {
		fmt.Fprintf(os.Stderr, "salto fuera de texto: desde 0x%X op=0x%X a 0x%X thumb=%v\n",
			base, palabra, i.Registros.R[15], i.Thumb)
	}
	return nil
}

const mascaraEstadoIT uint32 = 0x0600FC00 // CPSR[26:25] y CPSR[15:10]

func leerEstadoIT(cpsr uint32) uint8 {
	return uint8((cpsr>>8)&0xFC | (cpsr>>25)&0x3)
}

func escribirEstadoIT(cpsr uint32, estado uint8) uint32 {
	cpsr &^= mascaraEstadoIT
	cpsr |= uint32(estado&0xFC) << 8
	cpsr |= uint32(estado&0x3) << 25
	return cpsr
}

func avanzarEstadoIT(estado uint8) uint8 {
	if estado&0x7 == 0 {
		return 0
	}
	return (estado & 0xE0) | (estado << 1 & 0x1F)
}

// ejecutarDatos cubre MOV, MVN, aritmética, lógicas y comparaciones. Escribe
// el destino salvo en TST/TEQ/CMN, que solo actualizan banderas.
func (i *Interpretador) ejecutarDatos(instr *Instruccion, pcOperando uint32) {
	soloFlags := instr.Operacion == OperacionTST || instr.Operacion == OperacionTEQ || instr.Operacion == OperacionCMN

	var a uint32
	if instr.Operacion != OperacionMOV && instr.Operacion != OperacionMVN {
		a = i.leerRegistro(instr.Rn, pcOperando)
		// ADR: `add Rd, pc, #imm` usa Align(PC,4) como base (ARM ARM
		// A8.8.10). Sin alinear, un ADR que sigue a una instrucción de 2
		// bytes apunta 2 bytes más allá y la tabla de saltos de
		// sio2PhysicAddRigidBody salta a la rama equivocada.
		if instr.Rn == 15 && instr.Operacion == OperacionADD &&
			instr.Tipo == OperandoInmediato {
			a &^= 3
		}
	}
	b, carry := i.operando2(instr, pcOperando)
	if instr.NegarOperando {
		b = ^b
	}

	resultado := uint32(0)
	switch instr.Operacion {
	case OperacionMOV:
		resultado = b
	case OperacionMVN:
		resultado = ^b
	case OperacionADD, OperacionCMN:
		resultado = a + b
	case OperacionADC:
		resultado = a + b + i.carryComoUint()
	case OperacionSUB:
		resultado = a - b
	case OperacionRSB:
		resultado = b - a
	case OperacionSBC:
		resultado = a + ^b + i.carryComoUint()
	case OperacionRSC:
		resultado = b + ^a + i.carryComoUint()
	case OperacionAND, OperacionTST:
		resultado = a & b
	case OperacionORR:
		resultado = a | b
	case OperacionEOR, OperacionTEQ:
		resultado = a ^ b
	case OperacionBIC:
		resultado = a &^ b
	}

	if !soloFlags {
		if depurarGL && instr.Rd == 15 && resultado > 0xAD000 {
			fmt.Fprintf(os.Stderr, "MOV-PC a 0x%X desde operación 0x%X\n", resultado, instr.Operacion)
		}
		if instr.Rd == 15 {
			// MOV/ADD a PC es un salto dentro del mismo conjunto de
			// instrucciones: en Thumb no conmuta a A32 aunque el destino sea
			// par. La tabla de saltos de sio2PhysicAddRigidBody es
			// `adr r2,#4; add r2,r2,r3,lsl#2; mov pc,r2` con destinos pares
			// dentro de código Thumb; conmutar dejaba el PC ejecutando basura.
			// Solo BX/BLX y la carga de PC (POP/LDR) eligen estado con el
			// bit 0.
			resultado &^= 1
		}
		i.Registros.R[instr.Rd] = resultado
	}
	if !instr.ActualizarFlags {
		return
	}

	switch instr.Operacion {
	case OperacionMOV, OperacionMVN, OperacionAND, OperacionORR, OperacionEOR, OperacionBIC, OperacionTST, OperacionTEQ:
		i.actualizarLogica(resultado, carry)
	case OperacionADD, OperacionCMN:
		i.actualizarAdicion(a, b, resultado)
	case OperacionADC:
		i.actualizarAdicionCarry(a, b, i.carryComoUint(), resultado)
	case OperacionSUB:
		i.actualizarResta(a, b, resultado)
	case OperacionRSB:
		i.actualizarResta(b, a, resultado)
	case OperacionSBC:
		i.actualizarAdicionCarry(a, ^b, i.carryComoUint(), resultado)
	case OperacionRSC:
		i.actualizarAdicionCarry(b, ^a, i.carryComoUint(), resultado)
	}
}

func (i *Interpretador) ejecutarComparacion(instr *Instruccion, pcOperando uint32) {
	a := i.leerRegistro(instr.Rn, pcOperando)
	b, _ := i.operando2(instr, pcOperando)
	i.actualizarResta(a, b, a-b)
}

func (i *Interpretador) ejecutarMultiplicacion(instr *Instruccion, _ uint32) {
	valor := i.Registros.R[instr.Rm] * i.Registros.R[instr.Rs]
	if instr.Operacion == OperacionMLA {
		valor += i.Registros.R[instr.Ra]
	}
	i.Registros.R[instr.Rd] = valor
	if instr.ActualizarFlags {
		i.actualizarNZ(valor) // MUL/MLA no alteran C ni V en ARMv7
	}
}

// ejecutarMultiplicacionLarga cubre SMULL/UMULL/SMLAL/UMLAL. La secuencia
// `smull + asr + sub` es el patrón que usa el compilador para dividir por
// constantes; sin la mitad alta correcta el cociente sale enorme.
func (i *Interpretador) ejecutarMultiplicacionLarga(instr *Instruccion) {
	var producto uint64
	if instr.CampoCPSR&1 != 0 {
		producto = uint64(i.Registros.R[instr.Rm]) * uint64(i.Registros.R[instr.Rs])
	} else {
		producto = uint64(int64(int32(i.Registros.R[instr.Rm])) * int64(int32(i.Registros.R[instr.Rs])))
	}
	if instr.CampoCPSR&2 != 0 {
		producto += uint64(i.Registros.R[instr.Rd])<<32 | uint64(i.Registros.R[instr.Ra])
	}
	i.Registros.R[instr.Ra] = uint32(producto)
	i.Registros.R[instr.Rd] = uint32(producto >> 32)
	if instr.ActualizarFlags {
		i.actualizarNZ(i.Registros.R[instr.Rd])
	}
}

func (i *Interpretador) ejecutarSalto(instr *Instruccion, base, pcOperando uint32) {
	if instr.Operacion == OperacionBL {
		if i.Thumb && instr.SegundoHalfword {
			i.Registros.R[14] = (base + instr.Tamano) | 1 // dirección siguiente, en Thumb
		} else {
			i.Registros.R[14] = base + instr.Tamano
		}
	}
	if i.Thumb {
		i.Registros.R[15] = uint32(int32(pcOperando) + instr.Desplazamiento)
		return
	}
	i.Registros.R[15] = uint32(int32(pcOperando) + instr.Desplazamiento)
}

func (i *Interpretador) ejecutarBX(instr *Instruccion, pcOperando uint32) {
	dir := i.leerRegistro(instr.Rm, pcOperando)
	if depurarGL {
		fmt.Fprintf(os.Stderr, "BX desde 0x%X a 0x%X thumb=%v\n", i.Registros.R[15], dir, dir&1 != 0)
	}
	i.Thumb = dir&1 != 0
	i.Registros.R[15] = dir &^ 1
}

func (i *Interpretador) ejecutarMemoria(instr *Instruccion, pcOperando uint32) error {
	// Un campo de registro fuera del banco (p. ej. LDRD con Rd=15, que ARM
	// declara UNPREDICTABLE) no debe indexar fuera de R y tumbar el emulador.
	if instr.Rd >= 16 || instr.Ra >= 16 || instr.Rn >= 16 || instr.Rm >= 16 || instr.Rt >= 16 || instr.Rs >= 16 {
		return ErrNoImplementado
	}
	direccionBase := i.leerRegistro(instr.Rn, pcOperando)
	if i.Thumb && instr.Rn == 15 && !instr.OffsetRegistro {
		direccionBase &^= 3 // LDR literal: PC alineado a palabra
	}
	desplazamiento := instr.Desplazamiento
	if instr.OffsetRegistro {
		valor := i.Registros.R[instr.Rm]
		if instr.Tamano == 4 { // A32 y Thumb-2 aplican el desplazamiento
			valor, _ = desplazar(valor, instr.Turno, instr.Inmediato, 0)
		}
		desplazamiento = int32(valor) * instr.Desplazamiento
	}

	direccion := uint32(int32(direccionBase) + desplazamiento)

	if depurarGL && direccion < 0x1000 {
		fmt.Fprintf(os.Stderr, "acceso bajo 0x%X desde PC 0x%X base=0x%X delta=%d thumb=%v\n",
			direccion, i.Registros.R[15], direccionBase, desplazamiento, i.Thumb)
	}
	if instr.PostIndexado {
		// En indexación posterior el acceso usa la base original; el
		// desplazamiento sólo actualiza la base al terminar.
		direccion = direccionBase
	}
	ancho := instr.Ancho
	if ancho == 0 {
		ancho = 4
	}

	alineacion := ancho
	if alineacion > 4 {
		alineacion = 4 // LDRD/STRD requieren alineación de palabra, no de 8 bytes
	}
	// ARMv7 permite LDR/STR desalineados en memoria normal (SCTLR.A=0).
	// Sólo se registra el hecho; no se aborta la ejecución.
	if alineacion > 1 && direccion&(uint32(alineacion)-1) != 0 {
		i.emitir("memoria", fmt.Sprintf("acceso desalineado permitido: dirección 0x%X", direccion))
	}

	// La comprobación de rango se hace en línea: construir el mapa y la
	// cadena del mensaje en cada acceso costaba el 13 % del tiempo total
	// para un error que no llega a ocurrir. La descripción se genera sólo
	// si el acceso sale realmente fuera de rango.
	if err := i.comprobarRangoMemoria(direccion, uint32(ancho),
		instr.Operacion == OperacionLDR || instr.Operacion == OperacionLDRB ||
			instr.Operacion == OperacionLDRH || instr.Operacion == OperacionLDRSB ||
			instr.Operacion == OperacionLDRSH || instr.Operacion == OperacionLDRD); err != nil {
		if depurarBadMem {
			fmt.Fprintf(os.Stderr, "BADMEM pc=0x%X pcOp=0x%X op=%d dir=0x%X ancho=%d base=0x%X delta=%d r0=0x%X r1=0x%X\n",
				i.Registros.R[15], pcOperando, instr.Operacion, direccion, ancho,
				direccionBase, instr.Desplazamiento, i.Registros.R[0], i.Registros.R[1])
		}
		return err
	}

	switch instr.Operacion {
	case OperacionLDR:
		if depurarLDR && pcOperando >= 0x4048 && pcOperando <= 0x4068 {
			fmt.Fprintf(os.Stderr, "LDRDEBUG dir=0x%X valor=0x%X rd=%d\n", direccion,
				i.Memoria.Leer32(direccion), instr.Rd)
		}
		i.Registros.R[instr.Rd] = i.Memoria.Leer32(direccion)
	case OperacionLDRB:
		i.Registros.R[instr.Rd] = uint32(i.Memoria.Leer8(direccion))
	case OperacionLDRH:
		i.Registros.R[instr.Rd] = uint32(i.Memoria.Leer16(direccion))
	case OperacionLDRSB:
		i.Registros.R[instr.Rd] = uint32(int32(int8(i.Memoria.Leer8(direccion))))
	case OperacionLDRSH:
		i.Registros.R[instr.Rd] = uint32(int32(int16(i.Memoria.Leer16(direccion))))
	case OperacionSTR:
		i.Memoria.Escribir32(direccion, i.Registros.R[instr.Rd])
	case OperacionSTRB:
		i.Memoria.Escribir8(direccion, uint8(i.Registros.R[instr.Rd]))
	case OperacionSTRH:
		i.Memoria.Escribir16(direccion, uint16(i.Registros.R[instr.Rd]))
	case OperacionLDRD:
		i.Registros.R[instr.Rd] = i.Memoria.Leer32(direccion)
		i.Registros.R[instr.Ra] = i.Memoria.Leer32(direccion + 4)
	case OperacionSTRD:
		i.Memoria.Escribir32(direccion, i.Registros.R[instr.Rd])
		i.Memoria.Escribir32(direccion+4, i.Registros.R[instr.Ra])
	}

	if instr.ConSigno {
		valor := i.Registros.R[instr.Rd]
		if instr.Ancho == 1 {
			i.Registros.R[instr.Rd] = uint32(int32(int8(uint8(valor))))
		} else {
			i.Registros.R[instr.Rd] = uint32(int32(int16(uint16(valor))))
		}
	}

	if instr.EscribirBase && instr.Rn != 15 {
		i.Registros.R[instr.Rn] = uint32(int32(direccionBase) + desplazamiento)
	}
	return nil
}

// escribirCPSR actualiza sólo los campos habilitados por la máscara de MSR:
// control (bits 0..7), extensión (8..15), estado (16..23) y banderas (24..31).
func (i *Interpretador) escribirCPSR(campo uint8, valor uint32) {
	var mascara uint32
	if campo&0x1 != 0 {
		mascara |= 0x000000FF
	}
	if campo&0x2 != 0 {
		mascara |= 0x0000FF00
	}
	if campo&0x4 != 0 {
		mascara |= 0x00FF0000
	}
	if campo&0x8 != 0 {
		mascara |= 0xFF000000
	}
	i.Registros.CPSR = (i.Registros.CPSR &^ mascara) | (valor & mascara)
}

func (i *Interpretador) ejecutarBloque(instr *Instruccion, _ uint32) error {
	base := i.Registros.R[instr.Rn]
	contar := 0
	for reg := 0; reg < 16; reg++ {
		if instr.RLista&(1<<uint(reg)) != 0 {
			contar++
		}
	}
	modo := instr.ModoBloque
	if instr.Decrementar {
		modo = 0b10 // DB: decrementar antes
	}
	inicio := base
	destinoBase := base + uint32(contar)*4
	switch modo {
	case 0b01: // IA: incremento después
		destinoBase = base + uint32(contar)*4
	case 0b11: // IB: incremento antes
		inicio = base + 4
		destinoBase = base + uint32(contar)*4
	case 0b00: // DA: decremento después
		inicio = base - uint32(contar-1)*4
		destinoBase = base - uint32(contar)*4
	case 0b10: // DB: decremento antes
		inicio = base - uint32(contar)*4
		destinoBase = inicio
	}
	// ARMv7 permite accesos desalineados en memoria normal (SCTLR.A=0).
	if inicio&3 != 0 {
		i.emitir("memoria", fmt.Sprintf("LDM/STM desalineado permitido: dirección 0x%X", base))
	}
	nombre := "STM"
	switch instr.Operacion {
	case OperacionLDM:
		nombre = "LDM"
	case OperacionPUSH:
		nombre = "PUSH"
	case OperacionPOP:
		nombre = "POP"
	}
	if err := i.comprobarRango(inicio, uint32(contar)*4, nombre); err != nil {
		return err
	}

	// ARM ARM declara UNPREDICTABLE un LDM con writeback cuando el registro
	// base está en la lista. En la build iPad, btAlignedObjectArray copia un
	// par de bandeja ancha con `LDMIA r0!,{r0,r1,r2,r3}` y depende de que
	// la carga prevalezca: si el writeback sobrescribe r0 con base+16, el
	// par recibe la dirección del elemento siguiente como m_pProxy0 y
	// needsCollision acaba saltando a una vtable. Aplicar el writeback
	// antes de la carga deja en r0 el valor leído, que es el btDbvtProxy.
	if instr.EscribirBase && instr.RLista&(1<<uint(instr.Rn)) != 0 {
		i.Registros.R[instr.Rn] = destinoBase
	}

	direccion := inicio
	for reg := 0; reg < 16; reg++ {
		if instr.RLista&(1<<uint(reg)) == 0 {
			continue
		}
		if instr.Operacion == OperacionLDM || instr.Operacion == OperacionPOP {
			valor := i.Memoria.Leer32(direccion)
			// Retorno interworking: el bit 0 de la dirección cargada en PC
			// indica el estado de destino (BX lo usaría igual). Debe
			// actualizarse en ambos sentidos: un POP {...,pc} desde Thumb
			// hacia código ARM debe dejar Thumb=false.
			if reg == 15 {
				i.Thumb = valor&1 != 0
				valor &^= 1 // el bit 0 es estado, no parte de la dirección
			}
			if depurarGL && reg == 15 && valor > 0xAC000 {
				fmt.Fprintf(os.Stderr, "LDM carga PC 0x%X desde 0x%X sp=0x%X pc=0x%X thumb=%v\n",
					valor, direccion, base, i.Registros.R[15], i.Thumb)
			}
			i.Registros.R[reg] = valor
		} else {
			i.Memoria.Escribir32(direccion, i.Registros.R[reg])
		}
		direccion += 4
	}
	if instr.EscribirBase && instr.RLista&(1<<uint(instr.Rn)) == 0 {
		i.Registros.R[instr.Rn] = destinoBase
	}
	return nil
}

// operando2 devuelve el segundo operando y el carry que sale del desplazador.
func (i *Interpretador) operando2(instr *Instruccion, pcOperando uint32) (uint32, uint32) {
	if instr.Tipo == OperandoInmediato {
		carry := i.carryComoUint()
		if instr.Rotacion != 0 {
			carry = instr.Inmediato >> 31
		}
		return instr.Inmediato, carry
	}

	valor := i.leerRegistro(instr.Rm, pcOperando)
	if instr.Tipo == OperandoRegistro {
		return valor, i.carryComoUint()
	}
	cantidad := instr.Inmediato
	if instr.PorRegistro {
		cantidad = i.leerRegistro(instr.Rs, pcOperando) & 0xFF
		// En A32 el valor 0 del campo inmediato codifica LSR/ASR #32, pero
		// un desplazamiento dado por registro es literal: Rs==0 no mueve
		// ningún bit y conserva el carry de entrada.
		if cantidad == 0 {
			return valor, i.carryComoUint()
		}
	}
	return desplazar(valor, instr.Turno, cantidad, i.carryComoUint())
}

// el registro 16 se usa internamente como constante cero (RSBS Thumb).
func (i *Interpretador) leerRegistro(registro uint8, pcOperando uint32) uint32 {
	if registro == 16 {
		return 0
	}
	if registro == 15 {
		if i.Thumb {
			// ADD Rd, PC usa PC = dirección siguiente con bit0 limpio.
			// La carga literal alinea a palabra en ejecutarMemoria.
			return pcOperando &^ 1
		}
		return pcOperando
	}
	return i.Registros.R[registro]
}

func (i *Interpretador) carryComoUint() uint32 {
	if i.Registros.CPSR&FlagC != 0 {
		return 1
	}
	return 0
}

// cumpleCondicion evalúa el campo cond de ARM sobre el CPSR.
func cumpleCondicion(cond uint8, cpsr uint32) bool {
	n := cpsr&FlagN != 0
	z := cpsr&FlagZ != 0
	c := cpsr&FlagC != 0
	v := cpsr&FlagV != 0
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
	default: // 7: AL (y 0xF, que el decodificador rechaza)
		return true
	}
}

// desplazar aplica el desplazamiento inmediato de la ALU y devuelve también
// el bit C que produce. Es independiente del intérprete para poder probarse
// directamente.
func desplazar(valor uint32, tipo uint8, cantidad uint32, carryEntrada uint32) (uint32, uint32) {
	switch tipo {
	case DesplazamientoLSL:
		if cantidad == 0 {
			return valor, carryEntrada
		}
		if cantidad > 31 {
			return 0, 0
		}
		return valor << cantidad, (valor >> (32 - cantidad)) & 1
	case DesplazamientoLSR:
		if cantidad == 0 {
			cantidad = 32 // LSR #0 se codifica como LSR #32
		}
		if cantidad >= 32 {
			return 0, valor >> 31
		}
		return valor >> cantidad, (valor >> (cantidad - 1)) & 1
	case DesplazamientoASR:
		if cantidad == 0 {
			cantidad = 32 // ASR #0 se codifica como ASR #32
		}
		if cantidad >= 32 {
			if valor&FlagN != 0 {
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

func (i *Interpretador) actualizarNZ(resultado uint32) {
	i.Registros.CPSR &^= FlagN | FlagZ
	if resultado&FlagN != 0 {
		i.Registros.CPSR |= FlagN
	}
	if resultado == 0 {
		i.Registros.CPSR |= FlagZ
	}
}

func (i *Interpretador) fijarC(carry uint32) {
	if carry != 0 {
		i.Registros.CPSR |= FlagC
	} else {
		i.Registros.CPSR &^= FlagC
	}
}

// actualizarLogica fija N/Z y C, y deja V intacto (regla ARM para MOV y lógicas).
func (i *Interpretador) actualizarLogica(resultado, carry uint32) {
	i.actualizarNZ(resultado)
	i.fijarC(carry)
}

func (i *Interpretador) actualizarAdicion(a, b, resultado uint32) {
	i.actualizarAdicionCarry(a, b, 0, resultado)
}

func (i *Interpretador) actualizarAdicionCarry(a, b, carryEntrada, resultado uint32) {
	i.actualizarNZ(resultado)
	if uint64(a)+uint64(b)+uint64(carryEntrada) > 0xFFFFFFFF {
		i.Registros.CPSR |= FlagC
	} else {
		i.Registros.CPSR &^= FlagC
	}
	if (a^resultado)&(b^resultado)&FlagN != 0 {
		i.Registros.CPSR |= FlagV
	} else {
		i.Registros.CPSR &^= FlagV
	}
}

func (i *Interpretador) actualizarResta(a, b, resultado uint32) {
	i.actualizarNZ(resultado)
	if a >= b {
		i.Registros.CPSR |= FlagC
	} else {
		i.Registros.CPSR &^= FlagC
	}
	if (a^b)&(a^resultado)&FlagN != 0 {
		i.Registros.CPSR |= FlagV
	} else {
		i.Registros.CPSR &^= FlagV
	}
}

func (i *Interpretador) comprobarRango(direccion, ancho uint32, operacion string) error {
	tamano := i.tamanoMemoria
	if direccion > tamano || ancho > tamano-direccion {
		i.emitir("memoria", fmt.Sprintf("%s fuera de rango: dirección %d, ancho %d, tamaño %d", operacion, direccion, ancho, tamano))
		return ErrFueraDeRango
	}
	return nil
}

// comprobarRangoMemoria es la variante rápida para LDR/STR: comprueba los
// límites sin asignar y compone el mensaje de diagnóstico sólo en caso de
// error, con el mismo texto que comprobarRango.
func (i *Interpretador) comprobarRangoMemoria(direccion, ancho uint32, lectura bool) error {
	tamano := i.tamanoMemoria
	if direccion <= tamano && ancho <= tamano-direccion {
		return nil
	}
	if tolerarBadPtr && lectura {
		i.emitir("memoria", fmt.Sprintf("lectura tolerada en puntero inválido 0x%X", direccion))
		return nil
	}
	var nombre string
	switch ancho {
	case 1:
		nombre = "bytes"
	case 2:
		nombre = "media"
	case 4:
		nombre = "palabra"
	case 8:
		nombre = "doble palabra"
	}
	prefijo := "escritura"
	if lectura {
		prefijo = "lectura"
	}
	i.emitir("memoria", fmt.Sprintf("%s%s fuera de rango: dirección %d, ancho %d, tamaño %d",
		prefijo, nombre, direccion, ancho, tamano))
	return ErrFueraDeRango
}

func (i *Interpretador) avanzarDesde(base, ancho uint32) {
	i.Registros.R[15] = base + ancho
}

func (i *Interpretador) emitir(categoria, mensaje string) {
	if i.Diagnostico != nil {
		i.Diagnostico.Evento(categoria, mensaje)
	}
}

// VolcarParesOps devuelve los pares de operaciones consecutivas más frecuentes
// (IOS_PARES_OPS), de mayor a menor, para elegir superinstrucciones.
func VolcarParesOps(limite int) []string {
	type entrada struct {
		clave uint64
		n     uint64
	}
	lista := make([]entrada, 0, len(paresOps))
	for k, n := range paresOps {
		lista = append(lista, entrada{k, n})
	}
	sort.Slice(lista, func(a, b int) bool { return lista[a].n > lista[b].n })
	salida := make([]string, 0, limite)
	for k := 0; k < limite && k < len(lista); k++ {
		clave := lista[k].clave
		salida = append(salida, fmt.Sprintf("%s+%s %d",
			NombreOperacion(Operacion(uint32(clave>>32))),
			NombreOperacion(Operacion(uint32(clave))), lista[k].n))
	}
	return salida
}
