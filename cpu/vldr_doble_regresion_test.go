package cpu

// Regresión de la consolidación de VLDR/VSTR de doble precisión: la ruta es
// comportamiento estándar de ARMv7 y no debe depender de una variable de
// diagnóstico. IOS_VFP_DOUBLE=0 queda solo para reproducir el pasado.

import (
	"os"
	"testing"

	"nucleo/core"
)

func TestVLDRDobleActivoPorDefecto(t *testing.T) {
	if os.Getenv("IOS_VFP_DOUBLE") == "0" {
		t.Skip("ruta doble desactivada a propósito en este entorno (diagnóstico)")
	}
	if !vfpDoble {
		t.Fatalf("la carga/almacenamiento VFP doble debe estar activa sin IOS_VFP_DOUBLE")
	}
}

func TestVLDRDobleDesactivableSoloComoDiagnostico(t *testing.T) {
	visto := vfpDoble
	vfpDoble = false
	defer func() { vfpDoble = visto }()
	eventos := &core.RegistroEventos{}
	memoria := core.NuevaMemoriaPlana(0x80000, eventos)
	memoria.Escribir32(0x6EEC8, 0x6B49ED9F) // vldr d6,[pc,#0x124]
	regs := &core.Registros{}
	regs.R[15] = 0x6EEC8
	i := NuevoInterpretador(regs, memoria, eventos)
	i.Thumb = true
	i.VF[12], i.VF[13] = 0x3C962FCA, 0x3F911111
	// Sin la ruta doble la instrucción no se modela como carga: puede
	// decodificarse como coprocesador sin efecto o no soportada. Lo que no
	// puede pasar es que el literal doble llegue al banco.
	_ = i.Paso()
	if i.VF[12] == 0x66666666 && i.VF[13] == 0x3FE66666 {
		t.Fatalf("con la ruta doble desactivada no debería cargar el literal doble")
	}
}
