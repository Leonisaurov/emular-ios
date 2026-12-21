# Handoff E — Regresión y robustez del loader (fuzzing acotado)

- Objetivo (Tarea E1): suite de regresión y robustez independiente del
  cargador: fuzzing acotado de loader/Mach-O/ZIP/IPA, límites de memoria y
  rutas, y entradas malformadas sin escapes fuera del sandbox ni cuelgues.
- Directorio de trabajo: `/data/home/Develop/Emular/IOS`, rama `main`, commits
  propios `f8c1f2ec` (tests) y `cc5e3222` (arreglo). Sin push. No se han
  tocado `docs/BACKLOG.json` ni `docs/REGISTRO.md` (los lleva el orquestador).
- Ya leído: `loader/` completo (`cargador.go`, `macho.go`, `fat.go`, `ipa.go`,
  `inventario.go`, `demo.go`, `dyld.go`) y sus siete archivos de test;
  `docs/PLAN-TESTS.md`. No se ha leído código externo ni se han usado IPA
  reales (D3).
- Restricciones cumplidas: un comando por tool-call, sin `&&`/`;`, todo
  comando pesado con `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M`, sin CDP, sin
  procesos en segundo plano, sin corpus en el repo, temporales sólo vía
  `t.TempDir()`.

## Targets existentes (`loader/fuzz_test.go`)

| Target | Firma | Cubre |
| --- | --- | --- |
| `FuzzLeerMachO` | `[]byte` | cabecera/load commands, segmentos, símbolos, rebase/bind/ObjC |
| `FuzzFAT` | `[]byte` | `SeleccionarSliceMachO`, `ArquitecturasMachO`, `MachOThin` |
| `FuzzLeerIPA` | `[]byte` | ZIP, rutas `..`/absolutas, nombres largos, `LeerIPA`, `ArquitecturasIPA`, `InventarioIPA` |
| `FuzzCargadorCargar` | `[]byte` | despacho JSON/Mach-O/IPA de `Cargador.Cargar` + `Aplicar` |
| `FuzzParsearInfoPlist` | `[]byte` | plist XML y binario, trailer, offsets, ciclos, abanicos |
| `FuzzLeerRebases` | `[]byte, uint32, uint32` | opcodes de rebase y ULEB truncados |
| `FuzzLeerEnlaces` | `[]byte, uint32, uint32` | opcodes de bind, flujo normal y perezoso |

