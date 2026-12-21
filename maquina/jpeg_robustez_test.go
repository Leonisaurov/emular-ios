package maquina

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"nucleo/core"
	"runtime"
	"strings"
	"testing"
	"time"
)

// jpegConSOF genera un JPEG mínimo con SOF0 + SOS y sin datos entrópicos.
// image/jpeg.DecodeConfig lee la cabecera y devuelve las dimensiones pedidas;
// image/jpeg.Decode reserva el mapa completo antes de descubrir que no hay
// tablas de Huffman. Así se reproduce el patrón de E9 en PNG: sin prevalidar,
// un SOF de 20000x20000 pide cientos de MiB antes de poder rechazarlo.
func jpegConSOF(t *testing.T, ancho, alto uint16) []byte {
	t.Helper()
	var b bytes.Buffer
	b.Write([]byte{0xFF, 0xD8}) // SOI
	componentes := []byte{1, 0x22, 0, 2, 0x11, 0, 3, 0x11, 0}
	b.Write([]byte{0xFF, 0xC0}) // SOF0
	longitud := make([]byte, 2)
	binary.BigEndian.PutUint16(longitud, uint16(8+len(componentes)))
	b.Write(longitud)
	b.WriteByte(8) // precisión
	var dim [4]byte
	binary.BigEndian.PutUint16(dim[0:2], alto)
	binary.BigEndian.PutUint16(dim[2:4], ancho)
	b.Write(dim[:])
	b.WriteByte(3)
	b.Write(componentes)
	b.Write([]byte{0xFF, 0xDA, 0x00, 12, 3, 1, 0x00, 2, 0x11, 3, 0x11, 0, 63, 0}) // SOS
	b.Write([]byte{0xFF, 0xD9})                                                   // EOI
	datos := b.Bytes()
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(datos))
	if err != nil || cfg.Width != int(ancho) || cfg.Height != int(alto) {
		t.Fatalf("DecodeConfig del JPEG semilla = %+v, %v; esperado %dx%d", cfg, err, ancho, alto)
	}
	return datos
}

// eventosJPEG devuelve los eventos de diagnóstico de la máquina como texto.
func eventosJPEG(m *Maquina) []string {
	var salida []string
	for _, e := range m.Diag.Eventos() {
		salida = append(salida, e.Categoria+": "+e.Mensaje)
	}
	return salida
}

// maquinaConJPEG prepara el HLE sin imagen Mach-O: basta con la memoria plana,
// la estructura de archivo de la app y el puntero a los bytes del JPEG. La
// arena se sitúa por encima del JPEG para que los píxeles no lo sobrescriban.
func maquinaConJPEG(t *testing.T, datos []byte, nombre string) (*Maquina, uint32, uint32) {
	t.Helper()
	const (
		archivo  = uint32(0x1000)
		datosDir = uint32(0x4000)
	)
	if uint32(len(datos)) > 0x1C000 {
		t.Fatalf("JPEG de %d bytes no cabe en la memoria de prueba", len(datos))
	}
	m := Nueva(0x60000)
	m.Diag = &core.RegistroEventos{}
	for i := 0; i < len(nombre); i++ {
		m.Memoria.Escribir8(archivo+uint32(i), nombre[i])
	}
	m.Memoria.Escribir8(archivo+uint32(len(nombre)), 0)
	m.Memoria.Escribir32(archivo+jpegArchivoTamano, uint32(len(datos)))
	m.Memoria.Escribir32(archivo+jpegArchivoDatos, datosDir)
	for i, v := range datos {
		m.Memoria.Escribir8(datosDir+uint32(i), v)
	}
	m.heap = 0x20000
	return m, archivo, datosDir
}

// esperarRechazoDimensiones exige que el HLE decline por la prevalidación de
// la cabecera, no por un error de image/jpeg al intentar decodificar el mapa.
func esperarRechazoDimensiones(t *testing.T, m *Maquina) {
	t.Helper()
	if m.GanchosJpeg != 0 || m.GanchosFallo != 1 {
		t.Fatalf("GanchosJpeg=%d GanchosFallo=%d, esperado 0 y 1; eventos=%q", m.GanchosJpeg, m.GanchosFallo, eventosJPEG(m))
	}
	for _, mensaje := range eventosJPEG(m) {
		if strings.Contains(mensaje, "dimensiones no válidas") {
			return
		}
	}
	t.Fatalf("motivo=%q, esperado «dimensiones no válidas» (sin decodificar el mapa)", eventosJPEG(m))
}

