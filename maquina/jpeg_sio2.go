package maquina

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"strings"
)

// Sustitución nativa del decodificador JPEG interno de la app.
//
// El motor no debe depender de que la app traiga un libjpeg concreto, pero
// medirlo es parte del trabajo: bajo interpretación, decodificar una imagen
// de 256x256 cuesta ~6,7 M pasos (1,3 s con carga baja) y un nivel trae 14,
// es decir ~94 M pasos sólo en imágenes; además el decodificador emulado se
// atasca en algunas de ellas (códigos 0x35/0x44 repetidos en su manejador de
// errores) y el nivel se queda sin pintar.
//
// Este gancho decodifica el JPEG en Go y deposita el resultado exactamente
// donde lo dejaba el decodificador original, de modo que el resto de la app
// (subida de textura incluida) sigue igual:
//
//	+0x40 ancho en píxeles
//	+0x44 alto en píxeles
//	+0x48 componentes por píxel (3: RGB)
//	+0x50 puntero a los píxeles
//
// La convención se comprobó con la imagen que el decodificador emulado sí
// termina (`image/1.jpg`): devuelve 256x256, 3 componentes y RGB.
const (
	jpegAncho       = 0x40
	jpegAlto        = 0x44
	jpegComponentes = 0x48
	jpegPixeles     = 0x50
	// El archivo llega como estructura propia de la app: tamaño y datos.
	jpegArchivoTamano = 0x104
	jpegArchivoDatos  = 0x108
)

// ganchoSio2ImageLoadJPEG sustituye la entrada de sio2ImageLoadJPEG. Devuelve
// true sólo si ha resuelto la llamada; si algo no cuadra, devuelve false y la
// CPU ejecuta la función emulada original.
func (m *Maquina) ganchoSio2ImageLoadJPEG() bool {
	imagen := m.Registros.R[0]
	archivo := m.Registros.R[1]
	sp := m.Registros.R[13]
	if sp < 16 || uint64(sp) > uint64(m.Memoria.Tamano()) {
		return false
	}
	if !m.decodificarJPEGSio2(imagen, archivo) {
		return false
	}
	// El gancho se ejecuta en la primera instrucción de la función, antes de
	// su prólogo, así que el LR todavía es la dirección de retorno real y el
	// SP es el del llamador. El `push {r4, r5, r7, lr}` guardaría r4 en sp-16,
	// r5 en sp-12 y r7 en sp-8; el epílogo los recupera y deja el SP como
	// estaba, de modo que basta con restaurar esos tres y saltar al LR.
	m.Registros.R[4] = m.Memoria.Leer32(sp - 16)
	m.Registros.R[5] = m.Memoria.Leer32(sp - 12)
	m.Registros.R[7] = m.Memoria.Leer32(sp - 8)
	retorno := m.Registros.R[14]
	m.Registros.R[15] = retorno
	m.CPU.Thumb = retorno&1 != 0
	return true
}

