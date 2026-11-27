# Fase 3 funcional — emulador ARMv7 ejecutándose en `js/wasm`

> Estado: **CERRADA con evidencia** (2026-11-27). La Fase 3 ya no es una
> maqueta: `web/sonda.wasm` contiene un motor Go real que ejecuta código ARMv7
> de demos propias y el debugger refleja registros, banderas, memoria,
> desensamblado y eventos leídos del estado de la máquina. Respeta D1–D6: 32
> bits, navegador como objetivo primario, demos propias, launcher + debugger,
> intérprete y un solo hilo cooperativo.

## 1. Qué se ha construido

| Capa | Ubicación | Funcionalidad real |
| --- | --- | --- |
| CPU | `cpu/decodificador.go`, `cpu/interprete.go`, `cpu/desensamblar.go` | Intérprete ARMv7 A32 y Thumb16: MOV/MVN, ADD/ADC/SUB/SBC/RSB/RSC, AND/ORR/EOR/BIC, CMP/CMN/TST/TEQ, MUL/MLA, LDR/STR/LDRB/STRB/LDRH/STRH/LDRSB/LDRSH con offset inmediato o de registro, pre/post-indexación y writeback, LDM/STM, MRS/MSR, B/BL/BX, SVC y desplazamientos LSL/LSR/ASR/ROR/RRX. Las 15 condiciones ARM se evalúan antes de ejecutar. Thumb16 completo en el subconjunto común y Thumb-2 con BL, B.W, MOV.W (`ThumbExpandImm`), MOVW, MOVT, ADD.W/SUB.W con inmediato de 12 bits, familia de registro desplazado (AND, EOR, BIC, ORR, ADD, ADC, SBC, SUB, con bit S) y sus formas TST/TEQ/CMP/CMN (`Rd=1111`) y MVN (`Rn=1111`), TBB, transferencias de palabra/byte/media palabra con y sin signo (desplazamiento positivo, negativo o de registro), `PUSH.W`/`POP.W` y `LDRD`/`STRD` con desplazamiento inmediato; `I1/I2 = NOT(J XOR S)` en saltos y `imm4:i:imm3:imm8` en MOVW/MOVT. |
| Máquina | `maquina/maquina.go`, `maquina/dyld.go` | Estado (`core.Estado`), registros, memoria, carga de imágenes, `Paso`, `Ejecutar` acotado, `Reiniciar`, símbolos, once servicios HLE (`#0`..`#10`) y trampolinas dyld con **enlace perezoso**: arrancan con un SVC marcador y se parchean al primer `BL`, despachando por nombre (`_NSLog`, `_objc_msgSend`, `_malloc`, `_free`, `_memcpy`, `_exit`, `_UIApplicationMain`). Heap simulado e instantánea JSON con `marcos`, `resoluciones`, `dyld_stubs` y `ligadas`. |
| Carga Mach-O / IPA | `loader/macho.go`, `loader/ipa.go` | Lector estructural de Mach-O ARM de 32 bits little-endian: cabecera, `LC_SEGMENT`, `LC_SYMTAB`, `LC_MAIN`; extrae el ejecutable de un IPA (ZIP `Payload/*.app`), resuelve símbolos `N_SECT` y registra los `N_UNDF` de `LC_SYMTAB`, y traduce segmentos y símbolos a `Imagen`. `loader/dyld.go` asocia los undefined conocidos a proveedores HLE. Sin DRM, sin ejecución automática de binarios de terceros (D3). |
| Motor WASM | `cmd/engine/main.go` | `window.NucleoMotor` con `version`, `cargar`, `paso`, `ejecutar`, `reiniciar`, `estado`, `memoria`, `desensamblar` y `leerSimbolo`. |
| Artefacto | `scripts/build.sh` → `build/sonda.wasm` → `web/sonda.wasm` | El mismo binario que se sirve en el puerto 8765. El target `wasip1` sigue compilando (`build/sonda.wasi.wasm`) para CI. |
| Interfaz | `web/arranque.js`, `web/demos.js`, `web/index.html`, `web/styles.css` | Controles Cargar/Ejecutar/Paso/Reiniciar, selector de demo, iconos del launcher enlazados a demos reales, registros, CPSR con banderas, volcado de memoria real, desensamblado y boot-log de eventos del motor. |
| Demos | `web/demos/*.json`, `testdata/bin/demo_dyld.{bin,ipa}` | 12 apps propias; 10 en JSON y dos binarios generados por `cmd/genbin` (Mach-O e IPA con dependencias y símbolos undefined), todas con expectativas en `maquina/maquina_test.go`. |

