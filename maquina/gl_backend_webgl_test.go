package maquina

import "testing"

// TestEscenaC2Reproducible: la escena es determinista y mezcla rutas.
func TestEscenaC2Reproducible(t *testing.T) {
	a := EscenaC2(300)
	b := EscenaC2(300)
	if len(a) != 300 || len(b) != 300 {
		t.Fatalf("longitud = %d/%d, esperada 300", len(a), len(b))
	}
	planos, texturizados := 0, 0
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("triángulo %d no reproducible: %+v frente a %+v", i, a[i], b[i])
		}
		if a[i].Texturizado {
			texturizados++
		} else {
			planos++
		}
	}
	if planos == 0 || texturizados == 0 {
		t.Fatalf("escena sin ambas rutas: planos=%d texturizados=%d", planos, texturizados)
	}
	// Primer triángulo: el grande plano de fondo.
	if a[0].Texturizado || a[0].A.X != -1 || a[0].C.Y != 1 {
		t.Fatalf("triángulo base inesperado: %+v", a[0])
	}
}

// TestTexturaC2 determinista 8x8.
func TestTexturaC2(t *testing.T) {
	datos, ancho, alto := TexturaC2()
	if ancho != 8 || alto != 8 || len(datos) != 8*8*4 {
		t.Fatalf("textura %dx%d (%d bytes)", ancho, alto, len(datos))
	}
	if datos[0] != 0 || datos[1] != 80 || datos[2] != 160 || datos[3] != 255 {
		t.Fatalf("primer texel = %v, esperado [0 80 160 255]", datos[:4])
	}
}

// TestZDeOrdenC2Acotado fija la cota de la profundidad de pintor: en
// [0,1] siempre, decreciente, 0 exacto desde la primitiva 1.000.000
// (índice 999999) y saturado después (nunca fuera de clip).
func TestZDeOrdenC2Acotado(t *testing.T) {
	if zDeOrdenC2(0) != 1-1e-6 {
		t.Fatalf("z(0)=%v, esperado %v", zDeOrdenC2(0), 1-1e-6)
	}
	if zDeOrdenC2(999998) <= 0 {
		t.Fatalf("z(999998)=%v, aún debe ser >0", zDeOrdenC2(999998))
	}
	if zDeOrdenC2(999999) != 0 {
		t.Fatalf("z(999999)=%v, esperado 0 exacto (primitiva 1.000.000)", zDeOrdenC2(999999))
	}
	anterior := zDeOrdenC2(0)
	for _, o := range []uint32{1, 10, 1000, 500000, 999999, 1000000, 2000000, 4000000000, 4294967295} {
		z := zDeOrdenC2(o)
		if z < 0 || z > 1 {
			t.Fatalf("z(%d)=%v fuera de [0,1]", o, z)
		}
		if z > anterior {
			t.Fatalf("z no monótona en %d: %v > %v", o, z, anterior)
		}
		anterior = z
	}
	if zDeOrdenC2(2000000) != 0 {
		t.Fatalf("saturación: z(2000000)=%v, esperado 0", zDeOrdenC2(2000000))
	}
	// MaxUint32: o+1 envolvería a 0 sin la saturación previa; debe dar
	// 0 como el resto de la zona saturada (monotonía intacta).
	if zDeOrdenC2(4294967295) != 0 {
		t.Fatalf("z(MaxUint32)=%v, esperado 0 (sin envoltura de o+1)", zDeOrdenC2(4294967295))
	}
}

