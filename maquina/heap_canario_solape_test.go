package maquina

import "testing"

// E5: reproduce el solapamiento confirmado en E4. Con canario, el bloque A
// reserva alinearHeap(pedido) bytes (el +16 de dyld.go:3129 ya está dentro de
// esa reserva), pero escribía el canario en dir+longitud, es decir JUSTO TRAS
// el bloque. Con el asignador bump (heap.go:26-34) esa dirección es la del
// siguiente malloc: el canario de A queda en los primeros 16 bytes de B.
//
// heapCanario se lee al init del paquete (dyld.go:126), igual que en E3/E4;
// se fuerza con save/restore para que el test sea determinista tanto con
// `env IOS_HEAP_CANARIO=1 go test` como sin esa variable. No hay t.Parallel
// en este paquete, así que el global no puede cruzarse con otro test.
func conCanario(t *testing.T) func() {
	t.Helper()
	anterior := heapCanario
	heapCanario = true
	return func() { heapCanario = anterior }
}

func TestCanarioHeapMallocNoSolapaSiguienteBloque(t *testing.T) {
	defer conCanario(t)()

	m := Nueva(0x8000) // <= 0x81B48: bump garantizado (heap.go:26-34)

	// Bloque A por la ruta real de HLE.
	m.Registros.R[0] = 8
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc A: %v", err)
	}
	dirA := m.Registros.R[0]
	if dirA == 0 {
		t.Fatal("malloc A devolvió 0")
	}
	if len(m.heapBloques) != 1 {
		t.Fatalf("heapBloques=%d, esperado 1 (¿canario inactivo?)", len(m.heapBloques))
	}
	bloqueA := m.heapBloques[0]
	canarioA := bloqueA.Dir + bloqueA.Longitud
	finA := m.heap // final del bloque que reservó realmente el asignador bump

	if uint64(canarioA)+16 > uint64(finA) {
		t.Errorf("canario de A [0x%X,0x%X) fuera del bloque reservado [0x%X,0x%X) (Dir=0x%X Longitud=%d)",
			canarioA, canarioA+16, bloqueA.Dir, finA, bloqueA.Dir, bloqueA.Longitud)
	}

	// Bloque B por la misma ruta: con bump arranca justo donde acabó A.
	m.Registros.R[0] = 8
	if err := m.Llamar("_malloc"); err != nil {
		t.Fatalf("malloc B: %v", err)
	}
	dirB := m.Registros.R[0]
	if dirB == 0 {
		t.Fatal("malloc B devolvió 0")
	}
	if dirB < canarioA+16 {
		t.Errorf("solapamiento: B empieza en 0x%X pero el canario de A ocupa [0x%X,0x%X)",
			dirB, canarioA, canarioA+16)
	}

	// La app usa los primeros 16 bytes de B: no debe dañar el canario de A.
	for k := uint32(0); k < 16; k++ {
		m.Memoria.Escribir8(dirB+k, 0xAA)
	}
	m.heapRotos = nil
	m.comprobarCanarios()
	if rotos := m.CanariosRotos(); len(rotos) != 0 {
		t.Errorf("%d canarios rotos tras escribir B (A en 0x%X Longitud=%d, B en 0x%X)",
			len(rotos), dirA, bloqueA.Longitud, dirB)
	}

	t.Logf("A dir=0x%X Longitud=%d canario=[0x%X,0x%X) finReserva=0x%X; B dir=0x%X",
		dirA, bloqueA.Longitud, canarioA, canarioA+16, finA, dirB)
}

func TestCanarioHeapCallocCanarioDentroDelBloque(t *testing.T) {
	defer conCanario(t)()

	m := Nueva(0x8000)
	m.Registros.R[0] = 8
	m.Registros.R[1] = 1
	if err := m.Llamar("_calloc"); err != nil {
		t.Fatalf("calloc: %v", err)
	}
	dir := m.Registros.R[0]
	if dir == 0 {
		t.Fatal("calloc devolvió 0")
	}
	if len(m.heapBloques) != 1 {
		t.Fatalf("heapBloques=%d, esperado 1 (¿canario inactivo?)", len(m.heapBloques))
	}
	bloque := m.heapBloques[0]
	canario := bloque.Dir + bloque.Longitud

	for k := uint32(0); k < 16; k++ {
		if got := m.Memoria.Leer8(canario + k); got != patronCanario {
			t.Errorf("byte de canario %d en 0x%X = 0x%X, esperado 0x%X (Dir=0x%X Longitud=%d)",
				k, canario+k, got, patronCanario, bloque.Dir, bloque.Longitud)
		}
	}
	if uint64(canario)+16 > uint64(m.heap) {
		t.Errorf("canario [0x%X,0x%X) fuera del bloque reservado [0x%X,0x%X)",
			canario, canario+16, bloque.Dir, m.heap)
	}
	for k := uint32(0); k < 8; k++ {
		if got := m.Memoria.Leer8(dir + k); got != 0 {
			t.Errorf("dato %d de calloc en 0x%X = 0x%X, esperado 0", k, dir+k, got)
		}
	}
	m.heapRotos = nil
	m.comprobarCanarios()
	if rotos := m.CanariosRotos(); len(rotos) != 0 {
		t.Errorf("%d canarios rotos en un calloc recién hecho", len(rotos))
	}
	t.Logf("calloc dir=0x%X Longitud=%d canario=[0x%X,0x%X) finReserva=0x%X",
		dir, bloque.Longitud, canario, canario+16, m.heap)
}
