package maquina

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"testing"
	"time"
)

// pngConIHDR genera un PNG válido en la cabecera (firma + IHDR + IEND) con
// las dimensiones que se pidan. El IDAT describe una imagen 1x1: basta para
// que png.DecodeConfig lea el IHDR y para que png.Decode reserve el mapa
// completo antes de descubrir que no hay datos de píxel.
type probadorPNG interface {
	Helper()
	Fatalf(format string, args ...any)
}

func pngConIHDR(t probadorPNG, ancho, alto uint32) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatalf("codificar PNG semilla: %v", err)
	}
	datos := append([]byte(nil), buf.Bytes()...)
	if len(datos) < 33 || !bytes.Equal(datos[:8], []byte{137, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}) {
		t.Fatalf("semilla PNG inesperada (%d bytes)", len(datos))
	}
	binary.BigEndian.PutUint32(datos[16:20], ancho)
	binary.BigEndian.PutUint32(datos[20:24], alto)
	binary.BigEndian.PutUint32(datos[29:33], crc32.ChecksumIEEE(datos[12:29]))
	return datos
}

func TestRobustezPNGDimensiones(t *testing.T) {
	// 5000x5000 supera el eje (4096) y los píxeles (1<<24). Antes del
	// arreglo png.Decode reservaba ~100 MB y devolvía "unexpected EOF" por
	// falta de IDAT; el rechazo debe venir de la prevalidación del IHDR.
	t.Run("grande5000", func(t *testing.T) {
		inicio := time.Now()
		img, err := decodificarPNG(pngConIHDR(t, 5000, 5000))
		transcurrido := time.Since(inicio)
		if err == nil || err.Error() != "PNG de 5000x5000 fuera de límites" {
			t.Fatalf("error = %v, esperado «PNG de 5000x5000 fuera de límites»", err)
		}
		if img != nil {
			t.Fatalf("se devolvió imagen %+v para dimensiones fuera de límites", img)
		}
		if transcurrido > 2*time.Second {
			t.Fatalf("el rechazo tardó %s", transcurrido)
		}
		t.Logf("IHDR 5000x5000 rechazado en %s: %v", transcurrido, err)
	})

	// 20000x20000 daría ~1,6 GiB de mapa si se decodificara antes de
	// validar; sólo se ejecuta cuando la prevalidación ya está instalada.
	t.Run("enorme20000", func(t *testing.T) {
		inicio := time.Now()
		img, err := decodificarPNG(pngConIHDR(t, 20000, 20000))
		transcurrido := time.Since(inicio)
		if err == nil || err.Error() != "PNG de 20000x20000 fuera de límites" {
			t.Fatalf("error = %v, esperado «PNG de 20000x20000 fuera de límites»", err)
		}
		if img != nil {
			t.Fatalf("se devolvió imagen %+v para dimensiones fuera de límites", img)
		}
		if transcurrido > 2*time.Second {
			t.Fatalf("el rechazo tardó %s", transcurrido)
		}
		t.Logf("IHDR 20000x20000 rechazado en %s: %v", transcurrido, err)
	})

	// Comportamiento normal intacto: PNG pequeño decodificado a RGBA.
	t.Run("valido2x2", func(t *testing.T) {
		img, err := decodificarPNG(png2x2B18(t))
		if err != nil {
			t.Fatalf("PNG válido rechazado: %v", err)
		}
		esperado := imagen2x2B18()
		if img.Ancho != esperado.Ancho || img.Alto != esperado.Alto || !bytes.Equal(img.Pixeles, esperado.Pixeles) {
			t.Fatalf("PNG válido = %+v, esperado %+v", img, esperado)
		}
	})
}

