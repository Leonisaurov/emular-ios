//go:build js && wasm

// Arnés C2 (prototipo WebGL 2): renderiza la escena propia reproducible
// de maquina.EscenaC2 con el backend software y con el backend WebGL2,
// mide ambos en condiciones equivalentes (mismas primitivas por
// cuadro, calentamiento previo no contado, sincronización GPU dentro
// del bucle) y publica el resultado en window.__C2RESULTS como JSON
// para scripts/c2-medir.mjs. No toca window.NucleoUI ni ninguna ruta
// del producto: el defecto sigue siendo el software.
package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"syscall/js"
	"time"

	"nucleo/cpu"
	"nucleo/loader"
	"nucleo/maquina"
)

const (
	lienzoAncho       = 320
	lienzoAlto        = 240
	primitivas        = 1200
	cuadrosMedidos    = 30
	toleranciaPixeles = 16
)

func main() {
	resultados := map[string]interface{}{}
	doc := js.Global().Get("document")
	canvas := doc.Call("createElement", "canvas")
	canvas.Set("width", lienzoAncho)
	canvas.Set("height", lienzoAlto)
	canvas.Set("style", "width:320px;height:240px;border:1px solid #333")
	doc.Get("body").Call("appendChild", canvas)

	// Modo IPA (C6): la página (scripts/c2-webgl.html?ipa) descarga el
	// IPA y nos lo pasa; ejecutamos la misma ventana que cdp-web-check
	// primero con el software (defecto) y luego seleccionando WebGL2
	// por sesión (sin tocar el defecto ni la fábrica global).
	busqueda := js.Global().Get("location").Get("search").String()
	// C14: banderas de ablación. Por defecto desactivadas; sin banderas
	// la corrida reproduce exactamente la base C12. Se publican en el
	// resultado y se entregan al backend WebGL2 creado más abajo (fase 1:
	// blend; las fases 2 y 3 leerán cull/z del mismo struct).
	ablacion := ablacionC14(busqueda)
	// C15: escena nueva opt-in (?prof=1) con profundidad declarada de
	// verdad. Es un modo adicional: no toca las pasadas IPA/engine ni el
	// backend software por defecto, y publica su propio bloque en
	// __C2RESULTS. Se resuelve antes que IPA/escena base para que ninguna
	// otra ruta pueda alterarla.
	if banderaProfC14(busqueda) {
		resultadosProf := ejecutarEscenaProfundidad(canvas, ablacion)
		texto, _ := json.Marshal(resultadosProf)
		js.Global().Set("__C2RESULTS", string(texto))
		fmt.Println("C2RESULTS " + string(texto))
		select {}
	}
	if strings.Contains(busqueda, "ipa") {
		js.Global().Set("__C2ejecutarIPA", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
			datos := make([]byte, args[0].Length())
			js.CopyBytesToGo(datos, args[0])
			// C11: ?ipa=1&engine=1 corre la ventana tipo engine
			// (chunks fijos); ?ipa=1 a secas conserva C6-C10.
			var resultados map[string]interface{}
			if strings.Contains(busqueda, "engine") {
				resultados = ejecutarVentanaEngine(datos, canvas, ablacion)
			} else {
				resultados = ejecutarVentanaIPA(datos, canvas, ablacion)
			}
			resultados["ablacion"] = ablacion
			texto, _ := json.Marshal(resultados)
			js.Global().Set("__C2RESULTS", string(texto))
			fmt.Println("C2RESULTS " + string(texto))
			return nil
		}))
		select {}
	}

	escena := maquina.EscenaC2(primitivas)
	texturados := 0
	for _, tri := range escena {
		if tri.Texturizado {
			texturados++
		}
	}
	resultados["escena"] = map[string]interface{}{
		"lienzo":              fmt.Sprintf("%dx%d", lienzoAncho, lienzoAlto),
		"primitivasPorCuadro": len(escena),
		"planos":              len(escena) - texturados,
		"texturizados":        texturados,
		"tolerancia":          toleranciaPixeles,
	}

	// --- Software (referencia y fallback) ---
	estado := maquina.NuevoEstadoBackend(lienzoAncho, lienzoAlto)
	datos, tw, th := maquina.TexturaC2()
	estado.Texturas[7] = datos
	estado.TexturaAncho[7], estado.TexturaAlto[7] = tw, th
	estado.TexturaActiva = 7
	backendSW := maquina.NuevoBackendSoftware(estado)

	renderSoftwareLista := func(lista []maquina.TrianguloC2) []byte {
		estado.LimpiarBackend()
		for _, tri := range lista {
			estado.ColorActual = tri.Color
			inst := estado.InstantaneaBackend()
			inst.ConZ = false
			if tri.Texturizado {
				backendSW.TrianguloTexturizado(inst, tri.A, tri.B, tri.C)
			} else {
				backendSW.TrianguloPlano(inst, tri.A, tri.B, tri.C)
			}
		}
		// C8: sin copia del framebuffer en la ruta medida (antes esta
		// copia de 307200 B iba dentro del tiempo por cuadro del
		// software). Se devuelve la referencia; quien capture copia
		// explícitamente fuera de la medición (ver abajo) y su coste
		// se cuantifica aparte con micro-bench.
		return estado.Framebuffer[:lienzoAncho*lienzoAlto*4]
	}
	renderSoftware := func() []byte { return renderSoftwareLista(escena) }

	// Calentamiento no contado (mismo procedimiento en ambos lados).
	for i := 0; i < 3; i++ {
		renderSoftware()
	}
	tramaSW := append([]byte(nil), renderSoftware()...)
	h := fnv.New64a()
	_, _ = h.Write(tramaSW)
	resultados["software"] = map[string]interface{}{
		"hashFnv": fmt.Sprintf("%016X", h.Sum64()),
	}

	// --- WebGL 2 (prototipo) ---
	instBase := estado.InstantaneaBackend()
	instBase.ConZ = false
	backendGL, errGL := maquina.NuevoBackendWebGL2(canvas)
	if errGL != nil {
		// Fallback explícito: sin WebGL2 el software sigue siendo el
		// backend, y así queda registrado en el resultado.
		resultados["webgl2"] = map[string]interface{}{
			"disponible": false,
			"error":      errGL.Error(),
			"fallback":   "software (defecto)",
		}
	} else {
		backendGL.SetAblacionC14(ablacionBackend(ablacion))
		renderWebGLLista := func(lista []maquina.TrianguloC2) {
			backendGL.Limpiar(estado.ColorLimpio)
			for _, tri := range lista {
				inst := instBase
				inst.ColorActual = tri.Color
				if tri.Texturizado {
					backendGL.TrianguloTexturizado(inst, tri.A, tri.B, tri.C)
				} else {
					backendGL.TrianguloPlano(inst, tri.A, tri.B, tri.C)
				}
			}
			// C7: sin finish() aquí —la espera a GPU va fuera de la
			// medición por cuadro (ver medirWebGL)—; el comparativo
			// lee píxeles con LeerPixeles, que sí sincroniza.
			backendGL.PresentarLote()
		}
		renderWebGL := func() { renderWebGLLista(escena) }
		for i := 0; i < 3; i++ {
			renderWebGL()
		}
		// C3: mutación in-place de la textura —sin invalidar se ve la
		// caché; tras InvalidarTextura(), la resubida se ve en píxeles—.
		resultados["invalidacionTextura"] = probarInvalidacionTextura(backendGL, instBase, estado, escena)
		renderWebGL()
		pixelesGL := backendGL.LeerPixeles(lienzoAncho, lienzoAlto)
		comp := maquina.CompararTramasC2(tramaSW, pixelesGL, toleranciaPixeles)
		resultados["comparativa"] = mapaComparativa(comp)
		// Desglose por ruta: aísla si la discrepancia viene de la
		// cobertura (triángulos pequeños: el software trunca los
		// vértices a píxel entero en pixNDC y GL rasteriza subpíxel)
		// o del muestreo de textura.
		var soloPlanos, soloTexturizados []maquina.TrianguloC2
		for _, tri := range escena {
			if tri.Texturizado {
				soloTexturizados = append(soloTexturizados, tri)
			} else {
				soloPlanos = append(soloPlanos, tri)
			}
		}
		for _, caso := range []struct {
			nombre string
			lista  []maquina.TrianguloC2
		}{{"comparativaSoloPlanos", soloPlanos}, {"comparativaSoloTexturizados", soloTexturizados}} {
			renderWebGLLista(caso.lista)
			pix := backendGL.LeerPixeles(lienzoAncho, lienzoAlto)
			resultados[caso.nombre] = mapaComparativa(
				maquina.CompararTramasC2(renderSoftwareLista(caso.lista), pix, toleranciaPixeles))
		}
		resultados["webgl2"] = map[string]interface{}{
			"disponible": true,
			"renderer":   backendGL.InformacionRenderizador(),
		}
		medirWebGL(backendGL, renderWebGL, resultados)
	}

	medirSoftware(renderSoftware, resultados)

	// C8: micro-bench de la copia de framebuffer (307200 B) que antes
	// iba dentro del render medido del software. No se suma a las
	// medianas netas publicadas; se reporta su coste por operación.
	{
		const opsCopia = 1000
		inicio := time.Now()
		var destino []byte
		for i := 0; i < opsCopia; i++ {
			destino = append([]byte(nil), estado.Framebuffer[:lienzoAncho*lienzoAlto*4]...)
		}
		_ = destino
		sw := resultados["software"].(map[string]interface{})
		sw["copiaFramebufferBytes"] = lienzoAncho * lienzoAlto * 4
		sw["copiaFramebufferMsPorOp"] = redondear(float64(time.Since(inicio).Microseconds()) / 1000 / opsCopia)
		sw["copiaFueraDeLaMedida"] = true
	}

	// C4: jerarquía propia observable a píxeles en lo presentado. Se
	// añaden un padre UIView y su hijo UILabel al estado software ya
	// renderizado, se presenta, y se lee UltimoFramebuffer (la copia
	// presentada, con los fondos de B ya compuestos).
	if estado.Vistas == nil {
		estado.Vistas = make(map[uint32]*maquina.VistaUI)
	}
	estado.Vistas[41] = &maquina.VistaUI{Clase: "UIView", Rect: [4]float32{16, 16, 120, 60}}
	estado.Vistas[42] = &maquina.VistaUI{Clase: "UILabel", Rect: [4]float32{36, 30, 60, 30}, Padre: 41, Texto: "C4"}
	estado.Pixeles = 1
	estado.PresentarCuadro()
	pixelPresentado := func(x, y int) []int {
		i := (y*lienzoAncho + x) * 4
		fb := estado.UltimoFramebuffer
		return []int{int(fb[i]), int(fb[i+1]), int(fb[i+2]), int(fb[i+3])}
	}
	igualColor := func(p []int, c [4]uint8) bool {
		return p[0] == int(c[0]) && p[1] == int(c[1]) && p[2] == int(c[2]) && p[3] == int(c[3])
	}
	esperadoPadre := maquina.ColorVista2D("UIView", 41)
	esperadoHijo := maquina.ColorVista2D("UILabel", 42)
	fueraX, fueraY := 300, 220
	indiceFuera := (fueraY*lienzoAncho + fueraX) * 4
	fueraIntacto := estado.UltimoFramebuffer[indiceFuera] == tramaSW[indiceFuera] &&
		estado.UltimoFramebuffer[indiceFuera+3] == tramaSW[indiceFuera+3]
	resultados["vistas2d"] = map[string]interface{}{
		"padre":            pixelPresentado(20, 20),
		"padreEsperado":    esperadoPadre,
		"hijo":             pixelPresentado(40, 35),
		"hijoEsperado":     esperadoHijo,
		"pintaPadre":       igualColor(pixelPresentado(20, 20), esperadoPadre),
		"pintaHijo":        igualColor(pixelPresentado(40, 35), esperadoHijo),
		"fueraIntacto":     fueraIntacto,
		"sinGlifosTodavia": true,
	}
	resultados["metodo"] = "misma escena y lienzo; 3 cuadros de calentamiento no contados; " +
		"30 cuadros medidos por backend con tiempos por cuadro (mediana/rango); " +
		"WebGL en lote (1 subida por cuadro) con finish() FUERA del tiempo por cuadro medido y agregado aparte (msFinishFueraTotal; totales con/sin finish por separado; en escena hay UN único Sincronizar() (finish) tras el bucle (cola pipelined), asi que el total-con-finish de escena no comparable con el del modo IPA (finish por chunk, drena cada 1M pasos); el software no tiene cola diferida: su raster sincrono va incluido y su copia de 307200 B va FUERA de la medida, cuantificada en copiaFramebufferMsPorOp); control adicional con finish por cuadro (controlConFinish*) para acotar backpressure; " +
		"la comparativa manda por histograma (la tolerancia +-16 queda como cubo descriptivo, no umbral de paso)"
	resultados["ablacion"] = ablacion
	texto, _ := json.Marshal(resultados)
	js.Global().Set("__C2RESULTS", string(texto))
	fmt.Println("C2RESULTS " + string(texto))
	select {}
}

