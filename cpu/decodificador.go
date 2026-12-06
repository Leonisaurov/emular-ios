// Package cpu contiene el intérprete ARMv7 de 32 bits del proyecto.
//
// La decodificación es pura: convierte una palabra de instrucción en una
// descripción, sin leer registros ni memoria. La ejecución vive en
// interprete.go. El subconjunto cubre procesamiento de datos A32, saltos,
// carga/almacenamiento, LDM/STM, SVC (HLE) y el núcleo de Thumb de 16 bits,
// incluido BL de 32 bits. Cualquier otra palabra se describe como no
// implementada para que el intérprete la degrade con un evento en lugar de
// ejecutarla por error.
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
	// Procesamiento de datos ampliado.
	OperacionAND
	OperacionORR
	OperacionEOR
	OperacionBIC
	OperacionMVN
	OperacionADC
	OperacionSBC
	OperacionRSB
	OperacionRSC
	OperacionCMN
	OperacionTST
	OperacionTEQ
	OperacionMUL
	OperacionMLA
	OperacionMULL
	// Sistema, saltos de registro y memoria.
	OperacionSVC
	OperacionBX
	OperacionLDRB
	OperacionSTRB
	OperacionLDRH
	OperacionSTRH
	OperacionLDM
	OperacionSTM
	OperacionLDRSB
	OperacionLDRSH
	OperacionMRS
	OperacionMSR
	OperacionMOVW
	OperacionMOVT
	OperacionPUSH
	OperacionPOP
	OperacionLDRD
	OperacionSTRD
	OperacionTBB
	OperacionTBH
	OperacionCBZ
	OperacionCBNZ
	OperacionBLX
	OperacionCoproc   // MCR/MRC/CDP A32: operaciones de coprocesador del sistema
	OperacionVFPPila  // VPUSH/VPOP: ajuste de SP por registros VFP
	OperacionVFP      // VFP escalar: VMOV/VCVT/VADD/VMUL/VLDR/VSTR usados por scanf
	OperacionExtender // UXTB/SXTB/UXTH/SXTH y variantes con acumulación
	OperacionNOP      // NOP/YIELD/WFE/WFI/SEV (0xBF00..0xBFFF)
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
// Tamano se mide en bytes (4 en A32, 2 en Thumb16, 4 en BL Thumb de 32 bits).
type Instruccion struct {
	// Campos de 4 bytes primero y los de 1 byte al final: 56 bytes en vez de
	// 64, y la entrada de caché de decodificación queda en 64 exactos.
	Inmediato       uint32 // valor inmediato ya rotado, o cantidad de desplazamiento
	Desplazamiento  int32  // bytes en saltos, desplazamiento con signo en memoria
	Tamano          uint32
	RLista          uint16 // máscara de registros en LDM/STM
	Operacion       Operacion
	Tipo            TipoOperando
	Condicion       uint8 // código de condición ARM (0xE = AL)
	Rd              uint8 // destino (Rt en LDR/STR, Rn en Thumb de alto registro)
	Rn              uint8 // primer operando o base
	Rm              uint8 // segundo operando registro
	Rt              uint8 // registro probado en CBZ/CBNZ
	Ra              uint8 // acumulador en MLA
	Rs              uint8 // registro con la cantidad de desplazamiento
	Rotacion        uint8 // rotación del inmediato A32, para conservar el bit C
	Turno           uint8 // tipo de desplazamiento del registro
	Ancho           uint8 // 1, 2 o 4 bytes en accesos a memoria
	CampoCPSR       uint8 // máscara de campos en MSR
	ModoBloque      uint8 // LDM/STM: 01=IA, 11=IB, 00=DA, 10=DB
	ConSigno        bool  // LDRSB/LDRSH: extender el valor leído
	NegarOperando   bool  // ORN: negar el segundo operando
	ActualizarFlags bool
	EscribirBase    bool // writeback de la dirección base
	PostIndexado    bool // indexación posterior (la base se escribe siempre)
	PorRegistro     bool // la cantidad del desplazamiento sale de Rs
	OffsetRegistro  bool // la dirección usa un registro desplazado (Rm/Rs)
	Decrementar     bool // PUSH: decrementa SP antes de escribir
	Cuatro          bool // NEON con Q=1: opera sobre 4 carriles (dos registros d)
	SegundoHalfword bool // instrucción Thumb de 32 bits necesita la segunda media palabra
	DestinoARM      bool // BLX inmediato con destino A32 (cambia de Thumb a ARM)
	Valida          bool
	Motivo          string // explicación cuando Valida es falsa
}

// Decodificador traduce palabras de instrucción a descripciones. El campo
// Thumb selecciona el juego de 16 bits; en modo Thumb los 16 bits bajos son la
// primera media palabra y los altos, la segunda (para BL de 32 bits).
type Decodificador struct {
	Thumb bool
}

// Decodificar devuelve la descripción de palabra. Nunca devuelve una
// instrucción válida para un opcode fuera del subconjunto acordado.
func (d *Decodificador) Decodificar(palabra uint32) Instruccion {
	if instr, ok := decodificarVFPPila(palabra); ok {
		return instr
	}
	if !d.Thumb {
		cond := uint8(palabra >> 28)
		if instr, ok := decodificarVFPEscalar(palabra, cond); ok {
			return instr
		}
	}
	if d.Thumb {
		return decodificarThumb(palabra)
	}
	return decodificarA32(palabra)
}

// decodificarVFPPila reconoce VPUSH/VPOP (VSTMDB/VLDMIA sp!) en A32 y
// Thumb-2. Aunque el valor de los registros VFP no se modela, el efecto sobre
// SP es real: sin él, los marcos de las funciones C++ quedan desalineados.
// decodificarExtender reconoce UXTB/SXTB/UXTH/SXTH y sus variantes con
// acumulación (UXTAB, SXTAH, ...). Rn=0xF indica la forma sin acumular.
func decodificarExtender(palabra uint32, cond uint8) (Instruccion, bool) {
	if (palabra>>25)&0x7 != 0x3 || (palabra>>4)&0xF != 0x7 {
		return Instruccion{}, false
	}
	var ancho uint8
	var conSigno bool
	switch (palabra >> 20) & 0xF {
	case 0x8, 0xA:
		ancho, conSigno = 1, true
	case 0xB:
		ancho, conSigno = 2, true
	case 0xC, 0xE:
		ancho, conSigno = 1, false
	case 0xF:
		ancho, conSigno = 2, false
	default:
		return Instruccion{}, false
	}
	rn := uint8((palabra >> 16) & 0xF)
	tipo := SinOperando
	if rn != 0xF {
		tipo = OperandoRegistro // forma con acumulación: Rd = Rn + extend(Rm)
	}
	return Instruccion{
		Operacion:       OperacionExtender,
		Tipo:            tipo,
		Tamano:          4,
		Condicion:       cond,
		Rd:              uint8((palabra >> 12) & 0xF),
		Rn:              rn,
		Rm:              uint8(palabra & 0xF),
		Inmediato:       uint32((palabra>>8)&0x3) * 8, // rotación del byte/halfword
		Ancho:           ancho,
		ConSigno:        conSigno,
		ActualizarFlags: false,
		Valida:          true,
	}, true
}

func decodificarVFPPila(palabra uint32) (Instruccion, bool) {
	// Thumb-2: la primera media palabra codifica VSTMDB/VLDMIA sp! y la
	// segunda lleva los registros (Dd en 15:12 e imm8 en 7:0). El chequeo
	// A32 de más abajo no reconoce esta disposición, así que `vpush
	// {d8-d15}` caía en VFP escalar y ajustaba SP como si fueran 10
	// registros, dejando el marco 0x50 corto.
	primera := uint16(palabra)
	segunda := uint16(palabra >> 16)
	switch primera {
	case 0xED2D, 0xED6D: // VPUSH {d...}
		n := uint32(segunda&0xFF) >> 1
		if n == 0 {
			return Instruccion{}, false
		}
		return Instruccion{
			Operacion:       OperacionVFPPila,
			Tamano:          4,
			Condicion:       0xE,
			Rn:              uint8((segunda >> 12) & 0xF),
			Rm:              uint8(n),
			ConSigno:        true,
			Desplazamiento:  -int32(n) * 8,
			SegundoHalfword: true,
			Valida:          true,
		}, true
	case 0xECBD, 0xECFD: // VPOP {d...}
		n := uint32(segunda&0xFF) >> 1
		if n == 0 {
			return Instruccion{}, false
		}
		return Instruccion{
			Operacion:       OperacionVFPPila,
			Tamano:          4,
			Condicion:       0xE,
			Rn:              uint8((segunda >> 12) & 0xF),
			Rm:              uint8(n),
			Desplazamiento:  int32(n) * 8,
			SegundoHalfword: true,
			Valida:          true,
		}, true
	}
	if palabra&0x000F0F00 != 0x000D0B00 { // Rn = SP y marcador VFP 1011
		return Instruccion{}, false
	}
	var delta int32
	switch palabra & 0xFFFF0F00 {
	case 0xED2D0B00, 0xED6D0B00: // VPUSH: VSTMDB sp!, ...
		delta = -int32((palabra&0xFF)>>1) * 8
	case 0xECBD0B00, 0xECFD0B00: // VPOP: VLDMIA sp!, ...
		delta = int32((palabra&0xFF)>>1) * 8
	default:
		return Instruccion{}, false
	}
	return Instruccion{
		Operacion:      OperacionVFPPila,
		Tamano:         4,
		Condicion:      uint8(palabra >> 28),
		Rn:             uint8((palabra >> 12) & 0xF), // primer registro d
		Rm:             uint8((palabra & 0xFF) >> 1), // cuántos registros d
		ConSigno:       delta < 0,                    // VPUSH guarda; VPOP restaura
		Desplazamiento: delta,
		Valida:         true,
	}, true
}

func noImplementada(tamano uint32, motivo string) Instruccion {
	return Instruccion{
		Operacion: OperacionNoImplementada,
		Tamano:    tamano,
		Condicion: 0xE,
		Valida:    false,
		Motivo:    motivo,
	}
}

