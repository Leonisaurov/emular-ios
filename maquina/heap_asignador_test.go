package maquina

// Pruebas del asignador del heap simulado: reutilización, conservación,
// alineación, doble liberación, fusión y vigilante de use-after-free.

import (
	"math/rand"
	"testing"
)

// nuevaConMapa crea una máquina que usa el asignador de mapa (primera
// adaptación con fusión). Con memoria pequeña el modo por defecto es bump
// (heap.go:heapEsBump), así que se simula la marca de la build grande.
func nuevaConMapa(t *testing.T, tamano uint32) *Maquina {
	t.Helper()
	if tamano <= 0x81B48 {
		t.Fatalf("memoria 0x%X: el modo mapa necesita más de 0x81B48", tamano)
	}
	m := Nueva(tamano)
	m.Memoria.Escribir32(0x81B44, 0x819A0)
	if m.heapEsBump() {
		t.Fatal("se esperaba el asignador de mapa")
	}
	return m
}

func reservarTest(t *testing.T, m *Maquina, n uint32) uint32 {
	t.Helper()
	dir := m.reservarHeap(n)
	if dir == 0 {
		t.Fatalf("reserva de %d bytes falló", n)
	}
	return dir
}

// TestHeapAlineacionYTamanos: toda reserva es múltiplo de 16 y no pisa a las
// anteriores.
func TestHeapAlineacionYTamanos(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	var previos []struct{ dir, fin uint32 }
	for n := uint32(1); n <= 200; n++ {
		dir := reservarTest(t, m, n)
		if dir%alineacionHeap != 0 {
			t.Fatalf("reserva %d no alineada: 0x%X", n, dir)
		}
		longitud := alinearHeap(n)
		for _, p := range previos {
			if dir < p.fin && p.dir < dir+longitud {
				t.Fatalf("reserva %d en 0x%X solapa con [0x%X,0x%X)", n, dir, p.dir, p.fin)
			}
		}
		previos = append(previos, struct{ dir, fin uint32 }{dir, dir + longitud})
	}
}

// TestHeapReutilizaBloqueLiberado fija la política observable: un bloque
// liberado se vuelve a entregar (primera adaptación) antes que ampliar el
// heap, que es la diferencia de fondo con el modo bump.
func TestHeapReutilizaBloqueLiberado(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	a := reservarTest(t, m, 0x40)
	b := reservarTest(t, m, 0x40)
	m.liberarHeap(a)
	c := reservarTest(t, m, 0x40)
	if c != a {
		t.Fatalf("esperaba reutilizar 0x%X, se entregó 0x%X (b=0x%X)", a, c, b)
	}
}

// TestHeapFusionDeHuecosContiguos: tras liberar dos bloques contiguos, una
// reserva del doble de tamaño cabe en el hueco fusionado.
func TestHeapFusionDeHuecosContiguos(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	a := reservarTest(t, m, 0x40)
	b := reservarTest(t, m, 0x40)
	fin := reservarTest(t, m, 0x40)
	m.liberarHeap(a)
	m.liberarHeap(b)
	c := reservarTest(t, m, 0x80)
	if c != a {
		t.Fatalf("esperaba el hueco fusionado en 0x%X, se entregó 0x%X (fin=0x%X)", a, c, fin)
	}
}

// TestHeapConservacionDeDatosVivos: liberar y reutilizar otros bloques no
// altera el contenido de los bloques vivos.
func TestHeapConservacionDeDatosVivos(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	const n = 8
	dirs := make([]uint32, n)
	for i := 0; i < n; i++ {
		dirs[i] = reservarTest(t, m, 0x100)
		for k := uint32(0); k < 0x100; k += 4 {
			m.Memoria.Escribir32(dirs[i]+k, uint32(i)*1000+k)
		}
	}
	// Libera los pares y vuelve a reservar ese tamaño (reutilización).
	for i := 0; i < n; i += 2 {
		m.liberarHeap(dirs[i])
	}
	for i := 0; i < n; i += 2 {
		d := reservarTest(t, m, 0x100)
		for k := uint32(0); k < 0x100; k += 4 {
			m.Memoria.Escribir32(d+k, 0xFFFFFFFF)
		}
	}
	for i := 1; i < n; i += 2 {
		for k := uint32(0); k < 0x100; k += 4 {
			if got, exp := m.Memoria.Leer32(dirs[i]+k), uint32(i)*1000+k; got != exp {
				t.Fatalf("bloque %d byte %d = 0x%X, esperado 0x%X (contenido vivo pisado)", i, k, got, exp)
			}
		}
	}
}

