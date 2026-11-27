// Comando nucleo ejecuta una demo propia con el intérprete ARMv7 del proyecto
// e imprime una traza verificable de registros, banderas y eventos. Es el puente
// entre loader, core y cpu; todavía no intervienen el navegador ni el WASM.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"nucleo/core"
	"nucleo/cpu"
	"nucleo/loader"
)

const (
	rutaPorDefecto   = "testdata/demo_minima.json"
	tamanoPorDefecto = 0x10000 // 64 KiB: cubre los segmentos de las demos propias
)

func main() {
	if err := ejecutar(); err != nil {
		fmt.Fprintf(os.Stderr, "nucleo: %v\n", err)
		os.Exit(1)
	}
}

func ejecutar() error {
	maxPasos := flag.Int("pasos", 64, "número máximo de instrucciones a intentar")
	tamanoMemoria := flag.Uint("memoria", tamanoPorDefecto, "tamaño de la memoria plana en bytes")
	modoThumb := flag.Bool("thumb", false, "ejecutar el código como Thumb de 16 bits")
	detenerTrampa := flag.Bool("detener-trampa", true, "detener limpiamente en la primera instrucción no implementada")
	flag.Parse()

	if flag.NArg() > 1 {
		return fmt.Errorf("se espera a lo sumo una ruta de demo; las opciones van antes de la ruta (se recibieron %d: %v)", flag.NArg(), flag.Args())
	}
	ruta := rutaPorDefecto
	if flag.NArg() == 1 {
		ruta = flag.Arg(0)
	}

	datos, err := os.ReadFile(ruta)
	if err != nil {
		return fmt.Errorf("leer demo %q: %w", ruta, err)
	}

	cargador := &loader.Cargador{}
	imagen, err := cargador.Cargar(datos)
	if err != nil {
		return fmt.Errorf("cargar demo %q: %w", ruta, err)
	}

	diag := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(uint32(*tamanoMemoria), diag)
	if err := cargador.Aplicar(imagen, memoria, diag); err != nil {
		return fmt.Errorf("aplicar imagen a memoria: %w", err)
	}

	registros := &core.Registros{}
	registros.R[15] = imagen.Entrada
	interpretador := cpu.NuevoInterpretador(registros, memoria, diag)
	interpretador.Thumb = *modoThumb

	fmt.Printf("demo: %s\n", ruta)
	fmt.Printf("entrada: 0x%08X\n", imagen.Entrada)
	fmt.Printf("memoria: %d bytes\n", memoria.Tamano())
	fmt.Printf("modo: %s\n", modo(*modoThumb))
	fmt.Println("simbolos:")
	imprimirSimbolos(imagen.Simbolos)
	fmt.Printf("segmentos: %d\n", len(imagen.Segmentos))

	pasos, ejecutados, causaParada := trazar(interpretador, registros, *maxPasos, diag, *detenerTrampa)

	fmt.Println("resumen:")
	fmt.Printf("  pasos=%d ejecutados=%d omitidos=%d\n", pasos, ejecutados, pasos-ejecutados)
	fmt.Printf("  pc_final=0x%08X cpsr_final=0x%08X %s\n", registros.R[15], registros.CPSR, banderas(registros.CPSR))
	fmt.Printf("  parada=%s\n", causaParada)
	imprimirEventos(diag.Eventos())
	fmt.Println("memoria_post:")
	imprimirVolcadoMemoria(memoria, imagen)
	return nil
}

// trazar ejecuta hasta maxPasos instrucciones. Cada intento se imprime antes de
// saber su resultado, de modo que la traza muestra la dirección capturada y el
// estado de los registros previo al paso. Los errores se convierten en eventos
// explícitos: nunca se cuenta como ejecutado un paso que no lo fue. Con
// detenerTrampa, la primera instrucción no implementada detiene la traza con
// causa "trampa" en vez de inventar ejecución posterior.
func trazar(interpretador *cpu.Interpretador, registros *core.Registros, maxPasos int, diag *core.RegistroEventos, detenerTrampa bool) (int, int, string) {
	if maxPasos < 0 {
		maxPasos = 0
	}
	pasos := 0
	ejecutados := 0
	causa := "limite-de-pasos"
	for paso := 1; paso <= maxPasos; paso++ {
		pc := registros.R[15]
		err := interpretador.Paso()
		pasos++
		estado := "ok"
		if err != nil {
			estado = "error:" + err.Error()
			diag.Evento("nucleo", fmt.Sprintf("paso %d en 0x%08X devolvió %v (pc final 0x%08X)", paso, pc, err, registros.R[15]))
		} else {
			ejecutados++
		}
		fmt.Printf("paso=%03d pc=0x%08X %s cpsr=0x%08X %s %s\n",
			paso, pc, formatearRegistros(registros), registros.CPSR, banderas(registros.CPSR), estado)

		if errors.Is(err, cpu.ErrNoImplementado) {
			if detenerTrampa {
				causa = "trampa"
				fmt.Printf("  aviso: instrucción no implementada en 0x%08X; detenido limpiamente (el paso NO se contó como ejecutado)\n", pc)
				break
			}
			fmt.Printf("  aviso: instrucción no implementada en 0x%08X; registrada y continúa\n", pc)
			continue
		}
		if err != nil {
			causa = fmt.Sprintf("error-en-paso-%d", paso)
			fmt.Printf("  aviso: se detiene tras %v en 0x%08X; el paso NO se contó como ejecutado\n", err, pc)
			break
		}
	}
	return pasos, ejecutados, causa
}

