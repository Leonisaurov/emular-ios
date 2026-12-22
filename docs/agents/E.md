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

## E4 — criterio de memoria en IPA real y en `heapBloques` con canario (2026-12-21)

- Objetivo: llevar el criterio de E3 a los dos casos que E3 declaró fuera de
  alcance: IPA real con `IOS_TIMER_EVENTS=1` y `heapBloques` con
  `IOS_HEAP_CANARIO=1`.
- Alcance: `main`, sin push, sin tocar `docs/BACKLOG.json` ni
  `docs/REGISTRO.md`, sin CDP, sin procesos en segundo plano, un comando por
  tool-call, pesadas con `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M`.
- Commits: `63e47e39` (`maquina: medir memoria de IPA real con timer y
  heapBloques canario (E4)`), `5483a665` (registrar HeapAlloc de Go por ventana
  en el test del canario) y el de esta documentación. No se han reescrito
  commits.

### Viabilidad de la IPA real (no hizo falta la demo alternativa)

Sí fue viable cargar `web/ipa-ref/mm3freeipad.ipa` de forma nativa: el mismo
camino que `cmd/ipaejecutar/main.go:801-910` (`loader.LeerIPA` en
`loader/ipa.go:42`, `loader.CargarMachO` en `loader/macho.go:771`,
`Maquina.Cargar` en `maquina.go:724-752`, `CargarRecursos` en
`maquina.go:782` y perfil iPad 768×1024 en `main.go:899-905`). Sin wasm, sin
GPU (render HLE software) y sin red: 3.363 símbolos, entrada `0x3FD8`,
68.360.128 bytes de RAM emulada (margen `0x4000000` de `main.go:826`) y
800.352 pasos en 93–134 ms. Con el timer, `maquina.go:1024-1041` inició UIKit
y la vista real `EAGLView`; por tanto **no se usó la demo de sustitución** que
E3 preveía para el caso inviable.

Dos condiciones de medición que importan:

1. `IOS_TIMER_EVENTS` se lee en `maquina.go:141` al inicializar el paquete y
   `IOS_HEAP_CANARIO` en `dyld.go:126`: hay que pasarlos con `env ... go test`,
   no con `t.Setenv`. Los tests se omiten con `SKIP` explícito si faltan.
2. `web/ipa-ref/` está en `.gitignore:16,20`: si la IPA privada no está en el
   checkout, el test se omite con `Skipf` y la razón literal
   (`maquina/memoria_ipa_canario_test.go:127-134`).

### Criterio predeclarado (E4)

Escrito en `maquina/memoria_ipa_canario_test.go:16-49` antes de mirar las
mediciones. Se reutiliza sin cambios el de E3: doble `runtime.GC()` y
`ReadMemStats` entre ventanas, resta firmada `int64`, margen 128 KiB y al
menos 4 ventanas; hay fuga sólo si los tres últimos incrementos superan el
margen y no bajan. Para `heapBloques` la serie se mide en **bytes exactos** y
el margen se convierte a 131.072 bytes: la lógica del criterio
(`criterioFugaConMargen`, `:93`) es idéntica a `criterioFugaMemoria`
(`memoria_larga_test.go:82`). Los tests se omiten con `testing.Short()` y
aceptan `IOS_MEM_VENTANAS`, `IOS_MEM_PASOS` e `IOS_CANARIO_BLOQUES`.

### Caso A — IPA real con `IOS_TIMER_EVENTS=1` (sin canario)

Comando literal:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_TIMER_EVENTS=1 go test -count=1 -p 1 -run '^TestMemoriaIPARealTimerEventos$' -v -timeout 300s ./maquina
```

Salida literal:

```
=== RUN   TestMemoriaIPARealTimerEventos
    memoria_ipa_canario_test.go:154: ipa=mm3freeipad.ipa bundle=mm3freeipad entrada=0x3FD8 memoria=68360128 símbolos=3363 timerEventos=true vista="EAGLView" ventanas=5 pasos/ventana=200000 total=800352 duración=93.452898ms
    memoria_ipa_canario_test.go:157: ventana | pasos     | HeapAlloc | HeapObjs | TotalAlloc | NumGC | diag | SVCs | msgs | heapMapa | bloques | cola | marcos
    memoria_ipa_canario_test.go:157:       0 |         0 |    117749 KiB |    14015 |     149644 KiB |     7 | 3997 |    0 |    0 |        0 |       0 |    0 |      0
    memoria_ipa_canario_test.go:157:       1 |       355 |    117755 KiB |    14113 |     149653 KiB |     9 | 4096 |   32 |    0 |        0 |       0 |    0 |      0
    memoria_ipa_canario_test.go:157:       2 |    200354 |    117748 KiB |    13916 |     149711 KiB |    11 | 4096 |  176 |    0 |       52 |       0 |    0 |      0
    memoria_ipa_canario_test.go:157:       3 |    400352 |    117606 KiB |    12854 |     150136 KiB |    13 | 4096 | 5300 |    0 |       66 |       0 |    0 |      0
    memoria_ipa_canario_test.go:157:       4 |    600352 |    117662 KiB |    12855 |     151041 KiB |    15 | 4096 | 1835 |    0 |       66 |       0 |    0 |      0
    memoria_ipa_canario_test.go:157:       5 |    800352 |    117734 KiB |    12856 |     152000 KiB |    17 | 4096 | 5247 |    0 |       66 |       0 |    0 |      0
    memoria_ipa_canario_test.go:162: VEREDICTO: crecimiento estable (no se demuestra fuga) en IPA real con IOS_TIMER_EVENTS=1. Margen=128 KiB/ventana, resta int64, 5 ventanas; ventana 3: incremento -142 KiB (margen 128 KiB, anterior -7 KiB)
--- PASS: TestMemoriaIPARealTimerEventos (0.17s)
PASS
ok  	nucleo/maquina	0.176s
```

**Veredicto A: crecimiento estable; no se demuestra fuga.** HeapAlloc tras GC
sigue 117.606–117.755 KiB en las cinco ventanas (variación 149 KiB, con un
descenso de 142 KiB en la ventana 3); los tres últimos incrementos son
−142, +56 y +72 KiB, así que el primero ya cae bajo el margen de 128 KiB.
HeapObjects baja de 14.113 a 12.854 en la ventana 3 y luego se mantiene en
12.854–12.856 con 400.000 pasos más. `Diag` se fija en 4.096
(`core/diagnostico.go:25`); `heapMapa` se estabiliza en 66; `SVCs` oscila
entre 176 y 5.300 pero la cola se recorta a 1.024 al superar 8.192
(`maquina.go:1591-1596`), así que está acotada. `TotalAlloc` sube
~500–900 KiB por ventana: es acumulado, no retención. La primera ventana
avanza 355 pasos de los 200.000 pedidos (arranque de UIKit/resources; las
cuatro siguientes sí suman 200.000 cada una): es warm-up y el criterio lo
excluye al decidir sobre los tres últimos incrementos.

Con ambas variables activas (`IOS_TIMER_EVENTS=1 IOS_HEAP_CANARIO=1`) la IPA
da la misma tendencia de HeapAlloc (117.742 → 117.753 → 117.748 → 117.606 →
117.662 → 117.734 KiB) y `heapBloques` 0 → 53 → 66 → 70 → 70 → 70: el registro
de canario de la IPA se llena y se estabiliza, sin crecimiento sostenido.

### Caso B — `heapBloques` con `IOS_HEAP_CANARIO=1`

Comando literal:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 -run '^TestMemoriaHeapBloquesCanario$' -v -timeout 300s ./maquina
```

Salida literal tras la corrección de unidades (ver más abajo):

```
=== RUN   TestMemoriaHeapBloquesCanario
    memoria_ipa_canario_test.go:262: canario=IOS_HEAP_CANARIO=1 sizeof(BloqueHeap)=12 bytes bloques/ventana=20000 ventanas=5 pasos/ventana=200000 duración=54.559128ms
    memoria_ipa_canario_test.go:264: ventana | pasos     | bloques*12 | HeapObjs | TotalAlloc | NumGC | diag | SVCs | msgs | heapMapa | bloques | cola | marcos
    memoria_ipa_canario_test.go:264:       0 |         0 |        12 bytes |      566 |      16434 KiB |     4 |    8 |    0 |    0 |        0 |       1 |    0 |      0
    memoria_ipa_canario_test.go:264:       1 |    200000 |    240012 bytes |     4656 |      18872 KiB |     6 | 4096 |    0 |    0 |        0 |   20001 |    0 |      0
    memoria_ipa_canario_test.go:264:       2 |    400000 |    480012 bytes |     4658 |      21149 KiB |     8 | 4096 |    0 |    0 |        0 |   40001 |    0 |      0
    memoria_ipa_canario_test.go:264:       3 |    600000 |    720012 bytes |     4658 |      22745 KiB |    10 | 4096 |    0 |    0 |        0 |   60001 |    0 |      0
    memoria_ipa_canario_test.go:264:       4 |    800000 |    960012 bytes |     4658 |      25701 KiB |    12 | 4096 |    0 |    0 |        0 |   80001 |    0 |      0
    memoria_ipa_canario_test.go:264:       5 |   1000000 |   1200012 bytes |     4659 |      28026 KiB |    14 | 4096 |    0 |    0 |        0 |  100001 |    0 |      0
    memoria_ipa_canario_test.go:265: HeapAlloc de Go por ventana (KiB): [10335 10847 11143 11295 11727 12024]
    memoria_ipa_canario_test.go:268: VEREDICTO DEL CRITERIO: FUGA/ACUMULACIÓN SOSTENIDA en el registro heapBloques (crecimiento monotónico y sostenido por encima de 131072 bytes en las tres últimas ventanas). CAUSA LOCALIZADA: dyld.go:3143 y dyld.go:3176 hacen append en malloc/calloc; dyld.go:3180-3182 (_free) no elimina entradas. No es fuga del heap simulado: heapMapa=0, heapGo=12024 KiB; es un registro de diagnóstico append-only.
--- PASS: TestMemoriaHeapBloquesCanario (0.06s)
PASS
ok  	nucleo/maquina	0.067s
```

Variabilidad observada: otra ejecución del mismo comando dio 4.665 objetos en
la ventana 5 y 106,9 ms de duración. Lo estable es la tendencia, no la cifra
absoluta.

**Veredicto B: el criterio marca FUGA/ACUMULACIÓN SOSTENIDA en el registro, con
240.000 bytes por ventana en las cinco ventanas** (12 → 240.012 → 480.012 →
720.012 → 960.012 → 1.200.012; incrementos de 240.000 bytes, casi el doble del
margen de 131.072 bytes). La causa está localizada y es de diseño: `malloc`
(`dyld.go:3128-3145`) y `calloc` (`dyld.go:3162-3177`) hacen `append` a
`m.heapBloques` sin límite, y `_free` (`dyld.go:3180-3182`) no elimina la
entrada. El heap de Go también sube de 10.335 a 12.024 KiB (+512, +296, +152,
+432, +297 KiB por ventana), compatible con los 240 KiB de datos del registro
más la sobreasignación de `append` y la caché de diag; **no es una fuga del
heap simulado**: con el asignador bump de la demo (`heap.go:26-34`) `free` no
libera (`heap.go:110-112`) y `heapMapa` queda en 0, sin bloques vivos
creciendo. No se aplicó arreglo: acotar el registro (anillo de N entradas) o
borrar al liberar cambiaría la semántica de `CanariosRotos`/`BloqueDe`
(`maquina.go:417-431`), usada por `cmd/ipaejecutar/main.go:2868`. Se propone
como tarea específica con test, no como cambio local seguro.

