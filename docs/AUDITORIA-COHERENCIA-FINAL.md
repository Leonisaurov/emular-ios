# Auditoría final de coherencia — D1–D6 confirmadas (Modo B, sesión nueva)

**Modo y artefacto atacado:** Modo B (verificación adversarial al cerrar), sesión nueva; artefactos de solo lectura: `AGENTS.md`, `docs/DECISIONES.md`, `docs/VISION.md`, `docs/ARQUITECTURA.md`, `docs/INDICE.md`, `web/index.html`, `web/arranque.js`, `docs/AUDITORIA-FASE0-R2.md`, `docs/AUDITORIA-CODIGO-R2.md`. No se modificó ninguno: este informe es la única escritura. Fecha 2026-11-27; idioma español.

Patrón de verdad: `AGENTS.md` §2 y `docs/DECISIONES.md:4-6,10-15,17-30,32-41`. Las seis decisiones están `CONFIRMADA`: D1 32 bits ARMv7/A32+Thumb (AArch64 diferido), D2 `js/wasm` primario + `wasip1` para CI/tests, D3 demos propias primero, D4 launcher + debugger, D5 intérprete en V1/V3 con recompilación solo si hay benchmark, D6 un solo hilo cooperativo con `SharedArrayBuffer`/workers diferidos. No queda decisión abierta.

Fuera de alcance por encargo: `docs/ESTADO.md`, `docs/CPU.md`, `docs/FRAMEWORKS.md`, `docs/GO-WASM.md`, `docs/RUNBOOK.md`, `docs/CONTRATO-UI.md` (frentes activos escribiendo allí) y la reformulación de los informes históricos de auditoría, que citan el estado de su momento.

## 1. Comandos ejecutados (literal → salida literal)

1. `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html`
   → `200 27509`. El mockup sigue sirviéndose en el puerto fijo 8765 (AGENTS.md §4).

2. `make verificar` → salida literal:

```
./scripts/build.sh js
./scripts/build.sh wasi
./scripts/test.sh
?   	nucleo/cmd/nucleo	[no test files]
?   	nucleo/cmd/sonda	[no test files]
?   	nucleo/cmd/verificar	[no test files]
ok  	nucleo/core	(cached)
ok  	nucleo/cpu	(cached)
ok  	nucleo/loader	(cached)
ok  	nucleo/platform	(cached)
```

   Sin `FAIL`; los dos targets y los cuatro paquetes terminan bien. No se añadió `tcr` al comando porque los propios scripts ya usan el perfil vigente (verificado en `docs/AUDITORIA-CODIGO-R2.md:91`).

3. `python3 -c "import re; h=open('web/index.html').read(); j=open('web/app.js').read(); ids=re.findall(r'\"([a-zA-Z][a-zA-Z0-9-]*)\"', j.split('var IDS')[1].split('});')[0]); print('IDS', len(ids), 'faltan', [i for i in ids if ('id=\"'+i+'\"') not in h]); print('NucleoUI', 'window.NucleoUI' in j); print('arranque IDs', [i for i in ['engine-state','engine-led','boot-log'] if ('\"'+i+'\"' not in j)])"`
   → `IDS 29 faltan []`, `NucleoUI True`, `arranque IDs []`.

4. `grep -n 'NucleoUI|var IDS|setEngineState|setText|ids:' web/app.js` → `10: var IDS = Object.freeze({`, `149: window.NucleoUI = Object.freeze({`, `150: ids: IDS,`, `157: setEngineState: function (text, level) {`, `173: setText: function (id, text) {`. Coincide con `web/arranque.js:23-26,133-143`, que usa `setText` y `setEngineState`.

5. `grep -nE 'ABIERTA|abierta|JIT|recompilaci|SharedArrayBuffer|workers|mono-hilo' docs/INDICE.md docs/ARQUITECTURA.md docs/VISION.md docs/DECISIONES.md web/index.html web/arranque.js` → 40 coincidencias, todas de decisión confirmada o fase posterior; la única etiqueta `ABIERTA` en ese conjunto es `0 ABIERTA` de `docs/INDICE.md:12,39,58`.

6. `grep -nE 'D1.D4|D1–D4|D5 y D6|D5/D6|ABIERTA|abierta' docs/ARQUITECTURA.md docs/INDICE.md docs/VISION.md docs/DECISIONES.md` → expone los dos hallazgos confirmados de la §3 y confirma que `docs/ARQUITECTURA.md:242` es una frase histórica legítima («Revisión tras la confirmación D1–D4»), no una afirmación vigente.

## 2. Tests adversativos