Cómo ejecutarlos:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -run=^$ -fuzz=<nombre> -fuzztime=10s ./loader
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader
```

Semillas: vectores propios (`machoDePrueba`, `fatMixtoDePrueba`, `demoValida`,
`zipConEntradas`, `bplist*`) más truncaciones, longitudes disparatadas,
offsets fuera de rango, rutas con `..`, nombres de 4096 bytes y referencias
circulares. Los mínimos que reproducen fallos quedan como casos fijos en
`loader/robustez_test.go`. No hay `loader/testdata/fuzz/`: `find loader -type
f -path '*fuzz*'` sólo devuelve `loader/fuzz_test.go`.

## Qué se encontró

Cinco defectos reales, todos reproducidos con salida literal antes del arreglo
y cubiertos por test después:

1. `loader/ipa.go:157` (antes) — `makeslice: len out of range`: `numObjetos*tamOff`
   desbordaba `int` y permitía asignar 2^62 entradas.
2. `loader/ipa.go:222` (antes) — `index out of range [-72057594037927936]`: un
   offset de tabla negativo se usaba directamente como índice.
3. `loader/ipa.go:195` (antes) — `fatal error: stack overflow`: referencias
   circulares entre objetos del plist binario recursaban sin límite.
4. `loader/ipa.go:210` (antes) — `panic: test timed out after 3s`: un array de
  255 referencias al mismo objeto crecía exponencialmente aunque hubiera
   tope de profundidad.
5. `loader/ipa.go:113` (antes) — `panic: test timed out after 3s`: 100000
   claves XML sin `<string>` provocaban búsculas cuadráticas.

Además se corrigió defensivamente el desborde de `pos+1` en la longitud
extendida de arrays (`loader/ipa.go:189` antes). El primer
`FuzzParsearInfoPlist` mostró `execs: 141459 (0/sec)` durante ~6 s; tras
acotar el trabajo XML el mismo target terminó sin tramos a `0/sec`.

Salidas literales de los tres primeros fallos y de los dos timeouts, tabla de
arreglos y líneas exactas: `docs/PLAN-TESTS.md` §10.3.

## Arreglos aplicados (pequeños y locales, en `loader/ipa.go`)

- `numObjetos` se acota por división antes de multiplicar por `tamOff`.
- `offsets[ref]` y `offsets[raiz]` se validan también contra valores negativos.
- `textoObjeto` toma profundidad y comparte un presupuesto de 8192 visitas;
  tope de profundidad 32.
- `parsearInfoPlist` limita el recorrido a 4096 claves y busca el valor en una
  ventana de 1024 bytes.
- Longitud extendida de array exige `pos+1 < len(datos)`.

42 líneas añadidas, 12 quitadas. Ningún cambio fuera de `loader/` salvo
documentación.

## Seguridad

No hay zip slip: `LeerIPA` no extrae a disco, guarda los contenidos en un mapa
en memoria. `TestRobustezIPANoEscribeFueraDeSandbox` lo fija con un sandbox en
`t.TempDir()` y entradas `../`, absolutas y con `..` intercalado; la suite
pasa. No se han visto pánicos por desbordes en Mach-O/FAT tras fuzzearlos.

## Quedó propuesto (no arreglado, no confirmado como fallo)

`leerEntrada` (`loader/ipa.go:243`) limita el tamaño **declarado**
(`UncompressedSize64`, 64 MiB), no los bytes realmente descomprimidos por
`buf.ReadFrom`. Una entrada que mienta ese campo podría expandir mucho más en
memoria (zip bomb). Propuesta: contar bytes al leer con un límite real y
devolver `ErrIPANoValido` al superarlo. No apareció en el fuzzing acotado y
requiere decidir el límite correcto antes de tocarlo.

## Gate y estado

- `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader` →
  `ok nucleo/loader`.
- Los siete targets con `-fuzztime=10s` → `PASS` / `ok nucleo/loader`.
- `gofmt -l loader/`, `go vet ./loader` y `git status -sb` se reportan en el
  mensaje de cierre con su salida literal.
- Estado: **HECHO** con una propuesta abierta (límite real de descompresión).
  Siguiente vía concreta si se quiere cerrar esa propuesta: medir primero con
  un ZIP de tamaño declarado pequeño y contenido expandido, decidir el tope y
  añadir un test con `io.LimitReader`.

## E2 — tope a los bytes reales descomprimidos (2026-12-21)

- Objetivo: cerrar la propuesta de E1. `leerEntrada` (`loader/ipa.go:285`)
  comprobaba sólo `UncompressedSize64`, el valor **declarado** por el ZIP;
  ahora se acota también el flujo realmente descomprimido.
- Commit propio: `9eb3a5d3` (`loader: acotar bytes reales descomprimidos por
  entrada a 16 MiB (E2)`). Sin push. Sin tocar `docs/BACKLOG.json` ni
  `docs/REGISTRO.md`. Sin CDP, sin procesos en segundo plano.

### Medición y límite elegido

Comando (sólo lectura, Python `zipfile`) y salida literal:

```
python3 -c "... zipfile ... mm3freeipad.ipa ..."
entradas: 36
top 10 por tamano descomprimido:
     1238976  Payload/mm3freeipad.app/mm3freeipad
      262188  Payload/mm3freeipad.app/default16x16.tga
      ...
