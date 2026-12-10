package maquina

// Mezcla de píxel del backend software (C1): factorMezcla y
// mezclarPixel aplican glBlendFunc vigente sobre un píxel RGBA.
// Un backend acelerado expresa el mismo factor en su pipeline.

// factorMezcla evalúa un factor de glBlendFunc para un canal.
func factorMezcla(enum uint32, src, dst [4]uint8, canal int) float32 {
	s := float32(src[canal]) / 255
	d := float32(dst[canal]) / 255
	sa := float32(src[3]) / 255
	da := float32(dst[3]) / 255
	switch enum {
	case 0x0: // GL_ZERO
		return 0
	case 0x1: // GL_ONE
		return 1
	case 0x300: // GL_SRC_COLOR
		return s
	case 0x301: // GL_ONE_MINUS_SRC_COLOR
		return 1 - s
	case 0x302: // GL_SRC_ALPHA
		return sa
	case 0x303: // GL_ONE_MINUS_SRC_ALPHA
		return 1 - sa
	case 0x304: // GL_DST_ALPHA
		return da
	case 0x305: // GL_ONE_MINUS_DST_ALPHA
		return 1 - da
	case 0x306: // GL_DST_COLOR
		return d
	case 0x307: // GL_ONE_MINUS_DST_COLOR
		return 1 - d
	case 0x308: // GL_SRC_ALPHA_SATURATE
		if canal == 3 {
			return 1
		}
		if sa < 1-da {
			return sa
		}
		return 1 - da
	}
	return 0
}

// mezclarPixel escribe src en dst aplicando la mezcla GL vigente.
func (e *EstadoHLE) mezclarPixel(dst []byte, src [4]uint8) {
	if !e.BlendActivo {
		dst[0], dst[1], dst[2], dst[3] = src[0], src[1], src[2], src[3]
		return
	}
	// Caminos rápidos para las combinaciones que usa la app, equivalentes al
	// bucle genérico pero sin un switch por canal: (SRC_ALPHA, ONE) y
	// (SRC_ALPHA, ONE_MINUS_SRC_ALPHA).
	if e.BlendSrc == 0x302 {
		sa := float32(src[3]) / 255
		switch e.BlendDst {
		case 0x1: // GL_ONE
			for k := 0; k < 4; k++ {
				v := float32(src[k])*sa + float32(dst[k])
				if v > 255 {
					v = 255
				}
				dst[k] = uint8(v + 0.5)
			}
			return
		case 0x303: // GL_ONE_MINUS_SRC_ALPHA
			inv := 1 - sa
			for k := 0; k < 4; k++ {
				v := float32(src[k])*sa + float32(dst[k])*inv
				if v > 255 {
					v = 255
				}
				dst[k] = uint8(v + 0.5)
			}
			return
		}
	}
	var d [4]uint8
	copy(d[:], dst[:4])
	for k := 0; k < 4; k++ {
		fs := factorMezcla(e.BlendSrc, src, d, k)
		fd := factorMezcla(e.BlendDst, src, d, k)
		v := float32(src[k])*fs + float32(d[k])*fd
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		dst[k] = uint8(v + 0.5)
	}
}
