package maquina

import (
	"testing"
	"time"
)

// E6: el registro de canarios debe contener solo bloques vivos. Antes, cada
// malloc/calloc hacía append y _free no retiraba la entrada (E4 midió
// +240.000 bytes por ventana de 20.000 ciclos). Estos tests fijan la semántica
// nueva: borrado O(1) por índice Dir→posición, canarios y BloqueDe sobre
// bloques vivos, y coste lineal en series largas de malloc/free.

func registroCanarioMaquina(t *testing.T, mapa bool) *Maquina {
	t.Helper()
	m := Nueva(0x400000)
	if mapa {
		// heapEsBump (heap.go:26-34): tamaño > 0x81B48 y este centinela
		// activan el asignador de primera adaptación, como en maquina_test.go.
		m.Memoria.Escribir32(0x81B44, 0x819A0)
	}
	return m
}

func mallocCanario(t *testing.T, m *Maquina, n uint32) uint32 {
	t.Helper()
	m.Registros.R[0] = n
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc(%d): %v", n, err)
	}
	dir := m.Registros.R[0]
	if dir == 0 {
		t.Fatalf("malloc(%d) devolvió 0", n)
	}
	return dir
}

func freeCanario(t *testing.T, m *Maquina, dir uint32) {
	t.Helper()
	m.Registros.R[0] = dir
	if err := m.Llamar("_free"); err != nil {
		t.Fatalf("free(0x%X): %v", dir, err)
	}
}

// (i) Tras N ciclos malloc/free el registro no crece: como máximo un bloque
// vivo a la vez, con el índice coherente en cada paso.
func TestRegistroCanarioSoloBloquesVivos(t *testing.T) {
	defer conCanario(t)()

	m := registroCanarioMaquina(t, false) // bump, igual que la medición E4
	const ciclos = 5000
	maxVivos := 0
	for k := 0; k < ciclos; k++ {
		dir := mallocCanario(t, m, 0x8)
		vivos := len(m.heapBloques)
		if vivos > maxVivos {
			maxVivos = vivos
		}
		if vivos != 1 || len(m.heapIndice) != 1 {
			t.Fatalf("ciclo %d tras malloc: heapBloques=%d índice=%d, esperado 1/1",
				k, vivos, len(m.heapIndice))
		}
		if m.heapIndice[dir] != 0 || m.heapBloques[0].Dir != dir {
			t.Fatalf("ciclo %d: índice incoherente para dir=0x%X: %d / bloque=0x%X",
				k, dir, m.heapIndice[dir], m.heapBloques[0].Dir)
		}
		freeCanario(t, m, dir)
		if len(m.heapBloques) != 0 || len(m.heapIndice) != 0 {
			t.Fatalf("ciclo %d tras free: heapBloques=%d índice=%d, esperado 0/0",
				k, len(m.heapBloques), len(m.heapIndice))
		}
	}
	if maxVivos > 1 {
		t.Fatalf("el registro creció hasta %d bloques vivos en %d ciclos malloc/free", maxVivos, ciclos)
	}
	t.Logf("%d ciclos malloc/free: máximo %d bloque vivo, registro final=%d índice=%d",
		ciclos, maxVivos, len(m.heapBloques), len(m.heapIndice))
}

// La misma invariante con el asignador de mapa, donde liberarHeap sí reclama
// y reservarHeap puede reutilizar la dirección liberada: el índice debe
// sobrevivir a esa reutilización sin entradas duplicadas.
func TestRegistroCanarioMapaReutilizaDireccion(t *testing.T) {
	defer conCanario(t)()

	m := registroCanarioMaquina(t, true)
	primero := mallocCanario(t, m, 0x8)
	freeCanario(t, m, primero)
	if len(m.heapBloques) != 0 || len(m.heapIndice) != 0 {
		t.Fatalf("tras free: heapBloques=%d índice=%d, esperado 0/0",
			len(m.heapBloques), len(m.heapIndice))
	}
	segundo := mallocCanario(t, m, 0x8)
	if segundo != primero {
		t.Fatalf("segundo malloc=0x%X, esperado reutilizar 0x%X", segundo, primero)
	}
	if len(m.heapBloques) != 1 || len(m.heapIndice) != 1 ||
		m.heapBloques[0].Dir != segundo || m.heapIndice[segundo] != 0 {
		t.Fatalf("índice tras reutilizar 0x%X: bloques=%v índice=%v",
			segundo, m.heapBloques, m.heapIndice)
	}
	freeCanario(t, m, segundo)
	if len(m.heapBloques) != 0 || len(m.heapIndice) != 0 {
		t.Fatalf("tras el segundo free: heapBloques=%d índice=%d, esperado 0/0",
			len(m.heapBloques), len(m.heapIndice))
	}
}