func (m *Maquina) decodificarJPEGSio2(imagen, archivo uint32) bool {
	tamano := m.Memoria.Leer32(archivo + jpegArchivoTamano)
	datos := m.Memoria.Leer32(archivo + jpegArchivoDatos)
	if tamano == 0 || tamano > 16<<20 || datos == 0 {
		return m.falloJPEG("archivo no válido")
	}
	fuente := m.Memoria.Rango(datos, tamano)
	if fuente == nil {
		return m.falloJPEG("rango fuera de memoria")
	}
	// E12: jpeg.Decode reserva el mapa completo usando las dimensiones del
	// SOF antes de leer los datos entrópicos (un SOF de 20000x20000 pide
	// ~600 MiB, medido). DecodeConfig sólo lee la cabecera, así que permite
	// rechazar dimensiones absurdas sin llegar a reservar ese mapa.
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(fuente))
	if err != nil {
		return m.falloJPEG(fmt.Sprintf("%v (tam=%d, datos=0x%X)", err, tamano, datos))
	}
	if !dimensionesJPEGValidas(cfg) {
		return m.falloJPEG(fmt.Sprintf("dimensiones no válidas (%dx%d)", cfg.Width, cfg.Height))
	}
	foto, err := jpeg.Decode(bytes.NewReader(fuente))
	if err != nil {
		// El búfer de la app puede llegar truncado: su lector del archivo de
		// nivel (un ZIP con inflate propio, emulado) deja ceros a partir de
		// cierto punto en algunas imágenes, y el JPEG queda incompleto. El
		// nombre del recurso viaja en la propia estructura, así que se toma
		// el original del .sio2 cuando el búfer no basta.
		if original, ok := m.jpegDelNivel(archivo, tamano, fuente); ok {
			// El original del .sio2 se somete a la misma prevalidación:
			// jpegDelNivel lo descomprime sin mirar su cabecera.
			if cfgOriginal, errCfg := jpeg.DecodeConfig(bytes.NewReader(original)); errCfg == nil && dimensionesJPEGValidas(cfgOriginal) {
				if foto2, err2 := jpeg.Decode(bytes.NewReader(original)); err2 == nil {
					foto, err = foto2, nil
				}
			}
		}
	}
	if err != nil {
		return m.falloJPEG(fmt.Sprintf("%v (tam=%d, datos=0x%X)", err, tamano, datos))
	}
	limites := foto.Bounds()
	ancho, alto := limites.Dx(), limites.Dy()
	if !dimensionesJPEGValidas(image.Config{Width: ancho, Height: alto}) {
		return m.falloJPEG(fmt.Sprintf("dimensiones no válidas (%dx%d)", ancho, alto))
	}
	destino := m.asignarArena(uint32(ancho * alto * 3))
	if destino == 0 {
		return m.falloJPEG("sin heap")
	}
	pixeles := m.Memoria.Rango(destino, uint32(ancho*alto*3))
	if pixeles == nil {
		return m.falloJPEG("destino fuera de memoria")
	}
	for y := 0; y < alto; y++ {
		base := y * ancho * 3
		for x := 0; x < ancho; x++ {
			r, g, b, _ := foto.At(limites.Min.X+x, limites.Min.Y+y).RGBA()
			i := base + x*3
			pixeles[i] = uint8(r >> 8)
			pixeles[i+1] = uint8(g >> 8)
			pixeles[i+2] = uint8(b >> 8)
		}
	}
	m.Memoria.Escribir32(imagen+jpegAncho, uint32(ancho))
	m.Memoria.Escribir32(imagen+jpegAlto, uint32(alto))
	m.Memoria.Escribir8(imagen+jpegComponentes, 3)
	m.Memoria.Escribir32(imagen+jpegPixeles, destino)
	m.GanchosJpeg++
	m.Diag.Evento("hle", "sio2ImageLoadJPEG nativo")
	return true
}

// dimensionesJPEGValidas aplica los mismos límites a la cabecera (DecodeConfig)
// y al mapa decodificado: 4096 por eje como máximo, sin cambiar el tope de
// entrada de 16 MiB ni la arena de texturas.
func dimensionesJPEGValidas(cfg image.Config) bool {
	return cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 4096 && cfg.Height <= 4096
}

// asignarArena reserva los píxeles decodificados en una arena propia situada
// muy por encima del heap de la app. Es deliberado: si el gancho consumiera el
// heap normal desplazaría todas las asignaciones posteriores de la app y las
// direcciones observables del motor (bola, cuerpos, manifold) cambiarían.
func (m *Maquina) asignarArena(longitud uint32) uint32 {
	longitud = (longitud + 3) &^ 3
	techo := m.Memoria.Tamano() - 0x200000
	if m.arenaTexturas == 0 {
		if m.Memoria.Tamano() < 0x1000000 {
			return m.asignarHeap(longitud)
		}
		m.arenaTexturas = m.Memoria.Tamano() - 0x800000
	}
	if longitud == 0 || uint64(m.arenaTexturas)+uint64(longitud) > uint64(techo) {
		return m.asignarHeap(longitud)
	}
	dir := m.arenaTexturas
	m.arenaTexturas += longitud
	return dir
}

// asignarHeap reserva memoria en el heap simulado con el mismo asignador bump
// que usa _malloc, sin la instrumentación de canarios del modo depuración.
func (m *Maquina) asignarHeap(longitud uint32) uint32 {
	longitud = (longitud + 3) &^ 3
	dir := m.heap
	if longitud == 0 || uint64(dir)+uint64(longitud) > uint64(m.Memoria.Tamano()) {
		return 0
	}
	m.heap = dir + longitud
	return dir
}

