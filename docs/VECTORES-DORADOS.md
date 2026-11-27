# Catálogo de vectores dorados A32/Thumb

> **Resumen.** Catálogo conceptual de entradas y salidas concretas para el
> subconjunto ya implementado del intérprete ARMv7 de 32 bits: MOV, ADD, SUB,
> CMP con N/Z/C/V, B/BL con LR, LDR/STR de palabra y MOV Thumb de 16 bits.
> Cada vector fija opcode, estado inicial, estado final y categoría de evento,
> para que la Fase 3 verifique la CPU sin depender de una demo ni de un
> navegador. Respeta D1–D6 (confirmadas): D5 fija el intérprete para V1/V3 y D6
> un solo hilo cooperativo. No contiene código ejecutable: es documentación de
> expectativas, no un test.

**Estado:** catálogo de la Fase 3 (cerrada). Complementa a `docs/PLAN-TESTS.md`,
que describe la pirámide y el formato general; aquí se concretan los opcodes y
los valores del subconjunto **realmente implementado**, con su procedencia.

> **Actualización de la Fase 3 (2026-11-27).** El subconjunto se amplió con
> ejecución condicional completa, `AND`/`ORR`/`EOR`/`BIC`/`MVN`/`ADC`/`SBC`/
> `RSB`/`RSC`/`CMN`/`TST`/`TEQ`, `MUL`/`MLA`, `LDRB`/`STRB`/`LDRH`/`STRH`,
> indexación posterior/con writeback, desplazamiento por registro, `LDM`/`STM`,
> `BX`, `SVC` y el núcleo de Thumb16. Por eso los vectores
> `a32-data-noimpl-026-opcode`, `a32-data-noimpl-027-cond` y
> `thumb16-noimpl-030-16bit` dejaron de ser `no-implementado`; sus expectativas
> antiguas quedan como registro histórico y las vigentes están en
> `cpu/ampliado_test.go` y en [`FASE3-FUNCIONAL.md`](FASE3-FUNCIONAL.md) §5.
> El vector de regresión `0x7FFFFFFF + 1` sigue dando `CPSR=0x90000000` con
> **C=0**: no se ha tocado.

---

## 1. Origen de los valores y reglas de lectura

Ningún opcode de la tabla se ha inventado. Todos aparecen literalmente en
`cpu/interprete_test.go:12-38` o en `cpu/decodificador_test.go:45`, y su
semántica está en `cpu/decodificador.go:88-300` y `cpu/interprete.go:114-320`.
El resto de expectativas se calculan a mano a partir de esas reglas.

**Mapa de banderas del CPSR** (`cpu/interprete.go:11-16`):

| Bandera | Bit | Máscara |
| --- | --- | --- |
| N (negativo) | 31 | `0x80000000` |
| Z (cero) | 30 | `0x40000000` |
| C (acarreo) | 29 | `0x20000000` |
| V (desbordamiento con signo) | 28 | `0x10000000` |

**Valor del PC como operando** (`cpu/interprete.go:90-93`): en A32 es
`base + 8`; en Thumb es `base + 4` con el bit 0 de `base` limpio (`base &^= 1`).
Tras una instrucción correcta, `PC = base + Tamano` (4 en A32, 2 en Thumb16,
4 en el prefijo Thumb-2 rechazado). Tras un error, el PC **también avanza**
(`avanzarDesde`, `cpu/interprete.go:312-314`) para no quedar atrapado.

**Reglas de banderas que más confunden:**

- `ADDS` fija C solo si hay acarreo **sin signo** de 32 bits
  (`cpu/interprete.go:277-281`) y V si hay desbordamiento **con signo**
  (`282-286`).
- `CMP` y `SUBS` fijan C con `a >= b` interpretado como **sin signo**
  (`cpu/interprete.go:291-295`) y V con la fórmula de signo (`296-300`).
- `MOV`/`MOVS` actualizan N y Z, y C según el desplazador; **no tocan V**
  (`cpu/interprete.go:136-139`, `257-273`).
- Las formas sin bit S no modifican el CPSR (`cpu/interprete.go:132-134`).

