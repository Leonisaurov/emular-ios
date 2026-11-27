package loader

import (
	"archive/zip"
	"encoding/binary"
	"bytes"
	"errors"
	"testing"

	"nucleo/core"
)

func ipaDePrueba(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	escritor := zip.NewWriter(&buf)
	entrada, err := escritor.Create("Payload/Demo.app/Demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entrada.Write(machoDePrueba()); err != nil {
		t.Fatal(err)
	}
	if _, err := escritor.Create("Payload/Demo.app/Info.plist"); err != nil {
		t.Fatal(err)
	}
	if err := escritor.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLeerIPA(t *testing.T) {
	datos := ipaDePrueba(t)
	if !EsIPA(datos) {
		t.Fatal("no se reconoció el contenedor IPA")
	}
	info, err := LeerIPA(datos)
	if err != nil {
		t.Fatalf("LeerIPA: %v", err)
	}
	if info.Bundle != "Demo" || info.Ejecutable != "Payload/Demo.app/Demo" {
		t.Fatalf("info = %+v", info)
	}
	if len(info.Binario) == 0 || !EsMachO(info.Binario) {
		t.Fatal("el ejecutable extraído no es un Mach-O")
	}
	img, err := info.AImagen()
	if err != nil {
		t.Fatalf("AImagen: %v", err)
	}
	if img.Entrada != 0x8000 || len(img.Segmentos) != 1 {
		t.Fatalf("imagen = %+v", img)
	}
}

func TestCargadorDetectaIPA(t *testing.T) {
	var cargador Cargador
	img, err := cargador.Cargar(ipaDePrueba(t))
	if err != nil {
		t.Fatalf("Cargar IPA: %v", err)
	}
	mem := core.NuevaMemoriaPlana(0x10000, nil)
	if err := cargador.Aplicar(img, mem, nil); err != nil {
		t.Fatalf("Aplicar: %v", err)
	}
	if mem.Leer32(0x8000) != 0xE3A0002A {
		t.Fatalf("mem[0x8000] = 0x%08X", mem.Leer32(0x8000))
	}
}

func TestParsearBPlist(t *testing.T) {
	// plist binario mínimo: clave "K" -> valor "V".
	datos := []byte("bplist00")
	datos = append(datos, 0x51, 'K') // objeto 0
	datos = append(datos, 0x51, 'V') // objeto 1
	datos = append(datos, 0xD1, 0x00, 0x01) // objeto 2: diccionario
	datos = append(datos, 8, 10, 12)         // tabla de offsets
	trailer := make([]byte, 32)
	trailer[5] = 0 // sortVersion
	trailer[6] = 1 // tamaño de offset
	trailer[7] = 1 // tamaño de referencia
	binary.BigEndian.PutUint64(trailer[8:16], 3)
	binary.BigEndian.PutUint64(trailer[16:24], 2)
	binary.BigEndian.PutUint64(trailer[24:32], 15)
	datos = append(datos, trailer...)

	resultado := parsearInfoPlist(datos)
	if resultado["K"] != "V" {
		t.Fatalf("plist = %+v", resultado)
	}
}

func TestLeerIPARechaza(t *testing.T) {
	if _, err := LeerIPA([]byte("no es un zip")); !errors.Is(err, ErrIPANoValido) {
		t.Fatalf("devolvió %v", err)
	}
	var buf bytes.Buffer
	escritor := zip.NewWriter(&buf)
	if _, err := escritor.Create("Payload/Vacio.app/Vacio"); err != nil {
		t.Fatal(err)
	}
	if err := escritor.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := LeerIPA(buf.Bytes()); !errors.Is(err, ErrIPANoValido) {
		t.Fatalf("IPA sin ejecutable devolvió %v", err)
	}
}
