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
	// machoMagicLE es el valor que el generador propio escribe con
	// LittleEndian.PutUint32 (bytes FE ED FA CE). Se conserva por compatibilidad
	// con las demos generadas por cmd/genbin.
	machoMagicLE = uint32(0xCEFAEDFE)
	// machoMagicBE es MH_MAGIC: un Mach-O little-endian auténtico guarda los
	// bytes CE FA ED FE, que al leerse con LittleEndian dan este valor. Es el
	// magic de los IPA reales de ARMv7 y también se acepta aquí.
	machoMagicBE = uint32(0xFEEDFACE)
	cpuTypeARM   = uint32(12)

	lcSegment      = uint32(0x1)
	lcSymtab       = uint32(0x2)
	lcLoadDylib    = uint32(0xC)
	lcDysymtab     = uint32(0xB)
	lcMain         = uint32(0x80000028)
	lcUnixThread   = uint32(0x5)
	lcDyldInfoOnly = uint32(0x80000022)
)

// Errores específicos del lector Mach-O.
var (
	ErrMachONoValido     = errors.New("mach-o: cabecera o magic no válido")
	ErrMachOArquitectura = errors.New("mach-o: se requiere ARM de 32 bits (cputype 12)")
	ErrMachOOrden        = errors.New("mach-o: orden de carga mal formado")
)

// SegmentoMachO describe un segmento mapeado de un binario Mach-O.
type SegmentoMachO struct {
	Nombre  string
	Dir     uint32
	Tamano  uint32
	Archivo uint32
	// TamanoMem es el vmsize declarado (puede superar al tamaño en fichero
	// en segmentos .bss); Tamano sigue siendo el filesize.
	TamanoMem uint32
}

// SeccionMachO describe una sección dentro de un LC_SEGMENT.
type SeccionMachO struct {
	Segmento   string
	Nombre     string
	Dir        uint32
	Archivo    uint32
	Tamano     uint32
	Flags      uint32
	Reservado1 uint32 // primer índice en la tabla de símbolos indirectos
}

// Relocacion describe un puntero de datos que dyld rellena con la dirección
// del símbolo resuelto. Es distinta de la tabla indirecta: ésta última son
// GOT/lazy pointers, aquélla son punteros en secciones como __objc_const.
type Relocacion struct {
	Dir           uint32
	IndiceSimbolo uint32
	Simbolo       string
}

