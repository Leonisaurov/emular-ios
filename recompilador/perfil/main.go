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
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"nucleo/core"
	"nucleo/loader"
	"nucleo/maquina"
	"nucleo/recompilador"
)

func salirErr(formato string, args ...any) {
	fmt.Fprintf(os.Stderr, formato+"\n", args...)
	os.Exit(1)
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

	m := maquina.Nueva(tamano)
	if err := m.Cargar(datos); err != nil {
		salirErr("cargar en máquina: %v", err)
	}
	m.CargarRecursos(info.Contenidos)
	// Cebado idéntico al arnés (cmd/ipaejecutar:879): hasta 24 pasos antes
	// de reiniciar; el estado HLE que registran persiste tras el reinicio y
	// es lo que permite a la traza larga seguir entregando eventos.
	for i := 0; i < 24; i++ {
		if err := m.Paso(); err != nil || m.Instantanea().Terminada {
			break
		}
	}
	if err := m.Reiniciar(); err != nil {
		salirErr("reiniciar: %v", err)
	}
	if strings.Contains(info.Info["UIDeviceFamily"], "2") {
		m.HLE.ConfigurarPantalla(768, 1024) // iPad, como ipaejecutar
	}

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

	// Ejecución IR caliente: mismo estado inicial y mismo presupuesto de
	// pasos que la traza; se detiene en la primera frontera (o al agotar).
	regsHot := regsIniciales
	inicioHot := time.Now()
	fr := recompilador.EjecutarIR(&regsHot, memHot, bloques, entrada, len(traza))
	tiempoHot := time.Since(inicioHot)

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
	if len(bloques) > 0 {
		porBloque = tiempoDesc / time.Duration(len(bloques))
	}
	fmt.Printf("PERFIL_A2 pasosTraza=%d erroresInterp=%d eventosEntregados=%d pcsUnicas=%d entrada=%s pasosMaquina=%d pcFinal=0x%X eventosBucle=%d\n",
		total, erroresInterp, eventos, len(ordenUnicas), entrada, m.Pasos, m.Registros.R[15], m.HLE.EventosBucle)
	fmt.Printf("COBERTURA ponderada=%.2f%% visitasCubiertas=%d unicasCubiertas=%d rachaMediaCubierta=%.3f rachas=%d rachaMaxCubierta=%d\n",
		pctCubierto, visitasCubiertas, unicasCubiertas, rachaMedia, rachas, rachaMax)
	fmt.Printf("BLOQUES totales=%d compilables=%d instrucciones=%d soportadas=%d nosoportadas=%d servicios=%d\n",
		len(bloques), compilables, resumen.Instrucciones, resumen.Soportadas, resumen.NoSoportadas, resumen.Servicios)
	fmt.Printf("FALLBACKS visitas=%d unicas=%d erroresDescubrimiento=%d llamadasDescubrimientoExtra=%d\n",
		total-visitasCubiertas, len(ordenUnicas)-unicasCubiertas, erroresDesc, llamadasExtra)
	fmt.Printf("TIEMPO frioDescubrimiento=%s frioPorBloque=%s calienteInterpTraza=%s calienteEjecucionIR=%s pasosIR=%d bloquesIR=%d fronteraIR=%s\n",
		tiempoDesc, porBloque, tiempoInterp, tiempoHot, fr.Instrucciones, fr.Bloques, fr.Motivo)
	fmt.Println("DEFINICIONES ponderada=visitasEnBloqueCompilable/total; rachaMediaCubierta=visitasCubiertas/nºRachasCubiertas; compilable=todasLasInstrsSoportadas(SVCcuentaFrontera)")
}
