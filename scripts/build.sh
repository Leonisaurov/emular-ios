#!/bin/sh
set -eu

# Ejecutable desde cualquier directorio: se sitúa en la raíz del proyecto.
case "$0" in
	*/*) raiz=${0%/*}/.. ;;
	*) raiz=. ;;
esac
cd "$raiz"

objetivo=${1:-}
case "$objetivo" in
	js)
		mkdir -p build
		tcr -r 16M -c 2 -H 256M -m 512M -s 2G env GOOS=js GOARCH=wasm go build -o build/sonda.wasm ./cmd/engine
		cp build/sonda.wasm web/sonda.wasm
		;;
	wasi)
		mkdir -p build
		tcr -r 16M -c 2 -H 256M -m 512M -s 2G env GOOS=wasip1 GOARCH=wasm go build -o build/sonda.wasi.wasm ./cmd/sonda
		;;
	*)
		echo "uso: $0 js|wasi" >&2
		exit 2
		;;
esac
