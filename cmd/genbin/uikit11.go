// uikit11.go genera la undécima escena web (B52) como JSON de demo
// (web/demos/uikit11.json): su ARM crea por _objc_msgSend (svc #7)
// una ventana clave visible y un UIProgressView con frame
// (20,20,280,20), y fija su progreso DESDE la propia demo con
// setProgress:animated: a 0,37 (animated=1: ignorado declarado en
// B51, el valor se fija ya; el float viaja en r2 como en los tests
// B30/B51). Sin IMP ni metodos: el progress view no tiene
// target/action ni eventos (nada que registrar). El borde del
// relleno al 37% de 280 pt es int(0,37×280)=103 px desde el origen
// (x=123), asertable en píxeles exactos con la truncación entera
// declarada en B51. Reutiliza el mini-ensamblador de helloworld.go
// y el campo «clases» del loader; las escenas anteriores y demás
// fixtures de genbin quedan intactos.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit11.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit11Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	progressCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"setProgress:animated:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}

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

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// UIProgressView (20,20,280,20) hijo de la ventana.
	allocClase(6, progressCls)
	initMarco(6, 20, 20, 280, 20)
	desde(4, 6, "addSubview:")
	// Progreso 0,37 fijado por la propia demo (animated=1 ignorado
	// declarado en B51: se fija ya; el float viaja en r2).
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setProgress:animated:"])
	asm.cargarInmediato(2, bitsF(0.37))
	asm.moverInmediato(3, 1) // animated (ignorado declarado)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit11",
		"bundle":  "demo.nucleo.uikit11",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):      "UIWindow",
			fmt.Sprintf("0x%x", progressCls): "UIProgressView",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit11.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
