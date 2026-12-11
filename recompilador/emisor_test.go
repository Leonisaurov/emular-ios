package recompilador

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"nucleo/core"
	"nucleo/cpu"
)

// scriptNodeA14 instancia el módulo, carga el marco (regs en 0.., CPSR en
// 64), ejecuta run() y vuelca el marco como JSON por stdout.
const scriptNodeA14 = `
const fs = require('fs');
const [wasmPath, framePath] = process.argv.slice(2);
const frame = JSON.parse(fs.readFileSync(framePath, 'utf8'));
const bytes = fs.readFileSync(wasmPath);
WebAssembly.instantiate(bytes, {}).then(({ instance }) => {
  const dv = new DataView(instance.exports.memory.buffer);
  frame.regs.forEach((v, i) => dv.setUint32(i * 4, v >>> 0, true));
  dv.setUint32(64, frame.cpsr >>> 0, true);
  for (const [a, v] of Object.entries(frame.datos || {})) dv.setUint32(+a, v >>> 0, true);
  instance.exports.run();
  const regs = [];
  for (let i = 0; i < 16; i++) regs.push(dv.getUint32(i * 4, true));
  const mem = {};
  for (const a of (frame.addrs || [])) mem[String(a)] = dv.getUint32(a, true);
  console.log(JSON.stringify({ regs, cpsr: dv.getUint32(64, true), mem }));
}).catch((e) => { console.error(String(e)); process.exit(1); });
`

type marcoJSON struct {
	Regs  [16]uint32        `json:"regs"`
	CPSR  uint32            `json:"cpsr"`
	Addrs []uint32          `json:"addrs,omitempty"`
	Datos map[string]uint32 `json:"datos,omitempty"`
}

type marcoSalida struct {
	Regs [16]uint32        `json:"regs"`
	CPSR uint32            `json:"cpsr"`
	Mem  map[string]uint32 `json:"mem"`
}

// ejecutarWASMNode emite el módulo, lo corre en Node y devuelve el marco final.
func ejecutarWASMNode(t *testing.T, modulo []byte, inicial *core.Registros, addrs []uint32, datos map[uint32]uint32) marcoSalida {
	t.Helper()
	dir := t.TempDir()
	rutaWasm := filepath.Join(dir, "mod.wasm")
	rutaMarco := filepath.Join(dir, "marco.json")
	rutaScript := filepath.Join(dir, "correr.js")
	if err := os.WriteFile(rutaWasm, modulo, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rutaScript, []byte(scriptNodeA14), 0o644); err != nil {
		t.Fatal(err)
	}
	datosJSON := map[string]uint32{}
	for dir, valor := range datos {
		datosJSON[fmt.Sprint(dir)] = valor
	}
	entrada := marcoJSON{Regs: inicial.R, CPSR: inicial.CPSR, Addrs: addrs, Datos: datosJSON}
	datosMarco, _ := json.Marshal(entrada)
	if err := os.WriteFile(rutaMarco, datosMarco, 0o644); err != nil {
		t.Fatal(err)
	}
	salida, err := exec.Command("node", rutaScript, rutaWasm, rutaMarco).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("node falló: %v stderr=%s", err, ee.Stderr)
		}
		t.Fatalf("ejecutar node: %v", err)
	}
	var marco marcoSalida
	if err := json.Unmarshal(bytes.TrimSpace(salida), &marco); err != nil {
		t.Fatalf("JSON de node inválido (%q): %v", salida, err)
	}
	return marco
}

// ejecutarIRReferencia corre EjecutarIR sobre una copia del estado inicial
// y devuelve el marco esperado (r15 se iguala al inicial: en el ABI WASM
// el PC no es resultado, vive en el id de bloque).
func ejecutarIRReferencia(t *testing.T, bloques map[ClaveBloque]*Bloque, entrada ClaveBloque, inicial *core.Registros) marcoJSON {
	t.Helper()
	return ejecutarIRReferenciaMem(t, bloques, entrada, inicial, nil)
}

// ejecutarIRReferenciaMem es la referencia con memoria real (casos de pila
// y memoria, donde EjecutarIR necesita la memoria clonada).
func ejecutarIRReferenciaMem(t *testing.T, bloques map[ClaveBloque]*Bloque, entrada ClaveBloque, inicial *core.Registros, memoria core.Memoria32) marcoJSON {
	t.Helper()
	copia := *inicial
	EjecutarIR(&copia, memoria, bloques, entrada, 100000)
	return marcoJSON{Regs: copia.R, CPSR: copia.CPSR}
}

func compararMarco(t *testing.T, nombre string, wasm marcoSalida, esperado marcoJSON, inicial *core.Registros) {
	t.Helper()
	esperado.Regs[15] = inicial.R[15] // el PC no es resultado en el ABI
	for i := 0; i < 15; i++ {
		if wasm.Regs[i] != esperado.Regs[i] {
			t.Fatalf("%s: r%d WASM=0x%08X EjecutarIR=0x%08X", nombre, i, wasm.Regs[i], esperado.Regs[i])
		}
	}
	if wasm.CPSR != esperado.CPSR {
		t.Fatalf("%s: CPSR WASM=0x%08X EjecutarIR=0x%08X", nombre, wasm.CPSR, esperado.CPSR)
	}
}

// TestEmitirWASMNodeBloques ejecuta en Node los tres bloques exigidos por
// A14 (recto aritmético/lógico, bucle CBZ y condicional IT) y compara el
// marco final contra EjecutarIR, con los mismos registros/banderas.
func TestEmitirWASMNodeBloques(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	t.Run("recto aritmetico A32", func(t *testing.T) {
		programa := []uint32{
			0xE3010234, // movw r0,#0x1234
			0xE34A0BCD, // movt r0,#0xABCD
			0xE0B10002, // adcs r0,r1,r2
			0xE2713005, // rsbs r3,r1,#5
			0xE31100F0, // tst r1,#0xF0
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
		inicial := &core.Registros{R: [16]uint32{0: 0xDEAD0000, 1: 3, 2: 10, 14: 0x1000}, CPSR: cpu.FlagC}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
		compararMarco(t, "recto A32", wasm, esperado, inicial)
	})
	t.Run("bucle CBZ Thumb", func(t *testing.T) {
		medias := []uint16{0xB110, 0x2007, 0x2101, 0x4770, 0x2202, 0x4770} // cbz r0,+4; movs r0,#7; movs r1,#1; bx; movs r2,#2; bx
		memoria := core.NuevaMemoriaPlana(0x200, nil)
		for i, m := range medias {
			memoria.Escribir16(uint32(i*2), m)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{0: 0, 14: 0x1001}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial)
		compararMarco(t, "bucle CBZ", wasm, esperado, inicial)
		if wasm.Regs[2] != 2 {
			t.Fatalf("r2=0x%X, esperado 2 (rama CBZ tomada en ambas rutas)", wasm.Regs[2])
		}
	})
	t.Run("condicional IT", func(t *testing.T) {
		for _, caso := range []struct {
			nombre string
			movs   uint16
			espera uint32
		}{
			{"tomado", 0x2000, 7},
			{"no tomado", 0x2001, 1},
		} {
			medias := []uint16{caso.movs, 0xBF08, 0x2007, 0x4770} // movs r0,#imm; it eq; moveq r0,#7; bx lr
			memoria := core.NuevaMemoriaPlana(0x100, nil)
			for i, m := range medias {
				memoria.Escribir16(uint32(i*2), m)
			}
			bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
			if err != nil {
				t.Fatalf("DescubrirBloques: %v", err)
			}
			inicial := &core.Registros{R: [16]uint32{14: 0x1001}}
			modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
			if err != nil {
				t.Fatalf("EmitirWASM: %v", err)
			}
			wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
			esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial)
			compararMarco(t, "IT "+caso.nombre, wasm, esperado, inicial)
			if wasm.Regs[0] != caso.espera {
				t.Fatalf("%s: r0=0x%X, esperado %d", caso.nombre, wasm.Regs[0], caso.espera)
			}
		}
	})
}

