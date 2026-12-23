package cpu

import (
	"fmt"
	"math"
	"os"
)

var depurarVF16 = os.Getenv("IOS_DEBUG_VF16") != ""

var depurarNaN = os.Getenv("IOS_DEBUG_NAN") != ""

// breakGrande instrumenta la primera vez que un registro VFP recibe un valor
// enorme o infinito: localiza la instrucción que siembra la divergencia de la
// física sin recorrer toda la cadena a mano.
var breakGrande = os.Getenv("IOS_BREAK_BIG") != ""

var grandesVistos int

var divs64Vistos int

// Historial corto de las últimas escrituras a s3 (carril alto de d1) y a s2:
// d1 llega enorme a la VDIV.F64 de 0x6C8D6 y el valor se compone de dos
// palabras de 32 bits que por separado no son grandes.
type escrituraVF struct {
	pc   uint32
	bits uint32
}

var histVF [4][8]escrituraVF
var nHistVF [4]int

func anotarVF(reg uint8, pc, bits uint32) {
	if reg > 3 {
		return
	}
	histVF[reg][nHistVF[reg]%len(histVF[reg])] = escrituraVF{pc, bits}
	nHistVF[reg]++
}

// pcCamaraGrande son las direcciones del frustum de la cámara que producen
// valores enormes en ambas builds (v1.3 incluida) y que ya se descartaron
// como causa de la divergencia de la bola.
var pcCamaraGrande = map[uint32]bool{
	0x6BC20: true, 0x6BC24: true, 0x6BC70: true,
	0x633EA: true, 0x633EE: true, 0x633F6: true, 0x63406: true, 0x6340E: true,
	0x63416: true, 0x6341A: true, 0x6342A: true, 0x63436: true, 0x6343E: true,
	0x63442: true, 0x63446: true, 0x6344A: true, 0x6344E: true,
}

// depurarCoproc lista una vez por PC las instrucciones de coprocesador
// p10/p11 que no se modelan (VFP no soportado): se ejecutan como NOP y
// pueden explicar divergencias silenciosas.
var depurarCoproc = os.Getenv("IOS_DEBUG_COPROC") != ""

var coprocsVistos = map[uint32]bool{}

// depurarCvt lista una vez por PC las conversiones VCVT ejecutadas con el
// campo Vm real y el que usa el decodificador, para separar ambigüedades.
var depurarCvt = os.Getenv("IOS_DEBUG_CVT") != ""

var cvtsVistos = map[uint32]bool{}

// vfpDoble controla la carga/almacenamiento de registros VFP dobles
// (VLDR/VSTR dD). Es comportamiento estándar de ARMv7 y está activo por
// defecto: validado contra qemu-arm en las pruebas diferenciales del banco.
// IOS_VFP_DOUBLE=0 lo desactiva solo para diagnóstico (reproducir el
// comportamiento antiguo, que dejaba `vldr d8,[pc,#...]` del filtro del
// acelerómetro como coprocesador sin efecto).
var vfpDoble = os.Getenv("IOS_VFP_DOUBLE") != "0"

// vfpMultiple habilita VLDM/VSTM (carga/almacenamiento múltiple de VFP).
// btBoxBoxDetector los usa para copiar el punto de contacto; sin ellos el
// punto se construye con el registro VFP anterior.
var vfpMultiple = os.Getenv("IOS_VFP_MULT") != "0"

// depurarVLDM traza las transferencias múltiples ejecutadas para distinguir
// las reales de las palabras de datos decodificadas como VLDM/VSTM.
var depurarVLDM = os.Getenv("IOS_DUMP_VLDM") != ""

// ActivarVFPDoble asegura la ruta doble de VFP. Se conserva para la build web
// y las herramientas, donde no hay variables de entorno; la ruta ya está
// activa por defecto en todas las builds (IOS_VFP_DOUBLE=0 la desactiva solo
// como diagnóstico).
func ActivarVFPDoble() { vfpDoble = true }

// Suboperaciones VFP escalar modeladas. El juego completo de VFP es mucho
// mayor; éstas son las que el ejecutable usa en su propio parser de números
// (`sio2StringScanf`) y en el cálculo de matrices de cámara. Antes de añadirlas
// coprocesador se ejecutaba como NOP, de modo que `%d` dejaba flags a cero.
const (
	vfpMovInmediato = iota + 1
	vfpMovMedia
	vfpMovRegistro
	vfpSuma
	vfpProducto
	vfpAEntero
	vfpDeEntero
	vfpDeNatural
	vfpNegar
	vfpNegar64
	vfpNegarMedia
	vfpAbsolutoMedia
	vfpAbsoluto
	vfpAbsoluto64
	vfpCargar
	vfpGuardar
	vfpComparaCero
	vfpVMRS
	vfpVMRSRegistro
	vfpMovARM
	vfpDivision
	vfpResta
	vfpComparaRegistro
	vfpCvtAF64
	vfpCvtAF32
	vfpConvertirDesdeMedia
	vfpConvertirAMedia
	vfpMovDDesdeARM
	vfpMovARMDesdeD
	vfpMovDosDesdeARM
	vfpMovARMDosDesdeD
	vfpCopiarRegistro
	vfpProducto64
	vfpSuma64
	vfpResta64
	vfpDivision64
	vfpMla64
	vfpMls64
	vfpMovInmediato64
	vfpCopiar64
	vfpCompara64
	vfpCvtS32De64
	vfpCvtU32De64
	vfpCvt64DeU32
	vfpRaiz
	vfpCargarDoble
	vfpGuardarDoble
	vfpSumaVector
	vfpRestaVector
	vfpProductoVector
	vfpCargarMultiple
	vfpGuardarMultiple
	// Escalares de tres operandos usados por el detector box-box de Bullet.
	vfpSumaEscalar
	vfpRestaEscalar
	vfpProductoEscalar
	vfpProductoNegado
	vfpProductoNegado64
	vfpMlaEscalar
	vfpMlsEscalar
	vfpNmlaEscalar
	vfpNmlsEscalar
	vfpFmaEscalar
	vfpFmsEscalar
	vfpFnmaEscalar
	vfpFnmsEscalar
	vfpRaiz64
	// NEON A32 de tres registros sobre f32.
	vfpMlaVector
	vfpComparaIgualVector
	// NEON A32 de tres registros enteros (vadd/vsub, carriles i8/i16/i32).
	vfpSumaEnteraVector
	// NEON A32: multiplicación entera por carril y acumulación.
	vfpProductoEnteroVector
	vfpMlaEnteroVector
	vfpMlsEnteroVector
	// NEON A32: desplazamiento por registro (VSHL) y con redondeo (VRSHL).
	vfpDesplazaRegistroVector
	vfpDesplazaRedondeadoVector
	vfpDesplazaSaturadoRedondeadoVector
	vfpRestaEnteraVector
	// NEON A32 entero con signo: vmax/vmin/vhadd/vhsub.
	vfpMaxEnteroVector
	vfpMinEnteroVector
	vfpMediaSumaVector
	vfpMediaRestaVector
	vfpMediaRedondeadaVector
	vfpMaxFloatVector
	vfpMinFloatVector
	vfpSumaSaturadaVector
	vfpDiferenciaAbsolutaVector
	vfpMaxSinSignoVector
	vfpRestaSaturadaNaturalVector
	vfpMinSinSignoVector
	vfpRestaSaturadaVector
	vfpAcumulaDiferenciaAbsolutaVector
	vfpMaxParVector
	vfpMinParVector
	// NEON A32 lógicas (sobre el registro completo).
	vfpAndVector
	vfpOrrVector
	vfpEorVector
	vfpBicVector
	// NEON A32 comparaciones con signo (resultado máscara por carril).
	vfpComparaMayorIgualVector
	vfpComparaMayorVector
	// NEON A32: VMOV entre registro del núcleo y carril escalar.
	vfpMovARMDesdeCarril
	vfpMovCarrilDesdeARM
	// NEON A32: VMOV con inmediato modificado.
	vfpMovInmediatoNEON
	// NEON A32: VORR con inmediato modificado (cmode impar).
	vfpOrrInmediatoNEON
	// NEON A32: VPMAX/VPMIN enteros por pares.
	vfpMaxParEnteroVector
	vfpMinParEnteroVector
	// NEON A32: VEXT (extrae bytes del par concatenado).
	vfpExtraerVector
	// NEON A32: VRSQRTS.F32 (paso de Newton para 1/sqrt).
	vfpRaizCuadradaReciproca
	vfpReciprocaPaso
	// NEON A32: VSUBHN.I16 (resta y estrecha a la mitad alta).
	vfpRestaEstrechaAltaVector
	// NEON A32: VRSHR/VRSRA (desplazamiento inmediato con redondeo).
	vfpDesplazaRedondeadoInmediatoVector
	vfpDesplazaRedondeadoAcumulaVector
	// NEON A32: operaciones largas con acumulación (VMLAL/VABAL).
	vfpMultiplicaAcumulaLargaVector
	vfpDiferenciaAbsolutaAcumulaLargaVector
	// NEON A32: VTST (prueba de bits por carril).
	vfpPruebaBitsVector
	// VCVT.F64.S32
	vfpCvt64DeS32
	vfpSumaParEnteroVector
	vfpSumaParFloatVector
	vfpNmla64
	vfpNmls64
	vfpRedondearExacto
	vfpRedondearExacto64
	vfpTruncar
	vfpTruncar64
)

// vFPInmediato expande el inmediato VFP de VMOV.F32: bits[19:16] codifican
// exponente y signo, bits[3:0] la mantisa. Cubre 0.125 ... 16 y sus negativos.
func vFPInmediato(palabra uint32) uint32 {
	campo := (palabra >> 16) & 0xF
	mant := palabra & 0xF
	// El bit 3 es el signo y no participa en el exponente: imm8 se parte en
	// signo (1 bit) y un campo de 3 bits.
	c := campo & 0x7
	exponente := int(c) + 1
	if c >= 4 {
		exponente = int(c) - 7
	}
	signo := 1.0
	if campo >= 8 {
		signo = -1.0
	}
	valor := signo * (1 + float64(mant)/16) * math.Pow(2, float64(exponente))
	return math.Float32bits(float32(valor))
}

// mediaInmediato expande el inmediato de VMOV.F16: mismo valor que la forma
// F32 (signo en el bit 3 del campo, exponente sobre los 3 bits restantes),
// codificado en IEEE 754 de media precisión.
func mediaInmediato(campo, mant uint32) uint16 {
	c := campo & 0x7
	exp := uint16(c) + 16
	if c >= 4 {
		exp = uint16(c) + 8
	}
	signo := uint16(0)
	if campo >= 8 {
		signo = 0x8000
	}
	return signo | exp<<10 | uint16(mant)<<6
}

// mediaAFloat32 convierte IEEE 754 de media precisión a float32. La conversión
// es exacta: todo valor half es representable en float32.
func mediaAFloat32(h uint16) float32 {
	exp := int(h>>10) & 0x1F
	mant := float64(h & 0x3FF)
	if exp == 0x1F {
		if mant != 0 {
			return float32(math.NaN())
		}
		if h&0x8000 != 0 {
			return float32(math.Inf(-1))
		}
		return float32(math.Inf(1))
	}
	v := math.Ldexp(mant, -24) // subnormal (o cero)
	if exp != 0 {
		v = math.Ldexp(1+mant/1024, exp-15)
	}
	if h&0x8000 != 0 {
		v = -v
	}
	return float32(v)
}

// mediaDeFloat64 redondea a IEEE 754 de media precisión con el modo por
// defecto (al par más cercano), incluidos subnormales, desbordamiento a
// infinito y NaN.
func mediaDeFloat64(f float64) uint16 {
	b := math.Float64bits(f)
	signo := uint16((b >> 48) & 0x8000)
	exp := int((b >> 52) & 0x7FF)
	m := b & 0xFFFFFFFFFFFFF
	if exp == 0x7FF {
		if m == 0 {
			return signo | 0x7C00
		}
		h := signo | 0x7C00 | uint16(m>>42)
		if h&0x3FF == 0 {
			h |= 0x200
		}
		return h
	}
	e := exp - 1023
	if e > 15 {
		return signo | 0x7C00
	}
	if e >= -14 {
		mh := m >> 42
		resto := m & (1<<42 - 1)
		mitad := uint64(1) << 41
		if resto > mitad || (resto == mitad && mh&1 == 1) {
			mh++
		}
		if mh == 0x400 {
			mh = 0
			e++
		}
		if e > 15 {
			return signo | 0x7C00
		}
		return signo | uint16(e+15)<<10 | uint16(mh)
	}
	// Subnormal: el significando completo pesa 2^(e-52) y un half subnormal
	// pesa 2^-24, así que hay que descartar 28-e bits.
	completo := m | 1<<52
	desplazamiento := uint(28 - e)
	if desplazamiento > 53 {
		return signo
	}
	h := completo >> desplazamiento
	resto := completo & (1<<desplazamiento - 1)
	mitad := uint64(1) << (desplazamiento - 1)
	if resto > mitad || (resto == mitad && h&1 == 1) {
		h++
	}
	return signo | uint16(h)
}

// sDesdeVM es el índice s de un operando escalar codificado en el campo Vm:
// Sm = (Vm<<1)|M, con M en el bit 5. Para un operando doble Dm = M:Vm, su
// primer registro s es 2*Dm = (M<<5)|(Vm<<1).
func sDesdeVM(palabra uint32) uint8 {
	return uint8(((palabra & 0xF) << 1) | ((palabra >> 5) & 1))
}

