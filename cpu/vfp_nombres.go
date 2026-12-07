// Nombres de las suboperaciones VFP en el orden de las constantes de
// vfp.go. Se generan del bloque const para que el diagnóstico muestre el
// nombre que el intérprete está ejecutando, aunque el desensamblador de
// texto aún no reconozca la codificación.

package cpu

import "fmt"

var nombresVFPOp = [...]string{
	1:   "vfpMovInmediato",
	2:   "vfpMovMedia",
	3:   "vfpMovRegistro",
	4:   "vfpSuma",
	5:   "vfpProducto",
	6:   "vfpAEntero",
	7:   "vfpDeEntero",
	8:   "vfpDeNatural",
	9:   "vfpNegar",
	10:  "vfpNegar64",
	11:  "vfpNegarMedia",
	12:  "vfpAbsolutoMedia",
	13:  "vfpAbsoluto",
	14:  "vfpAbsoluto64",
	15:  "vfpCargar",
	16:  "vfpGuardar",
	17:  "vfpComparaCero",
	18:  "vfpVMRS",
	19:  "vfpVMRSRegistro",
	20:  "vfpMovARM",
	21:  "vfpDivision",
	22:  "vfpResta",
	23:  "vfpComparaRegistro",
	24:  "vfpCvtAF64",
	25:  "vfpCvtAF32",
	26:  "vfpConvertirDesdeMedia",
	27:  "vfpConvertirAMedia",
	28:  "vfpMovDDesdeARM",
	29:  "vfpMovARMDesdeD",
	30:  "vfpMovDosDesdeARM",
	31:  "vfpMovARMDosDesdeD",
	32:  "vfpCopiarRegistro",
	33:  "vfpProducto64",
	34:  "vfpSuma64",
	35:  "vfpResta64",
	36:  "vfpDivision64",
	37:  "vfpMla64",
	38:  "vfpMls64",
	39:  "vfpMovInmediato64",
	40:  "vfpCopiar64",
	41:  "vfpCompara64",
	42:  "vfpCvtS32De64",
	43:  "vfpCvtU32De64",
	44:  "vfpCvt64DeU32",
	45:  "vfpRaiz",
	46:  "vfpCargarDoble",
	47:  "vfpGuardarDoble",
	48:  "vfpSumaVector",
	49:  "vfpRestaVector",
	50:  "vfpProductoVector",
	51:  "vfpCargarMultiple",
	52:  "vfpGuardarMultiple",
	53:  "vfpSumaEscalar",
	54:  "vfpRestaEscalar",
	55:  "vfpProductoEscalar",
	56:  "vfpProductoNegado",
	57:  "vfpProductoNegado64",
	58:  "vfpMlaEscalar",
	59:  "vfpMlsEscalar",
	60:  "vfpNmlaEscalar",
	61:  "vfpNmlsEscalar",
	62:  "vfpFmaEscalar",
	63:  "vfpFmsEscalar",
	64:  "vfpFnmaEscalar",
	65:  "vfpFnmsEscalar",
	66:  "vfpRaiz64",
	67:  "vfpMlaVector",
	68:  "vfpComparaIgualVector",
	69:  "vfpSumaEnteraVector",
	70:  "vfpProductoEnteroVector",
	71:  "vfpMlaEnteroVector",
	72:  "vfpMlsEnteroVector",
	73:  "vfpDesplazaRegistroVector",
	74:  "vfpDesplazaRedondeadoVector",
	75:  "vfpDesplazaSaturadoRedondeadoVector",
	76:  "vfpRestaEnteraVector",
	77:  "vfpMaxEnteroVector",
	78:  "vfpMinEnteroVector",
	79:  "vfpMediaSumaVector",
	80:  "vfpMediaRestaVector",
	81:  "vfpMediaRedondeadaVector",
	82:  "vfpMaxFloatVector",
	83:  "vfpMinFloatVector",
	84:  "vfpSumaSaturadaVector",
	85:  "vfpDiferenciaAbsolutaVector",
	86:  "vfpMaxSinSignoVector",
	87:  "vfpRestaSaturadaNaturalVector",
	88:  "vfpMinSinSignoVector",
	89:  "vfpRestaSaturadaVector",
	90:  "vfpAcumulaDiferenciaAbsolutaVector",
	91:  "vfpMaxParVector",
	92:  "vfpMinParVector",
	93:  "vfpAndVector",
	94:  "vfpOrrVector",
	95:  "vfpEorVector",
	96:  "vfpBicVector",
	97:  "vfpComparaMayorIgualVector",
	98:  "vfpComparaMayorVector",
	99:  "vfpMovARMDesdeCarril",
	100: "vfpMovCarrilDesdeARM",
	101: "vfpMovInmediatoNEON",
	102: "vfpOrrInmediatoNEON",
	103: "vfpMaxParEnteroVector",
	104: "vfpMinParEnteroVector",
	105: "vfpExtraerVector",
	106: "vfpRaizCuadradaReciproca",
	107: "vfpReciprocaPaso",
	108: "vfpRestaEstrechaAltaVector",
	109: "vfpDesplazaRedondeadoInmediatoVector",
	110: "vfpDesplazaRedondeadoAcumulaVector",
	111: "vfpMultiplicaAcumulaLargaVector",
	112: "vfpDiferenciaAbsolutaAcumulaLargaVector",
	113: "vfpPruebaBitsVector",
	114: "vfpCvt64DeS32",
	115: "vfpSumaParEnteroVector",
	116: "vfpSumaParFloatVector",
	117: "vfpNmla64",
	118: "vfpNmls64",
	119: "vfpRedondearExacto",
	120: "vfpRedondearExacto64",
	121: "vfpTruncar",
	122: "vfpTruncar64",
}

// Describir resume una instrucción tal como está en memoria (orden de bytes
// del binario) con la suboperación concreta que ejecuta el intérprete.
func Describir(palabra uint32, thumb bool) string {
	if thumb {
		palabra = (palabra >> 16) | (palabra << 16)
	}
	dec := &Decodificador{Thumb: thumb}
	return DescribirInstruccion(dec.Decodificar(palabra))
}

// DescribirInstruccion resume una instrucción ya decodificada con los campos
// que el intérprete ejecuta. Sirve para leer instrucciones VFP cuyo texto el
// desensamblador todavía no reconoce: el nombre de la suboperación y los
// registros s/d implicados son los reales de la ejecución.
func DescribirInstruccion(in Instruccion) string {
	reg := func(s uint8) string { return fmt.Sprintf("s%d(d%d)", s, s/2) }
	if in.Operacion == OperacionVFP {
		nombre := "?"
		if int(in.Inmediato) < len(nombresVFPOp) {
			nombre = nombresVFPOp[in.Inmediato]
		}
		return fmt.Sprintf("VFP %s Rd=%s Rn=%s Rm=%s ancho=%d desp=%d",
			nombre, reg(in.Rd), reg(in.Rn), reg(in.Rm), in.Ancho, in.Desplazamiento)
	}
	return fmt.Sprintf("op=%d inm=0x%X Rd=%d Rn=%d Rm=%d", in.Operacion, in.Inmediato, in.Rd, in.Rn, in.Rm)
}