// correrMemoriaA32 ejecuta un programa A32 de memoria por EjecutarIR (con
// memoria clonada) y por el módulo WASM en Node, comparando registros,
// CPSR, las palabras pedidas y la palabra de estado (68).
func correrMemoriaA32(t *testing.T, nombre string, programa []uint32, inicial *core.Registros, datos map[uint32]uint32, addrs []uint32, tamanoMem uint32, estadoEsperado uint32) marcoSalida {
	t.Helper()
	crear := func() *core.MemoriaPlana {
		mem := core.NuevaMemoriaPlana(tamanoMem, nil)
		for i, p := range programa {
			mem.Escribir32(uint32(i)*4, p)
		}
		for dir, valor := range datos {
			mem.Escribir32(dir, valor)
		}
		return mem
	}
	memIR := crear()
	bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("%s: DescubrirBloques: %v", nombre, err)
	}
	modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
	if err != nil {
		t.Fatalf("%s: EmitirWASM: %v", nombre, err)
	}
	regEsperado := *inicial
	EjecutarIR(&regEsperado, memIR, bloques, ClaveBloque{Dir: 0}, 100000)
	wasm := ejecutarWASMNode(t, modulo, inicial, append(append([]uint32{}, addrs...), 68, 72), datos)
	compararMarco(t, nombre, wasm, marcoJSON{Regs: regEsperado.R, CPSR: regEsperado.CPSR}, inicial)
	for _, dir := range addrs {
		if got, want := wasm.Mem[fmt.Sprint(dir)], memIR.Leer32(dir); got != want {
			t.Fatalf("%s: mem[0x%X] WASM=0x%08X esperado=0x%08X", nombre, dir, got, want)
		}
		// Centinelas: toda dirección presetada (datos) debe quedar intacta
		// en la ruta WASM (las escrituras van a direcciones no presetadas).
		if preset, esSentinela := datos[dir]; esSentinela {
			if got := wasm.Mem[fmt.Sprint(dir)]; got != preset {
				t.Fatalf("%s: centinela mem[0x%X] tocada en WASM: 0x%08X, preset 0x%08X", nombre, dir, got, preset)
			}
		}
	}
	if got := wasm.Mem["68"]; got != estadoEsperado {
		t.Fatalf("%s: estado en marco = %d, esperado %d", nombre, got, estadoEsperado)
	}
	return wasm
}

// TestEmitirWASMMemoria cubre los diferenciales de memoria exigidos en A15:
// carga con writeback, store con la base en el registro destino y acceso
// fuera de rango en frontera precisa (estado=1, sin tocar nada más).
func TestEmitirWASMMemoria(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	t.Run("LDR con writeback", func(t *testing.T) {
		// ldr r0,[r1,#4]! ; bx lr (centinelas en 0x100 y 0x108 intactas)
		correrMemoriaA32(t, "LDR writeback",
			[]uint32{0xE5B10004, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{1: 0x100, 14: 0x1000}},
			map[uint32]uint32{0x100: 0x11111111, 0x104: 0xCAFEBABE, 0x108: 0x22222222},
			[]uint32{0x104, 0x100, 0x108}, 0x400, 0)
	})
	t.Run("STR base igual a destino", func(t *testing.T) {
		// str r0,[r0,#4] ; bx lr  (Rn == Rd == r0; centinelas 0x100/0x108)
		correrMemoriaA32(t, "STR base=destino",
			[]uint32{0xE5810004, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{0: 0x100, 14: 0x1000}},
			map[uint32]uint32{0x100: 0xDEAD0001, 0x108: 0x22222222},
			[]uint32{0x104, 0x100, 0x108}, 0x400, 0)
	})
	t.Run("offset por registro desplazado", func(t *testing.T) {
		// ldr r0,[r1,r2,lsl#2] ; bx lr  (r1=0x100, r2=4 -> [0x110]; centinelas)
		correrMemoriaA32(t, "LDR offset registro",
			[]uint32{0xE7910102, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{1: 0x100, 2: 4, 14: 0x1000}},
			map[uint32]uint32{0x100: 0x11111111, 0x108: 0x22222222, 0x110: 0x0BADF00D},
			[]uint32{0x110, 0x100, 0x108}, 0x400, 0)
	})
	t.Run("fuera de rango para antes", func(t *testing.T) {
		// ldr r0,[r1,#4] con r1=0x20000: fuera de la memoria del módulo (1 pág.)
		wasm := correrMemoriaA32(t, "fuera de rango",
			[]uint32{0xE5910004, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{0: 0xDEAD, 1: 0x20000, 14: 0x1000}},
			map[uint32]uint32{0x100: 0xCAFEBABE},
			[]uint32{0x100}, 0x400, 1)
		if got := wasm.Mem["72"]; got != 0xFFFFFFFE {
			t.Fatalf("fuera de rango: id en marco = 0x%08X, esperado 0xFFFFFFFE (-2)", got)
		}
		if wasm.Regs[0] != 0xDEAD {
			t.Fatalf("fuera de rango: r0=0x%X tocado antes de la frontera", wasm.Regs[0])
		}
	})
	t.Run("previo aplicado y luego fuera de rango", func(t *testing.T) {
		// movs r0,#7 ; ldr r0,[r1,#4] ; bx lr  (r1 fuera de rango)
		// Contrato: lo anterior del bloque queda aplicado en ambas rutas
		// (r0=7), el destino de la carga queda intacto (sigue siendo 7) y
		// la parada es antes del acceso (estado=1, id=-2 exportado).
		wasm := correrMemoriaA32(t, "previo+OOR",
			[]uint32{0xE3B00007, 0xE5910004, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{1: 0x20000, 14: 0x1000}},
			map[uint32]uint32{0x100: 0xCAFEBABE},
			[]uint32{0x100}, 0x400, 1)
		if wasm.Regs[0] != 7 {
			t.Fatalf("previo+OOR: r0=0x%X, esperado 7 (MOVS previo aplicado, LDR no ejecutado)", wasm.Regs[0])
		}
		if got := wasm.Mem["72"]; got != 0xFFFFFFFE {
			t.Fatalf("previo+OOR: id en marco = 0x%08X, esperado 0xFFFFFFFE (-2)", got)
		}
	})
	t.Run("salida normal deja id -1 y estado 0", func(t *testing.T) {
		wasm := correrMemoriaA32(t, "salida normal",
			[]uint32{0xE3A00007, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{14: 0x1000}},
			map[uint32]uint32{0x100: 0xCAFEBABE},
			[]uint32{0x100}, 0x400, 0)
		if got := wasm.Mem["72"]; got != 0xFFFFFFFF {
			t.Fatalf("salida normal: id en marco = 0x%08X, esperado 0xFFFFFFFF (-1)", got)
		}
	})
}

