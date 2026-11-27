// Package cpu contiene el intérprete ARMv7 de 32 bits del proyecto.
//
// La decodificación es pura: convierte una palabra de instrucción en una
// descripción, sin leer registros ni memoria. La ejecución vive en
// interprete.go. Este primer hito cubre únicamente MOV, ADD, SUB, CMP, B, BL,
// LDR, STR y las formas Thumb de 16 bits de MOV; cualquier otra palabra se
// describe como no implementada para que el intérprete la degrade con un
// evento en lugar de ejecutarla por error.
package cpu

// Operacion identifica la semántica que debe aplicar el intérprete.
type Operacion uint8

const (
	OperacionNoImplementada Operacion = iota
	OperacionMOV
	OperacionADD
	OperacionSUB
	OperacionCMP
	OperacionB
	OperacionBL
	OperacionLDR
	OperacionSTR
)

// TipoOperando indica cómo obtener el segundo operando de una instrucción.
type TipoOperando uint8

const (
	SinOperando TipoOperando = iota
	OperandoInmediato
	OperandoRegistro
	OperandoRegistroDesplazado
)

// TipoDesplazamiento codifica el desplazamiento aplicado a un registro.
const (
	DesplazamientoLSL uint8 = 0
	DesplazamientoLSR uint8 = 1
	DesplazamientoASR uint8 = 2
	DesplazamientoROR uint8 = 3 // con cantidad 0 significa RRX
)

// Instruccion es la descripción de una palabra de instrucción ya decodificada.
// Tamano se mide en bytes (4 en A32, 2 en Thumb de 16 bits, 4 en el prefijo
// Thumb-2 no soportado, para que el PC siga alineado con el flujo real).
type Instruccion struct {
	Operacion       Operacion
	Tipo            TipoOperando
	Tamano          uint32
	Rd              uint8  // destino (Rt en LDR/STR)
	Rn              uint8  // primer operando o base
	Rm              uint8  // segundo operando registro
	Inmediato       uint32 // valor inmediato ya rotado, o cantidad de desplazamiento
	Rotacion        uint8  // rotación del inmediato A32, para conservar el bit C
	Turno           uint8  // tipo de desplazamiento del registro
	Desplazamiento  int32  // bytes en B/BL, desplazamiento con signo en LDR/STR
	ActualizarFlags bool
	Valida          bool
	Motivo          string // explicación cuando Valida es falsa
}

// Decodificador traduce palabras de instrucción a descripciones. El campo
// Thumb selecciona el juego de 16 bits; en modo Thumb solo se usan los 16 bits
// bajos de la palabra recibida.
type Decodificador struct {
	Thumb bool
}

// Decodificar devuelve la descripción de palabra. Nunca devuelve una
// instrucción válida para un opcode fuera del subconjunto acordado.
func (d *Decodificador) Decodificar(palabra uint32) Instruccion {
	if d.Thumb {
		return decodificarThumb(uint16(palabra))
	}
	return decodificarA32(palabra)
}

func noImplementada(tamano uint32, motivo string) Instruccion {
	return Instruccion{
		Operacion: OperacionNoImplementada,
		Tamano:    tamano,
		Valida:    false,
		Motivo:    motivo,
	}
}

func decodificarA32(palabra uint32) Instruccion {
	// La ejecución condicional queda fuera del primer hito: solo se admite AL.
	if cond := palabra >> 28; cond != 0xE {
		return noImplementada(4, "condición distinta de AL")
	}

	switch (palabra >> 25) & 0x7 {
	case 0: // procesamiento de datos con registro desplazado
		return decodificarDatosRegistro(palabra)
	case 1: // procesamiento de datos con inmediato
		return decodificarDatosInmediato(palabra)
	case 5: // salto
		return decodificarSalto(palabra)
	}

	// carga/almacenamiento con desplazamiento inmediato
	if (palabra>>26)&0x3 == 1 && (palabra>>25)&0x1 == 0 {
		return decodificarCargaAlmacenamiento(palabra)
	}

	return noImplementada(4, "familia de opcode A32 no soportada")
}

func verificarDatos(opcode uint32, s bool, rn, rd uint8) string {
	switch opcode {
	case 0xD: // MOV: Rn debe ser cero y PC no puede ser destino
		if rn != 0 {
			return "MOV con Rn distinto de cero"
		}
		if rd == 15 {
			return "escritura en PC desde MOV"
		}
	case 0x4, 0x2: // ADD, SUB
		if rd == 15 {
			return "escritura en PC desde aritmética"
		}
	case 0xA: // CMP: S=1 y Rd debe ser cero
		if !s {
			return "CMP sin bit S"
		}
		if rd != 0 {
			return "CMP con Rd distinto de cero"
		}
	default:
		return "opcode de procesamiento de datos no soportado"
	}
	return ""
}

func operacionDatos(opcode uint32) Operacion {
	switch opcode {
	case 0xD:
		return OperacionMOV
	case 0x4:
		return OperacionADD
	case 0x2:
		return OperacionSUB
	default:
		return OperacionCMP
	}
}