suma descomprimido: 4634012
maximo: 1238976
```

Las tres IPA de `web/ipa-ref/` miden: `mm3freeipad.ipa` 1.238.976 bytes
máximo, `manic2free.ipa` 2.653.904 bytes máximo, `manic2free-204.ipa`
887.680 bytes máximo. `limiteEntradaIPA = 16 << 20` (`loader/ipa.go:280`)
admite la entrada real más grande con >6x de holgura y baja el tope anterior
de 64 MiB (que se aplicaba sólo sobre lo declarado) a 16 MiB, tanto para el
valor declarado como para los bytes leídos.

Nota honesta sobre el toolchain y la cobertura: el `checksumReader` de
`archive/zip` de Go 1.27 (`$GOROOT/src/archive/zip/reader.go:294-309`) ya
devuelve `ErrFormat` cuando los bytes reales superan el declarado, así que el
ZIP que declara 1 MiB y expande 16 MiB+1 lo rechaza Go (`zip: not a valid zip
file`) antes de llegar al tope propio. El caso honesto de 16 MiB+1 se rechaza
en la **comprobación del tamaño declarado** (`loader/ipa.go:286`), también
antes de abrir la entrada. La rama del `io.LimitReader` (`loader/ipa.go:298`)
y la de `buf.Len()` (`loader/ipa.go:301`) son **defensa en profundidad**:
imponen un tope explícito de 16 MiB+1 aunque un futuro `archive/zip` u otra
ruta de lectura no acotara, pero con este toolchain **ningún test las
ejecuta**; se declaran como no cubiertas, no como probadas.

### Tests nuevos (`loader/robustez_test.go`)

- `zipConTamanoDeclarado` (`:231`) reescribe el campo de tamaño sin comprimir
  del directorio central (`PK\x01\x02`, offset 24).
- `TestRobustezEntradaDentroDelTope` (`:253`): 4 KiB se aceptan intactos.
- `TestRobustezEntradaSobreElTope` (`:267`): 16 MiB+1 declarados honestamente
  se rechazan con `ErrIPANoValido`.
- `TestRobustezEntradaQueMienteTamano` (`:284`): declara 1 MiB y descomprime
  16 MiB+1; comprueba que el ZIP miente, que `leerEntrada` devuelve error, que
  no devuelve bytes y que no tarda más de 2 s.
- `TestRobustezIPAConEntradaExpandida` (`:307`): Mach-O válido con relleno
  compresible por encima del tope; `LeerIPA` devuelve `ErrIPANoValido` sin
  pánico ni cuelgue.

Salida literal (`go test -count=1 -v -run
'TestRobustez(Entrada|IPAConEntradaExpandida)' ./loader`):

```
=== RUN   TestRobustezEntradaDentroDelTope
--- PASS: TestRobustezEntradaDentroDelTope (0.00s)
=== RUN   TestRobustezEntradaSobreElTope
    robustez_test.go:281: entrada sobre el tope rechazada: ipa: contenedor ZIP no válido: entrada declarada de 16777217 bytes supera el límite de 16777216
--- PASS: TestRobustezEntradaSobreElTope (0.01s)
=== RUN   TestRobustezEntradaQueMienteTamano
    robustez_test.go:304: entrada mentida rechazada: zip: not a valid zip file
