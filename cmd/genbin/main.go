// genbin produce un binario Mach-O ARM32 propio con símbolos undefined para
// ejercitar la resolución dyld y el despacho HLE. Es datos de prueba, no
// código de terceros. Uso: go run ./cmd/genbin
package main

import (
	"archive/zip"
	"bytes"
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
	dylibTam    = 24
	numDylibs   = 2
	simbolosOff = 336
	numSimbolos = 7
	cadenasOff  = 420
	cadenasTam  = 128
	codeOff     = 548
	dataOff     = 588
	dataTam     = 0x30
)

func poner32(d []byte, off int, valor uint32) {
	binary.LittleEndian.PutUint32(d[off:off+4], valor)
}

func main() {
	total := dataOff + dataTam
	d := make([]byte, total)

	poner32(d, 0, 0xCEFAEDFE)   // MH_MAGIC little-endian
	poner32(d, 4, 12)           // CPU_TYPE_ARM
	poner32(d, 8, 9)            // CPU_SUBTYPE_ARM_V7
	poner32(d, 12, 2)           // MH_EXECUTE
	poner32(d, 16, 4+numDylibs) // ncmds
	poner32(d, 20, 2*segmento+principal+simtabTam+numDylibs*dylibTam)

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

	// LC_LOAD_DYLIB: dependencias HLE que dyld debe proveer antes de enlazar.
	off += simtabTam
	poner32(d, off, 0xC)
	poner32(d, off+4, dylibTam)
	poner32(d, off+8, 48) // nombre en 188+48 = 236
	copy(d[236:], "/usr/lib/libobjc.A.dylib\x00")

	off += dylibTam
	poner32(d, off, 0xC)
	poner32(d, off+4, dylibTam)
	poner32(d, off+8, 58) // nombre en 212+58 = 270
	copy(d[270:], "/System/Library/Frameworks/UIKit.framework/UIKit\x00")

	// nlist de 32 bits (12 bytes): strx, tipo, sección, descripción, valor.
	simbolos := []struct {
		strx  uint32
		tipo  byte
		valor uint32
	}{
		{1, 0x0E, 0x8000}, // _entrada definido
		{10, 0x00, 0},     // _NSLog
		{17, 0x00, 0},     // _SimboloDesconocido (sin proveedor)
		{37, 0x00, 0},     // _UIApplicationMain
		{56, 0x00, 0},     // _malloc
		{64, 0x00, 0},     // _objc_msgSend
		{78, 0x00, 0},     // _free
	}
	for i, simbolo := range simbolos {
		base := simbolosOff + i*12
		poner32(d, base, simbolo.strx)
		d[base+4] = simbolo.tipo
		poner32(d, base+8, simbolo.valor)
	}

	cadenas := map[int]string{
		1: "_entrada", 10: "_NSLog", 17: "_SimboloDesconocido",
		37: "_UIApplicationMain", 56: "_malloc", 64: "_objc_msgSend", 78: "_free",
	}
	for offset, nombre := range cadenas {
		copy(d[cadenasOff+offset:], nombre+"\x00")
	}

	// Orden determinista (sort.Strings, mayúsculas primero): NSLog(0x3000),
	// Desconocido(0x3008), UIApplicationMain(0x3010), free(0x3018),
	// malloc(0x3020), objc_msgSend(0x3028). Cada trampolina ocupa 8 bytes
	// (SVC enlazado + BX lr).
	programa := []uint32{
		0xE3A00C01, // MOV r0, #0x100
		0xEBFFEBFD, // BL 0x3000 -> _NSLog("Hi")
		0xE3A01C01, // MOV r0, #0x110
		0xE3A02C01, // MOV r1, #0x120
		0xEBFFEC04, // BL 0x3028 -> _objc_msgSend
		0xE3A00010, // MOV r0, #16
		0xEBFFEC00, // BL 0x3020 -> _malloc
		0xEBFFEBFD, // BL 0x3018 -> _free
		0xEBFFEBFA, // BL 0x3010 -> _UIApplicationMain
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

	// IPA propio: ZIP con Payload/Demo.app/Demo. Es un contenedor generado
	// por el proyecto, sin binarios de terceros ni DRM.
	var zipBuf bytes.Buffer
	escritor := zip.NewWriter(&zipBuf)
	entrada, err := escritor.Create("Payload/Demo.app/Demo")
	if err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}
	if _, err := entrada.Write(d); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}
	if err := escritor.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}
	for _, rutaIPA := range []string{
		filepath.Join("testdata", "bin", "demo_dyld.ipa"),
		filepath.Join("web", "bin", "demo_dyld.ipa"),
	} {
		if err := os.MkdirAll(filepath.Dir(rutaIPA), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "genbin:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(rutaIPA, zipBuf.Bytes(), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "genbin:", err)
			os.Exit(1)
		}
		fmt.Printf("%s: %d bytes\n", rutaIPA, zipBuf.Len())
	}

	// B1: app UIKit propia ejecutable (HelloUIKit) en testdata/bin.
	if err := escribirHolaUIKit(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B2: app Contador propia (NSUserDefaults persistente) en testdata/bin.
	if err := escribirContadorApp(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B34: demo web UIKit (JSON de segmentos A32) en web/demos.
	if err := escribirUIKitDemo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B37: segunda escena web (picker + alerta) en web/demos/uikit2.json.
	if err := escribirUIKit2Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B38: tercera escena web (navegación + tabla en scroll) uikit3.json.
	if err := escribirUIKit3Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B39: cuarta escena web (colección + stepper + segmentado).
	if err := escribirUIKit4Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B40: quinta escena web (campo seguro + textview + switch).
	if err := escribirUIKit5Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B41: sexta escena web (tab bar con badge y selección) uikit6.json.
	if err := escribirUIKit6Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B44: séptima escena web (pan gesture recognizer) uikit7.json.
	if err := escribirUIKit7Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B46: octava escena web (tap gesture recognizer) uikit8.json.
	if err := escribirUIKit8Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B48: novena escena web (long-press recognizer) uikit9.json.
	if err := escribirUIKit9Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B50: décima escena web (swipe recognizer) uikit10.json.
	if err := escribirUIKit10Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B52: undécima escena web (progress view) uikit11.json.
	if err := escribirUIKit11Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B54: duodécima escena web (activity indicator) uikit12.json.
	if err := escribirUIKit12Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B55: decimotercera escena web (cuatro recognizers) uikit13.json.
	if err := escribirUIKit13Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B57: decimocuarta escena web (search bar) uikit14.json.
	if err := escribirUIKit14Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B59: decimoquinta escena web (pinch recognizer) uikit15.json.
	if err := escribirUIKit15Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B61: decimosexta escena web (rotation recognizer) uikit16.json.
	if err := escribirUIKit16Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B63: decimoséptima escena web (screen-edge pan) uikit17.json.
	if err := escribirUIKit17Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B65: decimoctava escena web (press recognizer) uikit18.json.
	if err := escribirUIKit18Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B67: decimonovena escena web (page control) uikit19.json.
	if err := escribirUIKit19Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B69: vigésima escena web (toolbar) uikit20.json.
	if err := escribirUIKit20Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B71: vigesimoprimera escena web (pan deshabilitado) uikit21.json.
	if err := escribirUIKit21Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B73: vigesimosegunda escena web (recognizer-view) uikit22.json.
	if err := escribirUIKit22Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B75: vigesimotercera escena web (refresh control) uikit23.json.
	if err := escribirUIKit23Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B77: vigesimocuarta escena web (date picker) uikit24.json.
	if err := escribirUIKit24Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B80: vigesimoquinta escena web (cancels-touches) uikit25.json.
	if err := escribirUIKit25Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B82: vigesimosexta escena web (stack view) uikit26.json.
	if err := escribirUIKit26Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B84: vigesimoséptima escena web (nav bar items) uikit27.json.
	if err := escribirUIKit27Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B86: vigesimoctava escena web (tab bar controller) uikit28.json.
	if err := escribirUIKit28Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B88: vigesimonovena escena web (tap cancels-touches) uikit29.json.
	if err := escribirUIKit29Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B90: trigésima escena web (bar item deshabilitado) uikit30.json.
	if err := escribirUIKit30Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B92: trigésima primera escena web (botón deshabilitado) uikit31.json.
	if err := escribirUIKit31Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B94: trigésima segunda escena web (switch deshabilitado) uikit32.json.
	if err := escribirUIKit32Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B96: trigésima tercera escena web (slider deshabilitado) uikit33.json.
	if err := escribirUIKit33Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B98: trigésima cuarta escena web (stepper deshabilitado) uikit34.json.
	if err := escribirUIKit34Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B100: trigésima quinta escena web (segmentado deshabilitado) uikit35.json.
	if err := escribirUIKit35Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B102: trigésima sexta escena web (page control deshabilitado) uikit36.json.
	if err := escribirUIKit36Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B104: trigésima séptima escena web (search bar deshabilitada) uikit37.json.
	if err := escribirUIKit37Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B106: trigésima octava escena web (picker deshabilitado) uikit38.json.
	if err := escribirUIKit38Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B108: trigésima novena escena web (campo deshabilitado) uikit39.json.
	if err := escribirUIKit39Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B110: cuadragésima escena web (vista de texto deshabilitada) uikit40.json.
	if err := escribirUIKit40Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B112: cuadragésima primera escena web (date picker deshabilitado) uikit41.json.
	if err := escribirUIKit41Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B114: cuadragésima segunda escena web (refresh deshabilitado) uikit42.json.
	if err := escribirUIKit42Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B121: cuadragésima tercera escena web (indicador deshabilitado) uikit43.json.
	if err := escribirUIKit43Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B122: cuadragésima cuarta escena web (progress deshabilitado) uikit44.json.
	if err := escribirUIKit44Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}

	// B134: cuadragésima quinta escena web (pull-to-refresh) uikit45.json.
	if err := escribirUIKit45Demo(); err != nil {
		fmt.Fprintln(os.Stderr, "genbin:", err)
		os.Exit(1)
	}
}