// TestEmitirWASMCMPOverflowV es la condición (a) del crítico A14: CMP con
// overflow (V=1) seguido de una lógica-S con shifter desplazado que debe
// conservar V y fijar C desde el desplazador. CPSR completo comparado.
func TestEmitirWASMCMPOverflowV(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	programa := []uint32{
		0xE1520001, // cmp r2,r1 (1 - 0x80000000 -> N=1,C=0,V=1)
		0xE1B00102, // movs r0,r2,lsl#2 (r0=4; N/Z/C del shifter, V intacta)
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
	inicial := &core.Registros{R: [16]uint32{1: 0x80000000, 2: 1, 14: 0x1000}}
	modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
	if err != nil {
		t.Fatalf("EmitirWASM: %v", err)
	}
	wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
	esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
	compararMarco(t, "CMP overflow + MOVS shifter", wasm, esperado, inicial)
	if wasm.CPSR != cpu.FlagV {
		t.Fatalf("CPSR WASM=0x%08X, esperado solo V (MOVS conserva V, C=0 del shifter)", wasm.CPSR)
	}
	if wasm.Regs[0] != 4 {
		t.Fatalf("r0=0x%X, esperado 4", wasm.Regs[0])
	}
}

// TestEmitirWASMBucleCBZMultiIteracion es la condición (b) del crítico A14:
// un bucle real de ≥2 iteraciones del dispatcher (contador 3→0) con CBZ
// tomando la salida solo al final.
func TestEmitirWASMBucleCBZMultiIteracion(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	medias := []uint16{
		0x3901, // 0x00 subs r1,r1,#1
		0x3001, // 0x02 adds r0,r0,#1
		0xB109, // 0x04 cbz r1,+2 -> 0x0A
		0xE7FB, // 0x06 b -8 -> 0x00
		0x4770, // 0x08 bx lr (no alcanzado: el B salta sobre él)
		0x4770, // 0x0A bx lr (salida del CBZ)
	}
	memoria := core.NuevaMemoriaPlana(0x200, nil)
	for i, m := range medias {
		memoria.Escribir16(uint32(i*2), m)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	inicial := &core.Registros{R: [16]uint32{1: 3, 14: 0x1001}}
	modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
	if err != nil {
		t.Fatalf("EmitirWASM: %v", err)
	}
	wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
	esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial)
	compararMarco(t, "bucle CBZ x3", wasm, esperado, inicial)
	if wasm.Regs[0] != 3 || wasm.Regs[1] != 0 {
		t.Fatalf("r0=0x%X r1=0x%X, esperado contador consumido (0) e iteraciones contadas (3)", wasm.Regs[0], wasm.Regs[1])
	}
}

// TestEmitirWASMPilaYLdrd cubre los diferenciales Node de A16: pila
// (modos y base-en-lista con la semántica del intérprete) y dobles
// palabra dentro de rango, comparando estado completo y memoria con
// centinelas intactas.
func TestEmitirWASMPilaYLdrd(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	t.Run("pila A32 todos los modos", func(t *testing.T) {
		programa := []uint32{
			0xE92D4003, // stmdb sp!,{r0,r1,lr}
			0xE3A00000, // mov r0,#0
			0xE8BD0005, // ldmia sp!,{r0,r2}
			0xE8A1000D, // stmia r1!,{r0,r2,r3}
			0xE8310030, // ldmda r1!,{r4,r5}
			0xE12FFF1E, // bx lr
		}
		reg := &core.Registros{}
		reg.R[0], reg.R[1], reg.R[2], reg.R[3], reg.R[13], reg.R[14] = 0x11111111, 0x100, 0x22222222, 0x33333333, 0x200, 0x1000
		correrMemoriaA32(t, "pila A32",
			programa, reg,
			map[uint32]uint32{0x110: 0xDEAD0001},
			[]uint32{0x1F4, 0x1F8, 0x100, 0x104, 0x108, 0x110}, 0x400, 0)
	})
	t.Run("STM base en lista prevalece destino ya actualizado", func(t *testing.T) {
		correrMemoriaA32(t, "STM base-en-lista",
			[]uint32{0xE8A00005, 0xE12FFF1E}, // stmia r0!,{r0,r2}; bx lr
			&core.Registros{R: [16]uint32{0: 0x300, 2: 0x2222, 14: 0x1000}},
			map[uint32]uint32{0x310: 0xDEAD0001},
			[]uint32{0x300, 0x304, 0x310}, 0x400, 0)
	})
	t.Run("LDM base en lista prevalece la carga", func(t *testing.T) {
		correrMemoriaA32(t, "LDM base-en-lista",
			[]uint32{0xE8B00005, 0xE12FFF1E}, // ldmia r0!,{r0,r2}; bx lr
			&core.Registros{R: [16]uint32{0: 0x300, 14: 0x1000}},
			map[uint32]uint32{0x300: 0xAAAA, 0x304: 0xBBBB, 0x310: 0xDEAD0001},
			[]uint32{0x300, 0x304, 0x310}, 0x400, 0)
	})
	t.Run("PUSH POP Thumb", func(t *testing.T) {
		medias := []uint16{0xB501, 0x2000, 0xBC01, 0x4770} // push{r0,lr}; movs r0,#0; pop{r0}; bx lr
		crear := func() *core.MemoriaPlana {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			for i, m := range medias {
				mem.Escribir16(uint32(i*2), m)
			}
			return mem
		}
		memIR := crear()
		bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{0: 0x1234, 13: 0x200, 14: 0x1001}}
		regEsperado := *inicial
		EjecutarIR(&regEsperado, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, []uint32{0x1F8, 0x1FC, 0x200}, map[uint32]uint32{0x200: 0xDEAD0001})
		compararMarco(t, "push/pop Thumb", wasm, marcoJSON{Regs: regEsperado.R, CPSR: regEsperado.CPSR}, inicial)
		if wasm.Mem["504"] != 0x1234 || wasm.Mem["508"] != 0x1001 || wasm.Mem["512"] != 0xDEAD0001 {
			t.Fatalf("mem1F8=0x%X mem1FC=0x%X mem200(centinela)=0x%X", wasm.Mem["504"], wasm.Mem["508"], wasm.Mem["512"])
		}
	})
	t.Run("LDRD STRD dentro de rango Thumb", func(t *testing.T) {
		medias := []uint16{
			0xF240, 0x1000, // movw r0,#0x100
			0xF240, 0x0111, // movw r1,#0x11
			0xF240, 0x0222, // movw r2,#0x22
			0xE940, 0x1202, // strd r1,r2,[r0,#8]
			0xF240, 0x0100, // movw r1,#0
			0xF240, 0x0200, // movw r2,#0
			0xE9C0, 0x3402, // ldrd r3,r4,[r0,#8]
			0x4770, // bx lr
		}
		crear := func() *core.MemoriaPlana {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			for i, m := range medias {
				mem.Escribir16(uint32(i*2), m)
			}
			mem.Escribir32(0x110, 0xDEAD0001)
			return mem
		}
		memIR := crear()
		bloques, err := DescubrirBloques(memIR, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{14: 0x1001}}
		regEsperado := *inicial
		EjecutarIR(&regEsperado, memIR, bloques, ClaveBloque{Dir: 0, Thumb: true}, 100)
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, []uint32{0x108, 0x10C, 0x110}, map[uint32]uint32{0x110: 0xDEAD0001})
		compararMarco(t, "LDRD/STRD Thumb", wasm, marcoJSON{Regs: regEsperado.R, CPSR: regEsperado.CPSR}, inicial)
		if wasm.Mem["264"] != 0x11 || wasm.Mem["268"] != 0x22 || wasm.Mem["272"] != 0xDEAD0001 {
			t.Fatalf("mem108=0x%X mem10C=0x%X centinela110=0x%X", wasm.Mem["264"], wasm.Mem["268"], wasm.Mem["272"])
		}
	})
	t.Run("LDRD segunda palabra fuera de rango", func(t *testing.T) {
		// ldrd r2,r3,[r1] con r1=0xFFFC: la 1ª palabra cabe, la 2ª no.
		wasm := correrMemoriaA32(t, "LDRD OOR",
			[]uint32{0xE1C120D0, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{1: 0xFFFC, 2: 0xAAAA, 3: 0xBBBB, 14: 0x1000}},
			map[uint32]uint32{0xFFFC: 0x11223344, 0x100: 0xCAFEBABE},
			[]uint32{0xFFFC, 0x100}, 0x10000, 1)
		if got := wasm.Mem["72"]; got != 0xFFFFFFFE {
			t.Fatalf("LDRD OOR: id en marco = 0x%08X, esperado -2 (−2)", got)
		}
		if wasm.Regs[2] != 0xAAAA || wasm.Regs[3] != 0xBBBB {
			t.Fatalf("LDRD OOR: r2/r3 tocados (0x%X/0x%X)", wasm.Regs[2], wasm.Regs[3])
		}
	})
	t.Run("STRD segunda palabra fuera de rango", func(t *testing.T) {
		wasm := correrMemoriaA32(t, "STRD OOR",
			[]uint32{0xE1C120F0, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{1: 0xFFFC, 2: 0xAA, 3: 0xBB, 14: 0x1000}},
			map[uint32]uint32{0xFFFC: 0xCAFEBABE, 0x100: 0xDEAD0001},
			[]uint32{0xFFFC, 0x100}, 0x10000, 1)
		if got := wasm.Mem["72"]; got != 0xFFFFFFFE {
			t.Fatalf("STRD OOR: id en marco = 0x%08X, esperado -2", got)
		}
		if wasm.Mem["65532"] != 0xCAFEBABE {
			t.Fatalf("STRD OOR: la primera palabra se escribió pese a la frontera: 0x%08X", wasm.Mem["65532"])
		}
	})
}

