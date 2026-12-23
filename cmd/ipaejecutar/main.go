// ipaejecutar carga un IPA obtenido legalmente desde una ruta externa y
// intenta ejecutarlo con el motor del proyecto. Nunca copia el binario al
// repositorio ni elude protecciones: si el ejecutable está cifrado, el
// cargador lo rechaza o la ejecución se detiene con error explícito.
//
// Uso: go run ./cmd/ipaejecutar <ruta.ipa> [pasos]
package main

import (
	"bufio"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"runtime"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"time"

	"nucleo/cpu"
	"nucleo/loader"
	"nucleo/maquina"
)

var (
	// Las sondas se cachean una vez: os.Getenv dentro del bucle de pasos
	// costaba más que el intérprete (syscall.Getenv + sync/atomic).
	dbgEvery           = os.Getenv("IOS_DUMP_EVERY") != ""
	dbgPath            = os.Getenv("IOS_DUMP_PATH") != ""
	dbgCond            = os.Getenv("IOS_DUMP_COND") != ""
	dbgGet             = os.Getenv("IOS_DUMP_GET") != ""
	dbgRes             = os.Getenv("IOS_DUMP_RES") != ""
	dbgR4              = os.Getenv("IOS_DUMP_R4") != ""
	dbgGetEntry        = os.Getenv("IOS_DUMP_GETENTRY") != ""
	dbgCall            = os.Getenv("IOS_DUMP_CALL") != ""
	dbgAcc             = os.Getenv("IOS_DUMP_ACC") != ""
	dbgTbl             = os.Getenv("IOS_DUMP_TBL") != ""
	dbgCmp             = os.Getenv("IOS_DUMP_CMP") != ""
	dbgDiv             = os.Getenv("IOS_DUMP_DIV") != ""
	dbgStep            = os.Getenv("IOS_DUMP_STEP") != ""
	dbgBody            = os.Getenv("IOS_DUMP_BODY") != ""
	dbgSrc             = os.Getenv("IOS_DUMP_SRC") != ""
	dbgBadPtr          = os.Getenv("IOS_SCAN_BADPTR") != ""
	dbgFinish          = os.Getenv("IOS_SCAN_FINISH") != ""
	dbgName            = os.Getenv("IOS_SCAN_NAME") != ""
	pasoScanTexto      = os.Getenv("IOS_SCAN_STEP")
	dbgReloj           = os.Getenv("IOS_DUMP_RELOJ") != ""
	dbgStart           = os.Getenv("IOS_DUMP_START") != ""
	dbgPredict         = os.Getenv("IOS_DUMP_PREDICT") != ""
	dbgVf14            = os.Getenv("IOS_DUMP_VF14") != ""
	dbgGuard           = os.Getenv("IOS_DUMP_GUARD") != ""
	dbgNan             = os.Getenv("IOS_DUMP_NAN") != ""
	dbgXform           = os.Getenv("IOS_DUMP_XFORM") != ""
	dbgMotion          = os.Getenv("IOS_DUMP_MOTION") != ""
	bolaXformPaso      int
	bolaTraceCada      int
	breakGrande        bool
	cercaActiva        = os.Getenv("IOS_DUMP_NEAR") != ""
	cercaBola          = os.Getenv("IOS_NEAR_BOLA") != ""
	cercaNivel         = os.Getenv("IOS_NEAR_NIVEL") != ""
	dbvtBola           = os.Getenv("IOS_DBVT_BOLA") != ""
	dbvtPar            = os.Getenv("IOS_DBVT_PAR") != ""
	dbvtParVistos      int
	proxyPlaca         uint32
	proxyBolaCache     uint32
	sondaDesde         uint64
	dbvtBolaVistos     int
	parBolaVistos      int
	nivelDir           uint32
	paresTotales       uint64
	cajaActiva         = os.Getenv("IOS_DUMP_CAJA") != ""
	convexaActiva      = os.Getenv("IOS_DUMP_CONVEXA") != ""
	esferaActiva       = os.Getenv("IOS_DUMP_ESFERA") != ""
	manifoldActivo     = os.Getenv("IOS_DUMP_MANIFOLD") != ""
	manFiltro          uint32
	manVistos          int
	cuerposMan         map[uint32]int
	contactosBola      map[uint32]int
	cuerposVistos      int
	gravVistos         int
	gravUltimo         [4]uint32
	xformVistos        int
	xformDumpActivo    = os.Getenv("IOS_XFORM_DUMP") != ""
	agravDumpActivo    = os.Getenv("IOS_AGRAV_DUMP") != ""
	worldDumpActivo    = os.Getenv("IOS_WORLD_DUMP") != ""
	cuerposMundo       map[uint32]bool
	toqueDumpActivo    = os.Getenv("IOS_TOQUE_DUMP") != ""
	box2Activo         = os.Getenv("IOS_DUMP_BOX2") != ""
	box2Bola           = os.Getenv("IOS_BOX2_BOLA") != ""
	box2Desde          uint64
	box2Min            float64
	box2Cap            = capDesdeEnv("IOS_BOX2_CAP", 400)
	nearCap            = capDesdeEnv("IOS_NEAR_CAP", 600)
	box2Pila           = os.Getenv("IOS_DUMP_BOX2PILA") != ""
	traceStepSim       = os.Getenv("IOS_TRACE_STEP") != ""
	pasosStepSimMax    = capDesdeEnv("IOS_TRACE_STEP_MAX", 40)
	pasosStepSimVistos int
	watchDinamica             = os.Getenv("IOS_WATCH_DINAMICA") != ""
	watchDinamicaOff   uint32 = 0x1E4
	watchArmada        bool
	watchPadArmada     bool
	watch97eArmada     bool
	hookArmadaUnaVez   bool
	slArmada           bool
	slHecha            bool
	slAnterior         uint32
	slPcAnterior       uint32
	escriturasPaso     []escrituraPaso
	signoActivo        = os.Getenv("IOS_DUMP_SIGNO") != ""
	signoVistos        int
	puntoActivo        = os.Getenv("IOS_DUMP_PUNTO") != ""
	puntoVistos        int
	hookEscritura             = os.Getenv("IOS_HOOK_ESCRITURA") != ""
	hookLongitud       uint32 = 8
	menuActivo                = os.Getenv("IOS_DUMP_MENU") != ""
	tablaActiva               = os.Getenv("IOS_DUMP_TABLA") != ""
	tablaHecha         bool
	menuPaso           = 15000000
	menuHecho          bool
	metaActivo         = os.Getenv("IOS_DUMP_META") != ""
	hookVel            = os.Getenv("IOS_HOOK_VEL") != ""
	amortActivo        = os.Getenv("IOS_DUMP_AMORT") != ""
	amortVistos        int
	amortVistosFRM     int
	objetoActivo              = os.Getenv("IOS_DUMP_OBJ") != ""
	objetoDir          uint32 = 0x65DB4
	objetoProy                = os.Getenv("IOS_DUMP_OBJPROY") != ""
	objProyVistos      int
	lookAtActivo              = os.Getenv("IOS_DUMP_LOOKAT") != ""
	lookAtDir          uint32 = 0x6A680
	lookAtDesde        int
	lookAtVistos       int
	verIvars           = os.Getenv("IOS_DUMP_IVARS") != ""
	ivarVistos         int
	objPathActivo      = os.Getenv("IOS_DUMP_OBJPATH") != ""
	objPathActual      uint32
	objPathSets        = map[uint32]map[uint32]bool{}
	levelPathDump      = os.Getenv("IOS_DUMP_LEVELPATH") != ""
	levelPathActivo    bool
	levelPathHecho     bool
	levelPathSeq       []uint32
	objDistCeros       = map[uint32][2]int{}
	objFlag800         = map[uint32][2]int{}
	objetosVistos      = map[string]int{}
	objetosCampos      = map[uint32][2]uint32{}
	objTransVistos     int
	objetosTriang      = map[string]int{}
	objetoClaveAnt     string
	objetoTriPrev      int
	hookVelDesde       = 27400000
	hookVelHasta       = 27510000
	hookBolaOff        uint32
	padBegan           bool
	padX, padY         float32
	hookVelObjetivo    uint32
	hookVelArmado      bool
	hookVelHecho       bool
	hookVelVistos      int
	metaMin            float64 = 1e30
	nextLevelVisto     bool
	hookObjetivo       uint32
	hookActivo         bool
	hookVistos         int
	hookCap            = 80
	hookFijo           bool
	hookPCMin          uint32
	hookPCMax          uint32
	hookDesde          uint64
	hookHasta          uint64
	leerDir            uint32
	leerLen            uint32 = 8
	leerVistos         int
	pilaDumps          int
	depurarBola        = os.Getenv("IOS_DEBUG_BALL") != ""
	depurarLoop        = os.Getenv("IOS_DEBUG_LOOP") != ""
	verColores         = os.Getenv("IOS_FBCOLORS") != ""
	rutaPNG            = os.Getenv("IOS_DUMP_PNG")
	intervaloBola      = 1000000
	// IOS_WATCH_VF=<n>: vigila un registro VFP y reporta cada escritura con el
	// PC de la instrucción que la hizo (solo observa, no modifica nada).
	watchVFReg = func() int {
		if s := os.Getenv("IOS_WATCH_VF"); s != "" {
			if v, err := strconv.Atoi(s); err == nil && v >= 0 && v < 32 {
				return v
			}
		}
		return -1
	}()
	watchVFMax   = capDesdeEnv("IOS_WATCH_VF_MAX", 24)
	watchVFVal   uint32
	watchVFInit  bool
	watchVFVisto int
	// IOS_WATCH_VF_PC=0xDESDE:0xHASTA acota la vigilancia a los PC de ese rango
	// (s8 y otros registros se reutilizan como borrador en todo el binario).
	watchVFPCDesde, watchVFPCHasta = func() (uint32, uint32) {
		if s := os.Getenv("IOS_WATCH_VF_PC"); s != "" {
			if trozos := strings.SplitN(s, ":", 2); len(trozos) == 2 {
				d, err1 := strconv.ParseUint(strings.TrimSpace(trozos[0]), 0, 32)
				h, err2 := strconv.ParseUint(strings.TrimSpace(trozos[1]), 0, 32)
				if err1 == nil && err2 == nil {
					return uint32(d), uint32(h)
				}
			}
		}
		return 0, 0
	}()
	// Sondas consultadas por paso dentro del bucle: se cachean una vez como
	// las demás (os.Getenv por paso dominaba el perfil de CPU).
	dumpToqueActivo   = os.Getenv("IOS_DUMP_TOUCH") != ""
	breakVFActivo     = os.Getenv("IOS_BREAK_VF") != ""
	viewportFixActivo = os.Getenv("IOS_VIEWPORT_FIX") != ""
	dumpWidgetActivo  = os.Getenv("IOS_DUMP_WIDGET") != ""
	gravDumpActivo    = os.Getenv("IOS_GRAV_DUMP") != ""
	gravMax           = capDesdeEnv("IOS_GRAV_MAX", 20)
	watch97eActivo    = os.Getenv("IOS_WATCH_97E") != ""
	zeroPadActivo     = os.Getenv("IOS_ZERO_PAD") != ""
	watchPadActivo    = os.Getenv("IOS_WATCH_PAD") != ""
	// IOS_PUERTA: imprime la posición de la bola que ve el chequeo de puerta
	// (door_handler) justo cuando pasa las ventanas de x e y.
	puertaActiva = os.Getenv("IOS_PUERTA") != ""
	dirRotura    uint32
	volcarPcs    = os.Getenv("IOS_DUMP_PCS") != ""
	// muestreoPC: cada cuántos pasos se clasifica el PC ejecutado contra el
	// subconjunto recompilable de D5 (0 = desactivado). Da cobertura ponderada
	// por ejecución, no por PC distinto.
	muestreoPC          int
	muestrasRecompTotal int
	muestrasRecompSi    int
	muestrasThumb       int
	memResumenCada      int
	muestrasRacha       []int // longitud de la racha recompilable desde el PC muestreado
	spCada              int
	memDir              uint32
	memLen              uint32 = 16
	memCada             int
	memDesde            uint64
	memHasta            uint64
	pasoRotura          uint64
	pasoDesde           uint64
	pasoHasta           uint64
	pasoVistos          int
	pasoCap             int = 1500
	scanValor           uint32
	scanValorOn         bool
	autoguiaActiva      bool
	autoguiaCada        int     = 1000000
	autoguiaAmp         float64 = 0.5
	autoguiaObjX        float64 = 137.36
	autoguiaObjY        float64 = -79.29
	autoguiaObj2X       float64
	autoguiaObj2Y       float64
	autoguiaObj2        bool
	autoguiaTheta       float64
	autoguiaAcel        [2]float64
	autoguiaPos         [2]float64
	autoguiaTiene       bool
	// Modelo 2x2 de respuesta (velocidad = M · inclinación) estimado en línea:
	// AA = Σ a·aᵀ, VA = Σ v·aᵀ, M = VA·AA⁻¹; la inclinación de control es
	// M⁻¹·e = AA·VA⁻¹·e.
	autoguiaAA [3]float64 // aa00, aa01, aa11
	autoguiaVA [4]float64 // va00, va01, va10, va11
	autoguiaM  [4]float64 // m00, m01, m10, m11
	// autoguiaCalib cuenta las muestras de excitación inicial (patrón de
	// cuatro direcciones) que hacen identificable el modelo.
	autoguiaCalib int
	// Modo discreto: el juego cuantiza la inclinación a su dirección dominante,
	// así que se busca entre las 8 direcciones la que acerque a la puerta.
	autoguiaDiscreto bool
	autoguiaDir      int = -1
	autoguiaMejor    float64
	autoguiaCuenta   int
	// Modo conmutado: alterna la dirección dominante A (sube y) y C (sube x)
	// según la coordenada que falte para la puerta.
	autoguiaModos      bool
	autoguiaModoActual int
	// Conmutación por velocidad: se cambia de modo si la velocidad observada no
	// apunta al objetivo, en vez de esperar a que la posición mejore.
	autoguiaVelModos  bool
	autoguiaVelModo   int
	autoguiaVelCuenta int
	// Modo impulso: fuerza en fase con la velocidad (bombea energía en el
	// cuenco) sesgada hacia el objetivo, con el mapeo cruzado medido
	// (acel X mueve +y; acel Y mueve −x con ganancia ~4×).
	autoguiaImpulso bool
	// autoguiaPararNivel detiene el piloto al entrar en un nivel: deja el
	// acelerómetro neutro para observar/capturar la bola en reposo.
	autoguiaPararNivel bool
	// autoguiaBarrido aplica inclinaciones constantes ciclando 8 direcciones
	// cada autoguiaBarridoCada muestras: caracteriza la respuesta del nivel
	// sin realimentación (qué dirección saca la bola del cuenco y hacia dónde).
	autoguiaBarrido       bool
	autoguiaBarridoCada   int = 16
	autoguiaBarridoCuenta int
	autoguiaBarridoModo   int
	// Modo thumb pad: en vez de escribir el acelerómetro, entrega toques reales
	// al pad virtual con coordenadas calculadas en el bucle a partir de la
	// posición de la bola y la puerta. El pad guarda (touch_y, touch_x) enteros
	// y sólo acepta toques dentro de ±90 de su centro medido (384,128).
	autoguiaPad      bool
	autoguiaPadBusca bool
	autoguiaPadBegan bool
	autoguiaPadX     float64
	autoguiaPadY     float64
	autoguiaPadVela  float64
	autoguiaPadTurn  float64
	autoguiaPadSigno float64 = 1
	// Búsqueda ciega sobre los modos del pad (vela × giro): se mantiene el modo
	// mientras mejore la distancia y se rota tras una ventana sin mejora.
	autoguiaPadModo   int
	autoguiaPadDwell  int
	autoguiaPadMejor  float64 = math.Inf(1)
	autoguiaPadDwellN int     = 100
	// Con IOS_AUTOGUIA_THETA (grados) el desfase se fija y no se estima:
	// sirve para probar el mapeo medido sin que los rebotes lo contaminen.
	autoguiaObj2Desde uint64 // a partir de este paso el objetivo es OBJETIVO2
	// Ruta por waypoints: "x,y;x,y;…" se sigue en orden en el nivel.
	autoguiaRuta      [][2]float64
	autoguiaRutaIdx   int
	autoguiaThetaFijo bool
	autoguiaThetaGrad float64
	autoguiaVMax      float64 = 3
	teleportOn        bool
	teleportPaso      uint64
	teleportX         float32
	teleportY         float32
	teleportZ         float32
	enSondaLectura    bool
	roturasVistas     int
	paresVistos       int
	colisionesVistas  int
	bolaCada          int
	acelVecCada       int
	widgets           int
	puntos            int
	fontprint         int
	fontbuild         int
	cargando          int
	inicializaciones  int
	progreso          int
	acelPaso          int
	acelEnX           float32
	giroEn            bool
	soloGiro          bool
	acelEnY           float32
	fisApliques       int
	reinicioPaso      int
	rangoDesde        uint32
	rangoCap          int = 8
	rangoRo           uint32
	rangoVistos       int
	rangoHasta        uint32
	contarPCs         []uint32
	contarCada        int = 1000000
	cuentasPC         map[uint32][]int
	touchVistos       int
	verAlerta         = os.Getenv("IOS_DUMP_ALERTA") != ""
	alertaClickPaso   uint64
	alertaClickIdx    uint32
	alertaClickCada   int
	alertaClickHecho  bool
	// IOS_ALERTA_AUTO pulsa el botón 0 de cada alerta visible por la ruta del
	// delegado real, con enfriamiento: cubre los flujos de calibración y fin
	// de nivel sin depender del paso exacto en que aparece cada alerta.
	alertaAuto       bool
	alertaAutoCada   uint64 = 2000000
	alertaAutoUltimo uint64
	alertaAutoObj    uint32
	alertaAutoTitulo uint32
	alertaAutoBoton  uint32
	// IOS_SONDA_CADA imprime telemetría de la bola y del reloj de nivel cada
	// N pasos; IOS_PNG_CADA guarda una captura del framebuffer en IOS_PNG_DIR.
	sondaCada int
	// perfilFisicaCada (IOS_PERFIL_FISICA) imprime una fila TSV por muestra
	// con el balance de la bola: entrada, regulador, gravedad y vectores del
	// cuerpo rígido. Pensado para el laboratorio determinista de navegación.
	perfilFisicaCada int
	pngCada          int
	pngDir           string
	// IOS_REPL convierte el arnés en una plataforma interactiva: al llegar a
	// replHasta imprime el estado y espera un comando por stdin ("run N",
	// "acel x y [z]", "click", "png ruta", "toque x,y", "sonda", "quit").
	// Permite muchas pruebas de control dentro de una sola corrida larga.
	replActivo bool
	replHasta  uint64
	replLector *bufio.Reader
	// traceCuerpos registra las llamadas de alta/baja de cuerpos en el mundo
	// (addRigidBody/removeRigidBody) con el puntero del cuerpo: explica si la
	// bola y los objetos del nivel acaban registrados en el mismo mundo.
	traceCuerpos  bool
	acelSecuencia []acelEnPaso
	accionesProg  []accionEnPaso
	toquesProg    []toqueEnPaso
	trazaPC       uint32
	trazaN        int = 400
	trazaRestante int
	dirVigilada   uint32
	valorVigilado uint32
	tocX, tocY    float32
	tocCada       int
	tocDesde      int
	tocMovimiento bool
	tocBegan      bool
	tocBeganHecho bool
	accion        string
	accionPaso    int
)

// escrituraPaso es una escritura de memoria programada en un paso concreto
// (IOS_ESCRIBE_PASO="paso:dir_hex:valor_hex;..."): permite experimentos de
// control con estado conocido justo antes de una instrucción.
// pasoPC guarda la primera ejecución de una dirección: la palabra tal como
// estaba entonces (la app parchea código) y el modo.
type pasoPC struct {
	palabra uint32
	thumb   bool
}

var pcsVistos = map[uint32]pasoPC{}

type escrituraPaso struct {
	paso  int
	dir   uint32
	valor uint32
}

// acelEnPaso es un cambio programado del acelerómetro emulado
// (IOS_ACEL_SECUENCIA), para recorrer orientaciones durante la calibración.
type acelEnPaso struct {
	paso int
	x, y float32
}

// accionEnPaso es un selector del delegate programado en un paso
// (IOS_ACCIONES="paso:selector;paso:selector").
type accionEnPaso struct {
	paso int
	sel  string
}

// toqueEnPaso es un toque programado en un paso concreto
// (IOS_TOQUES="paso:x,y[:inicio|movimiento];..."). Sin selector se entrega
// touchesEnded, igual que IOS_TOUCH; "inicio"/"movimiento" permiten encadenar
// una pulsación sostenida (began → moved) sobre la misma coordenada o no.
type toqueEnPaso struct {
	paso int
	x, y float32
	sel  string
}

// llamadaEnPaso permite invocar una función nativa del binario en un paso
// concreto con R0/R1 dados: sirve para ejecutar callbacks de la app cuyo
// llamador no está modelado (p. ej. la actualización del thumb pad).
type llamadaEnPaso struct {
	paso   int
	dir    uint32
	r0, r1 uint32
}

var llamadasProg []llamadaEnPaso

// enNivel1 indica si la app está en level1 (_currentlevel==0x71728): las
// sondas del par de la bola se acotan ahí para no agotar su tope en el hub.
func enNivel1(m *maquina.Maquina) bool {
	if nivelDir == 0 {
		if d, hay := m.Simbolo("_currentlevel"); hay {
			nivelDir = d
		}
	}
	return nivelDir != 0 && m.Memoria.Leer32(nivelDir) == 0x71728
}

// proxyDePlaca localiza el proxy de broadphase de la placa start por su
// posición en el nivel (34.12,-1.949,2.456): el índice del asset es estable
// pero no se depende de él.
func proxyDePlaca(m *maquina.Maquina) uint32 {
	if proxyPlaca != 0 {
		return proxyPlaca
	}
	if sio := m.Memoria.Leer32(0x8FE8C); sio != 0 {
		if nivel := m.Memoria.Leer32(sio + 0x1C0); nivel != 0 {
			n, lista := m.Memoria.Leer32(nivel+0x84), m.Memoria.Leer32(nivel+0x88)
			f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
			for k := uint32(0); k < n; k++ {
				o := m.Memoria.Leer32(lista + k*4)
				if o == 0 {
					continue
				}
				tr := m.Memoria.Leer32(o + 0x10C)
				if tr == 0 {
					continue
				}
				v := m.Memoria.Leer32(tr)
				if math.Abs(float64(f(v)-34.12)) < 0.5 && math.Abs(float64(f(v+4)+1.949)) < 0.5 {
					if fis := m.Memoria.Leer32(o + 0x110); fis != 0 {
						if rb := m.Memoria.Leer32(fis + 0x28); rb != 0 {
							proxyPlaca = m.Memoria.Leer32(rb + 0xBC)
						}
					}
					break
				}
			}
		}
	}
	return proxyPlaca
}

// capDesdeEnv lee un tope de salida de sonda con valor por defecto.
func capDesdeEnv(nombre string, porDefecto int) int {
	if v, err := strconv.Atoi(os.Getenv(nombre)); err == nil && v > 0 {
		return v
	}
	return porDefecto
}

func init() {
	if s := os.Getenv("IOS_SONDA_DESDE"); s != "" {
		sondaDesde, _ = strconv.ParseUint(s, 10, 64)
	}
	if s := os.Getenv("IOS_BOX2_DESDE"); s != "" {
		// Ventana del volcado de cajas: el arranque ya consume el tope.
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			box2Desde = v
		}
	}
	if s := os.Getenv("IOS_BOX2_MIN"); s != "" {
		// Solo vuelca pares con alguna caja de semieje menor que el umbral.
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			box2Min = v
		}
	}
	if s := os.Getenv("IOS_BOX2_CAP"); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			box2Cap = v
		}
	}
	if s := os.Getenv("IOS_DUMP_MENU"); s != "" && s != "1" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			menuPaso = n
		}
	}
	if s := os.Getenv("IOS_ESCRIBE_PASO"); s != "" {
		for _, trozo := range strings.Split(s, ";") {
			var e escrituraPaso
			if _, err := fmt.Sscanf(strings.TrimSpace(trozo), "%d:%x:%x", &e.paso, &e.dir, &e.valor); err == nil {
				escriturasPaso = append(escriturasPaso, e)
			}
		}
	}
	if s := os.Getenv("IOS_MEM_DESDE"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			memDesde = v
		}
	}
	if s := os.Getenv("IOS_MEM_HASTA"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			memHasta = v
		}
	}
	if s := os.Getenv("IOS_MEM_TRACE"); s != "" {
		// "dir:longitud:cada" en hexadecimal para dir/longitud.
		var dir, longitud uint32
		var cada int
		if _, err := fmt.Sscanf(s, "%x:%x:%d", &dir, &longitud, &cada); err == nil && dir != 0 && cada > 0 {
			memDir, memCada = dir, cada
			if longitud > 0 {
				memLen = longitud
			}
		}
	}
	if s := os.Getenv("IOS_SP_TRACE"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			spCada = n
		}
	}
	if s := os.Getenv("IOS_MUESTREO_RECOMP"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			muestreoPC = n
		}
	}
	if s := os.Getenv("IOS_MEM_RESUMEN"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			memResumenCada = n
		}
	}
	if s := os.Getenv("IOS_HOOK_DIR"); s != "" {
		// Dirección fija a vigilar por escrituras (p. ej. una tabla de
		// punteros del HLE); activa el hook aunque no haya ventana de bola.
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			hookObjetivo = uint32(v)
			hookEscritura = true
			hookActivo = true
			hookFijo = true
		}
	}
	if s := os.Getenv("IOS_HOOK_READ"); s != "" {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			leerDir = uint32(v)
		}
	}
	if s := os.Getenv("IOS_HOOK_READ_LEN"); s != "" {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil && v > 0 {
			leerLen = uint32(v)
		}
	}
	if s := os.Getenv("IOS_HOOK_CAP"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			hookCap = n
		}
	}
	if s := os.Getenv("IOS_HOOK_LEN"); s != "" {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil && v > 0 {
			hookLongitud = uint32(v)
		}
	}
	if s := os.Getenv("IOS_HOOK_PC"); s != "" {
		// "min:max" en hex: acota el hook a los PC de un rango (p. ej. el
		// código de la app frente a Bullet o al solver).
		if trozos := strings.SplitN(s, ":", 2); len(trozos) == 2 {
			d, err1 := strconv.ParseUint(strings.TrimSpace(trozos[0]), 0, 32)
			h, err2 := strconv.ParseUint(strings.TrimSpace(trozos[1]), 0, 32)
			if err1 == nil && err2 == nil {
				hookPCMin, hookPCMax = uint32(d), uint32(h)
			}
		}
	}
	if s := os.Getenv("IOS_HOOK_DESDE"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			hookDesde = v
		}
	}
	if s := os.Getenv("IOS_HOOK_HASTA"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			hookHasta = v
		}
	}
	if s := os.Getenv("IOS_HOOK_VEL"); s != "" {
		// "desde:hasta" en decimal para acotar la ventana del hook.
		var desde, hasta int
		if _, err := fmt.Sscanf(s, "%d:%d", &desde, &hasta); err == nil && desde > 0 && hasta > desde {
			hookVelDesde, hookVelHasta = desde, hasta
		}
	}
	if s := os.Getenv("IOS_HOOK_BOLA"); s != "" {
		// Offset (hex) dentro del btRigidBody de la bola que se vigila por
		// escrituras; se arma en cuanto la bola existe.
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			hookBolaOff = uint32(v)
			hookEscritura = true
		}
	}
	if s := os.Getenv("IOS_DUMP_LOOKAT_DESDE"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			lookAtDesde = n
		}
	}
	if s := os.Getenv("IOS_DUMP_LOOKAT_DIR"); s != "" {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			lookAtDir = uint32(v)
		}
	}
	if s := os.Getenv("IOS_DUMP_OBJ_DIR"); s != "" {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			objetoDir = uint32(v)
		}
	}
	if s := os.Getenv("IOS_MAN_FILTRO"); s != "" {
		// Cuerpo (dirección hex) al que se acota el volcado de manifold.
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			manFiltro = uint32(v)
		}
	}
	if s := os.Getenv("IOS_ALERTA_CLICK"); s != "" {
		// "indice:paso[:cada]" en decimal: clic del botón índice desde ese
		// paso y, si se indica cadencia, repetido cada `cada` pasos.
		var indice uint32
		var paso uint64
		var cada int
		partes := strings.Split(s, ":")
		ok := len(partes) >= 2
		if ok {
			if _, err := fmt.Sscanf(partes[0], "%d", &indice); err != nil {
				ok = false
			}
			if _, err := fmt.Sscanf(partes[1], "%d", &paso); err != nil {
				ok = false
			}
			if len(partes) > 2 {
				if _, err := fmt.Sscanf(partes[2], "%d", &cada); err != nil {
					cada = 0
				}
			}
		}
		if ok {
			alertaClickIdx, alertaClickPaso, alertaClickCada = indice, paso, cada
		}
	}
	alertaAuto = os.Getenv("IOS_ALERTA_AUTO") != ""
	if s := os.Getenv("IOS_ALERTA_AUTO_CADA"); s != "" {
		if n, err := strconv.ParseUint(s, 10, 64); err == nil && n > 0 {
			alertaAutoCada = n
		}
	}
	if s := os.Getenv("IOS_SONDA_CADA"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			sondaCada = n
		}
	}
	if s := os.Getenv("IOS_PERFIL_FISICA"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			perfilFisicaCada = n
		}
	}
	if s := os.Getenv("IOS_PNG_CADA"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			pngCada = n
		}
	}
	pngDir = os.Getenv("IOS_PNG_DIR")
	replActivo = os.Getenv("IOS_REPL") != ""
	if replActivo {
		replLector = bufio.NewReader(os.Stdin)
	}
	traceCuerpos = os.Getenv("IOS_TRACE_CUERPOS") != ""
	if s := os.Getenv("IOS_ACEL_SECUENCIA"); s != "" {
		// "paso:x,y;paso:x,y;…": cambia el acelerómetro en pasos concretos,
		// necesario para recorrer las orientaciones de la calibración.
		for _, trozo := range strings.Split(s, ";") {
			var e acelEnPaso
			var x, y float64
			if _, err := fmt.Sscanf(strings.TrimSpace(trozo), "%d:%f,%f", &e.paso, &x, &y); err == nil {
				e.x, e.y = float32(x), float32(y)
				acelSecuencia = append(acelSecuencia, e)
			}
		}
	}
	if s := os.Getenv("IOS_LLAMADA"); s != "" {
		// "paso:dir:r0:r1;…" en hexadecimal salvo el paso.
		for _, trozo := range strings.Split(s, ";") {
			var e llamadaEnPaso
			if _, err := fmt.Sscanf(strings.TrimSpace(trozo), "%d:%x:%x:%x", &e.paso, &e.dir, &e.r0, &e.r1); err == nil {
				llamadasProg = append(llamadasProg, e)
			}
		}
	}
	if s := os.Getenv("IOS_TOQUES"); s != "" {
		// "paso:x,y[:inicio|movimiento];...": secuencia de toques para flujos de
		// UI que necesitan más de un punto (p. ej. abrir menú y pulsar opción).
		for _, trozo := range strings.Split(s, ";") {
			trozo = strings.TrimSpace(trozo)
			if trozo == "" {
				continue
			}
			var e toqueEnPaso
			resto := trozo
			if k := strings.IndexByte(resto, ':'); k > 0 {
				if _, err := fmt.Sscanf(resto[:k], "%d", &e.paso); err != nil {
					continue
				}
				resto = resto[k+1:]
			} else {
				continue
			}
			e.sel = "ended"
			if k := strings.LastIndexByte(resto, ':'); k >= 0 {
				e.sel = resto[k+1:]
				resto = resto[:k]
			}
			var x, y float64
			if _, err := fmt.Sscanf(resto, "%f,%f", &x, &y); err != nil {
				continue
			}
			e.x, e.y = float32(x), float32(y)
			toquesProg = append(toquesProg, e)
		}
	}
	if s := os.Getenv("IOS_ACCIONES"); s != "" {
		// "paso:selector;…": acciones del delegate en pasos concretos, para
		// encadenar p. ej. calibclick: y después closemenu: (despausar).
		for _, trozo := range strings.Split(s, ";") {
			partes := strings.SplitN(strings.TrimSpace(trozo), ":", 2)
			if len(partes) != 2 || partes[1] == "" {
				continue
			}
			var e accionEnPaso
			if _, err := fmt.Sscanf(partes[0], "%d", &e.paso); err == nil {
				e.sel = partes[1]
				accionesProg = append(accionesProg, e)
			}
		}
	}
	if s := os.Getenv("IOS_TRACE_PC"); s != "" {
		// Arranca la traza con banco VFP al alcanzar este PC: imprescindible
		// cuando el paso exacto varía entre corridas.
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			trazaPC = uint32(v)
		}
	}
	if s := os.Getenv("IOS_TRACE_N"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			trazaN = n
		}
	}
	if s := os.Getenv("IOS_WATCH_DINAMICA_OFF"); s != "" {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			watchDinamicaOff = uint32(v)
		}
	}
	if s := os.Getenv("IOS_BOLA_XFORM"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			bolaXformPaso = n
		}
	}
	if s := os.Getenv("IOS_BOLA_TRACE"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			bolaTraceCada = n
		}
	}
	if s := os.Getenv("IOS_DUMP_ACEL_VEC"); s != "" {
		// Cadencia de la sonda del vector de aceleración que consume la física
		// de la app (_sio2 -> +0x1B8 -> +0x14 -> {x,y,z}).
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			acelVecCada = n
		}
	}
	breakGrande = os.Getenv("IOS_BREAK_BIG") != ""
	if s := os.Getenv("IOS_BALL_EVERY"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			intervaloBola = n
		}
	}
	if s := os.Getenv("IOS_BREAK_PC"); s != "" {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			dirRotura = uint32(v)
		}
	}
	if s := os.Getenv("IOS_TOUCH"); s != "" {
		var x, y float64
		if _, err := fmt.Sscanf(s, "%f,%f", &x, &y); err == nil {
			tocX, tocY = float32(x), float32(y)
			tocCada = 1000000
		}
	}
	tocMovimiento = os.Getenv("IOS_TOUCH_MOVED") != ""
	tocBegan = os.Getenv("IOS_TOUCH_BEGAN") != ""
	if s := os.Getenv("IOS_TOUCH_EVERY"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			tocCada = n
		}
	}
	if s := os.Getenv("IOS_TOUCH_DESDE"); s != "" {
		// Paso a partir del cual se inyectan toques: permite enviar el
		// touchesBegan cuando la HUD del pad ya existe.
		if n, err := strconv.Atoi(s); err == nil && n >= 0 {
			tocDesde = n
		}
	}
	if s := os.Getenv("IOS_ACTION"); s != "" {
		accion = s
		accionPaso = 1000000
	}
	if s := os.Getenv("IOS_REINICIO_PASO"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			reinicioPaso = n
		}
	}
	if s := os.Getenv("IOS_ACEL_PASO"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			acelPaso = n
		}
	}
	if s := os.Getenv("IOS_ACEL_EN"); s != "" {
		var x, y float64
		if _, err := fmt.Sscanf(s, "%f,%f", &x, &y); err == nil {
			acelEnX, acelEnY = float32(x), float32(y)
		}
	}
	giroEn = os.Getenv("IOS_GIRO_EN") != ""
	soloGiro = os.Getenv("IOS_SOLO_GIRO") != ""
	if s := os.Getenv("IOS_BOLA_CADA"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			bolaCada = n
		}
	}
	if s := os.Getenv("IOS_ACTION_STEP"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			accionPaso = n
		}
	}
	if s := os.Getenv("IOS_COUNT_PC"); s != "" {
		// Lista separada por comas: cuenta varios PCs en la misma corrida.
		for _, trozo := range strings.Split(s, ",") {
			if v, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(trozo), "0x"), 16, 32); err == nil {
				contarPCs = append(contarPCs, uint32(v))
			}
		}
		cuentasPC = make(map[uint32][]int, len(contarPCs))
	}
	if s := os.Getenv("IOS_COUNT_CADA"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			contarCada = n
		}
	}
	if s := os.Getenv("IOS_WATCH_ADDR"); s != "" {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			dirVigilada = uint32(v)
		}
	}
	if s := os.Getenv("IOS_SCAN_VALOR"); s != "" {
		// Búsqueda de un valor de 32 bits en toda la memoria al final de la
		// corrida: localiza punteros a callbacks (p.ej. templates de widgets).
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			scanValor = uint32(v)
			scanValorOn = true
		}
	}
	if s := os.Getenv("IOS_AUTOGUIA"); s != "" {
		// Piloto automático de inclinación: sólo mueve el acelerómetro (entrada
		// legal), nunca el enganche de meta.
		autoguiaActiva = true
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			autoguiaAmp = v
		}
	}
	if s := os.Getenv("IOS_AUTOGUIA_CADA"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			autoguiaCada = n
		}
	}
	autoguiaDiscreto = os.Getenv("IOS_AUTOGUIA_DISCRETO") != ""
	autoguiaModos = os.Getenv("IOS_AUTOGUIA_MODOS") != ""
	autoguiaVelModos = os.Getenv("IOS_AUTOGUIA_VELMODOS") != ""
	autoguiaImpulso = os.Getenv("IOS_AUTOGUIA_IMPULSO") != ""
	autoguiaPararNivel = os.Getenv("IOS_AUTOGUIA_PARAR_NIVEL") != ""
	autoguiaBarrido = os.Getenv("IOS_AUTOGUIA_BARRIDO") != ""
	if s := os.Getenv("IOS_AUTOGUIA_BARRIDO_CADA"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			autoguiaBarridoCada = n
		}
	}
	autoguiaPad = os.Getenv("IOS_AUTOGUIA_PAD") != ""
	autoguiaPadBusca = os.Getenv("IOS_AUTOGUIA_PAD_BUSCA") != ""
	if s := os.Getenv("IOS_AUTOGUIA_PAD_SIGNO"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			autoguiaPadSigno = v
		}
	}
	if s := os.Getenv("IOS_AUTOGUIA_OBJETIVO"); s != "" {
		fmt.Sscanf(s, "%f,%f", &autoguiaObjX, &autoguiaObjY)
	}
	if s := os.Getenv("IOS_AUTOGUIA_RUTA"); s != "" {
		for _, trozo := range strings.Split(s, ";") {
			var x, y float64
			if _, err := fmt.Sscanf(strings.TrimSpace(trozo), "%f,%f", &x, &y); err == nil {
				autoguiaRuta = append(autoguiaRuta, [2]float64{x, y})
			}
		}
	}
	if s := os.Getenv("IOS_AUTOGUIA_OBJETIVO2_DESDE"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			autoguiaObj2Desde = v
		}
	}
	if s := os.Getenv("IOS_AUTOGUIA_OBJETIVO2"); s != "" {
		// Segundo objetivo (meta del nivel) al que se conmuta cuando la app
		// publica la posición de la bola en _ballx/_bally (fuera del hub).
		if _, err := fmt.Sscanf(s, "%f,%f", &autoguiaObj2X, &autoguiaObj2Y); err == nil {
			autoguiaObj2 = true
		}
	}
	if s := os.Getenv("IOS_AUTOGUIA_THETA"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			autoguiaThetaFijo = true
			autoguiaThetaGrad = v
			autoguiaTheta = v * math.Pi / 180
		}
	}
	if s := os.Getenv("IOS_AUTOGUIA_VMAX"); s != "" {
		// Tope de la velocidad deseada del piloto (por defecto 3): un valor
		// mayor permite alcanzar el anillo de puertas del hub.
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			autoguiaVMax = v
		}
	}
	if s := os.Getenv("IOS_TELEPORT"); s != "" {
		// "paso:x:y:z" (paso decimal, coordenadas float): coloca la bola en el
		// paso indicado usando la dirección real que da CuerpoBola.
		if _, err := fmt.Sscanf(s, "%d:%f:%f:%f", &teleportPaso, &teleportX, &teleportY, &teleportZ); err == nil {
			teleportOn = true
		}
	}
	if s := os.Getenv("IOS_BREAK_RANGE_RO"); s != "" {
		// Filtro opcional por R0: sólo imprime cuando el registro coincide.
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			rangoRo = uint32(v)
		}
	}
	if s := os.Getenv("IOS_BREAK_RANGE_CAP"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			rangoCap = n
		}
	}
	if s := os.Getenv("IOS_STEP_RANGE"); s != "" {
		var desde, hasta uint64
		if _, err := fmt.Sscanf(s, "%d:%d", &desde, &hasta); err == nil {
			pasoDesde, pasoHasta = desde, hasta
		}
	}
	if s := os.Getenv("IOS_STEP_CAP"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			pasoCap = n
		}
	}
	if s := os.Getenv("IOS_BREAK_STEP"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil && v > 0 {
			pasoRotura = v
		}
	}
	if s := os.Getenv("IOS_BREAK_RANGE"); s != "" {
		partes := strings.Split(s, ",")
		if len(partes) == 2 {
			if a, e1 := strconv.ParseUint(strings.TrimPrefix(partes[0], "0x"), 16, 32); e1 == nil {
				if b, e2 := strconv.ParseUint(strings.TrimPrefix(partes[1], "0x"), 16, 32); e2 == nil {
					rangoDesde, rangoHasta = uint32(a), uint32(b)
				}
			}
		}
	}
}

