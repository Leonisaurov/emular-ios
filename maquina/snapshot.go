package maquina

// Snapshots del emulador: formato binario versionado y codec de valores.
//
// Un snapshot captura el ESTADO EMULADO de la máquina:
//
//   - memoria emulada completa (incluye el heap de la app, sus objetos
//     Objective-C en memoria, la pila y los datos),
//   - registros ARM (R0..R15, CPSR) y estado del intérprete (banco VFP, FPSCR
//     modelado, modo Thumb, ITSTATE, pila de sombra de LR, marco HLE),
//   - la CPU AArch64 si la imagen es de 64 bits,
//   - el reloj emulado (pasos, cuadros, ms por cuadro y desfase),
//   - el estado del HLE/UIKit/OpenGL software (EstadoHLE),
//   - el heap simulado y sus metadatos,
//   - colas de eventos, toques, gestos y marcos de eventos anidados,
//   - el estado de enlace perezoso dyld.
//
// Queda FUERA, por ser recurso del host o caché reconstruible (documentado en
// docs/SNAPSHOTS.md): ganchos nativos (funciones Go), trazas de diagnóstico,
// cachés de símbolos/decodificación/índices, el backend gráfico del host y la
// tabla de eventos de diagnóstico. Los ficheros del sandbox son persistencia
// externa del host: el snapshot captura las preferencias en memoria
// (HLE.Defaults), no reescribe el disco del sandbox al restaurar.
//
// El formato es autocontenido y versionado:
//
//	cabecera: "SNAP" | version u16 | flags u16 | tamanoMemoria u32
//	secciones: id u16 | flags u8 | reservado u8 | longitud u32 | payload
//	fin:       id 0
//
// Cada sección puede ir comprimida con zlib (flag 1). La sección de metadatos
// va primero y describe la captura sin descomprimir el resto.

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"sort"
	"strconv"
	"unsafe"
)

const (
	// SnapshotMagia identifica el formato.
	SnapshotMagia = "SNAP"
	// SnapshotVersion es la versión del formato que produce este código.
	SnapshotVersion = 1

	secFin     uint16 = 0
	secMeta    uint16 = 1
	secMemoria uint16 = 2
	secRegs    uint16 = 3
	secCPU     uint16 = 4
	secCPU64   uint16 = 5
	secMaquina uint16 = 6
	secHLE     uint16 = 7
	secReloj   uint16 = 8
)

// InfoSnapshot describe una captura sin restaurarla: es la sección de
// metadatos del formato.
type InfoSnapshot struct {
	Version       int            `json:"version"`
	AppID         string         `json:"app_id,omitempty"`
	Bundle        string         `json:"bundle,omitempty"`
	Modo          string         `json:"modo,omitempty"`
	Entrada       uint32         `json:"entrada,omitempty"`
	Segmentos     int            `json:"segmentos,omitempty"`
	Pasos         uint64         `json:"pasos"`
	Cuadros       uint64         `json:"cuadros"`
	TiempoEmulado uint32         `json:"tiempo_emulado_ms"`
	TamanoMemoria uint32         `json:"tamano_memoria"`
	Huella        string         `json:"huella"`
	Bytes         int            `json:"bytes,omitempty"`
	Secciones     map[string]int `json:"secciones,omitempty"`
	// Config del host que afecta a la ejecución y no viaja en el estado:
	// al restaurar en un proceso con otra configuración se avisa.
	Config map[string]string `json:"config_host,omitempty"`
}

// --- codec de valores -----------------------------------------------------

// codificador serializa un árbol de valores Go de tipos soportados:
// booleanos, enteros, flotantes, cadenas, slices, arrays, mapas, structs y
// punteros a ellos. Rechaza funciones, canales, interfaces y punteros
// inseguros: esos campos son del host o recursos no serializables.
type codificador struct {
	buf       []byte
	exclusion map[reflect.Type]map[string]bool
}

func nuevoCodificador() *codificador {
	return &codificador{exclusion: exclusionesSnapshot}
}

