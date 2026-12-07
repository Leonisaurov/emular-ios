package cpu

import (
	"errors"
	"strings"
	"testing"

	"nucleo/core"
)

// Todas las palabras están escritas a mano en hexadecimal, sin funciones
// auxiliares de ensamblado: así se comprueba también la decodificación.
const (
	movR0Const42        uint32 = 0xE3A0002A // MOV r0, #42
	movsR0Const42       uint32 = 0xE3B0002A // MOVS r0, #42
	movR0ConstRotado    uint32 = 0xE3A004FF // MOV r0, #0xFF000000 (ROR #8)
	movsR0ConstRotado   uint32 = 0xE3B004FF // MOVS r0, #0xFF000000 (ROR #8)
	movR1DesdeR0        uint32 = 0xE1A01000 // MOV r1, r0
	movR0DesdeR1LSL2    uint32 = 0xE1A00101 // MOV r0, r1, LSL #2
	movR0DesdeR1RRX     uint32 = 0xE1A00061 // MOV r0, r1, RRX
	addR2DesdeR0R1      uint32 = 0xE0802001 // ADD r2, r0, r1
	addsR2DesdeR0R1     uint32 = 0xE0902001 // ADDS r2, r0, r1
	subR3DesdeR2Const1  uint32 = 0xE2423001 // SUB r3, r2, #1
	subsR3DesdeR2Const1 uint32 = 0xE2523001 // SUBS r3, r2, #1
	cmpR0ConR1          uint32 = 0xE1500001 // CMP r0, r1
	cmpR0Con0           uint32 = 0xE3500000 // CMP r0, #0
	saltoBMas8          uint32 = 0xEA000001 // B  (PC+8+4)
	saltoBLASiMismo     uint32 = 0xEBFFFFFE // BL (PC+8-8)
	ldrR4DesdeR0Mas4    uint32 = 0xE5904004 // LDR r4, [r0, #4]
	strR4EnR0Mas8       uint32 = 0xE5804008 // STR r4, [r0, #8]
	ldrR4DesdeR0Menos4  uint32 = 0xE5104004 // LDR r4, [r0, #-4]
	andR0R0R0           uint32 = 0xE0000000 // AND r0, r0, r0 (no soportado)
	moveqR0Const42      uint32 = 0x03A0002A // MOVEQ r0, #42 (condición no AL)

	thumbMovR0DesdeR1  uint16 = 0x4608 // MOV r0, r1
	thumbMovsR0Const42 uint16 = 0x202A // MOVS r0, #42
	thumbThumb2        uint16 = 0xF7F0 // prefijo Thumb-2 no soportado
	thumbLslsR0R0      uint16 = 0x0000 // LSLS r0, r0, #0 (no soportado)
)

func nuevoEscenario(t *testing.T, palabras ...uint32) (*Interpretador, *core.RegistroEventos, *core.MemoriaPlana) {
	t.Helper()
	return nuevoEscenarioTamano(t, 0x200, palabras...)
}

func nuevoEscenarioTamano(t *testing.T, tamano uint32, palabras ...uint32) (*Interpretador, *core.RegistroEventos, *core.MemoriaPlana) {
	t.Helper()
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(tamano, eventos)
	for posicion, palabra := range palabras {
		memoria.Escribir32(uint32(posicion)*4, palabra)
	}
	interpretador := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	return interpretador, eventos, memoria
}

func comprobarRegistro(t *testing.T, registros *core.Registros, indice uint8, esperado uint32) {
	t.Helper()
	if obtenido := registros.R[indice]; obtenido != esperado {
		t.Fatalf("R[%d] = 0x%08X, esperado 0x%08X", indice, obtenido, esperado)
	}
}

func TestMovInmediatoYRegistro(t *testing.T) {
	i, eventos, _ := nuevoEscenario(t, movR0Const42, movR1DesdeR0)

	if err := i.Paso(); err != nil {
		t.Fatalf("MOV inmediato: %v", err)
	}
	comprobarRegistro(t, i.Registros, 0, 42)
	comprobarRegistro(t, i.Registros, 15, 4)

	if err := i.Paso(); err != nil {
		t.Fatalf("MOV registro: %v", err)
	}
	comprobarRegistro(t, i.Registros, 1, 42)
	comprobarRegistro(t, i.Registros, 15, 8)

	if eventos.Cantidad() != 0 {
		t.Fatalf("eventos inesperados: %+v", eventos.Eventos())
	}
}

