# Arquitectura conceptual del emulador de iOS en el navegador (Go → WASM)

> **Resumen ejecutivo.** Este documento describe el blueprint, en conceptos y sin código, de un emulador de aplicaciones iOS pensado para ejecutarse en un navegador con el núcleo compilado desde Go a WebAssembly. La apuesta central es separar un **núcleo determinista y portable** (carga Mach-O, memoria de invitado, CPU, planificación y capa HLE) de un **borde de navegador** que posee todo lo que el WASM no puede hacer por sí solo: canvas, audio, entrada táctil, selector de archivos y persistencia. Se toman ideas de touchHLE (HLE de frameworks en lugar de emular el kernel; JIT; Objective-C runtime), arm64js (MMU/TLB, GICv3, timer genérico, MMIO) y arm64-jit-vm-wasm (traducción de A64 a WASM en tiempo de ejecución), sin copiar código. El usuario ha confirmado las seis decisiones (2026-11-27): **32-bit primero** (ARMv7, A32+Thumb; AArch64 como meta posterior), **navegador js/wasm primario con `wasip1` para CI y tests**, **apps.demo propias primero e IPA reales después**, **launcher y debugger visibles**, **intérprete para V1 y V3** (recompilación a WASM solo si un benchmark la justifica) y **un solo hilo cooperativo** (`SharedArrayBuffer` y workers diferidos a fase posterior).

**Estado:** plano de arquitectura, fase 1, con D1–D6 confirmadas por el usuario (sección 0). A 2026-11-27 01:18 no existía código; véase `docs/ESTADO.md` para el estado actual. Todo lo aquí escrito es diseño verificable por inspección documental, no por ejecución de un emulador.

---

## 0. Decisiones: CONFIRMADAS (D1–D6, 2026-11-27)

| ID / estado | Decisión | Valor confirmado o impacto en el diseño | Alternativa / nota |
|---|---|---|---|
| A-01 **CONFIRMADA** | Bitness del target | **32-bit primero**: ARMv7, A32 + Thumb. Ancho de puntero de invitado 32, Mach-O 32-bit y juego de registros A32 | AArch64 queda como **meta posterior**; `ContratoMemoria` conserva el parámetro de ancho para no reescribir el núcleo |
| A-02 **CONFIRMADA** | Destino de ejecución | **Navegador js/wasm como destino primario**, con **`wasip1` para CI y tests** | `PuenteWASM` tiene adaptador de navegador y adaptador WASI delgado; en WASI el frame se verifica por volcado/aserción, no por canvas |
| A-03 **CONFIRMADA** | Corpus de pruebas | **Apps.demo propias primero**; IPA reales después | `CargaMachO` empieza con bundles controlados y símbolos conocidos; firma, code signing y dependencias dinámicas se posponen a V3 |
| A-04 **CONFIRMADA** | Alcance del diseño visible | **Launcher y debugger visibles**: selección de demo en el arranque y panel con registros, memoria, símbolos HLE y contadores | *Supuesto declarado:* el alcance visible inicial es framebuffer plano + overlays de launcher/debugger; la composición UIKit fiel sigue diferida |
| A-05 **CONFIRMADA** (2026-11-27) | Estrategia de ejecución | **Intérprete para V1 y V3**; recompilación a WASM solo si un benchmark la justifica | `BackendInterpretado` tras `ContratoCPU`; el backend de recompilación queda como fase posterior |
| A-06 **CONFIRMADA** (2026-11-27) | Modelo de concurrencia | **Un solo hilo cooperativo** para V1–V3 | `SharedArrayBuffer`, workers y cabeceras COOP/COEP diferidos a fase posterior |

> Regla de trabajo: A-01…A-06 están **confirmadas** (2026-11-27) y sus valores son vinculantes para V1–V3. La recompilación a WASM y los hilos quedan como fase posterior que debe justificarse con evidencia (benchmark) antes de proponerse.

---

## 1. Objetivo y criterio de "hecho"

- **Objetivo:** entregar un emulador donde un binario de aplicación iOS de 32-bit se cargue, se ejecute y produzca salida visual y sonora dentro de una pestaña del navegador, con launcher y debugger visibles y con el mínimo privilegio posible concedido al código invitado.
- **Criterio verificable (cuando exista implementación):**
  1. `go test ./...` pasa con fixtures sintéticos de `CargaMachO` y del dispatcher HLE, tanto en compilación nativa como con `GOOS=wasip1 GOARCH=wasm go test ./...`.
  2. La página carga, instancia el WASM y muestra un patrón de prueba en canvas; la consola reporta `ENTRY alcanzado`.
  3. La **app.demo propia corre en V1** y produce un frame reconocible; V2 añade el target `wasip1` a CI/tests y el debugger expone registros y símbolos HLE.
  4. El reporte de cobertura HLE lista qué símbolos están implementados y cuáles dispararon `LlamadaNoImplementada`.
