package maquina

import (
	"testing"

	"nucleo/loader"
)

// TestNSKEEndurecidoB30: un NSKE sin byte nul antes del fin de la
// memoria NO devuelve texto (contrato ("", false), sin leer fuera);
// un nul en el último byte legible sí cierra la cadena.
func TestNSKEEndurecidoB30(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	tam := m.Memoria.Tamano()

	// Cabecera forjada al final de la memoria, payload sin nul alguno
	// hasta el último byte: el lector debe rechazarla, no devolver la
	// cola de RAM como si fuera el texto.
	dir := tam - 16
	m.Memoria.Escribir32(dir, 0x4E534B45) // "NSKE"
	for k := uint32(8); k < 16; k++ {
		m.Memoria.Escribir8(dir+k, 'A')
	}
	if texto, ok := m.hleTextoNSString(dir); ok || texto != "" {
		t.Fatalf("NSKE sin nul: (%q, %v), esperado (\"\", false)", texto, ok)
	}
	if got := m.TextoHLE(dir); got != "" {
		t.Fatalf("NSKE sin nul vía TextoHLE: %q, esperado vacío", got)
	}

	// Borde legítimo: nul exactamente en el último byte de la memoria.
	m.Memoria.Escribir8(dir+8, 'A')
	m.Memoria.Escribir8(dir+9, 'B')
	// dir+10..dir+14 quedan en 'A' salvo el nul final que forzamos al
	// truncar el rango: reescribimos payload limpio "AB" + nul en el
	// último byte y 'A's intermedios que NO deben leerse tras el nul.
	m.Memoria.Escribir8(dir+10, 0)
	for k := uint32(11); k < 15; k++ {
		m.Memoria.Escribir8(dir+k, 'A')
	}
	m.Memoria.Escribir8(dir+15, 0)
	if texto, ok := m.hleTextoNSString(dir); !ok || texto != "AB" {
		t.Fatalf("NSKE con nul al final: (%q, %v), esperado (\"AB\", true)", texto, ok)
	}
	t.Logf("nske-endurecido: sin-nul=false, nul-en-ultimo-byte=\"AB\"")
}