func decodificarA32(palabra uint32) Instruccion {
	cond := uint8(palabra >> 28)
	// BLX inmediato: 1111 101 H imm24. Es incondicional y conmuta a Thumb.
	if consecuencia := palabra & 0xFE000000; consecuencia == 0xFA000000 || consecuencia == 0xFB000000 {
		imm := int32(palabra & 0xFFFFFF)
		if imm&0x800000 != 0 {
			imm -= 1 << 24
		}
		desplazamiento := imm<<2 | int32((palabra>>24)&1)<<1
		return Instruccion{
			Operacion:      OperacionBLX,
			Tipo:           OperandoInmediato,
			Tamano:         4,
			Condicion:      0xE, // incondicional; AL evita el filtro de condición
			Desplazamiento: desplazamiento,
			Valida:         true,
		}
	}
	if cond == 0xF {
		// NEON de tres registros sobre f32 (vadd/vceq/vmla) en A32.
		if instr, ok := decodificarNEONA32(palabra); ok {
			return instr
		}
		// Espacio incondicional VFP (vmul.f32, vldr, ...): la app lo usa
		// en sio2Perspective. No se modela el banco VFP, pero el espacio
		// de coprocesador debe ejecutarse como observado, no rechazarse.
		if familia := (palabra >> 25) & 0x7; familia == 0x1 || familia == 0x3 {
			return Instruccion{
				Operacion: OperacionCoproc,
				Tamano:    4,
				Condicion: 0xE,
				Inmediato: (palabra >> 8) & 0xF,
				Valida:    true,
			}
		}
		return noImplementada(4, "condición 0xF no soportada")
	}

	// SVC: cond 1111 en los bits 27..24. Es el punto de entrada HLE.
	if (palabra>>24)&0xF == 0xF {
		return Instruccion{
			Operacion: OperacionSVC,
			Tipo:      OperandoInmediato,
			Tamano:    4,
			Condicion: cond,
			Inmediato: palabra & 0xFFFFFF,
			Valida:    true,
		}
	}

	// BLX (registro): 0001 0010 1111 1111 1111 0011 Rm. Enlaza LR y
	// cambia a Thumb según el bit 0 del registro destino.
	if palabra&0x0FFFFFF0 == 0x012FFF30 {
		return Instruccion{
			Operacion: OperacionBLX,
			Tipo:      OperandoRegistro,
			Tamano:    4,
			Condicion: cond,
			Rm:        uint8(palabra & 0xF),
			Valida:    true,
		}
	}

	// BX: 0001 0010 1111 1111 1111 0001 Rm. Cambia a Thumb según bit 0.
	if palabra&0x0FFFFFF0 == 0x012FFF10 {
		return Instruccion{
			Operacion: OperacionBX,
			Tipo:      OperandoRegistro,
			Tamano:    4,
			Condicion: cond,
			Rm:        uint8(palabra & 0xF),
			Valida:    true,
		}
	}

	// MRS: cond 00010 R 00 1111 Rd 0000 0000 0000. El bit R distingue
	// CPSR/SPSR; este núcleo no conserva SPSR y devuelve CPSR en ambos casos.
	if palabra&0x0FFF0FFF == 0x010F0000 {
		rd := uint8((palabra >> 12) & 0xF)
		if rd == 15 {
			return noImplementada(4, "MRS sobre PC")
		}
		return Instruccion{
			Operacion: OperacionMRS,
			Tipo:      OperandoRegistro,
			Tamano:    4,
			Condicion: cond,
			Rd:        rd,
			Valida:    true,
		}
	}

	// MSR (registro): cond 0001 0 R 10 campo 1111 0000 0000 Rm.
	if (palabra>>24)&0xF == 0x1 && (palabra>>22)&0x3 == 0 &&
		(palabra>>21)&0x1 == 1 && (palabra>>20)&0x1 == 0 &&
		(palabra>>12)&0xF == 0xF {
		rm := uint8(palabra & 0xF)
		if rm == 15 {
			return noImplementada(4, "MSR desde PC")
		}
		return Instruccion{
			Operacion: OperacionMSR,
			Tipo:      OperandoRegistro,
			Tamano:    4,
			Condicion: cond,
			Rm:        rm,
			CampoCPSR: uint8((palabra >> 16) & 0xF),
			Valida:    true,
		}
	}

	// MOVW / MOVT de A32: cond 0011 0000/0100 imm4 Rd imm12. Se comprueba
	// antes del procesamiento de datos inmediato porque comparte su hueco de
	// codificación (opcode 8/10 con S=0 y Rn=15).
	if salvaguarda := palabra & 0x0FF00000; salvaguarda == 0x03000000 || salvaguarda == 0x03400000 {
		rd := uint8((palabra >> 12) & 0xF)
		if rd == 15 {
			return noImplementada(4, "MOVW/MOVT con destino PC")
		}
		operacion := OperacionMOVW
		if salvaguarda == 0x03400000 {
			operacion = OperacionMOVT
		}
		inmediato := ((palabra>>16)&0xF)<<12 | (palabra & 0xFFF)
		return Instruccion{
			Operacion: operacion,
			Tipo:      OperandoInmediato,
			Tamano:    4,
			Condicion: cond,
			Rd:        rd,
			Inmediato: inmediato,
			Valida:    true,
		}
	}

	// SMULL/UMULL/SMLAL/UMLAL: 00001 U A S RdHi RdLo Rs 1001 Rm.
	// Sin ellos el cociente de una división por constante (secuencia
	// smull+asr+sub) deja el registro alto igual al bajo y el índice
	// resultante apunta fuera de la pila.
	if palabra&0x0F8000F0 == 0x00800090 {
		hi := uint8((palabra >> 16) & 0xF)
		lo := uint8((palabra >> 12) & 0xF)
		if hi == 15 || lo == 15 {
			return noImplementada(4, "escritura en PC desde multiplicación larga")
		}
		marca := uint8(0)
		if palabra&(1<<22) == 0 {
			marca |= 1 // U=0: UMULL/UMLAL (sin signo)
		}
		if palabra&(1<<21) != 0 {
			marca |= 2 // A: acumula RdHi:RdLo
		}
		return Instruccion{
			Operacion:       OperacionMULL,
			Tamano:          4,
			Condicion:       cond,
			Rd:              hi,
			Ra:              lo,
			Rs:              uint8((palabra >> 8) & 0xF),
			Rm:              uint8(palabra & 0xF),
			CampoCPSR:       marca,
			ActualizarFlags: (palabra>>20)&1 == 1,
			Valida:          true,
		}
	}

	// MUL / MLA: 000000 A S Rd Ra Rs 1001 Rm.
	if palabra&0x0FC000F0 == 0x00000090 {
		rd := uint8((palabra >> 16) & 0xF)
		if rd == 15 {
			return noImplementada(4, "escritura en PC desde multiplicación")
		}
		ra := uint8((palabra >> 12) & 0xF)
		if ra == 15 {
			return noImplementada(4, "MLA con acumulador PC")
		}
		operacion := OperacionMUL
		if (palabra>>21)&1 == 1 {
			// El bit 21 distingue MLA de MUL; Ra puede ser r0 y sigue
			// siendo un acumulador válido.
			operacion = OperacionMLA
		}
		return Instruccion{
			Operacion:       operacion,
			Tamano:          4,
			Condicion:       cond,
			Rd:              rd,
			Rs:              uint8((palabra >> 8) & 0xF),
			Rm:              uint8(palabra & 0xF),
			Ra:              ra,
			ActualizarFlags: (palabra>>20)&1 == 1,
			Valida:          true,
		}
	}

	// Transferencias de media palabra / con signo (0001 U I 0 L ...). Se
	// comprueba antes del procesamiento de datos porque comparte bits 27..25
	// = 000. El patrón bit24=1, bit21=0, bit7=1 (S/H) y bit4=1 distingue
	// estas cargas de un ORR/ADD con desplazamiento por registro: el old
	// bit21==6 sólo cubría el desplazamiento inmediato (I=1).
	// El marcador de media palabra es bits[7:4] ∈ {B,D,F}. UMULL/MLA
	// también tienen bit7=1 y bit4=1, pero bits[6:5]=00: sin esta guarda
	// `umull r2,r3,r0,r3` (0xE0832390) se decodificaba como STRH y
	// escribía fuera de rango en el render real.
	if ((palabra>>24)&0xF == 0x1 || (palabra>>24)&0xF == 0x0) &&
		(palabra>>7)&0x1 == 1 && (palabra>>5)&0x3 != 0 && (palabra>>4)&0x1 == 1 {
		return decodificarMediaPalabra(palabra, cond)
	}

	// Extensiones de byte/halfword (0110 1xx1 ... 0111 Rm). Comparten el
	// espacio 011 con LDR/STR con desplazamiento por registro: sin este
	// filtro, `uxtb r1, r1` (0xE6EF1071) se ejecutaba como STRB sobre PC y
	// corrompía la instrucción siguiente.
	if instr, ok := decodificarExtender(palabra, cond); ok {
		return instr
	}

	switch (palabra >> 25) & 0x7 {
	case 6, 7: // coprocesador (MCR/MRC/CDP y VFP). En iOS son mantenimiento
		// de caché o punto flotante; se registra y se continúa.
		// el motor no tiene cachés físicas, así que se registra y se continúa.
		return Instruccion{
			Operacion: OperacionCoproc,
			Tamano:    4,
			Condicion: cond,
			Inmediato: (palabra >> 8) & 0xF, // número de coprocesador
			Valida:    true,
		}
	case 0: // procesamiento de datos con registro desplazado
		return decodificarDatosRegistro(palabra, cond)
	case 1: // procesamiento de datos con inmediato
		return decodificarDatosInmediato(palabra, cond)
	case 3: // carga/almacenamiento con desplazamiento de registro
		return decodificarCargaRegistro(palabra, cond)
	case 4: // LDM / STM
		return decodificarBloque(palabra, cond)
	case 5: // salto
		return decodificarSalto(palabra, cond)
	}

	// carga/almacenamiento con desplazamiento inmediato (bits 27..26 = 01)
	if (palabra>>26)&0x3 == 1 && (palabra>>25)&0x1 == 0 {
		return decodificarCargaAlmacenamiento(palabra, cond)
	}

	return noImplementada(4, "familia de opcode A32 no soportada")
}

// codigosDatos asocia el campo opcode de A32 con la operación ARM.
var codigosDatos = [...]Operacion{
	0x0: OperacionAND, 0x1: OperacionEOR, 0x2: OperacionSUB, 0x3: OperacionRSB,
	0x4: OperacionADD, 0x5: OperacionADC, 0x6: OperacionSBC, 0x7: OperacionRSC,
	0x8: OperacionTST, 0x9: OperacionTEQ, 0xA: OperacionCMP, 0xB: OperacionCMN,
	0xC: OperacionORR, 0xD: OperacionMOV, 0xE: OperacionBIC, 0xF: OperacionMVN,
}

func esSoloFlags(opcode uint32) bool {
	return opcode == 0x8 || opcode == 0x9 || opcode == 0xA || opcode == 0xB
}

// operacionDatosThumbRegistro traduce el campo opcode (bits 8..5 de la
// primera media palabra) de la familia Thumb-2 de registro desplazado.
func operacionDatosThumbRegistro(opcode uint32) Operacion {
	switch opcode {
	case 0x0:
		return OperacionAND
	case 0x1:
		return OperacionBIC
	case 0x2:
		// LSL.W/LSR.W/ASR.W se codifican como MOV desplazado (Rn=15).
		return OperacionMOV
	case 0x3:
		// ORN se convierte en MVN cuando Rn=PC; la forma con Rn real
		// reutiliza ORR y niega el segundo operando.
		return OperacionORR
	case 0x4:
		return OperacionEOR
	case 0x8:
		return OperacionADD
	case 0xA:
		return OperacionADC
	case 0xB:
		return OperacionSBC
	case 0xC:
		return OperacionORR
	case 0xD:
		return OperacionSUB
	case 0xE:
		return OperacionRSB
	default:
		return OperacionNoImplementada
	}
}

