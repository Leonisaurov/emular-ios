package maquina

import "testing"

// E7: realloc bajo IOS_HEAP_CANARIO. Antes del arreglo, redimensionarHeap
// (heap.go:171) reservaba sin contar el canario, copiaba alinearHeap(n) bytes
// (arrastrando los 0xC5 del bloque viejo como datos y leyendo más allá de
// ellos) y no registraba el bloque nuevo. Estos tests fijan el contrato nuevo:
// datos copiados solo hasta min(viejos, nuevos), canario al final de la
// reserva, registro con Longitud=datos, viejo retirado y comprobación limpia.
// Se ejecutan con el asignador bump y con el de mapa (registroCanarioMaquina).

func reallocCanario(t *testing.T, m *Maquina, dir, n uint32) uint32 {
	t.Helper()
	m.Registros.R[0] = dir
	m.Registros.R[1] = n
	if err := m.Llamar("_realloc"); err != nil {
		t.Fatalf("realloc(0x%X, %d): %v", dir, n, err)
	}
	return m.Registros.R[0]
}

// reservaDeDevuelve el final de la reserva física de dir: con bump, el puntero
// de heap; con mapa, el final del bloque de heapMapa que contiene dir.
func reservaDeDevuelve(t *testing.T, m *Maquina, dir uint32) uint32 {
	t.Helper()
	if m.heapEsBump() {
		return m.heap
	}
	for _, b := range m.heapMapa {
		if b.dir == dir && !b.libre {
			return b.dir + b.longitud
		}
	}
	t.Fatalf("dir=0x%X no aparece como bloque vivo en heapMapa: %v", dir, m.heapMapa)
	return 0
}

// comprobarBloqueCanario verifica el contrato completo de BloqueDe, registro,
// canario y comprobarCanarios sobre un bloque vivo devuelto por realloc.
func comprobarBloqueCanario(t *testing.T, m *Maquina, dir, datos, lr uint32) {
	t.Helper()
	if datos == 0 {
		datos = alinearHeap(0)
	}
	if blk, donde := m.BloqueDe(dir); donde != "datos" || blk.Dir != dir || blk.Longitud != datos {
		t.Fatalf("BloqueDe(0x%X)=%v/%s, esperado 0x%X/%d/datos", dir, blk, donde, dir, datos)
	}
	if len(m.heapIndice) != len(m.heapBloques) || len(m.heapBloques) == 0 {
		t.Fatalf("registro incoherente: bloques=%v índice=%v", m.heapBloques, m.heapIndice)
	}
	i, ok := m.heapIndice[dir]
	if !ok || i < 0 || i >= len(m.heapBloques) || m.heapBloques[i].Dir != dir {
		t.Fatalf("dir=0x%X no registrado: bloques=%v índice=%v", dir, m.heapBloques, m.heapIndice)
	}
	if m.heapBloques[i].Longitud != datos {
		t.Errorf("Longitud registrada=%d, esperado datos=%d", m.heapBloques[i].Longitud, datos)
	}
	if lr != 0 && m.heapBloques[i].LR != lr {
		t.Errorf("LR registrado=0x%X, esperado 0x%X", m.heapBloques[i].LR, lr)
	}
	for k := uint32(0); k < 16; k++ {
		if got := m.Memoria.Leer8(dir + datos + k); got != patronCanario {
			t.Errorf("canario[%d] en 0x%X = 0x%X, esperado 0x%X", k, dir+datos+k, got, patronCanario)
		}
	}
	if fin := reservaDeDevuelve(t, m, dir); uint64(dir)+uint64(datos)+16 > uint64(fin) {
		t.Errorf("canario [0x%X,0x%X) fuera de la reserva [0x%X,0x%X)",
			dir+datos, dir+datos+16, dir, fin)
	}
	if blk, donde := m.BloqueDe(dir + datos + 8); donde != "canario" || blk.Dir != dir {
		t.Errorf("BloqueDe(canario)=%v/%s, esperado 0x%X/canario", blk, donde, dir)
	}
	for k := uint32(0); k < datos; k++ {
		if got := m.Memoria.Leer8(dir + k); got == patronCanario {
			t.Errorf("byte de canario 0xC5 dentro de los datos en 0x%X", dir+k)
		}
	}
	m.heapRotos = nil
	m.comprobarCanarios()
	if rotos := m.CanariosRotos(); len(rotos) != 0 {
		t.Errorf("%d canarios rotos tras realloc: %v", len(rotos), rotos)
	}
}

