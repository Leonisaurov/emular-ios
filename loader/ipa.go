package loader

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"path"
	"sort"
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
	Bundle     string
	Ejecutable string
	Binario    []byte
	// EjecutableCrudo son los bytes originales de la entrada del ejecutable
	// (fat completo si lo era), para inventariar todas las arquitecturas.
	EjecutableCrudo []byte
	Arquitectura    string // "armv7" si el ejecutable era fat; vacío si ya era thin
	Archivos        int
	Recursos        []string          // entradas bajo Payload/*.app, ordenadas
	Contenidos      map[string][]byte // contenido de los recursos; se omite lo >4 MiB
	Info            map[string]string // claves simples de Info.plist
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

	info := &IPAInfo{
		Archivos:   len(lector.File),
		Info:       make(map[string]string),
		Contenidos: make(map[string][]byte),
	}
	for _, fichero := range lector.File {
		nombre := strings.ReplaceAll(fichero.Name, "\\", "/")
		partes := strings.Split(nombre, "/")
		if len(partes) < 3 || partes[0] != "Payload" || !strings.HasSuffix(partes[1], ".app") {
			continue
		}
		if info.Bundle == "" {
			info.Bundle = strings.TrimSuffix(partes[1], ".app")
		}
		if fichero.FileInfo().IsDir() {
			continue
		}
		info.Recursos = append(info.Recursos, nombre)
		contenido, err := leerEntrada(fichero)
		if err == nil && len(contenido) <= 4<<20 {
			info.Contenidos[nombre] = contenido
		}
		if strings.HasSuffix(nombre, "Info.plist") {
			if contenido, err := leerEntrada(fichero); err == nil {
				for clave, valor := range parsearInfoPlist(contenido) {
					info.Info[clave] = valor
				}
			}
		}
		if path.Base(nombre) != info.Bundle && len(partes) != 3 {
			continue
		}
		binario, arquitectura, err := MachOThin(contenido)
		if contenido == nil {
			if contenido, err = leerEntrada(fichero); err != nil {
				continue
			}
			binario, arquitectura, err = MachOThin(contenido)
		}
		if err != nil {
			continue
		}
		info.Ejecutable = nombre
		info.Binario = binario
		info.EjecutableCrudo = contenido
		info.Arquitectura = arquitectura
	}
	if info.Ejecutable == "" {
		return nil, fmt.Errorf("%w: no se encontró un ejecutable Mach-O en Payload/*.app", ErrIPANoValido)
	}
	sort.Strings(info.Recursos)
	return info, nil
}

// parsearInfoPlist extrae pares clave/valor de un plist XML sin dependencias.
// Sólo interesa la metainformación legible: identificador, ejecutable y versión.
func parsearInfoPlist(datos []byte) map[string]string {
	if bytes.HasPrefix(datos, []byte("bplist00")) {
		return parsearBPlist(datos)
	}
	resultado := make(map[string]string)
	texto := string(datos)
	for {
		inicio := strings.Index(texto, "<key>")
		if inicio < 0 {
			break
		}
		texto = texto[inicio+5:]
		fin := strings.Index(texto, "</key>")
		if fin < 0 {
			break
		}
		clave := texto[:fin]
		texto = texto[fin+6:]
		if valorInicio := strings.Index(texto, "<string>"); valorInicio >= 0 {
			resto := texto[valorInicio+8:]
			if valorFin := strings.Index(resto, "</string>"); valorFin >= 0 {
				resultado[clave] = resto[:valorFin]
			}
		}
	}
	return resultado
}

// parsearBPlist interpreta el subconjunto de binary plist que usa Info.plist:
// diccionario superior con claves y valores ASCII. No interpreta fechas, datos
// binarios ni números: ésos se omiten sin fallar.
func parsearBPlist(datos []byte) map[string]string {
	resultado := make(map[string]string)
	if len(datos) < 40 {
		return resultado
	}
	trailer := datos[len(datos)-32:]
	leerEntero := func(buf []byte) uint64 {
		var valor uint64
		for _, b := range buf {
			valor = valor<<8 | uint64(b)
		}
		return valor
	}
	tamOff := int(trailer[6])
	tamRef := int(trailer[7])
	numObjetos := int(leerEntero(trailer[8:16]))
	tablaOff := int(leerEntero(trailer[24:32]))
	if tamOff < 1 || tamRef < 1 || numObjetos < 1 || tablaOff < 8 || tablaOff+numObjetos*tamOff > len(datos) {
		return resultado
	}
	offsets := make([]int, numObjetos)
	for i := range offsets {
		offsets[i] = int(leerEntero(datos[tablaOff+i*tamOff : tablaOff+(i+1)*tamOff]))
	}
	leerRef := func(pos int) int {
		if pos+tamRef > len(datos) {
			return -1
		}
		return int(leerEntero(datos[pos : pos+tamRef]))
	}
	var textoObjeto func(int) string
	textoObjeto = func(ref int) string {
		if ref < 0 || ref >= len(offsets) || offsets[ref] >= len(datos) {
			return ""
		}
		marker := datos[offsets[ref]]
		tipo, extra := marker>>4, marker&0xF
		switch tipo {
		case 0x1: // entero: extra = log2 del número de bytes
			longitud := 1 << extra
			pos := offsets[ref] + 1
			if pos+longitud > len(datos) {
				return ""
			}
			var valor uint64
			for _, b := range datos[pos : pos+longitud] {
				valor = valor<<8 | uint64(b)
			}
			return fmt.Sprintf("%d", valor)
		case 0xA: // array: valores separados por comas
			cantidad := int(extra)
			pos := offsets[ref] + 1
			if extra == 0xF && pos < len(datos) && datos[pos]>>4 == 0x1 {
				cantidad = int(datos[pos+1])
				pos += 2
			}
			partes := make([]string, 0, cantidad)
			for k := 0; k < cantidad; k++ {
				if texto := textoObjeto(leerRef(pos + k*tamRef)); texto != "" {
					partes = append(partes, texto)
				}
			}
			return strings.Join(partes, ",")
		case 0x5: // ASCII string
		default:
			return ""
		}
		longitud := int(extra)
		pos := offsets[ref] + 1
		if extra == 0xF && pos+1 < len(datos) && datos[pos]>>4 == 0x1 {
			// Longitud extendida: entero de un byte (0x10 <valor>).
			longitud = int(datos[pos+1])
			pos += 2
		}
		if pos+longitud > len(datos) {
			return ""
		}
		return string(datos[pos : pos+longitud])
	}

	// El objeto raíz suele ser el diccionario 0, pero se respeta el trailer.
	raiz := int(leerEntero(trailer[16:24]))
	if raiz < 0 || raiz >= len(offsets) {
		return resultado
	}
	marker := datos[offsets[raiz]]
	if marker>>4 != 0xD {
		return resultado
	}
	cantidad := int(marker & 0xF)
	pos := offsets[raiz] + 1
	if marker&0xF == 0xF && pos+1 < len(datos) && datos[pos]>>4 == 0x1 {
		cantidad = int(datos[pos+1])
		pos += 2
	}
	for i := 0; i < cantidad; i++ {
		clave := textoObjeto(leerRef(pos + i*tamRef))
		valor := textoObjeto(leerRef(pos + (cantidad+i)*tamRef))
		if clave != "" {
			resultado[clave] = valor
		}
	}
	return resultado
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