func (c *codificador) u8(v uint8) { c.buf = append(c.buf, v) }

func (c *codificador) varint(v uint64) {
	var b [10]byte
	n := binary.PutUvarint(b[:], v)
	c.buf = append(c.buf, b[:n]...)
}

func (c *codificador) svarint(v int64) {
	var b [10]byte
	n := binary.PutVarint(b[:], v)
	c.buf = append(c.buf, b[:n]...)
}

func (c *codificador) texto(s string) {
	c.varint(uint64(len(s)))
	c.buf = append(c.buf, s...)
}

func (c *codificador) bytes(b []byte) {
	c.varint(uint64(len(b)))
	c.buf = append(c.buf, b...)
}

func (c *codificador) f32(f float32) { c.varint(uint64(math.Float32bits(f))) }

func (c *codificador) f64(f float64) { c.varint(math.Float64bits(f)) }

// valor codifica v. ruta solo se usa en los mensajes de error.
func (c *codificador) valor(v reflect.Value) error {
	switch v.Kind() {
	case reflect.Bool:
		if v.Bool() {
			c.u8(1)
		} else {
			c.u8(0)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		c.svarint(v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		c.varint(v.Uint())
	case reflect.Float32:
		c.f32(float32(v.Float()))
	case reflect.Float64:
		c.f64(v.Float())
	case reflect.String:
		c.texto(v.String())
	case reflect.Slice:
		if v.IsNil() {
			c.varint(0)
			return nil
		}
		if v.Type().Elem().Kind() == reflect.Uint8 {
			c.bytes(v.Bytes())
			return nil
		}
		c.varint(uint64(v.Len()) + 1)
		for k := 0; k < v.Len(); k++ {
			if err := c.valor(v.Index(k)); err != nil {
				return err
			}
		}
	case reflect.Array:
		for k := 0; k < v.Len(); k++ {
			if err := c.valor(v.Index(k)); err != nil {
				return err
			}
		}
	case reflect.Map:
		if v.IsNil() {
			c.varint(0)
			return nil
		}
		c.varint(uint64(v.Len()) + 1)
		claves := v.MapKeys()
		ordenarClaves(claves)
		for _, clave := range claves {
			if err := c.valor(clave); err != nil {
				return err
			}
			if err := c.valor(v.MapIndex(clave)); err != nil {
				return err
			}
		}
	case reflect.Struct:
		tipo := v.Type()
		excluidos := c.exclusion[tipo]
		for k := 0; k < v.NumField(); k++ {
			campo := tipo.Field(k)
			if excluidos[campo.Name] {
				continue
			}
			if err := c.valor(v.Field(k)); err != nil {
				return fmt.Errorf("%s.%s: %w", tipo, campo.Name, err)
			}
		}
	case reflect.Ptr:
		if v.IsNil() {
			c.u8(0)
			return nil
		}
		c.u8(1)
		return c.valor(v.Elem())
	default:
		return fmt.Errorf("tipo %s no serializable en un snapshot (recurso del host)", v.Type())
	}
	return nil
}

// ordenarClaves deja las claves de un mapa en orden determinista: por valor
// si el tipo es ordenable naturalmente y por su codificación binaria si no.
func ordenarClaves(claves []reflect.Value) {
	if len(claves) < 2 {
		return
	}
	seg := func(v reflect.Value) (string, bool) {
		switch v.Kind() {
		case reflect.String:
			return v.String(), true
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return fmt.Sprintf("%020d", v.Int()), true
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return fmt.Sprintf("%020d", v.Uint()), true
		}
		return "", false
	}
	if _, ok := seg(claves[0]); ok {
		sort.SliceStable(claves, func(a, b int) bool {
			sa, _ := seg(claves[a])
			sb, _ := seg(claves[b])
			if sa != sb {
				return sa < sb
			}
			return false
		})
		return
	}
	// Clave compuesta: ordenar por su codificación binaria.
	cod := make([][]byte, len(claves))
	for k, clave := range claves {
		c := &codificador{}
		_ = c.valor(clave)
		cod[k] = c.buf
	}
	indice := make([]int, len(claves))
	for k := range indice {
		indice[k] = k
	}
	sort.SliceStable(indice, func(a, b int) bool {
		return bytes.Compare(cod[indice[a]], cod[indice[b]]) < 0
	})
	original := append([]reflect.Value(nil), claves...)
	for k, idx := range indice {
		claves[k] = original[idx]
	}
}

// decodificador reconstruye valores nuevos del mismo esquema. Los campos no
// exportados de un struct se escriben vía unsafe: son estado del propio modelo
// del emulador (p. ej. bloqueHeap), no referencias del host, y el formato del
// snapshot es código de confianza del mismo proceso.
type decodificador struct {
	buf       []byte
	pos       int
	exclusion map[reflect.Type]map[string]bool
	saltados  []string
}

func nuevoDecodificador(datos []byte) *decodificador {
	return &decodificador{buf: datos, exclusion: exclusionesSnapshot}
}

func (d *decodificador) u8() (uint8, error) {
	if d.pos >= len(d.buf) {
		return 0, io.ErrUnexpectedEOF
	}
	v := d.buf[d.pos]
	d.pos++
	return v, nil
}

func (d *decodificador) varint() (uint64, error) {
	v, n := binary.Uvarint(d.buf[d.pos:])
	if n <= 0 {
		return 0, fmt.Errorf("snapshot: varint corrupto en %d", d.pos)
	}
	d.pos += n
	return v, nil
}

func (d *decodificador) svarint() (int64, error) {
	v, n := binary.Varint(d.buf[d.pos:])
	if n <= 0 {
		return 0, fmt.Errorf("snapshot: svarint corrupto en %d", d.pos)
	}
	d.pos += n
	return v, nil
}

func (d *decodificador) texto() (string, error) {
	n, err := d.varint()
	if err != nil {
		return "", err
	}
	if n > uint64(len(d.buf)-d.pos) {
		return "", io.ErrUnexpectedEOF
	}
	s := string(d.buf[d.pos : d.pos+int(n)])
	d.pos += int(n)
	return s, nil
}

func (d *decodificador) bytes() ([]byte, error) {
	n, err := d.varint()
	if err != nil {
		return nil, err
	}
	if n > uint64(len(d.buf)-d.pos) {
		return nil, io.ErrUnexpectedEOF
	}
	b := append([]byte(nil), d.buf[d.pos:d.pos+int(n)]...)
	d.pos += int(n)
	return b, nil
}

// valor decodifica un valor del tipo t.
func (d *decodificador) valor(t reflect.Type) (reflect.Value, error) {
	v := reflect.New(t).Elem()
	switch t.Kind() {
	case reflect.Bool:
		b, err := d.u8()
		if err != nil {
			return v, err
		}
		v.SetBool(b != 0)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := d.svarint()
		if err != nil {
			return v, err
		}
		v.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		n, err := d.varint()
		if err != nil {
			return v, err
		}
		v.SetUint(n)
	case reflect.Float32, reflect.Float64:
		n, err := d.varint()
		if err != nil {
			return v, err
		}
		if t.Kind() == reflect.Float32 {
			v.SetFloat(float64(math.Float32frombits(uint32(n))))
		} else {
			v.SetFloat(math.Float64frombits(n))
		}
	case reflect.String:
		s, err := d.texto()
		if err != nil {
			return v, err
		}
		v.SetString(s)
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			b, err := d.bytes()
			if err != nil {
				return v, err
			}
			v.SetBytes(b)
			return v, nil
		}
		n, err := d.varint()
		if err != nil {
			return v, err
		}
		if n == 0 {
			return v, nil // nil
		}
		s := reflect.MakeSlice(t, int(n-1), int(n-1))
		for k := 0; k < s.Len(); k++ {
			elem, err := d.valor(t.Elem())
			if err != nil {
				return v, err
			}
			s.Index(k).Set(elem)
		}
		v.Set(s)
	case reflect.Array:
		for k := 0; k < t.Len(); k++ {
			elem, err := d.valor(t.Elem())
			if err != nil {
				return v, err
			}
			v.Index(k).Set(elem)
		}
	case reflect.Map:
		n, err := d.varint()
		if err != nil {
			return v, err
		}
		if n == 0 {
			return v, nil
		}
		mp := reflect.MakeMapWithSize(t, int(n-1))
		for k := uint64(0); k < n-1; k++ {
			clave, err := d.valor(t.Key())
			if err != nil {
				return v, err
			}
			valor, err := d.valor(t.Elem())
			if err != nil {
				return v, err
			}
			mp.SetMapIndex(clave, valor)
		}
		v.Set(mp)
	case reflect.Struct:
		excluidos := d.exclusion[t]
		for k := 0; k < t.NumField(); k++ {
			campo := t.Field(k)
			if excluidos[campo.Name] {
				continue
			}
			elem, err := d.valor(campo.Type)
			if err != nil {
				return v, fmt.Errorf("%s.%s: %w", t, campo.Name, err)
			}
			destino := v.Field(k)
			if destino.CanSet() {
				destino.Set(elem)
			} else if destino.CanAddr() {
				reflect.NewAt(destino.Type(), unsafe.Pointer(destino.UnsafeAddr())).Elem().Set(elem)
			} else {
				d.saltados = append(d.saltados, t.String()+"."+campo.Name)
			}
		}
	case reflect.Ptr:
		marca, err := d.u8()
		if err != nil {
			return v, err
		}
		if marca == 0 {
			return v, nil
		}
		elem, err := d.valor(t.Elem())
		if err != nil {
			return v, err
		}
		p := reflect.New(t.Elem())
		p.Elem().Set(elem)
		v.Set(p)
	default:
		return v, fmt.Errorf("tipo %s no serializable en un snapshot (recurso del host)", t)
	}
	return v, nil
}

// --- secciones ------------------------------------------------------------

var nivelSnapshot = zlib.DefaultCompression

func init() {
	if s := os.Getenv("IOS_SNAPSHOT_NIVEL"); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v >= 1 && v <= 9 {
			nivelSnapshot = v
		}
	}
}