// recompilableA32 replica el subconjunto que acepta recompilador.CompilarA32
// (registros r0..r3, sin actualizar banderas). Sirve para medir qué parte del
// código que de verdad se ejecuta podría recompilarse tal cual.
func recompilableA32(instr cpu.Instruccion) bool {
	if !instr.Valida || instr.ActualizarFlags {
		return false
	}
	regs := func(lista ...uint8) bool {
		for _, r := range lista {
			if r > 3 {
				return false
			}
		}
		return true
	}
	fuente := func() bool {
		if instr.Tipo == cpu.OperandoInmediato {
			return true
		}
		return regs(instr.Rm)
	}
	switch instr.Operacion {
	case cpu.OperacionMOV:
		return regs(instr.Rd) && fuente()
	case cpu.OperacionADD, cpu.OperacionSUB, cpu.OperacionAND, cpu.OperacionORR,
		cpu.OperacionEOR, cpu.OperacionBIC:
		return regs(instr.Rd, instr.Rn) && fuente()
	case cpu.OperacionMVN:
		return regs(instr.Rd, instr.Rm)
	case cpu.OperacionSTR:
		return regs(instr.Rd, instr.Rn)
	}
	return false
}

// guardarPNG escribe el framebuffer emulado (recortado al viewport activo)
// como PNG: lo usan el volcado final y las capturas periódicas de IOS_PNG_CADA.
func guardarPNG(m *maquina.Maquina, ruta string) error {
	if m.HLE.Ancho <= 0 || m.HLE.Alto <= 0 {
		return fmt.Errorf("sin framebuffer (ancho=%d alto=%d)", m.HLE.Ancho, m.HLE.Alto)
	}
	datos := m.HLE.Framebuffer
	if m.HLE.Pixeles == 0 && len(m.HLE.UltimoFramebuffer) == len(datos) {
		datos = m.HLE.UltimoFramebuffer
	}
	// El buffer sólo crece con glViewport: recortarlo al viewport activo
	// evita contar píxeles rancios de un tamaño anterior.
	if n := m.HLE.Ancho * m.HLE.Alto * 4; n > 0 && n <= len(datos) {
		datos = datos[:n]
	}
	img := image.NewNRGBA(image.Rect(0, 0, m.HLE.Ancho, m.HLE.Alto))
	copy(img.Pix, datos)
	f, err := os.Create(ruta)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// replEstado imprime una línea compacta con lo que un driver externo necesita
// para decidir el siguiente comando.
func replEstado(m *maquina.Maquina, paso int) {
	linea := fmt.Sprintf("REPL paso=%d pares=%d", paso, paresTotales)
	if _, loc, cuerpo, ok := m.CuerpoBola(); ok {
		f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
		// La velocidad lineal del btRigidBody está en +0x130..+0x138 y la
		// angular en +0x140..+0x148 (orden de btRigidBody, verificado en
		// setupRigidBody y con los datos: +0x130 sigue la trayectoria y
		// alcanza 100+ u/s; +0x140 es perpendicular y pequeña al rodar).
		linea += fmt.Sprintf(" bola=%.3f,%.3f,%.3f rb=0x%X v=%.3f,%.3f,%.3f w=%.3f,%.3f,%.3f activ=%d grav=%.2f,%.2f,%.2f invm=%.4f",
			f(loc), f(loc+4), f(loc+8), cuerpo, f(cuerpo+0x130), f(cuerpo+0x134), f(cuerpo+0x138),
			f(cuerpo+0x140), f(cuerpo+0x144), f(cuerpo+0x148),
			m.Memoria.Leer32(cuerpo+0xD4), f(cuerpo+0x174), f(cuerpo+0x178), f(cuerpo+0x17C),
			f(cuerpo+0x150))
	} else {
		linea += " sin-bola"
	}
	for _, nombre := range []string{"_currentlevel", "_level_time", "_par", "_paused", "_calibmode", "_use_thumb_pad"} {
		if dir, ok := m.Simbolo(nombre); ok {
			linea += fmt.Sprintf(" %s=%d", nombre, int32(m.Memoria.Leer32(dir)))
			if nombre == "_currentlevel" {
				// Nombre textual del nivel: _currentlevel es un char* (las
				// direcciones cambian entre ejecuciones, el texto no).
				linea += fmt.Sprintf(" nivel=%q", leerTextoPRUEBA(func(d uint32) byte { return m.Memoria.Leer8(d) }, m.Memoria.Leer32(dir)))
			}
		}
	}
	for _, nombre := range []string{"_ballx", "_bally"} {
		if dir, ok := m.Simbolo(nombre); ok {
			linea += fmt.Sprintf(" %s=%.2f", nombre, math.Float32frombits(m.Memoria.Leer32(dir)))
		}
	}
	// Coordenadas que el juego guarda del pad táctil: confirma qué toque
	// recibió la app en modo thumb pad (sin depender del render).
	for _, nombre := range []string{"_thumb_pad_x", "_thumb_pad_y"} {
		if dir, ok := m.Simbolo(nombre); ok {
			linea += fmt.Sprintf(" %s=%d", strings.TrimPrefix(nombre, "_"), int32(m.Memoria.Leer32(dir)))
		}
	}
	// Salidas del regulador de update_physics: qué aceleración pide la app
	// con la inclinación actual. Solo si el binario tiene esos símbolos.
	for _, nombre := range []string{
		"_vel_offset",
		"__ZZ14update_physicsvE20regulated_vel_accel",
		"__ZZ14update_physicsvE20regulated_turn_accel",
		"__ZZ14update_physicsvE9old_x_dir",
		"__ZZ14update_physicsvE9old_y_dir",
	} {
		dir, ok := m.Simbolo(nombre)
		if !ok {
			continue
		}
		corto := nombre
		if i := strings.LastIndex(corto, "E"); i >= 0 {
			corto = corto[i+1:]
		}
		linea += fmt.Sprintf(" %s=%.4f", strings.TrimPrefix(corto, "_"),
			math.Float32frombits(m.Memoria.Leer32(dir)))
	}
	if a := m.HLE.Alerta; a != nil && a.Visible {
		linea += fmt.Sprintf(" alerta=%q", m.TextoHLE(a.Titulo))
	}
	fmt.Println(linea)
}

// replComando atiende un comando del driver externo en el paso indicado.
// Devuelve true para terminar la corrida. paso apunta al índice del bucle:
// cargar un snapshot lo reajusta para que los guiones por paso sigan
// alineados con el estado restaurado.
func replComando(m *maquina.Maquina, paso *int, hasta *uint64) bool {
	for {
		replEstado(m, *paso)
		fmt.Println("repl>")
		texto, err := replLector.ReadString('\n')
		texto = strings.TrimSpace(texto)
		if err != nil && texto == "" {
			return true
		}
		campos := strings.Fields(texto)
		if len(campos) == 0 {
			continue
		}
		if campo, ok := ejecutarEntrada(m, campos); ok {
			if replayGrabando {
				replayEntradas = append(replayEntradas, entradaReplay{Paso: m.Pasos - replayBase, Comando: campo})
			}
			fmt.Printf("REPL entrada=%s\n", campo)
			continue
		}
		if replSnapshot(m, campos, paso, hasta) {
			continue
		}
		if manejado, lanzar := replReplay(m, campos, paso, hasta); manejado {
			if lanzar {
				return false
			}
			continue
		}
		switch campos[0] {
		case "run":
			n := uint64(1000000)
			if len(campos) > 1 {
				if v, err := strconv.ParseUint(campos[1], 10, 64); err == nil {
					n = v
				}
			}
			*hasta = uint64(*paso) + n
			return false
		case "reloj":
			if len(campos) > 1 {
				if v, err := strconv.ParseUint(campos[1], 10, 32); err == nil {
					antes := m.TiempoEmuladoMs()
					m.FijarMsPorCuadro(uint32(v))
					fmt.Printf("REPL reloj=%d ms emulado=%d->%d\n", v, antes, m.TiempoEmuladoMs())
				}
			}
		case "obj":
			if sio := m.Memoria.Leer32(0x8FE8C); sio != 0 {
				if nivel := m.Memoria.Leer32(sio + 0x1C0); nivel != 0 {
					volcarObjetos(m, m.Memoria.Leer32(nivel+0x84), m.Memoria.Leer32(nivel+0x88))
				} else {
					fmt.Println("REPL sin nivel cargado")
				}
			} else {
				fmt.Println("REPL sin sio2")
			}
		case "formas":
			if sio := m.Memoria.Leer32(0x8FE8C); sio != 0 {
				if nivel := m.Memoria.Leer32(sio + 0x1C0); nivel != 0 {
					volcarFormas(m, m.Memoria.Leer32(nivel+0x84), m.Memoria.Leer32(nivel+0x88))
				}
			}
		case "teleporta":
			if len(campos) >= 4 {
				var x, y, z float32
				if _, err := fmt.Sscanf(campos[1]+" "+campos[2]+" "+campos[3], "%f %f %f", &x, &y, &z); err == nil {
					ok, okT, okA := teleportarBola(m, x, y, z)
					if ok {
						fmt.Printf("REPL teleporta=%v,%v,%v transform=%v activa=%v\n", x, y, z, okT, okA)
					} else {
						fmt.Println("REPL teleporta sin bola")
					}
				}
			}
		case "par":
			// ¿Existe una entrada de pair cache entre el proxy de la bola y el
			// de otro objeto del nivel? Se busca el proxy de la bola y se mira
			// si el otro está a ±12 bytes (btBroadphasePair son 3 palabras).
			if len(campos) > 1 {
				sio := m.Memoria.Leer32(0x8FE8C)
				nivel := uint32(0)
				if sio != 0 {
					nivel = m.Memoria.Leer32(sio + 0x1C0)
				}
				_, _, bola, okBola := m.CuerpoBola()
				proxyBola := uint32(0)
				if okBola {
					proxyBola = m.Memoria.Leer32(bola + 0xBC)
				}
				proxyOtro, rbOtro := uint32(0), uint32(0)
				if nivel != 0 {
					n, lista := m.Memoria.Leer32(nivel+0x84), m.Memoria.Leer32(nivel+0x88)
					indice, errIndice := strconv.ParseUint(campos[1], 10, 32)
					for k := uint32(0); k < n && proxyOtro == 0; k++ {
						o := m.Memoria.Leer32(lista + k*4)
						if o == 0 {
							continue
						}
						cadena := func(dir uint32) string {
							var b []byte
							for j := uint32(0); j < 40; j++ {
								ch := m.Memoria.Leer8(dir + j)
								if ch == 0 || ch < 32 || ch > 126 {
									break
								}
								b = append(b, ch)
							}
							return string(b)
						}
						if errIndice == nil {
							if k != uint32(indice) {
								continue
							}
						} else if !strings.Contains(cadena(o), campos[1]) {
							continue
						}
						if fis := m.Memoria.Leer32(o + 0x110); fis != 0 {
							rbOtro = m.Memoria.Leer32(fis + 0x28)
							if rbOtro != 0 {
								proxyOtro = m.Memoria.Leer32(rbOtro + 0xBC)
							}
						}
					}
				}
				fmt.Printf("PARCABEZAS bola=0x%X proxyBola=0x%X otro=0x%X proxyOtro=0x%X\n",
					bola, proxyBola, rbOtro, proxyOtro)
				if proxyBola != 0 && proxyOtro != 0 {
					tam := m.Memoria.Tamano()
					encontrados := 0
					for dir := uint32(0); dir+4 <= tam && encontrados < 20; dir += 4 {
						if m.Memoria.Leer32(dir) != proxyBola {
							continue
						}
						for d := int64(-12); d <= 12; d += 4 {
							q := int64(dir) + d
							if q < 0 || q+4 > int64(tam) || m.Memoria.Leer32(uint32(q)) != proxyOtro {
								continue
							}
							fmt.Printf("PARPROX bola@0x%X otro@0x%X delta=%d contexto=%08X %08X %08X %08X %08X\n",
								dir, uint32(q), d,
								m.Memoria.Leer32(dir-8), m.Memoria.Leer32(dir-4), m.Memoria.Leer32(dir),
								m.Memoria.Leer32(dir+4), m.Memoria.Leer32(dir+8))
							encontrados++
						}
					}
					if encontrados == 0 {
						fmt.Println("PARPROX sin entrada conjunta")
					}
				}
			}
		case "objeto":
			// Localiza un objeto del nivel por nombre y publica sus punteros
			// de física y quién referencia su proxy de broadphase.
			if len(campos) > 1 {
				if sio := m.Memoria.Leer32(0x8FE8C); sio != 0 {
					if nivel := m.Memoria.Leer32(sio + 0x1C0); nivel != 0 {
						n, lista := m.Memoria.Leer32(nivel+0x84), m.Memoria.Leer32(nivel+0x88)
						cadena := func(dir uint32) string {
							var b []byte
							for k := uint32(0); k < 40; k++ {
								ch := m.Memoria.Leer8(dir + k)
								if ch == 0 || ch < 32 || ch > 126 {
									break
								}
								b = append(b, ch)
							}
							return string(b)
						}
						indice, errIndice := strconv.ParseUint(campos[1], 10, 32)
						for k := uint32(0); k < n; k++ {
							o := m.Memoria.Leer32(lista + k*4)
							if o == 0 {
								continue
							}
							// El nombre del objeto SIO2 está inline al inicio
							// (CuerpoBola lee m.leerCadena(o)); acepta también
							// un índice numérico de la lista.
							if errIndice == nil {
								if k != uint32(indice) {
									continue
								}
							} else if !strings.Contains(cadena(o), campos[1]) {
								continue
							}
							fis := m.Memoria.Leer32(o + 0x110)
							rb := uint32(0)
							if fis != 0 {
								rb = m.Memoria.Leer32(fis + 0x28)
							}
							proxy, forma := uint32(0), uint32(0)
							if rb != 0 {
								proxy = m.Memoria.Leer32(rb + 0xBC)
								forma = m.Memoria.Leer32(rb + 0xC0)
							}
							fmt.Printf("OBJETO k=%d o=0x%X rb=0x%X proxy=0x%X forma=0x%X flags=0x%X activ=%d\n",
								k, o, rb, proxy, forma, m.Memoria.Leer32(rb+0xC8), m.Memoria.Leer32(rb+0xD4))
							if proxy != 0 {
								var refs []uint32
								tam := m.Memoria.Tamano()
								for dir := uint32(0); dir+4 <= tam && len(refs) < 40; dir += 4 {
									if m.Memoria.Leer32(dir) == proxy {
										refs = append(refs, dir)
									}
								}
								fmt.Printf("OBJETOREFS 0x%X n=%d %v\n", proxy, len(refs), refs)
							}
							for _, d := range []uint32{rb, proxy, forma} {
								if d != 0 {
									if h := m.HistoriaHeap(d); h != "" {
										fmt.Printf("OBJETOHIST 0x%X %s\n", d, h)
									}
								}
							}
							break
						}
					}
				}
			}
		case "mundo":
			if sio := m.Memoria.Leer32(0x8FE8C); sio != 0 {
				if nivel := m.Memoria.Leer32(sio + 0x1C0); nivel != 0 && len(campos) > 1 {
					n, lista := m.Memoria.Leer32(nivel+0x84), m.Memoria.Leer32(nivel+0x88)
					if k, err := strconv.ParseUint(campos[1], 10, 32); err == nil {
						volcarMundo(m, n, lista, uint32(k))
					} else {
						// Por nombre: busca el objeto cuyo nombre contenga el
						// texto (p. ej. `mundo start`).
						encontrados := 0
						for k := uint32(0); k < n && encontrados < 4; k++ {
							o := m.Memoria.Leer32(lista + k*4)
							if o == 0 {
								continue
							}
							if strings.Contains(m.TextoHLE(o), campos[1]) {
								volcarMundo(m, n, lista, k)
								encontrados++
							}
						}
						if encontrados == 0 {
							fmt.Printf("REPL mundo sin objeto %q\n", campos[1])
						}
					}
				}
			}
		case "pares":
			if sio := m.Memoria.Leer32(0x8FE8C); sio != 0 {
				if nivel := m.Memoria.Leer32(sio + 0x1C0); nivel != 0 {
					volcarPares(m, m.Memoria.Leer32(nivel+0x84), m.Memoria.Leer32(nivel+0x88))
				}
			}
		case "aabb":
			volcarAABB(m)
		case "heap":
			// Estado del asignador emulado: si el heap se agota, las reservas
			// devuelven 0 y la app puede quedar a medias sin avisar.
			fmt.Printf("HEAP %s\n", m.ResumenHeap())
			if r := m.ResumenVigila(); r != "vigila=off" {
				fmt.Printf("VIGILA %s\n", r)
			}
		case "bloque":
			if len(campos) > 1 {
				v, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimPrefix(campos[1], "0x"), "0X"), 16, 32)
				if err == nil {
					fmt.Printf("BLOQUE %s\n", m.HistoriaHeap(uint32(v)))
				}
			}
		case "metodo":
			// Traduce una dirección de código a clase/selector ObjC: identifica
			// quién llama a malloc/free cuando solo se conoce el LR.
			if len(campos) > 1 {
				v, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimPrefix(campos[1], "0x"), "0X"), 16, 32)
				if err == nil {
					objetivo := uint32(v)
					encontrado := false
					total := 0
					for clase, metodos := range m.Imagen.ObjCMetodos {
						for sel, imp := range metodos {
							total++
							if imp == objetivo || imp == objetivo&^1 {
								fmt.Printf("METODO 0x%X = [%s %s]\n", objetivo, clase, sel)
								encontrado = true
							}
						}
					}
					if !encontrado {
						fmt.Printf("METODO 0x%X sin clase/selector conocido (%d métodos cargados)\n", objetivo, total)
					}
				}
			}
		case "volcar":
			// Vuelca palabras de 32 bits desde una base simbólica (bola,
			// proxy) o hexadecimal: compara estructuras entre modos del
			// asignador sin depender de sus direcciones absolutas.
			if len(campos) >= 3 {
				var base uint32
				switch campos[1] {
				case "bola":
					if _, _, b, ok := m.CuerpoBola(); ok {
						base = b
					}
				case "bolaforma":
					if _, _, b, ok := m.CuerpoBola(); ok {
						base = m.Memoria.Leer32(b + 0xC0)
					}
				case "bolaproxy":
					if _, _, b, ok := m.CuerpoBola(); ok {
						base = m.Memoria.Leer32(b + 0xBC)
					}
				default:
					if v, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimPrefix(campos[1], "0x"), "0X"), 16, 32); err == nil {
						base = uint32(v)
					}
				}
				if n, err := strconv.ParseUint(campos[2], 0, 32); err == nil && base != 0 {
					fmt.Printf("VOLCAR %s base=0x%X n=%d\n", campos[1], base, n)
					for k := uint32(0); k < uint32(n); k += 16 {
						fmt.Printf("VOLCAR +0x%03X:", k)
						for j := uint32(0); j < 16 && k+j < uint32(n); j += 4 {
							fmt.Printf(" %08X", m.Memoria.Leer32(base+k+j))
						}
						fmt.Println()
					}
					if h := m.HistoriaHeap(base); h != "" {
						fmt.Printf("HISTORIA 0x%X %s\n", base, h)
					}
				}
			}
		case "refs":
			// Busca referencias de 32 bits a una dirección: localiza quién
			// conserva un puntero a un bloque (p. ej. uno ya liberado).
			if len(campos) > 1 {
				v, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimPrefix(campos[1], "0x"), "0X"), 16, 32)
				if err == nil {
					objetivo := uint32(v)
					var refs []uint32
					tam := m.Memoria.Tamano()
					for dir := uint32(0); dir+4 <= tam && len(refs) < 40; dir += 4 {
						if m.Memoria.Leer32(dir) == objetivo {
							refs = append(refs, dir)
						}
					}
					fmt.Printf("REFS 0x%X n=%d %v\n", objetivo, len(refs), refs)
				}
			}
		case "busca":
			// Lista símbolos del binario que contienen el texto: localiza las
			// funciones de una estructura (broadphase, pair cache, solver).
			if len(campos) > 1 {
				var claves []string
				for n := range m.Imagen.Simbolos {
					if strings.Contains(n, campos[1]) {
						claves = append(claves, n)
					}
				}
				sort.Strings(claves)
				for k, n := range claves {
					if k >= 40 {
						fmt.Printf("BUSCA ... (%d más)\n", len(claves)-40)
						break
					}
					fmt.Printf("BUSCA %s = 0x%X\n", n, m.Imagen.Simbolos[n])
				}
				if len(claves) == 0 {
					fmt.Printf("BUSCA sin símbolos con %q\n", campos[1])
				}
			}
		case "simbolo":
			// Símbolo más cercano por debajo: traduce un LR de malloc/free a
			// la función C/C++ que lo pidió.
			if len(campos) > 1 {
				v, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimPrefix(campos[1], "0x"), "0X"), 16, 32)
				if err == nil {
					objetivo := uint32(v)
					mejor, nombre := uint32(0), ""
					for n, d := range m.Imagen.Simbolos {
						if d <= objetivo && d >= mejor {
							mejor, nombre = d, n
						}
					}
					if nombre == "" {
						fmt.Printf("SIMBOLO 0x%X sin símbolo anterior\n", objetivo)
					} else {
						fmt.Printf("SIMBOLO 0x%X = %s+0x%X\n", objetivo, nombre, objetivo-mejor)
					}
				}
			}
		case "defaults":
			// Valores persistidos por la app en NSUserDefaults (progreso).
			claves := make([]string, 0, len(m.HLE.Defaults))
			for k := range m.HLE.Defaults {
				claves = append(claves, k)
			}
			sort.Strings(claves)
			for _, k := range claves {
				fmt.Printf("DEFAULTS %q=%d\n", k, m.HLE.Defaults[k])
			}
		case "filtro":
			// Vector filtrado del acelerómetro que guarda el delegado
			// (-[test_ipadAppDelegate accelerometer:didAccelerate:] en 0x4D84):
			// pvars+0x6C → [objeto] → +0x1B8 → +0x14 → 3 float32 (x,y,z).
			// Separa el filtro de la app de la matemática que luego inclina la
			// gravedad: si el filtro llega bien a ±1, el problema está después.
			if pv, ok := m.Simbolo("_pvars"); ok {
				a := m.Memoria.Leer32(pv + 0x6C)
				b := m.Memoria.Leer32(a)
				c := m.Memoria.Leer32(b + 0x1B8)
				d := m.Memoria.Leer32(c + 0x14)
				if d != 0 {
					f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
					fmt.Printf("FILTRO pvars=0x%X a=0x%X b=0x%X c=0x%X d=0x%X v=%v,%v,%v acel=%v,%v,%v\n",
						pv, a, b, c, d, f(d), f(d+4), f(d+8), m.AcelX, m.AcelY, m.AcelZ)
				} else {
					fmt.Printf("FILTRO sin cadena pvars=0x%X a=0x%X b=0x%X c=0x%X d=0x0 acel=%v,%v,%v\n",
						pv, a, b, c, m.AcelX, m.AcelY, m.AcelZ)
				}
			} else {
				fmt.Println("FILTRO sin símbolo _pvars")
			}
		case "mem":
			// Volcado puntual de memoria: lee estructuras del HLE (widgets,
			// singleton del acelerómetro) sin programar una ventana entera.
			if len(campos) >= 3 {
				if v, err := strconv.ParseUint(strings.TrimPrefix(campos[1], "0x"), 16, 32); err == nil {
					dir := uint32(v)
					if n, err := strconv.ParseUint(campos[2], 0, 32); err == nil && n > 0 && n <= 0x1000 {
						fmt.Printf("MEM 0x%X n=%d", dir, n)
						for k := uint32(0); k < uint32(n); k += 4 {
							fmt.Printf(" %08X", m.Memoria.Leer32(dir+k))
						}
						fmt.Println()
					}
				}
			}
		case "gravdump":
			// Enciende/apaga el volcado GRAVSET en caliente: se activa solo
			// durante la ventana de medida y se reinicia el contador, para no
			// gastar el límite en el arranque.
			if len(campos) > 1 && campos[1] == "on" {
				gravDumpActivo = true
				gravVistos = 0
			} else {
				gravDumpActivo = false
			}
			fmt.Printf("REPL gravdump=%v\n", gravDumpActivo)
		case "man":
			volcarMan(m, contactosBola, "BOLAMAN")
			volcarMan(m, cuerposMan, "MANBODY")
		case "manreset":
			cuerposMan = map[uint32]int{}
			contactosBola = map[uint32]int{}
			fmt.Println("REPL manreset")
		case "png":
			if len(campos) > 1 {
				if err := guardarPNG(m, campos[1]); err == nil {
					fmt.Printf("REPL png=%s ancho=%d alto=%d\n", campos[1], m.HLE.Ancho, m.HLE.Alto)
				} else {
					fmt.Printf("REPL png-error=%v ancho=%d alto=%d\n", err, m.HLE.Ancho, m.HLE.Alto)
				}
			}
		case "sonda":
			continue
		case "quit":
			return true
		default:
			fmt.Printf("REPL desconocido=%q\n", campos[0])
		}
	}
}

