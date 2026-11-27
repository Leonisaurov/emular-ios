//go:build js && wasm

package platform

import (
	"fmt"
	"strings"
	"syscall/js"
	"time"
)

// IDs estables del mockup (web/app.js, web/index.html). El adaptador los
// enlaza si existen y tolera que falten cualquiera de ellos.
const (
	idEstado         = "engine-state"
	idBootLog        = "boot-log"
	idAppReadout     = "app-readout"
	idSelectedApp    = "selected-app"
	idSelectedBundle = "selected-bundle"
	idCounterCycles  = "counter-cycles"
	idTickValue      = "tick-value"
)

// destinosJS traduce las categorías instrumentadas al ID del mockup que
// deben actualizar. El resto de categorías van al boot-log.
var destinosJS = map[string]string{
	CategoriaEstado:     idEstado,
	CategoriaTick:       idTickValue,
	CategoriaCiclos:     idCounterCycles,
	CategoriaApp:        idSelectedApp,
	CategoriaBundle:     idSelectedBundle,
	CategoriaAppLectura: idAppReadout,
}

type entornoJS struct {
	nodos   map[string]js.Value
	ui      js.Value
	tieneUI bool
	inicio  uint64
}

var _ Entorno = (*entornoJS)(nil)

// Nuevo devuelve el entorno del navegador. Nunca asume que el DOM, los IDs
// del mockup o window.NucleoUI están presentes.
func Nuevo() Entorno {
	e := &entornoJS{
		nodos:  make(map[string]js.Value),
		ui:     js.Undefined(),
		inicio: uint64(time.Now().UnixMilli()),
	}

	doc := js.Global().Get("document")
	if esNulo(doc) {
		return e
	}
	for _, id := range []string{
		idEstado,
		idBootLog,
		idAppReadout,
		idSelectedApp,
		idSelectedBundle,
		idCounterCycles,
		idTickValue,
	} {
		nodo := doc.Call("getElementById", id)
		if !esNulo(nodo) {
			e.nodos[id] = nodo
		}
	}

	ui := js.Global().Get("NucleoUI")
	if !esNulo(ui) && ui.Type() == js.TypeObject {
		e.ui = ui
		e.tieneUI = true
	}
	return e
}

// Publicar refleja la categoría en el elemento correspondiente del mockup y,
// para las trazas, añade una línea al boot-log y la envía a console.log.
func (e *entornoJS) Publicar(categoria, mensaje string) {
	defer func() { _ = recover() }() // un DOM ausente o hostil no debe detener al núcleo

	if id, instrumentado := destinosJS[categoria]; instrumentado {
		if categoria == CategoriaEstado && e.llamarUI("setEngineState", mensaje, nivelEstado(mensaje)) {
			return
		}
		if e.llamarUI("setText", id, mensaje) {
			return
		}
		e.ponerTexto(id, mensaje)
		return
	}

	e.anadirLog(categoria, mensaje)
	consola := js.Global().Get("console")
	if !esNulo(consola) {
		log := consola.Get("log")
		if log.Type() == js.TypeFunction {
			log.Invoke(fmt.Sprintf("[%s] %s", categoria, mensaje))
		}
	}
}

// LeerDemo busca los datos en window.NucleoDemo, en una variable global
// alternativa o en un elemento script con id demo-data/demo-rom.
func (e *entornoJS) LeerDemo() (datos []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			datos = nil
			err = fmt.Errorf("platform/js: fallo al leer la demo: %v", r)
		}
	}()

	if demo := js.Global().Get("NucleoDemo"); !esNulo(demo) {
		if fn := demo; fn.Type() == js.TypeFunction {
			demo = fn.Invoke()
		}
		if bytes, ok := comoBytes(demo); ok {
			return bytes, nil
		}
		if texto, ok := comoTexto(demo); ok {
			return []byte(texto), nil
		}
	}

	for _, id := range []string{"__NUCLEO_DEMO__", "NucleoDemoData"} {
		if demo := js.Global().Get(id); !esNulo(demo) {
			if bytes, ok := comoBytes(demo); ok {
				return bytes, nil
			}
			if texto, ok := comoTexto(demo); ok {
				return []byte(texto), nil
			}
		}
	}

	doc := js.Global().Get("document")
	if !esNulo(doc) {
		consulta := doc.Get("querySelector")
		if consulta.Type() == js.TypeFunction {
			script := consulta.Invoke("script#demo-data, script#demo-rom")
			if !esNulo(script) {
				if texto := script.Get("textContent"); texto.Type() == js.TypeString && texto.String() != "" {
					return []byte(texto.String()), nil
				}
			}
		}
	}
	return nil, ErrDemoNoDisponible
}

