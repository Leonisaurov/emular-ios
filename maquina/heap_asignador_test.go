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
	// El frente arranca por encima de la marca de modo: en la app real la
	// marca vive en __DATA, por debajo del heap, pero en una memoria de
	// prueba pequeña el heap podría pisarla y el modo cambiaría a mitad.
	m.heap = 0x90000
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
	if heapCanario {
		t.Skip("mide el realloc histórico; con IOS_HEAP_CANARIO la rama es reallocConCanario")
	}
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
	if heapCanario {
		t.Skip("mide el realloc histórico; con IOS_HEAP_CANARIO la rama es reallocConCanario")
	}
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

// conPolitica deja la máquina con la política pedida y sus listas.
func conPolitica(t *testing.T, m *Maquina, politica string) *Maquina {
	t.Helper()
	m.heapPolitica = politica
	if politica == "clases" || politica == "hibrida" {
		m.heapListas = map[uint32][]uint32{}
		m.heapPorDir = map[uint32]int{}
	}
	return m
}

// nuevaConClases prepara la política de listas segregadas por clase.
func nuevaConClases(t *testing.T) *Maquina {
	return conPolitica(t, nuevaConMapa(t, 0x100000), "clases")
}

// TestHeapClasesNoMezclaTamanos: un bloque liberado solo se reutiliza en su
// misma clase de tamaño, nunca para otra (que es lo que deja a un puntero
// obsoleto de una clase corromper a otra).
func TestHeapClasesNoMezclaTamanos(t *testing.T) {
	m := nuevaConClases(t)
	a := reservarTest(t, m, 0x60) // 96 B, clase 6
	m.liberarHeap(a)
	b := reservarTest(t, m, 0x50) // 80 B, clase 5
	if b == a {
		t.Fatal("una petición de otra clase reutilizó el bloque liberado")
	}
	c := reservarTest(t, m, 0x5A) // 90 B → alineado 96, clase 6
	if c != a {
		t.Fatalf("la misma clase no reutilizó: 0x%X, esperado 0x%X", c, a)
	}
}

// TestHeapClasesConservacion: la política de clases conserva el contenido de
// los bloques vivos y no solapa.
func TestHeapClasesConservacion(t *testing.T) {
	m := nuevaConClases(t)
	var vivos []struct {
		dir   uint32
		datos []byte
	}
	for i := 0; i < 40; i++ {
		dir := reservarTest(t, m, uint32(16*(1+i%8)))
		datos := make([]byte, 16*(1+i%8))
		for k := range datos {
			datos[k] = byte(i*31 + k)
			m.Memoria.Escribir8(dir+uint32(k), datos[k])
		}
		vivos = append(vivos, struct {
			dir   uint32
			datos []byte
		}{dir, datos})
		if i%3 == 2 {
			m.liberarHeap(vivos[0].dir)
			vivos = vivos[1:]
		}
	}
	for _, v := range vivos {
		for k, b := range v.datos {
			if got := m.Memoria.Leer8(v.dir + uint32(k)); got != b {
				t.Fatalf("bloque 0x%X byte %d = 0x%X, esperado 0x%X", v.dir, k, got, b)
			}
		}
	}
}

// nuevaConHibrida prepara la política híbrida: clases para pequeños y
// primera adaptación con fusión para grandes.
func nuevaConHibrida(t *testing.T) *Maquina {
	return conPolitica(t, nuevaConMapa(t, 0x100000), "hibrida")
}

// TestHeapHibridaSeparaClases: los bloques pequeños solo se reutilizan en su
// clase; los grandes se fusionan y sirven peticiones grandes.
func TestHeapHibridaSeparaClases(t *testing.T) {
	m := nuevaConHibrida(t)
	a := reservarTest(t, m, 0x60) // 96 B clase 6
	m.liberarHeap(a)
	b := reservarTest(t, m, 0x50) // 80 B clase 5
	if b == a {
		t.Fatal("otra clase reutilizó el bloque pequeño")
	}
	c := reservarTest(t, m, 0x60)
	if c != a {
		t.Fatalf("la misma clase no reutilizó: 0x%X != 0x%X", c, a)
	}
	// Dos bloques grandes contiguos liberados se fusionan para una petición
	// del doble de tamaño.
	g1 := reservarTest(t, m, 0x2000)
	g2 := reservarTest(t, m, 0x2000)
	m.liberarHeap(g1)
	m.liberarHeap(g2)
	g3 := reservarTest(t, m, 0x4000)
	if g3 != g1 {
		t.Fatalf("los grandes no se fusionaron: 0x%X, esperado 0x%X", g3, g1)
	}
}