- **Hecho *hoy*:** este documento existe y está estructurado en las secciones 0, 8 y 8bis.

---

## 2. Principios arquitectónicos

1. **HLE antes que sistema operativo completo.** Se reimplementa la interfaz que la app consume (frameworks), no el kernel. Idea tomada de touchHLE: el emulador *es* iOS de cara al binario.
2. **El núcleo no toca el DOM.** Toda llamada a Web API cruza un único puente (`PuenteWASM`). Esto hace el núcleo auditable y permite el adaptador `wasip1` confirmado en A-02 sin tocar la lógica de emulación.
3. **Un solo contrato por frontera.** Cada paso del flujo tiene un contrato conceptual con nombre, de modo que sustituir un backend (intérprete→recompilador WASM, framebuffer→composición) no altere a sus vecinos; toda sustitución es extensión futura justificada por benchmark.
4. **Degradación explícita.** Una llamada HLE no implementada no se calla: se convierte en un evento de diagnóstico. Es preferible una app incompleta y diagnóstica que un crash opaco.
5. **Cero copias en la ruta caliente.** Frame y audio viajan por buffers compartidos; los bytes del IPA se mapeadan una sola vez.
6. **Bitness como parámetro, no como rama.** La memoria de invitado expone una noción de ancho de dirección; el cargador y la CPU consultan esa noción. A-01 fija 32-bit para V1–V3 y deja AArch64 como meta posterior sin reescribir el núcleo.

---

## 3. Mapa de módulos y responsabilidades

| Módulo | Capa | Responsabilidad | No hace |
|---|---|---|---|
| `ShellNavegador` | Navegador | Arranque de la página, instanciación del WASM, layout del canvas, bucle `requestAnimationFrame`, panel de diagnóstico | No interpreta binarios ni decide semántica de frameworks |
| `PuenteWASM` | Navegador ↔ núcleo | Único punto de cruce: imports del host (reloj, aleatorio, archivo, audio, log), exports del núcleo (cargar, pasar a ejecución, consultar estado), creación de arenas compartidas | No contiene lógica de emulación |
| `PuertoGrafico` | Navegador | Presentación del frame en WebGL2/WebGPU sobre canvas, redimensionado, sincronía con vsync | No dibuja widgets de la app; solo presenta píxeles |
| `PuertoEntrada` | Navegador | Pointer/Touch/Keyboard → eventos normalizados al espacio de coordenadas del invitado; sensors si el dispositivo los expone | No decide qué control recibe el evento |
| `PuertoAudio` | Navegador | Sumidero Web Audio (AudioWorklet) que consume el ring buffer PCM del núcleo | No mezcla sonidos de la app; solo entrega PCM al dispositivo |
| `PuertoArchivos` | Navegador | Selector / drag&drop del IPA, acceso a recursos del bundle y persistencia en IndexedDB | No parsea Mach-O |
| `MotorEmulacion` | Núcleo | Máquina de estados `APAGADO → ARRANQUE → CARGA → EJECUCION ↔ PAUSA → REINICIO`; orquesta a todos los demás módulos y publica el estado al puente | No implementa frameworks ni decodifica instrucciones |
| `CargaMachO` | Núcleo | Parsea cabecera y comandos de carga, mapea segmentos, resuelve símbolos importados contra `RegistroFramework`, entrega `ImagenCargada` | No ejecuta código |
| `Memoria` | Núcleo | Espacio de direcciones del invitado: regiones, permisos, asignación, validación de punteros, ancho de dirección parametrizado | No interpreta el significado de los bytes |
| `CPU` | Núcleo | Ejecución de instrucciones ARM tras un `ContratoCPU`; aloja `BackendInterpretado` en V1–V3 | No gestiona hilos ni frameworks; el backend de recompilación es fase posterior |
| `Planificador` | Núcleo | Hilos/tareas del invitado, rodajas de tiempo, disparo de timers, entrega de interrupciones | No decide prioridad de UI fuera de las reglas que recibe de HLE |
| `Dispositivos` | Núcleo | MMIO: Timer genérico y controlador de interrupciones (idea arm64js/GICv3), UART de diagnóstico; conjunto mínimo en perfil HLE | No emula GPU ni almacenamiento masivo en V1 |
| `RegistroFramework` | Núcleo HLE | Tabla nombre-de-símbolo → implementación; responsable de reportar huecos | No implementa cada función por sí mismo |
| `TraductorObjC` | Núcleo HLE | Clases, selectores y despacho de mensajes Objective-C; puente entre UIKit y la lógica de la app | No compila Objective-C |
| `FrameworkFoundation` / `FrameworkUIKit` / `FrameworkOpenGLES` / `FrameworkOpenAL` | Núcleo HLE | Reimplementación de la API que la app invoca; cada una con su dominio y su superficie de símbolos | No llaman al DOM directamente; piden al puente |
| `CicloRunLoop` | Núcleo HLE | Bucle principal de la aplicación (equivalente a `UIApplication`/`CFRunLoop`): integra entrada, timers y render | No posee el bucle del navegador |
| `PuenteRender` | Núcleo → navegador | Publica descriptor de frame (puntero, stride, formato, región sucia) al buffer compartido | No sube texturas a la GPU |
| `PuenteAudio` | Núcleo → navegador | Escribe PCM en ring buffer compartido y publica posición/available | No abre el dispositivo de sonido |
| `Diagnostico` | Transversal | Logs, contadores (instrucciones/segundo, cobertura HLE), errores y eventos `LlamadaNoImplementada` hacia `ShellNavegador` | No altera el estado de ejecución por iniciativa propia |

