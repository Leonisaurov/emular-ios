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
// Semántica de errores (B3, ningún fallo se traga en silencio: el último
// queda en EstadoHLE.ErrorSandbox y se emite como evento Diag):
//   - Fichero corrupto (JSON inválido o formato != 1): NO se da por bueno
//     un mapa vacío. El original se renombra a `<AppID>.json.corrupto`
//     (primer sufijo libre: .corrupto, .corrupto-1, ...), se registra el
//     error y la sesión continúa con las preferencias vacías; la
//     siguiente escritura crea un fichero nuevo sin tocar la copia. Si
//     no hay hueco de respaldo (100 ocupados o el enlace falla), el
//     corrupto NO se sobrescribe jamás: sin disco (nil) la sesión sigue
//     sólo en memoria y CADA escritura posterior reintenta el respaldo
//     (basta liberar un candidato a mitad de sesión: la siguiente
//     escritura ya persiste, sin reiniciar la máquina).
//   - Error de lectura distinto de "no existe", o de escritura/rename:
//     se registra en ErrorSandbox y el valor queda en memoria para la
//     sesión (en js/wasm todo read/write falla así, sin romper nada).
//
// Durabilidad: NO hay fsync (ni del fichero temporal antes del rename ni
// del directorio después). La atomicidad es sólo frente a lectores
// concurrentes del rename; una pérdida de energía puede perder la
// última escritura o dejar el .tmp huérfano. Declarado a propósito en
// B3; endurecerlo es trabajo futuro si el host lo necesita.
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

// registrarErrorSandbox guarda el último fallo de E/S del sandbox con su
// operación, para que el host lo vea (campo ErrorSandbox).
func (e *EstadoHLE) registrarErrorSandbox(operacion string, err error) {
	e.ErrorSandbox = operacion + ": " + err.Error()
}

// registrarErrorSandboxSiNuevo emite un evento Diag cuando el acceso a
// NSUserDefaults acaba de producir un ErrorSandbox distinto del previo.
func (m *Maquina) registrarErrorSandboxSiNuevo(previo string) {
	if m.HLE.ErrorSandbox != "" && m.HLE.ErrorSandbox != previo {
		m.Diag.Evento("sandbox", m.HLE.ErrorSandbox)
	}
}

