package maquina

// Gancho del presentador para las vistas 2D (contrato de B en
// vistas.go; pintor software de B en vistas2d.go). Cableado en C4:
//
//   - El consumo ocurre en presentarDatos (gl.go), el camino real de
//     presentación (SincronizarTrama y presentarCuadro pasan por ahí),
//     ANTES de copiar `datos` a UltimoFramebuffer: el pintor dibuja los
//     fondos de la jerarquía sobre el cuadro que se presenta y la
//     copia ya los lleva. El hash del juego se calcula antes del
//     gancho en la ruta pendiente (SincronizarTrama mide y luego
//     presenta), así que el hash describe el cuadro GL y las vistas
//     son composición posterior de presentación, no parte de él.
//   - pintarVistas2D viene asignado por defecto (init abajo) al pintor
//     de B (PintarJerarquiaEn: fondos sin glifos). La guarda nil sigue
//     siendo la primera (vía (a) de C3): solo un test o un futuro
//     selector lo desasignaría.
//   - Ruta IPA sin jerarquía = no-op estricto: con el pintor activo la
//     segunda guarda (sin vistas ni botones modelados) devuelve sin
//     construir la instantánea y sin tocar `datos` byte a byte (test).
//     Coste en esa ruta: dos len() por cuadro presentado. Con
//     jerarquía, InstantaneaVistas ordena (n log n) una vez por cuadro;
//     su coste con la jerarquía vacía está registrado por
//     TestCosteInstantaneaVistasVaciaLog (solo log, sin aserción).
//
// No tocar sin coordinar con B: el contrato (JerarquiaVistas/VistaPlana)
// es de B; C solo decide dónde se consume.

// pintarVistas2D recibe la jerarquía ya resuelta a datos planos y el
// buffer del cuadro que se va a presentar, y compone sobre él. Nil =
// no pintar (solo tests/selector futuro). Por defecto (init) es el
// pintor de fondos de B: PintarJerarquiaEn.
var pintarVistas2D func(e *EstadoHLE, datos []byte, j JerarquiaVistas)

func init() {
	pintarVistas2D = func(e *EstadoHLE, datos []byte, j JerarquiaVistas) {
		PintarJerarquiaEn(datos, e.Ancho, e.Alto, j)
	}
}

// PresentarCuadro presenta el framebuffer vigente (exportado para el
// arnés C2/C4 y futuros consumidores fuera del paquete): pasa por
// presentarDatos, así que incluye la composición de vistas si hay
// jerarquía. Con el lienzo vacío de jerarquía es byte a byte no-op.
func (e *EstadoHLE) PresentarCuadro() {
	e.presentarCuadro()
}

// consumirInstantaneaVistas construye la instantánea de vistas solo
// si hay pintor asignado y jerarquía que entregar, y la entrega a ese
// pintor sobre `datos`. Devuelve si consumió (construyó y entregó):
// false sin pintor o sin jerarquía —en ambos casos sin construir la
// instantánea y sin tocar `datos`—.
func (e *EstadoHLE) consumirInstantaneaVistas(datos []byte) bool {
	if pintarVistas2D == nil {
		return false
	}
	if len(e.Vistas) == 0 && len(e.Botones) == 0 {
		return false
	}
	j := e.InstantaneaVistas()
	pintarVistas2D(e, datos, j)
	return true
}
