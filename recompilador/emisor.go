// Emisor IR→WASM del prototipo A14 (sin enchufar al motor).
//
// ABI del módulo emitido (documentado en DISENO-A1.md §8):
//   - Memoria lineal exportada ("memory", 1 página). Marco en el offset 0:
//     r0..r15 como 16 palabras LE en 0..63 y el CPSR en 64 (4 bytes LE).
//   - Función exportada "run" sin parámetros: carga el marco a globales,
//     ejecuta los bloques alcanzables desde la entrada con un dispatcher
//     por variable de bloque, y guarda registros+CPSR de vuelta en el
//     marco (conservando los bits bajos del CPSR del marco). Un acceso de
//     memoria fuera de rango para ANTES de ejecutarse: deja 1 en la
//     palabra de estado del marco (offset 68), id de bloque -2 exportado
//     en el marco (offset 72) y el resto del estado ya aplicado (frontera
//     precisa, como EjecutarIR). BX LR sale con id -1 y estado 0.
//
// Subconjunto emitido (ver EmitirWASM): datos MOV/MOVW/MOVT/ADD/SUB/CMP,
// lógicas AND/ORR/EOR/BIC/MVN, RSB/ADC/TST, memoria simple LDR/STR,
// pila LDM/STM/PUSH/POP, dobles palabra LDRD/STRD, ramas
// B/CBZ/CBNZ, BL directo y BLX inmediato con pila de retorno en globales
// (profundidad 64) y BX LR como retorno/salida. PC en lista se emite
// (A20) y LDR palabra a PC también (A24) por id dinámico: el valor
// cargado manda (bit 0 = interworking), desconocido = frontera
// estado=1/id=-2. SVC se emite como frontera de estado (A24): para con
// estado=1/id=-2 ANTES del SVC, sin ejecutarlo nunca en el módulo. Todo
// lo demás (BLX por registro, VFP, extender, tablas, coproc, PC como
// destino en datos, cargas no-palabra a PC, desplazamientos por registro
// en memoria) es error explícito del emisor: nunca se emite algo
// incorrecto en silencio. Política de sucesores (A24, cerrada): el
// emisor exige que todo sucesor estático de cada bloque emitido esté en
// el mapa recibido —si falta, la emisión de ESE bloque falla claro
// («bloque sucesor … no descubierto»)—; el llamador aporta el conjunto
// cerrado (p. ej. cierre acotado de sucesores en el perfil) y ningún
// salto se inventa. Memoria lineal: 1 página por defecto
// (EmitirWASM) o las páginas pedidas (EmitirWASMConPaginas, A24); los
// chequeos de rango usan memory.size en ejecución.

package recompilador

import (
	"fmt"
	"sort"

	"nucleo/cpu"
)

const (
	opBlock     = 0x02
	opElse      = 0x05
	opI32GtU    = 0x4B
	opI32Rotl   = 0x77
	opI32Rotr   = 0x78
	opI32LeU    = 0x4D
	opI32GeugeU = 0x4F
	opI32LtS    = 0x48
	opI32Mul    = 0x6C
	opMemSize   = 0x3F
	opLoad8S    = 0x29
	opLoad8U    = 0x2A
	opLoad16S   = 0x2B
	opLoad16U   = 0x2C
	opStore8    = 0x3A
	opStore16   = 0x3B
)

// Globales del módulo emitido: r0..r15 (0..15), N/Z/C/V (16..19),
// temporales de cálculo (20=b, 21=a, 22=res, 23=carryIn) e id de bloque (24).
const (
	egN       = 16
	egZ       = 17
	egC       = 18
	egV       = 19
	egTmpB    = 20
	egTmpA    = 21
	egTmpRes  = 22
	egTmpCin  = 23
	egBloque  = 24
	egEstado  = 25
	egRetBase = 26 // pila de retorno del dispatcher: 64 ids en globales 26..89
	egRetSP   = 90
	egNumGlob = 91
	egMarco   = 0 // base del marco en memoria lineal
	egCPSR    = 64
)

// MinimoBloquesEmisor no aplica; el subconjunto se valida por instrucción.
const maxBloquesEmisor = 100000

// EmitirWASM traduce los bloques IR alcanzables desde entrada a un módulo
// WebAssembly ejecutable con el ABI descrito arriba (memoria de 1
// página). Devuelve error ante cualquier bloque u operación fuera del
// subconjunto emitido.
func EmitirWASM(bloques map[ClaveBloque]*Bloque, entrada ClaveBloque) ([]byte, error) {
	return EmitirWASMConPaginas(bloques, entrada, 1)
}

// EmitirWASMConPaginas es EmitirWASM con la memoria lineal dimensionada
// a paginas de 64 KiB (paginas debe ser >0 y <=65536; como la API de
// descubrimiento, <=0 es error, nunca «sin límite»). El llamador que
// ejecuta direcciones guest reales pide las páginas de su espacio
// (A24); los chequeos de rango de los cuerpos usan memory.size, así que
// el comportamiento de frontera precisa no cambia con el tamaño.
func EmitirWASMConPaginas(bloques map[ClaveBloque]*Bloque, entrada ClaveBloque, paginas uint32) ([]byte, error) {
	if bloques == nil {
		return nil, fmt.Errorf("emisor: bloques nil")
	}
	if paginas == 0 || paginas > 65536 {
		return nil, fmt.Errorf("emisor: paginas debe estar en 1..65536 (recibido %d)", paginas)
	}
	entrada.Dir &^= 1
	if _, ok := bloques[entrada]; !ok {
		return nil, fmt.Errorf("emisor: entrada %s no descubierta", entrada)
	}
	// Se emite TODO el mapa recibido (el llamador aporta el conjunto, p.
	// ej. fusionado por tramos como el perfil): los destinos dinámicos
	// (PC en lista) no son alcanzables por sucesores estáticos. Orden
	// determinista por (Dir, Thumb); la entrada se fija en run().
	orden := make([]ClaveBloque, 0, len(bloques))
	for clave := range bloques {
		orden = append(orden, clave)
	}
	sort.Slice(orden, func(i, j int) bool {
		if orden[i].Dir != orden[j].Dir {
			return orden[i].Dir < orden[j].Dir
		}
		return !orden[i].Thumb && orden[j].Thumb
	})
	if len(orden) > maxBloquesEmisor {
		return nil, fmt.Errorf("emisor: demasiados bloques")
	}
	indice := make(map[ClaveBloque]int, len(orden))
	for i, clave := range orden {
		indice[clave] = i
	}
	// Validación completa antes de emitir nada, incluidos los enlaces
	// estáticos (destino/caída de cada bloque debe estar emitido).
	for _, clave := range orden {
		blk := bloques[clave]
		if blk == nil {
			return nil, fmt.Errorf("emisor: bloque %s nil", clave)
		}
		if err := validarEmision(blk); err != nil {
			return nil, err
		}
		for _, suc := range blk.Sucesores {
			if _, ok := bloques[suc]; !ok {
				return nil, fmt.Errorf("emisor: bloque sucesor %s no descubierto", suc)
			}
		}
	}
	em := &emisor{indice: indice, bloques: bloques, orden: orden}
	cuerpos := make([][]byte, 0, len(orden)+3)
	for _, clave := range orden {
		cuerpos = append(cuerpos, em.cuerpoBloque(bloques[clave]))
	}
	idxCargar := uint32(len(cuerpos))
	cuerpos = append(cuerpos, em.cuerpoCargar())
	idxGuardar := uint32(len(cuerpos))
	cuerpos = append(cuerpos, em.cuerpoGuardar())
	idxRun := uint32(len(cuerpos))
	cuerpos = append(cuerpos, em.cuerpoRun(uint32(indice[entrada]), idxCargar, idxGuardar))

	numFuncs := uint32(len(cuerpos))
	modulo := []byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}
	tipoPayload := uleb(1)
	tipoPayload = append(tipoPayload, 0x60, 0x00, 0x00)
	modulo = append(modulo, seccion(1, tipoPayload)...)
	funcPayload := uleb(numFuncs)
	for range cuerpos {
		funcPayload = append(funcPayload, 0x00)
	}
	modulo = append(modulo, seccion(3, funcPayload)...)
	memPayload := append(uleb(1), 0x00) // 1 memoria, límites sin máximo
	memPayload = append(memPayload, uleb(paginas)...)
	modulo = append(modulo, seccion(5, memPayload)...)
	globales := uleb(egNumGlob)
	for i := 0; i < egNumGlob; i++ {
		globales = append(globales, 0x7F, 0x01, 0x41, 0x00, 0x0B)
	}
	modulo = append(modulo, seccion(6, globales)...)
	exportes := uleb(3)
	exportes = append(exportes, nombre("memory")...)
	exportes = append(exportes, 0x02, 0x00)
	exportes = append(exportes, nombre("run")...)
	exportes = append(exportes, 0x00)
	exportes = append(exportes, uleb(idxRun)...)
	exportes = append(exportes, nombre("cargar")...)
	exportes = append(exportes, 0x00)
	exportes = append(exportes, uleb(idxCargar)...)
	modulo = append(modulo, seccion(7, exportes)...)
	codigos := uleb(numFuncs)
	for _, cuerpo := range cuerpos {
		codigos = append(codigos, uleb(uint32(len(cuerpo)))...)
		codigos = append(codigos, cuerpo...)
	}
	modulo = append(modulo, seccion(10, codigos)...)
	return modulo, nil
}

