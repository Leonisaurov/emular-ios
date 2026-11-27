package loader

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"nucleo/core"
)

// fatDePrueba envuelve dos copias de una demo propia en un contenedor fat con
// slices armv6 y armv7. No incorpora código ni binarios de terceros.
func fatDePrueba(t *testing.T) []byte {
	t.Helper()
	thin := machoDePrueba()
	const cabecera = 8 + 2*tamanoFatArch
	datos := make([]byte, cabecera+2*len(thin))
	binary.BigEndian.PutUint32(datos[0:4], fatMagic)
	binary.BigEndian.PutUint32(datos[4:8], 2)

	primero := uint32(cabecera)
	segundo := uint32(cabecera + len(thin))
	for i, sub := range []uint32{subtypeARMv6, subtypeARMv7} {
		base := 8 + i*tamanoFatArch
		off, tam := primero, uint32(len(thin))
		if i == 1 {
			off = segundo
		}
		binary.BigEndian.PutUint32(datos[base:base+4], cpuTypeARM)
		binary.BigEndian.PutUint32(datos[base+4:base+8], sub)
		binary.BigEndian.PutUint32(datos[base+8:base+12], off)
		binary.BigEndian.PutUint32(datos[base+12:base+16], tam)
		binary.BigEndian.PutUint32(datos[base+16:base+20], 12)
	}
	copy(datos[primero:], thin)
	copy(datos[segundo:], thin)
	return datos
}

func TestSeleccionarSliceMachO(t *testing.T) {
	fat := fatDePrueba(t)
	if !EsFAT(fat) {
		t.Fatal("no se reconoció la cabecera fat")
	}
	slice, arquitectura, err := SeleccionarSliceMachO(fat)
	if err != nil {
		t.Fatalf("SeleccionarSliceMachO: %v", err)
	}
	if arquitectura != "armv7" {
		t.Fatalf("arquitectura = %q, quería armv7", arquitectura)
	}
	info, err := LeerMachO(slice)
	if err != nil || info.Entrada != 0x8000 {
		t.Fatalf("LeerMachO del slice: %v, %+v", err, info)
	}
	thin, etiqueta, err := MachOThin(fat)
	if err != nil || etiqueta != "armv7" || !bytes.Equal(thin, slice) {
		t.Fatalf("MachOThin: etiqueta=%q err=%v", etiqueta, err)
	}
}

func TestLeerIPAFAT(t *testing.T) {
	var buf bytes.Buffer
	escritor := zip.NewWriter(&buf)
	entrada, err := escritor.Create("Payload/Demo.app/Demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entrada.Write(fatDePrueba(t)); err != nil {
		t.Fatal(err)
	}
	if err := escritor.Close(); err != nil {
		t.Fatal(err)
	}

	info, err := LeerIPA(buf.Bytes())
	if err != nil {
		t.Fatalf("LeerIPA de un IPA fat: %v", err)
	}
	if info.Arquitectura != "armv7" || info.Ejecutable != "Payload/Demo.app/Demo" {
		t.Fatalf("info = %+v", info)
	}
	img, err := info.AImagen()
	if err != nil || img.Entrada != 0x8000 {
		t.Fatalf("AImagen: %v, %+v", err, img)
	}

	var cargador Cargador
	oimg, err := cargador.Cargar(buf.Bytes())
	if err != nil {
		t.Fatalf("Cargar IPA fat: %v", err)
	}
	mem := core.NuevaMemoriaPlana(0x10000, nil)
	if err := cargador.Aplicar(oimg, mem, nil); err != nil {
		t.Fatalf("Aplicar: %v", err)
	}
	if mem.Leer32(0x8000) != 0xE3A0002A {
		t.Fatalf("mem[0x8000] = 0x%08X", mem.Leer32(0x8000))
	}
}

func TestMachOThinRechaza(t *testing.T) {
	if _, _, err := MachOThin([]byte("no es mach-o")); !errors.Is(err, ErrMachONoValido) {
		t.Fatalf("devolvió %v", err)
	}
	fat := fatDePrueba(t)
	binary.BigEndian.PutUint32(fat[4:8], 0) // cero arquitecturas
	if _, _, err := MachOThin(fat); !errors.Is(err, ErrFATNoValido) {
		t.Fatalf("fat sin arquitecturas devolvió %v", err)
	}
}
