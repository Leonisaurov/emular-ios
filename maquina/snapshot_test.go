package maquina

// Pruebas del sistema de snapshots: codec de valores, ida y vuelta del HLE,
// determinismo de la restauración con demos propias (independientes del IPA),
// múltiples restauraciones y persistencia en disco.

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// --- codec ---------------------------------------------------------------

type ejemploCodec struct {
	A  uint32
	B  string
	C  []byte
	D  map[string]uint32
	E  [3]float32
	F  *ejemploHijo
	G  []ejemploHijo
	H  map[uint32][]byte
	I  bool
	J  float64
	K  int64
	kk uint16 // no exportado: el codec lo restaura vía unsafe
}

type ejemploHijo struct {
	X uint32
	Y string
	z int // no exportado dentro de un valor apuntado
}

func ejemploValor() ejemploCodec {
	return ejemploCodec{
		A: 7, B: "hola", C: []byte{1, 2, 3}, D: map[string]uint32{"b": 2, "a": 1},
		E: [3]float32{1.5, -2, 0}, F: &ejemploHijo{X: 9, Y: "hijo", z: -3},
		G: []ejemploHijo{{X: 1, Y: "uno", z: 1}, {X: 2, Y: "dos", z: 2}},
		H: map[uint32][]byte{5: {9, 9}, 2: nil}, I: true, J: 3.25, K: -42, kk: 513,
	}
}

func TestCodecValoresIdaYVuelta(t *testing.T) {
	original := ejemploValor()
	c := nuevoCodificador()
	if err := c.valor(reflect.ValueOf(original)); err != nil {
		t.Fatalf("codificar: %v", err)
	}
	d := nuevoDecodificador(c.buf)
	v, err := d.valor(reflect.TypeOf(original))
	if err != nil {
		t.Fatalf("decodificar: %v", err)
	}
	if d.pos != len(d.buf) {
		t.Fatalf("sobran %d bytes sin leer", len(d.buf)-d.pos)
	}
	if len(d.saltados) != 0 {
		t.Fatalf("campos no restaurados: %v", d.saltados)
	}
	restaurado := v.Interface().(ejemploCodec)
	if !reflect.DeepEqual(original, restaurado) {
		t.Fatalf("ida y vuelta distinta:\noriginal=%+v\nrestaurado=%+v", original, restaurado)
	}
	// Determinista: codificar dos veces da los mismos bytes.
	c2 := nuevoCodificador()
	if err := c2.valor(reflect.ValueOf(original)); err != nil {
		t.Fatalf("codificar 2: %v", err)
	}
	if !bytes.Equal(c.buf, c2.buf) {
		t.Fatalf("la codificación no es determinista")
	}
}

func TestCodecMapaOrdenIndependienteDeInsercion(t *testing.T) {
	a := map[uint32]string{}
	for _, k := range []uint32{9, 1, 5, 3} {
		a[k] = "v"
	}
	b := map[uint32]string{}
	for _, k := range []uint32{3, 5, 1, 9} {
		b[k] = "v"
	}
	cod := func(m map[uint32]string) []byte {
		c := nuevoCodificador()
		if err := c.valor(reflect.ValueOf(m)); err != nil {
			t.Fatalf("codificar: %v", err)
		}
		return c.buf
	}
	if !bytes.Equal(cod(a), cod(b)) {
		t.Fatalf("el orden del mapa cambió la codificación")
	}
}

func TestCodecRechazaRecursosDelHost(t *testing.T) {
	tipo := reflect.TypeOf(struct {
		F func()
	}{})
	c := nuevoCodificador()
	if err := c.valor(reflect.ValueOf(struct{ F func() }{F: func() {}})); err == nil {
		t.Fatalf("una función debe rechazarse")
	}
	_ = tipo
}

// --- HLE -----------------------------------------------------------------

