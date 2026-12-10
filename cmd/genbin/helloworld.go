// helloworld.go genera la primera app UIKit propia como Mach-O ARM32
// ejecutable por el emulador (B1). No es un JSON de servicios: son bytes
// Mach-O con segmentos, secciones, tabla de símbolos, `LC_DYLD_INFO_ONLY`
// (binds de classrefs) y código A32 escrito por este generador.
//
// La app: `_start` llama a `_UIApplicationMain`; el HLE entrega
// `applicationDidFinishLaunching:` al IMP de `HelloAppDelegate`, que crea
// una UIWindow y una HelloView con el rect de `[[UIScreen mainScreen]
// bounds]` del perfil vigente (B3; por defecto 320x480), una UILabel
// ("Hola UIKit") y un UIButton ("Pulsa")
// con target/action `pulsado:`. Ese IMP cambia el texto de la etiqueta a
// "Pulsado" vía `setText:`. Toolchain legal: sólo Go de este repo, sin SDK.

package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

const (
	holaTextoVA = 0x8000
	holaDatosVA = 0x1000
)

// constructorDatos acumula el contenido de __DATA con direcciones virtuales.
type constructorDatos struct {
	base uint32
	buf  []byte
}

func (c *constructorDatos) reservar(n, alineacion int) uint32 {
	for (len(c.buf) % alineacion) != 0 {
		c.buf = append(c.buf, 0)
	}
	va := c.base + uint32(len(c.buf))
	c.buf = append(c.buf, make([]byte, n)...)
	return va
}

func (c *constructorDatos) cadena(texto string) uint32 {
	va := c.base + uint32(len(c.buf))
	c.buf = append(c.buf, texto...)
	c.buf = append(c.buf, 0)
	return va
}

func (c *constructorDatos) poner32(va, valor uint32) {
	off := va - c.base
	binary.LittleEndian.PutUint32(c.buf[off:off+4], valor)
}

// refSalto es un salto B<cond> o BL a una etiqueta aún sin resolver.
type refSalto struct {
	indice   int
	etiqueta string
}

// ensambladorA32 emite instrucciones A32 con etiquetas para los IMP.
type ensambladorA32 struct {
	base       uint32
	palabras   []uint32
	etiquetas  map[string]uint32
	pendientes []refSalto
}

func (a *ensambladorA32) emitir(w uint32) { a.palabras = append(a.palabras, w) }

func (a *ensambladorA32) etiqueta(nombre string) {
	a.etiquetas[nombre] = a.base + uint32(len(a.palabras)*4)
}

func (a *ensambladorA32) va(nombre string) uint32 { return a.etiquetas[nombre] }

// cargarInmediato: MOVW (mitad baja) + MOVT (mitad alta).
func (a *ensambladorA32) cargarInmediato(reg, valor uint32) {
	imm4b := (valor >> 12) & 0xF
	a.emitir(0xE3000000 | imm4b<<16 | reg<<12 | (valor & 0xFFF))
	a.emitir(0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF))
}

func (a *ensambladorA32) moverInmediato(reg, valor uint32) {
	if valor <= 0xFF {
		a.emitir(0xE3A00000 | reg<<12 | valor)
		return
	}
	a.cargarInmediato(reg, valor)
}

func (a *ensambladorA32) moverRegistro(dst, src uint32) {
	a.emitir(0xE1A00000 | dst<<12 | src)
}

func (a *ensambladorA32) cargarDesdeRegistro(dst, base uint32) {
	a.emitir(0xE5900000 | base<<16 | dst<<12)
}

func (a *ensambladorA32) cargarDesdeRegistroDespl(dst, base, off uint32) {
	a.emitir(0xE5900000 | base<<16 | dst<<12 | off)
}

func (a *ensambladorA32) guardarEnRegistro(src, base, off uint32) {
	a.emitir(0xE5800000 | base<<16 | src<<12 | off)
}

func (a *ensambladorA32) ajustarSP(delta int, restar bool) {
	op := uint32(0xE2800000)
	if restar {
		op = 0xE2400000
	}
	a.emitir(op | 13<<16 | 13<<12 | uint32(delta))
}

func (a *ensambladorA32) push(lista uint32) { a.emitir(0xE92D0000 | lista) }
func (a *ensambladorA32) pop(lista uint32)  { a.emitir(0xE8BD0000 | lista) }

// Condiciones A32 para saltos etiquetados.
const (
	condEQ uint32 = 0x0
	condNE uint32 = 0x1
	condLT uint32 = 0xB
)