// esLdrPalabraAPC: LDR palabra (OpCPU LDR) con Rd=15, el único salto a
// PC por carga que la IR ejecuta con interworking (A10/A24). Las cargas
// no-palabra a PC son IROpNoSoportada en la IR (bloques.go) y siguen
// siendo error de emisión; STR/LDRD/STRD con Rd/Ra=15 conservan su
// guarda (A16).
func esLdrPalabraAPC(ins InstrIR) bool {
	return ins.Op == IROpLDR && ins.OpCPU == cpu.OperacionLDR && ins.Rd == 15
}

// validarEmision comprueba que el bloque solo contiene operaciones del
// subconjunto emitido y que sus terminadores son emitibles.
func validarEmision(blk *Bloque) error {
	for i, ins := range blk.Instrs {
		ultima := i == len(blk.Instrs)-1
		switch ins.Op {
		case IROpMov, IROpMovw, IROpMovt, IROpAdd, IROpSub, IROpCmp,
			IROpAnd, IROpOrr, IROpEor, IROpBic, IROpMvn, IROpRsb, IROpAdc, IROpTst:
			if ins.Rd >= 15 && ins.Op != IROpCmp && ins.Op != IROpTst {
				return fmt.Errorf("emisor: %s escribe PC en %s (fuera del subconjunto)", ins.Op, blk.Clave)
			}
			if ins.Rd >= 16 || ins.Rn >= 16 || ins.Rm >= 16 {
				return fmt.Errorf("emisor: registro fuera del banco en %s", blk.Clave)
			}
			if ins.PorRegistro {
				return fmt.Errorf("emisor: desplazamiento por registro en %s (fuera del subconjunto)", blk.Clave)
			}
		case IROpBLX:
			if ins.Tipo != cpu.OperandoInmediato {
				return fmt.Errorf("emisor: BLX por registro en %s (fuera del subconjunto)", blk.Clave)
			}
			if !ultima {
				return fmt.Errorf("emisor: BLX no terminal en %s", blk.Clave)
			}
		case IROpB, IROpCbz, IROpCbnz, IROpBL:
			if !ultima {
				return fmt.Errorf("emisor: rama no terminal en %s", blk.Clave)
			}
			if ins.Rt >= 16 {
				return fmt.Errorf("emisor: Rt fuera del banco en %s", blk.Clave)
			}
		case IROpSVC:
			if !ultima {
				return fmt.Errorf("emisor: SVC no terminal en %s", blk.Clave)
			}
		case IROpLDR, IROpSTR:
			if esLdrPalabraAPC(ins) {
				if !ultima {
					return fmt.Errorf("emisor: LDR a PC no terminal en %s", blk.Clave)
				}
			} else if ins.Rd >= 15 {
				return fmt.Errorf("emisor: carga/almacenamiento a PC en %s (fuera del subconjunto)", blk.Clave)
			}
			if (ins.OpCPU == cpu.OperacionLDRD || ins.OpCPU == cpu.OperacionSTRD) && ins.Ra >= 15 {
				// Ra=15 leería/escribiría el global PC, que el emisor no
				// fija por instrucción como hace EjecutarIR (regs.R[15]=PC):
				// emitirlo guardaría un valor distinto del intérprete.
				return fmt.Errorf("emisor: doble palabra con Ra=PC en %s (fuera del subconjunto)", blk.Clave)
			}
			if ins.Rd >= 16 || ins.Rn >= 16 || ins.Rm >= 16 || ins.Ra >= 16 {
				return fmt.Errorf("emisor: registro fuera del banco en %s", blk.Clave)
			}
			if ins.PorRegistro {
				return fmt.Errorf("emisor: desplazamiento por registro en %s (fuera del subconjunto)", blk.Clave)
			}
		case IROpLdm, IROpStm:
			if ins.Rn >= 16 {
				return fmt.Errorf("emisor: registro fuera del banco en %s", blk.Clave)
			}
		case IROpBXLR:
			if !ultima {
				return fmt.Errorf("emisor: BX LR no terminal en %s", blk.Clave)
			}
		default:
			return fmt.Errorf("emisor: operación %s (OpCPU %d) fuera del subconjunto en %s", ins.Op, ins.OpCPU, blk.Clave)
		}
	}
	switch blk.Termino {
	case TerminoCaida:
		if len(blk.Instrs) == 0 {
			return fmt.Errorf("emisor: bloque vacío en %s", blk.Clave)
		}
	case TerminoRamaDirecta:
		// La última instrucción ya se validó como rama; BL está fuera.
	case TerminoSVC:
		if len(blk.Instrs) == 0 {
			return fmt.Errorf("emisor: bloque SVC vacío en %s", blk.Clave)
		}
		if ult := blk.Instrs[len(blk.Instrs)-1]; ult.Op != IROpSVC {
			return fmt.Errorf("emisor: término SVC sin SVC terminal en %s", blk.Clave)
		}
	case TerminoIndirecto:
		if len(blk.Instrs) == 0 {
			return fmt.Errorf("emisor: terminador indirecto vacío en %s", blk.Clave)
		}
		ult := blk.Instrs[len(blk.Instrs)-1]
		// BX LR (retorno), LDM/POP con PC en lista y LDR palabra a PC
		// (A24, ambos por id dinámico) son los únicos indirectos
		// emitibles; el resto es frontera fuera.
		if ult.Op != IROpBXLR && !(ult.Op == IROpLdm && ult.RLista&(1<<15) != 0) && !esLdrPalabraAPC(ult) {
			return fmt.Errorf("emisor: terminador indirecto distinto de BX LR/LDM-PC/LDR-PC en %s (frontera fuera del subconjunto)", blk.Clave)
		}
	default:
		return fmt.Errorf("emisor: término %v fuera del subconjunto en %s", blk.Termino, blk.Clave)
	}
	return nil
}

