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
`DEFSET paso=41105076 clave="level1" valor=8 lr=0x6CD4D` (`docs/REGISTRO.md:17158`).
No hay UI que lo desbloquee: el menú SIO2 es pausa (`docs/REGISTRO.md:17308`:
«Select a level by rolling through one of the doors… Begin with Level 1»).

### Reproducibilidad del desensamblado (crítica modo B)

El IPA nunca se copió al worktree: `analysis.py` lo lee como ZIP en memoria y
deja el ejecutable solo en `~/Develop/.tmp/d1guarda/exe.bin`. Comandos literales
(reproducidos el 2026-12-10 tras la crítica, salida idéntica):

```
python3 /data/home/Develop/.tmp/d1guarda/analysis.py
~/Develop/.tmp/capstone-venv/bin/python /data/home/Develop/.tmp/d1guarda/disasm.py
~/Develop/.tmp/capstone-venv/bin/python /data/home/Develop/.tmp/d1guarda/disasm2.py
~/Develop/.tmp/capstone-venv/bin/python /data/home/Develop/.tmp/d1guarda/disasm3.py
```

Salida esencial (`__TEXT` vmaddr `0x1000`, VA = offset+0x1000; salidas completas en
`~/Develop/.tmp/d1guarda/disasm-door.out`, `disasm-lit.out`, `disasm-caller.out`):

```
0x06bf60: 9246       mov      sl, r2
0x06bfbe: 0c9a       ldr      r2, [sp, #0x30]
0x06bfda: 0028       cmp      r0, #0
0x06bfdc: 06dc       bgt      #0x6bfec
0x06bfde: 2e4b       ldr      r3, [pc, #0xb8]
0x06bfe0: 9a45       cmp      sl, r3
0x06bfe2: 03d0       beq      #0x6bfec
0x06bfe8: 012b       cmp      r3, #1
0x6bfde ldr r3, [pc, #0xb8] -> lit[0x6c098]=0x71728 'level1'
0x6bfe4 ldr r3, [pc, #0xb4] -> lit[0x6c09c]=0x8ff0c ''
0x06d246: ldr.w    r4, [pc, #0x9a0] ; lit[0x6dbe8]=0x71728 'level1'
0x06d24a: ldr.w    r3, [pc, #0x988] ; lit[0x6dbd4]=0x72bec ''
0x06d25a: str      r3, [sp, #4]
0x06d278: str      r4, [sp, #4]
0x819c4 0x720cd 'setInteger:forKey:'
0x819c8 0x720e0 'stringWithUTF8String:'
0x819cc 0x720f6 'standardUserDefaults'
0x81b00 0x76140 'integerForKey:'
0x06cd40: 5146       mov      r1, sl
0x06cd42: 3246       mov      r2, r6
0x06cd44: 0346       mov      r3, r0
0x06cd46: 5846       mov      r0, fp
0x06cd48: 04f076e9   blx      #0x71038
```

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

## Correcciones de la crítica modo B (2026-12-10)

1. **Test** (`maquina/maquina_test.go`): la lectura ya no reutiliza el objeto
   escritor; crea un segundo `NSString` fresco vía `stringWithUTF8String:`
   (camino real de la app) y exige que sea un objeto distinto, con los mismos
   asserts (mapa `Defaults["nivel_superado"]==8`, vacía→0, ausente→0).
2. **Cita**: `docs/REGISTRO.md:17157` corregida a `docs/REGISTRO.md:17158`.
3. **Reproducibilidad**: sección «Reproducibilidad del desensamblado» arriba,
   con comandos literales y salida esencial re-ejecutada tras la crítica.

## Entrega D2-INVENTARIO-SIMBOLOS (2026-12-10) — inventario automático por IPA

Sobre lo ya existente (`loader.LeerMachO`, `ResolverDyld`, `ipainfo` con la
lista truncada a 60), sin duplicar:

- `loader/fat.go`: `ArquitecturasMachO`/`EtiquetaArquitectura`/`SliceElegido` —
  lista **todos** los slices fat o thin (32/64 bits) y marca el elegido con la
  misma regla que `SeleccionarSliceMachO` (primer armv7; si no, primer ARM 32).
- `loader/macho.go`: `SegmentoMachO.TamanoMem` (vmsize; `Tamano` sigue siendo
  filesize) y `SeccionMachO.Segmento`.
- `loader/ipa.go`: `IPAInfo.EjecutableCrudo` (bytes originales del ejecutable).
- `loader/dyld.go`: `ResolucionDyld.Exacta` (tabla exacta vs. regla por prefijo).
- `loader/inventario.go` (nuevo): `InventarioMachO`, `InventarioDesdeMachO`,
  `InventarioIPA`, `ArquitecturasIPA` (reserva para fat solo-64: lista las
  arquitecturas y devuelve error explícito, nunca éxito silencioso).
  Imports = símbolos N_UNDF ∪ nombres de los opcodes de enlace dyld.
- `cmd/ipainfo/main.go`: reescrito como inventario determinista (arquitecturas
  → segmentos/secciones → inicializadores → dependencias → conteos →
  **todos** los símbolos sin proveedor; el argumento 2 filtra por subcadena
  sin cambiar el conteo).

Comando único por IPA (build una vez; salidas completas en
`~/Develop/.tmp/d2inventario/{mm3,manic2,manic204}.txt` y reproducidas abajo):

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build -o /data/home/Develop/.tmp/d2inventario/ipainfo ./cmd/ipainfo
/data/home/Develop/.tmp/d2inventario/ipainfo /data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa
/data/home/Develop/.tmp/d2inventario/ipainfo /data/home/Develop/Emular/IOS/web/ipa-ref/manic2free.ipa
/data/home/Develop/.tmp/d2inventario/ipainfo /data/home/Develop/Emular/IOS/web/ipa-ref/manic2free-204.ipa
```

Reproducibilidad comprobada: segunda corrida sobre `mm3freeipad.ipa` →
`diff` contra la primera sin diferencias (`diff-exit=0`).

### Resumen por IPA (de las salidas completas siguientes)

| IPA | Arquitecturas | Slice | Entrada | Inicializadores | Dependencias sin proveedor | Imports: exactas / patrón / sin prov. | Definidos / símbolos |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `mm3freeipad.ipa` | thin armv7 | armv7 | 0x3FD8 | `__mod_init_func`: 11 punteros | 7 de 12 (CoreGraphics, CoreLocation, OpenAL, OpenGLES, QuartzCore, libgcc_s.1, libstdc++.6) | 845 = 7 / 216 / **622** | 3363 / 16103 |
| `manic2free.ipa` | fat armv6 + armv7 | armv7 | 0x471C (LC_UNIXTHREAD) | `__mod_init_func`: 12 punteros | 5 de 9 (CoreGraphics, OpenAL, OpenGLES, QuartzCore, libgcc_s.1) | 214 = 7 / 207 / **0** | 3355 / 16084 |
| `manic2free-204.ipa` | thin armv6 | armv6 | 0x21D4 | `__mod_init_func`: 7 punteros | 4 de 8 (CoreGraphics, OpenAL, OpenGLES, QuartzCore) | 225 = 7 / 212 / **6** | 4 / 231 (symtab recortado) |

Los 6 sin proveedor de `manic2free-204.ipa` (lista completa en su salida):
`__ZSt9terminatev`, `___snprintf_chk`, `___strcat_chk`, `___strncat_chk`,
`_fabsf`, `dyld_stub_binder`. Los 622 de `mm3freeipad.ipa` se listan enteros
en su salida (mayoría `__ZN…`/`__ZGV…` de C++ enlazado en el propio binario).

Lectura honesta de la clasificación: «por patrón» significa prefijo en la
tabla de `loader/dyld.go` (`_gl`, `_NS`, `_CG`, …): cuenta como resuelto
estructural, **sin** garantizar servicio exacto en `maquina/`. Las exactas
son solo las 7 de la tabla concreta en los tres IPA. Las dependencias se
clasifican por subcadena (`ResolverDependencias`): CoreFoundation cae en
Foundation por contener «Foundation.framework»; se reporta tal cual.

### Propuesta de texto para COMPATIBILIDAD.md (integra el orquestador en main)

| IPA (procedencia local, fuera de git) | Arquitecturas | Slice ejecutable por el lector | Dependencias | Imports sin proveedor HLE | Estado |
| --- | --- | --- | --- | --- | --- |
| `mm3freeipad.ipa` | thin armv7 (32 bits) | armv7 | 12 LC_LOAD_DYLIB (7 sin proveedor estructural) | 622 de 845 | Referencia H1: ejecuta nivel/HUD; transición natural pendiente de control (D1) |
| `manic2free.ipa` | fat armv6 + armv7 | armv7 (entry LC_UNIXTHREAD 0x471C) | 9 (5 sin proveedor) | 0 de 214 por prefijo (7 exactas) | Inventariado; ejecución no intentada aún |
| `manic2free-204.ipa` | thin armv6 | armv6 | 8 (4 sin proveedor) | 6 de 225 (`__ZSt9terminatev`, `___snprintf_chk`, `___strcat_chk`, `___strncat_chk`, `_fabsf`, `dyld_stub_binder`) | Inventariado; symtab recortado (231 símbolos) |

### Tests (fixtures propios, nunca los IPA privados)

`loader/inventario_test.go`: `TestArquitecturasMachO` (thin + fat mixto con
slice arm64 simulado que se lista sin elegirse), `TestInventarioDesdeMachO`
(unión de imports, exactas/patrón/sin-proveedor, inicializadores),
`TestLeerMachOSeccionInicializadora` (vmsize y segmento de sección),
`TestInventarioIPAFat`, `TestInventarioIPASolo64` (error explícito con
arquitecturas listadas).

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.003s` / `ok nucleo/maquina 0.041s` (2026-12-10).

### Siguiente acción concreta

Ejecutar `manic2free.ipa` (slice armv7, 0 sin proveedor por prefijo) con
`cmd/ipaejecutar` como segundo IPA de la matriz (H8): arranque desde
`LC_UNIXTHREAD` 0x471C y registro de dónde se detiene. `manic2free-204`
queda como candidato de fricción mínima de símbolos si el slice armv7 de
`manic2free` no arranca. Nota de integración (corregida al integrar, crítica D2): la rama SÍ llevaba `b517071`/`a994bd6` (equivalentes ya en main como `3835ccc`/`6056dad`); se integraron solo el código de D2 (`04b1f55`, `9d77b79`) y esta sección, verificando `TestNSUserDefaultsNSStringSintetico` presente exactamente una vez.