// (ii) comprobarCanarios sigue detectando un canario roto de un bloque vivo,
// y heapRotos conserva la copia histórica tras liberar ese bloque.
func TestRegistroCanarioRotoBloqueVivo(t *testing.T) {
	defer conCanario(t)()

	m := registroCanarioMaquina(t, false)
	dir := mallocCanario(t, m, 0x8)
	b := m.heapBloques[0]

	romper := func(bloque BloqueHeap) {
		for k := uint32(0); k < 16; k++ {
			m.Memoria.Escribir8(bloque.Dir+bloque.Longitud+k, 0x00)
		}
	}
	romper(b)
	m.heapRotos = nil
	m.comprobarCanarios()
	if rotos := m.CanariosRotos(); len(rotos) != 1 || rotos[0].Dir != b.Dir {
		t.Fatalf("canario roto no detectado en bloque vivo 0x%X: %v", b.Dir, rotos)
	}

	// Liberar el bloque roto vacía el registro pero no borra la evidencia.
	freeCanario(t, m, dir)
	if len(m.heapBloques) != 0 || len(m.heapIndice) != 0 {
		t.Fatalf("tras free: heapBloques=%d índice=%d, esperado 0/0",
			len(m.heapBloques), len(m.heapIndice))
	}
	if rotos := m.CanariosRotos(); len(rotos) != 1 || rotos[0].Dir != b.Dir {
		t.Fatalf("heapRotos perdió la copia histórica de 0x%X: %v", b.Dir, rotos)
	}

	// Un bloque nuevo, también roto, se detecta igual: el registro no queda
	// ciego tras la retirada del anterior.
	nuevo := mallocCanario(t, m, 0x8)
	romper(m.heapBloques[0])
	m.comprobarCanarios()
	rotos := m.CanariosRotos()
	if len(rotos) != 2 || rotos[1].Dir != nuevo {
		t.Fatalf("canario del bloque vivo nuevo 0x%X no detectado: %v", nuevo, rotos)
	}
	t.Logf("detectados %d canarios rotos: histórico=0x%X vivo=0x%X", len(rotos), b.Dir, nuevo)
}

// (iii) BloqueDe devuelve datos/canario para un bloque vivo y fuera tras free.
// Es el contrato que usa el volcado de IOS_FAULT (main.go:2868).
func TestRegistroCanarioBloqueDeVivoYLibre(t *testing.T) {
	defer conCanario(t)()

	m := registroCanarioMaquina(t, false)
	dir := mallocCanario(t, m, 0x8)
	b := m.heapBloques[0]

	if blk, donde := m.BloqueDe(b.Dir + 4); donde != "datos" || blk.Dir != b.Dir {
		t.Fatalf("BloqueDe(datos)=%v/%s, esperado bloque 0x%X/datos", blk, donde, b.Dir)
	}
	if blk, donde := m.BloqueDe(b.Dir + b.Longitud + 8); donde != "canario" || blk.Dir != b.Dir {
		t.Fatalf("BloqueDe(canario)=%v/%s, esperado bloque 0x%X/canario", blk, donde, b.Dir)
	}

	freeCanario(t, m, dir)
	if blk, donde := m.BloqueDe(b.Dir + 4); donde != "fuera" || blk.Dir != 0 {
		t.Fatalf("BloqueDe(datos liberado)=%v/%s, esperado fuera", blk, donde)
	}
	if blk, donde := m.BloqueDe(b.Dir + b.Longitud + 8); donde != "fuera" || blk.Dir != 0 {
		t.Fatalf("BloqueDe(canario liberado)=%v/%s, esperado fuera", blk, donde)
	}
}

// (iv) 20.000 malloc/free completan en décimas de segundo: con búsqueda
// lineal por free sería cuadrático; con el índice es O(1) amortizado.
func TestRegistroCanarioRendimiento(t *testing.T) {
	defer conCanario(t)()

	m := registroCanarioMaquina(t, false)
	const ciclos = 20000
	inicio := time.Now()
	for k := 0; k < ciclos; k++ {
		dir := mallocCanario(t, m, 0x8)
		freeCanario(t, m, dir)
	}
	duracion := time.Since(inicio)
	t.Logf("%d ciclos malloc/free en %v (%.1f ns/ciclo); registro=%d índice=%d",
		ciclos, duracion, float64(duracion.Nanoseconds())/ciclos,
		len(m.heapBloques), len(m.heapIndice))
	if duracion > time.Second {
		t.Fatalf("%d ciclos tardaron %v; se esperaban décimas de segundo (coste O(n) por free)",
			ciclos, duracion)
	}
}

