// Package maquina ensambla loader, core y cpu en una máquina observable.
//
// Es la capa que usa el motor js/wasm y el arnés nativo: expone carga, paso,
// ejecución acotada, símbolos y una instantánea JSON con la que cualquier
// destino (nativo, wasip1 o navegador) puede comparar el mismo estado.
package maquina

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"nucleo/aarch64"
	"nucleo/core"
	"nucleo/cpu"
	"nucleo/loader"
)

// Los números de servicio viven en core para que loader pueda resolverlos
// sin depender de esta capa. Se reexportan aquí para el código existente.
const (
	SvcSalir             = core.SvcSalir
	SvcEscribir          = core.SvcEscribir
	SvcRendir            = core.SvcRendir
	SvcTick              = core.SvcTick
	SvcCopiar            = core.SvcCopiar
	SvcMarco             = core.SvcMarco
	SvcNSLog             = core.SvcNSLog
	SvcObjcMsgSend       = core.SvcObjcMsgSend
	SvcMalloc            = core.SvcMalloc
	SvcFree              = core.SvcFree
	SvcUIApplicationMain = core.SvcUIApplicationMain
	SvcEventoFin         = core.SvcEventoFin
)

// nombresMarcos fija el orden estable de los proveedores HLE expuestos.
// acelAnidado permite entregar muestras del acelerómetro mientras el bucle de
// juego está dentro de un evento UIKit, guardando su marco en la pila.
// pasosPorMs es la escala del reloj del juego: pasos del intérprete por
// milisegundo emulado. Con 1000 (1 M pasos/s) los cuadros de ~700 k pasos
// duran ~700 ms y la compensación de velocidad del juego salta al máximo
// (factor 79). Con 42000 (42 M pasos/s, 60 fps × 700 k pasos) el dt es ~16,7
// ms, el objetivo del propio juego. IOS_STEPS_PER_MS permite medirlo.
var pasosPorMs uint32 = 1000

func init() {
	if s := os.Getenv("IOS_STEPS_PER_MS"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 32); err == nil && v > 0 {
			pasosPorMs = uint32(v)
		}
	}
}

// relojCuadros sustituye el reloj del juego por uno por cuadros: cada swap
// avanza msPorCuadro, de modo que el dt que recibe la app es el objetivo del
// propio juego (target_fps=0.02 s) con independencia del ritmo del intérprete.
// Es el modelo fiel al dispositivo: en el iPad la app corre a ~60 fps y recibe
// dt≈16,7 ms; con el reloj por pasos un cuadro de ~830 k pasos dura ~0,83 s
// emulados y la compensación de velocidad de la app (pow(1.3, dt/0.02)) se
// dispara al máximo (factor 79), con la bola desbocada e incontrolable.
// IOS_RELOJ_CUADROS=0 recupera el reloj por pasos para el A/B.
var relojCuadros = os.Getenv("IOS_RELOJ_CUADROS") != "0"

// msPorCuadro es el dt objetivo del juego: 50 cuadros por segundo por defecto.
// IOS_RELOJ_MS permite elegir otro dt para el A/B (la app tolera hasta 0.333 s).
var msPorCuadro uint32 = 20

func init() {
	if s := os.Getenv("IOS_RELOJ_MS"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 32); err == nil && v > 0 {
			msPorCuadro = uint32(v)
		}
	}
}

// msDesfase conserva la continuidad del reloj emulado al cambiar msPorCuadro
// en caliente (FijarMsPorCuadro): sin él, bajar el dt haría retroceder el
// tiempo de dispositivo y la app vería un dt negativo.
var msDesfase uint64

// msTranscurridos es el tiempo de dispositivo emulado, monótono y
// determinista, que entrega sio2GetElapsedTime.
func (m *Maquina) msTranscurridos() uint32 {
	if relojCuadros {
		return uint32(m.cuadros*uint64(msPorCuadro) + msDesfase)
	}
	return uint32(m.Pasos / uint64(pasosPorMs))
}

// TiempoEmuladoMs expone el reloj de dispositivo emulado (mismo valor que
// entrega sio2GetElapsedTime) para telemetría y pruebas.
func (m *Maquina) TiempoEmuladoMs() uint32 { return m.msTranscurridos() }

// FijarMsPorCuadro cambia el dt objetivo por cuadro conservando el tiempo de
// dispositivo ya transcurrido: permite recorrer el arranque con un dt grueso
// (menos cuadros por unidad de juego) y jugar el nivel con el dt de diseño.
func (m *Maquina) FijarMsPorCuadro(ms uint32) {
	if ms == 0 || ms == msPorCuadro {
		return
	}
	actual := m.cuadros*uint64(msPorCuadro) + msDesfase
	msPorCuadro = ms
	if base := m.cuadros * uint64(ms); base <= actual {
		msDesfase = actual - base
	} else {
		msDesfase = 0
	}
}

var acelAnidado = os.Getenv("IOS_ACEL_NESTED") != ""

// Entrega de toques como evento anidado (experimental): distinto del
// acelerómetro para poder probarlo sin los demás flags.
var touchAnidado = os.Getenv("IOS_TOUCH_NESTED") != ""

// touchCola entrega el toque en el siguiente límite de paso fuera de un
// evento UIKit, como hace el run loop real, en vez de anidar un marco que
// corrompe el estado del juego. Por defecto activa; IOS_TOUCH_COLA=0 la
// desactiva para diagnóstico.
var touchCola = os.Getenv("IOS_TOUCH_COLA") != "0"

// gyroHLE modela un sensor de velocidad angular de dispositivo. La build de
// este IPA deriva la cámara de la velocidad angular del cuerpo, que nace a
// cero y hace dividir por cero a update_camera antes de que la bola toque el
// suelo. Al inclinar el puntero se entrega una lectura del sensor en el
// límite HLE; IOS_GYRO=0 conserva el estado canónico del IPA.
var gyroHLE = os.Getenv("IOS_GYRO") != "0"

// El valor real de _use_thumb_pad es 0 en este build: forzarlo a 1 hacía
// tomar a la app la rama táctil (vestigial) en vez de la del acelerómetro.
var usarThumbPadForzado = os.Getenv("IOS_THUMBPAD") == "1"

var depurarScanf = os.Getenv("IOS_DEBUG_SCANF") != ""

// Copiar los %s del parser a un pool persistente y guardar un puntero en el
// destino de pila, en vez de dejar un buffer reutilizado.
var scanfPoolPtr = os.Getenv("IOS_SCANF_PTR") == "1"
var scanfPool uint32 = 0x1000

var scanfInplace = os.Getenv("IOS_SCANF_INPLACE") == "1"

// experimento: mantener el flag que habilita el bloque de física en
// templateRender (0xAFF64) a cero, igual que el resto del estado de partida.
var fisicaForzada = os.Getenv("IOS_PHYS_FLAG") == "1"

// timerFrontera entrega el acelerómetro en límites de cuadro en vez de
// interrumpir el bucle de sio2ResourceGet con un marco C++ a medio construir.
var timerFrontera = os.Getenv("IOS_TIMER_FRONTERA") != "0"

// temporizadoresApp entrega los NSTimer de la app (menu_handler, disable_idle)
// en el punto de espera del run loop. IOS_TIMERES=0 lo desactiva para A/B.
var temporizadoresApp = os.Getenv("IOS_TIMERES") != "0"

// Sondas de la ruta caliente: se cachean una vez (os.Getenv por paso costaba
// ~36 % del perfil de CPU medido con pprof).
var (
	timerEventos  = os.Getenv("IOS_TIMER_EVENTS") != ""
	verGanchoJPEG = os.Getenv("IOS_DUMP_JPEG") != ""
	restranceSVC  = os.Getenv("IOS_RESTRACE") != ""
	fopenChkSVC   = os.Getenv("IOS_FOPENCHK") != ""
)

var eventoLifo = os.Getenv("IOS_EVENTO_LIFO") == "1"

var eventoPilaGrande = os.Getenv("IOS_EVENT_PILA") == "1"

var eventosConAmbitos = os.Getenv("IOS_EVENT_SCOPES") == "1"

var flagAFF94 = os.Getenv("IOS_FLAG_AFF94") == "1"

var timerBxlr = os.Getenv("IOS_TIMER_BXLR") == "1"

// acelHLE entrega el callback del acelerómetro durante la partida. Está
// desactivado por defecto: al inyectarlo, la app recibe el valor y lo filtra,
// pero el estado del juego se corrompe (la transformación de la bola salta a
// un valor basura y su cuerpo queda con 184 de velocidad). Se activa con
// IOS_ACEL_HLE=1 para seguir depurándolo sin romper el cuadro canónico.
//
// Los contadores de última entrega (ultimoAcelerometro, ultimoTimerBxlr,
// ultimoTimerFisica) son estado emulado y viven en Maquina: un snapshot debe
// restaurarlos o la entrega ocurriría en pasos distintos tras restaurar.
var acelHLE = os.Getenv("IOS_ACEL_HLE") == "1"

// timerFisica entrega el acelerómetro anidado justo después del prólogo de
// sio2PhysicRender (0x36D38): el marco C++ ya está completo y la continuación
// no repite la función. Evita interrumpir el bucle de sio2ResourceGet.
var timerFisica = os.Getenv("IOS_TIMER_FISICA") == "1"

// timerSafe mantiene el callback anidado (necesario para integrar) pero
// lo difiere mientras el PC esté dentro de sio2ResourceGet, donde un marco
// C++ está a medio construir y el resource se guarda en r4.
var timerSafe = os.Getenv("IOS_TIMER_SAFE") == "1"

// pasoEvento es el periodo del temporizador HLE en pasos del intérprete.
var pasoEvento uint64 = 4096

// rastreoEvento imprime R15 en los pasos siguientes a iniciar un evento, para
// ver si el PC del handler se sobrescribe o se salta.
var rastreoEvento int
var rastreoEventoRestante int

func init() {
	if acelAnidado {
		pasoEvento = 1 << 18 // 0,2 s a ~60 cuadros/s y ~23k pasos/cuadro
	}
	if s := os.Getenv("IOS_TRACE_EVENT_PC"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			rastreoEvento = n
		}
	}
	if s := os.Getenv("IOS_TIMER_EVERY"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			pasoEvento = uint64(n)
		}
	}
}

var nombresMarcos = []string{
	"Foundation", "UIKit", "CoreGraphics", "QuartzCore",
	"AVFoundation", "CoreLocation", "WebKit",
}

func marcosIniciales() map[string]string {
	return map[string]string{
		"Foundation": "activo", "UIKit": "activo", "CoreGraphics": "activo",
		"QuartzCore": "activo", "AVFoundation": "diferido",
		"CoreLocation": "diferido", "WebKit": "pendiente",
	}
}

// marcoEvento guarda el marco de un evento interrumpido por otro (por ejemplo
// el bucle de juego interrumpido por una muestra del acelerómetro).
// marcoLlamada guarda el estado alrededor de una llamada nativa síncrona.
// A diferencia de un evento, no cambia EventoActivo ni apila marcos: la
// función se ejecuta como si la app la hubiera llamado y al volver se
// restauran registros, VFP y banderas antes de continuar.
type marcoLlamada struct {
	reg   [16]uint32
	vf    [64]uint32
	cpsr  uint32
	thumb bool
	pc    uint32
}

type marcoEvento struct {
	imp        uint32 // IMP que abrió el ámbito; identifica el evento a cerrar
	pc, lr, sp uint32
	reg        [16]uint32
	vf         [64]uint32 // s16..s31 son callee-saved en AAPCS; un evento no debe borrarlos
	cpsr       uint32     // ARM guarda CPSR en SPSR al entrar en excepción y lo restaura al volver
	thumb      bool
	preserva   bool
}

// toqueEnCola es una fase de toque pendiente de entregar a la vista.
type toqueEnCola struct {
	x, y float32
	sel  string
	// B79 (extensión acotada de la cola existente, vía B78): destino
	// y bypass para la doble entrega con cancelsTouchesInView=false
	// solo en pan moved/ended. Cero/vacío = ítem legado (sin destino
	// ni bypass), drenado como siempre por Paso.
	vista  uint32
	bypass bool
}