## 2. Demos ejecutables y resultados esperados

| Demo | Programa | Resultado observado |
| --- | --- | --- |
| HUD | lazo `ADD`/`SUBS`/`BNE` y `STR` | `resultado = 0x37` (55 = suma 1..10), 46 pasos, `SVC #0`. |
| Bloc | `AND`/`ORR`/`EOR` sobre `0xFF` y `0x0C` | `and=0x0C`, `or=0xFF`, `eor=0xF3`. |
| Calcula | `MUL` y `MLA` | `producto=42`, `mla=45`. |
| Terminal | `STRB` y `SVC #1` (HLE write) | mensaje `"Hi!"`, `buffer=0x00216948`. |
| Crono (Thumb16) | `MOVS`/`ADDS`/`SUBS`/`CMP`/`BNE`/`LDR literal`/`STR` | `resultado=15`, modo `thumb16`. |
| Señal | desplazamientos `LSL` y `RRX` | `lsl=12`, `rrx=1`. |
| Mapa | `CMP` con `MOVGE`/`MOVLT`/`MOVGT`/`MOVLE` | `menor=2`, `mayor=7`. |
| Archivo | `STM`/`LDM` con writeback | `resultado=0x33`. |
| Ajustes | servicios HLE `#3`/`#4`/`#5` | `tick=3`, copia `0x5A`, `WebKit=activo`. |
| Galería | activación de frameworks por HLE | `Foundation=activo`, `AVFoundation=activo`, `WebKit=pendiente`, mensaje `UI`. |
| Dyld (binario propio) | Mach-O con `BL` a trampolinas de `_NSLog`, `_objc_msgSend`, `_malloc`, `_free`, `_UIApplicationMain` y un símbolo desconocido | 6 resoluciones, 5 provistas y enlazadas perezosamente, mensajes `Hi` y `UI listo`, `UIKit=activo`. |
| Launcher (IPA propio) | ZIP con Mach-O, 2 `LC_LOAD_DYLIB` y los mismos símbolos undefined | 2 dependencias resueltas, 5 enlaces activos, `_NSLog` en `0x3000/Foundation`, mensajes `Hi` y `UI listo`. |

Todas las expectativas se comprueban en tests nativos (`go test ./maquina`) y
la primera y sexta también desde el navegador con CDP (`scripts/engine-check.mjs`).

## 3. API del motor (contrato observable)

```js
window.NucleoMotor.version()                  // texto de versión
window.NucleoMotor.cargar(jsonTexto)          // instantánea JSON o "error: …"
window.NucleoMotor.paso(n)                    // ejecuta n Paso (por defecto 1)
window.NucleoMotor.ejecutar(n)                // ejecuta hasta n pasos o SVC salir
window.NucleoMotor.reiniciar()                // restaura la imagen cargada
window.NucleoMotor.estado()                   // instantánea JSON
window.NucleoMotor.memoria("0x8000", 32)      // bytes en hexadecimal
window.NucleoMotor.desensamblar("0x8000")     // texto de la instrucción
window.NucleoMotor.leerSimbolo("resultado")   // palabra del símbolo en hex
window.NucleoMotor.cargarBinario(base64)      // Mach-O/IPA propio en base64
```

