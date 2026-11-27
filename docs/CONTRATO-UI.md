# CONTRATO-UI — Estado del motor ↔ IDs del debugger

**Resumen.** Este documento fija, sin código, el contrato entre el estado del
motor (`core`, `cpu`, `loader`) y los identificadores estables del debugger en
`web/index.html`. Define qué dato alimenta cada ID, en qué formato y cuándo se
actualiza; el vocabulario de categorías de evento; la cadencia de refresco
(paso / frame / límite de frecuencia); cómo reflejar las decisiones confirmadas
(D5 intérprete para V1/V3 con recompilación a WASM solo si un benchmark la
justifica; D6 un solo hilo cooperativo, `SharedArrayBuffer` y workers diferidos)
sin fingir telemetría; y los criterios de
degradación cuando un módulo no está cargado. Es la especificación que la Fase 3
debe propagar a los frentes que enlacen Go/WASM con el DOM. No modifica el HTML.

**Estado de la especificación.** Propuesta vinculante para la Fase 3, derivada
del código existente (Fase 2). No es código ejecutable. Donde el código actual
no ofrece un dato, el contrato prescribe silencio o etiqueta explícita de
"no modelado", nunca un valor inventado.

---

## 1. Alcance y delimitación

**Entran:** `web/index.html` (IDs y estructura), `web/app.js` (superficie
`window.NucleoUI` y tabla `IDS`), `core/*.go` (estado, registros, memoria,
diagnóstico), `cpu/*.go` (decodificación e intérprete), `loader/*.go` (imagen y
símbolos) y `platform/*.go` (vocabulario y adaptadores js/wasm, wasip1, nativo).

**No entran:** `web/styles.css` (presentación), `web/wasm_exec.js` y
`web/arranque.js` (infraestructura de arranque, sin estado de motor), Tests
(excepto como evidencia de comportamiento), IPA reales, firmware, kernel y
cualquier código fuente de proyecto externo (prohibido por AGENTS.md).

**Cobertia previa.** No hay investigación registrada: el directorio
`/home/rocky/Develop/Research` está vacío y el script
`search_research.py` no existe en las rutas consultadas. Este documento es el
primero sobre el tema; no hay hallazgos previos que citar.

---

## 2. Inventario: ID del DOM → fuente → formato → actualización

Los IDs son los congelados en `web/app.js:10-40` y `web/index.html`. El adaptador
`js.go:14-33` ya cachea siete de ellos; el resto se añade en Fase 3 sin cambiar
los nombres. Ningún ID puede renombrarse: son la superficie pública estable.

