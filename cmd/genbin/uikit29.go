// uikit29.go genera la vigesimonovena escena web (B88) como JSON
// de demo (web/demos/uikit29.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y una vista objetivo PROPIA
// de la demo (clase VistaDemo, 20,20,280,280) con IMPs ARM reales
// de touchesMoved:withEvent:/touchesEnded:withEvent: registrados
// en «metodos» bajo su clase (marcas «VISTA-MOVED»/«VISTA-ENDED»
// vía _NSLog, como B80); crea un UITapGestureRecognizer con
// initWithTarget:action: (target = la ventana creada por la demo,
// acción «alTocar:» con IMP ARM real que marca «TAP»), lo adjunta
// con addGestureRecognizer: a esa vista y fija
// setCancelsTouchesInView:0 desde la propia demo — semántica
// exacta de B87 (tap puro dentro de tolerancia, alcance
// moved/ended; began no entrega a la vista). Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de uikit.go;
// las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit29.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit29Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	vistaCls := datos.reservar(4, 4) // clase propia VistaDemo de la demo (B88)
	tapCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"initWithTarget:action:", "addGestureRecognizer:", "setCancelsTouchesInView:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selAlTocar := datos.cadena("alTocar:")
	strTAP := datos.cadena("TAP")                // marca del IMP del tap (vía _NSLog, B88)
	strVistaMoved := datos.cadena("VISTA-MOVED") // marca touchesMoved de la vista (B88)
	strVistaEnded := datos.cadena("VISTA-ENDED") // marca touchesEnded de la vista (B88)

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
	// Ventana 320×480 clave y visible (r4: target del tap).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Vista propia de la demo (20,20,280,280, clase VistaDemo) (r5).
	allocClase(5, vistaCls)
	initMarco(5, 20, 20, 280, 280)
	desde(4, 5, "addSubview:")
	// UITapGestureRecognizer: alloc + initWithTarget:action:
	// (target = ventana r4, acción alTocar: -> «metodos»).
	allocClase(8, tapCls)
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["initWithTarget:action:"])
	asm.moverRegistro(2, 4)
	asm.cargarInmediato(3, selAlTocar)
	msg()
	asm.moverRegistro(8, 0)
	// Adjuntar el recognizer a la vista de la demo y fijar
	// cancelsTouchesInView=false desde la propia demo (B87/B88).
	desde(5, 8, "addGestureRecognizer:")
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["setCancelsTouchesInView:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMP de «alTocar:» (B88): marca «TAP» vía _NSLog al reconocer.
	asm.etiqueta("tapImp")
	asm.cargarInmediato(0, strTAP)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impTap := asm.va("tapImp")

	// IMPs touches* de la vista propia (B88): marcas distintas por
	// fase vía _NSLog; llegan por el drenado bypass secuencial de
	// B87 (destino = esta vista), tras el IMP del tap en ended y
	// por Paso en moved.
	asm.etiqueta("vistaMovedImp")
	asm.cargarInmediato(0, strVistaMoved)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impMov := asm.va("vistaMovedImp")

	asm.etiqueta("vistaEndedImp")
	asm.cargarInmediato(0, strVistaEnded)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impEnd := asm.va("vistaEndedImp")

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit29",
		"bundle":  "demo.nucleo.uikit29",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIWindow":  {"alTocar:": fmt.Sprintf("0x%x", impTap)},
			"VistaDemo": {"touchesMoved:withEvent:": fmt.Sprintf("0x%x", impMov), "touchesEnded:withEvent:": fmt.Sprintf("0x%x", impEnd)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):   "UIWindow",
			fmt.Sprintf("0x%x", vistaCls): "VistaDemo",
			fmt.Sprintf("0x%x", tapCls):   "UITapGestureRecognizer",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit29.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