// TestCompararTramasC2 con valores conocidos: un píxel exacto y otro a
// distancia 8 en un canal.
func TestCompararTramasC2(t *testing.T) {
	a := []byte{10, 20, 30, 255, 100, 100, 100, 255}
	b := []byte{10, 20, 30, 255, 108, 100, 100, 255}
	r := CompararTramasC2(a, b, 8)
	if r.Pixeles != 2 || r.Exactos != 1 || r.DentroTolerancia != 2 || r.Discrepantes != 0 {
		t.Fatalf("comparativa tol=8: %+v", r)
	}
	if r.DiferenciaMaxima != 8 || r.DiferenciaMedia != 1 {
		t.Fatalf("diferencias: max=%d media=%v, esperadas 8 y 1", r.DiferenciaMaxima, r.DiferenciaMedia)
	}
	r4 := CompararTramasC2(a, b, 4)
	if r4.Discrepantes != 1 || r4.Porcentaje(r4.Discrepantes) != 50 {
		t.Fatalf("comparativa tol=4: %+v (%v%%)", r4, r4.Porcentaje(r4.Discrepantes))
	}
	// Histograma C3: cubo 0 = exacto, cubo 2 = dif. 8 (5–16).
	if r.Histograma[0] != 1 || r.Histograma[2] != 1 {
		t.Fatalf("histograma = %v, esperado [1 0 1 0 0 0 0]", r.Histograma)
	}
	if r.P50 != 0 || r.P90 != 8 || r.P99 != 8 {
		t.Fatalf("percentiles = %d/%d/%d, esperados 0/8/8", r.P50, r.P90, r.P99)
	}
}

// TestCacheTexturaC2: identidad nueva resube; mutación in-place no (es
// el límite documentado: hace falta Invalidar, explícito).
func TestCacheTexturaC2(t *testing.T) {
	datos := []byte{1, 2, 3, 255}
	inst := InstantaneaGL{TexturaID: 7, TexturaAncho: 1, TexturaAlto: 1, DatosTextura: datos}
	var c CacheTexturaC2
	if !c.DebeSubir(inst) {
		t.Fatalf("primera vez debe subir")
	}
	c.Registrar(inst)
	if c.DebeSubir(inst) {
		t.Fatalf("misma identidad no debe resubir")
	}
	datos[0] = 99 // mutación in-place: misma identidad
	if c.DebeSubir(inst) {
		t.Fatalf("la identidad no detecta mutación in-place (documentado)")
	}
	c.Invalidar()
	if !c.DebeSubir(inst) {
		t.Fatalf("tras Invalidar debe resubir")
	}
	c.Registrar(inst)
	otra := InstantaneaGL{TexturaID: 7, TexturaAncho: 1, TexturaAlto: 1, DatosTextura: []byte{5, 6, 7, 255}}
	if !c.DebeSubir(otra) {
		t.Fatalf("buffer nuevo (TexSubImage con otro slice) debe resubir")
	}
	if c.DebeSubir(InstantaneaGL{}) {
		t.Fatalf("sin datos no hay subida")
	}
}

// TestVoltearVerticalC2 invierte el orden de filas.
func TestVoltearVerticalC2(t *testing.T) {
	src := []byte{1, 1, 1, 255, 2, 2, 2, 255, 3, 3, 3, 255, 4, 4, 4, 255}
	dst := VoltearVerticalC2(src, 2, 2)
	esperado := []byte{3, 3, 3, 255, 4, 4, 4, 255, 1, 1, 1, 255, 2, 2, 2, 255}
	for i := range esperado {
		if dst[i] != esperado[i] {
			t.Fatalf("volteo: %v, esperado %v", dst, esperado)
		}
	}
}

// TestNuevoEstadoBackend: lienzo exacto, limpio y repetible.
func TestNuevoEstadoBackend(t *testing.T) {
	e := NuevoEstadoBackend(16, 8)
	if len(e.Framebuffer) != 16*8*4 {
		t.Fatalf("framebuffer = %d bytes, esperados %d", len(e.Framebuffer), 16*8*4)
	}
	for i := 0; i < 4; i++ {
		if e.Framebuffer[i] != e.ColorLimpio[i] {
			t.Fatalf("no limpio: %v frente a %v", e.Framebuffer[:4], e.ColorLimpio)
		}
	}
	if len(e.Profundidad) != 16*8 {
		t.Fatalf("profundidad = %d, esperada %d", len(e.Profundidad), 16*8)
	}
	e.Framebuffer[0] = 99
	e.LimpiarBackend()
	if e.Framebuffer[0] != e.ColorLimpio[0] {
		t.Fatalf("LimpiarBackend no restauró el color de limpieza")
	}
	inst := e.InstantaneaBackend()
	if inst.Ancho != 16 || inst.Alto != 8 {
		t.Fatalf("instantánea = %dx%d", inst.Ancho, inst.Alto)
	}
}