| ID del DOM | Fuente de datos | Formato | Cuándo se actualiza |
| --- | --- | --- | --- |
| `#engine-state` | `platform.Publicar(CategoriaEstado, …)` ← `core.Estado` | Texto libre, p. ej. `js/wasm · wasip1 listo`; prefijos reconocidos por `nivelEstado` (`ok`/`listo`/`ready` → verde) | Solo al cambio de estado (`Apagado`, `Listo`, `Cargando`, `Ejecutando`, `Pausado`, `Error`). Nunca por frame. |
| `#engine-led` | Derivado del mismo evento `ESTADO` | Clase `led--green` si `nivelEstado` devuelve `ok`, si no `led--amber` | Junto a `#engine-state`, en el mismo evento. |
| `#target-select` | Configuración estática D1 (`armv7` seleccionado; `aarch64` deshabilitado) | Valor de `<select>`: `armv7` \| `aarch64` | Solo por `NucleoUI.setTarget`, y solo si la opción no está deshabilitada (`app.js:166-172`). No es telemetría. |
| `#session-clock`, `#device-clock`, `#home-greeting` | Reloj del host (`Date`), no del motor | `HH:MM:SS`, `H:MM`, `DÍA D DE MES` | Cada 1000 ms (`app.js:186`). El motor no debe escribirlos. |
| `#selected-app`, `#selected-bundle`, `#app-readout` | Selección del launcher → `loader.Imagen` (`id`, `bundle`) | Nombre de app, identificador `demo.nucleo.*`, y estado `sin proceso` cuando no hay imagen | Al pulsar una app (`app.js:118-130`) o al cargar una imagen (`CategoriaApp`/`CategoriaBundle`/`CategoriaAppLectura`). |
| `#device-meta`, `#page-dots`, `#dock`, `#disclaimer` | Constantes de la maqueta (12 demos, 320×568 @2x, D1/D2/D3) | Texto estático | Nunca. Si cambia, es un cambio de diseño, no de estado. |
| `#register-grid` (`reg-r0`…`reg-r9`, `reg-lr`, `reg-sp`, `reg-pc`, `reg-cpsr`) | `core.Registros` (banco ARMv7 A32/Thumb) | Hexadecimal de 32 bits con prefijo `0x` y 8 dígitos, p. ej. `0x000102A4` | **Por paso de instrucción** (Fase 3). Si el intérprete aún no publica banco, conservar el valor de muestra y marcar el panel como ilustrativo. |
| `#disassembly` | `cpu.Decodificador` (dirección, bytes, mnemónico, operandos) | `ADDR` + bytes separados por espacios + `op` + `args` | **Por paso**, sincronizado con `#register-grid` y el contador de ciclos. |
| `#memory-dump` | `core.Memoria32` | 16 bytes/línea en hex; `mem-row__addr`, `mem-row__hex`, `mem-row__ascii` | **Por frame**, con límite de frecuencia (§4). Nunca por byte escrito. |
| `#pipeline-view` | Sin fuente: pipeline de 5 etapas no modelado | Etiquetas IF/ID/EX/MEM/WB y barras ilustrativas | Nunca con datos del motor en Fase 3. El pipeline no está modelado y D5 fija el intérprete para V1/V3. |
| `#counter-cycles` | `CategoriaCiclos` ← contador del intérprete | Entero agrupado por miles, p. ej. `1 284 019` | Por frame con límite; **solo si** el contador es real. Si no, mostrar `—` y nota `ilustrativo`. |
| `#counter-ipc`, `#counter-cache` | Sin fuente: derivados de un pipeline no modelado | Número decimal / porcentaje | Igual que `#counter-cycles`; hoy deben permanecer como `ilustrativo · no modelado`. |
| `#counter-threads` | Decisión D6 (CONFIRMADA: un solo hilo cooperativo) | Literal `1 · cooperativo` | Estático; nunca un recuento de hilos falso ni `SharedArrayBuffer` (diferido). |
| `#framework-list` | Proveedores HLE (`CategoriaDyld`, eventos `hle`) | Estados `CARGANDO`, `DIFERIDO`, `PENDIENTE` con puntos `ok`/`lazy`/`pending` | Al evento `hle` por framework; una sola vez por transición de estado. |
| `#boot-log` (`#panel-boot`) | Cualquier categoría no instrumentada del §3 | `<li>` con `mm.sss`, `[TAG]` y mensaje | Al evento, con tope de líneas (§4). Orden de llegada, nunca reordenado. |
| `#tick-value` | Latido de UI, no del motor | `0xXXXX` | Temporizador de 900 ms (`app.js:140-146`). En Fase 3 puede pasar a derivarse del frame, con límite. |
| `#panel-tabs`, `#panel-*` | Interacción del usuario (`app.js:78-115`) | `hidden` + `aria-selected` + `is-active` | Al cambiar de pestaña. El motor no las controla. |

---

## 3. Vocabulario de categorías de evento

### 3.1 Vocabulario solicitado para la Fase 3

Se adopta, como capa de presentación, este vocabulario de seis categorías:
`carga`, `cpu`, `memoria`, `no-implementado`, `hle`, `wasm`. Su significado es:

| Categoría | Alcance | Destino visual |
| --- | --- | --- |
| `carga` | Lectura y aplicación de la demo: segmentos, símbolos, imagen | `#boot-log`, `#selected-bundle`, `#device-meta` |
| `cpu` | Decodificación, paso de instrucción, cambio de registros | `#register-grid`, `#disassembly`, `#counter-cycles` |
| `memoria` | Lecturas/escrituras, direcciones inválidas, regiones | `#memory-dump`, `#boot-log` |
| `no-implementado` | Instrucción, framework o subsistema sin implementar | `#boot-log` con etiqueta visible; nunca valor por defecto silencioso |
| `hle` | Proveedores proporcionados por el emulador (Foundation, UIKit…) | `#framework-list`, `#boot-log` |
| `wasm` | Arranque y estado js/wasm / wasip1 | `#engine-state`, `#engine-led`, `#boot-log` |

### 3.2 Correspondencia con el vocabulario real del código

`platform/contrato.go:13-28` define hoy **catorce** constantes en mayúsculas.
Las seis etiquetas anteriores son una normalización de UI, **no** constantes
existentes. El puente propuesto es:

