// ipainfo inventaria un IPA obtenido legalmente: arquitecturas del
// contenedor (fat o thin, con el slice elegido marcado), segmentos y
// secciones, inicializadores, dependencias LC_LOAD_DYLIB e imports
// clasificados contra el HLE actual del proyecto. Los simbolos sin
// proveedor se LISTAN todos (con conteo); nunca se sustituyen por exito
// silencioso. No copia, modifica ni redistribuye el binario.
//
// Uso: go run ./cmd/ipainfo <ruta.ipa> [subcadena]
//
// Si el segundo argumento esta presente, la lista de simbolos sin
// proveedor se limita a los que lo contienen; el conteo siempre es el
// total sin filtrar.
package main

import (
	"fmt"
	"os"
	"strings"

	"nucleo/loader"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "uso: ipainfo <ruta.ipa> [subcadena]")
		os.Exit(2)
	}
	filtro := ""
	if len(os.Args) > 2 {
		filtro = os.Args[2]
	}
	datos, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "leer IPA:", err)
		os.Exit(1)
	}
	inv, infoIPA, errInv := loader.InventarioIPA(datos)
	if inv == nil {
		fmt.Fprintln(os.Stderr, "InventarioIPA:", errInv)
		os.Exit(1)
	}

	if infoIPA != nil {
		fmt.Printf("ipa=%s bundle=%s ejecutable=%s archivos=%d recursos=%d\n",
			os.Args[1], infoIPA.Bundle, infoIPA.Ejecutable, infoIPA.Archivos, len(infoIPA.Recursos))
	} else {
		fmt.Printf("ipa=%s ejecutable=%s\n", os.Args[1], inv.Ejecutable)
	}
	for i, a := range inv.Arquitecturas {
		elegido := ""
		if a.Elegido {
			elegido = " [elegido]"
		}
		fmt.Printf("arquitectura %d: cpu=0x%X subtype=0x%X bits=%d etiqueta=%s offset=0x%X tamano=0x%X%s\n",
			i, a.CpuType, a.CpuSubtype, a.Bits, a.Etiqueta, a.Offset, a.Tamano, elegido)
	}
	if inv.SliceElegido != "" {
		fmt.Printf("slice-elegido=%s\n", inv.SliceElegido)
	} else {
		fmt.Printf("slice-elegido=ninguno (sin slice ARM de 32 bits interpretable)\n")
	}
	if errInv != nil {
		fmt.Fprintf(os.Stderr, "error: el slice elegido no es inventariable en detalle: %v\n", errInv)
		os.Exit(1)
	}

	fmt.Printf("entrada=0x%X\n", inv.Entrada)
	for _, seg := range inv.Segmentos {
		fmt.Printf("segmento %s vmaddr=0x%X vmsize=0x%X fileoff=0x%X filesize=0x%X\n",
			seg.Nombre, seg.Dir, seg.TamanoMem, seg.Archivo, seg.Tamano)
	}
	for _, sec := range inv.Secciones {
		fmt.Printf("seccion %s,%s dir=0x%X size=0x%X flags=0x%X\n",
			sec.Segmento, sec.Nombre, sec.Dir, sec.Tamano, sec.Flags)
	}
	for _, ini := range inv.Inicializadores {
		fmt.Printf("inicializador %s,%s dir=0x%X punteros=%d\n",
			ini.Segmento, ini.Seccion, ini.Dir, ini.Punteros)
	}
	fmt.Printf("inicializadores=%d\n", len(inv.Inicializadores))
	for _, dep := range inv.Dependencias {
		proveedor := dep.Proveedor
		if !dep.Resuelta {
			proveedor = "sin proveedor"
		}
		fmt.Printf("dependencia %s -> %s\n", dep.Nombre, proveedor)
	}
	fmt.Printf("imports=%d exactas=%d por-patron=%d sin-proveedor=%d definidos=%d simbolos=%d objc-clases=%d objc-metodos=%d\n",
		len(inv.Importados), inv.Exactas, inv.PorPatron, len(inv.SinProveedor),
		inv.Definidos, inv.SimbolosTotal, inv.ClasesObjC, inv.MetodosObjC)
	for _, nombre := range inv.SinProveedor {
		if filtro != "" && !strings.Contains(nombre, filtro) {
			continue
		}
		fmt.Printf("sin-proveedor: %s\n", nombre)
	}
}
