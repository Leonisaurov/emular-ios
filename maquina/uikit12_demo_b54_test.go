package maquina

import (
	"bytes"
	"testing"
)

// TestDemoUIKit12B54 ejecuta la duodécima escena web
// (web/demos/uikit12.json, generada por cmd/genbin) por la MISMA
// vía de carga que la web (loader JSON -> Ejecutar), sin montar
// HLE a mano, y asevera con volcado literal:
//
//   - el UIActivityIndicatorView creado por la demo con frame
//     (20,20,80,80) y arrancado desde su propio código ARM vía
//     startAnimating: isAnimating=true leído por el getter tras
//     cargar (hidesWhenStopped intacto en su defecto true);
//   - dos renders sin pasos intermedios son byte a byte idénticos
//     (fase estable, derivación B53 desde Maquina.Pasos);
//   - tras avanzar ≥10 pasos con el arnés de B47, la fase avanza
//     un bucket y el radio superior (60,25) cambia al brillo
//     derivado esperado, distinto del anterior.
func TestDemoUIKit12B54(t *testing.T) {
	m := Nueva(0x10000)
	if err := m.Cargar(cargarDemo(t, "uikit12")); err != nil {
		t.Fatalf("cargar uikit12: %v", err)
	}
	if err := m.Ejecutar(8192); err != nil {
		t.Fatalf("ejecutar uikit12: %v (instantánea: %+v)", err, m.Instantanea())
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
		t.Logf("uikit12-vista: clase=%q rect=%v animando=%v oculta=%v fase=%d",
			v.Clase, v.Rect, v.IndicadorAnimando, v.IndicadorOculta, v.IndicadorFase)
		if v.Clase == "UIActivityIndicatorView" {
			vista, encontrada = v, true
		}
	}
	if !encontrada {
		t.Fatal("la demo no creó el UIActivityIndicatorView")
	}
	if vista.Rect != [4]float32{20, 20, 80, 80} || vista.Padre != j.Ventana {
		t.Fatalf("indicador rect=%v padre=0x%X, esperado (20,20,80,80) de 0x%X",
			vista.Rect, vista.Padre, j.Ventana)
	}
	if !vista.IndicadorAnimando {
		t.Fatal("el contrato dice animando=false: la demo no arrancó el indicador")
	}
	if !vista.IndicadorOculta {
		t.Fatal("hidesWhenStopped debería quedar en su defecto true sin tocarlo por mensaje")
	}
	// Getter isAnimating por despacho real tras cargar.
	enviarMensajeHLE(t, m, vista.Objeto, "isAnimating", 0, 0, 0)
	if m.Registros.R[0] != 1 {
		t.Fatalf("getter isAnimating = %d, esperado 1 (arrancado por la demo)", m.Registros.R[0])
	}
	t.Logf("uikit12-indicador: isAnimating=true leído por getter tras cargar (hides=true por defecto)")

	// (b) Estable sin pasos intermedios.
	s1 := m.HLE.RenderizarVistas()
	s2 := m.HLE.RenderizarVistas()
	if !bytes.Equal(s1.Pixeles, s2.Pixeles) {
		t.Fatal("dos renders sin pasos intermedios difieren (la fase debe ser estable)")
	}
	antes := s1.Pixel(60, 25)
	if esperado := brilloEsperadoB53(faseIndicador(m.Pasos), 0); antes != esperado {
		t.Fatalf("radio superior (60,25)=%v, esperado el brillo derivado %v", antes, esperado)
	}
	t.Logf("uikit12-fase: renders idénticos sin avanzar; radio superior=%v", antes)

	// (c) Tras ≥10 pasos la fase cambia en píxeles.
	avanzarPasosB47(m, int(pasosPorFaseIndicador))
	if m.HLE.Pasos != m.Pasos {
		t.Fatalf("espejo de pasos roto: HLE.Pasos=%d Maquina.Pasos=%d", m.HLE.Pasos, m.Pasos)
	}
	s3 := m.HLE.RenderizarVistas()
	despues := s3.Pixel(60, 25)
	if esperado := brilloEsperadoB53(faseIndicador(m.Pasos), 0); despues != esperado {
		t.Fatalf("tras avanzar: (60,25)=%v, esperado el brillo derivado %v", despues, esperado)
	}
	if despues == antes {
		t.Fatalf("la fase no cambió tras +%d pasos: (60,25)=%v en ambos", pasosPorFaseIndicador, antes)
	}
	if bytes.Equal(s1.Pixeles, s3.Pixeles) {
		t.Fatal("las fases distintas pintan el mismo frame")
	}
	t.Logf("uikit12-fase: tras +%d pasos el radio superior pasa de %v a %v",
		pasosPorFaseIndicador, antes, despues)
}
