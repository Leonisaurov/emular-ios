package loader

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Frente E1: regresión y robustez del cargador. Los vectores de este archivo
// son todos generados en memoria por el propio proyecto: no incorporan
// binarios ni IPA de terceros (D3), no ejecutan código de la imagen y no
// escriben fuera de un directorio temporal.

// bplistCon construye un plist binario mínimo con un trailer controlado para
// ejercitar los límites del parser sin depender de formatos externos.
func bplistCon(cuerpo, tabla []byte, tamOff, tamRef byte, numObjetos, raiz, tablaOff uint64) []byte {
	datos := []byte("bplist00")
	datos = append(datos, cuerpo...)
	datos = append(datos, tabla...)
	trailer := make([]byte, 32)
	trailer[6] = tamOff
	trailer[7] = tamRef
	binary.BigEndian.PutUint64(trailer[8:16], numObjetos)
	binary.BigEndian.PutUint64(trailer[16:24], raiz)
	binary.BigEndian.PutUint64(trailer[24:32], tablaOff)
	return append(datos, trailer...)
}

func bplistValida() []byte {
	// "K" -> "V", diccionario raíz, offsets en 8/10/12.
	return bplistCon([]byte{0x51, 'K', 0x51, 'V', 0xD1, 0x00, 0x01},
		[]byte{8, 10, 12}, 1, 1, 3, 2, 15)
}

func bplistNumObjetosDesproporcionado() []byte {
	// tamOff=2 y numObjetos=1<<62 hacen que numObjetos*tamOff desborde int64:
	// la comprobación ingenua de "cabe en el fichero" pasa y se intenta
	// asignar una tabla de 2^62 entradas.
	return bplistCon([]byte{0x51, 'K'}, []byte{8}, 2, 1, 1<<62, 0, 10)
}

func bplistOffsetNegativo() []byte {
	// Con tamOff=9, leerEntero descarta el primer byte; un 0xFF en el segundo
	// deja el bit alto del uint64 a 1, que al convertir a int es negativo.
	return bplistCon(nil, []byte{0x00, 0xFF, 0, 0, 0, 0, 0, 0, 0}, 9, 1, 1, 0, 8)
}

func bplistCiclo() []byte {
	// Raíz (objeto 0): diccionario con un par (clave "K", valor objeto 2).
	// El objeto 2 es un array cuyo único elemento se refiere a sí mismo:
	// el recorrido desde la raíz entra en un ciclo real de referencias.
	return bplistCon(
		[]byte{0xD1, 0x01, 0x02, 0x51, 'K', 0xA1, 0x02},
		[]byte{8, 11, 13}, 1, 1, 3, 0, 15)
}

func bplistAbanicoCiclico() []byte {
	// Igual que bplistCiclo, pero el array tiene 255 referencias a sí mismo:
	// con sólo un límite de profundidad el trabajo crece de forma exponencial.
	cuerpo := []byte{0xD1, 0x01, 0x02, 0x51, 'K', 0xAF, 0x10, 0xFF}
	for i := 0; i < 255; i++ {
		cuerpo = append(cuerpo, 0x02)
	}
	return bplistCon(cuerpo, []byte{8, 11, 13}, 1, 1, 3, 0, uint64(8+len(cuerpo)))
}

func bplistArrayLongitudExtendida() []byte {
	// 0xAF + (0x10, 0x01) => array de 1 elemento con longitud extendida;
	// sus refs están en 11, el valor "V" en 12 y el diccionario en 14.
	return bplistCon([]byte{0xAF, 0x10, 0x01, 0x01, 0x51, 'V', 0xD1, 0x00, 0x01},
		[]byte{8, 12, 14}, 1, 1, 3, 2, 17)
}

type entradaZIP struct {
	nombre    string
	contenido []byte
}

