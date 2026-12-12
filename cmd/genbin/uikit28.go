// uikit28.go genera la vigesimoctava escena web (B86) como JSON
// de demo (web/demos/uikit28.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible, un UITabBarController y
// DOS UIViewController; fija los VCs desde la propia demo con
// setViewControllers: sobre un NSArray creado con
// arrayWithObjects: y selecciona inicialmente el índice 1 con
// setSelectedIndex: — semántica exacta de B85 (la tab bar propia
// perezosa nace en el primer setViewControllers: colgando de la
// ventana visible ya creada, rect (0,436,320,44), segmentos de
// 160 pt). Sin IMPs ni marcas: la evidencia es viewControllers/
// selectedIndex leídos por getters del objeto real y el cambio
// de índice por tap en los segmentos (declarado en B86).
// Reutiliza el mini-ensamblador de helloworld.go y las constantes
// de uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit28.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit28Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	ctrlCls := datos.reservar(4, 4)
	vcCls := datos.reservar(4, 4)
	arrCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "makeKeyAndVisible",
		"arrayWithObjects:", "setViewControllers:", "setSelectedIndex:",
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
	setEntero := func(reg uint32, selector string, valor uint32) {
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel[selector])
		asm.cargarInmediato(2, valor)
		msg()
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4) — primero, para que la
	// tab bar perezosa del controller cuelgue de ella (B85-cond.).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// UITabBarController (r5) y dos UIViewController (r6, r7).
	allocClase(5, ctrlCls)
	allocClase(6, vcCls)
	allocClase(7, vcCls)
	// NSArray con arrayWithObjects: (r2=vc0, r3=vc1, pila=[0]) -> r8.
	asm.cargarInmediato(0, arrCls)
	asm.cargarInmediato(1, sel["arrayWithObjects:"])
	asm.moverRegistro(2, 6)
	asm.moverRegistro(3, 7)
	asm.ajustarSP(8, true)
	asm.moverInmediato(9, 0)
	asm.guardarEnRegistro(9, 13, 0)
	msg()
	asm.ajustarSP(8, false)
	asm.moverRegistro(8, 0)
	// Fijar la lista y seleccionar el índice 1 desde la demo.
	desde(5, 8, "setViewControllers:")
	setEntero(5, "setSelectedIndex:", 1)

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit28",
		"bundle":  "demo.nucleo.uikit28",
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
			fmt.Sprintf("0x%x", ctrlCls): "UITabBarController",
			fmt.Sprintf("0x%x", vcCls):   "UIViewController",
			fmt.Sprintf("0x%x", arrCls):  "NSArray",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit28.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
