//go:build !js && !wasip1

package platform

import "time"

type entornoNativo struct{}

var _ Entorno = entornoNativo{}

// Nuevo devuelve el entorno de fallback para arquitecturas nativas. Permite
// ejecutar los tests del núcleo en linux/amd64 sin fingir un navegador ni un
// runtime WASI.
func Nuevo() Entorno {
	return entornoNativo{}
}

// Publicar no hace nada: no hay superficie de salida enlazada en este target.
func (entornoNativo) Publicar(categoria, mensaje string) {}

// LeerDemo devuelve un error explícito en lugar de datos inventados.
func (entornoNativo) LeerDemo() ([]byte, error) {
	return nil, ErrEntornoNoDisponible
}

// Ahora usa el reloj del sistema para mantener el contrato utilizable en tests.
func (entornoNativo) Ahora() uint64 {
	return uint64(time.Now().UnixMilli())
}
