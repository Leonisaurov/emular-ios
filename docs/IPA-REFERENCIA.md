# IPA de referencia: comparación funcional con un binario real

> Fecha: 2026-11-27. Estado: **candidato encontrado y analizado**; el IPA **no**
> se incorpora al repositorio. D3 sigue vigente: esto es una comparación
> estructural, no ejecución de un app de terceros.

## 1. Por qué este documento

El loader del proyecto (`loader/macho.go`, `loader/ipa.go`) se había validado
solo contra demos generadas por `cmd/genbin`. Para comprobar si esos supuestos
servían con un IPA auténtico se buscó en internet un paquete **sin DRM, de 32
bits y obtenible legalmente**, y se sometió a los lectores reales del proyecto.
La comparación encontró tres diferencias de formato que ya están corregidas en
el código (§4).

## 2. Candidato encontrado

| Campo | Valor |
| --- | --- |
| Origen | `https://github.com/nothinglabs/ios_legacy` |
| Autor | Rich Olson (NothingLabs / SpamButcher) |
| Carpeta analizada | `from_developer/` — el README la describe como IPA que nunca estuvieron cifrados |
| Fichero analizado | `manic2free.ipa` (3,7 MiB) |
| Otros ficheros de la carpeta | `manic2free.ipa`, `manic3free.ipa`, `manic3pay.ipa`, `mm2free.ipa`, `mm2ipad.ipa`, `mm2paid.ipa`, `mm3ipadfree.ipa`, `mm3ipadpay.ipa` |
| Fecha de consulta | 2026-11-27 |
| Licencia | **No explícita**. El README dice: «Made available by Author for personal or archival purposes (not for commercial distribution)». No hay fichero `LICENSE` en el repositorio. |

Consecuencia según [`LEGAL.md`](LEGAL.md) §7 y §8: se permite el análisis local
y la cita de la URL, pero **no se copia el binario al repo, no se redistribuye y
no se usa como demos ni como fixture de tests**. Los tests nuevos usan bytes
sintéticos propios (§4). Si en el futuro se quiere distribuir, hace falta
permiso explícito del autor y registro de la licencia.

Comando de descarga (directorio temporal, fuera del repo):

```
curl -L --fail --silent --show-error -o ~/Develop/.tmp/ipa-ref-XXXXXX/manic2free.ipa \
  https://raw.githubusercontent.com/nothinglabs/ios_legacy/main/from_developer/manic2free.ipa
```

## 3. Evidencia obtenida

### 3.1 Contenedor ZIP

`unzip -l manic2free.ipa` → `35 entradas`. Las relevantes:

```
Payload/marble3free.app/Info.plist
Payload/marble3free.app/marble3free                     2653904 bytes
Payload/marble3free.app/embedded.mobileprovision           7043 bytes
Payload/marble3free.app/_CodeSignature/CodeResources        2563 bytes
Payload/marble3free.app/MainWindow.nib                      1816 bytes
Payload/marble3free.app/level0.sio2 ... level8.sio2
Payload/marble3free.app/sio2.module                       102841 bytes
Payload/marble3free.app/song1.ogg ... song4.ogg
```

El lector de IPA del proyecto ya lista los 32 recursos del bundle y interpreta
el `Info.plist` binario sin dependencias (`parsearBPlist`):

```
bundle=marble3free ejecutable=Payload/marble3free.app/marble3free arquitectura=armv7 archivos=35 recursos=32
info CFBundleIdentifier=com.spambutcher.marble3free
info CFBundleExecutable=marble3free
info CFBundleVersion=1.3
info DTSDKName=iphoneos4.2
```

`Info.plist`: `CFBundleIdentifier = com.spambutcher.marble3free`,
`CFBundleExecutable = marble3free`, `CFBundleVersion = 1.3`,
`MinimumOSVersion = 3.0`, `UIDeviceFamily = [1]`. El bundle se llama
`marble3free.app`, aunque el fichero se llame `manic2free.ipa`: el nombre del
ZIP no determina el bundle, lo determina `Payload/*.app`.

### 3.2 Ejecutable FAT

`magic = 0xBEBAFECA` leído little-endian (= `0xCAFEBABE` big-endian), cabecera
**FAT/universal con 2 arquitecturas**:

```
[0] cputype=12 cpusubtype=0x6 (armv6) offset=4096    size=1322688 align=2^12
[1] cputype=12 cpusubtype=0x9 (armv7) offset=1327104 size=1326800 align=2^12
```