func mapaComparativa(comp maquina.ComparativaC2) map[string]interface{} {
	return map[string]interface{}{
		"pixeles":             comp.Pixeles,
		"exactos":             comp.Exactos,
		"exactosPct":          redondear(comp.Porcentaje(comp.Exactos)),
		"dentroTolerancia":    comp.DentroTolerancia,
		"dentroToleranciaPct": redondear(comp.Porcentaje(comp.DentroTolerancia)),
		"discrepantes":        comp.Discrepantes,
		"discrepantesPct":     redondear(comp.Porcentaje(comp.Discrepantes)),
		"diferenciaMedia":     redondear(comp.DiferenciaMedia),
		"diferenciaMaxima":    comp.DiferenciaMaxima,
		// C3: histograma de la diferencia máxima por píxel en cubos
		// [0, 1-4, 5-16, 17-32, 33-64, 65-128, 129-255] y percentiles.
		"histograma": comp.Histograma,
		"p50":        comp.P50,
		"p90":        comp.P90,
		"p99":        comp.P99,
	}
}

// probarInvalidacionTextura demuestra en píxeles la caché de textura:
// dibuja el cuad texturizado central, muta el slice Go in-place (misma
// identidad: la clave ptr/len no cambia) y comprueba que sin invalidar
// se sigue viendo el patrón cacheado y que tras InvalidarTextura() se
// ve la mutación (rojo sólido). Restaura el patrón al salir.
func probarInvalidacionTextura(backend *maquina.BackendWebGL2, instBase maquina.InstantaneaGL,
	estado *maquina.EstadoHLE, escena []maquina.TrianguloC2) map[string]interface{} {
	quad := escena[1:3]
	dibujarCentrado := func() []byte {
		backend.Limpiar(estado.ColorLimpio)
		for _, tri := range quad {
			backend.TrianguloTexturizado(instBase, tri.A, tri.B, tri.C)
		}
		backend.PresentarLote()
		return backend.LeerPixeles(lienzoAncho, lienzoAlto)
	}
	centro := func(pix []byte) []int {
		i := ((lienzoAlto/2)*lienzoAncho + lienzoAncho/2) * 4
		return []int{int(pix[i]), int(pix[i+1]), int(pix[i+2]), int(pix[i+3])}
	}
	antes := dibujarCentrado()
	datos := estado.Texturas[7]
	rojo := [4]byte{255, 0, 0, 255}
	for i := range datos {
		datos[i] = rojo[i%4]
	}
	sinInvalidar := dibujarCentrado()
	backend.InvalidarTextura()
	trasInvalidar := dibujarCentrado()
	fresco, _, _ := maquina.TexturaC2()
	copy(datos, fresco)
	backend.InvalidarTextura()
	cAntes, cSin, cTras := centro(antes), centro(sinInvalidar), centro(trasInvalidar)
	iguales := true
	for i := range cAntes {
		if cAntes[i] != cSin[i] {
			iguales = false
		}
	}
	esRojo := cTras[0] > 250 && cTras[1] < 5 && cTras[2] < 5 && cTras[3] > 250
	return map[string]interface{}{
		"centroOriginal":             cAntes,
		"centroSinInvalidar":         cSin,
		"centroTrasInvalidar":        cTras,
		"sinInvalidarConservaPatron": iguales,
		"trasInvalidarEsRojo":        esRojo,
	}
}

