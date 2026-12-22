package maquina

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nucleo/core"
	"nucleo/loader"
)

func cargarDemo(t *testing.T, nombre string) []byte {
	t.Helper()
	datos, err := os.ReadFile(filepath.Join("..", "web", "demos", nombre+".json"))
	if err != nil {
		t.Fatalf("leer demo %s: %v", nombre, err)
	}
	return datos
}

func ejecutarDemo(t *testing.T, nombre string) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, nombre)); err != nil {
		t.Fatalf("cargar %s: %v", nombre, err)
	}
	if err := m.Ejecutar(256); err != nil {
		t.Fatalf("ejecutar %s: %v (instantánea: %+v)", nombre, err, m.Instantanea())
	}
	return m
}

func TestDemoHUD(t *testing.T) {
	m := ejecutarDemo(t, "hud")
	valor, ok := m.LeerSimbolo("resultado")
	if !ok || valor != 55 {
		t.Fatalf("resultado = 0x%X (ok=%v), esperado 55 (suma 1..10)", valor, ok)
	}
	if m.Pasos < 40 || m.Pasos > 50 {
		t.Fatalf("pasos = %d, esperado entre 40 y 50", m.Pasos)
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
}

func TestDemoBloc(t *testing.T) {
	m := ejecutarDemo(t, "bloc")
	for simbolo, esperado := range map[string]uint32{"and": 0x0C, "or": 0xFF, "eor": 0xF3} {
		valor, ok := m.LeerSimbolo(simbolo)
		if !ok || valor != esperado {
			t.Fatalf("%s = 0x%X (ok=%v), esperado 0x%X", simbolo, valor, ok, esperado)
		}
	}
}

func TestDemoCalcula(t *testing.T) {
	m := ejecutarDemo(t, "calcula")
	producto, _ := m.LeerSimbolo("producto")
	mla, _ := m.LeerSimbolo("mla")
	if producto != 42 || mla != 45 {
		t.Fatalf("MUL=0x%X MLA=0x%X, esperados 42 y 45", producto, mla)
	}
}

func TestDemoTerminal(t *testing.T) {
	m := ejecutarDemo(t, "terminal")
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "Hi!" {
		t.Fatalf("mensajes HLE = %q, esperado [Hi!]", m.Mensajes)
	}
	buffer, _ := m.LeerSimbolo("buffer")
	if buffer != 0x00216948 { // "Hi!\0" little-endian
		t.Fatalf("buffer = 0x%08X", buffer)
	}
}

func TestDemoThumb(t *testing.T) {
	m := ejecutarDemo(t, "bucles-thumb")
	if !m.CPU.Thumb {
		t.Fatal("la demo no activó el modo Thumb")
	}
	valor, ok := m.LeerSimbolo("resultado")
	if !ok || valor != 15 {
		t.Fatalf("resultado Thumb = 0x%X (ok=%v), esperado 15", valor, ok)
	}
	snap := m.Instantanea()
	if snap.Modo != "thumb16" {
		t.Fatalf("modo en instantánea = %q", snap.Modo)
	}
}

func TestDemoSenal(t *testing.T) {
	m := ejecutarDemo(t, "senal")
	valor, _ := m.LeerSimbolo("lsl")
	if valor != 12 {
		t.Fatalf("LSL = 0x%X, esperado 12", valor)
	}
	valor, _ = m.LeerSimbolo("rrx")
	if valor != 1 {
		t.Fatalf("RRX = 0x%X, esperado 1", valor)
	}
}

func TestDemoMapaCondicional(t *testing.T) {
	m := ejecutarDemo(t, "mapa")
	menor, _ := m.LeerSimbolo("menor")
	mayor, _ := m.LeerSimbolo("mayor")
	if menor != 2 || mayor != 7 {
		t.Fatalf("condicionales: menor=0x%X mayor=0x%X, esperados 2 y 7", menor, mayor)
	}
}

func TestDemoArchivoBloque(t *testing.T) {
	m := ejecutarDemo(t, "archivo")
	valor, ok := m.LeerSimbolo("resultado")
	if !ok || valor != 0x33 {
		t.Fatalf("LDM/STM = 0x%X (ok=%v), esperado 0x33", valor, ok)
	}
}

func TestDemoFrameworksHLE(t *testing.T) {
	m := ejecutarDemo(t, "frameworks")
	if m.Marcos["Foundation"] != "activo" || m.Marcos["AVFoundation"] != "activo" ||
		m.Marcos["WebKit"] != "pendiente" {
		t.Fatalf("marcos = %+v", m.Marcos)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "UI" {
		t.Fatalf("mensajes = %q, esperado [UI]", m.Mensajes)
	}
	esperados := []uint32{SvcMarco, SvcMarco, SvcMarco, SvcEscribir, SvcSalir}
	if len(m.SVCs) != len(esperados) {
		t.Fatalf("SVCs = %v", m.SVCs)
	}
	for i, svc := range esperados {
		if m.SVCs[i] != svc {
			t.Fatalf("SVCs = %v, esperado %v", m.SVCs, esperados)
		}
	}
}

func TestBinarioDyldHLE(t *testing.T) {
	datos, err := os.ReadFile(filepath.Join("..", "testdata", "bin", "demo_dyld.bin"))
	if err != nil {
		t.Fatalf("leer binario propio: %v", err)
	}
	m := Nueva(0x10000)
	if err := m.Cargar(datos); err != nil {
		t.Fatalf("cargar binario propio: %v", err)
	}
	if err := m.Ejecutar(50); err != nil {
		t.Fatalf("ejecutar binario propio: %v", err)
	}
	snap := m.Instantanea()
	if len(snap.Resoluciones) != 6 || snap.Resueltas != 5 {
		t.Fatalf("resoluciones = %+v (resueltas=%d)", snap.Resoluciones, snap.Resueltas)
	}
	if snap.DyldStubs["_NSLog"] != "00003000" || snap.DyldStubs["_objc_msgSend"] != "00003028" {
		t.Fatalf("trampolinas = %+v", snap.DyldStubs)
	}
	encontrado := false
	for _, resolucion := range snap.Resoluciones {
		if resolucion.Nombre == "_SimboloDesconocido" {
			encontrado = true
			if resolucion.Resuelta || resolucion.Proveedor != "sin proveedor" {
				t.Fatalf("símbolo sin proveedor mal informado: %+v", resolucion)
			}
		}
	}
	if !encontrado {
		t.Fatalf("_SimboloDesconocido no aparece en %+v", snap.Resoluciones)
	}
	ligadas := make(map[string]bool)
	for _, nombre := range snap.Ligadas {
		ligadas[nombre] = true
	}
	for _, esperado := range []string{"_NSLog", "_objc_msgSend", "_malloc", "_free", "_UIApplicationMain"} {
		if !ligadas[esperado] {
			t.Fatalf("%s no se enlazó perezosamente; ligadas=%+v", esperado, snap.Ligadas)
		}
	}
	if ligadas["_SimboloDesconocido"] {
		t.Fatalf("un símbolo sin proveedor no debe enlazarse: %+v", snap.Ligadas)
	}
	if len(m.Mensajes) != 2 || m.Mensajes[0] != "Hi" || m.Mensajes[1] != "UI listo" {
		t.Fatalf("mensajes = %q", m.Mensajes)
	}
	if m.Marcos["UIKit"] != "activo" {
		t.Fatalf("UIKit = %q", m.Marcos["UIKit"])
	}
	if m.Registros.R[0] != 0x2000 || !snap.Terminada {
		t.Fatalf("r0=0x%X terminada=%v", m.Registros.R[0], snap.Terminada)
	}
}

func TestMaquinaCargaIPAPropia(t *testing.T) {
	datos, err := os.ReadFile(filepath.Join("..", "testdata", "bin", "demo_dyld.ipa"))
	if err != nil {
		t.Fatalf("leer IPA propia: %v", err)
	}
	m := Nueva(0x10000)
	if err := m.Cargar(datos); err != nil {
		t.Fatalf("cargar IPA propia: %v", err)
	}
	if m.Imagen == nil || m.Imagen.Entrada != 0x8000 {
		t.Fatalf("imagen = %+v", m.Imagen)
	}
	if err := m.Ejecutar(50); err != nil {
		t.Fatalf("ejecutar IPA propia: %v", err)
	}
	snap := m.Instantanea()
	if snap.Resueltas != 5 || len(snap.Ligadas) != 5 || !snap.Terminada {
		t.Fatalf("estado IPA = %+v", snap)
	}
	if len(m.Mensajes) != 2 || m.Mensajes[0] != "Hi" || m.Mensajes[1] != "UI listo" {
		t.Fatalf("mensajes = %q", m.Mensajes)
	}
	if len(snap.Dependencias) != 2 {
		t.Fatalf("dependencias = %+v", snap.Dependencias)
	}
	todasResueltas := true
	for _, dependencia := range snap.Dependencias {
		if !dependencia.Resuelta {
			todasResueltas = false
		}
	}
	if !todasResueltas {
		t.Fatalf("dyld no resolvió todas las dependencias: %+v", snap.Dependencias)
	}
	if snap.Enlaces["_NSLog"] != "0x3000/Foundation" {
		t.Fatalf("enlace de _NSLog = %q", snap.Enlaces["_NSLog"])
	}
	if m.Marcos["UIKit"] != "activo" || m.Marcos["Foundation"] != "activo" {
		t.Fatalf("marcos = %+v", m.Marcos)
	}
}

func TestMaquinaResuelveDependencias(t *testing.T) {
	nombre := "/System/Library/Frameworks/UIKit.framework/UIKit"
	const cmdTam = 24
	datos := make([]byte, 28+cmdTam+len(nombre)+1)
	poner := func(off int, valor uint32) {
		binary.LittleEndian.PutUint32(datos[off:off+4], valor)
	}
	poner(0, 0xCEFAEDFE)
	poner(4, 12)
	poner(12, 2)
	poner(16, 1)
	poner(20, cmdTam)
	poner(28, 0xC) // LC_LOAD_DYLIB
	poner(32, cmdTam)
	poner(36, cmdTam) // offset del nombre
	copy(datos[28+cmdTam:], nombre)

	m := Nueva(0x10000)
	if err := m.Cargar(datos); err != nil {
		t.Fatalf("cargar Mach-O con dependencia: %v", err)
	}
	snap := m.Instantanea()
	if len(snap.Dependencias) != 1 || !snap.Dependencias[0].Resuelta ||
		snap.Dependencias[0].Proveedor != "UIKit" {
		t.Fatalf("dependencias = %+v", snap.Dependencias)
	}
	if m.Marcos["UIKit"] != "activo" {
		t.Fatalf("UIKit = %q, esperado activo", m.Marcos["UIKit"])
	}
}

func TestMaquinaCargaMachO(t *testing.T) {
	// Mach-O mínimo de 32 bits: un segmento __TEXT con MOV r0,#42 y SVC #0.
	const tamano = 28 + 56 + 24 + 8
	datos := make([]byte, tamano)
	poner := func(offset int, valor uint32) {
		binary.LittleEndian.PutUint32(datos[offset:offset+4], valor)
	}
	poner(0, 0xCEFAEDFE) // MH_MAGIC little-endian
	poner(4, 12)         // CPU_TYPE_ARM
	poner(12, 2)         // MH_EXECUTE
	poner(16, 2)         // ncmds
	poner(20, 56+24)     // sizeofcmds
	poner(28, 1)         // LC_SEGMENT
	poner(32, 56)
	copy(datos[36:52], "__TEXT")
	poner(52, 0x8000)     // vmaddr
	poner(56, 0x100)      // vmsize
	poner(60, 108)        // fileoff
	poner(64, 8)          // filesize
	poner(84, 0x80000028) // LC_MAIN
	poner(88, 24)
	poner(108, 0xE3A0002A)
	poner(112, 0xEF000000)

	m := Nueva(0x10000)
	if err := m.Cargar(datos); err != nil {
		t.Fatalf("cargar Mach-O: %v", err)
	}
	if err := m.Ejecutar(10); err != nil {
		t.Fatalf("ejecutar Mach-O: %v", err)
	}
	if m.Registros.R[0] != 42 || !m.Instantanea().Terminada {
		t.Fatalf("r0=0x%X terminada=%v", m.Registros.R[0], m.Instantanea().Terminada)
	}
}

func TestServiciosHLE(t *testing.T) {
	m := ejecutarDemo(t, "servicios")
	tick, ok := m.LeerSimbolo("tick")
	if !ok || tick != 3 {
		t.Fatalf("tick = 0x%X (ok=%v), esperado 3", tick, ok)
	}
	if m.Memoria.Leer8(0x110) != 0x5A {
		t.Fatalf("copia HLE = 0x%X, esperado 0x5A", m.Memoria.Leer8(0x110))
	}
	if m.Marcos["WebKit"] != "activo" {
		t.Fatalf("WebKit = %q, esperado activo", m.Marcos["WebKit"])
	}
	if len(m.SVCs) != 4 || m.SVCs[0] != SvcTick || m.SVCs[1] != SvcCopiar || m.SVCs[2] != SvcMarco {
		t.Fatalf("SVCs = %v, esperados [3 4 5 0]", m.SVCs)
	}
	snap := m.Instantanea()
	if snap.Marcos["UIKit"] != "activo" || snap.Marcos["CoreLocation"] != "diferido" {
		t.Fatalf("marcos en instantánea = %+v", snap.Marcos)
	}
}

func TestRangosSVCdyldNoColisionan(t *testing.T) {
	// 142 símbolos: con el esquema anterior el perezoso del índice 77 (397)
	// chocaba con el definitivo del índice 141 (397).
	indefinidos := make([]string, 142)
	for i := range indefinidos {
		indefinidos[i] = fmt.Sprintf("_sim%03d", i)
	}
	indefinidos[77] = "_exit"
	indefinidos[141] = "_glNormalPointer"

	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000, Indefinidos: indefinidos}
	m.Resolver()

	if len(m.Trampolinas) != 2*len(indefinidos) {
		t.Fatalf("números SVC no únicos: %d entradas para %d símbolos", len(m.Trampolinas), len(indefinidos))
	}
	numeroExit, numeroGL := m.SvcReales["_exit"], m.SvcReales["_glNormalPointer"]
	if numeroExit >= core.SvcDyldLazy || numeroGL >= core.SvcDyldLazy {
		t.Fatalf("SVC definitivos dentro del rango perezoso: %d / %d", numeroExit, numeroGL)
	}
	if m.Trampolinas[numeroExit] != "_exit" || m.Trampolinas[numeroGL] != "_glNormalPointer" {
		t.Fatalf("definitivos = %q / %q", m.Trampolinas[numeroExit], m.Trampolinas[numeroGL])
	}
	indiceExit := numeroExit - core.SvcDyldBase
	if m.Trampolinas[core.SvcDyldLazy+indiceExit] != "_exit" {
		t.Fatalf("perezoso de _exit = %q", m.Trampolinas[core.SvcDyldLazy+indiceExit])
	}

	// El número perezoso de _exit debe terminar la máquina, no invocar GL.
	m.atenderSVC(core.SvcDyldLazy + indiceExit)
	if !m.terminada || m.HLE.GLPunteros["glNormalPointer"] != 0 {
		t.Fatalf("perezoso _exit despachado mal: terminada=%v GL=%v", m.terminada, m.HLE.GLPunteros)
	}
}

func TestClaseObjCSeEnlazaADatos(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{
		Entrada:    0x1000,
		ObjCClases: map[uint32]string{0x5000: "EAGLView"},
		ObjCMetodos: map[string]map[string]uint32{
			"EAGLView": {"layoutSubviews": 0x6000},
		},
	}
	simbolo := "_OBJC_CLASS_$_EAGLView"
	m.StubDirs[simbolo] = 0x3000
	m.Resolver()
	if m.StubDirs[simbolo] != 0x5000 {
		t.Fatalf("símbolo de clase enlazado a 0x%X, esperado 0x5000", m.StubDirs[simbolo])
	}
	if m.HLE.Clases[0x5000] != "EAGLView" || m.HLE.Metodos["EAGLView"]["layoutSubviews"] != 0x6000 {
		t.Fatalf("metadata ObjC no propagada: %+v", m.HLE)
	}
}

func TestSemanticaHLE(t *testing.T) {
	m := Nueva(0x10000)
	for i, b := range []byte("UIView\x00layoutSubviews\x00") {
		m.Memoria.Escribir8(uint32(0x500+i), b)
	}
	if err := m.Llamar("_OBJC_CLASS_$_UIView"); err != nil {
		t.Fatalf("clase UIView: %v", err)
	}
	clase := m.Registros.R[0]
	if m.HLE.Clases[clase] != "UIView" {
		t.Fatalf("clase = %+v", m.HLE.Clases)
	}
	m.Registros.R[0] = clase
	m.Registros.R[1] = 0x507 // "layoutSubviews"
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatalf("objc_msgSend: %v", err)
	}
	if m.HLE.Selectores["layoutSubviews"] != 1 || m.Registros.R[0] != clase {
		t.Fatalf("mensaje = %+v r0=0x%X", m.HLE, m.Registros.R[0])
	}
	// alloc sobre la clase crea una instancia; init la devuelve; release la libera.
	for i, b := range []byte("alloc\x00init\x00release\x00") {
		m.Memoria.Escribir8(uint32(0x800+i), b)
	}
	m.Registros.R[0] = clase
	m.Registros.R[1] = 0x800
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatalf("alloc: %v", err)
	}
	instancia := m.Registros.R[0]
	if m.HLE.Instancias[instancia] != "UIView" {
		t.Fatalf("instancia = %+v", m.HLE.Instancias)
	}
	m.Registros.R[0] = instancia
	m.Registros.R[1] = 0x806
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatalf("init: %v", err)
	}
	if m.Registros.R[0] != instancia {
		t.Fatalf("init devolvió 0x%X, esperado 0x%X", m.Registros.R[0], instancia)
	}
	m.Registros.R[0] = instancia
	m.Registros.R[1] = 0x80B
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatalf("release: %v", err)
	}
	if m.Registros.R[0] != instancia || m.HLE.Instancias[instancia] != "UIView" {
		t.Fatalf("release devolvió 0x%X e instancias=%+v", m.Registros.R[0], m.HLE.Instancias)
	}

	m.Registros.R[0] = 3
	m.Registros.R[1] = 3
	m.Registros.R[2] = 0
	m.Registros.R[3] = 0x400
	if err := m.Llamar("_glNormalPointer"); err != nil {
		t.Fatalf("glNormalPointer: %v", err)
	}
	if m.HLE.GLPunteros["glNormalPointer"] != 0x400 || m.HLE.GLTamano["glNormalPointer"] != 3 {
		t.Fatalf("estado GL = %+v", m.HLE)
	}
	if err := m.Llamar("_UIApplicationMain"); err != nil {
		t.Fatalf("UIApplicationMain: %v", err)
	}
	if !m.HLE.UIActiva || m.Marcos["UIKit"] != "activo" {
		t.Fatalf("UIKit no activo: %+v", m.HLE)
	}
	if m.HLE.Llamadas["_objc_msgSend"] != 4 || m.HLE.Llamadas["_UIApplicationMain"] != 1 {
		t.Fatalf("contadores = %+v", m.HLE.Llamadas)
	}
}