### Salida completa: mm3freeipad.ipa
ipa=/data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa bundle=mm3freeipad ejecutable=Payload/mm3freeipad.app/mm3freeipad archivos=36 recursos=34
arquitectura 0: cpu=0xC subtype=0x9 bits=32 etiqueta=armv7 offset=0x0 tamano=0x12E7C0 [elegido]
slice-elegido=armv7
entrada=0x3FD8
segmento __PAGEZERO vmaddr=0x0 vmsize=0x1000 fileoff=0x0 filesize=0x0
segmento __TEXT vmaddr=0x1000 vmsize=0x7E000 fileoff=0x0 filesize=0x7E000
segmento __DATA vmaddr=0x7F000 vmsize=0x13000 fileoff=0x7E000 filesize=0x11000
segmento __LINKEDIT vmaddr=0x92000 vmsize=0xA0000 fileoff=0x8F000 filesize=0x9F7C0
seccion __TEXT,__text dir=0x2D38 size=0x6DC4C flags=0x80000400
seccion __TEXT,__symbol_stub4 dir=0x70984 size=0x864 flags=0x80000408
seccion __TEXT,__cstring dir=0x711E8 size=0x513F flags=0x2
seccion __TEXT,__const dir=0x76328 size=0x7EF8 flags=0x0
seccion __TEXT,__stub_helper dir=0x7E220 size=0x888 flags=0x80000400
seccion __TEXT,__gcc_except_tab dir=0x7EAA8 size=0x558 flags=0x0
seccion __DATA,__program_vars dir=0x7F000 size=0x14 flags=0x0
seccion __DATA,__mod_init_func dir=0x7F014 size=0x2C flags=0x9
seccion __DATA,__nl_symbol_ptr dir=0x7F040 size=0x3C0 flags=0x6
seccion __DATA,__la_symbol_ptr dir=0x7F400 size=0x2CC flags=0x7
seccion __DATA,__const dir=0x7F6CC size=0x1F40 flags=0x0
seccion __DATA,__cfstring dir=0x8160C size=0x330 flags=0x0
seccion __DATA,__objc_data dir=0x8193C size=0x78 flags=0x0
seccion __DATA,__objc_selrefs dir=0x819B4 size=0x150 flags=0x5
seccion __DATA,__objc_classrefs dir=0x81B04 size=0x54 flags=0x0
seccion __DATA,__objc_superrefs dir=0x81B58 size=0xC flags=0x0
seccion __DATA,__objc_const dir=0x81B64 size=0x678 flags=0x0
seccion __DATA,__objc_classlist dir=0x821DC size=0xC flags=0x0
seccion __DATA,__objc_protolist dir=0x821E8 size=0x10 flags=0x0
seccion __DATA,__objc_imageinfo dir=0x821F8 size=0x8 flags=0x0
seccion __DATA,__data dir=0x82200 size=0xDD18 flags=0x0
seccion __DATA,__common dir=0x8FF18 size=0x2D0 flags=0x1
seccion __DATA,__bss dir=0x901E8 size=0xFE4 flags=0x1
inicializador __DATA,__mod_init_func dir=0x7F014 punteros=11
inicializadores=1
dependencia /System/Library/Frameworks/CoreFoundation.framework/CoreFoundation -> Foundation
dependencia /System/Library/Frameworks/CoreGraphics.framework/CoreGraphics -> sin proveedor
dependencia /System/Library/Frameworks/CoreLocation.framework/CoreLocation -> sin proveedor
dependencia /System/Library/Frameworks/Foundation.framework/Foundation -> Foundation
dependencia /System/Library/Frameworks/OpenAL.framework/OpenAL -> sin proveedor
dependencia /System/Library/Frameworks/OpenGLES.framework/OpenGLES -> sin proveedor
dependencia /System/Library/Frameworks/QuartzCore.framework/QuartzCore -> sin proveedor
dependencia /System/Library/Frameworks/UIKit.framework/UIKit -> UIKit
dependencia /usr/lib/libSystem.B.dylib -> LibSystem
dependencia /usr/lib/libgcc_s.1.dylib -> sin proveedor
dependencia /usr/lib/libobjc.A.dylib -> Objective-C
dependencia /usr/lib/libstdc++.6.dylib -> sin proveedor
imports=845 exactas=7 por-patron=216 sin-proveedor=622 definidos=3363 simbolos=16103 objc-clases=3 objc-metodos=43
sin-proveedor: _OBJC_IVAR_$_test_ipadAppDelegate.glView
sin-proveedor: _OBJC_IVAR_$_test_ipadAppDelegate.window
sin-proveedor: _SIO2_RESOURCE_PATH
sin-proveedor: __SIO2font
sin-proveedor: __SIO2soundstream
sin-proveedor: __SIO2thread
sin-proveedor: __ZGVZN11btMatrix3x311getIdentityEvE14identityMatrix
sin-proveedor: __ZGVZN11btTransform11getIdentityEvE17identityTransform
sin-proveedor: __ZGVZNK10btSoftBody4Body15invWorldInertiaEvE3iwi
sin-proveedor: __ZGVZNK10btSoftBody4Body5xformEvE8identity
sin-proveedor: __ZGVZNK15btSoftColliders13CollideSDF_RS6DoNodeERN10btSoftBody4NodeEE9iwiStatic
sin-proveedor: __ZGVZNK24btSoftBodyCollisionShape15getLocalScalingEvE5dummy
sin-proveedor: __ZN15CProfileManager11CurrentNodeE
sin-proveedor: __ZN15CProfileManager12FrameCounterE
sin-proveedor: __ZN15CProfileManager4RootE
sin-proveedor: __ZN15CProfileManager9ResetTimeE
sin-proveedor: __ZTI10btBoxShape
sin-proveedor: __ZTI10btSoftBody
sin-proveedor: __ZTI11btConeShape
sin-proveedor: __ZTI11btRigidBody
sin-proveedor: __ZTI12btConeShapeZ
sin-proveedor: __ZTI12btConvexCast
sin-proveedor: __ZTI12btDispatcher
sin-proveedor: __ZTI13btConvexShape
sin-proveedor: __ZTI13btMotionState
sin-proveedor: __ZTI13btSphereShape
sin-proveedor: __ZTI14btConcaveShape
sin-proveedor: __ZTI14btOptimizedBvh
sin-proveedor: __ZTI14btQuantizedBvh
sin-proveedor: __ZTI14btTriangleMesh
sin-proveedor: __ZTI15btCylinderShape
sin-proveedor: __ZTI15btDynamicsWorld
sin-proveedor: __ZTI15btGjkConvexCast
sin-proveedor: __ZTI15btTriangleShape
sin-proveedor: __ZTI16btBU_Simplex1to4
sin-proveedor: __ZTI16btBoxBoxDetector
sin-proveedor: __ZTI16btCollisionShape
sin-proveedor: __ZTI16btCollisionWorld
sin-proveedor: __ZTI16btCylinderShapeZ
sin-proveedor: __ZTI16btDbvtBroadphase
sin-proveedor: __ZTI16btEmptyAlgorithm
sin-proveedor: __ZTI16btManifoldResult
sin-proveedor: __ZTI16btPointCollector
sin-proveedor: __ZTI17DebugDrawcallback
sin-proveedor: __ZTI17btCollisionObject
sin-proveedor: __ZTI17btConvexHullShape
sin-proveedor: __ZTI17btGjkPairDetector
sin-proveedor: __ZTI17btOverlapCallback
sin-proveedor: __ZTI17btTriangleShapeEx
sin-proveedor: __ZTI18btConstraintSolver
sin-proveedor: __ZTI18btDbvtTreeCollider
sin-proveedor: __ZTI18btTriangleCallback
sin-proveedor: __ZTI19BroadphaseRayTester
sin-proveedor: __ZTI19btSingleRayCallback
sin-proveedor: __ZTI19btTriangleMeshShape
sin-proveedor: __ZTI20btCollisionAlgorithm
sin-proveedor: __ZTI20btDefaultMotionState
sin-proveedor: __ZTI20btTetrahedronShapeEx
sin-proveedor: __ZTI21SupportVertexCallback
sin-proveedor: __ZTI21btBroadphaseInterface
sin-proveedor: __ZTI21btCollisionDispatcher
sin-proveedor: __ZTI21btConvexInternalShape
sin-proveedor: __ZTI21btNodeOverlapCallback
sin-proveedor: __ZTI21btSingleSweepCallback
sin-proveedor: __ZTI22GIM_STANDARD_ALLOCATOR
sin-proveedor: __ZTI22SphereTriangleDetector
sin-proveedor: __ZTI22btBvhTriangleMeshShape
sin-proveedor: __ZTI22btCompoundLeafCallback
sin-proveedor: __ZTI22btGenericPoolAllocator
sin-proveedor: __ZTI22btOverlappingPairCache
sin-proveedor: __ZTI22btSubsimplexConvexCast
sin-proveedor: __ZTI23btBroadphaseRayCallback
sin-proveedor: __ZTI23btCollisionPairCallback
sin-proveedor: __ZTI23btConvexConvexAlgorithm
sin-proveedor: __ZTI23btDiscreteDynamicsWorld
sin-proveedor: __ZTI23btPolyhedralConvexShape
sin-proveedor: __ZTI23btStridingMeshInterface
sin-proveedor: __ZTI24btCollisionConfiguration
sin-proveedor: __ZTI24btConvexTriangleCallback
sin-proveedor: __ZTI24btPerturbedContactResult
sin-proveedor: __ZTI24btSoftBodyCollisionShape
sin-proveedor: __ZTI24btSoftRigidDynamicsWorld
sin-proveedor: __ZTI25btGImpactTriangleCallback
sin-proveedor: __ZTI25btOverlappingPairCallback
sin-proveedor: __ZTI25btSimulationIslandManager
sin-proveedor: __ZTI25btTriangleRaycastCallback
sin-proveedor: __ZTI26btBoxBoxCollisionAlgorithm
sin-proveedor: __ZTI26btSoftBodyTriangleCallback
sin-proveedor: __ZTI26btTriangleIndexVertexArray
sin-proveedor: __ZTI27btContinuousConvexCollision
sin-proveedor: __ZTI27btGImpactCollisionAlgorithm
sin-proveedor: __ZTI27btSoftClusterCollisionShape
sin-proveedor: __ZTI28btCompoundCollisionAlgorithm
sin-proveedor: __ZTI28btHashedOverlappingPairCache
sin-proveedor: __ZTI28btSoftSoftCollisionAlgorithm
sin-proveedor: __ZTI28btTriangleConvexcastCallback
sin-proveedor: __ZTI29btSoftRigidCollisionAlgorithm
sin-proveedor: __ZTI30btActivatingCollisionAlgorithm
sin-proveedor: __ZTI30btCollisionAlgorithmCreateFunc
sin-proveedor: __ZTI30btConvexPenetrationDepthSolver
sin-proveedor: __ZTI30btGjkEpaPenetrationDepthSolver
sin-proveedor: __ZTI31btConvexPlaneCollisionAlgorithm
sin-proveedor: __ZTI31btDefaultCollisionConfiguration
sin-proveedor: __ZTI31btInternalTriangleIndexCallback
sin-proveedor: __ZTI32btSphereSphereCollisionAlgorithm
sin-proveedor: __ZTI33btConvexConcaveCollisionAlgorithm
sin-proveedor: __ZTI33btMinkowskiPenetrationDepthSolver
sin-proveedor: __ZTI34btClosestNotMeConvexResultCallback
sin-proveedor: __ZTI34btPolyhedralConvexAabbCachingShape
sin-proveedor: __ZTI34btSphereTriangleCollisionAlgorithm
sin-proveedor: __ZTI35btSequentialImpulseConstraintSolver
sin-proveedor: __ZTI35btSoftBodyConcaveCollisionAlgorithm
sin-proveedor: __ZTI36btDiscreteCollisionDetectorInterface
sin-proveedor: __ZTI41btSoftBodyRigidBodyCollisionConfiguration
sin-proveedor: __ZTIN10btSoftBody5JointE
sin-proveedor: __ZTIN10btSoftBody6CJointE
sin-proveedor: __ZTIN12btConvexCast10CastResultE
sin-proveedor: __ZTIN15btSoftColliders11ClusterBaseE
sin-proveedor: __ZTIN15btSoftColliders12CollideCL_RSE
sin-proveedor: __ZTIN15btSoftColliders12CollideCL_SSE
sin-proveedor: __ZTIN15btSoftColliders12CollideVF_SSE
sin-proveedor: __ZTIN15btSoftColliders13CollideSDF_RSE
sin-proveedor: __ZTIN16btCollisionWorld17RayResultCallbackE
sin-proveedor: __ZTIN16btCollisionWorld20ConvexResultCallbackE
sin-proveedor: __ZTIN16btCollisionWorld24ClosestRayResultCallbackE
sin-proveedor: __ZTIN16btCollisionWorld27ClosestConvexResultCallbackE
sin-proveedor: __ZTIN16btEmptyAlgorithm10CreateFuncE
sin-proveedor: __ZTIN18GIM_ShapeRetriever19ChildShapeRetrieverE
sin-proveedor: __ZTIN18GIM_ShapeRetriever19TetraShapeRetrieverE
sin-proveedor: __ZTIN18GIM_ShapeRetriever22TriangleShapeRetrieverE
sin-proveedor: __ZTIN23btConvexConvexAlgorithm10CreateFuncE
sin-proveedor: __ZTIN25btSimulationIslandManager14IslandCallbackE
sin-proveedor: __ZTIN26btBoxBoxCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN27btGImpactCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN28btCompoundCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN28btCompoundCollisionAlgorithm17SwappedCreateFuncE
sin-proveedor: __ZTIN28btSoftSoftCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN29btSoftRigidCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN31btConvexPlaneCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN32btSphereSphereCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN33btConvexConcaveCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN33btConvexConcaveCollisionAlgorithm17SwappedCreateFuncE
sin-proveedor: __ZTIN34btSphereTriangleCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN35btSoftBodyConcaveCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTIN35btSoftBodyConcaveCollisionAlgorithm17SwappedCreateFuncE
sin-proveedor: __ZTIN36btDiscreteCollisionDetectorInterface6ResultE
sin-proveedor: __ZTIN6btDbvt8ICollideE
sin-proveedor: __ZTIZN14btOptimizedBvh5buildEP23btStridingMeshInterfacebRK9btVector3S4_E20NodeTriangleCallback
sin-proveedor: __ZTIZN14btOptimizedBvh5buildEP23btStridingMeshInterfacebRK9btVector3S4_E29QuantizedNodeTriangleCallback
sin-proveedor: __ZTIZN16btCollisionWorld13rayTestSingleERK11btTransformS2_P17btCollisionObjectPK16btCollisionShapeS2_RNS_17RayResultCallbackEE29BridgeTriangleRaycastCallback
sin-proveedor: __ZTIZN16btCollisionWorld13rayTestSingleERK11btTransformS2_P17btCollisionObjectPK16btCollisionShapeS2_RNS_17RayResultCallbackEE29BridgeTriangleRaycastCallback_0
sin-proveedor: __ZTIZN16btCollisionWorld17objectQuerySingleEPK13btConvexShapeRK11btTransformS5_P17btCollisionObjectPK16btCollisionShapeS5_RNS_20ConvexResultCallbackEfE32BridgeTriangleConvexcastCallback
sin-proveedor: __ZTIZN16btCollisionWorld17objectQuerySingleEPK13btConvexShapeRK11btTransformS5_P17btCollisionObjectPK16btCollisionShapeS5_RNS_20ConvexResultCallbackEfE32BridgeTriangleConvexcastCallback_0
sin-proveedor: __ZTIZN22btBvhTriangleMeshShape14performRaycastEP18btTriangleCallbackRK9btVector3S4_E21MyNodeOverlapCallback
sin-proveedor: __ZTIZN22btBvhTriangleMeshShape17performConvexcastEP18btTriangleCallbackRK9btVector3S4_S4_S4_E21MyNodeOverlapCallback
sin-proveedor: __ZTIZN23btDiscreteDynamicsWorld16solveConstraintsER19btContactSolverInfoE27InplaceSolverIslandCallback
sin-proveedor: __ZTIZN23btStridingMeshInterface23calculateAabbBruteForceER9btVector3S1_E23AabbCalculationCallback
sin-proveedor: __ZTIZN28btHashedOverlappingPairCache19cleanProxyFromPairsEP17btBroadphaseProxyP12btDispatcherE17CleanPairCallback
sin-proveedor: __ZTIZN28btHashedOverlappingPairCache37removeOverlappingPairsContainingProxyEP17btBroadphaseProxyP12btDispatcherE18RemovePairCallback
sin-proveedor: __ZTIZN33btConvexConcaveCollisionAlgorithm21calculateTimeOfImpactEP17btCollisionObjectS1_RK16btDispatcherInfoP16btManifoldResultE31LocalTriangleSphereCastCallback
sin-proveedor: __ZTIZN33btMinkowskiPenetrationDepthSolver12calcPenDepthER22btVoronoiSimplexSolverPK13btConvexShapeS4_RK11btTransformS7_R9btVector3S9_S9_P12btIDebugDrawP12btStackAllocE20btIntermediateResult
sin-proveedor: __ZTIZN35btSoftBodyConcaveCollisionAlgorithm21calculateTimeOfImpactEP17btCollisionObjectS1_RK16btDispatcherInfoP16btManifoldResultE31LocalTriangleSphereCastCallback
sin-proveedor: __ZTIZNK19btTriangleMeshShape19processAllTrianglesEP18btTriangleCallbackRK9btVector3S4_E16FilteredCallback
sin-proveedor: __ZTIZNK22btBvhTriangleMeshShape19processAllTrianglesEP18btTriangleCallbackRK9btVector3S4_E21MyNodeOverlapCallback
sin-proveedor: __ZTS10btBoxShape
sin-proveedor: __ZTS10btSoftBody
sin-proveedor: __ZTS11btConeShape
sin-proveedor: __ZTS11btRigidBody
sin-proveedor: __ZTS12btConeShapeZ
sin-proveedor: __ZTS12btConvexCast
sin-proveedor: __ZTS12btDispatcher
sin-proveedor: __ZTS13btConvexShape
sin-proveedor: __ZTS13btMotionState
sin-proveedor: __ZTS13btSphereShape
sin-proveedor: __ZTS14btConcaveShape
sin-proveedor: __ZTS14btOptimizedBvh
sin-proveedor: __ZTS14btQuantizedBvh
sin-proveedor: __ZTS14btTriangleMesh
sin-proveedor: __ZTS15btCylinderShape
sin-proveedor: __ZTS15btDynamicsWorld
sin-proveedor: __ZTS15btGjkConvexCast
sin-proveedor: __ZTS15btTriangleShape
sin-proveedor: __ZTS16btBU_Simplex1to4
sin-proveedor: __ZTS16btBoxBoxDetector
sin-proveedor: __ZTS16btCollisionShape
sin-proveedor: __ZTS16btCollisionWorld
sin-proveedor: __ZTS16btCylinderShapeZ
sin-proveedor: __ZTS16btDbvtBroadphase
sin-proveedor: __ZTS16btEmptyAlgorithm
sin-proveedor: __ZTS16btManifoldResult
sin-proveedor: __ZTS16btPointCollector
sin-proveedor: __ZTS17DebugDrawcallback
sin-proveedor: __ZTS17btCollisionObject
sin-proveedor: __ZTS17btConvexHullShape
sin-proveedor: __ZTS17btGjkPairDetector
sin-proveedor: __ZTS17btOverlapCallback
sin-proveedor: __ZTS17btTriangleShapeEx
sin-proveedor: __ZTS18btConstraintSolver
sin-proveedor: __ZTS18btDbvtTreeCollider
sin-proveedor: __ZTS18btTriangleCallback
sin-proveedor: __ZTS19BroadphaseRayTester
sin-proveedor: __ZTS19btSingleRayCallback
sin-proveedor: __ZTS19btTriangleMeshShape
sin-proveedor: __ZTS20btCollisionAlgorithm
sin-proveedor: __ZTS20btDefaultMotionState
sin-proveedor: __ZTS20btTetrahedronShapeEx
sin-proveedor: __ZTS21SupportVertexCallback
sin-proveedor: __ZTS21btBroadphaseInterface
sin-proveedor: __ZTS21btCollisionDispatcher
sin-proveedor: __ZTS21btConvexInternalShape
sin-proveedor: __ZTS21btNodeOverlapCallback
sin-proveedor: __ZTS21btSingleSweepCallback
sin-proveedor: __ZTS22GIM_STANDARD_ALLOCATOR
sin-proveedor: __ZTS22SphereTriangleDetector
sin-proveedor: __ZTS22btBvhTriangleMeshShape
sin-proveedor: __ZTS22btCompoundLeafCallback
sin-proveedor: __ZTS22btGenericPoolAllocator
sin-proveedor: __ZTS22btOverlappingPairCache
sin-proveedor: __ZTS22btSubsimplexConvexCast
sin-proveedor: __ZTS23btBroadphaseRayCallback
sin-proveedor: __ZTS23btCollisionPairCallback
sin-proveedor: __ZTS23btConvexConvexAlgorithm
sin-proveedor: __ZTS23btDiscreteDynamicsWorld
sin-proveedor: __ZTS23btPolyhedralConvexShape
sin-proveedor: __ZTS23btStridingMeshInterface
sin-proveedor: __ZTS24btCollisionConfiguration
sin-proveedor: __ZTS24btConvexTriangleCallback
sin-proveedor: __ZTS24btPerturbedContactResult
sin-proveedor: __ZTS24btSoftBodyCollisionShape
sin-proveedor: __ZTS24btSoftRigidDynamicsWorld
sin-proveedor: __ZTS25btGImpactTriangleCallback
sin-proveedor: __ZTS25btOverlappingPairCallback
sin-proveedor: __ZTS25btSimulationIslandManager
sin-proveedor: __ZTS25btTriangleRaycastCallback
sin-proveedor: __ZTS26btBoxBoxCollisionAlgorithm
sin-proveedor: __ZTS26btSoftBodyTriangleCallback
sin-proveedor: __ZTS26btTriangleIndexVertexArray
sin-proveedor: __ZTS27btContinuousConvexCollision
sin-proveedor: __ZTS27btGImpactCollisionAlgorithm
sin-proveedor: __ZTS27btSoftClusterCollisionShape
sin-proveedor: __ZTS28btCompoundCollisionAlgorithm
sin-proveedor: __ZTS28btHashedOverlappingPairCache
sin-proveedor: __ZTS28btSoftSoftCollisionAlgorithm
sin-proveedor: __ZTS28btTriangleConvexcastCallback
sin-proveedor: __ZTS29btSoftRigidCollisionAlgorithm
sin-proveedor: __ZTS30btActivatingCollisionAlgorithm
sin-proveedor: __ZTS30btCollisionAlgorithmCreateFunc
sin-proveedor: __ZTS30btConvexPenetrationDepthSolver
sin-proveedor: __ZTS30btGjkEpaPenetrationDepthSolver
sin-proveedor: __ZTS31btConvexPlaneCollisionAlgorithm
sin-proveedor: __ZTS31btDefaultCollisionConfiguration
sin-proveedor: __ZTS31btInternalTriangleIndexCallback
sin-proveedor: __ZTS32btSphereSphereCollisionAlgorithm
sin-proveedor: __ZTS33btConvexConcaveCollisionAlgorithm
sin-proveedor: __ZTS33btMinkowskiPenetrationDepthSolver
sin-proveedor: __ZTS34btClosestNotMeConvexResultCallback
sin-proveedor: __ZTS34btPolyhedralConvexAabbCachingShape
sin-proveedor: __ZTS34btSphereTriangleCollisionAlgorithm
sin-proveedor: __ZTS35btSequentialImpulseConstraintSolver
sin-proveedor: __ZTS35btSoftBodyConcaveCollisionAlgorithm
sin-proveedor: __ZTS36btDiscreteCollisionDetectorInterface
sin-proveedor: __ZTS41btSoftBodyRigidBodyCollisionConfiguration
sin-proveedor: __ZTSN10btSoftBody5JointE
sin-proveedor: __ZTSN10btSoftBody6CJointE
sin-proveedor: __ZTSN12btConvexCast10CastResultE
sin-proveedor: __ZTSN15btSoftColliders11ClusterBaseE
sin-proveedor: __ZTSN15btSoftColliders12CollideCL_RSE
sin-proveedor: __ZTSN15btSoftColliders12CollideCL_SSE
sin-proveedor: __ZTSN15btSoftColliders12CollideVF_SSE
sin-proveedor: __ZTSN15btSoftColliders13CollideSDF_RSE
sin-proveedor: __ZTSN16btCollisionWorld17RayResultCallbackE
sin-proveedor: __ZTSN16btCollisionWorld20ConvexResultCallbackE
sin-proveedor: __ZTSN16btCollisionWorld24ClosestRayResultCallbackE
sin-proveedor: __ZTSN16btCollisionWorld27ClosestConvexResultCallbackE
sin-proveedor: __ZTSN16btEmptyAlgorithm10CreateFuncE
sin-proveedor: __ZTSN18GIM_ShapeRetriever19ChildShapeRetrieverE
sin-proveedor: __ZTSN18GIM_ShapeRetriever19TetraShapeRetrieverE
sin-proveedor: __ZTSN18GIM_ShapeRetriever22TriangleShapeRetrieverE
sin-proveedor: __ZTSN23btConvexConvexAlgorithm10CreateFuncE
sin-proveedor: __ZTSN25btSimulationIslandManager14IslandCallbackE
sin-proveedor: __ZTSN26btBoxBoxCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN27btGImpactCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN28btCompoundCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN28btCompoundCollisionAlgorithm17SwappedCreateFuncE
sin-proveedor: __ZTSN28btSoftSoftCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN29btSoftRigidCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN31btConvexPlaneCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN32btSphereSphereCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN33btConvexConcaveCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN33btConvexConcaveCollisionAlgorithm17SwappedCreateFuncE
sin-proveedor: __ZTSN34btSphereTriangleCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN35btSoftBodyConcaveCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTSN35btSoftBodyConcaveCollisionAlgorithm17SwappedCreateFuncE
sin-proveedor: __ZTSN36btDiscreteCollisionDetectorInterface6ResultE
sin-proveedor: __ZTSN6btDbvt8ICollideE
sin-proveedor: __ZTSZN14btOptimizedBvh5buildEP23btStridingMeshInterfacebRK9btVector3S4_E20NodeTriangleCallback
sin-proveedor: __ZTSZN14btOptimizedBvh5buildEP23btStridingMeshInterfacebRK9btVector3S4_E29QuantizedNodeTriangleCallback
sin-proveedor: __ZTSZN16btCollisionWorld13rayTestSingleERK11btTransformS2_P17btCollisionObjectPK16btCollisionShapeS2_RNS_17RayResultCallbackEE29BridgeTriangleRaycastCallback
sin-proveedor: __ZTSZN16btCollisionWorld13rayTestSingleERK11btTransformS2_P17btCollisionObjectPK16btCollisionShapeS2_RNS_17RayResultCallbackEE29BridgeTriangleRaycastCallback_0
sin-proveedor: __ZTSZN16btCollisionWorld17objectQuerySingleEPK13btConvexShapeRK11btTransformS5_P17btCollisionObjectPK16btCollisionShapeS5_RNS_20ConvexResultCallbackEfE32BridgeTriangleConvexcastCallback
sin-proveedor: __ZTSZN16btCollisionWorld17objectQuerySingleEPK13btConvexShapeRK11btTransformS5_P17btCollisionObjectPK16btCollisionShapeS5_RNS_20ConvexResultCallbackEfE32BridgeTriangleConvexcastCallback_0
sin-proveedor: __ZTSZN22btBvhTriangleMeshShape14performRaycastEP18btTriangleCallbackRK9btVector3S4_E21MyNodeOverlapCallback
sin-proveedor: __ZTSZN22btBvhTriangleMeshShape17performConvexcastEP18btTriangleCallbackRK9btVector3S4_S4_S4_E21MyNodeOverlapCallback
sin-proveedor: __ZTSZN23btDiscreteDynamicsWorld16solveConstraintsER19btContactSolverInfoE27InplaceSolverIslandCallback
sin-proveedor: __ZTSZN23btStridingMeshInterface23calculateAabbBruteForceER9btVector3S1_E23AabbCalculationCallback
sin-proveedor: __ZTSZN28btHashedOverlappingPairCache19cleanProxyFromPairsEP17btBroadphaseProxyP12btDispatcherE17CleanPairCallback
sin-proveedor: __ZTSZN28btHashedOverlappingPairCache37removeOverlappingPairsContainingProxyEP17btBroadphaseProxyP12btDispatcherE18RemovePairCallback
sin-proveedor: __ZTSZN33btConvexConcaveCollisionAlgorithm21calculateTimeOfImpactEP17btCollisionObjectS1_RK16btDispatcherInfoP16btManifoldResultE31LocalTriangleSphereCastCallback
sin-proveedor: __ZTSZN33btMinkowskiPenetrationDepthSolver12calcPenDepthER22btVoronoiSimplexSolverPK13btConvexShapeS4_RK11btTransformS7_R9btVector3S9_S9_P12btIDebugDrawP12btStackAllocE20btIntermediateResult
sin-proveedor: __ZTSZN35btSoftBodyConcaveCollisionAlgorithm21calculateTimeOfImpactEP17btCollisionObjectS1_RK16btDispatcherInfoP16btManifoldResultE31LocalTriangleSphereCastCallback
sin-proveedor: __ZTSZNK19btTriangleMeshShape19processAllTrianglesEP18btTriangleCallbackRK9btVector3S4_E16FilteredCallback
sin-proveedor: __ZTSZNK22btBvhTriangleMeshShape19processAllTrianglesEP18btTriangleCallbackRK9btVector3S4_E21MyNodeOverlapCallback
sin-proveedor: __ZTV10btBoxShape
sin-proveedor: __ZTV10btSoftBody
sin-proveedor: __ZTV11btConeShape
sin-proveedor: __ZTV11btRigidBody
sin-proveedor: __ZTV12btConeShapeZ
sin-proveedor: __ZTV12btConvexCast
sin-proveedor: __ZTV12btDispatcher
sin-proveedor: __ZTV13btConvexShape
sin-proveedor: __ZTV13btSphereShape
sin-proveedor: __ZTV14btConcaveShape
sin-proveedor: __ZTV14btOptimizedBvh
sin-proveedor: __ZTV14btQuantizedBvh
sin-proveedor: __ZTV14btTriangleMesh
sin-proveedor: __ZTV15btCylinderShape
sin-proveedor: __ZTV15btDynamicsWorld
sin-proveedor: __ZTV15btGjkConvexCast
sin-proveedor: __ZTV15btTriangleShape
sin-proveedor: __ZTV16btBU_Simplex1to4
sin-proveedor: __ZTV16btBoxBoxDetector
sin-proveedor: __ZTV16btCollisionWorld
sin-proveedor: __ZTV16btCylinderShapeZ
sin-proveedor: __ZTV16btDbvtBroadphase
sin-proveedor: __ZTV16btEmptyAlgorithm
sin-proveedor: __ZTV16btManifoldResult
sin-proveedor: __ZTV16btPointCollector
sin-proveedor: __ZTV17DebugDrawcallback
sin-proveedor: __ZTV17btCollisionObject
sin-proveedor: __ZTV17btConvexHullShape
sin-proveedor: __ZTV17btGjkPairDetector
sin-proveedor: __ZTV17btTriangleShapeEx
sin-proveedor: __ZTV18btDbvtTreeCollider
sin-proveedor: __ZTV18btTriangleCallback
sin-proveedor: __ZTV19BroadphaseRayTester
sin-proveedor: __ZTV19btSingleRayCallback
sin-proveedor: __ZTV19btTriangleMeshShape
sin-proveedor: __ZTV20btCollisionAlgorithm
sin-proveedor: __ZTV20btDefaultMotionState
sin-proveedor: __ZTV20btTetrahedronShapeEx
sin-proveedor: __ZTV21SupportVertexCallback
sin-proveedor: __ZTV21btBroadphaseInterface
sin-proveedor: __ZTV21btCollisionDispatcher
sin-proveedor: __ZTV21btConvexInternalShape
sin-proveedor: __ZTV21btSingleSweepCallback
sin-proveedor: __ZTV22GIM_STANDARD_ALLOCATOR
sin-proveedor: __ZTV22SphereTriangleDetector
sin-proveedor: __ZTV22btBvhTriangleMeshShape
sin-proveedor: __ZTV22btCompoundLeafCallback
sin-proveedor: __ZTV22btGenericPoolAllocator
sin-proveedor: __ZTV22btOverlappingPairCache
sin-proveedor: __ZTV22btSubsimplexConvexCast
sin-proveedor: __ZTV23btCollisionPairCallback
sin-proveedor: __ZTV23btConvexConvexAlgorithm
sin-proveedor: __ZTV23btDiscreteDynamicsWorld
sin-proveedor: __ZTV23btPolyhedralConvexShape
sin-proveedor: __ZTV23btStridingMeshInterface
sin-proveedor: __ZTV24btCollisionConfiguration
sin-proveedor: __ZTV24btConvexTriangleCallback
sin-proveedor: __ZTV24btPerturbedContactResult
sin-proveedor: __ZTV24btSoftBodyCollisionShape
sin-proveedor: __ZTV24btSoftRigidDynamicsWorld
sin-proveedor: __ZTV25btGImpactTriangleCallback
sin-proveedor: __ZTV25btSimulationIslandManager
sin-proveedor: __ZTV25btTriangleRaycastCallback
sin-proveedor: __ZTV26btBoxBoxCollisionAlgorithm
sin-proveedor: __ZTV26btSoftBodyTriangleCallback
sin-proveedor: __ZTV26btTriangleIndexVertexArray
sin-proveedor: __ZTV27btContinuousConvexCollision
sin-proveedor: __ZTV27btGImpactCollisionAlgorithm
sin-proveedor: __ZTV27btSoftClusterCollisionShape
sin-proveedor: __ZTV28btCompoundCollisionAlgorithm
sin-proveedor: __ZTV28btHashedOverlappingPairCache
sin-proveedor: __ZTV28btSoftSoftCollisionAlgorithm
sin-proveedor: __ZTV28btTriangleConvexcastCallback
sin-proveedor: __ZTV29btSoftRigidCollisionAlgorithm
sin-proveedor: __ZTV30btActivatingCollisionAlgorithm
sin-proveedor: __ZTV30btCollisionAlgorithmCreateFunc
sin-proveedor: __ZTV30btConvexPenetrationDepthSolver
sin-proveedor: __ZTV30btGjkEpaPenetrationDepthSolver
sin-proveedor: __ZTV31btConvexPlaneCollisionAlgorithm
sin-proveedor: __ZTV31btDefaultCollisionConfiguration
sin-proveedor: __ZTV31btInternalTriangleIndexCallback
sin-proveedor: __ZTV32btSphereSphereCollisionAlgorithm
sin-proveedor: __ZTV33btConvexConcaveCollisionAlgorithm
sin-proveedor: __ZTV33btMinkowskiPenetrationDepthSolver
sin-proveedor: __ZTV34btClosestNotMeConvexResultCallback
sin-proveedor: __ZTV34btPolyhedralConvexAabbCachingShape
sin-proveedor: __ZTV34btSphereTriangleCollisionAlgorithm
sin-proveedor: __ZTV35btSequentialImpulseConstraintSolver
sin-proveedor: __ZTV35btSoftBodyConcaveCollisionAlgorithm
sin-proveedor: __ZTV41btSoftBodyRigidBodyCollisionConfiguration
sin-proveedor: __ZTVN10btSoftBody5JointE
sin-proveedor: __ZTVN10btSoftBody6CJointE
sin-proveedor: __ZTVN12btConvexCast10CastResultE
sin-proveedor: __ZTVN15btSoftColliders11ClusterBaseE
sin-proveedor: __ZTVN15btSoftColliders12CollideCL_RSE
sin-proveedor: __ZTVN15btSoftColliders12CollideCL_SSE
sin-proveedor: __ZTVN15btSoftColliders12CollideVF_SSE
sin-proveedor: __ZTVN15btSoftColliders13CollideSDF_RSE
sin-proveedor: __ZTVN16btCollisionWorld17RayResultCallbackE
sin-proveedor: __ZTVN16btCollisionWorld20ConvexResultCallbackE
sin-proveedor: __ZTVN16btCollisionWorld24ClosestRayResultCallbackE
sin-proveedor: __ZTVN16btCollisionWorld27ClosestConvexResultCallbackE
sin-proveedor: __ZTVN16btEmptyAlgorithm10CreateFuncE
sin-proveedor: __ZTVN18GIM_ShapeRetriever19ChildShapeRetrieverE
sin-proveedor: __ZTVN18GIM_ShapeRetriever19TetraShapeRetrieverE
sin-proveedor: __ZTVN18GIM_ShapeRetriever22TriangleShapeRetrieverE
sin-proveedor: __ZTVN23btConvexConvexAlgorithm10CreateFuncE
sin-proveedor: __ZTVN26btBoxBoxCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN27btGImpactCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN28btCompoundCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN28btCompoundCollisionAlgorithm17SwappedCreateFuncE
sin-proveedor: __ZTVN28btSoftSoftCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN29btSoftRigidCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN31btConvexPlaneCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN32btSphereSphereCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN33btConvexConcaveCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN33btConvexConcaveCollisionAlgorithm17SwappedCreateFuncE
sin-proveedor: __ZTVN34btSphereTriangleCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN35btSoftBodyConcaveCollisionAlgorithm10CreateFuncE
sin-proveedor: __ZTVN35btSoftBodyConcaveCollisionAlgorithm17SwappedCreateFuncE
sin-proveedor: __ZTVZN14btOptimizedBvh5buildEP23btStridingMeshInterfacebRK9btVector3S4_E20NodeTriangleCallback
sin-proveedor: __ZTVZN14btOptimizedBvh5buildEP23btStridingMeshInterfacebRK9btVector3S4_E29QuantizedNodeTriangleCallback
sin-proveedor: __ZTVZN16btCollisionWorld13rayTestSingleERK11btTransformS2_P17btCollisionObjectPK16btCollisionShapeS2_RNS_17RayResultCallbackEE29BridgeTriangleRaycastCallback
sin-proveedor: __ZTVZN16btCollisionWorld13rayTestSingleERK11btTransformS2_P17btCollisionObjectPK16btCollisionShapeS2_RNS_17RayResultCallbackEE29BridgeTriangleRaycastCallback_0
sin-proveedor: __ZTVZN16btCollisionWorld17objectQuerySingleEPK13btConvexShapeRK11btTransformS5_P17btCollisionObjectPK16btCollisionShapeS5_RNS_20ConvexResultCallbackEfE32BridgeTriangleConvexcastCallback
sin-proveedor: __ZTVZN16btCollisionWorld17objectQuerySingleEPK13btConvexShapeRK11btTransformS5_P17btCollisionObjectPK16btCollisionShapeS5_RNS_20ConvexResultCallbackEfE32BridgeTriangleConvexcastCallback_0
sin-proveedor: __ZTVZN22btBvhTriangleMeshShape14performRaycastEP18btTriangleCallbackRK9btVector3S4_E21MyNodeOverlapCallback
sin-proveedor: __ZTVZN22btBvhTriangleMeshShape17performConvexcastEP18btTriangleCallbackRK9btVector3S4_S4_S4_E21MyNodeOverlapCallback
sin-proveedor: __ZTVZN23btDiscreteDynamicsWorld16solveConstraintsER19btContactSolverInfoE27InplaceSolverIslandCallback
sin-proveedor: __ZTVZN23btStridingMeshInterface23calculateAabbBruteForceER9btVector3S1_E23AabbCalculationCallback
sin-proveedor: __ZTVZN28btHashedOverlappingPairCache19cleanProxyFromPairsEP17btBroadphaseProxyP12btDispatcherE17CleanPairCallback
sin-proveedor: __ZTVZN28btHashedOverlappingPairCache37removeOverlappingPairsContainingProxyEP17btBroadphaseProxyP12btDispatcherE18RemovePairCallback
sin-proveedor: __ZTVZN33btConvexConcaveCollisionAlgorithm21calculateTimeOfImpactEP17btCollisionObjectS1_RK16btDispatcherInfoP16btManifoldResultE31LocalTriangleSphereCastCallback
sin-proveedor: __ZTVZN33btMinkowskiPenetrationDepthSolver12calcPenDepthER22btVoronoiSimplexSolverPK13btConvexShapeS4_RK11btTransformS7_R9btVector3S9_S9_P12btIDebugDrawP12btStackAllocE20btIntermediateResult
sin-proveedor: __ZTVZN35btSoftBodyConcaveCollisionAlgorithm21calculateTimeOfImpactEP17btCollisionObjectS1_RK16btDispatcherInfoP16btManifoldResultE31LocalTriangleSphereCastCallback
sin-proveedor: __ZTVZNK19btTriangleMeshShape19processAllTrianglesEP18btTriangleCallbackRK9btVector3S4_E16FilteredCallback
sin-proveedor: __ZTVZNK22btBvhTriangleMeshShape19processAllTrianglesEP18btTriangleCallbackRK9btVector3S4_E21MyNodeOverlapCallback
sin-proveedor: __ZZN11btMatrix3x311getIdentityEvE14identityMatrix
sin-proveedor: __ZZN11btTransform11getIdentityEvE17identityTransform
sin-proveedor: __ZZN12gjkepa2_impl3EPA6expandEjPNS_3GJK3sSVEPNS0_5sFaceEjRNS0_8sHorizonEE4i1m3
sin-proveedor: __ZZN12gjkepa2_impl3EPA6expandEjPNS_3GJK3sSVEPNS0_5sFaceEjRNS0_8sHorizonEE4i2m3
sin-proveedor: __ZZN12gjkepa2_impl3GJK13projectoriginERK9btVector3S3_S3_PfRjE4imd3
sin-proveedor: __ZZN12gjkepa2_impl3GJK13projectoriginERK9btVector3S3_S3_S3_PfRjE4imd3
sin-proveedor: __ZZN15btSoftColliders12CollideCL_SS7ProcessEPK10btDbvtNodeS3_E5count
sin-proveedor: __ZZNK10btSoftBody4Body15invWorldInertiaEvE3iwi
sin-proveedor: __ZZNK10btSoftBody4Body5xformEvE8identity
sin-proveedor: __ZZNK15btSoftColliders13CollideSDF_RS6DoNodeERN10btSoftBody4NodeEE9iwiStatic
sin-proveedor: __ZZNK24btSoftBodyCollisionShape15getLocalScalingEvE5dummy
sin-proveedor: __floor_P
sin-proveedor: __mapping_P
sin-proveedor: __residue_P
sin-proveedor: __song
sin-proveedor: __soundBuffer
sin-proveedor: _aTextView
sin-proveedor: _after_sparkle
sin-proveedor: _after_splash
sin-proveedor: _ball_transported
sin-proveedor: _ballx
sin-proveedor: _bally
sin-proveedor: _best
sin-proveedor: _calibmode
sin-proveedor: _cam_target
sin-proveedor: _center_label
sin-proveedor: _center_label2
sin-proveedor: _currentlevel
sin-proveedor: _difficulty
sin-proveedor: _difficulty_at_menu_open
sin-proveedor: _disableCcd
sin-proveedor: _final_time
sin-proveedor: _frame_rate_multiplier
sin-proveedor: _gAddedPairs
sin-proveedor: _gContactAddedCallback
sin-proveedor: _gContactBreakingThreshold
sin-proveedor: _gContactDestroyedCallback
sin-proveedor: _gContactProcessedCallback
sin-proveedor: _gContactThresholdFactor
sin-proveedor: _gDeactivationTime
sin-proveedor: _gDisableDeactivation
sin-proveedor: _gFindPairs
sin-proveedor: _gNumAlignedAllocs
sin-proveedor: _gNumAlignedFree
sin-proveedor: _gNumClampedCcdMotions
sin-proveedor: _gNumDeepPenetrationChecks
sin-proveedor: _gNumGjkChecks
sin-proveedor: _gNumManifold
sin-proveedor: _gNumSplitImpulseRecoveries
sin-proveedor: _gOverlappingPairs
sin-proveedor: _gRemovePairs
sin-proveedor: _g_gimpact_cf
sin-proveedor: _g_main_allocator
sin-proveedor: _get_last_timer
sin-proveedor: _i
sin-proveedor: _in_calibrate
sin-proveedor: _in_reverse
sin-proveedor: _jpeg_natural_order
sin-proveedor: _jpeg_std_message_table
sin-proveedor: _last_good_index_to_use
sin-proveedor: _last_good_x
sin-proveedor: _last_good_x_avel
sin-proveedor: _last_good_x_avel_tmp
sin-proveedor: _last_good_x_tmp
sin-proveedor: _last_good_x_vel
sin-proveedor: _last_good_x_vel_tmp
sin-proveedor: _last_good_y
sin-proveedor: _last_good_y_avel
sin-proveedor: _last_good_y_avel_tmp
sin-proveedor: _last_good_y_tmp
sin-proveedor: _last_good_y_vel
sin-proveedor: _last_good_y_vel_tmp
sin-proveedor: _last_good_z
sin-proveedor: _last_good_z_avel
sin-proveedor: _last_good_z_avel_tmp
sin-proveedor: _last_good_z_tmp
sin-proveedor: _last_good_z_vel
sin-proveedor: _last_good_z_vel_tmp
sin-proveedor: _lastcam_x
sin-proveedor: _lastcam_y
sin-proveedor: _lastcam_z
sin-proveedor: _level_loaded
sin-proveedor: _level_time
sin-proveedor: _luaO_nilobject_
sin-proveedor: _luaP_opmodes
sin-proveedor: _luaT_typenames
sin-proveedor: _luaX_tokens
sin-proveedor: _mapping0_exportbundle
sin-proveedor: _maxIterations
sin-proveedor: _menu_IMAGE
sin-proveedor: _menu_MATERIAL
sin-proveedor: _menu_STREAM
sin-proveedor: _menu_WIDGET
sin-proveedor: _menu_button1
sin-proveedor: _menu_button2
sin-proveedor: _menu_button3
sin-proveedor: _menu_button4
sin-proveedor: _menu_button5
sin-proveedor: _menu_button6
sin-proveedor: _menu_button7
sin-proveedor: _menu_setup_done
sin-proveedor: _music_off
sin-proveedor: _my_solve_time
sin-proveedor: _nextlevel
sin-proveedor: _orientation
sin-proveedor: _par
sin-proveedor: _paused
sin-proveedor: _png_IDAT
sin-proveedor: _png_IEND
sin-proveedor: _png_IHDR
sin-proveedor: _png_PLTE
sin-proveedor: _png_bKGD
sin-proveedor: _png_cHRM
sin-proveedor: _png_gAMA
sin-proveedor: _png_hIST
sin-proveedor: _png_iCCP
sin-proveedor: _png_libpng_ver
sin-proveedor: _png_oFFs
sin-proveedor: _png_pCAL
sin-proveedor: _png_pHYs
sin-proveedor: _png_pass_dsp_mask
sin-proveedor: _png_pass_inc
sin-proveedor: _png_pass_mask
sin-proveedor: _png_pass_start
sin-proveedor: _png_pass_yinc
sin-proveedor: _png_pass_ystart
sin-proveedor: _png_sBIT
sin-proveedor: _png_sCAL
sin-proveedor: _png_sPLT
sin-proveedor: _png_sRGB
sin-proveedor: _png_tEXt
sin-proveedor: _png_tIME
sin-proveedor: _png_tRNS
sin-proveedor: _png_zTXt
sin-proveedor: _pos
sin-proveedor: _progress
sin-proveedor: _refresh_thread
sin-proveedor: _residue0_exportbundle
sin-proveedor: _residue1_exportbundle
sin-proveedor: _residue2_exportbundle
sin-proveedor: _show_alert
sin-proveedor: _sio2
sin-proveedor: _sparkle_is_on
sin-proveedor: _speed
sin-proveedor: _splash_IMAGE
sin-proveedor: _splash_MATERIAL
sin-proveedor: _splash_STREAM
sin-proveedor: _splash_WIDGET
sin-proveedor: _splash_time
sin-proveedor: _start_sparkle
sin-proveedor: _target_fps
sin-proveedor: _the_ball
sin-proveedor: _throttle
sin-proveedor: _thumb_pad_turn_accel
sin-proveedor: _thumb_pad_vel_accel
sin-proveedor: _thumb_pad_x
sin-proveedor: _thumb_pad_y
sin-proveedor: _time_at_ball_to_start
sin-proveedor: _time_at_level_load
sin-proveedor: _tmp_argc
sin-proveedor: _tmp_argv
sin-proveedor: _touch_IMAGE
sin-proveedor: _touch_MATERIAL
sin-proveedor: _touch_STREAM
sin-proveedor: _touch_WIDGET
sin-proveedor: _touchdot_IMAGE
sin-proveedor: _touchdot_MATERIAL
sin-proveedor: _touchdot_STREAM
sin-proveedor: _touchdot_WIDGET
sin-proveedor: _unlockall_levels
sin-proveedor: _use_thumb_pad
sin-proveedor: _vel_offset
sin-proveedor: dyld_stub_binder