// TestHeapDobleLiberacionNoCorrompe: liberar dos veces el mismo puntero
// mientras el bloque sigue libre se ignora (sin duplicarlo en el mapa ni
// corromper bloques vivos).
//
// Límite declarado: si el bloque ya fue reutilizado por otro dueño, el segundo
// free es indistinguible de un free legítimo del nuevo dueño (el puntero no
// lleva generación) y ningún asignador basado en punteros puede detectarlo;
// lo que evita el daño es la política de reutilización (ver el UAF del
// subsistema de sonido en docs/REGISTRO.md).
func TestHeapDobleLiberacionNoCorrompe(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	a := reservarTest(t, m, 0x40)
	b := reservarTest(t, m, 0x40)
	m.liberarHeap(a)
	m.liberarHeap(a) // segunda liberación: el bloque ya estaba libre
	m.Memoria.Escribir32(b, 0x12345678)
	c := reservarTest(t, m, 0x40)
	if c != a {
		t.Fatalf("esperaba reutilizar 0x%X, se entregó 0x%X", a, c)
	}
	if m.Memoria.Leer32(b) != 0x12345678 {
		t.Fatal("el contenido del bloque vivo cambió")
	}
	if len(m.heapMapa) != 2 {
		t.Fatalf("heapMapa=%d bloques, esperado 2 (b vivo y c vivo)", len(m.heapMapa))
	}
}

// TestHeapReallocCreceConserva: realloc a mayor tamaño copia el contenido
// anterior y no entrega memoria solapada.
func TestHeapReallocCreceConserva(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	a := reservarTest(t, m, 0x40)
	for k := uint32(0); k < 0x40; k += 4 {
		m.Memoria.Escribir32(a+k, 0xA0+k)
	}
	b := m.redimensionarHeap(a, 0x200, 0x1234)
	if b == 0 {
		t.Fatal("realloc falló")
	}
	for k := uint32(0); k < 0x40; k += 4 {
		if got := m.Memoria.Leer32(b + k); got != 0xA0+k {
			t.Fatalf("realloc perdió el byte %d: 0x%X", k, got)
		}
	}
	c := reservarTest(t, m, 0x200)
	if c >= b && c < b+0x200 {
		t.Fatalf("nueva reserva 0x%X dentro del bloque reallocado 0x%X", c, b)
	}
}

// TestHeapReallocDePunteroLiberadoNoLiberaElNuevo: realloc de un puntero ya
// liberado (comportamiento indefinido en C) no debe dejar libre el bloque
// recién entregado.
func TestHeapReallocDePunteroLiberadoNoLiberaElNuevo(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	a := reservarTest(t, m, 0x100)
	m.liberarHeap(a)
	b := m.redimensionarHeap(a, 0x200, 0)
	if b == 0 {
		t.Fatal("realloc falló")
	}
	c := reservarTest(t, m, 0x200)
	if c == b {
		t.Fatal("realloc de puntero liberado liberó el bloque recién entregado")
	}
}

// TestHeapVigilanteDetectaEscrituraTardia: escribir en un bloque liberado que
// luego se reutiliza se cuenta como UAF.
func TestHeapVigilanteDetectaEscrituraTardia(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	m.vigilaActivo = true
	m.vigilaVivos = map[uint32]*huecoHeap{}
	m.vigilaPaginas = map[uint32][]uint32{}
	a := reservarTest(t, m, 0x40)
	m.liberarHeap(a)
	m.Memoria.Escribir32(a+8, 0xDEADBEEF)
	_ = reservarTest(t, m, 0x40)
	if m.vigilaUAF != 1 {
		t.Fatalf("uaf=%d, esperado 1", m.vigilaUAF)
	}
}

// TestHeapVigilanteSinFalsosPositivos: reutilizar sin escribir de más no
// informa UAF ni solapes.
func TestHeapVigilanteSinFalsosPositivos(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	m.vigilaActivo = true
	m.vigilaVivos = map[uint32]*huecoHeap{}
	m.vigilaPaginas = map[uint32][]uint32{}
	for i := 0; i < 50; i++ {
		a := reservarTest(t, m, 0x30)
		m.liberarHeap(a)
	}
	if m.vigilaUAF != 0 || m.vigilaSolapes != 0 {
		t.Fatalf("uaf=%d solapes=%d, esperado 0/0", m.vigilaUAF, m.vigilaSolapes)
	}
}