| Etiqueta UI | Constante(s) actual(es) | Evidencia |
| --- | --- | --- |
| `carga` | `CategoriaDemo` (`DEMO`), `CategoriaArranque` (`SB`); el cargador ya emite la cadena literal `carga` | `loader/cargador.go:82`, `platform/contrato.go:14-19` |
| `cpu` | `CategoriaCPU` (`CPU`) | `platform/contrato.go:15` |
| `memoria` | `CategoriaMMU` (`MMU`); el diagnóstico usa la cadena literal `memoria` | `platform/contrato.go:16`, `core/diagnostico_test.go` |
| `no-implementado` | Sin constante propia; hoy cae en `CategoriaSistema` (`SYS`) | `platform/contrato.go:21`, `platform/wasi.go:26-27` |
| `hle` | `CategoriaDyld` (`DYLD`) y estados de `#framework-list` | `platform/contrato.go:17`, `web/index.html:305-315` |
| `wasm` | `CategoriaWASI` (`WASI`) y `CategoriaEstado` (`ESTADO`) | `platform/contrato.go:18,22`, `platform/js.go:86` |

Además existen `CategoriaGPU`, `CategoriaTick`, `CategoriaCiclos`, `CategoriaApp`,
`CategoriaBundle` y `CategoriaAppLectura` (`platform/contrato.go:20,23-27`), que
se conservan como destinos instrumentados: `js.go:26-33` los mapea a IDs
concretos y el resto de categorías se envían a `#boot-log` (`js.go:96-103`).
`CategoriaConocida` valida el vocabulario (`contrato.go:49-57`).

**Pregunta abierta:** ¿se añaden las seis etiquetas como constantes canónicas en
`platform` o se normalizan en el adaptador? Mientras no se decida, el motor debe
publicar con las constantes actuales y el adaptador traducir; nunca publicar una
etiqueta no reconocida, porque `wasi.go` la sustituiría por `SYS` y se perdería
la distinción.

---

## 4. Política de actualización

**Por paso.** Registros, desensamblado y contador de ciclos se refrescan en el
mismo paso de instrucción, como un único lote coherente. Un paso sin Evento
`cpu` no debe dejar registros a medias. El lote es atómico desde el punto de
vista del observador: o se actualizan los tres a la vez o ninguno.

**Por frame.** Memoria, contadores derivados y latido se refrescan una vez por
frame de presentación, después de que el lote de pasos del frame haya termi-
nado. Esto evita SSR (múltiples escrituras del mismo ID en un frame) y mantiene
`#memory-dump` legible.

**Límite de frecuencia.** Se aplica un techo de 10 Hz (≈100 ms) a los paneles
de alta frecuencia (`#memory-dump`, `#counter-*`, `#tick-value`) y de 4 Hz a
`#boot-log`. El evento `ESTADO` no tiene límite: es poco frecuente y debe verse
siempre. El latido actual de 900 ms (`app.js:141-145`) ya cumple el techo; en
Fase 3 se sustituye por el reloj de frame con el mismo tope. Si llegan más
eventos que el límite, se conserva el último estado y se descartan los
intermedios: Para el log se conservan las primeras N líneas y se añade un
marcador de truncamiento; N se fija en la Fase 3 según el tamaño del panel.

**Regla de prioridad.** `ESTADO` > `carga` > `cpu` > `memoria` > `hle` > `wasm`
> `no-implementado`. Si en un frame hay más actualizaciones que las permitidas,
se sirven en ese orden. `no-implementado` nunca se pierde del todo: aunque no
entre en el panel, debe quedar trazado en `#boot-log`.

---

## 5. Decisiones confirmadas (D5, D6) sin telemetría fingida

D5 está **CONFIRMADA** (intérprete para V1 y V3; recompilación a WASM solo si un
benchmark la justifica) y D6 está **CONFIRMADA** (un solo hilo cooperativo;
`SharedArrayBuffer` y workers diferidos), según `docs/DECISIONES.md`. El contrato
exige **no inferir ni simular** efectos no modelados:

- `#counter-threads` muestra literalmente `1 · cooperativo`. Nunca un número de
  hilos distinto de uno, nunca `SharedArrayBuffer` (diferido por D6).
- `#pipeline-view` permanece con la nota `ilustrativo · no modelado`. La
  existencia de etapas IF/ID/EX/MEM/WB en el mockup no implica que el motor las
  ejecute; D5 fija el intérprete para V1/V3, sin etapas de pipeline modeladas.
- `#counter-ipc` y `#counter-cache` se muestran como `—` con la nota
  `no modelado` en cuanto el motor esté cargado. El hecho de que hoy tengan
  valores de muestra (`1.87`, `96.4%`) es una propiedad de la maqueta, no una
  fuente de datos.
- `#counter-cycles` sí puede ser real: `CategoriaCiclos` ya tiene destino
  (`js.go:29`). Si el contador existe, se muestra; si no, `—`.
- `#disclaimer` y las notas `datos ilustrativos · sin emulación real` se
  conservan hasta que la Fase 3 demuestre emulación real con un comando y su
  salida. La etiqueta "TELEMETRÍA EN VIVO" (`index.html:223`) solo es veraz
  cuando al menos un ID del §2 proviene del motor.