// MachOInfo es el resultado de inspeccionar un Mach-O de 32 bits.
type MachOInfo struct {
	CPUType        uint32
	FileType       uint32
	Entrada        uint32
	Segmentos      []SegmentoMachO
	Simbolos       map[string]uint32 // símbolos N_SECT resueltos
	Indefinidos    []string          // símbolos N_UNDF pendientes de dyld
	Dependencias   []string          // dylibs de LC_LOAD_DYLIB
	NumSimbolos    uint32            // entradas totales de LC_SYMTAB
	SimbolosIndice []string          // nombre de cada entrada nlist
	Indirectos     []uint32          // tabla indirecta de LC_DYSYMTAB
	Secciones      []SeccionMachO
	ObjCClases     map[uint32]string
	ObjCMetodos    map[string]map[string]uint32 // clase -> selector -> IMP
	Rebases        []uint32                     // direcciones de punteros a reelocalizar
	Relocaciones   []Relocacion                 // punteros de datos resueltos por dyld
	Ordenes        uint32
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
	// Se aceptan ambos valores: las demos propias usan el byte order invertido
	// de cmd/genbin y los Mach-O reales de ARMv7 usan MH_MAGIC little-endian.
	if magic != machoMagicLE && magic != machoMagicBE {
		return nil, fmt.Errorf("%w: magic 0x%08X", ErrMachONoValido, magic)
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
		Simbolos: make(map[string]uint32),
	}
	offset := uint32(28)
	var textDir uint32
	var symoff, nsyms, stroff, strsize uint32
	var rebaseOff, rebaseSize uint32
	var bindOff, bindSize, lazyBindOff, lazyBindSize uint32
	var extrelOff, extrelCantidad uint32
	tieneSimtab := false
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
				Nombre: nombre, Dir: vmaddr, Tamano: filesize, Archivo: fileoff, TamanoMem: vmsize,
			})
			if nombre == "__TEXT" {
				textDir = vmaddr
			}
			numSecciones := leer(offset + 48)
			baseSec := offset + 56
			for s := uint32(0); s < numSecciones; s++ {
				inicio := baseSec + s*68
				if uint64(inicio)+68 > uint64(offset)+uint64(cmdsize) ||
					uint64(inicio)+68 > uint64(len(datos)) {
					return nil, fmt.Errorf("%w: sección %d truncada", ErrMachOOrden, s)
				}
				info.Secciones = append(info.Secciones, SeccionMachO{
					Segmento:   nombre,
					Nombre:     strings.TrimRight(string(datos[inicio:inicio+16]), "\x00"),
					Dir:        leer(inicio + 32),
					Archivo:    leer(inicio + 40),
					Tamano:     leer(inicio + 36),
					Flags:      leer(inicio + 56),
					Reservado1: leer(inicio + 60),
				})
			}
		case lcDyldInfoOnly:
			if cmdsize < 48 {
				return nil, fmt.Errorf("%w: LC_DYLD_INFO_ONLY de %d bytes", ErrMachOOrden, cmdsize)
			}
			rebaseOff, rebaseSize = leer(offset+8), leer(offset+12)
			bindOff, bindSize = leer(offset+16), leer(offset+20)
			lazyBindOff, lazyBindSize = leer(offset+32), leer(offset+36)
		case lcLoadDylib:
			if cmdsize < 24 {
				return nil, fmt.Errorf("%w: LC_LOAD_DYLIB de %d bytes", ErrMachOOrden, cmdsize)
			}
			nombreOff := leer(offset + 8)
			inicio := offset + nombreOff
			if uint64(inicio) >= uint64(len(datos)) {
				return nil, fmt.Errorf("%w: nombre de dylib fuera del fichero", ErrMachOOrden)
			}
			fin := uint32(len(datos))
			nombre := string(datos[inicio:fin])
			if corte := strings.IndexByte(nombre, 0); corte >= 0 {
				nombre = nombre[:corte]
			}
			nombre = strings.TrimSpace(nombre)
			if nombre != "" {
				info.Dependencias = append(info.Dependencias, nombre)
			}
		case lcSymtab:
			if cmdsize < 24 {
				return nil, fmt.Errorf("%w: LC_SYMTAB de %d bytes", ErrMachOOrden, cmdsize)
			}
			symoff = leer(offset + 8)
			nsyms = leer(offset + 12)
			stroff = leer(offset + 16)
			strsize = leer(offset + 20)
			tieneSimtab = true
		case lcDysymtab:
			if cmdsize < 80 {
				return nil, fmt.Errorf("%w: LC_DYSYMTAB de %d bytes", ErrMachOOrden, cmdsize)
			}
			indirectOff := leer(offset + 56)
			cantidad := leer(offset + 60)
			extrelOff, extrelCantidad = leer(offset+64), leer(offset+68)
			if extrelCantidad > 1<<20 || uint64(extrelOff)+uint64(extrelCantidad)*8 > uint64(len(datos)) {
				return nil, fmt.Errorf("%w: relocaciones externas fuera del fichero", ErrMachOOrden)
			}
			if cantidad > 1<<20 || uint64(indirectOff)+uint64(cantidad)*4 > uint64(len(datos)) {
				return nil, fmt.Errorf("%w: tabla indirecta fuera del fichero", ErrMachOOrden)
			}
			for i := uint32(0); i < cantidad; i++ {
				info.Indirectos = append(info.Indirectos, leer(indirectOff+i*4))
			}
		case lcMain:
			if cmdsize < 24 {
				return nil, fmt.Errorf("%w: LC_MAIN de %d bytes", ErrMachOOrden, cmdsize)
			}
			info.Entrada = textDir + leer(offset+8)
		case lcUnixThread:
			// Los ejecutables anteriores a iOS 5 no traen LC_MAIN: el pc está en
			// el estado ARM_THREAD_STATE (flavor 1, 17 palabras; pc es la 15ª).
			if info.Entrada == 0 && cmdsize >= 16+17*4 &&
				leer(offset+8) == 1 && leer(offset+12) == 17 {
				info.Entrada = leer(offset + 16 + 15*4)
			}
		}
		offset += cmdsize
	}
	if info.Entrada == 0 && len(info.Segmentos) > 0 {
		info.Entrada = info.Segmentos[0].Dir
	}
	if tieneSimtab {
		if err := resolverSimbolos(datos, symoff, nsyms, stroff, strsize, info); err != nil {
			return nil, err
		}
	}
	info.Relocaciones = leerRelocaciones(datos, extrelOff, extrelCantidad, info.NumSimbolos)
	// Punteros externos resueltos por los opcodes de enlace de dyld: en este
	// IPA las clases importadas (UIButton…) viven aquí, no en la tabla de
	// relocaciones, así que sin interpretarlos sus slots quedan a cero.
	if bindSize > 0 {
		enlaces, err := leerEnlaces(datos, bindOff, bindSize, info, false)
		if err != nil {
			return nil, err
		}
		info.Relocaciones = append(info.Relocaciones, enlaces...)
	}
	if lazyBindSize > 0 {
		enlaces, err := leerEnlaces(datos, lazyBindOff, lazyBindSize, info, true)
		if err != nil {
			return nil, err
		}
		info.Relocaciones = append(info.Relocaciones, enlaces...)
	}
	if rebaseSize > 0 {
		rebases, err := leerRebases(datos, rebaseOff, rebaseSize, info)
		if err != nil {
			return nil, err
		}
		info.Rebases = rebases
	}
	if err := leerObjetosC(datos, info); err != nil {
		return nil, err
	}
	return info, nil
}

