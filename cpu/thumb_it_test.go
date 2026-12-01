package cpu

import (
	"testing"

	"nucleo/core"
)

func nuevoThumbIT(t *testing.T, instrucciones ...uint16) (*Interpretador, *core.MemoriaPlana) {
	t.Helper()
	memoria := core.NuevaMemoriaPlana(0x100, nil)
	for indice, instruccion := range instrucciones {
		memoria.Escribir16(uint32(indice*2), instruccion)
	}
	interpretador := NuevoInterpretador(&core.Registros{}, memoria, nil)
	interpretador.Thumb = true
	return interpretador, memoria
}

func TestThumbITCondicionHI(t *testing.T) {
	for _, caso := range []struct {
		nombre string
		cpsr   uint32
		espera uint32
	}{
		{"no tomado", 0, 0},
		{"tomado", FlagC, 1},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			i, _ := nuevoThumbIT(t, 0xBF88, 0x2001) // IT HI; MOVS r0, #1
			i.Registros.CPSR = caso.cpsr

			if err := i.Paso(); err != nil {
				t.Fatalf("IT HI: %v", err)
			}
			if estado := leerEstadoIT(i.Registros.CPSR); estado != 0x88 {
				t.Fatalf("estado IT tras IT HI = 0x%02X, esperado 0x88", estado)
			}
			if err := i.Paso(); err != nil {
				t.Fatalf("instrucción IT: %v", err)
			}
			if i.Registros.R[0] != caso.espera {
				t.Fatalf("r0 = %d, esperado %d", i.Registros.R[0], caso.espera)
			}
			if estado := leerEstadoIT(i.Registros.CPSR); estado != 0 {
				t.Fatalf("estado IT no se limpió al terminar el bloque: 0x%02X", estado)
			}
			if i.Registros.R[15] != 4 {
				t.Fatalf("PC = 0x%X, esperado 4", i.Registros.R[15])
			}
		})
	}
}

func TestThumbITEInvierteCondicion(t *testing.T) {
	for _, caso := range []struct {
		nombre   string
		cpsr     uint32
		esperaR0 uint32
		esperaR2 uint32
	}{
		{"EQ", FlagZ, 0x11, 0x22},
		{"NE", 0, 0xAA, 0x33},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			// ITE EQ; MOV r0, r1; MOV r2, r3.
			i, _ := nuevoThumbIT(t, 0xBF0C, 0x4608, 0x461A)
			i.Registros.CPSR = caso.cpsr
			i.Registros.R[0], i.Registros.R[1] = 0xAA, 0x11
			i.Registros.R[2], i.Registros.R[3] = 0x22, 0x33

			for paso := 0; paso < 3; paso++ {
				if err := i.Paso(); err != nil {
					t.Fatalf("paso %d: %v", paso, err)
				}
			}
			if i.Registros.R[0] != caso.esperaR0 || i.Registros.R[2] != caso.esperaR2 {
				t.Fatalf("registros tras ITE: r0=0x%X r2=0x%X, esperado r0=0x%X r2=0x%X",
					i.Registros.R[0], i.Registros.R[2], caso.esperaR0, caso.esperaR2)
			}
			if estado := leerEstadoIT(i.Registros.CPSR); estado != 0 {
				t.Fatalf("estado IT no se limpió al terminar el bloque: 0x%02X", estado)
			}
		})
	}
}

func TestEstadoITEnCPSRPreservaBanderas(t *testing.T) {
	const original = FlagN | FlagC | 0x10
	estado := escribirEstadoIT(original, 0x9C)
	if obtenido := leerEstadoIT(estado); obtenido != 0x9C {
		t.Fatalf("estado IT = 0x%02X, esperado 0x9C", obtenido)
	}
	if estado&(FlagN|FlagC) != FlagN|FlagC || estado&0x10 == 0 {
		t.Fatalf("escritura IT alteró banderas/estado no relacionado: CPSR=0x%08X", estado)
	}
	if obtenido := escribirEstadoIT(estado, 0); obtenido != original {
		t.Fatalf("limpiar IT da CPSR=0x%08X, esperado 0x%08X", obtenido, original)
	}
}

