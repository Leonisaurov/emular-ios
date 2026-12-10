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
| `manic2free.ipa` (3,7M, local, fuera de git) | fat armv6+armv7; slice armv7 (entry `LC_UNIXTHREAD` 0x471C) | **Cargable · Inicializa · Renderiza · Interactiva ✗ no demostrada (D4)**: 214/214 resueltas (7 exactas, 207 por patrón, 0 sin proveedor); con perfil canónico 25559 px, trama `0x7463702723C1DAB5`; la entrega por acelerómetro se detiene a los 781217 pasos (receptor 0 en `y/z`), la coordenada de toque no tiene efecto direccional (trazas `BXT` bit-idénticas @14M) aunque el modo pad sí cambia `grav.x` y la trayectoria | Tarea D3 (`agents/D.md`, logs en `.tmp/d3manic/`): 20M/100M pasos sin panic; manic2free-204 (armv6) no renderiza (0 px). Salvedad: el estado howtoplay se pre-siembra con `IOS_WELCOME`; el descarte por tap real sigue sin demostrar (crítico D3) |
| `manic2free-204.ipa` (3,5M, local, fuera de git) | thin armv6; slice armv6 | Inventariado: 225 imports (7 exactas, 212 por patrón, 6 sin proveedor: `__ZSt9terminatev`, `___snprintf_chk`, `___strcat_chk`, `___strncat_chk`, `_fabsf`, `dyld_stub_binder`) | `cmd/ipainfo` (tarea D2); sin ejecución intentada |

Nota D2 (2026-12-10): «por patrón/exacta» según la tabla de `loader/dyld.go` (prefijo vs nombre concreto, 7 exactas en los tres IPA); es clasificación estructural, no garantía de servicio exacto en `maquina/`. Conteo reproducible: `cmd/ipainfo <ipa>` (dos corridas idénticas verificadas por el crítico).

Perfiles verificables a rellenar por IPA nuevo (arquitectura, ABI, familia de
dispositivo, frameworks usados, Mach-O, estado de ejecución, gráfico/entrada/
audio/persistencia y rendimiento). Un IPA nuevo entra con informe reproducible
(herramienta D2), nunca con «debería cargar».
