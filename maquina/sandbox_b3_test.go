package maquina

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rutaPrefsDe(raiz, appID string) string {
	return filepath.Join(raiz, appID, "Library", "Preferences", appID+".json")
}

func escribirPrefsCrudas(t *testing.T, raiz, appID, contenido string) string {
	t.Helper()
	ruta := rutaPrefsDe(raiz, appID)
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		t.Fatalf("crear dir prefs: %v", err)
	}
	if err := os.WriteFile(ruta, []byte(contenido), 0o644); err != nil {
		t.Fatalf("escribir prefs crudas: %v", err)
	}
	return ruta
}

// TestSandboxCorruptoSeRespalda: un JSON inválido NO se da por cargado
// como mapa vacío bueno: el original queda en .corrupto intacto, el
// error es visible y la siguiente escritura crea un fichero válido.
func TestSandboxCorruptoSeRespalda(t *testing.T) {
	raiz := sandboxTemporal(t)
	const appID = "com.nucleo.contador"
	basura := "{esto no es json"
	ruta := escribirPrefsCrudas(t, raiz, appID, basura)

	m := cargarContador(t, raiz, appID)
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })

	if m.HLE.ErrorSandbox == "" || !strings.Contains(m.HLE.ErrorSandbox, "corruptas") {
		t.Fatalf("ErrorSandbox tras corrupto = %q", m.HLE.ErrorSandbox)
	}
	raw, err := os.ReadFile(ruta + ".corrupto")
	if err != nil {
		t.Fatalf("respaldo .corrupto ausente: %v", err)
	}
	if string(raw) != basura {
		t.Fatalf("respaldo = %q, esperado el contenido original %q", raw, basura)
	}
	if _, err := os.Stat(ruta); !os.IsNotExist(err) {
		t.Fatalf("el corrupto no debió quedarse en la ruta buena (stat err=%v)", err)
	}

	// Pulsar crea un fichero nuevo válido sin tocar el respaldo.
	pulsarContador(t, m)
	bombearContador(t, m, func() bool { return textoContador(m) == "1" })
	raw, err = os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("prefs nuevas tras corrupto: %v", err)
	}
	var archivo struct {
		Formato int               `json:"formato"`
		Valores map[string]uint32 `json:"valores"`
	}
	if err := json.Unmarshal(raw, &archivo); err != nil || archivo.Valores["contador"] != 1 {
		t.Fatalf("prefs nuevas = %s (%+v, err=%v)", raw, archivo, err)
	}
	raw, err = os.ReadFile(ruta + ".corrupto")
	if err != nil || string(raw) != basura {
		t.Fatalf("el respaldo cambió al persistir: %q err=%v", raw, err)
	}

	// Formato distinto de 1 también es corrupto (no se lee su valor 5).
	raiz2 := sandboxTemporal(t)
	escribirPrefsCrudas(t, raiz2, appID, `{"formato":99,"valores":{"contador":5}}`)
	m2 := cargarContador(t, raiz2, appID)
	bombearContador(t, m2, func() bool { return textoContador(m2) == "0" })
	if m2.HLE.Defaults["contador"] != 0 {
		t.Fatalf("formato 99 se leyó como valor: %d", m2.HLE.Defaults["contador"])
	}
	if _, err := os.Stat(rutaPrefsDe(raiz2, appID) + ".corrupto"); err != nil {
		t.Fatalf("formato 99 sin respaldo: %v", err)
	}
}

// TestSandboxErrorDeRenameQuedaRegistrado: si el rename final falla, el
// error no se traga: queda en ErrorSandbox y el valor sigue en memoria.
func TestSandboxErrorDeRenameQuedaRegistrado(t *testing.T) {
	raiz := sandboxTemporal(t)
	const appID = "com.nucleo.contador"
	// La ruta de destino es un directorio: leerla falla y renombrar el
	// temporal sobre ella también debe fallar (y registrarse).
	ruta := rutaPrefsDe(raiz, appID)
	if err := os.MkdirAll(ruta, 0o755); err != nil {
		t.Fatalf("crear destino como directorio: %v", err)
	}

	m := cargarContador(t, raiz, appID)
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })

	m.HLE.Defaults["contador"] = 7 // como hace el caso setInteger:forKey:
	m.HLE.guardarDefaultsSandbox("contador", 7)
	if m.HLE.Defaults["contador"] != 7 {
		t.Fatalf("el valor en memoria se perdió: %d", m.HLE.Defaults["contador"])
	}
	if !strings.Contains(m.HLE.ErrorSandbox, "renombrar") {
		t.Fatalf("ErrorSandbox = %q, esperado fallo de renombrado registrado", m.HLE.ErrorSandbox)
	}
}
