# Estado ejecutivo del proyecto — Emular/IOS

> Fotografía vigente a **2026-12-10** (reloj de la máquina). Sustituye a la
> fotografía del 2026-11-27; el detalle con comandos y salidas literales está
> en [`REGISTRO.md`](REGISTRO.md) (registro continuo) y en los informes que
> cada documento cita. Si este resumen y el registro discrepan, manda el
> registro.

## 1. Qué es y objetivo vigente

Emulador de iPhone/iOS **escrito en Go desde cero y compilado a
WebAssembly**, con enfoque HLE: no arranca iOS real, no restaura firmware,
no elude DRM y no lee ni copia código de proyectos externos (solo ideas de
alto nivel). Objetivo vigente: **terminar el IPA objetivo
`web/ipa-ref/mm3freeipad.ipa` sobre el emulador, con render legible y
entrada jugable, sin inyectar estado que simule comportamiento**.

## 2. Decisiones (D1–D6)

Registro canónico: [`DECISIONES.md`](DECISIONES.md). Las seis se confirmaron
el 2026-11-27; después el usuario autorizó reabrir D1, D3, D5 y D6 «paso por
paso, primero termina uno y después te vas con lo demás». D2 y D4 quedan
confirmadas.

| ID | Decisión | Estado |
| --- | --- | --- |
| D1 | 32 bits primero (ARMv7 A32+Thumb); AArch64 posterior | Base confirmada; AArch64 en curso (decodificador/intérprete integrado, vectores dorados, demos; falta paridad) |
| D2 | Navegador `js/wasm` primario; `wasip1` para CI/tests | CONFIRMADA |
| D3 | Demos propias primero; IPA reales después | Demos cerradas (dyld real, IPA propio); IPA de terceros en curso (`mm3freeipad.ipa`) |
| D4 | Diseño visible: launcher + debugger | CONFIRMADA |
| D5 | Intérprete para V1/V3; recompilación solo con benchmark que la justifique | Subconjunto A32+Thumb→WASM verificado; decisión pendiente de generalizarla |
| D6 | Un solo hilo cooperativo; workers/SAB diferidos | Planificador cooperativo y Web Workers con `SharedArrayBuffer` (COOP/COEP) verificados; falta paridad funcional |

## 3. Fases

| Fase | Estado |
| --- | --- |
| 0 — Entorno y toolchain | **CERRADA** (auditoría R2 `APROBAR`, 0 hallazgos `CONFIRMADO` nuevos) |
| 1 — Diseño visible | Servida (launcher + debugger en `web/`); sin cierre formal declarado |
| 2 — Construcción correcta | **CERRADA** sin condición (`make verificar` sin `FAIL`) |
| 3 — Funcionalidad | Cerrada con evidencia y ampliada después: motor ARMv7 real, 12 demos propias, IPA propio con dyld, Thumb-2 y AArch64 ampliados, recompilación del subconjunto, workers; trabajo posterior sobre el IPA objetivo |

## 4. Mapa del repositorio

- `core/` — `Memoria32`, `Registros`, `Diagnostico`, `Estado` (contrato común).
- `cpu/` — ARMv7 A32+Thumb-16/Thumb-2, VFP y NEON A32, con tests diferenciales.
- `aarch64/` — decodificador e intérprete AArch64 integrados en máquina y motor.
- `loader/` — Mach-O (FAT, `LC_MAIN`, símbolos), IPA y resolución dyld.
- `maquina/` — máquina HLE: frameworks, Objective-C, OpenGL software (`gl.go`), audio, física en la app.
- `recompilador/` — traducción A32/Thumb-2 → WASM del subconjunto verificado.
- `platform/` — plataforma del anfitrión.
- `cmd/engine/` — motor `js/wasm` (`window.NucleoMotor`); `cmd/ipaejecutar/` — arnés nativo de diagnóstico con sondas `IOS_*`; `cmd/bench/`, `cmd/genbin/`, `cmd/sonda/`, etc.
- `web/` — UI (launcher + debugger + vista del IPA), `web/sonda.wasm` versionado a propósito.
- `testdata/` — demos propias mínimas; `docs/` — decisiones, registro, auditorías y límites.

## 5. Qué funciona y está verificado

