package maquina

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cargarDemo(t *testing.T, nombre string) []byte {
	t.Helper()
	datos, err := os.ReadFile(filepath.Join("..", "web", "demos", nombre+".json"))
	if err != nil {
		t.Fatalf("leer demo %s: %v", nombre, err)
	}
	return datos
}

func ejecutarDemo(t *testing.T, nombre string) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, nombre)); err != nil {
		t.Fatalf("cargar %s: %v", nombre, err)
	}
	if err := m.Ejecutar(256); err != nil {
		t.Fatalf("ejecutar %s: %v (instantánea: %+v)", nombre, err, m.Instantanea())
	}
	return m
}

func TestDemoHUD(t *testing.T) {
	m := ejecutarDemo(t, "hud")
	valor, ok := m.LeerSimbolo("resultado")
	if !ok || valor != 55 {
		t.Fatalf("resultado = 0x%X (ok=%v), esperado 55 (suma 1..10)", valor, ok)
	}
	if m.Pasos < 40 || m.Pasos > 50 {
		t.Fatalf("pasos = %d, esperado entre 40 y 50", m.Pasos)
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
}

func TestDemoBloc(t *testing.T) {
	m := ejecutarDemo(t, "bloc")
	for simbolo, esperado := range map[string]uint32{"and": 0x0C, "or": 0xFF, "eor": 0xF3} {
		valor, ok := m.LeerSimbolo(simbolo)
		if !ok || valor != esperado {
			t.Fatalf("%s = 0x%X (ok=%v), esperado 0x%X", simbolo, valor, ok, esperado)
		}
	}
}

func TestDemoCalcula(t *testing.T) {
	m := ejecutarDemo(t, "calcula")
	producto, _ := m.LeerSimbolo("producto")
	mla, _ := m.LeerSimbolo("mla")
	if producto != 42 || mla != 45 {
		t.Fatalf("MUL=0x%X MLA=0x%X, esperados 42 y 45", producto, mla)
	}
}

func TestDemoTerminal(t *testing.T) {
	m := ejecutarDemo(t, "terminal")
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "Hi!" {
		t.Fatalf("mensajes HLE = %q, esperado [Hi!]", m.Mensajes)
	}
	buffer, _ := m.LeerSimbolo("buffer")
	if buffer != 0x00216948 { // "Hi!\0" little-endian
		t.Fatalf("buffer = 0x%08X", buffer)
	}
}

func TestDemoThumb(t *testing.T) {
	m := ejecutarDemo(t, "bucles-thumb")
	if !m.CPU.Thumb {
		t.Fatal("la demo no activó el modo Thumb")
	}
	valor, ok := m.LeerSimbolo("resultado")
	if !ok || valor != 15 {
		t.Fatalf("resultado Thumb = 0x%X (ok=%v), esperado 15", valor, ok)
	}
	snap := m.Instantanea()
	if snap.Modo != "thumb16" {
		t.Fatalf("modo en instantánea = %q", snap.Modo)
	}
}

func TestDemoSenal(t *testing.T) {
	m := ejecutarDemo(t, "senal")
	valor, _ := m.LeerSimbolo("lsl")
	if valor != 12 {
		t.Fatalf("LSL = 0x%X, esperado 12", valor)
	}
	valor, _ = m.LeerSimbolo("rrx")
	if valor != 1 {
		t.Fatalf("RRX = 0x%X, esperado 1", valor)
	}
}

func TestDemoMapaCondicional(t *testing.T) {
	m := ejecutarDemo(t, "mapa")
	menor, _ := m.LeerSimbolo("menor")
	mayor, _ := m.LeerSimbolo("mayor")
	if menor != 2 || mayor != 7 {
		t.Fatalf("condicionales: menor=0x%X mayor=0x%X, esperados 2 y 7", menor, mayor)
	}
}

func TestDemoArchivoBloque(t *testing.T) {
	m := ejecutarDemo(t, "archivo")
	valor, ok := m.LeerSimbolo("resultado")
	if !ok || valor != 0x33 {
		t.Fatalf("LDM/STM = 0x%X (ok=%v), esperado 0x33", valor, ok)
	}
}

func TestInstantaneaJSON(t *testing.T) {
	m := ejecutarDemo(t, "hud")
	texto, err := m.InstantaneaJSON()
	if err != nil {
		t.Fatalf("serializar: %v", err)
	}
	var snap Instantanea
	if err := json.Unmarshal([]byte(texto), &snap); err != nil {
		t.Fatalf("JSON inválido: %v\n%s", err, texto)
	}
	if snap.PC == "" || len(snap.Registros) != 16 || snap.Desensamblado == "" {
		t.Fatalf("instantánea incompleta: %+v", snap)
	}
	if !strings.Contains(texto, "\"resultado\":\"00000104\"") {
		t.Fatalf("el JSON no contiene el símbolo resultado: %s", texto)
	}
}

func TestReiniciar(t *testing.T) {
	m := ejecutarDemo(t, "hud")
	antes := m.Pasos
	if err := m.Reiniciar(); err != nil {
		t.Fatalf("reiniciar: %v", err)
	}
	if m.Pasos != 0 || m.Registros.R[15] != 0x8000 || m.terminada {
		t.Fatalf("reinicio incompleto: pasos=%d pc=0x%X terminada=%v", m.Pasos, m.Registros.R[15], m.terminada)
	}
	if err := m.Ejecutar(256); err != nil {
		t.Fatalf("re-ejecución: %v", err)
	}
	if m.Pasos != antes {
		t.Fatalf("pasos tras reinicio = %d, esperado %d", m.Pasos, antes)
	}
}
