# Registro de trabajo — Emular/IOS

## Estado actual

- **Objetivo vigente**: ejecución real del IPA de referencia hasta dibujo
  visible (`glDrawArrays`/`glDrawElements` y `framebuffer pixeles > 0`), con
  documentación continua de cada paso.
- **Rama / commit**: `main`, sobre `afbce7c` con cambios locales en
  `cpu/decodificador.go`, `cpu/decodificador_test.go`, `cpu/interprete.go` y
  `cpu/interprete_test.go` (sin commitear al escribir esta entrada).
- **Qué funciona ya**: tres correcciones reales del intérprete (bit D en
  datos de registros altos Thumb, STM/LDM Thumb de 16 bits e interworking de
  POP/LDM con PC). El IPA ya completó 3.000.000 de pasos sin error, con
  `trama_hash=0x4F2D9F141EEDA325` y llamadas GL reales (`glClear`,
  `glClearColor`, `glBindBuffer`, `glBufferData`, `glEnableClientState`).
  Tests: `go test -p 1 ./cpu ./maquina ./core ./loader ./platform` en `ok`.
- **Bloqueo**: `framebuffer pixeles=0`: se limpia el framebuffer pero todavía
  no se alcanza `glDrawArrays`. Tras reubicar el heap y admitir saltos por
  tabla, la ejecución llega a ~1.080.000 pasos; el constructor
  `btPoolAllocator` (`0x54A64`) vuelve a escribir en `__TEXT` porque la app
  usa arenas fijas (`0x2A8000`, `0x88000`, `0x3D428`) que se solapan con el
  código en nuestro mapa de memoria. No se inventan píxeles ni se fija PC.
- **Siguiente vía concreta**: modelar el asignador de arenas del juego (las
  tres bases fijas y suavizado de solapamiento con `__TEXT`) o cargar esas
  arenas como segmentos de datos propios antes de ejecutar; después continuar
  hasta `glDrawArrays` y píxeles > 0.

## Entradas

### 2026-11-28 02:10 — Causa raíz del salto a "sio2": bit D ignorado en Thumb
- Objetivo: explicar por qué `sprintf` sobrescribía el LR guardado y el POP
  cargaba `0x326F6973` ("sio2") como PC.
- Hecho: capstone (instalado con `pip --user`) confirmó que `0x44A5` es
  `add sp, r4` y `0x449D` es `add sp, r3`. El decodificador sólo aplicaba el
  bit D (bit 7) en MOV/BX, así que los ejecutaba como `add r5,r5,r4` y
  `add r5,r5,r3`, dejando el SP sin los ajustes reales del marco. Se corrigió
  `decodificarThumb` para aplicar el bit D también en ADD/CMP y se añadió
  `TestDatosRegistrosAltosConBitD`.
- Comando: `python3 -c "... capstone ..."`;
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu ./maquina`
- Salida: capstone `44A5 add sp, r4`; tests `ok nucleo/cpu 0.004s`,
  `ok nucleo/maquina 0.097s`. Tras el fix el fallo avanzó al paso 783.269 en
  `-[EAGLView startAnimation]` (antes 783.259 en `sio2ActionLoad`).
- Estado: HECHO. Siguiente: soportar la instrucción que bloqueaba el nuevo punto.

### 2026-11-28 02:20 — STM/LDM Thumb de 16 bits añadidos
- Objetivo: pasar de `-[EAGLView startAnimation]` sin error de decodificación.
- Hecho: capstone identificó `0xC008` en `0x705C` como `stm r0!, {r3}`. El
  decodificador no tenía STM/LDM de 16 bits (sólo PUSH/POP y las formas .W).
  Se añadió el caso `0xC000`/`0xC800` con base Rn, writeback y modo IA, más
  `TestStmLdmThumb16`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina` y
  `tcr ... go run ./cmd/ipaejecutar ... 3000000`
- Salida: tests `ok`; el fallo avanzó al paso 783.317 con PC `0x3EDE8441`.
- Estado: HECHO. Siguiente: explicar el PC inválido del marco siguiente.

### 2026-11-28 02:30 — Interworking de POP/LDM con PC corregido
- Objetivo: evitar que un retorno a código ARM desde Thumb se ejecutara como
  Thumb (PC `0x3EDE8441`, SP saltando a `0xAFCA8`).
