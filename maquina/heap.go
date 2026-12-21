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

// redimensionarHeap implementa realloc: conserva el bloque si crece dentro de
// su sitio o reserva uno nuevo y copia los bytes vivos.
func (m *Maquina) redimensionarHeap(dir, n uint32) uint32 {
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
		// El bloque nuevo no se registra: realloc no pasa por la ruta HLE
		// malloc/calloc que escribe canarios (limitación preexistente, E5).
		m.olvidarBloqueCanario(dir)
		return nuevo
	}
	longitud := alinearHeap(n)
	for i := range m.heapMapa {
		b := &m.heapMapa[i]
		if b.dir != dir || b.libre {
			continue
		}
		if b.longitud >= longitud {
			return dir
		}
		break
	}
	nuevo := m.reservarHeap(n)
	if nuevo == 0 {
		return 0
	}
	anterior := uint32(0)
	for i := range m.heapMapa {
		if m.heapMapa[i].dir == dir && !m.heapMapa[i].libre {
			anterior = m.heapMapa[i].longitud
			break
		}
	}
	for k := uint32(0); k < anterior; k++ {
		m.Memoria.Escribir8(nuevo+k, m.Memoria.Leer8(dir+k))
	}
	m.liberarHeap(dir)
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