// resolverSimbolos interpreta las entradas nlist de 32 bits (12 bytes) y
// conserva los símbolos de sección (N_SECT) con valor no nulo. La tabla de
// cadenas se acota al tamaño declarado para no leer fuera del archivo.
func resolverSimbolos(datos []byte, symoff, nsyms, stroff, strsize uint32, info *MachOInfo) error {
	if nsyms == 0 {
		return nil
	}
	if uint64(symoff)+uint64(nsyms)*12 > uint64(len(datos)) ||
		uint64(stroff)+uint64(strsize) > uint64(len(datos)) {
		return fmt.Errorf("%w: LC_SYMTAB fuera del fichero", ErrMachOOrden)
	}
	cadenas := datos[stroff : stroff+strsize]
	info.NumSimbolos = nsyms
	info.SimbolosIndice = make([]string, nsyms)
	for i := uint32(0); i < nsyms; i++ {
		base := symoff + i*12
		indice := binary.LittleEndian.Uint32(datos[base : base+4])
		tipo := datos[base+4]
		valor := binary.LittleEndian.Uint32(datos[base+8 : base+12])
		clase := tipo & 0x0E
		if clase != 0x0E && clase != 0x00 {
			continue
		}
		if uint64(indice) >= uint64(len(cadenas)) {
			continue
		}
		fin := indice
		for uint64(fin) < uint64(len(cadenas)) && cadenas[fin] != 0 {
			fin++
		}
		nombre := string(cadenas[indice:fin])
		if nombre == "" {
			continue
		}
		info.SimbolosIndice[i] = nombre
		if clase == 0x00 {
			info.Indefinidos = append(info.Indefinidos, nombre)
			continue
		}
		if valor != 0 {
			if _, existe := info.Simbolos[nombre]; !existe {
				info.Simbolos[nombre] = valor
			}
		}
	}
	return nil
}

