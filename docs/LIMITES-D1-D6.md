# Límites vigentes: evidencia, no promesas

> Cada límite se registra con el comando ejecutado y su salida literal. No son
> fallos ocultos: son decisiones D1–D6 confirmadas por el usuario el
> 2026-11-27, o huecos de codificación que degradan con un evento observable.
> El estado vigente es [`ESTADO.md`](ESTADO.md); las decisiones,
> [`DECISIONES.md`](DECISIONES.md).

## D1 — 32 bits primero (AArch64 diferido)

- Decisión original: ARMv7 A32/Thumb primero; AArch64 meta posterior.
- **D1 reabierta por el usuario y avanzada**. Base AArch64 implementada en
  `aarch64/` (MOVZ/MOVK, ADD/SUB inmediato, B, RET, LDR/STR y SVC) e
  **integrada en `maquina/`, `cmd/engine` y el debugger**: demo `a64.json`,
  vectores en [`VECTORES-A64.md`](VECTORES-A64.md) y verificación CDP
  (`modo=aarch64`, `x0=0x2A`, `pc64=0x8014`). El subconjunto se amplió con
  `ADDS`/`SUBS` (banderas NZCV), `LSL`/`LSR`/`ASR`, `MOV` de registro, `CBZ`/
  `CBNZ`, `BL`, `STP`/`LDP`, `ADR` y `TBZ`/`TBNZ`, con demos «A64-Ops» y
  «A64-Pares», «A64-Bytes» (byte/halfword y BLR) y 26 vectores dorados.
- Evidencia ejecutada:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./aarch64
```
```
ok  	nucleo/aarch64	0.076s
```

- Sigue pendiente: ampliar el subconjunto AArch64 hasta la paridad con ARMv7;
  las instrucciones no soportadas degradan con `no-implementado`.

## D2 — navegador `js/wasm` primario, `wasip1` para CI

- Evidencia ejecutada:

```
go tool dist list | grep -E '^(js/wasm|wasip1/wasm)$'
```
```
js/wasm
wasip1/wasm
```

`scripts/build.sh` genera `web/sonda.wasm` desde `cmd/engine` y
`build/sonda.wasi.wasm` desde `cmd/sonda`. No hay runtime WASI instalado en el
entorno: los binarios `wasip1` compilan pero no se ejecutan aquí.

## D3 — demos propias primero (IPA de terceros diferida)

- **Sí se ejecuta un IPA propio completo**: `cmd/genbin` genera
  `testdata/bin/demo_dyld.ipa` (ZIP con `Payload/Demo.app/Demo`), el cargador
  detecta el ZIP, extrae el Mach-O, resuelve símbolos y la máquina ejecuta el
  binario con trampolinas dyld.
- Evidencia ejecutada:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 -run TestMaquinaCargaIPAPropia -v ./maquina
```
```
--- PASS: TestMaquinaCargaIPAPropia
ok  	nucleo/maquina	0.070s
```

- **D3 reabierta por el usuario**: además del IPA propio, `LC_LOAD_DYLIB` se
  interpreta y sus dependencias se resuelven contra proveedores HLE; las
  dylibs reconocidas activan su framework. Evidencia:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 -run TestMaquinaResuelveDependencias -v ./maquina
```
```
--- PASS: TestMaquinaResuelveDependencias
ok  	nucleo/maquina	0.084s
```

- **D3 (fase propia) cerrada**: el IPA propio con `LC_LOAD_DYLIB` se ejecuta
  con dyld real sobre proveedores HLE; `engine-check` verifica 2 dependencias
  resueltas, 5 enlaces y los mensajes `Hi`/`UI listo`.
- Se encontró y analizó **estructuralmente** un IPA real sin DRM (2011, FAT
  armv6+armv7, 11 dylibs, 214 símbolos undefined) sin incorporar el binario al
  repo: [`IPA-REFERENCIA.md`](IPA-REFERENCIA.md). Ese análisis ya corrigió el
  lector (FAT, magic y `LC_UNIXTHREAD`).
- Los 214 símbolos undefined ya tienen proveedor HLE y los 187 punteros
  indirectos se parchean con trampolinas. `cmd/ipaejecutar` ejecuta el IPA real
  desde una ruta externa: 20 1091 pasos, pasa por `main`, 5 servicios HLE y 3 enlaces
  (`docs/IPA-REFERENCIA.md` §4b). El binario no se redistribuye.
- La causa del salto a la cabecera Mach-O quedó identificada y corregida:
  `BLX` captura el marco base y las llamadas de cola `BX r12` lo restauran;
  las entradas por `BL` usan la pila de sombra. El IPA termina limpiamente en
  65 pasos con 6 servicios HLE y 3 enlaces.
- Los proveedores HLE ya mantienen estado real (objetos/selectores Objective-C,
  parámetros GL/OpenAL, activación de UIKit) y se contabilizan en la
  instantánea.
- **El IPA real entra en el ciclo de vida de la app**: se corrigió la colisión
  de rangos SVC (`core.SvcDyldLazy = 0x200`) que hacía que `_exit` se despachara
  como `_glNormalPointer`. Con stubs correctos el binario llama a
  `UIApplicationMain` (`BL` → GOT `0xAD1F0` → stub `0x30B8`, `svc #279`) y
  `objc_msgSend` salta al IMP real de `applicationDidFinishLaunching:`.
  `DespacharEventoUI` entrega los eventos del delegate con LR a un stub
  `svc #0`/`bx lr`, y se añadió `MOVW`/`MOVT` de A32 (la app usa
  `0xE30F3DE8` en `0x6CFC`). Evidencia:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 5000
