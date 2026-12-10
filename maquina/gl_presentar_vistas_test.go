package maquina

import (
	"bytes"
	"testing"
)

// TestPresentadorConsumeVistasSinPintar: presentarDatos (vía
// presentarCuadro) entrega la InstantaneaVistas de B al gancho
// pintarVistas2D sin tocar un solo byte del framebuffer presentado.
// En C3 el gancho es un registrador de test: pintar es B4.
func TestPresentadorConsumeVistasSinPintar(t *testing.T) {
	original := pintarVistas2D
	defer func() { pintarVistas2D = original }()
	var recibida JerarquiaVistas
	llamadas := 0
	pintarVistas2D = func(e *EstadoHLE, j JerarquiaVistas) {
		llamadas++
		recibida = j
	}

	e := nuevoEstadoHLE()
	e.Vistas[5] = &VistaUI{Clase: "UILabel", Rect: [4]float32{10, 20, 100, 30}, Texto: "Hola"}
	e.Vistas[7] = &VistaUI{Clase: "UIView", Rect: [4]float32{0, 0, 320, 480}, Padre: 5}
	e.Botones[9] = &BotonUI{X: 40, Y: 50, Ancho: 80, Alto: 30, Accion: "tocar:", TituloTexto: "Jugar"}
	e.Pixeles = 3
	e.Framebuffer[0] = 77
	antes := append([]byte(nil), e.Framebuffer...)

	e.presentarCuadro()

	if llamadas != 1 {
		t.Fatalf("gancho llamado %d veces, esperado 1", llamadas)
	}
	if len(recibida.Vistas) != 3 {
		t.Fatalf("vistas recibidas = %d, esperadas 3: %+v", len(recibida.Vistas), recibida.Vistas)
	}
	// Orden (Nivel, Objeto): raíz(5,9 por objeto) antes que la hija (7).
	if recibida.Vistas[2].Objeto != 7 || recibida.Vistas[2].Nivel != 1 {
		t.Fatalf("orden/nivel inesperado: %+v", recibida.Vistas)
	}
	if recibida.Pantalla != [4]float32{0, 0, 320, 480} {
		t.Fatalf("pantalla = %v, esperado bounds del perfil por defecto", recibida.Pantalla)
	}
	encontrada := false
	for _, v := range recibida.Vistas {
		if v.Objeto == 9 && v.EsBoton && v.Titulo == "Jugar" && v.Accion == "tocar:" {
			encontrada = true
		}
	}
	if !encontrada {
		t.Fatalf("botón no llegó como esperaba: %+v", recibida.Vistas)
	}
	if !bytes.Equal(e.Framebuffer, antes) {
		t.Fatalf("el consumo de vistas no debe tocar el framebuffer (pintar es B4)")
	}
}

// TestPresentadorSinPintorNoConsume fija la vía (a) de la crítica C3:
// con pintarVistas2D a nil no se construye ni se consume la
// instantánea aunque haya jerarquía (retorno false; coste cero). Con
// pintor asignado y jerarquía, consumir devuelve true exactamente una
// vez por llamada.
func TestPresentadorSinPintorNoConsume(t *testing.T) {
	original := pintarVistas2D
	defer func() { pintarVistas2D = original }()

	e := nuevoEstadoHLE()
	e.Vistas[5] = &VistaUI{Clase: "UILabel", Rect: [4]float32{0, 0, 10, 10}, Texto: "X"}

	pintarVistas2D = nil
	if e.consumirInstantaneaVistas() {
		t.Fatalf("sin pintor no debe construir ni consumir la instantánea")
	}

	llamadas := 0
	pintarVistas2D = func(e2 *EstadoHLE, j JerarquiaVistas) { llamadas++ }
	if !e.consumirInstantaneaVistas() {
		t.Fatalf("con pintor y jerarquía debe consumir")
	}
	if llamadas != 1 {
		t.Fatalf("pintarVistas2D llamado %d veces, esperado 1", llamadas)
	}
}

// TestPresentadorSinVistasNoConsume: sin jerarquía modelada el gancho
// ni se llama (guarda barata documentada en gl_presentar_vistas.go).
func TestPresentadorSinVistasNoConsume(t *testing.T) {
	original := pintarVistas2D
	defer func() { pintarVistas2D = original }()
	llamadas := 0
	pintarVistas2D = func(e *EstadoHLE, j JerarquiaVistas) { llamadas++ }

	e := nuevoEstadoHLE()
	e.Pixeles = 1
	e.presentarCuadro()
	if llamadas != 0 {
		t.Fatalf("sin vistas el gancho no debe llamarse: %d", llamadas)
	}
}
