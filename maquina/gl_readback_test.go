package maquina

import (
	"bytes"
	"hash/fnv"
	"testing"
)

// backendReadbackFalso sustituye al canvas WebGL2 en tests nativos: entrega
// una trama fija por LeerPixeles y cuenta las lecturas. Cumple BackendGL para
// poder fijarse con UsarBackendEnSesion; el defecto software no implementa
// BackendConReadback, así que estos tests no pueden alterar la ruta por defecto.
type backendReadbackFalso struct {
	lecturas int
	trama    []byte
}

func (b *backendReadbackFalso) Nombre() string                                          { return "readback-falso" }
func (b *backendReadbackFalso) Punto(_ InstantaneaGL, _ VerticeGL)                      {}
func (b *backendReadbackFalso) TrianguloPlano(_ InstantaneaGL, _, _, _ VerticeGL)       {}
func (b *backendReadbackFalso) TrianguloTexturizado(_ InstantaneaGL, _, _, _ VerticeGL) {}
func (b *backendReadbackFalso) LeerPixeles(ancho, alto int) []byte {
	b.lecturas++
	salida := make([]byte, len(b.trama))
	copy(salida, b.trama)
	return salida
}

// tramaReadbackFalso devuelve 4x2 píxeles RGBA: la fila 0 (abajo en
// readPixels) es roja y la fila 1 (arriba) es verde. Tras voltear a
// orientación UI, la fila 0 debe ser verde.
func tramaReadbackFalso(ancho, alto int) []byte {
	datos := make([]byte, ancho*alto*4)
	for x := 0; x < ancho; x++ {
		i := x * 4
		datos[i], datos[i+1], datos[i+2], datos[i+3] = 255, 0, 0, 255
		j := (ancho + x) * 4
		datos[j], datos[j+1], datos[j+2], datos[j+3] = 0, 255, 0, 255
	}
	return datos
}

func estadoConReadback(t *testing.T) (*EstadoHLE, *backendReadbackFalso) {
	t.Helper()
	const ancho, alto = 4, 2
	estado := nuevoEstadoHLE()
	e := &estado
	e.ConfigurarPantalla(ancho, alto)
	e.Framebuffer = e.Framebuffer[:ancho*alto*4]
	falso := &backendReadbackFalso{trama: tramaReadbackFalso(ancho, alto)}
	e.UsarBackendEnSesion(falso)
	if !e.UsaReadback() {
		t.Fatal("la sesión con backend de readback debe reportar UsaReadback=true")
	}
	return e, falso
}

func TestPresentarDatosReadbackVolcaUltimoFramebuffer(t *testing.T) {
	e, falso := estadoConReadback(t)
	// El framebuffer software se deja con un patrón ajeno: en la ruta
	// GL no debe filtrarse en lo presentado.
	for i := range e.Framebuffer {
		e.Framebuffer[i] = 0x11
	}
	e.presentarDatos(e.Framebuffer)

	if falso.lecturas != 1 {
		t.Fatalf("Lecturas = %d, esperada 1", falso.lecturas)
	}
	quiere := VoltearVerticalC2(falso.trama, 4, 2)
	if !bytes.Equal(e.UltimoFramebuffer, quiere) {
		t.Fatalf("UltimoFramebuffer = %v, esperado %v", e.UltimoFramebuffer, quiere)
	}
	if e.UltimoFramebuffer[0] != 0 || e.UltimoFramebuffer[1] != 255 {
		t.Fatalf("fila 0 presentada = %v, esperada verde (fila 0 arriba)", e.UltimoFramebuffer[:4])
	}
	if e.Pixeles <= 0 || e.UltimosPixeles != e.Pixeles {
		t.Fatalf("métricas del cuadro leído: Pixeles=%d UltimosPixeles=%d", e.Pixeles, e.UltimosPixeles)
	}
	h := fnv.New64a()
	_, _ = h.Write(quiere)
	if e.TramaHash != h.Sum64() || e.UltimoTramaHash != e.TramaHash {
		t.Fatalf("hash presentado %x / %x, esperado %x", e.UltimoTramaHash, e.TramaHash, h.Sum64())
	}
}

func TestSincronizarTramaReadbackSinCuadroSucio(t *testing.T) {
	e, falso := estadoConReadback(t)
	// Sin glDrawArrays ni tramaPendiente: el canvas GL sí puede tener
	// contenido, así que la consulta de trama debe volcarlo igualmente.
	e.tramaSucia = false
	e.tramaPendiente = false
	e.SincronizarTrama()
	if falso.lecturas != 1 {
		t.Fatalf("Lecturas = %d, esperada 1 sin framebuffer sucio", falso.lecturas)
	}
	if !bytes.Equal(e.UltimoFramebuffer, VoltearVerticalC2(falso.trama, 4, 2)) {
		t.Fatal("SincronizarTrama no volcó el readback sin cuadro sucio")
	}
	e.SincronizarTrama()
	if falso.lecturas != 2 {
		t.Fatalf("Lecturas = %d, esperadas 2 tras dos consultas", falso.lecturas)
	}
}

func TestDefectoSoftwareSinReadback(t *testing.T) {
	estado := nuevoEstadoHLE()
	e := &estado
	e.ConfigurarPantalla(4, 2)
	e.Framebuffer = e.Framebuffer[:4*2*4]
	if _, ok := e.backendGL().(*BackendSoftware); !ok {
		t.Fatal("sin selección el backend debe ser software")
	}
	if e.UsaReadback() {
		t.Fatal("el backend software no debe activar el camino de readback")
	}
	patron := bytes.Repeat([]byte{200, 10, 30, 255}, 8)
	copy(e.Framebuffer, patron)
	// SincronizarTrama mide el cuadro pendiente antes de presentarlo;
	// aquí se reproduce esa medición y la presentación directa.
	e.medirTrama(e.Framebuffer, e.ColorLimpio)
	e.presentarDatos(e.Framebuffer)
	if !bytes.Equal(e.UltimoFramebuffer, patron) {
		t.Fatalf("la ruta software dejó de copiar el framebuffer: %v", e.UltimoFramebuffer)
	}
}

func TestReadbackEntregaVistasElCuadroLeido(t *testing.T) {
	e, falso := estadoConReadback(t)
	original := pintarVistas2D
	defer func() { pintarVistas2D = original }()
	var entregado []byte
	pintarVistas2D = func(_ *EstadoHLE, datos []byte, _ JerarquiaVistas) {
		entregado = append([]byte(nil), datos...)
	}
	e.Vistas[5] = &VistaUI{Clase: "UIView", Rect: [4]float32{0, 0, 4, 2}}
	e.presentarDatos(e.Framebuffer)

	quiere := VoltearVerticalC2(falso.trama, 4, 2)
	if !bytes.Equal(entregado, quiere) {
		t.Fatalf("el gancho de vistas recibió %v, esperado el readback %v", entregado, quiere)
	}
	if !bytes.Equal(e.UltimoFramebuffer, quiere) {
		t.Fatal("el volcado final no coincide con lo entregado al pintor de vistas")
	}
}