func TestRobustezJPEGDimensionesSOF(t *testing.T) {
	// Antes del arreglo, jpeg.Decode reservaba el mapa de 20000x20000
	// (~600 MiB) y fallaba con "uninitialized Huffman table"; el rechazo
	// correcto debe venir de DecodeConfig, sin reservar el mapa.
	t.Run("enorme20000", func(t *testing.T) {
		datos := jpegConSOF(t, 20000, 20000)
		m, archivo, _ := maquinaConJPEG(t, datos, "image/enorme.jpg")
		runtime.GC()
		var antes, despues runtime.MemStats
		runtime.ReadMemStats(&antes)
		inicio := time.Now()
		ok := m.decodificarJPEGSio2(0x200, archivo)
		transcurrido := time.Since(inicio)
		runtime.ReadMemStats(&despues)
		if ok {
			t.Fatal("SOF de 20000x20000 aceptado")
		}
		esperarRechazoDimensiones(t, m)
		if crecio := despues.TotalAlloc - antes.TotalAlloc; crecio > 8<<20 {
			t.Fatalf("el rechazo reservó %d bytes (> 8 MiB): se decodificó el mapa", crecio)
		}
		if transcurrido > time.Second {
			t.Fatalf("el rechazo tardó %s", transcurrido)
		}
		t.Logf("SOF 20000x20000 rechazado en %s; heap asignado: %d bytes", transcurrido, despues.TotalAlloc-antes.TotalAlloc)
	})

	t.Run("sobreLimite5000", func(t *testing.T) {
		datos := jpegConSOF(t, 5000, 5000)
		m, archivo, _ := maquinaConJPEG(t, datos, "image/grande.jpg")
		runtime.GC()
		var antes, despues runtime.MemStats
		runtime.ReadMemStats(&antes)
		ok := m.decodificarJPEGSio2(0x200, archivo)
		runtime.ReadMemStats(&despues)
		if ok {
			t.Fatal("SOF de 5000x5000 aceptado")
		}
		esperarRechazoDimensiones(t, m)
		if crecio := despues.TotalAlloc - antes.TotalAlloc; crecio > 8<<20 {
			t.Fatalf("el rechazo reservó %d bytes (> 8 MiB): se decodificó el mapa", crecio)
		}
		t.Logf("SOF 5000x5000 rechazado; heap asignado: %d bytes", despues.TotalAlloc-antes.TotalAlloc)
	})

	// El camino normal no cambia: un JPEG pequeño sigue convirtiéndose a RGB
	// en la dirección que espera la app, con su evento de diagnóstico.
	t.Run("valido4x4", func(t *testing.T) {
		var buf bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, 4, 4))
		for y := 0; y < 4; y++ {
			for x := 0; x < 4; x++ {
				if x < 2 {
					img.SetRGBA(x, y, color.RGBA{255, 0, 0, 255})
				} else {
					img.SetRGBA(x, y, color.RGBA{0, 0, 255, 255})
				}
			}
		}
		if err := jpeg.Encode(&buf, img, nil); err != nil {
			t.Fatalf("codificar JPEG semilla: %v", err)
		}
		m, archivo, _ := maquinaConJPEG(t, buf.Bytes(), "image/pequeno.jpg")
		if !m.decodificarJPEGSio2(0x200, archivo) {
			t.Fatalf("JPEG válido rechazado: %q", eventosJPEG(m))
		}
		if ancho := m.Memoria.Leer32(0x200 + jpegAncho); ancho != 4 {
			t.Fatalf("ancho = %d, esperado 4", ancho)
		}
		if alto := m.Memoria.Leer32(0x200 + jpegAlto); alto != 4 {
			t.Fatalf("alto = %d, esperado 4", alto)
		}
		if componentes := m.Memoria.Leer8(0x200 + jpegComponentes); componentes != 3 {
			t.Fatalf("componentes = %d, esperado 3", componentes)
		}
		pixeles := m.Memoria.Leer32(0x200 + jpegPixeles)
		if pixeles == 0 || m.Memoria.Rango(pixeles, 4*4*3) == nil {
			t.Fatalf("puntero a píxeles fuera de memoria: 0x%X", pixeles)
		}
		rgb := m.Memoria.Rango(pixeles, 4*4*3)
		// Aserción de contenido: la semilla tiene la mitad izquierda roja y
		// la derecha azul. Valores medidos en este mismo camino: (0,0)=
		// (255,1,2), (1,3)=(252,0,0), (2,0)=(0,3,255), (3,3)=(1,4,255).
		// Margen ±16 por canal: absorbe el redondeo de YCbCr y el
		// submuestreo de croma sin acercarse a confundir rojo con azul.
		const toleranciaRGB = 16
		comprobarRGB := func(x, y int, esperado [3]uint8) {
			i := (y*4 + x) * 3
			for canal, valor := range esperado {
				obtenido := int(rgb[i+canal])
				if obtenido < int(valor)-toleranciaRGB || obtenido > int(valor)+toleranciaRGB {
					t.Errorf("píxel (%d,%d) canal %d = %d, esperado %d ±%d; RGB=%v", x, y, canal, obtenido, valor, toleranciaRGB, rgb)
				}
			}
		}
		comprobarRGB(0, 0, [3]uint8{255, 0, 0})
		comprobarRGB(1, 3, [3]uint8{255, 0, 0})
		comprobarRGB(2, 0, [3]uint8{0, 0, 255})
		comprobarRGB(3, 3, [3]uint8{0, 0, 255})
		if m.GanchosJpeg != 1 || m.GanchosFallo != 0 {
			t.Fatalf("GanchosJpeg=%d GanchosFallo=%d, esperado 1 y 0", m.GanchosJpeg, m.GanchosFallo)
		}
		encontrado := false
		for _, mensaje := range eventosJPEG(m) {
			if mensaje == "hle: sio2ImageLoadJPEG nativo" {
				encontrado = true
			}
		}
		if !encontrado {
			t.Fatalf("falta el evento de éxito: %q", eventosJPEG(m))
		}
	})

	// Fallback: el búfer de la app llega truncado a partir del byte 4096 (el
	// original del .sio2 mide más y jpegDelNivel compara sólo ese prefijo).
	// La cabecera SOF del búfer es válida, así que la prevalidación no debe
	// impedir que se intente el original.
	t.Run("fallbackOriginalValido", func(t *testing.T) {
		var buf bytes.Buffer
		img := image.NewGray(image.Rect(0, 0, 256, 256))
		for y := 0; y < 256; y++ {
			for x := 0; x < 256; x++ {
				img.SetGray(x, y, color.Gray{uint8(x*y + x + y)})
			}
		}
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
			t.Fatalf("codificar JPEG del fallback: %v", err)
		}
		original := buf.Bytes()
		if len(original) <= 4096 {
			t.Fatalf("el JPEG de prueba mide %d bytes, hace falta > 4096", len(original))
		}
		const nombre = "image/fallback.jpg"
		m, archivo, datosDir := maquinaConJPEG(t, original[:4096], nombre)
		// Dejar ceros a partir del byte 4096: el ZIP conserve el original
		// completo y el búfer emulado quede truncado.
		m.Memoria.Escribir32(archivo+jpegArchivoTamano, uint32(len(original)))
		for i := uint32(4096); i < uint32(len(original)); i++ {
			m.Memoria.Escribir8(datosDir+i, 0)
		}
		var zipBuf bytes.Buffer
		zw := zip.NewWriter(&zipBuf)
		w, err := zw.Create(nombre)
		if err != nil {
			t.Fatalf("crear entrada del ZIP: %v", err)
		}
		if _, err := w.Write(original); err != nil {
			t.Fatalf("escribir entrada del ZIP: %v", err)
		}
		if err := zw.Close(); err != nil {
			t.Fatalf("cerrar ZIP: %v", err)
		}
		m.CargarRecursos(map[string][]byte{"Payload/App.app/level0.sio2": zipBuf.Bytes()})
		if !m.decodificarJPEGSio2(0x200, archivo) {
			t.Fatalf("fallback con original válido rechazado: %q", eventosJPEG(m))
		}
		if ancho := m.Memoria.Leer32(0x200 + jpegAncho); ancho != 256 {
			t.Fatalf("ancho del fallback = %d, esperado 256", ancho)
		}
		if m.GanchosJpeg != 1 {
			t.Fatalf("GanchosJpeg=%d, esperado 1; eventos=%q", m.GanchosJpeg, eventosJPEG(m))
		}
		usadoOriginal := false
		for _, mensaje := range eventosJPEG(m) {
			if strings.Contains(mensaje, "se usa el original del nivel") {
				usadoOriginal = true
			}
		}
		if !usadoOriginal {
			t.Fatalf("el fallback no se activó: %q", eventosJPEG(m))
		}
	})
}

func TestDimensionesJPEGValidas(t *testing.T) {
	casos := []struct {
		ancho, alto int
		valido      bool
	}{
		{4096, 4096, true},
		{4, 4, true},
		{4097, 1, false},
		{1, 4097, false},
		{0, 10, false},
		{10, 0, false},
		{20000, 20000, false},
	}
	for _, caso := range casos {
		cfg := image.Config{Width: caso.ancho, Height: caso.alto}
		if got := dimensionesJPEGValidas(cfg); got != caso.valido {
			t.Errorf("dimensionesJPEGValidas(%dx%d) = %v, esperado %v", caso.ancho, caso.alto, got, caso.valido)
		}
	}
}
