//go:build js && wasm

// Comando engine expone la máquina real al navegador como window.NucleoMotor.
// Toda la ejecución ocurre en el mismo hilo cooperativo (D6); JavaScript solo
// envía órdenes y recibe instantáneas JSON.
package main

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"strconv"
	"strings"
	"syscall/js"

	"nucleo/cpu"
	"nucleo/loader"
	"nucleo/maquina"
	"nucleo/recompilador"
)

const tamanoMemoria uint32 = 0x10000

// segura32 evita que un valor no finito del intérprete rompa la serialización
// JSON de la UI. Só sanea la métrica mostrada, nunca el estado del juego.
func segura32(v float32) float32 {
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1e12 {
		return 0
	}
	return v
}

var maq *maquina.Maquina
var planificador *maquina.Planificador
var partidaPreparada bool

// backendGL2/canvasGL2 son el prototipo opt-in de la fase 4 (decisión
// C14-PLAN §8.2, opción A). El canvas es propio del backend y no se
// muestra: la superficie visible sigue siendo el canvas 2D existente,
// alimentado por UltimoFramebuffer. Sin llamar a usarBackendWebGL2 estas
// variables quedan a cero y el defecto es el rasterizador software.
var backendGL2 *maquina.BackendWebGL2
var canvasGL2 js.Value

const etiquetaBackendGL2 = "prototipo WebGL2 (readback) — sin ventaja medida; defecto software"

// ajustarCanvasGL2 mantiene el lienzo del backend opt-in a tamaño del
// framebuffer lógico (p. ej. al cargar una IPA de 768x1024). Si no hay
// backend seleccionado es un no-op.
func ajustarCanvasGL2(ancho, alto int) {
	if backendGL2 == nil || !canvasGL2.Truthy() {
		return
	}
	if canvasGL2.Get("width").Int() != ancho {
		canvasGL2.Set("width", ancho)
	}
	if canvasGL2.Get("height").Int() != alto {
		canvasGL2.Set("height", alto)
	}
}

// usarBackendWebGL2 fija el backend de esta sesión (no la fábrica
// global) sobre un canvas WebGL2 oculto. Es explícito: si el contexto no
// está disponible, la sesión sigue en software y se devuelve el error.
func usarBackendWebGL2() string {
	if backendGL2 != nil {
		return fmt.Sprintf(`{"activo":true,"reenviado":true,"renderer":%q,"etiqueta":%q}`,
			backendGL2.InformacionRenderizador(), etiquetaBackendGL2)
	}
	ancho, alto := maq.HLE.Ancho, maq.HLE.Alto
	canvas := js.Global().Get("document").Call("createElement", "canvas")
	canvas.Set("width", ancho)
	canvas.Set("height", alto)
	// Sin attach al DOM: no añade superficie visible ni rects al
	// documento, así que HUD, debugger y vistas 2D siguen intactos.
	b, err := maquina.NuevoBackendWebGL2(canvas)
	if err != nil {
		return fmt.Sprintf(`{"activo":false,"error":%q,"etiqueta":%q}`, err.Error(), etiquetaBackendGL2)
	}
	backendGL2, canvasGL2 = b, canvas
	maq.HLE.UsarBackendEnSesion(b)
	return fmt.Sprintf(`{"activo":true,"backend":"webgl2","renderer":%q,"ancho":%d,"alto":%d,"etiqueta":%q}`,
		b.InformacionRenderizador(), ancho, alto, etiquetaBackendGL2)
}

