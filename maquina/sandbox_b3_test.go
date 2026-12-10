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

// TestSandboxDobleCorrupcionMismaRaiz (B4): dos corrupciones seguidas en
// la MISMA raíz/app respaldan en .corrupto y .corrupto-1, con el primero
// intacto.
func TestSandboxDobleCorrupcionMismaRaiz(t *testing.T) {
	raiz := sandboxTemporal(t)
	const appID = "com.nucleo.contador"
	ruta := escribirPrefsCrudas(t, raiz, appID, "basura-uno")

	m1 := cargarContador(t, raiz, appID)
	bombearContador(t, m1, func() bool { return textoContador(m1) == "0" })
	if raw, err := os.ReadFile(ruta + ".corrupto"); err != nil || string(raw) != "basura-uno" {
		t.Fatalf("primer respaldo = %q err=%v", raw, err)
	}

	escribirPrefsCrudas(t, raiz, appID, "basura-dos")
	m2 := cargarContador(t, raiz, appID)
	bombearContador(t, m2, func() bool { return textoContador(m2) == "0" })
	if raw, err := os.ReadFile(ruta + ".corrupto"); err != nil || string(raw) != "basura-uno" {
		t.Fatalf("el primer respaldo fue tocado: %q err=%v", raw, err)
	}
	if raw, err := os.ReadFile(ruta + ".corrupto-1"); err != nil || string(raw) != "basura-dos" {
		t.Fatalf("segundo respaldo = %q err=%v, esperado basura-dos", raw, err)
	}
}

// TestSandboxRespaldoAgotadoNoSobrescribe (B4): si no hay hueco de
// respaldo (100 candidatos ocupados), el corrupto original NO se
// sobrescribe al persistir; la sesión sigue en memoria con error visible.
func TestSandboxRespaldoAgotadoNoSobrescribe(t *testing.T) {
	raiz := sandboxTemporal(t)
	const appID = "com.nucleo.contador"
	ruta := escribirPrefsCrudas(t, raiz, appID, "basura-original")
	for i := 0; i < 100; i++ {
		candidato := ruta + ".corrupto"
		if i > 0 {
			candidato += "-" + itoa(i)
		}
		if err := os.WriteFile(candidato, []byte("ocupado"), 0o644); err != nil {
			t.Fatalf("ocupar respaldo %d: %v", i, err)
		}
	}

	m := cargarContador(t, raiz, appID)
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })
	if !strings.Contains(m.HLE.ErrorSandbox, "hueco") && !strings.Contains(m.HLE.ErrorSandbox, "respaldar") {
		t.Fatalf("ErrorSandbox sin fallo de respaldo = %q", m.HLE.ErrorSandbox)
	}
	pulsarContador(t, m)
	bombearContador(t, m, func() bool { return textoContador(m) == "1" })
	if raw, err := os.ReadFile(ruta); err != nil || string(raw) != "basura-original" {
		t.Fatalf("el corrupto fue sobrescrito pese a no tener respaldo: %q err=%v", raw, err)
	}
	if m.HLE.Defaults["contador"] != 1 {
		t.Fatalf("la sesión no conservó el valor en memoria: %d", m.HLE.Defaults["contador"])
	}
}

// TestSandboxRespaldoColisionNoPisa (B4, vía a: os.Link atómico): si otro
// escritor crea el candidato entre la reclamación y el enlace, el Link
// falla con EEXIST y el respaldo ajeno NO se pisa: se usa el hueco siguiente.
func TestSandboxRespaldoColisionNoPisa(t *testing.T) {
	raiz := sandboxTemporal(t)
	ruta := filepath.Join(raiz, "app.json")
	if err := os.WriteFile(ruta, []byte("basura-original"), 0o644); err != nil {
		t.Fatalf("crear corrupto: %v", err)
	}
	// Enlazador que simula la colisión: crea el primer candidato con
	// contenido ajeno justo antes de enlazar de verdad.
	golpeado := false
	enlazar := func(origen, destino string) error {
		if !golpeado {
			golpeado = true
			if err := os.WriteFile(destino, []byte("del otro escritor"), 0o644); err != nil {
				return err
			}
		}
		return os.Link(origen, destino)
	}
	e := &EstadoHLE{}
	got := e.resguardarCorruptoCon(ruta, enlazar)
	if got != ruta+".corrupto-1" {
		t.Fatalf("respaldo con colisión = %q, esperado %q", got, ruta+".corrupto-1")
	}
	if raw, _ := os.ReadFile(ruta + ".corrupto"); string(raw) != "del otro escritor" {
		t.Fatalf("el candidato ajeno fue pisado: %q", raw)
	}
	if raw, _ := os.ReadFile(got); string(raw) != "basura-original" {
		t.Fatalf("el corrupto no quedó en el hueco siguiente: %q", raw)
	}
	if _, err := os.Stat(ruta); !os.IsNotExist(err) {
		t.Fatalf("el corrupto debió retirarse de la ruta original (err=%v)", err)
	}
	if e.ErrorSandbox != "" {
		t.Fatalf("la colisión resuelta no es error: %q", e.ErrorSandbox)
	}
}