func formatearRegistros(registros *core.Registros) string {
	partes := make([]string, 0, 16)
	for i := 0; i < 15; i++ { // R15 es el PC y ya se imprime aparte
		partes = append(partes, fmt.Sprintf("R%d=%08X", i, registros.R[i]))
	}
	return strings.Join(partes, " ")
}

func banderas(cpsr uint32) string {
	bandera := []struct {
		nombre string
		bit    uint32
	}{
		{"N", cpu.FlagN},
		{"Z", cpu.FlagZ},
		{"C", cpu.FlagC},
		{"V", cpu.FlagV},
	}
	var b strings.Builder
	for _, f := range bandera {
		if cpsr&f.bit != 0 {
			b.WriteString(f.nombre)
		} else {
			b.WriteString(strings.ToLower(f.nombre))
		}
	}
	return b.String()
}

func imprimirSimbolos(simbolos map[string]uint32) {
	nombres := make([]string, 0, len(simbolos))
	for nombre := range simbolos {
		nombres = append(nombres, nombre)
	}
	sort.Strings(nombres)
	for _, nombre := range nombres {
		fmt.Printf("  %s=0x%08X\n", nombre, simbolos[nombre])
	}
}

// simbolosVolcado enumera las palabras de datos que deben mostrarse tras la
// ejecución. La dirección se resuelve contra la tabla de símbolos de la demo;
// la dirección fija es la de demo_v1.json y sirve de respaldo.
var simbolosVolcado = []struct {
	nombre string
	dir    uint32
}{
	{"umbral", 0x00A4},
	{"area_resultados", 0x00A8},
	{"resultado", 0x00B0},
}

// imprimirVolcadoMemoria muestra el estado real de la memoria después de la
// traza: primero los símbolos de datos y luego los segmentos distintos del que
// contiene el punto de entrada. Todas las lecturas pasan por core.Memoria32,
// de modo que el efecto de una STR queda observable sin tocar el intérprete.
func imprimirVolcadoMemoria(memoria core.Memoria32, imagen *loader.Imagen) {
	for _, simbolo := range simbolosVolcado {
		dir := simbolo.dir
		if resuelta, ok := imagen.Simbolos[simbolo.nombre]; ok {
			dir = resuelta
		}
		fmt.Printf("  %s: dir=0x%08X le32=0x%08X bytes=[%02X %02X %02X %02X]\n",
			simbolo.nombre, dir, memoria.Leer32(dir),
			memoria.Leer8(dir), memoria.Leer8(dir+1), memoria.Leer8(dir+2), memoria.Leer8(dir+3))
	}

	direcciones := make([]uint32, 0, len(imagen.Segmentos))
	for dir, datos := range imagen.Segmentos {
		if len(datos) == 0 || (dir <= imagen.Entrada && imagen.Entrada < dir+uint32(len(datos))) {
			continue
		}
		direcciones = append(direcciones, dir)
	}
	sort.Slice(direcciones, func(i, j int) bool { return direcciones[i] < direcciones[j] })
	for _, dir := range direcciones {
		datos := imagen.Segmentos[dir]
		fmt.Printf("  zona_datos: dir=0x%08X bytes=%d\n", dir, len(datos))
		for desplazamiento := uint32(0); desplazamiento < uint32(len(datos)); desplazamiento += 4 {
			restante := uint32(len(datos)) - desplazamiento
			fmt.Printf("    0x%08X:", dir+desplazamiento)
			for i := uint32(0); i < 4 && i < restante; i++ {
				fmt.Printf(" %02X", memoria.Leer8(dir+desplazamiento+i))
			}
			if restante >= 4 {
				fmt.Printf(" le32=0x%08X", memoria.Leer32(dir+desplazamiento))
			}
			fmt.Println()
		}
	}
}

func imprimirEventos(eventos []core.Evento) {
	fmt.Printf("eventos: %d\n", len(eventos))
	for i, evento := range eventos {
		fmt.Printf("  [%03d] %s: %s\n", i, evento.Categoria, evento.Mensaje)
	}
}

func modo(thumb bool) string {
	if thumb {
		return "thumb16"
	}
	return "a32"
}