### Salida completa: manic2free.ipa
ipa=/data/home/Develop/Emular/IOS/web/ipa-ref/manic2free.ipa bundle=marble3free ejecutable=Payload/marble3free.app/marble3free archivos=35 recursos=32
arquitectura 0: cpu=0xC subtype=0x6 bits=32 etiqueta=armv6 offset=0x1000 tamano=0x142EC0
arquitectura 1: cpu=0xC subtype=0x9 bits=32 etiqueta=armv7 offset=0x144000 tamano=0x143ED0 [elegido]
slice-elegido=armv7
entrada=0x471C
segmento __PAGEZERO vmaddr=0x0 vmsize=0x1000 fileoff=0x0 filesize=0x0
segmento __TEXT vmaddr=0x1000 vmsize=0xAC000 fileoff=0x0 filesize=0xAC000
segmento __DATA vmaddr=0xAD000 vmsize=0x12000 fileoff=0xAC000 filesize=0x11000
segmento __LINKEDIT vmaddr=0xBF000 vmsize=0x87000 fileoff=0xBD000 filesize=0x86ED0
seccion __TEXT,__text dir=0x2DD0 size=0x9C438 flags=0x80000400
seccion __TEXT,__symbol_stub4 dir=0x9F208 size=0x870 flags=0x80000408
seccion __TEXT,__objc_methname dir=0x9FA78 size=0x934 flags=0x2
seccion __TEXT,__cstring dir=0xA03AC size=0x46AB flags=0x2
seccion __TEXT,__objc_methtype dir=0xA4A57 size=0x102 flags=0x2
seccion __TEXT,__objc_classname dir=0xA4B59 size=0x54 flags=0x2
seccion __TEXT,__const dir=0xA4BB0 size=0x7EF8 flags=0x0
seccion __TEXT,__gcc_except_tab dir=0xACAA8 size=0x558 flags=0x0
seccion __DATA,__dyld dir=0xAD000 size=0x1C flags=0x0
seccion __DATA,__mod_init_func dir=0xAD01C size=0x30 flags=0x9
seccion __DATA,__nl_symbol_ptr dir=0xAD04C size=0x19C flags=0x6
seccion __DATA,__la_symbol_ptr dir=0xAD1E8 size=0x2D0 flags=0x7
seccion __DATA,__const dir=0xAD4B8 size=0x1EFC flags=0x0
seccion __DATA,__cfstring dir=0xAF3B4 size=0x360 flags=0x0
seccion __DATA,__objc_classlist dir=0xAF714 size=0x8 flags=0x0
seccion __DATA,__objc_protolist dir=0xAF71C size=0xC flags=0x0
seccion __DATA,__objc_imageinfo dir=0xAF728 size=0x8 flags=0x0
seccion __DATA,__objc_const dir=0xAF730 size=0x590 flags=0x0
seccion __DATA,__objc_selrefs dir=0xAFCC0 size=0x158 flags=0x5
seccion __DATA,__objc_classrefs dir=0xAFE18 size=0x44 flags=0x0
seccion __DATA,__objc_superrefs dir=0xAFE5C size=0x8 flags=0x0
seccion __DATA,__objc_data dir=0xAFE64 size=0x50 flags=0x0
seccion __DATA,__data dir=0xAFEB4 size=0xDD20 flags=0x0
seccion __DATA,__common dir=0xBDBD4 size=0x2D4 flags=0x1
seccion __DATA,__bss dir=0xBDEA8 size=0xFE4 flags=0x1
inicializador __DATA,__mod_init_func dir=0xAD01C punteros=12
inicializadores=1
dependencia /System/Library/Frameworks/CoreFoundation.framework/CoreFoundation -> Foundation
dependencia /System/Library/Frameworks/CoreGraphics.framework/CoreGraphics -> sin proveedor
dependencia /System/Library/Frameworks/Foundation.framework/Foundation -> Foundation
dependencia /System/Library/Frameworks/OpenAL.framework/OpenAL -> sin proveedor
dependencia /System/Library/Frameworks/OpenGLES.framework/OpenGLES -> sin proveedor
dependencia /System/Library/Frameworks/QuartzCore.framework/QuartzCore -> sin proveedor
dependencia /System/Library/Frameworks/UIKit.framework/UIKit -> UIKit
dependencia /usr/lib/libSystem.B.dylib -> LibSystem
dependencia /usr/lib/libgcc_s.1.dylib -> sin proveedor
dependencia /usr/lib/libobjc.A.dylib -> Objective-C
dependencia /usr/lib/libstdc++.6.dylib -> sin proveedor
imports=214 exactas=7 por-patron=207 sin-proveedor=0 definidos=3355 simbolos=16084 objc-clases=2 objc-metodos=46

