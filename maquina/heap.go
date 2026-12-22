package maquina

import (
	"fmt"
	"os"
	"sort"
)

// bloqueHeap es un tramo del heap simulado. El asignador es de primera
// adaptación con fusión de huecos: sin liberar, un juego con Bullet agota
// cualquier margen porque crea y destruye pools en cada nivel.
type bloqueHeap struct {
	dir      uint32
	longitud uint32 // bytes útiles, múltiplo de 16
	libre    bool
}

const alineacionHeap = 16

// heapBump conserva el asignador lineal histórico para la build iPhone
// (manic2free): su estado canónico está calibrado con esas direcciones y
// reutilizar bloques cambia el flujo validado. mm3freeipad necesita `free`
// porque Bullet crea y destruye pools hasta agotar cualquier margen.
var heapForzadoBump = os.Getenv("IOS_HEAP_BUMP") == "1"

func (m *Maquina) heapEsBump() bool {
	if heapForzadoBump {
		return true
	}
	if m.Memoria == nil || m.Memoria.Tamano() <= 0x81B48 {
		return true
	}
	return m.Memoria.Leer32(0x81B44) != 0x819A0
}

func alinearHeap(n uint32) uint32 {
	longitud := (n + alineacionHeap - 1) &^ (alineacionHeap - 1)
	if longitud == 0 {
		longitud = alineacionHeap
	}
	return longitud
}

// reservarHeap devuelve un bloque de al menos n bytes alineado a 16 o 0 si
// no queda memoria.
func (m *Maquina) reservarHeap(n uint32) uint32 {
	longitud := alinearHeap(n)
	if m.heapEsBump() {
		dir := (m.heap + alineacionHeap - 1) &^ (alineacionHeap - 1)
		if uint64(dir)+uint64(longitud) > uint64(m.Memoria.Tamano()) {
			return 0
		}
		m.heap = dir + longitud
		m.vigilaReservado(dir, longitud)
		return dir
	}
	for i := range m.heapMapa {
		if !m.heapMapa[i].libre || m.heapMapa[i].longitud < longitud {
			continue
		}
		// El bloque se recorta por índice y no por puntero: `append` puede
		// reasignar el array y dejar el puntero apuntando a la copia vieja,
		// con lo que el bloque recién entregado seguía marcado como libre y
		// la siguiente reserva devolvía la misma dirección. Eso hacía que la
		// estructura de archivo de sio2 pisara el estado de inflate de la
		// entrada anterior y las lecturas del ZIP devolvieran Z_STREAM_ERROR.
		dir := m.heapMapa[i].dir
		if m.heapMapa[i].longitud-longitud >= 2*alineacionHeap {
			resto := bloqueHeap{
				dir:      dir + longitud,
				longitud: m.heapMapa[i].longitud - longitud,
				libre:    true,
			}
			m.heapMapa[i].longitud = longitud
			m.heapMapa = append(m.heapMapa, resto)
		}
		m.heapMapa[i].libre = false
		m.vigilaReservado(dir, longitud)
		return dir
	}
	dir := (m.heap + alineacionHeap - 1) &^ (alineacionHeap - 1)
	if dir < m.heap {
		return 0
	}
	if uint64(dir)+uint64(longitud) > uint64(m.Memoria.Tamano()) {
		if os.Getenv("IOS_HEAPDBG") != "" {
			var vivos, huecos uint64
			for _, b := range m.heapMapa {
				if b.libre {
					huecos += uint64(b.longitud)
				} else {
					vivos += uint64(b.longitud)
				}
			}
			fmt.Fprintf(os.Stderr, "HEAPAGOTADO paso=%d pide=%d heap=0x%X fin=0x%X vivos=%d huecos=%d bloques=%d\n",
				m.Pasos, longitud, m.heap, m.Memoria.Tamano(), vivos, huecos, len(m.heapMapa))
		}
		return 0
	}
	m.heap = dir + longitud
	m.heapMapa = append(m.heapMapa, bloqueHeap{dir: dir, longitud: longitud})
	m.vigilaReservado(dir, longitud)
	if os.Getenv("IOS_HEAPDBG") != "" && longitud >= 0x100000 {
		fmt.Fprintf(os.Stderr, "HEAPGRANDE paso=%d dir=0x%X len=0x%X fin=0x%X\n",
			m.Pasos, dir, longitud, m.Memoria.Tamano())
	}
	return dir
}

