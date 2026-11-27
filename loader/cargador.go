package loader

import (
	"fmt"
	"sort"

	"nucleo/core"
)

// Imagen es el resultado de cargar una demo: punto de entrada, segmentos ya
// decodificados y tabla de símbolos resueltos.
type Imagen struct {
	Entrada     uint32
	Modo        string // "a32" (por defecto) o "thumb16"
	Segmentos   map[uint32][]byte
	Simbolos    map[string]uint32
	Indefinidos  []string // símbolos N_UNDF que dyld debe resolver
	Dependencias []string // dylibs declaradas por LC_LOAD_DYLIB
	Punteros     map[uint32]string // dirección de puntero indirecto -> símbolo undefined
	Secciones    []string                    // nombres de secciones de los segmentos
	ObjCClases   map[uint32]string           // clase -> nombre
	ObjCMetodos  map[string]map[string]uint32 // clase -> selector -> IMP
	Rebases      []uint32                      // punteros a reelocalizar por dyld
	Relocaciones []Relocacion                  // punteros de datos resueltos por dyld
}

// Cargador separa la interpretación del formato (Cargar) del mapado en
// memoria (Aplicar), de modo que el mismo JSON pueda aplicarse a memorias
// distintas.
type Cargador struct{}

// segmentoOrdenado describe un intervalo [dir, fin) para validar solapes.
type segmentoOrdenado struct {
	dir uint32
	fin uint64
}

// Aplicar copia los segmentos de img en mem y notifica cada símbolo resuelto.
// Valida primero todos los intervalos: un error no deja escrituras parciales.
func (c *Cargador) Aplicar(img *Imagen, mem core.Memoria32, diag core.Diagnostico) error {
	if img == nil {
		return fmt.Errorf("imagen nil: nada que aplicar")
	}
	if mem == nil {
		return fmt.Errorf("memoria nil: no se pueden aplicar segmentos")
	}

	tamanoMemoria := uint64(mem.Tamano())
	intervalos := make([]segmentoOrdenado, 0, len(img.Segmentos))
	for dir, datos := range img.Segmentos {
		fin := uint64(dir) + uint64(len(datos))
		if fin > tamanoMemoria {
			return fmt.Errorf("%w: segmento en 0x%X de %d bytes termina en 0x%X; memoria de %d bytes",
				ErrSegmentoFueraMemoria, dir, len(datos), fin, tamanoMemoria)
		}
		// Un segmento vacío no ocupa bytes: se valida, pero no entra en la
		// comparación de solapes (fin == dir lo haría parecer interior a otro).
		if len(datos) == 0 {
			continue
		}
		intervalos = append(intervalos, segmentoOrdenado{dir: dir, fin: fin})
	}

	sort.Slice(intervalos, func(i, j int) bool {
		return intervalos[i].dir < intervalos[j].dir
	})
	for i := 1; i < len(intervalos); i++ {
		anterior := intervalos[i-1]
		actual := intervalos[i]
		if anterior.fin > uint64(actual.dir) {
			return fmt.Errorf("%w: [0x%X,0x%X) y [0x%X,0x%X)",
				ErrSolapamientoSegmentos, anterior.dir, anterior.fin, actual.dir, actual.fin)
		}
	}

	for dir, datos := range img.Segmentos {
		for i, valor := range datos {
			mem.Escribir8(dir+uint32(i), valor)
		}
	}

	// dyld reelocaliza los punteros de datos antes de main. La imagen se carga
	// en su dirección virtual preferida, por lo que el slide es cero; aun así
	// se recorren las posiciones para validar que están dentro de memoria.
	for _, dir := range img.Rebases {
		if uint64(dir)+4 > tamanoMemoria {
			return fmt.Errorf("%w: rebase en 0x%X fuera de memoria", ErrSegmentoFueraMemoria, dir)
		}
		valor := mem.Leer32(dir)
		mem.Escribir32(dir, valor) // valor + slide, slide = 0
	}
	if diag != nil && len(img.Rebases) > 0 {
		diag.Evento("carga", fmt.Sprintf("%d punteros reelocalizados por dyld", len(img.Rebases)))
	}

	nombres := make([]string, 0, len(img.Simbolos))
	for nombre := range img.Simbolos {
		nombres = append(nombres, nombre)
	}
	sort.Strings(nombres)
	for _, nombre := range nombres {
		if diag == nil {
			continue
		}
		diag.Evento("carga", fmt.Sprintf("símbolo %s resuelto en 0x%X", nombre, img.Simbolos[nombre]))
	}
	return nil
}
