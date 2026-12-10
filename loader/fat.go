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

// ArquitecturaMachO describe un slice de un contenedor fat (o el único
// ejecutable thin) sin extraerlo. Bits es 32 o 64 según el bit ABI64 del
// cputype (0x01000000). Elegido marca el slice que SeleccionarSliceMachO
// devolvería: el primer armv7 si existe y, si no, el primer ARM de 32 bits.
type ArquitecturaMachO struct {
	CpuType    uint32
	CpuSubtype uint32
	Offset     uint32
	Tamano     uint32
	Bits       int
	Etiqueta   string
	Elegido    bool
}

// EtiquetaArquitectura nombra un par cputype/cpusubtype de forma estable.
func EtiquetaArquitectura(cpu, sub uint32) string {
	switch cpu {
	case cpuTypeARM:
		switch sub {
		case subtypeARMv7:
			return "armv7"
		case subtypeARMv6:
			return "armv6"
		case 0x0B:
			return "armv7s"
		default:
			return fmt.Sprintf("arm(%d)", sub)
		}
	case cpuTypeARM64:
		return "arm64"
	case 7:
		return "x86"
	case 0x01000007:
		return "x86_64"
	default:
		return fmt.Sprintf("cpu-%d", cpu)
	}
}

const (
	cpuTypeARM64 = uint32(0x0100000C)
	machoMagic64 = uint32(0xFEEDFACF) // MH_MAGIC_64 leído en little-endian
)

// ArquitecturasMachO lista todos los slices de un ejecutable fat o thin,
// incluidos los de 64 bits que el lector de 32 bits no puede interpretar:
// se listan, nunca se fingen soportados.
func ArquitecturasMachO(datos []byte) ([]ArquitecturaMachO, error) {
	if EsFAT(datos) {
		numero := int(binary.BigEndian.Uint32(datos[4:8]))
		if numero < 1 || numero > maxArquitecturas || len(datos) < 8+numero*tamanoFatArch {
			return nil, fmt.Errorf("%w: %d arquitecturas", ErrFATNoValido, numero)
		}
		arq := make([]ArquitecturaMachO, 0, numero)
		primeroARM, primeroARMv7 := -1, -1
		for i := 0; i < numero; i++ {
			base := 8 + i*tamanoFatArch
			cpu := binary.BigEndian.Uint32(datos[base : base+4])
			sub := binary.BigEndian.Uint32(datos[base+4 : base+8])
			off := binary.BigEndian.Uint32(datos[base+8 : base+12])
			tam := binary.BigEndian.Uint32(datos[base+12 : base+16])
			if uint64(off)+uint64(tam) > uint64(len(datos)) {
				return nil, fmt.Errorf("%w: slice %d fuera del fichero", ErrFATNoValido, i)
			}
			bits := 32
			if cpu&0x01000000 != 0 {
				bits = 64
			}
			if cpu == cpuTypeARM {
				if primeroARM < 0 {
					primeroARM = i
				}
				if sub == subtypeARMv7 && primeroARMv7 < 0 {
					primeroARMv7 = i
				}
			}
			arq = append(arq, ArquitecturaMachO{
				CpuType: cpu, CpuSubtype: sub, Offset: off, Tamano: tam,
				Bits: bits, Etiqueta: EtiquetaArquitectura(cpu, sub),
			})
		}
		switch {
		case primeroARMv7 >= 0:
			arq[primeroARMv7].Elegido = true
		case primeroARM >= 0:
			arq[primeroARM].Elegido = true
		}
		return arq, nil
	}
	// Thin: cabecera Mach-O de 32 o 64 bits, little-endian.
	if len(datos) < 12 {
		return nil, fmt.Errorf("%w: cabecera truncada", ErrMachONoValido)
	}
	magic := binary.LittleEndian.Uint32(datos[:4])
	switch magic {
	case machoMagicBE, machoMagicLE, machoMagic64:
	default:
		return nil, fmt.Errorf("%w: magic 0x%08X", ErrMachONoValido, magic)
	}
	cpu := binary.LittleEndian.Uint32(datos[4:8])
	sub := binary.LittleEndian.Uint32(datos[8:12])
	bits := 32
	if magic == machoMagic64 {
		bits = 64
	}
	return []ArquitecturaMachO{{
		CpuType: cpu, CpuSubtype: sub, Offset: 0, Tamano: uint32(len(datos)),
		Bits: bits, Etiqueta: EtiquetaArquitectura(cpu, sub),
		Elegido: cpu == cpuTypeARM && bits == 32,
	}}, nil
}

// SliceElegido devuelve la etiqueta del slice marcado como elegido, o ""
// si ninguno es un ARM de 32 bits interpretable por el lector.
func SliceElegido(arq []ArquitecturaMachO) string {
	for _, a := range arq {
		if a.Elegido {
			return a.Etiqueta
		}
	}
	return ""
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
