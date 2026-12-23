package cpu

import "testing"

// TestDesensamblarVMOVCore: en vmov entre registro ARM y registro s,
// Rt = Vd (bits 15-12) y Sn = Vn:N (bits 19-16 y bit 7). Antes se imprimían
// cruzados y el texto inducía a error al leer trazas.
func TestDesensamblarVMOVCore(t *testing.T) {
	casos := []struct {
		palabra uint32
		quiere  string
	}{
		{0xEE181A10, "vmov r1, s16"},
		{0xEE061A10, "vmov s12, r1"},
		{0xEE161A10, "vmov r1, s12"},
	}
	for _, c := range casos {
		texto := Desensamblar(c.palabra, false)
		if texto != c.quiere {
			t.Fatalf("0x%08X: %q, esperado %q", c.palabra, texto, c.quiere)
		}
	}
}