### 3.3 Slice armv7 (extraído para el análisis)

```
magic del slice = 0xFEEDFACE
cputype=12 cpusubtype=0x9 filetype=2 ncmds=22 sizeofcmds=2988 flags=0x10085
segmentos LC_SEGMENT:
  __PAGEZERO   vmaddr=0x00000000 vmsize=4096   fileoff=0      filesize=0
  __TEXT       vmaddr=0x00001000 vmsize=704512 fileoff=0      filesize=704512
  __DATA       vmaddr=0x000AD000 vmsize=73728  fileoff=704512 filesize=69632
  __LINKEDIT   vmaddr=0x000BF000 vmsize=552960 fileoff=774144 filesize=552656
LC_UNIXTHREAD: flavor=1 count=17 words=[... 0x471C 0x0]   (pc = 0x471C)
LC_SYMTAB: symoff=774144 nsyms=16084 stroff=971788 strsize=342732
LC_ENCRYPTION_INFO: cryptid=0  →  SIN cifrar (no FairPlay)
dylibs (11):
  /System/Library/Frameworks/Foundation.framework/Foundation
  /System/Library/Frameworks/UIKit.framework/UIKit
  /System/Library/Frameworks/OpenGLES.framework/OpenGLES
  /System/Library/Frameworks/QuartzCore.framework/QuartzCore
  /System/Library/Frameworks/OpenAL.framework/OpenAL
  /System/Library/Frameworks/CoreGraphics.framework/CoreGraphics
  /usr/lib/libstdc++.6.dylib
  /usr/lib/libgcc_s.1.dylib
  /usr/lib/libSystem.B.dylib
  /usr/lib/libobjc.A.dylib
  /System/Library/Frameworks/CoreFoundation.framework/CoreFoundation
```

`cryptid=0` confirma que es un IPA **sin DRM**. `LC_UNIXTHREAD` (y no
`LC_MAIN`) es la forma de indicar el punto de entrada en ejecutables anteriores
a iOS 5.

### 3.4 Lectura con el loader del proyecto

Sonda temporal que importa `nucleo/loader` (fuera del repo, con `replace` al
directorio del proyecto). Antes de los arreglos:

```
EsMachO: true
LeerMachO: ERROR: mach-o: cabecera o magic no válido: magic 0xFEEDFACE (sólo little-endian)
```

Después de los arreglos, sobre el **IPA completo** (ZIP + FAT + slice armv7):

```
LeerIPA: OK bundle=marble3free ejecutable=Payload/marble3free.app/marble3free arquitectura="armv7" archivos=35
EsMachO: true
LeerMachO: OK cputype=12 filetype=2 entradas=18204 ordenes=22
segmentos=4 simbolos=3355 indefinidos=214 dependencias=11
  dylib: /System/Library/Frameworks/Foundation.framework/Foundation
  dylib: /System/Library/Frameworks/UIKit.framework/UIKit
  dylib: /System/Library/Frameworks/OpenGLES.framework/OpenGLES
  dylib: /System/Library/Frameworks/QuartzCore.framework/QuartzCore
  dylib: /System/Library/Frameworks/OpenAL.framework/OpenAL
  dylib: /System/Library/Frameworks/CoreGraphics.framework/CoreGraphics
  dylib: /usr/lib/libstdc++.6.dylib
  dylib: /usr/lib/libgcc_s.1.dylib
  dylib: /usr/lib/libSystem.B.dylib
  dylib: /usr/lib/libobjc.A.dylib
  dylib: /System/Library/Frameworks/CoreFoundation.framework/CoreFoundation
```

`entradas=18204` es `0x471C`, el pc leído de `LC_UNIXTHREAD`.

## 4. Diferencias y cambios aplicados