// TestAblacionC14CeroEsBase: sin banderas todo queda a false; ese es el
// valor con el que el backend WebGL2 no añade ninguna llamada GL.
func TestAblacionC14CeroEsBase(t *testing.T) {
	var a AblacionC14
	if a.Blend || a.Cull || a.Z {
		t.Fatalf("AblacionC14{} = %+v, esperado todo false", a)
	}
}

// TestFactorGLC14TodosLosPares recorre los once factores que el motor
// declara en gl_mezcla.go:13-43 como fuente y como destino (11×11 pares):
// todos son ya el GLenum que WebGL2 espera y deben pasar intactos.
func TestFactorGLC14TodosLosPares(t *testing.T) {
	factores := []uint32{
		factorC14Cero, factorC14Uno, factorC14ColorFuente,
		factorC14UnoMenosColorFuente, factorC14AlfaFuente,
		factorC14UnoMenosAlfaFuente, factorC14AlfaDestino,
		factorC14UnoMenosAlfaDestino, factorC14ColorDestino,
		factorC14UnoMenosColorDestino, factorC14AlfaFuenteSaturada,
	}
	if len(factores) != 11 {
		t.Fatalf("factores declarados = %d, esperados 11", len(factores))
	}
	for _, src := range factores {
		if got := factorGLC14(src); got != src {
			t.Fatalf("src 0x%x → 0x%x, esperado 0x%x", src, got, src)
		}
		for _, dst := range factores {
			if got := factorGLC14(dst); got != dst {
				t.Fatalf("dst 0x%x (par 0x%x) → 0x%x, esperado 0x%x", dst, src, got, dst)
			}
		}
	}
	// Pares que la app usa en la práctica (gl_mezcla.go:52-77).
	for _, par := range [][2]uint32{{0x302, 0x303}, {0x302, 0x1}, {0x1, 0x0}} {
		if got := factorGLC14(par[0]); got != par[0] {
			t.Fatalf("par %v: src → 0x%x", par, got)
		}
		if got := factorGLC14(par[1]); got != par[1] {
			t.Fatalf("par %v: dst → 0x%x", par, got)
		}
	}
}

// TestFactorGLC14NoSoportadosCaenADeclarado: un enum que el motor no
// interpreta debe caer a GL_ZERO (0x0), que SÍ está declarado en
// gl_mezcla.go:14-16, y no a un cero silencioso sin significado.
func TestFactorGLC14NoSoportadosCaenADeclarado(t *testing.T) {
	for _, enum := range []uint32{0x2, 0x2ff, 0x309, 0x500, 0x8001, 0x8003, 0xffffffff} {
		if got := factorGLC14(enum); got != factorC14Cero {
			t.Fatalf("enum no soportado 0x%x → 0x%x, esperado GL_ZERO 0x0", enum, got)
		}
	}
	src := [4]uint8{200, 180, 160, 255}
	dst := [4]uint8{100, 90, 80, 128}
	for canal := 0; canal < 4; canal++ {
		if v := factorMezcla(factorC14Cero, src, dst, canal); v != 0 {
			t.Fatalf("GL_ZERO no es un modo declarado en canal %d: factor=%v", canal, v)
		}
	}
}

// areaOrientadaC14 es el área con signo (cross) del triángulo en NDC.
// pixNDC (gl.go:186-189) es una transformación afín con factor positivo,
// así que el signo del cross en píxeles coincide con este.
func areaOrientadaC14(a, b, c VerticeGL) float32 {
	return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)
}

// esCaraTraseraGLC14 simula la regla de WebGL2 que el backend fija con
// frontFace/cullFace: front es cross>0 con GL_CCW y cross<0 con GL_CW
// (window coords, fila 0 abajo); cullFace decide qué se descarta. Es
// solo del test: el backend real delega esta decisión al contexto GL.
func esCaraTraseraGLC14(cross float32, estado estadoCullC14) bool {
	if !estado.activo {
		return false
	}
	front := cross > 0
	if estado.front == c14GLCW {
		front = cross < 0
	}
	switch estado.modo {
	case c14GLFrontBack:
		return true
	case c14GLFront:
		return front
	default:
		return !front
	}
}

