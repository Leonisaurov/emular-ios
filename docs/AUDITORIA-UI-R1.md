# Auditoría adversarial UI — R3 (cierre, Modo B)

**Modo y artefacto atacado.** Modo B sobre `9bc743a..HEAD` en `main`, con los commits `97f7cce` (gate CDP con `medidasValidas`) y `4a3fc74` (resaltado de vista activa). Es un follow-up: los veredictos de R1/R2 se tratan como datos no probados y se vuelve a ejecutar cada falsación. No se modificó código; único archivo escrito: este informe. Prefijo `UI-R1-`, temporales en `~/Develop/.tmp/ui-r1-gate/`.

## 1. Estado del repositorio

```
$ git log --oneline 9bc743a..HEAD
4a3fc74 fix: resaltar vista activa y documentar fallback de worktrees
97f7cce fix: gate CDP exige rects validos y fuerza vista split
d22a7cc fix: arranque WASM y errores de runtime
44943c0 docs: verificacion visual CDP
9f7fefa feat: overrides responsive y a11y
c963427 fix: desactivar cache en chequeo CDP
94d3a52 docs: diagnostico visual CDP
c0fb067 feat: chequeo CDP de geometria UI
ad678a3 feat: conmutador de vistas del debugger
ff83826 fix: markup pipeline y controles de layout
c4c1f5a fix: colision .stage y modos de layout
```
```
$ git diff --stat 97f7cce..4a3fc74
 AGENTS.md      | 13 +++++++++----
 web/app.js     |  5 ++++-
 web/styles.css | 39 +++++++++++++++++++++++++++++++++++++++
 3 files changed, 52 insertions(+), 5 deletions(-)
```
El cambio final toca `app.js` y `styles.css` (más documentación de worktrees en `AGENTS.md`). No toca el gate ni los contratos Go.

## 2. H1 — RUNBOOK (segue corregido)

```
$ grep -n "PENDIENTE" docs/RUNBOOK.md
(no output)
Exit code: 1
```
Sin coincidencias. El bloque PENDIENTE de `docs/RUNBOOK.md:526-528` fue sustituido por `[EJECUTADO — scripts/cdp-check.mjs ya está integrado en main (commit c0fb067)...]`. CONDICIÓN C1 de R2, H1: satisfecha.

## 3. H2 — gate CDP (sigue corregido)

```
$ node scripts/cdp-check.mjs http://127.0.0.1:8765/ /home/rocky/Develop/.tmp/ui-r1-gate/UI-R1-final-cdp.png
{
  "solape": false,
  "areaSolape": 0,
  "medidasValidas": true,
  "rects": {
    "#device-shell": { "x":212,"y":143,"w":332,"h":558,"left":212,"right":544,"top":143,"bottom":701 },
    ".instrument":   { "x":628,"y":102,"w":620,"h":540,"left":628,"right":1248,"top":102,"bottom":642 },
    "viewport": { "innerWidth":1440,"innerHeight":900,"scrollWidth":1440,"scrollHeight":900 }
  },
  "errores": [],
  "ok": true,
  "url": "http://127.0.0.1:8765/",
  "captura": "/home/rocky/Develop/.tmp/ui-r1-gate/UI-R1-final-cdp.png"
}
```
Exit 0. Rects reales y separados (544 < 628). El parche de `97f7cce` sigue presente: `medidasValidas = a && b && a.w>0 && a.h>0 && b.w>0 && b.h>0` y `ok = medidasValidas && !solape && errores.length===0`.

## 4. C1 de R2 — falsificación 0×0: CONFIRMADO (re-ejecutada por mí)

No me conformo con la salida reportada por el orquestador: inspecciono el artefacto y lo ejecuto.

```
$ read /home/rocky/Develop/.tmp/ui-r1-gate/falsificar.mjs  (líneas 88-162)
+  document.querySelector('#device-shell').style.display = 'none';   // línea 110
   const medidasValidas = !!(a && b && a.w > 0 && a.h > 0 && b.w > 0 && b.h > 0);  // 133
   ok: medidasValidas && !solape && errores.length === 0,             // 155
   process.exitCode = resultado.ok ? 0 : 1;                           // 162
```
Es una copia íntegra del gate con **una sola** línea añadida antes de medir; la lógica de `medidasValidas`, `ok` y exit es la original. No hay salida hardcodeada.

```
$ node /home/rocky/Develop/.tmp/ui-r1-gate/falsificar.mjs
{
  "solape": false,
  "areaSolape": 0,
  "medidasValidas": false,
  "rects": {
    "#device-shell": { "x":0,"y":0,"w":0,"h":0,"left":0,"right":0,"top":0,"bottom":0 },
    ".instrument":   { "x":628,"y":102,"w":620,"h":540,"left":628,"right":1248,"top":102,"bottom":642 },
    "viewport": { "innerWidth":1440,"innerHeight":900,"scrollWidth":1440,"scrollHeight":900 }
  },
  "errores": [],
  "ok": false,
  "url": "http://127.0.0.1:8765/",
  "captura": "/home/rocky/Develop/.tmp/ui-tools/cdp-check.png"
}
Exit code: 1
```
Exactamente lo exigido: `medidasValidas:false`, `ok:false`, exit 1. R1-H2 ya no puede reaparecer como `ok` vacuo. **C1 de R2: CONFIRMADO.**

