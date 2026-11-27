# Registro de decisiones

Estado de una decisión: `CONFIRMADA` (resuelta y confirmada por el usuario, con
fecha). Las seis decisiones del registro están confirmadas: **D1–D6
CONFIRMADA**. No queda ninguna decisión pendiente; las opciones no elegidas
quedan diferidas, no rechazadas.

| ID | decisión | estado | impacto | fecha |
| --- | --- | --- | --- | --- |
| D1 | Arquitectura objetivo: **32 bits primero (ARMv7 / A32+Thumb)**; AArch64 como meta posterior. | CONFIRMADA | Fija la ISA inicial, el formato Mach-O de partida y el alcance del HLE. AArch64 queda diferido, no descartado. | 2026-11-27 |
| D2 | Destino de ejecución: **navegador `js/wasm` como objetivo primario**; `wasip1` para CI y pruebas. | CONFIRMADA | Define las APIs del anfitrión disponibles, el modelo de E/S, la estrategia de pruebas y la distribución. `wasip1` no es el objetivo de producto. | 2026-11-27 |
| D3 | Fuente de apps: **apps.demo propias primero**; IPA reales como objetivo posterior. | CONFIRMADA | Determina la procedencia de los binarios y el conjunto mínimo verificable de la fase 3. Los IPA reales quedan diferidos, con sus requisitos legales de descifrado. | 2026-11-27 |
| D4 | Alcance del diseño visible: **launcher + debugger**. | CONFIRMADA | Delimita el criterio de «hecho» de la fase 1: esos son los flujos obligatorios del diseño visible. | 2026-11-27 |
| D5 | Estrategia de ejecución: **intérprete** para V1 y V3; recompilación a WASM solo si un benchmark la justifica. | CONFIRMADA | Fija el núcleo del motor para V1 y V3. La recompilación a WASM queda como fase posterior condicionada a evidencia de benchmark. Evidencia: decisión del usuario (2026-11-27). | 2026-11-27 |
| D6 | **Un solo hilo cooperativo**; `SharedArrayBuffer` y workers diferidos. | CONFIRMADA | Fija el modelo de concurrencia y evita la dependencia de cross-origin isolation (COOP/COEP) en el objetivo primario. `SharedArrayBuffer` y workers quedan como fase posterior. Evidencia: decisión del usuario (2026-11-27). | 2026-11-27 |

## Decisiones confirmadas por el usuario (2026-11-27)

- **D1**: 32-bit primero (ARMv7 / A32+Thumb). AArch64 es meta posterior.
- **D2**: navegador `js/wasm` como objetivo primario; `wasip1` para CI/tests.
- **D3**: apps.demo propias primero; IPA reales como objetivo posterior.
- **D4**: diseño visible con launcher + debugger.
- **D5**: intérprete para V1 y V3; recompilación a WASM solo si un benchmark la
  justifica.
- **D6**: un solo hilo cooperativo; `SharedArrayBuffer` y workers diferidos.

Las seis se registran como `CONFIRMADA` en la tabla, con evidencia de decisión
del usuario y fecha. En D1, D2, D3, D5 y D6 las opciones no elegidas quedan
**diferidas**, no rechazadas: AArch64, IPA reales, `wasip1` como objetivo de
producto, recompilación a WASM y hilos/workers.

## Preguntas abiertas

No quedan decisiones abiertas: D1–D6 están `CONFIRMADA` y no se reabren. Lo que
antes era opción pendiente es ahora **fase posterior**, no una decisión por
tomar:

- **Recompilación a WASM (JIT)**: solo se propone si un benchmark la justifica;
  debe aportar evidencia antes de plantearse.
- **Hilos y `SharedArrayBuffer`**: diferidos junto con los workers; cualquier
  propuesta debe justificarse con evidencia.

## Cómo actualizar este registro

- Una decisión se marca como `CONFIRMADA` solo con la decisión del usuario y su
  fecha; sin esa evidencia, la fila no se da por resuelta.
- Las seis decisiones vigentes no se reabren: los cambios de alcance se
  registran como fases posteriores justificadas.
- Toda decisión confirmada debe revisar su impacto en las fases y en los
  criterios de «hecho» de `VISION.md`.