// TestEmitirWASMBl cubre BL directo con retorno por la pila del dispatcher:
// llamada simple con continuación tras el retorno, BL anidado en BL y
// BL Thumb-2, comparando contra EjecutarIR (LR incluido).
func TestEmitirWASMBl(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	t.Run("A32 llamada y retorno con continuacion", func(t *testing.T) {
		// Salva LR en r4 antes del BL y lo restaura al volver (como el
		// código real; sin eso el BX final realimentaría la caída).
		programa := []uint32{
			0xE1A0400E, // 0x00 mov r4,lr
			0xEB000003, // 0x04 bl -> 0x18
			0xE3A02007, // 0x08 mov r2,#7 (caída)
			0xE280000A, // 0x0C add r0,r0,#10
			0xE1A0E004, // 0x10 mov lr,r4
			0xE12FFF1E, // 0x14 bx lr
			0xE2810001, // 0x18 destino: add r0,r1,#1
			0xE12FFF1E, // 0x1C bx lr
		}
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{1: 6, 14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
		compararMarco(t, "BL A32", wasm, esperado, inicial)
		if wasm.Regs[0] != 17 || wasm.Regs[2] != 7 || wasm.Regs[14] != 0x1000 {
			t.Fatalf("r0=0x%X r2=0x%X LR=0x%X, esperado r0=17 r2=7 LR restaurado 0x1000", wasm.Regs[0], wasm.Regs[2], wasm.Regs[14])
		}
	})
	t.Run("BL anidado en BL", func(t *testing.T) {
		// Cada nivel salva LR (r4 exterior, r5 interior) y lo restaura al volver.
		programa := []uint32{
			0xE1A0400E, // 0x00 mov r4,lr
			0xEB000003, // 0x04 bl -> 0x18 (sub1)
			0xE2800064, // 0x08 add r0,r0,#100 (caída exterior)
			0xE1A0E004, // 0x0C mov lr,r4
			0xE12FFF1E, // 0x10 bx lr
			0xE12FFF1E, // 0x14 (relleno no alcanzado)
			0xE1A0500E, // 0x18 sub1: mov r5,lr
			0xEB000002, // 0x1C bl -> 0x2C (sub2)
			0xE280000A, // 0x20 add r0,r0,#10 (caída sub1)
			0xE1A0E005, // 0x24 mov lr,r5
			0xE12FFF1E, // 0x28 bx lr
			0xE0810000, // 0x2C sub2: add r0,r1,r0
			0xE12FFF1E, // 0x30 bx lr
		}
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{1: 2, 14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
		compararMarco(t, "BL anidado", wasm, esperado, inicial)
		if wasm.Regs[0] != 112 {
			t.Fatalf("r0=%d, esperado 112 (2+10+100 por la cadena de retornos)", wasm.Regs[0])
		}
	})
	t.Run("Thumb BL con LR impar", func(t *testing.T) {
		// mov r4,lr; bl +12 -> 0x12; movs r2,#7; mov lr,r4; bx; pad; pad; pad; adds r0,r1; bx
		medias := []uint16{0x4674, 0xF000, 0xF806, 0x2207, 0x46A6, 0x4770, 0x2100, 0x2100, 0x2100, 0x1808, 0x4770}
		memoria := core.NuevaMemoriaPlana(0x200, nil)
		for i, m := range medias {
			memoria.Escribir16(uint32(i*2), m)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{1: 6, 14: 0x1001}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial)
		compararMarco(t, "BL Thumb", wasm, esperado, inicial)
		if wasm.Regs[0] != 6 || wasm.Regs[2] != 7 || wasm.Regs[14] != 0x1001 {
			t.Fatalf("r0=0x%X r2=0x%X LR=0x%X, esperado 6/7/LR restaurado 0x1001", wasm.Regs[0], wasm.Regs[2], wasm.Regs[14])
		}
	})
	t.Run("destino no descubierto errora", func(t *testing.T) {
		programa := []uint32{0xEB000001, 0xE12FFF1E, 0xE12FFF1E, 0xE12FFF1E} // bl +4 -> 12; bx; bx; destino bx
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		delete(bloques, ClaveBloque{Dir: 12})
		if _, err := EmitirWASM(bloques, ClaveBloque{Dir: 0}); err == nil ||
			!strings.Contains(err.Error(), "no descubierto") {
			t.Fatalf("EmitirWASM con destino ausente: err=%v, esperado «no descubierto»", err)
		}
	})
}

// TestEmitirWASMBlDesbordePila llena los 64 niveles de la pila de retorno
// con una cadena de 65 BLs: la 65ª debe parar en frontera (estado=1,
// id=-2) SIN fijar LR ni tocar el resto del estado (bug CONFIRMADO del
// crítico A18: LR se fijaba antes del chequeo).
func TestEmitirWASMBlDesbordePila(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	memoria := core.NuevaMemoriaPlana(0x400, nil)
	for i := 0; i < 65; i++ {
		memoria.Escribir32(uint32(i*8), 0xEB000000) // bl +0 (al sitio siguiente)
		memoria.Escribir32(uint32(i*8+4), 0xE12FFF1E)
	}
	memoria.Escribir32(65*8, 0xE12FFF1E)
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
	if err != nil {
		t.Fatalf("EmitirWASM: %v", err)
	}
	inicial := &core.Registros{R: [16]uint32{0: 0xDEAD, 14: 0x1000}}
	wasm := ejecutarWASMNode(t, modulo, inicial, []uint32{68, 72}, nil)
	if wasm.Mem["68"] != 1 {
		t.Fatalf("estado=0x%X, esperado 1 (frontera por desborde)", wasm.Mem["68"])
	}
	if got := wasm.Mem["72"]; got != 0xFFFFFFFE {
		t.Fatalf("id en marco = 0x%08X, esperado 0xFFFFFFFE (-2)", got)
	}
	// LR lo fijó el 64º BL (sitio en 504 -> retorno 508); la 65ª llamada
	// (sitio 512) no debió mutarlo a 516.
	if wasm.Regs[14] != 508 {
		t.Fatalf("LR=0x%X, esperado 508 intacto tras el desborde (sin fijar el de la 65ª)", wasm.Regs[14])
	}
	if wasm.Regs[0] != 0xDEAD {
		t.Fatalf("r0=0x%X tocado en la frontera", wasm.Regs[0])
	}
}

// TestEmitirWASMBlCalleeLeeLR: la rutina llamada lee LR (mov r0,lr); un
// emisor que no fije LR o borre el bit 0 en Thumb debe fallar.
func TestEmitirWASMBlCalleeLeeLR(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	t.Run("A32", func(t *testing.T) {
		programa := []uint32{
			0xE1A0400E, // 0x00 mov r4,lr
			0xEB000001, // 0x04 bl -> 0x10
			0xE1A0E004, // 0x08 mov lr,r4 (caída)
			0xE12FFF1E, // 0x0C bx lr
			0xE1A0000E, // 0x10 destino: mov r0,lr
			0xE12FFF1E, // 0x14 bx lr
		}
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
		compararMarco(t, "callee lee LR A32", wasm, esperado, inicial)
		if wasm.Regs[0] != 8 {
			t.Fatalf("r0=0x%X, esperado 8 (LR fijado por el BL en el callee)", wasm.Regs[0])
		}
	})
	t.Run("Thumb LR impar", func(t *testing.T) {
		medias := []uint16{0x4674, 0xF000, 0xF805, 0x46A6, 0x4770, 0x2100, 0x2100, 0x2100, 0x4670, 0x4770}
		// 0x00 mov r4,lr; 0x02 bl -> 0x10 (pcOp 6 + 10); 0x06 mov lr,r4; 0x08 bx;
		// 0x0A..0x0F pad; 0x10 mov r0,lr; 0x12 bx
		memoria := core.NuevaMemoriaPlana(0x200, nil)
		for i, m := range medias {
			memoria.Escribir16(uint32(i*2), m)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{14: 0x1001}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial)
		compararMarco(t, "callee lee LR Thumb", wasm, esperado, inicial)
		if wasm.Regs[0] != 7 {
			t.Fatalf("r0=0x%X, esperado 7 (LR=retorno 6|1 en Thumb)", wasm.Regs[0])
		}
	})
}

// TestEmitirWASMBlxImm cubre BLX inmediato en ambas direcciones de
// interworking y una llamada anidada BLX-imm→BL sobre la misma pila.
func TestEmitirWASMBlxImm(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	t.Run("A32 a Thumb", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x200, nil)
		for i, p := range []uint32{0xE1A0400E, 0xFA000002, 0xE1A0E004, 0xE12FFF1E} {
			memoria.Escribir32(uint32(i)*4, p)
		}
		memoria.Escribir16(0x14, 0x4670) // destino thumb: mov r0,lr
		memoria.Escribir16(0x16, 0x4770) // bx lr
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
		compararMarco(t, "BLX A32->Thumb", wasm, esperado, inicial)
		if wasm.Regs[0] != 8 || wasm.Regs[14] != 0x1000 {
			t.Fatalf("r0=0x%X LR=0x%X, esperado r0=8 (LR sin bit 0 desde A32) y LR restaurado", wasm.Regs[0], wasm.Regs[14])
		}
	})
	t.Run("Thumb a ARM DestinoARM", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x50000, nil)
		memoria.Escribir16(0x00, 0x4674) // mov r4,lr
		memoria.Escribir16(0x02, 0xF04F) // blx imm (vector cpu/thumb_blx_test.go)
		memoria.Escribir16(0x04, 0xEDEE)
		memoria.Escribir16(0x06, 0x46A6) // mov lr,r4 (caída)
		memoria.Escribir16(0x08, 0x4770) // bx lr
		// Destino ARM en 0x4FBE0: mov r0,#9; bx lr
		memoria.Escribir32(0x4FBE0, 0xE3A00009)
		memoria.Escribir32(0x4FBE4, 0xE12FFF1E)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{14: 0x1001}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial)
		compararMarco(t, "BLX Thumb->ARM", wasm, esperado, inicial)
		if wasm.Regs[0] != 9 || wasm.Regs[14] != 0x1001 {
			t.Fatalf("r0=0x%X LR=0x%X, esperado 9 y LR restaurado 0x1001", wasm.Regs[0], wasm.Regs[14])
		}
	})
	t.Run("BLX anidado a BL", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x200, nil)
		for i, p := range []uint32{0xE1A0400E, 0xFA000002, 0xE1A0E004, 0xE12FFF1E} {
			memoria.Escribir32(uint32(i)*4, p)
		}
		// sub1 thumb en 0x14: mov r5,lr; bl sub2(0x20); mov lr,r5; bx lr
		memoria.Escribir16(0x14, 0x4675)
		memoria.Escribir16(0x16, 0xF000)
		memoria.Escribir16(0x18, 0xF803) // bl +6 -> 0x20 (pcOp 0x1A)
		memoria.Escribir16(0x1A, 0x46AE) // mov lr,r5
		memoria.Escribir16(0x1C, 0x4770) // bx lr
		memoria.Escribir16(0x20, 0x2005) // sub2: movs r0,#5
		memoria.Escribir16(0x22, 0x4770) // bx lr
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
		compararMarco(t, "BLX->BL anidado", wasm, esperado, inicial)
		if wasm.Regs[0] != 5 || wasm.Regs[14] != 0x1000 {
			t.Fatalf("r0=0x%X LR=0x%X, esperado 5 y LR restaurado", wasm.Regs[0], wasm.Regs[14])
		}
	})
}

