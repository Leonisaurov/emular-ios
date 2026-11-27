# Notas de materialización de la Demo V1 (`testdata/demo_v1.json`)

Este documento acompaña al JSON ejecutable de la Demo V1. Explica palabra por
palabra el código, las direcciones, los símbolos y el estado final esperado.
Todas las codificaciones proceden de constantes escritas a mano en
`cpu/interprete_test.go` y `cpu/decodificador_test.go`; no se ha ensamblado ni
inventado ningún opcode. Respeta D1–D6 (confirmadas): intérprete (D5) y un solo hilo cooperativo (D6).

## 1. Formato y convenciones

El archivo sigue el contrato de `loader/demo.go`: `id`, `bundle`, `version` y
`entry` son cadenas obligatorias; `segments` es una lista de `{addr, data}` en
hexadecimal; `simbolos` es un objeto nombre → dirección hexadecimal (con o sin
prefijo `0x`). `bundle` es `demo.nucleo.suma`, tal como exige el encargo.

La memoria es plana y **little-endian** (`core/memoria.go:20`), así que una
palabra A32 `0xE3A0002A` se escribe en el JSON como `2a00a0e3` (byte bajo
primero). En A32 el PC leído como operando vale `dirección + 8`
(`cpu/interprete.go:90`), detalle que afecta al cálculo de la rama y a la
dirección base de LDR/STR.

No se le modifican `cpu/`, `loader/`, `core/` ni `testdata/demo_minima.json`.

## 2. Segmentos y direcciones

| Segmento | Rango | Contenido | Papel |
| --- | --- | --- | --- |
| `0x8000` | `0x8000`–`0x802F` (48 bytes) | 12 palabras A32 | Código de la demo; `entry = 0x8000` |
| `0x00A4` | `0x00A4`–`0x00B3` (16 bytes) | 4 palabras de datos | `umbral`, base de resultados y `resultado` |

Los dos intervalos no se solapan, así que `Cargador.Aplicar` los acepta sin
error (`loader/cargador.go:41-65`). La memoria se dimensiona en 64 KiB, por lo
que toda dirección usada está dentro de rango.

Contenido del segmento de datos (palabras, no bytes):

| Dirección | Valor inicial | Uso |
| --- | --- | --- |
| `0x00A4` | `0x0000000A` (10) | `umbral`; se lee con `LDR r4, [r0, #-4]` |
| `0x00A8` | `0x00000000` | Hueco de alineación; también es la base simbólica `area_resultados` |
| `0x00AC` | `0x00000054` (84) | `area_resultados + 4`; valor de la suma, se lee con `LDR r4, [r0, #4]` |
| `0x00B0` | `0x00000000` | `resultado`; la `STR` escribe aquí el valor 84 |

## 3. Código palabra por palabra

La columna «Origen» indica la constante de test de la que se copió la palabra
literal. `R0` se usa como base de memoria: arranca a cero y, tras la rama, vale
`0xA8` (168), que está alineado a 4 bytes como exige
`cpu/interprete.go:163`.

| Dir. | Palabra | Mnemónica | Efecto | Origen | Se ejecuta |
| --- | --- | --- | --- | --- | --- |
| `0x8000` | `0xE3A0002A` | `MOV r0, #42` | Operando uno en R0 = 42 | `movR0Const42` | sí |
| `0x8004` | `0xE1A01000` | `MOV r1, r0` | Operando dos en R1 = 42 | `movR1DesdeR0` | sí |
| `0x8008` | `0xE0902001` | `ADDS r2, r0, r1` | R2 = 84; N=0 Z=0 C=0 V=0 | `addsR2DesdeR0R1` | sí |
| `0x800C` | `0xE1500001` | `CMP r0, r1` | 42 − 42 = 0 → Z=1 C=1 N=0 V=0; no escribe registros | `cmpR0ConR1` | sí |
| `0x8010` | `0xEA000001` | `B` | Salta a `(0x8010 + 8) + 4 = 0x801C` | `saltoBMas8` | sí |
| `0x8014` | `0xE2523001` | `SUBS r3, r2, #1` | Trampa: de ejecutarse dejaría R3=83 y cambiaría C | `subsR3DesdeR2Const1` | **no** (rama) |
| `0x8018` | `0xE3A004FF` | `MOV r0, #0xFF000000` | Trampa: de ejecutarse corrompería la base | `movR0ConstRotado` | **no** (rama) |
| `0x801C` | `0xE1A00101` | `MOV r0, r1, LSL #2` | Base = 42 << 2 = 168 = `0xA8` | `movR0DesdeR1LSL2` | sí |
| `0x8020` | `0xE5104004` | `LDR r4, [r0, #-4]` | R4 = mem[`0xA4`] = 10 | `ldrR4DesdeR0Menos4` | sí |
| `0x8024` | `0xE5804008` | `STR r4, [r0, #8]` | mem[`0xB0`] = 10 (R4 vale 10 tras la `LDR` anterior) | `strR4EnR0Mas8` | sí |
| `0x8028` | `0xE5904004` | `LDR r4, [r0, #4]` | R4 = mem[`0xAC`] = 84 | `ldrR4DesdeR0Mas4` | sí |
| `0x802C` | `0xE0000000` | `AND r0, r0, r0` | No soportado → evento `no-implementado`; PC = `0x8030` | `andR0R0R0` | sí (última) |