---

## 4. Diagrama conceptual

```mermaid
flowchart LR
  subgraph NAV["Navegador (JS + Web APIs)"]
    UI[ShellNavegador]
    PW[PuenteWASM]
    PF[PuertoGrafico]
    PE[PuertoEntrada]
    PA[PuertoAudio]
    FS[PuertoArchivos]
  end
  subgraph CORE["Núcleo Go → WASM"]
    MOT[MotorEmulacion]
    LD[CargaMachO]
    MEM[Memoria]
    CPU[CPU: intérprete A32/Thumb]
    SCH[Planificador]
    DEV[Dispositivos MMIO]
    REG[RegistroFramework]
    OBJ[TraductorObjC]
    FW[Frameworks HLE]
    RL[CicloRunLoop]
    RG[PuenteRender]
    RA[PuenteAudio]
    DG[Diagnostico]
  end
  UI --> PW
  PF --> PW
  PE --> PW
  PA --> PW
  FS --> PW
  PW <--> MOT
  MOT --> LD
  LD --> MEM
  LD --> REG
  MOT --> SCH
  SCH --> CPU
  SCH --> DEV
  CPU <--> MEM
  CPU --> REG
  REG --> OBJ
  REG --> FW
  FW --> RL
  OBJ --> RL
  RL --> RG
  RL --> RA
  RG --> PW
  RA --> PW
  CPU --> DG
  FW --> DG
  DG --> PW
```

Versión textual de respaldo (si Mermaid no renderiza):

```
[Nav] Shell ──> PuenteWASM <──> MotorEmulacion [WASM]
[Nav] Graficos/Entrada/Audio/Archivos ──> PuenteWASM
Motor ──> CargaMachO ──> Memoria ──> Cpu <── Planificador ──> Dispositivos
Cpu ──> RegistroFramework ──> TraductorObjC + Frameworks ──> CicloRunLoop
CicloRunLoop ──> PuenteRender / PuenteAudio ──> PuenteWASM ──> Canvas / AudioWorklet
Cpu + Frameworks ──> Diagnostico ──> PuenteWASM ──> Panel de consola
```

---

## 5. Flujo de datos: arranque → carga → ejecución → render

