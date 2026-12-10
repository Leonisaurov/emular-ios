package recompilador

import (
	"strings"
	"testing"

	"nucleo/core"
	"nucleo/cpu"
)

// compararEstado exige igualdad exacta de registros y CPSR entre la ruta IR y
// el intérprete (la referencia). El PC viaja en R[15].
func compararEstado(t *testing.T, nombre string, a, b *core.Registros) {
	t.Helper()
	for i := 0; i < 16; i++ {
		if a.R[i] != b.R[i] {
			t.Fatalf("%s: R[%d] IR=0x%08X intérprete=0x%08X", nombre, i, a.R[i], b.R[i])
		}
	}
	if a.CPSR != b.CPSR {
		t.Fatalf("%s: CPSR IR=0x%08X intérprete=0x%08X", nombre, a.CPSR, b.CPSR)
	}
}

// TestBloquesBucleA32Diferencial es el criterio de aceptación de DISENO-A1 §2:
// un bucle con rama condicional hacia adelante (BEQ salta un ADD) y hacia
// atrás (BNE), ejecutado por la IR y por el intérprete, debe llegar al mismo
// estado final: registros, PC y banderas.
func TestBloquesBucleA32Diferencial(t *testing.T) {
	programa := []uint32{
		0xE3A01005, // 0x00 MOV r1, #5
		0xE3A02000, // 0x04 MOV r2, #0
		0xE3510003, // 0x08 CMP r1, #3        <- cabecera del bucle
		0x0A000000, // 0x0C BEQ +0 (a 0x14)   <- bifurcación hacia adelante
		0xE0822001, // 0x10 ADD r2, r2, r1
		0xE2511001, // 0x14 SUBS r1, r1, #1
		0x1AFFFFFA, // 0x18 BNE a 0x08        <- bifurcación hacia atrás
		0xE12FFF1E, // 0x1C BX LR (LR = 0x1000 centinela)
	}
	memoria := core.NuevaMemoriaPlana(0x2000, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}

	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: false}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	for _, clave := range []ClaveBloque{
		{Dir: 0x00}, {Dir: 0x08}, {Dir: 0x10}, {Dir: 0x14}, {Dir: 0x1C},
	} {
		if _, ok := bloques[clave]; !ok {
			t.Fatalf("falta el bloque líder %s (hay %v)", clave, clavesDe(bloques))
		}
	}
	b0 := bloques[ClaveBloque{Dir: 0}]
	if b0.Termino != TerminoCaida || len(b0.Sucesores) != 1 || b0.Sucesores[0] != (ClaveBloque{Dir: 0x08}) {
		t.Fatalf("bloque en 0: término=%v sucesores=%v, esperado caída al líder 0x08", b0.Termino, b0.Sucesores)
	}
	b8 := bloques[ClaveBloque{Dir: 0x08}]
	if b8.Termino != TerminoRamaDirecta || len(b8.Sucesores) != 2 ||
		b8.Sucesores[0] != (ClaveBloque{Dir: 0x14}) || b8.Sucesores[1] != (ClaveBloque{Dir: 0x10}) {
		t.Fatalf("bloque en 0x08: término=%v sucesores=%v, esperado rama a 0x14 y caída a 0x10", b8.Termino, b8.Sucesores)
	}
	b10 := bloques[ClaveBloque{Dir: 0x10}]
	if b10.Termino != TerminoCaida || len(b10.Sucesores) != 1 || b10.Sucesores[0] != (ClaveBloque{Dir: 0x14}) {
		t.Fatalf("bloque en 0x10: término=%v sucesores=%v, esperado caída a 0x14", b10.Termino, b10.Sucesores)
	}
	res := Resumen(bloques)
	if res.Bloques != 5 || res.Instrucciones != 8 || res.NoSoportadas != 0 || res.Servicios != 0 {
		t.Fatalf("Resumen = %+v, esperado 5 bloques/8 instr/0 no soportadas", res)
	}

	// Ruta intérprete (referencia).
	regInterp := &core.Registros{}
	regInterp.R[14] = 0x1000
	interp := cpu.NuevoInterpretador(regInterp, memoria, nil)
	for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
		if pasos > 200 {
			t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", regInterp.R[15])
		}
		if err := interp.Paso(); err != nil {
			t.Fatalf("paso %d del intérprete: %v (PC=0x%X)", pasos, err, regInterp.R[15])
		}
	}

	// Ruta IR (prototipo).
	regIR := &core.Registros{}
	regIR.R[14] = 0x1000
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 10000)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || fr.Thumb {
		t.Fatalf("frontera IR = %+v, esperado sin-bloque en 0x1000 A32", fr)
	}
	compararEstado(t, "bucle A32", regIR, regInterp)
	// Valor semántico esperado: 5+4+(salta el 3)+2+1 = 12, r1=0, Z|C tras el último SUBS.
	if regIR.R[2] != 12 || regIR.R[1] != 0 {
		t.Fatalf("r2=0x%X r1=0x%X, esperado r2=12 r1=0", regIR.R[2], regIR.R[1])
	}
	if regIR.CPSR != cpu.FlagZ|cpu.FlagC {
		t.Fatalf("CPSR=0x%08X, esperado Z|C=0x%08X", regIR.CPSR, cpu.FlagZ|cpu.FlagC)
	}
}

// TestBloquesThumbITDiferencial cubre la fusión IT: el bloque Thumb no se
// parte entre el IT y su instrucción, y la condición se evalúa con las
// banderas del momento, igual que en el intérprete.
func TestBloquesThumbITDiferencial(t *testing.T) {
	for _, caso := range []struct {
		nombre string
		inmovs uint16
		espera uint32
	}{
		{"tomado", 0x2000, 7},    // movs r0,#0 (Z=1) -> moveq ejecuta
		{"no tomado", 0x2001, 1}, // movs r0,#1 (Z=0) -> moveq se salta
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			medias := []uint16{caso.inmovs, 0xBF08, 0x2007, 0x4770} // movs; it eq; moveq r0,#7; bx lr
			memoria := core.NuevaMemoriaPlana(0x200, nil)
			for i, m := range medias {
				memoria.Escribir16(uint32(i*2), m)
			}
			bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
			if err != nil {
				t.Fatalf("DescubrirBloques: %v", err)
			}
			blk, ok := bloques[ClaveBloque{Dir: 0, Thumb: true}]
			if !ok || len(blk.Instrs) != 3 {
				t.Fatalf("bloque Thumb único esperado con 3 IR (IT fusionado), hay %v", clavesDe(bloques))
			}
			if _, ok := bloques[ClaveBloque{Dir: 4, Thumb: true}]; ok {
				t.Fatal("no debe haber líder en mitad del bloque IT (0x4)")
			}

			regInterp := &core.Registros{}
			regInterp.R[14] = 0x1001 // centinela Thumb 0x1000
			interp := cpu.NuevoInterpretador(regInterp, memoria, nil)
			interp.Thumb = true
			for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
				if pasos > 20 {
					t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", regInterp.R[15])
				}
				if err := interp.Paso(); err != nil {
					t.Fatalf("paso %d: %v (PC=0x%X)", pasos, err, regInterp.R[15])
				}
			}

			regIR := &core.Registros{}
			regIR.R[14] = 0x1001
			fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 1000)
			if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || !fr.Thumb {
				t.Fatalf("frontera IR = %+v, esperado sin-bloque Thumb en 0x1000", fr)
			}
			compararEstado(t, "thumb IT "+caso.nombre, regIR, regInterp)
			if regIR.R[0] != caso.espera {
				t.Fatalf("r0=0x%X, esperado 0x%X", regIR.R[0], caso.espera)
			}
		})
	}
}

// TestBloquesFronteraSVC fija el fallback preciso en SVC: la IR para antes
// de ejecutar el SVC, con el PC en el SVC y el estado previo aplicado, lista
// para que la ruta HLE lo atienda.
func TestBloquesFronteraSVC(t *testing.T) {
	programa := []uint32{0xE3A00001, 0xEF000005, 0xE3A00002, 0xE12FFF1E} // mov r0,#1; svc #5; mov r0,#2; bx lr
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	blk := bloques[ClaveBloque{Dir: 0}]
	if blk.Termino != TerminoSVC || blk.Servicio != 5 {
		t.Fatalf("bloque: término=%v servicio=%d, esperado svc#5", blk.Termino, blk.Servicio)
	}

	regIR := &core.Registros{}
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraSVC || fr.PC != 4 || fr.Servicio != 5 || regIR.R[0] != 1 || regIR.R[15] != 4 {
		t.Fatalf("frontera IR = %+v r0=0x%X r15=0x%X, esperado SVC en 4 con r0=1", fr, regIR.R[0], regIR.R[15])
	}

	regInterp := &core.Registros{}
	interp := cpu.NuevoInterpretador(regInterp, memoria, nil)
	if err := interp.Paso(); err != nil { // solo el MOV: la IR paró en el SVC igual que aquí
		t.Fatalf("paso intérprete: %v", err)
	}
	compararEstado(t, "frontera SVC (tras MOV)", regIR, regInterp)
	if err := interp.Paso(); err != nil { // el SVC sí avanza el PC en el intérprete
		t.Fatalf("paso SVC intérprete: %v", err)
	}
	if regInterp.R[15] != 8 {
		t.Fatalf("tras SVC el intérprete dejó PC=0x%X, esperado 8", regInterp.R[15])
	}
}

// TestBloquesFallbackNoSoportada: una operación fuera del subconjunto IR
// (SBC; LDR/MUL ya son soportados) se descubre pero no se ejecuta:
// parada exacta en su PC.
func TestBloquesFallbackNoSoportada(t *testing.T) {
	programa := []uint32{0xE3A00C01, 0xE0C01000, 0xE12FFF1E} // mov r0,#0x100; sbc r1,r0,r0; bx lr
	memoria := core.NuevaMemoriaPlana(0x200, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	if got := Resumen(bloques).NoSoportadas; got != 1 {
		t.Fatalf("NoSoportadas = %d, esperado 1 (el SBC)", got)
	}
	regIR := &core.Registros{}
	regIR.R[1] = 0xEE
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraNoSoportada || fr.PC != 4 || regIR.R[1] != 0xEE || regIR.R[15] != 4 {
		t.Fatalf("frontera IR = %+v r1=0x%X, esperado parada en el SBC (4) sin tocar r1", fr, regIR.R[1])
	}
	regInterp := &core.Registros{}
	regInterp.R[1] = 0xEE
	interp := cpu.NuevoInterpretador(regInterp, memoria, nil)
	if err := interp.Paso(); err != nil {
		t.Fatalf("paso intérprete: %v", err)
	}
	compararEstado(t, "fallback SBC (tras MOV)", regIR, regInterp)
}

// TestBloquesInterworkingBLX: un BLX inmediato Thumb→ARM descubierto desde
// código Thumb debe crear el bloque destino en modo A32 y el de caída en
// Thumb (mismo vector que cpu/thumb_blx_test.go, palabra 0xEDEEF04F).
func TestBloquesInterworkingBLX(t *testing.T) {
	memoria := core.NuevaMemoriaPlana(0x71000, nil)
	memoria.Escribir16(0x20DC8, 0xF04F)
	memoria.Escribir16(0x20DCA, 0xEDEE)
	memoria.Escribir16(0x20DCC, 0x4770) // caída: bx lr
	memoria.Escribir32(0x709A8, 0xE1A00000)
	memoria.Escribir32(0x709AC, 0xE12FFF1E)

	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0x20DC8, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	origen := bloques[ClaveBloque{Dir: 0x20DC8, Thumb: true}]
	if origen == nil || origen.Termino != TerminoRamaDirecta || len(origen.Sucesores) != 2 {
		t.Fatalf("bloque origen = %+v", origen)
	}
	if origen.Sucesores[0] != (ClaveBloque{Dir: 0x709A8, Thumb: false}) {
		t.Fatalf("sucesor destino = %v, esperado thumb=false en 0x709A8 (interworking a ARM)", origen.Sucesores[0])
	}
	if origen.Sucesores[1] != (ClaveBloque{Dir: 0x20DCC, Thumb: true}) {
		t.Fatalf("sucesor caída = %v, esperado Thumb en 0x20DCC", origen.Sucesores[1])
	}
	if bloques[ClaveBloque{Dir: 0x709A8, Thumb: false}] == nil {
		t.Fatal("falta el bloque destino A32 en 0x709A8")
	}
}

// TestBloquesDestinoDentroDeIT: una rama hacia la mitad de una secuencia IT
// no es recompilable (perdería el ITSTATE): el descubrimiento debe fallar.
func TestBloquesDestinoDentroDeIT(t *testing.T) {
	medias := []uint16{
		0x2000, // 0x0 movs r0,#0
		0xBF08, // 0x2 it eq
		0x2001, // 0x4 moveq r0,#1  <- destino de la rama de 0x6
		0xD0FD, // 0x6 beq -6 (a 0x4)
		0x4770, // 0x8 bx lr
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, m := range medias {
		memoria.Escribir16(uint32(i*2), m)
	}
	_, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err == nil || !strings.Contains(err.Error(), "bloque IT") {
		t.Fatalf("err = %v, esperado error de destino dentro de bloque IT", err)
	}
}

// TestBloquesSVCMitadDeIT es la regresión F1 de la crítica modo B: un SVC
// en mitad de una secuencia IT (no es su última instrucción) no puede ser
// frontera de bloque, porque la caída perdería el ITSTATE y la siguiente
// instrucción se ejecutaría sin condición (r0=7 en vez de r0=1). La vía
// elegida: error duro de descubrimiento (fallback íntegro al intérprete) y
// ningún bloque ejecutable.
func TestBloquesSVCMitadDeIT(t *testing.T) {
	medias := []uint16{
		0x2001, // movs r0,#1 (Z=0)
		0xBF04, // IT EQ (2 instrucciones)
		0xDF05, // svc #5   <- en mitad del IT
		0x2007, // moveq r0,#7
		0x4770, // bx lr
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, m := range medias {
		memoria.Escribir16(uint32(i*2), m)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err == nil || !strings.Contains(err.Error(), "SVC en mitad de bloque IT") {
		t.Fatalf("err = %v, esperado error duro por SVC en mitad de IT", err)
	}
	if bloques != nil {
		t.Fatalf("con error de descubrimiento no debe haber bloques ejecutables, hay %d", len(bloques))
	}
	// Referencia: el intérprete deja r0=1 (svc y moveq saltados por IT EQ, Z=0).
	regInterp := &core.Registros{}
	regInterp.R[14] = 0x1001
	interp := cpu.NuevoInterpretador(regInterp, memoria, nil)
	interp.Thumb = true
	for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
		if pasos > 20 {
			t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", regInterp.R[15])
		}
		if err := interp.Paso(); err != nil {
			t.Fatalf("paso %d: %v (PC=0x%X)", pasos, err, regInterp.R[15])
		}
	}
	if regInterp.R[0] != 1 {
		t.Fatalf("referencia del intérprete: r0=0x%X, esperado 1 (sin ejecutar el MOV)", regInterp.R[0])
	}
}

// TestBloquesMaxInstrsPorBloque es la regresión F2: un sled de NOPs sin
// terminador cercano no debe recorrerse entero; el límite por bloque
// devuelve error y el mismo sled con límite suficiente sí descubre.
func TestBloquesMaxInstrsPorBloque(t *testing.T) {
	const nops = 200
	memoria := core.NuevaMemoriaPlana((nops+1)*4, nil)
	for i := 0; i < nops; i++ {
		memoria.Escribir32(uint32(i)*4, 0xE1A00000) // mov r0,r0 (NOP)
	}
	memoria.Escribir32(nops*4, 0xE12FFF1E) // bx lr

	if _, err := DescubrirBloquesConLimites(memoria, ClaveBloque{Dir: 0}, 4096, 64); err == nil ||
		!strings.Contains(err.Error(), "maxInstrsPorBloque=64") {
		t.Fatalf("err = %v, esperado error al exceder maxInstrsPorBloque=64 en el sled", err)
	}
	bloques, err := DescubrirBloquesConLimites(memoria, ClaveBloque{Dir: 0}, 4096, 4096)
	if err != nil {
		t.Fatalf("con límite suficiente: %v", err)
	}
	if got := len(bloques[ClaveBloque{Dir: 0}].Instrs); got != nops+1 {
		t.Fatalf("instrucciones del bloque sled = %d, esperado %d", got, nops+1)
	}
}

// TestBloquesBLXThumbARMadoDiferencial es la regresión F3 (parte BLX): el
// BLX inmediato Thumb→ARM se EJECUTA por la IR, el callee A32 retorna con
// BX LR y el estado completo (incluido LR) coincide con el intérprete.
func TestBloquesBLXThumbARMadoDiferencial(t *testing.T) {
	memoria := core.NuevaMemoriaPlana(0x71000, nil)
	memoria.Escribir16(0x20DC8, 0xF04F)
	memoria.Escribir16(0x20DCA, 0xEDEE)     // blx 0x709A8 (Thumb->ARM)
	memoria.Escribir16(0x20DCC, 0x4770)     // caída: bx lr
	memoria.Escribir32(0x709A8, 0xE2800002) // add r0, r0, #2
	memoria.Escribir32(0x709AC, 0xE12FFF1E) // bx lr

	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0x20DC8, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}

	regInterp := &core.Registros{}
	regInterp.R[15], regInterp.R[0] = 0x20DC8, 5
	interp := cpu.NuevoInterpretador(regInterp, memoria, nil)
	interp.Thumb = true
	for paso := 0; paso < 3; paso++ { // BLX, ADD, BX LR
		if err := interp.Paso(); err != nil {
			t.Fatalf("paso %d del intérprete: %v (PC=0x%X thumb=%v)", paso, err, regInterp.R[15], interp.Thumb)
		}
	}
	if !interp.Thumb || regInterp.R[15] != 0x20DCC || regInterp.R[14] != 0x20DCD || regInterp.R[0] != 7 {
		t.Fatalf("intérprete: thumb=%v PC=0x%X LR=0x%X r0=0x%X, esperado Thumb en 0x20DCC LR=0x20DCD r0=7",
			interp.Thumb, regInterp.R[15], regInterp.R[14], regInterp.R[0])
	}

	regIR := &core.Registros{}
	regIR.R[15], regIR.R[0] = 0x20DC8, 5
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0x20DC8, Thumb: true}, 3)
	if fr.Motivo != FronteraLimite || fr.PC != 0x20DCC || !fr.Thumb || fr.Instrucciones != 3 {
		t.Fatalf("frontera IR = %+v, esperado límite en 0x20DCC Thumb tras 3 instrucciones", fr)
	}
	compararEstado(t, "BLX Thumb->ARM con retorno", regIR, regInterp)
}

