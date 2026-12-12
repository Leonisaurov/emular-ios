// uikit20.go genera la vigésima escena web (B69) como JSON de
// demo (web/demos/uikit20.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y un UIToolbar con frame
// (20,20,290,40); crea CUATRO UIBarButtonItem con
// initWithTitle:action: (target = el propio item según la
// superficie declarada de B68; el cuarto, sin acción) con acciones
// distintas registradas en «metodos» con IMPs ARM reales que leen
// el getter title durante el callback y dejan marca _NSLog
// («UNO»/«DOS»/«TRES»); los reúne en un NSArray creado por la
// propia demo (arrayWithObjects:) y lo fija con setItems: —
// semántica exacta de B68 (reparto entero por segmentos, el último
// absorbe el resto). Layout de cada IMP (fijo, lo usa el test para
// leer r0 justo tras el getter): mov r0,r2 (1) + cargarInmediato
// r1 (2) + svc #7 (1) = el PC tras retornar el getter es IMP+0x10,
// con r0 = NSString del título. Reutiliza el mini-ensamblador de
// helloworld.go y las constantes de uikit.go; las escenas
// anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit20.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit20Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	toolbarCls := datos.reservar(4, 4)
	barItemCls := datos.reservar(4, 4)
	arrayCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"initWithTitle:action:", "arrayWithObjects:", "setItems:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selUno := datos.cadena("uno:")
	selDos := datos.cadena("dos:")
	selTres := datos.cadena("tres:")
	selTitle := datos.cadena("title")
	strUNO := datos.cadena("UNO")
	strDOS := datos.cadena("DOS")
	strTRES := datos.cadena("TRES")
	// Constantes NSString {isa, flags, chars, len} (patrón uikit.go).
	constante := func(texto string) uint32 {
		cadenaVA := datos.cadena(texto)
		va := datos.reservar(16, 4)
		datos.poner32(va+8, cadenaVA)
		datos.poner32(va+12, uint32(len(texto)))
		return va
	}
	constUno := constante("Uno")
	constDos := constante("Dos")
	constTres := constante("Tres")
	constCuatro := constante("Cuatro")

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
	// UIBarButtonItem en `reg` con título/acción por constante
	// (accionVA=0 ⇒ sin acción, el cuarto item).
	crearItem := func(reg uint32, tituloVA, accionVA uint32) {
		allocClase(reg, barItemCls)
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel["initWithTitle:action:"])
		asm.cargarInmediato(2, tituloVA)
		if accionVA == 0 {
			asm.moverInmediato(3, 0)
		} else {
			asm.cargarInmediato(3, accionVA)
		}
		msg()
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// UIToolbar (20,20,290,40) hijo de la ventana (r5).
	allocClase(5, toolbarCls)
	initMarco(5, 20, 20, 290, 40)
	desde(4, 5, "addSubview:")
	// Cuatro items (r6..r9 no: se reutiliza r6..r8 y el cuarto en r9
	// vía la pila del array; ver el array abajo), tres con acción y
	// el cuarto sin acción (declarado en B68).
	crearItem(6, constUno, selUno)
	crearItem(7, constDos, selDos)
	crearItem(8, constTres, selTres)
	allocClase(9, barItemCls)
	asm.moverRegistro(0, 9)
	asm.cargarInmediato(1, sel["initWithTitle:action:"])
	asm.cargarInmediato(2, constCuatro)
	asm.moverInmediato(3, 0) // sin acción
	msg()
	// NSArray creado por la demo: r2=item0, r3=item1, pila: item2,
	// item3, nil. El resultado queda en r0 → r10 para setItems:.
	asm.ajustarSP(12, true)
	asm.guardarEnRegistro(8, 13, 0)
	asm.guardarEnRegistro(9, 13, 4)
	asm.moverInmediato(9, 0)
	asm.guardarEnRegistro(9, 13, 8)
	asm.cargarInmediato(0, arrayCls)
	asm.cargarInmediato(1, sel["arrayWithObjects:"])
	asm.moverRegistro(2, 6)
	asm.moverRegistro(3, 7)
	msg()
	asm.ajustarSP(12, false)
	asm.moverRegistro(10, 0)
	desde(5, 10, "setItems:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs de uno:/dos:/tres: (B69): leen title durante el callback
	// (r2 = item, puesto por el dispatch en r2) y dejan su marca
	// vía _NSLog. Tras el svc #7 del getter el PC es IMP+0x10 (mov
	// r0,r2 + movw/movt r1 + svc #7), con r0 = NSString del título
	// — el test lo lee en ese instante, dentro del IMP (método
	// B42-condiciones/B44/B46/B48/B59/B61/B63/B65/B67).
	impDe := func(etiqueta string, marca uint32) uint32 {
		asm.etiqueta(etiqueta)
		asm.moverRegistro(0, 2)
		asm.cargarInmediato(1, selTitle)
		asm.emitir(insnSvc7)
		asm.cargarInmediato(0, marca)
		asm.emitir(0xEF000006) // svc #6 -> _NSLog
		asm.emitir(insnBXLR)
		return asm.va(etiqueta)
	}
	impUno := impDe("unoImp", strUNO)
	impDos := impDe("dosImp", strDOS)
	impTres := impDe("tresImp", strTRES)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit20",
		"bundle":  "demo.nucleo.uikit20",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIBarButtonItem": {
				"uno:":  fmt.Sprintf("0x%x", impUno),
				"dos:":  fmt.Sprintf("0x%x", impDos),
				"tres:": fmt.Sprintf("0x%x", impTres),
			},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):     "UIWindow",
			fmt.Sprintf("0x%x", toolbarCls): "UIToolbar",
			fmt.Sprintf("0x%x", barItemCls): "UIBarButtonItem",
			fmt.Sprintf("0x%x", arrayCls):   "NSArray",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit20.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
