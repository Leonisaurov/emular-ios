# Auditoría adversarial de la Fase 0 y del mockup visual

**Modo B — verificación adversarial al cerrar.** Artefacto atacado (congelado, solo lectura):
`docs/ARQUITECTURA.md`, `docs/GO-WASM.md`, `docs/CPU.md`, `docs/CARGA-HLE.md`,
`docs/FRAMEWORKS.md`, `docs/IDEAS-EXTERNAS.md`, `docs/DECISIONES.md`, `docs/VISION.md`,
`web/index.html`, `web/styles.css`, `web/app.js`. Fecha: 2026-11-27. Idioma: español.
Fuera de alcance por encargo: `README.md`, `docs/INDICE.md`; no se leyó código de
proyectos externos. No se usó `tcr`: la auditoría fue solo lectura y `grep`. El encargo declaró `tcr` ausente; la guía vigente lo da por disponible en `/home/rocky/.local/bin/tcr`. Ninguna operación de esta sesión consumió CPU sostenida.

Patrón de verdad usado: `docs/DECISIONES.md:8-15` y `:29-37` (D1–D4 CONFIRMADA,
D5/D6 ABIERTA), respaldado por `docs/VISION.md:88-99`. Todo hallazgo lleva cita
`archivo:línea` o comando ejecutado. Lo que no pudo ejecutarse se marca INCIERTO.

---

## 1. Comandos ejecutados (literales, con salida)

- `grep -rn "intérprete primero\|Sin JIT\|no hay JIT\|un único hilo\|single-thread\|JIT" docs/ARQUITECTURA.md docs/CPU.md docs/GO-WASM.md docs/CARGA-HLE.md docs/FRAMEWORKS.md docs/IDEAS-EXTERNAS.md docs/DECISIONES.md docs/VISION.md`
  → entre otras: `docs/FRAMEWORKS.md:26`, `:139`, `:151` (ver C1); `docs/GO-WASM.md:148` ABIERTA-1; `docs/DECISIONES.md:14` D5 ABIERTA.
- `grep -n "ABIERTA\|CONFIRMADA\|CONFIRMadas" docs/FRAMEWORKS.md`
  → `3:... Las tres decisiones estructurales están **CONFIRMADAS**...`,
  `24:... CONFIRMADA (D3...)`, `25:... CONFIRMADA (D1...)`,
  `26:| Destino de ejecución (D2) | **CONFIRMADA (D2, 2026-11-27)** | Navegador js/wasm como objetivo primario; wasip1 para pruebas; intérprete primero antes de cualquier optimización | ...`.
  No aparece ninguna marca `ABIERTA` para la estrategia de CPU en todo el fichero.
- `grep -rn 'IPA\|kernel\|secure boot\|SECURE BOOT\|arrancar iOS\|iOS real\|JIT\|HILOS' web/`
  → `web/index.html:299:<div><dt>HILOS</dt><dd id="counter-threads">4 / 12</dd></div>` y
  `web/index.html:319:<div class="panel__hint">REGISTRO DE ARRANQUE · SB=SECURE BOOT</div>`.
- `grep -n "longitud\|estructura\|sección 8\|dir( \|vacío" docs/ARQUITECTURA.md`
  → `32:- **Hecho *hoy*:** este documento existe y cumple el criterio de longitud y estructura descrito en la sección 8.`,
  `238:- Inspección del directorio de trabajo: ... → directorio vacío (solo . y ..).`
- `grep -rn "orrector\|领域\|目标\|COEP/COEP\|el superficie\|bibliotecа\|arquitectónicaTransferible\|no por fe\|el bytes\|reduces discrepancias\|suele diverges\|happened\| happen \|Arranque simplest\|el emulator" docs/ARQUITECTURA.md docs/CPU.md docs/GO-WASM.md docs/CARGA-HLE.md docs/FRAMEWORKS.md docs/IDEAS-EXTERNAS.md`
  → 13 coincidencias, detalladas en C6.
