package maquina

// Captura y restauración del estado de Maquina. El diseño separa:
//
//   - estado emulado: se serializa (memoria, registros, CPU, HLE, reloj,
//     eventos, entrada, heap, enlace);
//   - recursos del host: NO se serializan (funciones Go, ganchos nativos,
//     backend gráfico del host, ficheros del sandbox);
//   - cachés reconstruibles: NO se serializan y se reinician al restaurar.

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"

	"nucleo/aarch64"
	"nucleo/core"
	"nucleo/cpu"
	"nucleo/loader"
)

// exclusionesSnapshot son los campos que el codec no serializa, por tipo.
// Todo lo demás del tipo se captura. Las razones están en docs/SNAPSHOTS.md.
var exclusionesSnapshot = map[reflect.Type]map[string]bool{
	reflect.TypeOf(EstadoHLE{}): {
		// Recursos del host.
		"backendSesion":   true,
		"enlazarRespaldo": true,
		// Cachés y scratch reconstruibles.
		"hudVistos":            true,
		"hashLimpioValida":     true,
		"hashLimpioColor":      true,
		"hashLimpioTamano":     true,
		"hashLimpioValor":      true,
		"tramaSucia":           true,
		"pixelesColor":         true,
		"colorPendiente":       true,
		"tramaPendiente":       true,
		"FramebufferPendiente": true,
		"triVistas":            true,
		"triGen":               true,
		"triSpans":             true,
		"spanPresupuesto":      true,
		"vertsCuadro":          true,
		"uvsCuadro":            true,
		"zsCuadro":             true,
		"wsCuadro":             true,
		"triangulosStaging":    true,
		"cuadroDibujado":       true,
	},
}

// prepararTrasRestaurar deja el HLE en un estado coherente tras restaurar:
// los campos excluidos vuelven a su valor inicial y las cachés vacías.
func (e *EstadoHLE) prepararTrasRestaurar() {
	e.triVistas = make(map[claveTriangulo]uint32, 1024)
	e.triSpans = make(map[claveTriangulo][]uint32, 512)
	e.spanPresupuesto = 1 << 20
	e.triangulosStaging = e.triangulosStaging[:0]
	e.vertsCuadro, e.uvsCuadro, e.zsCuadro, e.wsCuadro = nil, nil, nil, nil
	e.hudVistos = nil
	e.cuadroDibujado = false
	e.tramaSucia = true
	e.hashLimpioValida = false
	e.tramaPendiente = false
	e.FramebufferPendiente = nil
}

// continuacionSnapshot refleja el struct anónimo de Maquina.continuacion.
type continuacionSnapshot struct {
	PC, LR, SP uint32
	Reg        [16]uint32
	VF         [64]uint32
	CPSR       uint32
	Thumb      bool
}

// resolucionSnapshot refleja loader.ResolucionDyld.
type resolucionSnapshot struct {
	Nombre    string
	Proveedor string
	Servicio  uint32
	Resuelta  bool
	Exacta    bool
}

