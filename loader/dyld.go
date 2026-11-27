// Package loader: resolución de símbolos indefinidos estilo dyld.
//
// No se carga ni se ejecuta código de terceros: se reconocen nombres de
// símbolos undefined (N_UNDF) y se asocian a servicios HLE provistos por el
// emulador. Los nombres desconocidos se informan como no resueltos.
package loader

import (
	"sort"
	"strings"

	"nucleo/core"
)

// ServicioDyld describe la provisión HLE de un símbolo undefined.
type ServicioDyld struct {
	Proveedor string
	Servicio  uint32
}

// serviciosDyld es la tabla de proveedores del núcleo. Sólo incluye entradas
// que la máquina sabe atender; está ordenada por nombre al resolverse.
var serviciosDyld = map[string]ServicioDyld{
	"_NSLog":             {"Foundation", core.SvcNSLog},
	"_NSLogv":            {"Foundation", core.SvcNSLog},
	"_objc_msgSend":      {"Objective-C", core.SvcObjcMsgSend},
	"_malloc":            {"LibSystem", core.SvcMalloc},
	"_free":              {"LibSystem", core.SvcFree},
	"_memcpy":            {"LibSystem", core.SvcCopiar},
	"_exit":              {"LibSystem", core.SvcSalir},
	"_UIApplicationMain": {"UIKit", core.SvcUIApplicationMain},
}

// dependenciasHLE mapea dylibs conocidas a proveedores del núcleo. Es una
// resolución estructural: no carga código de terceros, sólo declara qué
// framework HLE atiende esa dependencia.
var dependenciasHLE = []struct {
	patron    string
	proveedor string
	servicio  uint32
}{
	{"libobjc.A.dylib", "Objective-C", core.SvcObjcMsgSend},
	{"UIKit.framework", "UIKit", core.SvcUIApplicationMain},
	{"Foundation.framework", "Foundation", core.SvcNSLog},
	{"libSystem", "LibSystem", core.SvcCopiar},
}

// ResolverDependencias informa de cada dylib declarada por LC_LOAD_DYLIB.
func ResolverDependencias(dependencias []string) []ResolucionDyld {
	nombres := append([]string(nil), dependencias...)
	sort.Strings(nombres)
	resultado := make([]ResolucionDyld, 0, len(nombres))
	vistos := make(map[string]bool, len(nombres))
	for _, nombre := range nombres {
		if vistos[nombre] {
			continue
		}
		vistos[nombre] = true
		proveedor, servicio, ok := "", uint32(0), false
		for _, candidato := range dependenciasHLE {
			if strings.Contains(nombre, candidato.patron) {
				proveedor, servicio, ok = candidato.proveedor, candidato.servicio, true
				break
			}
		}
		resultado = append(resultado, ResolucionDyld{
			Nombre: nombre, Proveedor: proveedor, Servicio: servicio, Resuelta: ok,
		})
	}
	return resultado
}

// ResolucionDyld es el resultado observable de resolver un símbolo undefined.
type ResolucionDyld struct {
	Nombre    string `json:"nombre"`
	Proveedor string `json:"proveedor"`
	Servicio  uint32 `json:"servicio"`
	Resuelta  bool   `json:"resuelta"`
}

// ProveedorHLE consulta la tabla sin modificar nada.
func ProveedorHLE(nombre string) (ServicioDyld, bool) {
	servicio, ok := serviciosDyld[nombre]
	return servicio, ok
}

// ResolverDyld produce una lista determinista de resoluciones. Los símbolos
// no provistos por el núcleo quedan marcados como no resueltos, no se ignoran.
func ResolverDyld(indefinidos []string) []ResolucionDyld {
	nombres := append([]string(nil), indefinidos...)
	sort.Strings(nombres)
	resultado := make([]ResolucionDyld, 0, len(nombres))
	vistos := make(map[string]bool, len(nombres))
	for _, nombre := range nombres {
		if vistos[nombre] {
			continue
		}
		vistos[nombre] = true
		proveedor, ok := ProveedorHLE(nombre)
		if !ok {
			resultado = append(resultado, ResolucionDyld{Nombre: nombre, Proveedor: "sin proveedor", Resuelta: false})
			continue
		}
		resultado = append(resultado, ResolucionDyld{
			Nombre: nombre, Proveedor: proveedor.Proveedor,
			Servicio: proveedor.Servicio, Resuelta: true,
		})
	}
	return resultado
}