// Maquina es una instancia de ejecución. Un solo hilo cooperativo (D6).
type Maquina struct {
	Memoria   *core.MemoriaPlana
	Registros *core.Registros
	CPU       *cpu.Interpretador
	CPU64     *aarch64.CPU
	Diag      *core.RegistroEventos
	Imagen    *loader.Imagen

	Estado  core.Estado
	Pasos   uint64
	cuadros uint64 // swaps presentados, para el reloj por cuadros
	Cargas  uint64
	SVCs    []uint32
	// SVCTotal cuenta todos los SVC desde el arranque aunque SVCs se recorte.
	SVCTotal          uint64
	Mensajes          []string
	Marcos            map[string]string
	Resoluciones      []loader.ResolucionDyld
	Dependencias      []loader.ResolucionDyld
	Trampolinas       map[uint32]string // número SVC (>= SvcDyldBase) -> símbolo
	MensajesSVC       map[uint32]string // número SVC -> mensaje de eventos preformateado
	SvcReales         map[string]uint32 // símbolo -> número SVC definitivo
	StubDirs          map[string]uint32 // símbolo -> dirección de su trampolina
	Ligadas           map[string]bool   // enlace perezoso ya realizado
	Enlaces           map[string]string // dyld: símbolo -> "0xDIR/proveedor"
	HLE               EstadoHLE         // estado real de los proveedores de framework
	Recursos          map[string][]byte // recursos del bundle IPA, por nombre de entrada
	SaltoObjC         uint32            // IMP real al que debe saltar objc_msgSend
	eventoRetorno     uint32            // stub svc #11 / bx lr para volver de un evento UI
	trampolinaRunLoop uint32            // trampolina que re-entra el run loop
	lrArranque        uint32            // LR original del retorno al arranque
	eventoImpActual   uint32            // IMP del último evento iniciado (traza)
	EventoActivo      bool              // hay un evento HLE en curso
	EventoPreserva    bool              // el evento debe restaurar el marco al terminar
	continuacion      struct {
		pc, lr, sp uint32
		reg        [16]uint32
		vf         [64]uint32
		cpsr       uint32
		thumb      bool
	}
	pilaEvento    uint32        // región de pila propia para el evento
	pilaMarcos    []marcoEvento // marcos de eventos anidados (acelerómetro)
	llamada       *marcoLlamada // llamada nativa síncrona en curso
	ultimoImpulso uint64        // paso del último impulso entregado por el sensor
	// Contadores de última entrega del acelerómetro y temporizadores HLE:
	// estado emulado que un snapshot restaura (ver acelHLE).
	ultimoAcelerometro uint64
	ultimoTimerBxlr    uint64
	ultimoTimerFisica  uint64
	toqueActivo        bool                // hay un toque inyectado en curso
	heap               uint32              // límite superior del asignador del heap simulado
	heapMapa           []bloqueHeap        // bloques vivos y huecos del heap simulado
	heapModoBump       bool                // último modo del asignador observado
	heapModoVisto      bool                // ya se observó un modo (para detectar cambios)
	heapCambios        int                 // cambios de modo avisados
	heapPolitica       string              // política de reutilización del mapa
	heapListas         map[uint32][]uint32 // clases -> bloques libres (LIFO)
	heapPorDir         map[uint32]int      // dirección -> índice vivo en heapMapa
	ganchos            []ganchoHLE         // funciones de la app resueltas en nativo
	arenaTexturas      uint32              // siguiente hueco de la arena de píxeles decodificados
	bolaObjeto         uint32              // objeto de la bola localizado en el nivel
	bolaLoc            uint32              // vector loc de su transform
	bolaCuerpo         uint32              // cuerpo rígido de Bullet de la bola
	GanchosJpeg        int                 // decodificaciones JPEG resueltas en nativo
	GanchosFallo       int                 // veces que el nativo declinó y se emuló
	heapBloques        []BloqueHeap        // solo bloques vivos (E6); se retiran al liberar
	heapIndice         map[uint32]int      // Dir -> posición en heapBloques, borrado O(1) (E6)
	heapRotos          []BloqueHeap        // copias históricas de bloques con canario roto
	// Vigilante de reutilización (IOS_HEAP_VIGILA): estado solo de diagnóstico
	// que no altera el asignador. Ver heap_vigila.go.
	vigilaActivo       bool
	vigilaVivos        map[uint32]*huecoHeap
	vigilaLibresBump   map[uint32]bool
	vigilaHuecos       []huecoHeap
	vigilaPaginas      map[uint32][]uint32
	vigilaID           uint32
	vigilaOrigen       uint32
	vigilaHistoria     []eventoVigila
	vigilaHistoriaPos  int
	vigilaCursor       uint32
	vigilaCopiaUsada   uint32
	vigilaUAF          int
	vigilaSolapes      int
	vigilaDobles       int
	vigilaInteriores   int
	vigilaDesconocidos int
	vigilaArena        int
	cacheSimbolos      map[string]string // símbolos ya formateados (no cambian)
	cacheStubs         map[string]string // stubs dyld ya formateados
	cacheProveedor     map[string]string // mensaje de proveedor por símbolo (no cambia)
	cacheImagen        *loader.Imagen    // imagen para la que vale cacheSimbolos
	UltimoError        string
	terminada          bool
	ToquesUIKit        bool
	ToquesEntregados   int  // toques UIKit realmente entregados a la vista
	tocoPendiente      bool // toque en cola hasta un límite seguro del bucle
	colaToqueX         float32
	colaToqueY         float32
	colaToqueSel       string        // selector encolado (touchesBegan/Moved/Ended)
	colaToques         []toqueEnCola // FIFO de fases pendientes (began/moved/ended)
	colaBypassVista    uint32        // B79: destino bypass en drenado (one-shot, sin concurrencia)
	// Pan de scroll (B27): gesto activo sobre un UIScrollView (ancla y
	// offsets al empezar); un solo toque modelado, como TocX/TocY.
	panActivo        bool
	panScroll        uint32
	panX0            float32
	panY0            float32
	panOffX0         float32
	panOffY0         float32
	panRefrescoHecho bool // B115: pull-to-refresh ya disparado en este gesto (una vez por gesto)
	// Gesto de slider (B30): began capturado sobre un UISlider (antes
	// que el pan de scroll). Relativo si el began cayó sobre el thumb.
	sliderActivo   bool
	sliderObj      uint32
	sliderX0       float32
	sliderValor0   float32
	sliderRelativo bool
	// Gesto de stepper (B32): began capturado (antes que el pan, tras
	// el slider); el paso se aplica una vez en el ended.
	stepperActivo bool
	stepperObj    uint32
	// Gesto de segmentado (B33): began capturado (tras slider/stepper,
	// antes que el pan); el ended aplica según el segmento del ended.
	segmentadoActivo bool
	segmentadoObj    uint32
	// Gesto de picker (B35): began capturado tras el segmentado y
	// antes que el pan; el ended aplica según su punto (tracking
	// como el segmentado, B33-condiciones).
	pickerActivo bool
	pickerObj    uint32
	// Gesto de page control (B66): began capturado tras el picker y
	// antes que el pan; el ended aplica ±1 según SU mitad.
	paginaActivo bool
	paginaObj    uint32
	// Gesto de toolbar (B68): began capturado tras el page control
	// y antes que el pan; el ended despacha por segmento.
	toolbarActivo bool
	toolbarObj    uint32
	// Items laterales de nav bar (B83): began capturado tras la
	// toolbar y antes que el pan; el ended en la misma zona despacha.
	navItemActivo bool
	navItemBar    uint32
	navItemObj    uint32
	navItemEsIzq  bool
	// Gesto de alerta (B36): began capturado sobre un botón de la
	// alerta presentada (antes que el resto de controles y que el pan).
	alertaActivo bool
	alertaObj    uint32
	// Gesto de pan recognizer (B42): began capturado por un
	// UIPanGestureRecognizer adjunto (gana a controles hijos y al
	// pan interno del scroll, declarado).
	panRecogActivo bool
	panRecogObj    uint32
	// Pinch (B58): posiciones de los dos dedos del gesto en curso
	// (tipos definidos junto a EnviarToquePinch en dyld.go) y la
	// distancia inicial entre ellos para el scale vigente.
	pinchDedos   [2]pinchDedoEstado
	pinchDistIni float32
	// Rotation (B60): ángulo inicial entre dedos (atan2 con y hacia
	// abajo) fijado al apoyar el segundo dedo.
	rotAngIni        float32
	TocX, TocY       float32 // coordenadas del toque UIKit entregado por la UI
	metaAuto         bool    // entregar la ruta nativa de meta cuando el reloj de nivel está activo
	metaHecha        bool
	alertaClicPend   bool // clic de UIAlertView pendiente de hueco del run loop
	alertaClicIndice uint32
	accionPend       string // selector pendiente de hueco del run loop
	// completionsPend (B23): bloques completion de present/dismiss
	// con IMP (invoke), en orden; se entregan en el siguiente hueco
	// del run loop (DespacharEventoUI), como accionPend. La animación
	// se ignora declarada: el estado modal cambia al instante y lo
	// único diferido es la entrega del bloque.
	completionsPend []uint32

	diagDe90, diagDed4, diagDed8, diagDedc          uint32
	diagDe90Val, diagDed4R2, diagDed4R3, diagDed4R4 uint32

	AcelX, AcelY, AcelZ float32 // vector del acelerómetro entregado a la app (g)
	GiroX, GiroY        float32 // velocidad angular del sensor de dispositivo emulado
	IndicesSiguiente    uint32  // asignador de buffers de índices del nivel
	IndicesCache        map[string][]uint16
}

// BloqueHeap describe una asignación del heap simulado para el diagnóstico de
// desbordamientos: dirección, tamaño y llamador (LR del malloc).
type BloqueHeap struct {
	Dir      uint32
	Longitud uint32
	LR       uint32
}

// CanariosRotos devuelve los bloques cuyo canario se corrompió.
func (m *Maquina) CanariosRotos() []BloqueHeap { return m.heapRotos }

// BloqueDe indica a qué asignación VIVA pertenece dir y si cae en sus datos o
// en su canario. Diagnóstico de IOS_HEAP_CANARIO. Con E6 el registro solo
// contiene bloques vivos, así que un puntero ya liberado devuelve "fuera": el
// volcado de IOS_FAULT (cmd/ipaejecutar/main.go:2868) imprime ese estado sin
// necesitar cambios.
func (m *Maquina) BloqueDe(dir uint32) (BloqueHeap, string) {
	for _, b := range m.heapBloques {
		if dir >= b.Dir && dir < b.Dir+b.Longitud {
			return b, "datos"
		}
		if dir >= b.Dir+b.Longitud && dir < b.Dir+b.Longitud+16 {
			return b, "canario"
		}
	}
	return BloqueHeap{}, "fuera"
}

func (m *Maquina) comprobarCanarios() {
	if len(m.heapRotos) >= 8 {
		return
	}
	for _, b := range m.heapBloques {
		roto := false
		for k := uint32(0); k < 16; k++ {
			if m.Memoria.Leer8(b.Dir+b.Longitud+k) != 0xC5 {
				roto = true
				break
			}
		}
		if roto {
			m.heapRotos = append(m.heapRotos, b)
			if len(m.heapRotos) >= 8 {
				return
			}
		}
	}
}

// PadWidget es el volcado del estado del thumb-pad y de la tabla de widgets
// SIO2, equivalente a las sondas PAD/WIDGET/WIDGETS7 del arnés.
type PadWidget struct {
	Objeto    uint32       `json:"objeto,omitempty"`
	P         uint32       `json:"p,omitempty"`
	Q         uint32       `json:"q,omitempty"`
	QV        [4]float32   `json:"qv,omitempty"`
	Uso       uint32       `json:"uso"`
	X         float32      `json:"x"`
	Y         float32      `json:"y"`
	Vela      float32      `json:"vela"`
	Turn      float32      `json:"turn"`
	Menu      *WidgetVista `json:"menu,omitempty"`
	Splash    *WidgetVista `json:"splash,omitempty"`
	BotonesUI []BotonVista `json:"botones_ui,omitempty"`
	Widgets   []WidgetSIO2 `json:"widgets,omitempty"`
}

// BotonVista es un UIButton modelado por el HLE con su rectángulo en pantalla.
type BotonVista struct {
	Objeto uint32     `json:"objeto"`
	Rect   [4]float32 `json:"rect"` // x, y, ancho, alto
	Oculto bool       `json:"oculto"`
	Accion string     `json:"accion,omitempty"`
	Titulo string     `json:"titulo,omitempty"`
}

// WidgetVista es un widget SIO2 global (menu/splash) con su transform y los
// campos que el arnés vuelca en WIDGET: +20 +24 +28 +2C +30 +40 +70 +74.
type WidgetVista struct {
	Objeto   uint32     `json:"objeto,omitempty"`
	P        uint32     `json:"p,omitempty"`
	Q        uint32     `json:"q,omitempty"`
	QV       [4]float32 `json:"qv,omitempty"`
	V0       [4]float32 `json:"v0,omitempty"`
	Campos   [8]uint32  `json:"campos"`
	Crudo    []uint32   `json:"crudo,omitempty"`
	Hijo     []uint32   `json:"hijo,omitempty"`
	Estatico []uint32   `json:"estatico,omitempty"`
}

// WidgetSIO2 es una entrada de la tabla de widgets de pantalla con los campos
// que el arnés vuelca en WIDGETS7.
type WidgetSIO2 struct {
	W      uint32    `json:"w"`
	Campos [8]uint32 `json:"campos"` // +20 +24 +28 +2C +30 +40 +70 +74
}

// Instantanea es la serialización canónica del estado observable.
type Instantanea struct {
	Estado        string                  `json:"estado"`
	Modo          string                  `json:"modo"`
	Pasos         uint64                  `json:"pasos"`
	Cargas        uint64                  `json:"cargas"`
	PC            string                  `json:"pc"`
	CPSR          string                  `json:"cpsr"`
	Banderas      string                  `json:"banderas"`
	Registros     [16]string              `json:"registros"`
	Registros64   [31]string              `json:"registros64"`
	PC64          string                  `json:"pc64"`
	Desensamblado string                  `json:"desensamblado"`
	Simbolos      map[string]string       `json:"simbolos"`
	HUD           map[string][]float32    `json:"hud,omitempty"`
	Pad           *PadWidget              `json:"pad,omitempty"`
	Eventos       []core.Evento           `json:"eventos"`
	SVCs          []uint32                `json:"svcs"`
	Mensajes      []string                `json:"mensajes"`
	Marcos        map[string]string       `json:"marcos"`
	Resoluciones  []loader.ResolucionDyld `json:"resoluciones"`
	Dependencias  []loader.ResolucionDyld `json:"dependencias"`
	Resueltas     int                     `json:"resueltas"`
	DyldStubs     map[string]string       `json:"dyld_stubs"`
	Enlaces       map[string]string       `json:"enlaces"`
	Ligadas       []string                `json:"ligadas"`
	HLE           EstadoHLE               `json:"hle"`
	Recursos      int                     `json:"recursos"`
	BytesRecursos int                     `json:"bytes_recursos"`
	TramaHash     uint64                  `json:"trama_hash"`
	TramaHashHex  string                  `json:"trama_hash_hex"`
	Pixeles       int                     `json:"pixeles"`
	Toques        int                     `json:"toques"`
	VistaObjeto   uint32                  `json:"vista_objeto"`
	ColaToque     bool                    `json:"cola_toque"`
	Icono         string                  `json:"icono"`
	Error         string                  `json:"error"`
	Terminada     bool                    `json:"terminada"`
}

// ganchoHLE sustituye una función de la app (por dirección de entrada) por una
// implementación nativa. fn devuelve true si ha resuelto la llamada y ya ha
// dejado R[15] en la dirección de retorno.
type ganchoHLE struct {
	pc uint32
	fn func() bool
}

// InstalarGancho registra una sustitución nativa en la dirección pc.
func (m *Maquina) InstalarGancho(pc uint32, fn func() bool) {
	if fn == nil {
		return
	}
	m.ganchos = append(m.ganchos, ganchoHLE{pc: pc &^ 1, fn: fn})
}

// ejecutarGanchos comprueba si el PC actual es una función sustituida.
func (m *Maquina) ejecutarGanchos(pc uint32) bool {
	if len(m.ganchos) == 0 || m.llamada != nil {
		return false
	}
	if verGanchoJPEG && pc >= 0x33500 && pc < 0x33640 {
		fmt.Fprintf(os.Stderr, "GANCHOVISTA pc=0x%X paso=%d sp=0x%X lr=0x%X\n",
			pc, m.Pasos, m.Registros.R[13], m.Registros.R[14])
	}
	for k := range m.ganchos {
		if m.ganchos[k].pc == pc&^1 && m.ganchos[k].fn() {
			return true
		}
	}
	return false
}