// volcarObjetos imprime los objetos del nivel actual (lista sio2+0x88) con
// su transformación de posición y datos de física. Lo usan el volcado final
// (IOS_DUMP_OBJLIST) y el comando `obj` del REPL.
func volcarObjetos(m *maquina.Maquina, n, lista uint32) {
	cadena := func(dir uint32) string {
		var b []byte
		for k := uint32(0); k < 40; k++ {
			ch := m.Memoria.Leer8(dir + k)
			if ch == 0 || ch < 32 || ch > 126 {
				break
			}
			b = append(b, ch)
		}
		return string(b)
	}
	f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
	for k := uint32(0); k < n; k++ {
		o := m.Memoria.Leer32(lista + k*4)
		if o == 0 {
			continue
		}
		nombre := cadena(m.Memoria.Leer32(o)) + "/" + cadena(m.Memoria.Leer32(o+8))
		if tr := m.Memoria.Leer32(o + 0x10C); tr != 0 {
			v := m.Memoria.Leer32(tr)
			fisica := m.Memoria.Leer32(o + 0x110)
			friccion := uint32(0)
			flags := uint32(0)
			if fisica != 0 {
				if rb := m.Memoria.Leer32(fisica + 0x28); rb != 0 {
					friccion = m.Memoria.Leer32(rb + 0xDC)
					flags = m.Memoria.Leer32(rb + 0xC8)
				}
			}
			rbDir := uint32(0)
			if fisica != 0 {
				rbDir = m.Memoria.Leer32(fisica + 0x28)
			}
			proxy := uint32(0)
			if rbDir != 0 {
				proxy = m.Memoria.Leer32(rbDir + 0xBC)
			}
			fmt.Printf("OBJ %2d 0x%X %-28s pos=%v,%v,%v fric=%v flags=0x%X rb=0x%X proxy=0x%X\n", k, o, nombre,
				f(v), f(v+4), f(v+8),
				math.Float32frombits(friccion), flags, rbDir, proxy)
		} else {
			fmt.Printf("OBJ %2d 0x%X %-28s sin transform\n", k, o, nombre)
		}
	}
}

// volcarFormas resume, por objeto del nivel, la transformación SIO2 y la del
// cuerpo rígido de Bullet, la forma de colisión y sus primeros campos. Sirve
// para comparar la geometría declarada con la que la física usa de verdad.
func volcarFormas(m *maquina.Maquina, n, lista uint32) {
	f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
	for k := uint32(0); k < n; k++ {
		o := m.Memoria.Leer32(lista + k*4)
		if o == 0 {
			continue
		}
		tr := m.Memoria.Leer32(o + 0x10C)
		fis := m.Memoria.Leer32(o + 0x110)
		rb := uint32(0)
		if fis != 0 {
			rb = m.Memoria.Leer32(fis + 0x28)
		}
		forma := uint32(0)
		if rb != 0 {
			forma = m.Memoria.Leer32(rb + 0xC0)
		}
		vt := uint32(0)
		if forma != 0 {
			vt = m.Memoria.Leer32(forma)
		}
		fmt.Printf("FORMA %2d obj=0x%X tr=0x%X rb=0x%X forma=0x%X vt=0x%X", k, o, tr, rb, forma, vt)
		if tr != 0 {
			v := m.Memoria.Leer32(tr)
			fmt.Printf(" sio2pos=%v,%v,%v", f(v), f(v+4), f(v+8))
		}
		if rb != 0 {
			fmt.Printf(" rbpos=%v,%v,%v", f(rb+0x34), f(rb+0x38), f(rb+0x3C))
			// base del btTransform (matriz 3x3 en rb+4..rb+0x34): con ella se
			// sabe si el cuerpo está girado respecto al asset.
			fmt.Printf(" rbbase=(%v,%v,%v)(%v,%v,%v)(%v,%v,%v)",
				f(rb+4), f(rb+8), f(rb+0xC), f(rb+0x14), f(rb+0x18), f(rb+0x1C),
				f(rb+0x24), f(rb+0x28), f(rb+0x2C))
		}
		if forma != 0 {
			fmt.Printf(" f+4=%v,%v,%v f+10=%v f+14=%v f+18=%v f+1c=%v,%v,%v",
				f(forma+4), f(forma+8), f(forma+0xC), f(forma+0x10),
				f(forma+0x14), f(forma+0x18),
				f(forma+0x1C), f(forma+0x20), f(forma+0x24))
		}
		if rb != 0 {
			// El btBroadphaseProxy empieza con m_clientObject = rb: se busca
			// en el cuerpo un puntero P tal que *P == rb para leer sus
			// grupos/máscara de colisión (P+4, P+8).
			for d := uint32(0); d < 0x130; d += 4 {
				if q := m.Memoria.Leer32(rb + d); q > 0x1000 && m.Memoria.Leer32(q) == rb {
					fmt.Printf(" proxy=0x%X(+0x%X) grupo=0x%X mascara=0x%X", q, d,
						m.Memoria.Leer32(q+4), m.Memoria.Leer32(q+8))
					break
				}
			}
		}
		fmt.Println()
	}
}

// volcarMan lista los cuerpos con más contactos acumulados en un censo: con
// el mapa general identifica choques del mundo; con contactosBola, contra qué
// choca la bola (el otro cuerpo de cada par).
func volcarMan(m *maquina.Maquina, contactos map[uint32]int, etiqueta string) {
	f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
	type par struct {
		dir uint32
		n   int
	}
	lista := make([]par, 0, len(contactos))
	for d, n := range contactos {
		lista = append(lista, par{d, n})
	}
	sort.Slice(lista, func(a, b int) bool {
		if lista[a].n != lista[b].n {
			return lista[a].n > lista[b].n
		}
		return lista[a].dir < lista[b].dir
	})
	for k, p := range lista {
		if k >= 20 {
			break
		}
		fmt.Printf("%s 0x%X n=%d pos=%v,%v,%v\n", etiqueta, p.dir, p.n,
			f(p.dir+0x34), f(p.dir+0x38), f(p.dir+0x3C))
	}
}

// teleportarBola mueve la bola a (x,y,z) con transformación real: construye un
// btTransform (base identidad + origen), llama a proceedToTransform y activate
// y anula la velocidad. Es una sonda de diagnóstico (IOS_TELEPORT y el comando
// REPL `teleporta`), nunca un atajo de juego.
func teleportarBola(m *maquina.Maquina, x, y, z float32) (bool, bool, bool) {
	_, _, cuerpo, okBola := m.CuerpoBola()
	if !okBola {
		return false, false, false
	}
	scratch := m.Memoria.Tamano() - 0x600
	vals := []float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, x, y, z, 0}
	for k, v := range vals {
		m.Memoria.Escribir32(scratch+uint32(k)*4, math.Float32bits(v))
	}
	okT := m.LlamarNativoSinEvento(0x2EF74|1, cuerpo, scratch)
	okA := m.LlamarNativoSinEvento(0x13160|1, cuerpo, 1)
	// m_activationState1 vive en rb+0xD4 (setActivationState, 0x13150): un
	// cuerpo dormido no integra gravedad y el teletransporte quedaría inerte.
	estadoAntes := m.Memoria.Leer32(cuerpo + 0xD4)
	m.Memoria.Escribir32(cuerpo+0xD4, 1) // ACTIVE_TAG
	okS := m.LlamarNativoSinEvento(0x13150|1, cuerpo, 1)
	estadoDespues := m.Memoria.Leer32(cuerpo + 0xD4)
	fmt.Printf("TELEPORT activacion 0x%X->0x%X set=%v\n", estadoAntes, estadoDespues, okS)
	// También se mueve el transform SIO2 del objeto: la app resincroniza el
	// cuerpo desde él y, si no, deshace el teletransporte en el cuadro siguiente.
	if _, loc, _, ok := m.CuerpoBola(); ok {
		m.Memoria.Escribir32(loc, math.Float32bits(x))
		m.Memoria.Escribir32(loc+4, math.Float32bits(y))
		m.Memoria.Escribir32(loc+8, math.Float32bits(z))
	}
	// Sin esto la bola conserva su velocidad y sale volando del teletransporte.
	for k := uint32(0x130); k <= 0x14C; k += 4 {
		m.Memoria.Escribir32(cuerpo+k, 0)
	}
	return true, okT, okA
}

// volcarMundo comprueba si el cuerpo de la bola y el del objeto k están en la
// misma lista de cuerpos del mundo de colisión: busca en toda la memoria una
// aparición del puntero de la bola y mira si el del objeto está cerca (las
// listas btAlignedObjectArray son bloques contiguos de punteros).
func volcarMundo(m *maquina.Maquina, n, lista, k uint32) {
	_, _, bola, ok := m.CuerpoBola()
	if !ok {
		fmt.Println("MUNDO sin bola")
		return
	}
	rb := uint32(0)
	if k < n {
		if o := m.Memoria.Leer32(lista + k*4); o != 0 {
			if fis := m.Memoria.Leer32(o + 0x110); fis != 0 {
				rb = m.Memoria.Leer32(fis + 0x28)
			}
		}
	}
	if rb == 0 {
		fmt.Printf("MUNDO objeto %d sin cuerpo\n", k)
		return
	}
	tam := m.Memoria.Tamano()
	visto := 0
	for dir := uint32(0); dir+4 <= tam; dir += 4 {
		if m.Memoria.Leer32(dir) != bola {
			continue
		}
		for d := int64(-0x1000); d <= 0x1000; d += 4 {
			q := int64(dir) + d
			if q < 0 || q+4 > int64(tam) {
				continue
			}
			if m.Memoria.Leer32(uint32(q)) == rb {
				fmt.Printf("MUNDO bola@0x%X obj%d@0x%X delta=%d JUNTOS\n", dir, k, uint32(q), d)
				visto++
				break
			}
		}
	}
	if visto == 0 {
		fmt.Printf("MUNDO bola=0x%X obj%d=0x%X sin lista común\n", bola, k, rb)
	}
	// Segunda parte: ¿existe el PAR (proxy de la bola, proxy del objeto) en la
	// caché de pares de la broadphase? Los proxies se localizan como punteros
	// dentro de cada cuerpo que apuntan a una estructura cuyo primer campo es
	// el propio cuerpo.
	proxies := func(cuerpo uint32) []uint32 {
		var out []uint32
		for d := uint32(0); d < 0x130; d += 4 {
			if q := m.Memoria.Leer32(cuerpo + d); q > 0x1000 && q+0xC <= tam {
				if m.Memoria.Leer32(q) != cuerpo {
					continue
				}
				// Un proxy real de broadphase lleva grupo/máscara de
				// colisión en +4/+6 (shorts); una ranura de la lista de
				// cuerpos llevaría otro puntero.
				g, ma := m.Memoria.Leer16(q+4), m.Memoria.Leer16(q+6)
				if (g == 1 || g == 2 || g == 4) && ma != 0 {
					out = append(out, q)
				}
			}
		}
		return out
	}
	pb, po := proxies(bola), proxies(rb)
	pares := 0
	for _, qb := range pb {
		for dir := uint32(0); dir+4 <= tam; dir += 4 {
			if m.Memoria.Leer32(dir) != qb {
				continue
			}
			for d := int64(-0x1000); d <= 0x1000; d += 4 {
				q := int64(dir) + d
				if q < 0 || q+4 > int64(tam) {
					continue
				}
				for _, qo := range po {
					if m.Memoria.Leer32(uint32(q)) == qo {
						fmt.Printf("PAR proxyBola@0x%X proxyObj@0x%X delta=%d EXISTE\n", dir, uint32(q), d)
						pares++
					}
				}
			}
		}
	}
	if pares == 0 {
		fmt.Printf("PAR proxies bola=%v obj=%v sin par en memoria\n", pb, po)
	}
	// Tercera parte: lista completa de cuerpos del mundo alrededor de una
	// ranura conocida (bola junto a objeto): revela si hay colisionadores
	// además de los objetos del nivel.
	f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
	plausible := func(v uint32) bool {
		if v <= 0x1000 || v+0x40 > tam || v%4 != 0 {
			return false
		}
		vt := m.Memoria.Leer32(v)
		return vt > 0x1000 && vt < tam
	}
	for dir := uint32(0); dir+4 <= tam; dir += 4 {
		if m.Memoria.Leer32(dir) != bola {
			continue
		}
		ini, fin := dir, dir
		for ini >= 4 && plausible(m.Memoria.Leer32(ini-4)) {
			ini -= 4
		}
		for fin+8 <= tam && plausible(m.Memoria.Leer32(fin+4)) {
			fin += 4
		}
		if fin-ini < 8 {
			continue
		}
		fmt.Printf("MUNDOLISTA ini=0x%X fin=0x%X n=%d\n", ini, fin, (fin-ini)/4+1)
		n := 0
		for q := ini; q <= fin && n < 120; q += 4 {
			c := m.Memoria.Leer32(q)
			fmt.Printf("  %d 0x%X pos=%v,%v,%v\n", n, c, f(c+0x34), f(c+0x38), f(c+0x3C))
			n++
		}
		// Cabecera del btAlignedObjectArray: se busca el puntero a los datos
		// y se imprime su vecindad (m_size/m_capacity/m_data/m_ownsMemory).
		for q := uint32(0); q+4 <= tam; q += 4 {
			if m.Memoria.Leer32(q) != ini {
				continue
			}
			fmt.Printf("CABECERA data en 0x%X:", q)
			for d := int64(-12); d <= 8; d += 4 {
				x := int64(q) + d
				if x >= 0 && x+4 <= int64(tam) {
					fmt.Printf(" [%+d]=0x%X", d, m.Memoria.Leer32(uint32(x)))
				}
			}
			fmt.Println()
		}
		break
	}
}

// volcarPares comprueba si la bola tiene pares de broadphase vigentes con
// algún objeto del nivel: busca su proxy en memoria y mira si en la misma
// entrada de par aparece el proxy de otro objeto. Es la prueba de si el motor
// de colisión llega a considerar el par.
func volcarPares(m *maquina.Maquina, n, lista uint32) {
	_, _, bola, ok := m.CuerpoBola()
	if !ok {
		fmt.Println("PARES sin bola")
		return
	}
	proxyBola := m.Memoria.Leer32(bola + 0xBC)
	if proxyBola == 0 {
		fmt.Println("PARES bola sin proxy")
		return
	}
	proxies := map[uint32]string{}
	for k := uint32(0); k < n; k++ {
		o := m.Memoria.Leer32(lista + k*4)
		if o == 0 {
			continue
		}
		fis := m.Memoria.Leer32(o + 0x110)
		if fis == 0 {
			continue
		}
		rb := m.Memoria.Leer32(fis + 0x28)
		if rb == 0 {
			continue
		}
		if q := m.Memoria.Leer32(rb + 0xBC); q != 0 {
			proxies[q] = fmt.Sprintf("obj%d", k)
		}
	}
	tam := m.Memoria.Tamano()
	vistos := 0
	for dir := uint32(0); dir+16 <= tam; dir += 4 {
		if m.Memoria.Leer32(dir) != proxyBola {
			continue
		}
		for _, d := range []int64{-4, 4, -16, 16, 8, -8} {
			x := int64(dir) + d
			if x < 0 || x+4 > int64(tam) {
				continue
			}
			if nombre, ok := proxies[m.Memoria.Leer32(uint32(x))]; ok {
				fmt.Printf("PAR bola-%s proxyBola@0x%X delta=%d\n", nombre, dir, d)
				vistos++
			}
		}
	}
	if vistos == 0 {
		fmt.Println("PARES bola sin pares con objetos del nivel")
	}
	// ¿Está el proxy de la bola registrado en una broadphase? Un proxy vivo se
	// referencia desde su hoja del árbol y desde sus pares además del campo del
	// cuerpo; si solo aparece una vez, no está registrado.
	var refs []uint32
	for dir := uint32(0); dir+4 <= tam; dir += 4 {
		if m.Memoria.Leer32(dir) == proxyBola {
			refs = append(refs, dir)
		}
	}
	fmt.Printf("REFS bola rb=0x%X proxy=0x%X flags=0x%X n=%d %v\n",
		bola, proxyBola, m.Memoria.Leer32(bola+0xC8), len(refs), refs[:min(len(refs), 10)])
}

// volcarAABB busca en memoria cajas (6 floats: mín, máx) del tamaño de la bola
// y las compara con su posición real: si el AABB de su proxy estuviera
// congelado en el spawn, aparecería ahí y no donde la bola está.
func volcarAABB(m *maquina.Maquina) {
	_, loc, cuerpo, ok := m.CuerpoBola()
	if !ok {
		fmt.Println("AABB sin bola")
		return
	}
	f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
	tam := m.Memoria.Tamano()
	proxy := m.Memoria.Leer32(cuerpo + 0xBC)
	fmt.Printf("AABB bola=%v,%v,%v proxy=0x%X\n", f(loc), f(loc+4), f(loc+8), proxy)
	// En cada referencia al proxy se prueban todas las ventanas de 6 floats
	// que podrían ser su volumen: una caja válida (mín<máx por eje y tamaño
	// razonable) se imprime con su centro y tamaño.
	vistos := 0
	for dir := uint32(0); dir+4 <= tam && vistos < 30; dir += 4 {
		if m.Memoria.Leer32(dir) != proxy {
			continue
		}
		for inicio := int64(dir) - 0x30; inicio <= int64(dir); inicio += 4 {
			if inicio < 0 || inicio+24 > int64(tam) {
				continue
			}
			var v [6]float32
			valido := true
			for k := 0; k < 6; k++ {
				v[k] = f(uint32(inicio) + uint32(k)*4)
				if math.IsNaN(float64(v[k])) || math.IsInf(float64(v[k]), 0) || math.Abs(float64(v[k])) > 1e6 {
					valido = false
					break
				}
			}
			if !valido {
				continue
			}
			dx, dy, dz := v[3]-v[0], v[4]-v[1], v[5]-v[2]
			if dx <= 0.01 || dy <= 0.01 || dz <= 0.01 || dx > 5000 || dy > 5000 || dz > 5000 {
				continue
			}
			vistos++
			fmt.Printf("AABB caja@0x%X (ref proxy@0x%X) centro=%v,%v,%v tamaño=%v,%v,%v\n",
				uint32(inicio), dir, (v[0]+v[3])/2, (v[1]+v[4])/2, (v[2]+v[5])/2, dx, dy, dz)
		}
	}
}

// perfilarFisica imprime una fila TSV con el balance de la bola: entrada del
// sensor, estado del regulador, gravedad del cuerpo y vectores crudos del
// btRigidBody (+0x174, +0x180, +0x18C, +0x198) para identificar con datos los
// campos de fuerza/torque sin presuponer su offset.
func perfilarFisica(m *maquina.Maquina, i int) {
	f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
	vec := func(d uint32) string {
		return fmt.Sprintf("%.6g,%.6g,%.6g", f(d), f(d+4), f(d+8))
	}
	sim := func(nombre string) float32 {
		if dir, ok := m.Simbolo(nombre); ok {
			return f(dir)
		}
		return float32(math.NaN())
	}
	nivel := ""
	if dir, ok := m.Simbolo("_currentlevel"); ok {
		nivel = leerTextoPRUEBA(func(d uint32) byte { return m.Memoria.Leer8(d) }, m.Memoria.Leer32(dir))
	}
	alerta := 0
	if a := m.HLE.Alerta; a != nil && a.Visible {
		alerta = 1
	}
	contactos := -1
	if manifoldActivo {
		contactos = len(contactosBola)
	}
	linea := fmt.Sprintf("PERFIL\t%d\t%d", i, m.TiempoEmuladoMs())
	if _, loc, cuerpo, ok := m.CuerpoBola(); ok {
		linea += fmt.Sprintf("\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s",
			vec(loc), vec(cuerpo+0x130), vec(cuerpo+0x140),
			fmt.Sprintf("%.6g,%.6g,%.6g", m.AcelX, m.AcelY, m.AcelZ),
			vec(cuerpo+0x174), vec(cuerpo+0x180), vec(cuerpo+0x18C), vec(cuerpo+0x198))
		speed := int32(m.Memoria.Leer32(0x9016C))
		throttleBits := m.Memoria.Leer32(0x90170)
		// Las salidas del regulador no siempre tienen símbolo; su dirección en
		// este build es fija (0x911B0 velocidad, 0x911AC giro) y la tabla de
		// vel_offset por calibmode está en 0x6C124-0x6C1CC.
		regVel := math.Float32frombits(m.Memoria.Leer32(0x911B0))
		regTurn := math.Float32frombits(m.Memoria.Leer32(0x911AC))
		calib := int32(m.Memoria.Leer32(0x8FEB4))
		linea += fmt.Sprintf("\t%d\t%.6g\t%d\t%d\t%.6g\t%.6g\t%.6g\t%.6g\t%.6g",
			calib, sim("_vel_offset"),
			speed, int32(throttleBits), math.Float32frombits(throttleBits),
			regVel, regTurn,
			sim("__ZZ14update_physicsvE9old_x_dir"),
			sim("__ZZ14update_physicsvE9old_y_dir"))
	} else {
		linea += "\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-\t-"
	}
	linea += fmt.Sprintf("\t%d\t%d\t%s\t%d", m.Memoria.Leer32(0x8FF10), alerta, nivel, contactos)
	fmt.Println(linea)
}