- **IPA objetivo ejecuta el nivel** con física y render reales: bola rodando
  sobre el suelo (contacto consistente, `dist=-1,1795`), 19/19 objetos y
  texturas, buffer de profundidad, HUD legible.
- **Transición de nivel completa por diagnóstico**: puerta del hub
  (`door_handler`, ventana ±12 en x,y) → `level1` → meta → `UIAlertView`
  («Nice Work - You Beat the Level») → «No Thanks.» → vuelta al hub.
- Correcciones ISA con tests (VMLS/VNMLS, VDIV/VSQRT.F64, banco VFP d0–d31,
  familias NEON): la auditoría sobre PCs realmente ejecutadas no encuentra
  instrucción sin modelo; las 52 formas estáticas restantes no se ejecutan en
  este IPA (codificaciones inválidas o ambiguas).
- Gates de la última sesión de código (2026-12-09, mismo código que HEAD):
  `go test -p 1 ./...` ok; builds WASM `js` y `wasi` ok; `engine-check` ok;
  `cdp-web-check` ok con trama de referencia `567405AB997D13CF`;
  `cdp-check` ok (`"solape": false`, `"errores": []`). `cdp-hud-check` da
  `okHud=true` y falla solo `okMensaje` (la alerta no se alcanza en level0;
  ver §7).

## 6. IPA, repositorio y upstream

- Los **IPA de terceros no están en git**: `web/ipa-ref/` está en
  `.gitignore` y nunca tuvo historial (`git log -- web/ipa-ref` vacío). Sí
  se versionan las demos propias generadas por `cmd/genbin`
  (`testdata/bin/demo_dyld.ipa`, `web/bin/demo_dyld.ipa`), que consumen los
  tests y la UI. Además, `.gitignore` ignora todo `*.ipa` salvo esas dos.
- Comprobado el 2026-12-10: **no existía upstream** (sin remotos en el repo
  local y sin repositorio del proyecto en la cuenta de GitHub). Se crea el
  upstream **público** «Leonisaurov/emular-ios» (a petición del usuario) y se
  publica `main` en esta sesión; la verificación literal queda en
  `REGISTRO.md`. Las ramas `ui-*` locales antiguas no se publican.

## 7. Jugabilidad: dónde está el bloqueo real

- El control ya **no** es el problema: el thumb pad con toques reales,
  apuntado a la puerta 2 `(138,-80)`, dejó la bola a **9,35** de la puerta y
  **dentro de ±12 en ambos ejes durante >100M pasos** (1,231B–1,335B).
- **Corrección 2026-12-10 (tarea D1 integrada)**: no hay defecto HLE en la
  transición; es una **restricción legítima de la app**. La puerta 1 (destino
  `"level1"`) pasa siempre por igualdad de puntero (`sl == 0x71728`, literal
  en `0x6BFDE`; el anterior «`sl == 0x1728`» era la cola decimal truncada de
  ese puntero). La puerta 2 (destino `"level2"`, rótulo «Locked (Make Goal
  Time on Level 1)») exige `integerForKey:@"level1" > 0`, que la propia app
  escribe en `level_end_check` al completar la meta de level1
  (`setInteger:forKey:` con `_currentlevel`); `_unlockall_levels` nadie lo
  escribe en flujo normal. El bloqueo restante es de **control** (llegar a la
  puerta 1 / meta con entrada legítima), no de guarda. Evidencia y
  reproducibilidad: `agents/D.md` (rama compatibility) y entrada de registro
  de la integración D1.
- **No hay botón de inicio**: `loadlevel` solo se alcanza desde
  `level_handler`/`loadnextlevel`/`restartlevel`/`quitlevel`; el MENU SIO2 es
  el menú de pausa. La inclinación actúa por encima de un umbral de 1–2 g
  (cuantiza a dirección dominante) y el vector del acelerómetro llega
  correcto; el umbral es de la app, no del HLE.

## 8. Rendimiento

- Ritmos medidos: nativo ~15,9M pasos/s; navegador ~6,2M en la ventana
  inicial y ~3,4M en escenas pesadas (level1 con el rasterizador); el juego
  espera ~50M. El perfil wasm por funciones señala el rasterizador
  (`trianguloTexturizadoZ` + `mezclarPixel`) como mayor consumidor por paso.
