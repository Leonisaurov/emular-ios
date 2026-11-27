// genbin produce un binario Mach-O ARM32 propio con símbolos undefined para
// ejercitar la resolución dyld y el despacho HLE. Es datos de prueba, no
// código de terceros. Uso: go run ./cmd/genbin
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

const (
	cabecera    = 28
	segmento    = 56
	principal   = 24
	simtabTam   = 24
	simbolosOff = 188
	numSimbolos = 5
	cadenasOff  = 248
	cadenasTam  = 128
	codeOff     = 376
	dataOff     = 416
	dataTam     = 0x30
)

func poner32(d []byte, off int, valor uint32) {
	binary.LittleEndian.PutUint32(d[off:off+4], valor)
}

func main() {
	total := dataOff + dataTam
	d := make([]byte, total)

	poner32(d, 0, 0xCEFAEDFE) // MH_MAGIC little-endian
	poner32(d, 4, 12)         // CPU_TYPE_ARM
	poner32(d, 8, 9)          // CPU_SUBTYPE_ARM_V7
	poner32(d, 12, 2)         // MH_EXECUTE
	poner32(d, 16, 4)         // ncmds
	poner32(d, 20, 2*segmento+principal+simtabTam)

	// __TEXT: código ejecutable en 0x8000.
	off := cabecera
	poner32(d, off, 1)
	poner32(d, off+4, segmento)
	copy(d[off+8:off+24], "__TEXT")
	poner32(d, off+24, 0x8000)
	poner32(d, off+28, 0x100)
	poner32(d, off+32, codeOff)
	poner32(d, off+36, 40)
	poner32(d, off+40, 5)
	poner32(d, off+44, 5)

	// __DATA: mensajes y selectores en 0x100.
	off += segmento
	poner32(d, off, 1)
	poner32(d, off+4, segmento)
	copy(d[off+8:off+24], "__DATA")
	poner32(d, off+24, 0x100)
	poner32(d, off+28, dataTam)
	poner32(d, off+32, dataOff)
	poner32(d, off+36, dataTam)
	poner32(d, off+40, 3)
	poner32(d, off+44, 3)

	off += segmento
	poner32(d, off, 0x80000028) // LC_MAIN
	poner32(d, off+4, principal)

	off += principal
	poner32(d, off, 2) // LC_SYMTAB
	poner32(d, off+4, simtabTam)
	poner32(d, off+8, simbolosOff)
	poner32(d, off+12, numSimbolos)
	poner32(d, off+16, cadenasOff)
	poner32(d, off+20, cadenasTam)

	// nlist de 32 bits (12 bytes): strx, tipo, sección, descripción, valor.
	simbolos := []struct {
		strx  uint32
		tipo  byte
		valor uint32
	}{
		{1, 0x0E, 0x8000},  // _entrada definido
		{10, 0x00, 0},      // _NSLog
		{17, 0x00, 0},      // _objc_msgSend
		{32, 0x00, 0},      // _UIApplicationMain
		{51, 0x00, 0},      // _SimboloDesconocido (sin proveedor)
	}
	for i, simbolo := range simbolos {
		base := simbolosOff + i*12
		poner32(d, base, simbolo.strx)
		d[base+4] = simbolo.tipo
		poner32(d, base+8, simbolo.valor)
	}

	cadenas := map[int]string{
		1: "_entrada", 10: "_NSLog", 17: "_objc_msgSend",
		32: "_UIApplicationMain", 51: "_SimboloDesconocido",
	}
	for offset, nombre := range cadenas {
		copy(d[cadenasOff+offset:], nombre+"\x00")
	}

	programa := []uint32{
		0xE3A00C01, // MOV r0, #0x100
		0xEF000006, // SVC #6  -> NSLog("Hi")
		0xE3A01C01, // MOV r0, #0x110
		0xE3A02C01, // MOV r1, #0x120
		0xEF000007, // SVC #7  -> objc_msgSend
		0xE3A00010, // MOV r0, #16
		0xEF000008, // SVC #8  -> malloc
		0xEF000009, // SVC #9  -> free
		0xEF00000A, // SVC #10 -> UIApplicationMain
		0xEF000000, // SVC #0  -> salir
	}
	for i, palabra := range programa {
		poner32(d, codeOff+i*4, palabra)
	}
	copy(d[dataOff:], "Hi\x00UIView\x00layoutSubviews\x00")

	for _, ruta := range []string{
		filepath.Join("testdata", "bin", "demo_dyld.bin"),
		filepath.Join("web", "bin", "demo_dyld.bin"),
	} {
		if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "genbin:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(ruta, d, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "genbin:", err)
			os.Exit(1)
		}
		fmt.Printf("%s: %d bytes\n", ruta, total)
	}
}
