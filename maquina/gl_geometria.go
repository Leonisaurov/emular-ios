package maquina

import (
	"encoding/binary"
	"math"

	"nucleo/core"
)

// Lectura de geometría del invitado (C1): índices y vértices/UV
// desde VBOs o desde la memoria de la app, con desplazamiento y
// stride declarados por glVertexPointer/glTexCoordPointer.

func indiceEn(vertices, indices []byte, indir, k, tam uint32) (uint32, bool) {
	pos := uint64(indir) + uint64(k*tam)
	if indir == 0 {
		pos = uint64(k * tam)
	}
	if pos+uint64(tam) > uint64(len(indices)) {
		return 0, false
	}
	var indice uint32
	if tam == 2 {
		indice = uint32(binary.LittleEndian.Uint16(indices[pos : pos+2]))
	} else {
		indice = binary.LittleEndian.Uint32(indices[pos : pos+4])
	}
	if uint64(indice)*8+8 > uint64(len(vertices)) {
		return 0, false
	}
	return indice, true
}

// leerPar lee dos float32 de la fuente de un atributo: un VBO (desplazamiento
// desde su inicio) o la memoria de la app (dirección absoluta).
func leerPar(datos []byte, base, indice, stride uint32, memoria *core.MemoriaPlana) (float32, float32, bool) {
	off := uint64(base) + uint64(indice)*uint64(stride)
	if len(datos) > 0 {
		if off+8 > uint64(len(datos)) {
			return 0, 0, false
		}
		return math.Float32frombits(binary.LittleEndian.Uint32(datos[off : off+4])),
			math.Float32frombits(binary.LittleEndian.Uint32(datos[off+4 : off+8])), true
	}
	if off+8 > uint64(memoria.Tamano()) {
		return 0, 0, false
	}
	return math.Float32frombits(memoria.Leer32(uint32(off))),
		math.Float32frombits(memoria.Leer32(uint32(off) + 4)), true
}

// leerUV lee las coordenadas de textura de un vértice con el tipo declarado
// en glTexCoordPointer.
func leerUV(datos []byte, base, indice, stride, tipo uint32, memoria *core.MemoriaPlana) (float32, float32) {
	off := uint64(base) + uint64(indice)*uint64(stride)
	if len(datos) > 0 {
		if off+8 > uint64(len(datos)) {
			return 0, 0
		}
		switch tipo {
		case 0x1406:
			return math.Float32frombits(binary.LittleEndian.Uint32(datos[off : off+4])),
				math.Float32frombits(binary.LittleEndian.Uint32(datos[off+4 : off+8]))
		case 0x1402:
			return float32(int16(binary.LittleEndian.Uint16(datos[off : off+2]))),
				float32(int16(binary.LittleEndian.Uint16(datos[off+2 : off+4])))
		case 0x1403:
			return float32(binary.LittleEndian.Uint16(datos[off : off+2])),
				float32(binary.LittleEndian.Uint16(datos[off+2 : off+4]))
		}
		return 0, 0
	}
	if off+8 > uint64(memoria.Tamano()) {
		return 0, 0
	}
	switch tipo {
	case 0x1402:
		return float32(int16(memoria.Leer16(uint32(off)))), float32(int16(memoria.Leer16(uint32(off) + 2)))
	case 0x1403:
		return float32(memoria.Leer16(uint32(off))), float32(memoria.Leer16(uint32(off) + 2))
	}
	return math.Float32frombits(memoria.Leer32(uint32(off))),
		math.Float32frombits(memoria.Leer32(uint32(off) + 4))
}

// leerTerna lee tres float32 de la fuente de un atributo (VBO o memoria).
func leerTerna(datos []byte, base, indice, stride uint32, memoria *core.MemoriaPlana) (float32, float32, float32, bool) {
	off := uint64(base) + uint64(indice)*uint64(stride)
	if len(datos) > 0 {
		if off+12 > uint64(len(datos)) {
			return 0, 0, 0, false
		}
		return math.Float32frombits(binary.LittleEndian.Uint32(datos[off : off+4])),
			math.Float32frombits(binary.LittleEndian.Uint32(datos[off+4 : off+8])),
			math.Float32frombits(binary.LittleEndian.Uint32(datos[off+8 : off+12])), true
	}
	if off+12 > uint64(memoria.Tamano()) {
		return 0, 0, 0, false
	}
	return math.Float32frombits(memoria.Leer32(uint32(off))),
		math.Float32frombits(memoria.Leer32(uint32(off) + 4)),
		math.Float32frombits(memoria.Leer32(uint32(off) + 8)), true
}

// vptrOffset devuelve el desplazamiento dentro del VBO que la app pasó a
// glVertexPointer (0 si no publicó puntero).
func vptrOffset(dir uint32) uint32 { return dir }