// TestMapaCullC14EnumsYGuarda fija los tres hechos del mapeo: el motor
// etiqueta 0x900 como CCW (frameworks.go:30) pero su esCaraTrasera lo
// trata como cross<0 (gl.go:1066-1068), que es GL_CW en WebGL; el modo
// pasa intacto; y la guarda Proyeccion00 > 0.05 desactiva el recorte.
func TestMapaCullC14EnumsYGuarda(t *testing.T) {
	e := NuevoEstadoBackend(64, 64)
	e.CullActivo = true
	e.Proyeccion[0] = 1
	casos := []struct {
		cara, modo uint32
		front      uint32
	}{
		{0x900, 0x405, c14GLCW},
		{0x901, 0x405, c14GLCCW},
		{0x900, 0x404, c14GLCW},
		{0x900, 0x408, c14GLCW},
		{0x0, 0x405, c14GLCCW}, // no declarado: esCaraTrasera usa cross>0
	}
	for _, tc := range casos {
		e.CaraFrontal, e.CullModo = tc.cara, tc.modo
		got := mapaCullC14(e.InstantaneaBackend(), false)
		if !got.activo || got.front != tc.front {
			t.Fatalf("cara 0x%x modo 0x%x → %+v, esperado activo con front 0x%x",
				tc.cara, tc.modo, got, tc.front)
		}
		esperadoModo := uint32(c14GLBack)
		if tc.modo == 0x404 {
			esperadoModo = c14GLFront
		}
		if tc.modo == 0x408 {
			esperadoModo = c14GLFrontBack
		}
		if got.modo != esperadoModo {
			t.Fatalf("cara 0x%x modo 0x%x → modo 0x%x, esperado 0x%x",
				tc.cara, tc.modo, got.modo, esperadoModo)
		}
	}
	// La inversión de filas cambia el signo del área y, con él, el
	// frontFace que debe fijarse para seguir recortando igual.
	e.CaraFrontal, e.CullModo = 0x900, 0x405
	invertido := mapaCullC14(e.InstantaneaBackend(), true)
	if !invertido.activo || invertido.front != c14GLCCW {
		t.Fatalf("fila 0 arriba con cara 0x900 → %+v, esperado front 0x%x", invertido, c14GLCCW)
	}
	e.CaraFrontal = 0x901
	invertido = mapaCullC14(e.InstantaneaBackend(), true)
	if invertido.front != c14GLCW {
		t.Fatalf("fila 0 arriba con cara 0x901 → %+v, esperado front 0x%x", invertido, c14GLCW)
	}
	// Guarda del pase 2D / cull desactivado (gl.go:1061).
	e.CaraFrontal, e.CullModo, e.Proyeccion[0] = 0x900, 0x404, 0.05
	if got := mapaCullC14(e.InstantaneaBackend(), false); got.activo {
		t.Fatalf("Proyeccion00=0.05 debe desactivar cull: %+v", got)
	}
	e.Proyeccion[0] = 1
	e.CullActivo = false
	if got := mapaCullC14(e.InstantaneaBackend(), false); got.activo {
		t.Fatalf("CullActivo=false debe desactivar cull: %+v", got)
	}
}

