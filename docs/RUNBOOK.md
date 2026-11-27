# Runbook operativo — Emular/IOS

> Runbook de operaciones repetibles para el proyecto Emular/IOS. Refleja el
> estado observable a 2026-11-27 y los contratos vigentes en `AGENTS.md` (§4,
> §6, §7) y `docs/ESTADO.md` (§3). Refleja D5 y D6 como confirmadas (2026-11-27). Todas las rutas y targets
> citados se han comprobado en este directorio; ningún comando de este runbook
> instala software, lee código externo ni clona repositorios.

Convención de evidencia usada en todo el documento:

- **[EJECUTADO]** = comando lanzado para escribir este runbook, con salida literal.
- **[PROPUESTO]** = comando verificado contra `Makefile`, `scripts/`, el árbol de
  directorios o el código propio del proyecto, pero no ejecutado en esta sesión.
- **[BLOQUEADO]** = depende de un binario ausente o de una decisión abierta.

Raíz de ejecución de todos los comandos: `/home/rocky/Develop/Emular/IOS`.
Idioma de documentos e informes: español. Un comando por llamada de shell; el
directorio se indica con `workdir`, nunca con `cd X && ...`.

## Perfil `tcr` vigente (obligatorio)

La RAM total del entorno es 764 MiB. El perfil por defecto de `tcr` (reserva 1 GiB)
mata las tareas con exit 137. El perfil operativo es:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G <cmd>
```

Las variables de entorno van precedidas de `env` cuando el comando es `go`:

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G env GOOS=js GOARCH=wasm go build -o build/sonda.wasm ./cmd/sonda
```

No se pasa `-j`: `tcr` calcula los jobs (`MAKEFLAGS`, `CARGO_BUILD_JOBS`). Los
scripts `scripts/build.sh` y `scripts/test.sh` ya llevan el perfil incorporado,
así que NO se les añade otro `tcr` al llamarlos desde `make`.

---

## 1. Arranque del servidor en 8765 y comprobación HTTP

El puerto es fijo: **8765**. No se inventa otro puerto ni se lanza un segundo
servidor para probar otra cosa.

**[PROPUESTO — arranque canónico, desde la raíz del proyecto]**

```
python3 -m http.server 8765 --directory web
```

Salida esperada: sin salida en stdout; en stderr la línea de servicio
`Serving HTTP on 0.0.0.0 port 8765 (http://0.0.0.0:8765/) ...`. Se lanza en
segundo plano.

**[EJECUTADO — comprobación obligatoria antes de dar por visible el diseño]**

```
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html
```

Salida literal obtenida:

```
200 27494
```

Salida esperada en general: `200 <tamaño>` con tamaño mayor que cero. El tamaño
puede variar si cambia `web/index.html`: `docs/ESTADO.md:45` registró `200 27417`
en una medición anterior, mientras que la comprobación de este runbook devolvió
`200 27494` sobre el fichero actual. Si el código no es 200 o el puerto está
ocupado, se reporta la salida literal y se pregunta antes de cambiar de puerto.

**[EJECUTADO — inventario de lo que sirve el puerto, comprobado con `ls`]**

```
ls -la web
```

Salida esperada (fragmento literal de la salida obtenida):

```
-rw-r--r--. 1 rocky rocky    27494 Nov 27 01:38 index.html
-rwxr-xr-x. 1 rocky rocky 2502892 Nov 27 01:37 sonda.wasm
-rw-r--r--. 1 rocky rocky    16992 Nov 27 01:37 wasm_exec.js
```

El servidor ya estaba vivo durante esta sesión (verificado por HTTP 200), por lo
que no se lanzó una segunda instancia.

---

## 2. Compilación `js/wasm` y `wasip1/wasm`

Targets confirmados con `go tool dist list` (ambas entradas aparecen en la
salida literal): `js/wasm` y `wasip1/wasm`. Go instalado: **1.27.4**.

**[EJECUTADO — comprobación del toolchain]**

```
go version
```

Salida literal:

```
go version go1.27.4 (Red Hat 1.27.4-1.el9_9) linux/amd64
```

**[EJECUTADO — targets]**

```
go tool dist list
```

Salida esperada: la lista completa de la instalación; las dos líneas relevantes
son literalmente `js/wasm` y `wasip1/wasm`.

### 2.1 Vía canónica: Makefile y scripts

