package maquina

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Sandbox virtual por app para NSUserDefaults (B2).
//
// Layout bajo la raíz que configura el HOST (campo SandboxRaiz o variable
// IOS_SANDBOX_DIR; en esta VM se sugiere ~/Develop/.tmp/emulador-sandbox,
// fuera del repo y de git):
//
//	<raiz>/<AppID>/Library/Preferences/<AppID>.json
//
// El fichero es JSON {formato:1, valores:{clave:entero}} y se escribe de
// forma atómica (temporal en el mismo directorio + rename) en cada
// `setInteger:forKey:`. Sólo se persisten las claves cargadas del fichero
// y las escritas por la app en la sesión; los valores sembrados por el
// HLE (dificultad, etc.) no se vuelcan.
//
// Aislamiento: la app no elige ninguna ruta. La raíz la pone el host; el
// AppID lo pone el host desde el manifiesto del bundle (o, si no lo pone,
// se deriva del delegate ya iniciado) y se sanea antes de construir la
// ruta (sin separadores, sin ".."). Las claves de NSUserDefaults son
// entradas de un mapa, nunca componentes de ruta. Sin raíz configurada
// (build web js/wasm, donde os.* no persiste) el comportamiento es el de
// siempre: memoria volátil por máquina.

// archivoDefaults es el formato en disco del sandbox (versión 1).
type archivoDefaults struct {
	Formato int               `json:"formato"`
	Valores map[string]uint32 `json:"valores"`
}

// ConfigurarSandbox fija raíz e identidad de app en el HLE de esta máquina.
// Debe llamarse tras Cargar/Reiniciar (o la configuración se conserva entre
// reinicios, ver reiniciarEstado). En el host web no hay filesystem: la
// persistencia web necesitará un respaldo del host JS (futura vía).
func (m *Maquina) ConfigurarSandbox(raiz, appID string) {
	m.HLE.SandboxRaiz = raiz
	m.HLE.AppID = appID
}

// RutaPrefsSandbox devuelve la ruta del fichero de preferencias de la app
// en el sandbox, o "" si no hay raíz/identidad resueltas todavía.
func (e *EstadoHLE) RutaPrefsSandbox() string {
	return e.rutaPrefsSandbox()
}

func (e *EstadoHLE) raizSandbox() string {
	if e.SandboxRaiz != "" {
		return e.SandboxRaiz
	}
	return os.Getenv("IOS_SANDBOX_DIR")
}

func (e *EstadoHLE) idAppSandbox() string {
	id := e.AppID
	if id == "" {
		id = e.Delegate
	}
	if !appIDSanea(id) {
		return ""
	}
	return id
}

// appIDSanea admite sólo identificadores de bundle/delegate sin rutas:
// letras, dígitos y . _ - ; nada de separadores ni "..".
func appIDSanea(id string) bool {
	if id == "" || id == "." || strings.Contains(id, "..") {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return false
		}
	}
	return true
}

func (e *EstadoHLE) rutaPrefsSandbox() string {
	raiz := e.raizSandbox()
	id := e.idAppSandbox()
	if raiz == "" || id == "" {
		return ""
	}
	return filepath.Join(raiz, id, "Library", "Preferences", id+".json")
}

// cargarDefaultsSandbox fusiona el fichero persistido sobre Defaults (lo
// persistido gana a lo sembrado, como en iOS). Si aún no hay raíz o
// identidad resolubles no marca cargado y se reintenta en el siguiente
// acceso. Un fichero ausente o corrupto equivale a "sin preferencias".
// En js/wasm la lectura falla y queda el comportamiento en memoria.
func (e *EstadoHLE) cargarDefaultsSandbox() {
	if e.defaultsSandboxCargado {
		return
	}
	ruta := e.rutaPrefsSandbox()
	if ruta == "" {
		return
	}
	e.defaultsSandboxCargado = true
	e.defaultsEnDisco = make(map[string]uint32)
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return
	}
	var archivo archivoDefaults
	if json.Unmarshal(datos, &archivo) != nil || archivo.Formato != 1 {
		return
	}
	if e.Defaults == nil {
		e.Defaults = make(map[string]uint32)
	}
	for clave, valor := range archivo.Valores {
		e.Defaults[clave] = valor
		e.defaultsEnDisco[clave] = valor
	}
}

// persistirDefaultsSandbox escribe el subconjunto en disco de forma
// atómica. Sin sandbox resuelto es un no-op. Los errores (p. ej. js/wasm)
// se ignoran: el valor ya quedó en memoria para esta sesión.
func (e *EstadoHLE) persistirDefaultsSandbox() {
	ruta := e.rutaPrefsSandbox()
	if ruta == "" || e.defaultsEnDisco == nil {
		return
	}
	datos, err := json.Marshal(archivoDefaults{Formato: 1, Valores: e.defaultsEnDisco})
	if err != nil {
		return
	}
	dir := filepath.Dir(ruta)
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	tmp := ruta + ".tmp"
	if os.WriteFile(tmp, datos, 0o600) != nil {
		return
	}
	_ = os.Rename(tmp, ruta)
}

// guardarDefaultsSandbox carga (si falta), aplica la escritura al
// subconjunto persistido y lo guarda ya, para que un reinicio inmediato
// de la máquina lo vea.
func (e *EstadoHLE) guardarDefaultsSandbox(clave string, valor uint32) {
	e.cargarDefaultsSandbox()
	if e.defaultsEnDisco == nil {
		return
	}
	e.defaultsEnDisco[clave] = valor
	e.persistirDefaultsSandbox()
}