// Nueva crea una máquina con memoria plana y registro de eventos propios.
func Nueva(tamanoMemoria uint32) *Maquina {
	m := &Maquina{}
	// Dispositivo plano por defecto: gravedad sobre -z, como un iPad en la
	// mesa. Se fija antes de reiniciarEstado para no pisar un vector que el
	// host haya entregado antes de Cargar (el arnés lo hace así).
	m.AcelZ = -1
	m.reiniciarEstado(tamanoMemoria)
	return m
}

func (m *Maquina) reiniciarEstado(tamanoMemoria uint32) {
	m.Diag = &core.RegistroEventos{}
	// La memoria se reutiliza si ya tiene el tamaño pedido: crear otra copia
	// dejaba dos buffers de decenas de MB vivos (medido en el perfil de heap:
	// 130 MB para una memoria emulada de 65 MB).
	if m.Memoria != nil && m.Memoria.Tamano() == tamanoMemoria {
		m.Memoria.Reiniciar(m.Diag)
	} else {
		m.Memoria = core.NuevaMemoriaPlana(tamanoMemoria, m.Diag)
	}
	m.Registros = &core.Registros{}
	m.Estado = core.Apagado
	m.Pasos = 0
	m.SVCs = nil
	if tamanoMemoria > 0x110000 {
		// Evita realocar la traza de SVC cientos de miles de veces.
		m.SVCs = make([]uint32, 0, 1<<20)
	}
	m.Mensajes = nil
	m.Marcos = marcosIniciales()
	m.Resoluciones = nil
	m.Dependencias = nil
	m.Trampolinas = make(map[uint32]string)
	m.MensajesSVC = make(map[uint32]string)
	m.SvcReales = make(map[string]uint32)
	m.StubDirs = make(map[string]uint32)
	m.Ligadas = make(map[string]bool)
	m.Enlaces = make(map[string]string)
	// La configuración del sandbox la pone el host y sobrevive al reinicio
	// de la máquina (los valores vuelven a cargarse del disco al primer
	// acceso a NSUserDefaults); sin ella, un reinicio perdería la identidad.
	sandboxRaizPrevia, appIDPrevio := m.HLE.SandboxRaiz, m.HLE.AppID
	m.HLE = nuevoEstadoHLE()
	m.HLE.SandboxRaiz, m.HLE.AppID = sandboxRaizPrevia, appIDPrevio
	// El dominio Objective-C sintético debe vivir fuera de __TEXT: en 0x4000
	// las escrituras de la app a los campos del objeto borraban instrucciones
	// reales (observado en 0x404C, que pasó de 0xE59D3008 a 0). Se sitúa por
	// encima del heap y por debajo de la pila de eventos.
	if m.Memoria.Tamano() > 0x110000 {
		m.HLE.SiguienteObj = m.Memoria.Tamano() - 0x80000
	}
	// Los recursos del bundle sobreviven a un reinicio: forman parte del IPA,
	// no del estado volátil de la máquina.
	if m.Recursos == nil {
		m.Recursos = make(map[string][]byte)
	}
	// Retorno de los eventos UIKit: svc #0 (fin del evento) + bx lr. Se coloca
	// al final de la memoria, fuera de cualquier segmento del ejecutable.
	m.eventoRetorno = m.Memoria.Tamano() - 0x20
	m.Memoria.Escribir32(m.eventoRetorno, 0xEF000000|SvcEventoFin)
	m.Memoria.Escribir32(m.eventoRetorno+4, 0xE12FFF1E)
	// Si el retorno de un evento lleva al código de arranque (la app
	// retornaría de main), se desvía a esta trampolina para despachar el
	// siguiente evento del run loop en vez de salir.
	m.trampolinaRunLoop = m.eventoRetorno + 8
	m.Memoria.Escribir32(m.trampolinaRunLoop, 0xEF000000|svcRunLoop)
	m.Memoria.Escribir32(m.trampolinaRunLoop+4, 0xE12FFF1E)
	// La pila de eventos se sitúa 1 MiB por debajo del final de la memoria:
	// así, aunque un evento termine en el punto de salida, SP nunca cruza el
	// límite superior y los punteros SP+offset siguen siendo válidos.
	// Debe quedar por encima del heap simulado (que crece desde 0x2000) y
	// lo bastante lejos del final para que SP+offset no exceda la memoria.
	if m.Memoria.Tamano() > 0x110000 {
		if eventoPilaGrande {
			m.pilaEvento = m.Memoria.Tamano() - 0x10000
		} else {
			// Por encima de la pila de la app (0x41115xx en el iPad) y por
			// debajo del stub de retorno: 0x20000 se solapaba con los locales
			// del juego y corrompía la componente Y del transform de la bola.
			m.pilaEvento = m.Memoria.Tamano() - 0x8000
		}
	} else {
		m.pilaEvento = m.Memoria.Tamano() / 2
	}
	m.heap = baseHeap(m.Imagen, m.Memoria.Tamano()) // tras los segmentos, nunca sobre el código
	// El mapa del asignador describe la vida anterior: si sobrevive al
	// reinicio, el frente vuelve a la base y las reservas nuevas se solapan
	// con bloques viejos del mapa (dos dueños para la misma dirección).
	m.heapMapa = nil
	m.heapPolitica = heapPoliticaEnv
	if m.heapPolitica == "" {
		// Política por defecto del mapa: reutilización solo de tamaño
		// exacto con fusión de huecos. Medido: la primera adaptación con
		// división pierde el par bola/placa de level1 y esta lo conserva
		// (ver docs/REGISTRO.md y docs/agents/E.md).
		m.heapPolitica = "exacta"
	}
	m.heapListas, m.heapPorDir = nil, nil
	if m.heapPolitica == "clases" || m.heapPolitica == "hibrida" {
		m.heapListas = make(map[uint32][]uint32)
		m.heapPorDir = make(map[uint32]int)
	}
	m.heapBloques = nil
	m.heapIndice = nil
	m.heapRotos = nil
	// Vigilante de reutilización: solo observa (ver heap_vigila.go).
	m.vigilaActivo = heapVigila
	m.vigilaVivos, m.vigilaHuecos, m.vigilaPaginas = nil, nil, nil
	m.vigilaLibresBump = nil
	m.vigilaID, m.vigilaOrigen, m.vigilaCursor, m.vigilaCopiaUsada = 0, 0, 0, 0
	m.vigilaUAF, m.vigilaSolapes, m.vigilaDobles = 0, 0, 0
	m.vigilaInteriores, m.vigilaDesconocidos = 0, 0
	if m.vigilaActivo {
		m.vigilaVivos = make(map[uint32]*huecoHeap)
		m.vigilaPaginas = make(map[uint32][]uint32)
	}
	m.IndicesSiguiente = m.Memoria.Tamano() - 0x100000
	m.IndicesCache = make(map[string][]uint16)
	m.UltimoError = ""
	m.terminada = false
	m.ToquesUIKit = false
	m.llamada = nil
	m.ganchos = nil
	m.arenaTexturas = 0
	m.arenaTexturas = 0
	m.bolaObjeto, m.bolaLoc, m.bolaCuerpo = 0, 0, 0
	m.ultimoImpulso = 0
	m.ultimoAcelerometro, m.ultimoTimerBxlr, m.ultimoTimerFisica = 0, 0, 0
	m.tocoPendiente = false
	// B131: la cola de toques de la vida anterior no sobrevive
	// al reinicio — el HLE vuelve a cero (arriba) y entregar
	// ítems viejos tras Reiniciar sería entrega espuria de
	// transiciones de la ejecución anterior (B130).
	m.colaToques = nil
	m.colaToqueX, m.colaToqueY = 0, 0
	// B132: el estado del pan de scroll tampoco sobrevive al
	// reinicio — un panActivo superviviente consumía un ended
	// residual como fin de arrastre de esta vida (aplicarPan +
	// pull sin began nuevo, demostrado por test). Reset mínimo
	// junto a la limpieza de cola de B131.
	m.panActivo = false
	m.panScroll = 0
	m.panX0, m.panY0 = 0, 0
	m.panOffX0, m.panOffY0 = 0, 0
	m.panRefrescoHecho = false
	// B133: las familias de gesto con consumo espurio
	// demostrado tras reiniciar (ended residual sin began en
	// la vida nueva) tampoco sobreviven al reinicio. Estado
	// final tras B133 + seguimiento (un solo texto coherente):
	// reseteadas segmentado/picker/pagina/toolbar (B133
	// original, espejo del pan B132) y alerta/panRecog/
	// navItem/slider/pinch/toqueActivo (seguimiento: con clon
	// recreado SÍ despachan espurio — navItem lee ItemsBarra,
	// dyld.go:6787; slider solo por su captura relativa
	// superviviente 84 vs 80; pinch: el dedo superviviente
	// abre par con un dedo-1 nuevo sin dedo-0 nuevo;
	// toqueActivo hace que `count` de allTouches devuelva 1
	// sin toque nuevo). Stepper NO se resetea: su mutación
	// residual viene del ended suelto por diseño (B32), sin
	// flag en su vía (medido en reiniciar_gesto_b133_test.go).
	m.segmentadoActivo, m.segmentadoObj = false, 0
	m.pickerActivo, m.pickerObj = false, 0
	m.paginaActivo, m.paginaObj = false, 0
	m.toolbarActivo, m.toolbarObj = false, 0
	m.sliderActivo, m.sliderObj, m.sliderX0, m.sliderValor0, m.sliderRelativo = false, 0, 0, 0, false
	m.alertaActivo, m.alertaObj = false, 0
	m.panRecogActivo, m.panRecogObj = false, 0
	m.navItemActivo, m.navItemBar, m.navItemObj, m.navItemEsIzq = false, 0, 0, false
	m.toqueActivo = false
	m.reiniciarPinch()
	m.TocX, m.TocY = 340, 100
	m.CPU = cpu.NuevoInterpretador(m.Registros, m.Memoria, m.Diag)
	m.CPU.AlSVC = m.atenderSVC
	m.CPU64 = aarch64.Nueva(m.Memoria)
	m.CPU64.AlSVC = func(numero uint16) {
		m.registrarSVC(uint32(numero))
		m.Diag.Evento("hle", fmt.Sprintf("aarch64 svc #%d", numero))
		if numero == 0 {
			m.CPU64.Terminada = true
		}
	}
}

// Cargar interpreta una demo JSON, la aplica a memoria y deja la máquina Listo.
func (m *Maquina) Cargar(datos []byte) error {
	if len(datos) == 0 {
		return fmt.Errorf("maquina: demo vacía")
	}
	cargador := &loader.Cargador{}
	imagen, err := cargador.Cargar(datos)
	if err != nil {
		return fmt.Errorf("maquina: cargar demo: %w", err)
	}
	tamano := m.Memoria.Tamano()
	m.reiniciarEstado(tamano)
	if err := cargador.Aplicar(imagen, m.Memoria, m.Diag); err != nil {
		return fmt.Errorf("maquina: aplicar imagen: %w", err)
	}
	m.Imagen = imagen
	m.heap = baseHeap(imagen, m.Memoria.Tamano())
	if flagAFF94 && m.Memoria.Tamano() > 0x110000 {
		m.Memoria.Escribir32(0xAFF94, 1)
	}
	m.Registros.R[15] = imagen.Entrada
	m.CPU.Thumb = imagen.Modo == "thumb16"
	m.CPU64.Reg.PC = uint64(imagen.Entrada)
	m.Estado = core.Listo
	m.Cargas++
	m.Diag.Evento("maquina", fmt.Sprintf("demo cargada: entrada 0x%08X, %d segmentos", imagen.Entrada, len(imagen.Segmentos)))
	m.Resolver()
	m.instalarHLEApp()
	m.instalarWatchpoint()
	return nil
}

// instalarWatchpoint habilita IOS_WATCH=0xDIR para registrar quién escribe
// en una dirección (PC, SP, LR y valor). Es diagnóstico y no afecta a la
// ejecución normal cuando la variable no está definida.
func (m *Maquina) instalarWatchpoint() {
	texto := os.Getenv("IOS_WATCH")
	if texto == "" || m.Memoria == nil {
		return
	}
	valor, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimPrefix(texto, "0x"), "0X"), 16, 32)
	if err != nil {
		return
	}
	objetivo := uint32(valor)
	m.Memoria.AlEscribir = func(dir uint32, ancho uint32) {
		if dir > objetivo || objetivo >= dir+ancho {
			return
		}
		dato := m.Memoria.Leer32(objetivo &^ 3)
		fmt.Fprintf(os.Stderr, "WATCH paso=%d dir=0x%X ancho=%d pc=0x%X thumb=%v sp=0x%X lr=0x%X valor32=0x%X\n",
			m.Pasos, objetivo, ancho, m.Registros.R[15], m.CPU.Thumb,
			m.Registros.R[13], m.Registros.R[14], dato)
	}
}

// CargarRecursos incorpora los recursos del bundle al estado de ejecución.
// Los bytes se conservan como datos: la máquina no los interpreta ni los
// modifica, y nunca se escriben de vuelta al IPA.
func (m *Maquina) CargarRecursos(recursos map[string][]byte) {
	for nombre, contenido := range recursos {
		m.Recursos[nombre] = contenido
	}
}

// rutasRecursos devuelve las rutas de recursos en orden lexicográfico. El
// orden de iteración de un mapa de Go es aleatorio: toda búsqueda que elija
// «el primero que cumpla» debe recorrer esta lista y no el mapa, o dos
// corridas idénticas del mismo IPA toman decisiones distintas (era la causa
// de que la textura 128×128 del pad saliera de touch.tga o de touch1.tga
// según el proceso).
func (m *Maquina) rutasRecursos() []string {
	rutas := make([]string, 0, len(m.Recursos))
	for ruta := range m.Recursos {
		rutas = append(rutas, ruta)
	}
	sort.Strings(rutas)
	return rutas
}

// baseHeap sitúa el asignador bump por encima de todos los segmentos de la
// imagen. Un heap fijo en 0x2000 crecía hasta __TEXT y las asignaciones
// sobrescribían el código de la app (observado en 0x43D30 y 0x7D9B8).
func baseHeap(imagen *loader.Imagen, tamano uint32) uint32 {
	var fin uint64
	if imagen != nil {
		for dir, segmento := range imagen.Segmentos {
			if uint64(dir)+uint64(len(segmento)) > fin {
				fin = uint64(dir) + uint64(len(segmento))
			}
		}
	}
	base := uint32(0x2000)
	if fin > 0 && fin+0x10000 < uint64(tamano) {
		base = uint32((fin + 0x10003) &^ 3)
	}
	return base
}

