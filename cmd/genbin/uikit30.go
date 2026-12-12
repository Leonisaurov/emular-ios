// uikit30.go genera la trigésima escena web (B90) como JSON de
// demo (web/demos/uikit30.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y una UIToolbar (20,20,290,40)
// con DOS UIBarButtonItem (initWithTitle:action:, target = el
// propio item; IMPs ARM reales en «metodos» bajo su clase que leen
// title durante el callback y marcan «UNO»/«DOS» vía _NSLog, como
// en B69), fijados con setItems: sobre un NSArray creado por la
// demo (arrayWithObjects:); DESHABILITA el primero con
// setEnabled:0 desde la propia demo — semántica exacta de B89
// (superficie elegida: toolbar B68; la nav bar B83 queda cubierta
// por sus tests B89). Segmentos: 145 pt desde x=20 (seg0
// deshabilitado x∈[20,165), seg1 habilitado x∈[165,310]).
// Reutiliza el mini-ensamblador de helloworld.go y las constantes
// de uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit30.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit30Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	toolbarCls := datos.reservar(4, 4)
	barItemCls := datos.reservar(4, 4)
	arrayCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"initWithTitle:action:", "arrayWithObjects:", "setItems:", "setEnabled:", "title",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selUno := datos.cadena("uno:")
	selDos := datos.cadena("dos:")
	// Constantes NSString {isa, flags, chars, len} para los títulos.
	constante := func(texto string) uint32 {
		cadenaVA := datos.cadena(texto)
		va := datos.reservar(16, 4)
		datos.poner32(va+8, cadenaVA)
		datos.poner32(va+12, uint32(len(texto)))
		return va
	}
	constUno := constante("Uno")
	constDos := constante("Dos")
	strUNO := datos.cadena("UNO") // marca del item Uno (vía _NSLog, B90)
	strDOS := datos.cadena("DOS") // marca del item Dos (vía _NSLog, B90)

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
	crearItem := func(reg uint32, tituloVA, accionVA uint32) {
		allocClase(reg, barItemCls)
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel["initWithTitle:action:"])
		asm.cargarInmediato(2, tituloVA)
		asm.cargarInmediato(3, accionVA)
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
	// Dos items (r6 Uno, r7 Dos) con título/acción.
	crearItem(6, constUno, selUno)
	crearItem(7, constDos, selDos)
	// NSArray creado por la demo: r2=Uno, r3=Dos, pila nil -> r10.
	asm.ajustarSP(4, true)
	asm.moverInmediato(9, 0)
	asm.guardarEnRegistro(9, 13, 0)
	asm.cargarInmediato(0, arrayCls)
	asm.cargarInmediato(1, sel["arrayWithObjects:"])
	asm.moverRegistro(2, 6)
	asm.moverRegistro(3, 7)
	msg()
	asm.ajustarSP(4, false)
	asm.moverRegistro(10, 0)
	desde(5, 10, "setItems:")
	// DESHABILITAR el primero desde la propia demo (B89/B90).
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs de uno:/dos: (B90): leen title durante el callback
	// (r2 = item, puesto por el dispatch en r2) y dejan su marca
	// vía _NSLog. Tras el svc #7 del getter el PC es IMP+0x10
	// (mov r0,r2 + movw/movt r1 + svc #7), con r0 = NSString del
	// título — el test lo lee en ese instante, dentro del IMP
	// (método B42-condiciones/B69).
	impDe := func(etiqueta string, marca uint32) uint32 {
		asm.etiqueta(etiqueta)
		asm.moverRegistro(0, 2)
		asm.cargarInmediato(1, sel["title"])
		asm.emitir(insnSvc7)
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
		"id":      "demo.nucleo.uikit30",
		"bundle":  "demo.nucleo.uikit30",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIBarButtonItem": {"uno:": fmt.Sprintf("0x%x", impUno), "dos:": fmt.Sprintf("0x%x", impDos)},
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
	ruta := filepath.Join("web", "demos", "uikit30.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