// TestBloquesCMPOverflowV es la regresión F3 (parte V): CMP 0x80000000,#1
// desborda en coma con signo (0x7FFFFFFF) y debe dejar V=1 en ambas rutas.
func TestBloquesCMPOverflowV(t *testing.T) {
	programa := []uint32{0xE3500001, 0xE12FFF1E} // cmp r0,#1; bx lr
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}

	regInterp := &core.Registros{}
	regInterp.R[0], regInterp.R[14] = 0x80000000, 0x1000
	interp := cpu.NuevoInterpretador(regInterp, memoria, nil)
	for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
		if pasos > 10 {
			t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", regInterp.R[15])
		}
		if err := interp.Paso(); err != nil {
			t.Fatalf("paso %d: %v", pasos, err)
		}
	}

	regIR := &core.Registros{}
	regIR.R[0], regIR.R[14] = 0x80000000, 0x1000
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
		t.Fatalf("frontera IR = %+v, esperado sin-bloque en 0x1000", fr)
	}
	compararEstado(t, "CMP overflow", regIR, regInterp)
	if regIR.CPSR&cpu.FlagV == 0 {
		t.Fatalf("CPSR=0x%08X, esperado V=1 tras CMP 0x80000000,#1", regIR.CPSR)
	}
	if regIR.CPSR != cpu.FlagV|cpu.FlagC {
		t.Fatalf("CPSR=0x%08X, esperado exactamente V|C=0x%08X", regIR.CPSR, cpu.FlagV|cpu.FlagC)
	}
}

// TestBloquesSVUltimaITDiferencial es la condición (1) de A2, antes de
// cualquier enchufado: un SVC como ÚLTIMA (y única) instrucción de un IT es
// frontera válida. Con condición verdadera la IR para en el SVC (frontera
// exacta) y el intérprete avanza tras atenderlo; con condición falsa ambos
// se saltan el SVC y siguen por la caída, con el mismo estado final.
func TestBloquesSVUltimaITDiferencial(t *testing.T) {
	for _, caso := range []struct {
		nombre  string
		movs    uint16 // movs r0,#imm: fija Z
		espera  uint32 // r0 final en la ruta que ejecuta el BX LR
		cumplir bool   // IT EQ se cumple (Z=1)
	}{
		{"condicion verdadera", 0x2000, 0, true},
		{"condicion falsa", 0x2001, 1, false},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			medias := []uint16{caso.movs, 0xBF08, 0xDF05, 0x4770} // movs; it eq; svc #5 (última IT); bx lr
			memoria := core.NuevaMemoriaPlana(0x100, nil)
			for i, m := range medias {
				memoria.Escribir16(uint32(i*2), m)
			}
			bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
			if err != nil {
				t.Fatalf("DescubrirBloques: %v", err)
			}
			blk, ok := bloques[ClaveBloque{Dir: 0, Thumb: true}]
			if !ok || blk.Termino != TerminoSVC || blk.Servicio != 5 {
				t.Fatalf("bloque = %+v, esperado terminador SVC#5 en el bloque inicial", blk)
			}

			nuevoInterp := func() (*cpu.Interpretador, *core.Registros) {
				reg := &core.Registros{}
				reg.R[14] = 0x1001
				it := cpu.NuevoInterpretador(reg, memoria, nil)
				it.Thumb = true
				return it, reg
			}
			paso := func(it *cpu.Interpretador, reg *core.Registros, n int) {
				t.Helper()
				for k := 0; k < n; k++ {
					if err := it.Paso(); err != nil {
						t.Fatalf("paso intérprete %d tras %d: %v (PC=0x%X)", k, n, err, reg.R[15])
					}
				}
			}

			regIR := &core.Registros{}
			regIR.R[14] = 0x1001
			fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
			if caso.cumplir {
				// Frontera exacta en el SVC (PC=4), antes de ejecutarlo.
				if fr.Motivo != FronteraSVC || fr.PC != 4 || fr.Servicio != 5 || regIR.R[0] != caso.espera {
					t.Fatalf("frontera IR = %+v r0=0x%X, esperado SVC en 4 con r0=0x%X", fr, regIR.R[0], caso.espera)
				}
				// El intérprete llega al mismo estado tras MOVS+IT y su
				// paso de SVC avanza a la caída (6). Se comparan registros
				// y banderas sin los bits ITSTATE del CPSR (máscara
				// 0x0600FC00 de cpu): la IR fusiona el IT como condición
				// estática por instrucción y no materializa ITSTATE en el
				// CPSR; al ser el SVC la última instrucción IT no queda
				// estado IT vivo tras la frontera.
				it, regInterp := nuevoInterp()
				paso(it, regInterp, 2)
				for i := 0; i < 16; i++ {
					if regIR.R[i] != regInterp.R[i] {
						t.Fatalf("antes del SVC: R[%d] IR=0x%08X intérprete=0x%08X", i, regIR.R[i], regInterp.R[i])
					}
				}
				const mascaraIT = 0x0600FC00
				if regIR.CPSR&^mascaraIT != regInterp.CPSR&^mascaraIT {
					t.Fatalf("antes del SVC: CPSR sin ITSTATE IR=0x%08X intérprete=0x%08X",
						regIR.CPSR&^mascaraIT, regInterp.CPSR&^mascaraIT)
				}
				paso(it, regInterp, 1)
				if regInterp.R[15] != 6 {
					t.Fatalf("tras el SVC el intérprete dejó PC=0x%X, esperado 6", regInterp.R[15])
				}
			} else {
				// SVC saltado: IR y intérprete terminan igual tras el BX LR.
				if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || !fr.Thumb {
					t.Fatalf("frontera IR = %+v, esperado sin-bloque Thumb en 0x1000", fr)
				}
				it, regInterp := nuevoInterp()
				for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
					if pasos > 20 {
						t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", regInterp.R[15])
					}
					paso(it, regInterp, 1)
				}
				compararEstado(t, "SVC última IT falsa (final)", regIR, regInterp)
				if regIR.R[0] != caso.espera {
					t.Fatalf("r0=0x%X, esperado 0x%X", regIR.R[0], caso.espera)
				}
			}
		})
	}
}

// TestDescubrirParaEjecucionExigeCotas es la condición (2) de A2: el punto
// de conexión futuro falla sin cotas positivas en vez de descubrir sin
// límite, y con cotas válidas descubre igual que DescubrirBloques.
func TestDescubrirParaEjecucionExigeCotas(t *testing.T) {
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	memoria.Escribir32(0, 0xE3A00001) // mov r0,#1
	memoria.Escribir32(4, 0xE12FFF1E) // bx lr
	for _, cotas := range [][2]int{{0, 16}, {-1, 16}, {16, 0}, {16, -3}, {0, 0}} {
		if bloques, err := DescubrirParaEjecucion(memoria, ClaveBloque{Dir: 0}, cotas[0], cotas[1]); err == nil || bloques != nil {
			t.Fatalf("cotas %v: bloques=%v err=%v, esperado error sin bloques", cotas, bloques, err)
		}
	}
	bloques, err := DescubrirParaEjecucion(memoria, ClaveBloque{Dir: 0}, 16, 16)
	if err != nil {
		t.Fatalf("con cotas válidas: %v", err)
	}
	if bloques[ClaveBloque{Dir: 0}] == nil {
		t.Fatal("faltaba el bloque inicial con cotas válidas")
	}
}

// prepararDatosMemoria deja el mismo contenido en dos memorias para rutas
// separadas (intérprete e IR no comparten memoria: se compara el efecto).
func prepararDatosMemoria(t *testing.T, tamano uint32, programa []uint32, thumb bool) (*core.MemoriaPlana, *core.MemoriaPlana) {
	t.Helper()
	crear := func() *core.MemoriaPlana {
		mem := core.NuevaMemoriaPlana(tamano, nil)
		if thumb {
			for i, p := range programa {
				mem.Escribir16(uint32(i)*2, uint16(p))
			}
		} else {
			for i, p := range programa {
				mem.Escribir32(uint32(i)*4, p)
			}
		}
		mem.Escribir32(0x100, 0x11223344)
		mem.Escribir32(0x104, 0xDEADBEEF)
		mem.Escribir32(0x110, 0xAABBCCDD)
		return mem
	}
	return crear(), crear()
}

// TestBloquesMemoriaA32Diferencial ejecuta por ambas rutas LDR/STR de palabra
// y byte/media con offset inmediato, writeback, post-indexado y offset por
// registro, comparando registros, CPSR y memoria relevante.
func TestBloquesMemoriaA32Diferencial(t *testing.T) {
	programa := []uint32{
		0xE3A01C01, // mov r1,#0x100
		0xE5910004, // ldr r0,[r1,#4]
		0xE5810008, // str r0,[r1,#8]
		0xE5D12005, // ldrb r2,[r1,#5]
		0xE5C1200C, // strb r2,[r1,#12]
		0xE2811010, // add r1,r1,#16
		0xE5313004, // ldr r3,[r1,#-4]!
		0xE4914004, // ldr r4,[r1],#4
		0xE3A05020, // mov r5,#0x20
		0xE7810005, // str r0,[r1,r5]
		0xE1D160B2, // ldrh r6,[r1,#2]
		0xE1C160B6, // strh r6,[r1,#6]
		0xE12FFF1E, // bx lr (LR=0x1000 centinela)
	}
	memInterp, memIR := prepararDatosMemoria(t, 0x400, programa, false)
	bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	if got := Resumen(bloques).NoSoportadas; got != 0 {
		t.Fatalf("NoSoportadas=%d, esperado 0 (todo el programa es IR v2)", got)
	}

	regInterp := &core.Registros{R: [16]uint32{14: 0x1000}}
	interp := cpu.NuevoInterpretador(regInterp, memInterp, nil)
	for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
		if pasos > 100 {
			t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", regInterp.R[15])
		}
		if err := interp.Paso(); err != nil {
			t.Fatalf("paso intérprete %d: %v (PC=0x%X)", pasos, err, regInterp.R[15])
		}
	}

	regIR := &core.Registros{R: [16]uint32{14: 0x1000}}
	fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0}, 1000)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
		t.Fatalf("frontera IR = %+v, esperado sin-bloque en 0x1000", fr)
	}
	compararEstado(t, "memoria A32", regIR, regInterp)
	for _, dir := range []uint32{0x108, 0x110, 0x130} {
		if a, b := memIR.Leer32(dir), memInterp.Leer32(dir); a != b {
			t.Fatalf("mem[0x%X] IR=0x%08X intérprete=0x%08X", dir, a, b)
		}
	}
	if memIR.Leer8(0x10C) != 0xBE || memIR.Leer16(0x116) != 0xAABB {
		t.Fatalf("byte[0x10C]=0x%X half[0x116]=0x%X, esperado 0xBE/0xAABB (¿codificación?)",
			memIR.Leer8(0x10C), memIR.Leer16(0x116))
	}
	if regIR.R[0] != 0xDEADBEEF || regIR.R[3] != 0xBE || regIR.R[6] != 0xAABB || regIR.R[1] != 0x110 {
		t.Fatalf("r0=0x%X r3=0x%X r6=0x%X r1=0x%X, esperados DEADBEEF/BE/AABB/110", regIR.R[0], regIR.R[3], regIR.R[6], regIR.R[1])
	}
}

