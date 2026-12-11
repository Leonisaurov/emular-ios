// uikit2.go genera la segunda escena UIKit (B37) como JSON de demo
// (web/demos/uikit2.json): su ARM crea por _objc_msgSend (svc #7) una
// ventana con un UIPickerView (2 componentes × 3 filas vía
// setComponentTitles:, selección fila 2 del componente 1 vía
// selectRow:inComponent:animated:) y presenta un UIAlertController
// («Aviso») con dos botones cuyo delegate registra IMPs reales
// (campo «metodos» del JSON). Reutiliza el mini-ensamblador de
// helloworld.go; la escena B34 (uikit.go) queda intacta.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit2.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit2Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	pickerCls := datos.reservar(4, 4)
	alertCls := datos.reservar(4, 4)
	delegCls := datos.reservar(4, 4)
	arrayCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "init", "initWithFrame:", "arrayWithObjects:",
		"setComponentTitles:", "selectRow:inComponent:animated:",
		"addSubview:", "makeKeyAndVisible",
		"setAlertTitle:", "setAlertMessage:",
		"setAlertButtonTitles:", "setAlertButtonActions:",
		"setDelegate:", "presentViewController:animated:completion:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	str := map[string]uint32{}
	for _, texto := range []string{
		"Uno", "Dos", "Tres", "Rojo", "Verde", "Azul",
		"Aviso", "Elige una opcion", "Cancelar", "Aceptar",
		"cancelar:", "aceptar:",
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
	// arrayDe: [NSArray arrayWithObjects:e0, e1, ...] con terminador
	// nil en pila; deja el objeto en reg.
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
			asm.cargarInmediato(9, elems[2+i])
			asm.guardarEnRegistro(9, 13, uint32(i*4))
		}
		asm.moverInmediato(9, 0)
		asm.guardarEnRegistro(9, 13, uint32(extra*4))
		msg()
		asm.ajustarSP((extra+1)*4, false)
		asm.moverRegistro(reg, 0)
	}
	desde := func(regObj, regArg uint32, selector string) {
		asm.moverRegistro(0, regObj)
		asm.cargarInmediato(1, sel[selector])
		asm.moverRegistro(2, regArg)
		msg()
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible.
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Picker (20,20,280,216): 2 componentes × 3 filas.
	allocClase(5, pickerCls)
	initMarco(5, 20, 20, 280, 216)
	arrayDe(8, []uint32{str["Uno"], str["Dos"], str["Tres"]})
	arrayDe(9, []uint32{str["Rojo"], str["Verde"], str["Azul"]})
	asm.cargarInmediato(0, arrayCls)
	asm.cargarInmediato(1, sel["arrayWithObjects:"])
	asm.moverRegistro(2, 8)
	asm.moverRegistro(3, 9)
	asm.ajustarSP(4, true)
	asm.moverInmediato(9, 0)
	asm.guardarEnRegistro(9, 13, 0)
	msg()
	asm.ajustarSP(4, false)
	asm.moverRegistro(10, 0)
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setComponentTitles:"])
	asm.moverRegistro(2, 10)
	msg()
	// Selección discriminante: fila 2, componente 1 (animated=0 en pila).
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["selectRow:inComponent:animated:"])
	asm.moverInmediato(2, 2)
	asm.moverInmediato(3, 1)
	asm.ajustarSP(4, true)
	asm.moverInmediato(9, 0)
	asm.guardarEnRegistro(9, 13, 0)
	msg()
	asm.ajustarSP(4, false)
	desde(4, 5, "addSubview:")
	// Alerta (260×180) con delegate e IMPs reales (campo metodos).
	allocClase(6, alertCls)
	initMarco(6, 0, 0, 260, 180)
	allocClase(7, delegCls)
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["init"])
	msg()
	desde(6, 7, "setDelegate:")
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setAlertTitle:"])
	asm.cargarInmediato(2, str["Aviso"])
	msg()
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setAlertMessage:"])
	asm.cargarInmediato(2, str["Elige una opcion"])
	msg()
	arrayDe(8, []uint32{str["Cancelar"], str["Aceptar"]})
	desde(6, 8, "setAlertButtonTitles:")
	arrayDe(8, []uint32{str["cancelar:"], str["aceptar:"]})
	desde(6, 8, "setAlertButtonActions:")
	// Presentar sobre la ventana (animated=1, completion nil en pila).
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["presentViewController:animated:completion:"])
	asm.moverRegistro(2, 6)
	asm.moverInmediato(3, 1)
	asm.ajustarSP(4, true)
	asm.moverInmediato(9, 0)
	asm.guardarEnRegistro(9, 13, 0)
	msg()
	asm.ajustarSP(4, false)

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit2",
		"bundle":  "demo.nucleo.uikit2",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):    "UIWindow",
			fmt.Sprintf("0x%x", pickerCls): "UIPickerView",
			fmt.Sprintf("0x%x", alertCls):  "UIAlertController",
			fmt.Sprintf("0x%x", delegCls):  "DelegadoAlerta",
			fmt.Sprintf("0x%x", arrayCls):  "NSArray",
		},
		"metodos": map[string]map[string]string{
			"DelegadoAlerta": {"cancelar:": "0x7600", "aceptar:": "0x7610"},
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit2.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
