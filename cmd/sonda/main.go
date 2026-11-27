// sonda es el ejecutable de los targets no navegador (wasip1 y nativo).
// Sin argumentos informa de la versión; con una ruta ejecuta la demo con la
// misma máquina que usa el motor js/wasm y publica su instantánea JSON.
package main

import (
	"fmt"
	"os"

	"nucleo/maquina"
)

func main() {
	if len(os.Args) > 2 {
		fmt.Fprintln(os.Stderr, "uso: sonda [ruta-a-demo.json]")
		os.Exit(2)
	}
	if len(os.Args) == 1 {
		fmt.Println("nucleo v1.0 · ARMv7 A32/Thumb · intérprete mono-hilo")
		return
	}
	datos, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "sonda: leer demo: %v\n", err)
		os.Exit(1)
	}
	m := maquina.Nueva(0x10000)
	if err := m.Cargar(datos); err != nil {
		fmt.Fprintf(os.Stderr, "sonda: cargar demo: %v\n", err)
		os.Exit(1)
	}
	if err := m.Ejecutar(100000); err != nil {
		fmt.Fprintf(os.Stderr, "sonda: ejecutar demo: %v\n", err)
		os.Exit(1)
	}
	texto, err := m.InstantaneaJSON()
	if err != nil {
		fmt.Fprintf(os.Stderr, "sonda: serializar estado: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(texto)
}