- Hecho: `ejecutarBloque` ponía `Thumb=true` si el bit 0 del PC cargado era 1,
  pero no lo ponía a `false` si era 0. Ahora `i.Thumb = valor&1 != 0` y se
  limpia el bit 0 del PC, igual que en BX/LDR-PC. Se añadió
  `TestPopPCInterworking` con retornos a ARM y a Thumb.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina` y
  `tcr ... go run ./cmd/ipaejecutar ... 3000000`
- Salida: tests `ok`; `framebuffer pixeles=0 trama=0x4F2D9F141EEDA325`;
  `pasos=3000000 ... estado=pausado`; `resultado=en-ejecucion`. Llamadas GL
  nuevas: `_glClear:1`, `_glClearColor:1`, `_glBindBuffer:2`,
  `_glBufferData:2`, `_glEnableClientState:1`.
- Estado: HECHO. Siguiente vía: ejecutar 10 M pasos y comprobar si aparecen
  `glDrawArrays`/píxeles; si no, ampliar el HLE de dibujo.

### 2026-11-28 02:45 — LDRSB con desplazamiento por registro mal decodificado
- Objetivo: explicar el bucle infinito en `0x39BEC` a 10 M pasos (mismo PC y
  mismas llamadas GL que a 3 M).
- Hecho: capstone dice que `0xE19230D1` es `ldrsb r3,[r2,r1]`, mientras el
  decodificador lo ejecutaba como `orrs r3,r2,r1,asr r0`. El patrón de
  transferencia de media palabra sólo cubría el offset inmediato (I=1) y la
  detección de offset por registro usaba una máscara errónea. Se corrigieron
  ambos puntos y se añadió `TestMediaPalabraA32ConRegistro`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina`;
  `tcr ... go run ./cmd/ipaejecutar ... 3000000`
- Salida: tests `ok`; el bucle `strlen` terminó y el fallo avanzó al paso
  809.494 en `btPoolAllocator::btPoolAllocator` (`str r3,[r0]` fuera de rango).
- Estado: HECHO. Siguiente: identificar el puntero basura entregado al
  constructor.

### 2026-11-28 03:00 — RAM insuficiente y HLE de asignación C++
- Objetivo: eliminar los punteros basura en constructores C++.
- Hecho: (1) el margen de RAM del arnés era 1 MiB y el pool escribía en
  `Tamano()+0x100`; se amplió a 2 MiB. (2) `_calloc` no tenía manejador y
  devolvía `R0` sin tocar; se implementó con puesta a cero. (3) `__Znwm`,
  `__Znam`, `__ZdlPv` y `__ZdaPv` tampoco tenían manejador: el tamaño pedido
  se devolvía como puntero (p. ej. `__Znwm(0x178)` → `0x178`). Se implementaron
  sobre el heap simulado. Tests `TestCallocHLE` y `TestOperatorNewHLE`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina` y ejecución del IPA.
- Salida: tests `ok`; el fallo avanzó de 809.494 a 872.415 pasos, con
  inicialización GL real (`glClear`, `glBindBuffer`, `glBufferData`) y
  `trama_hash=0x4F2D9F141EEDA325`.
- Estado: HECHO. Siguiente: analizar el salto a `PC=0x0` con `SP=0x14`.

### 2026-11-28 03:05 — VPUSH/VPOP ajustan SP (antes eran NOP)
- Objetivo: corregir el desalineamiento de marcos C++ causado por `vpush`.
- Hecho: capstone confirmó `0xED2D8B10` = `vpush {d8-d15}` (-64 bytes de SP)
  y `0xECBD8B10` = `vpop {d8-d15}` (+64). El decodificador las trataba como
  coprocesador NOP, dejando SP 64 bytes demasiado alto. Se añadió
  `OperacionVFPPila`, su decodificación (A32 y Thumb-2) y el ajuste real de
  R[13], con `TestVFPPila`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina`
- Salida: `ok nucleo/cpu 0.004s`, `ok nucleo/maquina 0.103s`.
- Estado: HECHO. Siguiente: verificar con el IPA y limpiar instrumentación.

### 2026-11-28 03:15 — Verificación completa y limpieza
- Objetivo: dejar el árbol limpio, el WASM actualizado y todas las comprobaciones
  en verde tras las correcciones.
- Hecho: se retiró la instrumentación temporal (`IOS_DEBUG_WRITE`, trazas
  puntuales de `0x43D30`, `strlen`, `ctor` y `ptr7E778`); se mantuvo el
  registro de registros en errores y el debug HLE por `IOS_DEBUG_HLE`. Se
  aplicó `gofmt` a los archivos tocados y se reconstruyeron ambos targets.
- Comando: `make verificar`;
  `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html`;
  `node scripts/cdp-check.mjs`;
  `IPA_PATH=... node scripts/engine-check.mjs`
- Salida: `make verificar` sin `FAIL` (todos los paquetes `ok`); HTTP `200 31034`
  y WASM `200 5698633`; CDP `"solape": false`, `"medidasValidas": true`,
  `"errores": []`, `"ok": true`; engine-check `"comprobaciones"` todas `true`,
  `"errores": []`, `"ok": true`.
