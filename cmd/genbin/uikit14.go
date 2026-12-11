// uikit14.go genera la decimocuarta escena web (B57) como JSON de
// demo (web/demos/uikit14.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y una UISearchBar con frame
// (20,20,280,36); crea un objeto delegate (clase propia de la demo)
// y lo registra con setDelegate: ANTES de fijar texto, fija el
// placeholder («Buscar») con setPlaceholder: y el texto inicial
// («Hola») con setText: — todo desde la propia demo (el setText:
// programático nunca dispara el delegate, semántica B56: la escena
// carga sin marcas). El IMP de searchBar:textDidChange: es una
// rutina ARM real de la demo (campo «metodos» en la clase del
// delegate) que lee el getter text vía svc #7 DURANTE el callback
// y deja marca «BUSCADO» vía _NSLog (svc #6 -> Mensajes, como en
// B43/B44/B46/B48/B50). Layout del IMP (fijo, lo usa el test para
// leer r0 justo tras el getter): mov r0,r2 (1) + cargarInmediato
// r1 (2) + svc #7 (1) = el PC tras retornar el getter es IMP+0x10,
// con r0 = NSString del texto vigente. Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de uikit.go;
// las escenas anteriores y demás fixtures de genbin quedan intactos.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit14.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit14Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	buscadorCls := datos.reservar(4, 4)
	delegadoCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"setDelegate:", "setPlaceholder:", "setText:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selText := datos.cadena("text")
	strBUSCADO := datos.cadena("BUSCADO") // marca observable del IMP (vía _NSLog, B57)
	// Constantes NSString {isa, flags, chars, len} (patrón uikit.go).
	constante := func(texto string) uint32 {
		cadenaVA := datos.cadena(texto)
		va := datos.reservar(16, 4)
		datos.poner32(va+8, cadenaVA)
		datos.poner32(va+12, uint32(len(texto)))
		return va
	}
	constBuscar := constante("Buscar")
	constHola := constante("Hola")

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
	// UISearchBar (20,20,280,36) hija de la ventana (r5).
	allocClase(5, buscadorCls)
	initMarco(5, 20, 20, 280, 36)
	desde(4, 5, "addSubview:")
	// Delegate creado por la demo (r6) y registrado ANTES del texto:
	// el setText: programático posterior no debe dispararlo (B56).
	allocClase(6, delegadoCls)
	desde(5, 6, "setDelegate:")
	// Placeholder y texto inicial desde la propia demo (las
	// constantes NSString viajan como direcciones en r2).
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setPlaceholder:"])
	asm.cargarInmediato(2, constBuscar)
	msg()
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setText:"])
	asm.cargarInmediato(2, constHola)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMP de searchBar:textDidChange: (B57): lee text de la search
	// bar en r2 vía svc #7 durante el callback y deja la marca
	// «BUSCADO» vía _NSLog. Tras el svc #7 del getter el PC es
	// IMP+0x10 (mov r0,r2 + movw/movt r1 + svc #7), con r0 =
	// NSString del texto vigente — el test lee ese registro en ese
	// instante, dentro del IMP (método B42-condiciones/B44/B56).
	asm.etiqueta("buscadorImp")
	asm.moverRegistro(0, 2)
	asm.cargarInmediato(1, selText)
	asm.emitir(insnSvc7)
	asm.cargarInmediato(0, strBUSCADO)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impBuscador := asm.va("buscadorImp")

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit14",
		"bundle":  "demo.nucleo.uikit14",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"DelegadoBusqueda": {"searchBar:textDidChange:": fmt.Sprintf("0x%x", impBuscador)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):      "UIWindow",
			fmt.Sprintf("0x%x", buscadorCls): "UISearchBar",
			fmt.Sprintf("0x%x", delegadoCls): "DelegadoBusqueda",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit14.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
