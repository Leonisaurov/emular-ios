package cpu

import "testing"

// TestNEONVectorExigeEspacioIncondicional: la máscara de VADD/VSUB/VMUL.F32
// sobre registros d ignora D/N/M porque son bits de registro; debe exigir
// además el espacio incondicional NEON (cond=1111) o captura instrucciones
// ARM normales. `sub sp, sp, #imm` (0xE24DDD0B) se decodificaba como VADD:
// dejaba de ejecutarse (SP corrupto) y escribía un registro VFP, y el IPA
// acababa saltando a basura (W1-WASM-DERIVA).
func TestNEONVectorExigeEspacioIncondicional(t *testing.T) {
	dec := &Decodificador{}
	sub := dec.Decodificar(0xE24DDD0B)
	if sub.Operacion == OperacionVFP &&
		(sub.Inmediato == uint32(vfpSumaVector) || sub.Inmediato == uint32(vfpRestaVector) ||
			sub.Inmediato == uint32(vfpProductoVector)) {
		t.Fatalf("sub sp, sp, #imm capturada como VFP vectorial: %+v", sub)
	}
	// La forma NEON real sigue decodificándose, con D como quinto bit.
	for _, caso := range []struct {
		palabra uint32
		rd      uint8
	}{
		{0xF2000D00, 0},  // vadd.f32 d0, d0, d0
		{0xF2400D00, 32}, // vadd.f32 d16, d0, d0 (D=1)
	} {
		instr := dec.Decodificar(caso.palabra)
		if instr.Operacion != OperacionVFP || instr.Inmediato != uint32(vfpSumaVector) || instr.Rd != caso.rd {
			t.Fatalf("vadd.f32 0x%08X: got %+v, esperado vfpSumaVector Rd=%d", caso.palabra, instr, caso.rd)
		}
	}
}
