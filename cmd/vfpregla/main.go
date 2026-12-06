// vfpregla indica qué reglas del decodificador VFP casan con una palabra.
// Es una herramienta de diagnóstico: lee el código fuente del decodificador,
// extrae las condiciones de la forma `palabra&MÁSCARA == PATRÓN` y las evalúa
// contra la palabra dada, en el mismo orden en que se prueban.
//
// Uso: go run ./cmd/vfpregla -w 0xF2402D06 [-src cpu/vfp.go]
package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

func main() {
	palabra := flag.String("w", "", "palabra de instrucción en hex (p. ej. 0xF2402D06)")
	ruta := flag.String("src", "cpu/vfp.go", "ruta al fuente del decodificador")
	flag.Parse()
	if *palabra == "" {
		fmt.Fprintln(os.Stderr, "uso: vfpregla -w 0xXXXXXXXX [-src cpu/vfp.go]")
		os.Exit(2)
	}
	w64, err := strconv.ParseUint(strings.TrimPrefix(*palabra, "0x"), 16, 32)
	if err != nil {
		fmt.Fprintln(os.Stderr, "palabra:", err)
		os.Exit(2)
	}
	w := uint32(w64)
	datos, err := os.ReadFile(*ruta)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	condicion := regexp.MustCompile(`palabra&(0x[0-9A-Fa-f]+)\s*==\s*(0x[0-9A-Fa-f]+)`)
	funcion := ""
	encontradas := 0
	for n, linea := range strings.Split(string(datos), "\n") {
		if m := regexp.MustCompile(`^func (\w+\([^)]*\)|\w+)`).FindStringSubmatch(linea); m != nil {
			funcion = m[1]
			if k := strings.Index(funcion, "("); k > 0 {
				funcion = funcion[:k]
			}
		}
		for _, c := range condicion.FindAllStringSubmatch(linea, -1) {
			msk, _ := strconv.ParseUint(strings.TrimPrefix(c[1], "0x"), 16, 32)
			pat, _ := strconv.ParseUint(strings.TrimPrefix(c[2], "0x"), 16, 32)
			if w&uint32(msk) == uint32(pat) {
				encontradas++
				fmt.Printf("LÍNEA %d [%s] %s\n", n+1, funcion, strings.TrimSpace(linea))
			}
		}
	}
	if encontradas == 0 {
		fmt.Println("ninguna condición simple casa (puede ser una regla compuesta o el respaldo de coprocesador)")
	}
}