La instantánea contiene `estado`, `modo`, `pasos`, `pc`, `cpsr`, `banderas`,
`registros[16]`, `desensamblado`, `simbolos`, `eventos`, `svcs`, `mensajes`,
`marcos` (estado de los frameworks HLE), `resoluciones` y `resueltas` (dyld),
`error` y `terminada`. Es el mismo formato en nativo, `wasip1` y navegador.

## 4. Evidencia ejecutada

### 4.1 Compilación y tests

Comando literal:

```
make verificar-todo
```

Salida literal (fragmento con las líneas de resultado; el comando termina con
código de salida 0):

```
./scripts/build.sh js
./scripts/build.sh wasi
./scripts/test.sh
?   	nucleo/cmd/engine	[no test files]
?   	nucleo/cmd/nucleo	[no test files]
?   	nucleo/cmd/sonda	[no test files]
?   	nucleo/cmd/verificar	[no test files]
ok  	nucleo/core	(cached)
ok  	nucleo/cpu	0.003s
ok  	nucleo/loader	(cached)
ok  	nucleo/maquina	(cached)
ok  	nucleo/platform	(cached)
node scripts/cdp-check.mjs
node scripts/engine-check.mjs
  "solape": false,
  "ok": true,
  "listo": true,
    "estado": "listo",
  "launcher": {
    "estado": true,
    "real": true,
    "launcher": true,
    "sinErrores": true
  "ok": true,
```

### 4.2 Ejecución nativa de una demo

Comando literal:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/nucleo -pasos 46 web/demos/hud.json | tail -20
```

Salida literal:

```
paso=046 pc=0x00008024 R0=00000000 R1=00000037 R2=00000000 R3=00000000 R4=00000000 R5=00000100 R6=00000000 R7=00000000 R8=00000000 R9=00000000 R10=00000000 R11=00000000 R12=00000000 R13=00000000 R14=00000000 cpsr=0x60000000 nZCv ok
  aviso: la demo terminó con SVC #0 en 0x00008024
resumen:
  pasos=46 ejecutados=46 omitidos=0
  pc_final=0x00008028 cpsr_final=0x60000000 nZCv
  parada=svc-salir
eventos: 6
  [000] carga: símbolo bucle resuelto en 0x8008
  [001] carga: símbolo entrada resuelto en 0x8000
  [002] carga: símbolo fin resuelto en 0x8028
  [003] carga: símbolo resultado resuelto en 0x104
  [004] maquina: demo cargada: entrada 0x00008000, 2 segmentos
  [005] hle: svc #0
memoria_post:
  umbral: dir=0x000000A4 le32=0x00000000 bytes=[00 00 00 00]
  area_resultados: dir=0x000000A8 le32=0x00000000 bytes=[00 00 00 00]
  resultado: dir=0x00000104 le32=0x00000037 bytes=[37 00 00 00]
  zona_datos: dir=0x00000100 bytes=8
    0x00000100: 00 00 00 00 le32=0x00000000
    0x00000104: 37 00 00 00 le32=0x00000037
