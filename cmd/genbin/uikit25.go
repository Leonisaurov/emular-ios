// uikit25.go genera la vigesimoquinta escena web (B80) como JSON
// de demo (web/demos/uikit25.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y una vista objetivo PROPIA
// de la demo (clase VistaDemo, 20,20,280,280) con IMPs ARM reales
// de touchesMoved:withEvent:/touchesEnded:withEvent: registrados
// en «metodos» bajo su clase (marcas «VISTA-MOVED»/«VISTA-ENDED»
// vía _NSLog); crea un UIPanGestureRecognizer con
// initWithTarget:action: (target = la ventana creada por la demo,
// acción «alMover:»), lo adjunta con addGestureRecognizer: a esa
// vista y fija setCancelsTouchesInView:0 desde la propia demo —
// semántica exacta de B79 (solo pan puro, moved/ended, drenado
// secuencial a la vista destino). El IMP de «alMover:» lee
// translationInView: vía svc #7 DURANTE el callback y marca
// «PAN» vía _NSLog (svc #6 -> Mensajes, como en
// B43/B44/B46/B48/B50/B57/B59/B61/B63/B65/B67/B69/B71). Layout del
// IMP del pan (fijo, lo usa el test): mov r0,r2 + movw/movt r1 +
// svc #7 = el PC tras retornar el getter es IMP+0x10, con
// r0/r1 = translation en bits. Reutiliza el mini-ensamblador de
// helloworld.go y las constantes de uikit.go; las escenas
// anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit25.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit25Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	vistaCls := datos.reservar(4, 4) // clase propia VistaDemo de la demo (B80)
	panCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"initWithTarget:action:", "addGestureRecognizer:", "setCancelsTouchesInView:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selAlMover := datos.cadena("alMover:")
	selTranslation := datos.cadena("translationInView:")
	strPAN := datos.cadena("PAN")                // marca del IMP del pan (vía _NSLog, B80)
	strVistaMoved := datos.cadena("VISTA-MOVED") // marca del touchesMoved de la vista (B80)
	strVistaEnded := datos.cadena("VISTA-ENDED") // marca del touchesEnded de la vista (B80)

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
	// Vista propia de la demo (20,20,280,280, clase VistaDemo) (r5).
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
	// Adjuntar el recognizer a la vista de la demo y fijar
	// cancelsTouchesInView=false desde la propia demo (B79/B80).
	desde(5, 8, "addGestureRecognizer:")
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["setCancelsTouchesInView:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMP de «alMover:» (B80): lee translationInView: durante el
	// callback (r2 = recognizer, puesto por el dispatch en r2) y
	// deja la marca «PAN» vía _NSLog. Tras el svc #7 del getter el
	// PC es IMP+0x10 (mov r0,r2 + movw/movt r1 + svc #7), con
	// r0/r1 = translation en bits — el test lee esos registros en
	// ese instante, dentro del IMP (método B42-condiciones/B44/…)
	asm.etiqueta("panImp")
	asm.moverRegistro(0, 2)
	asm.cargarInmediato(1, selTranslation)
	asm.emitir(insnSvc7)
	asm.cargarInmediato(0, strPAN)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impPan := asm.va("panImp")

	// IMPs touches* de la vista propia (B80): marcas distintas por
	// fase vía _NSLog. Llegan por el drenado bypass secuencial de
	// B79 (destino = esta vista, su clase VistaDemo), tras el IMP
	// del recognizer de cada fase moved/ended.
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
		"id":      "demo.nucleo.uikit25",
		"bundle":  "demo.nucleo.uikit25",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIWindow":  {"alMover:": fmt.Sprintf("0x%x", impPan)},
			"VistaDemo": {"touchesMoved:withEvent:": fmt.Sprintf("0x%x", impMov), "touchesEnded:withEvent:": fmt.Sprintf("0x%x", impEnd)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):   "UIWindow",
			fmt.Sprintf("0x%x", vistaCls): "VistaDemo",
			fmt.Sprintf("0x%x", panCls):   "UIPanGestureRecognizer",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit25.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
