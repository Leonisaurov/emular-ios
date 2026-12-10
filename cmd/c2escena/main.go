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
	"syscall/js"
	"time"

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
		return append([]byte(nil), estado.Framebuffer[:lienzoAncho*lienzoAlto*4]...)
	}
	renderSoftware := func() []byte { return renderSoftwareLista(escena) }

	// Calentamiento no contado (mismo procedimiento en ambos lados).
	for i := 0; i < 3; i++ {
		renderSoftware()
	}
	tramaSW := renderSoftware()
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
			backendGL.Sincronizar()
		}
		renderWebGL := func() { renderWebGLLista(escena) }
		for i := 0; i < 3; i++ {
			renderWebGL()
		}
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
	resultados["metodo"] = "misma escena y lienzo; 3 cuadros de calentamiento no contados; " +
		"30 cuadros medidos por backend; WebGL sincroniza (finish) dentro de cada cuadro"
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
	}
}

func redondear(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func medirSoftware(render func() []byte, resultados map[string]interface{}) {
	instante := time.Now()
	for i := 0; i < cuadrosMedidos; i++ {
		render()
	}
	ms := float64(time.Since(instante).Microseconds()) / 1000 / cuadrosMedidos
	sw := resultados["software"].(map[string]interface{})
	sw["msPorCuadro"] = redondear(ms)
	sw["fps"] = redondear(1000 / ms)
	sw["cuadrosMedidos"] = cuadrosMedidos
}

func medirWebGL(backend *maquina.BackendWebGL2, render func(), resultados map[string]interface{}) {
	instante := time.Now()
	for i := 0; i < cuadrosMedidos; i++ {
		render()
	}
	ms := float64(time.Since(instante).Microseconds()) / 1000 / cuadrosMedidos
	gl := resultados["webgl2"].(map[string]interface{})
	gl["msPorCuadro"] = redondear(ms)
	gl["fps"] = redondear(1000 / ms)
	gl["cuadrosMedidos"] = cuadrosMedidos
}
