# Plan maestro — Programa integral del emulador (mandato 2026-12-10)

Alcance: emulador HLE de iOS en Go→WebAssembly, `js/wasm` primario, launcher +
debugger como producto. Este documento enlaza el estado verificado existente
(`ESTADO.md`, `REGISTRO.md`, `FRAMEWORKS.md`, `CPU.md`, `RECOMPILACION-D5.md`,
`BENCH-D5.md`) y fija el programa por hitos. Las tareas comprobables con
reserva exclusiva viven en `BACKLOG.json`; el estado por trabajador, en
`agents/`. Ningún hito se declara terminado sin comando y salida literales.

## Hitos y estado inicial verificado (HEAD `da19a0a`, 2026-12-10)

Línea base reproducida hoy: `go test -count=1 -p 1 ./...` verde en los 6
paquetes con tests; `make build-js`/`build-wasi` OK;
`engine-check`/`cdp-check`/`cdp-web-check` con `ok:true` y trama canónica
`567405AB997D13CF`; `cdp-hud-check` con `okHud:true` y `okMensaje:false`
(guarda `integerForKey:@"level1"`, ver frente D).

| Hito | Estado inicial | Criterio de cierre (resumen) |
| --- | --- | --- |
| H0 Recuperación e infraestructura | EN CURSO (esta sesión) | Repo/recursos medidos, docs reconciliadas, worktrees aislados, continuidad comprobada |
| H1 Compatibilidad ARMv7 funcional | PARCIAL: render/física/HUD verificados; transición natural sin demostrar | Flujo natural completo desde perfil limpio, sin inyección de estado |
| H2 UIKit real | PARCIAL: runtime ObjC/Foundation/UIKit parciales | Catálogo de apps Mach-O propias (ventana, vistas, eventos, persistencia) |
| H3 Recompilación dinámica | PARCIAL: subconjunto A32/Thumb-2 (~4 % ponderado; híbrido 1,25M pasos/s) | Bloques generales, equivalencia diferencial, ventaja end-to-end real |
| H4 GPU acelerada | PARCIAL: rasterizador software (57,8 % del coste tardío) | Backend acelerado con fallback software y comparación de fidelidad |
| H5 Ampliación de frameworks | EN CURSO permanente | ObjC/Foundation/UIKit/CoreGraphics/Animation/audio por capacidad verificable |
| H6 ARM64 funcional | PARCIAL: decodificador/intérprete integrado + demos | Cargador/ABI/CPU/HLE con aplicaciones o fixtures Mach-O integrales |
| H7 Concurrencia y tiempo | PARCIAL: planificador cooperativo + workers/SAB verificados | Sincronización, temporizadores y reloj determinista/tiempo-real verificables |
| H8 Compatibilidad general | EN CURSO: 1 IPA de referencia (`mm3freeipad`) | Matriz creciente por arquitectura/framework/entrada/audio (`COMPATIBILIDAD.md`) |
| H9 Robustez y producto | EN CURSO | Launcher/debugger completos, seguridad de entradas, builds reproducibles |

## Frentes (propiedad por tarea en `BACKLOG.json`)

- **A — CPU, ISA y recompilación** (`cpu/`, `aarch64/`, `recompilador/`):
  recompilador dinámico general, cobertura ponderada por hitos 25/50/75/90 %,
  pruebas diferenciales contra el intérprete (referencia y ruta por defecto).
- **B — Frameworks y UIKit** (runtime ObjC, Foundation, UIKit, CoreAnimation):
  apps Mach-O propias desde Hello World hasta lista desplazable y juego 2D;
  prohibido sustituir UIKit recreando pantallas a mano en HTML.
- **C — Gráficos y multimedia** (`maquina/gl.go`): separar estado/validación/
  recursos/presentación; backend WebGL 2 (y WebGPU si demuestra ventaja) con
  el rasterizador software como referencia y fallback; hashes canónicos donde
  la salida deba ser exacta, tolerancias justificadas en comparativas GPU.
- **D — Compatibilidad real, cargador y servicios** (`loader/`, dyld, perfiles):
  primero la causa raíz de la transición natural del IPA actual **sin forzar
  `_unlockall_levels`** ni escrituras diagnósticas como evidencia; después
  inventario automático de símbolos y matriz de IPA.
- **E — Validación independiente** (opcional): regresión, fuzzing acotado,
  benchmarks A/B y auditoría de lo construido por A–D.

## Gobernanza

- Orquestador único: crea subagentes (máx. 5), asigna reservas en
  `BACKLOG.json`, integra en `main` y pasa `critico` antes de dar por cerrado
  cada frente. Los trabajadores no delegan, no hacen `push` y no tocan
  `BACKLOG.json` ni `REGISTRO.md` (sí su `agents/<rol>.md`).
- Ramas `agent/cpu-recompiler`, `agent/ios-frameworks`, `agent/graphics`,
  `agent/compatibility` (+ `agent/verification` si se activa E), cada una en
  su worktree con puerto 8767–8770, `build/` y temporales propios. CDP 9222
  es compartido: los checks de navegador se serializan en integración.
- Recursos medidos 2026-12-10: instabox 4 vCPU / 8192 MiB (4,1 GiB
  disponibles), `/data` 20 GiB al 89 % — no copiar `build/` (313 MB, ignorado)
  ni IPA privados a los worktrees. Operaciones pesadas con `tcr` (`AGENTS.md`
  §7); perfiles CDP/temporales por tarea en `~/Develop/.tmp/<tarea>/`.
- Continuidad: estado en disco (este plan, `BACKLOG.json`, `agents/`,
  `REGISTRO.md`) + `scripts/orquestador-estado.sh` + reanudación por sesión
  (`opencode run -s <sesión>`). Ver `agents/README.md`.
- Seguridad/procedencia sin cambio: sin leer código fuente externo, sin
  firmware/SDK/claves propietarios, sin eludir DRM, IPA privados fuera de git
  (`.gitignore` ya excluye `web/ipa-ref/`); entradas tratadas como no
  confiables. Detalle: `LEGAL.md`, `DECISIONES.md` (mandato 2026-12-10).
