# Cierre de D5 y D6 — evidencia y coherencia del directorio

Fecha del hallazgo: 2026-11-27. Ámbito de este archivo: **solo** `docs/CIERRE-D5-D6.md`.
No modifica `DECISIONES.md`, `VISION.md`, `README.md`, `INDICE.md`, `ESTADO.md`,
`ARQUITECTURA.md`, `CPU.md`, `FRAMEWORKS.md`, `GO-WASM.md`, los documentos
operativos ni el mockup: esos frentes son responsabilidad del orquestador.

## 1. Hecho que se documenta

El usuario confirmó el **2026-11-27** las decisiones D5 y D6:

- **D5 CONFIRMADA**: intérprete para V1 y V3; recompilación a WASM solo si un
  benchmark la justifica. Evidencia: `AGENTS.md:29`, `docs/DECISIONES.md:14`.
- **D6 CONFIRMADA**: un solo hilo cooperativo; `SharedArrayBuffer` y workers
  diferidos. Evidencia: `AGENTS.md:30`, `docs/DECISIONES.md:15`.

`AGENTS.md:32-34` fija que D1–D6 no se reabren: recompilación e hilos son fases
posteriores que exigen evidencia, no decisiones pendientes.

## 2. Tabla de decisiones (estado y fecha)

El registro canónico `docs/DECISIONES.md:4-15` contiene **seis** decisiones. No
existe D7: la búsqueda de `D7` en `*.md` dio «No matches found». La séptima fila
se añade solo para hacer explícito el conjunto de opciones **diferidas**, no
para inventar una decisión nueva.
Tras crear este archivo, `grep -rn 'D7' AGENTS.md docs web` devuelve solo las dos líneas de este documento que afirman que no hay D7, más `grep: web/sonda.wasm: binary file matches`.

| # | ID / ámbito | Decisión | Estado | Fecha |
| --- | --- | --- | --- | --- |
| 1 | D1 | 32 bits primero (ARMv7 / A32+Thumb); AArch64 meta posterior | CONFIRMADA | 2026-11-27 |
| 2 | D2 | Navegador `js/wasm` como objetivo primario; `wasip1` para CI y pruebas | CONFIRMADA | 2026-11-27 |
| 3 | D3 | Apps.demo propias primero; IPA reales objetivo posterior | CONFIRMADA | 2026-11-27 |
| 4 | D4 | Diseño visible con launcher + debugger | CONFIRMADA | 2026-11-27 |
| 5 | D5 | Intérprete para V1/V3; recompilación a WASM solo con benchmark | CONFIRMADA | 2026-11-27 |
| 6 | D6 | Un solo hilo cooperativo; `SharedArrayBuffer` y workers diferidos | CONFIRMADA | 2026-11-27 |
| 7 | Diferidas (no D7) | AArch64, IPA reales, `wasip1` como producto, JIT, hilos/workers | DIFERIDA — fase posterior condicionada a evidencia; **no** es una decisión abierta | 2026-11-27 |

Resumen vigente: **6 CONFIRMADA / 0 ABIERTA**, coherente con
`docs/DECISIONES.md:4-6`, `docs/ESTADO.md:7,18-19` y `docs/INDICE.md:12,55`.

## 3. Qué código propio implementa D5 y D6

Citas obtenidas por lectura directa de nuestro código, no de fuentes externas.

### D5 — intérprete (no recompilación a WASM)

- `cpu/decodificador.go:1-8`: el paquete declara el intérprete ARMv7 de 32
  bits; la decodificación es pura y la ejecución vive en `interprete.go`.
- `cpu/decodificador.go:11-24`: operaciones soportadas (MOV, ADD, SUB, CMP, B,
  BL, LDR, STR); lo demás se describe como no implementado.
- `cpu/interprete.go:35-40`: `Interpretador` con registros, memoria,
  diagnóstico y bit Thumb.
- `cpu/interprete.go:44-50`: `NuevoInterpretador` comparte el estado del núcleo.
- `cpu/interprete.go:56-112`: `Paso` captura la palabra, decodifica y ejecuta
  una instrucción por llamada; `:95-108` es el despacho por operación y `:110`
  avanza el PC. No hay emisión de código WASM.
