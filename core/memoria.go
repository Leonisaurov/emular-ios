package core

import (
	"encoding/binary"
	"fmt"
	"os"
)

var depurarLoop = os.Getenv("IOS_DEBUG_LOOP") != ""

// Memoria32 es el contrato de acceso a memoria de 32 bits.
type Memoria32 interface {
	Leer8(uint32) uint8
	Leer16(uint32) uint16
	Leer32(uint32) uint32
	Escribir8(uint32, uint8)
	Escribir16(uint32, uint16)
	Escribir32(uint32, uint32)
	Tamano() uint32
}

// MemoriaPlana implementa Memoria32 sobre un arreglo contiguo de bytes.
// Los accesos se interpretan en orden little-endian, como en ARM.
type MemoriaPlana struct {
	datos []byte
	diag  Diagnostico
	// AlEscribir, si no es nil, recibe cada escritura con dirección y ancho.
	// Instrumentación de diagnóstico (watchpoints); en producción es nil.
	AlEscribir func(dir uint32, ancho uint32)
	// AlLeer, si no es nil, recibe cada lectura con dirección y ancho.
	AlLeer func(dir uint32, ancho uint32)
	// AlRango, si no es nil, recibe las peticiones de vista directa (Rango).
	AlRango func(dir uint32, n uint32)
}

// NuevaMemoriaPlana crea una memoria de tamano bytes. El diagnostico puede
// ser nil o un typed-nil; en esos casos se descartan los eventos.
func NuevaMemoriaPlana(tamano uint32, diag Diagnostico) *MemoriaPlana {
	if diagnosticoNulo(diag) {
		diag = nil
	}
	return &MemoriaPlana{datos: make([]byte, tamano), diag: diag}
}

// Tamano devuelve el numero de bytes accesibles.
func (m *MemoriaPlana) Tamano() uint32 {
	return uint32(len(m.datos))
}

// Reiniciar vacía la memoria y reapunta el diagnóstico, para reutilizar el
// buffer entre reinicios de la máquina sin asignar otra copia de decenas de MB.
// Los hooks de instrumentación se sueltan, como cuando se creaba una memoria
// nueva en cada reinicio.
func (m *MemoriaPlana) Reiniciar(diag Diagnostico) {
	if diagnosticoNulo(diag) {
		diag = nil
	}
	m.diag = diag
	clear(m.datos)
	m.AlEscribir, m.AlLeer, m.AlRango = nil, nil, nil
}

// Datos devuelve la vista directa de todo el arreglo, sin pasar por los hooks
// de instrumentación: es la vía de captura de snapshots (copiar el estado no
// es una lectura de la CPU emulada). El llamador no debe retenerla más allá
// de una copia.
func (m *MemoriaPlana) Datos() []byte {
	return m.datos
}

// Restaurar reemplaza el contenido con una copia de datos, que debe tener el
// mismo tamaño que la memoria. No toca los hooks de instrumentación.
func (m *MemoriaPlana) Restaurar(datos []byte) error {
	if len(datos) != len(m.datos) {
		return fmt.Errorf("memoria: restaurar %d bytes sobre %d", len(datos), len(m.datos))
	}
	copy(m.datos, datos)
	return nil
}

func (m *MemoriaPlana) fueraDeRango(dir uint32, ancho uint32) bool {
	return dir > uint32(len(m.datos)) || ancho > uint32(len(m.datos))-dir
}

func (m *MemoriaPlana) aviso(operacion string, dir uint32, ancho uint32) {
	if diagnosticoNulo(m.diag) {
		return
	}
	m.diag.Evento("memoria", fmt.Sprintf("%s fuera de rango: direccion %d, ancho %d, tamano %d", operacion, dir, ancho, len(m.datos)))
}

// Leer8 lee un byte; fuera de rango devuelve 0 y emite un evento.
// Rango devuelve una vista directa de n bytes a partir de dir, o nil si el
// rango se sale de la memoria. Se usa para copiar bloques completos (imágenes,
// búferes de vértices) sin una llamada a Leer8 por byte.
func (m *MemoriaPlana) Rango(dir, n uint32) []byte {
	if n == 0 || uint64(dir)+uint64(n) > uint64(len(m.datos)) {
		return nil
	}
	if m.AlRango != nil {
		m.AlRango(dir, n)
	}
	return m.datos[dir : dir+n]
}

func (m *MemoriaPlana) Leer8(dir uint32) uint8 {
	if m.fueraDeRango(dir, 1) {
		m.aviso("lectura8", dir, 1)
		return 0
	}
	if m.AlLeer != nil {
		m.AlLeer(dir, 1)
	}
	return m.datos[dir]
}

// Leer16 lee dos bytes little-endian; fuera de rango devuelve 0 y emite un evento.
func (m *MemoriaPlana) Leer16(dir uint32) uint16 {
	if m.fueraDeRango(dir, 2) {
		m.aviso("lectura16", dir, 2)
		return 0
	}
	if m.AlLeer != nil {
		m.AlLeer(dir, 2)
	}
	return binary.LittleEndian.Uint16(m.datos[dir : dir+2])
}

// Leer32 lee cuatro bytes little-endian; fuera de rango devuelve 0 y emite un evento.
func (m *MemoriaPlana) Leer32(dir uint32) uint32 {
	if m.fueraDeRango(dir, 4) {
		m.aviso("lectura32", dir, 4)
		return 0
	}
	if m.AlLeer != nil {
		m.AlLeer(dir, 4)
	}
	return binary.LittleEndian.Uint32(m.datos[dir : dir+4])
}

// Escribir8 escribe un byte; fuera de rango no hace nada y emite un evento.
func (m *MemoriaPlana) Escribir8(dir uint32, valor uint8) {
	if m.fueraDeRango(dir, 1) {
		m.aviso("escritura8", dir, 1)
		return
	}
	m.datos[dir] = valor
	if m.AlEscribir != nil {
		m.AlEscribir(dir, 1)
	}
	if depurarLoop && dir >= 0xBDBD0 && dir <= 0xBDBD3 {
		fmt.Fprintf(os.Stderr, "sio2 byte 0x%X = 0x%X\n", dir, valor)
	}
}

// Escribir16 escribe dos bytes little-endian; fuera de rango no hace nada y emite un evento.
func (m *MemoriaPlana) Escribir16(dir uint32, valor uint16) {
	if m.fueraDeRango(dir, 2) {
		m.aviso("escritura16", dir, 2)
		return
	}
	binary.LittleEndian.PutUint16(m.datos[dir:dir+2], valor)
	if m.AlEscribir != nil {
		m.AlEscribir(dir, 2)
	}
}

// Escribir32 escribe cuatro bytes little-endian; fuera de rango no hace nada y emite un evento.
func (m *MemoriaPlana) Escribir32(dir uint32, valor uint32) {
	if m.fueraDeRango(dir, 4) {
		m.aviso("escritura32", dir, 4)
		return
	}
	binary.LittleEndian.PutUint32(m.datos[dir:dir+4], valor)
	if m.AlEscribir != nil {
		m.AlEscribir(dir, 4)
	}
	if depurarLoop && dir >= 0xBDBC0 && dir <= 0xBDBE0 {
		fmt.Fprintf(os.Stderr, "sio2 vecino 0x%X = 0x%X\n", dir, valor)
	}
}
