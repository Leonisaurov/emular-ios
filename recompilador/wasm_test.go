package recompilador

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"nucleo/core"
	"nucleo/cpu"
)

func TestCompilarA32(t *testing.T) {
	programa := []uint32{
		0xE3A00C01, // MOV r0, #0x100
		0xE3A01007, // MOV r1, #7
		0xE0822001, // ADD r2, r0, r1
		0xE5802000, // STR r2, [r0]
	}
	modulo, err := CompilarA32(programa)
	if err != nil {
		t.Fatalf("CompilarA32: %v", err)
	}
	if !bytes.HasPrefix(modulo, []byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}) {
		t.Fatalf("cabecera WASM inválida: % X", modulo[:8])
	}
	if !bytes.Contains(modulo, []byte("run")) || !bytes.Contains(modulo, []byte("memory")) {
		t.Fatal("el módulo no exporta run y memory")
	}
	if modulo[len(modulo)-1] != 0x0B {
		t.Fatal("la función no termina con end")
	}
}

func TestCompilarLogicas(t *testing.T) {
	programa := []uint32{
		0xE3A000F0, // MOV r0, #0xF0
		0xE3A0100C, // MOV r1, #0x0C
		0xE0012001, // AND r2, r1, r1 -> 0x0C
		0xE1813000, // ORR r3, r1, r0 -> 0xFC
		0xE2618001, // BIC r8, r1, r1 -> 0 (se rechaza por r8)
	}
	_, err := CompilarA32(programa)
	if err == nil {
		t.Fatal("se esperaba rechazo por usar r4")
	}
	programa = programa[:4]
	modulo, err := CompilarA32(programa)
	if err != nil {
		t.Fatalf("CompilarA32 lógicas: %v", err)
	}
	if !bytes.HasPrefix(modulo, []byte{0x00, 0x61, 0x73, 0x6D}) {
		t.Fatal("cabecera WASM inválida")
	}
}

func TestCompilarRechazaNoRecompilable(t *testing.T) {
	// PUSH no está en el subconjunto (el SVC sí: es la frontera HLE).
	if _, err := CompilarA32([]uint32{0xE92D4800}); err == nil {
		t.Fatal("PUSH no debería ser recompilable en este subconjunto")
	}
}

// slebDecodificar deshace la codificación con signo para comprobar el ida y
// vuelta (el caso 64 = 0x40 necesita un byte extra para no leerse como -64).
func slebDecodificar(b []byte) int32 {
	var valor int32
	var desp uint
	for _, c := range b {
		valor |= int32(c&0x7F) << desp
		desp += 7
		if c&0x80 == 0 {
			if desp < 32 && c&0x40 != 0 {
				valor |= -1 << desp
			}
			break
		}
	}
	return valor
}

func TestSLEBIdaYVuelta(t *testing.T) {
	for _, v := range []int32{0, 1, 7, 0x40, 0x100, 1000, -1, -64, -0x200} {
		if got := slebDecodificar(sleb(v)); got != v {
			t.Fatalf("sleb(%d) decodifica %d (bytes % X)", v, got, sleb(v))
		}
	}
}

// TestCompilarRamaAdelanteA32 compila un bucle con un if (BEQ hacia adelante):
// suma sólo los elementos no nulos de un arreglo.
func TestCompilarRamaAdelanteA32(t *testing.T) {
	programa := []uint32{
		0xE3A01C01, // MOV r1, #0x100
		0xE3A03C02, // MOV r3, #0x200
		0xE3A02000, // MOV r2, #0
		0xE3A05C0A, // MOV r5, #0xA00
		0xE5910000, // LDR r0, [r1]
		0xE3500000, // CMP r0, #0
		0x0A000000, // BEQ +0 (salta el ADD)
		0xE0822000, // ADD r2, r2, r0
		0xE2811004, // ADD r1, r1, #4
		0xE2533001, // SUBS r3, r3, #1
		0x1AFFFFF8, // BNE -8
		0xE5852000, // STR r2, [r5]
	}
	modulo, err := CompilarA32(programa)
	if err != nil {
		t.Fatalf("CompilarA32 rama: %v", err)
	}
	if !bytes.Contains(modulo, []byte{opIf, 0x40}) {
		t.Fatal("el módulo no contiene el if de la rama hacia adelante")
	}
}