// instalarHLEApp sustituye funciones internas de la app por implementaciones
// nativas cuando está identificada. Se llama tras resolver la imagen.
func (m *Maquina) instalarHLEApp() {
	if os.Getenv("IOS_JPEG_EMU") != "" {
		return
	}
	if m.Imagen == nil || m.Imagen.Modo == "aarch64" {
		return
	}
	pc, ok := m.Imagen.Simbolos["_sio2ImageLoadJPEG"]
	if !ok || pc == 0 {
		return
	}
	m.InstalarGancho(pc, m.ganchoSio2ImageLoadJPEG)
	m.Diag.Evento("hle", "sio2ImageLoadJPEG sustituido por decodificador nativo")
}

// falloJPEG deja constancia de por qué el nativo declinó una imagen.
func (m *Maquina) falloJPEG(motivo string) bool {
	m.GanchosFallo++
	if os.Getenv("IOS_DUMP_JPEG") != "" {
		fmt.Fprintf(os.Stderr, "JPEGHLE fallo: %s\n", motivo)
	}
	m.Diag.Evento("hle", "sio2ImageLoadJPEG nativo: "+motivo)
	return false
}

// limiteEntradaSIO2 es el tope de bytes descomprimidos por entrada de un
// .sio2. Medido con zipfile sobre web/ipa-ref/manic2free.ipa, la imagen más
// grande dentro de level0.sio2 es image/marble.jpg con 58.672 bytes; los
// .sio2 completos del bundle van de 22.678 a 252.188 bytes. El propio
// decodificarJPEGSio2 ya rechaza campos de tamaño por encima de 16 MiB
// (jpeg_sio2.go:72) y E2 usa ese mismo tope para las entradas del IPA
// (loader/ipa.go:280): 16 MiB deja ~285x de holgura sobre la imagen real sin
// permitir expansiones desproporcionadas.
const limiteEntradaSIO2 = 16 << 20

// jpegDelNivel busca la imagen original en los archivos .sio2 del bundle. La
// estructura de archivo de la app empieza por el nombre del recurso, así que
// se identifica por él; se exige además que el tamaño coincida con el que la
// app esperaba y que los bytes que sí llegaron a memoria sean idénticos, para
// no confundir imágenes homónimas de niveles distintos.
func (m *Maquina) jpegDelNivel(archivo, tamano uint32, parcial []byte) ([]byte, bool) {
	nombre := m.leerCadenaLimitada(archivo, 128)
	if nombre == "" {
		return nil, false
	}
	for _, ruta := range m.rutasRecursos() {
		datos := m.Recursos[ruta]
		if !strings.HasSuffix(ruta, ".sio2") {
			continue
		}
		zr, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
		if err != nil {
			continue
		}
		for _, f := range zr.File {
			if !strings.EqualFold(f.Name, nombre) && !strings.EqualFold("/"+f.Name, nombre) {
				continue
			}
			if f.UncompressedSize64 != uint64(tamano) || f.UncompressedSize64 > limiteEntradaSIO2 {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			var buf bytes.Buffer
			// Como en loader.leerEntrada (E2), el tamaño declarado no basta:
			// acotar la lectura real y comprobar el exceso. Un error de
			// inflate descarta la entrada en vez de usar bytes parciales.
			_, err = buf.ReadFrom(io.LimitReader(rc, limiteEntradaSIO2+1))
			_ = rc.Close()
			if err != nil || buf.Len() > limiteEntradaSIO2 {
				continue
			}
			original := buf.Bytes()
			if len(original) != len(parcial) {
				continue
			}
			// El tramo que sí llegó a memoria debe coincidir byte a byte.
			coincide := true
			for i := 0; i < len(parcial) && i < 4096; i++ {
				if parcial[i] != original[i] {
					coincide = false
					break
				}
			}
			if coincide {
				m.Diag.Evento("hle", "sio2ImageLoadJPEG: búfer truncado, se usa el original del nivel")
				return original, true
			}
		}
	}
	return nil, false
}

// leerCadenaLimitada lee una cadena C con un máximo de bytes.
func (m *Maquina) leerCadenaLimitada(dir, maximo uint32) string {
	var b []byte
	for k := uint32(0); k < maximo; k++ {
		c := m.Memoria.Leer8(dir + k)
		if c == 0 {
			break
		}
		b = append(b, c)
	}
	return string(b)
}