### Salida completa: manic2free-204.ipa
ipa=/data/home/Develop/Emular/IOS/web/ipa-ref/manic2free-204.ipa bundle=marble3free ejecutable=Payload/marble3free.app/marble3free archivos=32 recursos=31
arquitectura 0: cpu=0xC subtype=0x6 bits=32 etiqueta=armv6 offset=0x0 tamano=0xD8B80 [elegido]
slice-elegido=armv6
entrada=0x21D4
segmento __PAGEZERO vmaddr=0x0 vmsize=0x1000 fileoff=0x0 filesize=0x0
segmento __TEXT vmaddr=0x1000 vmsize=0xC0000 fileoff=0x0 filesize=0xC0000
segmento __DATA vmaddr=0xC1000 vmsize=0x12000 fileoff=0xC0000 filesize=0x12000
segmento __LINKEDIT vmaddr=0xD3000 vmsize=0x7000 fileoff=0xD2000 filesize=0x6B80
seccion __TEXT,__text dir=0x21D4 size=0xB2380 flags=0x80000400
seccion __TEXT,__stub_helper dir=0xB4554 size=0x8DC flags=0x80000400
seccion __TEXT,__objc_methname dir=0xB4E30 size=0xACC flags=0x2
seccion __TEXT,__cstring dir=0xB58FC size=0x3D0B flags=0x2
seccion __TEXT,__objc_classname dir=0xB9607 size=0x54 flags=0x2
seccion __TEXT,__objc_methtype dir=0xB965B size=0x102 flags=0x2
seccion __TEXT,__const dir=0xB9760 size=0x64B8 flags=0x0
seccion __TEXT,__gcc_except_tab dir=0xBFC18 size=0x10FC flags=0x0
seccion __TEXT,__symbolstub1 dir=0xC0D14 size=0x2E8 flags=0x80000408
seccion __DATA,__lazy_symbol dir=0xC1000 size=0x2E8 flags=0x7
seccion __DATA,__program_vars dir=0xC12F0 size=0x14 flags=0x0
seccion __DATA,__nl_symbol_ptr dir=0xC1304 size=0x170 flags=0x6
seccion __DATA,__mod_init_func dir=0xC1474 size=0x1C flags=0x9
seccion __DATA,__objc_classlist dir=0xC1490 size=0x8 flags=0x10000000
seccion __DATA,__objc_protolist dir=0xC1498 size=0xC flags=0x0
seccion __DATA,__objc_imageinfo dir=0xC14A4 size=0x8 flags=0x0
seccion __DATA,__objc_const dir=0xC14B0 size=0x5C8 flags=0x0
seccion __DATA,__objc_selrefs dir=0xC1A78 size=0x190 flags=0x10000005
seccion __DATA,__objc_classrefs dir=0xC1C08 size=0x54 flags=0x10000000
seccion __DATA,__objc_superrefs dir=0xC1C5C size=0x8 flags=0x10000000
seccion __DATA,__objc_data dir=0xC1C64 size=0x50 flags=0x0
seccion __DATA,__cfstring dir=0xC1CB4 size=0x490 flags=0x0
seccion __DATA,__objc_ivar dir=0xC2144 size=0x28 flags=0x0
seccion __DATA,__data dir=0xC2170 size=0xEC08 flags=0x0
seccion __DATA,__const dir=0xD0D80 size=0x1750 flags=0x0
seccion __DATA,__common dir=0xD24D0 size=0x3A4 flags=0x1
seccion __DATA,__bss dir=0xD2880 size=0x718 flags=0x1
inicializador __DATA,__mod_init_func dir=0xC1474 punteros=7
inicializadores=1
dependencia /System/Library/Frameworks/CoreFoundation.framework/CoreFoundation -> Foundation
dependencia /System/Library/Frameworks/CoreGraphics.framework/CoreGraphics -> sin proveedor
dependencia /System/Library/Frameworks/Foundation.framework/Foundation -> Foundation
dependencia /System/Library/Frameworks/OpenAL.framework/OpenAL -> sin proveedor
dependencia /System/Library/Frameworks/OpenGLES.framework/OpenGLES -> sin proveedor
dependencia /System/Library/Frameworks/QuartzCore.framework/QuartzCore -> sin proveedor
dependencia /System/Library/Frameworks/UIKit.framework/UIKit -> UIKit
dependencia /usr/lib/libSystem.B.dylib -> LibSystem
dependencia /usr/lib/libgcc_s.1.dylib -> sin proveedor
dependencia /usr/lib/libobjc.A.dylib -> Objective-C
dependencia /usr/lib/libstdc++.6.dylib -> sin proveedor
imports=225 exactas=7 por-patron=212 sin-proveedor=6 definidos=4 simbolos=231 objc-clases=2 objc-metodos=52
sin-proveedor: __ZSt9terminatev
sin-proveedor: ___snprintf_chk
sin-proveedor: ___strcat_chk
sin-proveedor: ___strncat_chk
sin-proveedor: _fabsf
sin-proveedor: dyld_stub_binder

## Entrega D3-EJECUTAR-MANIC2 (2026-12-10) — manic2free ejecuta y renderiza

Clasificación: **Cargable ✓ · Inicializa ✓ · Renderiza ✓ · Interactiva parcial**
(sin demostrar movimiento de bola con entrada real en esta entrega).
Sin defecto HLE nuevo que corregir; sin tocar código en esta tarea.
CDP no usado (arnés nativo solamente, según el encargo).

### Comandos literales (workdir = este worktree; IPA solo lectura)

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build -o /data/home/Develop/.tmp/d3manic/ipaejecutar ./cmd/ipaejecutar
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M /data/home/Develop/.tmp/d3manic/ipaejecutar /data/home/Develop/Emular/IOS/web/ipa-ref/manic2free.ipa 20000000
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_DUMP_PNG=/data/home/Develop/.tmp/d3manic/manic-canon.png tcr -c 3 -m 2G -H 1536M -s 1G -r 512M /data/home/Develop/.tmp/d3manic/ipaejecutar /data/home/Develop/Emular/IOS/web/ipa-ref/manic2free.ipa 20000000
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_TOUCH=300,100 tcr -c 3 -m 2G -H 1536M -s 1G -r 512M /data/home/Develop/.tmp/d3manic/ipaejecutar /data/home/Develop/Emular/IOS/web/ipa-ref/manic2free.ipa 20000000
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 tcr -c 3 -m 2G -H 1536M -s 1G -r 512M /data/home/Develop/.tmp/d3manic/ipaejecutar /data/home/Develop/Emular/IOS/web/ipa-ref/manic2free-204.ipa 20000000
```

### Salidas literales esenciales

- Cabecera (todas las corridas de manic2free):
  `bundle=marble3free arquitectura=armv7 entrada=0x471C memoria=68443856 simbolos=3355 resueltas=214/214 dependencias=11 punteros=187`
- Sin flags de perfil, 100M pasos: `resultado=en-ejecucion`,
  `framebuffer pixeles=0 trama=0x4F2D9F141EEDA325` (idéntica a 20M);
  PNG volcado 358×247 con **1 solo color** (`00000000`, 88426 píxeles).
  El bucle sí avanza: `_glDrawElements` 6572 (20M) → 59023 (100M),
  `_objc_msgSend` 66838 → 80823. Primer bloqueo = estado howtoplay de
  instalación limpia: con `showed_welcome=0` la app muestra las instrucciones
  y `stepSimulation` recibe dt=0 (`maquina/dyld.go:26-29`); no es un defecto
  HLE — es interacción pendiente (descartar la bienvenida), igual que en
  dispositivo sin tocar.
- Con perfil canónico del proyecto (`IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1`,
  el mismo de las corridas históricas en `docs/REGISTRO.md:7401`), 20M pasos:
  `PNG ... 358x247`, `framebuffer pixeles=25559 trama=0x7463702723C1DAB5`,
  `HUD widgets=22 render_point=0 fontprint=66 cargando=1 progreso=61 init=1 dibujos2D=1361`,
  `JPEG nativo=15 fallo=0`; PNG con **8710 colores distintos**.
  PC final en física Bullet: `pasos=19999999 pc=0x00063428 ... simbolo=__ZNK11btTransform8invXformERK9btVector3 ... resultado=en-ejecucion`.
  Textos dibujados: `"Accel:"`, `"Manic Marble 3 Free - v1.3"`.
- Con toque (`IOS_TOUCH=300,100`): `framebuffer pixeles=25564 trama=0x32882F5F058ACC8E`
  (trama distinta) y aparece el texto `"Accel:---"`: el evento táctil llega
  (`touchesEnded:`) y el HUD responde, pero el movimiento de la bola con
  entrada real no quedó demostrado en esta entrega (el registro histórico
  `docs/REGISTRO.md:2383-2391` ya midió que el toque no desplaza la bola;
  mueve el vector de aceleración).
- Control mm3freeipad con el mismo arnés: `framebuffer pixeles=57941 trama=0xAAC203B22ECEFCC1`, 257 colores — el rasterizador general está sano; el `pixeles=0` de manic2 sin flags es de estado de la app, no del GL.

### Primeras llamadas HLE (distintas de mm3, del mapa `llamadas` del arnés)

110 símbolos distintos despachados en manic2free (102 en mm3). Solo en
manic2free: `_CGAffineTransformMakeRotation`, `___error`, `_acosf`, `_atan2f`,
`_glColorPointer`, `_glDeleteFramebuffersOES`, `_glDeleteRenderbuffersOES`,
`_glDrawElements`, `_memchr`, `_vsprintf`. Arranque: `_UIApplicationMain:1`,
`__Unwind_SjLj_Register:4653` (unwind SjLj de esta build A32),
`___cxa_guard_acquire:38`, OpenAL (`_alGenSources:1`, `_alSourcePlay:1`).
Ningún símbolo nuevo quedó sin proveedor en ejecución (214/214); no hubo
que tratar ninguno «uno a uno» ni sustituir éxito silencioso alguno.

### Comparación con manic2free-204 (mismo entorno canónico, 20M)

`bundle=marble3free … entrada=0x21D4 … simbolos=4 resueltas=219/225`,
`framebuffer pixeles=0 trama=0x4F2D9F141EEDA325`, `resultado=en-ejecucion`
sin renderizar. Con datos: **manic2free (armv7) es mejor candidato** que el
204 (armv6, symtab recortado, 6 imports sin proveedor); no hay que insistir
en el 204 para esta línea.

### Propuesta de texto para COMPATIBILIDAD.md (integra el orquestador en main)

| IPA | Slice | Carga | Inicializa | Renderiza | Interactúa | Notas |
| --- | --- | --- | --- | --- | --- | --- |
| `manic2free.ipa` (marble3free, 2.653.904 B) | fat armv6+armv7 → armv7, entry LC_UNIXTHREAD 0x471C | ✓ 214/214 resueltas | ✓ UIKit/OpenAL/SIO2, sin errores en 100M pasos | ✓ 25559 píxeles, 8710 colores, HUD 22 widgets (perfil bienvenida vista) | Parcial: toque llega (`Accel:---`), bola sin demostrar | Sin flags se queda en howtoplay (dt=0) por diseño; 0 imports sin proveedor por prefijo (D2) |
| `manic2free-204.ipa` | thin armv6, entry 0x21D4 | ✓ 219/225 | ✓ bucle vivo | ✗ pixeles=0 con el mismo perfil | — | 6 sin proveedor; peor candidato que manic2free |

### Gate y siguiente acción

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.006s` / `ok nucleo/maquina 0.037s` (2026-12-10).
Sin cambios de código en D3 (solo este handoff); logs en
`~/Develop/.tmp/d3manic/{run20m,run100m,runcanonical,runtouch,run204}.log` y
PNGs `manic-canon.png`/`manic20m.png`/`mm3control.png`.

Siguiente acción concreta: demostrar entrada real en manic2free vía vector
de aceleración del arnés/UI (no toque), con sonda de posición/velocidad de la
bola en el nivel ya renderizado, para cerrar «Interactiva» como en mm3.

## Entrega D4-ENTRADA-REAL (2026-12-10) — «Interactiva» no demostrada en manic2free

Clasificación: **Cargable ✓ · Inicializa ✓ · Renderiza ✓ · Interactiva ✗
(no demostrada)**. Sin teletransportes ni escrituras de estado: solo sondas
de lectura (`IOS_BOLA_TRACE`, líneas `BXT` vía `CuerpoBola`) y entrada
legítima del arnés (`IOS_ACEL`/`IOS_ACEL_HLE`, `IOS_TOUCHPAD`/`IOS_TOUCH`).
Sin cambios de código (defecto candidato localizado pero sin causa raíz
confirmada: no se parchea a ciegas). CDP no usado. Logs en
`~/Develop/.tmp/d4entrada/{base30m,acelsinhle,acel2x,aceldebug,touchpad,touchizq,padsolo}.log`
y, de la re-ejecución en serie tras la crítica,
`~/Develop/.tmp/d4entrada/{re-base,re-acelsinhle,re-padsolo,re-touchpad,re-aceldebug}.log`
(binario recompilado en `.tmp` para esa re-ejecución).

Comandos (build una vez en `.tmp/d4entrada/ipaejecutar`):

```
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_BOLA_TRACE=2000000 tcr -c 3 -m 2G -H 1536M -s 1G -r 512M /data/home/Develop/.tmp/d4entrada/ipaejecutar /data/home/Develop/Emular/IOS/web/ipa-ref/manic2free.ipa 30000000   # base
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_ACEL=2,0 IOS_BOLA_TRACE=2000000 tcr … 30000000        # campos sin entrega
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_ACEL_HLE=1 IOS_ACEL=2,0 IOS_DUMP_ACEL_EVENT=1 tcr … 2000000   # entrega por evento
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_TOUCHPAD=1 IOS_TOUCH=300,120 IOS_TOUCH_EVERY=200000 IOS_BOLA_TRACE=2000000 tcr … 30000000   # pad + toque derecha
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_TOUCHPAD=1 IOS_TOUCH=50,120 IOS_TOUCH_EVERY=200000 IOS_BOLA_TRACE=2000000 tcr … 30000000    # pad + toque izquierda
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_TOUCHPAD=1 IOS_BOLA_TRACE=2000000 tcr … 30000000        # solo modo pad (control)
```

### Trazas literales (loc / v de la bola, mismo arnés)

Base: `BXT paso=12000000 … loc=3.0267284,-0.003236402,6.707876 v=17.081942,-0.053840283,-2.2053492`;
`paso=14000000 loc=-13.084458,0.009312777,6.9134445 v=-108.42446,0.62420857,-5.2461267`;
`paso=16000000 loc=-114.982216,1.209182,-8.256312 v=-115.62035,3.0182087,-70.914`
(rueda por la pendiente — `grav=-2.2310128,0.017848102,-0.588399` —, cae y
respawnea en ciclos; `framebuffer pixeles=9692` a 30M).

Re-ejecución **en serie** tras la crítica (16M pasos, líneas literales):

```
BXT paso=14000000 rb=0xD00B40 loc=-13.084458,0.009312777,6.9134445 rb=-20.17317,0.047118403,6.858947 v=-108.42446,0.62420857,-5.2461267 w=0,-1.027307,1.3670696
```

(base y `IOS_ACEL=2,0` sin entrega: la línea anterior es **idéntica en ambas**
y el `diff` de todas las líneas BXT entre ambas corridas devuelve 0:
bit-idénticas en loc y en v. Sin entrega por evento, el vector no llega.)

```
BXT paso=14000000 rb=0xD00B40 loc=10.418856,-0.15798539,6.952748 rb=10.705782,-0.19367708,7.036722 v=3.6911047,-0.45914772,-3.4647849 w=0,-0.27192897,0.06443074
```

(pad-solo y pad+toque-derecha `(300,120)`: **bit-idénticas en loc y v a
los 14M** —y a los 12M/16M—; el único `diff` entre ambas es `v` a los 10M,
antes de activarse el pad: `4.975059,0,-1.2209239` sin toque frente a
`4.983359,0,-0.8146275` con toque, con loc idéntica en ambos casos. Es
decir: el **modo pad sí tiene efecto real** —`grav.x` pasa de −2.231 a 0 y
la loc a los 14M es (10.418856,…,6.952748) frente a (−13.084458,…,6.9134445)
de la base— pero la **coordenada del toque no dirige**: sin toque, toque a
la derecha y toque a la izquierda dan la misma trayectoria).

