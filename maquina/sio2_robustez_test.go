package maquina

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

// TestIndicesDeObjetoSinTope comprueba que el parser de líneas i(...) del
// .sio2 mantiene su comportamiento normal y que una entrada sobredimensionada
// o mentida se omite sin memoria desbocada. Es el mismo patrón que E9 acotó en
// jpegDelNivel (jpeg_sio2.go:231) pero sobre indicesDeObjeto (maquina.go:1349).
func TestIndicesDeObjetoSinTope(t *testing.T) {
	const nombre = "pelota"
	const miembro = "object/pelota"
	const ruta = "Payload/Juego.app/level0.sio2"

	t.Run("normal", func(t *testing.T) {
		contenido := []byte("cabeza\n\ti( 3 0 1 2 )\n\ti( 3 4 5 65535 )\ntexto que no aplica\n")
		m := Nueva(0x10000)
		m.CargarRecursos(map[string][]byte{ruta: zipSio2(t, miembro, contenido)})
		esperado := []uint16{0, 1, 2, 4, 5, 65535}
		obtenido := m.indicesDeObjeto(nombre)
		if !reflect.DeepEqual(obtenido, esperado) {
			t.Fatalf("índices = %v, esperado %v", obtenido, esperado)
		}
		// La caché debe devolver exactamente lo mismo en la segunda llamada.
		if segunda := m.indicesDeObjeto(nombre); !reflect.DeepEqual(segunda, esperado) {
			t.Fatalf("índices en caché = %v, esperado %v", segunda, esperado)
		}
	})

	t.Run("sobreTope", func(t *testing.T) {
		// Entrada honesta de limiteEntradaSIO2+1 bytes: el ZIP declara su
		// tamaño real, así que archive/zip no la rechaza por mentir. Antes
		// del arreglo indicesDeObjeto la descomprimía entera en un
		// bytes.Buffer sin tope; ahora la omite por el tamaño declarado
		// antes de abrirla y, si eso fallara, por la lectura acotada.
		contenido := bytes.Repeat([]byte("X"), limiteEntradaSIO2+1)
		datosZIP := zipSio2(t, miembro, contenido)
		contenido = nil
		m := Nueva(0x10000)
		m.CargarRecursos(map[string][]byte{ruta: datosZIP})
		runtime.GC()
		var antes, despues runtime.MemStats
		runtime.ReadMemStats(&antes)
		inicio := time.Now()
		obtenido := m.indicesDeObjeto(nombre)
		transcurrido := time.Since(inicio)
		runtime.ReadMemStats(&despues)
		if len(obtenido) != 0 {
			t.Fatalf("entrada sobre el tope devolvió índices: %v", obtenido)
		}
		if crecio := despues.TotalAlloc - antes.TotalAlloc; crecio > 1<<20 {
			t.Fatalf("la lectura reservó %d bytes (> 1 MiB) para una entrada sobre el tope", crecio)
		}
		if transcurrido > 2*time.Second {
			t.Fatalf("el rechazo tardó %s", transcurrido)
		}
		t.Logf("entrada de %d bytes omitida en %s; heap asignado: %d bytes", limiteEntradaSIO2+1, transcurrido, despues.TotalAlloc-antes.TotalAlloc)
	})

	t.Run("zipQueMiente", func(t *testing.T) {
		// Go rechaza por sí solo un ZIP que declara menos de lo que expande
		// (archive/zip devuelve ErrFormat al superar UncompressedSize64),
		// igual que se documentó en E2 y E9. El tamaño declarado (8) no
		// dispara la precomprobación, pero el error de inflate sí se
		// comprueba ahora en lugar de ignorarse: la entrada se omite y no
		// se devuelve ningún índice. El corte propio se demuestra en
		// "sobreTope", donde el ZIP declara la verdad.
		const declarado = 8
		contenido := bytes.Repeat([]byte("A"), 1<<20)
		datosZIP := zipSio2(t, miembro, contenido)
		idx := bytes.Index(datosZIP, []byte{'P', 'K', 0x01, 0x02})
		if idx < 0 || idx+28 > len(datosZIP) {
			t.Fatal("no se encontró el directorio central del ZIP")
		}
		binary.LittleEndian.PutUint32(datosZIP[idx+24:idx+28], declarado)
		m := Nueva(0x10000)
		m.CargarRecursos(map[string][]byte{ruta: datosZIP})
		obtenido := m.indicesDeObjeto(nombre)
		if len(obtenido) != 0 {
			t.Fatalf("ZIP que declara %d y expande más devolvió índices: %v", declarado, obtenido)
		}
		t.Log("ZIP mentido omitido (ErrFormat de archive/zip)")
	})
}

// TestIndicesDeObjetoIPAReal ejerce el camino normal con el nivel real de la
// IPA de referencia mm3freeipad, sin copiar la IPA a memoria: se abre con
// zip.OpenReader y sólo se lee level0.sio2 (242.797 bytes). El objeto
// dfgdsgdfgg es el primero con líneas i(...) de ese nivel.
func TestIndicesDeObjetoIPAReal(t *testing.T) {
	rutaIPA := filepath.Join("..", "web", "ipa-ref", "mm3freeipad.ipa")
	zr, err := zip.OpenReader(rutaIPA)
	if err != nil {
		t.Skipf("IPA de referencia no disponible en %s: %v", rutaIPA, err)
	}
	defer zr.Close()

	const rutaSIO2 = "Payload/mm3freeipad.app/level0.sio2"
	var sio2 []byte
	for _, f := range zr.File {
		if f.Name != rutaSIO2 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("abrir %s en la IPA: %v", rutaSIO2, err)
		}
		sio2, err = io.ReadAll(io.LimitReader(rc, limiteEntradaSIO2+1))
		_ = rc.Close()
		if err != nil {
			t.Fatalf("leer %s: %v", rutaSIO2, err)
		}
		break
	}
	if len(sio2) == 0 {
		t.Fatalf("%s no contiene %s", rutaIPA, rutaSIO2)
	}

	m := Nueva(0x10000)
	m.CargarRecursos(map[string][]byte{rutaSIO2: sio2})
	esperado := []uint16{
		0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7,
		8, 9, 10, 9, 11, 10, 12, 13, 14, 13, 15, 14,
		0, 16, 17, 16, 11, 17, 12, 18, 19, 12, 19, 7,
	}
	obtenido := m.indicesDeObjeto("dfgdsgdfgg")
	if !reflect.DeepEqual(obtenido, esperado) {
		t.Fatalf("índices del objeto real = %v, esperado %v", obtenido, esperado)
	}
	t.Logf("%d índices leídos de %s!%s", len(obtenido), rutaSIO2, "object/dfgdsgdfgg")
}