// TestHeapVigilanteDetectaSolape: si dos reservas vivas comparten rango, el
// vigilante lo informa aunque el asignador lo permita.
func TestHeapVigilanteDetectaSolape(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	m.vigilaActivo = true
	m.vigilaVivos = map[uint32]*huecoHeap{}
	m.vigilaPaginas = map[uint32][]uint32{}
	// Inyecta a mano un bloque vivo en la página donde caerá la próxima
	// reserva (el frente del heap): simula la corrupción que el vigilante
	// debe delatar.
	frente := m.heap
	m.vigilaID++
	m.vigilaVivos[frente] = &huecoHeap{id: m.vigilaID, dir: frente, longitud: 0x10}
	m.vigilaPaginas[frente>>12] = []uint32{m.vigilaID}
	_ = reservarTest(t, m, 0x10)
	if m.vigilaSolapes == 0 {
		t.Fatal("no se detectó el solape inyectado")
	}
}

// TestHeapSecuenciaAleatoriaSinSolape somete al asignador de mapa a una
// secuencia determinista de reservas, escrituras y liberaciones de tamaños
// variados y comprueba contra un modelo sombra que ningún bloque vivo se
// solapa ni pierde su contenido.
func TestHeapSecuenciaAleatoriaSinSolape(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	r := rand.New(rand.NewSource(7))
	var vivos []struct {
		dir   uint32
		datos []byte
	}
	escribe := func(dir uint32, datos []byte) {
		for k := range datos {
			m.Memoria.Escribir8(dir+uint32(k), datos[k])
		}
	}
	for i := 0; i < 3000; i++ {
		if len(vivos) > 0 && r.Intn(100) < 45 {
			k := r.Intn(len(vivos))
			m.liberarHeap(vivos[k].dir)
			vivos[k] = vivos[len(vivos)-1]
			vivos = vivos[:len(vivos)-1]
		} else {
			n := uint32(16 * (1 + r.Intn(64)))
			dir := m.reservarHeap(n)
			if dir == 0 {
				continue // memoria agotada: válido
			}
			for _, v := range vivos {
				if dir < v.dir+uint32(len(v.datos)) && v.dir < dir+n {
					t.Fatalf("paso %d: reserva [0x%X,+%d) solapa con [0x%X,+%d)",
						i, dir, n, v.dir, len(v.datos))
				}
			}
			datos := make([]byte, n)
			for k := range datos {
				datos[k] = byte(r.Intn(256))
			}
			escribe(dir, datos)
			vivos = append(vivos, struct {
				dir   uint32
				datos []byte
			}{dir, datos})
		}
		for _, v := range vivos {
			for k, b := range v.datos {
				if got := m.Memoria.Leer8(v.dir + uint32(k)); got != b {
					t.Fatalf("paso %d: bloque 0x%X byte %d = 0x%X, esperado 0x%X",
						i, v.dir, k, got, b)
				}
			}
		}
	}
}

// TestHeapReinicioLimpiaElMapa: tras reiniciar la máquina, el asignador no
// puede conservar bloques de la vida anterior: el frente vuelve a la base y
// una reserva nueva se solaparía con ellos (dos dueños de la misma dirección).
func TestHeapReinicioLimpiaElMapa(t *testing.T) {
	m := nuevaConMapa(t, 0x100000)
	_ = reservarTest(t, m, 0x100) // queda vivo a propósito
	if len(m.heapMapa) == 0 {
		t.Fatal("la reserva no entró en el mapa")
	}
	m.reiniciarEstado(0x100000)
	if len(m.heapMapa) != 0 {
		t.Fatalf("heapMapa conserva %d bloques tras reiniciar", len(m.heapMapa))
	}
	m.Memoria.Escribir32(0x81B44, 0x819A0)
	if dir := reservarTest(t, m, 0x100); dir != m.heap-0x100 {
		t.Fatalf("la primera reserva tras reiniciar fue 0x%X, esperada 0x%X", dir, m.heap-0x100)
	}
}

// TestHeapBumpNoAcumulaHuecos: en bump los frees no dejan huellas porque la
// memoria no se reutiliza.
func TestHeapBumpNoAcumulaHuecos(t *testing.T) {
	m := Nueva(0x10000) // memoria pequeña: bump
	if !m.heapEsBump() {
		t.Skip("se esperaba bump")
	}
	m.vigilaActivo = true
	m.vigilaVivos = map[uint32]*huecoHeap{}
	m.vigilaPaginas = map[uint32][]uint32{}
	for i := 0; i < 10; i++ {
		a := reservarTest(t, m, 0x40)
		m.liberarHeap(a)
	}
	if len(m.vigilaHuecos) != 0 || len(m.vigilaVivos) != 0 {
		t.Fatalf("huecos=%d vivos=%d en bump", len(m.vigilaHuecos), len(m.vigilaVivos))
	}
}
