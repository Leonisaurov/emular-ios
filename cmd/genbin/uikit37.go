// uikit37.go genera la trigésima séptima escena web (B104)
// como JSON de demo (web/demos/uikit37.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible y DOS
// UISearchBar disjuntas (20,20,280,44) y (20,90,280,44), cada
// una con texto inicial «Hola» vía setText: (NSString creado
// por la demo con [NSString stringWithUTF8String:], vía
// B56/B75) y un delegate real creado por la demo (clases
// DelegadoUno/DelegadoDos) con searchBar:textDidChange:
// registrado en «metodos» bajo su clase, IMPs ARM reales que
// marcan «UNO»/«DOS» vía _NSLog; DESHABILITA la primera con
// setEnabled:0 desde la propia demo — semántica exacta de B103
// (solo-UISearchBar; en este modelo el tap no enfoca en ningún
// estado, la edición llega por insertText:/deleteBackward:).
// Reutiliza el mini-ensamblador de helloworld.go y las
// constantes de uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit37.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit37Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	searchCls := datos.reservar(4, 4)
	nsCls := datos.reservar(4, 4)
	delegUnoCls := datos.reservar(4, 4)
	delegDosCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"stringWithUTF8String:", "setText:", "setDelegate:", "setEnabled:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	strHola := datos.cadena("Hola") // texto inicial de ambas (setText:, B104)
	strUNO := datos.cadena("UNO")   // marca del delegate de la 1ª (vía _NSLog, B104)
	strDOS := datos.cadena("DOS")   // marca del delegate de la 2ª (vía _NSLog, B104)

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
	crearSearchBar := func(reg, regDeleg, delegCls uint32, y float32) {
		allocClase(reg, searchCls)
		initMarco(reg, 20, y, 280, 44)
		desde(4, reg, "addSubview:")
		// Texto inicial «Hola» como NSString real -> r10; setText:.
		asm.cargarInmediato(0, nsCls)
		asm.cargarInmediato(1, sel["stringWithUTF8String:"])
		asm.cargarInmediato(2, strHola)
		msg()
		asm.moverRegistro(10, 0)
		desde(reg, 10, "setText:")
		// Delegate real creado por la demo y registrado.
		allocClase(regDeleg, delegCls)
		desde(reg, regDeleg, "setDelegate:")
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// SearchBar 1 (20,20,280,44) r6 + delegate r11; searchBar 2
	// (20,90,280,44) r7 + delegate r12.
	crearSearchBar(6, 11, delegUnoCls, 20)
	crearSearchBar(7, 12, delegDosCls, 90)
	// DESHABILITAR la primera desde la propia demo (B103/B104).
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs de searchBar:textDidChange: (B104): marca propia.
	impDe := func(etiqueta string, marca uint32) uint32 {
		asm.etiqueta(etiqueta)
		asm.cargarInmediato(0, marca)
		asm.emitir(0xEF000006) // svc #6 -> _NSLog
		asm.emitir(insnBXLR)
		return asm.va(etiqueta)
	}
	impUno := impDe("unoImp", strUNO)
	impDos := impDe("dosImp", strDOS)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit37",
		"bundle":  "demo.nucleo.uikit37",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"DelegadoUno": {"searchBar:textDidChange:": fmt.Sprintf("0x%x", impUno)},
			"DelegadoDos": {"searchBar:textDidChange:": fmt.Sprintf("0x%x", impDos)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):      "UIWindow",
			fmt.Sprintf("0x%x", searchCls):   "UISearchBar",
			fmt.Sprintf("0x%x", nsCls):       "NSString",
			fmt.Sprintf("0x%x", delegUnoCls): "DelegadoUno",
			fmt.Sprintf("0x%x", delegDosCls): "DelegadoDos",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit37.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