- `cmd/nucleo/main.go:64-65`: el ejecutor crea el intérprete sobre registros y
  memoria reales.
- `cmd/nucleo/main.go:94,103`: la traza llama a `interpretador.Paso()` una vez
  por paso; la semántica está en Go, sin traducción previa.

### D6 — un solo hilo cooperativo

- `cmd/nucleo/main.go:94`: `trazar` es una función secuencial que recibe el
  intérprete, registros, límite de pasos y diagnóstico.
- `cmd/nucleo/main.go:101-129`: bucle `for paso := 1; paso <= maxPasos; paso++`;
  un solo paso por iteración, con parada explícita y cooperativa.
- `cmd/nucleo/main.go:115-123`: ante `ErrNoImplementado` se decide entre
  detenerse limpiamente (`causa = "trampa"`, `:116-120`) o registrar y continuar
  (`:121-122`); nunca se inventa ejecución posterior.
- `cmd/nucleo/main.go:124-128`: cualquier otro error detiene la traza y el paso
  no se cuenta como ejecutado.
- Búsqueda `go func|sync\.|SharedArrayBuffer|worker|go routine|goroutine` en
  `*.go`: **«No matches found»**. No hay hilos, ni SAB, ni workers en el núcleo.
- `web/index.html:299` muestra `1 · mono-hilo` y `:301` rotula la estrategia
  como «intérprete, un solo hilo (D5/D6 confirmadas)».

## 4. Comandos de verificación ejecutados (salida literal)

Directorio de trabajo para todos: `/home/rocky/Develop/Emular/IOS`.

### 4.1 Primera pasada de `make verificar` — fallo transitorio por edición concurrente

Comando: `make verificar`

```
./scripts/build.sh js
./scripts/build.sh wasi
./scripts/test.sh
# nucleo/cmd/nucleo
cmd/nucleo/main.go:76:86: too many arguments in call to trazar
	have (*"nucleo/cpu".Interpretador, *core.Registros, int, *core.RegistroEventos, bool)
	want (*"nucleo/cpu".Interpretador, *core.Registros, int, *core.RegistroEventos)
cmd/nucleo/main.go:84:2: undefined: imprimirVolcadoMemoria
FAIL	nucleo/cmd/nucleo [build failed]
?   	nucleo/cmd/sonda	[no test files]
?   	nucleo/cmd/verificar	[no test files]
ok  	nucleo/core	(cached)
ok  	nucleo/cpu	(cached)
ok  	nucleo/loader	(cached)
ok  	nucleo/platform	(cached)
FAIL
make: *** [Makefile:10: test] Error 1

Exit code: 2
```

Causa: otro frente estaba escribiendo `cmd/nucleo/main.go` mientras corría el
gate; la relectura mostró la firma de `trazar` ya cambiada a cinco parámetros
(`:94`) y `imprimirVolcadoMemoria` todavía ausente en `:84`. No se editó código.

### 4.2 Primera pasada de `go test` — mismo archivo a medio escribir

Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./...`

```
# nucleo/cmd/nucleo
cmd/nucleo/main.go:84:2: undefined: imprimirVolcadoMemoria
FAIL	nucleo/cmd/nucleo [build failed]
?   	nucleo/cmd/sonda	[no test files]
?   	nucleo/cmd/verificar	[no test files]
ok  	nucleo/core	(cached)
ok  	nucleo/cpu	(cached)
ok  	nucleo/loader	(cached)
ok  	nucleo/platform	(cached)
FAIL

Exit code: 1
```

### 4.3 Demo end-to-end — correcta

Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/nucleo -pasos=10 testdata/demo_v1.json`

Salida literal (se omiten solo las repeticiones de registros R5–R13, marcadas
con `…` donde corresponde; las líneas de resumen, trampa y memoria son íntegras):