**Vector de regresión obligatorio.** `0x7FFFFFFF + 1 = 0x80000000` da
N=1, V=1, **C=0**, Z=0, es decir `CPSR = 0x90000000`. La expectativa errónea
C=1 fue corregida en `cpu/interprete_test.go:135-140`. Cualquier cambio que
devuelva C=1 aquí es un fallo del cambio, no una divergencia de destino.

**Leyenda de cobertura:** `T` = cubierto por test existente (se cita línea);
`D` = expectativa derivada a mano de la semántica implementada, aún sin test;
`C` = conceptual, fuera del subconjunto implementado.

---

## 2. Tabla de vectores dorados (subconjunto implementado)

Salvo indicación contraria: endianness little-endian, `base = PC inicial = 0`,
memoria de 0x200 bytes, R[0..15] = 0 y CPSR = 0. «Evento —» significa cero
eventos en `core.Diagnostico`.

| ID / nombre | Opcode hex | Estado inicial | Estado final esperado | Evento | Cobertura |
| --- | --- | --- | --- | --- | --- |
| `a32-data-mov-imm-001` | `0xE3A0002A` | R0=0, PC=0 | R0=42, PC=4, CPSR=0 | — | T `interprete_test.go:63-81` |
| `a32-data-mov-reg-002` | `0xE1A01000` | R0=42, PC=4 | R1=42, PC=8, CPSR=0 | — | T `interprete_test.go:63-81` |
| `a32-data-mov-imm-003-ror` | `0xE3A004FF` | R0=0, CPSR=0 | R0=`0xFF000000`, PC=4, CPSR=0 | — | T `interprete_test.go:83-93` |
| `a32-data-movs-imm-004-c` | `0xE3B004FF` | R0=0, CPSR=0 | R0=`0xFF000000`, PC=4, CPSR=`0xA0000000` (N=1,C=1) | — | T `interprete_test.go:94-104` |
| `a32-data-mov-reg-005-lsl2` | `0xE1A00101` | R1=3, CPSR=0 | R0=12, PC=4, CPSR=0 (LSL #2) | — | T `interprete_test.go:354-360` |
| `a32-data-mov-reg-006-rrx` | `0xE1A00061` | R1=1, CPSR=`0x20000000` | R0=`0x80000000`, PC=4, CPSR=`0x20000000` | — | T `interprete_test.go:362-371` |
| `a32-data-add-reg-007` | `0xE0802001` | R0=3, R1=5 | R2=8, PC=4, CPSR=0 | — | T `interprete_test.go:106-124` |
| `a32-data-adds-reg-008-v` | `0xE0902001` | R0=`0x7FFFFFFF`, R1=1 | R2=`0x80000000`, PC=4, CPSR=`0x90000000` (N+V, **C=0**) | — | T `interprete_test.go:126-140` — **regresión** |
| `a32-data-adds-imm-009-c` | `0xE0902001` | R0=`0xFFFFFFFF`, R1=1 | R2=0, PC=4, CPSR=`0x60000000` (Z+C, V=0) | — | D (desbordamiento sin signo) |
| `a32-data-sub-imm-010` | `0xE2423001` | R2=8 | R3=7, PC=4, CPSR=0 | — | T `interprete_test.go:106-124` |
| `a32-data-subs-imm-011-cv` | `0xE2523001` | R2=`0x80000000` | R3=`0x7FFFFFFF`, PC=4, CPSR=`0x30000000` (C+V) | — | T `interprete_test.go:142-148` |
| `a32-cmp-reg-012-z` | `0xE1500001` | R0=5, R1=5 | PC=4, CPSR=`0x60000000` (Z+C) | — | T `interprete_test.go:158` |
| `a32-cmp-reg-013-n` | `0xE1500001` | R0=1, R1=2 | PC=4, CPSR=`0x80000000` (N) | — | T `interprete_test.go:159` |
| `a32-cmp-reg-014-v` | `0xE1500001` | R0=`0x80000000`, R1=1 | PC=4, CPSR=`0x30000000` (C+V) | — | T `interprete_test.go:160` |
| `a32-cmp-imm-015-z` | `0xE3500000` | R0=0 | PC=4, CPSR=`0x60000000` (Z+C) | — | T `interprete_test.go:161` |
| `a32-branch-b-016` | `0xEA000001` | PC=0, LR=0 | PC=`0x0C` (PC+8+4), LR=0 | — | T `interprete_test.go:181-189` |
| `a32-branch-bl-017-back` | `0xEBFFFFFE` | PC=`0x10`, LR=0 | PC=`0x10` (PC+8−8), LR=`0x14` | — | T `interprete_test.go:191-199` |
| `a32-ldst-ldr-word-018` | `0xE5904004` | R0=`0x40`, M[`0x44`]=`0xDEADBEEF` | R4=`0xDEADBEEF`, PC=4 | — | T `interprete_test.go:202-225` |
| `a32-ldst-str-word-019` | `0xE5804008` | R0=`0x40`, R4=`0xDEADBEEF` | M[`0x48`]=`0xDEADBEEF`, PC=4 | — | T `interprete_test.go:213-218` |
| `a32-ldst-ldr-word-020-neg` | `0xE5104004` | R0=`0x40`, M[`0x3C`]=`0x12345678` | R4=`0x12345678`, PC=4 | — | T `interprete_test.go:220-225` |
| `thumb16-data-mov-reg-021` | `0x4608` | R1=7, Thumb=true, PC=0 | R0=7, PC=2, CPSR=0 | — | T `interprete_test.go:297-311` |
| `thumb16-data-movs-imm-022` | `0x202A` | Thumb=true, PC=2 | R0=42, PC=4, CPSR sin N/Z (0) | — | T `interprete_test.go:312-323` |

Nota sobre 018–020: en el test se ejecutan encadenados con bases 0, 4 y 8, por
lo que los PC finales observados son 4, 8 y 12. Aislados con base 0, cada uno
avanza +4; ambas lecturas son la misma regla.

---

## 3. Casos límite

| ID / nombre | Opcode / disparador | Estado inicial | Estado final esperado | Evento | Cobertura |
| --- | --- | --- | --- | --- | --- |
| `a32-data-adds-reg-008-v` (desbordamiento **con signo**) | `0xE0902001` | R0=`0x7FFFFFFF`, R1=1 | R2=`0x80000000`, CPSR=`0x90000000` (N+V, C=0) | — | T regresión |
| `a32-data-adds-imm-009-c` (desbordamiento **sin signo**) | `0xE0902001` | R0=`0xFFFFFFFF`, R1=1 | R2=0, CPSR=`0x60000000` (Z+C, V=0) | — | D |
| `a32-cmp-imm-015-z` (**cero**) | `0xE3500000` | R0=0 | CPSR=`0x60000000` (Z=1, C=1) | — | T |
| `a32-branch-bl-017-back` (**salto negativo**) | `0xEBFFFFFE` | PC=`0x10` | PC=`0x10`, LR=`0x14`; imm24 sign-extend a −8 | — | T `decodificador_test.go:84-87` |
| `a32-ldst-ldr-word-023-unaligned` (**desalineado**) | `0xE5904004` | R0=`0x41` → dir `0x45` | `ErrDesalineado`, R4=0, PC=4; sin lectura | `memoria` | T `interprete_test.go:284-294` |
| `a32-ldst-ldr-word-024-oob` (**fuera de rango**) | `0xE5904004` | memoria 0x40, R0=`0x3C` → dir `0x40`, ancho 4 | `ErrFueraDeRango`, R4=0, PC=4 | `memoria` | T `interprete_test.go:270-282` |
| `a32-fetch-025-oob` (**captura fuera de rango**) | sin opcode: PC=`0x1000` | memoria 0x40 | `ErrFueraDeRango`, PC=`0x1004` | `memoria` | T `interprete_test.go:256-268` |
| `a32-data-noimpl-026-opcode` (**no soportada**) | `0xE0000000` (`AND r0,r0,r0`) | R0=`0x11` | R0=`0x11` intacto, PC=4, `ErrNoImplementado` | `no-implementado` | T `interprete_test.go:227-240` |
| `a32-data-noimpl-027-cond` (**condición no AL**) | `0x03A0002A` (`MOVEQ`) | R0=0 | R0=0 intacto, PC=4, `ErrNoImplementado` | `no-implementado` | T `interprete_test.go:242-253` |
| `a32-ldst-noimpl-028-forma` (formas de carga no soportadas) | `0xE5D04004` (LDRB), `0xE4904004` (post-index), `0xE5B04004` (writeback), `0xE0810011` (shift por registro) | — | `Valida=false`, `Tamano=4`, motivo no vacío | `no-implementado` si se ejecuta | T `decodificador_test.go:45-53` |
| `thumb16-noimpl-029-thumb2` (**prefijo 32 bits**) | `0xF000` | Thumb=true, PC=0 | PC=4 (descarta dos halfwords), `ErrNoImplementado` | `no-implementado` | T `interprete_test.go:325-339` |
| `thumb16-noimpl-030-16bit` (Thumb16 fuera del subconjunto) | `0x0000` (`LSLS r0,r0,#0`) | Thumb=true, PC=0 | PC=2, `ErrNoImplementado` | `no-implementado` | T `interprete_test.go:341-352` |
| `cpu-031-sin-estado` (intérprete sin registros o memoria) | N/A | `Registros=nil` o `Memoria=nil` | `ErrSinEstado`; PC no se modifica | `cpu` | C (mensaje en `interprete.go:57-60`; sin test) |

El orden de comprobación en memoria es: alineación (`direccion & 3`) antes que
rango (`cpu/interprete.go:163-173`). Un acceso `0x45` en una memoria de 0x40 se
informa como desalineado, no como fuera de rango; el vector debe esperar esa
categoría y no la otra.

---

## 4. Convención de nombres de archivo

Se mantiene el formato de `docs/PLAN-TESTS.md:124-141`:
`<destino>-<familia>-<forma>-<caso>[-bandera]`, en minúsculas y con guiones.

- `destino`: `a32`, `thumb16` o `cpu` (para casos sin opcode).
- `familia`: `data`, `branch`, `cmp`, `ldst`, `fetch`, `noimpl`.
- `forma`: `imm`, `reg`, `word`, `back`, `oob`, `unaligned`, `cond`, `ror`, `lsl2`, `rrx`.
- `caso`: tres dígitos, correlativos dentro de esta tabla (001–031).
- `bandera` opcional: `n`, `z`, `c`, `v`, cuando el caso existe para esa bandera.

Ubicación conceptual: `testdata/golden/cpu/<destino>/<id>.json`. El nombre del
archivo coincide exactamente con el `id` de las tablas; no se renombra un vector
para que «encaje» en un test. El contenido mínimo del fichero es
`id`, `destino`, `codificacion`, `registros_in`, `memoria_in`, `presupuesto`,
`salida_esperada`, `traza_esperada`, `origen` y `semilla` (§2.2 del plano).
Cambiar una expectativa dorada se explica en el informe; no se ajusta en silencio.

**Nombres reservados que aún no son implementables.** `a32-branch-cond-002-z`,
`a32-ldst-byte-*`, `thumb16-ldst-word-003` y `hle-trap-001` aparecen como
ejemplos conceptuales en `PLAN-TESTS.md`, pero hoy la ejecución condicional
distinta de AL se rechaza, no hay LDRB/STRB, no hay LDR/STR Thumb y no hay
interceptación HLE. No deben reutilizarse como si ya tuvieran expectativa
verificable: yacerán marcados `C` hasta que el subconjunto los incluya.

---

## 5. Comparación de resultados entre nativo, `wasip1` y navegador

**Instantánea canónica.** Para cada vector se ejecuta un número acotado de
pasos (`presupuesto`) y se serializa siempre en el mismo orden: `id`, `pc`
(hex de 8 dígitos), `cpsr` (hex de 8 dígitos), `regs[0..15]`, pares
`dirección → palabra` de la memoria tocada (ordenados por dirección) y lista
`[categoría, mensaje]` de eventos en orden de emisión. Hex en mayúsculas,
little-endian, sin espacios. Se comparan las instantáneas byte a byte: cero
tolerancia en registros, banderas, PC, memoria ni eventos.

| Destino | Comando base | Qué se compara |
| --- | --- | --- |
| Nativo | `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu` | Instantánea canónica completa |
| `wasip1` | `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env GOOS=wasip1 GOARCH=wasm go test -p 1 ./cpu` | La misma instantánea; reloj y aleatorio con semilla fija |
| Navegador `js/wasm` | `make build-js`, servir con `python3 -m http.server 8765 --directory web`, smoke headless | Misma instantánea expuesta por `window.NucleoUI` / debugger, más el frame |

**Procedimiento.** (1) ejecutar el vector aislado en cada destino; (2) volcar la
instantánea; (3) comparar contra el fichero dorado; (4) si hay divergencia,
reportar el `id`, el campo concreto y el destino. El puerto HTTP es siempre
8765 (`AGENTS.md` §4); no se abre un segundo servidor.

**Reglas de diagnóstico.**

1. Nativo ≠ `wasip1`: causa probable en el núcleo (`cpu`/`core`) o en una
   semilla no fijada. Se aísla el vector y se compara campo por campo.
2. Nativo = `wasip1` pero navegador ≠: causa probable en el adaptador
   (`platform`, glue JS o temporización); no se culpa al núcleo sin evidencia.
3. Diferencias permitidas: milisegundos por frame, tiempo de compilación del
   módulo, tamaño transferido y pausas de GC. Se documentan, nunca se igualan
   ni se usan para relajar una aserción de estado.
4. Si un vector depende de tiempo wall-clock, no es reproducible y no sirve
   para paridad.

**Límite real de este entorno (evidencia, no suposición).** El comando nativo
pasa; el de `wasip1` compila pero el binario no se ejecuta porque no hay runtime
WASI instalado; y no hay ejecutor de navegador headless. Por tanto la comparación
de los tres destinos es un **procedimiento definido, no ejecutado en esta
sesión**. Ver §7 para las salidas literales.

---

## 6. Criterio de aceptación de la Fase 3

La CPU queda verificada contra este catálogo cuando:

1. Los vectores `T` de la tabla de la §2 pasan en nativo con sus valores
   exactos, incluido `a32-data-adds-reg-008-v` con C=0.
2. Los vectores `D` se convierten en tests con expectativa calculada a mano
   (no regenerada ejecutando el emulador).
3. Los vectores `C` siguen marcados como conceptuales y no cuentan como fallo.
4. La instantánea canónica es idéntica en nativo y `wasip1` en cuanto exista un
   runtime WASI en el entorno; el smoke de navegador usa el puerto 8765.
5. Todo fallo se reporta con comando literal, salida literal, `id` del vector,
   destino y clasificación (del cambio / preexistente), según `PLAN-TESTS.md` §6.

D5 y D6 están CONFIRMADA: estas expectativas se escriben contra el contrato
observable de la CPU, con el intérprete como estrategia de V1/V3 y un solo hilo
cooperativo, sin suponer recompilación ni hilos.

---

## 7. Evidencia ejecutada en esta sesión

Comandos literales, ejecutados en `/home/rocky/Develop/Emular/IOS`:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu
ok  	nucleo/cpu	0.003s
```

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G env GOOS=wasip1 GOARCH=wasm go test -p 1 ./cpu
fork/exec /tmp/go-build969754714/b001/cpu.test: exec format error
FAIL	nucleo/cpu	0.101s
FAIL
```
(código de salida 1: la compilación funciona, pero no hay runtime WASI que
ejecute el `.test`; no es un fallo de los vectores ni del núcleo.)

```
command -v wasmtime wasmer wasmedge wasm3 node deno bun
```
(sin salida, código de salida 1: ninguno de esos ejecutables está instalado.)

Fuentes documentales leídas: `cpu/interprete.go`, `cpu/decodificador.go`,
`cpu/interprete_test.go`, `cpu/decodificador_test.go`, `docs/PLAN-TESTS.md`,
`Makefile`, `scripts/build.sh`, `scripts/test.sh`. No se ha leído código
externo ni clonado repositorio. No se han inventado opcodes: los hexadecimales
de las tablas están todos en esas fuentes del proyecto.
