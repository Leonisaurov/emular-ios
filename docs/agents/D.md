# Handoff D — Compatibilidad real, cargador y servicios

- Objetivo inicial (D1): causa raíz de la guarda de transición del IPA actual
  (`door_handler` 0x6BF50: `integerForKey:@"level1"`, `sl==0x1728`,
  `_unlockall_levels`) con trazas de NSUserDefaults y flujo real de la app.
  Después D2: inventario automático de símbolos y verificación en disco de
  `mm3freeipad.ipa` / `manic2free` (arquitecturas, procedencia).
- Reserva temporal exclusiva: `maquina/dyld.go` para D1; `loader/*`,
  `cmd/ipainfo/*`, sondas en `cmd/ipaejecutar/*`. Worktree
  `IOS-wt/compatibility`, puerto 8770.
- Ya leído: `docs/ESTADO.md` §5–§7, `docs/REGISTRO.md` cabecera (pad a 9,35 de
  la puerta 2, ±12 sostenido >100M pasos; las 3 condiciones fallan en limpio).
- Restricciones: **prohibido** forzar `_unlockall_levels`, escribir
  preferencias de progreso, teletransportar o usar sondas como evidencia de
  jugabilidad; prohibido copiar IPA privados al worktree o a git; símbolos
  desconocidos se listan, no se sustituyen por éxito silencioso.
- Done esperado: informe de causa clasificada (HLE incorrecto / interacción /
  restricción legítima) con comandos y salidas literales; si hay corrección,
  test general en verde con
  `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`.
- Entrega: (vacía de momento; la rellena D en su worktree y el orquestador la integra)

## Entrega D1-GUARDA-LEVEL1 (2026-12-10) — causa clasificada: (iii) restricción legítima

Worktree verificado antes de escribir: `pwd=/data/home/Develop/Emular/IOS-wt/compatibility`,
rama `agent/compatibility`, HEAD `b98eb64b8f689020c0c6c3f737ab804fbdc64bb2`, limpio.

### Qué es la guarda (desensamblado de `door_handler` 0x6BF50 en el IPA, solo lectura)

- `level_handler` llama dos veces por cuadro: puerta 1 en `0x6D260`
  (`x=137,y=37, target=0x71728 "level1", keyCStr en stack[4]=0x72BEC ""`) y puerta 2 en
  `0x6D27A` (`x=138,y=-80, target=0x71730 "level2", keyCStr=0x71728 "level1"`,
  rótulo `"  Locked (Make Goal Time on Level 1)"` en `0x75D04`).
- Tras la ventana ±43 (`0x6BF96/0x6BFAC`), `door_handler` ejecuta
  `integerForKey:[NSString stringWithUTF8String:keyCStr]` (`0x6BFB8/0x6BFCC/0x6BFD6`,
  selectores en globales `0x819CC/0x819C8/0x81B00`). Si `>0` (`0x6BFDA cmp/bgt`) abre.
- **`sl == 0x1728` no existe**: en `0x6BFE0` se compara `sl` (arg `r2` = cadena C del
  nivel destino) con el literal de `0x6BFDE` → `r3=0x71728`, dirección de `"level1"`.
  El `0x1728` de `ESTADO.md` §7 es la cola de `0x71728`. Para la puerta 1
  `sl==r3` siempre (mismo puntero) → abierta sin progreso. Para la puerta 2
  `sl=0x71730 != 0x71728` → solo queda `_unlockall_levels` (global `0x8FF0C`,
  `0x6BFE8 cmp #1`), que la app no escribe en el flujo normal.
- La clave que lee cada puerta es el **nombre del nivel anterior**, no el suyo:
  puerta 1 lee `""` (y la salva el puntero), puerta 2 lee `"level1"`.

### Quién escribe `level1` en el flujo natural (legítimo)

`level_end_check` (0x6CC44), al llegar la bola a la meta dentro de level1:
`stringWithUTF8String:_currentlevel` (`0x6CD3C`, `_currentlevel=0x8FF00="level1"`)
y `setInteger:[0x8FEEC] forKey:` (`0x6CD48-0x6CD4C`). Registro en vivo previo:
`DEFSET paso=41105076 clave="level1" valor=8 lr=0x6CD4D` (`docs/REGISTRO.md:17157`).
No hay UI que lo desbloquee: el menú SIO2 es pausa (`docs/REGISTRO.md:17308`:
«Select a level by rolling through one of the doors… Begin with Level 1»).

### Descarte de (i) defecto HLE y de (ii) interacción

- Test nuevo `TestNSUserDefaultsNSStringSintetico` (`maquina/maquina_test.go`):
  camino exacto `stringWithUTF8String:` → `setInteger:forKey:` →
  `integerForKey:` con NSString sintético (`NSKE`), clave vacía y clave ausente.
  Verde (`tcr … go test -run TestNSUserDefaults`): ida y vuelta `8`, `""→0`, ausente→0.
  `claveDeObjeto` (`maquina/dyld.go:2625`) resuelve las tres formas de clave.
- Traza en el binario real (sonda de posición `IOS_ESCRIBE_PASO`, solo aísla el
  HLE; no es jugabilidad): puerta 2 lee
  `DEFAULTS paso=15864878 clave="level1" valor=0 … w=4E534B45,…,6576656C,0000316C`;
  puerta 1 lee `DEFAULTS paso=15863068 clave="" valor=0`. Logs en
  `~/Develop/.tmp/d1guarda/probe-door2.log` y `probe-door1.log` (IPA nunca copiado
  al worktree; Mach-O y scripts solo en `~/Develop/.tmp/d1guarda/`).
- Con el pad la bola sostuvo ±12 en puerta 2 >100M pasos
  (`docs/REGISTRO.md:47-50`) y aun así no hubo transición: manda la guarda, no el control.

### Verificación

- Comando: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
  Salida: `ok nucleo/loader 0.006s` / `ok nucleo/maquina 0.045s`.
- Corrida natural con piloto (200M pasos, `IOS_AUTOGUIA_OBJETIVO="138,-80"`):
  sin lecturas de puerta (la bola no entró en ±43 en ambos ejes); claves
  `music_off`/`showed_welcome` resueltas bien (`run200m.log`). No se presentó
  ninguna sonda como jugabilidad.

### Clasificación y vía legítima siguiente

**(iii) Restricción legítima de la app** (progresión por niveles guardada en
`NSUserDefaults`); no hay defecto HLE que corregir en `dyld.go` para D1 y no se
tocó código de servicio (solo el test general añadido). Vía legítima: entrar a
level1 por su puerta (siempre abierta; el problema restante es de **control**
hasta `(137,37)` contra la pendiente, no de guarda), completar la meta con
entrada real (eso escribe `level1>0`) y entonces la puerta 2 abre por el flujo
natural. Deuda separada, no causa raíz intra-sesión: `NSUserDefaults` es solo
en memoria (`maquina/frameworks.go:249`), sin persistencia entre sesiones.