// TestEmitirWASMPcEnLista cubre PC en lista vía id dinámico (A20):
// POP Thumb destino par/impar, LDMIA con PC a otro bloque emitido y PC
// fuera del conjunto emitido (frontera id=-2 sin ejecutar a ciegas).
func TestEmitirWASMPcEnLista(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	t.Run("POP Thumb PC par a ARM", func(t *testing.T) {
		crear := func() *core.MemoriaPlana {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			mem.Escribir16(0, 0xBD01) // pop {r0,pc}
			mem.Escribir32(0x80, 0xE3A02009)
			mem.Escribir32(0x84, 0xE12FFF1E)
			mem.Escribir32(0x1FC, 0xAAAA)
			mem.Escribir32(0x200, 0x80)
			return mem
		}
		memIR := crear()
		bloques := fusionarBloques(t, memIR, ClaveBloque{Dir: 0, Thumb: true}, ClaveBloque{Dir: 0x80})
		inicial := &core.Registros{R: [16]uint32{13: 0x1FC, 14: 0x1001}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, map[uint32]uint32{0x1FC: 0xAAAA, 0x200: 0x80})
		esperado := ejecutarIRReferenciaMem(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial, memIR)
		compararMarco(t, "POP PC par", wasm, esperado, inicial)
		if wasm.Regs[0] != 0xAAAA || wasm.Regs[2] != 9 || wasm.Regs[13] != 0x204 {
			t.Fatalf("r0=0x%X r2=0x%X sp=0x%X, esperado AAAA/9/204 (bloque ARM resuelto por id)", wasm.Regs[0], wasm.Regs[2], wasm.Regs[13])
		}
	})
	t.Run("POP Thumb PC impar", func(t *testing.T) {
		crear := func() *core.MemoriaPlana {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			mem.Escribir16(0, 0xBD01)
			mem.Escribir16(0x80, 0x2209) // destino thumb: movs r2,#9
			mem.Escribir16(0x82, 0x4770) // bx lr
			mem.Escribir32(0x1FC, 0xAAAA)
			mem.Escribir32(0x200, 0x81)
			return mem
		}
		memIR := crear()
		bloques := fusionarBloques(t, memIR, ClaveBloque{Dir: 0, Thumb: true}, ClaveBloque{Dir: 0x80, Thumb: true})
		inicial := &core.Registros{R: [16]uint32{13: 0x1FC, 14: 0x1001}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, map[uint32]uint32{0x1FC: 0xAAAA, 0x200: 0x81})
		esperado := ejecutarIRReferenciaMem(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial, memIR)
		compararMarco(t, "POP PC impar", wasm, esperado, inicial)
		if wasm.Regs[2] != 9 {
			t.Fatalf("r2=0x%X, esperado 9 (bloque Thumb resuelto por id)", wasm.Regs[2])
		}
	})
	t.Run("LDMIA PC a otro bloque emitido", func(t *testing.T) {
		crear := func() *core.MemoriaPlana {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			mem.Escribir32(0, 0xE8BD8010) // ldmia sp!,{r4,pc}
			mem.Escribir32(4, 0xE12FFF1E)
			mem.Escribir32(0x100, 0xE3A02009) // destino: mov r2,#9
			mem.Escribir32(0x104, 0xE12FFF1E) // bx lr
			mem.Escribir32(0x200, 0x77)
			mem.Escribir32(0x204, 0x100)
			return mem
		}
		memIR := crear()
		bloques := fusionarBloques(t, memIR, ClaveBloque{Dir: 0}, ClaveBloque{Dir: 0x100})
		inicial := &core.Registros{R: [16]uint32{13: 0x200, 14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, map[uint32]uint32{0x200: 0x77, 0x204: 0x100})
		esperado := ejecutarIRReferenciaMem(t, bloques, ClaveBloque{Dir: 0}, inicial, memIR)
		compararMarco(t, "LDM PC", wasm, esperado, inicial)
		if wasm.Regs[2] != 9 || wasm.Regs[4] != 0x77 {
			t.Fatalf("r2=0x%X r4=0x%X, esperado 9/77", wasm.Regs[2], wasm.Regs[4])
		}
	})
	t.Run("PC desconocido frontera", func(t *testing.T) {
		memoria := core.NuevaMemoriaPlana(0x400, nil)
		memoria.Escribir16(0, 0xBD01) // pop {r0,pc}
		memoria.Escribir16(2, 0x4770)
		memoria.Escribir32(0x1FC, 0xAAAA)
		memoria.Escribir32(0x200, 0x500) // fuera del conjunto emitido
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{13: 0x1FC, 14: 0x1001}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, []uint32{68, 72}, map[uint32]uint32{0x1FC: 0xAAAA, 0x200: 0x500})
		esperado := ejecutarIRReferenciaMem(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial, memoria)
		compararMarco(t, "PC desconocido", wasm, esperado, inicial)
		if wasm.Mem["68"] != 1 || wasm.Mem["72"] != 0xFFFFFFFE {
			t.Fatalf("estado=0x%X id=0x%X, esperado frontera 1/-2 sin ejecutar a ciegas", wasm.Mem["68"], wasm.Mem["72"])
		}
		if wasm.Regs[0] != 0xAAAA || wasm.Regs[13] != 0x204 {
			t.Fatalf("r0=0x%X sp=0x%X, esperado carga+writeback aplicados antes de parar", wasm.Regs[0], wasm.Regs[13])
		}
	})
}

// TestEmitirWASMBlxCalleeLeeLR es el hueco (a) del crítico A19: la rutina
// ARM llamada vía BLX Thumb→ARM lee LR y debe ver el valor impar
// (retorno|1 por DestinoARM).
func TestEmitirWASMBlxCalleeLeeLR(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	memoria := core.NuevaMemoriaPlana(0x50000, nil)
	memoria.Escribir16(0x00, 0x4674) // mov r4,lr
	memoria.Escribir16(0x02, 0xF04F) // blx imm -> 0x4FBE0 (ARM)
	memoria.Escribir16(0x04, 0xEDEE)
	memoria.Escribir16(0x06, 0x46A6)        // mov lr,r4
	memoria.Escribir16(0x08, 0x4770)        // bx lr
	memoria.Escribir32(0x4FBE0, 0xE1A0000E) // destino ARM: mov r0,lr
	memoria.Escribir32(0x4FBE4, 0xE12FFF1E) // bx lr
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	inicial := &core.Registros{R: [16]uint32{14: 0x1001}}
	modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
	if err != nil {
		t.Fatalf("EmitirWASM: %v", err)
	}
	wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
	esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial)
	compararMarco(t, "callee ARM lee LR", wasm, esperado, inicial)
	if wasm.Regs[0] != 7 {
		t.Fatalf("r0=0x%X, esperado 7 (LR del BLX DestinoARM: retorno 6|1)", wasm.Regs[0])
	}
}

