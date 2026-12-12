// uikit21.go genera la vigesimoprimera escena web (B71) como JSON
// de demo (web/demos/uikit21.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y una UIView objetivo
// (20,20,280,280), crea un UIPanGestureRecognizer con
// initWithTarget:action: (target = la propia ventana creada por la
// demo, acción «alMover:»), lo adjunta con addGestureRecognizer: y
// lo DESHABILITA con setEnabled:0 desde la propia demo —
// selectores y semántica exactos de B70 (defecto true; deshabilitado
// no captura). El IMP de «alMover:» es una rutina ARM real de la
// demo (campo «metodos» en UIWindow) que lee translationInView:
// vía svc #7 DURANTE el callback y deja marca «PAN» vía _NSLog
// (svc #6 -> Mensajes, como en B43/B44/B46/B48/B50/B57/B59/B61/B63/
// B65/B67/B69). Layout del IMP (fijo, lo usa el test para leer
// r0/r1 justo tras el getter): mov r0,r2 (1) + cargarInmediato r1
// (2) + svc #7 (1) = el PC tras retornar el getter es IMP+0x10, con
// r0/r1 = translation en bits float32. Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de uikit.go;
// las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit21.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit21Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	vistaCls := datos.reservar(4, 4)
	panCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"initWithTarget:action:", "addGestureRecognizer:", "setEnabled:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selAlMover := datos.cadena("alMover:")
	selTranslation := datos.cadena("translationInView:")
	strPAN := datos.cadena("PAN") // marca observable del IMP (vía _NSLog, B71)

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
	// UIPanGestureRecognizer: alloc + initWithTarget:action:
	// (target = ventana r4, acción alMover: -> «metodos»).
	allocClase(8, panCls)
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["initWithTarget:action:"])
	asm.moverRegistro(2, 4)
	asm.cargarInmediato(3, selAlMover)
	msg()
	asm.moverRegistro(8, 0)
	// Adjuntar el recognizer a la vista objetivo.
	desde(5, 8, "addGestureRecognizer:")
	// Deshabilitarlo desde la propia demo (semántica B70).
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMP de «alMover:» (B71): lee translationInView: durante el
	// callback (r2 = recognizer, puesto por el dispatch en r2) y
	// deja la marca «PAN» vía _NSLog. Tras el svc #7 del getter el
	// PC es IMP+0x10 (mov r0,r2 + movw/movt r1 + svc #7), con
	// r0/r1 = translation en bits — el test lee esos registros en
	// ese instante, dentro del IMP (método B42-condiciones/B44/B48/
	// B59/B61/B63/B65/B67/B69).
	asm.etiqueta("panImp")
	asm.moverRegistro(0, 2)
	asm.cargarInmediato(1, selTranslation)
	asm.emitir(insnSvc7)
	asm.cargarInmediato(0, strPAN)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impPan := asm.va("panImp")

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit21",
		"bundle":  "demo.nucleo.uikit21",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIWindow": {"alMover:": fmt.Sprintf("0x%x", impPan)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):   "UIWindow",
			fmt.Sprintf("0x%x", vistaCls): "UIView",
			fmt.Sprintf("0x%x", panCls):   "UIPanGestureRecognizer",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit21.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
