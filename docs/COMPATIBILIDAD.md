# Matriz de compatibilidad (mandato 2026-12-10)

Clasificación por aplicación: No cargable / Cargable / Inicializa / Renderiza /
Interactiva / Parcialmente funcional / Funcional bajo escenarios probados /
Validada integralmente. Sin porcentajes globales sin denominador. El detalle
de símbolos/funciones por frente está en `FRAMEWORKS.md`, `CPU.md` y
`CARGA-HLE.md`; esta matriz solo recoge aplicaciones enteras probadas.

| Aplicación | Tipo / arquitectura | Estado | Evidencia vigente |
| --- | --- | --- | --- |
| Demos propias (`testdata/`, 12 demos + IPA propio con dyld) | ARMv7/Thumb (+ demos AArch64), generadas por `cmd/genbin` | Funcional bajo escenarios probados | `go test ./...`, `engine-check` (fases dyld/ipa/aarch64/workers/jit en verde) |
| `web/ipa-ref/mm3freeipad.ipa` (referencia privada, fuera de git) | iPad, ARMv7 (verificar FAT en D2) | Parcialmente funcional: renderiza, interactiva por diagnóstico; transición natural hub→level1 sin demostrar | `cdp-web-check` ok (trama `567405AB997D13CF`, 20451 px); `cdp-hud-check` `okHud:true`, `okMensaje:false`; guarda `integerForKey:@"level1"` (`ESTADO.md` §7, tarea D1) |
| `manic2free` (segunda referencia citada) | Sin verificar en disco | Sin clasificar | Pendiente: comprobar existencia/arquitectura/procedencia en la tarea D2 antes de afirmar nada |

Perfiles verificables a rellenar por IPA nuevo (arquitectura, ABI, familia de
dispositivo, frameworks usados, Mach-O, estado de ejecución, gráfico/entrada/
audio/persistencia y rendimiento). Un IPA nuevo entra con informe reproducible
(herramienta D2), nunca con «debería cargar».