func zipConEntradas(entradas ...entradaZIP) []byte {
	var buf bytes.Buffer
	escritor := zip.NewWriter(&buf)
	for _, entrada := range entradas {
		destino, err := escritor.Create(entrada.nombre)
		if err != nil {
			panic(err)
		}
		if _, err := destino.Write(entrada.contenido); err != nil {
			panic(err)
		}
	}
	if err := escritor.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func TestRobustezBPlistValido(t *testing.T) {
	if resultado := parsearInfoPlist(bplistValida()); resultado["K"] != "V" {
		t.Fatalf("plist válido = %+v", resultado)
	}
}

func TestRobustezBPlistArrayLongitudExtendida(t *testing.T) {
	if resultado := parsearInfoPlist(bplistArrayLongitudExtendida()); resultado["V"] != "V" {
		t.Fatalf("array con longitud extendida = %+v", resultado)
	}
}

func TestRobustezBPlistTamanoDesproporcionado(t *testing.T) {
	// No debe panicar al calcular el tamaño de la tabla de offsets.
	if resultado := parsearInfoPlist(bplistNumObjetosDesproporcionado()); len(resultado) != 0 {
		t.Fatalf("plist con 2^62 objetos devolvió %+v", resultado)
	}
}

func TestRobustezBPlistOffsetNegativo(t *testing.T) {
	// Un offset negativo no debe usarse como índice de datos.
	if resultado := parsearInfoPlist(bplistOffsetNegativo()); len(resultado) != 0 {
		t.Fatalf("plist con offset negativo devolvió %+v", resultado)
	}
}

func TestRobustezBPlistCiclo(t *testing.T) {
	// Una referencia circular entre objetos no debe agotar la pila: al
	// alcanzar el tope de profundidad el valor queda vacío y se termina.
	resultado := parsearInfoPlist(bplistCiclo())
	if len(resultado) > 1 {
		t.Fatalf("plist con ciclo devolvió demasiadas claves: %+v", resultado)
	}
	if valor, existe := resultado["K"]; existe && valor != "" {
		t.Fatalf("plist con ciclo devolvió valor no acotado: %q", valor)
	}
}

func TestRobustezBPlistAbanicoCiclico(t *testing.T) {
	// 255 referencias circulares no deben colgar el parser.
	inicio := time.Now()
	resultado := parsearInfoPlist(bplistAbanicoCiclico())
	if transcurrido := time.Since(inicio); transcurrido > 2*time.Second {
		t.Fatalf("el parser tardó %s en un plist con 255 referencias circulares", transcurrido)
	}
	if len(resultado) > 1 {
		t.Fatalf("plist con abanico circular devolvió %+v", resultado)
	}
}

func TestRobustezInfoPlistXMLClavesSinValor(t *testing.T) {
	// 100000 claves sin <string> no deben provocar búsculas cuadráticas.
	inicio := time.Now()
	resultado := parsearInfoPlist([]byte(strings.Repeat("<key>k</key>", 100000)))
	if transcurrido := time.Since(inicio); transcurrido > 2*time.Second {
		t.Fatalf("el parser XML tardó %s con 100000 claves", transcurrido)
	}
	if len(resultado) != 0 {
		t.Fatalf("claves sinvalor devolvieron %+v", resultado)
	}
}

func TestRobustezIPANoEscribeFueraDeSandbox(t *testing.T) {
	// LeerIPA es puramente en memoria: ni rutas con ".." ni rutas absolutas
	// pueden crear ficheros fuera del directorio de trabajo (zip slip).
	temporal := t.TempDir()
	sandbox := filepath.Join(temporal, "sandbox")
	if err := os.Mkdir(sandbox, 0o750); err != nil {
		t.Fatal(err)
	}
	anterior, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(sandbox); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(anterior); err != nil {
			t.Errorf("no se pudo restaurar el directorio de trabajo: %v", err)
		}
	}()

	datos := zipConEntradas(
		entradaZIP{"Payload/Demo.app/Demo", machoDePrueba()},
		entradaZIP{"../escapado.txt", []byte("malo")},
		entradaZIP{"/etc/escapado.txt", []byte("malo")},
		entradaZIP{"Payload/Demo.app/../../fuera.txt", []byte("malo")},
		entradaZIP{"Payload/Demo.app/Info.plist", []byte(bplistCiclo())},
	)
	_, err = LeerIPA(datos)
	if err != nil {
		t.Logf("LeerIPA devolvió error (aceptable): %v", err)
	}
	entradas, err := os.ReadDir(temporal)
	if err != nil {
		t.Fatal(err)
	}
	for _, entrada := range entradas {
		if entrada.Name() != "sandbox" {
			t.Fatalf("el loader escribió fuera del sandbox: %s", entrada.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(temporal, "escapado.txt")); !os.IsNotExist(err) {
		t.Fatalf("se creó ../escapado.txt dentro del temporal: %v", err)
	}
}

func TestRobustezMachOCabecerasTruncadas(t *testing.T) {
	// Ninguna truncación de una cabecera válida debe panicar.
	valido := machoDePrueba()
	for n := 0; n <= len(valido); n++ {
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("LeerMachO panic con %d bytes: %v", n, p)
				}
			}()
			_, _ = LeerMachO(valido[:n])
			_, _ = CargarMachO(valido[:n])
		}()
	}
}