Hallazgo secundario sin arreglar: con canario, `pedido += 16`
(`dyld.go:3129`) y el canario se escribe en `dir+longitud .. +16`
(`dyld.go:3139-3142`), donde `longitud = alinearHeap(pedido)` es ya el tamaño
reservado por `reservarHeap` (`heap.go:47,53`). Con el asignador bump esa
franja es la siguiente asignación. No se toca porque es diagnóstico ajeno a
esta medición y merece su propio test de regresión.

### Corrección durante la medición (no oculta)

La primera ejecución del caso B expresó el registro en KiB truncados: 20.000
bloques × 12 bytes = 240.000 bytes = 234,375 KiB, que el redondeo alternó
234/235. Como el criterio exige incrementos no decrecientes, los incrementos
234/235/234 dieron **falso negativo** («crecimiento estable»):

```
    memoria_ipa_canario_test.go:247: VEREDICTO DEL CRITERIO: crecimiento estable en heapBloques (no se demuestra acumulación sostenida): ventana 4: incremento 234 KiB (margen 128 KiB, anterior 235 KiB)
```

La medición se repitió en bytes exactos con el margen convertido (131.072
bytes), sin tocar la lógica del criterio; `TestCriterioFugaConMargen`
(`maquina/memoria_ipa_canario_test.go:281`) fija ahora los tres casos:
acumulación constante → fuga, descenso → no fuga, serie corta → no fuga. Es un
cambio de unidad de medida, no un reintento con otra semilla.

### Gate y límites

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina
ok  	nucleo/maquina	0.709s

gofmt -l maquina/memoria_ipa_canario_test.go
(sin salida)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_TIMER_EVENTS=1 IOS_HEAP_CANARIO=1 IOS_MEM_VENTANAS=3 go test -count=1 -p 1 -run 'TestMemoriaIPARealTimerEventos|TestMemoriaHeapBloquesCanario' -v ./maquina
=== RUN   TestMemoriaIPARealTimerEventos
    memoria_ipa_canario_test.go:160: IOS_MEM_VENTANAS=3: el criterio necesita 4 ventanas (5 mediciones); se omiten las mediciones
--- SKIP: TestMemoriaIPARealTimerEventos (0.08s)
=== RUN   TestMemoriaHeapBloquesCanario
    memoria_ipa_canario_test.go:200: IOS_MEM_VENTANAS=3: el criterio necesita 4 ventanas (5 mediciones); se omiten las mediciones
--- SKIP: TestMemoriaHeapBloquesCanario (0.00s)
PASS
ok  	nucleo/maquina	0.092s
```

Límites: es una prueba de tendencia con margen de 128 KiB (o 131.072 bytes),
no una garantía de ausencia de fugas ni un benchmark absoluto; no cubre
concurrencia ni sessions de millones de pasos con más de una IPA cargada. La
IPA es un artefacto no versionado (`.gitignore:16,20`), así que el test se
omite si falta. Sin push, sin tocar `docs/BACKLOG.json` ni `docs/REGISTRO.md`.

## E5 — Canario de heap dentro del bloque reservado

### Objetivo

Corregir el hallazgo secundario que E4 dejó-aparte (`docs/agents/E.md` §E4,
«Hallazgo secundario sin arreglar»): con `IOS_HEAP_CANARIO=1`, `_malloc`
reservaba `alinearHeap(pedido)` bytes —donde `pedido` ya incluía los 16 del
canario— pero escribía el canario en `dir+longitud`, es decir **justo detrás**
del bloque entregado. Con el asignador bump (`maquina/heap.go:47-53`) esa
dirección es exactamente la siguiente asignación, así que el canario de A
pisaba los primeros 16 bytes de B, y B al usarlos rompía el canario de A.
`_calloc`, además, no escribía canario ninguno.

No se cambia `m.heapBloques`, `CanariosRotos` ni `BloqueDe`
(`maquina.go:410-440`): se conserva su semántica y su uso en
`cmd/ipaejecutar/main.go:2868`. Sin push, sin tocar `docs/BACKLOG.json` ni
`docs/REGISTRO.md`, sin reescribir E4.

### Test que reproduce (commit `0274a330`, antes del arreglo)

Nuevo `maquina/heap_canario_solape_test.go` con dos tests. `heapCanario` se lee
al init del paquete (`dyld.go:126`), como en E3/E4; se fuerza con
save/restore (`conCanario`, `heap_canario_solape_test.go:12-18`) para que el
test sea determinista con o sin `IOS_HEAP_CANARIO=1` (no hay `t.Parallel` en el
paquete). `Nueva(0x8000)` garantiza bump (`heap.go:26-34`). El test A reserva
dos bloques de 8 bytes por la ruta real `m.Llamar("_malloc")`, exige que el
canario de A quede dentro de `m.heap`, que B arranque después del canario y
que escribir 0xAA en B no rompa el canario de A. El test B hace lo propio con
`_calloc` (canario 0xC5 escrito, datos a cero, canario dentro de la reserva).

Comando literal (rojo, antes del arreglo):

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run '^TestCanarioHeap' -v ./maquina
```

Salida literal (roja):

```
=== RUN   TestCanarioHeapMallocNoSolapaSiguienteBloque
    heap_canario_solape_test.go:44: canario de A [0x2020,0x2030) fuera del bloque reservado [0x2000,0x2020) (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:58: solapamiento: B empieza en 0x2020 pero el canario de A ocupa [0x2020,0x2030)
    heap_canario_solape_test.go:69: 1 canarios rotos tras escribir B (A en 0x2000 Longitud=32, B en 0x2020)
    heap_canario_solape_test.go:73: A dir=0x2000 Longitud=32 canario=[0x2020,0x2030) finReserva=0x2020; B dir=0x2020
--- FAIL: TestCanarioHeapMallocNoSolapaSiguienteBloque (0.00s)
=== RUN   TestCanarioHeapCallocCanarioDentroDelBloque
    heap_canario_solape_test.go:98: byte de canario 0 en 0x2020 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 1 en 0x2021 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 2 en 0x2022 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 3 en 0x2023 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 4 en 0x2024 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 5 en 0x2025 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 6 en 0x2026 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 7 en 0x2027 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 8 en 0x2028 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 9 en 0x2029 = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 10 en 0x202A = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 11 en 0x202B = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 12 en 0x202C = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 13 en 0x202D = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 14 en 0x202E = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:98: byte de canario 15 en 0x202F = 0x0, esperado 0xC5 (Dir=0x2000 Longitud=32)
    heap_canario_solape_test.go:103: canario [0x2020,0x2030) fuera del bloque reservado [0x2000,0x2020)
    heap_canario_solape_test.go:114: 1 canarios rotos en un calloc recién hecho
    heap_canario_solape_test.go:116: calloc dir=0x2000 Longitud=32 canario=[0x2020,0x2030) finReserva=0x2020
--- FAIL: TestCanarioHeapCallocCanarioDentroDelBloque (0.00s)
FAIL
FAIL	nucleo/maquina	0.002s
FAIL

Exit code: 1
```

### Arreglo mínimo (commit `e80f596c`)

`maquina/dyld.go:3127-3153` (`_malloc`) pasó de `pedido += 16` +
`reservarHeap(pedido)` + canario en `dir+alinearHeap(pedido)` +
`Longitud: alinearHeap(pedido)` (antes `dyld.go:3128-3145`) a:

- `longitud := alinearHeap(pedido)` = región de datos, **sin** el canario;
- `reserva := longitud` y `reserva += 16` si `heapCanario` (`dyld.go:3129-3137`);
- `dir := m.reservarHeap(reserva)` (`dyld.go:3139`);
- canario escrito en `dir+longitud .. dir+longitud+15` (`dyld.go:3147-3149`),
  que ahora sí está dentro del bloque, como sus últimos 16 bytes;
- `BloqueHeap.Longitud = longitud` (`dyld.go:3150-3151`), de modo que
  `BloqueDe` y `comprobarCanarios` (`maquina.go:421-440`) encuentran el canario
  en `b.Dir+b.Longitud` y no en la dirección del siguiente bloque.

`maquina/dyld.go:3168-3190` (`_calloc`) aplica el mismo patrón: antes
(`dyld.go:3161-3179`) sumaba 16 a `longitud`, `reservarHeap(longitud)`,
ceroaba `alinearHeap(longitud)` bytes, **no escribía canario** y registraba
`Longitud: alinearHeap(longitud)`; ahora `longitud := alinearHeap(total)` es
la región de datos, `reserva = longitud+16` con canario, se ceroan sólo los
datos (`dyld.go:3179-3181`), se escribe el canario (`dyld.go:3184-3186`) y se
registra `Longitud: longitud` (`dyld.go:3187-3188`).

El tamaño reservado **no cambia** para peticiones habituales: `malloc(8)`
reservaba `alinearHeap(8+16)=32` y ahora `alinearHeap(8)+16=32`. Sólo `malloc(0)`
pasa de 16 a 32 bytes (antes no cabía el canario: `alinearHeap(0)=16` es caso
especial en `heap.go:36-42`). Sin el flag (`heapCanario=false`) la memoria y
el tamaño reservado son idénticos a los anteriores (re-alineado incluido),
pero el evento de diagnóstico `hle` de `calloc` imprime ahora la longitud ya
alineada (`longitud := alinearHeap(uint32(total))`, `dyld.go:3168` y `:3190`),
así que `calloc(8,1)` registra `calloc 16` donde antes registraba `calloc 8`;
es solo texto de diagnóstico, no cambia la memoria ni la reserva. Por eso `TestMemoriaHeapBloquesCanario`
(E4) no agotó su heap de 4 MiB: siguen siendo 32 bytes por bloque. El valor
registrado en `Longitud` baja de 32 a 16 para `malloc(8)`: es el cambio de
semántica buscado (`datos` = 16, `canario` = 16) y `BloqueDe`/el volcado de
`cmd/ipaejecutar/main.go:2868` siguen siendo válidos. Los números de línea
que aparecen en el mensaje de E4 (`dyld.go:3143`, `dyld.go:3176`) son los
anteriores a E5 y se conservan como registro histórico.

**Revisión de `_realloc`/`redimensionarHeap`** (`dyld.go:3316-3324`,
`heap.go:124-171`): no se toca. En modo bump `redimensionarHeap` reserva `n`
sin canario, copia `alinearHeap(n)` bytes desde el inicio del bloque viejo y
no registra un `BloqueHeap` nuevo; por tanto no mueve ni escribe el canario y
no introduce un canario falso que `comprobarCanarios` deba revisar. Si `n`
crece por encima de los datos del bloque viejo, la copia puede incluir los
0xC5 del canario antiguo como dato del bloque nuevo: limitación preexistente,
no agravada por E5 (antes esa copia leía memoria *fuera* del bloque, que es
peor). Rediseñar `realloc` con canario queda fuera del arreglo mínimo.

### Después del arreglo (verde)

Comando literal:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 -run '^TestCanarioHeap' -v ./maquina
```

Salida literal (verde):

```
=== RUN   TestCanarioHeapMallocNoSolapaSiguienteBloque
    heap_canario_solape_test.go:73: A dir=0x2000 Longitud=16 canario=[0x2010,0x2020) finReserva=0x2020; B dir=0x2020
--- PASS: TestCanarioHeapMallocNoSolapaSiguienteBloque (0.00s)
=== RUN   TestCanarioHeapCallocCanarioDentroDelBloque
    heap_canario_solape_test.go:116: calloc dir=0x2000 Longitud=16 canario=[0x2010,0x2020) finReserva=0x2020
