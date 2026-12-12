package maquina

import (
	"testing"
)

// cargarUIKit44B122 ejecuta la cuadragésima cuarta escena web
// (web/demos/uikit44.json, generada por cmd/genbin) por la
// MISMA vía de carga que la web (loader JSON -> Ejecutar), sin
// montar HLE a mano.
func cargarUIKit44B122(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit44")); err != nil {
		t.Fatalf("cargar uikit44: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit44: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraProgresosB122 localiza los dos progress reales de
// la demo por su rect disjunto. Rects (20,20,280,20) y
// (20,70,280,20) —el primero es el de la escena 11/B52—; taps
// en el centro (160,30) y (160,80).
func estructuraProgresosB122(t *testing.T, m *Maquina) (progUno, progDos uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	for obj, v := range m.HLE.Vistas {
		if v.Clase != "UIProgressView" || v.Padre != ventana {
			continue
		}
		switch v.Rect {
		case [4]float32{20, 20, 280, 20}:
			progUno = obj
		case [4]float32{20, 70, 280, 20}:
			progDos = obj
		default:
			t.Fatalf("progress 0x%X rect=%v inesperado (esperados (20,20,280,20) y (20,70,280,20))", obj, v.Rect)
		}
	}
	if progUno == 0 || progDos == 0 || progUno == progDos {
		t.Fatalf("progress uno=0x%X dos=0x%X, esperados dos objetos disjuntos", progUno, progDos)
	}
	return progUno, progDos
}

// tapProgresoDemoB122 hace began+ended en (x,y) cerrando el
// evento entre fases (sin candidato de gestos en esta
// superficie: el tap es genérico en ambos estados).
func tapProgresoDemoB122(t *testing.T, m *Maquina, x, y float32) {
	t.Helper()
	enviarPanB27(t, m, "began", x, y)
	cerrarEventoPanB27(m)
	enviarPanB27(t, m, "ended", x, y)
	cerrarEventoPanB27(m)
}

// TestDemoUIKit44B122 ejecuta la cuadragésima cuarta escena
// web: la demo crea por svc #7 la ventana y dos
// UIProgressView disjuntos ((20,20,280,20) y (20,70,280,20),
// estructura y primer frame de la escena 11/B52) fijando en
// ambos progreso 0.25 SOLO con setProgress:animated:
// (superficie B51/B119: float en r2 con clamp [0,1], animated
// ignorado) y DESHABILITA el primero con setEnabled:0 DESPUÉS
// de fijar ambos progresos — orden obligado declarado
// (deshabilitar antes bloquearía el propio setter por la
// guarda B119 y el getter leería el defecto 0). Sin metodos:
// esta superficie no despacha IMPs para esta clase; la
// evidencia es el getter progress. Tras cargar (sin fijar
// UIActiva: la promoción V5 actúa en el primer toque):
// isEnabled/progress por getters svc #7 de ambos objetos
// reales (localizados por rect disjunto) = false/0,25 y
// true/0,25 —el valor se lee tras deshabilitar el primero:
// el orden fijar→deshabilitar queda fijado por el getter—;
// (a) tap (160,30) + setProgress:animated: a 0.75 y a 2.0
// sobre el DESHABILITADO ⇒ sin mutación tras CADA intento
// (getter inalterado 0,25, ni clamp), cadena normal observable
// (delta EventosBucle 0; tap genérico sin candidato en ambos
// estados, declarado); (b) tap (160,80) + setters equivalentes
// sobre el HABILITADO ⇒ progreso exactamente 1,0 tras 2.0
// (clamp) y exactamente 0,5 tras el siguiente setter (efecto
// exactamente-una-vez por getter, como en B119).
func TestDemoUIKit44B122(t *testing.T) {
	m := cargarUIKit44B122(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	progUno, progDos := estructuraProgresosB122(t, m)
	if habilitadoProgresoB119(t, m, progUno) {
		t.Fatal("isEnabled del primer progress=true, esperado false fijado por la demo (setEnabled:0)")
	}
	if !habilitadoProgresoB119(t, m, progDos) {
		t.Fatal("isEnabled del segundo progress=false, esperado true por defecto (valor cero)")
	}
	if got := progresoB51(t, m, progUno); got != 0.25 {
		t.Fatalf("progreso inicial uno=%v, esperado 0,25 fijado por la demo (leído tras deshabilitar)", got)
	}
	if got := progresoB51(t, m, progDos); got != 0.25 {
		t.Fatalf("progreso inicial dos=%v, esperado 0,25 fijado por la demo", got)
	}
	t.Logf("uikit44-demo: ventana=0x%X uno=0x%X off dos=0x%X on ambos=0.25",
		ventana, progUno, progDos)

	// (a) Tap + setters sobre el deshabilitado: sin mutación
	// tras CADA intento, cadena normal (delta 0).
	entregados0 := m.ToquesEntregados
	eventos0 := m.HLE.EventosBucle
	tapProgresoDemoB122(t, m, 160, 30)
	if got := progresoB51(t, m, progUno); got != 0.25 {
		t.Fatalf("progreso tras tap deshabilitado=%v, esperado 0,25 inalterado", got)
	}
	fijarProgresoB51(t, m, progUno, 0.75, 1)
	if m.EventoActivo {
		t.Fatal("setter deshabilitado abrió evento (sin delegate modelado)")
	}
	if got := progresoB51(t, m, progUno); got != 0.25 {
		t.Fatalf("progreso tras setter deshabilitado=%v, esperado 0,25 sin mutación", got)
	}
	fijarProgresoB51(t, m, progUno, 2.0, 1)
	if got := progresoB51(t, m, progUno); got != 0.25 {
		t.Fatalf("progreso tras setter 2.0 deshabilitado=%v, esperado 0,25 sin mutación (ni clamp)", got)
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

	// (b) Tap + setters sobre el habilitado: valores exactos
	// tras cada setter, clamp incluido, una vez por setter.
	eventos1 := m.HLE.EventosBucle
	tapProgresoDemoB122(t, m, 160, 80)
	fijarProgresoB51(t, m, progDos, 2.0, 1)
	if got := progresoB51(t, m, progDos); got != 1.0 {
		t.Fatalf("progreso tras setter 2.0 habilitado=%v, esperado 1,0 exacto (clamp, una sola fijación)", got)
	}
	fijarProgresoB51(t, m, progDos, 0.5, 0)
	if got := progresoB51(t, m, progDos); got != 0.5 {
		t.Fatalf("progreso tras setter 0.5 habilitado=%v, esperado 0,5 exacto (una sola fijación)", got)
	}
	if got := progresoB51(t, m, progUno); got != 0.25 {
		t.Fatalf("progreso del deshabilitado contaminado=%v, esperado 0,25 intacto", got)
	}
	if delta := m.HLE.EventosBucle - eventos1; delta != 0 {
		t.Fatalf("habilitado: delta EventosBucle=%d, esperado 0 (sin dispatch modelado en esta superficie, declarado B119)", delta)
	}
	t.Logf("uikit44-taps: deshabilitado sin mutacion tras tap/setters; habilitado 1.0 por clamp y 0.5 exactos una vez")
}
