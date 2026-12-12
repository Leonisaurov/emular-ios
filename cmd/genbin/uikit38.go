// uikit38.go genera la trigésima octava escena web (B106)
// como JSON de demo (web/demos/uikit38.json): su ARM crea por
// _objc_msgSend (svc #7) una ventana clave visible y DOS
// UIPickerView disjuntos (20,20,280,120) y (20,170,280,120),
// cada uno con componentes 2×3 vía setComponentTitles: (NSArray
// de NSArray de NSString creados por la demo con
// [NSString stringWithUTF8String:], superficie B35/B105),
// selección inicial fila 0 de ambas componentes vía
// selectRow:inComponent:animated: programático (sin dispatch)
// y un delegate real creado por la demo (clases
// DelegadoUno/DelegadoDos) con
// pickerView:didSelectRow:inComponent: registrado en «metodos»
// bajo su clase, IMPs ARM reales que marcan «UNO»/«DOS» vía
// _NSLog; DESHABILITA el primero con setEnabled:0 desde la
// propia demo — semántica exacta de B105 (solo-UIPickerView;
// el otro queda en su defecto true por valor cero).
// Componentes: anchoComp=140 (borde x=160), altoFilaPicker=36.
// Reutiliza el mini-ensamblador de helloworld.go y las
// constantes de uikit.go; las escenas anteriores quedan intactas.
//
// Uso: go run ./cmd/genbin (escribe web/demos/uikit38.json).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func escribirUIKit38Demo() error {
	datos := &constructorDatos{base: uikitDatosVA}

	winCls := datos.reservar(4, 4)
	pickerCls := datos.reservar(4, 4)
	nsCls := datos.reservar(4, 4)
	arrayCls := datos.reservar(4, 4)
	delegUnoCls := datos.reservar(4, 4)
	delegDosCls := datos.reservar(4, 4)

	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "addSubview:", "makeKeyAndVisible",
		"stringWithUTF8String:", "arrayWithObjects:", "setComponentTitles:",
		"selectRow:inComponent:animated:", "setDelegate:", "setEnabled:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	str := map[string]uint32{}
	for _, texto := range []string{
		"Uno", "Dos", "Tres", "Rojo", "Verde", "Azul", "UNO", "DOS",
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
	desde := func(regObj, regArg uint32, selector string) {
		asm.moverRegistro(0, regObj)
		asm.cargarInmediato(1, sel[selector])
		asm.moverRegistro(2, regArg)
		msg()
	}
	// nsObjeto: [NSString stringWithUTF8String:cstrVA] -> reg.
	nsObjeto := func(reg, cstrVA uint32) {
		asm.cargarInmediato(0, nsCls)
		asm.cargarInmediato(1, sel["stringWithUTF8String:"])
		asm.cargarInmediato(2, cstrVA)
		msg()
		asm.moverRegistro(reg, 0)
	}
	// arrayDeRegs: [NSArray arrayWithObjects:] con los objetos en
	// los registros src (terminador nil en pila) -> reg.
	arrayDeRegs := func(reg uint32, src []uint32) {
		asm.cargarInmediato(0, arrayCls)
		asm.cargarInmediato(1, sel["arrayWithObjects:"])
		asm.moverRegistro(2, src[0])
		if len(src) > 1 {
			asm.moverRegistro(3, src[1])
		}
		extra := len(src) - 2
		if extra < 0 {
			extra = 0
		}
		asm.ajustarSP((extra+1)*4, true)
		for i := 0; i < extra; i++ {
			asm.moverRegistro(9, src[2+i])
			asm.guardarEnRegistro(9, 13, uint32(i*4))
		}
		asm.moverInmediato(9, 0)
		asm.guardarEnRegistro(9, 13, uint32(extra*4))
		msg()
		asm.ajustarSP((extra+1)*4, false)
		asm.moverRegistro(reg, 0)
	}
	// selectRow: fila en r2, componente en r3, animated=0 en pila.
	selectRow := func(reg, fila, comp uint32) {
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel["selectRow:inComponent:animated:"])
		asm.moverInmediato(2, fila)
		asm.moverInmediato(3, comp)
		asm.ajustarSP(4, true)
		asm.moverInmediato(9, 0)
		asm.guardarEnRegistro(9, 13, 0)
		msg()
		asm.ajustarSP(4, false)
	}
	crearPicker := func(reg, regDeleg, delegCls uint32, y float32) {
		allocClase(reg, pickerCls)
		initMarco(reg, 20, y, 280, 120)
		desde(4, reg, "addSubview:")
		// Componente 0 en r7, componente 1 en r8, exterior r10.
		nsObjeto(9, str["Uno"])
		nsObjeto(10, str["Dos"])
		nsObjeto(11, str["Tres"])
		arrayDeRegs(7, []uint32{9, 10, 11})
		nsObjeto(9, str["Rojo"])
		nsObjeto(10, str["Verde"])
		nsObjeto(11, str["Azul"])
		arrayDeRegs(8, []uint32{9, 10, 11})
		arrayDeRegs(10, []uint32{7, 8})
		desde(reg, 10, "setComponentTitles:")
		// Selección inicial fila 0 de ambas (programático, sin dispatch).
		selectRow(reg, 0, 0)
		selectRow(reg, 0, 1)
		// Delegate real creado por la demo y registrado.
		allocClase(regDeleg, delegCls)
		desde(reg, regDeleg, "setDelegate:")
	}

	asm.cargarInmediato(13, 0xF800) // sp propio sobre el código
	// Ventana 320×480 clave y visible (r4).
	allocClase(4, winCls)
	initMarco(4, 0, 0, 320, 480)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	msg()
	// Picker 1 (20,20,280,120) r5 + delegate r6; picker 2
	// (20,170,280,120) r12 + delegate r11 (temporal final).
	crearPicker(5, 6, delegUnoCls, 20)
	crearPicker(12, 11, delegDosCls, 170)
	// DESHABILITAR el primero desde la propia demo (B105/B106).
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setEnabled:"])
	asm.moverInmediato(2, 0)
	msg()

	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// IMPs de pickerView:didSelectRow:inComponent: (B106).
	impDe := func(etiqueta string, marca uint32) uint32 {
		asm.etiqueta(etiqueta)
		asm.cargarInmediato(0, marca)
		asm.emitir(0xEF000006) // svc #6 -> _NSLog
		asm.emitir(insnBXLR)
		return asm.va(etiqueta)
	}
	impUno := impDe("unoImp", str["UNO"])
	impDos := impDe("dosImp", str["DOS"])

	codigo := make([]byte, len(asm.palabras)*4)
	for i, palabra := range asm.palabras {
		poner32(codigo, i*4, palabra)
	}
	doc := map[string]any{
		"id":      "demo.nucleo.uikit38",
		"bundle":  "demo.nucleo.uikit38",
		"version": "1.0.0",
		"entry":   "0x8000",
		"modo":    "a32",
		"segments": []map[string]string{
			{"addr": "0x8000", "data": hex.EncodeToString(codigo)},
			{"addr": "0x1000", "data": hex.EncodeToString(datos.buf)},
		},
		"simbolos": map[string]string{"entrada": "0x8000"},
		"metodos": map[string]map[string]string{
			"DelegadoUno": {"pickerView:didSelectRow:inComponent:": fmt.Sprintf("0x%x", impUno)},
			"DelegadoDos": {"pickerView:didSelectRow:inComponent:": fmt.Sprintf("0x%x", impDos)},
		},
		"clases": map[string]string{
			fmt.Sprintf("0x%x", winCls):      "UIWindow",
			fmt.Sprintf("0x%x", pickerCls):   "UIPickerView",
			fmt.Sprintf("0x%x", nsCls):       "NSString",
			fmt.Sprintf("0x%x", arrayCls):    "NSArray",
			fmt.Sprintf("0x%x", delegUnoCls): "DelegadoUno",
			fmt.Sprintf("0x%x", delegDosCls): "DelegadoDos",
		},
	}
	serializado, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	serializado = append(serializado, '\n')
	ruta := filepath.Join("web", "demos", "uikit38.json")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ruta, serializado, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes (código %d B, datos %d B)\n", ruta, len(serializado), len(codigo), len(datos.buf))
	return nil
}
