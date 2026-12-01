package maquina

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func nombreArchivo(f *archivoHLE) string {
	if f == nil {
		return "<nil>"
	}
	return f.nombre
}
func longitudArchivo(f *archivoHLE) int {
	if f == nil {
		return -1
	}
	return len(f.datos)
}

var depurarFreadTexto = os.Getenv("IOS_DEBUG_FREAD_TEXT") != ""

// archivoHLE representa un FILE* simulado respaldado por un recurso del
// bundle. No hay acceso al sistema de archivos del anfitrión.
type archivoHLE struct {
	nombre string
	datos  []byte
	pos    int
}

// sprintfHLE implementa el subconjunto de formato que usa el ejecutable.
// AAPCS coloca los dos primeros varargs en R2/R3; se aceptan también los
// argumentos de la pila para los formalismos con más parámetros.
var depurarVsprintf = os.Getenv("IOS_DEBUG_VSPRINTF") != ""

func (m *Maquina) sprintfHLE() {
	dst := m.Registros.R[0]
	formato := m.leerCadena(m.Registros.R[1])
	args := []uint32{m.Registros.R[2], m.Registros.R[3]}
	sp := m.Registros.R[13]
	for i := 0; i < 4; i++ {
		args = append(args, m.Memoria.Leer32(sp+uint32(i)*4))
	}
	m.escribirFormateado(dst, formato, args)
}

// vsprintfHLE atiende vsprintf(str, formato, ap). En AAPCS el va_list es un
// puntero a la zona de la pila donde el llamador dejó los argumentos
// variádicos; sin este manejador las 690 llamadas del IPA no escribían nada
// y los nombres compuestos quedaban con datos stale.
func (m *Maquina) vsprintfHLE() {
	dst := m.Registros.R[0]
	formato := m.leerCadena(m.Registros.R[1])
	va := m.Registros.R[2]
	args := make([]uint32, 8)
	for i := range args {
		args[i] = m.Memoria.Leer32(va + uint32(i)*4)
	}
	m.escribirFormateado(dst, formato, args)
}

func (m *Maquina) escribirFormateado(dst uint32, formato string, args []uint32) {
	var salida strings.Builder
	if depurarVsprintf {
		fmt.Fprintf(os.Stderr, "VSPRINTF paso=%d fmt=%q args=%X\n", m.Pasos, formato, args)
	}
	indice := 0
	for i := 0; i < len(formato); i++ {
		if formato[i] != '%' {
			salida.WriteByte(formato[i])
			continue
		}
		i++
		if i >= len(formato) {
			break
		}
		arg := uint32(0)
		if indice < len(args) {
			arg = args[indice]
			indice++
		}
		switch formato[i] {
		case '%':
			salida.WriteByte('%')
		case 's':
			if arg >= 0x1000 && arg < m.Memoria.Tamano() {
				salida.WriteString(m.leerCadena(arg))
			}
		case 'd', 'i':
			salida.WriteString(strconv.FormatInt(int64(int32(arg)), 10))
		case 'u':
			salida.WriteString(strconv.FormatUint(uint64(arg), 10))
		case 'x':
			salida.WriteString(strconv.FormatUint(uint64(arg), 16))
		case 'X':
			salida.WriteString(strings.ToUpper(strconv.FormatUint(uint64(arg), 16)))
		default:
			salida.WriteByte(formato[i])
		}
	}
	texto := salida.String()
	if depurarVsprintf {
		fmt.Fprintf(os.Stderr, "VSPRINTF-OUT paso=%d dst=0x%X texto=%q\n", m.Pasos, dst, texto)
	}
	for j := 0; j < len(texto); j++ {
		m.Memoria.Escribir8(dst+uint32(j), texto[j])
	}
	m.Memoria.Escribir8(dst+uint32(len(texto)), 0)
	m.Diag.Evento("hle", fmt.Sprintf("sprintf -> %q", texto))
}

func (m *Maquina) recursoPara(nombre string) (string, []byte, bool) {
	base := nombre
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}
	for ruta, datos := range m.Recursos {
		if strings.HasSuffix(ruta, "/"+base) || ruta == base {
			return ruta, datos, true
		}
	}
	return "", nil, false
}

func (m *Maquina) archivoDesdeHandle(h uint32) *archivoHLE {
	if m.HLE.Archivos == nil {
		return nil
	}
	return m.HLE.Archivos[h]
}

func (m *Maquina) fopenHLE() {
	nombre := m.leerCadena(m.Registros.R[0])
	if nombre == "" && m.Registros.R[0] >= 0x1000 && m.Registros.R[0] < m.Memoria.Tamano() {
		nombre = m.leerCadena(m.Memoria.Leer32(m.Registros.R[0]))
	}
	if m.HLE.Archivos == nil {
		m.HLE.Archivos = make(map[uint32]*archivoHLE)
	}
	encontrado, datos, ok := m.recursoPara(nombre)
	if !ok && nombre != "" {
		// POSIX: fopen de un archivo ausente devuelve NULL. Un handle
		// vacío hacía que sio2StreamRead recorriera un buffer inexistente.
		m.Registros.R[0] = 0
		m.Diag.Evento("hle", fmt.Sprintf("fopen %q -> no existe", nombre))
		return
	}
	if !ok {
		encontrado, datos = nombre, nil
	}
	h := uint32(0x50000 + len(m.HLE.Archivos)*0x40)
	m.HLE.Archivos[h] = &archivoHLE{nombre: encontrado, datos: datos}
	m.Registros.R[0] = h
	m.Diag.Evento("hle", fmt.Sprintf("fopen %q -> handle 0x%X (%d bytes)", nombre, h, len(datos)))
}