// TestBloquesMemoriaThumbDiferencial cubre las formas Thumb-16 de LDR/STR/
// LDRB/STRB/LDRH con offset inmediato corto.
func TestBloquesMemoriaThumbDiferencial(t *testing.T) {
	programa := []uint32{
		0x6848, // ldr r0,[r1,#4]
		0x6088, // str r0,[r1,#8]
		0x794A, // ldrb r2,[r1,#5]
		0x734A, // strb r2,[r1,#13]
		0x888B, // ldrh r3,[r1,#4]
		0x4770, // bx lr (LR=0x1001 centinela Thumb)
	}
	memInterp, memIR := prepararDatosMemoria(t, 0x200, programa, true)
	// En la ruta Thumb el dato en 0x104 manda: unificar ambos contenidos.
	for _, mem := range []*core.MemoriaPlana{memInterp, memIR} {
		mem.Escribir32(0x104, 0xA1B2C3D4)
	}
	bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	nuevo := func(mem *core.MemoriaPlana) *cpu.Interpretador {
		it := cpu.NuevoInterpretador(&core.Registros{R: [16]uint32{1: 0x100, 14: 0x1001}}, mem, nil)
		it.Thumb = true
		return it
	}
	interp := nuevo(memInterp)
	for pasos := 0; interp.Registros.R[15] != 0x1000; pasos++ {
		if pasos > 50 {
			t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", interp.Registros.R[15])
		}
		if err := interp.Paso(); err != nil {
			t.Fatalf("paso intérprete %d: %v (PC=0x%X)", pasos, err, interp.Registros.R[15])
		}
	}
	regIR := &core.Registros{R: [16]uint32{1: 0x100, 14: 0x1001}}
	fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 1000)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || !fr.Thumb {
		t.Fatalf("frontera IR = %+v, esperado sin-bloque Thumb en 0x1000", fr)
	}
	compararEstado(t, "memoria Thumb", regIR, interp.Registros)
	if memIR.Leer32(0x108) != 0xA1B2C3D4 || memIR.Leer8(0x10D) != 0xC3 ||
		regIR.R[2] != 0xC3 || regIR.R[3] != 0xC3D4 {
		t.Fatalf("mem108=0x%08X byte10D=0x%X r2=0x%X r3=0x%X, esperado A1B2C3D4/C3/C3/C3D4",
			memIR.Leer32(0x108), memIR.Leer8(0x10D), regIR.R[2], regIR.R[3])
	}
}

// TestBloquesMemoriaFueraDeRangoYNil fija la frontera precisa ante acceso
// inválido: la IR para ANTES de la instrucción sin tocarla (divergencia
// documentada frente al intérprete, que avanza el PC en error).
func TestBloquesMemoriaFueraDeRangoYNil(t *testing.T) {
	programa := []uint32{0xE3A01C02, 0xE5910000, 0xE12FFF1E} // mov r1,#0x200; ldr r0,[r1]; bx lr
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	reg := &core.Registros{R: [16]uint32{0: 0xEE, 14: 0x1000}}
	fr := EjecutarIR(reg, memoria, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraNoSoportada || fr.PC != 4 || reg.R[0] != 0xEE || !strings.Contains(fr.Mensaje, "fuera de rango") {
		t.Fatalf("frontera = %+v r0=0x%X, esperado parada antes del LDR con r0 intacto", fr, reg.R[0])
	}
	regNil := &core.Registros{R: [16]uint32{14: 0x1000}}
	fr = EjecutarIR(regNil, nil, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraNoSoportada || fr.PC != 4 || !strings.Contains(fr.Mensaje, "sin memoria") {
		t.Fatalf("frontera nil = %+v, esperado «sin memoria» en el LDR", fr)
	}
}

// TestBloquesReanudarMidIT es la condición previa del crítico A2/A4 antes
// de enchufar, con snapshot REAL (corrección A5: el test anterior corría el
// intérprete dos veces desde cero y era tautológico). Procedimiento:
// snapshot de registros+memoria en la ENTRADA del bloque → la IR trabaja
// sobre una copia viva y para en mitad del IT → replay desde el snapshot
// de entrada (el intérprete re-ejecuta el bloque desde su inicio sobre el
// estado del snapshot; no es un mecanismo de restore en el motor) llega al
// mismo estado final que la referencia completa. Lo que esto garantiza: con snapshot previo
// completo, el fallback mid-IT es exacto. Lo que NO garantiza: reanudar en
// el PC de la frontera —eso ejecutaría el resto del IT sin ITSTATE en el
// intérprete (su sombra itEstado no se reconstruye)—; por eso el contrato
// exige el snapshot de entrada (DISENO §5).
func TestBloquesReanudarMidIT(t *testing.T) {
	medias := []uint16{
		0x2001, // movs r0,#1 (Z=0)
		0xBF0C, // ITE EQ: 1ª EQ, 2ª NE
		0x42C8, // muls r0,r1,r0 (EQ v) — NoSoportada en IR, en mitad del IT
		0x2007, // movs r0,#7 (NE v)
		0x4770, // bx lr
	}
	clonarMemoria := func() *core.MemoriaPlana {
		mem := core.NuevaMemoriaPlana(0x100, nil)
		for i, m := range medias {
			mem.Escribir16(uint32(i*2), m)
		}
		return mem
	}
	memoriaDesc := clonarMemoria()
	bloques, err := DescubrirBloques(memoriaDesc, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	inicial := func() *core.Registros { return &core.Registros{R: [16]uint32{1: 3, 14: 0x1001}} }
	correrInterp := func(reg *core.Registros, mem *core.MemoriaPlana) {
		it := cpu.NuevoInterpretador(reg, mem, nil)
		it.Thumb = true
		for pasos := 0; reg.R[15] != 0x1000; pasos++ {
			if pasos > 50 {
				t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", reg.R[15])
			}
			if err := it.Paso(); err != nil {
				t.Fatalf("paso intérprete %d: %v (PC=0x%X)", pasos, err, reg.R[15])
			}
		}
	}

	// Referencia completa sobre su propia memoria.
	memRef := clonarMemoria()
	regRef := inicial()
	correrInterp(regRef, memRef)
	if regRef.R[0] != 7 {
		t.Fatalf("referencia: r0=0x%X, esperado 7 (rama NE ejecutada)", regRef.R[0])
	}

	// Snapshot real en la entrada del bloque (registros + memoria), y la IR
	// trabaja sobre copias vivas tomadas de ese snapshot.
	snapRegs := inicial()
	snapMem := clonarMemoria()
	regVivoValor := *snapRegs
	regIR := &regVivoValor
	memIR := clonarMemoria()
	fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
	if fr.Motivo != FronteraNoSoportada || fr.PC != 4 || regIR.R[0] != 1 {
		t.Fatalf("frontera IR = %+v r0=0x%X, esperado parada en el MUL mid-IT con r0=1", fr, regIR.R[0])
	}
	// Replay desde el snapshot de entrada (la copia viva de la IR se
	// descarta; ni el MOV mid-IT deja rastro) con el intérprete hasta el
	// mismo estado final.
	correrInterp(snapRegs, snapMem)
	compararEstado(t, "snapshot mid-IT restaurado", snapRegs, regRef)
}

// TestEjecutarParaEjecucionExigeCotas fija el punto de conexión de ejecución:
// sin presupuesto positivo o sin memoria falla antes de ejecutar nada.
func TestEjecutarParaEjecucionExigeCotas(t *testing.T) {
	programa := []uint32{0xE5910004, 0xE12FFF1E} // ldr r0,[r1,#4]; bx lr
	memoria := core.NuevaMemoriaPlana(0x200, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	memoria.Escribir32(0x104, 0x0BADF00D)
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	nuevoReg := func() *core.Registros { return &core.Registros{R: [16]uint32{1: 0x100, 14: 0x1000}} }
	if _, err := EjecutarParaEjecucion(nuevoReg(), memoria, bloques, ClaveBloque{Dir: 0}, 0); err == nil {
		t.Fatal("maxInstrs=0 debe fallar en el punto de conexión")
	}
	if _, err := EjecutarParaEjecucion(nuevoReg(), nil, bloques, ClaveBloque{Dir: 0}, 10); err == nil {
		t.Fatal("memoria nil debe fallar en el punto de conexión")
	}
	reg := nuevoReg()
	fr, err := EjecutarParaEjecucion(reg, memoria, bloques, ClaveBloque{Dir: 0}, 10)
	if err != nil || fr.Motivo != FronteraSinBloque || reg.R[0] != 0x0BADF00D {
		t.Fatalf("ejecución acotada: fr=%+v err=%v r0=0x%X", fr, err, reg.R[0])
	}
}

// TestBloquesLogicasDiferencial cubre AND/ORR/EOR/BIC/MVN (el bloqueo que
// quedaba tras la memoria en la entrada del IPA: BIC sp) con banderas.
func TestBloquesLogicasDiferencial(t *testing.T) {
	programa := []uint32{
		0xE3A000F0, // mov r0,#0xF0
		0xE3A0100C, // mov r1,#0x0C
		0xE0102001, // ands r2,r0,r1
		0xE1803001, // orr r3,r0,r1
		0xE0304001, // eors r4,r0,r1
		0xE1C05001, // bic r5,r0,r1
		0xE1E06001, // mvn r6,r1
		0xE12FFF1E, // bx lr
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	nuevo := func() *core.Registros { return &core.Registros{R: [16]uint32{14: 0x1000}, CPSR: cpu.FlagC} }
	regInterp := nuevo()
	interp := cpu.NuevoInterpretador(regInterp, memoria, nil)
	for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
		if pasos > 50 {
			t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", regInterp.R[15])
		}
		if err := interp.Paso(); err != nil {
			t.Fatalf("paso intérprete %d: %v (PC=0x%X)", pasos, err, regInterp.R[15])
		}
	}
	regIR := nuevo()
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 1000)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
		t.Fatalf("frontera IR = %+v, esperado sin-bloque en 0x1000", fr)
	}
	compararEstado(t, "logicas A32", regIR, regInterp)
	if regIR.R[2] != 0x00 || regIR.R[3] != 0xFC || regIR.R[4] != 0xFC || regIR.R[5] != 0xF0 || regIR.R[6] != 0xFFFFFFF3 {
		t.Fatalf("r2=0x%X r3=0x%X r4=0x%X r5=0x%X r6=0x%08X, esperado 00/FC/FC/F0/FFFFFFF3 (¿codificación?)",
			regIR.R[2], regIR.R[3], regIR.R[4], regIR.R[5], regIR.R[6])
	}
}

// correrHastaCentinelaA32 ejecuta el intérprete hasta que PC==sentinela.
func correrHastaCentinelaA32(t *testing.T, interp *cpu.Interpretador, sentinela uint32) {
	t.Helper()
	for pasos := 0; interp.Registros.R[15] != sentinela; pasos++ {
		if pasos > 200 {
			t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", interp.Registros.R[15])
		}
		if err := interp.Paso(); err != nil {
			t.Fatalf("paso intérprete %d: %v (PC=0x%X)", pasos, err, interp.Registros.R[15])
		}
	}
}

// TestBloquesPilaA32Diferencial ejecuta STMDB/LDMIA/STMIA/LDMDA con
// writeback, comparando registros, CPSR y la pila/memoria tocada.
func TestBloquesPilaA32Diferencial(t *testing.T) {
	programa := []uint32{
		0xE92D4003, // stmdb sp!,{r0,r1,lr}
		0xE3A00000, // mov r0,#0
		0xE8BD0005, // ldmia sp!,{r0,r2}
		0xE8A1000D, // stmia r1!,{r0,r2,r3}
		0xE8310030, // ldmda r1!,{r4,r5}
		0xE12FFF1E, // bx lr
	}
	crear := func() (*core.MemoriaPlana, *core.Registros) {
		mem := core.NuevaMemoriaPlana(0x400, nil)
		for i, p := range programa {
			mem.Escribir32(uint32(i)*4, p)
		}
		reg := &core.Registros{CPSR: 0}
		reg.R[0], reg.R[1], reg.R[2], reg.R[3], reg.R[13], reg.R[14] = 0x11111111, 0x100, 0x22222222, 0x33333333, 0x200, 0x1000
		return mem, reg
	}
	memInterp, regInterp := crear()
	memIR, regIR := crear()
	bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	interp := cpu.NuevoInterpretador(regInterp, memInterp, nil)
	correrHastaCentinelaA32(t, interp, 0x1000)
	fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0}, 1000)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
		t.Fatalf("frontera IR = %+v, esperado sin-bloque en 0x1000", fr)
	}
	compararEstado(t, "pila A32", regIR, regInterp)
	for _, dir := range []uint32{0x1F4, 0x1F8, 0x100, 0x104, 0x108} {
		if a, b := memIR.Leer32(dir), memInterp.Leer32(dir); a != b {
			t.Fatalf("mem[0x%X] IR=0x%08X intérprete=0x%08X", dir, a, b)
		}
	}
	if regIR.R[13] != 0x1FC || regIR.R[1] != 0x104 || regIR.R[4] != 0x33333333 {
		t.Fatalf("sp=0x%X r1=0x%X r4=0x%X, esperado 1FC/104/33333333", regIR.R[13], regIR.R[1], regIR.R[4])
	}
}