func TestBucleEventosUIKit(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.Clases[0x5000] = "templateAppDelegate"
	m.HLE.Metodos["templateAppDelegate"] = map[string]uint32{
		"applicationDidFinishLaunching:": 0x6000,
		"applicationDidBecomeActive:":    0x6004,
	}
	m.Resolver()
	if err := m.Llamar("_UIApplicationMain"); err != nil {
		t.Fatalf("UIApplicationMain: %v", err)
	}
	if !m.HLE.UIActiva || m.HLE.Delegate != "templateAppDelegate" || len(m.HLE.Ciclo) != 2 {
		t.Fatalf("ciclo = %+v", m.HLE)
	}
	if !m.DespacharEventoUI() || m.Registros.R[15] != 0x6000 || m.Registros.R[14] != m.eventoRetorno {
		t.Fatalf("primer evento: PC=0x%X LR=0x%X", m.Registros.R[15], m.Registros.R[14])
	}
	m.atenderSVC(core.SvcEventoFin) // el IMP devolvió el control
	m.terminada = true
	if !m.DespacharEventoUI() || m.Registros.R[15] != 0x6004 {
		t.Fatalf("segundo evento: PC=0x%X", m.Registros.R[15])
	}
	m.atenderSVC(core.SvcEventoFin)
	m.terminada = true
	if m.DespacharEventoUI() || m.HLE.EventosBucle != 2 {
		t.Fatalf("eventos=%d, ciclo=%v", m.HLE.EventosBucle, m.HLE.Ciclo)
	}
}

