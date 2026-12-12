// uikit43.go genera la cuadragésima tercera escena web (B121)
// como JSON de demo (web/demos/uikit43.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible y DOS
// UIActivityIndicatorView disjuntos (20,20,80,80) y
// (20,120,80,80) hijos de la ventana (estructura standalone
// que el HLE ya monta desde código demo, como la escena 23/
// B75 para el refresh; B53 no tuvo escena web propia), cada
// uno con su configuración fijada desde la demo SOLO con
// setHidesWhenStopped:1 (superficie B53/B120, reafirma el
// defecto true de obtenerVista) y DESHABILITA el primero con
// setEnabled:0 desde la propia demo, DESPUÉS de fijar ambas
// configuraciones — semántica exacta de B120
// (solo-UIActivityIndicatorView; el otro queda en su defecto
// true por valor cero/perezoso con OcultaAlParar=true al
// crear; en B120 la configuración sigue deshabilitado, pero
// la escena fija primero por orden, declarado). Sin delegate
// ni «metodos»: esta superficie no despacha IMPs para esta
// clase; la evidencia es el getter isAnimating. Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de
// uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit43.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit43Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	indCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"setHidesWhenStopped:", "setEnabled:",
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
	crearIndicador := func(reg uint32, y float32) {
		allocClase(reg, indCls)
		initMarco(reg, 20, y, 80, 80)
		desde(4, reg, "addSubview:")
		// Configuración fijada ANTES de cualquier setEnabled:.
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel["setHidesWhenStopped:"])
		asm.moverInmediato(2, 1)
		msg()
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Indicador 1 (20,20,80,80) r6; indicador 2 (20,120,80,80) r7.
	crearIndicador(6, 20)
	crearIndicador(7, 120)
	// DESHABILITAR el primero DESPUÉS de fijar ambas configuraciones (B120/B121).
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit43",
		"bundle":  "demo.nucleo.uikit43",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls): "UIWindow",
			fmt.Sprintf("0x%x", indCls): "UIActivityIndicatorView",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit43.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
