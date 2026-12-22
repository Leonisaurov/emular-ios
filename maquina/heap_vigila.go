package maquina

// Vigilante de reutilización del heap (diagnóstico IOS_HEAP_VIGILA).
//
// Motivo: level1 pierde las colisiones de la bola con el asignador normal
// (primera adaptación con fusión) y las recupera con IOS_HEAP_BUMP=1 o
// IOS_HEAP_CANARIO=1. Antes de cambiar la política hay que saber qué pasa:
// si una escritura llega a un bloque YA LIBERADO (use-after-free), si dos
// bloques vivos se solapan o si un free no corresponde a ninguna reserva.
//
// El vigilante no toca el comportamiento del asignador: solo observa.
//   - Cada reserva lleva un id, su tamaño, el LR que la pidió y el paso.
//   - Al liberar se guarda una huella (y copia, si el bloque es pequeño) del
//     contenido: si al reutilizarse el bloque el contenido cambió, alguien
//     escribió en memoria libre y se informa con el id del dueño anterior.
//   - Un mapa de páginas detecta solapes entre bloques vivos y frees
//     interiores (puntero que no es la base de ninguna reserva viva).
//   - Cada millón de pasos se revisan las huellas pendientes por si el
//     bloque aún no se reutilizó.
//
// Además, un historial circular en memoria guarda los últimos eventos: al
// detectar un UAF o una doble liberación se vuelca solo lo relativo al bloque
// implicado, sin necesidad de acotar la corrida a un rango de pasos.
//
// La traza de eventos con ids (IOS_HEAP_TRAZA=pasoInicio:pasoFin) también se
// escribe en stderr para poder seguir la historia de una dirección concreta.

