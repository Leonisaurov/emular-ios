// ipainfo inspecciona un IPA obtenido legalmente y muestra su estructura y
// símbolos undefined. No copia, modifica ni redistribuye el binario.
// Uso: go run ./cmd/ipainfo <ruta.ipa> [prefijo-simbolo]
package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"nucleo/loader"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: ipainfo <ruta.ipa> [prefijo-simbolo]")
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
	info, err := loader.LeerIPA(datos)
	if err != nil {
		fmt.Fprintln(os.Stderr, "LeerIPA:", err)
		os.Exit(1)
	}
	maq, err := loader.CargarMachO(info.Binario)
	if err != nil {
		fmt.Fprintln(os.Stderr, "CargarMachO:", err)
		os.Exit(1)
	}
	fmt.Printf("bundle=%s ejecutable=%s arquitectura=%s archivos=%d recursos=%d\n",
		info.Bundle, info.Ejecutable, info.Arquitectura, info.Archivos, len(info.Recursos))
	claves := make([]string, 0, len(info.Info))
	for clave := range info.Info {
		claves = append(claves, clave)
	}
	sort.Strings(claves)
	for _, clave := range claves {
		fmt.Printf("info %s=%s\n", clave, info.Info[clave])
	}
	if len(os.Args) > 2 {
		if dir, err := strconv.ParseUint(os.Args[2], 0, 32); err == nil {
			tipo := make([]struct {
				dir  uint32
				nombre string
			}, 0)
			for nombre, simDir := range maq.Simbolos {
				delta := int64(simDir) - int64(dir)
				if delta >= -0x20 && delta <= 0x20 {
					tipo = append(tipo, struct {
						dir  uint32
						nombre string
					}{uint32(simDir), nombre})
				}
			}
			sort.Slice(tipo, func(i, j int) bool { return tipo[i].dir < tipo[j].dir })
			for _, s := range tipo {
				fmt.Printf("simbolo 0x%X = %s\n", s.dir, s.nombre)
			}
			for got, nombre := range maq.Punteros {
				if got >= uint32(dir)-0x20 && got <= uint32(dir)+0x20 {
					fmt.Printf("puntero 0x%X = %s\n", got, nombre)
				}
			}
			claves := make([]uint32, 0, len(maq.Punteros))
			for p := range maq.Punteros {
				claves = append(claves, p)
			}
			sort.Slice(claves, func(i, j int) bool { return claves[i] < claves[j] })
			for _, p := range claves {
				if p >= 0xAD340 && p <= 0xAD370 {
					fmt.Printf("got 0x%X = %s\n", p, maq.Punteros[p])
				}
			}
		}
	}
	fmt.Printf("rebases=%d relocaciones=%d\n", len(maq.Rebases), len(maq.Relocaciones))
	if len(os.Args) > 2 {
		if objetivo, err := strconv.ParseUint(os.Args[2], 0, 32); err == nil {
			for i, r := range maq.Relocaciones {
				if i >= 4 || r.Dir < uint32(objetivo)-0x20 || r.Dir > uint32(objetivo)+0x20 {
					continue
				}
				fmt.Printf("reloc[%d]=0x%X %s\n", i, r.Dir, r.Simbolo)
			}
		}
	}
	for i, dir := range maq.Rebases {
		if i >= 8 {
			break
		}
		fmt.Printf("rebase[%d]=0x%X\n", i, dir)
	}
	metodos := 0
	for _, lista := range maq.ObjCMetodos {
		metodos += len(lista)
	}
	fmt.Printf("objc clases=%d metodos=%d\n", len(maq.ObjCClases), metodos)
	clases := make([]string, 0, len(maq.ObjCClases))
	for _, nombre := range maq.ObjCClases {
		clases = append(clases, nombre)
	}
	sort.Strings(clases)
	for _, nombre := range clases {
		selectores := make([]string, 0, len(maq.ObjCMetodos[nombre]))
		for selector := range maq.ObjCMetodos[nombre] {
			selectores = append(selectores, selector)
		}
		sort.Strings(selectores)
		fmt.Printf("clase %s: %v\n", nombre, selectores)
		for _, clave := range []string{"drawView", "layoutSubviews", "createFramebuffer", "createFramebuffer:", "presentRenderbuffer", "presentRenderbuffer:"} {
			if imp, ok := maq.ObjCMetodos[nombre][clave]; ok {
				fmt.Printf("imp %s %s=0x%X\n", nombre, clave, imp)
			}
		}
	}
	fmt.Printf("entrada=0x%X segmentos=%d secciones=%d simbolos=%d indefinidos=%d dependencias=%d indirectos=%d punteros=%d\n",
		maq.Entrada, len(maq.Segmentos), len(maq.Secciones), len(maq.Simbolos), len(maq.Indefinidos), len(maq.Dependencias), 0, len(maq.Punteros))
	for _, seccion := range maq.Secciones {
		if strings.HasPrefix(seccion, "__objc") {
			fmt.Println("objc:", seccion)
		}
	}

	for _, dep := range maq.Dependencias {
		fmt.Println("dylib:", dep)
	}
	resoluciones := loader.ResolverDyld(maq.Indefinidos)
	provistas := 0
	porProveedor := make(map[string]int)
	for _, resolucion := range resoluciones {
		if resolucion.Resuelta {
			provistas++
			porProveedor[resolucion.Proveedor]++
		} else {
			fmt.Println("sin proveedor:", resolucion.Nombre)
		}
	}
	proveedores := make([]string, 0, len(porProveedor))
	for nombre := range porProveedor {
		proveedores = append(proveedores, nombre)
	}
	sort.Strings(proveedores)
	fmt.Printf("resueltas=%d/%d\n", provistas, len(resoluciones))
	for _, nombre := range proveedores {
		fmt.Printf("proveedor %s: %d\n", nombre, porProveedor[nombre])
	}

	simbolos := append([]string(nil), maq.Indefinidos...)
	sort.Strings(simbolos)
	mostrados := 0
	for _, simbolo := range simbolos {
		if filtro != "" && !strings.Contains(simbolo, filtro) {
			continue
		}
		fmt.Println("undef:", simbolo)
		mostrados++
		if filtro == "" && mostrados >= 60 {
			fmt.Println("... (usa un prefijo para ver más)")
			break
		}
	}
}