// C2: registrar dos veces la misma Dir no debe dejar entradas huérfanas. El
// guard de registrarBloqueCanario retira la anterior con swap por el último
// (O(1)), incluso si la Dir duplicada no era la última del slice.
func TestRegistroCanarioDirDuplicado(t *testing.T) {
	m := registroCanarioMaquina(t, false)

	// Caso simple: una sola Dir registrada dos veces (la segunda gana).
	m.registrarBloqueCanario(0x2000, 0x10, 0x8000)
	m.registrarBloqueCanario(0x2000, 0x20, 0x9000)
	if len(m.heapBloques) != 1 || len(m.heapIndice) != 1 ||
		m.heapBloques[0].Dir != 0x2000 || m.heapBloques[0].Longitud != 0x20 ||
		m.heapIndice[0x2000] != 0 {
		t.Fatalf("doble registro: bloques=%v índice=%v, esperada una sola entrada 0x2000/0x20",
			m.heapBloques, m.heapIndice)
	}
	m.olvidarBloqueCanario(0x2000)
	if len(m.heapBloques) != 0 || len(m.heapIndice) != 0 {
		t.Fatalf("tras olvidar: bloques=%v índice=%v, esperado vacío", m.heapBloques, m.heapIndice)
	}

	// Duplicar la Dir del MEDIO fuerza el swap con el último: el desplazado
	// debe conservar su índice y la Dir duplicada debe quedar una sola vez.
	m.registrarBloqueCanario(0x1000, 0x10, 1)
	m.registrarBloqueCanario(0x2000, 0x10, 2)
	m.registrarBloqueCanario(0x3000, 0x10, 3)
	m.registrarBloqueCanario(0x2000, 0x30, 4)
	if len(m.heapBloques) != 3 || len(m.heapIndice) != 3 {
		t.Fatalf("doble registro con vivos: bloques=%d índice=%d, esperado 3/3: %v",
			len(m.heapBloques), len(m.heapIndice), m.heapBloques)
	}
	for dir, i := range m.heapIndice {
		if i < 0 || i >= len(m.heapBloques) || m.heapBloques[i].Dir != dir {
			t.Fatalf("índice incoherente Dir=0x%X -> %d: %v", dir, i, m.heapBloques)
		}
	}
	if got := m.heapBloques[m.heapIndice[0x2000]].Longitud; got != 0x30 {
		t.Fatalf("longitud re-registrada=0x%X, esperado 0x30", got)
	}
	if m.heapIndice[0x3000] != 1 || m.heapBloques[1].Dir != 0x3000 {
		t.Fatalf("swap rompió el índice del desplazado: %v / %v", m.heapIndice, m.heapBloques)
	}
	m.olvidarBloqueCanario(0x2000)
	if len(m.heapBloques) != 2 || len(m.heapIndice) != 2 {
		t.Fatalf("tras olvidar duplicado: bloques=%d índice=%d, esperado 2/2: %v",
			len(m.heapBloques), len(m.heapIndice), m.heapBloques)
	}
	for dir, i := range m.heapIndice {
		if i < 0 || i >= len(m.heapBloques) || m.heapBloques[i].Dir != dir {
			t.Fatalf("índice incoherente tras free Dir=0x%X -> %d: %v", dir, i, m.heapBloques)
		}
	}
	t.Logf("Dir duplicada: una sola entrada, swap y free coherentes (%d vivos)", len(m.heapBloques))
}

// realloc (E7) retira el bloque anterior y registra el nuevo en ambas ramas
// (bump y mapa), con Longitud=datos y canario dentro de la reserva. Antes de
// E7 el registro quedaba vacío: aquí se fija la semántica corregida; el
// contrato detallado (copia, crecimiento, encogido) está en
// heap_canario_realloc_test.go.
func TestRegistroCanarioRealloc(t *testing.T) {
	defer conCanario(t)()

	for _, caso := range []struct {
		nombre string
		mapa   bool
	}{
		{nombre: "bump", mapa: false},
		{nombre: "mapa", mapa: true},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			m := registroCanarioMaquina(t, caso.mapa)
			anterior := mallocCanario(t, m, 0x8)
			if len(m.heapBloques) != 1 {
				t.Fatalf("tras malloc: heapBloques=%d, esperado 1", len(m.heapBloques))
			}
			m.Registros.R[0] = anterior
			m.Registros.R[1] = 0x40
			if err := m.Llamar("_realloc"); err != nil {
				t.Fatalf("realloc: %v", err)
			}
			nuevo := m.Registros.R[0]
			if nuevo == 0 {
				t.Fatal("realloc devolvió 0")
			}
			if len(m.heapBloques) != 1 || len(m.heapIndice) != 1 ||
				m.heapBloques[0].Dir != nuevo || m.heapIndice[nuevo] != 0 {
				t.Fatalf("tras realloc: bloques=%v índice=%v, esperado solo 0x%X",
					m.heapBloques, m.heapIndice, nuevo)
			}
			if m.heapBloques[0].Longitud != 0x40 {
				t.Errorf("Longitud=%d, esperado datos=0x40", m.heapBloques[0].Longitud)
			}
			if blk, donde := m.BloqueDe(anterior); donde != "fuera" || blk.Dir != 0 {
				t.Fatalf("BloqueDe(bloque anterior 0x%X)=%v/%s, esperado fuera", anterior, blk, donde)
			}
			comprobarBloqueCanario(t, m, nuevo, 0x40, 0)
			t.Logf("%s: realloc 0x%X -> 0x%X; registro=%d índice=%d",
				caso.nombre, anterior, nuevo, len(m.heapBloques), len(m.heapIndice))
		})
	}
}
