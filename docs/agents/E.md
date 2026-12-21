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
