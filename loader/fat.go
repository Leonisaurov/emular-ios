package loader

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Los IPA de la época de ARMv7 suelen llevar un ejecutable "fat" (universal)
// con varios slices. El lector del proyecto sólo interpreta Mach-O thin de 32
// bits, así que aquí se selecciona el slice ARM antes de pasar al lector.
const (
	fatMagic         = uint32(0xCAFEBABE)
	fatMagicCigam    = uint32(0xBEBAFECA)
	subtypeARMv6     = uint32(0x06)
	subtypeARMv7     = uint32(0x09)
	tamanoFatArch    = 20
	maxArquitecturas = 32
)

// ErrFATNoValido se devuelve cuando el contenedor fat está mal formado o no
// contiene un slice ARM de 32 bits.
var ErrFATNoValido = errors.New("fat: contenedor o slice ARM no válido")

// EsFAT reconoce la cabecera de un binario universal. Los bytes canónicos son
// CA FE BA BE; al leerlos como little-endian se obtiene fatMagicCigam.
func EsFAT(datos []byte) bool {
	if len(datos) < 8 {
		return false
	}
	m := binary.BigEndian.Uint32(datos[:4])
	return m == fatMagic || m == fatMagicCigam
}

// SeleccionarSliceMachO extrae el slice ARMv7 de un binario fat. Si no hay
// ARMv7, prueba ARMv6 y, en último término, el primer slice con cputype ARM.
// Devuelve los bytes del slice y una etiqueta ("armv7", "armv6" o "arm").
func SeleccionarSliceMachO(datos []byte) ([]byte, string, error) {
	if !EsFAT(datos) {
		return nil, "", ErrFATNoValido
	}
	numero := int(binary.BigEndian.Uint32(datos[4:8]))
	if numero < 1 || numero > maxArquitecturas || len(datos) < 8+numero*tamanoFatArch {
		return nil, "", fmt.Errorf("%w: %d arquitecturas", ErrFATNoValido, numero)
	}
	var respaldo []byte
	etiquetaRespaldo := ""
	for i := 0; i < numero; i++ {
		base := 8 + i*tamanoFatArch
		cpu := binary.BigEndian.Uint32(datos[base : base+4])
		sub := binary.BigEndian.Uint32(datos[base+4 : base+8])
		off := binary.BigEndian.Uint32(datos[base+8 : base+12])
		tam := binary.BigEndian.Uint32(datos[base+12 : base+16])
		if uint64(off)+uint64(tam) > uint64(len(datos)) {
			return nil, "", fmt.Errorf("%w: slice %d fuera del fichero", ErrFATNoValido, i)
		}
		if cpu != cpuTypeARM {
			continue
		}
		if sub == subtypeARMv7 {
			return datos[off : off+tam], "armv7", nil
		}
		if respaldo == nil {
			respaldo = datos[off : off+tam]
			etiquetaRespaldo = map[uint32]string{subtypeARMv6: "armv6", 0x0B: "armv7s"}[sub]
			if etiquetaRespaldo == "" {
				etiquetaRespaldo = "arm"
			}
		}
	}
	if respaldo != nil {
		return respaldo, etiquetaRespaldo, nil
	}
	return nil, "", fmt.Errorf("%w: sin slice ARM de 32 bits", ErrFATNoValido)
}

// MachOThin normaliza un ejecutable: si ya es thin lo devuelve tal cual; si es
// fat extrae el slice ARM y devuelve su etiqueta. Nunca descifra ni ejecuta.
func MachOThin(datos []byte) ([]byte, string, error) {
	if EsMachO(datos) {
		return datos, "", nil
	}
	if !EsFAT(datos) {
		return nil, "", ErrMachONoValido
	}
	slice, arquitectura, err := SeleccionarSliceMachO(datos)
	if err != nil {
		return nil, "", err
	}
	if !EsMachO(slice) {
		return nil, "", fmt.Errorf("%w: el slice %s no es Mach-O de 32 bits", ErrFATNoValido, arquitectura)
	}
	return slice, arquitectura, nil
}