```
```
HLE llamadas=map[_CGAffineTransformMakeRotation:1 _UIApplicationMain:1 _exit:1 _objc_msgSend:422] ... UI=true
pasos=5000 pc=0x00006CEC opcode=0xE1A01005 desc=mov r1, r5, lsl #0 valida=true modo64=a32 simbolo=-[templateAppDelegate applicationDidFinishLaunching:] estado=pausado error= terminada=false svcs=423 enlazadas=4
resultado=en-ejecucion
```

- **El `applicationDidFinishLaunching:` real ya termina**. El bucle de 65 000
  iteraciones (`movw r3, #0xFDE8`, `cmp r4, r3`) no era un fallo de semántica:
  es un retardo legítimo del ejecutable. El arnés dejó de llamar a
  `Instantanea()` en cada paso (`Maquina.Terminada()`), lo que permite barrer
  el bucle completo. Los 3 eventos del ciclo de vida se entregan al delegate:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 800000
```
```
UIKit delegate=templateAppDelegate ciclo=[applicationDidFinishLaunching: applicationDidBecomeActive: applicationWillResignActive:] eventos=3 NSLog=[UI listo ]
pasos=781138 pc=0x00155EB4 simbolo=__ZZ14sio2ActionLoadE7boffset estado=listo error= terminada=true svcs=65104 enlazadas=5
HLE llamadas=map[_NSLog:1 _UIApplicationMain:1 _exit:1 _objc_msgSend:65099] ... UI=true
```

- **El bucle de renderizado y los recursos ya están conectados**. Agotados los
  3 eventos del ciclo de vida, `despacharCuadro` alterna `layoutSubviews` y
  `drawView` sobre una instancia real de `EAGLView`, saltando a sus IMPs del
  binario con LR al stub de fin de cuadro. Los 32 recursos del bundle se cargan
  en `Maquina.Recursos` (sobreviven a `Reiniciar`). Evidencia:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 800000
```
```
recursos=32 bytes=5996653
UIKit delegate=templateAppDelegate ciclo=[applicationDidFinishLaunching: applicationDidBecomeActive: applicationWillResignActive:] eventos=3 vista=EAGLView cuadros=517
pasos=800000 pc=0x0009F8C0 estado=pausado error= terminada=false svcs=67170 enlazadas=6
```

- **El flujo real se ejecuta también en el navegador**. `NucleoMotor.cargarIPA`
  recibe un IPA elegido por el usuario (base64), dimensiona la memoria según
  los segmentos del Mach-O y carga sus recursos. `engine-check` con
  `IPA_PATH` verifica 214 símbolos resueltos y 32 recursos dentro de CDP:

```
IPA_PATH=/home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa node scripts/engine-check.mjs
```
```
"ipaReal": { "bundle": "IPA marble3free · armv7 · 32 recursos", "recursos": 32,
             "bytes": 5996653, "paso": { "pasos": 1999, "resueltas": 214, "error": "" } }
"ipaReal": true, "sinErrores": true, "ok": true
```

- **Framebuffer OpenGL con semántica real**: `maquina/gl.go` mantiene color de
  limpieza, color actual, viewport, caché de texturas y un framebuffer RGBA
  320×480; `glDrawArrays` lee los vértices que la app escribió en su memoria y
  rasteriza puntos. La instantánea expone `trama_hash`, `pixeles` y una
  miniatura `icono` que el debugger pinta en un canvas. Test
  `TestFramebufferOpenGL` verifica 2 píxeles dibujados desde vértices reales.