// sDesdeVN es el índice s de un operando escalar: Sn = (Vn<<1)|N, con N en
// el bit 7.
func sDesdeVN(palabra uint32) uint8 {
	return uint8((((palabra >> 16) & 0xF) << 1) | ((palabra >> 7) & 1))
}

// dBaseVM es el índice s del registro doble Dm = M:Vm.
func dBaseVM(palabra uint32) uint8 {
	return uint8((((palabra >> 5) & 1) << 5) | ((palabra & 0xF) << 1))
}

// sDesdeVD es el índice s de un destino escalar: Sd = (Vd<<1)|D, con D en
// el bit 22.
func sDesdeVD(palabra uint32) uint8 {
	return uint8((((palabra >> 12) & 0xF) << 1) | ((palabra >> 22) & 1))
}

// dBaseVD es el índice s del registro doble destino Dd = D:Vd.
func dBaseVD(palabra uint32) uint8 {
	return uint8((((palabra >> 22) & 1) << 5) | (((palabra >> 12) & 0xF) << 1))
}

// dBaseVN es el índice s del registro doble Dn = N:Vn.
func dBaseVN(palabra uint32) uint8 {
	return uint8((((palabra >> 7) & 1) << 5) | (((palabra >> 16) & 0xF) << 1))
}

// decodificarVFPEscalar reconoce el subconjunto A32 de VFP que necesitan los
// recursos reales del IPA. Se llama antes del manejador genérico de
// coprocesador, que sigue sirviendo para el resto de instrucciones p10/p11.
func decodificarVFPEscalar(palabra uint32, cond uint8) (Instruccion, bool) {
	nueva := func(op int, sd, rn, rm uint8, inmediato, desplazamiento uint32) (Instruccion, bool) {
		return Instruccion{
			Operacion:      OperacionVFP,
			Tipo:           OperandoInmediato,
			Tamano:         4,
			Condicion:      cond,
			Rd:             sd,
			Rn:             rn,
			Rm:             rm,
			Inmediato:      uint32(op),
			Desplazamiento: int32(desplazamiento),
			Valida:         true,
		}, true
	}

	// VMOV.F32 sD, #inmediato (bits[23:20]=B, bits[11:8]=A, bits[7:4]=0).
	if palabra&0x0FB00FD0 == 0x0EB00A00 {
		return nueva(vfpMovInmediato, sDesdeVD(palabra), 0, 0,
			0, uint32(int32(vFPInmediato(palabra))))
	}
	// VMOV.F16 sD, #inmediato: misma forma que F32 con bits[11:8]=9. Sólo se
	// escriben los 16 bits bajos del registro s.
	if palabra&0x0FB00FD0 == 0x0EB00900 {
		return nueva(vfpMovMedia, sDesdeVD(palabra), 0, 0,
			0, uint32(mediaInmediato((palabra>>16)&0xF, palabra&0xF)))
	}
	// VSQRT.F32: la normalización de los planos del frustum divide por
	// sqrt(longitud^2); sin él el divisor queda a cero y sale Inf/NaN.
	if palabra&0x0FBF0FD0 == 0x0EB10AC0 {
		return nueva(vfpRaiz, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	// VNEG.F32 sD, sM y VCMP/VCMPE.F32 sD, sM (bits[7:4]=4).
	if palabra&0x0FBF0FD0 == 0x0EB10A40 {
		return nueva(vfpNegar, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB10B40 {
		// VNEG.F64 (capstone: 0xEEB10B40 vneg.f64 d0, d0).
		return nueva(vfpNegar64, dBaseVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB10940 {
		// VNEG.F16 (capstone: 0xEEB10940): niega la mitad baja.
		return nueva(vfpNegarMedia, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB009C0 {
		// VABS.F16 (capstone: 0xEEB009C0).
		return nueva(vfpAbsolutoMedia, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	// VABS.F32: btMatrix3x3::absolute() lo usa para tomar el valor absoluto
	// de la matriz de transformación antes de calcular el AABB. Sin él los
	// términos negativos se propagaban y las cajas salían con min > max.
	if palabra&0x0FBF0FD0 == 0x0EB00AC0 {
		return nueva(vfpAbsoluto, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	if palabra&0x0FFF0FF0 == 0x0EB00BC0 {
		return nueva(vfpAbsoluto64, dBaseVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	// VCMP.F32 sD,sM (bits[7:4]=A) y VCMPE.F32 (bits[7:4]=C). Sin el
	// primero, btDbvt::Intersect decidía con banderas obsoletas y el
	// broadphase no insertaba ningún par de colisión.
	if palabra&0x0FBF0FD0 == 0x0EB40A40 || palabra&0x0FBF0FD0 == 0x0EB40AC0 {
		return nueva(vfpComparaRegistro, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	// VCMP.F32 sD, #0: la app decide aquí si renderiza la escena 3D y si un
	// objeto está dentro del frustum. Comparar contra s0 daba banderas falsas.
	// VCMP.F32/VCMP.E.F32 sD,#0: el bit 6 distingue VCMP de VCMP.E y
	// btDbvtBroadphase::setAabb lo usa antes de negar condicionalmente los
	// extremos del AABB que se pasan a btDbvt::update.
	if palabra&0x0FBF0FD0 == 0x0EB50A40 || palabra&0x0FBF0FD0 == 0x0EB50AC0 {
		return nueva(vfpComparaCero, sDesdeVD(palabra), 0, 0, 0, 0)
	}
	// VMOV.F32 sD, sM, también con condición (vmovgt/vmovmi): la app
	// acota con él el factor de cámara antes de promediarlo.
	if palabra&0x0FBF0FD0 == 0x0EB00A40 {
		return nueva(vfpCopiarRegistro, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	// VNMUL.F32 sD, sN, sM (capstone: 0xEE210A42): Sd = -(Sn*Sm).
	if palabra&0x0FB00F50 == 0x0E200A40 {
		return nueva(vfpProductoNegado, sDesdeVD(palabra), sDesdeVN(palabra), sDesdeVM(palabra), 0, 0)
	}
	// VMOV rN, sD y VMOV.F32 sD, rN.
	if palabra&0x0FF00FF0 == 0x0E100A10 {
		return nueva(vfpMovARM, sDesdeVN(palabra), uint8((palabra>>12)&0xF), 0, 0, 0)
	}
	if palabra&0x0FF00FF0 == 0x0E000A10 {
		return nueva(vfpMovRegistro, sDesdeVN(palabra), uint8((palabra>>12)&0xF), 0, 0, 0)
	}
	// VMRS APSR_nzcv, FPSCR.
	if palabra&0x0FFFFFFF == 0x0EF1FA10 {
		return nueva(vfpVMRS, 0, 0, 0, 0, 0)
	}
	// VMRS Rt, FPSCR (capstone: 0xEEF17A10): sólo se modelan las banderas
	// NZCV; modo de redondeo y excepciones quedan a cero.
	if palabra&0x0FF20FFF == 0x0EF00A10 && (palabra>>12)&0xF != 15 {
		return nueva(vfpVMRSRegistro, uint8((palabra>>12)&0xF), 0, 0, 0, 0)
	}
	// Aritmética double (sz=1, espacio de instrucciones 0xE*0B*): la app
	// promedia y normaliza el factor de cámara en doble precisión. La máscara
	// excluye D (bit 22), N (bit 7) y M (bit 5): son bits de registro
	// (Dd = D:Vd, Dn = N:Vn, Dm = M:Vm), no del opcode.
	if palabra&0x0FB00F50 == 0x0E000B00 {
		return nueva(vfpMla64, dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FB00F50 == 0x0E000B40 {
		return nueva(vfpMls64, dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FB00F50 == 0x0E100B00 {
		// VNMLS.F64 (capstone: 0xEE114B00 vnmls.f64): Dd = Dn*Dm - Dd.
		return nueva(vfpNmls64, dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FB00F50 == 0x0E100B40 {
		// VNMLA.F64 (capstone: 0xEE114B40 vnmla.f64): Dd = -(Dd + Dn*Dm).
		return nueva(vfpNmla64, dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FB00F50 == 0x0E200B00 {
		return nueva(vfpProducto64, dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FB00F50 == 0x0E200B40 {
		// VNMUL.F64 (capstone: 0xEE210B42): Dd = -(Dn*Dm).
		return nueva(vfpProductoNegado64, dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FB00F50 == 0x0E300B00 {
		return nueva(vfpSuma64, dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FB00F50 == 0x0E300B40 {
		return nueva(vfpResta64, dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FB00F50 == 0x0E800B00 {
		// VDIV.F64 usa los mismos campos que VDIV.F32 (comprobado con
		// 0xEE867A07 = VDIV.F32 s14,s12,s14): Vd en bits[15:12] y Vn en
		// bits[19:16].
		return nueva(vfpDivision64, dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FB00FC0 == 0x0EB00B00 {
		return nueva(vfpMovInmediato64, dBaseVD(palabra), 0, 0, 0, uint32(int32(vFPInmediato(palabra))))
	}
	if palabra&0x0FBF0F40 == 0x0EB00B40 {
		return nueva(vfpCopiar64, dBaseVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0F50 == 0x0EB40B40 || palabra&0x0FBF0F50 == 0x0EB50B40 {
		return nueva(vfpCompara64, dBaseVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB10BC0 {
		return nueva(vfpRaiz64, dBaseVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EBD0BC0 {
		return nueva(vfpCvtS32De64, sDesdeVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}

	// Conversiones y comparación en doble precisión usadas por el AABB.
	if palabra&0x0FBF0FD0 == 0x0EBC0BC0 {
		return nueva(vfpCvtU32De64, sDesdeVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB80BC0 {
		return nueva(vfpCvt64DeS32, dBaseVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB80B40 {
		return nueva(vfpCvt64DeU32, dBaseVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	// VADD/VSUB/VMUL.F32 sobre registros dobles (espacio incondicional NEON).
	// Los bits D (22), N (7) y M (5) son el quinto bit de cada registro:
	// sin ellos d16-d31 se direccionaba como d0-d15.
	// La máscara excluye D (22), N (7) y M (5), que son bits de registro, así
	// que hay que exigir el espacio incondicional (cond=0xF): sin ello la
	// misma máscara casaba con instrucciones ARM normales como
	// `sub sp, sp, #imm` (0xE24DDD0B), que dejaban de ejecutarse y
	// corrompían la pila y los registros VFP (W1-WASM-DERIVA).
	if cond == 0xF && (palabra&0x0FB00F50 == 0x02000D00 || palabra&0x0FB00F50 == 0x02200D00 ||
		palabra&0x0FB00F50 == 0x03000D10) {
		dd := uint8((((palabra >> 22) & 1) << 5) | (((palabra >> 12) & 0xF) << 1))
		dn := uint8((((palabra >> 7) & 1) << 5) | (((palabra >> 16) & 0xF) << 1))
		dm := uint8((((palabra >> 5) & 1) << 5) | ((palabra & 0xF) << 1))
		op := vfpSumaVector
		if palabra&0x0FB00F50 == 0x02200D00 {
			op = vfpRestaVector
		} else if palabra&0x0FB00F50 == 0x03000D10 {
			op = vfpProductoVector
		}
		return nueva(op, dd, dn, dm, 0, 0)
	}
	if (palabra&0x0FB00F00 == 0x0E800A00 || palabra&0x0FB00F00 == 0x0E800900) &&
		(palabra>>20)&0xB == 0x8 {
		// VDIV.F32/F16 trabaja con registros s: Rd sale de bits[15:12] y Rn
		// de bits[19:16] (al revés que VADD/VMUL sobre registros d).
		instr, ok := nueva(vfpDivision, sDesdeVD(palabra), sDesdeVN(palabra),
			sDesdeVM(palabra), 0, 0)
		if palabra&0x0F000F00 == 0x0E000900 {
			instr.Ancho = 2
		}
		return instr, ok
	}
	// VCVT.F64.F32 / VCVT.F32.F64: la app convierte cotas float a double
	// antes de llamar a pow() en update_camera. Sin esto el banco doble
	// quedaba con bits de la operación anterior y pow devolvía basura.
	if palabra&0x0FBF0FD0 == 0x0EB70A40 {
		// VRINTX.F32 (capstone: 0xEEB70A40 vrintx.f32 s0, s0): redondeo a
		// entero con el modo actual (por defecto, al par más cercano).
		return nueva(vfpRedondearExacto, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB70B40 {
		// VRINTX.F64 (capstone: 0xEEB70B40 vrintx.f64 d0, d0).
		return nueva(vfpRedondearExacto64, dBaseVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	// VRINTR (redondeo con el modo actual) y VRINTZ (hacia cero):
	// capstone 0xEEB60A40/0xEEB60AC0 y sus formas dobles B40/BC0.
	if palabra&0x0FBF0FD0 == 0x0EB60A40 {
		return nueva(vfpRedondearExacto, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB60AC0 {
		return nueva(vfpTruncar, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB60B40 {
		return nueva(vfpRedondearExacto64, dBaseVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB60BC0 {
		return nueva(vfpTruncar64, dBaseVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB70AC0 {
		return nueva(vfpCvtAF64, dBaseVD(palabra), 0, sDesdeVM(palabra), 0, 0)
	}
	if palabra&0x0FBF0FD0 == 0x0EB70BC0 {
		return nueva(vfpCvtAF32, sDesdeVD(palabra), 0, dBaseVM(palabra), 0, 0)
	}
	// VCVTB/VCVTT entre media precisión y simple/doble. El bit 7 elige la
	// mitad (T=arriba), bit 16 la dirección (op=1: a media), bit 8 el tamaño
	// de la otra punta (sz=1: doble). Capstone: 0xEEB30BC0 vcvtt.f16.f64,
	// 0xEEB20BC0 vcvtt.f64.f16, 0xEEF37A64 vcvtb.f16.f32 s15,s9.
	// La máscara no fija todos los bits del campo de coprocesador: se exige
	// que sea 1010 o 1011 (VFP simple/doble); p15 (sistema) es ARM válido en
	// el mismo espacio y no debe capturarse.
	if palabra&0x0FB20A40 == 0x0EB20A40 && ((palabra>>8)&0xF == 0xA || (palabra>>8)&0xF == 0xB) {
		doble := palabra&(1<<8) != 0
		aMedia := palabra&(1<<16) != 0
		arriba := palabra&(1<<7) != 0
		sd, rm := sDesdeVD(palabra), sDesdeVM(palabra)
		if aMedia {
			if doble {
				rm = dBaseVM(palabra)
			}
		} else if doble {
			sd = dBaseVD(palabra)
		}
		op := int(vfpConvertirDesdeMedia)
		if aMedia {
			op = vfpConvertirAMedia
		}
		instr, ok := nueva(op, sd, 0, rm, 0, 0)
		if arriba {
			instr.Desplazamiento = 16
		}
		if doble {
			instr.Ancho = 8
		} else {
			instr.Ancho = 4
		}
		return instr, ok
	}
	// VMOV entre un double y un par de registros ARM: Rt = bits[15:12],
	// Rt2 = bits[19:16], Dm = M:Vm.
	if palabra&0xFF9000B0 == 0xF2800010 &&
		palabra&(1<<7) == 0 && (palabra>>16)&0x3F < 8 {
		// VMOV (inmediato modificado de NEON). imm8 = abcdefgh con
		// abcd = bits[19:16] y efgh = bits[3:0]; cmode = bits[11:8].
		// Se excluye cmode 1111 (VORR/VBIC con inmediato).
		imm8 := uint32((palabra>>16)&0xF)<<4 | uint32(palabra&0xF)
		cmode := (palabra >> 8) & 0xF
		// Los cmode impares 1..11 son VORR con el mismo inmediato que el
		// cmode par anterior; 13 sigue siendo VMOV y 15 se excluye arriba.
		esOrr := cmode&1 == 1 && cmode < 12
		if esOrr {
			cmode--
		}
		var semilla uint32
		ancho := uint8(4)
		switch cmode {
		case 0:
			semilla = imm8
		case 2:
			semilla = imm8 << 8
		case 4:
			semilla = imm8 << 16
		case 6:
			semilla = imm8 << 24
		case 8:
			// cmode 1000 con imm8[7]=1 es VSHR/VSHL, no VMOV.
			if imm8&0x80 != 0 {
				return Instruccion{}, false
			}
			semilla, ancho = imm8, 2
		case 10:
			if imm8&0x80 != 0 {
				return Instruccion{}, false
			}
			semilla, ancho = imm8<<8, 2
		case 12:
			semilla = imm8<<8 | 0xFF
		case 13:
			semilla = imm8<<8 | 0xFFFF
		case 14:
			semilla, ancho = imm8, 1
		case 15:
			if palabra&(1<<5) != 0 {
				return Instruccion{}, false // VBIC: no modelado
			}
			// VMOV.F32 (inmediato): misma expansión que el banco VFP, con
			// campo = imm8<7:4> (el bit 3 es signo) y mantisa imm8<3:0>.
			campo := imm8 >> 4
			c := campo & 0x7
			exponente := int(c) + 1
			if c >= 4 {
				exponente = int(c) - 7
			}
			valor := (1 + float64(imm8&0xF)/16) * math.Pow(2, float64(exponente))
			if campo >= 8 {
				valor = -valor
			}
			semilla = math.Float32bits(float32(valor))
		default:
			// cmode 1/3/5/7/9/11 son VORR y 15 es VORR/VBIC: no se modelan.
			return Instruccion{}, false
		}
		op := int(vfpMovInmediatoNEON)
		if esOrr {
			op = vfpOrrInmediatoNEON
		}
		instr, ok := nueva(op, dBaseVD(palabra), 0, 0, 0, semilla)
		instr.Ancho = ancho
		return instr, ok
	}
	// VMOV entre registro del núcleo y carril escalar de un registro d:
	// .32 (0xEE100B10/0xEE000B10), .8 y .16, con o sin signo al cargar.
	// El carril se guarda como desplazamiento en bytes dentro del registro d.
	if palabra&0x0E000F10 == 0x0E000B10 {
		d := uint8(((palabra>>7)&1)<<4 | ((palabra >> 16) & 0xF))
		rt := uint8((palabra >> 12) & 0xF)
		// Bits 23:22 son el opcode; 21 es el carril alto y 20 la dirección
		// (1 = cargar), así que ninguno de los dos entra en el opcode.
		op := (palabra >> 22) & 0x3
		cargar := palabra&(1<<20) != 0
		indiceByte := (palabra>>5)&3 | ((palabra>>21)&1)<<2
		var ancho uint8
		var indice uint32
		var conSigno bool
		if op&0x1 != 0 {
			// .8: op 1 (almacén o carga con signo) y op 3 (carga sin signo).
			ancho = 1
			indice = indiceByte
			if op == 0x3 && !cargar {
				return Instruccion{}, false
			}
			conSigno = cargar && op == 0x1
		} else if palabra&(1<<5) != 0 {
			// .16 (bits 7:4 = 3): índice de media palabra (bit 6 y bit 21).
			ancho = 2
			indice = ((palabra >> 6) & 1) | ((palabra>>21)&1)<<1
			switch op {
			case 0x0:
				conSigno = cargar // .s16 al cargar; almacén si no
			case 0x2:
				if !cargar {
					return Instruccion{}, false
				}
			default:
				return Instruccion{}, false
			}
		} else {
			if op != 0x0 || palabra&(1<<6) != 0 {
				return Instruccion{}, false
			}
			ancho = 4
			indice = (palabra >> 21) & 1
		}
		operacion := int(vfpMovARMDesdeCarril)
		if !cargar {
			operacion = vfpMovCarrilDesdeARM
		}
		instr, ok := nueva(operacion, rt, d*2, 0, 0, indice*uint32(ancho))
		instr.Ancho = ancho
		instr.ConSigno = conSigno
		return instr, ok
	}
	if palabra&0x0FF00FD0 == 0x0C400B10 {
		instr, ok := nueva(vfpMovDDesdeARM, dBaseVM(palabra), uint8((palabra>>12)&0xF), 0, 0, 0)
		instr.Rt = uint8((palabra >> 16) & 0xF)
		return instr, ok
	}
	if palabra&0x0FF00FD0 == 0x0C500B10 {
		instr, ok := nueva(vfpMovARMDesdeD, uint8((palabra>>12)&0xF), uint8(((palabra>>5)&1)<<4|palabra&0xF), 0, 0, 0)
		instr.Rt = uint8((palabra >> 16) & 0xF)
		return instr, ok
	}
	// VMOV entre dos registros del núcleo y dos registros s (64 bits):
	// capstone 0xEC412A10 vmov s0,s1,r2,r1 y 0xEC512A10 vmov r2,r1,s0,s1.
	// L = bit 20 elige la dirección; bit 8 = 1 es la forma de un solo d,
	// que ya cubren las reglas anteriores.
	if palabra&0x0FE00ED0 == 0x0C400A10 && palabra&(1<<8) == 0 {
		sd := uint8(((palabra & 0xF) << 1) | ((palabra >> 5) & 1))
		op := int(vfpMovDosDesdeARM)
		if palabra&(1<<20) != 0 {
			op = vfpMovARMDosDesdeD
		}
		instr, ok := nueva(op, sd, uint8((palabra>>12)&0xF), 0, 0, 0)
		instr.Rt = uint8((palabra >> 16) & 0xF) // segundo registro del núcleo
		return instr, ok
	}
	// VCVT entre float32 y enteros firmados/naturales.
	if palabra&0x0FB00F00 == 0x0EB00A00 && (palabra>>20)&0xB == 0xB {
		switch (palabra >> 16) & 0xF {
		case 8:
			return nueva(vfpDeEntero, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
		case 0xC:
			return nueva(vfpDeNatural, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
		case 0xD:
			return nueva(vfpAEntero, sDesdeVD(palabra), 0, sDesdeVM(palabra), 0, 0)
		}
	}
	// VMLA/VMLS/VNMLA/VNMLS/VMUL/VNMUL/VADD/VSUB.F32 sobre registros s.
	// dBoxBox2 los usa al recortar el polígono del punto de contacto; sin
	// ellos el punto sale desplazado y el solver aplica par incorrecto.
	// VFMA/VFMS/VFNMA/VFNMS (operación fusionada) en simple, doble y media
	// precisión: la precisión va en bits[11:8] (9 media, A simple, B doble) y
	// el bit 6 niega. Capstone: 0xEEA10A02 vfma.f32, 0xEE910A42 vfnma.f32,
	// 0xEEA10B02 vfma.f64, 0xEEA10902 vfma.f16.
	if patron := palabra & 0x0FB00000; patron == 0x0EA00000 || patron == 0x0E900000 {
		var ancho uint8
		switch (palabra >> 8) & 0xF {
		case 0x9:
			ancho = 2
		case 0xA:
			ancho = 4
		case 0xB:
			ancho = 8
		default:
			return Instruccion{}, false
		}
		op := int(vfpFmaEscalar)
		switch {
		case patron == 0x0EA00000 && palabra&(1<<6) == 0:
			op = vfpFmaEscalar
		case patron == 0x0EA00000:
			op = vfpFmsEscalar
		case palabra&(1<<6) == 0:
			op = vfpFnmsEscalar
		default:
			op = vfpFnmaEscalar
		}
		sd, rn, rm := sDesdeVD(palabra), sDesdeVN(palabra), sDesdeVM(palabra)
		if ancho == 8 {
			sd, rn, rm = dBaseVD(palabra), dBaseVN(palabra), dBaseVM(palabra)
		}
		instr, ok := nueva(op, sd, rn, rm, 0, 0)
		instr.Ancho = ancho
		return instr, ok
	}
	if (palabra&0x0F000F00 == 0x0E000A00 || palabra&0x0F000F00 == 0x0E000900) && palabra&(1<<4) == 0 {
		media := palabra&0x0F000F00 == 0x0E000900
		// Bits del registro: Sn = (Vn<<1)|N, Sm = (Vm<<1)|M y
		// Sd = (Vd<<1)|D. D es el bit 22 (incluido en el nibble 23:20) y
		// o1 el bit 23: el opcode real es o1:o2:o3, sin D.
		o1 := (palabra >> 23) & 1
		d := (palabra >> 22) & 1
		opc := (palabra >> 20) & 0x3
		neg := palabra&(1<<6) != 0
		var op int
		if o1 == 0 {
			switch opc {
			case 0x0:
				op = vfpMlaEscalar
				if neg {
					op = vfpMlsEscalar
				}
			case 0x1:
				op = vfpNmlaEscalar
				if neg {
					op = vfpNmlsEscalar
				}
			case 0x2:
				op = vfpProductoEscalar
				if neg {
					op = vfpProductoNegado
				}
			case 0x3:
				op = vfpSumaEscalar
				if neg {
					op = vfpRestaEscalar
				}
			}
		}
		if op != 0 {
			vn := uint8(((palabra>>16)&0xF)*2) | uint8((palabra>>7)&1)
			vm := uint8((palabra&0xF)*2) | uint8((palabra>>5)&1)
			sd := uint8(((palabra>>12)&0xF)*2) | uint8(d)
			instr, ok := nueva(op, sd, vn, vm, 0, 0)
			if media {
				instr.Ancho = 2 // media precisión: 16 bits bajos
			}
			return instr, ok
		}
	}
	// VLDM/VSTM (VFP, coprocesador 10/11): `vldmia r3!, {s12}` aparece en el
	// detector box-box de Bullet al copiar vectores. Sin ella el registro VFP
	// conserva el valor anterior y el punto de contacto sale desplazado.
	// Sólo son VLDM/VSTM los modos IA (P=U=1) y DB (P=U=0): las formas IB/DA
	// de LDC/STC no son transferencias múltiples de VFP y se dejan como
	// coprocesador observado (ejecutarlas corrompía la carga de la v1.3).
	if vfpMultiple && palabra&0x0E000000 == 0x0C000000 && (palabra>>9)&0x7 == 0x5 && (palabra>>28) != 0xF {
		sz := (palabra >> 8) & 1
		p := (palabra >> 24) & 1
		u := (palabra >> 23) & 1
		// IA es P=0,U=1 y DB P=1,U=0 (igual que LDM/STM). En DB sin
		// writeback ni carga el patrón coincide con VLDR/VSTR (p. ej.
		// 0xED037A04 es `vstr s14,[r3,#-0x10]`), así que se prefiere VLDR/VSTR.
		if p != u && (p == 0 || palabra&(1<<21) != 0 || palabra&(1<<20) != 0) {
			// imm8 cuenta palabras de 32 bits (0 = 32): en simple son
			// registros s y en doble la mitad (imm8/2 registros d).
			n := uint32(palabra & 0xFF)
			if n == 0 {
				n = 32
			}
			vd := uint8((palabra >> 12) & 0xF)
			d := uint8((palabra >> 22) & 1)
			inicio := vd*2 + d
			cabe := uint32(inicio)+n <= 32
			if sz == 1 {
				inicio = d<<5 | vd<<1
				cabe = n%2 == 0 && uint32(inicio)+n <= 64
			}
			if cabe {
				op := int(vfpCargarMultiple)
				if palabra&(1<<20) == 0 {
					op = vfpGuardarMultiple
				}
				rm := uint8(0)
				if u != 0 {
					rm |= 1 // U: suma al avanzar
				}
				if palabra&(1<<21) != 0 {
					rm |= 2 // W: writeback
				}
				return nueva(op, inicio, uint8((palabra>>16)&0xF), rm, 0, n)
			}
		}
	}
	// VLDR/VSTR dD, [rN, #off]: la forma doble tiene bits[11:8]=0xB.
	// Sin esto, `vldr d8,[pc,#...]` del filtro del acelerómetro se ejecutaba
	// como coprocesador y el literal doble nunca llegaba al banco VFP.
	if vfpDoble && (palabra>>24)&0xF == 0xD && (palabra>>8)&0xF == 0xB {
		desplazamiento := int32(palabra&0xFF) * 4
		if palabra&(1<<23) == 0 {
			desplazamiento = -desplazamiento
		}
		op := uint32(vfpGuardarDoble)
		if palabra&(1<<20) != 0 {
			op = vfpCargarDoble
		}
		// El registro doble es Dd = D:Vd: el bit 22 es su quinto bit. Sin
		// él, `vldr d20,[pc,#...]` cargaba en d4 y d20 quedaba a cero.
		sd := uint8((((palabra >> 22) & 1) << 5) | (((palabra >> 12) & 0xF) << 1))
		return nueva(int(op), sd, uint8((palabra>>16)&0xF),
			0, 0, uint32(desplazamiento))
	}
	// VLDR.16/VSTR.16 (media precisión): U = bit 23 según ARM ARM (1 suma,
	// 0 resta) y el desplazamiento escala por 2. Capstone interpreta el signo
	// al revés en esta forma; se sigue la especificación.
	if (palabra>>24)&0xF == 0xD && (palabra>>8)&0xF == 0x9 {
		desplazamiento := int32(palabra&0xFF) * 2
		if palabra&(1<<23) == 0 {
			desplazamiento = -desplazamiento
		}
		op := vfpGuardar
		if palabra&(1<<20) != 0 {
			op = vfpCargar
		}
		// Sd = Vd:D (el bit 22 sí es el quinto bit del registro s).
		instr, ok := nueva(op, sDesdeVD(palabra), uint8((palabra>>16)&0xF), 0, 0, uint32(desplazamiento))
		instr.Ancho = 2
		return instr, ok
	}
	// VLDR/VSTR sD, [rN, #off] (U en bit23, carga en bit20).
	if (palabra>>24)&0xF == 0xD && (palabra>>8)&0xF == 0xA {
		desplazamiento := int32(palabra&0xFF) * 4
		if palabra&(1<<23) == 0 {
			desplazamiento = -desplazamiento
		}
		op := vfpGuardar
		if palabra&(1<<20) != 0 {
			op = vfpCargar
		}
		return nueva(op, sDesdeVD(palabra), uint8((palabra>>16)&0xF), 0, 0, uint32(desplazamiento))
	}
	return Instruccion{}, false
}

// ejecutarMediaEscalar aplica las operaciones escalares de media precisión:
// opera sobre los 16 bits bajos de los registros s y escribe sólo esa mitad.
// El cálculo va en float64 (todo half es exacto ahí) y se redondea una sola
// vez a half.
func (i *Interpretador) ejecutarMediaEscalar(instr *Instruccion, sd uint8) {
	a := float64(mediaAFloat32(uint16(i.VF[instr.Rn])))
	b := float64(mediaAFloat32(uint16(i.VF[instr.Rm])))
	d := float64(mediaAFloat32(uint16(i.VF[sd])))
	var r float64
	switch instr.Inmediato {
	case vfpSumaEscalar:
		r = a + b
	case vfpRestaEscalar:
		r = a - b
	case vfpProductoEscalar:
		r = a * b
	case vfpProductoNegado:
		r = -(a * b)
	case vfpMlaEscalar:
		r = d + a*b
	case vfpMlsEscalar:
		r = d - a*b
	case vfpNmlaEscalar:
		r = -(d + a*b)
	case vfpNmlsEscalar:
		r = a*b - d
	default:
		return
	}
	i.VF[sd] = i.VF[sd]&0xFFFF0000 | uint32(mediaDeFloat64(r))
}

func (i *Interpretador) ejecutarVFP(instr *Instruccion, pcOperando uint32) {
	sd := instr.Rd
	valor := func(reg uint8) float32 {
		if reg >= uint8(len(i.VF)) {
			return 0
		}
		return math.Float32frombits(i.VF[reg])
	}
	guardar := func(reg uint8, v float32) {
		// Índices fuera del banco (codificaciones vectoriales de armv6 que
		// pasan de s63) se ignoran para evitar un panic.
		if reg >= uint8(len(i.VF)) {
			return
		}
		if depurarVF16 && reg == 16 {
			fmt.Fprintf(os.Stderr, "VF16 pc=0x%X v=%v\n", i.Registros.R[15], v)
		}
		if depurarNaN && math.IsNaN(float64(v)) {
			fmt.Fprintf(os.Stderr, "NANVF pc=0x%X reg=%d bits=%08X\n", i.Registros.R[15], reg, math.Float32bits(v))
		}
		if depurarNaN && reg == 6 {
			fmt.Fprintf(os.Stderr, "WR6 pc=0x%X bits=%08X v=%v\n", i.Registros.R[15], math.Float32bits(v), v)
		}
		if depurarNaN && (reg == 14 || reg == 15) && v == 0 {
			fmt.Fprintf(os.Stderr, "WR014 pc=0x%X reg=%d bits=%08X\n", i.Registros.R[15], reg, math.Float32bits(v))
		}
		if depurarNaN && math.IsInf(float64(v), 0) && (reg == 6 || reg == 12) {
			fmt.Fprintf(os.Stderr, "INFVF pc=0x%X reg=%d bits=%08X\n", i.Registros.R[15], reg, math.Float32bits(v))
		}
		if breakGrande && reg <= 3 {
			anotarVF(reg, i.Registros.R[15], math.Float32bits(v))
		}
		if breakGrande && grandesVistos < 20 && reg >= 2 && reg <= 3 &&
			(math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1e12) {
			grandesVistos++
			fmt.Fprintf(os.Stderr, "SEED32 pc=0x%X reg=%d rd=%d rn=%d rm=%d raw=0x%08X v=%v\n",
				i.Registros.R[15], reg, instr.Rd, instr.Rn, instr.Rm,
				i.Memoria.Leer32(i.Registros.R[15]&^1), v)
		}
		if breakGrande && grandesVistos < 20 &&
			(math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1e12) {
			if !pcCamaraGrande[i.Registros.R[15]] {
				grandesVistos++
				fmt.Fprintf(os.Stderr, "BIGVF pc=0x%X reg=%d bits=%08X v=%v\n", i.Registros.R[15], reg, math.Float32bits(v), v)
			}
		}
		i.VF[reg] = math.Float32bits(v)
	}
	valor64 := func(reg uint8) float64 {
		// El banco VF modela s0..s31 (d0..d15): un carril fuera de rango se
		// trata como 0 en vez de desbordar el array.
		lo, hi := uint32(0), uint32(0)
		if reg < uint8(len(i.VF)) {
			lo = i.VF[reg]
		}
		if reg+1 < uint8(len(i.VF)) {
			hi = i.VF[reg+1]
		}
		return math.Float64frombits(uint64(lo) | uint64(hi)<<32)
	}
	guardar64 := func(reg uint8, v float64) {
		if reg >= uint8(len(i.VF)) {
			return
		}
		if depurarNaN && (reg == 12 || reg == 14) && v == 0 {
			fmt.Fprintf(os.Stderr, "WR64-0 pc=0x%X reg=%d\n", i.Registros.R[15], reg)
		}
		if breakGrande && grandesVistos < 20 && reg >= 2 && reg <= 3 &&
			(math.IsInf(v, 0) || math.Abs(v) > 1e12) {
			grandesVistos++
			fmt.Fprintf(os.Stderr, "SEED64 pc=0x%X reg=%d rd=%d rn=%d rm=%d raw=0x%08X v=%v\n",
				i.Registros.R[15], reg, instr.Rd, instr.Rn, instr.Rm,
				i.Memoria.Leer32(i.Registros.R[15]&^1), v)
		}
		if breakGrande && grandesVistos < 20 &&
			(math.IsInf(v, 0) || math.Abs(v) > 1e12) {
			grandesVistos++
			fmt.Fprintf(os.Stderr, "BIGVF64 pc=0x%X reg=%d rd=%d rn=%d rm=%d raw=0x%08X v=%v\n",
				i.Registros.R[15], reg, instr.Rd, instr.Rn, instr.Rm,
				i.Memoria.Leer32(i.Registros.R[15]&^1), v)
		}
		bits := math.Float64bits(v)
		i.VF[reg] = uint32(bits)
		if reg+1 < uint8(len(i.VF)) {
			i.VF[reg+1] = uint32(bits >> 32)
		}
		if breakGrande && reg <= 3 {
			anotarVF(reg, i.Registros.R[15], i.VF[reg])
			anotarVF(reg+1, i.Registros.R[15], i.VF[reg+1])
		}
	}
	// chk rastrea las escrituras directas (sin pasar por guardar/guardar64)
	// de d1 (s2:s3), el registro que llega enorme a la VDIV.F64 de 0x6C8D6.
	chk := func(reg uint8, bits uint32) {
		if !breakGrande || reg > 3 {
			return
		}
		anotarVF(reg, i.Registros.R[15], bits)
		if grandesVistos >= 40 {
			return
		}
		v := math.Float32frombits(bits)
		if math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1e12 {
			grandesVistos++
			fmt.Fprintf(os.Stderr, "SEEDDIR pc=0x%X reg=%d op=%d raw=0x%08X bits=%08X v=%v\n",
				i.Registros.R[15], reg, instr.Inmediato,
				i.Memoria.Leer32(i.Registros.R[15]&^1), bits, v)
		}
	}
	// cvt lista una vez por PC las conversiones ejecutadas con el campo Vm
	// real (bits[3:0]) y el de bits[19:16], que es fijo en la codificación.
	cvt := func(nombre string) {
		if !depurarCvt {
			return
		}
		pc := i.Registros.R[15]
		if cvtsVistos[pc] || len(cvtsVistos) > 40 {
			return
		}
		cvtsVistos[pc] = true
		w := i.Memoria.Leer32(pc &^ 1)
		if i.Thumb {
			w = (w >> 16) | (w << 16)
		}
		fmt.Fprintf(os.Stderr, "CVT %s pc=0x%X raw=0x%08X rd=%d rm=%d Vm=%d Vn=%d\n",
			nombre, pc, w, instr.Rd, instr.Rm, w&0xF, (w>>16)&0xF)
	}

	switch instr.Inmediato {
	case vfpMovInmediato:
		guardar(sd, math.Float32frombits(uint32(instr.Desplazamiento)))
	case vfpMovMedia:
		// La media precisión ocupa los 16 bits bajos; el resto no cambia.
		i.VF[sd] = i.VF[sd]&0xFFFF0000 | uint32(instr.Desplazamiento)
	case vfpMovRegistro:
		i.VF[sd] = i.Registros.R[instr.Rn]
		chk(sd, i.VF[sd])
	case vfpDivision:
		if instr.Ancho == 2 {
			// Media precisión: divide en float64 y redondea una vez a half.
			a := float64(mediaAFloat32(uint16(i.VF[instr.Rn])))
			b := float64(mediaAFloat32(uint16(i.VF[instr.Rm])))
			i.VF[sd] = i.VF[sd]&0xFFFF0000 | uint32(mediaDeFloat64(a/b))
			break
		}
		if depurarNaN && i.Registros.R[15] == 0x87E4 {
			fmt.Fprintf(os.Stderr, "DIV87E4 a=0x%X (%v) b=0x%X (%v) rn=%d rm=%d\n",
				i.VF[instr.Rn], valor(instr.Rn), i.VF[instr.Rm], valor(instr.Rm), instr.Rn, instr.Rm)
		}
		if depurarNaN && i.Registros.R[15] == 0x8820 {
			fmt.Fprintf(os.Stderr, "DIV8820 a=0x%X (%v) b=0x%X (%v) sd=%d rn=%d rm=%d\n",
				i.VF[instr.Rn], valor(instr.Rn), i.VF[instr.Rm], valor(instr.Rm), sd, instr.Rn, instr.Rm)
		}
		divisor := valor(instr.Rm)
		numerador := valor(instr.Rn)
		// La app divide por un campo del nivel que el HLE deja a cero;
		// en silicio daría infinito y envenena la cámara con NaN. Un
		// divisor mínimo mantiene el cálculo finito sin inventar escena.
		if divisor == 0 && numerador != 0 {
			divisor = float32(math.Copysign(1e-20, float64(numerador)))
		}
		guardar(sd, numerador/divisor)
	case vfpMaxEnteroVector, vfpMinEnteroVector, vfpMediaSumaVector, vfpMediaRestaVector, vfpMediaRedondeadaVector,
		vfpSumaSaturadaVector, vfpDiferenciaAbsolutaVector, vfpMaxSinSignoVector, vfpRestaSaturadaNaturalVector,
		vfpMinSinSignoVector, vfpRestaSaturadaVector, vfpAcumulaDiferenciaAbsolutaVector,
		vfpAndVector, vfpOrrVector, vfpEorVector, vfpBicVector, vfpComparaMayorIgualVector, vfpComparaMayorVector,
		vfpDesplazaRegistroVector, vfpDesplazaRedondeadoVector, vfpDesplazaSaturadoRedondeadoVector:
		// Operaciones enteras por carril. Con Q=1 (instr.Cuatro) se aplican a
		// las dos mitades de 64 bits del registro cuádruple.
		leerU64 := func(reg uint8) uint64 {
			lo, hi := uint32(0), uint32(0)
			if reg < uint8(len(i.VF)) {
				lo = i.VF[reg]
			}
			if reg+1 < uint8(len(i.VF)) {
				hi = i.VF[reg+1]
			}
			return uint64(lo) | uint64(hi)<<32
		}
		ancho := uint(instr.Ancho)
		if ancho == 0 {
			ancho = 4
		}
		bits := ancho * 8
		mascara := (uint64(1) << bits) - 1
		conSigno := func(v uint64) int64 {
			if instr.ConSigno && v&(uint64(1)<<(bits-1)) != 0 {
				return int64(v | ^mascara)
			}
			return int64(v)
		}
		mitades := uint8(1)
		if instr.Cuatro {
			mitades = 2
		}
		for mitad := uint8(0); mitad < mitades; mitad++ {
			off := mitad * 2
			a, b := leerU64(instr.Rn+off), leerU64(instr.Rm+off)
			var res uint64
			for carril := uint(0); carril < 8/ancho; carril++ {
				desp := carril * ancho * 8
				va := conSigno((a >> desp) & mascara)
				vb := conSigno((b >> desp) & mascara)
				var vr int64
				switch instr.Inmediato {
				case vfpMaxEnteroVector:
					vr = va
					if vb > va {
						vr = vb
					}
				case vfpMinEnteroVector:
					vr = va
					if vb < va {
						vr = vb
					}
				case vfpMediaSumaVector:
					vr = (va + vb) >> 1
				case vfpMediaRestaVector:
					vr = (va - vb) >> 1
				case vfpMediaRedondeadaVector:
					vr = (va + vb + 1) >> 1
				case vfpSumaSaturadaVector:
					if instr.ConSigno {
						minimo := -(int64(1) << (bits - 1))
						maximo := (int64(1) << (bits - 1)) - 1
						vr = va + vb
						if vr < minimo {
							vr = minimo
						} else if vr > maximo {
							vr = maximo
						}
					} else {
						// Saturación natural: 0..2^bits-1.
						ur := ((a >> desp) & mascara) + ((b >> desp) & mascara)
						if ur > mascara {
							ur = mascara
						}
						vr = int64(ur)
					}
				case vfpDiferenciaAbsolutaVector:
					vr = va - vb
					if vr < 0 {
						vr = -vr
					}
				case vfpMaxSinSignoVector:
					ua, ub := (a>>desp)&mascara, (b>>desp)&mascara
					vr = int64(ua)
					if ub > ua {
						vr = int64(ub)
					}
				case vfpDesplazaRedondeadoVector:
					// VRSHL Dd, Dm, Dn: igual que vshl con redondeo al
					// desplazar a la derecha.
					n := int(int8((a >> desp) & 0xFF))
					va := (b >> desp) & mascara
					var r uint64
					if n >= 0 {
						if uint(n) < bits {
							r = va << uint(n)
						}
					} else {
						r = desplazaRedondeadoDerecha(va, uint(-n), bits, instr.ConSigno)
					}
					vr = int64(r & mascara)
				case vfpDesplazaSaturadoRedondeadoVector:
					// VQRSHL: como VRSHL y, al desplazar a la izquierda,
					// satura al rango del carril.
					n := int(int8((a >> desp) & 0xFF))
					va := (b >> desp) & mascara
					var r uint64
					if n < 0 {
						r = desplazaRedondeadoDerecha(va, uint(-n), bits, instr.ConSigno)
					} else {
						k := uint(n)
						desborda := va != 0
						if k < bits {
							r = va << k
							desborda = (r>>k) != va || r&^mascara != 0
							// Con signo, un positivo que cambia el bit de signo
							// también desborda.
							if instr.ConSigno && va&(uint64(1)<<(bits-1)) == 0 &&
								r&(uint64(1)<<(bits-1)) != 0 {
								desborda = true
							}
						}
						if desborda {
							switch {
							case !instr.ConSigno:
								r = mascara
							case va&(uint64(1)<<(bits-1)) != 0:
								r = (mascara >> 1) + 1
							default:
								r = mascara >> 1
							}
						}
					}
					vr = int64(r & mascara)
				case vfpDesplazaRegistroVector:
					// VSHL Dd, Dm, Dn: el dato es Vm y el desplazamiento
					// (byte bajo con signo) es Vn. Derecha lógica.
					n := int(int8((a >> desp) & 0xFF))
					va := (b >> desp) & mascara
					var r uint64
					if n >= 0 {
						if uint(n) < bits {
							r = va << uint(n)
						}
					} else if uint(-n) < bits {
						r = va >> uint(-n)
					}
					vr = int64(r & mascara)
				case vfpRestaSaturadaNaturalVector:
					ua, ub := (a>>desp)&mascara, (b>>desp)&mascara
					if ua > ub {
						vr = int64(ua - ub)
					} else {
						vr = 0
					}
				case vfpMinSinSignoVector:
					ua, ub := (a>>desp)&mascara, (b>>desp)&mascara
					vr = int64(ua)
					if ub < ua {
						vr = int64(ub)
					}
				case vfpRestaSaturadaVector:
					minimo := -(int64(1) << (bits - 1))
					maximo := (int64(1) << (bits - 1)) - 1
					vr = va - vb
					if vb > 0 && vr > va {
						vr = minimo // desbordamiento negativo
					} else if vb < 0 && vr < va {
						vr = maximo // desbordamiento positivo
					} else if vr < minimo {
						vr = minimo
					} else if vr > maximo {
						vr = maximo
					}
				case vfpAcumulaDiferenciaAbsolutaVector:
					dif := va - vb
					if dif < 0 {
						dif = -dif
					}
					previo := (leerU64(instr.Rd+off) >> desp) & mascara
					vr = int64((previo + uint64(dif)) & mascara)
				case vfpAndVector:
					vr = int64(uint64(va) & uint64(vb))
				case vfpOrrVector:
					vr = int64(uint64(va) | uint64(vb))
				case vfpEorVector:
					vr = int64(uint64(va) ^ uint64(vb))
				case vfpBicVector:
					vr = int64(uint64(va) &^ uint64(vb))
				case vfpComparaMayorIgualVector:
					if va >= vb {
						vr = int64(mascara)
					}
				case vfpComparaMayorVector:
					if va > vb {
						vr = int64(mascara)
					}
				}
				res |= (uint64(vr) & mascara) << desp
			}
			if instr.Rd+off < uint8(len(i.VF)) {
				i.VF[instr.Rd+off] = uint32(res)
			}
			if instr.Rd+off+1 < uint8(len(i.VF)) {
				i.VF[instr.Rd+off+1] = uint32(res >> 32)
			}
		}
	case vfpMaxParEnteroVector, vfpMinParEnteroVector, vfpSumaParEnteroVector:
		// Por pares enteros: los primeros carriles salen de Dn y el resto de Dm.
		leerU64 := func(reg uint8) uint64 {
			lo, hi := uint32(0), uint32(0)
			if reg < uint8(len(i.VF)) {
				lo = i.VF[reg]
			}
			if reg+1 < uint8(len(i.VF)) {
				hi = i.VF[reg+1]
			}
			return uint64(lo) | uint64(hi)<<32
		}
		ancho := uint(instr.Ancho)
		if ancho == 0 {
			ancho = 4
		}
		bits := ancho * 8
		mascara := (uint64(1) << bits) - 1
		conSigno := func(v uint64) int64 {
			if instr.ConSigno && v&(uint64(1)<<(bits-1)) != 0 {
				return int64(v | ^mascara)
			}
			return int64(v)
		}
		mitades := uint8(1)
		if instr.Cuatro {
			mitades = 2
		}
		for mitad := uint8(0); mitad < mitades; mitad++ {
			off := mitad * 2
			a, b := leerU64(instr.Rn+off), leerU64(instr.Rm+off)
			var res uint64
			carriles := 8 / ancho
			medio := carriles / 2
			for k := uint(0); k < medio; k++ {
				// El par de entrada son los carriles 2k y 2k+1 del grupo, y
				// el resultado va al carril k (o k+medio para el segundo).
				origen := 2 * k * ancho * 8
				for grupo, fuente := range []uint64{a, b} {
					v0 := (fuente >> origen) & mascara
					v1 := (fuente >> (origen + ancho*8)) & mascara
					s0, s1 := conSigno(v0), conSigno(v1)
					var elegido int64
					switch instr.Inmediato {
					case vfpMaxParEnteroVector:
						elegido = s0
						if s1 > s0 {
							elegido = s1
						}
					case vfpMinParEnteroVector:
						elegido = s0
						if s1 < s0 {
							elegido = s1
						}
					default: // vpadd
						elegido = s0 + s1
					}
					destino := (k + uint(grupo)*medio) * ancho * 8
					res |= (uint64(elegido) & mascara) << destino
				}
			}
			if instr.Rd+off < uint8(len(i.VF)) {
				i.VF[instr.Rd+off] = uint32(res)
			}
			if instr.Rd+off+1 < uint8(len(i.VF)) {
				i.VF[instr.Rd+off+1] = uint32(res >> 32)
			}
		}
	case vfpExtraerVector:
		// VEXT: concatena Dm:Dn (Q=1: Qm:Qn) y extrae desde imm4*8.
		carriles := uint8(2)
		if instr.Cuatro {
			carriles = 4
		}
		if instr.Rd+carriles > uint8(len(i.VF)) || instr.Rn+carriles > uint8(len(i.VF)) ||
			instr.Rm+carriles > uint8(len(i.VF)) {
			return
		}
		var origen [8]uint32
		for k := uint8(0); k < carriles; k++ {
			origen[k] = i.VF[instr.Rn+k]
			origen[carriles+k] = i.VF[instr.Rm+k]
		}
		desplazamiento := uint32(instr.Desplazamiento) // imm4 ya está en bytes
		for k := uint8(0); k < carriles; k++ {
			var palabra uint32
			for b := uint32(0); b < 4; b++ {
				pos := desplazamiento + 4*uint32(k) + b
				origenByte := uint8(origen[pos/4] >> (8 * (pos % 4)))
				palabra |= uint32(origenByte) << (8 * b)
			}
			i.VF[instr.Rd+k] = palabra
		}
	case vfpSumaParFloatVector:
		// Par a par: D[0] = N[0]+N[1]; D[1] = M[0]+M[1].
		for carril := uint8(0); carril < 2; carril++ {
			base := instr.Rn
			if carril == 1 {
				base = instr.Rm
			}
			guardar(instr.Rd+carril, valor(base)+valor(base+1))
		}
	case vfpMaxParVector, vfpMinParVector:
		// Par a par: D[0] = op(N[0],N[1]); D[1] = op(M[0],M[1]).
		for carril := uint8(0); carril < 2; carril++ {
			base := instr.Rn
			if carril == 1 {
				base = instr.Rm
			}
			a, b := valor(base), valor(base+1)
			var r float32
			if instr.Inmediato == vfpMaxParVector {
				r = float32(math.Max(float64(a), float64(b)))
			} else {
				r = float32(math.Min(float64(a), float64(b)))
			}
			guardar(instr.Rd+carril, r)
		}
	case vfpMaxFloatVector, vfpMinFloatVector:
		carriles := uint8(2)
		if instr.Cuatro {
			carriles = 4
		}
		for lane := uint8(0); lane < carriles; lane++ {
			a, b := valor(instr.Rn+lane), valor(instr.Rm+lane)
			if instr.Inmediato == vfpMaxFloatVector {
				guardar(instr.Rd+lane, float32(math.Max(float64(a), float64(b))))
			} else {
				guardar(instr.Rd+lane, float32(math.Min(float64(a), float64(b))))
			}
		}
	case vfpSumaEnteraVector, vfpRestaEnteraVector:
		// Operan sobre 64 bits por mitad (dos palabras s) con carriles de 1,
		// 2 o 4 bytes, desbordamiento modular y dos mitades si Q=1.
		leerU64 := func(reg uint8) uint64 {
			lo, hi := uint32(0), uint32(0)
			if reg < uint8(len(i.VF)) {
				lo = i.VF[reg]
			}
			if reg+1 < uint8(len(i.VF)) {
				hi = i.VF[reg+1]
			}
			return uint64(lo) | uint64(hi)<<32
		}
		ancho := uint(instr.Ancho)
		if ancho == 0 {
			ancho = 4
		}
		mascara := (uint64(1) << (ancho * 8)) - 1
		mitades := uint8(1)
		if instr.Cuatro {
			mitades = 2
		}
		for mitad := uint8(0); mitad < mitades; mitad++ {
			off := mitad * 2
			a, b := leerU64(instr.Rn+off), leerU64(instr.Rm+off)
			var res uint64
			for carril := uint(0); carril < 8/ancho; carril++ {
				desp := carril * ancho * 8
				va := (a >> desp) & mascara
				vb := (b >> desp) & mascara
				var vr uint64
				if instr.Inmediato == vfpSumaEnteraVector {
					vr = (va + vb) & mascara
				} else {
					vr = (va - vb) & mascara
				}
				res |= vr << desp
			}
			if instr.Rd+off < uint8(len(i.VF)) {
				i.VF[instr.Rd+off] = uint32(res)
			}
			if instr.Rd+off+1 < uint8(len(i.VF)) {
				i.VF[instr.Rd+off+1] = uint32(res >> 32)
			}
		}
	case vfpMlaVector, vfpComparaIgualVector:
		carriles := uint8(2)
		if instr.Cuatro {
			carriles = 4
		}
		for lane := uint8(0); lane < carriles; lane++ {
			a, b := valor(instr.Rn+lane), valor(instr.Rm+lane)
			switch instr.Inmediato {
			case vfpMlaVector:
				guardar(instr.Rd+lane, valor(instr.Rd+lane)+a*b)
			case vfpComparaIgualVector:
				if a == b {
					guardar(instr.Rd+lane, math.Float32frombits(0xFFFFFFFF))
				} else {
					guardar(instr.Rd+lane, 0)
				}
			}
		}
	case vfpSumaVector, vfpRestaVector, vfpProductoVector:
		pc := i.Registros.R[15]
		if depurarNaN && (pc == 0x5C60 || pc == 0x5C98 || pc == 0x5CD4) {
			fmt.Fprintf(os.Stderr, "FILTRO pc=0x%X rd=%d rn=%d rm=%d d7=%08X_%08X d9=%08X_%08X d6=%08X_%08X\n",
				pc, instr.Rd, instr.Rn, instr.Rm,
				i.VF[15], i.VF[14], i.VF[19], i.VF[18], i.VF[13], i.VF[12])
		}
		if depurarNaN && i.Registros.R[15] == 0xCC40 {
			fmt.Fprintf(os.Stderr, "MULCC40 rn=%d rm=%d rd=%d a0=%v a1=%v b0=%v b1=%v\n",
				instr.Rn, instr.Rm, instr.Rd, valor(instr.Rn), valor(instr.Rn+1), valor(instr.Rm), valor(instr.Rm+1))
		}
		// vmul/vadd/vsub.f32 sobre registros d operan dos carriles: cancelar
		// la mitad alta (como en la forma escalar) corrompe los vectores de
		// btVector3 y deja la gravedad acumulada a cero.
		carriles := uint8(2)
		if instr.Cuatro {
			carriles = 4
		}
		for lane := uint8(0); lane < carriles; lane++ {
			a, b := valor(instr.Rn+lane), valor(instr.Rm+lane)
			switch instr.Inmediato {
			case vfpSumaVector:
				guardar(instr.Rd+lane, a+b)
			case vfpRestaVector:
				guardar(instr.Rd+lane, a-b)
			case vfpProductoVector:
				guardar(instr.Rd+lane, a*b)
			}
		}
	case vfpDesplazaRedondeadoInmediatoVector, vfpDesplazaRedondeadoAcumulaVector:
		i.ejecutarDesplazaRedondeadoInmediato(instr)
	case vfpMultiplicaAcumulaLargaVector, vfpDiferenciaAbsolutaAcumulaLargaVector:
		// Destino Q (4 palabras); fuentes D con carriles de `ancho` bytes.
		if uint32(instr.Rd)+4 > uint32(len(i.VF)) {
			return
		}
		ancho := uint(instr.Ancho)
		if ancho == 0 {
			ancho = 4
		}
		anchoDestino := ancho * 2
		mascaraFuente := uint64(1)<<(ancho*8) - 1
		mascaraDestino := uint64(1)<<(anchoDestino*8) - 1
		extender := func(v uint64) int64 {
			v &= mascaraFuente
			if instr.ConSigno && v&(uint64(1)<<(ancho*8-1)) != 0 {
				return int64(v | ^mascaraFuente)
			}
			return int64(v)
		}
		leer := func(base uint8, off uint32) uint64 {
			palabra := off / 4
			desp := (off % 4) * 8
			lo, hi := uint64(0), uint64(0)
			if uint32(base)+palabra < uint32(len(i.VF)) {
				lo = uint64(i.VF[base+uint8(palabra)])
			}
			if uint32(base)+palabra+1 < uint32(len(i.VF)) {
				hi = uint64(i.VF[base+uint8(palabra)+1])
			}
			return (lo | hi<<32) >> desp
		}
		escribir := func(base uint8, off uint32, v uint64) {
			palabra := off / 4
			desp := (off % 4) * 8
			for hecho := uint32(0); hecho < uint32(anchoDestino); {
				idx := uint32(base) + palabra
				if idx >= uint32(len(i.VF)) {
					return
				}
				n := 4 - desp/8
				if n > uint32(anchoDestino)-hecho {
					n = uint32(anchoDestino) - hecho
				}
				mascara := uint32(1)<<(n*8) - 1
				i.VF[idx] = i.VF[idx]&^(mascara<<desp) | (uint32(v>>(hecho*8))&mascara)<<desp
				hecho += n
				desp = 0
				palabra++
			}
		}
		for e := uint32(0); e < uint32(8/ancho); e++ {
			off := e * uint32(ancho)
			a, b := extender(leer(instr.Rn, off)), extender(leer(instr.Rm, off))
			var v uint64
			if instr.Inmediato == vfpMultiplicaAcumulaLargaVector {
				v = uint64(a * b)
			} else {
				dif := a - b
				if dif < 0 {
					dif = -dif
				}
				v = uint64(dif)
			}
			offD := e * uint32(anchoDestino)
			prev := leer(instr.Rd, offD) & mascaraDestino
			escribir(instr.Rd, offD, (prev+v)&mascaraDestino)
		}
	case vfpRestaEstrechaAltaVector:
		// Cuatro elementos de 32 bits en Qn/Qm -> cuatro mitades altas en Dd.
		for k := uint8(0); k < 4; k++ {
			if instr.Rn+k >= uint8(len(i.VF)) || instr.Rm+k >= uint8(len(i.VF)) ||
				instr.Rd+k/2 >= uint8(len(i.VF)) {
				return
			}
			alto := uint32(uint16((i.VF[instr.Rn+k] - i.VF[instr.Rm+k]) >> 16))
			if k%2 == 0 {
				i.VF[instr.Rd+k/2] = alto
			} else {
				i.VF[instr.Rd+k/2] |= alto << 16
			}
		}
	case vfpReciprocaPaso:
		// VRECPS.F32: por carril, 2 - a*b.
		mitades := uint8(1)
		if instr.Cuatro {
			mitades = 2
		}
		for mitad := uint8(0); mitad < mitades; mitad++ {
			off := mitad * 2
			for lane := uint8(0); lane < 2; lane++ {
				a := valor(instr.Rn + off + lane)
				b := valor(instr.Rm + off + lane)
				guardar(instr.Rd+off+lane, 2-a*b)
			}
		}
	case vfpRaizCuadradaReciproca:
		// VRSQRTS.F32: por carril, (3 - a*b)/2 (paso de Newton para 1/sqrt).
		mitades := uint8(1)
		if instr.Cuatro {
			mitades = 2
		}
		for mitad := uint8(0); mitad < mitades; mitad++ {
			off := mitad * 2
			for lane := uint8(0); lane < 2; lane++ {
				a := valor(instr.Rn + off + lane)
				b := valor(instr.Rm + off + lane)
				guardar(instr.Rd+off+lane, (3-a*b)*0.5)
			}
		}
	case vfpPruebaBitsVector:
		// VTST: por carril, todo unos si (a & b) != 0; si no, cero.
		ancho := uint(instr.Ancho)
		if ancho == 0 {
			ancho = 4
		}
		bits := ancho * 8
		mascara := uint32(1)<<bits - 1
		palabras := uint8(2)
		if instr.Cuatro {
			palabras = 4
		}
		for k := uint8(0); k < palabras; k++ {
			a, b := i.VF[instr.Rn+k], i.VF[instr.Rm+k]
			var r uint32
			for carril := uint(0); carril < 32/bits; carril++ {
				if ((a>>(carril*bits))&mascara)&((b>>(carril*bits))&mascara) != 0 {
					r |= mascara << (carril * bits)
				}
			}
			i.VF[instr.Rd+k] = r
		}
	case vfpProductoEnteroVector, vfpMlaEnteroVector, vfpMlsEnteroVector:
		// Multiplicación entera modular por carril; vmla/vmls acumulan.
		ancho := uint(instr.Ancho)
		if ancho == 0 {
			ancho = 4
		}
		bits := ancho * 8
		mascara := uint32(1)<<bits - 1
		palabras := uint8(2)
		if instr.Cuatro {
			palabras = 4
		}
		for k := uint8(0); k < palabras; k++ {
			a, b, d := i.VF[instr.Rn+k], i.VF[instr.Rm+k], i.VF[instr.Rd+k]
			var r uint32
			for carril := uint(0); carril < 32/bits; carril++ {
				desp := carril * bits
				sa := (a >> desp) & mascara
				sb := (b >> desp) & mascara
				vd := (d >> desp) & mascara
				var vr uint32
				switch instr.Inmediato {
				case vfpProductoEnteroVector:
					vr = sa * sb
				case vfpMlaEnteroVector:
					vr = vd + sa*sb
				default:
					vr = vd - sa*sb
				}
				r |= (vr & mascara) << desp
			}
			i.VF[instr.Rd+k] = r
		}
	case vfpSumaEscalar, vfpRestaEscalar, vfpProductoEscalar, vfpProductoNegado,
		vfpMlaEscalar, vfpMlsEscalar, vfpNmlaEscalar, vfpNmlsEscalar:
		if instr.Ancho == 2 {
			i.ejecutarMediaEscalar(instr, sd)
			break
		}
		a, b := valor(instr.Rn), valor(instr.Rm)
		var r float32
		switch instr.Inmediato {
		case vfpSumaEscalar:
			r = a + b
		case vfpRestaEscalar:
			r = a - b
		case vfpProductoEscalar:
			r = a * b
		case vfpProductoNegado:
			r = -(a * b)
		case vfpMlaEscalar:
			r = valor(sd) + a*b
		case vfpMlsEscalar:
			// ARM ARM: VMLS.F32 Vd,Vn,Vm => Vd = Vd - Vn*Vm.
			r = valor(sd) - a*b
		case vfpNmlaEscalar:
			r = -(valor(sd) + a*b)
		case vfpNmlsEscalar:
			// VNMLS: Vd = -(Vd - Vn*Vm) = Vn*Vm - Vd.
			r = a*b - valor(sd)
		}
		guardar(sd, r)
	case vfpFmaEscalar, vfpFmsEscalar, vfpFnmaEscalar, vfpFnmsEscalar:
		// Fusionadas: un único redondeo con math.FMA.
		doble := instr.Ancho == 8
		media := instr.Ancho == 2
		leer := func(reg uint8) float64 {
			if doble {
				return valor64(reg)
			}
			if media {
				return float64(mediaAFloat32(uint16(i.VF[reg])))
			}
			return float64(valor(reg))
		}
		a, b, d := leer(instr.Rn), leer(instr.Rm), leer(sd)
		var r float64
		switch instr.Inmediato {
		case vfpFmaEscalar:
			r = math.FMA(a, b, d)
		case vfpFmsEscalar:
			r = math.FMA(-a, b, d)
		case vfpFnmaEscalar:
			r = -math.FMA(a, b, d)
		default:
			r = math.FMA(a, b, -d)
		}
		switch {
		case doble:
			guardar64(sd, r)
		case media:
			i.VF[sd] = i.VF[sd]&0xFFFF0000 | uint32(mediaDeFloat64(r))
		default:
			guardar(sd, float32(r))
		}
	case vfpSuma, vfpResta, vfpProducto:
		a, b := valor(instr.Rn), valor(instr.Rm)
		switch instr.Inmediato {
		case vfpSuma:
			guardar(sd, a+b)
		case vfpResta:
			guardar(sd, a-b)
		case vfpProducto:
			guardar(sd, a*b)
		}
		guardar(sd+1, 0) // mitad alta del registro doble no usada aquí
	case vfpDeEntero:
		guardar(sd, float32(int32(i.VF[instr.Rm])))
	case vfpDeNatural:
		guardar(sd, float32(i.VF[instr.Rm]))
	case vfpAEntero:
		v := valor(instr.Rm)
		if math.IsNaN(float64(v)) || float64(v) >= 0x7F800000 || float64(v) <= -0x7F800000 {
			i.VF[sd] = 0x80000000 // valor entero indefinido
		} else {
			i.VF[sd] = uint32(int32(v))
		}
	case vfpCopiarRegistro:
		guardar(sd, valor(instr.Rm))
	case vfpRaiz:
		guardar(sd, float32(math.Sqrt(float64(valor(instr.Rm)))))
	case vfpRedondearExacto:
		guardar(sd, float32(math.RoundToEven(float64(valor(instr.Rm)))))
	case vfpRedondearExacto64:
		guardar64(sd, math.RoundToEven(valor64(instr.Rm)))
	case vfpTruncar:
		guardar(sd, float32(math.Trunc(float64(valor(instr.Rm)))))
	case vfpTruncar64:
		guardar64(sd, math.Trunc(valor64(instr.Rm)))
	case vfpRaiz64:
		guardar64(sd, math.Sqrt(valor64(instr.Rm)))
	case vfpProducto64:
		guardar64(sd, valor64(instr.Rn)*valor64(instr.Rm))
	case vfpProductoNegado64:
		guardar64(sd, -(valor64(instr.Rn) * valor64(instr.Rm)))
	case vfpSuma64:
		guardar64(sd, valor64(instr.Rn)+valor64(instr.Rm))
	case vfpResta64:
		guardar64(sd, valor64(instr.Rn)-valor64(instr.Rm))
	case vfpDivision64:
		if breakGrande && i.Registros.R[15] == 0x6C8D6 && divs64Vistos < 20 {
			divs64Vistos++
			fmt.Fprintf(os.Stderr, "DIV64 pc=0x%X rd=%d rn=%d rm=%d num=%v den=%v s2=%08X s3=%08X f2=%v f3=%v\n",
				i.Registros.R[15], instr.Rd, instr.Rn, instr.Rm,
				valor64(instr.Rn), valor64(instr.Rm),
				i.VF[2], i.VF[3],
				math.Float32frombits(i.VF[2]), math.Float32frombits(i.VF[3]))
			if divs64Vistos == 1 {
				for reg := uint8(2); reg <= 3; reg++ {
					n := nHistVF[reg]
					if n > len(histVF[reg]) {
						n = len(histVF[reg])
					}
					for k := 0; k < n; k++ {
						e := histVF[reg][(nHistVF[reg]-n+k)%len(histVF[reg])]
						fmt.Fprintf(os.Stderr, "HIST s%d pc=0x%X bits=%08X f=%v\n",
							reg, e.pc, e.bits, math.Float32frombits(e.bits))
					}
				}
			}
		}
		guardar64(sd, valor64(instr.Rn)/valor64(instr.Rm))
	case vfpMla64:
		if depurarNaN && i.Registros.R[15] == 0x5C6C {
			fmt.Fprintf(os.Stderr, "VMLA d7=%08X_%08X d6=%08X_%08X d8=%08X_%08X\n",
				i.VF[15], i.VF[14], i.VF[13], i.VF[12], i.VF[17], i.VF[16])
		}
		guardar64(sd, valor64(sd)+valor64(instr.Rn)*valor64(instr.Rm))
	case vfpMls64:
		guardar64(sd, valor64(sd)-valor64(instr.Rn)*valor64(instr.Rm))
	case vfpNmla64:
		guardar64(sd, -(valor64(sd) + valor64(instr.Rn)*valor64(instr.Rm)))
	case vfpNmls64:
		guardar64(sd, valor64(instr.Rn)*valor64(instr.Rm)-valor64(sd))
	case vfpMovInmediato64:
		guardar64(sd, float64(math.Float32frombits(uint32(instr.Desplazamiento))))
	case vfpCopiar64:
		guardar64(sd, valor64(instr.Rm))
	case vfpCompara64:
		// Misma tabla NZCV que VCMP.F32 (ARM ARM A8.6.298): mayor -> C,
		// igual -> C|Z, menor -> N, NaN (unordered) -> C|V. La resta previa
		// no servía: no fijaba C/V y con NaN daba banderas falsas.
		a, b := valor64(sd), valor64(instr.Rm)
		i.VFPS &^= FlagN | FlagZ | FlagC | FlagV
		switch {
		case math.IsNaN(a) || math.IsNaN(b):
			i.VFPS |= FlagC | FlagV
		case a > b:
			i.VFPS |= FlagC
		case a == b:
			i.VFPS |= FlagC | FlagZ
		default:
			i.VFPS |= FlagN
		}
	case vfpCvtU32De64:
		i.VF[sd] = uint32(valor64(instr.Rm))
		chk(sd, i.VF[sd])
	case vfpCvt64DeS32:
		guardar64(sd, float64(int32(i.VF[instr.Rm])))
	case vfpCvt64DeU32:
		guardar64(sd, float64(i.VF[instr.Rm]))
	case vfpCvtS32De64:
		cvt("s32.f64")
		i.VF[sd] = uint32(int32(valor64(instr.Rm)))
		chk(sd, i.VF[sd])
	case vfpNegar:
		guardar(sd, -valor(instr.Rm))
	case vfpNegar64:
		guardar64(sd, -valor64(instr.Rm))
	case vfpNegarMedia:
		i.VF[sd] = i.VF[sd]&0xFFFF0000 | (i.VF[instr.Rm]^0x8000)&0xFFFF
	case vfpAbsolutoMedia:
		i.VF[sd] = i.VF[sd]&0xFFFF0000 | i.VF[instr.Rm]&0x7FFF
	case vfpAbsoluto:
		if instr.Rm == sd {
			i.VF[sd] &^= 1 << 31
		} else {
			guardar(sd, float32(math.Abs(float64(valor(instr.Rm)))))
		}
	case vfpAbsoluto64:
		if instr.Rm == sd {
			i.VF[sd+1] &^= 1 << 31
		} else {
			guardar64(sd, math.Abs(valor64(instr.Rm)))
		}
	case vfpComparaCero, vfpComparaRegistro:
		a := valor(sd)
		b := float32(0)
		if instr.Inmediato == vfpComparaRegistro {
			b = valor(instr.Rm)
		}
		// VCMP fija NZCV como una comparación: C=1 si a>=b (o unordered),
		// N=1 si a<b, Z=1 si iguales, V=1 sólo si hay NaN. Sin C, los
		// `bhi` de btDbvtAabbMm::Intersect nunca se cumplen.
		i.VFPS &^= FlagN | FlagZ | FlagC | FlagV
		if math.IsNaN(float64(a)) || math.IsNaN(float64(b)) {
			i.VFPS |= FlagC | FlagV
		} else if a > b {
			i.VFPS |= FlagC
		} else if a == b {
			i.VFPS |= FlagC | FlagZ
		} else {
			i.VFPS |= FlagN
		}
	case vfpVMRS:
		i.Registros.CPSR &^= FlagN | FlagZ | FlagC | FlagV
		i.Registros.CPSR |= i.VFPS & (FlagN | FlagZ | FlagC | FlagV)
	case vfpVMRSRegistro:
		i.Registros.R[instr.Rd] = i.VFPS
	case vfpCvtAF64:
		bits := math.Float64bits(float64(valor(instr.Rm)))
		i.VF[sd], i.VF[sd+1] = uint32(bits), uint32(bits>>32)
	case vfpConvertirDesdeMedia:
		// Media precisión -> simple/doble: el half está en la mitad elegida.
		h := uint16((i.VF[instr.Rm] >> uint32(instr.Desplazamiento)) & 0xFFFF)
		v := mediaAFloat32(h)
		if instr.Ancho == 8 {
			guardar64(sd, float64(v))
		} else {
			guardar(sd, v)
		}
	case vfpConvertirAMedia:
		// Simple/doble -> media precisión (redondeo del FPSCR, al par por
		// defecto); se escribe la mitad elegida y se conserva la otra.
		desp := uint32(instr.Desplazamiento)
		var v float64
		if instr.Ancho == 8 {
			v = valor64(instr.Rm)
		} else {
			v = float64(valor(instr.Rm))
		}
		h := uint32(mediaDeFloat64(v))
		i.VF[sd] = i.VF[sd]&^(0xFFFF<<desp) | h<<desp
	case vfpCvtAF32:
		cvt("f32.f64")
		bits := uint64(i.VF[instr.Rm]) | uint64(i.VF[instr.Rm+1])<<32
		guardar(sd, float32(math.Float64frombits(bits)))
	case vfpMovDDesdeARM:
		if depurarNaN && (i.Registros.R[15] == 0x5C68 || i.Registros.R[15] == 0x5CA0 || i.Registros.R[15] == 0x5CD8) {
			fmt.Fprintf(os.Stderr, "MOV6 pc=0x%X r0=0x%X r1=0x%X\n",
				i.Registros.R[15], i.Registros.R[0], i.Registros.R[1])
		}
		i.VF[sd] = i.Registros.R[instr.Rn]
		i.VF[sd+1] = i.Registros.R[instr.Rt]
		chk(sd, i.VF[sd])
		chk(sd+1, i.VF[sd+1])
	case vfpMovARMDesdeD:
		i.Registros.R[sd] = i.VF[instr.Rn*2]
		i.Registros.R[instr.Rt] = i.VF[instr.Rn*2+1]
	case vfpMovDosDesdeARM:
		i.VF[sd] = i.Registros.R[instr.Rn]
		i.VF[sd+1] = i.Registros.R[instr.Rt]
	case vfpMovARMDosDesdeD:
		i.Registros.R[instr.Rn] = i.VF[sd]
		i.Registros.R[instr.Rt] = i.VF[sd+1]
	case vfpMovARM:
		i.Registros.R[instr.Rn] = i.VF[sd]
	case vfpMovInmediatoNEON, vfpOrrInmediatoNEON:
		// El inmediato se replica en todos los carriles del registro d.
		semilla := uint32(instr.Desplazamiento)
		var palabra32 uint32
		switch instr.Ancho {
		case 1:
			b := semilla & 0xFF
			palabra32 = b * 0x01010101
		case 2:
			h := semilla & 0xFFFF
			palabra32 = h | h<<16
		default:
			palabra32 = semilla
		}
		aplicar := func(reg uint8) {
			if reg >= uint8(len(i.VF)) {
				return
			}
			if instr.Inmediato == vfpOrrInmediatoNEON {
				i.VF[reg] |= palabra32
			} else {
				i.VF[reg] = palabra32
			}
		}
		aplicar(instr.Rd)
		aplicar(instr.Rd + 1)
	case vfpMovARMDesdeCarril, vfpMovCarrilDesdeARM:
		off := uint32(instr.Desplazamiento)
		dir := uint32(instr.Rn) + off/4
		if dir >= uint32(len(i.VF)) {
			return
		}
		desplazamiento := (off % 4) * 8
		anchoBits := uint32(instr.Ancho) * 8
		mascara := uint32(1)<<anchoBits - 1
		if instr.Inmediato == vfpMovARMDesdeCarril {
			v := (i.VF[dir] >> desplazamiento) & mascara
			if instr.ConSigno && v&(1<<(anchoBits-1)) != 0 {
				v |= ^mascara
			}
			i.Registros.R[instr.Rd] = v
		} else {
			v := i.Registros.R[instr.Rd] & mascara
			i.VF[dir] = i.VF[dir]&^(mascara<<desplazamiento) | v<<desplazamiento
		}
	case vfpCargarDoble, vfpGuardarDoble:
		base := i.Registros.R[instr.Rn]
		if instr.Rn == 15 {
			base = pcOperando &^ 3
		}
		dir := uint32(int32(base) + instr.Desplazamiento)
		if err := i.comprobarRango(dir, 8, "vfp-memoria-doble"); err != nil {
			return
		}
		if instr.Inmediato == vfpCargarDoble {
			i.VF[sd], i.VF[sd+1] = i.Memoria.Leer32(dir), i.Memoria.Leer32(dir+4)
			chk(sd, i.VF[sd])
			chk(sd+1, i.VF[sd+1])
		} else {
			i.Memoria.Escribir32(dir, i.VF[sd])
			i.Memoria.Escribir32(dir+4, i.VF[sd+1])
		}
	case vfpCargarMultiple, vfpGuardarMultiple:
		// n es el número de palabras de 32 bits transferidas (en doble, dos
		// por registro d). El banco VFP ya está en palabras.
		base := i.Registros.R[instr.Rn]
		n := uint32(instr.Desplazamiento)
		total := n * 4
		inc := instr.Rm&1 != 0
		escribir := instr.Inmediato == vfpGuardarMultiple
		if depurarVLDM {
			fmt.Fprintf(os.Stderr, "VLDM pc=0x%X palabra=0x%08X rn=%d base=0x%X n=%d inc=%v escribir=%v w=%v\n",
				i.Registros.R[15], i.Memoria.Leer32(i.Registros.R[15]), instr.Rn, base, n, inc,
				escribir, instr.Rm&2 != 0)
		}
		dir := base
		if !inc {
			dir = base - total
		}
		for k := uint32(0); k < n; k++ {
			if err := i.comprobarRango(dir+4*k, 4, "vfp-memoria-multiple"); err != nil {
				return
			}
			if escribir {
				i.Memoria.Escribir32(dir+4*k, i.VF[uint32(instr.Rd)+k])
			} else {
				i.VF[uint32(instr.Rd)+k] = i.Memoria.Leer32(dir + 4*k)
			}
		}
		if instr.Rm&2 != 0 {
			if inc {
				i.Registros.R[instr.Rn] = base + total
			} else {
				i.Registros.R[instr.Rn] = dir
			}
		}
	case vfpCargar, vfpGuardar:
		base := i.Registros.R[instr.Rn]
		if instr.Rn == 15 {
			base = pcOperando &^ 3
		}
		dir := uint32(int32(base) + instr.Desplazamiento)
		ancho := uint32(4)
		if instr.Ancho == 2 {
			ancho = 2
		}
		if err := i.comprobarRango(dir, ancho, "vfp-memoria"); err != nil {
			return
		}
		if instr.Inmediato == vfpCargar && ancho == 2 {
			// VLDR.16: el valor de media precisión ocupa la mitad baja y la
			// alta queda a cero.
			i.VF[sd] = uint32(i.Memoria.Leer16(dir))
		} else if instr.Inmediato == vfpGuardar && ancho == 2 {
			i.Memoria.Escribir16(dir, uint16(i.VF[sd]))
		} else if instr.Inmediato == vfpCargar {
			v := i.Memoria.Leer32(dir)
			if depurarNaN && sd == 14 && v == 0xFFC00000 {
				fmt.Fprintf(os.Stderr, "VLDRNAN pc=0x%X dir=0x%X rn=%d off=%d\n",
					i.Registros.R[15], dir, instr.Rn, instr.Desplazamiento)
			}
			i.VF[sd] = v
		} else {
			i.Memoria.Escribir32(dir, i.VF[sd])
		}
	default:
		i.emitir("cpu", fmt.Sprintf("VFP suboperación desconocida %d", instr.Inmediato))
	}
}

// neonA32Registros descompone los campos de registro de una instrucción NEON
// en A32: Dd = D:Vd (D = bit 22), Dn = N:Vn (N = bit 7) y Dm = M:Vm
// (M = bit 5). Devuelve el índice s base de cada registro doble.
func neonA32Registros(palabra uint32) (vd, vn, vm uint8) {
	vd = uint8(((palabra>>22)&1)<<5) | uint8(((palabra>>12)&0xF)<<1)
	vn = uint8(((palabra>>7)&1)<<5) | uint8(((palabra>>16)&0xF)<<1)
	vm = uint8(((palabra>>5)&1)<<5) | uint8((palabra&0xF)<<1)
	return
}

// decodificarNEONA32 reconoce las formas NEON A32 de tres registros sobre f32
// que aparecen en el binario (vadd, vceq y vmla). Las máscaras se derivaron
// con capstone: se fijó un bit cada vez y se conservaron los que cambian la
// instrucción. El resto de NEON A32 sigue como coprocesador observado.
func decodificarNEONA32(palabra uint32) (Instruccion, bool) {
	nueva := func(op int) (Instruccion, bool) {
		vd, vn, vm := neonA32Registros(palabra)
		return Instruccion{
			Operacion: OperacionVFP,
			Tipo:      OperandoInmediato,
			Tamano:    4,
			Condicion: 0xE,
			Rd:        vd,
			Rn:        vn,
			Rm:        vm,
			Inmediato: uint32(op),
			Cuatro:    palabra&(1<<6) != 0,
			ConSigno:  palabra&(1<<24) == 0,
			Valida:    true,
		}, true
	}
	switch {
	case palabra&0xFE801F50 == 0xF2800800, palabra&0xFE801F50 == 0xF2800500:
		// vmlal/vabal (largas con acumulación): tamaño en [21:20] y destino Q.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		op := vfpMultiplicaAcumulaLargaVector
		if palabra&0xFE801F50 == 0xF2800500 {
			op = vfpDiferenciaAbsolutaAcumulaLargaVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0x02800F10 == 0x02800210, palabra&0x02800F10 == 0x02800310:
		// VRSHR/VRSRA: esize = f(L:imm6) según ARM ARM (L = bit 7) y
		// shift = {16,32,64} - imm6.
		imm6 := (palabra >> 16) & 0x3F
		l := (palabra >> 7) & 1
		var esize, shift uint
		switch {
		case l == 1:
			esize, shift = 64, uint(64-imm6)
		case imm6 >= 32:
			esize, shift = 32, uint(64-imm6)
		case imm6 >= 16:
			esize, shift = 16, uint(32-imm6)
		case imm6 >= 8:
			esize, shift = 8, uint(16-imm6)
		default:
			return Instruccion{}, false
		}
		op := int(vfpDesplazaRedondeadoInmediatoVector)
		if palabra&(1<<8) != 0 {
			op = vfpDesplazaRedondeadoAcumulaVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(esize / 8)
		instr.Desplazamiento = int32(shift)
		return instr, ok
	case palabra&0xFFB10F51 == 0xF2800600:
		// vsubhn.i16: Dd = mitad alta de (Qn - Qm) por elemento de 32 bits.
		return nueva(vfpRestaEstrechaAltaVector)
	case palabra&0xFFB00F10 == 0xF2000F10:
		// vrecps.f32: Dd = 2 - Dn*Dm por carril (paso de Newton para 1/x).
		return nueva(vfpReciprocaPaso)
	case palabra&0xFFB00F10 == 0xF2200F10:
		// vrsqrts.f32: Dd = (3 - Dn*Dm)/2 por carril (paso de Newton).
		return nueva(vfpRaizCuadradaReciproca)
	case palabra&0xFFB00F10 == 0xF2000D00:
		return nueva(vfpSumaVector)
	case palabra&0xFFB00F50 == 0xF2000E00:
		return nueva(vfpComparaIgualVector)
	case palabra&0xFFB00F50 == 0xF2000D10:
		return nueva(vfpMlaVector)
	case palabra&0xFF800F10 == 0xF2000800, palabra&0xFF800F10 == 0xF3000800:
		// size en bits[21:20]: 0 = i8, 1 = i16, 2 = i32; 3 no es válido.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		op := vfpSumaEnteraVector
		if palabra&0xFF800F10 == 0xF3000800 {
			op = vfpRestaEnteraVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFFB00010 == 0xF2B00000:
		// vext: extrae bytes del par concatenado Dm:Dn (Q=1: Qm:Qn) desde
		// imm4*8. Va antes de la regla laxa de vhadd, que también casaría.
		instr, ok := nueva(vfpExtraerVector)
		instr.Desplazamiento = int32((palabra >> 8) & 0xF)
		return instr, ok
	case palabra&0xFF800F10 == 0xF2000600, palabra&0xFF800F50 == 0xF2000610,
		palabra&0xFE000F10 == 0xF2000000, palabra&0xFE000F10 == 0xF2000200:
		// vmax, vmin, vhadd y vhsub con signo (U = bit 24 = 0);
		// tamaño en [21:20] como en vadd entero.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		var op int
		switch {
		case palabra&0xFF800F10 == 0xF2000600:
			op = vfpMaxEnteroVector
		case palabra&0xFF800F50 == 0xF2000610:
			op = vfpMinEnteroVector
		case palabra&0xFE000F10 == 0xF2000000:
			op = vfpMediaSumaVector
		default:
			op = vfpMediaRestaVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFF800F50 == 0xF2000100:
		// vrhadd con signo (U = 0); tamaño en [21:20].
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		instr, ok := nueva(vfpMediaRedondeadaVector)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFF800F10 == 0xF2000910:
		// vmul entero: tamaño en [21:20]. La forma U=1 es vmul.p8
		// (multiplicación polinómica) y no entra aquí.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		instr, ok := nueva(vfpProductoEnteroVector)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFF800F10 == 0xF2000900, palabra&0xFF800F10 == 0xF3000900:
		// vmla/vmls enteros (U elige acumular o restar): tamaño en [21:20].
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		op := vfpMlaEnteroVector
		if palabra&0xFF800F10 == 0xF3000900 {
			op = vfpMlsEnteroVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFE800F10 == 0xF2000510:
		// vqrshl por registro: como vrshl pero saturando el resultado.
		tamano := (palabra >> 20) & 0x3
		instr, ok := nueva(vfpDesplazaSaturadoRedondeadoVector)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFE800F10 == 0xF2000500:
		// vrshl por registro: como vshl pero redondea los desplazamientos a
		// la derecha.
		tamano := (palabra >> 20) & 0x3
		instr, ok := nueva(vfpDesplazaRedondeadoVector)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFE800F10 == 0xF2000400:
		// vshl por registro: tamaño en [21:20] (3 = 64 bits). El dato es Vm
		// y la cantidad, con signo, el byte bajo de Vn.
		tamano := (palabra >> 20) & 0x3
		instr, ok := nueva(vfpDesplazaRegistroVector)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFF800F50 == 0xF2000810:
		// vtst: (Dn & Dm) != 0 por carril; resultado todo unos o cero.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		instr, ok := nueva(vfpPruebaBitsVector)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFF800F10 == 0xF2000710, palabra&0xFF800F10 == 0xF2000210,
		palabra&0xFF800F10 == 0xF3000610:
		// vaba.s, vqsub.s y vmin.u: tamaño en [21:20]. vqsub admite 64 bits.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 && palabra&0xFF800F10 != 0xF2000210 {
			return Instruccion{}, false
		}
		var op int
		switch {
		case palabra&0xFF800F10 == 0xF2000710:
			op = vfpAcumulaDiferenciaAbsolutaVector
		case palabra&0xFF800F10 == 0xF2000210:
			op = vfpRestaSaturadaVector
		default:
			op = vfpMinSinSignoVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFF800F10 == 0xF3000600, palabra&0xFF800F10 == 0xF3000210:
		// vmax.u y vqsub.u: tamaño en [21:20]. vqsub admite 64 bits.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 && palabra&0xFF800F10 != 0xF3000210 {
			return Instruccion{}, false
		}
		op := vfpMaxSinSignoVector
		if palabra&0xFF800F10 == 0xF3000210 {
			op = vfpRestaSaturadaNaturalVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFE800F10 == 0xF2000310, palabra&0xFE800F10 == 0xF2000300:
		// vcge/vcgt (bit 8 distingue >= de >; U elige con o sin signo);
		// tamaño en [21:20]. La máscara excluye U: con 0xFF800F10 sólo
		// casaban las formas con signo.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		op := vfpComparaMayorIgualVector
		if palabra&0xFE800F10 == 0xF2000300 {
			op = vfpComparaMayorVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFFB00F10 == 0xF2000110, palabra&0xFFB00F10 == 0xF2100110,
		palabra&0xFFB00F10 == 0xF2200110, palabra&0xFFB00F10 == 0xF3000110:
		// Lógicas de NEON: vand, vbic, vorr y veor (bits 20, 21 y 24).
		var op int
		switch palabra & 0xFFB00F10 {
		case 0xF2000110:
			op = vfpAndVector
		case 0xF2100110:
			op = vfpBicVector
		case 0xF2200110:
			op = vfpOrrVector
		default:
			op = vfpEorVector
		}
		return nueva(op)
	case palabra&0xFF800F50 == 0xF2000B10:
		// vpadd entero: suma por pares, tamaño en [21:20].
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		instr, ok := nueva(vfpSumaParEnteroVector)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFE800F50 == 0xF2000A00, palabra&0xFE800F50 == 0xF2000A10:
		// vpmax/vpmin enteros: tamaño en [21:20], U = bit 24 (sin signo).
		// La máscara excluye U: con 0xFF800F50 las formas .u8 nunca casaban.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		op := vfpMaxParEnteroVector
		if palabra&0xFE800F50 == 0xF2000A10 {
			op = vfpMinParEnteroVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(1 << tamano)
		instr.ConSigno = palabra&(1<<24) == 0
		return instr, ok
	case palabra&0xFFB00F50 == 0xF3000D00:
		// vpadd.f32: suma por pares como vpmax/vpmin.f32 con el opcode 0xD.
		return nueva(vfpSumaParFloatVector)
	case palabra&0xFFB00F50 == 0xF3000F00, palabra&0xFFB00F50 == 0xF3200F00:
		// vpmax/vpmin.f32: máximo/mínimo por pares dentro de cada operando.
		op := vfpMaxParVector
		if palabra&0xFFB00F50 == 0xF3200F00 {
			op = vfpMinParVector
		}
		return nueva(op)
	case palabra&0xFFB00F10 == 0xF2200D00:
		// vsub.f32: misma familia que vadd.f32 con el bit 21.
		return nueva(vfpRestaVector)
	case palabra&0xFE800F50 == 0xF2000010, palabra&0xFF800F50 == 0xF2000700:
		// vqadd (s y u) y vabd.s: tamaño en [21:20] (0=i8, 1=i16, 2=i32).
		// La máscara de vqadd excluye U: con 0xFF800F50 la forma .u no casaba.
		tamano := (palabra >> 20) & 0x3
		if tamano > 2 {
			return Instruccion{}, false
		}
		op := vfpSumaSaturadaVector
		if palabra&0xFF800F50 == 0xF2000700 {
			op = vfpDiferenciaAbsolutaVector
		}
		instr, ok := nueva(op)
		instr.Ancho = uint8(1 << tamano)
		return instr, ok
	case palabra&0xFFB00F10 == 0xF2000F00, palabra&0xFFB00F10 == 0xF2200F00:
		// vmax/vmin.f32 (bit 21 distingue max de min).
		op := vfpMaxFloatVector
		if palabra&0xFFB00F10 == 0xF2200F00 {
			op = vfpMinFloatVector
		}
		return nueva(op)
	}
	return Instruccion{}, false
}

// desplazaRedondeadoDerecha desplaza lógicamente a la derecha redondeando al
// más cercano (suma media unidad antes de desplazar).
func desplazaRedondeadoDerecha(va uint64, k, bits uint, conSigno bool) uint64 {
	mascara := uint64(1)<<bits - 1
	if k == 0 {
		return va
	}
	v := int64(va)
	if conSigno && va&(uint64(1)<<(bits-1)) != 0 {
		v = int64(va | ^mascara)
	}
	if k < bits {
		v = (v + int64(1)<<(k-1)) >> k
	} else if k == bits {
		v = (v + int64(1)<<(k-1)) >> k
	} else {
		v = 0
	}
	return uint64(v) & mascara
}

// ejecutarDesplazaRedondeadoInmediato aplica VRSHR/VRSRA: desplazamiento a la
// derecha por inmediato con redondeo (aritmético si el elemento es con signo)
// y acumulación opcional sobre el destino.
func (i *Interpretador) ejecutarDesplazaRedondeadoInmediato(instr *Instruccion) {
	ancho := uint(instr.Ancho)
	if ancho == 0 {
		ancho = 4
	}
	bits := ancho * 8
	mascara := uint64(1)<<bits - 1
	k := uint(instr.Desplazamiento)
	acumula := instr.Inmediato == vfpDesplazaRedondeadoAcumulaVector
	mitades := uint8(1)
	if instr.Cuatro {
		mitades = 2
	}
	for mitad := uint8(0); mitad < mitades; mitad++ {
		off := mitad * 2
		if instr.Rm+off+1 >= uint8(len(i.VF)) || instr.Rd+off+1 >= uint8(len(i.VF)) {
			return
		}
		var a, d uint64
		for w := uint8(0); w < 2; w++ {
			a |= uint64(i.VF[instr.Rm+off+w]) << (32 * w)
			d |= uint64(i.VF[instr.Rd+off+w]) << (32 * w)
		}
		var res uint64
		for carril := uint(0); carril < 64/bits; carril++ {
			desp := carril * bits
			r := desplazaRedondeadoDerecha((a>>desp)&mascara, k, bits, instr.ConSigno)
			if acumula {
				r = (r + (d>>desp)&mascara) & mascara
			}
			res |= r << desp
		}
		for w := uint8(0); w < 2; w++ {
			i.VF[instr.Rd+off+w] = uint32(res >> (32 * w))
		}
	}
}
