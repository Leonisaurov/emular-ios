package cpu

import (
	"math"
	"testing"

	"nucleo/core"
)

// Secuencia extraída de `sio2StringScanf`: convertir un entero leído del
// token a float32, guardarlo y volver a convertirlo a entero para escribir
// el campo destino. Antes de modelar VFP estas instrucciones eran NOP y
// `fl(13)` dejaba `SIO2object.flags` a cero.
const (
	vfpMovS10R0  uint32 = 0xEE050A10 // VMOV s10, r0
	vfpCvtF32S32 uint32 = 0xEEB87AC5 // VCVT.F32.S32 s14, s10
	vfpStrS14R1  uint32 = 0xED817A00 // VSTR s14, [r1]
	vfpCvtS32F32 uint32 = 0xEEBD6AC7 // VCVT.S32.F32 s12, s14
	vfpStrS12R2  uint32 = 0xED826A00 // VSTR s12, [r2]
)

func TestVFPCvtMovStr(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{vfpMovS10R0, vfpCvtF32S32, vfpStrS14R1, vfpCvtS32F32, vfpStrS12R2}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Registros.R[0] = 13
	i.Registros.R[1] = 0x100
	i.Registros.R[2] = 0x104

	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if obtenido := memoria.Leer32(0x100); obtenido != 0x41500000 {
		t.Fatalf("float32 guardado = 0x%08X, esperado 0x41500000 (13.0)", obtenido)
	}
	if obtenido := memoria.Leer32(0x104); obtenido != 13 {
		t.Fatalf("entero guardado = %d, esperado 13", obtenido)
	}
}