- **Causa raíz identificada y corregida**: el intérprete avanzaba el PC tras
  el SVC y sobrescribía el salto al IMP de `objc_msgSend`. Con
  `Interpretador.SaltoSVC` la app ejecuta ahora sus propios métodos y emite
  llamadas GL reales (`glGenFramebuffersOES`, `glGenRenderbuffersOES`,
  `glRenderbufferStorageOES`, `glFramebufferRenderbufferOES`,
  `glGetRenderbufferParameterivOES`…). Se añadieron además BLX inmediato
  (`0xFA025EB8`), `SUB SP,#imm7` (`0xB085`), `ADD R7,SP,#imm8` (`0xAF05`),
  `LDM.W` (`0xE9F4F000`) y cargas desalineadas permitidas (ARMv7). Tests:
  `TestOpcionesDelIPAReal` y `TestFramebufferOpenGL`.

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 800000
```
```
HLE llamadas=map[_glBindFramebufferOES:1 _glBindRenderbufferOES:2 _glDeleteFramebuffersOES:1 _glGenFramebuffersOES:1 _glGenRenderbuffersOES:2 _glRenderbufferStorageOES:1 _objc_msgSend:65106 ...] enlazadas=14
pasos=783454 pc=0x00001004 opcode=0x0000000Csimbolo=? estado=error error=instrucción no implementada
```

- **Hipótesis del rebase descartada con evidencia**: se implementaron los
  opcodes de `LC_DYLD_INFO_ONLY` (`leerRebases`, test `TestLeerRebases`) y se
  comprobó que **este IPA no contiene esa orden** (`rebases=0`). Sí tiene 214
  relocaciones locales en `LC_DYSYMTAB`, que corresponden a los punteros
  indirectos ya parcheados. `rebase` queda disponible para IPA más modernos,
  pero no es la causa de este fallo.
- Corregida la inversión de LDM.W/STM.W: `0xE9F4F000` es `STM.W r4!,
  {r12-r15}`, no una carga; con esa corrección el ejecutor avanza dentro de
  `_sio2Init` y falla ahora en `0x9F030` (`0xF79D 0xEC70`, codificación
  Thumb-2 todavía no soportada). Evidencia:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 800000
```
```
pasos=781417 pc=0x0009F034 simbolo=_sio2Init estado=error error=instrucción no implementada
HLE llamadas=map[... _glGenFramebuffersOES:1 _glRenderbufferStorageOES:1 ... ] enlazadas=14
```

- **Auditoría de los dos puntos anteriores al desvío**:
  - `0x9F024` es `CMP r4, #0`; con `r4=0x000BDBE4` el resultado es
    `CPSR=0x20000000` (C=1, Z=0), por lo que `BEQ +0xC` en `0x9F026` **no se
    toma correctamente**. No hay fallo de banderas ahí.
  - El literal `0xDA9E` en `0x9EFF8` más `add r3, pc` da `0xACA9E`. Probar PC
    alineado a 2 en vez de 4 no cambió el resultado, y se revirtió.
- **Causa del desvío identificada: cambio de estado ARM/Thumb**. Todos los
  IMPs de las clases del binario son código A32, pero el salto desde
  `objc_msgSend` no actualizaba `CPU.Thumb`; por eso `0xEC70F79D` se leía como
  Thumb-2. Ahora el salto a IMP fija Thumb según el bit 0 del destino y se
  añadió coprocesador A32/Thumb-2 como NOP observado (mantenimiento de caché).
  El ARM ARM DDI 0406 (tabla 6.9) clasifica la familia `0xF7Ex` que aparece en
  el IPA como coprocesador Thumb-2, no como opcode no asignado: la tabla
  pública de QEMU que se consultó antes era incompleta. Se añadieron también
  `ADD Rd, SP, #imm8*4` (`0xAB04`), LDM.W/STM.W con prefijo en cualquiera de
  las dos medias palabras y accesos LDM desalineados permitidos (ARMv7).

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 800000
```
```
pasos=781484 pc=0x0009F0C6 simbolo=_sio2Init estado=error error=acceso a memoria fuera de rango
```

- **LDM.W corregido**: `0xE8E4F000` tiene el prefijo LDM.W en la **primera**
  media palabra; tratar la segunda como prefijo hacía cargar PC desde `r4`
  (un puntero de datos) y saltar a `0x530A0002`. Ahora el prefijo sólo se
  acepta en hw1 y las formas `0xF000 Exxx` se decodifican como coprocesador
  Thumb-2, igual que `0xEEB8 F000` (prefijo 0xEE en hw1). Con esto el IPA
  supera `_sio2Init` y entra en `sio2CheckCertificate`:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 800000
```
```
pasos=781586 pc=0x0009EC22 simbolo=__Z20sio2CheckCertificatev estado=error error=acceso a memoria fuera de rango
```

- **PC de Thumb corregido**: `ADD Rd, PC` debe usar la dirección siguiente con
  bit 0 limpio (`pc &^ 1`), no alineada a palabra. Con `pc &^ 3`, el puntero
  calculado era `0xAD06E` (desalineado); con `pc &^ 1` es `0xAD070`, que
  contiene un puntero válido a `__DATA`. Las cargas literales siguen alineando
  a palabra en `ejecutarMemoria`. Esto hace avanzar la ejecución 2 810 pasos
  más allá del bloqueo anterior:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 800000
