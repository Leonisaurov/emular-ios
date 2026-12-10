package maquina

import (
	"bytes"
	"testing"
	"time"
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
	pintarVistas2D = func(e *EstadoHLE, datos []byte, j JerarquiaVistas) {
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
		t.Fatalf("el consumo con registrador no debe tocar el framebuffer (el registrador no pinta)")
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
	if e.consumirInstantaneaVistas(e.Framebuffer) {
		t.Fatalf("sin pintor no debe construir ni consumir la instantánea")
	}

	llamadas := 0
	pintarVistas2D = func(e2 *EstadoHLE, datos []byte, j JerarquiaVistas) { llamadas++ }
	if !e.consumirInstantaneaVistas(e.Framebuffer) {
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
	pintarVistas2D = func(e *EstadoHLE, datos []byte, j JerarquiaVistas) { llamadas++ }

	e := nuevoEstadoHLE()
	e.Pixeles = 1
	e.presentarCuadro()
	if llamadas != 0 {
		t.Fatalf("sin vistas el gancho no debe llamarse: %d", llamadas)
	}
}

// TestPresentarPintaFondosVistas (C4): con el pintor por defecto de B
// activo (init), presentar pinta los fondos de la jerarquía sobre el
// cuadro: padre, hijo encima, y fuera de los rects el juego intacto.
func TestPresentarPintaFondosVistas(t *testing.T) {
	e := nuevoEstadoHLE()
	e.ColorLimpio = [4]uint8{10, 20, 30, 255}
	e.glClear(0x4000)
	e.Vistas[5] = &VistaUI{Clase: "UIView", Rect: [4]float32{10, 10, 40, 20}}
	e.Vistas[7] = &VistaUI{Clase: "UILabel", Rect: [4]float32{20, 15, 10, 10}, Padre: 5}
	e.Pixeles = 1
	e.presentarCuadro()
	pixel := func(x, y int) [4]uint8 {
		i := (y*e.Ancho + x) * 4
		return [4]uint8{e.Framebuffer[i], e.Framebuffer[i+1], e.Framebuffer[i+2], e.Framebuffer[i+3]}
	}
	if got, want := pixel(15, 12), ColorVista2D("UIView", 5); got != want {
		t.Fatalf("fondo padre en (15,12) = %v, esperado %v", got, want)
	}
	if got, want := pixel(25, 17), ColorVista2D("UILabel", 7); got != want {
		t.Fatalf("fondo hijo en (25,17) = %v, esperado %v", got, want)
	}
	if got := pixel(200, 200); got != e.ColorLimpio {
		t.Fatalf("fuera de los rects debe quedar el juego: %v frente a %v", got, e.ColorLimpio)
	}
}

// TestPresentarSinJerarquiaNoOpEstricto (C4, ruta IPA): pintor activo
// por defecto pero jerarquía vacía ⇒ framebuffer y copia presentada
// byte a byte idénticos a antes de presentar.
func TestPresentarSinJerarquiaNoOpEstricto(t *testing.T) {
	e := nuevoEstadoHLE()
	for i := range e.Framebuffer {
		e.Framebuffer[i] = byte(i * 7 % 251)
	}
	antes := append([]byte(nil), e.Framebuffer...)
	e.Pixeles = 1
	e.presentarCuadro()
	if !bytes.Equal(e.Framebuffer, antes) {
		t.Fatalf("sin jerarquía el framebuffer no debe cambiar")
	}
	if !bytes.Equal(e.UltimoFramebuffer, antes) {
		t.Fatalf("sin jerarquía lo presentado debe ser el juego intacto")
	}
}

// TestCosteInstantaneaVistasVaciaLog: coste por operación de construir
// la instantánea vacía y de la ruta del presentador sin jerarquía
// (guarda saltada). Solo log: los ns/op se citan en el handoff C4, no
// se asientan como aserción temporal.
func TestCosteInstantaneaVistasVaciaLog(t *testing.T) {
	e := nuevoEstadoHLE()
	const n = 20000
	inicio := time.Now()
	for i := 0; i < n; i++ {
		_ = e.InstantaneaVistas()
	}
	t.Logf("InstantaneaVistas vacia: %d ns/op (%d ops)", time.Since(inicio).Nanoseconds()/n, n)
	consumidas := 0
	inicio = time.Now()
	for i := 0; i < n; i++ {
		if e.consumirInstantaneaVistas(e.Framebuffer) {
			consumidas++
		}
	}
	if consumidas != 0 {
		t.Fatalf("sin jerarquía consumir siempre debe ser false: %d", consumidas)
	}
	t.Logf("consumirInstantaneaVistas sin jerarquia (pintor activo): %d ns/op (%d ops)", time.Since(inicio).Nanoseconds()/n, n)
}
