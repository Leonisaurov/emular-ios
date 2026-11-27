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

func TestCompilarLogicas(t *testing.T) {
	programa := []uint32{
		0xE3A000F0, // MOV r0, #0xF0
		0xE3A0100C, // MOV r1, #0x0C
		0xE0012001, // AND r2, r1, r1 -> 0x0C
		0xE1813000, // ORR r3, r1, r0 -> 0xFC
		0xE2614001, // RSB? no; BIC r4, r1, r1 -> 0 (se rechaza por r4)
	}
	_, err := CompilarA32(programa)
	if err == nil {
		t.Fatal("se esperaba rechazo por usar r4")
	}
	programa = programa[:4]
	modulo, err := CompilarA32(programa)
	if err != nil {
		t.Fatalf("CompilarA32 lógicas: %v", err)
	}
	if !bytes.HasPrefix(modulo, []byte{0x00, 0x61, 0x73, 0x6D}) {
		t.Fatal("cabecera WASM inválida")
	}
}

func TestCompilarRechazaNoRecompilable(t *testing.T) {
	if _, err := CompilarA32([]uint32{0xEF000000}); err == nil {
		t.Fatal("SVC no debería ser recompilable en este subconjunto")
	}
}