// ablacionC14 interpreta las banderas de ablación del arnés
// (?blend=0|1, ?cull=0|1, ?z=0|1). Solo se considera activa la forma
// "=1"; cualquier otro valor (o su ausencia) deja el estado apagado,
// de modo que una URL sin banderas reproduce la base C12 sin cambios.
func ablacionC14(busqueda string) map[string]interface{} {
	estado := map[string]bool{"blend": false, "cull": false, "z": false}
	for _, parte := range strings.Split(strings.TrimPrefix(busqueda, "?"), "&") {
		dupla := strings.SplitN(parte, "=", 2)
		if len(dupla) != 2 {
			continue
		}
		if _, existe := estado[dupla[0]]; existe {
			estado[dupla[0]] = dupla[1] == "1"
		}
	}
	return map[string]interface{}{
		"blend": estado["blend"],
		"cull":  estado["cull"],
		"z":     estado["z"],
	}
}

// banderaC14 lee un bool del mapa que ablacionC14 publica en
// __C2RESULTS; el formato del JSON no cambia (fase 0).
func banderaC14(ablacion map[string]interface{}, clave string) bool {
	v, _ := ablacion[clave].(bool)
	return v
}

// ablacionBackend traduce las banderas del arnés al struct que consume
// el backend WebGL2. Fuera de ?blend=1/?cull=1/?z=1 todo queda a false:
// el backend se comporta exactamente como en la base C12.
func ablacionBackend(ablacion map[string]interface{}) maquina.AblacionC14 {
	return maquina.AblacionC14{
		Blend: banderaC14(ablacion, "blend"),
		Cull:  banderaC14(ablacion, "cull"),
		Z:     banderaC14(ablacion, "z"),
	}
}