// TestSandboxReintentaRespaldoAlLiberarHueco (B4, vía a): sin huecos al
// cargar, la sesión es sólo memoria; al liberar un candidato a mitad de
// sesión, la siguiente escritura respalda el corrupto y ya persiste.
func TestSandboxReintentaRespaldoAlLiberarHueco(t *testing.T) {
	raiz := sandboxTemporal(t)
	const appID = "com.nucleo.contador"
	ruta := escribirPrefsCrudas(t, raiz, appID, "basura-original")
	for i := 0; i < 100; i++ {
		candidato := ruta + ".corrupto"
		if i > 0 {
			candidato += "-" + itoa(i)
		}
		if err := os.WriteFile(candidato, []byte("ocupado"), 0o644); err != nil {
			t.Fatalf("ocupar respaldo %d: %v", i, err)
		}
	}
	m := cargarContador(t, raiz, appID)
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })
	if m.HLE.defaultsEnDisco != nil {
		t.Fatal("sin hueco, el disco debió quedar inhibido (nil)")
	}

	// El host libera un hueco a mitad de sesión y la app vuelve a escribir.
	if err := os.Remove(ruta + ".corrupto-37"); err != nil {
		t.Fatalf("liberar hueco: %v", err)
	}
	pulsarContador(t, m)
	bombearContador(t, m, func() bool { return textoContador(m) == "1" })

	if raw, err := os.ReadFile(ruta + ".corrupto-37"); err != nil || string(raw) != "basura-original" {
		t.Fatalf("hueco liberado tras reintento = %q err=%v, esperado el corrupto original", raw, err)
	}
	raw, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("prefs persistidas tras reintentar: %v", err)
	}
	var archivo struct {
		Formato int               `json:"formato"`
		Valores map[string]uint32 `json:"valores"`
	}
	if err := json.Unmarshal(raw, &archivo); err != nil || archivo.Valores["contador"] != 1 {
		t.Fatalf("prefs tras reintento = %s (%+v, err=%v)", raw, archivo, err)
	}
	if raw, _ := os.ReadFile(ruta + ".corrupto"); string(raw) != "ocupado" {
		t.Fatalf("un respaldo ajeno fue pisado: %q", raw)
	}
}

// TestSandboxDetalleRemoveTrasRespaldo (condición 2ª ronda B4): si el
// Remove posterior a un Link bueno falla DURANTE la carga, el detalle
// queda anexado en ErrorSandbox (con respaldo) y llega al Diag, sin
// perder ni la copia ni el mensaje de corrupto. El enlazador inyectado
// simula el fallo: tras enlazar de verdad, sustituye la ruta por un
// directorio no vacío para que el Remove real falle.
func TestSandboxDetalleRemoveTrasRespaldo(t *testing.T) {
	raiz := sandboxTemporal(t)
	const appID = "com.nucleo.contador"
	ruta := escribirPrefsCrudas(t, raiz, appID, "basura-original")

	m := cargarContador(t, raiz, appID)
	m.HLE.enlazarRespaldo = func(origen, destino string) error {
		if err := os.Link(origen, destino); err != nil {
			return err
		}
		if err := os.Remove(origen); err != nil {
			return err
		}
		if err := os.Mkdir(origen, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(origen, "hijo"), []byte("x"), 0o644)
	}
	bombearContador(t, m, func() bool { return textoContador(m) == "0" })

	if raw, err := os.ReadFile(ruta + ".corrupto"); err != nil || string(raw) != "basura-original" {
		t.Fatalf("respaldo tras Link bueno = %q err=%v", raw, err)
	}
	if !strings.Contains(m.HLE.ErrorSandbox, "copia en "+ruta+".corrupto") ||
		!strings.Contains(m.HLE.ErrorSandbox, "retirar corrupto tras respaldar") {
		t.Fatalf("ErrorSandbox perdió el detalle del Remove: %q", m.HLE.ErrorSandbox)
	}
	encontrado := false
	for _, e := range m.Diag.Eventos() {
		if e.Categoria == "sandbox" && strings.Contains(e.Mensaje, "retirar corrupto tras respaldar") {
			encontrado = true
		}
	}
	if !encontrado {
		t.Fatalf("el Diag sandbox no recibió el detalle del Remove; ErrorSandbox=%q", m.HLE.ErrorSandbox)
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
