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

// serviciosDyldPatrones amplía la tabla exacta con reglas observadas en un
// IPA ARMv7 real sin DRM ( Foundation/UIKit/OpenGLES/OpenAL/LibSystem/objc ).
// Se ordenan por longitud de prefijo para que la regla más específica gane.
var serviciosDyldPatrones = []struct {
	prefijo   string
	proveedor string
	servicio  uint32
}{
	{"___CFConstantStringClassReference", "CoreFoundation", core.SvcMarco},
	{"___gxx_personality", "libc++abi", core.SvcRendir},
	{"__objc_empty", "Objective-C", core.SvcRendir},
	{"___divsi3", "LibSystem", core.SvcTick},
	{"___modsi3", "LibSystem", core.SvcTick},
	{"___udivsi3", "LibSystem", core.SvcTick},
	{"___umodsi3", "LibSystem", core.SvcTick},
	{"___maskrune", "LibSystem", core.SvcRendir},
	{"___toupper", "LibSystem", core.SvcRendir},
	{"___error", "LibSystem", core.SvcRendir},
	{"___stderrp", "LibSystem", core.SvcRendir},
	{"___memcpy_chk", "LibSystem", core.SvcCopiar},
	{"___sprintf_chk", "LibSystem", core.SvcEscribir},
	{"_OBJC_METACLASS_$_", "Objective-C", core.SvcObjcMsgSend},
	{"_OBJC_CLASS_$_", "Objective-C", core.SvcObjcMsgSend},
	{"___cxa_", "libc++abi", core.SvcRendir},
	{"__ZTVN10__cxxabi", "libc++abi", core.SvcRendir},
	{"__Znwm", "libc++abi", core.SvcMalloc},
	{"__ZdlPv", "libc++abi", core.SvcFree},
	{"_al", "OpenAL", core.SvcMarco},
	{"_gl", "OpenGLES", core.SvcMarco},
	{"_kEAGL", "OpenGLES", core.SvcMarco},
	{"_objc_", "Objective-C", core.SvcObjcMsgSend},
	{"_pthread_", "LibSystem", core.SvcRendir},
	{"_NS", "Foundation", core.SvcNSLog},
	{"_CG", "CoreGraphics", core.SvcMarco},
	{"_CA", "QuartzCore", core.SvcMarco},
	{"_UI", "UIKit", core.SvcUIApplicationMain},
	{"_malloc", "LibSystem", core.SvcMalloc},
	{"_realloc", "LibSystem", core.SvcMalloc},
	{"_calloc", "LibSystem", core.SvcMalloc},
	{"_free", "LibSystem", core.SvcFree},
	{"_memcpy", "LibSystem", core.SvcCopiar},
	{"_memmove", "LibSystem", core.SvcCopiar},
	{"_memset", "LibSystem", core.SvcCopiar},
	{"_printf", "LibSystem", core.SvcEscribir},
	{"_puts", "LibSystem", core.SvcEscribir},
	{"_snprintf", "LibSystem", core.SvcEscribir},
	{"_sprintf", "LibSystem", core.SvcEscribir},
	{"__DefaultRuneLocale", "LibSystem", core.SvcRendir},
	{"__Unwind_", "LibSystem", core.SvcRendir},
	{"__divsi3", "LibSystem", core.SvcTick},
	{"__modsi3", "LibSystem", core.SvcTick},
	{"__udivsi3", "LibSystem", core.SvcTick},
	{"__umodsi3", "LibSystem", core.SvcTick},
	{"_abort", "LibSystem", core.SvcSalir},
	{"_setjmp", "LibSystem", core.SvcRendir},
	{"_longjmp", "LibSystem", core.SvcRendir},
	{"_acos", "LibSystem (math)", core.SvcTick},
	{"_asin", "LibSystem (math)", core.SvcTick},
	{"_sin", "LibSystem (math)", core.SvcTick},
	{"_cos", "LibSystem (math)", core.SvcTick},
	{"_tan", "LibSystem (math)", core.SvcTick},
	{"_atan", "LibSystem (math)", core.SvcTick},
	{"_pow", "LibSystem (math)", core.SvcTick},
	{"_exp", "LibSystem (math)", core.SvcTick},
	{"_log", "LibSystem (math)", core.SvcTick},
	{"_sqrt", "LibSystem (math)", core.SvcTick},
	{"_ceil", "LibSystem (math)", core.SvcTick},
	{"_floor", "LibSystem (math)", core.SvcTick},
	{"_frexp", "LibSystem (math)", core.SvcTick},
	{"_ldexp", "LibSystem (math)", core.SvcTick},
	{"_rint", "LibSystem (math)", core.SvcTick},
	{"_lrint", "LibSystem (math)", core.SvcTick},
	{"_fopen", "LibSystem (stdio)", core.SvcEscribir},
	{"_fclose", "LibSystem (stdio)", core.SvcRendir},
	{"_fread", "LibSystem (stdio)", core.SvcCopiar},
	{"_fwrite", "LibSystem (stdio)", core.SvcCopiar},
	{"_fprintf", "LibSystem (stdio)", core.SvcEscribir},
	{"_fseek", "LibSystem (stdio)", core.SvcRendir},
	{"_ftell", "LibSystem (stdio)", core.SvcTick},
	{"_ferror", "LibSystem (stdio)", core.SvcRendir},
	{"_tmpfile", "LibSystem (stdio)", core.SvcRendir},
	{"_sscanf", "LibSystem (stdio)", core.SvcRendir},
	{"_vsprintf", "LibSystem (stdio)", core.SvcEscribir},
	{"_getenv", "LibSystem", core.SvcRendir},
	{"_gettimeofday", "LibSystem", core.SvcTick},
	{"_atexit", "LibSystem", core.SvcRendir},
	{"_select", "LibSystem", core.SvcRendir},
	{"_sysctl", "LibSystem", core.SvcRendir},
	{"_localeconv", "LibSystem", core.SvcRendir},
	{"_qsort", "LibSystem", core.SvcRendir},
	{"_rand", "LibSystem", core.SvcTick},
	{"_srand", "LibSystem", core.SvcRendir},
	{"_srandom", "LibSystem", core.SvcRendir},
	{"_mem", "LibSystem", core.SvcCopiar},
	{"_str", "LibSystem", core.SvcCopiar},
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
// Exacta distingue la tabla de servicios concretos (serviciosDyld) de las
// reglas por prefijo (serviciosDyldPatrones).
type ResolucionDyld struct {
	Nombre    string `json:"nombre"`
	Proveedor string `json:"proveedor"`
	Servicio  uint32 `json:"servicio"`
	Resuelta  bool   `json:"resuelta"`
	Exacta    bool   `json:"exacta"`
}

// ProveedorHLE consulta la tabla sin modificar nada.
func ProveedorHLE(nombre string) (ServicioDyld, bool) {
	if servicio, ok := serviciosDyld[nombre]; ok {
		return servicio, true
	}
	for _, patron := range serviciosDyldPatrones {
		if strings.HasPrefix(nombre, patron.prefijo) {
			return ServicioDyld{Proveedor: patron.proveedor, Servicio: patron.servicio}, true
		}
	}
	return ServicioDyld{}, false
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
		if _, exacta := serviciosDyld[nombre]; exacta {
			proveedor, _ := ProveedorHLE(nombre)
			resultado = append(resultado, ResolucionDyld{
				Nombre: nombre, Proveedor: proveedor.Proveedor,
				Servicio: proveedor.Servicio, Resuelta: true, Exacta: true,
			})
			continue
		}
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