// FinalizarEvento cierra un evento cooperativo y restaura el marco de la app.
// Se usa tanto desde SvcEventoFin como desde el bucle cuando el callback del
// evento termina llevando el control al punto de salida de la app.
func (m *Maquina) FinalizarEvento() {
	if rastreoEventoRestante > 0 {
		desde := "?"
		if _, archivo, linea, ok := runtime.Caller(1); ok {
			desde = fmt.Sprintf("%s:%d", archivo, linea)
		}
		fmt.Printf("EVFIN paso=%d lr=0x%X pc=0x%X desde=%s\n",
			m.Pasos, m.Registros.R[14], m.Registros.R[15], desde)
	}
	if !m.EventoActivo {
		return
	}
	if eventosConAmbitos {
		// Pila de ámbitos: siempre se cierra el último IMP abierto, sea
		// anidado o no. No hay marco "continuacion" separado ni bandera
		// que decida qué evento termina.
		n := len(m.pilaMarcos)
		if n == 0 {
			return
		}
		marco := m.pilaMarcos[n-1]
		if depurarMarco {
			fmt.Fprintf(os.Stderr, "POP-AMBITO paso=%d imp=0x%X r4=0x%X->0x%X prof=%d\n",
				m.Pasos, marco.imp, m.Registros.R[4], marco.reg[4], n)
		}
		m.pilaMarcos = m.pilaMarcos[:n-1]
		copy(m.Registros.R[:], marco.reg[:])
		m.Registros.R[15] = marco.pc
		m.Registros.R[14] = marco.lr
		m.Registros.R[13] = marco.sp
		m.Registros.CPSR = marco.cpsr
		m.CPU.VF = marco.vf
		m.CPU.Thumb = marco.thumb
		m.CPU.SaltoSVC = marco.pc
		m.EventoActivo = len(m.pilaMarcos) > 0
		if n > 1 {
			m.EventoPreserva = m.pilaMarcos[n-2].preserva
		} else {
			m.EventoPreserva = false
		}
		if !marco.preserva {
			m.terminada = true
		}
		if !m.EventoActivo {
			// B79: al quedar sin evento activo se drena el bypass
			// pendiente (encolado en la fase del recognizer), si es
			// la cabeza de la cola; sin segundo evento concurrente.
			m.drenarToqueBypass()
			// B138: con toque aún encolado (p. ej. el ended de un
			// pan capturado), libera el latch para que el idle
			// pueda consumirlo (bloque pan de
			// despacharToquesUIKit). Sin toque encolado el latch
			// queda como está — el guard B27 del idle intercalado
			// (sin cola) sigue intacto.
			if !m.EventoActivo && (m.tocoPendiente || len(m.colaToques) > 0) {
				m.ToquesUIKit = false
			}
		}
		return
	}
	if n := len(m.pilaMarcos); n > 0 && (!eventoLifo || m.Registros.R[15] == m.eventoRetorno) {
		// Vuelve al evento interrumpido sin tocar su estado de terminación.
		marco := m.pilaMarcos[n-1]
		if depurarMarco {
			fmt.Fprintf(os.Stderr, "POP paso=%d pc=0x%X r4=0x%X->0x%X prof=%d empieza=0x%X\n",
				m.Pasos, m.Registros.R[15], m.Registros.R[4], marco.reg[4], n, marco.pc)
		}
		if rastreoEventoRestante > 0 {
			fmt.Printf("EVPOP paso=%d pc=0x%X marcoPc=0x%X prof=%d\n",
				m.Pasos, m.Registros.R[15], marco.pc, n)
		}
		m.pilaMarcos = m.pilaMarcos[:n-1]
		copy(m.Registros.R[:], marco.reg[:])
		m.Registros.R[15] = marco.pc
		m.Registros.R[14] = marco.lr
		m.Registros.R[13] = marco.sp
		m.Registros.CPSR = marco.cpsr
		m.CPU.VF = marco.vf
		m.CPU.Thumb = marco.thumb
		m.CPU.SaltoSVC = marco.pc
		m.EventoPreserva = marco.preserva
		return
	}
	if m.EventoPreserva {
		copy(m.Registros.R[:], m.continuacion.reg[:])
		m.Registros.CPSR = m.continuacion.cpsr
		m.CPU.VF = m.continuacion.vf
		m.CPU.Thumb = m.continuacion.thumb
		m.CPU.SaltoSVC = m.continuacion.pc
	} else {
		copy(m.Registros.R[:], m.continuacion.reg[:])
		m.Registros.CPSR = m.continuacion.cpsr
		m.CPU.VF = m.continuacion.vf
		m.CPU.Thumb = m.continuacion.thumb
		m.terminada = true
	}
	if rastreoEventoRestante > 0 {
		fmt.Printf("EVCONT paso=%d pc=0x%X contPc=0x%X preserva=%v\n",
			m.Pasos, m.Registros.R[15], m.continuacion.pc, m.EventoPreserva)
	}
	// El run loop de la app no debe retornar de main: si la continuación
	// apunta al código de arranque, se re-entra el ciclo por la trampolina.
	// La ventana del arranque se deriva de la Entrada de la imagen
	// (_start es su primera función): un rango fijo de otra build deja
	// pasar el retorno al epílogo de _start y la app sale con PC=0 en la
	// primera entrega anidada (p. ej. una muestra de acelerómetro).
	lrArranque := m.Registros.R[14]
	enArranque := lrArranque >= 0x3FD8 && lrArranque <= 0x4050 // legado sin Entrada conocida
	if m.Imagen != nil && m.Imagen.Entrada != 0 {
		base := lrArranque &^ 1
		enArranque = base >= m.Imagen.Entrada && base < m.Imagen.Entrada+0x100
	}
	if m.HLE.UIActiva && !m.terminada && enArranque {
		m.lrArranque = m.Registros.R[14]
		m.Registros.R[14] = m.trampolinaRunLoop
	}
	m.EventoActivo = false
	m.EventoPreserva = false
	// B79: sin evento activo, drenar el bypass pendiente de la cola
	// existente (doble entrega cancelsTouchesInView=false, pan
	// moved/ended): arranca como evento nuevo secuencial, nunca
	// concurrente (invariante de un solo evento activo).
	m.drenarToqueBypass()
	// B138: misma liberación condicionada que en la rama de
	// ámbitos — solo con toque encolado y sin evento activo
	// tras el drenado bypass (guard B27 intacto sin cola).
	if !m.EventoActivo && (m.tocoPendiente || len(m.colaToques) > 0) {
		m.ToquesUIKit = false
	}
}

// Terminada informa de si la máquina ha completado su flujo o está esperando
// el siguiente evento UIKit. Es un accessor barato: Instantanea() construye
// un mapa con todos los símbolos y no debe llamarse en cada paso.
func (m *Maquina) Terminada() bool { return m.terminada }

// EnStubEvento indica si el PC está en el stub svc #11 / bx lr que marca el
// retorno real de un evento HLE.
func (m *Maquina) EnStubEvento() bool {
	pc, stub := m.Registros.R[15]&^uint32(1), m.eventoRetorno&^uint32(1)
	d := pc - stub
	return d <= 4 || uint32(0)-d <= 4
}

// Reiniciar vuelve al estado justo después de la última carga, conservando la demo.
func (m *Maquina) Reiniciar() error {
	if m.Imagen == nil {
		return fmt.Errorf("maquina: no hay demo cargada")
	}
	// Se reaplica la imagen ya interpretada para no depender del JSON original.
	tamano := m.Memoria.Tamano()
	m.pilaMarcos = nil
	m.metaHecha = false
	m.EventoActivo = false
	m.reiniciarEstado(tamano)
	cargador := &loader.Cargador{}
	if err := cargador.Aplicar(m.Imagen, m.Memoria, m.Diag); err != nil {
		return fmt.Errorf("maquina: reaplicar imagen: %w", err)
	}
	if flagAFF94 && m.Memoria.Tamano() > 0x110000 {
		m.Memoria.Escribir32(0xAFF94, 1)
	}
	m.Registros.R[15] = m.Imagen.Entrada
	m.CPU.Thumb = m.Imagen.Modo == "thumb16"
	m.CPU64.Reg.PC = uint64(m.Imagen.Entrada)
	m.Estado = core.Listo
	m.Diag.Evento("maquina", "reinicio: estado y memoria restaurados")
	m.Resolver()
	m.instalarHLEApp()
	return nil
}

// llamarNativoSinEvento entra en una función nativa con R0/R1 ya preparados
// y devuelve al PC actual. No usa el marco de eventos, así que puede hacerse
// incluso mientras la app está dentro de un marco C++ sin corromperlo.
func (m *Maquina) LlamarNativoSinEvento(imp, r0, r1 uint32) bool {
	return m.llamarNativoSinEvento(imp, r0, r1)
}

func (m *Maquina) llamarNativoSinEvento(imp, r0, r1 uint32) bool {
	if m.llamada != nil || imp == 0 {
		return false
	}
	pc := m.Registros.R[15] &^ 1
	m.llamada = &marcoLlamada{
		reg:   m.Registros.R,
		vf:    m.CPU.VF,
		cpsr:  m.Registros.CPSR,
		thumb: m.CPU.Thumb,
		pc:    pc,
	}
	m.Registros.R[0], m.Registros.R[1] = r0, r1
	m.Registros.R[2], m.Registros.R[3] = 0, 0
	m.Registros.R[14] = pc
	m.Registros.R[15] = imp
	m.CPU.Thumb = imp&1 != 0
	return true
}