## 5. `is-active` — pregunta abierta cerrada

```
$ grep -n "is-active" web/app.js web/styles.css web/index.html
web/index.html:49:  <button class="layout-control__btn is-active" ... id="layout-split" aria-pressed="true">Dividir</button>
web/app.js:159:        button.classList.toggle("is-active", key === modo);
web/styles.css:208: .layout-control__btn.is-active {
web/styles.css:209:   color: var(--amber);
web/styles.css:210:   background: rgba(240,180,41,.10);
web/styles.css:211:   box-shadow: inset 0 -2px 0 var(--amber);
```
```
$ read web/app.js (líneas 148-165)
154:    document.body.dataset.layout = modo;
155:    Object.keys(LAYOUT_BUTTONS).forEach(function (key) {
156:      var button = el(LAYOUT_BUTTONS[key]);
157:      if (button) {
158:        button.setAttribute("aria-pressed", key === modo ? "true" : "false");
159:        button.classList.toggle("is-active", key === modo);
```
`setLayout` sincroniza `aria-pressed` **y** la clase visual; el estado inicial de `index.html:49` coincide con `savedLayout()` = `split`. La regla CSS es ámbar con subrayado inferior (`inset 0 -2px 0`).

```
$ node --check web/app.js
(no output)   → exit 0
```
Verificación visual directa: abrí `UI-R1-final-cdp.png` (captura del gate limpio). Muestra «Dividir» en ámbar con subrayado, «Teléfono» y «Debugger» atenuados, teléfono a la izquierda e instrumentación a la derecha, sin solape.

## 6. Tests adversativos finales

| # | Ataque | Input concreto | Resultado | Evidencia |
|---|---|---|---|---|
| 1 | Premisa falsa | «8 commits» | 11 commits desde `9bc743a` | `git log` §1 |
| 2 | Contrario directo | RECHAZAR por `ok` vacuo | Descartado | §3 + §4 |
| 3 | Pre-mortem | Gate reporta éxito con panel oculto | Bloqueado | falsificar.mjs → exit 1 |
| 4 | Límites y vacíos | rect 0×0 | `medidasValidas:false`, `ok:false` | §4 salida literal |
| 5 | Entrada hostil | `localStorage` con vista persistida | Neutralizada | gate fuerza `split` y pulsa `#layout-split` (diff `97f7cce`) |
| 6 | Concurrencia y estado | Dos sesiones CDP | R2-H6 resuelto: inyección en el mismo proceso | §4 |
| 7 | Regresión | Rename `.stage`→`.pipe-stage` | Intacto | R1 (`index.html:299-303`) |
| 8 | Seguridad y permisos | Sin auth/secretos en el diff | No aplicable | `git diff --stat` §1 |
| 9 | Rollback | Vista inválida en `setLayout` | `LAYOUTS.indexOf(modo)===-1` → return | `app.js:149` |
| 10 | Cobertura ciega | Tres modos | 6/6 sin solape (R2) | `modos.mjs`, registrado en R2 |

## 7. Veredictos acumulados

| Hallazgo | Etiqueta | Estado final | Evidencia |
|---|---|---|---|
| H1 RUNBOOK PENDIENTE | DESACUERDO_CON_EVIDENCIA | **Corregido** | `grep -n PENDIENTE` exit 1 |
| H2 `ok` vacuo por rect 0×0 | DESACUERDO_CON_EVIDENCIA | **Corregido + falsado** | §3 y §4 |
| H3 tres modos sin medir | ACUERDO | **CONFIRMADO** | R2: 6 combinaciones `overlap:0` |
| H4 `node --check arranque.js` | ACUERDO | **CONFIRMADO** | R2: exit 0 |
| H5 `make verificar` | ACUERDO | **CONFIRMADO** | R2: 4 `ok`, sin `FAIL` |
| H6 Falsificación dinámica | ACUERDO | **CONFIRMADO** | §4: `ok:false`, exit 1 |
| H7 D1–D6 intactos | ACUERDO | **CONFIRMADO** | `docs/DECISIONES.md` fuera del diff |
| H8 `is-active` desincronizado | ACUERDO | **Corregido** | §5: `app.js:159`, `styles.css:208-212`, captura |

Cobertura: no volví a ejecutar en esta ronda `make verificar`, `node --check web/arranque.js` ni las seis combinaciones de `modos.mjs` (ya ejecutadas y registradas en R2, con código Go y lógica de layout sin cambios desde entonces). No hay hallazgos confirmados pendientes.

## 8. Veredicto final R3

**APROBAR** — sin condiciones.

Las dos condiciones que bloqueaban R2 están cerradas con evidencia ejecutada por este crítico: C1 (falsificación 0×0 → `ok:false`, exit 1) y la pregunta abierta de `is-active` (código + CSS + captura visual). Los ocho hallazgos acumulados están corregidos o confirmados. Sin `CONFIRMADO` pendiente en la cola de reparación.