// TestCompilarBanderasA32 compila un bucle que usa BGE (N == V) sobre las
// banderas modeladas N/Z/C/V.
func TestCompilarBanderasA32(t *testing.T) {
	programa := []uint32{
		0xE3A01005, // MOV r1, #5
		0xE3A02000, // MOV r2, #0
		0xE0822001, // ADD r2, r2, r1
		0xE2511001, // SUBS r1, r1, #1
		0xE3510002, // CMP r1, #2
		0xAAFFFFFA, // BGE -5
	}
	modulo, err := CompilarA32(programa)
	if err != nil {
		t.Fatalf("CompilarA32 banderas: %v", err)
	}
	if !bytes.Contains(modulo, []byte{opBrIf}) {
		t.Fatal("el módulo no contiene la rama condicional")
	}
}

// TestCompilarLlamadaA32 compila una llamada BL a una subrutina que termina en
// BX LR: el banco de registros es compartido (globals de wasm).
func TestCompilarLlamadaA32(t *testing.T) {
	programa := []uint32{
		0xE3A01C01, // MOV r1, #0x100
		0xE3A03C02, // MOV r3, #0x200
		0xE3A02000, // MOV r2, #0
		0xE3A05C0A, // MOV r5, #0xA00
		0xE5910000, // LDR r0, [r1]
		0xEB000004, // BL sub (índice 11)
		0xE2811004, // ADD r1, r1, #4
		0xE2533001, // SUBS r3, r3, #1
		0x1AFFFFFA, // BNE -6
		0xE5852000, // STR r2, [r5]
		0xE12FFF1E, // BX LR
		0xE0822000, // sub: ADD r2, r2, r0
		0xE12FFF1E, // BX LR
	}
	modulo, err := CompilarA32(programa)
	if err != nil {
		t.Fatalf("CompilarA32 llamada: %v", err)
	}
	if !bytes.Contains(modulo, []byte{opCall, 0x01}) {
		t.Fatal("el módulo no contiene la llamada a la subrutina 1")
	}
	if !bytes.Contains(modulo, []byte{opReturn}) {
		t.Fatal("el módulo no contiene el retorno BX LR")
	}
}

// TestCompilarThumbBucle compila el bucle Thumb de suma con SUBS/BNE.
func TestCompilarThumbBucle(t *testing.T) {
	medias := []uint16{
		0x2140, // movs r1, #0x40
		0x2320, // movs r3, #32
		0x2200, // movs r2, #0
		0x2580, // movs r5, #0x80
		0x6808, // ldr r0, [r1]
		0x1812, // adds r2, r2, r0
		0x3104, // adds r1, #4
		0x3B01, // subs r3, #1
		0xD1FA, // bne -12
		0x602A, // str r2, [r5]
		0x4770, // bx lr
	}
	modulo, err := CompilarThumb(medias)
	if err != nil {
		t.Fatalf("CompilarThumb: %v", err)
	}
	if !bytes.Contains(modulo, []byte{opLoop, 0x40}) {
		t.Fatal("el módulo no contiene el bucle Thumb")
	}
}

// TestCompilarFronteraSVC fija el diseño de frontera HLE: el bloque devuelve el
// control en el SVC y se reanuda en otra función exportada, con el marco de
// registros en memoria lineal (entrar/salir).
func TestCompilarFronteraSVC(t *testing.T) {
	medias := []uint16{
		0x2000, // movs r0, #0
		0x2101, // movs r1, #1
		0xDF05, // svc #5
		0x1840, // adds r0, r0, r1
		0x4770, // bx lr
	}
	modulo, err := CompilarThumb(medias)
	if err != nil {
		t.Fatalf("CompilarThumb frontera: %v", err)
	}
	for _, nom := range []string{"run", "entrar", "salir", "bloque1"} {
		if !bytes.Contains(modulo, []byte(nom)) {
			t.Fatalf("falta la exportación %q", nom)
		}
	}
	if !bytes.Contains(modulo, []byte{opCall}) {
		t.Fatal("falta la llamada a salir en la frontera")
	}
}