--- PASS: TestCanarioHeapCallocCanarioDentroDelBloque (0.00s)
PASS
ok  	nucleo/maquina	0.002s
```

### Gate

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build ./cmd/ipaejecutar ./cmd/engine
(sin salida, exit 0)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina
ok  	nucleo/maquina	0.650s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 -run 'Canario|Memoria' -v ./maquina
--- PASS: TestCanarioHeapMallocNoSolapaSiguienteBloque (0.00s)
--- PASS: TestCanarioHeapCallocCanarioDentroDelBloque (0.00s)
--- PASS: TestMemoriaHLE (0.00s)
--- SKIP: TestMemoriaIPARealTimerEventos (0.00s)
    memoria_ipa_canario_test.go:128: IOS_TIMER_EVENTS no activo al iniciar el proceso (maquina.go:141): usar env IOS_TIMER_EVENTS=1 antes de go test
--- PASS: TestMemoriaHeapBloquesCanario (0.05s)
    memoria_ipa_canario_test.go:268: VEREDICTO DEL CRITERIO: FUGA/ACUMULACIÓN SOSTENIDA en el registro heapBloques (crecimiento monotónico y sostenido por encima de 131072 bytes en las tres últimas ventanas). CAUSA LOCALIZADA: dyld.go:3143 y dyld.go:3176 hacen append en malloc/calloc; dyld.go:3180-3182 (_free) no elimina entradas. No es fuga del heap simulado: heapMapa=0, heapGo=12017 KiB; es un registro de diagnóstico append-only.
--- PASS: TestMemoriaSesionLarga (0.07s)
--- PASS: TestCriterioFugaMemoria (0.00s)
PASS
ok  	nucleo/maquina	0.132s

gofmt -l maquina/dyld.go maquina/heap_canario_solape_test.go
(sin salida)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./maquina
(sin salida, exit 0)
```

Sin ENOSPC. Árbol limpio tras los tres commits (test, arreglo, documentación);
el `git status -sb` literal de entrega está en el informe. Sin push y sin
tocar `docs/BACKLOG.json` ni `docs/REGISTRO.md`.

**E6 sigue pendiente:** E5 no resuelve la acumulación del registro `heapBloques`
detectada en E4 (`TestMemoriaHeapBloquesCanario` sigue marcando
`FUGA/ACUMULACIÓN SOSTENIDA en el registro heapBloques`: `append` en
`malloc`/`calloc` sin retirada en `_free`); se mantiene como tarea separada
**E6** para acotar ese registro sin romper `CanariosRotos`/`BloqueDe`.

(El párrafo anterior es el estado histórico al cerrar E5. La sección E6 de abajo
lo sustituye: E6 quedó completado el 2026-12-21.)

## E6 — registro de bloques canario acotado (2026-12-21)

### Semántica decidida (antes de codificar)

`heapBloques` pasa a contener **solo bloques vivos** (datos + canario). La
entrada se retira al liberar el bloque, de modo que el registro mide el estado
actual y no el histórico de asignaciones. Decisiones derivadas:

- `_free`, `__ZdlPv` y `__ZdaPv` convergen en `liberarHeap`
  (`maquina/heap.go:142`). La retirada se hace ahí, **antes** del `return` de
  bump (`heap.go:150-152`): con el asignador bump no hay reclamación física,
  pero el bloque está conceptualmente liberado y su canario ya no debe
  vigilarse. Un único punto cubre las tres rutas y el `realloc` del mapa.
- `realloc`: en la rama bump (`heap.go:165-186`) no se pasa por `liberarHeap`,
  así que se retira explícitamente el bloque anterior abandonado
  (`heap.go:185`); en la rama de mapa lo retira el `liberarHeap` de
  `heap.go:213`. El bloque **nuevo** de `realloc` sigue sin registro ni canario:
  `redimensionarHeap` reserva directamente y no pasa por la ruta HLE
  `malloc`/`calloc`. Es una limitación preexistente de E5 (no agravada) y queda
  documentada, no se cambia aquí porque alteraría la calibración de la build
  iPhone.
- `heapRotos` (`maquina.go:312`) sigue siendo un registro **histórico** de
  corrupción detectada: son copias, máximo 8, y no se borran al liberar el
  bloque (se conserva la evidencia). `comprobarCanarios` (`maquina.go:437`)
  sigue recorriendo solo bloques vivos y detecta igual un canario roto nuevo.
- `BloqueDe` (`maquina.go:420-435`) devuelve `datos`/`canario` para bloques
  vivos y `fuera` para un puntero ya liberado. El volcado de `IOS_FAULT`
  (`cmd/ipaejecutar/main.go:2868`) ya imprime la cadena devuelta, así que no
  hubo que tocarlo.

### Coste

`map[uint32]int` (`Dir → posición`, `maquina.go:311`) y borrado por
**intercambio con el último** actualizando su índice
(`olvidarBloqueCanario`, `heap.go:122-137`): **O(1) amortizado por `free`**,
frente a la búsqueda lineal que haría cuadrática una serie de
`malloc`/`free`. Un puntero ausente (`free(NULL)`, ajeno al heap o sin canario)
no hace nada. `registrarBloqueCanario` (`heap.go:110-118`) centraliza los dos
`append` que antes había en `dyld.go:3151` y `:3188`. `BloqueDe` y
`comprobarCanarios` siguen siendo O(vivos), pero `vivos` ya no crece con el
total de asignaciones de la sesión.

### Arreglo y tests

- `maquina/heap.go:110-151`, `:185`; `maquina/maquina.go:310-312`, `:420-424`;
  `maquina/dyld.go:3151`, `:3188`.
- `maquina/heap_canario_registro_test.go` (nuevo, 6 tests): 5.000 ciclos con
  registro acotado a 1 vivo e índice coherente; reutilización de dirección con
  asignador de mapa; canario roto detectado en bloque vivo y evidencia
  histórica conservada tras `free`; `BloqueDe` datos/canario/fuera; 20.000
  ciclos en **8,18 ms** (408,8 ns/ciclo) frente a segundos del enfoque O(n);
  `realloc` en bump y en mapa deja el registro vacío.
- `maquina/memoria_ipa_canario_test.go:210-225`: la comprobación de cordura
  exigía que `_free` **no** borrara el registro; ahora exige `heapBloques=0` e
  `índice=0`. El criterio y la tabla no se tocaron. Se añadió una línea
  informativa de **pico de bloques vivos por ventana** (`:230-232`, `:282-285`)
  que no entra en la serie que decide el veredicto: al medir siempre tras
  liberar, la tabla queda a cero y no mostraría que el tope son los vivos.

### Antes (E4, registrado arriba; comando literal)

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 -run '^TestMemoriaHeapBloquesCanario$' -v -timeout 300s ./maquina

=== RUN   TestMemoriaHeapBloquesCanario
    memoria_ipa_canario_test.go:262: canario=IOS_HEAP_CANARIO=1 sizeof(BloqueHeap)=12 bytes bloques/ventana=20000 ventanas=5 pasos/ventana=200000 duración=36.301969ms
    memoria_ipa_canario_test.go:264: ventana | pasos     | bloques*12 | HeapObjs | TotalAlloc | NumGC | diag | SVCs | msgs | heapMapa | bloques | cola | marcos
    memoria_ipa_canario_test.go:264:       0 |         0 |        12 bytes |      564 |      16434 KiB |     4 |    8 |    0 |    0 |        0 |       1 |    0 |      0
    memoria_ipa_canario_test.go:264:       1 |    200000 |    240012 bytes |     4654 |      18872 KiB |     6 | 4096 |    0 |    0 |        0 |   20001 |    0 |      0
    memoria_ipa_canario_test.go:264:       2 |    400000 |    480012 bytes |     4656 |      21148 KiB |     8 | 4096 |    0 |    0 |        0 |   40001 |    0 |      0
    memoria_ipa_canario_test.go:264:       3 |    600000 |    720012 bytes |     4656 |      22745 KiB |    10 | 4096 |    0 |    0 |        0 |   60001 |    0 |      0
    memoria_ipa_canario_test.go:264:       4 |    800000 |    960012 bytes |     4656 |      25701 KiB |    12 | 4096 |    0 |    0 |        0 |   80001 |    0 |      0
    memoria_ipa_canario_test.go:264:       5 |   1000000 |   1200012 bytes |     4656 |      28026 KiB |    14 | 4096 |    0 |    0 |        0 |  100001 |    0 |      0
    memoria_ipa_canario_test.go:265: HeapAlloc de Go por ventana (KiB): [10335 10847 11143 11295 11727 12024]
    memoria_ipa_canario_test.go:268: VEREDICTO DEL CRITERIO: FUGA/ACUMULACIÓN SOSTENIDA en el registro heapBloques (crecimiento monotónico y sostenido por encima de 131072 bytes en las tres últimas ventanas). CAUSA LOCALIZADA: dyld.go:3143 y dyld.go:3176 hacen append en malloc/calloc; dyld.go:3180-3182 (_free) no elimina entradas. No es fuga del heap simulado: heapMapa=0, heapGo=12024 KiB; es un registro de diagnóstico append-only.
--- PASS: TestMemoriaHeapBloquesCanario (0.04s)
PASS
ok  	nucleo/maquina	0.040s
```

### Después (mismo comando literal)

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 -run '^TestMemoriaHeapBloquesCanario$' -v -timeout 300s ./maquina

=== RUN   TestMemoriaHeapBloquesCanario
    memoria_ipa_canario_test.go:272: canario=IOS_HEAP_CANARIO=1 sizeof(BloqueHeap)=12 bytes bloques/ventana=20000 ventanas=5 pasos/ventana=200000 duración=41.410839ms
    memoria_ipa_canario_test.go:274: ventana | pasos     | bloques*12 | HeapObjs | TotalAlloc | NumGC | diag | SVCs | msgs | heapMapa | bloques | cola | marcos
    memoria_ipa_canario_test.go:274:       0 |         0 |         0 bytes |      560 |      16429 KiB |     4 |    8 |    0 |    0 |        0 |       0 |    0 |      0
    memoria_ipa_canario_test.go:274:       1 |    200000 |         0 bytes |     4651 |      17701 KiB |     6 | 4096 |    0 |    0 |        0 |       0 |    0 |      0
    memoria_ipa_canario_test.go:274:       2 |    400000 |         0 bytes |     4653 |      18561 KiB |     8 | 4096 |    0 |    0 |        0 |       0 |    0 |      0
    memoria_ipa_canario_test.go:274:       3 |    600000 |         0 bytes |     4660 |      19427 KiB |    10 | 4096 |    0 |    0 |        0 |       0 |    0 |      0
    memoria_ipa_canario_test.go:274:       4 |    800000 |         0 bytes |     4660 |      20287 KiB |    12 | 4096 |    0 |    0 |        0 |       0 |    0 |      0
    memoria_ipa_canario_test.go:274:       5 |   1000000 |         0 bytes |     4660 |      21148 KiB |    14 | 4096 |    0 |    0 |        0 |       0 |    0 |      0
    memoria_ipa_canario_test.go:275: HeapAlloc de Go por ventana (KiB): [10330 10554 10554 10560 10560 10560]
    memoria_ipa_canario_test.go:282: Pico de bloques vivos por ventana: [1 1 1 1 1] (máximo 1 = 12 bytes): el registro está acotado a los vivos
    memoria_ipa_canario_test.go:293: VEREDICTO DEL CRITERIO: crecimiento estable en heapBloques (no se demuestra acumulación sostenida): ventana 3: incremento 0 bytes (margen 131072 bytes, anterior 0 bytes)
--- PASS: TestMemoriaHeapBloquesCanario (0.04s)
PASS
ok  	nucleo/maquina	0.047s
```

De 12 → 1.200.012 bytes (100.001 bloques) en 5 ventanas a 0 bytes en cada
frontera con pico de 1 bloque vivo (12 bytes). Cambio de veredicto:
`FUGA/ACUMULACIÓN SOSTENIDA` → `crecimiento estable`.

