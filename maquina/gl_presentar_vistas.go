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
//   - pintarVistas2D es nil en C3 y la guarda va ANTES de construir la
//     instantánea (vía (a) de la crítica C3): sin pintor no se construye
//     ni se consume nada —coste cero por cuadro—; tampoco sin vistas ni
//     botones modelados. El retorno de consumirInstantaneaVistas lo
//     hace observable en test (false = no construida/no consumida).
//   - Coste solo con pintor asignado: InstantaneaVistas ordena las
//     vistas modeladas (n log n, n = vistas+botones) una vez por cuadro
//     presentado por presentarDatos. Si ese coste molesta en el bucle
//     del motor, B4 puede cachear por generación de jerarquía; queda
//     anotado. No hay evidencia de que B4 necesite la instantánea sin
//     pintor asignado: el pintor es quien la consume.
//
// No tocar sin coordinar con B: el contrato (JerarquiaVistas/VistaPlana)
// es de B; C solo decide dónde se consume.

// pintarVistas2D, si B4 la asigna, recibe la jerarquía ya resuelta a
// datos planos en el momento de presentar el cuadro. Nil = no pintar.
var pintarVistas2D func(e *EstadoHLE, j JerarquiaVistas)

// consumirInstantaneaVistas construye la instantánea de vistas solo
// si hay pintor asignado y jerarquía que entregar, y la entrega a ese
// pintor. Devuelve si consumió (construyó y entregó): false sin
// pintor o sin vistas —en ambos casos sin construir la instantánea—.
func (e *EstadoHLE) consumirInstantaneaVistas() bool {
	if pintarVistas2D == nil {
		return false
	}
	if len(e.Vistas) == 0 && len(e.Botones) == 0 {
		return false
	}
	j := e.InstantaneaVistas()
	pintarVistas2D(e, j)
	return true
}
