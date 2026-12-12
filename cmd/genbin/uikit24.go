// uikit24.go genera la vigesimocuarta escena web (B77) como JSON
// de demo (web/demos/uikit24.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y DOS UIDatePicker con frame
// hijos de la ventana: el primero fijado desde la propia demo con
// setDatePickerMode:3 (CountDownTimer) y
// setCountDownDuration:3600; el segundo SIN fijar, en los defectos
// B76 (modo 0, duración 0) — semántica exacta de B76. Sin IMPs ni
// marcas: la evidencia es el estado leído por getters de ambos
// objetos reales creados por la demo (declarado en B77). Reutiliza
// el mini-ensamblador de helloworld.go y las constantes de
// uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit24.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit24Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	dateCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"setDatePickerMode:", "setCountDownDuration:",
	} {
		sel[nombre] = datos.cadena(nombre)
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
	setEntero := func(reg uint32, selector string, valor uint32) {
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel[selector])
		asm.cargarInmediato(2, valor)
		msg()
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Primer UIDatePicker (20,20,280,100) fijado por la demo (r5):
	// modo 3 (CountDownTimer) y duración 3600 (B76).
	allocClase(5, dateCls)
	initMarco(5, 20, 20, 280, 100)
	desde(4, 5, "addSubview:")
	setEntero(5, "setDatePickerMode:", 3)
	setEntero(5, "setCountDownDuration:", 3600)
	// Segundo UIDatePicker (20,140,280,100) SIN fijar (r6): queda
	// en los defectos B76 (modo 0, duración 0).
	allocClase(6, dateCls)
	initMarco(6, 20, 140, 280, 100)
	desde(4, 6, "addSubview:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit24",
		"bundle":  "demo.nucleo.uikit24",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):  "UIWindow",
			fmt.Sprintf("0x%x", dateCls): "UIDatePicker",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit24.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