type emisor struct {
	indice  map[ClaveBloque]int
	bloques map[ClaveBloque]*Bloque
	orden   []ClaveBloque
}

// --- cuerpo de carga/guardado del marco ---

func (em *emisor) cuerpoCargar() []byte {
	codigo := []byte{0x00}
	codigo = append(codigo, opI32Const, 0x00, opGlobalSet, egEstado)
	codigo = append(codigo, opI32Const, 0x00, opGlobalSet, egRetSP)
	// r0..r15 desde el marco.
	for r := uint32(0); r < 16; r++ {
		codigo = append(codigo, opI32Const)
		codigo = append(codigo, sleb(int32(egMarco+4*r))...)
		codigo = append(codigo, opI32Load, 0x02, 0x00, opGlobalSet, uint8(r))
	}
	// Banderas desde el CPSR del marco (bits 31..28).
	for i, g := range []uint32{egN, egZ, egC, egV} {
		desp := uint32(31 - i)
		codigo = append(codigo, opI32Const)
		codigo = append(codigo, sleb(int32(egCPSR))...)
		codigo = append(codigo, opI32Load, 0x02, 0x00, opI32Const, byte(desp), opI32ShrU)
		if i > 0 {
			codigo = append(codigo, opI32Const, 0x01, opI32And)
		}
		codigo = append(codigo, opGlobalSet, uint8(g))
	}
	return append(codigo, opEnd)
}

func (em *emisor) cuerpoGuardar() []byte {
	codigo := []byte{0x00}
	for r := uint32(0); r < 16; r++ {
		codigo = append(codigo, opI32Const)
		codigo = append(codigo, sleb(int32(egMarco+4*r))...)
		codigo = append(codigo, opGlobalGet, uint8(r), opI32Store, 0x02, 0x00)
	}
	// CPSR = (marco & 0x0FFFFFFF) | banderas.
	codigo = append(codigo, opI32Const)
	codigo = append(codigo, sleb(int32(egCPSR))...)
	codigo = append(codigo, opI32Const)
	codigo = append(codigo, sleb(int32(egCPSR))...)
	codigo = append(codigo, opI32Load, 0x02, 0x00, opI32Const)
	codigo = append(codigo, sleb(0x0FFFFFFF)...)
	codigo = append(codigo, opI32And)
	for i, g := range []uint32{egN, egZ, egC, egV} {
		codigo = append(codigo, opGlobalGet, uint8(g), opI32Const, byte(31-i), opI32Shl, opI32Or)
	}
	codigo = append(codigo, opI32Store, 0x02, 0x00)
	// Estado de frontera (0 = normal, 1 = fuera de rango) en el marco+68,
	// e id de bloque final en +72 (-1 salida normal, -2 frontera).
	codigo = append(codigo, opI32Const)
	codigo = append(codigo, sleb(68)...)
	codigo = append(codigo, opGlobalGet, egEstado, opI32Store, 0x02, 0x00)
	codigo = append(codigo, opI32Const)
	codigo = append(codigo, sleb(72)...)
	codigo = append(codigo, opGlobalGet, egBloque, opI32Store, 0x02, 0x00)
	return append(codigo, opEnd)
}

// cuerpoRun: cargar; dispatcher por id de bloque; guardar.
func (em *emisor) cuerpoRun(entryIdx, idxCargar, idxGuardar uint32) []byte {
	codigo := []byte{0x00}
	codigo = append(codigo, opCall)
	codigo = append(codigo, uleb(idxCargar)...)
	codigo = constEmisor(codigo, entryIdx)
	codigo = append(codigo, opGlobalSet, egBloque)
	codigo = append(codigo, opBlock, 0x40, opLoop, 0x40)
	// br_if $done (id < 0: -1 salida normal, -2 frontera fuera de rango)
	codigo = append(codigo, opGlobalGet, egBloque, opI32Const, 0x00, opI32LtS, opBrIf, 0x01)
	// Cadena if/else sobre el id (el bloque 0 es la entrada).
	orden := make([]ClaveBloque, len(em.indice))
	for clave, i := range em.indice {
		orden[i] = clave
	}
	var emitirCadena func(i int)
	emitirCadena = func(i int) {
		codigo = append(codigo, opGlobalGet, egBloque, opI32Const)
		codigo = append(codigo, sleb(int32(i))...)
		codigo = append(codigo, opI32Eq, opIf, 0x40, opCall)
		codigo = append(codigo, uleb(uint32(i))...)
		if i+1 < len(orden) {
			codigo = append(codigo, opElse)
			emitirCadena(i + 1)
		}
		codigo = append(codigo, opEnd)
	}
	if len(orden) > 0 {
		emitirCadena(0)
	}
	codigo = append(codigo, opBr, 0x00, opEnd, opEnd, opCall)
	codigo = append(codigo, uleb(idxGuardar)...)
	return append(codigo, opEnd)
}

// --- emisión de bloques ---

func (em *emisor) cuerpoBloque(blk *Bloque) []byte {
	codigo := []byte{0x00}
	n := len(blk.Instrs)
	for i, ins := range blk.Instrs {
		ultima := i == n-1
		codigo = em.emitirInstr(codigo, blk, ins, ultima)
	}
	if blk.Termino == TerminoCaida {
		codigo = em.emitirSetBloque(codigo, blk.Sucesores[0])
	}
	return append(codigo, opEnd)
}

func (em *emisor) emitirSetBloque(codigo []byte, clave ClaveBloque) []byte {
	codigo = append(codigo, opI32Const)
	codigo = append(codigo, sleb(int32(em.indice[clave]))...)
	return append(codigo, opGlobalSet, egBloque)
}

