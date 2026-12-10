package maquina

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// sandboxTemporal crea una raíz de sandbox bajo ~/Develop/.tmp (fuera de
// git, como exige el layout de B2) y la borra al cerrar el test.
func sandboxTemporal(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home: %v", err)
	}
	base := filepath.Join(home, "Develop", ".tmp")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("crear base temporal: %v", err)
	}
	dir, err := os.MkdirTemp(base, "contador-b2-*")
	if err != nil {
		t.Fatalf("crear sandbox temporal: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func cargarContador(t *testing.T, raiz, appID string) *Maquina {
	t.Helper()
	datos, err := os.ReadFile(filepath.Join("..", "testdata", "bin", "contador_uikit.bin"))
	if err != nil {
		t.Fatalf("leer fixture Contador: %v", err)
	}
	m := Nueva(0x10000)
	if err := m.Cargar(datos); err != nil {
		t.Fatalf("cargar Contador: %v", err)
	}
	m.ConfigurarSandbox(raiz, appID)
	return m
}

func etiquetaContador(m *Maquina) *VistaUI {
	for _, v := range m.HLE.Vistas {
		if v.Clase == "UILabel" {
			return v
		}
	}
	return nil
}

// bombearContador ejecuta tandas acotadas hasta que cond se cumpla.
func bombearContador(t *testing.T, m *Maquina, cond func() bool) {
	t.Helper()
	for i := 0; i < 60 && !cond(); i++ {
		if err := m.Ejecutar(4000); err != nil {
			t.Fatalf("bombear Contador: %v", err)
		}
	}
	if !cond() {
		t.Fatalf("condición no alcanzada bombeando (etiqueta=%+v)", etiquetaContador(m))
	}
}

func pulsarContador(t *testing.T, m *Maquina) {
	t.Helper()
	if err := m.EnviarToque(160, 122); err != nil {
		t.Fatalf("pulsar botón del Contador: %v", err)
	}
}

func textoContador(m *Maquina) string {
	if e := etiquetaContador(m); e != nil {
		return e.Texto
	}
	return ""
}

// TestContadorPersisteEntreReinicios: incrementa, recrea la máquina con la
// misma raíz+AppID y el valor persiste con layout nuevo; otra app u otra
// raíz no lo ven (aislamiento del sandbox).
func TestContadorPersisteEntreReinicios(t *testing.T) {
	raiz := sandboxTemporal(t)
	const appID = "com.nucleo.contador"

	m1 := cargarContador(t, raiz, appID)
	bombearContador(t, m1, func() bool { return textoContador(m1) == "0" })
	pulsarContador(t, m1)
	bombearContador(t, m1, func() bool { return textoContador(m1) == "1" })
	pulsarContador(t, m1)
	bombearContador(t, m1, func() bool { return textoContador(m1) == "2" })
	if got := m1.HLE.Defaults["contador"]; got != 2 {
		t.Fatalf("Defaults en memoria = %d, esperado 2", got)
	}

	// Layout exacto en disco y contenido.
	ruta := filepath.Join(raiz, appID, "Library", "Preferences", appID+".json")
	if got := m1.HLE.RutaPrefsSandbox(); got != ruta {
		t.Fatalf("RutaPrefsSandbox = %q, esperada %q", got, ruta)
	}
	raw, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("leer prefs persistidas: %v", err)
	}
	var archivo struct {
		Formato int               `json:"formato"`
		Valores map[string]uint32 `json:"valores"`
	}
	if err := json.Unmarshal(raw, &archivo); err != nil {
		t.Fatalf("prefs no son JSON válido: %v (%s)", err, raw)
	}
	if archivo.Formato != 1 || archivo.Valores["contador"] != 2 {
		t.Fatalf("prefs en disco = %+v, esperado formato 1 y contador=2", archivo)
	}
	if _, sembrada := archivo.Valores["difficulty"]; sembrada {
		t.Fatalf("las claves sembradas del HLE no deben persistirse: %+v", archivo.Valores)
	}

	// Reinicio completo: máquina nueva, mismo sandbox -> "2" sin pulsar.
	m2 := cargarContador(t, raiz, appID)
	bombearContador(t, m2, func() bool { return textoContador(m2) == "2" })
	pulsarContador(t, m2)
	bombearContador(t, m2, func() bool { return textoContador(m2) == "3" })

	// Otra app en la misma raíz no ve el valor.
	mOtra := cargarContador(t, raiz, "com.nucleo.otra")
	bombearContador(t, mOtra, func() bool { return textoContador(mOtra) == "0" })

	// La misma app en otra raíz tampoco.
	raiz2 := sandboxTemporal(t)
	mAislada := cargarContador(t, raiz2, appID)
	bombearContador(t, mAislada, func() bool { return textoContador(mAislada) == "0" })
}

