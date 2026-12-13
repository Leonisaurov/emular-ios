// uikit45.go genera la cuadragésima quinta escena web (B134)
// como JSON de demo (web/demos/uikit45.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible, un
// UIScrollView (0,0,320,240) con contenido desplazable en Y
// vía setContentSize: 320×600 (superficie B13, misma que fija
// la escena 3) hijo de la ventana, y un UIRefreshControl
// (20,20,200,36) ADJUNTO al scroll por jerarquía real
// (addSubview: con Padre==scroll, como fija el adjunto B115 —
// NO standalone de ventana como en la escena 42/B114—) con
// título «Actualizando» fijado desde la demo vía
// setAttributedTitle: (NSString creado por la demo con
// [NSString stringWithUTF8String:], superficie B74). Sin
// delegate ni «metodos»: la evidencia es el getter
// isRefreshing ante el gesto pull (umbral 60 estricto,
// B115). Reutiliza el mini-ensamblador de helloworld.go y las
// constantes de uikit.go; las escenas anteriores quedan
// intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit45.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit45Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	scrollCls := datos.reservar(4, 4)
	refreshCls := datos.reservar(4, 4)
	nsCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"setContentSize:", "stringWithUTF8String:", "setAttributedTitle:",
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
	// Scroll (0,0,320,240) r8 hijo de la ventana, contenido 320×600.
	allocClase(8, scrollCls)
	initMarco(8, 0, 0, 320, 240)
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["setContentSize:"])
	asm.cargarInmediato(2, bitsF(320))
	asm.cargarInmediato(3, bitsF(600))
	msg()
	desde(4, 8, "addSubview:")
	// Refresh (20,20,200,36) r6 ADJUNTO al scroll (Padre==r8).
	allocClase(6, refreshCls)
	initMarco(6, 20, 20, 200, 36)
	desde(8, 6, "addSubview:")
	// Título «Actualizando» como NSString real -> r10.
	asm.cargarInmediato(0, nsCls)
	asm.cargarInmediato(1, sel["stringWithUTF8String:"])
	asm.cargarInmediato(2, strTitulo)
	msg()
	asm.moverRegistro(10, 0)
	desde(6, 10, "setAttributedTitle:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit45",
		"bundle":  "demo.nucleo.uikit45",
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
			fmt.Sprintf("0x%x", scrollCls):  "UIScrollView",
			fmt.Sprintf("0x%x", refreshCls): "UIRefreshControl",
			fmt.Sprintf("0x%x", nsCls):      "NSString",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit45.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