func redondear(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

// resumenTiempos devuelve media/mediana/mínimo/máximo de ms por cuadro.
func resumenTiempos(tiempos []float64) (media, mediana, minimo, maximo float64) {
	suma := 0.0
	for _, t := range tiempos {
		suma += t
	}
	ordenados := append([]float64(nil), tiempos...)
	sort.Float64s(ordenados)
	n := len(ordenados)
	minimo, maximo = ordenados[0], ordenados[n-1]
	if n%2 == 1 {
		mediana = ordenados[n/2]
	} else {
		mediana = (ordenados[n/2-1] + ordenados[n/2]) / 2
	}
	return suma / float64(n), mediana, minimo, maximo
}

func ponerTiempos(destino map[string]interface{}, tiempos []float64) {
	media, mediana, minimo, maximo := resumenTiempos(tiempos)
	destino["msMedia"] = redondear(media)
	destino["msMediana"] = redondear(mediana)
	destino["msMin"] = redondear(minimo)
	destino["msMax"] = redondear(maximo)
	destino["fpsMediana"] = redondear(1000 / mediana)
	destino["cuadrosMedidos"] = cuadrosMedidos
}

func medirSoftware(render func() []byte, resultados map[string]interface{}) {
	tiempos := make([]float64, 0, cuadrosMedidos)
	for i := 0; i < cuadrosMedidos; i++ {
		instante := time.Now()
		render()
		tiempos = append(tiempos, float64(time.Since(instante).Microseconds())/1000)
	}
	ponerTiempos(resultados["software"].(map[string]interface{}), tiempos)
}

func medirWebGL(backend *maquina.BackendWebGL2, render func(), resultados map[string]interface{}) {
	backend.ReiniciarEstadisticasLote()
	tiempos := make([]float64, 0, cuadrosMedidos)
	for i := 0; i < cuadrosMedidos; i++ {
		instante := time.Now()
		render()
		tiempos = append(tiempos, float64(time.Since(instante).Microseconds())/1000)
	}
	// Simetría C7/C8: un único finish al salir del bucle medido (fuera
	// de los tiempos por cuadro, coste agregado aparte); el software
	// no paga equivalente porque no tiene cola diferida (su coste ya
	// fue síncrono en cada cuadro).
	inicioFinish := time.Now()
	backend.Sincronizar()
	finishFueraMs := float64(time.Since(inicioFinish).Microseconds()) / 1000
	subidasLote, subidasTextura, dibujos := backend.EstadisticasLote()
	ponerTiempos(resultados["webgl2"].(map[string]interface{}), tiempos)
	gl := resultados["webgl2"].(map[string]interface{})
	// Renombre C3: la métrica de lote es subidasLote (solo bufferData);
	// las texImage2D van separadas y no inflan el lote por cuadro.
	gl["subidasLote"] = subidasLote
	gl["subidasTextura"] = subidasTextura
	gl["dibujos"] = dibujos
	gl["subidasLotePorCuadro"] = redondear(float64(subidasLote) / cuadrosMedidos)
	gl["dibujosPorCuadro"] = redondear(float64(dibujos) / cuadrosMedidos)
	// Totales por separado (C8): sin finish (suma de cuadros medidos) y
	// con finish (sin finish + el único finish agregado tras el bucle).
	totalSinFinish := 0.0
	for _, t := range tiempos {
		totalSinFinish += t
	}
	gl["msTotalSinFinish"] = redondear(totalSinFinish)
	gl["msFinishFueraTotal"] = redondear(finishFueraMs)
	gl["msTotalConFinish"] = redondear(totalSinFinish + finishFueraMs)
	// Control de backpressure (C8): 30 cuadros con finish() por cuadro
	// (render + Sincronizar cronometrados juntos). Si la cola diferida
	// inflara las colas, el máx con finish por cuadro debería sostener
	// el del bucle sin finish; si no, queda declarado incierto.
	tiemposCtrl := make([]float64, 0, cuadrosMedidos)
	for i := 0; i < cuadrosMedidos; i++ {
		instante := time.Now()
		render()
		backend.Sincronizar()
		tiemposCtrl = append(tiemposCtrl, float64(time.Since(instante).Microseconds())/1000)
	}
	mediaCtrl, medianaCtrl, _, maxCtrl := resumenTiempos(tiemposCtrl)
	gl["controlConFinishMsMedia"] = redondear(mediaCtrl)
	gl["controlConFinishMsMediana"] = redondear(medianaCtrl)
	gl["controlConFinishMsMax"] = redondear(maxCtrl)
}

// --- Modo IPA (C6): misma ventana que cdp-web-check, dos backends ---

// pasosVentanaIPA es el objetivo de pasos de la ventana (~13,08M, la
// que el check estabiliza en el destino).
const pasosVentanaIPA = 13080000

// cargarMaquinaIPA replica la secuencia de carga de cmd/engine
// (cargarIPA): Mach-O, tamaño con margen, perfil iPad si la familia
// lo declara y recursos del bundle.
func cargarMaquinaIPA(datos []byte) (*maquina.Maquina, error) {
	// Mismas banderas que instalarIPA (web/arranque.js) fija vía
	// prepararPartida ANTES de cargar el binario; sin ellas la app se
	// queda en la bienvenida y no dibuja geometría (medido: primera
	// corrida C6 con dibujos=0).
	maquina.MarcarBienvenidaVista()
	maquina.ActivarReloj()
	cpu.ActivarVFPDoble()
	info, err := loader.LeerIPA(datos)
	if err != nil {
		return nil, err
	}
	img, err := loader.CargarMachO(info.Binario)
	if err != nil {
		return nil, err
	}
	var fin uint64
	for dir, segmento := range img.Segmentos {
		if uint64(dir)+uint64(len(segmento)) > fin {
			fin = uint64(dir) + uint64(len(segmento))
		}
	}
	tamano := uint32(fin + 0x4000000)
	if tamano < 0x10000 {
		tamano = 0x10000
	}
	m := maquina.Nueva(tamano)
	if err := m.Cargar(datos); err != nil {
		return nil, err
	}
	if strings.Contains(info.Info["UIDeviceFamily"], "2") {
		m.HLE.ConfigurarPantalla(768, 1024)
	}
	m.CargarRecursos(info.Contenidos)
	// jugar() de la UI vuelve a fijar las banderas tras la carga.
	maquina.MarcarBienvenidaVista()
	maquina.ActivarReloj()
	cpu.ActivarVFPDoble()
	return m, nil
}

// ventanaIPA avanza la máquina con el bucle de ejecutarIPA del engine
// en chunks de 1M pasos, sincronizando la trama tras cada chunk (que
// es donde el presentador descarga el lote WebGL vía hook). Captura al
// primer chunk con pasos >= pasosObjetivo y >=4 cuadros entregados
// por el bucle de eventos (contador independiente del backend:
// Pixeles no sirve, en la corrida WebGL el framebuffer software se
// queda en el color de limpieza). Tope de 40M pasos.
//
// Medición simétrica (C7): el tiempo del chunk se cierra tras
// SincronizarTrama (presentación+flush de lote incluidos) y ANTES de
// trasChunk; trasChunk (el finish() de WebGL, que espera a la GPU) va
// fuera de la medición y su coste se devuelve aparte (fueraMs). El
// software no tiene cola diferida: su raster síncrono va completo
// dentro del chunk y trasChunk es nil —equivalente declarado—.
// capturar, si no es nil, se llama tras trasChunk (fuera de la
// medición del chunk) para leer el cuadro presentado de este chunk
// (readback WebGL o copia del presentado software): su coste va
// aparte y no infla los ms/chunk.
func ventanaIPA(m *maquina.Maquina, trasChunk func() float64, capturar func(m *maquina.Maquina)) (tiempos []float64, fueraMs float64, err error) {
	for m.Pasos < 40000000 {
		instante := time.Now()
		ejecutados := 0
		for k := 0; k < 1000000; k++ {
			if err := m.Paso(); err != nil {
				return tiempos, fueraMs, err
			}
			ejecutados++
			if m.Terminada() {
				if m.EventoActivo && m.EnStubEvento() {
					m.FinalizarEvento()
				}
				if !m.DespacharEventoUI() {
					break
				}
			}
		}
		m.HLE.SincronizarTrama()
		tiempos = append(tiempos, float64(time.Since(instante).Microseconds())/1000)
		if trasChunk != nil {
			fueraMs += trasChunk()
		}
		if capturar != nil {
			capturar(m)
		}
		if ejecutados == 0 {
			break
		}
		if m.Pasos >= pasosVentanaIPA && m.HLE.Cuadros >= 4 {
			break
		}
	}
	return tiempos, fueraMs, nil
}

// tramaPresentada replica la selección de bytes de NucleoMotor.trama:
// framebuffer vigente, o el último presentado si no hay píxeles.
func tramaPresentada(m *maquina.Maquina) []byte {
	m.HLE.SincronizarTrama()
	datos := m.HLE.Framebuffer
	if m.HLE.Pixeles == 0 && len(m.HLE.UltimoFramebuffer) == len(datos) {
		datos = m.HLE.UltimoFramebuffer
	}
	n := m.HLE.Ancho * m.HLE.Alto * 4
	if len(datos) > n {
		datos = datos[:n]
	}
	return append([]byte(nil), datos...)
}

func ponerTiemposChunk(destino map[string]interface{}, tiempos []float64) {
	if len(tiempos) == 0 {
		return
	}
	media, mediana, minimo, maximo := resumenTiempos(tiempos)
	destino["chunks"] = len(tiempos)
	destino["msChunkMedia"] = redondear(media)
	destino["msChunkMediana"] = redondear(mediana)
	destino["msChunkMin"] = redondear(minimo)
	destino["msChunkMax"] = redondear(maximo)
	total := 0.0
	for _, t := range tiempos {
		total += t
	}
	destino["msTotal"] = redondear(total)
}

// ejecutarVentanaIPA corre la ventana dos veces: primero con el
// software (defecto) y después seleccionando WebGL2 por sesión sobre
// la segunda máquina (UsarBackendEnSesion: la misma instancia entre
// llamadas, porque el lote es estado del backend). Sin tocar la
// fábrica global ni el defecto.
func ejecutarVentanaIPA(datos []byte, canvas js.Value, ablacion map[string]interface{}) map[string]interface{} {
	resultados := map[string]interface{}{
		"modo":            "ipa",
		"pasosObjetivo":   pasosVentanaIPA,
		"pasosPorChunk":   1000000,
		"tolerancia":      toleranciaPixeles,
		"comparativaNota": "WebGL2 dibuja al canvas; la trama comparada es readback GL del último flush vs framebuffer software presentado. Las vistas 2D componen solo sobre el software (presentarDatos), no sobre el canvas GL: esa diferencia va incluida en la discrepancia.",
		"metodo":          "chunks de 1M pasos; finish() de WebGL FUERA del chunk medido (coste aparte en msFinishFuera*; totales con/sin finish por separado en msTotalConFinish/msTotalSinFinish); el software no tiene cola diferida: su raster sincrono va incluido en el chunk. Medianas/rango por chunk; captura: ultimo frame presentado por chunk con avance de contador (1 captura/chunk si Cuadros avanzo; frames intermedios no capturados); sin afirmacion de ventaja sin GPU real.",
	}
	// --- Corrida A: software (defecto) ---
	maqA, err := cargarMaquinaIPA(datos)
	if err != nil {
		resultados["error"] = "software: " + err.Error()
		return resultados
	}
	// C10: captura del último frame presentado por chunk con
	// avance de contador (software; 1 captura/chunk si Cuadros
	// avanzó; frames intermedios no capturados), fuera de la
	// medición del chunk.
	var framesSW [][]byte
	var hashesSW []uint64
	ultimoCuadroSW := 0
	// Captura con la misma selección que el engine (tramaPresentada):
	// el frame dibujado vigente medido, o el último presentado si el
	// vigente es el clear del siguiente. (UltimoFramebuffer por sí
	// solo no sirve aquí: los frames de solo clear nunca se copian a
	// él —Pixeles=0 en presentarDatos— y el dibujado se presenta al
	// siguiente glClear, un chunk más tarde.)
	capturaSW := func(m *maquina.Maquina) {
		if m.HLE.Cuadros == ultimoCuadroSW {
			return
		}
		ultimoCuadroSW = m.HLE.Cuadros
		frame := tramaPresentada(m)
		framesSW = append(framesSW, frame)
		hashesSW = append(hashesSW, hashDe(frame))
	}
	tiemposA, _, errA := ventanaIPA(maqA, nil, capturaSW)
	tramaA := tramaPresentada(maqA)
	h := fnv.New64a()
	_, _ = h.Write(tramaA)
	sw := map[string]interface{}{
		"hashFnv": fmt.Sprintf("%016X", h.Sum64()),
		"pasos":   maqA.Pasos,
		"cuadros": maqA.HLE.Cuadros,
		"ancho":   maqA.HLE.Ancho,
		"alto":    maqA.HLE.Alto,
		"pixeles": maqA.HLE.Pixeles,
	}
	if errA != nil {
		sw["error"] = errA.Error()
	}
	ponerTiemposChunk(sw, tiemposA)
	resultados["software"] = sw

	// --- Corrida B: WebGL2 seleccionado explícitamente ---
	canvas.Set("width", maqA.HLE.Ancho)
	canvas.Set("height", maqA.HLE.Alto)
	backendGL, errGL := maquina.NuevoBackendWebGL2(canvas)
	if errGL != nil {
		resultados["webgl2"] = map[string]interface{}{
			"disponible": false,
			"error":      errGL.Error(),
			"fallback":   "software (defecto)",
		}
		return resultados
	}
	backendGL.SetAblacionC14(ablacionBackend(ablacion))
	maqB, err := cargarMaquinaIPA(datos)
	if err != nil {
		resultados["webgl2"] = map[string]interface{}{"disponible": true, "error": "carga B: " + err.Error()}
		return resultados
	}
	// Selección por sesión (C9): solo esta máquina; el defecto y la
	// fábrica global quedan intactos para cualquier otro estado.
	maqB.HLE.UsarBackendEnSesion(backendGL)
	backendGL.ReiniciarEstadisticasLote()
	// El finish() va FUERA del chunk medido (trasChunk): su coste se
	// devuelve aparte y no infla los ms/chunk de WebGL (simetría C7).
	// C10: readback real del canvas del último frame presentado
	// por chunk con avance de contador (1 captura/chunk si
	// Cuadros avanzó; frames intermedios no capturados),
	// cronometrado aparte (readbackMs): tras el finish del
	// chunk, LeerPixeles incluye su propia sincronización +
	// copia fuera del GPU.
	var framesGL [][]byte
	var hashesGL []uint64
	ultimoCuadroGL := 0
	readbackMs := 0.0
	capturaGL := func(m *maquina.Maquina) {
		if m.HLE.Cuadros == ultimoCuadroGL {
			return
		}
		ultimoCuadroGL = m.HLE.Cuadros
		instante := time.Now()
		pix := backendGL.LeerPixeles(m.HLE.Ancho, m.HLE.Alto)
		readbackMs += float64(time.Since(instante).Microseconds()) / 1000
		framesGL = append(framesGL, pix)
		hashesGL = append(hashesGL, hashDe(pix))
	}
	tiemposB, fueraB, errB := ventanaIPA(maqB, func() float64 {
		instante := time.Now()
		backendGL.Sincronizar()
		return float64(time.Since(instante).Microseconds()) / 1000
	}, capturaGL)
	backendGL.Sincronizar()
	// La trama WebGL comparada es la última captura por chunk
	// (capturaGL). La lectura final solo ocurre si no hubo
	// ninguna captura por chunk y va cronometrada en readbackMs,
	// para que ningún readback quede fuera de readbackMsTotal;
	// si ya hubo capturas, esa lectura se descartaría y no se hace.
	var tramaB []byte
	if len(framesGL) > 0 {
		tramaB = framesGL[len(framesGL)-1]
	} else {
		instante := time.Now()
		tramaB = backendGL.LeerPixeles(maqB.HLE.Ancho, maqB.HLE.Alto)
		readbackMs += float64(time.Since(instante).Microseconds()) / 1000
	}
	subidasLote, subidasTextura, dibujos := backendGL.EstadisticasLote()
	gl := map[string]interface{}{
		"disponible":     true,
		"renderer":       backendGL.InformacionRenderizador(),
		"pasos":          maqB.Pasos,
		"cuadros":        maqB.HLE.Cuadros,
		"hashFnv":        fmt.Sprintf("%016X", hashDe(tramaB)),
		"subidasLote":    subidasLote,
		"subidasTextura": subidasTextura,
		"dibujos":        dibujos,
	}
	if errB != nil {
		gl["error"] = errB.Error()
	}
	gl["msFinishFueraTotal"] = redondear(fueraB)
	if len(tiemposB) > 0 {
		gl["msFinishFueraPorChunk"] = redondear(fueraB / float64(len(tiemposB)))
	}
	ponerTiemposChunk(gl, tiemposB)
	// Totales por separado (C8): msTotal ya es sin finish; con finish
	// se publica como suma explícita para comparar contra el software.
	if total, ok := gl["msTotal"].(float64); ok {
		gl["msTotalSinFinish"] = total
		gl["msTotalConFinish"] = redondear(total + fueraB)
	}
	resultados["webgl2"] = gl

	if len(tramaA) == len(tramaB) && len(tramaA) > 0 {
		comp := maquina.CompararTramasC2(tramaA, tramaB, toleranciaPixeles)
		resultados["comparativa"] = mapaComparativa(comp)
	} else {
		resultados["comparativa"] = map[string]interface{}{
			"error": fmt.Sprintf("tamaños distintos software=%d webgl=%d", len(tramaA), len(tramaB)),
		}
	}
	// C10: frames presentados capturados por chunk en ambas corridas.
	// La comparativa de presentados usa el último par capturado en
	// cada lado (misma ventana determinista: deben coincidir en
	// número y en paso de captura; si no, se declara en el mapa).
	presentados := map[string]interface{}{
		"framesSoftware":       len(framesSW),
		"framesWebGL":          len(framesGL),
		"hashesSoftware":       hashesHex(hashesSW),
		"hashesWebGL":          hashesHex(hashesGL),
		"readbackMsTotal":      redondear(readbackMs),
		"readbackFramesLeidos": len(framesGL),
	}
	if len(framesGL) > 0 {
		presentados["readbackMsPorFrame"] = redondear(readbackMs / float64(len(framesGL)))
	}
	if len(framesSW) > 0 && len(framesGL) == len(framesSW) {
		ultSW := framesSW[len(framesSW)-1]
		ultGL := framesGL[len(framesGL)-1]
		if len(ultSW) == len(ultGL) {
			presentados["comparativaUltimoPar"] = mapaComparativa(
				maquina.CompararTramasC2(ultSW, ultGL, toleranciaPixeles))
			presentados["hashUltimoSoftware"] = fmt.Sprintf("%016X", hashesSW[len(hashesSW)-1])
			presentados["hashUltimoWebGL"] = fmt.Sprintf("%016X", hashesGL[len(hashesGL)-1])
		}
	}
	resultados["presentados"] = presentados
	return resultados
}

// --- Modo engine (C11): ventana nominal tipo engine en el arnés ---

// chunksVentanaEngine es el presupuesto nominal de la ventana tipo
// engine: 17 chunks nominales con break temprano en el 1.º (como
// ejecutarIPA: retorna al primer !DespacharEventoUI) e inserción
// de SincronizarTrama por chunk en el arnés; total 16.000.416
// pasos (no 17M literales). Es la misma ventana determinista que
// C6-C10 estabilizó (4 cuadros), fijada por conteo de chunks.
const chunksVentanaEngine = 17

// capturaEngine es una captura por chunk: el último frame presentado
// del chunk si el contador Cuadros avanzó (1 captura/chunk; los
// frames intermedios presentados dentro del chunk no se capturan).
type capturaEngine struct {
	chunk   int
	pasos   uint64
	cuadros int
	hash    string
	frame   []byte
}

// ventanaEngine avanza la máquina hasta nChunks nominales de 1M
// pasos siguiendo el bucle de ejecutarIPA del engine (cmd/engine,
// sin tocarlo) con una divergencia declarada: el engine retorna al
// primer !DespacharEventoUI, mientras este bucle break-ea al chunk
// siguiente e inserta SincronizarTrama por chunk (en el 1.º hay
// break temprano, ≈416 pasos, de ahí un total de 16.000.416 y no
// 17M literales). Cada chunk ejecuta Paso() cerrando eventos UIKit
// en su punto de retorno; el tiempo de chunk (render) se cierra
// tras SincronizarTrama y antes de capturar; capturar va fuera de
// la medida del chunk.
func ventanaEngine(m *maquina.Maquina, nChunks int, capturar func(m *maquina.Maquina, chunk int)) ([]float64, error) {
	tiempos := make([]float64, 0, nChunks)
	for chunk := 1; chunk <= nChunks; chunk++ {
		instante := time.Now()
		for k := 0; k < 1000000; k++ {
			if err := m.Paso(); err != nil {
				return tiempos, err
			}
			if m.Terminada() {
				if m.EventoActivo && m.EnStubEvento() {
					m.FinalizarEvento()
				}
				if !m.DespacharEventoUI() {
					break
				}
			}
		}
		m.HLE.SincronizarTrama()
		tiempos = append(tiempos, float64(time.Since(instante).Microseconds())/1000)
		if capturar != nil {
			capturar(m, chunk)
		}
	}
	return tiempos, nil
}

// pixelRGBA devuelve el RGBA en (x, y) de un buffer por índices de
// fila, la misma convención sin volteo de la comparativa C2/C10.
func pixelRGBA(datos []byte, ancho, x, y int) []int {
	i := (y*ancho + x) * 4
	return []int{int(datos[i]), int(datos[i+1]), int(datos[i+2]), int(datos[i+3])}
}

// contarColorEnRect cuenta los píxeles de un rect exactamente
// iguales a color (verificación por píxel de la zona compuesta).
func contarColorEnRect(datos []byte, ancho, x, y, w, h int, color [4]uint8) int {
	n := 0
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			p := pixelRGBA(datos, ancho, xx, yy)
			if p[0] == int(color[0]) && p[1] == int(color[1]) && p[2] == int(color[2]) && p[3] == int(color[3]) {
				n++
			}
		}
	}
	return n
}