func main() {
	// El perfil de CPU puede arrancar tarde (IOS_CPU_PROFILE_DESDE): así se
	// compara la ventana inicial con una tardía de la misma corrida.
	var perfilDesde uint64
	var perfilRuta string
	var perfilArchivo *os.File
	defer func() {
		if perfilArchivo != nil {
			pprof.StopCPUProfile()
			_ = perfilArchivo.Close()
		}
	}()
	if ruta := os.Getenv("IOS_CPU_PROFILE"); ruta != "" {
		if s := os.Getenv("IOS_CPU_PROFILE_DESDE"); s != "" {
			if v, err := strconv.ParseUint(s, 10, 64); err == nil {
				perfilDesde = v
			}
		}
		if perfilDesde == 0 {
			if f, err := os.Create(ruta); err == nil {
				defer f.Close()
				_ = pprof.StartCPUProfile(f)
				defer pprof.StopCPUProfile()
			}
		} else {
			perfilRuta = ruta
		}
	}
	if ruta := os.Getenv("IOS_HEAP_PROFILE"); ruta != "" {
		// Perfil de memoria al terminar: qué estructuras retienen el heap en
		// corridas largas.
		defer func() {
			if f, err := os.Create(ruta); err == nil {
				defer f.Close()
				_ = pprof.WriteHeapProfile(f)
			}
		}()
	}
	if ruta := os.Getenv("IOS_MEM_PROFILE"); ruta != "" {
		if f, err := os.Create(ruta); err == nil {
			defer func() { _ = pprof.WriteHeapProfile(f); _ = f.Close() }()
		}
	}
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: ipaejecutar <ruta.ipa> [pasos]")
		os.Exit(2)
	}
	pasos := 10000
	if len(os.Args) > 2 {
		if n, err := strconv.Atoi(os.Args[2]); err == nil && n > 0 {
			pasos = n
		}
	}
	datos, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "leer IPA: %v\n", err)
		os.Exit(1)
	}
	info, err := loader.LeerIPA(datos)
	if err != nil {
		fmt.Fprintf(os.Stderr, "LeerIPA: %v\n", err)
		os.Exit(1)
	}
	img, err := loader.CargarMachO(info.Binario)
	if err != nil {
		fmt.Fprintf(os.Stderr, "CargarMachO: %v\n", err)
		os.Exit(1)
	}
	var fin uint64
	for dir, segmento := range img.Segmentos {
		if uint64(dir)+uint64(len(segmento)) > fin {
			fin = uint64(dir) + uint64(len(segmento))
		}
	}
	// El dispositivo emulado dispone de 16 MiB adicionales por encima de los
	// segmentos para pila y datos del HLE (iOS real tiene mucha más RAM).
	// Con menos, un malloc devolvía NULL y la app pasaba ese puntero a fread,
	// que sobrescribía la memoria baja (incluido el código) con el recurso.
	margin := uint64(0x4000000)
	if s := os.Getenv("IOS_MEM_MARGIN"); s != "" {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil && v > 0 {
			margin = v
		}
	}
	tamano := uint32(fin + margin)
	if tamano < 0x10000 {
		tamano = 0x10000
	}

	m := maquina.Nueva(tamano)
	if a := os.Getenv("IOS_ACEL"); a != "" {
		// "x,y" conserva la gravedad por defecto en z; "x,y,z" entrega los tres
		// ejes (unidades de UIAcceleration: g).
		var x, y float64
		if n, _ := fmt.Sscanf(a, "%f,%f", &x, &y); n == 2 {
			m.AcelX, m.AcelY = float32(x), float32(y)
			var z float64
			if nz, _ := fmt.Sscanf(a, "%f,%f,%f", &x, &y, &z); nz == 3 {
				m.AcelZ = float32(z)
			}
		}
	}
	if g := os.Getenv("IOS_GIRO"); g != "" {
		var x, y float64
		if _, err := fmt.Sscanf(g, "%f,%f", &x, &y); err == nil {
			m.GiroX, m.GiroY = float32(x), float32(y)
		}
	}
	if err := m.Cargar(datos); err != nil {
		fmt.Fprintf(os.Stderr, "cargar en máquina: %v\n", err)
		os.Exit(1)
	}
	if s := os.Getenv("IOS_ESCRIBE"); s != "" {
		var dir uint32
		var val uint32
		if _, err := fmt.Sscanf(s, "%x:%x", &dir, &val); err == nil {
			m.Memoria.Escribir32(dir, val)
			fmt.Printf("experimento: [0x%X]=0x%X\n", dir, val)
		}
	}
	if s := os.Getenv("IOS_ZERO_ADDR"); s != "" {
		if d, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			m.Memoria.Escribir32(uint32(d), 0)
			fmt.Printf("experimento: [0x%X]=0\n", d)
		}
	}
	m.CargarRecursos(info.Contenidos)
	if os.Getenv("IOS_BOX2_UNIT") != "" {
		unidadBox2(m)
		return
	}
	antes := m.Instantanea()
	fmt.Printf("bundle=%s arquitectura=%s entrada=0x%X memoria=%d simbolos=%d resueltas=%d/%d dependencias=%d punteros=%d\n",
		info.Bundle, info.Arquitectura, img.Entrada, tamano, len(img.Simbolos),
		antes.Resueltas, len(antes.Resoluciones), len(antes.Dependencias), len(img.Punteros))

	err = nil
	for i := 0; i < 24; i++ {
		pc := m.Registros.R[15]
		op := m.Memoria.Leer32(pc)
		fmt.Printf("inicio[%02d]=0x%08X op=0x%08X %s\n", i, pc, op, cpu.Desensamblar(op, false))
		if err = m.Paso(); err != nil || m.Instantanea().Terminada {
			break
		}
	}
	// Reiniciamos para ejecutar la cuenta completa con la traza de saltos.
	if err := m.Reiniciar(); err != nil {
		fmt.Fprintln(os.Stderr, "reiniciar:", err)
		os.Exit(1)
	}
	// Perfil de dispositivo: por defecto el lienzo de 320x480; IOS_PERFIL
	// permite emular iPhone o iPad. La detección automática por
	// UIDeviceFamily del Info.plist queda como siguiente paso (el parser de
	// bplist aún no lee arrays).
	perfil := os.Getenv("IOS_PERFIL")
	if perfil == "" {
		// Sin variable manda lo que declare el IPA: la familia 2 es iPad.
		if strings.Contains(info.Info["UIDeviceFamily"], "2") {
			perfil = "ipad"
		}
	}
	switch perfil {
	case "ipad":
		m.HLE.ConfigurarPantalla(768, 1024)
	case "ipad-horizontal":
		m.HLE.ConfigurarPantalla(1024, 768)
	case "iphone":
		m.HLE.ConfigurarPantalla(320, 480)
	}
	// IOS_DUMP_STUB resuelve direcciones de stub con el mismo mapa que usa
	// el emulador para despachar (lista separada por comas).
	if s := os.Getenv("IOS_DUMP_STUB"); s != "" {
		for _, trozo := range strings.Split(s, ",") {
			if strings.TrimSpace(trozo) == "all" {
				nombres := make([]string, 0, len(m.StubDirs))
				for nombre := range m.StubDirs {
					nombres = append(nombres, nombre)
				}
				sort.Strings(nombres)
				for _, nombre := range nombres {
					fmt.Printf("STUB 0x%X -> %s\n", m.StubDirs[nombre], nombre)
				}
				continue
			}
			v, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(trozo), "0x"), 16, 32)
			if err != nil {
				continue
			}
			var nombres []string
			for nombre, dir := range m.StubDirs {
				if dir == uint32(v) {
					nombres = append(nombres, nombre)
				}
			}
			sort.Strings(nombres)
			fmt.Printf("STUB 0x%X -> %v\n", v, nombres)
		}
	}
	if s := os.Getenv("IOS_ESCRIBE"); s != "" {
		var dir uint32
		var val uint32
		if _, err := fmt.Sscanf(s, "%x:%x", &dir, &val); err == nil {
			m.Memoria.Escribir32(dir, val)
			fmt.Printf("experimento: [0x%X]=0x%X\n", dir, val)
		}
	}
	if s := os.Getenv("IOS_ZERO_ADDR"); s != "" {
		if d, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 32); err == nil {
			m.Memoria.Escribir32(uint32(d), 0)
			fmt.Printf("experimento post-reinicio: [0x%X]=0\n", d)
		}
	}
	// op se lee de memoria al volcar: leerla en cada paso costaba una
	// llamada de interfaz y una comprobación de límites por instrucción.
	type pasoInfo struct {
		pc, r12, lr, sp uint32
	}
	// Buffers circulares de tamaño fijo. Con append+reslice la capacidad bajaba
	// una unidad por paso y el tiempo de ejecución gastaba ~100 ms en
	// growslice/memclr reasignando el backing array cada pocos pasos.
	// Las capacidades son potencias de dos para que el anillo use máscara en
	// vez de división: `% 400` y `% 200` eran dos divisiones por paso.
	const capUltimos, capTraza, capSaltos = 512, 256, 8
	var ultimos [capUltimos]pasoInfo
	var traza [capTraza]uint32
	var saltos [capSaltos]uint32
	nUltimos, nTraza, nSaltos := 0, 0, 0
	anterior := m.Registros.R[15]
	primerosSaltos := 0
	spDesbordes := 0
	spBajo := 0
	pcEnPila := 0
	spPrev := m.Registros.R[13]
	spInicial := m.Registros.R[13]
	// Todas las sondas comparten una sola guardia: sin ella el arnés ejecuta
	// unas ochenta comparaciones por paso aunque no haya ninguna activa.
	haySondas := depurarLoop || dbgEvery || dbgPath || dbgCond || dbgGet ||
		dbgRes || dbgR4 || dbgGetEntry || dbgCall || dbgAcc || dbgTbl ||
		dbgCmp || dbgDiv || dbgStep || dbgBody || dbgSrc || dbgBadPtr ||
		dbgFinish || dbgName || dbgReloj || dbgStart || dbgPredict ||
		dbgVf14 || dbgGuard || dbgNan || dbgXform || dbgMotion ||
		depurarBola || verColores || accion != "" || tocCada > 0 ||
		dirVigilada != 0 || rangoDesde != 0 || dirRotura != 0 ||
		os.Getenv("IOS_WATCH_97E") != "" || os.Getenv("IOS_ZERO_PAD") != "" || os.Getenv("IOS_WATCH_PAD") != "" || os.Getenv("IOS_GRAV_DUMP") != "" ||
		pasoScanTexto != "" || cercaActiva || cajaActiva || convexaActiva || esferaActiva || manifoldActivo || box2Activo || box2Pila || signoActivo || watchDinamica || puntoActivo || hookEscritura || metaActivo || hookVel || amortActivo || objetoActivo || objetoProy || lookAtActivo || objPathActivo || alertaClickPaso != 0 || len(accionesProg) > 0 || len(toquesProg) > 0 || trazaPC != 0 || autoguiaActiva || teleportOn || acelVecCada > 0 || alertaAuto || sondaCada > 0 || perfilFisicaCada > 0 || pngCada > 0 || traceCuerpos || traceStepSim || watchVFReg >= 0
	if hookVel {
		// Hook sobre la velocidad lineal del cuerpo de la bola en una ventana
		// de pasos: explica impulsos como el repunte de 27,5 M.
		m.Memoria.AlEscribir = func(dir, ancho uint32) {
			if !hookVelArmado || dir < hookVelObjetivo || dir >= hookVelObjetivo+0x10 || hookVelVistos >= 300 {
				return
			}
			hookVelVistos++
			fmt.Printf("VELESC paso=%d pc=0x%X off=0x%X ancho=%d valor=0x%08X f=%v\n",
				m.Pasos, m.Registros.R[15], dir-hookVelObjetivo, ancho,
				m.Memoria.Leer32(dir), math.Float32frombits(m.Memoria.Leer32(dir)))
		}
	}
	if leerDir != 0 {
		// Vigila LECTURAS de una dirección: quién consume un campo y con qué
		// valor. Se lee con Rango para no re-disparar el propio hook, y sólo
		// se imprime cuando el valor cambia.
		var ultimo uint32
		var primero = true
		m.Memoria.AlLeer = func(dir, ancho uint32) {
			if dir+ancho <= leerDir || dir >= leerDir+leerLen || leerVistos >= 400 {
				return
			}
			enSondaLectura = true
			b := m.Memoria.Rango(dir, ancho)
			enSondaLectura = false
			var valor uint32
			for k := len(b) - 1; k >= 0; k-- {
				valor = valor<<8 | uint32(b[k])
			}
			if !primero && valor == ultimo {
				return
			}
			primero = false
			ultimo = valor
			leerVistos++
			fmt.Printf("READ paso=%d pc=0x%X dir=0x%X ancho=%d valor=0x%X\n",
				m.Pasos, m.Registros.R[15], dir, ancho, valor)
		}
	}
	if leerDir != 0 {
		// Vistas directas (Rango) que solapan la dirección vigilada: son la
		// única escritura posible que el hook de Escribir* no vería. Se
		// filtran las de 4 bytes del propio hook de lecturas.
		m.Memoria.AlRango = func(dir, n uint32) {
			if enSondaLectura || dir > leerDir || leerDir >= dir+n {
				return
			}
			fmt.Printf("RANGO pc=0x%X dir=0x%X n=%d\n", m.Registros.R[15], dir, n)
		}
	}
	if hookEscritura {
		// Hook de escritura: a diferencia del watch por sondeo, ve cada
		// escritura, incluso si escribe el mismo valor que ya había. Con
		// IOS_HOOK_DESDE/HASTA se acota a una ventana de pasos para que el
		// tope no se agote antes del tramo que interesa.
		m.Memoria.AlEscribir = func(dir, ancho uint32) {
			if !hookActivo || dir+ancho <= hookObjetivo || dir >= hookObjetivo+hookLongitud {
				return
			}
			if hookDesde != 0 && (m.Pasos < hookDesde || m.Pasos > hookHasta) {
				return
			}
			if hookPCMax != 0 {
				pc := m.Registros.R[15]
				if pc < hookPCMin || pc > hookPCMax {
					return
				}
			}
			hookVistos++
			if hookVistos <= hookCap {
				fmt.Printf("HOOK paso=%d pc=0x%X dir=0x%X ancho=%d valor=0x%X\n",
					m.Pasos, m.Registros.R[15], dir, ancho, m.Memoria.Leer32(dir))
				if os.Getenv("IOS_HOOK_PILA") != "" {
					// Quién escribe, en términos del código Go del HLE: la pila
					// del emulador en ese instante, no el PC emulado anterior.
					for n := 1; n < 10; n++ {
						p, _, linea, ok := runtime.Caller(n)
						if !ok {
							break
						}
						fmt.Printf("HOOKPILA %d %s:%d\n", n, runtime.FuncForPC(p).Name(), linea)
					}
				}
			}
		}
	}
	inicioCorrida := time.Now()
	for i := 0; i < pasos; i++ {
		pc := m.Registros.R[15]
		if replActivo && uint64(i) >= replHasta {
			if replComando(m, &i, &replHasta) {
				pasos = i
				break
			}
		}
		if ejecutarReplayProg(m, i, &replHasta) {
			continue
		}
		if perfilRuta != "" && uint64(i) == perfilDesde {
			if f, err := os.Create(perfilRuta); err == nil {
				perfilArchivo = f
				_ = pprof.StartCPUProfile(f)
			}
		}
		if memResumenCada > 0 && i%memResumenCada == 0 {
			// Resumen del estado acumulado para diagnosticar caídas de ritmo:
			// el tiempo desde el arranque muestra el coste de cada ventana.
			fmt.Printf("MEMRES paso=%d t=%.1fs %s\n", i, time.Since(inicioCorrida).Seconds(), m.ResumenMemoria())
		}
		if muestreoPC > 0 && i%muestreoPC == 0 {
			// Cobertura ponderada por ejecución del subconjunto recompilable:
			// qué parte del tiempo lo pasa la app en código traducible, y qué
			// longitud tiene la racha recompilable que empieza en el PC.
			base := pc
			if m.CPU.Thumb {
				base &^= 1
			}
			dec := cpu.Decodificador{Thumb: m.CPU.Thumb}
			instr := dec.Decodificar(m.Memoria.Leer32(base))
			muestrasRecompTotal++
			if m.CPU.Thumb {
				muestrasThumb++
			}
			largo := 0
			if recompilableA32(instr) {
				muestrasRecompSi++
				dir := base
				for largo < 16 {
					ins := dec.Decodificar(m.Memoria.Leer32(dir))
					if !recompilableA32(ins) {
						break
					}
					largo++
					dir += ins.Tamano
					if ins.Operacion == cpu.OperacionB || ins.Operacion == cpu.OperacionBX {
						break
					}
				}
			}
			muestrasRacha = append(muestrasRacha, largo)
		}
		// IOS_COUNT_PC: cuántas veces se ejecuta un PC en cada ventana de
		// pasos. Sirve para saber si una función sigue llamándose después
		// de un paso dado (p. ej. stepSimulation cuando la bola se para).
		if len(contarPCs) > 0 {
			for _, cp := range contarPCs {
				if pc != cp {
					continue
				}
				v := i / contarCada
				cuentas := cuentasPC[cp]
				for len(cuentas) <= v {
					cuentas = append(cuentas, 0)
				}
				cuentas[v]++
				cuentasPC[cp] = cuentas
			}
		}
		// IOS_DUMP_TOUCH: fases del despachador sio2 de entrada (0x6889C)
		// para ver qué valor recibe templateScreenTap.
		if dumpToqueActivo && touchVistos < 300 {
			switch pc {
			case 0x68950, 0x6895E, 0x68982, 0x689A8, 0x689CC, 0x689D8:
				touchVistos++
				fmt.Printf("TOUCHD pc=0x%X paso=%d r10=0x%X r11=0x%X r0=0x%X r1=0x%X r4=0x%X r5=0x%X\n",
					pc, i, m.Registros.R[10], m.Registros.R[11],
					m.Registros.R[0], m.Registros.R[1], m.Registros.R[4], m.Registros.R[5])
			}
		}
		if pasoDesde != 0 && uint64(i) >= pasoDesde && uint64(i) <= pasoHasta && pasoVistos < pasoCap {
			pasoVistos++
			fmt.Printf("PASO %d pc=0x%X op=0x%X %s r0=0x%X r1=0x%X r2=0x%X r3=0x%X r4=0x%X r5=0x%X r10=0x%X\n",
				i, pc, m.Memoria.Leer32(pc), cpu.Desensamblar(m.Memoria.Leer32(pc), m.CPU.Thumb),
				m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3],
				m.Registros.R[4], m.Registros.R[5], m.Registros.R[10])
			if breakVFActivo {
				fmt.Printf("PASOVF %d pc=0x%X VF=", i, pc)
				for k := 0; k < 16 && k < len(m.CPU.VF); k++ {
					fmt.Printf("%08X", m.CPU.VF[k])
				}
				fmt.Println()
			}
		}
		if pasoRotura != 0 && uint64(i) == pasoRotura {
			fmt.Printf("PASOROTURA paso=%d pc=0x%X thumb=%v r0=0x%X r1=0x%X r2=0x%X r3=0x%X lr=0x%X sp=0x%X palabras=%08X %08X %08X %08X\n",
				i, pc, m.CPU.Thumb, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2],
				m.Registros.R[3], m.Registros.R[14], m.Registros.R[13],
				m.Memoria.Leer32(pc), m.Memoria.Leer32(pc+4), m.Memoria.Leer32(pc+8), m.Memoria.Leer32(pc+12))
		}
		if verIvars && pc == 0x63D0 && ivarVistos < 4 {
			// 0x63D0: ldr.w r2,[fp] / 0x63DC: ldr.w r2,[r8]; r4 es el EAGLView.
			ivarVistos++
			fp, r8, r4 := m.Registros.R[11], m.Registros.R[8], m.Registros.R[4]
			off1, off2 := m.Memoria.Leer32(fp), m.Memoria.Leer32(r8)
			fmt.Printf("IVARS paso=%d vista=0x%X clase=%q vistaObjeto=0x%X instancias=%d fp=0x%X off1=%d [vista+off1]=%v r8=0x%X off2=%d [vista+off2]=%v\n",
				i, r4, m.HLE.Instancias[r4], m.HLE.VistaObjeto, len(m.HLE.Instancias),
				fp, off1, math.Float32frombits(m.Memoria.Leer32(r4+off1)),
				r8, off2, math.Float32frombits(m.Memoria.Leer32(r4+off2)))
			if viewportFixActivo {
				m.Memoria.Escribir32(r4+off1, math.Float32bits(320))
				m.Memoria.Escribir32(r4+off2, math.Float32bits(480))
				fmt.Printf("IVARS paso=%d escritos 320/480 en 0x%X/0x%X\n", i, r4+off1, r4+off2)
			}
		}
		if tablaActiva && !tablaHecha && i == 19900000 {
			tablaHecha = true
			texto := func(dir uint32) string {
				if dir == 0 {
					return ""
				}
				var b []byte
				for k := uint32(0); k < 32; k++ {
					c := m.Memoria.Leer8(dir + k)
					if c == 0 || c < 32 || c > 126 {
						break
					}
					b = append(b, c)
				}
				if len(b) < 3 {
					return ""
				}
				return string(b)
			}
			for k := uint32(0); k < 8; k++ {
				dir := 0x71728 + k*8
				fmt.Printf("TABLA entrada%d dir=0x%X:", k, dir)
				for j := uint32(0); j < 8; j++ {
					w := m.Memoria.Leer32(dir + j*4)
					fmt.Printf(" %08X", w)
					if t := texto(w); t != "" {
						fmt.Printf("(%q)", t)
					}
				}
				fmt.Println()
			}
			fmt.Printf("TABLA actual 0x75B44:")
			for j := uint32(0); j < 16; j++ {
				w := m.Memoria.Leer32(0x75B44 + j*4)
				fmt.Printf(" %08X", w)
				if t := texto(w); t != "" {
					fmt.Printf("(%q)", t)
				}
			}
			fmt.Println()
		}
		if menuActivo && !menuHecho && i == menuPaso {
			menuHecho = true
			f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
			// Estado del menú: menu_handler conmuta sobre [[0x7F054]].
			if puntero := m.Memoria.Leer32(0x7F054); puntero != 0 {
				fmt.Printf("MENU estado=0x%X ptr=0x%X campos=%v,%v,%v,%v\n",
					m.Memoria.Leer32(puntero), puntero,
					f(puntero), f(puntero+4), f(puntero+8), f(puntero+12))
			}
			for k := uint32(0); k < 7; k++ {
				o := m.Memoria.Leer32(0x8FF18 + k*4)
				if o == 0 {
					fmt.Printf("MENU boton%d = 0\n", k+1)
					continue
				}
				extra := ""
				if b, ok := m.HLE.Botones[o]; ok {
					extra = fmt.Sprintf(" target=0x%X accion=%q oculto=%v titulo=0x%X gorect=%v,%v %vx%v",
						b.Target, b.Accion, b.Oculto, b.Titulo, b.X, b.Y, b.Ancho, b.Alto)
				}
				fmt.Printf("MENU boton%d obj=0x%X rect=(%v,%v %vx%v) campos=%v,%v,%v,%v%s\n", k+1, o,
					f(o+0x24), f(o+0x28), f(o+0x2C), f(o+0x30), f(o+0x24), f(o+0x28), f(o+0x2C), f(o+0x30), extra)
			}
			// Widgets del menú y su rectángulo: si existen, un toque en su
			// centro debería poder abrirlo.
			for _, g := range []struct {
				dir    uint32
				nombre string
			}{{0x901C4, "menu_WIDGET"}, {0x901C8, "menu_MATERIAL"}, {0x901CC, "menu_IMAGE"}, {0x8FF34, "aTextView"}} {
				o := m.Memoria.Leer32(g.dir)
				if o == 0 {
					fmt.Printf("MENU %s = 0\n", g.nombre)
					continue
				}
				fmt.Printf("MENU %s obj=0x%X campos=%v,%v,%v,%v\n", g.nombre, o,
					f(o+0x24), f(o+0x28), f(o+0x2C), f(o+0x30))
			}
		}

		if reinicioPaso > 0 && i == reinicioPaso {
			if err := m.Reiniciar(); err != nil {
				fmt.Printf("REINICIO error=%v\n", err)
			} else {
				fmt.Printf("REINICIO paso=%d ok pc=0x%X\n", i, m.Registros.R[15])
			}
		}
		if acelPaso > 0 && i == acelPaso {
			if soloGiro {
				m.AcelX, m.AcelY = 0, 0
			} else {
				m.AcelX, m.AcelY = acelEnX, acelEnY
			}
			if giroEn {
				m.GiroX, m.GiroY = acelEnX*0.05, acelEnY*0.05
			}
			fmt.Printf("ACELEN paso=%d x=%v y=%v giro=%v,%v\n", i, m.AcelX, m.AcelY, m.GiroX, m.GiroY)
		}
		if len(acelSecuencia) > 0 && uint64(i) == uint64(acelSecuencia[0].paso) {
			m.AcelX, m.AcelY = acelSecuencia[0].x, acelSecuencia[0].y
			fmt.Printf("ACELSEQ paso=%d x=%v y=%v\n", i, m.AcelX, m.AcelY)
			acelSecuencia = acelSecuencia[1:]
		}
		if len(accionesProg) > 0 && uint64(i) == uint64(accionesProg[0].paso) {
			m.PedirAccion(accionesProg[0].sel)
			fmt.Printf("ACCION programada=%s paso=%d\n", accionesProg[0].sel, i)
			accionesProg = accionesProg[1:]
		}
		if len(llamadasProg) > 0 && uint64(i) == uint64(llamadasProg[0].paso) {
			e := llamadasProg[0]
			if m.LlamarNativoSinEvento(e.dir|1, e.r0, e.r1) {
				fmt.Printf("LLAMADA dir=0x%X r0=0x%X r1=0x%X paso=%d\n", e.dir, e.r0, e.r1, i)
			}
			llamadasProg = llamadasProg[1:]
		}
		// IOS_TRACE_PC: traza con banco VFP que arranca al pisar un PC.
		// IOS_STEP_RANGE acota la ventana de pasos en la que puede arrancar.
		if trazaPC != 0 && pc == trazaPC && trazaRestante == 0 &&
			(pasoDesde == 0 || (uint64(i) >= pasoDesde && uint64(i) <= pasoHasta)) {
			trazaRestante = trazaN
		}
		if trazaRestante > 0 {
			trazaRestante--
			op := m.Memoria.Leer32(pc)
			texto := cpu.Desensamblar(op, m.CPU.Thumb)
			if strings.HasPrefix(texto, " ") || strings.Contains(texto, "no-implementado") {
				texto += " ; " + cpu.Describir(op, m.CPU.Thumb)
			}
			fmt.Printf("TRAZAPC %d pc=0x%X op=0x%X %s r0=0x%X r1=0x%X r2=0x%X r3=0x%X r4=0x%X r5=0x%X r10=0x%X lr=0x%X sp=0x%X\n",
				i, pc, op, texto,
				m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3],
				m.Registros.R[4], m.Registros.R[5], m.Registros.R[10],
				m.Registros.R[14], m.Registros.R[13])
			fmt.Printf("TRAZAVF %d pc=0x%X VF=", i, pc)
			for k := 0; k < len(m.CPU.VF); k++ {
				fmt.Printf("%08X", m.CPU.VF[k])
			}
			fmt.Println()
		}
		if pc == 0x3D0DC || pc == 0x1F438 {
			widgets++
			if widgets <= 3 {
				fmt.Printf("WIDGET paso=%d pc=0x%X r0=0x%X flags=0x%X tipo=%d\n", i, pc,
					m.Registros.R[0], m.Memoria.Leer32(m.Registros.R[0]+0x50), m.Registros.R[2]&0xFF)
			}
		}
		if bolaCada > 0 && i%bolaCada == 0 {
			if _, loc, cuerpo, okBola := m.CuerpoBola(); okBola {
				fmt.Printf("TRAY paso=%d z=%v vz=%v acel=%d/%d\n", i,
					math.Float32frombits(m.Memoria.Leer32(loc+8)),
					math.Float32frombits(m.Memoria.Leer32(cuerpo+0x138)),
					m.HLE.EventosAcel, m.HLE.EventosBucle)
			}
		}
		if teleportOn && uint64(i) == teleportPaso {
			// Teletransporte efectivo al paso programado (ver teleportarBola).
			ok, okT, okA := teleportarBola(m, teleportX, teleportY, teleportZ)
			if ok {
				fmt.Printf("TELEPORT paso=%d a=%v,%v,%v transform=%v activa=%v\n", i, teleportX, teleportY, teleportZ, okT, okA)
			} else {
				fmt.Printf("TELEPORT paso=%d sin bola\n", i)
			}
		}
		if autoguiaActiva && autoguiaPararNivel {
			// Al entrar en un nivel se suelta el control: acelerómetro neutro
			// para observar la bola en reposo y capturar el escenario.
			enNivel := false
			if d, ok := m.Simbolo("_ballx"); ok && m.Memoria.Leer32(d) != 0 {
				enNivel = true
			}
			if d, ok := m.Simbolo("_bally"); ok && m.Memoria.Leer32(d) != 0 {
				enNivel = true
			}
			if enNivel {
				autoguiaActiva = false
				m.AcelX, m.AcelY, m.AcelZ = 0, 0, -1
				fmt.Printf("AUTOGUIA parado en nivel paso=%d\n", i)
			}
		}
		if autoguiaActiva && i%autoguiaCada == 0 {
			// Piloto automático de inclinación: lee la bola, estima el desfase
			// entre la dirección aplicada y el movimiento observado (theta) y
			// orienta el acelerómetro hacia el objetivo. Sólo toca AcelX/AcelY.
			if _, loc, cuerpo, okBola := m.CuerpoBola(); okBola {
				px := float64(math.Float32frombits(m.Memoria.Leer32(loc)))
				py := float64(math.Float32frombits(m.Memoria.Leer32(loc + 4)))
				pz := float64(math.Float32frombits(m.Memoria.Leer32(loc + 8)))
				enNivel := false
				// _par != 0 identifica el nivel de juego (el hub mantiene
				// _par=0); _ballx/_bally sólo se publican a ratos.
				if d, ok := m.Simbolo("_par"); ok && m.Memoria.Leer32(d) != 0 {
					enNivel = true
				}
				if d, ok := m.Simbolo("_ballx"); ok && m.Memoria.Leer32(d) != 0 {
					enNivel = true
				}
				if d, ok := m.Simbolo("_bally"); ok && m.Memoria.Leer32(d) != 0 {
					enNivel = true
				}
				if autoguiaBarrido && enNivel {
					// Barrido de direcciones: inclinación constante por ventana,
					// sin realimentación, para medir la respuesta del nivel.
					if autoguiaBarridoCuenta <= 0 {
						modos := [8][2]float64{{1, 0}, {0, 1}, {-1, 0}, {0, -1}, {1, 1}, {-1, 1}, {-1, -1}, {1, -1}}
						v := modos[autoguiaBarridoModo%len(modos)]
						n := math.Hypot(v[0], v[1])
						m.AcelX, m.AcelY = float32(v[0]), float32(v[1])
						m.AcelZ = -float32(math.Sqrt(math.Max(0, 1-n*n)))
						fmt.Printf("BARRIDO paso=%d modo=%d acel=%v,%v\n", i, autoguiaBarridoModo%len(modos), m.AcelX, m.AcelY)
						autoguiaBarridoModo++
						autoguiaBarridoCuenta = autoguiaBarridoCada
					}
					autoguiaBarridoCuenta--
				} else if autoguiaPad {
					// Joystick real del pad: centro efectivo medido
					// (406,99), radio de aceptación 110; los ejes son
					// vela (avance) y turn (giro), ≈ −(touch_x−406)/90 y
					// +(touch_y−99)/90. Se calcula el rumbo desde la
					// velocidad del cuerpo y se persigue la puerta.
					ux, uy := autoguiaObjX-px, autoguiaObjY-py
					distP := math.Hypot(ux, uy)
					if distP > 1e-6 {
						ux, uy = ux/distP, uy/distP
					}
					vx := float64(math.Float32frombits(m.Memoria.Leer32(cuerpo + 0x130)))
					vy := float64(math.Float32frombits(m.Memoria.Leer32(cuerpo + 0x134)))
					vela, turn := 0.0, 0.0
					if autoguiaPadBusca {
						// Búsqueda ciega: se conserva el modo mientras el
						// mínimo de distancia mejore un 2 %; si no, se rota.
						if distP < autoguiaPadMejor*0.98 {
							autoguiaPadMejor = distP
							autoguiaPadDwell = 0
						} else {
							autoguiaPadDwell++
							if autoguiaPadDwell >= autoguiaPadDwellN {
								autoguiaPadModo = (autoguiaPadModo + 1) % 6
								autoguiaPadDwell = 0
								autoguiaPadMejor = distP
							}
						}
						modos := [6][2]float64{{1, 1}, {1, -1}, {1, 0}, {-1, 1}, {-1, -1}, {-1, 0}}
						vela, turn = modos[autoguiaPadModo][0], modos[autoguiaPadModo][1]
					} else if pv := math.Hypot(vx, vy); pv > 0.05 {
						dot := (vx*ux + vy*uy) / pv
						cruz := (vx*uy - vy*ux) / pv
						err := math.Atan2(cruz, dot)
						turn = math.Max(-1, math.Min(1, err*2)) * autoguiaPadSigno
						// Avance siempre para poder salir del cuenco; se frena
						// dentro del corredor de ±43 de la puerta, donde la
						// gravedad puede arrastrarla por la ventana de ±12.
						if math.Abs(autoguiaObjX-px) < 43 && math.Abs(autoguiaObjY-py) < 43 {
							vela = -1
						} else {
							vela = 1
						}
					} else {
						vela = 1
					}
					autoguiaPadVela, autoguiaPadTurn = vela, turn
					// La región del pad es un cuadrado de ±110 por eje
					// (las dos comprobaciones son independientes), así que
					// se saturan los ejes por separado y no en un círculo.
					ox, oy := -90*vela, 100*turn
					tx, ty := 406+ox, 99+oy
					autoguiaPadX, autoguiaPadY = tx, ty
					if !autoguiaPadBegan {
						autoguiaPadBegan = true
						_ = m.EnviarToqueInicio(float32(tx), float32(ty))
					} else {
						_ = m.EnviarToqueMovimiento(float32(tx), float32(ty))
					}
				} else if autoguiaTiene {
					dx, dy := px-autoguiaPos[0], py-autoguiaPos[1]
					// Velocidad en unidades por millón de pasos.
					vx := dx / float64(autoguiaCada) * 1e6
					vy := dy / float64(autoguiaCada) * 1e6
					valida := dx*dx+dy*dy > 1e-4 && dx*dx+dy*dy < 3600
					if valida && !autoguiaThetaFijo && autoguiaCalib < 16 {
						// Modelo 2x2 completo: AA = Σ a·aᵀ, VA = Σ v·aᵀ.
						axA, ayA := autoguiaAcel[0], autoguiaAcel[1]
						autoguiaAA[0] += axA * axA
						autoguiaAA[1] += axA * ayA
						autoguiaAA[2] += ayA * ayA
						autoguiaVA[0] += vx * axA
						autoguiaVA[1] += vx * ayA
						autoguiaVA[2] += vy * axA
						autoguiaVA[3] += vy * ayA
						if detA := autoguiaAA[0]*autoguiaAA[2] - autoguiaAA[1]*autoguiaAA[1]; detA > 1e-12 {
							autoguiaM[0] = (autoguiaVA[0]*autoguiaAA[2] - autoguiaVA[1]*autoguiaAA[1]) / detA
							autoguiaM[1] = (autoguiaVA[1]*autoguiaAA[0] - autoguiaVA[0]*autoguiaAA[1]) / detA
							autoguiaM[2] = (autoguiaVA[2]*autoguiaAA[2] - autoguiaVA[3]*autoguiaAA[1]) / detA
							autoguiaM[3] = (autoguiaVA[3]*autoguiaAA[0] - autoguiaVA[2]*autoguiaAA[1]) / detA
						}
					}
					dist := math.Hypot(autoguiaObjX-px, autoguiaObjY-py)
					if autoguiaImpulso {
						// Bombeo: fuerza en fase con la velocidad para ganar
						// amplitud y sesgo hacia el objetivo; se saturan los
						// ejes y se deriva z para que el vector sea físico.
						// En el nivel (fuera del hub) el objetivo pasa a ser la
						// meta que la app publica en _ballx/_bally.
						objX, objY := autoguiaObjX, autoguiaObjY
						if autoguiaObj2 {
							enNivel := false
							// _par != 0 identifica el nivel de juego (el hub
							// mantiene _par=0); _ballx/_bally sólo se publican
							// a ratos, así que no basta con ellos.
							if d, ok := m.Simbolo("_par"); ok && m.Memoria.Leer32(d) != 0 {
								enNivel = true
							}
							if mx, okX := m.LeerSimbolo("_ballx"); okX {
								if my, okY := m.LeerSimbolo("_bally"); okY {
									if mx != 0 || my != 0 {
										enNivel = true
									}
								}
							}
							if enNivel || (autoguiaObj2Desde != 0 && uint64(i) >= autoguiaObj2Desde) {
								// En el nivel la meta es el segundo objetivo.
								objX, objY = autoguiaObj2X, autoguiaObj2Y
							}
							// Ruta por waypoints: sustituye al objetivo puntual y avanza
							// al siguiente cuando la bola llega cerca del actual.
							if len(autoguiaRuta) > 0 && (enNivel || uint64(i) >= autoguiaObj2Desde) {
								if autoguiaRutaIdx < len(autoguiaRuta) {
									w := autoguiaRuta[autoguiaRutaIdx]
									if math.Hypot(w[0]-px, w[1]-py) < 30 {
										fmt.Printf("RUTA paso=%d waypoint %d alcanzado (%v,%v)\n", i, autoguiaRutaIdx, w[0], w[1])
										autoguiaRutaIdx++
									}
									if autoguiaRutaIdx < len(autoguiaRuta) {
										objX, objY = autoguiaRuta[autoguiaRutaIdx][0], autoguiaRuta[autoguiaRutaIdx][1]
									}
								}
							}
						}
						wx, wy := 0.0, 0.0
						if vv := math.Hypot(vx, vy); vv > 1e-6 {
							wx += 0.7 * vx / vv
							wy += 0.7 * vy / vv
						}
						if dd := math.Hypot(objX-px, objY-py); dd > 1e-6 {
							wx += 0.5 * (objX - px) / dd
							wy += 0.5 * (objY - py) / dd
						}
						ax := math.Max(-1, math.Min(1, wy))
						ay := math.Max(-1, math.Min(1, -4*wx))
						m.AcelX, m.AcelY = float32(ax), float32(ay)
						m.AcelZ = -float32(math.Sqrt(math.Max(0, 1-float64(ax*ax+ay*ay))))
					} else if autoguiaVelModos {
						// Modos dominantes medidos; se conmuta si la velocidad
						// observada no apunta al objetivo (el modo no ayuda).
						modos := [4][2]float64{{0.5, 0}, {0, -2}, {-0.5, 0}, {0, 2}}
						if vx*(autoguiaObjX-px)+vy*(autoguiaObjY-py) <= 0 {
							autoguiaVelCuenta++
						} else {
							autoguiaVelCuenta = 0
						}
						if autoguiaVelCuenta >= 8 {
							autoguiaVelModo = (autoguiaVelModo + 1) % len(modos)
							autoguiaVelCuenta = 0
						}
						m.AcelX = float32(modos[autoguiaVelModo][0])
						m.AcelY = float32(modos[autoguiaVelModo][1])
					} else if autoguiaModos {
						// Modos dominantes medidos: A=(0.5,0) sube y bajando x;
						// C=(0,-2) sube x bajando y. Se alterna según la
						// coordenada que falte, con banda para no oscilar.
						if autoguiaModoActual == 0 {
							if py >= autoguiaObjY-5 {
								autoguiaModoActual = 1
							}
						} else {
							if px >= autoguiaObjX-5 {
								autoguiaModoActual = 0
							}
						}
						if autoguiaModoActual == 0 {
							m.AcelX, m.AcelY = 0.5, 0
						} else {
							m.AcelX, m.AcelY = 0, -2
						}
					} else if autoguiaDiscreto {
						// El juego usa la dirección dominante (medido): se prueba
						// cada una de las 8 y se conserva mientras la distancia
						// a la puerta mejore; si no mejora en 4 sondeos, se rota.
						if autoguiaDir < 0 {
							ang := math.Atan2(autoguiaObjY-py, autoguiaObjX-px)
							autoguiaDir = int(math.Round(ang/(math.Pi/4))) % 8
							if autoguiaDir < 0 {
								autoguiaDir += 8
							}
							autoguiaMejor = dist
							autoguiaCuenta = 0
						} else if dist < autoguiaMejor {
							autoguiaMejor = dist
							autoguiaCuenta = 0
						} else {
							autoguiaCuenta++
							if autoguiaCuenta >= 4 {
								autoguiaDir = (autoguiaDir + 1) % 8
								autoguiaMejor = dist
								autoguiaCuenta = 0
							}
						}
						ang := float64(autoguiaDir) * math.Pi / 4
						m.AcelX = float32(2 * math.Cos(ang))
						m.AcelY = float32(2 * math.Sin(ang))
					} else if !autoguiaThetaFijo && autoguiaCalib < 32 {
						// Excitación diseñada: cuatro direcciones con signo
						// alternado por ciclo, para promediar la deriva constante
						// (gravedad) y que AA quede bien condicionada.
						p := autoguiaCalib % 4
						signo := 1.0
						if (autoguiaCalib/4)%2 == 1 {
							signo = -1
						}
						ang := float64(p) * math.Pi / 2
						m.AcelX = float32(signo * 0.5 * math.Cos(ang))
						m.AcelY = float32(signo * 0.5 * math.Sin(ang))
						if valida {
							// Sólo cuenta la muestra si el movimiento fue medible:
							// durante la intro la bola está clavada y no informa.
							autoguiaCalib++
						}
					} else {
						// Velocidad deseada hacia el objetivo, acotada y frenando
						// al acercarse para no pasarse de largo.
						velDes := math.Min(dist*0.1, autoguiaVMax)
						if dist < 15 {
							// Muy cerca: velocidad deseada nula. Frenar dentro de la
							// ventana deja la bola quieta varios cuadros y la puerta
							// la ve en alguno de sus chequeos.
							velDes = 0
						}
						vdx, vdy := 0.0, 0.0
						if dist > 1e-6 {
							vdx = (autoguiaObjX - px) / dist * velDes
							vdy = (autoguiaObjY - py) / dist * velDes
						}
						// Error de velocidad; la inclinación sale del modelo con
						// inversa regularizada: a = Mᵀ(MMᵀ+λI)⁻¹e, que no amplifica
						// las direcciones que la bola no alcanza.
						ex, ey := vdx-vx, vdy-vy
						var ax, ay float64
						if autoguiaThetaFijo {
							c, s := math.Cos(autoguiaTheta), math.Sin(autoguiaTheta)
							ax = ex*c + ey*s
							ay = -ex*s + ey*c
						} else {
							m00, m01, m10, m11 := autoguiaM[0], autoguiaM[1], autoguiaM[2], autoguiaM[3]
							g00 := m00*m00 + m01*m01
							g01 := m00*m10 + m01*m11
							g11 := m10*m10 + m11*m11
							lambda := 0.01 * (g00 + g11)
							if d := (g00+lambda)*(g11+lambda) - g01*g01; d > 1e-12 {
								ux := ((g11+lambda)*ex - g01*ey) / d
								uy := (-g01*ex + (g00+lambda)*ey) / d
								ax = m00*ux + m10*uy
								ay = m01*ux + m11*uy
							} else {
								ax, ay = ex, ey
							}
						}
						if n := math.Hypot(ax, ay); n > 1e-9 {
							ax, ay = ax/n, ay/n
						}
						// Magnitud proporcional al error: corrección suave cerca
						// del objetivo y saturación lejos.
						mag := math.Min(autoguiaAmp, 0.5*math.Hypot(ex, ey)+0.5)
						m.AcelX = float32(ax * mag)
						m.AcelY = float32(ay * mag)
					}
				} else {
					m.AcelX = float32(autoguiaAmp)
					m.AcelY = 0
				}
				dist := math.Hypot(autoguiaObjX-px, autoguiaObjY-py)
				autoguiaPos = [2]float64{px, py}
				autoguiaAcel = [2]float64{float64(m.AcelX), float64(m.AcelY)}
				autoguiaTiene = true
				if autoguiaPad {
					fmt.Printf("AUTOGUIA paso=%d pos=%v,%v,%v dist=%v pad=%v,%v vela=%v turn=%v modo=%d\n",
						i, px, py, pz, dist, autoguiaPadX, autoguiaPadY, autoguiaPadVela, autoguiaPadTurn, autoguiaPadModo)
				} else {
					fmt.Printf("AUTOGUIA paso=%d pos=%v,%v,%v dist=%v acel=%v,%v theta=%v M=%v,%v,%v,%v\n",
						i, px, py, pz, dist, m.AcelX, m.AcelY, autoguiaTheta,
						autoguiaM[0], autoguiaM[1], autoguiaM[2], autoguiaM[3])
				}
			}
		}
		if perfilFisicaCada > 0 && i%perfilFisicaCada == 0 {
			perfilarFisica(m, i)
		}
		if sondaCada > 0 && i%sondaCada == 0 {
			linea := fmt.Sprintf("SONDA paso=%d", i)
			if _, loc, cuerpo, ok := m.CuerpoBola(); ok {
				f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
				linea += fmt.Sprintf(" bola=%.2f,%.2f,%.2f v=%.2f,%.2f,%.2f w=%.3f,%.3f,%.3f act=%d",
					f(loc), f(loc+4), f(loc+8),
					f(cuerpo+0x130), f(cuerpo+0x134), f(cuerpo+0x138),
					f(cuerpo+0x140), f(cuerpo+0x144), f(cuerpo+0x148),
					m.Memoria.Leer32(cuerpo+0xD4))
			} else {
				linea += " sin-bola"
			}
			for _, nombre := range []string{"_currentlevel", "_level_time", "_par", "_paused", "_calibmode", "_use_thumb_pad"} {
				if dir, ok := m.Simbolo(nombre); ok {
					linea += fmt.Sprintf(" %s=%d", nombre, int32(m.Memoria.Leer32(dir)))
				}
			}
			for _, nombre := range []string{"_ballx", "_bally"} {
				if dir, ok := m.Simbolo(nombre); ok {
					linea += fmt.Sprintf(" %s=%.2f", nombre, math.Float32frombits(m.Memoria.Leer32(dir)))
				}
			}
			fmt.Println(linea)
		}
		if pngCada > 0 && i%pngCada == 0 {
			dir := pngDir
			if dir == "" {
				dir = "."
			}
			ruta := fmt.Sprintf("%s/paso-%09d.png", dir, i)
			if err := guardarPNG(m, ruta); err == nil {
				fmt.Printf("PNG paso=%d %s %dx%d\n", i, ruta, m.HLE.Ancho, m.HLE.Alto)
			}
		}
		if breakGrande && pc == 0x2EF62 && roturasVistas < 5 {
			v := math.Float32frombits(m.Registros.R[1])
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1e6 {
				roturasVistas++
				fmt.Printf("BIG paso=%d pc=0x%X r0=0x%X r1=0x%X r2=0x%X r4=0x%X r5=0x%X r6=0x%X r10=0x%X sp=0x%X lr=0x%X\n",
					i, pc, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2],
					m.Registros.R[4], m.Registros.R[5], m.Registros.R[6], m.Registros.R[10],
					m.Registros.R[13], m.Registros.R[14])
				for k := uint32(0); k < 0x40; k += 4 {
					fmt.Printf("BIGSP +0x%02X = 0x%08X\n", k, m.Memoria.Leer32(m.Registros.R[13]+k))
				}
			}
		}
		if bolaTraceCada > 0 && i%bolaTraceCada == 0 && i >= 10000000 {
			if _, loc, cuerpo, okBola := m.CuerpoBola(); okBola {
				f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
				fmt.Printf("BXT paso=%d rb=0x%X loc=%v,%v,%v rb=%v,%v,%v v=%v,%v,%v w=%v,%v,%v\n", i, cuerpo,
					f(loc), f(loc+4), f(loc+8),
					f(cuerpo+0x34), f(cuerpo+0x38), f(cuerpo+0x3C),
					f(cuerpo+0x130), f(cuerpo+0x134), f(cuerpo+0x138),
					f(cuerpo+0x13C), f(cuerpo+0x140), f(cuerpo+0x144))
				// Campos del btCollisionObject/btRigidBody donde viven los
				// flags de colisión y el estado de activación de Bullet.
				fmt.Printf("BXTACT paso=%d", i)
				for k := uint32(0xC0); k < 0x100; k += 4 {
					fmt.Printf(" +0x%X=%08X", k, m.Memoria.Leer32(cuerpo+k))
				}
				if forma := m.Memoria.Leer32(cuerpo + 0xC0); forma != 0 {
					fmt.Printf(" forma=0x%X vtable=0x%X", forma, m.Memoria.Leer32(forma))
				}
				fmt.Printf(" grav=%v,%v,%v", f(cuerpo+0x174), f(cuerpo+0x178), f(cuerpo+0x17C))
				fmt.Printf(" uso=%d padx=%v pady=%v padv=%v padt=%v turn=%v vela=%v",
					m.Memoria.Leer32(0x8FF10),
					f(0x90184), f(0x90188), f(0x9018C), f(0x90190),
					f(0x911AC), f(0x911B0))
				fmt.Println()
				if dumpWidgetActivo {
					// Estructura del widget de toque: localizar su rect.
					if w := m.Memoria.Leer32(0x901A4); w != 0 {
						fmt.Printf("WIDGET paso=%d obj=0x%X", i, w)
						for k := uint32(0); k < 0x80; k += 4 {
							fmt.Printf(" +%X=%08X", k, m.Memoria.Leer32(w+k))
						}
						p := m.Memoria.Leer32(w + 0x40)
						fmt.Printf(" P=0x%X", p)
						if p != 0 {
							for k := uint32(0); k < 0x20; k += 4 {
								fmt.Printf(" +%X=%08X", k, m.Memoria.Leer32(p+k))
							}
							for k := uint32(0); k < 0x10; k += 4 {
								v := m.Memoria.Leer32(p + k)
								g := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
								fmt.Printf(" V%X=0x%X(%v,%v,%v,%v)", k, v,
									g(v), g(v+4), g(v+8), g(v+12))
							}
							q := m.Memoria.Leer32(p + 8)
							fmt.Printf(" Q=0x%X", q)
							if q != 0 {
								for k := uint32(0); k < 0x10; k += 4 {
									fmt.Printf(" +%X=%08X", k, m.Memoria.Leer32(q+k))
								}
							}
						}
						fmt.Println()
					}
				}
			}
		}
		if pc == 0x12B14 {
			paresTotales++
		}
		if cercaActiva && pc == 0x12B14 && paresVistos < nearCap {
			par := m.Registros.R[0]
			p0 := m.Memoria.Leer32(par)
			p1 := m.Memoria.Leer32(par + 4)
			mostrar := true
			if cercaBola || cercaNivel {
				// Solo pares de level1: el censo general del hub agotaba el
				// tope antes de entrar. Con cercaBola además se exige que uno
				// de los proxies sea el de la bola.
				mostrar = enNivel1(m)
				if mostrar && cercaBola {
					_, _, bola, ok := m.CuerpoBola()
					mostrar = ok && (m.Memoria.Leer32(p0) == bola || m.Memoria.Leer32(p1) == bola)
				}
			}
			if mostrar {
				paresVistos++
				f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
				fmt.Printf("NEAR paso=%d p0=0x%X b0=0x%X g0=%d m0=0x%X A0=%v,%v,%v..%v,%v,%v p1=0x%X b1=0x%X g1=%d m1=0x%X A1=%v,%v,%v..%v,%v,%v\n",
					i, p0, m.Memoria.Leer32(p0), m.Memoria.Leer16(p0+4), m.Memoria.Leer16(p0+6),
					f(p0+0x10), f(p0+0x14), f(p0+0x18), f(p0+0x20), f(p0+0x24), f(p0+0x28),
					p1, m.Memoria.Leer32(p1), m.Memoria.Leer16(p1+4), m.Memoria.Leer16(p1+6),
					f(p1+0x10), f(p1+0x14), f(p1+0x18), f(p1+0x20), f(p1+0x24), f(p1+0x28))
			}
		}
		if box2Activo && pc == 0x101F8 && colisionesVistas < box2Cap && uint64(i) >= box2Desde {
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			s1 := m.Registros.R[2]
			s2 := m.Memoria.Leer32(m.Registros.R[13] + 4)
			mostrar := true
			if box2Bola {
				// Solo los pares cuya forma es la de la bola: demuestra si SU
				// par llega siquiera a la detección fina.
				_, _, bola, ok := m.CuerpoBola()
				forma := uint32(0)
				if ok {
					forma = m.Memoria.Leer32(bola + 0xC0)
				}
				// dBoxBox2 recibe el vector de semiejes dentro de la forma,
				// no la base: se acepta cualquier puntero al objeto forma.
				dentro := func(s uint32) bool { return forma != 0 && s >= forma && s < forma+0x40 }
				mostrar = dentro(s1) || dentro(s2)
			}
			// Filtro por tamaño: el arranque del hub genera miles de pares
			// ajenos; con IOS_BOX2_MIN solo se vuelcan los pares en los que
			// alguna caja tiene un semieje por debajo del umbral (la bola).
			if mostrar && box2Min > 0 {
				m1 := math.Min(float64(f(s1)), math.Min(float64(f(s1+4)), float64(f(s1+8))))
				m2 := math.Min(float64(f(s2)), math.Min(float64(f(s2+4)), float64(f(s2+8))))
				if m1 > box2Min && m2 > box2Min {
					mostrar = false
				}
			}
			if !mostrar {
				// Nada que volcar: se sigue con el resto de sondas del paso.
			} else {
				colisionesVistas++
				p1 := m.Registros.R[0]
				p2 := m.Registros.R[3]
				r1 := m.Registros.R[1]
				r2 := m.Memoria.Leer32(m.Registros.R[13])
				fmt.Printf("BOX2 paso=%d p1=%v,%v,%v s1=%v,%v,%v p2=%v,%v,%v s2=%v,%v,%v\n", i,
					f(p1), f(p1+4), f(p1+8), f(s1), f(s1+4), f(s1+8),
					f(p2), f(p2+4), f(p2+8), f(s2), f(s2+4), f(s2+8))
				fmt.Printf("BOX2R R1=%v,%v,%v %v,%v,%v %v,%v,%v R2=%v,%v,%v %v,%v,%v %v,%v,%v\n",
					f(r1), f(r1+4), f(r1+8), f(r1+0x10), f(r1+0x14), f(r1+0x18), f(r1+0x20), f(r1+0x24), f(r1+0x28),
					f(r2), f(r2+4), f(r2+8), f(r2+0x10), f(r2+0x14), f(r2+0x18), f(r2+0x20), f(r2+0x24), f(r2+0x28))
			}
		}
		if dbvtPar && pc == 0x1EE44 && dbvtParVistos < 60 && uint64(i) >= sondaDesde && enNivel1(m) {
			// btDbvtTreeCollider::Process(this, n0, n1): solo se llama si los
			// volúmenes del árbol se intersectan; data del proxy está en +0x24.
			// Los proxies se cachean: no cambian dentro del nivel y recalcularlos
			// por par (CuerpoBola escanea la lista del nivel) hacía la corrida
			// inacabable cuando el par nunca coincidía.
			if proxyBolaCache == 0 {
				if _, _, bola, ok := m.CuerpoBola(); ok {
					proxyBolaCache = m.Memoria.Leer32(bola + 0xBC)
				}
			}
			if proxyPlaca == 0 {
				proxyPlaca = proxyDePlaca(m)
			}
			d0, d1 := m.Memoria.Leer32(m.Registros.R[1]+0x24), m.Memoria.Leer32(m.Registros.R[2]+0x24)
			{
				pb, pp := proxyBolaCache, proxyPlaca
				if pp != 0 && ((d0 == pb && d1 == pp) || (d0 == pp && d1 == pb)) {
					dbvtParVistos++
					f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
					n0, n1 := m.Registros.R[1], m.Registros.R[2]
					fmt.Printf("DBVT-PAR paso=%d n0=0x%X d0=0x%X vol0=%v,%v,%v..%v,%v,%v n1=0x%X d1=0x%X vol1=%v,%v,%v..%v,%v,%v\n",
						i, n0, d0, f(n0), f(n0+4), f(n0+8), f(n0+0x10), f(n0+0x14), f(n0+0x18),
						n1, d1, f(n1), f(n1+4), f(n1+8), f(n1+0x10), f(n1+0x14), f(n1+0x18))
				}
			}
		}
		if dbvtBola && pc == 0x1E898 && dbvtBolaVistos < 12 && enNivel1(m) {
			// btDbvtBroadphase::setAabb(this, proxy, min, max, dispatcher):
			// ¿recibe la bola su AABB y con qué valores?
			if _, _, bola, ok := m.CuerpoBola(); ok && m.Registros.R[1] == m.Memoria.Leer32(bola+0xBC) {
				dbvtBolaVistos++
				f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
				fmt.Printf("DBVT-SETAABB paso=%d proxy=0x%X min=%v,%v,%v max=%v,%v,%v\n",
					i, m.Registros.R[1], f(m.Registros.R[2]), f(m.Registros.R[2]+4), f(m.Registros.R[2]+8),
					f(m.Registros.R[3]), f(m.Registros.R[3]+4), f(m.Registros.R[3]+8))
			}
		}
		if dbvtBola && pc == 0x2B510 && parBolaVistos < 200 && uint64(i) >= sondaDesde && (enNivel1(m) || sondaDesde > 0) {
			// btHashedOverlappingPairCache::internalAddPair(this, proxy0, proxy1):
			// ¿se llega a crear el par de la bola con alguien?
			p0, p1 := m.Registros.R[1], m.Registros.R[2]
			if _, _, bola, ok := m.CuerpoBola(); ok {
				pb := m.Memoria.Leer32(bola + 0xBC)
				if p0 == pb || p1 == pb {
					parBolaVistos++
					fmt.Printf("PAIRADD paso=%d p0=0x%X b0=0x%X p1=0x%X b1=0x%X\n", i,
						p0, m.Memoria.Leer32(p0), p1, m.Memoria.Leer32(p1))
				}
			}
		}
		if signoActivo && signoVistos < 200 {
			switch pc {
			case 0x1038E, 0x1040E, 0x1048E, 0x10502, 0x10576, 0x105EA, 0x106CA:
				signoVistos++
				f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
				sp := m.Registros.R[13]
				fmt.Printf("SIGNO paso=%d r1=%d r0=%d cmp=%v p=%v,%v,%v cpsr=0x%X nzcv=%d%d%d%d vfps=0x%X\n",
					i, m.Registros.R[1], m.Registros.R[0], f(sp+0x78), f(sp+0xA0), f(sp+0x9C), f(sp+0x98),
					m.Registros.CPSR, (m.Registros.CPSR>>31)&1, (m.Registros.CPSR>>30)&1,
					(m.Registros.CPSR>>29)&1, (m.Registros.CPSR>>28)&1,
					m.CPU.VFPS)
			}
		}
		if puntoActivo && pc == 0x11610 && puntoVistos < 200 {
			// Última suma antes de guardar pos: r6 = [sp+0x88], r0 = i*4.
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			sp := m.Registros.R[13]
			s2 := m.Memoria.Leer32(sp + 0x310)
			if f(s2) == 4.2960005 {
				puntoVistos++
				r6, r0 := m.Registros.R[6], m.Registros.R[0]
				fmt.Printf("FINAL paso=%d r6=0x%X r0=0x%X suma=%v,%v,%v posPrevia=%v,%v,%v\n",
					i, r6, r0, f(r6), f(r6+4), f(r6+8),
					f(sp+0x1E4+r0), f(sp+0x1E8+r0), f(sp+0x1EC+r0))
			}
		}
		if puntoActivo && (pc == 0x101F8 || pc == 0x11228) && puntoVistos < 200 {
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			sp := m.Registros.R[13]
			s2dir := sp + 4
			if pc == 0x11228 {
				s2dir = sp + 0x310
			}
			s2 := m.Memoria.Leer32(s2dir)
			if f(s2) == 4.2960005 {
				puntoVistos++
				ptr := m.Registros.R[1]
				if pc == 0x11228 {
					ptr = m.Registros.R[10]
				}
				fmt.Printf("TRAZA pc=0x%X paso=%d r0=0x%X r1=0x%X r2=0x%X r3=0x%X r8=0x%X sl=0x%X ptr=0x%X m=%v,%v,%v %v,%v,%v %v,%v,%v\n",
					pc, i, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3],
					m.Registros.R[8], m.Registros.R[10], ptr,
					f(ptr), f(ptr+4), f(ptr+8), f(ptr+0x10), f(ptr+0x14), f(ptr+0x18), f(ptr+0x20), f(ptr+0x24), f(ptr+0x28))
			}
		}
		if puntoActivo && pc == 0x114AC && puntoVistos < 60 {
			// Bucle de formación del punto local en dBoxBox2: r0 y r2 son las
			// filas de la matriz, sb = sp+0x204+ip el vector de entrada.
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			sp := m.Registros.R[13]
			s2 := m.Memoria.Leer32(sp + 0x310)
			if f(s2) == 4.2960005 {
				puntoVistos++
				r0, r2, ip := m.Registros.R[0], m.Registros.R[2], m.Registros.R[12]
				fmt.Printf("PUNTO paso=%d ip=0x%X r0=0x%X %v,%v,%v r2=0x%X %v,%v,%v sb=%v,%v,%v base10=0x%X base14=0x%X\n",
					i, ip, r0, f(r0), f(r0+4), f(r0+8), r2, f(r2), f(r2+4), f(r2+8),
					f(sp+0x204+ip), f(sp+0x204+ip+4), f(sp+0x204+ip+8),
					m.Memoria.Leer32(sp+0x10), m.Memoria.Leer32(sp+0x14))
			}
		}
		for _, e := range escriturasPaso {
			if e.paso == i {
				m.Memoria.Escribir32(e.dir, e.valor)
				fmt.Printf("ESCRIBE paso=%d dir=0x%X valor=0x%X\n", i, e.dir, e.valor)
			}
		}
		if lookAtActivo && pc == lookAtDir && lookAtVistos < 40 && i >= lookAtDesde {
			lookAtVistos++
			f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
			v := func(dir uint32) string { return fmt.Sprintf("%v,%v,%v", f(dir), f(dir+4), f(dir+8)) }
			fmt.Printf("LOOKAT paso=%d eye=%s center=%s up=%s\n", i,
				v(m.Registros.R[0]), v(m.Registros.R[1]), v(m.Registros.R[2]))
		}
		if objetoProy && pc == objetoDir && objProyVistos < 4 {
			objProyVistos++
			p, v := m.HLE.Proyeccion, m.HLE.Matriz
			fmt.Printf("OBJPROY paso=%d obj=0x%X pantalla=%dx%d frame=%dx%d\n",
				i, m.Registros.R[0], m.HLE.Ancho, m.HLE.Alto, m.HLE.FrameAncho, m.HLE.FrameAlto)
			for f := 0; f < 4; f++ {
				fmt.Printf("OBJPROY  fila%d proy=%v %v %v %v | mv=%v %v %v %v\n", f,
					p[f*4], p[f*4+1], p[f*4+2], p[f*4+3],
					v[f*4], v[f*4+1], v[f*4+2], v[f*4+3])
			}
		}
		if levelPathDump && pc == 0x6CEBC {
			// Se guarda la ÚLTIMA invocación: el estado cambia con el tiempo.
			levelPathActivo = true
			levelPathSeq = levelPathSeq[:0]
		}
		if levelPathActivo {
			// Las llamadas salen del rango y vuelven: no son el final. Se
			// cierra en el epílogo (pop del marco) o al llegar al tope.
			if pc == 0x6E0A6 || len(levelPathSeq) >= 2000 {
				levelPathActivo = false
				if !levelPathHecho {
					levelPathHecho = true
					enMeta := 0
					for _, d := range levelPathSeq {
						if d == 0x6D420 || d == 0x6D648 || d == 0x6D776 || d == 0x6D8F0 || d == 0x6DA66 || d == 0x6DD5E || d == 0x6DF28 || d == 0x6E09A {
							enMeta++
						}
					}
					fmt.Printf("LEVELPATH pasos=%d enMeta=%d\n", len(levelPathSeq), enMeta)
					for k, d := range levelPathSeq {
						if k >= 120 {
							fmt.Printf("LEVELPATH ... (%d más)\n", len(levelPathSeq)-120)
							break
						}
						fmt.Printf("LEVELPATH %d 0x%05X\n", k, d)
					}
				}
				levelPathSeq = levelPathSeq[:0]
			} else if pc >= 0x6CEBC && pc < 0x6E0A8 {
				levelPathSeq = append(levelPathSeq, pc)
			}
		}
		if objPathActivo {
			if pc == 0x65DB4 {
				objPathActual = m.Registros.R[0]
				c := objDistCeros[objPathActual]
				if m.Memoria.Leer32(objPathActual+0x48) == 0 {
					c[0]++
				} else {
					c[1]++
				}
				objDistCeros[objPathActual] = c
				g := objFlag800[objPathActual]
				if m.Memoria.Leer32(objPathActual+0x68)&0x800 != 0 {
					g[0]++
				} else {
					g[1]++
				}
				objFlag800[objPathActual] = g
			}
			if objPathActual != 0 && pc >= 0x65DB4 && pc < 0x67A24 {
				if objPathSets[objPathActual] == nil {
					objPathSets[objPathActual] = map[uint32]bool{}
				}
				objPathSets[objPathActual][pc] = true
			}
		}
		if objetoActivo && pc == objetoDir {
			// Entrada de sio2ObjectRender: qué objetos del nivel se dibujan.
			o := m.Registros.R[0]
			texto := func(dir uint32) string {
				var b []byte
				for k := uint32(0); k < 40; k++ {
					c := m.Memoria.Leer8(dir + k)
					if c == 0 || c < 32 || c > 126 {
						break
					}
					b = append(b, c)
				}
				return string(b)
			}
			clave := fmt.Sprintf("0x%X", o)
			if nombre := texto(m.Memoria.Leer32(o)) + "/" + texto(m.Memoria.Leer32(o+8)); nombre != "/" {
				clave += " " + nombre
			}
			// El HLE acumula los triángulos del objeto en curso.
			m.HLE.ObjetoActual = o
			if _, ya := objetosCampos[o]; !ya {
				// +0x48: distancia de cull; +0x6C: flags que exige el render.
				objetosCampos[o] = [2]uint32{m.Memoria.Leer32(o + 0x48), m.Memoria.Leer32(o + 0x6C)}
				if objTransVistos < 25 {
					if tr := m.Memoria.Leer32(o + 0x10C); tr != 0 {
						if d := m.Memoria.Leer32(tr); d != 0 {
							objTransVistos++
							f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
							fmt.Printf("OBJTRANS paso=%d obj=0x%X loc=%v,%v,%v m=%v,%v,%v,%v,%v,%v,%v,%v,%v\n",
								i, o, f(d), f(d+4), f(d+8),
								f(d+0x10), f(d+0x14), f(d+0x18), f(d+0x1C),
								f(d+0x20), f(d+0x24), f(d+0x28), f(d+0x2C), f(d+0x30))
							// Cadena objeto->física->cuerpo->forma: distingue
							// sólidos de anillos/agujeros por tipo de forma.
							if fisica := m.Memoria.Leer32(o + 0x110); fisica != 0 {
								if rb := m.Memoria.Leer32(fisica + 0x28); rb != 0 {
									if forma := m.Memoria.Leer32(rb + 0xC0); forma != 0 {
										fmt.Printf("OBJFORMA obj=0x%X rb=0x%X forma=0x%X", o, rb, forma)
										for k := uint32(0); k < 0x20; k += 4 {
											fmt.Printf(" +%X=%08X", k, m.Memoria.Leer32(forma+k))
										}
										fmt.Println()
									}
								}
							}
						}
					}
				}
			}
			objetosVistos[clave]++
		}
		if watchVFReg >= 0 && watchVFVisto < watchVFMax {
			// Las sondas corren antes de ejecutar pc: si el registro cambió
			// desde la iteración anterior, lo escribió la instrucción
			// `anterior`.
			if !watchVFInit {
				watchVFVal = m.CPU.VF[watchVFReg]
				watchVFInit = true
			} else if m.CPU.VF[watchVFReg] != watchVFVal {
				nuevo := m.CPU.VF[watchVFReg]
				enRango := watchVFPCHasta == 0 || (anterior >= watchVFPCDesde && anterior <= watchVFPCHasta)
				if enRango {
					fmt.Printf("VFESC reg=%d paso=%d pcEscritor=0x%X viejo=%08X nuevo=%08X\n",
						watchVFReg, i, anterior, watchVFVal, nuevo)
					watchVFVisto++
				}
				watchVFVal = nuevo
			}
		}
		if amortActivo && pc == 0x6EE94 && amortVistosFRM < 24 {
			amortVistosFRM++
			f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
			sio2 := m.Memoria.Leer32(0x8FE8C)
			ventana := uint32(0)
			if sio2 != 0 {
				ventana = m.Memoria.Leer32(sio2 + 0x1B8)
			}
			dt := float32(-1)
			if ventana != 0 {
				dt = f(ventana + 0x30)
			}
			fmt.Printf("FRM paso=%d pc=0x%X frm=%v ema=%v target_fps=%v ventana=0x%X dt=%v factor_d10=%v,%v d6=%v,%v\n", i, pc,
				math.Float32frombits(m.CPU.VF[14]), math.Float32frombits(m.CPU.VF[12]),
				f(0x8FE98), ventana, dt,
				math.Float32frombits(m.CPU.VF[20]), math.Float32frombits(m.CPU.VF[21]),
				math.Float32frombits(m.CPU.VF[12]), math.Float32frombits(m.CPU.VF[13]))
		}
		if amortActivo && (pc&^1 == 0x6C9C0 || pc&^1 == 0x6C9C8 || pc&^1 == 0x6C9E4 || pc&^1 == 0x6C9EC) && amortVistos < 24 {
			amortVistos++
			got := m.Memoria.Leer32(0x71068)
			nombre := ""
			for n, d := range m.StubDirs {
				if d == got {
					nombre = n
				}
			}
			doble := func(lo, hi uint32) float64 {
				return math.Float64frombits(uint64(lo) | uint64(hi)<<32)
			}
			fp := m.Registros.R[11]
			vx := float32(0)
			if _, _, cuerpo, ok := m.CuerpoBola(); ok {
				vx = math.Float32frombits(m.Memoria.Leer32(cuerpo + 0x130))
			}
			fmt.Printf("AMORT pc=0x%X paso=%d got=0x%X simbolo=%s fp=0x%X [fp]=%v vx=%v r0r1=%v r2r3=%v\n",
				pc, i, got, nombre, fp, math.Float32frombits(m.Memoria.Leer32(fp)), vx,
				doble(m.Registros.R[0], m.Registros.R[1]), doble(m.Registros.R[2], m.Registros.R[3]))
		}
		if hookVel && !hookVelArmado && !hookVelHecho && i >= hookVelDesde {
			if _, _, cuerpo, ok := m.CuerpoBola(); ok {
				hookVelObjetivo = cuerpo + 0x130 // velocidad lineal de btRigidBody
				hookVelArmado = true
				fmt.Printf("VELARM paso=%d cuerpo=0x%X\n", i, cuerpo)
			}
		}
		if hookBolaOff != 0 && !hookActivo && (hookDesde == 0 || uint64(i) >= hookDesde) {
			// Hook de escritura sobre un campo de la bola (p. ej. +0x34,
			// el origen del transform): distingue la integración de Bullet
			// de una escritura directa del controlador de la app.
			if _, _, cuerpo, ok := m.CuerpoBola(); ok {
				hookObjetivo = cuerpo + hookBolaOff
				hookEscritura = true
				hookActivo = true
				fmt.Printf("HOOKBOLA paso=%d cuerpo=0x%X objetivo=0x%X\n", i, cuerpo, hookObjetivo)
			}
		}
		if hookVel && hookVelArmado && i > hookVelHasta {
			hookVelArmado = false
			hookVelHecho = true
			fmt.Printf("VELFIN paso=%d vistos=%d\n", i, hookVelVistos)
		}
		if puertaActiva && (pc == 0x6BF9A || pc == 0x6BFB0) {
			// La bola que ve door_handler: [r2], [r2+4]; la puerta va en s16/s18.
			f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
			bx, by := f(m.Registros.R[2]), f(m.Registros.R[2]+4)
			px := math.Float32frombits(m.CPU.VF[16])
			py := math.Float32frombits(m.CPU.VF[18])
			fmt.Printf("PUERTA paso=%d pc=0x%X puerta=%v,%v bola=%v,%v dx=%v dy=%v destino=0x%X r0=0x%X r8=0x%X\n",
				i, pc, px, py, bx, by, bx-px, by-py, m.Registros.R[10], m.Registros.R[0], m.Registros.R[8])
			if pc == 0x6BFB0 {
				// Cadenas que decide la comparación de la puerta (bloqueada o no).
				leer := func(d uint32) string {
					p := m.Memoria.Leer32(d)
					if p == 0 || p+32 > m.Memoria.Tamano() {
						return ""
					}
					var b []byte
					for k := uint32(0); k < 32; k++ {
						c := m.Memoria.Leer8(p + k)
						if c == 0 {
							break
						}
						b = append(b, c)
					}
					return string(b)
				}
				fmt.Printf("PUERTACAD paso=%d 81B50=%q 819CC=%q 81B00=%q 819C8=%q desbloquea=%d\n",
					i, leer(0x81B50), leer(0x819CC), leer(0x81B00), leer(0x819C8),
					m.Memoria.Leer32(0x8FF0C))
			}
		}
		if metaActivo && pc == 0x6CC44 {
			// level_end_check(bolaX, bolaY): compara contra la meta global.
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			bx, by := math.Float32frombits(m.Registros.R[0]), math.Float32frombits(m.Registros.R[1])
			fx, fy := f(0x90038), f(0x9003C)
			dx, dy := float64(fx-bx), float64(fy-by)
			dist := math.Sqrt(dx*dx + dy*dy)
			if dist < metaMin {
				metaMin = dist
				fmt.Printf("META paso=%d bola=%v,%v meta=%v,%v dist=%v enRango=%v\n",
					i, bx, by, fx, fy, dist, dist <= 69)
			}
		}
		if metaActivo && pc == 0x6E77C && !nextLevelVisto {
			nextLevelVisto = true
			fmt.Printf("SIGUIENTE paso=%d loadnextlevel alcanzado\n", i)
		}
		if hookEscritura && !hookFijo && pc == 0x101F8 && !hookActivo && !hookArmadaUnaVez {
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			s2 := m.Memoria.Leer32(m.Registros.R[13] + 4)
			if f(s2) == 4.2960005 {
				hookObjetivo = m.Registros.R[13] - 0x30C + 0x10
				hookActivo = true
				hookArmadaUnaVez = true
				fmt.Printf("HOOKARM dir=0x%X valor0=0x%X valor4=0x%X\n", hookObjetivo,
					m.Memoria.Leer32(hookObjetivo), m.Memoria.Leer32(hookObjetivo+4))
			}
		}
		if hookEscritura && !hookFijo && pc == 0x116B6 && hookActivo {
			hookActivo = false
			fmt.Printf("HOOKFIN vistos=%d\n", hookVistos)
		}
		if puntoActivo && pc == 0x101F8 && !slArmada && !slHecha {
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			if f(m.Memoria.Leer32(m.Registros.R[13]+4)) == 4.2960005 {
				slArmada = true
				slAnterior = m.Registros.R[10]
				fmt.Printf("SLARM sl=0x%X\n", slAnterior)
			}
		}
		if puntoActivo && slArmada {
			if pc == 0x116B6 {
				slArmada = false
				slHecha = true
			} else if m.Registros.R[10] != slAnterior {
				fmt.Printf("SLCAMBIO paso=%d pc=0x%X pcAnt=0x%X de=0x%X a=0x%X\n",
					i, pc, slPcAnterior, slAnterior, m.Registros.R[10])
				slAnterior = m.Registros.R[10]
			}
		}
		slPcAnterior = pc
		if watchDinamica && pc == 0x101F8 && !watchArmada {
			// Arma el watch sobre sp_final+offset en la llamada de la bola,
			// cuando ya se conoce el marco. El offset se elige con
			// IOS_WATCH_DINAMICA_OFF (por defecto 0x1E4, pos del contacto).
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			s2 := m.Memoria.Leer32(m.Registros.R[13] + 4)
			if f(s2) == 4.2960005 {
				dirVigilada = m.Registros.R[13] - 0x30C + watchDinamicaOff
				valorVigilado = m.Memoria.Leer32(dirVigilada)
				watchArmada = true
				fmt.Printf("WATCHARM dir=0x%X valor=0x%X\n", dirVigilada, valorVigilado)
			}
		}
		if box2Pila && pc == 0x116B6 && pilaDumps < 1 {
			// Fin de dBoxBox2 con el marco intacto: volcar los locales como
			// float para localizar p, q y el eje elegido. Sólo para la
			// llamada de la bola (side2 = 4.296).
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			sp := m.Registros.R[13]
			s2p := m.Memoria.Leer32(sp + 0x310)
			if f(s2p) == 4.2960005 {
				pilaDumps++
				for k := uint32(0); k < 0x2AC; k += 4 {
					v := f(sp + k)
					if v != 0 || math.IsNaN(float64(v)) {
						fmt.Printf("BOX2P +0x%03X bits=%08X v=%v\n", k, m.Memoria.Leer32(sp+k), v)
					}
				}
			}
		}
		if traceStepSim && pc == 0x20580 && pasosStepSimVistos < pasosStepSimMax && uint64(i) >= pasoDesde {
			// stepSimulation(dt, maxSubSteps, fixedTimeStep): argumentos reales
			// con los que la app integra la física.
			pasosStepSimVistos++
			fmt.Printf("STEPSIM paso=%d dt=%v maxSub=%d fijo=%v\n", i,
				math.Float32frombits(m.Registros.R[1]), int32(m.Registros.R[2]),
				math.Float32frombits(m.Registros.R[3]))
		}
		if traceCuerpos {
			switch {
			case pc == 0x20738, // addRigidBody(body[, grupo, máscara])
				pc == 0x20790, // addRigidBody(body)
				pc == 0x20270: // removeRigidBody(body)
				if cuerposVistos < 400 {
					cuerposVistos++
					fmt.Printf("CUERPOADD pc=0x%X paso=%d mundo=0x%X cuerpo=0x%X\n", pc, i, m.Registros.R[0], m.Registros.R[1])
				}
			}
		}
		if manifoldActivo && pc == 0x2C1A8 {
			man := m.Registros.R[0]
			pt := m.Registros.R[1]
			// Censo de cuerpos que pasan por el manifold: identifica por
			// posición cuál es la bola aunque su dirección no se conozca.
			b0, b1 := m.Memoria.Leer32(man+0x290), m.Memoria.Leer32(man+0x294)
			if cuerposMan == nil {
				cuerposMan = map[uint32]int{}
			}
			cuerposMan[b0]++
			cuerposMan[b1]++
			// Contactos de la bola, separados del censo general: en level1 la
			// pregunta es si la bola toca algo. Se guarda el OTRO cuerpo.
			if _, _, bola, ok := m.CuerpoBola(); ok {
				if contactosBola == nil {
					contactosBola = map[uint32]int{}
				}
				if b0 == bola {
					contactosBola[b1]++
				} else if b1 == bola {
					contactosBola[b0]++
				}
			}
			// Reconstruye el punto de mundo a partir de cada punto local con
			// el transform de su cuerpo (btTransform en cuerpo+4, origen +0x34).
			mundo := func(cuerpo uint32, local uint32) (float32, float32, float32) {
				f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
				x, y, z := f(local), f(local+4), f(local+8)
				rx := f(cuerpo+4)*x + f(cuerpo+8)*y + f(cuerpo+0xC)*z + f(cuerpo+0x34)
				ry := f(cuerpo+0x14)*x + f(cuerpo+0x18)*y + f(cuerpo+0x1C)*z + f(cuerpo+0x38)
				rz := f(cuerpo+0x24)*x + f(cuerpo+0x28)*y + f(cuerpo+0x2C)*z + f(cuerpo+0x3C)
				return rx, ry, rz
			}
			// IOS_MAN_FILTRO acota la salida a un cuerpo (p. ej. la bola):
			// sin filtro el tope se agota antes del aterrizaje. Nunca se usa
			// `continue` aquí: las sondas corren antes de m.Paso() y saltarlo
			// dejaría el paso sin ejecutar.
			mostrar := manFiltro == 0 || b0 == manFiltro || b1 == manFiltro
			if mostrar && manVistos < 4000 {
				manVistos++
				wA0, wA1, wA2 := mundo(b0, pt)
				wB0, wB1, wB2 := mundo(b1, pt+0x10)
				fmt.Printf("MAN paso=%d man=0x%X b0=0x%X b1=0x%X n=%d dist=%v nrm=%v,%v,%v pA=%v,%v,%v pB=%v,%v,%v wA=%v,%v,%v wB=%v,%v,%v fric=%v rest=%v imp=%v lat1=%v lat2=%v\n", i, man,
					m.Memoria.Leer32(man+0x290), m.Memoria.Leer32(man+0x294),
					m.Memoria.Leer32(man+0x298),
					math.Float32frombits(m.Memoria.Leer32(pt+0x50)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x40)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x44)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x48)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x00)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x04)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x08)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x10)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x14)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x18)),
					wA0, wA1, wA2, wB0, wB1, wB2,
					math.Float32frombits(m.Memoria.Leer32(pt+0x54)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x58)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x5C)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x60)),
					math.Float32frombits(m.Memoria.Leer32(pt+0x64)))
			}
		}
		if toqueDumpActivo && pc == 0x60E0 {
			// touchesBegan/Moved de EAGLView: acaba de cargar r3 = punto de
			// toque ([[pvars+0x6C]]+0x1B8 → +8). Muestra qué coordenada
			// guardó la app del toque que le entregó el HLE.
			f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
			r3 := m.Registros.R[3]
			fmt.Printf("TODUMP paso=%d punto=0x%X x=%v y=%v\n", i, r3, f(r3), f(r3+4))
		}
		if worldDumpActivo && pc == 0x20322 && len(cuerposMundo) < 200 {
			// btDiscreteDynamicsWorld::applyGravity recorre el array de
			// cuerpos del mundo y en 0x20322 llama a btRigidBody::applyGravity
			// con el cuerpo en R0. Un listado distinto por puntero muestra si
			// conviven cuerpos de otro nivel tras la carga.
			b := m.Registros.R[0]
			if b != 0 && !cuerposMundo[b] {
				if cuerposMundo == nil {
					cuerposMundo = map[uint32]bool{}
				}
				cuerposMundo[b] = true
				f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
				fmt.Printf("MUNDO paso=%d b=0x%X pos=%v,%v,%v invm=%v forma=0x%X\n", i, b,
					f(b+0x34), f(b+0x38), f(b+0x3C), f(b+0x150), m.Memoria.Leer32(b+0xC0))
			}
		}
		if agravDumpActivo && pc == 0x2EAB6 {
			// En btRigidBody::applyGravity, justo tras calcular r1 = this+off:
			// el offset identifica el vector que se aplica como fuerza
			// (m_gravity escalado en 0x174 o el crudo en 0x184).
			if _, _, cuerpo, okBola := m.CuerpoBola(); okBola && m.Registros.R[0] == cuerpo {
				fmt.Printf("AGRAV paso=%d r0=0x%X r1=0x%X off=0x%X\n",
					i, m.Registros.R[0], m.Registros.R[1], m.Registros.R[1]-m.Registros.R[0])
			}
		}
		if xformDumpActivo && pc == 0x2EEE0 && xformVistos < 40 {
			// Entrada de btRigidBody::setCenterOfMassTransform: R0=this,
			// R1=&transform. El LR dice si la posición la integra Bullet
			// (integrateTransforms) o la impone el controlador de la app.
			if _, _, cuerpo, okBola := m.CuerpoBola(); okBola && m.Registros.R[0] == cuerpo {
				xformVistos++
				t := m.Registros.R[1]
				f := func(b uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(b)) }
				fmt.Printf("XFORM paso=%d lr=0x%X t=0x%X origen=%v,%v,%v\n",
					i, m.Registros.R[14], t, f(t+0x30), f(t+0x34), f(t+0x38))
			}
		}
		if gravDumpActivo && pc == 0x2EA50 && gravVistos < gravMax {
			// Entrada de btRigidBody::setGravity: R0=this, R1=&aceleración
			// (por referencia: el cuerpo la copia con `ldm r4` en 0x2EA8C).
			// El vector es la aceleración pedida por la app; lo que queda
			// guardado en el cuerpo es ese vector escalado por la masa.
			if _, _, cuerpo, okBola := m.CuerpoBola(); okBola && m.Registros.R[0] == cuerpo {
				dir := m.Registros.R[1]
				vector := [4]uint32{m.Memoria.Leer32(dir), m.Memoria.Leer32(dir + 4),
					m.Memoria.Leer32(dir + 8), m.Memoria.Leer32(dir + 12)}
				if gravVistos == 0 || vector != gravUltimo {
					gravVistos++
					gravUltimo = vector
					f := func(b uint32) float32 { return math.Float32frombits(b) }
					fmt.Printf("GRAVSET paso=%d cuerpo=0x%X lr=0x%X v=%v,%v,%v,%v acel=%v,%v,%v\n", i, cuerpo,
						m.Registros.R[14], f(vector[0]), f(vector[1]), f(vector[2]), f(vector[3]),
						m.AcelX, m.AcelY, m.AcelZ)
				}
			}
		}
		if (cajaActiva && pc == 0x0FC80) || (convexaActiva && pc == 0x1942C) || (esferaActiva && pc == 0x3E0D4) {
			if colisionesVistas < 400 {
				colisionesVistas++
				fmt.Printf("COLL pc=0x%X paso=%d b0=0x%X b1=0x%X r3=0x%X\n",
					pc, i, m.Registros.R[1], m.Registros.R[2], m.Registros.R[3])
			}
		}
		if bolaXformPaso > 0 && i == bolaXformPaso {
			// Comprobación del offset de Y: compara el transform SIO2 que usa
			// la UI con el origen del btTransform del cuerpo rígido de Bullet
			// (vptr 4 + matriz 0x30 => origen en rb+0x34).
			if obj, loc, cuerpo, okBola := m.CuerpoBola(); okBola {
				fmt.Printf("BX paso=%d obj=0x%X loc=0x%X rb=0x%X\n", i, obj, loc, cuerpo)
				for k := uint32(0); k < 0x40; k += 4 {
					b := m.Memoria.Leer32(loc + k)
					fmt.Printf("BXLOC +0x%02X bits=0x%08X f=%v\n", k, b, math.Float32frombits(b))
				}
				for k := uint32(0x00); k < 0x50; k += 4 {
					b := m.Memoria.Leer32(cuerpo + k)
					fmt.Printf("BXRBT +0x%02X bits=0x%08X f=%v\n", k, b, math.Float32frombits(b))
				}
				for k := uint32(0xF0); k < 0x190; k += 4 {
					b := m.Memoria.Leer32(cuerpo + k)
					fmt.Printf("BXRBF +0x%02X bits=0x%08X f=%v\n", k, b, math.Float32frombits(b))
				}
				tr := m.Memoria.Leer32(obj + 0x10C)
				for k := uint32(0); k < 0x40; k += 4 {
					fmt.Printf("BXTR +0x%02X = 0x%X\n", k, m.Memoria.Leer32(tr+k))
				}
				// Lista completa del nivel: nombre, cuerpo y masa inversa de
				// cada objeto, para saber si hay más de un Sphere003 y cuál
				// es el dinámico.
				s := m.Memoria.Leer32(0x8FE8C)
				nivel := m.Memoria.Leer32(s + 0x1C0)
				if nivel != 0 {
					n := m.Memoria.Leer32(nivel + 0x84)
					lista := m.Memoria.Leer32(nivel + 0x88)
					for k := uint32(0); k < n && k < 256; k++ {
						o := m.Memoria.Leer32(lista + k*4)
						if o == 0 {
							continue
						}
						nom := func(dir uint32) string {
							var b []byte
							for c := uint32(0); c < 32; c++ {
								v := m.Memoria.Leer8(dir + c)
								if v == 0 || v < 32 || v > 126 {
									break
								}
								b = append(b, v)
							}
							return string(b)
						}(o)
						fis := m.Memoria.Leer32(o + 0x110)
						rb := uint32(0)
						if fis != 0 {
							rb = m.Memoria.Leer32(fis + 0x28)
						}
						invm := float32(-1)
						lx, ly, lz := float32(0), float32(0), float32(0)
						if rb != 0 {
							invm = math.Float32frombits(m.Memoria.Leer32(rb + 0x150))
						}
						if t := m.Memoria.Leer32(o + 0x10C); t != 0 {
							if d := m.Memoria.Leer32(t); d != 0 {
								lx = math.Float32frombits(m.Memoria.Leer32(d))
								ly = math.Float32frombits(m.Memoria.Leer32(d + 4))
								lz = math.Float32frombits(m.Memoria.Leer32(d + 8))
							}
						}
						fmt.Printf("BXOBJ k=%d obj=0x%X nom=%q rb=0x%X invm=%v loc=%v,%v,%v\n",
							k, o, nom, rb, invm, lx, ly, lz)
					}
				}
			} else {
				fmt.Printf("BX paso=%d bola no localizada\n", i)
			}
		}
		if pc == 0x48D6C || pc == 0x48E38 || pc == 0x48DD0 {
			if fisApliques < 8 {
				fisApliques++
				fmt.Printf("APLICA pc=0x%X paso=%d r0=0x%X r1=0x%X\n", pc, i, m.Registros.R[0], m.Registros.R[1])
			}
		}
		switch pc {
		case 0xBE98:
			inicializaciones++
		case 0xDF60:
			cargando++
		case 0xC2F0:
			progreso++
		case 0x34458:
			fontbuild++
			if fontbuild == 1 {
				d := m.Registros.R[0]
				for k := uint32(0); k < 0x40; k += 4 {
					fmt.Printf("FONTOBJ +0x%X = 0x%X\n", k, m.Memoria.Leer32(d+k))
				}
			}
		case 0x7EA8:
			fontprint++
			if fontprint <= 4 {
				p, v := m.HLE.Proyeccion, m.HLE.Matriz
				fmt.Printf("FONTM paso=%d r0=0x%X r1=0x%X r2=0x%X r3=0x%X\n",
					i, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3])
				r1 := m.Registros.R[1]
				fmt.Printf("FONTPOS dir=0x%X vals=(%v,%v,%v) texto=%q\n", r1,
					math.Float32frombits(m.Memoria.Leer32(r1)),
					math.Float32frombits(m.Memoria.Leer32(r1+4)),
					math.Float32frombits(m.Memoria.Leer32(r1+8)),
					leerTextoPRUEBA(m.Memoria.Leer8, m.Registros.R[2]))
				fmt.Printf("FONTMATR proy=[%v %v %v %v] mv=[%v %v %v %v %v %v %v %v]\n",
					p[0], p[5], p[10], [2]float32{p[12], p[13]},
					v[0], v[1], v[4], v[5], v[8], v[9], v[10], [2]float32{v[12], v[13]})
			}
		}
		if haySondas || pc == 0x47F8 {
			if accion != "" && i == accionPaso {
				m.PedirAccion(accion)
				fmt.Printf("ACCION encolada=%s paso=%d\n", accion, i)
			}
			if alertaClickPaso != 0 && !alertaClickHecho && uint64(i) >= alertaClickPaso &&
				(alertaClickCada == 0 || (uint64(i)-alertaClickPaso)%uint64(alertaClickCada) == 0) {
				m.PedirClicAlerta(alertaClickIdx)
				fmt.Printf("ALERTA solicitado indice=%d paso=%d\n", alertaClickIdx, i)
				if alertaClickCada == 0 {
					// Sin cadencia el clic es único: con `>=` se pedía en cada
					// paso y el evento se reinyectaba sin parar.
					alertaClickHecho = true
				}
			}
			if alertaAuto {
				// Pulsa el botón 0 de cada alerta distinta (objeto, título y
				// botón): la app reutiliza la misma dirección para alertas
				// sucesivas, así que la identidad es el texto, no el objeto.
				if a := m.HLE.Alerta; a != nil && a.Visible && len(a.Titulos) > 0 {
					boton := a.Titulos[0]
					if a.Objeto != alertaAutoObj || a.Titulo != alertaAutoTitulo || boton != alertaAutoBoton {
						m.PedirClicAlerta(0)
						alertaAutoObj, alertaAutoTitulo, alertaAutoBoton = a.Objeto, a.Titulo, boton
						alertaAutoUltimo = uint64(i)
						fmt.Printf("ALERTAAUTO paso=%d obj=0x%X titulo=%q boton=%q\n",
							i, a.Objeto, m.TextoHLE(a.Titulo), m.TextoHLE(boton))
					}
				}
			}
			if tocCada > 0 && i > 0 && i%tocCada == 0 && i >= tocDesde {
				if tocBegan && !tocBeganHecho {
					tocBeganHecho = true
					_ = m.EnviarToqueInicio(tocX, tocY)
				} else if tocMovimiento {
					_ = m.EnviarToqueMovimiento(tocX, tocY)
				} else {
					_ = m.EnviarToque(tocX, tocY)
				}
			}
			if len(toquesProg) > 0 && i == toquesProg[0].paso {
				e := toquesProg[0]
				toquesProg = toquesProg[1:]
				var err error
				switch e.sel {
				case "inicio":
					err = m.EnviarToqueInicio(e.x, e.y)
				case "movimiento":
					err = m.EnviarToqueMovimiento(e.x, e.y)
				default:
					err = m.EnviarToque(e.x, e.y)
				}
				fmt.Printf("TOQUEPROG paso=%d sel=%s x=%v y=%v err=%v\n", i, e.sel, e.x, e.y, err)
			}
			if watch97eActivo && !watch97eArmada && pc == 0x6C97E {
				// La dirección del cuerpo varía entre corridas: se arma el
				// watch en m_gravity (cuerpo+0x174) al ejecutarse el control.
				watch97eArmada = true
				dirVigilada = m.Registros.R[0] + 0x174
				valorVigilado = m.Memoria.Leer32(dirVigilada)
				fmt.Printf("WATCHARM 97e dir=0x%X valor=0x%X paso=%d\n", dirVigilada, valorVigilado, i)
			}
			if zeroPadActivo && pc == 0x6E14E {
				// Experimento: anula Q justo antes de que el pad lo lea,
				// usando la dirección real de esta corrida.
				dir := m.Registros.R[2]
				m.Memoria.Escribir32(dir, 0)
				m.Memoria.Escribir32(dir+4, 0)
			}
			if watchPadActivo && !watchPadArmada && pc == 0x6E168 {
				// Primera comparación del pad: Q ya está en r2. Se vigila su
				// contenido para encontrar quién lo escribe.
				watchPadArmada = true
				dirVigilada = m.Registros.R[2]
				valorVigilado = m.Memoria.Leer32(dirVigilada)
				fmt.Printf("WATCHARM pad dir=0x%X valor=0x%X paso=%d\n", dirVigilada, valorVigilado, i)
			}
			if dirVigilada != 0 {
				v := m.Memoria.Leer32(dirVigilada)
				if i > 0 && v != valorVigilado && roturasVistas < 200 {
					roturasVistas++
					ultimoSVC := uint32(0)
					if n := len(m.SVCs); n > 0 {
						ultimoSVC = m.SVCs[n-1]
					}
					fmt.Printf("WATCH paso=%d pc=0x%X escribio=0x%X dir=0x%X de=0x%X a=0x%X r0=0x%X r1=0x%X r2=0x%X r3=0x%X r4=0x%X r5=0x%X r9=0x%X lr=0x%X svc=%d simbolo=%s src=%08X,%08X,%08X,%08X vel=%v,%v,%v\n",
						i, pc, anterior, dirVigilada, valorVigilado, v, m.Registros.R[0], m.Registros.R[1],
						m.Registros.R[2], m.Registros.R[3], m.Registros.R[4], m.Registros.R[5],
						m.Registros.R[9], m.Registros.R[14], ultimoSVC,
						m.Trampolinas[ultimoSVC],
						m.Memoria.Leer32(m.Registros.R[9]), m.Memoria.Leer32(m.Registros.R[9]+4),
						m.Memoria.Leer32(m.Registros.R[9]+8), m.Memoria.Leer32(m.Registros.R[9]+12),
						math.Float32frombits(m.Memoria.Leer32(m.Registros.R[0]+0x100)),
						math.Float32frombits(m.Memoria.Leer32(m.Registros.R[0]+0x104)),
						math.Float32frombits(m.Memoria.Leer32(m.Registros.R[0]+0x108)))
				}
				valorVigilado = v
			}
			if rangoDesde != 0 && pc >= rangoDesde && pc <= rangoHasta && rangoVistos < rangoCap &&
				(rangoRo == 0 || m.Registros.R[0] == rangoRo) {
				rangoVistos++
				leer := func(dir uint32) uint32 {
					if dir+4 <= m.Memoria.Tamano() {
						return m.Memoria.Leer32(dir)
					}
					return 0
				}
				fmt.Printf("RANGO pc=0x%X paso=%d r0=0x%X r1=0x%X r2=0x%X r3=0x%X r4=0x%X r10=0x%X s14=%v memr1=0x%X memr2=0x%X memr3=0x%X\n",
					pc, i, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2],
					m.Registros.R[3], m.Registros.R[4], m.Registros.R[10],
					math.Float32frombits(m.CPU.VF[14]), leer(m.Registros.R[1]), leer(m.Registros.R[2]), leer(m.Registros.R[3]))
				_ = spPrev
			}
			if dirRotura != 0 && pc == dirRotura && roturasVistas < 400 && (dirRotura != 0x2E7C || i > 9390000) && (dirRotura != 0x3A5DC || i > 18085000) && (dirRotura != 0x364C0 || i > 17300000) && (dirRotura != 0x147430 || i > 17352000) && (dirRotura != 0x3A5B8 || i < 9500000) && (dirRotura != 0x33864 || (i > 6000000 && i < 9500000)) && (dirRotura != 0x362C8 || (i > 6000000 && i < 9500000)) && (dirRotura != 0x3A5F4 || i > 24900000) && (dirRotura != 0x3A5F8 || i > 24898000) && (dirRotura != 0x3A874 || i > 24903400) {
				if breakVFActivo {
					f := func(d uint32) float32 { return math.Float32frombits(d) }
					fmt.Printf("BREAKVF pc=0x%X paso=%d d8=%v d9=%v pos=%v,%v,%v vec3=%v,%v,%v VF=",
						pc, i, f(m.CPU.VF[16]), f(m.CPU.VF[18]),
						f(m.Memoria.Leer32(m.Registros.R[2])), f(m.Memoria.Leer32(m.Registros.R[2]+4)),
						f(m.Memoria.Leer32(m.Registros.R[2]+8)),
						f(m.Memoria.Leer32(m.Registros.R[3])), f(m.Memoria.Leer32(m.Registros.R[3]+4)),
						f(m.Memoria.Leer32(m.Registros.R[3]+8)))
					for k := 0; k < 32 && k < len(m.CPU.VF); k++ {
						fmt.Printf("%08X", m.CPU.VF[k])
					}
					fmt.Println()
				}
				roturasVistas++
				leer := func(dir uint32) string {
					var b []byte
					for k := uint32(0); k < 32; k++ {
						c := m.Memoria.Leer8(dir + k)
						if c == 0 {
							break
						}
						b = append(b, c)
					}
					return string(b)
				}
				sel1 := leer(m.Registros.R[1])
				fmt.Printf("BREAK pc=0x%X paso=%d r0=0x%X r1=0x%X r2=0x%X r3=0x%X r5=0x%X [r5]=0x%X sel=%q nom=%q dif=0x%X r4=0x%X r6=0x%X r10=0x%X flagA20D4=0x%X ballx=%v bally=%v padx=%v pady=%v velaccel=%v turnaccel=%v uso=%d transport=%d tstart=%d acel=%v,%v,%v vf=%v,%v,%v,%v m3=%v vg=0x%X off=0x%X\n",
					pc, i, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3], m.Registros.R[5],
					m.Memoria.Leer32(m.Registros.R[5]), sel1, leer(m.Registros.R[2]),
					m.Memoria.Leer32(0xAFF60), m.Registros.R[4], m.Registros.R[6], m.Registros.R[10], m.Memoria.Leer32(0xA20D4),
					math.Float32frombits(m.Memoria.Leer32(0xBDC9C)),
					math.Float32frombits(m.Memoria.Leer32(0xBDCA0)),
					math.Float32frombits(m.Memoria.Leer32(0xBDDD4)),
					math.Float32frombits(m.Memoria.Leer32(0xBDDD8)),
					math.Float32frombits(m.Memoria.Leer32(0xBDDDC)),
					math.Float32frombits(m.Memoria.Leer32(0xBDE0)),
					m.Memoria.Leer32(0xAFFE0),
					m.Memoria.Leer32(0xAFF9C), m.Memoria.Leer32(0xAFF88),
					math.Float32frombits(m.Memoria.Leer32(m.Memoria.Tamano()-0x300)),
					math.Float32frombits(m.Memoria.Leer32(m.Memoria.Tamano()-0x2FC)),
					math.Float32frombits(m.Memoria.Leer32(m.Memoria.Tamano()-0x2F8)),
					math.Float32frombits(m.CPU.VF[12]), math.Float32frombits(m.CPU.VF[13]),
					math.Float32frombits(m.CPU.VF[14]), math.Float32frombits(m.CPU.VF[15]),
					math.Float32frombits(m.Memoria.Leer32(m.Registros.R[3])),
					m.Memoria.Leer32(m.Registros.R[5]+0x1C8),
					m.Memoria.Leer32(m.Memoria.Leer32(m.Registros.R[5]+0x1C8)+0x50))
			}
			if dbgEvery && i >= 24903680 && i <= 24903831 {
				fmt.Printf("EVERY paso=%d pc=0x%X r0=0x%X r5=0x%X CPSR=0x%X\n", i, pc, m.Registros.R[0], m.Registros.R[5], m.Registros.CPSR)
			}
			if dbgPath && i > 24903600 && roturasVistas < 400 &&
				(pc == 0x3A874 || pc == 0x3A878 || pc == 0x3A87C || pc == 0x3A880 || pc == 0x3A884 || pc == 0x3A88C || pc == 0x3A890 || pc == 0x3AA88) {
				fmt.Printf("PATH paso=%d pc=0x%X op=0x%X r0=0x%X r5=0x%X CPSR=0x%X\n", i, pc, m.Memoria.Leer32(pc), m.Registros.R[0], m.Registros.R[5], m.Registros.CPSR)
				roturasVistas++
			}
			if pc == 0x3A884 && dbgCond && i > 24900000 && roturasVistas < 400 {
				r4 := m.Registros.R[4]
				fmt.Printf("COND paso=%d r4=0x%X n84=%d idx=%d CPSR=0x%X\n",
					i, r4, m.Memoria.Leer32(r4+0x84), m.Registros.R[5], m.Registros.CPSR)
				roturasVistas++
			}
			if pc == 0x3A860 && dbgGet && i > 24900000 && roturasVistas < 400 {
				r4 := m.Registros.R[4]
				tbl := m.Memoria.Leer32(r4 + 0x88)
				idx := m.Registros.R[5]
				nom := ""
				if tbl != 0 {
					dir := m.Memoria.Leer32(tbl + idx*4)
					var b []byte
					for k := uint32(0); k < 24; k++ {
						c := m.Memoria.Leer8(dir + k)
						if c == 0 || c < 32 || c > 126 {
							break
						}
						b = append(b, c)
					}
					nom = string(b)
				}
				fmt.Printf("GET paso=%d r4=0x%X n84=%d n7c=%d idx=%d nom=%q\n",
					i, r4, m.Memoria.Leer32(r4+0x84), m.Memoria.Leer32(r4+0x7c), idx, nom)
				roturasVistas++
			}
			if pc == 0x9CFC && dbgRes && roturasVistas < 400 {
				r := m.Registros.R[0]
				n := m.Memoria.Leer32(r + 0x84)
				t := m.Memoria.Leer32(r + 0x88)
				corto := func(dir uint32) string {
					var b []byte
					for k := uint32(0); k < 24; k++ {
						c := m.Memoria.Leer8(dir + k)
						if c == 0 || c < 32 || c > 126 {
							break
						}
						b = append(b, c)
					}
					return string(b)
				}
				fmt.Printf("RES paso=%d r=0x%X n=%d t=0x%X busc=%q names=", i, r, n, t, corto(m.Registros.R[2]))
				for j := uint32(0); j < n && j < 64; j++ {
					o := m.Memoria.Leer32(t + j*4)
					if o != 0 {
						fmt.Printf("%q ", corto(o))
					}
				}
				fmt.Printf("\n")
			}
			if pc == 0x377CC && dbgReloj && roturasVistas < 400 {
				r1v := m.Registros.R[1]
				fmt.Printf("ADDBRANCH paso=%d r1=0x%X r3=0x%X r1_28=0x%X r0=0x%X\n",
					i, r1v, m.Registros.R[3], m.Memoria.Leer32(r1v+0x28), m.Registros.R[0])
				roturasVistas++
			}
			if pc == 0xCCD0 && dbgReloj && roturasVistas < 400 {
				fmt.Printf("RELOJ2 paso=%d r0=0x%X vf14=0x%X\n", i, m.Registros.R[0], m.CPU.VF[14])
				roturasVistas++
			}
			if pc == 0x3C8E0 && dbgReloj && roturasVistas < 400 {
				fmt.Printf("RELOJ paso=%d ahora=0x%X inicio=0x%X\n", i, m.Registros.R[2], m.Registros.R[3])
				roturasVistas++
			}
			if i == 0 && dbgStart {
				fmt.Printf("BODY140 inicio=0x%X\n", m.Memoria.Leer32(0xCBBED0))
				fmt.Printf("START tam=0x%X AFF94=0x%X AFF60=0x%X AFF64=0x%X\n",
					m.Memoria.Tamano(), m.Memoria.Leer32(0xAFF94), m.Memoria.Leer32(0xAFF60), m.Memoria.Leer32(0xAFF64))
			}
			if pc == 0x69ECC && dbgPredict && roturasVistas < 20 {
				fmt.Printf("PREDICT paso=%d body=0x%X r1=0x%X dst=0x%X val=0x%X lr=0x%X\n",
					i, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2],
					m.Memoria.Leer32(m.Registros.R[2]), m.Registros.R[14])
				roturasVistas++
			}
			if pc == 0x87B0 && dbgVf14 && roturasVistas < 20 {
				r2 := m.Registros.R[2]
				fmt.Printf("VLDR140 paso=%d r2=0x%X dir=0x%X val=0x%X r5=0x%X\n",
					i, r2, r2+0x140, m.Memoria.Leer32(r2+0x140), m.Registros.R[5])
				roturasVistas++
			}
			if dbgVf14 && roturasVistas < 12 &&
				(pc == 0xCCD0 || pc == 0xCCEC || pc == 0xCCF0 || pc == 0xCD04 || pc == 0xCD28 ||
					pc == 0x87B8 || pc == 0x87BC || pc == 0x87C4 || pc == 0x87C8) {
				fmt.Printf("VF14 paso=%d pc=0x%X vf14=0x%X vf15=0x%X lr=0x%X\n",
					i, pc, m.CPU.VF[14], m.CPU.VF[15], m.Registros.R[14])
				roturasVistas++
			}
			if pc == 0x87B8 && dbgGuard && roturasVistas < 2 {
				fmt.Printf("GUARDDIR paso=%d off=0x%X dir=0x%X valor=0x%X\n",
					i, m.Registros.R[3], 0x87C0+m.Registros.R[3], m.Memoria.Leer32(0x87C0+m.Registros.R[3]))
			}
			if pc == 0x87BC && dbgGuard && roturasVistas < 400 {
				fmt.Printf("GUARD paso=%d r3=0x%X d7=0x%X%08X\n", i, m.Registros.R[3], m.CPU.VF[15], m.CPU.VF[14])
				roturasVistas++
			}
			if pc == 0x2E4C && dbgNan && i > 13180000 && roturasVistas < 400 {
				src := m.Registros.R[1]
				fmt.Printf("NAN paso=%d src=0x%X w0=0x%X w1=0x%X w2=0x%X w3=0x%X\n",
					i, src, m.Memoria.Leer32(src), m.Memoria.Leer32(src+4), m.Memoria.Leer32(src+8), m.Memoria.Leer32(src+0xC))
				roturasVistas++
			}
			if pc == 0x35EE4 && dbgXform && roturasVistas < 400 {
				r6 := m.Registros.R[6]
				phys := m.Memoria.Leer32(r6 + 0x10C)
				transform := m.Memoria.Leer32(phys + 0x10)
				fmt.Printf("XFORM paso=%d obj=0x%X phys=0x%X tr=0x%X dst=0x%X src0=0x%X src4=0x%X src8=0x%X\n",
					i, r6, phys, transform, phys,
					m.Memoria.Leer32(transform+0x30), m.Memoria.Leer32(transform+0x34), m.Memoria.Leer32(transform+0x38))
				roturasVistas++
			}
			if pc == 0x388B0 && dbgMotion && roturasVistas < 400 {
				mo := m.Registros.R[0]
				fmt.Printf("MOTION paso=%d this=0x%X dst0=0x%X dst4=0x%X dst8=0x%X\n",
					i, mo, m.Memoria.Leer32(mo+0x34), m.Memoria.Leer32(mo+0x38), m.Memoria.Leer32(mo+0x3C))
				roturasVistas++
			}
			if dbgR4 && i >= 21495940 && i <= 21495980 {
				fmt.Printf("R4 paso=%d pc=0x%X r4=0x%X evt=%v ep=%v lr=0x%X\n", i, pc,
					m.Registros.R[4], m.EventoActivo, m.EventoPreserva, m.Registros.R[14])
			}
			if pc == 0x3A3C4 && dbgGetEntry && i > 13369000 && roturasVistas < 400 {
				leerC := func(dir uint32) string {
					var b []byte
					for k := uint32(0); k < 20; k++ {
						c := m.Memoria.Leer8(dir + k)
						if c == 0 || c < 32 || c > 126 {
							break
						}
						b = append(b, c)
					}
					return string(b)
				}
				fmt.Printf("GETENTRY paso=%d r0=0x%X r1=0x%X r2=0x%X r3=0x%X lr=0x%X nom=%q\n",
					i, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3], m.Registros.R[14],
					leerC(m.Registros.R[1]))
				roturasVistas++
			}
			if pc == 0x5CFC && dbgCall && i > 13368000 && roturasVistas < 400 {
				fmt.Printf("CALL paso=%d r0=0x%X r1=0x%X r2=0x%X r3=0x%X r5=0x%X\n",
					i, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3], m.Registros.R[5])
				roturasVistas++
			}
			if pc == 0x5CEC && dbgAcc && i > 21490000 && roturasVistas < 400 {
				r5 := m.Registros.R[5]
				r3 := m.Memoria.Leer32(r5)
				fmt.Printf("ACC paso=%d r5=0x%X r3=0x%X res=0x%X win=0x%X lr=0x%X\n",
					i, r5, r3, m.Memoria.Leer32(r3+0x1C0), m.Memoria.Leer32(r3+0x1B8), m.Registros.R[14])
				roturasVistas++
			}
			if pc == 0x3A86C && dbgTbl && i > 21400000 && roturasVistas < 5000 {
				r4 := m.Registros.R[4]
				tbl := m.Memoria.Leer32(r4 + 0x88)
				idx := m.Registros.R[5]
				entrada := m.Memoria.Leer32(tbl + idx*4)
				fmt.Printf("TBL paso=%d r4=0x%X n84=%d tbl=0x%X idx=%d entrada=0x%X busc=0x%X lr=0x%X\n",
					i, r4, m.Memoria.Leer32(r4+0x84), tbl, idx, entrada, m.Registros.R[1], m.Registros.R[14])
				roturasVistas++
			}
			if pc == 0x3A5B8 && dbgCmp && i > 13300000 && roturasVistas < 400 {
				leerCorto := func(dir uint32) string {
					var b []byte
					for k := uint32(0); k < 24; k++ {
						c := m.Memoria.Leer8(dir + k)
						if c == 0 || c < 32 || c > 126 {
							break
						}
						b = append(b, c)
					}
					return string(b)
				}
				fmt.Printf("CMP paso=%d r0=0x%X r1=0x%X r2=0x%X lr=0x%X s0=%q s1=%q\n",
					i, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[14],
					leerCorto(m.Registros.R[0]), leerCorto(m.Registros.R[1]))
				roturasVistas++
			}
			if pc == 0x36D5C && dbgDiv && roturasVistas < 400 {
				fmt.Printf("DIV paso=%d r1=0x%X r2=0x%X vf12=%08X vf14=%08X vf16=%08X\n",
					i, m.Registros.R[1], m.Registros.R[2], m.CPU.VF[12], m.CPU.VF[14], m.CPU.VF[16])
				roturasVistas++
			}
			if pc == 0x559B4 && dbgStep && roturasVistas < 400 {
				fmt.Printf("STEP paso=%d dt=0x%X max=0x%X it=%d lr=0x%X r4=0x%X\n",
					i, m.Registros.R[1], m.Registros.R[2], m.Registros.R[3], m.Registros.R[14], m.Registros.R[4])
				roturasVistas++
			}
			if i == 20000000 && dbgBody {
				rb := m.Memoria.Leer32(m.Memoria.Leer32(0xCB4460+0x110) + 0x28)
				fmt.Printf("BODY rb=0x%X rb10=", rb)
				for k := uint32(0); k < 0x40; k += 4 {
					fmt.Printf("%08X ", m.Memoria.Leer32(rb+k))
				}
				fmt.Printf(" vel=")
				for k := uint32(0x100); k < 0x140; k += 4 {
					fmt.Printf("%08X ", m.Memoria.Leer32(rb+k))
				}
				fmt.Printf("\n")
			}
			if i == 17352500 && dbgSrc {
				dir0 := uint32(0x16576B5)
				fmt.Printf("DUMPSRC dir=0x%X bytes=", dir0)
				for k := uint32(0); k < 0x170; k += 8 {
					fmt.Printf("%08X ", m.Memoria.Leer32(dir0+k))
				}
				fmt.Printf("\n")
			}
			pasoScan := 18085000
			if s := pasoScanTexto; s != "" {
				if n, err := strconv.Atoi(s); err == nil && n > 0 {
					pasoScan = n
				}
			}
			if i == pasoScan && dbgBadPtr {
				for dir := uint32(0x100000); dir+4 < m.Memoria.Tamano(); dir++ {
					if m.Memoria.Leer32(dir) == 0xBF23D70A {
						fmt.Printf("SCANBAD dir=0x%X paso=%d\n", dir, i)
					}
				}
			}
			if depurarBola && i == 10000000 && dbgFinish {
				for dir := uint32(0x100000); dir+16 < m.Memoria.Tamano(); dir++ {
					if m.Memoria.Leer32(dir) == 0x656A626F && m.Memoria.Leer32(dir+4) == 0x662F7463 &&
						m.Memoria.Leer32(dir+8) == 0x73696E69 {
						fmt.Printf("SCANFINISH dir=0x%X s=%q tf=0x%X\n", dir,
							string([]byte{m.Memoria.Leer8(dir), m.Memoria.Leer8(dir + 1),
								m.Memoria.Leer8(dir + 2), m.Memoria.Leer8(dir + 3),
								m.Memoria.Leer8(dir + 4), m.Memoria.Leer8(dir + 5),
								m.Memoria.Leer8(dir + 6), m.Memoria.Leer8(dir + 7),
								m.Memoria.Leer8(dir + 8), m.Memoria.Leer8(dir + 9),
								m.Memoria.Leer8(dir + 10), m.Memoria.Leer8(dir + 11)}),
							m.Memoria.Leer32(dir+0x10C))
					}
				}
			}
			if depurarBola && i == 10000000 && dbgName {
				for dir := uint32(0x100000); dir+16 < m.Memoria.Tamano(); dir++ {
					if m.Memoria.Leer32(dir) == 0x656A626F && m.Memoria.Leer32(dir+4) == 0x532F7463 {
						fmt.Printf("SCANNAME dir=0x%X s=%q\n", dir,
							string([]byte{m.Memoria.Leer8(dir), m.Memoria.Leer8(dir + 1),
								m.Memoria.Leer8(dir + 2), m.Memoria.Leer8(dir + 3),
								m.Memoria.Leer8(dir + 4), m.Memoria.Leer8(dir + 5),
								m.Memoria.Leer8(dir + 6), m.Memoria.Leer8(dir + 7),
								m.Memoria.Leer8(dir + 8), m.Memoria.Leer8(dir + 9),
								m.Memoria.Leer8(dir + 10), m.Memoria.Leer8(dir + 11),
								m.Memoria.Leer8(dir + 12), m.Memoria.Leer8(dir + 13),
								m.Memoria.Leer8(dir + 14), m.Memoria.Leer8(dir + 15)}))
					}
				}
			}
			if acelVecCada > 0 && i%acelVecCada == 0 {
				if vec, v, ok := vectorAcelApp(m); ok {
					linea := fmt.Sprintf("ACELVEC paso=%d vec=0x%X x=%v y=%v z=%v", i, vec, v[0], v[1], v[2])
					if _, loc, cuerpo, okBola := m.CuerpoBola(); okBola {
						linea += fmt.Sprintf(" bola=%v,%v,%v v=%v", math.Float32frombits(m.Memoria.Leer32(loc)),
							math.Float32frombits(m.Memoria.Leer32(loc+4)),
							math.Float32frombits(m.Memoria.Leer32(loc+8)),
							math.Float32frombits(m.Memoria.Leer32(cuerpo+0x130)))
					}
					fmt.Println(linea)
				}
			}
			if depurarBola && i%intervaloBola == 0 && m.Memoria.Tamano() > 0x110000 {
				win := m.Memoria.Leer32(0xBDBD0)
				wa := m.Memoria.Leer32(m.Memoria.Leer32(win+0x1B8) + 0x14)
				if wa != 0 {
					fmt.Printf("BALLW paso=%d wa=0x%X accel=%v,%v,%v\n", i, wa,
						math.Float32frombits(m.Memoria.Leer32(wa)),
						math.Float32frombits(m.Memoria.Leer32(wa+4)),
						math.Float32frombits(m.Memoria.Leer32(wa+8)))
				}
				pf := m.Memoria.Leer32(0xCB4460 + 0x110)
				if pf != 0 {
					rb := m.Memoria.Leer32(pf + 0x28)
					if rb != 0 {
						fmt.Printf("BALLV paso=%d phys=0x%X rb=0x%X flags=0x%X invm=%v g1=%v,%v,%v g2=%v,%v,%v vel=%v,%v,%v\n", i, pf, rb, m.Memoria.Leer32(rb+0xC8),
							math.Float32frombits(m.Memoria.Leer32(rb+0x150)),
							math.Float32frombits(m.Memoria.Leer32(rb+0x164)),
							math.Float32frombits(m.Memoria.Leer32(rb+0x168)),
							math.Float32frombits(m.Memoria.Leer32(rb+0x16C)),
							math.Float32frombits(m.Memoria.Leer32(rb+0x174)),
							math.Float32frombits(m.Memoria.Leer32(rb+0x178)),
							math.Float32frombits(m.Memoria.Leer32(rb+0x17C)),
							math.Float32frombits(m.Memoria.Leer32(rb+0x100)),
							math.Float32frombits(m.Memoria.Leer32(rb+0x104)),
							math.Float32frombits(m.Memoria.Leer32(rb+0x108)))
					}
				}
				bf := m.Memoria.Leer32(0xCB4460 + 0x10C)
				if bf != 0 {
					bl := m.Memoria.Leer32(bf)
					if bl != 0 {
						fmt.Printf("BALLF paso=%d tf=0x%X locdir=0x%X loc=%f,%f,%f\n", i, bf, bl,
							math.Float32frombits(m.Memoria.Leer32(bl)),
							math.Float32frombits(m.Memoria.Leer32(bl+4)),
							math.Float32frombits(m.Memoria.Leer32(bl+8)))
					}
				}
				// _the_ball (0xAFFD8): volcar la palabra y sus primeras
				// desreferencias para identificar la ruta real al transform.
				fmt.Printf("BALL3 paso=%d raw=0x%X p0=0x%X p1=0x%X p2=0x%X p3=0x%X\n", i,
					m.Memoria.Leer32(0xAFFD8), m.Memoria.Leer32(m.Memoria.Leer32(0xAFFD8)),
					m.Memoria.Leer32(m.Memoria.Leer32(0xAFFD8)+4),
					m.Memoria.Leer32(m.Memoria.Leer32(0xAFFD8)+8),
					m.Memoria.Leer32(m.Memoria.Leer32(0xAFFD8)+0x10C))
				bp := m.Memoria.Leer32(0xAFFD8)
				if bp != 0 {
					tr := m.Memoria.Leer32(bp + 0x10C)
					if tr != 0 {
						loc := m.Memoria.Leer32(tr)
						if loc != 0 {
							fmt.Printf("BALL2 paso=%d obj=0x%X loc=%f,%f,%f\n", i, bp,
								math.Float32frombits(m.Memoria.Leer32(loc)),
								math.Float32frombits(m.Memoria.Leer32(loc+4)),
								math.Float32frombits(m.Memoria.Leer32(loc+8)))
						}
					}
				}
				s := m.Memoria.Leer32(0xBDBD0)
				r := m.Memoria.Leer32(s + 0x1C0)
				n := m.Memoria.Leer32(r + 0x84)
				t := m.Memoria.Leer32(r + 0x88)
				for k := uint32(0); k < n && k < 64; k++ {
					o := m.Memoria.Leer32(t + k*4)
					if o == 0 {
						continue
					}
					if depurarBola && i%intervaloBola == 0 {
						for off := uint32(0); off < 0x100; off += 4 {
							if m.Memoria.Leer32(o+off) == 0xA184C {
								fmt.Printf("BALLID paso=%d obj=0x%X off=0x%X\n", i, o, off)
							}
						}
					}
					tr := m.Memoria.Leer32(o + 0x10C)
					if tr == 0 {
						continue
					}
					loc := m.Memoria.Leer32(tr)
					if loc == 0 {
						continue
					}
					nombre := func(dir uint32) string {
						var b []byte
						for k := uint32(0); k < 24; k++ {
							c := m.Memoria.Leer8(dir + k)
							if c == 0 || c < 32 || c > 126 {
								break
							}
							b = append(b, c)
						}
						return string(b)
					}
					fmt.Printf("BALL paso=%d obj=0x%X nom=%q loc=%f,%f,%f\n", i, o,
						nombre(m.Memoria.Leer32(o))+"/"+nombre(m.Memoria.Leer32(o+8)),
						math.Float32frombits(m.Memoria.Leer32(loc)),
						math.Float32frombits(m.Memoria.Leer32(loc+4)),
						math.Float32frombits(m.Memoria.Leer32(loc+8)))
				}
			}
			if pc == 0x47F8 {
				fmt.Printf("pila LDM sp=0x%X valores=", m.Registros.R[13])
				for k := uint32(0); k < 20; k += 4 {
					fmt.Printf("0x%08X ", m.Memoria.Leer32(m.Registros.R[13]+k))
				}
				fmt.Printf(" lr=0x%X\n", m.Registros.R[14])
			}
			if depurarLoop && anterior >= 0x3248 && anterior <= 0x3250 {
				fmt.Printf("tras svc sio2 pc=0x%X desde=0x%X lr=0x%X thumb=%v\n",
					pc, anterior, m.Registros.R[14], m.CPU.Thumb)
			}
			if depurarLoop && anterior >= 0x9F400 && anterior <= 0x9F410 {
				fmt.Printf("stub sio2 pc=0x%X desde=0x%X r12=0x%X lr=0x%X thumb=%v\n",
					pc, anterior, m.Registros.R[12], m.Registros.R[14], m.CPU.Thumb)
			}
			if depurarLoop && anterior == 0x9F016 {
				fmt.Printf("tras blx sio2 pc=0x%X lr=0x%X thumb=%v\n",
					pc, m.Registros.R[14], m.CPU.Thumb)
			}
			if depurarLoop && pc >= 0x9EFF0 && pc <= 0x9F040 {
				fmt.Printf("sio2init pc=0x%X thumb=%v r0=0x%X r1=0x%X r5=0x%X lr=0x%X [r1]=0x%X\n",
					pc, m.CPU.Thumb, m.Registros.R[0], m.Registros.R[1], m.Registros.R[5],
					m.Registros.R[14], m.Memoria.Leer32(m.Registros.R[1]))
			}
			if depurarLoop && pc == 0x7328 {
				p := m.Registros.R[4]
				q := m.Memoria.Leer32(p)
				fmt.Printf("draw chk r0=0x%X r3=0x%X r4=0x%X [r4]=0x%X [q+1B8]=0x%X [q+40]=0x%X\n",
					m.Registros.R[0], m.Registros.R[3], p, q,
					m.Memoria.Leer32(q+0x1B8), m.Memoria.Leer32(q+0x40))
			}
			if depurarLoop && pc >= 0x220000 && pc < 0x230000 && pcEnPila < 6 {
				fmt.Printf("PC en pila pc=0x%X desde=0x%X lr=0x%X sp=0x%X pasos=%d\n",
					pc, anterior, m.Registros.R[14], m.Registros.R[13], i)
				pcEnPila++
			}
			if depurarLoop && m.Registros.R[13] < 0x200000 && spBajo < 6 {
				fmt.Printf("SP bajo pc=0x%X desde=0x%X sp=0x%X pasos=%d\n",
					pc, anterior, m.Registros.R[13], i)
				spBajo++
			}
			if depurarLoop && m.Registros.R[13] > spInicial+0x100 && spDesbordes < 8 {
				fmt.Printf("SP crece pc=0x%X desde=0x%X sp=0x%X inicial=0x%X pasos=%d\n",
					pc, anterior, m.Registros.R[13], spInicial, i)
				spDesbordes++
			}
			if depurarLoop && pc == 0x9EBA0 {
				fmt.Printf("entrada cert desde=0x%X lr=0x%X r0=0x%X sp=0x%X\n",
					anterior, m.Registros.R[14], m.Registros.R[0], m.Registros.R[13])
			}
			if depurarLoop && pc >= 0x9EC20 && pc <= 0x9ECE0 {
				fmt.Printf("tramo pc=0x%X hw=0x%X cpsr=0x%X sp=0x%X lr=0x%X paso=%d\n",
					pc, m.Memoria.Leer16(pc), m.Registros.CPSR, m.Registros.R[13], m.Registros.R[14], i)
			}
			if depurarLoop && i > 781600 && i < 781730 && m.Registros.R[13] != spPrev {
				fmt.Printf("SPini paso=%d pc=0x%X desde=0x%X %#X -> %#X\n",
					i, pc, anterior, spPrev, m.Registros.R[13])
				spPrev = m.Registros.R[13]
			}
			if depurarLoop && i > 783000 && m.Registros.R[13] != spPrev {
				fmt.Printf("SP paso=%d pc=0x%X desde=0x%X %#X -> %#X\n",
					i, pc, anterior, spPrev, m.Registros.R[13])
				spPrev = m.Registros.R[13]
			}
			if depurarLoop && pc >= 0x9F0FC && pc <= 0x9F126 {
				fmt.Printf("acel pc=0x%X hw=0x%X r0=0x%X r1=0x%X r4=0x%X r5=0x%X r6=0x%X [r5]=0x%X\n",
					pc, m.Memoria.Leer16(pc), m.Registros.R[0], m.Registros.R[1],
					m.Registros.R[4], m.Registros.R[5], m.Registros.R[6], m.Memoria.Leer32(m.Registros.R[5]))
			}
			if depurarLoop && pc >= 0x9EB80 && pc <= 0x9ECE0 {
				fmt.Printf("certsp pc=0x%X hw=0x%X thumb=%v sp=0x%X r0=0x%X r1=0x%X r2=0x%X r3=0x%X r5=0x%X r6=0x%X lr=0x%X\n",
					pc, m.Memoria.Leer16(pc), m.CPU.Thumb, m.Registros.R[13], m.Registros.R[0],
					m.Registros.R[1], m.Registros.R[2], m.Registros.R[3], m.Registros.R[5],
					m.Registros.R[6], m.Registros.R[14])
			}
			if depurarLoop && pc >= 0x9EC10 && pc <= 0x9EC24 {
				fmt.Printf("cert pc=0x%X hw=0x%X thumb=%v r0=0x%X r1=0x%X r2=0x%X r3=0x%X lr=0x%X\n",
					pc, m.Memoria.Leer16(pc), m.CPU.Thumb, m.Registros.R[0], m.Registros.R[1],
					m.Registros.R[2], m.Registros.R[3], m.Registros.R[14])
			}
			if depurarLoop && pc >= 0x9F0B8 && pc <= 0x9F0D0 {
				fmt.Printf("ldm pc=0x%X hw=0x%X thumb=%v r4=0x%X r5=0x%X r6=0x%X r12=0x%X sp=0x%X lr=0x%X\n",
					pc, m.Memoria.Leer16(pc), m.CPU.Thumb, m.Registros.R[4], m.Registros.R[5],
					m.Registros.R[6], m.Registros.R[12], m.Registros.R[13], m.Registros.R[14])
			}
			if depurarLoop && pc >= 0x9EFF8 && pc <= 0x9F080 {
				fmt.Printf("sio2b pc=0x%X hw=0x%X thumb=%v cpsr=0x%X r3=0x%X r4=0x%X r9=0x%X lr=0x%X\n",
					pc, m.Memoria.Leer16(pc), m.CPU.Thumb, m.Registros.CPSR, m.Registros.R[3], m.Registros.R[4], m.Registros.R[9], m.Registros.R[14])
			}
			if depurarLoop && pc >= 0x9EFF8 && pc <= 0x9F010 {
				fmt.Printf("sio2 pc=0x%X r0=0x%X r1=0x%X r2=0x%X r3=0x%X r6=0x%X r7=0x%X sp=0x%X\n",
					pc, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3],
					m.Registros.R[6], m.Registros.R[7], m.Registros.R[13])
			}
			if depurarLoop && pc >= 0x7384 && pc <= 0x7440 {
				fmt.Printf("creaFB pc=0x%X r0=0x%X r1=0x%X r2=0x%X r3=0x%X lr=0x%X\n",
					pc, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3], m.Registros.R[14])
			}
			if depurarLoop && pc >= 0x7308 && pc <= 0x7370 {
				fmt.Printf("drawView pc=0x%X r0=0x%X r1=0x%X r3=0x%X r4=0x%X r5=0x%X lr=0x%X\n",
					pc, m.Registros.R[0], m.Registros.R[1], m.Registros.R[3],
					m.Registros.R[4], m.Registros.R[5], m.Registros.R[14])
			}
			if depurarLoop && pc >= 0x6C40 && pc <= 0x6D08 {
				var cadena strings.Builder
				for dir := m.Registros.R[1]; dir < m.Registros.R[1]+40; dir++ {
					b := m.Memoria.Leer8(dir)
					if b == 0 {
						break
					}
					cadena.WriteByte(b)
				}
				fmt.Printf("bucle pc=0x%X sel=%s r0=0x%X r1=0x%X r2=0x%X r4=0x%X cpsr=0x%X\n",
					pc, cadena.String(), m.Registros.R[0], m.Registros.R[1], m.Registros.R[2],
					m.Registros.R[4], m.Registros.CPSR)
			}
			if depurarLoop && pc > 0xAC000 && pc < m.Memoria.Tamano()-0x400 && primerosSaltos < 8 {
				fmt.Printf("primer salto pila pc=0x%X desde=0x%X op=0x%X lr=0x%X pasos=%d\n",
					pc, anterior, m.Memoria.Leer32(pc), m.Registros.R[14], i)
				primerosSaltos++
			}
		}
		if memCada > 0 && i%memCada == 0 &&
			(memDesde == 0 || (uint64(i) >= memDesde && uint64(i) <= memHasta)) {
			fmt.Printf("MEM paso=%d", i)
			for k := uint32(0); k < memLen; k += 4 {
				fmt.Printf(" %08X", m.Memoria.Leer32(memDir+k))
			}
			fmt.Println()
		}
		if spCada > 0 && i%spCada == 0 {
			fmt.Printf("SP paso=%d sp=0x%X\n", i, m.Registros.R[13])
		}
		if volcarPcs {
			clave := pc
			if m.CPU.Thumb {
				clave &^= 1
			}
			if _, visto := pcsVistos[clave]; !visto {
				pcsVistos[clave] = pasoPC{m.Memoria.Leer32(clave), m.CPU.Thumb}
			}
		}
		ultimos[nUltimos%capUltimos] = pasoInfo{pc, m.Registros.R[12], m.Registros.R[14], m.Registros.R[13]}
		nUltimos++
		if pc != anterior+4 {
			saltos[nSaltos%capSaltos] = anterior
			nSaltos++
		}
		anterior = pc
		traza[nTraza%capTraza] = pc
		nTraza++
		if err = m.Paso(); err != nil {
			if os.Getenv("IOS_FAULT") != "" {
				fmt.Printf("FAULT pc=0x%X", m.Registros.R[15])
				for k := 0; k < 13; k++ {
					fmt.Printf(" r%d=0x%X", k, m.Registros.R[k])
				}
				fmt.Printf(" sp=0x%X idx=0x%X\n", m.Registros.R[13],
					m.Memoria.Leer32(m.Registros.R[13]+0x28))
				for _, d := range []uint32{m.Registros.R[2], m.Registros.R[2] + 0x20} {
					b, donde := m.BloqueDe(d)
					fmt.Printf("  dir=0x%X %s bloque=0x%X tam=%d lr=0x%X\n",
						d, donde, b.Dir, b.Longitud, b.LR)
				}
			}
			if depurarLoop {
				dec := (&cpu.Decodificador{Thumb: m.CPU.Thumb}).Decodificar(m.Memoria.Leer32(pc))
				fmt.Printf("error paso pc=0x%X thumb=%v op=0x%X dec=%+v causa=%s regs=%v sp=0x%X lr=0x%X\n",
					pc, m.CPU.Thumb, m.Memoria.Leer32(pc), dec, err,
					m.Registros.R[:8], m.Registros.R[13], m.Registros.R[14])
			}
			break
		}
		if m.Terminada() {
			entregado := m.AtenderFlujoEventos()
			if depurarLoop {
				fmt.Printf("evento paso=%d entregado=%v activo=%v eventos=%d cuadros=%v pc=0x%X\n",
					i, entregado, m.EventoActivo, m.HLE.EventosBucle, m.HLE.Cuadros, m.Registros.R[15])
			}
			if entregado {
				continue
			}
			if m.Terminada() {
				break
			}
		}
	}
	{
		n := nUltimos
		if n > 30 {
			n = 30
		}
		ordenados := make([]pasoInfo, n)
		for j := 0; j < n; j++ {
			ordenados[j] = ultimos[(nUltimos-n+j)%capUltimos]
		}
		for i, p := range ordenados {
			fmt.Printf("ultimo[%02d] pc=0x%08X op=0x%08X r0=0x%08X r12=0x%08X lr=0x%08X\n",
				i, p.pc, m.Memoria.Leer32(p.pc), 0, p.r12, p.lr)
		}
	}
	{
		n := nSaltos
		if n > 5 {
			n = 5
		}
		base := nSaltos - n
		for j := 0; j < n; j++ {
			pc := saltos[(base+j)%capSaltos]
			op := m.Memoria.Leer32(pc)
			fmt.Printf("salto[%d]=0x%08X op=0x%08X %s\n", base+j, pc, op, cpu.Desensamblar(op, false))
		}
	}
	m.HLE.SincronizarTrama()
	if len(contarPCs) > 0 {
		for _, cp := range contarPCs {
			fmt.Printf("CONTEO pc=0x%X cada=%d", cp, contarCada)
			for v, n := range cuentasPC[cp] {
				if n > 0 {
					fmt.Printf(" v%d=%d", v, n)
				}
			}
			fmt.Println()
		}
	}
	snap := m.Instantanea()
	{
		n := nTraza
		if n > capTraza {
			n = capTraza
		}
		base := nTraza - n
		for j := 0; j < n; j++ {
			pc := traza[(base+j)%capTraza]
			op := m.Memoria.Leer32(pc)
			fmt.Printf("traza[-%d]=0x%08X op=0x%08X %s\n", n-j, pc, op, cpu.Desensamblar(op, false))
		}
	}
	simbolo := simboloCercano(img.Simbolos, uint32(m.Registros.R[15]))
	pc := m.Registros.R[15]
	opcode := uint32(0)
	if pc+4 <= m.Memoria.Tamano() {
		opcode = m.Memoria.Leer32(pc)
	}
	// El resumen debe decodificar en el modo real: con el decodificador ARM
	// fijo, una instrucción Thumb válida salía como "no soportada" (p. ej.
	// 0x65186 = add r7,sp,#0xc).
	dec := (&cpu.Decodificador{Thumb: m.CPU.Thumb}).Decodificar(opcode)
	opAnterior := uint32(0)
	if pc >= 4 {
		opAnterior = m.Memoria.Leer32(pc - 4)
	}
	causa := "otra"
	if opAnterior == 0xFEEDFACE || opAnterior == 0xCEFAEDFE || opcode == 0xFEEDFACE || opcode == 0xCEFAEDFE {
		causa = "salto-indirecto-a-cabecera-macho"
	} else if err != nil && err.Error() == "instrucción no implementada" {
		causa = "opcode-no-soportado"
	}
	fmt.Printf("opAnterior=0x%08X desc=%s causa=%s\n", opAnterior, cpu.Desensamblar(opAnterior, false), causa)
	for dir := uint32(0x4750); dir < 0x4770; dir += 4 {
		op := m.Memoria.Leer32(dir)
		simbolo := ""
		pcMas8 := dir + 8
		if (op&0x0F000000)>>24 == 0xE && op&0x0C000000 == 0 && ((op>>24)&0xF) == 0xE {
			// LDR r12, [pc, #off]: muestra el valor referenciado.
			off := int32(op & 0xFFF)
			if (op>>23)&1 == 0 {
				off = -off
			}
			dirRef := uint32(int32(pcMas8) + off)
			simbolo = fmt.Sprintf("->0x%X got=0x%X", dirRef, m.Memoria.Leer32(dirRef))
		}
		fmt.Printf("arranque[0x%X]=0x%08X %s %s\n", dir, op, cpu.Desensamblar(op, false), simbolo)
	}
	for dir, nombre := range img.Punteros {
		if strings.Contains(nombre, "UIApplicationMain") {
			fmt.Printf("UIApplicationMain GOT=0x%X stub=0x%X\n", dir, m.StubDirs[nombre])
		}
	}
	gotDir := uint32(0x475C) + m.Memoria.Leer32(0x4764)
	fmt.Printf("GOT arranque dir=0x%X simbolo=%s valor=0x%X stubExit=0x%X stubGL=0x%X\n",
		gotDir, img.Punteros[gotDir], m.Memoria.Leer32(gotDir), m.StubDirs["_exit"], m.StubDirs["_glNormalPointer"])
	if len(levelPathSeq) > 0 {
		enMeta := 0
		for _, d := range levelPathSeq {
			if d == 0x6D420 || d == 0x6D648 || d == 0x6D776 || d == 0x6D8F0 || d == 0x6DA66 || d == 0x6DD5E || d == 0x6DF28 || d == 0x6E09A {
				enMeta++
			}
		}
		fmt.Printf("LEVELPATH pasos=%d enMeta=%d\n", len(levelPathSeq), enMeta)
		desde := 0
		if len(levelPathSeq) > 80 {
			desde = len(levelPathSeq) - 80
		}
		for k := desde; k < len(levelPathSeq); k++ {
			fmt.Printf("LEVELPATH %d 0x%05X\n", k, levelPathSeq[k])
		}
	}
	if objPathActivo {
		// PCs recorridos por door1 (dibuja) que door3 (no dibuja) no recorre.
		door1, door3 := objPathSets[0x3F1DF0], objPathSets[0x3F20B0]
		var soloDoor1 []uint32
		for d := range door1 {
			if !door3[d] {
				soloDoor1 = append(soloDoor1, d)
			}
		}
		sort.Slice(soloDoor1, func(a, b int) bool { return soloDoor1[a] < soloDoor1[b] })
		fmt.Printf("OBJPATH door1=%d door3=%d soloDoor1=%d\n", len(door1), len(door3), len(soloDoor1))
		var ds []uint32
		for d := range objDistCeros {
			ds = append(ds, d)
		}
		sort.Slice(ds, func(a, b int) bool { return ds[a] < ds[b] })
		for _, d := range ds {
			c := objDistCeros[d]
			g := objFlag800[d]
			fmt.Printf("OBJDIST 0x%X distCero=%d distNoCero=%d flag800=%d sinFlag800=%d\n", d, c[0], c[1], g[0], g[1])
		}
		for k, d := range soloDoor1 {
			if k >= 60 {
				break
			}
			fmt.Printf("OBJPATH soloDoor1 0x%05X\n", d)
		}
	}
	if objetoActivo {
		nombres := make([]string, 0, len(objetosVistos))
		for n := range objetosVistos {
			nombres = append(nombres, n)
		}
		sort.Strings(nombres)
		fmt.Printf("OBJETOS distintos=%d\n", len(nombres))
		for _, n := range nombres {
			fmt.Printf("OBJETO %-40s llamadas=%d\n", n, objetosVistos[n])
		}
		dirsCampo := make([]uint32, 0, len(objetosCampos))
		for d := range objetosCampos {
			dirsCampo = append(dirsCampo, d)
		}
		sort.Slice(dirsCampo, func(a, b int) bool { return dirsCampo[a] < dirsCampo[b] })
		for _, d := range dirsCampo {
			c := objetosCampos[d]
			fmt.Printf("OBJCAMPO 0x%X dist=%v (0x%X) flags=0x%X\n", d,
				math.Float32frombits(c[0]), c[0], c[1])
		}
		dirs := make([]uint32, 0, len(m.HLE.TriangulosObjeto))
		for d := range m.HLE.TriangulosObjeto {
			dirs = append(dirs, d)
		}
		sort.Slice(dirs, func(a, b int) bool { return dirs[a] < dirs[b] })
		total := 0
		for _, d := range dirs {
			total += m.HLE.TriangulosObjeto[d]
			fmt.Printf("OBJTRI 0x%X triangulos=%d\n", d, m.HLE.TriangulosObjeto[d])
		}
		fmt.Printf("OBJTRI total=%d\n", total)
	}
	if verColores {
		conteo := map[[4]byte]int{}
		datos := m.HLE.Framebuffer
		if m.HLE.Pixeles == 0 && len(m.HLE.UltimoFramebuffer) == len(datos) {
			datos = m.HLE.UltimoFramebuffer
		}
		// El buffer sólo crece con glViewport: recortarlo al viewport activo
		// evita contar píxeles rancios de un tamaño anterior.
		if n := m.HLE.Ancho * m.HLE.Alto * 4; n > 0 && n <= len(datos) {
			datos = datos[:n]
		}
		for i := 0; i+3 < len(datos); i += 4 {
			conteo[[4]byte{datos[i], datos[i+1], datos[i+2], datos[i+3]}]++
		}
		tmp := []struct {
			c [4]byte
			n int
		}{}
		for c, n := range conteo {
			tmp = append(tmp, struct {
				c [4]byte
				n int
			}{c, n})
		}
		for i := 0; i < len(tmp); i++ {
			for j := i + 1; j < len(tmp); j++ {
				if tmp[j].n > tmp[i].n {
					tmp[i], tmp[j] = tmp[j], tmp[i]
				}
			}
		}
		for k := 0; k < 8 && k < len(tmp); k++ {
			fmt.Printf("FBCOLOR %v %d\n", tmp[k].c, tmp[k].n)
		}
		// Resumen compacto como referencia auto-obtenida del render, sin
		// depender de un valor canónico: proporción del color dominante y
		// densidad de bordes (pares horizontales que cambian de color).
		total, bordes, pares := 0, 0, 0
		for _, n := range tmp {
			total += n.n
		}
		for y := 0; y < int(m.HLE.Alto); y++ {
			base := y * int(m.HLE.Ancho) * 4
			for x := 0; x+1 < int(m.HLE.Ancho); x++ {
				a := base + x*4
				pares++
				if datos[a] != datos[a+4] || datos[a+1] != datos[a+5] || datos[a+2] != datos[a+6] || datos[a+3] != datos[a+7] {
					bordes++
				}
			}
		}
		top := 0.0
		if total > 0 && len(tmp) > 0 {
			top = 100.0 * float64(tmp[0].n) / float64(total)
		}
		densidad := 0.0
		if pares > 0 {
			densidad = float64(bordes) / float64(pares)
		}
		fmt.Printf("FBRESUMEN total=%d distintos=%d top=%.1f%% bordes=%.3f\n",
			total, len(tmp), top, densidad)
		// Primeros triángulos en coordenadas de pantalla y estadística de área:
		// distingue geometría fuera de pantalla de geometría colapsada.
		n := len(m.HLE.TriangulosFrame) / 7
		for k := 0; k < 5 && k < n; k++ {
			v := m.HLE.TriangulosFrame[k*7 : k*7+6]
			fmt.Printf("FBTRI %d %v %v | %v %v | %v %v\n", k, v[0], v[1], v[2], v[3], v[4], v[5])
		}
		areaTotal, areaMax := 0.0, 0.0
		dentro := 0
		anchoV, altoV := float64(m.HLE.Ancho), float64(m.HLE.Alto)
		for k := 0; k < n; k++ {
			v := m.HLE.TriangulosFrame[k*7 : k*7+6]
			minX, maxX := math.Min(float64(v[0]), math.Min(float64(v[2]), float64(v[4]))), math.Max(float64(v[0]), math.Max(float64(v[2]), float64(v[4])))
			minY, maxY := math.Min(float64(v[1]), math.Min(float64(v[3]), float64(v[5]))), math.Max(float64(v[1]), math.Max(float64(v[3]), float64(v[5])))
			a := (maxX - minX) * (maxY - minY)
			areaTotal += a
			if a > areaMax {
				areaMax = a
			}
			if minX >= 0 && minY >= 0 && maxX < anchoV && maxY < altoV {
				dentro++
			}
		}
		fmt.Printf("FBTRIAREA n=%d dentro=%d areaTotal=%.1f areaMax=%.1f media=%.2f\n",
			n, dentro, areaTotal, areaMax, areaTotal/math.Max(1, float64(n)))
	}
	if rutaPNG != "" {
		if err := guardarPNG(m, rutaPNG); err == nil {
			fmt.Printf("PNG %s %dx%d\n", rutaPNG, m.HLE.Ancho, m.HLE.Alto)
		}
	}
	bytesRecursos := 0
	for _, contenido := range m.Recursos {
		bytesRecursos += len(contenido)
	}
	fmt.Printf("recursos=%d bytes=%d\n", len(m.Recursos), bytesRecursos)
	fmt.Printf("framebuffer pixeles=%d trama=0x%X\n", snap.Pixeles, snap.TramaHash)
	fmt.Printf("temporizador=%s intervalo=0x%X repeticion=%v\n",
		m.HLE.Temporizador, m.HLE.Intervalo, m.HLE.Repeticion)
	fmt.Printf("UIKit delegate=%s ciclo=%v eventos=%d vista=%s cuadros=%d NSLog=%v\n",
		m.HLE.Delegate, m.HLE.Ciclo, m.HLE.EventosBucle, m.HLE.Vista, m.HLE.Cuadros, m.Mensajes)
	fmt.Printf("HLE llamadas=%v GL=%v selectores=%v objetos=%d UI=%v\n",
		m.HLE.Llamadas, m.HLE.GLPunteros, m.HLE.Selectores, len(m.HLE.Objetos), m.HLE.UIActiva)
	if os.Getenv("IOS_DEBUG_ACEL") != "" {
		for clase, metodos := range m.Imagen.ObjCMetodos {
			if imp, ok := metodos["accelerometer:didAccelerate:"]; ok {
				fmt.Printf("ACELCLASE %s -> IMP 0x%X\n", clase, imp)
			}
		}
		fmt.Printf("ACELLEGADO objeto=0x%X claseObjeto=%q delegate=%q\n",
			m.HLE.DelegadoAcel, m.HLE.ClaseAcel, m.HLE.Delegate)
	}
	if win := m.Memoria.Leer32(0xBDBD0); win != 0 {
		if wa := m.Memoria.Leer32(m.Memoria.Leer32(win+0x1B8) + 0x14); wa != 0 {
			fmt.Printf("ACELSUAVE x=%v y=%v z=%v\n",
				math.Float32frombits(m.Memoria.Leer32(wa)),
				math.Float32frombits(m.Memoria.Leer32(wa+4)),
				math.Float32frombits(m.Memoria.Leer32(wa+8)))
		}
	}
	fmt.Printf("FONT build=%d print=%d\n", fontbuild, fontprint)
	fmt.Printf("TEX2D %v\n", m.HLE.Texturas2D)
	fmt.Printf("HUD widgets=%d render_point=%d fontprint=%d cargando=%d progreso=%d init=%d dibujos2D=%d\n",
		widgets, puntos, fontprint, cargando, progreso, inicializaciones, m.HLE.Dibujos2D)
	fmt.Printf("CICLO %v eventosBucle=%d\n", m.HLE.Ciclo, m.HLE.EventosBucle)
	if volcarPcs {
		claves := make([]uint32, 0, len(pcsVistos))
		for pc := range pcsVistos {
			claves = append(claves, pc)
		}
		sort.Slice(claves, func(a, b int) bool { return claves[a] < claves[b] })
		for _, pc := range claves {
			p := pcsVistos[pc]
			thumb := 0
			if p.thumb {
				thumb = 1
			}
			fmt.Printf("PC 0x%X 0x%08X %d\n", pc, p.palabra, thumb)
		}
		// Cobertura del subconjunto recompilable de D5 sobre el código que de
		// verdad se ejecuta (PC distintos): si ni el código caliente cae en el
		// subconjunto, ampliar el recompilador es un proyecto, no un ajuste.
		recompilables := 0
		for _, pc := range claves {
			p := pcsVistos[pc]
			dec := cpu.Decodificador{Thumb: p.thumb}
			if recompilableA32(dec.Decodificar(p.palabra)) {
				recompilables++
			}
		}
		fmt.Printf("COBERTURA pcs=%d recompilables=%d\n", len(claves), recompilables)
	}
	if muestreoPC > 0 {
		pct := 0.0
		if muestrasRecompTotal > 0 {
			pct = 100 * float64(muestrasRecompSi) / float64(muestrasRecompTotal)
		}
		suma, maximo, largos := 0, 0, 0
		for _, n := range muestrasRacha {
			suma += n
			if n > maximo {
				maximo = n
			}
			if n >= 8 {
				largos++
			}
		}
		media := 0.0
		if len(muestrasRacha) > 0 {
			media = float64(suma) / float64(len(muestrasRacha))
		}
		fmt.Printf("MUESTREO cada=%d total=%d recompilables=%d pct=%.1f thumbPct=%.1f rachaMedia=%.2f rachaMax=%d rachas8=%d\n",
			muestreoPC, muestrasRecompTotal, muestrasRecompSi, pct,
			100*float64(muestrasThumb)/float64(muestrasRecompTotal), media, maximo, largos)
	}
	if os.Getenv("IOS_PARES_OPS") != "" {
		for _, linea := range cpu.VolcarParesOps(30) {
			fmt.Printf("PAR %s\n", linea)
		}
	}
	fmt.Printf("ACELHANDLER eventoActivo=%v imp=0x%X temporizador=%q eventosAcel=%d eventosBucle=%d torquesGyro=%d\n",
		m.EventoActivo,
		m.HLE.Metodos[m.HLE.Delegate]["accelerometer:didAccelerate:"], m.HLE.Temporizador,
		m.HLE.EventosAcel, m.HLE.EventosBucle, m.HLE.TorquesGyro)
	fmt.Printf("ACELMETODOS %v\n", m.HLE.Metodos["UIAcceleration"])
	{
		sio := m.Memoria.Leer32(0x8FE8C)
		nivel := uint32(0)
		if sio != 0 {
			nivel = m.Memoria.Leer32(sio + 0x1C0)
		}
		n, lista := uint32(0), uint32(0)
		if nivel != 0 {
			n, lista = m.Memoria.Leer32(nivel+0x84), m.Memoria.Leer32(nivel+0x88)
		}
		fmt.Printf("LISTA sio2=0x%X nivel=0x%X n=%d lista=0x%X theball=0x%X in_calibrate=%d pausa=%d progreso=%d\n",
			sio, nivel, n, lista, m.Memoria.Leer32(0x8FF08),
			m.Memoria.Leer32(0x8FEE8), m.Memoria.Leer32(0x8FE94), m.Memoria.Leer32(0x8FE9C))
		if os.Getenv("IOS_DUMP_BODY") != "" {
			if _, loc, cuerpo, ok := m.CuerpoBola(); ok {
				f := func(d uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(d)) }
				fmt.Printf("CUERPO cuerpo=0x%X loc=%v,%v,%v rb=%v,%v,%v vel=%v,%v,%v ang=%v,%v,%v\n", cuerpo,
					f(loc), f(loc+4), f(loc+8),
					f(cuerpo+0x34), f(cuerpo+0x38), f(cuerpo+0x3C),
					f(cuerpo+0x130), f(cuerpo+0x134), f(cuerpo+0x138),
					f(cuerpo+0x13C), f(cuerpo+0x140), f(cuerpo+0x144))
				fmt.Printf("CUERPO campos")
				for k := uint32(0x100); k <= 0x148; k += 4 {
					fmt.Printf(" +0x%X=%08X", k, m.Memoria.Leer32(cuerpo+k))
				}
				fmt.Println()
			} else {
				fmt.Printf("CUERPO no localizado\n")
			}
		}
		if os.Getenv("IOS_DUMP_OBJLIST") != "" && lista != 0 {
			volcarObjetos(m, n, lista)
		}
	}
	fmt.Printf("PANTALLA frame=%dx%d viewport=%dx%d\n",
		m.HLE.FrameAncho, m.HLE.FrameAlto, m.HLE.Ancho, m.HLE.Alto)
	if esIPadEnResumen(m) {
		fmt.Printf("NIVEL currentlevel=0x%X level_loaded=%d nextlevel=%d\n",
			m.Memoria.Leer32(0x8FF00), m.Memoria.Leer32(0x8FEC0), m.Memoria.Leer32(0x8FF04))
	}
	fmt.Printf("PARTIDA aff4c=%d aff70=%d affe0=%d tiempo=%d\n",
		m.Memoria.Leer32(0xAFF4C), m.Memoria.Leer32(0xAFF70), m.Memoria.Leer32(0xAFFE0), m.Memoria.Leer32(0xAFFBC))
	fPad := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
	fmt.Printf("PAD uso=%d x=%v y=%v vela=%v turn=%v touchWidget=0x%X\n",
		m.Memoria.Leer32(0x8FF10), fPad(0x90184), fPad(0x90188),
		fPad(0x9018C), fPad(0x90190), m.Memoria.Leer32(0x901A4))
	fmt.Printf("WIDGETS7")
	for k := uint32(0); k < 7; k++ {
		w := m.Memoria.Leer32(0xBDBDC + k*4)
		if w == 0 {
			fmt.Printf(" %d=0", k)
			continue
		}
		fmt.Printf(" %d=0x%X(+20=%08X +24=%08X +28=%08X +2C=%08X +30=%08X +40=%08X +70=%08X +74=%08X)",
			k, w,
			m.Memoria.Leer32(w+0x20), m.Memoria.Leer32(w+0x24), m.Memoria.Leer32(w+0x28),
			m.Memoria.Leer32(w+0x2C), m.Memoria.Leer32(w+0x30), m.Memoria.Leer32(w+0x40),
			m.Memoria.Leer32(w+0x70), m.Memoria.Leer32(w+0x74))
	}
	fmt.Println()
	fmt.Printf("ACEL eventoscb=%d bucle=%d temporizador=%q\n", m.HLE.EventosAcel, m.HLE.EventosBucle, m.HLE.Temporizador)
	fmt.Printf("JPEG nativo=%d fallo=%d\n", m.GanchosJpeg, m.GanchosFallo)
	if s := os.Getenv("IOS_SVC_NOMBRE"); s != "" {
		// Diagnóstico: número SVC -> símbolo HLE que lo atiende, útil para
		// identificar llamadas importadas que aparecen en una traza.
		for _, trozo := range strings.Split(s, ",") {
			var n uint64
			if _, err := fmt.Sscanf(strings.TrimSpace(trozo), "%d", &n); err == nil {
				fmt.Printf("SVC %d = %q trampolina=%q mensaje=%q\n", n,
					m.Trampolinas[uint32(n)], m.Trampolinas[uint32(n)], m.MensajesSVC[uint32(n)])
			}
		}
	}
	if acelVecCada > 0 {
		if vec, v, ok := vectorAcelApp(m); ok {
			fmt.Printf("ACELVECFIN vec=0x%X x=%v y=%v z=%v\n", vec, v[0], v[1], v[2])
		} else {
			fmt.Println("ACELVECFIN sin vector (sio2 no inicializado)")
		}
	}
	if os.Getenv("IOS_DUMP_CONTROL") != "" {
		// Estado del lazo de control de la bola por símbolos: entrada suavizada
		// del acelerómetro y valores regulados que consume la física.
		fmt.Printf("CONTROL")
		for _, nombre := range []string{
			"_vel_offset", "_calibmode", "_throttle", "_speed", "_ballx", "_bally",
			"_use_thumb_pad", "_thumb_pad_x", "_thumb_pad_y",
			"_thumb_pad_vel_accel", "_thumb_pad_turn_accel", "_in_reverse",
			"_orientation", "_target_fps", "_frame_rate_multiplier",
			"_level_time", "_time_at_level_load", "_time_at_ball_to_start",
			"_get_last_timer", "_paused", "_par", "_best", "_final_time",
			"_ZZ14update_physicsvE19regulated_vel_accel",
			"_ZZ14update_physicsvE20regulated_turn_accel",
			"_ZZ14update_physicsvE9old_x_dir",
			"_ZZ14update_physicsvE9old_y_dir",
			"_ZZ14update_physicsvE16count_to_reverse",
		} {
			if dir, ok := m.Simbolo(nombre); ok {
				palabra := m.Memoria.Leer32(dir)
				fmt.Printf(" %s=%v(0x%08X)", nombre, math.Float32frombits(palabra), palabra)
			}
		}
		fmt.Println()
	}
	if _, loc, cuerpo, okBola := m.CuerpoBola(); okBola {
		fmt.Printf("BOLA x=%v y=%v z=%v v=%v\n",
			math.Float32frombits(m.Memoria.Leer32(loc)),
			math.Float32frombits(m.Memoria.Leer32(loc+4)),
			math.Float32frombits(m.Memoria.Leer32(loc+8)),
			math.Float32frombits(m.Memoria.Leer32(cuerpo+0x130)))
	}
	if verAlerta {
		if a := m.HLE.Alerta; a != nil {
			fmt.Printf("ALERTA obj=0x%X delegado=0x%X visible=%v botones=%d tag=%d titulo=%q mensaje=%q\n",
				a.Objeto, a.Delegado, a.Visible, len(a.Titulos), m.HLE.Tags[a.Objeto],
				m.TextoHLE(a.Titulo), m.TextoHLE(a.Mensaje))
			for k, t := range a.Titulos {
				fmt.Printf("ALERTA boton[%d]=%q\n", k, m.TextoHLE(t))
			}
		}
	}
	if manifoldActivo && len(cuerposMan) > 0 {
		volcarMan(m, contactosBola, "BOLAMAN")
		volcarMan(m, cuerposMan, "MANBODY")
	}
	fmt.Printf("CUADRO llamadas=%d triangulos=%d saltados=%d maxVertices=%d maxElementos=%d\n", m.HLE.CuadroLlamadas, m.HLE.CuadroTriangulos, m.HLE.CuadroSaltados, m.HLE.MaximoVertices, m.HLE.MaximoElementos)
	if scanValorOn {
		// Cada coincidencia se imprime con cuatro palabras de contexto a cada
		// lado: el campo que contiene el valor queda identificable por vecinos.
		encontrados, limite := uint32(0), uint32(64)
		tam := m.Memoria.Tamano()
		for dir := uint32(0); dir+4 <= tam; dir += 4 {
			if m.Memoria.Leer32(dir) != scanValor {
				continue
			}
			encontrados++
			if encontrados > limite {
				continue
			}
			fmt.Printf("SCANVALOR dir=0x%X", dir)
			for k := int32(-4); k < 4; k++ {
				d := int64(dir) + int64(k)*4
				if d >= 0 && d+4 <= int64(tam) {
					fmt.Printf(" %+d:%08X", k, m.Memoria.Leer32(uint32(d)))
				}
			}
			fmt.Println()
		}
		fmt.Printf("SCANVALOR total=%d\n", encontrados)
	}
	if m.HLE.Texturas != nil {
		fmt.Printf("TEXTURAS n=%d activa=0x%X usa=%v uvptr=0x%X uvtam=%d uvstride=%d\n",
			len(m.HLE.Texturas), m.HLE.TexturaActiva, m.HLE.UsaTextura,
			m.HLE.TexCoordPtr, m.HLE.TexCoordSize, m.HLE.TexCoordStride)
		fmt.Printf("TEXTURIZADOS=%d planos=%d zRechazados=%d\n", m.HLE.Texturizados, m.HLE.PlanosDibujados, m.HLE.FragmentosZRechazados)
		for id, datos := range m.HLE.Texturas {
			fmt.Printf("  textura 0x%X %dx%d bytes=%d\n", id,
				m.HLE.TexturaAncho[id], m.HLE.TexturaAlto[id], len(datos))
		}
	}
	fmt.Printf("pasos=%d pc=0x%08X opcode=0x%08X desc=%s valida=%v motivo=%s modo64=%v simbolo=%s estado=%s error=%v terminada=%v svcs=%d enlazadas=%d\n",
		snap.Pasos, pc, opcode, cpu.Desensamblar(opcode, m.CPU.Thumb), dec.Valida, dec.Motivo, snap.Modo, simbolo, snap.Estado, snap.Error, snap.Terminada,
		m.SVCTotal, len(snap.Ligadas))
	if rotos := m.CanariosRotos(); len(rotos) > 0 {
		for _, b := range rotos {
			fmt.Printf("CANARIO dir=0x%X tam=%d lr=0x%X sym=%s\n",
				b.Dir, b.Longitud, b.LR, simboloCercano(m.Imagen.Simbolos, b.LR))
		}
	} else if os.Getenv("IOS_HEAP_CANARIO") != "" {
		fmt.Println("CANARIO ninguno roto")
	}
	eventos := snap.Eventos
	desde := len(eventos) - 8
	if desde < 0 {
		desde = 0
	}
	for i := desde; i < len(eventos); i++ {
		fmt.Printf("evento [%s] %s\n", eventos[i].Categoria, eventos[i].Mensaje)
	}
	if err != nil {
		fmt.Println("resultado=detenido")
		return
	}
	fmt.Println("resultado=en-ejecucion")
}

