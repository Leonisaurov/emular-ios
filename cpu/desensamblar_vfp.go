package cpu

import "fmt"

// desensamblarVFP da texto a las instrucciones VFP/NEON que el intérprete
// ejecuta pero cuyo mnemónico el formateador genérico no conoce. Recibe la
// palabra tal como la ve el decodificador: en Thumb la primera media palabra
// ocupa los 16 bits bajos (la palabra VFP escalar se reconstruye al estilo A32
// con la primera media palabra en los bits altos, igual que el decodificador).
func desensamblarVFP(palabra uint32, thumb bool) (string, bool) {
	if thumb {
		primera, segunda := uint16(palabra), uint16(palabra>>16)
		if texto, ok := neonThumbTexto(primera, segunda); ok {
			return texto, true
		}
		palabra = uint32(primera)<<16 | uint32(segunda)
	}
	switch (palabra >> 24) & 0xF {
	case 0xD:
		return vfpCargaStore(palabra)
	case 0xC:
		return vfpBloque(palabra)
	case 0xE:
		return vfpDatos(palabra)
	}
	return "", false
}

// vfpReg nombra un registro VFP: base es el campo de 4 bits (Vd/Vn/Vm) y
// extension el bit D/N/M que lo amplía. En simple el número es base*2+bit;
// en doble, base+bit*16.
func vfpReg(base uint32, extension uint32, doble bool) string {
	if doble {
		return fmt.Sprintf("d%d", base|extension<<4)
	}
	return fmt.Sprintf("s%d", base<<1|extension)
}

// vfpCargaStore formatea VLDR/VSTR escalares (simple y doble).
func vfpCargaStore(palabra uint32) (string, bool) {
	// [21:20] = 01 en VLDR y 00 en VSTR; bit 21 a 1 sería VLDM/VSTM.
	if (palabra>>21)&1 != 0 {
		return "", false
	}
	u := (palabra >> 23) & 1
	d := (palabra >> 22) & 1
	rn := (palabra >> 16) & 0xF
	vd := (palabra >> 12) & 0xF
	doble := (palabra>>8)&1 == 1
	imm := (palabra & 0xFF) * 4
	nombre := "vstr"
	if (palabra>>20)&1 == 1 {
		nombre = "vldr"
	}
	signo := "+"
	if u == 0 {
		signo = "-"
	}
	reg := vfpReg(vd, d, doble)
	return fmt.Sprintf("%s %s, [r%d, #%s0x%X]", nombre, reg, rn, signo, imm), true
}

// vfpBloque formatea VLDM/VSTM (incluye VPUSH/VPOP sobre sp).
func vfpBloque(palabra uint32) (string, bool) {
	p := (palabra >> 24) & 1
	u := (palabra >> 23) & 1
	d := (palabra >> 22) & 1
	w := (palabra >> 21) & 1
	l := (palabra >> 20) & 1
	rn := (palabra >> 16) & 0xF
	vd := (palabra >> 12) & 0xF
	doble := (palabra>>8)&1 == 1
	n := palabra & 0xFF
	if n == 0 {
		return "", false
	}
	nombre := "vstm"
	if l == 1 {
		nombre = "vldm"
	}
	if rn == 13 && p == 0 && u == 0 && w == 1 && l == 0 {
		nombre = "vpush"
	} else if rn == 13 && p == 1 && u == 1 && w == 1 && l == 1 {
		nombre = "vpop"
	} else {
		modo := ""
		switch {
		case p == 1 && u == 0 && w == 0:
			modo = "db"
		case p == 1 && u == 1 && w == 0:
			modo = "ia"
		case p == 0 && u == 0 && w == 1:
			modo = "da"
		case p == 0 && u == 1 && w == 1:
			modo = "ib"
		}
		nombre += modo
		if w == 1 {
			nombre += "!"
		}
	}
	primero := vfpReg(vd, d, doble)
	ultimo := vfpReg(vd+n-1, d, doble)
	if n == 1 {
		return fmt.Sprintf("%s {%s}, [r%d]", nombre, primero, rn), true
	}
	return fmt.Sprintf("%s {%s-%s}, [r%d]", nombre, primero, ultimo, rn), true
}

