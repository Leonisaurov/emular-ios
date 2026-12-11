// uikit.go genera la demo web «UIKit» (B34) como JSON de demo
// (web/demos/uikit.json): segmentos crudos A32 que crean por
// _objc_msgSend (svc #7 directo, sin trampolinas dyld) una ventana
// con una UILabel («Hola UIKit»), un UIButton («Pulsa») y un
// UISlider al 25% — los selectores y patrones exactos de los tests
// B2x/B3x. El campo opcional «clases» del formato JSON (loader)
// registra en el HLE los nombres de las clases en esas direcciones
// para que alloc resuelva la clase del receptor. B43: el botón
// «Pulsa» registra addTarget:action:forControlEvents: con la
// ventana como target y un IMP ARM real (campo «metodos») que marca vía _NSLog («PULSADO» en Mensajes, visible en el log del motor, no estado UI).
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	uikitTextoVA = 0x8000
	uikitDatosVA = 0x1000
	insnSvc7     = 0xEF000007 // svc #7 -> _objc_msgSend en el HLE
)

func escribirUIKitDemo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	// Direcciones de clase (identidad del receptor para alloc): el
	// contenido no se lee; el loader las registra por nombre.
	winCls := datos.reservar(4, 4)
	labelCls := datos.reservar(4, 4)
	botonCls := datos.reservar(4, 4)
	sliderCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "setText:", "buttonWithType:",
		"setTitle:forState:", "addSubview:", "makeKeyAndVisible",
		"setMaximumValue:", "setValue:", "addTarget:action:forControlEvents:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selPulsa := datos.cadena("pulsa:")
	// Constantes NSString {isa, flags, chars, len} para los textos.
	constante := func(texto string) uint32 {
		cadenaVA := datos.cadena(texto)
		va := datos.reservar(16, 4)
		datos.poner32(va+8, cadenaVA)
		datos.poner32(va+12, uint32(len(texto)))
		return va
	}
	constHola := constante("Hola UIKit")
	constPulsa := constante("Pulsa")
	strPulsado := datos.cadena("PULSADO") // marca observable del IMP de «Pulsa» (B43, vía _NSLog)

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
	// Etiqueta con texto.
	allocClase(5, labelCls)
	initMarco(5, 20, 20, 280, 40)
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setText:"])
	asm.cargarInmediato(2, constHola)
	msg()
	desde(4, 5, "addSubview:")
	// Botón con título y marco.
	asm.cargarInmediato(0, botonCls)
	asm.cargarInmediato(1, sel["buttonWithType:"])
	asm.moverInmediato(2, 0)
	msg()
	asm.moverRegistro(6, 0)
	initMarco(6, 20, 80, 160, 44)
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setTitle:forState:"])
	asm.cargarInmediato(2, constPulsa)
	asm.moverInmediato(3, 0)
	msg()
	// addTarget: ventana (r4), acción pulsa:, TouchUpInside (64) en pila.
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["addTarget:action:forControlEvents:"])
	asm.moverRegistro(2, 4)
	asm.cargarInmediato(3, selPulsa)
	asm.ajustarSP(4, true)
	asm.moverInmediato(9, 64)
	asm.guardarEnRegistro(9, 13, 0)
	msg()
	asm.ajustarSP(4, false)
	desde(4, 6, "addSubview:")
	// Slider al 25% de su rango 0..100.
	allocClase(7, sliderCls)
	initMarco(7, 20, 140, 280, 32)
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["setMaximumValue:"])
	asm.cargarInmediato(2, bitsF(100))
	msg()
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["setValue:"])
	asm.cargarInmediato(2, bitsF(25))
	msg()
	desde(4, 7, "addSubview:")

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMP de «pulsa:» (B43): deja una marca observable vía _NSLog
	// (svc #6 -> Mensajes del motor) y retorna al evento (bx lr va
	// al stub de fin de evento del HLE).
	asm.etiqueta("pulsaImp")
	asm.cargarInmediato(0, strPulsado)
	asm.emitir(0xEF000006) // svc #6 -> _NSLog
	asm.emitir(insnBXLR)
	impPulsa := asm.va("pulsaImp")

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit",
		"bundle":  "demo.nucleo.uikit",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"UIWindow": {"pulsa:": fmt.Sprintf("0x%x", impPulsa)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):    "UIWindow",
			fmt.Sprintf("0x%x", labelCls):  "UILabel",
			fmt.Sprintf("0x%x", botonCls):  "UIButton",
			fmt.Sprintf("0x%x", sliderCls): "UISlider",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