func (m *Maquina) freadHLE() {
	dst, tamaño, cantidad, h := m.Registros.R[0], m.Registros.R[1], m.Registros.R[2], m.Registros.R[3]
	if depurarFreadTexto && m.Pasos > 15500000 {
		f := m.archivoDesdeHandle(h)
		nombre := ""
		if f != nil {
			nombre = f.nombre
		}
		fmt.Fprintf(os.Stderr, "FREAD-TEXTO paso=%d dst=0x%X size=%d n=%d h=0x%X archivo=%q lr=0x%X\n",
			m.Pasos, dst, tamaño, cantidad, h, nombre, m.Registros.R[14])
	}
	f := m.archivoDesdeHandle(h)
	if os.Getenv("IOS_UNZDBG") != "" {
		nombre := ""
		pos := 0
		if f != nil {
			nombre, pos = f.nombre, f.pos
		}
		fmt.Fprintf(os.Stderr, "FREAD paso=%d h=0x%X size=%d n=%d dst=0x%X archivo=%q pos=%d lr=0x%X\n",
			m.Pasos, h, tamaño, cantidad, dst, nombre, pos, m.Registros.R[14])
	}
	if f == nil || tamaño == 0 || cantidad == 0 {
		m.Registros.R[0] = 0
		return
	}
	// Un sistema con memoria protegida no permite leer un recurso sobre la
	// dirección 0 ni sobre el código cargado. La app, con la cámara en otro
	// estado, pide aquí fread(dst=0, n=65554) de touch.tga: sin esta guarda
	// se sobrescribe __TEXT (p. ej. 0xE1CC) y el intérprete ejecuta datos.
	protegido := m.Memoria.Tamano() > 0x110000 && dst < 0x1000
	if dst == 0 || protegido || uint64(dst)+uint64(tamaño)*uint64(cantidad) > uint64(m.Memoria.Tamano()) {
		m.Diag.Evento("hle", fmt.Sprintf("fread: destino 0x%X inválido, %s no leído", dst, f.nombre))
		m.Registros.R[0] = 0
		return
	}
	total := uint64(tamaño) * uint64(cantidad)
	if total > 1<<24 {
		total = 1 << 24
	}
	disponible := uint64(len(f.datos)) - uint64(f.pos)
	if total > disponible {
		total = disponible
	}
	for i := uint64(0); i < total; i++ {
		m.Memoria.Escribir8(dst+uint32(i), f.datos[f.pos+int(i)])
	}
	f.pos += int(total)
	m.Registros.R[0] = uint32(total / uint64(tamaño))
	if os.Getenv("IOS_UNZDBG") != "" && total >= 1028 {
		base := uint32(1006)
		if base+8 <= uint32(total) {
			fmt.Fprintf(os.Stderr, "FREADBUF paso=%d dst+%d=", m.Pasos, base)
			for k := uint32(0); k < 8; k++ {
				fmt.Fprintf(os.Stderr, "%02X", m.Memoria.Leer8(dst+base+k))
			}
			fmt.Fprintln(os.Stderr)
		}
	}
}

func (m *Maquina) fseekHLE() {
	f := m.archivoDesdeHandle(m.Registros.R[0])
	if os.Getenv("IOS_UNZDBG") != "" {
		nombre := ""
		if f != nil {
			nombre = f.nombre
		}
		fmt.Fprintf(os.Stderr, "FSEEK paso=%d h=0x%X off=%d whence=%d archivo=%q lr=0x%X\n",
			m.Pasos, m.Registros.R[0], int32(m.Registros.R[1]), m.Registros.R[2], nombre, m.Registros.R[14])
	}
	if f == nil {
		m.Registros.R[0] = 1
		return
	}
	offset := int64(int32(m.Registros.R[1]))
	switch m.Registros.R[2] {
	case 1: // SEEK_CUR
		offset += int64(f.pos)
	case 2: // SEEK_END
		offset += int64(len(f.datos))
	}
	if offset < 0 {
		offset = 0
	}
	if offset > int64(len(f.datos)) {
		offset = int64(len(f.datos))
	}
	f.pos = int(offset)
	m.Registros.R[0] = 0
}

func (m *Maquina) ftellHLE() {
	f := m.archivoDesdeHandle(m.Registros.R[0])
	if f == nil {
		m.Registros.R[0] = ^uint32(0)
		return
	}
	m.Registros.R[0] = uint32(f.pos)
}
