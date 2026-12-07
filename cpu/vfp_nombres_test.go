package cpu

import "testing"

// TestNombresVFPOp comprueba que la lista generada del bloque const sigue
// alineada con las constantes: un nombre desplazado haría ilegible la traza.
func TestNombresVFPOp(t *testing.T) {
	pares := map[uint32]string{
		vfpMovInmediato: "vfpMovInmediato",
		vfpAEntero:      "vfpAEntero",
		vfpCargarDoble:  "vfpCargarDoble",
		vfpProducto64:   "vfpProducto64",
		vfpNmls64:       "vfpNmls64",
		vfpTruncar64:    "vfpTruncar64",
	}
	for op, nombre := range pares {
		if int(op) >= len(nombresVFPOp) || nombresVFPOp[op] != nombre {
			t.Fatalf("op %d = %q, esperado %q", op, nombresVFPOp[op], nombre)
		}
	}
}
