package core

import (
	"strings"
	"testing"
)

var _ Memoria32 = (*MemoriaPlana)(nil)

func TestTamanoMemoriaPlana(t *testing.T) {
	m := NuevaMemoriaPlana(16, nil)
	if m.Tamano() != 16 {
		t.Fatalf("Tamano() = %d, quiere 16", m.Tamano())
	}
}

func TestEscrituraLectura8(t *testing.T) {
	m := NuevaMemoriaPlana(8, nil)
	m.Escribir8(0, 0xAB)
	m.Escribir8(7, 0xCD) // ultima direccion valida
	if got := m.Leer8(0); got != 0xAB {
		t.Errorf("Leer8(0) = %#x, quiere 0xAB", got)
	}
	if got := m.Leer8(7); got != 0xCD {
		t.Errorf("Leer8(7) = %#x, quiere 0xCD", got)
	}
	if got := m.Leer8(1); got != 0 {
		t.Errorf("Leer8(1) = %#x, quiere 0", got)
	}
}

func TestEscrituraLectura16(t *testing.T) {
	m := NuevaMemoriaPlana(8, nil)
	m.Escribir16(2, 0x1234)
	m.Escribir16(6, 0xBEEF) // direccion limite: 6+2 == 8
	if got := m.Leer16(2); got != 0x1234 {
		t.Errorf("Leer16(2) = %#x, quiere 0x1234", got)
	}
	if got := m.Leer16(6); got != 0xBEEF {
		t.Errorf("Leer16(6) = %#x, quiere 0xBEEF", got)
	}
	if got := m.Leer8(2); got != 0x34 {
		t.Errorf("Leer8(2) = %#x, quiere 0x34 (little-endian)", got)
	}
	if got := m.Leer8(3); got != 0x12 {
		t.Errorf("Leer8(3) = %#x, quiere 0x12 (little-endian)", got)
	}
}

func TestEscrituraLectura32(t *testing.T) {
	m := NuevaMemoriaPlana(8, nil)
	m.Escribir32(0, 0xDEADBEEF)
	m.Escribir32(4, 0x12345678) // direccion limite: 4+4 == 8
	if got := m.Leer32(0); got != 0xDEADBEEF {
		t.Errorf("Leer32(0) = %#x, quiere 0xDEADBEEF", got)
	}
	if got := m.Leer32(4); got != 0x12345678 {
		t.Errorf("Leer32(4) = %#x, quiere 0x12345678", got)
	}
	if got := m.Leer8(0); got != 0xEF {
		t.Errorf("Leer8(0) = %#x, quiere 0xEF (little-endian)", got)
	}
}

func TestAccesosFueraDeRango(t *testing.T) {
	reg := &RegistroEventos{}
	m := NuevaMemoriaPlana(8, reg)

	// Direccion exactamente fuera de la memoria.
	if got := m.Leer8(8); got != 0 {
		t.Errorf("Leer8(8) = %d, quiere 0", got)
	}
	if got := m.Leer16(8); got != 0 {
		t.Errorf("Leer16(8) = %d, quiere 0", got)
	}
	if got := m.Leer32(8); got != 0 {
		t.Errorf("Leer32(8) = %d, quiere 0", got)
	}

	// Accesos que empiezan dentro pero cruzan el limite.
	if got := m.Leer16(7); got != 0 {
		t.Errorf("Leer16(7) = %d, quiere 0", got)
	}
	if got := m.Leer32(5); got != 0 {
		t.Errorf("Leer32(5) = %d, quiere 0", got)
	}

	// Direccion maxima: comprueba que no hay desbordamiento de uint32.
	if got := m.Leer32(^uint32(0)); got != 0 {
		t.Errorf("Leer32(maxUint32) = %d, quiere 0", got)
	}

	m.Escribir8(8, 0x11)
	m.Escribir16(8, 0x2222)
	m.Escribir32(8, 0x33333333)
	m.Escribir16(7, 0x4444)
	m.Escribir32(5, 0x55555555)

	if reg.Cantidad() != 11 {
		t.Fatalf("eventos registrados = %d, quiere 11", reg.Cantidad())
	}
	for i, ev := range reg.Eventos() {
		if ev.Categoria != "memoria" {
			t.Errorf("evento %d: categoria = %q, quiere %q", i, ev.Categoria, "memoria")
		}
		if !strings.Contains(ev.Mensaje, "fuera de rango") {
			t.Errorf("evento %d: mensaje = %q, quiere que contenga 'fuera de rango'", i, ev.Mensaje)
		}
	}

	// Los accesos ignorados no modificaron la memoria.
	for dir := uint32(0); dir < 8; dir++ {
		if got := m.Leer8(dir); got != 0 {
			t.Errorf("Leer8(%d) = %#x tras escrituras fuera de rango, quiere 0", dir, got)
		}
	}
}

func TestDiagnosticoSinEventosEnAccesosValidos(t *testing.T) {
	reg := &RegistroEventos{}
	m := NuevaMemoriaPlana(4, reg)
	m.Escribir8(0, 1)
	_ = m.Leer8(0)
	m.Escribir16(0, 2)
	_ = m.Leer16(0)
	m.Escribir32(0, 3)
	_ = m.Leer32(0)
	if reg.Cantidad() != 0 {
		t.Errorf("eventos = %d, quiere 0", reg.Cantidad())
	}
}
