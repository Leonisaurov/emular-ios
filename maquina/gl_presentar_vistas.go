package maquina

// Gancho del presentador para las vistas 2D (C3, contrato de B en
// vistas.go). Hoy el presentador consume InstantaneaVistas() pero NO
// pinta ninguna vista: pintarlas es B4 (`vistas2d.go`, que asignará
// pintarVistas2D desde su init o la llamará donde decida). Este archivo
// deja el punto de extensión documentado y ejercitable en test:
//
//   - El consumo ocurre en presentarDatos (gl.go), el camino real de
//     presentación (SincronizarTrama y presentarCuadro pasan por ahí),
//     después de guardar métricas y bytes del cuadro GL. Así, cuando
//     B4 pinte, lo hará sobre un cuadro ya presentado y sin alterar la
//     geometría GL ni su hash: las vistas se compondrán encima.
//   - pintarVistas2D es nil en C3: la instantánea se construye y se
//     descarta. Sin vistas ni botones modelados ni siquiera se
//     construye (guarda barata: dos len()).
//   - Coste actual: InstantaneaVistas ordena las vistas modeladas
//     (n log n, n = vistas+botones) una vez por cuadro presentado con
//     Pixeles>0 —presentarDatos solo copia si hay píxeles; el consumo
//     va fuera de ese if para que B4 reciba también cuadros vacíos si
//     los necesita, pero solo cuando hay jerarquía que pintar—.
//     Si ese coste molesta en el bucle del motor, B4 puede mover la
//     guarda o cachear por generación de jerarquía; queda anotado.
//
// No tocar sin coordinar con B: el contrato (JerarquiaVistas/VistaPlana)
// es de B; C solo decide dónde se consume.

// pintarVistas2D, si B4 la asigna, recibe la jerarquía ya resuelta a
// datos planos en el momento de presentar el cuadro. Nil = no pintar.
var pintarVistas2D func(e *EstadoHLE, j JerarquiaVistas)

// consumirInstantaneaVistas construye la instantánea de vistas y la
// entrega al pintador si existe. En C3 no pinta nada (a propósito).
func (e *EstadoHLE) consumirInstantaneaVistas() {
	if len(e.Vistas) == 0 && len(e.Botones) == 0 {
		return
	}
	j := e.InstantaneaVistas()
	if pintarVistas2D != nil {
		pintarVistas2D(e, j)
	}
}
