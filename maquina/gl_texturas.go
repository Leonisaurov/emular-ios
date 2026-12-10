package maquina

import (
	"fmt"
	"math"
	"os"

	"nucleo/core"
)

// Texturas del invitado (C1): subida normalizada a RGBA
// (guardarTextura) y muestreo bilineal del frontend para
// diagnóstico (texturaDe). El muestreo por píxel del rasterizado
// texturizado sigue en gl.go (trianguloTexturizadoZ).

// guardarTextura copia una textura subida por la app y la deja en RGBA. La app
// la sube con glTexSubImage2D desde el búfer que llenó su decodificador, con
// formato GL_RGB (3 componentes), GL_BGR, GL_RGBA o GL_BGRA; se normaliza aquí
// en lugar de en cada muestreo.
func (e *EstadoHLE) guardarTextura(ancho, alto, formato, pixeles uint32, memoria *core.MemoriaPlana) {
	if ancho == 0 || alto == 0 || ancho > 4096 || alto > 4096 || pixeles == 0 {
		return
	}
	componentes := uint32(4)
	switch formato {
	case 0x1907, 0x1909: // GL_RGB / GL_BGR
		componentes = 3
	case 0x1908, 0x190A: // GL_RGBA / GL_BGRA
		componentes = 4
	case 0x1903, 0x1906: // GL_RED / GL_ALPHA
		componentes = 1
	}
	total := ancho * alto * componentes
	if uint64(pixeles)+uint64(total) > uint64(memoria.Tamano()) || total > 16<<20 {
		return
	}
	origen := memoria.Rango(pixeles, total)
	if origen == nil {
		return
	}
	rgba := make([]byte, ancho*alto*4)
	for i := uint32(0); i < ancho*alto; i++ {
		d := i * 4
		switch {
		case formato == 0x1909: // BGR
			rgba[d], rgba[d+1], rgba[d+2], rgba[d+3] = origen[i*3+2], origen[i*3+1], origen[i*3], 255
		case componentes == 3:
			rgba[d], rgba[d+1], rgba[d+2], rgba[d+3] = origen[i*3], origen[i*3+1], origen[i*3+2], 255
		case formato == 0x190A: // BGRA
			rgba[d], rgba[d+1], rgba[d+2], rgba[d+3] = origen[i*4+2], origen[i*4+1], origen[i*4], origen[i*4+3]
		case componentes == 4:
			copy(rgba[d:d+4], origen[i*4:i*4+4])
		default: // un componente: gris
			v := origen[i]
			rgba[d], rgba[d+1], rgba[d+2], rgba[d+3] = v, v, v, 255
		}
	}
	if depurarGL {
		fmt.Fprintf(os.Stderr, "TEXTURA id=0x%X %dx%d formato=0x%X\n", e.TexturaActiva, ancho, alto, formato)
	}
	if e.TexturaActiva == 1 {
		var muestra []byte
		for i := 0; i < 16 && i < len(origen); i++ {
			muestra = append(muestra, origen[i])
		}
		nz := 0
		for _, b := range origen {
			if b != 0 {
				nz++
			}
		}
		fmt.Fprintf(os.Stderr, "TEX1 fmt=0x%X comp=%d %dx%d origen=%v rgba0=%v noCeros=%d/%d\n",
			formato, componentes, ancho, alto, muestra, rgba[:4], nz, len(origen))
	}
	e.Texturas[e.TexturaActiva] = rgba
	e.TexturaAncho[e.TexturaActiva] = ancho
	e.TexturaAlto[e.TexturaActiva] = alto
	// Volcado opcional del atlas a disco para analizarlo fuera del emulador.
	if dir := os.Getenv("IOS_DUMP_TEX_FILE"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			ruta := fmt.Sprintf("%s/tex-%d-%dx%d.rgba", dir, e.TexturaActiva, ancho, alto)
			if err := os.WriteFile(ruta, rgba, 0o644); err == nil {
				fmt.Fprintf(os.Stderr, "TEXDUMP id=0x%X %dx%d -> %s\n", e.TexturaActiva, ancho, alto, ruta)
			}
		}
	}
}

// texturaDe muestrea la textura activa con repetición y filtro bilineal, el
// estado que deja la app con glTexParameteri.
func (e *EstadoHLE) texturaDe(u, v float32) ([4]uint8, bool) {
	datos := e.Texturas[e.TexturaActiva]
	ancho, alto := e.TexturaAncho[e.TexturaActiva], e.TexturaAlto[e.TexturaActiva]
	if len(datos) == 0 || ancho == 0 || alto == 0 {
		return [4]uint8{}, false
	}
	tx := u*float32(ancho) - 0.5
	ty := v*float32(alto) - 0.5
	x0 := int(math.Floor(float64(tx)))
	y0 := int(math.Floor(float64(ty)))
	fx := tx - float32(x0)
	fy := ty - float32(y0)
	envolver := func(x, y int) int {
		x %= int(ancho)
		if x < 0 {
			x += int(ancho)
		}
		y %= int(alto)
		if y < 0 {
			y += int(alto)
		}
		return (y*int(ancho) + x) * 4
	}
	i00 := envolver(x0, y0)
	i10 := envolver(x0+1, y0)
	i01 := envolver(x0, y0+1)
	i11 := envolver(x0+1, y0+1)
	var c [4]uint8
	for k := 0; k < 4; k++ {
		a := float32(datos[i00+k])*(1-fx) + float32(datos[i10+k])*fx
		b := float32(datos[i01+k])*(1-fx) + float32(datos[i11+k])*fx
		c[k] = uint8(a*(1-fy) + b*fy)
	}
	return c, true
}