func listaCapturasEngine(caps []capturaEngine) []map[string]interface{} {
	salida := make([]map[string]interface{}, 0, len(caps))
	for _, c := range caps {
		salida = append(salida, map[string]interface{}{
			"chunk": c.chunk, "pasos": c.pasos, "cuadros": c.cuadros, "hash": c.hash,
		})
	}
	return salida
}

// ejecutarVentanaEngine corre la ventana nominal dos veces a
// igualdad de chunks nominales y de pasos: primero software
// (defecto) y después WebGL2
// seleccionado por sesión (opt-in C9, UsarBackendEnSesion sobre la
// segunda máquina; ni el defecto ni la fábrica global se tocan). En
// la corrida WebGL el frame presentado de cada captura se obtiene
// con LeerPixeles tras un PresentarLote explícito, ambos fuera de la
// medida del chunk y cronometrados aparte; el render de chunk no
// incluye finish() por chunk (el de las capturas va dentro del
// readback, que incluye el Sincronizar interno de LeerPixeles).
func ejecutarVentanaEngine(datos []byte, canvas js.Value, ablacion map[string]interface{}) map[string]interface{} {
	resultados := map[string]interface{}{
		"modo":          "ipa-engine",
		"chunks":        chunksVentanaEngine,
		"pasosPorChunk": 1000000,
		"tolerancia":    toleranciaPixeles,
		"comparativaNota": "WebGL2 dibuja al canvas; la captura WebGL es LeerPixeles del canvas " +
			"tras PresentarLote explicito y la software es la trama presentada del engine " +
			"(tramaPresentada). En el camino de producto las vistas 2D componen solo sobre " +
			"el software (presentarDatos) y no sobre el canvas GL (esa diferencia va incluida " +
			"en la discrepancia); C13 las compone en el arnes sobre una copia del frame leido " +
			"(vistasWebGL), sin tocar el canvas ni el producto.",
		"metodo": "17 chunks nominales con break temprano en el primero (como ejecutarIPA: retorna al primer !DespacharEventoUI) e insercion de SincronizarTrama por chunk en el arnes; total 16000416 pasos (no 17M literales); a igualdad de pasos entre corridas (verificado y declarado); " +
			"seleccion WebGL2 opt-in por sesion (UsarBackendEnSesion, C9), defecto software intacto; " +
			"render por chunk = Paso + SincronizarTrama, sin finish() de WebGL por chunk; " +
			"captura: ultimo frame presentado por chunk con avance de contador (1 captura/chunk si Cuadros avanzo; frames intermedios no capturados); " +
			"WebGL: PresentarLote explicito y LeerPixeles cronometrados aparte del render (el readback incluye el Sincronizar/finish interno de LeerPixeles + readPixels + copia); " +
			"C12: readback por captura y por chunk nominal separados; sin finish por chunk separado en este modo (el unico finish va dentro del readback de las capturas y no se aisla de readPixels+copia, asi que no se publica un total con-finish tipo IPA; la suma render+PresentarLote+readback va explicita y aparte como msTotalPresentacionMasReadback); " +
			"C13: tras el readback, PintarVistas2D de una jerarquia sintetica sobre una copia del ultimo frame WebGL, con coste de composicion aparte del render y del readback (vistasWebGL); " +
			"comparativa por captura a igualdad de chunk y de pasos (exactos, histograma y hash por captura); sin afirmacion de ventaja sin GPU real.",
	}
	// --- Corrida A: software (defecto) ---
	maqA, err := cargarMaquinaIPA(datos)
	if err != nil {
		resultados["error"] = "software: " + err.Error()
		return resultados
	}
	var capsSW []capturaEngine
	ultimoCuadroSW := 0
	capturaSW := func(m *maquina.Maquina, chunk int) {
		if m.HLE.Cuadros == ultimoCuadroSW {
			return
		}
		ultimoCuadroSW = m.HLE.Cuadros
		frame := tramaPresentada(m)
		capsSW = append(capsSW, capturaEngine{
			chunk: chunk, pasos: m.Pasos, cuadros: m.HLE.Cuadros,
			hash: fmt.Sprintf("%016X", hashDe(frame)), frame: frame,
		})
	}
	tiemposA, errA := ventanaEngine(maqA, chunksVentanaEngine, capturaSW)
	sw := map[string]interface{}{
		"pasos": maqA.Pasos, "cuadros": maqA.HLE.Cuadros,
		"ancho": maqA.HLE.Ancho, "alto": maqA.HLE.Alto, "pixeles": maqA.HLE.Pixeles,
	}
	if errA != nil {
		sw["error"] = errA.Error()
	}
	ponerTiemposChunk(sw, tiemposA)
	if total, ok := sw["msTotal"].(float64); ok {
		sw["msRenderTotal"] = total
	}
	resultados["software"] = sw

	// --- Corrida B: WebGL2 opt-in por sesión (C9) ---
	canvas.Set("width", maqA.HLE.Ancho)
	canvas.Set("height", maqA.HLE.Alto)
	backendGL, errGL := maquina.NuevoBackendWebGL2(canvas)
	if errGL != nil {
		resultados["webgl2"] = map[string]interface{}{
			"disponible": false,
			"error":      errGL.Error(),
			"fallback":   "software (defecto)",
		}
		return resultados
	}
	backendGL.SetAblacionC14(ablacionBackend(ablacion))
	maqB, err := cargarMaquinaIPA(datos)
	if err != nil {
		resultados["webgl2"] = map[string]interface{}{"disponible": true, "error": "carga B: " + err.Error()}
		return resultados
	}
	maqB.HLE.UsarBackendEnSesion(backendGL)
	backendGL.ReiniciarEstadisticasLote()
	var capsGL []capturaEngine
	ultimoCuadroGL := 0
	presentarMs := 0.0
	readbackMs := 0.0
	capturaGL := func(m *maquina.Maquina, chunk int) {
		if m.HLE.Cuadros == ultimoCuadroGL {
			return
		}
		ultimoCuadroGL = m.HLE.Cuadros
		// PresentarLote explícito antes del readback: descarga el
		// lote si presentarDatos aún no lo hizo (SincronizarTrama);
		// sin lote pendiente es un no-op. Su coste va aparte.
		instante := time.Now()
		backendGL.PresentarLote()
		presentarMs += float64(time.Since(instante).Microseconds()) / 1000
		instante = time.Now()
		pix := backendGL.LeerPixeles(m.HLE.Ancho, m.HLE.Alto)
		readbackMs += float64(time.Since(instante).Microseconds()) / 1000
		capsGL = append(capsGL, capturaEngine{
			chunk: chunk, pasos: m.Pasos, cuadros: m.HLE.Cuadros,
			hash: fmt.Sprintf("%016X", hashDe(pix)), frame: pix,
		})
	}
	tiemposB, errB := ventanaEngine(maqB, chunksVentanaEngine, capturaGL)
	subidasLote, subidasTextura, dibujos := backendGL.EstadisticasLote()
	gl := map[string]interface{}{
		"disponible":     true,
		"renderer":       backendGL.InformacionRenderizador(),
		"pasos":          maqB.Pasos,
		"cuadros":        maqB.HLE.Cuadros,
		"ancho":          maqB.HLE.Ancho,
		"alto":           maqB.HLE.Alto,
		"subidasLote":    subidasLote,
		"subidasTextura": subidasTextura,
		"dibujos":        dibujos,
	}
	if errB != nil {
		gl["error"] = errB.Error()
	}
	ponerTiemposChunk(gl, tiemposB)
	if total, ok := gl["msTotal"].(float64); ok {
		gl["msRenderTotal"] = total
		// C12: totales sin/con finish sin mezclar. El render de
		// chunk no incluye finish por chunk (sin finish); el único
		// finish de este modo va dentro del readback de las
		// capturas y no se aísla de readPixels+copia, así que no
		// hay un total con-finish tipo IPA (C7/C8): la suma
		// explícita render+PresentarLote+readback se publica
		// aparte y declarada como tal.
		gl["msRenderSinFinishTotal"] = total
		gl["msTotalPresentacionMasReadback"] = redondear(total + presentarMs + readbackMs)
	}
	gl["presentarLoteMsTotal"] = redondear(presentarMs)
	gl["readbackMsTotal"] = redondear(readbackMs)
	if len(capsGL) > 0 {
		gl["readbackMsPorCaptura"] = redondear(readbackMs / float64(len(capsGL)))
	}
	if len(tiemposB) > 0 {
		gl["readbackMsPorChunkNominal"] = redondear(readbackMs / float64(len(tiemposB)))
	}
	resultados["webgl2"] = gl

	// Comparativa por captura a igualdad de chunk: ambas corridas
	// deben capturar en el mismo chunk y al mismo paso; si no, se
	// declara en la entrada en vez de comparar frames desalineados.
	porChunkSW := make(map[int]capturaEngine, len(capsSW))
	for _, c := range capsSW {
		porChunkSW[c.chunk] = c
	}
	comparativas := make([]map[string]interface{}, 0, len(capsGL))
	for _, g := range capsGL {
		s, ok := porChunkSW[g.chunk]
		if !ok {
			continue
		}
		entrada := map[string]interface{}{
			"chunk":         g.chunk,
			"pasosSoftware": s.pasos,
			"pasosWebGL":    g.pasos,
			"pasosIguales":  s.pasos == g.pasos,
			"hashSoftware":  s.hash,
			"hashWebGL":     g.hash,
		}
		if len(s.frame) == len(g.frame) && len(s.frame) > 0 {
			entrada["comparativa"] = mapaComparativa(
				maquina.CompararTramasC2(s.frame, g.frame, toleranciaPixeles))
		} else {
			entrada["error"] = fmt.Sprintf("tamaños distintos software=%d webgl=%d", len(s.frame), len(g.frame))
		}
		comparativas = append(comparativas, entrada)
	}
	// C13: vistas 2D sobre el frame WebGL presentado. Se compone
	// PintarVistas2D (el pintor de B; mismo núcleo que consume el
	// gancho C4 en presentarDatos) de una jerarquia sintetica sobre una
	// copia del ultimo frame leido del canvas; la copia va fuera
	// del crono y la composicion se cronometra aparte del render
	// y del readback. Control: la misma composicion sobre una
	// copia del ultimo frame software capturado. No toca el
	// canvas GL ni el presentador de producto.
	var vistasGL map[string]interface{}
	composicionMs := 0.0
	composicionSWMs := 0.0
	if len(capsGL) > 0 && len(capsSW) > 0 {
		estadoVistas := maquina.NuevoEstadoBackend(maqB.HLE.Ancho, maqB.HLE.Alto)
		estadoVistas.Vistas = map[uint32]*maquina.VistaUI{
			41: {Clase: "UIView", Rect: [4]float32{4, 16, 120, 60}},
			42: {Clase: "UILabel", Rect: [4]float32{36, 30, 60, 30}, Padre: 41},
		}
		ultGL := capsGL[len(capsGL)-1]
		ultSW := capsSW[len(capsSW)-1]
		compuestoGL := append([]byte(nil), ultGL.frame...)
		instante := time.Now()
		estadoVistas.PintarVistas2D(compuestoGL, maqB.HLE.Ancho, maqB.HLE.Alto)
		composicionMs = float64(time.Since(instante).Microseconds()) / 1000
		compuestoSW := append([]byte(nil), ultSW.frame...)
		instante = time.Now()
		estadoVistas.PintarVistas2D(compuestoSW, maqA.HLE.Ancho, maqA.HLE.Alto)
		composicionSWMs = float64(time.Since(instante).Microseconds()) / 1000
		colorPadre := maquina.ColorVista2D("UIView", 41)
		colorHijo := maquina.ColorVista2D("UILabel", 42)
		colorSalida := func(c [4]uint8) []int {
			return []int{int(c[0]), int(c[1]), int(c[2]), int(c[3])}
		}
		mismaMuestra := func(a, b []int) bool {
			if len(a) != len(b) {
				return false
			}
			for i := range a {
				if a[i] != b[i] {
					return false
				}
			}
			return true
		}
		ancho := maqB.HLE.Ancho
		muestraPadreGL := pixelRGBA(compuestoGL, ancho, 20, 20)
		muestraHijoGL := pixelRGBA(compuestoGL, ancho, 40, 35)
		muestraPadreSW := pixelRGBA(compuestoSW, ancho, 20, 20)
		muestraHijoSW := pixelRGBA(compuestoSW, ancho, 40, 35)
		fueraOriginal := pixelRGBA(ultGL.frame, ancho, 700, 900)
		fueraCompuesto := pixelRGBA(compuestoGL, ancho, 700, 900)
		conteoPadre := contarColorEnRect(compuestoGL, ancho, 4, 16, 120, 60, colorPadre)
		conteoHijo := contarColorEnRect(compuestoGL, ancho, 36, 30, 60, 30, colorHijo)
		conteoPadreSW := contarColorEnRect(compuestoSW, ancho, 4, 16, 120, 60, colorPadre)
		conteoHijoSW := contarColorEnRect(compuestoSW, ancho, 36, 30, 60, 30, colorHijo)
		vistasGL = map[string]interface{}{
			"metodo": "PintarVistas2D de una jerarquia sintetica UIView/UILabel sobre una copia del ultimo frame leido del canvas (ultima captura por chunk); coste de composicion cronometrado aparte del render y del readback, copia del frame fuera del crono; control identico sobre el ultimo frame software; sin tocar el canvas ni el producto",
			"frameOrigenWebGL": map[string]interface{}{
				"chunk": ultGL.chunk, "pasos": ultGL.pasos, "cuadros": ultGL.cuadros, "hash": ultGL.hash,
			},
			"frameOrigenSoftware": map[string]interface{}{
				"chunk": ultSW.chunk, "pasos": ultSW.pasos, "cuadros": ultSW.cuadros, "hash": ultSW.hash,
			},
			"vistaSintetica": map[string]interface{}{
				"padre": map[string]interface{}{"objeto": 41, "clase": "UIView", "rect": []float32{4, 16, 120, 60}},
				"hijo":  map[string]interface{}{"objeto": 42, "clase": "UILabel", "rect": []float32{36, 30, 60, 30}, "padre": 41},
			},
			"esperados": map[string]interface{}{
				"padre": colorSalida(colorPadre), "hijo": colorSalida(colorHijo),
			},
			"muestrasWebGL": map[string]interface{}{
				"padre_20_20":             muestraPadreGL,
				"hijo_40_35":              muestraHijoGL,
				"fuera_700_900_compuesto": fueraCompuesto,
				"fuera_700_900_original":  fueraOriginal,
			},
			"conteosWebGL": map[string]interface{}{
				"padre": conteoPadre, "padreEsperado": 5400,
				"hijo": conteoHijo, "hijoEsperado": 1800,
			},
			"fueraIntacto": mismaMuestra(fueraCompuesto, fueraOriginal),
			"zonasIgualesEnSoftwareCompuesto": mismaMuestra(muestraPadreGL, muestraPadreSW) &&
				mismaMuestra(muestraHijoGL, muestraHijoSW) &&
				conteoPadre == conteoPadreSW && conteoHijo == conteoHijoSW,
			"costeComposicionMs":         redondear(composicionMs),
			"costeComposicionSoftwareMs": redondear(composicionSWMs),
			"hashCompuestoWebGL":         fmt.Sprintf("%016X", hashDe(compuestoGL)),
			"hashCompuestoSoftware":      fmt.Sprintf("%016X", hashDe(compuestoSW)),
		}
	} else {
		vistasGL = map[string]interface{}{
			"error": fmt.Sprintf("sin capturas para componer: software=%d webgl=%d", len(capsSW), len(capsGL)),
		}
	}
	costes := map[string]interface{}{
		"presentarLotePreReadbackMsTotal": redondear(presentarMs),
		"readbackWebGLMsTotal":            redondear(readbackMs),
	}
	if total, ok := sw["msRenderTotal"].(float64); ok {
		costes["renderSoftwareMsTotal"] = total
	}
	if total, ok := gl["msRenderTotal"].(float64); ok {
		costes["renderWebGLMsTotal"] = total
	}
	if total, ok := gl["msRenderSinFinishTotal"].(float64); ok {
		costes["renderWebGLSinFinishMsTotal"] = total
	}
	if total, ok := gl["msTotalPresentacionMasReadback"].(float64); ok {
		costes["presentacionMasReadbackWebGLMsTotal"] = total
	}
	if vistasGL != nil {
		costes["composicionVistasWebGLMs"] = redondear(composicionMs)
		costes["composicionVistasSoftwareMs"] = redondear(composicionSWMs)
	}
	if len(capsGL) > 0 {
		costes["readbackWebGLMsPorCaptura"] = redondear(readbackMs / float64(len(capsGL)))
	}
	if len(tiemposB) > 0 {
		costes["readbackWebGLMsPorChunkNominal"] = redondear(readbackMs / float64(len(tiemposB)))
	}
	resultados["engine"] = map[string]interface{}{
		"seleccion":              "UsarBackendEnSesion opt-in (C9) solo en la corrida WebGL del arnés; defecto software intacto, sin llamante nuevo en producto",
		"chunks":                 chunksVentanaEngine,
		"pasosSoftware":          maqA.Pasos,
		"pasosWebGL":             maqB.Pasos,
		"pasosFinalesIguales":    maqA.Pasos == maqB.Pasos,
		"capturasSoftware":       listaCapturasEngine(capsSW),
		"capturasWebGL":          listaCapturasEngine(capsGL),
		"comparativasPorCaptura": comparativas,
		"costesSeparados":        costes,
	}
	if vistasGL != nil {
		resultados["vistasWebGL"] = vistasGL
	}
	return resultados
}

