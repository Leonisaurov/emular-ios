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

	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: false}, 0)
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
	fr := EjecutarIR(regIR, bloques, ClaveBloque{Dir: 0}, 10000)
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
			bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 0)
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
			fr := EjecutarIR(regIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 1000)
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
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 0)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	blk := bloques[ClaveBloque{Dir: 0}]
	if blk.Termino != TerminoSVC || blk.Servicio != 5 {
		t.Fatalf("bloque: término=%v servicio=%d, esperado svc#5", blk.Termino, blk.Servicio)
	}

	regIR := &core.Registros{}
	fr := EjecutarIR(regIR, bloques, ClaveBloque{Dir: 0}, 100)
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
// (LDR) se descubre pero no se ejecuta: parada exacta en su PC.
func TestBloquesFallbackNoSoportada(t *testing.T) {
	programa := []uint32{0xE3A00C01, 0xE5910000, 0xE12FFF1E} // mov r0,#0x100; ldr r1,[r0]; bx lr
	memoria := core.NuevaMemoriaPlana(0x200, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 0)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	if got := Resumen(bloques).NoSoportadas; got != 1 {
		t.Fatalf("NoSoportadas = %d, esperado 1 (el LDR)", got)
	}
	regIR := &core.Registros{}
	regIR.R[1] = 0xEE
	fr := EjecutarIR(regIR, bloques, ClaveBloque{Dir: 0}, 100)
	if fr.Motivo != FronteraNoSoportada || fr.PC != 4 || regIR.R[1] != 0xEE || regIR.R[15] != 4 {
		t.Fatalf("frontera IR = %+v r1=0x%X, esperado parada en el LDR (4) sin tocar r1", fr, regIR.R[1])
	}
	regInterp := &core.Registros{}
	regInterp.R[1] = 0xEE
	interp := cpu.NuevoInterpretador(regInterp, memoria, nil)
	if err := interp.Paso(); err != nil {
		t.Fatalf("paso intérprete: %v", err)
	}
	compararEstado(t, "fallback LDR (tras MOV)", regIR, regInterp)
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

	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0x20DC8, Thumb: true}, 0)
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
	_, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 0)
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
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 0)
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

	if _, err := DescubrirBloquesConLimites(memoria, ClaveBloque{Dir: 0}, 0, 64); err == nil ||
		!strings.Contains(err.Error(), "maxInstrsPorBloque=64") {
		t.Fatalf("err = %v, esperado error al exceder maxInstrsPorBloque=64 en el sled", err)
	}
	bloques, err := DescubrirBloquesConLimites(memoria, ClaveBloque{Dir: 0}, 0, 4096)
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

	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0x20DC8, Thumb: true}, 0)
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
	fr := EjecutarIR(regIR, bloques, ClaveBloque{Dir: 0x20DC8, Thumb: true}, 3)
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
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 0)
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
	fr := EjecutarIR(regIR, bloques, ClaveBloque{Dir: 0}, 100)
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
			bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 0)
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
			fr := EjecutarIR(regIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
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

func clavesDe(bloques map[ClaveBloque]*Bloque) []ClaveBloque {
	out := make([]ClaveBloque, 0, len(bloques))
	for k := range bloques {
		out = append(out, k)
	}
	return out
}