- Conservado con A/B interleado y trama canónica idéntica: ~35 % acumulado
  (caché de `os.Getenv`, ITSTATE en sombra, textura por triángulo, muestreo
  sin libm, spans de píxeles cubiertos ~13 %, memoria emulada reutilizada,
  recorte de fragmento ~10 %, envoltura de textura sin `%` ~0,5 %).
- **Caída de ritmo en corridas largas**: localizada en el rasterizador
  (57,8 % de la ventana tardía 100M–200M); causa acotada al conjunto de
  texturas creciente (29 texturas, ~13 MB) y heap creciente. No es una fuga;
  no hay corrección estructural sin cambiar el modelo de rasterizado.
  Intentos descartados y revertidos constan en `REGISTRO.md`.

## 9. D5: recompilación a WASM

Subconjunto A32 y Thumb-2 (IT, BL, banderas N/Z/C/V, condiciones ARM
completas, frontera SVC/HLE con marco en memoria lineal) verificado en el
motor real con ida y vuelta idéntica al intérprete. Sobre el IPA: cobertura
4 % ponderada por ejecución, racha media 0,04; el gestor de bloques híbrido
midió 0/360 bloques compilables y 1,25M pasos/s, más lento que el
intérprete. **Decisión pendiente del usuario**: reabrir D5 en general para
cerrar el hueco de velocidad, o mantener el intérprete y aceptar que el
tiempo real no se alcanza con el modelo actual. Detalle en
[`RECOMPILACION-D5.md`](RECOMPILACION-D5.md) y [`BENCH-D5.md`](BENCH-D5.md).

## 10. Bloqueados sin referencia externa

No productivos hasta tener una referencia: framebuffer canónico de la v1.3
(el antiguo no es reproducible tras las correcciones ISA), familias
NEON/VFP restantes que no se ejecutan en este IPA, repunte de 27,5M sin
confirmación en hardware y reloj fiel (exigiría ~110M pasos/s). Quedan
documentados en `REGISTRO.md` con comando y salida.

## 11. Entorno y verificación

- Go 1.27.4; targets `js/wasm` y `wasip1/wasm`. VM instabox 4 vCPU/8192 MiB
  (medida 2026-12-10). Operaciones pesadas con
  `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M` (sin `-j`); temporales en
  `~/Develop/.tmp`. Perfil antiguo de 512 MiB retirado (ver `AGENTS.md` §7).
- Servidor del proyecto: **8766** (el 8765 de esta VM sirve otro proyecto;
  `AGENTS.md` §4 actualizado el 2026-12-10) y CDP en **9222** con
  `scripts/lanzar-cdp.sh`. Worktrees del mandato: puertos 8767–8770. Verificación visual obligatoria por CDP
  (`solape:false`, `medidasValidas:true`, `errores:[]`, `ok:true`).
- Trabajo **orquestado con subagentes, ramas y worktrees** desde el mandato
  integral del 2026-12-10 (sustituye el trabajo directo en `main` de la VM de
  764 MiB; VM actual: instabox 4 vCPU/8192 MiB). `main` sigue siendo la rama
  de integración, integrada solo por el orquestador. Commits pequeños y
  verificados; sin `git push` sin confirmación (el upstream de §6 se creó
  a petición expresa del usuario el 2026-12-10). Programa y reservas:
  [`PLAN-MAESTRO.md`](PLAN-MAESTRO.md) y [`BACKLOG.json`](BACKLOG.json).

## 12. Siguientes vías (priorizadas)

1. **Control hasta puerta/meta (guarda resuelta, D1 integrada 2026-12-10)**:
   la puerta 1 siempre abre; completar su meta con entrada legítima hace que
   la app escriba `level1>0` y abra la puerta 2 (ver §7 corregido). Siguiente
   palanca: control verificable por CDP hasta `(137,37)` y la meta (no más
   diagnóstico de guarda); `okMensaje` solo con recorrido natural.
2. **Rasterizador**: seguir recortando el fragmento con A/B y trama
   canónica; perfilar la ventana tardía con level1 cargado.
3. **D5**: decisión del usuario con la evidencia de §9.
4. **Generalidad**: segundo IPA (`manic2free`), paridad `wasip1` y paridad
   AArch64, solo con evidencia que lo justifique.
