// uikit31.go genera la trigésima primera escena web (B92) como
// JSON de demo (web/demos/uikit31.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible y DOS
// UIButton con frames disjuntos (20,20,140,44) y (180,20,140,44),
// cada uno con addTarget:action:forControlEvents: (touchUpInside
// = 64) apuntando a la ventana con acciones «uno:»/«dos:» e IMPs
// ARM reales en «metodos» bajo UIWindow que marcan «UNO»/«DOS»
// vía _NSLog; DESHABILITA el primero con setEnabled:0 desde la
// propia demo — semántica exacta de B91 (solo-UIButton; el otro
// queda en su defecto true por valor cero). Reutiliza el
// mini-ensamblador de helloworld.go y las constantes de uikit.go;
// las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit31.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit31Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	botonCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"buttonWithType:", "addTarget:action:forControlEvents:", "setEnabled:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selUno := datos.cadena("uno:")
	selDos := datos.cadena("dos:")
	strUNO := datos.cadena("UNO") // marca del primer botón (vía _NSLog, B92)
	strDOS := datos.cadena("DOS") // marca del segundo botón (vía _NSLog, B92)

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
	// addTarget:action:forControlEvents: con target = ventana (r4)
	// y máscara touchUpInside (64) en pila.
	addTarget := func(regBoton, accionVA uint32) {
		asm.moverRegistro(0, regBoton)
		asm.cargarInmediato(1, sel["addTarget:action:forControlEvents:"])
		asm.moverRegistro(2, 4)
		asm.cargarInmediato(3, accionVA)
		asm.ajustarSP(4, true)
		asm.moverInmediato(9, 64)
		asm.guardarEnRegistro(9, 13, 0)
		msg()
		asm.ajustarSP(4, false)
	}
	crearBoton := func(reg uint32, x float32, accionVA uint32) {
		asm.cargarInmediato(0, botonCls)
		asm.cargarInmediato(1, sel["buttonWithType:"])
		asm.moverInmediato(2, 0)
		msg()
		asm.moverRegistro(reg, 0)
		initMarco(reg, x, 20, 140, 44)
		desde(4, reg, "addSubview:")
		addTarget(reg, accionVA)
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4: target de ambos botones).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Botón 1 (20,20,140,44) en r6 y botón 2 (180,20,140,44) en r7.
	crearBoton(6, 20, selUno)
	crearBoton(7, 180, selDos)
	// DESHABILITAR el primero desde la propia demo (B91/B92).
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs de uno:/dos: (B92): marca propia vía _NSLog.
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
		"id":      "demo.nucleo.uikit31",
		"bundle":  "demo.nucleo.uikit31",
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
			fmt.Sprintf("0x%x", botonCls): "UIButton",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit31.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