```
```
pasos=784396 pc=0x0009ECDC simbolo=__Z20sio2CheckCertificatev estado=error error=acceso a memoria fuera de rango
```

- **Causa real del SP corrupto corregida**: en `POP` Thumb de 16 bits, el bit
  R codifica **PC (r15)** al retornar, no LR (r14). El decodificador cargaba
  LR en ambos casos, así que `pop.w {r4,r5,r6,r7,lr}` nunca devolvía el control
  y el bucle hacía crecer SP. Ahora `PUSH:R → LR` y `POP:R → PC`, con test en
  `TestOpcodesDelIPAReal`. Las instrucciones VFP `0xEE2x/0xEE3xF000` son
  aritmética VFP (ARM ARM, tabla de VFP data-processing), no operaciones de
  pila: no era su semántica la que fallaba.

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 2000000
```
```
pasos=2000000 pc=0x0009EBB6 simbolo=__Z20sio2CheckCertificatev estado=pausado error= terminada=false svcs=65123
```

- **Causa del SP corrupto localizada**: el prólogo es correcto
  (`push {r4-r7,lr}` → SP `0x154E64→0x154E50`, `sub sp,#0xC` → `0x154E44`),
  pero en el bucle de `sio2CheckCertificate` se repite
  `pop.w {r2,r3,r4}` + `pop.w {r4,r5,r6,r7,lr}` sin `push` compensatorio, por
  lo que SP crece 32 bytes por iteración (`0x154E44 → 0x155ED0` en ~17
  vueltas). Las instrucciones que deberían equilibrar el marco son
  `0xEE36F000`, `0xEE32F000`, `0xEE2EF000` y `0xEE2AF000` (prefijo VFP/co-
  procesador `0xEE`), que hoy se registran como NOP observado sin efecto.

```
IOS_DEBUG_LOOP=1 tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 800000
```
```
0x9EBA0 0xB5F0 sp=0x154E64   # push
0x9EBA2 0x465E sp=0x154E50
0x9EBAA 0x4CDA sp=0x154E44   # sub sp,#0xC
0x9ECD4 0x4690 sp=0x154E50   # pop.w sin push previo
0x9ECDC 0x1C28 sp=0x154E64   # siguiente iteración
...
0x9ECDA 0xBDF0 sp=0x155ED0
```

- **Caracterización del bucle actual**: `sio2CheckCertificate` se invoca
  160 veces en 800.000 pasos (~5.000 pasos por llamada) y la ejecución sigue
  dentro de esa función tras 10.000.000 de pasos, sin error pero sin emitir
  `glClear`/`glDrawArrays`. La instrumentación muestra que **todas las
  llamadas salen del mismo sitio**: `BL` en `0x9F128`, con
  `LR=0x9F12D` y SP restaurado a `0x154E64` en cada entrada. No es un bucle
  interno: es una cadena de llamadas que se repite desde un nivel superior
  (compatible con un bucle de juego). Por tanto no hay evidencia de que un
  recurso no mapeado sea la causa; la hipótesis anterior queda descartada.
  La vía siguiente es la inicialización de punteros de función del motor
  `sio2` —sin ella el bucle no llega a las rutinas de renderizado— y el
  valor de retorno que el llamador evalúa, sin forzar ese retorno.
- **Hipótesis de la región `0x9F104` descartada**: `0xF000EBFE` es
  `BLX inmediato` Thumb→ARM (máscara ISA `0xF800D001`); se implementó con su
  semántica de cambio a A32 y test. Pero la instrumentación muestra que esa
  región **no se ejecuta** —sólo aparece un `BLX` en `0x7508`—, así que no
  era la causa del bucle. Queda como paridad añadida al decodificador, no
  como solución del bloqueo.
- **Temporizador HLE capturado**: `scheduledTimerWithTimeInterval:` ya no es
  un NOP opaco: `Llamar` registra el selector que la app programa, el
  intervalo (bits float de AAPCS R2) y el flag de repetición de la pila, con
  test `TestTemporizadorHLE`. En el IPA real:

```
IOS_DEBUG_GL=1 ... ipaejecutar ... | grep 'timer candidatos'
```
```
timer candidatos r4="sharedAccelerometer" r5="scheduledTimerWithTimeInterval:target:selector:userInfo:repeats:" r2=0xA0000000
```

  Es decir, la app programa un temporizador para sondear el acelerómetro,
  no un `drawView:`. El bloqueo real es que el motor no entrega todavía esos
  eventos (`accelerometer:didAccelerate:` existe en `templateAppDelegate`).