// leerRelocaciones extrae los punteros de datos resueltos por dyld de las
// entradas externas de LC_DYSYMTAB (r_extern=1, r_length=2).
func leerRelocaciones(datos []byte, off, cantidad, numSimbolos uint32) []Relocacion {
	var resultado []Relocacion
	leer := func(o uint32) uint32 { return binary.LittleEndian.Uint32(datos[o : o+4]) }
	for i := uint32(0); i < cantidad; i++ {
		entrada := off + i*8
		if uint64(entrada)+8 > uint64(len(datos)) {
			break
		}
		atributos := leer(entrada + 4)
		if atributos&(1<<27) == 0 || (atributos>>25)&3 != 2 {
			continue
		}
		indice := atributos & 0xFFFFFF
		if indice >= numSimbolos {
			continue
		}
		resultado = append(resultado, Relocacion{Dir: leer(entrada), IndiceSimbolo: indice})
	}
	return resultado
}

// leerRebases interpreta los opcodes de LC_DYLD_INFO_ONLY y devuelve las
// direcciones virtuales que dyld reelocalizaría antes de saltar a main.
func leerRebases(datos []byte, off, tamaño uint32, info *MachOInfo) ([]uint32, error) {
	if uint64(off)+uint64(tamaño) > uint64(len(datos)) {
		return nil, fmt.Errorf("%w: rebase fuera del fichero", ErrMachOOrden)
	}
	fin := uint64(off) + uint64(tamaño)
	pos := uint64(off)
	leerULEB := func() (uint64, bool) {
		var valor uint64
		var turno uint
		for pos < fin && turno < 64 {
			b := datos[pos]
			pos++
			valor |= uint64(b&0x7F) << turno
			if b&0x80 == 0 {
				return valor, true
			}
			turno += 7
		}
		return 0, false
	}

	var dirigidas []uint32
	segmento := uint32(0)
	dir := uint32(0)
	tipo := uint32(1) // REBASE_TYPE_POINTER
	for pos < fin {
		opcode := datos[pos]
		pos++
		switch opcode & 0xF0 {
		case 0x00: // DONE
			return dirigidas, nil
		case 0x10: // SET_TYPE_IMM
			tipo = uint32(opcode & 0x0F)
		case 0x20: // SET_SEGMENT_AND_OFFSET_ULEB
			segmento = uint32(opcode & 0x0F)
			delta, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de segmento truncado", ErrMachOOrden)
			}
			if int(segmento) >= len(info.Segmentos) {
				return nil, fmt.Errorf("%w: segmento de rebase %d", ErrMachOOrden, segmento)
			}
			dir = info.Segmentos[segmento].Dir + uint32(delta)
		case 0x30: // ADD_ADDR_ULEB
			delta, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de dirección truncado", ErrMachOOrden)
			}
			dir += uint32(delta)
		case 0x40: // ADD_ADDR_IMM_SCALED
			dir += uint32(opcode&0x0F) * 4
		case 0x50: // DO_REBASE_IMM_TIMES
			for i := uint32(0); i < uint32(opcode&0x0F); i++ {
				if tipo == 1 {
					dirigidas = append(dirigidas, dir)
				}
				dir += 4
			}
		case 0x60: // DO_REBASE_ULEB_TIMES
			veces, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de cuenta truncado", ErrMachOOrden)
			}
			if veces > 1<<20 {
				return nil, fmt.Errorf("%w: cuenta de rebase desproporcionada", ErrMachOOrden)
			}
			for i := uint64(0); i < veces; i++ {
				if tipo == 1 {
					dirigidas = append(dirigidas, dir)
				}
				dir += 4
			}
		case 0x70: // DO_REBASE_ADD_ADDR_ULEB
			if tipo == 1 {
				dirigidas = append(dirigidas, dir)
			}
			delta, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de salto truncado", ErrMachOOrden)
			}
			dir += uint32(delta) + 4
		case 0x80: // DO_REBASE_ULEB_TIMES_SKIPPING_ULEB
			veces, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de cuenta truncado", ErrMachOOrden)
			}
			salto, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de salto truncado", ErrMachOOrden)
			}
			if veces > 1<<20 {
				return nil, fmt.Errorf("%w: cuenta de rebase desproporcionada", ErrMachOOrden)
			}
			for i := uint64(0); i < veces; i++ {
				if tipo == 1 {
					dirigidas = append(dirigidas, dir)
				}
				dir += uint32(salto) + 4
			}
		default:
			return nil, fmt.Errorf("%w: opcode de rebase 0x%X", ErrMachOOrden, opcode)
		}
	}
	return dirigidas, nil
}