// Paso ejecuta una instrucción y actualiza contadores y estado.
func (m *Maquina) Paso() error {
	if heapCanario && m.Pasos&0xFFFFF == 0 && len(m.heapBloques) > 0 {
		m.comprobarCanarios()
	}
	m.vigilaTick()
	if m.Imagen == nil {
		err := fmt.Errorf("maquina: no hay demo cargada")
		m.UltimoError = err.Error()
		m.Estado = core.Error
		return err
	}
	if m.terminada {
		return nil
	}
	m.Estado = core.Ejecutando
	if timerEventos && m.Pasos%100 == 0 && !m.EventoActivo {
		if !m.HLE.UIActiva && len(m.HLE.Metodos) > 2 {
			m.HLE.IniciarUIKit()
			m.HLE.UIActiva = true
		}
		if m.HLE.Vista == "" {
			for clase, metodos := range m.Imagen.ObjCMetodos {
				if _, a := metodos["drawView"]; a {
					m.HLE.Vista = clase
					m.HLE.Metodos[clase] = metodos
				} else if _, b := metodos["drawView:"]; b {
					m.HLE.Vista = clase
					m.HLE.Metodos[clase] = metodos
				}
			}
		}
		m.DespacharEventoUI()
	}
	// La llamada nativa síncrona ya devolvió: se restauran registros, banco
	// VFP y banderas antes de ejecutar la instrucción que la provocó.
	if m.llamada != nil && m.Registros.R[15]&^1 == m.llamada.pc {
		if rastreoEventoRestante > 0 {
			fmt.Printf("EVREST paso=%d pc=0x%X llamadaPc=0x%X reg15Nuevo=0x%X\n",
				m.Pasos, m.Registros.R[15], m.llamada.pc, m.llamada.reg[15])
		}
		guardado := m.llamada
		m.Registros.R = guardado.reg
		m.CPU.VF = guardado.vf
		m.Registros.CPSR = guardado.cpsr
		m.CPU.Thumb = guardado.thumb
		m.llamada = nil
	}
	pcAntes := m.Registros.R[15]
	m.prepararImagenFuente(pcAntes)
	if m.ejecutarGanchos(pcAntes) {
		m.Pasos++
		m.HLE.Pasos = m.Pasos // B53: espejo para el derivado de fase del pintor
		m.Estado = core.Ejecutando
		return nil
	}
	if m.Imagen.Modo != "aarch64" {
		if pcAntes == 0xDE90 {
			m.diagDe90++
			m.diagDe90Val = m.Memoria.Leer32(m.Registros.R[5])
		}
		if pcAntes == 0xDED4 {
			m.diagDed4++
			m.diagDed4R2, m.diagDed4R3, m.diagDed4R4 = m.Registros.R[2], m.Registros.R[3], m.Registros.R[4]
		}
		if pcAntes == 0xDED8 {
			m.diagDed8++
		}
		if pcAntes == 0xDEDC {
			m.diagDedc++
		}
	}
	if rastreoEventoRestante > 0 {
		pcMarco, impMarco := uint32(0), uint32(0)
		if n := len(m.pilaMarcos); n > 0 {
			pcMarco, impMarco = m.pilaMarcos[n-1].pc, m.pilaMarcos[n-1].imp
		}
		fmt.Printf("EVPC paso=%d pc=0x%X imp=0x%X eventoActivo=%v marcos=%d topPc=0x%X topImp=0x%X contPc=0x%X\n",
			m.Pasos, m.Registros.R[15], m.eventoImpActual, m.EventoActivo, len(m.pilaMarcos),
			pcMarco, impMarco, m.continuacion.pc)
		rastreoEventoRestante--
	}
	thumbAntes := m.CPU.Thumb
	var err error
	if m.Imagen.Modo == "aarch64" {
		err = m.CPU64.Paso()
		if m.CPU64.Terminada {
			m.terminada = true
		}
	} else {
		err = m.CPU.Paso()
	}
	m.Pasos++
	m.HLE.Pasos = m.Pasos // B53: espejo para el derivado de fase del pintor

	if m.HLE.Sio2Pendiente && !m.EventoActivo {
		m.HLE.Sio2Pendiente = false
		m.HLE.Sio2Listo = true
	}
	if err != nil {
		m.UltimoError = err.Error()
		m.Estado = core.Error
		return err
	}
	if m.metaAuto && !m.metaHecha && m.llamada == nil &&
		m.Memoria.Tamano() > 0x100000 && m.Memoria.Leer32(0xAFFBC) > 0 {
		loc := uint32(0xCB45A4)
		x := math.Float32frombits(m.Memoria.Leer32(loc))
		y := math.Float32frombits(m.Memoria.Leer32(loc + 4))
		if x >= -69 && x <= 69 && y >= -69 && y <= 69 {
			if m.llamarNativoSinEvento(0x9CC8,
				m.Memoria.Leer32(loc), m.Memoria.Leer32(loc+4)) {
				m.metaHecha = true
				m.Diag.Evento("hle", "meta nativa entregada con _level_time activo")
			}
		}
	}
	// El acelerómetro se entrega en un límite de paso, fuera de cualquier
	// evento y de cualquier llamada nativa en curso: la ruta de
	// DespacharEventoUI sólo corre cuando el bucle de la app vuelve al punto
	// de salida, y durante la partida eso ocurre muy pocas veces.
	if acelHLE && !m.EventoActivo && m.llamada == nil && m.HLE.UIActiva &&
		m.HLE.Temporizador != "" && m.Pasos > m.ultimoAcelerometro+pasoEvento &&
		m.Pasos > m.ultimoAcelerometro+10000 {
		// Se entrega en la entrada de sio2PhysicRender, el límite de cuadro
		// que el motor ya considera seguro: inyectarlo a mitad de un paso de
		// física corrompía el estado (la bola saltaba a una posición basura).
		m.ultimoAcelerometro = m.Pasos
		m.DespacharEventoTemporizador()
	}
	// El temporizador HLE entrega el callback de acelerómetro en un límite
	// de paso, con continuación preservada: no se interrumpe ningún marco.
	if timerSafe && m.EventoActivo && m.Registros.R[15] >= 0x3A3C4 && m.Registros.R[15] <= 0x3AAB0 {
		// Dentro de sio2ResourceGet no se entrega: se difiere al próximo
		// límite de paso fuera de esa función.
	} else if timerBxlr && acelAnidado && m.EventoActivo && m.HLE.Temporizador != "" &&
		m.Pasos > m.ultimoTimerBxlr+pasoEvento {
		// bx lr: el epílogo del llamador ya desmontó su marco, así que no
		// hay registros locales vivos que un evento anidado pueda pisar.
		pc := pcAntes &^ 1
		if pc+4 <= m.Memoria.Tamano() {
			palabra := m.Memoria.Leer32(pc)
			if palabra == 0xE12FFF1E || (thumbAntes && palabra&0xFFFF == 0x4770) {
				m.ultimoTimerBxlr = m.Pasos
				m.DespacharEventoTemporizador()
			}
		}
	} else if !timerFrontera && !timerBxlr && (!m.EventoActivo || acelAnidado) && m.HLE.UIActiva && m.HLE.Temporizador != "" {
		// Con timerFisica el callback anidado se entrega al entrar en
		// sio2PhysicRender (0x36D38, marco C++ ya montado), limitado a una
		// vez cada 10k pasos para no repetir la función ni agotar eventos.
		if timerFisica && m.EventoActivo {
			if m.Registros.R[15] == 0x36D38 && m.Pasos > m.ultimoTimerFisica+10000 {
				m.ultimoTimerFisica = m.Pasos
				m.DespacharEventoTemporizador()
			}
		} else if m.Pasos%pasoEvento == 0 {
			m.DespacharEventoTemporizador()
		}
	}
	// Un toque encolado se entrega cuando el bucle no está dentro de un
	// evento, sin anidar marcos sobre el código de la app. Se conserva la
	// fase y el orden (Began/Moved/Ended): templateScreenTouchMove sólo llama
	// a la plantilla con fase 2, que es la que gestiona los botones.
	if touchCola && len(m.colaToques) > 0 && !m.EventoActivo && m.HLE.UIActiva && m.HLE.VistaObjeto != 0 {
		t := m.colaToques[0]
		m.colaToques = m.colaToques[1:]
		m.tocoPendiente = false
		m.colaToqueSel = ""
		// El latch evita entregar dos veces el mismo toque; al drenar uno
		// nuevo debe liberarse o sólo se entregaría el primero de la corrida.
		m.ToquesUIKit = false
		if os.Getenv("IOS_DUMP_TOUCH") != "" {
			fmt.Fprintf(os.Stderr, "TOQUECOLA paso=%d sel=%s x=%v y=%v pendientes=%d\n",
				m.Pasos, t.sel, t.x, t.y, len(m.colaToques))
		}
		if t.bypass {
			// B79: drenado con destino/bypass (la entrega salta el
			// bloque del recognizer y sigue la cadena normal a la
			// vista); sin evento activo (condición de arriba).
			m.colaBypassVista = t.vista
			_ = m.enviarToqueSelector(t.sel, t.x, t.y)
			m.colaBypassVista = 0
		} else {
			_ = m.enviarToqueSelector(t.sel, t.x, t.y)
		}
	}
	// El giroscopio emulado se entrega como lectura de dispositivo en el
	// límite del bucle. Se modela en el campo de velocidad angular del cuerpo
	// usando el mismo puntero que la app emplea para Sphere003. Se intentó la
	// ruta nativa applyTorqueImpulse (0x48DD0) y se descartó por medición:
	// anidar el marco congelaba la bola y dejaba el framebuffer a 0 píxeles.
	if gyroHLE && (m.GiroX != 0 || m.GiroY != 0) && m.llamada == nil && !m.terminada &&
		m.Pasos > m.ultimoImpulso+4096 {
		// El cuerpo se localiza en la lista del nivel: la dirección del heap
		// depende de cuánta memoria haya asignado la app, y con la constante
		// antigua (0xCB4460) el par se aplicaba a otro cuerpo y dejaba la
		// transformación de la bola congelada en un valor basura.
		if _, _, cuerpo, okBola := m.CuerpoBola(); okBola {
			if cuerpo != 0 {
				torque := m.Memoria.Tamano() - 0x500
				m.Memoria.Escribir32(torque, math.Float32bits(m.GiroX))
				m.Memoria.Escribir32(torque+4, math.Float32bits(m.GiroY))
				m.Memoria.Escribir32(torque+8, 0)
				m.Memoria.Escribir32(torque+12, 0)
				// applyTorqueImpulse se resuelve por símbolo: la dirección
				// fija 0x48DD0 era de la v1.3 y en la build iPad apunta a
				// otra función (_consume_data+0xC4), así que el giroscopio
				// no aplicaba par y la bola no adquiría giro en X/Y.
				dirImpulso := uint32(0x48DD0)
				if d, ok := m.Simbolo("__ZN11btRigidBody18applyTorqueImpulseERK9btVector3"); ok {
					dirImpulso = d
				}
				// El código de la app es Thumb: sin el bit 0 el intérprete
				// entra en modo ARM y ejecuta basura.
				dirImpulso |= 1
				if m.llamarNativoSinEvento(dirImpulso, cuerpo, torque) {
					m.ultimoImpulso = m.Pasos
					m.HLE.TorquesGyro++
				}
			}
		}
	}
	if m.terminada {
		m.Estado = core.Listo
	} else {
		m.Estado = core.Pausado
	}
	return nil
}

// AtenderFlujoEventos atiende el estado de terminación y los eventos de ciclo
// de vida: si un evento sigue en curso (aún no volvió a su stub) se le da paso
// en vez de cerrarlo, y si ya volvió se cierra. Devuelve true si despachó un
// evento de ciclo de vida. La usan el bucle Ejecutar y el arnés.
func (m *Maquina) AtenderFlujoEventos() bool {
	if !m.terminada {
		return false
	}
	if m.EventoActivo && !m.EnStubEvento() {
		// El evento sigue en curso (la app tocó el punto de salida antes de
		// volver): se le da paso. Cerrarlo aquí lo dejaba a medias con el
		// marco a medio restaurar.
		m.terminada = false
	} else if m.EventoActivo {
		// Llegó a su punto de retorno: se cierra y se devuelve el control al
		// flujo principal.
		m.FinalizarEvento()
	}
	if !m.EventoActivo && len(m.colaToques) > 0 && m.colaToques[0].bypass {
		// B88: bypass pendiente sin evento activo (p. ej. el moved
		// del tap con cancels=false, que no abre evento propio):
		// con la máquina terminada Paso no corre y su drenado no
		// dispararía nunca; aquí se drena secuencial y se despierta.
		m.drenarToqueBypass()
		if m.EventoActivo {
			return true
		}
	}
	if !m.EventoActivo && len(m.colaToques) > 0 && !m.colaToques[0].bypass {
		// B127: ítem legado encolado antes de quedar terminada
		// (p. ej. el ended de un pan capturado al que un evento
		// ocupado dejó el flujo en terminada): Paso no corre en
		// terminada y su drenado FIFO nunca lo entregaría. Se
		// drena secuencial aquí, espejo del bypass de arriba y
		// del drenado en Paso (mismo reset de latch por ítem,
		// entrega por enviarToqueSelector); el latch global no
		// se toca fuera de este drenado (intención B27 intacta:
		// el idle intercalado sin cola encolada no cierra pans).
		t := m.colaToques[0]
		m.colaToques = m.colaToques[1:]
		m.tocoPendiente = false
		m.colaToqueSel = ""
		m.ToquesUIKit = false
		m.terminada = false
		_ = m.enviarToqueSelector(t.sel, t.x, t.y)
		if m.EventoActivo {
			return true
		}
	}
	// UIKit entrega los eventos de ciclo de vida aunque el flujo de arranque
	// haya vuelto al punto de salida.
	return m.DespacharEventoUI()
}

// Ejecutar ejecuta hasta maxPasos o hasta que la demo llame a SVC salir.
func (m *Maquina) Ejecutar(maxPasos int) error {
	if maxPasos < 0 {
		maxPasos = 0
	}
	for n := 0; n < maxPasos; n++ {
		if m.terminada {
			if m.AtenderFlujoEventos() {
				continue
			}
			return nil
		}
		if err := m.Paso(); err != nil {
			return err
		}
	}
	return nil
}

// tokenScanf extrae el siguiente token de una línea del archivo de nivel.
// Las cadenas del formato sio2 van entre comillas; el resto son números.
func tokenScanf(src string, pos *int) string {
	for *pos < len(src) && (src[*pos] == ' ' || src[*pos] == '\t' || src[*pos] == '\n') {
		*pos++
	}
	if *pos >= len(src) {
		return ""
	}
	if src[*pos] == '"' {
		*pos++
		inicio := *pos
		for *pos < len(src) && src[*pos] != '"' {
			*pos++
		}
		s := src[inicio:*pos]
		if *pos < len(src) {
			*pos++
		}
		return s
	}
	inicio := *pos
	for *pos < len(src) && src[*pos] != ' ' && src[*pos] != '\t' && src[*pos] != '\n' {
		*pos++
	}
	return src[inicio:*pos]
}

// hleStringScanf modela el parser de texto de sio2. La app pasa la línea en
// r0, el formato en r1 y los punteros de destino en r2, r3 y la pila. Sin
// esta semántica cámara, materiales e índices quedaban a cero.
// indicesDeObjeto extrae las líneas i(n a b c) del miembro object/<nombre>
// del ZIP del nivel. Cachea el resultado para no descomprimir en cada grupo.
func (m *Maquina) indicesDeObjeto(nombre string) []uint16 {
	if v, ok := m.IndicesCache[nombre]; ok {
		return v
	}
	var resultado []uint16
	for _, ruta := range m.rutasRecursos() {
		datos := m.Recursos[ruta]
		if !strings.HasSuffix(ruta, ".sio2") {
			continue
		}
		zr, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
		if err != nil {
			continue
		}
		miembro := nombre
		if !strings.HasPrefix(miembro, "object/") {
			miembro = "object/" + miembro
		}
		for _, f := range zr.File {
			if f.Name != miembro {
				continue
			}
			if f.UncompressedSize64 > limiteEntradaSIO2 {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				break
			}
			var buf bytes.Buffer
			// Como en jpegDelNivel (E9), el tamaño declarado por el ZIP no
			// basta: acotar la lectura real y comprobar el exceso y el error
			// de inflate. Una entrada hostil se omite sin reservar memoria
			// desbocada ni devolver índices parciales.
			_, err = buf.ReadFrom(io.LimitReader(rc, limiteEntradaSIO2+1))
			_ = rc.Close()
			if err != nil || buf.Len() > limiteEntradaSIO2 {
				continue
			}
			for _, linea := range strings.Split(buf.String(), "\n") {
				linea = strings.TrimSpace(linea)
				if !strings.HasPrefix(linea, "i(") || !strings.Contains(linea, ")") {
					continue
				}
				contenido := linea[2:strings.IndexByte(linea, ')')]
				campos := strings.Fields(contenido)
				if len(campos) < 2 {
					continue
				}
				for _, campo := range campos[1:] {
					if v, err := strconv.Atoi(campo); err == nil && v >= 0 && v <= 65535 {
						resultado = append(resultado, uint16(v))
					}
				}
			}
			break
		}
		if len(resultado) > 0 {
			break
		}
	}
	m.IndicesCache[nombre] = resultado
	return resultado
}

// hleVertexGroup materializa n_ind/ind antes de que sio2VertexGroupGenId
// suba el buffer GL_ELEMENT_ARRAY_BUFFER. El prólogo original se emula para
// preservar el marco del llamador.
func (m *Maquina) hleVertexGroup() {
	sp := m.Registros.R[13]
	m.Memoria.Escribir32(sp-4, m.Registros.R[14])
	m.Memoria.Escribir32(sp-8, m.Registros.R[7])
	m.Memoria.Escribir32(sp-12, m.Registros.R[5])
	m.Memoria.Escribir32(sp-16, m.Registros.R[4])
	m.Registros.R[13] = sp - 16
	m.Registros.R[7] = m.Registros.R[13] + 8

	vg := m.Registros.R[0]
	sio2 := m.Memoria.Leer32(0xBDBD0)
	recurso := m.Memoria.Leer32(sio2 + 0x1C0)
	obj := m.Memoria.Leer32(recurso + 0x1C8)
	if obj == 0 && recurso != 0 {
		tabla := m.Memoria.Leer32(recurso + 0x88)
		n := m.Memoria.Leer32(recurso + 0x84)
		for i := uint32(0); i < n && i < 4096; i++ {
			candidato := m.Memoria.Leer32(tabla + i*4)
			if candidato == 0 {
				continue
			}
			count := m.Memoria.Leer32(candidato + 0xFC)
			grupos := m.Memoria.Leer32(candidato + 0x100)
			for j := uint32(0); j < count && j < 64; j++ {
				if m.Memoria.Leer32(grupos+j*4) == vg {
					obj = candidato
					break
				}
			}
			if obj != 0 {
				break
			}
		}
	}
	if vg != 0 && obj != 0 {
		nombre := m.leerCadena(obj)
		indices := m.indicesDeObjeto(nombre)
		if len(indices) > 0 {
			dir := m.IndicesSiguiente
			for k, v := range indices {
				m.Memoria.Escribir8(dir+uint32(k*2), byte(v))
				m.Memoria.Escribir8(dir+uint32(k*2)+1, byte(v>>8))
			}
			m.IndicesSiguiente += uint32(len(indices)*2+3) &^ 3
			m.Memoria.Escribir32(vg+0x48, uint32(len(indices)))
			m.Memoria.Escribir32(vg+0x4C, dir)
		}
	}
}