- D5 y D6 están registradas en `docs/DECISIONES.md` y propagadas a este
  contrato; no se reabren. El debugger nunca es el lugar donde se "decide" una
  decisión confirmada mostrando un valor por defecto.

---

## 6. Criterios de degradación

El núcleo no debe detenerse por fallos de presentación. `js.go:83` ya protege
`Publicar` con `recover()`; `Nuevo` (`js.go:44-78`) tolera DOM ausente, IDs
faltantes y `window.NucleoUI` ausente.

1. **Dominio o documento ausente:** el adaptador no cachea nodos y `Publicar`
   se convierte en solo-consola (`js.go:96-103`). El motor sigue funcionando.
2. **ID faltante:** `ponerTexto` lo busca de nuevo y, si no existe, descarta la
   actualización sin error (`js.go:181-195`). No se crea el nodo; no se lanza
   excepción; se registra la categoría en `console.log`.
3. **`NucleoUI` ausente o incompleto:** `llamarUI` devuelve falso (`js.go:167-178`)
   y se usa la escritura directa al nodo. `setEngineState` (que controla el LED)
   se degrada a `setText`: el texto cambia, el LED queda en su estado anterior.
4. **Módulo `core`/`cpu`/`loader` no cargado (target nativo):** `platform` devuelve
   `ErrEntornoNoDisponible` (`contrato.go:76-78`); el adaptador nativo no tiene
   superficie de salida (`nativo.go`, `nativo_test.go:22`). Los paneles quedan
   con sus valores de muestra y `#engine-state` debe decir `sin superficie`,
   nunca `js/wasm listo`.
5. **Demo no disponible:** `LeerDemo` devuelve `ErrDemoNoDisponible`
   (`contrato.go:80-81`, `js.go:151`). `#selected-app` → `—`, `#selected-bundle`
   → `sin proceso`. No se carga una imagen vacía ni se inventa un bundle.
6. **Categoría desconocida:** se normaliza a `SYS` en wasip1 (`wasi.go:26-27`) y
   en js cae al `#boot-log`. No se Silva: queda trazada como `[SYS]`.
7. **Diagnóstico nulo o typed-nil:** `core.diagnosticoNulo` lo detecta
   (`diagnostico.go:22-36`) y `Evento` se omite sin pánico (`diagnostico.go:40-45`).
   El debugger debe reflejar ausencia de telemetría, no un evento vacío.
8. **Desbordamiento de eventos:** se aplica el límite del §4. Es preferible
   perder eventos intermedios a bloquear el bucle de presentación o crecer sin
   tope. `#boot-log` lleva marcador de truncamiento.

---

## 7. Criterios de aceptación de la Fase 3

- Toda actualización de un ID del §2 procede de una fuente del §2; ningún valor
  de muestra se presenta como dato del motor.
- Un cambio de `core.Estado` se refleja en `#engine-state` y `#engine-led` en el
  mismo evento, con el comando y la salida literal pegados en el informe.
- Registros, desensamblado y ciclos se actualizan en el mismo lote por paso.
- D5 y D6 se reflejan como decisiones confirmadas (intérprete y hilo
  cooperativo); no aparece telemetría derivada de la recompilación ni de hilos.
- Con `NucleoUI` eliminado del DOM y con un ID borrado, el motor sigue avanzando
  y la traza aparece en consola: se verifica con el servidor del puerto 8765.
- `docs/DECISIONES.md` sigue siendo el registro canónico; este contrato se
  actualiza cuando cambie una decisión, nunca al revés.

---

## 8. Incertidumbre

- No se ha podido ejecutar la cobertura previa: el script de búsqueda no existe
  en las dos rutas probadas y el directorio de investigación está vacío.
- No se ha leído `core/registros.go` ni `cpu/interprete.go` en detalle: los
  nombres de registro y la existencia de un contador de ciclos real se infieren
  de los IDs del HTML y de `CategoriaCiclos`. La Fase 3 debe confirmarlos antes
  de publicar `#counter-cycles` como real.
- No se ha definido el tamaño máximo de `#boot-log` ni la frecuencia exacta de
  refresco de memoria: se proponen 10 Hz y 4 Hz, pero requieren validación con
  el presupuesto de RAM (764 MiB) y con `tcr` en pruebas.
- La decisión de si las seis etiquetas del §3.1 se convierten en constantes de
  `platform` o se normalizan en el adaptador sigue abierta.
- No se verifica aquí el comportamiento del servidor en el puerto 8765; es
  competencia de la verificación de Fase 1/3, no de este contrato.