- `ls -la /home/rocky/Develop/Emular/IOS`
  → `total 20`, con `Makefile`, `README.md`, `build`, `cmd`, `core`, `cpu`, `docs`, `go.mod`, `loader`, `platform`, `scripts`, `testdata`, `web`.
- `ls -la /home/rocky/Develop/Research`
  → `total 0` (vacío; confirma lo afirmado en `CARGA-HLE.md:324` y `CPU.md:15`).
- `find /home/rocky -maxdepth 5 -iname 'INDICE.md' -o -iname 'search_research.py' 2>/dev/null`
  → `/home/rocky/Develop/Emular/IOS/docs/INDICE.md` (ya no "(no output)" como en `IDEAS-EXTERNAS.md:38-39`; ver I5).
- `grep -n 'data-app=' web/index.html`
  → 16 botones: 12 en la rejilla (`:98`-`:175`) y 4 duplicados en el dock (`:191`-`:200`). Coincide con "12 DEMOS" (`:61`) y "12 demos propias" (`:326`, `:345`).
- `python3 -c "import re;h=open('web/index.html').read();j=open('web/app.js').read();ids=re.findall(r'\"([a-zA-Z][a-zA-Z0-9-]*)\"',j.split('var IDS')[1].split('});')[0]);print([i for i in ids if ('id=\"'+i+'\"') not in h])"`
  → `[]` (todos los IDs de `app.js:10-40` existen en el HTML).
- `grep -n 'url(\|@import\|https\?://' web/styles.css web/index.html web/app.js`
  → sin salida, exit 1 (sin recursos remotos ni rutas rotas por URL).
- `ls -la web/`
  → `app.js`, `index.html`, `styles.css`: los dos archivos enlazados por `index.html:9` y `:350` existen.
- `python3 -c "print(hex(0xE5901008), bytes.fromhex('0810 90e5').hex(), hex(int.from_bytes(bytes.fromhex('081091e5'),'little')))"`
  → `0xe5901008 081090e5 0xe5911008` (ver I6).

---

## 2. Resultados negativos (ataques lanzados que NO produjeron hallazgo)

- **D1 (32 bits primero):** `ARQUITECTURA.md:13`, `CPU.md:19-39`, `GO-WASM.md:9,143`,
  `FRAMEWORKS.md:25`, `CARGA-HLE.md:220`, `IDEAS-EXTERNAS.md:25` y
  `web/index.html:36-42` coinciden; AArch64 queda diferido/deshabilitado. Sin hallazgo.
- **D2 (js/wasm primario, wasip1 para CI/tests):** `GO-WASM.md:10,19,32,141-144`,
  `ARQUITECTURA.md:14,181`, `VISION.md:91`, `web/index.html:27-31,343-345`. Sin hallazgo.
- **D3 (demo propia primero):** `DECISIONES.md:12`, `CARGA-HLE.md:245-249,258-304`,
  `FRAMEWORKS.md:24,77`, `IDEAS-EXTERNAS.md:27,163`; el mockup dice explícitamente
  "12 demos propias (`demo.nucleo.*`), no juegos de terceros" (`web/index.html:345`).
  No hay ningún documento que presente un IPA real como hito actual. Sin hallazgo.
- **D4 (launcher + debugger visibles):** `web/index.html:76-96` (launcher) y
  `:219-338` (registros, memoria, pipeline, frameworks, arranque) están presentes y
  navegables; `app.js:78-115,132-136` implementa pestañas y selección. Sin hallazgo.
- **Arranque de iOS/kernel como hecho en los documentos:** al contrario, está
  explícitamente excluido (`CARGA-HLE.md:16`, `ARQUITECTURA.md:227`,
  `IDEAS-EXTERNAS.md:6,30-31,146-153`, `VISION.md:71-73`). Sin hallazgo en docs;
  el mockup sí (C2).
- **Uso de JIT como hecho en los documentos:** `GO-WASM.md:11,148`,
  `CPU.md:37,191`, `ARQUITECTURA.md:17,205,215` lo mantienen abierto/diferido; salvo
  el caso C1. Sin otro hallazgo.