### Gate

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina
ok  	nucleo/maquina	0.357s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 -run 'Canario|Memoria' -v ./maquina
--- PASS: TestRegistroCanarioSoloBloquesVivos (0.00s)
--- PASS: TestRegistroCanarioMapaReutilizaDireccion (0.00s)
--- PASS: TestRegistroCanarioRotoBloqueVivo (0.00s)
--- PASS: TestRegistroCanarioBloqueDeVivoYLibre (0.00s)
--- PASS: TestRegistroCanarioRendimiento (0.01s)
--- PASS: TestRegistroCanarioRealloc (0.00s)
--- PASS: TestCanarioHeapMallocNoSolapaSiguienteBloque (0.00s)
--- PASS: TestCanarioHeapCallocCanarioDentroDelBloque (0.00s)
--- PASS: TestMemoriaHLE (0.00s)
--- SKIP: TestMemoriaIPARealTimerEventos (0.00s)  [sin IOS_TIMER_EVENTS]
--- PASS: TestMemoriaHeapBloquesCanario (0.04s)
--- PASS: TestMemoriaSesionLarga (0.06s)
--- PASS: TestCriterioFugaMemoria (0.00s)
PASS
ok  	nucleo/maquina	0.121s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build ./cmd/ipaejecutar ./cmd/engine
(sin salida, exit 0)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./maquina
(sin salida, exit 0)

gofmt -l maquina/maquina.go maquina/heap.go maquina/dyld.go maquina/memoria_ipa_canario_test.go maquina/heap_canario_registro_test.go
(sin salida)
```

`maquina.go` ya venía con deriva de `gofmt` en HEAD (tres bloques de
alineación de comentarios, líneas 260, 322 y 382; verificado con
`git show HEAD:maquina/maquina.go > … && gofmt -d …`). Se aplicó `gofmt`
completo a ese archivo para dejar `gofmt -l` limpio: solo realineación, sin
cambios semánticos. Sin ENOSPC (`df -h /data`: 1,2 GiB libres, 95 %). Sin push
y sin tocar `docs/BACKLOG.json` ni `docs/REGISTRO.md`.

### Qué queda fuera

- `realloc` no escribe canario en el bloque nuevo y, si crece **in situ** dentro
  de la reserva, puede pisar el canario del bloque ya registrado: diagnóstico
  incompleto preexistente de E5, no agravado por E6; cambiarlo alteraría la
  build iPhone.
- `CanariosRotos` sigue limitado a 8 copias históricas y no se depura al
  liberar; es evidencia intencionada, no acumulación del registro de vivos.
- No se mide IPA real con `IOS_TIMER_EVENTS=1` (sin la IPA de referencia en
  este entorno): el caso A de E4 queda como estaba.
- `heapIndice` es un mapa de Go: su tabla de buckets no se reduce al vaciarse,
  pero su tamaño queda acotado por el máximo de bloques **simultáneamente**
  vivos, no por el total de asignaciones; no aparece en la serie decidida
  (`len(heapBloques)*12`).

### Corrección del crítico Modo B (2026-12-21): C1 y C2

**C1 — expectativas ciegas al canario en dos tests preexistentes.** El crítico
verificó en un worktree temporal que la suite completa con
`IOS_HEAP_CANARIO=1` ya fallaba en `57a43252` y también en `b731e121` (antes
de E4): **no lo introdujeron E5 ni E6**. Reproducción literal sobre el HEAD
de esta corrección, antes de arreglarlo:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 ./maquina
--- FAIL: TestOperatorNewHLE (0.00s)
    maquina_test.go:1054: new: dir=0x2000 heap=0x2030, esperado 0x2000/0x2020
--- FAIL: TestCallocHLE (0.00s)
    maquina_test.go:1069: dir=0x2000 heap=0x2030, esperado 0x2000/0x2020
FAIL	nucleo/maquina	0.536s
```

Causa: los dos tests (`maquina_test.go:1045-1076` antes del arreglo, `:1058-1102`
después) asumían que 21 bytes (y 4×5=20)
avanzaban `0x20` siempre; con `heapCanario=true` la reserva incluye 16 bytes
de canario al final del bloque (E5, `dyld.go:3130-3138` y `:3170-3172`), así
que el avance correcto es `0x20+0x10 = 0x30`. Arreglo: helper
`avanceReservaHLE` (`maquina_test.go:1050-1056`) calcula
`alinearHeap(datos)+16` solo con canario; `TestOperatorNewHLE`
(`:1058`) y `TestCallocHLE` (`:1073`) comparan contra ese valor e informan
`avance` y `heapCanario` en el mensaje. Se conserva la aserción de 20 bytes a
cero y se añade, solo con canario, la comprobación de los 16 bytes `0xC5` al
final de la reserva. Ningún test desactiva el flag: la expectativa condicional
valida el tamaño en ambos modos.

**C2 — guard de `Dir` duplicada.** En `registrarBloqueCanario`
(`maquina/heap.go:110-123`) se añadió una llamada previa a
`olvidarBloqueCanario(dir)` (`heap.go:111-116`): si la `Dir` ya estaba, se
retira su entrada con intercambio por el último y corrección del índice,
**O(1)**, antes de insertar la nueva. Antes el mapa sobreescribía el índice y
dejaba una entrada vieja huérfana en el slice que `olvidarBloqueCanario` ya no
podía limpiar. En el flujo normal no ocurre (bump no reutiliza, mapa retira
antes de reasignar), pero ahora es robusto. Nuevo
`TestRegistroCanarioDirDuplicado` (`heap_canario_registro_test.go:203`):
registra dos veces la misma Dir (la segunda gana) y verifica una sola entrada
y vaciado tras `olvidar`; luego duplica una Dir del **medio** entre tres
vivos para forzar el swap y comprueba que el desplazado conserva su índice,
que la longitud re-registrada es la nueva y que el `free` final deja el
índice coherente.

**Gate tras la corrección (salidas literales):**

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina
ok  	nucleo/maquina	0.442s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 ./maquina
ok  	nucleo/maquina	0.379s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build ./cmd/ipaejecutar ./cmd/engine
(sin salida, exit 0)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./maquina
(sin salida, exit 0)

gofmt -l maquina/maquina_test.go maquina/heap.go maquina/heap_canario_registro_test.go
(sin salida)
```

La suite **completa** queda verde con y sin `IOS_HEAP_CANARIO=1`: ya no se
usa `-run` parcial para esquivar estos dos tests. Sin ENOSPC; sin push; sin
tocar `docs/BACKLOG.json` ni `docs/REGISTRO.md`.

## E7 — diagnóstico de canario completo en realloc (2026-12-21)

### Semántica decidida antes de codificar

`realloc` con `IOS_HEAP_CANARIO=1` debe dejar el mismo invariante que
`malloc`/`calloc` (E5/E6): bloque con `alinearHeap(n)` bytes de datos y 16
bytes de `0xC5` al final de la reserva, registro con `Longitud=datos`, `LR`
del bloque anterior si se conoce (si no, el de la llamada), viejo retirado y
`BloqueDe`/`comprobarCanarios` coherentes. Se decidieron tres cosas antes de
tocar el código:

1. **Reubicar siempre**, también al encoger y también en el asignador de mapa.
   La alternativa (crecer en sitio) obligaría a mover el canario cuando
   `nuevos_datos > viejos_datos`, a rellenar con cero la franja que antes era
   canario y a encoger/partir el bloque de `heapMapa`: demasiados estados para
   una ruta de diagnóstico. Con reubicación hay una sola invariante en bump y
   en mapa, y `olvidar`/`registrar` siguen siendo O(1) sobre `heapIndice`.
2. **Copiar `min(datos_viejos, datos_nuevos)` bytes**, nunca `alinearHeap(n)`
   del camino histórico: la longitud vieja solo se conoce si `dir` está en
   `heapBloques`; si no está, se copia 0 bytes (puntero ajeno o ya liberado)
   en vez de leer el canario o memoria de otro bloque. No hay pánico: se
   devuelve un bloque nuevo, registrado, con el `LR` de la llamada.
3. **Sin canario, nada cambia.** El histórico se aisló en
   `redimensionarHeapHistorico` (`maquina/heap.go:180-232`) y se conserva
   byte a byte; un test compara los bytes copiados y el avance del heap en
   ambos asignadores.

### Antes — tests en rojo (commit `39be4642`)

Comando literal:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 -run 'Realloc' -v ./maquina
```

Salida literal (fragmentos que fallan; el resto de la suite de `-run Realloc`
pasa):

```
--- FAIL: TestReallocCanarioNuloRegistraBloque (0.00s)
    --- FAIL: TestReallocCanarioNuloRegistraBloque/bump (0.00s)
    heap_canario_realloc_test.go:113: realloc(NULL): bloques=[] índice=map[], esperado un bloque
    --- FAIL: TestReallocCanarioNuloRegistraBloque/mapa (0.00s)
    heap_canario_realloc_test.go:113: realloc(NULL): bloques=[] índice=map[], esperado un bloque
--- FAIL: TestReallocCanarioCreceCopiaDatosSinCanario (0.01s)
    heap_canario_realloc_test.go:142: registro tras realloc: bloques=[] índice=map[], esperado solo 0x2020
--- FAIL: TestReallocCanarioCreceSinArrastrarCanarioNiFuera (0.00s)
    heap_canario_realloc_test.go:184: BloqueDe(0x2020)={0 0 0}/fuera, esperado 0x2020/96/datos
--- FAIL: TestReallocCanarioEncogeMantieneRegistro (0.00s)
    --- FAIL: TestReallocCanarioEncogeMantieneRegistro/mapa (0.00s)
    heap_canario_realloc_test.go:214: BloqueDe(0x2000)={8192 64 0}/datos, esperado 0x2000/16/datos
--- FAIL: TestReallocCanarioPunteroNoRegistrado (0.00s)
    heap_canario_realloc_test.go:242: BloqueDe(0x2000)={0 0 0}/fuera, esperado 0x2000/16/datos
FAIL	nucleo/maquina	0.021s
```

La línea `BloqueDe(0x2000)={8192 64 0}/datos` confirma el caso de la
limitación 2: al encoger en el mapa se devolvía la misma `Dir` con la
`Longitud` vieja (64), sin mover canario ni registro. Durante la escritura del
test del camino normal hubo dos expectativas equivocadas (se suponía copia sin
solapamiento en bump y avance de heap en `realloc(NULL,8)` con mapa); se
corrigieron **antes del arreglo** y ese test ya pasaba en rojo, documentando
la copia desplazada 16 B del bump y la reutilización del hueco en el mapa.

### Arreglo (commit `86010e2b`)

- `maquina/heap.go:169-178`: `redimensionarHeap(dir, n, lr)` reparte entre la
  rama histórica y `reallocConCanario`.
- `maquina/heap.go:234-281`: la rama con canario consulta `heapIndice[dir]` en
  O(1) para `datosViejos`/`lrViejo`, reserva `alinearHeap(n)+16`, copia solo
  `min(datosViejos, datosNuevos)`, escribe los 16 bytes `0xC5`, retira el
  viejo, libera el bloque de mapa (con guard `nuevo != dir` para no liberar el
  bloque recién reutilizado) y registra el nuevo.
- `maquina/dyld.go:3318-3321`: pasa `m.Registros.R[14]` como `LR` de la llamada.
- `maquina/heap_canario_registro_test.go:259-299`: `TestRegistroCanarioRealloc`
  dejó de esperar registro vacío y ahora exige el bloque nuevo registrado.
- `maquina/heap_canario_realloc_test.go:13-327`: seis tests (bump y mapa),
  con el helper `comprobarBloqueCanario` para registro, `BloqueDe`, canario
  dentro de la reserva y `CanariosRotos` limpio.