| Corrida | loc @14M | loc @16M | Lectura |
| --- | --- | --- | --- |
| Base (sin entrada) | -13.084458,0.0093,6.9134 | -114.982216,1.209,-8.256 | pendiente, cae |
| `IOS_ACEL=2,0` sin `IOS_ACEL_HLE` | **bit-idéntica a base** | **bit-idéntica a base** | campos inertes sin entrega por evento |
| `IOS_TOUCHPAD=1` sin toque | 10.418856,-0.158,6.9527 | 67.46313,0.124,7.412 | modo pad: `grav.x=0`, rueda +x en suelo |
| Pad + toque (300,120) | idéntica a pad-solo | idéntica a pad-solo | la coordenada no dirige |
| Pad + toque (50,120) | idéntica a pad-solo | idéntica a pad-solo | ídem, lado opuesto sin efecto |

### Bloqueo 1 (acelerómetro): la entrega por evento mata la corrida

Salida literal completa de la re-ejecución (una sola corrida, `2M` pasos):

```
ACELEVENT2 paso=781130 imp=0x5C20 delegado=0x40C5ED4 acel=0x4145BD0 x=2 y=0
pasos=781217 pc=0x00000000 opcode=0x3F4CCCCD desc=svc #5033165 valida=true motivo= modo64=a32 simbolo=? estado=error error=instrucción no implementada terminada=false svcs=65104 enlazadas=5
evento [hle] objc_msgSend  y -> 0x0
evento [hle] objc_msgSend  z -> 0x0
resultado=detenido
```
El HLE construye el `UIAcceleration` sintético correcto (dobles en
`Tamano()-0x300`, `maquina/dyld.go:2050`) y despacha al IMP con R2/R3
correctos (`iniciarEvento4`, `maquina/dyld.go:1852`), pero dentro del
callback de esta build la app mensajéa `y/z` con **receptor 0** y la
ejecución salta a PC=0 a los 87 pasos. **Hecho probado:** receptor 0 en los
`objc_msgSend` de `y/z` dentro del callback. **Hipótesis sin traza** (no
verificada): que la identidad delegado/objeto-acelerómetro de la ruta de
registro de esta build sea la causa —que el delegado capturado `0x40C5ED4`
caiga en la zona de widgets del HLE es solo una conjetura a partir de la
dirección, sin sonda que la confirme—;
`iniciarEventoAcelerometro` (`maquina/dyld.go:2006`) además no tiene
ningún llamante. No se aplica parche especulativo sin trazar
`setDelegate:` de `UIAccelerometer` en esta build.

### Bloqueo 2 (thumb pad): el modo cambia la gravedad, la coordenada no

`IOS_TOUCHPAD=1` pone `grav.x=0` (frente a −2.231 de la base) y la bola rueda
+x sobre el suelo sea cual sea el toque — incluida la corrida sin toque,
bit-idéntica en loc/v a derecha e izquierda. Es decir: el pad no está
cableado a la posición del toque en el modelo HLE actual, solo el modo.
Tampoco se fuerza aquí: sin dirección desde la entrada no hay vector que
comparar con umbral/pendiente (a ese bloqueo nunca se llega).

### Clasificación y propuesta para COMPATIBILIDAD.md

«Interactiva» queda **no demostrada para manic2free.ipa en esta entrega**
(no por el umbral de 1–2 g ni por la pendiente —documentados en mm3—, sino
antes: el vector de aceleración no llega utilizable a la física; y el modo
pad sí cambia la trayectoria —`grav.x=0`, loc distinta de la base— sin que
la coordenada del toque tenga efecto direccional). Texto propuesto
para sustituir la fila de manic2free en `COMPATIBILIDAD.md`:

| IPA | Slice | Carga | Inicializa | Renderiza | Interactúa | Notas |
| --- | --- | --- | --- | --- | --- | --- |
| `manic2free.ipa` | fat armv6+armv7 → armv7, entry 0x471C | ✓ 214/214 | ✓ | ✓ (perfil bienvenida) | ✗ no demostrada D4: entrega accel se detiene a 781k (receptor 0 en y/z); coordenada de toque sin efecto direccional (modo pad sí cambia grav.x) | Sin flags se queda en howtoplay (dt=0) por diseño |

### Gate y siguiente acción

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.005s` / `ok nucleo/maquina 0.034s` (2026-12-10,
re-ejecución en serie tras la crítica).
Sin cambios de código en D4 (solo este handoff); commits solo de docs.

Siguiente acción concreta (defecto HLE candidato): trazar el registro del
delegado del acelerómetro en manic2free (`setDelegate:`/`setUpdateInterval:`
sobre `UIAccelerometer`, sonda tipo `IOS_TIMER_TRACE`/`MSG` ya existente),
corregir la identidad delegado/objeto en general con test —y verificar que
mm3 (cuya entrega sí funciona) no regresa— antes de reintentar D4.

## Entrega D5-ACELEROMETRO-DELEGADO (2026-12-10) — identidad corregida; la bola responde

**Causa raíz probada del crash (no es la identidad del delegado):** la
guarda de retorno-al-arranque de `FinalizarEvento`, con el rango de `_start`
de mm3 hardcoded. Con la corrección, la entrega llega y la bola responde al
vector. Matiz de la crítica modo B sobre el registro: la igualdad numérica
delegado/entregado es real, pero la entrega **no** consume lo registrado por
`setDelegate:` (ver §1, último párrafo); en manic2free coinciden porque el
registrado es el app delegate.

### 1. Traza literal del registro (re-ejecución en serie, `IOS_DEBUG_ACEL=1 IOS_DUMP_MSG=0:2000000 IOS_DUMP_MSG_FILTRO=Delegate`)

```
ACEL-SEL paso=136 sel=sharedAccelerometer receptor=0x146F38 clase="" r2=0x3 r3=0x0
ACEL-SEL paso=152 sel=sharedAccelerometer receptor=0x146F38 clase="" r2=0x20000000 r3=0x3FB11111
MSG paso=160 sel=setDelegate: receptor=0x146F38 sret=false r0=0x146F38 r1=0x9FEC7 r2=0x40C5ED4
ACELEVENT2 paso=781130 imp=0x5C20 delegado=0x40C5ED4 acel=0x4145BD0 x=2 y=0
ACELMSG paso=781140 sel=x valor=2
ACELMSG paso=781162 sel=y valor=0
ACELMSG paso=781180 sel=z valor=-1
```

El delegado de la entrega (`0x40C5ED4`) **coincide numéricamente** con el
objeto que la app pasó a `setDelegate:` a los 160 pasos (`r2` en la línea
`MSG`). Pero esa coincidencia no prueba consumo del registro: la entrega
despacha a `m.HLE.Delegado` con el IMP de `m.HLE.Delegate`
(`maquina/dyld.go:2043` y `:2060-2063`), y `DelegadoAcel` —el campo declarado
para «objeto registrado con setDelegate: del acelerómetro»
(`maquina/frameworks.go:112`)— **nunca se asigna** en ningún punto (solo
aparece declarado ahí y leído en un volcado de `cmd/ipaejecutar`). En
manic2free ambos caminos coinciden porque el registrado *es* el app
delegate; otra app con un delegado de acelerómetro distinto sería ignorada,
y las trazas de esta entrega no distinguen entre ambas explicaciones.
Deuda anotada como siguiente acción (§ Gate y siguiente acción): «guardar/
usar el objeto de `setDelegate:` de `UIAccelerometer`». Los valores `x/y/z`
llegan correctos (los `-> 0x0` de D4 eran la palabra baja del `double` en
R0, no el receptor). El crash venía después, en la vuelta del
callback: `pop {…,pc}` → stub svc #11 (`0x4145EB0`) → `bx lr` →
`0x47F4` (epílogo de `_start` de esta build, Entrada `0x471C`) →
`ldm sp!, {r4,r5,r6,r7,pc}` saca `pc=0`. La guarda que desvía ese retorno a
la trampolina del run loop buscaba el LR en `[0x3FD8, 0x4050]` —el
`_start` de mm3— (`maquina/maquina.go`, antes de la corrección), así que en
manic2free no saltaba nunca.

### 2. Corrección general + test

`maquina/maquina.go` (`FinalizarEvento`): la ventana de arranque se deriva
de `Imagen.Entrada` (`[Entrada, Entrada+0x100)`, enmascarando el bit 0 del
LR), con el rango legado como fallback solo si la Entrada es 0. Sin caso
especial de juego ni de build. Test nuevo
`TestFinalizarEventoRedirigeRetornoAlArranque` (`maquina/maquina_test.go`):
con Entrada `0x471C` y LR restaurado `0x47F4` — **antes** de la corrección:
`LR=0x47F4, esperaba la trampolina del run loop 0x1FFE8 (lrArranque=0x0)`
(FAIL); **después**: PASS, y un LR fuera del arranque no se redirige.

### 3. Reintento de la entrega (manic2free, 30M pasos)

```
ACELEVENT2 … (82 entregas en 30M pasos, sin crash)
BXT paso=14000000 rb=0xD00B40 loc=72.77548,-0.54229987,7.197606 rb=84.02173,-0.6314905,7.238426 v=165.50632,-1.3140253,-4.0199313 w=0,-0.08239414,-0.5001699
```

(`IOS_ACEL=2,0`: frente a la base loc@14M `(-13.084458,…,6.9134445)`
v=`(-108.42446,…)`; `resultado=en-ejecucion` a 30M.) Con `IOS_ACEL=0,2`:
`loc=73.095436,19.86654,7.162773 v=166.32033,51.78486,-4.0342374` — la
respuesta es dependiente del vector (vy pasa de −1.31 a +51.78). Llega al
app-delegate (coincide con el registrado; valores `x/y/z` correctos en
`ACELMSG`) y la bola responde.

### 4. No regresión en mm3freeipad (20M pasos, entorno canónico D3)

```
bundle=mm3freeipad arquitectura= entrada=0x3FD8 … resueltas=215/216 …
framebuffer pixeles=57941 trama=0xAAC203B22ECEFCC1
resultado=en-ejecucion
```

Idéntica al control previo a la corrección (misma trama canónica).

### Gate y propuesta COMPATIBILIDAD

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.002s` / `ok nucleo/maquina 0.043s` (2026-12-10,
re-ejecución tras el retoque de la crítica modo B).
Fila propuesta para sustituir la de manic2free en `COMPATIBILIDAD.md`:

| `manic2free.ipa` | fat armv6+armv7 → armv7, entry 0x471C | ✓ 214/214 | ✓ | ✓ (perfil bienvenida) | ✓ acelerómetro entrega al app-delegate (coincide con el registrado) con valores correctos y la bola responde al vector (D5; fix general de la ventana de arranque en `FinalizarEvento`) | Sin flags se queda en howtoplay (dt=0) por diseño; deuda: `DelegadoAcel` nunca asignado — la entrega no consume `setDelegate:` de `UIAccelerometer`; control humano hasta la meta pendiente de demostrar |

Siguiente acción concreta: (1) deuda de identidad —guardar/usar el objeto de
`setDelegate:` de `UIAccelerometer` (`DelegadoAcel`) en la entrega, con test
de una app cuyo delegado de acelerómetro no sea el app delegate—; (2) control
cerrado (autoguía del arnés o UI web) sobre manic2free ya interactivo, hasta
la meta del nivel —mismo frente que en mm3—.

## Entrega D6-DELEGADO-REGISTRADO (2026-12-10) — la entrega consume setDelegate:

Deuda de D5 cerrada en general: el objeto registrado con `setDelegate:`
sobre el `UIAccelerometer` queda en `HLE.DelegadoAcel`/`HLE.ClaseAcel` y la
entrega despacha a **ese** objeto con el IMP de su clase; sin registro se
conserva el despacho histórico al app delegate.

### Cambios (`maquina/dyld.go`, sin caso especial de juego ni de build)

- `sharedAccelerometer` devuelve un singleton sintético registrado como
  instancia `UIAccelerometer` (antes devolvía el receptor tal cual, sin
  clase reconocible).
- `setDelegate:` sobre un receptor de clase `UIAccelerometer` guarda
  `DelegadoAcel = R2` y `ClaseAcel = nombreClaseDe(R2)`; cualquier otro
  `setDelegate:` conserva el comportamiento por defecto.
- `destinoAcelerometro(selector)`: si hay delegado registrado y su clase
  implementa el selector, entrega a ese objeto con su IMP; si no, al app
  delegate (`HLE.Delegado`/`HLE.Delegate`) como hasta ahora. Lo usan tanto
  `DespacharEventoTemporizador` como `iniciarEventoAcelerometro`.

### Test (`TestDelegadoAcelerometroRegistrado`, falla antes / pasa después)

App delegate (`0x5000`, IMP `0x7000`) y delegado de acelerómetro distinto
(`0x4000`, clase `AccelDelegate`, IMP `0x7100`): tras
`sharedAccelerometer` + `setDelegate:` la entrega va a `0x7100`/`0x4000`
(antes: `sharedAccelerometer devolvio 0x6000 (clase ""), esperaba el
singleton UIAccelerometer` — FAIL). Segunda parte: sin `setDelegate:`
previo, entrega a `0x7000`/`0x5000` (comportamiento histórico intacto).

### Verificación en serie (arnés recompilado en `~/Develop/.tmp/d6delegado/`)

- manic2free (`IOS_ACEL_HLE=1 IOS_ACEL=2,0`, 30M): 82 entregas
  `ACELEVENT2 … imp=0x5C20 delegado=0x40C5ED4` (ahora desde el registro),
  `resultado=en-ejecucion`, y la bola responde igual que en D5:
  `BXT paso=14000000 … loc=72.77548,-0.54229987,7.197606 v=165.50632,-1.3140253,-4.0199313`,
  `framebuffer pixeles=191 trama=0xC698CDDC647A67CC` — idénticos a D5.
- mm3freeipad (20M, entorno canónico D3): `framebuffer pixeles=57941
  trama=0xAAC203B22ECEFCC1`, `resultado=en-ejecucion` — trama canónica
  idéntica, sin regresión.
- Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
  → `ok nucleo/loader 0.002s` / `ok nucleo/maquina 0.039s` (2026-12-10).

### Propuesta COMPATIBILIDAD y siguiente acción

La fila de manic2free propuesta en D5 queda igual, retirando la deuda:
«✓ acelerómetro entrega al app-delegate (coincide con el registrado)…»
pasa a «✓ acelerómetro entrega al objeto registrado con `setDelegate:` de
`UIAccelerometer` (`DelegadoAcel`), con valores correctos y la bola
responde al vector». Siguiente acción: control cerrado (autoguía/UI web)
sobre manic2free hasta la meta del nivel —mismo frente que en mm3—.

## Entrega D7-CONTROL-META (2026-12-10) — bloqueo de control clasificado; meta no alcanzada

Veredicto: **meta no alcanzada por flujo natural en esta entrega**. La bola
llega a cruzar la ventana de transición (±12, ver nota de ventanas abajo),
pero las muestras `loc` consecutivas la saltan sin que dos queden dentro,
sin transición de nivel. Sin
defecto HLE (la entrega de D6 funciona); sin inyección de estado: solo
vector de aceleración por eventos (`IOS_ACEL_HLE=1`, fijo o por fases con
`IOS_ACEL_SECUENCIA`) y trazas de lectura `BXT`. Logs en
`~/Develop/.tmp/d7control/{explore,guia-door2,guia-pad1,guia-modos,fases1,fases2,fases3}.log`.

La «meta» del nivel actual es la puerta siguiente del hub (objetos
`(136.645,46.271,12.073)` y `(137.36,-79.292,11.98)` en el volcado de
objetos a los 10M); la bola sale de `(-8.276,-8.658,13.344)`.

Nota de ventanas (D1): ±43 es la comprobación amplia de aproximación que
abre el bloque de guarda; ±12 es la ventana del bloque de transición. En
esta entrega se verificó la de transición (±12, término único en adelante)
contra el centro objeto de la puerta 1, (136.6,46.27). Las distancias de la
tabla son **2D calculadas sobre `loc` (x,y)** de las muestras BXT —la
distancia 3D sería mayor—, salvo `guia-pad1`, cuyo 45.59 es literal del
propio probe del arnés (ver su fila).

| Corrida (60M salvo fases, 30M) | Estrategia | Dist. mín. 2D calculada a puerta 1 (136.6,46.27) | Hito literal |
| --- | --- | --- | --- |
| `guia-door2` | Autoguía accel → puerta 2 (137.36,-79.29), ganancia 1.0 | 81.45 (a puerta 2) | loc `(161.1385,-1.383,6.762)` @22M: x sí, y no |
| `guia-pad1` | Autoguía pad (toque dirigido) → puerta 1 | 45.59 (literal del probe: `dist=45.58546686987584 pad=316,199`, `guia-pad1.log:139`; loc en `:140`) | `BXT paso=50000000 … loc=135.28958,0.70337194,7.0447497 …`: x de puerta, y≈0 |
| `guia-modos` | Autoguía accel ganancia 3.0 + modos cíclicos → puerta 1 | 53.21 | rango y en 60M: [−8.66, ~0]; rango x hasta 743 (cae/respawnea) |
| `fases1` | `(0,2)` → `(-2,0)`@14M → `(0,0)`@17M, traza 200k | 17.99 | `(154.18764,42.476482,7.3085833)` @15M |
| `fases2` | `(0,2)`→coast→`(0,2)`→coast, traza 200k | **12.64 (2D calculada sobre loc; 3D ≈13.7)** | `(125.68534,39.887306,6.825046)` @21.8M (`fases2.log:181`, con vz ya +155.41731); @22.0M (`:183`) esa misma loc se repite mientras el campo `rb` avanza a `(151.15747,48.07114,28.353493)`; @22.2M (`:185`) loc=`(165.83627,52.79301,38.63682)`. Mismo `rb=0xD00B30` en las tres, sin transición |
| `fases3` | `(0,2)` → `(0,-2)`@14M → `(0,0)`@22M | 17.99 | loc@15M **idéntica** a fases1: el freno no reduce vx antes del cruce |

Sobre `loc` frente a `rb` en `fases2` (sin atribuir cadencia de frames a
ninguno de los dos): en las muestras de 21.8M→22.2M, `loc` (la posición del
transform que imprime `BXT`) se repite en 21.8M y 22.0M y salta en la de
22.2M, mientras el campo `rb` (origen del cuerpo en +0x34) avanza en las
tres. A los 21.8M `vz` ya es +155.41731 (no «salta después»): la bola ya
viene rebotando al pasar por la caja.

Lectura (con trazas, no por el umbral en abstracto): el vector fijo sí mueve
la bola en +y (D6: `(0,2)` → y=60.76 @16M), pero el lazo cerrado del
autoguía no coordina (respuesta casi rango 1, como en mm3: la y corregida
nunca despega de ~0). Y a cielo abierto hay un salto de `loc` entre
muestras BXT (cadencia 200k) de `(111.5,31.8)` a `(154.2,42.5)` —Δx≈43
entre muestras con loc distinta— que atraviesa la ventana de transición
±12 sin que dos muestras `loc` consecutivas queden dentro; los frenados
`(-2,0)` y `(0,-2)` probados no bajan vx antes del cruce (loc@15M
bit-idéntica entre fases1/fases3). No hubo transición en ninguna corrida
(`resultado=en-ejecucion`, mismo cuerpo `rb`, mismos textos
`"Accel:"`/`"Manic Marble 3 Free - v1.3"`).

Reproducibilidad de `fases2` (tras la crítica modo B): la corrida se hizo
con exactamente este entorno y binario (tcr como en el resto de entregas):

```
env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_ACEL_HLE=1 IOS_ACEL_SECUENCIA="0:0,2;12000000:0,0;16000000:0,2;20000000:0,0" IOS_BOLA_TRACE=200000 tcr -c 3 -m 2G -H 1536M -s 1G -r 512M /data/home/Develop/.tmp/d7control/ipaejecutar /data/home/Develop/Emular/IOS/web/ipa-ref/manic2free.ipa 30000000
binario: /data/home/Develop/.tmp/d7control/ipaejecutar
sha256=96272b467e84b74e3dd64a2409a3b11cd8c493654e4c32d72baab9a3a5e74b16
```

