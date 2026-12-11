// uikit3.go genera la tercera escena web (B38) como JSON de demo
// (web/demos/uikit3.json): su ARM crea por _objc_msgSend (svc #7)
// una ventana con un UINavigationController (raíz + push de dos VCs
// con barra y título propios, B24) y, dentro de un UIScrollView con
// offset programático (B13), una UITableView multi-sección
// (setSections: de B22) con la selección fijada por
// selectRow:atIndexPath:animated:scrollPosition: tras crear el
// NSIndexPath con indexPathForRow:inSection:. Reutiliza el
// mini-ensamblador de helloworld.go; las escenas B34/B37 quedan
// intactas (este generador solo añade su fichero).
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit3.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit3Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	vcCls := datos.reservar(4, 4)
	navBarCls := datos.reservar(4, 4)
	navItemCls := datos.reservar(4, 4)
	navCtrlCls := datos.reservar(4, 4)
	scrollCls := datos.reservar(4, 4)
	tableCls := datos.reservar(4, 4)
	arrayCls := datos.reservar(4, 4)
	indexPathCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "init", "initWithFrame:", "arrayWithObjects:",
		"setTitle:", "setNavigationItem:", "addSubview:",
		"makeKeyAndVisible", "initWithRootViewController:",
		"pushViewController:animated:", "setContentSize:",
		"setContentOffset:", "setSections:", "indexPathForRow:inSection:",
		"selectRow:atIndexPath:animated:scrollPosition:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	str := map[string]uint32{}
	for _, texto := range []string{
		"Primero", "Segundo",
		"Uno", "Dos", "Tres", "Rojo", "Verde", "Azul",
	} {
		str[texto] = datos.cadena(texto)
	}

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
	arrayDe := func(reg uint32, elems []uint32) {
		asm.cargarInmediato(0, arrayCls)
		asm.cargarInmediato(1, sel["arrayWithObjects:"])
		asm.cargarInmediato(2, elems[0])
		if len(elems) > 1 {
			asm.cargarInmediato(3, elems[1])
		}
		extra := len(elems) - 2
		if extra < 0 {
			extra = 0
		}
		asm.ajustarSP((extra+1)*4, true)
		for i := 0; i < extra; i++ {
			// Scratch r12: r9 guarda la tabla en esta escena y no debe pisarse.
			asm.cargarInmediato(12, elems[2+i])
			asm.guardarEnRegistro(12, 13, uint32(i*4))
		}
		asm.moverInmediato(12, 0)
		asm.guardarEnRegistro(12, 13, uint32(extra*4))
		msg()
		asm.ajustarSP((extra+1)*4, false)
		asm.moverRegistro(reg, 0)
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible.
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()

	// Un VC con su barra (B19) y título: allocs en r6=vc, r8=barra, r9=item.
	crearVC := func(regVC uint32, titulo string) {
		allocClase(regVC, vcCls)
		initMarco(regVC, 0, 0, 320, 480)
		allocClase(8, navBarCls)
		initMarco(8, 0, 0, 320, 44)
		allocClase(9, navItemCls)
		asm.moverRegistro(0, 9)
		asm.cargarInmediato(1, sel["init"])
		msg()
		asm.moverRegistro(0, 9)
		asm.cargarInmediato(1, sel["setTitle:"])
		asm.cargarInmediato(2, str[titulo])
		msg()
		desde(8, 9, "setNavigationItem:")
		desde(regVC, 8, "addSubview:")
	}
	crearVC(6, "Primero")
	crearVC(7, "Segundo")

	// Navegación: raíz vc1 (r6) y push de vc2 (r7), animated=0.
	allocClase(5, navCtrlCls)
	desde(5, 6, "initWithRootViewController:")
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["pushViewController:animated:"])
	asm.moverRegistro(2, 7)
	asm.moverInmediato(3, 0)
	msg()

	// Scroll ancestro (0,120,320,240) con offset programático (0,66).
	allocClase(8, scrollCls)
	initMarco(8, 0, 120, 320, 240)
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["setContentSize:"])
	asm.cargarInmediato(2, bitsF(320))
	asm.cargarInmediato(3, bitsF(600))
	msg()
	asm.moverRegistro(0, 8)
	asm.cargarInmediato(1, sel["setContentOffset:"])
	asm.moverInmediato(2, 0)
	asm.cargarInmediato(3, bitsF(66))
	msg()
	// El scroll cuelga del top VC2 (r7), no de la ventana: la pasada
	// nav pinta el subárbol del top por encima de la base.
	desde(7, 8, "addSubview:")

	// Tabla multi-sección en contenido (0,120,320,600).
	allocClase(9, tableCls)
	initMarco(9, 0, 120, 320, 600)
	arrayDe(10, []uint32{str["Uno"], str["Dos"], str["Tres"]})
	// Guardar la primera sección en r11 vía pila no: se construye la
	// exterior con r10 (sec0) y un segundo array en r8.
	asm.moverRegistro(11, 10)
	arrayDe(10, []uint32{str["Rojo"], str["Verde"], str["Azul"]})
	asm.cargarInmediato(0, arrayCls)
	asm.cargarInmediato(1, sel["arrayWithObjects:"])
	asm.moverRegistro(2, 11)
	asm.moverRegistro(3, 10)
	asm.ajustarSP(4, true)
	asm.moverInmediato(12, 0)
	asm.guardarEnRegistro(12, 13, 0)
	msg()
	asm.ajustarSP(4, false)
	asm.moverRegistro(10, 0)
	asm.moverRegistro(0, 9)
	asm.cargarInmediato(1, sel["setSections:"])
	asm.moverRegistro(2, 10)
	msg()
	// Selección por mensaje: indexPathForRow:1 inSection:1 → selectRow.
	asm.cargarInmediato(0, indexPathCls)
	asm.cargarInmediato(1, sel["indexPathForRow:inSection:"])
	asm.moverInmediato(2, 1)
	asm.moverInmediato(3, 1)
	msg()
	asm.moverRegistro(10, 0)
	asm.moverRegistro(0, 9)
	asm.cargarInmediato(1, sel["selectRow:atIndexPath:animated:scrollPosition:"])
	asm.moverRegistro(2, 10)
	asm.moverInmediato(3, 0)
	msg()
	desde(8, 9, "addSubview:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit3",
		"bundle":  "demo.nucleo.uikit3",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):       "UIWindow",
			fmt.Sprintf("0x%x", vcCls):        "UIView",
			fmt.Sprintf("0x%x", navBarCls):    "UINavigationBar",
			fmt.Sprintf("0x%x", navItemCls):   "UINavigationItem",
			fmt.Sprintf("0x%x", navCtrlCls):   "UINavigationController",
			fmt.Sprintf("0x%x", scrollCls):    "UIScrollView",
			fmt.Sprintf("0x%x", tableCls):     "UITableView",
			fmt.Sprintf("0x%x", arrayCls):     "NSArray",
			fmt.Sprintf("0x%x", indexPathCls): "NSIndexPath",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit3.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
