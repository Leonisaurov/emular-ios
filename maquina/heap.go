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
	clase    uint32 // >0 si el hueco está en la lista de esa clase (política híbrida)
}

const alineacionHeap = 16

// heapBump conserva el asignador lineal histórico para la build iPhone
// (manic2free): su estado canónico está calibrado con esas direcciones y
// reutilizar bloques cambia el flujo validado. mm3freeipad necesita `free`
// porque Bullet crea y destruye pools hasta agotar cualquier margen.
var heapForzadoBump = os.Getenv("IOS_HEAP_BUMP") == "1"

// heapPoliticaEnv es la política de reutilización pedida por entorno:
// vacío = primera adaptación con división (histórica), "exacta" = solo
// reutiliza un hueco del mismo tamaño (sin división), "mejor" = mejor
// adaptación, "clases" = listas segregadas por clase de tamaño (estilo Darwin).
// La máquina guarda la suya en heapPolitica para que las pruebas puedan
// seleccionarla sin variables de proceso.
var heapPoliticaEnv = os.Getenv("IOS_HEAP_POLITICA")

// heapCero es un discriminador de diagnóstico: entrega cada bloque a cero.
// Si con esto la app deja de fallar, el problema es una lectura de memoria
// reutilizada sin inicializar; si sigue igual, apunta a punteros obsoletos.
var heapCero = os.Getenv("IOS_HEAP_CERO") == "1"

func (m *Maquina) heapEsBump() bool {
	modo := m.heapCalculaBump()
	// Un cambio de modo a mitad de corrida mezclaría dos espacios de
	// direcciones (mapa y bump) sobre la misma memoria: se delata aquí.
	if m.heapModoVisto && m.heapModoBump != modo && m.heapCambios < 8 {
		m.heapCambios++
		fmt.Fprintf(os.Stderr, "HEAPMODO paso=%d bump=%v antes=%v marca=0x%X\n",
			m.Pasos, modo, m.heapModoBump, m.marcaModoHeap())
	}
	m.heapModoBump, m.heapModoVisto = modo, true
	return modo
}

func (m *Maquina) marcaModoHeap() uint32 {
	if m.Memoria == nil || m.Memoria.Tamano() <= 0x81B48 {
		return 0
	}
	return m.Memoria.Leer32(0x81B44)
}

func (m *Maquina) heapCalculaBump() bool {
	if heapForzadoBump {
		return true
	}
	if m.Memoria == nil || m.Memoria.Tamano() <= 0x81B48 {
		return true
	}
	return m.Memoria.Leer32(0x81B44) != 0x819A0
}

// claseHeap agrupa tamaños en clases como el asignador de Darwin: quanta de
// 16 bytes hasta 1024 y potencias de dos por encima. Un bloque liberado solo
// sirve a peticiones de su misma clase, así que la reutilización no mezcla
// subsistemas de tamaños distintos (que es lo que permite a un puntero
// obsoleto de una clase corromper a otra).
func claseHeap(n uint32) uint32 {
	quanta := (n + 15) / 16
	if quanta == 0 {
		quanta = 1
	}
	if quanta <= 64 {
		return quanta
	}
	c, tam := uint32(64), uint32(1024)
	for tam < n {
		tam <<= 1
		c++
	}
	return c
}

