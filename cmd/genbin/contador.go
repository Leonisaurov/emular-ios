// contador.go genera la app Contador (B2) como Mach-O ARM32 propio
// ejecutable por el emulador, con el mismo patrón que HelloUIKit (B1):
// UIApplicationMain -> delegate -> UIWindow/UILabel/UIButton, y la acción
// `pulsado:` incrementa el entero persistido en NSUserDefaults
// (`integerForKey:`/`setInteger:forKey:` con clave "contador") y lo
// muestra en la etiqueta. Al arrancar, la etiqueta ya muestra el valor
// persistido (o "0" si el sandbox de la app está vacío). La persistencia
// en disco es del HLE (maquina/sandbox.go); este generador sólo produce
// el binario de la app, sin SDK ni código de terceros.

package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

const condAL uint32 = 0xE

// generarContador construye el Mach-O de la app Contador en memoria.
func generarContador() ([]byte, error) {
	datos := &constructorDatos{base: holaDatosVA}

	classlistVA := datos.reservar(8, 4)
	claseDelegateVA := datos.reservar(20, 4)
	claseVistaVA := datos.reservar(20, 4)
	roDelegateVA := datos.reservar(24, 4)
	roVistaVA := datos.reservar(24, 4)
	methDelegateVA := datos.reservar(8+3*12, 4)
	methVistaVA := datos.reservar(8+2*12, 4)
	classrefsVA := datos.reservar(24, 4)
	slotVentanaVA := classrefsVA
	slotEtiquetaVA := classrefsVA + 4
	slotBotonVA := classrefsVA + 8
	slotTextoVA := classrefsVA + 12
	slotDefaultsVA := classrefsVA + 16
	slotPantallaVA := classrefsVA + 20
	nlVA := datos.reservar(8, 4)
	slotMsgVA := nlVA
	slotAppVA := nlVA + 4
	globalesVA := datos.reservar(16, 4)
	rectBufVA := datos.reservar(16, 4)
	bufVA := datos.reservar(16, 1)
	cadenasVA := datos.base + uint32(len(datos.buf))

	textoVacio := datos.cadena("")
	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "stringWithUTF8String:", "setText:",
		"buttonWithType:", "setTitle:forState:", "setFrame:",
		"addTarget:action:forControlEvents:", "addSubview:",
		"makeKeyAndVisible", "mainScreen", "bounds", "standardUserDefaults", "integerForKey:",
		"setInteger:forKey:", "applicationDidFinishLaunching:",
		"applicationDidBecomeActive:", "pulsado:", "drawView",
		"touchesEnded:withEvent:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	strIncrementar := datos.cadena("Incrementar")
	strClave := datos.cadena("contador")
	nombreDelegate := datos.cadena("ContadorAppDelegate")
	nombreVista := datos.cadena("ContadorView")
	tamCadenas := uint32(len(datos.buf)) - (cadenasVA - datos.base)

	datos.poner32(classlistVA, claseDelegateVA)
	datos.poner32(classlistVA+4, claseVistaVA)
	for _, clase := range []struct{ dir, ro uint32 }{
		{claseDelegateVA, roDelegateVA}, {claseVistaVA, roVistaVA},
	} {
		datos.poner32(clase.dir+16, clase.ro)
	}
	datos.poner32(roDelegateVA+16, nombreDelegate)
	datos.poner32(roDelegateVA+20, methDelegateVA)
	datos.poner32(roVistaVA+16, nombreVista)
	datos.poner32(roVistaVA+20, methVistaVA)
	datos.poner32(methDelegateVA+4, 3)
	datos.poner32(methVistaVA+4, 2)
	metodo := func(listaVA uint32, indice int, selectorVA, impVA uint32) {
		base := listaVA + 8 + uint32(indice*12)
		datos.poner32(base, selectorVA)
		datos.poner32(base+4, textoVacio)
		datos.poner32(base+8, impVA)
	}

	asm := &ensambladorA32{base: holaTextoVA, etiquetas: map[string]uint32{}}
	llamarMsg := func() { asm.llamarPorSlot(slotMsgVA) }
	cadenaNSString := func(textoVA uint32) {
		asm.cargarInmediato(0, slotTextoVA)
		asm.cargarDesdeRegistro(0, 0)
		asm.cargarInmediato(1, sel["stringWithUTF8String:"])
		asm.cargarInmediato(2, textoVA)
		llamarMsg()
	}
	defaults := func() {
		asm.cargarInmediato(0, slotDefaultsVA)
		asm.cargarDesdeRegistro(0, 0)
		asm.cargarInmediato(1, sel["standardUserDefaults"])
		llamarMsg()
	}
	initConMarco := func(reg uint32, x, y, ancho, alto float32) {
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel["initWithFrame:"])
		asm.cargarInmediato(2, bitsF(x))
		asm.cargarInmediato(3, bitsF(y))
		asm.ajustarSP(8, true)
		asm.cargarInmediato(9, bitsF(ancho))
		asm.guardarEnRegistro(9, 13, 0)
		asm.cargarInmediato(9, bitsF(alto))
		asm.guardarEnRegistro(9, 13, 4)
		llamarMsg()
		asm.ajustarSP(8, false)
		asm.moverRegistro(reg, 0)
	}
	// initConMarcoPantalla: initWithFrame: con [[UIScreen mainScreen] bounds] (B3).
	initConMarcoPantalla := func(reg uint32) {
		asm.cargarInmediato(0, slotPantallaVA)
		asm.cargarDesdeRegistro(0, 0)
		asm.cargarInmediato(1, sel["mainScreen"])
		llamarMsg()
		asm.moverRegistro(10, 0)
		asm.cargarInmediato(0, rectBufVA)
		asm.moverRegistro(1, 10)
		asm.cargarInmediato(2, sel["bounds"])
		llamarMsg()
		asm.cargarInmediato(11, rectBufVA)
		asm.cargarDesdeRegistroDespl(2, 11, 0)
		asm.cargarDesdeRegistroDespl(3, 11, 4)
		asm.cargarDesdeRegistroDespl(9, 11, 8)
		asm.cargarDesdeRegistroDespl(10, 11, 12)
		asm.moverRegistro(0, reg)
		asm.cargarInmediato(1, sel["initWithFrame:"])
		asm.ajustarSP(8, true)
		asm.guardarEnRegistro(9, 13, 0)
		asm.guardarEnRegistro(10, 13, 4)
		llamarMsg()
		asm.ajustarSP(8, false)
		asm.moverRegistro(reg, 0)
	}
	allocCon := func(reg uint32, cargarClase func()) {
		cargarClase()
		asm.cargarInmediato(1, sel["alloc"])
		llamarMsg()
		asm.moverRegistro(reg, 0)
	}
	desdeSlot := func(slotVA uint32) func() {
		return func() {
			asm.cargarInmediato(0, slotVA)
			asm.cargarDesdeRegistro(0, 0)
		}
	}

	// _start
	asm.etiqueta("_start")
	asm.moverInmediato(0, 0)
	asm.moverInmediato(1, 0)
	asm.moverInmediato(2, 0)
	asm.llamarPorSlot(slotAppVA)
	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// launch: ventana, etiqueta con el valor persistido, vista, botón.
	asm.etiqueta("launch")
	asm.push(0x4FF0)
	asm.moverRegistro(4, 0)
	allocCon(5, desdeSlot(slotVentanaVA))
	initConMarcoPantalla(5)
	allocCon(6, desdeSlot(slotEtiquetaVA))
	initConMarco(6, 20, 20, 280, 40)
	asm.moverRegistro(0, 6)
	asm.llamarA("mostrarContador")
	allocCon(8, func() { asm.cargarInmediato(0, claseVistaVA) })
	initConMarcoPantalla(8)
	desdeSlot(slotBotonVA)()
	asm.cargarInmediato(1, sel["buttonWithType:"])
	asm.moverInmediato(2, 0)
	llamarMsg()
	asm.moverRegistro(7, 0)
	cadenaNSString(strIncrementar)
	asm.moverRegistro(2, 0)
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["setTitle:forState:"])
	asm.moverInmediato(3, 0)
	llamarMsg()
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["setFrame:"])
	asm.cargarInmediato(2, bitsF(110))
	asm.cargarInmediato(3, bitsF(100))
	asm.ajustarSP(8, true)
	asm.cargarInmediato(9, bitsF(100))
	asm.guardarEnRegistro(9, 13, 0)
	asm.cargarInmediato(9, bitsF(44))
	asm.guardarEnRegistro(9, 13, 4)
	llamarMsg()
	asm.ajustarSP(8, false)
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["addTarget:action:forControlEvents:"])
	asm.moverRegistro(2, 4)
	asm.cargarInmediato(3, sel["pulsado:"])
	asm.ajustarSP(8, true)
	asm.moverInmediato(9, 64)
	asm.guardarEnRegistro(9, 13, 0)
	asm.moverInmediato(9, 0)
	asm.guardarEnRegistro(9, 13, 4)
	llamarMsg()
	asm.ajustarSP(8, false)
	for _, reg := range []uint32{8, 6, 7} {
		asm.moverRegistro(0, 5)
		asm.cargarInmediato(1, sel["addSubview:"])
		asm.moverRegistro(2, reg)
		llamarMsg()
	}
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["makeKeyAndVisible"])
	llamarMsg()
	asm.cargarInmediato(9, globalesVA)
	asm.guardarEnRegistro(5, 9, 0)
	asm.guardarEnRegistro(6, 9, 4)
	asm.guardarEnRegistro(7, 9, 8)
	asm.guardarEnRegistro(8, 9, 12)
	asm.pop(0x8FF0)

	asm.etiqueta("becomeActive")
	asm.emitir(insnBXLR)

	// pulsado: valor = integerForKey + 1; setInteger; mostrar.
	asm.etiqueta("pulsado")
	asm.push(0x4FF0)
	asm.llamarA("leerContador")
	asm.sumarInmediato(0, 0, 1)
	asm.llamarA("escribirContador")
	asm.cargarInmediato(9, globalesVA)
	asm.cargarDesdeRegistroDespl(0, 9, 4)
	asm.llamarA("mostrarContador")
	asm.pop(0x8FF0)

	// mostrarContador(r0=etiqueta): setText con el valor formateado.
	asm.etiqueta("mostrarContador")
	asm.push(0x4FF0)
	asm.moverRegistro(4, 0)
	asm.llamarA("leerContador")
	asm.llamarA("formatear")
	asm.moverRegistro(6, 0)
	asm.cargarInmediato(0, slotTextoVA)
	asm.cargarDesdeRegistro(0, 0)
	asm.cargarInmediato(1, sel["stringWithUTF8String:"])
	asm.moverRegistro(2, 6)
	llamarMsg()
	asm.moverRegistro(2, 0)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["setText:"])
	llamarMsg()
	asm.pop(0x8FF0)

	// leerContador(): [[NSUserDefaults standardUserDefaults] integerForKey:@"contador"]
	asm.etiqueta("leerContador")
	asm.push(0x4FF0)
	defaults()
	asm.moverRegistro(4, 0)
	cadenaNSString(strClave)
	asm.moverRegistro(2, 0)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["integerForKey:"])
	llamarMsg()
	asm.pop(0x8FF0)

	// escribirContador(r0=valor): setInteger:forKey:
	asm.etiqueta("escribirContador")
	asm.push(0x4FF0)
	asm.moverRegistro(4, 0)
	defaults()
	asm.moverRegistro(5, 0)
	cadenaNSString(strClave)
	asm.moverRegistro(6, 0)
	asm.moverRegistro(0, 5)
	asm.cargarInmediato(1, sel["setInteger:forKey:"])
	asm.moverRegistro(2, 4)
	asm.moverRegistro(3, 6)
	llamarMsg()
	asm.pop(0x8FF0)

	// formatear(r0=valor) -> r0=buf decimal NUL-terminado (división por
	// restas sucesivas: valores de contador, sin depender de SDIV).
	asm.etiqueta("formatear")
	asm.push(0x4FF0)
	asm.moverRegistro(4, 0)
	asm.cargarInmediato(5, bufVA)
	asm.sumarInmediato(5, 5, 15)
	asm.moverInmediato(9, 0)
	asm.guardarByte(9, 5)
	asm.compararInmediato(4, 0)
	asm.saltarA(condNE, "buclePrincipal")
	asm.moverInmediato(8, 48)
	asm.restarInmediato(5, 5, 1)
	asm.guardarByte(8, 5)
	asm.saltarA(condAL, "finConversion")
	asm.etiqueta("buclePrincipal")
	asm.compararInmediato(4, 0)
	asm.saltarA(condEQ, "finConversion")
	asm.moverInmediato(6, 0)
	asm.moverRegistro(7, 4)
	asm.etiqueta("bucleResta")
	asm.compararInmediato(7, 10)
	asm.saltarA(condLT, "finResta")
	asm.restarInmediato(7, 7, 10)
	asm.sumarInmediato(6, 6, 1)
	asm.saltarA(condAL, "bucleResta")
	asm.etiqueta("finResta")
	asm.sumarInmediato(8, 7, 48)
	asm.restarInmediato(5, 5, 1)
	asm.guardarByte(8, 5)
	asm.moverRegistro(4, 6)
	asm.saltarA(condAL, "buclePrincipal")
	asm.etiqueta("finConversion")
	asm.moverRegistro(0, 5)
	asm.pop(0x8FF0)

	asm.etiqueta("drawView")
	asm.emitir(insnBXLR)
	asm.etiqueta("touchesEnded")
	asm.emitir(insnBXLR)

	asm.resolverSaltos()
	metodo(methDelegateVA, 0, sel["applicationDidFinishLaunching:"], asm.va("launch"))
	metodo(methDelegateVA, 1, sel["applicationDidBecomeActive:"], asm.va("becomeActive"))
	metodo(methDelegateVA, 2, sel["pulsado:"], asm.va("pulsado"))
	metodo(methVistaVA, 0, sel["drawView"], asm.va("drawView"))
	metodo(methVistaVA, 1, sel["touchesEnded:withEvent:"], asm.va("touchesEnded"))

	var binds []byte
	uleb := func(v uint32) {
		for {
			b := byte(v & 0x7F)
			v >>= 7
			if v != 0 {
				binds = append(binds, b|0x80)
			} else {
				binds = append(binds, b)
				return
			}
		}
	}
	for _, slot := range []struct {
		va      uint32
		simbolo string
	}{
		{slotVentanaVA, "_OBJC_CLASS_$_UIWindow"},
		{slotEtiquetaVA, "_OBJC_CLASS_$_UILabel"},
		{slotBotonVA, "_OBJC_CLASS_$_UIButton"},
		{slotTextoVA, "_OBJC_CLASS_$_NSString"},
		{slotDefaultsVA, "_OBJC_CLASS_$_NSUserDefaults"},
		{slotPantallaVA, "_OBJC_CLASS_$_UIScreen"},
	} {
		binds = append(binds, 0x40)
		binds = append(binds, slot.simbolo...)
		binds = append(binds, 0)
		binds = append(binds, 0x51)
		binds = append(binds, 0x71)
		uleb(slot.va - holaDatosVA)
		binds = append(binds, 0x90)
	}
	binds = append(binds, 0x00)

	type simbolo struct {
		nombre string
		tipo   byte
		valor  uint32
	}
	simbolos := []simbolo{
		{"_entrada", 0x0E, holaTextoVA},
		{"_objc_msgSend", 0x00, 0},
		{"_UIApplicationMain", 0x00, 0},
		{"_OBJC_CLASS_$_ContadorAppDelegate", 0x0E, claseDelegateVA},
		{"_OBJC_CLASS_$_ContadorView", 0x0E, claseVistaVA},
	}
	var tablaCadenas []byte
	tablaCadenas = append(tablaCadenas, 0)
	strx := make([]uint32, len(simbolos))
	for i, s := range simbolos {
		strx[i] = uint32(len(tablaCadenas))
		tablaCadenas = append(tablaCadenas, s.nombre...)
		tablaCadenas = append(tablaCadenas, 0)
	}

	textoTam := uint32(len(asm.palabras) * 4)
	datosTam := uint32(len(datos.buf))
	dependencias := []string{
		"/usr/lib/libobjc.A.dylib",
		"/System/Library/Frameworks/UIKit.framework/UIKit",
		"/System/Library/Frameworks/Foundation.framework/Foundation",
	}
	tamDylib := func(nombre string) uint32 { return uint32((24 + len(nombre) + 1 + 3) &^ 3) }
	var tamCmds uint32 = 124 + 396 + 24 + 24 + 48 + 80
	for _, dep := range dependencias {
		tamCmds += tamDylib(dep)
	}
	ncmds := uint32(2 + 1 + 1 + len(dependencias) + 1 + 1)
	textoOff := 28 + tamCmds
	datosOff := textoOff + textoTam
	symtabOff := datosOff + datosTam
	strtabOff := symtabOff + uint32(len(simbolos)*12)
	indirectOff := (strtabOff + uint32(len(tablaCadenas)) + 3) &^ 3
	bindOff := indirectOff + 8
	total := bindOff + uint32(len(binds))
	d := make([]byte, total)
	p32 := func(off, valor uint32) { binary.LittleEndian.PutUint32(d[off:off+4], valor) }

	p32(0, 0xCEFAEDFE)
	p32(4, 12)
	p32(8, 9)
	p32(12, 2)
	p32(16, ncmds)
	p32(20, tamCmds)

	seccion := func(off uint32, nombre, segmento string, addr, tam, fileoff, flags, res1 uint32) {
		copy(d[off:off+16], nombre)
		copy(d[off+16:off+32], segmento)
		p32(off+32, addr)
		p32(off+36, tam)
		p32(off+40, fileoff)
		p32(off+44, 2)
		p32(off+56, flags)
		p32(off+60, res1)
	}
	off := uint32(28)
	p32(off, 1)
	p32(off+4, 124)
	copy(d[off+8:off+24], "__TEXT")
	p32(off+24, holaTextoVA)
	p32(off+28, 0x1000)
	p32(off+32, textoOff)
	p32(off+36, textoTam)
	p32(off+40, 5)
	p32(off+44, 5)
	p32(off+48, 1)
	seccion(off+56, "__text", "__TEXT", holaTextoVA, textoTam, textoOff, 0x80000400, 0)

	off += 124
	p32(off, 1)
	p32(off+4, 396)
	copy(d[off+8:off+24], "__DATA")
	p32(off+24, holaDatosVA)
	p32(off+28, 0x1000)
	p32(off+32, datosOff)
	p32(off+36, datosTam)
	p32(off+40, 3)
	p32(off+44, 3)
	p32(off+48, 5)
	baseSec := off + 56
	offDatos := func(va uint32) uint32 { return datosOff + (va - holaDatosVA) }
	seccion(baseSec+0*68, "__objc_classlist", "__DATA", classlistVA, 8, offDatos(classlistVA), 0, 0)
	seccion(baseSec+1*68, "__objc_classrefs", "__DATA", classrefsVA, 24, offDatos(classrefsVA), 0, 0)
	seccion(baseSec+2*68, "__nl_symbol_ptr", "__DATA", nlVA, 8, offDatos(nlVA), 0x6, 0)
	seccion(baseSec+3*68, "__data", "__DATA", globalesVA, 16, offDatos(globalesVA), 0, 0)
	seccion(baseSec+4*68, "__cstring", "__DATA", cadenasVA, tamCadenas, offDatos(cadenasVA), 0x2, 0)

	off += 396
	p32(off, 0x80000028)
	p32(off+4, 24)
	p32(off+8, 0)

	off += 24
	p32(off, 2)
	p32(off+4, 24)
	p32(off+8, symtabOff)
	p32(off+12, uint32(len(simbolos)))
	p32(off+16, strtabOff)
	p32(off+20, uint32(len(tablaCadenas)))

	off += 24
	for _, dep := range dependencias {
		p32(off, 0xC)
		p32(off+4, tamDylib(dep))
		p32(off+8, 24)
		copy(d[off+24:], dep)
		off += tamDylib(dep)
	}

	p32(off, 0x80000022)
	p32(off+4, 48)
	p32(off+16, bindOff)
	p32(off+20, uint32(len(binds)))
	off += 48

	p32(off, 0xB)
	p32(off+4, 80)
	p32(off+56, indirectOff)
	p32(off+60, 2)
	p32(indirectOff, 1)
	p32(indirectOff+4, 2)

	for i, palabra := range asm.palabras {
		p32(textoOff+uint32(i*4), palabra)
	}
	copy(d[datosOff:], datos.buf)
	for i, s := range simbolos {
		base := symtabOff + uint32(i*12)
		p32(base, strx[i])
		d[base+4] = s.tipo
		p32(base+8, s.valor)
	}
	copy(d[strtabOff:], tablaCadenas)
	copy(d[bindOff:], binds)
	return d, nil
}

// escribirContadorApp genera el fixture Contador y su IPA propio.
func escribirContadorApp() error {
	datos, err := generarContador()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join("testdata", "bin"), 0o755); err != nil {
		return err
	}
	ruta := filepath.Join("testdata", "bin", "contador_uikit.bin")
	if err := os.WriteFile(ruta, datos, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes\n", ruta, len(datos))

	var zipBuf bytes.Buffer
	escritor := zip.NewWriter(&zipBuf)
	entrada, err := escritor.Create("Payload/Contador.app/Contador")
	if err != nil {
		return err
	}
	if _, err := entrada.Write(datos); err != nil {
		return err
	}
	if err := escritor.Close(); err != nil {
		return err
	}
	rutaIPA := filepath.Join("testdata", "bin", "contador_uikit.ipa")
	if err := os.WriteFile(rutaIPA, zipBuf.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes\n", rutaIPA, zipBuf.Len())
	return nil
}
