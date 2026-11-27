// Package aarch64 contiene la base del intérprete AArch64 del proyecto (D1
// reabierto). Es código propio: no se han leído ni copiado implementaciones
// ajenas, sólo las codificaciones públicas del ISA.
package aarch64

// Operacion identifica la semántica de una instrucción AArch64.
type Operacion uint8

const (
	OperacionNoImplementada Operacion = iota
	OperacionMOVZ
	OperacionMOVK
	OperacionADD
	OperacionSUB
	OperacionB
	OperacionRET
	OperacionLDR
	OperacionSTR
	OperacionSVC
	OperacionADDS
	OperacionSUBS
	OperacionLSL
	OperacionLSR
	OperacionASR
	OperacionCBZ
	OperacionCBNZ
	OperacionBL
	OperacionMOV
	OperacionLDP
	OperacionSTP
	OperacionADR
	OperacionTBZ
	OperacionTBNZ
	OperacionBLR
	OperacionBR
	OperacionLDRB
	OperacionSTRB
	OperacionLDRH
	OperacionSTRH
)

// Instruccion es una descripción pura de la palabra de 32 bits.
type Instruccion struct {
	Operacion  Operacion
	Rd         uint8
	Rn         uint8
	Rt         uint8
	Rm         uint8
	Inmediato  uint64
	Halfword   uint16 // media palabra original de MOVZ/MOVK
	Shift      uint8  // desplazamiento en bits de MOVZ/MOVK
	ActualizarFlags bool
	Direccion  uint64 // desplazamiento relativo para B, byte para LDR/STR
	Valida     bool
	Motivo     string
}

func noImplementada(motivo string) Instruccion {
	return Instruccion{Operacion: OperacionNoImplementada, Motivo: motivo, Valida: false}
}

