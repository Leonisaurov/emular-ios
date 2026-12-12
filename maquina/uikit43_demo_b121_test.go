package maquina

import (
	"testing"
)

// cargarUIKit43B121 ejecuta la cuadragésima tercera escena web
// (web/demos/uikit43.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit43B121(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit43")); err != nil {
		t.Fatalf("cargar uikit43: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit43: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraIndicadoresB121 localiza los dos indicadores reales
// de la demo por su rect disjunto. Rects (20,20,80,80) y
// (20,120,80,80); taps en el centro (60,60) y (60,160).
func estructuraIndicadoresB121(t *testing.T, m *Maquina) (indUno, indDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UIActivityIndicatorView" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 80, 80}:
			indUno = obj
		case [4]float32{20, 120, 80, 80}:
			indDos = obj
		default:
			t.Fatalf("indicador 0x%X rect=%v inesperado (esperados (20,20,80,80) y (20,120,80,80))", obj, v.Rect)
		}
	}
	if indUno == 0 || indDos == 0 || indUno == indDos {
		t.Fatalf("indicadores uno=0x%X dos=0x%X, esperados dos objetos disjuntos", indUno, indDos)
	}
	return indUno, indDos
}

// tapIndicadorDemoB121 hace began+ended en (x,y) cerrando el
// evento entre fases (sin candidato de gestos en esta
// superficie: el tap es genérico en ambos estados).
func tapIndicadorDemoB121(t *testing.T, m *Maquina, x, y float32) {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, y)
	cerrarEventoPanB27(m)
}

// TestDemoUIKit43B121 ejecuta la cuadragésima tercera escena
// web: la demo crea por svc #7 la ventana y dos
// UIActivityIndicatorView disjuntos ((20,20,80,80) y
// (20,120,80,80), estructura standalone hija de ventana que el
// HLE ya monta desde código demo —B53 no tuvo escena web
// propia, declarado—) fijando en ambos
// setHidesWhenStopped:1 (superficie B53/B120) y DESHABILITA el
// primero con setEnabled:0 DESPUÉS de fijar ambas
// configuraciones (en B120 la configuración sigue
// deshabilitado, verificado en el modelo; la escena fija
// primero por orden, declarado). Sin metodos: esta superficie
// no despacha IMPs para esta clase; la evidencia es el getter
// isAnimating (y hidesWhenStopped). Tras cargar (sin fijar
// UIActiva: la promoción V5 actúa en el primer toque):
// isEnabled/isAnimating/hidesWhenStopped por getters svc #7 de
// ambos objetos reales = false/false/true y true/false/true;
// (a) tap (60,60) + startAnimating + setAnimating:1 sobre el
// DESHABILITADO ⇒ sin animación tras CADA intento
// (isAnimating inalterado), cadena normal observable (delta
// EventosBucle 0; tap genérico sin candidato en ambos estados,
// declarado); (b) tap (60,160) + startAnimating equivalente
// sobre el HABILITADO ⇒ isAnimating exactamente true tras un
// inicio (efecto exactamente-una-vez por getter, como en
// B120) con su hidesWhenStopped intacto.
func TestDemoUIKit43B121(t *testing.T) {
	m := cargarUIKit43B121(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	indUno, indDos := estructuraIndicadoresB121(t, m)
	if habilitadoIndicadorB120(t, m, indUno) {
		t.Fatal("isEnabled del primer indicador=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoIndicadorB120(t, m, indDos) {
		t.Fatal("isEnabled del segundo indicador=false, esperado true por defecto (valor cero)")
	}
	for _, par := range []struct {
		obj  uint32
		nome string
	}{{indUno, "uno"}, {indDos, "dos"}} {
		if animandoB53(t, m, par.obj) {
			t.Fatalf("isAnimating inicial %s=true, esperado false (sin fijar por la demo)", par.nome)
		}
		if !ocultaAlPararB53(t, m, par.obj) {
			t.Fatalf("hidesWhenStopped inicial %s=false, esperado true (defecto propio al crear, fijado por la demo)", par.nome)
		}
	}
	t.Logf("uikit43-demo: ventana=0x%X uno=0x%X off dos=0x%X on ambos=ocultan/no-animando",
		ventana, indUno, indDos)

	// (a) Tap + inicios sobre el deshabilitado: sin animación
	// tras CADA intento, cadena normal (delta 0).
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	tapIndicadorDemoB121(t, m, 60, 60)
	if animandoB53(t, m, indUno) {
		t.Fatal("isAnimating tras tap deshabilitado=true, esperado false inalterado")
	}
	enviarMensajeHLE(t, m, indUno, "startAnimating", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("startAnimating deshabilitado abrió evento (sin delegate modelado)")
	}
	if animandoB53(t, m, indUno) || m.HLE.Vistas[indUno].Animando {
		t.Fatal("startAnimating deshabilitado inició la animación (getter/modelo)")
	}
	enviarMensajeHLE(t, m, indUno, "setAnimating:", 1, 0, 0)
	if animandoB53(t, m, indUno) {
		t.Fatal("setAnimating:1 deshabilitado inició la animación (getter true)")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("operaciones deshabilitadas dejaron marcas=%q, esperado ninguna", m.Mensajes)
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("deshabilitado: delta EventosBucle=%d, esperado 0 sin dispatch", delta)
	}
	if got := m.ToquesEntregados; got <= entregados0 {
		t.Fatalf("cadena normal: ToquesEntregados=%d, esperado > %d (el tap siguió su camino)", got, entregados0)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}

	// (b) Tap + inicio sobre el habilitado: true exactamente una
	// vez, fijado por getter; su configuración sigue intacta.
	eventos1 := m.HLE.EventosBucle
	tapIndicadorDemoB121(t, m, 60, 160)
	enviarMensajeHLE(t, m, indDos, "startAnimating", 0, 0, 0)
	if !animandoB53(t, m, indDos) || !m.HLE.Vistas[indDos].Animando {
		t.Fatal("startAnimating habilitado no inició (getter/modelo false, esperado true exacto)")
	}
	if !ocultaAlPararB53(t, m, indDos) {
		t.Fatal("hidesWhenStopped del habilitado contaminado=false, esperado true intacto")
	}
	if animandoB53(t, m, indUno) {
		t.Fatal("estado del deshabilitado contaminado=true, esperado false intacto")
	}
	if !ocultaAlPararB53(t, m, indUno) {
		t.Fatal("hidesWhenStopped del deshabilitado contaminado=false, esperado true intacto")
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("habilitado: delta EventosBucle=%d, esperado 0 (sin dispatch modelado en esta superficie, declarado B120)", delta)
	}
	t.Logf("uikit43-taps: deshabilitado sin animacion tras tap/inicios; habilitado true una vez con oculta intacto")
}