func TestIniciarUIKitDetectaVistaDrawViewConArgumento(t *testing.T) {
	m := Nueva(0x10000)
	m.HLE.Metodos["test_ipadAppDelegate"] = map[string]uint32{
		"applicationDidFinishLaunching:": 0x6000,
	}
	m.HLE.Metodos["EAGLView"] = map[string]uint32{"drawView:": 0x6100}
	m.HLE.Instancias[0x7000] = "EAGLView"

	if got := m.HLE.IniciarUIKit(); got != "test_ipadAppDelegate" {
		t.Fatalf("delegate = %q", got)
	}
	if m.HLE.Vista != "EAGLView" {
		t.Fatalf("vista = %q, esperada EAGLView", m.HLE.Vista)
	}

	m.HLE.VistaObjeto = 0x7000
	m.HLE.IndiceCiclo = len(m.HLE.Ciclo)
	if !m.DespacharEventoUI() {
		t.Fatal("no se despachó el primer cuadro")
	}
	if m.Registros.R[15] != 0x6100 || m.HLE.Cuadros != 1 {
		t.Fatalf("PC=0x%X cuadros=%d, esperado PC=0x6100 y un cuadro",
			m.Registros.R[15], m.HLE.Cuadros)
	}
	if m.Registros.R[1] == 0 || m.Memoria.Leer8(m.Registros.R[1]) != 'd' {
		t.Fatalf("selector de drawView: no preparado: R1=0x%X", m.Registros.R[1])
	}
}

func TestFramebufferOpenGL(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}

	// glClearColor(0, 0, 0, 1) y glClear(GL_COLOR_BUFFER_BIT).
	m.Registros.R[3] = math.Float32bits(1)
	if err := m.Llamar("_glClearColor"); err != nil {
		t.Fatalf("glClearColor: %v", err)
	}
	m.Registros.R[0] = 0x4000
	if err := m.Llamar("_glClear"); err != nil {
		t.Fatalf("glClear: %v", err)
	}
	if m.HLE.Framebuffer[0] != 0 || m.HLE.Framebuffer[3] != 255 {
		t.Fatalf("color de limpieza = %v", m.HLE.Framebuffer[:4])
	}

	// Vértices reales escritos por la app: dos puntos en la memoria.
	const dir = 0x8000
	m.Memoria.Escribir32(dir, math.Float32bits(0.5))
	m.Memoria.Escribir32(dir+4, math.Float32bits(0))
	m.Memoria.Escribir32(dir+8, math.Float32bits(-0.5))
	m.Memoria.Escribir32(dir+12, math.Float32bits(0))
	// AAPCS: glVertexPointer(size, type, stride, pointer).
	m.Registros.R[0] = 2
	m.Registros.R[1] = 2
	m.Registros.R[2] = 0
	m.Registros.R[3] = dir
	if err := m.Llamar("_glVertexPointer"); err != nil {
		t.Fatalf("glVertexPointer: %v", err)
	}
	m.Registros.R[0] = math.Float32bits(1) // rojo opaco
	m.Registros.R[1] = 0
	m.Registros.R[2] = 0
	m.Registros.R[3] = math.Float32bits(1)
	if err := m.Llamar("_glColor4f"); err != nil {
		t.Fatalf("glColor4f: %v", err)
	}
	m.Registros.R[0] = 0 // GL_POINTS
	m.Registros.R[1] = 0
	m.Registros.R[2] = 2
	m.Registros.R[3] = dir
	if err := m.Llamar("_glDrawArrays"); err != nil {
		t.Fatalf("glDrawArrays: %v", err)
	}
	m.HLE.SincronizarTrama()
	if m.HLE.Pixeles != 2 {
		t.Fatalf("píxeles dibujados = %d, esperado 2", m.HLE.Pixeles)
	}
	if m.HLE.TramaHash == 0 || len(m.HLE.Icono()) != 32*48*4 {
		t.Fatalf("trama = %d icono=%d", m.HLE.TramaHash, len(m.HLE.Icono()))
	}
}

func TestGlDrawElementsConIndicesReales(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}

	// Triángulo de tres vértices en memoria y sus índices en otro buffer.
	const vertices, indices = 0x2000, 0x3000
	for k, v := range []float32{0, 0, 0.8, 0, 0, 0.8} {
		m.Memoria.Escribir32(vertices+uint32(k)*4, math.Float32bits(v))
	}
	for k, idx := range []uint16{0, 1, 2} {
		m.Memoria.Escribir16(indices+uint32(k)*2, idx)
	}

	// ARRAY_BUFFER con los vértices.
	m.Registros.R[0], m.Registros.R[1] = 0x8892, 1
	if err := m.Llamar("_glBindBuffer"); err != nil {
		t.Fatalf("glBindBuffer: %v", err)
	}
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2] = 0x8892, 24, vertices
	if err := m.Llamar("_glBufferData"); err != nil {
		t.Fatalf("glBufferData: %v", err)
	}
	// ELEMENT_ARRAY_BUFFER con los índices.
	m.Registros.R[0], m.Registros.R[1] = 0x8893, 2
	if err := m.Llamar("_glBindBuffer"); err != nil {
		t.Fatalf("glBindBuffer indices: %v", err)
	}
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2] = 0x8893, 6, indices
	if err := m.Llamar("_glBufferData"); err != nil {
		t.Fatalf("glBufferData indices: %v", err)
	}
	for _, reg := range []uint32{0, 1, 2, 3} {
		m.Registros.R[reg] = math.Float32bits(1)
	}
	if err := m.Llamar("_glColor4f"); err != nil {
		t.Fatalf("glColor4f: %v", err)
	}
	// Sin proyección real no se dibuja (no se inventa encuadre): se publica
	// una proyección propia, como hace la app.
	m.HLE.Proyeccion = matrizEscala(0.5, 0.5, 1)
	m.HLE.Matriz = matrizIdentidad()
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 4, 3, 0x1403, 0
	if err := m.Llamar("_glDrawElements"); err != nil {
		t.Fatalf("glDrawElements: %v", err)
	}
	m.HLE.SincronizarTrama()
	if m.HLE.Pixeles == 0 || m.HLE.TramaHash == 0 {
		t.Fatalf("glDrawElements no rasterizó: pixeles=%d trama=0x%X", m.HLE.Pixeles, m.HLE.TramaHash)
	}
	if len(m.HLE.VBODatos[1]) != 24 || len(m.HLE.VBODatos[2]) != 6 {
		t.Fatalf("VBO = %v", m.HLE.VBODatos)
	}
}

// TestGlDrawElementsConProyeccionReal comprueba que, cuando la app entrega
// matrices finitas que encuadran la geometría, se usa su transformación real
// en vez del encuadre por caja del VBO.
func TestGlDrawElementsConProyeccionReal(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 0, 0, 100, 100
	if err := m.Llamar("_glViewport"); err != nil {
		t.Fatalf("glViewport: %v", err)
	}
	const vertices, indices = 0x2000, 0x3000
	for k, v := range []float32{0.8, 0, 0, 0.8, 0, 0} {
		m.Memoria.Escribir32(vertices+uint32(k)*4, math.Float32bits(v))
	}
	for k, idx := range []uint16{0, 1, 2} {
		m.Memoria.Escribir16(indices+uint32(k)*2, idx)
	}
	for _, par := range []struct {
		target, n, src uint32
	}{
		{0x8892, 24, vertices},
		{0x8893, 6, indices},
	} {
		id := uint32(1)
		if par.target == 0x8893 {
			id = 2
		}
		m.Registros.R[0], m.Registros.R[1] = par.target, id
		if err := m.Llamar("_glBindBuffer"); err != nil {
			t.Fatalf("glBindBuffer: %v", err)
		}
		m.Registros.R[0], m.Registros.R[1], m.Registros.R[2] = par.target, par.n, par.src
		if err := m.Llamar("_glBufferData"); err != nil {
			t.Fatalf("glBufferData: %v", err)
		}
	}
	m.HLE.Proyeccion = matrizEscala(0.5, 0.5, 1)
	m.HLE.Matriz = matrizIdentidad()
	for _, reg := range []uint32{0, 1, 2, 3} {
		m.Registros.R[reg] = math.Float32bits(1)
	}
	if err := m.Llamar("_glColor4f"); err != nil {
		t.Fatalf("glColor4f: %v", err)
	}
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 4, 3, 0x1403, 0
	if err := m.Llamar("_glDrawElements"); err != nil {
		t.Fatalf("glDrawElements: %v", err)
	}
	m.HLE.SincronizarTrama()
	if m.HLE.Pixeles == 0 {
		t.Fatalf("glDrawElements con proyección real no rasterizó")
	}
	pixel := func(px, py int) [4]byte {
		i := (py*100 + px) * 4
		return [4]byte{m.HLE.Framebuffer[i], m.HLE.Framebuffer[i+1], m.HLE.Framebuffer[i+2], m.HLE.Framebuffer[i+3]}
	}
	if pixel(53, 53) != [4]byte{255, 255, 255, 255} {
		t.Fatalf("vértice (0.8,0) con escala 0.5 debería cubrir (53,53); dio %v", pixel(53, 53))
	}
	if pixel(90, 90) != [4]byte{0, 0, 0, 0} {
		t.Fatalf("fuera del triángulo debería seguir limpio; dio %v", pixel(90, 90))
	}
}