- **Marco de eventos terminales corregido**: esos eventos ahora restauran
  registros, SP y estado Thumb/ARM antes de detener la máquina; el puntero
  `SP+0x2ED` dejó de salirse del final de la memoria. Además el arnés reserva
  1 MiB adicional sobre los segmentos para pila y HLE (un iPhone real tiene
  mucha más RAM). El bloqueo persiste en `0x9EBD2` pero con otra causa: el
  registro de eventos muestra un acceso en `0x141`, dentro de la cabecera,
  así que el desvío del puntero es previo a ese `strb`. Vía siguiente: rastrear
  quién escribe `0x141` en el registro base, sin inventar datos.
- **Rastro del acceso bajo confirmado**: con `IOS_DEBUG_GL=1` el intérprete
  registra la base de esas instrucciones:

```
acceso bajo 0x141 desde PC 0x9F112 base=0x1 delta=320 thumb=true
acceso bajo 0x1B5 desde PC 0x9F11E base=0x1 delta=436 thumb=true
acceso bajo 0x141 desde PC 0x9F122 base=0x1 delta=320 thumb=true
```

  Es decir, la base no es un puntero sino el valor `1` cargado por
  `movs r1,#1` en `0x9F0FE`; la estructura que la app lee desde `[r5]` no
  contiene el puntero que espera.
- **Causa raíz corregida**: esos `0xF000 Exxx` no eran coprocesador: son
  **`BLX inmediato` Thumb→ARM** y mi regla de coprocesador los opacaba. Además
  el cálculo del destino usaba J1/J2 en vez de `I1=NOT(J1 XOR S)` e
  `I2=NOT(J2 XOR S)`, por lo que la llamada ARM caía en `__LINKEDIT`. Con
  ambas correcciones el IPA supera `sio2CheckCertificate` y ejecuta sin error
  800.000 pasos (`pc=0x1AB2A0`), y a 958.216 pasos llega a otra laguna
  (`escritura en PC desde procesamiento de datos`). El rastro ampliado muestra
  que las últimas 200 instrucciones están en memoria de pila llena de ceros
  (`0x2459BC..0x245ABC`), es decir, la app ya había entrado en esa región
  antes de la instrucción inválida. Con `IOS_DEBUG_GL` se ve que un `LDM`
  carga `PC=0x245EB0` (el stub de retorno de evento HLE) desde la pila, y el
  SVC de fin de evento restaura una continuación que vuelve a caer en la
  región de ceros.
- **Causa del salto a ceros corregida**: el primer salto fuera de `__TEXT`
  ocurrió en el `BLX inmediato` de `0x9F016`, cuyo destino se calculaba con
  `imm10H`/`imm10L` invertidos (ARM ARM A8.8.25). Con el orden correcto el
  destino cae en código ARM real (`0x9F400`) y el IPA ya no entra en la pila:
  ejecuta 781.411 pasos y termina limpiamente vía `_exit`, con 3 eventos UIKit
  y 1 cuadro, sin error. Sigue sin haber `glClear`/`glDrawArrays`: la app
  sale antes de iniciar su bucle de renderizado. La vía siguiente es la
  inicialización del bucle de juego (temporizador/animación) para que los
  cuadros se encadenen, sin inventar llamadas GL. No se afirma imagen visible
  ni app jugable. El proyecto no elude FairPlay (`LEGAL.md`).
- **Bucle de render encadenado**: cuando el callback del evento llega al punto
  de salida, `FinalizarEvento()` recupera el marco y el bucle entrega el
  siguiente cuadro. Ahora el IPA ejecuta 16.315 cuadros reales en 3M pasos,
  con 8.158 `createFramebuffer:` y `presentRenderbuffer:` y las llamadas GL de
  configuración correspondientes, sin error. Sin embargo `drawView:` todavía
  no dibuja: en `0x7328` comprueba un puntero de función del motor `sio2` que
  está a cero y por eso salta el `blx r0` de renderizado. La vía concreta es
  inicializar ese puntero desde el ejecutable, no inventar `glDrawArrays`.
- **Cadena de punteros de `drawView:` inspeccionada**: en `0x7328` el
  emulador ve `r0=0x400C` (vista), `r3=0` y `r4=0xBDBD0`, con
  `[0xBDBD0]=0`. La instrumentación de `Escribir32` confirma que **ninguna
  instrucción escribe jamás `0xBDBD0`** en toda la ejecución, así que el
  puntero global del motor `sio2` queda nulo y el `blx r3` de renderizado
  nunca se toma. La vía concreta es encontrar por qué la inicialización de
  `sio2` no almacena ese global, no asignarlo artificialmente.
- **Búsqueda de la ruta de inicialización**: el valor `0xBDBD0` aparece en el
  ejecutable sólo como dato en tres posiciones (`0xAD070`, `0xE21F8`,
  `0xEC274`). La instrumentación byte a byte confirma que en tiempo de
  ejecución **no hay ningún `Escribir8`/`Escribir32` en `0xBDBD0`** (sólo las
  escrituras iniciales de ceros al cargar el segmento), mientras que los
  vecinos `0xBDBD8` y `0xBDBDC` sí se escriben con punteros de pila. Es decir,
  la app nunca ejecuta la ruta que publica el singleton `sio2`. Ésa es la
  causa confirmada del `pixeles=0`; fijarla exige reproducir esa inicialización
  desde el propio ejecutable, no falsificar el framebuffer.