// repararIndicesIPad reconstruye el buffer de índices que la build iPad no
// llega a generar: los vértices y sus UV sí se suben, pero el id de
// GL_ELEMENT_ARRAY_BUFFER queda a 0 y el buffer contiene bytes del montón.
// Los índices se toman del mismo objeto del nivel, igual que hace el HLE de
// la build anterior.
func (m *Maquina) repararIndicesIPad() {
	id := m.HLE.VBOActual
	indiceID := m.HLE.VBOIndice
	count := m.Registros.R[1]
	datos, ok := m.HLE.VBODatos[indiceID]
	if count == 0 || count > 1<<16 {
		return
	}
	longitudOriginal := len(datos)
	if !ok || uint64(longitudOriginal) < uint64(count)*2 {
		datos = make([]byte, count*2)
	}
	primero := uint32(0)
	segundo := uint32(0)
	if len(datos) >= 4 {
		primero = uint32(binary.LittleEndian.Uint16(datos))
		segundo = uint32(binary.LittleEndian.Uint16(datos[2:]))
	}
	sio2 := m.Memoria.Leer32(0x8FE8C)
	if uint64(longitudOriginal) >= uint64(count)*2 && (primero != 0 || segundo != 0) &&
		primero < 4096 && segundo < 4096 &&
		uint64(primero)*8+8 <= uint64(len(m.HLE.VBODatos[id])) {
		return // índices plausibles: no tocar
	}
	if sio2 == 0 || uint64(sio2)+0x1C4 > uint64(m.Memoria.Tamano()) {
		return
	}
	recurso := m.Memoria.Leer32(sio2 + 0x1C0)
	if recurso == 0 || uint64(recurso)+0x8C > uint64(m.Memoria.Tamano()) {
		return
	}
	tabla := m.Memoria.Leer32(recurso + 0x88)
	n := m.Memoria.Leer32(recurso + 0x84)
	if tabla == 0 || n == 0 || n > 4096 {
		return
	}
	for i := uint32(0); i < n; i++ {
		obj := m.Memoria.Leer32(tabla + i*4)
		if obj == 0 || uint64(obj)+0x110 > uint64(m.Memoria.Tamano()) {
			continue
		}
		indices := m.indicesDeObjeto(m.leerCadena(obj))
		base := m.HLE.PrimerBufferObjeto
		objetivo := uint32(0)
		if base != 0 && id >= base {
			if (id-base)%2 == 0 {
				objetivo = (id - base) / 2
			} else {
				objetivo = (id - base - 1) / 2
			}
		}
		if base == 0 || i != objetivo {
			continue
		}
		if len(indices) == 0 {
			continue
		}
		for k := uint32(0); k < count && k < uint32(len(indices)); k++ {
			binary.LittleEndian.PutUint16(datos[k*2:], uint16(indices[k]))
		}
		m.HLE.VBODatos[indiceID] = datos
		return
	}
}

func (m *Maquina) hleStringScanf() {
	src := m.leerCadena(m.Registros.R[0])
	formato := m.leerCadena(m.Registros.R[1])
	dst := []uint32{m.Registros.R[2], m.Registros.R[3]}
	for i := uint32(0); i < 4; i++ {
		dst = append(dst, m.Memoria.Leer32(m.Registros.R[13]+i*4))
	}
	if depurarScanf && strings.Contains(src, "u0(") {
		fmt.Fprintf(os.Stderr, "SCANFU0 paso=%d fmt=%q src=%q dst0=0x%X lr=0x%X\n", m.Pasos, formato, src, dst[0], m.Registros.R[14])
	}
	if depurarScanf && m.Pasos > 17350000 && m.Pasos < 17353000 {
		fmt.Fprintf(os.Stderr, "SCANFALL paso=%d fmt=%q src=%q dst0=0x%X\n", m.Pasos, formato, src, dst[0])
	}
	if depurarScanf && strings.Contains(formato, "%s") {
		fmt.Fprintf(os.Stderr, "SCANF paso=%d src=%q fmt=%q dst=[0x%X,0x%X,0x%X,0x%X,0x%X,0x%X] lr=0x%X\n",
			m.Pasos, src, formato, dst[0], dst[1], dst[2], dst[3], dst[4], dst[5], m.Registros.R[14])
	}
	pos := 0
	k := 0
	for i := 0; i < len(formato); i++ {
		if formato[i] != '%' || i+1 >= len(formato) {
			continue
		}
		i++
		inicio := pos
		token := tokenScanf(src, &pos)
		if token == "" || k >= len(dst) || dst[k] == 0 {
			continue
		}
		if scanfInplace && formato[i] == 'f' {
			if v, err := strconv.ParseFloat(token, 32); err == nil {
				bits := math.Float32bits(float32(v))
				dirFuente := m.Registros.R[0] + uint32(inicio)
				m.Memoria.Escribir32(dirFuente, bits)
				for j := 4; j < len(token); j++ {
					m.Memoria.Escribir8(dirFuente+uint32(j), 0)
				}
			}
		}
		switch formato[i] {
		case 's':
			if scanfPoolPtr && dst[k] >= 0x4120000 && dst[k] < 0x4140000 {
				dir := m.Memoria.Tamano() - scanfPool
				scanfPool += 0x40
				for j := 0; j < len(token); j++ {
					m.Memoria.Escribir8(dir+uint32(j), token[j])
				}
				m.Memoria.Escribir8(dir+uint32(len(token)), 0)
				m.Memoria.Escribir32(dst[k], dir)
				break
			}
			for j := 0; j < len(token); j++ {
				m.Memoria.Escribir8(dst[k]+uint32(j), token[j])
			}
			m.Memoria.Escribir8(dst[k]+uint32(len(token)), 0)
		case 'f':
			if v, err := strconv.ParseFloat(token, 32); err == nil {
				m.Memoria.Escribir32(dst[k], math.Float32bits(float32(v)))
			}
		case 'd', 'i', 'u':
			if v, err := strconv.ParseInt(token, 10, 32); err == nil {
				m.Memoria.Escribir32(dst[k], uint32(v))
			}
		}
		k++
	}
	m.Registros.R[0] = uint32(k)
}

// registrarSVC cuenta el servicio y guarda su número en la cola acotada.
// Las corridas largas acumulaban millones de entradas vivas y el GC se volvía
// cuadrático respecto de los pasos; los consumidores sólo miran la cola.
func (m *Maquina) registrarSVC(numero uint32) {
	m.SVCTotal++
	m.SVCs = append(m.SVCs, numero)
	if len(m.SVCs) > 8192 {
		m.SVCs = append(m.SVCs[:0], m.SVCs[len(m.SVCs)-1024:]...)
	}
}

// registrarMensaje guarda un mensaje de diagnóstico con el mismo criterio de
// cola acotada que los SVC.
func (m *Maquina) registrarMensaje(texto string) {
	m.Mensajes = append(m.Mensajes, texto)
	if len(m.Mensajes) > 4096 {
		m.Mensajes = append(m.Mensajes[:0], m.Mensajes[len(m.Mensajes)-1024:]...)
	}
}

// ResumenMemoria devuelve un resumen compacto del estado acumulado, para
// diagnosticar caídas de ritmo en corridas largas (estructuras que crecen).
func (m *Maquina) ResumenMemoria() string {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	// Objetos del nivel actual y cuántos tienen cuerpo físico: si crecen con
	// el tiempo, el coste de stepSimulation crece y explica la caída de ritmo.
	s := m.Memoria.Leer32(0xBDBD0)
	if m.buildIPad() {
		s = m.Memoria.Leer32(0x8FE8C)
	}
	nivel, n, conFisica := uint32(0), uint32(0), 0
	if s != 0 {
		nivel = m.Memoria.Leer32(s + 0x1C0)
	}
	if nivel != 0 {
		n = m.Memoria.Leer32(nivel + 0x84)
		lista := m.Memoria.Leer32(nivel + 0x88)
		for k := uint32(0); k < n && k < 8192; k++ {
			o := m.Memoria.Leer32(lista + k*4)
			if o != 0 && m.Memoria.Leer32(o+0x110) != 0 {
				conFisica++
			}
		}
	}
	texBytes := 0
	for _, datos := range m.HLE.Texturas {
		texBytes += len(datos)
	}
	vboBytes := 0
	for _, datos := range m.HLE.VBODatos {
		vboBytes += len(datos)
	}
	return fmt.Sprintf("heapMapa=%d heapBloques=%d instancias=%d objetos=%d botones=%d defaults=%d svcs=%d mensajes=%d llamadasHLE=%d marcos=%d temporizadores=%d objetosNivel=%d conFisica=%d texturas=%d texMB=%d vboMB=%d heapGoMB=%d gc=%d",
		len(m.heapMapa), len(m.heapBloques), len(m.HLE.Instancias), len(m.HLE.Objetos),
		len(m.HLE.Botones), len(m.HLE.Defaults), len(m.SVCs), len(m.Mensajes),
		len(m.HLE.Llamadas), len(m.Marcos), len(m.HLE.Temporizadores), n, conFisica,
		len(m.HLE.Texturas), texBytes>>20, vboBytes>>20, ms.HeapAlloc>>20, ms.NumGC)
}

