package maquina

import "math"

// Transformaciones de matriz (C1): helpers puros column-major que
// usaba gl.go. Sin estado: el frontend (dyld.go) los aplica sobre
// EstadoHLE y el rasterizador no los necesita.

func finito32(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

func matrizIdentidad() [16]float32 {
	var m [16]float32
	for i := 0; i < 4; i++ {
		m[i*4+i] = 1
	}
	return m
}

// matrizProducto devuelve a*b en orden column-major, igual que OpenGL ES.
func matrizProducto(a, b [16]float32) [16]float32 {
	var r [16]float32
	for c := 0; c < 4; c++ {
		for f := 0; f < 4; f++ {
			var s float32
			for k := 0; k < 4; k++ {
				s += a[k*4+f] * b[c*4+k]
			}
			r[c*4+f] = s
		}
	}
	return r
}

func matrizTraslacion(x, y, z float32) [16]float32 {
	m := matrizIdentidad()
	m[12], m[13], m[14] = x, y, z
	return m
}

func matrizRotacionZ(grados float32) [16]float32 {
	m := matrizIdentidad()
	a := float64(grados) * math.Pi / 180
	c, s := float32(math.Cos(a)), float32(math.Sin(a))
	m[0], m[1], m[4], m[5] = c, s, -s, c
	return m
}

// matrizRotacion es glRotatef para un eje arbitrario (Rodrigues), en el mismo
// orden column-major que matrizRotacionZ.
func matrizRotacion(grados, x, y, z float32) [16]float32 {
	longitud := math.Sqrt(float64(x)*float64(x) + float64(y)*float64(y) + float64(z)*float64(z))
	if longitud == 0 {
		return matrizIdentidad()
	}
	x, y, z = x/float32(longitud), y/float32(longitud), z/float32(longitud)
	a := float64(grados) * math.Pi / 180
	c := float32(math.Cos(a))
	s := float32(math.Sin(a))
	t := 1 - c
	m := matrizIdentidad()
	m[0] = t*x*x + c
	m[1] = t*x*y + s*z
	m[2] = t*x*z - s*y
	m[4] = t*x*y - s*z
	m[5] = t*y*y + c
	m[6] = t*y*z + s*x
	m[8] = t*x*z + s*y
	m[9] = t*y*z - s*x
	m[10] = t*z*z + c
	return m
}

func matrizEscala(x, y, z float32) [16]float32 {
	m := matrizIdentidad()
	m[0], m[5], m[10] = x, y, z
	return m
}