func decodificarDatosRegistro(palabra uint32) Instruccion {
	if palabra&0x10 != 0 {
		return noImplementada(4, "desplazamiento por registro no soportado")
	}

	opcode := (palabra >> 21) & 0xF
	s := (palabra>>20)&0x1 == 1
	rn := uint8((palabra >> 16) & 0xF)
	rd := uint8((palabra >> 12) & 0xF)
	cantidad := uint32((palabra >> 7) & 0x1F)
	turno := uint8((palabra >> 5) & 0x3)
	rm := uint8(palabra & 0xF)

	if motivo := verificarDatos(opcode, s, rn, rd); motivo != "" {
		return noImplementada(4, motivo)
	}

	return Instruccion{
		Operacion:       operacionDatos(opcode),
		Tipo:            OperandoRegistroDesplazado,
		Tamano:          4,
		Rd:              rd,
		Rn:              rn,
		Rm:              rm,
		Inmediato:       cantidad,
		Turno:           turno,
		ActualizarFlags: s,
		Valida:          true,
	}
}

func decodificarDatosInmediato(palabra uint32) Instruccion {
	opcode := (palabra >> 21) & 0xF
	s := (palabra>>20)&0x1 == 1
	rn := uint8((palabra >> 16) & 0xF)
	rd := uint8((palabra >> 12) & 0xF)
	rotacion := uint8((palabra >> 8) & 0xF)
	inmediato := uint32(palabra & 0xFF)
	valor := ror32(inmediato, uint(rotacion)*2)

	if motivo := verificarDatos(opcode, s, rn, rd); motivo != "" {
		return noImplementada(4, motivo)
	}

	return Instruccion{
		Operacion:       operacionDatos(opcode),
		Tipo:            OperandoInmediato,
		Tamano:          4,
		Rd:              rd,
		Rn:              rn,
		Inmediato:       valor,
		Rotacion:        rotacion,
		ActualizarFlags: s,
		Valida:          true,
	}
}

func decodificarSalto(palabra uint32) Instruccion {
	esBL := (palabra>>24)&0x1 == 1
	// imm24 se desplaza dos bits y se extiende por signo hasta 26 bits.
	desplazamiento := int32(palabra&0xFFFFFF) << 2
	if palabra&0x800000 != 0 {
		desplazamiento -= 1 << 26
	}
	operacion := OperacionB
	if esBL {
		operacion = OperacionBL
	}

	return Instruccion{
		Operacion:      operacion,
		Tamano:         4,
		Desplazamiento: desplazamiento,
		Valida:         true,
	}
}

func decodificarCargaAlmacenamiento(palabra uint32) Instruccion {
	p := (palabra>>24)&0x1 == 1
	u := (palabra>>23)&0x1 == 1
	byteeo := (palabra>>22)&0x1 == 1
	writeback := (palabra>>21)&0x1 == 1
	esCarga := (palabra>>20)&0x1 == 1
	rn := uint8((palabra >> 16) & 0xF)
	rt := uint8((palabra >> 12) & 0xF)

	if byteeo {
		return noImplementada(4, "LDRB/STRB no soportado")
	}
	if !p || writeback {
		return noImplementada(4, "indexación posterior o con writeback no soportada")
	}
	if rt == 15 {
		return noImplementada(4, "carga/almacenamiento sobre PC no soportado")
	}

	desplazamiento := int32(palabra & 0xFFF)
	if !u {
		desplazamiento = -desplazamiento
	}

	operacion := OperacionSTR
	if esCarga {
		operacion = OperacionLDR
	}

	return Instruccion{
		Operacion:      operacion,
		Tamano:         4,
		Rd:             rt,
		Rn:             rn,
		Desplazamiento: desplazamiento,
		Valida:         true,
	}
}

func decodificarThumb(media uint16) Instruccion {
	// Los prefijos 11101/11110/11111 anuncian instrucciones Thumb-2 de 32
	// bits. Se descartan de dos en dos bytes para no perder la sincronización.
	if media>>11 >= 0x1D {
		return noImplementada(4, "Thumb-2 de 32 bits no soportado")
	}

	// MOVS <Rd>, #imm8  (00100 Rd:3 imm8:8)
	if media>>11 == 0b00100 {
		return Instruccion{
			Operacion:       OperacionMOV,
			Tipo:            OperandoInmediato,
			Tamano:          2,
			Rd:              uint8((media >> 8) & 0x7),
			Inmediato:       uint32(media & 0xFF),
			ActualizarFlags: true,
			Valida:          true,
		}
	}

	// MOV <Rd>, <Rm>  (010001 10 D Rm:4 Rd:3)
	if media>>8 == 0x46 {
		rd := uint8(media&0x7) | uint8((media>>7)&0x1)<<3
		return Instruccion{
			Operacion: OperacionMOV,
			Tipo:      OperandoRegistroDesplazado,
			Tamano:    2,
			Rd:        rd,
			Rm:        uint8((media >> 3) & 0xF),
			Valida:    true,
		}
	}

	return noImplementada(2, "instrucción Thumb de 16 bits no soportada")
}

// ror32 rota una palabra 32 bits hacia la derecha. ARM usa rotaciones pares
// en el inmediato de procesamiento de datos (0..30).
func ror32(valor uint32, n uint) uint32 {
	n %= 32
	if n == 0 {
		return valor
	}
	return (valor >> n) | (valor << (32 - n))
}
