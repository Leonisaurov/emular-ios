package cpu

import (
	"fmt"
	"math"
)

// Suboperaciones VFP escalar modeladas. El juego completo de VFP es mucho
// mayor; éstas son las que el ejecutable usa en su propio parser de números
// (`sio2StringScanf`) y en el cálculo de matrices de cámara. Antes de añadirlas
// coprocesador se ejecutaba como NOP, de modo que `%d` dejaba flags a cero.
const (
	vfpMovInmediato = iota + 1
	vfpMovRegistro
	vfpSuma
	vfpProducto
	vfpAEntero
	vfpDeEntero
	vfpDeNatural
	vfpNegar
	vfpCargar
	vfpGuardar
	vfpComparaCero
	vfpVMRS
	vfpMovARM
)

// vFPInmediato expande el inmediato VFP. En el intervalo observado (bits de
// exponente cero) el valor es 8 + 0,5*imm4, que cubre 8.0, 10.0, 12.0, ...
func vFPInmediato(imm uint32) uint32 {
	return math.Float32bits(float32(8 + float64(imm&0xF)*0.5))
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

	// VMOV.F32 sD, #inmediato (bits[19:16]=2, bits[11:8]=A).
	if palabra&0x0FF00F00 == 0x0EB00A00 && (palabra>>16)&0xF == 2 {
		return nueva(vfpMovInmediato, uint8(((palabra>>12)&0xF)*2), 0, 0,
			0, uint32(int32(vFPInmediato(palabra&0xF))))
	}
	// VMOV rN, sD (bits[23:20]=1): copia los bits del registro VFP al ARM.
	if palabra&0x0FF00FF0 == 0x0E100A10 {
		return nueva(vfpMovARM, uint8(((palabra>>16)&0xF)*2), uint8((palabra>>12)&0xF), 0, 0, 0)
	}
	// VMOV.F32 sD, rN.
	if palabra&0x0FF00FF0 == 0x0E000A10 {
		return nueva(vfpMovRegistro, uint8(((palabra>>16)&0xF)*2), uint8((palabra>>12)&0xF), 0, 0, 0)
	}
	// VCMP.F32 sD, #0 y VMRS APSR_nzcv, FPSCR.
	if palabra&0x0FF00FF0 == 0x0EB00A40 && (palabra>>16)&0xF == 5 {
		return nueva(vfpComparaCero, uint8(((palabra>>12)&0xF)*2), 0, 0, 0, 0)
	}
	if palabra&0x0FFFFFFF == 0x0EF1FA10 {
		return nueva(vfpVMRS, 0, 0, 0, 0, 0)
	}
	// VADD.F32 dD, dN, dM y VMUL.F32 dD, dN, dM (espacio incondicional).
	if palabra&0x0FF00FF0 == 0x02000D00 {
		return nueva(vfpSuma, uint8(((palabra>>16)&0xF)*2), uint8(((palabra>>12)&0xF)*2),
			uint8((palabra&0xF)*2), 0, 0)
	}
	if palabra&0x0FF00FF0 == 0x03000D10 {
		return nueva(vfpProducto, uint8(((palabra>>16)&0xF)*2), uint8(((palabra>>12)&0xF)*2),
			uint8((palabra&0xF)*2), 0, 0)
	}
	// VCVT entre float32 y enteros firmados/naturales.
	if palabra&0x0FF00F00 == 0x0EB00A00 {
		switch (palabra >> 16) & 0xF {
		case 8:
			return nueva(vfpDeEntero, uint8(((palabra>>12)&0xF)*2), 0, uint8((palabra&0xF)*2), 0, 0)
		case 0xC:
			return nueva(vfpDeNatural, uint8(((palabra>>12)&0xF)*2), 0, uint8((palabra&0xF)*2), 0, 0)
		case 0xD:
			return nueva(vfpAEntero, uint8(((palabra>>12)&0xF)*2), 0, uint8((palabra&0xF)*2), 0, 0)
		}
	}
	// VNEG.F32 sD, sM (puede llevar condición NE, EQ, ...).
	if palabra&0x0FF00F00 == 0x0EB00A00 && (palabra>>16)&0xF == 0xB {
		return nueva(vfpNegar, uint8(((palabra>>12)&0xF)*2), 0, uint8((palabra&0xF)*2), 0, 0)
	}
	// VLDR/VSTR sD, [rN, #off] (U en bit23, carga en bit20).
	if palabra&0x0FE00F00 == 0x0D800A00 {
		desplazamiento := int32(palabra&0xFF) * 4
		if palabra&(1<<23) == 0 {
			desplazamiento = -desplazamiento
		}
		op := vfpGuardar
		if palabra&(1<<20) != 0 {
			op = vfpCargar
		}
		return nueva(op, uint8(((palabra>>12)&0xF)*2), uint8((palabra>>16)&0xF), 0, 0, uint32(desplazamiento))
	}
	return Instruccion{}, false
}

func (i *Interpretador) ejecutarVFP(instr Instruccion, pcOperando uint32) {
	sd := instr.Rd
	valor := func(reg uint8) float32 { return math.Float32frombits(i.VF[reg]) }
	guardar := func(reg uint8, v float32) { i.VF[reg] = math.Float32bits(v) }

	switch instr.Inmediato {
	case vfpMovInmediato:
		guardar(sd, math.Float32frombits(uint32(instr.Desplazamiento)))
	case vfpMovRegistro:
		i.VF[sd] = i.Registros.R[instr.Rn]
	case vfpSuma, vfpProducto:
		a, b := valor(instr.Rn), valor(instr.Rm)
		if instr.Inmediato == vfpSuma {
			guardar(sd, a+b)
		} else {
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
	case vfpNegar:
		guardar(sd, -valor(instr.Rm))
	case vfpComparaCero:
		v := valor(sd)
		i.VFPS &^= FlagN | FlagZ
		switch {
		case v == 0:
			i.VFPS |= FlagZ
		case v < 0:
			i.VFPS |= FlagN
		}
	case vfpVMRS:
		i.Registros.CPSR &^= FlagN | FlagZ
		i.Registros.CPSR |= i.VFPS & (FlagN | FlagZ)
	case vfpMovARM:
		i.Registros.R[instr.Rn] = i.VF[sd]
	case vfpCargar, vfpGuardar:
		base := i.Registros.R[instr.Rn]
		if instr.Rn == 15 {
			base = pcOperando &^ 3
		}
		dir := uint32(int32(base) + instr.Desplazamiento)
		if err := i.comprobarRango(dir, 4, "vfp-memoria"); err != nil {
			return
		}
		if instr.Inmediato == vfpCargar {
			i.VF[sd] = i.Memoria.Leer32(dir)
		} else {
			i.Memoria.Escribir32(dir, i.VF[sd])
		}
	default:
		i.emitir("cpu", fmt.Sprintf("VFP suboperación desconocida %d", instr.Inmediato))
	}
}