// Decodificar interpreta las codificaciones A64 implementadas.
func Decodificar(palabra uint32) Instruccion {
	switch {
	// MOVZ: sf=1, opc=10, 100101, hw, imm16, Rd.
	case palabra&0x7F800000 == 0x52800000:
		hw := uint8((palabra>>21)&0x3) * 16
		media := uint16((palabra >> 5) & 0xFFFF)
		return Instruccion{
			Operacion: OperacionMOVZ,
			Rd:        uint8(palabra & 0x1F),
			Inmediato: uint64(media) << hw,
			Halfword:  media,
			Shift:     hw,
			Valida:    true,
		}
	// MOVK: sf=1, opc=11.
	case palabra&0x7F800000 == 0x62800000:
		hw := uint8((palabra>>21)&0x3) * 16
		media := uint16((palabra >> 5) & 0xFFFF)
		return Instruccion{
			Operacion: OperacionMOVK,
			Rd:        uint8(palabra & 0x1F),
			Inmediato: uint64(media) << hw,
			Halfword:  media,
			Shift:     hw,
			Valida:    true,
		}
	// ADDS/SUBS inmediatos (S=1). Rd=31 descarta el resultado (CMP/CMN).
	case palabra&0x7F000000 == 0x31000000 || palabra&0x7F000000 == 0x71000000:
		operacion := OperacionADDS
		if palabra&0x7F000000 == 0x71000000 {
			operacion = OperacionSUBS
		}
		inmediato := uint64((palabra >> 10) & 0xFFF)
		if (palabra>>22)&1 == 1 {
			inmediato <<= 12
		}
		return Instruccion{
			Operacion:       operacion,
			Rd:              uint8(palabra & 0x1F),
			Rn:              uint8((palabra >> 5) & 0x1F),
			Inmediato:       inmediato,
			ActualizarFlags: true,
			Valida:          true,
		}

	// Desplazamiento inmediato LSL/LSR/ASR de registro.
	case palabra&0x7F800000 == 0x53800000:
		tipo := (palabra >> 21) & 0x3
		operacion := OperacionLSL
		if tipo == 1 {
			operacion = OperacionLSR
		} else if tipo == 2 {
			operacion = OperacionASR
		} else if tipo != 0 {
			return noImplementada("tipo de desplazamiento AArch64 no soportado")
		}
		return Instruccion{
			Operacion: operacion,
			Rd:        uint8(palabra & 0x1F),
			Rm:        uint8((palabra >> 5) & 0x1F),
			Inmediato: uint64((palabra >> 10) & 0x3F),
			Valida:    true,
		}

	// CBZ / CBNZ: prueba de registro con salto relativo de 19 bits.
	case palabra&0x7F000000 == 0x34000000 || palabra&0x7F000000 == 0x35000000:
		operacion := OperacionCBZ
		if palabra&0x7F000000 == 0x35000000 {
			operacion = OperacionCBNZ
		}
		imm19 := (palabra >> 5) & 0x7FFFF
		offset := uint64(int64(int32(imm19<<13)>>13) * 4)
		return Instruccion{
			Operacion: operacion,
			Rt:        uint8(palabra & 0x1F),
			Direccion: offset,
			Valida:    true,
		}

	// MOV (registro) como ORR xRd, xzr, xRm.
	case (palabra>>21)&0x7FF == 0x550 && (palabra>>10)&0x3F == 0 && (palabra>>5)&0x1F == 0x1F:
		return Instruccion{
			Operacion: OperacionMOV,
			Rd:        uint8(palabra & 0x1F),
			Rm:        uint8((palabra >> 16) & 0x1F),
			Valida:    true,
		}

	// ADD inmediato: sf=1, op=0, S=0, 10001, shift, imm12, Rn, Rd.
	case palabra&0x7F000000 == 0x11000000:
		inmediato := uint64((palabra >> 10) & 0xFFF)
		if (palabra>>22)&1 == 1 {
			inmediato <<= 12
		}
		return Instruccion{
			Operacion: OperacionADD,
			Rd:        uint8(palabra & 0x1F),
			Rn:        uint8((palabra >> 5) & 0x1F),
			Inmediato: inmediato,
			Valida:    true,
		}
	// SUB inmediato: sf=1, op=1, S=0.
	case palabra&0x7F000000 == 0x51000000:
		inmediato := uint64((palabra >> 10) & 0xFFF)
		if (palabra>>22)&1 == 1 {
			inmediato <<= 12
		}
		return Instruccion{
			Operacion: OperacionSUB,
			Rd:        uint8(palabra & 0x1F),
			Rn:        uint8((palabra >> 5) & 0x1F),
			Inmediato: inmediato,
			Valida:    true,
		}
	// B: 000101 imm26 (desplazamiento con signo en words).
	case palabra&0xFC000000 == 0x14000000 || palabra&0xFC000000 == 0x94000000:
		operacion := OperacionB
		if palabra&0xFC000000 == 0x94000000 {
			operacion = OperacionBL
		}
		offset := int64(int32(palabra<<6) >> 6) * 4 // sign-extend de imm26 << 2
		return Instruccion{
			Operacion: operacion,
			Direccion: uint64(offset), // relativa al PC de la instrucción
			Valida:    true,
		}
	// BLR / BR: salto indirecto a registro, con y sin enlace.
	case palabra&0xFFFFFC1F == 0xD63F0000 || palabra&0xFFFFFC1F == 0xD61F0000:
		operacion := OperacionBR
		if palabra&0xFFFFFC1F == 0xD63F0000 {
			operacion = OperacionBLR
		}
		return Instruccion{
			Operacion: operacion,
			Rn:        uint8((palabra >> 5) & 0x1F),
			Valida:    true,
		}

	// LDRB/STRB y LDRH/STRH con desplazamiento sin escalar/escalado por 2.
	case palabra&0xFFC00000 == 0x39400000 || palabra&0xFFC00000 == 0x39000000 ||
		palabra&0xFFC00000 == 0x79400000 || palabra&0xFFC00000 == 0x79000000:
		operacion := OperacionSTRB
		escala := uint32(1)
		switch palabra & 0xFFC00000 {
		case 0x39400000:
			operacion = OperacionLDRB
		case 0x79400000:
			operacion = OperacionLDRH
			escala = 2
		case 0x79000000:
			operacion = OperacionSTRH
			escala = 2
		}
		return Instruccion{
			Operacion: operacion,
			Rt:        uint8(palabra & 0x1F),
			Rn:        uint8((palabra >> 5) & 0x1F),
			Inmediato: uint64((palabra>>10)&0xFFF) * uint64(escala),
			Valida:    true,
		}

	// LDP/STP con desplazamiento con signo escalado por 8.
	case palabra&0xFFC00000 == 0xA9400000 || palabra&0xFFC00000 == 0xA9000000:
		operacion := OperacionLDP
		if palabra&0xFFC00000 == 0xA9000000 {
			operacion = OperacionSTP
		}
		imm7 := (palabra >> 15) & 0x7F
		desplazamiento := int64(int8(imm7<<1)) * 8
		return Instruccion{
			Operacion: operacion,
			Rt:        uint8(palabra & 0x1F),
			Rd:        uint8((palabra >> 10) & 0x1F), // segundo registro del par
			Rn:        uint8((palabra >> 5) & 0x1F),
			Direccion: uint64(desplazamiento),
			Valida:    true,
		}

	// ADR: PC + desplazamiento con signo de 21 bits.
	case palabra&0x9F000000 == 0x10000000:
		immlo := uint32((palabra >> 29) & 0x3)
		immhi := uint32((palabra >> 5) & 0x7FFFF)
		valor := (immhi << 2) | immlo
		offset := uint64(int64(int32(valor<<11)>>11))
		return Instruccion{
			Operacion: OperacionADR,
			Rd:        uint8(palabra & 0x1F),
			Direccion: offset,
			Valida:    true,
		}

	// TBZ / TBNZ: prueba de bit y salto relativo de 14 bits.
	case palabra&0x7F000000 == 0x34000000 || palabra&0x7F000000 == 0x37000000:
		operacion := OperacionTBZ
		if palabra&0x7F000000 == 0x37000000 {
			operacion = OperacionTBNZ
		}
		imm14 := uint32((palabra >> 5) & 0x3FFF)
		bit5 := uint32((palabra >> 31) & 1)
		indiceBit := uint32((palabra >> 19) & 0x1F)
		valor15 := int64((bit5 << 14) | imm14)
		if valor15&0x4000 != 0 {
			valor15 -= 0x8000 // extensión de signo de 15 bits
		}
		offset := uint64(valor15 * 4)
		return Instruccion{
			Operacion: operacion,
			Rt:        uint8(palabra & 0x1F),
			Inmediato: uint64(indiceBit), // índice de bit
			Direccion: offset,
			Valida:    true,
		}

	// SVC: 110101000000 imm16 00001.
	case palabra&0xFFE0001F == 0xD4000001:
		return Instruccion{
			Operacion: OperacionSVC,
			Inmediato: uint64((palabra >> 5) & 0xFFFF),
			Valida:    true,
		}
	// RET: 1101011001011111 000000 Rn 00000.
	case palabra&0xFFFFFC1F == 0xD65F0000:
		return Instruccion{
			Operacion: OperacionRET,
			Rn:        uint8((palabra >> 5) & 0x1F),
			Valida:    true,
		}
	// LDR/STR de word sin desplazamiento escalado por 8.
	case palabra&0xFFC00000 == 0xF9400000 || palabra&0xFFC00000 == 0xF9000000:
		operacion := OperacionSTR
		if palabra&0xFFC00000 == 0xF9400000 {
			operacion = OperacionLDR
		}
		return Instruccion{
			Operacion: operacion,
			Rt:        uint8(palabra & 0x1F),
			Rn:        uint8((palabra >> 5) & 0x1F),
			Inmediato: uint64((palabra>>10)&0xFFF) * 8,
			Valida:    true,
		}
	default:
		return noImplementada("instrucción AArch64 no soportada")
	}
}