// esIPadEnResumen detecta la build iPad por una firma de código ya usada en
// CuerpoBola, para no leer globals de la v1.3 en la build equivocada.
func esIPadEnResumen(m *maquina.Maquina) bool {
	return m.Memoria.Tamano() > 0x90000+4 &&
		m.Memoria.Leer32(0x81B44) == 0x819A0 && m.Memoria.Leer32(0x82094) == 0x24
}

func simboloCercano(simbolos map[string]uint32, pc uint32) string {
	type par struct {
		nombre string
		dir    uint32
	}
	lista := make([]par, 0, len(simbolos))
	for nombre, dir := range simbolos {
		lista = append(lista, par{nombre, dir})
	}
	sort.Slice(lista, func(i, j int) bool { return lista[i].dir < lista[j].dir })
	mejor := "?"
	for _, candidato := range lista {
		if candidato.dir > pc {
			break
		}
		mejor = candidato.nombre
	}
	return mejor
}

func leerTextoPRUEBA(leer func(uint32) byte, dir uint32) string {
	var b []byte
	for k := uint32(0); k < 48; k++ {
		c := leer(dir + k)
		if c == 0 {
			break
		}
		b = append(b, c)
	}
	return string(b)
}

// unidadBox2 ejecuta dBoxBox2 (0x101F8 del IPA iPad) con entradas conocidas en
// un contexto aislado: pila propia, buffers propios y un objeto Result cuyo
// addContactPoint es un stub `bx lr`. Sirve para separar «dBoxBox2 mal
// ejecutado» de «estado de entrada distinto», sin la app alrededor.
func unidadBox2(m *maquina.Maquina) {
	entrada := uint32(0x101F8)
	mem := m.Memoria
	base := mem.Tamano() - 0x8000
	p1 := base
	R1 := p1 + 0x40
	side1 := R1 + 0x40
	p2 := side1 + 0x40
	R2 := p2 + 0x40
	side2 := R2 + 0x40
	normal := side2 + 0x40
	depth := normal + 0x40
	code := depth + 0x10
	contact := code + 0x10
	output := contact + 0x200
	vtable := output + 0x40
	stub := vtable + 0x40
	// La pila va lejos de los buffers: el marco de dBoxBox2 ocupa >0x300 bytes
	// y solaparlo con el buffer de contactos invalidaba las medidas.
	pila := base + 0x4000

	nuevaVec := func(dir uint32, v ...float32) {
		for k, x := range v {
			mem.Escribir32(dir+uint32(k)*4, math.Float32bits(x))
		}
	}
	// Una btMatrix3x3 son tres btVector3 de 4 palabras (fila + relleno).
	nuevaMatriz := func(dir uint32, v ...float32) {
		for fila := 0; fila < 3; fila++ {
			for col := 0; col < 3; col++ {
				mem.Escribir32(dir+uint32(fila)*0x10+uint32(col)*4, math.Float32bits(v[fila*3+col]))
			}
		}
	}
	nuevaVec(p1, 0, 0, 0)
	nuevaMatriz(R1, 1, 0, 0, 0, 1, 0, 0, 0, 1)
	nuevaVec(side1, 10, 10, 10)
	nuevaVec(p2, 0, 0, 12)
	nuevaMatriz(R2, 1, 0, 0, 0, 1, 0, 0, 0, 1)
	nuevaVec(side2, 2.148, 2.148, 2.148)
	if s := os.Getenv("IOS_BOX2_UNIT"); s != "" && s != "1" {
		// "p1x,p1y,p1z|R1(9)|s1(3)|p2(3)|R2(9)|s2(3)" en hexadecimal de bits,
		// separados por coma y campos por barra, para casos de control.
		// "1" a secas ejecuta el caso por defecto.
		var vals []uint32
		for _, campo := range strings.Split(s, "|") {
			for _, trozo := range strings.Split(campo, ",") {
				if trozo == "" {
					continue
				}
				v, err := strconv.ParseUint(strings.TrimPrefix(trozo, "0x"), 16, 32)
				if err != nil {
					fmt.Fprintf(os.Stderr, "IOS_BOX2_UNIT: %q: %v\n", trozo, err)
					os.Exit(2)
				}
				vals = append(vals, uint32(v))
			}
		}
		destinos := []uint32{p1, p1 + 4, p1 + 8}
		for fila := uint32(0); fila < 3; fila++ {
			for col := uint32(0); col < 3; col++ {
				destinos = append(destinos, R1+fila*0x10+col*4)
			}
		}
		destinos = append(destinos, side1, side1+4, side1+8, p2, p2+4, p2+8)
		for fila := uint32(0); fila < 3; fila++ {
			for col := uint32(0); col < 3; col++ {
				destinos = append(destinos, R2+fila*0x10+col*4)
			}
		}
		destinos = append(destinos, side2, side2+4, side2+8)
		if len(vals) != len(destinos) {
			fmt.Fprintf(os.Stderr, "IOS_BOX2_UNIT: %d valores, esperados %d\n", len(vals), len(destinos))
			os.Exit(2)
		}
		for k, dir := range destinos {
			mem.Escribir32(dir, vals[k])
		}
	}
	if v := os.Getenv("IOS_BOX2_UNIT_VF"); v != "" {
		// Relleno del banco VFP antes de la llamada: prueba si dBoxBox2 lee
		// registros sin escribirlos (el resultado dependería del residuo).
		if n, err := strconv.ParseUint(strings.TrimPrefix(v, "0x"), 16, 32); err == nil {
			for k := range m.CPU.VF {
				m.CPU.VF[k] = uint32(n)
			}
			fmt.Printf("BOX2UNIT VF relleno con 0x%X\n", n)
		}
	}
	// Stub de addContactPoint: guarda r1 (normal), r2 (punto) y r3
	// (profundidad) en un buffer y vuelve. r12 es ip, que el llamador no
	// espera conservar.
	// dirReg va en una zona exclusiva, entre los buffers y la pila: ningún
	// argumento ni hueco del marco apunta ahí.
	dirReg := base + 0x2000
	// Ojo: STR (T1) sólo admite base r0..r7; con r12 los registros se
	// guardaban en [r6] y el registro parecía desplazado. Se usa r0
	// (caller-saved) como base.
	mem.Escribir16(stub+0x0, 0x4802) // ldr r0,[pc,#8]
	mem.Escribir16(stub+0x2, 0x6001) // str r1,[r0]
	mem.Escribir16(stub+0x4, 0x6042) // str r2,[r0,#4]  (imm5=1 -> 4)
	mem.Escribir16(stub+0x6, 0x6083) // str r3,[r0,#8]  (imm5=2 -> 8)
	mem.Escribir16(stub+0x8, 0x4770) // bx lr
	mem.Escribir16(stub+0xA, 0xBF00) // nop
	mem.Escribir32(stub+0xC, dirReg)
	// |1: el puntero del vtable debe marcar Thumb; con bit 0 a 0 el BLX
	// cambia a ARM y el stub se ejecuta como A32.
	mem.Escribir32(vtable+0xC, stub|1)
	mem.Escribir32(output, vtable)
	// Marcador de retorno de dBoxBox2 (b .), distinto del stub.
	fin := stub + 0x20
	mem.Escribir16(fin, 0xE7FE)
	fmt.Printf("BOX2UNIT stub=0x%X hw=", stub)
	for k := uint32(0); k < 8; k++ {
		fmt.Printf("%04X ", mem.Leer16(stub+k*2))
	}
	fmt.Println()

	// Argumentos de pila: R2, side2, normal, depth, code, maxc, contact, skip, output.
	args := []uint32{R2, side2, normal, depth, code, 4, contact, 0, output}
	for k, v := range args {
		mem.Escribir32(pila+uint32(k)*4, v)
	}
	m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3] = p1, R1, side1, p2
	m.Registros.R[13] = pila
	m.Registros.R[14] = fin
	m.Registros.R[15] = entrada
	m.CPU.Thumb = true

	// Hook de escritura sobre el vector de entrada del bucle de puntos
	// (sp+0x208..0x214): localiza qué instrucción siembra -p[1] y -(A2+sep).
	marco := pila - 0x30C
	hooked208 := 0
	mem.AlEscribir = func(dir, ancho uint32) {
		if dir >= marco+0x200 && dir < marco+0x220 && hooked208 < 200 {
			hooked208++
			fmt.Printf("BOX2UNIT esc208 pc=0x%X off=0x%X ancho=%d valor=0x%08X f=%v\n",
				m.Registros.R[15], dir-marco, ancho, mem.Leer32(dir), math.Float32frombits(mem.Leer32(dir)))
		}
	}
	addcpVisto := false
	tramoVisto := 0
	var ultimosPC [40]uint32
	nPC := 0
	for paso := 0; paso < 2000000; paso++ {
		ultimosPC[nPC%len(ultimosPC)] = m.Registros.R[15]
		nPC++
		if pc := m.Registros.R[15]; pc >= 0x11180 && pc <= 0x111D0 && tramoVisto < 120 {
			tramoVisto++
			fmt.Printf("BOX2UNIT bucle pc=0x%X r0=0x%X r1=0x%X r4=0x%X r5=0x%X lr=0x%X s10=%v s12=%v s14=%v\n",
				pc, m.Registros.R[0], m.Registros.R[1], m.Registros.R[4], m.Registros.R[5],
				m.Registros.R[14],
				math.Float32frombits(m.CPU.VF[10]), math.Float32frombits(m.CPU.VF[12]),
				math.Float32frombits(m.CPU.VF[14]))
		}
		if pc := m.Registros.R[15]; pc == 0x111CA && tramoVisto < 120 {
			tramoVisto++
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			r0, r1, r4, r5, lr := m.Registros.R[0], m.Registros.R[1], m.Registros.R[4], m.Registros.R[5], m.Registros.R[14]
			b := f(r4 + r0)
			a := f(r5 + r0)
			c := f(lr)
			d := f(r1 - 0x10)
			res := math.Float32frombits(m.CPU.VF[12])
			var despejada float32 = 0
			if c != 0 {
				despejada = ((b - a) - res) / c
			}
			fmt.Printf("BOX2UNIT comp k=0x%X r4=0x%X r5=0x%X lr=0x%X dirD=0x%X b=%v a=%v c=%v d=%v res=%v D_despejada=%v\n",
				r0, r4, r5, lr, r1-0x10, b, a, c, d, res, despejada)
		}
		if pc := m.Registros.R[15]; pc == 0x114AC && tramoVisto < 120 {
			tramoVisto++
			ip := m.Registros.R[12]
			f := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
			sp := m.Registros.R[13]
			fmt.Printf("BOX2UNIT punto ip=0x%X v=%v,%v,%v\n", ip,
				f(sp+0x204+ip), f(sp+0x208+ip), f(sp+0x20C+ip))
		}
		if pc := m.Registros.R[15]; pc == 0x115A2 && tramoVisto < 120 {
			tramoVisto++
			fmt.Printf("BOX2UNIT preBLX sp=0x%X r0=0x%X r1=0x%X r2=0x%X r3=0x%X r6=0x%X\n",
				m.Registros.R[13], m.Registros.R[0], m.Registros.R[1], m.Registros.R[2],
				m.Registros.R[3], m.Registros.R[6])
		}
		if pc := m.Registros.R[15]; pc >= 0x11000 && pc <= 0x11070 && tramoVisto < 120 {
			tramoVisto++
			fmt.Printf("BOX2UNIT rama pc=0x%X r4=0x%X r5=0x%X r6=0x%X r0=0x%X r1=0x%X r2=0x%X r3=0x%X ip=0x%X sl=0x%X fp=0x%X\n",
				pc, m.Registros.R[4], m.Registros.R[5], m.Registros.R[6], m.Registros.R[0],
				m.Registros.R[1], m.Registros.R[2], m.Registros.R[3], m.Registros.R[12],
				m.Registros.R[10], m.Registros.R[11])
		}
		if m.Registros.R[15]&^1 == 0x11056 && !addcpVisto {
			addcpVisto = true
			fmt.Printf("BOX2UNIT en 0x11056 r0=0x%X r1=0x%X r2=0x%X r3=0x%X\n",
				m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3])
		}
		if m.Registros.R[15]&^1 == fin {
			fmt.Printf("BOX2UNIT retorno en %d pasos r0=0x%X contact=0x%X\n", paso, m.Registros.R[0], contact)
			break
		}
		if err := m.Paso(); err != nil {
			fmt.Printf("BOX2UNIT error pc=0x%X: %v\n", m.Registros.R[15], err)
			break
		}
	}
	fmt.Printf("BOX2UNIT marco: sep=0x%08X (%v) signo=%d eje=%d\n",
		mem.Leer32(marco+0x78), math.Float32frombits(mem.Leer32(marco+0x78)),
		mem.Leer32(marco+0x7C), mem.Leer32(marco+0x80))
	for j := 0; j < len(ultimosPC) && j < nPC; j++ {
		fmt.Printf("BOX2UNIT ultimoPC[%d]=0x%05X\n", j, ultimosPC[(nPC-len(ultimosPC)+j)%len(ultimosPC)])
	}
	normalPtr, puntoPtr := mem.Leer32(dirReg), mem.Leer32(dirReg+4)
	prof := mem.Leer32(dirReg + 8)
	fmt.Printf("BOX2UNIT addContactPoint normal=0x%X punto=0x%X profundidad=0x%08X (%v)\n",
		normalPtr, puntoPtr, prof, math.Float32frombits(prof))
	for _, par := range []struct {
		nombre string
		dir    uint32
	}{{"normal", normalPtr}, {"punto", puntoPtr}} {
		if par.dir == 0 {
			continue
		}
		fmt.Printf("BOX2UNIT %s=%v,%v,%v\n", par.nombre,
			math.Float32frombits(mem.Leer32(par.dir)),
			math.Float32frombits(mem.Leer32(par.dir+4)),
			math.Float32frombits(mem.Leer32(par.dir+8)))
	}
}

// vectorAcelApp devuelve la dirección y las tres componentes del vector de
// aceleración suavizado que la app consume en update_physics:
// _sio2 -> +0x1B8 -> +0x14 -> {x,y,z}. Es una sonda de solo lectura.
func vectorAcelApp(m *maquina.Maquina) (uint32, [3]float32, bool) {
	dir, ok := m.Simbolo("_sio2")
	if !ok {
		return 0, [3]float32{}, false
	}
	sio2 := m.Memoria.Leer32(dir)
	if sio2 == 0 {
		return 0, [3]float32{}, false
	}
	objeto := m.Memoria.Leer32(sio2 + 0x1B8)
	if objeto == 0 {
		return 0, [3]float32{}, false
	}
	vec := m.Memoria.Leer32(objeto + 0x14)
	if vec == 0 {
		return 0, [3]float32{}, false
	}
	return vec, [3]float32{
		math.Float32frombits(m.Memoria.Leer32(vec)),
		math.Float32frombits(m.Memoria.Leer32(vec + 4)),
		math.Float32frombits(m.Memoria.Leer32(vec + 8)),
	}, true
}