func TestMovInmediatoRotadoYFlags(t *testing.T) {
	i, _, _ := nuevoEscenario(t, movR0ConstRotado, movsR0ConstRotado)

	if err := i.Paso(); err != nil {
		t.Fatalf("MOV con rotación: %v", err)
	}
	comprobarRegistro(t, i.Registros, 0, 0xFF000000)
	if i.Registros.CPSR != 0 {
		t.Fatalf("MOV sin S modificó CPSR: 0x%08X", i.Registros.CPSR)
	}

	if err := i.Paso(); err != nil {
		t.Fatalf("MOVS con rotación: %v", err)
	}
	comprobarRegistro(t, i.Registros, 0, 0xFF000000)
	if i.Registros.CPSR&FlagN == 0 || i.Registros.CPSR&FlagZ != 0 {
		t.Fatalf("MOVS con rotación: CPSR = 0x%08X, esperado N=1 Z=0", i.Registros.CPSR)
	}
	if i.Registros.CPSR&FlagC == 0 {
		t.Fatalf("MOVS con rotación distinta de cero debe fijar C: CPSR = 0x%08X", i.Registros.CPSR)
	}
}

func TestAddYSub(t *testing.T) {
	i, _, _ := nuevoEscenario(t, addR2DesdeR0R1, subR3DesdeR2Const1)
	i.Registros.R[0] = 3
	i.Registros.R[1] = 5

	if err := i.Paso(); err != nil {
		t.Fatalf("ADD: %v", err)
	}
	comprobarRegistro(t, i.Registros, 2, 8)

	if err := i.Paso(); err != nil {
		t.Fatalf("SUB: %v", err)
	}
	comprobarRegistro(t, i.Registros, 3, 7)
	comprobarRegistro(t, i.Registros, 15, 8)
	if i.Registros.CPSR != 0 {
		t.Fatalf("ADD/SUB sin S modificaron CPSR: 0x%08X", i.Registros.CPSR)
	}
}

func TestAddsYSubsActualizanFlags(t *testing.T) {
	i, _, _ := nuevoEscenario(t, addsR2DesdeR0R1, subsR3DesdeR2Const1)
	i.Registros.R[0] = 0x7FFFFFFF
	i.Registros.R[1] = 1

	if err := i.Paso(); err != nil {
		t.Fatalf("ADDS: %v", err)
	}
	comprobarRegistro(t, i.Registros, 2, 0x80000000)
	// 0x7FFFFFFF + 1 desborda con signo (N=1, V=1), pero no genera
	// acarreo sin signo: el resultado 0x80000000 cabe en 32 bits (C=0).
	esperado := FlagN | FlagV
	if i.Registros.CPSR != esperado {
		t.Fatalf("ADDS: CPSR = 0x%08X, esperado 0x%08X", i.Registros.CPSR, esperado)
	}

	if err := i.Paso(); err != nil {
		t.Fatalf("SUBS: %v", err)
	}
	comprobarRegistro(t, i.Registros, 3, 0x7FFFFFFF)
	if i.Registros.CPSR != FlagC|FlagV {
		t.Fatalf("SUBS: CPSR = 0x%08X, esperado C|V", i.Registros.CPSR)
	}
}

func TestCmpBanderas(t *testing.T) {
	casos := []struct {
		nombre   string
		a, b     uint32
		palabra  uint32
		esperado uint32
	}{
		{"iguales", 5, 5, cmpR0ConR1, FlagZ | FlagC},
		{"menor", 1, 2, cmpR0ConR1, FlagN},
		{"desborde por signo", 0x80000000, 1, cmpR0ConR1, FlagC | FlagV},
		{"inmediato cero", 0, 0, cmpR0Con0, FlagZ | FlagC},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			i, _, _ := nuevoEscenario(t, caso.palabra)
			i.Registros.R[0] = caso.a
			i.Registros.R[1] = caso.b

			if err := i.Paso(); err != nil {
				t.Fatalf("CMP: %v", err)
			}
			if i.Registros.CPSR != caso.esperado {
				t.Fatalf("CPSR = 0x%08X, esperado 0x%08X", i.Registros.CPSR, caso.esperado)
			}
			comprobarRegistro(t, i.Registros, 15, 4)
		})
	}
}