- Estado: HECHO. El IPA de referencia no dibuja aún píxeles; la vía restante
  está descrita en `Estado actual`.

### 2026-11-28 03:30 — Puntero de pool inválido corrompe `__TEXT`
- Objetivo: explicar el salto a `PC=0x0` con `SP=0x14` en el paso 871.428.
- Hecho: instrumentación acotada mostró que en `0x7D9B8` (que en el binario
  contiene `ldm sp!,{r8,r10,r11}`) se escribió `0x0007DA40`. El escritor es
  `str r3,[r0]` en `0x54A64`, dentro de `btPoolAllocator::btPoolAllocator`:
  inicializa una lista enlazada sobre un bloque de memoria cuyo puntero base
  llega en `R0`. En las tres entradas observadas a `0x54A40`, `R0` valía
  `0x2A8000`, `0x50000` y `0x88000` (válidos), pero en la entrada que corrompe
  el código vale `0x7D9B8`, dentro de `__TEXT`. El llamador está en `0x3E56C`
  (`bl` a la trampolina `0x9F858`, que carga su IMP desde la GOT `0xAD400`);
  `LR=0x3E570` al momento de la escritura. La instrucción corrompida deja
  `SP=0` y el `ldm sp!,{r4,r5,r6,r7,pc}` siguiente carga `PC=0`.
- Comando: `env IOS_DEBUG_SP=1 tcr ... go run ./cmd/ipaejecutar ... 900000`;
  `env IOS_DEBUG_WRITE=1 tcr ... go run ./cmd/ipaejecutar ... 900000`;
  `tcr ... go run ./cmd/des ... 0x54A40 0x54A70 4` y
  `... 0x3E540 0x3E580 4`
- Salida: `SP bajo rast pc=0x7D9BC desde=0x7D9B8 0X325D9C -> 0X0 ... op=0x7DA40`;
  `str texto pc=0x54A64 dir=0x7D9B8 valor=0x7DA40`;
  `pool pc=0x54A40 r0=0x2A8000/0x50000/0x88000`.
- Estado: BLOQUEADO con evidencia y vía concreta; la instrumentación temporal
  fue retirada y el árbol quedó limpio en el commit `1efbd34`.

### 2026-11-28 04:00 — Heap por encima de los segmentos y saltos por tabla
- Objetivo: evitar que las asignaciones HLE sobrescriban `__TEXT` y admitir
  los saltos por tabla de la app.
- Hecho: (1) `baseHeap(imagen, tamano)` coloca el asignador bump 64 KiB por
  encima del final de los segmentos; con imágenes pequeñas conserva `0x2000`.
  Se añadió `TestHeapPorEncimaDeSegmentos`. (2) `verificarDatos` permitía
  ADD/MOV a PC; capstone identificó `0x908FF101` como `addls pc,pc,r1,lsl #2`
  en `sio2ResourceAdd`. Se aceptó ese patrón y se aplicó interworking en
  `ejecutarDatos`. Se añadió `TestAddPCDesplazamientoRegistro`.
- Comando: `tcr ... go test -p 1 ./...` y
  `tcr ... go run ./cmd/ipaejecutar ... 3000000`
- Salida: tests `ok`; el IPA avanzó de 872.415 a 1.080.030 pasos, con
  `glClear`/`glBufferData` y `trama_hash=0x4F2D9F141EEDA325`. `make verificar`,
  CDP (`ok: true`) y engine-check (`ok: true`) en verde.
- Estado: HECHO. Siguiente vía: arenas fijas con solapamiento de código,
  descrita en `Estado actual`.

### 2026-11-28 01:50 — Registro continuo añadido al AGENTS del proyecto
- Objetivo: que el agente documente todo el tiempo qué hace y cómo, no solo al
  cerrar con un traspaso puntual.
- Hecho: se añadió la sección 12 a `AGENTS.md` tras la sección 11, con formato
  obligatorio de entrada, entradas solo añadidas y `## Estado actual` siempre
  actualizado. Se revirtió el cambio que se había hecho por error en el AGENTS
  global (`~/.config/opencode/AGENTS.md`) y se borró el `REGISTRO.md` creado en
  `/home/rocky`.
- Comando: `read` + `edit` sobre `AGENTS.md` (workdir
  `/home/rocky/Develop/Emular/IOS`); `rm -f /home/rocky/REGISTRO.md`.
- Salida: sección 12 insertada al final de `AGENTS.md`; sin errores.
- Estado: HECHO. Verificar en la siguiente sesión que las entradas se escriben
  sin que se pidan.