// estadoMaquinaSnapshot agrupa los campos del estado emulado de Maquina que
// no viven en la memoria ni en el HLE.
type estadoMaquinaSnapshot struct {
	Estado    int32
	Pasos     uint64
	Cuadros   uint64
	Cargas    uint64
	SVCTotal  uint64
	Mensajes  []string
	Marcos    map[string]string
	Terminada bool
	UltimoErr string

	// Enlace dyld y resolución.
	Trampolinas  map[uint32]string
	MensajesSVC  map[uint32]string
	SvcReales    map[string]uint32
	StubDirs     map[string]uint32
	Ligadas      map[string]bool
	Enlaces      map[string]string
	Resoluciones []resolucionSnapshot
	Dependencias []resolucionSnapshot

	// Ejecución de eventos.
	SaltoObjC       uint32
	EventoRetorno   uint32
	TrampolinaRun   uint32
	LRArranque      uint32
	EventoImpActual uint32
	EventoActivo    bool
	EventoPreserva  bool
	Continuacion    continuacionSnapshot
	PilaEvento      uint32
	PilaMarcos      []marcoEvento
	Llamada         *marcoLlamada
	UltimoImpulso   uint64
	UltimoAcel      uint64
	UltimoBxlr      uint64
	UltimoFisica    uint64
	ToqueActivo     bool

	// Heap simulado.
	Heap        uint32
	HeapMapa    []bloqueHeap
	HeapModoB   bool
	HeapModoV   bool
	HeapCambios int
	HeapPolit   string
	HeapListas  map[uint32][]uint32
	HeapPorDir  map[uint32]int
	HeapBloques []BloqueHeap
	HeapIndice  map[uint32]int
	HeapRotos   []BloqueHeap

	// Cachés de localización y contadores.
	ArenaTexturas uint32
	BolaObjeto    uint32
	BolaLoc       uint32
	BolaCuerpo    uint32
	GanchosJpeg   int
	GanchosFallo  int
	IndicesSig    uint32

	// Entrada y gestos.
	ToquesUIKit      bool
	ToquesEntregados int
	TocoPendiente    bool
	ColaToqueX       float32
	ColaToqueY       float32
	ColaToqueSel     string
	ColaToques       []toqueEnCola
	ColaBypassVista  uint32
	PanActivo        bool
	PanScroll        uint32
	PanX0            float32
	PanY0            float32
	PanOffX0         float32
	PanOffY0         float32
	PanRefrescoHecho bool
	SliderActivo     bool
	SliderObj        uint32
	SliderX0         float32
	SliderValor0     float32
	SliderRelativo   bool
	StepperActivo    bool
	StepperObj       uint32
	SegmentadoActivo bool
	SegmentadoObj    uint32
	PickerActivo     bool
	PickerObj        uint32
	PaginaActivo     bool
	PaginaObj        uint32
	ToolbarActivo    bool
	ToolbarObj       uint32
	NavItemActivo    bool
	NavItemBar       uint32
	NavItemObj       uint32
	NavItemEsIzq     bool
	AlertaActivo     bool
	AlertaObj        uint32
	PanRecogActivo   bool
	PanRecogObj      uint32
	PinchDedos       [2]pinchDedoEstado
	PinchDistIni     float32
	RotAngIni        float32
	TocX             float32
	TocY             float32
	MetaAuto         bool
	MetaHecha        bool
	AlertaClicPend   bool
	AlertaClicIndice uint32
	AccionPend       string
	CompletionsPend  []uint32
	AcelX            float32
	AcelY            float32
	AcelZ            float32
	GiroX            float32
	GiroY            float32
}

type seccionSnapshot struct {
	id    uint16
	compr bool
	blob  []byte
}

// añadirSeccion codifica una sección con el codec de valores.
func añadirSeccion(dst *[]seccionSnapshot, id uint16, comprimible bool, codifica func(c *codificador) error) error {
	c := nuevoCodificador()
	if err := codifica(c); err != nil {
		return err
	}
	*dst = append(*dst, seccionSnapshot{id: id, compr: comprimible, blob: c.buf})
	return nil
}

