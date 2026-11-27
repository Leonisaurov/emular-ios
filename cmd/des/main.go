// des desensambla un rango de direcciones de un IPA obtenido legalmente.
// No copia ni modifica el binario: sólo muestra el texto de sus instrucciones.
//
// Uso: go run ./cmd/des <ruta.ipa> <dir-inicio> <dir-fin> [paso]
package main

import (
	"fmt"
	"os"
	"strconv"

	"nucleo/cpu"
	"nucleo/loader"
	"nucleo/maquina"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "uso: des <ruta.ipa> <inicio> <fin> [paso]")
		os.Exit(2)
	}
	datos, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	inicio, err := strconv.ParseUint(os.Args[2], 0, 32)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fin, err := strconv.ParseUint(os.Args[3], 0, 32)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	paso := uint64(4)
	if len(os.Args) > 4 {
		if n, err := strconv.ParseUint(os.Args[4], 0, 32); err == nil && n > 0 {
			paso = n
		}
	}
	info, err := loader.LeerIPA(datos)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	img, err := loader.CargarMachO(info.Binario)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var tope uint64
	for dir, segmento := range img.Segmentos {
		if uint64(dir)+uint64(len(segmento)) > tope {
			tope = uint64(dir) + uint64(len(segmento))
		}
	}
	tamano := uint32(tope + 0x1000)
	m := maquina.Nueva(tamano)
	if err := m.Cargar(datos); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	thumb := len(os.Args) > 5 && os.Args[5] == "thumb"
	for dir := inicio; dir <= fin; dir += paso {
		texto := m.Desensamblar(uint32(dir))
		if thumb {
			texto = cpu.Desensamblar(uint32(m.Memoria.Leer16(uint32(dir))), true)
		}
		fmt.Printf("0x%08X  0x%08X  %s\n", dir, m.Memoria.Leer32(uint32(dir)), texto)
	}
}