// TestBloquesPilaLimites cubre lista completa, base en la lista con
// writeback (quirk del intérprete en ambos sentidos) y lista vacía
// (rechazada por el decodificador compartido).
func TestBloquesPilaLimites(t *testing.T) {
	t.Run("lista completa", func(t *testing.T) {
		programa := []uint32{0xE92D5FFF, 0xE12FFF1E} // stmdb sp!,{r0-r12,lr}; bx lr
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			for i, p := range programa {
				mem.Escribir32(uint32(i)*4, p)
			}
			reg := &core.Registros{}
			for i := 0; i <= 12; i++ {
				reg.R[i] = 0x1000 + uint32(i)
			}
			reg.R[13], reg.R[14] = 0x200, 0x1000
			return mem, reg
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memInterp, nil), 0x1000)
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0}, 1000)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "lista completa", regIR, regInterp)
		if regIR.R[13] != 0x1C8 || memIR.Leer32(0x1C8) != 0x1000 || memIR.Leer32(0x1F8) != 0x100C || memIR.Leer32(0x1FC) != 0x1000 {
			t.Fatalf("sp=0x%X mem1C8=0x%X mem1F8=0x%X mem1FC=0x%X", regIR.R[13], memIR.Leer32(0x1C8), memIR.Leer32(0x1F8), memIR.Leer32(0x1FC))
		}
	})
	t.Run("base en lista STM prevalece writeback", func(t *testing.T) {
		programa := []uint32{0xE8A00005, 0xE12FFF1E} // stmia r0!,{r0,r2}; bx lr
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			for i, p := range programa {
				mem.Escribir32(uint32(i)*4, p)
			}
			return mem, &core.Registros{R: [16]uint32{0: 0x300, 2: 0x2222, 14: 0x1000}}
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memInterp, nil), 0x1000)
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0}, 1000)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "STM base en lista", regIR, regInterp)
		if memIR.Leer32(0x300) != 0x308 || memIR.Leer32(0x304) != 0x2222 || regIR.R[0] != 0x308 {
			t.Fatalf("mem300=0x%X mem304=0x%X r0=0x%X, esperado 308/2222/308 (writeback anticipado)",
				memIR.Leer32(0x300), memIR.Leer32(0x304), regIR.R[0])
		}
	})
	t.Run("base en lista LDM prevalece carga", func(t *testing.T) {
		programa := []uint32{0xE8B00005, 0xE12FFF1E} // ldmia r0!,{r0,r2}; bx lr
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			for i, p := range programa {
				mem.Escribir32(uint32(i)*4, p)
			}
			mem.Escribir32(0x300, 0xAAAA)
			mem.Escribir32(0x304, 0xBBBB)
			return mem, &core.Registros{R: [16]uint32{0: 0x300, 14: 0x1000}}
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memInterp, nil), 0x1000)
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0}, 1000)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "LDM base en lista", regIR, regInterp)
		if regIR.R[0] != 0xAAAA || regIR.R[2] != 0xBBBB {
			t.Fatalf("r0=0x%X r2=0x%X, esperado AAAA/BBBB (la carga prevalece sobre el writeback)", regIR.R[0], regIR.R[2])
		}
	})
	t.Run("lista vacia rechazada", func(t *testing.T) {
		programa := []uint32{0xE92D0000, 0xE12FFF1E} // stmdb sp!,{}; bx lr
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		reg := &core.Registros{R: [16]uint32{13: 0x200, 14: 0x1000}}
		fr := EjecutarIR(reg, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraNoSoportada || fr.PC != 0 || reg.R[13] != 0x200 {
			t.Fatalf("frontera IR = %+v sp=0x%X, esperado parada en la inválida sin tocar sp", fr, reg.R[13])
		}
		it := cpu.NuevoInterpretador(&core.Registros{R: [16]uint32{13: 0x200, 14: 0x1000}}, memoria, nil)
		if err := it.Paso(); err == nil {
			t.Fatal("el intérprete debe rechazar la lista vacía igual que el decodificador")
		}
	})
}

// TestBloquesPCEnLista cubre PC en POP/LDM: la carga fija PC y el modo con
// el bit 0 (interworking en ambos sentidos).
func TestBloquesPCEnLista(t *testing.T) {
	t.Run("A32 a Thumb", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir32(0, 0xE8BD8010) // ldmia sp!,{r4,pc}
		memoria.Escribir32(0x200, 0x77)
		memoria.Escribir32(0x204, 0x1001) // destino Thumb 0x1000
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		regIR := &core.Registros{R: [16]uint32{13: 0x200}}
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || !fr.Thumb || regIR.R[4] != 0x77 || regIR.R[13] != 0x208 {
			t.Fatalf("fr=%+v r4=0x%X sp=0x%X", fr, regIR.R[4], regIR.R[13])
		}
		regInterp := &core.Registros{R: [16]uint32{13: 0x200}}
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete: %v", err)
		}
		if !it.Thumb {
			t.Fatal("el intérprete debe quedar en Thumb tras cargar PC con bit 0")
		}
		compararEstado(t, "PC en LDM (tras la carga)", regIR, regInterp)
	})
	t.Run("Thumb POP a Thumb", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir16(0, 0xBD01) // pop {r0,pc}
		memoria.Escribir32(0x1FC, 0xAAAA)
		memoria.Escribir32(0x200, 0x81) // destino Thumb 0x80
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		regIR := &core.Registros{R: [16]uint32{13: 0x1FC}}
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x80 || !fr.Thumb || regIR.R[0] != 0xAAAA {
			t.Fatalf("fr=%+v r0=0x%X sp=0x%X", fr, regIR.R[0], regIR.R[13])
		}
		regInterp := &core.Registros{R: [16]uint32{13: 0x1FC}}
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		it.Thumb = true
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete: %v", err)
		}
		if !it.Thumb {
			t.Fatal("el intérprete debe quedar en Thumb tras POP pc")
		}
		compararEstado(t, "PC en POP (tras la carga)", regIR, regInterp)
	})
}

// TestBloquesPilaThumbDiferencial cubre PUSH/POP Thumb sin PC.
func TestBloquesPilaThumbDiferencial(t *testing.T) {
	medias := []uint16{0xB501, 0x2000, 0xBC01, 0x4770} // push{r0,lr}; movs r0,#0; pop{r0}; bx lr
	crear := func() (*core.MemoriaPlana, *core.Registros) {
		mem := core.NuevaMemoriaPlana(0x400, nil)
		for i, m := range medias {
			mem.Escribir16(uint32(i*2), m)
		}
		return mem, &core.Registros{R: [16]uint32{0: 0x1234, 13: 0x200, 14: 0x1001}}
	}
	memInterp, regInterp := crear()
	memIR, regIR := crear()
	bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	it := cpu.NuevoInterpretador(regInterp, memInterp, nil)
	it.Thumb = true
	for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
		if pasos > 50 {
			t.Fatalf("el intérprete no llegó al centinela (PC=0x%X)", regInterp.R[15])
		}
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete %d: %v", pasos, err)
		}
	}
	fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 1000)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || !fr.Thumb {
		t.Fatalf("frontera IR = %+v", fr)
	}
	compararEstado(t, "pila Thumb", regIR, regInterp)
	if regIR.R[0] != 0x1234 || regIR.R[13] != 0x1FC || memIR.Leer32(0x1F8) != 0x1234 || memIR.Leer32(0x1FC) != 0x1001 {
		t.Fatalf("r0=0x%X sp=0x%X mem1F8=0x%X mem1FC=0x%X, esperado sp=0x1FC (POP de un registro)", regIR.R[0], regIR.R[13], memIR.Leer32(0x1F8), memIR.Leer32(0x1FC))
	}
}

// TestBloquesMemoriaCasosCritico son los diferenciales (b) que pidió la
// crítica A4: Rn==Rd con writeback (rechazado por el decodificador
// compartido), LDRSB/LDRSH, literal Thumb Rn=15, offset por registro con
// desplazamiento y signo menos, y STR post-indexado fuera de rango con la
// base intacta en la frontera.
func TestBloquesMemoriaCasosCritico(t *testing.T) {
	t.Run("Rn igual Rd con writeback rechazado", func(t *testing.T) {
		programa := []uint32{0xE5B11004, 0xE12FFF1E} // ldr r1,[r1,#4]! (inválida en el decodificador)
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		reg := &core.Registros{R: [16]uint32{1: 0x100, 14: 0x1000}}
		fr := EjecutarIR(reg, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraNoSoportada || fr.PC != 0 || reg.R[1] != 0x100 {
			t.Fatalf("fr=%+v r1=0x%X, esperado parada antes sin tocar r1", fr, reg.R[1])
		}
		it := cpu.NuevoInterpretador(&core.Registros{R: [16]uint32{1: 0x100, 14: 0x1000}}, memoria, nil)
		if err := it.Paso(); err == nil {
			t.Fatal("el intérprete también debe rechazar Rn==Rd con writeback")
		}
	})
	t.Run("LDRSB y LDRSH", func(t *testing.T) {
		programa := []uint32{0xE1D100D1, 0xE1D120F2, 0xE12FFF1E} // ldrsb r0,[r1,#1]; ldrsh r2,[r1,#2]; bx lr
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			for i, p := range programa {
				mem.Escribir32(uint32(i)*4, p)
			}
			mem.Escribir32(0x100, 0x8001FF80)
			return mem, &core.Registros{R: [16]uint32{1: 0x100, 14: 0x1000}}
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memInterp, nil), 0x1000)
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0}, 1000)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "LDRSB/LDRSH", regIR, regInterp)
		if regIR.R[0] != 0xFFFFFFFF || regIR.R[2] != 0xFFFF8001 {
			t.Fatalf("r0=0x%08X r2=0x%08X, esperado FFFFFFFF/FFFF8001", regIR.R[0], regIR.R[2])
		}
	})
	t.Run("literal Thumb Rn15", func(t *testing.T) {
		medias := []uint16{0x4802, 0x4770, 0x2100, 0x2100, 0x2100, 0x2100}
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x200, nil)
			for i, m := range medias {
				mem.Escribir16(uint32(i*2), m)
			}
			mem.Escribir32(0xC, 0xFEEDFACE)
			return mem, &core.Registros{R: [16]uint32{14: 0x1001}}
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		it := cpu.NuevoInterpretador(regInterp, memInterp, nil)
		it.Thumb = true
		for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
			if pasos > 20 {
				t.Fatalf("sin centinela (PC=0x%X)", regInterp.R[15])
			}
			if err := it.Paso(); err != nil {
				t.Fatalf("paso intérprete %d: %v", pasos, err)
			}
		}
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 1000)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "literal Thumb", regIR, regInterp)
		if regIR.R[0] != 0xFEEDFACE {
			t.Fatalf("r0=0x%08X, esperado FEEDFACE (PC alineado+8)", regIR.R[0])
		}
	})
	t.Run("offset registro desplazamiento y signo menos", func(t *testing.T) {
		programa := []uint32{0xE7910102, 0xE7110102, 0xE12FFF1E} // ldr r0,[r1,r2,lsl#2]; ldr r0,[r1,-r2,lsl#2]; bx lr
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			for i, p := range programa {
				mem.Escribir32(uint32(i)*4, p)
			}
			mem.Escribir32(0x120, 0x11111111)
			mem.Escribir32(0x100, 0x22222222)
			return mem, &core.Registros{R: [16]uint32{1: 0x110, 2: 4, 14: 0x1000}}
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memInterp, nil), 0x1000)
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0}, 1000)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "offset registro", regIR, regInterp)
		// 1ª: [0x110+16]=mem[0x120]=0x11111111; 2ª: [0x110-16]=mem[0x100]=0x22222222.
		if regIR.R[0] != 0x22222222 {
			t.Fatalf("r0=0x%08X, esperado 22222222", regIR.R[0])
		}
	})
	t.Run("STR fuera de rango post-indexado no toca Rn ni memoria", func(t *testing.T) {
		programa := []uint32{0xE4810004, 0xE12FFF1E} // str r0,[r1],#4; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		memoria.Escribir32(0xFC, 0xCAFEBABE)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		reg := &core.Registros{R: [16]uint32{0: 0x1234, 1: 0x300, 14: 0x1000}}
		fr := EjecutarIR(reg, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraNoSoportada || fr.PC != 0 || reg.R[1] != 0x300 || !strings.Contains(fr.Mensaje, "fuera de rango") {
			t.Fatalf("fr=%+v r1=0x%X, esperado parada antes del STR con r1 intacto", fr, reg.R[1])
		}
		if memoria.Leer32(0xFC) != 0xCAFEBABE {
			t.Fatalf("memoria tocada en la frontera: 0x%08X", memoria.Leer32(0xFC))
		}
		it := cpu.NuevoInterpretador(&core.Registros{R: [16]uint32{0: 0x1234, 1: 0x300, 14: 0x1000}}, memoria, nil)
		if err := it.Paso(); err == nil {
			t.Fatal("el intérprete también debe fallar el STR fuera de rango")
		}
	})
}

// TestBloquesCbzCbnzDiferencial cubre la familia dominante del desglose A6
// (211/735 no soportadas): CBZ/CBNZ hacia adelante, tomados y no tomados.
func TestBloquesCbzCbnzDiferencial(t *testing.T) {
	correr := func(t *testing.T, nombre string, medias []uint16, reg *core.Registros, mem *core.MemoriaPlana) *core.Registros {
		t.Helper()
		it := cpu.NuevoInterpretador(reg, mem, nil)
		it.Thumb = true
		for pasos := 0; reg.R[15] != 0x1000; pasos++ {
			if pasos > 50 {
				t.Fatalf("%s: sin centinela (PC=0x%X)", nombre, reg.R[15])
			}
			if err := it.Paso(); err != nil {
				t.Fatalf("%s: paso intérprete %d: %v", nombre, pasos, err)
			}
		}
		return reg
	}
	for _, caso := range []struct {
		nombre     string
		medias     []uint16
		r0, r1, r2 uint32
		esperaR0   uint32
		esperaR1   uint32
		esperaR2   uint32
	}{
		{"cbz tomado", []uint16{0xB110, 0x2007, 0x2101, 0x4770, 0x2202, 0x4770}, 0, 0, 0, 0, 0, 2},
		{"cbz no tomado", []uint16{0xB110, 0x2007, 0x2101, 0x4770, 0x2202, 0x4770}, 9, 0, 0, 7, 1, 0},
		{"cbnz tomado", []uint16{0xB911, 0x2109, 0x4770, 0x2100, 0x2205, 0x4770}, 0, 3, 0, 0, 3, 5},
		{"cbnz no tomado", []uint16{0xB911, 0x2109, 0x4770, 0x2100, 0x2205, 0x4770}, 0, 0, 0, 0, 9, 0},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			crear := func() (*core.MemoriaPlana, *core.Registros) {
				mem := core.NuevaMemoriaPlana(0x200, nil)
				for i, m := range caso.medias {
					mem.Escribir16(uint32(i*2), m)
				}
				reg := &core.Registros{R: [16]uint32{0: caso.r0, 1: caso.r1, 2: caso.r2, 14: 0x1001}}
				return mem, reg
			}
			memInterp, regInterp := crear()
			memIR, regIR := crear()
			bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0, Thumb: true}, 4096)
			if err != nil {
				t.Fatalf("DescubrirBloques: %v", err)
			}
			correr(t, caso.nombre, caso.medias, regInterp, memInterp)
			fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 1000)
			if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || !fr.Thumb {
				t.Fatalf("frontera IR = %+v", fr)
			}
			compararEstado(t, caso.nombre, regIR, regInterp)
			if regIR.R[0] != caso.esperaR0 || regIR.R[1] != caso.esperaR1 || regIR.R[2] != caso.esperaR2 {
				t.Fatalf("r0=0x%X r1=0x%X r2=0x%X, esperado %X/%X/%X", regIR.R[0], regIR.R[1], regIR.R[2], caso.esperaR0, caso.esperaR1, caso.esperaR2)
			}
		})
	}
}