func TestBucleRenderizado(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Vista = "EAGLView"
	m.HLE.Clases[0x5000] = "EAGLView"
	m.HLE.Metodos["EAGLView"] = map[string]uint32{
		"drawView":       0x6100,
		"layoutSubviews": 0x6104,
	}
	m.Resolver()
	if !m.DespacharEventoUI() || m.Registros.R[15] != 0x6104 || m.HLE.Cuadros != 1 {
		t.Fatalf("primer cuadro: PC=0x%X cuadros=%d", m.Registros.R[15], m.HLE.Cuadros)
	}
	m.atenderSVC(core.SvcEventoFin)
	m.terminada = true
	if !m.DespacharEventoUI() || m.Registros.R[15] != 0x6100 || m.Registros.R[14] != m.eventoRetorno {
		t.Fatalf("segundo cuadro: PC=0x%X LR=0x%X", m.Registros.R[15], m.Registros.R[14])
	}
	if m.HLE.Cuadros != 2 || m.HLE.VistaObjeto == 0 {
		t.Fatalf("estado de render = %+v", m.HLE)
	}
}

func TestEventoTemporizadorPreservaMarco(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Delegate = "templateAppDelegate"
	m.HLE.Delegado = 0x4000
	m.HLE.Temporizador = "sharedAccelerometer"
	m.HLE.Metodos["templateAppDelegate"] = map[string]uint32{
		"accelerometer:didAccelerate:": 0x7000,
	}
	m.Registros.R[15] = 0x8000
	m.Registros.R[14] = 0x8100
	m.Registros.R[13] = 0x9000
	m.Registros.R[5] = 0x1234

	if !m.DespacharEventoTemporizador() || m.Registros.R[15] != 0x7000 ||
		m.Registros.R[13] != m.pilaEvento || !m.EventoActivo {
		t.Fatalf("evento iniciado: PC=0x%X SP=0x%X activo=%v",
			m.Registros.R[15], m.Registros.R[13], m.EventoActivo)
	}
	m.atenderSVC(core.SvcEventoFin)
	if m.EventoActivo || m.Registros.R[15] != 0x8000 || m.Registros.R[14] != 0x8100 ||
		m.Registros.R[13] != 0x9000 || m.Registros.R[5] != 0x1234 {
		t.Fatalf("marco no preservado: PC=0x%X LR=0x%X SP=0x%X r5=0x%X",
			m.Registros.R[15], m.Registros.R[14], m.Registros.R[13], m.Registros.R[5])
	}
}

