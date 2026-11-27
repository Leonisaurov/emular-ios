//go:build !js || !wasm

// El motor sólo se construye para js/wasm. En los demás targets el paquete
// existe para que `go test ./...` no se rompa, pero no arranca nada.
package main

func main() {}