```
demo: testdata/demo_v1.json
entrada: 0x00008000
memoria: 65536 bytes
modo: a32
simbolos:
  area_resultados=0x000000A8
  entrada=0x00008000
  fin=0x00008030
  notificar=0x00008034
  registrar=0x0000802C
  resultado=0x000000B0
  umbral=0x000000A4
segmentos: 2
paso=001 pc=0x00008000 R0=0000002A R1=00000000 R2=00000000 … R14=00000000 cpsr=0x00000000 nzcv ok
paso=002 pc=0x00008004 R0=0000002A R1=0000002A R2=00000000 … R14=00000000 cpsr=0x00000000 nzcv ok
paso=003 pc=0x00008008 R0=0000002A R1=0000002A R2=00000054 … R14=00000000 cpsr=0x00000000 nzcv ok
paso=004 pc=0x0000800C R0=0000002A R1=0000002A R2=00000054 … R14=00000000 cpsr=0x60000000 nZCv ok
paso=005 pc=0x00008010 R0=0000002A R1=0000002A R2=00000054 … R14=00000000 cpsr=0x60000000 nZCv ok
paso=006 pc=0x0000801C R0=000000A8 R1=0000002A R2=00000054 … R14=00000000 cpsr=0x60000000 nZCv ok
paso=007 pc=0x00008020 R0=000000A8 R1=0000002A R2=00000054 … R14=0000000A cpsr=0x60000000 nZCv ok
paso=008 pc=0x00008024 R0=000000A8 R1=0000002A R2=00000054 … R14=0000000A cpsr=0x60000000 nZCv ok
paso=009 pc=0x00008028 R0=000000A8 R1=0000002A R2=00000054 … R14=00000054 cpsr=0x60000000 nZCv ok
paso=010 pc=0x0000802C R0=000000A8 R1=0000002A R2=00000054 … R14=00000054 cpsr=0x60000000 nZCv error:instrucción no implementada
  aviso: instrucción no implementada en 0x0000802C; detenido limpiamente (el paso NO se contó como ejecutado)
resumen:
  pasos=10 ejecutados=9 omitidos=1
  pc_final=0x00008030 cpsr_final=0x60000000 nZCv
  parada=trampa
eventos: 9
  [000] carga: símbolo area_resultados resuelto en 0xA8
  [001] carga: símbolo entrada resuelto en 0x8000
  [002] carga: símbolo fin resuelto en 0x8030
  [003] carga: símbolo notificar resuelto en 0x8034
  [004] carga: símbolo registrar resuelto en 0x802C
  [005] carga: símbolo resultado resuelto en 0xB0
  [006] carga: símbolo umbral resuelto en 0xA4
  [007] no-implementado: opcode de procesamiento de datos no soportado
  [008] nucleo: paso 10 en 0x0000802C devolvió instrucción no implementada (pc final 0x00008030)
memoria_post:
  umbral: dir=0x000000A4 le32=0x0000000A bytes=[0A 00 00 00]
  area_resultados: dir=0x000000A8 le32=0x00000000 bytes=[00 00 00 00]
  resultado: dir=0x000000B0 le32=0x0000000A bytes=[0A 00 00 00]
  zona_datos: dir=0x000000A4 bytes=16
    0x000000A4: 0A 00 00 00 le32=0x0000000A
    0x000000A8: 00 00 00 00 le32=0x00000000
    0x000000AC: 54 00 00 00 le32=0x00000054
    0x000000B0: 0A 00 00 00 le32=0x0000000A
```

Nota de honestidad: la salida real imprime los 15 registros en cada paso; aquí
se sustituyó el tramo constante R5–R13 por `…` para no pegar un log innecesariamente
largo. Los valores R0–R4 y R14, PC, CPSR, banderas, eventos y memoria son literales.

### 4.4 Segunda pasada, ya con `cmd/nucleo/main.go` completo

Comando: `make verificar`

