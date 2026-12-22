package maquina

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"nucleo/core"
	"nucleo/cpu"
	"nucleo/loader"
)

// Valor por defecto de NSUserDefaults para la dificultad. Con 3 se obtiene
// de forma determinista el framebuffer de referencia (64171); 2 da 47567 y
// 1 da 64487. La ejecución sin este servicio leía un puntero basura.
var dificultadPorDefecto uint32 = 3

// Un dispositivo calibrado guarda calibmode=8. Con 0 la app aplica 6 y
// salta la rama que lee la aceleración y comprueba las puertas.
var calibracionGuardada uint32 = 8

// Un dispositivo que ya pasó la pantalla de bienvenida guarda
// showed_welcome=1. Con 0 (valor por defecto) la app muestra el howtoplay y
// pone el resource en estado 2, por lo que stepSimulation recibe dt=0.
var bienvenidaVista uint32 = 0

// useThumbPad es el valor de NSUserDefaults de `use_thumb_pad`: con 1 la app
// usa el mando táctil (touchpad) en lugar del acelerómetro. Es una preferencia
// del usuario, no estado de partida.
var useThumbPad uint32 = 0

// MarcarBienvenidaVista salta la pantalla de instrucciones, como ocurre en el
// dispositivo después de que el usuario la descarta. La build web no tiene
// variables de entorno y necesita esta vía explícita para entrar en juego.
func MarcarBienvenidaVista() { bienvenidaVista = 1 }

var depurarMarco = os.Getenv("IOS_DEBUG_MARCO") != ""

var relojEpoch = os.Getenv("IOS_RELOJ_EPOCH") == "1"

var ovInfoHLE = os.Getenv("IOS_OV_INFO") == "1"

var preservarVG = os.Getenv("IOS_PRESERVE_VG") == "1"

func init() {
	if s := os.Getenv("IOS_CALIB"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 32); err == nil {
			calibracionGuardada = uint32(v)
		}
	}
	if os.Getenv("IOS_WELCOME") == "1" {
		bienvenidaVista = 1
	}
	if os.Getenv("IOS_TOUCHPAD") == "1" {
		useThumbPad = 1
	}
	if s := os.Getenv("IOS_DIFFICULTY"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 32); err == nil {
			dificultadPorDefecto = uint32(v)
		}
	}
}

var hudN int

var (
	depurarGL      = os.Getenv("IOS_DEBUG_GL") != ""
	depurarHLE     = os.Getenv("IOS_DEBUG_HLE") != ""
	depurarRealloc = os.Getenv("IOS_DEBUG_REALLOC") != ""
	depurarAcel    = os.Getenv("IOS_DEBUG_ACEL") != ""
	depurarAcelEv  = os.Getenv("IOS_DUMP_ACEL_EVENT") != ""
	depurarF61C    = os.Getenv("IOS_DUMP_F61C") != ""
	// El reloj HLE se activa con IOS_RELOJ=1: con él el juego cambia de estado
	// y el framebuffer difiere del de referencia, así que no se habilita por
	// defecto hasta verificar qué versión refleja mejor la app real.
	relojHLE  = os.Getenv("IOS_RELOJ") == "1"
	relojCero = os.Getenv("IOS_RELOJ") == "0"
)

// ActivarReloj habilita el reloj HLE para la build web. Sin él el juego no
// avanza de estado y la bola permanece en la pantalla de instrucciones.
func ActivarReloj() { relojHLE = true }

// ActivarAcelerometroHLE habilita la entrega del callback del acelerómetro
// durante la partida en la build web: es el equivalente a IOS_ACEL_HLE=1 del
// arnés nativo, que en wasm no tiene variables de entorno. Sin él la rama de
// Paso nunca entrega la muestra (la vía de frontera del run loop apenas se
// visita durante la partida) y la inclinación solo llega por el par de
// giroscopio. Quien la activa decide el alcance: en la build anterior el
// cuadro canónico depende del acelerómetro apagado.
func ActivarAcelerometroHLE() { acelHLE = true }

// AplicarAcelerometroPorBuild fija la entrega del acelerómetro según la
// build cargada en esta máquina: activa para la build iPad y desactiva
// para el resto. Es un estado de sesión (variable de paquete), así que
// sin esta simetría activar para iPad dejaba los callbacks activos al
// cargar después otro build en la misma sesión; con ella el estado sigue
// siempre a la imagen cargada.
func (m *Maquina) AplicarAcelerometroPorBuild() {
	if m.buildIPad() {
		acelHLE = true
	} else {
		acelHLE = false
	}
}

// ActivarMetaAuto conecta la ruta nativa level_end_check (0x9CC8) con el
// instante en que el propio juego activa _level_time. Esa ventana dura pocos
// pasos, así que sondearla desde JavaScript la pierde casi siempre.
func (m *Maquina) ActivarMetaAuto() { m.metaAuto = true; m.metaHecha = false }

// DiagnosticoRama devuelve contadores y registros de la rama de
// templateRender que escribe _level_time, para comparar arnés y navegador.
func (m *Maquina) DiagnosticoRama() (uint32, uint32, uint32, uint32, uint32, uint32, uint32, uint32) {
	return m.diagDe90, m.diagDe90Val, m.diagDed4, m.diagDed4R2, m.diagDed4R3,
		m.diagDed4R4, m.diagDed8, m.diagDedc
}

// heapCanario activa el diagnóstico de desbordamientos: deja 16 bytes de
// relleno tras cada asignación del heap simulado y los comprueba cada millón
// de pasos. Detecta el bloque que desborda, no sólo el que resulta dañado.
var heapCanario = os.Getenv("IOS_HEAP_CANARIO") == "1"

// depurarMatriz registra las matrices degeneradas que la app entrega a
// glMultMatrixf (alguna fila entera a cero): localiza el cálculo que las
// produce sin volcar las miles de llamadas correctas.
var depurarMatriz = os.Getenv("IOS_DUMP_MATRIZ") != ""

// dibujosDepurados limita los volcados de IOS_DUMP_DRAW.
var dibujosDepurados int

// Ventana de mensajes ObjC a trazar ("desde:hasta"): sirve para ver qué
// selectores consulta la app al calcular el viewport.
var (
	msgVentanaTexto = os.Getenv("IOS_DUMP_MSG")
	msgDesde        = 0
	msgHasta        = 0
	msgVistos       int
	msgFiltro       = os.Getenv("IOS_DUMP_MSG_FILTRO")
)

func init() {
	if msgVentanaTexto != "" {
		fmt.Sscanf(msgVentanaTexto, "%d:%d", &msgDesde, &msgHasta)
	}
}

var matricesDegeneradas int

// depurarViewport traza los argumentos de glViewport: un tamaño inválido deja
// Ancho/Alto sin actualizar y, antes, también el buffer de profundidad.
var depurarViewport = os.Getenv("IOS_DUMP_VIEWPORT") != ""

var viewportsVistos int

const patronCanario = 0xC5

const svcScanf uint32 = 0x303
const svcVertexGroup uint32 = 0x306
const svcOvInfo uint32 = 0x307
const svcElapsed uint32 = 0x1E
const svcFopenDirect uint32 = 0x1F
const svcSwap uint32 = 0x20
const svcRunLoop uint32 = 0x24
const svcStringCmp uint32 = 0x21
const svcDistancia uint32 = 0x22
const svcQuatMul uint32 = 0x23

// Resolver aplica la tabla dyld del cargador a los símbolos undefined de la
// imagen. Cada resolución se registra como evento observable, incluidos los
// símbolos sin proveedor (no se silencian).
func (m *Maquina) Resolver() {
	if m.Imagen == nil {
		return
	}
	// Un símbolo que la propia imagen define no se importa: si además aparece
	// en la lista de indefinidos (referencias débiles o duplicados del
	// symtab), darle trampolina escribe su dirección SVC en los punteros de
	// datos. Con `__ZTV20btDefaultMotionState` eso dejaba el vptr del estado
	// de movimiento apuntando a una trampolina y `btRigidBody::
	// setupRigidBody` llamaba a `svc #0x282` como si fuera código.
	definidos := make([]string, 0, len(m.Imagen.Indefinidos))
	for _, nombre := range m.Imagen.Indefinidos {
		if _, local := m.Imagen.Simbolos[nombre]; local {
			continue
		}
		definidos = append(definidos, nombre)
	}
	m.Resoluciones = loader.ResolverDyld(definidos)
	m.Dependencias = loader.ResolverDependencias(m.Imagen.Dependencias)
	for _, dependencia := range m.Dependencias {
		if dependencia.Resuelta {
			m.Marcos[dependencia.Proveedor] = "activo"
			m.Diag.Evento("dyld", "dependencia "+dependencia.Nombre+" -> "+dependencia.Proveedor)
		} else {
			m.Diag.Evento("dyld", "dependencia "+dependencia.Nombre+" sin proveedor HLE")
		}
	}
	for _, resolucion := range m.Resoluciones {
		if resolucion.Resuelta {
			m.Diag.Evento("dyld", fmt.Sprintf("%s resuelto por %s (svc #%d)",
				resolucion.Nombre, resolucion.Proveedor, resolucion.Servicio))
		} else {
			m.Diag.Evento("dyld", fmt.Sprintf("%s sin proveedor HLE", resolucion.Nombre))
		}
	}

	// Enlace perezoso: cada símbolo (incluso el no provisto) recibe una
	// trampolina ejecutable. El binario llama a BL contra su dirección y la
	// trampolina despacha por nombre de símbolo al ejecutar su SVC enlazado.
	// El IPA tiene un segmento en 0x1000..0xAD000: colocar las trampolinas
	// en 0x3000 las mezclaba con datos de la app (fread escribía sobre
	// ellas). Si hay solape, se reubican por encima de todos los segmentos.
	baseTramp := uint32(0x3000)
	if m.Imagen != nil {
		// El máximo final es independiente del orden de iteración del mapa:
		// un bucle con solapes sucesivos daba bases distintas entre Cargar y
		// Reiniciar, y a veces colocaba stubs dentro de un segmento.
		var fin, inicio uint64
		primero := true
		for dir, segmento := range m.Imagen.Segmentos {
			if uint64(dir)+uint64(len(segmento)) > fin {
				fin = uint64(dir) + uint64(len(segmento))
			}
			if primero || uint64(dir) < inicio {
				inicio = uint64(dir)
				primero = false
			}
		}
		// Sólo las imágenes grandes (IPA real) tienen segmentos que empiezan
		// por debajo de 0x3000; las demos caben en 64 KiB y usan 0x3000.
		if m.Memoria.Tamano() > 0x110000 && 0x3000 >= inicio && 0x3000 < fin {
			baseTramp = uint32((fin + 0x1000 + 7) &^ 7)
		}
	}
	if uint64(baseTramp)+uint64(len(m.Resoluciones))*8+8 > uint64(m.Memoria.Tamano()) {
		baseTramp = 0x3000
	}
	for i, resolucion := range m.Resoluciones {
		dir := baseTramp + uint32(i)*8
		numero := core.SvcDyldBase + uint32(i)
		// La trampolina arranca sin enlazar: su SVC es un marcador de
		// enlace perezoso. La primera llamada parchea la palabra con el
		// SVC definitivo antes de despachar el símbolo. Los dos rangos son
		// disjuntos para que un mismo número no represente dos símbolos.
		sinEnlazar := core.SvcDyldLazy + uint32(i)
		m.Memoria.Escribir32(dir, 0xEF000000|sinEnlazar)
		m.Memoria.Escribir32(dir+4, 0xE12FFF1E) // BX lr: vuelta al llamador
		m.Trampolinas[numero] = resolucion.Nombre
		m.Trampolinas[sinEnlazar] = resolucion.Nombre
		// El evento se registra en cada SVC (decenas de miles por ejecución).
		// Formatearlo aquí una sola vez evita un fmt.Sprintf por SVC.
		m.MensajesSVC[numero] = fmt.Sprintf("svc #%d -> %s", numero, resolucion.Nombre)
		m.MensajesSVC[sinEnlazar] = fmt.Sprintf("svc #%d -> %s", sinEnlazar, resolucion.Nombre)
		m.SvcReales[resolucion.Nombre] = numero
		m.StubDirs[resolucion.Nombre] = dir
		m.Enlaces[resolucion.Nombre] = fmt.Sprintf("0x%X/%s", dir, resolucion.Proveedor)
		m.Diag.Evento("dyld", fmt.Sprintf("trampolina %s en 0x%X (svc #%d, pendiente)",
			resolucion.Nombre, dir, numero))
	}

	// implementaciones reales, no sólo a objetos sintéticos del HLE.
	clasesPorNombre := make(map[string]uint32)
	for dir, nombre := range m.Imagen.ObjCClases {
		m.HLE.Clases[dir] = nombre
		clasesPorNombre[nombre] = dir
	}
	// Los símbolos _OBJC_CLASS_$_X son punteros a datos, no funciones: se
	// enlazan a la dirección real de la clase, nunca a una trampolina SVC.
	for nombre, dir := range clasesPorNombre {
		simbolo := "_OBJC_CLASS_$_" + nombre
		if _, existe := m.StubDirs[simbolo]; existe {
			m.StubDirs[simbolo] = dir
			m.Enlaces[simbolo] = fmt.Sprintf("0x%X/%s (clase)", dir, nombre)
		}
	}
	for clase, metodos := range m.Imagen.ObjCMetodos {
		m.HLE.Metodos[clase] = metodos
	}

	// dyld resuelve las referencias a clases externas (__objc_classrefs).
	// En este IPA el slot que ES1Renderer init usa para EAGLContext sigue
	// a cero en el fichero: sin él, [[EAGLContext alloc] initWithAPI:]
	// recibe un receptor nulo, `setCurrentContext:` devuelve 0 y el init
	// decide que falló (devuelve nil), dejando el ivar renderer a cero.
	if m.Imagen != nil && m.Memoria.Tamano() > 0x110000 &&
		m.Memoria.Leer32(0x81B4C) == 0 {
		clase := m.HLE.SiguienteObj
		m.HLE.SiguienteObj += 4
		m.HLE.Clases[clase] = "EAGLContext"
		m.Memoria.Escribir32(0x81B4C, clase)
		m.Diag.Evento("dyld", fmt.Sprintf("EAGLContext -> clase sintética 0x%X", clase))
	}

	// recibe toques en este entorno. Publicamos el estado de "partida" para
	// que su propio `sio2ResourceRender` entre en la rama 3D.
	if m.Memoria.Tamano() > 0x110000 {
		m.Memoria.Escribir32(0xAFF70, 0)
		m.Memoria.Escribir32(0xAFFE0, 1)
	}

	if m.Memoria.Tamano() > 0x110000 {
		dir := uint32(0x3C198)
		if m.Memoria.Leer32(dir) == 0xE92D000E {
			m.Memoria.Escribir32(dir, 0xEF000000|svcScanf)
			m.Memoria.Escribir32(dir+4, 0xE12FFF1E)
		}
	}

	if ovInfoHLE && m.Memoria.Tamano() > 0x110000 {
		dir := uint32(0x1373C)
		if m.Memoria.Leer32(dir) == 0xE5903004 {
			m.Memoria.Escribir32(dir, 0xEF000000|svcOvInfo)
			m.Memoria.Escribir32(dir+4, 0xE12FFF1E)
		}
	}

	if m.Memoria.Tamano() > 0x110000 {
		// sio2GetElapsedTime usa VFP escalar (vmov/vcvt/vmul) que el
		// intérprete aún no modela. Se sustituye por el reloj HLE, igual
		// que gettimeofday: devuelve milisegundos transcurridos.
		dir := uint32(0x6A7FC)
		if m.Memoria.Leer16(dir) == 0xB580 && m.Memoria.Leer16(dir+2) == 0xAF00 {
			// Thumb: SVC de 16 bits y `bx lr` de 16 bits. Un SVC A32 de
			// 32 bits dejaría su media palabra alta como opcode de 16 bits
			// y el intérprete entraría en el cuerpo de la función original.
			m.Memoria.Escribir16(dir, 0xDF00|uint16(svcElapsed))
			m.Memoria.Escribir16(dir+2, 0x4770)
		}
	}
	if m.Memoria.Tamano() > 0x110000 {
		// zlib llama a su callback _fopen_file_func; en esta build la
		// trampolina anidada corrompía LR y la función volvía a entrar.
		// La envoltura sólo hace fopen(nombre, modo): se sustituye por
		// el servicio HLE directo con el mismo efecto.
		dir := uint32(0x60DD4)
		if m.Memoria.Leer16(dir) == 0xB580 && m.Memoria.Leer16(dir+2) == 0xAF00 {
			m.Memoria.Escribir16(dir, 0xDF00|uint16(svcFopenDirect))
			m.Memoria.Escribir16(dir+2, 0x4770)
		}
	}
	if m.Memoria.Tamano() > 0x110000 {
		// btQuaternion::operator* usa VMLA/VMLS vectorial que el intérprete
		// no modela: dejaba la componente Y del transform de la bola con un
		// valor no finito. Se calcula con la fórmula escalar del producto.
		dirQ := uint32(0x17044)
		if m.Memoria.Leer16(dirQ) == 0xED2D && m.Memoria.Leer16(dirQ+2) == 0x8B04 {
			m.Memoria.Escribir16(dirQ, 0xDF00|uint16(svcQuatMul))
			m.Memoria.Escribir16(dirQ+2, 0x4770)
		}
	}
	if m.Memoria.Tamano() > 0x110000 {
		// sio2CameraSphereDistInFrustum usa VFP vectorial que el intérprete
		// no modela por completo: devolvía 0 y sio2ResourceRender descartaba
		// los 19 objetos del nivel. Se sustituye por la distancia real del
		// centro del objeto a la cámara, que es lo que la app usa para ordenar
		// y descartar geometría.
		dir := uint32(0x62FAC)
		if m.Memoria.Leer16(dir) == 0xEEB7 {
			m.Memoria.Escribir16(dir, 0xDF00|uint16(svcDistancia))
			m.Memoria.Escribir16(dir+2, 0x4770)
		}
	}
	if m.Memoria.Tamano() > 0x110000 {
		// sio2StringCmp compara dos cadenas C terminadas en NUL. En la build
		// iPad su bucle Thumb se reentraba por la trampolina de _memcmp y
		// el intérprete se quedaba atrapado; se atiende como servicio HLE
		// con la misma semántica (0 si son iguales, 1 si difieren).
		dir := uint32(0x689F8)
		if m.Memoria.Leer16(dir) == 0xB5F0 && m.Memoria.Leer16(dir+2) == 0xAF00 {
			m.Memoria.Escribir16(dir, 0xDF00|uint16(svcStringCmp))
			m.Memoria.Escribir16(dir+2, 0x4770)
		}
	}
	if m.Memoria.Tamano() > 0x110000 {
		// sio2WindowSwapBuffers sólo actualiza el temporizador de la ventana
		// y usa VFP que el intérprete no modela: se atiende como servicio HLE.
		dir := uint32(0x6AFD4)
		if m.Memoria.Leer16(dir) == 0xB590 && m.Memoria.Leer16(dir+2) == 0xAF01 {
			m.Memoria.Escribir16(dir, 0xDF00|uint16(svcSwap))
			m.Memoria.Escribir16(dir+2, 0x4770)
		}
	}
	if os.Getenv("IOS_SKIPPERSP") != "" && m.Memoria.Tamano() > 0x110000 {
		// sio2Perspective only writes camera matrices; VFP escalar aún no
		// está modelado. Se omite temporalmente para seguir la ruta de render.
		if m.Memoria.Leer16(0x6A568) == 0xB580 {
			m.Memoria.Escribir16(0x6A568, 0x4770)
		}
	}
	if m.Memoria.Tamano() > 0x110000 {
		// La build iPad compila sio2VertexGroupGenId en Thumb: el HLE
		// publica los índices del nivel y mantiene el marco de la llamada.
		dirVG := uint32(0x6AB58)
		if m.Memoria.Leer16(dirVG) == 0xB5B0 && m.Memoria.Leer16(dirVG+2) == 0xAF02 {
			m.Memoria.Escribir16(dirVG, 0xDF00|uint16(svcVertexGroup))
			m.Memoria.Escribir16(dirVG+2, 0x4770)
		}
	}
	if m.Memoria.Tamano() > 0x110000 {
		dir := uint32(0x3CE1C)
		if m.Memoria.Leer32(dir) == 0xE92D40B0 {
			m.Memoria.Escribir32(dir, 0xEF000000|svcVertexGroup)
			m.Memoria.Escribir32(dir+4, 0xEAFFFFFF) // b 0x3CE24
		}
	}

	// Enlace de punteros indirectos: las secciones S_LAZY/S_NON_LAZY guardan
	// la dirección de cada símbolo undefined; se parchean con la trampolina.
	// dyld entrega el control con LR apuntando a una rutina de salida. Sin
	// esa dirección, un BX LR de último nivel caería en la cabecera del Mach-O.
	// Objeto HLE estable para objc_msgSend: cualquier mensaje devuelve al
	// llamador con un objeto no nulo, en vez de un entero utilisable como PC.
	// Estos stubs antes vivían en 0x3600/0x3800, dentro del __TEXT de los
	// IPA antiguos; en versiones posteriores (2.0.4) ese rango es una tabla
	// de literales y el parche corrompía el arranque. Se colocan al final
	// de la memoria, fuera de cualquier segmento cargado.
	retornoDir := m.Memoria.Tamano() - 0x40
	m.Memoria.Escribir32(retornoDir, 0xE12FFF1E) // BX lr
	salidaDir := m.Memoria.Tamano() - 0x50
	m.Memoria.Escribir32(salidaDir, 0xEF000000)
	m.Registros.R[14] = salidaDir
	// dyld también entrega una pila válida; crece hacia direcciones menores.
	if uint64(m.Memoria.Tamano()) > 0x2000 {
		m.Registros.R[13] = m.Memoria.Tamano() - 0x1000
	}
	m.Diag.Evento("dyld", fmt.Sprintf("salida en 0x%X", salidaDir))

	for dir, nombre := range m.Imagen.Punteros {
		if stub, ok := m.StubDirs[nombre]; ok {
			m.Memoria.Escribir32(dir, stub)
			m.Diag.Evento("dyld", fmt.Sprintf("puntero 0x%X -> %s en 0x%X", dir, nombre, stub))
		}
	}

	// Corregir cualquier desajuste entre la trampolina y el número SVC
	// asignado: en este IPA `_fopen` quedó apuntando al SVC de `_tmp_argv`,
	// de modo que la apertura de recursos entraba en bucle.
	for nombre, dir := range m.StubDirs {
		if numero, ok := m.SvcReales[nombre]; ok {
			m.Memoria.Escribir32(dir, 0xEF000000|numero)
		}
	}

	if os.Getenv("IOS_REAL_BALL") != "" {
		m.Memoria.Escribir32(0x7F4B8, 0x8FF08|1)
	}
	// Relocaciones externas de LC_DYSYMTAB: dyld escribe la dirección del
	// símbolo en punteros de datos (__objc_const, __objc_data, etc.). Sin
	// este paso esas tablas quedan con valores sin resolver y los punteros
	// de clases del ejecutable apuntan a datos equivocados.
	for _, reloc := range m.Imagen.Relocaciones {
		if reloc.Simbolo == "" {
			continue
		}
		if strings.HasPrefix(reloc.Simbolo, "_OBJC_CLASS_$_") {
			if _, ok := m.StubDirs[reloc.Simbolo]; !ok {
				dir := m.HLE.SiguienteObj
				m.HLE.SiguienteObj += 4
				m.HLE.Clases[dir] = strings.TrimPrefix(reloc.Simbolo, "_OBJC_CLASS_$_")
				m.StubDirs[reloc.Simbolo] = dir
			}
		}
		if stub, ok := m.StubDirs[reloc.Simbolo]; ok {
			m.Memoria.Escribir32(reloc.Dir, stub)
		}
	}
}

// Llamar despacha una llamada HLE por nombre de símbolo. Es la capa que los
// servicios SVC y los símbolos undefined resueltos utilizan indistintamente.
func (m *Maquina) Llamar(simbolo string) error {
	if depurarF61C && m.Registros.R[14] == 0xF61C {
		fmt.Fprintf(os.Stderr, "F61C %s r0=0x%X r1=0x%X r2=0x%X r3=0x%X\n",
			simbolo, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3])
	}
	if depurarGL &&
		(strings.HasPrefix(simbolo, "_gl") || strings.Contains(simbolo, "Framebuffer")) {
		fmt.Fprintf(os.Stderr, "GL %s r0=0x%X r1=0x%X r2=0x%X r3=0x%X salto=0x%X\n",
			simbolo, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3], m.SaltoObjC)
	}
	m.HLE.RegistrarLlamada(simbolo)
	if depurarAcel && (strings.Contains(simbolo, "ov") || (m.Pasos > 1081300 && m.Pasos < 1081320)) {
		fmt.Fprintf(os.Stderr, "LLAMADA paso=%d simbolo=%s r0=0x%X lr=0x%X\n", m.Pasos, simbolo, m.Registros.R[0], m.Registros.R[14])
	}
	if depurarHLE {
		fmt.Fprintf(os.Stderr, "HLE %s pc=0x%X r0=0x%X r1=0x%X r2=0x%X r3=0x%X\n",
			simbolo, m.Registros.R[15], m.Registros.R[0], m.Registros.R[1],
			m.Registros.R[2], m.Registros.R[3])
	}
	// El enlace perezoso se hace una sola vez por símbolo: comprobar primero
	// Ligadas evita recorrer la tabla de proveedores en cada llamada.
	if !m.Ligadas[simbolo] {
		if _, proveido := loader.ProveedorHLE(simbolo); proveido {
			m.Ligadas[simbolo] = true
			if dir, ok := m.StubDirs[simbolo]; ok {
				if numero, ok := m.SvcReales[simbolo]; ok {
					m.Memoria.Escribir32(dir, 0xEF000000|numero) // parcheo lazy
				}
			}
			m.Diag.Evento("dyld", "enlace perezoso: "+simbolo)
		}
	}
	switch simbolo {
	case "_gettimeofday":
		if !relojHLE && !relojCero {
			return nil
		}
		if relojCero {
			dir := m.Registros.R[0]
			if uint64(dir)+8 <= uint64(m.Memoria.Tamano()) {
				m.Memoria.Escribir32(dir, 0)
				m.Memoria.Escribir32(dir+4, 0)
			}
			m.Registros.R[0] = 0
			return nil
		}
		// struct timeval { tv_sec, tv_usec } sobre la dirección de R0. Sin
		// esta semántica la app lee memoria sin inicializar como reloj y su
		// delta de tiempo sale aleatorio, con lo que nunca integra física.
		dir := m.Registros.R[0]
		const pasosPorSegundo uint64 = 1400000 // ~23k pasos/cuadro a 60 fps
		if uint64(dir)+8 <= uint64(m.Memoria.Tamano()) {
			seg := m.Pasos / pasosPorSegundo
			usec := (m.Pasos % pasosPorSegundo) * 1000000 / pasosPorSegundo
			if relojEpoch {
				seg += 1700000000 // tiempo de época real: nunca 0 al arrancar
			}
			m.Memoria.Escribir32(dir, uint32(seg))
			m.Memoria.Escribir32(dir+4, uint32(usec))
		}
		m.Registros.R[0] = 0
	case "_NSLog", "_NSLogv":
		texto := m.leerCadena(m.Registros.R[0])
		m.registrarMensaje(texto)
		m.Diag.Evento("hle", "NSLog: "+texto)
	case "_objc_msgSendSuper2":
		// objc_super2 = {id receiver; Class current_class}. La superclase
		// (UIView) no tiene IMP propio en el IPA: el resultado es el receptor.
		super := m.Registros.R[0]
		receptor := m.Memoria.Leer32(super)
		selectorSuper := m.leerCadena(m.Registros.R[1])
		m.HLE.Selectores[selectorSuper]++
		m.Registros.R[0] = receptor
		m.Diag.Evento("hle", fmt.Sprintf("objc_msgSendSuper2 %s -> 0x%X", selectorSuper, receptor))
		return nil
	case "_objc_msgSend", "_objc_msgSend_stret":
		// AAPCS devuelve las estructuras grandes (CGRect, 16 B) por puntero
		// oculto: r0 = destino, r1 = self y r2 = _cmd. Si el «selector» de r1
		// no es texto imprimible, se prueba r2 y se marca el modo sret.
		// La variante stret (CGPoint de locationInView:) llega por su propio
		// símbolo; sin este case el toque nunca se escribía en la app.
		sret := false
		selector := m.leerCadena(m.Registros.R[1])
		if !selectorValido(selector) {
			if alterno := m.leerCadena(m.Registros.R[2]); selectorValido(alterno) {
				selector = alterno
				sret = true
			}
		}
		receptor := m.Registros.R[0]
		if sret {
			receptor = m.Registros.R[1]
		}
		if msgVentanaTexto != "" && int(m.Pasos) >= msgDesde && int(m.Pasos) <= msgHasta &&
			(msgFiltro == "" || strings.Contains(selector, msgFiltro)) && msgVistos < 200 {
			msgVistos++
			fmt.Fprintf(os.Stderr, "MSG paso=%d sel=%s receptor=0x%X sret=%v r0=0x%X r1=0x%X r2=0x%X\n",
				m.Pasos, selector, receptor, sret, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2])
		}
		clase := m.HLE.Clases[receptor]
		if clase == "" {
			clase = m.HLE.Instancias[receptor]
		}
		if strings.Contains(selector, "scheduledTimer") {
			// AAPCS en ARM32: self=r0, _cmd=r1, interval=r2/r3 (double),
			// y target/selector/userInfo/repeats en la pila desde sp.
			// Leer el selector de R4 daba el nombre equivocado
			// ("sharedAccelerometer") y ningún callback se entregaba.
			sp := m.Registros.R[13]
			bits := uint64(m.Registros.R[2]) | uint64(m.Registros.R[3])<<32
			intervalo := math.Float64frombits(bits)
			objetivo := m.Memoria.Leer32(sp)
			nombre := m.leerCadena(m.Memoria.Leer32(sp + 4))
			repite := m.Memoria.Leer32(sp+12) != 0
			m.HLE.Intervalo = m.Registros.R[2]
			m.HLE.Temporizador = nombre
			m.HLE.Repeticion = repite
			// Se conservan todos los temporizadores: la app programa a la vez
			// menu_handler (0,2 s) y disable_idle (5 s) sobre el mismo target,
			// y antes el segundo pisaba al primero y el menú nunca corría.
			if temporizadoresApp {
				m.HLE.Temporizadores = append(m.HLE.Temporizadores, TemporizadorApp{
					Objeto:     objetivo,
					Selector:   nombre,
					Intervalo:  intervalo,
					Repeticion: repite,
					Siguiente:  m.Pasos + pasosDeIntervalo(intervalo),
				})
			}
			if os.Getenv("IOS_TIMER_TRACE") != "" {
				fmt.Fprintf(os.Stderr, "TIMER paso=%d sel=%s intervalo=%v r2=0x%X r3=0x%X repetir=%v target=0x%X userInfo=0x%X\n",
					m.Pasos, nombre, intervalo, m.Registros.R[2], m.Registros.R[3], repite,
					objetivo, m.Memoria.Leer32(sp+8))
			}
			m.Diag.Evento("hle", fmt.Sprintf("temporizador %s cada 0x%X repetir=%v",
				m.HLE.Temporizador, m.HLE.Intervalo, m.HLE.Repeticion))
		}
		if depurarGL && strings.Contains(selector, "Framebuffer") {
			fmt.Fprintf(os.Stderr, "MSG receptor=0x%X sel=%s clase=%s metodos=%v salto=0x%X\n",
				receptor, selector, clase, m.HLE.Metodos[clase], m.SaltoObjC)
		}
		m.HLE.Selectores[selector]++
		if depurarAcel && receptor == 0x146F38 {
			fmt.Fprintf(os.Stderr, "ACEL-OBJ paso=%d sel=%s clase=%q r2=0x%X r3=0x%X\n",
				m.Pasos, selector, clase, m.Registros.R[2], m.Registros.R[3])
		}
		if depurarAcel && strings.Contains(strings.ToLower(selector), "accelerometer") {
			fmt.Fprintf(os.Stderr, "ACEL-SEL paso=%d sel=%s receptor=0x%X clase=%q r2=0x%X r3=0x%X\n",
				m.Pasos, selector, receptor, clase, m.Registros.R[2], m.Registros.R[3])
		}
		if depurarAcel && (strings.Contains(selector, "alert") || selector == "show") {
			fmt.Fprintf(os.Stderr, "ALERTA-SEL paso=%d sel=%s receptor=0x%X\n", m.Pasos, selector, receptor)
		}
		if metodos, ok := m.HLE.Metodos[clase]; ok {
			if imp, ok := metodos[selector]; ok && imp != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("objc_msgSend %s %s -> IMP 0x%X", clase, selector, imp))
				m.SaltoObjC = imp
				return nil
			}
		}
		switch selector {
		case "stringWithUTF8String:":
			// NSString sintético: cabecera + bytes de la cadena en +8, para
			// que integerForKey:/setInteger:forKey: puedan leer la clave real.
			objeto := m.HLE.SiguienteObj
			m.HLE.SiguienteObj += 0x100
			m.Memoria.Escribir32(objeto, 0x4E534B45) // "NSKE"
			src := m.Registros.R[2]
			for k := uint32(0); k < 64; k++ {
				c := m.Memoria.Leer8(src + k)
				m.Memoria.Escribir8(objeto+8+k, c)
				if c == 0 {
					break
				}
			}
			m.HLE.Instancias[objeto] = "NSString"
			m.Registros.R[0] = objeto
		case "standardUserDefaults":
			// Singleton por máquina: en el HLE el receptor (la clase o el
			// objeto ya entregado) hace las veces de instancia; las
			// claves viven en HLE.Defaults con respaldo en sandbox.
			m.Registros.R[0] = receptor
		case "integerForKey:":
			errorPrevio := m.HLE.ErrorSandbox
			m.HLE.cargarDefaultsSandbox()
			m.registrarErrorSandboxSiNuevo(errorPrevio)
			obj := m.Registros.R[2]
			clave := m.claveDeObjeto(obj)
			if depurarAcel {
				fmt.Fprintf(os.Stderr, "DEFAULTS paso=%d clave=%q valor=%d obj=0x%X w=%08X,%08X,%08X,%08X\n", m.Pasos, clave, m.HLE.Defaults[clave], obj,
					m.Memoria.Leer32(obj), m.Memoria.Leer32(obj+4), m.Memoria.Leer32(obj+8), m.Memoria.Leer32(obj+12))
			}
			if v, ok := m.HLE.Defaults[clave]; ok {
				m.Registros.R[0] = v
			} else {
				m.Registros.R[0] = 0
			}
		case "setInteger:forKey:":
			errorPrevio := m.HLE.ErrorSandbox
			m.HLE.cargarDefaultsSandbox()
			obj := m.Registros.R[3]
			clave := m.claveDeObjeto(obj)
			m.HLE.Defaults[clave] = m.Registros.R[2]
			m.HLE.guardarDefaultsSandbox(clave, m.Registros.R[2])
			m.registrarErrorSandboxSiNuevo(errorPrevio)
			if os.Getenv("IOS_DEBUG_DEFAULTS_SET") != "" {
				fmt.Fprintf(os.Stderr, "DEFSET paso=%d clave=%q valor=%d lr=0x%X\n", m.Pasos, clave, m.Registros.R[2], m.Registros.R[14])
			}
		case "x", "y", "z":
			// UIAcceleration.x/y/z son double: AAPCS devuelve el valor en
			// R0/R1. El callback de la app hace `vmov d6,r0,r1`, así que
			// rellenar sólo R0 dejaba la mitad alta con basura.
			if depurarAcel {
				fmt.Fprintf(os.Stderr, "ACELSELF paso=%d sel=%s receptor=0x%X clase=%q tam=0x%X\n",
					m.Pasos, selector, receptor, m.HLE.Instancias[receptor], m.Memoria.Tamano())
			}
			if receptor == m.Memoria.Tamano()-0x300 {
				desplazamiento := uint32(0)
				if selector == "y" {
					desplazamiento = 8
				} else if selector == "z" {
					desplazamiento = 16
				}
				bits := uint64(m.Memoria.Leer32(receptor+desplazamiento)) |
					uint64(m.Memoria.Leer32(receptor+desplazamiento+4))<<32
				m.Registros.R[0], m.Registros.R[1] = uint32(bits), uint32(bits>>32)
				if depurarAcel {
					fmt.Fprintf(os.Stderr, "ACELMSG paso=%d sel=%s valor=%v\n", m.Pasos, selector,
						math.Float64frombits(bits))
				}
			}
		case "allTouches":
			m.Registros.R[0] = m.Memoria.Tamano() - 0x800
		case "count":
			if receptor == m.Memoria.Tamano()-0x800 {
				// Sin toque inyectado el conjunto está vacío, como en el
				// dispositivo. Devolver 1 siempre hacía que touchesEnded:
				// iterate con un toque inexistente y leyera pila sin
				// inicializar (crash en el arranque).
				if m.toqueActivo {
					m.Registros.R[0] = 1
				} else {
					m.Registros.R[0] = 0
				}
			}
		case "anyObject":
			m.Registros.R[0] = m.Memoria.Tamano() - 0x7C0
		case "objectAtIndex:":
			m.Registros.R[0] = m.Memoria.Tamano() - 0x7C0
		case "countByEnumeratingWithState:objects:count:":
			// Fast enumeration (`for (UITouch *t in [event allTouches])`).
			// estado->{state, itemsPtr, mutationsPtr, extra[5]}. Sin esto el
			// bucle del handler usaba como límite el puntero del NSSet y
			// añadía entradas a la cola del motor sin parar.
			estado := m.Registros.R[2]
			if !m.toqueActivo {
				// Conjunto vacío, como en el dispositivo sin toques.
				m.Registros.R[0] = 0
			} else if estado != 0 && m.Memoria.Leer32(estado) == 0 {
				items := m.Memoria.Tamano() - 0x780
				m.Memoria.Escribir32(items, m.Memoria.Tamano()-0x7C0)
				m.Memoria.Escribir32(estado, 1) // estado no nulo: siguiente llamada 0
				m.Memoria.Escribir32(estado+4, items)
				m.Memoria.Escribir32(estado+8, m.Memoria.Tamano()-0x740)
				m.Registros.R[0] = 1
			} else {
				m.Registros.R[0] = 0
			}
		case "locationInView:", "previousLocationInView:":
			if sret {
				// Retorno por buffer oculto: el llamador lee CGPoint de [r0].
				destino := m.Registros.R[0]
				if uint64(destino)+8 <= uint64(m.Memoria.Tamano()) {
					m.Memoria.Escribir32(destino, math.Float32bits(m.TocX))
					m.Memoria.Escribir32(destino+4, math.Float32bits(m.TocY))
				}
			} else {
				m.Registros.R[0] = math.Float32bits(m.TocX)
				m.Registros.R[1] = math.Float32bits(m.TocY)
			}
		case "tapCount":
			m.Registros.R[0] = 1
		case "alloc":
			objeto := m.HLE.SiguienteObj
			m.HLE.SiguienteObj += 4
			m.HLE.Instancias[objeto] = clase
			if clase == "UITapGestureRecognizer" || clase == "UIPanGestureRecognizer" || clase == "UILongPressGestureRecognizer" || clase == "UISwipeGestureRecognizer" || clase == "UIPinchGestureRecognizer" || clase == "UIRotationGestureRecognizer" || clase == "UIScreenEdgePanGestureRecognizer" || clase == "UIPressGestureRecognizer" {
				// B45/B47: el tipo del recognizer (tap, pan o
				// long-press) nace con la clase;
				// initWithTarget:action:/addTarget: lo reafirman.
				m.panRecogDe(objeto).EsTap = clase == "UITapGestureRecognizer"
				m.panRecogDe(objeto).EsLongPress = clase == "UILongPressGestureRecognizer"
				m.panRecogDe(objeto).EsSwipe = clase == "UISwipeGestureRecognizer"
				m.panRecogDe(objeto).EsPinch = clase == "UIPinchGestureRecognizer"
				m.panRecogDe(objeto).EsRotation = clase == "UIRotationGestureRecognizer"
				m.panRecogDe(objeto).EsEdgePan = clase == "UIScreenEdgePanGestureRecognizer"
				m.panRecogDe(objeto).EsPress = clase == "UIPressGestureRecognizer"
				if clase == "UIPinchGestureRecognizer" {
					m.panRecogDe(objeto).Escala = 1 // B58: scale por defecto al nacer
				}
			}
			if clase == "UIButton" {
				// `[[UIButton alloc] initWithFrame:]` también es un botón
				// despachable, no sólo `buttonWithType:`.
				if _, ok := m.HLE.Botones[objeto]; !ok {
					m.HLE.Botones[objeto] = &BotonUI{}
				}
			}
			if clase == "UIStepper" {
				// B32-condiciones: la vista nace en alloc (solo esta
				// clase) para que los defectos UIKit 0/100/1 existan
				// desde el nacimiento, con o sin initWithFrame:.
				// El rect queda a cero hasta que llegue el frame.
				m.HLE.obtenerVista(objeto, clase)
			}
			if m.HLE.Vista != "" && clase == m.HLE.Vista {
				m.HLE.VistaObjeto = objeto
			}
			if clase == "ES1Renderer" {
				// El renderer guarda el tamaño del framebuffer en +8/+0xC
				// como float32; la app los lee en sio2WindowUpdateViewport
				// para fijar glViewport (antes recibía ceros).
				m.Memoria.Escribir32(objeto+8, math.Float32bits(float32(m.HLE.Ancho)))
				m.Memoria.Escribir32(objeto+0xC, math.Float32bits(float32(m.HLE.Alto)))
			}
			m.HLE.Objetos = append(m.HLE.Objetos, objeto)
			m.Registros.R[0] = objeto
		case "sharedAccelerometer":
			// Singleton del acelerómetro: un único objeto sintético con
			// clase UIAccelerometer, para que setDelegate: posterior se
			// reconozca como registro del acelerómetro y no como un
			// mensaje genérico a otros objetos.
			m.Registros.R[0] = m.objetoAcelerometro()
			if m.Registros.R[0] == 0 {
				m.Registros.R[0] = receptor
			}
		case "setDelegate:":
			// Solo el registro sobre el UIAccelerometer alimenta la
			// entrega de muestras; sobre UITabBar registra su delegado
			// (tabBar:didSelectItem:, B20); otros setDelegate: conservan
			// el comportamiento por defecto (devolver el receptor).
			if clase == "UIAccelerometer" {
				m.HLE.DelegadoAcel = m.Registros.R[2]
				m.HLE.ClaseAcel = m.nombreClaseDe(m.Registros.R[2])
			}
			if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Clase == "UITabBar" {
				vista.TabDelegado = m.Registros.R[2]
			} else if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Clase == "UITableView" {
				vista.TablaDelegado = m.Registros.R[2]
			} else if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Clase == "UICollectionView" {
				vista.ColeccionDelegado = m.Registros.R[2]
			} else if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Clase == "UIPickerView" {
				vista.PickerDelegado = m.Registros.R[2]
			} else if clase == "UISearchBar" {
				// B56: delegate de búsqueda (searchBar:textDidChange:
				// solo por edición insert/delete, ver su caso). Nace
				// la vista sin frame (rect cero) para que un
				// setDelegate: previo al frame no se pierda.
				m.HLE.obtenerVista(receptor, clase).BuscadorDelegado = m.Registros.R[2]
			} else if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Clase == "UIAlertController" {
				// B36: delegate de la alerta (acciones de botones).
				m.alertaCtrlDe(receptor).Delegado = m.Registros.R[2]
			}
			m.Registros.R[0] = receptor
		case "buttonWithType:":
			// Cada botón es una instancia propia con su rectángulo y su par
			// target/action; antes los 7 del menú eran el mismo objeto de clase.
			objeto := m.HLE.SiguienteObj
			m.HLE.SiguienteObj += 4
			m.HLE.Instancias[objeto] = "UIButton"
			m.HLE.Botones[objeto] = &BotonUI{}
			m.HLE.Objetos = append(m.HLE.Objetos, objeto)
			m.Registros.R[0] = objeto
		case "titleLabel":
			if boton, ok := m.HLE.Botones[receptor]; ok {
				if boton.Titulo == 0 {
					boton.Titulo = m.HLE.SiguienteObj
					m.HLE.SiguienteObj += 4
					m.HLE.Instancias[boton.Titulo] = "UILabel"
				}
				m.Registros.R[0] = boton.Titulo
			}
		case "addTarget:action:forControlEvents:":
			if boton, ok := m.HLE.Botones[receptor]; ok {
				boton.Target = m.Registros.R[2]
				boton.Accion = m.leerCadena(m.Registros.R[3])
			} else if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Clase == "UISwitch" {
				// UISwitch (B15): mismo registro target/action que un botón.
				vista.SwitchTarget = m.Registros.R[2]
				vista.SwitchAccion = m.leerCadena(m.Registros.R[3])
			} else if vista, ok := m.HLE.Vistas[receptor]; ok && (vista.Clase == "UISlider" || vista.Clase == "UIStepper" || vista.Clase == "UISegmentedControl" || vista.Clase == "UIPageControl") {
				// UISlider (B30) / UIStepper (B32): target/action para
				// valueChanged por gesto. La máscara de eventos va en
				// [sp]; 0 (sin modelar) se trata como «cualquier
				// evento» al disparar (declarado). Solo se dispara si
				// el valor cambia por gesto del usuario, nunca por
				// setValue: programático.
				vista.SliderTarget = m.Registros.R[2]
				vista.SliderAccion = m.leerCadena(m.Registros.R[3])
				vista.SliderEvento = m.Memoria.Leer32(m.Registros.R[13])
			}
			m.Registros.R[0] = receptor
		case "setText:":
			// UILabel y UITextView (B28, mismo almacenamiento): el
			// argumento es un NSString (sintético NSKE o constante
			// {isa,flags,chars,len}); si no, una cadena C. Se guarda
			// resuelto VERBATIM (con \n y espacios repetidos; el
			// colapso de espacios al pintar es cosa del ajuste
			// multilínea de B11) y el puntero para el getter `text`.
			// FUERA DE ALCANCE declarado en UITextView: selección de
			// rango, cursor, teclado y scroll propio. La edición
			// mínima (insertar/borrar al final) llegó en B29; no se
			// finge ningún editor más allá de eso.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.TextoPtr = m.Registros.R[2]
			if texto, ok := m.hleTextoNSString(m.Registros.R[2]); ok {
				vista.Texto = texto
			} else {
				vista.Texto = m.leerCadena(m.Registros.R[2])
			}
			m.Registros.R[0] = receptor
		case "text":
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				m.Registros.R[0] = vista.TextoPtr
			} else {
				m.Registros.R[0] = 0
			}
		case "insertText:":
			// Edición mínima de UITextView/UITextField (B29/B31) y
			// UISearchBar (B56, guarda generalizada): inserta al FINAL
			// del texto visible. Sin selección ni cursor modelados
			// (declarado): el punto de inserción es siempre el final.
			// Sin teclado fingido: sólo este selector del modelo.
			// Fuera de esas clases se ignora con Diag visible (UILabel
			// sigue ignorándolo). En UISearchBar, SOLO esta edición
			// (y deleteBackward:) dispara searchBar:textDidChange:
			// al delegate si hay IMP; setText: programático nunca.
			vista := m.HLE.obtenerVista(receptor, clase)
			if vista.Clase != "UITextView" && vista.Clase != "UITextField" && vista.Clase != "UISearchBar" {
				m.Diag.Evento("hle", fmt.Sprintf("insertText: sobre %s 0x%X ignorado (sólo UITextView/UITextField/UISearchBar en este modelo)", vista.Clase, receptor))
			} else if vista.Clase == "UISearchBar" && vista.BuscadorDeshabilitado {
				// B103: deshabilitada no edita ni dispara el delegate.
				m.Diag.Evento("hle", fmt.Sprintf("UISearchBar 0x%X insertText: ignorado (deshabilitada)", receptor))
			} else if vista.Clase == "UITextField" && vista.CampoDeshabilitado {
				// B107: deshabilitado no edita (sin delegate de
				// edición modelado en esta superficie).
				m.Diag.Evento("hle", fmt.Sprintf("UITextField 0x%X insertText: ignorado (deshabilitado)", receptor))
			} else if vista.Clase == "UITextView" && vista.TextoViewDeshabilitado {
				// B109: deshabilitada no edita (sin delegate de
				// edición modelado en esta superficie); guardas
				// de search bar (B103) y campo (B107) intactas.
				m.Diag.Evento("hle", fmt.Sprintf("UITextView 0x%X insertText: ignorado (deshabilitado)", receptor))
			} else if inserto := m.textoDeArgHLE(m.Registros.R[2]); inserto != "" {
				vista.Texto += inserto
				vista.TextoPtr = m.sintetizarNSString(vista.Texto)
				m.Diag.Evento("hle", fmt.Sprintf("%s 0x%X insertText: → %q", vista.Clase, receptor, vista.Texto))
				if vista.Clase == "UISearchBar" {
					m.dispararBuscadorDidChange(receptor)
				}
			}
			m.Registros.R[0] = receptor
		case "deleteBackward:":
			// B29: borra la última RUNA si hay texto (como UIKit);
			// sin texto no hace nada. Mismo alcance que insertText:.
			vista := m.HLE.obtenerVista(receptor, clase)
			if vista.Clase != "UITextView" && vista.Clase != "UITextField" && vista.Clase != "UISearchBar" {
				m.Diag.Evento("hle", fmt.Sprintf("deleteBackward: sobre %s 0x%X ignorado (sólo UITextView/UITextField/UISearchBar en este modelo)", vista.Clase, receptor))
			} else if vista.Clase == "UISearchBar" && vista.BuscadorDeshabilitado {
				// B103: deshabilitada no edita ni dispara el delegate.
				m.Diag.Evento("hle", fmt.Sprintf("UISearchBar 0x%X deleteBackward: ignorado (deshabilitado)", receptor))
			} else if vista.Clase == "UITextField" && vista.CampoDeshabilitado {
				// B107: deshabilitado no edita (sin delegate de
				// edición modelado en esta superficie).
				m.Diag.Evento("hle", fmt.Sprintf("UITextField 0x%X deleteBackward: ignorado (deshabilitado)", receptor))
			} else if vista.Clase == "UITextView" && vista.TextoViewDeshabilitado {
				// B109: deshabilitada no edita (sin delegate de
				// edición modelado en esta superficie); guardas
				// de search bar (B103) y campo (B107) intactas.
				m.Diag.Evento("hle", fmt.Sprintf("UITextView 0x%X deleteBackward: ignorado (deshabilitado)", receptor))
			} else if runas := []rune(vista.Texto); len(runas) > 0 {
				vista.Texto = string(runas[:len(runas)-1])
				vista.TextoPtr = m.sintetizarNSString(vista.Texto)
				m.Diag.Evento("hle", fmt.Sprintf("%s 0x%X deleteBackward: → %q", vista.Clase, receptor, vista.Texto))
				if vista.Clase == "UISearchBar" {
					m.dispararBuscadorDidChange(receptor)
				}
			}
			m.Registros.R[0] = receptor
		case "setPlaceholder:":
			// UITextField (B12): como setText:, NSString sintético o cadena C.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.PlaceholderPtr = m.Registros.R[2]
			if texto, ok := m.hleTextoNSString(m.Registros.R[2]); ok {
				vista.Placeholder = texto
			} else {
				vista.Placeholder = m.leerCadena(m.Registros.R[2])
			}
			m.Registros.R[0] = receptor
		case "placeholder":
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				m.Registros.R[0] = vista.PlaceholderPtr
			} else {
				m.Registros.R[0] = 0
			}
		case "setSecureTextEntry:":
			// UITextField (B12): sólo cambia la pintura (puntos), no el valor.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.Secure = m.Registros.R[2] != 0
			m.Registros.R[0] = receptor
		case "isSecureTextEntry", "secureTextEntry":
			// B31: `secureTextEntry` es el getter de la API real; se
			// admite junto al `isSecureTextEntry` modelado en B12
			// (mismo valor, bool 0/1 en r0).
			if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Secure {
				m.Registros.R[0] = 1
			} else {
				m.Registros.R[0] = 0
			}
		case "dataWithBytes:length:":
			// NSData (B18): copia bytes de memoria emulada (ptr r2, len r3).
			ptr, longitud := m.Registros.R[2], m.Registros.R[3]
			datos := make([]byte, 0)
			if longitud <= 1<<20 && uint64(ptr)+uint64(longitud) <= uint64(m.Memoria.Tamano()) {
				for k := uint32(0); k < longitud; k++ {
					datos = append(datos, m.Memoria.Leer8(ptr+k))
				}
			}
			m.Registros.R[0] = m.HLE.nuevosDatosHLE(datos)
		case "imageNamed:":
			// UIImage (B18): recurso del bundle por nombre (recursoPara,
			// el mismo camino que fopen sobre Recursos). Ausente o
			// corrupto: nil + evento Diag (sin éxito silencioso).
			nombre := m.claveDeObjeto(m.Registros.R[2])
			_, datos, ok := m.recursoPara(nombre)
			if !ok {
				m.Diag.Evento("hle", fmt.Sprintf("UIImage imageNamed: %q -> no existe en el bundle", nombre))
				m.Registros.R[0] = 0
				break
			}
			img, err := decodificarPNG(datos)
			if err != nil {
				m.Diag.Evento("hle", fmt.Sprintf("UIImage imageNamed: %q corrupto: %v", nombre, err))
				m.Registros.R[0] = 0
				break
			}
			m.Registros.R[0] = m.HLE.nuevaImagenHLE(img)
		case "imageWithData:":
			datos := m.HLE.DatosND[m.Registros.R[2]]
			img, err := decodificarPNG(datos)
			if err != nil {
				m.Diag.Evento("hle", fmt.Sprintf("UIImage imageWithData: corrupto: %v", err))
				m.Registros.R[0] = 0
				break
			}
			m.Registros.R[0] = m.HLE.nuevaImagenHLE(img)
		case "initWithData:":
			datos := m.HLE.DatosND[m.Registros.R[2]]
			img, err := decodificarPNG(datos)
			if err != nil {
				// Corrupto: nil como imageWithData: (sin éxito silencioso).
				m.Diag.Evento("hle", fmt.Sprintf("UIImage initWithData: corrupto: %v", err))
				m.Registros.R[0] = 0
				break
			}
			if m.HLE.Imagenes == nil {
				m.HLE.Imagenes = make(map[uint32]*Imagen2D)
			}
			m.HLE.Imagenes[receptor] = img
			m.HLE.Instancias[receptor] = "UIImage"
			m.Registros.R[0] = receptor
		case "setImage:":
			// UIImageView (B18): nil limpia la imagen (fondo de vista);
			// objeto desconocido deja el error registrado en la vista.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.ImagenPtr = m.Registros.R[2]
			vista.Imagen = nil
			vista.ImagenError = ""
			if m.Registros.R[2] != 0 {
				if img, ok := m.HLE.Imagenes[m.Registros.R[2]]; ok {
					vista.Imagen = img
				} else {
					vista.ImagenError = fmt.Sprintf("UIImage desconocido 0x%X", m.Registros.R[2])
					m.Diag.Evento("hle", "UIImageView setImage: "+vista.ImagenError)
				}
			}
			m.Registros.R[0] = receptor
		case "image":
			// Getter honesto (B18-condiciones): sin imagen válida
			// (o con error registrado) devuelve nil, no el puntero bogus.
			if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Imagen != nil {
				m.Registros.R[0] = vista.ImagenPtr
			} else {
				m.Registros.R[0] = 0
			}
		case "setNumberOfLines:":
			// UILabel (B11): 0 en UIKit es ilimitado -> interno -1;
			// negativo se guarda como ilimitado; >0 tal cual.
			vista := m.HLE.obtenerVista(receptor, clase)
			if n := int32(m.Registros.R[2]); n <= 0 {
				vista.NumeroLineas = -1
			} else {
				vista.NumeroLineas = int(n)
			}
			m.Registros.R[0] = receptor
		case "numberOfLines":
			// Getter UIKit: ilimitado se devuelve como 0; sin declarar, 1.
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				if vista.NumeroLineasEfectivo() < 0 {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = uint32(vista.NumeroLineasEfectivo())
				}
			} else {
				m.Registros.R[0] = 1
			}
		case "navigationItem":
			// UINavigationBar (B19): item perezoso único por barra.
			vista := m.HLE.obtenerVista(receptor, clase)
			if vista.NavItemObj == 0 {
				objeto := m.HLE.SiguienteObj
				m.HLE.SiguienteObj += 0x10
				m.HLE.Instancias[objeto] = "UINavigationItem"
				m.HLE.obtenerItemNav(objeto)
				vista.NavItemObj = objeto
			}
			m.Registros.R[0] = vista.NavItemObj
		case "setNavigationItem:":
			vista := m.HLE.obtenerVista(receptor, clase)
			// Al asignar nil o un item distinto, los laterales del item
			// saliente se retiran de la barra (ni pintan ni despachan).
			if anterior := vista.NavItemObj; anterior != 0 && anterior != m.Registros.R[2] {
				if viejo, ok := m.HLE.ItemsNav[anterior]; ok {
					m.retirarLateralDeBarra(vista, viejo.Izquierda)
					m.retirarLateralDeBarra(vista, viejo.Derecha)
				}
			}
			vista.NavItemObj = m.Registros.R[2]
			if m.Registros.R[2] != 0 {
				// Defecto B19-1: un item pre-configurado conserva título
				// y laterales; al entrar en la barra se le aplican los
				// huecos a sus botones ya registrados.
				item := m.HLE.obtenerItemNav(m.Registros.R[2])
				if item.Izquierda != 0 {
					m.asignarHuecoLateral(vista, item.Izquierda, true)
				}
				if item.Derecha != 0 {
					m.asignarHuecoLateral(vista, item.Derecha, false)
				}
			}
			m.Registros.R[0] = receptor
		case "setTitle:":
			// UINavigationItem (B19) / UITabBarItem (B20): título del
			// item; se registra al primer setter si es de esa clase
			// aunque aún no cuelgue de ninguna barra (defecto 1 B19).
			if item, ok := m.itemNavDeReceptor(receptor, clase); ok {
				item.TituloPtr = m.Registros.R[2]
				if texto, ok := m.hleTextoNSString(m.Registros.R[2]); ok {
					item.Titulo = texto
				} else {
					item.Titulo = m.leerCadena(m.Registros.R[2])
				}
			} else if item, ok := m.itemTabDeReceptor(receptor, clase); ok {
				item.TituloPtr = m.Registros.R[2]
				if texto, ok := m.hleTextoNSString(m.Registros.R[2]); ok {
					item.Titulo = texto
				} else {
					item.Titulo = m.leerCadena(m.Registros.R[2])
				}
			}
			m.Registros.R[0] = receptor
		case "title":
			if item, ok := m.HLE.ItemsNav[receptor]; ok {
				m.Registros.R[0] = item.TituloPtr
			} else if item, ok := m.HLE.ItemsTab[receptor]; ok {
				m.Registros.R[0] = item.TituloPtr
			} else if item, ok := m.HLE.ItemsBarra[receptor]; ok {
				m.Registros.R[0] = item.TituloPtr
			} else {
				m.Registros.R[0] = 0
			}
		case "arrayWithObjects:":
			// NSArray mínimo (B20): varargs terminados en nil
			// (r2, r3 y pila), guardados como lista de objetos. La
			// secuencia se corta en el PRIMER nil de la secuencia
			// entera (un array de 0 o 1 objeto no siembra fantasmas).
			objetos := []uint32{}
			for _, p := range []uint32{m.Registros.R[2], m.Registros.R[3]} {
				if p == 0 {
					break
				}
				objetos = append(objetos, p)
			}
			if len(objetos) == 2 {
				for k := uint32(0); k < 62; k++ {
					p := m.Memoria.Leer32(m.Registros.R[13] + 4*k)
					if p == 0 {
						break
					}
					objetos = append(objetos, p)
				}
			}
			if m.HLE.Arrays == nil {
				m.HLE.Arrays = make(map[uint32][]uint32)
			}
			objeto := m.HLE.SiguienteObj
			m.HLE.SiguienteObj += 0x10
			m.HLE.Arrays[objeto] = objetos
			m.HLE.Instancias[objeto] = "NSArray"
			m.Registros.R[0] = objeto
		case "initWithTitle:action:":
			// UIBarButtonItem (B68/mínimo declarado): título en r2 y
			// acción en r3 (cadena C o NSString, patrón B28). El
			// target es el PROPIO item (la acción se despacha al
			// item con su IMP registrado en metodos, como los
			// recognizers B42); setTarget:/target NO se modelan.
			if item, ok := m.itemBarraDeReceptor(receptor, clase); ok {
				item.TituloPtr = m.Registros.R[2]
				if texto, ok := m.hleTextoNSString(m.Registros.R[2]); ok {
					item.Titulo = texto
				} else {
					item.Titulo = m.leerCadena(m.Registros.R[2])
				}
				if accion, ok := m.hleTextoNSString(m.Registros.R[3]); ok {
					item.Accion = accion
				} else {
					item.Accion = m.leerCadena(m.Registros.R[3])
				}
			}
			m.Registros.R[0] = receptor
		case "initWithTitle:image:tag:":
			// UITabBarItem (B20): título r2, imagen r3 (registrada, no
			// pintada en la barra), tag en [sp].
			if item, ok := m.itemTabDeReceptor(receptor, clase); ok {
				item.TituloPtr = m.Registros.R[2]
				if texto, ok := m.hleTextoNSString(m.Registros.R[2]); ok {
					item.Titulo = texto
				} else {
					item.Titulo = m.leerCadena(m.Registros.R[2])
				}
				item.ImagenObj = m.Registros.R[3]
				item.Tag = int32(m.Memoria.Leer32(m.Registros.R[13]))
			}
			m.Registros.R[0] = receptor
		case "setBadgeValue:":
			if item, ok := m.itemTabDeReceptor(receptor, clase); ok {
				item.BadgePtr = m.Registros.R[2]
				item.Badge = ""
				if m.Registros.R[2] != 0 {
					if texto, ok := m.hleTextoNSString(m.Registros.R[2]); ok {
						item.Badge = texto
					} else {
						item.Badge = m.leerCadena(m.Registros.R[2])
					}
				}
			}
			m.Registros.R[0] = receptor
		case "badgeValue":
			if item, ok := m.HLE.ItemsTab[receptor]; ok {
				m.Registros.R[0] = item.BadgePtr
			} else {
				m.Registros.R[0] = 0
			}
		case "setItems:":
			// UITabBar (B20) / UIToolbar (B68): lista desde el NSArray
			// registrado creado por la app, conservando la identidad
			// del array (el getter items la devuelve). En la tab bar,
			// selección exclusiva conservada si sigue en la lista.
			vista := m.HLE.obtenerVista(receptor, clase)
			arrObj := m.Registros.R[2]
			if vista.Clase == "UIToolbar" {
				vista.ToolbarArrayObj = arrObj
				vista.ToolbarItems = nil
				if arrObj != 0 {
					if lista, ok := m.HLE.Arrays[arrObj]; ok {
						vista.ToolbarItems = append(vista.ToolbarItems, lista...)
						for _, obj := range lista {
							m.HLE.obtenerItemBarra(obj)
						}
					} else {
						m.Diag.Evento("hle", fmt.Sprintf("UIToolbar setItems: NSArray desconocido 0x%X", arrObj))
					}
				}
				m.Registros.R[0] = receptor
				break
			}
			vista.TabArrayObj = arrObj
			vista.TabItems = nil
			if arrObj != 0 {
				if lista, ok := m.HLE.Arrays[arrObj]; ok {
					vista.TabItems = append(vista.TabItems, lista...)
					for _, obj := range lista {
						m.HLE.obtenerItemTab(obj)
					}
				} else {
					m.Diag.Evento("hle", fmt.Sprintf("UITabBar setItems: NSArray desconocido 0x%X", arrObj))
				}
			}
			m.sincronizarSeleccionTab(vista)
			m.Registros.R[0] = receptor
		case "setViewControllers:":
			// UITabBarController mínimo (B85): la lista vive en el
			// controller (identidad del NSArray en r2 conservada;
			// desconocido = lista vacía declarada). Al fijarla se
			// crea/reconstruye su tab bar propia y se clampea la
			// selección a [0,n-1] (con 0 VCs, 0 declarado).
			ctrl := m.HLE.obtenerTabCtrl(receptor)
			ctrl.ArrayObj = m.Registros.R[2]
			ctrl.VCs = nil
			if ctrl.ArrayObj != 0 {
				if lista, ok := m.HLE.Arrays[ctrl.ArrayObj]; ok {
					ctrl.VCs = append(ctrl.VCs, lista...)
				} else {
					m.Diag.Evento("hle", fmt.Sprintf("UITabBarController setViewControllers: NSArray desconocido 0x%X", ctrl.ArrayObj))
				}
			}
			ctrl.Seleccionado = clampIndiceTabCtrl(ctrl.Seleccionado, len(ctrl.VCs))
			m.reconstruirTabBarDeCtrl(ctrl)
			m.Registros.R[0] = receptor
		case "viewControllers":
			if ctrl, ok := m.HLE.TabCtrls[receptor]; ok {
				m.Registros.R[0] = ctrl.ArrayObj
			} else {
				m.Registros.R[0] = 0
			}
		case "setSelectedIndex:":
			// B85: entero r2 con clamp [0,n-1] (0 VCs -> 0 declarado,
			// sin crash); sincroniza la selección de su tab bar.
			ctrl := m.HLE.obtenerTabCtrl(receptor)
			ctrl.Seleccionado = clampIndiceTabCtrl(int(int32(m.Registros.R[2])), len(ctrl.VCs))
			m.sincronizarTabBarDeCtrl(ctrl)
			m.Registros.R[0] = receptor
		case "selectedIndex":
			indice := 0
			if ctrl, ok := m.HLE.TabCtrls[receptor]; ok {
				indice = clampIndiceTabCtrl(ctrl.Seleccionado, len(ctrl.VCs))
			}
			m.Registros.R[0] = uint32(indice)
		case "items":
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				if vista.Clase == "UIToolbar" {
					m.Registros.R[0] = vista.ToolbarArrayObj
				} else {
					m.Registros.R[0] = vista.TabArrayObj
				}
			} else {
				m.Registros.R[0] = 0
			}
		case "setSelectedItem:":
			vista := m.HLE.obtenerVista(receptor, clase)
			m.seleccionarTabItem(vista, m.Registros.R[2])
			m.Registros.R[0] = receptor
		case "selectedItem":
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				m.Registros.R[0] = vista.TabSeleccionado
			} else {
				m.Registros.R[0] = 0
			}
		case "isSelected":
			seleccionado := false
			if item, ok := m.HLE.ItemsTab[receptor]; ok {
				seleccionado = item.Seleccionado
			}
			if seleccionado {
				m.Registros.R[0] = 1
			} else {
				m.Registros.R[0] = 0
			}

		case "setRowTitles:":
			// UITableView SIMPLIFICADO (B21, declarado): las filas se
			// definen con un NSArray de NSString vía este setter propio
			// (no es API de UIKit ni finge un dataSource con callbacks).
			// Una sola sección; la selección fuera de rango se pierde.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.TablaFilas = nil
			if lista, ok := m.HLE.Arrays[m.Registros.R[2]]; ok {
				for _, obj := range lista {
					vista.TablaFilas = append(vista.TablaFilas, m.claveDeObjeto(obj))
				}
			} else if m.Registros.R[2] != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("UITableView setRowTitles: NSArray desconocido 0x%X", m.Registros.R[2]))
			}
			// B22: vuelve a sección única sin cabecera (y descarta
			// cabeceras pendientes de un setSectionHeaders: previo).
			vista.TablaMulti = false
			vista.TablaSecciones = []SeccionTabla{{Filas: vista.TablaFilas}}
			vista.TablaCabecerasPend = nil
			if vista.TablaSelFila >= len(vista.TablaFilas) {
				vista.TablaSelFila = -1
				vista.TablaSelSec = -1
			} else if vista.TablaSelFila >= 0 {
				vista.TablaSelSec = 0
			}
			m.Registros.R[0] = receptor
		case "setSections:":
			// UITableView multi-sección SIMPLIFICADO (B22, declarado):
			// setter propio que toma un NSArray de NSArray de NSString
			// (uno por sección, en orden). No es API de UIKit ni finge
			// un dataSource: las filas quedan ya resueltas.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.TablaMulti = true
			vista.TablaSecciones = nil
			if lista, ok := m.HLE.Arrays[m.Registros.R[2]]; ok {
				for _, arrObj := range lista {
					sec := SeccionTabla{}
					if internas, ok2 := m.HLE.Arrays[arrObj]; ok2 {
						for _, obj := range internas {
							sec.Filas = append(sec.Filas, m.claveDeObjeto(obj))
						}
					} else {
						m.Diag.Evento("hle", fmt.Sprintf("UITableView setSections: elemento 0x%X no es NSArray modelado", arrObj))
					}
					vista.TablaSecciones = append(vista.TablaSecciones, sec)
				}
			} else if m.Registros.R[2] != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("UITableView setSections: NSArray desconocido 0x%X", m.Registros.R[2]))
			}
			// Cabeceras declaradas antes (orden inverso): se aplican
			// ahora en vez de perderse (condición B22, vía a).
			for i, titulo := range vista.TablaCabecerasPend {
				if i < len(vista.TablaSecciones) {
					vista.TablaSecciones[i].Titulo = titulo
				}
			}
			vista.TablaCabecerasPend = nil
			if len(vista.TablaSecciones) > 0 {
				vista.TablaFilas = vista.TablaSecciones[0].Filas
			} else {
				vista.TablaFilas = nil
			}
			valida := vista.TablaSelSec >= 0 && vista.TablaSelSec < len(vista.TablaSecciones) &&
				vista.TablaSelFila >= 0 && vista.TablaSelFila < len(vista.TablaSecciones[vista.TablaSelSec].Filas)
			if !valida {
				vista.TablaSelFila = -1
				vista.TablaSelSec = -1
			}
			m.Registros.R[0] = receptor
		case "setSectionHeaders:":
			// Cabeceras por sección (B22): NSArray de NSString en orden;
			// las que falten quedan "" y las sobrantes se ignoran. Si aún
			// no hay secciones se guardan pendientes y setSections: las
			// aplica al llegar (orden inverso sin silencio, B22-cond.).
			vista := m.HLE.obtenerVista(receptor, clase)
			if lista, ok := m.HLE.Arrays[m.Registros.R[2]]; ok {
				if len(vista.TablaSecciones) == 0 {
					vista.TablaCabecerasPend = nil
					for _, obj := range lista {
						vista.TablaCabecerasPend = append(vista.TablaCabecerasPend, m.claveDeObjeto(obj))
					}
				} else {
					for i, obj := range lista {
						if i < len(vista.TablaSecciones) {
							vista.TablaSecciones[i].Titulo = m.claveDeObjeto(obj)
						}
					}
				}
			} else if m.Registros.R[2] != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("UITableView setSectionHeaders: NSArray desconocido 0x%X", m.Registros.R[2]))
			} else {
				vista.TablaCabecerasPend = nil
			}
			m.Registros.R[0] = receptor
		case "indexPathForSelectedRow":
			if vista, ok := m.HLE.Vistas[receptor]; ok && vista.TablaSelFila >= 0 {
				sec := vista.TablaSelSec
				if sec < 0 {
					sec = 0
				}
				m.Registros.R[0] = m.HLE.obtenerIndexPath(sec, vista.TablaSelFila)
			} else {
				m.Registros.R[0] = 0
			}
		case "indexPathForRow:inSection:":
			// NSIndexPath (B38): clase-método de UIKit — fila en r2,
			// sección en r3; devuelve el IndexPath modelado (0,0) si
			// hay negativos (sin validar contra tabla alguna: es un
			// valor, como el real).
			fila := int(int32(m.Registros.R[2]))
			sec := int(int32(m.Registros.R[3]))
			if fila < 0 {
				fila = 0
			}
			if sec < 0 {
				sec = 0
			}
			m.Registros.R[0] = m.HLE.obtenerIndexPath(sec, fila)
		case "selectRow:atIndexPath:animated:scrollPosition:":
			// UITableView (B38): selección programática por mensaje
			// (índice en r2; animated/scrollPosition ignorados
			// declarados). Fuera de rango se ignora conservando la
			// selección (Diag), espejo del segmentado. Nunca dispara
			// delegate (no hay camino de toque aquí).
			vista := m.HLE.obtenerVista(receptor, clase)
			meta, okMeta := m.HLE.IndexPaths[m.Registros.R[2]]
			aplica := false
			if okMeta {
				if vista.TablaMulti {
					aplica = meta.Seccion >= 0 && meta.Seccion < len(vista.TablaSecciones) &&
						meta.Fila >= 0 && meta.Fila < len(vista.TablaSecciones[meta.Seccion].Filas)
				} else {
					aplica = meta.Seccion == 0 && meta.Fila >= 0 && meta.Fila < len(vista.TablaFilas)
				}
			}
			if aplica {
				vista.TablaSelSec = meta.Seccion
				vista.TablaSelFila = meta.Fila
			} else {
				m.Diag.Evento("hle", fmt.Sprintf("UITableView 0x%X selectRow:atIndexPath: fuera de rango (meta=%+v ok=%v): ignorado", receptor, meta, okMeta))
			}
			m.Registros.R[0] = receptor
		case "setCellTitles:":
			// UICollectionView SIMPLIFICADO (B25, declarado): las
			// celdas se definen con un NSArray de NSString vía este
			// setter propio (no es API de UIKit ni finge un
			// dataSource/layout con callbacks). Una sección (0), en
			// orden fila a fila; la selección fuera de rango se pierde.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.ColeccionTitulos = nil
			if lista, ok := m.HLE.Arrays[m.Registros.R[2]]; ok {
				for _, obj := range lista {
					vista.ColeccionTitulos = append(vista.ColeccionTitulos, m.claveDeObjeto(obj))
				}
			} else if m.Registros.R[2] != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("UICollectionView setCellTitles: NSArray desconocido 0x%X", m.Registros.R[2]))
			}
			// B26: vuelve a sección única (sin secciones declaradas).
			vista.ColeccionMulti = false
			vista.ColeccionSecciones = [][]string{vista.ColeccionTitulos}
			if vista.ColeccionSelItem >= len(vista.ColeccionTitulos) {
				vista.ColeccionSelItem = -1
				vista.ColeccionSelSec = -1
			} else if vista.ColeccionSelItem >= 0 {
				vista.ColeccionSelSec = 0
			}
			m.Registros.R[0] = receptor
		case "setCellSections:":
			// UICollectionView multi-sección SIMPLIFICADO (B26,
			// declarado): setter propio que toma un NSArray de
			// NSArray de NSString (uno por sección, en orden). No es
			// API de UIKit ni finge un dataSource: las celdas quedan
			// ya resueltas. Sin cabeceras de sección en este modelo.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.ColeccionMulti = true
			vista.ColeccionSecciones = nil
			if lista, ok := m.HLE.Arrays[m.Registros.R[2]]; ok {
				for _, arrObj := range lista {
					var sec []string
					if internas, ok2 := m.HLE.Arrays[arrObj]; ok2 {
						for _, obj := range internas {
							sec = append(sec, m.claveDeObjeto(obj))
						}
					} else {
						m.Diag.Evento("hle", fmt.Sprintf("UICollectionView setCellSections: elemento 0x%X no es NSArray modelado", arrObj))
					}
					vista.ColeccionSecciones = append(vista.ColeccionSecciones, sec)
				}
			} else if m.Registros.R[2] != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("UICollectionView setCellSections: NSArray desconocido 0x%X", m.Registros.R[2]))
			}
			if len(vista.ColeccionSecciones) > 0 {
				vista.ColeccionTitulos = vista.ColeccionSecciones[0]
			} else {
				vista.ColeccionTitulos = nil
			}
			valida := vista.ColeccionSelSec >= 0 && vista.ColeccionSelSec < len(vista.ColeccionSecciones) &&
				vista.ColeccionSelItem >= 0 && vista.ColeccionSelItem < len(vista.ColeccionSecciones[vista.ColeccionSelSec])
			if !valida {
				vista.ColeccionSelItem = -1
				vista.ColeccionSelSec = -1
			}
			m.Registros.R[0] = receptor
		case "indexPathForSelectedItem":
			if vista, ok := m.HLE.Vistas[receptor]; ok && vista.ColeccionSelItem >= 0 {
				sec := vista.ColeccionSelSec
				if sec < 0 {
					sec = 0
				}
				m.Registros.R[0] = m.HLE.obtenerIndexPath(sec, vista.ColeccionSelItem)
			} else {
				m.Registros.R[0] = 0
			}
		case "selectItemAtIndexPath:animated:scrollPosition:":
			// UICollectionView (B39): selección programática por
			// mensaje (índice en r2; animated/scrollPosition
			// ignorados declarados). Fuera de rango se ignora
			// conservando la selección (Diag), espejo del
			// selectRow: de tabla (B38). Nunca dispara el delegate.
			vista := m.HLE.obtenerVista(receptor, clase)
			meta, okMeta := m.HLE.IndexPaths[m.Registros.R[2]]
			aplica := false
			if okMeta {
				if vista.ColeccionMulti {
					aplica = meta.Seccion >= 0 && meta.Seccion < len(vista.ColeccionSecciones) &&
						meta.Fila >= 0 && meta.Fila < len(vista.ColeccionSecciones[meta.Seccion])
				} else {
					aplica = meta.Seccion == 0 && meta.Fila >= 0 && meta.Fila < len(vista.ColeccionTitulos)
				}
			}
			if aplica {
				vista.ColeccionSelSec = meta.Seccion
				vista.ColeccionSelItem = meta.Fila
			} else {
				m.Diag.Evento("hle", fmt.Sprintf("UICollectionView 0x%X selectItemAtIndexPath: fuera de rango (meta=%+v ok=%v): ignorado", receptor, meta, okMeta))
			}
			m.Registros.R[0] = receptor
		case "section":
			if meta, ok := m.HLE.IndexPaths[receptor]; ok {
				m.Registros.R[0] = uint32(meta.Seccion)
			} else {
				m.Registros.R[0] = 0
			}
		case "row", "item":
			// `item` (B25-condiciones): espejo de `row` — en esta
			// colección de una sección el item ES la fila del
			// IndexPath registrado (NSIndexPath.item de UIKit).
			if meta, ok := m.HLE.IndexPaths[receptor]; ok {
				m.Registros.R[0] = uint32(meta.Fila)
			} else {
				m.Registros.R[0] = 0
			}

		case "presentViewController:animated:completion:":
			// Presentación modal (B23): el presentador apila al
			// presentado en ModalPila y el cambio es INSTANTÁNEO
			// (la animación `animated:` se ignora declarada, sin
			// temporizador). AApcs: presentado=r2, animated=r3,
			// completion en [sp] (bloque, ver encolarCompletion).
			// Simplificación declarada: el objeto presentado hace
			// las veces de raíz de su vista en VistaUI (su Rect es
			// el rect de la modal y sus Subvistas su contenido,
			// como VistaObjeto); no hay un objeto VC separado con
			// `view` asociado ni ciclo viewDidLoad. Presentar dos
			// veces SIN dismiss APILA (la segunda modal queda
			// encima, como presentar desde la presentada). Sin
			// presentado (nil) no apila y no encola completion
			// (Diag visible); presentarse a sí mismo o un objeto
			// ya presentado se ignora (Diag) pero el completion
			// sí se encola, porque la llamada «vuelve».
			presentado := m.Registros.R[2]
			completion := m.Memoria.Leer32(m.Registros.R[13])
			if presentado == 0 {
				m.Diag.Evento("hle", fmt.Sprintf("presentViewController sobre 0x%X con presentado nil: ignorado (completion no encolado)", receptor))
			} else {
				duplicado := presentado == receptor
				for _, mp := range m.HLE.ModalPila {
					if mp.Presentado == presentado {
						duplicado = true
					}
				}
				if duplicado {
					m.Diag.Evento("hle", fmt.Sprintf("presentViewController sobre 0x%X presenta 0x%X ya presentado o a sí mismo: ignorado (no apila)", receptor, presentado))
				} else {
					vistaPresentada := m.HLE.obtenerVista(presentado, m.HLE.Instancias[presentado])
					if vistaPresentada.Clase == "UIAlertController" {
						// B36: el Rect del controlador es el TAMAÑO de
						// la caja; al presentar se centra en pantalla
						// (el pintor recentra igual: idempotente).
						if caja := cajaAlerta(vistaPresentada, m.HLE.BoundsPantalla()); caja[2] > 0 {
							vistaPresentada.Rect = caja
						}
					}
					m.HLE.ModalPila = append(m.HLE.ModalPila, ModalPres{Presentador: receptor, Presentado: presentado})
					m.Diag.Evento("hle", fmt.Sprintf("presentViewController: 0x%X presenta 0x%X (pila=%d, animated ignorado)", receptor, presentado, len(m.HLE.ModalPila)))
				}
				m.encolarCompletion(completion)
			}
			m.Registros.R[0] = receptor
		case "dismissViewControllerAnimated:completion:":
			// Cierre modal (B23): animated=r2 (ignorado declarado),
			// completion=r3. Vale sobre la presentada (se cierra a
			// sí misma y lo apilado encima) y sobre el presentador
			// (cierra lo que presentó y su cadena): se busca la
			// entrada MÁS BAJA en la que el receptor sea presentador
			// o presentado y se retiran esa y las de encima. Sin
			// coincidencia no cambia nada (Diag visible). El
			// completion se encola siempre que haya IMP, también
			// sin nada que cerrar (la llamada «vuelve»).
			cerrada := false
			for i, mp := range m.HLE.ModalPila {
				if mp.Presentador == receptor || mp.Presentado == receptor {
					m.HLE.ModalPila = m.HLE.ModalPila[:i]
					cerrada = true
					m.Diag.Evento("hle", fmt.Sprintf("dismissViewController sobre 0x%X: cerradas desde la entrada %d (pila=%d, animated ignorado)", receptor, i, len(m.HLE.ModalPila)))
					break
				}
			}
			if !cerrada {
				m.Diag.Evento("hle", fmt.Sprintf("dismissViewController sobre 0x%X sin modal que cerrar", receptor))
			}
			m.encolarCompletion(m.Registros.R[3])
			m.Registros.R[0] = receptor
		case "presentedViewController":
			// Lo presentado DIRECTAMENTE por el receptor (la entrada
			// más baja en la que es presentador); 0 si ninguna.
			m.Registros.R[0] = 0
			for _, mp := range m.HLE.ModalPila {
				if mp.Presentador == receptor {
					m.Registros.R[0] = mp.Presentado
					break
				}
			}
		case "presentingViewController":
			// Quién presentó al receptor (su entrada en la pila);
			// 0 si nadie lo presentó.
			m.Registros.R[0] = 0
			for _, mp := range m.HLE.ModalPila {
				if mp.Presentado == receptor {
					m.Registros.R[0] = mp.Presentador
					break
				}
			}
		case "initWithRootViewController:":
			// UINavigationController básico (B24): la pila nace con
			// la raíz dada (r2). La animación no aplica aquí. Con
			// raíz nil la pila queda vacía (Diag visible). Como en
			// B23, el VC/raíz hace las veces de raíz de su vista en
			// VistaUI. Reiniciar sobre un receptor ya inicializado
			// sustituye la pila por [raíz] (declarado; en UIKit init
			// sólo va sobre un alloc fresco).
			raiz := m.Registros.R[2]
			if m.HLE.NavPilas == nil {
				m.HLE.NavPilas = make(map[uint32][]uint32)
			}
			if raiz == 0 {
				m.HLE.NavPilas[receptor] = nil
				m.Diag.Evento("hle", fmt.Sprintf("UINavigationController 0x%X initWithRootViewController:nil: pila vacía", receptor))
			} else {
				m.HLE.obtenerVista(raiz, m.HLE.Instancias[raiz])
				m.HLE.NavPilas[receptor] = []uint32{raiz}
				m.Diag.Evento("hle", fmt.Sprintf("UINavigationController 0x%X initWithRootViewController: 0x%X (raíz)", receptor, raiz))
			}
			m.Registros.R[0] = receptor
		case "pushViewController:animated:":
			// Push (B24): vc=r2, animated=r3 IGNORADO declarado
			// (cambio instantáneo, sin temporizador). Sin pila previa
			// el primer push hace de raíz. Push de nil (Diag) o de un
			// VC ya presente en la pila en cualquier posición
			// (Diag) se ignora SIN duplicar entrada: declarado,
			// espejo del presentado duplicado de B23.
			vc := m.Registros.R[2]
			if vc == 0 {
				m.Diag.Evento("hle", fmt.Sprintf("UINavigationController 0x%X pushViewController:nil ignorado", receptor))
				m.Registros.R[0] = receptor
				break
			}
			if m.HLE.NavPilas == nil {
				m.HLE.NavPilas = make(map[uint32][]uint32)
			}
			duplicado := false
			for _, enPila := range m.HLE.NavPilas[receptor] {
				if enPila == vc {
					duplicado = true
				}
			}
			if duplicado {
				m.Diag.Evento("hle", fmt.Sprintf("UINavigationController 0x%X push del VC 0x%X ya en la pila: ignorado (sin duplicar)", receptor, vc))
			} else {
				m.HLE.obtenerVista(vc, m.HLE.Instancias[vc])
				m.HLE.NavPilas[receptor] = append(m.HLE.NavPilas[receptor], vc)
				m.Diag.Evento("hle", fmt.Sprintf("UINavigationController 0x%X pushViewController: 0x%X (pila=%d, animated ignorado)", receptor, vc, len(m.HLE.NavPilas[receptor])))
			}
			m.Registros.R[0] = receptor
		case "popViewControllerAnimated":
			// Pop (B24): animated=r2 IGNORADO declarado. Devuelve el
			// VC quitado en r0. La RAÍZ no sale con pop (como UIKit):
			// con un solo VC (o pila vacía) no cambia nada, devuelve
			// nil y deja Diag visible.
			pila := m.HLE.NavPilas[receptor]
			if len(pila) <= 1 {
				m.Diag.Evento("hle", fmt.Sprintf("UINavigationController 0x%X popViewControllerAnimated con pila=%d: sin cambio (la raíz no sale), devuelve nil", receptor, len(pila)))
				m.Registros.R[0] = 0
			} else {
				sacado := pila[len(pila)-1]
				m.HLE.NavPilas[receptor] = pila[:len(pila)-1]
				m.Diag.Evento("hle", fmt.Sprintf("UINavigationController 0x%X popViewControllerAnimated: sale 0x%X (pila=%d, animated ignorado)", receptor, sacado, len(m.HLE.NavPilas[receptor])))
				m.Registros.R[0] = sacado
			}
		case "topViewController":
			m.Registros.R[0] = m.HLE.topDeNav(receptor)
		case "setLeftBarButtonItem:", "setRightBarButtonItem:":
			// Laterales (B19): botones UIButton del sistema existente.
			// Al asignarlos ocupan su hueco (anchoSlotNav) en el rect de
			// la barra asociada y cuelgan de ella en la jerarquía; el
			// hueco se fija en este momento (mover la barra después no
			// reubica los huecos: limitación declarada). Reasignar o
			// pasar nil RETIRA al anterior (fuera de Subvistas y
			// oculto: ni pinta ni despacha, B19-condiciones defecto 2).
			if clase == "UINavigationBar" {
				// B83: sobre la barra, el item es un UIBarButtonItem
				// (B68) por identidad; 0 desasigna. Distinto del
				// camino B19 (UIButton sobre el navigationItem).
				vista := m.HLE.obtenerVista(receptor, clase)
				if selector == "setLeftBarButtonItem:" {
					vista.NavBarItemIzq = m.Registros.R[2]
				} else {
					vista.NavBarItemDer = m.Registros.R[2]
				}
				m.Registros.R[0] = receptor
				break
			}
			item, ok := m.itemNavDeReceptor(receptor, clase)
			if !ok {
				m.Registros.R[0] = receptor
				break
			}
			esIzquierdo := selector == "setLeftBarButtonItem:"
			nuevo := m.Registros.R[2]
			barra := m.barraDeItem(receptor)
			var anterior uint32
			if esIzquierdo {
				anterior, item.Izquierda = item.Izquierda, nuevo
				if item.Derecha == nuevo && nuevo != 0 {
					item.Derecha = 0
				}
			} else {
				anterior, item.Derecha = item.Derecha, nuevo
				if item.Izquierda == nuevo && nuevo != 0 {
					item.Izquierda = 0
				}
			}
			if anterior != 0 && anterior != nuevo {
				m.retirarLateralDeBarra(barra, anterior)
			}
			if nuevo != 0 {
				if _, existe := m.HLE.Botones[nuevo]; existe {
					if barra != nil {
						m.asignarHuecoLateral(barra, nuevo, esIzquierdo)
					}
				} else {
					m.Diag.Evento("hle", fmt.Sprintf("UINavigationItem %s: objeto 0x%X no es un boton modelado", selector, nuevo))
				}
			}
			m.Registros.R[0] = receptor
		case "leftBarButtonItem", "rightBarButtonItem":
			if clase == "UINavigationBar" {
				// B83: getter sobre la barra (0 sin fijar, declarado).
				if vista, ok := m.HLE.Vistas[receptor]; ok {
					if selector == "leftBarButtonItem" {
						m.Registros.R[0] = vista.NavBarItemIzq
					} else {
						m.Registros.R[0] = vista.NavBarItemDer
					}
				} else {
					m.Registros.R[0] = 0
				}
				break
			}
			if item, ok := m.HLE.ItemsNav[receptor]; ok {
				if selector == "leftBarButtonItem" {
					m.Registros.R[0] = item.Izquierda
				} else {
					m.Registros.R[0] = item.Derecha
				}
			} else {
				m.Registros.R[0] = 0
			}
		case "setContentSize:":
			// UIScrollView (B13): CGSize en r2/r3 (ancho, alto) en puntos.
			// Semántica al encoger DECIDIDA (condición B13): el clamp se
			// aplica SÓLO en setContentOffset:; encoger el contenido no
			// re-clampea un offset ya fijado (puede exceder el máximo
			// hasta el siguiente setContentOffset:). El pintor desplaza
			// por el offset almacenado tal cual, coherente con el getter.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.ContentAncho = math.Float32frombits(m.Registros.R[2])
			vista.ContentAlto = math.Float32frombits(m.Registros.R[3])
			m.Registros.R[0] = receptor
		case "contentSize":
			if sret {
				if vista, ok := m.HLE.Vistas[receptor]; ok {
					m.escribirPar2DSret(m.Registros.R[0], vista.ContentAncho, vista.ContentAlto)
				}
			}
		case "setContentOffset:":
			// UIScrollView (B13): CGPoint (x,y) en r2/r3 con clamp UIKit:
			// offset se acota a [0, max(0, contenido - bounds)] por eje
			// (bounds = tamaño del rect de la vista). Programático SIEMPRE
			// aplica, también con scrollEnabled=false (ese flag sólo
			// bloquea el scroll de usuario, como en UIKit real).
			vista := m.HLE.obtenerVista(receptor, clase)
			maxX := vista.ContentAncho - vista.Rect[2]
			if maxX < 0 {
				maxX = 0
			}
			maxY := vista.ContentAlto - vista.Rect[3]
			if maxY < 0 {
				maxY = 0
			}
			x := math.Float32frombits(m.Registros.R[2])
			y := math.Float32frombits(m.Registros.R[3])
			vista.ContentOffsetX = minF32(maxF32(x, 0), maxX)
			vista.ContentOffsetY = minF32(maxF32(y, 0), maxY)
			m.Registros.R[0] = receptor
		case "contentOffset":
			if sret {
				if vista, ok := m.HLE.Vistas[receptor]; ok {
					m.escribirPar2DSret(m.Registros.R[0], vista.ContentOffsetX, vista.ContentOffsetY)
				}
			}
		case "setMinimumValue:", "setMaximumValue:":
			// UISlider (B30): float en r2 (patrón de floats del
			// dispatcher, como setContentSize:/scale). Fijar el rango
			// clampea el valor vigente al rango efectivo (orden
			// declarado: max<min degenera a [min,min], ver
			// sliderMaxEfectivo). Sin evento: programático nunca
			// dispara valueChanged.
			vista := m.HLE.obtenerVista(receptor, clase)
			if selector == "setMinimumValue:" {
				vista.SliderMinimo = math.Float32frombits(m.Registros.R[2])
			} else {
				vista.SliderMaximo = math.Float32frombits(m.Registros.R[2])
			}
			vista.SliderValor = vista.sliderClamado(vista.SliderValor)
			m.Registros.R[0] = receptor
		case "minimumValue":
			if vista := m.vistaNumericaControl(receptor, clase); vista != nil {
				m.Registros.R[0] = math.Float32bits(vista.SliderMinimo)
			} else {
				m.Registros.R[0] = 0
			}
		case "maximumValue":
			if vista := m.vistaNumericaControl(receptor, clase); vista != nil {
				m.Registros.R[0] = math.Float32bits(vista.SliderMaximo)
			} else {
				m.Registros.R[0] = 0
			}
		case "setValue:", "setValue:animated:":
			// B30: programático SIEMPRE aplica (con clamp) y NUNCA
			// dispara valueChanged (semántica UIKit declarada).
			// animated: va en r3 y se ignora declarado.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.SliderValor = vista.sliderClamado(math.Float32frombits(m.Registros.R[2]))
			m.Registros.R[0] = receptor
		case "value":
			if vista := m.vistaNumericaControl(receptor, clase); vista != nil {
				m.Registros.R[0] = math.Float32bits(vista.SliderValor)
			} else {
				m.Registros.R[0] = 0
			}
		case "setProgress:animated:":
			// UIProgressView (B51): float en r2; animated (r3) se
			// IGNORA declarado (sin animación: el valor se fija ya).
			// Clamp declarado a [0,1] (NaN -> 0). Sin target/action
			// ni eventos. Sin frame previo la vista nace con rect a
			// cero vía obtenerVista (declarado B28/B31).
			vista := m.HLE.obtenerVista(receptor, clase)
			if vista.ProgresoDeshabilitado {
				// B119: deshabilitado no muta (único camino
				// modelado; el clamp ni siquiera aplica).
				m.Diag.Evento("hle", fmt.Sprintf("UIProgressView 0x%X setProgress:animated: ignorado (deshabilitado)", receptor))
			} else {
				prog := math.Float32frombits(m.Registros.R[2])
				if prog != prog || prog < 0 {
					prog = 0
				} else if prog > 1 {
					prog = 1
				}
				vista.Progreso = prog
			}
			m.Registros.R[0] = receptor
		case "progress":
			if vista := m.vistaNumericaControl(receptor, clase); vista != nil {
				m.Registros.R[0] = math.Float32bits(vista.Progreso)
			} else {
				m.Registros.R[0] = 0
			}
		case "startAnimating":
			// UIActivityIndicatorView (B53): sin frame la vista nace
			// con rect a cero vía obtenerVista (declarado B28/B31).
			vista := m.HLE.obtenerVista(receptor, clase)
			if vista.IndicadorDeshabilitado {
				// B120: deshabilitado no inicia (único inicio
				// modelado junto a setAnimating:1; sin gestos).
				m.Diag.Evento("hle", fmt.Sprintf("UIActivityIndicatorView 0x%X startAnimating ignorado (deshabilitado)", receptor))
			} else {
				vista.Animando = true
			}
			m.Registros.R[0] = receptor
		case "stopAnimating":
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.Animando = false
			m.Registros.R[0] = receptor
		case "setAnimating:":
			// Equivalente declarado: bool en r2 (0/1 como isAnimating).
			vista := m.HLE.obtenerVista(receptor, clase)
			if vista.IndicadorDeshabilitado && m.Registros.R[2] != 0 {
				// B120: iniciar deshabilitado no anima;
				// parar (r2==0) sí sigue (como stopAnimating).
				m.Diag.Evento("hle", fmt.Sprintf("UIActivityIndicatorView 0x%X setAnimating:1 ignorado (deshabilitado)", receptor))
			} else {
				vista.Animando = m.Registros.R[2] != 0
			}
			m.Registros.R[0] = receptor
		case "isAnimating":
			if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Animando {
				m.Registros.R[0] = 1
			} else {
				m.Registros.R[0] = 0
			}
		case "setHidesWhenStopped:":
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.OcultaAlParar = m.Registros.R[2] != 0
			m.Registros.R[0] = receptor
		case "hidesWhenStopped":
			// Sin vista aún: defecto UIKit true (sin crear nada).
			if vista, ok := m.HLE.Vistas[receptor]; ok && !vista.OcultaAlParar {
				m.Registros.R[0] = 0
			} else {
				m.Registros.R[0] = 1
			}
		case "setStepValue:":
			// UIStepper (B32): float en r2, patrón B30. Se guarda tal
			// cual (un paso ≤0 invierte/no mueve por aritmética del
			// gesto + clamp, declarado en aplicarStepper).
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.StepperPaso = math.Float32frombits(m.Registros.R[2])
			m.Registros.R[0] = receptor
		case "stepValue":
			if vista := m.vistaNumericaControl(receptor, clase); vista != nil {
				m.Registros.R[0] = math.Float32bits(vista.StepperPaso)
			} else {
				m.Registros.R[0] = 0
			}
		case "setWraps:":
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.StepperWraps = m.Registros.R[2] != 0
			m.Registros.R[0] = receptor
		case "wraps":
			if vista := m.vistaNumericaControl(receptor, clase); vista != nil && vista.StepperWraps {
				m.Registros.R[0] = 1
			} else {
				m.Registros.R[0] = 0
			}
		case "setSegmentTitles:":
			// UISegmentedControl SIMPLIFICADO (B33, declarado): los
			// segmentos se definen con un NSArray de NSString vía este
			// setter propio (NO es API de UIKit ni finge la API de
			// inserción de segmentos). Sin títulos: nada que pintar ni
			// seleccionar. Una selección que sale de rango se pierde.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.SegmentoTitulos = nil
			if lista, ok := m.HLE.Arrays[m.Registros.R[2]]; ok {
				for _, obj := range lista {
					vista.SegmentoTitulos = append(vista.SegmentoTitulos, m.claveDeObjeto(obj))
				}
			} else if m.Registros.R[2] != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("UISegmentedControl setSegmentTitles: NSArray desconocido 0x%X", m.Registros.R[2]))
			}
			if vista.SegmentoSeleccionado >= len(vista.SegmentoTitulos) {
				vista.SegmentoSeleccionado = -1
			}
			m.Registros.R[0] = receptor
		case "setSelectedSegmentIndex:":
			// B33: -1 deselecciona. Fuera de rango [−1,n) se IGNORA
			// conservando la selección previa (declarado, con Diag).
			// Programático: nunca dispara valueChanged.
			vista := m.HLE.obtenerVista(receptor, clase)
			indice := int(int32(m.Registros.R[2]))
			if indice == -1 || (indice >= 0 && indice < len(vista.SegmentoTitulos)) {
				vista.SegmentoSeleccionado = indice
			} else {
				m.Diag.Evento("hle", fmt.Sprintf("UISegmentedControl 0x%X setSelectedSegmentIndex:%d fuera de rango [-1,%d): ignorado, selección conservada (%d)", receptor, indice, len(vista.SegmentoTitulos), vista.SegmentoSeleccionado))
			}
			m.Registros.R[0] = receptor
		case "selectedSegmentIndex":
			seleccionado := -1
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				seleccionado = vista.SegmentoSeleccionado
			}
			m.Registros.R[0] = uint32(seleccionado)
		case "setNumberOfPages:":
			// UIPageControl (B66): entero en r2 (patrón B33). Negativas
			// se tratan como 0 (declarado). Al reducir por debajo de
			// la actual, currentPage se clampea a la ÚLTIMA página
			// (declarado, fijado por test); con 0 páginas vale 0.
			// Programático: nunca dispara valueChanged.
			vista := m.HLE.obtenerVista(receptor, clase)
			paginas := int(int32(m.Registros.R[2]))
			if paginas < 0 {
				paginas = 0
			}
			vista.Paginas = paginas
			if vista.PaginaActual > paginas-1 {
				vista.PaginaActual = paginas - 1
			}
			if vista.PaginaActual < 0 {
				vista.PaginaActual = 0
			}
			m.Registros.R[0] = receptor
		case "numberOfPages":
			paginas := 0
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				paginas = vista.Paginas
			}
			m.Registros.R[0] = uint32(paginas)
		case "setCurrentPage:":
			// B66: clamp declarado a [0, páginas-1]; con 0 páginas
			// queda en 0. Programático: nunca dispara valueChanged.
			vista := m.HLE.obtenerVista(receptor, clase)
			pagina := int(int32(m.Registros.R[2]))
			if vista.Paginas <= 0 || pagina < 0 {
				vista.PaginaActual = 0
			} else if pagina > vista.Paginas-1 {
				vista.PaginaActual = vista.Paginas - 1
			} else {
				vista.PaginaActual = pagina
			}
			m.Registros.R[0] = receptor
		case "currentPage":
			actual := 0
			if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Paginas > 0 {
				actual = vista.PaginaActual
			}
			m.Registros.R[0] = uint32(actual)
		case "setAxis:":
			// UIStackView (B81): entero r2 (0 vertical por defecto,
			// 1 horizontal; se guarda tal cual: el layout es
			// horizontal solo si vale 1). Recalcula franjas.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.EjeStack = int(int32(m.Registros.R[2]))
			m.repartirStackView(receptor)
			m.Registros.R[0] = receptor
		case "axis":
			eje := 0
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				eje = vista.EjeStack
			}
			m.Registros.R[0] = uint32(eje)
		case "setSpacing:":
			// UIStackView (B81): puntos enteros en r2; defecto 0 y
			// negativa clampea a 0 al fijar (declarado). Recalcula.
			vista := m.HLE.obtenerVista(receptor, clase)
			espaciado := int(int32(m.Registros.R[2]))
			if espaciado < 0 {
				espaciado = 0
			}
			vista.EspaciadoStack = espaciado
			m.repartirStackView(receptor)
			m.Registros.R[0] = receptor
		case "spacing":
			espaciado := 0
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				espaciado = vista.EspaciadoStack
			}
			m.Registros.R[0] = uint32(espaciado)
		case "addArrangedSubview:":
			// UIStackView (B81): registra la vista (r2) EN ORDEN como
			// arranged subview e hija del stack y recalcula. Segunda
			// adjunción de la MISMA vista al MISMO stack: ignorada
			// (declarado, espejo recognizers B42), sin duplicar.
			vista := m.HLE.obtenerVista(receptor, clase)
			subObj := m.Registros.R[2]
			duplicada := false
			for _, o := range vista.StackArranged {
				if o == subObj {
					duplicada = true
				}
			}
			if !duplicada {
				claseSub := m.HLE.Instancias[subObj]
				if claseSub == "" {
					claseSub = "UIView"
				}
				sub := m.HLE.obtenerVista(subObj, claseSub)
				sub.Padre = receptor
				vista.StackArranged = append(vista.StackArranged, subObj)
				if !containsUint32(vista.Subvistas, subObj) {
					vista.Subvistas = append(vista.Subvistas, subObj)
				}
				m.repartirStackView(receptor)
			}
			m.Registros.R[0] = receptor
		case "setDatePickerMode:":
			// UIDatePicker (B76): entero en r2 (patrón B66). Defecto
			// 0 (Date). Fuera de rango (p. ej. 99) se guarda TAL
			// CUAL, declarado: sin validación de enums.
			vista := m.HLE.obtenerVista(receptor, clase)
			if vista.FechaDeshabilitado {
				// B111: deshabilitado no muta modo (único camino
				// de cambio modelado; sin ruedas/gesto aquí).
				m.Diag.Evento("hle", fmt.Sprintf("UIDatePicker 0x%X setDatePickerMode: ignorado (deshabilitado)", receptor))
			} else {
				vista.DatePickerModo = int(int32(m.Registros.R[2]))
			}
			m.Registros.R[0] = receptor
		case "datePickerMode":
			modo := 0
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				modo = vista.DatePickerModo
			}
			m.Registros.R[0] = uint32(modo)
		case "setCountDownDuration:":
			// UIDatePicker (B76): segundos en r2. Clamp declarado:
			// negativa se almacena/leé como 0 (pivote exacto 0 vale 0).
			vista := m.HLE.obtenerVista(receptor, clase)
			if vista.FechaDeshabilitado {
				// B111: deshabilitado no muta duración (único
				// camino de cambio modelado; sin ruedas/gesto).
				m.Diag.Evento("hle", fmt.Sprintf("UIDatePicker 0x%X setCountDownDuration: ignorado (deshabilitado)", receptor))
			} else {
				duracion := int(int32(m.Registros.R[2]))
				if duracion < 0 {
					duracion = 0
				}
				vista.DatePickerDuracion = duracion
			}
			m.Registros.R[0] = receptor
		case "countDownDuration":
			duracion := 0
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				duracion = vista.DatePickerDuracion
			}
			m.Registros.R[0] = uint32(duracion)
		case "setAlertTitle:", "setAlertMessage:":
			// UIAlertController mínimo (B36, declarado): setters
			// propios de título/mensaje (NO son la API de
			// UIAlertController, que recibe título/mensaje en su
			// init: aquí se fijan tras alloc/initWithFrame:). El
			// texto se guarda verbatim con su NSString (patrón B28);
			// vacío ⇒ nada que pintar de ese campo (sin inventos).
			vista := m.HLE.obtenerVista(receptor, clase)
			_ = vista
			ctrl := m.alertaCtrlDe(receptor)
			if selector == "setAlertTitle:" {
				ctrl.TituloPtr = m.Registros.R[2]
				ctrl.Titulo = m.textoDeArgHLE(m.Registros.R[2])
			} else {
				ctrl.MensajePtr = m.Registros.R[2]
				ctrl.Mensaje = m.textoDeArgHLE(m.Registros.R[2])
			}
			m.Registros.R[0] = receptor
		case "alertTitle", "alertMessage":
			var ptr uint32
			if ctrl := m.HLE.AlertaCtrl; ctrl != nil && ctrl.Objeto == receptor {
				if selector == "alertTitle" {
					ptr = ctrl.TituloPtr
				} else {
					ptr = ctrl.MensajePtr
				}
			}
			m.Registros.R[0] = ptr
		case "setAlertButtonTitles:", "setAlertButtonActions:":
			// B36: dos setters propios paralelos — botón i = título i
			// + acción i (selector despachado al delegate al tocarlo;
			// sin delegate/IMP el toque descarta igualmente). Sin
			// fingir UIAlertAction ni handlers por bloque de UIKit.
			// Re-fijar una lista conserva por índice lo ya fijado en
			// la otra (título o acción preexistente se mantiene).
			m.HLE.obtenerVista(receptor, clase)
			ctrl := m.alertaCtrlDe(receptor)
			var textos []string
			if lista, ok := m.HLE.Arrays[m.Registros.R[2]]; ok {
				for _, obj := range lista {
					textos = append(textos, m.claveDeObjeto(obj))
				}
			} else if m.Registros.R[2] != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("UIAlertController %s: NSArray desconocido 0x%X", selector, m.Registros.R[2]))
			}
			nuevos := make([]BotonAlertaCtrl, len(textos))
			for i := range textos {
				if i < len(ctrl.Botones) {
					nuevos[i] = ctrl.Botones[i]
				}
				if selector == "setAlertButtonTitles:" {
					nuevos[i].Titulo = textos[i]
				} else {
					nuevos[i].Accion = textos[i]
				}
			}
			ctrl.Botones = nuevos
			m.Registros.R[0] = receptor
		case "initWithTarget:action:":
			// UIPanGestureRecognizer (B42) / UITapGestureRecognizer
			// (B45, misma maquinaria): target en r2, acción en
			// r3 (cadena C o NSString). Camino de creación elegido
			// (la API real del recognizer); addTarget:action: también
			// se admite y reasigna (ver su caso). El tipo lo fija la
			// clase del receptor.
			recog := m.panRecogDe(receptor)
			recog.EsTap = clase == "UITapGestureRecognizer"
			recog.EsLongPress = clase == "UILongPressGestureRecognizer"
			recog.EsSwipe = clase == "UISwipeGestureRecognizer"
			recog.EsPinch = clase == "UIPinchGestureRecognizer"
			recog.EsRotation = clase == "UIRotationGestureRecognizer"
			recog.EsEdgePan = clase == "UIScreenEdgePanGestureRecognizer"
			recog.EsPress = clase == "UIPressGestureRecognizer"
			recog.Target = m.Registros.R[2]
			recog.Accion = m.leerCadena(m.Registros.R[3])
			m.Registros.R[0] = receptor
		case "addTarget:action:":
			recog := m.panRecogDe(receptor)
			recog.EsTap = clase == "UITapGestureRecognizer"
			recog.EsLongPress = clase == "UILongPressGestureRecognizer"
			recog.EsSwipe = clase == "UISwipeGestureRecognizer"
			recog.EsPinch = clase == "UIPinchGestureRecognizer"
			recog.EsRotation = clase == "UIRotationGestureRecognizer"
			recog.EsEdgePan = clase == "UIScreenEdgePanGestureRecognizer"
			recog.EsPress = clase == "UIPressGestureRecognizer"
			recog.Target = m.Registros.R[2]
			recog.Accion = m.leerCadena(m.Registros.R[3])
			m.Registros.R[0] = receptor
		case "addGestureRecognizer:":
			// B42: adjunta el recognizer (r2) a esta vista. Segunda
			// adjunción (a esta u otra vista) IGNORADA con Diag:
			// un recognizer recuerda UNA vista adjunta (declarado).
			vista := m.HLE.obtenerVista(receptor, clase)
			recog := m.panRecogDe(m.Registros.R[2])
			if recog.Vista != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("addGestureRecognizer: 0x%X ya adjunto a 0x%X: segunda adjunción a 0x%X ignorada", recog.Objeto, recog.Vista, receptor))
			} else {
				recog.Vista = receptor
				recog.Estado = gestoPosible
				if !containsUint32(vista.Gestos, recog.Objeto) {
					vista.Gestos = append(vista.Gestos, recog.Objeto)
				}
				m.Diag.Evento("hle", fmt.Sprintf("addGestureRecognizer: 0x%X adjunto a 0x%X", recog.Objeto, receptor))
			}
			m.Registros.R[0] = receptor
		case "translationInView:", "translation":
			// B42: devuelve el SNAPSHOT del último dispatch (o el
			// fijado por setTranslation:): legible también desde el
			// callback, porque el dispatch lo fija antes de saltar.
			// La vista pasada en r2 se ignora (declarado: la
			// translation es el desplazamiento acumulado en pantalla).
			recog := m.panRecogDe(receptor)
			if sret {
				m.escribirPar2DSret(m.Registros.R[0], recog.TransX, recog.TransY)
			} else {
				m.Registros.R[0] = math.Float32bits(recog.TransX)
				m.Registros.R[1] = math.Float32bits(recog.TransY)
			}
		case "setTranslation:inView:":
			// B42: reinicia el origen para que la translation actual
			// pase a ser la fijada (dx en r2, dy en r3 como
			// setContentOffset:); la vista en pila se ignora.
			recog := m.panRecogDe(receptor)
			recog.TransX = math.Float32frombits(m.Registros.R[2])
			recog.TransY = math.Float32frombits(m.Registros.R[3])
			recog.OrigenX = m.TocX - recog.TransX
			recog.OrigenY = m.TocY - recog.TransY
			m.Registros.R[0] = receptor
		case "state":
			recog := m.panRecogDe(receptor)
			m.Registros.R[0] = uint32(recog.Estado)
		case "setEnabled:":
			// API común de recognizer (B70): bool en r2 (≠0 habilita).
			// Defecto true al nacer (panRecogDe). Deshabilitar A MITAD
			// de un gesto capturado cancela el tracking EN SILENCIO:
			// estado a possible, dedos liberados y sin dispatch
			// posterior (declarado y fijado por test).
			if clase == "UIBarButtonItem" {
				// B89: mismo bool r2 (≠0 habilita, basura incluida
				// como B70) sobre el item B68; defecto true.
				if item, ok := m.itemBarraDeReceptor(receptor, clase); ok {
					item.Habilitado = m.Registros.R[2] != 0
				}
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UIButton" {
				// B91: solo UIButton (fuera el resto de UIControl,
				// declarado). Booleano invertido por dentro
				// (cero=habilitado); ≠0 en r2 habilita como B70/B89.
				boton, ok := m.HLE.Botones[receptor]
				if !ok {
					boton = &BotonUI{}
					m.HLE.Botones[receptor] = boton
				}
				boton.Deshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UISwitch" {
				// B93: solo UISwitch en esta tarea (fuera el resto
				// de UIControl, declarado). Invertido por dentro
				// (cero=habilitado); la vista se crea perezosa vía
				// obtenerVista como en setOn:.
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.SwitchDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UISlider" {
				// B95: solo UISlider en esta tarea (fuera el resto
				// de UIControl, declarado). Invertido por dentro
				// (cero=habilitado); vista perezosa vía obtenerVista.
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.SliderDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UIStepper" {
				// B97: solo UIStepper en esta tarea (fuera el resto
				// de UIControl, declarado). Invertido por dentro
				// (cero=habilitado); vista vía obtenerVista.
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.StepperDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UISegmentedControl" {
				// B99: solo UISegmentedControl en esta tarea
				// (fuera el resto de UIControl, declarado).
				// Invertido por dentro (cero=habilitado); vista
				// perezosa vía obtenerVista.
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.SegmentoDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UIPageControl" {
				// B101: solo UIPageControl en esta tarea (fuera el
				// resto de UIControl, declarado). Invertido por
				// dentro (cero=habilitado); vista perezosa vía
				// obtenerVista.
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.PaginaDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UISearchBar" {
				// B103: solo UISearchBar en esta tarea (fuera el
				// resto de UIControl, declarado). Invertido por
				// dentro (cero=habilitado); vista perezosa vía
				// obtenerVista.
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.BuscadorDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UIPickerView" {
				// B105: solo UIPickerView en esta tarea (fuera
				// el resto de UIControl, declarado). Invertido
				// por dentro (cero=habilitado); vista perezosa
				// vía obtenerVista.
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.PickerDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UITextField" {
				// B107: solo UITextField en esta tarea (fuera
				// UITextView y el resto, declarado). Invertido
				// por dentro (cero=habilitado); vista perezosa
				// vía obtenerVista (alloc no la crea: solo
				// recognizers/botón/stepper nacen ahí).
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.CampoDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UITextView" {
				// B109: solo UITextView en esta tarea (fuera
				// el resto de UIControl, declarado). Invertido
				// por dentro (cero=habilitado); vista perezosa
				// vía obtenerVista (alloc no la crea: solo
				// recognizers/botón/stepper nacen ahí).
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.TextoViewDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UIDatePicker" {
				// B111: solo UIDatePicker en esta tarea (fuera
				// el resto de UIControl, declarado). Invertido
				// por dentro (cero=habilitado); vista perezosa
				// vía obtenerVista (alloc no la crea; sin
				// defectos propios suyos al crearla).
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.FechaDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UIRefreshControl" {
				// B113: solo UIRefreshControl en esta tarea
				// (fuera el resto de UIControl, declarado).
				// Invertido por dentro (cero=habilitado);
				// vista perezosa vía obtenerVista (alloc no
				// la crea; sin defectos propios al crearla).
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.RefrescoDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UIProgressView" {
				// B119: solo UIProgressView en esta tarea
				// (fuera el resto de UIControl, declarado).
				// Invertido por dentro (cero=habilitado);
				// vista perezosa vía obtenerVista (alloc no
				// la crea; sin defectos propios al crearla).
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.ProgresoDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			if clase == "UIActivityIndicatorView" {
				// B120: solo UIActivityIndicatorView en esta
				// tarea (fuera el resto de UIControl,
				// declarado). Invertido por dentro
				// (cero=habilitado); vista perezosa vía
				// obtenerVista (alloc no la crea; con defecto
				// propio OcultaAlParar=true al crearla).
				vista := m.HLE.obtenerVista(receptor, clase)
				vista.IndicadorDeshabilitado = m.Registros.R[2] == 0
				m.Registros.R[0] = receptor
				break
			}
			recog := m.panRecogDe(receptor)
			recog.Habilitado = m.Registros.R[2] != 0
			if !recog.Habilitado && m.panRecogActivo && m.panRecogObj == receptor {
				recog.Estado = gestoPosible
				recog.Reconocido = false
				recog.Escala = 1
				recog.Rotacion = 0
				m.panRecogActivo = false
				m.panRecogObj = 0
				m.reiniciarPinch()
				m.Diag.Evento("hle", fmt.Sprintf("recognizer 0x%X deshabilitado a mitad de gesto: tracking cancelado sin dispatch posterior", receptor))
			}
			m.Registros.R[0] = receptor
		case "isEnabled":
			if clase == "UIBarButtonItem" {
				// B89: getter del item (defecto true; creándolo si
				// falta vía itemBarraDeReceptor, como el setter).
				habilitado := true
				if item, ok := m.itemBarraDeReceptor(receptor, clase); ok {
					habilitado = item.Habilitado
				}
				if habilitado {
					m.Registros.R[0] = 1
				} else {
					m.Registros.R[0] = 0
				}
				break
			}
			if clase == "UIButton" {
				// B91: getter del botón (cero=habilitado; sin
				// entrada también true, sin crear estado).
				if boton, ok := m.HLE.Botones[receptor]; ok && boton.Deshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UISwitch" {
				// B93: getter del switch (cero=habilitado; sin
				// vista también true, sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.SwitchDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UISlider" {
				// B95: getter del slider (cero=habilitado; sin
				// vista también true, sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.SliderDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UIStepper" {
				// B97: getter del stepper (cero=habilitado; sin
				// vista también true, sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.StepperDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UISegmentedControl" {
				// B99: getter del segmentado (cero=habilitado;
				// sin vista también true, sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.SegmentoDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UIPageControl" {
				// B101: getter del page control (cero=habilitado;
				// sin vista también true, sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.PaginaDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UISearchBar" {
				// B103: getter de la search bar (cero=habilitado;
				// sin vista también true, sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.BuscadorDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UIPickerView" {
				// B105: getter del picker (cero=habilitado; sin
				// vista también true, sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.PickerDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UITextField" {
				// B107: getter del campo (cero=habilitado; sin
				// vista también true, sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.CampoDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UITextView" {
				// B109: getter de la vista de texto
				// (cero=habilitado; sin vista también true,
				// sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.TextoViewDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UIDatePicker" {
				// B111: getter del date picker
				// (cero=habilitado; sin vista también true,
				// sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.FechaDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UIRefreshControl" {
				// B113: getter del refresh
				// (cero=habilitado; sin vista también true,
				// sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.RefrescoDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UIProgressView" {
				// B119: getter del progress
				// (cero=habilitado; sin vista también true,
				// sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.ProgresoDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if clase == "UIActivityIndicatorView" {
				// B120: getter del indicador
				// (cero=habilitado; sin vista también true,
				// sin crear la vista).
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.IndicadorDeshabilitado {
					m.Registros.R[0] = 0
				} else {
					m.Registros.R[0] = 1
				}
				break
			}
			if m.panRecogDe(receptor).Habilitado {
				m.Registros.R[0] = 1
			} else {
				m.Registros.R[0] = 0
			}
		case "view":
			// UIGestureRecognizer.view (B72): vista adjunta desde el
			// REGISTRO COMÚN panRecogDe para todos los tipos (0 si
			// ninguna); la segunda adjunción no la cambia (B42).
			m.Registros.R[0] = m.panRecogDe(receptor).Vista
		case "setCancelsTouchesInView:":
			// API común de recognizer (B78): bool en r2 (≠0 cancela,
			// basura ≠0 también como en enabled B70). Defecto true
			// al nacer (panRecogDe, todos los tipos). Con false, el
			// pan puro entrega además a la vista (B79: cola
			// existente extendida, drenada al terminar el evento).
			recog := m.panRecogDe(receptor)
			recog.CancelaTouches = m.Registros.R[2] != 0
			m.Registros.R[0] = receptor
		case "cancelsTouchesInView":
			if m.panRecogDe(receptor).CancelaTouches {
				m.Registros.R[0] = 1
			} else {
				m.Registros.R[0] = 0
			}
		case "setAttributedTitle:":
			// UIRefreshControl (B74): el título atribuido llega como
			// NSString en el mismo slot (superficie mínima declarada:
			// no hay clase NSAttributedString en el catálogo; sin
			// inventar una). Se conserva la identidad (ptr) y el
			// contenido resuelto para el pintado centrado.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.TituloAtrPtr = m.Registros.R[2]
			if texto, ok := m.hleTextoNSString(m.Registros.R[2]); ok {
				vista.TituloAtr = texto
			} else {
				vista.TituloAtr = m.leerCadena(m.Registros.R[2])
			}
			m.Registros.R[0] = receptor
		case "attributedTitle":
			// Sin fijar (o sin vista): 0 declarado.
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				m.Registros.R[0] = vista.TituloAtrPtr
			} else {
				m.Registros.R[0] = 0
			}
		case "beginRefreshing":
			// B113: deshabilitado no inicia el refresco (único
			// inicio modelado; el gesto de scroll no existe
			// aquí, declarado B74). endRefreshing no se guarda:
			// parar siempre funciona (declarado y fijado).
			vista := m.HLE.obtenerVista(receptor, clase)
			if vista.RefrescoDeshabilitado {
				m.Diag.Evento("hle", fmt.Sprintf("UIRefreshControl 0x%X beginRefreshing ignorado (deshabilitado)", receptor))
			} else {
				vista.Refrescando = true
			}
			m.Registros.R[0] = receptor
		case "endRefreshing":
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.Refrescando = false
			m.Registros.R[0] = receptor
		case "isRefreshing":
			if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Refrescando {
				m.Registros.R[0] = 1
			} else {
				m.Registros.R[0] = 0
			}
		case "setDirection:":
			// UISwipeGestureRecognizer (B49): máscara en r2
			// (Right=1, Left=2, Up=4, Down=8); sin configurar queda
			// 0 (ninguna dirección, defecto declarado). Guarda
			// EsSwipe (B49-condiciones): otros recognizers lo ignoran.
			recog := m.panRecogDe(receptor)
			if recog.EsSwipe {
				recog.Direcciones = m.Registros.R[2]
			}
			m.Registros.R[0] = receptor
		case "direction":
			recog := m.panRecogDe(receptor)
			if recog.EsSwipe {
				m.Registros.R[0] = recog.Direcciones
			} else {
				m.Registros.R[0] = 0
			}
		case "setEdges:":
			// UIScreenEdgePanGestureRecognizer (B62): máscara en r2
			// (Left=1, Right=2, Top=4, Bottom=8); sin configurar queda
			// 0 (ningún borde, defecto declarado). Guarda EsEdgePan
			// (espejo de la guarda de setDirection: en B49-condiciones).
			recog := m.panRecogDe(receptor)
			if recog.EsEdgePan {
				recog.Bordes = m.Registros.R[2]
			}
			m.Registros.R[0] = receptor
		case "edges":
			recog := m.panRecogDe(receptor)
			if recog.EsEdgePan {
				m.Registros.R[0] = recog.Bordes
			} else {
				m.Registros.R[0] = 0
			}
		case "setComponentTitles:":
			// UIPickerView SIMPLIFICADO (B35, declarado): componentes y
			// filas con un NSArray de NSArray de NSString vía este
			// setter propio (NO es API de UIKit ni finge un
			// dataSource). La selección se normaliza por componente:
			// fuera de rango tras cambiar títulos vuelve a −1.
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.PickerComponentes = nil
			if lista, ok := m.HLE.Arrays[m.Registros.R[2]]; ok {
				for _, arrObj := range lista {
					var comp []string
					if internas, ok2 := m.HLE.Arrays[arrObj]; ok2 {
						for _, obj := range internas {
							comp = append(comp, m.claveDeObjeto(obj))
						}
					} else {
						m.Diag.Evento("hle", fmt.Sprintf("UIPickerView setComponentTitles: elemento 0x%X no es NSArray modelado", arrObj))
					}
					vista.PickerComponentes = append(vista.PickerComponentes, comp)
				}
			} else if m.Registros.R[2] != 0 {
				m.Diag.Evento("hle", fmt.Sprintf("UIPickerView setComponentTitles: NSArray desconocido 0x%X", m.Registros.R[2]))
			}
			previa := vista.PickerSeleccion
			vista.PickerSeleccion = make([]int, len(vista.PickerComponentes))
			for i := range vista.PickerSeleccion {
				vista.PickerSeleccion[i] = -1
				if i < len(previa) && previa[i] >= 0 && previa[i] < len(vista.PickerComponentes[i]) {
					vista.PickerSeleccion[i] = previa[i]
				}
			}
			m.Registros.R[0] = receptor
		case "selectRow:inComponent:animated:":
			// B35: fila en r2, componente en r3 (verificado por
			// round-trip discriminante en tests), animated en [sp]
			// ignorado declarado. Programático: NUNCA dispara el
			// delegate (semántica UIKit). Fuera de rango se IGNORA
			// conservando la selección (declarado, como el
			// segmentado), con Diag visible.
			vista := m.HLE.obtenerVista(receptor, clase)
			m.normalizarSeleccionPicker(vista)
			fila := int(int32(m.Registros.R[2]))
			componente := int(int32(m.Registros.R[3]))
			if componente < 0 || componente >= len(vista.PickerComponentes) {
				m.Diag.Evento("hle", fmt.Sprintf("UIPickerView 0x%X selectRow:%d inComponent:%d fuera de rango [-1,%d): ignorado", receptor, fila, componente, len(vista.PickerComponentes)))
			} else if fila < 0 || fila >= len(vista.PickerComponentes[componente]) {
				m.Diag.Evento("hle", fmt.Sprintf("UIPickerView 0x%X selectRow:%d inComponent:%d fuera de rango [0,%d): ignorado, selección conservada (%d)", receptor, fila, componente, len(vista.PickerComponentes[componente]), vista.PickerSeleccion[componente]))
			} else {
				vista.PickerSeleccion[componente] = fila
			}
			m.Registros.R[0] = receptor
		case "selectedRow:inComponent:":
			fila := -1
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				componente := int(int32(m.Registros.R[2]))
				if componente >= 0 && componente < len(vista.PickerSeleccion) {
					fila = vista.PickerSeleccion[componente]
				}
			}
			m.Registros.R[0] = uint32(fila)
		case "setScrollEnabled:":
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.ScrollHabilitado = m.Registros.R[2] != 0
			m.Registros.R[0] = receptor
		case "isScrollEnabled":
			if vista, ok := m.HLE.Vistas[receptor]; ok && !vista.ScrollHabilitado {
				m.Registros.R[0] = 0
			} else {
				m.Registros.R[0] = 1
			}
		case "setOn:animated:", "setOn:":
			// UISwitch (B14): r2 = on (BOOL), r3 = animated IGNORADO
			// (declarado: el estado cambia al instante, sin temporizador
			// ni animación en este modelo).
			vista := m.HLE.obtenerVista(receptor, clase)
			vista.SwitchOn = m.Registros.R[2] != 0
			m.Registros.R[0] = receptor
		case "isOn", "on":
			if vista, ok := m.HLE.Vistas[receptor]; ok && vista.SwitchOn {
				m.Registros.R[0] = 1
			} else {
				m.Registros.R[0] = 0
			}
		case "setTitle:forState:":
			// UIButton: título NSString en r2; el estado (r3) no se
			// modela por separado (un solo título observable).
			if boton, ok := m.HLE.Botones[receptor]; ok {
				boton.Titulo = m.Registros.R[2]
				if texto, ok := m.hleTextoNSString(m.Registros.R[2]); ok {
					boton.TituloTexto = texto
				} else {
					boton.TituloTexto = m.leerCadena(m.Registros.R[2])
				}
			}
			m.Registros.R[0] = receptor
		case "titleForState:":
			if boton, ok := m.HLE.Botones[receptor]; ok {
				m.Registros.R[0] = boton.Titulo
			} else {
				m.Registros.R[0] = 0
			}
		case "addSubview:":
			// UIView: jerarquía real padre -> hijo (B7: reparentado y
			// orden). Si el hijo colgaba de otro padre se le quita de su
			// lista de Subvistas (sin dejar entradas obsoletas); si ya
			// estaba en este padre se mueve al final (bring-to-front de
			// UIKit). La guarda hijo.Padre==padre del pintor queda como
			// defensa para snapshots construidos a mano.
			padre := m.HLE.obtenerVista(receptor, clase)
			hijoDir := m.Registros.R[2]
			claseHijo := m.HLE.Instancias[hijoDir]
			if claseHijo == "" {
				claseHijo = m.HLE.Clases[hijoDir]
			}
			hijo := m.HLE.obtenerVista(hijoDir, claseHijo)
			if hijo.Padre != 0 && hijo.Padre != receptor {
				if vieja, ok := m.HLE.Vistas[hijo.Padre]; ok {
					vieja.Subvistas = quitarDeSubvistas(vieja.Subvistas, hijoDir)
				}
			}
			hijo.Padre = receptor
			padre.Subvistas = quitarDeSubvistas(padre.Subvistas, hijoDir)
			padre.Subvistas = append(padre.Subvistas, hijoDir)
			m.Registros.R[0] = receptor
		case "removeSubview:":
			// UIView: quita al hijo de este padre (lista y Padre), sin
			// tocarlo si colgaba de otro padre.
			hijoDir := m.Registros.R[2]
			if padre, ok := m.HLE.Vistas[receptor]; ok {
				padre.Subvistas = quitarDeSubvistas(padre.Subvistas, hijoDir)
			}
			if hijo, ok := m.HLE.Vistas[hijoDir]; ok && hijo.Padre == receptor {
				hijo.Padre = 0
			}
			m.Registros.R[0] = receptor
		case "makeKeyAndVisible":
			// UIWindow: esta instancia pasa a ser la ventana clave visible.
			m.HLE.Ventana = receptor
			m.HLE.VentanaVisible = true
			m.HLE.obtenerVista(receptor, clase).Visible = true
			m.Registros.R[0] = receptor
		case "setHidden:":
			if boton, ok := m.HLE.Botones[receptor]; ok {
				boton.Oculto = m.Registros.R[2] != 0
			}
			if vista, ok := m.HLE.Vistas[receptor]; ok {
				vista.Oculto = m.Registros.R[2] != 0
			}
			m.Registros.R[0] = receptor
		case "setTag:":
			m.HLE.Tags[receptor] = m.Registros.R[2]
			m.Registros.R[0] = receptor
		case "tag":
			m.Registros.R[0] = m.HLE.Tags[receptor]
		case "initWithTitle:message:delegate:cancelButtonTitle:otherButtonTitles:":
			// UIAlertView: se guardan el delegado y los títulos de botón
			// (cancelar primero y luego los varargs, terminados en NULL).
			objeto := m.HLE.SiguienteObj
			m.HLE.SiguienteObj += 4
			m.HLE.Instancias[objeto] = "UIAlertView"
			alerta := &AlertaUI{Objeto: objeto}
			sp := m.Registros.R[13]
			alerta.Titulo = m.Registros.R[2]
			alerta.Mensaje = m.Registros.R[3]
			alerta.Delegado = m.Memoria.Leer32(sp)
			if titulo := m.Memoria.Leer32(sp + 4); titulo != 0 {
				alerta.Titulos = append(alerta.Titulos, titulo)
			}
			for k := uint32(8); k < 0x40; k += 4 {
				titulo := m.Memoria.Leer32(sp + k)
				if titulo == 0 {
					break
				}
				alerta.Titulos = append(alerta.Titulos, titulo)
			}
			m.HLE.Alerta = alerta
			if os.Getenv("IOS_DUMP_ALERTA") != "" {
				titulo, _ := m.hleTextoNSString(alerta.Titulo)
				mensaje, _ := m.hleTextoNSString(alerta.Mensaje)
				fmt.Fprintf(os.Stderr, "ALERTACREADA paso=%d obj=0x%X delegado=0x%X titulos=%d titulo=%q mensaje=%q\n",
					m.Pasos, objeto, alerta.Delegado, len(alerta.Titulos), titulo, mensaje)
			}
			m.Registros.R[0] = objeto
		case "show":
			if alerta := m.HLE.Alerta; alerta != nil && receptor == alerta.Objeto {
				alerta.Visible = true
			}
			m.Registros.R[0] = receptor
		case "buttonTitleAtIndex:":
			if alerta := m.HLE.Alerta; alerta != nil && receptor == alerta.Objeto {
				if indice := m.Registros.R[2]; int(indice) < len(alerta.Titulos) {
					m.Registros.R[0] = alerta.Titulos[indice]
				} else {
					m.Registros.R[0] = 0
				}
			}
		case "intValue", "integerValue":
			if texto, ok := m.hleTextoNSString(receptor); ok {
				m.Registros.R[0] = 0
				if n, err := strconv.Atoi(strings.TrimSpace(texto)); err == nil {
					m.Registros.R[0] = uint32(n)
				}
				if os.Getenv("IOS_DUMP_ALERTA") != "" {
					fmt.Fprintf(os.Stderr, "INTVALUE paso=%d obj=0x%X texto=%q -> %d\n",
						m.Pasos, receptor, texto, m.Registros.R[0])
				}
			}
		case "isEqualToString:":
			a, oka := m.hleTextoNSString(receptor)
			b, okb := m.hleTextoNSString(m.Registros.R[2])
			m.Registros.R[0] = 0
			if oka && okb && a == b {
				m.Registros.R[0] = 1
			}
		case "mainScreen":
			// UIScreen (B3): singleton del perfil, misma instancia siempre.
			m.Registros.R[0] = m.HLE.PantallaPrincipal()
		case "scale":
			if clase == "UIPinchGestureRecognizer" {
				// B58: snapshot vigente del pinch (distancia actual /
				// inicial), legible durante el callback como la
				// translation del pan (B42).
				m.Registros.R[0] = math.Float32bits(m.panRecogDe(receptor).Escala)
			} else {
				// UIScreen.scale: píxeles por punto del perfil (B9; 1 por defecto).
				m.Registros.R[0] = math.Float32bits(m.HLE.EscalaPantallaEfectiva())
			}
		case "rotation":
			if clase == "UIRotationGestureRecognizer" {
				// B60: snapshot vigente (ángulo actual menos el
				// inicial, normalizado a (-π,π]), legible durante
				// el callback como scale/translation (B42/B58).
				m.Registros.R[0] = math.Float32bits(m.panRecogDe(receptor).Rotacion)
			} else {
				m.Registros.R[0] = 0
			}
		case "applicationFrame":
			if sret && m.HLE.esPantallaUIScreen(receptor) {
				m.escribirCGRectSret(m.Registros.R[0], m.HLE.ApplicationFramePantalla())
			}
		case "bounds", "frame":
			// Getter de CGRect: se responde con el perfil de pantalla para que
			// la app calcule un viewport real (en el iPad pedía 0×0). Un botón
			// modelado devuelve su propio rectángulo.
			if sret && uint64(m.Registros.R[0])+16 <= uint64(m.Memoria.Tamano()) {
				dir := m.Registros.R[0]
				if m.HLE.esPantallaUIScreen(receptor) {
					// UIScreen.bounds: el perfil manda (B3), no el frame
					// que la app haya publicado antes.
					m.escribirCGRectSret(dir, m.HLE.BoundsPantalla())
					m.Registros.R[0] = dir
					break
				}
				if boton, ok := m.HLE.Botones[receptor]; ok {
					m.Memoria.Escribir32(dir, math.Float32bits(boton.X))
					m.Memoria.Escribir32(dir+4, math.Float32bits(boton.Y))
					m.Memoria.Escribir32(dir+8, math.Float32bits(boton.Ancho))
					m.Memoria.Escribir32(dir+0xC, math.Float32bits(boton.Alto))
					m.Registros.R[0] = dir
					break
				}
				if vista, ok := m.HLE.Vistas[receptor]; ok && vista.Rect != [4]float32{} {
					m.Memoria.Escribir32(dir, math.Float32bits(vista.Rect[0]))
					m.Memoria.Escribir32(dir+4, math.Float32bits(vista.Rect[1]))
					m.Memoria.Escribir32(dir+8, math.Float32bits(vista.Rect[2]))
					m.Memoria.Escribir32(dir+0xC, math.Float32bits(vista.Rect[3]))
					m.Registros.R[0] = dir
					break
				}
				ancho, alto := m.HLE.FrameAncho, m.HLE.FrameAlto
				if ancho == 0 || alto == 0 {
					ancho, alto = uint32(m.HLE.Ancho), uint32(m.HLE.Alto)
				}
				m.Memoria.Escribir32(dir, 0)
				m.Memoria.Escribir32(dir+4, 0)
				m.Memoria.Escribir32(dir+8, ancho)
				m.Memoria.Escribir32(dir+0xC, alto)
				m.Registros.R[0] = dir
			}
		case "setFrame:", "setBounds:", "initWithFrame:":
			// CGRect via AAPCS: self=r0, _cmd=r1, origin=(r2,r3),
			// size=(sp,sp+4). La app lee width/height en obj+0x2C/+0x30
			// para sio2WindowUpdateViewport.
			anchoBits := m.Memoria.Leer32(m.Registros.R[13])
			altoBits := m.Memoria.Leer32(m.Registros.R[13] + 4)
			ancho := math.Float32frombits(anchoBits)
			alto := math.Float32frombits(altoBits)
			if clase == "UIButton" {
				if _, ok := m.HLE.Botones[receptor]; !ok {
					m.HLE.Botones[receptor] = &BotonUI{}
				}
			}
			if os.Getenv("IOS_DUMP_FRAME") != "" {
				fmt.Fprintf(os.Stderr, "FRAME paso=%d sel=%s lr=0x%X receptor=0x%X clase=%q rect=(%v,%v %vx%v)\n",
					m.Pasos, selector, m.Registros.R[14], receptor, clase,
					math.Float32frombits(m.Registros.R[2]), math.Float32frombits(m.Registros.R[3]),
					ancho, alto)
			}
			if boton, ok := m.HLE.Botones[receptor]; ok {
				// Rectángulo por instancia, en floats (el volcado del menú lee
				// +0x24..+0x30 como float). Sólo se acepta un rect sano: los
				// setFrame: con tamaño no finito vienen de un hueco de pila
				// sin modelar y no deben pisar el último rect válido.
				x := math.Float32frombits(m.Registros.R[2])
				y := math.Float32frombits(m.Registros.R[3])
				if finito32(x) && finito32(y) && ancho > 0 && ancho < 4096 && alto > 0 && alto < 4096 {
					boton.X, boton.Y = x, y
					boton.Ancho, boton.Alto = ancho, alto
					m.HLE.obtenerVista(receptor, clase).Rect = [4]float32{x, y, ancho, alto}
					m.Memoria.Escribir32(receptor+0x24, m.Registros.R[2])
					m.Memoria.Escribir32(receptor+0x28, m.Registros.R[3])
					m.Memoria.Escribir32(receptor+0x2C, math.Float32bits(ancho))
					m.Memoria.Escribir32(receptor+0x30, math.Float32bits(alto))
				}
			} else if ancho > 0 && ancho < 4096 && alto > 0 && alto < 4096 {
				// Rectángulo por vista (UIWindow/UILabel/UIView propias):
				// observable en Vistas y en el getter `frame`/`bounds`.
				x := math.Float32frombits(m.Registros.R[2])
				y := math.Float32frombits(m.Registros.R[3])
				if finito32(x) && finito32(y) {
					m.HLE.obtenerVista(receptor, clase).Rect = [4]float32{x, y, ancho, alto}
				}
				m.HLE.FrameAncho, m.HLE.FrameAlto = uint32(ancho), uint32(alto)
				m.Memoria.Escribir32(receptor+0x2C, uint32(ancho))
				m.Memoria.Escribir32(receptor+0x30, uint32(alto))
				// UIKit propaga el frame de la vista (EAGLView) a sus ivars;
				// la app lee width/height de esa instancia en +0x2C/+0x30 y,
				// como bounds.size, en +8/+0xC (float32).
				publicar := func(instancia uint32) {
					m.Memoria.Escribir32(instancia+0x2C, uint32(ancho))
					m.Memoria.Escribir32(instancia+0x30, uint32(alto))
					m.Memoria.Escribir32(instancia+8, math.Float32bits(ancho))
					m.Memoria.Escribir32(instancia+0xC, math.Float32bits(alto))
				}
				for instancia, clase := range m.HLE.Instancias {
					if clase == "EAGLView" {
						publicar(instancia)
					}
				}
				if m.HLE.VistaObjeto != 0 {
					publicar(m.HLE.VistaObjeto)
				}
			}
			if clase == "UIStackView" {
				// B81: el frame nuevo del stack reargumenta el reparto.
				m.repartirStackView(receptor)
			}
			m.Registros.R[0] = receptor
		case "release":
			// En el dispositivo `release` no invalida la clase del objeto:
			// con ARC/manual se mantiene vivo mientras haya referencias.
			// Borrarlo aquí dejaba al renderer sin clase y `render` caía
			// en el manejador por defecto devolviendo cero.
			m.Registros.R[0] = receptor
		case "init":
			if clase == "UIStepper" {
				// B32-condiciones: igual que en alloc (solo esta
				// clase), por si el objeto no pasó por nuestro alloc.
				m.HLE.obtenerVista(receptor, clase)
			}
			m.Registros.R[0] = receptor // init devuelve el mismo objeto
		default:
			m.Registros.R[0] = receptor
		}
		m.Diag.Evento("hle", fmt.Sprintf("objc_msgSend %s %s -> 0x%X", clase, selector, m.Registros.R[0]))
	case "_malloc", "__Znwm", "__Znam", "__Znwj", "__Znaj":
		// __Znwm/__Znam son operator new/new[] de C++: reciben el tamaño en
		// R0 y devuelven un puntero. Sin manejador devolvían el propio
		// tamaño como dirección y los constructores escribían en el código.
		m.vigilaOrigen = m.Registros.R[14]
		pedido := m.Registros.R[0]
		longitud := alinearHeap(pedido) // datos, sin contar el canario
		reserva := longitud
		if heapCanario {
			// E5: los 16 bytes del canario van AL FINAL del bloque que
			// reservarHeap entrega, no detrás de él. Con el asignador bump
			// (heap.go:47-53) dir+longitud era la dirección del siguiente
			// malloc, así que el canario de A pisaba los datos de B.
			// Longitud es el final de los datos para que BloqueDe y
			// comprobarCanarios (maquina.go:421-440) lean ahí el canario.
			reserva += 16
		}
		dir := m.reservarHeap(reserva)
		if dir == 0 {
			m.Registros.R[0] = 0
			m.Diag.Evento("hle", "malloc: sin espacio en el heap simulado")
			return nil
		}
		m.Registros.R[0] = dir
		if heapCanario {
			for k := uint32(0); k < 16; k++ {
				m.Memoria.Escribir8(dir+longitud+k, patronCanario)
			}
			// E6: registrar solo el bloque vivo; el free lo retira.
			m.registrarBloqueCanario(dir, longitud, m.Registros.R[14])
		}
		m.Diag.Evento("hle", fmt.Sprintf("%s %d -> 0x%X", simbolo, pedido, dir))
	case "_calloc", "_strcoll":
		m.vigilaOrigen = m.Registros.R[14]
		// En esta familia de IPA el stub de calloc se resolvía como
		// _strcoll (colisión en la tabla de símbolos). Sin asignación real,
		// sio2Init guardaba R0=1 como puntero global y el render leía basura.
		// calloc(n, size) debe devolver memoria puesta a cero. Sin este
		// manejador R0 conservaba un valor basura y los constructores C++
		// escribían fuera de la memoria simulada.
		total := uint64(m.Registros.R[0]) * uint64(m.Registros.R[1])
		// Un tamaño absurdo (0xA4A4A4A4) aparece cuando templateRender
		// lee un campo aún no inicializado: devolver 0 hace que la app
		// escriba a travé s de un puntero nulo. Se acota al bloque HLE.
		if total > 1<<20 {
			// El recorte es una concesión al caso absurdo, no una regla:
			// si una petición legítima supera 1 MiB se está sirviendo un
			// bloque de 0x1000 y la app desbordaría. Se mide, no se supone.
			fmt.Fprintf(os.Stderr, "CALLOC-GRANDE paso=%d n=%d size=%d total=%d lr=0x%X\\n",
				m.Pasos, m.Registros.R[0], m.Registros.R[1], total, m.Registros.R[14])
			total = 0x1000
		}
		longitud := alinearHeap(uint32(total)) // datos, sin contar el canario
		reserva := longitud
		if heapCanario {
			reserva += 16 // canario al final del bloque reservado (E5)
		}
		dir := m.reservarHeap(reserva)
		if dir == 0 {
			m.Registros.R[0] = 0
			m.Diag.Evento("hle", "calloc: sin espacio en el heap simulado")
			return nil
		}
		for k := uint32(0); k < longitud; k++ {
			m.Memoria.Escribir8(dir+k, 0)
		}
		m.Registros.R[0] = dir
		if heapCanario {
			for k := uint32(0); k < 16; k++ {
				m.Memoria.Escribir8(dir+longitud+k, patronCanario)
			}
			// E6: registrar solo el bloque vivo; el free lo retira.
			m.registrarBloqueCanario(dir, longitud, m.Registros.R[14])
		}
		m.Diag.Evento("hle", fmt.Sprintf("calloc %d -> 0x%X", longitud, dir))
	case "_free", "__ZdlPv", "__ZdaPv":
		m.vigilaOrigen = m.Registros.R[14]
		m.liberarHeap(m.Registros.R[0])
	case "_fprintf", "_printf", "_puts", "_fputs":
		// Diagnóstico: libjpeg reporta sus errores por stderr. Sin ver el
		// texto es imposible saber por qué falla una imagen concreta.
		m.Registros.R[0] = 0
		if os.Getenv("IOS_DUMP_JPEG") != "" {
			texto := m.leerCadena(m.Registros.R[2])
			if texto == "" {
				texto = m.leerCadena(m.Registros.R[1])
			}
			fmt.Fprintf(os.Stderr, "JPGFPRINTF pc=0x%X fmt=%q arg=%q\n",
				m.Registros.R[14], m.leerCadena(m.Registros.R[1]), texto)
		}
		m.Registros.R[0] = 0
	case "_sprintf":
		if depurarGL {
			fmt.Fprintf(os.Stderr, "sprintf dst=0x%X fmt=%q lr=0x%X sp=0x%X\n",
				m.Registros.R[0], m.leerCadena(m.Registros.R[1]),
				m.Registros.R[14], m.Registros.R[13])
		}
		m.sprintfHLE()
	case "_vsprintf":
		m.vsprintfHLE()
		if m.Registros.R[14] >= 0x34700 && m.Registros.R[14] < 0x34900 {
			m.HLE.TextoActual = m.leerCadena(m.Registros.R[0])
		}
		if m.Registros.R[14] >= 0x34700 && m.Registros.R[14] < 0x34900 {
			m.HLE.TextoActual = m.leerCadena(m.Registros.R[0])
		}
	case "_fopen":
		m.fopenHLE()
	case "_fread":
		m.freadHLE()
	case "_fseek":
		m.fseekHLE()
	case "_ftell":
		m.ftellHLE()
	case "_ferror":
		m.Registros.R[0] = 0
	case "_fclose":
		if m.HLE.Archivos != nil {
			delete(m.HLE.Archivos, m.Registros.R[0])
		}
		m.Registros.R[0] = 0
	case "_memset":
		dst, valor, n := m.Registros.R[0], uint8(m.Registros.R[1]), m.Registros.R[2]
		if uint64(dst)+uint64(n) > uint64(m.Memoria.Tamano()) {
			m.Registros.R[0] = 0
			m.Diag.Evento("hle", "memset: rango inválido")
			return nil
		}
		for k := uint32(0); k < n; k++ {
			m.Memoria.Escribir8(dst+k, valor)
		}
		m.Registros.R[0] = dst
	case "_memcpy", "_memmove":
		m.copiarMemoria(m.Registros.R[0], m.Registros.R[1], m.Registros.R[2])
	case "___toupper", "_toupper":
		c := m.Registros.R[0] & 0xFF
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		m.Registros.R[0] = c
	case "___tolower", "_tolower":
		c := m.Registros.R[0] & 0xFF
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		m.Registros.R[0] = c
	case "___divsi3", "___udivsi3", "___modsi3", "___umodsi3":
		// Helpers aritméticos del compilador (libgcc/compiler-rt). Estaban
		// mapeados a un servicio genérico que no calculaba nada, así que el
		// módulo devolvía el dividendo y la división el dividendo: con eso
		// las tablas hash y los índices del motor de colisiones salían mal.
		a, b := m.Registros.R[0], m.Registros.R[1]
		if b == 0 {
			m.Registros.R[0] = 0
			return nil
		}
		switch simbolo {
		case "___divsi3":
			sa, sb := int32(a), int32(b)
			if sa == math.MinInt32 && sb == -1 {
				m.Registros.R[0] = a
			} else {
				m.Registros.R[0] = uint32(sa / sb)
			}
		case "___udivsi3":
			m.Registros.R[0] = a / b
		case "___modsi3":
			sa, sb := int32(a), int32(b)
			if sa == math.MinInt32 && sb == -1 {
				m.Registros.R[0] = 0
			} else {
				m.Registros.R[0] = uint32(sa % sb)
			}
		case "___umodsi3":
			m.Registros.R[0] = a % b
		}
	case "_memcmp":
		a, b, n := m.Registros.R[0], m.Registros.R[1], m.Registros.R[2]
		resultado := uint32(0)
		if uint64(a)+uint64(n) > uint64(m.Memoria.Tamano()) || uint64(b)+uint64(n) > uint64(m.Memoria.Tamano()) {
			resultado = 1
		} else {
			for k := uint32(0); k < n; k++ {
				va, vb := m.Memoria.Leer8(a+k), m.Memoria.Leer8(b+k)
				if va != vb {
					resultado = uint32(int32(va) - int32(vb))
					break
				}
			}
		}
		m.Registros.R[0] = resultado
	case "_memchr":
		dir, buscado, n := m.Registros.R[0], uint8(m.Registros.R[1]), m.Registros.R[2]
		encontrado := uint32(0)
		if uint64(dir)+uint64(n) <= uint64(m.Memoria.Tamano()) {
			for k := uint32(0); k < n; k++ {
				if m.Memoria.Leer8(dir+k) == buscado {
					encontrado = dir + k
					break
				}
			}
		}
		m.Registros.R[0] = encontrado
	case "_realloc":
		m.vigilaOrigen = m.Registros.R[14]
		anterior := m.Registros.R[0]
		nuevo := m.redimensionarHeap(anterior, m.Registros.R[1], m.Registros.R[14])
		m.trazaEvento("op=A dir=0x%X n=%d nuevo=0x%X lr=0x%X", anterior, m.Registros.R[1], nuevo, m.Registros.R[14])
		if nuevo == 0 && depurarRealloc {
			fmt.Fprintf(os.Stderr, "REALLOC-FALLO paso=%d anterior=0x%X n=%d fin=0x%X lr=0x%X\n",
				m.Pasos, anterior, m.Registros.R[1], m.Memoria.Tamano(), m.Registros.R[14])
		}
		m.Registros.R[0] = nuevo
	case "_strcat":
		dst, src := m.Registros.R[0], m.Registros.R[1]
		fin := dst
		for fin < m.Memoria.Tamano() && m.Memoria.Leer8(fin) != 0 {
			fin++
		}
		for k := uint32(0); src+k < m.Memoria.Tamano(); k++ {
			b := m.Memoria.Leer8(src + k)
			m.Memoria.Escribir8(fin+k, b)
			if b == 0 {
				break
			}
		}
		m.Registros.R[0] = dst
	case "___error":
		m.Registros.R[0] = m.Memoria.Tamano() - 0x80 // errno simulado
	case "_atexit":
		m.Registros.R[0] = 0
	case "_ov_info":
		if !ovInfoHLE {
			return nil
		}
		// vorbis_info sintético: la app lee canales en +4 y tasa en +8.
		dir := m.Memoria.Tamano() - 0x80
		m.Memoria.Escribir32(dir, 0)
		m.Memoria.Escribir32(dir+4, 1)
		m.Memoria.Escribir32(dir+8, 44100)
		m.Registros.R[0] = dir
	case "_pow":
		// pow(double, double) con AAPCS: base en r0/r1, exponente en r2/r3
		// y resultado en r0/r1. Sin manejador la app calcula su cámara con
		// el valor basura que dejó la llamada anterior.
		base := math.Float64frombits(uint64(m.Registros.R[0]) | uint64(m.Registros.R[1])<<32)
		expo := math.Float64frombits(uint64(m.Registros.R[2]) | uint64(m.Registros.R[3])<<32)
		res := math.Pow(base, expo)
		if depurarMarco && math.IsNaN(res) {
			fmt.Fprintf(os.Stderr, "POWNAN paso=%d base=%v expo=%v r0=0x%X r1=0x%X r2=0x%X r3=0x%X\n",
				m.Pasos, base, expo, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3])
		}
		bits := math.Float64bits(res)
		m.Registros.R[0], m.Registros.R[1] = uint32(bits), uint32(bits>>32)
	case "_atan2f":
		y := float64(math.Float32frombits(m.Registros.R[0]))
		x := float64(math.Float32frombits(m.Registros.R[1]))
		m.Registros.R[0] = math.Float32bits(float32(math.Atan2(y, x)))
	case "_acosf":
		m.Registros.R[0] = math.Float32bits(float32(math.Acos(float64(math.Float32frombits(m.Registros.R[0])))))
	case "_asinf":
		m.Registros.R[0] = math.Float32bits(float32(math.Asin(float64(math.Float32frombits(m.Registros.R[0])))))
	case "_floorf":
		m.Registros.R[0] = math.Float32bits(float32(math.Floor(float64(math.Float32frombits(m.Registros.R[0])))))
	case "_ceilf":
		m.Registros.R[0] = math.Float32bits(float32(math.Ceil(float64(math.Float32frombits(m.Registros.R[0])))))
	case "_rintf":
		m.Registros.R[0] = math.Float32bits(float32(math.RoundToEven(float64(math.Float32frombits(m.Registros.R[0])))))
	case "_fabsf":
		m.Registros.R[0] = math.Float32bits(float32(math.Abs(float64(math.Float32frombits(m.Registros.R[0])))))
	case "_sqrtf":
		m.Registros.R[0] = math.Float32bits(float32(math.Sqrt(float64(math.Float32frombits(m.Registros.R[0])))))
	case "_powf":
		base := float64(math.Float32frombits(m.Registros.R[0]))
		expo := float64(math.Float32frombits(m.Registros.R[1]))
		m.Registros.R[0] = math.Float32bits(float32(math.Pow(base, expo)))
	case "_cosf", "_sinf":
		angulo := float64(math.Float32frombits(m.Registros.R[0]))
		var resultado float64
		if simbolo == "_cosf" {
			resultado = math.Cos(angulo)
		} else {
			resultado = math.Sin(angulo)
		}
		m.Registros.R[0] = math.Float32bits(float32(resultado))
	case "_exit":
		m.terminada = true
		m.Diag.Evento("hle", "_exit: terminación limpia")
	case "_UIApplicationMain":
		m.Marcos["UIKit"] = "activo"
		delegate := m.HLE.IniciarUIKit()
		// UIKit se considera activo aunque el binario no traiga un delegate:
		// la función del framework existe y el estado se registra igual.
		m.HLE.UIActiva = true
		m.registrarMensaje("UI listo")
		m.Diag.Evento("hle", "UIApplicationMain: delegate "+delegate)
	default:
		if strings.HasPrefix(simbolo, "_OBJC_CLASS_$_") {
			nombre := strings.TrimPrefix(simbolo, "_OBJC_CLASS_$_")
			dir := m.HLE.SiguienteObj
			m.HLE.SiguienteObj += 4
			m.HLE.Clases[dir] = nombre
			m.Registros.R[0] = dir
			m.Diag.Evento("hle", fmt.Sprintf("clase Objective-C %s -> 0x%X", nombre, dir))
			return nil
		}
		if proveedor, ok := loader.ProveedorHLE(simbolo); ok {
			// Las funciones de OpenGL ES y OpenAL modifican estado real del
			// proveedor: se registra el puntero y el tamaño que reciben.
			if strings.HasPrefix(simbolo, "_gl") || strings.HasPrefix(simbolo, "_al") {
				clave := strings.TrimPrefix(simbolo, "_")
				m.HLE.GLPunteros[clave] = m.Registros.R[0]
				m.HLE.GLTamano[clave] = m.Registros.R[1]
				// gl*Pointer(size, type, stride, pointer): el puntero a los
				// datos es el cuarto argumento (R3), no el tamaño (R0).
				switch simbolo {
				case "_glVertexPointer", "_glTexCoordPointer", "_glColorPointer",
					"_glNormalPointer":
					m.HLE.GLPunteros[clave] = m.Registros.R[3]
				}
				switch simbolo {
				case "_glMatrixMode":
					m.HLE.ModoMatriz = m.Registros.R[0]
				case "_glLoadIdentity", "_glPushMatrix", "_glPopMatrix", "_glTranslatef",
					"_glRotatef", "_glScalef", "_glMultMatrixf":
					// OpenGL mantiene una pila por matriz: mezclarlas hacía
					// que un pop de model-view restaurase la proyección (o al
					// revés) y la cámara del cuadro se perdía.
					activa, pila := &m.HLE.Matriz, &m.HLE.PilaMatriz
					if m.HLE.ModoMatriz == 0x1701 {
						activa, pila = &m.HLE.Proyeccion, &m.HLE.PilaProyeccion
					}
					switch simbolo {
					case "_glLoadIdentity":
						*activa = matrizIdentidad()
					case "_glPushMatrix":
						*pila = append(*pila, *activa)
					case "_glPopMatrix":
						if n := len(*pila); n > 0 {
							*activa = (*pila)[n-1]
							*pila = (*pila)[:n-1]
						}
					case "_glTranslatef":
						if os.Getenv("IOS_DUMP_HUD") != "" && m.HLE.Proyeccion[0] != 0 &&
							math.Abs(float64(m.HLE.Proyeccion[0])) < 0.05 && hudN < 400 {
							hudN++
							fmt.Fprintf(os.Stderr, "HUDTRAN paso=%d lr=0x%X args=(%v,%v,%v)\n",
								m.Pasos, m.Registros.R[14],
								math.Float32frombits(m.Registros.R[0]),
								math.Float32frombits(m.Registros.R[1]),
								math.Float32frombits(m.Registros.R[2]))
						}
						x := math.Float32frombits(m.Registros.R[0])
						if m.Registros.R[14] == 0x849FC {
							m.HLE.TextoBaseX = x
							if os.Getenv("IOS_DUMP_HUD") != "" {
								fmt.Fprintf(os.Stderr, "HUDTXT tran base=%v paso=%d\n", x, m.Pasos)
							}
						}
						y := math.Float32frombits(m.Registros.R[1])
						z := math.Float32frombits(m.Registros.R[2])
						if m.Registros.R[14] == 0x3C7AC {
							if !finito32(x) || !finito32(y) || !finito32(z) {
								x, y, z = m.HLE.CamaraX, m.HLE.CamaraY, m.HLE.CamaraZ
							} else {
								m.HLE.CamaraX, m.HLE.CamaraY, m.HLE.CamaraZ = x, y, z
							}
						}
						if finito32(x) && finito32(y) && finito32(z) &&
							math.Abs(float64(x)) < 1e6 && math.Abs(float64(y)) < 1e6 && math.Abs(float64(z)) < 1e6 {
							*activa = matrizProducto(*activa, matrizTraslacion(x, y, z))
						}
					case "_glRotatef":
						a := math.Float32frombits(m.Registros.R[0])
						ejeX := math.Float32frombits(m.Registros.R[1])
						ejeY := math.Float32frombits(m.Registros.R[2])
						ejeZ := math.Float32frombits(m.Registros.R[3])
						if finito32(a) && finito32(ejeX) && finito32(ejeY) && finito32(ejeZ) {
							*activa = matrizProducto(*activa, matrizRotacion(a, ejeX, ejeY, ejeZ))
						}
					case "_glScalef":
						x := math.Float32frombits(m.Registros.R[0])
						if m.Registros.R[14] == 0x849FC {
							m.HLE.TextoBaseX = x
						}
						y := math.Float32frombits(m.Registros.R[1])
						z := math.Float32frombits(m.Registros.R[2])
						if x == 0 {
							x = 1
						}
						if y == 0 {
							y = 1
						}
						if z == 0 {
							z = 1
						}
						if finito32(x) && finito32(y) && finito32(z) {
							*activa = matrizProducto(*activa, matrizEscala(x, y, z))
						}
					case "_glMultMatrixf":
						dir := m.Registros.R[0]
						if uint64(dir)+64 <= uint64(m.Memoria.Tamano()) {
							var otro [16]float32
							cero, finito := true, true
							for k := uint32(0); k < 16; k++ {
								otro[k] = math.Float32frombits(m.Memoria.Leer32(dir + k*4))
								if otro[k] != 0 {
									cero = false
								}
								if !finito32(otro[k]) || math.Abs(float64(otro[k])) > 1e6 {
									finito = false
								}
							}
							if m.HLE.ModoMatriz == 0x1701 {
								// La proyección de la app trae z no finito; se
								// conservan sus escalas x/y reales y se sanea z.
								for k, v := range otro {
									if !finito32(v) || math.Abs(float64(v)) > 1e6 {
										otro[k] = 0
										if k == 10 {
											otro[k] = -1
										}
										if k == 15 {
											otro[k] = 1
										}
									}
								}
								finito = true
							}
							if depurarMatriz && matricesDegeneradas < 20 {
								filaCero := false
								for f := 0; f < 4; f++ {
									if otro[f*4] == 0 && otro[f*4+1] == 0 && otro[f*4+2] == 0 && otro[f*4+3] == 0 {
										filaCero = true
									}
								}
								if filaCero {
									matricesDegeneradas++
									fmt.Fprintf(os.Stderr, "MATRIZDEG paso=%d lr=0x%X modo=0x%X m=[%v %v %v %v | %v %v %v %v | %v %v %v %v | %v %v %v %v]\n",
										m.Pasos, m.Registros.R[14], m.HLE.ModoMatriz,
										otro[0], otro[1], otro[2], otro[3], otro[4], otro[5], otro[6], otro[7],
										otro[8], otro[9], otro[10], otro[11], otro[12], otro[13], otro[14], otro[15])
									// Matriz fuente que el llamador copia desde sp+0x40.
									sf := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
									sp := m.Registros.R[13]
									fmt.Fprintf(os.Stderr, "MATRIZDEG fuente sp+0x40=[%v %v %v %v | %v %v %v %v | %v %v %v %v | %v %v %v %v]\n",
										sf(sp+0x40), sf(sp+0x44), sf(sp+0x48), sf(sp+0x4C),
										sf(sp+0x50), sf(sp+0x54), sf(sp+0x58), sf(sp+0x5C),
										sf(sp+0x60), sf(sp+0x64), sf(sp+0x68), sf(sp+0x6C),
										sf(sp+0x70), sf(sp+0x74), sf(sp+0x78), sf(sp+0x7C))
								}
							}
							if !cero && finito {
								*activa = matrizProducto(*activa, otro)
							}
						}
					}
				case "_glOrthof":
					if os.Getenv("IOS_DUMP_ORTHO") != "" {
						fmt.Fprintf(os.Stderr, "ORTHO2 paso=%d izq=%v der=%v aba=%v arr=%v\n", m.Pasos,
							math.Float32frombits(m.Registros.R[0]), math.Float32frombits(m.Registros.R[1]),
							math.Float32frombits(m.Registros.R[2]), math.Float32frombits(m.Registros.R[3]))
					}
					// Deriva del layout real de la app: sus transforms usan
					// origen arriba-derecha (x negativa hacia la izquierda, y
					// positiva hacia abajo). Un perfil de dispositivo 320x480
					// se mapea como ortho (-320,0,0,480).
					if v := os.Getenv("IOS_ORTHO"); v != "" {
						var w, h uint32
						if _, err := fmt.Sscanf(v, "%dx%d", &w, &h); err == nil && w > 0 && h > 0 {
							m.Registros.R[0] = math.Float32bits(-float32(w))
							m.Registros.R[1] = 0
							m.Registros.R[2] = 0
							m.Registros.R[3] = math.Float32bits(float32(h))
						}
					}
					// glOrthof(left,right,bottom,top,near,far): los dos
					// últimos argumentos van en la pila (AAPCS).
					//
					// La app usa el pase 2D con origen arriba-derecha: sus
					// transforms aplican glScalef(-1,1,1) y
					// glTranslatef(-247,0,0)+(5..141,350,0) (medido). El
					// layout del HUD es de un dispositivo de 480 de alto.
					// El espejo se compensa invirtiendo el eje X de la ortho:
					// (-W/4, -5W/4, 0, 480). Así los caracteres se leen en
					// orden y no salen reflejados.
					// La build iPad pasa una ortho 2D estándar de 320x480:
					// usarla tal cual evita desplazar su geometría fuera de
					// pantalla. La build anterior (358x247) dependía del
					// espejo histórico para colocar el HUD; se conserva.
					izq := float64(math.Float32frombits(m.Registros.R[0]))
					der := float64(math.Float32frombits(m.Registros.R[1]))
					aba := float64(math.Float32frombits(m.Registros.R[2]))
					arr := float64(math.Float32frombits(m.Registros.R[3]))
					// El espejo histórico (x negativa, alto 480) sólo vale para
					// la build v1.3. La build iPad pasa su ortho real
					// (0,768,0,1024) y reescribirla desplazaba toda su UI fuera
					// de pantalla (medido: quad de bienvenida en x −920..104).
					esIPad := m.buildIPad()
					if !esIPad && (der != 320 || arr != 480) {
						ancho2D := der
						izq = -ancho2D / 4
						der = -5 * ancho2D / 4
						aba = 0
						arr = 480
					}
					if os.Getenv("IOS_ORTHO") != "" {
						if v := os.Getenv("IOS_ORTHO_ALT"); v == "" {
							arr = float64(480)
						}
					}
					if v := os.Getenv("IOS_ORTHO_W"); v != "" {
						if w, err := strconv.Atoi(v); err == nil && w > 0 {
							izq = -float64(w) / 4
							der = -5 * float64(w) / 4
						}
					}
					if v := os.Getenv("IOS_ORTHO_H"); v != "" {
						if h, err := strconv.Atoi(v); err == nil && h > 0 {
							arr = float64(h)
						}
					}
					cerca := float64(math.Float32frombits(m.Memoria.Leer32(m.Registros.R[13])))
					lejos := float64(math.Float32frombits(m.Memoria.Leer32(m.Registros.R[13] + 4)))
					if math.Abs(der-izq) < 1e-6 || arr <= aba {
						// SIO2window.loc/scl no se inicializan y la app pasa
						// 0,0,0,0. Se deja la proyección identidad: el
						// rasterizador encuadra la geometría real del VBO.
						izq, der, aba, arr, cerca, lejos = 0, 0, 0, 0, 0, 0
					}
					if math.Abs(der-izq) > 1e-6 && arr > aba && lejos > cerca {
						var p [16]float32
						p[0] = float32(2 / (der - izq))
						p[5] = float32(2 / (arr - aba))
						p[10] = float32(-2 / (lejos - cerca))
						p[12] = float32(-(der + izq) / (der - izq))
						p[13] = float32(-(arr + aba) / (arr - aba))
						p[14] = float32(-(lejos + cerca) / (lejos - cerca))
						p[15] = 1
						m.HLE.Proyeccion = p
					}
				case "_glClearColor":
					m.HLE.glClearColor(m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3])
				case "_glColor4f":
					m.HLE.glColor(m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3])
				case "_glBlendFunc":
					m.HLE.BlendSrc = m.Registros.R[0]
					m.HLE.BlendDst = m.Registros.R[1]
				case "_glClear":
					m.HLE.glClear(m.Registros.R[0])
				case "_glViewport":
					if depurarViewport && viewportsVistos < 8 {
						viewportsVistos++
						fmt.Fprintf(os.Stderr, "GLVIEWPORT paso=%d args=%d,%d,%d,%d lr=0x%X\n", m.Pasos,
							m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3],
							m.Registros.R[14])
					}
					m.HLE.glViewport(m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3])
				case "_glGetIntegerv":
					if m.Registros.R[0] == 0x0BA2 {
						dir := m.Registros.R[1]
						if uint64(dir)+16 <= uint64(m.Memoria.Tamano()) {
							for k, v := range [4]uint32{
								uint32(m.HLE.ViewportX), uint32(m.HLE.ViewportY),
								uint32(m.HLE.Ancho), uint32(m.HLE.Alto),
							} {
								m.Memoria.Escribir32(dir+uint32(k)*4, v)
							}
						}
					}
				case "_glGetFloatv":
					var matriz [16]float32
					switch m.Registros.R[0] {
					case 0x0BA6:
						matriz = m.HLE.Matriz
					case 0x0BA7:
						matriz = m.HLE.Proyeccion
					default:
						matriz = matrizIdentidad()
					}
					dir := m.Registros.R[1]
					if uint64(dir)+64 <= uint64(m.Memoria.Tamano()) {
						for k, v := range matriz {
							m.Memoria.Escribir32(dir+uint32(k)*4, math.Float32bits(v))
						}
					}
				case "_glVertexPointer":
					m.HLE.VertexStride = m.Registros.R[2]
					m.HLE.VertexSize = m.Registros.R[0]
					m.HLE.VertexPtr = m.Registros.R[3]
					// El puntero es un offset dentro del buffer enlazado en
					// este momento, no en el del draw.
					m.HLE.VertexBuffer = m.HLE.VBOActual
				case "_glGenBuffers", "_glGenTextures":
					// glGenBuffers/glGenTextures(n, ids): sin manejador la app
					// recibía siempre 0, así que todas las mallas y texturas
					// compartían el mismo hueco y se pisaban entre sí.
					n, dst := m.Registros.R[0], m.Registros.R[1]
					if n > 4096 {
						n = 4096
					}
					for k := uint32(0); k < n; k++ {
						var id uint32
						if simbolo == "_glGenBuffers" {
							m.HLE.SiguienteBuffer++
							id = m.HLE.SiguienteBuffer
						} else {
							m.HLE.SiguienteTextura++
							id = m.HLE.SiguienteTextura
						}
						if uint64(dst)+uint64(k)*4+4 <= uint64(m.Memoria.Tamano()) {
							m.Memoria.Escribir32(dst+k*4, id)
						}
					}
				case "_glBindBuffer":
					// Los buffers se guardan por id, no por target: la app
					// sube el mismo id a ARRAY_BUFFER y a ELEMENT_ARRAY_BUFFER
					// y guardar por target hacía que los índices borrasen los
					// vértices (y que las UV de otro buffer se perdieran).
					switch m.Registros.R[0] {
					case 0x8893: // GL_ELEMENT_ARRAY_BUFFER
						idElementos := m.Registros.R[1]
						if idElementos == 0 {
							// La build iPad lee el id del callback de vertex
							// group, que el emulador deja a 0; el id real
							// está en el global sio2+0x148.
							s := m.Memoria.Leer32(0x8FE8C)
							if s != 0 && uint64(s)+0x14C <= uint64(m.Memoria.Tamano()) {
								idElementos = m.Memoria.Leer32(s + 0x148)
							}
						}
						m.HLE.VBOIndice = idElementos
					default: // GL_ARRAY_BUFFER
						m.HLE.VBOActual = m.Registros.R[1]
						// Los VBO de objeto se enlazan desde sio2ObjectRender;
						// el primero fija la base del reparto (un par por
						// objeto) que permite asociar cada VBO con su objeto.
						lr := m.Registros.R[14]
						if lr >= 0x65D40 && lr <= 0x65D80 && m.HLE.PrimerBufferObjeto == 0 {
							m.HLE.PrimerBufferObjeto = m.Registros.R[1]
						}
					}
				case "_glBufferData":
					// glBufferData(target, size, data, usage): copia real desde
					// la memoria de la app, no inventa geometría.
					target := m.Registros.R[0]
					id := m.HLE.VBOActual
					if target == 0x8893 {
						id = m.HLE.VBOIndice
					}
					n, src := m.Registros.R[1], m.Registros.R[2]
					if n <= 4<<20 && uint64(src)+uint64(n) <= uint64(m.Memoria.Tamano()) {
						if m.HLE.FuenteTamanoVBO != 0 && n == m.HLE.FuenteTamanoVBO && target != 0x8893 {
							// VBO de glifos: contiene una pareja UV y una de vértices
							// por carácter. Lo necesitamos para enlazar la textura
							// de la fuente cuando el motor no ve el glBindTexture.
							m.HLE.FuenteVBO = id
						}
						datos := make([]byte, n)
						for k := uint32(0); k < n; k++ {
							datos[k] = m.Memoria.Leer8(src + k)
						}
						m.HLE.VBODatos[id] = datos
					}
				case "_glDrawArrays":
					if os.Getenv("IOS_DUMP_DRAW") != "" && m.Pasos > 16500000 && dibujosDepurados < 6 {
						dibujosDepurados++
						mv, pr := m.HLE.Matriz, m.HLE.Proyeccion
						fmt.Fprintf(os.Stderr, "DRAW paso=%d modo=0x%X primero=%d count=%d\n",
							m.Pasos, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2])
						fmt.Fprintf(os.Stderr, "  MV=[%v %v %v %v | %v %v %v %v | %v %v %v %v | %v %v %v %v]\n",
							mv[0], mv[1], mv[2], mv[3], mv[4], mv[5], mv[6], mv[7],
							mv[8], mv[9], mv[10], mv[11], mv[12], mv[13], mv[14], mv[15])
						fmt.Fprintf(os.Stderr, "  P =[%v %v %v %v | %v %v %v %v | %v %v %v %v | %v %v %v %v]\n",
							pr[0], pr[1], pr[2], pr[3], pr[4], pr[5], pr[6], pr[7],
							pr[8], pr[9], pr[10], pr[11], pr[12], pr[13], pr[14], pr[15])
					}
					m.HLE.glDrawArrays(m.Memoria, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2])
				case "_glDrawElements":
					if m.Memoria.Leer32(0x81B44) == 0x819A0 && m.Memoria.Leer32(0x82094) == 0x24 {
						m.repararIndicesIPad()
					}
					m.HLE.glDrawElements(m.Memoria, m.Registros.R[0], m.Registros.R[1],
						m.Registros.R[2], m.Registros.R[3])
				case "_glBindTexture":
					// glBindTexture(target, texture): R1 lleva el id.
					m.HLE.TexturaActiva = m.Registros.R[1]
					m.HLE.GLPunteros["glBindTexture"] = m.Registros.R[1]
					if depurarGL {
						fmt.Fprintf(os.Stderr, "BIND target=0x%X id=0x%X\n", m.Registros.R[0], m.Registros.R[1])
					}
				case "_glCheckFramebufferStatusOES":
					// GL_FRAMEBUFFER_COMPLETE_OES. El HLE gestiona el
					// framebuffer por software y siempre lo deja completo.
					// Sin este valor el IPA cree que el FBO falló y
					// -[ES1Renderer resizeFromLayer:] retorna antes de
					// inicializar sio2 (recurso, ventana y sonido).
					m.Registros.R[0] = 0x8CD5
					m.HLE.GLPunteros["glCheckFramebufferStatusOES"] = 0x8CD5
				case "_glCullFace":
					m.HLE.CullModo = m.Registros.R[0]
				case "_glFrontFace":
					m.HLE.CaraFrontal = m.Registros.R[0]
				case "_glEnable", "_glDisable":
					if m.Registros.R[0] == 0xB44 {
						m.HLE.CullActivo = simbolo == "_glEnable"
					}
					// GL_BLEND decide si el rasterizador mezcla con el destino.
					if m.Registros.R[0] == 0xBE2 {
						m.HLE.BlendActivo = simbolo == "_glEnable"
					}
					// GL_DEPTH_TEST separa el pase 3D del pase 2D del HUD.
					if m.Registros.R[0] == 0x0B71 {
						m.HLE.DepthTest = simbolo == "_glEnable"
					}
					// GL_TEXTURE_2D decide si el dibujado muestrea textura.
					if m.Registros.R[0] == 0xDE1 {
						m.HLE.UsaTextura = simbolo == "_glEnable"
					}
					if depurarGL && m.Registros.R[0] == 0xDE1 {
						fmt.Fprintf(os.Stderr, "TEXTURACAP %s activa=%v id=0x%X\n",
							simbolo, m.HLE.UsaTextura, m.HLE.TexturaActiva)
					}
				case "_glTexCoordPointer":
					m.HLE.TexCoordSize = m.Registros.R[0]
					m.HLE.TexCoordTipo = m.Registros.R[1]
					m.HLE.TexCoordStride = m.Registros.R[2]
					m.HLE.TexCoordPtr = m.Registros.R[3]
					m.HLE.TexCoordBuffer = m.HLE.VBOActual
				case "_glTexParameteri", "_glTexParameterf":
					// glTexParameteri(target, pname, param): el muestreo usa el
					// filtro que pide la app. En la variante f el valor viaja
					// como float en s0.
					valor := m.Registros.R[2]
					if simbolo == "_glTexParameterf" {
						// La variante f pasa el parámetro como float en s0.
						valor = m.CPU.VF[0]
					}
					switch m.Registros.R[1] {
					case 0x2801: // GL_TEXTURE_MIN_FILTER
						m.HLE.FiltroMin = valor
					case 0x2800: // GL_TEXTURE_MAG_FILTER
						m.HLE.FiltroMag = valor
					}
					if depurarGL {
						fmt.Fprintf(os.Stderr, "TEXPARAM %s pname=0x%X valor=0x%X\n",
							simbolo, m.Registros.R[1], valor)
					}
				case "_glTexImage2D":
					if os.Getenv("IOS_DUMP_TEX") != "" && true {
						spx := m.Registros.R[13]
						pix := m.Memoria.Leer32(spx + 16)
						fmt.Fprintf(os.Stderr, "TEXIMG paso=%d lr=0x%X id=%d w=%d h=%d pix=0x%X bytes=%02X%02X%02X%02X\n",
							m.Pasos, m.Registros.R[14], m.HLE.TexturaActiva,
							m.Registros.R[3], m.Memoria.Leer32(spx), pix,
							m.Memoria.Leer8(pix), m.Memoria.Leer8(pix+1),
							m.Memoria.Leer8(pix+2), m.Memoria.Leer8(pix+3))
					}
					// glTexImage2D(target, level, internalformat, width, height,
					// border, format, type, pixels): de width en adelante viaja
					// en la pila y los píxeles son el noveno argumento.
					sp := m.Registros.R[13]
					alto := m.Memoria.Leer32(sp)
					formato := m.Memoria.Leer32(sp + 8)
					pixeles := m.Memoria.Leer32(sp + 16)
					// La app reserva el buffer de la textura pero no siempre
					// ejecuta su decodificador de TGA: el atlas de la fuente
					// llega a cero. Si el buffer está vacío, se completa desde
					// el recurso real del bundle (cabecera TGA de 44 bytes).
					anchoTex := m.Registros.R[3]
					// El atlas default16x16 se sube antes de construir la
					// fuente, así que su buffer llega a cero. Se rellena con
					// los píxeles BGRA reales del TGA del bundle.
					if anchoTex == 256 && alto == 256 {
						if dst := m.Memoria.Rango(pixeles, 256*256*4); dst != nil {
							vacio := true
							for _, b := range dst {
								if b != 0 {
									vacio = false
									break
								}
							}
							if vacio {
								for ruta, datos := range m.Recursos {
									if !strings.HasSuffix(strings.ToLower(ruta), "default16x16.tga") || len(datos) < 18 {
										continue
									}
									cab := 18 + int(datos[0])
									w := int(binary.LittleEndian.Uint16(datos[12:14]))
									h := int(binary.LittleEndian.Uint16(datos[14:16]))
									if w == 256 && h == 256 && cab+256*256*4 <= len(datos) {
										copy(dst, datos[cab:cab+256*256*4])
										m.Diag.Evento("hle", "atlas de fuente subido desde default16x16.tga")
									}
									break
								}
							}
						}
					}
					if pixeles != 0 && anchoTex != 0 && alto != 0 {
						n := anchoTex * alto * 4
						if src := m.Memoria.Rango(pixeles, n); src != nil {
							vacio := true
							for _, b := range src {
								if b != 0 {
									vacio = false
									break
								}
							}
							if vacio {
								for ruta, datos := range m.Recursos {
									if !strings.HasSuffix(strings.ToLower(ruta), ".tga") || len(datos) < 18 {
										continue
									}
									// TGA sin compresión: 18 bytes de cabecera más
									// el ID (byte 0). El ancho/alto van en 12..15.
									cabecera := 18 + int(datos[0])
									tw := int(binary.LittleEndian.Uint16(datos[12:14]))
									th := int(binary.LittleEndian.Uint16(datos[14:16]))
									if tw != int(anchoTex) || th != int(alto) || cabecera+int(n) > len(datos) {
										continue
									}
									copy(src, datos[cabecera:cabecera+int(n)])
									m.Diag.Evento("hle", "TGA decodificado desde bundle: "+ruta)
									break
								}
							}
						}
					}
					if m.HLE.FuenteTextura == 0 && m.Registros.R[3] == 256 && alto == 256 {
						// Primera textura 256×256: el atlas default16x16.
						m.HLE.FuenteTextura = m.HLE.TexturaActiva
					}
					m.HLE.guardarTextura(m.Registros.R[3], alto, formato, pixeles, m.Memoria)
				case "_glTexSubImage2D":
					if os.Getenv("IOS_DUMP_TEX") != "" {
						spx := m.Registros.R[13]
						fmt.Fprintf(os.Stderr, "TEXSUB paso=%d lr=0x%X w=%d h=%d pix=0x%Xprimera=%02X%02X%02X%02X\n",
							m.Pasos, m.Registros.R[14], m.Memoria.Leer32(spx), m.Memoria.Leer32(spx+4),
							m.Memoria.Leer32(spx+16),
							m.Memoria.Leer8(m.Memoria.Leer32(spx+16)),
							m.Memoria.Leer8(m.Memoria.Leer32(spx+16)+1),
							m.Memoria.Leer8(m.Memoria.Leer32(spx+16)+2),
							m.Memoria.Leer8(m.Memoria.Leer32(spx+16)+3))
					}
					// glTexSubImage2D(target, level, xoffset, yoffset, width,
					// height, format, type, pixels). El juego sube así las
					// texturas de nivel (sio2ImageGenId), no con glTexImage2D.
					sp := m.Registros.R[13]
					ancho := m.Memoria.Leer32(sp)
					alto := m.Memoria.Leer32(sp + 4)
					formato := m.Memoria.Leer32(sp + 8)
					pixeles := m.Memoria.Leer32(sp + 16)
					m.HLE.guardarTextura(ancho, alto, formato, pixeles, m.Memoria)
				}
			}
			// El proveedor es función pura del símbolo: se memoriza el
			// mensaje en vez de formatearlo en cada llamada HLE.
			texto, ok := m.cacheProveedor[simbolo]
			if !ok {
				texto = fmt.Sprintf("%s -> proveedor %s (estado registrado)", simbolo, proveedor.Proveedor)
				if m.cacheProveedor == nil {
					m.cacheProveedor = map[string]string{}
				}
				m.cacheProveedor[simbolo] = texto
			}
			m.Diag.Evento("hle", texto)
			return nil
		}
		return fmt.Errorf("símbolo HLE sin manejador: %s", simbolo)
	}
	return nil
}

// iniciarEvento salta a un IMP real preservando el marco de la app. El evento
// usa su propia pila y, al terminar (SvcEventoFin), se restauran los 16
// registros, PC, LR y SP para continuar exactamente donde se interrumpió.
func (m *Maquina) iniciarEvento(imp uint32, r0, r1, r2 uint32, preserva bool) bool {
	return m.iniciarEvento4(imp, r0, r1, r2, 0, preserva)
}

// pasosDeIntervalo convierte segundos del reloj del juego a pasos del
// intérprete con la escala vigente (pasosPorMs).
func pasosDeIntervalo(segundos float64) uint64 {
	if segundos <= 0 {
		return 1
	}
	pasos := uint64(segundos * 1000 * float64(pasosPorMs))
	if pasos == 0 {
		return 1
	}
	return pasos
}

// DespacharTemporizadoresApp entrega el siguiente NSTimer vencido como evento
// sobre su target, igual que el run loop de UIKit. Sólo se llama en el punto
// de espera del bucle (DespacharEventoUI), nunca a mitad de marco.
func (m *Maquina) DespacharTemporizadoresApp() bool {
	if !temporizadoresApp || !m.HLE.UIActiva {
		return false
	}
	// Sólo la build iPad: en la v1.3 el retorno del run loop no es
	// re-entrante y un evento de temporizador inyectado ahí deja la pila de
	// la app inconsistente (medido: salta a PC=0 a 781.202 pasos; con
	// IOS_TIMERES=0 corre hasta el final). Es una limitación abierta, no
	// una excusa: la vía siguiente es corregir el protocolo de continuación
	// del run loop v1.3.
	if !m.buildIPad() {
		return false
	}
	// Nunca se anida un temporizador dentro de otro evento: el callback debe
	// correr sobre un marco completo (una anidación sobre el retorno de un
	// evento deja la pila del app inconsistente y salta a PC=0).
	if m.EventoActivo {
		return false
	}
	for k := 0; k < len(m.HLE.Temporizadores); k++ {
		t := m.HLE.Temporizadores[k]
		if m.Pasos < t.Siguiente {
			continue
		}
		if t.Repeticion {
			m.HLE.Temporizadores[k].Siguiente = m.Pasos + pasosDeIntervalo(t.Intervalo)
		} else {
			m.HLE.Temporizadores = append(m.HLE.Temporizadores[:k], m.HLE.Temporizadores[k+1:]...)
			k--
		}
		clase := m.HLE.Clases[t.Objeto]
		if clase == "" {
			clase = m.HLE.Instancias[t.Objeto]
		}
		imp := m.HLE.Metodos[clase][t.Selector]
		if imp == 0 {
			continue
		}
		m.terminada = false
		if m.iniciarEvento(imp, t.Objeto, m.direccionCadena(t.Selector), 0, true) {
			m.HLE.EventosBucle++
			if os.Getenv("IOS_TIMER_TRACE") != "" {
				fmt.Fprintf(os.Stderr, "TIMER-EVENTO paso=%d sel=%s imp=0x%X target=0x%X clase=%s pc=0x%X lr=0x%X sp=0x%X\n",
					m.Pasos, t.Selector, imp, t.Objeto, clase, m.Registros.R[15], m.Registros.R[14], m.Registros.R[13])
			}
			m.Diag.Evento("hle", fmt.Sprintf("temporizador %s -> IMP 0x%X (target 0x%X)",
				t.Selector, imp, t.Objeto))
			return true
		}
	}
	return false
}

// iniciarEvento4 es la variante con cuarto argumento, necesaria por
// `-accelerometer:didAccelerate:`: UIAcceleration viaja en R3.
func (m *Maquina) iniciarEvento4(imp uint32, r0, r1, r2, r3 uint32, preserva bool) bool {
	if imp == 0 {
		return false
	}
	if depurarMarco && m.Pasos >= 21495700 && m.Pasos <= 21496000 {
		fmt.Fprintf(os.Stderr, "ENTRADA paso=%d imp=0x%X pc=0x%X r0=0x%X r1=0x%X r2=0x%X r3=0x%X r4=0x%X r5=0x%X lr=0x%X sp=0x%X pila=0x%X anidado=%v\n",
			m.Pasos, imp, m.Registros.R[15], r0, r1, r2, r3, m.Registros.R[4], m.Registros.R[5],
			m.Registros.R[14], m.Registros.R[13], m.pilaEvento, m.EventoActivo)
	}
	if eventosConAmbitos {
		// Un solo nivel de anidamiento: como la pila contiene también los
		// ámbitos base, el límite es 2 (base + acelerómetro).
		if m.EventoActivo && ((!acelAnidado && !touchAnidado) || len(m.pilaMarcos) > 1) {
			return false
		}
		var vivos [16]uint32
		copy(vivos[:], m.Registros.R[:])
		m.pilaMarcos = append(m.pilaMarcos, marcoEvento{
			imp: imp, pc: m.Registros.R[15], lr: m.Registros.R[14], sp: m.Registros.R[13],
			reg: vivos, vf: m.CPU.VF, cpsr: m.Registros.CPSR,
			thumb: m.CPU.Thumb, preserva: preserva,
		})
		if depurarMarco {
			fmt.Fprintf(os.Stderr, "PUSH-AMBITO paso=%d imp=0x%X r4=0x%X prof=%d\n", m.Pasos, imp, m.Registros.R[4], len(m.pilaMarcos))
		}
		m.EventoPreserva = preserva
		m.EventoActivo = true
		saltoPila := uint32(0x4000)
		if eventoPilaGrande {
			saltoPila = 0x20000
		}
		m.Registros.R[13] = m.pilaEvento - uint32(len(m.pilaMarcos))*saltoPila
		m.Registros.R[14] = m.eventoRetorno
		m.Registros.R[0] = r0
		m.Registros.R[1] = r1
		m.Registros.R[2] = r2
		m.Registros.R[3] = r3
		m.CPU.Thumb = imp&1 != 0
		m.Registros.R[15] = imp
		return true
	}
	anidado := false
	if m.EventoActivo {
		// Sólo se permite un nivel de anidamiento (la muestra del
		// acelerómetro interrumpe al bucle de juego, nunca al revés).
		if (!acelAnidado && !touchAnidado) || len(m.pilaMarcos) > 0 {
			return false
		}
		var vivos [16]uint32
		copy(vivos[:], m.Registros.R[:])
		m.pilaMarcos = append(m.pilaMarcos, marcoEvento{
			pc: m.Registros.R[15], lr: m.Registros.R[14], sp: m.Registros.R[13],
			reg: vivos, vf: m.CPU.VF, cpsr: m.Registros.CPSR,
			thumb: m.CPU.Thumb, preserva: m.EventoPreserva,
		})
		if depurarMarco {
			fmt.Fprintf(os.Stderr, "PUSH paso=%d pc=0x%X r4=0x%X prof=%d\n", m.Pasos, m.Registros.R[15], m.Registros.R[4], len(m.pilaMarcos))
		}
		anidado = true
	}
	// Un evento anidado NO debe sobrescribir `continuacion`: ese marco
	// pertenece al evento exterior y es el que se usará cuando termine.
	// Hacerlo restauraba registros del evento equivocado (r4=0 en vez del
	// resource, y un 0xBF23D70A como nombre en sio2StringCmp).
	if !anidado {
		if depurarMarco {
			fmt.Fprintf(os.Stderr, "BASE paso=%d pc=0x%X r4=0x%X lr=0x%X\n", m.Pasos, m.Registros.R[15], m.Registros.R[4], m.Registros.R[14])
		}
		m.continuacion.pc = m.Registros.R[15]
		m.continuacion.lr = m.Registros.R[14]
		m.continuacion.sp = m.Registros.R[13]
		m.continuacion.thumb = m.CPU.Thumb
		m.continuacion.cpsr = m.Registros.CPSR
		m.continuacion.vf = m.CPU.VF
		copy(m.continuacion.reg[:], m.Registros.R[:])
	}
	m.EventoPreserva = preserva
	m.EventoActivo = true
	m.eventoImpActual = imp
	saltoPila := uint32(0x4000)
	if eventoPilaGrande {
		saltoPila = 0x20000
	}
	m.Registros.R[13] = m.pilaEvento - uint32(len(m.pilaMarcos))*saltoPila
	m.Registros.R[14] = m.eventoRetorno
	m.Registros.R[0] = r0
	m.Registros.R[1] = r1
	m.Registros.R[2] = r2
	m.Registros.R[3] = r3
	m.CPU.Thumb = imp&1 != 0
	m.Registros.R[15] = imp
	return true
}

// DispararAccion envía un selector propio del delegate por el ciclo UIKit
// normal (sin anidamiento), con el delegate real como receptor.
func (m *Maquina) DispararAccion(selector string) error {
	if !m.HLE.UIActiva {
		return nil
	}
	if m.EventoActivo && !acelAnidado && !touchAnidado {
		return fmt.Errorf("evento en curso: %q no despachado", selector)
	}
	imp := m.HLE.Metodos[m.HLE.Delegate][selector]
	if imp == 0 {
		return fmt.Errorf("selector %q no existe en %s", selector, m.HLE.Delegate)
	}
	if !m.iniciarEvento(imp, m.HLE.Delegado, m.direccionCadena(selector), 0, false) {
		return fmt.Errorf("no se pudo despachar %q", selector)
	}
	return nil
}

// DispararAlerta entrega el clic del botón indice de la UIAlertView modelada a
// su delegado, como hace UIKit con alertView:clickedButtonAtIndex:.
func (m *Maquina) DispararAlerta(indice uint32) error {
	alerta := m.HLE.Alerta
	if alerta == nil || !alerta.Visible {
		return fmt.Errorf("sin alerta visible")
	}
	if m.EventoActivo && !acelAnidado && !touchAnidado {
		return fmt.Errorf("evento en curso: clic de alerta no despachado")
	}
	clase := m.HLE.Instancias[alerta.Delegado]
	if clase == "" {
		clase = m.HLE.Clases[alerta.Delegado]
	}
	selector := "alertView:clickedButtonAtIndex:"
	imp := m.HLE.Metodos[clase][selector]
	if imp == 0 {
		return fmt.Errorf("el delegado %s no implementa %s", clase, selector)
	}
	if !m.iniciarEvento4(imp, alerta.Delegado, m.direccionCadena(selector),
		alerta.Objeto, indice, true) {
		return fmt.Errorf("no se pudo despachar el clic de alerta")
	}
	return nil
}

// PedirClicAlerta deja pendiente el clic del botón indice; se entrega en el
// siguiente hueco del run loop, igual que los temporizadores.
func (m *Maquina) PedirClicAlerta(indice uint32) {
	m.alertaClicPend = true
	m.alertaClicIndice = indice
}

// PedirAccion deja pendiente un selector del delegate; se despacha en el
// siguiente hueco del run loop en vez de fallar si el bucle está ocupado.
func (m *Maquina) PedirAccion(selector string) {
	m.accionPend = selector
}

// objetoAcelerometro devuelve el singleton sintético del UIAccelerometer
// (el mismo objeto que viaja en R2 en cada muestra) y lo registra con su
// clase para que los mensajes posteriores se reconozcan por clase.
func (m *Maquina) objetoAcelerometro() uint32 {
	if m.Memoria.Tamano() <= 0x400 {
		return 0
	}
	dir := m.Memoria.Tamano() - 0x400
	if m.HLE.Instancias[dir] == "" {
		m.HLE.Instancias[dir] = "UIAccelerometer"
	}
	return dir
}

// nombreClaseDe resuelve la clase de un objeto o dirección de clase.
func (m *Maquina) nombreClaseDe(dir uint32) string {
	if nombre := m.HLE.Instancias[dir]; nombre != "" {
		return nombre
	}
	return m.HLE.Clases[dir]
}

// destinoAcelerometro elige el receptor y el IMP de una muestra: el objeto
// registrado con setDelegate: sobre el UIAccelerometer (con el IMP de su
// propia clase) si lo hay y su clase implementa el selector; en cualquier
// otro caso, el app delegate histórico.
func (m *Maquina) destinoAcelerometro(selector string) (uint32, uint32) {
	if m.HLE.DelegadoAcel != 0 {
		clase := m.HLE.ClaseAcel
		if clase == "" {
			clase = m.nombreClaseDe(m.HLE.DelegadoAcel)
		}
		if imp := m.HLE.Metodos[clase][selector]; imp != 0 {
			return m.HLE.DelegadoAcel, imp
		}
	}
	return m.HLE.Delegado, m.HLE.Metodos[m.HLE.Delegate][selector]
}

// impDeBloque Completion (B23): IMP de un bloque ObjC en ARM32. El
// Block_literal_1 de 32 bits es {isa, flags, reserved, invoke, ...}:
// el puntero `invoke` vive en +12. Otros layouts (64 bits, bloques
// copiados con descriptor distinto) no se modelan: sin invoke en +12
// se trata como «sin IMP». nil o fuera de memoria = 0.
func (m *Maquina) impDeBloqueCompletion(bloque uint32) uint32 {
	if bloque == 0 || uint64(bloque)+16 > uint64(m.Memoria.Tamano()) {
		return 0
	}
	return m.Memoria.Leer32(bloque + 12)
}

// encolarCompletion (B23) deja un bloque completion pendiente de hueco
// del run loop si tiene IMP; sin bloque o sin IMP no encola nada (Diag
// visible, sin crash y sin silencio), igual que un delegate sin IMP en
// los controles de B15-B22: el cambio de estado ya aplicado no depende
// del completion.
func (m *Maquina) encolarCompletion(bloque uint32) {
	if bloque == 0 {
		m.Diag.Evento("hle", "completion ausente (nil): no encolado")
		return
	}
	if m.impDeBloqueCompletion(bloque) == 0 {
		m.Diag.Evento("hle", fmt.Sprintf("completion 0x%X sin IMP (invoke@+12=0): no despachado", bloque))
		return
	}
	m.completionsPend = append(m.completionsPend, bloque)
	m.Diag.Evento("hle", fmt.Sprintf("completion 0x%X encolado (pendientes=%d)", bloque, len(m.completionsPend)))
}

// despacharCompletionPend entrega el primer bloque completion vivo con
// IMP, en orden, como un evento más del run loop (patrón accionPend).
// Devuelve false si la cola queda vacía. Sólo se llama en Despachar-
// EventoUI en el punto de espera (PC en el stub sintético), nunca a
// mitad del _objc_msgSend que lo originó.
func (m *Maquina) despacharCompletionPend() bool {
	for len(m.completionsPend) > 0 {
		bloque := m.completionsPend[0]
		m.completionsPend = m.completionsPend[1:]
		imp := m.impDeBloqueCompletion(bloque)
		if imp == 0 {
			m.Diag.Evento("hle", fmt.Sprintf("completion 0x%X ya sin IMP al entregar: descartado", bloque))
			continue
		}
		if m.iniciarEvento(imp, bloque, 0, 0, false) {
			m.HLE.EventosBucle++
			m.Diag.Evento("hle", fmt.Sprintf("completion 0x%X -> IMP 0x%X", bloque, imp))
			return true
		}
		m.Diag.Evento("hle", fmt.Sprintf("completion 0x%X: no se pudo iniciar el evento (IMP 0x%X)", bloque, imp))
		return false
	}
	return false
}

// iniciarEventoAcelerometro entrega el callback del acelerómetro si la app
// registró el delegado. Devuelve false si no hay nada que entregar.
func (m *Maquina) iniciarEventoAcelerometro() bool {
	if !m.HLE.UIActiva || m.HLE.Temporizador == "" {
		return false
	}
	selector := "accelerometer:didAccelerate:"
	destino, imp := m.destinoAcelerometro(selector)
	if imp == 0 {
		return false
	}
	acel := m.Memoria.Tamano() - 0x300
	for k, v := range []float64{float64(m.AcelX), float64(m.AcelY), float64(m.AcelZ)} {
		bits := math.Float64bits(v)
		m.Memoria.Escribir32(acel+uint32(k)*8, uint32(bits))
		m.Memoria.Escribir32(acel+uint32(k)*8+4, uint32(bits>>32))
	}
	acelerometro := m.objetoAcelerometro()
	if depurarAcelEv {
		fmt.Fprintf(os.Stderr, "ACELEVENT paso=%d imp=0x%X delegado=0x%X acel=0x%X x=%v y=%v z=%v\n",
			m.Pasos, imp, destino, acel, m.AcelX, m.AcelY, m.AcelZ)
	}
	if !m.iniciarEvento4(imp, destino, m.direccionCadena(selector),
		acelerometro, acel, true) {
		return false
	}
	m.HLE.EventosBucle++
	m.HLE.EventosAcel++
	m.Diag.Evento("hle", fmt.Sprintf("acelerómetro %s -> IMP 0x%X", selector, imp))
	return true
}

// DespacharEventoTemporizador entrega el callback de acelerómetro programado
// por la app cuando el temporizador HLE está activo.
func (m *Maquina) DespacharEventoTemporizador() bool {
	if !m.HLE.UIActiva || m.HLE.Temporizador == "" {
		return false
	}
	selector := "accelerometer:didAccelerate:"
	destino, imp := m.destinoAcelerometro(selector)
	if imp == 0 {
		return false
	}
	// UIAcceleration guarda tres double (WWDC 2011): cada componente ocupa
	// dos palabras y se devuelve en R0/R1. Antes se guardaban float32 y R1
	// quedaba con basura, por lo que el filtro VFP de la app daba cero.
	acel := m.Memoria.Tamano() - 0x300
	for k, v := range []float64{float64(m.AcelX), float64(m.AcelY), float64(m.AcelZ)} {
		bits := math.Float64bits(v)
		m.Memoria.Escribir32(acel+uint32(k)*8, uint32(bits))
		m.Memoria.Escribir32(acel+uint32(k)*8+4, uint32(bits>>32))
	}
	// El IMP de -accelerometer:didAccelerate: toma el objeto acelerómetro en
	// R2 y el UIAcceleration en R3 (ver desensamblado de 0x5C20).
	acelerometro := m.objetoAcelerometro()
	if depurarAcelEv {
		fmt.Fprintf(os.Stderr, "ACELEVENT2 paso=%d imp=0x%X delegado=0x%X acel=0x%X x=%v y=%v z=%v\n",
			m.Pasos, imp, destino, acel, m.AcelX, m.AcelY, m.AcelZ)
	}
	if !m.iniciarEvento4(imp, destino, m.direccionCadena(selector),
		acelerometro, acel, true) {
		return false
	}
	if rastreoEvento > 0 {
		rastreoEventoRestante = rastreoEvento
		fmt.Printf("EVARM paso=%d imp=0x%X pc=0x%X thumb=%v contPc=0x%X contLr=0x%X contSp=0x%X\n",
			m.Pasos, imp, m.Registros.R[15], m.CPU.Thumb,
			m.continuacion.pc, m.continuacion.lr, m.continuacion.sp)
	}
	m.HLE.EventosBucle++
	m.HLE.EventosAcel++
	m.HLE.eventoAcel = true
	if depurarGL {
		fmt.Fprintf(os.Stderr, "evento temporizador inicio: IMP 0x%X PC 0x%X SP 0x%X\n",
			imp, m.continuacion.pc, m.Registros.R[13])
	}
	m.Diag.Evento("hle", fmt.Sprintf("temporizador %s -> %s IMP 0x%X",
		m.HLE.Temporizador, selector, imp))
	return true
}

// EnviarToque entrega un toque con coordenadas del framebuffer a la vista
// OpenGL real, usando el mismo camino que el toque inicial de la app.
func (m *Maquina) EnviarToque(x, y float32) error {
	return m.enviarToqueSelector("touchesEnded:withEvent:", x, y)
}

// EnviarToqueInicio entrega touchesBegan: primer evento de un toque sostenido.
func (m *Maquina) EnviarToqueInicio(x, y float32) error {
	return m.enviarToqueSelector("touchesBegan:withEvent:", x, y)
}

// EnviarToqueMovimiento entrega touchesMoved, el evento que la app usa para
// actualizar el thumb pad virtual (los globales _thumb_pad_x/_thumb_pad_y).
func (m *Maquina) EnviarToqueMovimiento(x, y float32) error {
	return m.enviarToqueSelector("touchesMoved:withEvent:", x, y)
}

// pinchDedoEstado (B58): posición y apoyo de un dedo del pinch.
type pinchDedoEstado struct {
	x, y  float32
	abajo bool
}

// reiniciarPinch (B58; B60 comparte dedos con rotation) libera
// ambos dedos, la distancia inicial y el ángulo inicial.
func (m *Maquina) reiniciarPinch() {
	m.pinchDedos = [2]pinchDedoEstado{}
	m.pinchDistIni = 0
	m.rotAngIni = 0
}

// EnviarToquePinch (B58; B60 añade la ruta rotation por el mismo
// slot de dos dedos) es la ÚNICA extensión de dos toques, y solo
// para las rutas de recognizers pinch/rotation (alcance acotado
// declarado): el
// dispatcher compartido sigue siendo de un solo puntero para
// pan/tap/long-press/swipe/scroll y controles (firmas intactas).
// indice 0 es el primer dedo: su "began" entra por la captura
// normal de enviarToqueSelector (promoción V5, robo de slot y
// captura silenciosa del pinch incluidos); moved/ended de cualquier
// dedo y el began del segundo dedo (indice 1) pasan por toquePinch.
// Fuera de un pinch en tracking, los eventos de esta API se ignoran
// (sin caer al dispatcher de un toque), salvo el began del dedo 0,
// que delega en el camino normal. fase: "began"/"moved"/"ended".
func (m *Maquina) EnviarToquePinch(indice int, fase string, x, y float32) error {
	if indice < 0 || indice > 1 {
		return fmt.Errorf("EnviarToquePinch: índice %d fuera de [0,1]", indice)
	}
	switch fase {
	case "began":
		if indice == 0 {
			return m.enviarToqueSelector("touchesBegan:withEvent:", x, y)
		}
		if !m.panRecogActivo {
			return nil
		}
		recog := m.panRecogDe(m.panRecogObj)
		if recog.EsRotation {
			return m.toqueRotacion(m.panRecogObj, 1, "touchesBegan:withEvent:", x, y)
		}
		if !recog.EsPinch {
			return nil
		}
		return m.toquePinch(m.panRecogObj, 1, "touchesBegan:withEvent:", x, y)
	case "moved", "ended":
		if !m.panRecogActivo {
			return nil
		}
		recog := m.panRecogDe(m.panRecogObj)
		sel := "touchesMoved:withEvent:"
		if fase == "ended" {
			sel = "touchesEnded:withEvent:"
		}
		if recog.EsRotation {
			return m.toqueRotacion(m.panRecogObj, indice, sel, x, y)
		}
		if !recog.EsPinch {
			return nil
		}
		return m.toquePinch(m.panRecogObj, indice, sel, x, y)
	default:
		return fmt.Errorf("EnviarToquePinch: fase %q no soportada (began/moved/ended)", fase)
	}
}

// pinchDedoEnVistaAdjunta (B58/B60) exige el punto dentro del rect
// efectivo de la vista adjunta y alcanzable (espejo del candidato).
func (m *Maquina) pinchDedoEnVistaAdjunta(recog *PanRecogUI, x, y float32) bool {
	vistaObj := recog.Vista
	vista, ok := m.HLE.Vistas[vistaObj]
	if !ok {
		return false
	}
	dx, dy, _ := m.transformadaScrollHit(vistaObj)
	effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
	if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
		return false
	}
	return m.botonAlcanzable(vistaObj, x, y)
}

// toquePinch (B58) aplica un evento de dedo sobre el pinch en
// tracking: began del segundo dedo fija la distancia inicial y
// despacha began una vez (scale=1); cada moved despacha changed
// con el scale vigente; el ended de cualquier dedo despacha ended
// una vez y libera ambos dedos (el que queda apoyado no
// re-despacha hasta un nuevo par completo). Sin segundo dedo, el
// pinch nunca despacha. Segundo dedo fuera de la vista adjunta o
// sin primer dedo apoyado: ignorado. Distancia inicial cero al
// apoyar el segundo dedo: cancelado sin dispatch declarado.
func (m *Maquina) toquePinch(objeto uint32, indice int, selector string, x, y float32) error {
	recog := m.panRecogDe(objeto)
	m.TocX, m.TocY = x, y
	m.ToquesUIKit = true
	distancia := func() float32 {
		dx := m.pinchDedos[0].x - m.pinchDedos[1].x
		dy := m.pinchDedos[0].y - m.pinchDedos[1].y
		return float32(math.Sqrt(float64(dx*dx + dy*dy)))
	}
	switch selector {
	case "touchesBegan:withEvent:":
		if indice != 1 || !m.pinchDedos[0].abajo {
			return nil
		}
		if !m.pinchDedoEnVistaAdjunta(recog, x, y) {
			return nil // segundo dedo fuera de la vista adjunta: ignorado
		}
		m.pinchDedos[1] = pinchDedoEstado{x: x, y: y, abajo: true}
		m.pinchDistIni = distancia()
		if m.pinchDistIni <= 0 {
			recog.Estado = gestoPosible
			recog.Reconocido = false
			recog.Escala = 1
			m.panRecogActivo = false
			m.panRecogObj = 0
			m.reiniciarPinch()
			m.Diag.Evento("hle", fmt.Sprintf("UIPinchGestureRecognizer 0x%X cancelado: distancia inicial cero al apoyar el segundo dedo (sin dispatch)", objeto))
			return nil
		}
		recog.Reconocido = true
		recog.Escala = 1
		m.despacharPanRecog(objeto, m.pinchDedos[0].x, m.pinchDedos[0].y, gestoBegan)
		return nil
	case "touchesMoved:withEvent:":
		m.pinchDedos[indice].x, m.pinchDedos[indice].y = x, y
		if !recog.Reconocido {
			return nil // aún sin par completo: nada que despachar
		}
		recog.Escala = distancia() / m.pinchDistIni
		m.despacharPanRecog(objeto, m.pinchDedos[0].x, m.pinchDedos[0].y, gestoChanged)
		return nil
	case "touchesEnded:withEvent:":
		m.pinchDedos[indice].x, m.pinchDedos[indice].y = x, y
		m.pinchDedos[indice].abajo = false
		if recog.Reconocido {
			recog.Escala = distancia() / m.pinchDistIni
			m.despacharPanRecog(objeto, m.pinchDedos[0].x, m.pinchDedos[0].y, gestoEnded)
		}
		recog.Estado = gestoPosible
		recog.Reconocido = false
		recog.Escala = 1
		m.panRecogActivo = false
		m.panRecogObj = 0
		m.reiniciarPinch()
		return nil
	}
	return nil
}

// normalizarAnguloRotacion (B60) lleva un ángulo a (-π, π].
func normalizarAnguloRotacion(a float32) float32 {
	d := float64(a)
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d <= -math.Pi {
		d += 2 * math.Pi
	}
	return float32(d)
}

// toqueRotacion (B60) aplica un evento de dedo sobre el rotation en
// tracking, espejo de toquePinch: began del segundo dedo fija el
// ángulo inicial y despacha began una vez (rotation=0); cada moved
// despacha changed con la rotation vigente; el ended de cualquier
// dedo despacha ended una vez y libera ambos (el que queda no
// re-despacha hasta un nuevo par completo). Convención DECLARADA:
// vector dedo0→dedo1, ángulo atan2(dy,dx) con y hacia ABAJO en
// pantalla ⇒ positivo = horario en pantalla; rotation normalizada
// a (-π,π]. Distancia inicial cero: cancelado sin dispatch (como
// el pinch). Segundo dedo fuera de la vista o sin primer dedo:
// ignorado.
func (m *Maquina) toqueRotacion(objeto uint32, indice int, selector string, x, y float32) error {
	recog := m.panRecogDe(objeto)
	m.TocX, m.TocY = x, y
	m.ToquesUIKit = true
	anguloActual := func() float32 {
		return float32(math.Atan2(float64(m.pinchDedos[1].y-m.pinchDedos[0].y),
			float64(m.pinchDedos[1].x-m.pinchDedos[0].x)))
	}
	switch selector {
	case "touchesBegan:withEvent:":
		if indice != 1 || !m.pinchDedos[0].abajo {
			return nil
		}
		if !m.pinchDedoEnVistaAdjunta(recog, x, y) {
			return nil // segundo dedo fuera de la vista adjunta: ignorado
		}
		m.pinchDedos[1] = pinchDedoEstado{x: x, y: y, abajo: true}
		dx := m.pinchDedos[1].x - m.pinchDedos[0].x
		dy := m.pinchDedos[1].y - m.pinchDedos[0].y
		m.pinchDistIni = float32(math.Sqrt(float64(dx*dx + dy*dy)))
		if m.pinchDistIni <= 0 {
			recog.Estado = gestoPosible
			recog.Reconocido = false
			recog.Rotacion = 0
			m.panRecogActivo = false
			m.panRecogObj = 0
			m.reiniciarPinch()
			m.Diag.Evento("hle", fmt.Sprintf("UIRotationGestureRecognizer 0x%X cancelado: distancia inicial cero al apoyar el segundo dedo (sin dispatch)", objeto))
			return nil
		}
		m.rotAngIni = anguloActual()
		recog.Reconocido = true
		recog.Rotacion = 0
		m.despacharPanRecog(objeto, m.pinchDedos[0].x, m.pinchDedos[0].y, gestoBegan)
		return nil
	case "touchesMoved:withEvent:":
		m.pinchDedos[indice].x, m.pinchDedos[indice].y = x, y
		if !recog.Reconocido {
			return nil // aún sin par completo: nada que despachar
		}
		recog.Rotacion = normalizarAnguloRotacion(anguloActual() - m.rotAngIni)
		m.despacharPanRecog(objeto, m.pinchDedos[0].x, m.pinchDedos[0].y, gestoChanged)
		return nil
	case "touchesEnded:withEvent:":
		m.pinchDedos[indice].x, m.pinchDedos[indice].y = x, y
		m.pinchDedos[indice].abajo = false
		if recog.Reconocido {
			recog.Rotacion = normalizarAnguloRotacion(anguloActual() - m.rotAngIni)
			m.despacharPanRecog(objeto, m.pinchDedos[0].x, m.pinchDedos[0].y, gestoEnded)
		}
		recog.Estado = gestoPosible
		recog.Reconocido = false
		recog.Rotacion = 0
		m.panRecogActivo = false
		m.panRecogObj = 0
		m.reiniciarPinch()
		return nil
	}
	return nil
}

// encolarToque guarda una fase de toque para entregarla cuando el bucle tenga
// hueco, conservando el orden began -> moved -> ended. El límite evita que la
// cola crezca sin fin si la vista nunca llega a estar lista.
func (m *Maquina) encolarToque(selector string, x, y float32) {
	if len(m.colaToques) >= 16 {
		return
	}
	m.colaToques = append(m.colaToques, toqueEnCola{x: x, y: y, sel: selector})
	m.tocoPendiente, m.colaToqueX, m.colaToqueY = true, x, y
	m.colaToqueSel = selector
}

// encolarToqueVista (B79): encola en la MISMA cola existente una
// entrega con destino/bypass (vista adjunta del recognizer) para
// drenarla al terminar el evento del recognizer, sin segundo
// evento concurrente. Solo la llaman las fases moved/ended de un
// pan puro con cancelsTouchesInView=false (acotado, declarado).
// Mismo límite FIFO de 16: si está llena, se descarta (declarado).
func (m *Maquina) encolarToqueVista(vista uint32, selector string, x, y float32) {
	if len(m.colaToques) >= 16 {
		return
	}
	m.colaToques = append(m.colaToques, toqueEnCola{x: x, y: y, sel: selector, vista: vista, bypass: true})
	m.tocoPendiente, m.colaToqueX, m.colaToqueY = true, x, y
	m.colaToqueSel = selector
}

// drenarToqueBypass (B79): si la cabeza de la cola es un ítem
// bypass y no hay evento activo, lo entrega a su vista destino
// saltando el bloque del recognizer (cadena normal reutilizada
// por enviarToqueSelector con colaBypassVista one-shot). Lo llaman
// las salidas sin evento activo de FinalizarEvento; los ítems
// legados en cabeza no se tocan aquí (siguen su drenado en Paso).
func (m *Maquina) drenarToqueBypass() {
	if m.EventoActivo || len(m.colaToques) == 0 {
		return
	}
	t := m.colaToques[0]
	if !t.bypass {
		return
	}
	m.colaToques = m.colaToques[1:]
	m.tocoPendiente = false
	m.colaToqueSel = ""
	m.terminada = false
	m.colaBypassVista = t.vista
	_ = m.enviarToqueSelector(t.sel, t.x, t.y)
	m.colaBypassVista = 0
}

// panPuroParaBypass (B79): solo el pan general entra en la doble
// entrega (moved/ended con cancelsTouchesInView=false); pinch,
// rotation, edge-pan, press y demás tipos nunca encolan bypass
// (no interactúan con esta ruta por construcción).
func panPuroParaBypass(recog *PanRecogUI) bool {
	return !recog.EsTap && !recog.EsLongPress && !recog.EsSwipe &&
		!recog.EsPinch && !recog.EsRotation && !recog.EsEdgePan && !recog.EsPress
}

// scrollPanCandidato (B27): UIScrollView que puede recibir un pan en
// (x,y): habilitado para scroll de usuario, con contenido desplazable
// en algún eje (contenido > bounds) y alcanzable (oculto/modal/nav/
// ventana vía botonAlcanzable) con el punto en su rect efectivo
// (descontados scrolls ancestros). El primero en orden descendente.
func (m *Maquina) scrollPanCandidato(x, y float32) uint32 {
	if !m.HLE.UIActiva {
		return 0
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIScrollView" && v.ScrollHabilitado &&
			(v.ContentAncho > v.Rect[2] || v.ContentAlto > v.Rect[3]) {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		dx, dy, _ := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		return objeto
	}
	return 0
}

// aplicarPan (B27) fija el offset del scroll del pan activo desde la
// traslación acumulada (actual − ancla). CONVENCIÓN DE SIGNO
// declarada (la de UIKit): arrastrar hacia ARRIBA (dy<0) sube el
// contenido y offsetY AUMENTA; hacia la izquierda (dx<0) offsetX
// aumenta — es decir, offset = offsetAlEmpezar − traslación. Clamp de
// B13 por eje en cada paso. Un eje sin contenido desplazable no se
// toca (conserva su offset almacenado tal cual).
func (m *Maquina) aplicarPan(x, y float32) {
	if !m.panActivo {
		return
	}
	vista, ok := m.HLE.Vistas[m.panScroll]
	if !ok {
		return
	}
	dx, dy := x-m.panX0, y-m.panY0
	if vista.ContentAncho > vista.Rect[2] {
		maxX := vista.ContentAncho - vista.Rect[2]
		vista.ContentOffsetX = minF32(maxF32(m.panOffX0-dx, 0), maxX)
	}
	if vista.ContentAlto > vista.Rect[3] {
		maxY := vista.ContentAlto - vista.Rect[3]
		vista.ContentOffsetY = minF32(maxF32(m.panOffY0-dy, 0), maxY)
	}
	// Pull-to-refresh (B115): desde el tope (offsetY al empezar
	// == 0), un desplazamiento del dedo hacia abajo que supera
	// umbralPullRefresh dispara UNA vez por gesto el refresh
	// adjunto (hijo del scroll por jerarquía), respetando la
	// guarda B113 (deshabilitado no inicia). Sin adjunto o ya
	// disparado en este gesto, nada. Sin eventos despachados:
	// solo fija el estado Refrescando (como beginRefreshing).
	if m.panOffY0 == 0 && dy > umbralPullRefresh && !m.panRefrescoHecho {
		if ref := m.refrescoAdjunto(m.panScroll); ref != 0 {
			if rv := m.HLE.Vistas[ref]; !rv.RefrescoDeshabilitado {
				rv.Refrescando = true
				m.panRefrescoHecho = true
				m.Diag.Evento("hle", fmt.Sprintf("UIRefreshControl 0x%X pull-to-refresh disparado por pan dy=%.0f>%.0f sobre scroll 0x%X", ref, dy, float32(umbralPullRefresh), m.panScroll))
			}
		}
	}
}

// refrescoAdjunto (B115): UIRefreshControl hijo del scroll por
// jerarquía (Padre == scroll, fijable con addSubview: real).
// Primero en orden descendente (espejo de los candidatos);
// 0 si no hay ninguno adjunto.
func (m *Maquina) refrescoAdjunto(scrollObj uint32) uint32 {
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIRefreshControl" && v.Padre == scrollObj {
			objetos = append(objetos, obj)
		}
	}
	if len(objetos) == 0 {
		return 0
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	return objetos[0]
}

func (m *Maquina) enviarToqueSelector(selector string, x, y float32) error {
	// B79: bypass one-shot del drenado de la cola (destino fijado
	// por drenarToqueBypass/Paso solo durante esta llamada): salta
	// los bloques de captura del recognizer (y del scroll-pan) y
	// sigue la cadena normal hasta la vista. Vacío = entrega normal.
	bypassVista := m.colaBypassVista
	m.colaBypassVista = 0
	if !m.HLE.UIActiva || m.HLE.VistaObjeto == 0 {
		// Demo con ventana clave visible (makeKeyAndVisible vía svc #7):
		// la ventana visible ES la UI activa a efectos de toque —los
		// tests B2x/B3x fijan UIActiva/VistaObjeto a mano para esto—.
		// Sin ventana visible sigue el descarte/encolado de siempre.
		if m.HLE.VentanaVisible && m.HLE.Ventana != 0 && len(m.HLE.Vistas) > 0 {
			m.HLE.UIActiva = true
			if m.HLE.VistaObjeto == 0 {
				m.HLE.VistaObjeto = m.HLE.Ventana
			}
		} else {
			if touchCola {
				m.encolarToque(selector, x, y)
			}
			return nil
		}
	}
	// UIKit entrega el toque en el run loop, no dentro de un evento en curso.
	// Si el bucle está ocupado se encola hasta un límite seguro; anidar un
	// marco nuevo corrompe los locales de la app (medido el 2026-11-30).
	if m.EventoActivo && !acelAnidado && !touchAnidado {
		if touchCola {
			m.encolarToque(selector, x, y)
		}
		return nil
	}
	// Alerta (B36): began sobre un botón de la alerta presentada lo
	// captura ANTES que cualquier otro control (sus botones ganan al
	// contenido subyacente, declarado) y antes que el pan. El ended
	// aplica la acción de ESE botón y descarta; fuera de los botones
	// no hay captura y el toque sigue su camino (no descarta).
	if selector == "touchesBegan:withEvent:" {
		if obj := m.alertaCandidata(x, y); obj != 0 {
			m.alertaActivo, m.alertaObj = true, obj
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			m.Diag.Evento("hle", fmt.Sprintf("UIAlertController 0x%X gesto iniciado en %.0f,%.0f", obj, x, y))
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.alertaActivo {
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.alertaActivo {
		m.aplicarAlertaDesdeXY(m.alertaObj, x, y)
		m.alertaActivo = false
		m.alertaObj = 0
		m.ToquesUIKit = true
		return nil
	}
	// Recognizers adjuntos (pan B42, tap B45, MISMO slot único de
	// tracking): began dentro de la vista ADJUNTA lo captura tras la
	// alerta y ANTES que slider/stepper/segmentado/picker, que el
	// pan interno del scroll y que el dispatch de botones del ended
	// (declarado: gana el recognizer adjunto de objeto mayor —si
	// tap y pan comparten vista, el began elige UNO y solo ese
	// rastrea el gesto: mutuamente excluyentes por construcción—;
	// el pan de scroll no se rompe — solo cede cuando el began cae
	// en su vista adjunta). Pan: began una vez al capturar, changed
	// en cada moved, ended una vez al terminar (y vuelve a
	// possible). Tap: began/moved NO despachan nada (estado
	// possible durante el tracking); si el desplazamiento euclídeo
	// desde el began supera umbralTapPuntos antes del ended, el
	// reconocimiento se cancela a possible sin dispatch y el
	// tracking termina (el moved que cruza el umbral se consume;
	// las fases posteriores siguen la cadena normal); si el ended
	// llega dentro del umbral, despacha UNA vez con estado
	// recognized fijado durante el callback (queda recognized
	// hasta el siguiente began, que lo rearma a possible). Un
	// ended que ya supera el umbral sin moved previo también
	// cancela (consumido, sin dispatch). Swipe (B49): began tampoco
	// despacha; el reconocimiento se evalúa en moved/ended por eje
	// dominante (ver umbralSwipePuntos): longitudinal ≥ umbral en
	// dirección configurada y transversal ≤ tolerancia ⇒ despacha
	// UNA vez con recognized (legible en el callback) y el tracking
	// sigue hasta el ended SIN más dispatches (el ended vuelve a
	// possible); transversal sobre tolerancia o dirección no
	// configurada al cruzar el umbral cancelan sin dispatch y
	// terminan el tracking; soltar bajo el umbral no despacha. Si
	// la condición se cumple justo en el ended, despacha recognized
	// una vez y queda recognized hasta el siguiente began (rearma).
	// Pinch (B58): el primer dedo tampoco despacha (captura
	// silenciosa); el segundo dedo —solo vía EnviarToquePinch
	// indice 1, alcance acotado a esta ruta— dentro de la vista
	// adjunta fija la distancia inicial y despacha began una vez
	// (scale=1); cada moved de cualquier dedo despacha changed con
	// el scale vigente (distancia/inicial, legible vía getter scale
	// en el callback); el ended de cualquier dedo despacha ended
	// una vez y vuelve a possible liberando ambos dedos (el que
	// queda no re-despacha hasta un nuevo par completo). Distancia
	// inicial cero cancela sin dispatch.
	// Rotation (B60): el primer dedo tampoco despacha; el segundo
	// (misma ruta acotada de dos dedos) fija el ángulo inicial y
	// despacha began una vez; cada moved despacha changed con la
	// rotation vigente (actual menos inicial, normalizada a
	// (-π,π], positivo horario en pantalla con y hacia abajo,
	// legible vía getter rotation en el callback); el ended libera
	// ambos dedos a possible.
	// Screen-edge pan (B62): semántica continua del pan (began al
	// capturar, changed por moved con translation acumulada, ended
	// a possible); la captura exige el began DENTRO de la banda de
	// 20 pt de un borde configurado de la vista adjunta (el
	// candidato la exige: fuera de banda ni siquiera es candidato
	// y el toque sigue su camino normal).
	// Press (B64, distinto de tap y long-press): began despacha UNA
	// vez al capturar (sin esperar duración ni soltar); moved dentro
	// de toleranciaPressPuntos (10 pt euclídeos desde el began)
	// despacha changed; superarla antes del ended cancela a
	// possible SIN ended y termina el tracking (ese moved y los
	// siguientes siguen la cadena normal); ended despacha ended una
	// vez y queda en ended legible en el callback hasta el
	// siguiente began, que rearma (persistencia espejo del tap).
	// Long-press (B47): began
	// tampoco despacha (estado possible, PasosBegan = pasos del
	// modelo); la condición duración ≥ duracionMinimaLongPressPasos
	// dentro de toleranciaLongPressPuntos se evalúa en moved/ended:
	// al cumplirse en un moved despacha began UNA vez (Reconocido),
	// los moved posteriores despachan changed y el ended despacha
	// ended una vez y vuelve a possible; si el primer evento tras
	// cumplirse es el ended, se despacha began una vez (colapsado:
	// queda en began, legible en el callback, hasta el siguiente
	// began que rearma), y si el ended llega antes de la duración
	// mínima es un soltado pronto sin dispatch. Moverse más allá
	// de la tolerancia antes de reconocer cancela sin dispatch.
	// cancelled vuelve a possible sin dispatch en los tres. Un
	// segundo began sin ended
	// reinicia el origen; si es OTRO recognizer (distinto objeto),
	// roba el slot y el previo vuelve a possible sin quedar zombie
	// (B45-condiciones).
	if selector == "touchesCancelled:withEvent:" && m.panRecogActivo {
		recog := m.panRecogDe(m.panRecogObj)
		recog.Estado = gestoPosible
		m.panRecogActivo = false
		m.panRecogObj = 0
		m.ToquesUIKit = true
		nombreRecog := "UIPanGestureRecognizer"
		if recog.EsTap {
			nombreRecog = "UITapGestureRecognizer"
		} else if recog.EsLongPress {
			nombreRecog = "UILongPressGestureRecognizer"
		} else if recog.EsSwipe {
			nombreRecog = "UISwipeGestureRecognizer"
		} else if recog.EsPinch {
			nombreRecog = "UIPinchGestureRecognizer"
			recog.Reconocido = false
			recog.Escala = 1
			m.reiniciarPinch()
		} else if recog.EsRotation {
			nombreRecog = "UIRotationGestureRecognizer"
			recog.Reconocido = false
			recog.Rotacion = 0
			m.reiniciarPinch()
		} else if recog.EsEdgePan {
			nombreRecog = "UIScreenEdgePanGestureRecognizer"
		} else if recog.EsPress {
			nombreRecog = "UIPressGestureRecognizer"
		}
		m.Diag.Evento("hle", fmt.Sprintf("%s 0x%X cancelled (vuelve a possible sin dispatch)", nombreRecog, recog.Objeto))
		return nil
	}
	if selector == "touchesBegan:withEvent:" && !m.alertaActivo {
		if obj := m.panRecogCandidato(x, y); obj != 0 {
			if m.panRecogActivo && m.panRecogObj != obj {
				// B45-condiciones: el nuevo began roba el slot a un
				// recognizer distinto; el previo vuelve a possible
				// (sin ended tardío ni estado zombie began/changed).
				// Mismo objeto: el reinicio de origen de abajo (B42).
				previo := m.panRecogDe(m.panRecogObj)
				previo.Estado = gestoPosible
				previo.TransX, previo.TransY = 0, 0
				previo.Reconocido = false
				previo.PasosBegan = 0
				previo.Escala = 1
				previo.Rotacion = 0
				nombrePrev := "UIPanGestureRecognizer"
				if previo.EsTap {
					nombrePrev = "UITapGestureRecognizer"
				} else if previo.EsLongPress {
					nombrePrev = "UILongPressGestureRecognizer"
				} else if previo.EsSwipe {
					nombrePrev = "UISwipeGestureRecognizer"
				} else if previo.EsPinch {
					nombrePrev = "UIPinchGestureRecognizer"
					m.reiniciarPinch()
				} else if previo.EsRotation {
					nombrePrev = "UIRotationGestureRecognizer"
					m.reiniciarPinch()
				} else if previo.EsEdgePan {
					nombrePrev = "UIScreenEdgePanGestureRecognizer"
				} else if previo.EsPress {
					nombrePrev = "UIPressGestureRecognizer"
				}
				m.Diag.Evento("hle", fmt.Sprintf("%s 0x%X robado por un segundo began: vuelve a possible sin ended", nombrePrev, previo.Objeto))
			}
			recog := m.panRecogDe(obj)
			m.panRecogActivo, m.panRecogObj = true, obj
			recog.OrigenX, recog.OrigenY = x, y
			recog.TransX, recog.TransY = 0, 0
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			if recog.EsTap {
				recog.Estado = gestoPosible
				m.Diag.Evento("hle", fmt.Sprintf("UITapGestureRecognizer 0x%X gesto iniciado en %.0f,%.0f (sin dispatch hasta reconocer)", obj, x, y))
			} else if recog.EsSwipe {
				recog.Estado = gestoPosible
				recog.Reconocido = false
				m.Diag.Evento("hle", fmt.Sprintf("UISwipeGestureRecognizer 0x%X gesto iniciado en %.0f,%.0f (sin dispatch hasta superar el umbral en dirección configurada)", obj, x, y))
			} else if recog.EsPinch {
				recog.Estado = gestoPosible
				recog.Reconocido = false
				recog.Escala = 1
				m.pinchDedos = [2]pinchDedoEstado{{x: x, y: y, abajo: true}, {}}
				m.pinchDistIni = 0
				m.Diag.Evento("hle", fmt.Sprintf("UIPinchGestureRecognizer 0x%X gesto iniciado con el primer dedo en %.0f,%.0f (sin dispatch hasta el segundo dedo)", obj, x, y))
			} else if recog.EsRotation {
				recog.Estado = gestoPosible
				recog.Reconocido = false
				recog.Rotacion = 0
				m.pinchDedos = [2]pinchDedoEstado{{x: x, y: y, abajo: true}, {}}
				m.pinchDistIni = 0
				m.rotAngIni = 0
				m.Diag.Evento("hle", fmt.Sprintf("UIRotationGestureRecognizer 0x%X gesto iniciado con el primer dedo en %.0f,%.0f (sin dispatch hasta el segundo dedo)", obj, x, y))
			} else if recog.EsLongPress {
				recog.Estado = gestoPosible
				recog.Reconocido = false
				recog.PasosBegan = m.Pasos
				m.Diag.Evento("hle", fmt.Sprintf("UILongPressGestureRecognizer 0x%X gesto iniciado en %.0f,%.0f (sin dispatch hasta cumplir la duración)", obj, x, y))
			} else {
				m.despacharPanRecog(obj, x, y, gestoBegan)
			}
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.panRecogActivo && bypassVista == 0 {
		recog := m.panRecogDe(m.panRecogObj)
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		if recog.EsTap {
			dx, dy := x-recog.OrigenX, y-recog.OrigenY
			recog.TransX, recog.TransY = dx, dy
			if dx*dx+dy*dy > umbralTapPuntos*umbralTapPuntos {
				recog.Estado = gestoPosible
				m.panRecogActivo = false
				m.panRecogObj = 0
				m.Diag.Evento("hle", fmt.Sprintf("UITapGestureRecognizer 0x%X cancelado: desplazamiento %.0f,%.0f supera el umbral %.0f (sin dispatch)", recog.Objeto, dx, dy, umbralTapPuntos))
			} else if !recog.CancelaTouches {
				// B87: doble entrega acotada al tap (rama EsTap es el
				// predicado de tap puro) dentro de tolerancia con
				// flag=false: la vista adjunta recibe además su
				// touchesMoved por la misma cola B79 (moved/ended
				// declarados; began no entrega, como en el pan).
				m.encolarToqueVista(recog.Vista, "touchesMoved:withEvent:", x, y)
			}
			return nil
		}
		if recog.EsLongPress {
			dx, dy := x-recog.OrigenX, y-recog.OrigenY
			recog.TransX, recog.TransY = dx, dy
			if !recog.Reconocido {
				if dx*dx+dy*dy > toleranciaLongPressPuntos*toleranciaLongPressPuntos {
					recog.Estado = gestoPosible
					m.panRecogActivo = false
					m.panRecogObj = 0
					m.Diag.Evento("hle", fmt.Sprintf("UILongPressGestureRecognizer 0x%X cancelado: desplazamiento %.0f,%.0f supera la tolerancia %.0f antes de reconocer (sin dispatch)", recog.Objeto, dx, dy, toleranciaLongPressPuntos))
					return nil
				}
				if m.Pasos-recog.PasosBegan >= duracionMinimaLongPressPasos {
					recog.Reconocido = true
					m.despacharPanRecog(m.panRecogObj, x, y, gestoBegan)
				}
				return nil
			}
			m.despacharPanRecog(m.panRecogObj, x, y, gestoChanged)
			return nil
		}
		if recog.EsSwipe {
			dx, dy := x-recog.OrigenX, y-recog.OrigenY
			recog.TransX, recog.TransY = dx, dy
			if recog.Reconocido {
				return nil // ya reconocido: sin segundo dispatch
			}
			dir, longitudinal, transversal := direccionSwipe(dx, dy)
			switch {
			case transversal > toleranciaTransversalSwipePuntos:
				recog.Estado = gestoPosible
				m.panRecogActivo = false
				m.panRecogObj = 0
				m.Diag.Evento("hle", fmt.Sprintf("UISwipeGestureRecognizer 0x%X cancelado: transversal %.0f supera la tolerancia %.0f (sin dispatch)", recog.Objeto, transversal, toleranciaTransversalSwipePuntos))
			case longitudinal >= umbralSwipePuntos && recog.Direcciones&dir != 0:
				recog.Reconocido = true
				m.despacharPanRecog(m.panRecogObj, x, y, gestoRecognized)
			case longitudinal >= umbralSwipePuntos:
				recog.Estado = gestoPosible
				m.panRecogActivo = false
				m.panRecogObj = 0
				m.Diag.Evento("hle", fmt.Sprintf("UISwipeGestureRecognizer 0x%X cancelado: dirección %d no configurada (máscara %d, sin dispatch)", recog.Objeto, dir, recog.Direcciones))
			}
			return nil
		}
		if recog.EsPinch {
			// B58: el moved de un toque (el dedo 0 por la vía normal;
			// el 1 entra por EnviarToquePinch) va al handler pinch.
			return m.toquePinch(m.panRecogObj, 0, "touchesMoved:withEvent:", x, y)
		}
		if recog.EsRotation {
			// B60: espejo del pinch por la vía normal (dedo 0).
			return m.toqueRotacion(m.panRecogObj, 0, "touchesMoved:withEvent:", x, y)
		}
		if recog.EsPress {
			dx, dy := x-recog.OrigenX, y-recog.OrigenY
			recog.TransX, recog.TransY = dx, dy
			if dx*dx+dy*dy > toleranciaPressPuntos*toleranciaPressPuntos {
				// B64: cancelado sin ended y tracking terminado; SIN
				// return: este moved y los siguientes siguen la
				// cadena normal tras el bloque de recognizers.
				recog.Estado = gestoPosible
				m.panRecogActivo = false
				m.panRecogObj = 0
				m.Diag.Evento("hle", fmt.Sprintf("UIPressGestureRecognizer 0x%X cancelado: desplazamiento %.0f,%.0f supera la tolerancia %.0f (sin ended; el moved sigue la cadena normal)", recog.Objeto, dx, dy, toleranciaPressPuntos))
			} else {
				m.despacharPanRecog(m.panRecogObj, x, y, gestoChanged)
				return nil
			}
		} else {
			m.despacharPanRecog(m.panRecogObj, x, y, gestoChanged)
			// B79: doble entrega acotada — solo pan puro con
			// cancelsTouchesInView=false: la vista adjunta recibe
			// además su touchesMoved al terminar este evento (cola
			// existente extendida, drenada sin concurrencia).
			if !recog.CancelaTouches && panPuroParaBypass(recog) {
				m.encolarToqueVista(recog.Vista, "touchesMoved:withEvent:", x, y)
			}
			return nil
		}
	}
	if selector == "touchesEnded:withEvent:" && m.panRecogActivo && bypassVista == 0 {
		obj := m.panRecogObj
		recog := m.panRecogDe(obj)
		m.panRecogActivo = false
		m.panRecogObj = 0
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		if recog.EsTap {
			dx, dy := x-recog.OrigenX, y-recog.OrigenY
			if dx*dx+dy*dy <= umbralTapPuntos*umbralTapPuntos {
				m.despacharPanRecog(obj, x, y, gestoRecognized)
				// B87: espejo del moved — con flag=false la vista
				// adjunta recibe además su touchesEnded tras el
				// IMP del recognized (misma cola B79, secuencial).
				if !recog.CancelaTouches {
					m.encolarToqueVista(recog.Vista, "touchesEnded:withEvent:", x, y)
				}
			} else {
				recog.Estado = gestoPosible
				m.Diag.Evento("hle", fmt.Sprintf("UITapGestureRecognizer 0x%X cancelado en ended: desplazamiento %.0f,%.0f supera el umbral %.0f (sin dispatch)", obj, dx, dy, umbralTapPuntos))
			}
			return nil
		}
		if recog.EsLongPress {
			dx, dy := x-recog.OrigenX, y-recog.OrigenY
			if !recog.Reconocido {
				switch {
				case dx*dx+dy*dy > toleranciaLongPressPuntos*toleranciaLongPressPuntos:
					recog.Estado = gestoPosible
					m.Diag.Evento("hle", fmt.Sprintf("UILongPressGestureRecognizer 0x%X cancelado en ended: desplazamiento %.0f,%.0f supera la tolerancia %.0f (sin dispatch)", obj, dx, dy, toleranciaLongPressPuntos))
				case m.Pasos-recog.PasosBegan >= duracionMinimaLongPressPasos:
					// Colapsado (declarado en B47): el primer
					// evento tras cumplirse la duración es el
					// ended: began una vez y el estado queda
					// began (legible en el callback) hasta el
					// siguiente began, que rearma.
					recog.Reconocido = true
					m.despacharPanRecog(obj, x, y, gestoBegan)
				default:
					m.Diag.Evento("hle", fmt.Sprintf("UILongPressGestureRecognizer 0x%X soltado antes de la duración mínima %d pasos (sin dispatch)", obj, duracionMinimaLongPressPasos))
				}
				return nil
			}
			m.despacharPanRecog(obj, x, y, gestoEnded)
			recog.Estado = gestoPosible
			return nil
		}
		if recog.EsSwipe {
			if recog.Reconocido {
				// Ya reconocido en un moved: el ended vuelve a
				// possible sin segundo dispatch (declarado B49).
				recog.Estado = gestoPosible
				recog.Reconocido = false
				return nil
			}
			dir, longitudinal, transversal := direccionSwipe(x-recog.OrigenX, y-recog.OrigenY)
			switch {
			case transversal > toleranciaTransversalSwipePuntos:
				recog.Estado = gestoPosible
				m.Diag.Evento("hle", fmt.Sprintf("UISwipeGestureRecognizer 0x%X cancelado en ended: transversal %.0f supera la tolerancia %.0f (sin dispatch)", obj, transversal, toleranciaTransversalSwipePuntos))
			case longitudinal >= umbralSwipePuntos && recog.Direcciones&dir != 0:
				// Colapsado (declarado): la condición se cumple
				// justo en el ended: recognized una vez y queda
				// recognized (legible en el callback) hasta el
				// siguiente began, que rearma.
				recog.Reconocido = true
				m.despacharPanRecog(obj, x, y, gestoRecognized)
			case longitudinal >= umbralSwipePuntos:
				recog.Estado = gestoPosible
				m.Diag.Evento("hle", fmt.Sprintf("UISwipeGestureRecognizer 0x%X cancelado en ended: dirección %d no configurada (máscara %d, sin dispatch)", obj, dir, recog.Direcciones))
			default:
				m.Diag.Evento("hle", fmt.Sprintf("UISwipeGestureRecognizer 0x%X soltado bajo el umbral %.0f (sin dispatch)", obj, umbralSwipePuntos))
			}
			return nil
		}
		if recog.EsPinch {
			// B58: el ended del dedo 0 por la vía normal va al
			// handler pinch (el slot ya se limpió arriba; el
			// handler libera ambos dedos).
			return m.toquePinch(obj, 0, "touchesEnded:withEvent:", x, y)
		}
		if recog.EsRotation {
			// B60: espejo del pinch por la vía normal (dedo 0).
			return m.toqueRotacion(obj, 0, "touchesEnded:withEvent:", x, y)
		}
		if recog.EsPress {
			dx, dy := x-recog.OrigenX, y-recog.OrigenY
			if dx*dx+dy*dy > toleranciaPressPuntos*toleranciaPressPuntos {
				recog.Estado = gestoPosible
				m.Diag.Evento("hle", fmt.Sprintf("UIPressGestureRecognizer 0x%X cancelado en ended: desplazamiento %.0f,%.0f supera la tolerancia %.0f (sin dispatch)", obj, dx, dy, toleranciaPressPuntos))
			} else {
				// B64: ended una vez; NO se resetea aquí — el estado
				// queda ended legible durante el callback (y hasta
				// el siguiente began, que rearma vía despachar began;
				// persistencia espejo del tap B45).
				m.despacharPanRecog(obj, x, y, gestoEnded)
			}
			return nil
		}
		m.despacharPanRecog(obj, x, y, gestoEnded)
		m.panRecogDe(obj).Estado = gestoPosible
		// B79: espejo del moved — con flag=false y pan puro, la
		// vista adjunta recibe además su touchesEnded al terminar
		// el evento del recognizer (un solo ended por destino).
		if !recog.CancelaTouches && panPuroParaBypass(recog) {
			m.encolarToqueVista(recog.Vista, "touchesEnded:withEvent:", x, y)
		}
		return nil
	}
	// Slider (B30): began sobre un UISlider lo captura ANTES que el
	// pan de scroll (el gesto empieza en el control, como en UIKit un
	// slider dentro de un scroll ajusta sin pelear con el pan). El
	// latch ToquesUIKit se pone como en el pan (condición B27) para
	// que el idle no cierre el gesto en curso. began solo no aplica
	// valor: moved/ended fijan desde la x (relativo sobre el thumb o
	// absoluto en la pista, ver aplicarSliderDesdeX).
	if selector == "touchesBegan:withEvent:" {
		if obj := m.sliderCandidato(x, y); obj != 0 {
			vista := m.HLE.Vistas[obj]
			m.sliderActivo, m.sliderObj = true, obj
			m.sliderX0 = x
			m.sliderValor0 = vista.SliderValor
			// ¿Cayó sobre el thumb? Span en puntos: lado=min(ancho,alto).
			lado := vista.Rect[2]
			if vista.Rect[3] < lado {
				lado = vista.Rect[3]
			}
			dx, _, _ := m.transformadaScrollHit(obj)
			thumbX := vista.Rect[0] + dx + fraccionSlider(vista)*(vista.Rect[2]-lado)
			m.sliderRelativo = x >= thumbX && x <= thumbX+lado
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			m.Diag.Evento("hle", fmt.Sprintf("UISlider 0x%X gesto iniciado en %.0f,%.0f (relativo=%v)", obj, x, y, m.sliderRelativo))
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.sliderActivo {
		m.aplicarSliderDesdeX(m.sliderObj, x, true)
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.sliderActivo {
		m.aplicarSliderDesdeX(m.sliderObj, x, true)
		m.sliderActivo = false
		m.ToquesUIKit = true
		return nil
	}
	// Stepper (B32): began sobre un UIStepper lo captura tras el slider
	// y antes que el pan (mismo latch anti-idle de B27-condición). El
	// paso se aplica UNA vez al terminar, según la mitad del ended;
	// moved no aplica nada (sin autorepeat modelado, declarado).
	if selector == "touchesBegan:withEvent:" && !m.sliderActivo {
		if obj := m.stepperCandidato(x, y); obj != 0 {
			m.stepperActivo, m.stepperObj = true, obj
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			m.Diag.Evento("hle", fmt.Sprintf("UIStepper 0x%X gesto iniciado en %.0f,%.0f", obj, x, y))
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.stepperActivo {
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.stepperActivo {
		m.aplicarStepperDesdeX(m.stepperObj, x)
		m.stepperActivo = false
		m.ToquesUIKit = true
		return nil
	}
	// Segmentado (B33): began sobre un UISegmentedControl lo captura
	// tras slider/stepper y antes que el pan (mismo latch anti-idle).
	// El ended aplica según el segmento de SU x, como el stepper.
	if selector == "touchesBegan:withEvent:" && !m.sliderActivo && !m.stepperActivo {
		if obj := m.segmentadoCandidato(x, y); obj != 0 {
			m.segmentadoActivo, m.segmentadoObj = true, obj
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			m.Diag.Evento("hle", fmt.Sprintf("UISegmentedControl 0x%X gesto iniciado en %.0f,%.0f", obj, x, y))
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.segmentadoActivo {
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.segmentadoActivo {
		m.aplicarSegmentadoDesdeX(m.segmentadoObj, x, y)
		m.segmentadoActivo = false
		m.ToquesUIKit = true
		return nil
	}
	// Picker (B35): began sobre un UIPickerView lo captura tras
	// slider/stepper/segmentado y antes que el pan (mismo latch
	// anti-idle). El ended aplica según SU punto (tracking como el
	// segmentado: sin began capturado no hay selección por toque).
	if selector == "touchesBegan:withEvent:" && !m.sliderActivo && !m.stepperActivo && !m.segmentadoActivo {
		if obj := m.pickerCandidato(x, y); obj != 0 {
			m.pickerActivo, m.pickerObj = true, obj
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			m.Diag.Evento("hle", fmt.Sprintf("UIPickerView 0x%X gesto iniciado en %.0f,%.0f", obj, x, y))
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.pickerActivo {
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.pickerActivo {
		m.aplicarPickerDesdeXY(m.pickerObj, x, y)
		m.pickerActivo = false
		m.ToquesUIKit = true
		return nil
	}
	// Page control (B66): began sobre un UIPageControl lo captura
	// tras slider/stepper/segmentado/picker y antes que el pan
	// (mismo latch anti-idle). El ended aplica ±1 según SU mitad.
	if selector == "touchesBegan:withEvent:" && !m.sliderActivo && !m.stepperActivo && !m.segmentadoActivo && !m.pickerActivo {
		if obj := m.pageCandidato(x, y); obj != 0 {
			m.paginaActivo, m.paginaObj = true, obj
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			m.Diag.Evento("hle", fmt.Sprintf("UIPageControl 0x%X gesto iniciado en %.0f,%.0f", obj, x, y))
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.paginaActivo {
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.paginaActivo {
		m.aplicarPaginaDesdeXY(m.paginaObj, x, y)
		m.paginaActivo = false
		m.paginaObj = 0
		m.ToquesUIKit = true
		return nil
	}
	// Toolbar (B68): began sobre un UIToolbar lo captura tras
	// slider/stepper/segmentado/picker/page-control y antes que el
	// pan (mismo latch anti-idle). El ended despacha por segmento.
	if selector == "touchesBegan:withEvent:" && !m.sliderActivo && !m.stepperActivo && !m.segmentadoActivo && !m.pickerActivo && !m.paginaActivo {
		if obj := m.toolbarCandidato(x, y); obj != 0 {
			m.toolbarActivo, m.toolbarObj = true, obj
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			m.Diag.Evento("hle", fmt.Sprintf("UIToolbar 0x%X gesto iniciado en %.0f,%.0f", obj, x, y))
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.toolbarActivo {
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.toolbarActivo {
		m.aplicarToolbarDesdeXY(m.toolbarObj, x, y)
		m.toolbarActivo = false
		m.toolbarObj = 0
		m.ToquesUIKit = true
		return nil
	}
	// Nav bar items (B83): began en zona lateral de una
	// UINavigationBar con item fijado lo captura tras la toolbar
	// y antes que el pan de scroll (los items heredan el slot de
	// la barra en el orden existente; el centro/título no
	// captura). El ended en la misma zona despacha (B68).
	if selector == "touchesBegan:withEvent:" && !m.sliderActivo && !m.stepperActivo && !m.segmentadoActivo && !m.pickerActivo && !m.paginaActivo && !m.toolbarActivo {
		if barObj, itemObj, esIzq := m.navItemCandidato(x, y); barObj != 0 {
			m.navItemActivo, m.navItemBar, m.navItemObj, m.navItemEsIzq = true, barObj, itemObj, esIzq
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			lado := "derecho"
			if esIzq {
				lado = "izquierdo"
			}
			m.Diag.Evento("hle", fmt.Sprintf("UINavigationBar 0x%X item %s 0x%X gesto iniciado en %.0f,%.0f", barObj, lado, itemObj, x, y))
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.navItemActivo {
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.navItemActivo {
		m.aplicarNavItemDesdeXY(m.navItemBar, m.navItemObj, m.navItemEsIzq, x, y)
		m.navItemActivo = false
		m.navItemBar = 0
		m.navItemObj = 0
		m.ToquesUIKit = true
		return nil
	}
	// Pan de scroll (B27): began sobre un scroll desplazable lo captura
	// (las fases moved/ended con desplazamiento las consume el gesto:
	// no llegan ni a la vista ni a los despachadores de tap). Un ended
	// SIN desplazamiento es un tap y sigue el camino normal de abajo
	// (precedencia Boton>TabBar>Tabla>Coleccion>Switch intacta); sin
	// candidato (deshabilitado, sin contenido o fuera) todo sigue como
	// hasta ahora. El camino idle comparte este punto vía la cola.
	// Latch ToquesUIKit (condición B27): captura/moved/consumo ponen
	// el MISMO latch que el camino normal, para que el guard del idle
	// (despacharToquesUIKit) no cierre un pan en curso creyendo que
	// TocX/TocY son un ended nuevo; el drenaje de cola lo resetea por
	// fase como siempre (B15/B16 intactos) y el tap sin desplazamiento
	// sigue cayendo al camino normal de abajo.
	if selector == "touchesBegan:withEvent:" {
		m.panActivo = false
		if obj := m.scrollPanCandidato(x, y); obj != 0 {
			vista := m.HLE.Vistas[obj]
			m.panActivo, m.panScroll = true, obj
			m.panX0, m.panY0 = x, y
			m.panOffX0, m.panOffY0 = vista.ContentOffsetX, vista.ContentOffsetY
			m.panRefrescoHecho = false // B115: latch por gesto, se rearme en cada began
			m.TocX, m.TocY = x, y
			m.ToquesUIKit = true
			m.Diag.Evento("hle", fmt.Sprintf("scroll pan iniciado sobre 0x%X en %.0f,%.0f", obj, x, y))
			return nil
		}
	}
	if selector == "touchesMoved:withEvent:" && m.panActivo && bypassVista == 0 {
		m.aplicarPan(x, y)
		m.TocX, m.TocY = x, y
		m.ToquesUIKit = true
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.panActivo && bypassVista == 0 {
		if x != m.panX0 || y != m.panY0 {
			m.aplicarPan(x, y)
			m.panActivo = false
			m.ToquesUIKit = true
			vista := m.HLE.Vistas[m.panScroll]
			offX, offY := float32(0), float32(0)
			if vista != nil {
				offX, offY = vista.ContentOffsetX, vista.ContentOffsetY
			}
			m.Diag.Evento("hle", fmt.Sprintf("scroll pan 0x%X terminado con desplazamiento %.0f,%.0f: offset=%.0f,%.0f (evento consumido)", m.panScroll, x-m.panX0, y-m.panY0, offX, offY))
			return nil
		}
		m.panActivo = false
		// Tap sin desplazamiento: cae al camino normal.
	}
	imp := m.HLE.Metodos[m.HLE.Vista][selector]
	receptorVista := m.HLE.VistaObjeto
	if bypassVista != 0 {
		// B79-condición: con bypass manda la vista destino guardada
		// en el ítem encolado: su IMP/touches* y ella como receptor,
		// no el VistaObjeto genérico (condición del crítico B79).
		claseDestino := m.HLE.Instancias[bypassVista]
		if claseDestino == "" {
			claseDestino = m.HLE.Clases[bypassVista]
		}
		imp = m.HLE.Metodos[claseDestino][selector]
		receptorVista = bypassVista
	}
	if os.Getenv("IOS_DUMP_TOUCH") != "" {
		fmt.Fprintf(os.Stderr, "TOQUE paso=%d sel=%s imp=0x%X x=%v y=%v vista=%s\n",
			m.Pasos, selector, imp, x, y, m.HLE.Vista)
	}
	// Sin IMP en la vista todavía no es error: los controles del modelo
	// (botón, slider, …) despachan antes que el handler genérico de la
	// vista GL, y una demo JSON no trae clase GL con touchesEnded. El
	// chequeo imp==0 queda como fallback tras la cadena de controles.
	m.TocX, m.TocY = x, y
	m.ToquesUIKit = true
	m.toqueActivo = true
	if bypassVista != 0 {
		// B79-condición: entrega directa al destino bypass saltando
		// la cadena de controles solapados de abajo (botón, switch,
		// …): el ended de este ítem no toggleará ni consumirá ningún
		// control; va al touches* de la vista destino ya resuelto.
		if imp == 0 {
			m.ToquesEntregados++
			m.Diag.Evento("hle", fmt.Sprintf("toque UIKit %s en %.0f,%.0f (bypass sin handler en vista destino 0x%X)", selector, x, y, bypassVista))
			return nil
		}
		evento := m.Memoria.Tamano() - 0x900
		if !m.iniciarEvento(imp, receptorVista, m.direccionCadena(selector), evento, false) {
			return fmt.Errorf("no se pudo iniciar el evento de toque bypass")
		}
		m.ToquesEntregados++
		m.Diag.Evento("hle", fmt.Sprintf("toque UIKit %s en %.0f,%.0f (bypass a vista destino 0x%X)", selector, x, y, bypassVista))
		return nil
	}
	// UIControl: si el toque terminado cae en un botón modelado, su
	// target/action consume el evento como haría UIKit.
	if selector == "touchesEnded:withEvent:" && m.despacharBotonUIKit(x, y, "envio") {
		return nil
	}
	// UITabBar (B20), UITableView (B21), UICollectionView (B25),
	// UISlider (B30), UIStepper (B32), UISegmentedControl (B33),
	// UIPickerView (B35) y UISwitch (B15): tras los botones (un
	// botón encima gana el toque); orden
	// Boton>TabBar>Tabla>Coleccion>Slider>Stepper>Segmentado>Picker>
	// PageControl>Toolbar>Alerta>Switch. La captura began de la alerta va aún antes que
	// todos ellos (B36: sus botones ganan a lo subyacente).
	if selector == "touchesEnded:withEvent:" && m.despacharTabBarUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharTablaUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharColeccionUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharSliderUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharStepperUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharSegmentadoUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharPickerUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharPaginaUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharToolbarUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharAlertaUIKit(x, y, "envio") {
		return nil
	}
	if selector == "touchesEnded:withEvent:" && m.despacharSwitchUIKit(x, y, "envio") {
		return nil
	}
	if imp == 0 {
		// Ningún control lo consumió y la vista no tiene handler
		// (demo sin clase GL): el toque llegó a la ventana visible y
		// se entrega sin handler —default de UIResponder—, observable
		// en ToquesEntregados/Diag en vez de error.
		m.ToquesEntregados++
		m.Diag.Evento("hle", fmt.Sprintf("toque UIKit %s en %.0f,%.0f (sin handler en la vista)", selector, x, y))
		return nil
	}
	// El tercer argumento es el UIEvent: con 0 el handler hace
	// msgSend(nil, allTouches) = nil y su bucle de toques nunca añade entradas
	// a la cola del motor. El HLE responde allTouches/count/objectAtIndex:/
	// locationInView: sobre sus objetos sintéticos.
	evento := m.Memoria.Tamano() - 0x900
	if !m.iniciarEvento(imp, receptorVista, m.direccionCadena(selector), evento, false) {
		return fmt.Errorf("no se pudo iniciar el evento de toque")
	}
	m.ToquesEntregados++
	m.Diag.Evento("hle", fmt.Sprintf("toque UIKit %s en %.0f,%.0f", selector, x, y))
	if depurarAcel {
		fmt.Fprintf(os.Stderr, "TOQUE paso=%d sel=%s imp=0x%X x=%v y=%v\n", m.Pasos, selector, imp, x, y)
	}
	return nil
}

// capaModalDe (B23) devuelve la capa modal de un objeto: el índice en
// ModalPila de la modal MÁS INTERNA que lo contiene a él o a un ancestro
// suyo (cadena de Padre), o -1 si cuelga de la base. Sin pila, -1.
func (m *Maquina) capaModalDe(objeto uint32) int {
	if len(m.HLE.ModalPila) == 0 {
		return -1
	}
	visitados := map[uint32]bool{}
	actual := objeto
	for actual != 0 && !visitados[actual] {
		visitados[actual] = true
		for i, mp := range m.HLE.ModalPila {
			if mp.Presentado == actual {
				return i
			}
		}
		vista, ok := m.HLE.Vistas[actual]
		if !ok {
			return -1
		}
		actual = vista.Padre
	}
	return -1
}

// capaNavEnPila (B24) devuelve el índice en una pila de navegación de
// la entrada MÁS INTERNA que contiene al objeto (él o un ancestro
// suyo), o -1 si no cuelga de ninguna entrada de esa pila.
func (m *Maquina) capaNavEnPila(objeto uint32, pila []uint32) int {
	visitados := map[uint32]bool{}
	actual := objeto
	for actual != 0 && !visitados[actual] {
		visitados[actual] = true
		for i, vc := range pila {
			if vc == actual {
				return i
			}
		}
		vista, ok := m.HLE.Vistas[actual]
		if !ok {
			return -1
		}
		actual = vista.Padre
	}
	return -1
}

// navIDsOrdenados (B24) lista los UINavigationController con pila en
// orden de id: el hit-test no debe depender del orden del mapa.
func (m *Maquina) navIDsOrdenados() []uint32 {
	ids := make([]uint32, 0, len(m.HLE.NavPilas))
	for navObj := range m.HLE.NavPilas {
		ids = append(ids, navObj)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// puntoEnRectModal (B23) dice si (x,y) cae en el rect efectivo de la
// vista raíz de una modal (descontados los scroll ancestros, criterio
// [x,x+w) del pintor). Sin VistaUI modelada de la raíz: false.
func (m *Maquina) puntoEnRectModal(raiz uint32, x, y float32) bool {
	vista, ok := m.HLE.Vistas[raiz]
	if !ok {
		return false
	}
	dx, dy, _ := m.transformadaScrollHit(raiz)
	ex, ey := vista.Rect[0]+dx, vista.Rect[1]+dy
	return x >= ex && x < ex+vista.Rect[2] && y >= ey && y < ey+vista.Rect[3]
}

// botonAlcanzable aplica el hit-test de UIKit sobre la jerarquía modelada:
// un botón dentro de un ancestro oculto (`setHidden:` en cualquier nivel)
// no recibe el toque, y si su ventana raíz es la ventana clave conocida, el
// punto debe caer también dentro de su rect. Con modal viva (B23),
// además: nada bajo una modal que cubra el punto es alcanzable (ver
// el bloque B23 más abajo).
//
// DECISIÓN B4 (fail-open ante lo desconocido, fail-closed ante lo conocido):
// se conserva fail-open cuando la jerarquía no es conocible —botón sin
// VistaUI, cadena que sale de lo modelado, o ventana raíz sin clave
// conocida— y se cierra en cuanto un hecho es conocido (ancestro oculto,
// otra ventana clave, punto fuera del rect de la clave). Motivo: hay
// botones reales (menú del juego previo a VistaUI, ventanas que nunca
// hacen makeKeyAndVisible en el HLE) cuya ventana el modelo no conoce;
// cerrarlos por ese hueco rompería apps correctas, mientras que un
// ancestro oculto SÍ es un hecho de la app. Cubierto por
// TestHitTestFronteraB4 y, de extremo a extremo, por TestHitTestJerarquiaB2.
// Excepción B23-condiciones/B24: el botón legacy sin VistaUI ya no escapa
// al bloqueo modal/nav cuando la vista vigente cubre el punto.
func (m *Maquina) botonAlcanzable(objeto uint32, x, y float32) bool {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok {
		// Legacy sin VistaUI (B23-condiciones): sin jerarquía no hay
		// capa conocible, pero una modal que CUBRE el punto sí es un
		// hecho conocido y cierra igual que para un control con
		// VistaUI. Limitación declarada: sin VistaUI no se distingue
		// la capa, así que cualquier modal que cubra el punto bloquea
		// (también si el botón legacy viviera dentro de esa modal sin
		// modelar su vista; con VistaUI la capa sí manda, arriba).
		// Fuera de toda modal se conserva el fail-open de B4.
		for _, mp := range m.HLE.ModalPila {
			if m.puntoEnRectModal(mp.Presentado, x, y) {
				return false
			}
		}
		// Nav (B24): igual, si el top de alguna pila cubre el punto.
		for _, navObj := range m.navIDsOrdenados() {
			if top := m.HLE.topDeNav(navObj); top != 0 && m.puntoEnRectModal(top, x, y) {
				return false
			}
		}
		return true
	}
	// Oculto propio (B15): antes sólo lo miraban los ancestros y el
	// chequeo previo de BotonUI.Oculto en despacharBotonUIKit; con el
	// switch (que no pasa por ese chequeo) un switch oculto alternaba.
	if vista.Oculto {
		return false
	}
	visitados := map[uint32]bool{objeto: true}
	raiz := vista
	for padre := vista.Padre; padre != 0; {
		if visitados[padre] {
			// Ciclo: fail-closed aquí (a diferencia del pintor 2D, que es
			// fail-open ante ciclos; ver vistas2d.go, B7).
			return false
		}
		visitados[padre] = true
		pv, ok := m.HLE.Vistas[padre]
		if !ok {
			break // ancestro no modelado: no bloquear por lo desconocido
		}
		if pv.Oculto {
			return false
		}
		raiz = pv
		padre = pv.Padre
	}
	// Modal (B23): un control de la base o de una modal baja no recibe
	// el toque bajo una modal superior que cubre el punto (rect
	// efectivo de su raíz, [x,x+w)); un control dentro de una modal
	// sólo es alcanzable con el punto dentro del rect de SU modal
	// (espejo del recorte de pintado al rect del presentado). Fuera
	// del rect de la(s) modal(es) superior(es), la base sigue
	// recibiendo (modal parcial declarada).
	if len(m.HLE.ModalPila) > 0 {
		capa := m.capaModalDe(objeto)
		if capa >= 0 && !m.puntoEnRectModal(m.HLE.ModalPila[capa].Presentado, x, y) {
			return false
		}
		for j := capa + 1; j < len(m.HLE.ModalPila); j++ {
			if m.puntoEnRectModal(m.HLE.ModalPila[j].Presentado, x, y) {
				return false
			}
		}
	}
	// Nav (B24): espejo del pintado — sólo el top de cada pila es
	// alcanzable; lo demás de la pila queda tapado SIEMPRE (no se
	// pinta ni fuera del rect del top, declarado). Un control fuera
	// de toda pila queda bloqueado si algún top cubre el punto
	// (incluye botones de VCs aún no apilados: su vista raíz no es el
	// top y el punto cae bajo el top vigente). El top sólo recibe
	// con el punto dentro de su rect efectivo.
	enAlgunaPila := false
	for _, navObj := range m.navIDsOrdenados() {
		pila := m.HLE.NavPilas[navObj]
		if len(pila) == 0 {
			continue
		}
		capa := m.capaNavEnPila(objeto, pila)
		if capa < 0 {
			continue
		}
		enAlgunaPila = true
		if capa != len(pila)-1 {
			return false
		}
		if !m.puntoEnRectModal(pila[capa], x, y) {
			return false
		}
	}
	if !enAlgunaPila {
		for _, navObj := range m.navIDsOrdenados() {
			if top := m.HLE.topDeNav(navObj); top != 0 && m.puntoEnRectModal(top, x, y) {
				return false
			}
		}
	}
	if raiz.Clase == "UIWindow" && m.HLE.Ventana != 0 {
		// Hay ventana clave conocida: el botón debe colgar de ella y el
		// punto caer dentro de su rect (un botón desbordado por fuera de
		// la ventana no es alcanzable, como en UIKit).
		if raiz.Objeto != m.HLE.Ventana || !m.HLE.VentanaVisible {
			return false
		}
		if raiz.Rect != [4]float32{} {
			if x < raiz.Rect[0] || x > raiz.Rect[0]+raiz.Rect[2] ||
				y < raiz.Rect[1] || y > raiz.Rect[1]+raiz.Rect[3] {
				return false
			}
		}
	}
	return true
}

// despacharBotonUIKit entrega un toque terminado al primer botón visible que
// lo contiene, como hace UIControl: invoca target/action con el botón como
// remitente. Recorre los botones por dirección ordenada (determinista).
// transformadaScrollHit (B16, compartido por botones y switches):
// desplazamiento acumulado por los contentOffset de los UIScrollView
// ancestros de objeto y los viewports de esos scroll ya desplazados
// por los de encima (espejo de transformadaDe del pintor). Sin VistaUI
// para objeto no hay cadena conocida: (0,0,nil), comportamiento previo.
func (m *Maquina) transformadaScrollHit(objeto uint32) (float32, float32, [][4]float32) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok {
		return 0, 0, nil
	}
	var ancestros []*VistaUI
	visitados := map[uint32]bool{objeto: true}
	for padreObj := vista.Padre; padreObj != 0; {
		padre, ok := m.HLE.Vistas[padreObj]
		if !ok || visitados[padreObj] {
			break
		}
		visitados[padreObj] = true
		ancestros = append(ancestros, padre)
		padreObj = padre.Padre
	}
	dx, dy := float32(0), float32(0)
	var viewports [][4]float32
	for i := len(ancestros) - 1; i >= 0; i-- {
		anc := ancestros[i]
		if anc.Clase == "UIScrollView" {
			viewports = append(viewports, [4]float32{anc.Rect[0] + dx, anc.Rect[1] + dy, anc.Rect[2], anc.Rect[3]})
			dx -= anc.ContentOffsetX
			dy -= anc.ContentOffsetY
		}
	}
	return dx, dy, viewports
}

// itemNavDeReceptor devuelve el item de un receptor, registrándolo en
// ItemsNav si es de clase UINavigationItem aunque aún no cuelgue de
// ninguna barra (pre-configuración externa, defecto 1 de B19).
func (m *Maquina) itemNavDeReceptor(receptor uint32, clase string) (*ItemNav, bool) {
	if it, ok := m.HLE.ItemsNav[receptor]; ok {
		return it, true
	}
	if clase == "UINavigationItem" {
		return m.HLE.obtenerItemNav(receptor), true
	}
	return nil, false
}

// itemBarraDeReceptor (B68) devuelve el UIBarButtonItem del
// receptor, registrándolo si es de esa clase aún sin registrar
// (espejo de itemTabDeReceptor).
func (m *Maquina) itemBarraDeReceptor(receptor uint32, clase string) (*ItemBarra, bool) {
	if it, ok := m.HLE.ItemsBarra[receptor]; ok {
		return it, true
	}
	if clase == "UIBarButtonItem" {
		return m.HLE.obtenerItemBarra(receptor), true
	}
	return nil, false
}

// itemTabDeReceptor devuelve el UITabBarItem del receptor, registrándolo
// si es de clase UITabBarItem aún sin registrar (espejo de B19-defecto 1).
func (m *Maquina) itemTabDeReceptor(receptor uint32, clase string) (*ItemTab, bool) {
	if it, ok := m.HLE.ItemsTab[receptor]; ok {
		return it, true
	}
	if clase == "UITabBarItem" {
		return m.HLE.obtenerItemTab(receptor), true
	}
	return nil, false
}

// seleccionarTabItem fija la selección exclusiva de una barra (B20):
// sólo el item dado queda seleccionado; si no está en su lista (o es
// nil) no queda ninguno. Devuelve si el item quedó seleccionado.
func (m *Maquina) seleccionarTabItem(barra *VistaUI, itemObj uint32) bool {
	encontrado := false
	for _, obj := range barra.TabItems {
		it := m.HLE.obtenerItemTab(obj)
		it.Seleccionado = obj == itemObj && itemObj != 0
		if it.Seleccionado {
			encontrado = true
		}
	}
	if encontrado {
		barra.TabSeleccionado = itemObj
	} else {
		barra.TabSeleccionado = 0
	}
	return encontrado
}

// sincronizarSeleccionTab conserva la selección si el item sigue en la
// lista tras setItems:; si no, queda el primero (o ninguno si vacía).
func (m *Maquina) sincronizarSeleccionTab(barra *VistaUI) {
	if barra.TabSeleccionado == 0 || !containsUint32(barra.TabItems, barra.TabSeleccionado) {
		if len(barra.TabItems) > 0 {
			barra.TabSeleccionado = barra.TabItems[0]
		} else {
			barra.TabSeleccionado = 0
		}
	}
	for _, obj := range barra.TabItems {
		m.HLE.obtenerItemTab(obj).Seleccionado = obj == barra.TabSeleccionado
	}
}

// clampIndiceTabCtrl (B85): índice a [0,n-1]; con 0 VCs vale 0
// declarado (sin crash en ningún orden).
func clampIndiceTabCtrl(indice, n int) int {
	if n <= 0 || indice < 0 {
		return 0
	}
	if indice > n-1 {
		return n - 1
	}
	return indice
}

// reconstruirTabBarDeCtrl (B85): el controller posee/crea su tab
// bar perezosamente en el primer setViewControllers: (rect fijo
// (0,436,320,44) declarado, un UITabBarItem sintético por VC) y
// la reconstruye al cambiar la lista, sincronizando la
// selección con selectedIndex ya clampeado.
func (m *Maquina) reconstruirTabBarDeCtrl(ctrl *TabCtrl) {
	if ctrl.TabBarObj == 0 {
		objeto := m.HLE.SiguienteObj
		m.HLE.SiguienteObj += 0x10
		m.HLE.Instancias[objeto] = "UITabBar"
		m.HLE.Vistas[objeto] = &VistaUI{Objeto: objeto, Clase: "UITabBar", Rect: [4]float32{0, 436, 320, 44}, Padre: m.HLE.Ventana, Visible: true, NumeroLineas: 1, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1}
		ctrl.TabBarObj = objeto
	}
	barra := m.HLE.Vistas[ctrl.TabBarObj]
	// B85-condición: al reconstruir, la barra cuelga de la ventana
	// visible ACTUAL (0 si aún no hay —declarado, sin crash—); el
	// pintor pinta huérfanas al final, sin append a Subvistas.
	barra.Padre = m.HLE.Ventana
	barra.TabItems = nil
	for range ctrl.VCs {
		io := m.HLE.SiguienteObj
		m.HLE.SiguienteObj += 0x10
		m.HLE.Instancias[io] = "UITabBarItem"
		m.HLE.obtenerItemTab(io)
		barra.TabItems = append(barra.TabItems, io)
	}
	barra.TabSeleccionado = 0
	m.sincronizarSeleccionTab(barra)
	m.sincronizarTabBarDeCtrl(ctrl)
}

// sincronizarTabBarDeCtrl (B85): TabSeleccionado de la barra
// propia = item de selectedIndex (y sus flags de selección).
func (m *Maquina) sincronizarTabBarDeCtrl(ctrl *TabCtrl) {
	if ctrl.TabBarObj == 0 {
		return
	}
	barra, ok := m.HLE.Vistas[ctrl.TabBarObj]
	if !ok {
		return
	}
	if len(barra.TabItems) == 0 {
		barra.TabSeleccionado = 0
		return
	}
	indice := clampIndiceTabCtrl(ctrl.Seleccionado, len(barra.TabItems))
	barra.TabSeleccionado = barra.TabItems[indice]
	for _, obj := range barra.TabItems {
		m.HLE.obtenerItemTab(obj).Seleccionado = obj == barra.TabSeleccionado
	}
}

// barraDeItem busca la barra cuyo navigationItem es itemObj (nil si ninguna).
func (m *Maquina) barraDeItem(itemObj uint32) *VistaUI {
	for _, bv := range m.HLE.Vistas {
		if bv.NavItemObj == itemObj {
			return bv
		}
	}
	return nil
}

// asignarHuecoLateral coloca un botón del sistema en su hueco (anchoSlotNav)
// dentro del rect de la barra y lo cuelga de ella en la jerarquía.
func (m *Maquina) asignarHuecoLateral(barra *VistaUI, botonObj uint32, esIzquierdo bool) {
	boton, existe := m.HLE.Botones[botonObj]
	if !existe || barra == nil {
		return
	}
	slotX := barra.Rect[0]
	if !esIzquierdo {
		slotX = barra.Rect[0] + barra.Rect[2] - anchoSlotNav
	}
	boton.X, boton.Y = slotX, barra.Rect[1]
	boton.Ancho, boton.Alto = anchoSlotNav, barra.Rect[3]
	boton.Oculto = false
	bb := m.HLE.obtenerVista(botonObj, "UIButton")
	bb.Rect = [4]float32{slotX, barra.Rect[1], anchoSlotNav, barra.Rect[3]}
	bb.Oculto = false
	if bb.Padre != 0 && bb.Padre != barra.Objeto {
		if vieja, ok := m.HLE.Vistas[bb.Padre]; ok {
			vieja.Subvistas = quitarDeSubvistas(vieja.Subvistas, botonObj)
		}
	}
	bb.Padre = barra.Objeto
	barra.Subvistas = quitarDeSubvistas(barra.Subvistas, botonObj)
	barra.Subvistas = append(barra.Subvistas, botonObj)
}

// retirarLateralDeBarra saca un botón de su barra: fuera de Subvistas,
// Padre a 0 si colgaba de ella y oculto en ambos registros (Botones y
// Vistas), así ni pinta ni despacha (defecto 2 de B19).
func (m *Maquina) retirarLateralDeBarra(barra *VistaUI, botonObj uint32) {
	if botonObj == 0 {
		return
	}
	if barra != nil {
		barra.Subvistas = quitarDeSubvistas(barra.Subvistas, botonObj)
	}
	// Descuella y oculta la Vista independientemente de la barra
	// (condición B19 2ª ronda): con barra==nil (lateral pre-configurado
	// en un item aún no asignado) su Padre real también debe soltarlo.
	if bb, ok := m.HLE.Vistas[botonObj]; ok {
		if bb.Padre != 0 {
			if padreVista, ok2 := m.HLE.Vistas[bb.Padre]; ok2 {
				padreVista.Subvistas = quitarDeSubvistas(padreVista.Subvistas, botonObj)
			}
			bb.Padre = 0
		}
		bb.Oculto = true
	}
	if boton, ok := m.HLE.Botones[botonObj]; ok {
		boton.Oculto = true
	}
}

func (m *Maquina) despacharBotonUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva || len(m.HLE.Botones) == 0 {
		return false
	}
	objetos := make([]uint32, 0, len(m.HLE.Botones))
	for objeto := range m.HLE.Botones {
		objetos = append(objetos, objeto)
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		boton := m.HLE.Botones[objeto]
		if boton.Oculto || boton.Deshabilitado || boton.Target == 0 || boton.Accion == "" {
			// B91: deshabilitado se salta en este único hit-test de
			// ended (sin captura began propia en el modelo actual):
			// no bloquea a otro botón habilitado solapado, que el
			// bucle descendente alcanza a continuación.
			continue
		}
		if os.Getenv("IOS_DUMP_TOUCH") != "" {
			fmt.Fprintf(os.Stderr, "UICONTROL paso=%d desde=%s activo=%v toque=%v,%v boton=0x%X rect=%v,%v %vx%v accion=%q\n",
				m.Pasos, desde, m.EventoActivo, x, y, objeto, boton.X, boton.Y, boton.Ancho, boton.Alto, boton.Accion)
		}
		// B16: rect efectivo descontando scrolls ancestros + punto
		// dentro de todos sus viewports (mismo criterio que el switch).
		dx, dy, viewports := m.transformadaScrollHit(objeto)
		effX, effY := boton.X+dx, boton.Y+dy
		if x < effX || x > effX+boton.Ancho || y < effY || y > effY+boton.Alto {
			continue
		}
		fueraDeViewport := false
		for _, vp := range viewports {
			if x < vp[0] || x > vp[0]+vp[2] || y < vp[1] || y > vp[1]+vp[3] {
				fueraDeViewport = true
				break
			}
		}
		if fueraDeViewport {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			if os.Getenv("IOS_DUMP_TOUCH") != "" {
				fmt.Fprintf(os.Stderr, "UICONTROL-BLOQUEADO paso=%d toque=%v,%v boton=0x%X (jerarquia)\n",
					m.Pasos, x, y, objeto)
			}
			continue
		}
		clase := m.HLE.Instancias[boton.Target]
		imp := m.HLE.Metodos[clase][boton.Accion]
		if imp == 0 {
			continue
		}
		if m.iniciarEvento(imp, boton.Target, m.direccionCadena(boton.Accion), objeto, false) {
			m.HLE.EventosBucle++
			m.Diag.Evento("hle", fmt.Sprintf("UIControl %s -> IMP 0x%X (boton 0x%X)",
				boton.Accion, imp, objeto))
			return true
		}
	}
	return false
}

// despacharTabBarUIKit (B20): un toque terminado dentro del hueco
// efectivo de un item lo selecciona en exclusiva (y despacha
// tabBar:didSelectItem: al delegate si está modelado, estilo
// UIControl). Se llama DESPUÉS de despacharBotonUIKit y antes que el
// switch en ambos caminos (precedencia declarada Boton>TabBar>Switch).
// Reutiliza transformadaScrollHit/botonAlcanzable: mismo hit-test
// (scroll/oculto/ventana) que botones y switches.
func (m *Maquina) despacharTabBarUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva {
		return false
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITabBar" && len(v.TabItems) > 0 {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, barraObj := range objetos {
		barra := m.HLE.Vistas[barraObj]
		dx, dy, viewports := m.transformadaScrollHit(barraObj)
		effX, effY := barra.Rect[0]+dx, barra.Rect[1]+dy
		if x < effX || x > effX+barra.Rect[2] || y < effY || y > effY+barra.Rect[3] {
			continue
		}
		fueraDeViewport := false
		for _, vp := range viewports {
			if x < vp[0] || x > vp[0]+vp[2] || y < vp[1] || y > vp[1]+vp[3] {
				fueraDeViewport = true
				break
			}
		}
		if fueraDeViewport {
			continue
		}
		anchoHueco := barra.Rect[2] / float32(len(barra.TabItems))
		if anchoHueco <= 0 {
			continue
		}
		indice := int((x - effX) / anchoHueco)
		if indice < 0 {
			continue
		}
		if indice >= len(barra.TabItems) {
			// Borde derecho exacto (x == effX+ancho): cae en el último
			// hueco, no fuera de la barra (condición B20).
			indice = len(barra.TabItems) - 1
		}
		if !m.botonAlcanzable(barraObj, x, y) {
			continue
		}
		itemObj := barra.TabItems[indice]
		seleccionado := m.seleccionarTabItem(barra, itemObj)
		if !seleccionado {
			continue
		}
		// B85: si esta barra es la propia de un controller, su
		// selectedIndex refleja el segmento tocado (re-tap en el
		// mismo segmento deja el mismo índice: sin cambio).
		for _, ctrl := range m.HLE.TabCtrls {
			if ctrl.TabBarObj == barraObj {
				ctrl.Seleccionado = indice
			}
		}
		despachada := false
		if barra.TabDelegado != 0 {
			clase := m.HLE.Instancias[barra.TabDelegado]
			if imp := m.HLE.Metodos[clase]["tabBar:didSelectItem:"]; imp != 0 {
				if m.iniciarEvento4(imp, barra.TabDelegado, m.direccionCadena("tabBar:didSelectItem:"), barraObj, itemObj, false) {
					m.HLE.EventosBucle++
					despachada = true
				}
			}
		}
		m.Diag.Evento("hle", fmt.Sprintf("UITabBar 0x%X -> item 0x%X seleccionado (delegateDespachado=%v)", barraObj, itemObj, despachada))
		return true
	}
	return false
}

// despacharTablaUIKit (B21/B22): un toque terminado dentro de una fila
// visible la selecciona en exclusiva (su sección y fila) y consume el
// evento; en cabecera no selecciona ni consume.
// Tras botones y tab bar, antes que el switch (orden declarado).
// Rect efectivo y viewports vía transformadaScrollHit (scroll propio
// NO modelado: el desplazamiento lo aporta un UIScrollView ancestro);
// oculto/ventana vía botonAlcanzable. Con delegate registrado y IMP
// presente se despacha tableView:didSelectRowAtIndexPath: con un
// NSIndexPath modelado (0, fila); sin delegate la selección vale igual.
func (m *Maquina) despacharTablaUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva {
		return false
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UITableView" && (len(v.TablaFilas) > 0 || len(v.TablaSecciones) > 0) {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		dx, dy, viewports := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		fueraDeViewport := false
		for _, vp := range viewports {
			if x < vp[0] || x > vp[0]+vp[2] || y < vp[1] || y > vp[1]+vp[3] {
				fueraDeViewport = true
				break
			}
		}
		if fueraDeViewport {
			continue
		}
		// Localizar (sección, fila): en multi, cada sección empieza con
		// su cabecera (altoCabeceraTabla, no seleccionable); en simple,
		// una sola sección sin cabecera como en B21.
		secciones := vista.TablaSecciones
		if !vista.TablaMulti {
			secciones = []SeccionTabla{{Filas: vista.TablaFilas}}
		}
		relY := y - effY
		yCursor := float32(0)
		selSec, selFila := -1, -1
		for si, sec := range secciones {
			if vista.TablaMulti {
				if relY >= yCursor && relY < yCursor+altoCabeceraTabla {
					break // tocó cabecera: no selecciona ni consume
				}
				yCursor += altoCabeceraTabla
			}
			for fi := range sec.Filas {
				if relY >= yCursor && relY < yCursor+altoFilaTabla {
					selSec, selFila = si, fi
					break
				}
				yCursor += altoFilaTabla
			}
			if selFila >= 0 {
				break
			}
		}
		if selFila < 0 {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		vista.TablaSelSec = selSec
		vista.TablaSelFila = selFila
		fila := selFila
		despachada := false
		if vista.TablaDelegado != 0 {
			clase := m.HLE.Instancias[vista.TablaDelegado]
			if imp := m.HLE.Metodos[clase]["tableView:didSelectRowAtIndexPath:"]; imp != 0 {
				ip := m.HLE.obtenerIndexPath(selSec, fila)
				if m.iniciarEvento4(imp, vista.TablaDelegado, m.direccionCadena("tableView:didSelectRowAtIndexPath:"), objeto, ip, false) {
					m.HLE.EventosBucle++
					despachada = true
				}
			}
		}
		m.Diag.Evento("hle", fmt.Sprintf("UITableView 0x%X -> fila %d (delegateDespachado=%v)", objeto, fila, despachada))
		return true
	}
	return false
}

// despacharColeccionUIKit (B25/B26): un toque terminado dentro de una
// celda visible la selecciona en exclusiva (su sección e item) y
// consume el evento. Tras botones/tab bar/tabla y antes que el switch
// (orden declarado Boton>TabBar>Tabla>Coleccion>Switch).
// Rejilla derivada: columnas = ancho/80 (entero), celdas 80×80 sin
// huecos ENTRE celdas; cada sección empieza en una fila nueva (B26)
// y la zona tras la última celda de una sección (relleno de su última
// fila), la franja derecha sin columna completa y lo que haya por
// debajo de la última sección no seleccionan. Rect efectivo y
// viewports vía transformadaScrollHit (scroll propio NO modelado: lo
// aporta un UIScrollView ancestro); oculto/ventana/modal/nav vía
// botonAlcanzable. Con delegate y IMP se despacha
// collectionView:didSelectItemAtIndexPath: con el NSIndexPath modelado
// (sección, item); sin delegate la selección vale igual.
func (m *Maquina) despacharColeccionUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva {
		return false
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UICollectionView" && (len(v.ColeccionTitulos) > 0 || len(v.ColeccionSecciones) > 0) {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		dx, dy, viewports := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		fueraDeViewport := false
		for _, vp := range viewports {
			if x < vp[0] || x > vp[0]+vp[2] || y < vp[1] || y > vp[1]+vp[3] {
				fueraDeViewport = true
				break
			}
		}
		if fueraDeViewport {
			continue
		}
		cols := columnasColeccion(vista.Rect[2])
		if cols <= 0 {
			continue
		}
		relX, relY := x-effX, y-effY
		col := int(relX / anchoCeldaColeccion)
		filaGlobal := int(relY / altoCeldaColeccion)
		if col < 0 || col >= cols || filaGlobal < 0 {
			continue // franja derecha sin columna completa
		}
		// Localizar (sección, item): cada sección ocupa sus filas de
		// rejilla completas y la siguiente empieza en la fila nueva
		// (B26); en simple, una sola sección como en B25.
		secciones := vista.ColeccionSecciones
		if !vista.ColeccionMulti {
			secciones = [][]string{vista.ColeccionTitulos}
		}
		selSec, selItem := -1, -1
		restante := filaGlobal
		for si, sec := range secciones {
			filasSec := filasSeccionColeccion(len(sec), cols)
			if restante < filasSec {
				if item := restante*cols + col; item < len(sec) {
					selSec, selItem = si, item
				}
				break // relleno tras la última celda de la sección: hueco sin selección
			}
			restante -= filasSec
		}
		if selItem < 0 {
			continue // hueco entre secciones o bajo la última
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		vista.ColeccionSelSec = selSec
		vista.ColeccionSelItem = selItem
		despachada := false
		if vista.ColeccionDelegado != 0 {
			clase := m.HLE.Instancias[vista.ColeccionDelegado]
			if imp := m.HLE.Metodos[clase]["collectionView:didSelectItemAtIndexPath:"]; imp != 0 {
				ip := m.HLE.obtenerIndexPath(selSec, selItem)
				if m.iniciarEvento4(imp, vista.ColeccionDelegado, m.direccionCadena("collectionView:didSelectItemAtIndexPath:"), objeto, ip, false) {
					m.HLE.EventosBucle++
					despachada = true
				}
			}
		}
		m.Diag.Evento("hle", fmt.Sprintf("UICollectionView 0x%X -> sección %d item %d (delegateDespachado=%v)", objeto, selSec, selItem, despachada))
		return true
	}
	return false
}

// vistaNumericaControl (B32-condiciones; B51 añade UIProgressView):
// vista de un control numérico (UISlider/UIStepper/UIProgressView)
// para sus getters, creándola vía obtenerVista (con los defectos de
// nacimiento) si aún no existe Y la clase del receptor es una de las
// tres; para cualquier otra clase devuelve nil sin crear nada (los
// getters conservan su 0 histórico fuera de estos controles).
func (m *Maquina) vistaNumericaControl(receptor uint32, clase string) *VistaUI {
	if vista, ok := m.HLE.Vistas[receptor]; ok {
		return vista
	}
	if clase == "UISlider" || clase == "UIStepper" || clase == "UIProgressView" {
		return m.HLE.obtenerVista(receptor, clase)
	}
	return nil
}

// sliderCandidato (B30): UISlider alcanzable con el punto en su rect
// efectivo (descontados scrolls ancestros). Primero en orden descendente.
func (m *Maquina) sliderCandidato(x, y float32) uint32 {
	if !m.HLE.UIActiva {
		return 0
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UISlider" {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		if vista.SliderDeshabilitado {
			continue // B95: deshabilitado no es candidato (su began sigue la cadena normal)
		}
		dx, dy, _ := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		return objeto
	}
	return 0
}

// fraccionSlider (B30): fracción [0,1] del valor vigente en el rango
// efectivo (0 si el rango degenera).
func fraccionSlider(v *VistaUI) float32 {
	minv, maxv := v.SliderMinimo, v.sliderMaxEfectivo()
	if maxv <= minv {
		return 0
	}
	return minF32(maxF32((v.SliderValor-minv)/(maxv-minv), 0), 1)
}

// aplicarSliderDesdeX (B30) fija el valor desde la x del gesto:
// relativo si el began cayó sobre el thumb (valor = valorAlBegan +
// Δx/ancho·rango: un tap sobre el thumb no cambia el valor);
// absoluto en caso contrario (valor proporcional a la x en la pista,
// clamp en los extremos). Con cambio dispara valueChanged SOLO si
// desdeGestual (el gesto del usuario); programático nunca llega aquí.
func (m *Maquina) aplicarSliderDesdeX(objeto uint32, x float32, desdeGestual bool) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok || vista.Rect[2] <= 0 {
		return
	}
	if vista.SliderDeshabilitado {
		// B95: sin cambio de valor ni valueChanged (disable a
		// mitad de gesto incluido; el bloque ended limpia la captura).
		return
	}
	minv, maxv := vista.SliderMinimo, vista.sliderMaxEfectivo()
	var nuevo float32
	if m.sliderActivo && objeto == m.sliderObj && m.sliderRelativo {
		nuevo = m.sliderValor0 + (x-m.sliderX0)/vista.Rect[2]*(maxv-minv)
	} else {
		dx, _, _ := m.transformadaScrollHit(objeto)
		effX := vista.Rect[0] + dx
		frac := minF32(maxF32((x-effX)/vista.Rect[2], 0), 1)
		nuevo = minv + frac*(maxv-minv)
	}
	nuevo = vista.sliderClamado(nuevo)
	if nuevo == vista.SliderValor {
		return
	}
	vista.SliderValor = nuevo
	if desdeGestual {
		m.dispararValueChangedControl(objeto)
	}
}

// dispararValueChangedControl (B30/B32): target/action registrados por
// addTarget:action:forControlEvents: (máscara guardada; 0 = cualquier
// evento, declarado). Sin IMP registrado no hace nada (el valor ya
// quedó fijado por el gesto, sin crash).
func (m *Maquina) dispararValueChangedControl(objeto uint32) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok || vista.SliderTarget == 0 || vista.SliderAccion == "" {
		return
	}
	if vista.SliderEvento != 0 && vista.SliderEvento&4096 == 0 { // UIControlEventValueChanged = 1<<12
		return
	}
	clase := m.HLE.Instancias[vista.SliderTarget]
	if imp := m.HLE.Metodos[clase][vista.SliderAccion]; imp != 0 {
		if m.iniciarEvento(imp, vista.SliderTarget, m.direccionCadena(vista.SliderAccion), objeto, false) {
			m.HLE.EventosBucle++
			m.Diag.Evento("hle", fmt.Sprintf("control 0x%X valueChanged -> IMP 0x%X (valor=%.4g)", objeto, imp, vista.SliderValor))
		}
	}
}

// despacharSliderUIKit (B30): un toque terminado (sin began capturado)
// dentro de la pista fija el valor proporcional y, si cambia, dispara
// valueChanged. Precedencia declarada Boton>TabBar>Tabla>Coleccion>
// Slider>Stepper>Segmentado>Switch en ambos caminos.
func (m *Maquina) despacharSliderUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva {
		return false
	}
	objeto := m.sliderCandidato(x, y)
	if objeto == 0 {
		return false
	}
	m.aplicarSliderDesdeX(objeto, x, true)
	return true
}

// stepperCandidato (B32): UIStepper alcanzable con el punto en su
// rect efectivo. Primero en orden descendente.
func (m *Maquina) stepperCandidato(x, y float32) uint32 {
	if !m.HLE.UIActiva {
		return 0
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIStepper" {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		if vista.StepperDeshabilitado {
			continue // B97: deshabilitado no es candidato (su tap sigue la cadena normal)
		}
		dx, dy, _ := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		return objeto
	}
	return 0
}

// aplicarStepperDesdeX (B32) aplica UN paso según la mitad del ended:
// izquierda (−) resta stepValue, derecha (+) suma. Reparto declarado:
// el borde exacto x = rectX+ancho/2 pertenece a la mitad DERECHA (+).
// Sin wraps (defecto): clamp en min/max (en el extremo no hay cambio
// ni evento). Con wraps: envuelve módulo el rango efectivo.
// Dispara valueChanged SOLO si el valor cambia (gesto del usuario).
func (m *Maquina) aplicarStepperDesdeX(objeto uint32, x float32) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok {
		return
	}
	if vista.StepperDeshabilitado {
		// B97: sin cambio de valor ni valueChanged (disable a
		// mitad de gesto incluido; el bloque ended limpia la captura).
		return
	}
	dx, _, _ := m.transformadaScrollHit(objeto)
	effX := vista.Rect[0] + dx
	delta := vista.StepperPaso
	if x < effX+vista.Rect[2]/2 {
		delta = -delta
	}
	nuevo := vista.SliderValor + delta
	minv, maxv := vista.SliderMinimo, vista.sliderMaxEfectivo()
	if vista.StepperWraps && maxv > minv {
		// Declarado: al pasarse de un extremo envuelve al OTRO
		// extremo exacto (min si excede max, max si baja de min),
		// sin aritmética de módulo sobre el exceso.
		if nuevo > maxv {
			nuevo = minv
		} else if nuevo < minv {
			nuevo = maxv
		}
	} else {
		nuevo = vista.sliderClamado(nuevo)
	}
	if nuevo == vista.SliderValor {
		return
	}
	vista.SliderValor = nuevo
	m.dispararValueChangedControl(objeto)
}

// despacharStepperUIKit (B32): un toque terminado (sin began capturado)
// dentro del rect aplica un paso según su mitad. Precedencia declarada
// Boton>TabBar>Tabla>Coleccion>Slider>Stepper>Segmentado>Switch.
func (m *Maquina) despacharStepperUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva {
		return false
	}
	objeto := m.stepperCandidato(x, y)
	if objeto == 0 {
		return false
	}
	m.aplicarStepperDesdeX(objeto, x)
	return true
}

// segmentadoCandidato (B33): UISegmentedControl alcanzable con el
// punto en su rect efectivo. Primero en orden descendente.
func (m *Maquina) segmentadoCandidato(x, y float32) uint32 {
	if !m.HLE.UIActiva {
		return 0
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UISegmentedControl" && len(v.SegmentoTitulos) > 0 {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		if vista.SegmentoDeshabilitado {
			continue // B99: deshabilitado no es candidato (su tap sigue la cadena normal)
		}
		dx, dy, _ := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		return objeto
	}
	return 0
}

// aplicarSegmentadoDesdeX (B33) selecciona el segmento del ended
// (reparto entero ancho/n; la franja derecha sin segmento completo
// no selecciona). Solo dispara valueChanged si el índice CAMBIA (un
// tap en el ya seleccionado no redispara).
//
// Guarda de Y (condición B33-1): el ended debe caer también en Y
// dentro del rect EFECTIVO (descontado el scroll ancestro, espejo
// de segmentadoCandidato) y dentro de todos los viewports de esos
// scroll; fuera no aplica nada aunque la X caiga en un segmento.
func (m *Maquina) aplicarSegmentadoDesdeX(objeto uint32, x, y float32) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok {
		return
	}
	if vista.SegmentoDeshabilitado {
		// B99: sin cambio de selección ni valueChanged (disable a
		// mitad de gesto incluido; el despachador limpia la captura).
		return
	}
	segW := anchoSegmento(vista)
	if segW <= 0 {
		return
	}
	dx, dy, viewports := m.transformadaScrollHit(objeto)
	effY := vista.Rect[1] + dy
	if y < effY || y > effY+vista.Rect[3] {
		return // ended fuera del rect efectivo en Y
	}
	for _, vp := range viewports {
		if y < vp[1] || y > vp[1]+vp[3] {
			return // en el rect pero fuera del viewport del scroll ancestro
		}
	}
	rel := x - (vista.Rect[0] + dx)
	if rel < 0 || rel >= segW*float32(len(vista.SegmentoTitulos)) {
		return // fuera de los segmentos (incl. franja resto)
	}
	indice := int(rel / segW)
	if indice == vista.SegmentoSeleccionado {
		return
	}
	vista.SegmentoSeleccionado = indice
	m.dispararValueChangedControl(objeto)
}

// despacharSegmentadoUIKit (B33): un toque terminado SOLO aplica si
// un began capturó ESTE control (guarda de tracking, condición
// B33-2): el ended suelto del segmentado NO muta por diseño, a
// diferencia del slider/stepper (su ended suelto sí muta, B30/B32
// fijado). La guarda está acotada a este despachador: ningún otro
// control la comparte. Precedencia declarada
// Boton>TabBar>Tabla>Coleccion>Slider>Stepper>Segmentado>Picker>Switch.
//
// Al consumir limpia la captura (condición B33 incierto nº5): el
// camino directo ya lo hacía en su intercept; este despachador es el
// que usaría el camino idle, así que sin esta limpieza un ended
// posterior aplicaría con el tracking rancio. El latch ToquesUIKit
// de la captura (B27-condición) además hace que el idle real ni
// llegue aquí con un gesto en curso; la limpieza cierra el hueco
// también por construcción.
func (m *Maquina) despacharSegmentadoUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva || !m.segmentadoActivo {
		return false
	}
	objeto := m.segmentadoCandidato(x, y)
	if objeto == 0 || objeto != m.segmentadoObj {
		return false
	}
	m.segmentadoActivo = false
	m.segmentadoObj = 0
	m.aplicarSegmentadoDesdeX(objeto, x, y)
	return true
}

// pageCandidato (B66): UIPageControl alcanzable con el punto en su
// rect efectivo. Primero en orden descendente.
func (m *Maquina) pageCandidato(x, y float32) uint32 {
	if !m.HLE.UIActiva {
		return 0
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIPageControl" {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		if vista.PaginaDeshabilitado {
			continue // B101: deshabilitado no es candidato (su tap sigue la cadena normal)
		}
		dx, dy, _ := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		return objeto
	}
	return 0
}

// aplicarPaginaDesdeXY (B66): el ended aplica ±1 según SU mitad
// (borde exacto x=mitad pertenece a la DERECHA, declarado espejo
// del stepper); con topes en [0,páginas-1] SIN envolver. Guarda de
// Y espejo del segmentado (B33-1): el ended debe caer en Y dentro
// del rect efectivo y de los viewports del scroll ancestro. Guarda
// de X espejo del segmentado (condición B66 bloqueante): el ended
// fuera del rect efectivo en X (rel<0 o rel>ancho) tampoco aplica
// ni despacha, en ambos bordes. Solo dispara valueChanged si la
// página CAMBIA (en el extremo el toque no cambia ni despacha).
// Con 0 páginas nada aplica.
func (m *Maquina) aplicarPaginaDesdeXY(objeto uint32, x, y float32) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok || vista.Paginas <= 0 {
		return
	}
	if vista.PaginaDeshabilitado {
		// B101: sin cambio de página ni valueChanged (disable a
		// mitad de gesto incluido; el despachador limpia la captura).
		return
	}
	dx, dy, viewports := m.transformadaScrollHit(objeto)
	effY := vista.Rect[1] + dy
	if y < effY || y > effY+vista.Rect[3] {
		return
	}
	for _, vp := range viewports {
		if y < vp[1] || y > vp[1]+vp[3] {
			return
		}
	}
	rel := x - (vista.Rect[0] + dx)
	if rel < 0 || rel > vista.Rect[2] {
		return // ended fuera del rect efectivo en X (condición B66)
	}
	delta := -1
	if x >= vista.Rect[0]+dx+vista.Rect[2]/2 {
		delta = 1
	}
	nueva := vista.PaginaActual + delta
	if nueva < 0 {
		nueva = 0
	} else if nueva > vista.Paginas-1 {
		nueva = vista.Paginas - 1
	}
	if nueva == vista.PaginaActual {
		return
	}
	vista.PaginaActual = nueva
	m.dispararValueChangedControl(objeto)
}

// despacharPaginaUIKit (B66): un toque terminado SOLO aplica si un
// began capturó ESTE page control (tracking, como el segmentado
// B33-2): el ended suelto NO muta por diseño. Precedencia declarada
// Boton>TabBar>Tabla>Coleccion>Slider>Stepper>Segmentado>Picker>
// PageControl>Alerta>Switch. Al consumir limpia la captura
// (espejo del segmentado, B33 incierto nº5).
func (m *Maquina) despacharPaginaUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva || !m.paginaActivo {
		return false
	}
	objeto := m.pageCandidato(x, y)
	if objeto == 0 || objeto != m.paginaObj {
		return false
	}
	m.paginaActivo = false
	m.paginaObj = 0
	m.aplicarPaginaDesdeXY(objeto, x, y)
	return true
}

// navItemCandidato (B83): item lateral de una UINavigationBar
// alcanzable con el punto en su zona. Zonas DECLARADAS por slot
// fijo anchoSlotNav (60, el de B19) desde cada borde del rect
// efectivo: izquierda rel < anchoSlotNav, derecha
// rel >= anchoRect-anchoSlotNav; el centro (título) no es
// candidato y sin item en la zona tampoco. Primero por objeto
// descendente, como los demás candidatos.
func (m *Maquina) navItemCandidato(x, y float32) (uint32, uint32, bool) {
	if !m.HLE.UIActiva {
		return 0, 0, false
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UINavigationBar" {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		dx, dy, _ := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		rel := x - effX
		if rel < anchoSlotNav {
			if vista.NavBarItemIzq != 0 {
				if it, ok := m.HLE.ItemsBarra[vista.NavBarItemIzq]; ok && !it.Habilitado {
					continue // B89: item deshabilitado no captura began
				}
				return objeto, vista.NavBarItemIzq, true
			}
			continue
		}
		if rel >= vista.Rect[2]-anchoSlotNav {
			if vista.NavBarItemDer != 0 {
				if it, ok := m.HLE.ItemsBarra[vista.NavBarItemDer]; ok && !it.Habilitado {
					continue // B89: ídem en la zona derecha
				}
				return objeto, vista.NavBarItemDer, false
			}
		}
	}
	return 0, 0, false
}

// aplicarNavItemDesdeXY (B83): el ended despacha la acción del
// item solo si cae en la MISMA zona capturada en began
// (tracking-gated estricto, declarado). Item sin acción o sin
// IMP: nada despacha (declarado). El target es el propio item
// (superficie B68), espejo de aplicarToolbarDesdeXY.
func (m *Maquina) aplicarNavItemDesdeXY(barObj, itemObj uint32, esIzq bool, x, y float32) {
	vista, ok := m.HLE.Vistas[barObj]
	if !ok {
		return
	}
	dx, dy, viewports := m.transformadaScrollHit(barObj)
	effY := vista.Rect[1] + dy
	if y < effY || y > effY+vista.Rect[3] {
		return
	}
	for _, vp := range viewports {
		if y < vp[1] || y > vp[1]+vp[3] {
			return
		}
	}
	rel := x - (vista.Rect[0] + dx)
	if rel < 0 || rel > vista.Rect[2] {
		return
	}
	if esIzq && rel >= anchoSlotNav {
		return // ended fuera de la zona izquierda capturada
	}
	if !esIzq && rel < vista.Rect[2]-anchoSlotNav {
		return // ended fuera de la zona derecha capturada
	}
	item := m.HLE.ItemsBarra[itemObj]
	if item == nil || item.Accion == "" || !item.Habilitado {
		return // sin acción o deshabilitado (B89): la zona no despacha nada
	}
	clase := m.HLE.Instancias[itemObj]
	if imp := m.HLE.Metodos[clase][item.Accion]; imp != 0 {
		if m.iniciarEvento(imp, itemObj, m.direccionCadena(item.Accion), itemObj, false) {
			m.HLE.EventosBucle++
			lado := "derecho"
			if esIzq {
				lado = "izquierdo"
			}
			m.Diag.Evento("hle", fmt.Sprintf("UINavigationBar 0x%X item %s 0x%X (%q) acción -> IMP 0x%X", barObj, lado, itemObj, item.Accion, imp))
		}
	}
}

// despacharNavItemUIKit (B83): camino idle espejo de la toolbar:
// solo aplica con la captura de began viva (tracking-gated).
func (m *Maquina) despacharNavItemUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva || !m.navItemActivo {
		return false
	}
	barObj, itemObj, esIzq := m.navItemBar, m.navItemObj, m.navItemEsIzq
	m.navItemActivo = false
	m.navItemBar = 0
	m.navItemObj = 0
	m.aplicarNavItemDesdeXY(barObj, itemObj, esIzq, x, y)
	return true
}

// toolbarCandidato (B68): UIToolbar alcanzable con el punto en su
// rect efectivo. Primero en orden descendente.
func (m *Maquina) toolbarCandidato(x, y float32) uint32 {
	if !m.HLE.UIActiva {
		return 0
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIToolbar" {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		dx, dy, _ := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		if len(vista.ToolbarItems) > 0 {
			// B89: el segmento tocado deshabilitado no captura began
			// (su tap sigue la cadena normal); el vecino habilitado sí.
			segW := float32(int(vista.Rect[2]) / len(vista.ToolbarItems))
			if segW > 0 {
				indice := int((x - effX) / segW)
				if indice > len(vista.ToolbarItems)-1 {
					indice = len(vista.ToolbarItems) - 1
				}
				if indice >= 0 {
					if it, ok := m.HLE.ItemsBarra[vista.ToolbarItems[indice]]; ok && !it.Habilitado {
						continue
					}
				}
			}
		}
		return objeto
	}
	return 0
}

// aplicarToolbarDesdeXY (B68): el ended despacha la acción del item
// de SU segmento (reparto entero ancho/n como el segmentado; el
// ÚLTIMO absorbe el resto —índice clampado a n−1—, declarado).
// Guardas espejo del segmentado/page control: Y dentro del rect
// efectivo y de los viewports del scroll, y X dentro del rect
// (rel<0 o rel>ancho no aplica, condición B66). Item sin acción o
// sin IMP: nada despacha (declarado). El target es el propio item
// (superficie declarada B68).
func (m *Maquina) aplicarToolbarDesdeXY(objeto uint32, x, y float32) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok || len(vista.ToolbarItems) == 0 {
		return
	}
	dx, dy, viewports := m.transformadaScrollHit(objeto)
	effY := vista.Rect[1] + dy
	if y < effY || y > effY+vista.Rect[3] {
		return
	}
	for _, vp := range viewports {
		if y < vp[1] || y > vp[1]+vp[3] {
			return
		}
	}
	rel := x - (vista.Rect[0] + dx)
	if rel < 0 || rel > vista.Rect[2] {
		return
	}
	segW := float32(int(vista.Rect[2]) / len(vista.ToolbarItems))
	if segW <= 0 {
		return
	}
	indice := int(rel / segW)
	if indice > len(vista.ToolbarItems)-1 {
		indice = len(vista.ToolbarItems) - 1
	}
	itemObj := vista.ToolbarItems[indice]
	item := m.HLE.ItemsBarra[itemObj]
	if item == nil || item.Accion == "" || !item.Habilitado {
		return // sin acción o deshabilitado (B89): el tap no despacha nada
	}
	clase := m.HLE.Instancias[itemObj]
	if imp := m.HLE.Metodos[clase][item.Accion]; imp != 0 {
		if m.iniciarEvento(imp, itemObj, m.direccionCadena(item.Accion), itemObj, false) {
			m.HLE.EventosBucle++
			m.Diag.Evento("hle", fmt.Sprintf("UIToolbar 0x%X item %d (%q) acción -> IMP 0x%X", objeto, indice, item.Accion, imp))
		}
	}
}

// despacharToolbarUIKit (B68): un toque terminado SOLO aplica si un
// began capturó ESTA toolbar (tracking, como segmentado/page
// control). Precedencia declarada
// Boton>TabBar>Tabla>Coleccion>Slider>Stepper>Segmentado>Picker>
// PageControl>Toolbar>Alerta>Switch. Al consumir limpia la captura
// (espejo de B33 incierto nº5).
func (m *Maquina) despacharToolbarUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva || !m.toolbarActivo {
		return false
	}
	objeto := m.toolbarCandidato(x, y)
	if objeto == 0 || objeto != m.toolbarObj {
		return false
	}
	m.toolbarActivo = false
	m.toolbarObj = 0
	m.aplicarToolbarDesdeXY(objeto, x, y)
	return true
}

// normalizarSeleccionPicker (B35) deja PickerSeleccion con un hueco
// por componente (creando −1 donde falte) y resetea a −1 las
// selecciones fuera de rango de su componente.
func (m *Maquina) normalizarSeleccionPicker(vista *VistaUI) {
	if len(vista.PickerSeleccion) != len(vista.PickerComponentes) {
		seleccion := make([]int, len(vista.PickerComponentes))
		for i := range seleccion {
			seleccion[i] = -1
			if i < len(vista.PickerSeleccion) {
				seleccion[i] = vista.PickerSeleccion[i]
			}
		}
		vista.PickerSeleccion = seleccion
	}
	for i, fila := range vista.PickerSeleccion {
		if fila < 0 || fila >= len(vista.PickerComponentes[i]) {
			vista.PickerSeleccion[i] = -1
		}
	}
}

// pickerCandidato (B35): UIPickerView alcanzable con el punto en su
// rect efectivo. Primero en orden descendente.
func (m *Maquina) pickerCandidato(x, y float32) uint32 {
	if !m.HLE.UIActiva {
		return 0
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UIPickerView" && len(v.PickerComponentes) > 0 {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		if vista.PickerDeshabilitado {
			continue // B105: deshabilitado no es candidato (su tap sigue la cadena normal)
		}
		dx, dy, _ := m.transformadaScrollHit(objeto)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		return objeto
	}
	return 0
}

// aplicarPickerDesdeXY (B35) fija la selección del ended por
// componente (ancho entero por columna, franja resto sin componente)
// y fila (altoFilaPicker desde el borde efectivo), exigiendo la Y
// dentro del rect efectivo y de los viewports de scroll (guarda
// B33-condiciones). Solo dispara el delegate si la fila CAMBIA.
func (m *Maquina) aplicarPickerDesdeXY(objeto uint32, x, y float32) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok || len(vista.PickerComponentes) == 0 {
		return
	}
	if vista.PickerDeshabilitado {
		// B105: sin selección ni didSelectRow: (disable a mitad
		// de gesto incluido; el despachador limpia la captura).
		return
	}
	dx, dy, viewports := m.transformadaScrollHit(objeto)
	effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
	if y < effY || y > effY+vista.Rect[3] {
		return
	}
	for _, vp := range viewports {
		if y < vp[1] || y > vp[1]+vp[3] {
			return
		}
	}
	anchoComp := anchoComponentePicker(vista.Rect[2], len(vista.PickerComponentes))
	if anchoComp <= 0 {
		return
	}
	relX := x - effX
	componente := int(relX / anchoComp)
	if componente < 0 || componente >= len(vista.PickerComponentes) {
		return // fuera o franja resto sin componente completo
	}
	fila := int((y - effY) / altoFilaPicker)
	if fila < 0 || fila >= len(vista.PickerComponentes[componente]) {
		return // bajo la última fila del componente
	}
	m.normalizarSeleccionPicker(vista)
	if vista.PickerSeleccion[componente] == fila {
		return // ya seleccionada: sin redisparo
	}
	vista.PickerSeleccion[componente] = fila
	m.dispararPickerDidSelect(objeto, fila, componente)
}

// dispararBuscadorDidChange (B56): searchBar:textDidChange: SOLO
// tras una edición real (insertText:/deleteBackward:) de una
// UISearchBar, y solo con IMP registrado. Args: r2=searchbar,
// r3=TextoPtr vigente (ya resincronizado por la edición). El
// setText: programático nunca pasa por aquí (declarado UIKit).
func (m *Maquina) dispararBuscadorDidChange(objeto uint32) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok || vista.BuscadorDelegado == 0 {
		return
	}
	clase := m.HLE.Instancias[vista.BuscadorDelegado]
	imp := m.HLE.Metodos[clase]["searchBar:textDidChange:"]
	if imp == 0 {
		return
	}
	if m.iniciarEvento4(imp, vista.BuscadorDelegado, m.direccionCadena("searchBar:textDidChange:"), objeto, vista.TextoPtr, false) {
		m.HLE.EventosBucle++
		m.Diag.Evento("hle", fmt.Sprintf("UISearchBar 0x%X textDidChange: -> IMP 0x%X", objeto, imp))
	}
}

// dispararPickerDidSelect (B35): pickerView:didSelectRow:inComponent:
// solo con IMP registrado. Args: r2=picker, r3=fila y componente en
// [sp] (quinto argumento AAPCS: se escribe tras fijar SP en el
// evento, antes de que el IMP lea la pila).
func (m *Maquina) dispararPickerDidSelect(objeto uint32, fila, componente int) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok || vista.PickerDelegado == 0 {
		return
	}
	clase := m.HLE.Instancias[vista.PickerDelegado]
	imp := m.HLE.Metodos[clase]["pickerView:didSelectRow:inComponent:"]
	if imp == 0 {
		return
	}
	if m.iniciarEvento4(imp, vista.PickerDelegado, m.direccionCadena("pickerView:didSelectRow:inComponent:"), objeto, uint32(fila), false) {
		m.Memoria.Escribir32(m.Registros.R[13], uint32(componente))
		m.HLE.EventosBucle++
		m.Diag.Evento("hle", fmt.Sprintf("UIPickerView 0x%X didSelectRow:%d inComponent:%d -> IMP 0x%X", objeto, fila, componente, imp))
	}
}

// despacharPickerUIKit (B35): un toque terminado SOLO aplica si un
// began capturó ESTE picker (tracking, como el segmentado B33-2).
// Precedencia declarada Boton>TabBar>Tabla>Coleccion>Slider>Stepper>
// Segmentado>Picker>Switch. Al consumir limpia la captura (espejo
// del camino directo, B33 incierto nº5).
func (m *Maquina) despacharPickerUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva || !m.pickerActivo {
		return false
	}
	objeto := m.pickerCandidato(x, y)
	if objeto == 0 || objeto != m.pickerObj {
		return false
	}
	m.pickerActivo = false
	m.pickerObj = 0
	m.aplicarPickerDesdeXY(objeto, x, y)
	return true
}

// alertaCtrlDe (B36) devuelve (creándolo si falta o cambia el
// objeto) el modelo de alerta del receptor.
func (m *Maquina) alertaCtrlDe(objeto uint32) *AlertaCtrlUI {
	if m.HLE.AlertaCtrl == nil || m.HLE.AlertaCtrl.Objeto != objeto {
		m.HLE.AlertaCtrl = &AlertaCtrlUI{Objeto: objeto}
	}
	return m.HLE.AlertaCtrl
}

// indiceBotonAlerta (B36): índice de botón cuya banda contiene (x,y)
// en la caja centrada de la alerta presentada, o -1 (fuera de los
// botones: título/mensaje, franja resto o fuera de la caja).
func (m *Maquina) indiceBotonAlerta(objeto uint32, x, y float32) int {
	ctrl := m.HLE.AlertaCtrl
	if ctrl == nil || ctrl.Objeto != objeto || len(ctrl.Botones) == 0 {
		return -1
	}
	vista, ok := m.HLE.Vistas[objeto]
	if !ok {
		return -1
	}
	caja := cajaAlerta(vista, m.HLE.BoundsPantalla())
	if caja[2] <= 0 || caja[3] <= 0 {
		return -1
	}
	botY0 := caja[1] + caja[3] - alertaBotonesMargI - alertaBotonesAlto
	if y < botY0 || y > botY0+alertaBotonesAlto {
		return -1
	}
	segW := float32(int(caja[2]) / len(ctrl.Botones))
	if segW <= 0 {
		return -1
	}
	rel := x - caja[0]
	if rel < 0 || rel >= segW*float32(len(ctrl.Botones)) {
		return -1
	}
	return int(rel / segW)
}

// alertaCandidata (B36): la alerta presentada cuyo botón contiene el
// punto (0 si ninguna). Exige estar en la pila modal: sin presentar
// no hay gesto posible.
func (m *Maquina) alertaCandidata(x, y float32) uint32 {
	ctrl := m.HLE.AlertaCtrl
	if ctrl == nil {
		return 0
	}
	presentada := false
	for _, mp := range m.HLE.ModalPila {
		if mp.Presentado == ctrl.Objeto {
			presentada = true
		}
	}
	if !presentada {
		return 0
	}
	if m.indiceBotonAlerta(ctrl.Objeto, x, y) < 0 {
		return 0
	}
	return ctrl.Objeto
}

// aplicarAlertaDesdeXY (B36) ejecuta el toque sobre un botón de la
// alerta: despacha su acción al delegate si hay IMP (sin IMP el
// toque descarta igualmente) y descarta la alerta de la pila modal.
// Fuera de los botones no hace nada (una alerta de acción no se
// descarta tocando fuera — declarado).
func (m *Maquina) aplicarAlertaDesdeXY(objeto uint32, x, y float32) {
	ctrl := m.HLE.AlertaCtrl
	if ctrl == nil || ctrl.Objeto != objeto {
		return
	}
	indice := m.indiceBotonAlerta(objeto, x, y)
	if indice < 0 {
		return
	}
	accion := ctrl.Botones[indice].Accion
	if ctrl.Delegado != 0 && accion != "" {
		clase := m.HLE.Instancias[ctrl.Delegado]
		if imp := m.HLE.Metodos[clase][accion]; imp != 0 {
			if m.iniciarEvento4(imp, ctrl.Delegado, m.direccionCadena(accion), objeto, uint32(indice), false) {
				m.HLE.EventosBucle++
				m.Diag.Evento("hle", fmt.Sprintf("UIAlertController 0x%X botón %d (%s) -> IMP 0x%X", objeto, indice, accion, imp))
			}
		}
	}
	// Dismiss: retirar la alerta (y lo apilado encima) de la pila.
	for i, mp := range m.HLE.ModalPila {
		if mp.Presentado == objeto {
			m.HLE.ModalPila = m.HLE.ModalPila[:i]
			m.Diag.Evento("hle", fmt.Sprintf("UIAlertController 0x%X descartada tras botón %d", objeto, indice))
			break
		}
	}
}

// despacharAlertaUIKit (B36): un toque terminado SOLO aplica si un
// began capturó la alerta (tracking como el segmentado). Al consumir
// limpia la captura (espejo B33 incierto nº5). Precedencia: la
// captura en began va la primera de todos los controles (sus
// botones ganan a lo subyacente); en la cadena de ended queda tras
// el picker y antes del switch.
func (m *Maquina) despacharAlertaUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva || !m.alertaActivo {
		return false
	}
	objeto := m.alertaCandidata(x, y)
	if objeto == 0 || objeto != m.alertaObj {
		return false
	}
	m.alertaActivo = false
	m.alertaObj = 0
	m.aplicarAlertaDesdeXY(objeto, x, y)
	return true
}

// panRecogDe (B42; B70: nace Habilitado=true para todos los tipos)
// devuelve (creándolo si falta) el recognizer de un objeto.
func (m *Maquina) panRecogDe(objeto uint32) *PanRecogUI {
	if m.HLE.PanRecogs == nil {
		m.HLE.PanRecogs = make(map[uint32]*PanRecogUI)
	}
	if recog, ok := m.HLE.PanRecogs[objeto]; ok {
		return recog
	}
	recog := &PanRecogUI{Objeto: objeto, Estado: gestoPosible, Habilitado: true, CancelaTouches: true}
	m.HLE.PanRecogs[objeto] = recog
	return recog
}

// puntoEnBandaEdge (B62): el punto cae en la banda de 20 pt
// (inclusiva) junto a algún borde CONFIGURADO del rect efectivo de
// la vista adjunta. Máscara 0 ⇒ ninguna banda (defecto declarado).
func puntoEnBandaEdge(recog *PanRecogUI, effX, effY, ancho, alto, x, y float32) bool {
	b := recog.Bordes
	if b&bordeIzq != 0 && x <= effX+anchoBandaEdgePanPuntos {
		return true
	}
	if b&bordeDer != 0 && x >= effX+ancho-anchoBandaEdgePanPuntos {
		return true
	}
	if b&bordeArr != 0 && y <= effY+anchoBandaEdgePanPuntos {
		return true
	}
	if b&bordeAbj != 0 && y >= effY+alto-anchoBandaEdgePanPuntos {
		return true
	}
	return false
}

// panRecogCandidato (B42): recognizer adjunto a una vista cuyo rect
// efectivo contiene el punto y es alcanzable. Primero por objeto
// descendente (determinista si hay varios sobre la misma zona).
func (m *Maquina) panRecogCandidato(x, y float32) uint32 {
	if !m.HLE.UIActiva {
		return 0
	}
	objetos := make([]uint32, 0)
	for obj, recog := range m.HLE.PanRecogs {
		if recog.Vista != 0 {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vistaObj := m.HLE.PanRecogs[objeto].Vista
		vista, ok := m.HLE.Vistas[vistaObj]
		if !ok {
			continue
		}
		dx, dy, _ := m.transformadaScrollHit(vistaObj)
		effX, effY := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < effX || x > effX+vista.Rect[2] || y < effY || y > effY+vista.Rect[3] {
			continue
		}
		if recog := m.HLE.PanRecogs[objeto]; recog.EsEdgePan &&
			!puntoEnBandaEdge(recog, effX, effY, vista.Rect[2], vista.Rect[3], x, y) {
			continue // B62: fuera de su banda configurada no es candidato (sigue otro o el camino normal)
		}
		if !m.HLE.PanRecogs[objeto].Habilitado {
			continue // B70: deshabilitado no captura ni bloquea a otro habilitado menor
		}
		if !m.botonAlcanzable(vistaObj, x, y) {
			continue
		}
		return objeto
	}
	return 0
}

// direccionSwipe (B49): descompone el desplazamiento por eje
// dominante (empate |dx|=|dy|: horizontal) y devuelve la dirección
// (máscara UIKit), el desplazamiento longitudinal (eje dominante)
// y el transversal. En coordenadas de pantalla: dx>0 Right,
// dx<0 Left, dy<0 Up, dy>0 Down.
func direccionSwipe(dx, dy float32) (dir uint32, longitudinal, transversal float32) {
	abs := func(v float32) float32 {
		if v < 0 {
			return -v
		}
		return v
	}
	if abs(dx) >= abs(dy) {
		dir = swipeDirRight
		if dx < 0 {
			dir = swipeDirLeft
		}
		return dir, abs(dx), abs(dy)
	}
	dir = swipeDirDown
	if dy < 0 {
		dir = swipeDirUp
	}
	return dir, abs(dy), abs(dx)
}

// despacharPanRecog (B42): fija el snapshot de translation desde el
// punto actual y, si hay target/acción con IMP, lo despacha con el
// recognizer en r2 (la translation ya quedó fijada ANTES del salto:
// legible desde el callback vía translationInView:).
// repartirStackView (B81): reparte el rect del stack entre sus
// arranged subviews EN ORDEN por franjas. Vertical (eje 0): cada
// subview ocupa ancho completo y alto = (alto − spacing×(n−1))/n
// en división entera empezando en rect.y, resto entero al último
// (espejo B68); horizontal (eje 1) análogo por anchura desde
// rect.x. Sin espacio (spacing×(n−1) ≥ dimensión): tamaños a 0
// (semántica declarada). Sin arranged subviews: sin efecto. Se
// recalcula al añadir una arranged y en setters axis/spacing/
// frame del stack (única semántica declarada, fijada por test).
func (m *Maquina) repartirStackView(objeto uint32) {
	vista, ok := m.HLE.Vistas[objeto]
	if !ok || vista.Clase != "UIStackView" {
		return
	}
	n := len(vista.StackArranged)
	if n == 0 {
		return
	}
	espaciado := float32(vista.EspaciadoStack)
	if espaciado < 0 {
		espaciado = 0
	}
	horizontal := vista.EjeStack == 1
	dim := vista.Rect[3]
	if horizontal {
		dim = vista.Rect[2]
	}
	disp := dim - espaciado*float32(n-1)
	if disp < 0 {
		disp = 0
	}
	base := float32(int(disp) / n)
	ultimo := disp - base*float32(n-1)
	pos := vista.Rect[1]
	if horizontal {
		pos = vista.Rect[0]
	}
	for i, subObj := range vista.StackArranged {
		sub := m.HLE.Vistas[subObj]
		if sub == nil {
			continue
		}
		tam := base
		if i == n-1 {
			tam = ultimo
		}
		if horizontal {
			sub.Rect = [4]float32{pos, vista.Rect[1], tam, vista.Rect[3]}
		} else {
			sub.Rect = [4]float32{vista.Rect[0], pos, vista.Rect[2], tam}
		}
		pos += tam + espaciado
	}
}

func (m *Maquina) despacharPanRecog(objeto uint32, x, y float32, nuevoEstado int) {
	recog := m.panRecogDe(objeto)
	recog.TransX = x - recog.OrigenX
	recog.TransY = y - recog.OrigenY
	recog.Estado = nuevoEstado
	if recog.Target == 0 || recog.Accion == "" {
		return
	}
	clase := m.HLE.Instancias[recog.Target]
	if imp := m.HLE.Metodos[clase][recog.Accion]; imp != 0 {
		if m.iniciarEvento(imp, recog.Target, m.direccionCadena(recog.Accion), objeto, false) {
			m.HLE.EventosBucle++
			nombreRecog := "UIPanGestureRecognizer"
			if recog.EsTap {
				nombreRecog = "UITapGestureRecognizer"
			} else if recog.EsLongPress {
				nombreRecog = "UILongPressGestureRecognizer"
			} else if recog.EsSwipe {
				nombreRecog = "UISwipeGestureRecognizer"
			} else if recog.EsPinch {
				nombreRecog = "UIPinchGestureRecognizer"
			} else if recog.EsRotation {
				nombreRecog = "UIRotationGestureRecognizer"
			} else if recog.EsEdgePan {
				nombreRecog = "UIScreenEdgePanGestureRecognizer"
			} else if recog.EsPress {
				nombreRecog = "UIPressGestureRecognizer"
			}
			m.Diag.Evento("hle", fmt.Sprintf("%s 0x%X estado=%d translation=%.0f,%.0f -> IMP 0x%X", nombreRecog, objeto, nuevoEstado, recog.TransX, recog.TransY, imp))
		}
	}
}

// despacharSwitchUIKit (B15): un toque terminado dentro del rect
// efectivo de un UISwitch lo alterna (on<->off) y consume el evento.
// Se llama DESPUÉS de despacharBotonUIKit en ambos caminos: un botón
// solapado sobre el switch gana el toque (precedencia fijada por test).
// El rect efectivo descuenta los contentOffset de los UIScrollView
// ancestros (como el pintado) y el punto debe caer además dentro de
// la intersección de los viewports de TODOS esos scroll (espejo del
// clip del pintor, B13-condiciones: sin esto, la zona invisible fuera
// del viewport alternaría el switch). Oculto efectivo y ventana clave
// se respetan vía botonAlcanzable. Si hay target/action modelados se
// despachan tras alternar, estilo UIControl; sin IMP el toggle vale
// igual (el consumo no depende de la acción).
func (m *Maquina) despacharSwitchUIKit(x, y float32, desde string) bool {
	if !m.HLE.UIActiva {
		return false
	}
	objetos := make([]uint32, 0)
	for obj, v := range m.HLE.Vistas {
		if v.Clase == "UISwitch" {
			objetos = append(objetos, obj)
		}
	}
	sort.Slice(objetos, func(a, b int) bool { return objetos[a] > objetos[b] })
	for _, objeto := range objetos {
		vista := m.HLE.Vistas[objeto]
		// Desplazamiento y viewports de scrolls ancestros (helper común B16).
		dx, dy, viewports := m.transformadaScrollHit(objeto)
		rx, ry := vista.Rect[0]+dx, vista.Rect[1]+dy
		if x < rx || x > rx+vista.Rect[2] || y < ry || y > ry+vista.Rect[3] {
			continue
		}
		fueraDeViewport := false
		for _, vp := range viewports {
			if x < vp[0] || x > vp[0]+vp[2] || y < vp[1] || y > vp[1]+vp[3] {
				fueraDeViewport = true
				break
			}
		}
		if fueraDeViewport {
			continue
		}
		if !m.botonAlcanzable(objeto, x, y) {
			continue
		}
		if vista.SwitchDeshabilitado {
			// B93: deshabilitado no togglea ni despacha su acción
			// (valueChanged); el bucle sigue a otro switch
			// habilitado solapado debajo, si lo hay.
			continue
		}
		vista.SwitchOn = !vista.SwitchOn
		if os.Getenv("IOS_DUMP_TOUCH") != "" {
			fmt.Fprintf(os.Stderr, "UISWITCH paso=%d desde=%s toque=%v,%v switch=0x%X on=%v\n",
				m.Pasos, desde, x, y, objeto, vista.SwitchOn)
		}
		despachada := false
		if vista.SwitchTarget != 0 && vista.SwitchAccion != "" {
			clase := m.HLE.Instancias[vista.SwitchTarget]
			if imp := m.HLE.Metodos[clase][vista.SwitchAccion]; imp != 0 {
				if m.iniciarEvento(imp, vista.SwitchTarget, m.direccionCadena(vista.SwitchAccion), objeto, false) {
					m.HLE.EventosBucle++
					despachada = true
				}
			}
		}
		m.Diag.Evento("hle", fmt.Sprintf("UISwitch 0x%X -> on=%v accionDespachada=%v", objeto, vista.SwitchOn, despachada))
		return true
	}
	return false
}

// despacharToquesUIKit entrega touchesEnded de UIKit a la vista OpenGL.
func (m *Maquina) despacharToquesUIKit() bool {
	if m.ToquesUIKit || !m.HLE.UIActiva || m.HLE.VistaObjeto == 0 {
		return false
	}
	imp := m.HLE.Metodos[m.HLE.Vista]["touchesEnded:withEvent:"]
	if imp == 0 {
		return false
	}
	// UIControl: si el toque terminado cae en un botón modelado, su
	// target/action consume el evento como haría UIKit. Se usan las
	// coordenadas encoladas si el toque aún no se había entregado.
	x, y := m.TocX, m.TocY
	if m.tocoPendiente {
		x, y = m.colaToqueX, m.colaToqueY
	}
	// Pan (B27): un ended idle con arrastre en curso se consume como
	// el directo (sin despachar tap); sin desplazamiento es un tap y
	// sigue el orden normal de abajo.
	// B143: si el ítem pendiente (último encolado) es BYPASS y
	// NO hay ningún ended legado con estas coords en la cola,
	// no consumas las coords del bypass como ended del pan
	// (doble lectura del mismo ítem: coords-pan aquí + entrega
	// bypass después): sale por este guard sin tocar el pan ni
	// caer a la cadena idle de abajo. Con ended legado presente
	// (p. ej. bypass detrás con mismas coords, B141) el bloque
	// pan consume el legado como hasta ahora.
	if m.tocoPendiente && len(m.colaToques) > 0 && m.colaToques[len(m.colaToques)-1].bypass {
		hayLegado := false
		for _, it := range m.colaToques {
			if !it.bypass && it.sel == "touchesEnded:withEvent:" && it.x == x && it.y == y {
				hayLegado = true
				break
			}
		}
		if !hayLegado {
			return false
		}
	}
	// B156: un pendiente touchesBegan es inicio de un gesto
	// NUEVO, no desplazamiento del pan armado: jamás apliques
	// el pan anterior con sus coords (su entrega real rearme
	// sin aplicar el pan anterior, como la captura began de
	// enviarToqueSelector). El moved pendiente SÍ es
	// desplazamiento legítimo del gesto armado y sigue
	// consumiendo en el bloque pan de abajo (B148).
	if m.tocoPendiente && m.colaToqueSel == "touchesBegan:withEvent:" {
		return false
	}
	if m.panActivo {
		if x != m.panX0 || y != m.panY0 {
			m.aplicarPan(x, y)
			m.panActivo = false
			m.Diag.Evento("hle", fmt.Sprintf("scroll pan 0x%X terminado en idle con desplazamiento %.0f,%.0f (evento consumido)", m.panScroll, x-m.panX0, y-m.panY0))
			// B138: al consumir el ended por tocoPendiente,
			// sácalo de la cola (el drenado FIFO posterior no lo
			// re-entrega: entrega única, orden FIFO del resto
			// intacto). Sin tocoPendiente no hay nada que sacar.
			if m.tocoPendiente {
				for i := len(m.colaToques) - 1; i >= 0; i-- {
					it := m.colaToques[i]
					// B141: un bypass-ended con las mismas coords NO
					// es el ended del pan: excluirlo de la búsqueda
					// (su entrega propia queda intacta en la cola).
					if !it.bypass && it.sel == "touchesEnded:withEvent:" && it.x == x && it.y == y {
						m.colaToques = append(m.colaToques[:i], m.colaToques[i+1:]...)
						break
					}
				}
				if len(m.colaToques) == 0 {
					m.tocoPendiente = false
					m.colaToqueSel = ""
				} else {
					cola := m.colaToques[len(m.colaToques)-1]
					m.tocoPendiente = true
					m.colaToqueX, m.colaToqueY, m.colaToqueSel = cola.x, cola.y, cola.sel
				}
			}
			return true
		}
		// B158: la sub-rama de tap (coords == origen) solo
		// desarma el pan sin pendiente o con pendiente
		// touchesEnded. Con un moved pendiente en el origen,
		// desarmar sintetizaría semántica de ended desde un
		// moved (su entrega real aplica desplazamiento 0 y no
		// desarma, como el bloque moved de
		// enviarToqueSelector): el pan queda armado y la
		// guarda no-ended de abajo detiene la sonda.
		if !m.tocoPendiente || m.colaToqueSel == "touchesEnded:withEvent:" {
			m.panActivo = false
			// B159-corrección: con pendiente touchesEnded en
			// el origen, tras desarmar NO sintetices el tap
			// genérico de abajo: iniciaría un touchesEnded
			// sin extraer el ítem de la cola y el drenado
			// FIFO lo entregaría otra vez (doble inicio del
			// mismo IMP medido). El ítem queda en cola y su
			// entrega única contada la hace el drenado. Sin
			// pendiente este brazo no retorna aquí: el
			// comportamiento previo sigue intacto.
			if m.tocoPendiente {
				return true
			}
		}
	}
	// B153+B154: con un toque pendiente que NO es un ended (p.
	// ej. un moved encolado), no sintetices acciones de tap con
	// sus coords ni en la cadena de controles idle de abajo
	// (botón/tab/slider/…) ni en el fallback genérico: esos
	// eventos espurios se entregarían además del ítem encolado
	// (doble lectura medida: marca/tap del control en la sonda
	// + entrega propia posterior del ítem). La guarda vivía
	// solo ante el fallback (B153) y B154 midió que la cadena
	// de controles, anterior y también ciega al sel, despacha
	// el botón igual: se MOVIÓ aquí, única guarda cubriendo
	// cadena y fallback. Sin pendiente, o con pendiente
	// touchesEnded, cadena y fallback siguen como hasta ahora.
	if m.tocoPendiente && m.colaToqueSel != "touchesEnded:withEvent:" {
		return false
	}
	// Cadena idle de controles (orden intacto). B160-
	// corrección: la extracción del pendiente touchesEnded
	// vive SOLO tras un consumo real de la cadena (abajo): sin
	// consumo, la abstención retorna sin extraer ni sintetizar
	// y el drenado FIFO entrega el ended contado una vez. La
	// extracción previa incondicional anterior extraía también
	// en el caso fallo (sin control que consumiera) y el
	// fallback sintetizaba sin contar (ΔTOTAL==0 medido): por
	// eso se movió tras el consumo.
	consumido := m.despacharBotonUIKit(x, y, "idle") ||
		m.despacharTabBarUIKit(x, y, "idle") ||
		m.despacharTablaUIKit(x, y, "idle") ||
		m.despacharColeccionUIKit(x, y, "idle") ||
		m.despacharSliderUIKit(x, y, "idle") ||
		m.despacharStepperUIKit(x, y, "idle") ||
		m.despacharSegmentadoUIKit(x, y, "idle") ||
		m.despacharPickerUIKit(x, y, "idle") ||
		m.despacharPaginaUIKit(x, y, "idle") ||
		m.despacharToolbarUIKit(x, y, "idle") ||
		m.despacharNavItemUIKit(x, y, "idle") ||
		m.despacharAlertaUIKit(x, y, "idle") ||
		m.despacharSwitchUIKit(x, y, "idle")
	if consumido {
		// Extraer el ended consumido (misma búsqueda inversa
		// sel+coords excluyendo bypass y recálculo del espejo
		// que la extracción B138): la cadena ya entregó el
		// gesto una vez en esta sonda; sin extracción el
		// drenado FIFO posterior lo entregaría otra vez
		// (doble inicio medido sin pan: acción del botón en
		// la sonda + acción repetida al drenar).
		if m.tocoPendiente {
			for i := len(m.colaToques) - 1; i >= 0; i-- {
				it := m.colaToques[i]
				if !it.bypass && it.sel == "touchesEnded:withEvent:" && it.x == x && it.y == y {
					m.colaToques = append(m.colaToques[:i], m.colaToques[i+1:]...)
					break
				}
			}
			if len(m.colaToques) == 0 {
				m.tocoPendiente = false
				m.colaToqueSel = ""
			} else {
				cola := m.colaToques[len(m.colaToques)-1]
				m.tocoPendiente = true
				m.colaToqueX, m.colaToqueY, m.colaToqueSel = cola.x, cola.y, cola.sel
			}
		}
		return true
	}
	// B160-corrección (abstención): con pendiente touchesEnded
	// sin consumo de la cadena, salir SIN extraer ni
	// sintetizar el fallback (como el retorno de la sub-rama
	// de tap en B159): la sonda no inicia evento y el drenado
	// FIFO entrega el ended contado exactamente una vez. Sin
	// pendiente no hay abstención: el fallback histórico B27
	// sigue intacto abajo.
	if m.tocoPendiente {
		return true
	}
	m.ToquesUIKit = true
	for k := uint32(0); k < 7; k++ {
		w := m.Memoria.Leer32(0xBDBDC + k*4)
		// Sólo punteros plausibles: la tabla contiene identificadores
		// pequeños (0x24, 0x84…), no widgets, y escribir en w+0x58 con
		// esos valores corrompía memoria baja.
		if w >= 0x1000 && w < m.Memoria.Tamano()-0x100 && w%4 == 0 {
			m.Memoria.Escribir32(w+0x58, 0xB8A4) // templateScreenTap
		}
	}
	if !m.iniciarEvento(imp, m.HLE.VistaObjeto, m.direccionCadena("touchesEnded:withEvent:"), m.Memoria.Tamano()-0x900, false) {
		return false
	}
	return true
}

// DespacharEventoUI entrega el siguiente mensaje del ciclo de vida al delegate
// usando el IMP real del binario. El LR apunta a un stub que marca el fin del
// evento, de modo que el bucle cooperativo puede entregar el siguiente.
// Devuelve false cuando el ciclo se agotó.
func (m *Maquina) DespacharEventoUI() bool {
	if !m.HLE.UIActiva {
		return false
	}
	if m.HLE.IndiceCiclo >= len(m.HLE.Ciclo) {
		// Completion de present/dismiss (B23): en el punto de espera
		// y ANTES que los toques (es la vuelta de una llamada que la
		// app ya hizo, no entrada nueva). Con la cola vacía no
		// cambia el orden histórico de este bucle.
		if m.Registros.R[15] >= m.Memoria.Tamano()-0x100 && len(m.completionsPend) > 0 {
			if m.despacharCompletionPend() {
				return true
			}
		}
		if m.despacharToquesUIKit() {
			return true
		}
		// Los NSTimer de la app vencen sólo en el punto de espera del run
		// loop (el stub sintético): inyectarlos cuando la app ya está en
		// su epílogo de salida rompe su pila. menu_handler (0,2 s) gestiona
		// el menú/bienvenida.
		if m.Registros.R[15] >= m.Memoria.Tamano()-0x100 {
			// El clic de una alerta es entrada del usuario (un toque en el
			// botón), así que va antes que los temporizadores, igual que las
			// fuentes de entrada preceden a los timers en el run loop de
			// UIKit. Si no, un temporizador periódico (menu_handler) siempre
			// gana el hueco y el clic nunca se entrega.
			if m.alertaClicPend {
				m.alertaClicPend = false
				if err := m.DispararAlerta(m.alertaClicIndice); err == nil {
					fmt.Printf("ALERTA despachada indice=%d paso=%d\n", m.alertaClicIndice, m.Pasos)
					return true
				}
			}
			if m.DespacharTemporizadoresApp() {
				return true
			}
			if m.accionPend != "" {
				selector := m.accionPend
				m.accionPend = ""
				if err := m.DispararAccion(selector); err == nil {
					fmt.Printf("ACCION despachada=%s paso=%d\n", selector, m.Pasos)
					return true
				}
			}
			return m.despacharCuadro()
		}
		// El stub sintético de salida es el punto de espera del run loop:
		// Un cuadro de cada dos se entrega el acelerómetro en el límite
		// entre eventos, nunca dentro del bucle de búsqueda de recursos.
		// Se cuenta por cuadros dibujados, no por eventos de ciclo de vida:
		// estos últimos apenas ocurren durante la partida y el acelerómetro
		// se quedaba sin entregar.
		// En la build iPad los eventos de ciclo de vida se agotan al arrancar
		// (3) y EventosBucle queda en 3 para siempre, así que `%2 == 0` nunca
		// entregaba el acelerómetro y el splash no avanzaba. Se usa el número
		// de cuadros, comparado con las entregas ya hechas para no repetir el
		// evento en bucle. La build anterior conserva su comportamiento: su
		// framebuffer canónico depende del acelerómetro desactivado.
		esIPad := m.Memoria.Leer32(0x81B44) == 0x819A0 && m.Memoria.Leer32(0x82094) == 0x24
		entregar := m.HLE.EventosBucle%2 == 0
		if esIPad {
			entregar = m.HLE.Cuadros/2 > m.HLE.EventosAcel
		}
		if timerFrontera && entregar && m.DespacharEventoTemporizador() {
			return true
		}
		return m.despacharCuadro()
	}
	selector := m.HLE.Ciclo[m.HLE.IndiceCiclo]
	m.HLE.IndiceCiclo++
	imp := m.HLE.Metodos[m.HLE.Delegate][selector]
	if imp == 0 {
		return false
	}
	// El delegate se construye con alloc/init sobre su clase real.
	if _, ok := m.HLE.Instancias[m.HLE.Delegado]; !ok {
		for dir, nombre := range m.HLE.Clases {
			if nombre == m.HLE.Delegate {
				m.Registros.R[0] = dir
				m.Registros.R[1] = m.direccionCadena("alloc")
				if err := m.Llamar("_objc_msgSend"); err == nil {
					m.HLE.Delegado = m.Registros.R[0]
					m.Registros.R[1] = m.direccionCadena("init")
					_ = m.Llamar("_objc_msgSend")
				}
				break
			}
		}
	}
	m.terminada = false
	if os.Getenv("IOS_CICLO") != "" && m.Memoria.Leer32(0x81B44) == 0x819A0 {
		fmt.Fprintf(os.Stderr, "CICLO paso=%d sel=%s imp=0x%X delegado=0x%X activo=%v\n",
			m.Pasos, selector, imp, m.HLE.Delegado, m.EventoActivo)
	}
	if !m.iniciarEvento(imp, m.HLE.Delegado, m.direccionCadena(selector), 0, false) {
		return false
	}
	m.HLE.EventosBucle++
	m.Diag.Evento("hle", fmt.Sprintf("UIKit %s %s -> IMP 0x%X (delegate 0x%X)",
		m.HLE.Delegate, selector, imp, m.HLE.Delegado))
	return true
}

// despacharCuadro entrega un cuadro de renderizado a la vista OpenGL usando
// el IMP real del binario. Alterna layoutSubviews y drawView como haría
// CoreAnimation con un CADisplayLink. Devuelve false si no hay vista.
func (m *Maquina) despacharCuadro() bool {
	if m.HLE.Vista == "" {
		return false
	}
	metodos := m.HLE.Metodos[m.HLE.Vista]
	selector := "drawView"
	if _, ok := metodos[selector]; !ok {
		if _, ok := metodos["drawView:"]; ok {
			selector = "drawView:"
		}
	}
	if m.HLE.Cuadros%2 == 0 {
		for _, candidato := range []string{"layoutSubviews", "layoutSubviews:"} {
			if _, ok := metodos[candidato]; ok {
				selector = candidato
				break
			}
		}
	}
	imp := metodos[selector]
	if imp == 0 {
		return false
	}
	if m.HLE.VistaObjeto == 0 {
		for dir, nombre := range m.HLE.Clases {
			if nombre == m.HLE.Vista {
				m.Registros.R[0] = dir
				m.Registros.R[1] = m.direccionCadena("alloc")
				if err := m.Llamar("_objc_msgSend"); err == nil {
					m.HLE.VistaObjeto = m.Registros.R[0]
					if m.HLE.FrameAncho != 0 && m.HLE.FrameAlto != 0 {
						m.Memoria.Escribir32(m.HLE.VistaObjeto+0x2C, m.HLE.FrameAncho)
						m.Memoria.Escribir32(m.HLE.VistaObjeto+0x30, m.HLE.FrameAlto)
					}
					m.Registros.R[1] = m.direccionCadena("init")
					_ = m.Llamar("_objc_msgSend")
				}
				break
			}
		}
	}
	// Sólo la build iPad (mm3freeipad) llega a initWithCoder por el HLE;
	// en la build iPhone anterior este parche desplaza el HUD del juego.
	esIPad := m.Memoria.Leer32(0x81B44) == 0x819A0 && m.Memoria.Leer32(0x82094) == 0x24
	if os.Getenv("IOS_TEMPLATELOAD") != "" && esIPad && m.HLE.VistaInicializada && m.HLE.Sio2Listo &&
		m.Memoria.Leer32(0x8FE8C) != 0 && m.Memoria.Leer32(0x8FE8C) < m.Memoria.Tamano() {
		sio2 := m.Memoria.Leer32(0x8FE8C)
		if os.Getenv("IOS_RESINIT") != "" && uint64(sio2)+0x1C4 <= uint64(m.Memoria.Tamano()) {
			// templateLoading: r3 = **0x7F06C, resource = [r3 + 0x1C0].
			// Es sio2+0x1C0 directamente, no la ventana; el HLE dejaba
			// ese campo a cero y sio2ResourceOpen recibía R0 = 0.
			if m.Memoria.Leer32(sio2+0x1C0) == 0 {
				recurso := m.heap
				for k := uint32(0); k < 0xEC; k++ {
					m.Memoria.Escribir8(recurso+k, 0)
				}
				m.heap += 0xEC
				m.Memoria.Escribir32(sio2+0x1C0, recurso)
			}
		}
		if m.Memoria.Leer32(0x8FE8C+0x4) == 0 {
			// El SDK de sio2 invoca template_init antes del hilo de carga:
			// es el código real del IPA el que fija el nombre del nivel
			// (0x8FF00 = "level0") y arranca la música. Sin él, templateLoading
			// compone ".sio2" y sio2ResourceOpen no abre ningún nivel.
			if !m.HLE.TemplateInitHecho {
				m.terminada = false
				if m.iniciarEvento(0x6E589, 0, 0, 0, false) {
					m.HLE.TemplateInitHecho = true
					m.Diag.Evento("hle", "template_init real encolado")
					return true
				}
			}
			m.terminada = false
			if m.iniciarEvento(0x6FC0D, 0, 0, 0, false) {
				m.Diag.Evento("hle", "templateLoading real encolado")
				return true
			}
		}
	}
	// La inicialización completa del juego la hace -[ES1Renderer render]
	// (0x6364-0x63C8): llama a sio2Init con sus argumentos reales y crea
	// recurso, ventana y sonido. Si la vista expone drawView, el bucle de
	// cuadros ya la ejecuta y no hay que inyectar sio2Init: hacerlo con
	// argumentos vacíos dejaba sio2->app a cero y el audio recibía basura.
	tieneDrawView := false
	if metodosVista, ok := m.HLE.Metodos[m.HLE.Vista]; ok && m.HLE.Vista != "" {
		_, tieneDrawView = metodosVista["drawView"]
		if !tieneDrawView {
			_, tieneDrawView = metodosVista["drawView:"]
		}
	}
	if esIPad && m.HLE.VistaInicializada && !tieneDrawView &&
		m.Memoria.Leer32(0x8FE8C) == 0 {
		m.terminada = false
		if m.iniciarEvento(0x707A1, 0, 0, 0, false) {
			m.HLE.Sio2Pendiente = true
			m.Diag.Evento("hle", "sio2Init real encolado")
			return true
		}
	}
	if esIPad && !m.HLE.VistaInicializada {
		if impCoder := metodos["initWithCoder:"]; impCoder != 0 && m.HLE.VistaObjeto != 0 {
			// objc_msgSendSuper2 sobre UIView no tiene IMP en el IPA: su
			// semántica es devolver el receptor. La trampolina HLE cierra el
			// evento, así que se sustituye la llamada por su efecto (R0 ya
			// contiene el receptor) para que continúe el código de la app.
			superStub := m.StubDirs["_objc_msgSendSuper2"]
			var superStubs []uint32
			if superStub != 0 {
				// El IPA llama a un stub de __text (`ldr ip,[pc]; ldr pc,[ip]`)
				// cuyo puntero perezoso se reescribió a la trampolina HLE.
				for dir := uint32(0x70000); dir+4 < uint32(m.Memoria.Tamano()); dir += 4 {
					if m.Memoria.Leer32(dir) == superStub && dir >= 8 {
						superStubs = append(superStubs, dir-8)
					}
				}
			}
			if len(superStubs) > 0 {
				base := impCoder &^ 1
				for pc := base; pc+4 < base+0x40; pc += 2 {
					palabra := uint32(m.Memoria.Leer16(pc)) | uint32(m.Memoria.Leer16(pc+2))<<16
					dec := (&cpu.Decodificador{Thumb: true}).Decodificar(palabra)
					if !dec.Valida || dec.Tamano != 4 || !dec.DestinoARM {
						continue
					}
					destino := uint32(int32(pc+4)+dec.Desplazamiento) &^ 1
					// El stub de __text salta a otro stub perezoso antes de
					// alcanzar la trampolina HLE: seguir hasta 4 niveles.
					esSuper := false
					for nivel := 0; nivel < 4 && !esSuper; nivel++ {
						for _, st := range superStubs {
							if destino == st {
								esSuper = true
								break
							}
						}
						if esSuper {
							break
						}
						siguiente := m.Memoria.Leer32(destino + 8)
						if siguiente < 8 || uint64(siguiente)+4 > uint64(m.Memoria.Tamano()) {
							break
						}
						destino = siguiente - 8
					}
					if esSuper {
						// objc_super2 = {receiver, class}: sustituir la llamada
						// por `ldr r0,[r0]; nop`, que devuelve el receptor igual
						// que la implementación heredada de UIView.
						m.Memoria.Escribir16(pc, 0x6800)
						m.Memoria.Escribir16(pc+2, 0xBF00)
						m.Diag.Evento("hle", fmt.Sprintf("objc_msgSendSuper2 inliniado en 0x%X", pc))
						break
					}
				}
			}
			m.HLE.VistaInicializada = true
			m.terminada = false
			if m.iniciarEvento(impCoder, m.HLE.VistaObjeto,
				m.direccionCadena("initWithCoder:"), 0, false) {
				m.Diag.Evento("hle", fmt.Sprintf("initWithCoder real -> IMP 0x%X", impCoder))
				return true
			}
		}
	}
	m.terminada = false
	if !m.iniciarEvento(imp, m.HLE.VistaObjeto, m.direccionCadena(selector), 0, false) {
		return false
	}
	m.HLE.Cuadros++
	m.Diag.Evento("hle", fmt.Sprintf("render %s %s -> IMP 0x%X (cuadro %d)",
		m.HLE.Vista, selector, imp, m.HLE.Cuadros))
	return true
}

func (m *Maquina) direccionCadena(texto string) uint32 {
	dir := m.Memoria.Tamano() - 0x40
	for i, b := range []byte(texto) {
		m.Memoria.Escribir8(dir+uint32(i), b)
	}
	m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
	return dir
}

func (m *Maquina) copiarMemoria(dst, src, longitud uint32) {
	if longitud > 4096 || dst+longitud > m.Memoria.Tamano() || src+longitud > m.Memoria.Tamano() {
		m.Diag.Evento("hle", "memcpy: rango inválido")
		return
	}
	// Experimento: el parser copia un bloque de texto sobre el campo +0x50
	// de la tabla de vertexgroup. Conservar ese puntero permite comprobar si
	// es el único bloqueo antes de la comprobación de puertas.
	puntero := uint32(0)
	if preservarVG && dst == 0x16619E4 && longitud == 0x267 {
		puntero = m.Memoria.Leer32(dst + 0x150)
	}
	// memmove con solapamiento: si dst está dentro de la región de origen,
	// copiar hacia delante destruye bytes que aún no se han leído.
	if dst > src && dst < src+longitud {
		for k := longitud; k > 0; k-- {
			m.Memoria.Escribir8(dst+k-1, m.Memoria.Leer8(src+k-1))
		}
	} else {
		for k := uint32(0); k < longitud; k++ {
			m.Memoria.Escribir8(dst+k, m.Memoria.Leer8(src+k))
		}
	}
	if puntero != 0 {
		m.Memoria.Escribir32(dst+0x150, puntero)
	}
	m.Diag.Evento("hle", fmt.Sprintf("copiados %d bytes de 0x%X a 0x%X", longitud, src, dst))
}

// leerCadena lee una cadena terminada en cero con límite de 4096 bytes.
func (m *Maquina) leerCadena(dir uint32) string {
	var texto []byte
	for k := uint32(0); k < 4096 && dir+k < m.Memoria.Tamano(); k++ {
		valor := m.Memoria.Leer8(dir + k)
		if valor == 0 {
			break
		}
		texto = append(texto, valor)
	}
	return string(texto)
}

// sintetizarNSString (B29) crea un NSString sintético "NSKE" con el
// texto dado (mismo formato que stringWithUTF8String:) para que el
// getter `text` siga devolviendo un puntero cuya clave es el texto
// vigente tras una edición (insertText:/deleteBackward: mutan el
// modelo, no el NSString original de setText:).
//
// Sin tope de 240 B (condición B29): el paso entre objetos se deriva
// de la longitud (mínimo 0x100 como hasta ahora) y el lector NSKE lee
// hasta el nul acotado por la memoria emulada, así que el round-trip
// tras editar no diverge del modelo ni corta runas multibyte por el
// buffer. Único límite restante: la propia memoria emulada.
func (m *Maquina) sintetizarNSString(texto string) uint32 {
	paso := uint32(0x100)
	if tam := uint32(8 + len(texto) + 1); tam > paso {
		paso = (tam + 15) / 16 * 16
	}
	objeto := m.HLE.SiguienteObj
	m.HLE.SiguienteObj += paso
	m.Memoria.Escribir32(objeto, 0x4E534B45) // "NSKE"
	escritos := 0
	for k := 0; k < len(texto); k++ {
		if uint64(objeto)+8+uint64(k) >= uint64(m.Memoria.Tamano()) {
			break
		}
		m.Memoria.Escribir8(objeto+8+uint32(k), texto[k])
		escritos++
	}
	if uint64(objeto)+8+uint64(escritos) < uint64(m.Memoria.Tamano()) {
		m.Memoria.Escribir8(objeto+8+uint32(escritos), 0)
	}
	m.HLE.Instancias[objeto] = "NSString"
	return objeto
}

// textoDeArgHLE resuelve un argumento NSString/C del receptor como en
// setText: (sintético o constante si es NSString; cadena C si no).
func (m *Maquina) textoDeArgHLE(arg uint32) string {
	if texto, ok := m.hleTextoNSString(arg); ok {
		return texto
	}
	return m.leerCadena(arg)
}

// hleTextoNSString devuelve el texto de un NSString modelado por el HLE. Los
// creados por stringWithUTF8String: llevan cabecera "NSKE" y los bytes en +8;
// los constantes de la app son {isa, flags, chars, length}. Es lo que permite
// que intValue/isEqualToString: vean el título real de un botón de alerta.
func (m *Maquina) hleTextoNSString(objeto uint32) (string, bool) {
	if objeto == 0 || uint64(objeto)+16 > uint64(m.Memoria.Tamano()) {
		return "", false
	}
	if m.Memoria.Leer32(objeto) == 0x4E534B45 { // "NSKE"
		// Hasta el nul, acotado por la memoria (sin el tope fijo de
		// 0x108 de B29: los creadores escriben la cadena terminada y
		// el dominio de objetos nunca se reutiliza, así que el nul
		// llega antes que el fin de la memoria en todo caso real).
		// Endurecido (B30): si se llega al fin SIN hallar el nul, no
		// es un NSString válido — ("", false), sin leer fuera de la
		// memoria emulada ni devolver la cola de RAM como texto. Un
		// nul en el último byte legible sí cierra la cadena.
		var b []byte
		for k := uint32(8); uint64(objeto)+uint64(k) < uint64(m.Memoria.Tamano()); k++ {
			c := m.Memoria.Leer8(objeto + k)
			if c == 0 {
				return string(b), true
			}
			b = append(b, c)
		}
		return "", false
	}
	chars := m.Memoria.Leer32(objeto + 8)
	longitud := m.Memoria.Leer32(objeto + 12)
	if chars == 0 || longitud > 256 || uint64(chars)+uint64(longitud) > uint64(m.Memoria.Tamano()) {
		return "", false
	}
	var b []byte
	for k := uint32(0); k < longitud; k++ {
		b = append(b, m.Memoria.Leer8(chars+k))
	}
	return string(b), true
}

// TextoHLE devuelve el texto de un objeto de cadena modelado por el HLE
// (NSString sintético o constante de la app). Es para sondas de diagnóstico:
// leer esos punteros como cadenas C da el isa del objeto, no el texto.
func (m *Maquina) TextoHLE(objeto uint32) string {
	if texto, ok := m.hleTextoNSString(objeto); ok {
		return texto
	}
	return ""
}

// textoImprimible indica si la cadena parece texto ASCII: descarta los bytes
// de un puntero isa leídos como si fueran una cadena C.
func textoImprimible(s string) bool {
	for k := 0; k < len(s); k++ {
		if s[k] < 32 || s[k] > 126 {
			return false
		}
	}
	return true
}

// claveDeObjeto interpreta el NSString que la app pasa como clave a
// NSUserDefaults. Cubre las tres formas vistas en el binario: cadena C
// directa, NSString sintético con cabecera "NSKE" (bytes en +8) y constante de
// la app {isa, flags, chars, length}.
func (m *Maquina) claveDeObjeto(objeto uint32) string {
	clave := m.leerCadena(objeto)
	if m.Memoria.Leer32(objeto) == 0x4E534B45 {
		return m.leerCadena(objeto + 8)
	}
	if textoImprimible(clave) {
		return clave
	}
	if texto, ok := m.hleTextoNSString(objeto); ok {
		return texto
	}
	return clave
}