| # | ataque | input concreto | resultado | evidencia |
| --- | --- | --- | --- | --- |
| 1 | Premisa falsa | «Alguna decisión sigue abierta tras D1–D6» | No reproducido en DECISIONES/VISION | `docs/DECISIONES.md:34-41`, `docs/VISION.md:98-101` |
| 2 | Contrario directo | «El estado vigente del blueprint es D1–D4, luego D5/D6 están pendientes» | **Reproducido** | `docs/ARQUITECTURA.md:5` frente a `:9-20` y `docs/DECISIONES.md:14-15` |
| 3 | Pre-mortem | Un lector de `ARQUITECTURA.md` aplica D5/D6 como «abiertas» y propone JIT en V1 | Fallo latente: el encabezado «Estado» contradice la sección 0 | `docs/ARQUITECTURA.md:5` vs `:17-18,60,193,205,215,232` |
| 4 | Límites y vacíos | Etiqueta «sincronizadas» con alcance D1–D4 aunque el documento sincronice seis | **Reproducido** (etiqueta desactualizada) | `docs/INDICE.md:11` frente a `docs/VISION.md:49-51,94-96` |
| 5 | Entrada hostil | `web/arranque.js` pidiera un ID ausente del contrato | No reproducido | `python3 …` → `IDS 29 faltan []`, `arranque IDs []`; `web/app.js:10-40,149-177` |
| 6 | Concurrencia y estado | Hilos/JIT presentados como implementados en V1–V3 | No reproducido | `docs/ARQUITECTURA.md:18,60,183,193,218`; `web/index.html:299,301` |
| 7 | Regresión y alcance | Servidor caído o en otro puerto | No reproducido | `curl …` → `200 27509` en 8765 |
| 8 | Seguridad y permisos | `make verificar` con fallo oculto o target incompleto | No reproducido | salida literal §1.2: `js`, `wasi` y cuatro `ok`, sin `FAIL` |
| 9 | Rollback | Informes históricos citados como defectos actuales | No contabilizado: fuera de alcance por encargo | `docs/AUDITORIA-FASE0-R2.md:13-14`, `docs/AUDITORIA-CODIGO-R2.md:80,93` |
| 10 | Cobertura ciega | `JIT` en el resumen ejecutivo leído como implementación | No reproducido | `docs/ARQUITECTURA.md:3` lo etiqueta como idea ajena y el mismo párrafo fija «solo si un benchmark la justifica» |

## 3. Veredictos (Modo B)

| hallazgo | etiqueta de desacuerdo | veredicto | evidencia | arreglo propuesto |
| --- | --- | --- | --- | --- |
| F1 — `ARQUITECTURA.md:5` afirma «con D1–D4 confirmadas por el usuario (sección 0)» en el encabezado **Estado** vigente, cuando la sección 0 y el registro confirman D1–D6 | `DESACUERDO_CON_EVIDENCIA` | `DESCARTADO` (ronda 2) | `docs/ARQUITECTURA.md:5` (ya corregida); contradicho por `docs/ARQUITECTURA.md:9-20,243` y `docs/DECISIONES.md:4-6,14-15` (seis CONFIRMADA, 0 ABIERTA) | Cambiar `:5` a «con D1–D6 confirmadas por el usuario (sección 0)», dejando `:242` intacta por ser histórica |
| F2 — `INDICE.md:11` etiqueta `VISION.md` como «Marco vigente (D1–D4 sincronizadas)» | `DESACUERDO_CON_EVIDENCIA` | `DESCARTADO` (ronda 2) | `docs/INDICE.md:11` (ya corregida); `docs/VISION.md:49-51,88-101` ya contiene D5 y D6 confirmadas; `docs/INDICE.md:12,39,58` dice 6 CONFIRMADA | Cambiar la etiqueta a «Marco vigente (D1–D6 sincronizadas)» |
| Atajo 6 («JIT/hilos implementados en V1–V3») | `DESACUERDO_CON_EVIDENCIA` | `DESCARTADO` | `docs/ARQUITECTURA.md:17-18,60,183,193,205,215,218,232`; `web/index.html:299,301` («ilustrativo · no modelado», «mono-hilo», «D5/D6 confirmadas») | ninguno |
| Atajo 5 (IDs del contrato ausentes) | `DESACUERDO_CON_EVIDENCIA` | `DESCARTADO` | comando 3 → `IDS 29 faltan []`, `NucleoUI True`, `arranque IDs []` | ninguno |
| Atajo 8 (`make verificar` con `FAIL`) | `DESACUERDO_CON_EVIDENCIA` | `DESCARTADO` | comando 2, salida literal §1.2 | ninguno |
| Atajo 10 (`JIT` del resumen como implementación) | `DESACUERDO_CON_EVIDENCIA` | `DESCARTADO` | `docs/ARQUITECTURA.md:3` + `:17,215` lo dejan como idea/fase posterior | ninguno |

Conteo ronda 1: 2 hallazgos `CONFIRMADO` (F1, F2), ambos `DESCARTADO` en la ronda 2; 4 ataques DESCARTADO; 0 `INCIERTO` elevados. Solo lo CONFIRMADO entra en la cola de reparación.

## 4. Cobertura

