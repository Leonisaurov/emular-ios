// uikit26.go genera la vigesimosexta escena web (B82) como JSON
// de demo (web/demos/uikit26.json): su ARM crea por _objc_msgSend
// (svc #7) una ventana clave visible y un UIStackView con frame
// (20,20,300,320), le fija setAxis:0 (vertical) y
// setSpacing:10 desde la propia demo, crea TRES subvistas
// hermanas y las añade en orden con addArrangedSubview: (el
// layout por franjas de B81 las reparte (20,20,300,100),
// (20,130,300,100) y (20,240,300,100)); una cuarta vista se
// añade a la ventana con addSubview: pero NO como arranged
// (control: conserva el frame que la demo le fijó, (10,420,100,40),
// intacto) — semántica exacta de B81. Sin IMPs ni marcas: la
// evidencia es el frame leído por getter de cada subvista real
// creada por la demo (declarado en B82). Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de uikit.go;
// las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit26.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit26Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	stackCls := datos.reservar(4, 4)
	vistaCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"setAxis:", "setSpacing:", "addArrangedSubview:",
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
	// UIStackView (20,20,300,320) hijo de la ventana (r5), fijado
	// por la demo: axis 0 (vertical) y spacing 10 (B81).
	allocClase(5, stackCls)
	initMarco(5, 20, 20, 300, 320)
	desde(4, 5, "addSubview:")
	setEntero(5, "setAxis:", 0)
	setEntero(5, "setSpacing:", 10)
	// Tres subvistas hermanas añadidas EN ORDEN como arranged.
	for _, reg := range []uint32{6, 7, 8} {
		allocClase(reg, vistaCls)
		initMarco(reg, 1, 1, 10, 10)
		desde(5, reg, "addArrangedSubview:")
	}
	// Cuarta vista de control (r9): hija de la ventana por
	// addSubview: pero NO arranged; conserva su frame (10,420,100,40).
	allocClase(9, vistaCls)
	initMarco(9, 10, 420, 100, 40)
	desde(4, 9, "addSubview:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit26",
		"bundle":  "demo.nucleo.uikit26",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):   "UIWindow",
			fmt.Sprintf("0x%x", stackCls): "UIStackView",
			fmt.Sprintf("0x%x", vistaCls): "UIView",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit26.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
