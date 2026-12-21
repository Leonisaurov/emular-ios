#!/bin/sh
set -eu

# Ejecutable desde cualquier directorio: se sitúa en la raíz del proyecto.
case "$0" in
	*/*) raiz=${0%/*}/.. ;;
	*) raiz=. ;;
esac
cd "$raiz"

objetivo=${1:-}
# Perfil tcr de la VM actual (instabox 4 vCPU/8 GiB, medido 2026-12-10);
# $TCR permite ajustarlo por entorno sin editar el script.
TCR=${TCR:-tcr -c 2 -H 512M -m 1G -s 1G -r 256M}
case "$objetivo" in
	js)
		mkdir -p build
		$TCR env GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -o build/sonda.wasm ./cmd/engine
		cp build/sonda.wasm web/sonda.wasm
		;;
	wasi)
		mkdir -p build
		$TCR env GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false -o build/sonda.wasi.wasm ./cmd/sonda
		;;
	*)
		echo "uso: $0 js|wasi" >&2
		exit 2
		;;
esac