func (em *emisor) emitirInstr(codigo []byte, blk *Bloque, ins InstrIR, ultima bool) []byte {
	// Ramas y salida: gestionan el id de bloque.
	switch ins.Op {
	case IROpLdm, IROpStm:
		if ins.Cond != 0xE {
			codigo = em.emitirCondicion(codigo, ins.Cond, true)
			codigo = append(codigo, opIf, 0x40)
			codigo = em.emitirPila(codigo, ins)
			return append(codigo, opEnd)
		}
		return em.emitirPila(codigo, ins)
	case IROpSVC:
		// A24: frontera de estado ANTES del SVC, nunca ejecutarlo: PC
		// global = PC de la instrucción (como parar(FronteraSVC) en la IR),
		// estado=1, id=-2 y retorno. Con condición falsa la IR cae al
		// sucesor (caída del bloque svc); sin sucesor, misma frontera
		// sin-bloque de la IR (PC = inicio del bloque).
		fronteraSVC := func(c []byte, pc uint32) []byte {
			c = constEmisor(c, pc)
			c = append(c, opGlobalSet, 15)
			c = append(c, opI32Const, 0x01, opGlobalSet, egEstado)
			c = append(c, opI32Const, 0x7E, opGlobalSet, egBloque)
			return append(c, opReturn)
		}
		if ins.Cond == 0xE {
			return fronteraSVC(codigo, ins.PC)
		}
		codigo = em.emitirCondicion(codigo, ins.Cond, true)
		codigo = append(codigo, opIf, 0x40)
		codigo = fronteraSVC(codigo, ins.PC)
		codigo = append(codigo, opElse)
		if len(blk.Sucesores) > 0 {
			codigo = em.emitirSetBloque(codigo, blk.Sucesores[0])
		} else {
			codigo = fronteraSVC(codigo, (ins.PC+ins.Tamano)&^1)
		}
		return append(codigo, opEnd)
	case IROpLDR, IROpSTR:
		if ins.Cond != 0xE {
			codigo = em.emitirCondicion(codigo, ins.Cond, true)
			codigo = append(codigo, opIf, 0x40)
			codigo = em.emitirMemoria(codigo, ins)
			if esLdrPalabraAPC(ins) {
				// Condición falsa: la carga no manda y el bloque es
				// terminador indirecto sin sucesor estático; misma
				// frontera sin-bloque que la IR (PC = PC siguiente del
				// bloque, proximoPC), en vez de re-despachar este bloque.
				codigo = append(codigo, opElse)
				codigo = constEmisor(codigo, (ins.PC+ins.Tamano)&^1)
				codigo = append(codigo, opGlobalSet, 15)
				codigo = append(codigo, opI32Const, 0x01, opGlobalSet, egEstado)
				codigo = append(codigo, opI32Const, 0x7E, opGlobalSet, egBloque, opReturn)
			}
			return append(codigo, opEnd)
		}
		return em.emitirMemoria(codigo, ins)
	case IROpBL:
		// Enlace como EjecutarIR: LR = PC+Tamano (|1 en Thumb con 2ª mitad),
		// apila el id de la caída y salta al destino en el dispatcher.
		destino := destinoDe(ins)
		caida := ClaveBloque{Dir: (ins.PC + ins.Tamano) &^ 1, Thumb: ins.Thumb}
		lrValor := ins.PC + ins.Tamano
		if ins.Thumb && ins.SegundoHalfword {
			lrValor |= 1
		}
		emisionTomada := func(c []byte) []byte {
			// Desborde ANTES de cualquier mutación de la llamada (LR
			// incluido): con SP>=64 la frontera para sin ejecutarla, como
			// en EjecutarIR los accesos fuera de rango.
			c = append(c, opGlobalGet, egRetSP)
			c = constEmisor(c, 64)
			c = append(c, opI32GeU, opIf, 0x40)
			c = append(c, opI32Const, 0x01, opGlobalSet, egEstado)
			c = append(c, opI32Const, 0x7E, opGlobalSet, egBloque)
			c = append(c, opReturn, opEnd)
			c = constEmisor(c, lrValor)
			c = append(c, opGlobalSet, 14)
			c = em.emitirPushRet(c, em.indice[caida])
			return em.emitirSetBloque(c, destino)
		}
		if ins.Cond == 0xE {
			return emisionTomada(codigo)
		}
		codigo = em.emitirCondicion(codigo, ins.Cond, true)
		codigo = append(codigo, opIf, 0x40)
		codigo = emisionTomada(codigo)
		codigo = append(codigo, opElse)
		codigo = em.emitirSetBloque(codigo, caida)
		return append(codigo, opEnd)
	case IROpBLX:
		// Como EjecutarIR: LR = PC+Tamano con bit 0 solo si DestinoARM
		// (Thumb→ARM vuelve a Thumb); misma pila y mismo chequeo de
		// desborde ANTES de fijar LR que en BL.
		destino := destinoDe(ins)
		caida := ClaveBloque{Dir: (ins.PC + ins.Tamano) &^ 1, Thumb: ins.Thumb}
		lrValor := ins.PC + ins.Tamano
		if ins.DestinoARM {
			lrValor |= 1
		}
		emisionTomada := func(c []byte) []byte {
			c = append(c, opGlobalGet, egRetSP)
			c = constEmisor(c, 64)
			c = append(c, opI32GeU, opIf, 0x40)
			c = append(c, opI32Const, 0x01, opGlobalSet, egEstado)
			c = append(c, opI32Const, 0x7E, opGlobalSet, egBloque)
			c = append(c, opReturn, opEnd)
			c = constEmisor(c, lrValor)
			c = append(c, opGlobalSet, 14)
			c = em.emitirPushRet(c, em.indice[caida])
			return em.emitirSetBloque(c, destino)
		}
		if ins.Cond == 0xE {
			return emisionTomada(codigo)
		}
		codigo = em.emitirCondicion(codigo, ins.Cond, true)
		codigo = append(codigo, opIf, 0x40)
		codigo = emisionTomada(codigo)
		codigo = append(codigo, opElse)
		codigo = em.emitirSetBloque(codigo, caida)
		return append(codigo, opEnd)
	case IROpBXLR:
		return em.emitirPopRet(codigo)
	case IROpB:
		destino := destinoDe(ins)
		caida := ClaveBloque{Dir: (ins.PC + ins.Tamano) &^ 1, Thumb: ins.Thumb}
		return em.emitirSaltoCondicional(codigo, ins, destino, caida)
	case IROpCbz, IROpCbnz:
		destino := destinoDe(ins)
		caida := ClaveBloque{Dir: (ins.PC + ins.Tamano) &^ 1, Thumb: ins.Thumb}
		codigo = em.emitirCondicion(codigo, ins.Cond, true)
		codigo = append(codigo, opIf, 0x40)
		// test del registro (Rt=15 lee el PC de la instrucción)
		if ins.Rt == 15 {
			codigo = append(codigo, opI32Const)
			codigo = append(codigo, sleb(int32(ins.PC))...)
		} else {
			codigo = append(codigo, opGlobalGet, ins.Rt)
		}
		if ins.Op == IROpCbz {
			codigo = append(codigo, opI32Eqz)
		}
		codigo = append(codigo, opIf, 0x40)
		codigo = em.emitirSetBloque(codigo, destino)
		codigo = append(codigo, opElse)
		codigo = em.emitirSetBloque(codigo, caida)
		codigo = append(codigo, opEnd, opElse)
		codigo = em.emitirSetBloque(codigo, caida)
		codigo = append(codigo, opEnd)
		return codigo
	}
	// Datos: envueltos en if si la condición (ARM o de IT) no es AL.
	condicional := ins.Cond != 0xE
	if condicional {
		codigo = em.emitirCondicion(codigo, ins.Cond, true)
		codigo = append(codigo, opIf, 0x40)
	}
	codigo = em.emitirDatos(codigo, ins)
	if condicional {
		codigo = append(codigo, opEnd)
	}
	return codigo
}

// emitirPushRet apila el id de retorno en el nivel actual de la pila de
// retornos (globales); si la profundidad llega a 64, frontera precisa
// (estado=1, id=-2) y retorno de la función del bloque.
func (em *emisor) emitirPushRet(codigo []byte, idxRetorno int) []byte {
	var rec func(c []byte, i int) []byte
	rec = func(c []byte, i int) []byte {
		if i >= 64 {
			c = append(c, opI32Const, 0x01, opGlobalSet, egEstado)
			c = append(c, opI32Const, 0x7E, opGlobalSet, egBloque)
			return append(c, opReturn)
		}
		c = append(c, opGlobalGet, egRetSP, opI32Const, byte(i), opI32Eq, opIf, 0x40)
		c = constEmisor(c, uint32(idxRetorno))
		c = append(c, opGlobalSet, uint8(egRetBase+i))
		c = constEmisor(c, uint32(i+1))
		// Sin return: tras la cadena la ejecución continúa en el setBloque
		// del llamador (el return solo va en la rama de desborde).
		c = append(c, opGlobalSet, egRetSP, opElse)
		c = rec(c, i+1)
		return append(c, opEnd)
	}
	return rec(codigo, 0)
}

