package loader

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"path"
	"strings"
)

// ErrIPANoValido se devuelve cuando el contenedor no es un IPA legible.
var ErrIPANoValido = errors.New("ipa: contenedor ZIP no válido")

// EsIPA reconoce un archivo ZIP por su cabecera local. El formato IPA es un
// ZIP con Payload/*.app; no se intenta descifrar ni eludir FairPlay (D3).
func EsIPA(datos []byte) bool {
	return len(datos) >= 4 && datos[0] == 'P' && datos[1] == 'K' &&
		(datos[2] == 3 && datos[3] == 4 || datos[2] == 5 && datos[3] == 6)
}

// IPAInfo describe el contenido estructural de un IPA.
type IPAInfo struct {
	Bundle       string
	Ejecutable   string
	Binario      []byte
	Arquitectura string // "armv7" si el ejecutable era fat; vacío si ya era thin
	Archivos     int
}

// LeerIPA localiza el ejecutable Mach-O dentro de Payload/*.app. Sólo acepta
// binarios que el usuario haya obtenido legalmente y ya descifrados si aplica;
// el proyecto no participate en el descifrado.
func LeerIPA(datos []byte) (*IPAInfo, error) {
	if !EsIPA(datos) {
		return nil, fmt.Errorf("%w: falta la cabecera ZIP", ErrIPANoValido)
	}
	lector, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrIPANoValido, err)
	}

	info := &IPAInfo{Archivos: len(lector.File)}
	for _, fichero := range lector.File {
		nombre := strings.ReplaceAll(fichero.Name, "\\", "/")
		partes := strings.Split(nombre, "/")
		if len(partes) < 3 || partes[0] != "Payload" || !strings.HasSuffix(partes[1], ".app") {
			continue
		}
		if info.Bundle == "" {
			info.Bundle = strings.TrimSuffix(partes[1], ".app")
		}
		if path.Base(nombre) != info.Bundle && len(partes) != 3 {
			continue
		}
		if fichero.FileInfo().IsDir() {
			continue
		}
		contenido, err := leerEntrada(fichero)
		if err != nil {
			continue
		}
		binario, arquitectura, err := MachOThin(contenido)
		if err != nil {
			continue
		}
		info.Ejecutable = nombre
		info.Binario = binario
		info.Arquitectura = arquitectura
		return info, nil
	}
	return nil, fmt.Errorf("%w: no se encontró un ejecutable Mach-O en Payload/*.app", ErrIPANoValido)
}

// leerEntrada acota la lectura para no abrir un archivo desproporcionado.
func leerEntrada(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > 64<<20 {
		return nil, fmt.Errorf("entrada demasiado grande")
	}
	lector, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer lector.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(lector); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// AImagen extrae el Mach-O del IPA y lo traduce a la imagen interna. No lo
// ejecuta: la decisión D3 mantiene las IPA reales como objetivo posterior.
func (info *IPAInfo) AImagen() (*Imagen, error) {
	return CargarMachO(info.Binario)
}