func reallocCasos() []struct {
	nombre string
	mapa   bool
} {
	return []struct {
		nombre string
		mapa   bool
	}{
		{nombre: "bump", mapa: false},
		{nombre: "mapa", mapa: true},
	}
}

// (a) realloc(NULL, n) debe equivaler a malloc con canario: reserva datos+16,
// canario dentro, registro y BloqueDe coherentes, con el LR de la llamada.
func TestReallocCanarioNuloRegistraBloque(t *testing.T) {
	defer conCanario(t)()

	for _, caso := range reallocCasos() {
		t.Run(caso.nombre, func(t *testing.T) {
			m := registroCanarioMaquina(t, caso.mapa)
			m.Registros.R[14] = 0x9001
			dir := reallocCanario(t, m, 0, 12)
			if dir == 0 {
				t.Fatal("realloc(NULL, 12) devolvió 0")
			}
			if len(m.heapBloques) != 1 || len(m.heapIndice) != 1 {
				t.Fatalf("realloc(NULL): bloques=%v índice=%v, esperado un bloque", m.heapBloques, m.heapIndice)
			}
			comprobarBloqueCanario(t, m, dir, alinearHeap(12), 0x9001)
		})
	}
}

// (b) Crecer un bloque vivo: datos copiados intactos, sin 0xC5 en los datos
// nuevos, nuevo registrado, viejo retirado, LR heredado y comprobación limpia.
func TestReallocCanarioCreceCopiaDatosSinCanario(t *testing.T) {
	defer conCanario(t)()

	for _, caso := range reallocCasos() {
		t.Run(caso.nombre, func(t *testing.T) {
			m := registroCanarioMaquina(t, caso.mapa)
			m.Registros.R[14] = 0x1000
			anterior := mallocCanario(t, m, 8)
			for k := uint32(0); k < 8; k++ {
				m.Memoria.Escribir8(anterior+k, uint8(0x5A+k))
			}
			m.Registros.R[14] = 0x2000
			nuevo := reallocCanario(t, m, anterior, 64)
			if nuevo == 0 {
				t.Fatal("realloc a 64 devolvió 0")
			}
			if nuevo == anterior {
				t.Fatalf("realloc devolvió la dirección antigua 0x%X; debe reubicar el canario", anterior)
			}
			if len(m.heapBloques) != 1 || m.heapIndice[nuevo] != 0 {
				t.Fatalf("registro tras realloc: bloques=%v índice=%v, esperado solo 0x%X",
					m.heapBloques, m.heapIndice, nuevo)
			}
			comprobarBloqueCanario(t, m, nuevo, alinearHeap(64), 0x1000)
			if blk, donde := m.BloqueDe(anterior); donde != "fuera" || blk.Dir != 0 {
				t.Errorf("BloqueDe(viejo 0x%X)=%v/%s, esperado fuera", anterior, blk, donde)
			}
			for k := uint32(0); k < 8; k++ {
				if got := m.Memoria.Leer8(nuevo + k); got != uint8(0x5A+k) {
					t.Errorf("dato %d copiado = 0x%X, esperado 0x%X", k, got, 0x5A+k)
				}
			}
			for k := uint32(8); k < alinearHeap(64); k++ {
				if got := m.Memoria.Leer8(nuevo + k); got != 0 {
					t.Errorf("byte %d tras los datos viejos = 0x%X, esperado 0 (arrastre del canario o lectura fuera)",
						k, got)
				}
			}
		})
	}
}

