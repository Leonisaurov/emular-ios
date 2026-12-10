# Matriz de compatibilidad (mandato 2026-12-10)

Clasificación por aplicación: No cargable / Cargable / Inicializa / Renderiza /
Interactiva / Parcialmente funcional / Funcional bajo escenarios probados /
Validada integralmente. Sin porcentajes globales sin denominador. El detalle
de símbolos/funciones por frente está en `FRAMEWORKS.md`, `CPU.md` y
`CARGA-HLE.md`; esta matriz solo recoge aplicaciones enteras probadas.

| Aplicación | Tipo / arquitectura | Estado | Evidencia vigente |
| --- | --- | --- | --- |
| Demos propias (`testdata/`, 12 demos + IPA propio con dyld) | ARMv7/Thumb (+ demos AArch64), generadas por `cmd/genbin` | Funcional bajo escenarios probados | `go test ./...`, `engine-check` (fases dyld/ipa/aarch64/workers/jit en verde) |
| `web/ipa-ref/mm3freeipad.ipa` (referencia privada, fuera de git) | iPad, ARMv7 (verificar FAT en D2) | Parcialmente funcional: renderiza, interactiva por diagnóstico; transición natural hub→level1 sin demostrar (D9: en el spawn ningún vector ≤2g mueve la bola a reloj por cuadros en 100M pasos —Δv=0 re-ejecutado—, a diferencia de fuera del spawn en D1; vía: régimen del autoguía histórico `IOS_RELOJ_MS=50` a horizontes largos o UI web humana); D10: bajo `IOS_RELOJ_MS=50` la bola SÍ sale del spawn hacia z≈7.36 a 58–62M (reproducido bit-idéntico por el crítico, sin TELEPORT/ESCRIBE), sin alcanzar la puerta 1 en 300M (mínimos 2D calculados 128,55/141,94); a 1.5B pasos sigue confinada en la cuenca del spawn (mín. 2D calculada 128.30, 0 muestras en ±12 —D11 reproducido a 100M por el crítico—; vía siguiente: UI web humana) | `cdp-web-check` ok (trama `567405AB997D13CF`, 20451 px); `cdp-hud-check` `okHud:true`, `okMensaje:false`; guarda `integerForKey:@"level1"` (`ESTADO.md` §7, tarea D1) |
| `manic2free.ipa` (3,7M, local, fuera de git) | fat armv6+armv7; slice armv7 (entry `LC_UNIXTHREAD` 0x471C) | **Cargable · Inicializa · Renderiza · Interactiva ✓** (214/214 resueltas; perfil canónico 25559 px, trama `0x7463702723C1DAB5`): el acelerómetro entrega al app-delegate (coincide con el registrado) con valores correctos y la bola responde al vector —trazas `BXT` @14M reproducidas por el crítico—, tras corregir en general la ventana de arranque en `FinalizarEvento` (derivada de `Imagen.Entrada`); la coordenada de toque sigue sin efecto direccional (modo pad sí cambia `grav.x`). La entrega va al objeto registrado con `setDelegate:` de `UIAccelerometer` (D6 integrado; sin afirmación sobre desregistro con nil); la meta del nivel **no** se alcanzó por control cerrado (D7: la autoguía no coordina la y y la bola no persiste en la ventana ±12 —mejor distancia 2D calculada 12,64 a la puerta 1—, sin defecto HLE; la reproducibilidad exacta de la corrida `fases2` queda anotada como no reproducida con los flags documentados); barrido Δv (D8, binario único con sha registrado): accelX≥0 inerte (bit-idéntico a la base), accelY solo responde al signo; freno diagonal sostenido (-2,+2) y dosificación temprana quedan como vía abierta sin probar, sin afirmar imposibilidad | Tarea D3 (`agents/D.md`, logs en `.tmp/d3manic/`): 20M/100M pasos sin panic; manic2free-204 (armv6) no renderiza (0 px). Salvedad: el estado howtoplay se pre-siembra con `IOS_WELCOME`; el descarte por tap real sigue sin demostrar (crítico D3) |
| `manic2free-204.ipa` (3,5M, local, fuera de git) | thin armv6; slice armv6 | Inventariado: 225 imports (7 exactas, 212 por patrón, 6 sin proveedor: `__ZSt9terminatev`, `___snprintf_chk`, `___strcat_chk`, `___strncat_chk`, `_fabsf`, `dyld_stub_binder`) | `cmd/ipainfo` (tarea D2); sin ejecución intentada |

Nota D2 (2026-12-10): «por patrón/exacta» según la tabla de `loader/dyld.go` (prefijo vs nombre concreto, 7 exactas en los tres IPA); es clasificación estructural, no garantía de servicio exacto en `maquina/`. Conteo reproducible: `cmd/ipainfo <ipa>` (dos corridas idénticas verificadas por el crítico).

Perfiles verificables a rellenar por IPA nuevo (arquitectura, ABI, familia de
dispositivo, frameworks usados, Mach-O, estado de ejecución, gráfico/entrada/
audio/persistencia y rendimiento). Un IPA nuevo entra con informe reproducible
(herramienta D2), nunca con «debería cargar».
