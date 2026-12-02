package cpu

import (
	"testing"

	"nucleo/core"
)

// TestSMULLDivisionPorConstante fija smull como el compilador lo usa para
// dividir por constantes (smull + asr + sub). Si la mitad alta se queda con
// el valor de la baja, el cociente sale enorme y el índice apunta fuera.
func TestSMULLDivisionPorConstante(t *testing.T) {
	// smull r0, r3, r12, r3  (0xE0C3039C): ip=1, r3=0x55555556
	const palabra = 0xE0C3039C
	dec := (&Decodificador{}).Decodificar(palabra)
	if dec.Operacion != OperacionMULL || dec.Rd != 3 || dec.Ra != 0 ||
		dec.Rs != 3 || dec.Rm != 12 || dec.CampoCPSR&1 != 0 {
		t.Fatalf("decodificación = %+v", dec)
	}
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x100, eventos)
	mem.Escribir32(0, palabra)
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Registros.R[12] = 1
	i.Registros.R[3] = 0x55555556
	if err := i.Paso(); err != nil {
		t.Fatal(err)
	}
	if i.Registros.R[0] != 0x55555556 || i.Registros.R[3] != 0 {
		t.Fatalf("smull 1*0x55555556 = hi:lo 0x%08X:0x%08X, esperado 0:0x55555556",
			i.Registros.R[3], i.Registros.R[0])
	}
}

// TestSMULLNegativo comprueba que la multiplicación larga es con signo.
func TestSMULLNegativo(t *testing.T) {
	// smull r0, r1, r2, r3 con r2=-1, r3=2 -> -2 = 0xFFFFFFFF:0xFFFFFFFE
	const palabra = 0xE0C01392 // smull r1, r0, r2, r3
	dec := (&Decodificador{}).Decodificar(palabra)
	if dec.Operacion != OperacionMULL {
		t.Fatalf("decodificación = %+v", dec)
	}
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x100, eventos)
	mem.Escribir32(0, palabra)
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Registros.R[2] = 0xFFFFFFFF
	i.Registros.R[3] = 2
	if err := i.Paso(); err != nil {
		t.Fatal(err)
	}
	if dec.Ra != 1 || dec.Rd != 0 {
		t.Fatalf("registros = %+v, esperado hi=r0 lo=r1", dec)
	}
	if i.Registros.R[1] != 0xFFFFFFFE {
		t.Fatalf("lo = 0x%08X, esperado 0xFFFFFFFE", i.Registros.R[1])
	}
	if i.Registros.R[0] != 0xFFFFFFFF {
		t.Fatalf("hi = 0x%08X, esperado 0xFFFFFFFF", i.Registros.R[0])
	}
}

func TestMultiplicacionLargaThumb2(t *testing.T) {
	thumb := &Decodificador{Thumb: true}
	for _, caso := range []struct {
		nombre string
		word   uint32
		marca  uint8
	}{
		{"SMULL", 0x2303FB81, 0},
		{"UMULL", 0x2303FBA1, 1},
		{"SMLAL", 0x2303FBC1, 2},
		{"UMLAL", 0x2303FBE1, 3},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			dec := thumb.Decodificar(caso.word)
			if !dec.Valida || dec.Operacion != OperacionMULL || dec.Rd != 3 ||
				dec.Ra != 2 || dec.Rm != 1 || dec.Rs != 3 || dec.CampoCPSR != caso.marca {
				t.Fatalf("decodificación Thumb-2 = %+v", dec)
			}
		})
	}

	mem := core.NuevaMemoriaPlana(0x100, nil)
	mem.Escribir16(0, 0xFBA1) // UMULL r2, r3, r1, r3 (opcode real en _inflate)
	mem.Escribir16(2, 0x2303)
	i := NuevoInterpretador(&core.Registros{}, mem, nil)
	i.Thumb = true
	i.Registros.R[1] = 0xFFFFFFFF
	i.Registros.R[3] = 2
	if err := i.Paso(); err != nil {
		t.Fatalf("UMULL Thumb-2: %v", err)
	}
	if i.Registros.R[2] != 0xFFFFFFFE || i.Registros.R[3] != 1 {
		t.Fatalf("hi:lo = 0x%08X:0x%08X, esperado 0x00000001:0xFFFFFFFE",
			i.Registros.R[3], i.Registros.R[2])
	}
}

// TestVFPVldmiaWriteback fija vldmia r3!, {s12}: btBoxBoxDetector lo usa para
// copiar el punto de contacto. Sin la carga y el writeback el punto salía
// construido con el registro VFP anterior.
func TestVFPVldmiaWriteback(t *testing.T) {
	const palabra = 0xECB36A01 // vldmia r3!, {s12}
	dec := (&Decodificador{}).Decodificar(palabra)
	if dec.Operacion != OperacionVFP || dec.Inmediato != uint32(vfpCargarMultiple) ||
		dec.Rd != 12 || dec.Rn != 3 {
		t.Fatalf("decodificación = %+v", dec)
	}
	eventos := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(0x200, eventos)
	mem.Escribir32(0, palabra)
	mem.Escribir32(0x100, 0x40A00000) // 5.0
	i := NuevoInterpretador(&core.Registros{}, mem, eventos)
	i.Registros.R[3] = 0x100
	if err := i.Paso(); err != nil {
		t.Fatal(err)
	}
	if i.VF[12] != 0x40A00000 {
		t.Fatalf("s12 = 0x%08X, esperado 0x40A00000", i.VF[12])
	}
	if i.Registros.R[3] != 0x104 {
		t.Fatalf("r3 = 0x%X, esperado 0x104", i.Registros.R[3])
	}
}
