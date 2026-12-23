# Índice documental — Emular/IOS

Documentos del proyecto. Se mantiene al día cuando se añade, renombra o cambia
de estado un documento. Los recuentos de líneas se actualizan al tocar cada
documento (última revisión: 2026-12-10).

| Documento | Líneas | Propósito | Estado |
| --- | --- | --- | --- |
| [`../AGENTS.md`](../AGENTS.md) | — | Reglas de trabajo del directorio: decisiones vinculantes, fases, puerto fijo 8765, trabajo directo sin subagentes por límite de RAM, verificación y seguridad. | Marco vigente |
| [`../README.md`](../README.md) | — | Carta del proyecto: visión, objetivos y no-objetivos, fases, criterios de «hecho», límites legales y glosario. | Marco vigente |
| [`VISION.md`](VISION.md) | 105 | Visión, principios rectores, fases, criterios de terminación y glosario operativo. | Marco vigente (D1–D6 sincronizadas) |
| [`DECISIONES.md`](DECISIONES.md) | 74 | Registro ID / decisión / estado / impacto / fecha de D1–D6 + reapertura autorizada. | D1/D3/D5/D6 **REABIERTA** paso a paso; D2 y D4 CONFIRMADA |
| [`INDICE.md`](INDICE.md) | — | Este índice documental. | Actualizado 2026-12-10 |
| [`ESTADO.md`](ESTADO.md) | 164 | Estado ejecutivo vigente: qué funciona, jugabilidad, rendimiento, D5, bloqueos, upstream y siguientes vías. | Actualizado 2026-12-10 (sustituye la foto de 2026-11-27) |
| [`FASE3-FUNCIONAL.md`](FASE3-FUNCIONAL.md) | 233 | Motor ARMv7 real en `js/wasm`: capacidades, API `NucleoMotor`, 11 demos, Thumb-2 ampliado, trampolinas dyld/HLE, Mach-O/IPA y evidencia literal. | Fase 3 CERRADA |
| [`LIMITES-D1-D6.md`](LIMITES-D1-D6.md) | — | Límites D1/D3/D5/D6 y codificaciones pendientes con comandos, salidas literales y condición de cierre. | Vigente |
| [`VECTORES-A64.md`](VECTORES-A64.md) | — | Vectores dorados AArch64: codificaciones, estados y demo integrada en el navegador. | Vigente |
| [`BENCH-D5.md`](BENCH-D5.md) | — | Línea base del intérprete, criterio para recompilación a WASM y evidencia literal. | Vigente |
| [`SERVIDOR.md`](SERVIDOR.md) | — | Servidor del puerto 8765 con COOP/COEP para Web Workers y SharedArrayBuffer. | Vigente |
| [`SNAPSHOTS.md`](SNAPSHOTS.md) | — | Save states: inventario del estado capturado, formato binario versionado `SNAP`, uso en el arnés (`snapshot`/`replay`) y límites declarados. | Vigente |
| [`RECOMPILACION-D5.md`](RECOMPILACION-D5.md) | — | Recompilador A32→WASM, API y benchmark comparativo en navegador. | Vigente |
| [`ARQUITECTURA.md`](ARQUITECTURA.md) | 242 | Blueprint conceptual: módulos, contratos, flujo de datos e hitos. | Marco vigente |
| [`CPU.md`](CPU.md) | 236 | Ideas de diseño de la capa de CPU ARMv7 A32+Thumb. | Conceptual, sin código |
| [`CARGA-HLE.md`](CARGA-HLE.md) | 341 | Carga y arranque HLE: bundle `.app`, Mach-O, `dyld`, runtime Objective-C. | Conceptual, sin código |
| [`IPA-REFERENCIA.md`](IPA-REFERENCIA.md) | — | IPA real sin DRM encontrado en internet: análisis estructural, diferencias con las demos propias y arreglos del loader (FAT, magic y `LC_UNIXTHREAD`). | Candidato analizado; binario no incorporado |
| [`FRAMEWORKS.md`](FRAMEWORKS.md) | 166 | Superficie de frameworks para el primer hito y mapeo a capacidades del navegador. | Conceptual, sin código |
| [`GO-WASM.md`](GO-WASM.md) | 160 | Restricciones del toolchain Go→WASM y comparativa `js/wasm` frente a `wasip1`. | Conceptual; D1/D2/D5/D6 confirmadas, recompilación diferida |
| [`IDEAS-EXTERNAS.md`](IDEAS-EXTERNAS.md) | 301 | Catálogo de ideas de proyectos ajenos, etiquetadas `HITO-32` / `DIFERIDO`. | Solo ideas, sin código |
| [`PLAN-TESTS.md`](PLAN-TESTS.md) | 334 | Plan de tests y criterios de verificación del proyecto. | Vigente |
| [`VERIFICACION-WASM.md`](VERIFICACION-WASM.md) | 253 | Verificación de los artefactos WASM en los targets confirmados. | Vigente |
| [`DEMO-V1.md`](DEMO-V1.md) | 274 | Diseño de la demo propia V1 para la Fase 3. | Diseño disponible; Fase 3 avanza con intérprete y mono-hilo (D5/D6) |
| [`NOTAS-DEMO-V1.md`](NOTAS-DEMO-V1.md) | 189 | Notas de la demo V1 en curso. | Vigente |
| [`CONTRATO-UI.md`](CONTRATO-UI.md) | 232 | Contrato de la interfaz entre el motor y la UI del navegador. | Vigente; enlace real implementado |
| [`VECTORES-DORADOS.md`](VECTORES-DORADOS.md) | 251 | Vectores dorados para contrastar la salida de la demo. | Vigente; cuatro vectores actualizados por ampliación del subconjunto |
| [`LEGAL.md`](LEGAL.md) | 218 | Límites legales y éticos: sin DRM, sin firmware, solo software obtenido legalmente. | Vigente |
| [`AUDITORIA-FASE0.md`](AUDITORIA-FASE0.md) | 168 | Auditoría R1 de la Fase 0: hallazgos C1–C7. | Reparada; ver R2 |
| [`AUDITORIA-FASE0-R2.md`](AUDITORIA-FASE0-R2.md) | 126 | Auditoría R2 adversarial de la Fase 0. | `APROBAR`; 0 CONFIRMADO nuevos, C1–C7 e I6 DESCARTADO |
| [`AUDITORIA-CODIGO.md`](AUDITORIA-CODIGO.md) | 126 | Registro de la auditoría de código (R1). | Hallazgos registrados en el documento |
| [`AUDITORIA-CODIGO-R2.md`](AUDITORIA-CODIGO-R2.md) | 120 | Auditoría final de código de la Fase 2 (ronda 2 adversarial). | `APROBAR`; 0 hallazgos `CONFIRMADO` nuevos; Fase 2 CERRADA sin condición |
| [`INFORME-EVIDENCIA.md`](INFORME-EVIDENCIA.md) | 262 | Evidencia ejecutable: comandos literales y sus salidas, sin inventar resultados. | Vigente |
| [`RUNBOOK.md`](RUNBOOK.md) | 442 | Operaciones repetibles; convenciones `[EJECUTADO]`, `[PROPUESTO]` y `[BLOQUEADO]`. | Vigente |

