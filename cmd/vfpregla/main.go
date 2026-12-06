// vfpregla indica qué reglas del decodificador VFP casan con una palabra.
// Es una herramienta de diagnóstico: lee el código fuente del decodificador,
// extrae las condiciones (simples y compuestas) y las evalúa contra la palabra
// dada, en el mismo orden en que se prueban.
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

var (
	atomos = []*regexp.Regexp{
		// (palabra>>S)&M == V   /  != V
		regexp.MustCompile(`\(\s*palabra\s*>>\s*(\d+)\s*\)\s*&\s*(0x[0-9A-Fa-f]+)\s*(==|!=)\s*(0x[0-9A-Fa-f]+)`),
		// palabra&M == V  /  != V
		regexp.MustCompile(`palabra\s*&\s*(0x[0-9A-Fa-f]+)\s*(==|!=)\s*(0x[0-9A-Fa-f]+)`),
		// palabra != 0
		regexp.MustCompile(`palabra\s*(==|!=)\s*(\d+)`),
	}
	nombreFunc = regexp.MustCompile(`^func (\w+)`)
)

// evaluar sustituye cada átomo reconocido por true/false y resuelve la
// expresión booleana resultante (&& y ||; la coma de `case A, B:` es ||).
func evaluar(expr string, w uint32) (bool, bool) {
	expr = strings.TrimSpace(expr)
	expr = strings.TrimRight(expr, ":{ ")
	expr = strings.TrimSpace(expr)
	encontrado := false
	for _, re := range atomos {
		expr = re.ReplaceAllStringFunc(expr, func(t string) string {
			c := re.FindStringSubmatch(t)
			encontrado = true
			switch re {
			case atomos[0]:
				desp, _ := strconv.Atoi(c[1])
				msk, _ := strconv.ParseUint(strings.TrimPrefix(c[2], "0x"), 16, 32)
				val, _ := strconv.ParseUint(strings.TrimPrefix(c[4], "0x"), 16, 32)
				u := uint32((w >> uint(desp)) & uint32(msk))
				if (c[3] == "==" && u == uint32(val)) || (c[3] == "!=" && u != uint32(val)) {
					return "true"
				}
				return "false"
			case atomos[1]:
				msk, _ := strconv.ParseUint(strings.TrimPrefix(c[1], "0x"), 16, 32)
				val, _ := strconv.ParseUint(strings.TrimPrefix(c[3], "0x"), 16, 32)
				u := w & uint32(msk)
				if (c[2] == "==" && u == uint32(val)) || (c[2] == "!=" && u != uint32(val)) {
					return "true"
				}
				return "false"
			default:
				val, _ := strconv.ParseUint(c[2], 10, 32)
				if (c[1] == "==" && w == uint32(val)) || (c[1] == "!=" && w != uint32(val)) {
					return "true"
				}
				return "false"
			}
		})
	}
	resto := strings.NewReplacer("true", "", "false", "").Replace(expr)
	if !encontrado || strings.ContainsAny(resto, "abcdefghijklmnopqrstuvwxyz") {
		return false, false
	}
	// && tiene prioridad sobre || (y sobre la coma de los case).
	orPartes := strings.FieldsFunc(expr, func(r rune) bool { return r == ',' })
	orPartes = append(orPartes[:0:0], orPartes...)
	for _, p := range orPartes {
		for _, sub := range strings.Split(p, "||") {
			ok := true
			for _, and := range strings.Split(sub, "&&") {
				if strings.TrimSpace(and) == "false" {
					ok = false
				}
			}
			if ok {
				return true, true
			}
		}
	}
	return false, true
}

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
	funcion := ""
	encontradas := 0
	for n, linea := range strings.Split(string(datos), "\n") {
		if m := nombreFunc.FindStringSubmatch(linea); m != nil {
			funcion = m[1]
		}
		texto := strings.TrimSpace(linea)
		if strings.HasPrefix(texto, "if ") {
			texto = strings.TrimPrefix(texto, "if ")
		} else if strings.HasPrefix(texto, "case ") {
			texto = strings.TrimPrefix(texto, "case ")
		} else if strings.HasPrefix(texto, "else if ") {
			texto = strings.TrimPrefix(texto, "else if ")
		} else {
			continue
		}
		if casa, evaluable := evaluar(texto, w); evaluable && casa {
			encontradas++
			fmt.Printf("LÍNEA %d [%s] %s\n", n+1, funcion, strings.TrimSpace(linea))
		}
	}
	if encontradas == 0 {
		fmt.Println("ninguna condición casa (respaldo de coprocesador o regla no evaluable)")
	}
}