| Rasgo | Demo propia (`cmd/genbin`) | IPA real 2011 | Acción |
| --- | --- | --- | --- |
| Contenedor | ZIP de 3 entradas | ZIP de 35 entradas | Sin cambio: `LeerIPA` ya recorre `Payload/*.app`. |
| Ejecutable | Mach-O thin | FAT universal armv6 + armv7 | **Añadido** `loader/fat.go`: `EsFAT`, `SeleccionarSliceMachO`, `MachOThin`; `LeerIPA` guarda `Arquitectura`. |
| Magic | `0xCEFAEDFE` escrito con `LittleEndian` (bytes `FE ED FA CE`, en realidad `MH_CIGAM`) | bytes `CE FA ED FE` → leído LE como `0xFEEDFACE` (`MH_MAGIC`) | **`LeerMachO` acepta ambos**; se conserva el valor propio por compatibilidad. |
| Punto de entrada | `LC_MAIN` | `LC_UNIXTHREAD` (flavor 1, 17 palabras, pc en la 15ª) | **Añadida** lectura de `LC_UNIXTHREAD` cuando no hay `LC_MAIN`. |
| Segmentos | 1 (`__TEXT`) | 4 (`__PAGEZERO`, `__TEXT`, `__DATA`, `__LINKEDIT`) | Sin cambio: el lector ya los mapea. |
| Dylibs | 2 (`Foundation`, `UIKit`) | 11 (añade OpenGL ES, QuartzCore, OpenAL, CoreGraphics, libstdc++, libgcc_s, libSystem, libobjc, CoreFoundation) | Sin cambio funcional; evidencia de la superficie HLE que faltaría. |
| Símbolos | 2 entradas (`LC_SYMTAB`) | 16 084 entradas; 3 355 `N_SECT`, 214 `N_UNDF` | Sin cambio; el lector ya distingue resueltos e indefinidos. |
| Cifrado | no aplica | `LC_ENCRYPTION_INFO` con `cryptid=0` | Sin cambio: se documenta el campo para no confundir «sin cifrar» con «sin orden de cifrado». |

Tests nuevos, todos con datos generados aquí (ningún binario de terceros):

- `TestLeerMachOMagicReal` — acepta `0xFEEDFACE` en un Mach-O sintético.
- `TestSeleccionarSliceMachO` — elige armv7 de un FAT sintético con armv6 + armv7.
- `TestLeerIPAFAT` — abre un IPA ZIP+FAT sintético, comprueba `Arquitectura`,
  imagen y bytes aplicados a memoria.
- `TestMachOThinRechaza` — rechaza datos que no son Mach-O y FAT sin slices.
- `TestLeerMachOUnixThread` — lee el pc de un `LC_UNIXTHREAD` sintético.

Verificación:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./loader
ok  	nucleo/loader	0.011s
```

## 4b. Enlace dyld y ejecución del IPA real (avance posterior)

Con la tabla de proveedores ampliada y el parcheo de punteros indirectos:

```
go run ./cmd/ipainfo <ruta.ipa>
```
```
resueltas=214/214
proveedor CoreGraphics: 1
proveedor Foundation: 1
proveedor LibSystem: 20
proveedor Objective-C: 27
proveedor OpenAL: 17
proveedor OpenGLES: 71
proveedor UIKit: 1
proveedor libc++abi: 9
```

`LC_DYSYMTAB` y las secciones `S_LAZY_SYMBOL_POINTERS` aportan **187 punteros**
que se parchean con las trampolinas HLE. El arnés `cmd/ipaejecutar` carga el
IPA desde una ruta externa (nunca desde el repo) y muestra:

```
bundle=marble3free arquitectura=armv7 entrada=0x471C memoria=1400528 resueltas=214/214 dependencias=11
pasos=1091 pc=0x00001004 estado=error error=instrucción no implementada svcs=5 enlazadas=3
evento [hle] svc #497 -> _objc_msgSend
evento [hle] svc #397 -> _glNormalPointer
resultado=detenido
```

Esto es ejecución real del binario: entra por `0x471C`, pasa por `main`,
resuelve 214 símbolos, parchea 187 punteros y llega a **1091 instrucciones**
con cinco llamadas HLE enlazadas (`_objc_msgSend`, `_glNormalPointer`, …), con
pila y LR inicializados como los entrega dyld. Se detiene al seguir un puntero
de función indirecto que apunta a la cabecera del Mach-O. La instrumentación
(`cmd/ipaejecutar`, traza de saltos y pila) identifica la causa concreta:

```
salto[14]=0x000047F8 op=0xE8BD80F0 ldm sp, !, {r4,r5,r6,r7,pc}
salto[15]=0x0000475C op=0xE12FFF1C bx r12
salto[16]=0x0000326C op=0xE12FFF1E bx lr
salto[17]=0x000047F8 op=0xE8BD80F0 ldm sp, !, {r4,r5,r6,r7,pc}
opAnterior=0xFEEDFACE causa=salto-indirecto-a-cabecera-macho
```

El `BX r12` de cola a la trampolina HLE (`_glNormalPointer`) devuelve con
`BX lr` a `0x4750`; el flujo vuelve a entrar en el epílogo `0x47F8` sin haber
rehecho el prólogo, por lo que el `LR` restaurado de la pila es cero y el PC
marcha por memoria cero hasta `0x1000`, donde está la cabecera del Mach-O.

**Corrección aplicada**: `BLX` captura el `LR` previo en
`Interpretador.LRPrevio`, y el despacho de un SVC HLE entrado por `BLX` lo
restaura, emulando el prólogo/epílogo de la función llamada. Con esto el IPA
ya no cae en la cabecera: termina limpiamente con `svc #0` en la rutina de
salida de dyld.