### Después — verde

Mismo comando que en «Antes», sin cambiar el filtro:

```
=== RUN   TestReallocCanarioNuloRegistraBloque
--- PASS: TestReallocCanarioNuloRegistraBloque (0.01s)
=== RUN   TestReallocCanarioCreceCopiaDatosSinCanario
--- PASS: TestReallocCanarioCreceCopiaDatosSinCanario (0.01s)
=== RUN   TestReallocCanarioCreceSinArrastrarCanarioNiFuera
--- PASS: TestReallocCanarioCreceSinArrastrarCanarioNiFuera (0.00s)
=== RUN   TestReallocCanarioEncogeMantieneRegistro
--- PASS: TestReallocCanarioEncogeMantieneRegistro (0.00s)
=== RUN   TestReallocCanarioPunteroNoRegistrado
--- PASS: TestReallocCanarioPunteroNoRegistrado (0.01s)
=== RUN   TestReallocSinCanarioCaminoNormal
    heap_canario_realloc_test.go:267: este test describe el camino sin IOS_HEAP_CANARIO
--- SKIP: TestReallocSinCanarioCaminoNormal (0.00s)
=== RUN   TestRegistroCanarioRealloc
--- PASS: TestRegistroCanarioRealloc (0.00s)
PASS
ok  	nucleo/maquina	0.037s
```

### Gate

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina
ok  	nucleo/maquina	0.573s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 ./maquina
ok  	nucleo/maquina	0.409s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./...
ok  	nucleo/maquina	0.493s  (resto de paquetes ok / sin tests)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build ./cmd/ipaejecutar ./cmd/engine
(sin salida, exit 0)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./maquina
(sin salida, exit 0)

gofmt -l maquina/heap.go maquina/dyld.go maquina/heap_canario_realloc_test.go maquina/heap_canario_registro_test.go
(sin salida)
```

Sin ENOSPC (`df -h /data`: 1,1 GiB libres, 95 %). Sin push; sin tocar
`docs/BACKLOG.json` ni `docs/REGISTRO.md`.

### Qué queda fuera

- Con canario, un `realloc` que crece dentro del sitio ahora gasta una reserva
  nueva: es decisión deliberada para no mover canarios ni partir `heapMapa`.
  Solo afecta al modo de diagnóstico; el camino normal conserva el reuso en
  sitio del mapa.
- Puntero no registrado: se decide no copiar (longitud anterior desconocida).
  Si en el mapa había un bloque vivo en esa dirección, se libera; el registro
  del nuevo queda con el `LR` de la llamada.
- `liberarHeap` en mapa sigue siendo una búsqueda lineal en `heapMapa`
  (preexistente, compartida con `free`); la parte nueva (índice y registro)
  es O(1).
- `heapRotos` sigue siendo evidencia histórica de hasta 8 copias y no se purga
  al liberar; no se midió una IPA real con `IOS_TIMER_EVENTS=1` (no disponible
  aquí).

## E8 — fuzzing extendido del loader (2026-12-21)

- Objetivo: campaña extendida de los siete targets nativos de
  `loader/fuzz_test.go`, a 30 s por target, con triaje de cualquier hallazgo,
  regresión obligatoria y documentación. Sin push. No se han tocado
  `docs/BACKLOG.json` ni `docs/REGISTRO.md`.
- Restricciones cumplidas: un comando por tool-call de shell, sin `&&` ni `;`,
  todo comando pesado precedido de
  `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M`, suites con `-p 1`, sin CDP, sin
  procesos en segundo plano, sin corpus versionado. Comprobación de disco
  antes de cada target: `919M`, `919M`, `919M`, `919M`, `918M`, `918M`, `918M`
  libres (96 %); **sin ENOSPC**, por lo que no hizo falta `go clean -cache`.
- Nombres verificados en `loader/fuzz_test.go:13,43,62,100,121,137,149`.
  Todos los comandos se ejecutaron en `/data/home/Develop/Emular/IOS` con la
  forma literal:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -run=^$ -fuzz=<Target> -fuzztime=30s ./loader
```

### Tabla de los 7 targets

| # | Target | execs finales | Duración | Resultado | `loader/testdata/fuzz` |
| --- | --- | ---: | ---: | --- | --- |
| 1 | `FuzzLeerMachO` | 3.748.648 | 30.125 s | PASS | no se creó |
| 2 | `FuzzFAT` | 3.549.109 | 30.115 s | PASS | no se creó |
| 3 | `FuzzLeerIPA` | 2.333.792 | 31.021 s | PASS | no se creó |
| 4 | `FuzzCargadorCargar` | 3.934.543 | 30.137 s | PASS | no se creó |
| 5 | `FuzzParsearInfoPlist` | 1.501.356 | 31.325 s | PASS | no se creó |
| 6 | `FuzzLeerRebases` | 3.537.530 | 30.092 s | PASS | no se creó |
| 7 | `FuzzLeerEnlaces` | 2.734.535 | 30.093 s | PASS | no se creó |

Total: 21.339.513 execs en 212,908 s (~3 min 33 s) de fuzzing. Ningún target
abrió `loader/testdata/fuzz`: `glob loader/testdata/fuzz/**` devolvió
`No files found` tras la campaña. Las entradas «interesantes» nuevas quedaron
sólo en la caché de Go (`new interesting`: 40, 3, 7, 166, 9, 5 y 8; corpora
finales 177, 36, 27, 488, 34, 134 y 156 respectivamente).

### Fragmentos literales (líneas finales de cada target)

```
FuzzLeerMachO:        fuzz: elapsed: 30s, execs: 3748648 (125637/sec), new interesting: 40 (total: 177) / PASS / ok nucleo/loader 30.125s
FuzzFAT:              fuzz: elapsed: 30s, execs: 3549109 (117363/sec), new interesting: 3 (total: 36) / PASS / ok nucleo/loader 30.115s
FuzzLeerIPA:          fuzz: elapsed: 31s, execs: 2333792 (0/sec), new interesting: 7 (total: 27) / PASS / ok nucleo/loader 31.021s
FuzzCargadorCargar:   fuzz: elapsed: 30s, execs: 3934543 (121314/sec), new interesting: 166 (total: 488) / PASS / ok nucleo/loader 30.137s
FuzzParsearInfoPlist: fuzz: elapsed: 31s, execs: 1501356 (0/sec), new interesting: 9 (total: 34) / PASS / ok nucleo/loader 31.325s
FuzzLeerRebases:      fuzz: elapsed: 30s, execs: 3537530 (127671/sec), new interesting: 5 (total: 134) / PASS / ok nucleo/loader 30.092s
FuzzLeerEnlaces:      fuzz: elapsed: 30s, execs: 2734535 (97521/sec), new interesting: 8 (total: 156) / PASS / ok nucleo/loader 30.093s
```

Dos targets mostraron tramos a `0/sec` sin fallo: `FuzzLeerIPA` entre 12 s y
18 s (616.086 execs constantes) y `FuzzParsearInfoPlist` entre 27 s y 30 s
(1.136.655 execs constantes). Son entradas de ejecución lenta; no se alcanzó
el timeout de `go test` ni apareció `panic`, `FAIL` ni crasher.

### Hallazgos

**Ninguno.** No hubo panic, timeout, divergencia de invariantes ni crasher; por
tanto no hubo nada que copiar a `~/Develop/.tmp/e8-*`, ni test de regresión ni
arreglo que añadir. No se modificó ningún archivo `.go` del repo.

### Regresión obligatoria

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina
ok  	nucleo/loader	0.086s
ok  	nucleo/maquina	0.824s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./loader
(sin salida, exit 0)

gofmt -l loader/fuzz_test.go
(sin salida)
```

`gofmt -l loader` sí señala `loader/cargador.go`, pero es una desviación
preexistente en HEAD: `git diff --name-only` está vacío y E8 no tocó ese
archivo. No se reformateó para no mezclar un cambio ajeno.

Programa temporal en `/data/home/Develop/.tmp/e8-check/` (módulo propio con
`replace nucleo => /data/home/Develop/Emular/IOS`), **fuera** del repo. Salida
literal de `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go run .`:

```
LeerIPA OK: bundle=mm3freeipad ejecutable=Payload/mm3freeipad.app/mm3freeipad arquitectura= archivos=36 recursos=34 contenidos=34 info=22
AImagen OK: entrada=0x3FD8 segmentos=3; Cargador.Cargar OK: entrada=0x3FD8 segmentos=3
```

34 contenidos y 22 claves Info se mantienen. `git status -sb` antes de los
docs: `## main...origin/main [ahead 2406]`, sin ficheros nuevos ni corpus.

### Límites del método

- 30 s por target con 3 workers: cobertura guiada, no exhaustiva; ausencia de
  fallo en esta campaña no demuestra ausencia de defectos.
- Las semillas son las de E1/E2 (`machoDePrueba`, `fatMixtoDePrueba`,
  `demoValida`, `bplist*`, truncaciones y offsets disparatados). No se usó la
  IPA privada como semilla (D3): la referencia se comprobó aparte con `go run`.
- Los targets ejercitan sólo el paquete `loader` nativo y no cubren estado
  externo (sandbox, HLE, UI) ni el objetivo `js/wasm`.
- Las pausas a `0/sec` muestran que el ritmo depende de la entrada; no se
  midió latencia por caso ni se fijó un presupuesto por ejecución.
- Los corpus interesantes viven en la caché de Go, no bajo control de
  versiones; al no haber crasher no se escribió nada en
  `loader/testdata/fuzz`.

Estado: **HECHO**. Sin deuda abierta en este frente.

## E9 — seguridad de entradas en `maquina`: PNG y entradas `.sio2` (2026-12-21)

- Objetivo: cerrar los dos riesgos del frente H9 sobre entradas hostiles:
  `decodificarPNG` reservaba el mapa antes de validar el IHDR, y
  `jpegDelNivel` hacía `buf.ReadFrom(rc)` sin tope real sobre entradas ZIP de
  recursos `.sio2` (mismo patrón corregido en E2 para `loader/ipa.go`). Sin
  push; no se tocaron `docs/BACKLOG.json` ni `docs/REGISTRO.md`.
- Restricciones cumplidas: un comando por tool-call de shell, sin `&&` ni `;`;
  pesadas con `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M`, suites con `-p 1`;
  sin CDP, sin procesos en segundo plano, temporales en `~/Develop/.tmp`.
  Disco vigilado: `df -h /data` pasó de 911M a 736M libres (96→97 %) durante
  la campaña y se recuperó a 781M (97 %); **sin ENOSPC**, por lo que no hizo
  falta `go clean -cache`. HEAD real del repo al empezar: `e744173b` (el
  encargo citaba `9e1d863b`); otro frente integró `f47a8562` en paralelo.
- Nota de alcance: el encargo situaba `jpegDelNivel` en
  `maquina/jpeg_sio2.go:192-235`; el cuerpo se desplazó a `:203-249` por el
  añadido del propio arreglo (constante y comentario de justificación).

### Antes / después (rutas absolutas)

