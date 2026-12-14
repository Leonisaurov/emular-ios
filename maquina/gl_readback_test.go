package maquina

import (
	"bytes"
	"hash/fnv"
	"testing"
)

// backendReadbackFalso sustituye al canvas WebGL2 en tests nativos: entrega
// una trama fija por LeerPixeles y cuenta las lecturas. Implementa también
// BackendConPresentacion para registrar el fallback de presentarDatos cuando
// la longitud del readback no coincide con el framebuffer. Cumple BackendGL
// para poder fijarse con UsarBackendEnSesion; el defecto software no
// implementa BackendConReadback, así que estos tests no pueden alterar la
// ruta por defecto.
type backendReadbackFalso struct {
	lecturas       int
	presentaciones int
	trama          []byte
}

var _ BackendConReadback = (*backendReadbackFalso)(nil)
var _ BackendConPresentacion = (*backendReadbackFalso)(nil)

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
func (b *backendReadbackFalso) PresentarLote() { b.presentaciones++ }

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

// El fallback del orquestador (maquina/gl.go:926-932): si el readback llega
// con otra longitud, no se puede volcar; se presenta el lote por el hook
// histórico para no dejar el cuadro sin presentar, y se conserva el cuadro
// software ya medido en vez de mezclar bytes de tamaño ajeno.
func TestPresentarDatosReadbackTamanoDistintoFallbackPresentarLote(t *testing.T) {
	e, falso := estadoConReadback(t) // framebuffer 4x2x4 = 32 bytes

	malos := bytes.Repeat([]byte{90, 91, 92, 93}, 4) // 16 bytes: longitud distinta
	falso.trama = malos
	patron := bytes.Repeat([]byte{200, 10, 30, 255}, 8)
	copy(e.Framebuffer, patron)
	e.medirTrama(e.Framebuffer, e.ColorLimpio)
	hashAntes, pixelesAntes := e.TramaHash, e.Pixeles
	e.tramaPendiente = true // el camino normal de readback lo limpiaría

	e.presentarDatos(e.Framebuffer)

	// (a) El hook histórico se usa exactamente una vez.
	if falso.presentaciones != 1 {
		t.Fatalf("PresentarLote llamado %d veces, esperado 1", falso.presentaciones)
	}
	if falso.lecturas != 1 {
		t.Fatalf("Lecturas = %d, esperada 1 para detectar el desajuste", falso.lecturas)
	}
	// (b) Los bytes del readback no se copian: el framebuffer sigue con su
	// patrón y lo presentado (Pixeles>0) es ese cuadro software, no el
	// volcado de tamaño ajeno.
	if !bytes.Equal(e.Framebuffer, patron) {
		t.Fatalf("el framebuffer se tocó con el readback: %v", e.Framebuffer)
	}
	if !bytes.Equal(e.UltimoFramebuffer, patron) {
		t.Fatalf("UltimoFramebuffer = %v, esperado el cuadro software %v", e.UltimoFramebuffer, patron)
	}
	if bytes.Contains(e.UltimoFramebuffer, malos) {
		t.Fatalf("se copiaron bytes del readback de longitud distinta: %v", e.UltimoFramebuffer)
	}
	// (c) No se entró en el camino normal: no se re-derivaron métricas
	// desde los bytes leídos ni se limpió la marca de cuadro pendiente.
	if e.TramaHash != hashAntes || e.Pixeles != pixelesAntes {
		t.Fatalf("readback re-derivó métricas: hash %x→%x, pixeles %d→%d",
			hashAntes, e.TramaHash, pixelesAntes, e.Pixeles)
	}
	if !e.tramaPendiente {
		t.Fatal("el camino normal de readback limpió tramaPendiente en el fallback")
	}
}

// Caso contrario: con la longitud correcta se vuelca una vez y no se usa
// el hook PresentarLote (LeerPixeles ya descargó y sincronizó el lote).
func TestPresentarDatosReadbackTamanoCorrectoNoLlamaPresentarLote(t *testing.T) {
	e, falso := estadoConReadback(t)
	e.tramaPendiente = true

	e.presentarDatos(e.Framebuffer)

	if falso.lecturas != 1 {
		t.Fatalf("Lecturas = %d, esperada 1", falso.lecturas)
	}
	if falso.presentaciones != 0 {
		t.Fatalf("PresentarLote llamado %d veces con longitud correcta, esperado 0", falso.presentaciones)
	}
	quiere := VoltearVerticalC2(falso.trama, 4, 2)
	if !bytes.Equal(e.UltimoFramebuffer, quiere) {
		t.Fatalf("UltimoFramebuffer = %v, esperado %v", e.UltimoFramebuffer, quiere)
	}
	if e.tramaPendiente {
		t.Fatal("el camino normal de readback debió limpiar tramaPendiente")
	}
}