// TestCompilarThumbIT fija que un bloque IT se compila como `if` con la
// condición estática del patrón.
func TestCompilarThumbIT(t *testing.T) {
	medias := []uint16{
		0x2000, // movs r0, #0
		0xBF08, // it eq
		0x2001, // moveq r0, #1
		0x4770, // bx lr
	}
	modulo, err := CompilarThumb(medias)
	if err != nil {
		t.Fatalf("CompilarThumb IT: %v", err)
	}
	if !bytes.Contains(modulo, []byte{opIf, 0x40}) {
		t.Fatal("el módulo no contiene el if del bloque IT")
	}
}

// TestCompilarBucleA32 compila un bucle con LDR/ADD/SUBS/BNE.
func TestCompilarBucleA32(t *testing.T) {
	programa := []uint32{
		0xE3A01C01, // MOV r1, #0x100
		0xE3A03040, // MOV r3, #64
		0xE3A02000, // MOV r2, #0
		0xE3A05C02, // MOV r5, #0x200
		0xE5910000, // LDR r0, [r1]
		0xE0822000, // ADD r2, r2, r0
		0xE2811004, // ADD r1, r1, #4
		0xE2533001, // SUBS r3, r3, #1
		0x1AFFFFFA, // BNE -6
		0xE5852000, // STR r2, [r5]
	}
	modulo, err := CompilarA32(programa)
	if err != nil {
		t.Fatalf("CompilarA32 bucle: %v", err)
	}
	if !bytes.Contains(modulo, []byte{opLoop, 0x40}) {
		t.Fatal("el módulo no contiene el bucle")
	}
	if !bytes.Contains(modulo, []byte{opI32Load, 0x02, 0x00}) {
		t.Fatal("el módulo no contiene la carga de memoria")
	}
}

// scriptNodeLegado entra por el marco (entrar), ejecuta run() y sale por
// el marco (salir), volcando r0..r7 y dos palabras de memoria como JSON.
const scriptNodeLegado = `
const fs = require('fs');
const [wasmPath] = process.argv.slice(2);
const bytes = fs.readFileSync(wasmPath);
WebAssembly.instantiate(bytes, {}).then(({ instance }) => {
  const dv = new DataView(instance.exports.memory.buffer);
  instance.exports.entrar();
  instance.exports.run();
  instance.exports.salir();
  const regs = [];
  for (let i = 0; i < 8; i++) regs.push(dv.getUint32(0x1000 + i * 4, true));
  console.log(JSON.stringify({
    regs, mem200: dv.getUint32(0x200, true), mem204: dv.getUint32(0x204, true),
  }));
}).catch((e) => { console.error(String(e)); process.exit(1); });
`

