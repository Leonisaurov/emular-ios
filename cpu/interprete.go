package cpu

import (
	"errors"
	"fmt"

	"nucleo/core"
)

// Bits de bandera del CPSR, en las posiciones definidas por ARM.
const (
	FlagN uint32 = 1 << 31
	FlagZ uint32 = 1 << 30
	FlagC uint32 = 1 << 29
	FlagV uint32 = 1 << 28
)

// Errores devueltos por Paso. Cada error se acompaña de un evento en
// Diagnostico con la categoría "no-implementado" o "memoria".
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
// instrucción más 8, y en Thumb más 4 (con el bit 0 de la dirección limpio).
// Paso avanza el PC una instrucción, salvo en los saltos, que fijan el PC al
// destino. Ante un error también avanza el PC para no quedarse atrapado en la
// misma dirección.
type Interpretador struct {
	Registros   *core.Registros
	Memoria     core.Memoria32
	Diagnostico core.Diagnostico
	Thumb       bool
}

// NuevoInterpretador crea un intérprete sobre el estado compartido con el
// núcleo. El diagnóstico puede ser nil: en ese caso solo se devuelve el error.
func NuevoInterpretador(registros *core.Registros, memoria core.Memoria32, diagnostico core.Diagnostico) *Interpretador {
	return &Interpretador{
		Registros:   registros,
		Memoria:     memoria,
		Diagnostico: diagnostico,
	}
}

// Paso ejecuta una instrucción. Devuelve nil si se ejecutó, o uno de los
// errores anteriores cuando la instrucción no está soportada o el acceso a
// memoria es inválido; en ambos casos emite el evento de diagnóstico
// correspondiente.
func (i *Interpretador) Paso() error {
	if i.Registros == nil || i.Memoria == nil {
		i.emitir("cpu", "interpretador sin registros o memoria")
		return ErrSinEstado
	}

	base := i.Registros.R[15]
	if i.Thumb {
		base &^= 1 // el bit 0 del PC Thumb indica estado, no dirección
	}

	var palabra uint32
	if i.Thumb {
		if err := i.comprobarRango(base, 2, "captura16"); err != nil {
			i.avanzarDesde(base, 2)
			return err
		}
		palabra = uint32(i.Memoria.Leer16(base))
	} else {
		if err := i.comprobarRango(base, 4, "captura32"); err != nil {
			i.avanzarDesde(base, 4)
			return err
		}
		palabra = i.Memoria.Leer32(base)
	}

	decodificador := Decodificador{Thumb: i.Thumb}
	instruccion := decodificador.Decodificar(palabra)
	if !instruccion.Valida {
		i.emitir("no-implementado", instruccion.Motivo)
		i.avanzarDesde(base, instruccion.Tamano)
		return ErrNoImplementado
	}

	pcOperando := base + 8
	if i.Thumb {
		pcOperando = base + 4
	}

	switch instruccion.Operacion {
	case OperacionMOV, OperacionADD, OperacionSUB:
		i.ejecutarDatos(instruccion, pcOperando)
	case OperacionCMP:
		i.ejecutarComparacion(instruccion, pcOperando)
	case OperacionB, OperacionBL:
		i.ejecutarSalto(instruccion, base, pcOperando)
		return nil
	case OperacionLDR, OperacionSTR:
		if err := i.ejecutarMemoria(instruccion, pcOperando); err != nil {
			i.avanzarDesde(base, instruccion.Tamano)
			return err
		}
	}

	i.avanzarDesde(base, instruccion.Tamano)
	return nil
}

func (i *Interpretador) ejecutarDatos(instr Instruccion, pcOperando uint32) {
	var a uint32
	if instr.Operacion != OperacionMOV {
		a = i.leerRegistro(instr.Rn, pcOperando)
	}
	b, carry := i.operando2(instr, pcOperando)

	var resultado uint32
	switch instr.Operacion {
	case OperacionMOV:
		resultado = b
	case OperacionADD:
		resultado = a + b
	case OperacionSUB:
		resultado = a - b
	}
	i.Registros.R[instr.Rd] = resultado

	if !instr.ActualizarFlags {
		return
	}
	switch instr.Operacion {
	case OperacionMOV:
		i.actualizarNZ(resultado)
		i.fijarC(carry)
	case OperacionADD:
		i.actualizarAdicion(a, b, resultado)
	case OperacionSUB:
		i.actualizarResta(a, b, resultado)
	}
}

