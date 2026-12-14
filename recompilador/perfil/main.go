// perfil es el instrumento reproducible A2: traza PCs ejecutadas con el
// intérprete real sobre el IPA (mismo patrón de sonda que cmd/ipaejecutar:
// PC+Thumb antes de cada Paso) y las clasifica contra los bloques que
// DescubrirBloques+Resumen producen sobre una instantánea de los segmentos
// del Mach-O. Nada se enchufa al motor: el perfil solo mide.
//
// Costes etiquetados: descubrimiento (frío: una vez por bloque descubierto)
// y ejecución IR (caliente: desde el mismo estado inicial y con el mismo
// presupuesto de pasos que la traza, hasta la primera frontera).
//
// Uso: go run ./recompilador/perfil <ruta.ipa> [pasos]
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"nucleo/core"
	"nucleo/cpu"
	"nucleo/loader"
	"nucleo/maquina"
	"nucleo/recompilador"
)

func salirErr(formato string, args ...any) {
	fmt.Fprintf(os.Stderr, formato+"\n", args...)
	os.Exit(1)
}

// nombreOpCPU etiqueta una operación decodificada para el desglose.
func nombreOpCPU(op cpu.Operacion) string {
	switch op {
	case cpu.OperacionNoImplementada:
		return "no-implementada"
	case cpu.OperacionMOV:
		return "mov"
	case cpu.OperacionADD:
		return "add"
	case cpu.OperacionSUB:
		return "sub"
	case cpu.OperacionCMP:
		return "cmp"
	case cpu.OperacionB:
		return "b"
	case cpu.OperacionBL:
		return "bl"
	case cpu.OperacionLDR:
		return "ldr"
	case cpu.OperacionSTR:
		return "str"
	case cpu.OperacionAND:
		return "and"
	case cpu.OperacionORR:
		return "orr"
	case cpu.OperacionEOR:
		return "eor"
	case cpu.OperacionBIC:
		return "bic"
	case cpu.OperacionMVN:
		return "mvn"
	case cpu.OperacionADC:
		return "adc"
	case cpu.OperacionSBC:
		return "sbc"
	case cpu.OperacionRSB:
		return "rsb"
	case cpu.OperacionRSC:
		return "rsc"
	case cpu.OperacionCMN:
		return "cmn"
	case cpu.OperacionTST:
		return "tst"
	case cpu.OperacionTEQ:
		return "teq"
	case cpu.OperacionMUL:
		return "mul"
	case cpu.OperacionMLA:
		return "mla"
	case cpu.OperacionMULL:
		return "mull"
	case cpu.OperacionSVC:
		return "svc"
	case cpu.OperacionBX:
		return "bx"
	case cpu.OperacionLDRB:
		return "ldrb"
	case cpu.OperacionSTRB:
		return "strb"
	case cpu.OperacionLDRH:
		return "ldrh"
	case cpu.OperacionSTRH:
		return "strh"
	case cpu.OperacionLDM:
		return "ldm"
	case cpu.OperacionSTM:
		return "stm"
	case cpu.OperacionLDRSB:
		return "ldrsb"
	case cpu.OperacionLDRSH:
		return "ldrsh"
	case cpu.OperacionMRS:
		return "mrs"
	case cpu.OperacionMSR:
		return "msr"
	case cpu.OperacionMOVW:
		return "movw"
	case cpu.OperacionMOVT:
		return "movt"
	case cpu.OperacionPUSH:
		return "push"
	case cpu.OperacionPOP:
		return "pop"
	case cpu.OperacionLDRD:
		return "ldrd"
	case cpu.OperacionSTRD:
		return "strd"
	case cpu.OperacionTBB:
		return "tbb"
	case cpu.OperacionTBH:
		return "tbh"
	case cpu.OperacionCBZ:
		return "cbz"
	case cpu.OperacionCBNZ:
		return "cbnz"
	case cpu.OperacionBLX:
		return "blx"
	case cpu.OperacionCoproc:
		return "coproc"
	case cpu.OperacionVFPPila:
		return "vfp-pila"
	case cpu.OperacionVFP:
		return "vfp"
	case cpu.OperacionExtender:
		return "extender"
	case cpu.OperacionNOP:
		return "nop"
	default:
		return "otra"
	}
}

// bloqueCompilable: todas las instrucciones tienen semántica IR (el SVC
// cuenta como frontera soportada, no como hueco).
func bloqueCompilable(b *recompilador.Bloque) bool {
	for _, ins := range b.Instrs {
		if ins.Op == recompilador.IROpNoSoportada {
			return false
		}
	}
	return len(b.Instrs) > 0
}

// scriptNodeA24 mide EN NODE, con cronómetros separados dentro del
// proceso: instanciación (solo WebAssembly.instantiate) y ejecución
// (solo run()); la carga de imagen/marco entre ambas queda fuera de los
// dos cronómetros. Devuelve medianas en µs, marco final y el SHA-256 de
// la memoria lineal final fuera del marco [76,tamano) —sin escribirla a
// disco, para no duplicar la huella temporal de la imagen guest—.
const scriptNodeA24 = `
const fs = require('fs');
const crypto = require('crypto');
const [wasmPath, framePath, imgPath, tamanoStr, itersStr] = process.argv.slice(2);
const tamano = parseInt(tamanoStr, 10);
const iters = parseInt(itersStr || '21', 10);
const frame = JSON.parse(fs.readFileSync(framePath, 'utf8'));
const bytes = fs.readFileSync(wasmPath);
const image = fs.readFileSync(imgPath);
function mediana(a) { const s = [...a].sort((x, y) => x - y); return s[Math.floor(s.length / 2)]; }
(async () => {
  const inst = [], runs = [];
  let ultimo = null, dvUltimo = null;
  for (let k = 0; k < iters; k++) {
    const t0 = performance.now();
    const { instance } = await WebAssembly.instantiate(bytes, {});
    const t1 = performance.now(); inst.push((t1 - t0) * 1000);
    const mem = new Uint8Array(instance.exports.memory.buffer);
    mem.set(image, 0);
    const dv = new DataView(instance.exports.memory.buffer);
    frame.regs.forEach((v, i) => dv.setUint32(i * 4, v >>> 0, true));
    dv.setUint32(64, frame.cpsr >>> 0, true);
    const t2 = performance.now();
    instance.exports.run();
    const t3 = performance.now(); runs.push((t3 - t2) * 1000);
    ultimo = instance; dvUltimo = dv;
  }
  const regs = [];
  for (let i = 0; i < 16; i++) regs.push(dvUltimo.getUint32(i * 4, true));
  const memHash = crypto.createHash('sha256')
    .update(Buffer.from(ultimo.exports.memory.buffer, 76, tamano - 76)).digest('hex');
  console.log(JSON.stringify({
    regs, cpsr: dvUltimo.getUint32(64, true),
    estado: dvUltimo.getUint32(68, true), id: dvUltimo.getInt32(72, true),
    instUs: mediana(inst), runUs: mediana(runs), memHash,
  }));
})().catch((e) => { console.error(String(e)); process.exit(1); });
`

type salidaWASMNodeA24 struct {
	Regs    []uint32 `json:"regs"`
	CPSR    uint32   `json:"cpsr"`
	Estado  uint32   `json:"estado"`
	Id      int32    `json:"id"`
	InstUs  float64  `json:"instUs"`
	RunUs   float64  `json:"runUs"`
	MemHash string   `json:"memHash"`
}

// medirWASMNodeA24 instancia y ejecuta el módulo en Node sobre la imagen
// guest inicial (memoria lineal multipágina) y devuelve marco final, el
// SHA-256 de la memoria final fuera del marco y las medianas con
// cronómetro propio por fase.
func medirWASMNodeA24(modulo []byte, inicial core.Registros, imagen []byte, iteraciones int) (salidaWASMNodeA24, [32]byte, error) {
	var salida salidaWASMNodeA24
	var hash [32]byte
	if _, err := exec.LookPath("node"); err != nil {
		return salida, hash, fmt.Errorf("node no disponible: %v", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return salida, hash, fmt.Errorf("home del usuario: %v", err)
	}
	dir := filepath.Join(home, "Develop", ".tmp", fmt.Sprintf("perfil-wasm-a24-%d", os.Getpid()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return salida, hash, err
	}
	defer os.RemoveAll(dir)
	rutaWasm := filepath.Join(dir, "mod.wasm")
	rutaMarco := filepath.Join(dir, "marco.json")
	rutaImg := filepath.Join(dir, "imagen.bin")
	rutaScript := filepath.Join(dir, "correr.js")
	for ruta, datos := range map[string][]byte{
		rutaWasm:   modulo,
		rutaImg:    imagen,
		rutaScript: []byte(scriptNodeA24),
	} {
		if err := os.WriteFile(ruta, datos, 0o644); err != nil {
			return salida, hash, err
		}
	}
	datosMarco, _ := json.Marshal(map[string]any{"regs": inicial.R, "cpsr": inicial.CPSR})
	if err := os.WriteFile(rutaMarco, datosMarco, 0o644); err != nil {
		return salida, hash, err
	}
	salidaCmd, err := exec.Command("node", rutaScript, rutaWasm, rutaMarco, rutaImg, strconv.Itoa(len(imagen)), strconv.Itoa(iteraciones)).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return salida, hash, fmt.Errorf("node: %v stderr=%s", err, ee.Stderr)
		}
		return salida, hash, err
	}
	if err := json.Unmarshal(bytes.TrimSpace(salidaCmd), &salida); err != nil {
		return salida, hash, fmt.Errorf("JSON de node inválido (%q): %v", salidaCmd, err)
	}
	rawHash, err := hex.DecodeString(salida.MemHash)
	if err != nil || len(rawHash) != 32 {
		return salida, hash, fmt.Errorf("memHash inválido (%q): %v", salida.MemHash, err)
	}
	copy(hash[:], rawHash)
	return salida, hash, nil
}

// scriptNodeInstA38 solo instancia el módulo y devuelve los µs de
// WebAssembly.instantiate (el arranque del proceso Node queda fuera).
const scriptNodeInstA38 = `
const fs = require('fs');
const bytes = fs.readFileSync(process.argv[2]);
(async () => {
  const t0 = performance.now();
  await WebAssembly.instantiate(bytes, {});
  console.log((performance.now() - t0) * 1000);
})().catch((e) => { console.error(String(e)); process.exit(1); });
`

// medirInstanciacionA38 cronometra la instanciación de un módulo en Node
// (proceso por llamada; solo el instantiate dentro del proceso cuenta).
func medirInstanciacionA38(modulo []byte) (time.Duration, error) {
	if _, err := exec.LookPath("node"); err != nil {
		return 0, fmt.Errorf("node no disponible: %v", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return 0, fmt.Errorf("home del usuario: %v", err)
	}
	dir := filepath.Join(home, "Develop", ".tmp", fmt.Sprintf("perfil-inst-a38-%d", os.Getpid()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	rutaWasm := filepath.Join(dir, "mod.wasm")
	rutaScript := filepath.Join(dir, "instanciar.js")
	if err := os.WriteFile(rutaWasm, modulo, 0o644); err != nil {
		return 0, err
	}
	if err := os.WriteFile(rutaScript, []byte(scriptNodeInstA38), 0o644); err != nil {
		return 0, err
	}
	salidaCmd, err := exec.Command("node", rutaScript, rutaWasm).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return 0, fmt.Errorf("node: %v stderr=%s", err, ee.Stderr)
		}
		return 0, err
	}
	us, err := strconv.ParseFloat(strings.TrimSpace(string(salidaCmd)), 64)
	if err != nil {
		return 0, fmt.Errorf("salida de instanciación inválida (%q): %v", salidaCmd, err)
	}
	return time.Duration(us * 1000), nil
}

// pasoMaquinaExacto ejecuta UN paso de instrucción con el mismo patrón
// de eventos que la traza del perfil: Paso + (si queda terminada)
// AtenderFlujoEventos, reintentando en iteraciones sin paso ejecutado
// cuando atender devuelve evento, y parando solo cuando sigue terminada
// tras atender. Devuelve (ejecutado, seguir). Lo comparten traspaso,
// continuación y referencia pura del segmento mixto (A26) para que los
// tres recorran idénticas fronteras de eventos.
func pasoMaquinaExacto(m *maquina.Maquina) (bool, bool) {
	for giros := 0; giros < 100000; giros++ {
		antes := m.Pasos
		if err := m.Paso(); err != nil {
			return false, false
		}
		ejecutado := m.Pasos > antes
		if m.Terminada() {
			if m.AtenderFlujoEventos() {
				if ejecutado {
					return true, true
				}
				continue
			}
			if m.Terminada() {
				return ejecutado, false
			}
			if ejecutado {
				return true, true
			}
			continue
		}
		return ejecutado, true
	}
	return false, false
}

// correrHastaMaquina lleva la máquina hasta objetivo pasos ejecutados
// (hechos ya ejecutados) y devuelve el total alcanzado.
func correrHastaMaquina(m *maquina.Maquina, objetivo, hechos int) int {
	for hechos < objetivo {
		ejecutado, seguir := pasoMaquinaExacto(m)
		if ejecutado {
			hechos++
		}
		if !seguir {
			break
		}
	}
	return hechos
}

func main() {
	if len(os.Args) < 2 {
		salirErr("uso: perfil <ruta.ipa> [pasos]")
	}
	pasos := 100000
	if len(os.Args) > 2 {
		if n, err := strconv.Atoi(os.Args[2]); err == nil && n > 0 {
			pasos = n
		}
	}
	datos, err := os.ReadFile(os.Args[1])
	if err != nil {
		salirErr("leer IPA: %v", err)
	}
	info, err := loader.LeerIPA(datos)
	if err != nil {
		salirErr("LeerIPA: %v", err)
	}
	img, err := loader.CargarMachO(info.Binario)
	if err != nil {
		salirErr("CargarMachO: %v", err)
	}
	var fin uint32
	for dir, segmento := range img.Segmentos {
		if dir+uint32(len(segmento)) > fin {
			fin = dir + uint32(len(segmento))
		}
	}
	if fin == 0 {
		salirErr("sin segmentos")
	}
	tamano := fin + 0x4000000 // mismo margen que cmd/ipaejecutar
	if tamano < 0x10000 {
		tamano = 0x10000
	}

	// Setup de máquina (idéntico en ambas rutas; su coste no se mezcla con
	// los tiempos calientes: la comparación de equivalencia reutiliza esta
	// misma clausura en una segunda máquina solo para fijar el estado del
	// intérprete en la frontera de la ruta IR).
	nuevaMaquina := func() *maquina.Maquina {
		mm := maquina.Nueva(tamano)
		if err := mm.Cargar(datos); err != nil {
			salirErr("cargar en máquina: %v", err)
		}
		mm.CargarRecursos(info.Contenidos)
		// Cebado idéntico al arnés (cmd/ipaejecutar:879): hasta 24 pasos antes
		// de reiniciar; el estado HLE que registran persiste tras el reinicio y
		// es lo que permite a la traza larga seguir entregando eventos.
		for i := 0; i < 24; i++ {
			if err := mm.Paso(); err != nil || mm.Instantanea().Terminada {
				break
			}
		}
		if err := mm.Reiniciar(); err != nil {
			salirErr("reiniciar: %v", err)
		}
		if strings.Contains(info.Info["UIDeviceFamily"], "2") {
			mm.HLE.ConfigurarPantalla(768, 1024) // iPad, como ipaejecutar
		}
		return mm
	}
	m := nuevaMaquina()

	// Instantánea de código (solo segmentos) para el descubrimiento frío,
	// y estado inicial idéntico para ambas rutas.
	memSnap := core.NuevaMemoriaPlana(fin, nil)
	for dir, segmento := range img.Segmentos {
		for off := 0; off+4 <= len(segmento); off += 4 {
			memSnap.Escribir32(dir+uint32(off), binary.LittleEndian.Uint32(segmento[off:]))
		}
		for off := (len(segmento) / 4) * 4; off < len(segmento); off++ {
			memSnap.Escribir8(dir+uint32(off), segmento[off])
		}
	}
	regsIniciales := *m.Registros
	entrada := recompilador.ClaveBloque{Dir: m.Registros.R[15] &^ 1, Thumb: m.CPU.Thumb}
	// Instantánea completa para la ejecución IR caliente: la pila y los
	// datos viven fuera de los segmentos y la instantánea de código no
	// basta para los accesos LDR/STR del arranque.
	memHot := core.NuevaMemoriaPlana(tamano, nil)
	if dst, src := memHot.Rango(0, tamano), m.Memoria.Rango(0, tamano); dst != nil && src != nil {
		copy(dst, src)
	}
	// Imagen inicial para la ruta WASM (A24): copia previa a cualquier
	// ejecución IR (memHot se muta hasta la frontera).
	memInicial := append([]byte(nil), memHot.Rango(0, tamano)...)

	// Traza con el intérprete (referencia): PC+Thumb antes de cada Paso, con
	// el mismo patrón de eventos que cmd/ipaejecutar (si la máquina queda a
	// la espera de un evento UIKit, AtenderFlujoEventos lo entrega; si no
	// hay evento, la traza corta ahí en vez de girar sobre el PC final).
	traza := make([]recompilador.ClaveBloque, 0, pasos)
	// Destinos efectivos BLX-reg (A33): se registran EN la traza misma,
	// antes de cada Paso, para no depender de una segunda instancia de
	// máquina (cuyo historial diverge de la traza en la primera frontera
	// de evento). Prefiltro por patrón de codificación + confirmación por
	// decoder; el destino es el valor del registro Rm (Rm=15: PC+8 en
	// ARM, PC+4 en Thumb, como leerRegistro del intérprete) agrupado como
	// clave {Dir, Thumb}. Alcances (condición A33): `desajustes` cuenta
	// solo el sentido mapa→prefiltro (BLX según mapa/A32 sin destino
	// registrado) y el conteo inverso cuenta prefiltro→mapa; el
	// prefiltro Thumb exige bits 2-0 == 0 (los BLX-reg Thumb con bits
	// 2-0 ≠ 0 que el decoder acepta quedan fuera de este registro).
	destinosPorPaso33 := map[int]recompilador.ClaveBloque{}
	decTrazaARM := &cpu.Decodificador{}
	decTrazaThumb := &cpu.Decodificador{Thumb: true}
	erroresInterp := 0
	eventos := 0
	inicioInterp := time.Now()
	for i := 0; i < pasos; i++ {
		claveActual33 := recompilador.ClaveBloque{Dir: m.Registros.R[15] &^ 1, Thumb: m.CPU.Thumb}
		traza = append(traza, claveActual33)
		{
			var insBLX cpu.Instruccion
			var esBLX33 bool
			if claveActual33.Thumb {
				if uint64(claveActual33.Dir)+2 <= uint64(m.Memoria.Tamano()) {
					media := m.Memoria.Leer16(claveActual33.Dir)
					if media&0xFF87 == 0x4780 {
						insBLX = decTrazaThumb.Decodificar(uint32(media))
						esBLX33 = insBLX.Valida && insBLX.Operacion == cpu.OperacionBLX && insBLX.Tipo != cpu.OperandoInmediato
					}
				}
			} else if uint64(claveActual33.Dir)+4 <= uint64(m.Memoria.Tamano()) {
				palabra := m.Memoria.Leer32(claveActual33.Dir)
				if palabra&0x0FFFFFF0 == 0x012FFF30 { // BLX-reg ARM (0x012FFF3n); 0x...10 sería BX
					insBLX = decTrazaARM.Decodificar(palabra)
					esBLX33 = insBLX.Valida && insBLX.Operacion == cpu.OperacionBLX && insBLX.Tipo != cpu.OperandoInmediato
				}
			}
			if esBLX33 {
				valorRm := uint32(0)
				if insBLX.Rm == 15 {
					if claveActual33.Thumb {
						valorRm = claveActual33.Dir + 4
					} else {
						valorRm = claveActual33.Dir + 8
					}
				} else if insBLX.Rm < 16 {
					valorRm = m.Registros.R[insBLX.Rm]
				}
				destinosPorPaso33[i] = recompilador.ClaveBloque{Dir: valorRm &^ 1, Thumb: valorRm&1 != 0}
			}
		}
		if err := m.Paso(); err != nil {
			erroresInterp++
			break
		}
		if m.Terminada() {
			// Patrón exacto del arnés (cmd/ipaejecutar:2881): si el evento
			// sigue en curso, AtenderFlujoEventos limpia `terminada` aunque
			// no entregue nada nuevo y el bucle debe seguir; solo se corta
			// si sigue terminada tras atender.
			if m.AtenderFlujoEventos() {
				eventos++
				continue
			}
			if m.Terminada() {
				break
			}
		}
	}
	tiempoInterp := time.Since(inicioInterp)

	// Descubrimiento frío: primero el grafo estático desde la entrada; los
	// PCs ejecutados que queden fuera (saltos indirectos) se descubren por
	// demanda con cota de bloques. Todo PC clasificado queda marcado.
	bloques := map[recompilador.ClaveBloque]*recompilador.Bloque{}
	clasificado := map[recompilador.ClaveBloque]bool{}
	cubierto := map[recompilador.ClaveBloque]bool{}
	fusionar := func(nuevos map[recompilador.ClaveBloque]*recompilador.Bloque) {
		for clave, blk := range nuevos {
			if _, existe := bloques[clave]; !existe {
				bloques[clave] = blk
			}
			comp := bloqueCompilable(blk)
			for _, ins := range blk.Instrs {
				c := recompilador.ClaveBloque{Dir: ins.PC &^ 1, Thumb: ins.Thumb}
				clasificado[c] = true
				if comp {
					cubierto[c] = true
				}
			}
		}
	}
	erroresDesc := 0
	llamadasExtra := 0
	tiempoDesc := time.Duration(0)
	inicioDesc := time.Now()
	if descubiertos, err := recompilador.DescubrirBloquesConLimites(
		memSnap, entrada, 1000000, recompilador.MaxInstrsPorBloqueDefecto); err == nil {
		fusionar(descubiertos)
	} else {
		erroresDesc++
	}
	tiempoDesc += time.Since(inicioDesc)
	unicas := map[recompilador.ClaveBloque]bool{}
	ordenUnicas := []recompilador.ClaveBloque{}
	for _, c := range traza {
		if !unicas[c] {
			unicas[c] = true
			ordenUnicas = append(ordenUnicas, c)
		}
	}
	for _, c := range ordenUnicas {
		if clasificado[c] {
			continue
		}
		llamadasExtra++
		inicioDesc = time.Now()
		descubiertos, err := recompilador.DescubrirBloquesConLimites(
			memSnap, c, 64, recompilador.MaxInstrsPorBloqueDefecto)
		tiempoDesc += time.Since(inicioDesc)
		if err != nil {
			erroresDesc++
			clasificado[c] = true // fallback: esa PC no es compilable
			continue
		}
		fusionar(descubiertos)
	}

	// Métricas sobre la traza (definiciones en la salida).
	visitasCubiertas := 0
	rachas := 0
	rachaMax := 0
	racha := 0
	for _, c := range traza {
		if cubierto[c] {
			visitasCubiertas++
			racha++
			if racha > rachaMax {
				rachaMax = racha
			}
		} else {
			if racha > 0 {
				rachas++
			}
			racha = 0
		}
	}
	if racha > 0 {
		rachas++
	}
	unicasCubiertas := 0
	for _, c := range ordenUnicas {
		if cubierto[c] {
			unicasCubiertas++
		}
	}
	resumen := recompilador.Resumen(bloques)
	compilables := 0
	for _, blk := range bloques {
		if bloqueCompilable(blk) {
			compilables++
		}
	}
	// Métrica de decisión VFP (§7 de DISENO): visitas de la traza que caen
	// en bloques que contienen al menos una instrucción VFP/vfp-pila,
	// clasificados por la operación decodificada original (OpCPU), sin
	// tocar el predicado de compilable.
	vfpPCs := map[recompilador.ClaveBloque]bool{}
	bloquesConVFP := 0
	for _, blk := range bloques {
		conVFP := false
		for _, ins := range blk.Instrs {
			if ins.OpCPU == cpu.OperacionVFP || ins.OpCPU == cpu.OperacionVFPPila {
				conVFP = true
				break
			}
		}
		if conVFP {
			bloquesConVFP++
			for _, ins := range blk.Instrs {
				vfpPCs[recompilador.ClaveBloque{Dir: ins.PC &^ 1, Thumb: ins.Thumb}] = true
			}
		}
	}
	visitasVFP := 0
	unicasVFP := map[recompilador.ClaveBloque]bool{}
	for _, c := range traza {
		if vfpPCs[c] {
			visitasVFP++
			unicasVFP[c] = true
		}
	}

	// Snapshot de contadores de cobertura ANTES de la extensión dinámica:
	// el predicado y las cifras publicadas no cambian por los bloques que
	// la ventana dinámica añada después (A22).
	bloquesPre := len(bloques)
	porOpPre := map[cpu.Operacion]int{}
	// Diagnóstico de guarda sobre el mapa previo (A22): qué contraparte ya
	// había antes de la extensión, y op IR por PC para contar BLX-reg
	// ejecutados en el prefijo comparable.
	hayBlxPre, haySVCPre := false, false
	opPorPC := map[recompilador.ClaveBloque]recompilador.OpIR{}
	for _, blk := range bloques {
		for _, ins := range blk.Instrs {
			if ins.Op == recompilador.IROpNoSoportada {
				porOpPre[ins.OpCPU]++
			}
			switch ins.Op {
			case recompilador.IROpBlxReg:
				hayBlxPre = true
			case recompilador.IROpSVC:
				haySVCPre = true
			}
			opPorPC[recompilador.ClaveBloque{Dir: ins.PC &^ 1, Thumb: ins.Thumb}] = ins.Op
		}
	}

	// Ruta de conexión IR (A21/A22, vía EjecutarParaEjecucion-Go, NO el
	// emisor WASM): mismo estado inicial y mismo presupuesto de pasos que
	// la traza. Al parar en frontera sin-bloque cuyo destino SÍ fue
	// observado en la traza, se descubre desde ahí, se añade al conjunto y
	// se re-chequea la guarda; solo si la ventana extendida pasa se
	// continúa. Si la guarda extendida rechaza, esa rechazo es la NUEVA
	// frontera declarada (el destino añadido no se ejecuta). La ventana
	// comparable termina ahí, sin extrapolar. El escaneo de guarda
	// BLX+SVC se cronometra APARTE (condición del crítico A21) y se
	// re-chequea tras cada extensión, acumulando en tiempoGuardia.
	conteoTraza := map[recompilador.ClaveBloque]int{}
	for _, c := range traza {
		conteoTraza[c]++
	}
	regsHot := regsIniciales
	inicioGuardia := time.Now()
	errConexion := recompilador.ComprobarVentanaBlxSVC(bloques)
	tiempoGuardia := time.Since(inicioGuardia)
	var fr recompilador.Frontera
	tiempoHot := time.Duration(0)
	tiempoDescDinamico := time.Duration(0)
	pasosTotalIR := 0
	bloquesTotalIR := 0
	bloquesDesdeDestino := 0
	detalleBloquesDinamicos := []string{}
	destinosAnadidos := []recompilador.ClaveBloque{}
	anadidos := map[recompilador.ClaveBloque]bool{}
	claveActual := entrada
	for errConexion == nil {
		presupuesto := len(traza) - pasosTotalIR
		if presupuesto <= 0 {
			break
		}
		inicioHot := time.Now()
		fr = recompilador.EjecutarIR(&regsHot, memHot, bloques, claveActual, presupuesto)
		tiempoHot += time.Since(inicioHot)
		pasosTotalIR += fr.Instrucciones
		bloquesTotalIR += fr.Bloques
		if fr.Motivo != recompilador.FronteraSinBloque {
			break
		}
		destino := recompilador.ClaveBloque{Dir: fr.PC &^ 1, Thumb: fr.Thumb}
		if conteoTraza[destino] == 0 || anadidos[destino] {
			break
		}
		inicioDesc := time.Now()
		// Se descubre sobre la memoria completa (memHot, ya mutada por la
		// ejecución IR hasta aquí): los stubs dinámicos viven fuera de los
		// segmentos del Mach-O y no están en memSnap.
		nuevos, errDesc := recompilador.DescubrirBloquesConLimites(
			memHot, destino, 4096, recompilador.MaxInstrsPorBloqueDefecto)
		tiempoDescDinamico += time.Since(inicioDesc)
		if errDesc != nil {
			break
		}
		bloquesDesdeDestino += len(nuevos)
		if blkDest := nuevos[destino]; blkDest != nil {
			detalleBloquesDinamicos = append(detalleBloquesDinamicos,
				fmt.Sprintf("%s(term=%s,svc=%d,instrs=%d)", destino, blkDest.Termino, blkDest.Servicio, len(blkDest.Instrs)))
		}
		fusionar(nuevos)
		anadidos[destino] = true
		destinosAnadidos = append(destinosAnadidos, destino)
		inicioGuardia = time.Now()
		errConexion = recompilador.ComprobarVentanaBlxSVC(bloques)
		tiempoGuardia += time.Since(inicioGuardia)
		claveActual = destino
	}

	// Instrucciones ejecutadas antes de la frontera: descuento GENÉRICO
	// que solo aplica si la frontera fuera SVC/NoSoportada (EjecutarIR
	// cuenta esa instrucción frontera pero para antes de ejecutarla, con
	// el PC en ella). Si el motivo es otro (p. ej. sin-bloque, como en
	// A22), el descuento no se dispara y el conteo ya excluye la SVC
	// nunca alcanzada. La equivalencia lleva al intérprete hasta
	// ejecutadosAntesFrontera, no hasta el conteo bruto.
	ejecutadosAntesFrontera := pasosTotalIR
	if (fr.Motivo == recompilador.FronteraSVC || fr.Motivo == recompilador.FronteraNoSoportada) && ejecutadosAntesFrontera > 0 {
		ejecutadosAntesFrontera--
	}
	blxRegPrefijo := 0
	for i := 0; i < ejecutadosAntesFrontera && i < len(traza); i++ {
		if opPorPC[traza[i]] == recompilador.IROpBlxReg {
			blxRegPrefijo++
		}
	}

	// Equivalencia en la frontera: el intérprete (máquina fresca con el
	// mismo setup, coste excluido de los tiempos calientes) se lleva
	// hasta el mismo número de pasos y se comparan registros, CPSR, PC,
	// modo y memoria completa.
	eqRegs, eqCPSR, eqPC, eqThumb, eqMem := false, false, false, false, false
	if ejecutadosAntesFrontera > 0 {
		if ejecutadosAntesFrontera >= len(traza) {
			eqRegs = regsHot.R == m.Registros.R
			eqCPSR = regsHot.CPSR == m.Registros.CPSR
			eqPC = regsHot.R[15] == m.Registros.R[15]
			eqThumb = fr.Thumb == m.CPU.Thumb
			eqMem = bytes.Equal(memHot.Rango(0, tamano), m.Memoria.Rango(0, tamano))
		} else {
			m2 := nuevaMaquina()
			for i := 0; i < ejecutadosAntesFrontera; i++ {
				if err := m2.Paso(); err != nil {
					break
				}
				if m2.Terminada() {
					if m2.AtenderFlujoEventos() {
						continue
					}
					if m2.Terminada() {
						break
					}
				}
			}
			eqRegs = regsHot.R == m2.Registros.R
			eqCPSR = regsHot.CPSR == m2.Registros.CPSR
			eqPC = regsHot.R[15] == m2.Registros.R[15]
			eqThumb = fr.Thumb == m2.CPU.Thumb
			eqMem = bytes.Equal(memHot.Rango(0, tamano), m2.Memoria.Rango(0, tamano))
		}
	}

	// Ruta WASM emitido (A24): conjunto de emisión = CIERRE ACOTADO de
	// sucesores estáticos desde los bloques EJECUTADOS en la ventana
	// comparable (los que contienen traza[:ejecutadosAntesFrontera]) más
	// los destinos dinámicos añadidos (A22, p. ej. el stub SVC), siguiendo
	// Sucesores en el mapa de bloques hasta cerrarlo o agotar la cota
	// maxCierreA24 —política de cierre explícita de A24: el emisor sigue
	// exigiendo todo sucesor dentro del mapa (si falta, falla claro) y
	// ningún salto se inventa—. Emisión (mediana de N), instanciación en
	// Node y ejecución en Node se cronometran por separado, nunca
	// mezclados. Los motivos de incompatibilidad se diagnostican espejo
	// parcial de validarEmision (emisor.go) solo para imprimirlos; la
	// emisión en sí la decide EmitirWASMConPaginas.
	clavesOrdenadas := make([]recompilador.ClaveBloque, 0, len(bloques))
	for clave := range bloques {
		clavesOrdenadas = append(clavesOrdenadas, clave)
	}
	sort.Slice(clavesOrdenadas, func(i, j int) bool {
		if clavesOrdenadas[i].Dir != clavesOrdenadas[j].Dir {
			return clavesOrdenadas[i].Dir < clavesOrdenadas[j].Dir
		}
		return !clavesOrdenadas[i].Thumb && clavesOrdenadas[j].Thumb
	})
	bloquePorPC := map[recompilador.ClaveBloque]*recompilador.Bloque{}
	for _, clave := range clavesOrdenadas {
		blk := bloques[clave]
		for _, ins := range blk.Instrs {
			c := recompilador.ClaveBloque{Dir: ins.PC &^ 1, Thumb: ins.Thumb}
			if _, existe := bloquePorPC[c]; !existe {
				bloquePorPC[c] = blk
			}
		}
	}
	rutaSet := map[recompilador.ClaveBloque]*recompilador.Bloque{}
	for i := 0; i < ejecutadosAntesFrontera && i < len(traza); i++ {
		if blk := bloquePorPC[traza[i]]; blk != nil {
			rutaSet[blk.Clave] = blk
		}
	}
	rutaClaves := make([]recompilador.ClaveBloque, 0, len(rutaSet))
	for clave := range rutaSet {
		rutaClaves = append(rutaClaves, clave)
	}
	sort.Slice(rutaClaves, func(i, j int) bool {
		if rutaClaves[i].Dir != rutaClaves[j].Dir {
			return rutaClaves[i].Dir < rutaClaves[j].Dir
		}
		return !rutaClaves[i].Thumb && rutaClaves[j].Thumb
	})
	partesRuta := make([]string, 0, len(rutaClaves))
	for _, clave := range rutaClaves {
		partesRuta = append(partesRuta, fmt.Sprintf("%s", clave))
	}
	// Cierre acotado de sucesores desde la ruta + destinos añadidos A22.
	const maxCierreA24 = 4096
	cierreSet := map[recompilador.ClaveBloque]*recompilador.Bloque{}
	cierreExcedido := false
	{
		cola := append([]recompilador.ClaveBloque{}, rutaClaves...)
		cola = append(cola, destinosAnadidos...)
		for len(cola) > 0 && !cierreExcedido {
			c := cola[0]
			cola = cola[1:]
			if _, ok := cierreSet[c]; ok {
				continue
			}
			blk := bloques[c]
			if blk == nil {
				continue // el emisor lo declarará sucesor no descubierto
			}
			cierreSet[c] = blk
			if len(cierreSet) > maxCierreA24 {
				cierreExcedido = true
				break
			}
			cola = append(cola, blk.Sucesores...)
		}
	}
	cierreClaves := make([]recompilador.ClaveBloque, 0, len(cierreSet))
	for clave := range cierreSet {
		cierreClaves = append(cierreClaves, clave)
	}
	sort.Slice(cierreClaves, func(i, j int) bool {
		if cierreClaves[i].Dir != cierreClaves[j].Dir {
			return cierreClaves[i].Dir < cierreClaves[j].Dir
		}
		return !cierreClaves[i].Thumb && cierreClaves[j].Thumb
	})
	partesCierre := make([]string, 0, len(cierreClaves))
	for _, clave := range cierreClaves {
		partesCierre = append(partesCierre, fmt.Sprintf("%s", clave))
	}
	incompatibles := []string{}
	for _, clave := range cierreClaves {
		blk := cierreSet[clave]
		motivos := []string{}
		for _, ins := range blk.Instrs {
			esLdrPalabraPC := ins.Op == recompilador.IROpLDR && ins.OpCPU == cpu.OperacionLDR && ins.Rd == 15
			if (ins.Op == recompilador.IROpLDR || ins.Op == recompilador.IROpSTR) && ins.Rd >= 15 && !esLdrPalabraPC {
				motivos = append(motivos, fmt.Sprintf("cargaPC@0x%X", ins.PC))
			}
		}
		if blk.Termino == recompilador.TerminoIndirecto {
			ult := blk.Instrs[len(blk.Instrs)-1]
			esLdrPalabraPC := ult.Op == recompilador.IROpLDR && ult.OpCPU == cpu.OperacionLDR && ult.Rd == 15
			if ult.Op != recompilador.IROpBXLR && !(ult.Op == recompilador.IROpLdm && ult.RLista&(1<<15) != 0) && !esLdrPalabraPC {
				motivos = append(motivos, "termino-indirecto-no-emitible")
			}
		}
		for _, suc := range blk.Sucesores {
			if _, ok := cierreSet[suc]; !ok {
				motivos = append(motivos, fmt.Sprintf("sucesorFueraCierre=%s", suc))
			}
		}
		if len(motivos) > 0 {
			incompatibles = append(incompatibles, fmt.Sprintf("%s(%s)", clave, strings.Join(motivos, ",")))
		}
	}
	incompatDetalle := "ninguno"
	if len(incompatibles) > 0 {
		incompatDetalle = strings.Join(incompatibles, ";")
	}
	const intentosEmisionA24 = 201
	const iteracionesNodeA24 = 21
	paginasWasm := (tamano + 65535) / 65536
	duracionesEmision := []time.Duration{}
	exitosEmision := 0
	tamModulo := 0
	var errEmision error
	var moduloWasm []byte
	if cierreExcedido {
		errEmision = fmt.Errorf("cierre acotado excedido: maxBloquesCierreA24=%d", maxCierreA24)
		duracionesEmision = append(duracionesEmision, 0)
	} else {
		for n := 0; n < intentosEmisionA24; n++ {
			inicioEmision := time.Now()
			modulo, err := recompilador.EmitirWASMConPaginas(cierreSet, entrada, paginasWasm)
			duracionesEmision = append(duracionesEmision, time.Since(inicioEmision))
			if err == nil {
				exitosEmision++
				tamModulo = len(modulo)
				moduloWasm = modulo
			} else if errEmision == nil {
				errEmision = err
			}
		}
	}
	sort.Slice(duracionesEmision, func(i, j int) bool { return duracionesEmision[i] < duracionesEmision[j] })
	medianaEmision := duracionesEmision[len(duracionesEmision)/2]
	intentosHechos := len(duracionesEmision)
	if !cierreExcedido {
		intentosHechos = intentosEmisionA24
	} else {
		intentosHechos = 0
	}
	errEmisionStr := "ninguno"
	instanciacionStr := "no-aplica(sin-modulo)"
	ejecucionWasmStr := "no-aplica(sin-modulo)"
	var medianaInstanciacion, medianaEjecucion time.Duration
	eqWasmRegs, eqWasmCPSR, eqWasmPCDir, eqWasmThumb, eqWasmMem := false, false, false, false, false
	var wasmEstado uint32
	var wasmId int32
	equivalenciaWasm := false
	// Marco WASM de esta medición, reutilizado por el traspaso A27.
	var wasmSalida salidaWASMNodeA24
	var wasmHash [32]byte
	if errEmision != nil {
		errEmisionStr = errEmision.Error()
	} else if exitosEmision > 0 {
		var errNode error
		wasmSalida, wasmHash, errNode = medirWASMNodeA24(moduloWasm, regsIniciales, memInicial, iteracionesNodeA24)
		if errNode != nil {
			instanciacionStr = fmt.Sprintf("error(%v)", errNode)
			ejecucionWasmStr = instanciacionStr
		} else {
			medianaInstanciacion = time.Duration(wasmSalida.InstUs * 1000)
			medianaEjecucion = time.Duration(wasmSalida.RunUs * 1000)
			wasmEstado = wasmSalida.Estado
			wasmId = wasmSalida.Id
			instanciacionStr = "medida(medianaNode)"
			ejecucionWasmStr = "medida(medianaNode)"
			if len(wasmSalida.Regs) == 16 {
				eqWasmRegs = true
				for i := 0; i < 15; i++ {
					if wasmSalida.Regs[i] != regsHot.R[i] {
						eqWasmRegs = false
					}
				}
				eqWasmCPSR = wasmSalida.CPSR == regsHot.CPSR
				eqWasmPCDir = wasmSalida.Regs[15]&^1 == regsHot.R[15]&^1
				// Thumb WASM: el bloque emitido que contiene el PC
				// final (el SVC que paró); fr.Thumb es el de la IR.
				for _, clave := range cierreClaves {
					blk := cierreSet[clave]
					for _, ins := range blk.Instrs {
						if ins.PC&^1 == wasmSalida.Regs[15]&^1 {
							eqWasmThumb = clave.Thumb == fr.Thumb
						}
					}
				}
			}
			// Fuera del marco ABI [0,76): solape declarado del marco,
			// comparado por SHA-256 de ese rango en ambas memorias.
			eqWasmMem = wasmHash == sha256.Sum256(memHot.Rango(0, tamano)[76:])
			// Condición del crítico A24: estado/id también gatean el
			// booleano (antes se imprimían 1/-2 sin exigirlos).
			equivalenciaWasm = eqWasmRegs && eqWasmCPSR && eqWasmPCDir && eqWasmThumb && eqWasmMem && wasmEstado == 1 && wasmId == -2
		}
	}

	// Segmento mixto (A26, solo instrumento; guarda A17 intacta): IR-Go
	// sobre el conjunto de la ruta ejecutada de 5 bloques (sin el destino
	// SVC añadido) hasta su frontera natural sin-bloque; traspaso llevando
	// una máquina intérprete fresca al mismo paso (setup de máquina
	// excluido de los cronómetros, como en la equivalencia A21) y
	// verificación de estado idéntico en la frontera; continuación en
	// intérprete hasta la ventana extendida declarada y comparación con
	// una máquina pura llevada a la misma ventana. Costes por tramo
	// separados; sin extrapolar ni afirmar ventaja.
	ventanaExtendidaA26 := 1000000
	if len(traza) < ventanaExtendidaA26 {
		ventanaExtendidaA26 = len(traza)
	}
	memIR5 := core.NuevaMemoriaPlana(tamano, nil)
	copy(memIR5.Rango(0, tamano), memInicial)
	regsIR5 := regsIniciales
	inicioGuardiaRuta := time.Now()
	errGuardiaRuta := recompilador.ComprobarVentanaBlxSVC(rutaSet)
	tiempoGuardiaRuta := time.Since(inicioGuardiaRuta)
	var fr5 recompilador.Frontera
	tiempoIR5 := time.Duration(0)
	if errGuardiaRuta == nil {
		inicioIR5 := time.Now()
		fr5 = recompilador.EjecutarIR(&regsIR5, memIR5, rutaSet, entrada, len(traza))
		tiempoIR5 = time.Since(inicioIR5)
	}
	ejecutadosIR5 := fr5.Instrucciones
	if (fr5.Motivo == recompilador.FronteraSVC || fr5.Motivo == recompilador.FronteraNoSoportada) && ejecutadosIR5 > 0 {
		ejecutadosIR5--
	}
	mTraspaso := nuevaMaquina()
	inicioTraspaso := time.Now()
	hechosTraspaso := correrHastaMaquina(mTraspaso, ejecutadosIR5, 0)
	tiempoTraspaso := time.Since(inicioTraspaso)
	eqTraspasoRegs := errGuardiaRuta == nil && hechosTraspaso == ejecutadosIR5 && regsIR5.R == mTraspaso.Registros.R
	eqTraspasoCPSR := errGuardiaRuta == nil && regsIR5.CPSR == mTraspaso.Registros.CPSR
	eqTraspasoPC := errGuardiaRuta == nil && regsIR5.R[15] == mTraspaso.Registros.R[15]
	eqTraspasoThumb := errGuardiaRuta == nil && fr5.Thumb == mTraspaso.CPU.Thumb
	eqTraspasoMem := errGuardiaRuta == nil && bytes.Equal(memIR5.Rango(0, tamano), mTraspaso.Memoria.Rango(0, tamano))
	eqTraspaso := eqTraspasoRegs && eqTraspasoCPSR && eqTraspasoPC && eqTraspasoThumb && eqTraspasoMem
	inicioContinuacion := time.Now()
	hechosMixto := correrHastaMaquina(mTraspaso, ventanaExtendidaA26, hechosTraspaso)
	tiempoInterpDespues := time.Since(inicioContinuacion)
	mPuro := nuevaMaquina()
	inicioPuro := time.Now()
	hechosPuro := correrHastaMaquina(mPuro, ventanaExtendidaA26, 0)
	tiempoInterpPuro := time.Since(inicioPuro)
	eqFinalRegs := mTraspaso.Registros.R == mPuro.Registros.R
	eqFinalCPSR := mTraspaso.Registros.CPSR == mPuro.Registros.CPSR
	eqFinalPC := mTraspaso.Registros.R[15] == mPuro.Registros.R[15]
	eqFinalThumb := mTraspaso.CPU.Thumb == mPuro.CPU.Thumb
	eqFinalMem := bytes.Equal(mTraspaso.Memoria.Rango(0, tamano), mPuro.Memoria.Rango(0, tamano))
	eqFinalMixta := eqFinalRegs && eqFinalCPSR && eqFinalPC && eqFinalThumb && eqFinalMem && hechosMixto == hechosPuro
	pasoDivergenteA26 := -1
	if !eqFinalMixta && ventanaExtendidaA26 > 0 {
		// Localización sin forzar: reconstruir pura vs (drive+continuación)
		// en lockstep desde cero y declarar el primer paso divergente.
		mA := nuevaMaquina()
		mB := nuevaMaquina()
		for i := 0; i < ventanaExtendidaA26; i++ {
			ejA, segA := pasoMaquinaExacto(mA)
			ejB, segB := pasoMaquinaExacto(mB)
			if (ejA || ejB) && (mA.Registros.R != mB.Registros.R || mA.Registros.CPSR != mB.Registros.CPSR || mA.CPU.Thumb != mB.CPU.Thumb) {
				pasoDivergenteA26 = i + 1
				break
			}
			if !segA || !segB {
				break
			}
		}
	}

	// Segmento mixto WASM (A27): el primer tramo es el módulo emitido de
	// A24 ejecutado en Node (medición de esta misma corrida, arriba:
	// emisión e instanciación cronometradas aparte de la ejecución, como
	// en A25) hasta su frontera SVC (estado=1/id=-2). El traspaso lleva
	// una máquina intérprete fresca por ejecución real (drive con el
	// patrón de eventos de la traza, setup excluido de tiempos, como el
	// traspaso honesto de A26 —nada de trasplantar campos sin ejecutar—)
	// hasta el mismo paso ejecutado antes de la frontera y verifica el
	// estado completo contra el marco WASM; después continúa en
	// intérprete hasta la misma ventana extendida de 1M y se compara con
	// la máquina pura de A26. Sin lockstep diagnóstico inventado: si
	// divergiera, se declararía no localizado (el tramo WASM no es
	// ejecutable paso a paso desde este instrumento).
	eqTraspasoWasmRegs := false
	eqTraspasoWasmCPSR := false
	eqTraspasoWasmPC := false
	eqTraspasoWasmThumb := false
	eqTraspasoWasmMem := false
	eqTraspasoWasm := false
	eqFinalWasmRegs := false
	eqFinalWasmCPSR := false
	eqFinalWasmPC := false
	eqFinalWasmThumb := false
	eqFinalWasmMem := false
	eqFinalMixtaWasm := false
	hechosTraspasoWasm := 0
	hechosMixtoWasm := 0
	var tiempoDriveWasm, tiempoInterpDespuesWasm time.Duration
	var mWasmMixto *maquina.Maquina // continuación reutilizada por A28/A29
	// Checkpoints finos A29: la continuación mixta y una pura fina avanzan
	// en incrementos de 100k comparando el estado completo en cada hito.
	type checkpointA29 struct {
		paso   int
		regs   bool
		cpsr   bool
		pc     bool
		thumb  bool
		mem    bool
		eq     bool
		tMixto time.Duration
		tPuro  time.Duration
		// Snapshot de la fase mixta (A29): registros exactos y SHA-256 de
		// la memoria COMPLETA en el hito; la fase pura los contrasta
		// después en secuencial (sin entrelazar máquinas, para no
		// perturbar los globales de temporizadores compartidos).
		regVals  [16]uint32
		cpsrVal  uint32
		thumbVal bool
		hashMem  [32]byte
		// Contadores ejecutados reales en cada fase al llegar al hito
		// (condición A29): la eq del checkpoint exige ambos == paso.
		hechosMixto int
		hechosPura  int
	}
	checkpointsA29 := []checkpointA29{}
	var mPuraFina *maquina.Maquina
	hashMemA29 := func(m *maquina.Maquina) [32]byte {
		return sha256.Sum256(m.Memoria.Rango(0, tamano))
	}
	hechosPuraFina := 0
	localizacionWasm := "sinDivergencia"
	if len(wasmSalida.Regs) == 16 && wasmHash != [32]byte{} {
		mWasm := nuevaMaquina()
		mWasmMixto = mWasm
		inicioDriveWasm := time.Now()
		hechosTraspasoWasm = correrHastaMaquina(mWasm, ejecutadosAntesFrontera, 0)
		tiempoDriveWasm = time.Since(inicioDriveWasm)
		eqTraspasoWasmRegs = hechosTraspasoWasm == ejecutadosAntesFrontera
		for i := 0; i < 16; i++ {
			if wasmSalida.Regs[i] != mWasm.Registros.R[i] {
				eqTraspasoWasmRegs = false
			}
		}
		eqTraspasoWasmCPSR = wasmSalida.CPSR == mWasm.Registros.CPSR
		eqTraspasoWasmPC = wasmSalida.Regs[15]&^1 == mWasm.Registros.R[15]&^1
		for _, clave := range cierreClaves {
			blk := cierreSet[clave]
			for _, ins := range blk.Instrs {
				if ins.PC&^1 == wasmSalida.Regs[15]&^1 {
					eqTraspasoWasmThumb = clave.Thumb == mWasm.CPU.Thumb
				}
			}
		}
		eqTraspasoWasmMem = wasmHash == sha256.Sum256(mWasm.Memoria.Rango(0, tamano)[76:])
		eqTraspasoWasm = eqTraspasoWasmRegs && eqTraspasoWasmCPSR && eqTraspasoWasmPC && eqTraspasoWasmThumb && eqTraspasoWasmMem && wasmEstado == 1 && wasmId == -2
		// Continuación por incrementos de 100k grabando el snapshot de
		// cada hito (solo avanza la mixta; la pura fina contrasta después
		// en su fase secuencial, sin entrelazar máquinas).
		for objetivo := 100000; ; objetivo += 100000 {
			if objetivo > ventanaExtendidaA26 {
				objetivo = ventanaExtendidaA26
			}
			inicioM := time.Now()
			hechosMixtoWasm = correrHastaMaquina(mWasm, objetivo, hechosMixtoWasm)
			tM := time.Since(inicioM)
			tiempoInterpDespuesWasm += tM
			checkpointsA29 = append(checkpointsA29, checkpointA29{
				paso: objetivo, tMixto: tM,
				regVals: mWasm.Registros.R, cpsrVal: mWasm.Registros.CPSR,
				thumbVal: mWasm.CPU.Thumb, hashMem: hashMemA29(mWasm),
				hechosMixto: hechosMixtoWasm,
			})
			if objetivo >= ventanaExtendidaA26 {
				break
			}
		}
		eqFinalWasmRegs = mWasm.Registros.R == mPuro.Registros.R
		eqFinalWasmCPSR = mWasm.Registros.CPSR == mPuro.Registros.CPSR
		eqFinalWasmPC = mWasm.Registros.R[15] == mPuro.Registros.R[15]
		eqFinalWasmThumb = mWasm.CPU.Thumb == mPuro.CPU.Thumb
		eqFinalWasmMem = bytes.Equal(mWasm.Memoria.Rango(0, tamano), mPuro.Memoria.Rango(0, tamano))
		eqFinalMixtaWasm = eqTraspasoWasm && eqFinalWasmRegs && eqFinalWasmCPSR && eqFinalWasmPC && eqFinalWasmThumb && eqFinalWasmMem && hechosMixtoWasm == hechosPuro
		if !eqFinalMixtaWasm {
			localizacionWasm = "noLocalizada(sinLockstepWasmPasoAPaso)"
		}
	}

	// Extensión a la ventana completa con checkpoints finos (A29, grano
	// de 100k): la continuación mixta-WASM y la pura fina avanzan en
	// incrementos de 100k hasta len(traza) comparando el estado COMPLETO
	// en cada checkpoint (100 comparaciones a 10M). Si divergiera, el
	// primer checkpoint divergente se declara y se acota por bisección
	// con re-corridas acotadas (solo si el traspaso verificó; sin afirmar
	// lockstep paso a paso sobre el tramo WASM, que este instrumento no
	// ejecuta); la fórmula gateada de A27 (eqFinal exige eqTraspaso)
	// queda intacta y es el checkpoint de 1M.
	// Snapshot de contadores ANTES del bucle A28 (condición del crítico
	// A28): el bucle muta hechosPuro/hechosMixtoWasm hasta la ventana
	// completa, pero las líneas A26/A27 deben seguir reportando su
	// ventana de 1M.
	hechosPuroA27 := hechosPuro
	hechosMixtoWasmA27 := hechosMixtoWasm
	primerDivergenteA29 := -1
	if mWasmMixto != nil {
		// Dos fases SECUENCIALES (A29): entrelazar dos máquinas en
		// incrementos cortos perturba los globales de temporizadores
		// compartidos de la máquina y fabrica divergencias; por eso la
		// mixta avanza sola grabando regs+CPSR+thumb+hash de la memoria
		// completa en cada hito de 100k, y la pura fina los contrasta
		// después, también sola, en los mismos hitos.
		hashMem := func(m *maquina.Maquina) [32]byte {
			return sha256.Sum256(m.Memoria.Rango(0, tamano))
		}
		registrarCheckpointMixta := func(objetivo int, tM time.Duration) {
			checkpointsA29 = append(checkpointsA29, checkpointA29{
				paso: objetivo, tMixto: tM,
				regVals: mWasmMixto.Registros.R, cpsrVal: mWasmMixto.Registros.CPSR,
				thumbVal: mWasmMixto.CPU.Thumb, hashMem: hashMem(mWasmMixto),
				hechosMixto: hechosMixtoWasm,
			})
		}
		objetivoFinalA28 := len(traza)
		avanzarMixta := func(objetivo int) {
			inicioM := time.Now()
			hechosMixtoWasm = correrHastaMaquina(mWasmMixto, objetivo, hechosMixtoWasm)
			registrarCheckpointMixta(objetivo, time.Since(inicioM))
		}
		for objetivo := hechosMixtoWasm + 100000; objetivo <= objetivoFinalA28; objetivo += 100000 {
			avanzarMixta(objetivo)
		}
		if hechosMixtoWasm < objetivoFinalA28 {
			avanzarMixta(objetivoFinalA28)
		}
		// Fase pura fina: contrasta cada hito contra el snapshot mixto.
		mPuraFina = nuevaMaquina()
		for i := range checkpointsA29 {
			cp := &checkpointsA29[i]
			inicioP := time.Now()
			hechosPuraFina = correrHastaMaquina(mPuraFina, cp.paso, hechosPuraFina)
			cp.tPuro = time.Since(inicioP)
			cp.regs = cp.regVals == mPuraFina.Registros.R
			cp.cpsr = cp.cpsrVal == mPuraFina.Registros.CPSR
			cp.pc = cp.regVals[15] == mPuraFina.Registros.R[15]
			cp.thumb = cp.thumbVal == mPuraFina.CPU.Thumb
			cp.mem = cp.hashMem == hashMem(mPuraFina)
			cp.hechosPura = hechosPuraFina
			eraCheckpoint1M := cp.paso == ventanaExtendidaA26
			// Condición A29: eq exige AMBOS contadores == paso.
			cp.eq = cp.regs && cp.cpsr && cp.pc && cp.thumb && cp.mem &&
				cp.hechosMixto == cp.paso && cp.hechosPura == cp.paso && (!eraCheckpoint1M || eqTraspasoWasm)
			if !cp.eq && primerDivergenteA29 < 0 {
				primerDivergenteA29 = cp.paso
			}
		}
	}
	todosTrueA29 := len(checkpointsA29) > 0 && primerDivergenteA29 < 0 && eqTraspasoWasm
	// Si divergiera, bisección con re-corridas acotadas (solo con el
	// traspaso verificado: las sondas re-derivan ambas máquinas desde
	// cero —drive de la mixta hasta el traspaso + continuación— y
	// estrechan el intervalo hasta el primer paso divergente; si no
	// llega, se declara el intervalo o la no-localización).
	// Cota superior INFERIDA por la bisección (hi nunca se prueba en
	// probarEn, solo los mid): el paso exacto no está medido (condición
	// A29); se imprime como -1 en pasoExactoDivergente.
	cotaSuperiorA29 := -1
	intervaloDivergenteA29 := "ninguno"
	localizacionA29 := "sinDivergencia"
	sondasBiseccionA29 := 0
	prevGoodObservadoA29 := -1
	if primerDivergenteA29 >= 0 {
		prevGood := ejecutadosAntesFrontera
		for _, cp := range checkpointsA29 {
			if cp.paso < primerDivergenteA29 && cp.eq {
				prevGood = cp.paso
			}
		}
		prevGoodObservadoA29 = prevGood
		if eqTraspasoWasm {
			probarEn := func(mid int) bool {
				sondasBiseccionA29++
				mA := nuevaMaquina()
				correrHastaMaquina(mA, ejecutadosAntesFrontera, 0)
				heA := correrHastaMaquina(mA, mid, ejecutadosAntesFrontera)
				mB := nuevaMaquina()
				heB := correrHastaMaquina(mB, mid, 0)
				return heA == mid && heB == mid && mA.Registros.R == mB.Registros.R &&
					mA.Registros.CPSR == mB.Registros.CPSR &&
					mA.Registros.R[15] == mB.Registros.R[15] &&
					mA.CPU.Thumb == mB.CPU.Thumb &&
					bytes.Equal(mA.Memoria.Rango(0, tamano), mB.Memoria.Rango(0, tamano))
			}
			lo, hi := prevGood, primerDivergenteA29
			for hi-lo > 1 {
				mid := (lo + hi) / 2
				if probarEn(mid) {
					lo = mid
				} else {
					hi = mid
				}
			}
			cotaSuperiorA29 = hi
			prevGoodObservadoA29 = lo
			intervaloDivergenteA29 = fmt.Sprintf("(%d,%d]", lo, hi)
			localizacionA29 = "cotaInferidaPorBiseccion_noMedidaEnExtremo"
		} else {
			cotaSuperiorA29 = primerDivergenteA29
			intervaloDivergenteA29 = fmt.Sprintf("(%d,%d]", prevGood, primerDivergenteA29)
			localizacionA29 = "noLocalizadaMasAllaDelCheckpoint(sinTraspasoVerificado)"
		}
	}

	// Control puro-vs-puro (condición A29): MISMO protocolo
	// segmentado-secuencial (fase A graba snapshot+hash por hito de 100k
	// sin otra máquina en marcha; fase B contrasta) entre dos máquinas
	// intérprete puras, sin segmento WASM. Si también diverge en el
	// primer checkpoint, la sensibilidad al historial de instancias
	// queda confirmada por ejecución; si equivale en los 100, la
	// divergencia de la mixta segmentada es real de la ruta.
	checkpointsControl := []checkpointA29{}
	primerDivergenteControl := -1
	{
		mPura1 := nuevaMaquina()
		hechosP1 := 0
		for objetivo := 100000; objetivo <= len(traza); objetivo += 100000 {
			inicioC := time.Now()
			hechosP1 = correrHastaMaquina(mPura1, objetivo, hechosP1)
			checkpointsControl = append(checkpointsControl, checkpointA29{
				paso: objetivo, tMixto: time.Since(inicioC),
				regVals: mPura1.Registros.R, cpsrVal: mPura1.Registros.CPSR,
				thumbVal: mPura1.CPU.Thumb, hashMem: hashMemA29(mPura1),
				hechosMixto: hechosP1,
			})
		}
		if hechosP1 < len(traza) {
			inicioC := time.Now()
			hechosP1 = correrHastaMaquina(mPura1, len(traza), hechosP1)
			checkpointsControl = append(checkpointsControl, checkpointA29{
				paso: len(traza), tMixto: time.Since(inicioC),
				regVals: mPura1.Registros.R, cpsrVal: mPura1.Registros.CPSR,
				thumbVal: mPura1.CPU.Thumb, hashMem: hashMemA29(mPura1),
				hechosMixto: hechosP1,
			})
		}
		mPura2 := nuevaMaquina()
		hechosP2 := 0
		for i := range checkpointsControl {
			cp := &checkpointsControl[i]
			inicioC := time.Now()
			hechosP2 = correrHastaMaquina(mPura2, cp.paso, hechosP2)
			cp.tPuro = time.Since(inicioC)
			cp.hechosPura = hechosP2
			cp.regs = cp.regVals == mPura2.Registros.R
			cp.cpsr = cp.cpsrVal == mPura2.Registros.CPSR
			cp.pc = cp.regVals[15] == mPura2.Registros.R[15]
			cp.thumb = cp.thumbVal == mPura2.CPU.Thumb
			cp.mem = cp.hashMem == hashMemA29(mPura2)
			cp.eq = cp.regs && cp.cpsr && cp.pc && cp.thumb && cp.mem &&
				cp.hechosMixto == cp.paso && cp.hechosPura == cp.paso
			if !cp.eq && primerDivergenteControl < 0 {
				primerDivergenteControl = cp.paso
			}
		}
	}
	todosTrueControl := len(checkpointsControl) > 0 && primerDivergenteControl < 0

	// Lockstep real (A30): ambas máquinas avanzan instrucción a
	// instrucción con el mismo patrón de eventos por paso desde el
	// extremo bueno observado hasta el primer checkpoint divergente,
	// comparando el estado completo tras CADA paso ejecutado. Es un
	// protocolo entrelazado (las dos máquinas avanzan alternas), distinto
	// del segmentado-secuencial de A29: si no reproduce la divergencia
	// del segmentado, se declara perturbado por la propia medición y
	// queda la cota con ambos extremos probados en sus protocolos (lo
	// bueno por bisección-sonda en mid, lo malo por el checkpoint
	// segmentado en el primerDivergente). Setup excluido de tiempos.
	pasoExactoA30 := -1
	var pcMixAntesA30, pcPuraAntesA30 uint32
	var palabraMixA30, palabraPuraA30 uint32
	var thumbMixAntesA30, thumbPuraAntesA30 bool
	eqEnPrevGoodA30 := false
	eqRegsA30, eqCpsrA30, eqPcA30, eqThumbA30, eqMemA30 := false, false, false, false, false
	primerByteDiffA30 := int64(-1)
	localizacionA30 := "sinDivergencia"
	if primerDivergenteA29 >= 0 && prevGoodObservadoA29 >= 0 {
		mMixL := nuevaMaquina()
		hechosMixL := correrHastaMaquina(mMixL, ejecutadosAntesFrontera, 0)
		hechosMixL = correrHastaMaquina(mMixL, prevGoodObservadoA29, hechosMixL)
		mPuraL := nuevaMaquina()
		hechosPuraL := correrHastaMaquina(mPuraL, prevGoodObservadoA29, 0)
		eqEnPrevGoodA30 = hechosMixL == prevGoodObservadoA29 && hechosPuraL == prevGoodObservadoA29 &&
			mMixL.Registros.R == mPuraL.Registros.R &&
			mMixL.Registros.CPSR == mPuraL.Registros.CPSR &&
			mMixL.CPU.Thumb == mPuraL.CPU.Thumb &&
			bytes.Equal(mMixL.Memoria.Rango(0, tamano), mPuraL.Memoria.Rango(0, tamano))
		localizacionA30 = "lockstepSinDivergenciaHastaExtremo"
		for paso := prevGoodObservadoA29 + 1; paso <= primerDivergenteA29; paso++ {
			pcMixAntesA30 = mMixL.Registros.R[15]
			pcPuraAntesA30 = mPuraL.Registros.R[15]
			thumbMixAntesA30 = mMixL.CPU.Thumb
			thumbPuraAntesA30 = mPuraL.CPU.Thumb
			palabraMixA30 = mMixL.Memoria.Leer32(pcMixAntesA30 &^ 1)
			palabraPuraA30 = mPuraL.Memoria.Leer32(pcPuraAntesA30 &^ 1)
			ejMix, segMix := pasoMaquinaExacto(mMixL)
			ejPura, segPura := pasoMaquinaExacto(mPuraL)
			if ejMix {
				hechosMixL++
			}
			if ejPura {
				hechosPuraL++
			}
			if ejMix || ejPura {
				eqRegsA30 = mMixL.Registros.R == mPuraL.Registros.R
				eqCpsrA30 = mMixL.Registros.CPSR == mPuraL.Registros.CPSR
				eqPcA30 = mMixL.Registros.R[15] == mPuraL.Registros.R[15]
				eqThumbA30 = mMixL.CPU.Thumb == mPuraL.CPU.Thumb
				eqMemA30 = bytes.Equal(mMixL.Memoria.Rango(0, tamano), mPuraL.Memoria.Rango(0, tamano))
				if !(eqRegsA30 && eqCpsrA30 && eqPcA30 && eqThumbA30 && eqMemA30) {
					pasoExactoA30 = paso
					localizacionA30 = "lockstepPasoExacto"
					if !eqMemA30 {
						refM := mMixL.Memoria.Rango(0, tamano)
						refP := mPuraL.Memoria.Rango(0, tamano)
						for i := range refM {
							if refM[i] != refP[i] {
								primerByteDiffA30 = int64(i)
								break
							}
						}
					}
					break
				}
			}
			if !segMix || !segPura {
				localizacionA30 = "lockstepParoAntesDelExtremo"
				break
			}
		}
		if pasoExactoA30 < 0 && localizacionA30 == "lockstepSinDivergenciaHastaExtremo" {
			// El lockstep entrelazado no reprodujo la divergencia del
			// protocolo segmentado: queda la cota con extremos probados
			// en sus protocolos (bueno por sonda de bisección en mid,
			// malo por el checkpoint segmentado en primerDivergente).
			eqDivergenteCP := false
			for _, cp := range checkpointsA29 {
				if cp.paso == primerDivergenteA29 {
					eqDivergenteCP = cp.eq
				}
			}
			if !eqDivergenteCP {
				localizacionA30 = "lockstepNoReproduce_segmentadoSi_cotaConAmbosExtremosProbadosEnSusProtocolos"
			}
		}
	}

	// Clasificación de trayectos BLX/SVC (A31, solo lectura de la traza;
	// guarda A17 intacta, predicado intacto): orden de primera aparición
	// global y por segmentos entre SVC (cada SVC cierra su segmento; el
	// tramo final sin SVC es el último segmento). La clase (d) «ambos
	// pero SVC inalcanzable» no es medible sin ejecutar una ruta
	// hipotética: por construcción el SVC es el terminador alcanzado de
	// su segmento, así que d=0 por definición de segmento (declarado en
	// la salida, sin inventar alcanzabilidad contrafactual).
	opPorPCFull := map[recompilador.ClaveBloque]recompilador.OpIR{}
	for _, clave := range clavesOrdenadas {
		blk := bloques[clave]
		if blk == nil {
			continue
		}
		for _, ins := range blk.Instrs {
			c := recompilador.ClaveBloque{Dir: ins.PC &^ 1, Thumb: ins.Thumb}
			if _, existe := opPorPCFull[c]; !existe {
				opPorPCFull[c] = ins.Op
			}
		}
	}
	conteoSVC31, conteoBLX31, pasosSinOp31 := 0, 0, 0
	decodificados31, decSVC31, decBLX31, residualFuera31, residualInvalida31 := 0, 0, 0, 0, 0
	primerSVC31, primerBLX31 := -1, -1
	segCountA31 := map[string]int{"a": 0, "b": 0, "c": 0, "d": 0}
	fronterasSVC := []int{} // pasos ejecutados tras cada SVC clasificado (A36)
	segPasosA31 := map[string]int{"a": 0, "b": 0, "c": 0, "d": 0}
	// Destinos A33 (registrados en la traza): conteos global y de clase A
	// alimentados desde este mismo bucle de clasificación.
	conteosDest33 := map[recompilador.ClaveBloque]int{}
	conteosDestA33 := map[recompilador.ClaveBloque]int{}
	totalBLX33, totalBLXA33 := 0, 0
	desajustes33 := 0
	inversos33 := 0
	type destinoPendiente33 struct {
		paso    int
		destino recompilador.ClaveBloque
	}
	bufDestinos33 := []destinoPendiente33{}
	// A34: distancias por destino = índice_SVC − (índice_BLX+1) sobre la
	// traza (llegada verificada en el paso siguiente al BLX desde A35:
	// traza[paso+1]==destino en 3516/3516; hasta el SVC clasificado que
	// cierra el segmento). La op por destino se decodifica sobre la
	// imagen inicial (no garantía de la op ejecutada en runtime).
	distPorDestino33 := map[recompilador.ClaveBloque][]int{}
	sinPosterior33 := map[recompilador.ClaveBloque]int{}
	inicioRegistro33 := time.Now()
	inicioSeg31 := 0
	primerBlxSeg31 := -1
	// A32: los pasos sin op en el mapa se clasifican por DECODIFICACIÓN
	// REAL del opcode en la palabra de la imagen inicial en ese PC
	// (Thumb/ARM según el modo del paso; cacheado por PC). Clases:
	// 0=otro, 1=SVC, 2=BLX-reg, 3=decodificación inválida, 4=fuera de imagen.
	decARM := &cpu.Decodificador{}
	decThumb := &cpu.Decodificador{Thumb: true}
	cacheDec31 := map[recompilador.ClaveBloque]byte{}
	clasificarDec31 := func(c recompilador.ClaveBloque) byte {
		if v, ok := cacheDec31[c]; ok {
			return v
		}
		var clase byte
		dir := c.Dir
		if uint64(dir)+4 > uint64(len(memInicial)) {
			clase = 4
		} else {
			var ins cpu.Instruccion
			if c.Thumb {
				primera := binary.LittleEndian.Uint16(memInicial[dir:])
				palabra := uint32(primera)
				if cpu.EsThumb32(primera) {
					palabra |= uint32(binary.LittleEndian.Uint16(memInicial[dir+2:])) << 16
				}
				ins = decThumb.Decodificar(palabra)
			} else {
				ins = decARM.Decodificar(binary.LittleEndian.Uint32(memInicial[dir:]))
			}
			switch {
			case !ins.Valida:
				clase = 3
			case ins.Operacion == cpu.OperacionSVC:
				clase = 1
			case ins.Operacion == cpu.OperacionBLX && ins.Tipo != cpu.OperandoInmediato:
				clase = 2
			}
		}
		cacheDec31[c] = clase
		return clase
	}
	for i, c := range traza {
		op, clasificado := opPorPCFull[c]
		esSVC := clasificado && op == recompilador.IROpSVC
		esBLX := clasificado && op == recompilador.IROpBlxReg
		if !clasificado {
			pasosSinOp31++
			switch clasificarDec31(c) {
			case 1:
				esSVC = true
				decodificados31++
				decSVC31++
			case 2:
				esBLX = true
				decodificados31++
				decBLX31++
			case 0:
				decodificados31++
			case 3:
				residualInvalida31++
			case 4:
				residualFuera31++
			}
		}
		if esSVC {
			conteoSVC31++
			if primerSVC31 < 0 {
				primerSVC31 = i
			}
		}
		destino33, tieneDest33 := destinosPorPaso33[i]
		if esBLX {
			conteoBLX31++
			if primerBLX31 < 0 {
				primerBLX31 = i
			}
			if primerBlxSeg31 < 0 {
				primerBlxSeg31 = i
			}
			if tieneDest33 {
				conteosDest33[destino33]++
				totalBLX33++
				bufDestinos33 = append(bufDestinos33, destinoPendiente33{paso: i, destino: destino33})
			} else {
				desajustes33++
			}
		} else if tieneDest33 {
			inversos33++
		}
		if esSVC {
			clase := "b"
			if primerBlxSeg31 >= 0 {
				clase = "a"
			}
			segCountA31[clase]++
			segPasosA31[clase] += i - inicioSeg31 + 1
			fronterasSVC = append(fronterasSVC, i+1)
			if clase == "a" {
				for _, pend := range bufDestinos33 {
					conteosDestA33[pend.destino]++
					totalBLXA33++
					distPorDestino33[pend.destino] = append(distPorDestino33[pend.destino], i-(pend.paso+1))
				}
			}
			bufDestinos33 = bufDestinos33[:0]
			inicioSeg31 = i + 1
			primerBlxSeg31 = -1
		}
	}
	if inicioSeg31 < len(traza) {
		clase := "c"
		if primerBlxSeg31 >= 0 {
			clase = "a"
		}
		segCountA31[clase]++
		segPasosA31[clase] += len(traza) - inicioSeg31
		if clase == "a" {
			for _, pend := range bufDestinos33 {
				conteosDestA33[pend.destino]++
				totalBLXA33++
				sinPosterior33[pend.destino]++
			}
		}
	}
	tiempoRegistroDestinos := time.Since(inicioRegistro33)
	pasoTruncado33 := -1
	topDestinos33 := func(conteos map[recompilador.ClaveBloque]int) (string, int) {
		claves := make([]recompilador.ClaveBloque, 0, len(conteos))
		for clave := range conteos {
			claves = append(claves, clave)
		}
		sort.Slice(claves, func(i, j int) bool {
			if conteos[claves[i]] != conteos[claves[j]] {
				return conteos[claves[i]] > conteos[claves[j]]
			}
			if claves[i].Dir != claves[j].Dir {
				return claves[i].Dir < claves[j].Dir
			}
			return !claves[i].Thumb && claves[j].Thumb
		})
		suma := 0
		partes := []string{}
		for i, clave := range claves {
			if i >= 10 {
				break
			}
			suma += conteos[clave]
			partes = append(partes, fmt.Sprintf("%s:%d", clave, conteos[clave]))
		}
		return strings.Join(partes, ","), suma
	}
	topDest33, sumaTopDest33 := topDestinos33(conteosDest33)
	topDestA33, sumaTopDestA33 := topDestinos33(conteosDestA33)

	// Verificación de llegada BLX (A35): para cada BLX-reg registrado en
	// la traza, traza[paso+1] debe ser exactamente el destino {Dir,Thumb}
	// registrado en A33. Los desajustes se clasifican solo con evidencia
	// de la propia traza (PC siguiente, si es SVC clasificado, si está
	// en el mapa o es otro destino registrado); una frontera de evento
	// entre el BLX y el paso siguiente no es medible desde la traza.
	llegadasVerificadas33 := 0
	desajustesLlegada33 := 0
	primerDesajustePaso33 := -1
	var primerDesajusteDestino33, primerDesajustePC33 recompilador.ClaveBloque
	primerDesajusteEsSVC33 := false
	primerDesajusteEnMapa33 := false
	verificadasPorDestino33 := map[recompilador.ClaveBloque]int{}
	desajustesPorDestino33 := map[recompilador.ClaveBloque]int{}
	desajusteSigEsSVC33, desajusteSigEsDestino33, desajusteSigEnMapa33 := 0, 0, 0
	for paso33, destino33 := range destinosPorPaso33 {
		verificada := paso33+1 < len(traza) && traza[paso33+1] == destino33
		if verificada {
			llegadasVerificadas33++
			verificadasPorDestino33[destino33]++
			continue
		}
		desajustesLlegada33++
		desajustesPorDestino33[destino33]++
		// Clasificación del paso siguiente desde la traza (mapa o decode).
		var pcSig33 recompilador.ClaveBloque
		esSVC33, enMapa33 := false, false
		if paso33+1 < len(traza) {
			pcSig33 = traza[paso33+1]
			if opSig, clasificadoSig := opPorPCFull[pcSig33]; clasificadoSig {
				enMapa33 = true
				esSVC33 = opSig == recompilador.IROpSVC
			} else {
				esSVC33 = clasificarDec31(pcSig33) == 1
			}
		}
		if esSVC33 {
			desajusteSigEsSVC33++
		}
		if _, esDestino := conteosDest33[pcSig33]; esDestino {
			desajusteSigEsDestino33++
		}
		if enMapa33 {
			desajusteSigEnMapa33++
		}
		if primerDesajustePaso33 < 0 || paso33 < primerDesajustePaso33 {
			primerDesajustePaso33 = paso33
			primerDesajusteDestino33 = destino33
			primerDesajustePC33 = pcSig33
			primerDesajusteEsSVC33 = esSVC33
			primerDesajusteEnMapa33 = enMapa33
		}
	}
	lineasA35PorDestino := []string{}
	{
		clavesDest35 := make([]recompilador.ClaveBloque, 0, len(conteosDest33))
		for clave := range conteosDest33 {
			clavesDest35 = append(clavesDest35, clave)
		}
		sort.Slice(clavesDest35, func(i, j int) bool {
			if conteosDest33[clavesDest35[i]] != conteosDest33[clavesDest35[j]] {
				return conteosDest33[clavesDest35[i]] > conteosDest33[clavesDest35[j]]
			}
			if clavesDest35[i].Dir != clavesDest35[j].Dir {
				return clavesDest35[i].Dir < clavesDest35[j].Dir
			}
			return !clavesDest35[i].Thumb && clavesDest35[j].Thumb
		})
		for _, clave := range clavesDest35 {
			lineasA35PorDestino = append(lineasA35PorDestino, fmt.Sprintf("A35_LLEGADA_POR_DESTINO %s verificadas=%d desajustes=%d ejecuciones=%d",
				clave, verificadasPorDestino33[clave], desajustesPorDestino33[clave], conteosDest33[clave]))
		}
	}

	// Caracterización por destino (A34): decode sobre la imagen inicial
	// (no garantía de la op ejecutada en runtime), bloque contenedor en
	// el mapa y distancias índice_SVC − (índice_BLX+1) ya acumuladas en
	// el bucle de clasificación. Sin rellenar destinos
	// no decodificables o fuera de imagen con el mapa estático.
	lineasA34 := []string{}
	{
		clavesDest := make([]recompilador.ClaveBloque, 0, len(conteosDest33))
		for clave := range conteosDest33 {
			clavesDest = append(clavesDest, clave)
		}
		sort.Slice(clavesDest, func(i, j int) bool {
			if conteosDest33[clavesDest[i]] != conteosDest33[clavesDest[j]] {
				return conteosDest33[clavesDest[i]] > conteosDest33[clavesDest[j]]
			}
			if clavesDest[i].Dir != clavesDest[j].Dir {
				return clavesDest[i].Dir < clavesDest[j].Dir
			}
			return !clavesDest[i].Thumb && clavesDest[j].Thumb
		})
		for _, destino := range clavesDest {
			opStr := "fueraDeImagen"
			if uint64(destino.Dir)+4 <= uint64(len(memInicial)) {
				var ins cpu.Instruccion
				if destino.Thumb {
					primera := binary.LittleEndian.Uint16(memInicial[destino.Dir:])
					palabra := uint32(primera)
					if cpu.EsThumb32(primera) {
						palabra |= uint32(binary.LittleEndian.Uint16(memInicial[destino.Dir+2:])) << 16
					}
					ins = decThumb.Decodificar(palabra)
				} else {
					ins = decARM.Decodificar(binary.LittleEndian.Uint32(memInicial[destino.Dir:]))
				}
				if ins.Valida {
					opStr = fmt.Sprintf("%s(%d)", nombreOpCPU(ins.Operacion), int(ins.Operacion))
				} else {
					opStr = "invalida"
				}
			}
			estadoBloque := "sinBloqueEnMapa"
			if blk, ok := bloques[destino]; ok && blk != nil {
				if bloqueCompilable(blk) {
					estadoBloque = "inicioCompilable"
				} else {
					estadoBloque = "inicioNoCompilable"
				}
			} else if blk2, ok := bloquePorPC[destino]; ok && blk2 != nil {
				estadoBloque = fmt.Sprintf("dentroDe%s(compilable=%v)", blk2.Clave, bloqueCompilable(blk2))
			}
			dists := distPorDestino33[destino]
			minD, medD, maxD := -1, -1, -1
			if len(dists) > 0 {
				ordenadas := append([]int(nil), dists...)
				sort.Ints(ordenadas)
				minD = ordenadas[0]
				medD = ordenadas[(len(ordenadas)-1)/2]
				maxD = ordenadas[len(ordenadas)-1]
			}
			lineasA34 = append(lineasA34, fmt.Sprintf("A34_DESTINO %s ejecuciones=%d op=%s bloque=%s distMin=%d distMediana=%d distMax=%d nConDistancia=%d sinPosterior=%d",
				destino, conteosDest33[destino], opStr, estadoBloque, minD, medD, maxD, len(dists), sinPosterior33[destino]))
		}
	}
	claseGlobal31 := "c"
	switch {
	case primerBLX31 >= 0 && (primerSVC31 < 0 || primerBLX31 < primerSVC31):
		claseGlobal31 = "a"
	case primerSVC31 >= 0:
		claseGlobal31 = "b"
	}
	totalSegA31 := segCountA31["a"] + segCountA31["b"] + segCountA31["c"] + segCountA31["d"]
	pctPasosA31 := 0.0
	if len(traza) > 0 {
		pctPasosA31 = 100 * float64(segPasosA31["a"]) / float64(len(traza))
	}

	// Equivalencia por trayecto (A36): la continuación mixta se corta en
	// las fronteras entre SVC clasificados (mapa A31 + decodificados
	// A32) y se compara el estado COMPLETO contra la ruta pura en el
	// mismo paso, en fases SECUENCIALES declaradas (la mixta graba
	// snapshot+SHA-256 por frontera sin otra máquina en marcha; la pura
	// contrasta después) —sin entrelazar dos máquinas paso a paso—.
	// Subconjunto declarado por coste: primeras 200 fronteras + cada
	// 5000ª frontera clasificada, sobre lo ejecutado (nunca extrapolado
	// a las 145353). La máquina mixta arranca con el drive real al paso
	// del traspaso de A27 (verificado contra el marco WASM en esta misma
	// corrida; sin re-ejecutar el WASM aquí).
	type snapshotTrayectoA36 struct {
		paso       int
		regs       [16]uint32
		cpsr       uint32
		thumb      bool
		hashMem    [32]byte
		hechos     int
		tEjecucion time.Duration // solo el avance correrHasta de este tramo (A37)
	}
	seleccionadas36 := []int{}
	for idx, pasoFrontera := range fronterasSVC {
		if idx < 200 || (idx+1)%5000 == 0 {
			seleccionadas36 = append(seleccionadas36, pasoFrontera)
		}
	}
	identicas36 := 0
	primerDivergente36 := -1
	paso100000EnSeleccion36 := "no"
	primerPasoSel36, ultimoPasoSel36 := -1, -1
	if len(seleccionadas36) > 0 {
		primerPasoSel36 = seleccionadas36[0]
		ultimoPasoSel36 = seleccionadas36[len(seleccionadas36)-1]
		for _, pasoSel := range seleccionadas36 {
			if pasoSel == 100000 {
				paso100000EnSeleccion36 = "si"
			}
		}
	}
	camposDivergente36 := ""
	// Tiempos por ruta (A37): solo se cronometra correrHastaMaquina por
	// tramo (reloj leído entre segmentos); snapshots/hash/comparaciones
	// quedan fuera y el cronómetro no toca la máquina medida.
	var tiempoMixtaFronteras, tiempoPuraFronteras time.Duration
	if len(seleccionadas36) > 0 {
		mTray := nuevaMaquina()
		inicioTray := time.Now()
		hechosTray := correrHastaMaquina(mTray, ejecutadosAntesFrontera, 0)
		tiempoMixtaFronteras += time.Since(inicioTray)
		snapshotsTray := []snapshotTrayectoA36{}
		for _, objetivo := range seleccionadas36 {
			inicioTray = time.Now()
			hechosTray = correrHastaMaquina(mTray, objetivo, hechosTray)
			tSegTray := time.Since(inicioTray)
			tiempoMixtaFronteras += tSegTray
			snapshotsTray = append(snapshotsTray, snapshotTrayectoA36{
				paso: objetivo, regs: mTray.Registros.R, cpsr: mTray.Registros.CPSR,
				thumb: mTray.CPU.Thumb, hashMem: sha256.Sum256(mTray.Memoria.Rango(0, tamano)),
				hechos: hechosTray, tEjecucion: tSegTray,
			})
		}
		mTrayPura := nuevaMaquina()
		hechosTrayPura := 0
		for _, snap := range snapshotsTray {
			inicioTrayP := time.Now()
			hechosTrayPura = correrHastaMaquina(mTrayPura, snap.paso, hechosTrayPura)
			tiempoPuraFronteras += time.Since(inicioTrayP)
			eqR := snap.regs == mTrayPura.Registros.R
			eqC := snap.cpsr == mTrayPura.Registros.CPSR
			eqP := snap.regs[15] == mTrayPura.Registros.R[15]
			eqT := snap.thumb == mTrayPura.CPU.Thumb
			eqM := snap.hashMem == sha256.Sum256(mTrayPura.Memoria.Rango(0, tamano))
			if eqTraspasoWasm && eqR && eqC && eqP && eqT && eqM && snap.hechos == snap.paso && hechosTrayPura == snap.paso {
				identicas36++
			} else if primerDivergente36 < 0 {
				primerDivergente36 = snap.paso
				camposDivergente36 = fmt.Sprintf("eqTraspasoWasm=%v registros=%v cpsr=%v pc=%v thumb=%v memoria=%v hechosMixto=%d hechosPura=%d",
					eqTraspasoWasm, eqR, eqC, eqP, eqT, eqM, snap.hechos, hechosTrayPura)
			}
		}
	}
	// Control puro-vs-puro con el mismo corte por trayecto y protocolo
	// secuencial (dos máquinas puras, sin tramo WASM ni drive de traspaso).
	identicasControl36 := 0
	primerDivergenteControl36 := -1
	var tiempoControlA, tiempoControlB time.Duration
	if len(seleccionadas36) > 0 {
		mCtrlA := nuevaMaquina()
		hechosCA := 0
		snapshotsCtrl := []snapshotTrayectoA36{}
		for _, objetivo := range seleccionadas36 {
			inicioCA := time.Now()
			hechosCA = correrHastaMaquina(mCtrlA, objetivo, hechosCA)
			tSegCA := time.Since(inicioCA)
			tiempoControlA += tSegCA
			snapshotsCtrl = append(snapshotsCtrl, snapshotTrayectoA36{
				paso: objetivo, regs: mCtrlA.Registros.R, cpsr: mCtrlA.Registros.CPSR,
				thumb: mCtrlA.CPU.Thumb, hashMem: sha256.Sum256(mCtrlA.Memoria.Rango(0, tamano)),
				hechos: hechosCA, tEjecucion: tSegCA,
			})
		}
		mCtrlB := nuevaMaquina()
		hechosCB := 0
		for _, snap := range snapshotsCtrl {
			inicioCB := time.Now()
			hechosCB = correrHastaMaquina(mCtrlB, snap.paso, hechosCB)
			tiempoControlB += time.Since(inicioCB)
			if snap.regs == mCtrlB.Registros.R && snap.cpsr == mCtrlB.Registros.CPSR &&
				snap.regs[15] == mCtrlB.Registros.R[15] && snap.thumb == mCtrlB.CPU.Thumb &&
				snap.hashMem == sha256.Sum256(mCtrlB.Memoria.Rango(0, tamano)) &&
				snap.hechos == snap.paso && hechosCB == snap.paso {
				identicasControl36++
			} else if primerDivergenteControl36 < 0 {
				primerDivergenteControl36 = snap.paso
			}
		}
	}

	// Coste fijo por ventana (A38): en cada ventana entre fronteras
	// seleccionadas se cuentan los bloques COMPILABLES nuevos que la
	// ruta mixta necesita por primera vez (cache de bloques ejecutados,
	// sin cambiar su semántica: solo se cronometra) frente a reutilizados,
	// y se cronometran emisión+instanciación de los módulos acumulativos
	// cache∪nuevos∪cierre-de-sucesores en el mapa —modelo declarado en
	// la salida—. Sin bloques nuevos no hay emisión ni instanciación
	// (tiempo 0). Esto no ejecuta los módulos por ventana ni altera las
	// rutas medidas de A36/A37 en esta misma corrida.
	type ventanaA38 struct {
		pasoLimite       int
		nuevos           int
		reutilizados     int
		tEmision         time.Duration
		tInstanciacion   time.Duration
		errEmision       bool
		errInstanciacion bool
	}
	ventanasA38 := []ventanaA38{}
	// Primer error de emisión (A39): paso límite, texto del emisor,
	// bloque culpable parseado de ese texto y vía de entrada al conjunto.
	primerErrorPaso38 := -1
	primerErrorTexto38 := ""
	var primerErrorCulpable38 recompilador.ClaveBloque
	primerErrorEntrada38 := "ninguno"
	cacheBloquesA38 := map[recompilador.ClaveBloque]bool{}
	prevPasoA38 := 0
	for _, objetivo := range seleccionadas36 {
		neededA38 := map[recompilador.ClaveBloque]bool{}
		for paso := prevPasoA38; paso < objetivo && paso < len(traza); paso++ {
			if blk := bloquePorPC[traza[paso]]; blk != nil && bloqueCompilable(blk) {
				neededA38[blk.Clave] = true
			}
		}
		nuevosA38 := []recompilador.ClaveBloque{}
		reutilizadosA38 := 0
		for clave := range neededA38 {
			if cacheBloquesA38[clave] {
				reutilizadosA38++
			} else {
				nuevosA38 = append(nuevosA38, clave)
			}
		}
		for _, clave := range nuevosA38 {
			cacheBloquesA38[clave] = true
		}
		va := ventanaA38{pasoLimite: objetivo, nuevos: len(nuevosA38), reutilizados: reutilizadosA38}
		if len(nuevosA38) > 0 {
			conjuntoA38 := map[recompilador.ClaveBloque]*recompilador.Bloque{}
			for clave := range cacheBloquesA38 {
				if blk := bloques[clave]; blk != nil {
					conjuntoA38[clave] = blk
				}
			}
			colaA38 := make([]recompilador.ClaveBloque, 0, len(conjuntoA38))
			for clave := range conjuntoA38 {
				colaA38 = append(colaA38, clave)
			}
			for len(colaA38) > 0 {
				c := colaA38[0]
				colaA38 = colaA38[1:]
				for _, suc := range conjuntoA38[c].Sucesores {
					if _, ok := conjuntoA38[suc]; !ok {
						if sb := bloques[suc]; sb != nil {
							conjuntoA38[suc] = sb
							colaA38 = append(colaA38, suc)
						}
					}
				}
			}
			inicioEmi38 := time.Now()
			moduloA38, errEmi38 := recompilador.EmitirWASMConPaginas(conjuntoA38, entrada, paginasWasm)
			va.tEmision = time.Since(inicioEmi38)
			if errEmi38 != nil {
				va.errEmision = true
				if primerErrorPaso38 < 0 {
					primerErrorPaso38 = objetivo
					primerErrorTexto38 = errEmi38.Error()
					parseClave38 := func(s string) recompilador.ClaveBloque {
						thumb := strings.HasPrefix(s, "thumb:")
						hexPart := s[strings.Index(s, ":")+1:]
						v, _ := strconv.ParseUint(hexPart, 16, 32)
						return recompilador.ClaveBloque{Dir: uint32(v), Thumb: thumb}
					}
					if idx := strings.Index(primerErrorTexto38, "sucesor "); idx >= 0 {
						token := strings.Fields(primerErrorTexto38[idx+len("sucesor "):])[0]
						primerErrorCulpable38 = parseClave38(token)
						primerErrorEntrada38 = "cierreSucesorFueraDelMapa"
					} else {
						for _, c := range clavesOrdenadas {
							if _, ok := conjuntoA38[c]; ok && strings.Contains(primerErrorTexto38, c.String()) {
								primerErrorCulpable38 = c
								break
							}
						}
						esNuevo38 := false
						for _, c := range nuevosA38 {
							if c == primerErrorCulpable38 {
								esNuevo38 = true
							}
						}
						switch {
						case esNuevo38:
							primerErrorEntrada38 = "propioVentana"
						case !cacheBloquesA38[primerErrorCulpable38]:
							primerErrorEntrada38 = "cierreSucesores"
						default:
							primerErrorEntrada38 = "cachePrevia"
						}
					}
				}
			} else {
				if tInst, errInst := medirInstanciacionA38(moduloA38); errInst == nil {
					va.tInstanciacion = tInst
				} else {
					va.errInstanciacion = true
				}
			}
		}
		ventanasA38 = append(ventanasA38, va)
		prevPasoA38 = objetivo
	}
	ventanasSinNuevos38 := 0
	ventanasErrorEmi38 := 0
	ventanasErrorInst38 := 0
	exitosas38 := 0
	var tiempoEmisionTotal38, tiempoInstTotal38 time.Duration
	tiemposEmi38 := []time.Duration{}
	tiemposInst38 := []time.Duration{}
	for _, va := range ventanasA38 {
		if va.nuevos == 0 {
			ventanasSinNuevos38++
		}
		if va.errEmision {
			ventanasErrorEmi38++
		}
		if va.errInstanciacion {
			ventanasErrorInst38++
		}
		if va.nuevos > 0 && !va.errEmision && !va.errInstanciacion {
			exitosas38++
		}
		tiempoEmisionTotal38 += va.tEmision
		tiempoInstTotal38 += va.tInstanciacion
		if va.nuevos > 0 {
			tiemposEmi38 = append(tiemposEmi38, va.tEmision)
		}
		if !va.errEmision && !va.errInstanciacion && va.nuevos > 0 {
			tiemposInst38 = append(tiemposInst38, va.tInstanciacion)
		}
	}
	mediana38 := func(tiempos []time.Duration) time.Duration {
		if len(tiempos) == 0 {
			return 0
		}
		copia := append([]time.Duration(nil), tiempos...)
		sort.Slice(copia, func(i, j int) bool { return copia[i] < copia[j] })
		return copia[(len(copia)-1)/2]
	}
	medianaEmision38 := mediana38(tiemposEmi38)
	medianaInst38 := mediana38(tiemposInst38)

	// Censo de bloques compilables no emisibles (A39) por oráculo del
	// propio emisor: cada bloque compilable del mapa se emite en
	// singleton; si el error es solo «sucesor no descubierto» la
	// validación del bloque pasó (emisible en conjunto cerrado), si es
	// otro error el bloque es no emisible y se agrupa por ese texto con
	// su clave sustituida. Fuera del predicado compilable se cuenta
	// aparte (el instrumento sí los separa).
	noEmisibles38 := map[recompilador.ClaveBloque]bool{}
	grupoPorBloque38 := map[recompilador.ClaveBloque]string{}
	fueraDePredicadoSet38 := map[recompilador.ClaveBloque]bool{}
	singletonEmisibles38 := []recompilador.ClaveBloque{}
	gruposCausa38 := map[string]int{}
	compilables38, emisibles38, fueraDePredicado38 := 0, 0, 0
	for _, clave := range clavesOrdenadas {
		blk := bloques[clave]
		if blk == nil {
			continue
		}
		if !bloqueCompilable(blk) {
			fueraDePredicado38++
			fueraDePredicadoSet38[clave] = true
			continue
		}
		compilables38++
		singleton38 := map[recompilador.ClaveBloque]*recompilador.Bloque{clave: blk}
		_, errO := recompilador.EmitirWASMConPaginas(singleton38, clave, 1)
		if errO == nil || strings.Contains(errO.Error(), "no descubierto") {
			emisibles38++
			singletonEmisibles38 = append(singletonEmisibles38, clave)
		} else {
			noEmisibles38[clave] = true
			grupoNormalizado38 := strings.ReplaceAll(errO.Error(), clave.String(), "BLOQUE")
			grupoPorBloque38[clave] = grupoNormalizado38
			gruposCausa38[grupoNormalizado38]++
		}
	}
	pasosNoEmisibles38, blxEnNoEmisibles38, svcEnNoEmisibles38 := 0, 0, 0
	for _, c := range traza {
		blk := bloquePorPC[c]
		if blk == nil || !noEmisibles38[blk.Clave] {
			continue
		}
		pasosNoEmisibles38++
		opX, clasificadoX := opPorPCFull[c]
		esSVCX := clasificadoX && opX == recompilador.IROpSVC
		esBLXX := clasificadoX && opX == recompilador.IROpBlxReg
		if !clasificadoX {
			switch clasificarDec31(c) {
			case 1:
				esSVCX = true
			case 2:
				esBLXX = true
			}
		}
		if esBLXX {
			blxEnNoEmisibles38++
		}
		if esSVCX {
			svcEnNoEmisibles38++
		}
	}
	gruposClaves38 := make([]string, 0, len(gruposCausa38))
	for grupo := range gruposCausa38 {
		gruposClaves38 = append(gruposClaves38, grupo)
	}
	sort.Slice(gruposClaves38, func(i, j int) bool {
		if gruposCausa38[gruposClaves38[i]] != gruposCausa38[gruposClaves38[j]] {
			return gruposCausa38[gruposClaves38[i]] > gruposCausa38[gruposClaves38[j]]
		}
		return gruposClaves38[i] < gruposClaves38[j]
	})
	partesGrupos38 := []string{}
	for _, grupo := range gruposClaves38 {
		partesGrupos38 = append(partesGrupos38, fmt.Sprintf("%dx[%s]", gruposCausa38[grupo], grupo))
	}
	// Cierres limpios (A40): para cada bloque singleton-emisible de A39,
	// cierre transitivo de sucesores con la misma noción que el modelo
	// acumulativo de A38 (BFS desde la semilla, solo sucesores presentes
	// en el mapa). Definición declarada: el cierre INCLUYE el propio
	// bloque; se expande por Sucesores mientras el nodo esté en el mapa;
	// un conjunto de visitados garantiza la terminación sobre el mapa
	// finito (los ciclos se absorben en visitados, no se asume nada más:
	// «reencuentro» = arista examinada hacia un nodo ya visitado). Los
	// sucesores fuera del mapa no se expanden (como en A38) y se cuentan.
	// Limpio = ningún miembro de los 103 no emisibles de A39 en el cierre;
	// contaminado = al menos uno. Se cuenta además, aparte, cuántos
	// cierres contienen algún bloque fuera del predicado compilable.
	pasosPorBloque40 := map[recompilador.ClaveBloque]int{}
	for _, c := range traza {
		if blk := bloquePorPC[c]; blk != nil {
			pasosPorBloque40[blk.Clave]++
		}
	}
	limpios40, contaminados40 := 0, 0
	limpiosSinFuera40 := 0
	pasosLimpios40, pasosContaminados40 := 0, 0
	pasosLimpiosSinFuera40 := 0
	cierresConReencuentro40 := 0
	cierresConSucesorFuera40 := 0
	cierresConFueraPredicado40 := 0
	sucesoresFueraDistintos40 := map[recompilador.ClaveBloque]bool{}
	// A41: lista de contaminados y, por bloque, los grupos de causa de
	// los 103 que su cierre alcanza (recogidos en este mismo BFS: cada
	// nodo visitado que es no-emisible aporta su grupo del oráculo).
	contaminadosLista40 := []recompilador.ClaveBloque{}
	gruposAlcanzados41 := map[recompilador.ClaveBloque][]string{}
	for _, clave := range singletonEmisibles38 {
		visitados40 := map[recompilador.ClaveBloque]bool{clave: true}
		cola40 := []recompilador.ClaveBloque{clave}
		contaminado40 := false
		reencuentro40 := false
		conSucesorFuera40 := false
		conFueraPredicado40 := false
		gruposAlcanzadosSet41 := map[string]bool{}
		for len(cola40) > 0 {
			c40 := cola40[0]
			cola40 = cola40[1:]
			if noEmisibles38[c40] {
				contaminado40 = true
				gruposAlcanzadosSet41[grupoPorBloque38[c40]] = true
			}
			if fueraDePredicadoSet38[c40] {
				conFueraPredicado40 = true
			}
			for _, suc := range bloques[c40].Sucesores {
				if bloques[suc] == nil {
					conSucesorFuera40 = true
					sucesoresFueraDistintos40[suc] = true
					continue
				}
				if visitados40[suc] {
					reencuentro40 = true
					continue
				}
				visitados40[suc] = true
				cola40 = append(cola40, suc)
			}
		}
		if contaminado40 {
			contaminados40++
			pasosContaminados40 += pasosPorBloque40[clave]
			contaminadosLista40 = append(contaminadosLista40, clave)
			grupos41 := make([]string, 0, len(gruposAlcanzadosSet41))
			for grupo41 := range gruposAlcanzadosSet41 {
				grupos41 = append(grupos41, grupo41)
			}
			sort.Strings(grupos41)
			gruposAlcanzados41[clave] = grupos41
		} else {
			limpios40++
			pasosLimpios40 += pasosPorBloque40[clave]
			if !conFueraPredicado40 {
				limpiosSinFuera40++
				pasosLimpiosSinFuera40 += pasosPorBloque40[clave]
			}
		}
		if reencuentro40 {
			cierresConReencuentro40++
		}
		if conSucesorFuera40 {
			cierresConSucesorFuera40++
		}
		if conFueraPredicado40 {
			cierresConFueraPredicado40++
		}
	}
	// Rankings por pasos (A41): contaminados de A40 y los 103 de A39,
	// ordenados por pasos descendente (desempate por clave, para que el
	// orden sea determinista). Top-10 declarado con suma y resto agregado
	// contra los totales de A40/A39 de esta misma corrida.
	ordenarPorPasos41 := func(claves []recompilador.ClaveBloque) []recompilador.ClaveBloque {
		ordenadas := append([]recompilador.ClaveBloque(nil), claves...)
		sort.Slice(ordenadas, func(i, j int) bool {
			if pasosPorBloque40[ordenadas[i]] != pasosPorBloque40[ordenadas[j]] {
				return pasosPorBloque40[ordenadas[i]] > pasosPorBloque40[ordenadas[j]]
			}
			return ordenadas[i].String() < ordenadas[j].String()
		})
		return ordenadas
	}
	contaminadosOrdenados41 := ordenarPorPasos41(contaminadosLista40)
	noEmisiblesLista41 := make([]recompilador.ClaveBloque, 0, len(noEmisibles38))
	for clave41 := range noEmisibles38 {
		noEmisiblesLista41 = append(noEmisiblesLista41, clave41)
	}
	noEmisiblesOrdenados41 := ordenarPorPasos41(noEmisiblesLista41)
	sumTop := func(ordenadas []recompilador.ClaveBloque, n int) int {
		if n > len(ordenadas) {
			n = len(ordenadas)
		}
		suma := 0
		for _, clave41 := range ordenadas[:n] {
			suma += pasosPorBloque40[clave41]
		}
		return suma
	}
	sumaTop10Contaminados41 := sumTop(contaminadosOrdenados41, 10)
	sumaTop10NoEmisibles41 := sumTop(noEmisiblesOrdenados41, 10)
	partesTopContaminados41 := []string{}
	for _, clave41 := range contaminadosOrdenados41[:min(10, len(contaminadosOrdenados41))] {
		causa41 := "cierrePisa[" + strings.Join(gruposAlcanzados41[clave41], "+") + "]"
		if grupoPropio41, esNoEmisible41 := grupoPorBloque38[clave41]; esNoEmisible41 {
			causa41 = "propio[" + grupoPropio41 + "]"
		}
		partesTopContaminados41 = append(partesTopContaminados41, fmt.Sprintf("%s:%d:%s", clave41.String(), pasosPorBloque40[clave41], causa41))
	}
	partesTopNoEmisibles41 := []string{}
	for _, clave41 := range noEmisiblesOrdenados41[:min(10, len(noEmisiblesOrdenados41))] {
		partesTopNoEmisibles41 = append(partesTopNoEmisibles41, fmt.Sprintf("%s:%d:%s", clave41.String(), pasosPorBloque40[clave41], grupoPorBloque38[clave41]))
	}
	// Sensibilidad por familia (A42): por cada grupo de causa de A39 se
	// excluye SOLO ese grupo del conjunto de los 103 y se reclasifica a
	// los 775 contaminados sobre los mismos cierres de A40. La exclusión
	// no altera la alcanzabilidad del BFS (solo cambia qué nodos cuentan
	// como contaminantes), así que basta el conjunto de grupos alcanzados
	// por bloque de A41: un contaminado pasa a limpio al excluir G si y
	// solo si todos sus grupos alcanzados son G. En consecuencia las
	// filas son disjuntas por construcción (ningún bloque se libera con
	// dos familias distintas) y la unión son los de un único grupo
	// alcanzado; los multigrupo no los libera ninguna exclusión simple.
	gruposA39 := make([]string, 0, len(gruposCausa38))
	for grupo42 := range gruposCausa38 {
		gruposA39 = append(gruposA39, grupo42)
	}
	liberadosPorGrupo42 := map[string]int{}
	pasosLiberadosPorGrupo42 := map[string]int{}
	for _, clave42 := range contaminadosLista40 {
		gruposAlcanzados42 := gruposAlcanzados41[clave42]
		if len(gruposAlcanzados42) == 1 {
			g42 := gruposAlcanzados42[0]
			liberadosPorGrupo42[g42]++
			pasosLiberadosPorGrupo42[g42] += pasosPorBloque40[clave42]
		}
	}
	gruposOrdenados42 := append([]string(nil), gruposA39...)
	sort.Slice(gruposOrdenados42, func(i, j int) bool {
		if pasosLiberadosPorGrupo42[gruposOrdenados42[i]] != pasosLiberadosPorGrupo42[gruposOrdenados42[j]] {
			return pasosLiberadosPorGrupo42[gruposOrdenados42[i]] > pasosLiberadosPorGrupo42[gruposOrdenados42[j]]
		}
		return gruposOrdenados42[i] < gruposOrdenados42[j]
	})
	partesFamilias42 := []string{}
	unionLiberados42, pasosUnionLiberados42 := 0, 0
	for _, g42 := range gruposOrdenados42 {
		partesFamilias42 = append(partesFamilias42, fmt.Sprintf("%s|liberados=%d|pasos=%d", g42, liberadosPorGrupo42[g42], pasosLiberadosPorGrupo42[g42]))
		unionLiberados42 += liberadosPorGrupo42[g42]
		pasosUnionLiberados42 += pasosLiberadosPorGrupo42[g42]
	}
	// Efecto combinado: criterio de elección según A41 —desplazamiento
	// por registro domina los pasos no-emisibles (top-2 = 85,2 %)— y el
	// clúster mul+mla es el alcanzado por el bloque contaminado mayor
	// (top-1 de A41) y por otros cuatro del top-10—. Se excluyen a la vez
	// los tres grupos-texto (desplazamiento, mul, mla) del conjunto de
	// contaminantes y se cuenta lo que queda contaminado.
	excluidosCombinado42 := map[string]bool{}
	for g42 := range gruposCausa38 {
		if strings.Contains(g42, "desplazamiento por registro") || strings.Contains(g42, "operación mul ") || strings.Contains(g42, "operación mla ") {
			excluidosCombinado42[g42] = true
		}
	}
	liberadosCombinado42, pasosLiberadosCombinado42 := 0, 0
	for _, clave42 := range contaminadosLista40 {
		libre42 := true
		for _, g42 := range gruposAlcanzados41[clave42] {
			if !excluidosCombinado42[g42] {
				libre42 = false
				break
			}
		}
		if libre42 {
			liberadosCombinado42++
			pasosLiberadosCombinado42 += pasosPorBloque40[clave42]
		}
	}
	// Culpables concretos del top contaminado (A43): para cada uno de
	// los tres bloques contaminados con más pasos (ranking de A41 en
	// esta misma corrida) se recomputa su BFS de A40 y se lista el
	// conjunto de bloques no-emisibles de A39 ALCANZADO desde ese bloque
	// (PC, grupo del oráculo y pasos propios en la traza). Solo se
	// publica el conjunto alcanzado: no se reconstruye ni se infiere
	// ninguna cadena de sucesores entre el bloque y cada culpable.
	type culpablesTop43 struct {
		bloque     recompilador.ClaveBloque
		pasos      int
		nCulpables int
		sumaPasos  int
		partes     []string
		alcanzados []recompilador.ClaveBloque
	}
	culpablesTop43Lista := []culpablesTop43{}
	for _, clave43 := range contaminadosOrdenados41[:min(3, len(contaminadosOrdenados41))] {
		visitados43 := map[recompilador.ClaveBloque]bool{clave43: true}
		cola43 := []recompilador.ClaveBloque{clave43}
		alcanzados43 := []recompilador.ClaveBloque{}
		for len(cola43) > 0 {
			c43 := cola43[0]
			cola43 = cola43[1:]
			if noEmisibles38[c43] {
				alcanzados43 = append(alcanzados43, c43)
			}
			for _, suc := range bloques[c43].Sucesores {
				if bloques[suc] == nil || visitados43[suc] {
					continue
				}
				visitados43[suc] = true
				cola43 = append(cola43, suc)
			}
		}
		alcanzados43 = ordenarPorPasos41(alcanzados43)
		ct43 := culpablesTop43{bloque: clave43, pasos: pasosPorBloque40[clave43], nCulpables: len(alcanzados43), alcanzados: alcanzados43}
		for _, cul43 := range alcanzados43 {
			ct43.sumaPasos += pasosPorBloque40[cul43]
			ct43.partes = append(ct43.partes, fmt.Sprintf("%s:%d:%s", cul43.String(), pasosPorBloque40[cul43], grupoPorBloque38[cul43]))
		}
		culpablesTop43Lista = append(culpablesTop43Lista, ct43)
	}
	// Fan-in y sensibilidad por bloque concreto (A44): culpables elegidos
	// como los dos no-emisibles con más pasos propios en la traza (top-2
	// del ranking de A41 en esta misma corrida). Para cada contaminado
	// de A40 se recomputa su BFS y se recoge el conjunto concreto de
	// no-emisibles alcanzado; fan-in = cuántos contaminados lo alcanzan
	// (y sus pasos). Sensibilidad por bloque (no por familia): excluir
	// solo {A} libera al bloque si su conjunto alcanzado ⊆ {A}; ningún
	// bloque se libera en ambas filas simples (sería ⊆{A} y ⊆{B}) —los
	// que alcanzan a ambos solo se liberan excluyendo los dos a la vez—.
	var culpableA44, culpableB44 recompilador.ClaveBloque
	if len(noEmisiblesOrdenados41) > 0 {
		culpableA44 = noEmisiblesOrdenados41[0]
		culpableB44 = noEmisiblesOrdenados41[min(1, len(noEmisiblesOrdenados41)-1)]
	}
	alcanzanA44, alcanzanB44, alcanzanAmbos44 := 0, 0, 0
	pasosAlcanzanA44, pasosAlcanzanB44, pasosAlcanzanAmbos44 := 0, 0, 0
	liberadosSoloA44, liberadosSoloB44, liberadosAmbos44 := 0, 0, 0
	pasosLiberadosSoloA44, pasosLiberadosSoloB44, pasosLiberadosAmbos44 := 0, 0, 0
	// A45: conjunto concreto de no-emisibles alcanzado por cada contaminado.
	conjuntosAlcanzados45 := map[recompilador.ClaveBloque][]recompilador.ClaveBloque{}
	for _, clave44 := range contaminadosLista40 {
		visitados44 := map[recompilador.ClaveBloque]bool{clave44: true}
		cola44 := []recompilador.ClaveBloque{clave44}
		alcanzados44 := map[recompilador.ClaveBloque]bool{}
		for len(cola44) > 0 {
			c44 := cola44[0]
			cola44 = cola44[1:]
			if noEmisibles38[c44] {
				alcanzados44[c44] = true
			}
			for _, suc := range bloques[c44].Sucesores {
				if bloques[suc] == nil || visitados44[suc] {
					continue
				}
				visitados44[suc] = true
				cola44 = append(cola44, suc)
			}
		}
		{
			solo45 := make([]recompilador.ClaveBloque, 0, len(alcanzados44))
			for c45 := range alcanzados44 {
				solo45 = append(solo45, c45)
			}
			conjuntosAlcanzados45[clave44] = solo45
		}
		p44 := pasosPorBloque40[clave44]
		tocaA44 := alcanzados44[culpableA44]
		tocaB44 := alcanzados44[culpableB44]
		if tocaA44 {
			alcanzanA44++
			pasosAlcanzanA44 += p44
		}
		if tocaB44 {
			alcanzanB44++
			pasosAlcanzanB44 += p44
		}
		if tocaA44 && tocaB44 {
			alcanzanAmbos44++
			pasosAlcanzanAmbos44 += p44
		}
		if len(alcanzados44) == 1 && tocaA44 {
			liberadosSoloA44++
			pasosLiberadosSoloA44 += p44
		}
		if len(alcanzados44) == 1 && tocaB44 {
			liberadosSoloB44++
			pasosLiberadosSoloB44 += p44
		}
		soloElegidos44 := true
		for c44 := range alcanzados44 {
			if c44 != culpableA44 && c44 != culpableB44 {
				soloElegidos44 = false
				break
			}
		}
		if soloElegidos44 && len(alcanzados44) > 0 {
			liberadosAmbos44++
			pasosLiberadosAmbos44 += p44
		}
	}
	// Sensibilidad por conjuntos concretos (A45): los conjuntos excluidos
	// son, por ranking de A41, los culpables alcanzados por el bloque en
	// posición 2 (índice 1), 1 (índice 0) y 3 (índice 2) —en la traza de
	// 10M, 0x62A18, 0x64228 y 0x62174—. Método A42 por bloque: un
	// contaminado se libera al excluir el conjunto S si y solo si todos
	// los no-emisibles de su cierre pertenecen a S (no por resta de
	// filas). Si libera 0 se detalla, sobre los bloques que sí tocan S,
	// los culpables fuera de S que alcanzan (distintos y por grupo).
	type conjunto45 struct {
		origen      recompilador.ClaveBloque
		excluidos   map[recompilador.ClaveBloque]bool
		nExcluye    int
		liberados   int
		pasosLib    int
		relevantes  int
		fuera       map[recompilador.ClaveBloque]bool
		gruposFuera map[string]bool
	}
	conjuntos45 := []conjunto45{}
	for _, idx45 := range []int{1, 0, 2} {
		if idx45 >= len(culpablesTop43Lista) {
			continue
		}
		ct45 := culpablesTop43Lista[idx45]
		cj45 := conjunto45{origen: ct45.bloque, excluidos: map[recompilador.ClaveBloque]bool{}, fuera: map[recompilador.ClaveBloque]bool{}, gruposFuera: map[string]bool{}}
		for _, c45 := range ct45.alcanzados {
			cj45.excluidos[c45] = true
		}
		cj45.nExcluye = len(cj45.excluidos)
		for _, clave45 := range contaminadosLista40 {
			alcanzados45 := conjuntosAlcanzados45[clave45]
			toca45 := false
			for _, c45 := range alcanzados45 {
				if cj45.excluidos[c45] {
					toca45 = true
					break
				}
			}
			if !toca45 {
				continue
			}
			cj45.relevantes++
			subconjunto45 := true
			for _, c45 := range alcanzados45 {
				if !cj45.excluidos[c45] {
					subconjunto45 = false
					cj45.fuera[c45] = true
					cj45.gruposFuera[grupoPorBloque38[c45]] = true
				}
			}
			if subconjunto45 {
				cj45.liberados++
				cj45.pasosLib += pasosPorBloque40[clave45]
			}
		}
		conjuntos45 = append(conjuntos45, cj45)
	}
	// Unión de los tres conjuntos (A46): se excluyen los 13 bloques a la
	// vez y se recalcula por subconjunto sobre los mismos conjuntos
	// alcanzados de A45 (no se suman las filas separadas). Se mide el
	// solape: bloques liberados por más de un conjunto separado en A45 y
	// bloques que solo libera la unión (su conjunto alcanzado cruza
	// conjuntos sin estar contenido en ninguno solo).
	union46 := map[recompilador.ClaveBloque]bool{}
	sumaFilasBloques46, sumaFilasPasos46 := 0, 0
	for _, cj46 := range conjuntos45 {
		for c46 := range cj46.excluidos {
			union46[c46] = true
		}
		sumaFilasBloques46 += cj46.liberados
		sumaFilasPasos46 += cj46.pasosLib
	}
	liberadosUnion46, pasosLiberadosUnion46 := 0, 0
	porAlguno46, pasosPorAlguno46 := 0, 0
	porMasDeUno46, pasosPorMasDeUno46 := 0, 0
	for _, clave46 := range contaminadosLista40 {
		alcanzados46 := conjuntosAlcanzados45[clave46]
		if len(alcanzados46) == 0 {
			continue
		}
		nSets46 := 0
		for _, cj46 := range conjuntos45 {
			libre46 := true
			for _, c46 := range alcanzados46 {
				if !cj46.excluidos[c46] {
					libre46 = false
					break
				}
			}
			if libre46 {
				nSets46++
			}
		}
		libreUnion46 := true
		for _, c46 := range alcanzados46 {
			if !union46[c46] {
				libreUnion46 = false
				break
			}
		}
		p46 := pasosPorBloque40[clave46]
		if libreUnion46 {
			liberadosUnion46++
			pasosLiberadosUnion46 += p46
		}
		if nSets46 >= 1 {
			porAlguno46++
			pasosPorAlguno46 += p46
		}
		if nSets46 >= 2 {
			porMasDeUno46++
			pasosPorMasDeUno46 += p46
		}
	}
	// Caracterización de los restantes tras la unión (A47): restantes =
	// contaminados no liberados por la unión de 13 en A46. Por cada
	// restante se listan sus grupos residuales (grupos de los culpables
	// alcanzados fuera de la unión); un restante que pisa dos grupos
	// residuales cuenta en ambas filas (doble conteo declarado, también
	// en sus pasos). Top de restantes por pasos con suma y resto contra
	// el total de pasos restantes de A46.
	restantes47 := []recompilador.ClaveBloque{}
	gruposResiduales47 := map[recompilador.ClaveBloque][]string{}
	bloquesPorGrupo47 := map[string]int{}
	pasosPorGrupo47 := map[string]int{}
	restantesMultigrupo47 := 0
	for _, clave47 := range contaminadosLista40 {
		alcanzados47 := conjuntosAlcanzados45[clave47]
		enUnion47 := len(alcanzados47) > 0
		for _, c47 := range alcanzados47 {
			if !union46[c47] {
				enUnion47 = false
				break
			}
		}
		if enUnion47 {
			continue
		}
		restantes47 = append(restantes47, clave47)
		gruposSet47 := map[string]bool{}
		for _, c47 := range alcanzados47 {
			if !union46[c47] {
				gruposSet47[grupoPorBloque38[c47]] = true
			}
		}
		gruposLista47 := make([]string, 0, len(gruposSet47))
		for g47 := range gruposSet47 {
			gruposLista47 = append(gruposLista47, g47)
			bloquesPorGrupo47[g47]++
			pasosPorGrupo47[g47] += pasosPorBloque40[clave47]
		}
		sort.Strings(gruposLista47)
		gruposResiduales47[clave47] = gruposLista47
		if len(gruposLista47) >= 2 {
			restantesMultigrupo47++
		}
	}
	grupos47 := make([]string, 0, len(bloquesPorGrupo47))
	for g47 := range bloquesPorGrupo47 {
		grupos47 = append(grupos47, g47)
	}
	sort.Slice(grupos47, func(i, j int) bool {
		if pasosPorGrupo47[grupos47[i]] != pasosPorGrupo47[grupos47[j]] {
			return pasosPorGrupo47[grupos47[i]] > pasosPorGrupo47[grupos47[j]]
		}
		return grupos47[i] < grupos47[j]
	})
	partesGrupos47 := []string{}
	for _, g47 := range grupos47 {
		partesGrupos47 = append(partesGrupos47, fmt.Sprintf("%s|bloques=%d|pasos=%d", g47, bloquesPorGrupo47[g47], pasosPorGrupo47[g47]))
	}
	restantesOrdenados47 := ordenarPorPasos41(restantes47)
	sumaTopRestantes47 := sumTop(restantesOrdenados47, 10)
	partesTopRestantes47 := []string{}
	for _, clave47 := range restantesOrdenados47[:min(10, len(restantesOrdenados47))] {
		partesTopRestantes47 = append(partesTopRestantes47, fmt.Sprintf("%s:%d:gruposResiduales[%s]", clave47.String(), pasosPorBloque40[clave47], strings.Join(gruposResiduales47[clave47], "+")))
	}
	// Culpables residuales del bloque más caliente de la cola (A48):
	// para el primer restante del ranking de A47 (en esta corrida) se
	// recomputa su BFS de A40 y se listan los no-emisibles residuales
	// alcanzados (fuera de la unión de 13 de A46), con PC, grupo y pasos
	// propios. Solo conjunto alcanzado: sin cadena de sucesores inferida.
	var bloque48 recompilador.ClaveBloque
	culpablesResiduales48 := []recompilador.ClaveBloque{}
	nAlcanzados48, nEnUnion48, sumaPasosResiduales48 := 0, 0, 0
	partesCulpables48 := []string{}
	if len(restantesOrdenados47) > 0 {
		bloque48 = restantesOrdenados47[0]
		visitados48 := map[recompilador.ClaveBloque]bool{bloque48: true}
		cola48 := []recompilador.ClaveBloque{bloque48}
		alcanzados48 := []recompilador.ClaveBloque{}
		for len(cola48) > 0 {
			c48 := cola48[0]
			cola48 = cola48[1:]
			if noEmisibles38[c48] {
				alcanzados48 = append(alcanzados48, c48)
			}
			for _, suc := range bloques[c48].Sucesores {
				if bloques[suc] == nil || visitados48[suc] {
					continue
				}
				visitados48[suc] = true
				cola48 = append(cola48, suc)
			}
		}
		nAlcanzados48 = len(alcanzados48)
		for _, c48 := range alcanzados48 {
			if union46[c48] {
				nEnUnion48++
			} else {
				culpablesResiduales48 = append(culpablesResiduales48, c48)
			}
		}
		culpablesResiduales48 = ordenarPorPasos41(culpablesResiduales48)
		for _, c48 := range culpablesResiduales48 {
			sumaPasosResiduales48 += pasosPorBloque40[c48]
			partesCulpables48 = append(partesCulpables48, fmt.Sprintf("%s:%d:%s", c48.String(), pasosPorBloque40[c48], grupoPorBloque38[c48]))
		}
	}
	// Unión 13+8 (A49): se excluye la unión de los 13 de A46 y los
	// culpables residuales de A48 (21 en total en la traza de 10M) y se
	// recalcula por subconjunto sobre los mismos conjuntos alcanzados.
	// Incremental = liberados entre los restantes de A46 (no liberados
	// por los 13 solos); solape = liberados por los 13 solos que también
	// quedan liberados al añadir los 8 (por monotonía del subconjunto).
	union2149 := map[recompilador.ClaveBloque]bool{}
	for c49 := range union46 {
		union2149[c49] = true
	}
	for _, c49 := range culpablesResiduales48 {
		union2149[c49] = true
	}
	liberados21_49, pasos21_49 := 0, 0
	incremental49, pasosIncremental49 := 0, 0
	solape49, pasosSolape49 := 0, 0
	for _, clave49 := range contaminadosLista40 {
		alcanzados49 := conjuntosAlcanzados45[clave49]
		if len(alcanzados49) == 0 {
			continue
		}
		libre1349, libre2149 := true, true
		for _, c49 := range alcanzados49 {
			if !union46[c49] {
				libre1349 = false
			}
			if !union2149[c49] {
				libre2149 = false
			}
		}
		p49 := pasosPorBloque40[clave49]
		if libre2149 {
			liberados21_49++
			pasos21_49 += p49
		}
		if libre2149 && !libre1349 {
			incremental49++
			pasosIncremental49 += p49
		}
		if libre2149 && libre1349 {
			solape49++
			pasosSolape49 += p49
		}
	}
	// Cola tras la unión 21 (A50): restantes = contaminados no liberados
	// al excluir los 21 de A49. Por familia residual alcanzada fuera de
	// la unión, con doble conteo declarado (un restante que pisa dos
	// grupos cuenta en ambas filas, también en pasos; la suma de filas
	// no es el total de restantes ni de sus pasos). Top por pasos con
	// suma del top-10 y resto agregado contra el total de la cola.
	restantes50 := []recompilador.ClaveBloque{}
	gruposResiduales50 := map[recompilador.ClaveBloque][]string{}
	bloquesPorGrupo50 := map[string]int{}
	pasosPorGrupo50 := map[string]int{}
	restantesMultigrupo50 := 0
	totalPasosRestantes50 := 0
	for _, clave50 := range contaminadosLista40 {
		alcanzados50 := conjuntosAlcanzados45[clave50]
		enUnion50 := len(alcanzados50) > 0
		for _, c50 := range alcanzados50 {
			if !union2149[c50] {
				enUnion50 = false
				break
			}
		}
		if enUnion50 {
			continue
		}
		restantes50 = append(restantes50, clave50)
		totalPasosRestantes50 += pasosPorBloque40[clave50]
		gruposSet50 := map[string]bool{}
		for _, c50 := range alcanzados50 {
			if !union2149[c50] {
				gruposSet50[grupoPorBloque38[c50]] = true
			}
		}
		gruposLista50 := make([]string, 0, len(gruposSet50))
		for g50 := range gruposSet50 {
			gruposLista50 = append(gruposLista50, g50)
			bloquesPorGrupo50[g50]++
			pasosPorGrupo50[g50] += pasosPorBloque40[clave50]
		}
		sort.Strings(gruposLista50)
		gruposResiduales50[clave50] = gruposLista50
		if len(gruposLista50) >= 2 {
			restantesMultigrupo50++
		}
	}
	grupos50 := make([]string, 0, len(bloquesPorGrupo50))
	for g50 := range bloquesPorGrupo50 {
		grupos50 = append(grupos50, g50)
	}
	sort.Slice(grupos50, func(i, j int) bool {
		if pasosPorGrupo50[grupos50[i]] != pasosPorGrupo50[grupos50[j]] {
			return pasosPorGrupo50[grupos50[i]] > pasosPorGrupo50[grupos50[j]]
		}
		return grupos50[i] < grupos50[j]
	})
	partesGrupos50 := []string{}
	for _, g50 := range grupos50 {
		partesGrupos50 = append(partesGrupos50, fmt.Sprintf("%s|bloques=%d|pasos=%d", g50, bloquesPorGrupo50[g50], pasosPorGrupo50[g50]))
	}
	restantesOrdenados50 := ordenarPorPasos41(restantes50)
	sumaTopRestantes50 := sumTop(restantesOrdenados50, 10)
	partesTopRestantes50 := []string{}
	for _, clave50 := range restantesOrdenados50[:min(10, len(restantesOrdenados50))] {
		partesTopRestantes50 = append(partesTopRestantes50, fmt.Sprintf("%s:%d:familiasResiduales[%s]", clave50.String(), pasosPorBloque40[clave50], strings.Join(gruposResiduales50[clave50], "+")))
	}
	// Sensibilidad de la familia desplazamiento residual (A51): conjunto
	// exacto = no-emisibles de desplazamiento fuera de la unión 21. Se
	// excluye además ese conjunto y se recalcula por subconjunto sobre
	// los restantes de A50 (cada bloque cuenta una vez; sin restar filas
	// de A50). Solape: restantes que tocan desplazamiento residual y
	// además otra familia residual (no se liberan).
	grupoDesp51 := ""
	for g51 := range gruposCausa38 {
		if strings.Contains(g51, "desplazamiento por registro") {
			grupoDesp51 = g51
		}
	}
	residDesp51 := map[recompilador.ClaveBloque]bool{}
	for c51 := range noEmisibles38 {
		if !union2149[c51] && strings.Contains(grupoPorBloque38[c51], "desplazamiento por registro") {
			residDesp51[c51] = true
		}
	}
	excluidos51 := map[recompilador.ClaveBloque]bool{}
	for c51 := range union2149 {
		excluidos51[c51] = true
	}
	for c51 := range residDesp51 {
		excluidos51[c51] = true
	}
	liberados51, pasosLiberados51 := 0, 0
	tocanDesp51, liberadosQueTocan51, noLiberadosQueTocan51 := 0, 0, 0
	pasosNoLiberadosQueTocan51 := 0
	var bloqueSolape51 recompilador.ClaveBloque
	for _, clave51 := range restantes50 {
		alcanzados51 := conjuntosAlcanzados45[clave51]
		libre51 := len(alcanzados51) > 0
		toca51 := false
		for _, c51 := range alcanzados51 {
			if residDesp51[c51] {
				toca51 = true
			}
			if !excluidos51[c51] {
				libre51 = false
			}
		}
		p51 := pasosPorBloque40[clave51]
		if libre51 {
			liberados51++
			pasosLiberados51 += p51
		}
		if toca51 {
			tocanDesp51++
			if libre51 {
				liberadosQueTocan51++
			} else {
				noLiberadosQueTocan51++
				pasosNoLiberadosQueTocan51 += p51
				bloqueSolape51 = clave51
			}
		}
	}
	// Sensibilidad blx-reg residual (A52): conjunto exacto = no-emisibles
	// blx-reg del censo fuera de los 30 excluidos en A51. Se recalcula por
	// subconjunto sobre los restantes tras A51 (631 en la traza de 10M),
	// cada bloque una vez. Solape: restantes que tocan blx-reg residual y
	// además otra familia (no se liberan), incluido el seguimiento del
	// bloque-solape de A51.
	grupoBlx52 := ""
	for g52 := range gruposCausa38 {
		if strings.Contains(g52, "operación blx-reg") {
			grupoBlx52 = g52
		}
	}
	residBlx52 := map[recompilador.ClaveBloque]bool{}
	for c52 := range noEmisibles38 {
		if !excluidos51[c52] && strings.Contains(grupoPorBloque38[c52], "operación blx-reg") {
			residBlx52[c52] = true
		}
	}
	excluidos52 := map[recompilador.ClaveBloque]bool{}
	for c52 := range excluidos51 {
		excluidos52[c52] = true
	}
	for c52 := range residBlx52 {
		excluidos52[c52] = true
	}
	restantesTras51_52 := []recompilador.ClaveBloque{}
	totalPasosTras51_52 := 0
	for _, clave52 := range restantes50 {
		libre51_52 := len(conjuntosAlcanzados45[clave52]) > 0
		for _, c52 := range conjuntosAlcanzados45[clave52] {
			if !excluidos51[c52] {
				libre51_52 = false
				break
			}
		}
		if !libre51_52 {
			restantesTras51_52 = append(restantesTras51_52, clave52)
			totalPasosTras51_52 += pasosPorBloque40[clave52]
		}
	}
	liberados52, pasosLiberados52 := 0, 0
	tocanBlx52, liberadosQueTocanBlx52, noLiberadosQueTocanBlx52 := 0, 0, 0
	pasosNoLiberadosQueTocanBlx52 := 0
	solape51Liberado52 := false
	for _, clave52 := range restantesTras51_52 {
		alcanzados52 := conjuntosAlcanzados45[clave52]
		libre52 := len(alcanzados52) > 0
		toca52 := false
		for _, c52 := range alcanzados52 {
			if residBlx52[c52] {
				toca52 = true
			}
			if !excluidos52[c52] {
				libre52 = false
			}
		}
		p52 := pasosPorBloque40[clave52]
		if libre52 {
			liberados52++
			pasosLiberados52 += p52
			if clave52 == bloqueSolape51 {
				solape51Liberado52 = true
			}
		}
		if toca52 {
			tocanBlx52++
			if libre52 {
				liberadosQueTocanBlx52++
			} else {
				noLiberadosQueTocanBlx52++
				pasosNoLiberadosQueTocanBlx52 += p52
			}
		}
	}
	// Cola tras los 75 (A53): restantes = no liberados en A52. Cada
	// restante se clasifica por TODOS los grupos residuales que pisa
	// fuera de los 75 excluidos (doble conteo declarado como en A50:
	// un restante que pisa dos grupos cuenta en ambas filas, también en
	// pasos). Top por pasos con suma del top-10 y resto agregado.
	restantes53 := []recompilador.ClaveBloque{}
	gruposResiduales53 := map[recompilador.ClaveBloque][]string{}
	bloquesPorGrupo53 := map[string]int{}
	pasosPorGrupo53 := map[string]int{}
	restantesMultigrupo53 := 0
	totalPasosRestantes53 := 0
	for _, clave53 := range restantesTras51_52 {
		alcanzados53 := conjuntosAlcanzados45[clave53]
		libre53 := len(alcanzados53) > 0
		for _, c53 := range alcanzados53 {
			if !excluidos52[c53] {
				libre53 = false
				break
			}
		}
		if libre53 {
			continue
		}
		restantes53 = append(restantes53, clave53)
		totalPasosRestantes53 += pasosPorBloque40[clave53]
		gruposSet53 := map[string]bool{}
		for _, c53 := range alcanzados53 {
			if !excluidos52[c53] {
				gruposSet53[grupoPorBloque38[c53]] = true
			}
		}
		gruposLista53 := make([]string, 0, len(gruposSet53))
		for g53 := range gruposSet53 {
			gruposLista53 = append(gruposLista53, g53)
			bloquesPorGrupo53[g53]++
			pasosPorGrupo53[g53] += pasosPorBloque40[clave53]
		}
		sort.Strings(gruposLista53)
		gruposResiduales53[clave53] = gruposLista53
		if len(gruposLista53) >= 2 {
			restantesMultigrupo53++
		}
	}
	grupos53 := make([]string, 0, len(bloquesPorGrupo53))
	for g53 := range bloquesPorGrupo53 {
		grupos53 = append(grupos53, g53)
	}
	sort.Slice(grupos53, func(i, j int) bool {
		if pasosPorGrupo53[grupos53[i]] != pasosPorGrupo53[grupos53[j]] {
			return pasosPorGrupo53[grupos53[i]] > pasosPorGrupo53[grupos53[j]]
		}
		return grupos53[i] < grupos53[j]
	})
	partesGrupos53 := []string{}
	for _, g53 := range grupos53 {
		partesGrupos53 = append(partesGrupos53, fmt.Sprintf("%s|bloques=%d|pasos=%d", g53, bloquesPorGrupo53[g53], pasosPorGrupo53[g53]))
	}
	restantesOrdenados53 := ordenarPorPasos41(restantes53)
	sumaTopRestantes53 := sumTop(restantesOrdenados53, 10)
	partesTopRestantes53 := []string{}
	for _, clave53 := range restantesOrdenados53[:min(10, len(restantesOrdenados53))] {
		partesTopRestantes53 = append(partesTopRestantes53, fmt.Sprintf("%s:%d:familiasResiduales[%s]", clave53.String(), pasosPorBloque40[clave53], strings.Join(gruposResiduales53[clave53], "+")))
	}
	// Sensibilidad tablas residuales (A54): conjunto exacto = no-emisibles
	// tabla (ambos grupos-texto del censo) fuera de los 75 excluidos. Se
	// excluye además y se recalcula por subconjunto sobre los restantes
	// de A53 (cada bloque cuenta una vez; sin restar filas de A53).
	// Solape: restantes que tocan tabla residual y además otra familia
	// residual (no se liberan).
	residTabla54 := map[recompilador.ClaveBloque]bool{}
	for c54 := range noEmisibles38 {
		if !excluidos52[c54] && strings.Contains(grupoPorBloque38[c54], "operación tabla") {
			residTabla54[c54] = true
		}
	}
	excluidos54 := map[recompilador.ClaveBloque]bool{}
	for c54 := range excluidos52 {
		excluidos54[c54] = true
	}
	for c54 := range residTabla54 {
		excluidos54[c54] = true
	}
	liberados54, pasosLiberados54 := 0, 0
	tocanTabla54, liberadosQueTocan54, noLiberadosQueTocan54 := 0, 0, 0
	pasosNoLiberadosQueTocan54 := 0
	for _, clave54 := range restantes53 {
		alcanzados54 := conjuntosAlcanzados45[clave54]
		libre54 := len(alcanzados54) > 0
		toca54 := false
		for _, c54 := range alcanzados54 {
			if residTabla54[c54] {
				toca54 = true
			}
			if !excluidos54[c54] {
				libre54 = false
			}
		}
		p54 := pasosPorBloque40[clave54]
		if libre54 {
			liberados54++
			pasosLiberados54 += p54
		}
		if toca54 {
			tocanTabla54++
			if libre54 {
				liberadosQueTocan54++
			} else {
				noLiberadosQueTocan54++
				pasosNoLiberadosQueTocan54 += p54
			}
		}
	}
	// Cola tras los 81 (A55): restantes = no liberados en A54. Cada
	// restante se clasifica por TODOS los grupos residuales que pisa
	// fuera de los 81 excluidos (regla general, sin casos especiales por
	// familia; doble conteo declarado como en A53). Top por pasos con
	// suma del top-10 y resto agregado contra el total de la cola.
	restantes55 := []recompilador.ClaveBloque{}
	gruposResiduales55 := map[recompilador.ClaveBloque][]string{}
	bloquesPorGrupo55 := map[string]int{}
	pasosPorGrupo55 := map[string]int{}
	restantesMultigrupo55 := 0
	totalPasosRestantes55 := 0
	for _, clave55 := range restantes53 {
		alcanzados55 := conjuntosAlcanzados45[clave55]
		libre55 := len(alcanzados55) > 0
		for _, c55 := range alcanzados55 {
			if !excluidos54[c55] {
				libre55 = false
				break
			}
		}
		if libre55 {
			continue
		}
		restantes55 = append(restantes55, clave55)
		totalPasosRestantes55 += pasosPorBloque40[clave55]
		gruposSet55 := map[string]bool{}
		for _, c55 := range alcanzados55 {
			if !excluidos54[c55] {
				gruposSet55[grupoPorBloque38[c55]] = true
			}
		}
		gruposLista55 := make([]string, 0, len(gruposSet55))
		for g55 := range gruposSet55 {
			gruposLista55 = append(gruposLista55, g55)
			bloquesPorGrupo55[g55]++
			pasosPorGrupo55[g55] += pasosPorBloque40[clave55]
		}
		sort.Strings(gruposLista55)
		gruposResiduales55[clave55] = gruposLista55
		if len(gruposLista55) >= 2 {
			restantesMultigrupo55++
		}
	}
	grupos55 := make([]string, 0, len(bloquesPorGrupo55))
	for g55 := range bloquesPorGrupo55 {
		grupos55 = append(grupos55, g55)
	}
	sort.Slice(grupos55, func(i, j int) bool {
		if pasosPorGrupo55[grupos55[i]] != pasosPorGrupo55[grupos55[j]] {
			return pasosPorGrupo55[grupos55[i]] > pasosPorGrupo55[grupos55[j]]
		}
		return grupos55[i] < grupos55[j]
	})
	partesGrupos55 := []string{}
	for _, g55 := range grupos55 {
		partesGrupos55 = append(partesGrupos55, fmt.Sprintf("%s|bloques=%d|pasos=%d", g55, bloquesPorGrupo55[g55], pasosPorGrupo55[g55]))
	}
	restantesOrdenados55 := ordenarPorPasos41(restantes55)
	sumaTopRestantes55 := sumTop(restantesOrdenados55, 10)
	partesTopRestantes55 := []string{}
	for _, clave55 := range restantesOrdenados55[:min(10, len(restantesOrdenados55))] {
		partesTopRestantes55 = append(partesTopRestantes55, fmt.Sprintf("%s:%d:familiasResiduales[%s]", clave55.String(), pasosPorBloque40[clave55], strings.Join(gruposResiduales55[clave55], "+")))
	}
	// Sensibilidad extender+mul residuales (A56): conjunto exacto =
	// no-emisibles extender/mul del censo fuera de los 81 excluidos. Se
	// excluye además y se recalcula por subconjunto sobre los restantes
	// de A55 (cada bloque cuenta una vez; sin restar filas de A55).
	// Solape: restantes que tocan extender/mul residual y además otra
	// familia residual (no se liberan).
	residExtMul56 := map[recompilador.ClaveBloque]bool{}
	for c56 := range noEmisibles38 {
		g56 := grupoPorBloque38[c56]
		if !excluidos54[c56] && (strings.Contains(g56, "operación extender") || strings.Contains(g56, "operación mul ")) {
			residExtMul56[c56] = true
		}
	}
	excluidos56 := map[recompilador.ClaveBloque]bool{}
	for c56 := range excluidos54 {
		excluidos56[c56] = true
	}
	for c56 := range residExtMul56 {
		excluidos56[c56] = true
	}
	liberados56, pasosLiberados56 := 0, 0
	tocanExtMul56, liberadosQueTocan56, noLiberadosQueTocan56 := 0, 0, 0
	pasosNoLiberadosQueTocan56 := 0
	for _, clave56 := range restantes55 {
		alcanzados56 := conjuntosAlcanzados45[clave56]
		libre56 := len(alcanzados56) > 0
		toca56 := false
		for _, c56 := range alcanzados56 {
			if residExtMul56[c56] {
				toca56 = true
			}
			if !excluidos56[c56] {
				libre56 = false
			}
		}
		p56 := pasosPorBloque40[clave56]
		if libre56 {
			liberados56++
			pasosLiberados56 += p56
		}
		if toca56 {
			tocanExtMul56++
			if libre56 {
				liberadosQueTocan56++
			} else {
				noLiberadosQueTocan56++
				pasosNoLiberadosQueTocan56 += p56
			}
		}
	}
	// Sensibilidad registro residual (A57): conjunto exacto = no-emisibles
	// registro fuera del banco fuera de los 99 excluidos en A56. Se excluye
	// además y se recalcula por subconjunto sobre los restantes tras A56
	// (cada bloque una vez). Se computa también el total acumulado sobre
	// los 775 contaminados de A40 con el conjunto excluido total, y el
	// detalle de cualquier no liberado (grupos fuera del total alcanzados).
	residReg57 := map[recompilador.ClaveBloque]bool{}
	for c57 := range noEmisibles38 {
		if !excluidos56[c57] && strings.Contains(grupoPorBloque38[c57], "registro fuera del banco") {
			residReg57[c57] = true
		}
	}
	excluidos57 := map[recompilador.ClaveBloque]bool{}
	for c57 := range excluidos56 {
		excluidos57[c57] = true
	}
	for c57 := range residReg57 {
		excluidos57[c57] = true
	}
	restantesTras99_57 := []recompilador.ClaveBloque{}
	for _, clave57 := range restantes55 {
		libre56_57 := len(conjuntosAlcanzados45[clave57]) > 0
		for _, c57 := range conjuntosAlcanzados45[clave57] {
			if !excluidos56[c57] {
				libre56_57 = false
				break
			}
		}
		if !libre56_57 {
			restantesTras99_57 = append(restantesTras99_57, clave57)
		}
	}
	liberados57, pasosLiberados57 := 0, 0
	noLiberados57, pasosNoLiberados57 := 0, 0
	gruposFuera57 := map[string]bool{}
	for _, clave57 := range restantesTras99_57 {
		libre57 := len(conjuntosAlcanzados45[clave57]) > 0
		for _, c57 := range conjuntosAlcanzados45[clave57] {
			if !excluidos57[c57] {
				libre57 = false
				gruposFuera57[grupoPorBloque38[c57]] = true
			}
		}
		if libre57 {
			liberados57++
			pasosLiberados57 += pasosPorBloque40[clave57]
		} else {
			noLiberados57++
			pasosNoLiberados57 += pasosPorBloque40[clave57]
		}
	}
	liberadosTotales57, pasosTotales57 := 0, 0
	for _, clave57 := range contaminadosLista40 {
		libre57 := len(conjuntosAlcanzados45[clave57]) > 0
		for _, c57 := range conjuntosAlcanzados45[clave57] {
			if !excluidos57[c57] {
				libre57 = false
				break
			}
		}
		if libre57 {
			liberadosTotales57++
			pasosTotales57 += pasosPorBloque40[clave57]
		}
	}
	// Cadena consolidada (A58): en una sola pasada se recomputa, para
	// cada conjunto-etapa ya derivado en A46/A49/A51/A52/A54/A56/A57 (sin
	// listas nuevas), el acumulado sobre los 775 contaminados de A40 por
	// subconjunto contra ESE conjunto (no por resta de la etapa anterior).
	// Se verifican monotonía de conjuntos (⊆ entre etapas), monotonía de
	// acumulados, incrementos como diferencias de acumulados computados
	// aquí y cierre en 775/6414123 (por construcción al excluir el censo
	// completo de 103 en la última etapa).
	etapas58 := []struct {
		nombre string
		set    map[recompilador.ClaveBloque]bool
	}{
		{"13", union46},
		{"21", union2149},
		{"30", excluidos51},
		{"75", excluidos52},
		{"81", excluidos54},
		{"99", excluidos56},
		{"103", excluidos57},
	}
	monotonosConjuntos58 := true
	for i58 := 1; i58 < len(etapas58); i58++ {
		for c58 := range etapas58[i58-1].set {
			if !etapas58[i58].set[c58] {
				monotonosConjuntos58 = false
			}
		}
	}
	partesEtapas58 := []string{}
	prevLib58, prevPasos58 := 0, 0
	monotonosAcumulados58 := true
	for _, etapa58 := range etapas58 {
		lib58, pasos58 := 0, 0
		for _, clave58 := range contaminadosLista40 {
			alcanzados58 := conjuntosAlcanzados45[clave58]
			if len(alcanzados58) == 0 {
				continue
			}
			libre58 := true
			for _, c58 := range alcanzados58 {
				if !etapa58.set[c58] {
					libre58 = false
					break
				}
			}
			if libre58 {
				lib58++
				pasos58 += pasosPorBloque40[clave58]
			}
		}
		if lib58 < prevLib58 || pasos58 < prevPasos58 {
			monotonosAcumulados58 = false
		}
		partesEtapas58 = append(partesEtapas58, fmt.Sprintf("%s:%d/%d:+%d/%d", etapa58.nombre, lib58, pasos58, lib58-prevLib58, pasos58-prevPasos58))
		prevLib58, prevPasos58 = lib58, pasos58
	}
	cierre58 := prevLib58 == contaminados40 && prevPasos58 == pasosContaminados40
	// Inventario por bloque de no-emisibles (A59): los 103 del censo con
	// PC/clave, grupo (taxonomía vigente del censo, un grupo por bloque por
	// construcción en grupoPorBloque38) y pasos propios (pasosPorBloque40).
	// Orden: pasos propios descendente, desempate Dir ascendente y Thumb
	// (false<true). Se declara la suma y se reconcilia por grupos contra
	// el censo agregado de A39 (mismos conteos, sin duplicados).
	lista59 := make([]recompilador.ClaveBloque, 0, len(noEmisibles38))
	for clave59 := range noEmisibles38 {
		lista59 = append(lista59, clave59)
	}
	sort.Slice(lista59, func(i, j int) bool {
		if pasosPorBloque40[lista59[i]] != pasosPorBloque40[lista59[j]] {
			return pasosPorBloque40[lista59[i]] > pasosPorBloque40[lista59[j]]
		}
		if lista59[i].Dir != lista59[j].Dir {
			return lista59[i].Dir < lista59[j].Dir
		}
		return !lista59[i].Thumb && lista59[j].Thumb
	})
	suma59 := 0
	conteoGrupos59 := map[string]int{}
	vistos59 := map[recompilador.ClaveBloque]bool{}
	duplicados59 := 0
	for _, clave59 := range lista59 {
		suma59 += pasosPorBloque40[clave59]
		conteoGrupos59[grupoPorBloque38[clave59]]++
		if vistos59[clave59] {
			duplicados59++
		}
		vistos59[clave59] = true
	}
	conteosCoinciden59 := len(conteoGrupos59) == len(gruposCausa38)
	grupos59 := make([]string, 0, len(conteoGrupos59))
	for g59 := range conteoGrupos59 {
		grupos59 = append(grupos59, g59)
		if conteoGrupos59[g59] != gruposCausa38[g59] {
			conteosCoinciden59 = false
		}
	}
	sort.Strings(grupos59)
	partesGrupos59 := []string{}
	for _, g59 := range grupos59 {
		partesGrupos59 = append(partesGrupos59, fmt.Sprintf("%s=%d", g59, conteoGrupos59[g59]))
	}
	// Desglose de pasos por grupo (A60): agregación sobre el inventario
	// ya emitido en A59 (misma lista, misma taxonomía, misma magnitud
	// pasosPorBloque40): nº de bloques y suma de pasos propios por grupo,
	// con la suma de grupos reconciliada contra el total del inventario.
	pasosPorGrupo60 := map[string]int{}
	for _, clave60 := range lista59 {
		pasosPorGrupo60[grupoPorBloque38[clave60]] += pasosPorBloque40[clave60]
	}
	grupos60 := make([]string, 0, len(pasosPorGrupo60))
	for g60 := range pasosPorGrupo60 {
		grupos60 = append(grupos60, g60)
	}
	sort.Slice(grupos60, func(i, j int) bool {
		if pasosPorGrupo60[grupos60[i]] != pasosPorGrupo60[grupos60[j]] {
			return pasosPorGrupo60[grupos60[i]] > pasosPorGrupo60[grupos60[j]]
		}
		return grupos60[i] < grupos60[j]
	})
	sumaGrupos60 := 0
	partesGrupos60 := []string{}
	for _, g60 := range grupos60 {
		sumaGrupos60 += pasosPorGrupo60[g60]
		partesGrupos60 = append(partesGrupos60, fmt.Sprintf("%s|bloques=%d|pasos=%d", g60, conteoGrupos59[g60], pasosPorGrupo60[g60]))
	}
	// Curva de cobertura top-n (A61): prefijos del inventario ordenado de
	// A59 (mismo orden/desempate y magnitud), denominador computado en
	// esta pasada sumando el inventario (no pegado de A59). Cada punto
	// suma su prefijo ordenado; el último debe cerrar en el total.
	denominador61 := 0
	for _, clave61 := range lista59 {
		denominador61 += pasosPorBloque40[clave61]
	}
	puntos61 := []int{1, 2, 3, 5, 10, 20, 50, 103}
	partes61 := []string{}
	{
		idx61 := 0
		acum61 := 0
		for i61, clave61 := range lista59 {
			acum61 += pasosPorBloque40[clave61]
			if idx61 < len(puntos61) && i61+1 == puntos61[idx61] {
				pct61 := 0.0
				if denominador61 > 0 {
					pct61 = float64(acum61) * 100 / float64(denominador61)
				}
				partes61 = append(partes61, fmt.Sprintf("%d:%d/%.2f%%", puntos61[idx61], acum61, pct61))
				idx61++
			}
		}
		// Universo menor que 103 (corrida corta): los puntos >len no se emiten.
	}
	cierre61 := denominador61 == suma59 && suma59 == pasosNoEmisibles38
	// Concentración intra-grupo (A62): por grupo del inventario ordenado
	// de A59 (mismo orden dentro de cada grupo), top-1 (clave/pasos/% sobre
	// el total del grupo computado en esta pasada) y top-2 acumulado.
	// Grupo de 1 bloque: top-1=top-2=el único bloque al 100 % (declarado,
	// sin inventar un segundo). Totales por grupo reconciliados contra el
	// desglose de A60 de esta misma pasada (pasosPorGrupo60).
	denominador62 := map[string]int{}
	for _, clave62 := range lista59 {
		denominador62[grupoPorBloque38[clave62]] += pasosPorBloque40[clave62]
	}
	coinciden62 := true
	for g62, p62 := range denominador62 {
		if pasosPorGrupo60[g62] != p62 {
			coinciden62 = false
		}
	}
	partes62 := []string{}
	grupos62 := make([]string, 0, len(denominador62))
	for g62 := range denominador62 {
		grupos62 = append(grupos62, g62)
	}
	sort.Slice(grupos62, func(i, j int) bool {
		if denominador62[grupos62[i]] != denominador62[grupos62[j]] {
			return denominador62[grupos62[i]] > denominador62[grupos62[j]]
		}
		return grupos62[i] < grupos62[j]
	})
	for _, g62 := range grupos62 {
		// Miembros del grupo en el orden del inventario (pasos desc).
		top1Clave62 := recompilador.ClaveBloque{}
		top1Pasos62, top2Acum62 := 0, 0
		vistos62 := 0
		for _, clave62 := range lista59 {
			if grupoPorBloque38[clave62] != g62 {
				continue
			}
			if vistos62 == 0 {
				top1Clave62 = clave62
				top1Pasos62 = pasosPorBloque40[clave62]
			}
			if vistos62 < 2 {
				top2Acum62 += pasosPorBloque40[clave62]
			}
			vistos62++
		}
		pctTop1_62, pctTop2_62 := 0.0, 0.0
		if denominador62[g62] > 0 {
			pctTop1_62 = float64(top1Pasos62) * 100 / float64(denominador62[g62])
			pctTop2_62 = float64(top2Acum62) * 100 / float64(denominador62[g62])
		}
		unico62 := ""
		if vistos62 == 1 {
			unico62 = "|unico=true(top2=top1)"
		}
		partes62 = append(partes62, fmt.Sprintf("%s|bloques=%d|total=%d|top1=%s:%d/%.2f%%|top2Acum=%d/%.2f%%%s", g62, vistos62, denominador62[g62], top1Clave62.String(), top1Pasos62, pctTop1_62, top2Acum62, pctTop2_62, unico62))
	}
	// Cola tras el top-2 por grupo (A63): sobre el mismo inventario
	// ordenado de A59, por grupo cola = total − top2Acumulado (pasos y %),
	// con nº de bloques en la cola = max(0, n−2). Grupos de ≤2 bloques:
	// cola 0 por construcción (sin inventar bloques); si top2Acum==total
	// con n>2, la cola en pasos es 0 con sus bloques restantes declarados.
	// Totales/top1/top2 reconciliados contra A60/A62 de esta misma pasada.
	type colaGrupo63 struct {
		grupo       string
		bloques     int
		total       int
		top1Clave   recompilador.ClaveBloque
		top1Pasos   int
		top2Acum    int
		colaPasos   int
		colaBloques int
	}
	colas63 := []colaGrupo63{}
	for _, g63 := range grupos62 {
		cg63 := colaGrupo63{grupo: g63, total: denominador62[g63]}
		vistos63 := 0
		for _, clave63 := range lista59 {
			if grupoPorBloque38[clave63] != g63 {
				continue
			}
			if vistos63 == 0 {
				cg63.top1Clave = clave63
				cg63.top1Pasos = pasosPorBloque40[clave63]
			}
			if vistos63 < 2 {
				cg63.top2Acum += pasosPorBloque40[clave63]
			}
			vistos63++
		}
		cg63.bloques = vistos63
		cg63.colaPasos = cg63.total - cg63.top2Acum
		if vistos63 > 2 {
			cg63.colaBloques = vistos63 - 2
		}
		colas63 = append(colas63, cg63)
	}
	sort.Slice(colas63, func(i, j int) bool {
		if colas63[i].colaPasos != colas63[j].colaPasos {
			return colas63[i].colaPasos > colas63[j].colaPasos
		}
		return colas63[i].grupo < colas63[j].grupo
	})
	sumaColas63 := 0
	sumaTop2_63 := 0
	partes63 := []string{}
	for _, cg63 := range colas63 {
		sumaColas63 += cg63.colaPasos
		sumaTop2_63 += cg63.top2Acum
		pctCola63 := 0.0
		if cg63.total > 0 {
			pctCola63 = float64(cg63.colaPasos) * 100 / float64(cg63.total)
		}
		partes63 = append(partes63, fmt.Sprintf("%s|bloques=%d|total=%d|top1=%s:%d|top2Acum=%d|colaPasos=%d|colaPct=%.2f%%|colaBloques=%d", cg63.grupo, cg63.bloques, cg63.total, cg63.top1Clave.String(), cg63.top1Pasos, cg63.top2Acum, cg63.colaPasos, pctCola63, cg63.colaBloques))
	}
	// Desagregado por modo (A64): campo Thumb de la misma ClaveBloque que
	// porta el inventario de A59 (bool: dos categorías exhaustivas ARM/
	// Thumb, sin modo desconocido posible por construcción). Cruce
	// modo×grupo agregado sobre las mismas líneas emitidas, reconciliado
	// contra el desglose por grupo de A60 de esta misma pasada.
	type modo64 struct {
		nombre  string
		thumb   bool
		bloques int
		pasos   int
	}
	modos64 := []modo64{{nombre: "arm", thumb: false}, {nombre: "thumb", thumb: true}}
	cruce64 := map[bool]map[string]int{false: {}, true: {}}
	crucePasos64 := map[bool]map[string]int{false: {}, true: {}}
	for _, clave64 := range lista59 {
		g64 := grupoPorBloque38[clave64]
		cruce64[clave64.Thumb][g64]++
		crucePasos64[clave64.Thumb][g64] += pasosPorBloque40[clave64]
		for i64 := range modos64 {
			if modos64[i64].thumb == clave64.Thumb {
				modos64[i64].bloques++
				modos64[i64].pasos += pasosPorBloque40[clave64]
			}
		}
	}
	sort.Slice(modos64, func(i, j int) bool {
		if modos64[i].pasos != modos64[j].pasos {
			return modos64[i].pasos > modos64[j].pasos
		}
		return modos64[i].nombre < modos64[j].nombre
	})
	sumaModosBloques64, sumaModosPasos64 := 0, 0
	partesModos64 := []string{}
	for _, m64 := range modos64 {
		sumaModosBloques64 += m64.bloques
		sumaModosPasos64 += m64.pasos
		pct64 := 0.0
		if suma59 > 0 {
			pct64 = float64(m64.pasos) * 100 / float64(suma59)
		}
		partesModos64 = append(partesModos64, fmt.Sprintf("%s|bloques=%d|pasos=%d|pct=%.2f%%", m64.nombre, m64.bloques, m64.pasos, pct64))
	}
	partesCruce64 := []string{}
	cruceCoincide64 := true
	for _, thumb64 := range []bool{false, true} {
		gruposCruce64 := make([]string, 0, len(cruce64[thumb64]))
		for g64 := range cruce64[thumb64] {
			gruposCruce64 = append(gruposCruce64, g64)
		}
		sort.Slice(gruposCruce64, func(i, j int) bool {
			if crucePasos64[thumb64][gruposCruce64[i]] != crucePasos64[thumb64][gruposCruce64[j]] {
				return crucePasos64[thumb64][gruposCruce64[i]] > crucePasos64[thumb64][gruposCruce64[j]]
			}
			return gruposCruce64[i] < gruposCruce64[j]
		})
		nombreModo64 := "arm"
		if thumb64 {
			nombreModo64 = "thumb"
		}
		for _, g64 := range gruposCruce64 {
			partesCruce64 = append(partesCruce64, fmt.Sprintf("%s:%s|bloques=%d|pasos=%d", nombreModo64, g64, cruce64[thumb64][g64], crucePasos64[thumb64][g64]))
		}
	}
	for g64, p64 := range pasosPorGrupo60 {
		if crucePasos64[false][g64]+crucePasos64[true][g64] != p64 {
			cruceCoincide64 = false
		}
	}
	// Conteo cero/>0 por grupo (A65): predicado exacto pasosPropios==0 sobre
	// el mismo inventario de A59; partición exhaustiva por bloque (cada
	// bloque es cero o positivo). Los pasos de los positivos por grupo suman
	// el total del grupo de A60 (los ceros aportan 0 por construcción).
	ceros65 := map[string]int{}
	positivos65 := map[string]int{}
	pasosPositivos65 := map[string]int{}
	for _, clave65 := range lista59 {
		g65 := grupoPorBloque38[clave65]
		if pasosPorBloque40[clave65] == 0 {
			ceros65[g65]++
		} else {
			positivos65[g65]++
			pasosPositivos65[g65] += pasosPorBloque40[clave65]
		}
	}
	totalCeros65, totalPositivos65, sumaPasosPositivos65 := 0, 0, 0
	partes65 := []string{}
	coincide65 := true
	for _, g65 := range grupos60 {
		totalCeros65 += ceros65[g65]
		totalPositivos65 += positivos65[g65]
		sumaPasosPositivos65 += pasosPositivos65[g65]
		if ceros65[g65]+positivos65[g65] != conteoGrupos59[g65] || pasosPositivos65[g65] != pasosPorGrupo60[g65] {
			coincide65 = false
		}
		partes65 = append(partes65, fmt.Sprintf("%s|ceros=%d|positivos=%d|pasosPositivos=%d", g65, ceros65[g65], positivos65[g65], pasosPositivos65[g65]))
	}
	// Lista de claves con 0 pasos propios por grupo (A66): filtrando el
	// inventario de A59 (mismo orden: pasos desc, Dir asc, Thumb false<true;
	// entre ceros el orden visible es Dir asc) por predicado pasos==0.
	// Conteos por grupo reconciliados contra A65 de esta misma pasada.
	listasCeros66 := map[string][]string{}
	claves66 := map[recompilador.ClaveBloque]bool{}
	for _, clave66 := range lista59 {
		if pasosPorBloque40[clave66] == 0 {
			g66 := grupoPorBloque38[clave66]
			listasCeros66[g66] = append(listasCeros66[g66], clave66.String())
			claves66[clave66] = true
		}
	}
	coincide66 := true
	for _, g66 := range grupos60 {
		if len(listasCeros66[g66]) != ceros65[g66] {
			coincide66 = false
		}
	}
	// Rangos de magnitud entre positivos (A67): partición exhaustiva por
	// construcción del predicado de rango sobre el mismo inventario de
	// A59 —cada bloque con pasos>0 cae en exactamente un rango—. La suma
	// de rangos se reconcilia contra los totales de positivos de A65 de
	// esta misma pasada (los ceros aportan 0 al total por construcción).
	rangos67 := []string{"1", "2-10", "11-100", "101-1000", ">1000"}
	conteos67 := make([]int, len(rangos67))
	pasosRangos67 := make([]int, len(rangos67))
	for _, clave67 := range lista59 {
		p67 := pasosPorBloque40[clave67]
		if p67 == 0 {
			continue
		}
		idx67 := 4
		switch {
		case p67 == 1:
			idx67 = 0
		case p67 <= 10:
			idx67 = 1
		case p67 <= 100:
			idx67 = 2
		case p67 <= 1000:
			idx67 = 3
		}
		conteos67[idx67]++
		pasosRangos67[idx67] += p67
	}
	sumaBloques67, sumaPasos67 := 0, 0
	partes67 := []string{}
	for i67, nombre67 := range rangos67 {
		sumaBloques67 += conteos67[i67]
		sumaPasos67 += pasosRangos67[i67]
		partes67 = append(partes67, fmt.Sprintf("%s|bloques=%d|pasos=%d", nombre67, conteos67[i67], pasosRangos67[i67]))
	}
	// Matriz rango×grupo (A68): conteos por celda como evidencia primaria y
	// pasos por celda como evidencia adicional separada (no se mezclan
	// magnitudes). Mismos predicados de rango exactos de A67 sobre el mismo
	// inventario; márgenes reconciliados contra A67 (por rango) y A65 (por
	// grupo de positivos) de esta misma pasada. Bordes 100/101/1000/1001:
	// se cuenta cualquier positivo exactamente en esos valores.
	conteosMatriz68 := map[string][]int{}
	pasosMatriz68 := map[string][]int{}
	// Inicialización previa para TODO grupos60 (condición del crítico A68):
	// sin esto, un grupo todo-ceros en una traza futura dejaría su fila nil
	// y el indexado posterior paniquea. Los conteos de esta traza no cambian.
	for _, g68ini := range grupos60 {
		conteosMatriz68[g68ini] = make([]int, len(rangos67))
		pasosMatriz68[g68ini] = make([]int, len(rangos67))
	}
	bordes68 := 0
	for _, clave68 := range lista59 {
		p68 := pasosPorBloque40[clave68]
		if p68 == 0 {
			continue
		}
		if p68 == 100 || p68 == 101 || p68 == 1000 || p68 == 1001 {
			bordes68++
		}
		g68 := grupoPorBloque38[clave68]
		if conteosMatriz68[g68] == nil {
			conteosMatriz68[g68] = make([]int, len(rangos67))
			pasosMatriz68[g68] = make([]int, len(rangos67))
		}
		idx68 := 4
		switch {
		case p68 == 1:
			idx68 = 0
		case p68 <= 10:
			idx68 = 1
		case p68 <= 100:
			idx68 = 2
		case p68 <= 1000:
			idx68 = 3
		}
		conteosMatriz68[g68][idx68]++
		pasosMatriz68[g68][idx68] += p68
	}
	partesConteos68 := []string{}
	partesPasos68 := []string{}
	margenes68 := make([]int, len(rangos67))
	coincideGrupos68 := true
	sumaPasosMatriz68 := 0
	for _, g68 := range grupos60 {
		filaC68 := []string{}
		filaP68 := []string{}
		positivosG68 := 0
		for i68 := range rangos67 {
			filaC68 = append(filaC68, fmt.Sprintf("%s=%d", rangos67[i68], conteosMatriz68[g68][i68]))
			filaP68 = append(filaP68, fmt.Sprintf("%s=%d", rangos67[i68], pasosMatriz68[g68][i68]))
			margenes68[i68] += conteosMatriz68[g68][i68]
			positivosG68 += conteosMatriz68[g68][i68]
			sumaPasosMatriz68 += pasosMatriz68[g68][i68]
		}
		if positivosG68 != positivos65[g68] {
			coincideGrupos68 = false
		}
		partesConteos68 = append(partesConteos68, fmt.Sprintf("%s|%s|positivos=%d", g68, strings.Join(filaC68, ","), positivosG68))
		partesPasos68 = append(partesPasos68, fmt.Sprintf("%s|%s", g68, strings.Join(filaP68, ",")))
	}
	coincideRangos68 := true
	for i68 := range rangos67 {
		if margenes68[i68] != conteos67[i68] {
			coincideRangos68 = false
		}
	}
	// Fan-in de bloques cero (A69): para cada bloque con pasosPropios==0 del
	// inventario de A59 (misma selección que A66, sin hardcodear claves), se
	// cuenta sobre los 775 contaminados de A40 usando los conjuntos ya
	// alcanzados por el BFS de A40/A45 (conjuntosAlcanzados45): cuántos
	// contaminados lo alcanzan y suma de sus pasos propios. Un contaminado
	// que alcanza dos bloques cero cuenta en ambos fan-ins (doble conteo
	// declarado: las sumas de fan-ins no son 775 ni 6414123).
	type fanIn69 struct {
		n     int
		pasos int
	}
	fanIns69 := map[recompilador.ClaveBloque]*fanIn69{}
	cerosOrdenados69 := []recompilador.ClaveBloque{}
	for _, g69 := range grupos60 {
		for _, clave69 := range lista59 {
			if grupoPorBloque38[clave69] == g69 && pasosPorBloque40[clave69] == 0 {
				cerosOrdenados69 = append(cerosOrdenados69, clave69)
				fanIns69[clave69] = &fanIn69{}
			}
		}
	}
	for _, clave69 := range contaminadosLista40 {
		for _, alc69 := range conjuntosAlcanzados45[clave69] {
			if f69, ok69 := fanIns69[alc69]; ok69 {
				f69.n++
				f69.pasos += pasosPorBloque40[clave69]
			}
		}
	}
	sumaFanIns69, sumaPasosFanIns69 := 0, 0
	for _, f69 := range fanIns69 {
		sumaFanIns69 += f69.n
		sumaPasosFanIns69 += f69.pasos
	}
	// Histograma por multiplicidad de ceros (A70): para cada contaminado de
	// A40, k = nº de bloques cero (predicado pasosPropios==0) en su conjunto
	// alcanzado de A40/A45; cubeta k con su conteo y suma de pasos propios.
	// Reconciliación cruzada en esta pasada: Σk·n(k) == suma de fan-ins de A69.
	hist70 := map[int]int{}
	pasosHist70 := map[int]int{}
	for _, clave70 := range contaminadosLista40 {
		k70 := 0
		for _, alc70 := range conjuntosAlcanzados45[clave70] {
			if pasosPorBloque40[alc70] == 0 {
				k70++
			}
		}
		hist70[k70]++
		pasosHist70[k70] += pasosPorBloque40[clave70]
	}
	ks70 := make([]int, 0, len(hist70))
	sumaMult70, sumaPasosHist70 := 0, 0
	for k70 := range hist70 {
		ks70 = append(ks70, k70)
		sumaMult70 += k70 * hist70[k70]
		sumaPasosHist70 += pasosHist70[k70]
	}
	sort.Ints(ks70)
	partes70 := []string{}
	for _, k70 := range ks70 {
		partes70 = append(partes70, fmt.Sprintf("k=%d|contaminados=%d|pasos=%d", k70, hist70[k70], pasosHist70[k70]))
	}
	// Curva de concentración por pasosFanIn (A71): los bloques cero de A69
	// ordenados por pasosFanIn descendente (desempate Dir ascendente, Thumb
	// false<true) y cobertura acumulada top-n por prefijos; denominador =
	// suma de los fan-ins computada en esta pasada (con doble conteo de
	// A69: no es un subconjunto de pasos contaminados disjuntos).
	denominador71 := 0
	orden71 := append([]recompilador.ClaveBloque(nil), cerosOrdenados69...)
	for _, clave71 := range orden71 {
		denominador71 += fanIns69[clave71].pasos
	}
	sort.Slice(orden71, func(i, j int) bool {
		if fanIns69[orden71[i]].pasos != fanIns69[orden71[j]].pasos {
			return fanIns69[orden71[i]].pasos > fanIns69[orden71[j]].pasos
		}
		if orden71[i].Dir != orden71[j].Dir {
			return orden71[i].Dir < orden71[j].Dir
		}
		return !orden71[i].Thumb && orden71[j].Thumb
	})
	puntos71 := []int{1, 2, 3, 5, 10, 25, 34}
	partes71 := []string{}
	{
		idx71 := 0
		acum71 := 0
		for i71, clave71 := range orden71 {
			acum71 += fanIns69[clave71].pasos
			if idx71 < len(puntos71) && i71+1 == puntos71[idx71] {
				pct71 := 0.0
				if denominador71 > 0 {
					pct71 = float64(acum71) * 100 / float64(denominador71)
				}
				partes71 = append(partes71, fmt.Sprintf("%d:%d/%.2f%%", puntos71[idx71], acum71, pct71))
				idx71++
			}
		}
	}
	cierre71 := denominador71 == sumaPasosFanIns69 && len(orden71) == len(cerosOrdenados69)
	// Agregado por grupo de los fan-ins cero (A72): sobre los mismos fan-ins
	// de A69 computados en esta pasada, por grupo (orden de A60): nº de
	// bloques cero, cuántos de ellos con fanIn==0, suma de fan-ins y suma de
	// pasosFanIn. Doble conteo declarado como en A69 (un contaminado que
	// alcanza dos ceros —también del mismo grupo— cuenta dos veces).
	cerosGrupo72 := map[string]int{}
	fanInCero72 := map[string]int{}
	sumaFanInsGrupo72 := map[string]int{}
	sumaPasosFanInsGrupo72 := map[string]int{}
	for _, clave72 := range cerosOrdenados69 {
		g72 := grupoPorBloque38[clave72]
		cerosGrupo72[g72]++
		if fanIns69[clave72].n == 0 {
			fanInCero72[g72]++
		}
		sumaFanInsGrupo72[g72] += fanIns69[clave72].n
		sumaPasosFanInsGrupo72[g72] += fanIns69[clave72].pasos
	}
	sumaBloques72, sumaFanIns72, sumaPasos72 := 0, 0, 0
	partes72 := []string{}
	for _, g72 := range grupos60 {
		sumaBloques72 += cerosGrupo72[g72]
		sumaFanIns72 += sumaFanInsGrupo72[g72]
		sumaPasos72 += sumaPasosFanInsGrupo72[g72]
		partes72 = append(partes72, fmt.Sprintf("%s|ceros=%d|fanInCero=%d|sumaFanIns=%d|sumaPasosFanIn=%d", g72, cerosGrupo72[g72], fanInCero72[g72], sumaFanInsGrupo72[g72], sumaPasosFanInsGrupo72[g72]))
	}
	// Co-ocurrencia entre pares de bloques cero (A73): para cada par no
	// ordenado de ceros distintos (de cerosOrdenados69, sin hardcodear),
	// contaminados cuyo conjunto alcanzado de A40/A45 contiene ambos y suma
	// de sus pasos propios. Σ sobre pares == Σ C(k,2)·n(k) del histograma
	// de A70 de esta misma pasada (reconciliación cruzada, no entre pasadas).
	type par73 struct {
		a, b  recompilador.ClaveBloque
		n     int
		pasos int
	}
	pares73Mapa := map[par73]*par73{}
	indiceCero73 := map[recompilador.ClaveBloque]int{}
	for i73, clave73 := range cerosOrdenados69 {
		indiceCero73[clave73] = i73
	}
	for _, clave73 := range contaminadosLista40 {
		cerosAlcanzados73 := []recompilador.ClaveBloque{}
		for _, alc73 := range conjuntosAlcanzados45[clave73] {
			if _, esCero73 := indiceCero73[alc73]; esCero73 {
				cerosAlcanzados73 = append(cerosAlcanzados73, alc73)
			}
		}
		sort.Slice(cerosAlcanzados73, func(i, j int) bool {
			return indiceCero73[cerosAlcanzados73[i]] < indiceCero73[cerosAlcanzados73[j]]
		})
		for i73 := 0; i73 < len(cerosAlcanzados73); i73++ {
			for j73 := i73 + 1; j73 < len(cerosAlcanzados73); j73++ {
				par73clave := par73{a: cerosAlcanzados73[i73], b: cerosAlcanzados73[j73]}
				entrada73, ok73 := pares73Mapa[par73clave]
				if !ok73 {
					nueva73 := par73clave
					entrada73 = &nueva73
					pares73Mapa[par73clave] = entrada73
				}
				entrada73.n++
				entrada73.pasos += pasosPorBloque40[clave73]
			}
		}
	}
	pares73 := make([]par73, 0, len(pares73Mapa))
	sumaPares73 := 0
	for _, entrada73 := range pares73Mapa {
		pares73 = append(pares73, *entrada73)
		sumaPares73 += entrada73.n
	}
	sort.Slice(pares73, func(i, j int) bool {
		if pares73[i].n != pares73[j].n {
			return pares73[i].n > pares73[j].n
		}
		if pares73[i].pasos != pares73[j].pasos {
			return pares73[i].pasos > pares73[j].pasos
		}
		if pares73[i].a.String() != pares73[j].a.String() {
			return pares73[i].a.String() < pares73[j].a.String()
		}
		return pares73[i].b.String() < pares73[j].b.String()
	})
	sumaCk73 := 0
	for k73, n73 := range hist70 {
		sumaCk73 += (k73 * (k73 - 1) / 2) * n73
	}
	posibles73 := len(cerosOrdenados69) * (len(cerosOrdenados69) - 1) / 2
	partes73 := []string{}
	for _, entrada73 := range pares73[:min(10, len(pares73))] {
		partes73 = append(partes73, fmt.Sprintf("%s(%s)+%s(%s)|contaminados=%d|pasos=%d", entrada73.a.String(), grupoPorBloque38[entrada73.a], entrada73.b.String(), grupoPorBloque38[entrada73.b], entrada73.n, entrada73.pasos))
	}
	// Pares por combinación de grupos (A74): se enumeran los pares de A73 de
	// esta pasada y se clasifican por el par de grupos de sus miembros
	// (mismo grupo X+X o pareja X+Y, orden de grupos60). Posibles por
	// combinación desde los ceros por grupo de esta pasada (ceros65):
	// C(nX,2) si X=Y, nX·nY si X≠Y. Conteos y pasos en líneas separadas.
	indiceGrupo74 := map[string]int{}
	for i74, g74 := range grupos60 {
		indiceGrupo74[g74] = i74
	}
	type combo74 struct {
		i, j     int
		posibles int
		conUno   int
		compart  int
		pasos    int
	}
	combos74 := map[[2]int]*combo74{}
	ordenCombos74 := [][2]int{}
	for i74 := range grupos60 {
		for j74 := i74; j74 < len(grupos60); j74++ {
			ni74, nj74 := ceros65[grupos60[i74]], ceros65[grupos60[j74]]
			pos74 := ni74 * nj74
			if i74 == j74 {
				pos74 = ni74 * (ni74 - 1) / 2
			}
			clave74 := [2]int{i74, j74}
			combos74[clave74] = &combo74{i: i74, j: j74, posibles: pos74}
			ordenCombos74 = append(ordenCombos74, clave74)
		}
	}
	for _, entrada74 := range pares73 {
		ia74 := indiceGrupo74[grupoPorBloque38[entrada74.a]]
		ib74 := indiceGrupo74[grupoPorBloque38[entrada74.b]]
		if ia74 > ib74 {
			ia74, ib74 = ib74, ia74
		}
		c74 := combos74[[2]int{ia74, ib74}]
		c74.conUno++
		c74.compart += entrada74.n
		c74.pasos += entrada74.pasos
	}
	partesCombos74 := []string{}
	partesPasosCombos74 := []string{}
	sumaPosibles74, sumaConUno74, sumaCompart74, sumaPasosCombos74 := 0, 0, 0, 0
	for _, clave74 := range ordenCombos74 {
		c74 := combos74[clave74]
		sumaPosibles74 += c74.posibles
		sumaConUno74 += c74.conUno
		sumaCompart74 += c74.compart
		sumaPasosCombos74 += c74.pasos
		partesCombos74 = append(partesCombos74, fmt.Sprintf("%s+%s|conUno=%d|posibles=%d|compartidos=%d", grupos60[c74.i], grupos60[c74.j], c74.conUno, c74.posibles, c74.compart))
		partesPasosCombos74 = append(partesPasosCombos74, fmt.Sprintf("%s+%s|pasosCompartidos=%d", grupos60[c74.i], grupos60[c74.j], c74.pasos))
	}
	// Patrones de grupos por contaminado (A75): para cada contaminado con
	// k≥1 ceros alcanzados (predicado pasosPropios==0 sobre conjuntos de
	// A40/A45), conjunto de grupos de esos ceros (un grupo una sola vez por
	// contaminado) y distribución por patrón exacto. El patrón vacío (k=0)
	// queda fuera de la tabla pero declarado; reconcilia contra A70 de esta
	// misma pasada (Σ conteos = 775−k0, Σ pasos = total−pasos k0).
	type patron75 struct {
		clave string
		n     int
		pasos int
	}
	patrones75Mapa := map[string]*patron75{}
	k0Count75, k0Pasos75 := 0, 0
	for _, clave75 := range contaminadosLista40 {
		set75 := map[string]bool{}
		for _, alc75 := range conjuntosAlcanzados45[clave75] {
			if pasosPorBloque40[alc75] == 0 {
				set75[grupoPorBloque38[alc75]] = true
			}
		}
		if len(set75) == 0 {
			k0Count75++
			k0Pasos75 += pasosPorBloque40[clave75]
			continue
		}
		gruposPatron75 := []string{}
		for _, g75 := range grupos60 {
			if set75[g75] {
				gruposPatron75 = append(gruposPatron75, g75)
			}
		}
		clavePatron75 := "{" + strings.Join(gruposPatron75, ",") + "}"
		entrada75, ok75 := patrones75Mapa[clavePatron75]
		if !ok75 {
			entrada75 = &patron75{clave: clavePatron75}
			patrones75Mapa[clavePatron75] = entrada75
		}
		entrada75.n++
		entrada75.pasos += pasosPorBloque40[clave75]
	}
	patrones75 := make([]patron75, 0, len(patrones75Mapa))
	sumaPatrones75, sumaPasosPatrones75 := 0, 0
	for _, entrada75 := range patrones75Mapa {
		patrones75 = append(patrones75, *entrada75)
		sumaPatrones75 += entrada75.n
		sumaPasosPatrones75 += entrada75.pasos
	}
	sort.Slice(patrones75, func(i, j int) bool {
		if patrones75[i].n != patrones75[j].n {
			return patrones75[i].n > patrones75[j].n
		}
		if patrones75[i].pasos != patrones75[j].pasos {
			return patrones75[i].pasos > patrones75[j].pasos
		}
		return patrones75[i].clave < patrones75[j].clave
	})
	partes75 := []string{}
	for _, patron75 := range patrones75 {
		partes75 = append(partes75, fmt.Sprintf("%s|contaminados=%d|pasos=%d", patron75.clave, patron75.n, patron75.pasos))
	}
	// Matriz patrón×k (A76): para cada contaminado con k≥1, su patrón de
	// grupos (conjunto deduplicado de A75) y su k (nº de ceros alcanzados
	// de A70), ambos de los mismos cierres de esta pasada. Solo celdas
	// presentes (sin cubetas vacías inventadas); márgenes reconciliados
	// contra patrones75 e hist70 de esta misma pasada.
	type celda76 struct {
		n     int
		pasos int
	}
	celdas76 := map[string]map[int]*celda76{}
	for _, clave76 := range contaminadosLista40 {
		set76 := map[string]bool{}
		k76 := 0
		for _, alc76 := range conjuntosAlcanzados45[clave76] {
			if pasosPorBloque40[alc76] == 0 {
				k76++
				set76[grupoPorBloque38[alc76]] = true
			}
		}
		if k76 == 0 {
			continue
		}
		gruposPatron76 := []string{}
		for _, g76 := range grupos60 {
			if set76[g76] {
				gruposPatron76 = append(gruposPatron76, g76)
			}
		}
		clavePatron76 := "{" + strings.Join(gruposPatron76, ",") + "}"
		if celdas76[clavePatron76] == nil {
			celdas76[clavePatron76] = map[int]*celda76{}
		}
		entradaCelda76, ok76 := celdas76[clavePatron76][k76]
		if !ok76 {
			entradaCelda76 = &celda76{}
			celdas76[clavePatron76][k76] = entradaCelda76
		}
		entradaCelda76.n++
		entradaCelda76.pasos += pasosPorBloque40[clave76]
	}
	partes76 := []string{}
	sumaCeldas76, sumaPasosCeldas76 := 0, 0
	margenesK76 := map[int]int{}
	for _, patron76 := range patrones75 {
		ks76 := make([]int, 0, len(celdas76[patron76.clave]))
		totN76, totP76 := 0, 0
		for k76 := range celdas76[patron76.clave] {
			ks76 = append(ks76, k76)
		}
		sort.Ints(ks76)
		celdasTxt76 := []string{}
		for _, k76 := range ks76 {
			c76 := celdas76[patron76.clave][k76]
			totN76 += c76.n
			totP76 += c76.pasos
			margenesK76[k76] += c76.n
			celdasTxt76 = append(celdasTxt76, fmt.Sprintf("k=%d:%d/%d", k76, c76.n, c76.pasos))
		}
		sumaCeldas76 += totN76
		sumaPasosCeldas76 += totP76
		partes76 = append(partes76, fmt.Sprintf("%s|%s|contaminados=%d|pasos=%d", patron76.clave, strings.Join(celdasTxt76, ","), totN76, totP76))
	}
	coincide76 := sumaCeldas76 == sumaPatrones75 && sumaPasosCeldas76 == sumaPasosPatrones75
	for k76, n76 := range hist70 {
		if k76 >= 1 && margenesK76[k76] != n76 {
			coincide76 = false
		}
	}
	// Contaminados con cero pasos propios (A77): partición de los 775 por
	// pasosPropios==0 vs >0, desagregada por patrón×k de esta misma pasada
	// (patrón vacío k=0 incluido). La evidencia es el conteo por celda; la
	// suma de pasos de los >0 va como magnitud separada, sin mezclar.
	type clave77 struct {
		patron string
		k      int
	}
	type celda77 struct {
		ceros     int
		positivos int
		pasosPos  int
	}
	celdas77 := map[clave77]*celda77{}
	orden77 := []clave77{}
	for _, clave77v := range contaminadosLista40 {
		set77 := map[string]bool{}
		k77 := 0
		for _, alc77 := range conjuntosAlcanzados45[clave77v] {
			if pasosPorBloque40[alc77] == 0 {
				k77++
				set77[grupoPorBloque38[alc77]] = true
			}
		}
		gruposPatron77 := []string{}
		for _, g77 := range grupos60 {
			if set77[g77] {
				gruposPatron77 = append(gruposPatron77, g77)
			}
		}
		clavePatron77 := "{" + strings.Join(gruposPatron77, ",") + "}"
		ck77 := clave77{patron: clavePatron77, k: k77}
		celda77v, ok77 := celdas77[ck77]
		if !ok77 {
			celda77v = &celda77{}
			celdas77[ck77] = celda77v
			orden77 = append(orden77, ck77)
		}
		if pasosPorBloque40[clave77v] == 0 {
			celda77v.ceros++
		} else {
			celda77v.positivos++
			celda77v.pasosPos += pasosPorBloque40[clave77v]
		}
	}
	// Orden de emisión: vacío primero, luego patrones75 en su orden, k asc.
	ordenFinal77 := []clave77{}
	for _, ck77 := range orden77 {
		if ck77.patron == "{}" {
			ordenFinal77 = append(ordenFinal77, ck77)
		}
	}
	for _, patron77 := range patrones75 {
		for k77 := 0; k77 <= 5; k77++ {
			if _, ok77 := celdas77[clave77{patron: patron77.clave, k: k77}]; ok77 {
				ordenFinal77 = append(ordenFinal77, clave77{patron: patron77.clave, k: k77})
			}
		}
	}
	totalCeros77, totalPositivos77, sumaPasosPos77 := 0, 0, 0
	partes77 := []string{}
	for _, ck77 := range ordenFinal77 {
		c77 := celdas77[ck77]
		totalCeros77 += c77.ceros
		totalPositivos77 += c77.positivos
		sumaPasosPos77 += c77.pasosPos
		partes77 = append(partes77, fmt.Sprintf("%s|k=%d|ceros=%d|positivos=%d|pasosPositivos=%d", ck77.patron, ck77.k, c77.ceros, c77.positivos, c77.pasosPos))
	}
	coincide77 := totalCeros77+totalPositivos77 == len(contaminadosLista40) && sumaPasosPos77 == pasosContaminados40
	{
		// Márgenes por patrón (conteo y pasos) y por k (conteo y pasos),
		// contra A75/A70 de esta misma pasada.
		porPatronN77 := map[string]int{}
		porPatronP77 := map[string]int{}
		porKn77 := map[int]int{}
		porKp77 := map[int]int{}
		for ck77, c77 := range celdas77 {
			porPatronN77[ck77.patron] += c77.ceros + c77.positivos
			porPatronP77[ck77.patron] += c77.pasosPos
			porKn77[ck77.k] += c77.ceros + c77.positivos
			porKp77[ck77.k] += c77.pasosPos
		}
		if porPatronN77["{}"] != k0Count75 || porPatronP77["{}"] != k0Pasos75 {
			coincide77 = false
		}
		for _, patron77 := range patrones75 {
			if porPatronN77[patron77.clave] != patron77.n || porPatronP77[patron77.clave] != patron77.pasos {
				coincide77 = false
			}
		}
		for k77, n77 := range hist70 {
			if porKn77[k77] != n77 || porKp77[k77] != pasosHist70[k77] {
				coincide77 = false
			}
		}
	}
	// Bloques con exactamente 1 paso propio (A78): selección por predicado
	// exacto pasosPropios==1 sobre el inventario de A59 (sin hardcodear
	// claves ni conteos). Para cada uno: alcance-por-cierre sobre los 775
	// contaminados de A40/A45 (no es fan-in de cero de A69, que solo cubre
	// bloques con 0 pasos) y su patrón×k propios recomputando su BFS.
	type uno78 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	unos78 := []uno78{}
	for _, clave78 := range lista59 {
		if pasosPorBloque40[clave78] != 1 {
			continue
		}
		u78 := uno78{clave: clave78, grupo: grupoPorBloque38[clave78]}
		for _, cont78 := range contaminadosLista40 {
			alcanzado78 := false
			for _, alc78 := range conjuntosAlcanzados45[cont78] {
				if alc78 == clave78 {
					alcanzado78 = true
					break
				}
			}
			if alcanzado78 {
				u78.alcance++
				u78.pasosAlc += pasosPorBloque40[cont78]
			}
		}
		visitados78 := map[recompilador.ClaveBloque]bool{clave78: true}
		cola78 := []recompilador.ClaveBloque{clave78}
		set78 := map[string]bool{}
		for len(cola78) > 0 {
			c78 := cola78[0]
			cola78 = cola78[1:]
			if c78 != clave78 && noEmisibles38[c78] && pasosPorBloque40[c78] == 0 {
				u78.k++
				set78[grupoPorBloque38[c78]] = true
			}
			for _, suc := range bloques[c78].Sucesores {
				if bloques[suc] == nil || visitados78[suc] {
					continue
				}
				visitados78[suc] = true
				cola78 = append(cola78, suc)
			}
		}
		grupos78 := []string{}
		for _, g78 := range grupos60 {
			if set78[g78] {
				grupos78 = append(grupos78, g78)
			}
		}
		u78.patron = "{" + strings.Join(grupos78, ",") + "}"
		unos78 = append(unos78, u78)
	}
	// Bloques con exactamente 2 pasos propios (A79): selección por predicado
	// exacto pasosPropios==2 sobre el inventario de A59 (orden del inventario),
	// sin hardcodear claves/conteos/pasos. Por bloque: grupo con su cadena
	// literal completa, alcance-por-cierre sobre los 775 contaminados de
	// A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de su BFS.
	type dos79 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	doses79 := []dos79{}
	sumaPasosBloques79 := 0
	for _, clave79 := range lista59 {
		if pasosPorBloque40[clave79] != 2 {
			continue
		}
		sumaPasosBloques79 += 2
		d79 := dos79{clave: clave79, grupo: grupoPorBloque38[clave79]}
		for _, cont79 := range contaminadosLista40 {
			alcanzado79 := false
			for _, alc79 := range conjuntosAlcanzados45[cont79] {
				if alc79 == clave79 {
					alcanzado79 = true
					break
				}
			}
			if alcanzado79 {
				d79.alcance++
				d79.pasosAlc += pasosPorBloque40[cont79]
			}
		}
		visitados79 := map[recompilador.ClaveBloque]bool{clave79: true}
		cola79 := []recompilador.ClaveBloque{clave79}
		set79 := map[string]bool{}
		for len(cola79) > 0 {
			c79 := cola79[0]
			cola79 = cola79[1:]
			if c79 != clave79 && noEmisibles38[c79] && pasosPorBloque40[c79] == 0 {
				d79.k++
				set79[grupoPorBloque38[c79]] = true
			}
			for _, suc := range bloques[c79].Sucesores {
				if bloques[suc] == nil || visitados79[suc] {
					continue
				}
				visitados79[suc] = true
				cola79 = append(cola79, suc)
			}
		}
		grupos79 := []string{}
		for _, g79 := range grupos60 {
			if set79[g79] {
				grupos79 = append(grupos79, g79)
			}
		}
		d79.patron = "{" + strings.Join(grupos79, ",") + "}"
		doses79 = append(doses79, d79)
	}
	// Bloques con exactamente 3 pasos propios (A80): selección por predicado
	// exacto pasosPropios==3 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type tres80 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treses80 := []tres80{}
	sumaPasosBloques80 := 0
	for _, clave80 := range lista59 {
		if pasosPorBloque40[clave80] != 3 {
			continue
		}
		sumaPasosBloques80 += 3
		t80 := tres80{clave: clave80, grupo: grupoPorBloque38[clave80]}
		for _, cont80 := range contaminadosLista40 {
			alcanzado80 := false
			for _, alc80 := range conjuntosAlcanzados45[cont80] {
				if alc80 == clave80 {
					alcanzado80 = true
					break
				}
			}
			if alcanzado80 {
				t80.alcance++
				t80.pasosAlc += pasosPorBloque40[cont80]
			}
		}
		visitados80 := map[recompilador.ClaveBloque]bool{clave80: true}
		cola80 := []recompilador.ClaveBloque{clave80}
		set80 := map[string]bool{}
		for len(cola80) > 0 {
			c80 := cola80[0]
			cola80 = cola80[1:]
			if c80 != clave80 && noEmisibles38[c80] && pasosPorBloque40[c80] == 0 {
				t80.k++
				set80[grupoPorBloque38[c80]] = true
			}
			for _, suc := range bloques[c80].Sucesores {
				if bloques[suc] == nil || visitados80[suc] {
					continue
				}
				visitados80[suc] = true
				cola80 = append(cola80, suc)
			}
		}
		grupos80 := []string{}
		for _, g80 := range grupos60 {
			if set80[g80] {
				grupos80 = append(grupos80, g80)
			}
		}
		t80.patron = "{" + strings.Join(grupos80, ",") + "}"
		treses80 = append(treses80, t80)
	}
	// Bloques con exactamente 4 pasos propios (A81): selección por predicado
	// exacto pasosPropios==4 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuatro81 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuatros81 := []cuatro81{}
	sumaPasosBloques81 := 0
	for _, clave81 := range lista59 {
		if pasosPorBloque40[clave81] != 4 {
			continue
		}
		sumaPasosBloques81 += 4
		c81 := cuatro81{clave: clave81, grupo: grupoPorBloque38[clave81]}
		for _, cont81 := range contaminadosLista40 {
			alcanzado81 := false
			for _, alc81 := range conjuntosAlcanzados45[cont81] {
				if alc81 == clave81 {
					alcanzado81 = true
					break
				}
			}
			if alcanzado81 {
				c81.alcance++
				c81.pasosAlc += pasosPorBloque40[cont81]
			}
		}
		visitados81 := map[recompilador.ClaveBloque]bool{clave81: true}
		cola81 := []recompilador.ClaveBloque{clave81}
		set81 := map[string]bool{}
		for len(cola81) > 0 {
			c81v := cola81[0]
			cola81 = cola81[1:]
			if c81v != clave81 && noEmisibles38[c81v] && pasosPorBloque40[c81v] == 0 {
				c81.k++
				set81[grupoPorBloque38[c81v]] = true
			}
			for _, suc := range bloques[c81v].Sucesores {
				if bloques[suc] == nil || visitados81[suc] {
					continue
				}
				visitados81[suc] = true
				cola81 = append(cola81, suc)
			}
		}
		grupos81 := []string{}
		for _, g81 := range grupos60 {
			if set81[g81] {
				grupos81 = append(grupos81, g81)
			}
		}
		c81.patron = "{" + strings.Join(grupos81, ",") + "}"
		cuatros81 = append(cuatros81, c81)
	}
	// Bloques con exactamente 5 pasos propios (A82): selección por predicado
	// exacto pasosPropios==5 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos ni ningún cero sugerido). Por bloque: grupo con su
	// cadena literal completa, alcance-por-cierre sobre los 775 contaminados
	// de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de su BFS.
	type cinco82 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincos82 := []cinco82{}
	sumaPasosBloques82 := 0
	for _, clave82 := range lista59 {
		if pasosPorBloque40[clave82] != 5 {
			continue
		}
		sumaPasosBloques82 += 5
		c82 := cinco82{clave: clave82, grupo: grupoPorBloque38[clave82]}
		for _, cont82 := range contaminadosLista40 {
			alcanzado82 := false
			for _, alc82 := range conjuntosAlcanzados45[cont82] {
				if alc82 == clave82 {
					alcanzado82 = true
					break
				}
			}
			if alcanzado82 {
				c82.alcance++
				c82.pasosAlc += pasosPorBloque40[cont82]
			}
		}
		visitados82 := map[recompilador.ClaveBloque]bool{clave82: true}
		cola82 := []recompilador.ClaveBloque{clave82}
		set82 := map[string]bool{}
		for len(cola82) > 0 {
			c82v := cola82[0]
			cola82 = cola82[1:]
			if c82v != clave82 && noEmisibles38[c82v] && pasosPorBloque40[c82v] == 0 {
				c82.k++
				set82[grupoPorBloque38[c82v]] = true
			}
			for _, suc := range bloques[c82v].Sucesores {
				if bloques[suc] == nil || visitados82[suc] {
					continue
				}
				visitados82[suc] = true
				cola82 = append(cola82, suc)
			}
		}
		grupos82 := []string{}
		for _, g82 := range grupos60 {
			if set82[g82] {
				grupos82 = append(grupos82, g82)
			}
		}
		c82.patron = "{" + strings.Join(grupos82, ",") + "}"
		cincos82 = append(cincos82, c82)
	}
	// Bloques con exactamente 6 pasos propios (A83): selección por predicado
	// exacto pasosPropios==6 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type seis83 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	seises83 := []seis83{}
	sumaPasosBloques83 := 0
	for _, clave83 := range lista59 {
		if pasosPorBloque40[clave83] != 6 {
			continue
		}
		sumaPasosBloques83 += 6
		s83 := seis83{clave: clave83, grupo: grupoPorBloque38[clave83]}
		for _, cont83 := range contaminadosLista40 {
			alcanzado83 := false
			for _, alc83 := range conjuntosAlcanzados45[cont83] {
				if alc83 == clave83 {
					alcanzado83 = true
					break
				}
			}
			if alcanzado83 {
				s83.alcance++
				s83.pasosAlc += pasosPorBloque40[cont83]
			}
		}
		visitados83 := map[recompilador.ClaveBloque]bool{clave83: true}
		cola83 := []recompilador.ClaveBloque{clave83}
		set83 := map[string]bool{}
		for len(cola83) > 0 {
			c83 := cola83[0]
			cola83 = cola83[1:]
			if c83 != clave83 && noEmisibles38[c83] && pasosPorBloque40[c83] == 0 {
				s83.k++
				set83[grupoPorBloque38[c83]] = true
			}
			for _, suc := range bloques[c83].Sucesores {
				if bloques[suc] == nil || visitados83[suc] {
					continue
				}
				visitados83[suc] = true
				cola83 = append(cola83, suc)
			}
		}
		grupos83 := []string{}
		for _, g83 := range grupos60 {
			if set83[g83] {
				grupos83 = append(grupos83, g83)
			}
		}
		s83.patron = "{" + strings.Join(grupos83, ",") + "}"
		seises83 = append(seises83, s83)
	}
	// Bloques con exactamente 7 pasos propios (A84): selección por predicado
	// exacto pasosPropios==7 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type siete84 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sietes84 := []siete84{}
	sumaPasosBloques84 := 0
	for _, clave84 := range lista59 {
		if pasosPorBloque40[clave84] != 7 {
			continue
		}
		sumaPasosBloques84 += 7
		s84 := siete84{clave: clave84, grupo: grupoPorBloque38[clave84]}
		for _, cont84 := range contaminadosLista40 {
			alcanzado84 := false
			for _, alc84 := range conjuntosAlcanzados45[cont84] {
				if alc84 == clave84 {
					alcanzado84 = true
					break
				}
			}
			if alcanzado84 {
				s84.alcance++
				s84.pasosAlc += pasosPorBloque40[cont84]
			}
		}
		visitados84 := map[recompilador.ClaveBloque]bool{clave84: true}
		cola84 := []recompilador.ClaveBloque{clave84}
		set84 := map[string]bool{}
		for len(cola84) > 0 {
			c84 := cola84[0]
			cola84 = cola84[1:]
			if c84 != clave84 && noEmisibles38[c84] && pasosPorBloque40[c84] == 0 {
				s84.k++
				set84[grupoPorBloque38[c84]] = true
			}
			for _, suc := range bloques[c84].Sucesores {
				if bloques[suc] == nil || visitados84[suc] {
					continue
				}
				visitados84[suc] = true
				cola84 = append(cola84, suc)
			}
		}
		grupos84 := []string{}
		for _, g84 := range grupos60 {
			if set84[g84] {
				grupos84 = append(grupos84, g84)
			}
		}
		s84.patron = "{" + strings.Join(grupos84, ",") + "}"
		sietes84 = append(sietes84, s84)
	}
	// Bloques con exactamente 8 pasos propios (A85): selección por predicado
	// exacto pasosPropios==8 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ocho85 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochos85 := []ocho85{}
	sumaPasosBloques85 := 0
	for _, clave85 := range lista59 {
		if pasosPorBloque40[clave85] != 8 {
			continue
		}
		sumaPasosBloques85 += 8
		o85 := ocho85{clave: clave85, grupo: grupoPorBloque38[clave85]}
		for _, cont85 := range contaminadosLista40 {
			alcanzado85 := false
			for _, alc85 := range conjuntosAlcanzados45[cont85] {
				if alc85 == clave85 {
					alcanzado85 = true
					break
				}
			}
			if alcanzado85 {
				o85.alcance++
				o85.pasosAlc += pasosPorBloque40[cont85]
			}
		}
		visitados85 := map[recompilador.ClaveBloque]bool{clave85: true}
		cola85 := []recompilador.ClaveBloque{clave85}
		set85 := map[string]bool{}
		for len(cola85) > 0 {
			c85 := cola85[0]
			cola85 = cola85[1:]
			if c85 != clave85 && noEmisibles38[c85] && pasosPorBloque40[c85] == 0 {
				o85.k++
				set85[grupoPorBloque38[c85]] = true
			}
			for _, suc := range bloques[c85].Sucesores {
				if bloques[suc] == nil || visitados85[suc] {
					continue
				}
				visitados85[suc] = true
				cola85 = append(cola85, suc)
			}
		}
		grupos85 := []string{}
		for _, g85 := range grupos60 {
			if set85[g85] {
				grupos85 = append(grupos85, g85)
			}
		}
		o85.patron = "{" + strings.Join(grupos85, ",") + "}"
		ochos85 = append(ochos85, o85)
	}
	// Bloques con exactamente 9 pasos propios (A86): selección por predicado
	// exacto pasosPropios==9 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type nueve86 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	nueves86 := []nueve86{}
	sumaPasosBloques86 := 0
	for _, clave86 := range lista59 {
		if pasosPorBloque40[clave86] != 9 {
			continue
		}
		sumaPasosBloques86 += 9
		n86 := nueve86{clave: clave86, grupo: grupoPorBloque38[clave86]}
		for _, cont86 := range contaminadosLista40 {
			alcanzado86 := false
			for _, alc86 := range conjuntosAlcanzados45[cont86] {
				if alc86 == clave86 {
					alcanzado86 = true
					break
				}
			}
			if alcanzado86 {
				n86.alcance++
				n86.pasosAlc += pasosPorBloque40[cont86]
			}
		}
		visitados86 := map[recompilador.ClaveBloque]bool{clave86: true}
		cola86 := []recompilador.ClaveBloque{clave86}
		set86 := map[string]bool{}
		for len(cola86) > 0 {
			c86 := cola86[0]
			cola86 = cola86[1:]
			if c86 != clave86 && noEmisibles38[c86] && pasosPorBloque40[c86] == 0 {
				n86.k++
				set86[grupoPorBloque38[c86]] = true
			}
			for _, suc := range bloques[c86].Sucesores {
				if bloques[suc] == nil || visitados86[suc] {
					continue
				}
				visitados86[suc] = true
				cola86 = append(cola86, suc)
			}
		}
		grupos86 := []string{}
		for _, g86 := range grupos60 {
			if set86[g86] {
				grupos86 = append(grupos86, g86)
			}
		}
		n86.patron = "{" + strings.Join(grupos86, ",") + "}"
		nueves86 = append(nueves86, n86)
	}
	// Bloques con exactamente 10 pasos propios (A87): selección por predicado
	// exacto pasosPropios==10 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type diez87 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	dieses87 := []diez87{}
	sumaPasosBloques87 := 0
	for _, clave87 := range lista59 {
		if pasosPorBloque40[clave87] != 10 {
			continue
		}
		sumaPasosBloques87 += 10
		d87 := diez87{clave: clave87, grupo: grupoPorBloque38[clave87]}
		for _, cont87 := range contaminadosLista40 {
			alcanzado87 := false
			for _, alc87 := range conjuntosAlcanzados45[cont87] {
				if alc87 == clave87 {
					alcanzado87 = true
					break
				}
			}
			if alcanzado87 {
				d87.alcance++
				d87.pasosAlc += pasosPorBloque40[cont87]
			}
		}
		visitados87 := map[recompilador.ClaveBloque]bool{clave87: true}
		cola87 := []recompilador.ClaveBloque{clave87}
		set87 := map[string]bool{}
		for len(cola87) > 0 {
			c87 := cola87[0]
			cola87 = cola87[1:]
			if c87 != clave87 && noEmisibles38[c87] && pasosPorBloque40[c87] == 0 {
				d87.k++
				set87[grupoPorBloque38[c87]] = true
			}
			for _, suc := range bloques[c87].Sucesores {
				if bloques[suc] == nil || visitados87[suc] {
					continue
				}
				visitados87[suc] = true
				cola87 = append(cola87, suc)
			}
		}
		grupos87 := []string{}
		for _, g87 := range grupos60 {
			if set87[g87] {
				grupos87 = append(grupos87, g87)
			}
		}
		d87.patron = "{" + strings.Join(grupos87, ",") + "}"
		dieses87 = append(dieses87, d87)
	}
	// Bloques con exactamente 11 pasos propios (A88): selección por predicado
	// exacto pasosPropios==11 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type once88 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	onzes88 := []once88{}
	sumaPasosBloques88 := 0
	for _, clave88 := range lista59 {
		if pasosPorBloque40[clave88] != 11 {
			continue
		}
		sumaPasosBloques88 += 11
		o88 := once88{clave: clave88, grupo: grupoPorBloque38[clave88]}
		for _, cont88 := range contaminadosLista40 {
			alcanzado88 := false
			for _, alc88 := range conjuntosAlcanzados45[cont88] {
				if alc88 == clave88 {
					alcanzado88 = true
					break
				}
			}
			if alcanzado88 {
				o88.alcance++
				o88.pasosAlc += pasosPorBloque40[cont88]
			}
		}
		visitados88 := map[recompilador.ClaveBloque]bool{clave88: true}
		cola88 := []recompilador.ClaveBloque{clave88}
		set88 := map[string]bool{}
		for len(cola88) > 0 {
			c88 := cola88[0]
			cola88 = cola88[1:]
			if c88 != clave88 && noEmisibles38[c88] && pasosPorBloque40[c88] == 0 {
				o88.k++
				set88[grupoPorBloque38[c88]] = true
			}
			for _, suc := range bloques[c88].Sucesores {
				if bloques[suc] == nil || visitados88[suc] {
					continue
				}
				visitados88[suc] = true
				cola88 = append(cola88, suc)
			}
		}
		grupos88 := []string{}
		for _, g88 := range grupos60 {
			if set88[g88] {
				grupos88 = append(grupos88, g88)
			}
		}
		o88.patron = "{" + strings.Join(grupos88, ",") + "}"
		onzes88 = append(onzes88, o88)
	}
	// Bloques con exactamente 12 pasos propios (A89): selección por predicado
	// exacto pasosPropios==12 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type doce89 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	doces89 := []doce89{}
	sumaPasosBloques89 := 0
	for _, clave89 := range lista59 {
		if pasosPorBloque40[clave89] != 12 {
			continue
		}
		sumaPasosBloques89 += 12
		d89 := doce89{clave: clave89, grupo: grupoPorBloque38[clave89]}
		for _, cont89 := range contaminadosLista40 {
			alcanzado89 := false
			for _, alc89 := range conjuntosAlcanzados45[cont89] {
				if alc89 == clave89 {
					alcanzado89 = true
					break
				}
			}
			if alcanzado89 {
				d89.alcance++
				d89.pasosAlc += pasosPorBloque40[cont89]
			}
		}
		visitados89 := map[recompilador.ClaveBloque]bool{clave89: true}
		cola89 := []recompilador.ClaveBloque{clave89}
		set89 := map[string]bool{}
		for len(cola89) > 0 {
			c89 := cola89[0]
			cola89 = cola89[1:]
			if c89 != clave89 && noEmisibles38[c89] && pasosPorBloque40[c89] == 0 {
				d89.k++
				set89[grupoPorBloque38[c89]] = true
			}
			for _, suc := range bloques[c89].Sucesores {
				if bloques[suc] == nil || visitados89[suc] {
					continue
				}
				visitados89[suc] = true
				cola89 = append(cola89, suc)
			}
		}
		grupos89 := []string{}
		for _, g89 := range grupos60 {
			if set89[g89] {
				grupos89 = append(grupos89, g89)
			}
		}
		d89.patron = "{" + strings.Join(grupos89, ",") + "}"
		doces89 = append(doces89, d89)
	}
	// Bloques con exactamente 13 pasos propios (A90): selección por predicado
	// exacto pasosPropios==13 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type trece90 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treces90 := []trece90{}
	sumaPasosBloques90 := 0
	for _, clave90 := range lista59 {
		if pasosPorBloque40[clave90] != 13 {
			continue
		}
		sumaPasosBloques90 += 13
		t90 := trece90{clave: clave90, grupo: grupoPorBloque38[clave90]}
		for _, cont90 := range contaminadosLista40 {
			alcanzado90 := false
			for _, alc90 := range conjuntosAlcanzados45[cont90] {
				if alc90 == clave90 {
					alcanzado90 = true
					break
				}
			}
			if alcanzado90 {
				t90.alcance++
				t90.pasosAlc += pasosPorBloque40[cont90]
			}
		}
		visitados90 := map[recompilador.ClaveBloque]bool{clave90: true}
		cola90 := []recompilador.ClaveBloque{clave90}
		set90 := map[string]bool{}
		for len(cola90) > 0 {
			c90 := cola90[0]
			cola90 = cola90[1:]
			if c90 != clave90 && noEmisibles38[c90] && pasosPorBloque40[c90] == 0 {
				t90.k++
				set90[grupoPorBloque38[c90]] = true
			}
			for _, suc := range bloques[c90].Sucesores {
				if bloques[suc] == nil || visitados90[suc] {
					continue
				}
				visitados90[suc] = true
				cola90 = append(cola90, suc)
			}
		}
		grupos90 := []string{}
		for _, g90 := range grupos60 {
			if set90[g90] {
				grupos90 = append(grupos90, g90)
			}
		}
		t90.patron = "{" + strings.Join(grupos90, ",") + "}"
		treces90 = append(treces90, t90)
	}
	// Bloques con exactamente 14 pasos propios (A91): selección por predicado
	// exacto pasosPropios==14 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type catorce91 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	catorces91 := []catorce91{}
	sumaPasosBloques91 := 0
	for _, clave91 := range lista59 {
		if pasosPorBloque40[clave91] != 14 {
			continue
		}
		sumaPasosBloques91 += 14
		c91 := catorce91{clave: clave91, grupo: grupoPorBloque38[clave91]}
		for _, cont91 := range contaminadosLista40 {
			alcanzado91 := false
			for _, alc91 := range conjuntosAlcanzados45[cont91] {
				if alc91 == clave91 {
					alcanzado91 = true
					break
				}
			}
			if alcanzado91 {
				c91.alcance++
				c91.pasosAlc += pasosPorBloque40[cont91]
			}
		}
		visitados91 := map[recompilador.ClaveBloque]bool{clave91: true}
		cola91 := []recompilador.ClaveBloque{clave91}
		set91 := map[string]bool{}
		for len(cola91) > 0 {
			c91v := cola91[0]
			cola91 = cola91[1:]
			if c91v != clave91 && noEmisibles38[c91v] && pasosPorBloque40[c91v] == 0 {
				c91.k++
				set91[grupoPorBloque38[c91v]] = true
			}
			for _, suc := range bloques[c91v].Sucesores {
				if bloques[suc] == nil || visitados91[suc] {
					continue
				}
				visitados91[suc] = true
				cola91 = append(cola91, suc)
			}
		}
		grupos91 := []string{}
		for _, g91 := range grupos60 {
			if set91[g91] {
				grupos91 = append(grupos91, g91)
			}
		}
		c91.patron = "{" + strings.Join(grupos91, ",") + "}"
		catorces91 = append(catorces91, c91)
	}
	// Bloques con exactamente 15 pasos propios (A92): selección por predicado
	// exacto pasosPropios==15 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type quince92 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	quinces92 := []quince92{}
	sumaPasosBloques92 := 0
	for _, clave92 := range lista59 {
		if pasosPorBloque40[clave92] != 15 {
			continue
		}
		sumaPasosBloques92 += 15
		q92 := quince92{clave: clave92, grupo: grupoPorBloque38[clave92]}
		for _, cont92 := range contaminadosLista40 {
			alcanzado92 := false
			for _, alc92 := range conjuntosAlcanzados45[cont92] {
				if alc92 == clave92 {
					alcanzado92 = true
					break
				}
			}
			if alcanzado92 {
				q92.alcance++
				q92.pasosAlc += pasosPorBloque40[cont92]
			}
		}
		visitados92 := map[recompilador.ClaveBloque]bool{clave92: true}
		cola92 := []recompilador.ClaveBloque{clave92}
		set92 := map[string]bool{}
		for len(cola92) > 0 {
			c92 := cola92[0]
			cola92 = cola92[1:]
			if c92 != clave92 && noEmisibles38[c92] && pasosPorBloque40[c92] == 0 {
				q92.k++
				set92[grupoPorBloque38[c92]] = true
			}
			for _, suc := range bloques[c92].Sucesores {
				if bloques[suc] == nil || visitados92[suc] {
					continue
				}
				visitados92[suc] = true
				cola92 = append(cola92, suc)
			}
		}
		grupos92 := []string{}
		for _, g92 := range grupos60 {
			if set92[g92] {
				grupos92 = append(grupos92, g92)
			}
		}
		q92.patron = "{" + strings.Join(grupos92, ",") + "}"
		quinces92 = append(quinces92, q92)
	}
	// Bloques con exactamente 16 pasos propios (A93): selección por predicado
	// exacto pasosPropios==16 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type dieciseis93 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	dieciseises93 := []dieciseis93{}
	sumaPasosBloques93 := 0
	for _, clave93 := range lista59 {
		if pasosPorBloque40[clave93] != 16 {
			continue
		}
		sumaPasosBloques93 += 16
		d93 := dieciseis93{clave: clave93, grupo: grupoPorBloque38[clave93]}
		for _, cont93 := range contaminadosLista40 {
			alcanzado93 := false
			for _, alc93 := range conjuntosAlcanzados45[cont93] {
				if alc93 == clave93 {
					alcanzado93 = true
					break
				}
			}
			if alcanzado93 {
				d93.alcance++
				d93.pasosAlc += pasosPorBloque40[cont93]
			}
		}
		visitados93 := map[recompilador.ClaveBloque]bool{clave93: true}
		cola93 := []recompilador.ClaveBloque{clave93}
		set93 := map[string]bool{}
		for len(cola93) > 0 {
			c93 := cola93[0]
			cola93 = cola93[1:]
			if c93 != clave93 && noEmisibles38[c93] && pasosPorBloque40[c93] == 0 {
				d93.k++
				set93[grupoPorBloque38[c93]] = true
			}
			for _, suc := range bloques[c93].Sucesores {
				if bloques[suc] == nil || visitados93[suc] {
					continue
				}
				visitados93[suc] = true
				cola93 = append(cola93, suc)
			}
		}
		grupos93 := []string{}
		for _, g93 := range grupos60 {
			if set93[g93] {
				grupos93 = append(grupos93, g93)
			}
		}
		d93.patron = "{" + strings.Join(grupos93, ",") + "}"
		dieciseises93 = append(dieciseises93, d93)
	}
	// Bloques con exactamente 17 pasos propios (A94): selección por predicado
	// exacto pasosPropios==17 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type diecisiete94 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	diecisietes94 := []diecisiete94{}
	sumaPasosBloques94 := 0
	for _, clave94 := range lista59 {
		if pasosPorBloque40[clave94] != 17 {
			continue
		}
		sumaPasosBloques94 += 17
		d94 := diecisiete94{clave: clave94, grupo: grupoPorBloque38[clave94]}
		for _, cont94 := range contaminadosLista40 {
			alcanzado94 := false
			for _, alc94 := range conjuntosAlcanzados45[cont94] {
				if alc94 == clave94 {
					alcanzado94 = true
					break
				}
			}
			if alcanzado94 {
				d94.alcance++
				d94.pasosAlc += pasosPorBloque40[cont94]
			}
		}
		visitados94 := map[recompilador.ClaveBloque]bool{clave94: true}
		cola94 := []recompilador.ClaveBloque{clave94}
		set94 := map[string]bool{}
		for len(cola94) > 0 {
			c94 := cola94[0]
			cola94 = cola94[1:]
			if c94 != clave94 && noEmisibles38[c94] && pasosPorBloque40[c94] == 0 {
				d94.k++
				set94[grupoPorBloque38[c94]] = true
			}
			for _, suc := range bloques[c94].Sucesores {
				if bloques[suc] == nil || visitados94[suc] {
					continue
				}
				visitados94[suc] = true
				cola94 = append(cola94, suc)
			}
		}
		grupos94 := []string{}
		for _, g94 := range grupos60 {
			if set94[g94] {
				grupos94 = append(grupos94, g94)
			}
		}
		d94.patron = "{" + strings.Join(grupos94, ",") + "}"
		diecisietes94 = append(diecisietes94, d94)
	}
	// Bloques con exactamente 18 pasos propios (A95): selección por predicado
	// exacto pasosPropios==18 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type dieciocho95 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	dieciochos95 := []dieciocho95{}
	sumaPasosBloques95 := 0
	for _, clave95 := range lista59 {
		if pasosPorBloque40[clave95] != 18 {
			continue
		}
		sumaPasosBloques95 += 18
		o95 := dieciocho95{clave: clave95, grupo: grupoPorBloque38[clave95]}
		for _, cont95 := range contaminadosLista40 {
			alcanzado95 := false
			for _, alc95 := range conjuntosAlcanzados45[cont95] {
				if alc95 == clave95 {
					alcanzado95 = true
					break
				}
			}
			if alcanzado95 {
				o95.alcance++
				o95.pasosAlc += pasosPorBloque40[cont95]
			}
		}
		visitados95 := map[recompilador.ClaveBloque]bool{clave95: true}
		cola95 := []recompilador.ClaveBloque{clave95}
		set95 := map[string]bool{}
		for len(cola95) > 0 {
			c95 := cola95[0]
			cola95 = cola95[1:]
			if c95 != clave95 && noEmisibles38[c95] && pasosPorBloque40[c95] == 0 {
				o95.k++
				set95[grupoPorBloque38[c95]] = true
			}
			for _, suc := range bloques[c95].Sucesores {
				if bloques[suc] == nil || visitados95[suc] {
					continue
				}
				visitados95[suc] = true
				cola95 = append(cola95, suc)
			}
		}
		grupos95 := []string{}
		for _, g95 := range grupos60 {
			if set95[g95] {
				grupos95 = append(grupos95, g95)
			}
		}
		o95.patron = "{" + strings.Join(grupos95, ",") + "}"
		dieciochos95 = append(dieciochos95, o95)
	}
	// Bloques con exactamente 19 pasos propios (A96): selección por predicado
	// exacto pasosPropios==19 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type diecinueve96 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	diecinueves96 := []diecinueve96{}
	sumaPasosBloques96 := 0
	for _, clave96 := range lista59 {
		if pasosPorBloque40[clave96] != 19 {
			continue
		}
		sumaPasosBloques96 += 19
		d96 := diecinueve96{clave: clave96, grupo: grupoPorBloque38[clave96]}
		for _, cont96 := range contaminadosLista40 {
			alcanzado96 := false
			for _, alc96 := range conjuntosAlcanzados45[cont96] {
				if alc96 == clave96 {
					alcanzado96 = true
					break
				}
			}
			if alcanzado96 {
				d96.alcance++
				d96.pasosAlc += pasosPorBloque40[cont96]
			}
		}
		visitados96 := map[recompilador.ClaveBloque]bool{clave96: true}
		cola96 := []recompilador.ClaveBloque{clave96}
		set96 := map[string]bool{}
		for len(cola96) > 0 {
			c96 := cola96[0]
			cola96 = cola96[1:]
			if c96 != clave96 && noEmisibles38[c96] && pasosPorBloque40[c96] == 0 {
				d96.k++
				set96[grupoPorBloque38[c96]] = true
			}
			for _, suc := range bloques[c96].Sucesores {
				if bloques[suc] == nil || visitados96[suc] {
					continue
				}
				visitados96[suc] = true
				cola96 = append(cola96, suc)
			}
		}
		grupos96 := []string{}
		for _, g96 := range grupos60 {
			if set96[g96] {
				grupos96 = append(grupos96, g96)
			}
		}
		d96.patron = "{" + strings.Join(grupos96, ",") + "}"
		diecinueves96 = append(diecinueves96, d96)
	}
	// Bloques con exactamente 20 pasos propios (A97): selección por predicado
	// exacto pasosPropios==20 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veinte97 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veintes97 := []veinte97{}
	sumaPasosBloques97 := 0
	for _, clave97 := range lista59 {
		if pasosPorBloque40[clave97] != 20 {
			continue
		}
		sumaPasosBloques97 += 20
		v97 := veinte97{clave: clave97, grupo: grupoPorBloque38[clave97]}
		for _, cont97 := range contaminadosLista40 {
			alcanzado97 := false
			for _, alc97 := range conjuntosAlcanzados45[cont97] {
				if alc97 == clave97 {
					alcanzado97 = true
					break
				}
			}
			if alcanzado97 {
				v97.alcance++
				v97.pasosAlc += pasosPorBloque40[cont97]
			}
		}
		visitados97 := map[recompilador.ClaveBloque]bool{clave97: true}
		cola97 := []recompilador.ClaveBloque{clave97}
		set97 := map[string]bool{}
		for len(cola97) > 0 {
			c97 := cola97[0]
			cola97 = cola97[1:]
			if c97 != clave97 && noEmisibles38[c97] && pasosPorBloque40[c97] == 0 {
				v97.k++
				set97[grupoPorBloque38[c97]] = true
			}
			for _, suc := range bloques[c97].Sucesores {
				if bloques[suc] == nil || visitados97[suc] {
					continue
				}
				visitados97[suc] = true
				cola97 = append(cola97, suc)
			}
		}
		grupos97 := []string{}
		for _, g97 := range grupos60 {
			if set97[g97] {
				grupos97 = append(grupos97, g97)
			}
		}
		v97.patron = "{" + strings.Join(grupos97, ",") + "}"
		veintes97 = append(veintes97, v97)
	}
	// Bloques con exactamente 21 pasos propios (A98): selección por predicado
	// exacto pasosPropios==21 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veintiuno98 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veintiunos98 := []veintiuno98{}
	sumaPasosBloques98 := 0
	for _, clave98 := range lista59 {
		if pasosPorBloque40[clave98] != 21 {
			continue
		}
		sumaPasosBloques98 += 21
		v98 := veintiuno98{clave: clave98, grupo: grupoPorBloque38[clave98]}
		for _, cont98 := range contaminadosLista40 {
			alcanzado98 := false
			for _, alc98 := range conjuntosAlcanzados45[cont98] {
				if alc98 == clave98 {
					alcanzado98 = true
					break
				}
			}
			if alcanzado98 {
				v98.alcance++
				v98.pasosAlc += pasosPorBloque40[cont98]
			}
		}
		visitados98 := map[recompilador.ClaveBloque]bool{clave98: true}
		cola98 := []recompilador.ClaveBloque{clave98}
		set98 := map[string]bool{}
		for len(cola98) > 0 {
			c98 := cola98[0]
			cola98 = cola98[1:]
			if c98 != clave98 && noEmisibles38[c98] && pasosPorBloque40[c98] == 0 {
				v98.k++
				set98[grupoPorBloque38[c98]] = true
			}
			for _, suc := range bloques[c98].Sucesores {
				if bloques[suc] == nil || visitados98[suc] {
					continue
				}
				visitados98[suc] = true
				cola98 = append(cola98, suc)
			}
		}
		grupos98 := []string{}
		for _, g98 := range grupos60 {
			if set98[g98] {
				grupos98 = append(grupos98, g98)
			}
		}
		v98.patron = "{" + strings.Join(grupos98, ",") + "}"
		veintiunos98 = append(veintiunos98, v98)
	}
	// Bloques con exactamente 22 pasos propios (A99): selección por predicado
	// exacto pasosPropios==22 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veintidos99 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veintidoses99 := []veintidos99{}
	sumaPasosBloques99 := 0
	for _, clave99 := range lista59 {
		if pasosPorBloque40[clave99] != 22 {
			continue
		}
		sumaPasosBloques99 += 22
		v99 := veintidos99{clave: clave99, grupo: grupoPorBloque38[clave99]}
		for _, cont99 := range contaminadosLista40 {
			alcanzado99 := false
			for _, alc99 := range conjuntosAlcanzados45[cont99] {
				if alc99 == clave99 {
					alcanzado99 = true
					break
				}
			}
			if alcanzado99 {
				v99.alcance++
				v99.pasosAlc += pasosPorBloque40[cont99]
			}
		}
		visitados99 := map[recompilador.ClaveBloque]bool{clave99: true}
		cola99 := []recompilador.ClaveBloque{clave99}
		set99 := map[string]bool{}
		for len(cola99) > 0 {
			c99 := cola99[0]
			cola99 = cola99[1:]
			if c99 != clave99 && noEmisibles38[c99] && pasosPorBloque40[c99] == 0 {
				v99.k++
				set99[grupoPorBloque38[c99]] = true
			}
			for _, suc := range bloques[c99].Sucesores {
				if bloques[suc] == nil || visitados99[suc] {
					continue
				}
				visitados99[suc] = true
				cola99 = append(cola99, suc)
			}
		}
		grupos99 := []string{}
		for _, g99 := range grupos60 {
			if set99[g99] {
				grupos99 = append(grupos99, g99)
			}
		}
		v99.patron = "{" + strings.Join(grupos99, ",") + "}"
		veintidoses99 = append(veintidoses99, v99)
	}
	// Bloques con exactamente 23 pasos propios (A100): selección por predicado
	// exacto pasosPropios==23 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veintitres100 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veintitreses100 := []veintitres100{}
	sumaPasosBloques100 := 0
	for _, clave100 := range lista59 {
		if pasosPorBloque40[clave100] != 23 {
			continue
		}
		sumaPasosBloques100 += 23
		v100 := veintitres100{clave: clave100, grupo: grupoPorBloque38[clave100]}
		for _, cont100 := range contaminadosLista40 {
			alcanzado100 := false
			for _, alc100 := range conjuntosAlcanzados45[cont100] {
				if alc100 == clave100 {
					alcanzado100 = true
					break
				}
			}
			if alcanzado100 {
				v100.alcance++
				v100.pasosAlc += pasosPorBloque40[cont100]
			}
		}
		visitados100 := map[recompilador.ClaveBloque]bool{clave100: true}
		cola100 := []recompilador.ClaveBloque{clave100}
		set100 := map[string]bool{}
		for len(cola100) > 0 {
			c100 := cola100[0]
			cola100 = cola100[1:]
			if c100 != clave100 && noEmisibles38[c100] && pasosPorBloque40[c100] == 0 {
				v100.k++
				set100[grupoPorBloque38[c100]] = true
			}
			for _, suc := range bloques[c100].Sucesores {
				if bloques[suc] == nil || visitados100[suc] {
					continue
				}
				visitados100[suc] = true
				cola100 = append(cola100, suc)
			}
		}
		grupos100 := []string{}
		for _, g100 := range grupos60 {
			if set100[g100] {
				grupos100 = append(grupos100, g100)
			}
		}
		v100.patron = "{" + strings.Join(grupos100, ",") + "}"
		veintitreses100 = append(veintitreses100, v100)
	}
	// Bloques con exactamente 24 pasos propios (A101): selección por predicado
	// exacto pasosPropios==24 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veinticuatro101 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veinticuatros101 := []veinticuatro101{}
	sumaPasosBloques101 := 0
	for _, clave101 := range lista59 {
		if pasosPorBloque40[clave101] != 24 {
			continue
		}
		sumaPasosBloques101 += 24
		v101 := veinticuatro101{clave: clave101, grupo: grupoPorBloque38[clave101]}
		for _, cont101 := range contaminadosLista40 {
			alcanzado101 := false
			for _, alc101 := range conjuntosAlcanzados45[cont101] {
				if alc101 == clave101 {
					alcanzado101 = true
					break
				}
			}
			if alcanzado101 {
				v101.alcance++
				v101.pasosAlc += pasosPorBloque40[cont101]
			}
		}
		visitados101 := map[recompilador.ClaveBloque]bool{clave101: true}
		cola101 := []recompilador.ClaveBloque{clave101}
		set101 := map[string]bool{}
		for len(cola101) > 0 {
			c101 := cola101[0]
			cola101 = cola101[1:]
			if c101 != clave101 && noEmisibles38[c101] && pasosPorBloque40[c101] == 0 {
				v101.k++
				set101[grupoPorBloque38[c101]] = true
			}
			for _, suc := range bloques[c101].Sucesores {
				if bloques[suc] == nil || visitados101[suc] {
					continue
				}
				visitados101[suc] = true
				cola101 = append(cola101, suc)
			}
		}
		grupos101 := []string{}
		for _, g101 := range grupos60 {
			if set101[g101] {
				grupos101 = append(grupos101, g101)
			}
		}
		v101.patron = "{" + strings.Join(grupos101, ",") + "}"
		veinticuatros101 = append(veinticuatros101, v101)
	}
	// Bloques con exactamente 25 pasos propios (A102): selección por predicado
	// exacto pasosPropios==25 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veinticinco102 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veinticincoes102 := []veinticinco102{}
	sumaPasosBloques102 := 0
	for _, clave102 := range lista59 {
		if pasosPorBloque40[clave102] != 25 {
			continue
		}
		sumaPasosBloques102 += 25
		v102 := veinticinco102{clave: clave102, grupo: grupoPorBloque38[clave102]}
		for _, cont102 := range contaminadosLista40 {
			alcanzado102 := false
			for _, alc102 := range conjuntosAlcanzados45[cont102] {
				if alc102 == clave102 {
					alcanzado102 = true
					break
				}
			}
			if alcanzado102 {
				v102.alcance++
				v102.pasosAlc += pasosPorBloque40[cont102]
			}
		}
		visitados102 := map[recompilador.ClaveBloque]bool{clave102: true}
		cola102 := []recompilador.ClaveBloque{clave102}
		set102 := map[string]bool{}
		for len(cola102) > 0 {
			c102 := cola102[0]
			cola102 = cola102[1:]
			if c102 != clave102 && noEmisibles38[c102] && pasosPorBloque40[c102] == 0 {
				v102.k++
				set102[grupoPorBloque38[c102]] = true
			}
			for _, suc := range bloques[c102].Sucesores {
				if bloques[suc] == nil || visitados102[suc] {
					continue
				}
				visitados102[suc] = true
				cola102 = append(cola102, suc)
			}
		}
		grupos102 := []string{}
		for _, g102 := range grupos60 {
			if set102[g102] {
				grupos102 = append(grupos102, g102)
			}
		}
		v102.patron = "{" + strings.Join(grupos102, ",") + "}"
		veinticincoes102 = append(veinticincoes102, v102)
	}
	// Bloques con exactamente 26 pasos propios (A103): selección por predicado
	// exacto pasosPropios==26 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veintiseis103 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veintiseises103 := []veintiseis103{}
	sumaPasosBloques103 := 0
	for _, clave103 := range lista59 {
		if pasosPorBloque40[clave103] != 26 {
			continue
		}
		sumaPasosBloques103 += 26
		v103 := veintiseis103{clave: clave103, grupo: grupoPorBloque38[clave103]}
		for _, cont103 := range contaminadosLista40 {
			alcanzado103 := false
			for _, alc103 := range conjuntosAlcanzados45[cont103] {
				if alc103 == clave103 {
					alcanzado103 = true
					break
				}
			}
			if alcanzado103 {
				v103.alcance++
				v103.pasosAlc += pasosPorBloque40[cont103]
			}
		}
		visitados103 := map[recompilador.ClaveBloque]bool{clave103: true}
		cola103 := []recompilador.ClaveBloque{clave103}
		set103 := map[string]bool{}
		for len(cola103) > 0 {
			c103 := cola103[0]
			cola103 = cola103[1:]
			if c103 != clave103 && noEmisibles38[c103] && pasosPorBloque40[c103] == 0 {
				v103.k++
				set103[grupoPorBloque38[c103]] = true
			}
			for _, suc := range bloques[c103].Sucesores {
				if bloques[suc] == nil || visitados103[suc] {
					continue
				}
				visitados103[suc] = true
				cola103 = append(cola103, suc)
			}
		}
		grupos103 := []string{}
		for _, g103 := range grupos60 {
			if set103[g103] {
				grupos103 = append(grupos103, g103)
			}
		}
		v103.patron = "{" + strings.Join(grupos103, ",") + "}"
		veintiseises103 = append(veintiseises103, v103)
	}
	// Bloques con exactamente 27 pasos propios (A104): selección por predicado
	// exacto pasosPropios==27 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veintisiete104 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veintisietes104 := []veintisiete104{}
	sumaPasosBloques104 := 0
	for _, clave104 := range lista59 {
		if pasosPorBloque40[clave104] != 27 {
			continue
		}
		sumaPasosBloques104 += 27
		v104 := veintisiete104{clave: clave104, grupo: grupoPorBloque38[clave104]}
		for _, cont104 := range contaminadosLista40 {
			alcanzado104 := false
			for _, alc104 := range conjuntosAlcanzados45[cont104] {
				if alc104 == clave104 {
					alcanzado104 = true
					break
				}
			}
			if alcanzado104 {
				v104.alcance++
				v104.pasosAlc += pasosPorBloque40[cont104]
			}
		}
		visitados104 := map[recompilador.ClaveBloque]bool{clave104: true}
		cola104 := []recompilador.ClaveBloque{clave104}
		set104 := map[string]bool{}
		for len(cola104) > 0 {
			c104 := cola104[0]
			cola104 = cola104[1:]
			if c104 != clave104 && noEmisibles38[c104] && pasosPorBloque40[c104] == 0 {
				v104.k++
				set104[grupoPorBloque38[c104]] = true
			}
			for _, suc := range bloques[c104].Sucesores {
				if bloques[suc] == nil || visitados104[suc] {
					continue
				}
				visitados104[suc] = true
				cola104 = append(cola104, suc)
			}
		}
		grupos104 := []string{}
		for _, g104 := range grupos60 {
			if set104[g104] {
				grupos104 = append(grupos104, g104)
			}
		}
		v104.patron = "{" + strings.Join(grupos104, ",") + "}"
		veintisietes104 = append(veintisietes104, v104)
	}
	// Bloques con exactamente 28 pasos propios (A105): selección por predicado
	// exacto pasosPropios==28 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veintiocho105 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veintiochos105 := []veintiocho105{}
	sumaPasosBloques105 := 0
	for _, clave105 := range lista59 {
		if pasosPorBloque40[clave105] != 28 {
			continue
		}
		sumaPasosBloques105 += 28
		v105 := veintiocho105{clave: clave105, grupo: grupoPorBloque38[clave105]}
		for _, cont105 := range contaminadosLista40 {
			alcanzado105 := false
			for _, alc105 := range conjuntosAlcanzados45[cont105] {
				if alc105 == clave105 {
					alcanzado105 = true
					break
				}
			}
			if alcanzado105 {
				v105.alcance++
				v105.pasosAlc += pasosPorBloque40[cont105]
			}
		}
		visitados105 := map[recompilador.ClaveBloque]bool{clave105: true}
		cola105 := []recompilador.ClaveBloque{clave105}
		set105 := map[string]bool{}
		for len(cola105) > 0 {
			c105 := cola105[0]
			cola105 = cola105[1:]
			if c105 != clave105 && noEmisibles38[c105] && pasosPorBloque40[c105] == 0 {
				v105.k++
				set105[grupoPorBloque38[c105]] = true
			}
			for _, suc := range bloques[c105].Sucesores {
				if bloques[suc] == nil || visitados105[suc] {
					continue
				}
				visitados105[suc] = true
				cola105 = append(cola105, suc)
			}
		}
		grupos105 := []string{}
		for _, g105 := range grupos60 {
			if set105[g105] {
				grupos105 = append(grupos105, g105)
			}
		}
		v105.patron = "{" + strings.Join(grupos105, ",") + "}"
		veintiochos105 = append(veintiochos105, v105)
	}
	// Bloques con exactamente 29 pasos propios (A106): selección por predicado
	// exacto pasosPropios==29 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type veintinueve106 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	veintinueves106 := []veintinueve106{}
	sumaPasosBloques106 := 0
	for _, clave106 := range lista59 {
		if pasosPorBloque40[clave106] != 29 {
			continue
		}
		sumaPasosBloques106 += 29
		v106 := veintinueve106{clave: clave106, grupo: grupoPorBloque38[clave106]}
		for _, cont106 := range contaminadosLista40 {
			alcanzado106 := false
			for _, alc106 := range conjuntosAlcanzados45[cont106] {
				if alc106 == clave106 {
					alcanzado106 = true
					break
				}
			}
			if alcanzado106 {
				v106.alcance++
				v106.pasosAlc += pasosPorBloque40[cont106]
			}
		}
		visitados106 := map[recompilador.ClaveBloque]bool{clave106: true}
		cola106 := []recompilador.ClaveBloque{clave106}
		set106 := map[string]bool{}
		for len(cola106) > 0 {
			c106 := cola106[0]
			cola106 = cola106[1:]
			if c106 != clave106 && noEmisibles38[c106] && pasosPorBloque40[c106] == 0 {
				v106.k++
				set106[grupoPorBloque38[c106]] = true
			}
			for _, suc := range bloques[c106].Sucesores {
				if bloques[suc] == nil || visitados106[suc] {
					continue
				}
				visitados106[suc] = true
				cola106 = append(cola106, suc)
			}
		}
		grupos106 := []string{}
		for _, g106 := range grupos60 {
			if set106[g106] {
				grupos106 = append(grupos106, g106)
			}
		}
		v106.patron = "{" + strings.Join(grupos106, ",") + "}"
		veintinueves106 = append(veintinueves106, v106)
	}
	// Bloques con exactamente 30 pasos propios (A107): selección por predicado
	// exacto pasosPropios==30 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treinta107 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintas107 := []treinta107{}
	sumaPasosBloques107 := 0
	for _, clave107 := range lista59 {
		if pasosPorBloque40[clave107] != 30 {
			continue
		}
		sumaPasosBloques107 += 30
		v107 := treinta107{clave: clave107, grupo: grupoPorBloque38[clave107]}
		for _, cont107 := range contaminadosLista40 {
			alcanzado107 := false
			for _, alc107 := range conjuntosAlcanzados45[cont107] {
				if alc107 == clave107 {
					alcanzado107 = true
					break
				}
			}
			if alcanzado107 {
				v107.alcance++
				v107.pasosAlc += pasosPorBloque40[cont107]
			}
		}
		visitados107 := map[recompilador.ClaveBloque]bool{clave107: true}
		cola107 := []recompilador.ClaveBloque{clave107}
		set107 := map[string]bool{}
		for len(cola107) > 0 {
			c107 := cola107[0]
			cola107 = cola107[1:]
			if c107 != clave107 && noEmisibles38[c107] && pasosPorBloque40[c107] == 0 {
				v107.k++
				set107[grupoPorBloque38[c107]] = true
			}
			for _, suc := range bloques[c107].Sucesores {
				if bloques[suc] == nil || visitados107[suc] {
					continue
				}
				visitados107[suc] = true
				cola107 = append(cola107, suc)
			}
		}
		grupos107 := []string{}
		for _, g107 := range grupos60 {
			if set107[g107] {
				grupos107 = append(grupos107, g107)
			}
		}
		v107.patron = "{" + strings.Join(grupos107, ",") + "}"
		treintas107 = append(treintas107, v107)
	}
	// Bloques con exactamente 31 pasos propios (A108): selección por predicado
	// exacto pasosPropios==31 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treintaun108 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintauns108 := []treintaun108{}
	sumaPasosBloques108 := 0
	for _, clave108 := range lista59 {
		if pasosPorBloque40[clave108] != 31 {
			continue
		}
		sumaPasosBloques108 += 31
		v108 := treintaun108{clave: clave108, grupo: grupoPorBloque38[clave108]}
		for _, cont108 := range contaminadosLista40 {
			alcanzado108 := false
			for _, alc108 := range conjuntosAlcanzados45[cont108] {
				if alc108 == clave108 {
					alcanzado108 = true
					break
				}
			}
			if alcanzado108 {
				v108.alcance++
				v108.pasosAlc += pasosPorBloque40[cont108]
			}
		}
		visitados108 := map[recompilador.ClaveBloque]bool{clave108: true}
		cola108 := []recompilador.ClaveBloque{clave108}
		set108 := map[string]bool{}
		for len(cola108) > 0 {
			c108 := cola108[0]
			cola108 = cola108[1:]
			if c108 != clave108 && noEmisibles38[c108] && pasosPorBloque40[c108] == 0 {
				v108.k++
				set108[grupoPorBloque38[c108]] = true
			}
			for _, suc := range bloques[c108].Sucesores {
				if bloques[suc] == nil || visitados108[suc] {
					continue
				}
				visitados108[suc] = true
				cola108 = append(cola108, suc)
			}
		}
		grupos108 := []string{}
		for _, g108 := range grupos60 {
			if set108[g108] {
				grupos108 = append(grupos108, g108)
			}
		}
		v108.patron = "{" + strings.Join(grupos108, ",") + "}"
		treintauns108 = append(treintauns108, v108)
	}
	// Bloques con exactamente 32 pasos propios (A109): selección por predicado
	// exacto pasosPropios==32 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treintados109 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintadoses109 := []treintados109{}
	sumaPasosBloques109 := 0
	for _, clave109 := range lista59 {
		if pasosPorBloque40[clave109] != 32 {
			continue
		}
		sumaPasosBloques109 += 32
		v109 := treintados109{clave: clave109, grupo: grupoPorBloque38[clave109]}
		for _, cont109 := range contaminadosLista40 {
			alcanzado109 := false
			for _, alc109 := range conjuntosAlcanzados45[cont109] {
				if alc109 == clave109 {
					alcanzado109 = true
					break
				}
			}
			if alcanzado109 {
				v109.alcance++
				v109.pasosAlc += pasosPorBloque40[cont109]
			}
		}
		visitados109 := map[recompilador.ClaveBloque]bool{clave109: true}
		cola109 := []recompilador.ClaveBloque{clave109}
		set109 := map[string]bool{}
		for len(cola109) > 0 {
			c109 := cola109[0]
			cola109 = cola109[1:]
			if c109 != clave109 && noEmisibles38[c109] && pasosPorBloque40[c109] == 0 {
				v109.k++
				set109[grupoPorBloque38[c109]] = true
			}
			for _, suc := range bloques[c109].Sucesores {
				if bloques[suc] == nil || visitados109[suc] {
					continue
				}
				visitados109[suc] = true
				cola109 = append(cola109, suc)
			}
		}
		grupos109 := []string{}
		for _, g109 := range grupos60 {
			if set109[g109] {
				grupos109 = append(grupos109, g109)
			}
		}
		v109.patron = "{" + strings.Join(grupos109, ",") + "}"
		treintadoses109 = append(treintadoses109, v109)
	}
	// Bloques con exactamente 33 pasos propios (A110): selección por predicado
	// exacto pasosPropios==33 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treintatres110 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintatreses110 := []treintatres110{}
	sumaPasosBloques110 := 0
	for _, clave110 := range lista59 {
		if pasosPorBloque40[clave110] != 33 {
			continue
		}
		sumaPasosBloques110 += 33
		v110 := treintatres110{clave: clave110, grupo: grupoPorBloque38[clave110]}
		for _, cont110 := range contaminadosLista40 {
			alcanzado110 := false
			for _, alc110 := range conjuntosAlcanzados45[cont110] {
				if alc110 == clave110 {
					alcanzado110 = true
					break
				}
			}
			if alcanzado110 {
				v110.alcance++
				v110.pasosAlc += pasosPorBloque40[cont110]
			}
		}
		visitados110 := map[recompilador.ClaveBloque]bool{clave110: true}
		cola110 := []recompilador.ClaveBloque{clave110}
		set110 := map[string]bool{}
		for len(cola110) > 0 {
			c110 := cola110[0]
			cola110 = cola110[1:]
			if c110 != clave110 && noEmisibles38[c110] && pasosPorBloque40[c110] == 0 {
				v110.k++
				set110[grupoPorBloque38[c110]] = true
			}
			for _, suc := range bloques[c110].Sucesores {
				if bloques[suc] == nil || visitados110[suc] {
					continue
				}
				visitados110[suc] = true
				cola110 = append(cola110, suc)
			}
		}
		grupos110 := []string{}
		for _, g110 := range grupos60 {
			if set110[g110] {
				grupos110 = append(grupos110, g110)
			}
		}
		v110.patron = "{" + strings.Join(grupos110, ",") + "}"
		treintatreses110 = append(treintatreses110, v110)
	}
	// Bloques con exactamente 34 pasos propios (A111): selección por predicado
	// exacto pasosPropios==34 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treintacuatro111 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintacuatros111 := []treintacuatro111{}
	sumaPasosBloques111 := 0
	for _, clave111 := range lista59 {
		if pasosPorBloque40[clave111] != 34 {
			continue
		}
		sumaPasosBloques111 += 34
		v111 := treintacuatro111{clave: clave111, grupo: grupoPorBloque38[clave111]}
		for _, cont111 := range contaminadosLista40 {
			alcanzado111 := false
			for _, alc111 := range conjuntosAlcanzados45[cont111] {
				if alc111 == clave111 {
					alcanzado111 = true
					break
				}
			}
			if alcanzado111 {
				v111.alcance++
				v111.pasosAlc += pasosPorBloque40[cont111]
			}
		}
		visitados111 := map[recompilador.ClaveBloque]bool{clave111: true}
		cola111 := []recompilador.ClaveBloque{clave111}
		set111 := map[string]bool{}
		for len(cola111) > 0 {
			c111 := cola111[0]
			cola111 = cola111[1:]
			if c111 != clave111 && noEmisibles38[c111] && pasosPorBloque40[c111] == 0 {
				v111.k++
				set111[grupoPorBloque38[c111]] = true
			}
			for _, suc := range bloques[c111].Sucesores {
				if bloques[suc] == nil || visitados111[suc] {
					continue
				}
				visitados111[suc] = true
				cola111 = append(cola111, suc)
			}
		}
		grupos111 := []string{}
		for _, g111 := range grupos60 {
			if set111[g111] {
				grupos111 = append(grupos111, g111)
			}
		}
		v111.patron = "{" + strings.Join(grupos111, ",") + "}"
		treintacuatros111 = append(treintacuatros111, v111)
	}
	// Bloques con exactamente 35 pasos propios (A112): selección por predicado
	// exacto pasosPropios==35 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treintacinco112 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintacincos112 := []treintacinco112{}
	sumaPasosBloques112 := 0
	for _, clave112 := range lista59 {
		if pasosPorBloque40[clave112] != 35 {
			continue
		}
		sumaPasosBloques112 += 35
		v112 := treintacinco112{clave: clave112, grupo: grupoPorBloque38[clave112]}
		for _, cont112 := range contaminadosLista40 {
			alcanzado112 := false
			for _, alc112 := range conjuntosAlcanzados45[cont112] {
				if alc112 == clave112 {
					alcanzado112 = true
					break
				}
			}
			if alcanzado112 {
				v112.alcance++
				v112.pasosAlc += pasosPorBloque40[cont112]
			}
		}
		visitados112 := map[recompilador.ClaveBloque]bool{clave112: true}
		cola112 := []recompilador.ClaveBloque{clave112}
		set112 := map[string]bool{}
		for len(cola112) > 0 {
			c112 := cola112[0]
			cola112 = cola112[1:]
			if c112 != clave112 && noEmisibles38[c112] && pasosPorBloque40[c112] == 0 {
				v112.k++
				set112[grupoPorBloque38[c112]] = true
			}
			for _, suc := range bloques[c112].Sucesores {
				if bloques[suc] == nil || visitados112[suc] {
					continue
				}
				visitados112[suc] = true
				cola112 = append(cola112, suc)
			}
		}
		grupos112 := []string{}
		for _, g112 := range grupos60 {
			if set112[g112] {
				grupos112 = append(grupos112, g112)
			}
		}
		v112.patron = "{" + strings.Join(grupos112, ",") + "}"
		treintacincos112 = append(treintacincos112, v112)
	}
	// Bloques con exactamente 36 pasos propios (A113): selección por predicado
	// exacto pasosPropios==36 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treintaseis113 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintaseises113 := []treintaseis113{}
	sumaPasosBloques113 := 0
	for _, clave113 := range lista59 {
		if pasosPorBloque40[clave113] != 36 {
			continue
		}
		sumaPasosBloques113 += 36
		v113 := treintaseis113{clave: clave113, grupo: grupoPorBloque38[clave113]}
		for _, cont113 := range contaminadosLista40 {
			alcanzado113 := false
			for _, alc113 := range conjuntosAlcanzados45[cont113] {
				if alc113 == clave113 {
					alcanzado113 = true
					break
				}
			}
			if alcanzado113 {
				v113.alcance++
				v113.pasosAlc += pasosPorBloque40[cont113]
			}
		}
		visitados113 := map[recompilador.ClaveBloque]bool{clave113: true}
		cola113 := []recompilador.ClaveBloque{clave113}
		set113 := map[string]bool{}
		for len(cola113) > 0 {
			c113 := cola113[0]
			cola113 = cola113[1:]
			if c113 != clave113 && noEmisibles38[c113] && pasosPorBloque40[c113] == 0 {
				v113.k++
				set113[grupoPorBloque38[c113]] = true
			}
			for _, suc := range bloques[c113].Sucesores {
				if bloques[suc] == nil || visitados113[suc] {
					continue
				}
				visitados113[suc] = true
				cola113 = append(cola113, suc)
			}
		}
		grupos113 := []string{}
		for _, g113 := range grupos60 {
			if set113[g113] {
				grupos113 = append(grupos113, g113)
			}
		}
		v113.patron = "{" + strings.Join(grupos113, ",") + "}"
		treintaseises113 = append(treintaseises113, v113)
	}
	// Bloques con exactamente 37 pasos propios (A114): selección por predicado
	// exacto pasosPropios==37 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treintasiete114 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintasietes114 := []treintasiete114{}
	sumaPasosBloques114 := 0
	for _, clave114 := range lista59 {
		if pasosPorBloque40[clave114] != 37 {
			continue
		}
		sumaPasosBloques114 += 37
		v114 := treintasiete114{clave: clave114, grupo: grupoPorBloque38[clave114]}
		for _, cont114 := range contaminadosLista40 {
			alcanzado114 := false
			for _, alc114 := range conjuntosAlcanzados45[cont114] {
				if alc114 == clave114 {
					alcanzado114 = true
					break
				}
			}
			if alcanzado114 {
				v114.alcance++
				v114.pasosAlc += pasosPorBloque40[cont114]
			}
		}
		visitados114 := map[recompilador.ClaveBloque]bool{clave114: true}
		cola114 := []recompilador.ClaveBloque{clave114}
		set114 := map[string]bool{}
		for len(cola114) > 0 {
			c114 := cola114[0]
			cola114 = cola114[1:]
			if c114 != clave114 && noEmisibles38[c114] && pasosPorBloque40[c114] == 0 {
				v114.k++
				set114[grupoPorBloque38[c114]] = true
			}
			for _, suc := range bloques[c114].Sucesores {
				if bloques[suc] == nil || visitados114[suc] {
					continue
				}
				visitados114[suc] = true
				cola114 = append(cola114, suc)
			}
		}
		grupos114 := []string{}
		for _, g114 := range grupos60 {
			if set114[g114] {
				grupos114 = append(grupos114, g114)
			}
		}
		v114.patron = "{" + strings.Join(grupos114, ",") + "}"
		treintasietes114 = append(treintasietes114, v114)
	}
	// Bloques con exactamente 38 pasos propios (A115): selección por predicado
	// exacto pasosPropios==38 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treintaocho115 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintaochos115 := []treintaocho115{}
	sumaPasosBloques115 := 0
	for _, clave115 := range lista59 {
		if pasosPorBloque40[clave115] != 38 {
			continue
		}
		sumaPasosBloques115 += 38
		v115 := treintaocho115{clave: clave115, grupo: grupoPorBloque38[clave115]}
		for _, cont115 := range contaminadosLista40 {
			alcanzado115 := false
			for _, alc115 := range conjuntosAlcanzados45[cont115] {
				if alc115 == clave115 {
					alcanzado115 = true
					break
				}
			}
			if alcanzado115 {
				v115.alcance++
				v115.pasosAlc += pasosPorBloque40[cont115]
			}
		}
		visitados115 := map[recompilador.ClaveBloque]bool{clave115: true}
		cola115 := []recompilador.ClaveBloque{clave115}
		set115 := map[string]bool{}
		for len(cola115) > 0 {
			c115 := cola115[0]
			cola115 = cola115[1:]
			if c115 != clave115 && noEmisibles38[c115] && pasosPorBloque40[c115] == 0 {
				v115.k++
				set115[grupoPorBloque38[c115]] = true
			}
			for _, suc := range bloques[c115].Sucesores {
				if bloques[suc] == nil || visitados115[suc] {
					continue
				}
				visitados115[suc] = true
				cola115 = append(cola115, suc)
			}
		}
		grupos115 := []string{}
		for _, g115 := range grupos60 {
			if set115[g115] {
				grupos115 = append(grupos115, g115)
			}
		}
		v115.patron = "{" + strings.Join(grupos115, ",") + "}"
		treintaochos115 = append(treintaochos115, v115)
	}
	// Bloques con exactamente 39 pasos propios (A116): selección por predicado
	// exacto pasosPropios==39 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type treintinueve116 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	treintinueves116 := []treintinueve116{}
	sumaPasosBloques116 := 0
	for _, clave116 := range lista59 {
		if pasosPorBloque40[clave116] != 39 {
			continue
		}
		sumaPasosBloques116 += 39
		v116 := treintinueve116{clave: clave116, grupo: grupoPorBloque38[clave116]}
		for _, cont116 := range contaminadosLista40 {
			alcanzado116 := false
			for _, alc116 := range conjuntosAlcanzados45[cont116] {
				if alc116 == clave116 {
					alcanzado116 = true
					break
				}
			}
			if alcanzado116 {
				v116.alcance++
				v116.pasosAlc += pasosPorBloque40[cont116]
			}
		}
		visitados116 := map[recompilador.ClaveBloque]bool{clave116: true}
		cola116 := []recompilador.ClaveBloque{clave116}
		set116 := map[string]bool{}
		for len(cola116) > 0 {
			c116 := cola116[0]
			cola116 = cola116[1:]
			if c116 != clave116 && noEmisibles38[c116] && pasosPorBloque40[c116] == 0 {
				v116.k++
				set116[grupoPorBloque38[c116]] = true
			}
			for _, suc := range bloques[c116].Sucesores {
				if bloques[suc] == nil || visitados116[suc] {
					continue
				}
				visitados116[suc] = true
				cola116 = append(cola116, suc)
			}
		}
		grupos116 := []string{}
		for _, g116 := range grupos60 {
			if set116[g116] {
				grupos116 = append(grupos116, g116)
			}
		}
		v116.patron = "{" + strings.Join(grupos116, ",") + "}"
		treintinueves116 = append(treintinueves116, v116)
	}
	// Bloques con exactamente 40 pasos propios (A117): selección por predicado
	// exacto pasosPropios==40 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarenta117 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentas117 := []cuarenta117{}
	sumaPasosBloques117 := 0
	for _, clave117 := range lista59 {
		if pasosPorBloque40[clave117] != 40 {
			continue
		}
		sumaPasosBloques117 += 40
		v117 := cuarenta117{clave: clave117, grupo: grupoPorBloque38[clave117]}
		for _, cont117 := range contaminadosLista40 {
			alcanzado117 := false
			for _, alc117 := range conjuntosAlcanzados45[cont117] {
				if alc117 == clave117 {
					alcanzado117 = true
					break
				}
			}
			if alcanzado117 {
				v117.alcance++
				v117.pasosAlc += pasosPorBloque40[cont117]
			}
		}
		visitados117 := map[recompilador.ClaveBloque]bool{clave117: true}
		cola117 := []recompilador.ClaveBloque{clave117}
		set117 := map[string]bool{}
		for len(cola117) > 0 {
			c117 := cola117[0]
			cola117 = cola117[1:]
			if c117 != clave117 && noEmisibles38[c117] && pasosPorBloque40[c117] == 0 {
				v117.k++
				set117[grupoPorBloque38[c117]] = true
			}
			for _, suc := range bloques[c117].Sucesores {
				if bloques[suc] == nil || visitados117[suc] {
					continue
				}
				visitados117[suc] = true
				cola117 = append(cola117, suc)
			}
		}
		grupos117 := []string{}
		for _, g117 := range grupos60 {
			if set117[g117] {
				grupos117 = append(grupos117, g117)
			}
		}
		v117.patron = "{" + strings.Join(grupos117, ",") + "}"
		cuarentas117 = append(cuarentas117, v117)
	}
	// Bloques con exactamente 41 pasos propios (A118): selección por predicado
	// exacto pasosPropios==41 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarentaun118 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentauns118 := []cuarentaun118{}
	sumaPasosBloques118 := 0
	for _, clave118 := range lista59 {
		if pasosPorBloque40[clave118] != 41 {
			continue
		}
		sumaPasosBloques118 += 41
		v118 := cuarentaun118{clave: clave118, grupo: grupoPorBloque38[clave118]}
		for _, cont118 := range contaminadosLista40 {
			alcanzado118 := false
			for _, alc118 := range conjuntosAlcanzados45[cont118] {
				if alc118 == clave118 {
					alcanzado118 = true
					break
				}
			}
			if alcanzado118 {
				v118.alcance++
				v118.pasosAlc += pasosPorBloque40[cont118]
			}
		}
		visitados118 := map[recompilador.ClaveBloque]bool{clave118: true}
		cola118 := []recompilador.ClaveBloque{clave118}
		set118 := map[string]bool{}
		for len(cola118) > 0 {
			c118 := cola118[0]
			cola118 = cola118[1:]
			if c118 != clave118 && noEmisibles38[c118] && pasosPorBloque40[c118] == 0 {
				v118.k++
				set118[grupoPorBloque38[c118]] = true
			}
			for _, suc := range bloques[c118].Sucesores {
				if bloques[suc] == nil || visitados118[suc] {
					continue
				}
				visitados118[suc] = true
				cola118 = append(cola118, suc)
			}
		}
		grupos118 := []string{}
		for _, g118 := range grupos60 {
			if set118[g118] {
				grupos118 = append(grupos118, g118)
			}
		}
		v118.patron = "{" + strings.Join(grupos118, ",") + "}"
		cuarentauns118 = append(cuarentauns118, v118)
	}
	// Bloques con exactamente 42 pasos propios (A119): selección por predicado
	// exacto pasosPropios==42 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarentados119 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentadoses119 := []cuarentados119{}
	sumaPasosBloques119 := 0
	for _, clave119 := range lista59 {
		if pasosPorBloque40[clave119] != 42 {
			continue
		}
		sumaPasosBloques119 += 42
		v119 := cuarentados119{clave: clave119, grupo: grupoPorBloque38[clave119]}
		for _, cont119 := range contaminadosLista40 {
			alcanzado119 := false
			for _, alc119 := range conjuntosAlcanzados45[cont119] {
				if alc119 == clave119 {
					alcanzado119 = true
					break
				}
			}
			if alcanzado119 {
				v119.alcance++
				v119.pasosAlc += pasosPorBloque40[cont119]
			}
		}
		visitados119 := map[recompilador.ClaveBloque]bool{clave119: true}
		cola119 := []recompilador.ClaveBloque{clave119}
		set119 := map[string]bool{}
		for len(cola119) > 0 {
			c119 := cola119[0]
			cola119 = cola119[1:]
			if c119 != clave119 && noEmisibles38[c119] && pasosPorBloque40[c119] == 0 {
				v119.k++
				set119[grupoPorBloque38[c119]] = true
			}
			for _, suc := range bloques[c119].Sucesores {
				if bloques[suc] == nil || visitados119[suc] {
					continue
				}
				visitados119[suc] = true
				cola119 = append(cola119, suc)
			}
		}
		grupos119 := []string{}
		for _, g119 := range grupos60 {
			if set119[g119] {
				grupos119 = append(grupos119, g119)
			}
		}
		v119.patron = "{" + strings.Join(grupos119, ",") + "}"
		cuarentadoses119 = append(cuarentadoses119, v119)
	}
	// Bloques con exactamente 43 pasos propios (A120): selección por predicado
	// exacto pasosPropios==43 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarentaun120 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentauns120 := []cuarentaun120{}
	sumaPasosBloques120 := 0
	for _, clave120 := range lista59 {
		if pasosPorBloque40[clave120] != 43 {
			continue
		}
		sumaPasosBloques120 += 43
		v120 := cuarentaun120{clave: clave120, grupo: grupoPorBloque38[clave120]}
		for _, cont120 := range contaminadosLista40 {
			alcanzado120 := false
			for _, alc120 := range conjuntosAlcanzados45[cont120] {
				if alc120 == clave120 {
					alcanzado120 = true
					break
				}
			}
			if alcanzado120 {
				v120.alcance++
				v120.pasosAlc += pasosPorBloque40[cont120]
			}
		}
		visitados120 := map[recompilador.ClaveBloque]bool{clave120: true}
		cola120 := []recompilador.ClaveBloque{clave120}
		set120 := map[string]bool{}
		for len(cola120) > 0 {
			c120 := cola120[0]
			cola120 = cola120[1:]
			if c120 != clave120 && noEmisibles38[c120] && pasosPorBloque40[c120] == 0 {
				v120.k++
				set120[grupoPorBloque38[c120]] = true
			}
			for _, suc := range bloques[c120].Sucesores {
				if bloques[suc] == nil || visitados120[suc] {
					continue
				}
				visitados120[suc] = true
				cola120 = append(cola120, suc)
			}
		}
		grupos120 := []string{}
		for _, g120 := range grupos60 {
			if set120[g120] {
				grupos120 = append(grupos120, g120)
			}
		}
		v120.patron = "{" + strings.Join(grupos120, ",") + "}"
		cuarentauns120 = append(cuarentauns120, v120)
	}
	// Bloques con exactamente 44 pasos propios (A121): selección por predicado
	// exacto pasosPropios==44 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarentauno121 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentaunos121 := []cuarentauno121{}
	sumaPasosBloques121 := 0
	for _, clave121 := range lista59 {
		if pasosPorBloque40[clave121] != 44 {
			continue
		}
		sumaPasosBloques121 += 44
		v121 := cuarentauno121{clave: clave121, grupo: grupoPorBloque38[clave121]}
		for _, cont121 := range contaminadosLista40 {
			alcanzado121 := false
			for _, alc121 := range conjuntosAlcanzados45[cont121] {
				if alc121 == clave121 {
					alcanzado121 = true
					break
				}
			}
			if alcanzado121 {
				v121.alcance++
				v121.pasosAlc += pasosPorBloque40[cont121]
			}
		}
		visitados121 := map[recompilador.ClaveBloque]bool{clave121: true}
		cola121 := []recompilador.ClaveBloque{clave121}
		set121 := map[string]bool{}
		for len(cola121) > 0 {
			c121 := cola121[0]
			cola121 = cola121[1:]
			if c121 != clave121 && noEmisibles38[c121] && pasosPorBloque40[c121] == 0 {
				v121.k++
				set121[grupoPorBloque38[c121]] = true
			}
			for _, suc := range bloques[c121].Sucesores {
				if bloques[suc] == nil || visitados121[suc] {
					continue
				}
				visitados121[suc] = true
				cola121 = append(cola121, suc)
			}
		}
		grupos121 := []string{}
		for _, g121 := range grupos60 {
			if set121[g121] {
				grupos121 = append(grupos121, g121)
			}
		}
		v121.patron = "{" + strings.Join(grupos121, ",") + "}"
		cuarentaunos121 = append(cuarentaunos121, v121)
	}
	// Bloques con exactamente 45 pasos propios (A122): selección por predicado
	// exacto pasosPropios==45 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarentados122 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentadoses122 := []cuarentados122{}
	sumaPasosBloques122 := 0
	for _, clave122 := range lista59 {
		if pasosPorBloque40[clave122] != 45 {
			continue
		}
		sumaPasosBloques122 += 45
		v122 := cuarentados122{clave: clave122, grupo: grupoPorBloque38[clave122]}
		for _, cont122 := range contaminadosLista40 {
			alcanzado122 := false
			for _, alc122 := range conjuntosAlcanzados45[cont122] {
				if alc122 == clave122 {
					alcanzado122 = true
					break
				}
			}
			if alcanzado122 {
				v122.alcance++
				v122.pasosAlc += pasosPorBloque40[cont122]
			}
		}
		visitados122 := map[recompilador.ClaveBloque]bool{clave122: true}
		cola122 := []recompilador.ClaveBloque{clave122}
		set122 := map[string]bool{}
		for len(cola122) > 0 {
			c122 := cola122[0]
			cola122 = cola122[1:]
			if c122 != clave122 && noEmisibles38[c122] && pasosPorBloque40[c122] == 0 {
				v122.k++
				set122[grupoPorBloque38[c122]] = true
			}
			for _, suc := range bloques[c122].Sucesores {
				if bloques[suc] == nil || visitados122[suc] {
					continue
				}
				visitados122[suc] = true
				cola122 = append(cola122, suc)
			}
		}
		grupos122 := []string{}
		for _, g122 := range grupos60 {
			if set122[g122] {
				grupos122 = append(grupos122, g122)
			}
		}
		v122.patron = "{" + strings.Join(grupos122, ",") + "}"
		cuarentadoses122 = append(cuarentadoses122, v122)
	}
	// Bloques con exactamente 46 pasos propios (A123): selección por predicado
	// exacto pasosPropios==46 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarentaun123 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentauns123 := []cuarentaun123{}
	sumaPasosBloques123 := 0
	for _, clave123 := range lista59 {
		if pasosPorBloque40[clave123] != 46 {
			continue
		}
		sumaPasosBloques123 += 46
		v123 := cuarentaun123{clave: clave123, grupo: grupoPorBloque38[clave123]}
		for _, cont123 := range contaminadosLista40 {
			alcanzado123 := false
			for _, alc123 := range conjuntosAlcanzados45[cont123] {
				if alc123 == clave123 {
					alcanzado123 = true
					break
				}
			}
			if alcanzado123 {
				v123.alcance++
				v123.pasosAlc += pasosPorBloque40[cont123]
			}
		}
		visitados123 := map[recompilador.ClaveBloque]bool{clave123: true}
		cola123 := []recompilador.ClaveBloque{clave123}
		set123 := map[string]bool{}
		for len(cola123) > 0 {
			c123 := cola123[0]
			cola123 = cola123[1:]
			if c123 != clave123 && noEmisibles38[c123] && pasosPorBloque40[c123] == 0 {
				v123.k++
				set123[grupoPorBloque38[c123]] = true
			}
			for _, suc := range bloques[c123].Sucesores {
				if bloques[suc] == nil || visitados123[suc] {
					continue
				}
				visitados123[suc] = true
				cola123 = append(cola123, suc)
			}
		}
		grupos123 := []string{}
		for _, g123 := range grupos60 {
			if set123[g123] {
				grupos123 = append(grupos123, g123)
			}
		}
		v123.patron = "{" + strings.Join(grupos123, ",") + "}"
		cuarentauns123 = append(cuarentauns123, v123)
	}
	// Bloques con exactamente 47 pasos propios (A124): selección por predicado
	// exacto pasosPropios==47 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarentaun124 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentauns124 := []cuarentaun124{}
	sumaPasosBloques124 := 0
	for _, clave124 := range lista59 {
		if pasosPorBloque40[clave124] != 47 {
			continue
		}
		sumaPasosBloques124 += 47
		v124 := cuarentaun124{clave: clave124, grupo: grupoPorBloque38[clave124]}
		for _, cont124 := range contaminadosLista40 {
			alcanzado124 := false
			for _, alc124 := range conjuntosAlcanzados45[cont124] {
				if alc124 == clave124 {
					alcanzado124 = true
					break
				}
			}
			if alcanzado124 {
				v124.alcance++
				v124.pasosAlc += pasosPorBloque40[cont124]
			}
		}
		visitados124 := map[recompilador.ClaveBloque]bool{clave124: true}
		cola124 := []recompilador.ClaveBloque{clave124}
		set124 := map[string]bool{}
		for len(cola124) > 0 {
			c124 := cola124[0]
			cola124 = cola124[1:]
			if c124 != clave124 && noEmisibles38[c124] && pasosPorBloque40[c124] == 0 {
				v124.k++
				set124[grupoPorBloque38[c124]] = true
			}
			for _, suc := range bloques[c124].Sucesores {
				if bloques[suc] == nil || visitados124[suc] {
					continue
				}
				visitados124[suc] = true
				cola124 = append(cola124, suc)
			}
		}
		grupos124 := []string{}
		for _, g124 := range grupos60 {
			if set124[g124] {
				grupos124 = append(grupos124, g124)
			}
		}
		v124.patron = "{" + strings.Join(grupos124, ",") + "}"
		cuarentauns124 = append(cuarentauns124, v124)
	}
	// Bloques con exactamente 48 pasos propios (A125): selección por predicado
	// exacto pasosPropios==48 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarentaun125 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentauns125 := []cuarentaun125{}
	sumaPasosBloques125 := 0
	for _, clave125 := range lista59 {
		if pasosPorBloque40[clave125] != 48 {
			continue
		}
		sumaPasosBloques125 += 48
		v125 := cuarentaun125{clave: clave125, grupo: grupoPorBloque38[clave125]}
		for _, cont125 := range contaminadosLista40 {
			alcanzado125 := false
			for _, alc125 := range conjuntosAlcanzados45[cont125] {
				if alc125 == clave125 {
					alcanzado125 = true
					break
				}
			}
			if alcanzado125 {
				v125.alcance++
				v125.pasosAlc += pasosPorBloque40[cont125]
			}
		}
		visitados125 := map[recompilador.ClaveBloque]bool{clave125: true}
		cola125 := []recompilador.ClaveBloque{clave125}
		set125 := map[string]bool{}
		for len(cola125) > 0 {
			c125 := cola125[0]
			cola125 = cola125[1:]
			if c125 != clave125 && noEmisibles38[c125] && pasosPorBloque40[c125] == 0 {
				v125.k++
				set125[grupoPorBloque38[c125]] = true
			}
			for _, suc := range bloques[c125].Sucesores {
				if bloques[suc] == nil || visitados125[suc] {
					continue
				}
				visitados125[suc] = true
				cola125 = append(cola125, suc)
			}
		}
		grupos125 := []string{}
		for _, g125 := range grupos60 {
			if set125[g125] {
				grupos125 = append(grupos125, g125)
			}
		}
		v125.patron = "{" + strings.Join(grupos125, ",") + "}"
		cuarentauns125 = append(cuarentauns125, v125)
	}
	// Bloques con exactamente 49 pasos propios (A126): selección por predicado
	// exacto pasosPropios==49 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cuarentainueve126 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentainueves126 := []cuarentainueve126{}
	sumaPasosBloques126 := 0
	for _, clave126 := range lista59 {
		if pasosPorBloque40[clave126] != 49 {
			continue
		}
		sumaPasosBloques126 += 49
		v126 := cuarentainueve126{clave: clave126, grupo: grupoPorBloque38[clave126]}
		for _, cont126 := range contaminadosLista40 {
			alcanzado126 := false
			for _, alc126 := range conjuntosAlcanzados45[cont126] {
				if alc126 == clave126 {
					alcanzado126 = true
					break
				}
			}
			if alcanzado126 {
				v126.alcance++
				v126.pasosAlc += pasosPorBloque40[cont126]
			}
		}
		visitados126 := map[recompilador.ClaveBloque]bool{clave126: true}
		cola126 := []recompilador.ClaveBloque{clave126}
		set126 := map[string]bool{}
		for len(cola126) > 0 {
			c126 := cola126[0]
			cola126 = cola126[1:]
			if c126 != clave126 && noEmisibles38[c126] && pasosPorBloque40[c126] == 0 {
				v126.k++
				set126[grupoPorBloque38[c126]] = true
			}
			for _, suc := range bloques[c126].Sucesores {
				if bloques[suc] == nil || visitados126[suc] {
					continue
				}
				visitados126[suc] = true
				cola126 = append(cola126, suc)
			}
		}
		grupos126 := []string{}
		for _, g126 := range grupos60 {
			if set126[g126] {
				grupos126 = append(grupos126, g126)
			}
		}
		v126.patron = "{" + strings.Join(grupos126, ",") + "}"
		cuarentainueves126 = append(cuarentainueves126, v126)
	}
	// Bloques con exactamente 50 pasos propios (A127): selección por predicado
	// exacto pasosPropios==50 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuenta127 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincuentas127 := []cincuenta127{}
	sumaPasosBloques127 := 0
	for _, clave127 := range lista59 {
		if pasosPorBloque40[clave127] != 50 {
			continue
		}
		sumaPasosBloques127 += 50
		v127 := cincuenta127{clave: clave127, grupo: grupoPorBloque38[clave127]}
		for _, cont127 := range contaminadosLista40 {
			alcanzado127 := false
			for _, alc127 := range conjuntosAlcanzados45[cont127] {
				if alc127 == clave127 {
					alcanzado127 = true
					break
				}
			}
			if alcanzado127 {
				v127.alcance++
				v127.pasosAlc += pasosPorBloque40[cont127]
			}
		}
		visitados127 := map[recompilador.ClaveBloque]bool{clave127: true}
		cola127 := []recompilador.ClaveBloque{clave127}
		set127 := map[string]bool{}
		for len(cola127) > 0 {
			c127 := cola127[0]
			cola127 = cola127[1:]
			if c127 != clave127 && noEmisibles38[c127] && pasosPorBloque40[c127] == 0 {
				v127.k++
				set127[grupoPorBloque38[c127]] = true
			}
			for _, suc := range bloques[c127].Sucesores {
				if bloques[suc] == nil || visitados127[suc] {
					continue
				}
				visitados127[suc] = true
				cola127 = append(cola127, suc)
			}
		}
		grupos127 := []string{}
		for _, g127 := range grupos60 {
			if set127[g127] {
				grupos127 = append(grupos127, g127)
			}
		}
		v127.patron = "{" + strings.Join(grupos127, ",") + "}"
		cincuentas127 = append(cincuentas127, v127)
	}
	// Bloques con exactamente 51 pasos propios (A128): selección por predicado
	// exacto pasosPropios==51 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuentaun128 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cuarentauns128 := []cincuentaun128{}
	sumaPasosBloques128 := 0
	for _, clave128 := range lista59 {
		if pasosPorBloque40[clave128] != 51 {
			continue
		}
		sumaPasosBloques128 += 51
		v128 := cincuentaun128{clave: clave128, grupo: grupoPorBloque38[clave128]}
		for _, cont128 := range contaminadosLista40 {
			alcanzado128 := false
			for _, alc128 := range conjuntosAlcanzados45[cont128] {
				if alc128 == clave128 {
					alcanzado128 = true
					break
				}
			}
			if alcanzado128 {
				v128.alcance++
				v128.pasosAlc += pasosPorBloque40[cont128]
			}
		}
		visitados128 := map[recompilador.ClaveBloque]bool{clave128: true}
		cola128 := []recompilador.ClaveBloque{clave128}
		set128 := map[string]bool{}
		for len(cola128) > 0 {
			c128 := cola128[0]
			cola128 = cola128[1:]
			if c128 != clave128 && noEmisibles38[c128] && pasosPorBloque40[c128] == 0 {
				v128.k++
				set128[grupoPorBloque38[c128]] = true
			}
			for _, suc := range bloques[c128].Sucesores {
				if bloques[suc] == nil || visitados128[suc] {
					continue
				}
				visitados128[suc] = true
				cola128 = append(cola128, suc)
			}
		}
		grupos128 := []string{}
		for _, g128 := range grupos60 {
			if set128[g128] {
				grupos128 = append(grupos128, g128)
			}
		}
		v128.patron = "{" + strings.Join(grupos128, ",") + "}"
		cuarentauns128 = append(cuarentauns128, v128)
	}
	// Bloques con exactamente 52 pasos propios (A129): selección por predicado
	// exacto pasosPropios==52 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuentados129 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincuentadoses129 := []cincuentados129{}
	sumaPasosBloques129 := 0
	for _, clave129 := range lista59 {
		if pasosPorBloque40[clave129] != 52 {
			continue
		}
		sumaPasosBloques129 += 52
		v129 := cincuentados129{clave: clave129, grupo: grupoPorBloque38[clave129]}
		for _, cont129 := range contaminadosLista40 {
			alcanzado129 := false
			for _, alc129 := range conjuntosAlcanzados45[cont129] {
				if alc129 == clave129 {
					alcanzado129 = true
					break
				}
			}
			if alcanzado129 {
				v129.alcance++
				v129.pasosAlc += pasosPorBloque40[cont129]
			}
		}
		visitados129 := map[recompilador.ClaveBloque]bool{clave129: true}
		cola129 := []recompilador.ClaveBloque{clave129}
		set129 := map[string]bool{}
		for len(cola129) > 0 {
			c129 := cola129[0]
			cola129 = cola129[1:]
			if c129 != clave129 && noEmisibles38[c129] && pasosPorBloque40[c129] == 0 {
				v129.k++
				set129[grupoPorBloque38[c129]] = true
			}
			for _, suc := range bloques[c129].Sucesores {
				if bloques[suc] == nil || visitados129[suc] {
					continue
				}
				visitados129[suc] = true
				cola129 = append(cola129, suc)
			}
		}
		grupos129 := []string{}
		for _, g129 := range grupos60 {
			if set129[g129] {
				grupos129 = append(grupos129, g129)
			}
		}
		v129.patron = "{" + strings.Join(grupos129, ",") + "}"
		cincuentadoses129 = append(cincuentadoses129, v129)
	}
	// Bloques con exactamente 53 pasos propios (A130): selección por predicado
	// exacto pasosPropios==53 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuentatres130 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincuentatreses130 := []cincuentatres130{}
	sumaPasosBloques130 := 0
	for _, clave130 := range lista59 {
		if pasosPorBloque40[clave130] != 53 {
			continue
		}
		sumaPasosBloques130 += 53
		v130 := cincuentatres130{clave: clave130, grupo: grupoPorBloque38[clave130]}
		for _, cont130 := range contaminadosLista40 {
			alcanzado130 := false
			for _, alc130 := range conjuntosAlcanzados45[cont130] {
				if alc130 == clave130 {
					alcanzado130 = true
					break
				}
			}
			if alcanzado130 {
				v130.alcance++
				v130.pasosAlc += pasosPorBloque40[cont130]
			}
		}
		visitados130 := map[recompilador.ClaveBloque]bool{clave130: true}
		cola130 := []recompilador.ClaveBloque{clave130}
		set130 := map[string]bool{}
		for len(cola130) > 0 {
			c130 := cola130[0]
			cola130 = cola130[1:]
			if c130 != clave130 && noEmisibles38[c130] && pasosPorBloque40[c130] == 0 {
				v130.k++
				set130[grupoPorBloque38[c130]] = true
			}
			for _, suc := range bloques[c130].Sucesores {
				if bloques[suc] == nil || visitados130[suc] {
					continue
				}
				visitados130[suc] = true
				cola130 = append(cola130, suc)
			}
		}
		grupos130 := []string{}
		for _, g130 := range grupos60 {
			if set130[g130] {
				grupos130 = append(grupos130, g130)
			}
		}
		v130.patron = "{" + strings.Join(grupos130, ",") + "}"
		cincuentatreses130 = append(cincuentatreses130, v130)
	}
	// Bloques con exactamente 54 pasos propios (A131): selección por predicado
	// exacto pasosPropios==54 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuentacuatro131 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincuentacuatroes131 := []cincuentacuatro131{}
	sumaPasosBloques131 := 0
	for _, clave131 := range lista59 {
		if pasosPorBloque40[clave131] != 54 {
			continue
		}
		sumaPasosBloques131 += 54
		v131 := cincuentacuatro131{clave: clave131, grupo: grupoPorBloque38[clave131]}
		for _, cont131 := range contaminadosLista40 {
			alcanzado131 := false
			for _, alc131 := range conjuntosAlcanzados45[cont131] {
				if alc131 == clave131 {
					alcanzado131 = true
					break
				}
			}
			if alcanzado131 {
				v131.alcance++
				v131.pasosAlc += pasosPorBloque40[cont131]
			}
		}
		visitados131 := map[recompilador.ClaveBloque]bool{clave131: true}
		cola131 := []recompilador.ClaveBloque{clave131}
		set131 := map[string]bool{}
		for len(cola131) > 0 {
			c131 := cola131[0]
			cola131 = cola131[1:]
			if c131 != clave131 && noEmisibles38[c131] && pasosPorBloque40[c131] == 0 {
				v131.k++
				set131[grupoPorBloque38[c131]] = true
			}
			for _, suc := range bloques[c131].Sucesores {
				if bloques[suc] == nil || visitados131[suc] {
					continue
				}
				visitados131[suc] = true
				cola131 = append(cola131, suc)
			}
		}
		grupos131 := []string{}
		for _, g131 := range grupos60 {
			if set131[g131] {
				grupos131 = append(grupos131, g131)
			}
		}
		v131.patron = "{" + strings.Join(grupos131, ",") + "}"
		cincuentacuatroes131 = append(cincuentacuatroes131, v131)
	}
	// Bloques con exactamente 55 pasos propios (A132): selección por predicado
	// exacto pasosPropios==55 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuentacinco132 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincuentacincoes132 := []cincuentacinco132{}
	sumaPasosBloques132 := 0
	for _, clave132 := range lista59 {
		if pasosPorBloque40[clave132] != 55 {
			continue
		}
		sumaPasosBloques132 += 55
		v132 := cincuentacinco132{clave: clave132, grupo: grupoPorBloque38[clave132]}
		for _, cont132 := range contaminadosLista40 {
			alcanzado132 := false
			for _, alc132 := range conjuntosAlcanzados45[cont132] {
				if alc132 == clave132 {
					alcanzado132 = true
					break
				}
			}
			if alcanzado132 {
				v132.alcance++
				v132.pasosAlc += pasosPorBloque40[cont132]
			}
		}
		visitados132 := map[recompilador.ClaveBloque]bool{clave132: true}
		cola132 := []recompilador.ClaveBloque{clave132}
		set132 := map[string]bool{}
		for len(cola132) > 0 {
			c132 := cola132[0]
			cola132 = cola132[1:]
			if c132 != clave132 && noEmisibles38[c132] && pasosPorBloque40[c132] == 0 {
				v132.k++
				set132[grupoPorBloque38[c132]] = true
			}
			for _, suc := range bloques[c132].Sucesores {
				if bloques[suc] == nil || visitados132[suc] {
					continue
				}
				visitados132[suc] = true
				cola132 = append(cola132, suc)
			}
		}
		grupos132 := []string{}
		for _, g132 := range grupos60 {
			if set132[g132] {
				grupos132 = append(grupos132, g132)
			}
		}
		v132.patron = "{" + strings.Join(grupos132, ",") + "}"
		cincuentacincoes132 = append(cincuentacincoes132, v132)
	}
	// Bloques con exactamente 56 pasos propios (A133): selección por predicado
	// exacto pasosPropios==56 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuentaseis133 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincuentaseises133 := []cincuentaseis133{}
	sumaPasosBloques133 := 0
	for _, clave133 := range lista59 {
		if pasosPorBloque40[clave133] != 56 {
			continue
		}
		sumaPasosBloques133 += 56
		v133 := cincuentaseis133{clave: clave133, grupo: grupoPorBloque38[clave133]}
		for _, cont133 := range contaminadosLista40 {
			alcanzado133 := false
			for _, alc133 := range conjuntosAlcanzados45[cont133] {
				if alc133 == clave133 {
					alcanzado133 = true
					break
				}
			}
			if alcanzado133 {
				v133.alcance++
				v133.pasosAlc += pasosPorBloque40[cont133]
			}
		}
		visitados133 := map[recompilador.ClaveBloque]bool{clave133: true}
		cola133 := []recompilador.ClaveBloque{clave133}
		set133 := map[string]bool{}
		for len(cola133) > 0 {
			c133 := cola133[0]
			cola133 = cola133[1:]
			if c133 != clave133 && noEmisibles38[c133] && pasosPorBloque40[c133] == 0 {
				v133.k++
				set133[grupoPorBloque38[c133]] = true
			}
			for _, suc := range bloques[c133].Sucesores {
				if bloques[suc] == nil || visitados133[suc] {
					continue
				}
				visitados133[suc] = true
				cola133 = append(cola133, suc)
			}
		}
		grupos133 := []string{}
		for _, g133 := range grupos60 {
			if set133[g133] {
				grupos133 = append(grupos133, g133)
			}
		}
		v133.patron = "{" + strings.Join(grupos133, ",") + "}"
		cincuentaseises133 = append(cincuentaseises133, v133)
	}
	// Bloques con exactamente 57 pasos propios (A134): selección por predicado
	// exacto pasosPropios==57 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuentasiete134 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincuentasietes134 := []cincuentasiete134{}
	sumaPasosBloques134 := 0
	for _, clave134 := range lista59 {
		if pasosPorBloque40[clave134] != 57 {
			continue
		}
		sumaPasosBloques134 += 57
		v134 := cincuentasiete134{clave: clave134, grupo: grupoPorBloque38[clave134]}
		for _, cont134 := range contaminadosLista40 {
			alcanzado134 := false
			for _, alc134 := range conjuntosAlcanzados45[cont134] {
				if alc134 == clave134 {
					alcanzado134 = true
					break
				}
			}
			if alcanzado134 {
				v134.alcance++
				v134.pasosAlc += pasosPorBloque40[cont134]
			}
		}
		visitados134 := map[recompilador.ClaveBloque]bool{clave134: true}
		cola134 := []recompilador.ClaveBloque{clave134}
		set134 := map[string]bool{}
		for len(cola134) > 0 {
			c134 := cola134[0]
			cola134 = cola134[1:]
			if c134 != clave134 && noEmisibles38[c134] && pasosPorBloque40[c134] == 0 {
				v134.k++
				set134[grupoPorBloque38[c134]] = true
			}
			for _, suc := range bloques[c134].Sucesores {
				if bloques[suc] == nil || visitados134[suc] {
					continue
				}
				visitados134[suc] = true
				cola134 = append(cola134, suc)
			}
		}
		grupos134 := []string{}
		for _, g134 := range grupos60 {
			if set134[g134] {
				grupos134 = append(grupos134, g134)
			}
		}
		v134.patron = "{" + strings.Join(grupos134, ",") + "}"
		cincuentasietes134 = append(cincuentasietes134, v134)
	}
	// Bloques con exactamente 58 pasos propios (A135): selección por predicado
	// exacto pasosPropios==58 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuentaocho135 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincuentaochoses135 := []cincuentaocho135{}
	sumaPasosBloques135 := 0
	for _, clave135 := range lista59 {
		if pasosPorBloque40[clave135] != 58 {
			continue
		}
		sumaPasosBloques135 += 58
		v135 := cincuentaocho135{clave: clave135, grupo: grupoPorBloque38[clave135]}
		for _, cont135 := range contaminadosLista40 {
			alcanzado135 := false
			for _, alc135 := range conjuntosAlcanzados45[cont135] {
				if alc135 == clave135 {
					alcanzado135 = true
					break
				}
			}
			if alcanzado135 {
				v135.alcance++
				v135.pasosAlc += pasosPorBloque40[cont135]
			}
		}
		visitados135 := map[recompilador.ClaveBloque]bool{clave135: true}
		cola135 := []recompilador.ClaveBloque{clave135}
		set135 := map[string]bool{}
		for len(cola135) > 0 {
			c135 := cola135[0]
			cola135 = cola135[1:]
			if c135 != clave135 && noEmisibles38[c135] && pasosPorBloque40[c135] == 0 {
				v135.k++
				set135[grupoPorBloque38[c135]] = true
			}
			for _, suc := range bloques[c135].Sucesores {
				if bloques[suc] == nil || visitados135[suc] {
					continue
				}
				visitados135[suc] = true
				cola135 = append(cola135, suc)
			}
		}
		grupos135 := []string{}
		for _, g135 := range grupos60 {
			if set135[g135] {
				grupos135 = append(grupos135, g135)
			}
		}
		v135.patron = "{" + strings.Join(grupos135, ",") + "}"
		cincuentaochoses135 = append(cincuentaochoses135, v135)
	}
	// Bloques con exactamente 59 pasos propios (A136): selección por predicado
	// exacto pasosPropios==59 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cincuentanueve136 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cincuentanueves136 := []cincuentanueve136{}
	sumaPasosBloques136 := 0
	for _, clave136 := range lista59 {
		if pasosPorBloque40[clave136] != 59 {
			continue
		}
		sumaPasosBloques136 += 59
		v136 := cincuentanueve136{clave: clave136, grupo: grupoPorBloque38[clave136]}
		for _, cont136 := range contaminadosLista40 {
			alcanzado136 := false
			for _, alc136 := range conjuntosAlcanzados45[cont136] {
				if alc136 == clave136 {
					alcanzado136 = true
					break
				}
			}
			if alcanzado136 {
				v136.alcance++
				v136.pasosAlc += pasosPorBloque40[cont136]
			}
		}
		visitados136 := map[recompilador.ClaveBloque]bool{clave136: true}
		cola136 := []recompilador.ClaveBloque{clave136}
		set136 := map[string]bool{}
		for len(cola136) > 0 {
			c136 := cola136[0]
			cola136 = cola136[1:]
			if c136 != clave136 && noEmisibles38[c136] && pasosPorBloque40[c136] == 0 {
				v136.k++
				set136[grupoPorBloque38[c136]] = true
			}
			for _, suc := range bloques[c136].Sucesores {
				if bloques[suc] == nil || visitados136[suc] {
					continue
				}
				visitados136[suc] = true
				cola136 = append(cola136, suc)
			}
		}
		grupos136 := []string{}
		for _, g136 := range grupos60 {
			if set136[g136] {
				grupos136 = append(grupos136, g136)
			}
		}
		v136.patron = "{" + strings.Join(grupos136, ",") + "}"
		cincuentanueves136 = append(cincuentanueves136, v136)
	}
	// Bloques con exactamente 60 pasos propios (A137): selección por predicado
	// exacto pasosPropios==60 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesenta137 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentases137 := []sesenta137{}
	sumaPasosBloques137 := 0
	for _, clave137 := range lista59 {
		if pasosPorBloque40[clave137] != 60 {
			continue
		}
		sumaPasosBloques137 += 60
		v137 := sesenta137{clave: clave137, grupo: grupoPorBloque38[clave137]}
		for _, cont137 := range contaminadosLista40 {
			alcanzado137 := false
			for _, alc137 := range conjuntosAlcanzados45[cont137] {
				if alc137 == clave137 {
					alcanzado137 = true
					break
				}
			}
			if alcanzado137 {
				v137.alcance++
				v137.pasosAlc += pasosPorBloque40[cont137]
			}
		}
		visitados137 := map[recompilador.ClaveBloque]bool{clave137: true}
		cola137 := []recompilador.ClaveBloque{clave137}
		set137 := map[string]bool{}
		for len(cola137) > 0 {
			c137 := cola137[0]
			cola137 = cola137[1:]
			if c137 != clave137 && noEmisibles38[c137] && pasosPorBloque40[c137] == 0 {
				v137.k++
				set137[grupoPorBloque38[c137]] = true
			}
			for _, suc := range bloques[c137].Sucesores {
				if bloques[suc] == nil || visitados137[suc] {
					continue
				}
				visitados137[suc] = true
				cola137 = append(cola137, suc)
			}
		}
		grupos137 := []string{}
		for _, g137 := range grupos60 {
			if set137[g137] {
				grupos137 = append(grupos137, g137)
			}
		}
		v137.patron = "{" + strings.Join(grupos137, ",") + "}"
		sesentases137 = append(sesentases137, v137)
	}
	// Bloques con exactamente 61 pasos propios (A138): selección por predicado
	// exacto pasosPropios==61 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesentaun138 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentauns138 := []sesentaun138{}
	sumaPasosBloques138 := 0
	for _, clave138 := range lista59 {
		if pasosPorBloque40[clave138] != 61 {
			continue
		}
		sumaPasosBloques138 += 61
		v138 := sesentaun138{clave: clave138, grupo: grupoPorBloque38[clave138]}
		for _, cont138 := range contaminadosLista40 {
			alcanzado138 := false
			for _, alc138 := range conjuntosAlcanzados45[cont138] {
				if alc138 == clave138 {
					alcanzado138 = true
					break
				}
			}
			if alcanzado138 {
				v138.alcance++
				v138.pasosAlc += pasosPorBloque40[cont138]
			}
		}
		visitados138 := map[recompilador.ClaveBloque]bool{clave138: true}
		cola138 := []recompilador.ClaveBloque{clave138}
		set138 := map[string]bool{}
		for len(cola138) > 0 {
			c138 := cola138[0]
			cola138 = cola138[1:]
			if c138 != clave138 && noEmisibles38[c138] && pasosPorBloque40[c138] == 0 {
				v138.k++
				set138[grupoPorBloque38[c138]] = true
			}
			for _, suc := range bloques[c138].Sucesores {
				if bloques[suc] == nil || visitados138[suc] {
					continue
				}
				visitados138[suc] = true
				cola138 = append(cola138, suc)
			}
		}
		grupos138 := []string{}
		for _, g138 := range grupos60 {
			if set138[g138] {
				grupos138 = append(grupos138, g138)
			}
		}
		v138.patron = "{" + strings.Join(grupos138, ",") + "}"
		sesentauns138 = append(sesentauns138, v138)
	}
	// Bloques con exactamente 62 pasos propios (A139): selección por predicado
	// exacto pasosPropios==62 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesentados139 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentadoses139 := []sesentados139{}
	sumaPasosBloques139 := 0
	for _, clave139 := range lista59 {
		if pasosPorBloque40[clave139] != 62 {
			continue
		}
		sumaPasosBloques139 += 62
		v139 := sesentados139{clave: clave139, grupo: grupoPorBloque38[clave139]}
		for _, cont139 := range contaminadosLista40 {
			alcanzado139 := false
			for _, alc139 := range conjuntosAlcanzados45[cont139] {
				if alc139 == clave139 {
					alcanzado139 = true
					break
				}
			}
			if alcanzado139 {
				v139.alcance++
				v139.pasosAlc += pasosPorBloque40[cont139]
			}
		}
		visitados139 := map[recompilador.ClaveBloque]bool{clave139: true}
		cola139 := []recompilador.ClaveBloque{clave139}
		set139 := map[string]bool{}
		for len(cola139) > 0 {
			c139 := cola139[0]
			cola139 = cola139[1:]
			if c139 != clave139 && noEmisibles38[c139] && pasosPorBloque40[c139] == 0 {
				v139.k++
				set139[grupoPorBloque38[c139]] = true
			}
			for _, suc := range bloques[c139].Sucesores {
				if bloques[suc] == nil || visitados139[suc] {
					continue
				}
				visitados139[suc] = true
				cola139 = append(cola139, suc)
			}
		}
		grupos139 := []string{}
		for _, g139 := range grupos60 {
			if set139[g139] {
				grupos139 = append(grupos139, g139)
			}
		}
		v139.patron = "{" + strings.Join(grupos139, ",") + "}"
		sesentadoses139 = append(sesentadoses139, v139)
	}
	// Bloques con exactamente 63 pasos propios (A140): selección por predicado
	// exacto pasosPropios==63 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesentatres140 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentatreses140 := []sesentatres140{}
	sumaPasosBloques140 := 0
	for _, clave140 := range lista59 {
		if pasosPorBloque40[clave140] != 63 {
			continue
		}
		sumaPasosBloques140 += 63
		v140 := sesentatres140{clave: clave140, grupo: grupoPorBloque38[clave140]}
		for _, cont140 := range contaminadosLista40 {
			alcanzado140 := false
			for _, alc140 := range conjuntosAlcanzados45[cont140] {
				if alc140 == clave140 {
					alcanzado140 = true
					break
				}
			}
			if alcanzado140 {
				v140.alcance++
				v140.pasosAlc += pasosPorBloque40[cont140]
			}
		}
		visitados140 := map[recompilador.ClaveBloque]bool{clave140: true}
		cola140 := []recompilador.ClaveBloque{clave140}
		set140 := map[string]bool{}
		for len(cola140) > 0 {
			c140 := cola140[0]
			cola140 = cola140[1:]
			if c140 != clave140 && noEmisibles38[c140] && pasosPorBloque40[c140] == 0 {
				v140.k++
				set140[grupoPorBloque38[c140]] = true
			}
			for _, suc := range bloques[c140].Sucesores {
				if bloques[suc] == nil || visitados140[suc] {
					continue
				}
				visitados140[suc] = true
				cola140 = append(cola140, suc)
			}
		}
		grupos140 := []string{}
		for _, g140 := range grupos60 {
			if set140[g140] {
				grupos140 = append(grupos140, g140)
			}
		}
		v140.patron = "{" + strings.Join(grupos140, ",") + "}"
		sesentatreses140 = append(sesentatreses140, v140)
	}
	// Bloques con exactamente 64 pasos propios (A141): selección por predicado
	// exacto pasosPropios==64 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesentacuatro141 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentacuatroes141 := []sesentacuatro141{}
	sumaPasosBloques141 := 0
	for _, clave141 := range lista59 {
		if pasosPorBloque40[clave141] != 64 {
			continue
		}
		sumaPasosBloques141 += 64
		v141 := sesentacuatro141{clave: clave141, grupo: grupoPorBloque38[clave141]}
		for _, cont141 := range contaminadosLista40 {
			alcanzado141 := false
			for _, alc141 := range conjuntosAlcanzados45[cont141] {
				if alc141 == clave141 {
					alcanzado141 = true
					break
				}
			}
			if alcanzado141 {
				v141.alcance++
				v141.pasosAlc += pasosPorBloque40[cont141]
			}
		}
		visitados141 := map[recompilador.ClaveBloque]bool{clave141: true}
		cola141 := []recompilador.ClaveBloque{clave141}
		set141 := map[string]bool{}
		for len(cola141) > 0 {
			c141 := cola141[0]
			cola141 = cola141[1:]
			if c141 != clave141 && noEmisibles38[c141] && pasosPorBloque40[c141] == 0 {
				v141.k++
				set141[grupoPorBloque38[c141]] = true
			}
			for _, suc := range bloques[c141].Sucesores {
				if bloques[suc] == nil || visitados141[suc] {
					continue
				}
				visitados141[suc] = true
				cola141 = append(cola141, suc)
			}
		}
		grupos141 := []string{}
		for _, g141 := range grupos60 {
			if set141[g141] {
				grupos141 = append(grupos141, g141)
			}
		}
		v141.patron = "{" + strings.Join(grupos141, ",") + "}"
		sesentacuatroes141 = append(sesentacuatroes141, v141)
	}
	// Bloques con exactamente 65 pasos propios (A142): selección por predicado
	// exacto pasosPropios==65 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesentacinco142 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentacincoes142 := []sesentacinco142{}
	sumaPasosBloques142 := 0
	for _, clave142 := range lista59 {
		if pasosPorBloque40[clave142] != 65 {
			continue
		}
		sumaPasosBloques142 += 65
		v142 := sesentacinco142{clave: clave142, grupo: grupoPorBloque38[clave142]}
		for _, cont142 := range contaminadosLista40 {
			alcanzado142 := false
			for _, alc142 := range conjuntosAlcanzados45[cont142] {
				if alc142 == clave142 {
					alcanzado142 = true
					break
				}
			}
			if alcanzado142 {
				v142.alcance++
				v142.pasosAlc += pasosPorBloque40[cont142]
			}
		}
		visitados142 := map[recompilador.ClaveBloque]bool{clave142: true}
		cola142 := []recompilador.ClaveBloque{clave142}
		set142 := map[string]bool{}
		for len(cola142) > 0 {
			c142 := cola142[0]
			cola142 = cola142[1:]
			if c142 != clave142 && noEmisibles38[c142] && pasosPorBloque40[c142] == 0 {
				v142.k++
				set142[grupoPorBloque38[c142]] = true
			}
			for _, suc := range bloques[c142].Sucesores {
				if bloques[suc] == nil || visitados142[suc] {
					continue
				}
				visitados142[suc] = true
				cola142 = append(cola142, suc)
			}
		}
		grupos142 := []string{}
		for _, g142 := range grupos60 {
			if set142[g142] {
				grupos142 = append(grupos142, g142)
			}
		}
		v142.patron = "{" + strings.Join(grupos142, ",") + "}"
		sesentacincoes142 = append(sesentacincoes142, v142)
	}
	// Bloques con exactamente 66 pasos propios (A143): selección por predicado
	// exacto pasosPropios==66 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesentaseis143 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentaseises143 := []sesentaseis143{}
	sumaPasosBloques143 := 0
	for _, clave143 := range lista59 {
		if pasosPorBloque40[clave143] != 66 {
			continue
		}
		sumaPasosBloques143 += 66
		v143 := sesentaseis143{clave: clave143, grupo: grupoPorBloque38[clave143]}
		for _, cont143 := range contaminadosLista40 {
			alcanzado143 := false
			for _, alc143 := range conjuntosAlcanzados45[cont143] {
				if alc143 == clave143 {
					alcanzado143 = true
					break
				}
			}
			if alcanzado143 {
				v143.alcance++
				v143.pasosAlc += pasosPorBloque40[cont143]
			}
		}
		visitados143 := map[recompilador.ClaveBloque]bool{clave143: true}
		cola143 := []recompilador.ClaveBloque{clave143}
		set143 := map[string]bool{}
		for len(cola143) > 0 {
			c143 := cola143[0]
			cola143 = cola143[1:]
			if c143 != clave143 && noEmisibles38[c143] && pasosPorBloque40[c143] == 0 {
				v143.k++
				set143[grupoPorBloque38[c143]] = true
			}
			for _, suc := range bloques[c143].Sucesores {
				if bloques[suc] == nil || visitados143[suc] {
					continue
				}
				visitados143[suc] = true
				cola143 = append(cola143, suc)
			}
		}
		grupos143 := []string{}
		for _, g143 := range grupos60 {
			if set143[g143] {
				grupos143 = append(grupos143, g143)
			}
		}
		v143.patron = "{" + strings.Join(grupos143, ",") + "}"
		sesentaseises143 = append(sesentaseises143, v143)
	}
	// Bloques con exactamente 67 pasos propios (A144): selección por predicado
	// exacto pasosPropios==67 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesentasiete144 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentasietes144 := []sesentasiete144{}
	sumaPasosBloques144 := 0
	for _, clave144 := range lista59 {
		if pasosPorBloque40[clave144] != 67 {
			continue
		}
		sumaPasosBloques144 += 67
		v144 := sesentasiete144{clave: clave144, grupo: grupoPorBloque38[clave144]}
		for _, cont144 := range contaminadosLista40 {
			alcanzado144 := false
			for _, alc144 := range conjuntosAlcanzados45[cont144] {
				if alc144 == clave144 {
					alcanzado144 = true
					break
				}
			}
			if alcanzado144 {
				v144.alcance++
				v144.pasosAlc += pasosPorBloque40[cont144]
			}
		}
		visitados144 := map[recompilador.ClaveBloque]bool{clave144: true}
		cola144 := []recompilador.ClaveBloque{clave144}
		set144 := map[string]bool{}
		for len(cola144) > 0 {
			c144 := cola144[0]
			cola144 = cola144[1:]
			if c144 != clave144 && noEmisibles38[c144] && pasosPorBloque40[c144] == 0 {
				v144.k++
				set144[grupoPorBloque38[c144]] = true
			}
			for _, suc := range bloques[c144].Sucesores {
				if bloques[suc] == nil || visitados144[suc] {
					continue
				}
				visitados144[suc] = true
				cola144 = append(cola144, suc)
			}
		}
		grupos144 := []string{}
		for _, g144 := range grupos60 {
			if set144[g144] {
				grupos144 = append(grupos144, g144)
			}
		}
		v144.patron = "{" + strings.Join(grupos144, ",") + "}"
		sesentasietes144 = append(sesentasietes144, v144)
	}
	// Bloques con exactamente 68 pasos propios (A145): selección por predicado
	// exacto pasosPropios==68 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesentaocho145 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentaochoses145 := []sesentaocho145{}
	sumaPasosBloques145 := 0
	for _, clave145 := range lista59 {
		if pasosPorBloque40[clave145] != 68 {
			continue
		}
		sumaPasosBloques145 += 68
		v145 := sesentaocho145{clave: clave145, grupo: grupoPorBloque38[clave145]}
		for _, cont145 := range contaminadosLista40 {
			alcanzado145 := false
			for _, alc145 := range conjuntosAlcanzados45[cont145] {
				if alc145 == clave145 {
					alcanzado145 = true
					break
				}
			}
			if alcanzado145 {
				v145.alcance++
				v145.pasosAlc += pasosPorBloque40[cont145]
			}
		}
		visitados145 := map[recompilador.ClaveBloque]bool{clave145: true}
		cola145 := []recompilador.ClaveBloque{clave145}
		set145 := map[string]bool{}
		for len(cola145) > 0 {
			c145 := cola145[0]
			cola145 = cola145[1:]
			if c145 != clave145 && noEmisibles38[c145] && pasosPorBloque40[c145] == 0 {
				v145.k++
				set145[grupoPorBloque38[c145]] = true
			}
			for _, suc := range bloques[c145].Sucesores {
				if bloques[suc] == nil || visitados145[suc] {
					continue
				}
				visitados145[suc] = true
				cola145 = append(cola145, suc)
			}
		}
		grupos145 := []string{}
		for _, g145 := range grupos60 {
			if set145[g145] {
				grupos145 = append(grupos145, g145)
			}
		}
		v145.patron = "{" + strings.Join(grupos145, ",") + "}"
		sesentaochoses145 = append(sesentaochoses145, v145)
	}
	// Bloques con exactamente 69 pasos propios (A146): selección por predicado
	// exacto pasosPropios==69 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type sesentanueve146 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	sesentanueves146 := []sesentanueve146{}
	sumaPasosBloques146 := 0
	for _, clave146 := range lista59 {
		if pasosPorBloque40[clave146] != 69 {
			continue
		}
		sumaPasosBloques146 += 69
		v146 := sesentanueve146{clave: clave146, grupo: grupoPorBloque38[clave146]}
		for _, cont146 := range contaminadosLista40 {
			alcanzado146 := false
			for _, alc146 := range conjuntosAlcanzados45[cont146] {
				if alc146 == clave146 {
					alcanzado146 = true
					break
				}
			}
			if alcanzado146 {
				v146.alcance++
				v146.pasosAlc += pasosPorBloque40[cont146]
			}
		}
		visitados146 := map[recompilador.ClaveBloque]bool{clave146: true}
		cola146 := []recompilador.ClaveBloque{clave146}
		set146 := map[string]bool{}
		for len(cola146) > 0 {
			c146 := cola146[0]
			cola146 = cola146[1:]
			if c146 != clave146 && noEmisibles38[c146] && pasosPorBloque40[c146] == 0 {
				v146.k++
				set146[grupoPorBloque38[c146]] = true
			}
			for _, suc := range bloques[c146].Sucesores {
				if bloques[suc] == nil || visitados146[suc] {
					continue
				}
				visitados146[suc] = true
				cola146 = append(cola146, suc)
			}
		}
		grupos146 := []string{}
		for _, g146 := range grupos60 {
			if set146[g146] {
				grupos146 = append(grupos146, g146)
			}
		}
		v146.patron = "{" + strings.Join(grupos146, ",") + "}"
		sesentanueves146 = append(sesentanueves146, v146)
	}
	// Bloques con exactamente 70 pasos propios (A147): selección por predicado
	// exacto pasosPropios==70 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setenta147 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentases147 := []setenta147{}
	sumaPasosBloques147 := 0
	for _, clave147 := range lista59 {
		if pasosPorBloque40[clave147] != 70 {
			continue
		}
		sumaPasosBloques147 += 70
		v147 := setenta147{clave: clave147, grupo: grupoPorBloque38[clave147]}
		for _, cont147 := range contaminadosLista40 {
			alcanzado147 := false
			for _, alc147 := range conjuntosAlcanzados45[cont147] {
				if alc147 == clave147 {
					alcanzado147 = true
					break
				}
			}
			if alcanzado147 {
				v147.alcance++
				v147.pasosAlc += pasosPorBloque40[cont147]
			}
		}
		visitados147 := map[recompilador.ClaveBloque]bool{clave147: true}
		cola147 := []recompilador.ClaveBloque{clave147}
		set147 := map[string]bool{}
		for len(cola147) > 0 {
			c147 := cola147[0]
			cola147 = cola147[1:]
			if c147 != clave147 && noEmisibles38[c147] && pasosPorBloque40[c147] == 0 {
				v147.k++
				set147[grupoPorBloque38[c147]] = true
			}
			for _, suc := range bloques[c147].Sucesores {
				if bloques[suc] == nil || visitados147[suc] {
					continue
				}
				visitados147[suc] = true
				cola147 = append(cola147, suc)
			}
		}
		grupos147 := []string{}
		for _, g147 := range grupos60 {
			if set147[g147] {
				grupos147 = append(grupos147, g147)
			}
		}
		v147.patron = "{" + strings.Join(grupos147, ",") + "}"
		setentases147 = append(setentases147, v147)
	}
	// Bloques con exactamente 71 pasos propios (A148): selección por predicado
	// exacto pasosPropios==71 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setentaun148 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentauns148 := []setentaun148{}
	sumaPasosBloques148 := 0
	for _, clave148 := range lista59 {
		if pasosPorBloque40[clave148] != 71 {
			continue
		}
		sumaPasosBloques148 += 71
		v148 := setentaun148{clave: clave148, grupo: grupoPorBloque38[clave148]}
		for _, cont148 := range contaminadosLista40 {
			alcanzado148 := false
			for _, alc148 := range conjuntosAlcanzados45[cont148] {
				if alc148 == clave148 {
					alcanzado148 = true
					break
				}
			}
			if alcanzado148 {
				v148.alcance++
				v148.pasosAlc += pasosPorBloque40[cont148]
			}
		}
		visitados148 := map[recompilador.ClaveBloque]bool{clave148: true}
		cola148 := []recompilador.ClaveBloque{clave148}
		set148 := map[string]bool{}
		for len(cola148) > 0 {
			c148 := cola148[0]
			cola148 = cola148[1:]
			if c148 != clave148 && noEmisibles38[c148] && pasosPorBloque40[c148] == 0 {
				v148.k++
				set148[grupoPorBloque38[c148]] = true
			}
			for _, suc := range bloques[c148].Sucesores {
				if bloques[suc] == nil || visitados148[suc] {
					continue
				}
				visitados148[suc] = true
				cola148 = append(cola148, suc)
			}
		}
		grupos148 := []string{}
		for _, g148 := range grupos60 {
			if set148[g148] {
				grupos148 = append(grupos148, g148)
			}
		}
		v148.patron = "{" + strings.Join(grupos148, ",") + "}"
		setentauns148 = append(setentauns148, v148)
	}
	// Bloques con exactamente 72 pasos propios (A149): selección por predicado
	// exacto pasosPropios==72 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setentados149 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentadoses149 := []setentados149{}
	sumaPasosBloques149 := 0
	for _, clave149 := range lista59 {
		if pasosPorBloque40[clave149] != 72 {
			continue
		}
		sumaPasosBloques149 += 72
		v149 := setentados149{clave: clave149, grupo: grupoPorBloque38[clave149]}
		for _, cont149 := range contaminadosLista40 {
			alcanzado149 := false
			for _, alc149 := range conjuntosAlcanzados45[cont149] {
				if alc149 == clave149 {
					alcanzado149 = true
					break
				}
			}
			if alcanzado149 {
				v149.alcance++
				v149.pasosAlc += pasosPorBloque40[cont149]
			}
		}
		visitados149 := map[recompilador.ClaveBloque]bool{clave149: true}
		cola149 := []recompilador.ClaveBloque{clave149}
		set149 := map[string]bool{}
		for len(cola149) > 0 {
			c149 := cola149[0]
			cola149 = cola149[1:]
			if c149 != clave149 && noEmisibles38[c149] && pasosPorBloque40[c149] == 0 {
				v149.k++
				set149[grupoPorBloque38[c149]] = true
			}
			for _, suc := range bloques[c149].Sucesores {
				if bloques[suc] == nil || visitados149[suc] {
					continue
				}
				visitados149[suc] = true
				cola149 = append(cola149, suc)
			}
		}
		grupos149 := []string{}
		for _, g149 := range grupos60 {
			if set149[g149] {
				grupos149 = append(grupos149, g149)
			}
		}
		v149.patron = "{" + strings.Join(grupos149, ",") + "}"
		setentadoses149 = append(setentadoses149, v149)
	}
	// Bloques con exactamente 73 pasos propios (A150): selección por predicado
	// exacto pasosPropios==73 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setentatres150 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentatreses150 := []setentatres150{}
	sumaPasosBloques150 := 0
	for _, clave150 := range lista59 {
		if pasosPorBloque40[clave150] != 73 {
			continue
		}
		sumaPasosBloques150 += 73
		v150 := setentatres150{clave: clave150, grupo: grupoPorBloque38[clave150]}
		for _, cont150 := range contaminadosLista40 {
			alcanzado150 := false
			for _, alc150 := range conjuntosAlcanzados45[cont150] {
				if alc150 == clave150 {
					alcanzado150 = true
					break
				}
			}
			if alcanzado150 {
				v150.alcance++
				v150.pasosAlc += pasosPorBloque40[cont150]
			}
		}
		visitados150 := map[recompilador.ClaveBloque]bool{clave150: true}
		cola150 := []recompilador.ClaveBloque{clave150}
		set150 := map[string]bool{}
		for len(cola150) > 0 {
			c150 := cola150[0]
			cola150 = cola150[1:]
			if c150 != clave150 && noEmisibles38[c150] && pasosPorBloque40[c150] == 0 {
				v150.k++
				set150[grupoPorBloque38[c150]] = true
			}
			for _, suc := range bloques[c150].Sucesores {
				if bloques[suc] == nil || visitados150[suc] {
					continue
				}
				visitados150[suc] = true
				cola150 = append(cola150, suc)
			}
		}
		grupos150 := []string{}
		for _, g150 := range grupos60 {
			if set150[g150] {
				grupos150 = append(grupos150, g150)
			}
		}
		v150.patron = "{" + strings.Join(grupos150, ",") + "}"
		setentatreses150 = append(setentatreses150, v150)
	}
	// Bloques con exactamente 74 pasos propios (A151): selección por predicado
	// exacto pasosPropios==74 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setentacuatro151 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentacuatroes151 := []setentacuatro151{}
	sumaPasosBloques151 := 0
	for _, clave151 := range lista59 {
		if pasosPorBloque40[clave151] != 74 {
			continue
		}
		sumaPasosBloques151 += 74
		v151 := setentacuatro151{clave: clave151, grupo: grupoPorBloque38[clave151]}
		for _, cont151 := range contaminadosLista40 {
			alcanzado151 := false
			for _, alc151 := range conjuntosAlcanzados45[cont151] {
				if alc151 == clave151 {
					alcanzado151 = true
					break
				}
			}
			if alcanzado151 {
				v151.alcance++
				v151.pasosAlc += pasosPorBloque40[cont151]
			}
		}
		visitados151 := map[recompilador.ClaveBloque]bool{clave151: true}
		cola151 := []recompilador.ClaveBloque{clave151}
		set151 := map[string]bool{}
		for len(cola151) > 0 {
			c151 := cola151[0]
			cola151 = cola151[1:]
			if c151 != clave151 && noEmisibles38[c151] && pasosPorBloque40[c151] == 0 {
				v151.k++
				set151[grupoPorBloque38[c151]] = true
			}
			for _, suc := range bloques[c151].Sucesores {
				if bloques[suc] == nil || visitados151[suc] {
					continue
				}
				visitados151[suc] = true
				cola151 = append(cola151, suc)
			}
		}
		grupos151 := []string{}
		for _, g151 := range grupos60 {
			if set151[g151] {
				grupos151 = append(grupos151, g151)
			}
		}
		v151.patron = "{" + strings.Join(grupos151, ",") + "}"
		setentacuatroes151 = append(setentacuatroes151, v151)
	}
	// Bloques con exactamente 75 pasos propios (A152): selección por predicado
	// exacto pasosPropios==75 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setentacinco152 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentacincoes152 := []setentacinco152{}
	sumaPasosBloques152 := 0
	for _, clave152 := range lista59 {
		if pasosPorBloque40[clave152] != 75 {
			continue
		}
		sumaPasosBloques152 += 75
		v152 := setentacinco152{clave: clave152, grupo: grupoPorBloque38[clave152]}
		for _, cont152 := range contaminadosLista40 {
			alcanzado152 := false
			for _, alc152 := range conjuntosAlcanzados45[cont152] {
				if alc152 == clave152 {
					alcanzado152 = true
					break
				}
			}
			if alcanzado152 {
				v152.alcance++
				v152.pasosAlc += pasosPorBloque40[cont152]
			}
		}
		visitados152 := map[recompilador.ClaveBloque]bool{clave152: true}
		cola152 := []recompilador.ClaveBloque{clave152}
		set152 := map[string]bool{}
		for len(cola152) > 0 {
			c152 := cola152[0]
			cola152 = cola152[1:]
			if c152 != clave152 && noEmisibles38[c152] && pasosPorBloque40[c152] == 0 {
				v152.k++
				set152[grupoPorBloque38[c152]] = true
			}
			for _, suc := range bloques[c152].Sucesores {
				if bloques[suc] == nil || visitados152[suc] {
					continue
				}
				visitados152[suc] = true
				cola152 = append(cola152, suc)
			}
		}
		grupos152 := []string{}
		for _, g152 := range grupos60 {
			if set152[g152] {
				grupos152 = append(grupos152, g152)
			}
		}
		v152.patron = "{" + strings.Join(grupos152, ",") + "}"
		setentacincoes152 = append(setentacincoes152, v152)
	}
	// Bloques con exactamente 76 pasos propios (A153): selección por predicado
	// exacto pasosPropios==76 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setentaseis153 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentaseises153 := []setentaseis153{}
	sumaPasosBloques153 := 0
	for _, clave153 := range lista59 {
		if pasosPorBloque40[clave153] != 76 {
			continue
		}
		sumaPasosBloques153 += 76
		v153 := setentaseis153{clave: clave153, grupo: grupoPorBloque38[clave153]}
		for _, cont153 := range contaminadosLista40 {
			alcanzado153 := false
			for _, alc153 := range conjuntosAlcanzados45[cont153] {
				if alc153 == clave153 {
					alcanzado153 = true
					break
				}
			}
			if alcanzado153 {
				v153.alcance++
				v153.pasosAlc += pasosPorBloque40[cont153]
			}
		}
		visitados153 := map[recompilador.ClaveBloque]bool{clave153: true}
		cola153 := []recompilador.ClaveBloque{clave153}
		set153 := map[string]bool{}
		for len(cola153) > 0 {
			c153 := cola153[0]
			cola153 = cola153[1:]
			if c153 != clave153 && noEmisibles38[c153] && pasosPorBloque40[c153] == 0 {
				v153.k++
				set153[grupoPorBloque38[c153]] = true
			}
			for _, suc := range bloques[c153].Sucesores {
				if bloques[suc] == nil || visitados153[suc] {
					continue
				}
				visitados153[suc] = true
				cola153 = append(cola153, suc)
			}
		}
		grupos153 := []string{}
		for _, g153 := range grupos60 {
			if set153[g153] {
				grupos153 = append(grupos153, g153)
			}
		}
		v153.patron = "{" + strings.Join(grupos153, ",") + "}"
		setentaseises153 = append(setentaseises153, v153)
	}
	// Bloques con exactamente 77 pasos propios (A154): selección por predicado
	// exacto pasosPropios==77 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setentasiete154 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentasietes154 := []setentasiete154{}
	sumaPasosBloques154 := 0
	for _, clave154 := range lista59 {
		if pasosPorBloque40[clave154] != 77 {
			continue
		}
		sumaPasosBloques154 += 77
		v154 := setentasiete154{clave: clave154, grupo: grupoPorBloque38[clave154]}
		for _, cont154 := range contaminadosLista40 {
			alcanzado154 := false
			for _, alc154 := range conjuntosAlcanzados45[cont154] {
				if alc154 == clave154 {
					alcanzado154 = true
					break
				}
			}
			if alcanzado154 {
				v154.alcance++
				v154.pasosAlc += pasosPorBloque40[cont154]
			}
		}
		visitados154 := map[recompilador.ClaveBloque]bool{clave154: true}
		cola154 := []recompilador.ClaveBloque{clave154}
		set154 := map[string]bool{}
		for len(cola154) > 0 {
			c154 := cola154[0]
			cola154 = cola154[1:]
			if c154 != clave154 && noEmisibles38[c154] && pasosPorBloque40[c154] == 0 {
				v154.k++
				set154[grupoPorBloque38[c154]] = true
			}
			for _, suc := range bloques[c154].Sucesores {
				if bloques[suc] == nil || visitados154[suc] {
					continue
				}
				visitados154[suc] = true
				cola154 = append(cola154, suc)
			}
		}
		grupos154 := []string{}
		for _, g154 := range grupos60 {
			if set154[g154] {
				grupos154 = append(grupos154, g154)
			}
		}
		v154.patron = "{" + strings.Join(grupos154, ",") + "}"
		setentasietes154 = append(setentasietes154, v154)
	}
	// Bloques con exactamente 78 pasos propios (A155): selección por predicado
	// exacto pasosPropios==78 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setentaocho155 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentaochoses155 := []setentaocho155{}
	sumaPasosBloques155 := 0
	for _, clave155 := range lista59 {
		if pasosPorBloque40[clave155] != 78 {
			continue
		}
		sumaPasosBloques155 += 78
		v155 := setentaocho155{clave: clave155, grupo: grupoPorBloque38[clave155]}
		for _, cont155 := range contaminadosLista40 {
			alcanzado155 := false
			for _, alc155 := range conjuntosAlcanzados45[cont155] {
				if alc155 == clave155 {
					alcanzado155 = true
					break
				}
			}
			if alcanzado155 {
				v155.alcance++
				v155.pasosAlc += pasosPorBloque40[cont155]
			}
		}
		visitados155 := map[recompilador.ClaveBloque]bool{clave155: true}
		cola155 := []recompilador.ClaveBloque{clave155}
		set155 := map[string]bool{}
		for len(cola155) > 0 {
			c155 := cola155[0]
			cola155 = cola155[1:]
			if c155 != clave155 && noEmisibles38[c155] && pasosPorBloque40[c155] == 0 {
				v155.k++
				set155[grupoPorBloque38[c155]] = true
			}
			for _, suc := range bloques[c155].Sucesores {
				if bloques[suc] == nil || visitados155[suc] {
					continue
				}
				visitados155[suc] = true
				cola155 = append(cola155, suc)
			}
		}
		grupos155 := []string{}
		for _, g155 := range grupos60 {
			if set155[g155] {
				grupos155 = append(grupos155, g155)
			}
		}
		v155.patron = "{" + strings.Join(grupos155, ",") + "}"
		setentaochoses155 = append(setentaochoses155, v155)
	}
	// Bloques con exactamente 79 pasos propios (A156): selección por predicado
	// exacto pasosPropios==79 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type setentanueve156 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	setentanueves156 := []setentanueve156{}
	sumaPasosBloques156 := 0
	for _, clave156 := range lista59 {
		if pasosPorBloque40[clave156] != 79 {
			continue
		}
		sumaPasosBloques156 += 79
		v156 := setentanueve156{clave: clave156, grupo: grupoPorBloque38[clave156]}
		for _, cont156 := range contaminadosLista40 {
			alcanzado156 := false
			for _, alc156 := range conjuntosAlcanzados45[cont156] {
				if alc156 == clave156 {
					alcanzado156 = true
					break
				}
			}
			if alcanzado156 {
				v156.alcance++
				v156.pasosAlc += pasosPorBloque40[cont156]
			}
		}
		visitados156 := map[recompilador.ClaveBloque]bool{clave156: true}
		cola156 := []recompilador.ClaveBloque{clave156}
		set156 := map[string]bool{}
		for len(cola156) > 0 {
			c156 := cola156[0]
			cola156 = cola156[1:]
			if c156 != clave156 && noEmisibles38[c156] && pasosPorBloque40[c156] == 0 {
				v156.k++
				set156[grupoPorBloque38[c156]] = true
			}
			for _, suc := range bloques[c156].Sucesores {
				if bloques[suc] == nil || visitados156[suc] {
					continue
				}
				visitados156[suc] = true
				cola156 = append(cola156, suc)
			}
		}
		grupos156 := []string{}
		for _, g156 := range grupos60 {
			if set156[g156] {
				grupos156 = append(grupos156, g156)
			}
		}
		v156.patron = "{" + strings.Join(grupos156, ",") + "}"
		setentanueves156 = append(setentanueves156, v156)
	}
	// Bloques con exactamente 80 pasos propios (A157): selección por predicado
	// exacto pasosPropios==80 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochenta157 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentases157 := []ochenta157{}
	sumaPasosBloques157 := 0
	for _, clave157 := range lista59 {
		if pasosPorBloque40[clave157] != 80 {
			continue
		}
		sumaPasosBloques157 += 80
		v157 := ochenta157{clave: clave157, grupo: grupoPorBloque38[clave157]}
		for _, cont157 := range contaminadosLista40 {
			alcanzado157 := false
			for _, alc157 := range conjuntosAlcanzados45[cont157] {
				if alc157 == clave157 {
					alcanzado157 = true
					break
				}
			}
			if alcanzado157 {
				v157.alcance++
				v157.pasosAlc += pasosPorBloque40[cont157]
			}
		}
		visitados157 := map[recompilador.ClaveBloque]bool{clave157: true}
		cola157 := []recompilador.ClaveBloque{clave157}
		set157 := map[string]bool{}
		for len(cola157) > 0 {
			c157 := cola157[0]
			cola157 = cola157[1:]
			if c157 != clave157 && noEmisibles38[c157] && pasosPorBloque40[c157] == 0 {
				v157.k++
				set157[grupoPorBloque38[c157]] = true
			}
			for _, suc := range bloques[c157].Sucesores {
				if bloques[suc] == nil || visitados157[suc] {
					continue
				}
				visitados157[suc] = true
				cola157 = append(cola157, suc)
			}
		}
		grupos157 := []string{}
		for _, g157 := range grupos60 {
			if set157[g157] {
				grupos157 = append(grupos157, g157)
			}
		}
		v157.patron = "{" + strings.Join(grupos157, ",") + "}"
		ochentases157 = append(ochentases157, v157)
	}
	// Bloques con exactamente 81 pasos propios (A158): selección por predicado
	// exacto pasosPropios==81 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochentaun158 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentauns158 := []ochentaun158{}
	sumaPasosBloques158 := 0
	for _, clave158 := range lista59 {
		if pasosPorBloque40[clave158] != 81 {
			continue
		}
		sumaPasosBloques158 += 81
		v158 := ochentaun158{clave: clave158, grupo: grupoPorBloque38[clave158]}
		for _, cont158 := range contaminadosLista40 {
			alcanzado158 := false
			for _, alc158 := range conjuntosAlcanzados45[cont158] {
				if alc158 == clave158 {
					alcanzado158 = true
					break
				}
			}
			if alcanzado158 {
				v158.alcance++
				v158.pasosAlc += pasosPorBloque40[cont158]
			}
		}
		visitados158 := map[recompilador.ClaveBloque]bool{clave158: true}
		cola158 := []recompilador.ClaveBloque{clave158}
		set158 := map[string]bool{}
		for len(cola158) > 0 {
			c158 := cola158[0]
			cola158 = cola158[1:]
			if c158 != clave158 && noEmisibles38[c158] && pasosPorBloque40[c158] == 0 {
				v158.k++
				set158[grupoPorBloque38[c158]] = true
			}
			for _, suc := range bloques[c158].Sucesores {
				if bloques[suc] == nil || visitados158[suc] {
					continue
				}
				visitados158[suc] = true
				cola158 = append(cola158, suc)
			}
		}
		grupos158 := []string{}
		for _, g158 := range grupos60 {
			if set158[g158] {
				grupos158 = append(grupos158, g158)
			}
		}
		v158.patron = "{" + strings.Join(grupos158, ",") + "}"
		ochentauns158 = append(ochentauns158, v158)
	}
	// Bloques con exactamente 82 pasos propios (A159): selección por predicado
	// exacto pasosPropios==82 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochentados159 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentadoses159 := []ochentados159{}
	sumaPasosBloques159 := 0
	for _, clave159 := range lista59 {
		if pasosPorBloque40[clave159] != 82 {
			continue
		}
		sumaPasosBloques159 += 82
		v159 := ochentados159{clave: clave159, grupo: grupoPorBloque38[clave159]}
		for _, cont159 := range contaminadosLista40 {
			alcanzado159 := false
			for _, alc159 := range conjuntosAlcanzados45[cont159] {
				if alc159 == clave159 {
					alcanzado159 = true
					break
				}
			}
			if alcanzado159 {
				v159.alcance++
				v159.pasosAlc += pasosPorBloque40[cont159]
			}
		}
		visitados159 := map[recompilador.ClaveBloque]bool{clave159: true}
		cola159 := []recompilador.ClaveBloque{clave159}
		set159 := map[string]bool{}
		for len(cola159) > 0 {
			c159 := cola159[0]
			cola159 = cola159[1:]
			if c159 != clave159 && noEmisibles38[c159] && pasosPorBloque40[c159] == 0 {
				v159.k++
				set159[grupoPorBloque38[c159]] = true
			}
			for _, suc := range bloques[c159].Sucesores {
				if bloques[suc] == nil || visitados159[suc] {
					continue
				}
				visitados159[suc] = true
				cola159 = append(cola159, suc)
			}
		}
		grupos159 := []string{}
		for _, g159 := range grupos60 {
			if set159[g159] {
				grupos159 = append(grupos159, g159)
			}
		}
		v159.patron = "{" + strings.Join(grupos159, ",") + "}"
		ochentadoses159 = append(ochentadoses159, v159)
	}
	// Bloques con exactamente 83 pasos propios (A160): selección por predicado
	// exacto pasosPropios==83 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochentatres160 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentatreses160 := []ochentatres160{}
	sumaPasosBloques160 := 0
	for _, clave160 := range lista59 {
		if pasosPorBloque40[clave160] != 83 {
			continue
		}
		sumaPasosBloques160 += 83
		v160 := ochentatres160{clave: clave160, grupo: grupoPorBloque38[clave160]}
		for _, cont160 := range contaminadosLista40 {
			alcanzado160 := false
			for _, alc160 := range conjuntosAlcanzados45[cont160] {
				if alc160 == clave160 {
					alcanzado160 = true
					break
				}
			}
			if alcanzado160 {
				v160.alcance++
				v160.pasosAlc += pasosPorBloque40[cont160]
			}
		}
		visitados160 := map[recompilador.ClaveBloque]bool{clave160: true}
		cola160 := []recompilador.ClaveBloque{clave160}
		set160 := map[string]bool{}
		for len(cola160) > 0 {
			c160 := cola160[0]
			cola160 = cola160[1:]
			if c160 != clave160 && noEmisibles38[c160] && pasosPorBloque40[c160] == 0 {
				v160.k++
				set160[grupoPorBloque38[c160]] = true
			}
			for _, suc := range bloques[c160].Sucesores {
				if bloques[suc] == nil || visitados160[suc] {
					continue
				}
				visitados160[suc] = true
				cola160 = append(cola160, suc)
			}
		}
		grupos160 := []string{}
		for _, g160 := range grupos60 {
			if set160[g160] {
				grupos160 = append(grupos160, g160)
			}
		}
		v160.patron = "{" + strings.Join(grupos160, ",") + "}"
		ochentatreses160 = append(ochentatreses160, v160)
	}
	// Bloques con exactamente 84 pasos propios (A161): selección por predicado
	// exacto pasosPropios==84 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochentacuatro161 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentacuatroes161 := []ochentacuatro161{}
	sumaPasosBloques161 := 0
	for _, clave161 := range lista59 {
		if pasosPorBloque40[clave161] != 84 {
			continue
		}
		sumaPasosBloques161 += 84
		v161 := ochentacuatro161{clave: clave161, grupo: grupoPorBloque38[clave161]}
		for _, cont161 := range contaminadosLista40 {
			alcanzado161 := false
			for _, alc161 := range conjuntosAlcanzados45[cont161] {
				if alc161 == clave161 {
					alcanzado161 = true
					break
				}
			}
			if alcanzado161 {
				v161.alcance++
				v161.pasosAlc += pasosPorBloque40[cont161]
			}
		}
		visitados161 := map[recompilador.ClaveBloque]bool{clave161: true}
		cola161 := []recompilador.ClaveBloque{clave161}
		set161 := map[string]bool{}
		for len(cola161) > 0 {
			c161 := cola161[0]
			cola161 = cola161[1:]
			if c161 != clave161 && noEmisibles38[c161] && pasosPorBloque40[c161] == 0 {
				v161.k++
				set161[grupoPorBloque38[c161]] = true
			}
			for _, suc := range bloques[c161].Sucesores {
				if bloques[suc] == nil || visitados161[suc] {
					continue
				}
				visitados161[suc] = true
				cola161 = append(cola161, suc)
			}
		}
		grupos161 := []string{}
		for _, g161 := range grupos60 {
			if set161[g161] {
				grupos161 = append(grupos161, g161)
			}
		}
		v161.patron = "{" + strings.Join(grupos161, ",") + "}"
		ochentacuatroes161 = append(ochentacuatroes161, v161)
	}
	// Bloques con exactamente 85 pasos propios (A162): selección por predicado
	// exacto pasosPropios==85 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochentacinco162 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentacincoes162 := []ochentacinco162{}
	sumaPasosBloques162 := 0
	for _, clave162 := range lista59 {
		if pasosPorBloque40[clave162] != 85 {
			continue
		}
		sumaPasosBloques162 += 85
		v162 := ochentacinco162{clave: clave162, grupo: grupoPorBloque38[clave162]}
		for _, cont162 := range contaminadosLista40 {
			alcanzado162 := false
			for _, alc162 := range conjuntosAlcanzados45[cont162] {
				if alc162 == clave162 {
					alcanzado162 = true
					break
				}
			}
			if alcanzado162 {
				v162.alcance++
				v162.pasosAlc += pasosPorBloque40[cont162]
			}
		}
		visitados162 := map[recompilador.ClaveBloque]bool{clave162: true}
		cola162 := []recompilador.ClaveBloque{clave162}
		set162 := map[string]bool{}
		for len(cola162) > 0 {
			c162 := cola162[0]
			cola162 = cola162[1:]
			if c162 != clave162 && noEmisibles38[c162] && pasosPorBloque40[c162] == 0 {
				v162.k++
				set162[grupoPorBloque38[c162]] = true
			}
			for _, suc := range bloques[c162].Sucesores {
				if bloques[suc] == nil || visitados162[suc] {
					continue
				}
				visitados162[suc] = true
				cola162 = append(cola162, suc)
			}
		}
		grupos162 := []string{}
		for _, g162 := range grupos60 {
			if set162[g162] {
				grupos162 = append(grupos162, g162)
			}
		}
		v162.patron = "{" + strings.Join(grupos162, ",") + "}"
		ochentacincoes162 = append(ochentacincoes162, v162)
	}
	// Bloques con exactamente 86 pasos propios (A163): selección por predicado
	// exacto pasosPropios==86 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochentaseis163 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentaseises163 := []ochentaseis163{}
	sumaPasosBloques163 := 0
	for _, clave163 := range lista59 {
		if pasosPorBloque40[clave163] != 86 {
			continue
		}
		sumaPasosBloques163 += 86
		v163 := ochentaseis163{clave: clave163, grupo: grupoPorBloque38[clave163]}
		for _, cont163 := range contaminadosLista40 {
			alcanzado163 := false
			for _, alc163 := range conjuntosAlcanzados45[cont163] {
				if alc163 == clave163 {
					alcanzado163 = true
					break
				}
			}
			if alcanzado163 {
				v163.alcance++
				v163.pasosAlc += pasosPorBloque40[cont163]
			}
		}
		visitados163 := map[recompilador.ClaveBloque]bool{clave163: true}
		cola163 := []recompilador.ClaveBloque{clave163}
		set163 := map[string]bool{}
		for len(cola163) > 0 {
			c163 := cola163[0]
			cola163 = cola163[1:]
			if c163 != clave163 && noEmisibles38[c163] && pasosPorBloque40[c163] == 0 {
				v163.k++
				set163[grupoPorBloque38[c163]] = true
			}
			for _, suc := range bloques[c163].Sucesores {
				if bloques[suc] == nil || visitados163[suc] {
					continue
				}
				visitados163[suc] = true
				cola163 = append(cola163, suc)
			}
		}
		grupos163 := []string{}
		for _, g163 := range grupos60 {
			if set163[g163] {
				grupos163 = append(grupos163, g163)
			}
		}
		v163.patron = "{" + strings.Join(grupos163, ",") + "}"
		ochentaseises163 = append(ochentaseises163, v163)
	}
	// Bloques con exactamente 87 pasos propios (A164): selección por predicado
	// exacto pasosPropios==87 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochentasiete164 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentasietes164 := []ochentasiete164{}
	sumaPasosBloques164 := 0
	for _, clave164 := range lista59 {
		if pasosPorBloque40[clave164] != 87 {
			continue
		}
		sumaPasosBloques164 += 87
		v164 := ochentasiete164{clave: clave164, grupo: grupoPorBloque38[clave164]}
		for _, cont164 := range contaminadosLista40 {
			alcanzado164 := false
			for _, alc164 := range conjuntosAlcanzados45[cont164] {
				if alc164 == clave164 {
					alcanzado164 = true
					break
				}
			}
			if alcanzado164 {
				v164.alcance++
				v164.pasosAlc += pasosPorBloque40[cont164]
			}
		}
		visitados164 := map[recompilador.ClaveBloque]bool{clave164: true}
		cola164 := []recompilador.ClaveBloque{clave164}
		set164 := map[string]bool{}
		for len(cola164) > 0 {
			c164 := cola164[0]
			cola164 = cola164[1:]
			if c164 != clave164 && noEmisibles38[c164] && pasosPorBloque40[c164] == 0 {
				v164.k++
				set164[grupoPorBloque38[c164]] = true
			}
			for _, suc := range bloques[c164].Sucesores {
				if bloques[suc] == nil || visitados164[suc] {
					continue
				}
				visitados164[suc] = true
				cola164 = append(cola164, suc)
			}
		}
		grupos164 := []string{}
		for _, g164 := range grupos60 {
			if set164[g164] {
				grupos164 = append(grupos164, g164)
			}
		}
		v164.patron = "{" + strings.Join(grupos164, ",") + "}"
		ochentasietes164 = append(ochentasietes164, v164)
	}
	// Bloques con exactamente 88 pasos propios (A165): selección por predicado
	// exacto pasosPropios==88 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochentaocho165 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentaochoses165 := []ochentaocho165{}
	sumaPasosBloques165 := 0
	for _, clave165 := range lista59 {
		if pasosPorBloque40[clave165] != 88 {
			continue
		}
		sumaPasosBloques165 += 88
		v165 := ochentaocho165{clave: clave165, grupo: grupoPorBloque38[clave165]}
		for _, cont165 := range contaminadosLista40 {
			alcanzado165 := false
			for _, alc165 := range conjuntosAlcanzados45[cont165] {
				if alc165 == clave165 {
					alcanzado165 = true
					break
				}
			}
			if alcanzado165 {
				v165.alcance++
				v165.pasosAlc += pasosPorBloque40[cont165]
			}
		}
		visitados165 := map[recompilador.ClaveBloque]bool{clave165: true}
		cola165 := []recompilador.ClaveBloque{clave165}
		set165 := map[string]bool{}
		for len(cola165) > 0 {
			c165 := cola165[0]
			cola165 = cola165[1:]
			if c165 != clave165 && noEmisibles38[c165] && pasosPorBloque40[c165] == 0 {
				v165.k++
				set165[grupoPorBloque38[c165]] = true
			}
			for _, suc := range bloques[c165].Sucesores {
				if bloques[suc] == nil || visitados165[suc] {
					continue
				}
				visitados165[suc] = true
				cola165 = append(cola165, suc)
			}
		}
		grupos165 := []string{}
		for _, g165 := range grupos60 {
			if set165[g165] {
				grupos165 = append(grupos165, g165)
			}
		}
		v165.patron = "{" + strings.Join(grupos165, ",") + "}"
		ochentaochoses165 = append(ochentaochoses165, v165)
	}
	// Bloques con exactamente 89 pasos propios (A166): selección por predicado
	// exacto pasosPropios==89 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type ochentanueve166 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	ochentanueves166 := []ochentanueve166{}
	sumaPasosBloques166 := 0
	for _, clave166 := range lista59 {
		if pasosPorBloque40[clave166] != 89 {
			continue
		}
		sumaPasosBloques166 += 89
		v166 := ochentanueve166{clave: clave166, grupo: grupoPorBloque38[clave166]}
		for _, cont166 := range contaminadosLista40 {
			alcanzado166 := false
			for _, alc166 := range conjuntosAlcanzados45[cont166] {
				if alc166 == clave166 {
					alcanzado166 = true
					break
				}
			}
			if alcanzado166 {
				v166.alcance++
				v166.pasosAlc += pasosPorBloque40[cont166]
			}
		}
		visitados166 := map[recompilador.ClaveBloque]bool{clave166: true}
		cola166 := []recompilador.ClaveBloque{clave166}
		set166 := map[string]bool{}
		for len(cola166) > 0 {
			c166 := cola166[0]
			cola166 = cola166[1:]
			if c166 != clave166 && noEmisibles38[c166] && pasosPorBloque40[c166] == 0 {
				v166.k++
				set166[grupoPorBloque38[c166]] = true
			}
			for _, suc := range bloques[c166].Sucesores {
				if bloques[suc] == nil || visitados166[suc] {
					continue
				}
				visitados166[suc] = true
				cola166 = append(cola166, suc)
			}
		}
		grupos166 := []string{}
		for _, g166 := range grupos60 {
			if set166[g166] {
				grupos166 = append(grupos166, g166)
			}
		}
		v166.patron = "{" + strings.Join(grupos166, ",") + "}"
		ochentanueves166 = append(ochentanueves166, v166)
	}
	// Bloques con exactamente 90 pasos propios (A167): selección por predicado
	// exacto pasosPropios==90 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventa167 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventases167 := []noventa167{}
	sumaPasosBloques167 := 0
	for _, clave167 := range lista59 {
		if pasosPorBloque40[clave167] != 90 {
			continue
		}
		sumaPasosBloques167 += 90
		v167 := noventa167{clave: clave167, grupo: grupoPorBloque38[clave167]}
		for _, cont167 := range contaminadosLista40 {
			alcanzado167 := false
			for _, alc167 := range conjuntosAlcanzados45[cont167] {
				if alc167 == clave167 {
					alcanzado167 = true
					break
				}
			}
			if alcanzado167 {
				v167.alcance++
				v167.pasosAlc += pasosPorBloque40[cont167]
			}
		}
		visitados167 := map[recompilador.ClaveBloque]bool{clave167: true}
		cola167 := []recompilador.ClaveBloque{clave167}
		set167 := map[string]bool{}
		for len(cola167) > 0 {
			c167 := cola167[0]
			cola167 = cola167[1:]
			if c167 != clave167 && noEmisibles38[c167] && pasosPorBloque40[c167] == 0 {
				v167.k++
				set167[grupoPorBloque38[c167]] = true
			}
			for _, suc := range bloques[c167].Sucesores {
				if bloques[suc] == nil || visitados167[suc] {
					continue
				}
				visitados167[suc] = true
				cola167 = append(cola167, suc)
			}
		}
		grupos167 := []string{}
		for _, g167 := range grupos60 {
			if set167[g167] {
				grupos167 = append(grupos167, g167)
			}
		}
		v167.patron = "{" + strings.Join(grupos167, ",") + "}"
		noventases167 = append(noventases167, v167)
	}
	// Bloques con exactamente 91 pasos propios (A168): selección por predicado
	// exacto pasosPropios==91 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventayun168 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventayuns168 := []noventayun168{}
	sumaPasosBloques168 := 0
	for _, clave168 := range lista59 {
		if pasosPorBloque40[clave168] != 91 {
			continue
		}
		sumaPasosBloques168 += 91
		v168 := noventayun168{clave: clave168, grupo: grupoPorBloque38[clave168]}
		for _, cont168 := range contaminadosLista40 {
			alcanzado168 := false
			for _, alc168 := range conjuntosAlcanzados45[cont168] {
				if alc168 == clave168 {
					alcanzado168 = true
					break
				}
			}
			if alcanzado168 {
				v168.alcance++
				v168.pasosAlc += pasosPorBloque40[cont168]
			}
		}
		visitados168 := map[recompilador.ClaveBloque]bool{clave168: true}
		cola168 := []recompilador.ClaveBloque{clave168}
		set168 := map[string]bool{}
		for len(cola168) > 0 {
			c168 := cola168[0]
			cola168 = cola168[1:]
			if c168 != clave168 && noEmisibles38[c168] && pasosPorBloque40[c168] == 0 {
				v168.k++
				set168[grupoPorBloque38[c168]] = true
			}
			for _, suc := range bloques[c168].Sucesores {
				if bloques[suc] == nil || visitados168[suc] {
					continue
				}
				visitados168[suc] = true
				cola168 = append(cola168, suc)
			}
		}
		grupos168 := []string{}
		for _, g168 := range grupos60 {
			if set168[g168] {
				grupos168 = append(grupos168, g168)
			}
		}
		v168.patron = "{" + strings.Join(grupos168, ",") + "}"
		noventayuns168 = append(noventayuns168, v168)
	}
	// Bloques con exactamente 92 pasos propios (A169): selección por predicado
	// exacto pasosPropios==92 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventados169 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventadoses169 := []noventados169{}
	sumaPasosBloques169 := 0
	for _, clave169 := range lista59 {
		if pasosPorBloque40[clave169] != 92 {
			continue
		}
		sumaPasosBloques169 += 92
		v169 := noventados169{clave: clave169, grupo: grupoPorBloque38[clave169]}
		for _, cont169 := range contaminadosLista40 {
			alcanzado169 := false
			for _, alc169 := range conjuntosAlcanzados45[cont169] {
				if alc169 == clave169 {
					alcanzado169 = true
					break
				}
			}
			if alcanzado169 {
				v169.alcance++
				v169.pasosAlc += pasosPorBloque40[cont169]
			}
		}
		visitados169 := map[recompilador.ClaveBloque]bool{clave169: true}
		cola169 := []recompilador.ClaveBloque{clave169}
		set169 := map[string]bool{}
		for len(cola169) > 0 {
			c169 := cola169[0]
			cola169 = cola169[1:]
			if c169 != clave169 && noEmisibles38[c169] && pasosPorBloque40[c169] == 0 {
				v169.k++
				set169[grupoPorBloque38[c169]] = true
			}
			for _, suc := range bloques[c169].Sucesores {
				if bloques[suc] == nil || visitados169[suc] {
					continue
				}
				visitados169[suc] = true
				cola169 = append(cola169, suc)
			}
		}
		grupos169 := []string{}
		for _, g169 := range grupos60 {
			if set169[g169] {
				grupos169 = append(grupos169, g169)
			}
		}
		v169.patron = "{" + strings.Join(grupos169, ",") + "}"
		noventadoses169 = append(noventadoses169, v169)
	}
	// Bloques con exactamente 93 pasos propios (A170): selección por predicado
	// exacto pasosPropios==93 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventatres170 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventatreses170 := []noventatres170{}
	sumaPasosBloques170 := 0
	for _, clave170 := range lista59 {
		if pasosPorBloque40[clave170] != 93 {
			continue
		}
		sumaPasosBloques170 += 93
		v170 := noventatres170{clave: clave170, grupo: grupoPorBloque38[clave170]}
		for _, cont170 := range contaminadosLista40 {
			alcanzado170 := false
			for _, alc170 := range conjuntosAlcanzados45[cont170] {
				if alc170 == clave170 {
					alcanzado170 = true
					break
				}
			}
			if alcanzado170 {
				v170.alcance++
				v170.pasosAlc += pasosPorBloque40[cont170]
			}
		}
		visitados170 := map[recompilador.ClaveBloque]bool{clave170: true}
		cola170 := []recompilador.ClaveBloque{clave170}
		set170 := map[string]bool{}
		for len(cola170) > 0 {
			c170 := cola170[0]
			cola170 = cola170[1:]
			if c170 != clave170 && noEmisibles38[c170] && pasosPorBloque40[c170] == 0 {
				v170.k++
				set170[grupoPorBloque38[c170]] = true
			}
			for _, suc := range bloques[c170].Sucesores {
				if bloques[suc] == nil || visitados170[suc] {
					continue
				}
				visitados170[suc] = true
				cola170 = append(cola170, suc)
			}
		}
		grupos170 := []string{}
		for _, g170 := range grupos60 {
			if set170[g170] {
				grupos170 = append(grupos170, g170)
			}
		}
		v170.patron = "{" + strings.Join(grupos170, ",") + "}"
		noventatreses170 = append(noventatreses170, v170)
	}
	// Bloques con exactamente 94 pasos propios (A171): selección por predicado
	// exacto pasosPropios==94 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventacuatro171 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventacuatroes171 := []noventacuatro171{}
	sumaPasosBloques171 := 0
	for _, clave171 := range lista59 {
		if pasosPorBloque40[clave171] != 94 {
			continue
		}
		sumaPasosBloques171 += 94
		v171 := noventacuatro171{clave: clave171, grupo: grupoPorBloque38[clave171]}
		for _, cont171 := range contaminadosLista40 {
			alcanzado171 := false
			for _, alc171 := range conjuntosAlcanzados45[cont171] {
				if alc171 == clave171 {
					alcanzado171 = true
					break
				}
			}
			if alcanzado171 {
				v171.alcance++
				v171.pasosAlc += pasosPorBloque40[cont171]
			}
		}
		visitados171 := map[recompilador.ClaveBloque]bool{clave171: true}
		cola171 := []recompilador.ClaveBloque{clave171}
		set171 := map[string]bool{}
		for len(cola171) > 0 {
			c171 := cola171[0]
			cola171 = cola171[1:]
			if c171 != clave171 && noEmisibles38[c171] && pasosPorBloque40[c171] == 0 {
				v171.k++
				set171[grupoPorBloque38[c171]] = true
			}
			for _, suc := range bloques[c171].Sucesores {
				if bloques[suc] == nil || visitados171[suc] {
					continue
				}
				visitados171[suc] = true
				cola171 = append(cola171, suc)
			}
		}
		grupos171 := []string{}
		for _, g171 := range grupos60 {
			if set171[g171] {
				grupos171 = append(grupos171, g171)
			}
		}
		v171.patron = "{" + strings.Join(grupos171, ",") + "}"
		noventacuatroes171 = append(noventacuatroes171, v171)
	}
	// Bloques con exactamente 95 pasos propios (A172): selección por predicado
	// exacto pasosPropios==95 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventacinco172 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventacincoes172 := []noventacinco172{}
	sumaPasosBloques172 := 0
	for _, clave172 := range lista59 {
		if pasosPorBloque40[clave172] != 95 {
			continue
		}
		sumaPasosBloques172 += 95
		v172 := noventacinco172{clave: clave172, grupo: grupoPorBloque38[clave172]}
		for _, cont172 := range contaminadosLista40 {
			alcanzado172 := false
			for _, alc172 := range conjuntosAlcanzados45[cont172] {
				if alc172 == clave172 {
					alcanzado172 = true
					break
				}
			}
			if alcanzado172 {
				v172.alcance++
				v172.pasosAlc += pasosPorBloque40[cont172]
			}
		}
		visitados172 := map[recompilador.ClaveBloque]bool{clave172: true}
		cola172 := []recompilador.ClaveBloque{clave172}
		set172 := map[string]bool{}
		for len(cola172) > 0 {
			c172 := cola172[0]
			cola172 = cola172[1:]
			if c172 != clave172 && noEmisibles38[c172] && pasosPorBloque40[c172] == 0 {
				v172.k++
				set172[grupoPorBloque38[c172]] = true
			}
			for _, suc := range bloques[c172].Sucesores {
				if bloques[suc] == nil || visitados172[suc] {
					continue
				}
				visitados172[suc] = true
				cola172 = append(cola172, suc)
			}
		}
		grupos172 := []string{}
		for _, g172 := range grupos60 {
			if set172[g172] {
				grupos172 = append(grupos172, g172)
			}
		}
		v172.patron = "{" + strings.Join(grupos172, ",") + "}"
		noventacincoes172 = append(noventacincoes172, v172)
	}
	// Bloques con exactamente 96 pasos propios (A173): selección por predicado
	// exacto pasosPropios==96 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventiseis173 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventiseises173 := []noventiseis173{}
	sumaPasosBloques173 := 0
	for _, clave173 := range lista59 {
		if pasosPorBloque40[clave173] != 96 {
			continue
		}
		sumaPasosBloques173 += 96
		v173 := noventiseis173{clave: clave173, grupo: grupoPorBloque38[clave173]}
		for _, cont173 := range contaminadosLista40 {
			alcanzado173 := false
			for _, alc173 := range conjuntosAlcanzados45[cont173] {
				if alc173 == clave173 {
					alcanzado173 = true
					break
				}
			}
			if alcanzado173 {
				v173.alcance++
				v173.pasosAlc += pasosPorBloque40[cont173]
			}
		}
		visitados173 := map[recompilador.ClaveBloque]bool{clave173: true}
		cola173 := []recompilador.ClaveBloque{clave173}
		set173 := map[string]bool{}
		for len(cola173) > 0 {
			c173 := cola173[0]
			cola173 = cola173[1:]
			if c173 != clave173 && noEmisibles38[c173] && pasosPorBloque40[c173] == 0 {
				v173.k++
				set173[grupoPorBloque38[c173]] = true
			}
			for _, suc := range bloques[c173].Sucesores {
				if bloques[suc] == nil || visitados173[suc] {
					continue
				}
				visitados173[suc] = true
				cola173 = append(cola173, suc)
			}
		}
		grupos173 := []string{}
		for _, g173 := range grupos60 {
			if set173[g173] {
				grupos173 = append(grupos173, g173)
			}
		}
		v173.patron = "{" + strings.Join(grupos173, ",") + "}"
		noventiseises173 = append(noventiseises173, v173)
	}
	// Bloques con exactamente 97 pasos propios (A174): selección por predicado
	// exacto pasosPropios==97 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventasiete174 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventasietes174 := []noventasiete174{}
	sumaPasosBloques174 := 0
	for _, clave174 := range lista59 {
		if pasosPorBloque40[clave174] != 97 {
			continue
		}
		sumaPasosBloques174 += 97
		v174 := noventasiete174{clave: clave174, grupo: grupoPorBloque38[clave174]}
		for _, cont174 := range contaminadosLista40 {
			alcanzado174 := false
			for _, alc174 := range conjuntosAlcanzados45[cont174] {
				if alc174 == clave174 {
					alcanzado174 = true
					break
				}
			}
			if alcanzado174 {
				v174.alcance++
				v174.pasosAlc += pasosPorBloque40[cont174]
			}
		}
		visitados174 := map[recompilador.ClaveBloque]bool{clave174: true}
		cola174 := []recompilador.ClaveBloque{clave174}
		set174 := map[string]bool{}
		for len(cola174) > 0 {
			c174 := cola174[0]
			cola174 = cola174[1:]
			if c174 != clave174 && noEmisibles38[c174] && pasosPorBloque40[c174] == 0 {
				v174.k++
				set174[grupoPorBloque38[c174]] = true
			}
			for _, suc := range bloques[c174].Sucesores {
				if bloques[suc] == nil || visitados174[suc] {
					continue
				}
				visitados174[suc] = true
				cola174 = append(cola174, suc)
			}
		}
		grupos174 := []string{}
		for _, g174 := range grupos60 {
			if set174[g174] {
				grupos174 = append(grupos174, g174)
			}
		}
		v174.patron = "{" + strings.Join(grupos174, ",") + "}"
		noventasietes174 = append(noventasietes174, v174)
	}
	// Bloques con exactamente 98 pasos propios (A175): selección por predicado
	// exacto pasosPropios==98 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventaocho175 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventaochoses175 := []noventaocho175{}
	sumaPasosBloques175 := 0
	for _, clave175 := range lista59 {
		if pasosPorBloque40[clave175] != 98 {
			continue
		}
		sumaPasosBloques175 += 98
		v175 := noventaocho175{clave: clave175, grupo: grupoPorBloque38[clave175]}
		for _, cont175 := range contaminadosLista40 {
			alcanzado175 := false
			for _, alc175 := range conjuntosAlcanzados45[cont175] {
				if alc175 == clave175 {
					alcanzado175 = true
					break
				}
			}
			if alcanzado175 {
				v175.alcance++
				v175.pasosAlc += pasosPorBloque40[cont175]
			}
		}
		visitados175 := map[recompilador.ClaveBloque]bool{clave175: true}
		cola175 := []recompilador.ClaveBloque{clave175}
		set175 := map[string]bool{}
		for len(cola175) > 0 {
			c175 := cola175[0]
			cola175 = cola175[1:]
			if c175 != clave175 && noEmisibles38[c175] && pasosPorBloque40[c175] == 0 {
				v175.k++
				set175[grupoPorBloque38[c175]] = true
			}
			for _, suc := range bloques[c175].Sucesores {
				if bloques[suc] == nil || visitados175[suc] {
					continue
				}
				visitados175[suc] = true
				cola175 = append(cola175, suc)
			}
		}
		grupos175 := []string{}
		for _, g175 := range grupos60 {
			if set175[g175] {
				grupos175 = append(grupos175, g175)
			}
		}
		v175.patron = "{" + strings.Join(grupos175, ",") + "}"
		noventaochoses175 = append(noventaochoses175, v175)
	}
	// Bloques con exactamente 99 pasos propios (A176): selección por predicado
	// exacto pasosPropios==99 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type noventanueve176 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	noventanueves176 := []noventanueve176{}
	sumaPasosBloques176 := 0
	for _, clave176 := range lista59 {
		if pasosPorBloque40[clave176] != 99 {
			continue
		}
		sumaPasosBloques176 += 99
		v176 := noventanueve176{clave: clave176, grupo: grupoPorBloque38[clave176]}
		for _, cont176 := range contaminadosLista40 {
			alcanzado176 := false
			for _, alc176 := range conjuntosAlcanzados45[cont176] {
				if alc176 == clave176 {
					alcanzado176 = true
					break
				}
			}
			if alcanzado176 {
				v176.alcance++
				v176.pasosAlc += pasosPorBloque40[cont176]
			}
		}
		visitados176 := map[recompilador.ClaveBloque]bool{clave176: true}
		cola176 := []recompilador.ClaveBloque{clave176}
		set176 := map[string]bool{}
		for len(cola176) > 0 {
			c176 := cola176[0]
			cola176 = cola176[1:]
			if c176 != clave176 && noEmisibles38[c176] && pasosPorBloque40[c176] == 0 {
				v176.k++
				set176[grupoPorBloque38[c176]] = true
			}
			for _, suc := range bloques[c176].Sucesores {
				if bloques[suc] == nil || visitados176[suc] {
					continue
				}
				visitados176[suc] = true
				cola176 = append(cola176, suc)
			}
		}
		grupos176 := []string{}
		for _, g176 := range grupos60 {
			if set176[g176] {
				grupos176 = append(grupos176, g176)
			}
		}
		v176.patron = "{" + strings.Join(grupos176, ",") + "}"
		noventanueves176 = append(noventanueves176, v176)
	}
	// Bloques con exactamente 100 pasos propios (A177): selección por predicado
	// exacto pasosPropios==100 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cien177 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cieneses177 := []cien177{}
	sumaPasosBloques177 := 0
	for _, clave177 := range lista59 {
		if pasosPorBloque40[clave177] != 100 {
			continue
		}
		sumaPasosBloques177 += 100
		v177 := cien177{clave: clave177, grupo: grupoPorBloque38[clave177]}
		for _, cont177 := range contaminadosLista40 {
			alcanzado177 := false
			for _, alc177 := range conjuntosAlcanzados45[cont177] {
				if alc177 == clave177 {
					alcanzado177 = true
					break
				}
			}
			if alcanzado177 {
				v177.alcance++
				v177.pasosAlc += pasosPorBloque40[cont177]
			}
		}
		visitados177 := map[recompilador.ClaveBloque]bool{clave177: true}
		cola177 := []recompilador.ClaveBloque{clave177}
		set177 := map[string]bool{}
		for len(cola177) > 0 {
			c177 := cola177[0]
			cola177 = cola177[1:]
			if c177 != clave177 && noEmisibles38[c177] && pasosPorBloque40[c177] == 0 {
				v177.k++
				set177[grupoPorBloque38[c177]] = true
			}
			for _, suc := range bloques[c177].Sucesores {
				if bloques[suc] == nil || visitados177[suc] {
					continue
				}
				visitados177[suc] = true
				cola177 = append(cola177, suc)
			}
		}
		grupos177 := []string{}
		for _, g177 := range grupos60 {
			if set177[g177] {
				grupos177 = append(grupos177, g177)
			}
		}
		v177.patron = "{" + strings.Join(grupos177, ",") + "}"
		cieneses177 = append(cieneses177, v177)
	}
	// Bloques con exactamente 101 pasos propios (A178): selección por predicado
	// exacto pasosPropios==101 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientoun178 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientounes178 := []cientoun178{}
	sumaPasosBloques178 := 0
	for _, clave178 := range lista59 {
		if pasosPorBloque40[clave178] != 101 {
			continue
		}
		sumaPasosBloques178 += 101
		v178 := cientoun178{clave: clave178, grupo: grupoPorBloque38[clave178]}
		for _, cont178 := range contaminadosLista40 {
			alcanzado178 := false
			for _, alc178 := range conjuntosAlcanzados45[cont178] {
				if alc178 == clave178 {
					alcanzado178 = true
					break
				}
			}
			if alcanzado178 {
				v178.alcance++
				v178.pasosAlc += pasosPorBloque40[cont178]
			}
		}
		visitados178 := map[recompilador.ClaveBloque]bool{clave178: true}
		cola178 := []recompilador.ClaveBloque{clave178}
		set178 := map[string]bool{}
		for len(cola178) > 0 {
			c178 := cola178[0]
			cola178 = cola178[1:]
			if c178 != clave178 && noEmisibles38[c178] && pasosPorBloque40[c178] == 0 {
				v178.k++
				set178[grupoPorBloque38[c178]] = true
			}
			for _, suc := range bloques[c178].Sucesores {
				if bloques[suc] == nil || visitados178[suc] {
					continue
				}
				visitados178[suc] = true
				cola178 = append(cola178, suc)
			}
		}
		grupos178 := []string{}
		for _, g178 := range grupos60 {
			if set178[g178] {
				grupos178 = append(grupos178, g178)
			}
		}
		v178.patron = "{" + strings.Join(grupos178, ",") + "}"
		cientounes178 = append(cientounes178, v178)
	}
	// Bloques con exactamente 102 pasos propios (A179): selección por predicado
	// exacto pasosPropios==102 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientodos179 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientodoses179 := []cientodos179{}
	sumaPasosBloques179 := 0
	for _, clave179 := range lista59 {
		if pasosPorBloque40[clave179] != 102 {
			continue
		}
		sumaPasosBloques179 += 102
		v179 := cientodos179{clave: clave179, grupo: grupoPorBloque38[clave179]}
		for _, cont179 := range contaminadosLista40 {
			alcanzado179 := false
			for _, alc179 := range conjuntosAlcanzados45[cont179] {
				if alc179 == clave179 {
					alcanzado179 = true
					break
				}
			}
			if alcanzado179 {
				v179.alcance++
				v179.pasosAlc += pasosPorBloque40[cont179]
			}
		}
		visitados179 := map[recompilador.ClaveBloque]bool{clave179: true}
		cola179 := []recompilador.ClaveBloque{clave179}
		set179 := map[string]bool{}
		for len(cola179) > 0 {
			c179 := cola179[0]
			cola179 = cola179[1:]
			if c179 != clave179 && noEmisibles38[c179] && pasosPorBloque40[c179] == 0 {
				v179.k++
				set179[grupoPorBloque38[c179]] = true
			}
			for _, suc := range bloques[c179].Sucesores {
				if bloques[suc] == nil || visitados179[suc] {
					continue
				}
				visitados179[suc] = true
				cola179 = append(cola179, suc)
			}
		}
		grupos179 := []string{}
		for _, g179 := range grupos60 {
			if set179[g179] {
				grupos179 = append(grupos179, g179)
			}
		}
		v179.patron = "{" + strings.Join(grupos179, ",") + "}"
		cientodoses179 = append(cientodoses179, v179)
	}
	// Bloques con exactamente 103 pasos propios (A180): selección por predicado
	// exacto pasosPropios==103 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientotres180 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientotreses180 := []cientotres180{}
	sumaPasosBloques180 := 0
	for _, clave180 := range lista59 {
		if pasosPorBloque40[clave180] != 103 {
			continue
		}
		sumaPasosBloques180 += 103
		v180 := cientotres180{clave: clave180, grupo: grupoPorBloque38[clave180]}
		for _, cont180 := range contaminadosLista40 {
			alcanzado180 := false
			for _, alc180 := range conjuntosAlcanzados45[cont180] {
				if alc180 == clave180 {
					alcanzado180 = true
					break
				}
			}
			if alcanzado180 {
				v180.alcance++
				v180.pasosAlc += pasosPorBloque40[cont180]
			}
		}
		visitados180 := map[recompilador.ClaveBloque]bool{clave180: true}
		cola180 := []recompilador.ClaveBloque{clave180}
		set180 := map[string]bool{}
		for len(cola180) > 0 {
			c180 := cola180[0]
			cola180 = cola180[1:]
			if c180 != clave180 && noEmisibles38[c180] && pasosPorBloque40[c180] == 0 {
				v180.k++
				set180[grupoPorBloque38[c180]] = true
			}
			for _, suc := range bloques[c180].Sucesores {
				if bloques[suc] == nil || visitados180[suc] {
					continue
				}
				visitados180[suc] = true
				cola180 = append(cola180, suc)
			}
		}
		grupos180 := []string{}
		for _, g180 := range grupos60 {
			if set180[g180] {
				grupos180 = append(grupos180, g180)
			}
		}
		v180.patron = "{" + strings.Join(grupos180, ",") + "}"
		cientotreses180 = append(cientotreses180, v180)
	}
	// Bloques con exactamente 104 pasos propios (A181): selección por predicado
	// exacto pasosPropios==104 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientocuatro181 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientocuatroes181 := []cientocuatro181{}
	sumaPasosBloques181 := 0
	for _, clave181 := range lista59 {
		if pasosPorBloque40[clave181] != 104 {
			continue
		}
		sumaPasosBloques181 += 104
		v181 := cientocuatro181{clave: clave181, grupo: grupoPorBloque38[clave181]}
		for _, cont181 := range contaminadosLista40 {
			alcanzado181 := false
			for _, alc181 := range conjuntosAlcanzados45[cont181] {
				if alc181 == clave181 {
					alcanzado181 = true
					break
				}
			}
			if alcanzado181 {
				v181.alcance++
				v181.pasosAlc += pasosPorBloque40[cont181]
			}
		}
		visitados181 := map[recompilador.ClaveBloque]bool{clave181: true}
		cola181 := []recompilador.ClaveBloque{clave181}
		set181 := map[string]bool{}
		for len(cola181) > 0 {
			c181 := cola181[0]
			cola181 = cola181[1:]
			if c181 != clave181 && noEmisibles38[c181] && pasosPorBloque40[c181] == 0 {
				v181.k++
				set181[grupoPorBloque38[c181]] = true
			}
			for _, suc := range bloques[c181].Sucesores {
				if bloques[suc] == nil || visitados181[suc] {
					continue
				}
				visitados181[suc] = true
				cola181 = append(cola181, suc)
			}
		}
		grupos181 := []string{}
		for _, g181 := range grupos60 {
			if set181[g181] {
				grupos181 = append(grupos181, g181)
			}
		}
		v181.patron = "{" + strings.Join(grupos181, ",") + "}"
		cientocuatroes181 = append(cientocuatroes181, v181)
	}
	// Bloques con exactamente 105 pasos propios (A182): selección por predicado
	// exacto pasosPropios==105 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientocinco182 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientocincoes182 := []cientocinco182{}
	sumaPasosBloques182 := 0
	for _, clave182 := range lista59 {
		if pasosPorBloque40[clave182] != 105 {
			continue
		}
		sumaPasosBloques182 += 105
		v182 := cientocinco182{clave: clave182, grupo: grupoPorBloque38[clave182]}
		for _, cont182 := range contaminadosLista40 {
			alcanzado182 := false
			for _, alc182 := range conjuntosAlcanzados45[cont182] {
				if alc182 == clave182 {
					alcanzado182 = true
					break
				}
			}
			if alcanzado182 {
				v182.alcance++
				v182.pasosAlc += pasosPorBloque40[cont182]
			}
		}
		visitados182 := map[recompilador.ClaveBloque]bool{clave182: true}
		cola182 := []recompilador.ClaveBloque{clave182}
		set182 := map[string]bool{}
		for len(cola182) > 0 {
			c182 := cola182[0]
			cola182 = cola182[1:]
			if c182 != clave182 && noEmisibles38[c182] && pasosPorBloque40[c182] == 0 {
				v182.k++
				set182[grupoPorBloque38[c182]] = true
			}
			for _, suc := range bloques[c182].Sucesores {
				if bloques[suc] == nil || visitados182[suc] {
					continue
				}
				visitados182[suc] = true
				cola182 = append(cola182, suc)
			}
		}
		grupos182 := []string{}
		for _, g182 := range grupos60 {
			if set182[g182] {
				grupos182 = append(grupos182, g182)
			}
		}
		v182.patron = "{" + strings.Join(grupos182, ",") + "}"
		cientocincoes182 = append(cientocincoes182, v182)
	}
	// Bloques con exactamente 106 pasos propios (A183): selección por predicado
	// exacto pasosPropios==106 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientoseis183 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientoseises183 := []cientoseis183{}
	sumaPasosBloques183 := 0
	for _, clave183 := range lista59 {
		if pasosPorBloque40[clave183] != 106 {
			continue
		}
		sumaPasosBloques183 += 106
		v183 := cientoseis183{clave: clave183, grupo: grupoPorBloque38[clave183]}
		for _, cont183 := range contaminadosLista40 {
			alcanzado183 := false
			for _, alc183 := range conjuntosAlcanzados45[cont183] {
				if alc183 == clave183 {
					alcanzado183 = true
					break
				}
			}
			if alcanzado183 {
				v183.alcance++
				v183.pasosAlc += pasosPorBloque40[cont183]
			}
		}
		visitados183 := map[recompilador.ClaveBloque]bool{clave183: true}
		cola183 := []recompilador.ClaveBloque{clave183}
		set183 := map[string]bool{}
		for len(cola183) > 0 {
			c183 := cola183[0]
			cola183 = cola183[1:]
			if c183 != clave183 && noEmisibles38[c183] && pasosPorBloque40[c183] == 0 {
				v183.k++
				set183[grupoPorBloque38[c183]] = true
			}
			for _, suc := range bloques[c183].Sucesores {
				if bloques[suc] == nil || visitados183[suc] {
					continue
				}
				visitados183[suc] = true
				cola183 = append(cola183, suc)
			}
		}
		grupos183 := []string{}
		for _, g183 := range grupos60 {
			if set183[g183] {
				grupos183 = append(grupos183, g183)
			}
		}
		v183.patron = "{" + strings.Join(grupos183, ",") + "}"
		cientoseises183 = append(cientoseises183, v183)
	}
	// Bloques con exactamente 107 pasos propios (A184): selección por predicado
	// exacto pasosPropios==107 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientosiete184 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientosietes184 := []cientosiete184{}
	sumaPasosBloques184 := 0
	for _, clave184 := range lista59 {
		if pasosPorBloque40[clave184] != 107 {
			continue
		}
		sumaPasosBloques184 += 107
		v184 := cientosiete184{clave: clave184, grupo: grupoPorBloque38[clave184]}
		for _, cont184 := range contaminadosLista40 {
			alcanzado184 := false
			for _, alc184 := range conjuntosAlcanzados45[cont184] {
				if alc184 == clave184 {
					alcanzado184 = true
					break
				}
			}
			if alcanzado184 {
				v184.alcance++
				v184.pasosAlc += pasosPorBloque40[cont184]
			}
		}
		visitados184 := map[recompilador.ClaveBloque]bool{clave184: true}
		cola184 := []recompilador.ClaveBloque{clave184}
		set184 := map[string]bool{}
		for len(cola184) > 0 {
			c184 := cola184[0]
			cola184 = cola184[1:]
			if c184 != clave184 && noEmisibles38[c184] && pasosPorBloque40[c184] == 0 {
				v184.k++
				set184[grupoPorBloque38[c184]] = true
			}
			for _, suc := range bloques[c184].Sucesores {
				if bloques[suc] == nil || visitados184[suc] {
					continue
				}
				visitados184[suc] = true
				cola184 = append(cola184, suc)
			}
		}
		grupos184 := []string{}
		for _, g184 := range grupos60 {
			if set184[g184] {
				grupos184 = append(grupos184, g184)
			}
		}
		v184.patron = "{" + strings.Join(grupos184, ",") + "}"
		cientosietes184 = append(cientosietes184, v184)
	}
	// Bloques con exactamente 108 pasos propios (A185): selección por predicado
	// exacto pasosPropios==108 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientocho185 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientochoses185 := []cientocho185{}
	sumaPasosBloques185 := 0
	for _, clave185 := range lista59 {
		if pasosPorBloque40[clave185] != 108 {
			continue
		}
		sumaPasosBloques185 += 108
		v185 := cientocho185{clave: clave185, grupo: grupoPorBloque38[clave185]}
		for _, cont185 := range contaminadosLista40 {
			alcanzado185 := false
			for _, alc185 := range conjuntosAlcanzados45[cont185] {
				if alc185 == clave185 {
					alcanzado185 = true
					break
				}
			}
			if alcanzado185 {
				v185.alcance++
				v185.pasosAlc += pasosPorBloque40[cont185]
			}
		}
		visitados185 := map[recompilador.ClaveBloque]bool{clave185: true}
		cola185 := []recompilador.ClaveBloque{clave185}
		set185 := map[string]bool{}
		for len(cola185) > 0 {
			c185 := cola185[0]
			cola185 = cola185[1:]
			if c185 != clave185 && noEmisibles38[c185] && pasosPorBloque40[c185] == 0 {
				v185.k++
				set185[grupoPorBloque38[c185]] = true
			}
			for _, suc := range bloques[c185].Sucesores {
				if bloques[suc] == nil || visitados185[suc] {
					continue
				}
				visitados185[suc] = true
				cola185 = append(cola185, suc)
			}
		}
		grupos185 := []string{}
		for _, g185 := range grupos60 {
			if set185[g185] {
				grupos185 = append(grupos185, g185)
			}
		}
		v185.patron = "{" + strings.Join(grupos185, ",") + "}"
		cientochoses185 = append(cientochoses185, v185)
	}
	// Bloques con exactamente 109 pasos propios (A186): selección por predicado
	// exacto pasosPropios==109 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientonueve186 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientonueves186 := []cientonueve186{}
	sumaPasosBloques186 := 0
	for _, clave186 := range lista59 {
		if pasosPorBloque40[clave186] != 109 {
			continue
		}
		sumaPasosBloques186 += 109
		v186 := cientonueve186{clave: clave186, grupo: grupoPorBloque38[clave186]}
		for _, cont186 := range contaminadosLista40 {
			alcanzado186 := false
			for _, alc186 := range conjuntosAlcanzados45[cont186] {
				if alc186 == clave186 {
					alcanzado186 = true
					break
				}
			}
			if alcanzado186 {
				v186.alcance++
				v186.pasosAlc += pasosPorBloque40[cont186]
			}
		}
		visitados186 := map[recompilador.ClaveBloque]bool{clave186: true}
		cola186 := []recompilador.ClaveBloque{clave186}
		set186 := map[string]bool{}
		for len(cola186) > 0 {
			c186 := cola186[0]
			cola186 = cola186[1:]
			if c186 != clave186 && noEmisibles38[c186] && pasosPorBloque40[c186] == 0 {
				v186.k++
				set186[grupoPorBloque38[c186]] = true
			}
			for _, suc := range bloques[c186].Sucesores {
				if bloques[suc] == nil || visitados186[suc] {
					continue
				}
				visitados186[suc] = true
				cola186 = append(cola186, suc)
			}
		}
		grupos186 := []string{}
		for _, g186 := range grupos60 {
			if set186[g186] {
				grupos186 = append(grupos186, g186)
			}
		}
		v186.patron = "{" + strings.Join(grupos186, ",") + "}"
		cientonueves186 = append(cientonueves186, v186)
	}
	// Bloques con exactamente 110 pasos propios (A187): selección por predicado
	// exacto pasosPropios==110 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientodiez187 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientodiezes187 := []cientodiez187{}
	sumaPasosBloques187 := 0
	for _, clave187 := range lista59 {
		if pasosPorBloque40[clave187] != 110 {
			continue
		}
		sumaPasosBloques187 += 110
		v187 := cientodiez187{clave: clave187, grupo: grupoPorBloque38[clave187]}
		for _, cont187 := range contaminadosLista40 {
			alcanzado187 := false
			for _, alc187 := range conjuntosAlcanzados45[cont187] {
				if alc187 == clave187 {
					alcanzado187 = true
					break
				}
			}
			if alcanzado187 {
				v187.alcance++
				v187.pasosAlc += pasosPorBloque40[cont187]
			}
		}
		visitados187 := map[recompilador.ClaveBloque]bool{clave187: true}
		cola187 := []recompilador.ClaveBloque{clave187}
		set187 := map[string]bool{}
		for len(cola187) > 0 {
			c187 := cola187[0]
			cola187 = cola187[1:]
			if c187 != clave187 && noEmisibles38[c187] && pasosPorBloque40[c187] == 0 {
				v187.k++
				set187[grupoPorBloque38[c187]] = true
			}
			for _, suc := range bloques[c187].Sucesores {
				if bloques[suc] == nil || visitados187[suc] {
					continue
				}
				visitados187[suc] = true
				cola187 = append(cola187, suc)
			}
		}
		grupos187 := []string{}
		for _, g187 := range grupos60 {
			if set187[g187] {
				grupos187 = append(grupos187, g187)
			}
		}
		v187.patron = "{" + strings.Join(grupos187, ",") + "}"
		cientodiezes187 = append(cientodiezes187, v187)
	}
	// Bloques con exactamente 111 pasos propios (A188): selección por predicado
	// exacto pasosPropios==111 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientoonce188 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientoonces188 := []cientoonce188{}
	sumaPasosBloques188 := 0
	for _, clave188 := range lista59 {
		if pasosPorBloque40[clave188] != 111 {
			continue
		}
		sumaPasosBloques188 += 111
		v188 := cientoonce188{clave: clave188, grupo: grupoPorBloque38[clave188]}
		for _, cont188 := range contaminadosLista40 {
			alcanzado188 := false
			for _, alc188 := range conjuntosAlcanzados45[cont188] {
				if alc188 == clave188 {
					alcanzado188 = true
					break
				}
			}
			if alcanzado188 {
				v188.alcance++
				v188.pasosAlc += pasosPorBloque40[cont188]
			}
		}
		visitados188 := map[recompilador.ClaveBloque]bool{clave188: true}
		cola188 := []recompilador.ClaveBloque{clave188}
		set188 := map[string]bool{}
		for len(cola188) > 0 {
			c188 := cola188[0]
			cola188 = cola188[1:]
			if c188 != clave188 && noEmisibles38[c188] && pasosPorBloque40[c188] == 0 {
				v188.k++
				set188[grupoPorBloque38[c188]] = true
			}
			for _, suc := range bloques[c188].Sucesores {
				if bloques[suc] == nil || visitados188[suc] {
					continue
				}
				visitados188[suc] = true
				cola188 = append(cola188, suc)
			}
		}
		grupos188 := []string{}
		for _, g188 := range grupos60 {
			if set188[g188] {
				grupos188 = append(grupos188, g188)
			}
		}
		v188.patron = "{" + strings.Join(grupos188, ",") + "}"
		cientoonces188 = append(cientoonces188, v188)
	}
	// Bloques con exactamente 112 pasos propios (A189): selección por predicado
	// exacto pasosPropios==112 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientodoce189 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientodoces189 := []cientodoce189{}
	sumaPasosBloques189 := 0
	for _, clave189 := range lista59 {
		if pasosPorBloque40[clave189] != 112 {
			continue
		}
		sumaPasosBloques189 += 112
		v189 := cientodoce189{clave: clave189, grupo: grupoPorBloque38[clave189]}
		for _, cont189 := range contaminadosLista40 {
			alcanzado189 := false
			for _, alc189 := range conjuntosAlcanzados45[cont189] {
				if alc189 == clave189 {
					alcanzado189 = true
					break
				}
			}
			if alcanzado189 {
				v189.alcance++
				v189.pasosAlc += pasosPorBloque40[cont189]
			}
		}
		visitados189 := map[recompilador.ClaveBloque]bool{clave189: true}
		cola189 := []recompilador.ClaveBloque{clave189}
		set189 := map[string]bool{}
		for len(cola189) > 0 {
			c189 := cola189[0]
			cola189 = cola189[1:]
			if c189 != clave189 && noEmisibles38[c189] && pasosPorBloque40[c189] == 0 {
				v189.k++
				set189[grupoPorBloque38[c189]] = true
			}
			for _, suc := range bloques[c189].Sucesores {
				if bloques[suc] == nil || visitados189[suc] {
					continue
				}
				visitados189[suc] = true
				cola189 = append(cola189, suc)
			}
		}
		grupos189 := []string{}
		for _, g189 := range grupos60 {
			if set189[g189] {
				grupos189 = append(grupos189, g189)
			}
		}
		v189.patron = "{" + strings.Join(grupos189, ",") + "}"
		cientodoces189 = append(cientodoces189, v189)
	}
	// Bloques con exactamente 113 pasos propios (A190): selección por predicado
	// exacto pasosPropios==113 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientotrece190 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientotreces190 := []cientotrece190{}
	sumaPasosBloques190 := 0
	for _, clave190 := range lista59 {
		if pasosPorBloque40[clave190] != 113 {
			continue
		}
		sumaPasosBloques190 += 113
		v190 := cientotrece190{clave: clave190, grupo: grupoPorBloque38[clave190]}
		for _, cont190 := range contaminadosLista40 {
			alcanzado190 := false
			for _, alc190 := range conjuntosAlcanzados45[cont190] {
				if alc190 == clave190 {
					alcanzado190 = true
					break
				}
			}
			if alcanzado190 {
				v190.alcance++
				v190.pasosAlc += pasosPorBloque40[cont190]
			}
		}
		visitados190 := map[recompilador.ClaveBloque]bool{clave190: true}
		cola190 := []recompilador.ClaveBloque{clave190}
		set190 := map[string]bool{}
		for len(cola190) > 0 {
			c190 := cola190[0]
			cola190 = cola190[1:]
			if c190 != clave190 && noEmisibles38[c190] && pasosPorBloque40[c190] == 0 {
				v190.k++
				set190[grupoPorBloque38[c190]] = true
			}
			for _, suc := range bloques[c190].Sucesores {
				if bloques[suc] == nil || visitados190[suc] {
					continue
				}
				visitados190[suc] = true
				cola190 = append(cola190, suc)
			}
		}
		grupos190 := []string{}
		for _, g190 := range grupos60 {
			if set190[g190] {
				grupos190 = append(grupos190, g190)
			}
		}
		v190.patron = "{" + strings.Join(grupos190, ",") + "}"
		cientotreces190 = append(cientotreces190, v190)
	}
	// Bloques con exactamente 114 pasos propios (A191): selección por predicado
	// exacto pasosPropios==114 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientocatorce191 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientocatorces191 := []cientocatorce191{}
	sumaPasosBloques191 := 0
	for _, clave191 := range lista59 {
		if pasosPorBloque40[clave191] != 114 {
			continue
		}
		sumaPasosBloques191 += 114
		v191 := cientocatorce191{clave: clave191, grupo: grupoPorBloque38[clave191]}
		for _, cont191 := range contaminadosLista40 {
			alcanzado191 := false
			for _, alc191 := range conjuntosAlcanzados45[cont191] {
				if alc191 == clave191 {
					alcanzado191 = true
					break
				}
			}
			if alcanzado191 {
				v191.alcance++
				v191.pasosAlc += pasosPorBloque40[cont191]
			}
		}
		visitados191 := map[recompilador.ClaveBloque]bool{clave191: true}
		cola191 := []recompilador.ClaveBloque{clave191}
		set191 := map[string]bool{}
		for len(cola191) > 0 {
			c191 := cola191[0]
			cola191 = cola191[1:]
			if c191 != clave191 && noEmisibles38[c191] && pasosPorBloque40[c191] == 0 {
				v191.k++
				set191[grupoPorBloque38[c191]] = true
			}
			for _, suc := range bloques[c191].Sucesores {
				if bloques[suc] == nil || visitados191[suc] {
					continue
				}
				visitados191[suc] = true
				cola191 = append(cola191, suc)
			}
		}
		grupos191 := []string{}
		for _, g191 := range grupos60 {
			if set191[g191] {
				grupos191 = append(grupos191, g191)
			}
		}
		v191.patron = "{" + strings.Join(grupos191, ",") + "}"
		cientocatorces191 = append(cientocatorces191, v191)
	}
	// Bloques con exactamente 115 pasos propios (A192): selección por predicado
	// exacto pasosPropios==115 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientoquince192 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientoquinces192 := []cientoquince192{}
	sumaPasosBloques192 := 0
	for _, clave192 := range lista59 {
		if pasosPorBloque40[clave192] != 115 {
			continue
		}
		sumaPasosBloques192 += 115
		v192 := cientoquince192{clave: clave192, grupo: grupoPorBloque38[clave192]}
		for _, cont192 := range contaminadosLista40 {
			alcanzado192 := false
			for _, alc192 := range conjuntosAlcanzados45[cont192] {
				if alc192 == clave192 {
					alcanzado192 = true
					break
				}
			}
			if alcanzado192 {
				v192.alcance++
				v192.pasosAlc += pasosPorBloque40[cont192]
			}
		}
		visitados192 := map[recompilador.ClaveBloque]bool{clave192: true}
		cola192 := []recompilador.ClaveBloque{clave192}
		set192 := map[string]bool{}
		for len(cola192) > 0 {
			c192 := cola192[0]
			cola192 = cola192[1:]
			if c192 != clave192 && noEmisibles38[c192] && pasosPorBloque40[c192] == 0 {
				v192.k++
				set192[grupoPorBloque38[c192]] = true
			}
			for _, suc := range bloques[c192].Sucesores {
				if bloques[suc] == nil || visitados192[suc] {
					continue
				}
				visitados192[suc] = true
				cola192 = append(cola192, suc)
			}
		}
		grupos192 := []string{}
		for _, g192 := range grupos60 {
			if set192[g192] {
				grupos192 = append(grupos192, g192)
			}
		}
		v192.patron = "{" + strings.Join(grupos192, ",") + "}"
		cientoquinces192 = append(cientoquinces192, v192)
	}
	// Bloques con exactamente 116 pasos propios (A193): selección por predicado
	// exacto pasosPropios==116 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientodieciseis193 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientodieciseises193 := []cientodieciseis193{}
	sumaPasosBloques193 := 0
	for _, clave193 := range lista59 {
		if pasosPorBloque40[clave193] != 116 {
			continue
		}
		sumaPasosBloques193 += 116
		v193 := cientodieciseis193{clave: clave193, grupo: grupoPorBloque38[clave193]}
		for _, cont193 := range contaminadosLista40 {
			alcanzado193 := false
			for _, alc193 := range conjuntosAlcanzados45[cont193] {
				if alc193 == clave193 {
					alcanzado193 = true
					break
				}
			}
			if alcanzado193 {
				v193.alcance++
				v193.pasosAlc += pasosPorBloque40[cont193]
			}
		}
		visitados193 := map[recompilador.ClaveBloque]bool{clave193: true}
		cola193 := []recompilador.ClaveBloque{clave193}
		set193 := map[string]bool{}
		for len(cola193) > 0 {
			c193 := cola193[0]
			cola193 = cola193[1:]
			if c193 != clave193 && noEmisibles38[c193] && pasosPorBloque40[c193] == 0 {
				v193.k++
				set193[grupoPorBloque38[c193]] = true
			}
			for _, suc := range bloques[c193].Sucesores {
				if bloques[suc] == nil || visitados193[suc] {
					continue
				}
				visitados193[suc] = true
				cola193 = append(cola193, suc)
			}
		}
		grupos193 := []string{}
		for _, g193 := range grupos60 {
			if set193[g193] {
				grupos193 = append(grupos193, g193)
			}
		}
		v193.patron = "{" + strings.Join(grupos193, ",") + "}"
		cientodieciseises193 = append(cientodieciseises193, v193)
	}
	// Bloques con exactamente 117 pasos propios (A194): selección por predicado
	// exacto pasosPropios==117 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientodiecisiete194 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientodiecisietes194 := []cientodiecisiete194{}
	sumaPasosBloques194 := 0
	for _, clave194 := range lista59 {
		if pasosPorBloque40[clave194] != 117 {
			continue
		}
		sumaPasosBloques194 += 117
		v194 := cientodiecisiete194{clave: clave194, grupo: grupoPorBloque38[clave194]}
		for _, cont194 := range contaminadosLista40 {
			alcanzado194 := false
			for _, alc194 := range conjuntosAlcanzados45[cont194] {
				if alc194 == clave194 {
					alcanzado194 = true
					break
				}
			}
			if alcanzado194 {
				v194.alcance++
				v194.pasosAlc += pasosPorBloque40[cont194]
			}
		}
		visitados194 := map[recompilador.ClaveBloque]bool{clave194: true}
		cola194 := []recompilador.ClaveBloque{clave194}
		set194 := map[string]bool{}
		for len(cola194) > 0 {
			c194 := cola194[0]
			cola194 = cola194[1:]
			if c194 != clave194 && noEmisibles38[c194] && pasosPorBloque40[c194] == 0 {
				v194.k++
				set194[grupoPorBloque38[c194]] = true
			}
			for _, suc := range bloques[c194].Sucesores {
				if bloques[suc] == nil || visitados194[suc] {
					continue
				}
				visitados194[suc] = true
				cola194 = append(cola194, suc)
			}
		}
		grupos194 := []string{}
		for _, g194 := range grupos60 {
			if set194[g194] {
				grupos194 = append(grupos194, g194)
			}
		}
		v194.patron = "{" + strings.Join(grupos194, ",") + "}"
		cientodiecisietes194 = append(cientodiecisietes194, v194)
	}
	// Bloques con exactamente 118 pasos propios (A195): selección por predicado
	// exacto pasosPropios==118 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientodieciocho195 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientodieciochos195 := []cientodieciocho195{}
	sumaPasosBloques195 := 0
	for _, clave195 := range lista59 {
		if pasosPorBloque40[clave195] != 118 {
			continue
		}
		sumaPasosBloques195 += 118
		v195 := cientodieciocho195{clave: clave195, grupo: grupoPorBloque38[clave195]}
		for _, cont195 := range contaminadosLista40 {
			alcanzado195 := false
			for _, alc195 := range conjuntosAlcanzados45[cont195] {
				if alc195 == clave195 {
					alcanzado195 = true
					break
				}
			}
			if alcanzado195 {
				v195.alcance++
				v195.pasosAlc += pasosPorBloque40[cont195]
			}
		}
		visitados195 := map[recompilador.ClaveBloque]bool{clave195: true}
		cola195 := []recompilador.ClaveBloque{clave195}
		set195 := map[string]bool{}
		for len(cola195) > 0 {
			c195 := cola195[0]
			cola195 = cola195[1:]
			if c195 != clave195 && noEmisibles38[c195] && pasosPorBloque40[c195] == 0 {
				v195.k++
				set195[grupoPorBloque38[c195]] = true
			}
			for _, suc := range bloques[c195].Sucesores {
				if bloques[suc] == nil || visitados195[suc] {
					continue
				}
				visitados195[suc] = true
				cola195 = append(cola195, suc)
			}
		}
		grupos195 := []string{}
		for _, g195 := range grupos60 {
			if set195[g195] {
				grupos195 = append(grupos195, g195)
			}
		}
		v195.patron = "{" + strings.Join(grupos195, ",") + "}"
		cientodieciochos195 = append(cientodieciochos195, v195)
	}
	// Bloques con exactamente 119 pasos propios (A196): selección por predicado
	// exacto pasosPropios==119 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientodiecinueve196 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientodiecinueves196 := []cientodiecinueve196{}
	sumaPasosBloques196 := 0
	for _, clave196 := range lista59 {
		if pasosPorBloque40[clave196] != 119 {
			continue
		}
		sumaPasosBloques196 += 119
		v196 := cientodiecinueve196{clave: clave196, grupo: grupoPorBloque38[clave196]}
		for _, cont196 := range contaminadosLista40 {
			alcanzado196 := false
			for _, alc196 := range conjuntosAlcanzados45[cont196] {
				if alc196 == clave196 {
					alcanzado196 = true
					break
				}
			}
			if alcanzado196 {
				v196.alcance++
				v196.pasosAlc += pasosPorBloque40[cont196]
			}
		}
		visitados196 := map[recompilador.ClaveBloque]bool{clave196: true}
		cola196 := []recompilador.ClaveBloque{clave196}
		set196 := map[string]bool{}
		for len(cola196) > 0 {
			c196 := cola196[0]
			cola196 = cola196[1:]
			if c196 != clave196 && noEmisibles38[c196] && pasosPorBloque40[c196] == 0 {
				v196.k++
				set196[grupoPorBloque38[c196]] = true
			}
			for _, suc := range bloques[c196].Sucesores {
				if bloques[suc] == nil || visitados196[suc] {
					continue
				}
				visitados196[suc] = true
				cola196 = append(cola196, suc)
			}
		}
		grupos196 := []string{}
		for _, g196 := range grupos60 {
			if set196[g196] {
				grupos196 = append(grupos196, g196)
			}
		}
		v196.patron = "{" + strings.Join(grupos196, ",") + "}"
		cientodiecinueves196 = append(cientodiecinueves196, v196)
	}
	// Bloques con exactamente 120 pasos propios (A197): selección por predicado
	// exacto pasosPropios==120 sobre el inventario de A59 (sin hardcodear
	// claves/conteos/pasos). Por bloque: grupo con su cadena literal completa,
	// alcance-por-cierre sobre los 775 contaminados de A40/A45 (rotulado así,
	// no fan-in de cero) y patrón×k propios de su BFS.
	type cientoveinte197 struct {
		clave    recompilador.ClaveBloque
		grupo    string
		alcance  int
		pasosAlc int
		patron   string
		k        int
	}
	cientoveintes197 := []cientoveinte197{}
	sumaPasosBloques197 := 0
	for _, clave197 := range lista59 {
		if pasosPorBloque40[clave197] != 120 {
			continue
		}
		sumaPasosBloques197 += pasosPorBloque40[clave197]
		v197 := cientoveinte197{clave: clave197, grupo: grupoPorBloque38[clave197]}
		for _, cont197 := range contaminadosLista40 {
			alcanzado197 := false
			for _, alc197 := range conjuntosAlcanzados45[cont197] {
				if alc197 == clave197 {
					alcanzado197 = true
					break
				}
			}
			if alcanzado197 {
				v197.alcance++
				v197.pasosAlc += pasosPorBloque40[cont197]
			}
		}
		visitados197 := map[recompilador.ClaveBloque]bool{clave197: true}
		cola197 := []recompilador.ClaveBloque{clave197}
		set197 := map[string]bool{}
		for len(cola197) > 0 {
			c197 := cola197[0]
			cola197 = cola197[1:]
			if c197 != clave197 && noEmisibles38[c197] && pasosPorBloque40[c197] == 0 {
				v197.k++
				set197[grupoPorBloque38[c197]] = true
			}
			for _, suc := range bloques[c197].Sucesores {
				if bloques[suc] == nil || visitados197[suc] {
					continue
				}
				visitados197[suc] = true
				cola197 = append(cola197, suc)
			}
		}
		grupos197 := []string{}
		for _, g197 := range grupos60 {
			if set197[g197] {
				grupos197 = append(grupos197, g197)
			}
		}
		v197.patron = "{" + strings.Join(grupos197, ",") + "}"
		cientoveintes197 = append(cientoveintes197, v197)
	}
	// Ofensor espejo del bloque culpable: primera instrucción que viola
	// las reglas de validarEmision (emisor.go), citada por regla/opcode.
	ofensorPc38 := uint32(0)
	ofensorOp38 := "ninguno"
	reglaOfensor38 := "ninguno"
	if blkCulp := bloques[primerErrorCulpable38]; blkCulp != nil && primerErrorPaso38 >= 0 {
		buscar := func() (uint32, string, string) {
			for idx, ins := range blkCulp.Instrs {
				ultima := idx == len(blkCulp.Instrs)-1
				opNL := nombreOpCPU(ins.OpCPU)
				switch ins.Op {
				case recompilador.IROpMov, recompilador.IROpMovw, recompilador.IROpMovt, recompilador.IROpAdd, recompilador.IROpSub, recompilador.IROpCmp,
					recompilador.IROpAnd, recompilador.IROpOrr, recompilador.IROpEor, recompilador.IROpBic, recompilador.IROpMvn, recompilador.IROpRsb, recompilador.IROpAdc, recompilador.IROpTst:
					if ins.Rd >= 15 && ins.Op != recompilador.IROpCmp && ins.Op != recompilador.IROpTst {
						return ins.PC, opNL, "escribePC"
					}
					if ins.Rd >= 16 || ins.Rn >= 16 || ins.Rm >= 16 {
						return ins.PC, opNL, "registroFueraDelBanco"
					}
					if ins.PorRegistro {
						return ins.PC, opNL, "desplazamientoPorRegistro"
					}
				case recompilador.IROpBLX:
					if ins.Tipo != cpu.OperandoInmediato {
						return ins.PC, opNL, "blxPorRegistro"
					}
					if !ultima {
						return ins.PC, opNL, "blxNoTerminal"
					}
				case recompilador.IROpB, recompilador.IROpCbz, recompilador.IROpCbnz, recompilador.IROpBL:
					if !ultima {
						return ins.PC, opNL, "ramaNoTerminal"
					}
					if ins.Rt >= 16 {
						return ins.PC, opNL, "rtFueraDelBanco"
					}
				case recompilador.IROpSVC:
					if !ultima {
						return ins.PC, opNL, "svcNoTerminal"
					}
				case recompilador.IROpLDR, recompilador.IROpSTR:
					esLdrPc := ins.Op == recompilador.IROpLDR && ins.OpCPU == cpu.OperacionLDR && ins.Rd == 15
					if esLdrPc && !ultima {
						return ins.PC, opNL, "ldrAPcNoTerminal"
					}
					if !esLdrPc && ins.Rd >= 15 {
						return ins.PC, opNL, "cargaAlmacenamientoAPc"
					}
					if (ins.OpCPU == cpu.OperacionLDRD || ins.OpCPU == cpu.OperacionSTRD) && ins.Ra >= 15 {
						return ins.PC, opNL, "raIgualPc"
					}
					if ins.Rd >= 16 || ins.Rn >= 16 || ins.Rm >= 16 || ins.Ra >= 16 {
						return ins.PC, opNL, "registroFueraDelBanco"
					}
					if ins.PorRegistro {
						return ins.PC, opNL, "desplazamientoPorRegistro"
					}
				case recompilador.IROpLdm, recompilador.IROpStm:
					if ins.Rn >= 16 {
						return ins.PC, opNL, "registroFueraDelBanco"
					}
				case recompilador.IROpBXLR:
					if !ultima {
						return ins.PC, opNL, "bxLrNoTerminal"
					}
				default:
					return ins.PC, opNL, "operacionFueraDelSubconjunto"
				}
			}
			switch blkCulp.Termino {
			case recompilador.TerminoSVC:
				if len(blkCulp.Instrs) == 0 || blkCulp.Instrs[len(blkCulp.Instrs)-1].Op != recompilador.IROpSVC {
					return blkCulp.Clave.Dir, "ninguna", "terminoSvcSinSvcTerminal"
				}
			case recompilador.TerminoIndirecto:
				ult := blkCulp.Instrs[len(blkCulp.Instrs)-1]
				esLdrPc := ult.Op == recompilador.IROpLDR && ult.OpCPU == cpu.OperacionLDR && ult.Rd == 15
				if ult.Op != recompilador.IROpBXLR && !(ult.Op == recompilador.IROpLdm && ult.RLista&(1<<15) != 0) && !esLdrPc {
					return ult.PC, nombreOpCPU(ult.OpCPU), "terminoIndirectoNoEmisible"
				}
			case recompilador.TerminoCaida, recompilador.TerminoRamaDirecta:
			default:
				return blkCulp.Clave.Dir, "ninguna", "terminoFueraDelSubconjunto"
			}
			return 0, "ninguno", "ninguno"
		}
		ofensorPc38, ofensorOp38, reglaOfensor38 = buscar()
	}

	total := len(traza)
	pctCubierto := 0.0
	rachaMedia := 0.0
	if total > 0 {
		pctCubierto = 100 * float64(visitasCubiertas) / float64(total)
	}
	if rachas > 0 {
		rachaMedia = float64(visitasCubiertas) / float64(rachas)
	}
	porBloque := time.Duration(0)
	if bloquesPre > 0 {
		porBloque = tiempoDesc / time.Duration(bloquesPre)
	}
	fmt.Printf("PERFIL_A2 pasosTraza=%d erroresInterp=%d eventosEntregados=%d pcsUnicas=%d entrada=%s pasosMaquina=%d pcFinal=0x%X eventosBucle=%d\n",
		total, erroresInterp, eventos, len(ordenUnicas), entrada, m.Pasos, m.Registros.R[15], m.HLE.EventosBucle)
	fmt.Printf("COBERTURA ponderada=%.2f%% visitasCubiertas=%d unicasCubiertas=%d rachaMediaCubierta=%.3f rachas=%d rachaMaxCubierta=%d\n",
		pctCubierto, visitasCubiertas, unicasCubiertas, rachaMedia, rachas, rachaMax)
	fmt.Printf("BLOQUES totales=%d compilables=%d instrucciones=%d soportadas=%d nosoportadas=%d servicios=%d\n",
		bloquesPre, compilables, resumen.Instrucciones, resumen.Soportadas, resumen.NoSoportadas, resumen.Servicios)
	fmt.Printf("FALLBACKS visitas=%d unicas=%d erroresDescubrimiento=%d llamadasDescubrimientoExtra=%d\n",
		total-visitasCubiertas, len(ordenUnicas)-unicasCubiertas, erroresDesc, llamadasExtra)
	// Desglose determinista de no soportadas por operación decodificada:
	// cuenta desc, desempate por número de operación ascendente. Se usa la
	// foto previa a la extensión dinámica (porOpPre) para no alterar el
	// predicado de cobertura publicado.
	tiposOp := make([]cpu.Operacion, 0, len(porOpPre))
	for op := range porOpPre {
		tiposOp = append(tiposOp, op)
	}
	sort.Slice(tiposOp, func(i, j int) bool {
		if porOpPre[tiposOp[i]] != porOpPre[tiposOp[j]] {
			return porOpPre[tiposOp[i]] > porOpPre[tiposOp[j]]
		}
		return tiposOp[i] < tiposOp[j]
	})
	partesOp := make([]string, 0, len(tiposOp))
	for _, op := range tiposOp {
		partesOp = append(partesOp, fmt.Sprintf("%s(%d)=%d", nombreOpCPU(op), op, porOpPre[op]))
	}
	fmt.Printf("NOSOPORTADAS_POR_OP %s\n", strings.Join(partesOp, " "))
	pctVFP := 0.0
	if total > 0 {
		pctVFP = 100 * float64(visitasVFP) / float64(total)
	}
	fmt.Printf("VISITAS_BLOQUES_VFP visitas=%d pct=%.2f%% unicas=%d bloquesConVFP=%d\n",
		visitasVFP, pctVFP, len(unicasVFP), bloquesConVFP)
	fmt.Printf("TIEMPO frioDescubrimiento=%s frioPorBloque=%s calienteInterpTraza=%s calienteEjecucionIR=%s pasosIR=%d bloquesIR=%d fronteraIR=%s\n",
		tiempoDesc, porBloque, tiempoInterp, tiempoHot, pasosTotalIR, bloquesTotalIR, fr.Motivo)
	// A/B en condiciones equivalentes (A21): intérprete (traza) frente a
	// conexión IR-Go desde el mismo estado inicial. Los pasos/s de la ruta
	// IR son solo sobre su ventana ejecutada (hasta la frontera), sin
	// extrapolar; el emisor WASM no participa en esta ruta.
	pasosInterp := float64(total)
	pasosIR := float64(pasosTotalIR)
	fmt.Printf("RUTA_INTERPRETE pasos=%d tiempo=%s pasosPorSegundo=%.0f\n",
		total, tiempoInterp, pasosInterp/tiempoInterp.Seconds())
	detalleDestinos := "ninguno"
	if len(destinosAnadidos) > 0 {
		partes := make([]string, 0, len(destinosAnadidos))
		for _, d := range destinosAnadidos {
			partes = append(partes, fmt.Sprintf("%s:visitas=%d", d, conteoTraza[d]))
		}
		detalleDestinos = strings.Join(partes, ",")
	}
	if errConexion != nil {
		fmt.Printf("RUTA_IR_CONEXION via=EjecutarParaEjecucion-Go RECHAZADA error=%q pasosIR=%d tiempoGuardia=%s tiempoCalientePuro=%s\n", errConexion.Error(), pasosTotalIR, tiempoGuardia, tiempoHot)
	} else {
		fmt.Printf("RUTA_IR_CONEXION via=EjecutarParaEjecucion-Go(puro tras guarda) pasosIR=%d bloquesIR=%d tiempoGuardia=%s tiempoCalientePuro=%s pasosPorSegundo=%.0f motivo=%s pc=0x%X thumb=%v\n",
			pasosTotalIR, bloquesTotalIR, tiempoGuardia, tiempoHot, pasosIR/tiempoHot.Seconds(), fr.Motivo, fr.PC, fr.Thumb)
	}
	detalleBloques := "ninguno"
	if len(detalleBloquesDinamicos) > 0 {
		detalleBloques = strings.Join(detalleBloquesDinamicos, ",")
	}
	fmt.Printf("VENTANA_DINAMICA destinosAnadidos=%d detalle=%s bloquesDesdeDestino=%d detalleBloques=%s guardaPreBlxReg=%v guardaPreSVC=%v blxRegPrefijoEjecutado=%d ejecutadosAntesFrontera=%d tiempoDescDinamico=%s\n",
		len(destinosAnadidos), detalleDestinos, bloquesDesdeDestino, detalleBloques, hayBlxPre, haySVCPre, blxRegPrefijo, ejecutadosAntesFrontera, tiempoDescDinamico)
	fmt.Printf("FALLBACK_CONEXION pasosInterpretador=%d restoVentana=%d declaracion=ventanaComparableHastaFrontera\n",
		ejecutadosAntesFrontera, total-ejecutadosAntesFrontera)
	fmt.Printf("EQUIVALENCIA_EN_FRONTERA ventanaHastaPasos=%d registros=%v cpsr=%v pc=%v thumb=%v memoriaCompleta=%v\n",
		ejecutadosAntesFrontera, eqRegs, eqCPSR, eqPC, eqThumb, eqMem)
	// Tabla A25 en la ventana comparable (sin extrapolar a los 10M ni
	// afirmar ventaja): IR-Go con guarda y frío aparte frente a WASM
	// emitido sobre el cierre acotado (emisión mediana de N,
	// instanciación Node con cronómetro propio y ejecución Node con el
	// suyo, nunca mezclados; carga de imagen/marco fuera de ambos).
	fmt.Printf("A25_IR_GO ventanaPasos=%d bloquesIR=%d tiempoCalientePuro=%s tiempoGuardia=%s tiempoFrioDescubrimiento=%s tiempoDescDinamico=%s equivalenciaConInterprete=%v\n",
		ejecutadosAntesFrontera, bloquesTotalIR, tiempoHot, tiempoGuardia, tiempoDesc, tiempoDescDinamico, eqRegs && eqCPSR && eqPC && eqThumb && eqMem)
	fmt.Printf("A25_WASM_EMITIDO bloquesRuta=%d clavesRuta=[%s] bloquesCierre=%d clavesCierre=[%s] cierreExcedido=%v paginas=%d intentosEmision=%d exitosEmision=%d tamModulo=%d tiempoEmisionMediana=%s tiempoInstanciacionMedianaNode=%s tiempoEjecucionMedianaNode=%s errorEmision=%q incompatiblesCierre=%s destinoAnadido=%s instanciacionNode=%s ejecucionNode=%s\n",
		len(rutaClaves), strings.Join(partesRuta, ","), len(cierreClaves), strings.Join(partesCierre, ","), cierreExcedido, paginasWasm, intentosHechos, exitosEmision, tamModulo, medianaEmision, medianaInstanciacion, medianaEjecucion, errEmisionStr, incompatDetalle, detalleBloques, instanciacionStr, ejecucionWasmStr)
	fmt.Printf("A25_EQUIVALENCIA_WASM_IR registros=%v cpsr=%v pcDir=%v thumb=%v memoriaFueraMarco=%v estado=%d id=%d equivalenciaWasm=%v notaMarco=bytes[0,76)_excluidos_por_solape_ABI\n",
		eqWasmRegs, eqWasmCPSR, eqWasmPCDir, eqWasmThumb, eqWasmMem, wasmEstado, wasmId, equivalenciaWasm)
	fmt.Println("A25_DECLARACION ventanaComparable=27pasos declarada; prohibidoExtrapolarA10M; sinVentajaAfirmada; emision_instanciacion_ejecucion_cronometradas_aparte")
	fmt.Printf("A26_IR_RUTA5 guardaRutaOk=%v tiempoGuardiaRuta=%s pasosIR=%d bloquesIR=%d motivo=%s pc=0x%X thumb=%v tiempoCalientePuro=%s conjunto=ruta5sinSVC\n",
		errGuardiaRuta == nil, tiempoGuardiaRuta, fr5.Instrucciones, fr5.Bloques, fr5.Motivo, fr5.PC, fr5.Thumb, tiempoIR5)
	fmt.Printf("A26_TRASPASO pasos=%d tiempoDrive=%s estadoIdentico=%v registros=%v cpsr=%v pc=%v thumb=%v memoriaCompleta=%v notaSetupExcluido=comoEnA21\n",
		hechosTraspaso, tiempoTraspaso, eqTraspaso, eqTraspasoRegs, eqTraspasoCPSR, eqTraspasoPC, eqTraspasoThumb, eqTraspasoMem)
	fmt.Printf("A26_CONTINUACION ventanaExtendida=%d pasosMixto=%d tiempoInterpDespues=%s tiempoInterpPuroReferencia=%s pasosPuro=%d\n",
		ventanaExtendidaA26, hechosMixto, tiempoInterpDespues, tiempoInterpPuro, hechosPuroA27)
	fmt.Printf("A26_EQUIVALENCIA_FINAL_MIXTA registros=%v cpsr=%v pc=%v thumb=%v memoriaCompleta=%v equivalenciaMixta=%v pasoDivergente=%d\n",
		eqFinalRegs, eqFinalCPSR, eqFinalPC, eqFinalThumb, eqFinalMem, eqFinalMixta, pasoDivergenteA26)
	fmt.Println("A26_DECLARACION ventanaMixtaDeclarada=1MpasosOEsperaDeclaradaSinExtrapolar10M; sinVentajaAfirmada; tramosCronometradosAparte; guardaA17Intacta")
	fmt.Printf("A27_WASM_TRAMO tiempoEmisionMediana=%s tiempoInstanciacionMedianaNode=%s tiempoEjecucionMedianaNode=%s estado=%d id=%d notaMarco=ultimaInstanciaDeLaMedicionNode notaInstanciacion=soloInstantiate_copiaDeImagenFueraDeAmbosCronometros\n",
		medianaEmision, medianaInstanciacion, medianaEjecucion, wasmEstado, wasmId)
	fmt.Printf("A27_TRASPASO pasos=%d tiempoDrive=%s estadoIdentico=%v registros=%v cpsr=%v pc=%v thumb=%v memoriaFueraMarco=%v notaSetupExcluido=comoEnA26 notaMetodo=driveRealSinTrasplante\n",
		hechosTraspasoWasm, tiempoDriveWasm, eqTraspasoWasm, eqTraspasoWasmRegs, eqTraspasoWasmCPSR, eqTraspasoWasmPC, eqTraspasoWasmThumb, eqTraspasoWasmMem)
	fmt.Printf("A27_CONTINUACION ventanaExtendida=%d pasosMixtoWasm=%d tiempoInterpDespues=%s\n",
		ventanaExtendidaA26, hechosMixtoWasmA27, tiempoInterpDespuesWasm)
	fmt.Printf("A27_EQUIVALENCIA_FINAL_MIXTA_WASM registros=%v cpsr=%v pc=%v thumb=%v memoriaCompleta=%v equivalenciaMixtaWasm=%v pasoDivergente=-1 localizacion=%s\n",
		eqFinalWasmRegs, eqFinalWasmCPSR, eqFinalWasmPC, eqFinalWasmThumb, eqFinalWasmMem, eqFinalMixtaWasm, localizacionWasm)
	fmt.Println("A27_DECLARACION ventanaMixtaWasmDeclarada=1Mpasos_sinExtrapolar10M; sinVentajaAfirmada; instanciacionDominaCostePorVentanaMedido; emision_instanciacion_ejecucion_aparte")
	for _, cp := range checkpointsA29 {
		fmt.Printf("A29_CHECKPOINT paso=%d registros=%v cpsr=%v pc=%v thumb=%v memoriaCompleta=%v equivalencia=%v hechosMixto=%d hechosPura=%d tiempoMixtoTramo=%s tiempoPuroTramo=%s\n",
			cp.paso, cp.regs, cp.cpsr, cp.pc, cp.thumb, cp.mem, cp.eq, cp.hechosMixto, cp.hechosPura, cp.tMixto, cp.tPuro)
	}
	fmt.Printf("A29_FINOS checkpoints=%d comparaciones=%d todosTrue=%v primerCheckpointDivergente=%d pasoExactoDivergente=-1 cotaSuperiorInferida=%d intervalo=%s cotaMedidaExacta=false localizacion=%s sondasBiseccion=%d nota=comparacionCada100kPorSha256DeMemoriaCompleta_sinLockstepPasoAPasoSalvoBiseccion declaracion=ventanaCompletaDeLaTraza_sinExtrapolarMasAlla_sinVentajaAfirmada\n",
		len(checkpointsA29), len(checkpointsA29), todosTrueA29, primerDivergenteA29, cotaSuperiorA29, intervaloDivergenteA29, localizacionA29, sondasBiseccionA29)
	if primerDivergenteControl >= 0 {
		for _, cp := range checkpointsControl {
			if cp.paso == primerDivergenteControl {
				fmt.Printf("A29_CONTROL_PRIMER_DIVERGENTE paso=%d registros=%v cpsr=%v pc=%v thumb=%v memoriaCompleta=%v equivalencia=%v hechosMixto=%d hechosPura=%d\n",
					cp.paso, cp.regs, cp.cpsr, cp.pc, cp.thumb, cp.mem, cp.eq, cp.hechosMixto, cp.hechosPura)
				break
			}
		}
	}
	fmt.Printf("A29_CONTROL_PURO_PURO checkpoints=%d comparaciones=%d todosTrue=%v primerCheckpointDivergente=%d nota=mismoProtocoloSegmentadoSecuencialSinWasm\n",
		len(checkpointsControl), len(checkpointsControl), todosTrueControl, primerDivergenteControl)
	fmt.Printf("A30_LOCKSTEP intervalo=(%d,%d] eqEnPrevGood=%v pasoExacto=%d pcMixtaAntes=0x%X pcPuraAntes=0x%X palabraMixta=0x%08X palabraPura=0x%08X thumbMixtaAntes=%v thumbPuraAntes=%v registros=%v cpsr=%v pc=%v thumb=%v memoria=%v primerByteDiff=%d localizacion=%s\n",
		prevGoodObservadoA29, primerDivergenteA29, eqEnPrevGoodA30, pasoExactoA30, pcMixAntesA30, pcPuraAntesA30, palabraMixA30, palabraPuraA30, thumbMixAntesA30, thumbPuraAntesA30, eqRegsA30, eqCpsrA30, eqPcA30, eqThumbA30, eqMemA30, primerByteDiffA30, localizacionA30)
	fmt.Printf("A31_PRIMERA_APARICION pasoPrimeraSVC=%d pasoPrimerBLXreg=%d claseGlobal=%s conteoSVC=%d conteoBLXreg=%d pasosSinOpEnMapa=%d\n",
		primerSVC31, primerBLX31, claseGlobal31, conteoSVC31, conteoBLX31, pasosSinOp31)
	fmt.Printf("A31_SEGMENTOS segmentos=%d claseA=%d claseB=%d claseC=%d claseD=%d pasosA=%d pasosB=%d pasosC=%d pasosD=%d decodificados=%d decSVC=%d decBLXreg=%d residualFueraImagen=%d residualInvalida=%d sumaClases=%d totalTraza=%d notaD=svcInalcanzableNoMedibleSinRutaHipotetica_d0PorDefinicionDeSegmento\n",
		totalSegA31, segCountA31["a"], segCountA31["b"], segCountA31["c"], segCountA31["d"], segPasosA31["a"], segPasosA31["b"], segPasosA31["c"], segPasosA31["d"], decodificados31, decSVC31, decBLX31, residualFuera31, residualInvalida31, segPasosA31["a"]+segPasosA31["b"]+segPasosA31["c"]+segPasosA31["d"], len(traza))
	fmt.Printf("A31_GUARDA_LECTURA pctPasosTrayectoA=%.2f%% sobreTotalDeTraza nota=guardaConjuntoCompletoRechazariaEl100PorCentoComoUnaVentanaSiContieneAmbos_sinImplementarGuardaPorTrayectoNiAfirmarVelocidad\n",
		pctPasosA31)
	fmt.Printf("A33_BLX_DESTINOS total=%d distintos=%d top10=[%s] sumaTop10=%d desajustes=%d inversosPrefiltro=%d pasoTruncado=%d tiempoRegistro=%s nota=destinoRmAntesDelSaltoClaveDirThumb\n",
		totalBLX33, len(conteosDest33), topDest33, sumaTopDest33, desajustes33, inversos33, pasoTruncado33, tiempoRegistroDestinos)
	fmt.Printf("A33_BLX_DESTINOS_CLASEA total=%d distintos=%d top10=[%s] sumaTop10=%d nota=segmentosClaseAdeA32\n",
		totalBLXA33, len(conteosDestA33), topDestA33, sumaTopDestA33)
	for _, linea := range lineasA34 {
		fmt.Println(linea)
	}
	fmt.Printf("A35_LLEGADA verificadas=%d desajustes=%d primerDesajustePaso=%d nota=traza[paso+1]==destinoDirThumb\n",
		llegadasVerificadas33, desajustesLlegada33, primerDesajustePaso33)
	if primerDesajustePaso33 >= 0 {
		fmt.Printf("A35_DESAJUSTE_PRIMERO paso=%d destino=%s pcSiguiente=%s siguienteEsSVCClasificado=%v siguienteEnMapa=%v desajustesSigEsSVC=%d desajustesSigEsDestinoRegistrado=%d desajustesSigEnMapa=%d nota=fronteraDeEventoEntreMediasNoMedibleDesdeTraza\n",
			primerDesajustePaso33, primerDesajusteDestino33, primerDesajustePC33, primerDesajusteEsSVC33, primerDesajusteEnMapa33, desajusteSigEsSVC33, desajusteSigEsDestino33, desajusteSigEnMapa33)
	}
	for _, linea := range lineasA35PorDestino {
		fmt.Println(linea)
	}
	fmt.Printf("A36_TRAYECTO seleccionadas=%d criterio=primeras200MasCada5000 comparadas=%d identicas=%d primerDivergente=%d eqTraspasoWasm=%v paso100000EnSeleccion=%s primerPasoSel=%d ultimoPasoSel=%d tiempoMixtaFronteras=%s tiempoPuraFronteras=%s nota=fasesSecuencialesMixtaGrabaYPuraContrasta_sinEntrelazarMaquinas_cronometroSoloEntreSegmentos\n",
		len(seleccionadas36), len(seleccionadas36), identicas36, primerDivergente36, eqTraspasoWasm, paso100000EnSeleccion36, primerPasoSel36, ultimoPasoSel36, tiempoMixtaFronteras, tiempoPuraFronteras)
	if primerDivergente36 >= 0 {
		fmt.Printf("A36_PRIMER_DIVERGENTE paso=%d campos=%s nota=sinLockstepPasoAPasoEnSegmentado\n",
			primerDivergente36, camposDivergente36)
	}
	fmt.Printf("A36_CONTROL_PURO_PURO seleccionadas=%d comparadas=%d identicas=%d primerDivergente=%d tiempoControlA=%s tiempoControlB=%s nota=mismoProtocoloSegmentadoSecuencialSinTramoWasm\n",
		len(seleccionadas36), len(seleccionadas36), identicasControl36, primerDivergenteControl36, tiempoControlA, tiempoControlB)
	fmt.Printf("A38_VENTANAS ventanas=%d bloquesNuevosTotales=%d ventanasCon0Nuevos=%d intentadas=%d exitosas=%d errorEmision=%d errorInstanciacion=%d tiempoEmisionTotal=%s tiempoInstanciacionTotal=%s medianaEmisionVentanaIntentada=%s medianaInstanciacionVentanaExitosas=%s nota=modeloAcumulativoCacheMasCierreSucesores_sinNuevosNoEmiteNiInstancia_cronometroSoloEntreFases\n",
		len(ventanasA38), len(cacheBloquesA38), ventanasSinNuevos38, len(tiemposEmi38), exitosas38, ventanasErrorEmi38, ventanasErrorInst38, tiempoEmisionTotal38, tiempoInstTotal38, medianaEmision38, medianaInst38)
	culpableStr38 := "ninguno"
	if primerErrorPaso38 >= 0 {
		culpableStr38 = primerErrorCulpable38.String()
	}
	fmt.Printf("A39_PRIMER_ERROR pasoLimite=%d bloqueCulpable=%s entradaPor=%s ofensorPc=%d opOfensor=%s regla=%s errorEmisor=%q\n",
		primerErrorPaso38, culpableStr38, primerErrorEntrada38, ofensorPc38, ofensorOp38, reglaOfensor38, primerErrorTexto38)
	fmt.Printf("A39_CENSO compilables=%d emisibles=%d noEmisibles=%d fueraDePredicado=%d pasosEnNoEmisibles=%d blxEnNoEmisibles=%d svcEnNoEmisibles=%d grupos=[%s] nota=oraculoSingletonEmitirWASMConPaginas1_suExitoEsEmisibleEnConjuntoCerrado\n",
		compilables38, emisibles38, len(noEmisibles38), fueraDePredicado38, pasosNoEmisibles38, blxEnNoEmisibles38, svcEnNoEmisibles38, strings.Join(partesGrupos38, ";"))
	fmt.Printf("A40_CIERRES singletonEmisibles=%d limpios=%d contaminados=%d suma=%d pasosLimpios=%d pasosContaminados=%d pasosSingletonEmisibles=%d limpiosSinFueraDePredicado=%d pasosLimpiosSinFueraDePredicado=%d cierresConFueraDePredicado=%d cierresConReencuentro=%d cierresConSucesorFueraDelMapa=%d sucesoresFueraDelMapaDistintos=%d nota=cierreIncluyePropioBFSConVisitados_siempreTerminaEnMapaFinito_reencuentroAristaAVisitado_sucesorFueraNoExpandidoComoA38\n",
		len(singletonEmisibles38), limpios40, contaminados40, limpios40+contaminados40, pasosLimpios40, pasosContaminados40, pasosLimpios40+pasosContaminados40, limpiosSinFuera40, pasosLimpiosSinFuera40, cierresConFueraPredicado40, cierresConReencuentro40, cierresConSucesorFuera40, len(sucesoresFueraDistintos40))
	fmt.Printf("A41_TOP_CONTAMINADOS n=%d sumaTop10=%d resto=%d totalPasosContaminados=%d top=[%s] nota=ordenPasosDescDesempateClave_cierrePisaGruposDeLos103AlcanzadosEnBFS_ningunoEsPropioPorSerSingletonEmisible\\n",
		len(contaminadosLista40), sumaTop10Contaminados41, pasosContaminados40-sumaTop10Contaminados41, pasosContaminados40, strings.Join(partesTopContaminados41, ";"))
	fmt.Printf("A41_TOP_NOEMISIBLES n=%d sumaTop10=%d resto=%d totalPasosNoEmisibles=%d top=[%s] nota=ordenPasosDescDesempateClave\\n",
		len(noEmisiblesOrdenados41), sumaTop10NoEmisibles41, pasosNoEmisibles38-sumaTop10NoEmisibles41, pasosNoEmisibles38, strings.Join(partesTopNoEmisibles41, ";"))
	fmt.Printf("A42_FAMILIAS filas=[%s] nota=excluirSoloEseGrupoDelConjunto103_sobreMismosCierresA40_liberadoSiTodosSusGruposAlcanzadosSonEseGrupo_filasDisjuntasSinDobleConteo\n",
		strings.Join(partesFamilias42, ";"))
	fmt.Printf("A42_UNION liberadosPorAlgunaFamilia=%d pasosLiberados=%d multigrupoNoLiberadosPorNinguna=%d pasosMultigrupo=%d totalContaminados=%d nota=ningunBloqueSeLiberaConDosFamiliasExclusionSimpleSoloCambiaClasificacionNoAlcanzabilidad\n",
		unionLiberados42, pasosUnionLiberados42, contaminados40-unionLiberados42, pasosContaminados40-pasosUnionLiberados42, contaminados40)
	fmt.Printf("A42_COMBINADO excluyeGrupos=%d liberados=%d pasosLiberados=%d restantes=%d pasosRestantes=%d criterio=desplazamientoDominaTopNoEmisibleA41_yMulMlaDelTopContaminadoA41\n",
		len(excluidosCombinado42), liberadosCombinado42, pasosLiberadosCombinado42, contaminados40-liberadosCombinado42, pasosContaminados40-pasosLiberadosCombinado42)
	for _, ct43 := range culpablesTop43Lista {
		fmt.Printf("A43_CULPABLES bloque=%s pasosBloque=%d nCulpables=%d sumaPasosCulpables=%d culpables=[%s] nota=conjuntoAlcanzadoPorBFSdesdeEseBloque_sinCadenaDeSucesoresInferida\n",
			ct43.bloque.String(), ct43.pasos, ct43.nCulpables, ct43.sumaPasos, strings.Join(ct43.partes, ";"))
	}
	fmt.Printf("A44_ELEGIDOS criterio=top2NoEmisiblesPorPasosPropiosA41 culpableA=%s pasosA=%d grupoA=%s culpableB=%s pasosB=%d grupoB=%s\n",
		culpableA44.String(), pasosPorBloque40[culpableA44], grupoPorBloque38[culpableA44], culpableB44.String(), pasosPorBloque40[culpableB44], grupoPorBloque38[culpableB44])
	fmt.Printf("A44_FANIN alcanzaA=%d pasosAlcanzanA=%d alcanzaB=%d pasosAlcanzanB=%d alcanzaAmbos=%d pasosAlcanzanAmbos=%d totalContaminados=%d totalPasosContaminados=%d nota=fanInSobreLos775DeA40BFSRecomputadoPorBloque\n",
		alcanzanA44, pasosAlcanzanA44, alcanzanB44, pasosAlcanzanB44, alcanzanAmbos44, pasosAlcanzanAmbos44, contaminados40, pasosContaminados40)
	fmt.Printf("A44_SENSIBILIDAD soloA=%d pasosSoloA=%d soloB=%d pasosSoloB=%d ambos=%d pasosAmbos=%d restantesAmbos=%d pasosRestantesAmbos=%d nota=exclusionPorBloqueConcretoDelConjunto103_liberadoSiConjuntoAlcanzadoContenidoEnExcluidos_ningunoEnAmbasFilasSimples\n",
		liberadosSoloA44, pasosLiberadosSoloA44, liberadosSoloB44, pasosLiberadosSoloB44, liberadosAmbos44, pasosLiberadosAmbos44, contaminados40-liberadosAmbos44, pasosContaminados40-pasosLiberadosAmbos44)
	for _, cj45 := range conjuntos45 {
		gruposFuera45 := make([]string, 0, len(cj45.gruposFuera))
		for g45 := range cj45.gruposFuera {
			gruposFuera45 = append(gruposFuera45, g45)
		}
		sort.Strings(gruposFuera45)
		fmt.Printf("A45_CONJUNTO origen=%s excluye=%d liberados=%d pasosLiberados=%d restantes=%d pasosRestantes=%d relevantes=%d culpablesFueraDistintos=%d gruposFuera=[%s] nota=liberadoSiAlcanzadosContenidosEnConjuntoExcluido_detalleFueraSoloSobreRelevantes\n",
			cj45.origen.String(), cj45.nExcluye, cj45.liberados, cj45.pasosLib, contaminados40-cj45.liberados, pasosContaminados40-cj45.pasosLib, cj45.relevantes, len(cj45.fuera), strings.Join(gruposFuera45, "+"))
	}
	fmt.Printf("A46_UNION excluyeUnion=%d liberados=%d pasosLiberados=%d restantes=%d pasosRestantes=%d sumaFilasSeparadasBloques=%d sumaFilasSeparadasPasos=%d liberadosPorAlgunoSeparado=%d pasosPorAlgunoSeparado=%d liberadosPorMasDeUnoSeparado=%d pasosPorMasDeUno=%d soloPorUnionCruzados=%d pasosSoloPorUnion=%d nota=recalculoPorSubconjuntoSobreUnion_noSumaDeFilasA45\n",
		len(union46), liberadosUnion46, pasosLiberadosUnion46, contaminados40-liberadosUnion46, pasosContaminados40-pasosLiberadosUnion46, sumaFilasBloques46, sumaFilasPasos46, porAlguno46, pasosPorAlguno46, porMasDeUno46, pasosPorMasDeUno46, liberadosUnion46-porAlguno46, pasosLiberadosUnion46-pasosPorAlguno46)
	fmt.Printf("A47_GRUPOS_RESTANTES restantes=%d multigrupoResidual=%d filas=[%s] nota=restanteQuePisaDosGruposCuentaEnAmbasFilasTambienEnPasos_sumaFilasNoEsTotal684\\n",
		len(restantes47), restantesMultigrupo47, strings.Join(partesGrupos47, ";"))
	fmt.Printf("A47_TOP_RESTANTES sumaTop10=%d resto=%d totalPasosRestantes=%d top=[%s] nota=ordenPasosDescDesempateClave\n",
		sumaTopRestantes47, (pasosContaminados40-pasosLiberadosUnion46)-sumaTopRestantes47, pasosContaminados40-pasosLiberadosUnion46, strings.Join(partesTopRestantes47, ";"))
	fmt.Printf("A48_CULPABLES_RESTANTE bloque=%s pasosBloque=%d nAlcanzados=%d alcanzadosEnUnionExcluida=%d nResidues=%d sumaPasosResidues=%d culpables=[%s] nota=conjuntoResiduoAlcanzadoPorBFSdesdeEseBloque_sinCadenaDeSucesoresInferida\n",
		bloque48.String(), pasosPorBloque40[bloque48], nAlcanzados48, nEnUnion48, len(culpablesResiduales48), sumaPasosResiduales48, strings.Join(partesCulpables48, ";"))
	fmt.Printf("A49_UNION21 excluye=%d liberadosEntreRestantes=%d pasosLiberadosEntreRestantes=%d restantesTras21=%d pasosRestantesTras21=%d liberadosTotales=%d pasosTotales=%d solapeCon13=%d pasosSolape=%d nota=incrementalSobreRestantesDeA46_recalculoPorSubconjunto_noRestaDeFilas\n",
		len(union2149), incremental49, pasosIncremental49, len(restantes47)-incremental49, (pasosContaminados40-pasosLiberadosUnion46)-pasosIncremental49, liberados21_49, pasos21_49, solape49, pasosSolape49)
	fmt.Printf("A50_GRUPOS_RESTANTES restantes=%d multigrupoResidual=%d filas=[%s] nota=restanteQuePisaDosGruposCuentaEnAmbasFilasTambienEnPasos_sumaFilasNoEsTotalRestantesNiSusPasos\n",
		len(restantes50), restantesMultigrupo50, strings.Join(partesGrupos50, ";"))
	fmt.Printf("A50_TOP_RESTANTES sumaTop10=%d resto=%d totalPasosRestantes=%d top=[%s] nota=ordenPasosDescDesempateClave\n",
		sumaTopRestantes50, totalPasosRestantes50-sumaTopRestantes50, totalPasosRestantes50, strings.Join(partesTopRestantes50, ";"))
	fmt.Printf("A51_SENSIBILIDAD excluyeTotal=%d desplazamientoResidual=%d liberadosEntreRestantes=%d pasosLiberados=%d restantes=%d pasosRestantes=%d tocanDesplazamientoResidual=%d liberadosDeLosQueTocan=%d noLiberadosQueTocanYPisanOtraFamilia=%d pasosNoLiberadosQueTocan=%d filaPasosDesplazamientoA50=%d nota=recalculoPorSubconjunto21MasResidual_sinRestarFilasA50\n",
		len(excluidos51), len(residDesp51), liberados51, pasosLiberados51, len(restantes50)-liberados51, totalPasosRestantes50-pasosLiberados51, tocanDesp51, liberadosQueTocan51, noLiberadosQueTocan51, pasosNoLiberadosQueTocan51, pasosPorGrupo50[grupoDesp51])
	fmt.Printf("A52_SENSIBILIDAD excluyeTotal=%d blxRegResidual=%d liberadosEntreRestantes=%d pasosLiberados=%d restantes=%d pasosRestantes=%d tocanBlxRegResidual=%d liberadosDeLosQueTocan=%d noLiberadosQueTocanYPisanOtraFamilia=%d pasosNoLiberadosQueTocan=%d filaPasosBlxRegA50=%d bloqueSolapeA51=%s pasosBloqueSolapeA51=%d liberadoEnA52=%v nota=recalculoPorSubconjunto30MasBlxRegResidual_sinRestarFilas\n",
		len(excluidos52), len(residBlx52), liberados52, pasosLiberados52, len(restantesTras51_52)-liberados52, totalPasosTras51_52-pasosLiberados52, tocanBlx52, liberadosQueTocanBlx52, noLiberadosQueTocanBlx52, pasosNoLiberadosQueTocanBlx52, pasosPorGrupo50[grupoBlx52], bloqueSolape51.String(), pasosPorBloque40[bloqueSolape51], solape51Liberado52)
	fmt.Printf("A53_GRUPOS_RESTANTES restantes=%d multigrupoResidual=%d filas=[%s] nota=restanteQuePisaDosGruposCuentaEnAmbasFilasTambienEnPasos_sumaFilasNoEsTotalRestantesNiSusPasos\n",
		len(restantes53), restantesMultigrupo53, strings.Join(partesGrupos53, ";"))
	fmt.Printf("A53_TOP_RESTANTES sumaTop10=%d resto=%d totalPasosRestantes=%d top=[%s] nota=ordenPasosDescDesempateClave\n",
		sumaTopRestantes53, totalPasosRestantes53-sumaTopRestantes53, totalPasosRestantes53, strings.Join(partesTopRestantes53, ";"))
	fmt.Printf("A54_SENSIBILIDAD excluyeTotal=%d tablaResidual=%d liberadosEntreRestantes=%d pasosLiberados=%d restantes=%d pasosRestantes=%d tocanTablaResidual=%d liberadosDeLosQueTocan=%d noLiberadosQueTocanYPisanOtraFamilia=%d pasosNoLiberadosQueTocan=%d nota=recalculoPorSubconjunto75MasTablasResiduales_sinRestarFilasA53\n",
		len(excluidos54), len(residTabla54), liberados54, pasosLiberados54, len(restantes53)-liberados54, totalPasosRestantes53-pasosLiberados54, tocanTabla54, liberadosQueTocan54, noLiberadosQueTocan54, pasosNoLiberadosQueTocan54)
	fmt.Printf("A55_GRUPOS_RESTANTES restantes=%d multigrupoResidual=%d filas=[%s] nota=restanteQuePisaDosGruposCuentaEnAmbasFilasTambienEnPasos_sumaFilasNoEsTotalRestantesNiSusPasos\n",
		len(restantes55), restantesMultigrupo55, strings.Join(partesGrupos55, ";"))
	fmt.Printf("A55_TOP_RESTANTES sumaTop10=%d resto=%d totalPasosRestantes=%d top=[%s] nota=ordenPasosDescDesempateClave\n",
		sumaTopRestantes55, totalPasosRestantes55-sumaTopRestantes55, totalPasosRestantes55, strings.Join(partesTopRestantes55, ";"))
	fmt.Printf("A56_SENSIBILIDAD excluyeTotal=%d extMulResidual=%d liberadosEntreRestantes=%d pasosLiberados=%d restantes=%d pasosRestantes=%d tocanExtMulResidual=%d liberadosDeLosQueTocan=%d noLiberadosQueTocanYPisanOtraFamilia=%d pasosNoLiberadosQueTocan=%d nota=recalculoPorSubconjunto81MasExtMulResiduales_sinRestarFilasA55\n",
		len(excluidos56), len(residExtMul56), liberados56, pasosLiberados56, len(restantes55)-liberados56, totalPasosRestantes55-pasosLiberados56, tocanExtMul56, liberadosQueTocan56, noLiberadosQueTocan56, pasosNoLiberadosQueTocan56)
	gruposFueraLista57 := make([]string, 0, len(gruposFuera57))
	for g57 := range gruposFuera57 {
		gruposFueraLista57 = append(gruposFueraLista57, g57)
	}
	sort.Strings(gruposFueraLista57)
	fmt.Printf("A57_SENSIBILIDAD excluyeTotal=%d registroResidual=%d liberadosEntreRestantes=%d pasosLiberados=%d restantes=%d pasosRestantes=%d noLiberados=%d pasosNoLiberados=%d gruposFuera=[%s] liberadosTotales775=%d pasosTotales775=%d nota=recalculoPorSubconjunto99MasRegistroResidual_sinRestarFilas_total775ComputadoEnEstaPasada\n",
		len(excluidos57), len(residReg57), liberados57, pasosLiberados57, len(restantesTras99_57)-liberados57, (totalPasosRestantes55-pasosLiberados56)-pasosLiberados57, noLiberados57, pasosNoLiberados57, strings.Join(gruposFueraLista57, "+"), liberadosTotales57, pasosTotales57)
	fmt.Printf("A58_CADENA etapas=[%s] conjuntosMonotonos=%v acumuladosMonotonos=%v cierre775=%v nota=cadaEtapaContraSuConjuntoPorSubconjunto_incrementosDiferenciasDeAcumuladosComputadosAqui_cierre103PorConstruccionCensoCompleto\n",
		strings.Join(partesEtapas58, ";"), monotonosConjuntos58, monotonosAcumulados58, cierre58)
	fmt.Printf("A59_CENSO n=%d sumaPasosPropios=%d pasosNoEmisiblesA39=%d sumaCoincide=%v conteosPorGrupoCoinciden=%v duplicados=%d grupos=[%s] nota=ordenPasosDescDirAscThumbAsc_unGrupoPorBloquePorConstruccion\n",
		len(lista59), suma59, pasosNoEmisibles38, suma59 == pasosNoEmisibles38, conteosCoinciden59, duplicados59, strings.Join(partesGrupos59, ";"))
	for _, clave59 := range lista59 {
		fmt.Printf("A59_BLOQUE %s:%d:%s\n", clave59.String(), pasosPorBloque40[clave59], grupoPorBloque38[clave59])
	}
	fmt.Printf("A60_DESGLOSE grupos=[%s] sumaGrupos=%d sumaInventario=%d coincide=%v nota=agregacionSobreLineasEmitidasA59_ordenPasosDescGrupoAsc\n",
		strings.Join(partesGrupos60, ";"), sumaGrupos60, suma59, sumaGrupos60 == suma59)
	fmt.Printf("A61_CURVA puntos=[%s] denominador=%d cierre103=%v nota=prefijosDelInventarioOrdenadoA59_denominadorComputadoEnEstaPasada\n",
		strings.Join(partes61, ";"), denominador61, cierre61)
	fmt.Printf("A62_GRUPOS grupos=[%s] totalesCoincidenA60=%v nota=top1Top2IntraGrupoSobreTotalDelGrupoComputadoEnEstaPasada_ordenGrupoPasosDesc\n",
		strings.Join(partes62, ";"), coinciden62)
	fmt.Printf("A63_COLAS grupos=[%s] sumaColas=%d sumaGruposA60=%d coincide=%v nota=colaTrasTop2PorGrupo_ordenColaPasosDescGrupoAsc\n",
		strings.Join(partes63, ";"), sumaColas63, sumaGrupos60, sumaTop2_63+sumaColas63 == sumaGrupos60)
	fmt.Printf("A64_MODO modos=[%s] sumaBloques=%d sumaPasos=%d totalBloques=%d totalPasos=%d coincide=%v nota=campoThumbDeClaveBloque_boolExhaustivoSinTercerModo\n",
		strings.Join(partesModos64, ";"), sumaModosBloques64, sumaModosPasos64, len(lista59), suma59, sumaModosBloques64 == len(lista59) && sumaModosPasos64 == suma59)
	fmt.Printf("A64_CRUCE cruce=[%s] coincideA60=%v nota=modoArmAntesThumb_gruposPorPasosDesc\n",
		strings.Join(partesCruce64, ";"), cruceCoincide64)
	fmt.Printf("A65_CEROS grupos=[%s] cerosTotal=%d positivosTotal=%d sumaPasosPositivos=%d coincide=%v nota=predicadoPasosPropiosIgualCero_particionExhaustivaPorBloque_ordenGruposA60\n",
		strings.Join(partes65, ";"), totalCeros65, totalPositivos65, sumaPasosPositivos65, coincide65)
	for _, g66 := range grupos60 {
		fmt.Printf("A66_CEROS_LISTA grupo=%s n=%d claves=[%s]\n", g66, len(listasCeros66[g66]), strings.Join(listasCeros66[g66], ","))
	}
	fmt.Printf("A66_TOTAL_CEROS distintas=%d total=%d coincideA65=%v nota=ordenDelInventarioA59PasosDescDirAscThumbAsc_entreCerosDirAsc\n",
		len(claves66), totalCeros65, coincide66 && len(claves66) == totalCeros65)
	fmt.Printf("A67_RANGOS rangos=[%s] sumaBloques=%d sumaPasos=%d positivosA65=%d pasosPositivosA65=%d coincide=%v nota=particionExhaustivaPorRangoSobrePositivos_delInventarioA59\n",
		strings.Join(partes67, ";"), sumaBloques67, sumaPasos67, totalPositivos65, sumaPasosPositivos65, sumaBloques67 == totalPositivos65 && sumaPasos67 == sumaPasosPositivos65)
	fmt.Printf("A68_MATRIZ_CONTEOS filas=[%s] margenesRango=[%s] coincideRangosA67=%v coincideGruposA65=%v bordes100_101_1000_1001=%d nota=conteosPorCeldaEvidenciaPrimaria_ordenGruposA60\n",
		strings.Join(partesConteos68, ";"), strings.Join(func() []string {
			ms68 := make([]string, len(margenes68))
			for i68 := range margenes68 {
				ms68[i68] = fmt.Sprintf("%s=%d", rangos67[i68], margenes68[i68])
			}
			return ms68
		}(), ","), coincideRangos68, coincideGrupos68, bordes68)
	fmt.Printf("A68_MATRIZ_PASOS filas=[%s] sumaPasos=%d nota=pasosPorCeldaEvidenciaAdicionalSeparadaDelConteo\n",
		strings.Join(partesPasos68, ";"), sumaPasosMatriz68)
	for _, clave69 := range cerosOrdenados69 {
		fmt.Printf("A69_FANIN grupo=%s clave=%s fanIn=%d pasosFanIn=%d\n", grupoPorBloque38[clave69], clave69.String(), fanIns69[clave69].n, fanIns69[clave69].pasos)
	}
	fmt.Printf("A69_FANIN_RESUMEN ceros=%d sumaFanIns=%d sumaPasosFanIns=%d nota=unContaminadoQueAlcanzaDosCerosCuentaEnAmbas_sumasNoSon775Ni6414123_ordenGruposA60DentroOrdenA59\n",
		len(cerosOrdenados69), sumaFanIns69, sumaPasosFanIns69)
	fmt.Printf("A70_HISTOGRAMA cubetas=[%s] sumaMultiplicidades=%d sumaFanInsA69=%d coincideFanIns=%v totalContaminados=%d sumaPasos=%d totalPasosContaminados=%d nota=predicadoPasosPropiosIgualCero_sobreConjuntosAlcanzadosA45\n",
		strings.Join(partes70, ";"), sumaMult70, sumaFanIns69, sumaMult70 == sumaFanIns69, len(contaminadosLista40), sumaPasosHist70, pasosContaminados40)
	fmt.Printf("A71_CURVA puntos=[%s] denominador=%d sumaFanInsA69=%d cierre=%v nota=ordenPasosFanInDescDirAscThumbAsc_prefijos_top34CierraEnTotal_conDobleConteoA69\n",
		strings.Join(partes71, ";"), denominador71, sumaPasosFanIns69, cierre71)
	fmt.Printf("A72_GRUPO_CEROS grupos=[%s] sumaBloques=%d sumaFanIns=%d sumaPasosFanIns=%d coincideA69=%v nota=agregadoPorGrupoDeFanInsA69DeEstaPasada_conDobleConteoDeclarado\n",
		strings.Join(partes72, ";"), sumaBloques72, sumaFanIns72, sumaPasos72, sumaBloques72 == len(cerosOrdenados69) && sumaFanIns72 == sumaFanIns69 && sumaPasos72 == sumaPasosFanIns69)
	fmt.Printf("A73_PARES_TOP10 top=[%s] nota=ordenContaminadosCompartidosDescPasosDescClavesAsc\n",
		strings.Join(partes73, ";"))
	fmt.Printf("A73_PARES_RESUMEN paresConAlMenosUno=%d paresConCero=%d posibles=%d sumaPares=%d sumaCkwHistA70=%d coincide=%v nota=sumaSobreParesEsSumCkw2No716\n",
		len(pares73), posibles73-len(pares73), posibles73, sumaPares73, sumaCk73, sumaPares73 == sumaCk73)
	fmt.Printf("A74_COMBOS combos=[%s] sumaConUno=%d sumaPosibles=%d sumaCompartidos=%d coincide=%v nota=conteosPorCombinacionDeGrupos_posiblesDesdeCerosPorGrupoDeEstaPasada\n",
		strings.Join(partesCombos74, ";"), sumaConUno74, sumaPosibles74, sumaCompart74, sumaConUno74 == len(pares73) && sumaCompart74 == sumaPares73 && sumaPosibles74 == posibles73)
	fmt.Printf("A74_COMBOS_PASOS combos=[%s] sumaPasosCompartidos=%d nota=pasosPorCombinacionEvidenciaAdicionalSeparadaDelConteo\n",
		strings.Join(partesPasosCombos74, ";"), sumaPasosCombos74)
	fmt.Printf("A75_PATRONES patrones=[%s] sumaContaminadosPatrones=%d sumaPasosPatrones=%d k0Contaminados=%d k0Pasos=%d coincide=%v nota=ordenContaminadosDescPasosDescPatronAsc_vacioFueraDeLaTabla\n",
		strings.Join(partes75, ";"), sumaPatrones75, sumaPasosPatrones75, k0Count75, k0Pasos75, sumaPatrones75 == len(contaminadosLista40)-k0Count75 && sumaPasosPatrones75 == pasosContaminados40-k0Pasos75)
	fmt.Printf("A76_MATRIZ filas=[%s] sumaContaminados=%d sumaPasos=%d coincide=%v nota=celdasConPresenciaEnEstaTraza_sinCubetasVaciasInventadas_margenesContraA75YA70DeEstaPasada\n",
		strings.Join(partes76, ";"), sumaCeldas76, sumaPasosCeldas76, coincide76)
	fmt.Printf("A77_TABLA celdas=[%s] cerosTotal=%d positivosTotal=%d sumaPasosPositivos=%d coincide=%v nota=conteoCerosPorCeldaEvidencia_sumaPasosPositivosSeparada_predicadoPasosPropiosIgualCero\n",
		strings.Join(partes77, ";"), totalCeros77, totalPositivos77, sumaPasosPos77, coincide77)
	for _, u78 := range unos78 {
		fmt.Printf("A78_UNO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene1PasoNo0_patronKDeSuBFSPropio\n",
			u78.clave.String(), u78.grupo, u78.alcance, u78.pasosAlc, u78.patron, u78.k)
	}
	fmt.Printf("A78_RESUMEN unosStep=%d rango1A67Bloques=%d rango1A67Pasos=%d coincide=%v\n",
		len(unos78), conteos67[0], pasosRangos67[0], len(unos78) == conteos67[0])
	for _, d79 := range doses79 {
		fmt.Printf("A79_DOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene2PasosNo0_patronKDeSuBFSPropio\n",
			d79.clave.String(), d79.grupo, d79.alcance, d79.pasosAlc, d79.patron, d79.k)
	}
	fmt.Printf("A79_RESUMEN dosPasos=%d sumaPasosBloques=%d rango210A67Bloques=%d rango210A67Pasos=%d dentroDeRango=%v\n",
		len(doses79), sumaPasosBloques79, conteos67[1], pasosRangos67[1], len(doses79) <= conteos67[1] && sumaPasosBloques79 <= pasosRangos67[1])
	for _, t80 := range treses80 {
		fmt.Printf("A80_TRES clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene3PasosNo0_patronKDeSuBFSPropio\n",
			t80.clave.String(), t80.grupo, t80.alcance, t80.pasosAlc, t80.patron, t80.k)
	}
	fmt.Printf("A80_RESUMEN tresPasos=%d sumaPasosBloques=%d dosPasosA79=%d rango210A67Bloques=%d rango210A67Pasos=%d dentroDeRango=%v\n",
		len(treses80), sumaPasosBloques80, len(doses79), conteos67[1], pasosRangos67[1], len(treses80)+len(doses79) <= conteos67[1] && sumaPasosBloques80+sumaPasosBloques79 <= pasosRangos67[1])
	for _, c81 := range cuatros81 {
		fmt.Printf("A81_CUATRO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene4PasosNo0_patronKDeSuBFSPropio\n",
			c81.clave.String(), c81.grupo, c81.alcance, c81.pasosAlc, c81.patron, c81.k)
	}
	fmt.Printf("A81_RESUMEN cuatroPasos=%d sumaPasosBloques=%d dosPasosA79=%d tresPasosA80=%d rango210A67Bloques=%d rango210A67Pasos=%d dentroDeRango=%v\n",
		len(cuatros81), sumaPasosBloques81, len(doses79), len(treses80), conteos67[1], pasosRangos67[1], len(cuatros81)+len(doses79)+len(treses80) <= conteos67[1] && sumaPasosBloques81+sumaPasosBloques79+sumaPasosBloques80 <= pasosRangos67[1])
	for _, c82 := range cincos82 {
		fmt.Printf("A82_CINCO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene5PasosNo0_patronKDeSuBFSPropio\n",
			c82.clave.String(), c82.grupo, c82.alcance, c82.pasosAlc, c82.patron, c82.k)
	}
	fmt.Printf("A82_RESUMEN cincoPasos=%d sumaPasosBloques=%d dosPasosA79=%d tresPasosA80=%d cuatroPasosA81=%d rango210A67Bloques=%d rango210A67Pasos=%d dentroDeRango=%v\n",
		len(cincos82), sumaPasosBloques82, len(doses79), len(treses80), len(cuatros81), conteos67[1], pasosRangos67[1], len(cincos82)+len(doses79)+len(treses80)+len(cuatros81) <= conteos67[1] && sumaPasosBloques82+sumaPasosBloques79+sumaPasosBloques80+sumaPasosBloques81 <= pasosRangos67[1])
	for _, s83 := range seises83 {
		fmt.Printf("A83_SEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene6PasosNo0_patronKDeSuBFSPropio\n",
			s83.clave.String(), s83.grupo, s83.alcance, s83.pasosAlc, s83.patron, s83.k)
	}
	fmt.Printf("A83_RESUMEN seisPasos=%d sumaPasosBloques=%d dosPasosA79=%d tresPasosA80=%d cuatroPasosA81=%d cincoPasosA82=%d rango210A67Bloques=%d rango210A67Pasos=%d dentroDeRango=%v\n",
		len(seises83), sumaPasosBloques83, len(doses79), len(treses80), len(cuatros81), len(cincos82), conteos67[1], pasosRangos67[1], len(seises83)+len(doses79)+len(treses80)+len(cuatros81)+len(cincos82) <= conteos67[1] && sumaPasosBloques83+sumaPasosBloques79+sumaPasosBloques80+sumaPasosBloques81+sumaPasosBloques82 <= pasosRangos67[1])
	for _, s84 := range sietes84 {
		fmt.Printf("A84_SIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene7PasosNo0_patronKDeSuBFSPropio\n",
			s84.clave.String(), s84.grupo, s84.alcance, s84.pasosAlc, s84.patron, s84.k)
	}
	fmt.Printf("A84_RESUMEN sietePasos=%d sumaPasosBloques=%d dosPasosA79=%d tresPasosA80=%d cuatroPasosA81=%d cincoPasosA82=%d seisPasosA83=%d rango210A67Bloques=%d rango210A67Pasos=%d dentroDeRango=%v\n",
		len(sietes84), sumaPasosBloques84, len(doses79), len(treses80), len(cuatros81), len(cincos82), len(seises83), conteos67[1], pasosRangos67[1], len(sietes84)+len(doses79)+len(treses80)+len(cuatros81)+len(cincos82)+len(seises83) <= conteos67[1] && sumaPasosBloques84+sumaPasosBloques79+sumaPasosBloques80+sumaPasosBloques81+sumaPasosBloques82+sumaPasosBloques83 <= pasosRangos67[1])
	for _, o85 := range ochos85 {
		fmt.Printf("A85_OCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene8PasosNo0_patronKDeSuBFSPropio\n",
			o85.clave.String(), o85.grupo, o85.alcance, o85.pasosAlc, o85.patron, o85.k)
	}
	fmt.Printf("A85_RESUMEN ochoPasos=%d sumaPasosBloques=%d dosPasosA79=%d tresPasosA80=%d cuatroPasosA81=%d cincoPasosA82=%d seisPasosA83=%d sietePasosA84=%d rango210A67Bloques=%d rango210A67Pasos=%d dentroDeRango=%v\n",
		len(ochos85), sumaPasosBloques85, len(doses79), len(treses80), len(cuatros81), len(cincos82), len(seises83), len(sietes84), conteos67[1], pasosRangos67[1], len(doses79)+len(treses80)+len(cuatros81)+len(cincos82)+len(seises83)+len(sietes84)+len(ochos85) <= conteos67[1] && sumaPasosBloques79+sumaPasosBloques80+sumaPasosBloques81+sumaPasosBloques82+sumaPasosBloques83+sumaPasosBloques84+sumaPasosBloques85 <= pasosRangos67[1])
	for _, n86 := range nueves86 {
		fmt.Printf("A86_NUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene9PasosNo0_patronKDeSuBFSPropio\n",
			n86.clave.String(), n86.grupo, n86.alcance, n86.pasosAlc, n86.patron, n86.k)
	}
	fmt.Printf("A86_RESUMEN nuevePasos=%d sumaPasosBloques=%d dosPasosA79=%d tresPasosA80=%d cuatroPasosA81=%d cincoPasosA82=%d seisPasosA83=%d sietePasosA84=%d ochoPasosA85=%d rango210A67Bloques=%d rango210A67Pasos=%d dentroDeRango=%v\n",
		len(nueves86), sumaPasosBloques86, len(doses79), len(treses80), len(cuatros81), len(cincos82), len(seises83), len(sietes84), len(ochos85), conteos67[1], pasosRangos67[1], len(doses79)+len(treses80)+len(cuatros81)+len(cincos82)+len(seises83)+len(sietes84)+len(ochos85)+len(nueves86) <= conteos67[1] && sumaPasosBloques79+sumaPasosBloques80+sumaPasosBloques81+sumaPasosBloques82+sumaPasosBloques83+sumaPasosBloques84+sumaPasosBloques85+sumaPasosBloques86 <= pasosRangos67[1])
	for _, d87 := range dieses87 {
		fmt.Printf("A87_DIEZ clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene10PasosNo0_patronKDeSuBFSPropio\n",
			d87.clave.String(), d87.grupo, d87.alcance, d87.pasosAlc, d87.patron, d87.k)
	}
	fmt.Printf("A87_RESUMEN diezPasos=%d sumaPasosBloques=%d dosPasosA79=%d tresPasosA80=%d cuatroPasosA81=%d cincoPasosA82=%d seisPasosA83=%d sietePasosA84=%d ochoPasosA85=%d nuevePasosA86=%d sumaConteos210=%d sumaPasos210=%d rango210A67Bloques=%d rango210A67Pasos=%d particionCierra=%v\n",
		len(dieses87), sumaPasosBloques87, len(doses79), len(treses80), len(cuatros81), len(cincos82), len(seises83), len(sietes84), len(ochos85), len(nueves86), len(doses79)+len(treses80)+len(cuatros81)+len(cincos82)+len(seises83)+len(sietes84)+len(ochos85)+len(nueves86)+len(dieses87), sumaPasosBloques79+sumaPasosBloques80+sumaPasosBloques81+sumaPasosBloques82+sumaPasosBloques83+sumaPasosBloques84+sumaPasosBloques85+sumaPasosBloques86+sumaPasosBloques87, conteos67[1], pasosRangos67[1], len(doses79)+len(treses80)+len(cuatros81)+len(cincos82)+len(seises83)+len(sietes84)+len(ochos85)+len(nueves86)+len(dieses87) == conteos67[1] && sumaPasosBloques79+sumaPasosBloques80+sumaPasosBloques81+sumaPasosBloques82+sumaPasosBloques83+sumaPasosBloques84+sumaPasosBloques85+sumaPasosBloques86+sumaPasosBloques87 == pasosRangos67[1])
	for _, o88 := range onzes88 {
		fmt.Printf("A88_ONCE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene11PasosNo0_patronKDeSuBFSPropio\n",
			o88.clave.String(), o88.grupo, o88.alcance, o88.pasosAlc, o88.patron, o88.k)
	}
	fmt.Printf("A88_RESUMEN oncePasos=%d sumaPasosBloques=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(onzes88), sumaPasosBloques88, conteos67[2], pasosRangos67[2], len(onzes88) <= conteos67[2] && sumaPasosBloques88 <= pasosRangos67[2])
	for _, d89 := range doces89 {
		fmt.Printf("A89_DOCE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene12PasosNo0_patronKDeSuBFSPropio\n",
			d89.clave.String(), d89.grupo, d89.alcance, d89.pasosAlc, d89.patron, d89.k)
	}
	fmt.Printf("A89_RESUMEN docePasos=%d sumaPasosBloques=%d oncePasosA88=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(doces89), sumaPasosBloques89, len(onzes88), conteos67[2], pasosRangos67[2], len(doces89)+len(onzes88) <= conteos67[2] && sumaPasosBloques89+sumaPasosBloques88 <= pasosRangos67[2])
	for _, t90 := range treces90 {
		fmt.Printf("A90_TRECE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene13PasosNo0_patronKDeSuBFSPropio\n",
			t90.clave.String(), t90.grupo, t90.alcance, t90.pasosAlc, t90.patron, t90.k)
	}
	fmt.Printf("A90_RESUMEN trecePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treces90), sumaPasosBloques90, len(onzes88), len(doces89), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90 <= pasosRangos67[2])
	for _, c91 := range catorces91 {
		fmt.Printf("A91_CATORCE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene14PasosNo0_patronKDeSuBFSPropio\n",
			c91.clave.String(), c91.grupo, c91.alcance, c91.pasosAlc, c91.patron, c91.k)
	}
	fmt.Printf("A91_RESUMEN catorcePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(catorces91), sumaPasosBloques91, len(onzes88), len(doces89), len(treces90), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91 <= pasosRangos67[2])
	for _, q92 := range quinces92 {
		fmt.Printf("A92_QUINCE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene15PasosNo0_patronKDeSuBFSPropio\n",
			q92.clave.String(), q92.grupo, q92.alcance, q92.pasosAlc, q92.patron, q92.k)
	}
	fmt.Printf("A92_RESUMEN quincePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(quinces92), sumaPasosBloques92, len(onzes88), len(doces89), len(treces90), len(catorces91), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92 <= pasosRangos67[2])
	for _, d93 := range dieciseises93 {
		fmt.Printf("A93_DIECISEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene16PasosNo0_patronKDeSuBFSPropio\n",
			d93.clave.String(), d93.grupo, d93.alcance, d93.pasosAlc, d93.patron, d93.k)
	}
	fmt.Printf("A93_RESUMEN dieciseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(dieciseises93), sumaPasosBloques93, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93 <= pasosRangos67[2])
	for _, d94 := range diecisietes94 {
		fmt.Printf("A94_DIECISIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene17PasosNo0_patronKDeSuBFSPropio\n",
			d94.clave.String(), d94.grupo, d94.alcance, d94.pasosAlc, d94.patron, d94.k)
	}
	fmt.Printf("A94_RESUMEN diecisietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(diecisietes94), sumaPasosBloques94, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94 <= pasosRangos67[2])
	for _, o95 := range dieciochos95 {
		fmt.Printf("A95_OCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene18PasosNo0_patronKDeSuBFSPropio\n",
			o95.clave.String(), o95.grupo, o95.alcance, o95.pasosAlc, o95.patron, o95.k)
	}
	fmt.Printf("A95_RESUMEN dieciochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(dieciochos95), sumaPasosBloques95, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95 <= pasosRangos67[2])
	for _, d96 := range diecinueves96 {
		fmt.Printf("A96_DIECINUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene19PasosNo0_patronKDeSuBFSPropio\n",
			d96.clave.String(), d96.grupo, d96.alcance, d96.pasosAlc, d96.patron, d96.k)
	}
	fmt.Printf("A96_RESUMEN diecinuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(diecinueves96), sumaPasosBloques96, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96 <= pasosRangos67[2])
	for _, v97 := range veintes97 {
		fmt.Printf("A97_VEINTE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene20PasosNo0_patronKDeSuBFSPropio\n",
			v97.clave.String(), v97.grupo, v97.alcance, v97.pasosAlc, v97.patron, v97.k)
	}
	fmt.Printf("A97_RESUMEN veintePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veintes97), sumaPasosBloques97, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97 <= pasosRangos67[2])
	for _, v98 := range veintiunos98 {
		fmt.Printf("A98_VEINTIUNO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene21PasosNo0_patronKDeSuBFSPropio\n",
			v98.clave.String(), v98.grupo, v98.alcance, v98.pasosAlc, v98.patron, v98.k)
	}
	fmt.Printf("A98_RESUMEN veintiunoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veintiunos98), sumaPasosBloques98, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98 <= pasosRangos67[2])
	for _, v99 := range veintidoses99 {
		fmt.Printf("A99_VEINTIDOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene22PasosNo0_patronKDeSuBFSPropio\n",
			v99.clave.String(), v99.grupo, v99.alcance, v99.pasosAlc, v99.patron, v99.k)
	}
	fmt.Printf("A99_RESUMEN veintidosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veintidoses99), sumaPasosBloques99, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99 <= pasosRangos67[2])
	for _, v100 := range veintitreses100 {
		fmt.Printf("A100_VEINTITRES clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene23PasosNo0_patronKDeSuBFSPropio\n",
			v100.clave.String(), v100.grupo, v100.alcance, v100.pasosAlc, v100.patron, v100.k)
	}
	fmt.Printf("A100_RESUMEN veintitresPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veintitreses100), sumaPasosBloques100, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100 <= pasosRangos67[2])
	for _, v101 := range veinticuatros101 {
		fmt.Printf("A101_VEINTICUATRO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene24PasosNo0_patronKDeSuBFSPropio\n",
			v101.clave.String(), v101.grupo, v101.alcance, v101.pasosAlc, v101.patron, v101.k)
	}
	fmt.Printf("A101_RESUMEN veinticuatroPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veinticuatros101), sumaPasosBloques101, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101 <= pasosRangos67[2])
	for _, v102 := range veinticincoes102 {
		fmt.Printf("A102_VEINTICINCO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene25PasosNo0_patronKDeSuBFSPropio\n",
			v102.clave.String(), v102.grupo, v102.alcance, v102.pasosAlc, v102.patron, v102.k)
	}
	fmt.Printf("A102_RESUMEN veinticincoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veinticincoes102), sumaPasosBloques102, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102 <= pasosRangos67[2])
	for _, v103 := range veintiseises103 {
		fmt.Printf("A103_VEINTISEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene26PasosNo0_patronKDeSuBFSPropio\n",
			v103.clave.String(), v103.grupo, v103.alcance, v103.pasosAlc, v103.patron, v103.k)
	}
	fmt.Printf("A103_RESUMEN veintiseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veintiseises103), sumaPasosBloques103, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103 <= pasosRangos67[2])
	for _, v104 := range veintisietes104 {
		fmt.Printf("A104_VEINTISIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene27PasosNo0_patronKDeSuBFSPropio\n",
			v104.clave.String(), v104.grupo, v104.alcance, v104.pasosAlc, v104.patron, v104.k)
	}
	fmt.Printf("A104_RESUMEN veintisietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veintisietes104), sumaPasosBloques104, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104 <= pasosRangos67[2])
	for _, v105 := range veintiochos105 {
		fmt.Printf("A105_VEINTIOCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene28PasosNo0_patronKDeSuBFSPropio\n",
			v105.clave.String(), v105.grupo, v105.alcance, v105.pasosAlc, v105.patron, v105.k)
	}
	fmt.Printf("A105_RESUMEN veintiochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veintiochos105), sumaPasosBloques105, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105 <= pasosRangos67[2])
	for _, v106 := range veintinueves106 {
		fmt.Printf("A106_VEINTINUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene29PasosNo0_patronKDeSuBFSPropio\n",
			v106.clave.String(), v106.grupo, v106.alcance, v106.pasosAlc, v106.patron, v106.k)
	}
	fmt.Printf("A106_RESUMEN veintinuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(veintinueves106), sumaPasosBloques106, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106 <= pasosRangos67[2])
	for _, v107 := range treintas107 {
		fmt.Printf("A107_TREINTA clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene30PasosNo0_patronKDeSuBFSPropio\n",
			v107.clave.String(), v107.grupo, v107.alcance, v107.pasosAlc, v107.patron, v107.k)
	}
	fmt.Printf("A107_RESUMEN treintaPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintas107), sumaPasosBloques107, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107 <= pasosRangos67[2])
	for _, v108 := range treintauns108 {
		fmt.Printf("A108_TREINTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene31PasosNo0_patronKDeSuBFSPropio\n",
			v108.clave.String(), v108.grupo, v108.alcance, v108.pasosAlc, v108.patron, v108.k)
	}
	fmt.Printf("A108_RESUMEN treintaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintauns108), sumaPasosBloques108, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108 <= pasosRangos67[2])
	for _, v109 := range treintadoses109 {
		fmt.Printf("A109_TREINTADOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene32PasosNo0_patronKDeSuBFSPropio\n",
			v109.clave.String(), v109.grupo, v109.alcance, v109.pasosAlc, v109.patron, v109.k)
	}
	fmt.Printf("A109_RESUMEN treintadosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintadoses109), sumaPasosBloques109, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109 <= pasosRangos67[2])
	for _, v110 := range treintatreses110 {
		fmt.Printf("A110_TREINTATRES clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene33PasosNo0_patronKDeSuBFSPropio\n",
			v110.clave.String(), v110.grupo, v110.alcance, v110.pasosAlc, v110.patron, v110.k)
	}
	fmt.Printf("A110_RESUMEN treintatresPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintatreses110), sumaPasosBloques110, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110 <= pasosRangos67[2])
	for _, v111 := range treintacuatros111 {
		fmt.Printf("A111_TREINTACUATRO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene34PasosNo0_patronKDeSuBFSPropio\n",
			v111.clave.String(), v111.grupo, v111.alcance, v111.pasosAlc, v111.patron, v111.k)
	}
	fmt.Printf("A111_RESUMEN treintacuatroPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintacuatros111), sumaPasosBloques111, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111 <= pasosRangos67[2])
	for _, v112 := range treintacincos112 {
		fmt.Printf("A112_TREINTACINCO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene35PasosNo0_patronKDeSuBFSPropio\n",
			v112.clave.String(), v112.grupo, v112.alcance, v112.pasosAlc, v112.patron, v112.k)
	}
	fmt.Printf("A112_RESUMEN treintacincoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintacincos112), sumaPasosBloques112, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112 <= pasosRangos67[2])
	for _, v113 := range treintaseises113 {
		fmt.Printf("A113_TREINTASEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene36PasosNo0_patronKDeSuBFSPropio\n",
			v113.clave.String(), v113.grupo, v113.alcance, v113.pasosAlc, v113.patron, v113.k)
	}
	fmt.Printf("A113_RESUMEN treintaseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintaseises113), sumaPasosBloques113, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113 <= pasosRangos67[2])
	for _, v114 := range treintasietes114 {
		fmt.Printf("A114_TREINTASIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene37PasosNo0_patronKDeSuBFSPropio\n",
			v114.clave.String(), v114.grupo, v114.alcance, v114.pasosAlc, v114.patron, v114.k)
	}
	fmt.Printf("A114_RESUMEN treintasietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintasietes114), sumaPasosBloques114, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114 <= pasosRangos67[2])
	for _, v115 := range treintaochos115 {
		fmt.Printf("A115_TREINTAOCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene38PasosNo0_patronKDeSuBFSPropio\n",
			v115.clave.String(), v115.grupo, v115.alcance, v115.pasosAlc, v115.patron, v115.k)
	}
	fmt.Printf("A115_RESUMEN treintaochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintaochos115), sumaPasosBloques115, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115 <= pasosRangos67[2])
	for _, v116 := range treintinueves116 {
		fmt.Printf("A116_TREINTINUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene39PasosNo0_patronKDeSuBFSPropio\n",
			v116.clave.String(), v116.grupo, v116.alcance, v116.pasosAlc, v116.patron, v116.k)
	}
	fmt.Printf("A116_RESUMEN treintinuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(treintinueves116), sumaPasosBloques116, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116 <= pasosRangos67[2])
	for _, v117 := range cuarentas117 {
		fmt.Printf("A117_CUARENTA clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene40PasosNo0_patronKDeSuBFSPropio\n",
			v117.clave.String(), v117.grupo, v117.alcance, v117.pasosAlc, v117.patron, v117.k)
	}
	fmt.Printf("A117_RESUMEN cuarentaPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentas117), sumaPasosBloques117, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117 <= pasosRangos67[2])
	for _, v118 := range cuarentauns118 {
		fmt.Printf("A118_CUARENTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene41PasosNo0_patronKDeSuBFSPropio\n",
			v118.clave.String(), v118.grupo, v118.alcance, v118.pasosAlc, v118.patron, v118.k)
	}
	fmt.Printf("A118_RESUMEN cuarentaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentauns118), sumaPasosBloques118, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118 <= pasosRangos67[2])
	for _, v119 := range cuarentadoses119 {
		fmt.Printf("A119_CUARENTADOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene42PasosNo0_patronKDeSuBFSPropio\n",
			v119.clave.String(), v119.grupo, v119.alcance, v119.pasosAlc, v119.patron, v119.k)
	}
	fmt.Printf("A119_RESUMEN cuarentadosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentadoses119), sumaPasosBloques119, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119 <= pasosRangos67[2])
	for _, v120 := range cuarentauns120 {
		fmt.Printf("A120_CUARENTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene43PasosNo0_patronKDeSuBFSPropio\n",
			v120.clave.String(), v120.grupo, v120.alcance, v120.pasosAlc, v120.patron, v120.k)
	}
	fmt.Printf("A120_RESUMEN cuarentaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentauns120), sumaPasosBloques120, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120 <= pasosRangos67[2])
	for _, v121 := range cuarentaunos121 {
		fmt.Printf("A121_CUARENTAUNO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene44PasosNo0_patronKDeSuBFSPropio\n",
			v121.clave.String(), v121.grupo, v121.alcance, v121.pasosAlc, v121.patron, v121.k)
	}
	fmt.Printf("A121_RESUMEN cuarentaunoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentaunos121), sumaPasosBloques121, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121 <= pasosRangos67[2])
	for _, v122 := range cuarentadoses122 {
		fmt.Printf("A122_CUARENTADOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene45PasosNo0_patronKDeSuBFSPropio\n",
			v122.clave.String(), v122.grupo, v122.alcance, v122.pasosAlc, v122.patron, v122.k)
	}
	fmt.Printf("A122_RESUMEN cuarentadosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentadoses122), sumaPasosBloques122, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122 <= pasosRangos67[2])
	for _, v123 := range cuarentauns123 {
		fmt.Printf("A123_CUARENTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene46PasosNo0_patronKDeSuBFSPropio\n",
			v123.clave.String(), v123.grupo, v123.alcance, v123.pasosAlc, v123.patron, v123.k)
	}
	fmt.Printf("A123_RESUMEN cuarentaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentauns123), sumaPasosBloques123, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123 <= pasosRangos67[2])
	for _, v124 := range cuarentauns124 {
		fmt.Printf("A124_CUARENTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene47PasosNo0_patronKDeSuBFSPropio\n",
			v124.clave.String(), v124.grupo, v124.alcance, v124.pasosAlc, v124.patron, v124.k)
	}
	fmt.Printf("A124_RESUMEN cuarentaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentauns124), sumaPasosBloques124, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124 <= pasosRangos67[2])
	for _, v125 := range cuarentauns125 {
		fmt.Printf("A125_CUARENTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene48PasosNo0_patronKDeSuBFSPropio\n",
			v125.clave.String(), v125.grupo, v125.alcance, v125.pasosAlc, v125.patron, v125.k)
	}
	fmt.Printf("A125_RESUMEN cuarentaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentauns125), sumaPasosBloques125, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125 <= pasosRangos67[2])
	for _, v126 := range cuarentainueves126 {
		fmt.Printf("A126_CUARENTAINUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene49PasosNo0_patronKDeSuBFSPropio\n",
			v126.clave.String(), v126.grupo, v126.alcance, v126.pasosAlc, v126.patron, v126.k)
	}
	fmt.Printf("A126_RESUMEN cuarentainuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentainueves126), sumaPasosBloques126, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126 <= pasosRangos67[2])
	for _, v127 := range cincuentas127 {
		fmt.Printf("A127_CINCUENTA clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene50PasosNo0_patronKDeSuBFSPropio\n",
			v127.clave.String(), v127.grupo, v127.alcance, v127.pasosAlc, v127.patron, v127.k)
	}
	fmt.Printf("A127_RESUMEN cincuentaPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cincuentas127), sumaPasosBloques127, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127 <= pasosRangos67[2])
	for _, v128 := range cuarentauns128 {
		fmt.Printf("A128_CINCUENTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene51PasosNo0_patronKDeSuBFSPropio\n",
			v128.clave.String(), v128.grupo, v128.alcance, v128.pasosAlc, v128.patron, v128.k)
	}
	fmt.Printf("A128_RESUMEN cincuentaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cuarentauns128), sumaPasosBloques128, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128 <= pasosRangos67[2])
	for _, v129 := range cincuentadoses129 {
		fmt.Printf("A129_CINCUENTADOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene52PasosNo0_patronKDeSuBFSPropio\n",
			v129.clave.String(), v129.grupo, v129.alcance, v129.pasosAlc, v129.patron, v129.k)
	}
	fmt.Printf("A129_RESUMEN cincuentadosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cincuentadoses129), sumaPasosBloques129, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129 <= pasosRangos67[2])
	for _, v130 := range cincuentatreses130 {
		fmt.Printf("A130_CINCUENTATRES clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene53PasosNo0_patronKDeSuBFSPropio\n",
			v130.clave.String(), v130.grupo, v130.alcance, v130.pasosAlc, v130.patron, v130.k)
	}
	fmt.Printf("A130_RESUMEN cincuentatresPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cincuentatreses130), sumaPasosBloques130, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130 <= pasosRangos67[2])
	for _, v131 := range cincuentacuatroes131 {
		fmt.Printf("A131_CINCUENTACUATRO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene54PasosNo0_patronKDeSuBFSPropio\n",
			v131.clave.String(), v131.grupo, v131.alcance, v131.pasosAlc, v131.patron, v131.k)
	}
	fmt.Printf("A131_RESUMEN cincuentacuatroPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cincuentacuatroes131), sumaPasosBloques131, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131 <= pasosRangos67[2])
	for _, v132 := range cincuentacincoes132 {
		fmt.Printf("A132_CINCUENTACINCO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene55PasosNo0_patronKDeSuBFSPropio\n",
			v132.clave.String(), v132.grupo, v132.alcance, v132.pasosAlc, v132.patron, v132.k)
	}
	fmt.Printf("A132_RESUMEN cincuentacincoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cincuentacincoes132), sumaPasosBloques132, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132 <= pasosRangos67[2])
	for _, v133 := range cincuentaseises133 {
		fmt.Printf("A133_CINCUENTASEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene56PasosNo0_patronKDeSuBFSPropio\n",
			v133.clave.String(), v133.grupo, v133.alcance, v133.pasosAlc, v133.patron, v133.k)
	}
	fmt.Printf("A133_RESUMEN cincuentaseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cincuentaseises133), sumaPasosBloques133, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133 <= pasosRangos67[2])
	for _, v134 := range cincuentasietes134 {
		fmt.Printf("A134_CINCUENTASIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene57PasosNo0_patronKDeSuBFSPropio\n",
			v134.clave.String(), v134.grupo, v134.alcance, v134.pasosAlc, v134.patron, v134.k)
	}
	fmt.Printf("A134_RESUMEN cincuentasietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cincuentasietes134), sumaPasosBloques134, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134 <= pasosRangos67[2])
	for _, v135 := range cincuentaochoses135 {
		fmt.Printf("A135_CINCUENTAOCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene58PasosNo0_patronKDeSuBFSPropio\n",
			v135.clave.String(), v135.grupo, v135.alcance, v135.pasosAlc, v135.patron, v135.k)
	}
	fmt.Printf("A135_RESUMEN cincuentaochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cincuentaochoses135), sumaPasosBloques135, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135 <= pasosRangos67[2])
	for _, v136 := range cincuentanueves136 {
		fmt.Printf("A136_CINCUENTANUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene59PasosNo0_patronKDeSuBFSPropio\n",
			v136.clave.String(), v136.grupo, v136.alcance, v136.pasosAlc, v136.patron, v136.k)
	}
	fmt.Printf("A136_RESUMEN cincuentanuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cincuentanueves136), sumaPasosBloques136, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136 <= pasosRangos67[2])
	for _, v137 := range sesentases137 {
		fmt.Printf("A137_SESENTA clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene60PasosNo0_patronKDeSuBFSPropio\n",
			v137.clave.String(), v137.grupo, v137.alcance, v137.pasosAlc, v137.patron, v137.k)
	}
	fmt.Printf("A137_RESUMEN sesentaPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentases137), sumaPasosBloques137, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137 <= pasosRangos67[2])
	for _, v138 := range sesentauns138 {
		fmt.Printf("A138_SESENTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene61PasosNo0_patronKDeSuBFSPropio\n",
			v138.clave.String(), v138.grupo, v138.alcance, v138.pasosAlc, v138.patron, v138.k)
	}
	fmt.Printf("A138_RESUMEN sesentaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentauns138), sumaPasosBloques138, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138 <= pasosRangos67[2])
	for _, v139 := range sesentadoses139 {
		fmt.Printf("A139_SESENTADOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene62PasosNo0_patronKDeSuBFSPropio\n",
			v139.clave.String(), v139.grupo, v139.alcance, v139.pasosAlc, v139.patron, v139.k)
	}
	fmt.Printf("A139_RESUMEN sesentadosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentadoses139), sumaPasosBloques139, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139 <= pasosRangos67[2])
	for _, v140 := range sesentatreses140 {
		fmt.Printf("A140_SESENTATRES clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene63PasosNo0_patronKDeSuBFSPropio\n",
			v140.clave.String(), v140.grupo, v140.alcance, v140.pasosAlc, v140.patron, v140.k)
	}
	fmt.Printf("A140_RESUMEN sesentatresPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentatreses140), sumaPasosBloques140, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140 <= pasosRangos67[2])
	for _, v141 := range sesentacuatroes141 {
		fmt.Printf("A141_SESENTACUATRO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene64PasosNo0_patronKDeSuBFSPropio\n",
			v141.clave.String(), v141.grupo, v141.alcance, v141.pasosAlc, v141.patron, v141.k)
	}
	fmt.Printf("A141_RESUMEN sesentacuatroPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentacuatroes141), sumaPasosBloques141, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141 <= pasosRangos67[2])
	for _, v142 := range sesentacincoes142 {
		fmt.Printf("A142_SESENTACINCO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene65PasosNo0_patronKDeSuBFSPropio\n",
			v142.clave.String(), v142.grupo, v142.alcance, v142.pasosAlc, v142.patron, v142.k)
	}
	fmt.Printf("A142_RESUMEN sesentacincoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentacincoes142), sumaPasosBloques142, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142 <= pasosRangos67[2])
	for _, v143 := range sesentaseises143 {
		fmt.Printf("A143_SESENTASEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene66PasosNo0_patronKDeSuBFSPropio\n",
			v143.clave.String(), v143.grupo, v143.alcance, v143.pasosAlc, v143.patron, v143.k)
	}
	fmt.Printf("A143_RESUMEN sesentaseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentaseises143), sumaPasosBloques143, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143 <= pasosRangos67[2])
	for _, v144 := range sesentasietes144 {
		fmt.Printf("A144_SESENTASIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene67PasosNo0_patronKDeSuBFSPropio\n",
			v144.clave.String(), v144.grupo, v144.alcance, v144.pasosAlc, v144.patron, v144.k)
	}
	fmt.Printf("A144_RESUMEN sesentasietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentasietes144), sumaPasosBloques144, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144 <= pasosRangos67[2])
	for _, v145 := range sesentaochoses145 {
		fmt.Printf("A145_SESENTAOCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene68PasosNo0_patronKDeSuBFSPropio\n",
			v145.clave.String(), v145.grupo, v145.alcance, v145.pasosAlc, v145.patron, v145.k)
	}
	fmt.Printf("A145_RESUMEN sesentaochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentaochoses145), sumaPasosBloques145, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145 <= pasosRangos67[2])
	for _, v146 := range sesentanueves146 {
		fmt.Printf("A146_SESENTANUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene69PasosNo0_patronKDeSuBFSPropio\n",
			v146.clave.String(), v146.grupo, v146.alcance, v146.pasosAlc, v146.patron, v146.k)
	}
	fmt.Printf("A146_RESUMEN sesentanuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(sesentanueves146), sumaPasosBloques146, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146 <= pasosRangos67[2])
	for _, v147 := range setentases147 {
		fmt.Printf("A147_SETENTA clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene70PasosNo0_patronKDeSuBFSPropio\n",
			v147.clave.String(), v147.grupo, v147.alcance, v147.pasosAlc, v147.patron, v147.k)
	}
	fmt.Printf("A147_RESUMEN setentaPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentases147), sumaPasosBloques147, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147 <= pasosRangos67[2])
	for _, v148 := range setentauns148 {
		fmt.Printf("A148_SETENTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene71PasosNo0_patronKDeSuBFSPropio\n",
			v148.clave.String(), v148.grupo, v148.alcance, v148.pasosAlc, v148.patron, v148.k)
	}
	fmt.Printf("A148_RESUMEN setentaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentauns148), sumaPasosBloques148, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148 <= pasosRangos67[2])
	for _, v149 := range setentadoses149 {
		fmt.Printf("A149_SETENTADOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene72PasosNo0_patronKDeSuBFSPropio\n",
			v149.clave.String(), v149.grupo, v149.alcance, v149.pasosAlc, v149.patron, v149.k)
	}
	fmt.Printf("A149_RESUMEN setentadosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentadoses149), sumaPasosBloques149, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149 <= pasosRangos67[2])
	for _, v150 := range setentatreses150 {
		fmt.Printf("A150_SETENTATRES clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene73PasosNo0_patronKDeSuBFSPropio\n",
			v150.clave.String(), v150.grupo, v150.alcance, v150.pasosAlc, v150.patron, v150.k)
	}
	fmt.Printf("A150_RESUMEN setentatresPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentatreses150), sumaPasosBloques150, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150 <= pasosRangos67[2])
	for _, v151 := range setentacuatroes151 {
		fmt.Printf("A151_SETENTACUATRO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene74PasosNo0_patronKDeSuBFSPropio\n",
			v151.clave.String(), v151.grupo, v151.alcance, v151.pasosAlc, v151.patron, v151.k)
	}
	fmt.Printf("A151_RESUMEN setentacuatroPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentacuatroes151), sumaPasosBloques151, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151 <= pasosRangos67[2])
	for _, v152 := range setentacincoes152 {
		fmt.Printf("A152_SETENTACINCO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene75PasosNo0_patronKDeSuBFSPropio\n",
			v152.clave.String(), v152.grupo, v152.alcance, v152.pasosAlc, v152.patron, v152.k)
	}
	fmt.Printf("A152_RESUMEN setentacincoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentacincoes152), sumaPasosBloques152, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152 <= pasosRangos67[2])
	for _, v153 := range setentaseises153 {
		fmt.Printf("A153_SETENTASEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene76PasosNo0_patronKDeSuBFSPropio\n",
			v153.clave.String(), v153.grupo, v153.alcance, v153.pasosAlc, v153.patron, v153.k)
	}
	fmt.Printf("A153_RESUMEN setentaseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentaseises153), sumaPasosBloques153, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153 <= pasosRangos67[2])
	for _, v154 := range setentasietes154 {
		fmt.Printf("A154_SETENTASIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene77PasosNo0_patronKDeSuBFSPropio\n",
			v154.clave.String(), v154.grupo, v154.alcance, v154.pasosAlc, v154.patron, v154.k)
	}
	fmt.Printf("A154_RESUMEN setentasietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentasietes154), sumaPasosBloques154, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154 <= pasosRangos67[2])
	for _, v155 := range setentaochoses155 {
		fmt.Printf("A155_SETENTAOCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene78PasosNo0_patronKDeSuBFSPropio\n",
			v155.clave.String(), v155.grupo, v155.alcance, v155.pasosAlc, v155.patron, v155.k)
	}
	fmt.Printf("A155_RESUMEN setentaochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentaochoses155), sumaPasosBloques155, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155 <= pasosRangos67[2])
	for _, v156 := range setentanueves156 {
		fmt.Printf("A156_SETENTANUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene79PasosNo0_patronKDeSuBFSPropio\n",
			v156.clave.String(), v156.grupo, v156.alcance, v156.pasosAlc, v156.patron, v156.k)
	}
	fmt.Printf("A156_RESUMEN setentanuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(setentanueves156), sumaPasosBloques156, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156 <= pasosRangos67[2])
	for _, v157 := range ochentases157 {
		fmt.Printf("A157_OCHENTA clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene80PasosNo0_patronKDeSuBFSPropio\n",
			v157.clave.String(), v157.grupo, v157.alcance, v157.pasosAlc, v157.patron, v157.k)
	}
	fmt.Printf("A157_RESUMEN ochentaPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentases157), sumaPasosBloques157, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157 <= pasosRangos67[2])
	for _, v158 := range ochentauns158 {
		fmt.Printf("A158_OCHENTAUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene81PasosNo0_patronKDeSuBFSPropio\n",
			v158.clave.String(), v158.grupo, v158.alcance, v158.pasosAlc, v158.patron, v158.k)
	}
	fmt.Printf("A158_RESUMEN ochentaunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentauns158), sumaPasosBloques158, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158 <= pasosRangos67[2])
	for _, v159 := range ochentadoses159 {
		fmt.Printf("A159_OCHENTADOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene82PasosNo0_patronKDeSuBFSPropio\n",
			v159.clave.String(), v159.grupo, v159.alcance, v159.pasosAlc, v159.patron, v159.k)
	}
	fmt.Printf("A159_RESUMEN ochentadosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentadoses159), sumaPasosBloques159, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159 <= pasosRangos67[2])
	for _, v160 := range ochentatreses160 {
		fmt.Printf("A160_OCHENTATRES clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene83PasosNo0_patronKDeSuBFSPropio\n",
			v160.clave.String(), v160.grupo, v160.alcance, v160.pasosAlc, v160.patron, v160.k)
	}
	fmt.Printf("A160_RESUMEN ochentatresPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentatreses160), sumaPasosBloques160, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160 <= pasosRangos67[2])
	for _, v161 := range ochentacuatroes161 {
		fmt.Printf("A161_OCHENTACUATRO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene84PasosNo0_patronKDeSuBFSPropio\n",
			v161.clave.String(), v161.grupo, v161.alcance, v161.pasosAlc, v161.patron, v161.k)
	}
	fmt.Printf("A161_RESUMEN ochentacuatroPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentacuatroes161), sumaPasosBloques161, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161 <= pasosRangos67[2])
	for _, v162 := range ochentacincoes162 {
		fmt.Printf("A162_OCHENTACINCO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene85PasosNo0_patronKDeSuBFSPropio\n",
			v162.clave.String(), v162.grupo, v162.alcance, v162.pasosAlc, v162.patron, v162.k)
	}
	fmt.Printf("A162_RESUMEN ochentacincoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentacincoes162), sumaPasosBloques162, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162 <= pasosRangos67[2])
	for _, v163 := range ochentaseises163 {
		fmt.Printf("A163_OCHENTASEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene86PasosNo0_patronKDeSuBFSPropio\n",
			v163.clave.String(), v163.grupo, v163.alcance, v163.pasosAlc, v163.patron, v163.k)
	}
	fmt.Printf("A163_RESUMEN ochentaseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentaseises163), sumaPasosBloques163, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163 <= pasosRangos67[2])
	for _, v164 := range ochentasietes164 {
		fmt.Printf("A164_OCHENTASIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene87PasosNo0_patronKDeSuBFSPropio\n",
			v164.clave.String(), v164.grupo, v164.alcance, v164.pasosAlc, v164.patron, v164.k)
	}
	fmt.Printf("A164_RESUMEN ochentasietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentasietes164), sumaPasosBloques164, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164 <= pasosRangos67[2])
	for _, v165 := range ochentaochoses165 {
		fmt.Printf("A165_OCHENTAOCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene88PasosNo0_patronKDeSuBFSPropio\n",
			v165.clave.String(), v165.grupo, v165.alcance, v165.pasosAlc, v165.patron, v165.k)
	}
	fmt.Printf("A165_RESUMEN ochentaochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentaochoses165), sumaPasosBloques165, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165 <= pasosRangos67[2])
	for _, v166 := range ochentanueves166 {
		fmt.Printf("A166_OCHENTANUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene89PasosNo0_patronKDeSuBFSPropio\n",
			v166.clave.String(), v166.grupo, v166.alcance, v166.pasosAlc, v166.patron, v166.k)
	}
	fmt.Printf("A166_RESUMEN ochentanuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(ochentanueves166), sumaPasosBloques166, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166 <= pasosRangos67[2])
	for _, v167 := range noventases167 {
		fmt.Printf("A167_NOVENTA clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene90PasosNo0_patronKDeSuBFSPropio\n",
			v167.clave.String(), v167.grupo, v167.alcance, v167.pasosAlc, v167.patron, v167.k)
	}
	fmt.Printf("A167_RESUMEN noventaPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventases167), sumaPasosBloques167, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167 <= pasosRangos67[2])
	for _, v168 := range noventayuns168 {
		fmt.Printf("A168_NOVENTAYUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene91PasosNo0_patronKDeSuBFSPropio\n",
			v168.clave.String(), v168.grupo, v168.alcance, v168.pasosAlc, v168.patron, v168.k)
	}
	fmt.Printf("A168_RESUMEN noventayunPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventayuns168), sumaPasosBloques168, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168 <= pasosRangos67[2])
	for _, v169 := range noventadoses169 {
		fmt.Printf("A169_NOVENTADOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene92PasosNo0_patronKDeSuBFSPropio\n",
			v169.clave.String(), v169.grupo, v169.alcance, v169.pasosAlc, v169.patron, v169.k)
	}
	fmt.Printf("A169_RESUMEN noventadosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventadoses169), sumaPasosBloques169, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169 <= pasosRangos67[2])
	for _, v170 := range noventatreses170 {
		fmt.Printf("A170_NOVENTATRES clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene93PasosNo0_patronKDeSuBFSPropio\n",
			v170.clave.String(), v170.grupo, v170.alcance, v170.pasosAlc, v170.patron, v170.k)
	}
	fmt.Printf("A170_RESUMEN noventatresPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventatreses170), sumaPasosBloques170, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170 <= pasosRangos67[2])
	for _, v171 := range noventacuatroes171 {
		fmt.Printf("A171_NOVENTACUATRO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene94PasosNo0_patronKDeSuBFSPropio\n",
			v171.clave.String(), v171.grupo, v171.alcance, v171.pasosAlc, v171.patron, v171.k)
	}
	fmt.Printf("A171_RESUMEN noventacuatroPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventacuatroes171), sumaPasosBloques171, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171 <= pasosRangos67[2])
	for _, v172 := range noventacincoes172 {
		fmt.Printf("A172_NOVENTACINCO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene95PasosNo0_patronKDeSuBFSPropio\n",
			v172.clave.String(), v172.grupo, v172.alcance, v172.pasosAlc, v172.patron, v172.k)
	}
	fmt.Printf("A172_RESUMEN noventacincoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventacincoes172), sumaPasosBloques172, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172 <= pasosRangos67[2])
	for _, v173 := range noventiseises173 {
		fmt.Printf("A173_NOVENTISEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene96PasosNo0_patronKDeSuBFSPropio\n",
			v173.clave.String(), v173.grupo, v173.alcance, v173.pasosAlc, v173.patron, v173.k)
	}
	fmt.Printf("A173_RESUMEN noventiseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventiseises173), sumaPasosBloques173, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173 <= pasosRangos67[2])
	for _, v174 := range noventasietes174 {
		fmt.Printf("A174_NOVENTASIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene97PasosNo0_patronKDeSuBFSPropio\n",
			v174.clave.String(), v174.grupo, v174.alcance, v174.pasosAlc, v174.patron, v174.k)
	}
	fmt.Printf("A174_RESUMEN noventasietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventasietes174), sumaPasosBloques174, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174 <= pasosRangos67[2])
	for _, v175 := range noventaochoses175 {
		fmt.Printf("A175_NOVENTAOCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene98PasosNo0_patronKDeSuBFSPropio\n",
			v175.clave.String(), v175.grupo, v175.alcance, v175.pasosAlc, v175.patron, v175.k)
	}
	fmt.Printf("A175_RESUMEN noventaochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventaochoses175), sumaPasosBloques175, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175 <= pasosRangos67[2])
	for _, v176 := range noventanueves176 {
		fmt.Printf("A176_NOVENTANUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene99PasosNo0_patronKDeSuBFSPropio\n",
			v176.clave.String(), v176.grupo, v176.alcance, v176.pasosAlc, v176.patron, v176.k)
	}
	fmt.Printf("A176_RESUMEN noventanuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(noventanueves176), sumaPasosBloques176, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176 <= pasosRangos67[2])
	for _, v177 := range cieneses177 {
		fmt.Printf("A177_CIEN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene100PasosNo0_patronKDeSuBFSPropio\n",
			v177.clave.String(), v177.grupo, v177.alcance, v177.pasosAlc, v177.patron, v177.k)
	}
	fmt.Printf("A177_RESUMEN cienPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cieneses177), sumaPasosBloques177, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177 <= pasosRangos67[2])
	for _, v178 := range cientounes178 {
		fmt.Printf("A178_CIENTOUN clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene101PasosNo0_patronKDeSuBFSPropio\n",
			v178.clave.String(), v178.grupo, v178.alcance, v178.pasosAlc, v178.patron, v178.k)
	}
	fmt.Printf("A178_RESUMEN cientounPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientounes178), sumaPasosBloques178, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178 <= pasosRangos67[2])
	for _, v179 := range cientodoses179 {
		fmt.Printf("A179_CIENTODOS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene102PasosNo0_patronKDeSuBFSPropio\n",
			v179.clave.String(), v179.grupo, v179.alcance, v179.pasosAlc, v179.patron, v179.k)
	}
	fmt.Printf("A179_RESUMEN cientodosPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientodoses179), sumaPasosBloques179, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179 <= pasosRangos67[2])
	for _, v180 := range cientotreses180 {
		fmt.Printf("A180_CIENTOTRES clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene103PasosNo0_patronKDeSuBFSPropio\n",
			v180.clave.String(), v180.grupo, v180.alcance, v180.pasosAlc, v180.patron, v180.k)
	}
	fmt.Printf("A180_RESUMEN cientotresPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientotreses180), sumaPasosBloques180, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180 <= pasosRangos67[2])
	for _, v181 := range cientocuatroes181 {
		fmt.Printf("A181_CIENTOCUATRO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene104PasosNo0_patronKDeSuBFSPropio\n",
			v181.clave.String(), v181.grupo, v181.alcance, v181.pasosAlc, v181.patron, v181.k)
	}
	fmt.Printf("A181_RESUMEN cientocuatroPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientocuatroes181), sumaPasosBloques181, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181 <= pasosRangos67[2])
	for _, v182 := range cientocincoes182 {
		fmt.Printf("A182_CIENTOCINCO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene105PasosNo0_patronKDeSuBFSPropio\n",
			v182.clave.String(), v182.grupo, v182.alcance, v182.pasosAlc, v182.patron, v182.k)
	}
	fmt.Printf("A182_RESUMEN cientocincoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientocincoes182), sumaPasosBloques182, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182 <= pasosRangos67[2])
	for _, v183 := range cientoseises183 {
		fmt.Printf("A183_CIENTOSEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene106PasosNo0_patronKDeSuBFSPropio\n",
			v183.clave.String(), v183.grupo, v183.alcance, v183.pasosAlc, v183.patron, v183.k)
	}
	fmt.Printf("A183_RESUMEN cientoseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientoseises183), sumaPasosBloques183, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183 <= pasosRangos67[2])
	for _, v184 := range cientosietes184 {
		fmt.Printf("A184_CIENTOSIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene107PasosNo0_patronKDeSuBFSPropio\n",
			v184.clave.String(), v184.grupo, v184.alcance, v184.pasosAlc, v184.patron, v184.k)
	}
	fmt.Printf("A184_RESUMEN cientosietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientosietes184), sumaPasosBloques184, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184 <= pasosRangos67[2])
	for _, v185 := range cientochoses185 {
		fmt.Printf("A185_CIENTOCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene108PasosNo0_patronKDeSuBFSPropio\n",
			v185.clave.String(), v185.grupo, v185.alcance, v185.pasosAlc, v185.patron, v185.k)
	}
	fmt.Printf("A185_RESUMEN cientochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientochoses185), sumaPasosBloques185, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185 <= pasosRangos67[2])
	for _, v186 := range cientonueves186 {
		fmt.Printf("A186_CIENTONUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene109PasosNo0_patronKDeSuBFSPropio\n",
			v186.clave.String(), v186.grupo, v186.alcance, v186.pasosAlc, v186.patron, v186.k)
	}
	fmt.Printf("A186_RESUMEN cientonuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientonueves186), sumaPasosBloques186, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186 <= pasosRangos67[2])
	for _, v187 := range cientodiezes187 {
		fmt.Printf("A187_CIENTODIEZ clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene110PasosNo0_patronKDeSuBFSPropio\n",
			v187.clave.String(), v187.grupo, v187.alcance, v187.pasosAlc, v187.patron, v187.k)
	}
	fmt.Printf("A187_RESUMEN cientodiezPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientodiezes187), sumaPasosBloques187, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187 <= pasosRangos67[2])
	for _, v188 := range cientoonces188 {
		fmt.Printf("A188_CIENTOONCE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene111PasosNo0_patronKDeSuBFSPropio\n",
			v188.clave.String(), v188.grupo, v188.alcance, v188.pasosAlc, v188.patron, v188.k)
	}
	fmt.Printf("A188_RESUMEN cientooncePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientoonces188), sumaPasosBloques188, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188 <= pasosRangos67[2])
	for _, v189 := range cientodoces189 {
		fmt.Printf("A189_CIENTODOCE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene112PasosNo0_patronKDeSuBFSPropio\n",
			v189.clave.String(), v189.grupo, v189.alcance, v189.pasosAlc, v189.patron, v189.k)
	}
	fmt.Printf("A189_RESUMEN cientodocePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d cientooncePasosA188=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientodoces189), sumaPasosBloques189, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), len(cientoonces188), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188)+len(cientodoces189) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188+sumaPasosBloques189 <= pasosRangos67[2])
	for _, v190 := range cientotreces190 {
		fmt.Printf("A190_CIENTOTRECE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene113PasosNo0_patronKDeSuBFSPropio\n",
			v190.clave.String(), v190.grupo, v190.alcance, v190.pasosAlc, v190.patron, v190.k)
	}
	fmt.Printf("A190_RESUMEN cientotrecePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d cientooncePasosA188=%d cientodocePasosA189=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientotreces190), sumaPasosBloques190, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), len(cientoonces188), len(cientodoces189), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188)+len(cientodoces189)+len(cientotreces190) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188+sumaPasosBloques189+sumaPasosBloques190 <= pasosRangos67[2])
	for _, v191 := range cientocatorces191 {
		fmt.Printf("A191_CIENTOCATORCE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene114PasosNo0_patronKDeSuBFSPropio\n",
			v191.clave.String(), v191.grupo, v191.alcance, v191.pasosAlc, v191.patron, v191.k)
	}
	fmt.Printf("A191_RESUMEN cientocatorcePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d cientooncePasosA188=%d cientodocePasosA189=%d cientotrecePasosA190=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientocatorces191), sumaPasosBloques191, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), len(cientoonces188), len(cientodoces189), len(cientotreces190), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188)+len(cientodoces189)+len(cientotreces190)+len(cientocatorces191) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188+sumaPasosBloques189+sumaPasosBloques190+sumaPasosBloques191 <= pasosRangos67[2])
	for _, v192 := range cientoquinces192 {
		fmt.Printf("A192_CIENTOQUINCE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene115PasosNo0_patronKDeSuBFSPropio\n",
			v192.clave.String(), v192.grupo, v192.alcance, v192.pasosAlc, v192.patron, v192.k)
	}
	fmt.Printf("A192_RESUMEN cientoquincePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d cientooncePasosA188=%d cientodocePasosA189=%d cientotrecePasosA190=%d cientocatorcePasosA191=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientoquinces192), sumaPasosBloques192, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), len(cientoonces188), len(cientodoces189), len(cientotreces190), len(cientocatorces191), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188)+len(cientodoces189)+len(cientotreces190)+len(cientocatorces191)+len(cientoquinces192) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188+sumaPasosBloques189+sumaPasosBloques190+sumaPasosBloques191+sumaPasosBloques192 <= pasosRangos67[2])
	for _, v193 := range cientodieciseises193 {
		fmt.Printf("A193_CIENTODIECISEIS clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene116PasosNo0_patronKDeSuBFSPropio\n",
			v193.clave.String(), v193.grupo, v193.alcance, v193.pasosAlc, v193.patron, v193.k)
	}
	fmt.Printf("A193_RESUMEN cientodieciseisPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d cientooncePasosA188=%d cientodocePasosA189=%d cientotrecePasosA190=%d cientocatorcePasosA191=%d cientoquincePasosA192=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientodieciseises193), sumaPasosBloques193, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), len(cientoonces188), len(cientodoces189), len(cientotreces190), len(cientocatorces191), len(cientoquinces192), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188)+len(cientodoces189)+len(cientotreces190)+len(cientocatorces191)+len(cientoquinces192)+len(cientodieciseises193) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188+sumaPasosBloques189+sumaPasosBloques190+sumaPasosBloques191+sumaPasosBloques192+sumaPasosBloques193 <= pasosRangos67[2])
	for _, v194 := range cientodiecisietes194 {
		fmt.Printf("A194_CIENTODIECISIETE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene117PasosNo0_patronKDeSuBFSPropio\n",
			v194.clave.String(), v194.grupo, v194.alcance, v194.pasosAlc, v194.patron, v194.k)
	}
	fmt.Printf("A194_RESUMEN cientodiecisietePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d cientooncePasosA188=%d cientodocePasosA189=%d cientotrecePasosA190=%d cientocatorcePasosA191=%d cientoquincePasosA192=%d cientodieciseisPasosA193=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientodiecisietes194), sumaPasosBloques194, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), len(cientoonces188), len(cientodoces189), len(cientotreces190), len(cientocatorces191), len(cientoquinces192), len(cientodieciseises193), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188)+len(cientodoces189)+len(cientotreces190)+len(cientocatorces191)+len(cientoquinces192)+len(cientodieciseises193) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188+sumaPasosBloques189+sumaPasosBloques190+sumaPasosBloques191+sumaPasosBloques192+sumaPasosBloques193 <= pasosRangos67[2])
	for _, v195 := range cientodieciochos195 {
		fmt.Printf("A195_CIENTODIECIOCHO clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene118PasosNo0_patronKDeSuBFSPropio\n",
			v195.clave.String(), v195.grupo, v195.alcance, v195.pasosAlc, v195.patron, v195.k)
	}
	fmt.Printf("A195_RESUMEN cientodieciochoPasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d cientooncePasosA188=%d cientodocePasosA189=%d cientotrecePasosA190=%d cientocatorcePasosA191=%d cientoquincePasosA192=%d cientodieciseisPasosA193=%d cientodiecisietePasosA194=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientodieciochos195), sumaPasosBloques195, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), len(cientoonces188), len(cientodoces189), len(cientotreces190), len(cientocatorces191), len(cientoquinces192), len(cientodieciseises193), len(cientodiecisietes194), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188)+len(cientodoces189)+len(cientotreces190)+len(cientocatorces191)+len(cientoquinces192)+len(cientodieciseises193)+len(cientodiecisietes194) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188+sumaPasosBloques189+sumaPasosBloques190+sumaPasosBloques191+sumaPasosBloques192+sumaPasosBloques193+sumaPasosBloques194 <= pasosRangos67[2])
	for _, v196 := range cientodiecinueves196 {
		fmt.Printf("A196_CIENTODIECINUEVE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene119PasosNo0_patronKDeSuBFSPropio\n",
			v196.clave.String(), v196.grupo, v196.alcance, v196.pasosAlc, v196.patron, v196.k)
	}
	fmt.Printf("A196_RESUMEN cientodiecinuevePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d cientooncePasosA188=%d cientodocePasosA189=%d cientotrecePasosA190=%d cientocatorcePasosA191=%d cientoquincePasosA192=%d cientodieciseisPasosA193=%d cientodiecisietePasosA194=%d cientodieciochoPasosA195=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientodiecinueves196), sumaPasosBloques196, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), len(cientoonces188), len(cientodoces189), len(cientotreces190), len(cientocatorces191), len(cientoquinces192), len(cientodieciseises193), len(cientodiecisietes194), len(cientodieciochos195), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188)+len(cientodoces189)+len(cientotreces190)+len(cientocatorces191)+len(cientoquinces192)+len(cientodieciseises193)+len(cientodiecisietes194)+len(cientodieciochos195) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188+sumaPasosBloques189+sumaPasosBloques190+sumaPasosBloques191+sumaPasosBloques192+sumaPasosBloques193+sumaPasosBloques194+sumaPasosBloques195 <= pasosRangos67[2])
	for _, v197 := range cientoveintes197 {
		fmt.Printf("A197_CIENTOVEINTE clave=%s grupo=%s alcancePorCierre=%d sumaPasosAlcance=%d patronPropio=%s kPropio=%d nota=noEsFanInDeCeroA69_tiene120PasosNo0_patronKDeSuBFSPropio\n",
			v197.clave.String(), v197.grupo, v197.alcance, v197.pasosAlc, v197.patron, v197.k)
	}
	fmt.Printf("A197_RESUMEN cientoveintePasos=%d sumaPasosBloques=%d oncePasosA88=%d docePasosA89=%d trecePasosA90=%d catorcePasosA91=%d quincePasosA92=%d dieciseisPasosA93=%d diecisietePasosA94=%d dieciochoPasosA95=%d diecinuevePasosA96=%d veintePasosA97=%d veintiunoPasosA98=%d veintidosPasosA99=%d veintitresPasosA100=%d veinticuatroPasosA101=%d veinticincoPasosA102=%d veintiseisPasosA103=%d veintisietePasosA104=%d veintiochoPasosA105=%d veintinuevePasosA106=%d treintaPasosA107=%d treintaunPasosA108=%d treintadosPasosA109=%d treintatresPasosA110=%d treintacuatroPasosA111=%d treintacincoPasosA112=%d treintaseisPasosA113=%d treintasietePasosA114=%d treintaochoPasosA115=%d treintinuevePasosA116=%d cuarentaPasosA117=%d cuarentaunPasosA118=%d cuarentadosPasosA119=%d cuarentaunPasosA120=%d cuarentaunoPasosA121=%d cuarentadosPasosA122=%d cuarentaunPasosA123=%d cuarentaunPasosA124=%d cuarentaunPasosA125=%d cuarentainuevePasosA126=%d cincuentaPasosA127=%d cincuentaunPasosA128=%d cincuentadosPasosA129=%d cincuentatresPasosA130=%d cincuentacuatroPasosA131=%d cincuentacincoPasosA132=%d cincuentaseisPasosA133=%d cincuentasietePasosA134=%d cincuentaochoPasosA135=%d cincuentanuevePasosA136=%d sesentaPasosA137=%d sesentaunPasosA138=%d sesentadosPasosA139=%d sesentatresPasosA140=%d sesentacuatroPasosA141=%d sesentacincoPasosA142=%d sesentaseisPasosA143=%d sesentasietePasosA144=%d sesentaochoPasosA145=%d sesentanuevePasosA146=%d setentaPasosA147=%d setentaunPasosA148=%d setentadosPasosA149=%d setentatresPasosA150=%d setentacuatroPasosA151=%d setentacincoPasosA152=%d setentaseisPasosA153=%d setentasietePasosA154=%d setentaochoPasosA155=%d setentanuevePasosA156=%d ochentaPasosA157=%d ochentaunPasosA158=%d ochentadosPasosA159=%d ochentatresPasosA160=%d ochentacuatroPasosA161=%d ochentacincoPasosA162=%d ochentaseisPasosA163=%d ochentasietePasosA164=%d ochentaochoPasosA165=%d ochentanuevePasosA166=%d noventaPasosA167=%d noventayunPasosA168=%d noventadosPasosA169=%d noventatresPasosA170=%d noventacuatroPasosA171=%d noventacincoPasosA172=%d noventiseisPasosA173=%d noventasietePasosA174=%d noventaochoPasosA175=%d noventanuevePasosA176=%d cienPasosA177=%d cientounPasosA178=%d cientodosPasosA179=%d cientotresPasosA180=%d cientocuatroPasosA181=%d cientocincoPasosA182=%d cientoseisPasosA183=%d cientosietePasosA184=%d cientochoPasosA185=%d cientonuevePasosA186=%d cientodiezPasosA187=%d cientooncePasosA188=%d cientodocePasosA189=%d cientotrecePasosA190=%d cientocatorcePasosA191=%d cientoquincePasosA192=%d cientodieciseisPasosA193=%d cientodiecisietePasosA194=%d cientodieciochoPasosA195=%d cientodiecinuevePasosA196=%d rango11100A67Bloques=%d rango11100A67Pasos=%d dentroDeRango=%v\n",
		len(cientoveintes197), sumaPasosBloques197, len(onzes88), len(doces89), len(treces90), len(catorces91), len(quinces92), len(dieciseises93), len(diecisietes94), len(dieciochos95), len(diecinueves96), len(veintes97), len(veintiunos98), len(veintidoses99), len(veintitreses100), len(veinticuatros101), len(veinticincoes102), len(veintiseises103), len(veintisietes104), len(veintiochos105), len(veintinueves106), len(treintas107), len(treintauns108), len(treintadoses109), len(treintatreses110), len(treintacuatros111), len(treintacincos112), len(treintaseises113), len(treintasietes114), len(treintaochos115), len(treintinueves116), len(cuarentas117), len(cuarentauns118), len(cuarentadoses119), len(cuarentauns120), len(cuarentaunos121), len(cuarentadoses122), len(cuarentauns123), len(cuarentauns124), len(cuarentauns125), len(cuarentainueves126), len(cincuentas127), len(cuarentauns128), len(cincuentadoses129), len(cincuentatreses130), len(cincuentacuatroes131), len(cincuentacincoes132), len(cincuentaseises133), len(cincuentasietes134), len(cincuentaochoses135), len(cincuentanueves136), len(sesentases137), len(sesentauns138), len(sesentadoses139), len(sesentatreses140), len(sesentacuatroes141), len(sesentacincoes142), len(sesentaseises143), len(sesentasietes144), len(sesentaochoses145), len(sesentanueves146), len(setentases147), len(setentauns148), len(setentadoses149), len(setentatreses150), len(setentacuatroes151), len(setentacincoes152), len(setentaseises153), len(setentasietes154), len(setentaochoses155), len(setentanueves156), len(ochentases157), len(ochentauns158), len(ochentadoses159), len(ochentatreses160), len(ochentacuatroes161), len(ochentacincoes162), len(ochentaseises163), len(ochentasietes164), len(ochentaochoses165), len(ochentanueves166), len(noventases167), len(noventayuns168), len(noventadoses169), len(noventatreses170), len(noventacuatroes171), len(noventacincoes172), len(noventiseises173), len(noventasietes174), len(noventaochoses175), len(noventanueves176), len(cieneses177), len(cientounes178), len(cientodoses179), len(cientotreses180), len(cientocuatroes181), len(cientocincoes182), len(cientoseises183), len(cientosietes184), len(cientochoses185), len(cientonueves186), len(cientodiezes187), len(cientoonces188), len(cientodoces189), len(cientotreces190), len(cientocatorces191), len(cientoquinces192), len(cientodieciseises193), len(cientodiecisietes194), len(cientodieciochos195), len(cientodiecinueves196), conteos67[2], pasosRangos67[2], len(onzes88)+len(doces89)+len(treces90)+len(catorces91)+len(quinces92)+len(dieciseises93)+len(diecisietes94)+len(dieciochos95)+len(diecinueves96)+len(veintes97)+len(veintiunos98)+len(veintidoses99)+len(veintitreses100)+len(veinticuatros101)+len(veinticincoes102)+len(veintiseises103)+len(veintisietes104)+len(veintiochos105)+len(veintinueves106)+len(treintas107)+len(treintauns108)+len(treintadoses109)+len(treintatreses110)+len(treintacuatros111)+len(treintacincos112)+len(treintaseises113)+len(treintasietes114)+len(treintaochos115)+len(treintinueves116)+len(cuarentas117)+len(cuarentauns118)+len(cuarentadoses119)+len(cuarentauns120)+len(cuarentaunos121)+len(cuarentadoses122)+len(cuarentauns123)+len(cuarentauns124)+len(cuarentauns125)+len(cuarentainueves126)+len(cincuentas127)+len(cuarentauns128)+len(cincuentadoses129)+len(cincuentatreses130)+len(cincuentacuatroes131)+len(cincuentacincoes132)+len(cincuentaseises133)+len(cincuentasietes134)+len(cincuentaochoses135)+len(cincuentanueves136)+len(sesentases137)+len(sesentauns138)+len(sesentadoses139)+len(sesentatreses140)+len(sesentacuatroes141)+len(sesentacincoes142)+len(sesentaseises143)+len(sesentasietes144)+len(sesentaochoses145)+len(sesentanueves146)+len(setentases147)+len(setentauns148)+len(setentadoses149)+len(setentatreses150)+len(setentacuatroes151)+len(setentacincoes152)+len(setentaseises153)+len(setentasietes154)+len(setentaochoses155)+len(setentanueves156)+len(ochentases157)+len(ochentauns158)+len(ochentadoses159)+len(ochentatreses160)+len(ochentacuatroes161)+len(ochentacincoes162)+len(ochentaseises163)+len(ochentasietes164)+len(ochentaochoses165)+len(ochentanueves166)+len(noventases167)+len(noventayuns168)+len(noventadoses169)+len(noventatreses170)+len(noventacuatroes171)+len(noventacincoes172)+len(noventiseises173)+len(noventasietes174)+len(noventaochoses175)+len(noventanueves176)+len(cieneses177)+len(cientounes178)+len(cientodoses179)+len(cientotreses180)+len(cientocuatroes181)+len(cientocincoes182)+len(cientoseises183)+len(cientosietes184)+len(cientochoses185)+len(cientonueves186)+len(cientodiezes187)+len(cientoonces188)+len(cientodoces189)+len(cientotreces190)+len(cientocatorces191)+len(cientoquinces192)+len(cientodieciseises193)+len(cientodiecisietes194)+len(cientodieciochos195)+len(cientodiecinueves196) <= conteos67[2] && sumaPasosBloques88+sumaPasosBloques89+sumaPasosBloques90+sumaPasosBloques91+sumaPasosBloques92+sumaPasosBloques93+sumaPasosBloques94+sumaPasosBloques95+sumaPasosBloques96+sumaPasosBloques97+sumaPasosBloques98+sumaPasosBloques99+sumaPasosBloques100+sumaPasosBloques101+sumaPasosBloques102+sumaPasosBloques103+sumaPasosBloques104+sumaPasosBloques105+sumaPasosBloques106+sumaPasosBloques107+sumaPasosBloques108+sumaPasosBloques109+sumaPasosBloques110+sumaPasosBloques111+sumaPasosBloques112+sumaPasosBloques113+sumaPasosBloques114+sumaPasosBloques115+sumaPasosBloques116+sumaPasosBloques117+sumaPasosBloques118+sumaPasosBloques119+sumaPasosBloques120+sumaPasosBloques121+sumaPasosBloques122+sumaPasosBloques123+sumaPasosBloques124+sumaPasosBloques125+sumaPasosBloques126+sumaPasosBloques127+sumaPasosBloques128+sumaPasosBloques129+sumaPasosBloques130+sumaPasosBloques131+sumaPasosBloques132+sumaPasosBloques133+sumaPasosBloques134+sumaPasosBloques135+sumaPasosBloques136+sumaPasosBloques137+sumaPasosBloques138+sumaPasosBloques139+sumaPasosBloques140+sumaPasosBloques141+sumaPasosBloques142+sumaPasosBloques143+sumaPasosBloques144+sumaPasosBloques145+sumaPasosBloques146+sumaPasosBloques147+sumaPasosBloques148+sumaPasosBloques149+sumaPasosBloques150+sumaPasosBloques151+sumaPasosBloques152+sumaPasosBloques153+sumaPasosBloques154+sumaPasosBloques155+sumaPasosBloques156+sumaPasosBloques157+sumaPasosBloques158+sumaPasosBloques159+sumaPasosBloques160+sumaPasosBloques161+sumaPasosBloques162+sumaPasosBloques163+sumaPasosBloques164+sumaPasosBloques165+sumaPasosBloques166+sumaPasosBloques167+sumaPasosBloques168+sumaPasosBloques169+sumaPasosBloques170+sumaPasosBloques171+sumaPasosBloques172+sumaPasosBloques173+sumaPasosBloques174+sumaPasosBloques175+sumaPasosBloques176+sumaPasosBloques177+sumaPasosBloques178+sumaPasosBloques179+sumaPasosBloques180+sumaPasosBloques181+sumaPasosBloques182+sumaPasosBloques183+sumaPasosBloques184+sumaPasosBloques185+sumaPasosBloques186+sumaPasosBloques187+sumaPasosBloques188+sumaPasosBloques189+sumaPasosBloques190+sumaPasosBloques191+sumaPasosBloques192+sumaPasosBloques193+sumaPasosBloques194+sumaPasosBloques195+sumaPasosBloques196 <= pasosRangos67[2])
	fmt.Println("DEFINICIONES ponderada=visitasEnBloqueCompilable/total; rachaMediaCubierta=visitasCubiertas/nºRachasCubiertas; compilable=todasLasInstrsSoportadas(SVCcuentaFrontera)")
}
