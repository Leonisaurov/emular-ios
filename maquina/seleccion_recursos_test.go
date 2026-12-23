package maquina

// Regresión de la selección de recursos: el orden de iteración de un mapa de
// Go es aleatorio y ninguna decisión del emulador puede depender de él. Era la
// causa de dos atractores de ejecución (la textura 128×128 del pad salía de
// touch.tga o de touch1.tga según el proceso, porque touch1 y touch2 son
// idénticas y las tres miden 128×128).

import (
	"testing"
)

// tgaFalso arma un TGA sin compresión de ancho×alto con todos los píxeles a
// relleno: sirve para distinguir qué recurso eligió la búsqueda.
func tgaFalso(ancho, alto uint16, relleno byte) []byte {
	cabecera := make([]byte, 18)
	cabecera[0] = 0 // longitud del ID
	cabecera[2] = 2 // tipo: RGB sin compresión
	cabecera[12], cabecera[13] = byte(ancho), byte(ancho>>8)
	cabecera[14], cabecera[15] = byte(alto), byte(alto>>8)
	cabecera[16] = 32 // bits por píxel
	pixeles := make([]byte, int(ancho)*int(alto)*4)
	for i := range pixeles {
		pixeles[i] = relleno
	}
	return append(cabecera, pixeles...)
}

func TestSeleccionTgaDelBundleDeterminista(t *testing.T) {
	m := Nueva(0x10000)
	m.Recursos["Payload/app/touch2.tga"] = tgaFalso(128, 128, 0x22)
	m.Recursos["Payload/app/touch.tga"] = tgaFalso(128, 128, 0x11)
	m.Recursos["Payload/app/menu.tga"] = tgaFalso(64, 64, 0x33)
	// 50 repeticiones: con la iteración aleatoria del mapa, acertar siempre el
	// primero en orden sería improbable (el fallo sería intermitente).
	for i := 0; i < 50; i++ {
		ruta, pixeles, ok := m.tgaDelBundle(128, 128, 128*128*4)
		if !ok || ruta != "Payload/app/touch.tga" || pixeles[0] != 0x11 {
			t.Fatalf("intento %d: ruta=%q ok=%v primerPixel=0x%X; esperado Payload/app/touch.tga con 0x11",
				i, ruta, ok, pixeles[0])
		}
	}
	// Sin dimensiones coincidentes no hay elección.
	if _, _, ok := m.tgaDelBundle(32, 32, 32*32*4); ok {
		t.Fatal("eligió un TGA que no tiene las dimensiones pedidas")
	}
	// Si el recurso es más corto que los píxeles pedidos, no vale.
	if _, _, ok := m.tgaDelBundle(128, 128, 128*128*4+1); ok {
		t.Fatal("eligió un TGA demasiado corto para los píxeles pedidos")
	}
}

func TestRecursoParaDeterminista(t *testing.T) {
	m := Nueva(0x10000)
	m.Recursos["uno/texturas/foo.png"] = []byte("uno")
	m.Recursos["dos/texturas/foo.png"] = []byte("dos")
	for i := 0; i < 50; i++ {
		ruta, datos, ok := m.recursoPara("foo.png")
		if !ok || ruta != "dos/texturas/foo.png" || string(datos) != "dos" {
			t.Fatalf("intento %d: ruta=%q datos=%q ok=%v; esperado dos/texturas/foo.png",
				i, ruta, datos, ok)
		}
	}
	// Fidelidad: una ruta pedida con directorio manda sobre el homónimo de
	// otro directorio, aunque el otro sea lexicográficamente anterior.
	if ruta, datos, ok := m.recursoPara("uno/texturas/foo.png"); !ok || ruta != "uno/texturas/foo.png" || string(datos) != "uno" {
		t.Fatalf("recursoPara(uno/texturas/foo.png) = %q %q, esperado uno/texturas/foo.png", ruta, datos)
	}
}
