# Go → WebAssembly en el emulador de iOS: restricciones y decisiones del toolchain

**Recomendación (confirmada 2026-11-27):** objetivo primario `GOOS=js GOARCH=wasm` en navegador (D2); `GOOS=wasip1 GOARCH=wasm` se añade para CI y tests. CPU emulada ARMv7 de 32 bits primero (D1), AArch64 después. Estrategia de ejecución CONFIRMADA (D5, 2026-11-27): intérprete para V1 y V3; recompilación a WASM solo como fase posterior condicionada a un benchmark. Un solo hilo cooperativo (D6 CONFIRMADA), sin `SharedArrayBuffer` ni workers y sin COOP/COEP en V1/V3. Núcleo sin `syscall/js`, render en un único canvas/WebGL2 y adaptadores delgados por target.

> Documento conceptual, sin código. Consolida lo ya leído (touchHLE, arm64js, arm64-jit-vm-wasm, unicorn-wasm/Unicorn.js, vphone-cli) con restricciones conocidas del toolchain de Go para WebAssembly y con las decisiones confirmadas por el usuario el 2026-11-27.

## 1. Alcance y supuestos

- El artefacto es un emulador de iPhone OS 2.x/3.x/iOS 4.0.x que debe ejecutarse dentro de una página web; la CPU emulada es ARMv7 de 32 bits en la primera fase (D1, confirmada).
- D2 (confirmada): la entrega al usuario es el target `js/wasm`; `wasip1` existe como segundo objetivo para CI, tests y herramientas, no como producto en el navegador.
- No se asume JIT dentro del módulo WASM: lo ya leído indica que WASM puro no puede JIT y que la vía alternativa es que el host genere e instancie módulos WASM. Decisión confirmada (D5, 2026-11-27): intérprete para V1 y V3; que el host genere e instancie módulos WASM queda como fase posterior condicionada a un benchmark, no como decisión pendiente.
- Se asume entrega de framebuffer al navegador; nunca se emula la GPU del dispositivo a nivel de instrucción.
- El núcleo de emulación no importa `syscall/js`: es la condición para que los dos targets compartan código.

## 2. Tabla comparativa: js/wasm frente a wasip1

| Dimensión | `GOOS=js / GOARCH=wasm` | `GOOS=wasip1 / GOARCH=wasm` |
|---|---|---|
| Destino de ejecución | Navegador (Chrome, Firefox, Safari, Edge) — **primario (D2)** | Runtimes WASI: wasmtime, wasmer, Node.js con WASI — **CI/tests (D2)** |
| Puente a sistema | `syscall/js` + glue `wasm_exec.js` del propio Go | imports WASI preview1 (`wasi_snapshot_preview1`) |
| DOM / eventos | Sí, indirectamente vía `syscall/js` | No existe |
| Canvas / WebGL / WebAudio | Sí, vía `syscall/js` | No existe |
| Archivos | No hay sistema de archivos real; solo lo que expone el navegador (fetch, IndexedDB) | Sí: ficheros, directorios, env, reloj, aleatoriedad |
| Red | `fetch` desde JS; sin sockets nativos | Sockets limitados/inexistentes en preview1; soporte parcial de `net` |
| Hilos | Un solo hilo de OS en la práctica; concurrencia cooperativa | Un solo hilo en preview1 (preview2/component model sí contempla hilos) |
| Simetría con `go test` | Requiere wrapper que arranque glue en un host JS | Ejecutable directamente con runtime WASI → ideal para CI |
| Arranque en página | Natural: `fetch` + `instantiateStreaming` + glue | Requiere polyfill de WASI en navegador; **no se usa en la página** |
| Tamaño del binario | Similar: runtime Go embebido (orden de MB sin comprimir) | Similar |
| Madurez en Go | Histórico y estable; `go:wasmexport`/`go:wasmimport` según versión | Estable desde versiones recientes de Go |
| Uso recomendado aquí | Render, entrada, audio, ciclo de vida de la página | Núcleo headless, batería de tests, benchmarks y golden comparisons |

**Lectura de la tabla:** no son alternativas excluyentes; D2 los hace complementarios. El mismo núcleo se compila para ambos y cada target aporta su propio `main` adaptador. El núcleo no debe importar `syscall/js`.

## 3. Qué puede y qué no puede hacer el binario