// TestBloquesMovwMovtDiferencial cubre MOVW/MOVT en A32 y Thumb-2 con
// diferenciales ejecutados; las banderas se quedan como las dejó el
// preset en ambas rutas (el intérprete no las toca en MOVW/MOVT).
func TestBloquesMovwMovtDiferencial(t *testing.T) {
	t.Run("A32", func(t *testing.T) {
		programa := []uint32{0xE3010234, 0xE34A0BCD, 0xE12FFF1E} // movw r0,#0x1234; movt r0,#0xABCD; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{0: 0xDEAD0000, 14: 0x1000}, CPSR: cpu.FlagN | cpu.FlagC}
		}
		regInterp := nuevo()
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "MOVW/MOVT A32", regIR, regInterp)
		if regIR.R[0] != 0xABCD1234 || regIR.CPSR != cpu.FlagN|cpu.FlagC {
			t.Fatalf("r0=0x%08X CPSR=0x%08X, esperado ABCD1234 y banderas preset intactas", regIR.R[0], regIR.CPSR)
		}
	})
	t.Run("Thumb", func(t *testing.T) {
		medias := []uint16{0xF241, 0x2034, 0xF6CA, 0x30CD, 0x4770} // movw r0,#0x1234; movt r0,#0xABCD; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, m := range medias {
			memoria.Escribir16(uint32(i*2), m)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{0: 0xDEAD0000, 14: 0x1001}, CPSR: cpu.FlagN | cpu.FlagC}
		}
		regInterp := nuevo()
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		it.Thumb = true
		for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
			if pasos > 20 {
				t.Fatalf("sin centinela (PC=0x%X)", regInterp.R[15])
			}
			if err := it.Paso(); err != nil {
				t.Fatalf("paso intérprete %d: %v", pasos, err)
			}
		}
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "MOVW/MOVT Thumb", regIR, regInterp)
		if regIR.R[0] != 0xABCD1234 || regIR.CPSR != cpu.FlagN|cpu.FlagC {
			t.Fatalf("r0=0x%08X CPSR=0x%08X", regIR.R[0], regIR.CPSR)
		}
	})
}

// TestBloquesCbzRtFueraDeBanco es la condición pre-enchufe 1: el Rt>=16 es
// inalcanzable vía decodificador (CBZ Thumb trae 0-7), pero una IR
// construida a mano no debe panicar el ejecutor: guarda en traducir y
// defensa gemela en ejecución → frontera no-soportada.
func TestBloquesCbzRtFueraDeBanco(t *testing.T) {
	bloques := map[ClaveBloque]*Bloque{
		{Dir: 0, Thumb: true}: {
			Clave:   ClaveBloque{Dir: 0, Thumb: true},
			Termino: TerminoRamaDirecta,
			Instrs: []InstrIR{
				{PC: 0, Thumb: true, Op: IROpCbz, Cond: 0xE, Rt: 16, Tamano: 2, Desplazamiento: 4},
			},
		},
	}
	reg := &core.Registros{}
	fr := EjecutarIR(reg, nil, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
	if fr.Motivo != FronteraNoSoportada || fr.PC != 0 || !strings.Contains(fr.Mensaje, "fuera del banco") {
		t.Fatalf("fr=%+v, esperado no-soportada por Rt fuera del banco sin panicar", fr)
	}
}

// TestBloquesCbzBajoITDiferencial es la condición pre-enchufe 2: CBZ/CBNZ
// como única instrucción de un bloque IT, ejecutados (no solo leídos).
func TestBloquesCbzBajoITDiferencial(t *testing.T) {
	for _, caso := range []struct {
		nombre   string
		medias   []uint16
		r1       uint32
		esperaR1 uint32
		esperaR2 uint32
	}{
		{"cbz it eq tomado", []uint16{0x2000, 0xBF08, 0xB109, 0x2207, 0x4770, 0x2209, 0x4770}, 0, 0, 9},
		{"cbz it eq no tomado", []uint16{0x2001, 0xBF08, 0xB109, 0x2207, 0x4770, 0x2209, 0x4770}, 5, 5, 7},
		{"cbnz it ne tomado", []uint16{0x2001, 0xBF18, 0xB909, 0x2207, 0x4770, 0x2209, 0x4770}, 3, 3, 9},
		{"cbnz it ne no tomado", []uint16{0x2001, 0xBF18, 0xB909, 0x2207, 0x4770, 0x2209, 0x4770}, 0, 0, 7},
		// Casos discriminantes (crítico A7): aquí la condición IT es FALSA y
		// el test por registro daría salto; un mutante que ignore la
		// condición IT saltaría a r2=9, el correcto cae a r2=7. En los
		// cuatro casos anteriores condCumple y el test coinciden, así que
		// ese mutante pasaría inadvertido.
		{"cbz it ne falso con r=0 no salta", []uint16{0x2000, 0xBF18, 0xB109, 0x2207, 0x4770, 0x2209, 0x4770}, 0, 0, 7},
		{"cbnz it eq falso con r!=0 no salta", []uint16{0x2001, 0xBF08, 0xB909, 0x2207, 0x4770, 0x2209, 0x4770}, 3, 3, 7},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			crear := func() (*core.MemoriaPlana, blockState) {
				mem := core.NuevaMemoriaPlana(0x100, nil)
				for i, m := range caso.medias {
					mem.Escribir16(uint32(i*2), m)
				}
				return mem, blockState{reg: &core.Registros{R: [16]uint32{1: caso.r1, 14: 0x1001}}}
			}
			memInterp, estadoInterp := crear()
			memIR, estadoIR := crear()
			bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0, Thumb: true}, 4096)
			if err != nil {
				t.Fatalf("DescubrirBloques: %v", err)
			}
			it := cpu.NuevoInterpretador(estadoInterp.reg, memInterp, nil)
			it.Thumb = true
			for pasos := 0; estadoInterp.reg.R[15] != 0x1000; pasos++ {
				if pasos > 50 {
					t.Fatalf("sin centinela (PC=0x%X)", estadoInterp.reg.R[15])
				}
				if err := it.Paso(); err != nil {
					t.Fatalf("paso intérprete %d: %v", pasos, err)
				}
			}
			fr := EjecutarIR(estadoIR.reg, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 1000)
			if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || !fr.Thumb {
				t.Fatalf("frontera IR = %+v", fr)
			}
			compararEstado(t, caso.nombre, estadoIR.reg, estadoInterp.reg)
			if estadoIR.reg.R[1] != caso.esperaR1 || estadoIR.reg.R[2] != caso.esperaR2 {
				t.Fatalf("r1=0x%X r2=0x%X, esperado %X/%X", estadoIR.reg.R[1], estadoIR.reg.R[2], caso.esperaR1, caso.esperaR2)
			}
		})
	}
}

type blockState struct{ reg *core.Registros }

// TestBloquesRsbTstAdcA32Diferencial ejecuta ADCS/ADC/RSB/RSBS/TST (inmediato
// y con desplazamiento) contra el intérprete, con acarreo de entrada en el
// primer ADCS y overflow V en el último.
func TestBloquesRsbTstAdcA32Diferencial(t *testing.T) {
	programa := []uint32{
		0xE0B10002, // adcs r0,r1,r2
		0xE0A10002, // adc r0,r1,r2
		0xE2613005, // rsb r3,r1,#5
		0xE2713005, // rsbs r3,r1,#5
		0xE31100F0, // tst r1,#0xF0
		0xE1120101, // tst r2,r1,lsl#2
		0xE0610002, // rsb r0,r1,r2 (registro)
		0xE3A01101, // mov r1,#0x40000000
		0xE3A02101, // mov r2,#0x40000000
		0xE0B10002, // adcs r0,r1,r2 (overflow: V=1)
		0xE12FFF1E, // bx lr
	}
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	nuevo := func() *core.Registros {
		return &core.Registros{R: [16]uint32{0: 0x11111111, 1: 3, 2: 10, 14: 0x1000}, CPSR: cpu.FlagC}
	}
	regInterp := nuevo()
	correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
	regIR := nuevo()
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 1000)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
		t.Fatalf("frontera IR = %+v", fr)
	}
	compararEstado(t, "RSB/TST/ADC A32", regIR, regInterp)
	if regIR.R[3] != 2 || regIR.R[0] != 0x80000000 || regIR.CPSR != cpu.FlagN|cpu.FlagV {
		t.Fatalf("r3=0x%X r0=0x%08X CPSR=0x%08X, esperado r3=2 r0=80000000 CPSR=N|V", regIR.R[3], regIR.R[0], regIR.CPSR)
	}
}

// TestBloquesRsbAdcThumbDiferencial cubre las formas Thumb RSBS (inmediato
// interno cero del decodificador) y ADCS con acarreo propagado.
func TestBloquesRsbAdcThumbDiferencial(t *testing.T) {
	medias := []uint16{0x4248, 0x4148, 0x4770} // rsbs r0,r1; adcs r0,r0,r1; bx lr
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, m := range medias {
		memoria.Escribir16(uint32(i*2), m)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	nuevo := func() *core.Registros {
		return &core.Registros{R: [16]uint32{0: 0x77, 1: 5, 14: 0x1001}}
	}
	regInterp := nuevo()
	it := cpu.NuevoInterpretador(regInterp, memoria, nil)
	it.Thumb = true
	for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
		if pasos > 20 {
			t.Fatalf("sin centinela (PC=0x%X)", regInterp.R[15])
		}
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete %d: %v", pasos, err)
		}
	}
	regIR := nuevo()
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
	if fr.Motivo != FronteraSinBloque {
		t.Fatalf("frontera IR = %+v", fr)
	}
	compararEstado(t, "RSBS/ADCS Thumb", regIR, regInterp)
	// RSBS: r0=0-5=0xFFFFFFFB (C=0); ADCS: r0+=5+0 -> 0 con C=1,Z=1.
	if regIR.R[0] != 0 || regIR.CPSR != cpu.FlagZ|cpu.FlagC {
		t.Fatalf("r0=0x%X CPSR=0x%08X, esperado r0=0 CPSR=Z|C", regIR.R[0], regIR.CPSR)
	}
}

// TestBloquesAdcSinSNoTocaBanderas mata el mutante MUT2 (actualizar
// banderas también en ADC sin S): el programa termina inmediatamente
// tras el ADC con un CPSR centinela 0xF0000000 que no debe cambiar.
func TestBloquesAdcSinSNoTocaBanderas(t *testing.T) {
	programa := []uint32{0xE0A10002, 0xE12FFF1E} // adc r0,r1,r2 (sin S); bx lr
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	nuevo := func() *core.Registros {
		return &core.Registros{R: [16]uint32{0: 0x1111, 1: 3, 2: 10, 14: 0x1000}, CPSR: 0xF0000000}
	}
	regInterp := nuevo()
	correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
	regIR := nuevo()
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraSinBloque {
		t.Fatalf("frontera IR = %+v", fr)
	}
	compararEstado(t, "ADC sin S", regIR, regInterp)
	if regIR.CPSR != 0xF0000000 || regIR.R[0] != 14 {
		t.Fatalf("CPSR=0x%08X r0=0x%X, esperado CPSR centinela intacto y r0=14 (3+10+carry)", regIR.CPSR, regIR.R[0])
	}
}

// TestBloquesTstNoEscribeDestino mata el mutante MUT3 (TST escribe Rd):
// el programa termina tras el TST con centinela 0xDEADBEEF en Rd (el
// campo Rd del decodificador para TST), que debe quedar intacto.
func TestBloquesTstNoEscribeDestino(t *testing.T) {
	programa := []uint32{0xE31100F0, 0xE12FFF1E} // tst r1,#0xF0; bx lr
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	nuevo := func() *core.Registros {
		return &core.Registros{R: [16]uint32{0: 0xDEADBEEF, 1: 3, 14: 0x1000}, CPSR: cpu.FlagC}
	}
	regInterp := nuevo()
	correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
	regIR := nuevo()
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraSinBloque {
		t.Fatalf("frontera IR = %+v", fr)
	}
	compararEstado(t, "TST sin escritura", regIR, regInterp)
	if regIR.R[0] != 0xDEADBEEF {
		t.Fatalf("r0=0x%08X, centinela Rd tocado (MUT3)", regIR.R[0])
	}
	if regIR.CPSR != cpu.FlagZ|cpu.FlagC {
		t.Fatalf("CPSR=0x%08X, esperado Z|C (3&0xF0=0, carry del shifter intacto)", regIR.CPSR)
	}
}

// TestBloquesRsbsA32Aislado fija las banderas de RSBS en A32 sin ningún
// ADCS posterior que las enmascare: préstamo (C=0) y overflow (V=1).
func TestBloquesRsbsA32Aislado(t *testing.T) {
	for _, caso := range []struct {
		nombre     string
		programa   []uint32
		r1, r2     uint32
		esperaR0   uint32
		esperaCPSR uint32
	}{
		{"prestamo", []uint32{0xE2710002, 0xE12FFF1E}, 5, 0, 0xFFFFFFFD, cpu.FlagN},
		{"overflow", []uint32{0xE0720001, 0xE12FFF1E}, 0x7FFFFFFF, 0xFFFFFFFF, 0x80000000, cpu.FlagN | cpu.FlagV},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			memoria := core.NuevaMemoriaPlana(0x100, nil)
			for i, p := range caso.programa {
				memoria.Escribir32(uint32(i)*4, p)
			}
			bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
			if err != nil {
				t.Fatalf("DescubrirBloques: %v", err)
			}
			nuevo := func() *core.Registros {
				return &core.Registros{R: [16]uint32{1: caso.r1, 2: caso.r2, 14: 0x1000}}
			}
			regInterp := nuevo()
			correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
			regIR := nuevo()
			fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
			if fr.Motivo != FronteraSinBloque {
				t.Fatalf("frontera IR = %+v", fr)
			}
			compararEstado(t, "RSBS aislado "+caso.nombre, regIR, regInterp)
			if regIR.R[0] != caso.esperaR0 || regIR.CPSR != caso.esperaCPSR {
				t.Fatalf("r0=0x%08X CPSR=0x%08X, esperado %08X/0x%08X", regIR.R[0], regIR.CPSR, caso.esperaR0, caso.esperaCPSR)
			}
		})
	}
}