- **Rutas y títulos del mockup:** `styles.css` y `app.js` existen; todos los IDs
  enlazados resuelven; no hay URLs externas. Sin hallazgo (salvo I6, dato interno).

---

## 3. Hallazgos CONFIRMADO (solo estos entran en la cola de reparación)

| ID | Sev. | Archivo:línea | Afirmación falsada y evidencia | Arreglo propuesto (pendiente al `builder`) |
| --- | --- | --- | --- | --- |
| C1 | **ALTA** | `docs/FRAMEWORKS.md:26`, `:139`, `:151` | D5 se da por cerrada y se atribuye a D2: `:26` incluye "**intérprete primero antes de cualquier optimización**" dentro de la celda "**CONFIRMADA (D2)**"; `:151` repite "D2 (... intérprete primero) fueron confirmadas por el usuario"; `:139` sentencia "**Sin JIT: la interpretación en Go es la única vía**". El patrón dice D5 **ABIERTA** (`DECISIONES.md:14,29-34`) y D2 cubre solo el destino (`DECISIONES.md:11`). `grep -n "ABIERTA..." docs/FRAMEWORKS.md` no muestra marca ABIERTA para estrategia de CPU. | Quitar "intérprete primero" de la fila D2 y de `:151`; en `:139` sustituir "la única vía" por "opción preferida mientras D5 sigue ABIERTA; el backend se elige con benchmark" (coherente con `GO-WASM.md:148`). |
| C2 | **MEDIA** | `web/index.html:319`, `:321`, `:323`, `:324` | El panel ARRANQUE representa un arranque de sistema: "SB=SECURE BOOT", "[SB] init · NÚCLEO/iOS v0.1.0", "[MMU] mapeando 0x00000000–0x00800000", "[DYLD] cargando libsystem.B.dylib". Eso contradice la HLE sin kernel ni boot chain (`IDEAS-EXTERNAS.md:30-31,146-147`), "arranque de kernel/iOS real" fuera de alcance (`CARGA-HLE.md:16`) y la demo sin dylibs externas obligatorias (`CARGA-HLE.md:271`). El pie `:337` ("datos ilustrativos") no evita que la UI muestre una cadena de arranque de iOS como si existiera. | Cambiar las etiquetas a eventos HLE de la demo: `[CORE] init NÚCLEO v0.1`, `[MAP] regiones de la demo`, `[REG] proveedores de símbolos`, `[HLE] Foundation/UIKit simulados`, manteniendo el disclaimer. |
| C3 | **MEDIA** | `web/index.html:287-299` (especialmente `:299`) | La instrumentación muestra "HILOS 4 / 12" como telemetría, además de pipeline de 5 etapas ("IF/ID/EX/MEM/WB"), "IPC 1.87" y "CACHÉ L1 96.4%". D6 está **ABIERTA** (`DECISIONES.md:15,35-37`) y el diseño prevé un intérprete con bucle cooperativo (`CPU.md:3,62-63`, `ARQUITECTURA.md:17-18`), sin MMU completa ni kernel (`CPU.md:126-128`). El mockup elige de facto la rama multi-hilo y una microarquitectura no prevista. | Sustituir "HILOS 4 / 12" por "HILOS 1 · D6 ABIERTA" o "— (no decidido)"; rotular pipeline/IPC/caché como "ilustrativo · no modelado" o retirar esos contadores hasta que D5/D6 se decidan. |
| C4 | **BAJA** | `docs/ARQUITECTURA.md:32` | "cumple el criterio de longitud y estructura descrito en la sección 8" — la sección 8 (`:187-196`) es "Hitos verificables para las fases 2 y 3" y no describe ningún criterio de longitud ni estructura. Referencia interna rota. | Cambiar "sección 8" por "secciones 0, 8 y 8bis" y citar el criterio real, o eliminar la frase de "hecho hoy". |
| C5 | **BAJA** | `docs/ARQUITECTURA.md:17,177,215` | Erratas verificadas por grep: "Preferencia del **orrector**" (`:17`, `:215`) por "orquestador"; "no por **fe**" (`:215`) por "no por fecha"; "Panel de consola, **COEP/COEP**" (`:177`) cuando `:183` escribe bien "COOP/COEP". | Corregir las tres cadenas. Afectan a legibilidad de decisiones A-05/A-06. |
| C6 | **BAJA** | `docs/CPU.md:25,28,29,61,69,165,189`; `docs/CARGA-HLE.md:104,120,158`; `docs/IDEAS-EXTERNAS.md:51,98` | Texto corrupto o sin traducir en tablas de decisión: "31 registros y **领域 de exception** más amplio" (`:25`), "Ajuste al **目标** iOS histórico" (`:28`), "**el superficie** de ABI" (`:29`), "abstracción compartida **reduces** discrepancias" (`:61`), "el cambio de costo entre **el bytes**" (`:69`), "tiene que **happen** en el host" (`:165`), "suele **diverges** del intérprete" (`:189"); además "Arranque **simplest**" (`CARGA-HLE.md:104`), "el **emulator**" (`:120`), "bibliotec**а**" con cirílica (`:158`), "Idea arquitectónica**Transferible**" (`IDEAS-EXTERNAS.md:51`) y "**descend** ARMv7 a bloques" (`:98`). Salida literal del grep en §1. | Limpiar las cadenas (traducir a español y borrar los caracteres CJK/cirílicos). No cambia el contenido técnico. |
| C7 | **BAJA** | `docs/ARQUITECTURA.md:5,238-239` | Estado en presente no revaluado: `:5` afirma "No existe implementación aún" y `:238-239` documenta "directorio vacío (solo `.` y `..`)" / "glob → No files found". `ls -la /home/rocky/Develop/Emular/IOS` devuelve ahora `go.mod`, `core/`, `cpu/`, `loader/`, `platform/`, `cmd/` y `build/` (creados a las 01:22–01:28, posteriores al documento). La afirmación puede haber sido cierta al escribirse, pero hoy no sostiene la evidencia que cita. | Fechar la afirmación ("a 2026-11-27 01:18 no existía código") o actualizar el estado de `ARQUITECTURA.md` antes de usarlo como entrada de la fase 2. |

**Total CONFIRMADO: 7** (1 alta, 2 medias, 4 bajas). Ninguno exige tocar los archivos auditados desde esta sesión: se entregan al orquestador para que los aplique `builder`.

---

## 4. Hallazgos INCIERTO (preguntas abiertas; NO van a la cola de reparación)

| ID | Archivo:línea | Pregunta / tensión | Qué necesito para confirmarlo |
| --- | --- | --- | --- |
| I1 | `docs/FRAMEWORKS.md:138`; `docs/GO-WASM.md:58` | "Asumir un único hilo de app" y "D2 no incluye hilos" eligen de facto una rama de D6 sin marcarla ABIERTA. Puede ser solo supuesto operativo de V1 (entonces es legítimo) o un cierre encubierto. | Que el autor declare explícitamente "supuesto temporal de V1, D6 sigue ABIERTA" o que el usuario confirme D6. |
| I2 | `docs/GO-WASM.md:106,133`; `docs/CPU.md:126-128` | GO-WASM habla de "MMU" en el núcleo y en tests; CPU.md descarta "MMU completa" y prescribe traducción ligera. Puede ser la misma cosa con distinto nombre. | Una frase en GO-WASM que diga "MMU ligera por regiones, no MMU completa" o una corrección del alcance. |
| I3 | `docs/IDEAS-EXTERNAS.md:63,95-98` vs `:178`; `docs/CPU.md:209` | A6 ("descender ARMv7 a bloques de WASM y reutilizarlos") está etiquetada `HITO-32`, pero `:178` deja la caché de bloques como ABIERTA y CPU.md difiere la recompilación hasta medir. | Re etiquetar A6 como `DIFERIDO`/`ABIERTA` o demostrar con perfil que entra en el primer hito. |
| I4 | `docs/ARQUITECTURA.md:42,56,143` | "Los bytes del IPA se mapeadan una sola vez", "PuertoArchivos: selector del IPA" y "El usuario entrega un IPA (o se selecciona el bundle demo)" presentan el IPA como ruta normal junto a la demo, difuminando la precedencia D3 (aunque `:15,193,217` lo difieren a V3). | Reordenar `:143` a "se selecciona la demo (A-03); el IPA es V3" y condicionar `:56` a fase posterior. |
| I5 | `docs/IDEAS-EXTERNAS.md:38-39` | La salida literal documentada del `find` era "(no output)"; al ejecutarla ahora devuelve `/home/rocky/Develop/Emular/IOS/docs/INDICE.md`. Verosímilmente el índice se creó después, pero la evidencia ya no reproduce. (No se audita el contenido de INDICE.md por encargo.) | Fechar la salida o repetir el comando acotado a `/home/rocky/Develop/Research`. |
| I6 | `web/index.html:259-261` | El desensamblado muestra `ldr r1, [r0,#8]` con bytes `08 10 91 E5`; `0xE5911008` codifica `ldr r1, [r1,#8]`. Para `[r0,#8]` sería `08 10 90 E5` (`0xE5901008`). Cálculo verificado en §1. Siendo mockup con "valores de muestra", es una errata de detalle, no un fallo funcional. | Ajustar los bytes a `08 10 90 E5` si se quiere que el debugger ilustre una codificación correcta. |

**Total INCIERTO: 6.**

---

## 5. Recomendación final

**RECHAZAR el cierre de la Fase 0 tal como está**, por C1 (D5 dada por cerrada) y por
C2/C3 (el mockup representa arranque de iOS y multi-hilo cuando ambas cosas están
fuera de lo decidido). Condiciones verificables para aprobar:

1. `grep -n "intérprete primero\|Sin JIT" docs/FRAMEWORKS.md` → ninguna línea que lo
   atribuya a D2 ni que diga "la única vía"; debe aparecer "D5 ABIERTA".
2. `grep -n "SECURE BOOT\|\[DYLD\]\|\[MMU\]\|HILOS" web/index.html` → sin coincidencias
   de arranque de sistema ni de contador de hilos decidido.
3. C4–C7 corregidos y reverificados con los mismos `grep` de §1.
4. I1–I4 respondidos por el autor del documento (o por el usuario en el caso de D6).
5. Una nueva ronda de `critico` (sesión nueva: el artefacto habrá cambiado) con el
   mismo patrón `DECISIONES.md:8-15,29-37`.

---

## 6. Verificación del entregable

Comandos ejecutados tras escribir este informe; salida literal en el apéndice:

- `wc -l docs/AUDITORIA-FASE0.md`
- `grep -c CONFIRMADO docs/AUDITORIA-FASE0.md`

### Apéndice — salida literal de la verificación

Comandos ejecutados en `/home/rocky/Develop/Emular/IOS` tras escribir el informe:

```
$ wc -l docs/AUDITORIA-FASE0.md
131 docs/AUDITORIA-FASE0.md

$ grep -c CONFIRMADO docs/AUDITORIA-FASE0.md
3

$ grep -c INCIERTO docs/AUDITORIA-FASE0.md
3
```

Nota: `grep -c` cuenta **líneas**, no hallazgos. Los recuentos semánticos son
**7 hallazgos CONFIRMADO** (C1–C7, §3) y **6 hallazgos INCIERTO** (I1–I6, §4).
Los criterios del encargo (`wc -l >= 80` y `grep -c CONFIRMADO >= 1`) se cumplen:
131 ≥ 80 y 3 ≥ 1.

No se modificó ninguno de los 11 archivos auditados; solo se creó este informe.
La cola de 8 subagentes y el servidor del puerto 8765 quedan fuera de este encargo:
no era auditoría HTTP ni coordinación de frentes.

### Verificación final (tras las correcciones de erratas propias)

```
$ wc -l docs/AUDITORIA-FASE0.md
168 docs/AUDITORIA-FASE0.md

$ grep -c CONFIRMADO docs/AUDITORIA-FASE0.md
7
```

Ambos criterios del encargo se cumplen en el estado final: 168 ≥ 80 y 7 ≥ 1.
El bloque anterior registró la primera ejecución; este registra la definitiva.
