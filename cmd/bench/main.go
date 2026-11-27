// bench mide el coste del intérprete para la demo HUD. Es la evidencia
// preliminar exigida por D5 antes de plantear recompilación a WASM.
// Uso: go run ./cmd/bench [repeticiones]
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"nucleo/maquina"
)

func main() {
	repeticiones := 200
	if len(os.Args) > 1 {
		if n, err := strconv.Atoi(os.Args[1]); err == nil && n > 0 {
			repeticiones = n
		}
	}
	datos, err := os.ReadFile("web/demos/hud.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}

	// Calentamiento para evitar el coste de la primera carga.
	caliente := maquina.Nueva(0x10000)
	if err := caliente.Cargar(datos); err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
	_ = caliente.Ejecutar(100)

	inicio := time.Now()
	pasos := 0
	for i := 0; i < repeticiones; i++ {
		m := maquina.Nueva(0x10000)
		if err := m.Cargar(datos); err != nil {
			fmt.Fprintln(os.Stderr, "bench:", err)
			os.Exit(1)
		}
		if err := m.Ejecutar(100); err != nil {
			fmt.Fprintln(os.Stderr, "bench:", err)
			os.Exit(1)
		}
		pasos += int(m.Instantanea().Pasos)
	}
	transcurrido := time.Since(inicio)
	segundos := transcurrido.Seconds()
	fmt.Printf("motor=intérprete demo=hud repeticiones=%d pasos=%d tiempo=%s pasos_por_segundo=%.0f ns_por_paso=%.1f\n",
		repeticiones, pasos, transcurrido, float64(pasos)/segundos,
		float64(transcurrido.Nanoseconds())/float64(pasos))
}