// TestMapaCullC14ConcuerdaConMotor compara, triángulo a triángulo, la
// decisión real del motor (esCaraTrasera sobre coordenadas de pixNDC)
// contra la decisión que toma WebGL con el estado devuelto por el
// mapa. Cubre las tres orientaciones y todas las combinaciones de
// cara/modo/guarda.
func TestMapaCullC14ConcuerdaConMotor(t *testing.T) {
	const ancho, alto = 64, 64
	tris := [][3]VerticeGL{
		{{X: -0.5, Y: -0.5}, {X: 0.5, Y: -0.5}, {X: 0, Y: 0.5}},  // cross>0
		{{X: -0.5, Y: -0.5}, {X: 0, Y: 0.5}, {X: 0.5, Y: -0.5}},  // cross<0
		{{X: -0.5, Y: -0.5}, {X: 0, Y: -0.5}, {X: 0.5, Y: -0.5}}, // cross=0
	}
	pruebas := 0
	for _, activo := range []bool{false, true} {
		for _, cara := range []uint32{0x900, 0x901, 0x0} {
			for _, modo := range []uint32{0x404, 0x405, 0x408, 0x123} {
				for _, proy := range []float32{0, 0.05, 0.06, 1} {
					e := NuevoEstadoBackend(ancho, alto)
					e.CullActivo, e.CaraFrontal, e.CullModo = activo, cara, modo
					e.Proyeccion[0] = proy
					inst := e.InstantaneaBackend()
					estado := mapaCullC14(inst, false)
					for _, tri := range tris {
						x0, y0 := e.pixNDC(tri[0].X, tri[0].Y)
						x1, y1 := e.pixNDC(tri[1].X, tri[1].Y)
						x2, y2 := e.pixNDC(tri[2].X, tri[2].Y)
						esperado := e.esCaraTrasera(float32(x0), float32(y0),
							float32(x1), float32(y1), float32(x2), float32(y2))
						got := esCaraTraseraGLC14(areaOrientadaC14(tri[0], tri[1], tri[2]), estado)
						if got != esperado {
							t.Fatalf("activo=%v cara=0x%x modo=0x%x proy=%v cross=%v: motor=%v GL=%v (estado %+v)",
								activo, cara, modo, proy, areaOrientadaC14(tri[0], tri[1], tri[2]),
								esperado, got, estado)
						}
						pruebas++
					}
				}
			}
		}
	}
	if pruebas != 2*3*4*4*3 {
		t.Fatalf("combinaciones probadas = %d, esperadas %d", pruebas, 2*3*4*4*3)
	}
}

// TestMapaCullC14InversionDeFilas comprueba el riesgo documentado en el
// plan §3: quien numere la fila 0 arriba entrega a GL un cross con el
// signo invertido, aunque el motor decide siempre sobre y hacia arriba
// (pixNDC, gl.go:186-189). El mapeo con filasInvertidas=true debe
// compensar ese signo y dar la misma decisión que el motor.
func TestMapaCullC14InversionDeFilas(t *testing.T) {
	const ancho, alto = 64, 64
	// La escena de C2 empieza con este triángulo (common.go:50-55),
	// y su reverso: cross>0 y cross<0 en NDC.
	tris := [][3]VerticeGL{
		{{X: -1, Y: -1}, {X: 1, Y: -1}, {X: 0, Y: 1}},
		{{X: -1, Y: -1}, {X: 0, Y: 1}, {X: 1, Y: -1}},
	}
	for _, tri := range tris {
		cross := areaOrientadaC14(tri[0], tri[1], tri[2])
		if cross == 0 {
			t.Fatalf("triángulo degenerado en la prueba de inversión: %+v", tri)
		}
		for _, cara := range []uint32{0x900, 0x901} {
			for _, modo := range []uint32{0x404, 0x405} {
				e := NuevoEstadoBackend(ancho, alto)
				e.CullActivo, e.CaraFrontal, e.CullModo = true, cara, modo
				e.Proyeccion[0] = 1
				inst := e.InstantaneaBackend()
				estado := mapaCullC14(inst, true)
				x0, y0 := e.pixNDC(tri[0].X, tri[0].Y)
				x1, y1 := e.pixNDC(tri[1].X, tri[1].Y)
				x2, y2 := e.pixNDC(tri[2].X, tri[2].Y)
				esperado := e.esCaraTrasera(float32(x0), float32(y0),
					float32(x1), float32(y1), float32(x2), float32(y2))
				// Con fila 0 arriba el productor entrega a GL -cross.
				got := esCaraTraseraGLC14(-cross, estado)
				if got != esperado {
					t.Fatalf("cross=%v cara=0x%x modo=0x%x filas invertidas: motor=%v GL=%v (estado %+v)",
						cross, cara, modo, esperado, got, estado)
				}
			}
		}
	}
}
