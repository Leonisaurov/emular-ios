// uikit23.go genera la vigesimotercera escena web (B75) como JSON
// de demo (web/demos/uikit23.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y un UIRefreshControl con
// frame (20,20,280,36) hijo de la ventana; crea su título con
// [NSString stringWithUTF8String:] («Actualizando»), se lo fija con
// setAttributedTitle: y lo pone a refrescar con beginRefreshing —
// todo desde la propia demo, semántica exacta de B74 (título
// NSString en el mismo slot; estado refreshing por objeto). Sin
// IMPs ni marcas: la evidencia es el estado leído por getters del
// objeto real creado por la demo (declarado en B75). Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de uikit.go;
// las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit23.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit23Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	refreshCls := datos.reservar(4, 4)
	nsCls := datos.reservar(4, 4) // NSString (receptor de stringWithUTF8String:)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"stringWithUTF8String:", "setAttributedTitle:", "beginRefreshing",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	strTitulo := datos.cadena("Actualizando") // C string para stringWithUTF8String:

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
	// UIRefreshControl (20,20,280,36) hijo de la ventana (r5).
	allocClase(5, refreshCls)
	initMarco(5, 20, 20, 280, 36)
	desde(4, 5, "addSubview:")
	// Título: [NSString stringWithUTF8String:@"Actualizando"] (r6).
	asm.cargarInmediato(0, nsCls)
	asm.cargarInmediato(1, sel["stringWithUTF8String:"])
	asm.cargarInmediato(2, strTitulo)
	msg()
	asm.moverRegistro(6, 0)
	// Fijar el título atribuido y refrescar, desde la demo (B74).
	desde(5, 6, "setAttributedTitle:")
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["beginRefreshing"])
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit23",
		"bundle":  "demo.nucleo.uikit23",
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
			fmt.Sprintf("0x%x", refreshCls): "UIRefreshControl",
			fmt.Sprintf("0x%x", nsCls):      "NSString",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit23.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
