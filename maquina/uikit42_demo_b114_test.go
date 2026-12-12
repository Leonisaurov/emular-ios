package maquina

import (
	"testing"
)

// cargarUIKit42B114 ejecuta la cuadragésima segunda escena web
// (web/demos/uikit42.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit42B114(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit42")); err != nil {
		t.Fatalf("cargar uikit42: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit42: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraRefreshB114 localiza los dos refresh reales de la
// demo por su rect disjunto. Rects (20,20,280,36) y
// (20,90,280,36); taps en el centro (160,38) y (160,108).
func estructuraRefreshB114(t *testing.T, m *Maquina) (refUno, refDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UIRefreshControl" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 36}:
			refUno = obj
		case [4]float32{20, 90, 280, 36}:
			refDos = obj
		default:
			t.Fatalf("refresh 0x%X rect=%v inesperado (esperados (20,20,280,36) y (20,90,280,36))", obj, v.Rect)
		}
	}
	if refUno == 0 || refDos == 0 || refUno == refDos {
		t.Fatalf("refresh uno=0x%X dos=0x%X, esperados dos objetos disjuntos", refUno, refDos)
	}
	return refUno, refDos
}

// tapRefreshDemoB114 hace began+ended en (x,y) cerrando el
// evento entre fases (sin candidato de gestos en esta
// superficie: el tap es genérico en ambos estados).
func tapRefreshDemoB114(t *testing.T, m *Maquina, x, y float32) {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, y)
	cerrarEventoPanB27(m)
}

// tituloRefreshB114 lee el título por el getter attributedTitle
// real (identidad del NSString fijado por la demo).
func tituloRefreshB114(t *testing.T, m *Maquina, obj uint32) string {
	t.Helper()
	ptr := tituloPtrB74(t, m, obj)
	if ptr == 0 {
		t.Fatal("attributedTitle=0, esperado el NSString fijado por la demo")
	}
	return m.claveDeObjeto(ptr)
}

// TestDemoUIKit42B114 ejecuta la cuadragésima segunda escena
// web: la demo crea por svc #7 la ventana y dos
// UIRefreshControl disjuntos ((20,20,280,36) y (20,90,280,36),
// estructura de la escena 23/B75) fijando en ambos el título
// «Actualizando» vía setAttributedTitle: (NSString de
// stringWithUTF8String:) y DESHABILITA el primero con
// setEnabled:0 DESPUÉS de fijar ambos títulos. Sin metodos:
// esta superficie no despacha IMPs para esta clase; la
// evidencia es el getter isRefreshing (y el título). Tras
// cargar (sin fijar UIActiva: la promoción V5 actúa en el
// primer toque): isEnabled/isRefreshing/título por getters de
// ambos objetos reales = false/false/«Actualizando» y
// true/false/«Actualizando»; (a) tap (160,38) + beginRefreshing
// sobre el DESHABILITADO ⇒ sin inicio (isRefreshing inalterado
// tras el intento), cadena normal observable (delta
// EventosBucle 0; tap genérico sin candidato en ambos estados,
// declarado); (b) tap (160,108) + beginRefreshing equivalente
// sobre el HABILITADO ⇒ isRefreshing exactamente true tras un
// begin (efecto exactamente-una-vez por getter, como en B113)
// y su configuración sigue (título por getter intacto).
func TestDemoUIKit42B114(t *testing.T) {
	m := cargarUIKit42B114(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	refUno, refDos := estructuraRefreshB114(t, m)
	if habilitadoRefrescoB113(t, m, refUno) {
		t.Fatal("isEnabled del primer refresh=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoRefrescoB113(t, m, refDos) {
		t.Fatal("isEnabled del segundo refresh=false, esperado true por defecto (valor cero)")
	}
	for _, par := range []struct {
		obj  uint32
		nome string
	}{{refUno, "uno"}, {refDos, "dos"}} {
		if refrescandoB74(t, m, par.obj) {
			t.Fatalf("isRefreshing inicial %s=true, esperado false (sin fijar por la demo)", par.nome)
		}
		if got := tituloRefreshB114(t, m, par.obj); got != "Actualizando" {
			t.Fatalf("título inicial %s=%q, esperado «Actualizando» fijado por la demo", par.nome, got)
		}
	}
	t.Logf("uikit42-demo: ventana=0x%X uno=0x%X off dos=0x%X on ambos=Actualizando/no-refrescando",
		ventana, refUno, refDos)

	// (a) Tap + begin sobre el deshabilitado: sin inicio,
	// cadena normal (delta 0).
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	tapRefreshDemoB114(t, m, 160, 38)
	if refrescandoB74(t, m, refUno) {
		t.Fatal("isRefreshing tras tap deshabilitado=true, esperado false inalterado")
	}
	enviarMensajeHLE(t, m, refUno, "beginRefreshing", 0, 0, 0)
	if m.EventoActivo {
		t.Fatal("beginRefreshing deshabilitado abrió evento (sin delegate modelado)")
	}
	if refrescandoB74(t, m, refUno) || m.HLE.Vistas[refUno].Refrescando {
		t.Fatal("beginRefreshing deshabilitado inició el refresco (getter/modelo)")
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

	// (b) Tap + begin sobre el habilitado: true exactamente una
	// vez, fijado por getter; su título sigue intacto.
	eventos1 := m.HLE.EventosBucle
	tapRefreshDemoB114(t, m, 160, 108)
	enviarMensajeHLE(t, m, refDos, "beginRefreshing", 0, 0, 0)
	if !refrescandoB74(t, m, refDos) || !m.HLE.Vistas[refDos].Refrescando {
		t.Fatal("beginRefreshing habilitado no inició (getter/modelo false, esperado true exacto)")
	}
	if got := tituloRefreshB114(t, m, refDos); got != "Actualizando" {
		t.Fatalf("título del habilitado tras begin=%q, esperado «Actualizando» intacto", got)
	}
	if refrescandoB74(t, m, refUno) {
		t.Fatal("estado del deshabilitado contaminado=true, esperado false intacto")
	}
	if got := tituloRefreshB114(t, m, refUno); got != "Actualizando" {
		t.Fatalf("título del deshabilitado contaminado=%q, esperado «Actualizando» intacto", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("habilitado: delta EventosBucle=%d, esperado 0 (sin dispatch modelado en esta superficie, declarado B113)", delta)
	}
	t.Logf("uikit42-taps: deshabilitado sin inicio tras tap/begin; habilitado true una vez con titulo intacto")
}
