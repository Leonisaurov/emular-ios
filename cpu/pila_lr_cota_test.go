package cpu

// La pila de sombra de LR se consume por el tope; su cota evita que una app
// con cientos de millones de llamadas la haga crecer sin límite.

import "testing"

func TestPilaLRAcotada(t *testing.T) {
	i := &Interpretador{}
	total := maxPilaLR + 12345
	for k := 0; k < total; k++ {
		i.apilarLR(uint32(k))
	}
	if len(i.PilaLR) > maxPilaLR {
		t.Fatalf("la pila superó la cota: %d > %d", len(i.PilaLR), maxPilaLR)
	}
	// El tope conserva la secuencia más reciente, que es la única que los pops
	// consumen.
	if n := len(i.PilaLR); n == 0 || i.PilaLR[n-1] != uint32(total-1) {
		t.Fatalf("el tope no es el último valor apilado")
	}
	for k := 1; k <= 1000; k++ {
		n := len(i.PilaLR)
		if i.PilaLR[n-1] != uint32(total-k) {
			t.Fatalf("pop %d = %d, esperado %d", k, i.PilaLR[n-1], total-k)
		}
		i.PilaLR = i.PilaLR[:n-1]
	}
}