// TestAcelerometroHLEEntregaEnPaso fija la vía web de entrega del
// acelerómetro durante la partida: sin variables de entorno (wasm) la
// bandera acelHLE nace apagada y el callback nunca se entrega dentro de
// Paso; ActivarAcelerometroHLE (el equivalente a IOS_ACEL_HLE=1 del arnés
// nativo) debe hacer que Ejecutar entregue la muestra al delegado.
func TestAcelerometroHLEEntregaEnPaso(t *testing.T) {
	acelAntes, ultAntes := acelHLE, ultimoAcelerometro
	defer func() { acelHLE, ultimoAcelerometro = acelAntes, ultAntes }()
	acelHLE, ultimoAcelerometro = false, 0

	m := Nueva(0x20000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Delegate = "templateAppDelegate"
	m.HLE.Delegado = 0x4000
	m.HLE.Temporizador = "sharedAccelerometer"
	m.HLE.Metodos["templateAppDelegate"] = map[string]uint32{
		"accelerometer:didAccelerate:": 0x7000,
	}
	m.Registros.R[15] = 0x8000
	m.Pasos = 20000

	// Sin activar: la rama de Paso no entrega (régimen por defecto).
	_ = m.Ejecutar(2000)
	if m.HLE.EventosAcel != 0 {
		t.Fatalf("sin activar no debe entregar: EventosAcel=%d", m.HLE.EventosAcel)
	}

	ActivarAcelerometroHLE()
	_ = m.Ejecutar(2000)
	if m.HLE.EventosAcel == 0 {
		t.Fatalf("tras ActivarAcelerometroHLE, Paso debe entregar la muestra: EventosAcel=0")
	}
}

// TestAcelerometroSigueAlBuildCargado fija que el estado de entrega del
// acelerómetro sigue a la build cargada en la misma sesión: cargar el
// build iPad lo activa y cargar después un build no-iPad lo desactiva (sin
// esto, activar para iPad dejaba los callbacks activos para el build
// siguiente, contra la intención de la activación selectiva).
func TestAcelerometroSigueAlBuildCargado(t *testing.T) {
	acelAntes, ultAntes := acelHLE, ultimoAcelerometro
	defer func() { acelHLE, ultimoAcelerometro = acelAntes, ultAntes }()
	acelHLE, ultimoAcelerometro = false, 0

	preparar := func() *Maquina {
		m := Nueva(0x100000)
		m.Imagen = &loader.Imagen{Entrada: 0x1000}
		m.HLE.UIActiva = true
		m.HLE.Delegate = "templateAppDelegate"
		m.HLE.Delegado = 0x4000
		m.HLE.Temporizador = "sharedAccelerometer"
		m.HLE.Metodos["templateAppDelegate"] = map[string]uint32{
			"accelerometer:didAccelerate:": 0x7000,
		}
		m.Registros.R[15] = 0x8000
		m.Pasos = 20000
		return m
	}

	// Sesión: primero build iPad (firmas de imagen presentes).
	mIPad := preparar()
	mIPad.Memoria.Escribir32(0x81B44, 0x819A0)
	mIPad.Memoria.Escribir32(0x82094, 0x24)
	mIPad.AplicarAcelerometroPorBuild()
	if !acelHLE {
		t.Fatal("con build iPad cargado, AplicarAcelerometroPorBuild debe activar")
	}
	_ = mIPad.Ejecutar(2000)
	if mIPad.HLE.EventosAcel == 0 {
		t.Fatal("con build iPad, Paso debe entregar la muestra (EventosAcel=0)")
	}

	// Misma sesión: ahora se carga un build no-iPad (sin firmas).
	ultimoAcelerometro = 0
	mOtro := preparar()
	mOtro.AplicarAcelerometroPorBuild()
	if acelHLE {
		t.Fatal("tras cargar un build no-iPad, el acelerómetro debe quedar inactivo")
	}
	_ = mOtro.Ejecutar(2000)
	if mOtro.HLE.EventosAcel != 0 {
		t.Fatalf("con build no-iPad no debe entregar: EventosAcel=%d", mOtro.HLE.EventosAcel)
	}
}

// TestAcelerometroTrasCargaNoIPad fija la secuencia de las rutas de carga
// no-IPA del engine web (cargar, cargarBinario, cargarHilo): invoca
// AplicarAcelerometroPorBuild() tras cada Cargar con éxito, igual que
// cargarIPA. Cargar una demo/binario no-iPad después de un build iPad en
// la misma sesión debe dejar la entrega inactiva. El binding es js/wasm
// (no compilable en nativo); aquí se ejercita la misma secuencia a nivel
// de máquina, con el estado global de sesión compartido.
func TestAcelerometroTrasCargaNoIPad(t *testing.T) {
	acelAntes, ultAntes := acelHLE, ultimoAcelerometro
	defer func() { acelHLE, ultimoAcelerometro = acelAntes, ultAntes }()
	acelHLE, ultimoAcelerometro = false, 0

	preparar := func() *Maquina {
		m := Nueva(0x100000)
		m.Imagen = &loader.Imagen{Entrada: 0x1000}
		m.HLE.UIActiva = true
		m.HLE.Delegate = "templateAppDelegate"
		m.HLE.Delegado = 0x4000
		m.HLE.Temporizador = "sharedAccelerometer"
		m.HLE.Metodos["templateAppDelegate"] = map[string]uint32{
			"accelerometer:didAccelerate:": 0x7000,
		}
		m.Registros.R[15] = 0x8000
		m.Pasos = 20000
		return m
	}

	// Sesión: primero build iPad (firmas presentes), como tras cargarIPA.
	mIPad := preparar()
	mIPad.Memoria.Escribir32(0x81B44, 0x819A0)
	mIPad.Memoria.Escribir32(0x82094, 0x24)
	mIPad.AplicarAcelerometroPorBuild()
	if !acelHLE {
		t.Fatal("tras cargar iPad, el acelerómetro debe estar activo")
	}

	// Misma sesión: cargar/cargarBinario cargan una demo no-iPad y el
	// binding aplica el estado tras el Cargar con éxito.
	ultimoAcelerometro = 0
	mDemo := preparar()
	mDemo.AplicarAcelerometroPorBuild()
	if acelHLE {
		t.Fatal("tras cargar un build no-iPad por la ruta cargar, debe quedar inactivo")
	}
	_ = mDemo.Ejecutar(2000)
	if mDemo.HLE.EventosAcel != 0 {
		t.Fatalf("tras cargar no-iPad no debe entregar: EventosAcel=%d", mDemo.HLE.EventosAcel)
	}
}

// TestAcelerometroEntregaTresEjes es la demo propia de diagnóstico del
// acelerómetro: recorre valores positivos, negativos y nulos en cada eje y
// comprueba lo que el HLE entrega a la app en el UIAcceleration sintético
// (tres double en Tamano()-0x300), sin depender de ningún IPA.
func TestAcelerometroEntregaTresEjes(t *testing.T) {
	acelAntes, ultAntes := acelHLE, ultimoAcelerometro
	defer func() { acelHLE, ultimoAcelerometro = acelAntes, ultAntes }()
	acelHLE, ultimoAcelerometro = false, 0

	m := Nueva(0x20000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Delegate = "templateAppDelegate"
	m.HLE.Delegado = 0x4000
	m.HLE.Temporizador = "sharedAccelerometer"
	m.HLE.Metodos["templateAppDelegate"] = map[string]uint32{
		"accelerometer:didAccelerate:": 0x7000,
	}
	// Dispositivo plano por defecto (gravedad en -z).
	if m.AcelZ != -1 {
		t.Fatalf("AcelZ por defecto = %v, esperaba -1", m.AcelZ)
	}
	casos := []struct{ x, y, z float32 }{
		{0, 0, -1}, {1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0},
		{0, 0, 1}, {0, 0, 0}, {0.5, -0.25, -0.75},
	}
	acel := m.Memoria.Tamano() - 0x300
	for _, c := range casos {
		m.AcelX, m.AcelY, m.AcelZ = c.x, c.y, c.z
		if !m.DespacharEventoTemporizador() {
			t.Fatalf("%+v: la muestra no se despachó", c)
		}
		for k, esperado := range []float32{c.x, c.y, c.z} {
			bits := uint64(m.Memoria.Leer32(acel+uint32(k)*8)) |
				uint64(m.Memoria.Leer32(acel+uint32(k)*8+4))<<32
			if got := math.Float64frombits(bits); got != float64(esperado) {
				t.Fatalf("%+v eje %d: entregado %v, esperaba %v", c, k, got, esperado)
			}
		}
		// Cierra el marco del evento antes de la muestra siguiente.
		m.atenderSVC(core.SvcEventoFin)
	}
}

// TestFinalizarEventoRedirigeRetornoAlArranque fija que el retorno de un
// evento cuya continuación apunta al epílogo de _start se desvía a la
// trampolina del run loop derivando la ventana de la Entrada de la imagen,
// no de un rango fijo: con la ventana fija de otra build, una entrega de
// acelerómetro durante el arranque reanudaba en el epílogo y sacaba PC=0.
func TestFinalizarEventoRedirigeRetornoAlArranque(t *testing.T) {
	m := Nueva(0x20000)
	m.Imagen = &loader.Imagen{Entrada: 0x471C}
	m.HLE.UIActiva = true
	m.EventoActivo = true
	m.EventoPreserva = true
	m.continuacion.pc = m.eventoRetorno + 4
	m.continuacion.lr = 0x471C + 0xD8 // epílogo de _start de esta build
	m.continuacion.reg[15] = m.continuacion.pc
	m.continuacion.reg[14] = m.continuacion.lr
	m.FinalizarEvento()
	if m.Registros.R[14] != m.trampolinaRunLoop {
		t.Fatalf("LR=0x%X, esperaba la trampolina del run loop 0x%X (lrArranque=0x%X)",
			m.Registros.R[14], m.trampolinaRunLoop, m.lrArranque)
	}
	if m.lrArranque != 0x471C+0xD8 {
		t.Fatalf("lrArranque=0x%X, esperaba 0x%X", m.lrArranque, 0x471C+0xD8)
	}

	// Un LR fuera del código de arranque no se redirige.
	m2 := Nueva(0x20000)
	m2.Imagen = &loader.Imagen{Entrada: 0x471C}
	m2.HLE.UIActiva = true
	m2.EventoActivo = true
	m2.EventoPreserva = true
	m2.continuacion.pc = m2.eventoRetorno + 4
	m2.continuacion.lr = 0x6000
	m2.continuacion.reg[15] = m2.continuacion.pc
	m2.continuacion.reg[14] = m2.continuacion.lr
	m2.FinalizarEvento()
	if m2.Registros.R[14] != 0x6000 {
		t.Fatalf("LR fuera del arranque redirigido: 0x%X", m2.Registros.R[14])
	}
}

// TestDelegadoAcelerometroRegistrado fija que la muestra del acelerómetro
// se entrega al objeto registrado con setDelegate: sobre el
// UIAccelerometer (con el IMP de su propia clase), aunque no sea el app
// delegate; sin ese registro se conserva el despacho histórico al app
// delegate.
func TestDelegadoAcelerometroRegistrado(t *testing.T) {
	preparar := func() *Maquina {
		m := Nueva(0x20000)
		m.Imagen = &loader.Imagen{Entrada: 0x1000}
		m.HLE.UIActiva = true
		m.HLE.Delegate = "AppDelegate"
		m.HLE.Delegado = 0x5000
		m.HLE.Instancias[0x5000] = "AppDelegate"
		m.HLE.Instancias[0x4000] = "AccelDelegate"
		m.HLE.Metodos["AppDelegate"] = map[string]uint32{
			"accelerometer:didAccelerate:": 0x7000,
		}
		m.HLE.Metodos["AccelDelegate"] = map[string]uint32{
			"accelerometer:didAccelerate:": 0x7100,
		}
		m.HLE.Temporizador = "accelerometer"
		return m
	}
	msgSend := func(m *Maquina, dirSel uint32, receptor, arg2 uint32) uint32 {
		m.Registros.R[0] = receptor
		m.Registros.R[1] = dirSel
		m.Registros.R[2] = arg2
		if err := m.Llamar("_objc_msgSend"); err != nil {
			t.Fatal(err)
		}
		return m.Registros.R[0]
	}
	escribirSel := func(m *Maquina, dir uint32, sel string) {
		for j := 0; j < len(sel); j++ {
			m.Memoria.Escribir8(dir+uint32(j), sel[j])
		}
		m.Memoria.Escribir8(dir+uint32(len(sel)), 0)
	}

	m := preparar()
	escribirSel(m, 0x800, "sharedAccelerometer")
	gestor := msgSend(m, 0x800, 0x6000, 0)
	if got := m.HLE.Instancias[gestor]; got != "UIAccelerometer" {
		t.Fatalf("sharedAccelerometer devolvio 0x%X (clase %q), esperaba el singleton UIAccelerometer", gestor, got)
	}
	escribirSel(m, 0x900, "setDelegate:")
	msgSend(m, 0x900, gestor, 0x4000)
	if m.HLE.DelegadoAcel != 0x4000 {
		t.Fatalf("DelegadoAcel = 0x%X, esperaba el objeto registrado 0x4000", m.HLE.DelegadoAcel)
	}
	if m.HLE.ClaseAcel != "AccelDelegate" {
		t.Fatalf("ClaseAcel = %q, esperaba AccelDelegate", m.HLE.ClaseAcel)
	}
	if !m.DespacharEventoTemporizador() {
		t.Fatal("la entrega del acelerometro no se despacho")
	}
	if m.Registros.R[15] != 0x7100 {
		t.Fatalf("IMP entregado = 0x%X, esperaba el del delegado registrado (0x7100), no el del app delegate (0x7000)", m.Registros.R[15])
	}
	if m.Registros.R[0] != 0x4000 {
		t.Fatalf("receptor de la entrega = 0x%X, esperaba el delegado registrado 0x4000", m.Registros.R[0])
	}

	// Sin setDelegate: previo se conserva el comportamiento historico:
	// entrega al app delegate con su IMP.
	m2 := preparar()
	if !m2.DespacharEventoTemporizador() {
		t.Fatal("sin registro, la entrega no se despacho")
	}
	if m2.Registros.R[15] != 0x7000 || m2.Registros.R[0] != 0x5000 {
		t.Fatalf("sin registro: IMP=0x%X receptor=0x%X, esperaba el app delegate (0x7000/0x5000)",
			m2.Registros.R[15], m2.Registros.R[0])
	}
}

func TestMemoriaHLE(t *testing.T) {
	m := Nueva(0x10000)
	for i, b := range []byte("abcabc") {
		m.Memoria.Escribir8(0x800+uint32(i), b)
	}
	// memchr('b') debe devolver la primera coincidencia.
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2] = 0x800, 'b', 6
	if err := m.Llamar("_memchr"); err != nil {
		t.Fatalf("memchr: %v", err)
	}
	if m.Registros.R[0] != 0x801 {
		t.Fatalf("memchr devolvió 0x%X", m.Registros.R[0])
	}
	// memcmp("abcabc", "abcabc", 6) = 0.
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2] = 0x800, 0x800, 6
	if err := m.Llamar("_memcmp"); err != nil || m.Registros.R[0] != 0 {
		t.Fatalf("memcmp = 0x%X, err=%v", m.Registros.R[0], err)
	}
	// memset debe devolver el destino y rellenar realmente.
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2] = 0x900, 0x41, 4
	if err := m.Llamar("_memset"); err != nil || m.Registros.R[0] != 0x900 {
		t.Fatalf("memset = 0x%X, err=%v", m.Registros.R[0], err)
	}
	for i := uint32(0); i < 4; i++ {
		if m.Memoria.Leer8(0x900+i) != 'A' {
			t.Fatalf("memset no escribió en 0x%X", 0x900+i)
		}
	}
}

func TestHeapPorEncimaDeSegmentos(t *testing.T) {
	m := Nueva(0x100000)
	imagen := &loader.Imagen{
		Entrada:   0x1000,
		Segmentos: map[uint32][]byte{0x1000: make([]byte, 0x20000)},
	}
	m.Imagen = imagen
	m.heap = baseHeap(imagen, m.Memoria.Tamano())
	if m.heap <= 0x21000 {
		t.Fatalf("heap=0x%X, debe quedar por encima de 0x21000", m.heap)
	}
	m.Registros.R[0] = 0x100
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc: %v", err)
	}
	if dir := m.Registros.R[0]; dir < 0x21000 {
		t.Fatalf("malloc devolvió 0x%X dentro del código", dir)
	}
	// La imagen pequeña de un demo conserva el heap bajo.
	if baseHeap(&loader.Imagen{Segmentos: map[uint32][]byte{0x8000: make([]byte, 0x28)}}, 0x10000) != 0x2000 {
		t.Fatal("demo pequeño no debe desplazar el heap")
	}
}