| Archivo | Antes | Después |
| --- | --- | --- |
| `/data/home/Develop/Emular/IOS/maquina/imagen.go` | `:22-42`: `png.Decode` primero; límites comprobados después sobre `img.Bounds()` | `:22-52`: `png.DecodeConfig` valida el IHDR antes de decodificar; `:56-59` `dimensionesPNGValidas` aplica los mismos límites al config y al mapa, con producto en `uint64` |
| `/data/home/Develop/Emular/IOS/maquina/jpeg_sio2.go` | `:192-235`: `UncompressedSize64 == tamano`, `buf.ReadFrom(rc)` sin tope y error de lectura ignorado | `:196` `limiteEntradaSIO2 = 16 << 20`; `:220` tope al tamaño declarado; `:231` `io.LimitReader(rc, limiteEntradaSIO2+1)`; `:233` exceso o error de inflate => `continue` |
| `/data/home/Develop/Emular/IOS/maquina/fuente_tga.go` | `:45-49`: `cabecera+w*h*4 > len(datos)` con `int` (desborda en wasm32) | `:46-54`: comparación en `uint64` con tope `0xFFFFFFFF`; misma decisión para entradas válidas |
| `/data/home/Develop/Emular/IOS/maquina/imagen_robustez_test.go` | no existía | `:25` generador de IHDR con CRC recalculado; `:41` PNG; `:122` `.sio2`; `:194` fuzz |

### Rojo (antes del arreglo)

PNG con IHDR 5000×5000 (firma + IHDR + IEND, sin IDAT), dimensión elegida
para no pedir ~1,6 GiB en la fase roja:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'TestRobustezPNGDimensiones/grande5000' ./maquina
--- FAIL: TestRobustezPNGDimensiones (0.00s)
    --- FAIL: TestRobustezPNGDimensiones/grande5000 (0.00s)
        imagen_robustez_test.go:44: error = png: invalid format: not enough pixel data, esperado «PNG de 5000x5000 fuera de límites»
FAIL
FAIL	nucleo/maquina	0.003s
FAIL

Exit code: 1
```

 `.sio2` con entrada honesta de `tope+1` bytes: se midió `TotalAlloc` antes y
después de `jpegDelNivel` con `runtime.GC()` previo:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'TestRobustezJPEGSio2SinTope/sobreTope' -v ./maquina
=== RUN   TestRobustezJPEGSio2SinTope
=== RUN   TestRobustezJPEGSio2SinTope/sobreTope
    imagen_robustez_test.go:154: la lectura reservó 67160304 bytes (> 1 MiB) para una entrada sobre el tope
--- FAIL: TestRobustezJPEGSio2SinTope (0.00s)
    --- FAIL: TestRobustezJPEGSio2SinTope/sobreTope (0.00s)
FAIL
FAIL	nucleo/maquina	0.034s
FAIL

Exit code: 1
```

### Verde (tras el arreglo)

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'TestRobustezPNGDimensiones|TestRobustezJPEGSio2SinTope' -v ./maquina
=== RUN   TestRobustezPNGDimensiones/grande5000
    imagen_robustez_test.go:52: IHDR 5000x5000 rechazado en 94.592µs: PNG de 5000x5000 fuera de límites
=== RUN   TestRobustezPNGDimensiones/enorme20000
    imagen_robustez_test.go:70: IHDR 20000x20000 rechazado en 26.499µs: PNG de 20000x20000 fuera de límites
=== RUN   TestRobustezJPEGSio2SinTope/sobreTope
    imagen_robustez_test.go:158: entrada de 16777217 bytes omitida en 26.63µs; heap asignado: 5992 bytes
=== RUN   TestRobustezJPEGSio2SinTope/zipQueMiente
    imagen_robustez_test.go:180: ZIP mentido omitido (ErrFormat de archive/zip)
--- PASS: TestRobustezPNGDimensiones (0.00s)
--- PASS: TestRobustezJPEGSio2SinTope (0.01s)
PASS
ok  	nucleo/maquina	0.016s
```

El PNG válido 2×2 sigue dando los mismos píxeles RGBA y la entrada `.sio2`
normal sigue devolviendo el original byte a byte.

### Límite elegido y justificación

`limiteEntradaSIO2 = 16 << 20` (`jpeg_sio2.go:196`). Medición con
`python3 -c "import zipfile,io; …"` sobre `web/ipa-ref/manic2free.ipa` sin
extraer nada a disco: `level0.sio2` tiene 61 entradas; la mayor es
`image/marble.jpg` con **58.672 bytes**, seguida de `image/wall9.jpg` con
34.945 y `image/wood4.jpg` con 31.225. Los `.sio2` completos del bundle van
de 22.678 a 252.188 bytes (`unzip -l`). 16 MiB deja ~285× de holgura sobre la
imagen real, es el mismo tope que ya aplica `decodificarJPEGSio2` al campo
`archivo.tamano` (`jpeg_sio2.go:72`) y el mismo que E2 aplica a las entradas
del IPA (`loader/ipa.go:280`). No se bajó a 1 MiB para no excluir imágenes
válidas de hasta 16 MiB que el propio formato de la app admite.

Caso «declara poco y expande más»: `archive/zip` de Go devuelve `ErrFormat`
en cuanto `nread > UncompressedSize64`, así que **no se puede demostrar el
corte del `LimitReader` con un ZIP hostil**: se documenta igual que en E2 y
se demuestra el corte propio con una entrada honesta por encima del tope
(`:137-158`). El `LimitReader` queda como defensa explícita del bucle de
lectura y el error de inflate ya no se ignora.

### Fuzz acotado

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -run=^$ -fuzz=FuzzDecodificarPNG -fuzztime=10s ./maquina
fuzz: elapsed: 10s, execs: 475741 (41128/sec), new interesting: 45 (total: 48)
PASS
ok  	nucleo/maquina	10.218s
```

Semillas generadas por código (PNG 2×2, basura e IHDR 20000×20000), sin
corpus versionado: `git status --short` tras la campaña mostró sólo el
`.go` modificado, sin `maquina/testdata/fuzz`.

### Gates

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
ok  	nucleo/maquina	0.581s
ok  	nucleo/loader	0.060s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build ./cmd/ipaejecutar ./cmd/engine
(sin salida, exit 0)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./maquina
(sin salida, exit 0)

gofmt -l maquina/imagen.go maquina/jpeg_sio2.go maquina/fuente_tga.go maquina/imagen_robustez_test.go
(sin salida)
```

Commits: `516f190c` (tests rojos), `5186d6b6` (arreglo), `65bee1c3` (fuzz).
Los documentos se commitieron aparte.

### Qué queda fuera

- No se cubre `js/wasm`: el cambio en `fuente_tga.go` es equivalente en
  enteros de 64 bits y sólo añade protección frente al desborde de `int` en
  wasm32; no hay runtime WASI en esta VM para ejecutarlo.
- `png.DecodeConfig` lee la cabecera y devuelve error antes del IDAT si la
  cabecera es inválida; en ese caso el mensaje sigue siendo el de la stdlib,
  igual que antes del arreglo (`dyld.go:1015-1036` sólo lo refleja en Diag).
- El límite de 16 MiB se aplica por entrada, no al total del `.sio2`; un ZIP
  con muchas entradas válidas por debajo del tope no se acota aquí.
- La medición de heap usa `TotalAlloc`, no `HeapAlloc` máximo: demuestra que
  no se reservó la expansión, no fija un presupuesto de latencia por entrada.

Estado: **HECHO**. Sin deuda abierta en este frente.

## E10 — tope a la lectura de índices del `.sio2` (2026-12-21)

- Objetivo: cerrar el último `buf.ReadFrom(rc)` sin tope que el crítico de E9
  señaló por grep como fuera de alcance: `indicesDeObjeto`
  (`maquina.go:1375` antes del arreglo). E9 acotó `jpegDelNivel`, que lee las
  mismas entradas `.sio2`, pero este segundo lector seguía haciendo
  `strings.Split` sobre todo el contenido sin controlar longitud ni error.
  Sin push; no se tocaron `docs/BACKLOG.json` ni `docs/REGISTRO.md`.
- Restricciones cumplidas: un comando por tool-call de shell, sin `&&` ni `;`;
  pesadas con `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M`, suites con `-p 1`;
  sin CDP, sin procesos en segundo plano, temporales en `~/Develop/.tmp`.
  Disco vigilado: `df -h /data` → 778M libres (97 %) al empezar, **sin
  ENOSPC** en toda la campaña; no hizo falta `go clean -cache`. HEAD real del
  repo al empezar: `c1a550d9`, coincidente con el encargo.
- Decisión: se reutiliza `limiteEntradaSIO2 = 16 << 20` (`jpeg_sio2.go:196`)
  en vez de introducir otro tope. Los `.sio2` completos de `mm3freeipad.ipa`
  van de 193.520 a 252.188 bytes, así que 16 MiB deja ~65× de holgura sobre
  el mayor real; es el mismo límite que ya aplican `jpegDelNivel` (E9) y
  `loader/ipa.go:280` (E2). Se añade además la precomprobación de
  `f.UncompressedSize64`, como en E9, para no abrir una entrada que ya anuncia
  el exceso y no asignar los 16 MiB del `LimitReader` innecesariamente.

### Antes / después (rutas absolutas)

| Archivo | Antes | Después |
| --- | --- | --- |
| `/data/home/Develop/Emular/IOS/maquina/maquina.go` | `:1349-1398`: `_, _ = buf.ReadFrom(rc)` sin tope y error ignorado; `strings.Split` sobre todo el contenido; sin control del tamaño declarado | `:15` importa `io`; `:1371` `f.UncompressedSize64 > limiteEntradaSIO2` → `continue`; `:1383` `buf.ReadFrom(io.LimitReader(rc, limiteEntradaSIO2+1))`; `:1386` error de inflate o `buf.Len() > limiteEntradaSIO2` → `continue` |
| `/data/home/Develop/Emular/IOS/maquina/sio2_robustez_test.go` | no existía | `:24` caso normal con `i(...)` y caché; `:39` sobre tope con `TotalAlloc`; `:69` ZIP mentido; `:99` objeto real de `mm3freeipad.ipa` |

El bucle del parser no cambia: mismas líneas `i(...)`, mismos campos y mismos
índices. El caso normal de la IPA real devuelve los 36 índices de
`object/dfgdsgdfgg` en `level0.sio2`, calculados de antemano con `zipfile` de
Python sobre el fichero versionado (el test sólo lee ese miembro de 242.797
bytes con `zip.OpenReader`, sin copiar la IPA a memoria).

### Rojo (antes del arreglo)

El arreglo se revirtió temporalmente en el árbol de trabajo (sin tocar
commits) para ejecutar el test nuevo contra el código original:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'TestIndicesDeObjetoSinTope/sobreTope' -v ./maquina
=== RUN   TestIndicesDeObjetoSinTope
=== RUN   TestIndicesDeObjetoSinTope/sobreTope
    sio2_robustez_test.go:61: la lectura reservó 83946064 bytes (> 1 MiB) para una entrada sobre el tope
--- FAIL: TestIndicesDeObjetoSinTope (0.04s)
    --- FAIL: TestIndicesDeObjetoSinTope/sobreTope (0.04s)
FAIL
FAIL	nucleo/maquina	0.043s
FAIL

Exit code: 1
```

### Verde (tras el arreglo)

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'TestIndicesDeObjetoSinTope|TestIndicesDeObjetoIPAReal' -v ./maquina
=== RUN   TestIndicesDeObjetoSinTope
=== RUN   TestIndicesDeObjetoSinTope/normal
=== RUN   TestIndicesDeObjetoSinTope/sobreTope
    sio2_robustez_test.go:66: entrada de 16777217 bytes omitida en 27.792µs; heap asignado: 6328 bytes
=== RUN   TestIndicesDeObjetoSinTope/zipQueMiente
    sio2_robustez_test.go:91: ZIP mentido omitido (ErrFormat de archive/zip)
--- PASS: TestIndicesDeObjetoSinTope (0.01s)
    --- PASS: TestIndicesDeObjetoSinTope/normal (0.00s)
    --- PASS: TestIndicesDeObjetoSinTope/sobreTope (0.01s)
    --- PASS: TestIndicesDeObjetoSinTope/zipQueMiente (0.00s)