--- PASS: TestRobustezEntradaQueMienteTamano (0.01s)
=== RUN   TestRobustezIPAConEntradaExpandida
--- PASS: TestRobustezIPAConEntradaExpandida (0.01s)
PASS
ok  	nucleo/loader	0.029s
```

### Regresión de la IPA real

Programa temporal en `/data/home/Develop/.tmp/e2-check/` (módulo con
`replace nucleo => /data/home/Develop/Emular/IOS`), **no** dentro del repo.
Salida literal de `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go run .`:

```
LeerIPA OK: bundle=mm3freeipad ejecutable=Payload/mm3freeipad.app/mm3freeipad arquitectura= archivos=36 recursos=34 contenidos=34 info=22
AImagen OK: entrada=0x3FD8 segmentos=3; Cargador.Cargar OK: entrada=0x3FD8 segmentos=3
```

34 contenidos y 22 claves Info: las cifras medidas en la crítica de E1 se
mantienen. La entrada más grande (1.238.976 bytes) cabe con holgura en 16 MiB.

### Gate

- `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`
  → `ok nucleo/loader 0.053s`, `ok nucleo/maquina 0.598s`.
- `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./loader` → sin salida.
- `gofmt -l loader/ipa.go loader/robustez_test.go` → sin salida.
- `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -run=^$ -fuzz=FuzzLeerIPA -fuzztime=5s ./loader`
  → `PASS`, `ok nucleo/loader 6.023s`, sin hallazgos (el fuzz generó 3 entradas
  interesantes nuevas en el caché, ninguna reprodujo un fallo).

Estado: **HECHO**. Sin deuda abierta en este frente.

## E3 — memoria en sesiones largas (2026-12-21)

- Objetivo: medir el crecimiento del heap en ventanas largas de ejecución y
  distinguir crecimiento estable (caché acotada) de fuga real, sin calificar de
  fuga lo que no se demuestre.
- Alcance: trabajo en `main`, sin push, sin tocar `docs/BACKLOG.json` ni
  `docs/REGISTRO.md`, sin CDP, sin procesos en segundo plano, un comando por
  tool-call y todo comando pesado con `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M`.
- Commit propio del test: `8aefae12` (`maquina: medir memoria en sesiones
  largas con criterio de fuga (E3)`); la documentación va en el commit
  siguiente. Sin arreglo, porque no hay fuga demostrada.

### Demo y método

`maquina/memoria_larga_test.go` (`package maquina`, nativo, sin GPU ni red)
usa una demo A32 propia `demo.nucleo.sesion-larga` con el formato JSON común
(`id`, `bundle`, `version`, `entry`, `segments`, `simbolos`): un run loop de
cuatro instrucciones que lee, incrementa y escribe una palabra en `0x100`.
Se deriva del patrón de `web/demos/jit-bucle.json`; la demo existente converge
en unos cientos de pasos y `Ejecutar` devuelve antes de tiempo, así que no sirve
para ventanas de cientos de miles. Las demos de `testdata/` (`demo_minima.json`,
`demo_v1.json`) son estáticas. El bucle propio no llama a SVC, no termina y
ejecuta de verdad cada paso: el test comprueba `m.Pasos` y el contador en
`0x100` al final de cada ventana.

Cinco ventanas de 200.000 pasos (1.000.000 en total), con dos `runtime.GC()`
y un `runtime.ReadMemStats` entre ventanas. Se registran HeapAlloc, HeapObjects,
TotalAlloc y NumGC, además de las longitudes de `Diag`, `SVCs`, `Mensajes`,
`heapMapa`, `heapBloques`, `colaToques` y `pilaMarcos`. Tras ejecutar cada
ventana se inyectan 10.000 eventos en `m.Diag` por la ruta real
`core.RegistroEventos.Evento`: el run loop solo no genera eventos, y esto
ejercita la caché conocida para comprobar que el criterio la clasifica como
acotada y no como fuga. `testing.Short()` omite el test;
`IOS_MEM_VENTANAS` e `IOS_MEM_PASOS` permiten acortarlo sin cambiar el criterio.

### Criterio predeclarado

Escrito en `maquina/memoria_larga_test.go:26-40`, antes de mirar la salida:
hay **fuga** sólo si en las tres últimas ventanas consecutivas HeapAlloc tras
GC crece más de `margenKiB = 128` KiB por ventana **y** el incremento no baja
respecto al de la ventana anterior (monotónico y sostenido, sin estabilización).
Si algún incremento está dentro del margen o los incrementos tienden a bajar,
el veredicto es **crecimiento estable**. `TotalAlloc` se informa como acumulado
y no decide: crece aunque no haya retención.

### Medición

Comando literal:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run '^TestMemoriaSesionLarga$' -v ./maquina
```

Salida literal (duración 71 ms):

```
=== RUN   TestMemoriaSesionLarga
    memoria_larga_test.go:142: demo=demo.nucleo.sesion-larga ventanas=5 pasos/ventana=200000 total=1000000 duración=71.180471ms
    memoria_larga_test.go:144: ventana | pasos     | HeapAlloc | HeapObjs | TotalAlloc | NumGC | diag | SVCs | msgs | heapMapa | bloques | cola | marcos
    memoria_larga_test.go:146:       0 |         0 |      1182 KiB |      555 |       2160 KiB |     2 |    4 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:146:       1 |    200000 |      1374 KiB |     4648 |       2805 KiB |     4 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:146:       2 |    400000 |      1374 KiB |     4650 |       3038 KiB |     6 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:146:       3 |    600000 |      1374 KiB |     4650 |       3271 KiB |     8 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:146:       4 |    800000 |      1374 KiB |     4650 |       3504 KiB |    10 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:146:       5 |   1000000 |      1375 KiB |     4650 |       3738 KiB |    12 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:182: VEREDICTO: crecimiento estable (no se demuestra fuga). Margen=128 KiB/ventana; caché acotada conocida: core/diagnostico.go:25 (maxEventos=4096) y maquina/maquina.go:1595,1604 (recorte a 1024)
--- PASS: TestMemoriaSesionLarga (0.07s)
PASS
ok  	nucleo/maquina	0.074s
```

### Veredicto

