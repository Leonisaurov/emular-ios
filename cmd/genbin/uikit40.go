// uikit40.go genera la cuadragésima escena web (B110)
// como JSON de demo (web/demos/uikit40.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible y DOS
// UITextView disjuntos (20,20,280,120) y (20,170,280,120)
// (multilínea en este modelo: NumeroLineas=-1 desde
// obtenerVista, B28), cada uno con texto inicial «Hola» vía
// setText: (NSString creado por la demo con
// [NSString stringWithUTF8String:], vía B28/B56); DESHABILITA
// la primera con setEnabled:0 desde la propia demo —
// semántica exacta de B109 (solo-UITextView; la otra queda en
// su defecto true por valor cero). Sin delegate: esta
// superficie NO modela delegate de edición de la vista
// (declarado en B109), así que la escena no registra
// «metodos» y su evidencia es el getter de texto. Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de
// uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit40.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit40Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	viewCls := datos.reservar(4, 4)
	nsCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"stringWithUTF8String:", "setText:", "setEnabled:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	strHola := datos.cadena("Hola") // texto inicial de ambas (setText:, B110)

	asm := &ensambladorA32{base: uikitTextoVA, etiquetas: map[string]uint32{}}
	msg := func() { asm.emitir(insnSvc7) }
	allocClase := func(reg, claseVA uint32) {
		asm.cargarInmediato(0, claseVA)
		asm.cargarInmediato(1, sel["alloc"])
		msg()
		asm.moverRegistro(reg, 0)
	}
	initMarco := func(reg uint32, x, y, ancho, alto float32) {
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel["initWithFrame:"])
		asm.cargarInmediato(2, bitsF(x))
		asm.cargarInmediato(3, bitsF(y))
		asm.ajustarSP(8, true)
		asm.cargarInmediato(9, bitsF(ancho))
		asm.guardarEnRegistro(9, 13, 0)
		asm.cargarInmediato(9, bitsF(alto))
		asm.guardarEnRegistro(9, 13, 4)
		msg()
		asm.ajustarSP(8, false)
		asm.moverRegistro(reg, 0)
	}
	desde := func(regObj, regArg uint32, selector string) {
		asm.moverRegistro(0, regObj)
		asm.cargarInmediato(1, sel[selector])
		asm.moverRegistro(2, regArg)
		msg()
	}
	crearVista := func(reg uint32, y float32) {
		allocClase(reg, viewCls)
		initMarco(reg, 20, y, 280, 120)
		desde(4, reg, "addSubview:")
		// Texto inicial «Hola» como NSString real -> r10; setText:.
		asm.cargarInmediato(0, nsCls)
		asm.cargarInmediato(1, sel["stringWithUTF8String:"])
		asm.cargarInmediato(2, strHola)
		msg()
		asm.moverRegistro(10, 0)
		desde(reg, 10, "setText:")
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Vista 1 (20,20,280,120) r6; vista 2 (20,170,280,120) r7.
	crearVista(6, 20)
	crearVista(7, 170)
	// DESHABILITAR la primera desde la propia demo (B109/B110).
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit40",
		"bundle":  "demo.nucleo.uikit40",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):  "UIWindow",
			fmt.Sprintf("0x%x", viewCls): "UITextView",
			fmt.Sprintf("0x%x", nsCls):   "NSString",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit40.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
