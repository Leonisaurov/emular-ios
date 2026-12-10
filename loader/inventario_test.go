package loader

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"testing"
)

// fatMixtoDePrueba monta un fat con armv6 (thin propio), un slice arm64
// simulado (solo cabecera: el inventario lo lista sin interpretarlo) y
// armv7 (thin propio). No incorpora binarios de terceros.
func fatMixtoDePrueba() []byte {
	thin := machoDePrueba()
	const cabecera = 8 + 3*tamanoFatArch
	const tam64 = 32
	datos := make([]byte, cabecera+2*len(thin)+tam64)
	binary.BigEndian.PutUint32(datos[0:4], fatMagic)
	binary.BigEndian.PutUint32(datos[4:8], 3)
	offs := []uint32{cabecera, cabecera + uint32(len(thin)) + tam64, cabecera + uint32(len(thin))}
	tams := []uint32{uint32(len(thin)), tam64, uint32(len(thin))}
	cpus := []uint32{cpuTypeARM, cpuTypeARM64, cpuTypeARM}
	subs := []uint32{subtypeARMv6, 0, subtypeARMv7}
	for i := 0; i < 3; i++ {
		base := 8 + i*tamanoFatArch
		binary.BigEndian.PutUint32(datos[base:base+4], cpus[i])
		binary.BigEndian.PutUint32(datos[base+4:base+8], subs[i])
		binary.BigEndian.PutUint32(datos[base+8:base+12], offs[i])
		binary.BigEndian.PutUint32(datos[base+12:base+16], tams[i])
		binary.BigEndian.PutUint32(datos[base+16:base+20], 12)
	}
	copy(datos[offs[0]:], thin)
	copy(datos[offs[2]:], thin)
	return datos
}

func TestArquitecturasMachO(t *testing.T) {
	arq, err := ArquitecturasMachO(machoDePrueba())
	if err != nil || len(arq) != 1 {
		t.Fatalf("thin: %v %+v", err, arq)
	}
	if arq[0].Etiqueta != "armv7" || arq[0].Bits != 32 || !arq[0].Elegido {
		t.Fatalf("thin = %+v", arq[0])
	}

	arq, err = ArquitecturasMachO(fatMixtoDePrueba())
	if err != nil || len(arq) != 3 {
		t.Fatalf("fat mixto: %v %+v", err, arq)
	}
	if arq[0].Etiqueta != "armv6" || arq[0].Elegido {
		t.Fatalf("slice0 = %+v", arq[0])
	}
	if arq[1].Etiqueta != "arm64" || arq[1].Bits != 64 || arq[1].Elegido {
		t.Fatalf("slice arm64 = %+v (debe listarse, no elegirse)", arq[1])
	}
	if arq[2].Etiqueta != "armv7" || !arq[2].Elegido {
		t.Fatalf("slice2 = %+v", arq[2])
	}
	if SliceElegido(arq) != "armv7" {
		t.Fatalf("SliceElegido = %q", SliceElegido(arq))
	}
}

func TestInventarioDesdeMachO(t *testing.T) {
	info := &MachOInfo{
		Entrada:      0x8000,
		Simbolos:     map[string]uint32{"_entrada": 0x8000},
		NumSimbolos:  4,
		Indefinidos:  []string{"_NSLog", "_glFoo", "_inventado"},
		Dependencias: []string{"/usr/lib/libobjc.A.dylib"},
		Relocaciones: []Relocacion{
			{Dir: 0x9000, Simbolo: "_bindSolo"},
			{Dir: 0x9004, Simbolo: "_NSLog"},
		},
		Secciones: []SeccionMachO{
			{Segmento: "__DATA", Nombre: "__mod_init_func", Dir: 0xA000, Tamano: 12},
			{Segmento: "__TEXT", Nombre: "__text", Dir: 0x8000, Tamano: 0x100},
		},
	}
	inv := InventarioDesdeMachO(info, nil)
	// Union de N_UNDF y nombres de binds, ordenada y sin duplicados.
	esperados := []string{"_NSLog", "_bindSolo", "_glFoo", "_inventado"}
	if len(inv.Importados) != len(esperados) {
		t.Fatalf("Importados = %v, esperaba %v", inv.Importados, esperados)
	}
	for i, nombre := range esperados {
		if inv.Importados[i] != nombre {
			t.Fatalf("Importados[%d] = %q, esperaba %q (%v)", i, inv.Importados[i], nombre, inv.Importados)
		}
	}
	if inv.Exactas != 1 || inv.PorPatron != 1 {
		t.Fatalf("exactas=%d porPatron=%d, resoluciones=%+v", inv.Exactas, inv.PorPatron, inv.Resoluciones)
	}
	if len(inv.SinProveedor) != 2 || inv.SinProveedor[0] != "_bindSolo" || inv.SinProveedor[1] != "_inventado" {
		t.Fatalf("SinProveedor = %v, deben listarse los desconocidos", inv.SinProveedor)
	}
	if len(inv.Resoluciones) != 4 {
		t.Fatalf("Resoluciones = %+v", inv.Resoluciones)
	}
	for _, r := range inv.Resoluciones {
		if r.Nombre == "_NSLog" && !r.Exacta {
			t.Fatalf("_NSLog debia ser exacta: %+v", r)
		}
		if r.Nombre == "_glFoo" && (!r.Resuelta || r.Exacta) {
			t.Fatalf("_glFoo debia ser por patron: %+v", r)
		}
	}
	if len(inv.Inicializadores) != 1 || inv.Inicializadores[0].Punteros != 3 ||
		inv.Inicializadores[0].Segmento != "__DATA" {
		t.Fatalf("Inicializadores = %+v", inv.Inicializadores)
	}
	if len(inv.Dependencias) != 1 || !inv.Dependencias[0].Resuelta {
		t.Fatalf("Dependencias = %+v", inv.Dependencias)
	}
}

