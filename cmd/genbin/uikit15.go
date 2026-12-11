// uikit15.go genera la decimoquinta escena web (B59) como JSON de
// demo (web/demos/uikit15.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y una UIView objetivo
// (20,20,280,280), crea un UIPinchGestureRecognizer con
// initWithTarget:action: (target = la propia ventana creada por la
// demo, acción «alPellizcar:») y lo adjunta a la vista con
// addGestureRecognizer: — los selectores y la semántica exactos de
// B58 (began al segundo dedo, scale = distancia actual/inicial
// leído vía getter scale durante el callback, ended libera ambos
// dedos). El IMP de «alPellizcar:» es una rutina ARM real de la
// demo (campo «metodos» en UIWindow) que lee scale vía svc #7
// DURANTE el callback y deja marca «PINCH» vía _NSLog (svc #6 ->
// Mensajes, como en B43/B44/B46/B48/B50/B57). Layout del IMP (fijo,
// lo usa el test para leer r0 justo tras el getter): mov r0,r2 (1)
// + cargarInmediato r1 (2) + svc #7 (1) = el PC tras retornar el
// getter es IMP+0x10, con r0 = scale vigente en bits float32.
// Reutiliza el mini-ensamblador de helloworld.go y las constantes
// de uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit15.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit15Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	vistaCls := datos.reservar(4, 4)
	pinchCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"initWithTarget:action:", "addGestureRecognizer:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selAlPellizcar := datos.cadena("alPellizcar:")
	selScale := datos.cadena("scale")
	strPINCH := datos.cadena("PINCH") // marca observable del IMP (vía _NSLog, B59)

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
	// Ventana 320×480 clave y visible (r4: target del recognizer).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Vista objetivo (20,20,280,280) hija de la ventana.
	allocClase(5, vistaCls)
	initMarco(5, 20, 20, 280, 280)
	desde(4, 5, "addSubview:")
	// UIPinchGestureRecognizer: alloc + initWithTarget:action:
	// (target = ventana r4, acción alPellizcar: -> «metodos»).
	allocClase(8, pinchCls)
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["initWithTarget:action:"])
	asm.moverRegistro(2, 4)
	asm.cargarInmediato(3, selAlPellizcar)
	msg()
	asm.moverRegistro(8, 0)
	// Adjuntar el recognizer a la vista objetivo.
	desde(5, 8, "addGestureRecognizer:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMP de «alPellizcar:» (B59): lee scale durante el callback
	// (r2 = recognizer, puesto por el dispatch en r2) y deja la
	// marca «PINCH» vía _NSLog. Tras el svc #7 del getter el PC es
	// IMP+0x10 (mov r0,r2 + movw/movt r1 + svc #7), con r0 = scale
	// en bits — el test lee ese registro en ese instante, dentro
	// del IMP (método B42-condiciones/B44/B48).
	asm.etiqueta("pinchImp")
	asm.moverRegistro(0, 2)
	asm.cargarInmediato(1, selScale)
	asm.emitir(insnSvc7)
	asm.cargarInmediato(0, strPINCH)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impPinch := asm.va("pinchImp")

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit15",
		"bundle":  "demo.nucleo.uikit15",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIWindow": {"alPellizcar:": fmt.Sprintf("0x%x", impPinch)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):   "UIWindow",
			fmt.Sprintf("0x%x", vistaCls): "UIView",
			fmt.Sprintf("0x%x", pinchCls): "UIPinchGestureRecognizer",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit15.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