```
pasos=65 pc=0x00003804 estado=listo error= terminada=true svcs=6 enlazadas=3
HLE llamadas=map[_frexp:1 _glNormalPointer:1 _objc_msgSend:3]
causa=otra
```

La ABI de cola se distingue ahora de la llamada normal: `LRBase` conserva el
marco anterior al `BLX` y se usa cuando la trampolina se alcanza mediante
`BX r12`; las entradas por `BL` usan la pila de sombra.

Los proveedores ya no son NOP: `EstadoHLE` registra llamadas, selectores y
objetos de Objective-C, parámetros de OpenGL ES/OpenAL y activa UIKit. Sobre
el IPA real se observa:

```
HLE llamadas=map[_frexp:1 _glNormalPointer:1 _objc_msgSend:4]
selectores=map[alloc:1 init:1 release:2] objetos=4 UI=false
```

El arranque crea objetos (`alloc`/`init`), los libera (`release`) y configura
un array de vértices OpenGL ES, con estado real en el emulador.

La cola final del arranque se ha verificado contra la tabla de símbolos del
propio binario (no contra nuestra asignación):

```
GOT arranque dir=0xAD050 simbolo=_exit valor=0x3268 stubExit=0x3268
UIApplicationMain GOT=0xAD1F0 stub=0x30B8
```

El ejecutable contiene la metadata Objective-C necesaria para despachar
métodos a código del propio binario:

```
entrada=0x471C segmentos=3 secciones=25 simbolos=3355 dependencias=11 punteros=187
objc: __objc_methname __objc_methtype __objc_classname
objc: __objc_classlist __objc_protolist __objc_imageinfo
objc: __objc_const __objc_selrefs __objc_classrefs
objc: __objc_superrefs __objc_data
```

El emulador sigue el flujo real: `main` termina y `start` llama a `_exit`.
`UIApplicationMain` está enlazada pero **no se alcanza** en esta ruta. El
siguiente paso no era inventar un bucle: `__objc_classlist` y `class_ro_t` ya
se interpretan, y `objc_msgSend` salta al IMP real cuando el selector existe:

```
objc clases=2 metodos=46
clase EAGLView: [initWithCoder: layoutSubviews startAnimation stopAnimation drawView ...]
clase templateAppDelegate: [applicationDidFinishLaunching: setWindow: menu_handler ...]
```

Además se corrigió un error conceptual: `_OBJC_CLASS_$_X` es un **puntero de
datos**, no una función; ahora se enlaza a la dirección real de la clase del
`__objc_classlist` en vez de a una trampolina SVC (test
`TestClaseObjCSeEnlazaADatos`).

La ejecución real ya entra en el ciclo de vida: el binario llama a
`UIApplicationMain` y `objc_msgSend` despacha al IMP de
`applicationDidFinishLaunching:`; los selectores observados son 422 mensajes
reales (`addSubview:`, `setFrame:`, `appendString:`, `startAnimation:`…).

La causa de que antes terminara en `_exit` era una **colisión de números SVC**:
el enlace perezoso usaba `320+i`, que se solapaba con el definitivo `256+i`
para `i≤149`. El GOT de `_exit` (índice 77) ejecutaba `svc #397`, que se
despachaba como `_glNormalPointer` (índice 141). Con
`core.SvcDyldLazy = 0x200` los rangos son disjuntos y el flujo continúa.

Evidencia literal:

```
pasos=5000 pc=0x00006CEC simbolo=-[templateAppDelegate applicationDidFinishLaunching:] estado=pausado error= terminada=false svcs=423 enlazadas=4
HLE llamadas=map[_UIApplicationMain:1 _exit:1 _objc_msgSend:422] UI=true
```