- No se re-auditaron los documentos excluidos por encargo, ni se reescribieron los informes históricos: sus «D5 y D6 ABIERTA» son el estado de su momento (`docs/AUDITORIA-FASE0-R2.md:13-14`, `docs/AUDITORIA-CODIGO-R2.md:80,93`) y no se cuentan como contradicción vigente.
- **Los artefactos no estaban completamente congelados.** Entre la primera lectura y la verificación, `docs/INDICE.md` cambió: `:19` pasó de «JIT ABIERTA» a «D1/D2/D5/D6 confirmadas, recompilación diferida» y `:12` de 46 a 50 líneas. Por precisión, esa contradicción **no** se reporta: ya no existe en la versión verificada. F1 y F2 sí permanecen en la lectura final.
- No se ejecutó `go test -count=1` ni `go vet ./...` en esta ronda: el encargo pidió `make verificar`, que ya corre los cuatro paquetes; la auditoría de código R2 cubrió la fase 2.
- No se probó el mockup en un navegador real (no hay node/deno/wasmtime en el entorno): se verificó HTTP, IDs y superficie pública, no renderizado.
- La unanimidad de los DESCARTADO no se toma como prueba: cada uno se contrastó con un comando o una cita distinta.

## 5. Veredicto final de la ronda 1 (superado en la ronda 2)

**APROBAR.** Las dos contradicciones de la ronda 1 (`docs/ARQUITECTURA.md:5`, `docs/INDICE.md:11`) están reparadas y re-falsadas en la ronda 2 (§7): 0 hallazgos `CONFIRMADO` en esta ronda. El mockup sigue sirviendo (`200 27509`), `window.NucleoUI` conserva los 29 IDs y `make verificar` pasa sin `FAIL`.

Condiciones verificables para `APROBAR`:

1. `grep -n 'D1–D4 confirmadas' docs/ARQUITECTURA.md` → sin coincidencias en `:5` (mantener `:242` como frase histórica).
2. `grep -n 'D1–D4 sincronizadas' docs/INDICE.md` → sin coincidencias.
3. `grep -nE '6 CONFIRMADA / 0 ABIERTA' docs/DECISIONES.md docs/INDICE.md` → presente.
4. Repetir `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html` → `200 <tamaño>` y `make verificar` → sin `FAIL`.

## 6. Verificación del entregable

Comandos ejecutados tras escribir este informe:

- `wc -l docs/AUDITORIA-COHERENCIA-FINAL.md` → `87 docs/AUDITORIA-COHERENCIA-FINAL.md` (≥ 60).
- `grep -n 'APROBAR' docs/AUDITORIA-COHERENCIA-FINAL.md` → línea 78 con **APROBAR.** y línea 112 con «Hallazgos CONFIRMADO en esta ronda: 0». Veredicto literal y conteo de la ronda 2 presentes.

Nota: añadir esta sección eleva el recuento final por encima de 87; el primer número es el verificado en el momento de la comprobación. No se modificó ningún artefacto auditado.

## 7. Ronda 2 — re-verificación de las reparaciones (encargo acotado)

Los veredictos de la ronda 1 no se reutilizan como evidencia: se vuelve a ejecutar cada falsación. Patrón de verdad: `AGENTS.md` §2 y `docs/DECISIONES.md:10-15` (D1–D6 `CONFIRMADA`).

Comandos literales y salida literal:

- `grep -nE 'D1.?D4|D1–D4|D1-D4' docs/ARQUITECTURA.md docs/INDICE.md docs/VISION.md docs/DECISIONES.md`
  → `docs/ARQUITECTURA.md:242` (historial de revisiones) y `docs/INDICE.md:51` (agrupamiento); en `:54-56` siguen D5 y D6 `CONFIRMADA` y en `:58` «6 CONFIRMADA / 0 ABIERTA». Ningún «D1–D4» como estado vigente.
- `grep -n 'JIT ABIERTA' docs/INDICE.md` → sin salida, exit 1.
- `read docs/ARQUITECTURA.md:1-6` → `:5` dice «con D1–D6 confirmadas por el usuario (sección 0)».
- `read docs/INDICE.md:7-51` → `:11` «105 ... (D1–D6 sincronizadas)»; `:12` «50 ... 6 CONFIRMADA / 0 ABIERTA»; `:19` «D1/D2/D5/D6 confirmadas, recompilación diferida»; `:45-47` convención que declara los informes de auditoría registros históricos no reescritos.
- `wc -l docs/VISION.md` → `105 docs/VISION.md` (coincide con el recuento del índice).
- `read docs/DECISIONES.md:8-16` → D1, D2, D3, D4, D5 y D6 con estado `CONFIRMADA` y fecha 2026-11-27.
- `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html` → `200 27509`.
- `make verificar` (re-ejecutado para no dar por bueno el veredicto anterior) → `./scripts/build.sh js`, `./scripts/build.sh wasi`, `./scripts/test.sh`, `? ... [no test files]` para `cmd/nucleo`, `cmd/sonda` y `cmd/verificar`, y `ok` para `core`, `cpu`, `loader` y `platform`. Sin `FAIL`.

Resultado de la ronda 2: F1 y F2 `DESCARTADO`. **Hallazgos `CONFIRMADO` en esta ronda: 0.**

Alcance: el encargo acotó la re-verificación a esos puntos y excluyó reabrir el resto de la auditoría. Por tanto este `APROBAR` certifica las reparaciones y las comprobaciones repetidas aquí, no una reauditoría completa de todos los artefactos de la §1.