func TestSnapshotHLEIdaYVuelta(t *testing.T) {
	hle := nuevoEstadoHLE()
	// Dota al HLE de contenido algo más rico que los valores por defecto.
	hle.Defaults["level1"] = 1
	hle.Texturas[3] = []byte{1, 2, 3, 4}
	hle.TexturaAncho[3], hle.TexturaAlto[3] = 1, 1
	hle.Botones[0x4000] = &BotonUI{X: 1, Y: 2, Ancho: 3, Alto: 4, TituloTexto: "ok"}
	hle.Instancias[0x4000] = "UIButton"
	hle.Framebuffer[0], hle.Framebuffer[1] = 10, 20

	cod := func(e EstadoHLE) []byte {
		c := nuevoCodificador()
		if err := c.valor(reflect.ValueOf(e)); err != nil {
			t.Fatalf("codificar HLE: %v", err)
		}
		return c.buf
	}
	blob := cod(hle)
	d := nuevoDecodificador(blob)
	v, err := d.valor(reflect.TypeOf(EstadoHLE{}))
	if err != nil {
		t.Fatalf("decodificar HLE: %v", err)
	}
	if d.pos != len(blob) {
		t.Fatalf("sobran %d bytes sin leer", len(blob)-d.pos)
	}
	restaurado := v.Interface().(EstadoHLE)
	restaurado.prepararTrasRestaurar()
	// Comparación fuerte: recodificar el restaurado da los mismos bytes que
	// codificar el original (cubre todos los campos no excluidos).
	if !bytes.Equal(cod(restaurado), blob) {
		t.Fatalf("el HLE restaurado no recodifica igual")
	}
	if got := restaurado.Defaults["level1"]; got != 1 {
		t.Fatalf("Defaults[level1] = %d, esperado 1", got)
	}
	if got := restaurado.Botones[0x4000]; got == nil || got.TituloTexto != "ok" {
		t.Fatalf("botón restaurado = %+v", got)
	}
}

// --- determinismo --------------------------------------------------------

// observable es una copia exacta del estado que las pruebas comparan.
type observable struct {
	Memoria []byte
	R       [16]uint32
	CPSR    uint32
	VF      [64]uint32
	VFPS    uint32
	Pasos   uint64
	Cuadros uint64
	Tiempo  uint32
	Trama   []byte
	Huella  string
}

func capturarObservable(m *Maquina) observable {
	o := observable{
		Memoria: append([]byte(nil), m.Memoria.Datos()...),
		R:       m.Registros.R,
		CPSR:    m.Registros.CPSR,
		VF:      m.CPU.VF,
		VFPS:    m.CPU.VFPS,
		Pasos:   m.Pasos,
		Cuadros: m.cuadros,
		Tiempo:  m.TiempoEmuladoMs(),
		Trama:   append([]byte(nil), m.HLE.Framebuffer...),
		Huella:  m.HuellaActual(),
	}
	return o
}

func igualObservable(t *testing.T, etiqueta string, a, b observable) {
	t.Helper()
	if !bytes.Equal(a.Memoria, b.Memoria) {
		t.Fatalf("%s: memoria distinta", etiqueta)
	}
	if a.R != b.R || a.CPSR != b.CPSR {
		t.Fatalf("%s: registros distintos: %v/%X vs %v/%X", etiqueta, a.R, a.CPSR, b.R, b.CPSR)
	}
	if a.VF != b.VF || a.VFPS != b.VFPS {
		t.Fatalf("%s: banco VFP distinto", etiqueta)
	}
	if a.Pasos != b.Pasos || a.Cuadros != b.Cuadros || a.Tiempo != b.Tiempo {
		t.Fatalf("%s: reloj distinto: pasos %d/%d cuadros %d/%d tiempo %d/%d",
			etiqueta, a.Pasos, b.Pasos, a.Cuadros, b.Cuadros, a.Tiempo, b.Tiempo)
	}
	if !bytes.Equal(a.Trama, b.Trama) {
		t.Fatalf("%s: trama distinta", etiqueta)
	}
	if a.Huella != b.Huella {
		t.Fatalf("%s: huella distinta: %s vs %s", etiqueta, a.Huella, b.Huella)
	}
}

func nuevaDemo(t *testing.T, nombre string) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, nombre)); err != nil {
		t.Fatalf("cargar %s: %v", nombre, err)
	}
	return m
}

func TestSnapshotDeterminismoDemos(t *testing.T) {
	for _, demo := range []string{"calcula", "frameworks", "hud", "uikit3"} {
		t.Run(demo, func(t *testing.T) {
			m := nuevaDemo(t, demo)
			if err := m.Ejecutar(24); err != nil {
				t.Fatalf("ejecutar hasta S: %v", err)
			}
			// Estado S.
			snap, err := m.CapturarSnapshot()
			if err != nil {
				t.Fatalf("capturar: %v", err)
			}
			info, err := LeerInfoSnapshot(snap)
			if err != nil {
				t.Fatalf("info: %v", err)
			}
			if info.Version != SnapshotVersion || info.TamanoMemoria != 0x10000 || info.Pasos != m.Pasos {
				t.Fatalf("meta inesperada: %+v", info)
			}
			// Secuencia de entradas E + N pasos.
			aplicar := func() {
				m.AcelX, m.AcelY = 0.25, -0.5
				m.TocX, m.TocY = 100, 120
				_ = m.EnviarToque(100, 120)
				if err := m.Ejecutar(30); err != nil {
					t.Fatalf("ejecutar E: %v", err)
				}
			}
			aplicar()
			referencia := capturarObservable(m)
			// Restaurar S y repetir exactamente E y N, varias veces.
			for k := 0; k < 3; k++ {
				restaurada, err := m.RestaurarSnapshot(snap)
				if err != nil {
					t.Fatalf("restaurar (ronda %d): %v", k, err)
				}
				if restaurada.Huella != info.Huella {
					t.Fatalf("ronda %d: huella de la meta %s != %s", k, restaurada.Huella, info.Huella)
				}
				if got := m.HuellaActual(); got != info.Huella {
					t.Fatalf("ronda %d: el estado restaurado no coincide con S: %s != %s", k, got, info.Huella)
				}
				aplicar()
				igualObservable(t, "repetición", referencia, capturarObservable(m))
			}
		})
	}
}

