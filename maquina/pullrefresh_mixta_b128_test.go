package maquina

import (
	"testing"
)

// impBypassB128 es el IMP touchesEnded de la vista destino del
// ítem bypass: código ARM real escrito en el fixture (movw del
// puntero a la marca + svc #6 _NSLog + bx lr, patrón B47/B56).
const impBypassB128 = 0x7600

// prepararImpBypassB128 escribe el IMP real de la vista destino
// (VistaPrueba 0x9000, ya registrada por el fixture B27) que
// marca «BYPASS» vía _NSLog al entregarse un touchesEnded.
func prepararImpBypassB128(t *testing.T, m *Maquina) {
	t.Helper()
	const strDir = 0x9A40
	escribirCadenaTapB45(m, strDir, "BYPASS")
	movw := func(reg, valor uint32) []uint32 {
		return []uint32{
			0xE3000000 | ((valor>>12)&0xF)<<16 | reg<<12 | (valor & 0xFFF),
			0xE3400000 | ((valor>>28)&0xF)<<16 | reg<<12 | ((valor >> 16) & 0xFFF),
		}
	}
	prog := movw(0, strDir)
	prog = append(prog, 0xEF000006, 0xE12FFF1E) // svc #6 _NSLog; bx lr
	for i, palabra := range prog {
		m.Memoria.Escribir32(impBypassB128+uint32(i*4), palabra)
	}
	m.HLE.Metodos["VistaPrueba"]["touchesEnded:withEvent:"] = impBypassB128
}

// TestPullColaMixtaTerminadaB128 (caracterización tests-only):
// cola MIXTA en terminada — (1º) ítem LEGADO: el ended del pan
// del escenario B127 (began directo con latch/panActivo,
// ended encolado con bucle ocupado, cierre sin preservar ⇒
// terminada; dy=100 preparando el pull), y (2º, detrás) un
// ítem BYPASS encolado con la función REAL de producción
// `encolarToqueVista` (dyld.go:4571 — la misma que usa el pan
// puro con cancelsTouchesInView=false en dyld.go:4965/5044/
// 5064/5154 para marcar `bypass:true` con destino): se declara
// esa llamada directa del paquete como manipulación de fixture
// post-montaje-real (el resto —montaje del legado y todo el
// drenado— es producción sin tocar). Al drenar por
// AtenderFlujoEventos/Ejecutar como en B127 se fija por
// ejecución: orden FIFO estricto (primero el legado: dispara
// el pull una vez, isRefreshing true por getter; DESPUÉS el
// bypass se entrega exactamente una vez con su efecto
// observable —su IMP real marca «BYPASS» vía _NSLog—), sin
// doble entrega del legado (fuera de la cola tras el pop) y
// cola vacía al final. Límite heredado del bypass B88 (sin
// afirmar nada nuevo): ni el drenado legado B127 ni el bypass
// en terminada exigen UIActiva/VistaObjeto!=0 como el drenado
// FIFO de Paso — aquí ambos están presentes del fixture B27,
// así que el escenario no falsifica ese check omitido.
func TestPullColaMixtaTerminadaB128(t *testing.T) {
	m, _, ref := crearPullB115(t, true, true, 0)
	prepararImpBypassB128(t, m)

	// (1º) Legado: mismo montaje que B127 (terminada, ended encolado).
	gestoEndedEnColaTerminadaB126(t, m, 100)

	// (2º) Bypass encolado DETRÁS por la función real de producción.
	m.encolarToqueVista(0x9000, "touchesEnded:withEvent:", 160, 200)
	if len(m.colaToques) != 2 {
		t.Fatalf("cola mixta=%d ítems, esperado 2 (legado + bypass)", len(m.colaToques))
	}
	if m.colaToques[0].bypass || m.colaToques[0].sel != "touchesEnded:withEvent:" {
		t.Fatalf("cabeza de cola=%+v, esperado el legado ended (bypass=false)", m.colaToques[0])
	}
	if !m.colaToques[1].bypass || m.colaToques[1].vista != 0x9000 ||
		m.colaToques[1].sel != "touchesEnded:withEvent:" {
		t.Fatalf("segundo ítem=%+v, esperado bypass a VistaPrueba 0x9000", m.colaToques[1])
	}
	if !m.terminada || !m.panActivo {
		t.Fatalf("precondición: terminada=%v panActivo=%v, esperado true/true", m.terminada, m.panActivo)
	}
	if refrescandoB74(t, m, ref) || len(m.Mensajes) != 0 {
		t.Fatal("precondición: algo se entregó antes del drenado (refrescando o marcas)")
	}
	eventos0 := m.HLE.EventosBucle

	// Drenado 1 (solo el legado): hasta que quede 1 ítem.
	pasos := 0
	for len(m.colaToques) > 1 && pasos < 600 {
		_ = m.Ejecutar(1)
		pasos++
	}
	if len(m.colaToques) != 1 {
		t.Fatalf("tras drenar el legado quedan %d ítems, esperado 1 (el bypass)", len(m.colaToques))
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el legado (ended del pan) no disparó el pull al drenarse primero, esperado true")
	}
	if len(m.Mensajes) != 0 {
		t.Fatalf("el bypass se entregó antes que el legado (marcas=%q): orden FIFO roto", m.Mensajes)
	}
	if !m.colaToques[0].bypass {
		t.Fatal("el ítem restante no es el bypass (el legado se entregó dos veces o no se entregó)")
	}
	if m.panActivo {
		t.Fatal("el pan sigue activo tras entregar su ended legado, esperado cerrado")
	}

	// Drenado 2 (el bypass): exactamente una entrega...
	for len(m.colaToques) > 0 && pasos < 1200 {
		_ = m.Ejecutar(1)
		pasos++
	}
	for i := 0; i < 600 && m.EventoActivo; i++ {
		_ = m.Ejecutar(1)
	}
	if len(m.colaToques) != 0 {
		t.Fatalf("cola final=%d ítems, esperado vacía", len(m.colaToques))
	}
	// ...con su efecto observable: el IMP real marcó una sola vez.
	if len(m.Mensajes) != 1 || m.Mensajes[0] != "BYPASS" {
		t.Fatalf("marcas=%q, esperado [BYPASS] exactamente una vez", m.Mensajes)
	}
	if !refrescandoB74(t, m, ref) {
		t.Fatal("el refresco del legado se apagó con el bypass, esperado true sostenido")
	}
	if delta := m.HLE.EventosBucle - eventos0; delta != 0 {
		t.Fatalf("mixta: delta EventosBucle=%d, esperado 0 (pull e IMP bypass sin contador de ciclo)", delta)
	}
	t.Logf("pull-mixta: legado primero dispara una vez, bypass despues marca una vez, cola vacia")
}