// TestEmitirWASMBlxDesbordePila es el hueco (b) del crítico A19: cadena de
// 65 BLX-imm (sitios A32 cada 4 bytes hacia un stub Thumb común que
// retorna); la 65ª para antes de fijar LR (estado=1, id=-2, LR intacto).
// Sin referencia EjecutarIR: no tiene tope de pila y el retorno final
// ciclaría; se aserta la frontera WASM.
func TestEmitirWASMBlxDesbordePila(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	// Cadena anidada real: sitio A32 k en 0x100+8k hace BLX-imm al stub
	// Thumb k en 0x800+4k; el stub hace BLX-imm (DestinoARM) al sitio
	// A32 siguiente. Cada nivel apila 2 retornos.
	memoria := core.NuevaMemoriaPlana(0x1000, nil)
	for k := 0; k <= 32; k++ {
		sitio := uint32(0x100 + 8*k)
		stub := uint32(0x800 + 4*k)
		desplA32 := int32(stub) - int32(sitio+8)
		memoria.Escribir32(sitio, 0xFA000000|(uint32(desplA32>>2)&0xFFFFFF))
		memoria.Escribir32(sitio+4, 0xE12FFF1E) // caída: bx lr
		destino := uint32(0x100 + 8*(k+1))
		despl := int32(destino) - int32((stub+4)&^3)
		imm25 := uint32(despl) & 0x1FFFFFF
		s := (imm25 >> 24) & 1
		j1 := 1 ^ (((imm25 >> 23) & 1) ^ s)
		j2 := 1 ^ (((imm25 >> 22) & 1) ^ s)
		primera := uint16(0xF000 | s<<10 | ((imm25 >> 12) & 0x3FF))
		segunda := uint16(0xC000 | j1<<13 | j2<<11 | (((imm25 >> 2) & 0x3FF) << 1))
		memoria.Escribir16(stub, primera)
		memoria.Escribir16(stub+2, segunda)
	}
	memoria.Escribir32(0x208, 0xE12FFF1E) // destino del stub 32 (nunca alcanzado: desborda antes)
	memoria.Escribir16(0x884, 0x4770)     // caída del stub 32: bx lr (cierra el descubrimiento)
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0x100}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0x100})
	if err != nil {
		t.Fatalf("EmitirWASM: %v", err)
	}
	inicial := &core.Registros{R: [16]uint32{0: 0xDEAD, 14: 0x1000}}
	wasm := ejecutarWASMNode(t, modulo, inicial, []uint32{68, 72}, nil)
	if wasm.Mem["68"] != 1 || wasm.Mem["72"] != 0xFFFFFFFE {
		t.Fatalf("estado=0x%X id=0x%X, esperado frontera 1/-2", wasm.Mem["68"], wasm.Mem["72"])
	}
	// LR lo fijó el stub 31 (push 64): su BLX DestinoARM enlaza
	// (0x87C+4)|1 = 0x881; el push 65 (sitio A32 k=32) no debió mutarlo.
	if wasm.Regs[14] != 0x881 {
		t.Fatalf("LR=0x%X, esperado 0x881 intacto tras el desborde BLX", wasm.Regs[14])
	}
	if wasm.Regs[0] != 0xDEAD {
		t.Fatalf("r0=0x%X tocado en la frontera", wasm.Regs[0])
	}
}

// TestEmitirWASMStmPcEnLista (condición 1 del crítico A20): STM con PC en
// la lista EJECUTADO en Node —el slot de memoria vale ins.PC en ambas
// rutas (el emisor guarda la constante ins.PC; EjecutarIR guarda R15,
// fijado a ins.PC al empezar la instrucción)—.
func TestEmitirWASMStmPcEnLista(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	t.Run("STMIA r0!,{r1,pc}", func(t *testing.T) {
		// stmia r0!,{r1,pc} (PC en 0x104 = ins.PC=0); bx lr
		correrMemoriaA32(t, "STM PC en lista",
			[]uint32{0xE8A08002, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{0: 0x100, 1: 0xABCD, 14: 0x1000}},
			map[uint32]uint32{0x108: 0xDEAD0001},
			[]uint32{0x100, 0x104, 0x108}, 0x400, 0)
	})
	t.Run("STMDB sp!,{r0,pc}", func(t *testing.T) {
		// stmdb sp!,{r0,pc} en 0x00: PC almacenado en sp-4 = 0x1FC vale 0.
		wasm := correrMemoriaA32(t, "STMDB PC en lista",
			[]uint32{0xE92D8001, 0xE12FFF1E},
			&core.Registros{R: [16]uint32{0: 0x1234, 13: 0x200, 14: 0x1000}},
			map[uint32]uint32{0x200: 0xDEAD0001},
			[]uint32{0x1F8, 0x1FC, 0x200}, 0x400, 0)
		if wasm.Mem["508"] != 0 {
			t.Fatalf("slot PC en STMDB = 0x%X, esperado ins.PC=0", wasm.Mem["508"])
		}
		if wasm.Mem["504"] != 0x1234 {
			t.Fatalf("slot r0 en STMDB = 0x%X, esperado 0x1234", wasm.Mem["504"])
		}
	})
}