// leerEnlaces interpreta los opcodes de enlace (bind) de LC_DYLD_INFO_ONLY:
// cada DO_BIND escribe la dirección de un símbolo externo en un puntero de
// datos. En el IPA objetivo las clases importadas (UIButton, UIWindow…) se
// resuelven por esta vía y no por la tabla de relocaciones; sin ella sus
// slots quedan a cero y todo mensaje a la clase va a un receptor nulo.
// conSaltos=true se usa para el flujo de enlace perezoso, donde DONE separa
// entradas pero no termina el flujo.
func leerEnlaces(datos []byte, off, tamaño uint32, info *MachOInfo, conSaltos bool) ([]Relocacion, error) {
	if uint64(off)+uint64(tamaño) > uint64(len(datos)) {
		return nil, fmt.Errorf("%w: enlace fuera del fichero", ErrMachOOrden)
	}
	fin := uint64(off) + uint64(tamaño)
	pos := uint64(off)
	leerULEB := func() (uint64, bool) {
		var valor uint64
		var turno uint
		for pos < fin && turno < 64 {
			b := datos[pos]
			pos++
			valor |= uint64(b&0x7F) << turno
			if b&0x80 == 0 {
				return valor, true
			}
			turno += 7
		}
		return 0, false
	}
	leerSLEB := func() (int64, bool) {
		var valor int64
		var turno uint
		var b byte
		for pos < fin && turno < 64 {
			b = datos[pos]
			pos++
			valor |= int64(b&0x7F) << turno
			turno += 7
			if b&0x80 == 0 {
				if turno < 64 && b&0x40 != 0 {
					valor |= -1 << turno
				}
				return valor, true
			}
		}
		return 0, false
	}

	var enlaces []Relocacion
	simbolo := ""
	segmento := uint32(0)
	dir := uint32(0)
	anotar := func() {
		enlaces = append(enlaces, Relocacion{Dir: dir, Simbolo: simbolo})
	}
	for pos < fin {
		opcode := datos[pos]
		pos++
		switch opcode & 0xF0 {
		case 0x00: // DONE
			if !conSaltos {
				return enlaces, nil
			}
			// En el flujo perezoso cada entrada termina en DONE; el estado
			// se reinicia y se sigue con la siguiente.
			simbolo, segmento, dir = "", 0, 0
		case 0x10, 0x30: // SET_DYLIB_ORDINAL_IMM / SET_DYLIB_SPECIAL_IMM
		case 0x20: // SET_DYLIB_ORDINAL_ULEB
			if _, ok := leerULEB(); !ok {
				return nil, fmt.Errorf("%w: ULEB de dylib truncado", ErrMachOOrden)
			}
		case 0x40: // SET_SYMBOL_TRAILING_FLAGS_IMM
			inicio := pos
			for pos < fin && datos[pos] != 0 {
				pos++
			}
			simbolo = string(datos[inicio:pos])
			if pos < fin {
				pos++
			}
		case 0x50: // SET_TYPE_IMM
		case 0x60: // SET_ADDEND_SLEB
			if _, ok := leerSLEB(); !ok {
				return nil, fmt.Errorf("%w: SLEB de addend truncado", ErrMachOOrden)
			}
		case 0x70: // SET_SEGMENT_AND_OFFSET_ULEB
			segmento = uint32(opcode & 0x0F)
			delta, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de segmento truncado", ErrMachOOrden)
			}
			if int(segmento) >= len(info.Segmentos) {
				return nil, fmt.Errorf("%w: segmento de enlace %d", ErrMachOOrden, segmento)
			}
			dir = info.Segmentos[segmento].Dir + uint32(delta)
		case 0x80: // ADD_ADDR_ULEB
			delta, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de dirección truncado", ErrMachOOrden)
			}
			dir += uint32(delta)
		case 0x90: // DO_BIND
			anotar()
			dir += 4
		case 0xA0: // DO_BIND_ADD_ADDR_ULEB
			anotar()
			delta, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de salto truncado", ErrMachOOrden)
			}
			dir += uint32(delta) + 4
		case 0xB0: // DO_BIND_ADD_ADDR_IMM_SCALED
			anotar()
			dir += uint32(opcode&0x0F)*4 + 4
		case 0xC0: // DO_BIND_ULEB_TIMES_SKIPPING_ULEB
			veces, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de cuenta truncado", ErrMachOOrden)
			}
			salto, ok := leerULEB()
			if !ok {
				return nil, fmt.Errorf("%w: ULEB de salto truncado", ErrMachOOrden)
			}
			if veces > 1<<20 {
				return nil, fmt.Errorf("%w: cuenta de enlace desproporcionada", ErrMachOOrden)
			}
			for i := uint64(0); i < veces; i++ {
				anotar()
				dir += uint32(salto) + 4
			}
		default:
			return nil, fmt.Errorf("%w: opcode de enlace 0x%X", ErrMachOOrden, opcode)
		}
	}
	return enlaces, nil
}

