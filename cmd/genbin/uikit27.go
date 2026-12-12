// uikit27.go genera la vigesimoséptima escena web (B84) como JSON
// de demo (web/demos/uikit27.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y una UINavigationBar con
// frame (20,20,320,44); crea DOS UIBarButtonItem con
// initWithTitle:action: (target = el propio item según la
// superficie B68; acciones «izq:»/«der:» con IMPs ARM reales que
// marcan «IZQ»/«DER» vía _NSLog en «metodos» bajo su clase) y los
// fija desde la propia demo con setLeftBarButtonItem: /
// setRightBarButtonItem: sobre la barra — semántica exacta de
// B83 (slots de 60 pt desde cada borde del rect efectivo: en esta
// escena izquierda x∈[20,80), derecha x∈[280,340], centro el
// título). Título y acción viajan como constantes NSString
// {chars,len} (patrón uikit.go). Reutiliza el mini-ensamblador de
// helloworld.go y las constantes de uikit.go; las escenas
// anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit27.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit27Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	navCls := datos.reservar(4, 4)
	itemCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"initWithTitle:action:", "setLeftBarButtonItem:", "setRightBarButtonItem:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	// Constantes NSString {isa, flags, chars, len} (patrón uikit.go).
	constante := func(texto string) uint32 {
		cadenaVA := datos.cadena(texto)
		va := datos.reservar(16, 4)
		datos.poner32(va+8, cadenaVA)
		datos.poner32(va+12, uint32(len(texto)))
		return va
	}
	constIzqTit := constante("Izq")
	constDerTit := constante("Der")
	constIzqAcc := constante("izq:")
	constDerAcc := constante("der:")
	strIZQ := datos.cadena("IZQ") // marca del item izquierdo (vía _NSLog, B84)
	strDER := datos.cadena("DER") // marca del item derecho (vía _NSLog, B84)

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
	// UINavigationBar (20,20,320,44) hija de la ventana (r5).
	allocClase(5, navCls)
	initMarco(5, 20, 20, 320, 44)
	desde(4, 5, "addSubview:")
	// Item izquierdo (r6): alloc + initWithTitle:action:.
	allocClase(6, itemCls)
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["initWithTitle:action:"])
	asm.cargarInmediato(2, constIzqTit)
	asm.cargarInmediato(3, constIzqAcc)
	msg()
	asm.moverRegistro(6, 0)
	// Item derecho (r7): alloc + initWithTitle:action:.
	allocClase(7, itemCls)
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["initWithTitle:action:"])
	asm.cargarInmediato(2, constDerTit)
	asm.cargarInmediato(3, constDerAcc)
	msg()
	asm.moverRegistro(7, 0)
	// Fijar ambos sobre la barra desde la propia demo.
	desde(5, 6, "setLeftBarButtonItem:")
	desde(5, 7, "setRightBarButtonItem:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs de las acciones (B84): marca propia vía _NSLog.
	asm.etiqueta("izqImp")
	asm.cargarInmediato(0, strIZQ)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impIzq := asm.va("izqImp")

	asm.etiqueta("derImp")
	asm.cargarInmediato(0, strDER)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impDer := asm.va("derImp")

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit27",
		"bundle":  "demo.nucleo.uikit27",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIBarButtonItem": {"izq:": fmt.Sprintf("0x%x", impIzq), "der:": fmt.Sprintf("0x%x", impDer)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):  "UIWindow",
			fmt.Sprintf("0x%x", navCls):  "UINavigationBar",
			fmt.Sprintf("0x%x", itemCls): "UIBarButtonItem",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit27.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