1. **Arranque.** `ShellNavegador` crea canvas, audio y selector de archivos; instancia el módulo WASM; reserva dos arenas compartidas (frame y PCM) y registra los imports del host. `MotorEmulacion` pasa a `ARRANQUE`: construye el mapa de memoria inicial, el `RegistroFramework` con los símbolos ya implementados y el `Planificador`. Si A-02 deriva a WASI, este paso se rehace con pipes en lugar de imports de navegador.
2. **Carga.** El usuario entrega un IPA (o se selecciona el bundle demo, A-03). `PuertoArchivos` entrega los bytes una sola vez. `CargaMachO` lee la cabecera, decide el ancho de dirección (A-01), mapea segmentos en `Memoria`, enlaza los símbolos importados contra `RegistroFramework` y produce `ImagenCargada` con punto de entrada, mapa y dependencias. Los huecos se convierten en eventos de `Diagnostico`, no en un fallo silencioso.
3. **Ejecución.** `MotorEmulacion` pasa a `EJECUCION`. `Planificador` selecciona la tarea de entrada en el único hilo cooperativo; `CPU` avanza instrucciones; cada llamada a framework se resuelve en `RegistroFramework`, pasa por `TraductorObjC` cuando corresponde y termina en el `CicloRunLoop`. Los timers y las interrupciones de `Dispositivos` alimentan al planificador. Un símbolo no implementado emite `LlamadaNoImplementada` y la ejecución continúa con un resultado degradado.
4. **Render.** El dibujo de `FrameworkOpenGLES`/CoreGraphics cae en un framebuffer de invitado. `PuenteRender` publica un descriptor (puntero, stride, formato, región sucia) en la arena compartida; `ShellNavegador`, en su `requestAnimationFrame`, lo lee y `PuertoGrafico` lo presenta. El audio sigue el espejo: `PuenteAudio` escribe PCM y `PuertoAudio` lo consume en AudioWorklet. Si A-04 elige UIKit fiel, entre `CicloRunLoop` y `PuenteRender` se inserta una etapa de composición de capas sin tocar el contrato de entrega.

---

## 6. Contratos conceptuales entre módulos (nombres y responsabilidades)

| Contrato | Proveedor → Consumidor | Responsabilidad (qué garantiza, no cómo se firma) |
|---|---|---|
| `ContratoCicloDeVida` | `MotorEmulacion` → todos | Define estados y transiciones legales; quién puede pedir pausa o reinicio y cuándo se considera consolidado un cambio de estado |
| `ContratoImagenCargada` | `CargaMachO` → `MotorEmulacion` / `Planificador` | Entrega punto de entrada, mapa de segmentos, símbolos enlazados y dependencias pendientes; declara si la carga es ejecutable o solo diagnóstica |
| `ContratoMemoria` | `Memoria` → `CPU`, `CargaMachO`, HLE | Garantiza lectura/escritura validada, permisos por región y el ancho de dirección vigente (A-01) |
| `ContratoCPU` | `CPU` → `Planificador` | Avanza instrucciones, expone instantánea de registros y entrega trapped/excepciones al planificador; permite un backend de recompilación futuro sin cambiar este contrato (extensión posterior) |
| `ContratoLlamadaHLE` | `RegistroFramework` → `CPU`, frameworks | Dado un símbolo y sus argumentos de invitado, produce un resultado o un evento `LlamadaNoImplementada`; nunca falla en silencio |
| `ContratoMensajeObjC` | `TraductorObjC` → frameworks, `CicloRunLoop` | Resuelve clase + selector y responsable de la respuesta; mantiene la identidad de objetos de invitado |
| `ContratoEventoEntrada` | `PuertoEntrada` → `CicloRunLoop` | Normaliza coordenadas, tipo de gesto y sellado temporal al espacio del invitado |
| `ContratoEntregaFrame` | `PuenteRender` → `PuertoGrafico` | Describe el frame sin copiarlo: ubicación en arena, stride, formato y región sucia; define quién libera el slot |
| `ContratoEntregaAudio` | `PuenteAudio` → `PuertoAudio` | Describe el ring PCM, posición de escritura y frames disponibles, con regla clara de desbordamiento |
| `ContratoPersistencia` | `PuertoArchivos` → HLE | Guarda y recupera blobs por identificador de bundle; declara cuándo se considera escrito un dato |
| `ContratoDiagnostico` | `Diagnostico` → `ShellNavegador` | Eventos, niveles y métricas; es la única vía para reportar huecos HLE al usuario |

---

## 7. Límites: qué corre en Go/WASM y qué queda en el navegador

| En Go → WASM (núcleo) | En el navegador (host) |
|---|---|
| Parseo Mach-O y resolución de símbolos | Instanciación del módulo WASM y ciclo de vida de la pestaña |
| Espacio de direcciones, permisos, ancho de puntero | Canvas, WebGL2/WebGPU, presentación del frame |
| Decodificación y ejecución ARM (intérprete A32/Thumb) | Pointer/Touch/Keyboard y sensors del dispositivo |
| Planificador, timers y MMIO de diagnóstico | Web Audio / AudioWorklet como sumidero final |
| Frameworks HLE, Objective-C runtime, run loop | File picker, drag&drop, IndexedDB, persistencia |
| Buffers de frame y PCM (productor) | Copia controlada de frame y PCM desde el núcleo; reloj `performance.now`, aleatorio del sistema |
| Contadores y eventos de diagnóstico | Panel de consola y bucle de render en el mismo hilo (sin Workers ni cabeceras COOP/COEP) |

