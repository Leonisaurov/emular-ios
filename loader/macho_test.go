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
	datos := make([]byte, cabecera+segmento+principal+8)
	poner32(datos, 0, machoMagicLE)
	poner32(datos, 4, cpuTypeARM)
	poner32(datos, 8, 9)  // cpusubtype
	poner32(datos, 12, 2) // MH_EXECUTE
	poner32(datos, 16, 2) // ncmds
	poner32(datos, 20, segmento+principal)

	base := cabecera
	poner32(datos, base, lcSegment)
	poner32(datos, base+4, segmento)
	copy(datos[base+8:base+24], "__TEXT")
	poner32(datos, base+24, 0x8000) // vmaddr
	poner32(datos, base+28, 0x100)  // vmsize
	poner32(datos, base+32, cabecera+segmento+principal) // fileoff
	poner32(datos, base+36, 8)      // filesize
	poner32(datos, base+40, 5)      // maxprot
	poner32(datos, base+44, 5)      // initprot

	base += segmento
	poner32(datos, base, lcMain)
	poner32(datos, base+4, principal)
	// entryoff = 0, stacksize = 0

	code := cabecera + segmento + principal
	poner32(datos, code, 0xE3A0002A) // MOV r0, #42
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

func TestLeerMachO(t *testing.T) {
	info, err := LeerMachO(machoDePrueba())
	if err != nil {
		t.Fatalf("LeerMachO: %v", err)
	}
	if info.CPUType != cpuTypeARM || info.FileType != 2 || info.Ordenes != 2 {
		t.Fatalf("cabecera = %+v", info)
	}
	if info.Entrada != 0x8000 || len(info.Segmentos) != 1 {
		t.Fatalf("entrada=0x%X segmentos=%+v", info.Entrada, info.Segmentos)
	}
	seg := info.Segmentos[0]
	if seg.Nombre != "__TEXT" || seg.Dir != 0x8000 || seg.Tamano != 8 || seg.Archivo != 108 {
		t.Fatalf("segmento = %+v", seg)
	}
}

func TestCargadorDetectaMachO(t *testing.T) {
	var cargador Cargador
	img, err := cargador.Cargar(machoDePrueba())
	if err != nil {
		t.Fatalf("Cargar: %v", err)
	}
	if img.Entrada != 0x8000 || img.Modo != "a32" {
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