// saltarA emite B<cond> a una etiqueta (resuelta en resolverSaltos).
func (a *ensambladorA32) saltarA(cond uint32, etiqueta string) {
	a.pendientes = append(a.pendientes, refSalto{indice: len(a.palabras), etiqueta: etiqueta})
	a.emitir(cond<<28 | 0x0A000000)
}

// llamarA emite BL a una etiqueta (resuelta en resolverSaltos).
func (a *ensambladorA32) llamarA(etiqueta string) {
	a.pendientes = append(a.pendientes, refSalto{indice: len(a.palabras), etiqueta: etiqueta})
	a.emitir(0xEB000000)
}

// resolverSaltos parchea los imm24 de saltos/BL ya etiquetados.
func (a *ensambladorA32) resolverSaltos() {
	for _, ref := range a.pendientes {
		pc := a.base + uint32(ref.indice*4)
		despl := int32(a.etiquetas[ref.etiqueta]) - int32(pc+8)
		a.palabras[ref.indice] |= uint32(despl>>2) & 0xFFFFFF
	}
}

func (a *ensambladorA32) compararInmediato(reg, valor uint32) {
	a.emitir(0xE3500000 | reg<<16 | valor) // cmp reg, #valor
}

func (a *ensambladorA32) sumarInmediato(dst, src, valor uint32) {
	a.emitir(0xE2800000 | src<<16 | dst<<12 | valor)
}

func (a *ensambladorA32) restarInmediato(dst, src, valor uint32) {
	a.emitir(0xE2400000 | src<<16 | dst<<12 | valor)
}

func (a *ensambladorA32) guardarByte(src, base uint32) {
	a.emitir(0xE5C00000 | base<<16 | src<<12) // strb src, [base]
}

const (
	insnBXLR  = 0xE12FFF1E
	insnSVC0  = 0xEF000000
	insnBucle = 0xEAFFFFFE // b . (relleno tras SVC 0)
)

// llamarPorSlot llama a un símbolo indirecto (__nl_symbol_ptr) vía r12.
func (a *ensambladorA32) llamarPorSlot(slotVA uint32) {
	a.cargarInmediato(12, slotVA)
	a.cargarDesdeRegistro(12, 12)
	a.emitir(0xE12FFF30 | 12) // blx r12
}

func bitsF(v float32) uint32 { return math.Float32bits(v) }