// avanceReservaHLE es el avance real del heap simulado al reservar datos bytes.
// Con IOS_HEAP_CANARIO=1 el stub malloc/calloc reserva además los 16 bytes del
// canario AL FINAL del bloque (E5, dyld.go:3130-3138 y :3170-3172), así que el
// heap avanza alineado+16. La expectativa condicional valida ambos modos en vez
// de desactivar el canario en estos tests.
func avanceReservaHLE(datos uint32) uint32 {
	avance := alinearHeap(datos)
	if heapCanario {
		avance += 16
	}
	return avance
}

func TestOperatorNewHLE(t *testing.T) {
	m := Nueva(0x10000)
	heapInicial := m.heap
	m.Registros.R[0] = 21
	if err := m.Llamar("__Znwm"); err != nil {
		t.Fatalf("operator new: %v", err)
	}
	// El asignador alinea a 16: 21 bytes ocupan 0x20; con canario, 0x30.
	avance := avanceReservaHLE(21)
	if m.Registros.R[0] != heapInicial || m.heap != heapInicial+avance {
		t.Fatalf("new: dir=0x%X heap=0x%X, esperado 0x%X/0x%X (avance=0x%X canario=%v)",
			m.Registros.R[0], m.heap, heapInicial, heapInicial+avance, avance, heapCanario)
	}
}

func TestCallocHLE(t *testing.T) {
	m := Nueva(0x10000)
	heapInicial := m.heap
	m.Registros.R[0] = 4
	m.Registros.R[1] = 5
	if err := m.Llamar("_calloc"); err != nil {
		t.Fatalf("calloc: %v", err)
	}
	dir := m.Registros.R[0]
	// 4*5 = 20 bytes → 0x20 alineados; con canario, 0x30.
	avance := avanceReservaHLE(20)
	if dir != heapInicial || m.heap != heapInicial+avance {
		t.Fatalf("dir=0x%X heap=0x%X, esperado 0x%X/0x%X (avance=0x%X canario=%v)",
			dir, m.heap, heapInicial, heapInicial+avance, avance, heapCanario)
	}
	for k := uint32(0); k < 20; k++ {
		if m.Memoria.Leer8(dir+k) != 0 {
			t.Fatalf("byte %d no puesto a cero", k)
		}
	}
	// Con canario, los 16 bytes finales de la reserva deben ser 0xC5 y no
	// cuentan como datos: la aserción de ceros anterior sigue siendo válida.
	if heapCanario {
		for k := uint32(0); k < 16; k++ {
			if got := m.Memoria.Leer8(dir + avance - 16 + k); got != patronCanario {
				t.Fatalf("byte de canario %d = 0x%X, esperado 0x%X", k, got, patronCanario)
			}
		}
	}
}

func TestStdioHLE(t *testing.T) {
	m := Nueva(0x10000)
	m.CargarRecursos(map[string][]byte{"Payload/Juego.app/sio2.lev": []byte("abc")})
	for i, b := range []byte("sio2.lev\x00") {
		m.Memoria.Escribir8(0x800+uint32(i), b)
	}
	m.Registros.R[0] = 0x800
	if err := m.Llamar("_fopen"); err != nil {
		t.Fatalf("fopen: %v", err)
	}
	h := m.Registros.R[0]
	if h == 0 || m.HLE.Archivos[h] == nil || m.HLE.Archivos[h].nombre == "" {
		t.Fatalf("handle = 0x%X, archivos = %+v", h, m.HLE.Archivos)
	}
	m.Registros.R[0] = 0x900
	m.Registros.R[1] = 1
	m.Registros.R[2] = 3
	m.Registros.R[3] = h
	if err := m.Llamar("_fread"); err != nil {
		t.Fatalf("fread: %v", err)
	}
	if m.Registros.R[0] != 3 ||
		string([]byte{m.Memoria.Leer8(0x900), m.Memoria.Leer8(0x901), m.Memoria.Leer8(0x902)}) != "abc" {
		t.Fatalf("fread r0=%d datos=%q", m.Registros.R[0], m.leerCadena(0x900))
	}
	m.Registros.R[0] = h
	m.Registros.R[1] = 1
	m.Registros.R[2] = 0
	if err := m.Llamar("_fseek"); err != nil {
		t.Fatalf("fseek: %v", err)
	}
	m.Registros.R[0] = h
	if err := m.Llamar("_ftell"); err != nil || m.Registros.R[0] != 1 {
		t.Fatalf("ftell = 0x%X, %v", m.Registros.R[0], err)
	}
}

func TestTemporizadorHLE(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.Registros.R[0] = 0x4000
	m.Registros.R[1] = 0x900
	for i, b := range []byte("scheduledTimerWithTimeInterval:target:selector:userInfo:repeats:\x00") {
		m.Memoria.Escribir8(0x900+uint32(i), b)
	}
	for i, b := range []byte("drawView\x00") {
		m.Memoria.Escribir8(0x800+uint32(i), b)
	}
	m.Registros.R[2] = 0x3F800000 // 1.0f
	m.Registros.R[13] = 0x200
	// AAPCS: target en [sp], selector en [sp+4], userInfo en [sp+8],
	// repeats en [sp+12].
	m.Memoria.Escribir32(0x200, 0x4000)
	m.Memoria.Escribir32(0x204, 0x800)
	m.Memoria.Escribir32(0x20C, 1)
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatalf("objc_msgSend: %v", err)
	}
	if m.HLE.Temporizador != "drawView" || m.HLE.Intervalo != 0x3F800000 || !m.HLE.Repeticion {
		t.Fatalf("temporizador = %+v", m.HLE)
	}
}

// TestObjCAceleracionHLE fija la semántica de los mensajes x/y/z que el
// callback -accelerometer:didAccelerate: envía al UIAcceleration sintético.
// TestFreadDestinoInvalido fija la protección que impide que un fread con
// destino nulo sobrescriba el código cargado.
// TestNSUserDefaultsHLE fija que integerForKey: devuelve un entero real en
// vez de dejar el receptor en R0 (que hacía que _difficulty leyera un puntero).
func TestNSUserDefaultsHLE(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	sel := uint32(0x800)
	for j, c := range "integerForKey:\x00" {
		m.Memoria.Escribir8(sel+uint32(j), byte(c))
	}
	clave := uint32(0x900)
	for j, c := range "difficulty\x00" {
		m.Memoria.Escribir8(clave+uint32(j), byte(c))
	}
	m.HLE.Defaults["difficulty"] = 7
	m.Registros.R[0] = 0x4000
	m.Registros.R[1] = sel
	m.Registros.R[2] = clave
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	if m.Registros.R[0] != 7 {
		t.Fatalf("integerForKey = %d, esperado 7", m.Registros.R[0])
	}
}