// cargarDefaultsSandbox fusiona el fichero persistido sobre Defaults (lo
// persistido gana a lo sembrado, como en iOS). Si aún no hay raíz o
// identidad resolubles no marca cargado y se reintenta en el siguiente
// acceso. Corrupto: se respalda y se sigue con mapa vacío (ver cabecera).
// En js/wasm la lectura falla, se registra y queda la memoria.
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
		if !os.IsNotExist(err) {
			e.registrarErrorSandbox("leer prefs", err)
		}
		return
	}
	var archivo archivoDefaults
	if err := json.Unmarshal(datos, &archivo); err != nil || archivo.Formato != 1 {
		motivo := "formato no soportado"
		if err != nil {
			motivo = err.Error()
		}
		errorPrevio := e.ErrorSandbox
		respaldo := e.resguardarCorrupto(ruta)
		// Detalle que el propio respaldo acaba de registrar (p. ej. el
		// Remove tras un Link bueno): se anexa también CON respaldo para
		// que no se pierda al componer el mensaje (condición 2ª ronda B4);
		// sin cambio durante el respaldo no hay detalle que anexar.
		detalleRespaldo := ""
		if e.ErrorSandbox != errorPrevio {
			detalleRespaldo = e.ErrorSandbox
		}
		e.ErrorSandbox = "prefs corruptas: " + motivo
		if respaldo != "" {
			e.ErrorSandbox += "; copia en " + respaldo
			if detalleRespaldo != "" {
				e.ErrorSandbox += " (" + detalleRespaldo + ")"
			}
		} else {
			// Sin respaldo NO se persistirá sobre el corrupto (quedaría
			// destruido sin copia): la sesión sigue sólo en memoria
			// (defaultsEnDisco=nil) con el error visible, y cada
			// setInteger:forKey: posterior reintenta el respaldo
			// (reintentarRespaldoCorrupto desde guardarDefaultsSandbox).
			e.defaultsEnDisco = nil
			e.ErrorSandbox += "; sin respaldo"
			if detalleRespaldo != "" {
				e.ErrorSandbox += " (" + detalleRespaldo + ")"
			}
		}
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

// resguardarCorrupto mueve el fichero corrupto a la primera ruta de
// respaldo libre (<ruta>.corrupto, .corrupto-1, ...) sin sobrescribir
// respaldos anteriores. Devuelve la ruta usada o "" si no se pudo.
//
// Sin ventana TOCTOU (vía a del crítico B4): no hay Stat previo; la
// reclamación del candidato es `os.Link`, que FALLA con EEXIST si el
// candidato ya existe (también si otro escritor lo crea entre medias),
// y sólo entonces se retira el original con Remove. Si el Remove
// fallara tras un Link bueno, la copia ya está a salvo en el candidato
// (error registrado; queda un duplicado inocuo en la ruta original).
func (e *EstadoHLE) resguardarCorrupto(ruta string) string {
	enlazar := e.enlazarRespaldo
	if enlazar == nil {
		enlazar = os.Link
	}
	return e.resguardarCorruptoCon(ruta, enlazar)
}

// resguardarCorruptoCon es resguardarCorrupto con el enlazado inyectable
// para poder probar la colisión determinista (B4): el test sustituye
// enlazar por uno que crea el candidato entre la reclamación y el Link.
func (e *EstadoHLE) resguardarCorruptoCon(ruta string, enlazar func(origen, destino string) error) string {
	for i := 0; i < 100; i++ {
		candidato := ruta + ".corrupto"
		if i > 0 {
			candidato += "-" + itoa(i)
		}
		err := enlazar(ruta, candidato)
		if err == nil {
			if err := os.Remove(ruta); err != nil {
				e.registrarErrorSandbox("retirar corrupto tras respaldar", err)
			}
			return candidato
		}
		if os.IsExist(err) {
			continue // candidato ocupado (o creado por otro escritor): siguiente hueco, jamás pisarlo
		}
		e.registrarErrorSandbox("respaldar prefs corruptas", err)
		return ""
	}
	e.ErrorSandbox = "respaldar prefs corruptas: sin hueco en 100 intentos"
	return ""
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var d []byte
	for i > 0 {
		d = append([]byte{byte('0' + i%10)}, d...)
		i /= 10
	}
	return string(d)
}

// persistirDefaultsSandbox escribe el subconjunto en disco de forma
// atómica (tmp + rename, SIN fsync: ver cabecera). Sin sandbox resuelto
// es un no-op nil. Todo error se registra en ErrorSandbox y se devuelve.
func (e *EstadoHLE) persistirDefaultsSandbox() error {
	ruta := e.rutaPrefsSandbox()
	if ruta == "" || e.defaultsEnDisco == nil {
		return nil
	}
	datos, err := json.Marshal(archivoDefaults{Formato: 1, Valores: e.defaultsEnDisco})
	if err != nil {
		e.registrarErrorSandbox("serializar prefs", err)
		return err
	}
	dir := filepath.Dir(ruta)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		e.registrarErrorSandbox("crear dir prefs", err)
		return err
	}
	tmp := ruta + ".tmp"
	if err := os.WriteFile(tmp, datos, 0o600); err != nil {
		e.registrarErrorSandbox("escribir tmp", err)
		return err
	}
	if err := os.Rename(tmp, ruta); err != nil {
		e.registrarErrorSandbox("renombrar tmp", err)
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// guardarDefaultsSandbox carga (si falta), aplica la escritura al
// subconjunto persistido y lo guarda ya, para que un reinicio inmediato
// de la máquina lo vea. Si el guardado falla, el error queda registrado
// en ErrorSandbox (persistirDefaultsSandbox ya lo anotó).
//
// Si la carga dejó el disco inhibido por falta de respaldo
// (defaultsEnDisco=nil, corrupto aún en su ruta), cada guardado
// REINTENTA el respaldo (reintentarRespaldoCorrupto): basta que el host
// libere un candidato a mitad de sesión para que la siguiente escritura
// respalde el corrupto y persista ya en disco, sin reiniciar la máquina.
func (e *EstadoHLE) guardarDefaultsSandbox(clave string, valor uint32) {
	e.cargarDefaultsSandbox()
	if e.defaultsEnDisco == nil {
		if !e.reintentarRespaldoCorrupto() {
			return
		}
	}
	e.defaultsEnDisco[clave] = valor
	e.persistirDefaultsSandbox()
}

// reintentarRespaldoCorrupto reintenta respaldar el corrupto que la carga
// no pudo respaldar. Devuelve true si ya hay disco utilizable (respaldo
// conseguido y mapa vacío listo); false si sigue sin respaldo, si el
// fichero ya no está, o si alguien lo dejó válido por otra vía (esta
// sesión sigue en memoria y lo cargará el próximo arranque).
func (e *EstadoHLE) reintentarRespaldoCorrupto() bool {
	ruta := e.rutaPrefsSandbox()
	if ruta == "" {
		return false
	}
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return false
	}
	var archivo archivoDefaults
	if json.Unmarshal(datos, &archivo) == nil && archivo.Formato == 1 {
		return false
	}
	respaldo := e.resguardarCorrupto(ruta)
	if respaldo == "" {
		return false
	}
	e.defaultsEnDisco = make(map[string]uint32)
	e.ErrorSandbox += "; respaldo al reintentar en " + respaldo
	return true
}