**Crecimiento estable; no se demuestra fuga.** El único salto (+192 KiB) ocurre
en la primera ventana, cuando el buffer circular de diagnóstico se llena a
4.096 eventos (`core/diagnostico.go:19-25`, `maxEventos = 4096` en `:25`): es
una caché conocida y acotada, no una fuga. De la ventana 1 a la 5 el heap tras
GC se mantiene en 1.374–1.375 KiB (variación 1 KiB) con 4.650 objetos, mientras
se ejecutan 800.000 pasos adicionales. `Diag` se estabiliza en 4.096 y las
demás estructuras (`SVCs`, `Mensajes`, `heapMapa`, `heapBloques`, `colaToques`,
`pilaMarcos`) permanecen vacías. `TotalAlloc` sube 233 KiB por ventana por los
10.000 mensajes temporales inyectados, que son recogidos por el GC: es
acumulado, no retención.

Límites del método, declarados para no sobreclaimar: es una prueba de
**tendencia**, no un benchmark de memoria absoluto ni una garantía de ausencia
de fugas. El margen de 128 KiB/ventana no detectaría una fuga más lenta que se
compense con recolocaciones del GC. No cubre `malloc`/`free` con
`IOS_HEAP_CANARIO=1` (`maquina/dyld.go:3128-3177`, `heapBloques` crece ahí),
ni el despacho de eventos UIKit, ni IPA reales. La siguiente vía concreta para
ampliar la cobertura sería repetir el mismo criterio con una IPA de referencia
y `IOS_TIMER_EVENTS=1`, no reinterpretar esta curva.

### Correcciones durante la escritura del test

Dos fallos propios antes de la medición, corregidos y documentados sin ocultarlos:
`maquina/memoria_larga_test.go:131` comparaba `uint32` con `uint64`
(`invalid operation ... mismatched types uint32 and uint64`), y la comprobación
de cordura esperaba `50001` donde el contador arranca en 0 y debe valer `50000`
(`ventana 1: contador = 50000, esperado 50001`). Ninguno afectó al motor.

### Gate

- `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina` →
  `ok  	nucleo/maquina	1.231s`.
- `gofmt -l maquina/memoria_larga_test.go` → sin salida (limpio tras `gofmt -w`).
- `git status -sb` se reporta con salida literal en el mensaje de cierre.

### Corrección obligatoria del crítico (Modo B, 2026-12-21)

El crítico APROBÓ CON CONDICIONES: la afirmación central (crecimiento estable,
sin fuga demostrada) resiste y el test no es trivial, pero confirmó tres
defectos. Se corrigen aquí **sin borrar ni reescribir** el bloque E3 anterior.

1. `IOS_MEM_VENTANAS=3` panickaba: el guard `len(mediciones) < 4` permitía
   `i-2 == -1` en el bucle del criterio. Ahora `criterioFugaMemoria`
   (`maquina/memoria_larga_test.go:82`) exige `len(mediciones) >= 5` (cuatro
   ventanas más la línea base) y devuelve una razón con el mínimo real; el test
   principal se salta antes de medir con un mensaje explícito (`:124`).
2. La resta del criterio era `uint64`: si el heap bajaba, envolvía y podía
   leerse como un crecimiento gigante. `incrementosMemoria` (`:70`) convierte a
   `int64` antes de restar. `TestCriterioFugaMemoria` (`:221`) fija cinco series
   sintéticas: descenso (`-100`), descenso brusco (`-400`), fuga sostenida
   (`true`), estable e insuficientes (razón con «4 ventanas»).
3. Las cifras varían entre ejecuciones. La tabla anterior quedó como registro
   histórico; la medición actual se reproduce abajo y se declara el rango.

Salida literal para ventanas cortas (sin pánico, `ok`/`SKIP`):

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_MEM_VENTANAS=3 go test -count=1 -p 1 -run '^TestMemoriaSesionLarga$' ./maquina
ok  	nucleo/maquina	0.003s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_MEM_VENTANAS=1 go test -count=1 -p 1 -run '^TestMemoriaSesionLarga$' ./maquina -v
=== RUN   TestMemoriaSesionLarga
    memoria_larga_test.go:125: IOS_MEM_VENTANAS=1: el criterio necesita al menos 4 ventanas (5 mediciones contando la línea base); se omiten las mediciones
