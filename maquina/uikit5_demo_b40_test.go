package maquina

import (
	"testing"
)

// TestDemoUIKit5B40 ejecuta la quinta escena web (web/demos/uikit5.json)
// por la misma vía de carga que la web y asevera con volcado literal:
// el campo con texto íntegro y secure activado por la demo, el
// textview multilínea de dos líneas y el switch encendido; y en
// píxeles: el campo enmascara (difiere del texto claro y el modelo no
// muta), la segunda línea del textview se ve y el thumb va a la
// derecha (on).
func TestDemoUIKit5B40(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit5")); err != nil {
		t.Fatalf("cargar uikit5: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit5: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}

	var campo, textView, interruptor *VistaUI
	for _, v := range m.HLE.Vistas {
		switch v.Clase {
		case "UITextField":
			campo = v
		case "UITextView":
			textView = v
		case "UISwitch":
			interruptor = v
		}
	}
	if campo == nil || campo.Texto != "Secreto" || !campo.Secure {
		t.Fatalf("campo = %+v, esperado texto «Secreto» con secure=true", campo)
	}
	if textView == nil || textView.Texto != "Primera linea\nSegunda linea" || textView.NumeroLineas != -1 {
		t.Fatalf("textview = %+v, esperado dos líneas verbatim multilínea", textView)
	}
	if interruptor == nil || !interruptor.SwitchOn {
		t.Fatalf("switch = %+v, esperado encendido por setOn:", interruptor)
	}
	t.Logf("uikit5-modelo: campo=%q secure=%v textview=%q switchOn=%v",
		campo.Texto, campo.Secure, textView.Texto, interruptor.SwitchOn)

	// Píxeles con secure activo: hay tinta (los •) en el campo.
	sSecure := m.HLE.RenderizarVistas()
	tintaCampo := tintaEnAlertaB36(sSecure, 20, 20, 300, 56)
	// `text` sigue devolviendo el texto real tras enmascarar (el
	// enmascarado es solo de pintado, el modelo no muta).
	enviarMensajeHLE(t, m, campo.Objeto, "text", 0, 0, 0)
	if got := m.TextoHLE(m.Registros.R[0]); got != "Secreto" {
		t.Fatalf("text tras secure = %q, esperado «Secreto» íntegro", got)
	}
	enviarMensajeHLE(t, m, campo.Objeto, "secureTextEntry", 0, 0, 0)
	if m.Registros.R[0] != 1 {
		t.Fatalf("secureTextEntry = %d, esperado 1", m.Registros.R[0])
	}

	// Al apagar secure, el render difiere (vuelve el texto claro) y
	// el modelo sigue siendo el mismo texto.
	enviarMensajeHLE(t, m, campo.Objeto, "setSecureTextEntry:", 0, 0, 0)
	sPlain := m.HLE.RenderizarVistas()
	if igualesEnRectB31(sSecure, sPlain, 20, 20, 300, 56) {
		t.Fatal("con secure pinta igual que el texto claro (sin enmascarar)")
	}
	if tintaCampo == 0 {
		t.Fatal("con secure no hay tinta de puntos en el campo")
	}
	t.Logf("uikit5-secure: enmascara sin mutar (tinta=%d difiere del claro)", tintaCampo)

	// TextView: ambas bandas con tinta.
	banda1 := tintaEnAlertaB36(sSecure, 20, 80, 300, 120)
	banda2 := tintaEnAlertaB36(sSecure, 20, 120, 300, 160)
	t.Logf("uikit5-textview: banda1=%d banda2=%d", banda1, banda2)
	if banda1 == 0 || banda2 == 0 {
		t.Fatalf("alguna línea del textview no pinta: %d/%d", banda1, banda2)
	}

	// Switch encendido: thumb a la derecha en blanco, pista a la izq.
	colorPista := ColorVista2D("UISwitch", interruptor.Objeto)
	t.Logf("uikit5-switch: thumb(115,230)=%s pista(25,230)=%s", hex102(sSecure.Pixel(115, 230)), hex102(sSecure.Pixel(25, 230)))
	if got := sSecure.Pixel(115, 230); got != ColorTexto2D {
		t.Fatalf("thumb on (115,230) = %v, esperado blanco", got)
	}
	if got := sSecure.Pixel(25, 230); got != colorPista {
		t.Fatalf("pista tras off (25,230) = %v, esperado fondo de pista", got)
	}
}