// enviarMensajeHLE manda un selector UIKit al receptor dado ejecutando el
// handler HLE real de _objc_msgSend (como haría código de la app).
func enviarMensajeHLE(t *testing.T, m *Maquina, receptor uint32, selector string, r2, r3, sp uint32) {
	t.Helper()
	m.Registros.R[0] = receptor
	m.Registros.R[1] = m.direccionCadena(selector)
	m.Registros.R[2] = r2
	m.Registros.R[3] = r3
	if sp != 0 {
		m.Registros.R[13] = sp
	}
	if err := m.Llamar("_objc_msgSend"); err != nil {
		t.Fatalf("msgSend %s: %v", selector, err)
	}
}

// TestHitTestJerarquiaB2: un botón bajo un ancestro oculto o fuera de la
// ventana visible no recibe el toque aunque el punto caiga en su rect;
// al restaurar la jerarquía, el mismo punto vuelve a incrementar.
func TestHitTestJerarquiaB2(t *testing.T) {
	raiz := sandboxTemporal(t)
	const appID = "com.nucleo.contador"
	m := cargarContador(t, raiz, appID)
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })

	var botonObj uint32
	for obj := range m.HLE.Botones {
		botonObj = obj
	}
	if botonObj == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("botón/ventana no listos: botón=0x%X ventanaVisible=%v", botonObj, m.HLE.VentanaVisible)
	}
	ventana := m.HLE.Vistas[m.HLE.Ventana]
	if ventana == nil || ventana.Clase != "UIWindow" {
		t.Fatalf("ventana = %+v", ventana)
	}
	bombeoNegativo := func(esperado string) {
		for i := 0; i < 8; i++ {
			if err := m.Ejecutar(4000); err != nil {
				t.Fatalf("bombeo negativo: %v", err)
			}
		}
		if got := textoContador(m); got != esperado {
			t.Fatalf("el toque bloqueado cambió el texto a %q (esperado %q)", got, esperado)
		}
	}

	// 1) Ventana oculta (setHidden: sobre la raíz) bloquea.
	enviarMensajeHLE(t, m, m.HLE.Ventana, "setHidden:", 1, 0, 0)
	if !m.HLE.Vistas[m.HLE.Ventana].Oculto {
		t.Fatal("setHidden: no marcó la ventana como oculta")
	}
	pulsarContador(t, m)
	bombeoNegativo("0")
	enviarMensajeHLE(t, m, m.HLE.Ventana, "setHidden:", 0, 0, 0)
	pulsarContador(t, m)
	bombearContador(t, m, func() bool { return textoContador(m) == "1" })

	// 2) Padre intermedio oculto bloquea: se reparenta el botón a la
	// vista ContadorView y se oculta esa vista.
	enviarMensajeHLE(t, m, m.HLE.VistaObjeto, "addSubview:", botonObj, 0, 0)
	if got := m.HLE.Vistas[botonObj].Padre; got != m.HLE.VistaObjeto {
		t.Fatalf("reparentado: padre=0x%X, esperado vista 0x%X", got, m.HLE.VistaObjeto)
	}
	enviarMensajeHLE(t, m, m.HLE.VistaObjeto, "setHidden:", 1, 0, 0)
	pulsarContador(t, m)
	bombeoNegativo("1")
	enviarMensajeHLE(t, m, m.HLE.VistaObjeto, "setHidden:", 0, 0, 0)
	pulsarContador(t, m)
	bombearContador(t, m, func() bool { return textoContador(m) == "2" })

	// 3) Punto dentro del botón pero fuera de la ventana visible
	// (ventana encogida a 10x10 con setFrame:) no llega.
	const scratch = 0x9500
	m.Memoria.Escribir32(scratch, math.Float32bits(10))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(10))
	enviarMensajeHLE(t, m, m.HLE.Ventana, "setFrame:", 0, 0, scratch)
	if rect := m.HLE.Vistas[m.HLE.Ventana].Rect; rect != [4]float32{0, 0, 10, 10} {
		t.Fatalf("rect ventana encogida = %v", rect)
	}
	pulsarContador(t, m)
	bombeoNegativo("2")
	m.Memoria.Escribir32(scratch, math.Float32bits(320))
	m.Memoria.Escribir32(scratch+4, math.Float32bits(480))
	enviarMensajeHLE(t, m, m.HLE.Ventana, "setFrame:", 0, 0, scratch)
	pulsarContador(t, m)
	bombearContador(t, m, func() bool { return textoContador(m) == "3" })
}