### 3.1 DOM y APIs del navegador

- Puede: leer/escribir el DOM, registrar eventos de teclado/ratón, usar `fetch`, `localStorage`, `IndexedDB`, temporizadores y `requestAnimationFrame`, siempre a través del puente `syscall/js`.
- No puede: llamar a APIs nativas del SO, abrir sockets arbitrarios ni acceder a memoria fuera de su sandbox.
- Coste: cada cruce del puente tiene sobrecoste; un bucle que cruza por píxel o por instrucción emulada es inviable. El puente se usa por evento o por frame, nunca por primitiva interna.

### 3.2 Canvas y WebGL

- Puede: crear un `<canvas>`, obtener contexto 2D o WebGL/WebGL2, subir el framebuffer como textura y presentarlo.
- No puede: compartir punteros directos del heap de Go con la GPU; el framebuffer vive en memoria lineal WASM y requiere una vista de array tipado o una copia en bloque hacia el lado JS.
- Decisión de diseño: un upload por frame de una sola textura (WebGL2 `texSubImage2D`) frente a muchas llamadas pequeñas. Sujeto a ABIERTA-5.

### 3.3 WebAudio

- Puede: generar PCM en el emulador y enviarlo por lotes a un `AudioBuffer` / `AudioContext`; encajar con `AudioWorklet` para streaming continuo.
- No puede: latencia garantizada ni acceso directo a dispositivos; el navegador impone gates de autoplay que exigen gesto del usuario.
- Riesgo: deriva entre audio y vídeo si el bucle de emulación se ata al frame de render. Mantener reloj de emulador propio y coordinar, no fusionar.

### 3.4 Hilos y concurrencia

- `GOOS=js/GOARCH=wasm` ejecuta el scheduler de Go sobre un único hilo de OS en la configuración estándar; las goroutines no paralelizan en CPU y el bloqueo debe ceder al event loop.
- No hay `SharedArrayBuffer` ni `Atomics.wait` fiables sin cross-origin isolation (COOP/COEP), y el soporte de hilos en Go/WASM es experimental y dependiente de la versión. Decisión confirmada (D6, 2026-11-27): un solo hilo cooperativo; sin `SharedArrayBuffer` ni workers y sin COOP/COEP en V1/V3.
- Consecuencia: D2 y D6 no incluyen hilos; un único hilo de CPU emulada es la decisión vigente para V1/V3. Mover audio a worker o generar módulos en otro hilo queda como fase posterior condicionada a un benchmark, no como decisión pendiente.

### 3.5 SIMD

- La especificación WASM tiene SIMD y los navegadores modernos lo soportan; el backend de Go genera algunas instrucciones vectorizadas para operaciones de biblioteca estándar, pero no expone una API SIMD general al código Go.
- No se debe contar con SIMD explícito en el bucle de emulación. Si en una fase posterior condicionada a benchmark se generan módulos WASM (D5), ahí sí se puede decidir emitir SIMD.

### 3.6 Memoria lineal, GC y tamaño

- Memoria lineal de 32 bits (`wasm32`): espacio teórico de 4 GiB, crecimiento vía `memory.grow`; el heap lo gestiona el runtime de Go.
- El GC de Go es concurrent mark-sweep y no compactante; con un solo hilo su concurrencia es limitada y hay pausas/assists. No hay control manual de heap ni de layout de memoria lineal.
- Tamaño: el binario incluye el runtime y pesa del orden de MB sin comprimir; afecta al arranque y se mitiga con compresión de transporte y optimización del módulo.
- D1 (confirmada): ARMv7 de 32 bits encaja de forma natural en i32 (registros y direcciones). AArch64 requerirá pares i64, revisar la MMU y probablemente un segundo pase de arquitectura; no se aborda en la primera fase.

## 4. Carga y arranque en la página

