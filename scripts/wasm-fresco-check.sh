#!/bin/sh
# Gate del artefacto WASM recién compilado (W1-WASM-DERIVA).
#
# Compila el motor js/wasm desde el árbol actual y verifica el ARTEFACTO
# RECIÉN GENERADO, nunca el web/sonda.wasm commiteado:
#   1) reproducibilidad binaria: dos compilaciones dan el mismo sha256;
#   2) gate CDP completo con el artefacto fresco servido en 8766 (el gate
#      canónico se restaura siempre al salir, pase o falle la comprobación).
#
# Distingue reproducibilidad binaria (mismo sha256) de funcional (misma
# trama canónica 567405AB997D13CF y ok:true del gate CDP).
#
# Uso: scripts/wasm-fresco-check.sh
set -eu

# Ejecutable desde cualquier directorio: se sitúa en la raíz del proyecto.
case "$0" in
	*/*) raiz=${0%/*}/.. ;;
	*) raiz=. ;;
esac
cd "$raiz"

TCR=${TCR:-tcr -c 2 -H 512M -m 1G -s 1G -r 256M}
mkdir -p build
fresco1=build/sonda-fresco-1.wasm
fresco2=build/sonda-fresco-2.wasm

echo "== compilando dos veces el motor js/wasm"
$TCR env GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -o "$fresco1" ./cmd/engine
$TCR env GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -o "$fresco2" ./cmd/engine
sha1=$(sha256sum "$fresco1" | cut -d' ' -f1)
sha2=$(sha256sum "$fresco2" | cut -d' ' -f1)
echo "sha256 #1=$sha1"
echo "sha256 #2=$sha2"
if [ "$sha1" != "$sha2" ]; then
	echo "FALLO: la compilación no es reproducible byte a byte" >&2
	exit 1
fi

echo "== sirviendo el artefacto FRESCO (no el commiteado) para el gate CDP"
canonico=web/sonda.wasm
respaldo=build/sonda-canonico-respaldo.wasm
cp "$canonico" "$respaldo"
restaurar() { cp "$respaldo" "$canonico"; }
trap restaurar EXIT INT TERM
cp "$fresco1" "$canonico"

salida=$(node scripts/cdp-web-check.mjs 2>&1) || {
	echo "$salida"
	echo "FALLO: cdp-web-check no aprobó el artefacto fresco" >&2
	exit 1
}
echo "$salida"
echo "$salida" | grep -q '567405AB997D13CF' || {
	echo "FALLO: el artefacto fresco no reproduce la trama canónica" >&2
	exit 1
}
echo "OK: wasm fresco reproducible (sha256 $sha1) con trama canónica 567405AB997D13CF"