// Frente E2: tope a los bytes realmente descomprimidos por entrada. El helper
// reescribe el campo de tamaño sin comprimir del directorio central (offset 24
// de la cabecera PK\x01\x02) para construir un ZIP que declara poco y expande
// mucho, sin depender de IPA de terceros.
func zipConTamanoDeclarado(nombre string, contenido []byte, declarado uint32) []byte {
	datos := zipConEntradas(entradaZIP{nombre, contenido})
	idx := bytes.Index(datos, []byte{'P', 'K', 0x01, 0x02})
	if idx < 0 || idx+28 > len(datos) {
		panic("no se encontró la cabecera del directorio central del ZIP")
	}
	binary.LittleEndian.PutUint32(datos[idx+24:idx+28], declarado)
	return datos
}

func archivoZIP(t *testing.T, datos []byte) *zip.File {
	t.Helper()
	lector, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		t.Fatal(err)
	}
	if len(lector.File) != 1 {
		t.Fatalf("se esperaba una entrada, hay %d", len(lector.File))
	}
	return lector.File[0]
}

func TestRobustezEntradaDentroDelTope(t *testing.T) {
	// Caso normal: una entrada pequeña se acepta y se devuelve intacta.
	contenido := bytes.Repeat([]byte("B"), 4096)
	obtenido, err := leerEntrada(archivoZIP(t, zipConEntradas(
		entradaZIP{"Payload/Demo.app/Demo", contenido},
	)))
	if err != nil {
		t.Fatalf("entrada de 4 KiB rechazada: %v", err)
	}
	if !bytes.Equal(obtenido, contenido) {
		t.Fatalf("contenido alterado: %d bytes", len(obtenido))
	}
}

func TestRobustezEntradaSobreElTope(t *testing.T) {
	// El tope se aplica aunque el ZIP declare honestamente su tamaño.
	contenido := bytes.Repeat([]byte("C"), limiteEntradaIPA+1)
	f := archivoZIP(t, zipConEntradas(entradaZIP{"Payload/Demo.app/Demo", contenido}))
	if f.UncompressedSize64 != uint64(len(contenido)) {
		t.Fatalf("tamaño declarado = %d, esperado %d", f.UncompressedSize64, len(contenido))
	}
	obtenido, err := leerEntrada(f)
	if !errors.Is(err, ErrIPANoValido) {
		t.Fatalf("entrada de %d bytes devolvió %v", len(contenido), err)
	}
	if len(obtenido) != 0 {
		t.Fatalf("se devolvieron %d bytes de una entrada rechazada", len(obtenido))
	}
	t.Logf("entrada sobre el tope rechazada: %v", err)
}

func TestRobustezEntradaQueMienteTamano(t *testing.T) {
	// ZIP que declara 1 MiB pero descomprime por encima del tope de 16 MiB.
	// Con el arreglo la entrada se rechaza sin crecer sin control ni colgar.
	const declarado = 1 << 20
	contenido := bytes.Repeat([]byte("A"), limiteEntradaIPA+1)
	f := archivoZIP(t, zipConTamanoDeclarado("Payload/Demo.app/Demo", contenido, declarado))
	if f.UncompressedSize64 != declarado {
		t.Fatalf("el ZIP no miente: declarado = %d", f.UncompressedSize64)
	}
	inicio := time.Now()
	obtenido, err := leerEntrada(f)
	if err == nil {
		t.Fatalf("se aceptaron %d bytes declarando %d", len(contenido), declarado)
	}
	if len(obtenido) > 0 {
		t.Fatalf("se devolvieron %d bytes de una entrada rechazada", len(obtenido))
	}
	if transcurrido := time.Since(inicio); transcurrido > 2*time.Second {
		t.Fatalf("el corte tardó %s", transcurrido)
	}
	t.Logf("entrada mentida rechazada: %v", err)
}

func TestRobustezIPAConEntradaExpandida(t *testing.T) {
	// Un Mach-O válido con relleno compresible por encima del tope: antes del
	// arreglo LeerIPA lo aceptaba; ahora la entrada se rechaza y no hay
	// ejecutable, así que LeerIPA devuelve error sin panicar ni colgarse.
	relleno := bytes.Repeat([]byte{0}, limiteEntradaIPA+1)
	binario := append(machoDePrueba(), relleno...)
	datos := zipConEntradas(entradaZIP{"Payload/Demo.app/Demo", binario})
	inicio := time.Now()
	func() {
		defer func() {
			if p := recover(); p != nil {
				t.Errorf("LeerIPA panicó con una entrada expandida: %v", p)
			}
		}()
		if _, err := LeerIPA(datos); !errors.Is(err, ErrIPANoValido) {
			t.Errorf("LeerIPA aceptó una entrada de %d bytes: %v", len(binario), err)
		}
	}()
	if transcurrido := time.Since(inicio); transcurrido > 2*time.Second {
		t.Fatalf("LeerIPA tardó %s con una entrada expandida", transcurrido)
	}
}
