// uikit44.go genera la cuadragésima cuarta escena web (B122)
// como JSON de demo (web/demos/uikit44.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible y DOS
// UIProgressView disjuntos (20,20,280,20) y (20,70,280,20)
// (estructura y primer frame de la escena 11/B52), cada uno
// con progreso inicial 0.25 fijado desde la demo SOLO con
// setProgress:animated: (superficie B51/B119: float en r2 con
// clamp [0,1], animated ignorado declarado) y DESHABILITA el
// primero con setEnabled:0 desde la propia demo DESPUÉS de
// fijar ambos progresos — orden obligado declarado
// (deshabilitar antes bloquearía el propio setter por la
// guarda B119 y el getter leería el defecto 0). Semántica
// exacta de B119 (solo-UIProgressView; el otro queda en su
// defecto true por valor cero). Sin delegate ni «metodos»:
// esta superficie no despacha IMPs para esta clase; la
// evidencia es el getter progress. Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de
// uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit44.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit44Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	progCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"setProgress:animated:", "setEnabled:",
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
	crearProgreso := func(reg uint32, y float32) {
		allocClase(reg, progCls)
		initMarco(reg, 20, y, 280, 20)
		desde(4, reg, "addSubview:")
		// Progreso inicial 0.25 ANTES de cualquier setEnabled:.
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel["setProgress:animated:"])
		asm.cargarInmediato(2, bitsF(0.25))
		asm.moverInmediato(3, 0)
		msg()
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Progress 1 (20,20,280,20) r6; progress 2 (20,70,280,20) r7.
	crearProgreso(6, 20)
	crearProgreso(7, 70)
	// DESHABILITAR el primero DESPUÉS de fijar ambos progresos (B119/B122).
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
		"id":      "demo.nucleo.uikit44",
		"bundle":  "demo.nucleo.uikit44",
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
			fmt.Sprintf("0x%x", progCls): "UIProgressView",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit44.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