// emitirPopRet desapila el id de retorno a egBloque; sin nivel (salida de
// nivel superior) deja id=-1, como el BX LR de nivel cero de EjecutarIR.
func (em *emisor) emitirPopRet(codigo []byte) []byte {
	codigo = append(codigo, opGlobalGet, egRetSP, opI32Eqz, opIf, 0x40)
	codigo = append(codigo, opI32Const, 0x7F, opGlobalSet, egBloque, opElse)
	codigo = append(codigo, opGlobalGet, egRetSP, opI32Const, 0x01, opI32Sub, opGlobalSet, egRetSP)
	var rec func(c []byte, i int) []byte
	rec = func(c []byte, i int) []byte {
		if i >= 64 {
			return append(c, opI32Const, 0x7F, opGlobalSet, egBloque)
		}
		c = append(c, opGlobalGet, egRetSP, opI32Const, byte(i), opI32Eq, opIf, 0x40)
		c = append(c, opGlobalGet, uint8(egRetBase+i), opGlobalSet, egBloque, opElse)
		c = rec(c, i+1)
		return append(c, opEnd)
	}
	codigo = rec(codigo, 0)
	return append(codigo, opEnd)
}

// emitirSaltoCondicional emite id = destino si se cumple Cond, si no caída.
func (em *emisor) emitirSaltoCondicional(codigo []byte, ins InstrIR, destino, caida ClaveBloque) []byte {
	if ins.Cond == 0xE {
		return em.emitirSetBloque(codigo, destino)
	}
	codigo = em.emitirCondicion(codigo, ins.Cond, true)
	codigo = append(codigo, opIf, 0x40)
	codigo = em.emitirSetBloque(codigo, destino)
	codigo = append(codigo, opElse)
	codigo = em.emitirSetBloque(codigo, caida)
	return append(codigo, opEnd)
}

// emitirCondicion deja 1/0 en la pila según el código de condición.
func (em *emisor) emitirCondicion(codigo []byte, cond uint8, _ bool) []byte {
	get := func(x uint32) {
		codigo = append(codigo, opGlobalGet, uint8(x))
	}
	switch cond {
	case 0x0:
		get(egZ)
	case 0x1:
		get(egZ)
		codigo = append(codigo, opI32Eqz)
	case 0x2:
		get(egC)
	case 0x3:
		get(egC)
		codigo = append(codigo, opI32Eqz)
	case 0x4:
		get(egN)
	case 0x5:
		get(egN)
		codigo = append(codigo, opI32Eqz)
	case 0x6:
		get(egV)
	case 0x7:
		get(egV)
		codigo = append(codigo, opI32Eqz)
	case 0x8:
		get(egC)
		get(egZ)
		codigo = append(codigo, opI32Eqz, opI32And)
	case 0x9:
		get(egC)
		codigo = append(codigo, opI32Eqz)
		get(egZ)
		codigo = append(codigo, opI32Or)
	case 0xA:
		get(egN)
		get(egV)
		codigo = append(codigo, opI32Eq)
	case 0xB:
		get(egN)
		get(egV)
		codigo = append(codigo, opI32Ne)
	case 0xC:
		get(egZ)
		codigo = append(codigo, opI32Eqz)
		get(egN)
		get(egV)
		codigo = append(codigo, opI32Eq, opI32And)
	case 0xD:
		get(egZ)
		get(egN)
		get(egV)
		codigo = append(codigo, opI32Ne, opI32Or)
	default:
		codigo = append(codigo, opI32Const, 0x01)
	}
	return codigo
}

func pcOperandoEmisor(ins InstrIR) uint32 {
	if ins.Thumb {
		return (ins.PC + 4) &^ 1
	}
	return ins.PC + 8
}

// leerRegEmisor: registro como operando (15 = PC del operando).
func leerRegEmisor(codigo []byte, ins InstrIR, r uint8) []byte {
	if r == 15 {
		codigo = append(codigo, opI32Const)
		return append(codigo, sleb(int32(pcOperandoEmisor(ins)))...)
	}
	return append(codigo, opGlobalGet, r)
}

func constEmisor(codigo []byte, v uint32) []byte {
	codigo = append(codigo, opI32Const)
	return append(codigo, sleb(int32(v))...)
}

// baseOperando2 emite el valor base del multiplicador (sin desplazar).
func baseOperando2(codigo []byte, ins InstrIR) []byte {
	if ins.Tipo == cpu.OperandoInmediato {
		return constEmisor(codigo, ins.Inmediato)
	}
	return leerRegEmisor(codigo, ins, ins.Rm)
}

// valorOperando2 emite el segundo operando ya desplazado.
func valorOperando2(codigo []byte, ins InstrIR) []byte {
	if ins.Tipo == cpu.OperandoRegistroDesplazado {
		// Casos saturantes en tiempo de emisión (sin emitir la base).
		if ins.Turno == cpu.DesplazamientoLSL && ins.Inmediato > 31 {
			return constEmisor(codigo, 0)
		}
		if ins.Turno == cpu.DesplazamientoLSR && (ins.Inmediato == 0 || ins.Inmediato >= 32) {
			return constEmisor(codigo, 0)
		}
	}
	codigo = baseOperando2(codigo, ins)
	if ins.Tipo != cpu.OperandoRegistroDesplazado {
		return codigo
	}
	n := ins.Inmediato
	switch ins.Turno {
	case cpu.DesplazamientoLSL:
		if n == 0 {
			return codigo
		}
		return append(codigo, opI32Const, byte(n), opI32Shl)
	case cpu.DesplazamientoLSR:
		return append(codigo, opI32Const, byte(n), opI32ShrU)
	case cpu.DesplazamientoASR:
		m := n
		if m == 0 {
			m = 32
		}
		if m > 31 {
			m = 31
		}
		return append(codigo, opI32Const, byte(m), opI32ShrS)
	default: // ROR / RRX
		if n == 0 {
			// (C<<31)|(base>>1)
			out := []byte{}
			out = append(out, opGlobalGet, egC, opI32Const, 31, opI32Shl)
			out = append(out, codigo...)
			out = append(out, opI32Const, 1, opI32ShrU, opI32Or)
			return out
		}
		rot := n % 32
		if rot == 0 {
			return codigo
		}
		return append(codigo, opI32Const, byte(rot), opI32Rotr)
	}
}

// carryOperando2 emite el carry que sale del desplazador (espejo de desplazarIR).
func carryOperando2(codigo []byte, ins InstrIR) []byte {
	if ins.Tipo == cpu.OperandoInmediato {
		if ins.Rotacion != 0 {
			return constEmisor(codigo, ins.Inmediato>>31)
		}
		return append(codigo, opGlobalGet, egC)
	}
	codigo = baseOperando2(codigo, ins)
	if ins.Tipo != cpu.OperandoRegistroDesplazado {
		_ = codigo
		return []byte{opGlobalGet, egC}
	}
	n := ins.Inmediato
	switch ins.Turno {
	case cpu.DesplazamientoLSL:
		if n == 0 {
			return []byte{opGlobalGet, egC}
		}
		if n > 31 {
			return constEmisor(nil, 0)
		}
		return append(codigo, opI32Const, byte(32-n), opI32ShrU, opI32Const, 0x01, opI32And)
	case cpu.DesplazamientoLSR:
		m := n
		if m == 0 {
			m = 32
		}
		if m >= 32 {
			return append(codigo, opI32Const, 31, opI32ShrU, opI32Const, 0x01, opI32And)
		}
		return append(codigo, opI32Const, byte(m-1), opI32ShrU, opI32Const, 0x01, opI32And)
	case cpu.DesplazamientoASR:
		m := n
		if m == 0 {
			m = 32
		}
		if m >= 32 {
			return append(codigo, opI32Const, 31, opI32ShrU, opI32Const, 0x01, opI32And)
		}
		return append(codigo, opI32Const, byte(m-1), opI32ShrU, opI32Const, 0x01, opI32And)
	default:
		if n == 0 {
			return append(codigo, opI32Const, 0x01, opI32And)
		}
		rot := n % 32
		if rot == 0 {
			return append(codigo, opI32Const, 31, opI32ShrU, opI32Const, 0x01, opI32And)
		}
		return append(codigo, opI32Const, byte(rot-1), opI32ShrU, opI32Const, 0x01, opI32And)
	}
}