func hashesHex(hashes []uint64) []string {
	salida := make([]string, len(hashes))
	for i, h := range hashes {
		salida[i] = fmt.Sprintf("%016X", h)
	}
	return salida
}

func hashDe(datos []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(datos)
	return h.Sum64()
}

// --- C15: escena con profundidad declarada (?prof=1) ---
//
// escenaProfundidad construye dos triángulos grandes que se solapan y
// cuyo orden de envío está INVERTIDO respecto a su profundidad: el
// CERCA (rojo, z=0.2, W=1) se envía PRIMERO y el LEJOS (verde, z=0.6,
// W=2) se envía ÚLTIMO. Así:
//
//   - con orden de pintor (zDeOrdenC2, última primitiva con menor z)
//     gana el último enviado → VERDE en el solape;
//   - con z real (LESS sobre la z NDC declarada) gana el menor z →
//     ROJO en el solape, aunque se envió primero.
//
// La z es plana en los tres vértices de cada triángulo para que la
// interpolación perspectiva-correcta del software (1/W) y la z NDC del
// shader coincidan sin ambigüedad en el interior del solape; W distinto
// (1 frente a 2) declara profundidad real distinta sin alterar esa z.
// La geometría (un triángulo apuntando arriba y otro abajo) deja un
// solape amplio y centrado, de modo que la discriminación es grande y
// localizable en un solo píxel de muestra.
// banderaProfC14 activa la escena de profundidad solo con prof=1; a
// diferencia de un Contains, prof=0 o profile no la encienden.
func banderaProfC14(busqueda string) bool {
	for _, parte := range strings.Split(strings.TrimPrefix(busqueda, "?"), "&") {
		if parte == "prof=1" {
			return true
		}
	}
	return false
}

