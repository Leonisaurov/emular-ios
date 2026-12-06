// vfpauditoria compara un listado de palabras (generado con capstone) con el
// decodificador propio: lista las palabras concretas que capstone reconoce
// como VFP/NEON y nuestro decodificador ejecuta como coprocesador genérico,
// o todas con -todo.
//
// Formato de entrada, una por línea: "<palabra-hex> <arm|thumb> <texto capstone>"
//
// Uso: go run ./cmd/vfpauditoria -f vfp_words.txt [-filtro vhadd] [-todo]
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"nucleo/cpu"
)

func main() {
	ruta := flag.String("f", "", "fichero de palabras (word modo texto)")
	filtro := flag.String("filtro", "", "subcadena que debe aparecer en el texto de capstone")
	todo := flag.Bool("todo", false, "listar todas las palabras, no sólo las que caen en coprocesador")
	doble := flag.Bool("doble", false, "activar VLDR/VSTR de precisión doble (IOS_VFP_DOUBLE=1)")
	flag.Parse()
	if *doble {
		cpu.ActivarVFPDoble()
	}
	if *ruta == "" {
		fmt.Fprintln(os.Stderr, "uso: vfpauditoria -f vfp_words.txt [-filtro vhadd] [-todo]")
		os.Exit(2)
	}
	f, err := os.Open(*ruta)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		campos := strings.Fields(sc.Text())
		if len(campos) < 3 {
			continue
		}
		texto := strings.Join(campos[2:], " ")
		if *filtro != "" && !strings.Contains(texto, *filtro) {
			continue
		}
		w64, err := strconv.ParseUint(campos[0], 16, 32)
		if err != nil {
			continue
		}
		// En ARM el listado guarda las medias palabras intercambiadas y hay
		// que invertirlas. En Thumb el orden no es consistente entre líneas
		// (vldr solo casa de una forma y vadd de la otra), así que se prueba
		// el otro orden antes de dar la palabra por no modelada.
		w := uint32(w64)
		esThumb := campos[1] == "thumb"
		decodificar := func(x uint32) cpu.Instruccion {
			return (&cpu.Decodificador{Thumb: esThumb}).Decodificar(x)
		}
		var dec cpu.Instruccion
		if esThumb {
			dec = decodificar(w)
			if dec.Operacion == cpu.OperacionCoproc {
				if alt := decodificar((w >> 16) | (w << 16)); alt.Operacion != cpu.OperacionCoproc {
					dec = alt
				}
			}
		} else {
			dec = decodificar((w >> 16) | (w << 16))
		}
		if !*todo && dec.Operacion != cpu.OperacionCoproc {
			continue
		}
		n++
		fmt.Printf("%08X %-5s %-34s op=%d valida=%v rd=%d rn=%d rm=%d\n",
			w64, campos[1], texto, dec.Operacion, dec.Valida, dec.Rd, dec.Rn, dec.Rm)
	}
	fmt.Printf("total=%d\n", n)
}
