package loader

import (
	"encoding/binary"
	"errors"
	"testing"

	"nucleo/core"
)

func poner32(datos []byte, offset int, valor uint32) {
	binary.LittleEndian.PutUint32(datos[offset:offset+4], valor)
}

func machoDePrueba() []byte {
	const cabecera = 28
	const segmento = 56
	const principal = 24
	const simtab = 24
	const code = 188
	datos := make([]byte, code+8)
	poner32(datos, 0, machoMagicLE)
	poner32(datos, 4, cpuTypeARM)
	poner32(datos, 8, 9)  // cpusubtype
	poner32(datos, 12, 2) // MH_EXECUTE
	poner32(datos, 16, 3) // ncmds
	poner32(datos, 20, segmento+principal+simtab)

	base := cabecera
	poner32(datos, base, lcSegment)
	poner32(datos, base+4, segmento)
	copy(datos[base+8:base+24], "__TEXT")
	poner32(datos, base+24, 0x8000) // vmaddr
	poner32(datos, base+28, 0x100)  // vmsize
	poner32(datos, base+32, code)   // fileoff
	poner32(datos, base+36, 8)      // filesize
	poner32(datos, base+40, 5)      // maxprot
	poner32(datos, base+44, 5)      // initprot

	base += segmento
	poner32(datos, base, lcMain)
	poner32(datos, base+4, principal)

	base += principal
	poner32(datos, base, lcSymtab)
	poner32(datos, base+4, simtab)
	poner32(datos, base+8, 132)  // symoff
	poner32(datos, base+12, 2)   // nsyms
	poner32(datos, base+16, 156) // stroff
	poner32(datos, base+20, 32)  // strsize

	// nlist de 32 bits: n_strx=1, N_SECT|N_EXT, n_value=0x8000.
	poner32(datos, 132, 1)
	datos[136] = 0x0E
	datos[137] = 1
	poner32(datos, 140, 0x8000)
	// Segundo símbolo: undefined N_UNDF, resuelto por dyld.
	poner32(datos, 144, 10)
	datos[148] = 0x00
	datos[149] = 0x00
	copy(datos[157:], "_entrada")
	copy(datos[166:], "_NSLog")

	poner32(datos, code, 0xE3A0002A)   // MOV r0, #42
	poner32(datos, code+4, 0xEF000000) // SVC #0
	return datos
}

func TestEsMachO(t *testing.T) {
	datos := machoDePrueba()
	if !EsMachO(datos) {
		t.Fatal("no se reconoció el magic little-endian de Mach-O")
	}
	if EsMachO([]byte(`{"id":"demo"}`)) || EsMachO(nil) {
		t.Fatal("un JSON o un documento vacío no debe reconocerse como Mach-O")
	}
}

func TestLeerMachOMagicReal(t *testing.T) {
	// Un Mach-O little-endian auténtico (bytes CE FA ED FE) se lee como 0xFEEDFACE.
	datos := machoDePrueba()
	poner32(datos, 0, machoMagicBE)
	if !EsMachO(datos) {
		t.Fatal("no se reconoció el magic real de Mach-O little-endian")
	}
	info, err := LeerMachO(datos)
	if err != nil {
		t.Fatalf("LeerMachO con magic real: %v", err)
	}
	if info.Entrada != 0x8000 || info.CPUType != cpuTypeARM {
		t.Fatalf("cabecera = %+v", info)
	}
}

func TestLeerMachOUnixThread(t *testing.T) {
	// Un ejecutable de 2011 no tiene LC_MAIN: el pc viene en LC_UNIXTHREAD.
	const cmdTam = 16 + 17*4
	datos := make([]byte, 28+cmdTam)
	poner32(datos, 0, machoMagicBE)
	poner32(datos, 4, cpuTypeARM)
	poner32(datos, 12, 2)
	poner32(datos, 16, 1)
	poner32(datos, 20, cmdTam)
	poner32(datos, 28, lcUnixThread)
	poner32(datos, 32, cmdTam)
	poner32(datos, 36, 1) // ARM_THREAD_STATE
	poner32(datos, 40, 17)
	poner32(datos, 28+16+15*4, 0x471C) // pc
	info, err := LeerMachO(datos)
	if err != nil {
		t.Fatalf("LeerMachO con LC_UNIXTHREAD: %v", err)
	}
	if info.Entrada != 0x471C {
		t.Fatalf("entrada = 0x%X, quería 0x471C", info.Entrada)
	}
}