=== RUN   TestIndicesDeObjetoIPAReal
    sio2_robustez_test.go:139: 36 índices leídos de Payload/mm3freeipad.app/level0.sio2!object/dfgdsgdfgg
--- PASS: TestIndicesDeObjetoIPAReal (0.00s)
PASS
ok  	nucleo/maquina	0.016s
```

### Grep de lecturas sin tope en `maquina/`

```
grep -R -n -E 'ReadFrom|io\.ReadAll|ioutil\.ReadAll|buf\.Bytes' maquina --include='*.go'
maquina/maquina.go:1383:			_, err = buf.ReadFrom(io.LimitReader(rc, limiteEntradaSIO2+1))
maquina/imagen_robustez_test.go:31:	datos := append([]byte(nil), buf.Bytes()...)
maquina/imagen_robustez_test.go:107:	return buf.Bytes()
maquina/sio2_robustez_test.go:117:		sio2, err = io.ReadAll(io.LimitReader(rc, limiteEntradaSIO2+1))
maquina/imagenview_b18_test.go:33:	return buf.Bytes()
maquina/jpeg_sio2.go:231:			_, err = buf.ReadFrom(io.LimitReader(rc, limiteEntradaSIO2+1))
maquina/jpeg_sio2.go:236:			original := buf.Bytes()
```

**Resultado: no queda ninguna lectura sin tope en código no-test.** Los dos
`ReadFrom` (`maquina.go:1383`, `jpeg_sio2.go:231`) usan el mismo
`io.LimitReader(rc, limiteEntradaSIO2+1)`; el `buf.Bytes` de
`jpeg_sio2.go:236` opera sobre ese buffer ya acotado. El `io.ReadAll` del
test nuevo también lleva `LimitReader` y actúa sobre un miembro de 242.797
bytes de la IPA versionada; los tres `buf.Bytes` restantes son helpers de
construcción en tests (`imagen_robustez_test.go:31,107` e
`imagenview_b18_test.go:33`). No se encontró ningún otro patrón que acotar.

### Gates

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
ok  	nucleo/maquina	0.524s
ok  	nucleo/loader	0.056s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build ./cmd/ipaejecutar ./cmd/engine
(sin salida, exit 0)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./maquina
(sin salida, exit 0)

gofmt -l maquina/maquina.go maquina/sio2_robustez_test.go
(sin salida)
```

### Qué queda fuera

- Igual que en E2 y E9, `archive/zip` rechaza por sí mismo el ZIP que declara
  poco y expande más (`ErrFormat` al superar `UncompressedSize64`), así que no
  se puede demostrar el corte del `LimitReader` con ese ZIP. Se documenta con
  honestidad y se demuestra el corte propio con la entrada honesta de
  `limiteEntradaSIO2+1` (`sio2_robustez_test.go:39-67`).
- El tope se aplica por entrada, no al total del `.sio2` ni al conjunto de
  recursos; un ZIP con muchas entradas válidas por debajo del tope no se
  acota aquí.
- `i()` sin campos provoca un `slice bounds out of range` en el parser
  (`maquina.go:1392`, preexistente). No se tocó: no forma parte de la lectura
  sin tope y cambiar el parser alteraría el contrato de líneas aceptadas.
  Queda como hallazgo reportado al orquestador, no como deuda de E10.
- No se cubre `js/wasm`: el cambio es equivalente en todos los targets y no
  hay runtime WASI en esta VM para ejecutarlo; no se usó CDP.

Commits: tests, arreglo y documentación, pequeños y en ese orden (sin push).
Estado: **HECHO**. Sin deuda abierta en este frente.

## E11 — guard para líneas `i()` sin campos y honestidad en `zipQueMiente` (2026-12-21)

- Objetivo: cerrar el hallazgo que el crítico Modo B de E10 **confirmó por
  código** tras el APROBAR de aquel frente: en `indicesDeObjeto`, una línea
  `i()` o `i( )` deja `strings.Fields(contenido)` vacío y `campos[1:]`
  dispara `slice bounds out of range`. Era preexistente en la base `c1a550d9`
  y E10 lo había reportado sin tocarlo para no alterar el contrato del parser.
  Además, ajustar el log de `zipQueMiente`, que afirmaba `ErrFormat` como
  texto fijo sin capturar el error real.
- Restricciones cumplidas: un comando por tool-call de shell, sin `&&` ni `;`;
  pesadas con `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M`, suites con `-p 1`;
  sin CDP, sin procesos en segundo plano, temporales en `~/Develop/.tmp`.
  Disco vigilado: `df -h /data` → 734M libres (97 %) al empezar, **sin
  ENOSPC**; no hizo falta `go clean -cache`. HEAD real al empezar:
  `1e0d991c`. Sin push; no se tocaron `docs/BACKLOG.json` ni
  `docs/REGISTRO.md`; no se reescribieron los commits de E10 ni los de A221
  intercalados en `main`.

### Antes / después (rutas absolutas)

| Archivo | Antes | Después |
| --- | --- | --- |
| `/data/home/Develop/Emular/IOS/maquina/maquina.go` | `:1394-1395`: `campos := strings.Fields(contenido)` seguido directamente de `for _, campo := range campos[1:]` | `:1395-1397`: `if len(campos) < 2 { continue }`; el bucle y el parseo a `uint16` en `[0,65535]` quedan idénticos |
| `/data/home/Develop/Emular/IOS/maquina/sio2_robustez_test.go` | `:91` `t.Log("ZIP mentido omitido (ErrFormat de archive/zip)")` afirmaba el tipo sin comprobarlo; no había cobertura de líneas `i()` | `:7` importa `errors`; `:70-107` reproduce la lectura del ZIP mentido, exige que haya error y registra `err` y `errors.Is(err, zip.ErrFormat)`; `:116` test de regresión con `i()`, `i( )`, `i(\t)`, `i(solo)` y cinco líneas válidas |

La semántica de las líneas válidas no cambia: el primer campo se sigue
ignorando y el resto se parsea con `strconv.Atoi`, descartando enteros fuera
de `[0,65535]` y campos no numéricos. Una línea con un solo campo antes no
aportaba índices (y no paniqueaba); ahora se omite igual. Sólo cambia el caso
de cero campos, que antes paniqueaba.

### Rojo (antes del guard)

El guard se añadió después del test de regresión, sin revertir ningún commit:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'TestIndicesDeObjetoLineasVacias' -v ./maquina
=== RUN   TestIndicesDeObjetoLineasVacias
--- FAIL: TestIndicesDeObjetoLineasVacias (0.00s)
panic: runtime error: slice bounds out of range [1:0] [recovered, repanicked]

goroutine 7 [running]:
nucleo/maquina.(*Maquina).indicesDeObjeto(0x3245c8804008, {0x992c4a, 0x6})
	/data/home/Develop/Emular/IOS/maquina/maquina.go:1395 +0x8bc
nucleo/maquina.TestIndicesDeObjetoLineasVacias(0x3245c8772248)
	/data/home/Develop/Emular/IOS/maquina/sio2_robustez_test.go:109 +0x2eb
FAIL	nucleo/maquina	0.005s
FAIL

Exit code: 1
```

### Verde (tras el guard y el ajuste del log)

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'TestIndicesDeObjetoLineasVacias|TestIndicesDeObjetoSinTope|TestIndicesDeObjetoIPAReal' -v ./maquina
=== RUN   TestIndicesDeObjetoSinTope
=== RUN   TestIndicesDeObjetoSinTope/normal
=== RUN   TestIndicesDeObjetoSinTope/sobreTope
    sio2_robustez_test.go:67: entrada de 16777217 bytes omitida en 22.253µs; heap asignado: 6328 bytes
=== RUN   TestIndicesDeObjetoSinTope/zipQueMiente
    sio2_robustez_test.go:107: ZIP mentido omitido; error de lectura reproducido: zip: not a valid zip file (ErrFormat=true)
--- PASS: TestIndicesDeObjetoSinTope (0.01s)
    --- PASS: TestIndicesDeObjetoSinTope/normal (0.00s)
    --- PASS: TestIndicesDeObjetoSinTope/sobreTope (0.01s)
    --- PASS: TestIndicesDeObjetoSinTope/zipQueMiente (0.00s)
=== RUN   TestIndicesDeObjetoLineasVacias
--- PASS: TestIndicesDeObjetoLineasVacias (0.00s)
=== RUN   TestIndicesDeObjetoIPAReal
    sio2_robustez_test.go:175: 36 índices leídos de Payload/mm3freeipad.app/level0.sio2!object/dfgdsgdfgg
--- PASS: TestIndicesDeObjetoIPAReal (0.00s)
PASS
ok  	nucleo/maquina	0.017s
```

El test de regresión devuelve exactamente `[1 2 3 10 65535 7 8 9 11]`: las
líneas `i()`, `i( )`, `i(\t)` y `i(solo)` no añaden nada; `i(obj 1 2 3)`,
`i( 4 10 65535 )`, `i(otro -1 70000 x 7)`, `i(x 8)` e
`i(y 9 no-entero 11)` conservan su resultado de siempre.

### Ajuste de honestidad en `zipQueMiente`

`indicesDeObjeto` no expone el error de lectura, así que el test reproduce la
lectura sobre el mismo ZIP modificado (`sio2_robustez_test.go:94-107`): abre
el miembro con `f.Open()`, hace `io.ReadAll(io.LimitReader(...))` y exige que
`err != nil`. El log imprime el error real —medido: `zip: not a valid zip
file`— junto a `errors.Is(err, zip.ErrFormat)`, que en esta ejecución dio
`true`. Antes se imprimía `ErrFormat` como texto fijo, sin comprobarlo.

### Gates

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
ok  	nucleo/maquina	0.486s
ok  	nucleo/loader	0.058s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build ./cmd/ipaejecutar ./cmd/engine
(sin salida, exit 0)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./maquina
(sin salida, exit 0)

gofmt -l maquina/maquina.go maquina/sio2_robustez_test.go
(sin salida)
```

### Qué queda fuera

- El guard sólo evita el pánico; no valida la sintaxis general de la línea
  `i(...)`. Una línea con un solo campo sigue sin aportar índices, igual que
  antes del arreglo.
- No se modificó `imagen_robustez_test.go:186`, que conserva su log histórico
  de E9 con `ErrFormat` como texto fijo: E11 ajusta sólo el test de E10 que
  señaló el crítico.
- No se cubre `js/wasm` ni se usó CDP, según restricciones del encargo.

Commits: arreglo+test y documentación, pequeños y en ese orden (sin push).
Estado: **HECHO**. Sin deuda abierta en este frente.

## E12 — prevalidación de dimensiones JPEG antes de `jpeg.Decode` (2026-12-21)

Cierra en JPEG el mismo patrón que E9 cerró en PNG (`imagen.go:22`):
`decodificarJPEGSio2` llamaba a `jpeg.Decode` con los bytes de la app y sólo
después miraba `foto.Bounds()`. Un SOF con dimensiones enormes hace que
`image/jpeg` reserve el mapa completo antes de descubrir que faltan datos
entrópicos. El fallback con el original del `.sio2` tenía el mismo orden.

### Antes / después (rutas absolutas)

- `/data/home/Develop/Emular/IOS/maquina/jpeg_sio2.go:80` (antes):
  `foto, err := jpeg.Decode(bytes.NewReader(fuente))` como primera lectura del
  búfer; comprobación de `ancho > 4096 || alto > 4096` en la línea 98.
- `/data/home/Develop/Emular/IOS/maquina/jpeg_sio2.go:85-89` (después):
  `jpeg.DecodeConfig` y rechazo por dimensiones antes del `jpeg.Decode` de la
  línea 92; la comprobación posterior sobre `foto.Bounds()` se conserva en la
  línea 114 usando el mismo helper.
- `/data/home/Develop/Emular/IOS/maquina/jpeg_sio2.go:102-103` (después): el
  original devuelto por `jpegDelNivel` pasa por `DecodeConfig` antes de su
  `jpeg.Decode`.
- `/data/home/Develop/Emular/IOS/maquina/jpeg_sio2.go:147`: helper
  `dimensionesJPEGValidas(image.Config)`; límites `> 0` y `<= 4096` por eje,
  idénticos a los que ya aplicaba el código. No se tocó el tope de entrada de
  `16<<20` (`jpeg_sio2.go:73`) ni `asignarArena`.
- `/data/home/Develop/Emular/IOS/maquina/jpeg_robustez_test.go:22` genera un
  JPEG mínimo (SOI + SOF0 + SOS + EOI) sin datos entrópicos; `DecodeConfig`
  devuelve las dimensiones pedidas y `Decode` falla al usarlas. El test
  `TestRobustezJPEGDimensionesSOF` cubre 20000x20000, 5000x5000, un JPEG válido
  de 4x4 y el fallback con un `.sio2` en memoria; `TestDimensionesJPEGValidas`
  (línea 246) cubre los bordes del helper.

### Rojo (antes del arreglo)

Commit `a67d2644`. Comando literal:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run TestRobustezJPEGDimensionesSOF -v ./maquina
```

