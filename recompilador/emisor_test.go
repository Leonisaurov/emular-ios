package recompilador

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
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
  instance.exports.run();
  const regs = [];
  for (let i = 0; i < 16; i++) regs.push(dv.getUint32(i * 4, true));
  console.log(JSON.stringify({ regs, cpsr: dv.getUint32(64, true) }));
}).catch((e) => { console.error(String(e)); process.exit(1); });
`

type marcoJSON struct {
	Regs [16]uint32 `json:"regs"`
	CPSR uint32     `json:"cpsr"`
}

// ejecutarWASMNode emite el módulo, lo corre en Node y devuelve el marco final.
func ejecutarWASMNode(t *testing.T, modulo []byte, inicial *core.Registros) marcoJSON {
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
	entrada := marcoJSON{Regs: inicial.R, CPSR: inicial.CPSR}
	datos, _ := json.Marshal(entrada)
	if err := os.WriteFile(rutaMarco, datos, 0o644); err != nil {
		t.Fatal(err)
	}
	salida, err := exec.Command("node", rutaScript, rutaWasm, rutaMarco).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("node falló: %v stderr=%s", err, ee.Stderr)
		}
		t.Fatalf("ejecutar node: %v", err)
	}
	var marco marcoJSON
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
	copia := *inicial
	EjecutarIR(&copia, nil, bloques, entrada, 100000)
	return marcoJSON{Regs: copia.R, CPSR: copia.CPSR}
}

func compararMarco(t *testing.T, nombre string, wasm, esperado marcoJSON, inicial *core.Registros) {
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
		wasm := ejecutarWASMNode(t, modulo, inicial)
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
		wasm := ejecutarWASMNode(t, modulo, inicial)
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
			wasm := ejecutarWASMNode(t, modulo, inicial)
			esperado := ejecutarIRReferencia(t, bloques, ClaveBloque{Dir: 0, Thumb: true}, inicial)
			compararMarco(t, "IT "+caso.nombre, wasm, esperado, inicial)
			if wasm.Regs[0] != caso.espera {
				t.Fatalf("%s: r0=0x%X, esperado %d", caso.nombre, wasm.Regs[0], caso.espera)
			}
		}
	})
}

// TestEmitirFueraDeSubconjunto fija la frontera del prototipo: memoria, SVC
// y BL hacen fallar la emisión (nunca se emite algo incorrecto en silencio).
func TestEmitirFueraDeSubconjunto(t *testing.T) {
	casos := []struct {
		nombre   string
		programa []uint32
	}{
		{"LDR", []uint32{0xE5910004, 0xE12FFF1E}},
		{"SVC", []uint32{0xEF000005, 0xE12FFF1E}},
		{"BL", []uint32{0xEB000000, 0xE12FFF1E, 0xE12FFF1E}},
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
