package loader

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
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
	// E1: sin tope, cada clave vuelve a buscar <string> en todo el resto
	// del documento; con muchas claves sin valor el coste es cuadrático y
	// el parser se cuelga. El valor de un Info.plist precede o sigue muy
	// de cerca a su clave, así que basta una ventana corta y un máximo de
	// claves para mantener el trabajo lineal y acotado.
	const maxClaves = 4096
	const ventanaValor = 1024
	for i := 0; i < maxClaves; i++ {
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
		ventana := texto
		if len(ventana) > ventanaValor {
			ventana = ventana[:ventanaValor]
		}
		if valorInicio := strings.Index(ventana, "<string>"); valorInicio >= 0 {
			resto := ventana[valorInicio+8:]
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
	if tamOff < 1 || tamRef < 1 || numObjetos < 1 || tablaOff < 8 || tablaOff >= len(datos) {
		return resultado
	}
	// E1: numObjetos*tamOff podía desbordar int y hacer pasar la comprobación
	// de tamaño, con un makeslice de 2^62 entradas por detrás. Se acota primero
	// por división, que no puede desbordar, y luego se construye la tabla.
	if uint64(numObjetos) > uint64((len(datos)-tablaOff)/tamOff) {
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
	// E1: las referencias entre objetos pueden formar ciclos. El tope de
	// profundidad evita agotar la pila y el presupuesto de visitas evita que
	// un array con muchas referencias al mismo objeto explote de forma
	// exponencial: sin él, un array de 255 refs circulares cuelga el proceso.
	const profundidadMaxima = 32
	const visitasMaximas = 8192
	visitas := 0
	var textoObjeto func(int, int) string
	textoObjeto = func(ref int, profundidad int) string {
		if ref < 0 || ref >= len(offsets) || profundidad > profundidadMaxima || visitas >= visitasMaximas {
			return ""
		}
		visitas++
		// Con tamOff > 8, leerEntero descarta los bytes altos y el resultado
		// puede convertirse en un índice negativo (E1).
		if offsets[ref] < 0 || offsets[ref] >= len(datos) {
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
			if extra == 0xF && pos+1 < len(datos) && datos[pos]>>4 == 0x1 {
				cantidad = int(datos[pos+1])
				pos += 2
			}
			partes := make([]string, 0, cantidad)
			for k := 0; k < cantidad; k++ {
				if texto := textoObjeto(leerRef(pos+k*tamRef), profundidad+1); texto != "" {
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
	if raiz < 0 || raiz >= len(offsets) || offsets[raiz] < 0 || offsets[raiz] >= len(datos) {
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
		clave := textoObjeto(leerRef(pos+i*tamRef), 0)
		valor := textoObjeto(leerRef(pos+(cantidad+i)*tamRef), 0)
		if clave != "" {
			resultado[clave] = valor
		}
	}
	return resultado
}

// limiteEntradaIPA es el tope de bytes por entrada, tanto declarados como
// reales. Medido sobre las IPA de referencia (web/ipa-ref/), la entrada más
// grande es el ejecutable de manic2free.ipa con 2.653.904 bytes (~2,5 MiB);
// en mm3freeipad.ipa el mayor es de 1.238.976 bytes y la suma de todas sus
// entradas es de 4.634.012 bytes. 16 MiB deja más de 6x de holgura sobre la
// entrada real más grande y reduce el tope anterior de 64 MiB, que permitía
// asignaciones desproporcionadas por entrada.
const limiteEntradaIPA = 16 << 20

// leerEntrada acota la lectura real, no sólo el tamaño declarado: el campo
// UncompressedSize64 del ZIP puede mentir, así que el flujo descomprimido se
// limita explícitamente con io.LimitReader y se comprueba la longitud leída.
func leerEntrada(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > limiteEntradaIPA {
		return nil, fmt.Errorf("%w: entrada declarada de %d bytes supera el límite de %d",
			ErrIPANoValido, f.UncompressedSize64, limiteEntradaIPA)
	}
	lector, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer lector.Close()
	var buf bytes.Buffer
	// Leer un byte por encima del tope permite detectar el exceso sin dejar
	// que la memoria crezca más allá del límite + 1.
	if _, err := buf.ReadFrom(io.LimitReader(lector, limiteEntradaIPA+1)); err != nil {
		return nil, err
	}
	if buf.Len() > limiteEntradaIPA {
		return nil, fmt.Errorf("%w: entrada descomprimida supera el límite de %d bytes",
			ErrIPANoValido, limiteEntradaIPA)
	}
	return buf.Bytes(), nil
}

// AImagen extrae el Mach-O del IPA y lo traduce a la imagen interna. No lo
// ejecuta: la decisión D3 mantiene las IPA reales como objetivo posterior.
func (info *IPAInfo) AImagen() (*Imagen, error) {
	return CargarMachO(info.Binario)
}
