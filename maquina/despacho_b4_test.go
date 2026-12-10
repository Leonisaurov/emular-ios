package maquina

import (
	"math"
	"os"
	"strings"
	"testing"

	"nucleo/loader"
)

// TestSandboxDiagRenameViaPulsacion (B4): el fallo de rename al persistir
// desde la app (pulsación real) emite evento Diag de categoría "sandbox".
func TestSandboxDiagRenameViaPulsacion(t *testing.T) {
	raiz := sandboxTemporal(t)
	const appID = "com.nucleo.contador"
	// El destino de prefs es un directorio: leerlo y renombrar sobre él fallan.
	if err := os.MkdirAll(rutaPrefsDe(raiz, appID), 0o755); err != nil {
		t.Fatalf("crear destino como directorio: %v", err)
	}
	m := cargarContador(t, raiz, appID)
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })
	pulsarContador(t, m)
	bombearContador(t, m, func() bool { return textoContador(m) == "1" })

	encontrado := false
	for _, e := range m.Diag.Eventos() {
		if e.Categoria == "sandbox" && strings.Contains(e.Mensaje, "renombrar") {
			encontrado = true
		}
	}
	if !encontrado {
		t.Fatalf("sin evento Diag sandbox de renombrado; ErrorSandbox=%q", m.HLE.ErrorSandbox)
	}
	if !strings.Contains(m.HLE.ErrorSandbox, "renombrar") {
		t.Fatalf("ErrorSandbox = %q, esperado renombrar", m.HLE.ErrorSandbox)
	}
}

// TestUIScreenDispatchB4 (B4): scale, applicationFrame y bounds se
// despachan vía _objc_msgSend de verdad (no sólo métodos Go directos).
func TestUIScreenDispatchB4(t *testing.T) {
	m := Nueva(0x10000)
	screen := m.HLE.PantallaPrincipal()

	enviarMensajeHLE(t, m, screen, "scale", 0, 0, 0)
	if m.Registros.R[0] != math.Float32bits(1) {
		t.Fatalf("scale vía msgSend = bits 0x%X, esperado 1.0", m.Registros.R[0])
	}

	const dest = 0x9000
	medir := func(selector string) [4]float32 {
		t.Helper()
		for i := 0; i < 4; i++ {
			m.Memoria.Escribir32(dest+uint32(i*4), 0xDEADBEEF)
		}
		// sret: r0=destino, r1=self, r2=_cmd.
		m.Registros.R[0] = dest
		m.Registros.R[1] = screen
		m.Registros.R[2] = m.direccionCadena(selector)
		if err := m.Llamar("_objc_msgSend"); err != nil {
			t.Fatalf("msgSend sret %s: %v", selector, err)
		}
		var rect [4]float32
		for i := range rect {
			rect[i] = math.Float32frombits(m.Memoria.Leer32(dest + uint32(i*4)))
		}
		return rect
	}

	if rect := medir("bounds"); rect != [4]float32{0, 0, 320, 480} {
		t.Fatalf("bounds vía msgSend (defecto) = %v", rect)
	}
	if rect := medir("applicationFrame"); rect != [4]float32{0, 0, 320, 460} {
		t.Fatalf("applicationFrame vía msgSend (defecto) = %v", rect)
	}

	m.HLE.ConfigurarPantalla(768, 1024)
	if rect := medir("bounds"); rect != [4]float32{0, 0, 768, 1024} {
		t.Fatalf("bounds vía msgSend (iPad) = %v", rect)
	}
	if rect := medir("applicationFrame"); rect != [4]float32{0, 0, 768, 1004} {
		t.Fatalf("applicationFrame vía msgSend (iPad) = %v", rect)
	}
}

// fabricaBotonB4 crea una máquina mínima con un botón despachable en
// (0,0,100,100) y aplica la configuración de jerarquía del caso.
func fabricaBotonB4(t *testing.T, configurar func(m *Maquina)) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.UIActiva = true
	m.HLE.Instancias[0x6000] = "DelegadoB4"
	m.HLE.Metodos["DelegadoB4"] = map[string]uint32{"accion:": 0x7000}
	m.HLE.Botones[0x5000] = &BotonUI{X: 0, Y: 0, Ancho: 100, Alto: 100, Target: 0x6000, Accion: "accion:"}
	if configurar != nil {
		configurar(m)
	}
	return m
}

// TestHitTestFronteraB4 (B4): decisión fail-open SÓLO ante lo desconocido
// (sin VistaUI, ancestro no modelado, sin ventana clave conocida) y
// fail-closed ante hechos conocidos (ancestro oculto, otra ventana clave).
func TestHitTestFronteraB4(t *testing.T) {
	casos := []struct {
		nombre     string
		configurar func(m *Maquina)
		despacha   bool
	}{
		{"sin VistaUI del boton", nil, true},
		{"ancestro no modelado", func(m *Maquina) {
			m.HLE.Vistas[0x5000] = &VistaUI{Objeto: 0x5000, Clase: "UIButton", Rect: [4]float32{0, 0, 100, 100}, Padre: 0x9999}
		}, true},
		{"ventana conocida sin clave conocida", func(m *Maquina) {
			m.HLE.Vistas[0x5000] = &VistaUI{Objeto: 0x5000, Clase: "UIButton", Rect: [4]float32{0, 0, 100, 100}, Padre: 0x8000}
			m.HLE.Vistas[0x8000] = &VistaUI{Objeto: 0x8000, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}}
			// HLE.Ventana == 0: nunca se hizo makeKeyAndVisible.
		}, true},
		{"ancestro ventana oculto (conocido)", func(m *Maquina) {
			m.HLE.Vistas[0x5000] = &VistaUI{Objeto: 0x5000, Clase: "UIButton", Rect: [4]float32{0, 0, 100, 100}, Padre: 0x8000}
			m.HLE.Vistas[0x8000] = &VistaUI{Objeto: 0x8000, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}, Oculto: true}
			m.HLE.Ventana, m.HLE.VentanaVisible = 0x8000, true
		}, false},
		{"otra ventana clave conocida", func(m *Maquina) {
			m.HLE.Vistas[0x5000] = &VistaUI{Objeto: 0x5000, Clase: "UIButton", Rect: [4]float32{0, 0, 100, 100}, Padre: 0x8000}
			m.HLE.Vistas[0x8000] = &VistaUI{Objeto: 0x8000, Clase: "UIWindow", Rect: [4]float32{0, 0, 320, 480}}
			m.HLE.Ventana, m.HLE.VentanaVisible = 0x8001, true
		}, false},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			m := fabricaBotonB4(t, tc.configurar)
			got := m.despacharBotonUIKit(50, 50, "test-b4")
			if got != tc.despacha {
				t.Fatalf("despachar = %v, esperado %v", got, tc.despacha)
			}
			if tc.despacha && m.Registros.R[15] != 0x7000 {
				t.Fatalf("PC tras despachar = 0x%X, esperado IMP 0x7000", m.Registros.R[15])
			}
		})
	}
}