// tamanoClaseHeap es el tamaño nominal de una clase: lo que ocupa un bloque
// entregado desde el frente para esa clase.
func tamanoClaseHeap(c uint32) uint32 {
	if c <= 64 {
		return c * 16
	}
	return 1024 << (c - 64)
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
	if m.heapPolitica == "clases" || (m.heapPolitica == "hibrida" && longitud <= 1024) {
		c := claseHeap(longitud)
		lista := m.heapListas[c]
		for len(lista) > 0 {
			dir := lista[len(lista)-1]
			lista = lista[:len(lista)-1]
			if i, ok := m.heapPorDir[dir]; ok && m.heapMapa[i].libre {
				m.heapMapa[i].libre = false
				m.heapMapa[i].clase = 0
				m.heapListas[c] = lista
				m.vigilaReservado(dir, longitud)
				m.limpiaReserva(dir, longitud)
				return dir
			}
		}
		m.heapListas[c] = nil
		dir := (m.heap + alineacionHeap - 1) &^ (alineacionHeap - 1)
		ocupado := tamanoClaseHeap(c)
		if uint64(dir)+uint64(ocupado) > uint64(m.Memoria.Tamano()) {
			return 0
		}
		m.heap = dir + ocupado
		m.heapMapa = append(m.heapMapa, bloqueHeap{dir: dir, longitud: ocupado})
		m.heapPorDir[dir] = len(m.heapMapa) - 1
		m.vigilaReservado(dir, longitud)
		m.limpiaReserva(dir, longitud)
		return dir
	}
	elegido := -1
	for i := range m.heapMapa {
		if !m.heapMapa[i].libre || m.heapMapa[i].longitud < longitud {
			continue
		}
		if m.heapPolitica == "hibrida" && m.heapMapa[i].clase != 0 {
			continue // los huecos de clase solo sirven a su clase
		}
		if m.heapPolitica == "exacta" && m.heapMapa[i].longitud != longitud {
			continue
		}
		if m.heapPolitica != "mejor" {
			elegido = i
			break
		}
		// Mejor adaptación: el hueco más pequeño que cabe.
		if elegido < 0 || m.heapMapa[i].longitud < m.heapMapa[elegido].longitud {
			elegido = i
		}
	}
	if elegido >= 0 {
		i := elegido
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
			if m.heapPolitica == "hibrida" && resto.longitud <= 1024 {
				// Un resto pequeño pasa a servirse por su clase.
				m.heapMapa[len(m.heapMapa)-1].clase = claseHeap(resto.longitud)
				m.heapPorDir[resto.dir] = len(m.heapMapa) - 1
				c := m.heapMapa[len(m.heapMapa)-1].clase
				m.heapListas[c] = append(m.heapListas[c], resto.dir)
			}
		}
		m.heapMapa[i].libre = false
		m.vigilaReservado(dir, longitud)
		m.limpiaReserva(dir, longitud)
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
	m.limpiaReserva(dir, longitud)
	if os.Getenv("IOS_HEAPDBG") != "" && longitud >= 0x100000 {
		fmt.Fprintf(os.Stderr, "HEAPGRANDE paso=%d dir=0x%X len=0x%X fin=0x%X\n",
			m.Pasos, dir, longitud, m.Memoria.Tamano())
	}
	return dir
}

// limpiaReserva aplica IOS_HEAP_CERO: deja a cero el bloque recién entregado.
func (m *Maquina) limpiaReserva(dir, longitud uint32) {
	if !heapCero {
		return
	}
	if vista := m.Memoria.Rango(dir, longitud); vista != nil {
		clear(vista)
	}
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
		if m.heapPolitica == "clases" {
			// Sin fusión: un bloque vuelve a su clase y solo sirve a esa clase.
			c := claseHeap(m.heapMapa[i].longitud)
			m.heapListas[c] = append(m.heapListas[c], dir)
			return
		}
		if m.heapPolitica == "hibrida" {
			if m.heapMapa[i].longitud <= 1024 {
				// Pequeño: cuarentena por clase, sin fusión con vecinos.
				c := claseHeap(m.heapMapa[i].longitud)
				m.heapMapa[i].clase = c
				m.heapListas[c] = append(m.heapListas[c], dir)
				return
			}
			// Grande: fusión solo entre huecos grandes (clase 0).
			m.fusionarHeapGrande()
			return
		}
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

// fusionarHeapGrande ordena por dirección y une solo huecos libres grandes
// (clase 0) contiguos: los huecos pequeños viven en sus listas de clase y
// fusionarlos rompería la segregación que evita reutilizaciones cruzadas.
func (m *Maquina) fusionarHeapGrande() {
	if len(m.heapMapa) < 2 {
		return
	}
	sort.Slice(m.heapMapa, func(i, j int) bool { return m.heapMapa[i].dir < m.heapMapa[j].dir })
	salida := m.heapMapa[:0]
	for _, b := range m.heapMapa {
		if n := len(salida); n > 0 {
			anterior := &salida[n-1]
			if anterior.libre && b.libre && anterior.clase == 0 && b.clase == 0 &&
				anterior.dir+anterior.longitud == b.dir {
				anterior.longitud += b.longitud
				continue
			}
		}
		salida = append(salida, b)
	}
	m.heapMapa = salida
	m.reindexarHeap()
}

// reindexarHeap reconstruye Dir→posición tras reordenar heapMapa.
func (m *Maquina) reindexarHeap() {
	if m.heapPorDir == nil {
		return
	}
	for k := range m.heapPorDir {
		delete(m.heapPorDir, k)
	}
	for i := range m.heapMapa {
		m.heapPorDir[m.heapMapa[i].dir] = i
	}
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
