// uikit34.go genera la trigésima cuarta escena web (B98) como
// JSON de demo (web/demos/uikit34.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible y DOS
// UIStepper disjuntos (20,20,140,44) y (180,20,140,44), cada uno
// con setValue:50 inicial y addTarget:action:forControlEvents:
// (valueChanged = 4096 según la superficie B32/B97) apuntando a
// la ventana con acciones «uno:»/«dos:» e IMPs ARM reales en
// «metodos» bajo UIWindow que marcan «UNO»/«DOS» vía _NSLog;
// DESHABILITA el primero con setEnabled:0 desde la propia demo
// — semántica exacta de B97 (solo-UIStepper; el otro queda en su
// defecto true por valor cero). Mitades: izquierda x<rectX+70,
// derecha x>=rectX+70 (borde exacto a la derecha, B32).
// Reutiliza el mini-ensamblador de helloworld.go y las constantes
// de uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit34.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit34Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	stepperCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"addTarget:action:forControlEvents:", "setValue:", "setEnabled:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selUno := datos.cadena("uno:")
	selDos := datos.cadena("dos:")
	strUNO := datos.cadena("UNO") // marca del primer stepper (vía _NSLog, B98)
	strDOS := datos.cadena("DOS") // marca del segundo stepper (vía _NSLog, B98)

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
	setFloat := func(reg uint32, selector string, valor float32) {
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel[selector])
		asm.cargarInmediato(2, bitsF(valor))
		msg()
	}
	// addTarget:action:forControlEvents: target = ventana (r4),
	// máscara valueChanged (4096) en pila.
	addTarget := func(regStepper, accionVA uint32) {
		asm.moverRegistro(0, regStepper)
		asm.cargarInmediato(1, sel["addTarget:action:forControlEvents:"])
		asm.moverRegistro(2, 4)
		asm.cargarInmediato(3, accionVA)
		asm.ajustarSP(4, true)
		asm.cargarInmediato(9, 4096)
		asm.guardarEnRegistro(9, 13, 0)
		msg()
		asm.ajustarSP(4, false)
	}
	crearStepper := func(reg uint32, x float32, accionVA uint32) {
		allocClase(reg, stepperCls)
		initMarco(reg, x, 20, 140, 44)
		desde(4, reg, "addSubview:")
		addTarget(reg, accionVA)
		setFloat(reg, "setValue:", 50)
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4: target de ambos steppers).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Stepper 1 (20,20,140,44) en r6 y stepper 2 (180,20,140,44) en r7.
	crearStepper(6, 20, selUno)
	crearStepper(7, 180, selDos)
	// DESHABILITAR el primero desde la propia demo (B97/B98).
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs de uno:/dos: (B98): marca propia vía _NSLog.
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
		"id":      "demo.nucleo.uikit34",
		"bundle":  "demo.nucleo.uikit34",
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
			fmt.Sprintf("0x%x", winCls):     "UIWindow",
			fmt.Sprintf("0x%x", stepperCls): "UIStepper",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit34.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
