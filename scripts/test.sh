#!/bin/sh
set -eu

# Ejecutable desde cualquier directorio: se sitúa en la raíz del proyecto.
case "$0" in
	*/*) raiz=${0%/*}/.. ;;
	*) raiz=. ;;
esac
cd "$raiz"

tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./...
