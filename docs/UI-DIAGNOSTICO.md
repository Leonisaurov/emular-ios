# Diagnóstico visual del launcher y el debugger (evidencia CDP 1440×900)

**Resumen.** A 1440×900 el teléfono y el panel de instrumentación se superponen
en 290×508 px (147 320 px²). La causa raíz no es el HTML ni un `z-index`, sino
una colisión de selectores: `.stage` se define dos veces en `web/styles.css`
(líneas 176 y 536) con la misma especificidad, y gana la segunda —pensada para
las filas del pipeline—, que convierte `<main class="stage">` en una rejilla de
tres columnas `32px 960px 92px`. El teléfono queda confinado a la columna de
32 px y desborda sobre el debugger. Este documento registra la evidencia, las
consecuencias y los criterios objetivos para corregirlo sin tocar HTML/CSS.

## 1. Alcance

- Entran: `web/styles.css`, `web/index.html`, la medición CDP en vivo del
  servidor del puerto 8765 y la captura `antes.png` (solo lectura).
- No entran: cambios de código (este frente solo documenta), otros worktrees,
  motores Go/WASM, decisiones D1–D6.
- Cobertura previa: el corpus `~/Develop/Research` está vacío (no hay
  `INDICE.md` ni `search_research.py`), así que no hay investigación anterior
  que citar sobre este defecto.

## 2. Causa raíz (`archivo:línea`)

1. `web/styles.css:176-186` define `.stage` como rejilla del layout:
   `display: grid`, `grid-template-columns: minmax(300px, 372px) minmax(0, 1fr)`,
   `gap: clamp(28px, 5vw, 64px)`, `align-items: start`.
2. `web/styles.css:536-544` vuelve a definir `.stage` como fila del pipeline:
   `grid-template-columns: 32px minmax(0, 1fr) 92px`, `gap: 10px`, `padding: 8px`.
3. Ambas reglas tienen idéntica especificidad (un selector de clase). La
   cascada aplica la última: en la medición CDP, `main.stage` tiene
   `gridTemplateColumns = "32px 960px 92px"`. La primera regla queda inactiva.
4. El selector de pipeline está pensado para las filas `web/index.html:289-293`
   (`.stage__id`, `.stage__code`, `.stage__bar`), pero coincide con el `<main
   class="stage">` de `web/index.html:55`. Es un conflicto de nombres, no de
   prioridad: renombrar una de las dos clases resuelve la causa sin `!important`.
5. `web/styles.css:623-627` (media query `max-width: 900px`) restaura una
   sola columna, pero a 1440 px no se aplica: el defecto es propio del modo
   escritorio ancho.

## 3. Rects medidos por CDP (1440×900)

Comando: `node -e` contra `http://127.0.0.1:9222/json/list`, con
`Emulation.setDeviceMetricsOverride` 1440×900, `Page.navigate` a
`http://127.0.0.1:8765/` y `Runtime.evaluate` sobre
`getBoundingClientRect()`/`getComputedStyle()`. Salida literal (extracto):

```json
{
  "viewport": { "w": 1440, "h": 900, "bodyScrollW": 1440, "bodyScrollH": 900 },
  "items": [
    { "sel": "main.stage", "x": 160, "y": 58, "w": 1120, "h": 739, "sw": 1120, "cw": 1120, "cols": "32px 960px 92px", "display": "grid" },
    { "sel": ".device-column", "x": 168, "y": 66, "w": 32, "h": 722, "sw": 335, "cw": 32 },
    { "sel": ".instrument", "x": 210, "y": 157, "w": 960, "h": 540, "sw": 960, "cw": 960 },
    { "sel": "#device-shell", "x": 168, "y": 107, "w": 332, "h": 558, "sw": 335, "cw": 332 },
    { "sel": "#panel-tabs", "x": 211, "y": 199, "w": 958, "h": 40, "sw": 958, "cw": 958 },
    { "sel": "#panel-registers", "x": 229, "y": 257, "w": 922, "h": 294, "sw": 922, "cw": 922 },
    { "sel": ".app-readout", "x": 168, "y": 681, "w": 32, "h": 107, "sw": 94, "cw": 30 },
    { "sel": "#selected-bundle", "x": 181, "y": 748, "w": 48, "h": 29 }
  ],
  "intersection": { "w": 290, "h": 508, "area": 147320 },
  "tabsTopAtCenter": { "tag": "DIV", "id": "panel-tabs", "cls": "tabs" },
  "tabsTopAtLeft": { "tag": "circle", "id": "", "cls": "[object SVGAnimatedString]" }
}
```

