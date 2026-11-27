package recompilador

import (
	"bytes"
	"testing"
)

func TestCompilarA32(t *testing.T) {
	programa := []uint32{
		0xE3A00C01, // MOV r0, #0x100
		0xE3A01007, // MOV r1, #7
		0xE0822001, // ADD r2, r0, r1
		0xE5802000, // STR r2, [r0]
	}
	modulo, err := CompilarA32(programa)
	if err != nil {
		t.Fatalf("CompilarA32: %v", err)
	}
	if !bytes.HasPrefix(modulo, []byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}) {
		t.Fatalf("cabecera WASM inválida: % X", modulo[:8])
	}
	if !bytes.Contains(modulo, []byte("run")) || !bytes.Contains(modulo, []byte("memory")) {
		t.Fatal("el módulo no exporta run y memory")
	}
	if modulo[len(modulo)-1] != 0x0B {
		t.Fatal("la función no termina con end")
	}
}

func TestCompilarRechazaNoRecompilable(t *testing.T) {
	if _, err := CompilarA32([]uint32{0xEF000000}); err == nil {
		t.Fatal("SVC no debería ser recompilable en este subconjunto")
	}
}