// TestBloquesLdrPcdiferencial cubre LDR a PC con interworking por el bit 0
// en ambos sentidos y verifica en el descubrimiento que el bloque termina
// con sucesor dinámico (sin destino estático inventado).
func TestBloquesLdrPcdiferencial(t *testing.T) {
	t.Run("A32 destino par", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir32(0, 0xE591F000) // ldr pc,[r1]
		memoria.Escribir32(4, 0xE12FFF1E)
		memoria.Escribir32(0x100, 0x1000)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		blk := bloques[ClaveBloque{Dir: 0}]
		if blk.Termino != TerminoIndirecto || len(blk.Sucesores) != 0 {
			t.Fatalf("bloque LDR-PC: término=%v sucesores=%v, esperado indirecto sin sucesores estáticos", blk.Termino, blk.Sucesores)
		}
		regInterp := &core.Registros{R: [16]uint32{1: 0x100}}
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		correrHastaCentinelaA32(t, it, 0x1000)
		regIR := &core.Registros{R: [16]uint32{1: 0x100}}
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || fr.Thumb || it.Thumb {
			t.Fatalf("fr=%+v thumbInterp=%v, esperado sin-bloque A32 en 0x1000", fr, it.Thumb)
		}
		compararEstado(t, "LDR-PC A32 par", regIR, regInterp)
	})
	t.Run("A32 destino impar a Thumb", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir32(0, 0xE591F000)
		memoria.Escribir32(0x100, 0x1001)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		regInterp := &core.Registros{R: [16]uint32{1: 0x100}}
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		correrHastaCentinelaA32(t, it, 0x1000)
		regIR := &core.Registros{R: [16]uint32{1: 0x100}}
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || !fr.Thumb || !it.Thumb {
			t.Fatalf("fr=%+v thumbInterp=%v, esperado sin-bloque Thumb en 0x1000", fr, it.Thumb)
		}
		compararEstado(t, "LDR-PC A32 impar", regIR, regInterp)
	})
	t.Run("Thumb destino par a ARM", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir16(0, 0xF8D1)
		memoria.Escribir16(2, 0xF000) // ldr.w pc,[r1]
		memoria.Escribir32(0x100, 0x80)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		regInterp := &core.Registros{R: [16]uint32{1: 0x100}}
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		it.Thumb = true
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete: %v", err)
		}
		regIR := &core.Registros{R: [16]uint32{1: 0x100}}
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x80 || fr.Thumb || it.Thumb {
			t.Fatalf("fr=%+v thumbInterp=%v, esperado sin-bloque ARM en 0x80", fr, it.Thumb)
		}
		compararEstado(t, "LDR-PC Thumb par", regIR, regInterp)
	})
	t.Run("Thumb destino impar", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir16(0, 0xF8D1)
		memoria.Escribir16(2, 0xF000)
		memoria.Escribir32(0x100, 0x81)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		regInterp := &core.Registros{R: [16]uint32{1: 0x100}}
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		it.Thumb = true
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete: %v", err)
		}
		regIR := &core.Registros{R: [16]uint32{1: 0x100}}
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x80 || !fr.Thumb || !it.Thumb {
			t.Fatalf("fr=%+v thumbInterp=%v, esperado sin-bloque Thumb en 0x80", fr, it.Thumb)
		}
		compararEstado(t, "LDR-PC Thumb impar", regIR, regInterp)
	})
}

// TestBloquesExtenderDiferencial cubre UXTB/SXTB/UXTH/SXTH y las formas
// acumulativas en A32 (vectores de cpu/decodificador_test.go) y Thumb-16.
func TestBloquesExtenderDiferencial(t *testing.T) {
	t.Run("A32 con acumulativos", func(t *testing.T) {
		programa := []uint32{
			0xE6EF1071, // uxtb r1,r1
			0xE6BF1071, // sxth r1,r1
			0xE6AF1071, // sxtb r1,r1
			0xE6A01071, // sxtab r1,r0,r1
			0xE6F01071, // uxtah r1,r0,r1
			0xE12FFF1E, // bx lr
		}
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{0: 0x10, 1: 0x1234FF80, 14: 0x1000}, CPSR: cpu.FlagC}
		}
		regInterp := nuevo()
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "extender A32", regIR, regInterp)
		if regIR.R[1] != 0x0000FFA0 || regIR.CPSR != cpu.FlagC {
			t.Fatalf("r1=0x%08X CPSR=0x%08X, esperado 0000FFA0 con banderas intactas", regIR.R[1], regIR.CPSR)
		}
	})
	t.Run("Thumb SXTH y UXTB", func(t *testing.T) {
		medias := []uint16{0xB208, 0xB2C8, 0x4770} // sxth r0,r1; uxtb r0,r1; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, m := range medias {
			memoria.Escribir16(uint32(i*2), m)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{1: 0x12348080, 14: 0x1001}}
		}
		regInterp := nuevo()
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		it.Thumb = true
		for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
			if pasos > 20 {
				t.Fatalf("sin centinela (PC=0x%X)", regInterp.R[15])
			}
			if err := it.Paso(); err != nil {
				t.Fatalf("paso intérprete %d: %v", pasos, err)
			}
		}
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "extender Thumb", regIR, regInterp)
		if regIR.R[0] != 0x80 {
			t.Fatalf("r0=0x%X, esperado 0x80 (uxtb final)", regIR.R[0])
		}
	})
}

// TestBloquesLdrPcCondicionalFalso (condición del crítico A10, caso 1):
// LDRNE pc con Z=1 no se ejecuta: cae a la continuación sin cambio de
// modo ni interworking espurio, con PC/Thumb/CPSR iguales al intérprete.
func TestBloquesLdrPcCondicionalFalso(t *testing.T) {
	programa := []uint32{0x1591F000, 0xE3A00007, 0xE12FFF1E} // ldrne pc,[r1]; mov r0,#7; bx lr
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	memoria.Escribir32(0x100, 0x1001) // destino impar: si saltara, cambiaría a Thumb
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	nuevo := func() *core.Registros {
		return &core.Registros{R: [16]uint32{1: 0x100, 14: 0x1000}, CPSR: cpu.FlagZ}
	}
	regInterp := nuevo()
	it := cpu.NuevoInterpretador(regInterp, memoria, nil)
	correrHastaCentinelaA32(t, it, 0x1000)
	regIR := nuevo()
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 || fr.Thumb || it.Thumb {
		t.Fatalf("fr=%+v thumbInterp=%v, esperado llegada por la caída en A32", fr, it.Thumb)
	}
	compararEstado(t, "LDRNE pc falso", regIR, regInterp)
	if regIR.R[0] != 7 || regIR.CPSR != cpu.FlagZ {
		t.Fatalf("r0=0x%X CPSR=0x%08X, esperado r0=7 CPSR=Z intacta", regIR.R[0], regIR.CPSR)
	}
}

// TestBloquesLdrbPcFrontera (condición del crítico A10, caso 2): la carga a
// PC no-palabra es frontera precisa NoSoportada —PC en la instrucción, sin
// ejecutar la carga, memoria y registros intactos salvo lo anterior del
// bloque—. El contrato es el documentado (frontera precisa/replay desde
// la entrada del bloque, DISENO §5): el intérprete, en cambio, cargaría el
// byte en PC y luego avanzaría secuencial; por eso aquí no hay comparación
// de fondo con él, solo la aserción de frontera de la IR.
func TestBloquesLdrbPcFrontera(t *testing.T) {
	programa := []uint32{0xE3A00007, 0xE5D1F000, 0xE12FFF1E} // mov r0,#7; ldrb pc,[r1]; bx lr
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	memoria.Escribir32(0x100, 0x11223344)
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	reg := &core.Registros{R: [16]uint32{1: 0x100, 14: 0x1000}}
	fr := EjecutarIR(reg, memoria, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraNoSoportada || fr.PC != 4 || !strings.Contains(fr.Mensaje, "no-palabra") {
		t.Fatalf("fr=%+v, esperado frontera no-palabra en el LDRB-PC", fr)
	}
	if reg.R[0] != 7 || reg.R[1] != 0x100 || memoria.Leer32(0x100) != 0x11223344 {
		t.Fatalf("r0=0x%X r1=0x%X mem100=0x%08X: solo lo anterior (mov) aplicado", reg.R[0], reg.R[1], memoria.Leer32(0x100))
	}
}

// TestBloquesExtenderRotacionYR15 (condición del crítico A10, caso 3):
// rotaciones ≠0 ejecutadas y los extremos Rd/Rm=15 siguiendo al
// intérprete (que escribe PC y luego avanza secuencial; Rm=15 lee el PC
// de la instrucción en ambas rutas).
func TestBloquesExtenderRotacionYR15(t *testing.T) {
	t.Run("rotacion 8 UXTB", func(t *testing.T) {
		programa := []uint32{0xE6EF1171, 0xE12FFF1E} // uxtb r1,r1,ror#8; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{1: 0x12345678, 14: 0x1000}, CPSR: cpu.FlagC}
		}
		regInterp := nuevo()
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "extender ror8", regIR, regInterp)
		if regIR.R[1] != 0x56 {
			t.Fatalf("r1=0x%X, esperado 0x56 (byte bajo tras ROR#8)", regIR.R[1])
		}
	})
	t.Run("rotacion 16 SXTH", func(t *testing.T) {
		programa := []uint32{0xE6BF1271, 0xE12FFF1E} // sxth r1,r1,ror#16; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{1: 0x12348080, 14: 0x1000}}
		}
		regInterp := nuevo()
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "extender ror16", regIR, regInterp)
		if regIR.R[1] != 0x1234 {
			t.Fatalf("r1=0x%X, esperado 0x1234 (media alta tras ROR#16)", regIR.R[1])
		}
	})
	t.Run("Rd15 escribe PC y sigue secuencial como el interprete", func(t *testing.T) {
		programa := []uint32{0xE6EFF071, 0xE3A00007, 0xE12FFF1E} // uxtb pc,r1; mov r0,#7; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{1: 0xAB, 14: 0x1000}}
		}
		regInterp := nuevo()
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "extender Rd=PC", regIR, regInterp)
		if regIR.R[0] != 7 {
			t.Fatalf("r0=0x%X, esperado 7 (el PC escrito por extender no desvía en ninguna ruta)", regIR.R[0])
		}
	})
	t.Run("Rm15 lee el PC de la instruccion", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x200, nil)
		memoria.Escribir32(0x00, 0xEA00003F)  // b +0xFC -> 0x104
		memoria.Escribir32(0x104, 0xE6EF007F) // uxtb r0,pc
		memoria.Escribir32(0x108, 0xE12FFF1E) // bx lr
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{14: 0x1000}}
		}
		regInterp := nuevo()
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "extender Rm=PC", regIR, regInterp)
		if regIR.R[0] != 0x04 {
			t.Fatalf("r0=0x%X, esperado 0x04 (byte bajo del PC 0x104)", regIR.R[0])
		}
	})
}

// TestBloquesBlxRegistroDiferencial cubre BLX por registro con enlace de
// LR e interworking por el bit 0, en A32 (par/impar) y una cadena Thumb
// completa BLX→BX LR→caída ejecutada en ambas rutas.
func TestBloquesBlxRegistroDiferencial(t *testing.T) {
	t.Run("A32 par e impar", func(t *testing.T) {
		for _, caso := range []struct {
			nombre string
			r1     uint32
			thumb  bool
		}{{"par", 0x100, false}, {"impar", 0x101, true}} {
			memoria := core.NuevaMemoriaPlana(0x400, nil)
			memoria.Escribir32(0, 0xE12FFF31)     // blx r1
			memoria.Escribir32(4, 0xE12FFF1E)     // bx lr (caída, no alcanzada aquí)
			memoria.Escribir32(0x100, 0xE12FFF1E) // destino: bx lr
			bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
			if err != nil {
				t.Fatalf("DescubrirBloques: %v", err)
			}
			blk := bloques[ClaveBloque{Dir: 0}]
			if blk.Termino != TerminoIndirecto || len(blk.Sucesores) != 0 {
				t.Fatalf("bloque BLX-reg: término=%v sucesores=%v, esperado indirecto sin inventar destino", blk.Termino, blk.Sucesores)
			}
			regInterp := &core.Registros{R: [16]uint32{1: caso.r1}}
			it := cpu.NuevoInterpretador(regInterp, memoria, nil)
			if err := it.Paso(); err != nil {
				t.Fatalf("paso intérprete: %v", err)
			}
			regIR := &core.Registros{R: [16]uint32{1: caso.r1}}
			fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
			if fr.Motivo != FronteraSinBloque || fr.PC != 0x100 || fr.Thumb != caso.thumb || it.Thumb != caso.thumb {
				t.Fatalf("fr=%+v thumbInterp=%v, esperado sin-bloque en 0x100 thumb=%v", fr, it.Thumb, caso.thumb)
			}
			compararEstado(t, "BLX-reg A32 "+caso.nombre, regIR, regInterp)
			if regIR.R[14] != 4 {
				t.Fatalf("LR=0x%X, esperado 4 (PC+4 enlazado)", regIR.R[14])
			}
		}
	})
	t.Run("Thumb cadena con retorno", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir16(0, 0x4788)     // blx r1
		memoria.Escribir16(2, 0x2007)     // movs r0,#7 (caída)
		memoria.Escribir16(4, 0x4770)     // bx lr
		memoria.Escribir16(0x100, 0x2005) // destino: movs r0,#5
		memoria.Escribir16(0x102, 0x4770) // bx lr
		// Descubrimiento por tramos: el destino dinámico y la caída no son
		// sucesores estáticos, así que se fusionan los tres orígenes.
		bloques := map[ClaveBloque]*Bloque{}
		for _, entrada := range []ClaveBloque{{Dir: 0, Thumb: true}, {Dir: 2, Thumb: true}, {Dir: 0x100, Thumb: true}} {
			parcial, err := DescubrirBloques(memoria, entrada, 4096)
			if err != nil {
				t.Fatalf("DescubrirBloques %s: %v", entrada, err)
			}
			for k, v := range parcial {
				bloques[k] = v
			}
		}
		nuevo := func() *core.Registros { return &core.Registros{R: [16]uint32{1: 0x101}} }
		regInterp := nuevo()
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		it.Thumb = true
		for paso := 0; paso < 3; paso++ { // blx, movs#5, bx lr -> PC=2
			if err := it.Paso(); err != nil {
				t.Fatalf("paso intérprete %d: %v", paso, err)
			}
		}
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 3)
		if fr.Motivo != FronteraLimite || fr.PC != 2 || !fr.Thumb || fr.Instrucciones != 3 {
			t.Fatalf("fr=%+v, esperado límite en la caída (PC=2) tras 3 instrucciones", fr)
		}
		compararEstado(t, "BLX-reg cadena Thumb", regIR, regInterp)
		if regIR.R[0] != 5 || regIR.R[14] != 3 || !it.Thumb {
			t.Fatalf("r0=0x%X LR=0x%X thumbInterp=%v, esperado r0=5 LR=3 thumb", regIR.R[0], regIR.R[14], it.Thumb)
		}
	})
	t.Run("Thumb par a ARM", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir16(0, 0x4788)
		memoria.Escribir32(0x80, 0xE12FFF1E)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		regInterp := &core.Registros{R: [16]uint32{1: 0x80}}
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		it.Thumb = true
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete: %v", err)
		}
		regIR := &core.Registros{R: [16]uint32{1: 0x80}}
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x80 || fr.Thumb || it.Thumb {
			t.Fatalf("fr=%+v thumbInterp=%v, esperado sin-bloque ARM en 0x80", fr, it.Thumb)
		}
		compararEstado(t, "BLX-reg Thumb par", regIR, regInterp)
		if regIR.R[14] != 3 {
			t.Fatalf("LR=0x%X, esperado 3 (retorno Thumb con bit 0)", regIR.R[14])
		}
	})
}