| Elemento | x | y | w | h | `scrollWidth/clientWidth` | Observación |
| --- | --- | --- | --- | --- | --- | --- |
| `main.stage` | 160 | 58 | 1120 | 739 | 1120/1120 | Rejilla de 3 vías: `32px 960px 92px` |
| `.device-column` | 168 | 66 | 32 | 722 | 335/32 | Desborda 303 px; diseñada para ≥300 px |
| `#device-shell` | 168 | 107 | 332 | 558 | 335/332 | Teléfono visible sobre el debugger |
| `.instrument` | 210 | 157 | 960 | 540 | 960/960 | Segunda celda de la rejilla errónea |
| `#panel-tabs` | 211 | 199 | 958 | 40 | 958/958 | Pestañas izquierdas tapadas |
| `#panel-registers` | 229 | 257 | 922 | 294 | 922/922 | Cuerpo del debugger |
| `.app-readout` | 168 | 681 | 32 | 107 | 94/30 | Texto desbordado (`web/index.html:212-215`) |
| `#selected-bundle` | 181 | 748 | 48 | 29 | 48/48 | Sale de la caja de 32 px |

## 4. Consecuencias visibles

- Intersección teléfono/debugger de `290×508` px: coincide con el rango
  x=210..500, y=157..665, donde debería estar el encabezado
  `INSTRUMENTACIÓN` (`web/index.html:220-222`) y la columna izquierda del
  debugger.
- `elementFromPoint` en el centro de `#panel-tabs` devuelve `DIV#panel-tabs`,
  pero a 20 px del borde izquierdo devuelve un `<circle>` del SVG del
  teléfono: las pestañas `FRAMEWORKS`/`ARRANQUE` quedan físicamente tapadas
  (confirmado también en `antes.png`).
- `.app-readout` mide 32 px de ancho con `scrollWidth=94`: el texto de
  `web/index.html:212-215` se sale de su caja y `#selected-bundle` acaba en
  x=181..229, fuera de los límites x=168..200 del contenedor.
- `.counter-note` (`web/styles.css:562-568`, `web/index.html:301`) no tiene
  restricción de anchura; en la pestaña de pipeline su texto se desborda según
  la captura del orquestador. En la medición con la pestaña de registros activa
  su rect es 0×0 porque el panel está `[hidden]` (`web/styles.css:476`), por lo
  que el desbordamiento debe verificarse con esa pestaña activa.

## 5. Criterios objetivos de corrección

1. **Sin colisión de selectores:** una sola regla para el layout de `<main>`
   y otra con nombre distinto para las filas del pipeline. Sin `!important`.
2. **Sin intersección:** `intersection.area === 0` entre `#device-shell` y
   `.instrument` a 1440×900.
3. **Pestañas visibles:** `elementFromPoint` en el centro y a 20 px del borde
   izquierdo de `#panel-tabs` devuelve `#panel-tabs` o un descendiente suyo,
   nunca un nodo del teléfono.
4. **Anchos coherentes:** `main.stage` con dos vías de al menos 300 px y
   `minmax(0, 1fr)`; `.device-column.w >= 300` y
   `scrollWidth <= clientWidth + 1`; `#device-shell` contenido en su columna.
5. **Sin desbordamiento de texto:** `.app-readout` y `.counter-note` con
   `scrollWidth <= clientWidth + 1` (o `overflow-wrap`/`min-width:0`
   explícitos), y `#selected-bundle` dentro del rect de `.app-readout`.
6. **Sin scroll horizontal del documento:** `document.body.scrollWidth ===
   innerWidth`.
7. **Modos de layout:**
   - ≥901 px: dos columnas, teléfono a la izquierda y debugger a la derecha.
   - ≤900 px: una columna (`web/styles.css:623-627`), apilado, sin solape.
   - ≤560 px (`web/styles.css:629-636`): una columna, `.reg-grid` de una vía,
     `.counter-grid` de dos y `.instrument__footer-note` a ancho completo.
8. **Regresión visual:** nueva captura comparable con `antes.png` y lectura
   CDP de los mismos rects; la corrección no debe alterar las filas del
   pipeline ni los IDs estables de `window.NucleoUI`.

## 6. Comandos de verificación CDP

Servidor fijo (puerto 8765, sin alternativas):

```
python3 -m http.server 8765 --directory web
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html
```

Salida observada en esta sesión: `HTTP 200 27509`.

Inspección reproducible con el patrón existente (escribe la captura fuera del
repositorio):

```
node /home/rocky/Develop/.tmp/ui-tools/cdp-inspect.mjs http://127.0.0.1:8765/ /home/rocky/Develop/.tmp/ui-tools/desde.png 1440 900
```

Para repetir la medición sin escribir archivos se usa `node -e` con
`fetch("http://127.0.0.1:9222/json/list")`, `WebSocket` sobre
`page.webSocketDebuggerUrl`, `Emulation.setDeviceMetricsOverride`
(1440×900), `Page.navigate` y `Runtime.evaluate` devolviendo por valor:
`gridTemplateColumns` de `main.stage`, rects de los ocho selectores de la
tabla, intersección calculada y `elementFromPoint` en dos puntos de
`#panel-tabs`. CDP responde `HeadlessChrome/159.0.8154.6` en `:9222` y Node
`v26.13.1`.

## 7. Incertidumbre

- No se verificó el desbordamiento de `.counter-note` con la pestaña de
  pipeline activa en esta medición; se reporta el dato de la captura previa.
- El documento no modifica `web/`; la corrección efectiva y su remediación
  quedan para el frente que implemente el cambio de selector.