## Convenciones

- Las rutas son relativas a este directorio (`docs/`).
- Una decisión confirmada se marca con su ID (D1–D6) y el estado `CONFIRMADA`;
  D1, D3, D5 y D6 están **REABIERTA** por autorización del usuario
  (2026-11-27) para trabajo posterior, una a la vez con evidencia.
- Los comandos pesados (`go test`, `go build`, `go vet`) usan el perfil vigente
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G`; el detalle está en
  [`ESTADO.md`](ESTADO.md).
- Los documentos aún no creados se listan sin recuento y con estado `Pendiente`;
  no se inventa su contenido.
- Los informes de auditoría son registros históricos: citan el estado vigente en
  el momento de la revisión y no se reescriben cuando cambia una decisión. El
  estado vigente es el de [`DECISIONES.md`](DECISIONES.md) y `AGENTS.md`.

## Estado de las decisiones (2026-12-10)

- **D2 y D4 CONFIRMADA**: navegador `js/wasm` primario con `wasip1` para
  CI/tests; launcher + debugger visibles.
- **D1, D3, D5 y D6 REABIERTA** («Todo, pero ve paso por paso», 2026-11-27):
  D3 con las demos propias cerradas e IPA de terceros en curso; D1 con
  AArch64 integrado sin paridad; D5 con el subconjunto recompilado verificado
  y decisión pendiente; D6 con workers/SAB verificados sin paridad.

Resumen: **D2/D4 CONFIRMADA; D1/D3/D5/D6 REABIERTA**. El detalle está en
[`DECISIONES.md`](DECISIONES.md); la fotografía de ejecución, en
[`ESTADO.md`](ESTADO.md) y en el «Estado actual» de [`REGISTRO.md`](REGISTRO.md).

## Estado de las fases

- Fase 0 — **CERRADA** tras `APROBAR` en la auditoría R2; sin hallazgos
  `CONFIRMADO` nuevos.
- Fase 1 — servida en el puerto fijo 8765; sin cierre formal declarado.
- Fase 2 — **CERRADA** sin condición: `AUDITORIA-CODIGO-R2.md` dio `APROBAR`
  con 0 hallazgos `CONFIRMADO` nuevos; `make verificar` sin `FAIL`.
- Fase 3 — cerrada con evidencia y ampliada después (IPA objetivo, AArch64,
  recompilación del subconjunto, workers). El trabajo vigente es el del
  «Estado actual» de [`REGISTRO.md`](REGISTRO.md) y [`ESTADO.md`](ESTADO.md) §12.

## Referencias externas (solo ideas, no código)

- touchHLE — emulación de alto nivel (HLE) de apps iOS tempranas; aviso de no
  afiliación con Apple; solo software obtenido legalmente; binarios descifrados.
- arm64js — emulación de sistema ARM64 en WASM.
- unicorn-wasm, Qiling, iSH, Darling, Rosetta 2, vphone-cli y Corellium —
  referencias de alto nivel permitidas por [`../AGENTS.md`](../AGENTS.md).

Estas referencias son contexto, no documentos del proyecto y no se copia su
código.