func TestLeerMachO(t *testing.T) {
	info, err := LeerMachO(machoDePrueba())
	if err != nil {
		t.Fatalf("LeerMachO: %v", err)
	}
	if info.CPUType != cpuTypeARM || info.FileType != 2 || info.Ordenes != 3 {
		t.Fatalf("cabecera = %+v", info)
	}
	if info.Entrada != 0x8000 || len(info.Segmentos) != 1 {
		t.Fatalf("entrada=0x%X segmentos=%+v", info.Entrada, info.Segmentos)
	}
	seg := info.Segmentos[0]
	if seg.Nombre != "__TEXT" || seg.Dir != 0x8000 || seg.Tamano != 8 || seg.Archivo != 188 {
		t.Fatalf("segmento = %+v", seg)
	}
	if info.NumSimbolos != 2 || info.Simbolos["_entrada"] != 0x8000 {
		t.Fatalf("símbolos = %+v (num=%d)", info.Simbolos, info.NumSimbolos)
	}
	if len(info.Indefinidos) != 1 || info.Indefinidos[0] != "_NSLog" {
		t.Fatalf("indefinidos = %+v", info.Indefinidos)
	}
}

func TestCargadorDetectaMachO(t *testing.T) {
	var cargador Cargador
	img, err := cargador.Cargar(machoDePrueba())
	if err != nil {
		t.Fatalf("Cargar: %v", err)
	}
	if img.Entrada != 0x8000 || img.Modo != "a32" || img.Simbolos["_entrada"] != 0x8000 {
		t.Fatalf("imagen = %+v", img)
	}
	datos, ok := img.Segmentos[0x8000]
	if !ok || len(datos) != 8 {
		t.Fatalf("segmentos = %+v", img.Segmentos)
	}
	mem := core.NuevaMemoriaPlana(0x10000, nil)
	if err := cargador.Aplicar(img, mem, nil); err != nil {
		t.Fatalf("Aplicar: %v", err)
	}
	if mem.Leer32(0x8000) != 0xE3A0002A || mem.Leer32(0x8004) != 0xEF000000 {
		t.Fatalf("memoria: 0x%08X 0x%08X", mem.Leer32(0x8000), mem.Leer32(0x8004))
	}
}

func TestLeerMachODependencias(t *testing.T) {
	nombre := "/usr/lib/libobjc.A.dylib"
	const cmdTam = 24
	datos := make([]byte, 28+cmdTam+len(nombre)+1)
	poner32(datos, 0, machoMagicLE)
	poner32(datos, 4, cpuTypeARM)
	poner32(datos, 12, 2)
	poner32(datos, 16, 1)      // ncmds
	poner32(datos, 20, cmdTam) // sizeofcmds
	poner32(datos, 28, lcLoadDylib)
	poner32(datos, 32, cmdTam)
	poner32(datos, 36, cmdTam) // offset del nombre dentro de la orden
	copy(datos[28+cmdTam:], nombre)

	info, err := LeerMachO(datos)
	if err != nil {
		t.Fatalf("LeerMachO: %v", err)
	}
	if len(info.Dependencias) != 1 || info.Dependencias[0] != nombre {
		t.Fatalf("dependencias = %+v", info.Dependencias)
	}
	resoluciones := ResolverDependencias(info.Dependencias)
	if len(resoluciones) != 1 || !resoluciones[0].Resuelta || resoluciones[0].Proveedor != "Objective-C" {
		t.Fatalf("resolución = %+v", resoluciones)
	}
}

func TestPunterosIndirectos(t *testing.T) {
	const segTam = 56 + 68
	datos := make([]byte, 296)
	poner32(datos, 0, machoMagicLE)
	poner32(datos, 4, cpuTypeARM)
	poner32(datos, 12, 2)
	poner32(datos, 16, 3)
	poner32(datos, 20, segTam+24+80)

	seg := 28
	poner32(datos, seg, lcSegment)
	poner32(datos, seg+4, segTam)
	poner32(datos, seg+24, 0)      // vmaddr
	poner32(datos, seg+28, 0x2000) // vmsize
	poner32(datos, seg+48, 1)      // nsects
	sec := seg + 56
	copy(datos[sec:], "__la_symbol_ptr")
	poner32(datos, sec+32, 0x1000) // addr
	poner32(datos, sec+36, 4)      // tamaño: un puntero
	poner32(datos, sec+56, 7)      // S_LAZY_SYMBOL_POINTERS
	poner32(datos, sec+60, 0)      // primer índice indirecto

	sym := seg + segTam
	poner32(datos, sym, lcSymtab)
	poner32(datos, sym+4, 24)
	poner32(datos, sym+8, 256)  // symoff
	poner32(datos, sym+12, 1)   // nsyms
	poner32(datos, sym+16, 268) // stroff
	poner32(datos, sym+20, 12)  // strsize

	dys := sym + 24
	poner32(datos, dys, lcDysymtab)
	poner32(datos, dys+4, 80)
	poner32(datos, dys+56, 288) // indirectsymoff
	poner32(datos, dys+60, 1)   // nindirectsyms

	poner32(datos, 256, 1) // n_strx -> "_NSLog"
	datos[260] = 0x00      // N_UNDF
	copy(datos[269:], "_NSLog")
	poner32(datos, 288, 0) // índice 0 de la tabla indirecta

	info, err := LeerMachO(datos)
	if err != nil {
		t.Fatalf("LeerMachO: %v", err)
	}
	img := info.AImagen()
	if len(img.Indefinidos) != 1 || img.Indefinidos[0] != "_NSLog" {
		t.Fatalf("indefinidos = %+v", img.Indefinidos)
	}
	if img.Punteros[0x1000] != "_NSLog" {
		t.Fatalf("punteros = %+v", img.Punteros)
	}
}