- **Causa de que `sio2Init` se cortara**: todo `bx` marcaba `PorBLX=true`,
  incluido el `bx lr` ordinario; el siguiente SVC de la trampolina dyld
  restauraba LR con la dirección de salida (`0x3800`) en vez del retorno real,
  por lo que `sio2Init` se detenía en el `BLX` de `0x9F016`. Ahora sólo
  `bx <registro distinto de LR>` marca llamada de cola; con esto `sio2Init`
  continúa hasta `0x9F022` y ejecuta el `str` que publica el singleton. Falta
  verificar que ese valor llegue a `drawView:` y active el `blx r3` de
  renderizado.
- **Retorno Thumb corregido**: el `BLX` Thumb→ARM guardaba LR sin el bit 0,
  así que `bx lr` volvía en modo ARM y `sio2Init` ejecutaba código Thumb como
  A32. Con `retorno|1` el intérprete vuelve a Thumb y `sio2Init` llega al `str`
  en `0x9F022`: la instrumentación confirma `sio2 vecino 0xBDBD0 = 0x1`, es
  decir, el singleton ya se publica. El siguiente `BLX` en `0x9F030` calcula
  un destino fuera de `__TEXT` (`0x203C914`), que es el bloqueo actual; la
  vía es corregir ese inmediato, no falsificar el render.
- **Extensión de signo del BLX corregida**: el bit de signo del inmediato de
  25 bits es `S` (bit 24), no el bit 25. Con `imm -= 1<<25` cuando `S=1`, el
  `BLX` de `0x9F030` pasa de `0x203C914` (datos) a `0x3C914` (`__TEXT`). La
  ejecución continúa y aparece una nueva llamada real (`_strrchr`), con
  16 enlaces dyld, antes de detenerse en `0x9889E1` (otro salto a datos). Ése
  es el bloqueo actual. No se afirma imagen visible ni app jugable. El
  proyecto no elude FairPlay (`LEGAL.md`).


```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 3000000
```
```
UIKit ... cuadros=16315 ... svcs=252726 enlazadas=15
HLE llamadas=map[... _glGenFramebuffersOES:8158 _glFramebufferRenderbufferOES:16314 ...] 
pasos=3000000 simbolo=-[EAGLView createFramebuffer] estado=pausado error= terminada=false
```
- **Evento cooperativo implementado**: `SvcEventoFin` (11) permite entregar
  un IMP con pila propia y restaurar registros, PC, LR, SP **y el estado
  Thumb/ARM** al volver (`TestEventoTemporizadorPreservaMarco`). Los eventos
  de ciclo de vida/render siguen siendo terminales; el temporizador sí
  preserva el marco. Con esto el IPA avanza a 781.549 pasos, pero se detiene
  en `0x9EBD2` (`sio2CheckCertificate`) por un puntero inválido en un `strb`.
  La vía siguiente es ese puntero, no simular `glDrawArrays`. No se afirma
  imagen visible ni app jugable. El proyecto no elude FairPlay (`LEGAL.md`).

- **Relocaciones externas aplicadas**: el IPA tiene 348 entradas en
  `LC_DYSYMTAB` (`extreloff=0xEC1F0`) que apuntan a punteros `__objc_*` y que
  el cargador ignoraba. Ahora se parsean (`leerRelocaciones`, test
  `TestLeerRelocaciones`) y `Resolver` escribe la dirección del símbolo
  resuelto. Evidencia:

```
go run ./cmd/ipainfo /home/.../manic2free.ipa | grep rebases
```
```
rebases=0 relocaciones=348
reloc[0]=0xAFE4C _OBJC_CLASS_$_CAEAGLLayer
reloc[1]=0xAFE58 _OBJC_CLASS_$_EAGLContext
```

  Aun así el desvío persiste, así que esas relocaciones no eran la causa
  directa. La tabla ISA pública (QEMU `t32.decode`, de ARM ARM DDI 0406)
  reserva `1111 0111` para SMC/HVC/UDF (`1111 0111 111x`); nuestra palabra
  `0xF79D 0xEC70` (`1111 0111 1001`) no está asignada. Test
  `TestOpcodesDelIPAReal` verifica su rechazo. La vía siguiente es contrastar
  esa palabra con el ARM ARM completo y rastrear el salto que introdujo el
  desvío. La trama sigue en cero y no se afirma app jugable. El proyecto no
  elude FairPlay (`LEGAL.md`).

## D5 — intérprete para V1/V3 (recompilación a WASM diferida)

