// uikit10.go genera la décima escena web (B50) como JSON de demo
// (web/demos/uikit10.json): su ARM crea por _objc_msgSend (svc #7)
// una ventana clave visible y una UIView objetivo (20,20,280,280),
// crea un UISwipeGestureRecognizer con initWithTarget:action:
// (target = la propia ventana creada por la demo, acción
// «alDeslizar:»), le configura la dirección Right con
// setDirection: y lo adjunta a la vista con
// addGestureRecognizer: — los selectores y la semántica exactos de
// B49 (umbral longitudinal ≥30 pt, transversal ≤15 pt declarados
// en el modelo). El IMP de «alDeslizar:» es una rutina ARM real de
// la demo (campo «metodos» en UIWindow) que lee el getter state
// vía svc #7 DURANTE el callback y deja marca «SWIPE» vía _NSLog
// (svc #6 -> Mensajes, como en B43/B44/B46/B48). Layout del IMP
// (fijo, lo usa el test para leer r0 justo tras el getter): mov
// r0,r2 (1) + cargarInmediato r1 (2) + svc #7 (1) = el PC tras
// retornar el getter es IMP+0x10, con r0 = estado. Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de uikit.go;
// las escenas B34/B37–B41/B43/B44/B46/B48 quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit10.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit10Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	vistaCls := datos.reservar(4, 4)
	swipeCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"initWithTarget:action:", "setDirection:", "addGestureRecognizer:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selAlDeslizar := datos.cadena("alDeslizar:")
	selState := datos.cadena("state")
	strSWIPE := datos.cadena("SWIPE") // marca observable del IMP (vía _NSLog, B50)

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
	// UISwipeGestureRecognizer: alloc + initWithTarget:action:
	// (target = ventana r4, acción alDeslizar: -> «metodos») +
	// setDirection: Right (máscara 1, semántica B49).
	allocClase(8, swipeCls)
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["initWithTarget:action:"])
	asm.moverRegistro(2, 4)
	asm.cargarInmediato(3, selAlDeslizar)
	msg()
	asm.moverRegistro(8, 0)
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["setDirection:"])
	asm.moverInmediato(2, 1) // UISwipeGestureRecognizerDirectionRight
	msg()
	// Adjuntar el recognizer a la vista objetivo.
	desde(5, 8, "addGestureRecognizer:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMP de «alDeslizar:» (B50): lee state durante el callback
	// (r2 = recognizer, puesto por el dispatch en r2) y deja la
	// marca «SWIPE» vía _NSLog. Tras el svc #7 del getter el PC es
	// IMP+0x10 (mov r0,r2 + movw/movt r1 + svc #7), con r0 =
	// estado — el test lee ese registro en ese instante, dentro
	// del IMP (método B42-condiciones/B44/B46/B48).
	asm.etiqueta("swipeImp")
	asm.moverRegistro(0, 2)
	asm.cargarInmediato(1, selState)
	asm.emitir(insnSvc7)
	asm.cargarInmediato(0, strSWIPE)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impSwipe := asm.va("swipeImp")

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit10",
		"bundle":  "demo.nucleo.uikit10",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIWindow": {"alDeslizar:": fmt.Sprintf("0x%x", impSwipe)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):   "UIWindow",
			fmt.Sprintf("0x%x", vistaCls): "UIView",
			fmt.Sprintf("0x%x", swipeCls): "UISwipeGestureRecognizer",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit10.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