func (m *Maquina) atenderSVC(numero uint32) {
	if numero == svcVertexGroup {
		m.hleVertexGroup()
		return
	}
	if numero == svcOvInfo {
		// vorbis_info sintético: la app lee canales en +4 y tasa en +8.
		dir := m.Memoria.Tamano() - 0x180
		m.Memoria.Escribir32(dir, 0)
		m.Memoria.Escribir32(dir+4, 1)
		m.Memoria.Escribir32(dir+8, 44100)
		m.Registros.R[0] = dir
		return
	}
	if numero == svcScanf {
		m.hleStringScanf()
		return
	}
	if numero == svcElapsed {
		// Reloj HLE para sio2GetElapsedTime: milisegundos transcurridos
		// según el avance del intérprete o el reloj por cuadros.
		m.Registros.R[0] = m.msTranscurridos()
		return
	}
	if numero == svcRunLoop {
		// Re-entrada del run loop tras el retorno de un evento.
		if m.DespacharEventoUI() {
			m.CPU.SaltoSVC = m.Registros.R[15]
		} else {
			m.Registros.R[14] = m.lrArranque
			m.terminada = true
		}
		return
	}
	if numero == svcSwap {
		ventana := m.Registros.R[0]
		if relojCuadros {
			m.cuadros++
		}
		if uint64(ventana)+0x30 <= uint64(m.Memoria.Tamano()) {
			ahora := m.msTranscurridos()
			anterior := m.Memoria.Leer32(ventana + 0x24)
			m.Memoria.Escribir32(ventana+0x20, ahora)
			if anterior != 0 {
				// sio2WindowSwapBuffers calcula el delta entre lecturas de
				// sio2GetElapsedTime y lo guarda como float en +0x30;
				// templateRender lo resta de _splash_time. El HLE sólo
				// escribía +0x20, dejando el delta a cero para siempre.
				// La app compara el delta con segundos (objetivo 0.02,
				// máximo 0.333333), así que se guarda en segundos.
				delta := float32(ahora-anterior) / 1000
				if delta < 0.001 {
					delta = 0.001
				}
				bits := math.Float32bits(delta)
				m.Memoria.Escribir32(ventana+0x30, bits)
				m.Memoria.Escribir32(ventana+0x34, bits)
			}
			m.Memoria.Escribir32(ventana+0x24, ahora)
		}
		m.Registros.R[0] = 0
		return
	}
	if numero == svcStringCmp {
		a, b := m.Registros.R[0], m.Registros.R[1]
		resultado := uint32(0)
		tope := m.Memoria.Tamano()
		for k := uint32(0); k < 4096; k++ {
			if uint64(a)+uint64(k) >= uint64(tope) || uint64(b)+uint64(k) >= uint64(tope) {
				resultado = 1
				break
			}
			va, vb := m.Memoria.Leer8(a+k), m.Memoria.Leer8(b+k)
			if va != vb {
				resultado = 1
				break
			}
			if va == 0 {
				break
			}
		}
		m.Registros.R[0] = resultado
		return
	}
	if numero == svcDistancia {
		cam, vec := m.Registros.R[0], m.Registros.R[1]
		var x, y, z, cx, cy, cz float32
		if uint64(vec)+12 <= uint64(m.Memoria.Tamano()) {
			x = math.Float32frombits(m.Memoria.Leer32(vec))
			y = math.Float32frombits(m.Memoria.Leer32(vec + 4))
			z = math.Float32frombits(m.Memoria.Leer32(vec + 8))
		}
		if mv := m.Memoria.Leer32(cam + 0xB0); uint64(mv)+60 <= uint64(m.Memoria.Tamano()) {
			cx = math.Float32frombits(m.Memoria.Leer32(mv + 12))
			cy = math.Float32frombits(m.Memoria.Leer32(mv + 13))
			cz = math.Float32frombits(m.Memoria.Leer32(mv + 14))
		}
		dx, dy, dz := x-cx, y-cy, z-cz
		dist := math.Sqrt(float64(dx*dx + dy*dy + dz*dz))
		if dist <= 0 {
			dist = 1
		}
		m.Registros.R[0] = math.Float32bits(float32(dist))
		return
	}
	if numero == svcQuatMul {
		dst, a, b := m.Registros.R[0], m.Registros.R[1], m.Registros.R[2]
		leer := func(dir uint32, k uint32) float64 {
			if uint64(dir)+uint64(k)*4+4 > uint64(m.Memoria.Tamano()) {
				return 0
			}
			return float64(math.Float32frombits(m.Memoria.Leer32(dir + k*4)))
		}
		ax, ay, az, aw := leer(a, 0), leer(a, 4), leer(a, 8), leer(a, 12)
		bx, by, bz, bw := leer(b, 0), leer(b, 4), leer(b, 8), leer(b, 12)
		x := aw*bx + ax*bw + ay*bz - az*by
		y := aw*by - ax*bz + ay*bw + az*bx
		z := aw*bz + ax*by - ay*bx + az*bw
		w := aw*bw - ax*bx - ay*by - az*bz
		for k, v := range []float64{x, y, z, w} {
			if uint64(dst)+uint64(k)*4+4 <= uint64(m.Memoria.Tamano()) {
				m.Memoria.Escribir32(dst+uint32(k)*4, math.Float32bits(float32(v)))
			}
		}
		return
	}
	if numero == svcFopenDirect {
		// Callback de zlib: (opaque, filename, mode). El wrapper original
		// reordenaba a fopen(filename, mode); R2 es el nombre.
		m.Registros.R[0] = m.Registros.R[1]
		m.Registros.R[1] = 1
		m.fopenHLE()
		return
	}
	if m.Memoria.Tamano() > 0x110000 {
		// El juego vuelve al menú entre cuadros; el entorno no entrega
		// toques, así que se mantiene el estado de partida.
		m.Memoria.Escribir32(0xAFF70, 0)
		if usarThumbPadForzado {
			m.Memoria.Escribir32(0xAFFE0, 1)
		}
		if fisicaForzada {
			m.Memoria.Escribir32(0xAFF64, 0)
		}
	}
	m.registrarSVC(numero)
	// Los SVC del rango dyld son trampolinas enlazadas: se resuelve el
	// símbolo por su número y se despacha por nombre.
	if numero >= core.SvcDyldBase {
		simbolo, ok := m.Trampolinas[numero]
		if !ok {
			m.Diag.Evento("dyld", fmt.Sprintf("svc #%d sin trampolina", numero))
			return
		}
		// Si la trampolina se alcanzó con BLX, la función HLE debe restaurar
		// el LR del llamador como haría su prólogo/epílogo real. Se guarda
		// primero el LR que puso el BLX: para un servicio HLE sintético es
		// la dirección de vuelta real; para un IMP real se conserva el
		// eventoRetorno para que el IMP cierre el evento al hacer `bx lr`.
		retornoBLX := m.Registros.R[14]
		huboBLX := m.CPU.PorBLX
		if huboBLX {
			if m.CPU.PorTail {
				m.Registros.R[14] = m.CPU.LRBase // marco anterior al BLX
				m.CPU.PilaLR = nil
			} else if n := len(m.CPU.PilaLR); n > 0 {
				m.Registros.R[14] = m.CPU.PilaLR[n-1]
				m.CPU.PilaLR = m.CPU.PilaLR[:n-1]
			}
			m.CPU.PorBLX = false
			m.CPU.PorTail = false
		}
		mensaje, ok := m.MensajesSVC[numero]
		if !ok {
			mensaje = fmt.Sprintf("svc #%d -> %s", numero, simbolo)
		}
		m.Diag.Evento("hle", mensaje)
		if restranceSVC && strings.Contains(simbolo, "sio2Resource") {
			sio2 := m.Memoria.Leer32(0x8FE8C)
			campo := uint32(0)
			if sio2 != 0 && uint64(sio2)+0x1C4 <= uint64(m.Memoria.Tamano()) {
				campo = m.Memoria.Leer32(sio2 + 0x1C0)
			}
			fmt.Fprintf(os.Stderr, "SVC-RES paso=%d %s r0=0x%X r1=0x%X r2=0x%X lr=0x%X sio2=0x%X +1C0=0x%X\n",
				m.Pasos, simbolo, m.Registros.R[0], m.Registros.R[1], m.Registros.R[2],
				m.Registros.R[14], sio2, campo)
		}
		if err := m.Llamar(simbolo); err != nil {
			m.Diag.Evento("dyld", err.Error())
		}
		if fopenChkSVC && simbolo == "_fopen" {
			fmt.Fprintf(os.Stderr, "FOPENSVC salto=0x%X lr=0x%X r0=0x%X thumb=%v\n",
				m.SaltoObjC, m.Registros.R[14], m.Registros.R[0], m.CPU.Thumb)
		}
		if m.SaltoObjC != 0 {
			// El IMP puede estar en A32 o Thumb según su bit 0; el estado
			// debe seguir al destino, no al trampolín SVC que lo invocó.
			m.CPU.Thumb = m.SaltoObjC&1 != 0
			m.CPU.SaltoSVC = m.SaltoObjC
			// El IMP debe volver a la instrucción siguiente al BLX que lo
			// invocó; el ajuste de PilaLR sólo aplica a servicios HLE.
			if huboBLX && retornoBLX != 0 {
				m.Registros.R[14] = retornoBLX
			}
			m.SaltoObjC = 0
		} else if huboBLX && retornoBLX&^1 > 0x4100 &&
			retornoBLX&^1 != m.eventoRetorno&^1 {
			// Servicio resuelto por HLE sin IMP dentro de código real del
			// IPA: el `bx lr` de la trampolina debe volver al llamador.
			// En los stubs sintéticos (0x4000) se conserva eventoRetorno:
			// es el mecanismo con el que el HLE cierra sus propios eventos.
			m.Registros.R[14] = retornoBLX
		}
		return
	}
	switch numero {
	case SvcSalir:
		m.terminada = true
		// El svc #0 del stub sintético marca la vuelta al run loop de UIKit.
		// Si el PC avanzara al siguiente `bx lr` con un LR de otro marco,
		// el intérprete caería en la cabecera del Mach-O. Se mantiene en el
		// stub hasta que se despache el siguiente evento.
		if m.Registros.R[15] >= m.Memoria.Tamano()-0x100 {
			m.CPU.SaltoSVC = m.Registros.R[15]
		}
	case SvcEscribir:
		dir := m.Registros.R[0]
		longitud := m.Registros.R[1]
		if longitud > 4096 || dir+longitud > m.Memoria.Tamano() {
			m.Diag.Evento("hle", "svc #1: rango de mensaje inválido")
			return
		}
		var texto strings.Builder
		for k := uint32(0); k < longitud; k++ {
			texto.WriteByte(m.Memoria.Leer8(dir + k))
		}
		mensaje := texto.String()
		m.registrarMensaje(mensaje)
		m.Diag.Evento("hle", "demo: "+mensaje)
	case SvcRendir:
		// El modelo es mono-hilo cooperativo: ceder es un NOP observado.
	case SvcTick:
		m.Registros.R[0] = uint32(m.Pasos)
		m.Diag.Evento("hle", fmt.Sprintf("tick=%d", m.Pasos))
	case SvcCopiar:
		dst, src, longitud := m.Registros.R[0], m.Registros.R[1], m.Registros.R[2]
		if longitud > 4096 || dst+longitud > m.Memoria.Tamano() || src+longitud > m.Memoria.Tamano() {
			m.Diag.Evento("hle", "svc #4: rango de copia inválido")
			return
		}
		for k := uint32(0); k < longitud; k++ {
			m.Memoria.Escribir8(dst+k, m.Memoria.Leer8(src+k))
		}
		m.Diag.Evento("hle", fmt.Sprintf("copiados %d bytes de 0x%X a 0x%X", longitud, src, dst))
	case SvcMarco:
		indice := m.Registros.R[0]
		if indice >= uint32(len(nombresMarcos)) {
			m.Diag.Evento("hle", fmt.Sprintf("svc #5: framework %d desconocido", indice))
			return
		}
		nombre := nombresMarcos[indice]
		estados := []string{"diferido", "activo", "pendiente"}
		estado := "activo"
		if m.Registros.R[1] < uint32(len(estados)) {
			estado = estados[m.Registros.R[1]]
		}
		m.Marcos[nombre] = estado
		m.Diag.Evento("hle", "framework "+nombre+" = "+estado)
	case SvcNSLog:
		_ = m.Llamar("_NSLog")
	case SvcObjcMsgSend:
		_ = m.Llamar("_objc_msgSend")
	case SvcMalloc:
		_ = m.Llamar("_malloc")
	case SvcFree:
		_ = m.Llamar("_free")
	case SvcUIApplicationMain:
		_ = m.Llamar("_UIApplicationMain")
	case SvcEventoFin:
		desdeStub := m.EnStubEvento()
		saltoPrevio := m.CPU.SaltoSVC
		m.FinalizarEvento()
		if desdeStub && m.EventoActivo && m.Registros.R[15] != saltoPrevio {
			// B80: solo cuando el svc del stub corre en el intérprete:
			// su avance secuencial pisaría el PC del evento que el
			// drenado bypass (FinalizarEvento) acaba de arrancar; se
			// cede el control al destino con SaltoSVC, como al IMP
			// de un msgSend (interprete.go OperacionSVC). Fuera del
			// stub (llamadas directas del arnés) no se toca. En modo
			// scopes FinalizarEvento ya fijó SaltoSVC=marco.pc antes
			// de drenar (condición B80): manda el destino nuevo si
			// difiere del SaltoSVC previo a finalizar.
			m.CPU.SaltoSVC = m.Registros.R[15]
		}
	default:
		m.Diag.Evento("hle", fmt.Sprintf("svc #%d sin manejador", numero))
	}
}

// Volcar devuelve una copia de n bytes a partir de dir (ceros fuera de rango).
func (m *Maquina) Volcar(dir, n uint32) []byte {
	resultado := make([]byte, n)
	for k := uint32(0); k < n; k++ {
		resultado[k] = m.Memoria.Leer8(dir + k)
	}
	return resultado
}

// Desensamblar muestra lo que se ejecutaría en dir con el modo actual.
func (m *Maquina) Desensamblar(dir uint32) string {
	if m.Memoria.Tamano()-dir < 4 {
		return "fuera de rango"
	}
	if m.CPU.Thumb {
		return cpu.Desensamblar(uint32(m.Memoria.Leer16(dir)), true)
	}
	return cpu.Desensamblar(m.Memoria.Leer32(dir), false)
}

// Simbolo resuelve un nombre de la tabla de la demo.
func (m *Maquina) Simbolo(nombre string) (uint32, bool) {
	if m.Imagen == nil {
		return 0, false
	}
	dir, ok := m.Imagen.Simbolos[nombre]
	return dir, ok
}

// LeerSimbolo devuelve la palabra de memoria asociada a un símbolo.
func (m *Maquina) LeerSimbolo(nombre string) (uint32, bool) {
	dir, ok := m.Simbolo(nombre)
	if !ok {
		return 0, false
	}
	return m.Memoria.Leer32(dir), true
}

func nombreEstado(estado core.Estado) string {
	switch estado {
	case core.Apagado:
		return "apagado"
	case core.Listo:
		return "listo"
	case core.Cargando:
		return "cargando"
	case core.Ejecutando:
		return "ejecutando"
	case core.Pausado:
		return "pausado"
	case core.Error:
		return "error"
	default:
		return "desconocido"
	}
}

// colaUint32 devuelve una copia de los últimos n elementos.
func colaUint32(v []uint32, n int) []uint32 {
	if len(v) > n {
		v = v[len(v)-n:]
	}
	return append([]uint32(nil), v...)
}

// colaStrings devuelve una copia de los últimos n elementos.
func colaStrings(v []string, n int) []string {
	if len(v) > n {
		v = v[len(v)-n:]
	}
	return append([]string(nil), v...)
}

func banderas(cpsr uint32) string {
	var b strings.Builder
	for _, f := range []struct {
		nombre string
		bit    uint32
	}{{"N", cpu.FlagN}, {"Z", cpu.FlagZ}, {"C", cpu.FlagC}, {"V", cpu.FlagV}} {
		if cpsr&f.bit != 0 {
			b.WriteString(f.nombre)
		} else {
			b.WriteString(strings.ToLower(f.nombre))
		}
	}
	return b.String()
}

