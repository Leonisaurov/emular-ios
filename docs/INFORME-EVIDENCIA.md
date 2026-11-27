# Informe de evidencia ejecutable — Emular/IOS

> Documento de evidencia, no de decisiones. Recopila en un solo lugar los
> comandos ejecutados y sus salidas **literales**, sin inventar resultados.
> Fecha: 2026-11-27. Directorio de trabajo: `/home/rocky/Develop/Emular/IOS`.
> El directorio **no es repositorio git**. Todo comando pesado se ejecuta con
> el perfil `tcr -r 16M -c 2 -H 256M -m 512M -s 2G` vigente (RAM total 764 MiB).
> Este agente **no edita código**: solo ejecuta, lee y transcribe.

## 0. Alcance y método

Se ejecutaron seis comandos obligatorios más cinco de apoyo. Cada apartado
incluye el directorio, el comando literal, la salida literal y el código de
salida. La salida se reproduce tal cual, incluidos espacios y tabuladores.

Convención: `Exit code: 0` significa que el shell devolvió 0. No se afirma
"éxito" de un comportamiento que no se haya observado en la salida.

Límites de esta recopilación:

- No se leyó código fuente de proyectos externos ni se clonaron repositorios
  (regla §1 de `AGENTS.md`).
- No se lanzó navegador ni motor JS: no hay `node`, `deno`, `bun`, `wasmtime`
  ni `wasmer` instalados (ver §2.4). Por tanto **no se verifica ejecución de
  JS en navegador**.
- D5 y D6 están `CONFIRMADA` (2026-11-27): intérprete para V1/V3 con recompilación diferida a benchmark, y un solo hilo cooperativo con SAB/workers diferidos (`docs/DECISIONES.md`).

---

## 1. Fase 0 — Entorno y toolchain

### 1.1 Versión de Go

Directorio: `/home/rocky/Develop/Emular/IOS`

```
$ go version
go version go1.27.4 (Red Hat 1.27.4-1.el9_9) linux/amd64
```

Exit code: 0

### 1.2 Targets WASM confirmados

```
$ go tool dist list | grep -E '^(js/wasm|wasip1/wasm)$'
js/wasm
wasip1/wasm
```

Exit code: 0

### 1.3 Memoria del entorno (justificación del perfil `tcr`)

```
$ free -h
               total        used        free      shared  buff/cache   available
Mem:           764Mi       552Mi        16Mi       0.0Ki       212Mi       212Mi
Swap:          4.0Gi       807Mi       3.2Gi
```

Exit code: 0

**Observación literal:** `Mem:` total `764Mi`, `Swap:` total `4.0Gi`. Esto
corrobora el perfil operativo documentado en `docs/ESTADO.md` §3.

---

## 2. Fase 1 — Diseño visible

### 2.1 Servidor y respuesta HTTP

El servidor está vivo en el puerto fijo 8765. Comando de arranque canónico
según `AGENTS.md` §4 (no se lanzó un segundo servidor):

```
python3 -m http.server 8765 --directory web
```

Verificación obligatoria ejecutada:

```
$ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html
200 27494
```

Exit code: 0

**Resultado:** código HTTP `200`, 27494 bytes descargados. Coincide con el
tamaño de `web/index.html` listado por el sistema de archivos.

### 2.2 Contrato público `window.NucleoUI` (D4: launcher + debugger)

Citas literales obtenidas de nuestros propios archivos (no código externo):

- `web/app.js:149` → `window.NucleoUI = Object.freeze({`
- `web/app.js:151` → `selectApp: function (appName) {`
- `web/app.js:157` → `setEngineState: function (text, level) {`
- `web/index.html:76` → `<!-- Pantalla: launcher de apps. IDs públicos para enlace con Go/WASM. -->`

Exit code: 0 (grep sobre archivos del proyecto)

### 2.3 Artefacto servo versus artefacto compilado

```
$ cmp -s build/sonda.wasm web/sonda.wasm; echo "cmp exit=$?"
cmp exit=0
```

Exit code: 0 — el WASM servido en `web/` es byte-idéntico al de `build/`.

### 2.4 Ausencia de ejecutores JS/WASM (NO VERIFICABLE)

```
$ for x in node deno bun wasmtime wasmer; do printf '%s: ' "$x"; command -v "$x" || echo 'NO ENCONTRADO'; done
node: NO ENCONTRADO
deno: NO ENCONTRADO
bun: NO ENCONTRADO
wasmtime: NO ENCONTRADO
wasmer: NO ENCONTRADO
```

Exit code: 1 del bucle (ningún ejecutable localizado). **Consecuencia:** la
carga y ejecución del módulo en un entorno JS real queda marcada como
**no verificable en este entorno**. La respuesta HTTP y el contrato `NucleoUI`
sí están verificados; el comportamiento runtime del navegador, no.

---

## 3. Fase 2 — Construcción correcta

### 3.1 Suite completa de tests

```
$ tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 -count=1 ./...
?   	nucleo/cmd/nucleo	[no test files]
?   	nucleo/cmd/sonda	[no test files]
?   	nucleo/cmd/verificar	[no test files]
ok  	nucleo/core	0.004s
ok  	nucleo/cpu	0.006s
ok  	nucleo/loader	0.003s
ok  	nucleo/platform	0.003s
```

Exit code: 0. Sin caché (`-count=1`): los cuatro paquetes con tests pasan en
`tiempos de 0.003s–0.006s`. Los tres `cmd/` no tienen tests declarados.

### 3.2 Objetivo `make verificar`

`Makefile:12` → `verificar: build-js build-wasi test`. Los scripts internos
ya llevan `tcr` (`scripts/build.sh:15,19` y `scripts/test.sh:11`).

