# D5: benchmark del intérprete

> D5 fija el intérprete para V1/V3 y permite recompilación a WASM **sólo si un
> benchmark la justifica**. Este documento registra la línea base y el
> criterio; no introduce aún un recompilador.

## Arnés

`cmd/bench/main.go` ejecuta la demo HUD (`46` pasos por ejecución) un número
configurable de veces y mide tiempo total, pasos/s y ns/paso. Incluye un
calentamiento previo para no contar la primera carga.

## Evidencia ejecutada

Comando literal:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/bench 200
```

Salida literal:

```
motor=intérprete demo=hud repeticiones=200 pasos=9200 tiempo=14.442156ms pasos_por_segundo=637024 ns_por_paso=1569.8
```

## Interpretación

- El intérprete sostiene ~637k pasos/s en este entorno (VM limitada, `tcr`
  con 2 hilos), con 46 pasos reales por ejecución y carga de demo incluida.
- No hay evidencia de que el intérprete sea el cuello de botella de las demos
  propias: el coste medido incluye creación de máquina, carga JSON y traza.
- Por tanto **no se ha activado la recompilación a WASM**, que sigue siendo una
  opción condicionada de D5, no un trabajo pendiente disfrazado de completado.

## Activación posterior

Con la línea base anterior se implementó la recompilación del subconjunto
verificado y su benchmark de extremo a extremo en el navegador:
[`RECOMPILACION-D5.md`](RECOMPILACION-D5.md). El intérprete sigue siendo el
motor principal para el ISA completo.

## Condición para ampliar la recompilación

Se reabrirá la recompilación cuando un benchmark sobre una carga representativa
(IPA propio con dyld y bucle intensivo) muestre que el intérprete no alcanza
el objetivo de la fase, con: comando literal, salida literal, mismo hardware y
comparativa frente a esta línea base. El cambio debe conservar la instantánea
JSON canónica y los vectores dorados.