// La misma secuencia en Thumb-2: los VSTR/VLDR de precisión simple llevan
// el prefijo 0xED y antes caían en el manejador genérico de coprocesador, que
// los ejecutaba como NOP. En el IPA eso dejaba `fl(13)` de los objetos sin
// escribir y ningún objeto recibía cuerpo rígido.
func TestVFPCvtMovStrThumb(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{vfpMovS10R0, vfpCvtF32S32, vfpStrS14R1, vfpCvtS32F32, vfpStrS12R2}
	for pos, palabra := range programa {
		// En Thumb-2 la primera media palabra es la mitad alta de la
		// codificación A32 equivalente.
		memoria.Escribir16(uint32(pos)*4, uint16(palabra>>16))
		memoria.Escribir16(uint32(pos)*4+2, uint16(palabra))
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Thumb = true
	i.Registros.R[0] = 13
	i.Registros.R[1] = 0x100
	i.Registros.R[2] = 0x104

	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if obtenido := memoria.Leer32(0x100); obtenido != 0x41500000 {
		t.Fatalf("float32 guardado = 0x%08X, esperado 0x41500000 (13.0)", obtenido)
	}
	if obtenido := memoria.Leer32(0x104); obtenido != 13 {
		t.Fatalf("entero guardado = %d, esperado 13", obtenido)
	}
}

// VABS.F32 lo usa btMatrix3x3::absolute() antes de calcular el AABB de una
// malla. Sin él la matriz con escala negativa dejaba min.x > max.x.
func TestVFPAbs(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{
		0xEEB07AC7, // VABS.F32 s14, s14
		0xED817A00, // VSTR s14, [r1]
	}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.VF[14] = math.Float32bits(-3.5)
	i.Registros.R[1] = 0x100
	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if obtenido := memoria.Leer32(0x100); obtenido != math.Float32bits(3.5) {
		t.Fatalf("VABS s14 = 0x%08X, esperado 0x%08X", obtenido, math.Float32bits(3.5))
	}
}

// VCMP.E.F32 sD,#0 lo usa btDbvtBroadphase::setAabb antes de negar
// condicionalmente los extremos del AABB. Sin el patrón VCMP.E, VNEGMI se
// ejecutaba con banderas obsoletas.
func TestVFPCmpCeroYNegMI(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{
		0xEEB57AC0, // VCMP.E.F32 s14, #0
		0xEEF1FA10, // VMRS apsr_nzcv, fpscr
		0x4EB17A47, // VNEGMI.F32 s14, s14
		0xED817A00, // VSTR s14, [r1]
	}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.VF[14] = math.Float32bits(-3.5)
	i.Registros.R[1] = 0x100
	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if obtenido := memoria.Leer32(0x100); obtenido != math.Float32bits(3.5) {
		t.Fatalf("VNEGMI s14 = 0x%08X, esperado 0x%08X", obtenido, math.Float32bits(3.5))
	}
}

// Los bytes de estado del broadphase se escriben con STRB de inmediato
// (0xE5C30099 y 0xE5C3209A). Si el offset se decodifica mal, el flag que
// habilita la búsqueda de nuevos pares queda a cero.
func TestSTRBInmediatoBroadphase(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{
		0xE5C30099, // STRB r0, [r3, #0x99]
		0xE5C3209A, // STRB r2, [r3, #0x9A]
	}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Registros.R[3] = 0x100
	i.Registros.R[0] = 1
	i.Registros.R[2] = 1
	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if b := memoria.Leer8(0x199); b != 1 {
		t.Fatalf("[+0x99] = %d, esperado 1", b)
	}
	if b := memoria.Leer8(0x19A); b != 1 {
		t.Fatalf("[+0x9A] = %d, esperado 1", b)
	}
}

// VCVT.U32.F64 sD,dM lo usa el código de colisión para índices y conteos.
func TestVFPCvtU32De64(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	memoria.Escribir32(0, 0xEEBC7BC7) // VCVT.U32.F64 s14, d7
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	bits := math.Float64bits(3.75)
	i.VF[14], i.VF[15] = uint32(bits), uint32(bits>>32)
	if err := i.Paso(); err != nil {
		t.Fatalf("Paso: %v", err)
	}
	if i.VF[14] != 3 {
		t.Fatalf("VCVT.U32.F64 = %d, esperado 3", i.VF[14])
	}
}

func TestVFPCmpVMRSYMovARM(t *testing.T) {
	// VCMP.F32 s10,#0 + VMRS APSR_nzcv,FPSCR debe reflejar Z en CPSR.
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{
		0xE3A00000, // MOV r0, #0
		0xEE050A10, // VMOV s10, r0
		0xEEB55A40, // VCMP.F32 s10, #0
		0xEEF1FA10, // VMRS apsr_nzcv, fpscr
		0x03A01001, // MOVEQ r1, #1
		0xEE151A10, // VMOV r1, s10
	}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if i.Registros.CPSR&FlagZ == 0 {
		t.Fatalf("VMRS no puso Z: CPSR=0x%X VFPS=0x%X", i.Registros.CPSR, i.VFPS)
	}
	comprobarRegistro(t, i.Registros, 1, 0)
}

func TestVFPInmediatosYDivision(t *testing.T) {
	// VMOV.F32 s12,#1.0 ; VMOV.F32 s14,#0.5 ; VDIV.F32 s14,s12,s14 → 2.0
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{
		0xEEB76A00, // VMOV.F32 s12, #1.0
		0xEEB67A00, // VMOV.F32 s14, #0.5
		0xEE867A07, // VDIV.F32 s14, s12, s14
	}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if obtenido := i.VF[12]; obtenido != 0x3F800000 {
		t.Fatalf("VMOV #1.0 = 0x%08X", obtenido)
	}
	if obtenido := i.VF[14]; obtenido != 0x40000000 {
		t.Fatalf("VDIV 1.0/0.5 = 0x%08X, esperado 0x40000000", obtenido)
	}
}

func TestVFPMovInmediatoYProducto(t *testing.T) {
	// VMOV.F32 s14, #10.0 y VMUL.F32 d6, d6, d7 (s12 *= s14).
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{
		0xEEB27A04, // VMOV.F32 s14, #10.0
		0xE3A00003, // MOV r0, #3
		0xEE060A10, // VMOV s12, r0
		0xEEB86AC6, // VCVT.F32.S32 s12, s12
		0xF3066D17, // VMUL.F32 d6, d6, d7
		0xED826A00, // VSTR s12, [r2]
	}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Registros.R[2] = 0x104
	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if obtenido := memoria.Leer32(0x104); obtenido != 0x41F00000 {
		t.Fatalf("producto = 0x%08X, esperado 0x41F00000 (30.0f)", obtenido)
	}
}

// La cámara del IPA convierte float32 a double antes de pow(); sin VCVT.F64.F32
// ni VMOV de pares el banco doble conservaba bits de la operación anterior.
func TestVFPCvtF64YMovPares(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{
		0xEC410B17, // VMOV d7, r0, r1 (previamente cargados con 2.5)
		0xEEB77BC7, // VCVT.F32.F64 s14, d7
		0xED827A00, // VSTR s14, [r2]
		0xE3A0000D, // MOV r0, #13
		0xEE050A10, // VMOV s10, r0
		0xEEB87AC5, // VCVT.F32.S32 s14, s10
		0xEEB76AC7, // VCVT.F64.F32 d6, s14
		0xEC532B16, // VMOV r2, r3, d6
	}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	bits25 := math.Float64bits(2.5)
	i.Registros.R[0], i.Registros.R[1] = uint32(bits25), uint32(bits25>>32)
	i.Registros.R[2] = 0x100
	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	esperado := math.Float64bits(13.0)
	if i.Registros.R[2] != uint32(esperado) || i.Registros.R[3] != uint32(esperado>>32) {
		t.Fatalf("double en r2/r3 = %08X %08X, esperado %08X %08X",
			i.Registros.R[2], i.Registros.R[3], uint32(esperado), uint32(esperado>>32))
	}
	if obtenido := memoria.Leer32(0x100); obtenido != math.Float32bits(2.5) {
		t.Fatalf("float32 guardado = 0x%08X, esperado 0x%08X (2.5)", obtenido, math.Float32bits(2.5))
	}
}

// VCMP.F32 sD,#0 debe comparar contra cero, no contra s0: de aquí depende
// que la app entre en la rama de render 3D y que acepte los objetos.
func TestVFPComparaCero(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x100, eventos)
	programa := []uint32{
		0xE3A00000, // MOV r0, #0
		0xEE050A10, // VMOV s10, r0
		0xEEB55A40, // VCMP.F32 s10, #0
		0xEEF1FA10, // VMRS apsr_nzcv, fpscr
		0x03A01001, // MOVEQ r1, #1
	}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if i.Registros.R[1] != 1 {
		t.Fatalf("r1 = %d, esperado 1 tras comparar s10 con cero", i.Registros.R[1])
	}
}