// (c) El canario viejo se sobrescribe con 0xE7 a propósito: si la copia sigue
// leyendo alinearHeap(n) bytes desde el bloque viejo, ese 0xE7 (o el 0xC5
// original) aparece como dato del bloque nuevo. Tampoco puede pisarse el
// canario nuevo ni salirse de la reserva.
func TestReallocCanarioCreceSinArrastrarCanarioNiFuera(t *testing.T) {
	defer conCanario(t)()

	for _, caso := range reallocCasos() {
		t.Run(caso.nombre, func(t *testing.T) {
			m := registroCanarioMaquina(t, caso.mapa)
			anterior := mallocCanario(t, m, 8)
			datosViejos := m.heapBloques[0].Longitud
			for k := uint32(0); k < 16; k++ {
				m.Memoria.Escribir8(anterior+datosViejos+k, 0xE7)
			}
			nuevo := reallocCanario(t, m, anterior, 96)
			if nuevo == 0 {
				t.Fatal("realloc a 96 devolvió 0")
			}
			datos := alinearHeap(96)
			comprobarBloqueCanario(t, m, nuevo, datos, 0)
			for k := datosViejos; k < datos; k++ {
				if got := m.Memoria.Leer8(nuevo + k); got != 0 {
					t.Errorf("dato %d en 0x%X = 0x%X, esperado 0 (0xE7/0xC5 del bloque viejo arrastrado)",
						k, nuevo+k, got)
				}
			}
			if fin := reservaDeDevuelve(t, m, nuevo); uint64(nuevo)+uint64(datos)+16 != uint64(fin) {
				t.Errorf("fin de reserva=0x%X, esperado canario nuevo 0x%X", fin, nuevo+datos+16)
			}
		})
	}
}

// (d) Encoger: aunque se reubique, Longitud, registro, canario y BloqueDe
// deben quedar coherentes con los datos nuevos, no con los viejos.
func TestReallocCanarioEncogeMantieneRegistro(t *testing.T) {
	defer conCanario(t)()

	for _, caso := range reallocCasos() {
		t.Run(caso.nombre, func(t *testing.T) {
			m := registroCanarioMaquina(t, caso.mapa)
			anterior := mallocCanario(t, m, 64)
			for k := uint32(0); k < 64; k++ {
				m.Memoria.Escribir8(anterior+k, uint8(0x11+k))
			}
			nuevo := reallocCanario(t, m, anterior, 8)
			if nuevo == 0 {
				t.Fatal("realloc a 8 devolvió 0")
			}
			comprobarBloqueCanario(t, m, nuevo, alinearHeap(8), 0)
			for k := uint32(0); k < 8; k++ {
				if got := m.Memoria.Leer8(nuevo + k); got != uint8(0x11+k) {
					t.Errorf("dato %d tras encoger = 0x%X, esperado 0x%X", k, got, 0x11+k)
				}
			}
			if blk, donde := m.BloqueDe(anterior); donde != "fuera" || blk.Dir != 0 {
				t.Errorf("BloqueDe(viejo 0x%X)=%v/%s, esperado fuera", anterior, blk, donde)
			}
		})
	}
}