import (
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// heapVigila y heapTraza se leen al inicializar el paquete, como el resto de
// variables de diagnóstico del heap; los tests pueden fijar m.vigilaActivo.
var (
	heapVigila = os.Getenv("IOS_HEAP_VIGILA") == "1"
	heapTraza  = os.Getenv("IOS_HEAP_TRAZA")
)

// trazaDesde/trazaHasta acotan la traza de eventos en pasos (0 = sin límite
// por ese extremo). Sin ':' el texto es un único paso exacto.
var trazaDesde, trazaHasta uint64

func init() {
	if heapTraza == "" {
		return
	}
	if i := strings.IndexByte(heapTraza, ':'); i >= 0 {
		trazaDesde, _ = strconv.ParseUint(heapTraza[:i], 10, 64)
		trazaHasta, _ = strconv.ParseUint(heapTraza[i+1:], 10, 64)
	} else {
		v, err := strconv.ParseUint(heapTraza, 10, 64)
		if err == nil {
			trazaDesde, trazaHasta = v, v+1
		}
	}
}

// huecoHeap es una reserva liberada: se conserva su contenido esperado para
// detectar escrituras posteriores al free.
type huecoHeap struct {
	id        uint32
	dir       uint32
	longitud  uint32
	lr        uint32
	paso      uint64 // paso de la reserva
	liberado  uint64 // paso del free
	huella    uint64
	copia     []byte // nil si el bloque era grande o se descartó la copia
	informado bool
}

// eventoVigila es una entrada del historial circular: una reserva, liberación
// o realloc con su id, rango y LR.
type eventoVigila struct {
	paso     uint64
	id       uint32
	dir      uint32
	longitud uint32
	lr       uint32
	op       byte // 'R' reserva, 'L' liberación, 'A' realloc
}

const (
	vigilaHistoriaMax = 1 << 18  // eventos conservados (8 MiB con eventoVigila)
	vigilaCopiaMaxima = 64 << 10 // bloques hasta 64 KiB guardan copia completa
	vigilaCopiaTotal  = 64 << 20 // presupuesto total de copias
	vigilaRevisaCada  = 1 << 20  // pasos entre revisiones periódicas
	vigilaRevisaLote  = 4096     // huellas revisadas por tick
)

func (m *Maquina) vigilaActiva() bool { return m != nil && m.vigilaActivo }

func (m *Maquina) trazaActiva() bool {
	if heapTraza == "" {
		return false
	}
	paso := uint64(m.Pasos)
	return paso >= trazaDesde && (trazaHasta == 0 || paso < trazaHasta)
}

func (m *Maquina) trazaEvento(formato string, args ...interface{}) {
	if !m.trazaActiva() {
		return
	}
	fmt.Fprintf(os.Stderr, "HX paso=%d ", m.Pasos)
	fmt.Fprintf(os.Stderr, formato, args...)
	fmt.Fprintln(os.Stderr)
}

// registraHistoria apunta un evento en el historial circular del vigilante.
func (m *Maquina) registraHistoria(op byte, id, dir, longitud, lr uint32) {
	if !m.vigilaActivo {
		return
	}
	if m.vigilaHistoria == nil {
		m.vigilaHistoria = make([]eventoVigila, vigilaHistoriaMax)
	}
	m.vigilaHistoria[m.vigilaHistoriaPos] = eventoVigila{
		paso: m.Pasos, id: id, dir: dir, longitud: longitud, lr: lr, op: op,
	}
	m.vigilaHistoriaPos = (m.vigilaHistoriaPos + 1) % vigilaHistoriaMax
}

// vuelcaHistoria imprime los eventos del historial que tocan el rango dado,
// en orden cronológico, con un tope para no inundar la salida.
func (m *Maquina) vuelcaHistoria(dir, longitud uint32, motivo string) {
	if m.vigilaHistoria == nil {
		return
	}
	fin := uint64(dir) + uint64(longitud)
	vistos := 0
	fmt.Fprintf(os.Stderr, "HH %s: historia de [0x%X,0x%X)\n", motivo, dir, fin)
	n := len(m.vigilaHistoria)
	for k := 0; k < n && vistos < 300; k++ {
		i := (m.vigilaHistoriaPos + k) % n
		e := m.vigilaHistoria[i]
		if e.dir == 0 {
			continue
		}
		if uint64(e.dir) < fin && uint64(dir) < uint64(e.dir)+uint64(e.longitud) {
			fmt.Fprintf(os.Stderr, "HH paso=%d op=%c id=%d dir=0x%X len=%d lr=0x%X\n",
				e.paso, e.op, e.id, e.dir, e.longitud, e.lr)
			vistos++
		}
	}
	fmt.Fprintf(os.Stderr, "HH fin: %d eventos\n", vistos)
}

// huellaHeap es FNV-1a de 64 bits sobre los bytes indicados.
func huellaHeap(datos []byte) uint64 {
	h := uint64(14695981039346656037)
	for _, b := range datos {
		h ^= uint64(b)
		h *= 1099511628211
	}
	return h
}

// rangoHeap devuelve una vista directa del rango o nil si se sale.
func (m *Maquina) rangoHeap(dir, n uint32) []byte {
	if n == 0 {
		return nil
	}
	return m.Memoria.Rango(dir, n)
}

// vigilaMarcaPaginas apunta el id vivo en cada página del rango. Una página
// puede contener varios bloques pequeños, así que se guarda una lista.
func (m *Maquina) vigilaMarcaPaginas(dir, longitud, id uint32) {
	for p := dir >> 12; p <= (dir+longitud-1)>>12; p++ {
		if id == 0 {
			continue
		}
		m.vigilaPaginas[p] = append(m.vigilaPaginas[p], id)
	}
}

// vigilaDesmarcaPaginas retira un id de las listas de sus páginas.
func (m *Maquina) vigilaDesmarcaPaginas(dir, longitud, id uint32) {
	for p := dir >> 12; p <= (dir+longitud-1)>>12; p++ {
		lista := m.vigilaPaginas[p]
		for k := range lista {
			if lista[k] == id {
				lista[k] = lista[len(lista)-1]
				lista = lista[:len(lista)-1]
				break
			}
		}
		if len(lista) == 0 {
			delete(m.vigilaPaginas, p)
		} else {
			m.vigilaPaginas[p] = lista
		}
	}
}

// vigilaSolape comprueba que el rango no pisa ningún bloque vivo: las páginas
// acotan los candidatos y se compara el rango exacto.
func (m *Maquina) vigilaSolape(dir, longitud uint32) {
	fin := uint64(dir) + uint64(longitud)
	for p := dir >> 12; p <= (dir+longitud-1)>>12; p++ {
		for _, id := range m.vigilaPaginas[p] {
			dueño := m.vigilaVivos[m.vigilaDirPorID(id)]
			if dueño == nil {
				continue
			}
			if uint64(dir) < uint64(dueño.dir)+uint64(dueño.longitud) && uint64(dueño.dir) < fin {
				m.vigilaSolapes++
				if m.vigilaSolapes <= 16 {
					fmt.Fprintf(os.Stderr, "HV SOLAPE paso=%d dir=0x%X len=%d pisa id=%d dir=0x%X len=%d lr=0x%X\n",
						m.Pasos, dir, longitud, id, dueño.dir, dueño.longitud, dueño.lr)
				}
				return
			}
		}
	}
}

// vigilaDirPorID localiza la base de un bloque vivo por id (solo diagnóstico).
func (m *Maquina) vigilaDirPorID(id uint32) uint32 {
	for dir := range m.vigilaVivos {
		if m.vigilaVivos[dir].id == id {
			return dir
		}
	}
	return 0
}

// vigilaReservado registra una reserva recién entregada y compara el
// contenido con la huella del bloque libre que reutiliza, si lo hay.
func (m *Maquina) vigilaReservado(dir, longitud uint32) {
	if !m.vigilaActiva() || longitud == 0 {
		return
	}
	m.vigilaID++
	id := m.vigilaID
	bloque := &huecoHeap{id: id, dir: dir, longitud: longitud, lr: m.vigilaOrigen, paso: m.Pasos}
	m.vigilaSolape(dir, longitud)
	m.vigilaVivos[dir] = bloque
	m.vigilaMarcaPaginas(dir, longitud, id)
	m.vigilaCompruebaReuso(dir, longitud, m.vigilaOrigen)
	m.registraHistoria('R', id, dir, longitud, m.vigilaOrigen)
	m.trazaEvento("op=R id=%d dir=0x%X len=%d lr=0x%X", id, dir, longitud, m.vigilaOrigen)
}

// vigilaCompruebaReuso compara el tramo [dir, dir+longitud) con las huellas de
// bloques liberados que lo cubran total o parcialmente, informa diferencias y
// recorta las huellas consumidas.
func (m *Maquina) vigilaCompruebaReuso(dir, longitud, lr uint32) {
	if len(m.vigilaHuecos) == 0 {
		return
	}
	fin := uint64(dir) + uint64(longitud)
	i := sort.Search(len(m.vigilaHuecos), func(k int) bool {
		return uint64(m.vigilaHuecos[k].dir) >= fin
	})
	// Puede haber huecos que empiezan antes de dir y lo cubren: retrocede
	// mientras el anterior termine después de dir.
	for i > 0 && uint64(m.vigilaHuecos[i-1].dir)+uint64(m.vigilaHuecos[i-1].longitud) > uint64(dir) {
		i--
	}
	var conservar []huecoHeap
	for k := 0; k < len(m.vigilaHuecos); k++ {
		h := &m.vigilaHuecos[k]
		if k < i || uint64(h.dir) >= fin {
			conservar = append(conservar, *h)
			continue
		}
		hFin := uint64(h.dir) + uint64(h.longitud)
		if hFin <= uint64(dir) {
			conservar = append(conservar, *h)
			continue
		}
		inicio := uint64(dir)
		if uint64(h.dir) > inicio {
			inicio = uint64(h.dir)
		}
		recorte := uint64(hFin)
		if fin < recorte {
			recorte = fin
		}
		m.vigilaComparaTramo(h, uint32(inicio), uint32(recorte-inicio), lr)
		if uint64(h.dir) < uint64(dir) {
			conservar = append(conservar, huecoHeap{
				id: h.id, dir: h.dir, longitud: dir - h.dir, lr: h.lr,
				liberado: h.liberado, huella: h.huella, informado: h.informado,
			})
		}
		if hFin > fin {
			restoDir := uint32(fin)
			restoLon := uint32(hFin - fin)
			conservar = append(conservar, m.vigilaNuevaHuella(h.id, restoDir, restoLon, h.lr, h.liberado))
		}
	}
	m.vigilaHuecos = conservar
	m.vigilaOrdena()
}

// vigilaComparaTramo comprueba el tramo [dir, dir+n) de un hueco contra su
// contenido esperado y lo informa si cambió.
func (m *Maquina) vigilaComparaTramo(h *huecoHeap, dir, n, lr uint32) {
	if h.informado || n == 0 {
		return
	}
	actual := m.rangoHeap(dir, n)
	if actual == nil {
		return
	}
	if h.copia != nil {
		desfase := dir - h.dir
		if uint64(desfase)+uint64(n) > uint64(len(h.copia)) {
			return
		}
		esperado := h.copia[desfase : desfase+n]
		primero := -1
		for k := range actual {
			if actual[k] != esperado[k] {
				primero = k
				break
			}
		}
		if primero < 0 {
			return
		}
		m.informaUAF(h, dir+uint32(primero), n, lr)
		// Contexto del cambio: palabras viejas y nuevas alrededor del
		// primer byte distinto; el valor nuevo suele identificar al escritor
		// (vtable, puntero, flotante de un campo concreto).
		base := (desfase + uint32(primero)) &^ 3
		for k := uint32(0); k < 16 && base+k+4 <= uint32(len(h.copia)); k += 4 {
			viejo := binary.LittleEndian.Uint32(h.copia[base+k:])
			nuevo := m.Memoria.Leer32(h.dir + base + k)
			if viejo == nuevo {
				continue
			}
			fmt.Fprintf(os.Stderr, "HV UAFDET +0x%X viejo=%08X nuevo=%08X\n", base+k, viejo, nuevo)
		}
		return
	}
	if n == h.longitud && huellaHeap(actual) != h.huella {
		m.informaUAF(h, dir, n, lr)
	}
}

func (m *Maquina) informaUAF(h *huecoHeap, dir, n, lr uint32) {
	h.informado = true
	m.vigilaUAF++
	if m.vigilaUAF > 24 {
		return
	}
	fmt.Fprintf(os.Stderr,
		"HV UAF paso=%d dir=0x%X len=%d dueño id=%d base=0x%X lenBase=%d lrDueno=0x%X liberado=%d lrNuevo=0x%X\n",
		m.Pasos, dir, n, h.id, h.dir, h.longitud, h.lr, h.liberado, lr)
	m.vuelcaHistoria(h.dir, h.longitud, "uaf")
}

// vigilaLiberado registra una liberación: instantánea del contenido para
// detectar escrituras tardías y retirada del bloque vivo.
func (m *Maquina) vigilaLiberado(dir uint32) {
	if !m.vigilaActiva() {
		return
	}
	bloque, vivo := m.vigilaVivos[dir]
	if !vivo {
		if m.vigilaDentroDeVivo(dir) {
			m.vigilaInteriores++
			if m.vigilaInteriores <= 16 {
				fmt.Fprintf(os.Stderr, "HV INTERIOR paso=%d dir=0x%X no es base de un bloque vivo\n", m.Pasos, dir)
			}
			return
		}
		if m.vigilaHuecoEn(dir) {
			m.vigilaDobles++
			if m.vigilaDobles <= 16 {
				fmt.Fprintf(os.Stderr, "HV DOBLE paso=%d dir=0x%X ya estaba libre lr=0x%X\n",
					m.Pasos, dir, m.vigilaOrigen)
			}
			if m.vigilaDobles <= 4 {
				m.vuelcaHistoria(dir, 16, "doble")
			}
			return
		}
		if dir >= m.arenaTexturas && dir < m.Memoria.Tamano() {
			m.vigilaArena++
			return
		}
		m.vigilaDesconocidos++
		if m.vigilaDesconocidos <= 16 {
			fmt.Fprintf(os.Stderr, "HV DESCONOCIDO paso=%d dir=0x%X free sin reserva registrada lr=0x%X\n",
				m.Pasos, dir, m.vigilaOrigen)
		}
		return
	}
	delete(m.vigilaVivos, dir)
	m.vigilaDesmarcaPaginas(dir, bloque.longitud, bloque.id)
	m.registraHistoria('L', bloque.id, dir, bloque.longitud, m.vigilaOrigen)
	m.trazaEvento("op=L id=%d dir=0x%X len=%d lr=0x%X", bloque.id, dir, bloque.longitud, m.vigilaOrigen)
	if m.heapEsBump() {
		// En bump el bloque no se reutiliza nunca: vigilarlo solo acumularía
		// huellas sin posibilidad de reuso. Pero un segundo free de la MISMA
		// dirección sí es una doble liberación genuina y se delata.
		if m.vigilaLibresBump == nil {
			m.vigilaLibresBump = make(map[uint32]bool)
		}
		if m.vigilaLibresBump[dir] {
			m.vigilaDobles++
			if m.vigilaDobles <= 16 {
				fmt.Fprintf(os.Stderr, "HV DOBLE paso=%d dir=0x%X ya estaba libre lr=0x%X (bump)\n",
					m.Pasos, dir, m.vigilaOrigen)
			}
		} else if len(m.vigilaLibresBump) < 4<<20 {
			m.vigilaLibresBump[dir] = true
		}
		return
	}
	h := m.vigilaNuevaHuella(bloque.id, dir, bloque.longitud, bloque.lr, m.Pasos)
	m.vigilaHuecos = append(m.vigilaHuecos, h)
	m.vigilaOrdena()
	if m.vigilaCopiaUsada > vigilaCopiaTotal {
		m.vigilaSueltaCopias()
	}
}

// vigilaNuevaHuella captura el contenido actual de un rango libre.
func (m *Maquina) vigilaNuevaHuella(id, dir, longitud, lr uint32, liberado uint64) huecoHeap {
	h := huecoHeap{id: id, dir: dir, longitud: longitud, lr: lr, liberado: liberado}
	datos := m.rangoHeap(dir, longitud)
	if datos == nil {
		return h
	}
	h.huella = huellaHeap(datos)
	if longitud <= vigilaCopiaMaxima && uint64(m.vigilaCopiaUsada)+uint64(longitud) <= vigilaCopiaTotal {
		h.copia = append([]byte(nil), datos...)
		m.vigilaCopiaUsada += longitud
	}
	return h
}

// vigilaSueltaCopias descarta las copias más antiguas cuando se supera el
// presupuesto: se conserva la huella (comparación solo de bloque exacto).
func (m *Maquina) vigilaSueltaCopias() {
	for k := range m.vigilaHuecos {
		if m.vigilaCopiaUsada <= vigilaCopiaTotal {
			return
		}
		if c := m.vigilaHuecos[k].copia; c != nil {
			m.vigilaCopiaUsada -= uint32(len(c))
			m.vigilaHuecos[k].copia = nil
		}
	}
}

func (m *Maquina) vigilaOrdena() {
	sort.Slice(m.vigilaHuecos, func(i, j int) bool { return m.vigilaHuecos[i].dir < m.vigilaHuecos[j].dir })
}

// vigilaHuecoEn indica si dir cae dentro de un hueco registrado. Los huecos
// están ordenados y son disjuntos: basta el último que empieza antes de dir.
func (m *Maquina) vigilaHuecoEn(dir uint32) bool {
	k := sort.Search(len(m.vigilaHuecos), func(k int) bool { return m.vigilaHuecos[k].dir > dir })
	if k == 0 {
		return false
	}
	h := &m.vigilaHuecos[k-1]
	return dir < h.dir+h.longitud
}

// vigilaDentroDeVivo indica si dir cae dentro de un bloque vivo sin ser su base.
func (m *Maquina) vigilaDentroDeVivo(dir uint32) bool {
	for _, id := range m.vigilaPaginas[dir>>12] {
		b := m.vigilaVivos[m.vigilaDirPorID(id)]
		if b != nil && dir >= b.dir && dir < b.dir+b.longitud {
			return true
		}
	}
	return false
}

// vigilaTick revisa periódicamente las huellas pendientes: una escritura
// tardía se detecta aunque el bloque no se reutilice.
func (m *Maquina) vigilaTick() {
	if !m.vigilaActiva() || m.Pasos&(vigilaRevisaCada-1) != 0 || len(m.vigilaHuecos) == 0 {
		return
	}
	presupuesto := 8 << 20 // bytes revisados por tick
	n := len(m.vigilaHuecos)
	for k := 0; k < n && k < vigilaRevisaLote; k++ {
		i := (int(m.vigilaCursor) + k) % n
		h := &m.vigilaHuecos[i]
		if h.informado || int(h.longitud) > presupuesto {
			continue
		}
		presupuesto -= int(h.longitud)
		m.vigilaComparaTramo(h, h.dir, h.longitud, 0)
		if presupuesto == 0 {
			break
		}
	}
	m.vigilaCursor += vigilaRevisaLote
}

// ResumenVigila resume el diagnóstico del vigilante para el comando heap.
func (m *Maquina) ResumenVigila() string {
	if !m.vigilaActiva() {
		return "vigila=off"
	}
	return fmt.Sprintf("vigila=on vivos=%d huecos=%d copiaKB=%d uaf=%d solapes=%d dobles=%d interiores=%d desconocidos=%d arena=%d",
		len(m.vigilaVivos), len(m.vigilaHuecos), m.vigilaCopiaUsada>>10,
		m.vigilaUAF, m.vigilaSolapes, m.vigilaDobles, m.vigilaInteriores, m.vigilaDesconocidos, m.vigilaArena)
}

// HistoriaHeap describe qué asignaciones vivas ocupan dir: es la consulta que
// relaciona una estructura física con su bloque del heap.
func (m *Maquina) HistoriaHeap(dir uint32) string {
	if !m.vigilaActiva() {
		return ""
	}
	if b := m.vigilaVivos[dir]; b != nil {
		return fmt.Sprintf("vivo id=%d dir=0x%X len=%d lr=0x%X paso=%d", b.id, b.dir, b.longitud, b.lr, b.paso)
	}
	for _, b := range m.vigilaVivos {
		if dir > b.dir && dir < b.dir+b.longitud {
			return fmt.Sprintf("interior de vivo id=%d dir=0x%X len=%d lr=0x%X paso=%d +0x%X",
				b.id, b.dir, b.longitud, b.lr, b.paso, dir-b.dir)
		}
	}
	for k := range m.vigilaHuecos {
		h := &m.vigilaHuecos[k]
		if dir >= h.dir && dir < h.dir+h.longitud {
			return fmt.Sprintf("libre id=%d dir=0x%X len=%d lr=0x%X liberado=%d", h.id, h.dir, h.longitud, h.lr, h.liberado)
		}
	}
	return fmt.Sprintf("sin registro para 0x%X", dir)
}