func verificarDatos(opcode uint32, s bool, rn, rd uint8) string {
	if esSoloFlags(opcode) {
		if !s {
			return "operación de comparación sin bit S"
		}
		if rd != 0 {
			return "operación de comparación con Rd distinto de cero"
		}
		return ""
	}
	// ADD/MOV a PC son patrones legítimos de tabla de saltos (pc = pc + rX*4).
	// El resto de las escrituras en PC siguen fuera del subconjunto.
	if rd == 15 && opcode != 0x4 && opcode != 0xD {
		return "escritura en PC desde procesamiento de datos"
	}
	if (opcode == 0xD || opcode == 0xF) && rn != 0 {
		return "MOV/MVN con Rn distinto de cero"
	}
	if opcode > 0xF {
		return "opcode de procesamiento de datos no soportado"
	}
	return ""
}

func operacionDatos(opcode uint32) Operacion {
	if opcode > 0xF {
		return OperacionNoImplementada
	}
	return codigosDatos[opcode]
}

func decodificarDatosRegistro(palabra uint32, cond uint8) Instruccion {
	opcode := (palabra >> 21) & 0xF
	s := (palabra>>20)&0x1 == 1
	rn := uint8((palabra >> 16) & 0xF)
	rd := uint8((palabra >> 12) & 0xF)
	cantidad := uint32((palabra >> 7) & 0x1F)
	rs := uint8((palabra >> 8) & 0xF)
	turno := uint8((palabra >> 5) & 0x3)
	rm := uint8(palabra & 0xF)
	porRegistro := palabra&0x10 != 0

	if motivo := verificarDatos(opcode, s, rn, rd); motivo != "" {
		return noImplementada(4, motivo)
	}
	if porRegistro && rs == 15 {
		return noImplementada(4, "desplazamiento por registro PC")
	}

	return Instruccion{
		Operacion:       operacionDatos(opcode),
		Tipo:            OperandoRegistroDesplazado,
		Tamano:          4,
		Condicion:       cond,
		Rd:              rd,
		Rn:              rn,
		Rm:              rm,
		Rs:              rs,
		Inmediato:       cantidad,
		Turno:           turno,
		PorRegistro:     porRegistro,
		ActualizarFlags: s,
		Valida:          true,
	}
}

func decodificarDatosInmediato(palabra uint32, cond uint8) Instruccion {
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
		Condicion:       cond,
		Rd:              rd,
		Rn:              rn,
		Inmediato:       valor,
		Rotacion:        rotacion,
		ActualizarFlags: s,
		Valida:          true,
	}
}

func decodificarSalto(palabra uint32, cond uint8) Instruccion {
	esBL := (palabra>>24)&0x1 == 1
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
		Condicion:      cond,
		Desplazamiento: desplazamiento,
		Valida:         true,
	}
}

func decodificarCargaAlmacenamiento(palabra uint32, cond uint8) Instruccion {
	p := (palabra>>24)&0x1 == 1
	u := (palabra>>23)&0x1 == 1
	byteeo := (palabra>>22)&0x1 == 1
	writeback := (palabra>>21)&0x1 == 1
	esCarga := (palabra>>20)&0x1 == 1
	rn := uint8((palabra >> 16) & 0xF)
	rt := uint8((palabra >> 12) & 0xF)

	if rt == 15 && esCarga {
		// LDR pc, [pc, #off] es una tabla de saltos literal: se admite.
	} else if rt == 15 {
		return noImplementada(4, "almacenamiento sobre PC no soportado")
	}
	if writeback && rn == rt {
		return noImplementada(4, "writeback con la base igual al dato")
	}

	desplazamiento := int32(palabra & 0xFFF)
	if !u {
		desplazamiento = -desplazamiento
	}
	if !p {
		writeback = true // indexación posterior siempre escribe la base
	}

	operacion := OperacionSTR
	ancho := uint8(4)
	if byteeo {
		ancho = 1
		if esCarga {
			operacion = OperacionLDRB
		} else {
			operacion = OperacionSTRB
		}
	} else if esCarga {
		operacion = OperacionLDR
	}

	return Instruccion{
		Operacion:      operacion,
		Tamano:         4,
		Condicion:      cond,
		Rd:             rt,
		Rn:             rn,
		Desplazamiento: desplazamiento,
		Ancho:          ancho,
		EscribirBase:   writeback,
		PostIndexado:   !p,
		Valida:         true,
	}
}

// decodificarCargaRegistro cubre la familia 011: la dirección es Rn más un
// registro desplazado, con pre/post-indexación y writeback opcionales.
func decodificarCargaRegistro(palabra uint32, cond uint8) Instruccion {
	p := (palabra>>24)&0x1 == 1
	u := (palabra>>23)&0x1 == 1
	byteeo := (palabra>>22)&0x1 == 1
	writeback := (palabra>>21)&0x1 == 1
	esCarga := (palabra>>20)&0x1 == 1
	rn := uint8((palabra >> 16) & 0xF)
	rt := uint8((palabra >> 12) & 0xF)
	cantidad := uint32((palabra >> 7) & 0x1F) // campo de desplazamiento
	turno := uint8((palabra >> 5) & 0x3)
	rm := uint8(palabra & 0xF) // registro con el desplazamiento

	if rt == 15 || rm == 15 {
		return noImplementada(4, "carga con registro de desplazamiento PC")
	}
	if writeback && rn == rm {
		return noImplementada(4, "writeback con el registro de desplazamiento como base")
	}
	if !p {
		writeback = true
	}

	operacion := OperacionSTR
	ancho := uint8(4)
	if byteeo {
		ancho = 1
		if esCarga {
			operacion = OperacionLDRB
		} else {
			operacion = OperacionSTRB
		}
	} else if esCarga {
		operacion = OperacionLDR
	}

	signo := int32(1)
	if !u {
		signo = -1
	}
	return Instruccion{
		Operacion:      operacion,
		Tamano:         4,
		Condicion:      cond,
		Rd:             rt,
		Rn:             rn,
		Rm:             rm,
		Inmediato:      cantidad,
		Turno:          turno,
		Desplazamiento: signo,
		Ancho:          ancho,
		OffsetRegistro: true,
		EscribirBase:   writeback,
		PostIndexado:   !p,
		Valida:         true,
	}
}

// decodificarMediaPalabra cubre STRH, LDRH, LDRSB y LDRSH en sus formas
// inmediata y con registro de desplazamiento.
func decodificarMediaPalabra(palabra uint32, cond uint8) Instruccion {
	u := (palabra>>23)&0x1 == 1
	esCarga := (palabra>>20)&0x1 == 1
	rn := uint8((palabra >> 16) & 0xF)
	rt := uint8((palabra >> 12) & 0xF)
	// Doubleword A32: bits 7..4 = 1111 -> STRD, 1101 -> LDRD. Guarda o
	// carga Rt y Rt+1; el desplazamiento son los nibbles 11..8 y 3..0.
	if nib := palabra & 0xF0; (palabra>>20)&0x1 == 0 && (nib == 0xF0 || nib == 0xD0) && rt != 14 {
		inmediato := uint32(((palabra>>8)&0xF)<<4) | (palabra & 0xF)
		desplazamiento := int32(inmediato)
		if (palabra>>23)&0x1 == 0 {
			desplazamiento = -desplazamiento
		}
		operacion := OperacionSTRD
		if nib == 0xD0 {
			operacion = OperacionLDRD
		}
		return Instruccion{
			Operacion:      operacion,
			Tamano:         4,
			Condicion:      cond,
			Rd:             rt,
			Ra:             rt + 1,
			Rn:             rn,
			Desplazamiento: desplazamiento,
			Ancho:          8,
			EscribirBase:   (palabra>>21)&0x1 == 1,
			Valida:         true,
		}
	}

	tipo := uint8((palabra >> 5) & 0x3)
	registroOffset := (palabra>>22)&0x1 == 0 // I=0: Rm en los 4 bits bajos

	if rt == 15 {
		return noImplementada(4, "media palabra sobre PC")
	}

	operacion := OperacionSTRH
	ancho := uint8(2)
	conSigno := false
	if esCarga {
		switch tipo {
		case 2:
			operacion, ancho, conSigno = OperacionLDRSB, 1, true
		case 3:
			operacion, conSigno = OperacionLDRSH, true
		default:
			operacion = OperacionLDRH
		}
	}

	instr := Instruccion{
		Operacion:    operacion,
		Tamano:       4,
		Condicion:    cond,
		Rd:           rt,
		Rn:           rn,
		Ancho:        ancho,
		ConSigno:     conSigno,
		EscribirBase: (palabra>>24)&0x1 == 0 || (palabra>>21)&0x1 == 1,
		PostIndexado: (palabra>>24)&0x1 == 0, // bit24=0: forma post-indexada
		Valida:       true,
	}
	if registroOffset {
		instr.Rm = uint8(palabra & 0xF)
		instr.OffsetRegistro = true
		instr.Desplazamiento = 1
		if !u {
			instr.Desplazamiento = -1
		}
		return instr
	}
	offset := ((palabra >> 8) & 0xF) << 4
	offset |= palabra & 0xF
	instr.Desplazamiento = int32(offset)
	if !u {
		instr.Desplazamiento = -int32(offset)
	}
	return instr
}

func modoBloqueA32(p, u bool) uint8 {
	modo := uint8(0)
	if p {
		modo |= 0b10
	}
	if u {
		modo |= 0b01
	}
	return modo
}

func decodificarBloque(palabra uint32, cond uint8) Instruccion {
	p := (palabra>>24)&0x1 == 1
	u := (palabra>>23)&0x1 == 1
	usuario := (palabra>>22)&0x1 == 1
	writeback := (palabra>>21)&0x1 == 1
	esCarga := (palabra>>20)&0x1 == 1
	rn := uint8((palabra >> 16) & 0xF)
	lista := uint16(palabra & 0xFFFF)

	if usuario && lista&(1<<15) != 0 {
		// S=1 con PC es un retorno de excepción (RFE): sí restaura CPSR.
		return noImplementada(4, "LDM/STM con restauración de CPSR no soportada")
	}
	// S=1 sin PC accede a los registros de usuario; en modo usuario (el único
	// que emula este núcleo) coinciden con el banco actual, así que el bloque
	// se ejecuta igual. bullet lo usa en btPoolAllocator::btPoolAllocator.
	if rn == 15 || lista == 0 {
		return noImplementada(4, "LDM/STM con base PC o lista vacía")
	}

	operacion := OperacionSTM
	if esCarga {
		operacion = OperacionLDM
	}
	return Instruccion{
		Operacion:    operacion,
		Tamano:       4,
		Condicion:    cond,
		Rn:           rn,
		RLista:       lista,
		EscribirBase: writeback,
		ModoBloque:   modoBloqueA32(p, u),
		Valida:       true,
	}
}