// registrarBloqueCanario añade un bloque vivo al registro de diagnóstico y
// mantiene el índice Dir→posición. E6: heapBloques contiene solo bloques vivos,
// así que el registro deja de crecer con el total histórico de asignaciones.
func (m *Maquina) registrarBloqueCanario(dir, longitud, lr uint32) {
	// C2: si la Dir ya estaba registrada (doble registro por una ruta
	// inesperada), retirar primero su entrada: olvidarBloqueCanario quita por
	// intercambio con el último y corrige su índice, O(1). Sin esto el mapa
	// apuntaría a la copia nueva y la vieja quedaría huérfana en el slice,
	// sin poder limpiarse al liberar.
	m.olvidarBloqueCanario(dir)
	if m.heapIndice == nil {
		m.heapIndice = make(map[uint32]int)
	}
	m.heapIndice[dir] = len(m.heapBloques)
	m.heapBloques = append(m.heapBloques, BloqueHeap{Dir: dir, Longitud: longitud, LR: lr})
}

// olvidarBloqueCanario retira un bloque del registro al liberarlo. Quita por
// intercambio con el último y corrige su índice: O(1) por free, frente a la
// búsqueda lineal que haría cuadrática una serie de malloc/free. Un puntero
// ausente (free(NULL), puntero ajeno o bloque sin canario) no hace nada.
func (m *Maquina) olvidarBloqueCanario(dir uint32) {
	if m.heapIndice == nil {
		return
	}
	i, ok := m.heapIndice[dir]
	if !ok || i < 0 || i >= len(m.heapBloques) || m.heapBloques[i].Dir != dir {
		return
	}
	ultimo := len(m.heapBloques) - 1
	if i != ultimo {
		m.heapBloques[i] = m.heapBloques[ultimo]
		m.heapIndice[m.heapBloques[i].Dir] = i
	}
	m.heapBloques = m.heapBloques[:ultimo]
	delete(m.heapIndice, dir)
}

// liberarHeap marca el bloque como libre. El puntero debe ser exactamente el
// que devolvió reservarHeap; cualquier otro valor se ignora (free(NULL) y
// punteros ajenos al heap no tienen efecto, como en C).
func (m *Maquina) liberarHeap(dir uint32) {
	if dir == 0 {
		return
	}
	m.vigilaLiberado(dir)
	// E6: en modo bump no hay reclamación física, pero el bloque está
	// conceptualmente liberado: su canario ya no debe vigilarse. Hacerlo aquí
	// cubre _free/__ZdlPv/__ZdaPv y el realloc del mapa con un solo punto.
	m.olvidarBloqueCanario(dir)
	if m.heapEsBump() {
		return
	}
	for i := range m.heapMapa {
		if m.heapMapa[i].dir != dir || m.heapMapa[i].libre {
			continue
		}
		m.heapMapa[i].libre = true
		m.fusionarHeap()
		return
	}
}

// redimensionarHeap implementa realloc. Sin heapCanario va por el camino
// histórico, byte a byte igual que antes de E7. Con canario (E7) reserva
// datos+16, copia solo los datos viejos y registra el bloque nuevo: lr es el
// LR de la llamada, que se usa cuando el bloque anterior no está registrado.
func (m *Maquina) redimensionarHeap(dir, n, lr uint32) uint32 {
	if !heapCanario {
		return m.redimensionarHeapHistorico(dir, n)
	}
	return m.reallocConCanario(dir, n, lr)
}

// redimensionarHeapHistorico conserva la semántica pre-E7 del camino normal:
// ninguna reserva, copia o traza cambia cuando el canario está desactivado.
func (m *Maquina) redimensionarHeapHistorico(dir, n uint32) uint32 {
	if dir == 0 {
		return m.reservarHeap(n)
	}
	if m.heapEsBump() {
		// En modo bump se conserva el contrato histórico: copiar n bytes
		// desde el bloque anterior. Sin esto realloc devolvía memoria sin
		// copiar y la build iPhone perdía su estado.
		nuevo := m.reservarHeap(n)
		if nuevo == 0 {
			return 0
		}
		longitud := alinearHeap(n)
		for k := uint32(0); k < longitud; k++ {
			m.Memoria.Escribir8(nuevo+k, m.Memoria.Leer8(dir+k))
		}
		// E6: el bump no pasa por liberarHeap; el bloque anterior queda
		// abandonado. Se retira del registro para no vigilar su canario.
		// Esta función solo se alcanza sin canario (E7); reallocConCanario
		// registra el bloque nuevo cuando el diagnóstico está activo.
		m.olvidarBloqueCanario(dir)
		return nuevo
	}
	longitud := alinearHeap(n)
	// Solo un bloque VIVO del mapa es un puntero válido de realloc. Con un
	// puntero ya liberado (comportamiento indefinido en C) el bloque viejo no
	// debe liberarse al final: reservarHeap puede devolver la misma dirección
	// y `liberarHeap(dir)` dejaría libre el bloque recién entregado, que otro
	// malloc reutilizaría con dos dueños a la vez.
	anterior, vivo := uint32(0), false
	for i := range m.heapMapa {
		b := &m.heapMapa[i]
		if b.dir != dir || b.libre {
			continue
		}
		vivo = true
		anterior = b.longitud
		if b.longitud >= longitud {
			return dir
		}
		break
	}
	nuevo := m.reservarHeap(n)
	if nuevo == 0 {
		return 0
	}
	for k := uint32(0); k < anterior; k++ {
		m.Memoria.Escribir8(nuevo+k, m.Memoria.Leer8(dir+k))
	}
	if vivo {
		m.liberarHeap(dir)
	}
	return nuevo
}

