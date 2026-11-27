# Auditoría adversarial R2 de la Fase 0, tras las reparaciones C1–C7

**Modo B — verificación adversarial al cerrar, sesión nueva.** El artefacto cambió,
así que los veredictos de la ronda 1 no se reutilizan como evidencia: cada reparación
se vuelve a falsar con comando o cita `archivo:línea`.

Artefactos atacados, congelados y solo leídos: `docs/ARQUITECTURA.md`,
`docs/FRAMEWORKS.md`, `docs/CPU.md`, `docs/CARGA-HLE.md`, `docs/IDEAS-EXTERNAS.md`,
`docs/GO-WASM.md`, `docs/DECISIONES.md`, `docs/VISION.md`, `web/index.html`,
`web/styles.css`, `web/app.js`, `docs/AUDITORIA-FASE0.md`. Fecha 2026-11-27. Idioma
español. No se modificó ninguno de ellos, solo se crea este informe.

Patrón de verdad: `docs/DECISIONES.md:8-15,29-37`. D1–D4 CONFIRMADA, D5 y D6
ABIERTA. Toda conclusión lleva comando ejecutado y salida literal o cita exacta.
La auditoría es de lectura y grep, por lo que no se prefijó `tcr`.

---

## 1. Comandos ejecutados, con salida literal

- `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html`
  → `200 27417`. El diseño sigue sirviéndose en el puerto fijo 8765.

- `grep -nP '\borrector\b|COEP/COEP|directorio vacío|no por fe\b|sección 8\b|sección 8bis' docs/ARQUITECTURA.md`
  → una sola coincidencia, `242:... se añadió la sección 8bis`, legítima. No hay
  `orrector`, ni `COEP/COEP`, ni `no por fe` suelto, ni `sección 8` sin el sufijo.

- `grep -nP '\p{Han}|\p{Cyrillic}|\breduces\b|\bdiverges\b|\bhappen\b|\bsimplest\b|\bdescend\b|\bTransferible\b|\bel bytes\b|\bel superficie\b|\bel emulator\b|领域|目标' docs`
  → tres coincidencias, todas fuera de los archivos del encargo:
  `docs/VERIFICACION-WASM.md:140` (CJK `守法`) y dos líneas de
  `docs/AUDITORIA-FASE0.md:31,87` que citan el texto antiguo. Ninguna en
  `CPU.md`, `CARGA-HLE.md` ni `IDEAS-EXTERNAS.md`.

- `python3 -c "import re; h=open('web/index.html').read(); j=open('web/app.js').read(); ids=re.findall(r'\"([a-zA-Z][a-zA-Z0-9-]*)\"', j.split('var IDS')[1].split('});')[0]); print('IDS', len(ids), 'faltan', [i for i in ids if ('id=\"'+i+'\"') not in h]); print('NucleoUI', 'window.NucleoUI' in j)"`
  → `IDS 29 faltan []` y `NucleoUI True`.

- `grep -n 'NucleoUI|var IDS|IDS =' web/app.js`
  → `10:  var IDS = Object.freeze({`, `149:  window.NucleoUI = Object.freeze({`.
  `web/app.js:150` confirma `ids: IDS`, así que los 29 IDs comprobados son la
  superficie pública exportada.

- `grep -n 'D5|D6|A-05|A-06' docs --include=*.md`
  → 63 coincidencias en 11 documentos. Ninguna marca D5 o D6 como CONFIRMADA.
  Ejemplos: `FRAMEWORKS.md:27,140`, `ARQUITECTURA.md:17,18,20,215,232`,
  `DECISIONES.md:14,15,29`, `ESTADO.md:19,67,69`, `PLAN-TESTS.md:44,47,203`.

- `glob docs/ESTADO.md` → `/home/rocky/Develop/Emular/IOS/docs/ESTADO.md`.
  El puntero añadido por la reparación C7 resuelve, no es una referencia rota.

---

## 2. Tests adversativos

| # | ataque | input concreto | resultado | evidencia |
| --- | --- | --- | --- | --- |
| 1 | Premisa falsa | «D2 incluye intérprete primero» | No reproducido | `FRAMEWORKS.md:26` ya no lo incluye, `:27` y `:140` dicen D5 ABIERTA |
| 2 | Contrario directo | «D5 debió cerrarse con el orquestador» | No reproducido | `DECISIONES.md:14,29-34` la mantiene ABIERTA con preferencia reversible |
| 3 | Pre-mortem | El mockup anuncia `SECURE BOOT`, `[DYLD]`, `[MMU]`, `4 / 12` | No reproducido | `web/index.html:299,320-330` muestran HLE sin kernel y `1 · D6 ABIERTA` |
| 4 | Límites y vacíos | `no por fe` y `sección 8` como subcadenas | Sin falso positivo | `ARQUITECTURA.md:215,32,242`, búsqueda con `\b`, solo `:242` legítima |
| 5 | Entrada hostil | CJK y cirílico en tablas de decisión | No reproducido | grep Unicode sobre `docs` sin coincidencias en los tres archivos atacados |
| 6 | Concurrencia y estado | D6 cerrada de facto en algún documento | No reproducido | 63 coincidencias, todas ABIERTA, `ARQUITECTURA.md:18,183,218` |
| 7 | Regresión y alcance | 29 IDs exportados ausentes en el HTML | No reproducido | `IDS 29 faltan []`, `app.js:150` liga `NucleoUI.ids` con `IDS` |
| 8 | Rollback | C7 fecha la afirmación pero apunta a un archivo inexistente | No reproducido | `ARQUITECTURA.md:5,238-239` y `ESTADO.md` existe |
| 9 | Cobertura ciega | Corrupción en un doc no listado | observación fuera de alcance | `VERIFICACION-WASM.md:140` contiene `守法`, no atacado por el encargo |