- El motor ejecuta `Interpretador.Paso()` en un bucle acotado
  (`maquina.Ejecutar`). No hay recompilador de ARM a WASM en el árbol.
- Existe benchmark nativo (`cmd/bench`, ~637k pasos/s) y de navegador
  ([`BENCH-D5.md`](BENCH-D5.md), [`RECOMPILACION-D5.md`](RECOMPILACION-D5.md)).
  La recompilación A32→WASM se activó para el subconjunto verificado con
  resultado `0x107` y un benchmark comparativo de 1000 ejecuciones por ruta.
  El resto del ISA sigue ejecutándose con el intérprete.

## D6 — un solo hilo cooperativo

- **D6 reabierta por el usuario y avanzada**: `maquina/hilos.go` añade un
  planificador cooperativo determinista de varias máquinas (round-robin, un
  paso por turno, memoria propia por hilo), expuesto en el navegador como
  `NucleoMotor.crearHilos`/`cargarHilo`/`ejecutarHilos`. Dos hilos ejecutan la
  demo HUD hasta completar 46 pasos cada uno con resultado 55.
- Evidencia ejecutada:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 -run TestPlanificadorCooperativo -v ./maquina
```
```
--- PASS: TestPlanificadorCooperativo
ok  	nucleo/maquina	0.012s
```

- **D6 también ejecuta hilos reales en el navegador**: `scripts/servir.py`
  sirve en el mismo puerto 8765 con COOP/COEP, `web/worker.js` instancia el
  mismo `sonda.wasm` en cada Web Worker y `NucleoMotor.hilosReales(n)` usa un
  `SharedArrayBuffer` con `Atomics.store`/`Atomics.load` para sincronizar.
  `engine-check` verifica `crossOriginIsolated=true`, dos workers y sus
  instantáneas (46 pasos y resultado 55 cada uno).
- El planificador cooperativo de `maquina/hilos.go` sigue disponible como
  modo determinista; los workers son la vía real de concurrencia.

## Codificaciones Thumb-2 aún no implementadas

- El decodificador tiene puntos de degradación explícitos. Evidencia:

```
grep -c 'noImplementada(' cpu/decodificador.go
```
```
29
```

- Thumb16 añade `PUSH`/`POP` (con LR/PC), `CBZ`/`CBNZ`, `LDR`/`STR` relativos
  a SP y `ADD`/`SUB SP`, con demo «Pila» y verificación CDP.
- Están soportadas y verificadas: BL, B.W, B\<cond\>.W, MOV.W, MOVW, MOVT,
  MOV (registro) T3, ADD.W/SUB.W inmediatos, familia de registro desplazado
  (AND/EOR/BIC/ORR/ADD/ADC/SBC/SUB con S) y TST/TEQ/CMP/CMN/MVN con los
  campos especiales `Rd=1111`/`Rn=1111`, TBB, LDRD/STRD, PUSH.W/POP.W,
  transferencias de palabra/byte/media palabra con signo y desplazamiento
  positivo, negativo o de registro.
- Las restantes no se ejecutan por error: devuelven `ErrNoImplementado` y
  emiten el evento `no-implementado`, de modo que son detectables en el
  debugger y en la instantánea JSON.

## Avance 2026-11-28: interworking y VFP

- El `LDM ... pc` de retorno desde código ARM cargaba direcciones con bit 0
  puesto (marcador Thumb) sin conmutar de estado; ahora el bit 0 cambia a
  Thumb y A32 alinea el PC. La familia de coprocesador A32 111 (`0xEE...`,
  VFP) se acepta como NOP observado. Con esto `sio2Init` ejecuta inicialización
  real: `_gettimeofday`, `sysctl`, `sysctlbyname`, `printf`, `srandom`,
  `memset`, `_divsi3`, y el IPA alcanza 23 enlaces dyld. El bloqueo actual
  vuelve a ser el `strb` de `sio2CheckCertificate` en `0x9EBD2`.

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 3000000
```
```
pasos=781662 pc=0x0009EBD2 simbolo=__Z20sio2CheckCertificatev estado=error error=acceso a memoria fuera de rango
HLE llamadas=map[... _gettimeofday:1 _printf:4 _srandom:1 _sysctl:2 _sysctlbyname:2 _memset:1 ...] enlazadas=23
```

## Avance 2026-11-28: pila de eventos y carga de recursos

- La pila del evento HLE estaba a 0x200 del final de la memoria; al terminar
  un evento en el punto de salida, SP se quedaba allí y `SP+0x2ED` excedía el
  límite, causando el `strb` inválido en `sio2CheckCertificate`. Ahora la pila
  de eventos se sitúa 1 MiB por debajo del final. Con esto el IPA ejecuta
  10.000.000 de pasos sin error, alcanza 33 enlaces dyld y realiza 10.023
  `fopen`/`fread`/`fclose` y 80.181 `ferror` reales: está cargando recursos.