**Frontera estricta:** el núcleo solo conoce cinco servicios del host — reloj, aleatorio, lectura de archivo, escritura de audio y transmisión de diagnóstico/frame. Todo lo demás se implementa dentro. Si aparece una sexta necesidad (por ejemplo red), se añade al `PuenteWASM` como nuevo import y se documenta aquí antes de implementarlo.

**Dos adaptadores del puente (A-02 confirmada):** el adaptador de navegador usa imports Web y el adaptador `wasip1` sustituye canvas/audio por streams y aserciones para CI; el núcleo ve el mismo `ContratoDiagnostico` en ambos.

**Consecuencia de A-06 (confirmada):** con un solo hilo cooperativo, el bucle de ejecución y el render se turnan y conviene limitar rodajas. `SharedArrayBuffer`, workers y las cabeceras `Cross-Origin-Opener-Policy`/`Cross-Origin-Embedder-Policy` quedan diferidos a fase posterior; no son decisión pendiente.

---

## 8. Hitos verificables para las fases 2 y 3

| Hito | Fase | Alcance | Verificación literal (cuando exista código) | Cierre |
|---|---|---|---|---|
| **V1 — Demo propia corriendo** | 2 | Esqueleto Go: `CargaMachO` (Mach-O 32-bit), `Memoria`, `CPU` intérprete A32/Thumb, `MotorEmulacion`, `PuenteWASM` (adaptador navegador), `ShellNavegador` con launcher y debugger; bundle demo propio | `go test ./...` con fixture Mach-O de 32-bit; abrir la página, elegir la demo en el launcher y comprobar `ENTRY alcanzado`, frame en canvas y registros visibles en el debugger | Confirma D1, D3, D4, D5 y D6 en artefacto visible (intérprete, un solo hilo) |
| **V2 — WASI y superficie HLE** | 3 (temprana) | Mismo núcleo compilado con `wasip1` para CI/tests; `RegistroFramework`, `TraductorObjC`, `FrameworkFoundation`, `FrameworkUIKit`, `FrameworkOpenGLES`, `CicloRunLoop`, `PuertoAudio`; debugger enriquecido con cobertura HLE | `GOOS=wasip1 GOARCH=wasm go test ./...` en CI; captura de frame reconocible y buffer PCM no silencioso en navegador; reporte de símbolos implementados vs `LlamadaNoImplementada` | Confirma A-02 en los dos destinos y fija la superficie HLE de la demo |
| **V3 — IPA real y profundidad** | 3 (avanzada) | Intérprete A32/Thumb, `Dispositivos` completos, `ContratoPersistencia`, primer IPA real sencillo; extensión futura: recompilación a WASM e hilos solo con benchmark | Estado guardado que sobrevive a recarga; IPA de prueba alcanza su primer frame; benchmark de instrucciones/segundo solo para evaluar la futura recompilación | Cierra V3 con intérprete y un solo hilo; recompilación e hilos quedan como fase posterior justificada |

**Regla de avance:** ningún hito se declara terminado sin su comando y su salida pegados en el informe de cierre. V1 parte del ancho de puntero de 32-bit ya confirmado (A-01); V2 no empieza si V1 no muestra la demo corriendo con launcher y debugger.

---

## 8bis. Punto de partida de la Fase 2

Tres primeros entregables **construibles en Go**, sin código en este plano y sin dependencias del navegador:

1. **`core/` — arranque del núcleo.** `MotorEmulacion` con su máquina de estados, `Memoria` con ancho de dirección fijado a 32-bit y `Diagnostico`. Es el esqueleto que hace compilar el proyecto y sobre el que se conectan los demás módulos. Verificación: `go test ./core/...` y `GOOS=wasip1 GOARCH=wasm go test ./core/...`. No incluye CPU ni frameworks.
2. **`loader/` — carga de la demo.** `CargaMachO` para Mach-O de 32-bit y el valor `ImagenCargada`, con fixtures sintéticos generados por el propio test para fijar punto de entrada, segmentos y símbolos. Verificación: aserciones sobre el fixture y ausencia de dependencias dinámicas. No incluye ejecución.
3. **`cpu/` — ejecución interpretada.** `BackendInterpretado` de A32/Thumb detrás de `ContratoCPU`, con instantánea de registros determinista para el debugger. Verificación: tests de instrucciones individuales y de snapshot de registros. No incluye recompilación a WASM (D5: solo con benchmark) ni HLE.

