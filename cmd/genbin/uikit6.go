// uikit6.go genera la sexta escena web (B41) como JSON de demo
// (web/demos/uikit6.json): su ARM crea por _objc_msgSend (svc #7)
// una ventana con un UITabBar de tres items (B20) con badge «5» en
// el central y la selección fijada en el tercero por mensaje
// (setSelectedItem:), todo con los selectores de los tests B20.
// Reutiliza el mini-ensamblador de helloworld.go; las escenas
// B34/B37/B38/B39/B40 quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit6.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit6Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	tabBarCls := datos.reservar(4, 4)
	tabItemCls := datos.reservar(4, 4)
	arrayCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "initWithTitle:image:tag:",
		"setBadgeValue:", "arrayWithObjects:", "setItems:",
		"setSelectedItem:", "addSubview:", "makeKeyAndVisible",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	str := map[string]uint32{}
	for _, texto := range []string{"Inicio", "Medio", "Fin", "5"} {
		str[texto] = datos.cadena(texto)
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
	// Ventana 320×480 clave y visible.
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()

	// Barra inferior (0,436,320,44).
	allocClase(5, tabBarCls)
	initMarco(5, 0, 436, 320, 44)

	// Tres items initWithTitle:image:tag: (tag en pila), badge en el
	// central. Registros: r6/r7/r8 = items (sobreviven a los msgSend).
	crearItem := func(reg uint32, titulo string, tag uint32) {
		allocClase(reg, tabItemCls)
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel["initWithTitle:image:tag:"])
		asm.cargarInmediato(2, str[titulo])
		asm.moverInmediato(3, 0)
		asm.ajustarSP(4, true)
		asm.moverInmediato(12, tag)
		asm.guardarEnRegistro(12, 13, 0)
		msg()
		asm.ajustarSP(4, false)
	}
	crearItem(6, "Inicio", 0)
	crearItem(7, "Medio", 1)
	crearItem(8, "Fin", 2)
	// Badge «5» en el item central.
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["setBadgeValue:"])
	asm.cargarInmediato(2, str["5"])
	msg()

	// NSArray de items por varargs (r2/r3 + pila) y setItems:.
	asm.cargarInmediato(0, arrayCls)
	asm.cargarInmediato(1, sel["arrayWithObjects:"])
	asm.moverRegistro(2, 6)
	asm.moverRegistro(3, 7)
	asm.ajustarSP(8, true)
	asm.moverRegistro(12, 8)
	asm.guardarEnRegistro(12, 13, 0)
	asm.moverInmediato(12, 0)
	asm.guardarEnRegistro(12, 13, 4)
	msg()
	asm.ajustarSP(8, false)
	asm.moverRegistro(9, 0)
	desde(5, 9, "setItems:")

	// Selección fijada por mensaje: el tercer item.
	desde(5, 8, "setSelectedItem:")
	desde(4, 5, "addSubview:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit6",
		"bundle":  "demo.nucleo.uikit6",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):     "UIWindow",
			fmt.Sprintf("0x%x", tabBarCls):  "UITabBar",
			fmt.Sprintf("0x%x", tabItemCls): "UITabBarItem",
			fmt.Sprintf("0x%x", arrayCls):   "NSArray",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit6.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