// TestHeapHibridaPequenoNoSeFusionaConGrande: un hueco pequeño no se entrega
// como parte de una petición grande ni se fusiona con vecinos grandes.
func TestHeapHibridaPequenoNoSeFusionaConGrande(t *testing.T) {
	m := nuevaConHibrida(t)
	p := reservarTest(t, m, 0x40)   // pequeño
	g := reservarTest(t, m, 0x1000) // grande, contiguo
	m.liberarHeap(p)
	m.liberarHeap(g)
	// El hueco grande mide 0x1000: una petición de 0x1040 no cabe en él si el
	// pequeño no se fusionó; debe salir del frente.
	h := reservarTest(t, m, 0x1040)
	if h == g {
		t.Fatal("el hueco pequeño se fusionó con el grande")
	}
	// Y el pequeño sigue disponible para su clase.
	if q := reservarTest(t, m, 0x40); q != p {
		t.Fatalf("el pequeño no se reutilizó en su clase: 0x%X != 0x%X", q, p)
	}
	// El grande sigue entero para una petición grande.
	if r := reservarTest(t, m, 0x1000); r != g {
		t.Fatalf("el grande no se reutilizó: 0x%X != 0x%X", r, g)
	}
}

// TestHeapExactaNoDivideHuecos: la política exacta solo reutiliza un hueco del
// mismo tamaño; una petición menor nunca parte un bloque liberado.
func TestHeapExactaNoDivideHuecos(t *testing.T) {
	m := conPolitica(t, nuevaConMapa(t, 0x100000), "exacta")
	a := reservarTest(t, m, 0x60)
	m.liberarHeap(a)
	b := reservarTest(t, m, 0x50)
	if b == a {
		t.Fatal("una petición menor partió el hueco de 0x60")
	}
	c := reservarTest(t, m, 0x60)
	if c != a {
		t.Fatalf("el hueco exacto no se reutilizó: 0x%X != 0x%X", c, a)
	}
}

// TestHeapEstructurasBullet reproduce el patrón de btAlignedAllocInternal
// (bloque crudo, puntero alineado con metadatos justo antes y liberación del
// original) con tamaños reales observados: proxies (~96 B), cuerpos rígidos
// (~544 B) y pools grandes. Comprueba conservación y ausencia de solapes en
// cada política.
func TestHeapEstructurasBullet(t *testing.T) {
	type bloque struct {
		original, alineado uint32
		datos              []byte
	}
	for _, politica := range []string{"", "exacta", "hibrida"} {
		t.Run("politica="+politica, func(t *testing.T) {
			m := conPolitica(t, nuevaConMapa(t, 0x400000), politica)
			r := rand.New(rand.NewSource(11))
			var vivos []bloque
			reservar := func(n, alineacion uint32) bloque {
				raw := reservarTest(t, m, n+alineacion+4)
				alin := (raw + alineacion - 1) &^ (alineacion - 1)
				m.Memoria.Escribir32(alin-4, raw)
				datos := make([]byte, n)
				for k := range datos {
					datos[k] = byte(r.Intn(256))
					m.Memoria.Escribir8(alin+uint32(k), datos[k])
				}
				return bloque{raw, alin, datos}
			}
			liberar := func(b bloque) {
				if got := m.Memoria.Leer32(b.alineado - 4); got != b.original {
					t.Fatalf("metadatos de alineación rotos: 0x%X != 0x%X", got, b.original)
				}
				m.liberarHeap(b.original)
			}
			for i := 0; i < 60; i++ {
				var n uint32
				switch i % 10 {
				case 0:
					n = 96 // proxy
				case 1, 2:
					n = 544 // cuerpo rígido
				case 3:
					n = 0x50020 // pool grande
				default:
					n = uint32(16 + r.Intn(300))
				}
				vivos = append(vivos, reservar(n, 16))
			}
			// Libera una parte y vuelve a reservar para forzar reutilización.
			for k := 0; k < len(vivos); k += 3 {
				liberar(vivos[k])
				vivos[k].datos = nil // liberado: ya no se verifica
			}
			for i := 0; i < 40; i++ {
				n := []uint32{96, 544, 32, 4096}[i%4]
				vivos = append(vivos, reservar(n, 16))
			}
			// Todo bloque vivo conserva sus datos.
			for _, b := range vivos {
				if b.datos == nil {
					continue
				}
				for k, v := range b.datos {
					if got := m.Memoria.Leer8(b.alineado + uint32(k)); got != v {
						t.Fatalf("bloque 0x%X byte %d = 0x%X, esperado 0x%X", b.alineado, k, got, v)
					}
				}
			}
		})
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
	m.heap = 0x90000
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