// emitirPila emite un LDM/STM/PUSH/POP con la semántica de ejecutarBloqueIR:
// direcciones por modo (Decrementar fuerza DB), chequeo de rango de todo el
// bloque antes de tocar nada (frontera estado=1/id=-2 sin efectos), writeback
// anticipado si la base está en la lista y posterior si no. PC en lista:
// en LDM/POP el valor cargado se resuelve en ejecución al id del bloque
// coincidente (dir+modo); sin coincidencia, frontera estado=1/id=-2.
func (em *emisor) emitirPila(codigo []byte, ins InstrIR) []byte {
	contar := 0
	for r := 0; r < 16; r++ {
		if ins.RLista&(1<<uint(r)) != 0 {
			contar++
		}
	}
	modo := ins.ModoBloque
	if ins.Decrementar {
		modo = 0b10
	}
	// base -> tmpA (Rn=15 es el PC de la instrucción, como en el intérprete)
	if ins.Rn == 15 {
		codigo = constEmisor(codigo, ins.PC)
	} else {
		codigo = append(codigo, opGlobalGet, ins.Rn)
	}
	codigo = append(codigo, opGlobalSet, egTmpA)
	// inicio -> tmpB ; destinoBase -> tmpRes
	getA := func(c []byte) []byte { return append(c, opGlobalGet, egTmpA) }
	switch modo {
	case 0b11: // IB
		codigo = getA(codigo)
		codigo = append(codigo, opI32Const, 0x04, opI32Add, opGlobalSet, egTmpB)
		codigo = getA(codigo)
		codigo = constEmisor(codigo, uint32(contar*4))
		codigo = append(codigo, opI32Add, opGlobalSet, egTmpRes)
	case 0b00: // DA
		codigo = getA(codigo)
		codigo = constEmisor(codigo, uint32((contar-1)*4))
		codigo = append(codigo, opI32Sub, opGlobalSet, egTmpB)
		codigo = getA(codigo)
		codigo = constEmisor(codigo, uint32(contar*4))
		codigo = append(codigo, opI32Sub, opGlobalSet, egTmpRes)
	case 0b10: // DB
		codigo = getA(codigo)
		codigo = constEmisor(codigo, uint32(contar*4))
		codigo = append(codigo, opI32Sub, opGlobalSet, egTmpB)
		codigo = append(codigo, opGlobalGet, egTmpB, opGlobalSet, egTmpRes)
	default: // IA
		codigo = append(codigo, opGlobalGet, egTmpA, opGlobalSet, egTmpB)
		codigo = getA(codigo)
		codigo = constEmisor(codigo, uint32(contar*4))
		codigo = append(codigo, opI32Add, opGlobalSet, egTmpRes)
	}
	// Chequeo de rango completo antes de cualquier efecto.
	codigo = append(codigo, opMemSize, 0x00, opI32Const)
	codigo = append(codigo, sleb(65536)...)
	codigo = append(codigo, opI32Mul, opGlobalSet, egTmpCin)
	codigo = append(codigo, opGlobalGet, egTmpB, opGlobalGet, egTmpCin)
	codigo = constEmisor(codigo, uint32(contar*4))
	codigo = append(codigo, opI32Sub, opI32GtU, opIf, 0x40)
	codigo = append(codigo, opI32Const, 0x01, opGlobalSet, egEstado)
	codigo = append(codigo, opI32Const, 0x7E, opGlobalSet, egBloque)
	codigo = append(codigo, opReturn, opEnd)
	// Writeback anticipado si la base está en la lista.
	if ins.EscribirBase && ins.RLista&(1<<uint(ins.Rn)) != 0 {
		codigo = append(codigo, opGlobalGet, egTmpRes, opGlobalSet, ins.Rn)
	}
	// Cursor en tmpCin: reutilizado como dirección corriente.
	codigo = append(codigo, opGlobalGet, egTmpB, opGlobalSet, egTmpCin)
	for r := 0; r < 16; r++ {
		if ins.RLista&(1<<uint(r)) == 0 {
			continue
		}
		if ins.Op == IROpLdm {
			if r == 15 {
				// PC cargado: a tmpB (tmpRes guarda destinoBase hasta el
				// writeback); la resolución dinámica va tras el bucle.
				codigo = append(codigo, opGlobalGet, egTmpCin, opI32Load, 0x02, 0x00, opGlobalSet, egTmpB)
			} else {
				codigo = append(codigo, opGlobalGet, egTmpCin, opI32Load, 0x02, 0x00, opGlobalSet, uint8(r))
			}
		} else {
			codigo = append(codigo, opGlobalGet, egTmpCin)
			if r == 15 {
				// STM almacena el PC de la instrucción (como el intérprete).
				codigo = constEmisor(codigo, ins.PC)
			} else {
				codigo = append(codigo, opGlobalGet, uint8(r))
			}
			codigo = append(codigo, opI32Store, 0x02, 0x00)
		}
		codigo = append(codigo, opGlobalGet, egTmpCin, opI32Const, 0x04, opI32Add, opGlobalSet, egTmpCin)
	}
	if ins.EscribirBase && ins.RLista&(1<<uint(ins.Rn)) == 0 {
		codigo = append(codigo, opGlobalGet, egTmpRes, opGlobalSet, ins.Rn)
	}
	if ins.Op == IROpLdm && ins.RLista&(1<<15) != 0 {
		codigo = em.emitirResolucionPCDinamica(codigo)
	}
	return codigo
}

// emitirResolucionPCDinamica resuelve el valor en egTmpB (PC cargado) al
// id de un bloque emitido: bit 0 = Thumb, resto enmascarado = Dir; cadena
// de igualdad contra cada clave de em.orden. Sin coincidencia deja la
// frontera precisa (estado=1, id=-2) y retorna de la función del bloque
// sin ejecutar nada más. Destruye egTmpB/egTmpCin. Compartida por
// LDM-PC (A20) y LDR-palabra-a-PC (A24).
func (em *emisor) emitirResolucionPCDinamica(codigo []byte) []byte {
	codigo = append(codigo, opGlobalGet, egTmpB, opI32Const, 0x01, opI32And, opGlobalSet, egTmpCin)
	codigo = append(codigo, opGlobalGet, egTmpB, opI32Const)
	codigo = append(codigo, sleb(-2)...)
	codigo = append(codigo, opI32And, opGlobalSet, egTmpB)
	var rec func(c []byte, i int) []byte
	rec = func(c []byte, i int) []byte {
		if i >= len(em.orden) {
			c = append(c, opI32Const, 0x01, opGlobalSet, egEstado)
			c = append(c, opI32Const, 0x7E, opGlobalSet, egBloque)
			return append(c, opReturn)
		}
		clave := em.orden[i]
		c = append(c, opGlobalGet, egTmpB)
		c = constEmisor(c, clave.Dir)
		c = append(c, opI32Eq, opGlobalGet, egTmpCin)
		thumbVal := uint32(0)
		if clave.Thumb {
			thumbVal = 1
		}
		c = constEmisor(c, thumbVal)
		c = append(c, opI32Eq, opI32And, opIf, 0x40)
		c = em.emitirSetBloque(c, clave)
		c = append(c, opElse)
		c = rec(c, i+1)
		return append(c, opEnd)
	}
	return rec(codigo, 0)
}