func TestLeerMachOSeccionInicializadora(t *testing.T) {
	const segTam = 56 + 68
	datos := make([]byte, 0x200)
	poner32(datos, 0, machoMagicBE)
	poner32(datos, 4, cpuTypeARM)
	poner32(datos, 8, subtypeARMv7)
	poner32(datos, 12, 2)
	poner32(datos, 16, 1)
	poner32(datos, 20, segTam)
	seg := 28
	poner32(datos, seg, lcSegment)
	poner32(datos, seg+4, segTam)
	copy(datos[seg+8:seg+24], "__DATA")
	poner32(datos, seg+24, 0x9000) // vmaddr
	poner32(datos, seg+28, 0x1000) // vmsize > filesize
	poner32(datos, seg+32, 0x100)  // fileoff
	poner32(datos, seg+36, 12)     // filesize
	poner32(datos, seg+48, 1)      // nsects
	sec := seg + 56
	copy(datos[sec:], "__mod_init_func")
	poner32(datos, sec+32, 0x9000) // addr
	poner32(datos, sec+36, 12)     // size: 3 punteros
	poner32(datos, sec+40, 0x100)  // offset

	info, err := LeerMachO(datos)
	if err != nil {
		t.Fatalf("LeerMachO: %v", err)
	}
	if len(info.Segmentos) != 1 || info.Segmentos[0].TamanoMem != 0x1000 || info.Segmentos[0].Tamano != 12 {
		t.Fatalf("segmento = %+v (TamanoMem debe ser el vmsize)", info.Segmentos)
	}
	if len(info.Secciones) != 1 || info.Secciones[0].Segmento != "__DATA" {
		t.Fatalf("secciones = %+v", info.Secciones)
	}
	inv := InventarioDesdeMachO(info, nil)
	if len(inv.Inicializadores) != 1 || inv.Inicializadores[0].Punteros != 3 {
		t.Fatalf("inicializadores = %+v", inv.Inicializadores)
	}
}

func TestInventarioIPAFat(t *testing.T) {
	var buf bytes.Buffer
	escritor := zip.NewWriter(&buf)
	entrada, err := escritor.Create("Payload/Demo.app/Demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entrada.Write(fatDePrueba(t)); err != nil {
		t.Fatal(err)
	}
	if err := escritor.Close(); err != nil {
		t.Fatal(err)
	}
	inv, infoIPA, err := InventarioIPA(buf.Bytes())
	if err != nil {
		t.Fatalf("InventarioIPA: %v", err)
	}
	if infoIPA == nil || infoIPA.EjecutableCrudo == nil {
		t.Fatal("IPAInfo sin EjecutableCrudo")
	}
	if inv.SliceElegido != "armv7" || len(inv.Arquitecturas) != 2 {
		t.Fatalf("inventario = %+v", inv)
	}
	if len(inv.Segmentos) != 1 || inv.Segmentos[0].TamanoMem != 0x100 || inv.Segmentos[0].Tamano != 8 {
		t.Fatalf("segmentos = %+v", inv.Segmentos)
	}
	encontrado := false
	for _, nombre := range inv.Importados {
		if nombre == "_NSLog" {
			encontrado = true
		}
	}
	if !encontrado || inv.Exactas < 1 {
		t.Fatalf("imports = %v (exactas=%d)", inv.Importados, inv.Exactas)
	}
}

func TestInventarioIPASolo64(t *testing.T) {
	// Fat con un unico slice arm64: LeerIPA lo rechaza, pero el inventario
	// debe listar la arquitectura y devolver error explicito.
	const cabecera = 8 + tamanoFatArch
	datos := make([]byte, cabecera+32)
	binary.BigEndian.PutUint32(datos[0:4], fatMagic)
	binary.BigEndian.PutUint32(datos[4:8], 1)
	binary.BigEndian.PutUint32(datos[8:12], cpuTypeARM64)
	binary.BigEndian.PutUint32(datos[16:20], cabecera)
	binary.BigEndian.PutUint32(datos[20:24], 32)

	var buf bytes.Buffer
	escritor := zip.NewWriter(&buf)
	entrada, err := escritor.Create("Payload/Demo64.app/Demo64")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entrada.Write(datos); err != nil {
		t.Fatal(err)
	}
	if err := escritor.Close(); err != nil {
		t.Fatal(err)
	}

	inv, _, err := InventarioIPA(buf.Bytes())
	if err == nil {
		t.Fatal("un IPA solo-64 debe devolver error, no exito silencioso")
	}
	if inv == nil || len(inv.Arquitecturas) != 1 {
		t.Fatalf("inventario parcial = %+v (err=%v)", inv, err)
	}
	if inv.Arquitecturas[0].Etiqueta != "arm64" || inv.Arquitecturas[0].Bits != 64 || inv.SliceElegido != "" {
		t.Fatalf("arquitecturas = %+v, slice=%q", inv.Arquitecturas, inv.SliceElegido)
	}
}