// Instantanea captura el estado observable en un único valor serializable.
func (m *Maquina) Instantanea() Instantanea {
	// Las métricas del framebuffer se calculan bajo demanda: la instantánea
	// es el punto donde la UI y el arnés las observan.
	m.HLE.SincronizarTrama()
	snap := Instantanea{
		Estado:        nombreEstado(m.Estado),
		Modo:          "a32",
		Pasos:         m.Pasos,
		Cargas:        m.Cargas,
		PC:            fmt.Sprintf("%08X", m.Registros.R[15]),
		CPSR:          fmt.Sprintf("%08X", m.Registros.CPSR),
		Banderas:      banderas(m.Registros.CPSR),
		Simbolos:      make(map[string]string),
		Desensamblado: m.Desensamblar(m.Registros.R[15] &^ 1),
		// La instantánea es por interacción: copiar y serializar los más de
		// 90.000 SVC acumulados costaba ~130 ms por llamada. La UI sólo
		// necesita los últimos; el arnés usa m.SVCs directamente.
		SVCs:      colaUint32(m.SVCs, 64),
		Mensajes:  colaStrings(m.Mensajes, 64),
		Marcos:    make(map[string]string, len(m.Marcos)),
		Error:     m.UltimoError,
		Terminada: m.terminada,
	}
	if m.CPU.Thumb {
		snap.Modo = "thumb16"
	}
	for i, valor := range m.Registros.R {
		snap.Registros[i] = fmt.Sprintf("%08X", valor)
	}
	if m.Imagen != nil && m.Imagen.Modo == "aarch64" {
		snap.Modo = "aarch64"
		snap.PC64 = fmt.Sprintf("%016X", m.CPU64.Reg.PC)
		for i, valor := range m.CPU64.Reg.R {
			snap.Registros64[i] = fmt.Sprintf("%016X", valor)
		}
		snap.Desensamblado = fmt.Sprintf("aarch64 pc=%s", snap.PC64)
	}
	if m.Imagen != nil {
		if m.cacheSimbolos == nil || m.cacheImagen != m.Imagen {
			m.cacheSimbolos = make(map[string]string, len(m.Imagen.Simbolos))
			for nombre, dir := range m.Imagen.Simbolos {
				m.cacheSimbolos[nombre] = fmt.Sprintf("%08X", dir)
			}
			// Con el IPA real hay miles de símbolos y la instantánea por
			// interacción se iba a ~240 KB sólo por este mapa. Se conserva
			// un subconjunto determinista (primeros 64 + los que usan la UI
			// y las pruebas) cuando el mapa es grande.
			if len(m.cacheSimbolos) > 512 {
				claves := make([]string, 0, len(m.cacheSimbolos))
				for k := range m.cacheSimbolos {
					claves = append(claves, k)
				}
				sort.Strings(claves)
				corto := make(map[string]string, 72)
				for _, k := range claves[:64] {
					corto[k] = m.cacheSimbolos[k]
				}
				for _, k := range []string{"entrada", "bucle", "fin", "resultado"} {
					if v, ok := m.cacheSimbolos[k]; ok {
						corto[k] = v
					}
				}
				m.cacheSimbolos = corto
			}
		}
		m.cacheImagen = m.Imagen
		snap.Simbolos = m.cacheSimbolos
	}
	for nombre, estado := range m.Marcos {
		snap.Marcos[nombre] = estado
	}
	snap.Resoluciones = append([]loader.ResolucionDyld(nil), m.Resoluciones...)
	snap.Dependencias = append([]loader.ResolucionDyld(nil), m.Dependencias...)
	for _, resolucion := range snap.Resoluciones {
		if resolucion.Resuelta {
			snap.Resueltas++
		}
	}
	if m.cacheStubs == nil || len(m.cacheStubs) != len(m.StubDirs) {
		m.cacheStubs = make(map[string]string, len(m.StubDirs))
		for simbolo, dir := range m.StubDirs {
			m.cacheStubs[simbolo] = fmt.Sprintf("%08X", dir)
		}
	}
	snap.DyldStubs = m.cacheStubs
	// snap.HLE se omite a propósito: embebe todos los mapas del HLE y
	// hinchaba la instantánea a ~1,9 MB por interacción. La UI no lo usa.
	// Si la app limpió el framebuffer justo después de dibujar, se informa
	// del último cuadro presentado (el que el usuario vería en pantalla).
	if m.HLE.Pixeles == 0 && m.HLE.UltimosPixeles > 0 {
		snap.TramaHash = m.HLE.UltimoTramaHash
		snap.Pixeles = m.HLE.UltimosPixeles
	} else {
		snap.TramaHash = m.HLE.TramaHash
		snap.Pixeles = m.HLE.Pixeles
	}
	snap.Toques = m.ToquesEntregados
	if m.Memoria != nil && m.Memoria.Tamano() > 0x901A8 {
		// Estado del thumb-pad y tabla de widgets SIO2: mismos datos que las
		// sondas PAD/WIDGET/WIDGETS7 del arnés, expuestos para confirmar el
		// rectángulo visible del pad desde la UI.
		fl := func(dir uint32) float32 { return math.Float32frombits(m.Memoria.Leer32(dir)) }
		pad := &PadWidget{
			Uso:  m.Memoria.Leer32(0x8FF10),
			X:    fl(0x90184),
			Y:    fl(0x90188),
			Vela: fl(0x9018C),
			Turn: fl(0x90190),
		}
		plausible := func(d uint32) bool { return d >= 0x1000 && d < m.Memoria.Tamano()-0x100 }
		offs := [8]uint32{0x20, 0x24, 0x28, 0x2C, 0x30, 0x40, 0x70, 0x74}
		leerWidget := func(dir uint32) *WidgetVista {
			w := m.Memoria.Leer32(dir)
			if !plausible(w) {
				return nil
			}
			v := &WidgetVista{Objeto: w}
			if p := m.Memoria.Leer32(w + 0x40); plausible(p) {
				v.P = p
				if v0 := m.Memoria.Leer32(p); plausible(v0) {
					for k := 0; k < 4; k++ {
						v.V0[k] = math.Float32frombits(m.Memoria.Leer32(v0 + uint32(k*4)))
					}
				}
				if q := m.Memoria.Leer32(p + 8); plausible(q) {
					v.Q = q
					for k := 0; k < 4; k++ {
						v.QV[k] = math.Float32frombits(m.Memoria.Leer32(q + uint32(k*4)))
					}
				}
			}
			for j, off := range offs {
				v.Campos[j] = m.Memoria.Leer32(w + off)
			}
			v.Crudo = make([]uint32, 32)
			for k := uint32(0); k < 32; k++ {
				v.Crudo[k] = m.Memoria.Leer32(w + k*4)
			}
			// Objeto hijo (+0x60) y referencia estática (+0x70): ahí puede vivir
			// el template callback del widget.
			if h := m.Memoria.Leer32(w + 0x60); plausible(h) {
				v.Hijo = make([]uint32, 64)
				for k := uint32(0); k < 64; k++ {
					v.Hijo[k] = m.Memoria.Leer32(h + k*4)
				}
			}
			if est := m.Memoria.Leer32(w + 0x70); plausible(est) {
				v.Estatico = make([]uint32, 32)
				for k := uint32(0); k < 32; k++ {
					v.Estatico[k] = m.Memoria.Leer32(est + k*4)
				}
			}
			return v
		}
		if w := m.Memoria.Leer32(0x901A4); plausible(w) {
			pad.Objeto = w
			if p := m.Memoria.Leer32(w + 0x40); plausible(p) {
				pad.P = p
				if q := m.Memoria.Leer32(p + 8); plausible(q) {
					pad.Q = q
					for k := 0; k < 4; k++ {
						pad.QV[k] = math.Float32frombits(m.Memoria.Leer32(q + uint32(k*4)))
					}
				}
			}
		}
		pad.Menu = leerWidget(0x901C4)
		pad.Splash = leerWidget(0x901D4)
		for k := uint32(0); k < 7; k++ {
			w := m.Memoria.Leer32(0xBDBDC + k*4)
			e := WidgetSIO2{W: w}
			if plausible(w) {
				for j, off := range offs {
					e.Campos[j] = m.Memoria.Leer32(w + off)
				}
			}
			pad.Widgets = append(pad.Widgets, e)
		}
		// UIButton modelados por el HLE con su rectángulo: es la vía por la
		// que se despacha un toque de menú como UIControl.
		objetosBoton := make([]uint32, 0, len(m.HLE.Botones))
		for obj := range m.HLE.Botones {
			objetosBoton = append(objetosBoton, obj)
		}
		sort.Slice(objetosBoton, func(a, b int) bool { return objetosBoton[a] < objetosBoton[b] })
		for _, obj := range objetosBoton {
			b := m.HLE.Botones[obj]
			v := BotonVista{
				Objeto: obj,
				Rect:   [4]float32{b.X, b.Y, b.Ancho, b.Alto},
				Oculto: b.Oculto,
				Accion: b.Accion,
			}
			if b.TituloTexto != "" {
				v.Titulo = b.TituloTexto
			} else if b.Titulo != 0 {
				v.Titulo = m.leerCadena(b.Titulo)
			}
			pad.BotonesUI = append(pad.BotonesUI, v)
		}
		snap.Pad = pad
	}
	if len(m.HLE.HUDTextos) > 0 {
		snap.HUD = make(map[string][]float32, len(m.HLE.HUDTextos))
		for texto, base := range m.HLE.HUDTextos {
			snap.HUD[texto] = base
		}
	}
	snap.VistaObjeto = m.HLE.VistaObjeto
	snap.ColaToque = m.tocoPendiente
	snap.TramaHashHex = fmt.Sprintf("%016X", snap.TramaHash)
	snap.Icono = base64.StdEncoding.EncodeToString(m.HLE.Icono())
	snap.Recursos = len(m.Recursos)
	for _, contenido := range m.Recursos {
		snap.BytesRecursos += len(contenido)
	}
	snap.Enlaces = make(map[string]string, len(m.Enlaces))
	for simbolo, enlace := range m.Enlaces {
		snap.Enlaces[simbolo] = enlace
	}
	for simbolo, ligada := range m.Ligadas {
		if ligada {
			snap.Ligadas = append(snap.Ligadas, simbolo)
		}
	}
	sort.Strings(snap.Ligadas)
	eventos := m.Diag.Eventos()
	if len(eventos) > 200 {
		eventos = eventos[len(eventos)-200:]
	}
	snap.Eventos = eventos
	return snap
}

// InstantaneaJSON devuelve la instantánea en JSON determinista.
func (m *Maquina) InstantaneaJSON() (string, error) {
	datos, err := json.Marshal(m.Instantanea())
	if err != nil {
		return "", err
	}
	return string(datos), nil
}

// buildIPad detecta la build iPad por sus firmas de imagen (tabla de clases y
// de stubs), las mismas que usa CuerpoBola para no leer globals de la v1.3.
func (m *Maquina) buildIPad() bool {
	return m.Memoria != nil && m.Memoria.Tamano() > 0x82098 &&
		m.Memoria.Leer32(0x81B44) == 0x819A0 && m.Memoria.Leer32(0x82094) == 0x24
}

// EsBuildIPad informa si el ejecutable cargado es la build iPad. Los destinos
// (p. ej. el motor web) lo usan para elegir direcciones propias de esa build.
func (m *Maquina) EsBuildIPad() bool {
	return m.buildIPad()
}

// objetoEnNivelActual indica si el objeto pertenece a la lista del nivel
// cargado ahora mismo. Sirve para invalidar la caché de la bola al cambiar de
// nivel, donde el objeto anterior sigue en memoria pero ya no se simula.
func (m *Maquina) objetoEnNivelActual(o uint32) bool {
	if o == 0 || m.Memoria == nil {
		return false
	}
	s := m.Memoria.Leer32(0xBDBD0)
	if m.buildIPad() {
		s = m.Memoria.Leer32(0x8FE8C)
	}
	if s == 0 {
		return false
	}
	nivel := m.Memoria.Leer32(s + 0x1C0)
	if nivel == 0 {
		return false
	}
	n := m.Memoria.Leer32(nivel + 0x84)
	lista := m.Memoria.Leer32(nivel + 0x88)
	if lista == 0 || n == 0 || n > 4096 {
		return false
	}
	for k := uint32(0); k < n; k++ {
		if m.Memoria.Leer32(lista+k*4) == o {
			return true
		}
	}
	return false
}

// CuerpoBola localiza la bola del nivel actual. Las direcciones del heap no se
// pueden fijar: cuántas imágenes decodifique la app cambia cuánta memoria
// asigna antes de crear los objetos, y con ello todas las direcciones. La bola
// es el cuerpo dinámico de la lista de objetos del nivel (inversa de masa > 0),
// así que se busca ahí en lugar de leer una constante.
//
// Devuelve el objeto, la dirección de su vector loc (el transform) y la del
// cuerpo rígido de Bullet.
func (m *Maquina) CuerpoBola() (objeto, loc, cuerpo uint32, ok bool) {
	if m.Memoria == nil || m.Memoria.Tamano() < 0x110000 {
		return 0, 0, 0, false
	}
	// La búsqueda se cachea: entre cuadros la lista del nivel se recoloca y
	// una consulta de la UI puede caer en un instante sin lista válida. La
	// dirección de la bola no cambia mientras dure el nivel.
	//
	// La caché se valida contra la lista del nivel actual: al cargar otro nivel
	// el objeto antiguo sigue en memoria con su nombre y su transform, así que
	// comprobar sólo el nombre devolvía la bola del nivel anterior (congelada)
	// y el giroscopio aplicaba el par al cuerpo equivocado.
	if m.bolaLoc != 0 && m.Memoria.Leer32(m.bolaObjeto+0x10C) != 0 &&
		strings.Contains(m.leerCadena(m.bolaObjeto), "Sphere003") &&
		m.objetoEnNivelActual(m.bolaObjeto) {
		return m.bolaObjeto, m.bolaLoc, m.bolaCuerpo, true
	}
	s := m.Memoria.Leer32(0xBDBD0)
	// La build iPad publica _sio2 en otra dirección; usar la de la v1.3
	// dejaba la bola sin localizar (loc=0) aunque el nivel estuviera cargado.
	esIPad := m.buildIPad()
	if esIPad {
		s = m.Memoria.Leer32(0x8FE8C)
	}
	if s == 0 {
		return 0, 0, 0, false
	}
	nivel := m.Memoria.Leer32(s + 0x1C0)
	if nivel == 0 {
		return 0, 0, 0, false
	}
	n := m.Memoria.Leer32(nivel + 0x84)
	lista := m.Memoria.Leer32(nivel + 0x88)
	if lista == 0 || n == 0 || n > 4096 {
		return 0, 0, 0, false
	}
	mejor := float32(-1)
	for k := uint32(0); k < n; k++ {
		o := m.Memoria.Leer32(lista + k*4)
		if o == 0 {
			continue
		}
		fisica := m.Memoria.Leer32(o + 0x110)
		if fisica == 0 {
			continue
		}
		rb := m.Memoria.Leer32(fisica + 0x28)
		if rb == 0 {
			continue
		}
		nombre := m.leerCadena(o)
		esBola := strings.Contains(nombre, "Sphere003")
		if esIPad && !esBola {
			continue
		}
		invm := math.Float32frombits(m.Memoria.Leer32(rb + 0x150))
		// La bola es el único cuerpo realmente dinámico (inversa de masa alta).
		// Otros objetos del nivel tienen 1e-4 y se quedan quietos: sin este
		// filtro la búsqueda cacheaba un decorado y la bola "no se movía".
		if esBola {
			mejor = 1e9
		} else if invm <= 1 || !(invm > mejor) {
			continue
		}
		tr := m.Memoria.Leer32(o + 0x10C)
		if tr == 0 {
			continue
		}
		dir := m.Memoria.Leer32(tr)
		if dir == 0 {
			continue
		}
		mejor, objeto, loc, cuerpo = invm, o, dir, rb
	}
	if mejor > 0 {
		m.bolaObjeto, m.bolaLoc, m.bolaCuerpo = objeto, loc, cuerpo
	}
	return objeto, loc, cuerpo, mejor > 0
}

// MarcoRegistros devuelve el estado de ejecución en palabras: r0..r15, CPSR,
// bit Thumb y el banco VFP (64 palabras). Es el formato de intercambio con un
// bloque recompilado en wasm en la frontera SVC/HLE.
func (m *Maquina) MarcoRegistros() []uint32 {
	marco := make([]uint32, 0, 18+64)
	marco = append(marco, m.Registros.R[:]...)
	marco = append(marco, m.Registros.CPSR)
	thumb := uint32(0)
	if m.CPU.Thumb {
		thumb = 1
	}
	marco = append(marco, thumb)
	marco = append(marco, m.CPU.VF[:]...)
	return marco
}

// FijarMarco restaura el estado que devuelve MarcoRegistros. Devuelve false si
// el arreglo es demasiado corto (no se toca nada en ese caso).
func (m *Maquina) FijarMarco(marco []uint32) bool {
	if len(marco) < 18+64 {
		return false
	}
	copy(m.Registros.R[:], marco[:16])
	m.Registros.CPSR = marco[16]
	m.CPU.Thumb = marco[17] != 0
	copy(m.CPU.VF[:], marco[18:18+64])
	return true
}
