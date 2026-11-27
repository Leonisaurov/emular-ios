package core

import "testing"

// TestDiagnosticoTypedNilNoProvocaPanico cubre el caso de una interfaz
// Diagnostico que contiene un puntero nil: la comparacion diag == nil es
// falsa, por lo que hay que detectar el typed-nil antes de emitir eventos.
func TestDiagnosticoTypedNilNoProvocaPanico(t *testing.T) {
	var nulo *RegistroEventos
	var diag Diagnostico = nulo

	if diag == nil {
		t.Fatal("la interfaz con puntero nil deberia no ser nil (condicion del test)")
	}
	if !diagnosticoNulo(diag) {
		t.Fatal("diagnosticoNulo no detecto el typed-nil")
	}

	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("panico con Diagnostico typed-nil: %v", p)
		}
	}()

	m := NuevaMemoriaPlana(4, diag)
	if got := m.Leer8(4); got != 0 {
		t.Errorf("Leer8(4) = %d, quiere 0", got)
	}
	if got := m.Leer32(2); got != 0 {
		t.Errorf("Leer32(2) = %d, quiere 0", got)
	}
	m.Escribir16(4, 0x1234)
	m.Escribir32(2, 0xDEADBEEF)

	// Tambien se comprueba la via directa, sin usar el constructor.
	directa := &MemoriaPlana{datos: make([]byte, 4), diag: diag}
	if got := directa.Leer8(4); got != 0 {
		t.Errorf("directa.Leer8(4) = %d, quiere 0", got)
	}
	directa.Escribir32(4, 1)

	// El evento se omite de forma segura incluso si se llama al receptor nil.
	nulo.Evento("cpu", "evento omitido")
	if eventos := nulo.Eventos(); len(eventos) != 0 {
		t.Errorf("len(nulo.Eventos()) = %d, quiere 0", len(eventos))
	}
	if nulo.Cantidad() != 0 {
		t.Errorf("nulo.Cantidad() = %d, quiere 0", nulo.Cantidad())
	}

	// La memoria valida sigue funcionando con el diagnostico descartado.
	m.Escribir16(0, 0xBEEF)
	if got := m.Leer16(0); got != 0xBEEF {
		t.Errorf("Leer16(0) = %#x, quiere 0xBEEF", got)
	}
}