func escribirSeccion(dst *[]byte, id uint16, comprimible bool, payload []byte) error {
	datos := payload
	var flags uint8
	if comprimible && len(payload) >= 256 {
		var b bytes.Buffer
		w, err := zlib.NewWriterLevel(&b, nivelSnapshot)
		if err != nil {
			return err
		}
		if _, err := w.Write(payload); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		if b.Len() < len(payload) {
			datos = b.Bytes()
			flags = 1
		}
	}
	var cab [8]byte
	binary.LittleEndian.PutUint16(cab[0:], id)
	cab[2] = flags
	binary.LittleEndian.PutUint32(cab[4:], uint32(len(datos)))
	*dst = append(*dst, cab[:]...)
	*dst = append(*dst, datos...)
	return nil
}

// leerSecciones recorre un blob y entrega cada sección ya descomprimida.
func leerSecciones(blob []byte, fn func(id uint16, payload []byte) error) error {
	if len(blob) < 12 || string(blob[:4]) != SnapshotMagia {
		return fmt.Errorf("snapshot: cabecera inválida")
	}
	version := binary.LittleEndian.Uint16(blob[4:])
	if version != SnapshotVersion {
		return fmt.Errorf("snapshot: versión %d no soportada (esta build escribe y lee la %d)", version, SnapshotVersion)
	}
	pos := 12
	for {
		if pos+8 > len(blob) {
			return io.ErrUnexpectedEOF
		}
		id := binary.LittleEndian.Uint16(blob[pos:])
		flags := blob[pos+2]
		n := binary.LittleEndian.Uint32(blob[pos+4:])
		pos += 8
		if id == secFin {
			return nil
		}
		if pos+int(n) > len(blob) {
			return io.ErrUnexpectedEOF
		}
		payload := blob[pos : pos+int(n)]
		pos += int(n)
		if flags&1 != 0 {
			r, err := zlib.NewReader(bytes.NewReader(payload))
			if err != nil {
				return err
			}
			payload, err = io.ReadAll(r)
			_ = r.Close()
			if err != nil {
				return err
			}
		}
		if err := fn(id, payload); err != nil {
			return err
		}
	}
}