// Un puntero ajeno o ya liberado no debe provocar pánico ni dejar el registro
// sucio: se decide tratarlo como asignación nueva (sin copia, porque no hay
// forma segura de conocer la longitud anterior) y registrar el bloque nuevo
// con el LR de la llamada.
func TestReallocCanarioPunteroNoRegistrado(t *testing.T) {
	defer conCanario(t)()

	for _, caso := range reallocCasos() {
		t.Run(caso.nombre, func(t *testing.T) {
			m := registroCanarioMaquina(t, caso.mapa)
			m.Registros.R[14] = 0x9002
			dir := reallocCanario(t, m, 0xDEAD0000, 8)
			if dir == 0 {
				t.Fatal("realloc(pointer ajeno) devolvió 0")
			}
			comprobarBloqueCanario(t, m, dir, alinearHeap(8), 0x9002)

			libre := mallocCanario(t, m, 8)
			freeCanario(t, m, libre)
			if len(m.heapBloques) != 1 {
				t.Fatalf("tras free: bloques=%v, esperado solo el bloque ajeno", m.heapBloques)
			}
			m.Registros.R[14] = 0x9003
			dir2 := reallocCanario(t, m, libre, 8)
			if dir2 == 0 {
				t.Fatal("realloc(pointer liberado) devolvió 0")
			}
			if len(m.heapBloques) != 2 || len(m.heapIndice) != 2 {
				t.Fatalf("realloc tras free: bloques=%v índice=%v, esperado 2/2", m.heapBloques, m.heapIndice)
			}
			comprobarBloqueCanario(t, m, dir2, alinearHeap(8), 0x9003)
		})
	}
}

// Sin el flag, el camino es el histórico: la reserva no incluye canario, se
// copian alinearHeap(n) bytes en bump (o los bytes del bloque anterior en
// mapa), no hay registro y el avance del heap es el de siempre.
func TestReallocSinCanarioCaminoNormal(t *testing.T) {
	if heapCanario {
		t.Skip("este test describe el camino sin IOS_HEAP_CANARIO")
	}
	for _, caso := range reallocCasos() {
		t.Run(caso.nombre, func(t *testing.T) {
			m := registroCanarioMaquina(t, caso.mapa)
			inicio := m.heap
			anterior := mallocCanario(t, m, 8)
			for k := uint32(0); k < 8; k++ {
				m.Memoria.Escribir8(anterior+k, uint8(0xAA+k))
			}
			nuevo := reallocCanario(t, m, anterior, 64)
			if nuevo == 0 {
				t.Fatal("realloc sin canario devolvió 0")
			}
			if len(m.heapBloques) != 0 || len(m.heapIndice) != 0 {
				t.Fatalf("sin canario no debe haber registro: %v / %v", m.heapBloques, m.heapIndice)
			}
			if m.heap != inicio+16+64 {
				t.Errorf("heap=0x%X, esperado 0x%X (16+64 sin canario)", m.heap, inicio+16+64)
			}
			if caso.mapa {
				// El mapa copia solo la longitud del bloque anterior (16 B).
				for k := uint32(0); k < 16; k++ {
					esperado := uint8(0)
					if k < 8 {
						esperado = 0xAA + uint8(k)
					}
					if got := m.Memoria.Leer8(nuevo + k); got != esperado {
						t.Errorf("dato %d = 0x%X, esperado 0x%X", k, got, esperado)
					}
				}
			} else {
				// El bump copia alinearHeap(64)=64 B desde dir con el destino
				// desplazado 16 B: la copia se solapa y el patrón se repite
				// cada 16 B. Es la semántica histórica que debe conservarse.
				for k := uint32(0); k < 48; k++ {
					esperado := uint8(0)
					if k%16 < 8 {
						esperado = 0xAA + uint8(k%16)
					}
					if got := m.Memoria.Leer8(nuevo + 16 + k); got != esperado {
						t.Errorf("dato desplazado %d = 0x%X, esperado 0x%X (copia histórica de 64 B)",
							k, got, esperado)
					}
				}
			}
			dirNulo := reallocCanario(t, m, 0, 8)
			if dirNulo == 0 {
				t.Fatal("realloc(NULL,8) sin canario devolvió 0")
			}
			if caso.mapa {
				// El bloque liberado se reutiliza: el heap no avanza.
				if m.heap != inicio+16+64 {
					t.Errorf("mapa: heap=0x%X, esperado sin avance 0x%X", m.heap, inicio+16+64)
				}
			} else if m.heap != inicio+16+64+16 {
				t.Errorf("bump: heap=0x%X, esperado 0x%X", m.heap, inicio+16+64+16)
			}
		})
	}
}
