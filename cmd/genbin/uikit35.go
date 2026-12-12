// uikit35.go genera la trigésima quinta escena web (B100) como
// JSON de demo (web/demos/uikit35.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible y DOS
// UISegmentedControl disjuntos (20,20,280,44) y (20,90,280,44),
// cada uno con dos segmentos titulados vía setSegmentTitles:
// (setter propio declarado de B33, con títulos creados por
// [NSString stringWithUTF8String:] como en B33/B75;
// initWithItems:/insertSegmentWithTitle:atIndex: no existen en
// este modelo),
// setSelectedSegmentIndex:0 inicial (programático, sin
// dispatch) y addTarget:action:forControlEvents: (valueChanged
// = 4096 según la superficie B33/B99) apuntando a la ventana
// con acciones «uno:»/«dos:» e IMPs ARM reales en «metodos»
// bajo UIWindow que marcan «UNO»/«DOS» vía _NSLog; DESHABILITA
// el primero con setEnabled:0 desde la propia demo — semántica
// exacta de B99 (solo-UISegmentedControl; el otro queda en su
// defecto true por valor cero). Segmentos de 140 pt desde x=20
// (seg0 [20,160), seg1 [160,300)). Reutiliza el mini-ensamblador
// de helloworld.go y las constantes de uikit.go; las escenas
// anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit35.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit35Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	segCls := datos.reservar(4, 4)
	arrayCls := datos.reservar(4, 4)
	nsCls := datos.reservar(4, 4) // NSString (receptor de stringWithUTF8String:)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"stringWithUTF8String:",
		"arrayWithObjects:", "setSegmentTitles:", "setSelectedSegmentIndex:",
		"addTarget:action:forControlEvents:", "setEnabled:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selUno := datos.cadena("uno:")
	selDos := datos.cadena("dos:")
	// Cadenas C de los títulos: el ARM las convierte a NSString
	// con stringWithUTF8String: (vía B33/B75; claveDeObjeto las
	// resuelve por la cabecera NSKE).
	strUnoTit := datos.cadena("Uno")
	strDosTit := datos.cadena("Dos")
	strUNO := datos.cadena("UNO") // marca del primer segmentado (vía _NSLog, B100)
	strDOS := datos.cadena("DOS") // marca del segundo segmentado (vía _NSLog, B100)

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
	setEntero := func(reg uint32, selector string, valor uint32) {
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel[selector])
		asm.cargarInmediato(2, valor)
		msg()
	}
	// addTarget:action:forControlEvents: target = ventana (r4),
	// máscara valueChanged (4096) en pila.
	addTarget := func(regSeg, accionVA uint32) {
		asm.moverRegistro(0, regSeg)
		asm.cargarInmediato(1, sel["addTarget:action:forControlEvents:"])
		asm.moverRegistro(2, 4)
		asm.cargarInmediato(3, accionVA)
		asm.ajustarSP(4, true)
		asm.cargarInmediato(9, 4096)
		asm.guardarEnRegistro(9, 13, 0)
		msg()
		asm.ajustarSP(4, false)
	}
	crearSegmentado := func(reg uint32, y float32, accionVA uint32) {
		allocClase(reg, segCls)
		initMarco(reg, 20, y, 280, 44)
		desde(4, reg, "addSubview:")
		// Títulos como NSString reales: [NSString
		// stringWithUTF8String:] -> r10 (Uno) y r11 (Dos).
		for _, par := range []struct {
			regTit  uint32
			textoVA uint32
		}{{10, strUnoTit}, {11, strDosTit}} {
			asm.cargarInmediato(0, nsCls)
			asm.cargarInmediato(1, sel["stringWithUTF8String:"])
			asm.cargarInmediato(2, par.textoVA)
			msg()
			asm.moverRegistro(par.regTit, 0)
		}
		// NSArray de títulos: r2=Uno, r3=Dos, pila nil -> r8.
		asm.ajustarSP(4, true)
		asm.moverInmediato(9, 0)
		asm.guardarEnRegistro(9, 13, 0)
		asm.cargarInmediato(0, arrayCls)
		asm.cargarInmediato(1, sel["arrayWithObjects:"])
		asm.moverRegistro(2, 10)
		asm.moverRegistro(3, 11)
		msg()
		asm.ajustarSP(4, false)
		asm.moverRegistro(8, 0)
		desde(reg, 8, "setSegmentTitles:")
		addTarget(reg, accionVA)
		setEntero(reg, "setSelectedSegmentIndex:", 0)
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4: target de ambos segmentados).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Segmentado 1 (20,20,280,44) en r6 y segmentado 2 (20,90,280,44) en r7.
	crearSegmentado(6, 20, selUno)
	crearSegmentado(7, 90, selDos)
	// DESHABILITAR el primero desde la propia demo (B99/B100).
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs de uno:/dos: (B100): marca propia vía _NSLog.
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
		"id":      "demo.nucleo.uikit35",
		"bundle":  "demo.nucleo.uikit35",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIWindow": {"uno:": fmt.Sprintf("0x%x", impUno), "dos:": fmt.Sprintf("0x%x", impDos)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):   "UIWindow",
			fmt.Sprintf("0x%x", segCls):   "UISegmentedControl",
			fmt.Sprintf("0x%x", arrayCls): "NSArray",
			fmt.Sprintf("0x%x", nsCls):    "NSString",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit35.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
