// uikit5.go genera la quinta escena web (B40) como JSON de demo
// (web/demos/uikit5.json): su ARM crea por _objc_msgSend (svc #7)
// una ventana con un UITextField con texto fijado por setText: y
// secureTextEntry activado (B31: el modelo conserva el texto y el
// pintado enmascara), un UITextView multilínea de dos líneas por
// setText: (B28) y un UISwitch encendido por setOn:animated: (B15).
// Reutiliza el mini-ensamblador de helloworld.go; las escenas
// B34/B37/B38/B39 quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit5.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit5Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	fieldCls := datos.reservar(4, 4)
	textViewCls := datos.reservar(4, 4)
	switchCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "setText:", "setSecureTextEntry:",
		"setOn:animated:", "addSubview:", "makeKeyAndVisible",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	// Constantes NSString {isa, flags, chars, len} para cada texto.
	constante := func(texto string) uint32 {
		cadenaVA := datos.cadena(texto)
		va := datos.reservar(16, 4)
		datos.poner32(va+8, cadenaVA)
		datos.poner32(va+12, uint32(len(texto)))
		return va
	}
	constSecreto := constante("Secreto")
	constMultilinea := constante("Primera linea\nSegunda linea")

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
	// Ventana 320×480 clave y visible.
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()

	// Campo de texto seguro (20,20,280,36): texto + secure on.
	allocClase(5, fieldCls)
	initMarco(5, 20, 20, 280, 36)
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setText:"])
	asm.cargarInmediato(2, constSecreto)
	msg()
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setSecureTextEntry:"])
	asm.moverInmediato(2, 1)
	msg()
	desde(4, 5, "addSubview:")

	// TextView multilínea (20,80,280,80) con dos líneas explícitas.
	allocClase(6, textViewCls)
	initMarco(6, 20, 80, 280, 80)
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setText:"])
	asm.cargarInmediato(2, constMultilinea)
	msg()
	desde(4, 6, "addSubview:")

	// Switch encendido (20,200,102,62), geometría de B15.
	allocClase(7, switchCls)
	initMarco(7, 20, 200, 102, 62)
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["setOn:animated:"])
	asm.moverInmediato(2, 1)
	asm.moverInmediato(3, 0)
	msg()
	desde(4, 7, "addSubview:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit5",
		"bundle":  "demo.nucleo.uikit5",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):      "UIWindow",
			fmt.Sprintf("0x%x", fieldCls):    "UITextField",
			fmt.Sprintf("0x%x", textViewCls): "UITextView",
			fmt.Sprintf("0x%x", switchCls):   "UISwitch",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit5.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
