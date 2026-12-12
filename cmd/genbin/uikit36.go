// uikit36.go genera la trigésima sexta escena web (B102) como
// JSON de demo (web/demos/uikit36.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible y DOS
// UIPageControl disjuntos (20,20,280,44) y (20,90,280,44), cada
// uno con setNumberOfPages:5, setCurrentPage:2 inicial
// (programático, sin dispatch) y
// addTarget:action:forControlEvents: (valueChanged = 4096
// según la superficie B66/B101) apuntando a la ventana con
// acciones «uno:»/«dos:» e IMPs ARM reales en «metodos» bajo
// UIWindow que marcan «UNO»/«DOS» vía _NSLog; DESHABILITA el
// primero con setEnabled:0 desde la propia demo — semántica
// exacta de B101 (solo-UIPageControl; el otro queda en su
// defecto true por valor cero). Mitades: borde exacto
// x=rectX+ancho/2 a la derecha (B66): pg1 izq x∈[20,160) der
// x∈[160,300]; pg2 idem en x. Reutiliza el mini-ensamblador de
// helloworld.go y las constantes de uikit.go; las escenas
// anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit36.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit36Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	pageCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"setNumberOfPages:", "setCurrentPage:",
		"addTarget:action:forControlEvents:", "setEnabled:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	selUno := datos.cadena("uno:")
	selDos := datos.cadena("dos:")
	strUNO := datos.cadena("UNO") // marca del primer page control (vía _NSLog, B102)
	strDOS := datos.cadena("DOS") // marca del segundo page control (vía _NSLog, B102)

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
	// addTarget:action:forControlEvents: target = ventana (r4),
	// máscara valueChanged (4096) en pila.
	addTarget := func(regPage, accionVA uint32) {
		asm.moverRegistro(0, regPage)
		asm.cargarInmediato(1, sel["addTarget:action:forControlEvents:"])
		asm.moverRegistro(2, 4)
		asm.cargarInmediato(3, accionVA)
		asm.ajustarSP(4, true)
		asm.cargarInmediato(9, 4096)
		asm.guardarEnRegistro(9, 13, 0)
		msg()
		asm.ajustarSP(4, false)
	}
	crearPage := func(reg uint32, y float32, accionVA uint32) {
		allocClase(reg, pageCls)
		initMarco(reg, 20, y, 280, 44)
		desde(4, reg, "addSubview:")
		addTarget(reg, accionVA)
		setEntero(reg, "setNumberOfPages:", 5)
		setEntero(reg, "setCurrentPage:", 2)
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4: target de ambos).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Page 1 (20,20,280,44) en r6 y page 2 (20,90,280,44) en r7.
	crearPage(6, 20, selUno)
	crearPage(7, 90, selDos)
	// DESHABILITAR el primero desde la propia demo (B101/B102).
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs de uno:/dos: (B102): marca propia vía _NSLog.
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
		"id":      "demo.nucleo.uikit36",
		"bundle":  "demo.nucleo.uikit36",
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
			fmt.Sprintf("0x%x", winCls):  "UIWindow",
			fmt.Sprintf("0x%x", pageCls): "UIPageControl",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit36.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