El crítico **no reprodujo** `fases2` con los flags documentados en la
tabla (bola en origen; `eventosAcel=861` frente a 34 en mi corrida; ver
`~/Develop/.tmp/d7control-critico-fases2.log` del crítico): queda **no
reproducida con los flags documentados**, con la divergencia sin explicar
en esta entrega. Las cifras de `fases2` son de mi corrida con el env y el
hash de arriba.

### Propuesta COMPATIBILIDAD y siguiente vía

Fila manic2free: añadir a Interactúa «✓ (D6) acelerómetro al delegado
registrado; ✗ meta no alcanzada D7: bloqueo de control —cruce de la ventana
de transición entre muestras BXT; autoguiá rango-1 en y—». Siguiente
vía concreta (en orden): (1) mapear accel→Δv por eje con barrido ±2g a
traza fina y diseñar ráfagas que crucen la ventana despacio (que dos
muestras `loc` consecutivas queden dentro); (2) UI web con arrastre como entrada humana con
feedback visual (la vía que sí jugó en mm3); (3) mm3 puerta 1 como objetivo
de control ya conocido. Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.005s` / `ok nucleo/maquina 0.035s` (2026-12-10,
re-ejecución tras el retoque de la crítica). Sin
cambios de código en D7 (solo este handoff).

## Entrega D8-BARRIDO-CONTROL (2026-12-10) — tabla Δv medida; ráfagas sin permanencia en ventana

Veredicto: **fracaso honesto — bloqueo de control clasificado con la tabla
Δv** (sin transición en ninguna corrida). Sin defecto HLE (no se tocó
código; entrega de D6 verificada en cada corrida). Sin inyección de estado:
solo vector de aceleración por eventos, fijo o por fases
(`IOS_ACEL_SECUENCIA`), trazas de lectura `BXT`. Logs en
`~/Develop/.tmp/d8barrido/{sw-00,sw-20,sw-m20,sw-02,sw-0m2,sw-10,sw-01,burst1,burst2}.log`.

Reproducibilidad (lección D7): **un solo binario para todas las corridas**,
`/data/home/Develop/.tmp/d8barrido/ipaejecutar`,
`sha256=3f5f2e75cc0ec5d3c379a28779f179563e40c15385b826aa12ffb5d04f2daadc`
(compilado en D8 desde HEAD `749849a`). Entorno común de cada corrida:
`env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_ACEL_HLE=1
IOS_BOLA_TRACE=<cadencia> tcr -c 3 -m 2G -H 1536M -s 1G -r 512M
/data/home/Develop/.tmp/d8barrido/ipaejecutar
/data/home/Develop/Emular/IOS/web/ipa-ref/manic2free.ipa <pasos>`,
con `IOS_ACEL=<vector>` (barrido) o `IOS_ACEL_SECUENCIA=<fases>`
(ráfagas) según la fila.

### Tabla accel→Δv (vector constante, 16M pasos, Δv@14M frente a base con entrega (0,0); v@14M base = (165.50632,-1.3140253,-4.0199313))

| Vector | loc@14M | Δv@14M vs base | Lectura |
| --- | --- | --- | --- |
| `(0,0)` (base) | (72.77548,-0.542,7.198) | — | referencia |
| `(2,0)` | idéntica a base | (0,0,0) | accelX ≥0: inerte |
| `(1,0)` | idéntica a base | (0,0,0) | ídem (cuantiza por signo/umbral) |
| `(-2,0)` | (-13.084458,0.009,6.913) | (-273.93,+1.94,-1.23) | ≡ sin entrega (D4): frena/revierte vx |
| `(0,2)` | (73.095436,19.867,7.163) | (+0.81,+53.10,-0.01) | accelY>0: sube vy |
| `(0,1)` | idéntica a `(0,2)` | (+0.81,+53.10,-0.01) | magnitud inerte: solo signo |
| `(0,-2)` | (72.883286,-20.765,7.219) | (+0.10,-53.01,-0.08) | accelY<0: baja vy |

En las siete, loc@12M idéntica (`(3.0267284,-0.003236402,6.707876)`) y la
pendiente aporta Δvx≈+128 por ventana de 12M→14M en todas menos `(-2,0)`.

### Ráfagas diseñadas desde la tabla (30M pasos, traza 200k)

- `burst1`: `(0,2)` → `(-2,0)`@14M. Dist. mín. a puerta 1: **17.99 (2D
  calculada)** contra la coordenada redondeada (136.6,46.27) usada en el
  cálculo; contra la coordenada exacta del volcado de objetos de D7,
  `BALL obj=0xABEC10 loc=136.645004,46.271000,12.073000`
  (`~/Develop/.tmp/d7control/explore.log:49`), la misma muestra
  `(154.18764,42.476482)` @15M da **17.95 (2D calculada)** — loc **idéntica**
  a la de vector constante `(0,2)`: el freno tardío no muerde antes del
  cruce. 0 muestras en la ventana ±12.
- `burst2`: pulsos `(0,2)`/`(-2,0)` cada 2M (12M→24M). Dist. mín.: **16.07
  (2D calculada)** contra (136.6,46.27); **16.09 (2D calculada)** contra la
  exacta (136.645004,46.271) de `explore.log:49`, sobre la loc
  `(129.78062,31.721193)` @14.4M, con vz ya +154.94 (rebote en
  la malla de la puerta antes del centro); 0 muestras con loc distinta
  dentro de ±12. El segundo cuerpo `rb=0x17F4950` @24.2M es respawn tras
  caer (`loc=(18.786,-11.684,14.256) v=0`), no transición. Sin cambio de
  nivel en ninguna corrida (`resultado=en-ejecucion`).

### Clasificación y siguiente vía

Bloqueo de control, no de entrega: la autoridad lateral existe
(`accelY` ±53 de Δvy, solo signo) pero la velocidad de cruce la fija la
pendiente (+128 vx/2M) y ningún freno probado la baja antes de la puerta
(`accelX=-2` solo equivale a quitar la entrega). A esa velocidad la bola
salta la ventana de transición ±12 entre muestras `loc` y rebota en la
malla antes del centro. Vía abierta **no probada** (no se afirma
imposibilidad): freno diagonal sostenido (-2,+2) y dosificación antes de
12M. Siguiente vía concreta: **UI web con arrastre como
entrada humana** (feedback visual para dosificar el cruce, la vía que sí
jugó en mm3) o mm3 puerta 1 como objetivo ya conocido; en el arnés nativo
haría falta un controlador que modere la velocidad *antes* del tramo final
con la tabla Δv de arriba (fuera del alcance de esta entrega).

### Propuesta COMPATIBILIDAD y gate

Fila manic2free: Interactúa «✓ (D6) acelerómetro al delegado registrado;
✗ meta no alcanzada (D7/D8): bloqueo de control —Δv por eje medido
(accelY solo signo ±53, accelX≥0 inerte, freno −2x ≡ sin entrega);
cruce de la ventana ±12 entre muestras a velocidad de pendiente;
distancias 2D calculadas contra la coordenada exacta de puerta 1
(136.645004,46.271) del volcado D7 (`explore.log:49`); vía abierta: freno
diagonal sostenido (-2,+2) y dosificación antes de 12M no probados—».
Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.005s` / `ok nucleo/maquina 0.043s` (2026-12-10,
re-ejecución tras el retoque de la crítica). Sin
cambios de código en D8 (solo este handoff); mm3 no verificado por no tocar
el HLE en esta tarea (así consta en el encargo).

## Entrega D9-MM3-PUERTA1 (2026-12-10) — bola clavada en el spawn; puerta 1 no alcanzada

Veredicto: **fracaso honesto — bloqueo en el spawn clasificado con trazas**
(sin transición en ninguna corrida; ninguna entrada legítima del arnés
saca la bola de su posición inicial en 100M pasos). Sin defecto HLE nuevo
(la entrega de acelerómetro de D6 funciona; no se tocó código). Sin
inyección de estado: solo sondas de lectura (`BXT`) y entrada legítima
(`IOS_ACEL`/`IOS_ACEL_HLE`, autoguiá accel/pad del arnés). Logs en
`~/Develop/.tmp/d9mm3/{sw30-00,sw30-20,sw30-m20,sw30-02,base100,guia-pad,guia-acel}.log`.