- Sigue sin haber `glDrawArrays`: los `fread` del HLE genérico no devuelven
  datos ni estados de archivo reales, así que la carga de recursos no
  progresa. La vía siguiente es dar semántica real de stdio sobre
  `Maquina.Recursos` (los 32 archivos del bundle), no simular el render.

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 10000000
```
```
pasos=10000000 simbolo=_fread_file_func estado=pausado error= terminada=false
HLE llamadas=map[... _fopen:10023 _fread:82491 _ferror:80181 _fclose:10022 ...] enlazadas=33
framebuffer pixeles=0 trama=0x0
```

## Avance 2026-11-28: stdio real sobre recursos

- Implementado `maquina/stdio.go`: `sprintf` (subconjunto `%s/%d/%u/%x/%X`),
  `fopen` (resuelve el nombre contra los 32 recursos del bundle y devuelve un
  FILE* simulado), `fread` (copia bytes reales y avanza la posición), `fseek`,
  `ftell`, `ferror` y `fclose`, con test `TestStdioHLE`. El bucle de carga de
  recursos pasó de 10.023 `fopen` a 1 y de 82.491 `fread` a 22 en 3M pasos.
- Sigue sin haber `glDrawArrays`: la ejecución cae en `0x326F6974` (datos)
  después de la carga. La vía siguiente es ese salto, no simular píxeles.

## Avance 2026-11-28: colisión de pila de eventos con heap

- La pila del evento HLE se situó primero 1 MiB por debajo del final
  (`0x145ED0`), donde coincidía con el heap de `_malloc` (`sprintf` escribía
  la ruta en `0x145E60`). Al separarla 128 KiB por debajo del final
  (`0x225ED0`) la colisión desapareció del heap.
- El bloqueo restante es un `POP/LDM` que carga PC desde `0x225E60`, justo
  donde `sprintf` acaba de escribir `"sio2..."` (`0x326F6973` = bytes
  `73 69 6F 32`). Es decir, el marco de la app y su buffer de ruta se solapan
  en el evento; la vía es corregir el tamaño del marco del callback, no
  inventar un valor de PC.

```
IOS_DEBUG_GL=1 ... ipaejecutar ...
```
```
sprintf dst=0x225E60 fmt="%ssio2.%s"
LDM carga PC 0x326F6973 desde 0x225E60 base=0x225E50
```

## Avance 2026-11-28: solapamiento de marco localizado

- El `POP` que falla está en `0x9ECDA` (`pop.w {r4,r5,r6,r7,pc}`) con
  `SP=0x225E50`; carga PC desde `SP+0x10=0x225E60`, justo donde `sprintf`
  había escrito `"sio2"` (`0x326F6973`). Es decir, el buffer local que la app
  construye con `sprintf` coincide con la ranura de LR guardada por su propio
  prólogo. La vía concreta es corregir el cálculo de la dirección local
  (`ADD/SUB Rd, SP, #imm`) en esa función, no inventar un PC.

```
IOS_DEBUG_GL=1 ... ipaejecutar ...
```
```
sprintf dst=0x225E60 fmt="%ssio2.%s"
LDM carga PC 0x326F6973 desde 0x225E60 sp=0x225E50 pc=0x9ECDA thumb=true
```

## Avance 2026-11-28: marco de sprintf localizado

- El `sprintf` que construye la ruta se llama desde `LR=0x9EC27`; la
  instrucción `0x9EC1C` es `ADD r0, SP, #0x1C`. En ese momento `SP=0x225E44`,
  luego `dst=0x225E60`. Al ejecutar el `POP` de `0x9ECDA`, `SP=0x225E50` y su
  ranura de LR es `SP+0x10=0x225E60`: la misma dirección. Es decir, SP subió
  0xC bytes entre ambos puntos, y el buffer local pasó a coincidir con el LR
  guardado. La vía concreta es auditar los `POP` intermedios que incrementan SP
  sin `PUSH` compensatorio (marco del evento), no cambiar el PC a mano.

```
IOS_DEBUG_GL=1 ... ipaejecutar ...
```
```
sprintf dst=0x225E60 fmt="%ssio2.%s" lr=0x9EC27 sp=0x225E44
LDM carga PC 0x326F6973 desde 0x225E60 sp=0x225E50 pc=0x9ECDA
```

## Cómo cerrar cada límite

| Límite | Condición para cerrarlo |
| --- | --- |
| D1 | Decisión nueva del usuario y decodificador AArch64 con vectores dorados. |
| D3 | Binario propio legal con dependencias reales y `dyld` que las resuelva; nunca DRM. |
| D5 | Benchmark que muestre que el intérprete no alcanza el objetivo y recompilación verificada. |
| D6 | Decisión nueva y diseño de workers sin romper el contrato observable. |
| Thumb-2 | Codificación concreta + test + patrón dorado; se añade al catálogo. |