// TestEmitirDeterminista fija que la emisión es byte a byte reproducible:
// mismo mapa emitido dos veces y con las claves insertadas en orden
// inverso deben dar módulos idénticos (el orden total por clave manda
// sobre el orden de inserción del mapa de Go).
func TestEmitirDeterminista(t *testing.T) {
	medias := []uint16{0xB110, 0x2007, 0x2101, 0x4770, 0x2202, 0x4770}
	memoria := core.NuevaMemoriaPlana(0x200, nil)
	for i, m := range medias {
		memoria.Escribir16(uint32(i*2), m)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	primero, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
	if err != nil {
		t.Fatalf("EmitirWASM 1: %v", err)
	}
	segundo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
	if err != nil {
		t.Fatalf("EmitirWASM 2: %v", err)
	}
	if !bytes.Equal(primero, segundo) {
		t.Fatalf("doble emisión del mismo mapa difiere (%d vs %d bytes)", len(primero), len(segundo))
	}
	// Mapa gemelo construido insertando las claves en orden inverso.
	claves := make([]ClaveBloque, 0, len(bloques))
	for clave := range bloques {
		claves = append(claves, clave)
	}
	invertido := map[ClaveBloque]*Bloque{}
	for i := len(claves) - 1; i >= 0; i-- {
		invertido[claves[i]] = bloques[claves[i]]
	}
	tercero, err := EmitirWASM(invertido, ClaveBloque{Dir: 0, Thumb: true})
	if err != nil {
		t.Fatalf("EmitirWASM invertido: %v", err)
	}
	if !bytes.Equal(primero, tercero) {
		t.Fatalf("emisión con inserción inversa difiere (%d vs %d bytes)", len(primero), len(tercero))
	}
}

// TestEmitirWASMBicYMvn (regresión A24): el antiguo opI32Not (0x67) es
// i32.clz en WASM, no un NOT (inexistente): BIC/MVN emitían
// Rn & clz(op2)/clz(op2). Cazado al ejecutar la ventana real del IPA
// (bic sp,sp,#7 dejaba sp=0 y el push Thumb paraba fuera de rango). El
// NOT se emite como xor con -1; estos diferenciales caían antes del fix.
func TestEmitirWASMBicYMvn(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	t.Run("entrada real con bic sp", func(t *testing.T) {
		programa := []uint32{
			0xE59D0000, // ldr r0,[sp]
			0xE28D1004, // add r1,sp,#4
			0xE2804001, // add r4,r0,#1
			0xE0812104, // add r2,r1,r4,lsl#2
			0xE3CDD007, // bic sp,sp,#7
			0xE1A03002, // mov r3,r2
			0xE12FFF1E, // bx lr
		}
		memoria := core.NuevaMemoriaPlana(0x10000, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(0x100+i*4), p)
		}
		memoria.Escribir32(0x8004, 0x11223344)
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0x100}, 4096)
		if err != nil {
			t.Fatalf("DescubrirBloques: %v", err)
		}
		inicial := &core.Registros{R: [16]uint32{13: 0x8004, 14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0x100})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, map[uint32]uint32{0x8004: 0x11223344})
		esperado := ejecutarIRReferenciaMem(t, bloques, ClaveBloque{Dir: 0x100}, inicial, memoria)
		compararMarco(t, "entrada bic sp", wasm, esperado, inicial)
		if wasm.Regs[13] != 0x8000 {
			t.Fatalf("sp WASM=0x%X, esperado 0x8000 (bic #7 alineado)", wasm.Regs[13])
		}
	})
	t.Run("mvn y bic inmediato", func(t *testing.T) {
		programa := []uint32{
			0xE1E00001, // mvn r0,r1
			0xE3C12007, // bic r2,r1,#7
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
		inicial := &core.Registros{R: [16]uint32{0: 0xDEAD, 1: 0x8004, 2: 0xBEEF, 14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
		compararMarco(t, "mvn/bic", wasm, esperado, inicial)
		if wasm.Regs[0] != ^uint32(0x8004) || wasm.Regs[2] != 0x8000 {
			t.Fatalf("r0=0x%08X r2=0x%08X, esperado ~r1 y r1&~7", wasm.Regs[0], wasm.Regs[2])
		}
	})
}

// TestEmitirWASMLdrPcDinamico (A24): LDR palabra a PC por id dinámico
// como PC-en-lista (A20), con interworking por bit 0 y frontera
// estado=1/id=-2 si el destino no está emitido. Base 0x100 para que el
// literal guest no pise el marco del ABI (0..75).
func TestEmitirWASMLdrPcDinamico(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	crear := func() *core.MemoriaPlana {
		mem := core.NuevaMemoriaPlana(0x400, nil)
		mem.Escribir32(0x100, 0xE59FF008) // ldr pc,[pc,#8] -> literal en 0x110
		mem.Escribir32(0x104, 0xE3A01063) // mov r1,#99 (caída no ejecutada)
		mem.Escribir32(0x108, 0xE3A00007) // destino ARM: mov r0,#7
		mem.Escribir32(0x10C, 0xE12FFF1E) // bx lr
		return mem
	}
	t.Run("conocido ARM", func(t *testing.T) {
		memoria := crear()
		bloques := fusionarBloques(t, memoria, ClaveBloque{Dir: 0x100}, ClaveBloque{Dir: 0x108})
		inicial := &core.Registros{R: [16]uint32{0: 0xDEAD, 15: 0x100, 14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0x100})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, []uint32{68, 72}, map[uint32]uint32{0x110: 0x108})
		memIR := crear()
		memIR.Escribir32(0x110, 0x108)
		esperado := ejecutarIRReferenciaMem(t, bloques, ClaveBloque{Dir: 0x100}, inicial, memIR)
		compararMarco(t, "LDR-PC conocido", wasm, esperado, inicial)
		if wasm.Regs[0] != 7 || wasm.Regs[1] == 99 {
			t.Fatalf("r0=0x%X r1=%d, esperado r0=7 y salto sin caída", wasm.Regs[0], wasm.Regs[1])
		}
		if wasm.Mem["68"] != 0 {
			t.Fatalf("estado=%d, esperado 0", wasm.Mem["68"])
		}
	})
	t.Run("conocido interworking a Thumb", func(t *testing.T) {
		memoria := crear()
		memoria.Escribir16(0x108, 0x2007) // destino Thumb en 0x108: movs r0,#7
		memoria.Escribir16(0x10A, 0x4770) // bx lr
		bloques := fusionarBloques(t, memoria, ClaveBloque{Dir: 0x100}, ClaveBloque{Dir: 0x108, Thumb: true})
		inicial := &core.Registros{R: [16]uint32{0: 0xDEAD, 15: 0x100, 14: 0x1001}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0x100})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, nil, map[uint32]uint32{0x110: 0x109})
		if wasm.Regs[0] != 7 {
			t.Fatalf("r0=0x%X, esperado 7 por destino Thumb (bit 0 del literal)", wasm.Regs[0])
		}
	})
	t.Run("desconocido frontera", func(t *testing.T) {
		memoria := crear()
		bloques := fusionarBloques(t, memoria, ClaveBloque{Dir: 0x100})
		inicial := &core.Registros{R: [16]uint32{0: 0xDEAD, 15: 0x100, 14: 0x1000}}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0x100})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, []uint32{68, 72}, map[uint32]uint32{0x110: 0x200})
		if wasm.Regs[0] != 0xDEAD {
			t.Fatalf("r0=0x%X, esperado centinela intacto 0xDEAD", wasm.Regs[0])
		}
		if wasm.Mem["68"] != 1 || wasm.Mem["72"] != 0xFFFFFFFE {
			t.Fatalf("estado=%d id=0x%08X, esperado 1/-2", wasm.Mem["68"], wasm.Mem["72"])
		}
		if wasm.Regs[15] != 0x200 {
			t.Fatalf("r15 WASM=0x%X, esperado 0x200 enmascarado como la IR", wasm.Regs[15])
		}
	})
	t.Run("condicional falso y verdadero", func(t *testing.T) {
		crearCond := func() *core.MemoriaPlana {
			mem := core.NuevaMemoriaPlana(0x400, nil)
			mem.Escribir32(0x100, 0x1591F000) // ldrne pc,[r1]
			mem.Escribir32(0x104, 0xE3A00007) // mov r0,#7 (caída)
			mem.Escribir32(0x108, 0xE12FFF1E) // bx lr (destino si r1 apunta aquí)
			return mem
		}
		memoria := crearCond()
		bloques := fusionarBloques(t, memoria, ClaveBloque{Dir: 0x100}, ClaveBloque{Dir: 0x108})
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0x100})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		// Falso (Z=1): no carga, frontera sin-bloque con PC siguiente (0x104).
		falso := &core.Registros{R: [16]uint32{0: 0xDEAD, 1: 0x110, 15: 0x100, 14: 0x1000}, CPSR: cpu.FlagZ}
		wasmF := ejecutarWASMNode(t, modulo, falso, []uint32{68, 72}, map[uint32]uint32{0x110: 0x108})
		if wasmF.Regs[0] != 0xDEAD || wasmF.Mem["68"] != 1 || wasmF.Mem["72"] != 0xFFFFFFFE || wasmF.Regs[15] != 0x104 {
			t.Fatalf("falso: r0=0x%X estado=%d id=0x%08X r15=0x%X, esperado centinela/1/-2/0x104", wasmF.Regs[0], wasmF.Mem["68"], wasmF.Mem["72"], wasmF.Regs[15])
		}
		// Verdadero (Z=0): carga 0x108 y sale por BX LR de nivel superior.
		verdadero := &core.Registros{R: [16]uint32{0: 0xDEAD, 1: 0x110, 15: 0x100, 14: 0x1000}}
		wasmV := ejecutarWASMNode(t, modulo, verdadero, []uint32{68, 72}, map[uint32]uint32{0x110: 0x108})
		if wasmV.Regs[0] != 0xDEAD || wasmV.Mem["68"] != 0 {
			t.Fatalf("verdadero: r0=0x%X estado=%d, esperado centinela/0 (salto sin caída)", wasmV.Regs[0], wasmV.Mem["68"])
		}
	})
}

// TestEmitirWASMSvcFrontera (A24): el bloque SVC se emite parando con
// estado=1/id=-2 ANTES del SVC (nunca se ejecuta dentro del módulo);
// con condición falsa cae al sucesor, como la IR.
func TestEmitirWASMSvcFrontera(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	correr := func(t *testing.T, nombre string, palabraSVC uint32, cpsr uint32, estadoEsperado uint32, idEsperado uint32) {
		t.Helper()
		programa := []uint32{0xE3A00003, palabraSVC, 0xE12FFF1E} // mov r0,#3; svc; bx lr
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("%s: DescubrirBloques: %v", nombre, err)
		}
		inicial := &core.Registros{R: [16]uint32{0: 0xDEAD, 14: 0x1000}, CPSR: cpsr}
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
		if err != nil {
			t.Fatalf("%s: EmitirWASM: %v", nombre, err)
		}
		wasm := ejecutarWASMNode(t, modulo, inicial, []uint32{68, 72}, nil)
		if wasm.Regs[0] != 3 {
			t.Fatalf("%s: r0=0x%X, esperado 3", nombre, wasm.Regs[0])
		}
		if wasm.Mem["68"] != estadoEsperado || wasm.Mem["72"] != idEsperado {
			t.Fatalf("%s: estado=%d id=0x%08X, esperado %d/0x%08X", nombre, wasm.Mem["68"], wasm.Mem["72"], estadoEsperado, idEsperado)
		}
		if estadoEsperado == 1 && wasm.Regs[15] != 4 {
			t.Fatalf("%s: r15=0x%X, esperado PC del SVC (4) sin ejecutarlo", nombre, wasm.Regs[15])
		}
		// Referencia IR: mismos r0/CPSR antes de la frontera.
		esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
		if wasm.CPSR != esperado.CPSR {
			t.Fatalf("%s: CPSR WASM=0x%08X IR=0x%08X", nombre, wasm.CPSR, esperado.CPSR)
		}
	}
	correr(t, "svc incondicional", 0xEF0001B3, 0, 1, 0xFFFFFFFE) // svc #435
	correr(t, "svcne verdadero", 0x1F0001B3, 0, 1, 0xFFFFFFFE)
	correr(t, "svcne falso cae", 0x1F0001B3, cpu.FlagZ, 0, 0xFFFFFFFF)
}