Targets presentes en `Makefile:1-12`: `build-js`, `build-wasi`, `test`,
`verificar`. `scripts/build.sh` acepta `js` y `wasi`; `scripts/test.sh` ejecuta
los tests. Cada script sitúa la raíz del proyecto por su propia ruta, así que
funcionan desde cualquier directorio.

**[PROPUESTO — compilar js/wasm]**

```
make build-js
```

Salida esperada (el `make` imprime la receta; `go build` no imprime nada si
termina bien):

```
./scripts/build.sh js
```

Artefacto: `build/sonda.wasm`. No se ilumina nada más.

**[PROPUESTO — compilar wasip1/wasm]**

```
make build-wasi
```

Salida esperada:

```
./scripts/build.sh wasi
```

Artefacto: `build/sonda.wasi.wasm`.

**[PROPUESTO — comprobación de los binarios]**

```
file build/sonda.wasm build/sonda.wasi.wasm
```

**[EJECUTADO] Salida literal:**

```
build/sonda.wasm:      WebAssembly (wasm) binary module version 0x1 (MVP)
build/sonda.wasi.wasm: WebAssembly (wasm) binary module version 0x1 (MVP)
```

### 2.2 Vía directa (equivalente a lo que hace cada script)

**[PROPUESTO]**

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G env GOOS=js GOARCH=wasm go build -o build/sonda.wasm ./cmd/sonda
```

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G env GOOS=wasip1 GOARCH=wasm go build -o build/sonda.wasi.wasm ./cmd/sonda
```

Salida esperada de ambos: vacía en caso de éxito; el error, si lo hay, se lee
literalmente y se reporta. Las recetas exactas están en
`scripts/build.sh:15` y `scripts/build.sh:19`.

**[BLOQUEADO — ejecución de los módulos WASM]** No hay `node`, `deno`, `bun`,
`wasmtime`, `wasmer` ni `wazero` en el PATH (evidencia en
`docs/VERIFICACION-WASM.md:108`). Sin instalación autorizada no se afirma que
`js/wasm` o `wasip1/wasm` hayan sido ejecutados. La verificación disponible es
estática (`file`, cabecera `0061736d01000000`) y HTTP. Instalar un runtime
requiere permiso explícito; ver §7.

---

## 3. Tests y `make verificar`

**[PROPUESTO — tests sueltos, con `-p 1` para bajar el pico de memoria]**

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./...
```

Salida esperada: los paquetes del módulo `nucleo` en `ok` (o `[no test files]`
para los comandos), sin `FAIL`. Verificada literalmente dentro de `make verificar`.

**[PROPUESTO — target individual]**

```
make test
```

Salida esperada: `./scripts/test.sh` y después el mismo bloque `ok` de `go test`.

**[EJECUTADO — verificación completa: build-js + build-wasi + test]**

```
make verificar
```

Salida literal obtenida:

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

`make verificar` es la puerta mínima antes de reportar que la Fase 2 construye y
prueba. `(cached)` es esperable en ejecuciones repetidas; un `ok` sin sufijo
también es válido. Cualquier `FAIL` rompe la puerta: ver §5.

---

## 4. Ejecución de demos con `cmd/verificar` y `cmd/nucleo`

La demo propia mínima es `testdata/demo_minima.json` (presente, único fichero en
`testdata/`). Ambos comandos son nativos: no ejecutan WASM ni navegador.

### 4.1 `cmd/verificar`: cadena loader → core

Uso según `cmd/verificar/main.go:29-35`: `verificar [ruta-a-demo.json]`; sin
argumento usa `testdata/demo_minima.json`. Más de un argumento produce
`error: uso: verificar [ruta-a-demo.json]` y exit 1.

**[EJECUTADO]**

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/verificar
```

Salida literal obtenida:

```
entrada: 0x00008000
segmentos: 2
simbolos:
  fin = 0x00009003
  inicio = 0x00008000
memoria:
  0x00008000: 0x04030201
  0x00009000: 0x00CCBBAA
eventos:
  [carga] símbolo fin resuelto en 0x9003
  [carga] símbolo inicio resuelto en 0x8000
```

