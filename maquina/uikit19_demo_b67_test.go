package maquina

import (
	"testing"
)

// cargarUIKit19B67 ejecuta la decimonovena escena web
// (web/demos/uikit19.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano.
func cargarUIKit19B67(t *testing.T) *Maquina {
	t.Helper()
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit19")); err != nil {
		t.Fatalf("cargar uikit19: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit19: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}
	return m
}

// estructuraPaginaB67 localiza el page control de la demo (sin
// fijar nada a mano) y devuelve su IMP de valueChanged registrado.
func estructuraPaginaB67(t *testing.T, m *Maquina) (obj uint32, impPagina uint32) {
	t.Helper()
	ventana := m.HLE.Ventana
	if ventana == 0 || !m.HLE.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", ventana, m.HLE.VentanaVisible)
	}
	var vista VistaPlana
	encontrada := false
	for _, v := range m.HLE.InstantaneaVistas().Vistas {
		t.Logf("uikit19-vista: clase=%q rect=%v paginas=%d actual=%d", v.Clase, v.Rect, v.Paginas, v.PaginaActual)
		if v.Clase == "UIPageControl" {
			vista, encontrada = v, true
		}
	}
	if !encontrada {
		t.Fatal("la demo no creó el UIPageControl")
	}
	obj = vista.Objeto
	if vista.Rect != [4]float32{20, 20, 200, 36} || vista.Padre != ventana {
		t.Fatalf("pagecontrol rect=%v padre=0x%X, esperado (20,20,200,36) de 0x%X",
			vista.Rect, vista.Padre, ventana)
	}
	if vista.Paginas != 5 || vista.PaginaActual != 2 {
		t.Fatalf("contrato paginas=%d actual=%d, esperado 5/2 fijados por la demo", vista.Paginas, vista.PaginaActual)
	}
	modelo := m.HLE.Vistas[obj]
	if modelo.SliderTarget == 0 || modelo.SliderAccion != "paginaCambiada:" {
		t.Fatalf("target/acción=%d/%q, esperado el DelegadoPagina/paginaCambiada: de la demo",
			modelo.SliderTarget, modelo.SliderAccion)
	}
	if got := m.HLE.Instancias[modelo.SliderTarget]; got != "DelegadoPagina" {
		t.Fatalf("clase del target = %q, esperado DelegadoPagina", got)
	}
	if modelo.SliderEvento != 4096 {
		t.Fatalf("máscara de eventos=%d, esperado 4096 (valueChanged) fijada por la demo", modelo.SliderEvento)
	}
	impPagina = m.HLE.Metodos["DelegadoPagina"]["paginaCambiada:"]
	if impPagina == 0 {
		t.Fatal("el IMP paginaCambiada: no está registrado en DelegadoPagina")
	}
	return obj, impPagina
}

func actualB67(t *testing.T, m *Maquina, obj uint32) int {
	t.Helper()
	enviarMensajeHLE(t, m, obj, "currentPage", 0, 0, 0)
	return int(int32(m.Registros.R[0]))
}

// leerCurrentB67 avanza dentro del IMP real hasta justo tras el
// svc #7 del getter currentPage (IMP+0x10), devuelve la página
// leída DENTRO del callback y drena el resto del IMP.
func leerCurrentB67(t *testing.T, m *Maquina, impPagina uint32, fase string) int {
	t.Helper()
	if m.Registros.R[15] != impPagina {
		t.Fatalf("%s: PC=0x%X, esperado el IMP de la demo 0x%X", fase, m.Registros.R[15], impPagina)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impPagina+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impPagina+0x10 {
		t.Fatalf("%s: el IMP no alcanzó el retorno del getter currentPage (PC=0x%X)", fase, m.Registros.R[15])
	}
	actual := int(int32(m.Registros.R[0]))
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatalf("%s: el IMP no retornó (evento sigue activo)", fase)
	}
	return actual
}

