// verificar es un arnés nativo que ejercita la cadena loader → core sin
// navegador ni wasmtime: carga una demo propia, la aplica a una memoria plana
// y muestra el estado resultante.
package main

import (
	"fmt"
	"os"
	"sort"

	"nucleo/core"
	"nucleo/loader"
)

const (
	rutaPorDefecto = "testdata/demo_minima.json"
	tamanoMinimo   = uint32(64 * 1024)
	anchoPalabra   = uint32(4)
)

func main() {
	if err := verificar(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func verificar() error {
	if len(os.Args) > 2 {
		return fmt.Errorf("uso: verificar [ruta-a-demo.json]")
	}
	ruta := rutaPorDefecto
	if len(os.Args) == 2 {
		ruta = os.Args[1]
	}

	datos, err := os.ReadFile(ruta)
	if err != nil {
		return fmt.Errorf("leer %s: %w", ruta, err)
	}

	var cargador loader.Cargador
	img, err := cargador.Cargar(datos)
	if err != nil {
		return fmt.Errorf("cargar %s: %w", ruta, err)
	}

	tamano, err := tamanoMemoria(img)
	if err != nil {
		return err
	}
	diag := &core.RegistroEventos{}
	mem := core.NuevaMemoriaPlana(tamano, diag)
	if err := cargador.Aplicar(img, mem, diag); err != nil {
		return fmt.Errorf("aplicar %s: %w", ruta, err)
	}

	fmt.Printf("entrada: 0x%08X\n", img.Entrada)
	fmt.Printf("segmentos: %d\n", len(img.Segmentos))

	simbolos := make([]string, 0, len(img.Simbolos))
	for nombre := range img.Simbolos {
		simbolos = append(simbolos, nombre)
	}
	sort.Strings(simbolos)
	fmt.Println("simbolos:")
	for _, nombre := range simbolos {
		fmt.Printf("  %s = 0x%08X\n", nombre, img.Simbolos[nombre])
	}

	dirs := make([]uint32, 0, len(img.Segmentos))
	for dir := range img.Segmentos {
		dirs = append(dirs, dir)
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i] < dirs[j] })
	fmt.Println("memoria:")
	for _, dir := range dirs {
		datos := img.Segmentos[dir]
		if len(datos) == 0 {
			fmt.Printf("  0x%08X: (vacío)\n", dir)
			continue
		}
		palabras := (len(datos) + int(anchoPalabra) - 1) / int(anchoPalabra)
		for i := 0; i < palabras; i++ {
			direccion := dir + uint32(i)*anchoPalabra
			fmt.Printf("  0x%08X: 0x%08X\n", direccion, mem.Leer32(direccion))
		}
	}

	// RegistroEventos conserva el orden de emisión y Aplicar emite los
	// símbolos ordenados por nombre: imprimir ese orden es determinista.
	fmt.Println("eventos:")
	for _, evento := range diag.Eventos() {
		fmt.Printf("  [%s] %s\n", evento.Categoria, evento.Mensaje)
	}
	return nil
}

// tamanoMemoria elige la memoria más pequeña que admite la demo, con un
// mínimo cómodo para las pruebas, y detecta desbordamientos de direcciones.
func tamanoMemoria(img *loader.Imagen) (uint32, error) {
	finMaximo := uint64(img.Entrada) + uint64(anchoPalabra)
	for dir, datos := range img.Segmentos {
		if fin := uint64(dir) + uint64(len(datos)); fin > finMaximo {
			finMaximo = fin
		}
	}
	for _, dir := range img.Simbolos {
		if fin := uint64(dir) + uint64(anchoPalabra); fin > finMaximo {
			finMaximo = fin
		}
	}
	if finMaximo > uint64(^uint32(0)) {
		return 0, fmt.Errorf("demo fuera del espacio de direcciones de 32 bits (0x%X)", finMaximo)
	}
	if finMaximo <= uint64(tamanoMinimo) {
		return tamanoMinimo, nil
	}
	return uint32(finMaximo), nil
}