func TestLeerRelocaciones(t *testing.T) {
	// Dos entradas: una externa de palabra y una local (debe ignorarse).
	datos := make([]byte, 24)
	poner32(datos, 0, 0xAFE4C)     // dirección del puntero
	poner32(datos, 4, 1<<27|2<<25) // externo, longitud 2, símbolo 0
	poner32(datos, 8, 0xAFE50)
	poner32(datos, 12, 2<<25) // local: se descarta
	poner32(datos, 16, 0xAFE58)
	poner32(datos, 20, 1<<27|2<<25|1) // símbolo 1 fuera de rango (numSimbolos=1)

	got := leerRelocaciones(datos, 0, 3, 1)
	if len(got) != 1 || got[0].Dir != 0xAFE4C || got[0].IndiceSimbolo != 0 {
		t.Fatalf("relocaciones = %+v", got)
	}
}

func TestLeerRebases(t *testing.T) {
	// SET_SEGMENT_AND_OFFSET_ULEB(seg 0, off 0), DO_REBASE_IMM_TIMES(2), DONE.
	opcodes := []byte{0x20, 0x00, 0x52, 0x00}
	info := &MachOInfo{Segmentos: []SegmentoMachO{{Dir: 0x1000}}}
	dirs, err := leerRebases(opcodes, 0, uint32(len(opcodes)), info)
	if err != nil {
		t.Fatalf("leerRebases: %v", err)
	}
	if len(dirs) != 2 || dirs[0] != 0x1000 || dirs[1] != 0x1004 {
		t.Fatalf("rebases = %X", dirs)
	}
}

func TestLeerEnlaces(t *testing.T) {
	// SET_SEGMENT_AND_OFFSET_ULEB(seg 0, off 0x10),
	// SET_SYMBOL_TRAILING_FLAGS_IMM "_OBJC_CLASS_$_UIButton", DO_BIND, DONE.
	opcodes := []byte{0x70, 0x10, 0x40}
	opcodes = append(opcodes, []byte("_OBJC_CLASS_$_UIButton\x00")...)
	opcodes = append(opcodes, 0x90, 0x00)
	info := &MachOInfo{Segmentos: []SegmentoMachO{{Dir: 0x1000}}}
	enlaces, err := leerEnlaces(opcodes, 0, uint32(len(opcodes)), info, false)
	if err != nil {
		t.Fatalf("leerEnlaces: %v", err)
	}
	if len(enlaces) != 1 || enlaces[0].Dir != 0x1010 || enlaces[0].Simbolo != "_OBJC_CLASS_$_UIButton" {
		t.Fatalf("enlaces = %+v", enlaces)
	}

	// Flujo perezoso: DONE separa entradas y no corta el resto.
	perezoso := []byte{0x70, 0x04, 0x40}
	perezoso = append(perezoso, []byte("_a\x00")...)
	perezoso = append(perezoso, 0x90, 0x00, 0x70, 0x08, 0x40)
	perezoso = append(perezoso, []byte("_b\x00")...)
	perezoso = append(perezoso, 0x90, 0x00)
	enlaces, err = leerEnlaces(perezoso, 0, uint32(len(perezoso)), info, true)
	if err != nil {
		t.Fatalf("leerEnlaces perezoso: %v", err)
	}
	if len(enlaces) != 2 || enlaces[0].Simbolo != "_a" || enlaces[1].Dir != 0x1008 || enlaces[1].Simbolo != "_b" {
		t.Fatalf("enlaces perezosos = %+v", enlaces)
	}
}

func TestLeerMachORechaza(t *testing.T) {
	datos := machoDePrueba()
	poner32(datos, 4, 0x0100000C) // CPU_TYPE_X86_64
	if _, err := LeerMachO(datos); !errors.Is(err, ErrMachOArquitectura) {
		t.Fatalf("cputype inválido devolvió %v", err)
	}
	datos = machoDePrueba()
	datos[0] = 0xFF
	if _, err := LeerMachO(datos); !errors.Is(err, ErrMachONoValido) {
		t.Fatalf("magic inválido devolvió %v", err)
	}
}