// zipSio2 construye en memoria un .sio2 con una sola entrada.
func zipSio2(t *testing.T, nombre string, contenido []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(nombre)
	if err != nil {
		t.Fatalf("crear entrada del ZIP: %v", err)
	}
	if _, err := w.Write(contenido); err != nil {
		t.Fatalf("escribir entrada del ZIP: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("cerrar ZIP: %v", err)
	}
	return buf.Bytes()
}

// maquinaConNombreSio2 deja el nombre del recurso en la estructura de
// archivo que jpegDelNivel lee desde la memoria emulada.
func maquinaConNombreSio2(nombre string) (*Maquina, uint32) {
	const archivo = uint32(0x8000)
	m := Nueva(0x10000)
	for i := 0; i < len(nombre); i++ {
		m.Memoria.Escribir8(archivo+uint32(i), nombre[i])
	}
	m.Memoria.Escribir8(archivo+uint32(len(nombre)), 0)
	return m, archivo
}

func TestRobustezJPEGSio2SinTope(t *testing.T) {
	const nombre = "image/1.jpg"
	const ruta = "Payload/App.app/level0.sio2"

	t.Run("normal", func(t *testing.T) {
		contenido := []byte("JPEG falso pero con bytes suficientes para comparar")
		m, archivo := maquinaConNombreSio2(nombre)
		m.CargarRecursos(map[string][]byte{ruta: zipSio2(t, nombre, contenido)})
		original, ok := m.jpegDelNivel(archivo, uint32(len(contenido)), contenido)
		if !ok || !bytes.Equal(original, contenido) {
			t.Fatalf("entrada normal: ok=%v original=%q", ok, original)
		}
	})

	t.Run("sobreTope", func(t *testing.T) {
		// Entrada honesta de limiteEntradaSIO2+1 bytes: el ZIP declara su
		// tamaño real, así que archive/zip no la rechaza por mentir. Antes
		// del arreglo jpegDelNivel la descomprimía entera en un bytes.Buffer;
		// ahora se omite sin crecer el heap.
		contenido := bytes.Repeat([]byte("X"), limiteEntradaSIO2+1)
		tamano := uint32(len(contenido))
		parcial := append([]byte(nil), contenido[:8]...)
		datosZIP := zipSio2(t, nombre, contenido)
		contenido = nil
		m, archivo := maquinaConNombreSio2(nombre)
		m.CargarRecursos(map[string][]byte{ruta: datosZIP})
		runtime.GC()
		var antes, despues runtime.MemStats
		runtime.ReadMemStats(&antes)
		inicio := time.Now()
		original, ok := m.jpegDelNivel(archivo, tamano, parcial)
		transcurrido := time.Since(inicio)
		runtime.ReadMemStats(&despues)
		if ok || len(original) != 0 {
			t.Fatalf("entrada sobre el tope aceptada: ok=%v bytes=%d", ok, len(original))
		}
		if crecio := despues.TotalAlloc - antes.TotalAlloc; crecio > 1<<20 {
			t.Fatalf("la lectura reservó %d bytes (> 1 MiB) para una entrada sobre el tope", crecio)
		}
		if transcurrido > 2*time.Second {
			t.Fatalf("el rechazo tardó %s", transcurrido)
		}
		t.Logf("entrada de %d bytes omitida en %s; heap asignado: %d bytes", tamano, transcurrido, despues.TotalAlloc-antes.TotalAlloc)
	})

	t.Run("zipQueMiente", func(t *testing.T) {
		// Go rechaza por sí solo un ZIP que declara menos de lo que expande
		// (archive/zip devuelve ErrFormat al superar UncompressedSize64),
		// igual que se documentó en E2. Aquí se comprueba que ese error no
		// se ignora: la entrada se omite y no se devuelve nil como éxito.
		const declarado = 8
		contenido := bytes.Repeat([]byte("A"), 1<<20)
		datosZIP := zipSio2(t, nombre, contenido)
		idx := bytes.Index(datosZIP, []byte{'P', 'K', 0x01, 0x02})
		if idx < 0 || idx+28 > len(datosZIP) {
			t.Fatal("no se encontró el directorio central del ZIP")
		}
		binary.LittleEndian.PutUint32(datosZIP[idx+24:idx+28], declarado)
		m, archivo := maquinaConNombreSio2(nombre)
		m.CargarRecursos(map[string][]byte{ruta: datosZIP})
		original, ok := m.jpegDelNivel(archivo, declarado, contenido[:declarado])
		if ok || len(original) != 0 {
			t.Fatalf("ZIP que declara %d y expande más fue aceptado: ok=%v bytes=%d", declarado, ok, len(original))
		}
		t.Logf("ZIP mentido omitido (ErrFormat de archive/zip)")
	})
}

// FuzzDecodificarPNG comprueba que ninguna entrada arbitraria rompe los
// invariantes del decodificador: error sin imagen, o imagen dentro de los
// límites con Ancho*Alto*4 píxeles exactos. Semillas generadas por código,
// sin corpus versionado.
func FuzzDecodificarPNG(f *testing.F) {
	var semilla bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	if err := png.Encode(&semilla, img); err != nil {
		f.Fatalf("codificar semilla PNG: %v", err)
	}
	f.Add(semilla.Bytes())
	f.Add([]byte("basura"))
	f.Add(pngConIHDR(f, 20000, 20000))

	f.Fuzz(func(t *testing.T, datos []byte) {
		img, err := decodificarPNG(datos)
		if err != nil {
			if img != nil {
				t.Fatalf("error %v con imagen no nil: %+v", err, img)
			}
			return
		}
		if img.Ancho <= 0 || img.Alto <= 0 || img.Ancho > 4096 || img.Alto > 4096 {
			t.Fatalf("dimensiones fuera de límites aceptadas: %+v", img)
		}
		if esperado := img.Ancho * img.Alto * 4; len(img.Pixeles) != esperado {
			t.Fatalf("píxeles = %d, esperado %d", len(img.Pixeles), esperado)
		}
	})
}