func main() {
	// La web no tiene variables de entorno: sin esta ruta la física del IPA
	// se congela aunque el intérprete avance pasos.
	cpu.ActivarVFPDoble()
	maq = maquina.Nueva(tamanoMemoria)
	motor := js.Global().Get("Object").New()

	motor.Set("version", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		return "nucleo/engine 1.0 · ARMv7 A32/Thumb · intérprete mono-hilo"
	}))
	motor.Set("cargar", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) == 0 {
			return "error: falta el JSON de la demo"
		}
		if err := maq.Cargar([]byte(args[0].String())); err != nil {
			return "error: " + err.Error()
		}
		// El estado del acelerómetro sigue a la imagen recién cargada
		// también por esta ruta (una demo no-iPad lo desactiva).
		maq.AplicarAcelerometroPorBuild()
		return estado()
	}))
	motor.Set("cargarBinario", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) == 0 {
			return "error: falta el binario en base64"
		}
		datos, err := base64.StdEncoding.DecodeString(args[0].String())
		if err != nil {
			return "error: base64 inválido: " + err.Error()
		}
		if err := maq.Cargar(datos); err != nil {
			return "error: " + err.Error()
		}
		maq.AplicarAcelerometroPorBuild()
		return estado()
	}))
	// cargarIPA recibe un IPA proporcionado por el propio usuario (base64).
	// El navegador no incluye ningún binario de terceros: cada persona carga
	// el suyo, obtenido legalmente y sin DRM. La memoria se dimensiona según
	// los segmentos reales del ejecutable.
	motor.Set("cargarIPA", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) == 0 {
			return "error: falta el IPA en base64"
		}
		datos, err := base64.StdEncoding.DecodeString(args[0].String())
		if err != nil {
			return "error: base64 inválido: " + err.Error()
		}
		info, err := loader.LeerIPA(datos)
		if err != nil {
			return "error: " + err.Error()
		}
		img, err := loader.CargarMachO(info.Binario)
		if err != nil {
			return "error: " + err.Error()
		}
		var fin uint64
		for dir, segmento := range img.Segmentos {
			if uint64(dir)+uint64(len(segmento)) > fin {
				fin = uint64(dir) + uint64(len(segmento))
			}
		}
		// El arnés nativo usa 16 MiB de margen: con menos, el malloc de la
		// app devuelve NULL y fread sobrescribe memoria baja en el navegador.
		// 64 MiB de margen: con 16 MiB el asignador bump se agotaba en la
		// ruta del splash y realloc devolvía NULL, corrompiendo el estado.
		tamano := uint32(fin + 0x4000000)
		if tamano < 0x10000 {
			tamano = 0x10000
		}
		maq = maquina.Nueva(tamano)
		if err := maq.Cargar(datos); err != nil {
			return "error: " + err.Error()
		}
		// Perfil por familia declarada: iPad si el Info.plist incluye la 2.
		if strings.Contains(info.Info["UIDeviceFamily"], "2") {
			maq.HLE.ConfigurarPantalla(768, 1024)
		}
		ajustarCanvasGL2(maq.HLE.Ancho, maq.HLE.Alto)
		// El juego está compuesto para su framebuffer nativo (358x247):
		// forzar un viewport vertical desencuadra la cámara 3D. El lienzo
		// CSS cubre la pantalla del teléfono y escala este framebuffer.
		// El acelerómetro HLE sigue a la build recién cargada (activo en
		// iPad, inactivo en el resto), no queda pegajoso entre cargas.
		maq.AplicarAcelerometroPorBuild()
		maq.CargarRecursos(info.Contenidos)
		maq.Mensajes = append(maq.Mensajes, fmt.Sprintf("IPA %s · %s · %d recursos",
			info.Bundle, info.Arquitectura, len(info.Recursos)))
		return estado()
	}))
	motor.Set("recompilar", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) == 0 {
			return "error: falta el programa en hexadecimal"
		}
		bytes, err := hex.DecodeString(args[0].String())
		if err != nil {
			return "error: hex inválido: " + err.Error()
		}
		palabras := make([]uint32, len(bytes)/4)
		for i := range palabras {
			palabras[i] = binary.LittleEndian.Uint32(bytes[i*4 : i*4+4])
		}
		modulo, err := recompilador.CompilarA32(palabras)
		if err != nil {
			return "error: " + err.Error()
		}
		return base64.StdEncoding.EncodeToString(modulo)
	}))
	motor.Set("recompilarThumb", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) == 0 {
			return "error: falta el programa en hexadecimal"
		}
		bytes, err := hex.DecodeString(args[0].String())
		if err != nil {
			return "error: hex inválido: " + err.Error()
		}
		if len(bytes)%2 != 0 {
			return "error: se esperaban medias palabras de 16 bits"
		}
		medias := make([]uint16, len(bytes)/2)
		for i := range medias {
			medias[i] = binary.LittleEndian.Uint16(bytes[i*2 : i*2+2])
		}
		modulo, err := recompilador.CompilarThumb(medias)
		if err != nil {
			return "error: " + err.Error()
		}
		return base64.StdEncoding.EncodeToString(modulo)
	}))
	motor.Set("crearHilos", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		n := 2
		if len(args) > 0 {
			n = args[0].Int()
		}
		if n < 1 || n > 8 {
			return "error: el número de hilos debe estar entre 1 y 8"
		}
		planificador = maquina.NuevoPlanificador(n, uint32(tamanoMemoria))
		return fmt.Sprintf("hilos=%d", n)
	}))
	motor.Set("cargarHilo", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if planificador == nil || len(args) < 2 {
			return "error: faltan hilo o demo"
		}
		if err := planificador.Cargar(args[0].Int(), []byte(args[1].String())); err != nil {
			return "error: " + err.Error()
		}
		// Auditoría D17-1b: esta ruta delega en el mismo Maquina.Cargar
		// (hilos.go) sobre máquinas demo-sized del planificador —no puede
		// sostener un build IPA distinto—, pero el estado es de sesión y
		// se aplica también aquí para que no quede pegajoso. El índice
		// ya lo validó Cargar (error citado arriba).
		planificador.Maquinas[args[0].Int()].AplicarAcelerometroPorBuild()
		return "ok"
	}))
	motor.Set("ejecutarHilos", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if planificador == nil {
			return "error: no hay planificador"
		}
		turnos := 1000
		if len(args) > 0 {
			turnos = args[0].Int()
		}
		if err := planificador.Ejecutar(turnos); err != nil {
			return "error: " + err.Error()
		}
		datos, err := json.Marshal(planificador.Instantaneas())
		if err != nil {
			return "error: " + err.Error()
		}
		return string(datos)
	}))
	motor.Set("paso", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		n := 1
		if len(args) > 0 {
			n = args[0].Int()
		}
		if n < 1 {
			n = 1
		}
		if n > 100000 {
			n = 100000
		}
		for k := 0; k < n; k++ {
			if err := maq.Paso(); err != nil {
				break
			}
			if maq.Terminada() {
				break
			}
		}
		return estado()
	}))
	motor.Set("ejecutar", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		n := 10000
		if len(args) > 0 {
			n = args[0].Int()
		}
		if n < 1 {
			n = 1
		}
		if n > 1000000 {
			n = 1000000
		}
		if err := maq.Ejecutar(n); err != nil {
			return "error: " + err.Error() + "\n" + estado()
		}
		return estado()
	}))
	// ejecutarIPA avanza con el mismo bucle que el arnés nativo: la máquina
	// ejecuta pasos y cierra los eventos UIKit en su punto de retorno. El
	// bucle genérico Ejecutar se reserva para las demos y la build anterior.
	motor.Set("ejecutarIPA", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		n := 1000000
		if len(args) > 0 {
			n = args[0].Int()
		}
		if n < 1 {
			n = 1
		}
		if n > 1000000 {
			n = 1000000
		}
		for k := 0; k < n; k++ {
			if err := maq.Paso(); err != nil {
				return "error: " + err.Error() + "\n" + estado()
			}
			if maq.Terminada() {
				if maq.EventoActivo && maq.EnStubEvento() {
					maq.FinalizarEvento()
				}
				if !maq.DespacharEventoUI() {
					break
				}
			}
		}
		return estado()
	}))
	// trama entrega el framebuffer completo (RGBA) para pintarlo en la
	// pantalla del teléfono del propio launcher, no en un canvas aparte.
	motor.Set("trama", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		maq.HLE.SincronizarTrama()
		datos := maq.HLE.Framebuffer
		if maq.HLE.UsaReadback() {
			// Modo opt-in: el cuadro visible es el volcado del canvas GL.
			datos = maq.HLE.UltimoFramebuffer
		} else if maq.HLE.Pixeles == 0 && len(maq.HLE.UltimoFramebuffer) == len(datos) {
			datos = maq.HLE.UltimoFramebuffer
		}
		// glViewport puede reducir el ancho sin reasignar el buffer: se
		// entregan sólo los bytes del framebuffer vigente.
		if n := maq.HLE.Ancho * maq.HLE.Alto * 4; len(datos) > n {
			datos = datos[:n]
		}
		salida, err := json.Marshal(map[string]interface{}{
			"ancho":   maq.HLE.Ancho,
			"alto":    maq.HLE.Alto,
			"pixeles": maq.HLE.Pixeles,
			"datos":   base64.StdEncoding.EncodeToString(datos),
		})
		if err != nil {
			return "error: " + err.Error()
		}
		return string(salida)
	}))
	// dimensionesTrama y tramaEn evitan el base64+JSON de ~471 KB por
	// fotograma: el llamador reserva un Uint8Array del tamaño indicado y el
	// motor copia los bytes directamente con js.CopyBytesToJS.
	motor.Set("dimensionesTrama", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		maq.HLE.SincronizarTrama()
		return fmt.Sprintf(`{"ancho":%d,"alto":%d}`, maq.HLE.Ancho, maq.HLE.Alto)
	}))
	motor.Set("tramaEn", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) < 1 {
			return "error: falta destino"
		}
		destino := args[0]
		maq.HLE.SincronizarTrama()
		datos := maq.HLE.Framebuffer
		if maq.HLE.UsaReadback() {
			// Modo opt-in: el cuadro visible es el volcado del canvas GL.
			datos = maq.HLE.UltimoFramebuffer
		} else if maq.HLE.Pixeles == 0 && len(maq.HLE.UltimoFramebuffer) == len(datos) {
			datos = maq.HLE.UltimoFramebuffer
		}
		n := int(maq.HLE.Ancho) * int(maq.HLE.Alto) * 4
		if len(datos) > n {
			datos = datos[:n]
		}
		if destino.Length() < len(datos) {
			return "error: destino pequeño"
		}
		js.CopyBytesToJS(destino, datos)
		return fmt.Sprintf(`{"ancho":%d,"alto":%d,"pixeles":%d}`,
			maq.HLE.Ancho, maq.HLE.Alto, maq.HLE.Pixeles)
	}))
	// presentarDemo compone la jerarquía VistaUI vigente sobre el
	// framebuffer del HLE (PresentarCuadro exportado de maquina: el
	// mismo camino de presentación que usa la ruta GL) y mide el
	// cuadro compuesto. Es la vía de dibujo de las demos sin GL
	// (p. ej. uikit): en la ruta de producto la composición solo
	// ocurre al presentar un cuadro GL (tramaPendiente), que una
	// demo de vistas nunca produce, y el canvas quedaba en blanco.
	// Sin jerarquía es no-op estricto (no toca Pixeles/TramaHash):
	// las demos instrumentales siguen con pixeles=0 y la ruta IPA
	// no lo llama, así que su hash y conteo GL no cambian.
	motor.Set("presentarDemo", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(maq.HLE.Vistas) == 0 && len(maq.HLE.Botones) == 0 {
			return `{"pixeles":0}`
		}
		maq.HLE.PresentarCuadro()
		datos := maq.HLE.Framebuffer
		h := fnv.New64a()
		_, _ = h.Write(datos)
		color := maq.HLE.ColorLimpio
		n := 0
		for i := 0; i+3 < len(datos); i += 4 {
			if datos[i] != color[0] || datos[i+1] != color[1] || datos[i+2] != color[2] {
				n++
			}
		}
		maq.HLE.Pixeles = n
		maq.HLE.TramaHash = h.Sum64()
		maq.HLE.UltimosPixeles = n
		maq.HLE.UltimoTramaHash = maq.HLE.TramaHash
		if len(maq.HLE.UltimoFramebuffer) != len(datos) {
			maq.HLE.UltimoFramebuffer = make([]byte, len(datos))
		}
		copy(maq.HLE.UltimoFramebuffer, datos)
		return fmt.Sprintf(`{"pixeles":%d,"ancho":%d,"alto":%d}`, n, maq.HLE.Ancho, maq.HLE.Alto)
	}))
	// tocar entrega un toque de la pantalla del teléfono a la app cargada.
	motor.Set("tocar", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) < 2 {
			return "error: faltan coordenadas x,y"
		}
		if err := maq.EnviarToque(float32(args[0].Float()), float32(args[1].Float())); err != nil {
			return "error: " + err.Error()
		}
		return estado()
	}))
	// geometria devuelve los triángulos reales que la app envió a OpenGL en
	// el último cuadro: siete float32 por triángulo (6 coordenadas de píxel y
	// los bits del color). La UI dibuja una malla alámbrica con estos datos.
	motor.Set("geometria", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		maq.HLE.SincronizarTrama()
		valores := maq.HLE.TriangulosFrame
		n := len(valores) / 7
		buf := make([]byte, n*7*4)
		for i, v := range valores[:n*7] {
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
		}
		datos, err := json.Marshal(map[string]interface{}{
			"n": n, "datos": base64.StdEncoding.EncodeToString(buf),
		})
		if err != nil {
			return "error: " + err.Error()
		}
		return string(datos)
	}))
	// bola expone la posición real del objeto Sphere003 del IPA de referencia.
	motor.Set("bola", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		var x, y, z float32
		// La bola se localiza en la lista de objetos del nivel: su dirección
		// depende de cuánta memoria haya asignado la app antes (imágenes
		// decodificadas), así que una constante fija dejaría de valer.
		if _, loc, _, ok := maq.CuerpoBola(); ok {
			x = segura32(math.Float32frombits(maq.Memoria.Leer32(loc)))
			y = segura32(math.Float32frombits(maq.Memoria.Leer32(loc + 4)))
			z = segura32(math.Float32frombits(maq.Memoria.Leer32(loc + 8)))
			// El VFP vectorial de Bullet deja la componente Y con un valor
			// no finito en esta build; se sanea sólo para situar el marcador
			// en pantalla, sin modificar el estado de la partida.
			if math.IsNaN(float64(y)) || math.IsInf(float64(y), 0) || math.Abs(float64(y)) > 1e6 {
				y = 0
			}
		}
		// Proyección afín con las matrices reales del HLE, para situar el
		// marcador sobre la malla sin inventar coordenadas de pantalla.
		// Se usa la misma transformación que el rasterizador (proyección ×
		// model-view), no sólo la proyección: sin ella el marcador caía fuera
		// del framebuffer aunque la bola estuviera en pantalla.
		p, v := maq.HLE.Proyeccion, maq.HLE.Matriz
		var m [16]float32
		for c := 0; c < 4; c++ {
			for f := 0; f < 4; f++ {
				m[c*4+f] = p[f]*v[c*4] + p[4+f]*v[c*4+1] + p[8+f]*v[c*4+2] + p[12+f]*v[c*4+3]
			}
		}
		wx := m[0]*x + m[4]*y + m[8]*z + m[12]
		wy := m[1]*x + m[5]*y + m[9]*z + m[13]
		ww := m[3]*x + m[7]*y + m[11]*z + m[15]
		if ww != 0 && !math.IsInf(float64(ww), 0) {
			wx, wy = wx/ww, wy/ww
		}
		px := int(wx*float32(maq.HLE.Ancho)/2) + maq.HLE.Ancho/2
		py := int(wy*float32(maq.HLE.Alto)/2) + maq.HLE.Alto/2
		if maq.HLE.Ancho > 0 && maq.HLE.Alto > 0 {
			if px < 0 {
				px = 0
			}
			if px >= maq.HLE.Ancho {
				px = maq.HLE.Ancho - 1
			}
			if py < 0 {
				py = 0
			}
			if py >= maq.HLE.Alto {
				py = maq.HLE.Alto - 1
			}
		}
		obj, loc, _, _ := maq.CuerpoBola()
		datos, err := json.Marshal(map[string]interface{}{
			"x": x, "y": y, "z": z, "px": px, "py": py,
			"obj": obj, "loc": loc,
		})
		if err != nil {
			return "error: " + err.Error()
		}
		return string(datos)
	}))
	// contactos expone el manifold real del par bola/suelo (puntero estable
	// 0x157318): número de puntos y profundidad del primero. Es la medida
	// de que el narrowphase está produciendo contactos de verdad.
	motor.Set("contactos", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		var n int
		var d0 float32
		if maq.Memoria.Tamano() > 0x100000 {
			n = int(maq.Memoria.Leer32(0x157318 + 0x298))
			d0 = math.Float32frombits(maq.Memoria.Leer32(0x157318 + 0x50))
		}
		datos, err := json.Marshal(map[string]interface{}{"n": n, "d0": d0})
		if err != nil {
			return "error: " + err.Error()
		}
		return string(datos)
	}))
	// motor: velocidad lineal y si está apoyada. Sale del cuerpo real
	// (objeto 0xCB4460 → física +0x110 → cuerpo +0x28), no de un valor
	// inyectado, para que la web pueda mostrar la física medida.
	motor.Set("fisica", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		var vx, vy, vz, z float32
		if _, loc, cuerpo, ok := maq.CuerpoBola(); ok {
			vx = segura32(math.Float32frombits(maq.Memoria.Leer32(cuerpo + 0x130)))
			vy = segura32(math.Float32frombits(maq.Memoria.Leer32(cuerpo + 0x134)))
			vz = segura32(math.Float32frombits(maq.Memoria.Leer32(cuerpo + 0x138)))
			z = segura32(math.Float32frombits(maq.Memoria.Leer32(loc + 8)))
		}
		v := float32(math.Sqrt(float64(vx*vx + vy*vy + vz*vz)))
		datos, err := json.Marshal(map[string]interface{}{
			"vx": vx, "vy": vy, "vz": vz, "v": v, "z": z,
			"apoyada": v < 2 && z > 3 && z < 9,
		})
		if err != nil {
			return "error: " + err.Error()
		}
		return string(datos)
	}))
	// inclinar entrega la inclinación del dispositivo emulado: el juego lee
	// el acelerómetro a través de su callback real, no un valor inyectado en
	// su memoria. El puntero actúa como superficie de inclinación. El vector
	// usa las unidades de UIAcceleration (g por eje; en reposo (0,0,-1)) y
	// admite los tres ejes: sin z se conserva el último valor entregado.
	motor.Set("inclinar", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) < 2 {
			return "error: faltan x,y"
		}
		x, y, z := float32(args[0].Float()), float32(args[1].Float()), maq.AcelZ
		if len(args) >= 3 {
			z = float32(args[2].Float())
		}
		for _, v := range []*float32{&x, &y, &z} {
			if *v < -9.8 {
				*v = -9.8
			}
			if *v > 9.8 {
				*v = 9.8
			}
		}
		maq.AcelX, maq.AcelY, maq.AcelZ = x, y, z
		// La inclinación también se entrega como velocidad angular. El par se
		// aplica al cuerpo localizado en la lista del nivel (no a la dirección
		// fija 0xCB4460), con el marco de la app ya montado.
		maq.GiroX, maq.GiroY = x*0.05, y*0.05
		return fmt.Sprintf("acel=%.2f,%.2f,%.2f giro=%.3f,%.3f", x, y, z, maq.GiroX, maq.GiroY)
	}))
	// entrada expone el estado del dispositivo de entrada emulado para que
	// la verificación CDP pueda comprobar que el toque y la inclinación llegan.
	motor.Set("entrada", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		datos, err := json.Marshal(map[string]interface{}{
			"toquesUIKit": maq.ToquesUIKit,
			"acelX":       maq.AcelX,
			"acelY":       maq.AcelY,
			"acelZ":       maq.AcelZ,
			"giroX":       maq.GiroX,
			"giroY":       maq.GiroY,
		})
		if err != nil {
			return "error: " + err.Error()
		}
		return string(datos)
	}))
	// prepararPartida fija las mismas flags que el arnés usa desde el inicio.
	motor.Set("prepararPartida", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		maquina.MarcarBienvenidaVista()
		maquina.ActivarReloj()
		// En la build iPad la partida consume el acelerómetro por su
		// callback real, igual que en el arnés nativo (IOS_ACEL_HLE=1);
		// sin esto la inclinación web nunca se entrega al delegado. La
		// build anterior conserva el acelerómetro apagado de su cuadro
		// canónico. AplicarPorBuild deja el estado según la build cargada
		// ahora (aún la anterior en este punto previo a cargarIPA, que
		// vuelve a decidir tras la carga).
		maq.AplicarAcelerometroPorBuild()
		cpu.ActivarVFPDoble()
		partidaPreparada = true
		return "listo"
	}))
	// jugar entra en la partida: reinicia la máquina ya cargada con el reloj
	// HLE y la bienvenida descartada, que es el estado en que el juego acepta
	// la inclinación. Se llama al primer toque, no al arrancar, para conservar
	// el cuadro canónico y su malla durante la verificación inicial.
	motor.Set("jugar", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		maquina.MarcarBienvenidaVista()
		maquina.ActivarReloj()
		maq.AplicarAcelerometroPorBuild()
		cpu.ActivarVFPDoble()
		// No se reinicia: en wasm el reinicio deja el PC a 0 («instrucción no
		// implementada») tras unos cientos de pasos. El estado ya es válido
		// (banderas de partida desde la carga), así que se sigue avanzando.
		return estado()
	}))
	// meta ejecuta la función nativa level_end_check (0x9CC8) con la posición
	// real de la bola. La propia app sólo la alcanza cuando el temporizador de
	// nivel está activo; sin eso la ruta sale sin mostrar alerta.
	motor.Set("meta", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if maq.Memoria.Tamano() <= 0x100000 {
			return "error: IPA no cargada"
		}
		_, loc, _, encontrada := maq.CuerpoBola()
		if !encontrada {
			return "sin-bola"
		}
		// level_end_check está en 0x6CC44 en la build iPad y en 0x9CC8 en la
		// v1.3; _level_time (0xAFFBC) sólo se conoce de la v1.3.
		dirMeta := uint32(0x9CC8)
		if maq.EsBuildIPad() {
			dirMeta = 0x6CC44
		} else if maq.Memoria.Leer32(0xAFFBC) == 0 {
			return "sin-tiempo"
		}
		ok := maq.LlamarNativoSinEvento(dirMeta,
			maq.Memoria.Leer32(loc), maq.Memoria.Leer32(loc+4))
		if !ok {
			return "error: llamada no entregada"
		}
		// La alerta se escribe en 0xBDDC0; avanzar unos pasos permite que la
		// app la dibuje antes de devolver el resultado.
		for k := 0; k < 24; k++ {
			maq.Ejecutar(100000)
		}
		codigo := maq.Memoria.Leer32(0xBDDC0)
		alerta := maq.HLE.Alerta
		if alerta == nil {
			return fmt.Sprintf("alerta=%d ui=0", codigo)
		}
		leer := func(d uint32) string {
			var b []byte
			for k := uint32(0); k < 64 && d != 0; k++ {
				c := maq.Memoria.Leer8(d + k)
				if c == 0 {
					break
				}
				b = append(b, c)
			}
			return string(b)
		}
		return fmt.Sprintf("alerta=%d ui=1 objeto=%d visible=%v titulo=%q mensaje=%q botones=%d",
			codigo, alerta.Objeto, alerta.Visible, leer(alerta.Titulo), leer(alerta.Mensaje), len(alerta.Titulos))
	}))
	motor.Set("diagRama", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		a, v, b, r2, r3, r4, d8, dc := maq.DiagnosticoRama()
		return fmt.Sprintf("de90=%d val=%d ded4=%d r2=%d r3=%d r4=0x%X ded8=%d dedc=%d", a, v, b, r2, r3, r4, d8, dc)
	}))
	motor.Set("tiempoNivel", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if maq.Memoria.Tamano() <= 0x100000 {
			return "0,0"
		}
		return fmt.Sprintf("%d,%d,%d",
			maq.Memoria.Leer32(0xAFFBC), maq.Memoria.Leer32(0xAFFC0),
			maq.Memoria.Leer32(0xAFF64))
	}))
	motor.Set("acel", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if maq == nil {
			return "0,0,0"
		}
		var ax, ay float32
		if maq.Memoria.Tamano() > 0x110000 {
			win := maq.Memoria.Leer32(0xBDBD0)
			if win != 0 {
				wa := maq.Memoria.Leer32(maq.Memoria.Leer32(win+0x1B8) + 0x14)
				if wa != 0 {
					ax = math.Float32frombits(maq.Memoria.Leer32(wa))
					ay = math.Float32frombits(maq.Memoria.Leer32(wa + 4))
				}
			}
		}
		var cadena string
		if maq.Memoria.Tamano() > 0x110000 {
			win := maq.Memoria.Leer32(0xBDBD0)
			w := maq.Memoria.Leer32(win + 0x1B8)
			cadena = fmt.Sprintf("win=0x%X w=0x%X ptr=0x%X", win, w, maq.Memoria.Leer32(w+0x14))
		}
		var partida string
		if maq.Memoria.Tamano() > 0x110000 {
			partida = fmt.Sprintf("aff70=%d affe0=%d tiempo=%d",
				maq.Memoria.Leer32(0xAFF70), maq.Memoria.Leer32(0xAFFE0),
				maq.Memoria.Leer32(0xAFFBC))
		}
		return fmt.Sprintf("%d,%d,%v,%v,%s,giro=%d,vista=%q,cuadros=%d,imp=0x%X,%s",
			maq.HLE.EventosAcel, maq.HLE.EventosBucle, ax, ay, cadena, maq.HLE.TorquesGyro,
			maq.HLE.Vista, maq.HLE.Cuadros, maq.HLE.Metodos[maq.HLE.Vista]["drawView"], partida)
	}))
	motor.Set("alerta", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if maq.Memoria.Tamano() <= 0x100000 {
			return "0"
		}
		return fmt.Sprintf("%d", maq.Memoria.Leer32(0xBDC00))
	}))
	// marcoLeer/marcoFijar intercambian el estado completo de ejecución
	// (r0..r15, CPSR, Thumb y banco VFP) con un orquestador que alterna bloques
	// recompilados en wasm con el intérprete en cada frontera SVC/HLE.
	motor.Set("marcoLeer", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		marco := maq.MarcoRegistros()
		bytes := make([]byte, len(marco)*4)
		for k, v := range marco {
			binary.LittleEndian.PutUint32(bytes[k*4:], v)
		}
		return strings.ToUpper(hex.EncodeToString(bytes))
	}))
	motor.Set("marcoFijar", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) == 0 {
			return "error: falta el marco"
		}
		bytes, err := hex.DecodeString(args[0].String())
		if err != nil || len(bytes)%4 != 0 {
			return "error: marco inválido"
		}
		marco := make([]uint32, len(bytes)/4)
		for k := range marco {
			marco[k] = binary.LittleEndian.Uint32(bytes[k*4:])
		}
		if !maq.FijarMarco(marco) {
			return "error: marco incompleto"
		}
		return "ok"
	}))
	motor.Set("reiniciar", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		// No se reinicia: en wasm el reinicio deja el PC a 0 («instrucción no
		// implementada») tras unos cientos de pasos. El estado ya es válido
		// (banderas de partida desde la carga), así que se sigue avanzando.
		return estado()
	}))
	motor.Set("estado", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		return estado()
	}))
	// Selección opt-in del prototipo de readback (C14 fase 4). No cambia
	// el defecto ni la fábrica global: sólo la sesión de esta máquina.
	motor.Set("usarBackendWebGL2", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		return usarBackendWebGL2()
	}))
	motor.Set("backendWebGL2", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if backendGL2 == nil {
			return `{"activo":false,"backend":"software","etiqueta":"software (defecto)"}`
		}
		return fmt.Sprintf(`{"activo":true,"backend":"webgl2","renderer":%q,"etiqueta":%q}`,
			backendGL2.InformacionRenderizador(), etiquetaBackendGL2)
	}))
	motor.Set("memoria", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) < 2 {
			return ""
		}
		dir := parseInt(args[0].String())
		n := args[1].Int()
		if n < 0 || n > 4096 {
			n = 0
		}
		return strings.ToUpper(hex.EncodeToString(maq.Volcar(dir, uint32(n))))
	}))
	motor.Set("desensamblar", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) == 0 {
			return ""
		}
		return maq.Desensamblar(parseInt(args[0].String()))
	}))
	motor.Set("leerSimbolo", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) == 0 {
			return ""
		}
		valor, ok := maq.LeerSimbolo(args[0].String())
		if !ok {
			return ""
		}
		return fmt.Sprintf("%08X", valor)
	}))

	js.Global().Set("NucleoMotor", motor)
	fmt.Println("nucleo: motor js/wasm listo (ARMv7 A32/Thumb)")
	select {} // el motor sigue vivo para recibir órdenes de la página
}

func estado() string {
	texto, err := maq.InstantaneaJSON()
	if err != nil {
		return "error: " + err.Error()
	}
	return texto
}

// parseInt acepta hexadecimal con prefijo 0x o decimal.
func parseInt(texto string) uint32 {
	limpio := strings.TrimSpace(texto)
	base := 10
	if strings.HasPrefix(limpio, "0x") || strings.HasPrefix(limpio, "0X") {
		base = 16
		limpio = limpio[2:]
	} else if strings.HasPrefix(limpio, "0") && len(limpio) > 1 {
		base = 16
	}
	valor, err := strconv.ParseUint(limpio, base, 32)
	if err != nil {
		return 0
	}
	return uint32(valor)
}