--- SKIP: TestMemoriaSesionLarga (0.00s)
PASS
ok  	nucleo/maquina	0.002s
```
`IOS_MEM_VENTANAS=2` da el mismo `SKIP` con su valor. `IOS_MEM_VENTANAS=4`
ejecuta cuatro ventanas y da `ok  	nucleo/maquina	0.084s` con veredicto
«crecimiento estable».

Salida literal del test del descenso (extraído de la ejecución conjunta):

```
=== RUN   TestCriterioFugaMemoria/descenso
    memoria_larga_test.go:262: heaps=[1000 1200 1400 1300 1250] incrementos=[200 200 -100 -50] fuga=false razón=ventana 3: incremento -100 KiB (margen 128 KiB, anterior 200 KiB)
=== RUN   TestCriterioFugaMemoria/descenso_brusco
    memoria_larga_test.go:262: heaps=[100 300 500 100 300] incrementos=[200 200 -400 200] fuga=false razón=ventana 3: incremento -400 KiB (margen 128 KiB, anterior 200 KiB)
=== RUN   TestCriterioFugaMemoria/fuga_sostenida
    memoria_larga_test.go:262: heaps=[100 200 400 600 800] incrementos=[100 200 200 200] fuga=true razón=crecimiento monotónico y sostenido por encima del margen en las tres últimas ventanas
=== RUN   TestCriterioFugaMemoria/estable
    memoria_larga_test.go:262: heaps=[100 300 301 302 302] incrementos=[200 1 1 0] fuga=false razón=ventana 2: incremento 1 KiB (margen 128 KiB, anterior 200 KiB)
=== RUN   TestCriterioFugaMemoria/insuficientes
    memoria_larga_test.go:262: heaps=[100 300 500] incrementos=[200 200] fuga=false razón=se necesitan al menos 4 ventanas (5 mediciones contando la línea base), hay 2
--- PASS: TestCriterioFugaMemoria (0.00s)
```

Tabla actual (5 ventanas × 200.000 pasos), comando literal:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run '^TestMemoriaSesionLarga$' -v ./maquina
=== RUN   TestMemoriaSesionLarga
    memoria_larga_test.go:184: demo=demo.nucleo.sesion-larga ventanas=5 pasos/ventana=200000 total=1000000 duración=161.729759ms
    memoria_larga_test.go:186: ventana | pasos     | HeapAlloc | HeapObjs | TotalAlloc | NumGC | diag | SVCs | msgs | heapMapa | bloques | cola | marcos
    memoria_larga_test.go:188:       0 |         0 |      1177 KiB |      547 |       2154 KiB |     2 |    4 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:188:       1 |    200000 |      1368 KiB |     4642 |       2799 KiB |     4 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:188:       2 |    400000 |      1374 KiB |     4651 |       3038 KiB |     6 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:188:       3 |    600000 |      1374 KiB |     4652 |       3271 KiB |     8 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:188:       4 |    800000 |      1375 KiB |     4654 |       3504 KiB |    10 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:188:       5 |   1000000 |      1375 KiB |     4655 |       3738 KiB |    12 | 4096 |    0 |    0 |        0 |       0 |    0 |    0
    memoria_larga_test.go:213: VEREDICTO: crecimiento estable (no se demuestra fuga). Margen=128 KiB/ventana; caché acotada conocida: core/diagnostico.go:25 (maxEventos=4096) y maquina/maquina.go:1595,1604 (recorte a 1024); ventana 3: incremento 0 KiB (margen 128 KiB, anterior 6 KiB)
--- PASS: TestMemoriaSesionLarga (0.16s)
PASS
ok  	nucleo/maquina	0.164s
```

**Variabilidad observada** en cuatro ejecuciones (incluidas la del crítico):
línea base 1175–1182 KiB, ventanas 1–5 entre 1367–1375 KiB, HeapObjects
final 4642–4655, NumGC final 12. El GC y el estado del proceso hacen que las
cifras absolutas cambien; lo estable es la **tendencia** (un solo salto al
llenar la caché de diag y después incrementos de 0–6 KiB, muy por debajo
del margen de 128 KiB). El veredicto no depende de la cifra absoluta.

Gate tras la corrección: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test
-count=1 -p 1 ./maquina` → `ok  	nucleo/maquina	0.756s`;
`gofmt -l maquina/memoria_larga_test.go` → sin salida. Sin push,
sin tocar `docs/BACKLOG.json` ni `docs/REGISTRO.md`. Commit nuevo del test:
`157e723d`; la documentación va en el commit siguiente.
