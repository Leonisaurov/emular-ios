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