// reallocConCanario es la rama de realloc con IOS_HEAP_CANARIO=1 (E7).
// Siempre reubica: reutilizar el sitio en el mapa obligaría a mover el
// canario y a encoger el bloque de heapMapa, y en un crecimiento dejaría los
// 0xC5 viejos dentro de los datos. Asignar uno nuevo mantiene una sola
// invariante (datos + 16 bytes de canario al final) en bump y en mapa, sin
// cambiar el índice Dir→posición: olvidar y registrar son O(1).
//
// La longitud anterior solo se conoce si dir está en el registro; un puntero
// ajeno o ya liberado se trata como asignación nueva (sin copia, para no leer
// canarios ni memoria fuera del bloque) y se documenta así. El LR heredado
// del bloque viejo se conserva; si no hay bloque viejo, se usa el LR de la
// llamada que pasa dyld.go.
func (m *Maquina) reallocConCanario(dir, n, lr uint32) uint32 {
	datos := alinearHeap(n)
	datosViejos := uint32(0)
	lrViejo := lr
	if dir != 0 {
		if i, ok := m.heapIndice[dir]; ok && i >= 0 && i < len(m.heapBloques) &&
			m.heapBloques[i].Dir == dir {
			datosViejos = m.heapBloques[i].Longitud
			lrViejo = m.heapBloques[i].LR
		}
	}

	nuevo := m.reservarHeap(datos + 16)
	if nuevo == 0 {
		// realloc fallido: el bloque anterior sigue intacto y registrado.
		return 0
	}
	copia := datosViejos
	if copia > datos {
		copia = datos
	}
	for k := uint32(0); k < copia; k++ {
		m.Memoria.Escribir8(nuevo+k, m.Memoria.Leer8(dir+k))
	}
	for k := uint32(0); k < 16; k++ {
		m.Memoria.Escribir8(nuevo+datos+k, patronCanario)
	}
	m.olvidarBloqueCanario(dir)
	if !m.heapEsBump() && nuevo != dir {
		// En el mapa el bloque viejo se reclama; si la dirección se reutilizó
		// (puntero ya liberado), liberarla ahora soltaría el bloque nuevo.
		m.liberarHeap(dir)
	}
	m.registrarBloqueCanario(nuevo, datos, lrViejo)
	return nuevo
}

// fusionarHeap ordena por dirección y une bloques libres contiguos.
func (m *Maquina) fusionarHeap() {
	if len(m.heapMapa) < 2 {
		return
	}
	sort.Slice(m.heapMapa, func(i, j int) bool { return m.heapMapa[i].dir < m.heapMapa[j].dir })
	salida := m.heapMapa[:0]
	for _, b := range m.heapMapa {
		if n := len(salida); n > 0 {
			anterior := &salida[n-1]
			if anterior.libre && b.libre && anterior.dir+anterior.longitud == b.dir {
				anterior.longitud += b.longitud
				continue
			}
		}
		salida = append(salida, b)
	}
	m.heapMapa = salida
}

// ResumenHeap describe el estado del asignador emulado: siguiente dirección
// libre, memoria total, bytes libres, hueco mayor y número de bloques. Un
// heap agotado hace que las reservas devuelvan 0 y la app quede a medias.
func (m *Maquina) ResumenHeap() string {
	libre, mayor := uint64(0), uint32(0)
	for _, b := range m.heapMapa {
		if b.libre {
			libre += uint64(b.longitud)
			if b.longitud > mayor {
				mayor = b.longitud
			}
		}
	}
	return fmt.Sprintf("siguiente=0x%X memoria=0x%X libre=%d mayorLibre=%d bloques=%d",
		m.heap, m.Memoria.Tamano(), libre, mayor, len(m.heapMapa))
}