func TestSaltos(t *testing.T) {
	t.Run("B con desplazamiento positivo", func(t *testing.T) {
		i, _, _ := nuevoEscenario(t, saltoBMas8)
		if err := i.Paso(); err != nil {
			t.Fatalf("B: %v", err)
		}
		comprobarRegistro(t, i.Registros, 15, 0x0C)
		comprobarRegistro(t, i.Registros, 14, 0) // B no toca LR
	})

	t.Run("BL guarda la dirección de retorno", func(t *testing.T) {
		i, _, _ := nuevoEscenarioTamano(t, 0x100, 0, 0, 0, 0, saltoBLASiMismo)
		i.Registros.R[15] = 0x10
		if err := i.Paso(); err != nil {
			t.Fatalf("BL: %v", err)
		}
		comprobarRegistro(t, i.Registros, 14, 0x14)
		comprobarRegistro(t, i.Registros, 15, 0x10)
	})
}

func TestLdrYStr(t *testing.T) {
	i, _, memoria := nuevoEscenario(t, ldrR4DesdeR0Mas4, strR4EnR0Mas8, ldrR4DesdeR0Menos4)
	i.Registros.R[0] = 0x40
	memoria.Escribir32(0x44, 0xDEADBEEF)
	memoria.Escribir32(0x3C, 0x12345678)

	if err := i.Paso(); err != nil {
		t.Fatalf("LDR: %v", err)
	}
	comprobarRegistro(t, i.Registros, 4, 0xDEADBEEF)

	if err := i.Paso(); err != nil {
		t.Fatalf("STR: %v", err)
	}
	if obtenido := memoria.Leer32(0x48); obtenido != 0xDEADBEEF {
		t.Fatalf("STR escribió 0x%08X, esperado 0xDEADBEEF", obtenido)
	}

	if err := i.Paso(); err != nil {
		t.Fatalf("LDR con desplazamiento negativo: %v", err)
	}
	comprobarRegistro(t, i.Registros, 4, 0x12345678)
	comprobarRegistro(t, i.Registros, 15, 12)
}

func TestPopPCInterworking(t *testing.T) {
	for _, caso := range []struct {
		nombre   string
		destino  uint32
		thumbOut bool
		pcOut    uint32
	}{
		{"a ARM", 0x00000750, false, 0x00000750},
		{"a Thumb", 0x00000751, true, 0x00000750},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			i, _, memoria := nuevoEscenario(t)
			memoria.Escribir16(0, 0xBD00) // POP {pc}
			i.Thumb = true
			i.Registros.R[13] = 0x100
			memoria.Escribir32(0x100, caso.destino)
			if err := i.Paso(); err != nil {
				t.Fatalf("POP {pc}: %v", err)
			}
			if i.Thumb != caso.thumbOut || i.Registros.R[15] != caso.pcOut {
				t.Fatalf("thumb=%v pc=0x%X, esperado thumb=%v pc=0x%X",
					i.Thumb, i.Registros.R[15], caso.thumbOut, caso.pcOut)
			}
		})
	}
}

func TestTSTRegistroBanderas(t *testing.T) {
	i, _, memoria := nuevoEscenario(t)
	memoria.Escribir32(0, 0xE1120001) // TST r2, r1
	i.Registros.R[1] = 0xE
	i.Registros.R[2] = 8
	i.Registros.CPSR = 0x60000000 // banderas viejas: N=1,Z=1
	if err := i.Paso(); err != nil {
		t.Fatalf("TST: %v", err)
	}
	if i.Registros.CPSR&FlagZ != 0 || i.Registros.CPSR&FlagN != 0 {
		t.Fatalf("CPSR = 0x%X después de TST r2(8), r1(0xE)", i.Registros.CPSR)
	}
}

func TestSaltoPorTablaADDPC(t *testing.T) {
	i, _, memoria := nuevoEscenario(t)
	// 0x908FF101 = addls pc, pc, r1, lsl #2 (verificado con capstone).
	memoria.Escribir32(0, 0x908FF101)
	i.Registros.R[1] = 3
	i.Registros.CPSR = 0x60000000 // LS/Z cumple (0x9 = LS con Z=1)
	if err := i.Paso(); err != nil {
		t.Fatalf("ADD pc: %v", err)
	}
	// PC operando = 0 + 8; destino = 8 + r1*4 = 20.
	if i.Registros.R[15] != 20 {
		t.Fatalf("PC = 0x%X, esperado 0x14", i.Registros.R[15])
	}
}

