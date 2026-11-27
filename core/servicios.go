package core

// Servicios HLE compartidos entre el cargador (resolución dyld) y la máquina
// (despacho real). Mantenerlos aquí evita que `loader` dependa de `maquina`.
// SvcDyldBase marca el rango de servicios enlazados dinámicamente: cada
// trampolina resuelta ejecuta SVC con este valor más su índice.
const SvcDyldBase uint32 = 0x100

// SvcDyldLazy separa el número SVC del enlace perezoso del número definitivo.
// Deben ser rangos disjuntos: si se solapan, un símbolo con índice bajo puede
// despacharse como otro (p. ej. _exit como _glNormalPointer).
const SvcDyldLazy uint32 = 0x200

const (
	SvcSalir           uint32 = 0
	SvcEscribir        uint32 = 1
	SvcRendir          uint32 = 2
	SvcTick            uint32 = 3
	SvcCopiar          uint32 = 4
	SvcMarco           uint32 = 5
	SvcNSLog           uint32 = 6
	SvcObjcMsgSend     uint32 = 7
	SvcMalloc          uint32 = 8
	SvcFree            uint32 = 9
	SvcUIApplicationMain uint32 = 10
	SvcEventoFin         uint32 = 11 // retorno de un evento cooperativo HLE
)