// TestSnapshotNoConservaEstadoPosterior verifica que restaurar sobre una
// ejecución divergente no deja rastro de ella.
func TestSnapshotNoConservaEstadoPosterior(t *testing.T) {
	m := nuevaDemo(t, "uikit3")
	if err := m.Ejecutar(20); err != nil {
		t.Fatalf("ejecutar: %v", err)
	}
	snap, err := m.CapturarSnapshot()
	if err != nil {
		t.Fatalf("capturar: %v", err)
	}
	info, _ := LeerInfoSnapshot(snap)
	// Ejecución posterior con entradas distintas.
	m.AcelX = -0.9
	m.TocX, m.TocY = 10, 20
	_ = m.EnviarToque(10, 20)
	if err := m.Ejecutar(40); err != nil {
		t.Fatalf("ejecutar divergente: %v", err)
	}
	if _, err := m.RestaurarSnapshot(snap); err != nil {
		t.Fatalf("restaurar: %v", err)
	}
	if got := m.HuellaActual(); got != info.Huella {
		t.Fatalf("la restauración conservó estado posterior: %s != %s", got, info.Huella)
	}
}

// TestSnapshotIndependienteDeLaInstancia: dos máquinas que llegan al mismo
// estado producen el mismo snapshot (el estado no depende de la identidad del
// proceso ni de punteros del host).
func TestSnapshotIndependienteDeLaInstancia(t *testing.T) {
	a := nuevaDemo(t, "frameworks")
	b := nuevaDemo(t, "frameworks")
	if err := a.Ejecutar(32); err != nil {
		t.Fatalf("a: %v", err)
	}
	if err := b.Ejecutar(32); err != nil {
		t.Fatalf("b: %v", err)
	}
	sa, err := a.CapturarSnapshot()
	if err != nil {
		t.Fatalf("capturar a: %v", err)
	}
	sb, err := b.CapturarSnapshot()
	if err != nil {
		t.Fatalf("capturar b: %v", err)
	}
	if !bytes.Equal(sa, sb) {
		t.Fatalf("snapshots de dos instancias idénticas difieren")
	}
}

// TestSnapshotPersistenciaEnDisco: el formato es autocontenido y versionado.
func TestSnapshotPersistenciaEnDisco(t *testing.T) {
	m := nuevaDemo(t, "hud")
	if err := m.Ejecutar(40); err != nil {
		t.Fatalf("ejecutar: %v", err)
	}
	snap, err := m.CapturarSnapshot()
	if err != nil {
		t.Fatalf("capturar: %v", err)
	}
	info, _ := LeerInfoSnapshot(snap)
	ruta := filepath.Join(t.TempDir(), "prueba.snap")
	if err := os.WriteFile(ruta, snap, 0o644); err != nil {
		t.Fatalf("escribir: %v", err)
	}
	leido, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("leer: %v", err)
	}
	// Continúa la ejecución para que la memoria cambie.
	if err := m.Ejecutar(20); err != nil {
		t.Fatalf("ejecutar después: %v", err)
	}
	if _, err := m.RestaurarSnapshot(leido); err != nil {
		t.Fatalf("restaurar desde disco: %v", err)
	}
	if got := m.HuellaActual(); got != info.Huella {
		t.Fatalf("huella tras disco: %s != %s", got, info.Huella)
	}
	// Versión no soportada: error explícito, no éxito silencioso.
	roto := append([]byte(nil), leido...)
	roto[4] = 99
	if _, err := m.RestaurarSnapshot(roto); err == nil {
		t.Fatalf("una versión desconocida debe rechazarse")
	}
	// Cabecera inválida.
	if _, err := m.RestaurarSnapshot([]byte("nada")); err == nil {
		t.Fatalf("una cabecera inválida debe rechazarse")
	}
}
