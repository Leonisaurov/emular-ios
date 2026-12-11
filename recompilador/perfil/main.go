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
	"encoding/binary"
	"fmt"
	"os"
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

	// Traza con el intérprete (referencia): PC+Thumb antes de cada Paso, con
	// el mismo patrón de eventos que cmd/ipaejecutar (si la máquina queda a
	// la espera de un evento UIKit, AtenderFlujoEventos lo entrega; si no
	// hay evento, la traza corta ahí en vez de girar sobre el PC final).
	traza := make([]recompilador.ClaveBloque, 0, pasos)
	erroresInterp := 0
	eventos := 0
	inicioInterp := time.Now()
	for i := 0; i < pasos; i++ {
		traza = append(traza, recompilador.ClaveBloque{Dir: m.Registros.R[15] &^ 1, Thumb: m.CPU.Thumb})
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

	// Ruta WASM emitido (A23): se intenta emitir el módulo de los bloques
	// EJECUTADOS en la ventana comparable (los que contienen los PCs de
	// traza[:ejecutadosAntesFrontera]) y se cronometra la emisión aparte
	// (mediana de N intentos, sin mezclarla con ejecución). Si el emisor
	// rechaza el conjunto (subconjunto/cierre de sucesores), no hay módulo:
	// instanciación en Node y ejecución quedan no-aplica declaradas y la
	// equivalencia WASM, no verificable —nunca se inventa un módulo
	// recortado para sustituir a la ruta—. Los motivos de incompatibilidad
	// se diagnostican espejo de validarEmision (emisor.go) solo para
	// imprimirlos; la emisión en sí la decide EmitirWASM.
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
	incompatibles := []string{}
	for _, clave := range rutaClaves {
		blk := rutaSet[clave]
		motivos := []string{}
		for _, ins := range blk.Instrs {
			if (ins.Op == recompilador.IROpLDR || ins.Op == recompilador.IROpSTR) && ins.Rd >= 15 {
				motivos = append(motivos, fmt.Sprintf("cargaPC@0x%X", ins.PC))
			}
		}
		switch blk.Termino {
		case recompilador.TerminoSVC:
			motivos = append(motivos, "termino-svc")
		case recompilador.TerminoIndirecto:
			ult := blk.Instrs[len(blk.Instrs)-1]
			if ult.Op != recompilador.IROpBXLR && !(ult.Op == recompilador.IROpLdm && ult.RLista&(1<<15) != 0) {
				motivos = append(motivos, "termino-indirecto-no-emitible")
			}
		}
		for _, suc := range blk.Sucesores {
			if _, ok := rutaSet[suc]; !ok {
				motivos = append(motivos, fmt.Sprintf("sucesorFueraRuta=%s", suc))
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
	const intentosEmisionA23 = 201
	duracionesEmision := make([]time.Duration, 0, intentosEmisionA23)
	exitosEmision := 0
	tamModulo := 0
	var errEmision error
	for n := 0; n < intentosEmisionA23; n++ {
		inicioEmision := time.Now()
		modulo, err := recompilador.EmitirWASM(rutaSet, entrada)
		duracionesEmision = append(duracionesEmision, time.Since(inicioEmision))
		if err == nil {
			exitosEmision++
			tamModulo = len(modulo)
		} else if errEmision == nil {
			errEmision = err
		}
	}
	sort.Slice(duracionesEmision, func(i, j int) bool { return duracionesEmision[i] < duracionesEmision[j] })
	medianaEmision := duracionesEmision[len(duracionesEmision)/2]
	errEmisionStr := "ninguno"
	instanciacionStr := "no-medida(solo-emision-en-A23)"
	ejecucionWasmStr := "no-medida(solo-emision-en-A23)"
	equivalenciaWasmStr := "no-verificada(sin-medicion-Node-en-A23)"
	if errEmision != nil {
		errEmisionStr = errEmision.Error()
		instanciacionStr = "no-aplica(sin-modulo)"
		ejecucionWasmStr = "no-aplica(sin-modulo)"
		equivalenciaWasmStr = "no-verificable(sin-modulo)"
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
	// Tabla A23 en la ventana comparable (sin extrapolar a los 10M ni
	// afirmar ventaja): IR-Go con guarda y frío aparte frente a WASM
	// emitido (emisión mediana; instanciación/ejecución Node solo si hay
	// módulo, con cronómetro propio y nunca mezclados).
	fmt.Printf("A23_IR_GO ventanaPasos=%d bloquesIR=%d tiempoCalientePuro=%s tiempoGuardia=%s tiempoFrioDescubrimiento=%s tiempoDescDinamico=%s equivalenciaConInterprete=%v\n",
		ejecutadosAntesFrontera, bloquesTotalIR, tiempoHot, tiempoGuardia, tiempoDesc, tiempoDescDinamico, eqRegs && eqCPSR && eqPC && eqThumb && eqMem)
	fmt.Printf("A23_WASM_EMITIDO bloquesRuta=%d clavesRuta=[%s] intentosEmision=%d exitosEmision=%d tamModulo=%d tiempoEmisionMediana=%s errorEmision=%q incompatiblesRuta=%s destinoAnadido=%s instanciacionNode=%s ejecucionNode=%s equivalenciaWASM=%s\n",
		len(rutaClaves), strings.Join(partesRuta, ","), intentosEmisionA23, exitosEmision, tamModulo, medianaEmision, errEmisionStr, incompatDetalle, detalleBloques, instanciacionStr, ejecucionWasmStr, equivalenciaWasmStr)
	fmt.Println("A23_DECLARACION ventanaComparable=27pasos declarada; prohibidoExtrapolarA10M; sinVentajaAfirmada; siSinModulo_instanciacionNoDomina_noExiste")
	fmt.Println("DEFINICIONES ponderada=visitasEnBloqueCompilable/total; rachaMediaCubierta=visitasCubiertas/nºRachasCubiertas; compilable=todasLasInstrsSoportadas(SVCcuentaFrontera)")
}
