package cpu

import (
	"testing"

	"nucleo/core"
)

func TestThumb2BLXInmediatoNoEsMovSP(t *testing.T) {
	// Palabra real de btDiscreteDynamicsWorld::internalSingleStepSimulation
	// en 0x20DC8: `blx 0x709A8`, que cambia a A32. Antes se decodificaba como
	// `mov sp,#0x7700000` porque MOV.W no exigía bit 15 = 0.
	dec := (&Decodificador{Thumb: true}).Decodificar(0xEDEEF04F)
	if !dec.Valida || dec.Operacion != OperacionBLX || !dec.DestinoARM ||
		dec.Desplazamiento != 0x4FBDC {
		t.Fatalf("blx 0x709A8 decodificado como %+v", dec)
	}
	if destino := uint32(int32((0x20DC8+4)&^uint32(3)) + dec.Desplazamiento); destino != 0x709A8 {
		t.Fatalf("destino = 0x%X, esperado 0x709A8", destino)
	}

	memoria := core.NuevaMemoriaPlana(0x71000, nil)
	memoria.Escribir16(0x20DC8, 0xF04F)
	memoria.Escribir16(0x20DCA, 0xEDEE)
	memoria.Escribir32(0x709A8, 0xE1A00000) // NOP A32
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[15] = 0x20DC8
	i.Registros.R[14] = 0xFFFFFFF1
	i.Registros.R[13] = 0x70000
	if err := i.Paso(); err != nil {
		t.Fatalf("blx: %v", err)
	}
	if i.Thumb || i.Registros.R[15] != 0x709A8 {
		t.Fatalf("tras blx: thumb=%v pc=0x%X, esperado A32 en 0x709A8", i.Thumb, i.Registros.R[15])
	}
	if i.Registros.R[14] != 0x20DCD {
		t.Fatalf("lr = 0x%X, esperado 0x20DCD", i.Registros.R[14])
	}
	if i.Registros.R[13] != 0x70000 {
		t.Fatalf("blx modificó SP: 0x%X", i.Registros.R[13])
	}
	if err := i.Paso(); err != nil {
		t.Fatalf("nop A32: %v", err)
	}
	if i.Registros.R[15] != 0x709AC {
		t.Fatalf("pc tras nop = 0x%X", i.Registros.R[15])
	}
}

// `ldr.w lr,[r3,r1,lsl#2]` de btAlignedObjectArray::swap: el segundo
// semiword empieza por E porque Rt=lr. Una regla de coprocesador lo
// interceptaba y dejaba LR con la dirección de retorno, de modo que el swap
// guardaba un PC en el array y el ordenamiento de manifolds leía código.
func TestThumb2LDRRegistroEnLR(t *testing.T) {
	dec := (&Decodificador{Thumb: true}).Decodificar(0xE021F853)
	if !dec.Valida || dec.Operacion != OperacionLDR || dec.Rd != 14 ||
		dec.Rn != 3 || dec.Rm != 1 || !dec.OffsetRegistro {
		t.Fatalf("ldr.w lr,[r3,r1,lsl#2] = %+v", dec)
	}
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	memoria.Escribir16(0, 0xF853)
	memoria.Escribir16(2, 0xE021)
	memoria.Escribir32(0x204, 0x142640)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[3] = 0x200
	i.Registros.R[1] = 1
	i.Registros.R[14] = 0x32585
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if i.Registros.R[14] != 0x142640 {
		t.Fatalf("lr = 0x%X, esperado 0x142640", i.Registros.R[14])
	}
}

func TestThumb2STMDBConWriteback(t *testing.T) {
	// `stmdb r2!, {r4, r5}` de btUnionFind::allocate.
	dec := (&Decodificador{Thumb: true}).Decodificar(0x0030E922)
	if !dec.Valida || dec.Operacion != OperacionSTM || dec.Rn != 2 ||
		dec.RLista != 0x30 || !dec.EscribirBase || !dec.Decrementar {
		t.Fatalf("stmdb r2!,{r4,r5} = %+v", dec)
	}
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	memoria.Escribir16(0, 0xE922)
	memoria.Escribir16(2, 0x0030)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Thumb = true
	i.Registros.R[2] = 0x100
	i.Registros.R[4] = 0xAAAAAAAA
	i.Registros.R[5] = 0xBBBBBBBB
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if memoria.Leer32(0xF8) != 0xAAAAAAAA || memoria.Leer32(0xFC) != 0xBBBBBBBB {
		t.Fatalf("guardado: 0xF8=0x%X 0xFC=0x%X", memoria.Leer32(0xF8), memoria.Leer32(0xFC))
	}
	if i.Registros.R[2] != 0xF8 {
		t.Fatalf("r2 = 0x%X, esperado 0xF8", i.Registros.R[2])
	}
}
