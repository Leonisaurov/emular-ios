package loader

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Lector estructural de Mach-O de 32 bits. No ejecuta código de terceros ni
// elude protecciones: sólo interpreta la cabecera y las órdenes de carga para
// traducir segmentos a la imagen interna del proyecto (D3: demos propias
// primero; los binarios de terceros deben ser obtenidos legalmente).
const (
	machoMagicLE = uint32(0xCEFAEDFE)
	machoMagicBE = uint32(0xFEEDFACE)
	cpuTypeARM   = uint32(12)

	lcSegment = uint32(0x1)
	lcSymtab  = uint32(0x2)
	lcMain    = uint32(0x80000028)
)

// Errores específicos del lector Mach-O.
var (
	ErrMachONoValido     = errors.New("mach-o: cabecera o magic no válido")
	ErrMachOArquitectura = errors.New("mach-o: se requiere ARM de 32 bits (cputype 12)")
	ErrMachOOrden        = errors.New("mach-o: orden de carga mal formado")
)

// SegmentoMachO describe un segmento mapeado de un binario Mach-O.
type SegmentoMachO struct {
	Nombre   string
	Dir      uint32
	Tamano   uint32
	Archivo  uint32
}

// MachOInfo es el resultado de inspeccionar un Mach-O de 32 bits.
type MachOInfo struct {
	CPUType     uint32
	FileType    uint32
	Entrada     uint32
	Segmentos   []SegmentoMachO
	Simbolos    uint32
	Ordenes     uint32
}

// EsMachO informa de si los primeros bytes corresponden a un Mach-O de 32
// bits. Se usa para elegir entre el formato JSON de demos y este lector.
func EsMachO(datos []byte) bool {
	if len(datos) < 4 {
		return false
	}
	magic := binary.LittleEndian.Uint32(datos[:4])
	return magic == machoMagicLE || magic == machoMagicBE
}

// LeerMachO interpreta la cabecera y las órdenes de carga. Sólo acepta
// little-endian (el byte order natural de ARM en iOS de 32 bits).
func LeerMachO(datos []byte) (*MachOInfo, error) {
	if len(datos) < 28 {
		return nil, fmt.Errorf("%w: cabecera truncada", ErrMachONoValido)
	}
	magic := binary.LittleEndian.Uint32(datos[:4])
	if magic != machoMagicLE {
		return nil, fmt.Errorf("%w: magic 0x%08X (sólo little-endian)", ErrMachONoValido, magic)
	}
	leer := func(offset uint32) uint32 {
		return binary.LittleEndian.Uint32(datos[offset : offset+4])
	}

	cpu := leer(4)
	if cpu != cpuTypeARM {
		return nil, fmt.Errorf("%w: cputype=%d", ErrMachOArquitectura, cpu)
	}
	filetype := leer(12)
	ncmds := leer(16)
	sizeofcmds := leer(20)
	if ncmds > 4096 {
		return nil, fmt.Errorf("%w: demasiadas órdenes (%d)", ErrMachOOrden, ncmds)
	}
	finOrdenes := uint64(28) + uint64(sizeofcmds)
	if finOrdenes > uint64(len(datos)) {
		return nil, fmt.Errorf("%w: órdenes fuera del fichero", ErrMachOOrden)
	}

	info := &MachOInfo{
		CPUType:  cpu,
		FileType: filetype,
		Ordenes:  ncmds,
	}
	offset := uint32(28)
	var textDir uint32
	for i := uint32(0); i < ncmds; i++ {
		if uint64(offset)+8 > finOrdenes {
			return nil, fmt.Errorf("%w: orden %d truncada", ErrMachOOrden, i)
		}
		cmd := leer(offset)
		cmdsize := leer(offset + 4)
		if cmdsize < 8 || uint64(offset)+uint64(cmdsize) > finOrdenes {
			return nil, fmt.Errorf("%w: orden %d con tamaño %d", ErrMachOOrden, i, cmdsize)
		}

		switch cmd {
		case lcSegment:
			if cmdsize < 56 {
				return nil, fmt.Errorf("%w: LC_SEGMENT de %d bytes", ErrMachOOrden, cmdsize)
			}
			nombre := strings.TrimRight(string(datos[offset+8:offset+24]), "\x00")
			vmaddr := leer(offset + 24)
			vmsize := leer(offset + 28)
			fileoff := leer(offset + 32)
			filesize := leer(offset + 36)
			if uint64(fileoff)+uint64(filesize) > uint64(len(datos)) {
				return nil, fmt.Errorf("%w: segmento %q fuera del fichero", ErrMachOOrden, nombre)
			}
			if filesize > vmsize {
				return nil, fmt.Errorf("%w: segmento %q con filesize > vmsize", ErrMachOOrden, nombre)
			}
			info.Segmentos = append(info.Segmentos, SegmentoMachO{
				Nombre: nombre, Dir: vmaddr, Tamano: filesize, Archivo: fileoff,
			})
			if nombre == "__TEXT" {
				textDir = vmaddr
			}
		case lcSymtab:
			if cmdsize < 24 {
				return nil, fmt.Errorf("%w: LC_SYMTAB de %d bytes", ErrMachOOrden, cmdsize)
			}
			info.Simbolos = leer(offset + 12)
		case lcMain:
			if cmdsize < 24 {
				return nil, fmt.Errorf("%w: LC_MAIN de %d bytes", ErrMachOOrden, cmdsize)
			}
			info.Entrada = textDir + leer(offset + 8)
		}
		offset += cmdsize
	}
	if info.Entrada == 0 && len(info.Segmentos) > 0 {
		info.Entrada = info.Segmentos[0].Dir
	}
	return info, nil
}

// AImagen traduce los segmentos ya validados a la imagen interna. La tabla de
// símbolos no se resuelve todavía: es suficiente para cargar la imagen y
// comparar segmentos, no para ejecutar binarios de terceros (D3).
func (info *MachOInfo) AImagen() *Imagen {
	segmentos := make(map[uint32][]byte, len(info.Segmentos))
	for _, seg := range info.Segmentos {
		if seg.Tamano == 0 {
			continue
		}
		// Los bytes se copian en LeerMachOCompleto; aquí se deja el hueco.
		segmentos[seg.Dir] = make([]byte, seg.Tamano)
	}
	return &Imagen{
		Entrada:   info.Entrada,
		Modo:      "a32",
		Segmentos: segmentos,
		Simbolos:  make(map[string]uint32),
	}
}

// CargarMachO lee un Mach-O y devuelve una imagen con los bytes reales de sus
// segmentos, lista para Aplicar en una memoria plana.
func CargarMachO(datos []byte) (*Imagen, error) {
	info, err := LeerMachO(datos)
	if err != nil {
		return nil, err
	}
	img := info.AImagen()
	for _, seg := range info.Segmentos {
		if seg.Tamano == 0 {
			continue
		}
		copy(img.Segmentos[seg.Dir], datos[seg.Archivo:seg.Archivo+seg.Tamano])
	}
	return img, nil
}