// leerObjetosC interpreta el subconjunto de metadata Objective-C del ABI de
// 32 bits que hace falta para despachar mensajes: clase -> nombre y tabla
// clase -> selector -> implementación. No ejecuta nada ni lee código externo.
func leerObjetosC(datos []byte, info *MachOInfo) error {
	info.ObjCClases = make(map[uint32]string)
	info.ObjCMetodos = make(map[string]map[string]uint32)

	aArchivo := func(dir uint32) (uint32, bool) {
		for _, seg := range info.Segmentos {
			if dir >= seg.Dir && uint64(dir)+4 <= uint64(seg.Dir)+uint64(seg.Tamano) {
				return seg.Archivo + (dir - seg.Dir), true
			}
		}
		return 0, false
	}
	leerVirtual := func(dir uint32) (uint32, bool) {
		off, ok := aArchivo(dir)
		if !ok || uint64(off)+4 > uint64(len(datos)) {
			return 0, false
		}
		return binary.LittleEndian.Uint32(datos[off : off+4]), true
	}
	leerTexto := func(dir uint32) string {
		off, ok := aArchivo(dir)
		if !ok || uint64(off) >= uint64(len(datos)) {
			return ""
		}
		fin := off
		for uint64(fin) < uint64(len(datos)) && datos[fin] != 0 {
			fin++
		}
		return string(datos[off:fin])
	}

	for _, seccion := range info.Secciones {
		if seccion.Nombre != "__objc_classlist" {
			continue
		}
		for i := uint32(0); i+4 <= seccion.Tamano; i += 4 {
			off, ok := aArchivo(seccion.Dir + i)
			if !ok || uint64(off)+4 > uint64(len(datos)) {
				break
			}
			claseDir := binary.LittleEndian.Uint32(datos[off : off+4])
			ro, ok := leerVirtual(claseDir + 16) // class_t.data -> class_ro_t
			if !ok {
				continue
			}
			nombrePtr, ok := leerVirtual(ro + 16) // class_ro_t.name
			if !ok {
				continue
			}
			nombre := leerTexto(nombrePtr)
			if nombre == "" {
				continue
			}
			info.ObjCClases[claseDir] = nombre
			info.ObjCMetodos[nombre] = make(map[string]uint32)

			listaDir, ok := leerVirtual(ro + 20) // class_ro_t.baseMethods
			if !ok || listaDir == 0 {
				continue
			}
			cantidad, ok := leerVirtual(listaDir + 4)
			if !ok || cantidad > 4096 {
				continue
			}
			for j := uint32(0); j < cantidad; j++ {
				entrada := listaDir + 8 + j*12
				selPtr, ok1 := leerVirtual(entrada)
				imp, ok2 := leerVirtual(entrada + 8)
				if !ok1 || !ok2 {
					continue
				}
				selector := leerTexto(selPtr)
				if selector != "" {
					info.ObjCMetodos[nombre][selector] = imp
				}
			}
		}
	}
	return nil
}