| Etapa | Decisión conceptual |
|---|---|
| Transporte | Servir con MIME `application/wasm`; gzip/brotli en el servidor; caché HTTP por hash del módulo |
| Compilación | Preferir compilación/instanciación en streaming del navegador antes que descargar a buffer y compilar en frío |
| Glue | Inicializar el runtime de Go con el glue oficial; ocultar el detalle tras una única promesa de arranque |
| Feedback | Splash/progreso mientras compila: el coste dominante es compilar MB de WASM, no ejecutar |
| Optimización | Ajustar el optimizador del módulo a favor de tamaño o velocidad según perfil; medir, no suponer |
| Código de huésped | Con intérprete para V1/V3 (D5 CONFIRMADA) no hay módulos generados en el arranque; la generación por el host queda como fase posterior condicionada a benchmark y, si se adopta, se instancia bajo demanda y se cachea |
| Requisitos de página | D2 y D6 no exigen cross-origin isolation en V1/V3; si una fase posterior habilitara hilos/SAB (condicionada a benchmark), sería obligatoria |

## 5. Pruebas y perfilado

- Tests unitarios del núcleo: compilar para `wasip1` y ejecutar bajo runtime WASI; es la vía más barata y repetible en CI sin navegador (D2).
- Tests puros de lógica (ALU, decodificación, MMU ARMv7): también con `go test` nativo; el núcleo es objetivo-agnóstico para permitirlo.
- Tests de integración en navegador: Chromium headless cargando la página, esperando el arranque y verificando framebuffer/audio/eventos mediante el protocolo de devtools.
- Perfilado: el panel de rendimiento del navegador da tiempos de frame y compilación; el perfilador de Go sobre WASM requiere exportar el perfil hacia JS. `net/http/pprof` no es útil aquí.
- Métricas: tiempo hasta primer frame, ms por frame, pausas de GC, tamaño transferido y coste de compilación.

## 6. Alternativas de render que conviene evitar

- Barrender el DOM (un elemento por píxel o por sprite): coste de layout imposible; un único `<canvas>`.
- Llamar a `syscall/js` dentro del bucle de instrucciones emuladas: el sobrecoste domina cualquier emulación.
- Recrear `ImageData`/arrays tipados en cada frame: churn de GC; reutilizar buffers y vistas.
- `putImageData` 2D a alta resolución cada frame cuando WebGL2 puede subir una textura; evaluar con medidas reales.
- Depender de WebGL1 o extensiones propietarias cuando WebGL2 está disponible.
- Generar código de huésped con `eval`/`new Function` en JS: bloqueado por CSP y más lento que instanciar módulos WASM.
- Emular la GPU del iPhone a nivel de comandos: fuera de alcance; presentar framebuffer y dejar el resto como abierto.
- Adoptar WebGPU como primer backend: mayor complejidad de portabilidad; queda para ABIERTA-5.
- Unicorn.js/unicorn-wasm (GPLv2): descartado salvo decisión expresa sobre licencias (ABIERTA-7).

## 7. Recomendación razonada

1. Núcleo de emulación como biblioteca pura, sin `syscall/js`: CPU ARMv7, MMU, timers y dispositivos; compila igual para `js/wasm` y `wasip1` (D1 y D2 confirmadas).
2. `js/wasm` es el objetivo de entrega en navegador; `wasip1` es el arnés de tests, benchmarks y golden comparisons en CI.
3. Render con un único canvas y WebGL2 por defecto; el framebuffer se sube en una operación por frame desde memoria lineal.
4. Audio por lotes con `AudioContext`/`AudioWorklet`, con reloj de emulador separado del de render.
5. Medir antes de optimizar: tamaño descargado, primer frame, ms/frame y pausas de GC; ajustar compresión y optimizador del módulo con esos datos.
6. D5 CONFIRMADA: intérprete para V1 y V3; módulos WASM generados por el host solo como fase posterior si un benchmark lo justifica, no como decisión pendiente. Así el arranque no depende de generación de código y los golden tests son comparables entre targets.
7. AArch64 queda para una fase posterior a ARMv7; no se diseña ahora la representación de registros de 64 bits.

## 8. Esbozo: arranque y bucle de prueba al mantener ambos targets

### 8.1 Arranque

| Aspecto | `js/wasm` (página, D2 primario) | `wasip1` (CI/herramientas) |
|---|---|---|
| Artefacto | Módulo WASM + glue para navegador | Módulo ejecutable bajo runtime WASI, sin glue JS |
| Punto de entrada | Una promesa de arranque en la página | Proceso corto con entrada/salida por ficheros |
| ROM y assets | `fetch` / IndexedDB; no hay FS real | Sistema de archivos WASI con fixtures versionadas |
| Reloj y aleatoriedad | `performance.now` y eventos del navegador | Reloj y random del entorno WASI, fijables para determinismo |
| Secuencia | splash → streaming compile → glue → runtime Go → CPU ARMv7/MMU → fetch ROM → primer frame | init runtime → CPU ARMv7/MMU → ROM desde FS → ejecutar hasta fin o comparación |
| Caché | Caché HTTP por hash + compilación del navegador | Caché de build en CI por hash de fuentes |