// TestNSUserDefaultsNSStringSintetico fija el camino que usan las puertas de
// nivel y el guardado de progreso de la app de referencia: la clave llega
// como NSString creado con stringWithUTF8String: (cabecera "NSKE" + bytes en
// +8), no como cadena C directa. Sin resolver esa clave, setInteger:forKey:
// escribiría bajo "" y integerForKey: nunca vería el progreso guardado.
func TestNSUserDefaultsNSStringSintetico(t *testing.T) {
	m := Nueva(0x20000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	escribir := func(dir uint32, s string) {
		for j := 0; j < len(s); j++ {
			m.Memoria.Escribir8(dir+uint32(j), s[j])
		}
		m.Memoria.Escribir8(dir+uint32(len(s)), 0)
	}
	// NSString *claveDePaso = [NSString stringWithUTF8String:"nivel_superado"]
	escribir(0x900, "stringWithUTF8String:")
	escribir(0xA00, "nivel_superado")
	m.Registros.R[0] = 0x4000
	m.Registros.R[1] = 0x900
	m.Registros.R[2] = 0xA00
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	clavePaso := m.Registros.R[0]

	// [defaults setInteger:8 forKey:claveDePaso]
	escribir(0xB00, "setInteger:forKey:")
	m.Registros.R[0] = 0x5000
	m.Registros.R[1] = 0xB00
	m.Registros.R[2] = 8
	m.Registros.R[3] = clavePaso
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	if got := m.HLE.Defaults["nivel_superado"]; got != 8 {
		t.Fatalf("Defaults[nivel_superado] = %d, esperado 8 (mapa: %v)", got, m.HLE.Defaults)
	}

	// El lector crea su propio NSString con el mismo texto (como la app:
	// escritor y lector no comparten objeto) y debe leer el valor guardado.
	m.Registros.R[0] = 0x4000
	m.Registros.R[1] = 0x900
	m.Registros.R[2] = 0xA00
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	claveLectura := m.Registros.R[0]
	if claveLectura == clavePaso {
		t.Fatalf("stringWithUTF8String: reutilizo el objeto escritor 0x%X", clavePaso)
	}
	escribir(0xC00, "integerForKey:")
	m.Registros.R[0] = 0x4000
	m.Registros.R[1] = 0xC00
	m.Registros.R[2] = claveLectura
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	if m.Registros.R[0] != 8 {
		t.Fatalf("integerForKey: tras setInteger = %d, esperado 8", m.Registros.R[0])
	}

	// Clave vacia (NSString de "") y clave no guardada: 0, como en Apple.
	escribir(0xD00, "")
	m.Registros.R[1] = 0x900
	m.Registros.R[2] = 0xD00
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	vacia := m.Registros.R[0]
	escribir(0xE00, "nivel_siguiente")
	m.Registros.R[1] = 0x900
	m.Registros.R[2] = 0xE00
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	otra := m.Registros.R[0]
	m.Registros.R[1] = 0xC00
	m.Registros.R[2] = vacia
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	if m.Registros.R[0] != 0 {
		t.Fatalf("integerForKey:(\"\") = %d, esperado 0", m.Registros.R[0])
	}
	m.Registros.R[2] = otra
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	if m.Registros.R[0] != 0 {
		t.Fatalf("integerForKey: sin guardar = %d, esperado 0", m.Registros.R[0])
	}
}

func TestFreadDestinoInvalido(t *testing.T) {
	m := Nueva(0x1200000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.CargarRecursos(map[string][]byte{"x.bin": []byte("abcdef")})
	sel := uint32(0x800)
	for j, c := range "x.bin\x00" {
		m.Memoria.Escribir8(sel+uint32(j), byte(c))
	}
	m.Registros.R[0] = sel
	if err := m.Llamar("_fopen"); err != nil {
		t.Fatal(err)
	}
	h := m.Registros.R[0]
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = 0, 1, 6, h
	if err := m.Llamar("_fread"); err != nil {
		t.Fatal(err)
	}
	if m.Registros.R[0] != 0 || m.Memoria.Leer8(0) != 0 {
		t.Fatalf("fread nulo: r0=%d byte0=%d", m.Registros.R[0], m.Memoria.Leer8(0))
	}
}

func TestObjCAceleracionHLE(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	dir := m.Memoria.Tamano() - 0x300
	for k, v := range []float64{1, 2, 3} {
		bits := math.Float64bits(v)
		m.Memoria.Escribir32(dir+uint32(k)*8, uint32(bits))
		m.Memoria.Escribir32(dir+uint32(k)*8+4, uint32(bits>>32))
	}
	for k, selector := range []string{"x", "y", "z"} {
		selDir := uint32(0x800 + k*4)
		for j, c := range selector + "\x00" {
			m.Memoria.Escribir8(selDir+uint32(j), byte(c))
		}
		m.Registros.R[0] = dir
		m.Registros.R[1] = selDir
		if err := m.Llamar("_objc_msgSend"); err != nil {
			t.Fatalf("%s: %v", selector, err)
		}
		bits := uint64(m.Registros.R[0]) | uint64(m.Registros.R[1])<<32
		if got := math.Float64frombits(bits); got != float64(k+1) {
			t.Fatalf("%s = %v, esperado %d", selector, got, k+1)
		}
	}
}

func TestRecursosSobrevivenReinicio(t *testing.T) {
	m := Nueva(0x10000)
	m.CargarRecursos(map[string][]byte{"icon.png": {1, 2, 3}})
	if err := m.Reiniciar(); err == nil {
		t.Fatal("Reiniciar sin imagen debió fallar")
	}
	if string(m.Recursos["icon.png"]) != string([]byte{1, 2, 3}) {
		t.Fatalf("recursos = %v", m.Recursos)
	}
}

func TestPlanificadorCooperativo(t *testing.T) {
	datos := cargarDemo(t, "hud")
	p := NuevoPlanificador(2, 0x10000)
	if err := p.Cargar(0, datos); err != nil {
		t.Fatalf("cargar hilo 0: %v", err)
	}
	if err := p.Cargar(1, datos); err != nil {
		t.Fatalf("cargar hilo 1: %v", err)
	}
	if err := p.Ejecutar(200); err != nil {
		t.Fatalf("ejecutar hilos: %v", err)
	}
	if !p.Terminados() {
		t.Fatal("no terminaron todos los hilos")
	}
	snaps := p.Instantaneas()
	if len(snaps) != 2 {
		t.Fatalf("instantáneas = %d", len(snaps))
	}
	for i, snap := range snaps {
		if !snap.Terminada || snap.Pasos != 46 {
			t.Fatalf("hilo %d: pasos=%d terminada=%v", i, snap.Pasos, snap.Terminada)
		}
	}
	valor0, _ := p.Maquinas[0].LeerSimbolo("resultado")
	valor1, _ := p.Maquinas[1].LeerSimbolo("resultado")
	if valor0 != 55 || valor1 != 55 {
		t.Fatalf("resultados = %d, %d; esperados 55, 55", valor0, valor1)
	}
}

func TestDemoAArch64(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "a64")); err != nil {
		t.Fatalf("cargar demo AArch64: %v", err)
	}
	if err := m.Ejecutar(20); err != nil {
		t.Fatalf("ejecutar demo AArch64: %v", err)
	}
	snap := m.Instantanea()
	if snap.Modo != "aarch64" || snap.PC64 != "0000000000008014" {
		t.Fatalf("modo=%q pc64=%q", snap.Modo, snap.PC64)
	}
	if snap.Registros64[0] != "000000000000002A" || snap.Registros64[1] != "000000000000002A" {
		t.Fatalf("x0=%s x1=%s", snap.Registros64[0], snap.Registros64[1])
	}
	valor := uint64(m.Memoria.Leer32(0x100)) | uint64(m.Memoria.Leer32(0x104))<<32
	if valor != 42 {
		t.Fatalf("memoria[0x100] = %d, esperado 42", valor)
	}
	if !snap.Terminada || len(m.SVCs) != 1 || m.SVCs[0] != 0 {
		t.Fatalf("terminada=%v svcs=%v", snap.Terminada, m.SVCs)
	}
}

func TestDemoAArch64Pares(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "a64c")); err != nil {
		t.Fatalf("cargar a64c: %v", err)
	}
	if err := m.Ejecutar(20); err != nil {
		t.Fatalf("ejecutar a64c: %v", err)
	}
	snap := m.Instantanea()
	if snap.Registros64[3] != "0000000000000011" || snap.Registros64[4] != "0000000000000023" ||
		snap.Registros64[5] != "0000000000008024" {
		t.Fatalf("x3=%s x4=%s x5=%s", snap.Registros64[3], snap.Registros64[4], snap.Registros64[5])
	}
}

func TestDemoAArch64Bytes(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "a64d")); err != nil {
		t.Fatalf("cargar a64d: %v", err)
	}
	if err := m.Ejecutar(20); err != nil {
		t.Fatalf("ejecutar a64d: %v", err)
	}
	snap := m.Instantanea()
	if snap.Registros64[1] != "0000000000000034" || snap.Registros64[30] != "0000000000008020" {
		t.Fatalf("x1=%s lr=%s", snap.Registros64[1], snap.Registros64[30])
	}
	if !snap.Terminada {
		t.Fatalf("no terminó: pasos=%d pc=%s", snap.Pasos, snap.PC64)
	}
}

func TestDemoThumbPila(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "thumb-pila")); err != nil {
		t.Fatalf("cargar demo pila: %v", err)
	}
	if err := m.Ejecutar(20); err != nil {
		t.Fatalf("ejecutar demo pila: %v", err)
	}
	if m.Registros.R[0] != 0x11 || m.Registros.R[1] != 0x22 || m.Registros.R[13] != 0x200 {
		t.Fatalf("r0=0x%X r1=0x%X sp=0x%X", m.Registros.R[0], m.Registros.R[1], m.Registros.R[13])
	}
}

func TestInstantaneaJSON(t *testing.T) {
	m := ejecutarDemo(t, "hud")
	texto, err := m.InstantaneaJSON()
	if err != nil {
		t.Fatalf("serializar: %v", err)
	}
	var snap Instantanea
	if err := json.Unmarshal([]byte(texto), &snap); err != nil {
		t.Fatalf("JSON inválido: %v\n%s", err, texto)
	}
	if snap.PC == "" || len(snap.Registros) != 16 || snap.Desensamblado == "" {
		t.Fatalf("instantánea incompleta: %+v", snap)
	}
	if !strings.Contains(texto, "\"resultado\":\"00000104\"") {
		t.Fatalf("el JSON no contiene el símbolo resultado: %s", texto)
	}
}

func TestReiniciar(t *testing.T) {
	m := ejecutarDemo(t, "hud")
	antes := m.Pasos
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("reiniciar: %v", err)
	}
	if m.Pasos != 0 || m.Registros.R[15] != 0x8000 || m.terminada {
		t.Fatalf("reinicio incompleto: pasos=%d pc=0x%X terminada=%v", m.Pasos, m.Registros.R[15], m.terminada)
	}
	if err := m.Ejecutar(256); err != nil {
		t.Fatalf("re-ejecución: %v", err)
	}
	if m.Pasos != antes {
		t.Fatalf("pasos tras reinicio = %d, esperado %d", m.Pasos, antes)
	}
}

func TestObjCTouchHLE(t *testing.T) {
	m := Nueva(0x100000)
	selectores := map[string]uint32{
		"allTouches":              0x500,
		"count":                   0x510,
		"objectAtIndex:":          0x520,
		"locationInView:":         0x540,
		"previousLocationInView:": 0x560,
	}
	for sel, dir := range selectores {
		for i, b := range []byte(sel + "\x00") {
			m.Memoria.Escribir8(dir+uint32(i), b)
		}
	}
	set := m.Memoria.Tamano() - 0x800
	touch := m.Memoria.Tamano() - 0x7C0
	m.Registros.R[0], m.Registros.R[1] = 0, selectores["allTouches"]
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	if m.Registros.R[0] != set {
		t.Fatalf("allTouches = 0x%X, esperado 0x%X", m.Registros.R[0], set)
	}
	// Con un toque inyectado el conjunto tiene un elemento.
	m.toqueActivo = true
	m.Registros.R[0], m.Registros.R[1] = set, selectores["count"]
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	if m.Registros.R[0] != 1 {
		t.Fatalf("count = %d", m.Registros.R[0])
	}
	m.Registros.R[0], m.Registros.R[1] = set, selectores["objectAtIndex:"]
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	if m.Registros.R[0] != touch {
		t.Fatalf("objectAtIndex: = 0x%X", m.Registros.R[0])
	}
	m.Registros.R[0], m.Registros.R[1] = touch, selectores["locationInView:"]
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatal(err)
	}
	if m.Registros.R[0] != math.Float32bits(340) || m.Registros.R[1] != math.Float32bits(100) {
		t.Fatalf("locationInView: = %f,%f", math.Float32frombits(m.Registros.R[0]), math.Float32frombits(m.Registros.R[1]))
	}
	// Variante stret (la que usa la app para CGPoint): r0 = buffer oculto,
	// r1 = self, r2 = selector. Debe escribir el CGPoint en el buffer.
	buffer := uint32(0x700)
	m.Memoria.Escribir32(buffer, 0xDEADBEEF)
	m.Memoria.Escribir32(buffer+4, 0xDEADBEEF)
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2] = buffer, touch, selectores["locationInView:"]
	if err := m.Llamar("_objc_msgSend_stret"); err != nil {
		t.Fatal(err)
	}
	if m.Memoria.Leer32(buffer) != math.Float32bits(340) || m.Memoria.Leer32(buffer+4) != math.Float32bits(100) {
		t.Fatalf("stret locationInView: = %f,%f",
			math.Float32frombits(m.Memoria.Leer32(buffer)), math.Float32frombits(m.Memoria.Leer32(buffer+4)))
	}
}