// AImagen traduce los segmentos y símbolos ya validados a la imagen interna.
// D3 mantiene la ejecución de binarios de terceros como objetivo posterior.
func (info *MachOInfo) AImagen() *Imagen {
	segmentos := make(map[uint32][]byte, len(info.Segmentos))
	for _, seg := range info.Segmentos {
		if seg.Tamano == 0 {
			continue
		}
		// Los bytes se copian en LeerMachOCompleto; aquí se deja el hueco.
		segmentos[seg.Dir] = make([]byte, seg.Tamano)
	}
	simbolos := make(map[string]uint32, len(info.Simbolos))
	for nombre, dir := range info.Simbolos {
		simbolos[nombre] = dir
	}
	indefinidos := make(map[string]bool, len(info.Indefinidos))
	for _, nombre := range info.Indefinidos {
		indefinidos[nombre] = true
	}
	secciones := make([]string, 0, len(info.Secciones))
	for _, seccion := range info.Secciones {
		secciones = append(secciones, seccion.Nombre)
	}
	for i := range info.Relocaciones {
		// Las relocaciones de los opcodes de enlace ya traen su símbolo del
		// propio flujo de dyld (no tienen índice en la tabla).
		if info.Relocaciones[i].Simbolo != "" {
			continue
		}
		indice := info.Relocaciones[i].IndiceSimbolo
		if indice < uint32(len(info.SimbolosIndice)) {
			info.Relocaciones[i].Simbolo = info.SimbolosIndice[indice]
		}
	}
	punteros := make(map[uint32]string)
	for _, seccion := range info.Secciones {
		// S_NON_LAZY_SYMBOL_POINTERS=0x6, S_LAZY_SYMBOL_POINTERS=0x7.
		if seccion.Flags&0xFF != 0x6 && seccion.Flags&0xFF != 0x7 {
			continue
		}
		for i := uint32(0); i*4+4 <= seccion.Tamano; i++ {
			indice := seccion.Reservado1 + i
			if uint64(indice) >= uint64(len(info.Indirectos)) {
				break
			}
			sim := info.Indirectos[indice]
			if uint64(sim) >= uint64(len(info.SimbolosIndice)) {
				continue
			}
			nombre := info.SimbolosIndice[sim]
			if nombre != "" && indefinidos[nombre] {
				punteros[seccion.Dir+i*4] = nombre
			}
		}
	}
	return &Imagen{
		Entrada:      info.Entrada,
		Modo:         "a32",
		Segmentos:    segmentos,
		Simbolos:     simbolos,
		Indefinidos:  append([]string(nil), info.Indefinidos...),
		Dependencias: append([]string(nil), info.Dependencias...),
		Punteros:     punteros,
		Secciones:    secciones,
		ObjCClases:   info.ObjCClases,
		ObjCMetodos:  info.ObjCMetodos,
		Rebases:      append([]uint32(nil), info.Rebases...),
		Relocaciones: append([]Relocacion(nil), info.Relocaciones...),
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