func TestInstruccionNoImplementada(t *testing.T) {
	i, eventos, _ := nuevoEscenario(t, 0xFF000000) // condición 0xF: no soportada
	i.Registros.R[0] = 0x11

	if err := i.Paso(); !errors.Is(err, ErrNoImplementado) {
		t.Fatalf("Paso devolvió %v, esperado ErrNoImplementado", err)
	}
	comprobarRegistro(t, i.Registros, 0, 0x11)
	comprobarRegistro(t, i.Registros, 15, 4)
	lista := eventos.Eventos()
	if len(lista) != 1 || lista[0].Categoria != "no-implementado" {
		t.Fatalf("eventos = %+v, esperado uno de categoría no-implementado", lista)
	}
}

func TestCondicionA32(t *testing.T) {
	t.Run("no cumplida es NOP", func(t *testing.T) {
		i, eventos, _ := nuevoEscenario(t, moveqR0Const42)
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso devolvió %v, esperado nil", err)
		}
		comprobarRegistro(t, i.Registros, 0, 0)
		comprobarRegistro(t, i.Registros, 15, 4)
		if eventos.Cantidad() != 0 {
			t.Fatalf("eventos inesperados: %+v", eventos.Eventos())
		}
	})

	t.Run("cumplida ejecuta", func(t *testing.T) {
		i, _, _ := nuevoEscenario(t, moveqR0Const42)
		i.Registros.CPSR = FlagZ
		if err := i.Paso(); err != nil {
			t.Fatalf("Paso devolvió %v, esperado nil", err)
		}
		comprobarRegistro(t, i.Registros, 0, 42)
		comprobarRegistro(t, i.Registros, 15, 4)
	})
}

func TestMemoriaFueraDeRango(t *testing.T) {
	t.Run("captura fuera de rango", func(t *testing.T) {
		i, eventos, _ := nuevoEscenarioTamano(t, 0x40)
		i.Registros.R[15] = 0x1000

		if err := i.Paso(); !errors.Is(err, ErrFueraDeRango) {
			t.Fatalf("Paso devolvió %v, esperado ErrFueraDeRango", err)
		}
		comprobarRegistro(t, i.Registros, 15, 0x1004)
		lista := eventos.Eventos()
		if len(lista) != 1 || lista[0].Categoria != "memoria" {
			t.Fatalf("eventos = %+v, esperado uno de categoría memoria", lista)
		}
	})

	t.Run("carga fuera de rango", func(t *testing.T) {
		i, eventos, _ := nuevoEscenarioTamano(t, 0x40, ldrR4DesdeR0Mas4)
		i.Registros.R[0] = 0x3C // 0x3C + 4 = 0x40, justo fuera

		if err := i.Paso(); !errors.Is(err, ErrFueraDeRango) {
			t.Fatalf("Paso devolvió %v, esperado ErrFueraDeRango", err)
		}
		comprobarRegistro(t, i.Registros, 4, 0)
		comprobarRegistro(t, i.Registros, 15, 4)
		if eventos.Cantidad() != 1 || eventos.Eventos()[0].Categoria != "memoria" {
			t.Fatalf("eventos = %+v", eventos.Eventos())
		}
	})

	t.Run("carga desalineada permitida en ARMv7", func(t *testing.T) {
		i, eventos, _ := nuevoEscenario(t, ldrR4DesdeR0Mas4)
		i.Registros.R[0] = 0x41

		if err := i.Paso(); err != nil {
			t.Fatalf("Paso devolvió %v, esperado nil (ARMv7 permite LDR desalineado)", err)
		}
		if eventos.Cantidad() != 1 || eventos.Eventos()[0].Categoria != "memoria" {
			t.Fatalf("eventos = %+v", eventos.Eventos())
		}
		if !strings.Contains(eventos.Eventos()[0].Mensaje, "desalineado permitido") {
			t.Fatalf("evento = %+v", eventos.Eventos()[0])
		}
	})
}