// generarHolaUIKit construye el Mach-O completo en memoria.
func generarHolaUIKit() ([]byte, error) {
	datos := &constructorDatos{base: holaDatosVA}

	// --- __DATA: estructura antes que las cadenas ---
	classlistVA := datos.reservar(8, 4)
	claseDelegateVA := datos.reservar(20, 4)
	claseVistaVA := datos.reservar(20, 4)
	roDelegateVA := datos.reservar(24, 4)
	roVistaVA := datos.reservar(24, 4)
	methDelegateVA := datos.reservar(8+3*12, 4)
	methVistaVA := datos.reservar(8+2*12, 4)
	classrefsVA := datos.reservar(20, 4) // UIWindow, UILabel, UIButton, NSString, UIScreen
	slotVentanaVA := classrefsVA
	slotEtiquetaVA := classrefsVA + 4
	slotBotonVA := classrefsVA + 8
	slotTextoVA := classrefsVA + 12
	slotPantallaVA := classrefsVA + 16
	nlVA := datos.reservar(8, 4) // _objc_msgSend, _UIApplicationMain
	slotMsgVA := nlVA
	slotAppVA := nlVA + 4
	globalesVA := datos.reservar(16, 4) // ventana, etiqueta, botón, vista
	rectBufVA := datos.reservar(16, 4)  // CGRect de UIScreen.bounds (sret)
	cadenasVA := datos.base + uint32(len(datos.buf))

	textoVacio := datos.cadena("")
	sel := map[string]uint32{}
	for _, nombre := range []string{
		"alloc", "initWithFrame:", "stringWithUTF8String:", "setText:",
		"buttonWithType:", "setTitle:forState:", "setFrame:",
		"addTarget:action:forControlEvents:", "addSubview:",
		"makeKeyAndVisible", "mainScreen", "bounds",
		"applicationDidFinishLaunching:",
		"applicationDidBecomeActive:", "pulsado:", "drawView",
		"touchesEnded:withEvent:",
	} {
		sel[nombre] = datos.cadena(nombre)
	}
	strHola := datos.cadena("Hola UIKit")
	strPulsa := datos.cadena("Pulsa")
	strPulsado := datos.cadena("Pulsado")
	nombreDelegate := datos.cadena("HelloAppDelegate")
	nombreVista := datos.cadena("HelloView")
	tamCadenas := uint32(len(datos.buf)) - (cadenasVA - datos.base)

	datos.poner32(classlistVA, claseDelegateVA)
	datos.poner32(classlistVA+4, claseVistaVA)
	for _, clase := range []struct{ dir, ro uint32 }{
		{claseDelegateVA, roDelegateVA}, {claseVistaVA, roVistaVA},
	} {
		datos.poner32(clase.dir+16, clase.ro) // class_t.data -> class_ro_t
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

	// --- __TEXT: código ---
	asm := &ensambladorA32{base: holaTextoVA, etiquetas: map[string]uint32{}}
	llamarMsg := func() { asm.llamarPorSlot(slotMsgVA) }
	cadenaNSString := func(textoVA uint32) {
		asm.cargarInmediato(0, slotTextoVA)
		asm.cargarDesdeRegistro(0, 0)
		asm.cargarInmediato(1, sel["stringWithUTF8String:"])
		asm.cargarInmediato(2, textoVA)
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
	// initConMarcoPantalla: initWithFrame: con [[UIScreen mainScreen] bounds]
	// (sret a rectBufVA; el HLE escribe el rect del perfil vigente).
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
	allocClase := func(reg uint32, cargarClase func()) {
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

	// _start: UIApplicationMain y salida limpia (el run loop lo reanuda el HLE).
	asm.etiqueta("_start")
	asm.moverInmediato(0, 0)
	asm.moverInmediato(1, 0)
	asm.moverInmediato(2, 0)
	asm.llamarPorSlot(slotAppVA)
	asm.emitir(insnSVC0)
	asm.emitir(insnBucle)

	// HelloAppDelegate applicationDidFinishLaunching:
	asm.etiqueta("launch")
	asm.push(0x4FF0) // r4-r11, lr
	asm.moverRegistro(4, 0)
	// ventana
	allocClase(5, desdeSlot(slotVentanaVA))
	initConMarcoPantalla(5)
	// etiqueta
	allocClase(6, desdeSlot(slotEtiquetaVA))
	initConMarco(6, 20, 20, 280, 40)
	cadenaNSString(strHola)
	asm.moverRegistro(2, 0)
	asm.moverRegistro(0, 6)
	asm.cargarInmediato(1, sel["setText:"])
	llamarMsg()
	// vista propia (será la Vista del HLE por su drawView)
	allocClase(8, func() { asm.cargarInmediato(0, claseVistaVA) })
	initConMarcoPantalla(8)
	// botón
	desdeSlot(slotBotonVA)()
	asm.cargarInmediato(1, sel["buttonWithType:"])
	asm.moverInmediato(2, 0)
	llamarMsg()
	asm.moverRegistro(7, 0)
	cadenaNSString(strPulsa)
	asm.moverRegistro(2, 0)
	asm.moverRegistro(0, 7)
	asm.cargarInmediato(1, sel["setTitle:forState:"])
	asm.moverInmediato(3, 0)
	llamarMsg()
	// setFrame: del botón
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
	// addTarget:self action:pulsado: forControlEvents:64 (TouchUpInside)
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
	// jerarquía: ventana -> vista, etiqueta, botón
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
	asm.pop(0x8FF0) // r4-r11, pc

	// Resto de IMP: segunda fase del ciclo y acción del botón.
	asm.etiqueta("becomeActive")
	asm.emitir(insnBXLR)
	asm.etiqueta("pulsado")
	asm.push(0x4030) // r4, r5, lr
	asm.cargarInmediato(9, globalesVA)
	asm.cargarDesdeRegistroDespl(4, 9, 4) // etiqueta
	cadenaNSString(strPulsado)
	asm.moverRegistro(2, 0)
	asm.moverRegistro(0, 4)
	asm.cargarInmediato(1, sel["setText:"])
	llamarMsg()
	asm.pop(0x8030) // r4, r5, pc
	asm.etiqueta("drawView")
	asm.emitir(insnBXLR)
	asm.etiqueta("touchesEnded")
	asm.emitir(insnBXLR)

	metodo(methDelegateVA, 0, sel["applicationDidFinishLaunching:"], asm.va("launch"))
	metodo(methDelegateVA, 1, sel["applicationDidBecomeActive:"], asm.va("becomeActive"))
	metodo(methDelegateVA, 2, sel["pulsado:"], asm.va("pulsado"))
	metodo(methVistaVA, 0, sel["drawView"], asm.va("drawView"))
	metodo(methVistaVA, 1, sel["touchesEnded:withEvent:"], asm.va("touchesEnded"))

	// --- binds de classrefs (LC_DYLD_INFO_ONLY, segmento 1 = __DATA) ---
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
		{slotPantallaVA, "_OBJC_CLASS_$_UIScreen"},
	} {
		binds = append(binds, 0x40)
		binds = append(binds, slot.simbolo...)
		binds = append(binds, 0)
		binds = append(binds, 0x51) // SET_TYPE_IMM pointer
		binds = append(binds, 0x71) // SET_SEGMENT_AND_OFFSET_ULEB, seg 1
		uleb(slot.va - holaDatosVA)
		binds = append(binds, 0x90) // DO_BIND
	}
	binds = append(binds, 0x00) // DONE

	// --- símbolos ---
	type simbolo struct {
		nombre string
		tipo   byte
		valor  uint32
	}
	simbolos := []simbolo{
		{"_entrada", 0x0E, holaTextoVA},
		{"_objc_msgSend", 0x00, 0},
		{"_UIApplicationMain", 0x00, 0},
		{"_OBJC_CLASS_$_HelloAppDelegate", 0x0E, claseDelegateVA},
		{"_OBJC_CLASS_$_HelloView", 0x0E, claseVistaVA},
	}
	var tablaCadenas []byte
	tablaCadenas = append(tablaCadenas, 0)
	strx := make([]uint32, len(simbolos))
	for i, s := range simbolos {
		strx[i] = uint32(len(tablaCadenas))
		tablaCadenas = append(tablaCadenas, s.nombre...)
		tablaCadenas = append(tablaCadenas, 0)
	}

	// --- cabeceras y reparto de fichero ---
	textoTam := uint32(len(asm.palabras) * 4)
	datosTam := uint32(len(datos.buf))
	dependencias := []string{
		"/usr/lib/libobjc.A.dylib",
		"/System/Library/Frameworks/UIKit.framework/UIKit",
		"/System/Library/Frameworks/Foundation.framework/Foundation",
	}
	tamDylib := func(nombre string) uint32 {
		return uint32((24 + len(nombre) + 1 + 3) &^ 3)
	}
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

	// LC_SEGMENT __TEXT (1 sección) y __DATA (5 secciones).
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
	seccion(baseSec+1*68, "__objc_classrefs", "__DATA", classrefsVA, 20, offDatos(classrefsVA), 0, 0)
	seccion(baseSec+2*68, "__nl_symbol_ptr", "__DATA", nlVA, 8, offDatos(nlVA), 0x6, 0)
	seccion(baseSec+3*68, "__data", "__DATA", globalesVA, 16, offDatos(globalesVA), 0, 0)
	seccion(baseSec+4*68, "__cstring", "__DATA", cadenasVA, tamCadenas, offDatos(cadenasVA), 0x2, 0)

	off += 396
	p32(off, 0x80000028) // LC_MAIN
	p32(off+4, 24)
	p32(off+8, 0) // entryoff: __TEXT+0

	off += 24
	p32(off, 2) // LC_SYMTAB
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

	p32(off, 0x80000022) // LC_DYLD_INFO_ONLY
	p32(off+4, 48)
	p32(off+16, bindOff)
	p32(off+20, uint32(len(binds)))
	off += 48

	p32(off, 0xB) // LC_DYSYMTAB: sólo tabla indirecta (2 slots)
	p32(off+4, 80)
	p32(off+56, indirectOff)
	p32(off+60, 2)
	p32(indirectOff, 1) // índice de _objc_msgSend en el symtab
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

// escribirHolaUIKit genera el fixture y su IPA propio en testdata/bin.
func escribirHolaUIKit() error {
	datos, err := generarHolaUIKit()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join("testdata", "bin"), 0o755); err != nil {
		return err
	}
	ruta := filepath.Join("testdata", "bin", "helloworld_uikit.bin")
	if err := os.WriteFile(ruta, datos, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes\n", ruta, len(datos))

	var zipBuf bytes.Buffer
	escritor := zip.NewWriter(&zipBuf)
	entrada, err := escritor.Create("Payload/HelloUIKit.app/HelloUIKit")
	if err != nil {
		return err
	}
	if _, err := entrada.Write(datos); err != nil {
		return err
	}
	if err := escritor.Close(); err != nil {
		return err
	}
	rutaIPA := filepath.Join("testdata", "bin", "helloworld_uikit.ipa")
	if err := os.WriteFile(rutaIPA, zipBuf.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes\n", rutaIPA, zipBuf.Len())
	return nil
}