// TestEmitirWASMConPaginas (A24): paginas<=0 o >65536 es error; el
// módulo de 2+ páginas ejecuta accesos guest más allá de 64 KiB con la
// misma frontera precisa, y EmitirWASM sigue siendo el caso de 1 página.
func TestEmitirWASMConPaginas(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	programa := []uint32{0xE5910000, 0xE12FFF1E} // ldr r0,[r1]; bx lr
	memoria := core.NuevaMemoriaPlana(0x20000, nil)
	for i, p := range programa {
		memoria.Escribir32(uint32(i)*4, p)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	if _, err := EmitirWASMConPaginas(bloques, ClaveBloque{Dir: 0}, 0); err == nil {
		t.Fatal("paginas=0 debió errorar")
	}
	if _, err := EmitirWASMConPaginas(bloques, ClaveBloque{Dir: 0}, 65537); err == nil {
		t.Fatal("paginas=65537 debió errorar")
	}
	uno, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
	if err != nil {
		t.Fatalf("EmitirWASM: %v", err)
	}
	unaPag, err := EmitirWASMConPaginas(bloques, ClaveBloque{Dir: 0}, 1)
	if err != nil {
		t.Fatalf("EmitirWASMConPaginas(1): %v", err)
	}
	if !bytes.Equal(uno, unaPag) {
		t.Fatal("EmitirWASM debe coincidir con EmitirWASMConPaginas(...,1)")
	}
	dosPag, err := EmitirWASMConPaginas(bloques, ClaveBloque{Dir: 0}, 2)
	if err != nil {
		t.Fatalf("EmitirWASMConPaginas(2): %v", err)
	}
	inicial := &core.Registros{R: [16]uint32{0: 0xDEAD, 1: 70000, 14: 0x1000}}
	wasm := ejecutarWASMNode(t, dosPag, inicial, []uint32{70000}, map[uint32]uint32{70000: 0xABCD1234})
	if wasm.Regs[0] != 0xABCD1234 {
		t.Fatalf("r0=0x%08X, esperado 0xABCD1234 cargado más allá de 64 KiB", wasm.Regs[0])
	}
	memIR := core.NuevaMemoriaPlana(0x20000, nil)
	for i, p := range programa {
		memIR.Escribir32(uint32(i)*4, p)
	}
	memIR.Escribir32(70000, 0xABCD1234)
	esperado := ejecutarIRReferenciaMem(t, bloques, ClaveBloque{Dir: 0}, inicial, memIR)
	compararMarco(t, "multipágina", wasm, esperado, inicial)
}

// TestEmitirFueraDeSubconjunto fija la frontera del prototipo: BLX-reg y
// las cargas no-palabra/store a PC hacen fallar la emisión (nunca se emite algo
// incorrecto en silencio). SVC (A24) y LDR palabra a PC (A24) ya se emiten
// como fronteras/dinámicos y tienen sus tests positivos.
func TestEmitirFueraDeSubconjunto(t *testing.T) {
	casos := []struct {
		nombre   string
		programa []uint32
	}{
		{"BLX-reg", []uint32{0xE12FFF31, 0xE12FFF1E}},
		{"LDRB-PC", []uint32{0xE5D1F000, 0xE12FFF1E}}, // ldrb pc,[r1]; bx lr
		{"STR-PC", []uint32{0xE581F000, 0xE12FFF1E}},  // str pc,[r1]; bx lr
	}
	for _, caso := range casos {
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, p := range caso.programa {
			memoria.Escribir32(uint32(i)*4, p)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0}, 4096)
		if err != nil {
			t.Fatalf("%s: DescubrirBloques: %v", caso.nombre, err)
		}
		if _, err := EmitirWASM(bloques, ClaveBloque{Dir: 0}); err == nil {
			t.Fatalf("%s: EmitirWASM debió errorar fuera del subconjunto", caso.nombre)
		}
	}
	// Ra=15 en dobles palabra Thumb (condición CONFIRMADA del crítico A16):
	// el emisor no fija el global 15 por instrucción como EjecutarIR, así
	// que emitir STRD/LDRD con Ra=PC guardaría otro valor que el intérprete.
	for _, caso := range []struct {
		nombre string
		medias []uint16
	}{
		{"STRD Ra=15", []uint16{0xE941, 0x0F00, 0x4770}}, // strd r0,r15,[r1,#0]; bx lr
		{"LDRD Ra=15", []uint16{0xE9C1, 0xEF00, 0x4770}}, // ldrd r14,r15,[r1]; bx lr
	} {
		memoria := core.NuevaMemoriaPlana(0x100, nil)
		for i, m := range caso.medias {
			memoria.Escribir16(uint32(i*2), m)
		}
		bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
		if err != nil {
			t.Fatalf("%s: DescubrirBloques: %v", caso.nombre, err)
		}
		if _, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true}); err == nil ||
			!strings.Contains(err.Error(), "Ra=PC") {
			t.Fatalf("%s: EmitirWASM err=%v, esperado error por Ra=PC", caso.nombre, err)
		}
	}
}

// TestEmitirWASMShifterCarryEscribeC discrimina el carry del shifter en
// una lógica-S: tras un CMP que deja C=0 (y V=1), un MOVS con LSL#2 cuyo
// bit 30 sale como carry debe poner C=1 conservando V. Un mutante que no
// toque C en las lógicas dejaría C=0 y fallaría este CPSR exacto.
func TestEmitirWASMShifterCarryEscribeC(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness WASM del emisor: %v", err)
	}
	programa := []uint32{
		0xE1520001, // cmp r2,r1 (0x40000001 - 0x80000000 -> N=1, C=0, V=1)
		0xE1B00102, // movs r0,r2,lsl#2 (r0=4, C=bit30=1, V intacta)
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
	inicial := &core.Registros{R: [16]uint32{1: 0x80000000, 2: 0x40000001, 14: 0x1000}}
	modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0})
	if err != nil {
		t.Fatalf("EmitirWASM: %v", err)
	}
	wasm := ejecutarWASMNode(t, modulo, inicial, nil, nil)
	esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0}, inicial)
	compararMarco(t, "shifter C=1", wasm, esperado, inicial)
	if wasm.CPSR != cpu.FlagC|cpu.FlagV {
		t.Fatalf("CPSR WASM=0x%08X, esperado C|V (el MOVS sí escribe C desde el shifter)", wasm.CPSR)
	}
	if wasm.Regs[0] != 4 {
		t.Fatalf("r0=0x%X, esperado 4", wasm.Regs[0])
	}
}

// TestEmitirCosteMediana mide el coste de emisión (solo informativo vía
// -v): mediana de 201 emisiones del programa de bucle CBZ.
func TestEmitirCosteMediana(t *testing.T) {
	medias := []uint16{0xB110, 0x2007, 0x2101, 0x4770, 0x2202, 0x4770}
	memoria := core.NuevaMemoriaPlana(0x200, nil)
	for i, m := range medias {
		memoria.Escribir16(uint32(i*2), m)
	}
	bloques, err := DescubrirBloques(memoria, ClaveBloque{Dir: 0, Thumb: true}, 4096)
	if err != nil {
		t.Fatalf("DescubrirBloques: %v", err)
	}
	const n = 201
	duraciones := make([]time.Duration, 0, n)
	for i := 0; i < n; i++ {
		inicio := time.Now()
		modulo, err := EmitirWASM(bloques, ClaveBloque{Dir: 0, Thumb: true})
		if err != nil {
			t.Fatalf("EmitirWASM: %v", err)
		}
		if len(modulo) == 0 {
			t.Fatal("módulo vacío")
		}
		duraciones = append(duraciones, time.Since(inicio))
	}
	sort.Slice(duraciones, func(i, j int) bool { return duraciones[i] < duraciones[j] })
	mediana := duraciones[n/2]
	t.Logf("emision mediana %.1f us/modulo (%d bloques, n=%d)", float64(mediana.Microseconds())+float64(mediana.Nanoseconds()%1000)/1000.0, len(bloques), n)
}