- Hay dos artefactos y dos `main` adaptadores, pero un solo núcleo de emulación. La página nunca carga el módulo `wasip1`; el módulo `wasip1` nunca necesita glue.
- Riesgo específico de la duplicidad: dos puntos de entrada pueden esconder divergencias de adaptador. Se controla con las golden comparisons del apartado 8.2.
- Con el intérprete de V1/V3 (D5 CONFIRMADA) no hay módulos de huésped que instanciar durante el arranque, lo que simplifica la secuencia de la página y reduce el tiempo hasta primer frame.

### 8.2 Bucle de prueba

- Capa 1 — lógica pura: tests de ALU, decodificación y MMU ARMv7, ejecutados nativamente y bajo `wasip1`.
- Capa 2 — integración `wasip1`: ROMs de fixture leídas desde FS, trazas de instrucciones y volcados de framebuffer como golden; reloj y random controlados para que la ejecución sea determinista.
- Capa 3 — navegador: E2E en Chromium headless cubriendo arranque, glue, canvas, audio, teclado, primer frame y coste de compilación.
- Comparación cruzada: misma ROM → mismo hash de framebuffer/traza en `wasip1` y en `js/wasm`; una divergencia señala bug de adaptador o dependencia de temporización, no un fallo del núcleo.
- Matriz de CI: compilar ambos targets en cada cambio; ejecutar la suite `wasip1` completa y un smoke test de navegador; cachear artefactos compilados.
- Perfilado complementario: `wasip1` para perfiles deterministas de CPU/memoria del núcleo; navegador para ms/frame, pausas de GC y coste de compilación.
- Cambio neto respecto a un único target: dos puntos de entrada, dos rutas de carga de assets y dos perfiles de arranque que vigilar; el núcleo debe permanecer sin `syscall/js` para que esa duplicidad no se filtre hacia la emulación.

## 9. Decisiones confirmadas (2026-11-27)

- **D1 — Ancho de CPU (confirmada 2026-11-27):** ARMv7 de 32 bits primero; AArch64 después. Consecuencias: registros y direcciones en i32, MMU de 32 bits, memoria lineal `wasm32` alineada; el trabajo de 64 bits se pospone.
- **D2 — Target primario (confirmada 2026-11-27):** navegador `GOOS=js GOARCH=wasm` como objetivo principal; `GOOS=wasip1 GOARCH=wasm` se añade para CI y tests. No implica habilitar hilos ni SAB; D6 confirma un solo hilo cooperativo, sin `SharedArrayBuffer` ni workers y sin COOP/COEP en V1/V3.
- **D5 — Estrategia de ejecución (confirmada 2026-11-27):** intérprete para V1 y V3; la recompilación a WASM queda como fase posterior condicionada a un benchmark, no como decisión pendiente.
- **D6 — Concurrencia (confirmada 2026-11-27):** un solo hilo cooperativo; sin `SharedArrayBuffer`, workers ni COOP/COEP en V1/V3.

## 10. Decisiones ABIERTA (pendientes)

- **ABIERTA-4 — Versiones mínimas:** versión de Go (para `go:wasmexport`/hilos) y navegadores soportados. Sin esto no se puede fijar compatibilidad.
- **ABIERTA-5 — Backend de render:** WebGL2 (recomendado), Canvas2D o WebGPU.
- **ABIERTA-7 — Licencias:** confirmar política de dependencias GPL para descartar definitivamente Unicorn.js/Unicorn-wasm.

## 11. Fuentes

- Documentación oficial de Go sobre WebAssembly: https://go.dev/wiki/WebAssembly
- Paquete `syscall/js`: https://pkg.go.dev/syscall/js
- Especificación WebAssembly: https://webassembly.org/docs/
- MDN WebAssembly: https://developer.mozilla.org/en-US/docs/Web/API/WebAssembly_API
- WASI: https://wasi.dev/