```

### 4.3 Motor real en el navegador (CDP)

Comando literal:

```
node scripts/engine-check.mjs
```

Salida literal (campos clave):

```
{
  "listo": true,
  "motor": "object",
  "version": "nucleo/engine 1.0 · ARMv7 A32/Thumb · intérprete mono-hilo",
  "engineState": "js/wasm · a32 · listo",
  "controlEstado": "pasos=46 · resultado=00000037",
  "registros": { "r0": "0x00000000", "r1": "0x00000037", "pc": "0x00008028", "cpsr": "0x60000000 nZCv" },
  "filasMemoria": 8,
  "launcher": {
    "controlEstado": "pasos=7 · lsl=0000000C  rrx=00000001",
    "lsl": "0000000C",
    "rrx": "00000001",
    "app": "Señal",
    "bundle": "demo.nucleo.senal"
  },
  "hle": {
    "app": "Ajustes", "tick": "00000003", "copia": "5A",
    "webkit": "ACTIVO", "filas": 7
  },
  "frameworks": {
    "app": "Galería", "bundle": "demo.nucleo.frameworks",
    "foundation": "ACTIVO", "avfoundation": "ACTIVO", "webkit": "PENDIENTE"
  },
  "dyld": {
    "app": "Dyld", "resoluciones": 6, "resueltas": 5, "stubs": 6, "ligadas": 5,
    "mensajes": ["Hi", "UI listo"], "scaffold": "activo", "dyldEnLog": true
  },
  "ipa": {
    "app": "Launcher", "dependencias": 2, "dependenciasResueltas": 2,
    "enlace": "0x3000/Foundation", "ligadas": 5, "mensajes": ["Hi", "UI listo"]
  },
  "comprobaciones": {
    "listo": true, "motor": true, "estado": true, "real": true,
    "ui": true, "launcher": true, "hle": true, "frameworks": true,
    "dyld": true, "ipa": true, "sinErrores": true
  },
  "errores": [],
  "ok": true
}
```

### 4.4 Geometría y errores de la UI

Comando literal: `node scripts/cdp-check.mjs` → `"solape": false`,
`"medidasValidas": true`, `"errores": []`, `"ok": true`, exit 0.

### 4.5 Servidor

Comando literal:

```
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html
```

Salida: `200 <tamaño>` (puerto fijo 8765, una sola instancia).

## 5. Cambios en vectores dorados

La ampliación del subconjunto cambió cuatro expectativas que antes eran
`ErrNoImplementado` y ahora son instrucciones ejecutables. No se ha cambiado
ninguna bandera de regresión (el vector `0x7FFFFFFF + 1` sigue dando
`CPSR=0x90000000` con **C=0**):

| Vector | Antes | Ahora |
| --- | --- | --- |
| `a32-data-noimpl-026-opcode` (`0xE0000000`) | `ErrNoImplementado` | `AND r0,r0,r0` válido |
| `a32-data-noimpl-027-cond` (`MOVEQ`) | `ErrNoImplementado` | condición evaluada como NOP o ejecutada según Z |
| `thumb16-noimpl-030-16bit` (`0x0000`) | `ErrNoImplementado` | `LSLS r0,r0,#0` válido |
| formas LDRB/post-index/writeback y desplazamiento por registro | `no-implementado` | soportadas |

Los tests modificados y los nuevos están en `cpu/decodificador_test.go`,
`cpu/interprete_test.go` y `cpu/ampliado_test.go`.

## 6. Límites explícitos (no son fallos)

- Sí se ejecuta un **IPA propio completo**: `cmd/genbin` genera el ZIP con un
  Mach-O ARM32, el cargador lo extrae, resuelve símbolos y la máquina lo
  ejecuta (`TestMaquinaCargaIPAPropia`). No se ejecutan IPA de terceros ni se
  elude DRM (D3): los límites y su evidencia están en
  [`LIMITES-D1-D6.md`](LIMITES-D1-D6.md). Los undefined conocidos se proveen
  por HLE; los desconocidos se informan como no resueltos.
- No hay AArch64 (D1), recompilación a WASM (D5) ni hilos (D6): son fases
  posteriores que exigirían evidencia/benchmark, no trabajo pendiente de esta
  fase.
- Thumb-2 se admite en `BL`, `B.W`, `MOV.W`, `MOVW`, `MOVT`, `ADD.W`/`SUB.W`
  inmediatos, la familia de registro desplazado (AND/EOR/BIC/ORR/ADD/ADC/
  SBC/SUB con S), transferencias de palabra/byte/media palabra con y sin
  signo (positivas, negativas o de registro), `PUSH.W`/`POP.W` y `LDRD`/
  `STRD`; el resto de instrucciones de 32 bits siguen degradándose con evento
  `no-implementado`, sin ejecutarse por error.
- `wasip1` compila pero no se ejecuta: no hay runtime WASI instalado en el
  entorno. La paridad de instantáneas entre destinos queda como procedimiento
  definido en `VECTORES-DORADOS.md` §5.
- El pipeline de 5 etapas se presenta como contador real de pasos, no como
  modelo de microarquitectura: el motor es un intérprete (D5).