// vfpDatos formatea las operaciones de datos escalares que usa la app
// (aritmética, comparación, conversión y movimiento).
func vfpDatos(palabra uint32) (string, bool) {
	opc1 := (palabra >> 20) & 0xF
	vn := (palabra >> 16) & 0xF
	vd := (palabra >> 12) & 0xF
	vm := palabra & 0xF
	d := (palabra >> 22) & 1
	nbit := (palabra >> 7) & 1
	mb := (palabra >> 5) & 1
	doble := (palabra>>8)&1 == 1
	nib := (palabra >> 4) & 0xF
	sd := vfpReg(vd, d, doble)
	sn := vfpReg(vn, nbit, doble)
	sm := vfpReg(vm, mb, doble)
	pre := "f64"
	if !doble {
		pre = "f32"
	}
	binaria := func(nombre string) (string, bool) {
		return fmt.Sprintf("%s.%s %s, %s, %s", nombre, pre, sd, sn, sm), true
	}
	switch opc1 {
	case 0x0:
		// VMLA/VMLS/VNMLS/VNMLA: opc3 es bits [6:4]; el bit 7 es N del registro.
		switch nib & 0x7 {
		case 0:
			return binaria("vmla")
		case 4:
			return binaria("vmls")
		case 2:
			return binaria("vnmls")
		case 6:
			return binaria("vnmla")
		}
	case 0x2:
		switch nib & 0x7 {
		case 0:
			return binaria("vmul")
		case 4:
			return binaria("vnmul")
		}
	case 0x3:
		switch nib & 0x7 {
		case 0:
			return binaria("vadd")
		case 4:
			return binaria("vsub")
		}
	case 0x8:
		if nib&0x7 == 0 {
			return binaria("vdiv")
		}
	case 0xB:
		switch {
		case vn == 0 && nib == 0x4:
			return fmt.Sprintf("vmov.%s %s, %s", pre, sd, sm), true
		case vn == 1 && nib == 0x4:
			return fmt.Sprintf("vneg.%s %s, %s", pre, sd, sm), true
		case vn == 0 && nib == 0xC:
			return fmt.Sprintf("vabs.%s %s, %s", pre, sd, sm), true
		case vn == 1 && nib == 0xC:
			return fmt.Sprintf("vsqrt.%s %s, %s", pre, sd, sm), true
		case vn == 4 && nib == 0x4:
			return fmt.Sprintf("vcmp.%s %s, %s", pre, sd, sm), true
		case vn == 4 && nib == 0xC:
			return fmt.Sprintf("vcmpe.%s %s, %s", pre, sd, sm), true
		case vn == 5 && nib == 0x4:
			return fmt.Sprintf("vcmp.%s %s, #0", pre, sd), true
		case vn == 7 && nib == 0xC:
			return fmt.Sprintf("vcvt.f64.f32 d%d, %s", vd|d<<4, sm), true
		case vn == 7 && nib == 0x4:
			return fmt.Sprintf("vcvt.f32.f64 %s, d%d", sd, vm|mb<<4), true
		case vn == 8 && nib == 0x4:
			return fmt.Sprintf("vcvt.s32.f32 %s, %s", sd, sm), true
		case vn == 8 && nib == 0xC:
			return fmt.Sprintf("vcvt.f32.s32 %s, %s", sd, sm), true
		case vn == 0xD && nib == 0x4:
			return fmt.Sprintf("vcvt.f32.u32 %s, %s", sd, sm), true
		}
	}
	// Movimiento entre el banco central y el VFP (MCR/MRC de p10/p11).
	// Encoding (ARM ARM A7.7.213): Rt = bits[15:12] (Vd) y Sn = Vn:N
	// (bits[19:16] y bit 7). Antes se usaban Vm como Rt y Sd como Sn, y el
	// texto ("vmov r0, s2" para un real "vmov r1, s16") inducía a error.
	if opc1>>1 == 0 && nib == 0x1 {
		sn := vfpReg(vn, nbit, false)
		if (palabra>>20)&1 == 1 {
			return fmt.Sprintf("vmov r%d, %s", vd, sn), true
		}
		return fmt.Sprintf("vmov %s, r%d", sn, vd), true
	}
	return "", false
}

// neonThumbTexto formatea la aritmética NEON f32 de tres registros en Thumb:
// h1 = 1110 1111 … (vadd/vsub) o 1111 1111 … (vmul), h2 con opcode 0xD.
func neonThumbTexto(primera, segunda uint16) (string, bool) {
	if (segunda>>8)&0xF != 0xD {
		return "", false
	}
	sz := (uint32(primera) >> 4) & 3
	nombre := ""
	switch {
	case primera&0xFF00 == 0xEF00 && sz == 0:
		nombre = "vadd.f32"
	case primera&0xFF00 == 0xEF00 && sz == 2:
		nombre = "vsub.f32"
	case primera&0xFF00 == 0xFF00 && sz == 0:
		nombre = "vmul.f32"
	}
	if nombre == "" {
		return "", false
	}
	// Los índices son registros VF (el doble del registro d).
	vd := ((uint32(primera)>>6)&1)<<5 | uint32((segunda>>12)&0xF)*2
	vn := uint32(primera&0xF)*2 | ((uint32(segunda)>>7)&1)<<5
	vm := uint32(segunda&0xF)*2 | ((uint32(segunda)>>5)&1)<<5
	return fmt.Sprintf("%s d%d, d%d, d%d", nombre, vd/2, vn/2, vm/2), true
}