**[PROPUESTO — ruta explícita]**

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/verificar testdata/demo_minima.json
```

Salida esperada: idéntica a la anterior (misma ruta por defecto).

### 4.2 `cmd/nucleo`: traza del intérprete ARMv7

Uso según `cmd/nucleo/main.go:32-43`: opciones **antes** de la ruta;
`-pasos N` (por defecto 64), `-memoria N` (por defecto 65536), `-thumb`
(intérprete Thumb de 16 bits; por defecto A32), y a lo sumo una ruta de demo.

**[EJECUTADO — traza corta para evidencia legible]**

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/nucleo -pasos 3
```

Salida literal obtenida (fragmento representativo, líneas exactas):

```
demo: testdata/demo_minima.json
entrada: 0x00008000
memoria: 65536 bytes
modo: a32
simbolos:
  fin=0x00009003
  inicio=0x00008000
segmentos: 2
paso=001 pc=0x00008000 R0=00000000 ... R14=00000000 cpsr=0x00000000 nzcv error:instrucción no implementada
  aviso: instrucción no implementada en 0x00008000; registrada y continúa
resumen:
  pasos=3 ejecutados=0 omitidos=3
  pc_final=0x0000800C cpsr_final=0x00000000 nzcv
  parada=limite-de-pasos
eventos: 8
  [000] carga: símbolo fin resuelto en 0x9003
  [001] carga: símbolo inicio resuelto en 0x8000
  [002] no-implementado: condición distinta de AL
  [003] nucleo: paso 1 en 0x00008000 devolvió instrucción no implementada (pc final 0x00008004)
```

Los tres pasos reales mostraron el mismo patrón (`error:instrucción no
implementada`, `condición distinta de AL`, PC avanzando de 0x8000 a 0x800C).
Esto es un estado observado de la demo mínima, **no** una ejecución funcional de
la demo V1 descrita en `docs/DEMO-V1.md`.

**[PROPUESTO — invocación por defecto y variante Thumb]**

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/nucleo
```

```
tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/nucleo -thumb -pasos 3 testdata/demo_minima.json
```

Salida esperada: la misma cabecera y el mismo `resumen:`/`eventos:`; en la
variante, `modo: thumb16`. La traza por defecto tiene hasta 64 líneas `paso=`.
La parada `limite-de-pasos` no es un fallo del comando: significa que se agotó
`-pasos`.

---

## 5. Qué hacer si aparece exit 137 o un `FAIL`

### 5.1 exit 137 (tcr mató el proceso)

1. Copiar la salida literal y el exit code al informe; no disimularlo.
2. No relanzar el comando original «a ver si ahora». No sustituir el perfil por
   el `tcr` por defecto: ese es precisamente el que reserva 1 GiB con solo 764 MiB
   de RAM.
3. Comprobar memoria con `free -h` y con `tcr -v <cmd>` (salida esperada: detalle
   de cgroup con `MemoryHigh=256M`, `MemoryMax=512M`).
4. Ajustar **con evidencia** y con aprobación del dueño del cambio: subir `-m`
   o `-H` del perfil, o bajar paralelismo (los tests ya usan `-p 1`). La causa
   típica es `-r 16M` (RAM libre por debajo del umbral) o `MemoryMax=512M`.
5. Reportar la salida literal y la vía concreta propuesta; no declarar cerrada
   la fase afectada.

### 5.2 `FAIL` en tests o error de build

1. Pegar el bloque literal de `go test`/`go build`, con el paquete y el mensaje.
2. Aislar el paquete: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./core`
   (sustituir `core` por el paquete que falla; los paquetes presentes son
   `core`, `cpu`, `loader`, `platform`).
3. Si el fallo está en la demo, repetir `cmd/nucleo -pasos N` con `N` pequeño y
   comparar la traza con `docs/DEMO-V1.md` §4 y §8: el primer caso a aislar son
   los bits de condición y la transición A32 → Thumb (`docs/DEMO-V1.md:247-254`).
4. `go test` sin `FAIL` pero con `[no test files]` en los comandos es normal.
5. Solo se aplica lo confirmado; lo incierto se reporta como pregunta abierta y
   pasa a `critico`. No se marca `make verificar` como superado si hubo `FAIL`.

---

## 6. Decisiones D5/D6 confirmadas y qué no se debe afirmar

Registro canónico: `docs/DECISIONES.md`. Resumen vigente en `AGENTS.md` §2:
las seis decisiones D1–D6 están **CONFIRMADA** (2026-11-27).