// CapturarSnapshot serializa el estado emulado completo.
func (m *Maquina) CapturarSnapshot() ([]byte, error) {
	var secciones []seccionSnapshot

	if err := añadirSeccion(&secciones, secMemoria, true, func(c *codificador) error {
		c.bytes(m.Memoria.Datos())
		return nil
	}); err != nil {
		return nil, fmt.Errorf("snapshot memoria: %w", err)
	}
	if err := añadirSeccion(&secciones, secRegs, false, func(c *codificador) error {
		return c.valor(reflect.ValueOf(*m.Registros))
	}); err != nil {
		return nil, fmt.Errorf("snapshot registros: %w", err)
	}
	if m.CPU != nil {
		if err := añadirSeccion(&secciones, secCPU, false, func(c *codificador) error {
			return c.valor(reflect.ValueOf(m.CPU.CapturarEstado()))
		}); err != nil {
			return nil, fmt.Errorf("snapshot cpu: %w", err)
		}
	}
	if m.CPU64 != nil {
		if err := añadirSeccion(&secciones, secCPU64, false, func(c *codificador) error {
			return c.valor(reflect.ValueOf(m.CPU64.CapturarEstado()))
		}); err != nil {
			return nil, fmt.Errorf("snapshot cpu64: %w", err)
		}
	}
	if err := añadirSeccion(&secciones, secHLE, false, func(c *codificador) error {
		return c.valor(reflect.ValueOf(m.HLE))
	}); err != nil {
		return nil, fmt.Errorf("snapshot hle: %w", err)
	}
	if err := añadirSeccion(&secciones, secReloj, false, func(c *codificador) error {
		c.varint(uint64(msPorCuadro))
		c.varint(msDesfase)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("snapshot reloj: %w", err)
	}
	if err := añadirSeccion(&secciones, secMaquina, false, func(c *codificador) error {
		e := estadoMaquinaSnapshot{
			Estado:    int32(m.Estado),
			Pasos:     m.Pasos,
			Cuadros:   m.cuadros,
			Cargas:    m.Cargas,
			SVCTotal:  m.SVCTotal,
			Mensajes:  m.Mensajes,
			Marcos:    m.Marcos,
			Terminada: m.terminada,
			UltimoErr: m.UltimoError,

			Trampolinas:     m.Trampolinas,
			MensajesSVC:     m.MensajesSVC,
			SvcReales:       m.SvcReales,
			StubDirs:        m.StubDirs,
			Ligadas:         m.Ligadas,
			Enlaces:         m.Enlaces,
			SaltoObjC:       m.SaltoObjC,
			EventoRetorno:   m.eventoRetorno,
			TrampolinaRun:   m.trampolinaRunLoop,
			LRArranque:      m.lrArranque,
			EventoImpActual: m.eventoImpActual,
			EventoActivo:    m.EventoActivo,
			EventoPreserva:  m.EventoPreserva,
			Continuacion: continuacionSnapshot{
				PC: m.continuacion.pc, LR: m.continuacion.lr, SP: m.continuacion.sp,
				Reg: m.continuacion.reg, VF: m.continuacion.vf,
				CPSR: m.continuacion.cpsr, Thumb: m.continuacion.thumb,
			},
			PilaEvento:       m.pilaEvento,
			PilaMarcos:       m.pilaMarcos,
			Llamada:          m.llamada,
			UltimoImpulso:    m.ultimoImpulso,
			UltimoAcel:       m.ultimoAcelerometro,
			UltimoBxlr:       m.ultimoTimerBxlr,
			UltimoFisica:     m.ultimoTimerFisica,
			ToqueActivo:      m.toqueActivo,
			Heap:             m.heap,
			HeapMapa:         m.heapMapa,
			HeapModoB:        m.heapModoBump,
			HeapModoV:        m.heapModoVisto,
			HeapCambios:      m.heapCambios,
			HeapPolit:        m.heapPolitica,
			HeapListas:       m.heapListas,
			HeapPorDir:       m.heapPorDir,
			HeapBloques:      m.heapBloques,
			HeapIndice:       m.heapIndice,
			HeapRotos:        m.heapRotos,
			ArenaTexturas:    m.arenaTexturas,
			BolaObjeto:       m.bolaObjeto,
			BolaLoc:          m.bolaLoc,
			BolaCuerpo:       m.bolaCuerpo,
			GanchosJpeg:      m.GanchosJpeg,
			GanchosFallo:     m.GanchosFallo,
			IndicesSig:       m.IndicesSiguiente,
			ToquesUIKit:      m.ToquesUIKit,
			ToquesEntregados: m.ToquesEntregados,
			TocoPendiente:    m.tocoPendiente,
			ColaToqueX:       m.colaToqueX,
			ColaToqueY:       m.colaToqueY,
			ColaToqueSel:     m.colaToqueSel,
			ColaToques:       m.colaToques,
			ColaBypassVista:  m.colaBypassVista,
			PanActivo:        m.panActivo,
			PanScroll:        m.panScroll,
			PanX0:            m.panX0,
			PanY0:            m.panY0,
			PanOffX0:         m.panOffX0,
			PanOffY0:         m.panOffY0,
			PanRefrescoHecho: m.panRefrescoHecho,
			SliderActivo:     m.sliderActivo,
			SliderObj:        m.sliderObj,
			SliderX0:         m.sliderX0,
			SliderValor0:     m.sliderValor0,
			SliderRelativo:   m.sliderRelativo,
			StepperActivo:    m.stepperActivo,
			StepperObj:       m.stepperObj,
			SegmentadoActivo: m.segmentadoActivo,
			SegmentadoObj:    m.segmentadoObj,
			PickerActivo:     m.pickerActivo,
			PickerObj:        m.pickerObj,
			PaginaActivo:     m.paginaActivo,
			PaginaObj:        m.paginaObj,
			ToolbarActivo:    m.toolbarActivo,
			ToolbarObj:       m.toolbarObj,
			NavItemActivo:    m.navItemActivo,
			NavItemBar:       m.navItemBar,
			NavItemObj:       m.navItemObj,
			NavItemEsIzq:     m.navItemEsIzq,
			AlertaActivo:     m.alertaActivo,
			AlertaObj:        m.alertaObj,
			PanRecogActivo:   m.panRecogActivo,
			PanRecogObj:      m.panRecogObj,
			PinchDedos:       m.pinchDedos,
			PinchDistIni:     m.pinchDistIni,
			RotAngIni:        m.rotAngIni,
			TocX:             m.TocX,
			TocY:             m.TocY,
			MetaAuto:         m.metaAuto,
			MetaHecha:        m.metaHecha,
			AlertaClicPend:   m.alertaClicPend,
			AlertaClicIndice: m.alertaClicIndice,
			AccionPend:       m.accionPend,
			CompletionsPend:  m.completionsPend,
			AcelX:            m.AcelX,
			AcelY:            m.AcelY,
			AcelZ:            m.AcelZ,
			GiroX:            m.GiroX,
			GiroY:            m.GiroY,
		}
		for _, r := range m.Resoluciones {
			e.Resoluciones = append(e.Resoluciones, resolucionSnapshot{r.Nombre, r.Proveedor, r.Servicio, r.Resuelta, r.Exacta})
		}
		for _, r := range m.Dependencias {
			e.Dependencias = append(e.Dependencias, resolucionSnapshot{r.Nombre, r.Proveedor, r.Servicio, r.Resuelta, r.Exacta})
		}
		return c.valor(reflect.ValueOf(e))
	}); err != nil {
		return nil, fmt.Errorf("snapshot maquina: %w", err)
	}

	// Meta: se escribe al final porque necesita la huella de las secciones.
	payloads := make([][]byte, len(secciones))
	for k, s := range secciones {
		payloads[k] = s.blob
	}
	info := InfoSnapshot{
		Version:       SnapshotVersion,
		AppID:         m.HLE.AppID,
		Modo:          m.cpuModo(),
		Pasos:         m.Pasos,
		Cuadros:       m.cuadros,
		TiempoEmulado: m.msTranscurridos(),
		TamanoMemoria: m.Memoria.Tamano(),
		Huella:        huellaDePayloads(payloads),
		Config:        configHost(),
	}
	if m.Imagen != nil {
		info.Entrada = m.Imagen.Entrada
		info.Segmentos = len(m.Imagen.Segmentos)
	}
	meta, err := json.Marshal(info)
	if err != nil {
		return nil, err
	}

	var blob []byte
	blob = append(blob, SnapshotMagia...)
	var cab [8]byte
	binary.LittleEndian.PutUint16(cab[0:], SnapshotVersion)
	binary.LittleEndian.PutUint32(cab[4:], m.Memoria.Tamano())
	blob = append(blob, cab[:]...)
	if err := escribirSeccion(&blob, secMeta, false, meta); err != nil {
		return nil, err
	}
	for _, s := range secciones {
		if err := escribirSeccion(&blob, s.id, s.compr, s.blob); err != nil {
			return nil, err
		}
	}
	var fin [8]byte
	blob = append(blob, fin[:]...)
	return blob, nil
}

// cpuModo describe el conjunto de instrucciones activo.
func (m *Maquina) cpuModo() string {
	if m.Imagen != nil && m.Imagen.Modo == "aarch64" {
		return "aarch64"
	}
	if m.CPU != nil && m.CPU.Thumb {
		return "thumb16"
	}
	return "a32"
}

// configHost son las opciones del proceso que afectan a la ejecución pero no
// forman parte del estado emulado: al restaurar en otro proceso se avisa.
func configHost() map[string]string {
	return map[string]string{
		"go_version":  runtime.Version(),
		"plataforma":  runtime.GOOS + "/" + runtime.GOARCH,
		"heap_pol":    heapPoliticaEnv,
		"touch_cola":  fmt.Sprintf("%v", touchCola),
		"gyro_hle":    fmt.Sprintf("%v", gyroHLE),
		"acel_nested": fmt.Sprintf("%v", acelAnidado),
	}
}

// RestaurarSnapshot reaplica un snapshot capturado en esta máquina (el tamaño
// de memoria debe coincidir). Devuelve la meta restaurada.
func (m *Maquina) RestaurarSnapshot(blob []byte) (InfoSnapshot, error) {
	var info InfoSnapshot
	if len(blob) < 12 || string(blob[:4]) != SnapshotMagia {
		return info, fmt.Errorf("snapshot: cabecera inválida")
	}
	tam := binary.LittleEndian.Uint32(blob[8:])
	if tam != m.Memoria.Tamano() {
		return info, fmt.Errorf("snapshot: memoria de %d bytes sobre máquina de %d", tam, m.Memoria.Tamano())
	}
	var maquina *estadoMaquinaSnapshot
	var reloj struct {
		ms      uint32
		desfase uint64
	}
	var regs core.Registros
	var cpuEstado *cpu.EstadoSnapshot
	var cpu64Estado *aarch64.EstadoSnapshot
	var hle *EstadoHLE
	err := leerSecciones(blob, func(id uint16, payload []byte) error {
		d := nuevoDecodificador(payload)
		switch id {
		case secMeta:
			return json.Unmarshal(payload, &info)
		case secMemoria:
			datos, err := d.bytes()
			if err != nil {
				return err
			}
			return m.Memoria.Restaurar(datos)
		case secRegs:
			v, err := d.valor(reflect.TypeOf(core.Registros{}))
			if err != nil {
				return err
			}
			regs = v.Interface().(core.Registros)
		case secCPU:
			v, err := d.valor(reflect.TypeOf(cpu.EstadoSnapshot{}))
			if err != nil {
				return err
			}
			e := v.Interface().(cpu.EstadoSnapshot)
			cpuEstado = &e
		case secCPU64:
			v, err := d.valor(reflect.TypeOf(aarch64.EstadoSnapshot{}))
			if err != nil {
				return err
			}
			e := v.Interface().(aarch64.EstadoSnapshot)
			cpu64Estado = &e
		case secHLE:
			v, err := d.valor(reflect.TypeOf(EstadoHLE{}))
			if err != nil {
				return err
			}
			e := v.Interface().(EstadoHLE)
			hle = &e
		case secReloj:
			ms, err := d.varint()
			if err != nil {
				return err
			}
			desfase, err := d.varint()
			if err != nil {
				return err
			}
			reloj.ms, reloj.desfase = uint32(ms), desfase
		case secMaquina:
			v, err := d.valor(reflect.TypeOf(estadoMaquinaSnapshot{}))
			if err != nil {
				return err
			}
			e := v.Interface().(estadoMaquinaSnapshot)
			maquina = &e
		default:
			// Sección de una versión posterior: se ignora.
		}
		return nil
	})
	if err != nil {
		return info, err
	}
	// Coherencia de imagen: solo si la meta la declara (los blobs v1 antiguos
	// no traían estos campos y siguen siendo válidos).
	if m.Imagen != nil && (info.Entrada != 0 || info.Segmentos != 0) &&
		(info.Entrada != m.Imagen.Entrada || info.Segmentos != len(m.Imagen.Segmentos)) {
		return info, fmt.Errorf("snapshot: imagen distinta (entrada 0x%X/%d segmentos frente a 0x%X/%d)",
			info.Entrada, info.Segmentos, m.Imagen.Entrada, len(m.Imagen.Segmentos))
	}
	if maquina == nil || hle == nil || cpuEstado == nil || m.CPU == nil {
		return info, fmt.Errorf("snapshot incompleto: faltan secciones obligatorias")
	}

	// Registros y CPU.
	m.Registros.R = regs.R
	m.Registros.CPSR = regs.CPSR
	m.CPU.RestaurarEstado(*cpuEstado)
	if m.CPU64 != nil && cpu64Estado != nil {
		m.CPU64.RestaurarEstado(*cpu64Estado)
	}
	// HLE.
	m.HLE = *hle
	m.HLE.prepararTrasRestaurar()
	// Reloj.
	msPorCuadro = reloj.ms
	msDesfase = reloj.desfase
	// Maquina.
	e := *maquina
	m.Estado = core.Estado(e.Estado)
	m.Pasos = e.Pasos
	m.cuadros = e.Cuadros
	m.Cargas = e.Cargas
	m.SVCTotal = e.SVCTotal
	m.Mensajes = e.Mensajes
	m.Marcos = e.Marcos
	m.terminada = e.Terminada
	m.UltimoError = e.UltimoErr
	m.Trampolinas = e.Trampolinas
	m.MensajesSVC = e.MensajesSVC
	m.SvcReales = e.SvcReales
	m.StubDirs = e.StubDirs
	m.Ligadas = e.Ligadas
	m.Enlaces = e.Enlaces
	m.Resoluciones = m.Resoluciones[:0]
	for _, r := range e.Resoluciones {
		m.Resoluciones = append(m.Resoluciones, loader.ResolucionDyld{Nombre: r.Nombre, Proveedor: r.Proveedor, Servicio: r.Servicio, Resuelta: r.Resuelta, Exacta: r.Exacta})
	}
	m.Dependencias = m.Dependencias[:0]
	for _, r := range e.Dependencias {
		m.Dependencias = append(m.Dependencias, loader.ResolucionDyld{Nombre: r.Nombre, Proveedor: r.Proveedor, Servicio: r.Servicio, Resuelta: r.Resuelta, Exacta: r.Exacta})
	}
	m.SaltoObjC = e.SaltoObjC
	m.eventoRetorno = e.EventoRetorno
	m.trampolinaRunLoop = e.TrampolinaRun
	m.lrArranque = e.LRArranque
	m.eventoImpActual = e.EventoImpActual
	m.EventoActivo = e.EventoActivo
	m.EventoPreserva = e.EventoPreserva
	m.continuacion.pc, m.continuacion.lr, m.continuacion.sp = e.Continuacion.PC, e.Continuacion.LR, e.Continuacion.SP
	m.continuacion.reg, m.continuacion.vf = e.Continuacion.Reg, e.Continuacion.VF
	m.continuacion.cpsr, m.continuacion.thumb = e.Continuacion.CPSR, e.Continuacion.Thumb
	m.pilaEvento = e.PilaEvento
	m.pilaMarcos = e.PilaMarcos
	m.llamada = e.Llamada
	m.ultimoImpulso = e.UltimoImpulso
	m.ultimoAcelerometro = e.UltimoAcel
	m.ultimoTimerBxlr = e.UltimoBxlr
	m.ultimoTimerFisica = e.UltimoFisica
	m.toqueActivo = e.ToqueActivo
	m.heap = e.Heap
	m.heapMapa = e.HeapMapa
	m.heapModoBump = e.HeapModoB
	m.heapModoVisto = e.HeapModoV
	m.heapCambios = e.HeapCambios
	m.heapPolitica = e.HeapPolit
	m.heapListas = e.HeapListas
	m.heapPorDir = e.HeapPorDir
	m.heapBloques = e.HeapBloques
	m.heapIndice = e.HeapIndice
	m.heapRotos = e.HeapRotos
	m.arenaTexturas = e.ArenaTexturas
	m.bolaObjeto, m.bolaLoc, m.bolaCuerpo = e.BolaObjeto, e.BolaLoc, e.BolaCuerpo
	m.GanchosJpeg, m.GanchosFallo = e.GanchosJpeg, e.GanchosFallo
	m.IndicesSiguiente = e.IndicesSig
	m.ToquesUIKit = e.ToquesUIKit
	m.ToquesEntregados = e.ToquesEntregados
	m.tocoPendiente = e.TocoPendiente
	m.colaToqueX, m.colaToqueY = e.ColaToqueX, e.ColaToqueY
	m.colaToqueSel = e.ColaToqueSel
	m.colaToques = e.ColaToques
	m.colaBypassVista = e.ColaBypassVista
	m.panActivo, m.panScroll = e.PanActivo, e.PanScroll
	m.panX0, m.panY0 = e.PanX0, e.PanY0
	m.panOffX0, m.panOffY0 = e.PanOffX0, e.PanOffY0
	m.panRefrescoHecho = e.PanRefrescoHecho
	m.sliderActivo, m.sliderObj = e.SliderActivo, e.SliderObj
	m.sliderX0, m.sliderValor0, m.sliderRelativo = e.SliderX0, e.SliderValor0, e.SliderRelativo
	m.stepperActivo, m.stepperObj = e.StepperActivo, e.StepperObj
	m.segmentadoActivo, m.segmentadoObj = e.SegmentadoActivo, e.SegmentadoObj
	m.pickerActivo, m.pickerObj = e.PickerActivo, e.PickerObj
	m.paginaActivo, m.paginaObj = e.PaginaActivo, e.PaginaObj
	m.toolbarActivo, m.toolbarObj = e.ToolbarActivo, e.ToolbarObj
	m.navItemActivo, m.navItemBar = e.NavItemActivo, e.NavItemBar
	m.navItemObj, m.navItemEsIzq = e.NavItemObj, e.NavItemEsIzq
	m.alertaActivo, m.alertaObj = e.AlertaActivo, e.AlertaObj
	m.panRecogActivo, m.panRecogObj = e.PanRecogActivo, e.PanRecogObj
	m.pinchDedos = e.PinchDedos
	m.pinchDistIni = e.PinchDistIni
	m.rotAngIni = e.RotAngIni
	m.TocX, m.TocY = e.TocX, e.TocY
	m.metaAuto, m.metaHecha = e.MetaAuto, e.MetaHecha
	m.alertaClicPend, m.alertaClicIndice = e.AlertaClicPend, e.AlertaClicIndice
	m.accionPend = e.AccionPend
	m.completionsPend = e.CompletionsPend
	m.AcelX, m.AcelY, m.AcelZ = e.AcelX, e.AcelY, e.AcelZ
	m.GiroX, m.GiroY = e.GiroX, e.GiroY
	return info, nil
}

// HuellaActual calcula la huella del estado vivo con el mismo criterio que un
// snapshot: sirve para comparar dos estados sin conservar el blob completo.
func (m *Maquina) HuellaActual() string {
	blob, err := m.CapturarSnapshot()
	if err != nil {
		return ""
	}
	return HuellaSnapshot(blob)
}