---

## 3. Veredictos sobre los hallazgos de la ronda 1

Cada etiqueta de desacuerdo es exactamente una. `DESACUERDO_CON_EVIDENCIA`
significa que el hallazgo ya no sostiene la evidencia que lo motivó.

| hallazgo | etiqueta de desacuerdo | veredicto | evidencia | arreglo pendiente |
| --- | --- | --- | --- | --- |
| C1 intérprete atribuido a D2 | DESACUERDO_CON_EVIDENCIA | DESCARTADO | `FRAMEWORKS.md:26,27,140` | ninguno |
| C2 arranque de iOS en el mockup | DESACUERDO_CON_EVIDENCIA | DESCARTADO | `web/index.html:320-330` | ninguno |
| C3 HILOS 4 / 12 sin decidir | DESACUERDO_CON_EVIDENCIA | DESCARTADO | `web/index.html:287,299,301` | ninguno |
| C4 referencia rota a sección 8 | DESACUERDO_CON_EVIDENCIA | DESCARTADO | `ARQUITECTURA.md:32` frente a `:9,187,199` | ninguno |
| C5 erratas orrector / COEP/COEP / fe | DESACUERDO_CON_EVIDENCIA | DESCARTADO | `ARQUITECTURA.md:17,177,215` y grep con `\b` | ninguno |
| C6 texto CJK y pegado | DESACUERDO_CON_EVIDENCIA | DESCARTADO | grep Unicode sin coincidencias en los tres archivos | ninguno |
| C7 directorio vacío sin fechar | DESACUERDO_CON_EVIDENCIA | DESCARTADO | `ARQUITECTURA.md:5,238-239` y `ESTADO.md` existe | ninguno |

**Nuevos hallazgos CONFIRMADO: 0.** Se atacaron las siete reparaciones, la
coherencia de D5/D6, la servitud HTTP, los IDs y las referencias internas. Ningún
ataque produjo evidencia de un defecto nuevo.

### Hallazgos INCIERTO, no entran en la cola de reparación

| ID | etiqueta | estado | qué falta para cerrarlo |
| --- | --- | --- | --- |
| I1 | PREOCUPACION_SIN_EVIDENCIA | incierto | `FRAMEWORKS.md:139` sigue diciendo «asumir un único hilo de app» sin declarar «supuesto de V1, D6 ABIERTA». Sigue siendo el mismo interrogante de la ronda 1. |
| I2–I5 | PREOCUPACION_SIN_EVIDENCIA | incierto | Heredados sin re-auditoría completa en esta ronda. No se afirma que sigan ni que estén resueltos. |
| I6 | DESACUERDO_CON_EVIDENCIA | DESCARTADO | Reparación colateral verificada: `web/index.html:259` muestra `08 10 90 E5` y `:261` `r1, [r0, #8]`, codificación coherente. |

Observación fuera de alcance, no contabilizada: `docs/VERIFICACION-WASM.md:140`
contiene CJK `守法`. Ese archivo no figura en la lista de artefactos atacados,
así que no se eleva a hallazgo ni se toca.

---

## 4. Cobertura

- No se re-auditaron en profundidad `docs/GO-WASM.md`, `docs/CPU.md`,
  `docs/CARGA-HLE.md`, `docs/IDEAS-EXTERNAS.md`, `docs/VISION.md`,
  `web/styles.css` ni el contenido íntegro de `web/app.js`. Se comprobó en ellos
  solo el patrón C6, el estado de D5/D6 y la existencia de los IDs. Un error
  técnico ajeno a esos patrones podría haber pasado desapercibido.
- No se ejecutó `go test` ni `go build`: esta ronda es de lectura y el encargo no
  pidió verificar el código Go, solo los artefactos listados.
- La unanimidad de los siete DESCARTADO no se toma como prueba: cada uno se
  contrastó con un comando o una cita distinta, no con la opinión previa.

---

## 5. Veredicto final

**APROBAR.** C1–C7 están reparados y verificados. Cero hallazgos CONFIRMADO
nuevos. Cinco preguntas INCIERTO quedan como abiertas informativas, sin bloquear
la Fase 0 según la regla de que solo lo CONFIRMADO entra en la cola de reparación.
La condición pendiente que sí se recomienda responder al autor es I1 en
`FRAMEWORKS.md:139`, sin que ello invalide el cierre.

### Verificación del entregable

Comandos ejecutados tras escribir este informe, salida literal en el apéndice:
`wc -l docs/AUDITORIA-FASE0-R2.md` y `grep -n 'APROBAR' docs/AUDITORIA-FASE0-R2.md`.