func escenaProfundidad() []maquina.TrianguloC2 {
	v := func(x, y, z, w float32) maquina.VerticeGL {
		return maquina.VerticeGL{X: x, Y: y, Z: z, W: w}
	}
	return []maquina.TrianguloC2{
		{ // CERCA: se envía primero; debe quedar DELANTE con z real.
			A: v(-0.9, -0.9, 0.2, 1), B: v(0.9, -0.9, 0.2, 1), C: v(0, 0.85, 0.2, 1),
			Color: [4]uint8{220, 60, 60, 255},
		},
		{ // LEJOS: se envía último; gana con pintor, pierde con z real.
			A: v(-0.9, 0.9, 0.6, 2), B: v(0.9, 0.9, 0.6, 2), C: v(0, -0.85, 0.6, 2),
			Color: [4]uint8{60, 200, 120, 255},
		},
	}
}

// ejecutarEscenaProfundidad corre la escena C15 en software (referencia
// con ConZ=true) y en WebGL2 (con la bandera ?z=1 de ablación), publica
// hash de ambas tramas, comparativa por captura y las banderas activas.
// El software es la referencia: declara profundidad en las dos pasadas,
// así que su hash es estable; lo que debe cambiar entre pasar sin
// banderas y con &z=1 es el hash WebGL y su comparativa contra esa
// referencia (pintor ≠ z real).
func ejecutarEscenaProfundidad(canvas js.Value, ablacion map[string]interface{}) map[string]interface{} {
	resultados := map[string]interface{}{
		"modo": "prof",
		"nota": "C15: dos triángulos solapados. Cerca=rojo z=0.2 W=1 enviado PRIMERO; lejos=verde z=0.6 W=2 enviado ÚLTIMO. Pintor→verde en el solape; z real→rojo. El software declara ConZ=true en ambas pasadas; el WebGL usa orden de pintor sin ?z=1 y z NDC con &z=1.",
	}
	escena := escenaProfundidad()

	estado := maquina.NuevoEstadoBackend(lienzoAncho, lienzoAlto)
	estado.DepthTest = true
	backendSW := maquina.NuevoBackendSoftware(estado)

	// Software (referencia): profundidad declarada de verdad.
	instSW := estado.InstantaneaBackend()
	instSW.ConZ = true
	estado.LimpiarBackend()
	for _, tri := range escena {
		estado.ColorActual = tri.Color
		backendSW.TrianguloPlano(instSW, tri.A, tri.B, tri.C)
	}
	tramaSW := append([]byte(nil), estado.Framebuffer[:lienzoAncho*lienzoAlto*4]...)
	centroX, centroY := lienzoAncho/2, lienzoAlto/2
	prof := map[string]interface{}{
		"conZ":           true,
		"depthTest":      estado.DepthTest,
		"conProfundidad": instSW.ConProfundidad,
		"software": map[string]interface{}{
			"hashFnv":      fmt.Sprintf("%016X", hashDe(tramaSW)),
			"centroSolape": pixelRGBA(tramaSW, lienzoAncho, centroX, centroY),
		},
	}

	backendGL, errGL := maquina.NuevoBackendWebGL2(canvas)
	if errGL != nil {
		prof["webgl2"] = map[string]interface{}{
			"disponible": false,
			"error":      errGL.Error(),
			"fallback":   "software (defecto)",
		}
		resultados["profundidad"] = prof
		resultados["ablacion"] = ablacion
		return resultados
	}
	backendGL.SetAblacionC14(ablacionBackend(ablacion))
	// El motor declara profundidad: ConZ=true y ConProfundidad=true del
	// estado; W!=0 en los seis vértices. La bandera ?z=1 decide si el
	// backend WebGL consume esa z declarada o cae al orden de pintor.
	instGL := estado.InstantaneaBackend()
	instGL.ConZ = true
	backendGL.Limpiar(estado.ColorLimpio)
	for _, tri := range escena {
		instGL.ColorActual = tri.Color
		backendGL.TrianguloPlano(instGL, tri.A, tri.B, tri.C)
	}
	backendGL.PresentarLote()
	pixelesGL := backendGL.LeerPixeles(lienzoAncho, lienzoAlto)
	comp := maquina.CompararTramasC2(tramaSW, pixelesGL, toleranciaPixeles)
	prof["webgl2"] = map[string]interface{}{
		"disponible":   true,
		"renderer":     backendGL.InformacionRenderizador(),
		"hashFnv":      fmt.Sprintf("%016X", hashDe(pixelesGL)),
		"centroSolape": pixelRGBA(pixelesGL, lienzoAncho, centroX, centroY),
	}
	prof["comparativa"] = mapaComparativa(comp)
	prof["banderas"] = map[string]interface{}{
		"prof":  true,
		"z":     banderaC14(ablacion, "z"),
		"blend": banderaC14(ablacion, "blend"),
		"cull":  banderaC14(ablacion, "cull"),
	}
	resultados["profundidad"] = prof
	resultados["ablacion"] = ablacion
	return resultados
}