Reproducibilidad: **un solo binario para todas las corridas**,
`/data/home/Develop/.tmp/d9mm3/ipaejecutar`,
`sha256=b57e0cec44761654feabba16e4bd3abf1dddc2eeae7a905146b34d3faed38645`
(compilado en D9 desde HEAD `2d274d2`; verificado sin cambios al
re-ejecutar tras la crítica). Env **literal** de cada corrida (sufijo común
a todas: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M
/data/home/Develop/.tmp/d9mm3/ipaejecutar
/data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa <pasos>`):

- `sw30-00` (base, 30000000): `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,0 IOS_BOLA_TRACE=2000000`
- `sw30-20` (30000000): `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=2,0 IOS_BOLA_TRACE=2000000`
- `sw30-m20` (30000000): `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=-2,0 IOS_BOLA_TRACE=2000000`
- `sw30-02` (30000000): `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 IOS_ACEL_HLE=1 IOS_ACEL=0,2 IOS_BOLA_TRACE=2000000` (VFP duplicado tal cual se ejecutó)
- `base100` (100000000): `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,0 IOS_BOLA_TRACE=2000000`
- `guia-pad` (100000000): `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_TOUCHPAD=1 IOS_AUTOGUIA=1.0 IOS_AUTOGUIA_PAD=1 IOS_AUTOGUIA_OBJETIVO="137,37" IOS_WATCH_ADDR=0x8FF00 IOS_BOLA_TRACE=2000000`
- `guia-acel` (100000000): `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_AUTOGUIA=3.0 IOS_AUTOGUIA_OBJETIVO="137,37" IOS_WATCH_ADDR=0x8FF00 IOS_BOLA_TRACE=2000000`

El objetivo `(137,37)` de las dos corridas de control es override explícito
(`IOS_AUTOGUIA_OBJETIVO`), no el default del código `(137.36,-79.29)`
(`cmd/ipaejecutar/main.go:187-188`): la distancia 152.28 solo cuadra con
el primero (dx=145.276, dy=45.658 desde el spawn). Fuente de la constante
de puerta 1: las invocaciones del handler alternan «(d8,d9) = (137,37) y
(138,-80)» (`docs/REGISTRO.md:13193`).

Hallazgo previo de medida: el nivel de mm3 termina de cargar hacia los
~15.9M pasos (las BXT empiezan a los 16M); corridas de 16M no muestran
bola. A 30M–100M la bola permanece en `loc=(-8.276,-8.658,13.344001)`
(vz se asienta ≈−0.2: reposo en el spawn) en **todas** las corridas:
base (0,0) 100M, vectores (±2,0)/(0,2) 30M, autoguiá pad 100M y autoguiá
accel amplitud 3.0 100M — en todas, 1 sola muestra `loc` distinta y
distancia 2D calculada a puerta 1 (137,37) siempre 152.28, sin ningún
`WATCH` de cambio de nivel (`_currentlevel` `0x8FF00` solo registra su
escritura inicial a `level0`), con `framebuffer pixeles=57941
trama=0xAAC203B22ECEFCC1` canónico en todas.

### Tabla de control en mm3 (Δv@20M/24M frente a base con entrega (0,0))

| Vector | loc@20M | Δv@20M vs base | Lectura |
| --- | --- | --- | --- |
| `(0,0)` (base) | (-8.276,-8.658,13.344) | — | reposo en spawn |
| `(2,0)` | idéntica a base | (0,0,0) | inerte en spawn |
| `(-2,0)` | idéntica a base | (0,0,0) | ídem (distinto que en manic2free) |
| `(0,2)` | idéntica a base | (0,0,0) | ídem |

Es decir: en mm3 el mapa accel→Δv **no** es el de manic2free medido en D8
(allí (0,±2) daban ∓53 de Δvy y (−2,0) frenaba vx): aquí, con la bola en
el cuenco del spawn, ningún vector ≤2g la mueve en 30M pasos. Esto no
contradice D1: allí la bola **fuera** del spawn sí respondía a (2,0)
(Δ≈(−1.58,+4.10) a 20M tras teletransporte diagnóstico de la época, hoy
prohibido como evidencia; `docs/REGISTRO.md:17042-17046` y
`docs/REGISTRO.md:17072-17074`) y el autoguiá con reloj intermedio
(`IOS_RELOJ_MS=50`, 1.5B pasos) llegó a 74.2 de la puerta 1. Lo que no se
reprodujo en D9 es la salida del spawn con lazos del arnés a reloj por
cuadros en 100M pasos (~140 cuadros).

Re-ejecución en serie tras la crítica (mismo binario, `sha256` verificado
`b57e0cec…` antes de correr; env literal de arriba, 30000000 pasos).
Líneas `BXT paso=20000000` literales, idénticas en loc/v en ambas:

```
BXT paso=20000000 rb=0x40AE30 loc=-8.276,-8.658,13.344001 rb=0.47190458,0,16.27825 v=4.8452344,0,-5.199321 w=0,0,0
```

(la de `(0,2)` es byte a byte la misma; el único `diff` entre ambas
corridas está en las líneas `BXTACT`: `turn=-0.35` con `(0,2)` frente a
`turn=0` con `(0,0)` —la entrega sí llega a la app, la bola no se mueve—).
Sin teletransporte ni escrituras en ninguna corrida citada: `grep -cE
"TELEPORT|ESCRIBE"` sobre los 7 logs de D9 (`sw30-00`, `sw30-20`,
`sw30-m20`, `sw30-02`, `base100`, `guia-pad`, `guia-acel`) devuelve **0 en
los siete** (verificado en esta re-ejecución).

### Clasificación y siguiente vía

Bloqueo de control en el spawn (umbral/pendiente locales: la inclinación
entregada —constante ≤2g y autoguiá hasta amplitud 3.0, pad dirigido—
no basta para sacar la bola de `(-8.276,-8.658,13.344)` en el horizonte
probado; no se fuerza el vector más allá de la entrada legítima). Vía
siguiente concreta: **UI web con arrastre/flechas como entrada humana**
con feedback visual (la vía que sí jugó en mm3 según el registro: «Un
humano con feedback visual sí puede jugar: la UI web entrega inclinación
con arrastre y flechas»), o reproducir en el arnés la configuración de
autoguía de D1 (`IOS_RELOJ_MS=50`, horizontes de 300M–1.5B pasos) para
salir del spawn antes de atacar la ventana ±12.

Propuesta COMPATIBILIDAD: fila mm3freeipad, Interactúa «acelerómetro al
delegado registrado ✓ (D6); puerta 1 no alcanzada por control (D9): la
bola no sale del spawn (-8.276,-8.658,13.344) con ninguna entrada del
arnés en 100M pasos; Δv en spawn ≡ 0 para (0/±1/±2) por eje —distinta de
manic2free (D8)—; vía siguiente: UI web humana o autoguía D1 con reloj
intermedio». Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.002s` / `ok nucleo/maquina 0.037s` (2026-12-10,
re-ejecución tras el retoque de la crítica). Sin
cambios de código en D9 (solo este handoff); manic2free no reverificado

## Entrega D10-SPAWN-RELOJMS (2026-12-10) — salida del spawn demostrada bajo el régimen D1

Veredicto: **salida del spawn demostrada** bajo `IOS_RELOJ_MS=50` (la bola
abandona `(-8.276,-8.658,13.344001)` hacia el nivel de la pista z≈7.36 sin
teletransporte en ambas corridas de régimen); **puerta 1 no alcanzada** (el
autoguía no converge hacia ella en 300M pasos: distancia mínima 2D
calculada 128.55). Sin defecto HLE (la entrega de D6 funciona; no se tocó
código). Justificación de coste: 2 corridas de 300M pasos (~420 cuadros
equivalentes a ~714k pasos/cuadro, `docs/REGISTRO.md:17109-17112`) en el
régimen del histórico D1; el resto de la entrega reutiliza trazas de D9.

Reproducibilidad: **un solo binario para todas las corridas de D10**,
`/data/home/Develop/.tmp/d10reloj/ipaejecutar`,
`sha256=552be36ea0c408e75b6e19f4f7139ea25435b2d4de24d0be11545e2812da6e29`
(compilado en D10 desde HEAD `ad50281`). Env completo por corrida
(sufijo común: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M
/data/home/Develop/.tmp/d10reloj/ipaejecutar
/data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa <pasos>`):

- `regimen` (300000000): `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_RELOJ_MS=50 IOS_AUTOGUIA=3.0 IOS_AUTOGUIA_OBJETIVO="137,37" IOS_WATCH_ADDR=0x8FF00 IOS_BOLA_TRACE=2000000`
- `fijo20` (300000000): `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_RELOJ_MS=50 IOS_ACEL=2,0 IOS_BOLA_TRACE=2000000`

Logs en `~/Develop/.tmp/d10reloj/{regimen,fijo20}.log`; `grep -cE
"TELEPORT|ESCRIBE"` = **0 en ambos** (verificado). Distancias a puerta 1:
2D calculadas sobre `loc` contra (137,37) (constantes del handler,
`docs/REGISTRO.md:13193`).

| Régimen | Primera loc ≠ spawn | Dist. mín. 2D calc. a (137,37) | loc final | Cuadros equiv. |
| --- | --- | --- | --- | --- |
| `IOS_RELOJ_MS=50` + autoguía 3.0 | paso 62000000, loc `(8.634741,-0.08008335,7.359999)` | 128.55 @102M `(12.323586,5.672504,7.359939)` | 298M `(-18.01986,-1.8268496,7.359976)` | ≈420 en 300M |
| `IOS_RELOJ_MS=50` + fijo `(2,0)` | paso 58000000, loc `(-4.196537,1.6175771,7.359981)` | 141.94 @194M `(-0.0374796,0,18.338013)` | 252M `(-1.822483,-0.00013295896,7.359999)` | ≈420 en 300M |

Referencia D9 (reloj por cuadros 20ms, 100M ≈140 cuadros): 1 sola loc
distinta (el spawn) en todas las corridas, Δv≡0. El histórico D1 movía la
bola fuera del spawn con este régimen y teletransporte diagnóstico
(`docs/REGISTRO.md:17042-17046`, `:17072-17074`); D10 reproduce la salida
**sin** teletransporte: lo que cambia frente a D9 es el tiempo de
dispositivo por cuadro (50ms frente a 20ms) acumulado en horizontes
largos, no la entrega (idéntico `turn` en BXTACT ya en D9).

### Propuesta COMPATIBILIDAD y siguiente vía

Interactúa mm3freeipad: «acelerómetro al delegado registrado ✓ (D6);
salida del spawn ✓ solo bajo `IOS_RELOJ_MS=50` en horizontes ≥300M pasos
(D10, sin teletransporte); puerta 1 no alcanzada: el autoguía no converge
en 300M (histórico D1: mínimo 74.2 a 1.5B pasos)». Siguiente paso hacia la
ventana ±12: extender autoguía-régimen a horizontes del orden de D1
(1.5B pasos, coste ≈5× esta entrega) o UI web humana con feedback visual
—fuera del presupuesto de D10—. Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.002s` / `ok nucleo/maquina 0.038s` (2026-12-10). Sin
cambios de código en D10 (solo este handoff).

## Entrega D11-HORIZONTE-LARGO (2026-12-10) — confinamiento en la cuenca del spawn a 1.5B

Veredicto: **fracaso honesto — bloqueo de navegación clasificado** (sin
transición a level1; la bola oscila confinada cerca del spawn incluso a
1.5B pasos en el régimen D10). Sin defecto HLE (no se tocó código; la
entrega de D6 funciona y el spawn se abandona como en D10). Sin inyección:
`grep -cE "TELEPORT|ESCRIBE"` = **0** en ambos logs citados. Logs en
`~/Develop/.tmp/d11largo/{run800,run1500}.log`.

Reproducibilidad: **un solo binario para todas las corridas**,
`/data/home/Develop/.tmp/d11largo/ipaejecutar`,
`sha256=aa974c07b2bec50e17586bf03202f7125628a8f1c95fac0a5e8e4b655c87db42`
(compilado en D11 desde HEAD `53b7f35`). Env literal idéntico en ambas
(sufijo común `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M
/data/home/Develop/.tmp/d11largo/ipaejecutar
/data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa <pasos>`):

- `run800`: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_RELOJ_MS=50 IOS_AUTOGUIA=3.0 IOS_AUTOGUIA_OBJETIVO="137,37" IOS_WATCH_ADDR=0x8FF00 IOS_BOLA_TRACE=2000000` … 800000000 pasos
- `run1500`: mismo env … 1500000000 pasos

Coste justificado: la corrida de 800M (tramo intermedio) mostró
oscilación sin tendencia (128→171→128 por checkpoint), así que se
extendió al horizonte histórico D1 (1.5B) en una segunda corrida
completa; ambas terminaron `exit=0` dentro de timeouts explícitos y el
log de la larga conserva los checkpoints por tramo si hubiera corte.

### Tabla de checkpoints (loc = última muestra BXT ≤ checkpoint; dist. 2D calculada contra (137,37))

| Paso | loc | Dist. 2D calc. |
| --- | --- | --- |
| 100M | (12.255904, 5.646091, 7.359636) | 128.62 |
| 200M | (-0.9351751, -2.3788402, 11.762155) | 143.45 |
| 300M | (-18.06525, -2.112291, 7.3599963) | 159.92 |
| 400M | (-28.5632, -6.7278385, 7.3599443) | 171.24 |
| 500M | (-13.060758, -7.677297, 7.359937) | 156.57 |
| 600M | (1.4555594, -11.3496, 9.651681) | 143.91 |
| 700M | (16.925386, -9.003306, 7.359996) | 128.59 |
| 704M | (17.028795, -8.485901, 7.3599606) | **128.30 (mínima de toda la corrida)** |
| 800M | (1.4275659, -9.244378, 7.359911) | 143.24 |
| 900M | (-10.150537, -15.35512, 7.357784) | 156.19 |
| 1.0B | (-23.910025, -15.568507, 7.359796) | 169.28 |
| 1.1B | (-27.683733, -25.213182, 7.3592687) | 176.04 |
| 1.2B | (-13.7084, -19.22443, 7.3599215) | 160.85 |
| 1.3B | (1.1343014, -19.412804, 7.3573084) | 147.11 |
| 1.4B | (-17.118034, -14.226215, 7.3597074) | 162.41 |
| 1.5B | (-21.025368, -13.188618, 7.359999) | 165.80 |

0 muestras con loc distinta dentro de la ventana de transición ±12;
mismo cuerpo `rb=0x40AE30` en todo el horizonte; único `WATCH` en la
inicialización (paso 313175) y ninguno posterior de cambio de nivel;
`resultado=en-ejecucion` al final de ambas. La corrida de 800M
y la de 1.5B comparten prefijo determinista hasta ~700M (mínima idéntica:
128.30 @704M en ambas).

### Clasificación y siguiente vía

Bloqueo de navegación en la cuenca del spawn: con el autoguía actual la
bola sale del punto exacto de spawn (D10) pero queda confinada a
x∈[−28,17], y∈[−25,6] durante 1.5B pasos (~2100 cuadros equivalentes),
sin tendencia hacia la puerta; no reproduce el 74.2 de D1 a igual
horizonte (diferencia sin explicar en esta entrega: código del autoguía
evolucionado desde entonces en main, no presente en esta rama). **UI web
con arrastre/flechas como entrada humana** sigue siendo la vía siguiente
concreta (feedback visual; la que sí jugó en mm3 según el registro).
Propuesta COMPATIBILIDAD: Interactúa mm3freeipad «acelerómetro al
delegado registrado ✓ (D6); salida del spawn ✓ solo con `IOS_RELOJ_MS=50`
(D10); puerta 1 no alcanzada (D11): confinamiento en la cuenca del spawn
a 1.5B pasos, dist. mín. 2D calculada 128.30 contra (137,37); vía
siguiente: UI web humana». Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.003s` / `ok nucleo/maquina 0.055s` (2026-12-10). Sin
cambios de código en D11 (solo este handoff); manic2free no reverificado
por no tocar el HLE en esta tarea.

## Entrega D13-DOSIS-LARGA (2026-12-10) — dosis larga invalidada por contención del CDP; sin movimiento en la evidencia válida

Veredicto: **fracaso honesto — ninguna corrida larga limpia completada en
esta sesión** por contención del CDP 9222 compartido (dos intentos
invalidados con checkpoints literales); la evidencia válida previa (D12,
corrida 1: +23.3M pasos por eventos, bola idéntica en el spawn) se
mantiene como única medida limpia de dosis web. Sin tocar estado del
emulador: solo eventos CDP sobre la UI. Script extendido en esta rama
con modo `larga` (eventos espaciados 100ms sin ráfaga + checkpoints por
tramo + guarda de interferencia por retroceso de pasos o cambio de
objeto de la bola). Salidas en `~/Develop/.tmp/cdp-entrada-larga{,2}.json`,
capturas `~/Develop/.tmp/cdp-entrada-larga{,2}.png`.

Comando: `node scripts/cdp-entrada-check.mjs http://127.0.0.1:8766/
<ruta-png> larga` (serializado; sin lanzar otro navegador).

Secuencia larga: arrastre1 x1500 espaciado 100ms hacia el borde derecho
(checkpoint cada 300), giro derecha 30s, arrastre2 x1000 espaciado 100ms
(checkpoint cada 250). Dosis teórica si ningún evento se pierde:
1500×50000 + 300×50000 (giro) + 1000×50000 ≈ 140M pasos atribuibles.

### Intentos (en serie)

- **Intento 1 (invalidado):** checkpoints `arrastre1@300/@600/@900` con
  pasos 19000416 y loc de spawn; en `@1200` los pasos retroceden a
  13080362 y la bola pasa al objeto `13602224` en
  `(6.4483414,-0.036673766,6.839843)` — la página del target compartido
  fue recargada por otro frente a manic2free por defecto a mitad de
  secuencia (la captura final muestra esa otra sesión). El
  `movio=true` de esa corrida es falso positivo por cambio de app/sesión,
  no movimiento atribuible a la entrada.
- **Intento 2 (invalidado, con la guarda nueva):** `interferido=true`;
  checkpoints `arrastre1@300…@1500` y `tras-arrastre1` congelados en
  pasos=19000416 con loc de spawn (los pasos dejaron de avanzar durante
  el arrastre: el handler no ejecutó lotes —contención/coalescencia no
  acotada en esta corrida—); en `tras-giro` los pasos caen a 10080367 y
  la bola vuelve a ser la de manic2free `(6.4483414,-0.036673766,6.839843)`
  en `arrastre2@250` en adelante: recarga externa de nuevo.
- **Evidencia válida que queda:** la corrida 1 de D12 (dosis corta
  espaciada): +23.3M pasos por eventos, loc idéntica en spawn,
  `interferido=false` — y la corrida limpia del crítico en D12 (+44.0M,
  loc idéntica). Ninguna dosis web medida saca la bola del spawn; la
  magnitud entregada por dosis sigue variable por carga/coalescencia
  (D12: varianza ~15×), y en los intentos D13 el propio 9222 compartido
  impidió completar una dosis larga limpia.

### Clasificación y siguiente vía

Bloqueo de **contención del CDP compartido** para la evidencia (no del
control en sí): hacen falta dos reintentos largos en una ventana con el
9222 serializado de verdad por el orquestador; el script ya detecta y
descarta la interferencia (retroceso de pasos o cambio de objeto), así
que la próxima corrida larga limpia será interpretable sin ambigüedad.
Puerta 1 sigue sin alcanzarse (D11). Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.002s` / `ok nucleo/maquina 0.119s` (2026-12-10). Sin
cambios en `web/` ni en el motor (solo `scripts/` + este handoff).

## Entrega D12-ENTRADA-UI-WEB (2026-12-10) — entrada humana despachada; la bola no sale del spawn en web

Veredicto: **entrada humana verificable despachada, bola sin movimiento**
(en ninguna corrida válida sale del spawn). Bloqueo clasificado: el
tiempo de dispositivo que la UI entrega por evento (reloj por cuadros,
dispatcher serializado) no basta para el cuenco del spawn —el mismo
bloqueo de D9 en el arnés—. La magnitud entregada por dosis es
**variable** según la carga/coalescencia del navegador compartido (la
crítica obtuvo +44,0M pasos a igual dosis larga con `interferido=false`
frente a +2,88M en mi corrida 4: varianza ~15×; el lote fijo por cuadro
no quedó verificado). Sin tocar estado del emulador: solo eventos CDP
`Input.dispatchMouseEvent` sobre el canvas y el botón de giro, como un
humano. Script nuevo en esta rama: `scripts/cdp-entrada-check.mjs`
(mide `met-bola`/`motor.bola()` antes/después, detecta interferencia del
CDP compartido si los pasos retroceden, y guarda captura PNG).

Comando: `node scripts/cdp-entrada-check.mjs http://127.0.0.1:8766/
<ruta-png>` (serializado en el 9222 compartido; sin lanzar otro navegador).

Secuencia documentada por corrida: arrastre en `#phone-frame` al 97% del
ancho (inclinación hasta el borde, `web/arranque.js:705-794`: cada move
inclina y ejecuta 50000 pasos), giro derecha sostenido (`web/arranque.js:965-984`:
inclinar ±4.9 + ejecutar cada 100ms), segundo arrastre. No hay superficie
de teclado para inclinar en la UI actual (las flechas de `web/app.js`
navegan pestañas): la entrada es puntero/giro, como en el uso humano.

### Evidencia (corridas en serie sobre el 9222 compartido)

- Corrida 1 (dosis corta, válida): `movio=false`, captura legible
  `/data/home/Develop/.tmp/cdp-entrada-captura.png` (página completa
  1400×1000, escena en spawn). Antes `bola={x:-8.276,y:-8.658,z:13.344001}`,
  `pixeles=57941`, `pasos=18000416`; después **misma loc**, `pasos=41306560`
  (+23.3M pasos atribuibles a los lotes de los eventos, con
  `toquesUIKit=true`); `acelX/Y=0` al final por diseño («soltar» pone
  `inclinar(0,0)`, `web/arranque.js:804`).
- Corrida 2 (dosis larga): invalidada por **interferencia del CDP
  compartido** (otro frente navegó el mismo target a su página C2 a mitad
  de secuencia; métricas «después» nulas) — detectada por el propio script
  tras añadir la guarda `interferido`. No se usa como evidencia.
- Corrida 3: mismo secuestro (pasos retroceden 19.0M→1.08M al recargar
  otro frente la página): descartada, no es movimiento de la bola.
- Corrida 4 (limpia, dosis larga 1200+600 moves + giro 20s):
  `interferido=false`, `movio=false`; pasos 18000416→20880368 (+2.88M en
  esta corrida), loc idéntica `(-8.276,-8.658,13.344)`. Captura:
  `/data/home/Develop/.tmp/cdp-entrada-captura4.png`. La crítica repitió
  la misma dosis larga obteniendo **+44,0M pasos** con `interferido=false`
  y la misma loc idéntica: la magnitud entregada es variable por
  carga/coalescencia (varianza ~15× entre corridas iguales) y el lote
  fijo por cuadro no quedó verificado — no se afirma una cifra estable
  de cuadros/segundos.

Es decir: la UI **sí** entrega la entrada al motor (los pasos avanzan por
los lotes del handler y `entrada.toquesUIKit=true` en todas las corridas
válidas, incluida la limpia del crítico), pero en el régimen web
(20ms/cuadro) la dosis de dispositivo entregada en esta ventana —variable
según carga/coalescencia, no una estimación fija— no saca la bola del
cuenco, igual que en D9/D10 sin reloj por ms. Conclusión cualitativa
intacta y confirmada por la corrida limpia del crítico: la UI entrega, la
bola no sale del spawn en esta ventana. No se tocó `web/` (la superficie de
entrada existe: arrastre + giro; no falta nada que proponer).

### No regresión

`cdp-web-check` en corrida limpia sin mi entrada: `ok:true`,
`trama=567405AB997D13CF` canónica, `exit=0` (salida en
`~/Develop/.tmp/cdp-web-check-d12.json`). El script de entrada no altera
el check canónico (navega y recarga él mismo al empezar).

### Propuesta COMPATIBILIDAD y siguiente vía

mm3freeipad Interactúa: «acelerómetro al delegado registrado ✓ (D6);
salida del spawn ✓ solo con `IOS_RELOJ_MS=50` en arnés (D10, 58M pasos);
entrada humana web despachada y medida ✓ pero sin movimiento (D12):
bloqueo por dosis/tiempo de dispositivo entregado (variable por
carga/coalescencia del navegador; la UI entrega, la bola no sale del
spawn en esta ventana);
siguiente vía: arrastre humano sostenido con esperas entre eventos
(sin ráfaga) hasta ≈4s de dispositivo, o exponer el reloj por ms en la
UI web». Puerta 1 sigue sin alcanzarse (D11). Gate:
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.002s` / `ok nucleo/maquina 0.195s` (2026-12-10,
re-ejecución tras el retoque de la crítica). Sin
cambios en `web/` ni en el motor (solo `scripts/` + este handoff).
por no tocar el HLE en esta tarea.

## Entrega D14-GUARDA-Y-RECORRIDA (2026-12-10) — guarda endurecida; PARADA antes de la dosis larga

**Listo para ventana serializada.** No se ejecutó el modo larga ni se
navegó el 9222 en esta tarea: la re-corrida serializada la lanza el
orquestador en ventana exclusiva de CDP.

Hueco corregido en `scripts/cdp-entrada-check.mjs`: la guarda anterior
solo comparaba `antes→despues` el `obj` y los pasos entre hitos
consecutivos sueltos, así que una recarga transitoria que volvía a la app
original con pasos ya superados pasaba inadvertida. Ahora la detección
es una función pura, `detectarInterferencia(antes, hitos, despues)`, que
recorre la secuencia completa `[antes, …hitos, despues]` y marca
interferencia si el `obj` de la bola cambia entre muestras consecutivas
(ántes→hito1, hito→hito, último hito→después) o si los pasos retroceden
en cualquier tramo consecutivo; sin registro (`despues` nulo) también
marca. En modo corto (sin hitos) la secuencia es `[antes, despues]` y el
comportamiento es el de D12.

Verificación sin navegar (`node scripts/cdp-entrada-check.mjs
--selftest`, exit 0, `ok:true`, 7/7 casos): `limpio`→false,
`obj-a-mitad-temporal`→true, `retroceso-pasos`→true,
`retroceso-antes-a-hito1`→true, `obj-cambia-y-no-vuelve`→true,
`despues-nulo`→true, `sin-hitos-limpio`→false. Gate:
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.002s` / `ok nucleo/maquina 0.309s` (2026-12-10).
Sin cambios en `web/` ni en el motor (solo `scripts/` + este handoff).

## Entrega D15-DOSIS-50MS (2026-12-10) — modo larga50 listo; corrida invalidada por contención del CDP

Veredicto: **sin corrida larga válida en esta sesión — bloqueo por
contención del CDP compartido, declarado sin usarla como evidencia**. El
script queda extendido y listo para la ventana realmente serializada.

Script: nuevo modo `larga50` en `scripts/cdp-entrada-check.mjs` (sin
tocar `web/` ni el motor): eventos espaciados 150ms en arrastre1 x1800,
giro sostenido 30s y arrastre2 x1200, con checkpoints de
loc/pasos por tramo (cada 300/250 moves y al salir de cada segmento) y la
guarda de interferencia de D14 (obj entre muestras consecutivas +
retroceso de pasos). Dosis teórica sin coalescencia: ~165M pasos
atribuibles. `node --check` limpio y `--selftest` en verde (7/7).

Corrida ejecutada (`node scripts/cdp-entrada-check.mjs
http://127.0.0.1:8766/ /data/home/Develop/.tmp/cdp-entrada-larga50.png
larga50`, serie): `interferido=true`, `movio=false`. Checkpoints
literales: `arrastre1@300/@600/@900` en pasos=19000416 con la bola en el
spawn `(-8.276,-8.658,13.344001)` (solo +3.0M atribuibles en los primeros
300 moves: el handler no ejecutó lote por move en esta corrida
contendida); en `@1200` los pasos retroceden a 13080362 y la bola pasa al
objeto de manic2free `(6.4483414,-0.036673766,6.839843)` —recarga externa
del target compartido a mitad de secuencia—; desde `@1800` las métricas
son nulas (motor ausente en la página). Salida completa en
`~/Develop/.tmp/cdp-entrada-larga50.json`, captura en
`~/Develop/.tmp/cdp-entrada-larga50.png`. **Corrida invalidada: no se usa
como evidencia de movimiento ni de dosis.**

Contexto que se mantiene: la re-corrida serializada del orquestador
(D14, ventana exclusiva) entregó +69,2M pasos a reloj 20ms con
`interferido=false` y la bola sin salir del spawn (captura
`~/Develop/.tmp/d14-larga.png`, verificada: escena de intro en spawn a
85.2M pasos); D10 salió del cuenco a 58–62M pasos con reloj 50ms en el
arnés nativo. La dosis larga espaciada queda preparada para repetirse
cuando la ventana de CDP esté realmente libre de otros frentes; hasta
entonces «Interactiva» en web sigue sin demostrarse por esta vía.

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.003s` / `ok nucleo/maquina 0.204s` (2026-12-10,
re-ejecución tras el retoque de la crítica). Sin
cambios en `web/` ni en el motor (solo `scripts/` + este handoff).

Correcciones de la crítica D15 (solo texto/lógica de guarda, sin ejecutar
la dosis larga): (1) la etiqueta de eventos del arrastre ahora dice
«espaciados 150ms» en modo `larga50` y «100ms» en `larga` (ternario según
modo; antes decía 100ms también en larga50). (2) `detectarInterferencia`
ahora marca también si **cualquier** muestra intermedia es nula
(`antes`/hito/`despues` sin bola): antes los hitos nulos se filtraban y
no contaban. Verificado sin navegar con el `--selftest` del script
(8/8, exit 0): los 7 casos previos más `hito-nulo-intermedio`
([obj1, null, obj1] → interferido=true).

## Entrega D16-DIAG-NULOS (2026-12-10) — los nulos son navegación externa del target; script endurecido

Veredicto: **causa clasificada — recarga/navegación externa del target
compartido (hipótesis b), no handler colgado ni excepción JS**. Con el
script corregido (attach por origen), las corridas cortas completan
limpias con `interferido=false`. Sin tocar `web/` ni el motor; la dosis
larga sigue sin ejecutarse (la lanza el orquestador en ventana
serializada, script ya listo).

Evidencia:
- La captura final de la re-corrida del orquestador
  (`~/Develop/.tmp/d15-larga50.png`, verificada visualmente) muestra la
  página **C2 del frente C** (resultados WebGL), no la UI 8766: el target
  fue navegado fuera del emulador a mitad de secuencia, y desde ahí
  `NucleoMotor` no existe → todas las métricas null (la guarda de D15 los
  marcó correctamente como interferencia).
- `GET 9222/json/list` en esta sesión: dos targets `page` (8766 emulador
  y 8769 C2). El script adjuntaba al **primer** `page` de la lista y
  navegaba ese target a 8766: dos frentes peleando por el mismo target
  se roban la página mutuamente en cuanto uno navega.
- Corrida corta de diagnóstico con el script anterior (en serie):
  `interferido=false`, métricas vivas antes/después (`pasos`
  16000416→60037670, +44.0M atribuibles), bola en el spawn
  `(-8.276,-8.658,13.344001)` sin moverse. Quedan refutadas (a) handler
  de inclinación colgado por la ráfaga/espaciado y (c) excepción JS /
  crash del renderer durante el arrastre: con el target estable en 8766
  el motor responde en cada checkpoint (salida en
  `~/Develop/.tmp/cdp-diag-corta.json`).

Corrección del script (`scripts/cdp-entrada-check.mjs`, único cambio de
código de esta tarea): el attach selecciona el target cuyo `url` empieza
por nuestro origen (8766) y, si no existe, **crea uno dedicado** vía
`/json/new` (PUT) en vez de robar el primer `page`; además cada lectura
de métricas incluye `href` para que una navegación externa quede visible
en la evidencia. `--selftest` sigue en verde (8/8, sin navegar) tras el
cambio y `node --check` exit 0.

Re-verificación post-fix (corrida corta, en serie): `interferido=false`,
`antes.href=http://127.0.0.1:8766/` pasos=16000416, `despues.href`
idéntico en 8766 pasos=60009359 (+44.0M atribuibles, mismo orden que la
corrida limpia del crítico en D12), bola sin moverse del spawn
(`movio=false`). Captura: `~/Develop/.tmp/cdp-diag-corta2.png`.

Siguiente vía: re-correr `larga50` en ventana serializada real (con el
attach por origen, un robo de target ajeno ya no produce nulos silenciosos:
o se adjunta el 8766 correcto o se crea uno dedicado, y cualquier
navegación externa posterior queda registrada por `href`/guarda). Gate:
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
→ `ok nucleo/loader 0.003s` / `ok nucleo/maquina 0.384s` (2026-12-10,
re-ejecución tras el retoque de la crítica). Sin
cambios en `web/` ni en el motor (solo `scripts/` + este handoff).

Correcciones de la crítica D16 (solo script, sin navegar): (1) la
selección de target usa ahora igualdad de origen real
(`new URL(t.url).origin === origen`, con try/catch) vía la función pura
`mismoOrigen`, en vez de `startsWith` sin frontera —que aceptaba
`http://127.0.0.1:8766@evil.example/x` y `…:87660/x` siendo orígenes
distintos—; casos `host-trampa-arroba`→false y `puerto-87660`→false en
el selftest, junto a exacto/path/query→true y URL inválida→false.
(2) Cada checkpoint conserva `href` (antes `checkpoint()` lo descartaba),
para que una navegación externa intermedia quede visible por tramo.
Verificado sin navegar: `node --check` exit 0 y `--selftest` 8/8 guardas
+ 6/6 orígenes, `ok:true`.

## Entrega D17-BOLA-INMOVIL-LARGA (2026-12-11) — lectura y handler refutados; entrega accel web y gesto durante la carga reparados; la bola sigue en el cuenco (régimen D9)

Veredicto por hipótesis (tabla literal abajo): **H1 (lectura) refutada,
H2 (handler JS→Go) refutada, H2b (entrega Go→app del callback de
acelerómetro) confirmada como defecto web y reparada, H3 (estado/régimen
de la app) confirmada como causa restante de la bola inmóvil, anomalía A
confirmada (mecanismo `motorOcupado` de `dibujarIPA`) y reparada.**
`movio=false` en todas las corridas sonda: no se afirma jugabilidad por
pasos ejecutados. Sin forzar `_unlockall_levels`, teletransportes ni
inyección de estado (solo eventos CDP/UI y lecturas vía
`motor.memoria`/`leerSimbolo`/`acel`/`fisica`).

Declaraciones de método:

- Servido desde este worktree en puerto propio **8771**
  (`scripts/servir.py 8771`, nunca el 8766); CDP 9222 en exclusiva.
  El worktree no tenía `web/ipa-ref/` (gitignored): se enlazó en local
  al del repo principal solo para servir (`ln -s`, retirado al cerrar;
  nunca a git).
- Estrategia sobre script propio: se portó **solo** el timeout de 60 s de
  `send()` desde main (`scripts/cdp-entrada-check.mjs`, cuelgue de
  larga50c) y se añadió el modo `sonda17` (muestreo **durante** los moves:
  `entrada`, contadores del handler envueltos sobre
  `motor.inclinar/ejecutar/ejecutarIPA/tocar`, contadores HLE de
  `motor.acel()`, loc fresca re-derivada sin caché vía `memoria()`,
  símbolos de estado vía `leerSimbolo`). Dosis sonda17: arrastre1 ×600
  moves @150 ms (muestra cada 10), giro 8 s (muestra cada 2 s), arrastre2
  ×250 @150 ms (muestra cada 25); misma geometría que larga50.
- Comandos (workdir `IOS-wt/compatibility`):
  `node scripts/cdp-entrada-check.mjs http://127.0.0.1:8771/ /data/home/Develop/.tmp/d17-sonda{2,3,4}.png sonda17`
  (salidas `~/Develop/.tmp/d17-sonda{2,3,4}.json`, exit=1 por `movio=false`)
  y experimento A en dos fases (antes/después del arreglo de
  `arranque.js`): `node /data/home/Develop/.tmp/d17-aexp.mjs` y
  `d17-aexp2.mjs` contra el target 8771 (salidas
  `~/Develop/.tmp/d17-aexp{1,2}.json`).

### Tabla por hipótesis (cifras literales de las salidas citadas)

| Hipótesis | Evidencia ejecutada | Veredicto |
| --- | --- | --- |
| H1 lectura: `bola()` devuelve loc/obj fijo que la física no actualiza | En sonda3+sonda4 (75 muestras c/u, 150 en total) la loc **fresca** —re-derivada en cada muestra como `Leer32(obj+0x10C)` → `Leer32(tr)`, sin la caché `bolaLoc`— coincide con la caché en las 150/150: `locF=4211968` único, `xyz` único `(-8.276,-8.658,13.344)` (bits float idénticos), `obj=4143888` único. Alcance por sonda (corrección de la condición 2 del crítico): sonda2 fue la primera versión de la sonda y **no** contiene `locF` (0/75: guardaba `tr=4210992` constante y leía los floats en `tr` sin desreferenciar a `loc`, `xyz≈5e-39` = punteros-como-float; no se usa para H1). sonda3 ya trae la doble indirección y sonda4 es sonda3 tras el arreglo H2b. `px=767,py=1023` también idénticos porque son proyección de esa misma loc. | **Refutada.** La lectura es fiel: el vector loc del objeto Sphere003 está realmente en el spawn; no hay puntero caché obsoleto (si lo hubiera, fresca y caché discreparían). |
| H2 handler JS: el tilt del arrastre no llega al HLE durante el arrastre | Contadores envueltos durante arrastre1 (sonda2/3/4): `pmMarco=pmVentana` = nº moves (600/600), `inclinar` = moves+1 (601; el +1 es el pointerdown), `ejecutar` con delta exacto de 50000 pasos/move (p. ej. pasos 20656434@10 → +500000 por cada 10 moves), `tocar=1` en el pointerdown, `pu/pc/blur=0` durante el arrastre. `entrada` **durante** los moves: `acelX∈[-5.018,4.9]`, `giroX=acelX*0.05≠0` (en los hitos @300/@600: `-1.529`/`-5.018`); los ceros de antes/después son el `inclinar(0,0)` de `soltar` al soltar (`web/arranque.js:804`), ya documentado. | **Refutada** en su tramo JS→campos Go. (Observación no tocada en D17: por el letterbox de `coordsPuntero` (`web/arranque.js:690-703`) el `gx` del arrastre a la derecha cruza cero ~move170 y llega a -5.0; el tilt entregado no es monótono, pero su magnitud es ≠0 y el giro el botón entrega +4.9 sostenido sin mover la bola tampoco.) |
| H2b entrega Go→app: el callback `accelerometer:didAccelerate:` se entrega durante la partida web | `motor.acel()` (EventosAcel, EventosBucle, giro=TorquesGyro, cuadros) por muestra. **Antes del arreglo** (sonda2/3): `EventosAcel=0` en 75/75 muestras de cada una pese a ~48M pasos con tilt≠0 (la rama de `Paso` que entrega está gateada por `acelHLE`, que nace de `IOS_ACEL_HLE` ausente en wasm; la vía de frontera `timerFrontera` apenas se visita durante la partida, `maquina/maquina.go:981`). El par de giroscopio sí se aplicaba (`TorquesGyro` 0→11674; la velocidad del cuerpo responde en cada muestra). **Tras el arreglo** (sonda4): `EventosAcel` 7@arrastre1:10 → 53@600 → 84 al final, entregando durante los arrastres. | **Confirmada como defecto web y reparada en general:** setter `maquina.ActivarAcelerometroHLE()` (`maquina/dyld.go`, equivalente a `IOS_ACEL_HLE=1`) activado desde `cmd/engine/main.go` (`prepararPartida`, `jugar`, y tras `cargarIPA`) **solo si `EsBuildIPad()`** — la build anterior conserva el acelerómetro apagado de su cuadro canónico; y (condición 1 del crítico, abajo) `Maquina.AplicarAcelerometroPorBuild()` deja el estado según la build cargada ahora en los tres puntos, para que no quede pegajoso entre cargas en la misma sesión. Test rojo→verde `TestAcelerometroHLEEntregaEnPaso` (`maquina/maquina_test.go`): rojo literal `undefined: ActivarAcelerometroHLE` / `FAIL [build failed]`; verde `ok nucleo/maquina 0.003s`. `web/sonda.wasm` reconstruido con `scripts/build.sh js`. |
| H3 app: Marble está en un estado insensible al tilt aunque ejecute pasos | Tras reparar H2b, sonda4 sigue con la loc fresca en el spawn en 75/75 muestras (~46M pasos atribuibles: arrastre1 600×50k + giro + arrastre2 250×50k), con: `_paused=0`, `_level_loaded=1`, `_use_thumb_pad=0` (modo acelerómetro, no thumb-pad), `_currentlevel`/`_the_ball`/`_sio2` punteros estables, `_level_time` 0→1 a mitad de corrida, `terminada=False` siempre, 64 PC distintos (la app ejecuta código variado, no está enganchada), `EventosAcel=84` entregados con el tilt vigente, `TorquesGyro=11232` y velocidad del cuerpo cambiante en cada muestra (\|v\| máx. 96.9 tras el arreglo; 362 antes, con explosión entre los moves 390–420 de sonda2). La trama permanece constante (`AAC203B22ECEFCC1`, 57941 px) y `cuadros` avanza 5→85: ~700k pasos/cuadro a `msPorCuadro=20` por defecto en web (sin `IOS_RELOJ_MS`), frente a ~23k/cuadro del arnés. | **Confirmada como causa restante — bloqueo de control familia D7–D11, sub-tipo régimen D9:** con la entrega ya reparada, la bola no sale del cuenco del spawn en el régimen web de 20 ms/cuadro, igual que D9 en el arnés (100M pasos, 1 loc) y en contraposición a D10 (50 ms/cuadro: salida del spawn a 58–62M sin teletransporte). No es un defecto de lectura ni de handler: es la física/tiempo de dispositivo que la app integra por cuadro. **Siguiente vía concreta (no forzada aquí):** exponer en web el reloj de 50 ms/cuadro equivalente a `IOS_RELOJ_MS=50` (setter en `maquina` activado solo para build iPad, como el de H2b) y re-medir con la misma tabla sonda17; cambia el régimen, así que queda como decisión de integración, no de este arreglo. |
| Anomalía A: el arrastre 1 deja de ejecutar lotes y el 2 ejecuta 50000/move exactos | Experimento A fase 1 (antes del arreglo, sobre página viva con la sonda instalada): se pulsa `btn-dibujar-ipa` (UI real; `motorOcupado=true` durante sus 20 lotes con yields rAF) y se despacha pointerdown+8 moves: los eventos **llegan** al canvas (`pdMarco+1`, `pmMarco+8`) pero `inclinar+0`, `tocar+0`, `ejecutar+0`; al terminar `dibujarIPA`, moves sin nuevo pointerdown siguen a +0. Fase 2 (tras el arreglo): durante `dibujarIPA`, `inclinar+9` con `entrada.acelX=3.64` vigente y `ejecutar/tocar+0` diferidos hasta liberarse. Esto reproduce el patrón de larga50d: el pointerdown de arrastre1 cayó dentro de la ventana de carga (`motorOcupado`, `web/arranque.js:643`) y se descartó entero; `tocando` nunca se puso, así que los 1500 moves siguientes no ejecutaron lote (los pasos solo avanzaron por los lotes de la propia carga: en larga50d y en sonda2/3 el valor congelado es el mismo `19000416` = pasos pre-arrastre1). El giro avanzó porque su timer no consulta `tocando` ni `motorOcupado`; el arrastre2, porque su pointerdown ya encontró el motor libre. En sonda2/3/4 el pointerdown cayó tras la carga (la instalación de la sonda da margen) y no hubo congelamiento: 50000/move exactos en todo el arrastre1. | **Confirmada (mecanismo) y reparada en general:** en `web/arranque.js` el `pointerdown` ya registra el gesto (`tocando=true`) y entrega la inclinación aunque el motor esté ocupado, y el `pointermove` inclina siempre; solo se difieren `tocar`/`entrarEnPartida`/`ejecutar` mientras `motorOcupado` (sin reentrar ejecución síncrona). Verificado con el experimento A fase 2 (salida anterior). |

### Verificación de esta entrega

- Tests Go: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader`
  → `ok nucleo/maquina 0.059s` / `ok nucleo/loader 0.003s` (2026-12-11;
  el test nuevo rojo→verde consta en la fila H2b).
- Script: `node --check scripts/cdp-entrada-check.mjs` exit 0 y
  `--selftest` `ok:true` (sin navegar).
- Gate CDP canónico sobre este worktree (puerto 8771, carga por defecto
  manic2free): `node scripts/cdp-check.mjs http://127.0.0.1:8771/` →
  exit 0, `"ok": true`, `"errores": []` (el arreglo accel está gateado a
  la build iPad; la trama canónica de la build anterior no cambia).
- Sonda post-arreglo (sonda4): `interferido=false`, `movio=false`, bola
  en el spawn `(-8.276,-8.658,13.344001)` en las 75 muestras frescas;
  captura `~/Develop/.tmp/d17-sonda4.png`.

Propuesta COMPATIBILIDAD: mm3freeipad Interactúa: «acelerómetro al
delegado registrado ✓ también en web (D17: antes EventosAcel=0 en 48M
pasos; reparado y medido 0→84); arrastre durante la carga ya no se
pierde (D17/A); salida del spawn sigue sin demostrarse en web: régimen
20 ms/cuadro = D9 (loc fresca = caché en 150/150 muestras sonda3+sonda4, nivel cargado y
sin pausa); siguiente vía: reloj 50 ms/cuadro en web para build iPad y
re-medida con sonda17». Sin cambios en el HLE de servicios; manic2free
conserva su gate canónico en verde.

### Condiciones del crítico D17 (2026-12-11) — fuga de estado entre cargas, conteos y hold-through

1. **Fuga de estado global entre cargas (reparada en general).**
   `ActivarAcelerometroHLE()` solo ponía `acelHLE=true`: cargar un build
   iPad y luego uno no-iPad en la misma sesión dejaba los callbacks
   activos para el segundo, contra la intención «solo iPad». Arreglo:
   `Maquina.AplicarAcelerometroPorBuild()` (`maquina/dyld.go`) fija el
   estado según la build cargada ahora (activa en iPad, desactiva en el
   resto) y los tres puntos de decisión del engine (`cargarIPA` tras la
   carga, `prepararPartida`, `jugar` en `cmd/engine/main.go`) lo invocan
   en vez del condicional solo-activar. Test rojo→verde
   `TestAcelerometroSigueAlBuildCargado` (`maquina/maquina_test.go`):
   rojo literal `mIPad.AplicarAcelerometroPorBuild undefined` /
   `FAIL [build failed]`; verde junto a
   `TestAcelerometroHLEEntregaEnPaso` (`--- PASS` ambos,
   `ok nucleo/maquina 0.003s`): iPad entrega (`EventosAcel>0`) y tras
   cargar el build no-iPad en la misma sesión la entrega queda inactiva
   (`EventosAcel=0`). `web/sonda.wasm` reconstruido.
2. **Conteos de sonda corregidos.** La afirmación H1 decía «75/75 de
   sonda2/3/4», pero sonda2 no contiene `locF` (0/75: primera versión de
   la sonda, `xyz` leída en `tr` sin desreferenciar). Sonda3+sonda4 sí
   dan locF en 150/150. Corregido en la fila H1 y en la propuesta
   COMPATIBILIDAD (150/150 sonda3+sonda4); los contadores JS/HLE de
   sonda2 (envoltorios y `motor.acel()`) sí existían en esa versión y se
   mantienen citados con su alcance. Veredictos H1/H2b/H3 sin cambio.
3. **Hold-through del gesto mantenido durante la carga (probado y
   reparado).** Experimento (`~/Develop/.tmp/d17-aexp3.mjs`, salidas
   `d17-aexp3.json` antes del arreglo y `d17-aexp4.json` después):
   pointerdown durante `dibujarIPA` sin soltar; al liberarse el motor,
   moves con el botón aún pulsado y sin nuevo pointerdown. Antes del
   arreglo: `inclinar+5` durante la carga y `ejecutar+4` tras liberarse,
   pero `tocar+0`/`ejecutarIPA+0` — la entrada en partida y el toque
   inicial diferidos en el pointerdown se perdían hasta el siguiente
   press. Arreglo en `web/arranque.js` (pointermove): si el motor está
   libre y aún no se entró en partida, el primer move completa
   `entrarEnPartida()` + `motor.tocar(p)` diferidos (si el usuario soltó
   antes de liberarse, `tocando=false` y no se entrega nada). Tras el
   arreglo, mismo experimento: `tocar+1`, `ejecutarIPA+1`, `ejecutar+4`,
   `inclinar+4`, `pdMarco+0` (sin nuevo press).
   Gate tras estos cambios:
   `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader`
   y `node scripts/cdp-check.mjs http://127.0.0.1:8771/` en verde
   (salidas literales en la entrega de esta condición).

### Re-crítica D17 (2ª ronda, 2026-12-11) — residual 1b y `jugando` en segunda carga

1. **Residual 1b (rutas `cargar`/`cargarBinario`/`cargarHilo`) reparado.**
   `AplicarAcelerometroPorBuild()` se invocaba solo en la ruta IPA; tras
   cada `Cargar` con éxito en `cargar` y `cargarBinario`
   (`cmd/engine/main.go`) ahora se invoca también, y en `cargarHilo`
   tras `planificador.Cargar` sobre la máquina de ese hilo. Auditoría de
   `cargarHilo` con lectura de código: delega en el mismo
   `Maquina.Cargar` (`maquina/hilos.go:32`) sobre máquinas demo-sized
   del planificador (64 KiB en el engine), que no pueden sostener un
   build IPA distinto del de la ruta `cargarIPA` (que redimensiona la
   memoria a los segmentos); aun así se aplica el estado ahí, porque es
   de sesión y la ruta sí carga imágenes (demos). Test nuevo
   `TestAcelerometroTrasCargaNoIPad` (`maquina/maquina_test.go`): la
   secuencia iPad→demo no-iPad en la misma sesión deja la entrega
   inactiva (`EventosAcel=0`); los tres tests `TestAcelerometro*` en
   verde. El rojo del residual era de código (los bindings `cargar`,
   `cargarBinario` y `cargarHilo` no invocaban el método; solo las
   líneas de la ruta IPA), porque el binding es js/wasm y no compilable
   en nativo — el test ejercita a nivel de máquina la misma secuencia
   que ahora ejecutan los tres bindings. `web/sonda.wasm` reconstruido
   (`scripts/build.sh js`): símbolo presente
   (`strings web/sonda.wasm | grep -c AplicarAcelerometroPorBuild` → 2)
   y servido 200 (`curl http://127.0.0.1:8771/sonda.wasm` →
   `200 6876421` en el servidor del worktree, puerto 8771).
2. **`jugando` sin reset en segunda carga — vía (a) aplicada.** En
   `instalarIPA` (`web/arranque.js:574`) se resetean `jugando=false` y
   `modoPartida=false` (las banderas que fija `entrarEnPartida` al
   entrar) antes de `prepararPartida`/`cargarIPA`, para que en una
   segunda IPA el branch hold-through del pointermove (exige
   `!jugando`) pueda volver a disparar. Experimento repetido en segunda
   carga (`~/Develop/.tmp/d17-aexp5.mjs`, salida `d17-aexp5.json`):
   1ª carga con press normal (`tocar+1`, `ejecIPA+1`, `jugando=true`);
   2ª carga por el icono (pasos reinician a 7.0M en el lote 8); press
   mantenido durante su `dibujarIPA` (`inclinar+5`, `tocar+0` diferido);
   al liberarse, moves sin nuevo press: `tocar+1`, `ejecIPA+1`,
   `ejecutar+4` (`pdMarco+0`): el hold-through dispara también en
   segunda carga — sin el reset, `jugando` seguiría `true` de la primera
   y el branch no entregaría el toque.