Estos tres entregables sostienen V1: Demo propia corriendo. El launcher y el debugger se conectan después, consumiendo `ContratoDiagnostico` y la instantánea de registros sin modificar el núcleo.

---

## 9. Riesgos y mitigaciones

| Riesgo | Impacto | Mitigación |
|---|---|---|
| Recompilación A32→WASM inviable o lenta | No bloquea V1–V3 | D5 fija el intérprete; la recompilación es fase posterior y solo se propone con benchmark que la justifique |
| Superficie HLE infinita (cada app pide nuevos símbolos) | V2 nunca converge | Perfil de símbolos por hito y degradación explícita: `LlamadaNoImplementada` visible en el panel |
| IPA con dependencias dinámicas y firma | Carga falla en silencio | `ContratoImagenCargada` declara dependencias pendientes; A-03 confirmada pospone IPA real a V3 |
| Ausencia de `SharedArrayBuffer` por cabeceras COOP/COEP | Sin impacto en V1–V3 | D6 fija un solo hilo cooperativo y copia controlada; SAB y workers son fase posterior |
| Calor/latencia en la máquina de desarrollo durante pruebas | Tests lentos y ruido térmico | Prefijar compilaciones y benchmarks con `tcr` según las reglas globales del proyecto |
| Confundir idea con copia (licencias GPL de Unicorn, MPL de touchHLE) | Riesgo legal | Solo se reutilizan conceptos documentados aquí; ningún archivo de esos proyectos se lee ni se integra |
| Interpretar A-04 como composición UIKit fiel | El debugger y el launcher se confunden con un árbol de vistas | Supuesto declarado en A-04: framebuffer plano + overlays; cualquier cambio se decide con el usuario antes de V2 |

---

## 10. Qué NO hacer (alternativas descartadas)

- **No emular el kernel de iOS completo.** Es el camino de un sistema operativo invitado y exige hipervisor; en WASM no hay anillo 0. Se descarta en favor de HLE, siguiendo la idea de touchHLE.
- **No usar Unicorn/QEMU como núcleo.** Aporta multi-arquitectura pero arrastra GPLv2 y un modelo de ejecución ajeno al bucle del navegador; se toma la idea de "CPU multi-backend", no el motor.
- **No adoptar vphone-cli / Virtualization.framework.** Requiere Apple Silicon y hypervisor nativo; incompatible con WASM. Queda como referencia conceptual de virtualización, no como base.
- **No integrar Darling ni Corellium.** Darling es compatibilidad macOS en Linux sin UIKit fiel; Corellium es commercial y ajeno al navegador. Ninguno aporta un contrato reutilizable aquí.
- **No escribir código en este documento.** Es un plano conceptual: los contratos se nombran y se describen por responsabilidad, sin firmas ni sintaxis de Go.
- **No reabrir A-01…A-06 por convención.** Las seis están confirmadas (2026-11-27) y son vinculantes; recompilación e hilos son fase posterior que exige benchmark, no decisión pendiente.

---

## 11. Evidencia de este plano

- Inspección del directorio de trabajo: `ls -la /home/rocky/Develop/Emular/IOS` → a 2026-11-27 01:18 el directorio estaba vacío (solo `.` y `..`); el estado actual está en `docs/ESTADO.md`.
- Búsqueda de archivos: `glob **/*` sobre el mismo directorio → a 2026-11-27 01:18: `No files found` (estado actual en `docs/ESTADO.md`).
- Por tanto, **todo el contenido se basa en el resumen conceptual entregado por la sesión padre** ("Ya leído") y en las reglas globales del proyecto. No se ha leído código fuente externo ni se ha clonado repositorio, en cumplimiento de las restricciones.
- Verificación del entregable: `wc -l docs/ARQUITECTURA.md` y `head -n 15 docs/ARQUITECTURA.md` (salidas reportadas en el mensaje de cierre).
- Revisión tras la confirmación D1–D4 del usuario: se editaron las secciones 0, 1, 2, 7, 8, 9 y 10 y se añadió la sección 8bis; A-01…A-04 pasaron a CONFIRMADA.
- Revisión 2026-11-27 tras D5–D6: A-05 y A-06 pasaron a CONFIRMADA; se eliminaron las referencias a decisión pendiente y a la recompilación o los hilos como opción condicionada.