func (i *Interpretador) ejecutarComparacion(instr Instruccion, pcOperando uint32) {
	a := i.leerRegistro(instr.Rn, pcOperando)
	b, _ := i.operando2(instr, pcOperando)
	i.actualizarResta(a, b, a-b)
}

func (i *Interpretador) ejecutarSalto(instr Instruccion, base, pcOperando uint32) {
	if instr.Operacion == OperacionBL {
		i.Registros.R[14] = base + instr.Tamano // dirección de la instrucción siguiente
	}
	i.Registros.R[15] = uint32(int32(pcOperando) + instr.Desplazamiento)
}

func (i *Interpretador) ejecutarMemoria(instr Instruccion, pcOperando uint32) error {
	direccionBase := i.leerRegistro(instr.Rn, pcOperando)
	direccion := uint32(int32(direccionBase) + instr.Desplazamiento)

	if direccion&0x3 != 0 {
		i.emitir("memoria", fmt.Sprintf("acceso desalineado: dirección %d", direccion))
		return ErrDesalineado
	}

	operacion := "escritura32"
	if instr.Operacion == OperacionLDR {
		operacion = "lectura32"
	}
	if err := i.comprobarRango(direccion, 4, operacion); err != nil {
		return err
	}

	if instr.Operacion == OperacionLDR {
		i.Registros.R[instr.Rd] = i.Memoria.Leer32(direccion)
	} else {
		i.Memoria.Escribir32(direccion, i.Registros.R[instr.Rd])
	}
	return nil
}

// operando2 devuelve el segundo operando y el carry que sale del desplazador.
func (i *Interpretador) operando2(instr Instruccion, pcOperando uint32) (uint32, uint32) {
	if instr.Tipo == OperandoInmediato {
		carry := uint32(0)
		if i.Registros.CPSR&FlagC != 0 {
			carry = 1
		}
		if instr.Rotacion != 0 {
			carry = instr.Inmediato >> 31
		}
		return instr.Inmediato, carry
	}

	valor := i.leerRegistro(instr.Rm, pcOperando)
	carryEntrada := uint32(0)
	if i.Registros.CPSR&FlagC != 0 {
		carryEntrada = 1
	}
	return desplazar(valor, instr.Turno, instr.Inmediato, carryEntrada)
}

func (i *Interpretador) leerRegistro(registro uint8, pcOperando uint32) uint32 {
	if registro == 15 {
		return pcOperando
	}
	return i.Registros.R[registro]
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
		if cantidad == 32 {
			return 0, valor >> 31
		}
		return valor >> cantidad, (valor >> (cantidad - 1)) & 1
	case DesplazamientoASR:
		if cantidad == 0 {
			cantidad = 32 // ASR #0 se codifica como ASR #32
		}
		if cantidad == 32 {
			if valor&FlagN != 0 {
				return 0xFFFFFFFF, 1
			}
			return 0, 0
		}
		return uint32(int32(valor) >> cantidad), (valor >> (cantidad - 1)) & 1
	default: // ROR / RRX
		if cantidad == 0 {
			// RRX: rotación extendida con el carry de entrada.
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

func (i *Interpretador) actualizarAdicion(a, b, resultado uint32) {
	i.actualizarNZ(resultado)
	if (uint64(a)+uint64(b))>>32 != 0 {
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
	tamano := i.Memoria.Tamano()
	if direccion > tamano || ancho > tamano-direccion {
		i.emitir("memoria", fmt.Sprintf("%s fuera de rango: dirección %d, ancho %d, tamaño %d", operacion, direccion, ancho, tamano))
		return ErrFueraDeRango
	}
	return nil
}

func (i *Interpretador) avanzarDesde(base, ancho uint32) {
	i.Registros.R[15] = base + ancho
}

func (i *Interpretador) emitir(categoria, mensaje string) {
	if i.Diagnostico != nil {
		i.Diagnostico.Evento(categoria, mensaje)
	}
}