// TestDemoUIKit19B67 ejecuta la decimonovena escena web: la demo
// crea por svc #7 la ventana y un UIPageControl (20,20,200,36),
// fija 5 páginas y la página actual 2 por mensajes y suscribe un
// target real a valueChanged ANTES de fijar la página (semántica
// B66). Tras cargar (sin fijar UIActiva: la promoción V5 actúa en
// el primer toque) y enviar desde el test:
//
//	(a) tap en la mitad derecha ⇒ +1 con valueChanged despachado y
//	    currentPage leída DENTRO del IMP (getter currentPage vía
//	    svc #7 durante el callback; PC = IMP+0x10), marca
//	    «PAGINA»; tap en la izquierda ⇒ −1 igualmente;
//	(b) controles negativos en carga fresca: con la página en un
//	    extremo, toque hacia fuera ⇒ sin cambio ni dispatch, y
//	    ended fuera del rect en X ⇒ sin mutación ni dispatch
//	    (guarda B66-condiciones). currentPage se asevera por
//	    getter svc #7 tras cada gesto, no solo por la marca.
func TestDemoUIKit19B67(t *testing.T) {
	m := cargarUIKit19B67(t)
	ventana := m.HLE.Ventana
	if m.HLE.UIActiva || m.HLE.VistaObjeto != 0 {
		t.Fatalf("precondición ruta demo: UIActiva=%v VistaObjeto=0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	obj, impPagina := estructuraPaginaB67(t, m)
	enviarMensajeHLE(t, m, obj, "numberOfPages", 0, 0, 0)
	if m.Registros.R[0] != 5 {
		t.Fatalf("getter numberOfPages=%d, esperado 5", m.Registros.R[0])
	}
	if got := actualB67(t, m, obj); got != 2 {
		t.Fatalf("getter currentPage=%d, esperado 2 fijado por la demo", got)
	}
	// El setCurrentPage: programático de la propia demo (con el
	// target ya suscrito) no disparó nada al cargar.
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas tras cargar=%q, esperado ninguna (setCurrentPage: nunca dispara)", m.Mensajes)
	}
	t.Logf("uikit19-modelo: 5 páginas/página 2 de la demo y target suscrito sin disparar al cargar")

	// (a) Tap derecha: +1 con currentPage leída dentro del IMP.
	enviarPanB27(t, m, "began", 180, 30)
	enviarPanB27(t, m, "ended", 180, 30)
	if got := leerCurrentB67(t, m, impPagina, "tap derecha"); got != 3 {
		t.Fatalf("tap derecha: currentPage en callback=%d, esperado 3", got)
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "PAGINA" {
		t.Fatalf("marcas tras tap derecha=%q, esperado [PAGINA]", m.Mensajes)
	}
	if got := actualB67(t, m, obj); got != 3 {
		t.Fatalf("getter tras tap derecha currentPage=%d, esperado 3", got)
	}
	if !m.HLE.UIActiva || m.HLE.VistaObjeto != ventana {
		t.Fatalf("la promoción V5 no fijó UIActiva/VistaObjeto: %v/0x%X",
			m.HLE.UIActiva, m.HLE.VistaObjeto)
	}
	t.Logf("uikit19-pagina: tap derecha +1 con currentPage=3 leída en callback")

	// Tap izquierda: −1 igualmente.
	enviarPanB27(t, m, "began", 60, 30)
	enviarPanB27(t, m, "ended", 60, 30)
	if got := leerCurrentB67(t, m, impPagina, "tap izquierda"); got != 2 {
		t.Fatalf("tap izquierda: currentPage en callback=%d, esperado 2", got)
	}
	if got := actualB67(t, m, obj); got != 2 {
		t.Fatalf("getter tras tap izquierda currentPage=%d, esperado 2", got)
	}
	if len(m.Mensajes) != 2 {
		t.Fatalf("marcas tras tap izquierda=%q, esperado 2", m.Mensajes)
	}
	t.Logf("uikit19-pagina: tap izquierda −1 con currentPage=2 leída en callback")

	// (b) Negativos en carga fresca: extremo sin envolver y ended fuera en X.
	m2 := cargarUIKit19B67(t)
	obj2, impPagina2 := estructuraPaginaB67(t, m2)
	enviarMensajeHLE(t, m2, obj2, "setCurrentPage:", 4, 0, 0) // extremo derecho (programático: sin dispatch)
	if m2.Registros.R[15] == impPagina2 || m2.EventoActivo {
		t.Fatalf("setCurrentPage: programático disparó: PC=0x%X evento=%v", m2.Registros.R[15], m2.EventoActivo)
	}
	enviarPanB27(t, m2, "began", 180, 30)
	enviarPanB27(t, m2, "ended", 180, 30)
	if m2.Registros.R[15] == impPagina2 {
		t.Fatal("tap derecha en el extremo disparó valueChanged")
	}
	cerrarEventoPanB27(m2)
	if got := actualB67(t, m2, obj2); got != 4 {
		t.Fatalf("extremo derecho: currentPage=%d, esperado 4 sin envolver", got)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("extremo dejó marca: %q", m2.Mensajes)
	}
	// Ended fuera del rect en X (guarda B66-condiciones): no muta ni despacha.
	enviarPanB27(t, m2, "began", 60, 30)
	enviarPanB27(t, m2, "ended", 10000, 30)
	if m2.Registros.R[15] == impPagina2 {
		t.Fatal("ended en X=10000 despachó valueChanged")
	}
	cerrarEventoPanB27(m2)
	if got := actualB67(t, m2, obj2); got != 4 {
		t.Fatalf("ended fuera en X mutó: currentPage=%d, esperado 4 intacto", got)
	}
	if len(m2.Mensajes) != 0 {
		t.Fatalf("ended fuera en X dejó marca: %q", m2.Mensajes)
	}
	t.Logf("uikit19-negativos: extremo sin envolver y ended fuera en X sin mutación ni dispatch")
}