// TestBloquesMulMlaDiferencial cubre MUL/MLA con banderas de S (solo N/Z,
// C/V intactos como en el intérprete) y el caso Rd==Rm/Ra en MLA.
func TestBloquesMulMlaDiferencial(t *testing.T) {
	t.Run("A32 mul muls mla", func(t *testing.T) {
		programa := []uint32{
			0xE0000291, // mul r0,r1,r2
			0xE0130291, // muls r3,r1,r2
			0xE0243291, // mla r4,r1,r2,r3
			0xE12FFF1E, // bx lr
		}
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{1: 6, 2: 7, 14: 0x1000}, CPSR: cpu.FlagC | cpu.FlagV}
		}
		regInterp := nuevo()
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "MUL/MLA A32", regIR, regInterp)
		if regIR.R[0] != 42 || regIR.R[3] != 42 || regIR.R[4] != 84 || regIR.CPSR != cpu.FlagC|cpu.FlagV {
			t.Fatalf("r0=%d r3=%d r4=%d CPSR=0x%X, esperado 42/42/84 con C|V intactas", regIR.R[0], regIR.R[3], regIR.R[4], regIR.CPSR)
		}
	})
	t.Run("MLA Rd igual Rm y Ra", func(t *testing.T) {
		programa := []uint32{0xE0211291, 0xE12FFF1E} // mla r1,r1,r2,r1; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{1: 6, 2: 7, 14: 0x1000}}
		}
		regInterp := nuevo()
		correrHastaCentinelaA32(t, cpu.NuevoInterpretador(regInterp, memoria, nil), 0x1000)
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "MLA Rd=Rm=Ra", regIR, regInterp)
		if regIR.R[1] != 48 {
			t.Fatalf("r1=%d, esperado 48 (6*7+6 leído antes de escribir)", regIR.R[1])
		}
	})
	t.Run("Thumb MULS", func(t *testing.T) {
		medias := []uint16{0x4348, 0x4770} // muls r0,r1,r0; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, m := range medias {
			memoria.Escribir16(uint32(i*2), m)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		nuevo := func() *core.Registros {
			return &core.Registros{R: [16]uint32{0: 7, 1: 6, 14: 0x1001}, CPSR: cpu.FlagV}
		}
		regInterp := nuevo()
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		it.Thumb = true
		for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
			if pasos > 20 {
				t.Fatalf("sin centinela (PC=0x%X)", regInterp.R[15])
			}
			if err := it.Paso(); err != nil {
				t.Fatalf("paso intérprete %d: %v", pasos, err)
			}
		}
		regIR := nuevo()
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque {
			t.Fatalf("frontera IR = %+v", fr)
		}
		compararEstado(t, "MULS Thumb", regIR, regInterp)
		if regIR.R[0] != 42 || regIR.CPSR != cpu.FlagV {
			t.Fatalf("r0=%d CPSR=0x%X, esperado 42 con V intacta", regIR.R[0], regIR.CPSR)
		}
	})
}

// fusionarBloques une descubrimientos por tramos (destinos dinámicos).
func fusionarBloques(t *testing.T, memoria *core.MemoriaPlana, entradas ...ClaveBloque) map[ClaveBloque]*Bloque {
	t.Helper()
	out := map[ClaveBloque]*Bloque{}
	for _, entrada := range entradas {
		parcial, err := DescubrirBloques(memoria, entrada, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques %s: %v", entrada, err)
		}
		for k, v := range parcial {
			out[k] = v
		}
	}
	return out
}

// TestBloquesTbbTbhDiferencial cubre las tablas Thumb-2 TBB/TBH con Rn=PC
// y Rn por registro, más TBB como última instrucción de un IT.
func TestBloquesTbbTbhDiferencial(t *testing.T) {
	correrThumb := func(t *testing.T, nombre string, regInterp *core.Registros, memInterp *core.MemoriaPlana) {
		t.Helper()
		it := cpu.NuevoInterpretador(regInterp, memInterp, nil)
		it.Thumb = true
		for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
			if pasos > 50 {
				t.Fatalf("%s: sin centinela (PC=0x%X)", nombre, regInterp.R[15])
			}
			if err := it.Paso(); err != nil {
				t.Fatalf("%s: paso intérprete %d: %v", nombre, pasos, err)
			}
		}
	}
	t.Run("TBB registro indice 1", func(t *testing.T) {
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			// movw r0,#0x100; movs r1,#1; tbb [r0,r1]; en 0x1C: movs r2,#7; bx lr
			for i, m := range []uint16{0xF240, 0x1000, 0x2101, 0xE8D0, 0xF001} {
				mem.Escribir16(uint32(i*2), m)
			}
			mem.Escribir16(0x1C, 0x2207)
			mem.Escribir16(0x1E, 0x4770)
			mem.Escribir8(0x101, 9) // entrada 1: destino PC+4(0xA)+18=0x1C
			return mem, &core.Registros{R: [16]uint32{14: 0x1001}}
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques := fusionarBloques(t, memIR, ClaveBloque{Dir: 0, Thumb: true}, ClaveBloque{Dir: 0x1C, Thumb: true})
		correrThumb(t, "TBB", regInterp, memInterp)
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
			t.Fatalf("fr=%+v", fr)
		}
		compararEstado(t, "TBB registro", regIR, regInterp)
		if regIR.R[2] != 7 {
			t.Fatalf("r2=0x%X, esperado 7 (destino de tabla)", regIR.R[2])
		}
	})
	t.Run("TBH PC indice 1", func(t *testing.T) {
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			// tbh [pc,r1] en 0; tabla de medias en 4: [2,5,...]
			mem.Escribir16(0, 0xE8DF)
			mem.Escribir16(2, 0xF011)
			mem.Escribir16(4, 0x0002)  // entrada 0 -> 4+4=8
			mem.Escribir16(6, 0x0005)  // entrada 1 -> 4+10=14
			mem.Escribir16(8, 0x2207)  // movs r2,#7 (destino 0)
			mem.Escribir16(10, 0x4770) // bx lr
			mem.Escribir16(14, 0x2209) // movs r2,#9 (destino 1)
			mem.Escribir16(16, 0x4770) // bx lr
			return mem, &core.Registros{R: [16]uint32{1: 1, 14: 0x1001}}
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques := fusionarBloques(t, memIR, ClaveBloque{Dir: 0, Thumb: true}, ClaveBloque{Dir: 8, Thumb: true}, ClaveBloque{Dir: 14, Thumb: true})
		correrThumb(t, "TBH", regInterp, memInterp)
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
			t.Fatalf("fr=%+v", fr)
		}
		compararEstado(t, "TBH PC", regIR, regInterp)
		if regIR.R[2] != 9 {
			t.Fatalf("r2=0x%X, esperado 9 (entrada 1 de la tabla)", regIR.R[2])
		}
	})
	t.Run("TBB ultima de IT tomado y no tomado", func(t *testing.T) {
		for _, caso := range []struct {
			nombre   string
			movs     uint16
			esperaR2 uint32
		}{
			{"condicion verdadera", 0x2000, 9},
			{"condicion falsa", 0x2001, 7},
		} {
			// movs r0,#imm; it eq; tbb [r3,r1]; movs r2,#7; bx; destino: movs r2,#9; bx
			// Tabla en r3=0x100: byte0=1 -> destino pcOp(8)+2=10?? pcOp=addr TBB(4)+4=8; entrada 1 -> 8+2=10
			// Layout: 0 movs,2 it,4 tbb,8 movs r2#7,10 bx,12 movs r2#9,14 bx
			// Con entrada 1 el destino es 10 (el BX): ajustamos entrada=2 -> 12.
			medias := []uint16{caso.movs, 0xBF08, 0xE8D3, 0xF001, 0x2207, 0x4770, 0x2209, 0x4770}
			crear := func() (*core.MemoriaPlana, *core.Registros) {
				mem := core.NuevaMemoriaPlana(0x400, nil)
				for i, m := range medias {
					mem.Escribir16(uint32(i*2), m)
				}
				mem.Escribir8(0x100, 2)
				return mem, &core.Registros{R: [16]uint32{1: 0, 3: 0x100, 14: 0x1001}}
			}
			memInterp, regInterp := crear()
			memIR, regIR := crear()
			bloques := fusionarBloques(t, memIR, ClaveBloque{Dir: 0, Thumb: true}, ClaveBloque{Dir: 8, Thumb: true}, ClaveBloque{Dir: 12, Thumb: true})
			correrThumb(t, caso.nombre, regInterp, memInterp)
			fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
			if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
				t.Fatalf("%s: fr=%+v", caso.nombre, fr)
			}
			compararEstado(t, "TBB bajo IT "+caso.nombre, regIR, regInterp)
			if regIR.R[2] != caso.esperaR2 {
				t.Fatalf("%s: r2=0x%X, esperado %d", caso.nombre, regIR.R[2], caso.esperaR2)
			}
		}
	})
}

// TestBloquesLdrdStrdDiferencial reutiliza los vectores Thumb-2 verificados
// de cpu/ampliado4_test.go (STRD + LDRD con desplazamiento 8).
func TestBloquesLdrdStrdDiferencial(t *testing.T) {
	medias := []uint16{
		0xF240, 0x1000, // movw r0,#0x100
		0xF240, 0x0111, // movw r1,#0x11
		0xF240, 0x0222, // movw r2,#0x22
		0xE940, 0x1202, // strd r1,r2,[r0,#8]
		0xF240, 0x0100, // movw r1,#0
		0xF240, 0x0200, // movw r2,#0
		0xE9C0, 0x3402, // ldrd r3,r4,[r0,#8]
		0xDF00, // svc #0 (frontera en ambas rutas)
		0x4770, // bx lr (cierra el bloque tras el SVC para el descubrimiento)
	}
	crear := func() *core.MemoriaPlana {
		mem := core.NuevaMemoriaPlana(0x400, nil)
		for i, m := range medias {
			mem.Escribir16(uint32(i*2), m)
		}
		return mem
	}
	memInterp, memIR := crear(), crear()
	bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	regInterp := &core.Registros{}
	it := cpu.NuevoInterpretador(regInterp, memInterp, nil)
	it.Thumb = true
	for pasos := 0; regInterp.R[15] != 0x1C; pasos++ {
		if pasos > 50 {
			t.Fatalf("sin llegar al SVC (PC=0x%X)", regInterp.R[15])
		}
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete %d: %v", pasos, err)
		}
	}
	regIR := &core.Registros{}
	fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
	if fr.Motivo != FronteraSVC || fr.PC != 0x1C {
		t.Fatalf("fr=%+v, esperado frontera SVC en 0x1C", fr)
	}
	compararEstado(t, "LDRD/STRD", regIR, regInterp)
	if memIR.Leer32(0x108) != 0x11 || memIR.Leer32(0x10C) != 0x22 || regIR.R[3] != 0x11 || regIR.R[4] != 0x22 {
		t.Fatalf("mem108=0x%X mem10C=0x%X r3=0x%X r4=0x%X", memIR.Leer32(0x108), memIR.Leer32(0x10C), regIR.R[3], regIR.R[4])
	}
}

// TestBloquesCoprocDiferencial: el coproc del intérprete solo emite un
// evento y continúa; en la IR es no-op secuencial (la divergencia es solo
// el evento de diagnóstico, que el ejecutor IR no emite).
func TestBloquesCoprocDiferencial(t *testing.T) {
	medias := []uint16{0xEEB8, 0xF000, 0x4770} // coproc (0xF000EEB8); bx lr
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for i, m := range medias {
		memoria.Escribir16(uint32(i*2), m)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	nuevo := func() *core.Registros {
		return &core.Registros{R: [16]uint32{0: 0x55, 14: 0x1001}, CPSR: cpu.FlagC}
	}
	regInterp := nuevo()
	it := cpu.NuevoInterpretador(regInterp, memoria, nil)
	it.Thumb = true
	for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
		if pasos > 20 {
			t.Fatalf("sin centinela (PC=0x%X)", regInterp.R[15])
		}
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete %d: %v", pasos, err)
		}
	}
	regIR := nuevo()
	fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
	if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
		t.Fatalf("frontera IR = %+v", fr)
	}
	compararEstado(t, "coproc noop", regIR, regInterp)
}

