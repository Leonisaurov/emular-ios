// uikit19.go genera la decimonovena escena web (B67) como JSON de
// demo (web/demos/uikit19.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y un UIPageControl con frame
// (20,20,200,36); fija 5 páginas y la página actual 2 DESDE la
// propia demo (setNumberOfPages:/setCurrentPage:, enteros en r2);
// crea un objeto target (clase propia de la demo) y lo suscribe a
// valueChanged con addTarget:action:forControlEvents: (máscara
// 4096 en [sp]) ANTES de fijar la página actual — el setCurrentPage:
// programático nunca dispara (semántica B66). El IMP de
// «paginaCambiada:» es una rutina ARM real de la demo (campo
// «metodos» en la clase del target) que lee el getter currentPage
// vía svc #7 DURANTE el callback y deja marca «PAGINA» vía _NSLog
// (svc #6 -> Mensajes, como en B43/B44/B46/B48/B50/B57/B59/B61/B63/
// B65). Layout del IMP (fijo, lo usa el test para leer r0 justo
// tras el getter): mov r0,r2 (1) + cargarInmediato r1 (2) + svc #7
// (1) = el PC tras retornar el getter es IMP+0x10, con r0 =
// currentPage en bits enteros. Reutiliza el mini-ensamblador de
// helloworld.go y las constantes de uikit.go; las escenas
// anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit19.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit19Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	paginaCls := datos.reservar(4, 4)
	targetCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"setNumberOfPages:", "setCurrentPage:", "addTarget:action:forControlEvents:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selAccion := datos.cadena("paginaCambiada:")
	selCurrent := datos.cadena("currentPage")
	strPAGINA := datos.cadena("PAGINA") // marca observable del IMP (vía _NSLog, B67)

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
	// UIPageControl (20,20,200,36) hijo de la ventana (r5).
	allocClase(5, paginaCls)
	initMarco(5, 20, 20, 200, 36)
	desde(4, 5, "addSubview:")
	// Target creado por la demo (r6) suscrito a valueChanged ANTES
	// de fijar la página: el setCurrentPage: programático de abajo
	// no debe dispararlo (semántica B66). Máscara 4096 en [sp].
	allocClase(6, targetCls)
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["addTarget:action:forControlEvents:"])
	asm.moverRegistro(2, 6)
	asm.cargarInmediato(3, selAccion)
	asm.ajustarSP(4, true)
	asm.cargarInmediato(9, 4096) // UIControlEventValueChanged
	asm.guardarEnRegistro(9, 13, 0)
	msg()
	asm.ajustarSP(4, false)
	// 5 páginas, página actual 2 (enteros en r2, patrón B66/B33).
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setNumberOfPages:"])
	asm.moverInmediato(2, 5)
	msg()
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setCurrentPage:"])
	asm.moverInmediato(2, 2)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMP de «paginaCambiada:» (B67): lee currentPage durante el
	// callback (r2 = page control, puesto por el dispatch en r2) y
	// deja la marca «PAGINA» vía _NSLog. Tras el svc #7 del getter
	// el PC es IMP+0x10 (mov r0,r2 + movw/movt r1 + svc #7), con
	// r0 = currentPage — el test lee ese registro en ese instante,
	// dentro del IMP (método B42-condiciones/B44/B48/B59/B61/B63/B65).
	asm.etiqueta("paginaImp")
	asm.moverRegistro(0, 2)
	asm.cargarInmediato(1, selCurrent)
	asm.emitir(insnSvc7)
	asm.cargarInmediato(0, strPAGINA)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impPagina := asm.va("paginaImp")

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit19",
		"bundle":  "demo.nucleo.uikit19",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"DelegadoPagina": {"paginaCambiada:": fmt.Sprintf("0x%x", impPagina)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):    "UIWindow",
			fmt.Sprintf("0x%x", paginaCls): "UIPageControl",
			fmt.Sprintf("0x%x", targetCls): "DelegadoPagina",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit19.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
