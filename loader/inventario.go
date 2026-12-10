package loader

import (
	"archive/zip"
	"bytes"
	"fmt"
	"path"
	"sort"
	"strings"
)

// InicializadorMachO describe una sección de punteros a funciones
// constructoras que dyld ejecutaría antes de main.
type InicializadorMachO struct {
	Segmento string
	Seccion  string
	Dir      uint32
	Punteros int
}

// InventarioMachO es la fotografia reproducible de un ejecutable: slices del
// contenedor, segmentos y secciones, dependencias, imports con su resolucion
// contra el HLE actual e inicializadores. Los simbolos desconocidos se listan
// en SinProveedor; nunca se sustituyen por exito silencioso.
type InventarioMachO struct {
	Ejecutable      string
	Arquitecturas   []ArquitecturaMachO
	SliceElegido    string
	Entrada         uint32
	Segmentos       []SegmentoMachO
	Secciones       []SeccionMachO
	Dependencias    []ResolucionDyld
	Importados      []string
	Resoluciones    []ResolucionDyld
	SinProveedor    []string
	Exactas         int
	PorPatron       int
	Inicializadores []InicializadorMachO
	SimbolosTotal   uint32
	Definidos       int
	ClasesObjC      int
	MetodosObjC     int
}

// seccionesInicializadoras son las secciones Mach-O cuyos punteros dyld
// invoca como constructores antes de entregar el control a la entrada.
var seccionesInicializadoras = map[string]bool{
	"__mod_init_func": true,
	"__init_offsets":  true,
	"__static_init":   true,
}

// InventarioDesdeMachO compone el inventario desde un MachOInfo ya leido y la
// lista de arquitecturas del contenedor (puede ser nil si no se conoce).
func InventarioDesdeMachO(info *MachOInfo, arq []ArquitecturaMachO) *InventarioMachO {
	inv := &InventarioMachO{Arquitecturas: arq, SliceElegido: SliceElegido(arq)}
	if info == nil {
		return inv
	}
	inv.Entrada = info.Entrada
	inv.Segmentos = append([]SegmentoMachO(nil), info.Segmentos...)
	inv.Secciones = append([]SeccionMachO(nil), info.Secciones...)
	inv.Dependencias = ResolverDependencias(info.Dependencias)
	inv.SimbolosTotal = info.NumSimbolos
	inv.Definidos = len(info.Simbolos)
	inv.ClasesObjC = len(info.ObjCClases)
	for _, metodos := range info.ObjCMetodos {
		inv.MetodosObjC += len(metodos)
	}

	// Imports: simbolos N_UNDF de LC_SYMTAB mas los nombres que traen los
	// opcodes de enlace de LC_DYLD_INFO (algunas clases importadas solo
	// aparecen ahi). Union ordenada y sin duplicados.
	union := make(map[string]bool)
	for _, nombre := range info.Indefinidos {
		if nombre != "" {
			union[nombre] = true
		}
	}
	for _, rel := range info.Relocaciones {
		nombre := rel.Simbolo
		if nombre == "" && uint64(rel.IndiceSimbolo) < uint64(len(info.SimbolosIndice)) {
			nombre = info.SimbolosIndice[rel.IndiceSimbolo]
		}
		if nombre != "" {
			union[nombre] = true
		}
	}
	for nombre := range union {
		inv.Importados = append(inv.Importados, nombre)
	}
	sort.Strings(inv.Importados)
	inv.Resoluciones = ResolverDyld(inv.Importados)
	for _, r := range inv.Resoluciones {
		switch {
		case !r.Resuelta:
			inv.SinProveedor = append(inv.SinProveedor, r.Nombre)
		case r.Exacta:
			inv.Exactas++
		default:
			inv.PorPatron++
		}
	}

	for _, sec := range info.Secciones {
		if seccionesInicializadoras[sec.Nombre] {
			inv.Inicializadores = append(inv.Inicializadores, InicializadorMachO{
				Segmento: sec.Segmento, Seccion: sec.Nombre, Dir: sec.Dir,
				Punteros: int(sec.Tamano / 4),
			})
		}
	}
	return inv
}

// InventarioIPA inventaria el ejecutable de un IPA sin copiarlo fuera de
// memoria. Si el slice elegido no es un Mach-O de 32 bits interpretable,
// devuelve el inventario parcial (arquitecturas y ejecutable) junto con el
// error: las arquitecturas se listan igualmente.
func InventarioIPA(datos []byte) (*InventarioMachO, *IPAInfo, error) {
	infoIPA, err := LeerIPA(datos)
	if err != nil {
		arq, nombre, aerr := ArquitecturasIPA(datos)
		if aerr != nil {
			return nil, nil, err
		}
		inv := &InventarioMachO{
			Ejecutable: nombre, Arquitecturas: arq, SliceElegido: SliceElegido(arq),
		}
		return inv, nil, fmt.Errorf("%w: %v", ErrIPANoValido, err)
	}
	crudo := infoIPA.EjecutableCrudo
	if len(crudo) == 0 {
		crudo = infoIPA.Binario
	}
	arq, aerr := ArquitecturasMachO(crudo)
	if aerr != nil {
		return &InventarioMachO{Ejecutable: infoIPA.Ejecutable}, infoIPA, aerr
	}
	inv := &InventarioMachO{Ejecutable: infoIPA.Ejecutable, Arquitecturas: arq, SliceElegido: SliceElegido(arq)}
	maq, err := LeerMachO(infoIPA.Binario)
	if err != nil {
		return inv, infoIPA, err
	}
	inv = InventarioDesdeMachO(maq, arq)
	inv.Ejecutable = infoIPA.Ejecutable
	return inv, infoIPA, nil
}

// ArquitecturasIPA localiza la entrada ejecutable de un IPA (Payload/*.app/
// <bundle>, igual que LeerIPA) y lista sus arquitecturas sin exigir que el
// slice sea interpretable. Es el camino de reserva para contenedores cuyo
// ejecutable no supera MachOThin (p. ej. fat solo de 64 bits).
func ArquitecturasIPA(datos []byte) ([]ArquitecturaMachO, string, error) {
	if !EsIPA(datos) {
		return nil, "", fmt.Errorf("%w: falta la cabecera ZIP", ErrIPANoValido)
	}
	lector, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrIPANoValido, err)
	}
	for _, fichero := range lector.File {
		nombre := strings.ReplaceAll(fichero.Name, "\\", "/")
		partes := strings.Split(nombre, "/")
		if len(partes) != 3 || partes[0] != "Payload" || !strings.HasSuffix(partes[1], ".app") {
			continue
		}
		if path.Base(nombre) != strings.TrimSuffix(partes[1], ".app") {
			continue
		}
		contenido, err := leerEntrada(fichero)
		if err != nil {
			return nil, "", err
		}
		arq, err := ArquitecturasMachO(contenido)
		if err != nil {
			return nil, "", err
		}
		return arq, nombre, nil
	}
	return nil, "", fmt.Errorf("%w: no se encontró un ejecutable Mach-O en Payload/*.app", ErrIPANoValido)
}
