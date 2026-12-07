// des desensambla un rango de direcciones de un IPA obtenido legalmente.
// No copia ni modifica el binario: sólo muestra el texto de sus instrucciones.
//
// Uso: go run ./cmd/des <ruta.ipa> <dir-inicio> <dir-fin> [paso]
package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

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
	if thumb {
		// En Thumb hay instrucciones de 16 y de 32 bits: se decodifica
		// primero una media palabra, se combina la segunda si el prefijo
		// indica 32 bits y se avanza Tamano (nunca un paso fijo).
		dec := &cpu.Decodificador{Thumb: true}
		simbolos := simbolosDe(m.Imagen)
		for dir := inicio; dir <= fin; {
			primera := uint32(m.Memoria.Leer16(uint32(dir)))
			segunda := uint32(0)
			palabra := primera
			if prefijo := primera >> 11; prefijo == 0x1D || prefijo == 0x1E || prefijo == 0x1F {
				if dir+2 <= fin {
					segunda = uint32(m.Memoria.Leer16(uint32(dir + 2)))
					palabra |= segunda << 16
				}
			}
			instr := dec.Decodificar(palabra)
			tam := uint64(instr.Tamano)
			if tam == 0 {
				tam = 2
			}
			texto := cpu.Desensamblar(palabra, true)
			detalle := len(os.Args) > 6
			if detalle || strings.HasPrefix(texto, " ") || strings.Contains(texto, "no-implementado") {
				// El texto no cubre la codificación: se añade la lectura del
				// intérprete (suboperación VFP y registros reales).
				texto += "  ; " + cpu.DescribirInstruccion(instr)
			}
			fmt.Printf("0x%08X  0x%08X  %s\n", dir, palabra, texto)
			anotarLiteral(m, simbolos, uint32(dir), primera, segunda)
			dir += tam
		}
		return
	}
	for dir := inicio; dir <= fin; dir += paso {
		texto := m.Desensamblar(uint32(dir))
		fmt.Printf("0x%08X  0x%08X  %s\n", dir, m.Memoria.Leer32(uint32(dir)), texto)
	}
}

type simboloDir struct {
	dir    uint32
	nombre string
}

// simbolosDe ordena la tabla de símbolos de la imagen para resolver el valor
// de cada literal por el símbolo más cercano.
func simbolosDe(img *loader.Imagen) []simboloDir {
	if img == nil {
		return nil
	}
	lista := make([]simboloDir, 0, len(img.Simbolos))
	for nombre, dir := range img.Simbolos {
		lista = append(lista, simboloDir{dir, nombre})
	}
	sort.Slice(lista, func(a, b int) bool { return lista[a].dir < lista[b].dir })
	return lista
}

func simboloCercano(lista []simboloDir, dir uint32) string {
	nombre, base := "", uint32(0)
	for _, s := range lista {
		if s.dir > dir {
			break
		}
		nombre, base = s.nombre, s.dir
	}
	if nombre == "" {
		return ""
	}
	if dir == base {
		return nombre
	}
	return fmt.Sprintf("%s+0x%X", nombre, dir-base)
}

// anotarLiteral muestra el valor del literal que carga un LDR pc-relativo,
// con el símbolo más cercano: así se lee a qué global apunta cada rama.
func anotarLiteral(m *maquina.Maquina, simbolos []simboloDir, dir, primera, segunda uint32) {
	base := (dir + 4) &^ 3
	var destino uint32
	switch {
	case primera&0xF800 == 0x4800: // ldr rX, [pc, #imm8*4]
		destino = base + (primera&0xFF)*4
	case primera&0xFF7F == 0xF85F: // ldr.w rX, [pc, #±imm12]
		if primera&0x80 != 0 {
			destino = base + segunda&0xFFF
		} else {
			destino = base - (segunda & 0xFFF)
		}
	default:
		return
	}
	if uint64(destino)+4 > uint64(m.Memoria.Tamano()) {
		return
	}
	valor := m.Memoria.Leer32(destino)
	fmt.Printf("        ; [0x%08X]=0x%08X %s\n", destino, valor, simboloCercano(simbolos, valor))
}