// TestCompilarLegadoBicMvnNode (condición del crítico A24): el emisor
// legado (wasm.go, el que usa cmd/engine vía CompilarA32) emitía BIC/MVN
// con el opcode 0x67 (i32.clz, no un NOT inexistente en WASM). Fijado
// ejecutando en Node el modulo de CompilarA32 y comparándolo contra el
// intérprete: bic r0,r1,#0x10 da 0xE0 (con clz daría 0xF0 & clz(0x10)=0x10)
// y mvn r2,r1 da ~0xF0. Limitación declarada: este subconjunto legado
// solo tiene globales r0..r7 (recompilableRegistro), así que el caso
// literal bic sp,sp,#7 no es compilable aquí (se fija el rechazo); el
// patrón discriminante equivalente se ejecuta en registros bajos.
func TestCompilarLegadoBicMvnNode(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node no disponible para el harness del legado: %v", err)
	}
	if _, err := CompilarA32([]uint32{0xE3CDD007}); err == nil ||
		!strings.Contains(err.Error(), "fuera del subconjunto") {
		t.Fatalf("bic sp,sp,#7 vía CompilarA32: err=%v, esperado rechazo r13 fuera del subconjunto legado", err)
	}
	programa := []uint32{
		0xE3A010F0, // mov r1,#0xF0
		0xE3C10010, // bic r0,r1,#0x10 -> 0xE0
		0xE1E02001, // mvn r2,r1 -> 0xFFFFFF0F
		0xE3A05C02, // mov r5,#0x200
		0xE5850000, // str r0,[r5]
		0xE5852004, // str r2,[r5,#4]
	}
	modulo, err := CompilarA32(programa)
	if err != nil {
		t.Fatalf("CompilarA32 bic/mvn: %v", err)
	}
	// La emisión ya no usa 0x67 como supuesta NOT: BIC = xor(-1) + and,
	// MVN = xor(-1) + global.set r2.
	if !bytes.Contains(modulo, []byte{opI32Const, 0x7F, opI32Xor, opI32And}) {
		t.Fatalf("el módulo no contiene la secuencia BIC xor(-1),and: % X", modulo)
	}
	if !bytes.Contains(modulo, []byte{opI32Const, 0x7F, opI32Xor, opGlobalSet, 2}) {
		t.Fatalf("el módulo no contiene la secuencia MVN xor(-1),set r2: % X", modulo)
	}
	if bytes.Contains(modulo, []byte{0x67, opI32And}) {
		t.Fatalf("el módulo aún contiene el patrón legado clz(x),and: % X", modulo)
	}
	// Referencia: intérprete real sobre las mismas palabras.
	regs := &core.Registros{}
	mem := core.NuevaMemoriaPlana(0x1000, nil)
	for i, p := range programa {
		mem.Escribir32(uint32(i*4), p)
	}
	it := cpu.NuevoInterpretador(regs, mem, nil)
	for i := range programa {
		if err := it.Paso(); err != nil {
			t.Fatalf("paso intérprete %d: %v", i, err)
		}
	}
	// Ejecución en Node del módulo legado (entrar/run/salir por el marco).
	dir := t.TempDir()
	rutaWasm := filepath.Join(dir, "legado.wasm")
	rutaScript := filepath.Join(dir, "correr.js")
	if err := os.WriteFile(rutaWasm, modulo, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rutaScript, []byte(scriptNodeLegado), 0o644); err != nil {
		t.Fatal(err)
	}
	salida, err := exec.Command("node", rutaScript, rutaWasm).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("node legado falló: %v stderr=%s", err, ee.Stderr)
		}
		t.Fatalf("node legado: %v", err)
	}
	var res struct {
		Regs   []uint32 `json:"regs"`
		Mem200 uint32   `json:"mem200"`
		Mem204 uint32   `json:"mem204"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(salida), &res); err != nil {
		t.Fatalf("JSON de node inválido (%q): %v", salida, err)
	}
	if len(res.Regs) != 8 {
		t.Fatalf("regs de node=%v, esperados 8", res.Regs)
	}
	for _, r := range []uint32{0, 1, 2, 5} {
		if res.Regs[r] != regs.R[r] {
			t.Fatalf("r%d node=0x%08X intérprete=0x%08X", r, res.Regs[r], regs.R[r])
		}
	}
	if res.Regs[0] != 0xE0 || res.Regs[2] != 0xFFFFFF0F {
		t.Fatalf("node r0=0x%08X r2=0x%08X, esperado 0xE0/0xFFFFFF0F (clz daría 0x10/%d)", res.Regs[0], res.Regs[2], 0x18)
	}
	if res.Mem200 != mem.Leer32(0x200) || res.Mem204 != mem.Leer32(0x204) {
		t.Fatalf("mem node=[0x%08X,0x%08X] intérprete=[0x%08X,0x%08X]", res.Mem200, res.Mem204, mem.Leer32(0x200), mem.Leer32(0x204))
	}
}