Salida literal (fragmento; el motivo es de `image/jpeg`, no de dimensiones):

```
=== RUN   TestRobustezJPEGDimensionesSOF/enorme20000
    jpeg_robustez_test.go:116: motivo=["hle: sio2ImageLoadJPEG nativo: invalid JPEG format: uninitialized Huffman table (tam=37, datos=0x4000)"], esperado «dimensiones no válidas» (sin decodificar el mapa)
=== RUN   TestRobustezJPEGDimensionesSOF/sobreLimite5000
    jpeg_robustez_test.go:137: motivo=["hle: sio2ImageLoadJPEG nativo: invalid JPEG format: uninitialized Huffman table (tam=37, datos=0x4000)"], esperado «dimensiones no válidas» (sin decodificar el mapa)
=== RUN   TestRobustezJPEGDimensionesSOF/valido4x4
=== RUN   TestRobustezJPEGDimensionesSOF/fallbackOriginalValido
--- FAIL: TestRobustezJPEGDimensionesSOF (0.02s)
    --- FAIL: TestRobustezJPEGDimensionesSOF/enorme20000 (0.00s)
    --- FAIL: TestRobustezJPEGDimensionesSOF/sobreLimite5000 (0.01s)
    --- PASS: TestRobustezJPEGDimensionesSOF/valido4x4 (0.00s)
    --- PASS: TestRobustezJPEGDimensionesSOF/fallbackOriginalValido (0.01s)
FAIL
FAIL	nucleo/maquina	0.023s
FAIL
```

Antes de reordenar las aserciones se midió también la reserva: `el rechazo
reservó 600021544 bytes (> 8 MiB)` para 20000x20000 y `37640760 bytes` para
5000x5000, contra un umbral de 8 MiB. Esa medición quedó en el test como
invariante del arreglo.

### Verde (tras el arreglo)

Mismo comando, con `TestDimensionesJPEGValidas` añadido al patrón `-run`:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'TestRobustezJPEGDimensionesSOF|TestDimensionesJPEGValidas' -v ./maquina
```

```
=== RUN   TestRobustezJPEGDimensionesSOF/enorme20000
    jpeg_robustez_test.go:123: SOF 20000x20000 rechazado en 13.461µs; heap asignado: 14440 bytes
=== RUN   TestRobustezJPEGDimensionesSOF/sobreLimite5000
    jpeg_robustez_test.go:141: SOF 5000x5000 rechazado; heap asignado: 14440 bytes
=== RUN   TestRobustezJPEGDimensionesSOF/valido4x4
=== RUN   TestRobustezJPEGDimensionesSOF/fallbackOriginalValido
--- PASS: TestRobustezJPEGDimensionesSOF (0.01s)
    --- PASS: TestRobustezJPEGDimensionesSOF/enorme20000 (0.00s)
    --- PASS: TestRobustezJPEGDimensionesSOF/sobreLimite5000 (0.00s)
    --- PASS: TestRobustezJPEGDimensionesSOF/valido4x4 (0.00s)
    --- PASS: TestRobustezJPEGDimensionesSOF/fallbackOriginalValido (0.00s)
=== RUN   TestDimensionesJPEGValidas
--- PASS: TestDimensionesJPEGValidas (0.00s)
PASS
ok  	nucleo/maquina	0.013s
```

El motivo del rechazo pasa a ser `dimensiones no válidas (20000x20000)` y la
reserva cae de ~600 MB a 14 KB. El JPEG válido sigue escribiendo ancho, alto,
3 componentes y los RGB en la dirección de píxeles, con su evento
`hle: sio2ImageLoadJPEG nativo`, `GanchosJpeg=1` y `GanchosFallo=0`. El fallback
sigue activándose (`se usa el original del nivel`) y decodificando el original
del ZIP.

### Gates

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
ok  	nucleo/maquina	0.489s
ok  	nucleo/loader	0.055s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go build ./cmd/ipaejecutar ./cmd/engine
(sin salida, exit 0)

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go vet ./maquina
(sin salida, exit 0)

gofmt -l maquina/jpeg_sio2.go maquina/jpeg_robustez_test.go
(sin salida)
```

### Qué queda fuera

- No se cubre por separado el rechazo del original del `.sio2` por dimensiones:
  `jpegDelNivel` exige que los primeros 4096 bytes del búfer y del original
  coincidan, así que un SOF enorme ya se rechaza en el búfer y el fallback no
  se alcanza. La prevalidación del original (`jpeg_sio2.go:102`) queda cubierta
  por el test de fallback válido en lo que respecta a no alterar el camino
  normal.
- No se probó `js/wasm` ni se usó CDP, por restricciones del encargo. Tampoco
  se lanzaron procesos en segundo plano.
- Disco `df -h /data`: 565 M libres al 98 % al empezar, 524 M al terminar; sin
  ENOSPC y sin `go clean -cache`.

Commits: `a67d2644` (test rojo), `e8ca36e5` (arreglo + test del helper) y el
de documentación (sin push). Estado: **HECHO**.

### Nota tras la crítica Modo B — aserción de contenido RGB (2026-12-21)

El crítico confirmó el arreglo pero señaló una laguna CONFIRMADA: `valido4x4`
comprobaba ancho, alto, componentes, puntero, evento y contadores, pero no leía
los píxeles devueltos, dejando sin aserción el bucle de copia RGB de
`jpeg_sio2.go:125-134`. Se añade la comprobación en
`maquina/jpeg_robustez_test.go:171-191` sobre `m.Memoria.Rango(pixeles, 4*4*3)`.

La semilla pasa a ser un JPEG 4x4 con la mitad izquierda roja y la derecha
azul; con píxeles aislados el submuestreo de croma oscurecía tanto los valores
que la aserción no era significativa (`(0,0)=(80,54,0)`, `(3,3)=(26,13,91)`).
Valores medidos en el camino real con la semilla de mitades, antes de fijar la
tolerancia: `(0,0)=(255,1,2)`, `(1,3)=(252,0,0)`, `(2,0)=(0,3,255)`,
`(3,3)=(1,4,255)`. La aserción exige `(255,0,0)` y `(0,0,255)` con margen
`±16` por canal: cubre la desviación máxima observada (4) con holgura para el
redondeo de YCbCr y subsampling, sin permitir confundir rojo con azul.

Comandos literales y salidas tras la corrección:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -v -run 'TestRobustezJPEG|TestDimensionesJPEG' ./maquina
--- PASS: TestRobustezJPEGDimensionesSOF/valido4x4 (0.00s)
PASS
ok  	nucleo/maquina	0.022s

tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
ok  	nucleo/maquina	0.443s
ok  	nucleo/loader	0.053s

gofmt -l maquina/jpeg_robustez_test.go
(sin salida)
```

Sin cambios en el motor: la laguna era de cobertura del test, no de
comportamiento. Disco 522 M libres al 98 %, sin ENOSPC. Sin push, sin tocar
`BACKLOG`/`REGISTRO` y sin reescribir commits.

## E13 — reutilización del heap y pérdida del par de colisión (2026-12-22)

**Síntoma.** En level1 la bola no colisiona con la placa `start` con el
asignador de mapa; con `IOS_HEAP_BUMP=1` o `IOS_HEAP_CANARIO=1` sí (reposa a
z=5,49 y se expulsa al hundirla).

**Cadena medida** (arnés `cmd/ipaejecutar`, misma receta y secuencia):

1. `btDbvtBroadphase::setAabb` (0x1E898) recibe el AABB correcto de la bola
   en ambos modos (`DBVT-SETAABB`).
2. `btDbvtTreeCollider::Process(nodo0,nodo1)` (0x1EE44, datos del proxy en
   nodo+0x24) compara los volúmenes bola/placa con bump (`DBVT-PAR`, 60
   coincidencias) pero no con mapa.
3. `btHashedOverlappingPairCache::internalAddPair` (0x2B510) nunca se llama
   para la bola en level1 con mapa; con bump se repite.
4. Con mapa no hay ningún manifold en level1 tras `manreset`; con bump solo
   bola/placa. `PARPROX` no encuentra la entrada conjunta en el pair cache con
   mapa y sí con bump.
5. El AABB del proxy, los grupos/máscaras de filtrado (bola g=1 m=0xFFFF,
   placa g=2 m=0xFFFD) y la pertenencia al mismo mundo de colisión son iguales
   en ambos modos; los bloques de rb/proxy son asignaciones de
   `btAlignedAllocInternal` en ambos.

**Causa acotada.** La reutilización de bloques del heap emulado. El vigilante
`IOS_HEAP_VIGILA=1` (maquina/heap_vigila.go) documenta en la transición de
nivel un use-after-free real del subsistema de sonido (bloque de 96 B de
`sio2SoundInit` liberado por `sio2SoundFree+0x35`, liberado dos veces más y
reutilizado después). Pero el UAF por sí solo no basta: con la política
exacta el vigilante sigue viendo UAF (uaf=6, dobles=3) y la física funciona.

**Políticas evaluadas** con el mismo A/B de la placa:

| política | par bola/placa | heap final | estabilidad |
|---|---|---|---|
| mapa histórico (primera adaptación + división) | NO | 23 % | estable |
| exacta (reutilizar solo tamaño exacto, con fusión) | SÍ | 44 %, hueco 6,1 MB | estable |
| clases (listas segregadas, sin fusión) | contacta otros objetos, no la placa | — | termina detenida |
| híbrida (clases ≤1024 B + fusión grandes) | — | — | termina detenida |
| bump | SÍ | 45 % | estable |
| canario (+16, realloc reubica) | SÍ | 44 % | estable |

Las variantes de clases se detienen en `btDbvt::insertleaf` con un puntero de
nodo basura; el vigilante no delata solapes ni escrituras tardías antes del
fallo, así que la causa de esa corrupción queda **abierta** y esas políticas
no se adoptan.

**Integrado.** `reservarHeap` en modo mapa reutiliza un hueco solo si su
tamaño es exacto (`IOS_HEAP_POLITICA` puede forzar `primera`, `mejor`,
`clases` o `hibrida` para diagnóstico); `reiniciarEstado` limpia el mapa y
reindexa el registro al reiniciar; `realloc` de un puntero ya liberado no
suelta el bloque recién entregado. Pruebas en `maquina/heap_asignador_test.go`
y adaptación de `TestHeapReutilizaBloquesLiberados` /
`TestHeapNoEntregaDosVecesLaMismaDireccion`.