func TestThumb2MULSinAcumulador(t *testing.T) {
	const palabra = uint32(0xF302FB03) // MUL.W r3, r3, r2 del lector TGA del IPA
	instruccion := (&Decodificador{Thumb: true}).Decodificar(palabra)
	if !instruccion.Valida || instruccion.Operacion != OperacionMUL ||
		instruccion.Rd != 3 || instruccion.Rm != 3 || instruccion.Rs != 2 {
		t.Fatalf("MUL.W decodificado como %+v", instruccion)
	}

	i, _ := nuevoThumbIT(t, 0xFB03, 0xF302)
	i.Registros.R[3], i.Registros.R[2] = 64, 64
	if err := i.Paso(); err != nil {
		t.Fatalf("MUL.W: %v", err)
	}
	if i.Registros.R[3] != 4096 {
		t.Fatalf("MUL.W produjo %d (0x%X), esperado 4096 (0x1000)",
			i.Registros.R[3], i.Registros.R[3])
	}
}

func TestThumb2MLAConAcumulador(t *testing.T) {
	const palabra = uint32(0x4102FB03) // MLA r1, r3, r2, r4
	instruccion := (&Decodificador{Thumb: true}).Decodificar(palabra)
	if !instruccion.Valida || instruccion.Operacion != OperacionMLA ||
		instruccion.Rd != 1 || instruccion.Rm != 3 || instruccion.Rs != 2 || instruccion.Ra != 4 {
		t.Fatalf("MLA decodificado como %+v", instruccion)
	}

	i, _ := nuevoThumbIT(t, 0xFB03, 0x4102)
	i.Registros.R[3], i.Registros.R[2], i.Registros.R[4] = 64, 64, 7
	if err := i.Paso(); err != nil {
		t.Fatalf("MLA: %v", err)
	}
	if i.Registros.R[1] != 4103 {
		t.Fatalf("MLA produjo %d, esperado 4103", i.Registros.R[1])
	}
}

// Un salto que abandona un bloque IT debe limpiar ITSTATE: si el destino se
// ejecuta con el estado del bloque anterior, instrucciones normales como
// `ldr r3,[r3]` se vuelven condicionales y dejan el registro intacto.
func TestThumbSaltoLimpiaEstadoIT(t *testing.T) {
	i, _ := nuevoThumbIT(t, 0x2001) // MOVS r0, #1
	// Estado IT residual EQ (mask 3) y Z=0: sin limpieza la instrucción
	// no se ejecutaría.
	i.Registros.CPSR = escribirEstadoIT(0, 0x03)
	i.pcTrasPaso = 0x100
	i.hayTrasPaso = true

	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if i.Registros.R[0] != 1 {
		t.Fatalf("r0 = %d, la instrucción se saltó por ITSTATE residual", i.Registros.R[0])
	}
	if estado := leerEstadoIT(i.Registros.CPSR); estado != 0 {
		t.Fatalf("estado IT tras el salto = 0x%02X, esperado 0", estado)
	}
}

// STMNE con S=1 (0x18C06823): btPoolAllocator usa esta forma para guardar el
// bloque de registros de usuario. Sin soporte el arranque de sio2 se detenía.
func TestBloqueUsuarioSinPCRestaura(t *testing.T) {
	dec := (&Decodificador{}).Decodificar(0x18C06823)
	if !dec.Valida || dec.Operacion != OperacionSTM {
		t.Fatalf("STMNE ^ decodificado como %+v", dec)
	}
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	memoria.Escribir32(0, 0x18C06823)
	i := NuevoInterpretador(&core.Registros{}, memoria, nil)
	i.Registros.R[0] = 0x100
	i.Registros.R[1] = 0x11
	i.Registros.R[5] = 0x55
	i.Registros.R[11] = 0xBB
	i.Registros.R[13] = 0xDD
	i.Registros.R[14] = 0xEE
	if err := i.Paso(); err != nil {
		t.Fatalf("STMNE ^: %v", err)
	}
	if memoria.Leer32(0x104) != 0x11 || memoria.Leer32(0x108) != 0x55 ||
		memoria.Leer32(0x10C) != 0xBB || memoria.Leer32(0x110) != 0xDD ||
		memoria.Leer32(0x114) != 0xEE {
		t.Fatalf("bloque guardado = %X %X %X %X %X",
			memoria.Leer32(0x104), memoria.Leer32(0x108), memoria.Leer32(0x10C),
			memoria.Leer32(0x110), memoria.Leer32(0x114))
	}
}
