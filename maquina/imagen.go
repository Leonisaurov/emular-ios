package maquina

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
)

// Imagen2D es una imagen decodificada en RGBA (B18). La produce
// decodificarPNG desde NSData o desde un recurso del bundle resuelto
// con recursoPara (el mismo camino que fopen: los Recursos del IPA).
type Imagen2D struct {
	Ancho   int
	Alto    int
	Pixeles []byte // RGBA, filas desde arriba, Ancho*Alto*4
}

// decodificarPNG decodifica PNG con la stdlib (image/png) a RGBA.
// Dimensiones absurdas (>4096 por eje o >16M píxeles) se rechazan con
// error declarado, sin éxito silencioso.
func decodificarPNG(datos []byte) (*Imagen2D, error) {
	// E9: validar el IHDR antes de decodificar. png.Decode reserva el mapa
	// completo usando las dimensiones declaradas (un IHDR de 20000x20000
	// pediría ~1,6 GiB) antes de leer IDAT; DecodeConfig sólo lee la
	// cabecera y permite rechazarlo sin reservar ese mapa.
	cfg, err := png.DecodeConfig(bytes.NewReader(datos))
	if err != nil {
		return nil, err
	}
	if !dimensionesPNGValidas(cfg.Width, cfg.Height) {
		return nil, fmt.Errorf("PNG de %dx%d fuera de límites", cfg.Width, cfg.Height)
	}
	img, err := png.Decode(bytes.NewReader(datos))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	ancho, alto := b.Dx(), b.Dy()
	if !dimensionesPNGValidas(ancho, alto) {
		return nil, fmt.Errorf("PNG de %dx%d fuera de límites", ancho, alto)
	}
	pixeles := make([]byte, ancho*alto*4)
	for y := 0; y < alto; y++ {
		for x := 0; x < ancho; x++ {
			c := color.RGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
			i := (y*ancho + x) * 4
			pixeles[i], pixeles[i+1], pixeles[i+2], pixeles[i+3] = c.R, c.G, c.B, c.A
		}
	}
	return &Imagen2D{Ancho: ancho, Alto: alto, Pixeles: pixeles}, nil
}

// dimensionesPNGValidas aplica los mismos límites a la cabecera y al mapa
// decodificado. El producto se calcula en uint64 para no desbordar en wasm32.
func dimensionesPNGValidas(ancho, alto int) bool {
	return ancho > 0 && alto > 0 && ancho <= 4096 && alto <= 4096 &&
		uint64(ancho)*uint64(alto) <= 1<<24
}

// nuevaImagenHLE registra una UIImage decodificada y devuelve su objeto.
func (e *EstadoHLE) nuevaImagenHLE(img *Imagen2D) uint32 {
	if e.Imagenes == nil {
		e.Imagenes = make(map[uint32]*Imagen2D)
	}
	objeto := e.SiguienteObj
	e.SiguienteObj += 0x10
	e.Imagenes[objeto] = img
	e.Instancias[objeto] = "UIImage"
	return objeto
}

// nuevosDatosHLE registra un NSData copiado de memoria emulada.
func (e *EstadoHLE) nuevosDatosHLE(datos []byte) uint32 {
	if e.DatosND == nil {
		e.DatosND = make(map[uint32][]byte)
	}
	objeto := e.SiguienteObj
	e.SiguienteObj += 0x10
	copia := append([]byte(nil), datos...)
	e.DatosND[objeto] = copia
	e.Instancias[objeto] = "NSData"
	return objeto
}