// expanciarThumbImm aplica ThumbExpandImm sobre i:imm3:imm8.
//
// Cuando imm12[11:10] != 0 la especificación no replica el byte: toma
// imm8|0x80 como valor de 8 bits y lo rota a la derecha según imm12[11:7].
// Sin esa rama `mov.w r1,#0x2a8` (0xF44F 0x712A) se expandía como
// 0x2A2A2A2A, y btPoolAllocator pedía un pool de 1 GB.
func expandirThumbImm(bitI, imm3, imm8 uint32) uint32 {
	imm12 := (bitI << 11) | (imm3 << 8) | imm8
	if imm12>>10 == 0 {
		switch (imm12 >> 8) & 0x3 {
		case 0:
			return imm8
		case 1:
			return imm8 | (imm8 << 16)
		case 2:
			return (imm8 << 8) | (imm8 << 24)
		default:
			return imm8 * 0x01010101
		}
	}
	unrot := (imm12 & 0x7F) | 0x80
	rot := (imm12 >> 7) & 0x1F
	if rot == 0 {
		return unrot
	}
	return unrot>>rot | unrot<<(32-rot)
}

func extenderFirma(valor uint32, bits uint) int32 {
	if valor&(1<<(bits-1)) != 0 {
		return int32(valor) - (1 << bits)
	}
	return int32(valor)
}

type formaMemoriaThumb2 struct {
	operacion Operacion
	ancho     uint8
	t2        bool // forma T2: imm12 siempre positivo y sin writeback
}

// formasMemoriaThumb2 separa las dos familias de transferencia inmediata de
// Thumb-2. La T2 (`1111 1000 1<op> Rn | Rt imm12`) lleva inmediato de 12 bits,
// suma siempre y no toca la base. La T3 (`1111 1000 0<op> Rn | Rt 1 P U W
// imm8`) codifica P/U/W: puede restar, ser post-indexada y escribir la base.
// Tratarlas igual rompía `strb r1,[r0,#1]!` de `_inflate_fast`: guardaba el
// literal en `r0-1` y nunca avanzaba el puntero de salida, con lo que el
// siguiente símbolo se decodificaba sin historial.
var formasMemoriaThumb2 = map[uint32]formaMemoriaThumb2{
	0xF8C0: {OperacionSTR, 4, true},
	0xF8D0: {OperacionLDR, 4, true},
	0xF880: {OperacionSTRB, 1, true}, 0xF890: {OperacionLDRB, 1, true},
	0xF8A0: {OperacionSTRH, 2, true}, 0xF8B0: {OperacionLDRH, 2, true},
	0xF990: {OperacionLDRSB, 1, true}, 0xF9B0: {OperacionLDRSH, 2, true},
	0xF800: {OperacionSTRB, 1, false}, 0xF810: {OperacionLDRB, 1, false},
	0xF820: {OperacionSTRH, 2, false}, 0xF830: {OperacionLDRH, 2, false},
	0xF910: {OperacionLDRSB, 1, false}, 0xF930: {OperacionLDRSH, 2, false},
}

func instruccionDatosThumb(operacion Operacion, tipo TipoOperando, rd, rn, rm uint8, inmediato uint32, turno uint8, flags bool) Instruccion {
	return Instruccion{
		Operacion:       operacion,
		Tipo:            tipo,
		Tamano:          2,
		Condicion:       0xE,
		Rd:              rd,
		Rn:              rn,
		Rm:              rm,
		Inmediato:       inmediato,
		Turno:           turno,
		ActualizarFlags: flags,
		Valida:          true,
	}
}

