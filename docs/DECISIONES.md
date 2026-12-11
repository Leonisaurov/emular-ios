# Registro de decisiones

Estado de una decisión: `CONFIRMADA` (resuelta y confirmada por el usuario, con
fecha). Las seis decisiones del registro fueron confirmadas el 2026-11-27
(**D1–D6 CONFIRMADA**). El mismo usuario autorizó después su **reapertura
escalonada** («Todo, pero ve paso por paso, primero termina uno, y después te
vas con lo demás»), por lo que D1, D3, D5 y D6 pasan a estar **REABIERTA** para
trabajo posterior. D2 y D4 se mantienen confirmadas.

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

D1, D3, D5 y D6 están **REABIERTA** por autorización explícita del usuario
(2026-11-27): se trabajan una a la vez, cerrando cada una con evidencia antes
de pasar a la siguiente. D2 y D4 siguen `CONFIRMADA`. Lo que antes era opción
pendiente pasa a ser trabajo activo o fase posterior según ese orden:

- **Recompilación a WASM (JIT)**: solo se propone si un benchmark la justifica;
  debe aportar evidencia antes de plantearse.
- **Hilos y `SharedArrayBuffer`**: diferidos junto con los workers; cualquier
  propuesta debe justificarse con evidencia.

## Cómo actualizar este registro

- Una decisión se marca como `CONFIRMADA` solo con la decisión del usuario y su
  fecha; sin esa evidencia, la fila no se da por resuelta.
- Las decisiones reabiertas (D1, D3, D5, D6) se cierran una a la vez con
  evidencia; D2 y D4 no se reabren sin nueva autorización.
- Toda decisión confirmada debe revisar su impacto en las fases y en los
  criterios de «hecho» de `VISION.md`.

## Reapertura autorizada (2026-11-27)

Pregunta: «¿Qué decisiones confirmadas (D1/D3/D5/D6) autorizas reabrir?».
Respuesta literal del usuario: «Todo, pero ve paso por paso, primero termina
uno, y después te vas con lo demás».

Orden de trabajo elegido: **D3 primero** (dyld/frameworks e IPA propios),
después D1, D5 y D6. D3 (fase propia) queda cerrada: `LC_LOAD_DYLIB` se interpreta, sus dependencias
se resuelven contra proveedores HLE y un IPA propio se ejecuta con dyld real,
con tests en `loader/macho_test.go`, `maquina/maquina_test.go` y verificación
CDP (`engine-check`, fase IPA). Queda pendiente un IPA de terceros, que exige
un binario legal aportado por el usuario. El detalle está en
[`LIMITES-D1-D6.md`](LIMITES-D1-D6.md). D1 (AArch64) está en curso: base de
decodificador/intérprete en `aarch64/` con tests (`go test ./aarch64`) y está
integrado en la máquina, el motor `js/wasm` y el debugger con demo y vectores
dorados (`VECTORES-A64.md`). D5 cuenta con benchmark y recompilación A32→WASM del subconjunto verificado
 (`BENCH-D5.md`, `RECOMPILACION-D5.md`).
D6 cuenta con planificador cooperativo y Web Workers reales con
SharedArrayBuffer, verificados en el navegador con COOP/COEP.
Queda ampliar cada uno hasta paridad funcional.

## Mandato integral 2026-12-10 (autorización de desarrollo activo)

El usuario emitió el mandato «DESARROLLO INTEGRAL Y AUTÓNOMO DEL EMULADOR DE
IOS» (2026-12-10), que sustituye la restricción operativa de trabajar solo en
`main` sin subagentes ni worktrees (motivada por la antigua VM de 764 MiB; la
VM actual medida el 2026-12-10 es un instabox de 4 vCPU y 8192 MiB). Estado
vigente tras el mandato:

| ID | Decisión | Estado desde 2026-12-10 |
| --- | --- | --- |
| D1 | 32 bits primero; AArch64 posterior | **ACTIVO**: desarrollo AArch64 con integración funcional real (H6), sin abandonar ARMv7 |
| D2 | Navegador `js/wasm` primario; `wasip1` CI/tests | CONFIRMADA (sin cambio) |
| D3 | Demos propias primero; IPA reales después | **ACTIVO**: compatibilidad con IPA reales (H1/H8) junto a fixtures propios |
| D4 | Launcher + debugger | CONFIRMADA (sin cambio) |
| D5 | Intérprete V1/V3; recompilación solo con benchmark | **ACTIVO**: recompilador dinámico general con pruebas diferenciales y criterios de aceptación; el intérprete sigue siendo la referencia y la ruta por defecto hasta que la híbrida sea beneficiosa en cargas reales |
| D6 | Un hilo cooperativo; workers/SAB diferidos | **ACTIVO**: concurrencia incremental (planificador, workers/SAB) con fallback sin aislamiento cross-origin |

Condiciones que no cambian: implementación independiente desde cero (sin leer
ni copiar código fuente externo), sin firmware/SDK/claves propietarios, sin
eludir DRM/FairPlay, sin publicar IPA de terceros, `main` como rama de
integración estable y `git push` solo con autorización explícita. Programa,
frentes A–E y criterios de aceptación: `PLAN-MAESTRO.md`; tareas e reservas:
`BACKLOG.json`.

## Directiva adicional (2026-12-11): desarrollo visible e interactivo desde el navegador

El usuario ordena que el progreso del emulador sea **observable y probable
directamente desde la página web** (teléfono/iPad virtual), sin detener los
frentes actuales. Criterios vinculantes para todo el programa:

1. **Integración automática en el launcher**: toda app de prueba propia nueva
   (UIKit, Foundation, gráficos, multimedia, ARM64) entra en el catálogo del
   launcher con nombre, icono y categoría, arranca/usa/cierra/reinicia desde
   el dispositivo virtual y distingue su estado (experimental, parcial,
   verificada). Registro por manifiesto común, sin ediciones manuales
   repetitivas; se conservan el selector de IPA externos y las apps actuales.
   Las apps ejecutan **realmente** sus binarios en el emulador: prohibido
   sustituirlas por interfaces HTML que simulen el resultado.
2. **Avances visibles**: siempre que una funcionalidad pueda demostrarse,
   se incorpora un escenario interactivo (UIKit, Core Graphics, Core
   Animation, OpenGL ES, audio, persistencia, comparativas del recompilador,
   ARM64 real), sin esperar a completar el framework.
3. **Centro de pruebas y progreso**: la vista principal muestra apps
   disponibles, funcionalidades, compatibilidad, arquitectura, backend
   gráfico activo, intérprete/recompilador seleccionado, FPS/velocidad/
   memoria y últimas mejoras — todo desde el estado real del motor y de
   pruebas ejecutadas, sin valores inventados.
4. **Responsable**: frente **V** (visual/launcher/UX) en worktree propio;
   el orquestador integra progresivamente en la vista web estable (puerto
   8766), serializa el CDP entre frentes y verifica por CDP que cada app
   nueva abre e interactúa. La integración visual forma parte del criterio
   de aceptación de lo demostrable interactivamente.
