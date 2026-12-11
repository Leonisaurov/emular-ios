package maquina

import (
	"testing"
)

// resolverNSStringB57 lee un NSString del modelo (constante de la
// demo o sintético NSKE de una edición) con el lector del HLE.
func resolverNSStringB57(m *Maquina, ptr uint32) string {
	if s, ok := m.hleTextoNSString(ptr); ok {
		return s
	}
	return m.leerCadena(ptr)
}

// TestDemoUIKit14B57 ejecuta la decimocuarta escena web
// (web/demos/uikit14.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano, y asevera con volcado literal:
//
//   - la UISearchBar creada por la demo con placeholder «Buscar» y
//     texto «Hola» fijados por su propio código ARM, con delegate
//     registrado por setDelegate: ANTES del setText: (la carga no
//     deja ninguna marca: el setText: programático de la demo no
//     disparó searchBar:textDidChange: con el IMP vivo);
//   - una edición insertText: desde el test despacha
//     searchBar:textDidChange: UNA vez, con el texto vigente
//     («Hola!») leído DENTRO del IMP real (getter text vía svc #7
//     durante el callback; PC = IMP+0x10) y marca «BUSCADO»;
//   - un setText: programático posterior NO dispara el delegate
//     (control negativo con IMP vivo: ni PC ni marca nueva).
func TestDemoUIKit14B57(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit14")); err != nil {
		t.Fatalf("cargar uikit14: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit14: %v (instantánea: %+v)", err, m.Instantanea())
	}
	if !m.Instantanea().Terminada {
		t.Fatalf("la demo no terminó con SVC salir: %+v", m.Instantanea())
	}

	j := m.HLE.InstantaneaVistas()
	if j.Ventana == 0 || !j.VentanaVisible {
		t.Fatalf("ventana clave: ventana=0x%X visible=%v", j.Ventana, j.VentanaVisible)
	}
	var vista VistaPlana
	encontrada := false
	for _, v := range j.Vistas {
		t.Logf("uikit14-vista: clase=%q rect=%v texto=%q placeholder=%q", v.Clase, v.Rect, v.Texto, v.Placeholder)
		if v.Clase == "UISearchBar" {
			vista, encontrada = v, true
		}
	}
	if !encontrada {
		t.Fatal("la demo no creó la UISearchBar")
	}
	obj := vista.Objeto
	if vista.Rect != [4]float32{20, 20, 280, 36} || vista.Padre != j.Ventana {
		t.Fatalf("buscador rect=%v padre=0x%X, esperado (20,20,280,36) de 0x%X",
			vista.Rect, vista.Padre, j.Ventana)
	}
	if vista.Texto != "Hola" || vista.Placeholder != "Buscar" {
		t.Fatalf("contrato texto=%q placeholder=%q, esperado «Hola»/«Buscar» fijados por la demo",
			vista.Texto, vista.Placeholder)
	}
	// Getters reales tras cargar.
	enviarMensajeHLE(t, m, obj, "text", 0, 0, 0)
	if got := resolverNSStringB57(m, m.Registros.R[0]); got != "Hola" {
		t.Fatalf("getter text=%q, esperado «Hola»", got)
	}
	enviarMensajeHLE(t, m, obj, "placeholder", 0, 0, 0)
	if got := resolverNSStringB57(m, m.Registros.R[0]); got != "Buscar" {
		t.Fatalf("getter placeholder=%q, esperado «Buscar»", got)
	}
	modelo := m.HLE.Vistas[obj]
	if modelo.BuscadorDelegado == 0 || m.HLE.Instancias[modelo.BuscadorDelegado] != "DelegadoBusqueda" {
		t.Fatalf("delegate registrado=%d (%q), esperado el DelegadoBusqueda de la demo",
			modelo.BuscadorDelegado, m.HLE.Instancias[modelo.BuscadorDelegado])
	}
	impBuscador := m.HLE.Metodos["DelegadoBusqueda"]["searchBar:textDidChange:"]
	if impBuscador == 0 {
		t.Fatal("el IMP searchBar:textDidChange: no está registrado en DelegadoBusqueda")
	}
	// El setText: de la propia demo (con delegate ya registrado) no
	// disparó nada: sin marcas al terminar la carga.
	if len(m.Mensajes) != 0 {
		t.Fatalf("marcas tras cargar=%q, esperado ninguna (setText: nunca dispara)", m.Mensajes)
	}
	t.Logf("uikit14-modelo: placeholder/texto de la demo y delegate vivo sin disparar al cargar")

	// (b) Edición: insertText: despacha una vez con el texto vigente
	// leído dentro del IMP.
	enviarMensajeHLE(t, m, obj, "insertText:", m.sintetizarNSString("!"), 0, 0)
	if m.Registros.R[15] != impBuscador {
		t.Fatalf("insertText:: PC=0x%X, esperado el IMP del delegate 0x%X", m.Registros.R[15], impBuscador)
	}
	for i := 0; i < 40 && m.Registros.R[15] != impBuscador+0x10; i++ {
		_ = m.Ejecutar(1)
	}
	if m.Registros.R[15] != impBuscador+0x10 {
		t.Fatalf("el IMP no alcanzó el retorno del getter text (PC=0x%X)", m.Registros.R[15])
	}
	if got := resolverNSStringB57(m, m.Registros.R[0]); got != "Hola!" {
		t.Fatalf("texto leído en callback=%q, esperado «Hola!»", got)
	}
	for i := 0; i < 60 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if m.EventoActivo {
		t.Fatal("el IMP no retornó (evento sigue activo)")
	}
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BUSCADO" {
		t.Fatalf("marcas tras editar=%q, esperado [BUSCADO]", m.Mensajes)
	}
	if got := m.HLE.Vistas[obj].Texto; got != "Hola!" {
		t.Fatalf("modelo tras editar=%q, esperado «Hola!»", got)
	}
	t.Logf("uikit14-edicion: insertText: dispara una vez; «Hola!» leído dentro del IMP")

	// (c) Control negativo: setText: programático posterior no dispara.
	enviarMensajeHLE(t, m, obj, "setText:", m.sintetizarNSString("Adios"), 0, 0)
	if m.Registros.R[15] == impBuscador || m.EventoActivo {
		t.Fatalf("setText: posterior disparó el delegate: PC=0x%X evento=%v",
			m.Registros.R[15], m.EventoActivo)
	}
	if len(m.Mensajes) != 1 {
		t.Fatalf("setText: dejó marca nueva: %q", m.Mensajes)
	}
	enviarMensajeHLE(t, m, obj, "text", 0, 0, 0)
	if got := resolverNSStringB57(m, m.Registros.R[0]); got != "Adios" {
		t.Fatalf("getter text tras setText:=%q, esperado «Adios»", got)
	}
	t.Logf("uikit14-settext: programático posterior sin dispatch (control negativo)")
}
