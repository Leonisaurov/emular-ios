// isauditoria compara la desensamblación propia con la de capstone sobre las
// instrucciones realmente ejecutadas por el IPA. Señala instrucciones que no
// decodificamos y mnemónicos que interpretamos distinto.
//
// Entrada (stdin), una por línea:
//
//	PC <pc> <palabra> <thumb> <texto capstone>
//
// Uso: go run ./cmd/isauditoria < pcs-capstone.txt
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"nucleo/cpu"
)

var condiciones = []string{
	"eq", "ne", "cs", "hs", "cc", "lo", "mi", "pl", "vs", "vc",
	"hi", "ls", "ge", "lt", "gt", "le",
}

// mnemotecnico devuelve el mnemónico normalizado (minúsculas, sin .w/.n).
func mnemotecnico(texto string) string {
	campos := strings.Fields(texto)
	if len(campos) == 0 {
		return "?"
	}
	m := strings.ToLower(campos[0])
	// El sufijo de ancho puede ir antes de la condición (b.wcc): se quita en
	// cualquier posición.
	m = strings.ReplaceAll(m, ".w", "")
	m = strings.ReplaceAll(m, ".n", "")
	// Alias de condición equivalentes.
	m = strings.TrimSuffix(m, "lo") + sufijo(m, "lo", "cc")
	m = strings.TrimSuffix(m, "hs") + sufijo(m, "hs", "cs")
	return m
}

// equivalentes tolera los sufijos de condición de capstone.
func equivalentes(nuestra, suya string) bool {
	if nuestra == suya {
		return true
	}
	for _, cond := range condiciones {
		if suya == nuestra+cond {
			return true
		}
	}
	return false
}

// sufijo devuelve el alias de condición cuando el mnemónico lo lleva.
func sufijo(m, de, a string) string {
	if strings.HasSuffix(m, de) {
		return a[len(a)-len(de):]
	}
	return ""
}

// claseCapstone reduce el mnemónico de capstone a una familia comparable.
func claseCapstone(m string) string {
	if strings.HasPrefix(m, "v") {
		return "vfp"
	}
	switch m {
	case "mrc", "mcr", "cdp", "ldc", "stc", "ldcl", "stcl", "mcrr", "mrrc":
		return "coproc"
	case "adr": // alias de add con base pc
		return "add"
	}
	// lsl/lsr/asr/ror son mov con desplazamiento.
	for _, base := range []string{"lsl", "lsr", "asr", "ror"} {
		if strings.HasPrefix(m, base) {
			if strings.HasSuffix(m, "s") {
				return "movs"
			}
			return "mov"
		}
	}
	return m
}

// claseNuestra devuelve la familia que reconoce nuestro decodificador; para
// VFP y coprocesador no depende del texto del desensamblador.
func claseNuestra(palabra uint32, thumb bool) string {
	d := (&cpu.Decodificador{Thumb: thumb}).Decodificar(palabra)
	if !d.Valida {
		return "no-implementado"
	}
	switch d.Operacion {
	case cpu.OperacionVFP:
		return "vfp"
	case cpu.OperacionCoproc:
		return "coproc"
	}
	return mnemotecnico(cpu.Desensamblar(palabra, thumb))
}

func main() {
	doble := flag.Bool("doble", false, "activar VLDR/VSTR de precisión doble (IOS_VFP_DOUBLE=1)")
	flag.Parse()
	if *doble {
		cpu.ActivarVFPDoble()
	}
	type grupo struct {
		nuestra, suya string
	}
	cuenta := map[grupo]int{}
	ejemplo := map[grupo]string{}
	total, faltan, difieren, laxos := 0, 0, 0, 0
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		campos := strings.SplitN(sc.Text(), " ", 6)
		if len(campos) < 5 || campos[0] != "PC" {
			continue
		}
		var pc uint32
		var palabra uint32
		var thumb int
		if _, err := fmt.Sscanf(campos[1], "0x%X", &pc); err != nil {
			continue
		}
		if _, err := fmt.Sscanf(campos[2], "0x%X", &palabra); err != nil {
			continue
		}
		if _, err := fmt.Sscanf(campos[3], "%d", &thumb); err != nil {
			continue
		}
		capstone := mnemotecnico(strings.Join(campos[4:], " "))
		nuestra := claseNuestra(palabra, thumb == 1)
		suya := claseCapstone(capstone)
		total++
		switch {
		case capstone == "?" && nuestra != "no-implementado":
			laxos++
			g := grupo{nuestra, "?"}
			cuenta[g]++
			ejemplo[g] = fmt.Sprintf("pc=0x%X palabra=0x%08X %s", pc, palabra, strings.Join(campos[4:], " "))
		case nuestra == "no-implementado":
			faltan++
			g := grupo{"no-implementado", capstone}
			cuenta[g]++
			ejemplo[g] = fmt.Sprintf("pc=0x%X palabra=0x%08X %s", pc, palabra, strings.Join(campos[4:], " "))
		case !equivalentes(nuestra, suya):
			difieren++
			g := grupo{nuestra, suya}
			cuenta[g]++
			ejemplo[g] = fmt.Sprintf("pc=0x%X palabra=0x%08X %s", pc, palabra, strings.Join(campos[4:], " "))
		}
	}
	fmt.Printf("total=%d faltan=%d difieren=%d laxos=%d\n", total, faltan, difieren, laxos)
	grupos := make([]grupo, 0, len(cuenta))
	for g := range cuenta {
		grupos = append(grupos, g)
	}
	sort.Slice(grupos, func(a, b int) bool {
		if cuenta[grupos[a]] != cuenta[grupos[b]] {
			return cuenta[grupos[a]] > cuenta[grupos[b]]
		}
		return grupos[a].nuestra < grupos[b].nuestra
	})
	for k, g := range grupos {
		if k >= 60 {
			fmt.Printf("... %d grupos más\n", len(grupos)-k)
			break
		}
		fmt.Printf("  %5d  nuestra=%-18s capstone=%-18s %s\n",
			cuenta[g], g.nuestra, g.suya, ejemplo[g])
	}
}