Las dos palabras de trampa (`0x8014`, `0x8018`) se omiten por la rama. El
orden efectivo de los accesos a memoria es:

1. `0x8020`: `LDR r4, [r0, #-4]` → R4 = 10 (umbral).
2. `0x8024`: `STR r4, [r0, #8]` → mem[`0xB0`] = **10** (el valor leído).
3. `0x8028`: `LDR r4, [r0, #4]` → R4 = **84** (suma); este es el valor final
   del registro temporal.

En consecuencia el símbolo `resultado` (`0xB0`) contiene **10** al terminar,
no 84: la única forma de `STR` disponible en los tests guarda R4, y R4 vale 10
justo después de leer el umbral. El valor 84 sigue visible en R2 y en
`area_resultados + 4` (`0xAC`). Esta es una restricción deliberada del hito:
usar solo codificaciones existentes tiene prioridad sobre el valor conceptual
del documento `docs/DEMO-V1.md`.

### Cálculo de la rama

`0xEA000001` tiene `imm24 = 1`, por lo que el desplazamiento decodificado es
`+4` (`cpu/decodificador.go:210-212`). El intérprete fija
`PC = (PC + 8) + 4 = 0x801C` (`cpu/interprete.go:152-157`). Se omiten por tanto
dos palabras: `SUBS` y `MOV` rotado. Prueba de que la rama se tomó: **R3 = 0**
y **R0 = 0xA8** al final; si no se hubiera tomado, R3 sería 83 y R0
`0xFF000000`.

### Banderas

`ADDS` deja N=Z=C=V=0; `CMP` inmediatamente después los recalcula con 42 − 42:
Z=1, C=1 (no hay préstamo), N=0, V=0. Las dos trampas omitidas no alteran el
CPSR, y `MOV`/`LDR`/`STR`/`AND` (sin bit S o no ejecutada) tampoco. El CPSR
final es `0x60000000` (Z|C).

### Punto de parada cooperativo