// TestBloquesBlxPcDiferencial es la condición pre-enchufe 3 del crítico
// A11 (incierta por lectura): BLX con Rm=15 se ejecuta en ambas rutas —
// A32 lee PC+8, Thumb PC+4 alineado— con enlace LR y modo resultantes.
func TestBloquesBlxPcDiferencial(t *testing.T) {
	t.Run("A32 BLX pc", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir32(0, 0xE12FFF3F) // blx pc -> PC+8 = 8
		memoria.Escribir32(8, 0xE12FFF1E) // bx lr (destino, no ejecutado aquí)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		regInterp := &core.Registros{}
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete: %v", err)
		}
		regIR := &core.Registros{}
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 8 || fr.Thumb || it.Thumb {
			t.Fatalf("fr=%+v thumbInterp=%v, esperado sin-bloque en 8 A32", fr, it.Thumb)
		}
		compararEstado(t, "BLX pc A32", regIR, regInterp)
		if regIR.R[14] != 4 {
			t.Fatalf("LR=0x%X, esperado 4", regIR.R[14])
		}
	})
	t.Run("Thumb BLX pc", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir16(0, 0x47F8)     // blx pc -> (PC+4)&^1 = 4
		memoria.Escribir32(4, 0xE12FFF1E) // bx lr en ARM (destino, no ejecutado)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		regInterp := &core.Registros{}
		it := cpu.NuevoInterpretador(regInterp, memoria, nil)
		it.Thumb = true
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete: %v", err)
		}
		regIR := &core.Registros{}
		fr := EjecutarIR(regIR, memoria, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 4 || fr.Thumb || it.Thumb {
			t.Fatalf("fr=%+v thumbInterp=%v, esperado sin-bloque ARM en 4", fr, it.Thumb)
		}
		compararEstado(t, "BLX pc Thumb", regIR, regInterp)
		if regIR.R[14] != 3 {
			t.Fatalf("LR=0x%X, esperado 3 (retorno Thumb con bit 0)", regIR.R[14])
		}
	})
}

// TestBloquesTablaMitadDeIT (condición del crítico A12, caso 1): una tabla
// TBB/TBH que NO es la última instrucción de un bloque IT es error duro de
// descubrimiento, igual que SVC-en-IT: partir la secuencia perdería el
// ITSTATE y la siguiente instrucción se ejecutaría sin condición.
func TestBloquesTablaMitadDeIT(t *testing.T) {
	for _, caso := range []struct {
		nombre  string
		segunda uint16
	}{
		{"TBB", 0xF001},
		{"TBH", 0xF011},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			// movs r0,#0; ITE EQ (2 instr); tbb/tbh [r3,r1] (1ª, no última); movs r2,#7; bx lr
			medias := []uint16{0x2000, 0xBF0C, 0xE8D3, caso.segunda, 0x2207, 0x4770}
			memoria := core.NuevaMemoriaPlana(0x400, nil)
			for i, m := range medias {
				memoria.Escribir16(uint32(i*2), m)
			}
			bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
			if err == nil || !strings.Contains(err.Error(), "mitad de bloque IT") {
				t.Fatalf("err = %v, esperado error duro por tabla en mitad de IT", err)
			}
			if bloques != nil {
				t.Fatalf("con error de descubrimiento no debe haber bloques ejecutables, hay %d", len(bloques))
			}
		})
	}
}

// TestBloquesLdrdStrdSegundaFueraDeRango (condición del crítico A12,
// caso 2): con la segunda palabra fuera de rango, la frontera es precisa
// —ni la primera palabra se escribe (STRD) ni se cargan registros
// (LDRD)—; el rango completo se chequea antes de tocar nada, igual que
// comprobarRangoMemoria en el intérprete.
func TestBloquesLdrdStrdSegundaFueraDeRango(t *testing.T) {
	t.Run("LDRD", func(t *testing.T) {
		programa := []uint32{0xE1C120D0, 0xE12FFF1E}  // ldrd r2,r3,[r1]; bx lr
		memoria := core.NuevaMemoriaPlana(0x104, nil) // 2ª palabra en 0x104 fuera
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		memoria.Escribir32(0x100, 0x11223344)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		reg := &core.Registros{R: [16]uint32{1: 0x100, 2: 0xAAAA, 3: 0xBBBB, 14: 0x1000}}
		fr := EjecutarIR(reg, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraNoSoportada || fr.PC != 0 || !strings.Contains(fr.Mensaje, "fuera de rango") {
			t.Fatalf("fr=%+v, esperado parada antes del LDRD", fr)
		}
		if reg.R[2] != 0xAAAA || reg.R[3] != 0xBBBB || memoria.Leer32(0x100) != 0x11223344 {
			t.Fatalf("r2=0x%X r3=0x%X mem100=0x%08X: todo intacto obligatoriamente", reg.R[2], reg.R[3], memoria.Leer32(0x100))
		}
		it := cpu.NuevoInterpretador(&core.Registros{R: [16]uint32{1: 0x100, 2: 0xAAAA, 3: 0xBBBB, 14: 0x1000}}, memoria, nil)
		if err := it.Paso(); err == nil {
			t.Fatal("el intérprete también debe fallar el rango completo antes de cargar")
		}
	})
	t.Run("STRD", func(t *testing.T) {
		programa := []uint32{0xE1C120F0, 0xE12FFF1E} // strd r2,r3,[r1]; bx lr
		memoria := core.NuevaMemoriaPlana(0x104, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		memoria.Escribir32(0x100, 0xCAFEBABE)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		reg := &core.Registros{R: [16]uint32{1: 0x100, 2: 0xAA, 3: 0xBB, 14: 0x1000}}
		fr := EjecutarIR(reg, memoria, bloques, ClaveBloque{Dir: 0}, 100)
		if fr.Motivo != FronteraNoSoportada || fr.PC != 0 || !strings.Contains(fr.Mensaje, "fuera de rango") {
			t.Fatalf("fr=%+v, esperado parada antes del STRD", fr)
		}
		if memoria.Leer32(0x100) != 0xCAFEBABE {
			t.Fatalf("mem100=0x%08X: la primera palabra tampoco debió escribirse", memoria.Leer32(0x100))
		}
		it := cpu.NuevoInterpretador(&core.Registros{R: [16]uint32{1: 0x100, 2: 0xAA, 3: 0xBB, 14: 0x1000}}, memoria, nil)
		if err := it.Paso(); err == nil {
			t.Fatal("el intérprete también debe fallar el rango completo antes de almacenar")
		}
		if memoria.Leer32(0x100) != 0xCAFEBABE {
			t.Fatalf("el intérprete tocó mem100 pese al error: 0x%08X", memoria.Leer32(0x100))
		}
	})
}

// TestBloquesTbhDesalineadoYFueraDeRango (condición del crítico A12,
// caso 3): TBH con base impar lee la entrada desalineada igual que el
// intérprete (Leer16 por bytes de core.MemoriaPlana); con la tabla fuera
// de rango manda lo documentado en DISENO §6 (frontera precisa en la IR,
// Leer16=0 con salto a pcOp en el intérprete) y el test fija ambas
// conductas reales sin inventar criterio nuevo.
func TestBloquesTbhDesalineadoYFueraDeRango(t *testing.T) {
	t.Run("base impar coincide", func(t *testing.T) {
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			// tbh [r3,r1] en 0 (r3=0x101 impar, r1=1: entrada en 0x103 = 5)
			mem.Escribir16(0, 0xE8D3)
			mem.Escribir16(2, 0xF011)
			mem.Escribir16(4, 0x2207)  // movs r2,#7 (caída)
			mem.Escribir16(6, 0x4770)  // bx lr
			mem.Escribir16(14, 0x2209) // movs r2,#9 (destino: pcOp 4 + 2*5 = 14)
			mem.Escribir16(16, 0x4770) // bx lr
			mem.Escribir16(0x103, 0x0005)
			return mem, &core.Registros{R: [16]uint32{1: 1, 3: 0x101, 14: 0x1001}}
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques := fusionarBloques(t, memIR,
			ClaveBloque{Dir: 0, Thumb: true}, ClaveBloque{Dir: 4, Thumb: true}, ClaveBloque{Dir: 14, Thumb: true})
		it := cpu.NuevoInterpretador(regInterp, memInterp, nil)
		it.Thumb = true
		for pasos := 0; regInterp.R[15] != 0x1000; pasos++ {
			if pasos > 50 {
				t.Fatalf("sin centinela (PC=0x%X)", regInterp.R[15])
			}
			if err := it.Paso(); err != nil {
				t.Fatalf("paso intérprete %d: %v", pasos, err)
			}
		}
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraSinBloque || fr.PC != 0x1000 {
			t.Fatalf("fr=%+v", fr)
		}
		compararEstado(t, "TBH base impar", regIR, regInterp)
		if regIR.R[2] != 9 {
			t.Fatalf("r2=0x%X, esperado 9 (entrada desalineada leída igual)", regIR.R[2])
		}
	})
	t.Run("tabla fuera de rango", func(t *testing.T) {
		crear := func() (*core.MemoriaPlana, *core.Registros) {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			mem.Escribir16(0, 0xE8D3)
			mem.Escribir16(2, 0xF011) // tbh [r3,r1]
			// r3=0x3FE dentro de la memoria de 0x400: entrada 1 en 0x400 (fuera)
			return mem, &core.Registros{R: [16]uint32{1: 1, 3: 0x3FE, 14: 0x1001}}
		}
		memInterp, regInterp := crear()
		memIR, regIR := crear()
		bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		// IR: frontera precisa antes de leer, registros intactos.
		fr := EjecutarIR(regIR, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		if fr.Motivo != FronteraNoSoportada || fr.PC != 0 || !strings.Contains(fr.Mensaje, "fuera de rango") {
			t.Fatalf("fr=%+v, esperado parada antes del TBH", fr)
		}
		if regIR.R[1] != 1 || regIR.R[3] != 0x3FE {
			t.Fatalf("registros tocados en la frontera: r1=0x%X r3=0x%X", regIR.R[1], regIR.R[3])
		}
		// Intérprete: Leer16 fuera de rango devuelve 0 y salta a pcOp+0=4.
		it := cpu.NuevoInterpretador(regInterp, memInterp, nil)
		it.Thumb = true
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete: %v", err)
		}
		if regInterp.R[15] != 4 {
			t.Fatalf("intérprete PC=0x%X, esperado 4 (pcOp con entrada 0)", regInterp.R[15])
		}
	})
}

// TestConexionBlxSvcVentana fija la garantía (b) de A17: una ventana con
// BLX por registro Y SVC nunca se ejecuta en IR desde el punto de
// conexión (error en ambos wrappers, registros intactos); cada op por
// separado sí puede ejecutarse por esa vía.
func TestConexionBlxSvcVentana(t *testing.T) {
	// cbz r0,+2 -> blx; svc #5; bx; blx r1; bx
	medias := []uint16{0xB109, 0xDF05, 0x4770, 0x4788, 0x4770}
	memoria := core.NuevaMemoriaPlana(0x200, nil)
	for i, m := range medias {
		memoria.Escribir16(uint32(i*2), m)
	}
	entrada := ClaveBloque{Dir: 0, Thumb: true}
	if bloques, err := DescubrirParaEjecucion(memoria, entrada, 4096, 4096); err == nil || bloques != nil ||
		!strings.Contains(err.Error(), "BLX por registro y SVC") {
		t.Fatalf("DescubrirParaEjecucion: bloques=%v err=%v, esperado rechazo BLX+SVC", bloques, err)
	}
	// El descubrimiento de bajo nivel sí funciona (es el análisis), pero el
	// ejecutor de conexión debe negarse sin tocar los registros.
	bloques, err := DescubrirBloques(memoria, entrada, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques (bajo nivel): %v", err)
	}
	reg := &core.Registros{R: [16]uint32{1: 0x101, 14: 0x1001}, CPSR: cpu.FlagC}
	antes := *reg
	if _, err := EjecutarParaEjecucion(reg, memoria, bloques, entrada, 100); err == nil ||
		!strings.Contains(err.Error(), "BLX por registro y SVC") {
		t.Fatalf("EjecutarParaEjecucion err=%v, esperado rechazo BLX+SVC", err)
	}
	if reg.R != antes.R || reg.CPSR != antes.CPSR {
		t.Fatalf("registros tocados pese al rechazo: %+v", reg)
	}

	t.Run("BLX sin SVC ejecuta por conexion", func(t *testing.T) {
		mem := core.NuevaMemoriaPlana(0x400, nil)
		mem.Escribir16(0, 0x4788)     // blx r1
		mem.Escribir16(2, 0x2007)     // movs r0,#7 (caída)
		mem.Escribir16(4, 0x4770)     // bx lr
		mem.Escribir16(0x100, 0x2005) // destino: movs r0,#5
		mem.Escribir16(0x102, 0x4770) // bx lr
		fusionados := fusionarBloques(t, mem, entrada, ClaveBloque{Dir: 2, Thumb: true}, ClaveBloque{Dir: 0x100, Thumb: true})
		reg := &core.Registros{R: [16]uint32{1: 0x101}}
		fr, err := EjecutarParaEjecucion(reg, mem, fusionados, entrada, 3)
		if err != nil {
			t.Fatalf("EjecutarParaEjecucion BLX sin SVC: %v", err)
		}
		if fr.Motivo != FronteraLimite || fr.PC != 2 || reg.R[0] != 5 {
			t.Fatalf("fr=%+v r0=0x%X, esperado límite en la caída con r0=5", fr, reg.R[0])
		}
	})
	t.Run("SVC sin BLX ejecuta por conexion", func(t *testing.T) {
		mem := core.NuevaMemoriaPlana(0x200, nil)
		mem.Escribir16(0, 0xDF05) // svc #5
		mem.Escribir16(2, 0x4770) // bx lr
		bloques, err := DescubrirParaEjecucion(mem, entrada, 4096, 4096)
		if err != nil {
			t.Fatalf("DescubrirParaEjecucion SVC solo: %v", err)
		}
		reg := &core.Registros{}
		fr, err := EjecutarParaEjecucion(reg, mem, bloques, entrada, 100)
		if err != nil {
			t.Fatalf("EjecutarParaEjecucion SVC solo: %v", err)
		}
		if fr.Motivo != FronteraSVC || fr.Servicio != 5 || fr.PC != 0 {
			t.Fatalf("fr=%+v, esperado frontera SVC#5 en 0", fr)
		}
	})
}

func clavesDe(bloques map[ClaveBloque]*Bloque) []ClaveBloque {
	out := make([]ClaveBloque, 0, len(bloques))
	for k := range bloques {
		out = append(out, k)
	}
	return out
}