```
$ make verificar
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

Exit code: 0. Se reconstruyeron ambos targets y se ejecutó la suite (en este
caso con resultados `cached`).

### 3.3 Arnés `cmd/verificar` sobre la demo mínima

```
$ tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/verificar testdata/demo_minima.json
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

Exit code: 0. La salida muestra punto de entrada, dos segmentos cargados en
memoria little-endian y dos símbolos resueltos, coherentes con
`testdata/demo_minima.json` (`entry: 0x8000`, `fin: 0x9003`).

### 3.4 Identificación de los artefactos WASM

```
$ file build/sonda.wasm build/sonda.wasi.wasm
build/sonda.wasm:      WebAssembly (wasm) binary module version 0x1 (MVP)
build/sonda.wasi.wasm: WebAssembly (wasm) binary module version 0x1 (MVP)
```

Exit code: 0. Ambos artefactos son módulos WebAssembly MVP válidos según
`file`. Esto verifica el **formato**, no la ejecución.

---

## 4. Fase 3 — Funcionalidad

**No hay ejecución verificable de la demo dentro del emulador.** Lo que existe
es diseño documentado:

- `docs/DEMO-V1.md` describe la demo propia V1 (274 líneas según
  `docs/INDICE.md:23`): **solo diseño**.
- `docs/ESTADO.md:15` registra la Fase 3 como «Acotada; sin cierre declarado»;
  la dependencia de D5 y D6 que allí se menciona ya no aplica: ambas están
  confirmadas (2026-11-27).
- `docs/DECISIONES.md` tiene D5 (intérprete para V1/V3; recompilación solo con
  benchmark) y D6 (un solo hilo cooperativo; SAB/workers diferidos) como
  `CONFIRMADA`.

El único ejecutable observado en esta fase es el arnés de carga de §3.3, que
resuelve símbolos y segmentos pero **no ejecuta instrucciones ARM**. Cualquier
afirmación de «demo funcionando en el emulador» sería inventada: no hay salida
que la sostenga.

---

## 5. Lo que NO se ha podido verificar / solo está documentado

| Elemento | Situación | Evidencia |
| --- | --- | --- |
| Ejecución de JS/WASM en navegador | **No verificable**: sin `node`/`deno`/`bun`/`wasmtime`/`wasmer`, sin navegador gobernado | §2.4 |
| Ejecución de instrucciones ARMv7 en la demo | **No verificada**: el arnés solo carga y resuelve símbolos | §3.3 y §4 |
| Estrategia de ejecución (D5) | **Decisión `CONFIRMADA`**: intérprete para V1/V3; recompilación a WASM solo con benchmark. La ejecución de la demo sigue sin verificarse | `docs/DECISIONES.md` |
| Modelo de concurrencia (D6) | **Decisión `CONFIRMADA`**: un solo hilo cooperativo; SAB/workers diferidos | `docs/DECISIONES.md` |
| Cierre pleno de Fase 0 | **Condicionado**: pendiente nueva ronda de `critico` | `docs/ESTADO.md:23-26` |
| Cierre formal de Fase 1 | **No declarado** en `docs/ESTADO.md:13` | `docs/ESTADO.md:13` |
| IPA reales, firmware, DRM | **Fuera de alcance** por decisión D3 y `LEGAL.md` | `docs/DECISIONES.md`, `docs/LEGAL.md` |

---

## 6. Tabla final: afirmación → comando → resultado

| Afirmación | Comando literal | Resultado literal |
| --- | --- | --- |
| Go 1.27.4 instalado | `go version` | `go version go1.27.4 (Red Hat 1.27.4-1.el9_9) linux/amd64` — Exit code: 0 |
| Targets `js/wasm` y `wasip1/wasm` disponibles | `go tool dist list \| grep -E '^(js/wasm\|wasip1/wasm)$'` | `js/wasm`, `wasip1/wasm` — Exit code: 0 |
| RAM 764 MiB | `free -h` | `Mem: 764Mi`, `Swap: 4.0Gi` — Exit code: 0 |
| Diseño servido por HTTP | `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html` | `200 27494` — Exit code: 0 |
| Contrato `NucleoUI` presente | `grep` sobre `web/app.js` y `web/index.html` | `web/app.js:149` y `web/index.html:76` — Exit code: 0 |
| WASM servido = WASM compilado | `cmp -s build/sonda.wasm web/sonda.wasm; echo "cmp exit=$?"` | `cmp exit=0` — Exit code: 0 |
| Cuatro paquetes con tests en `ok` | `tcr ... go test -p 1 -count=1 ./...` | `ok  nucleo/core 0.004s` (y cpu, loader, platform) — Exit code: 0 |
| `make verificar` pasa | `make verificar` | build-js, build-wasi, test; cuatro `ok  ` — Exit code: 0 |
| Arnés carga la demo mínima | `tcr ... go run ./cmd/verificar testdata/demo_minima.json` | 2 segmentos, 2 símbolos resueltos — Exit code: 0 |
| Artefactos son WASM MVP | `file build/sonda.wasm build/sonda.wasi.wasm` | `WebAssembly (wasm) binary module version 0x1 (MVP)` ×2 — Exit code: 0 |
| Sin ejecutores JS/WASM | `command -v` en bucle | `NO ENCONTRADO` ×5 — Exit code: 1 |


---

## 7. Cierre

Once comandos ejecutados, todos con salida literal pegada. **Veredicto global:**
Fase 0, 1 y 2 tienen evidencia ejecutable directa para lo aquí afirmado; Fase 3
carece de ejecución verificable, aunque D5 y D6 ya están confirmadas (intérprete
y hilo cooperativo). No se usa la expresión «debería funcionar»: lo no observado
se marca como no verificado.