// TestProfundidadOcultaSinImportarElOrden comprueba que el z-buffer decide qué
// triángulo se ve: el mismo cuadrado se pinta primero lejos y luego cerca, y
// luego al revés. Sin prueba de profundidad el resultado dependería del orden
// de dibujo; con ella gana siempre el cercano.
func TestProfundidadOcultaSinImportarElOrden(t *testing.T) {
	const cruce = 0.0
	for _, orden := range []string{"lejos-primero", "cerca-primero"} {
		e := nuevoEstadoHLE()
		e.glViewport(0, 0, 40, 40)
		e.ColorLimpio = [4]uint8{0, 0, 0, 0}
		e.glClear(0x4000)
		tri := func(z float32, color uint32) {
			e.glColor(math.Float32bits(float32(color)/255), math.Float32bits(0), math.Float32bits(0), math.Float32bits(1))
			// Cuadrado que cubre el centro, con w=1 y z en coordenadas de recorte.
			e.trianguloZ(-0.8, -0.8, z, 1, 0.8, -0.8, z, 1, 0.8, 0.8, z, 1, true)
			e.trianguloZ(-0.8, -0.8, z, 1, 0.8, 0.8, z, 1, -0.8, 0.8, z, 1, true)
		}
		cerca := func() { tri(-0.5, 255) }
		lejos := func() { tri(0.5, 128) }
		if orden == "lejos-primero" {
			lejos()
			cerca()
		} else {
			cerca()
			lejos()
		}
		i := (20*e.Ancho + 20) * 4
		if e.Framebuffer[i] != 255 {
			t.Fatalf("%s: el píxel central debería ser el triángulo cercano (255), dio %d",
				orden, e.Framebuffer[i])
		}
		// El triángulo lejano no debe haber tocado la profundidad del centro.
		if d := e.Profundidad[20*e.Ancho+20]; d > -0.49 {
			t.Fatalf("%s: profundidad del centro = %v, se esperaba ≈ -0.5", orden, d)
		}
		_ = cruce
	}
}

// free devuelve el bloque al mapa y malloc lo reutiliza: sin esta fusión el
// bump allocator agotaba el margen de memoria al arrancar Bullet.
func TestHeapReutilizaBloquesLiberados(t *testing.T) {
	// La build iPad usa el asignador con reutilización; la iPhone conserva
	// el bump canónico (ver heapEsBump).
	m := Nueva(0x90000)
	m.Memoria.Escribir32(0x81B44, 0x819A0)
	m.Registros.R[0] = 0x40
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc: %v", err)
	}
	primero := m.Registros.R[0]
	finTrasPrimero := m.heap
	m.Registros.R[0] = primero
	if err := m.Llamar("_free"); err != nil {
		t.Fatalf("free: %v", err)
	}
	// Mismo tamaño: la política por defecto (tamaño exacto) reutiliza el hueco.
	m.Registros.R[0] = 0x40
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc 2: %v", err)
	}
	if m.Registros.R[0] != primero {
		t.Fatalf("malloc reutilizó 0x%X, esperado 0x%X", m.Registros.R[0], primero)
	}
	if m.heap != finTrasPrimero {
		t.Fatalf("heap creció a 0x%X con un hueco libre de sobra (era 0x%X)", m.heap, finTrasPrimero)
	}
}

// Al partir un hueco, el recorte debe aplicarse al array vivo: si se escribe a
// través de un puntero invalidado por append, el bloque entregado sigue libre y
// la siguiente reserva devuelve la misma dirección. Con dos reservas vivas
// solapadas, la estructura de archivo de sio2 pisaba el estado de inflate y el
// ZIP dejaba de entregar datos.
func TestHeapNoEntregaDosVecesLaMismaDireccion(t *testing.T) {
	m := Nueva(0x2000000)
	m.Memoria.Escribir32(0x81B44, 0x819A0)
	// La política por defecto no divide huecos; esta prueba cubre el camino
	// de división, que sigue existiendo como variante seleccionable.
	m.heapPolitica = "primera"

	// Bloque grande, liberado, y dos reservas pequeñas que lo parten.
	m.Registros.R[0] = 0x200
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc grande: %v", err)
	}
	grande := m.Registros.R[0]
	m.Registros.R[0] = grande
	if err := m.Llamar("_free"); err != nil {
		t.Fatalf("free grande: %v", err)
	}

	m.Registros.R[0] = 0x114
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc 1: %v", err)
	}
	primera := m.Registros.R[0]
	m.Registros.R[0] = 0x30
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc 2: %v", err)
	}
	segunda := m.Registros.R[0]

	if primera != grande {
		t.Fatalf("la primera reserva no reutilizó el hueco: 0x%X vs 0x%X", primera, grande)
	}
	if segunda == primera {
		t.Fatalf("dos reservas vivas recibieron la misma dirección 0x%X", primera)
	}
	vivas := 0
	for _, b := range m.heapMapa {
		if !b.libre && b.dir == primera {
			vivas++
		}
	}
	if vivas != 1 {
		t.Fatalf("el bloque 0x%X quedó marcado como libre tras entregarse", primera)
	}
}

// TestEnumeracionRapidaToques fija la semántica de
// countByEnumeratingWithState:objects:count: sobre el NSSet sintético: la
// primera llamada entrega un elemento y la segunda cero, para que el bucle
// `for (UITouch *t in [event allTouches])` del handler de la app termine.
func TestEnumeracionRapidaToques(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	sel := uint32(0x800)
	for j, c := range "countByEnumeratingWithState:objects:count:\x00" {
		m.Memoria.Escribir8(sel+uint32(j), byte(c))
	}
	estado := uint32(0x900)
	llamar := func() uint32 {
		m.Registros.R[0] = 0x4000
		m.Registros.R[1] = sel
		m.Registros.R[2] = estado
		m.Registros.R[3] = 0x980
		if err := m.Llamar("_objc_msgSend"); err != nil {
			t.Fatal(err)
		}
		return m.Registros.R[0]
	}
	// Sin toque inyectado el conjunto está vacío, como en el dispositivo.
	if n := llamar(); n != 0 {
		t.Fatalf("enumeración sin toque = %d, esperado 0", n)
	}
	m.toqueActivo = true
	if n := llamar(); n != 1 {
		t.Fatalf("primera enumeración = %d, esperado 1", n)
	}
	items := m.Memoria.Leer32(estado + 4)
	if items == 0 || m.Memoria.Leer32(items) != m.Memoria.Tamano()-0x7C0 {
		t.Fatalf("itemsPtr=0x%X no apunta al toque sintético", items)
	}
	if m.Memoria.Leer32(estado+8) == 0 {
		t.Fatal("mutationsPtr sin fijar")
	}
	if n := llamar(); n != 0 {
		t.Fatalf("segunda enumeración = %d, esperado 0", n)
	}
}

// TestEnviarToquePasaEvento fija que touchesEnded:withEvent: recibe un UIEvent
// no nulo: con r2=0 el handler hacía msgSend(nil, allTouches) y no encolaba
// ningún toque en el motor.
func TestEnviarToquePasaEvento(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Vista = "EAGLView"
	m.HLE.VistaObjeto = 0x4000
	m.HLE.Metodos["EAGLView"] = map[string]uint32{"touchesEnded:withEvent:": 0x5001}
	if err := m.EnviarToque(10, 20); err != nil {
		t.Fatal(err)
	}
	if evento := m.Memoria.Tamano() - 0x900; m.Registros.R[2] != evento {
		t.Fatalf("evento = 0x%X, esperado 0x%X", m.Registros.R[2], evento)
	}
	if m.Registros.R[15] != 0x5001 {
		t.Fatalf("pc = 0x%X, esperado 0x5001", m.Registros.R[15])
	}
	if m.TocX != 10 || m.TocY != 20 {
		t.Fatalf("toque = %v,%v", m.TocX, m.TocY)
	}
}

// TestRelojPorCuadros fija que el reloj por cuadros avanza msPorCuadro por
// swap y que sin él manda el reloj por pasos.
func TestRelojPorCuadros(t *testing.T) {
	m := Nueva(0x100000)
	antReloj, antMs := relojCuadros, msPorCuadro
	defer func() { relojCuadros, msPorCuadro = antReloj, antMs }()
	relojCuadros, msPorCuadro = true, 100
	m.cuadros = 7
	if v := m.msTranscurridos(); v != 700 {
		t.Fatalf("msTranscurridos = %d, esperado 700", v)
	}
	relojCuadros = false
	if v := m.msTranscurridos(); v != 0 {
		t.Fatalf("sin reloj por cuadros = %d, esperado 0 con 0 pasos", v)
	}
}

// TestFijarMsPorCuadroConservaTiempo fija que cambiar el dt en caliente no
// hace retroceder el reloj de dispositivo y que el avance posterior usa el dt
// nuevo.
func TestFijarMsPorCuadroConservaTiempo(t *testing.T) {
	m := Nueva(0x100000)
	antReloj, antMs, antDes := relojCuadros, msPorCuadro, msDesfase
	defer func() { relojCuadros, msPorCuadro, msDesfase = antReloj, antMs, antDes }()
	relojCuadros, msPorCuadro, msDesfase = true, 100, 0
	m.cuadros = 10
	antes := m.msTranscurridos() // 1000
	m.FijarMsPorCuadro(20)
	if v := m.msTranscurridos(); v != antes {
		t.Fatalf("el reloj salto al cambiar el dt: %d -> %d", antes, v)
	}
	m.cuadros++
	if v := m.msTranscurridos(); v != antes+20 {
		t.Fatalf("tras un cuadro se esperaba %d, hay %d", antes+20, v)
	}
}