// Ahora devuelve Date.now() cuando está disponible y time.Now como respaldo.
func (e *entornoJS) Ahora() uint64 {
	defer func() { _ = recover() }()
	fecha := js.Global().Get("Date")
	if !esNulo(fecha) {
		ahora := fecha.Get("now")
		if ahora.Type() == js.TypeFunction {
			return uint64(ahora.Invoke().Float())
		}
	}
	return uint64(time.Now().UnixMilli())
}

// llamarUI invoca un método de window.NucleoUI sólo si existe.
func (e *entornoJS) llamarUI(nombre string, args ...interface{}) bool {
	if !e.tieneUI {
		return false
	}
	metodo := e.ui.Get(nombre)
	if metodo.Type() != js.TypeFunction {
		return false
	}
	metodo.Invoke(args...)
	return true
}

// ponerTexto actualiza el nodo cacheado o lo busca de nuevo en el DOM.
func (e *entornoJS) ponerTexto(id, texto string) {
	nodo, ok := e.nodos[id]
	if !ok || esNulo(nodo) {
		doc := js.Global().Get("document")
		if esNulo(doc) {
			return
		}
		nodo = doc.Call("getElementById", id)
		if esNulo(nodo) {
			return
		}
		e.nodos[id] = nodo
	}
	nodo.Set("textContent", texto)
}

// anadirLog agrega un <li> con la misma estructura visual del boot-log.
func (e *entornoJS) anadirLog(categoria, mensaje string) {
	nodo, ok := e.nodos[idBootLog]
	if !ok || esNulo(nodo) {
		return
	}
	doc := js.Global().Get("document")
	if esNulo(doc) {
		return
	}

	li := doc.Call("createElement", "li")
	tiempo := doc.Call("createElement", "span")
	tiempo.Set("className", "boot-log__t")
	tiempo.Set("textContent", e.reloj())
	tag := doc.Call("createElement", "span")
	tag.Set("className", "boot-log__tag")
	tag.Set("textContent", "["+categoria+"]")
	li.Call("appendChild", tiempo)
	li.Call("appendChild", tag)
	li.Call("appendChild", doc.Call("createTextNode", " "+mensaje))
	nodo.Call("appendChild", li)
}

// reloj produce el formato mm.sss usado por la maqueta, relativo al arranque.
func (e *entornoJS) reloj() string {
	ms := uint64(time.Now().UnixMilli()) - e.inicio
	return fmt.Sprintf("%02d.%03d", (ms/1000)%100, ms%1000)
}

func esNulo(v js.Value) bool {
	return v.Type() == js.TypeNull || v.Type() == js.TypeUndefined
}

// comoBytes acepta Uint8Array; cualquier otro valor se trata como texto.
func comoBytes(v js.Value) ([]byte, bool) {
	uint8Array := js.Global().Get("Uint8Array")
	if esNulo(uint8Array) || !v.InstanceOf(uint8Array) {
		return nil, false
	}
	buf := make([]byte, v.Get("length").Int())
	js.CopyBytesToGo(buf, v)
	return buf, true
}

func comoTexto(v js.Value) (string, bool) {
	switch v.Type() {
	case js.TypeString:
		return v.String(), true
	case js.TypeObject, js.TypeFunction:
		json := js.Global().Get("JSON")
		if esNulo(json) {
			return "", false
		}
		stringify := json.Get("stringify")
		if stringify.Type() != js.TypeFunction {
			return "", false
		}
		return stringify.Invoke(v).String(), true
	default:
		return "", false
	}
}

func nivelEstado(mensaje string) string {
	lower := strings.ToLower(mensaje)
	if strings.Contains(lower, "ok") || strings.Contains(lower, "listo") || strings.Contains(lower, "ready") {
		return "ok"
	}
	return "warn"
}