Con 30 000 pasos la ejecución seguía sin errores (`simbolo=___tcf_1`,
`svcs=2506`, `objc_msgSend:2505`, de los cuales `appendString::2409`). El
bucle resultó ser un retardo finito de 65 000 iteraciones: `movw r3,
#0xFDE8` (65 000) y `cmp r4, r3`, con `r4` incrementando en uno por vuelta.
Al barrerlo completo el arranque termina y UIKit entrega los 3 eventos:

```
UIKit delegate=templateAppDelegate ciclo=[applicationDidFinishLaunching: applicationDidBecomeActive: applicationWillResignActive:] eventos=3
pasos=781138 pc=0x00155EB4 simbolo=__ZZ14sio2ActionLoadE7boffset estado=listo error= terminada=true svcs=65104
HLE llamadas=map[_NSLog:1 _UIApplicationMain:1 _exit:1 _objc_msgSend:65099] UI=true
```

La herramienta `cmd/des` permite desensamblar rangos del ejecutable sin
copiarlo. El bundle aporta 32 recursos (5 996 653 bytes) que se cargan en
`Maquina.Recursos` y sobreviven a reinicios. Agotado el ciclo de vida, el
motor entrega cuadros reales a `EAGLView`:

```
recursos=32 bytes=5996653
UIKit delegate=templateAppDelegate eventos=3 vista=EAGLView cuadros=517
```

El navegador puede cargar un IPA del propio usuario con
`NucleoMotor.cargarIPA(base64)` y reflejar su estado en el debugger; el arnés
CDP lo verifica con `IPA_PATH=…`:

```
"ipaReal": { "bundle": "IPA marble3free · armv7 · 32 recursos", "recursos": 32,
             "bytes": 5996653, "paso": { "pasos": 1999, "resueltas": 214, "error": "" } }
```

El framebuffer OpenGL del emulador es real (320×480 RGBA, color de limpieza,
vértices leídos de la memoria de la app), pero en esta ruta el IPA sólo enlaza
el renderbuffer y no emite `glClear`/`glDrawArrays`, así que la trama observada
queda vacía. No se ha incorporado ni redistribuido el IPA.

No se ha copiado ni redistribuido el IPA.

## 5. Límites y siguiente vía concreta

- Esto **no ejecuta** el IPA. D3 sigue vigente: los 214 símbolos `N_UNDF`
  exigen proveedores HLE reales (Objective-C runtime, UIKit, OpenGL ES, OpenAL,
  CoreGraphics), y `ResolverDependencias` solo cubre un subconjunto. La vía
  siguiente es ampliar los proveedores HLE guiados por esta tabla de símbolos,
  no importar el binario al repo.
- Los recursos (`*.sio2`, `*.ogg`, `*.tga`, `MainWindow.nib`) no se leen todavía;
  pertenecen a la capa de bundle/activos, no al cargador.
- `_CodeSignature/` y `embedded.mobileprovision` se ignoran por decisión
  [`LEGAL.md`](LEGAL.md): no se emula firma ni aprovisionamiento.
- El lector sigue siendo de **32 bits**: el FAT64 (`0xCAFEBABF`) y los slices
  AArch64 quedan para la fase posterior de D1.
- `N_SECT`/`N_UNDF` es una lectura estructural; no se interpreta nada de la
  tabla de cadenas más allá de los nombres necesarios.

## 6. Otras pistas encontradas (sin analizar)

Superficie web consultada el 2026-11-27; solo se anotan descripciones, sin
leer código ni descargar binarios:

- `https://github.com/kitalev/GitHub-Legacy` — cliente GitHub no oficial para
  iOS 4+, objetivo `armv7`, con `.ipa` en releases.
- `https://github.com/LukeLeFox/NineFin` — cliente Jellyfin para iOS 9 en
  Objective-C/Theos, objetivo ARMv7 de 32 bits.
- `https://github.com/recilia/recloud` — genera distribuibles `.ipa` de 32 y
  64 bits para iOS legacy.
- `https://github.com/adro0303/ipa-builder` — herramienta para construir IPA
  sin firmar; no aporta un binario de comparación.

Ninguna sustituye al candidato usado: ninguna se ha verificado como sin DRM ni
se ha comprobado su licencia. Si se necesita una segunda comparación, el orden
es verificar licencia → descargar → repetir los comandos de §3.
