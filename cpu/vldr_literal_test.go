package cpu

import (
	"testing"

	"nucleo/core"
)

// TestVLDRLiteralD6: 0xED9F6B49 es vldr d6, [pc, #0x124] en Thumb. En el juego
// (0x6EEC8) debe cargar el doble del literal en 0x6EFF0, pero la traza del
// banco VFP mostraba que d6 no cambiaba.
func TestVLDRLiteralD6(t *testing.T) {
	visto := vfpDoble
	vfpDoble = true
	defer func() { vfpDoble = visto }()
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x80000, eventos)
	memoria.Escribir32(0x6EEC8, 0x6B49ED9F) // vldr d6,[pc,#0x124] tal como se fetcha (hw1=0xED9F)
	memoria.Escribir32(0x6EFF0, 0x66666666)
	memoria.Escribir32(0x6EFF4, 0x3FE66666)
	regs := &core.Registros{}
	regs.R[15] = 0x6EEC8
	i := NuevoInterpretador(regs, memoria, eventos)
	i.Thumb = true
	i.VF[12] = 0x3C962FCA
	i.VF[13] = 0x3F911111
	if err := i.Paso(); err != nil {
		t.Fatalf("paso: %v", err)
	}
	if i.VF[12] != 0x66666666 || i.VF[13] != 0x3FE66666 {
		t.Fatalf("vldr d6 literal no cargó: s12=%08X s13=%08X (esperado 66666666 3FE66666)",
			i.VF[12], i.VF[13])
	}
}