func TestThumbMov16Bits(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x40, eventos)
	memoria.Escribir16(0, thumbMovR0DesdeR1)
	memoria.Escribir16(2, thumbMovsR0Const42)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Thumb = true
	i.Registros.R[1] = 7

	if err := i.Paso(); err != nil {
		t.Fatalf("MOV Thumb registro: %v", err)
	}
	comprobarRegistro(t, i.Registros, 0, 7)
	comprobarRegistro(t, i.Registros, 15, 2)

	if err := i.Paso(); err != nil {
		t.Fatalf("MOVS Thumb inmediato: %v", err)
	}
	comprobarRegistro(t, i.Registros, 0, 42)
	comprobarRegistro(t, i.Registros, 15, 4)
	if i.Registros.CPSR&(FlagN|FlagZ) != 0 {
		t.Fatalf("MOVS Thumb con 42 fijó banderas inesperadas: 0x%08X", i.Registros.CPSR)
	}
	if eventos.Cantidad() != 0 {
		t.Fatalf("eventos inesperados: %+v", eventos.Eventos())
	}
}

func TestThumb2NoImplementado(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x40, eventos)
	memoria.Escribir16(0, thumbThumb2)
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Thumb = true

	if err := i.Paso(); !errors.Is(err, ErrNoImplementado) {
		t.Fatalf("Paso devolvió %v, esperado ErrNoImplementado", err)
	}
	comprobarRegistro(t, i.Registros, 15, 4) // descarta las dos medias palabras
	if eventos.Cantidad() != 1 || eventos.Eventos()[0].Categoria != "no-implementado" {
		t.Fatalf("eventos = %+v", eventos.Eventos())
	}
}

func TestThumb16NoImplementado(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x40, eventos)
	memoria.Escribir16(0, 0xDE00) // UDF
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Thumb = true

	if err := i.Paso(); !errors.Is(err, ErrNoImplementado) {
		t.Fatalf("Paso devolvió %v, esperado ErrNoImplementado", err)
	}
	comprobarRegistro(t, i.Registros, 15, 2)
}

func TestThumb16DesplazamientoInmediato(t *testing.T) {
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x40, eventos)
	memoria.Escribir16(0, thumbLslsR0R0) // LSLS r0, r0, #0
	i := NuevoInterpretador(&core.Registros{}, memoria, eventos)
	i.Thumb = true
	i.Registros.R[0] = 7

	if err := i.Paso(); err != nil {
		t.Fatalf("LSLS Thumb: %v", err)
	}
	comprobarRegistro(t, i.Registros, 0, 7)
	comprobarRegistro(t, i.Registros, 15, 2)
}

func TestDesplazamientoDeRegistro(t *testing.T) {
	i, _, _ := nuevoEscenario(t, movR0DesdeR1LSL2)
	i.Registros.R[1] = 3
	if err := i.Paso(); err != nil {
		t.Fatalf("MOV LSL: %v", err)
	}
	comprobarRegistro(t, i.Registros, 0, 12)

	i2, _, _ := nuevoEscenario(t, movR0DesdeR1RRX)
	i2.Registros.R[1] = 1
	i2.Registros.CPSR = FlagC
	if err := i2.Paso(); err != nil {
		t.Fatalf("MOV RRX: %v", err)
	}
	comprobarRegistro(t, i2.Registros, 0, 0x80000000)
	if i2.Registros.CPSR&FlagC == 0 {
		t.Fatalf("RRX debía dejar C=1 al desplazar un bit 1: 0x%08X", i2.Registros.CPSR)
	}
}

// Un campo de registro fuera del banco (p. ej. LDRD con Rd=15, que ARM
// declara UNPREDICTABLE) no debe indexar fuera de R y tumbar el emulador.
func TestEjecutarMemoriaRegistroFueraDelBanco(t *testing.T) {
	eventos := &core.RegistroEventos{}
	i := NuevoInterpretador(&core.Registros{}, core.NuevaMemoriaPlana(0x100, eventos), eventos)
	instr := &Instruccion{Operacion: OperacionLDR, Rd: 16, Rn: 0, Tamano: 4, Valida: true}
	if err := i.ejecutarMemoria(instr, 0); err != ErrNoImplementado {
		t.Fatalf("err = %v, esperado ErrNoImplementado", err)
	}
}
