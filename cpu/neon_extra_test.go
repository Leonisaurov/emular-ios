package cpu

import (
	"math"
	"testing"

	"nucleo/core"
)

// ejecutarPalabra ejecuta una instrucción ARM ya decodificada sobre un banco
// VFP inicial (índice s -> bits).
func ejecutarPalabra(t *testing.T, palabra uint32, vf map[uint8]uint32) *Interpretador {
	t.Helper()
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x10, eventos)
	memoria.Escribir32(0, palabra)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	for reg, bits := range vf {
		i.VF[reg] = bits
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("0x%08X: %v", palabra, err)
	}
	return i
}

// TestNEONA32VpMaxU8 cubre las formas sin signo: la máscara anterior incluía
// el bit U y sólo casaba vpmax/vpmin con signo.
func TestNEONA32VpMaxU8(t *testing.T) {
	dec := (&Decodificador{}).Decodificar(0xF3010A02) // vpmax.u8 d0,d1,d2
	if !dec.Valida || int(dec.Inmediato) != vfpMaxParEnteroVector || dec.ConSigno {
		t.Fatalf("vpmax.u8: op=%d conSigno=%v válida=%v", dec.Inmediato, dec.ConSigno, dec.Valida)
	}
	if dec := (&Decodificador{}).Decodificar(0xF2010A02); !dec.ConSigno { // vpmax.s8
		t.Fatalf("vpmax.s8: conSigno=%v, esperado true", dec.ConSigno)
	}
	if dec := (&Decodificador{}).Decodificar(0xF3010A12); int(dec.Inmediato) != vfpMinParEnteroVector { // vpmin.u8
		t.Fatalf("vpmin.u8: op=%d, esperado %d", dec.Inmediato, vfpMinParEnteroVector)
	}

	// d1 = {0x80, 0x7F, ...}: como u8 el máximo es 0x80; como s8, 0x7F
	// (0x80 = -128).
	vf := map[uint8]uint32{2: 0x00007F80}
	if i := ejecutarPalabra(t, 0xF3010A02, vf); i.VF[0]&0xFF != 0x80 {
		t.Fatalf("vpmax.u8 = 0x%X, esperado 0x80", i.VF[0]&0xFF)
	}
	if i := ejecutarPalabra(t, 0xF2010A02, vf); i.VF[0]&0xFF != 0x7F {
		t.Fatalf("vpmax.s8 = 0x%X, esperado 0x7F", i.VF[0]&0xFF)
	}
	if i := ejecutarPalabra(t, 0xF3010A12, vf); i.VF[0]&0xFF != 0x7F {
		t.Fatalf("vpmin.u8 = 0x%X, esperado 0x7F", i.VF[0]&0xFF)
	}
	if i := ejecutarPalabra(t, 0xF2010A12, vf); i.VF[0]&0xFF != 0x80 {
		t.Fatalf("vpmin.s8 = 0x%X, esperado 0x80", i.VF[0]&0xFF)
	}
}

// TestVFPMulNegado cubre VNMUL.F32/F64 (capstone: 0xEE210A42 y 0xEE210B42).
func TestVFPMulNegado(t *testing.T) {
	if i := ejecutarPalabra(t, 0xEE210A42, map[uint8]uint32{
		2: math.Float32bits(2.5), 4: math.Float32bits(4),
	}); math.Float32frombits(i.VF[0]) != -10 {
		t.Fatalf("vnmul.f32 = %v, esperado -10", math.Float32frombits(i.VF[0]))
	}
	d := func(v float64) (uint32, uint32) {
		b := math.Float64bits(v)
		return uint32(b), uint32(b >> 32)
	}
	lo1, hi1 := d(1.5)
	lo2, hi2 := d(2)
	i := ejecutarPalabra(t, 0xEE210B42, map[uint8]uint32{2: lo1, 3: hi1, 4: lo2, 5: hi2})
	got := math.Float64frombits(uint64(i.VF[0]) | uint64(i.VF[1])<<32)
	if got != -3 {
		t.Fatalf("vnmul.f64 = %v, esperado -3", got)
	}
}

// TestNEONA32Vext cubre VEXT: 0xF2B21203 es vext.16 d1,d2,d3,#1 (2 bytes) y
// 0xF2B00140 es vext.8 q0,q0,q0,#1.
func TestNEONA32Vext(t *testing.T) {
	dec := (&Decodificador{}).Decodificar(0xF2B21203)
	if !dec.Valida || int(dec.Inmediato) != vfpExtraerVector || dec.Desplazamiento != 2 || dec.Rd != 2 || dec.Rn != 4 || dec.Rm != 6 {
		t.Fatalf("vext: op=%d inm=%d rd=%d rn=%d rm=%d válida=%v", dec.Inmediato, dec.Desplazamiento, dec.Rd, dec.Rn, dec.Rm, dec.Valida)
	}
	if dec := (&Decodificador{}).Decodificar(0xF2B00140); !dec.Cuatro {
		t.Fatalf("vext con Q=1: Cuatro=%v", dec.Cuatro)
	}

	// Thumb: h1=0xEFB4, h2=0x0007 es vext.32 d0,d4,d7,#0 y h1=0xEFFA,
	// h2=0x8AE8 es vext.16 q12,q13,q12,#5. Decodificar recibe h2<<16|h1.
	dec = (&Decodificador{Thumb: true}).Decodificar(0x0007EFB4)
	if !dec.Valida || int(dec.Inmediato) != vfpExtraerVector || dec.Rd != 0 || dec.Rn != 8 ||
		dec.Rm != 14 || dec.Desplazamiento != 0 || dec.Cuatro {
		t.Fatalf("vext Thumb: op=%d rd=%d rn=%d rm=%d inm=%d q=%v válida=%v",
			dec.Inmediato, dec.Rd, dec.Rn, dec.Rm, dec.Desplazamiento, dec.Cuatro, dec.Valida)
	}
	dec = (&Decodificador{Thumb: true}).Decodificar(0x8AE8EFFA)
	if int(dec.Inmediato) != vfpExtraerVector || dec.Rd != 48 || dec.Rn != 52 ||
		dec.Rm != 48 || dec.Desplazamiento != 10 || !dec.Cuatro {
		t.Fatalf("vext Thumb Q: op=%d rd=%d rn=%d rm=%d inm=%d q=%v",
			dec.Inmediato, dec.Rd, dec.Rn, dec.Rm, dec.Desplazamiento, dec.Cuatro)
	}

	// d2 = 01..08, d3 = 09..10; extraer desde el byte 2:
	// 03 04 05 06 | 07 08 09 0A.
	i := ejecutarPalabra(t, 0xF2B21203, map[uint8]uint32{
		4: 0x04030201, 5: 0x08070605, 6: 0x0C0B0A09, 7: 0x100F0E0D,
	})
	if i.VF[2] != 0x06050403 || i.VF[3] != 0x0A090807 {
		t.Fatalf("vext d1 = %08X %08X", i.VF[3], i.VF[2])
	}

	// Q=1: q0 = 00..0F; vext.8 q0,q0,q0,#1 deja 01..0F,00.
	i = ejecutarPalabra(t, 0xF2B00140, map[uint8]uint32{
		0: 0x03020100, 1: 0x07060504, 2: 0x0B0A0908, 3: 0x0F0E0D0C,
	})
	esperado := [4]uint32{0x04030201, 0x08070605, 0x0C0B0A09, 0x000F0E0D}
	for k, e := range esperado {
		if i.VF[k] != e {
			t.Fatalf("vext q0[%d] = 0x%08X, esperado 0x%08X", k, i.VF[k], e)
		}
	}
}
