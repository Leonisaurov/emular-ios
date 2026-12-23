package maquina

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// tgaDelBundle busca un TGA del bundle con las dimensiones dadas en orden
// lexicográfico de ruta y devuelve la ruta y los píxeles tras la cabecera
// (18 bytes más el ID). La elección determinista es parte del contrato: había
// tres TGA de 128×128 (touch, touch1 y touch2) y el orden aleatorio del mapa
// hacía que la misma textura saliera distinta entre corridas idénticas.
func (m *Maquina) tgaDelBundle(ancho, alto, necesarios uint32) (string, []byte, bool) {
	for _, ruta := range m.rutasRecursos() {
		datos := m.Recursos[ruta]
		if !strings.HasSuffix(strings.ToLower(ruta), ".tga") || len(datos) < 18 {
			continue
		}
		cabecera := 18 + int(datos[0])
		tw := uint32(binary.LittleEndian.Uint16(datos[12:14]))
		th := uint32(binary.LittleEndian.Uint16(datos[14:16]))
		if tw != ancho || th != alto || uint64(cabecera)+uint64(necesarios) > uint64(len(datos)) {
			continue
		}
		return ruta, datos[cabecera:], true
	}
	return "", nil, false
}

// prepararImagenFuente rellena la imagen de la fuente antes de que
// sio2FontBuild lea sus dimensiones. La app reservó el objeto con el nombre
// "default16x16" pero no ejecutó su decodificador (el byte de formato quedó
// a cero), así que la rejilla de glifos se construía con basura.
//
// Se decodifica el TGA real del bundle: cabecera de 18 bytes, sin compresión,
// 32 bpp, con el canal alfa de los glifos. No toca la ruta JPEG.
func (m *Maquina) prepararImagenFuente(pc uint32) bool {
	if pc != 0x34458 {
		return false
	}
	font := m.Registros.R[0]
	img := m.Memoria.Leer32(font + 0x5C)
	if img == 0 || img+0x50 > m.Memoria.Tamano() || m.Memoria.Leer8(img+0x48) != 0 {
		return false
	}
	nombre := ""
	for k := uint32(0); k < 24; k++ {
		c := m.Memoria.Leer8(img + k)
		if c == 0 {
			break
		}
		nombre += string(c)
	}
	if !strings.EqualFold(nombre, "default16x16") {
		return false
	}
	for _, ruta := range m.rutasRecursos() {
		datos := m.Recursos[ruta]
		if !strings.HasSuffix(strings.ToLower(ruta), "default16x16.tga") || len(datos) < 18 {
			continue
		}
		idLen := int(datos[0])
		tipo := datos[2]
		w := int(binary.LittleEndian.Uint16(datos[12:14]))
		h := int(binary.LittleEndian.Uint16(datos[14:16]))
		bpp := int(datos[16])
		cabecera := 18 + idLen
		// E9: comparar en uint64. En wasm32 (int de 32 bits) w*h*4 con
		// w=h=65535 desborda y podía pasar la comparación antigua.
		bytesPixeles := uint64(w) * uint64(h) * 4
		if tipo != 2 || bpp != 32 || w <= 0 || h <= 0 ||
			bytesPixeles > 0xFFFFFFFF || cabecera > len(datos) ||
			bytesPixeles > uint64(len(datos)-cabecera) {
			continue
		}
		n := uint32(bytesPixeles)
		destino := m.asignarArena(n)
		if destino == 0 {
			continue
		}
		dst := m.Memoria.Rango(destino, n)
		if dst == nil {
			continue
		}
		copy(dst, datos[cabecera:cabecera+int(n)])
		m.Memoria.Escribir32(img+0x40, uint32(w))
		m.Memoria.Escribir32(img+0x44, uint32(h))
		m.Memoria.Escribir8(img+0x48, 4)
		m.Memoria.Escribir32(img+0x50, destino)
		m.HLE.FuentePixeles = destino
		m.HLE.FuenteTamanoVBO = uint32((w * h / 16 / 16) * 64)
		grid := m.asignarArena(0x60)
		if grid != 0 {
			// sio2FontBuild divide estos dos campos por el tamaño de glifo
			// (byte font+0x48 = 16) para obtener la rejilla. Con 16 daba 1×1
			// y un VBO de 64 bytes; el atlas real es de 256×256 píxeles.
			m.Memoria.Escribir32(grid+0x40, uint32(w))
			m.Memoria.Escribir32(grid+0x44, uint32(h))
			m.Memoria.Escribir32(img+0xF0, grid)
		}
		m.Diag.Evento("hle", fmt.Sprintf("fuente TGA decodificada: %s %dx%d", ruta, w, h))
		return true
	}
	return false
}
