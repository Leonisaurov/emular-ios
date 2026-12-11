// uikit13.go genera la decimotercera escena web (B55) como JSON de
// demo (web/demos/uikit13.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y CUATRO vistas UIView
// disjuntas (rejilla 2×2 declarada en el código), adjuntando a
// cada una un recognizer distinto creado con
// initWithTarget:action: (target = la ventana creada por la demo
// para los cuatro; acciones en «metodos» con IMPs ARM reales
// distinguibles por dirección y marca _NSLog):
//
//	vista 1 (20,20,130,100):   UIPanGestureRecognizer  alMover:    -> «PAN»
//	vista 2 (170,20,130,100):  UITapGestureRecognizer  alTocar:    -> «TAP»
//	vista 3 (20,140,130,100):  UILongPressGestureRecognizer alPresionar: -> «LP»
//	vista 4 (170,140,130,100): UISwipeGestureRecognizer alDeslizar: -> «SWIPE» (+ setDirection: Right)
//
// Selectores y semántica exactos de B42/B45/B47/B49 (umbral de tap
// y tolerancias declarados en el modelo). Cada IMP lee un getter
// vía svc #7 DURANTE su callback (translationInView: el pan; state
// los demás) — layout fijo de 4 instrucciones hasta el getter
// (mov r0,r2 + cargarInmediato r1 + svc #7), PC tras el retorno =
// IMP+0x10 — y deja su marca distinta vía _NSLog (svc #6), como en
// B43/B44/B46/B48/B50. Reutiliza el mini-ensamblador de
// helloworld.go y las constantes de uikit.go; las escenas
// anteriores y demás fixtures de genbin quedan intactos.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit13.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit13Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	vistaCls := datos.reservar(4, 4)
	panCls := datos.reservar(4, 4)
	tapCls := datos.reservar(4, 4)
	lpCls := datos.reservar(4, 4)
	swipeCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"initWithTarget:action:", "addGestureRecognizer:", "setDirection:",
		"translationInView:", "state",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	strPAN := datos.cadena("PAN")
	strTAP := datos.cadena("TAP")
	strLP := datos.cadena("LP")
	strSWIPE := datos.cadena("SWIPE")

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
	// Vista (r5) + recognizer (r6, temporal hasta adjuntar) con su
	// acción alMover:/alTocar:/alPresionar:/alDeslizar:. Si
	// conDireccion, setDirection: Right (1) antes de adjuntar.
	crearVistaConRecognizers := func(recogCls, accionSel uint32, conDireccion bool, x, y float32) {
		allocClase(5, vistaCls)
		initMarco(5, x, y, 130, 100)
		desde(4, 5, "addSubview:")
		allocClase(6, recogCls)
		asm.moverRegistro(0, 6)
		asm.cargarInmediato(1, sel["initWithTarget:action:"])
		asm.moverRegistro(2, 4)
		asm.cargarInmediato(3, accionSel)
		msg()
		if conDireccion {
			asm.moverRegistro(0, 6)
			asm.cargarInmediato(1, sel["setDirection:"])
			asm.moverInmediato(2, 1) // UISwipeGestureRecognizerDirectionRight
			msg()
		}
		desde(5, 6, "addGestureRecognizer:")
	}
	selAlMover := datos.cadena("alMover:")
	selAlTocar := datos.cadena("alTocar:")
	selAlPresionar := datos.cadena("alPresionar:")
	selAlDeslizar := datos.cadena("alDeslizar:")

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4: target de los cuatro).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Cuatro vistas disjuntas con su recognizer.
	crearVistaConRecognizers(panCls, selAlMover, false, 20, 20)
	crearVistaConRecognizers(tapCls, selAlTocar, false, 170, 20)
	crearVistaConRecognizers(lpCls, selAlPresionar, false, 20, 140)
	crearVistaConRecognizers(swipeCls, selAlDeslizar, true, 170, 140)

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs (B55): cada uno lee su getter durante el callback
	// (r2 = recognizer) y deja su marca vía _NSLog. Tras el svc #7
	// del getter el PC es IMP+0x10 (mov r0,r2 + movw/movt r1 + svc).
	impDe := func(etiqueta string, selGetter, marca uint32) uint32 {
		asm.etiqueta(etiqueta)
		asm.moverRegistro(0, 2)
		asm.cargarInmediato(1, selGetter)
		asm.emitir(insnSvc7)
		asm.cargarInmediato(0, marca)
		asm.emitir(0xEF000006) // svc #6 -> _NSLog
		asm.emitir(insnBXLR)
		return asm.va(etiqueta)
	}
	impPan := impDe("panImp", sel["translationInView:"], strPAN)
	impTap := impDe("tapImp", sel["state"], strTAP)
	impLP := impDe("lpImp", sel["state"], strLP)
	impSwipe := impDe("swipeImp", sel["state"], strSWIPE)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit13",
		"bundle":  "demo.nucleo.uikit13",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIWindow": {
				"alMover:":     fmt.Sprintf("0x%x", impPan),
				"alTocar:":     fmt.Sprintf("0x%x", impTap),
				"alPresionar:": fmt.Sprintf("0x%x", impLP),
				"alDeslizar:":  fmt.Sprintf("0x%x", impSwipe),
			},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):   "UIWindow",
			fmt.Sprintf("0x%x", vistaCls): "UIView",
			fmt.Sprintf("0x%x", panCls):   "UIPanGestureRecognizer",
			fmt.Sprintf("0x%x", tapCls):   "UITapGestureRecognizer",
			fmt.Sprintf("0x%x", lpCls):    "UILongPressGestureRecognizer",
			fmt.Sprintf("0x%x", swipeCls): "UISwipeGestureRecognizer",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit13.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