- **D5 CONFIRMADA**: intérprete para V1 y V3; recompilación a WASM solo si un
  benchmark la justifica (fase posterior, no decisión pendiente).
- **D6 CONFIRMADA**: un solo hilo cooperativo; `SharedArrayBuffer` y workers
  quedan diferidos a fase posterior.

Con estas decisiones vigentes, **no se debe afirmar** que:

- se usa recompilación o JIT en V1 o V3 sin evidencia de benchmark;
- se usan hilos, `SharedArrayBuffer` o workers en el núcleo (D6 los difiere);
- la demo V1 de `docs/DEMO-V1.md` pasó sus criterios de aceptación por el hecho
  de que `cmd/verificar` o `cmd/nucleo` impriman una traza (la traza ejecutada
  muestra instrucciones no implementadas);
- los módulos `js/wasm` o `wasip1/wasm` se ejecutaron en navegador/runtime (solo
  se han compilado y validado estáticamente);
- se arranca iOS real, se restaura firmware o se elude DRM;
- AArch64 o IPA reales están operativos (D1 y D3 diferidos: 32 bits y demos
  propias primero).

La Fase 3 ya no depende de D5 ni D6: ambas están confirmadas, con valores
vinculantes. La recompilación a WASM y los hilos/workers son fase posterior
condicionada a un benchmark o a una orden explícita, no decisión pendiente.

---

## 7. Qué NO hacer

- **No cambiar de puerto.** Toda vista previa y prueba HTTP usa 8765. Si está
  ocupado o el código no es 200, se reporta y se pregunta.
- **No lanzar un segundo servidor** ni alternar entre puertos para «probar otra
  cosa». El servidor de esta sesión ya responde 200.
- **No usar el perfil por defecto de `tcr`** (`tcr <cmd>`): en 764 MiB reserva
  1 GiB y produce exit 137. Tampoco duplicar límites ni pasar `-j`.
- **No instalar runtimes** (Node/Deno/Bun/wasmtime/Wasmer/WasmEdge/Wazero) ni
  paquetes del sistema sin permiso explícito; no hay runtime JS/WASI en el PATH
  y su instalación es una decisión, no un paso de runbook.
- **No leer código fuente de proyectos externos ni clonar repositorios.** Solo
  descripciones generales, FAQs, blogs de arquitectura y especificaciones de
  formato; si una página contiene código, no se lee. Referencias de ideas
  permitidas: touchHLE, arm64js, unicorn-wasm, vphone-cli, Darling, Corellium,
  iSH, Qiling, Rosetta 2 (solo alto nivel).
- **No inventar comandos ni rutas.** Los targets son los del `Makefile`; las
  demos están en `testdata/`; los ejecutables son `cmd/sonda`, `cmd/verificar` y
  `cmd/nucleo`. `make verificar` ya invoca los tres pasos con el perfil correcto.
- **No afirmar `200`, `ok` o «listo» sin comando literal y salida literal.**
- **No saltar fases** (diseño visible → construcción → funcionalidad) ni dar por
  cerrada una fase sin criterio verificado.

---

## 8. Evidencia de este runbook

Comandos ejecutados para verificar que las rutas y targets citados existen:
`read` de `Makefile`, `scripts/build.sh`, `scripts/test.sh`, `docs/ESTADO.md`,
`docs/VERIFICACION-WASM.md`, `docs/DEMO-V1.md`, `cmd/verificar/main.go` y
`cmd/nucleo/main.go`; `ls -la cmd/verificar cmd/nucleo cmd/sonda build web`.
Salida literal relevante ya pegada en §1, §2, §3 y §4.

Verificación documental del propio entregable **[EJECUTADO]**:
`wc -l docs/RUNBOOK.md` y
`grep -n '8765\|tcr -r 16M' docs/RUNBOOK.md`. Criterio: ≥80 líneas y ≥3
coincidencias. Las salidas literales finales se reportan en el mensaje de
cierre; se omiten aquí para que el documento no quede desincronizado al
añadir estas propias líneas de evidencia.

Nota de perfil `tcr`: el perfil vigente, usado en todo este runbook y citado en
`docs/DEMO-V1.md:239`, es el de `AGENTS.md` §7 y `docs/ESTADO.md:35`:
`tcr -r 16M -c 2 -H 256M -m 512M -s 2G`.
