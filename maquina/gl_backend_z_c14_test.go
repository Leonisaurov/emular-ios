package maquina

import "testing"

// Estos tres tests son de lógica pura: SIN build tag, para que el gate
// nativo `go test -p 1 ./maquina` los ejecute de verdad (gl_backend_webgl.go
// sí lleva //go:build js && wasm y allí no corren). Simulan el depth test
// con la misma aritmética que el backend WebGL2, sin GPU.

// TestProfundidadDeclaradaC14 reproduce las guardas que el motor aplica
// antes de usar z: ConZ (DepthTest del frontend, gl.go:646,876), buffer
// de profundidad del tamaño correcto (ConProfundidad, gl_backend.go:126)
// y W!=0 en los tres vértices (gl.go:233).
func TestProfundidadDeclaradaC14(t *testing.T) {
	tri := []VerticeGL{
		{X: -0.5, Y: -0.5, Z: 0.2, W: 1},
		{X: 0.5, Y: -0.5, Z: 0.4, W: 2},
		{X: 0, Y: 0.5, Z: 0.6, W: 0.5},
	}
	inst := InstantaneaGL{ConZ: true, ConProfundidad: true}
	if !profundidadDeclaradaC14(inst, tri...) {
		t.Fatalf("ConZ y ConProfundidad con W>0 deben declarar profundidad")
	}
	// glDrawElements no consulta DepthTest (gl.go:876 usa usarReal):
	// sin ConZ el backend debe conservar el orden de pintor.
	sinConZ := inst
	sinConZ.ConZ = false
	if profundidadDeclaradaC14(sinConZ, tri...) {
		t.Fatalf("ConZ=false debe caer al fallback")
	}
	sinProf := inst
	sinProf.ConProfundidad = false
	if profundidadDeclaradaC14(sinProf, tri...) {
		t.Fatalf("ConProfundidad=false debe caer al fallback")
	}
	// Un solo W==0 desactiva la z para TODA la primitiva, como en
	// trianguloZ (gl.go:233-235).
	conW0 := append([]VerticeGL(nil), tri...)
	conW0[1].W = 0
	if profundidadDeclaradaC14(inst, conW0...) {
		t.Fatalf("W==0 en un vértice debe caer al fallback")
	}
	if !profundidadDeclaradaC14(inst, tri[0]) {
		t.Fatalf("un solo vértice con W>0 sí declara profundidad")
	}
}

// TestZEnvioC14 fija la convención de F1: X/Y/Z ya son NDC (gl.go:593-595,
// :854-858), así que se envían como (X,Y,z,1) y GL NO los vuelve a dividir.
// z_clip/w_clip debe ser la z NDC, nunca z/W.
func TestZEnvioC14(t *testing.T) {
	v := VerticeGL{X: 0.3, Y: -0.4, Z: 0.125, W: 4}
	for _, orden := range []uint32{0, 1, 999998, 999999, 2000000, 4294967295} {
		x, y, z, w := verticeClipC14(false, v, orden)
		if x != v.X || y != v.Y || z != zDeOrdenC2(orden) || w != 1 {
			t.Fatalf("fallback orden=%d: (x,y,z,w)=(%v,%v,%v,%v), esperado (%v,%v,%v,1)",
				orden, x, y, z, w, v.X, v.Y, zDeOrdenC2(orden))
		}
	}
	// Con z declarada, w_clip=1: ni doble división de X/Y ni de Z.
	x, y, z, w := verticeClipC14(true, v, 7)
	if x != v.X || y != v.Y || z != v.Z || w != 1 {
		t.Fatalf("declarado: (x,y,z,w)=(%v,%v,%v,%v), esperado (%v,%v,%v,1)",
			x, y, z, w, v.X, v.Y, v.Z)
	}
	depth := profundidadGLC14(z, w)
	esperado := float32(0.5)*v.Z + 0.5
	if depth != esperado {
		t.Fatalf("depth=(z_clip/w_clip+1)/2=%v, esperado %v (z NDC)", depth, esperado)
	}
	if profundidadGLC14(v.Z, v.W) == depth {
		t.Fatalf("se volvió a dividir por W: depth(z,W)=%v coincide con depth(z,1)",
			profundidadGLC14(v.Z, v.W))
	}
	// Monotonía de depthRange en z NDC.
	if profundidadGLC14(0.5, 1) <= profundidadGLC14(0.3, 1) {
		t.Fatalf("profundidadGLC14 no conserva el orden LESS en z NDC")
	}
}

// TestOrdenProfundidadC14LESS cubre el contraejemplo del crítico con W
// DISTINTOS: A(z=0.5,w=4) y B(z=0.3,w=1). El software compara z NDC
// (gl.go:366) y gana B; el mapeo corregido (z_clip/w_clip = z NDC) debe
// dar depth A=0.75, B=0.65 y ganar B también con LESS. Con el mapeo
// antiguo (z/w sobre z NDC) A daba 0,5625 y ganaba A.
func TestOrdenProfundidadC14LESS(t *testing.T) {
	envios := []struct {
		nombre string
		v      VerticeGL
	}{
		{"A z=0.5 w=4", VerticeGL{Z: 0.5, W: 4}},
		{"B z=0.3 w=1", VerticeGL{Z: 0.3, W: 1}},
	}
	// Referencia software: gana la menor z NDC, con independencia de W.
	ganadorSW := 0
	if envios[1].v.Z < envios[0].v.Z {
		ganadorSW = 1
	}
	depth := float32(1) // clear(DEPTH_BUFFER_BIT) con clearDepth(1)
	ultimo := -1
	profundidades := make([]float32, len(envios))
	for i, e := range envios {
		_, _, zClip, wClip := verticeClipC14(true, e.v, uint32(i))
		profundidades[i] = profundidadGLC14(zClip, wClip)
		if profundidades[i] < depth { // LESS
			depth, ultimo = profundidades[i], i
		}
	}
	if profundidades[0] != 0.75 || profundidades[1] < 0.649 || profundidades[1] > 0.651 {
		t.Fatalf("con W distintos depth=%v, esperados [0.75 ~0.65]", profundidades)
	}
	if ultimo != ganadorSW {
		t.Fatalf("LESS con ?z=1 gana %s (%d); software gana %s (%d)",
			envios[ultimo].nombre, ultimo, envios[ganadorSW].nombre, ganadorSW)
	}
	// Apagada: el último enviado gana (orden de pintor), z decreciente.
	depth, ultimo = 1, -1
	for i, e := range envios {
		_, _, zClip, wClip := verticeClipC14(false, e.v, uint32(i))
		d := profundidadGLC14(zClip, wClip)
		if d >= 1 {
			t.Fatalf("primera primitiva del fallback no pasaría LESS: depth=%v", d)
		}
		if d < depth {
			depth, ultimo = d, i
		}
	}
	if ultimo != 1 {
		t.Fatalf("con fallback gana el envío %d, esperado el 1 (último enviado)", ultimo)
	}
}