La última palabra (`AND r0, r0, r0`) se decodifica como no implementada
(«opcode de procesamiento de datos no soportado»). El intérprete emite el
evento `no-implementado`, avanza el PC a `0x8030` y devuelve
`ErrNoImplementado` (`cpu/interprete.go:84-88`). `cmd/nucleo` registra el aviso
y continúa por diseño (`cmd/nucleo/main.go:110-113`), así que la parada
cooperativa se materializa con el límite de pasos del arnés:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/nucleo -pasos=10 testdata/demo_v1.json
```

Son exactamente 10 intentos: 9 instrucciones válidas + el `AND` final. Sin
`-pasos=10`, los pasos posteriores capturan ceros en `0x8030` en adelante y
generan más eventos `no-implementado` (condición distinta de AL); es ruido
esperado de la memoria no inicializada, no un fallo de la demo.

## 4. Símbolos

| Símbolo | Dirección | Categoría / papel |
| --- | --- | --- |
| `entrada` | `0x8000` | Punto de entrada A32 (`PC` inicial) |
| `umbral` | `0x00A4` | Palabra 10 leída por `LDR r4, [r0, #-4]` |
| `area_resultados` | `0x00A8` | Base R0; `+4` = `0xAC` (84), `+8` = `0xB0` (resultado) |
| `resultado` | `0x00B0` | Palabra escrita por la `STR`; contiene 10 al terminar |
| `registrar` | `0x802C` | Punto de interceptación cooperativa: la palabra no soportada; materializa el HLE previsto en `DEMO-V1` como evento `no-implementado` |
| `fin` | `0x8030` | PC tras la instrucción no soportada |
| `notificar` | `0x8034` | Hueco intencionado: declarado, sin bytes; no se ejecuta |

`Cargador.Aplicar` emite los siete símbolos ordenados por nombre
(`loader/cargador.go:73-83`), que es el orden en que `cmd/verificar` los
imprime.

## 5. Estado final esperado

| Elemento | Valor |
| --- | --- |
| R0 (base) | `0x000000A8` (168) |
| R1 (operando dos) | `0x0000002A` (42) |
| R2 (acumulador) | `0x00000054` (84) |
| R3 (centinela de rama) | `0x00000000` (la `SUBS` se omitió) |
| R4 (temporal final) | `0x00000054` (84, última `LDR`) |
| R5–R14 | `0x00000000` |
| R15 (PC) | `0x00008030` = `fin` |
| CPSR | `0x60000000` → N=0 Z=1 C=1 V=0 |
| mem[`0xA4`] | 10 |
| mem[`0xAC`] | 84 |
| mem[`0xB0`] (`resultado`) | 10 |
| Eventos | 9 en total: 7 de carga (símbolos), 1 `no-implementado` en `0x802C` y 1 `nucleo` con el aviso del paso 10 |
| Parada | cooperativa, tras 10 intentos (`-pasos=10`) |

## 6. Adaptaciones respecto a `docs/DEMO-V1.md` y deuda pendiente

- `DEMO-V1.md` es conceptual y no fija codificaciones. Aquí los literales son
  42 y 10 (los que permiten las palabras de los tests), no 7, 5 y 12. La suma
  es 84 y la comparación es 42 contra 42, igualdad en vez de «mayor que».
- No hay rama condicional: `cpu` solo acepta condición AL y trata las demás
  como no implementadas (`cpu/decodificador.go:90-92`). La rama de esta demo
  es `B` incondicional, con dos palabras-trampa que demuestran que se tomó.
- No hay cambio A32 → Thumb ni interceptación HLE en el intérprete actual: la
  porción Thumb y el adaptador host del documento conceptual quedan como
  deuda, y el punto `registrar` se materializa como el evento
  `no-implementado` final. Esto es deuda de materialización; D5 (intérprete) y
  D6 (hilo cooperativo) están confirmadas y no se reabren.
- `cmd/verificar` muestra el estado *tras la carga*, no tras la ejecución;
  la ejecución se verifica con `cmd/nucleo`. No existe aún un volcado de
  memoria posterior a la ejecución: la `STR` se considera correcta porque su
  dirección (`0xB0`) es alineada y está en rango (no hay evento `memoria`) y
  porque el valor escrito es el que R4 traía (10, verificado en la traza),
  pero no hay un volcado final que lo muestre.

## 7. Verificación ejecutada

Tres comandos, ejecutados en `/home/rocky/Develop/Emular/IOS` con el perfil
operativo de `tcr` de este entorno; las salidas literales completas se
reproducen en el informe de entrega.

1. `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/verificar testdata/demo_v1.json`
   → sin error; `entrada: 0x00008000`, `segmentos: 2`, siete símbolos, 4 words
   de datos y 12 de código, y siete eventos `carga`.

2. `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/nucleo -pasos=10 testdata/demo_v1.json`
   → `pasos=10 ejecutados=9 omitidos=1`, `pc_final=0x00008030`,
   `cpsr_final=0x60000000 nZCv`, `parada=limite-de-pasos`, `eventos: 9` con un
   único `no-implementado` (paso 10, `0x802C`). La rama omitió `0x8014` y
   `0x8018`: R3=0 y R0=0xA8 en la traza.

3. `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/nucleo testdata/demo_v1.json`
   → mismo estado de registros, pero `pasos=64 ejecutados=9 omitidos=55`,
   `pc_final=0x00008108`, `eventos: 117`: tras `fin` el arnés sigue capturando
   ceros y emite `no-implementado: condición distinta de AL` en cada paso.
   Confirma que el intérprete no se detiene solo y que el límite de pasos es
   el mecanismo de parada cooperativa.
