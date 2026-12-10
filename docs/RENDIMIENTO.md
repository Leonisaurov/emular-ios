# Rendimiento — mediciones reproducibles

Cada cifra indica: hardware/configuración, commit, método y fecha. Las
heredadas proceden de `REGISTRO.md`/`BENCH-D5.md` (máquina anterior); las de
2026-12-10 se midieron en esta VM (instabox 4 vCPU/8192 MiB, Go 1.27.4).

| Métrica | Valor | Método / notas |
| --- | --- | --- |
| Intérprete nativo | ~15,9M pasos/s | Heredado (`ESTADO.md` §8); reverificar con A2 en condiciones equivalentes |
| Intérprete navegador | ~6,2M inicial, ~3,4M escenas pesadas | Heredado; el juego espera ~50M (no es una frecuencia universal de iOS) |
| Recompilador (subconjunto) | Cobertura ponderada ~4 %, racha media 0,04 | Heredado (`BENCH-D5.md`); benchmarks sintéticos favorables no equivalentes |
| Híbrido actual | 0/360 bloques compilables; 1,25M pasos/s | Heredado: más lento que el intérprete; D5 sigue experimental (frente A) |
| Rasterizador software | 57,8 % de la ventana tardía 100M–200M pasos | Heredado; causa acotada a texturas/heap crecientes, no una fuga demostrada |
| Optimizaciones conservadas | ~35 % acumulado; trama canónica idéntica | Heredado con A/B interleado (`REGISTRO.md`) |
| Línea base 2026-12-10 | `go test -count=1` 6 paquetes OK; web-check 20451 px, trama `567405AB997D13CF`, 13,08M pasos en la ventana del check | Medido hoy en HEAD `da19a0a` (salidas literales en `REGISTRO.md`) |
| Tamaño WASM | `web/sonda.wasm` 6.867.292 bytes | Tras `make build-js` (2026-12-10) |

Objetivo A2/C2: coste de traducción, rendimiento frío/caliente, caché,
fallbacks, sincronización y end-to-end por separado — nunca un bucle ya
compilado contra la creación repetida de máquinas. Latencias p50/p95/p99,
FPS y memoria cuando el frente las mida; registrar siempre el denominador.
