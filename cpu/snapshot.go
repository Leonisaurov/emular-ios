package cpu

// EstadoSnapshot es la parte del intérprete que forma parte del estado
// emulado: registros VFP, banderas, modo de ejecución y el estado interno del
// flujo (IT, pila de sombra de LR, marco de HLE). La caché de decodificación y
// el tamaño de memoria son reconstruibles y quedan fuera a propósito.
type EstadoSnapshot struct {
	VF          [64]uint32
	VFPS        uint32
	Thumb       bool
	LRPrevio    uint32
	LRBase      uint32
	PorBLX      bool
	PorTail     bool
	SaltoSVC    uint32
	PilaLR      []uint32
	PCTrasPaso  uint32
	HayTrasPaso bool
	ItEstado    uint8
	UltimaOp    Operacion
}

// CapturarEstado devuelve el estado emulado del intérprete.
func (i *Interpretador) CapturarEstado() EstadoSnapshot {
	e := EstadoSnapshot{
		VF:          i.VF,
		VFPS:        i.VFPS,
		Thumb:       i.Thumb,
		LRPrevio:    i.LRPrevio,
		LRBase:      i.LRBase,
		PorBLX:      i.PorBLX,
		PorTail:     i.PorTail,
		SaltoSVC:    i.SaltoSVC,
		PCTrasPaso:  i.pcTrasPaso,
		HayTrasPaso: i.hayTrasPaso,
		ItEstado:    i.itEstado,
		UltimaOp:    i.ultimaOp,
	}
	if len(i.PilaLR) > 0 {
		e.PilaLR = append([]uint32(nil), i.PilaLR...)
	}
	return e
}

// RestaurarEstado reaplica un estado capturado. La caché de decodificación se
// descarta: su contenido depende de la memoria y puede haber cambiado.
func (i *Interpretador) RestaurarEstado(e EstadoSnapshot) {
	i.VF = e.VF
	i.VFPS = e.VFPS
	i.Thumb = e.Thumb
	i.LRPrevio = e.LRPrevio
	i.LRBase = e.LRBase
	i.PorBLX = e.PorBLX
	i.PorTail = e.PorTail
	i.SaltoSVC = e.SaltoSVC
	i.PilaLR = append([]uint32(nil), e.PilaLR...)
	if len(i.PilaLR) > maxPilaLR {
		// Normaliza pilas de snapshots previos a la cota: solo se conservan las
		// entradas recientes, que son las que los pops consumen.
		i.PilaLR = i.PilaLR[len(i.PilaLR)-maxPilaLR:]
	}
	i.pcTrasPaso = e.PCTrasPaso
	i.hayTrasPaso = e.HayTrasPaso
	i.itEstado = e.ItEstado
	i.ultimaOp = e.UltimaOp
	for k := range i.cache {
		i.cache[k] = instruccionCache{}
	}
}