// emitirMemoria emite un LDR/STR simple con chequeo de rango en ejecución:
// si la dirección efectiva sale de la memoria lineal, deja estado=1 e
// id=-2 y retorna de la función del bloque SIN tocar nada más de esta
// instrucción (frontera precisa, como EjecutarIR). Direccionamiento igual
// que ejecutarMemoriaIR (base, offset inmediato o por registro con
// desplazamiento inmediato, post-indexado y writeback posterior).
func (em *emisor) emitirMemoria(codigo []byte, ins InstrIR) []byte {
	ancho := ins.Ancho
	if ins.OpCPU == cpu.OperacionLDRD || ins.OpCPU == cpu.OperacionSTRD {
		ancho = 8
	} else if ancho == 0 {
		ancho = 4
	}
	// base -> tmpA (literal Thumb alineado si Rn=15 sin offset por registro)
	codigo = leerRegEmisor(codigo, ins, ins.Rn)
	if ins.Thumb && ins.Rn == 15 && !ins.OffsetRegistro {
		codigo = append(codigo, opI32Const)
		codigo = append(codigo, sleb(-4)...)
		codigo = append(codigo, opI32And)
	}
	codigo = append(codigo, opGlobalSet, egTmpA)
	// desplazamiento -> tmpB
	if ins.OffsetRegistro {
		// Valor de Rm directo (Rm=15 es el PC de la instrucción, como en
		// el intérprete), desplazado solo si ocupa 4 bytes.
		if ins.Rm == 15 {
			codigo = constEmisor(codigo, ins.PC)
		} else {
			codigo = append(codigo, opGlobalGet, ins.Rm)
		}
		if ins.Tamano == 4 {
			switch ins.Turno {
			case cpu.DesplazamientoLSL:
				if ins.Inmediato != 0 {
					codigo = append(codigo, opI32Const, byte(ins.Inmediato), opI32Shl)
				}
			case cpu.DesplazamientoLSR:
				m := ins.Inmediato
				if m == 0 {
					m = 32
				}
				if m < 32 {
					codigo = append(codigo, opI32Const, byte(m), opI32ShrU)
				}
			case cpu.DesplazamientoASR:
				m := ins.Inmediato
				if m == 0 {
					m = 32
				}
				if m > 31 {
					m = 31
				}
				codigo = append(codigo, opI32Const, byte(m), opI32ShrS)
			default:
				rot := ins.Inmediato % 32
				if rot != 0 {
					codigo = append(codigo, opI32Const, byte(rot), opI32Rotr)
				}
			}
		}
		codigo = constEmisor(codigo, uint32(ins.Desplazamiento))
		codigo = append(codigo, opI32Mul, opGlobalSet, egTmpB)
	} else {
		codigo = constEmisor(codigo, uint32(ins.Desplazamiento))
		codigo = append(codigo, opGlobalSet, egTmpB)
	}
	// dirección efectiva -> tmpRes
	if ins.PostIndexado {
		codigo = append(codigo, opGlobalGet, egTmpA)
	} else {
		codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpB, opI32Add)
	}
	codigo = append(codigo, opGlobalSet, egTmpRes)
	// Chequeo: dir >u (memSize - ancho) -> frontera (estado=1, id=-2, return)
	codigo = append(codigo, opMemSize, 0x00, opI32Const)
	codigo = append(codigo, sleb(65536)...)
	codigo = append(codigo, opI32Mul, opGlobalSet, egTmpCin)
	codigo = append(codigo, opGlobalGet, egTmpRes, opGlobalGet, egTmpCin)
	codigo = constEmisor(codigo, uint32(ancho))
	codigo = append(codigo, opI32Sub, opI32GtU, opIf, 0x40)
	codigo = append(codigo, opI32Const, 0x01, opGlobalSet, egEstado)
	codigo = append(codigo, opI32Const, 0x7E, opGlobalSet, egBloque) // -2
	codigo = append(codigo, opReturn, opEnd)
	// Acceso
	if ins.OpCPU == cpu.OperacionLDRD {
		codigo = append(codigo, opGlobalGet, egTmpRes, opI32Load, 0x02, 0x00, opGlobalSet, ins.Rd)
		codigo = append(codigo, opGlobalGet, egTmpRes, opI32Const, 0x04, opI32Add, opI32Load, 0x02, 0x00, opGlobalSet, ins.Ra)
	} else if ins.OpCPU == cpu.OperacionSTRD {
		codigo = append(codigo, opGlobalGet, egTmpRes, opGlobalGet, ins.Rd, opI32Store, 0x02, 0x00)
		codigo = append(codigo, opGlobalGet, egTmpRes, opI32Const, 0x04, opI32Add, opGlobalGet, ins.Ra, opI32Store, 0x02, 0x00)
	} else if ins.Op == IROpLDR {
		codigo = append(codigo, opGlobalGet, egTmpRes)
		var op byte
		switch ancho {
		case 1:
			if ins.ConSigno {
				op = opLoad8S
			} else {
				op = opLoad8U
			}
		case 2:
			if ins.ConSigno {
				op = opLoad16S
			} else {
				op = opLoad16U
			}
		default:
			op = opI32Load
		}
		codigo = append(codigo, op, 0x00, 0x00, opGlobalSet, ins.Rd)
	} else {
		codigo = append(codigo, opGlobalGet, egTmpRes, opGlobalGet, ins.Rd)
		var op byte
		switch ancho {
		case 1:
			op = opStore8
		case 2:
			op = opStore16
		default:
			op = opI32Store
		}
		codigo = append(codigo, op, 0x00, 0x00)
	}
	// Writeback posterior (salvo Rn=15), como ejecutarMemoriaIR.
	if ins.EscribirBase && ins.Rn != 15 {
		codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpB, opI32Add, opGlobalSet, ins.Rn)
	}
	if esLdrPalabraAPC(ins) {
		// A24: el valor cargado manda. Como ejecutarMemoriaIR, el global
		// PC queda enmascarado (sin bit 0) y el salto resuelve por id
		// dinámico contra los bloques emitidos; desconocido = frontera
		// estado=1/id=-2 (dentro del helper) sin ejecutar a ciegas.
		// egTmpB ya no se necesita tras el writeback.
		codigo = append(codigo, opGlobalGet, 15, opGlobalSet, egTmpB)
		codigo = append(codigo, opGlobalGet, egTmpB, opI32Const)
		codigo = append(codigo, sleb(-2)...)
		codigo = append(codigo, opI32And, opGlobalSet, 15)
		codigo = em.emitirResolucionPCDinamica(codigo)
		codigo = append(codigo, opReturn)
	}
	return codigo
}