func decodificarThumb(palabra uint32) Instruccion {
	primera := uint16(palabra)
	segunda := uint16(palabra >> 16)

	// NOP y sugerencias (0xBF00..0xBFFF): ningún efecto arquitectural.
	if primera&0xFF00 == 0xBF00 {
		// 0xBF00..0xBFFF: NOP, YIELD, WFE, WFI, SEV y bloques IT. El
		// intérprete no modela aún la ejecución condicional de IT; se
		// degradan a NOP para que el bloque continúe.
		return Instruccion{
			Operacion: OperacionNOP,
			Tamano:    2,
			Condicion: 0xE,
			Valida:    true,
		}
	}

	// NEON en Thumb: la codificación es la de A32 con el campo de condición
	// plegado (h1 = 1110 1111 …). Se reconstruye la palabra A32 equivalente y
	// se reutiliza decodificarNEONA32, de modo que todas las familias
	// modeladas en A32 valen también en Thumb. Si no casa, se sigue con las
	// reglas específicas de abajo.
	if primera&0xFF00 == 0xEF00 {
		a32 := uint32(0xF0000000) | uint32(primera&0x0FFF)<<16 | uint32(segunda)
		if instr, ok := decodificarNEONA32(a32); ok {
			instr.Tamano = 4
			instr.SegundoHalfword = true
			return instr
		}
	}

	// Aritmética vectorial NEON de 3 registros sobre f32 (dos carriles):
	// 0xEF0x + opcode 0xD = vadd.f32, 0xEF2x = vsub.f32,
	// 0xFF0x = vmul.f32. Es la forma que sio2Perspective usa para la
	// matriz de cámara. Los índices VF son el doble del registro d.
	// NEON en Thumb (h1 = 1110 1111 …): se reordena a la palabra A32
	// equivalente (1111 0010 …) y se reutiliza decodificarNEONA32, de modo que
	// todas las familias modeladas en A32 valen también aquí. Si no casa, se
	// sigue con las reglas específicas de abajo.
	if primera&0xFF00 == 0xEF00 {
		a32 := uint32(0xF2000000) |
			uint32((primera>>7)&1)<<23 |
			uint32(primera&0xF)<<16 |
			uint32((primera>>4)&3)<<20 |
			uint32((primera>>6)&1)<<22 |
			uint32((segunda>>12)&0xF)<<12 |
			uint32(segunda&0x0FFF)
		if instr, ok := decodificarNEONA32(a32); ok {
			instr.Tamano = 4
			instr.SegundoHalfword = true
			return instr
		}
	}
	if ((primera&0xFF00 == 0xEF00) || (primera&0xFF00 == 0xFF00)) &&
		(segunda>>8)&0xF == 0xD {
		sz := (uint32(primera) >> 4) & 0x3
		var op int
		switch {
		case primera&0xFF00 == 0xEF00 && sz == 0:
			op = vfpSumaVector
		case primera&0xFF00 == 0xEF00 && sz == 2:
			op = vfpRestaVector
		case primera&0xFF00 == 0xFF00 && sz == 0:
			op = vfpProductoVector
		}
		if op != 0 {
			vd := uint8(((uint32(primera)>>6)&1)<<5) | uint8(((segunda>>12)&0xF)*2)
			vn := uint8((primera&0xF)*2) | uint8(((segunda>>7)&1)<<5)
			vm := uint8((segunda&0xF)*2) | uint8(((segunda>>5)&1)<<5)
			return Instruccion{
				Operacion:       OperacionVFP,
				Tipo:            OperandoInmediato,
				Tamano:          4,
				Condicion:       0xE,
				Rd:              vd,
				Rn:              vn,
				Rm:              vm,
				Inmediato:       uint32(op),
				SegundoHalfword: true,
				Valida:          true,
			}
		}
	}

	// VFP escalar de Thumb-2: las codificaciones son las mismas que en
	// A32 pero repartidas en dos medias palabras. Se reconstruye la palabra
	// (hw1<<16 | hw2) y se reutiliza el decodificador VFP existente. Incluye
	// el prefijo 0xEC/0xED, que es donde viven VLDR/VSTR de precisión simple
	// y doble (`vstr s12,[r2]` de sio2StringScanf): al no probarlos aquí,
	// caían en el manejador genérico de coprocesador y se ejecutaban como
	// no-op, así que el valor parseado nunca llegaba a memoria.
	if hw1 := primera & 0xFF00; hw1 == 0xEC00 || hw1 == 0xED00 ||
		hw1 == 0xEE00 || hw1 == 0xEF00 {
		// En Thumb-2 VFP no hay campo de condición (la primera media palabra
		// es 1110 11xx): se pasa AL para que el filtro de condición no aplique.
		if instr, ok := decodificarVFPEscalar((uint32(primera)<<16)|uint32(segunda), 0xE); ok {
			instr.Tamano = 4
			instr.SegundoHalfword = true
			return instr
		}
	}

	// ARM ARM DDI 0406, tabla 6.9: op1=11 y op2=1xxxxxx es instrucción de
	// coprocesador (MCR/MRC/CDP). El número de coprocesador está en bits 11:8.
	// Coprocesador Thumb-2 con prefijo 0xECxx/0xEDxx/0xEE/0xEF en hw1.
	if hw1 := primera & 0xFF00; hw1 == 0xEC00 || hw1 == 0xED00 ||
		hw1 == 0xEE00 || hw1 == 0xEF00 {
		return Instruccion{
			Operacion: OperacionCoproc,
			Tamano:    4,
			Condicion: 0xE,
			Inmediato: uint32((primera >> 8) & 0xF),
			Valida:    true,
		}
	}
	// TBB [Rn, Rm]: salto con tabla de bytes.
	if uint32(primera)&0xFFF0 == 0xE8D0 && uint32(segunda)&0xFFF0 == 0xF000 {
		return Instruccion{
			Operacion:       OperacionTBB,
			Tamano:          4,
			Condicion:       0xE,
			Rn:              uint8(primera & 0xF),
			Rm:              uint8(segunda & 0xF),
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// TBH [Rn, Rm, LSL #1]: salto con tabla de medias palabras.
	if uint32(primera)&0xFFF0 == 0xE8D0 && uint32(segunda)&0xFFF0 == 0xF010 {
		return Instruccion{
			Operacion:       OperacionTBH,
			Tamano:          4,
			Condicion:       0xE,
			Rn:              uint8(primera & 0xF),
			Rm:              uint8(segunda & 0xF),
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	if base := uint32(primera) & 0xFFF0; base == 0xE940 || base == 0xE900 ||
		base == 0xE9C0 || base == 0xE980 {
		operacion := OperacionSTRD
		if base == 0xE9C0 || base == 0xE980 {
			operacion = OperacionLDRD
		}
		signo := int32(1)
		if base == 0xE900 || base == 0xE980 {
			signo = -1
		}
		return Instruccion{
			Operacion:       operacion,
			Tamano:          4,
			Condicion:       0xE,
			Rd:              uint8((segunda >> 12) & 0xF),
			Ra:              uint8((segunda >> 8) & 0xF),
			Rn:              uint8(primera & 0xF),
			Desplazamiento:  signo * int32(segunda&0xFF) * 4,
			Ancho:           8,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// PUSH.W (STMDB SP!, reglist) y POP.W (LDMIA SP!, reglist).
	if primera == 0xE92D || primera == 0xE92D|0x4000 {
		if segunda == 0 {
			return noImplementada(4, "PUSH.W con lista vacía")
		}
		return Instruccion{
			Operacion:       OperacionPUSH,
			Tamano:          4,
			Condicion:       0xE,
			Rn:              13,
			RLista:          segunda,
			EscribirBase:    true,
			Decrementar:     true,
			SegundoHalfword: true,
			Valida:          true,
		}
	}
	if primera == 0xE8BD || primera == 0xE8BD|0x4000 {
		if segunda == 0 {
			return noImplementada(4, "POP.W con lista vacía")
		}
		return Instruccion{
			Operacion:       OperacionPOP,
			Tamano:          4,
			Condicion:       0xE,
			Rn:              13,
			RLista:          segunda,
			EscribirBase:    true,
			ModoBloque:      0b01, // LDMIA
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// Formas 0xF85x/0xF84x: desplazamiento negativo de 8 bits (marcador
	// 0x0C00 en la segunda media palabra) o desplazamiento de registro
	// (bits 11..6 a cero, Rm en los bits bajos, LSL #0..3).
	basePalabra := uint32(primera) & 0xFFF0

	// LDMIA.W / STMIA.W: bit 4 selecciona LDM y bit 5 el writeback.
	// La máscara excluye E8Cx (STRD) y otras formas del mismo prefijo. En el
	// IPA, `stm.w ip!, {r0-r3}` (E8AC 000F) copia la tabla de callbacks de
	// minizip; confundirlo con LDM deja nulo el callback de lectura.
	prefijo, lista := primera, segunda
	if prefijo&0xFFC0 == 0xE880 || prefijo&0xFFC0 == 0xE900 {
		operacion := OperacionSTM
		if prefijo&0x10 != 0 {
			operacion = OperacionLDM
		}
		return Instruccion{
			Operacion:    operacion,
			Tamano:       4,
			Condicion:    0xE,
			Rn:           uint8(prefijo & 0xF),
			RLista:       lista,
			ModoBloque:   0b01, // IA: incremento después (Thumb LDM.W/STM.W)
			EscribirBase: prefijo&0x20 != 0,
			// E900..E930 son las formas DB (decrementar antes): la familia
			// E930 la usa `stmdb r2!,{r4,r5}` de btUnionFind::allocate.
			Decrementar:     prefijo&0xFFC0 == 0xE900,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	if basePalabra == 0xF850 || basePalabra == 0xF840 {
		operacion := OperacionLDR
		if basePalabra == 0xF840 {
			operacion = OperacionSTR
		}
		instr := Instruccion{
			Operacion:       operacion,
			Tamano:          4,
			Condicion:       0xE,
			Rd:              uint8((segunda >> 12) & 0xF),
			Rn:              uint8(primera & 0xF),
			Ancho:           4,
			SegundoHalfword: true,
			Valida:          true,
		}
		// 0x0C00: pre-indexado sin writeback; 0x0D00: pre-indexado con
		// writeback y desplazamiento negativo; 0x0F00: writeback positivo.
		// ARM ARM A5.3: STR/LDR (immediate) T4 con Rt en segunda[15:12]
		// e inmediato de 8 bits en segunda[7:0].
		switch segunda & 0x0F00 {
		case 0x0C00, 0x0D00:
			instr.Desplazamiento = -int32(segunda & 0xFF)
			instr.EscribirBase = segunda&0x0F00 == 0x0D00
			return instr
		case 0x0800, 0x0900:
			instr.Desplazamiento = -int32(segunda & 0xFF)
			instr.EscribirBase = true
			instr.PostIndexado = true
			return instr
		case 0x0B00:
			instr.Desplazamiento = int32(segunda & 0xFF)
			instr.EscribirBase = true
			instr.PostIndexado = true
			return instr
		case 0x0F00:
			instr.Desplazamiento = int32(segunda & 0xFF)
			instr.EscribirBase = true
			return instr
		}
		if segunda&0x0FC0 == 0 {
			instr.Rm = uint8(segunda & 0xF)
			instr.Inmediato = uint32((segunda >> 4) & 0x3)
			instr.Turno = DesplazamientoLSL
			instr.OffsetRegistro = true
			instr.Desplazamiento = 1
			return instr
		}
		return noImplementada(4, "forma 0xF85x no soportada")
	}

	// Transferencias Thumb-2 con desplazamiento inmediato. Cada familia tiene
	// dos codificaciones: T2 con imm12 (positiva, sin writeback) y T3 con
	// `1 P U W imm8` (pre/post-indexada, puede restar y escribir la base).
	// La forma de registro (`Rt 000000 imm2 Rm`, bits 11:6 a cero) sólo
	// existe en la familia T3.
	if forma, ok := formasMemoriaThumb2[basePalabra]; ok {
		conSigno := forma.operacion == OperacionLDRSB || forma.operacion == OperacionLDRSH
		if !forma.t2 && segunda&0x0FC0 == 0 {
			return Instruccion{
				Operacion:       forma.operacion,
				Tamano:          4,
				Condicion:       0xE,
				Rd:              uint8((segunda >> 12) & 0xF),
				Rn:              uint8(primera & 0xF),
				Rm:              uint8(segunda & 0xF),
				Inmediato:       uint32((segunda >> 4) & 0x3),
				Turno:           DesplazamientoLSL,
				Desplazamiento:  1,
				Ancho:           forma.ancho,
				OffsetRegistro:  true,
				ConSigno:        conSigno,
				SegundoHalfword: true,
				Valida:          true,
			}
		}
		if forma.t2 {
			return Instruccion{
				Operacion:       forma.operacion,
				Tamano:          4,
				Condicion:       0xE,
				Rd:              uint8((segunda >> 12) & 0xF),
				Rn:              uint8(primera & 0xF),
				Desplazamiento:  int32(segunda & 0xFFF),
				Ancho:           forma.ancho,
				ConSigno:        conSigno,
				SegundoHalfword: true,
				Valida:          true,
			}
		}
		// T3: el bit 11 es el marcador de la forma inmediata; debajo van
		// P (bit 10), U (bit 9) y W (bit 8). Sin él, la codificación es la
		// de registro y ya se resolvió arriba.
		if segunda&0x0800 == 0 {
			return noImplementada(4, "transferencia Thumb-2 con P/U/W no válidos")
		}
		preIndexado := segunda&0x0400 != 0
		sumar := segunda&0x0200 != 0
		writeback := segunda&0x0100 != 0
		desplazamiento := int32(segunda & 0xFF)
		if !sumar {
			desplazamiento = -desplazamiento
		}
		return Instruccion{
			Operacion:       forma.operacion,
			Tamano:          4,
			Condicion:       0xE,
			Rd:              uint8((segunda >> 12) & 0xF),
			Rn:              uint8(primera & 0xF),
			Desplazamiento:  desplazamiento,
			Ancho:           forma.ancho,
			ConSigno:        conSigno,
			PostIndexado:    !preIndexado,
			EscribirBase:    writeback || !preIndexado,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// ADD.W / SUB.W con inmediato de 12 bits (formas T3/T4). El patrón es
	// `11110 i 0 1000 S imm3 Rn imm8` para ADD y `...1101 S...` para SUB:
	// el inmediato pasa por ThumbExpandImm y S es el bit 4. Mirar
	// sólo `primera&0xFBF0` no detectaba `adds.w r2,r2,#-1` (0xF112), que
	// quedaba como ADD a PC sin banderas y colgaba el bucle de
	// btPoolAllocator hasta salir de la memoria.
	if primera&0xF800 == 0xF000 && segunda&0x8000 == 0 {
		campo := (uint32(primera) >> 5) & 0xF
		if campo == 0x8 || campo == 0xD {
			operacion := OperacionADD
			if campo == 0xD {
				operacion = OperacionSUB
			}
			bitI := uint32((primera >> 10) & 1)
			imm3 := uint32((segunda >> 12) & 0x7)
			rd := uint8((segunda >> 8) & 0xF)
			imm8 := uint32(segunda & 0xFF)
			conS := (primera>>4)&1 == 1
			// Con Rd=1111 y S=1 la misma codificación es CMP/CMN: comparar
			// y no escribir en PC.
			if rd == 15 && conS {
				// CMP es una resta y CMN una suma con Rd=1111.
				operacion = OperacionCMN
				if campo == 0xD {
					operacion = OperacionCMP
				}
			}
			return Instruccion{
				Operacion:       operacion,
				Tipo:            OperandoInmediato,
				Tamano:          4,
				Condicion:       0xE,
				Rd:              rd,
				Rn:              uint8(primera & 0xF),
				Inmediato:       expandirThumbImm(bitI, imm3, imm8),
				ActualizarFlags: conS,
				SegundoHalfword: true,
				Valida:          true,
			}
		}
	}

	// Procesamiento de datos con registro desplazado (0xEA00..0xEBFF):
	// AND, BIC, ORR, EOR, ADD, ADC, SBC, SUB y sus variantes con S.
	if primera&0xF800 == 0xE800 {
		opcode := (uint32(primera) >> 5) & 0xF
		operacion := operacionDatosThumbRegistro(opcode)
		rn := uint8(primera & 0xF)
		rd := uint8((segunda >> 8) & 0xF)
		s := (primera>>4)&0x1 == 1
		negarOperando := false
		// Formas especiales con Rd=1111 / Rn=1111 (T3 de pruebas y MOV/MVN).
		if rd == 0xF && s {
			switch opcode {
			case 0x0:
				operacion = OperacionTST
			case 0x4:
				operacion = OperacionTEQ
			case 0xA:
				operacion = OperacionCMN
			case 0xD:
				operacion = OperacionCMP
			}
		}
		if opcode == 0x0 && rn == 0xF && !s {
			operacion = OperacionMOV
			rn = 16 // constante cero: el intérprete ya entiende este centinela
		}
		if opcode == 0x3 {
			if rn == 0xF {
				operacion = OperacionMVN
				rn = 16
			} else {
				operacion = OperacionORR
				negarOperando = true
			}
		}
		if opcode == 0xF && rn == 0xF {
			operacion = OperacionMVN
			rn = 16
		}
		if operacion == OperacionNoImplementada {
			return noImplementada(4, "opcode de datos Thumb-2 no soportado")
		}
		inmediato := (uint32(segunda>>12)&0x7)<<2 | uint32((segunda>>6)&0x3)
		return Instruccion{
			Operacion:       operacion,
			Tipo:            OperandoRegistroDesplazado,
			Tamano:          4,
			Condicion:       0xE,
			Rd:              rd,
			Rn:              rn,
			Rm:              uint8(segunda & 0xF),
			Inmediato:       inmediato,
			Turno:           uint8((segunda >> 4) & 0x3),
			ActualizarFlags: s,
			NegarOperando:   negarOperando,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// MLA/MUL de 32 bits (0xFB00): Ra está en el nibble alto de la segunda
	// media palabra; Ra=PC (0xF) selecciona MUL sin acumulador. El intérprete
	// usa Rm y Rs como multiplicandos, así que Rn codificado va en Rm y Rm
	// codificado va en Rs.
	if primera&0xFFF0 == 0xFB00 {
		operacion := OperacionMLA
		rn := uint8(primera & 0xF)
		ra := uint8((segunda >> 12) & 0xF)
		if ra == 0xF {
			operacion = OperacionMUL
		}
		return Instruccion{
			Operacion:       operacion,
			Tamano:          4,
			Condicion:       0xE,
			Rd:              uint8((segunda >> 8) & 0xF),
			Rn:              rn,
			Rm:              rn,
			Rs:              uint8(segunda & 0xF),
			Ra:              ra,
			ActualizarFlags: (primera>>4)&1 == 1,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// SMULL/UMULL/SMLAL/UMLAL Thumb-2 (T1). Estos prefijos tienen bit 15
	// activo y, si no se reconocen aquí, caen en el rechazo genérico de
	// instrucciones Thumb-2 de 32 bits. _inflate usa UMULL para su aritmética
	// de reducción de ventana.
	if segunda&0x8010 == 0 {
		marca := uint8(0)
		switch primera & 0xFFF0 {
		case 0xFB80: // SMULL
		case 0xFBA0: // UMULL
			marca = 1
		case 0xFBC0: // SMLAL
			marca = 2
		case 0xFBE0: // UMLAL
			marca = 3
		default:
			marca = 0xFF
		}
		if marca != 0xFF {
			rdLo := uint8(segunda >> 12)
			rdHi := uint8((segunda >> 8) & 0xF)
			if rdLo == 15 || rdHi == 15 {
				return noImplementada(4, "escritura en PC desde multiplicación larga Thumb-2")
			}
			return Instruccion{
				Operacion:       OperacionMULL,
				Tamano:          4,
				Condicion:       0xE,
				Rd:              rdHi,
				Ra:              rdLo,
				Rm:              uint8(primera & 0xF),
				Rs:              uint8(segunda & 0xF),
				CampoCPSR:       marca,
				SegundoHalfword: true,
				Valida:          true,
			}
		}
	}

	// Procesamiento de datos con inmediato modificado de 32 bits
	// (11110 i 0 opcode S Rn | 0 imm3 Rd imm8). ARM ARM A5.3.3:
	// opcode 0 = AND/TST, 1 = BIC/BICS, 2 = ORR/ORRS (MOV.W si Rn=1111),
	// 3 = ORN/ORNS, 4 = EOR. El bit S distingue la forma de prueba.
	if primera&0xF800 == 0xF000 && segunda&0x8000 == 0 &&
		primera&0xFBF0 != 0xF240 && primera&0xFBF0 != 0xF2C0 {
		opcode := (uint32(primera) >> 5) & 0xF
		s := (uint32(primera)>>4)&1 == 1
		rn := uint8(primera & 0xF)
		negarOperando := false
		// Rd decide si una lógica con S es prueba o escritura: TST/TEQ
		// llevan Rd=1111. Convertir todo opcode 0 con S en TST dejaba sin
		// efecto `ands r2,r2,#0xf` de _inflate_fast, así que el contador de
		// bits extra de la longitud se quedaba con el valor 0x11.
		rdCampo := uint8((segunda >> 8) & 0xF)
		var operacion Operacion
		switch opcode {
		case 0:
			operacion = OperacionAND
			if s && rdCampo == 0xF {
				operacion = OperacionTST
			}
		case 1:
			operacion = OperacionBIC
		case 2:
			if rn == 0xF {
				operacion = OperacionMOV
			} else {
				operacion = OperacionORR
			}
		case 3:
			// ORN (immediate) T1; con Rn=1111 es MVN (immediate) T2.
			if rn == 0xF {
				operacion = OperacionMVN
			} else {
				operacion = OperacionORR
				negarOperando = true
			}
		case 4:
			operacion = OperacionEOR
			if s && rdCampo == 0xF {
				operacion = OperacionTEQ
			}
		case 13:
			operacion = OperacionCMP // CMP.W con Rd=1111
		case 8:
			operacion = OperacionCMN
		case 14:
			operacion = OperacionRSB
		default:
			return noImplementada(4, "opcode de datos Thumb-2 inmediato no soportado")
		}
		rd := rdCampo
		if operacion == OperacionTST || operacion == OperacionTEQ ||
			operacion == OperacionCMP || operacion == OperacionCMN {
			rd = 0xF
		}
		bitI := uint32((primera >> 10) & 1)
		imm3 := uint32((segunda >> 12) & 0x7)
		imm8 := uint32(segunda & 0xFF)
		return Instruccion{
			Operacion:       operacion,
			Tipo:            OperandoInmediato,
			Tamano:          4,
			Condicion:       0xE,
			Rd:              rd,
			Rn:              rn,
			Inmediato:       expandirThumbImm(bitI, imm3, imm8),
			ActualizarFlags: s,
			NegarOperando:   negarOperando,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// MOV.W (T3): 11110 i 0 0010 0 1111 | 0 imm3 Rd imm8. Se admite la
	// expansión ThumbExpandImm completa de los 12 bits. El bit 15 de la
	// segunda media palabra debe ser 0: con bit 15 = 1 la codificación es
	// un salto directo (BL/BLX). Solaparlo convertía `blx 0x709A8` de
	// btDiscreteDynamicsWorld en `mov sp,#0x7700000` y corrompía la pila.
	if primera&0xFBFF == 0xF04F && segunda&0x8000 == 0 {
		bitI := uint32((primera >> 10) & 1)
		imm3 := uint32((segunda >> 12) & 0x7)
		rd := uint8((segunda >> 8) & 0xF)
		imm8 := uint32(segunda & 0xFF)
		valor := expandirThumbImm(bitI, imm3, imm8)
		return Instruccion{
			Operacion:       OperacionMOV,
			Tipo:            OperandoInmediato,
			Tamano:          4,
			Condicion:       0xE,
			Rd:              rd,
			Inmediato:       valor,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// Desplazamientos Thumb-2 por registro (LSL/LSR/ASR/ROR). La cantidad
	// viene de Rm en la segunda media palabra; Rn es el valor a desplazar.
	// _inflate_table usa `lsl.w r2,r2,r10` (FA02 F20A).
	if primera&0xFF00 == 0xFA00 && segunda&0xF0F0 == 0xF000 {
		var turno uint8
		switch primera & 0xFFE0 {
		case 0xFA00:
			turno = DesplazamientoLSL
		case 0xFA20:
			turno = DesplazamientoLSR
		case 0xFA40:
			turno = DesplazamientoASR
		case 0xFA60:
			turno = DesplazamientoROR
		default:
			return noImplementada(4, "desplazamiento Thumb-2 por registro no soportado")
		}
		rn := uint8(primera & 0xF)
		rd := uint8((segunda >> 8) & 0xF)
		rm := uint8(segunda & 0xF)
		if rn == 15 || rd == 15 || rm == 15 {
			return noImplementada(4, "desplazamiento Thumb-2 por registro usa PC")
		}
		return Instruccion{
			Operacion:       OperacionMOV,
			Tipo:            OperandoRegistroDesplazado,
			Tamano:          4,
			Condicion:       0xE,
			Rd:              rd,
			Rm:              rn,
			Rs:              rm,
			Turno:           turno,
			PorRegistro:     true,
			ActualizarFlags: primera&0x10 != 0,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// Prefijos de 32 bits: 11111 sin soporte salvo LDR.W/STR.W (ya vistos);
	// Extensión de 16 bits Thumb-2 (sio2FontBuild usa uxth.w):
	// `11111010 op imm4 | 1111 Rd 10 rot Rm`, con Rn=1111 sin acumular.
	if primera&0xFF00 == 0xFA00 && primera&0xF == 0xF && segunda&0x00C0 == 0x0080 {
		var ancho uint8
		var conSigno bool
		switch (primera >> 4) & 0xF {
		case 0x0:
			ancho, conSigno = 2, true // SXTH
		case 0x1:
			ancho, conSigno = 2, false // UXTH
		case 0x4:
			ancho, conSigno = 1, true // SXTB
		case 0x5:
			ancho, conSigno = 1, false // UXTB
		default:
			return noImplementada(4, "extensión Thumb-2 no soportada")
		}
		return Instruccion{
			Operacion:       OperacionExtender,
			Tamano:          4,
			Condicion:       0xE,
			Rd:              uint8((segunda >> 8) & 0xF),
			Rm:              uint8(segunda & 0xF),
			Inmediato:       uint32((segunda>>4)&0x3) * 8,
			Ancho:           ancho,
			ConSigno:        conSigno,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// 11110 admite BL (11 J1 1 J2 imm11), B.W, MOVW y MOVT.
	if primera>>11 >= 0b11111 {
		return noImplementada(4, "Thumb-2 de 32 bits no soportado")
	}
	if primera>>11 == 0b11110 {
		// MOVW (11110 i 100100 imm4) y MOVT (11110 i 101100 imm4). El
		// inmediato de 16 bits se reparte imm4:i:imm3:imm8.
		tipoDatos := (uint32(primera) >> 4) & 0x3F
		// MOVW/MOVT exigen segunda<15>=0. B<cond>.W comparte los bits
		// altos de la primera media pero codifica `10 J1 0 J2 imm11` en la
		// segunda; sin esta guarda, `blt.w` se rechazaba como MOVT.
		if (tipoDatos == 0x24 || tipoDatos == 0x2C) && segunda&0x8000 == 0 {
			imm4 := uint32(primera & 0xF)
			bitI := uint32((primera >> 10) & 1)
			imm3 := uint32((segunda >> 12) & 0x7)
			rd := uint8((segunda >> 8) & 0xF)
			imm8 := uint32(segunda & 0xFF)
			operacion := OperacionMOVW
			if tipoDatos == 0x2C {
				operacion = OperacionMOVT
			}
			return Instruccion{
				Operacion:       operacion,
				Tipo:            OperandoInmediato,
				Tamano:          4,
				Condicion:       0xE,
				Rd:              rd,
				Inmediato:       (imm4 << 12) | (bitI << 11) | (imm3 << 8) | imm8,
				SegundoHalfword: true,
				Valida:          true,
			}
		}

		// BLX inmediato Thumb->ARM: 0xF000C000 / 0xF800D001. El destino
		// se alinea a palabra y conmuta el procesador a ARM (A32).
		if primera&0xF800 == 0xF000 && segunda&0xD001 == 0xC000 {
			bitS := uint32((primera >> 10) & 1)
			j1 := uint32((segunda >> 13) & 1)
			j2 := uint32((segunda >> 11) & 1)
			i1 := 1 ^ (j1 ^ bitS) // ARM: I1 = NOT(J1 XOR S)
			i2 := 1 ^ (j2 ^ bitS)
			// ARM ARM A8.8.25: imm10H son los bits [9:0] del primer
			// semiword e imm10L los bits [10:1] del segundo.
			imm10H := uint32(primera & 0x3FF)
			imm10L := uint32((segunda >> 1) & 0x3FF)
			imm := int32((bitS << 24) | (i1 << 23) | (i2 << 22) |
				(imm10H << 12) | (imm10L << 2))
			// El inmediato tiene 25 bits: S (bit 24) es el signo.
			if imm&(1<<24) != 0 {
				imm -= 1 << 25
			}
			return Instruccion{
				Operacion:       OperacionBLX,
				Tipo:            OperandoInmediato,
				Tamano:          4,
				Condicion:       0xE,
				Desplazamiento:  imm,
				DestinoARM:      true,
				SegundoHalfword: true,
				Valida:          true,
			}
		}

		patron := (segunda >> 14) & 0x3
		bit12 := (segunda >> 12) & 1
		esBL := patron == 0b11 && bit12 == 1
		esBW := patron == 0b10 && bit12 == 1
		esBcond := patron == 0b10 && bit12 == 0
		if !esBL && !esBW && !esBcond {
			return noImplementada(4, "prefijo Thumb de 32 bits inválido o no soportado")
		}
		bitS := uint32((primera >> 10) & 1)
		// ARM: I1 = NOT(J1 XOR S), I2 = NOT(J2 XOR S).
		j1 := (1 ^ ((uint32(segunda>>13) & 1) ^ bitS))
		j2 := (1 ^ ((uint32(segunda>>11) & 1) ^ bitS))
		imm11 := uint32(segunda&0x7FF) << 1
		operacion := OperacionB
		condicion := uint8(0xE)
		var desplazamiento int32
		if esBcond {
			condicion = uint8((primera >> 6) & 0xF)
			if condicion == 0xE || condicion == 0xF {
				return noImplementada(4, "condición B.W no válida")
			}
			// B<cond>.W usa J1/J2 directamente (S:J2:J1:imm6:imm11:0),
			// sin la inversión de BL/B.W. Aplicar J1^S/J2^S convierte un
			// salto a 0x6006E en 0xFFFA006C y ejecuta datos como código.
			j1b := uint32((segunda >> 13) & 1)
			j2b := uint32((segunda >> 11) & 1)
			imm6 := uint32(primera&0x3F) << 12
			desplazamiento = extenderFirma((bitS<<20)|(j2b<<19)|(j1b<<18)|imm6|imm11, 21)
		} else {
			s := bitS << 24
			imm10 := uint32(primera&0x3FF) << 12
			desplazamiento = extenderFirma(s|(j1<<23)|(j2<<22)|imm10|imm11, 25)
			if esBL {
				operacion = OperacionBL
			}
		}
		return Instruccion{
			Operacion:       operacion,
			Tamano:          4,
			Condicion:       condicion,
			Desplazamiento:  desplazamiento,
			SegundoHalfword: true,
			Valida:          true,
		}
	}

	// Salto incondicional de 11 bits (11100 imm11).
	if primera>>11 == 0b11100 {
		return Instruccion{
			Operacion:      OperacionB,
			Tamano:         2,
			Condicion:      0xE,
			Desplazamiento: extenderFirma(uint32(primera&0x7FF), 11) << 1,
			Valida:         true,
		}
	}

	// Salto condicional o SVC (1101 cond imm8).
	if primera>>12 == 0b1101 {
		cond := uint8((primera >> 8) & 0xF)
		if cond == 0xF {
			return Instruccion{
				Operacion: OperacionSVC,
				Tipo:      OperandoInmediato,
				Tamano:    2,
				Condicion: 0xE,
				Inmediato: uint32(primera & 0xFF),
				Valida:    true,
			}
		}
		if cond == 0xE {
			return noImplementada(2, "instrucción UDF Thumb")
		}
		return Instruccion{
			Operacion:      OperacionB,
			Tamano:         2,
			Condicion:      cond,
			Desplazamiento: extenderFirma(uint32(primera&0xFF), 8) << 1,
			Valida:         true,
		}
	}

	// Datos especiales y BX (010001 op Rm Rd).
	if primera>>10 == 0b010001 {
		op := (primera >> 8) & 0x3
		rm := uint8((primera >> 3) & 0xF)
		// ADD (Rdn), CMP (Rn) y MOV (Rd) usan el bit D (bit 7) para
		// extender el número de registro de 3 a 4 bits. Sin él, un
		// `add sp, r4` (0x44A5) se decodifica como `add r5, r5, r4` y
		// el SP del marco queda mal calculado.
		rd := uint8(primera & 0x7)
		rd |= uint8((primera >> 4) & 0x8)
		switch op {
		case 0: // ADD Rd, Rm (registros altos, sin banderas)
			return instruccionDatosThumb(OperacionADD, OperandoRegistro, rd, rd, rm, 0, 0, false)
		case 1: // CMP Rn, Rm
			return instruccionDatosThumb(OperacionCMP, OperandoRegistro, 0, rd, rm, 0, 0, true)
		case 2: // MOV Rd, Rm
			return instruccionDatosThumb(OperacionMOV, OperandoRegistro, rd, 0, rm, 0, 0, false)
		default:
			// 010001 11 0 Rm 000 = BX Rm; el bit 7 a 1 es BLX Rm (con
			// enlace). Sin esta distinción las llamadas indirectas a
			// callbacks (zlib, objc_msgSend) no enlazaban LR.
			operacion := OperacionBX
			if primera&0x80 != 0 {
				operacion = OperacionBLX
			}
			return Instruccion{
				Operacion: operacion,
				Tipo:      OperandoRegistro,
				Tamano:    2,
				Condicion: 0xE,
				Rm:        rm,
				Valida:    true,
			}
		}
	}

	// Procesamiento de datos de registro (010000 opcode Rm Rdn).
	if primera>>10 == 0b010000 {
		opcode := uint8((primera >> 6) & 0xF)
		rm := uint8((primera >> 3) & 0x7)
		rdn := uint8(primera & 0x7)
		var operacion Operacion
		var turno uint8
		tipo := OperandoRegistro
		switch opcode {
		case 0x0:
			operacion = OperacionAND
		case 0x1:
			operacion = OperacionEOR
		case 0x2:
			operacion, turno, tipo = OperacionMOV, DesplazamientoLSL, OperandoRegistroDesplazado
		case 0x3:
			operacion, turno, tipo = OperacionMOV, DesplazamientoLSR, OperandoRegistroDesplazado
		case 0x4:
			operacion, turno, tipo = OperacionMOV, DesplazamientoASR, OperandoRegistroDesplazado
		case 0x5:
			operacion = OperacionADC
		case 0x6:
			operacion = OperacionSBC
		case 0x7:
			operacion, turno, tipo = OperacionMOV, DesplazamientoROR, OperandoRegistroDesplazado
		case 0x8:
			operacion = OperacionTST
		case 0x9:
			operacion = OperacionRSB
		case 0xA:
			operacion = OperacionCMP
		case 0xB:
			operacion = OperacionCMN
		case 0xC:
			operacion = OperacionORR
		case 0xD:
			operacion = OperacionMUL
		case 0xE:
			operacion = OperacionBIC
		case 0xF:
			operacion = OperacionMVN
		}
		instr := instruccionDatosThumb(operacion, tipo, rdn, rdn, rm, 0, turno, true)
		if tipo == OperandoRegistroDesplazado {
			instr.PorRegistro = true
			instr.Rs = rm
			instr.Rm = rdn
		}
		switch operacion {
		case OperacionRSB: // RSBS Rdn, Rm, #0: Rn es el registro y el inmediato 0 es operand2
			// Poner Rn=16 (cero) y Rm=registro invertía el cálculo: daba
			// Rm-0 en vez de 0-Rm, y `rsblt r4,r4,#0` dejaba windowBits=-15
			// en inflateInit2_, que devolvía Z_STREAM_ERROR.
			instr.Rn = rm
			instr.Tipo = OperandoInmediato
			instr.Inmediato = 0
			instr.Rm = 0
		case OperacionMUL: // MULS Rdn, Rm, Rdn
			instr.Rs = rdn
		}
		return instr
	}

	// ADD/SUB de 16 bits (00011 I op Rm/imm3 Rn Rd). I=0 es forma de
	// REGISTRO (0x18xx/0x1Axx); tratarla como inmediato hacía que
	// `adds r1,r1,r3` sumara 3 en vez de r3 y rompiera el cálculo del
	// tamaño de entrada en sio2ResourceAddEntry.
	if primera>>11 == 0b00011 {
		operacion := OperacionADD
		if (primera>>9)&1 == 1 {
			operacion = OperacionSUB
		}
		rd := uint8(primera & 0x7)
		rn := uint8((primera >> 3) & 0x7)
		campo := uint32((primera >> 6) & 0x7)
		if (primera>>10)&1 != 0 {
			return instruccionDatosThumb(operacion, OperandoInmediato,
				rd, rn, 0, campo, 0, true)
		}
		return instruccionDatosThumb(operacion, OperandoRegistro,
			rd, rn, uint8(campo), 0, 0, true)
	}

	// Operaciones inmediatas de 8 bits (001 op Rd imm8).
	if primera>>13 == 0b001 {
		rd := uint8((primera >> 8) & 0x7)
		inmediato := uint32(primera & 0xFF)
		switch (primera >> 11) & 0x3 {
		case 0b00: // MOVS
			return instruccionDatosThumb(OperacionMOV, OperandoInmediato, rd, 0, 0, inmediato, 0, true)
		case 0b01: // CMP
			return instruccionDatosThumb(OperacionCMP, OperandoInmediato, 0, rd, 0, inmediato, 0, true)
		case 0b10: // ADDS
			return instruccionDatosThumb(OperacionADD, OperandoInmediato, rd, rd, 0, inmediato, 0, true)
		default: // SUBS
			return instruccionDatosThumb(OperacionSUB, OperandoInmediato, rd, rd, 0, inmediato, 0, true)
		}
	}

	// Desplazamientos inmediatos (000 op imm5 Rm Rd).
	if primera>>13 == 0b000 {
		rd := uint8(primera & 0x7)
		rm := uint8((primera >> 3) & 0x7)
		cantidad := uint32((primera >> 6) & 0x1F)
		turno := uint8((primera >> 11) & 0x3)
		return instruccionDatosThumb(OperacionMOV, OperandoRegistroDesplazado, rd, 0, rm, cantidad, turno, true)
	}

	// Carga/almacenamiento relativo a PC (01001 Rt imm8, 0x4800..0x4FFF).
	if primera>>12 == 0b0100 && (primera>>11)&1 == 1 {
		return Instruccion{
			Operacion:      OperacionLDR,
			Tamano:         2,
			Condicion:      0xE,
			Rd:             uint8((primera >> 8) & 0x7),
			Rn:             15,
			Desplazamiento: int32(uint32(primera&0xFF) * 4),
			Ancho:          4,
			Valida:         true,
		}
	}

	// Carga/almacenamiento con desplazamiento inmediato: 0110 palabra
	// (0x6000..0x6FFF) y 0111 byte (0x7000..0x7FFF).
	if primera>>12 == 0b0110 || primera>>12 == 0b0111 {
		byteo := primera>>12 == 0b0111
		carga := (primera>>11)&1 == 1
		inmediato := uint32((primera >> 6) & 0x1F)
		if !byteo {
			inmediato *= 4
		}
		return Instruccion{
			Operacion:      operacionMemoriaThumb(carga, byteo, 4),
			Tamano:         2,
			Condicion:      0xE,
			Rd:             uint8(primera & 0x7),
			Rn:             uint8((primera >> 3) & 0x7),
			Desplazamiento: int32(inmediato),
			Ancho:          anchoMemoria(byteo),
			Valida:         true,
		}
	}

	// Carga/almacenamiento de semi-palabra inmediata (1000).
	if primera>>12 == 0b1000 {
		carga := (primera>>11)&1 == 1
		operacion := OperacionSTRH
		if carga {
			operacion = OperacionLDRH
		}
		return Instruccion{
			Operacion:      operacion,
			Tamano:         2,
			Condicion:      0xE,
			Rd:             uint8(primera & 0x7),
			Rn:             uint8((primera >> 3) & 0x7),
			Desplazamiento: int32(uint32((primera>>6)&0x1F) * 2),
			Ancho:          2,
			Valida:         true,
		}
	}

	// Carga/almacenamiento con desplazamiento de registro (0101 op3 Rm Rn Rt):
	// 000 STR, 001 STRH, 010 STRB, 011 LDRSB,
	// 100 LDR, 101 LDRH, 110 LDRB, 111 LDRSH.
	// El opcode tiene TRES bits: usar sólo dos convertía `str r0,[r4,r5]`
	// (0x5160) en un STRH que truncaba el puntero del renderer a 16 bits.
	if primera>>12 == 0b0101 {
		op := (primera >> 9) & 0x7
		operacion := OperacionSTR
		ancho := uint8(4)
		conSigno := false
		switch op {
		case 1:
			operacion, ancho = OperacionSTRH, 2
		case 2:
			operacion, ancho = OperacionSTRB, 1
		case 3:
			operacion, ancho, conSigno = OperacionLDRSB, 1, true
		case 4:
			operacion = OperacionLDR
		case 5:
			operacion, ancho = OperacionLDRH, 2
		case 6:
			operacion, ancho = OperacionLDRB, 1
		case 7:
			operacion, ancho, conSigno = OperacionLDRSH, 2, true
		}
		return Instruccion{
			Operacion:      operacion,
			Tamano:         2,
			Condicion:      0xE,
			Rd:             uint8(primera & 0x7),
			Rn:             uint8((primera >> 3) & 0x7),
			Rm:             uint8((primera >> 6) & 0x7),
			Desplazamiento: 1,
			Ancho:          ancho,
			ConSigno:       conSigno,
			OffsetRegistro: true,
			Valida:         true,
		}
	}

	// PUSH {reglist, LR} y POP {reglist, PC}.
	if primera&0xFE00 == 0xB400 || primera&0xFE00 == 0xBC00 {
		esPush := primera&0xFE00 == 0xB400
		lista := uint16(primera & 0xFF)
		if primera&0x100 != 0 {
			if esPush {
				lista |= 1 << 14 // PUSH:R = LR
			} else {
				lista |= 1 << 15 // POP:R = PC (retorno)
			}
		}
		if lista == 0 {
			return noImplementada(2, "PUSH/POP con lista vacía")
		}
		operacion := OperacionPOP
		if esPush {
			operacion = OperacionPUSH
		}
		return Instruccion{
			Operacion:    operacion,
			Tamano:       2,
			Condicion:    0xE,
			Rn:           13,
			RLista:       lista,
			EscribirBase: true,
			Decrementar:  esPush,
			ModoBloque:   0b01, // POP es LDMIA; PUSH se fuerza a DB por Decrementar
			Valida:       true,
		}
	}

	// STM/LDM de 16 bits (1100 0 Rn reglist / 1100 1 Rn reglist).
	// A diferencia de PUSH/POP, la base es cualquier registro bajo y siempre
	// se actualiza (Rn!), con direccionamiento IA.
	if primera&0xF800 == 0xC000 || primera&0xF800 == 0xC800 {
		lista := uint16(primera & 0xFF)
		if lista == 0 {
			return noImplementada(2, "STM/LDM Thumb con lista vacía")
		}
		operacion := OperacionSTM
		if primera&0xF800 == 0xC800 {
			operacion = OperacionLDM
		}
		return Instruccion{
			Operacion:    operacion,
			Tamano:       2,
			Condicion:    0xE,
			Rn:           uint8((primera >> 8) & 0x7),
			RLista:       lista,
			EscribirBase: true,
			ModoBloque:   0b01, // IA con writeback
			Valida:       true,
		}
	}

	// Desplazamiento inmediato de 16 bits (00000/00001/00010 imm5 Rm Rd):
	// LSL, LSR y ASR con actualización de banderas.
	if primera>>11 <= 0b010 && primera>>11 == (primera>>11)&0x3 {
		op := uint8(primera >> 11)
		turno := DesplazamientoLSL
		inmediato := uint32((primera >> 6) & 0x1F)
		if op == 1 {
			turno = DesplazamientoLSR
		} else if op == 2 {
			turno = DesplazamientoASR
		}
		if inmediato == 0 && op != 0 {
			inmediato = 32
		}
		return Instruccion{
			Operacion:       OperacionMOV,
			Tipo:            OperandoRegistroDesplazado,
			Tamano:          2,
			Condicion:       0xE,
			Rd:              uint8(primera & 0x7),
			Rn:              16,
			Rm:              uint8((primera >> 3) & 0x7),
			Inmediato:       inmediato,
			Turno:           turno,
			ActualizarFlags: true,
			Valida:          true,
		}
	}

	// Extensión de 16 bits (1011 0010 op Rm Rd): SXTH, SXTB, UXTH, UXTB.
	if primera&0xFF00 == 0xB200 {
		op := uint8((primera >> 6) & 0x3)
		ancho := uint8(2)
		conSigno := true
		switch op {
		case 1:
			ancho = 1
		case 2:
			conSigno = false
		case 3:
			ancho, conSigno = 1, false
		}
		return Instruccion{
			Operacion: OperacionExtender,
			Tamano:    2,
			Condicion: 0xE,
			Rd:        uint8(primera & 0x7),
			Rm:        uint8((primera >> 3) & 0x7),
			Ancho:     ancho,
			ConSigno:  conSigno,
			Valida:    true,
		}
	}

	// CBZ / CBNZ de 16 bits: `1011 op 0 i 1 imm5 Rt`. El bit 11 distingue
	// CBZ (0xB1xx) de CBNZ (0xB9xx); el bit 10 es fijo 0 y el 9 es `i`, el
	// bit alto del desplazamiento. Leerlo del bit 10 anulaba `i` y truncaba
	// cualquier salto mayor de 62 bytes: `cbz r5` de _inflate_fast
	// (0xB365, destino +88) caía 64 bytes antes, dentro del cálculo de bits
	// extra de la distancia.
	if primera&0xFD00 == 0xB100 || primera&0xFD00 == 0xB900 {
		operacion := OperacionCBZ
		if primera&0xFD00 == 0xB900 {
			operacion = OperacionCBNZ
		}
		imm5 := uint32((primera >> 3) & 0x1F)
		bitI := uint32((primera >> 9) & 1)
		return Instruccion{
			Operacion:      operacion,
			Tamano:         2,
			Condicion:      0xE,
			Rt:             uint8(primera & 0x7),
			Desplazamiento: int32(bitI<<6 | imm5<<1),
			Valida:         true,
		}
	}

	// LDR/STR relativos a SP (1001 L Rt imm8*4).
	if primera&0xF800 == 0x9000 || primera&0xF800 == 0x9800 {
		operacion := OperacionSTR
		if primera&0xF800 == 0x9800 {
			operacion = OperacionLDR
		}
		return Instruccion{
			Operacion:      operacion,
			Tamano:         2,
			Condicion:      0xE,
			Rd:             uint8((primera >> 8) & 0x7),
			Rn:             13,
			Desplazamiento: int32(uint32(primera&0xFF) * 4),
			Ancho:          4,
			Valida:         true,
		}
	}

	// ADD Rd, SP, inmediato de 8 bits escalado por 4 (0xA8xx..0xAFxx).
	if primera&0xF800 == 0xA800 {
		return Instruccion{
			Operacion: OperacionADD,
			Tipo:      OperandoInmediato,
			Tamano:    2,
			Condicion: 0xE,
			Rd:        uint8((primera >> 8) & 0x7),
			Rn:        13,
			Inmediato: uint32(primera&0xFF) * 4,
			Valida:    true,
		}
	}

	// ADD R7, SP, inmediato de 8 bits escalado por 4.
	if primera&0xFF00 == 0xAF00 {
		return Instruccion{
			Operacion: OperacionADD,
			Tipo:      OperandoInmediato,
			Tamano:    2,
			Condicion: 0xE,
			Rd:        7,
			Rn:        13,
			Inmediato: uint32(primera&0xFF) * 4,
			Valida:    true,
		}
	}

	// ADR (`1010 0 Rd imm8`, Rd = Align(PC,4) + imm8*4) y ADD Rd, SP,
	// #imm8*4 (`1010 1 Rd imm8`). Tratar todo 0xA0xx como ADD SP convertía
	// `adr r2,#4` de sio2PhysicAddRigidBody en una suma al puntero de pila:
	// la tabla de saltos quedaba mal calculada y la pila se desplazaba.
	if primera&0xF800 == 0xA000 || primera&0xF800 == 0xA800 {
		rn := uint8(13)
		if primera&0x0800 == 0 {
			rn = 15 // ADR: base PC
		}
		return Instruccion{
			Operacion: OperacionADD,
			Tipo:      OperandoInmediato,
			Tamano:    2,
			Condicion: 0xE,
			Rd:        uint8((primera >> 8) & 0x7),
			Rn:        rn,
			Inmediato: uint32(primera&0xFF) * 4,
			Valida:    true,
		}
	}
	// ADD/SUB SP, inmediato de 7 bits escalado por 4.
	if primera&0xFF80 == 0xB000 || primera&0xFF80 == 0xB080 {
		operacion := OperacionADD
		if primera&0xFF80 == 0xB080 {
			operacion = OperacionSUB
		}
		return Instruccion{
			Operacion: operacion,
			Tipo:      OperandoInmediato,
			Tamano:    2,
			Condicion: 0xE,
			Rd:        13,
			Rn:        13,
			Inmediato: uint32(primera&0x7F) * 4,
			Valida:    true,
		}
	}

	return noImplementada(2, "instrucción Thumb de 16 bits no soportada")
}

func anchoMemoria(byteo bool) uint8 {
	if byteo {
		return 1
	}
	return 4
}

func operacionMemoriaThumb(carga, byteo bool, ancho uint8) Operacion {
	if byteo {
		if carga {
			return OperacionLDRB
		}
		return OperacionSTRB
	}
	if carga {
		return OperacionLDR
	}
	return OperacionSTR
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