// Aritmética en doble y raíz de la normalización de planos del frustum.
func TestVFPAritmetica64YRaiz(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x200, eventos)
	programa := []uint32{
		0xEEB65B00, // VMOV.F64 d5, #0.5
		0xEEB77AC7, // VCVT.F64.F32 d7, s14
		0xEE277B05, // VMUL.F64 d7, d7, d5
		0xEEB76AC6, // VCVT.F64.F32 d6, s12
		0xEE067B05, // VMLA.F64 d7, d6, d5
		0xEEB76BC7, // VCVT.F32.F64 s12, d7
		0xE3A00004, // MOV r0, #4
		0xEE050A10, // VMOV s10, r0
		0xEEB87AC5, // VCVT.F32.S32 s14, s10
		0xEEB17AC7, // VSQRT.F32 s14, s14
		0xED817A00, // VSTR s14, [r1]
	}
	for pos, palabra := range programa {
		memoria.Escribir32(uint32(pos)*4, palabra)
	}
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.VF[14] = math.Float32bits(1.0 / 60.0)
	i.VF[12] = math.Float32bits(1.0 / 60.0)
	i.Registros.R[1] = 0x100
	for paso := 0; paso < len(programa); paso++ {
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso %d: %v", paso, err)
		}
	}
	if obtenido := math.Float32frombits(i.VF[12]); math.Abs(float64(obtenido-1.0/60.0)) > 1e-7 {
		t.Fatalf("s12 = %f, esperado %f", obtenido, 1.0/60.0)
	}
	esperado := float32(2.0)
	if obtenido := memoria.Leer32(0x100); obtenido != math.Float32bits(esperado) {
		t.Fatalf("raíz guardada = 0x%08X, esperado 0x%08X (%f)", obtenido, math.Float32bits(esperado), esperado)
	}
}
