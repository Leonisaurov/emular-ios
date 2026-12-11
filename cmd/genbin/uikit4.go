// uikit4.go genera la cuarta escena web (B39) como JSON de demo
// (web/demos/uikit4.json): su ARM crea por _objc_msgSend (svc #7)
// una ventana con una UICollectionView multi-sección
// (setCellSections: de B26) seleccionada por mensaje
// (selectItemAtIndexPath:animated:scrollPosition: añadido en esta
// entrega, espejo del selectRow: de B38), un UIStepper a 42 vía
// setValue: y un UISegmentedControl en el segmento 2 vía
// setSelectedSegmentIndex:. Reutiliza el mini-ensamblador de
// helloworld.go; las escenas B34/B37/B38 quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit4.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit4Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	collCls := datos.reservar(4, 4)
	stepperCls := datos.reservar(4, 4)
	segCls := datos.reservar(4, 4)
	arrayCls := datos.reservar(4, 4)
	indexPathCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "arrayWithObjects:",
		"setCellSections:", "indexPathForRow:inSection:",
		"selectItemAtIndexPath:animated:scrollPosition:",
		"setValue:", "setSegmentTitles:", "setSelectedSegmentIndex:",
		"addSubview:", "makeKeyAndVisible",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	str := map[string]uint32{}
	for _, texto := range []string{
		"Uno", "Dos", "Tres", "Cuatro", "Rojo", "Verde",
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
			// Scratch r12: r8/r9 guardan objetos vivos en esta escena.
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

	// Colección multi-sección (20,20,280,180): sec0 de 4, sec1 de 2.
	allocClase(5, collCls)
	initMarco(5, 20, 20, 280, 180)
	arrayDe(8, []uint32{str["Uno"], str["Dos"], str["Tres"], str["Cuatro"]})
	arrayDe(9, []uint32{str["Rojo"], str["Verde"]})
	asm.cargarInmediato(0, arrayCls)
	asm.cargarInmediato(1, sel["arrayWithObjects:"])
	asm.moverRegistro(2, 8)
	asm.moverRegistro(3, 9)
	asm.ajustarSP(4, true)
	asm.moverInmediato(12, 0)
	asm.guardarEnRegistro(12, 13, 0)
	msg()
	asm.ajustarSP(4, false)
	asm.moverRegistro(10, 0)
	desde(5, 10, "setCellSections:")
	// Selección por mensaje: indexPathForRow:1 inSection:1 → «Verde».
	asm.cargarInmediato(0, indexPathCls)
	asm.cargarInmediato(1, sel["indexPathForRow:inSection:"])
	asm.moverInmediato(2, 1)
	asm.moverInmediato(3, 1)
	msg()
	asm.moverRegistro(10, 0)
	desde(5, 10, "selectItemAtIndexPath:animated:scrollPosition:")
	desde(4, 5, "addSubview:")

	// Stepper a 42 (20,220,120,44).
	allocClase(6, stepperCls)
	initMarco(6, 20, 220, 120, 44)
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setValue:"])
	asm.cargarInmediato(2, bitsF(42))
	msg()
	desde(4, 6, "addSubview:")

	// Segmentado (20,300,280,44) en el segmento 2.
	allocClase(7, segCls)
	initMarco(7, 20, 300, 280, 44)
	arrayDe(8, []uint32{str["Uno"], str["Dos"], str["Tres"]})
	desde(7, 8, "setSegmentTitles:")
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["setSelectedSegmentIndex:"])
	asm.moverInmediato(2, 2)
	msg()
	desde(4, 7, "addSubview:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit4",
		"bundle":  "demo.nucleo.uikit4",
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
			fmt.Sprintf("0x%x", collCls):      "UICollectionView",
			fmt.Sprintf("0x%x", stepperCls):   "UIStepper",
			fmt.Sprintf("0x%x", segCls):       "UISegmentedControl",
			fmt.Sprintf("0x%x", arrayCls):     "NSArray",
			fmt.Sprintf("0x%x", indexPathCls): "NSIndexPath",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit4.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