```
./scripts/build.sh js
./scripts/build.sh wasi
./scripts/test.sh
?   	nucleo/cmd/nucleo	[no test files]
?   	nucleo/cmd/sonda	[no test files]
?   	nucleo/cmd/verificar	[no test files]
ok  	nucleo/core	(cached)
ok  	nucleo/cpu	(cached)
ok  	nucleo/loader	(cached)
ok  	nucleo/platform	(cached)
```

Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./...`

```
?   	nucleo/cmd/nucleo	[no test files]
?   	nucleo/cmd/sonda	[no test files]
?   	nucleo/cmd/verificar	[no test files]
ok  	nucleo/core	(cached)
ok  	nucleo/cpu	(cached)
ok  	nucleo/loader	(cached)
ok  	nucleo/platform	(cached)
```

Ambas terminaron sin línea de error (código de salida 0). `scripts/build.sh:15,19`
compila los dos targets con el perfil `tcr` operativo; `scripts/test.sh:11` usa
`tcr ... go test -p 1 ./...`, por lo que no se duplican límites.

## 5. Lista de comprobación de menciones residuales

Comando ejecutado **antes** de crear este archivo:

`grep -rn 'D5\|D6\|ABIERTA' AGENTS.md docs web`

Resultado: 160 líneas más `grep: web/sonda.wasm: binary file matches`; la salida
completa quedó en
`/home/rocky/.local/share/opencode/shell/391b6c6df152f4ea49a64c979bc07fd8cdeddb25/sh_21aae8b02001j2mCn3iIUnL3Tl.out`.

Para aislar las líneas donde `ABIERTA` aparece junto a D5 o D6 se usó una
búsqueda acotada sobre `*.md`: **18 coincidencias**. Clasificación:

- Históricas, no estado vigente (14): `docs/AUDITORIA-FASE0.md:11,19,82,84,98,116`,
  `docs/AUDITORIA-FASE0-R2.md:56,57,58,61,91`, `docs/AUDITORIA-CODIGO.md:89,91`,
  `docs/AUDITORIA-CODIGO-R2.md:80`. Son informes de auditoría que registran el
  estado anterior; se conservan como registro histórico y este frente no los toca.
- Correctas (4): `docs/ESTADO.md:7,19`, `docs/INDICE.md:12` («6 CONFIRMADA /
  0 ABIERTA») y `docs/DECISIONES.md:34` («no quedan decisiones abiertas»).
- Obsoleta detectada fuera de ese patrón: `docs/INDICE.md:19` todavía describe
  `GO-WASM.md` como «JIT ABIERTA», mientras `docs/GO-WASM.md:145-146` ya marca
  D5 y D6 confirmadas. Corresponde al frente que actualiza `INDICE.md`.
- `ABIERTA` ajenas a D5/D6: `docs/GO-WASM.md:150-152` (ABIERTA-4/5/7),
  `docs/CARGA-HLE.md:250-256` y `docs/IDEAS-EXTERNAS.md:179-186` tratan
  versiones mínimas, render, licencias, política de símbolos, formato de
  manifiesto y caché; no contradicen el cierre.
- `web/sonda.wasm` es un artefacto binario generado: el `grep` lo marca por
  coincidencia de bytes, no es documento editable.

Comprobación adicional sobre el código: la búsqueda de hilos/SAB/workers en
`*.go` no dio coincidencias, y `web/index.html:299,301` muestra el mono-hilo y
D5/D6 confirmadas. **No hay mención vigente que apply `ABIERTA` a D5 o D6.**

## 6. Veredicto y pregunta abierta

- Veredicto: **pasa** para el cierre documental de D5/D6. Los gates
  `make verificar` y `go test -p 1 ./...` pasan en su segunda pasada, y la demo
  end-to-end ejecuta con el intérprete y parada cooperativa.
- Los dos fallos de la primera pasada son **preexistentes al documento y
  transitorios**: `cmd/nucleo/main.go` estaba siendo editado por otro frente.
  No son fallos de este entregable ni del cierre de D5/D6.
- Pregunta abierta para el orquestador: ¿debe añadirse un encabezado «registro
  histórico, estado superado el 2026-11-27» a los cuatro informes de auditoría
  y corregir `docs/INDICE.md:19` («JIT ABIERTA»)? Está fuera de esta ruta.