// LeerInfoSnapshot lee la sección de metadatos de un blob.
func LeerInfoSnapshot(blob []byte) (InfoSnapshot, error) {
	var info InfoSnapshot
	err := leerSecciones(blob, func(id uint16, payload []byte) error {
		if id != secMeta {
			return nil
		}
		return json.Unmarshal(payload, &info)
	})
	if err == nil {
		info.Bytes = len(blob)
	}
	return info, err
}

// HuellaSnapshot devuelve la huella de estado guardada en la meta.
func HuellaSnapshot(blob []byte) string {
	info, err := LeerInfoSnapshot(blob)
	if err != nil {
		return ""
	}
	return info.Huella
}

// DiferenciaSeccion describe la comparación de una sección entre dos blobs.
type DiferenciaSeccion struct {
	ID           uint16
	Nombre       string
	PresenteA    bool
	PresenteB    bool
	Igual        bool
	BytesA       int
	BytesB       int
	PrimerOffset int // primer byte distinto, -1 si no hay
}

// CompararSnapshots contrasta dos blobs sección a sección (sin comprimir):
// localiza qué subsistema del estado difiere entre dos ejecuciones.
func CompararSnapshots(a, b []byte) ([]DiferenciaSeccion, error) {
	nombres := map[uint16]string{
		secMeta: "meta", secMemoria: "memoria", secRegs: "registros",
		secCPU: "cpu", secCPU64: "cpu64", secMaquina: "maquina", secHLE: "hle",
		secReloj: "reloj",
	}
	recolectar := func(blob []byte) (map[uint16][]byte, []uint16, error) {
		secciones := map[uint16][]byte{}
		var orden []uint16
		err := leerSecciones(blob, func(id uint16, payload []byte) error {
			secciones[id] = payload
			orden = append(orden, id)
			return nil
		})
		return secciones, orden, err
	}
	sa, ordenA, err := recolectar(a)
	if err != nil {
		return nil, err
	}
	sb, _, err := recolectar(b)
	if err != nil {
		return nil, err
	}
	var diferencias []DiferenciaSeccion
	for _, id := range ordenA {
		if id == secMeta {
			continue
		}
		d := DiferenciaSeccion{ID: id, Nombre: nombres[id], PresenteA: true}
		if d.Nombre == "" {
			d.Nombre = fmt.Sprintf("seccion-%d", id)
		}
		pa, okA := sa[id]
		pb, okB := sb[id]
		d.PresenteB = okB
		if okA {
			d.BytesA = len(pa)
		}
		if okB {
			d.BytesB = len(pb)
		}
		d.PrimerOffset = -1
		d.Igual = okA && okB && len(pa) == len(pb) && bytes.Equal(pa, pb)
		if !d.Igual && okA && okB {
			n := len(pa)
			if len(pb) < n {
				n = len(pb)
			}
			for k := 0; k < n; k++ {
				if pa[k] != pb[k] {
					d.PrimerOffset = k
					break
				}
			}
			if d.PrimerOffset < 0 && len(pa) != len(pb) {
				d.PrimerOffset = n
			}
		}
		diferencias = append(diferencias, d)
	}
	return diferencias, nil
}

// huellaDePayloads calcula sha256 sobre las secciones sin comprimir, en orden:
// identifica el estado emulado con independencia de la compresión.
func huellaDePayloads(payloads [][]byte) string {
	h := sha256.New()
	for _, p := range payloads {
		var cab [8]byte
		binary.LittleEndian.PutUint64(cab[:], uint64(len(p)))
		h.Write(cab[:])
		h.Write(p)
	}
	return hex.EncodeToString(h.Sum(nil))
}