// emitirDatos emite una operación sin rama (la condición ya la envuelve el llamador).
func (em *emisor) emitirDatos(codigo []byte, ins InstrIR) []byte {
	guardarNZ := func(codigo []byte) []byte {
		codigo = append(codigo, opGlobalGet, egTmpRes, opI32Eqz, opGlobalSet, egZ)
		codigo = append(codigo, opGlobalGet, egTmpRes, opI32Const, 31, opI32ShrU, opGlobalSet, egN)
		return codigo
	}
	switch ins.Op {
	case IROpMovw:
		codigo = constEmisor(codigo, ins.Inmediato)
		return append(codigo, opGlobalSet, ins.Rd)
	case IROpMovt:
		codigo = append(codigo, opGlobalGet, ins.Rd)
		codigo = constEmisor(codigo, 0xFFFF)
		codigo = append(codigo, opI32And)
		codigo = constEmisor(codigo, ins.Inmediato<<16)
		codigo = append(codigo, opI32Or, opGlobalSet, ins.Rd)
		return codigo
	case IROpMov, IROpMvn, IROpAnd, IROpOrr, IROpEor, IROpBic:
		// carry -> tmpCin (antes de escribir destino) si hay banderas.
		if ins.ActualizarFlags {
			codigo = carryOperando2(codigo, ins)
			codigo = append(codigo, opGlobalSet, egTmpCin)
		}
		switch ins.Op {
		case IROpMov:
			codigo = valorOperando2(codigo, ins)
		case IROpMvn:
			// NOT no existe en WASM: ~x = x ^ -1 (el antiguo opI32Not
			// 0x67 es i32.clz y producía clz(x); cazado en A24).
			codigo = valorOperando2(codigo, ins)
			codigo = append(codigo, opI32Const, 0x7F, opI32Xor)
		default:
			codigo = leerRegEmisor(codigo, ins, ins.Rn)
			codigo = valorOperando2(codigo, ins)
			switch ins.Op {
			case IROpAnd:
				codigo = append(codigo, opI32And)
			case IROpOrr:
				codigo = append(codigo, opI32Or)
			case IROpEor:
				codigo = append(codigo, opI32Xor)
			case IROpBic:
				// Rn & ~op2 vía xor con -1 (sin i32.not en WASM).
				codigo = append(codigo, opI32Const, 0x7F, opI32Xor, opI32And)
			}
		}
		codigo = append(codigo, opGlobalSet, egTmpRes)
		if ins.ActualizarFlags {
			codigo = guardarNZ(codigo)
			codigo = append(codigo, opGlobalGet, egTmpCin, opGlobalSet, egC)
		}
		codigo = append(codigo, opGlobalGet, egTmpRes, opGlobalSet, ins.Rd)
		return codigo
	case IROpAdd, IROpAdc, IROpSub, IROpRsb:
		// a -> tmpA, b -> tmpB, res -> tmpRes
		cinAntes := ins.Op == IROpAdc
		if cinAntes {
			codigo = append(codigo, opGlobalGet, egC, opGlobalSet, egTmpCin)
		}
		codigo = leerRegEmisor(codigo, ins, ins.Rn)
		if (ins.Op == IROpAdd || ins.Op == IROpAdc) && ins.Rn == 15 && ins.Tipo == cpu.OperandoInmediato {
			// ADR: la base se alinea a palabra (como el intérprete).
			codigo = append(codigo, opI32Const)
			codigo = append(codigo, sleb(-4)...)
			codigo = append(codigo, opI32And)
		}
		codigo = append(codigo, opGlobalSet, egTmpA)
		codigo = valorOperando2(codigo, ins)
		codigo = append(codigo, opGlobalSet, egTmpB)
		if ins.Op == IROpRsb {
			// res = b - a (minuendo = segundo operando)
			codigo = append(codigo, opGlobalGet, egTmpB, opGlobalGet, egTmpA, opI32Sub)
		} else {
			codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpB)
			switch ins.Op {
			case IROpAdd:
				codigo = append(codigo, opI32Add)
			case IROpAdc:
				codigo = append(codigo, opI32Add, opGlobalGet, egTmpCin, opI32Add)
			case IROpSub:
				codigo = append(codigo, opI32Sub)
			}
		}
		codigo = append(codigo, opGlobalSet, egTmpRes)
		if ins.ActualizarFlags {
			codigo = guardarNZ(codigo)
			switch ins.Op {
			case IROpAdd:
				// C = res < a
				codigo = append(codigo, opGlobalGet, egTmpRes, opGlobalGet, egTmpA, opI32LtU, opGlobalSet, egC)
				// V = ((a^res)&(b^res))>>31
				codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpRes, opI32Xor, opGlobalGet, egTmpB, opGlobalGet, egTmpRes, opI32Xor, opI32And, opI32Const, 31, opI32ShrU, opGlobalSet, egV)
			case IROpAdc:
				// C = (res<a) | (cin & (res==a))
				codigo = append(codigo, opGlobalGet, egTmpRes, opGlobalGet, egTmpA, opI32LtU)
				codigo = append(codigo, opGlobalGet, egTmpCin, opGlobalGet, egTmpRes, opGlobalGet, egTmpA, opI32Eq, opI32And, opI32Or, opGlobalSet, egC)
				codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpRes, opI32Xor, opGlobalGet, egTmpB, opGlobalGet, egTmpRes, opI32Xor, opI32And, opI32Const, 31, opI32ShrU, opGlobalSet, egV)
			case IROpSub:
				// C = a>=b ; V = ((a^b)&(a^res))>>31
				codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpB, opI32GeU, opGlobalSet, egC)
				codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpB, opI32Xor, opGlobalGet, egTmpA, opGlobalGet, egTmpRes, opI32Xor, opI32And, opI32Const, 31, opI32ShrU, opGlobalSet, egV)
			case IROpRsb:
				// C = b>=a ; V = ((b^a)&(b^res))>>31
				codigo = append(codigo, opGlobalGet, egTmpB, opGlobalGet, egTmpA, opI32GeU, opGlobalSet, egC)
				codigo = append(codigo, opGlobalGet, egTmpB, opGlobalGet, egTmpA, opI32Xor, opGlobalGet, egTmpB, opGlobalGet, egTmpRes, opI32Xor, opI32And, opI32Const, 31, opI32ShrU, opGlobalSet, egV)
			}
		}
		codigo = append(codigo, opGlobalGet, egTmpRes, opGlobalSet, ins.Rd)
		return codigo
	case IROpCmp, IROpTst:
		codigo = leerRegEmisor(codigo, ins, ins.Rn)
		codigo = append(codigo, opGlobalSet, egTmpA)
		if ins.Op == IROpTst && ins.ActualizarFlags {
			codigo = carryOperando2(codigo, ins)
			codigo = append(codigo, opGlobalSet, egTmpCin)
		}
		codigo = valorOperando2(codigo, ins)
		codigo = append(codigo, opGlobalSet, egTmpB)
		codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpB)
		if ins.Op == IROpCmp {
			codigo = append(codigo, opI32Sub)
		} else {
			codigo = append(codigo, opI32And)
		}
		codigo = append(codigo, opGlobalSet, egTmpRes)
		if ins.ActualizarFlags {
			codigo = guardarNZ(codigo)
			if ins.Op == IROpCmp {
				codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpB, opI32GeU, opGlobalSet, egC)
				codigo = append(codigo, opGlobalGet, egTmpA, opGlobalGet, egTmpB, opI32Xor, opGlobalGet, egTmpA, opGlobalGet, egTmpRes, opI32Xor, opI32And, opI32Const, 31, opI32ShrU, opGlobalSet, egV)
			} else {
				codigo = append(codigo, opGlobalGet, egTmpCin, opGlobalSet, egC)
			}
		}
		return codigo
	}
	return codigo
}
